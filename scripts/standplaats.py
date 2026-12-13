"""Vaste lokale proeven. Alleen de eigen afgeschermde werkplaats wordt hervat."""

from contextlib import ExitStack
from hashlib import sha256
import json
import os
import re
import tempfile
import socket
import stat
import time

DIENSTEN = ("postgres", "smid", "studio", "hook")
ROLLEN = ("ci", "maker", "audit")
PRIVE = (
    "db.url",
    "postgres/PG_VERSION",
    "smid/app.ini",
    "forge.token",
    "herstelsleutel",
    "aanmelding",
    "studio/tls.key",
)
SCHEMA = "lds.werkplaats/v1"


class Ongeldig(Exception):
    """Afbreken zonder een bestaande werkplaats te vervangen."""


def prive(pad, mapje=False, openbaar=False):
    st = pad.lstat()
    soort = stat.S_ISDIR if mapje else stat.S_ISREG
    if (
        st.st_uid != os.getuid()
        or not soort(st.st_mode)
        or st.st_mode & (0o022 if openbaar else 0o077)
        or not mapje
        and (st.st_nlink != 1 or not 1 <= st.st_size <= 1024 * 1024)
    ):
        raise Ongeldig("Verkeerd eigendom, type of toegangsrechten in de werkplaats.")


def actieve(bestanden):
    # De eerste versie gebruikt per rol de vaste naam 'identiteit'.
    # Een vervanger krijgt een eigen bestand met zijn openbare nummer.
    paden = {}
    for rol in ROLLEN:
        kandidaten = [
            naam
            for naam in bestanden
            if re.fullmatch(rol + r"/identiteit(-[0-9a-f]{24})?", naam)
        ]
        if len(kandidaten) != 1:
            raise Ongeldig("Er ontbreekt een vaste koppeling in de werkplaats.")
        paden[rol] = kandidaten[0]
    return paden


def vingerafdrukken(root, paden=None):
    if paden is None:
        paden = {rol: rol + "/identiteit" for rol in ROLLEN}
    for pad in ("postgres", "studio", "smid", *ROLLEN):
        prive(root / pad, True)
    resultaat = {}
    for naam in (*PRIVE, *paden.values(), "studio/tls.crt"):
        pad = root / naam
        prive(pad, openbaar=naam == "studio/tls.crt")
        resultaat[naam] = sha256(pad.read_bytes()).hexdigest()
    return resultaat


def reserveer(poorten):
    # Houd alle vier tegelijk bezet tijdens de controle. Een snelle herstart
    # mag een eigen afgesloten verbinding in TIME_WAIT tegenkomen.
    meting = {}
    with ExitStack() as stack:
        for naam in DIENSTEN:
            p = 0 if poorten is None else poorten[naam]
            if poorten is not None and (type(p) is not int or not 1024 <= p <= 65535):
                raise Ongeldig("Ongeldige lokale poort in de werkplaats.")
            s = stack.enter_context(socket.socket())
            s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            try:
                s.bind(("localhost", p))
                s.listen(1)
            except OSError as exc:
                raise Ongeldig(
                    "Een lokale poort is bezet. Probeer het later opnieuw."
                ) from exc
            meting[naam] = s.getsockname()[1]
    return meting


def openen(keten):
    root = keten / "werkplaats"
    kenmerk = {
        "schema": SCHEMA,
        "locatie": sha256(os.fsencode(root)).hexdigest(),
        "browserproef": os.environ.get("LDS_BROWSERPROEF") == "1",
    }
    try:
        try:
            root.mkdir(mode=0o700)
            nieuw = True
        except FileExistsError:
            nieuw = False
        prive(root, True)
        if nieuw:
            poorten = reserveer(None)
            with (root / "opbouw.json").open("x") as f:
                json.dump(dict(kenmerk, poorten=poorten), f)
        else:
            pad = root / "werkplaats.json"
            prive(pad)
            gegevens = json.loads(pad.read_bytes())
            if not isinstance(gegevens, dict) or any(
                gegevens.get(k) != v for k, v in kenmerk.items()
            ):
                raise Ongeldig(
                    "De locatie, versie of instelling van de browserproef wijkt af."
                )
            if gegevens["bestanden"] != vingerafdrukken(
                root, actieve(gegevens["bestanden"])
            ):
                raise Ongeldig(
                    "Een sleutel, identiteit of instelling van de werkplaats is gewijzigd."
                )
            poorten = reserveer(gegevens["poorten"])
        os.environ["LDS_STANDPLAATS"] = "nieuw" if nieuw else "terug"
        os.environ["LDS_POORTEN"] = json.dumps(poorten)
        return root
    except (OSError, ValueError, KeyError, TypeError) as exc:
        raise Ongeldig(
            "De werkplaats is onbekend of onvolledig. De gegevens zijn behouden."
        ) from exc


def terug():
    return os.environ.get("LDS_STANDPLAATS") == "terug"


def poort(naam, vrij):
    if "LDS_STANDPLAATS" in os.environ:
        return str(json.loads(os.environ["LDS_POORTEN"])[naam])
    return vrij()


def bevestig(root, processen):
    if os.environ.get("LDS_STANDPLAATS") != "nieuw":
        return
    grens = time.monotonic() + 25
    while not all(
        (root / r / "identiteit").is_file() and not (root / r / "koppelcode").exists()
        for r in ROLLEN
    ):
        if any(p.poll() is not None for p in processen) or time.monotonic() > grens:
            raise Ongeldig(
                "De eerste koppeling is onderbroken. De werkplaats blijft afgeschermd."
            )
        time.sleep(0.1)
    opbouw = root / "opbouw.json"
    gegevens = json.loads(opbouw.read_bytes())
    gegevens["bestanden"] = vingerafdrukken(root)
    tijdelijk = root / "controle.json"
    with tijdelijk.open("x") as f:
        json.dump(gegevens, f, sort_keys=True)
        f.flush()
        os.fsync(f.fileno())
    tijdelijk.rename(root / "werkplaats.json")
    opbouw.unlink()


def identiteit(pad, rol):
    prive(pad)
    info = json.loads(pad.read_bytes())
    nummer = info["credential"]["id"]
    if info["role"] != rol or not re.fullmatch("[0-9a-f]{24}", nummer):
        raise Ongeldig("Onverwachte lokale workeridentiteit.")
    return nummer


class Koppelingen:
    """Vervang hoogstens één verwijzing na een nieuwe, bevestigde koppeling."""

    def __init__(self, root):
        self.root = root
        self.pad = root / "werkplaats.json"
        prive(self.pad)
        self.vast = self.pad.read_bytes()
        self.gegevens = json.loads(self.vast)
        self.paden = actieve(self.gegevens["bestanden"])
        self.controleer()
        self.nummers = {r: identiteit(root / p, r) for r, p in self.paden.items()}

    def controleer(self):
        prive(self.root, True)
        prive(self.pad)
        if (
            self.pad.read_bytes() != self.vast
            or vingerafdrukken(self.root, self.paden) != self.gegevens["bestanden"]
        ):
            raise Ongeldig("De bewaarde werkplaats veranderde tijdens deze sessie.")

    def kandidaat(self, rol, oud, nummer):
        if (
            rol not in ROLLEN
            or oud != self.nummers[rol]
            or nummer in self.nummers.values()
            or not re.fullmatch("[0-9a-f]{24}", nummer)
        ):
            raise Ongeldig("Onbekende werkplaatskoppeling.")
        self.controleer()
        return self.root / rol / ("identiteit-" + nummer)

    def wissel(self, rol, oud, nummer):
        nieuw = self.kandidaat(rol, oud, nummer)
        if identiteit(nieuw, rol) != nummer:
            raise Ongeldig("Onjuiste identiteit na het koppelen.")
        vroeger = self.paden[rol]
        relatief = str(nieuw.relative_to(self.root))
        bestanden = self.gegevens["bestanden"].copy()
        del bestanden[vroeger]
        bestanden[relatief] = sha256(nieuw.read_bytes()).hexdigest()
        gegevens = dict(self.gegevens, bestanden=bestanden)
        inhoud = json.dumps(gegevens, sort_keys=True).encode()
        with tempfile.TemporaryDirectory(dir=self.root) as mapje:
            tijdelijk = self.root / mapje / "controle"
            with tijdelijk.open("xb") as f:
                f.write(inhoud)
                f.flush()
                os.fsync(f.fileno())
            self.controleer()
            tijdelijk.replace(self.pad)
        self.paden[rol] = relatief
        self.nummers[rol] = nummer
        self.gegevens = gegevens
        self.vast = inhoud
        fd = os.open(self.root, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(fd)
        finally:
            os.close(fd)
        # De oude verwijzing is al ingetrokken en maakt geen deel meer uit
        # van het manifest. De actieve identiteit blijft bij een onderbreking staan.
        (self.root / vroeger).unlink()
