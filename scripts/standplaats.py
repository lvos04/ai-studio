"""Vaste lokale proeven. Alleen de eigen afgeschermde werkplaats wordt hervat."""

from contextlib import ExitStack
from hashlib import sha256
import json
import os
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
    *(rol + "/identiteit" for rol in ROLLEN),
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


def vingerafdrukken(root):
    for pad in ("postgres", "studio", "smid", *ROLLEN):
        prive(root / pad, True)
    resultaat = {}
    for naam in (*PRIVE, "studio/tls.crt"):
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
            if gegevens["bestanden"] != vingerafdrukken(root):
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
