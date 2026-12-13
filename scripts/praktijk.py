"""Bouw via de gewone interface een miniproject en controleer ook de herstart van de uitgepakte werkplaats."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import signal
import ssl
import subprocess as sp
import tempfile
import threading
from urllib.parse import urlparse
from pakket import basis, git, k, maak_zip, schrijf_hashes, sha, uitpakken
from browserpakket import CHROME, KERN, voorbereiden


def sessie(studio, doel, fase, vingerafdruk):
    root = studio / ".proef/werkplaats"
    gevonden = {}
    sluit = threading.Event()

    def regels():
        for regel in proces.stdout:
            if regel.startswith("Open https://localhost:"):
                gevonden["url"] = regel.split()[1]
            if regel.startswith("SHA-256 "):
                gevonden["certificaat"] = regel.split()[1]
            if regel.startswith("Het lokale wachtwoord staat afgeschermd in "):
                gevonden["pad"] = Path(regel.split("afgeschermd in ", 1)[1].strip())
                sluit.set()
            if regel.strip() == "Werkplaats gestopt en bewaard":
                gevonden["opgeslagen"] = True
        sluit.set()

    # Probeer.sh gebruikt intern de vergrendelde lokale proef. De test start
    # alleen een browser als de werkplaats die vergrendeling al heeft verkregen.
    env = {
        "PATH": "/usr/lib/postgresql/16/bin:/usr/bin:/bin",
        "HOME": str(k / "home"),
        "TMPDIR": str(k / "tmp"),
        "LANG": "C.UTF-8",
        "PYTHONDONTWRITEBYTECODE": "1",
    }
    with tempfile.TemporaryFile(dir=k / "tmp") as stderr:
        proces = sp.Popen(
            ["bash", "Probeer.sh", "--bewaren", "--browser"],
            env=env,
            cwd=studio,
            start_new_session=True,
            stdout=sp.PIPE,
            stderr=stderr,
            text=True,
        )
        t = threading.Thread(target=regels)
        t.start()
        try:
            assert sluit.wait(1400) and "pad" in gevonden and proces.poll() is None
            url = gevonden["url"]
            assert (
                gevonden["pad"] == root / "aanmelding"
                and root.stat().st_mode & 0o077 == 0
            )
            assert re.fullmatch(r"https://localhost:[0-9]{1,5}", url)
            pem = ssl.get_server_certificate(
                ("localhost", urlparse(url).port),
                ca_certs=str(root / "studio/tls.crt"),
                timeout=6,
            )
            assert (
                hashlib.sha256(ssl.PEM_cert_to_DER_cert(pem)).hexdigest()
                == gevonden["certificaat"]
            )
            print(
                "Werkplaats uit de ZIP bereikbaar voor",
                "de eerste sessie" if fase == "maken" else "de tweede sessie",
                flush=True,
            )
            sp.run(
                [
                    "node",
                    Path(__file__).resolve().parents[1] / "tests/e2e/praktijk.mjs",
                    doel,
                    fase,
                    vingerafdruk,
                ],
                env=dict(
                    os.environ, LDS_LAB="1", LDS_TEST_ROOT=str(root), LDS_ORIGIN=url
                ),
                check=True,
                timeout=240,
            )
            assert proces.poll() is None
        finally:
            if proces.poll() is None:
                os.killpg(proces.pid, signal.SIGINT)
                try:
                    proces.wait(50)
                except sp.TimeoutExpired:
                    os.killpg(proces.pid, signal.SIGTERM)
                    proces.wait(20)
            t.join(5)
        stderr.seek(0)
        assert not stderr.read().strip(), "Onverwachte foutmelding"
    assert not t.is_alive() and gevonden["opgeslagen"] and proces.returncode == 0
    assert not (root / "postgres/postmaster.pid").exists()
    staat = json.loads((root / "werkplaats.json").read_bytes())
    for bestand, waarde in staat["bestanden"].items():
        p = root / bestand
        assert (
            p.resolve().is_relative_to(root) and not p.is_symlink() and sha(p) == waarde
        )
    return url, gevonden["certificaat"], staat


def lokaal(studio):
    # De gewone start controleert het browserpakket opnieuw. Maak alleen een
    # kopie van de bij de voorbereiding al gedownloade, vaste bronbestanden.
    pad = studio / ".proef"
    pad.mkdir(mode=0o700)
    (pad / "uitgave").write_text("lds.lokaal/v1\n")
    for naam in ("tmp", "bin", "home"):
        (pad / naam).mkdir(mode=0o700)
    bron = studio / "linux/lds-worker"
    doel = pad / "bin/lds-worker"
    doel.write_bytes(bron.read_bytes())
    doel.chmod(0o700)
    for pakket in (CHROME, KERN):
        p = k / "downloads" / pakket[0].split("/")[-1]
        assert p.is_file() and not p.is_symlink() and sha(p) == pakket[1]
    voorbereiden(pad, k / "downloads" / "voorbereid")


def proef(zipbestand, bewaren, doel, werk):
    if zipbestand is None:
        assert not bewaren
        bron = werk / "inhoud"
        zipbestand = werk / "proef.zip"
        basis(bron, git("rev-parse", "HEAD"))
        schrijf_hashes(bron)
        maak_zip(bron, zipbestand)
    studio = (k / "bekijken" if bewaren else werk) / "Studio"
    if bewaren:
        studio.parent.mkdir(mode=0o700)
    uitpakken(zipbestand, studio)
    assert (studio / "BRONCOMMIT").read_text().strip() == git("rev-parse", "HEAD")
    if bewaren:
        vast = json.loads((studio / "UITGAVE.json").read_bytes())
        assert vast["commit"] == git("rev-parse", "HEAD")
    lokaal(studio)
    afdruk = sha(zipbestand)
    eerste = sessie(studio, doel, "maken", afdruk)
    assert sessie(studio, doel, "hervatten", afdruk) == eerste
    begin, einde = [
        json.loads((doel / (fase + ".json")).read_bytes())
        for fase in ("maken", "hervatten")
    ]
    for sleutel in (
        "project",
        "uitgave",
        "commit",
        "plan",
        "pakket",
        "bestanden",
        "velden",
        "doel",
    ):
        assert begin[sleutel] == einde[sleutel]
    assert [s["id"] for s in begin["stappen"] + einde["stappen"]] == [
        "M%02d" % x for x in range(1, 12)
    ]
    beelden = list((doel / "beelden").glob("*.png"))
    assert len(beelden) == 13 and all(p.stat().st_size > 12000 for p in beelden)
    for naam, waarde in begin["bestanden"].items():
        assert sha(doel / naam) == waarde
    print(
        "De projectversie, het uitgiftebewijs en de runner zijn bewaard. De lijst is uit de afzonderlijke tekstkopie teruggezet."
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("naam", help="naam van de meetmap in de vorm praktijk-1")
    parser.add_argument(
        "--zip",
        type=Path,
        help="eigen gecontroleerde gebruiksversie van dezelfde commit",
    )
    parser.add_argument(
        "--bekijken",
        action="store_true",
        help="bewaar de werkplaats in een nieuwe map bekijken onder de eigen ketenmap",
    )
    args = parser.parse_args()
    if (
        not __debug__
        or os.getuid() == 0
        or not re.fullmatch("praktijk-[0-9]+", args.naam)
    ):
        raise SystemExit(
            "Vereist een gewone testgebruiker, actieve controles en eigen meetmap."
        )
    if args.bekijken and not args.zip:
        parser.error("Gebruik voor een bewaarde werkplaats de gecontroleerde uitgave.")
    doel = k / "logs" / args.naam
    doel.mkdir(mode=0o700)
    with tempfile.TemporaryDirectory(dir=k / "tmp", prefix="praktijk-") as pad:
        proef(args.zip, args.bekijken, doel, Path(pad))
    print(
        "Reparatiecafé De Brug in twee sessies gebruikt · 11 praktijkcontroles en 13 schermbeelden"
    )


if __name__ == "__main__":
    os.umask(0o077)
    main()
