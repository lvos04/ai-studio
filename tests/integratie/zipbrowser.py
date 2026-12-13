#!/usr/bin/env python3
"""Gebruik de optionele controleworker zonder Node-project of bronbouw in de uitgepakte ZIP."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess as sp
import tempfile

from bewaren import START, omgeving, proberen
from pakket import basis, git, k, maak_zip, schrijf_hashes, uitpakken

START_BROWSER = [*START, "--browser"]


def geweigerd(pakket, opdracht, bericht):
    p = sp.run(opdracht, env=omgeving(), cwd=pakket, capture_output=True, timeout=180)
    assert p.returncode in (1, 2)
    assert bericht in p.stderr.decode(errors="replace")
    assert b"Open https:" not in p.stdout


def voor_start(pakket, werk):
    leeg = werk / "Lege bron"
    leeg.mkdir()
    flags = [*START_BROWSER, "--archief", leeg / "images.tar.gz"]
    geweigerd(pakket, [*START_BROWSER, "--browser"], "maar één keer")
    geweigerd(pakket, flags, "playwright-core-1.66.0.tgz")
    (leeg / "playwright-core-1.66.0.tgz").write_bytes(b"ongeldige proefkopie")
    geweigerd(pakket, flags, "Afwijkende SHA-256")
    root = pakket / ".proef"
    assert not (root / "browser").exists() and not (root / "werkplaats").exists()
    (root / "browser").symlink_to(leeg, target_is_directory=True)
    try:
        geweigerd(pakket, flags, "Koppeling als browsermap geweigerd")
    finally:
        (root / "browser").unlink()
    assert not (root / "werkplaats").exists() and not list((root / "tmp").iterdir())
    print(
        "F213 PASS Tweemaal --browser, een ontbrekende of afwijkende download en een mapkoppeling vóór de eerste start geweigerd",
        flush=True,
    )


def controleer(pakket, werk, extra):
    voor_start(pakket, werk)
    eerste = proberen(pakket, "nieuw", extra)
    assert not (pakket / "bron/node_modules").exists()
    root = pakket / ".proef"
    marker = root / "werkplaats/werkplaats.json"
    oud = marker.read_bytes()
    kern = root / "browser/playwright-core/package.json"
    inhoud = kern.read_bytes()
    assert json.loads(inhoud)["version"] == "1.66.0"
    assert (root / "browser/chromium/chrome-headless-shell").is_file()
    print(
        "F214 PASS ZIP met --browser en --bewaren gebruikt. Geïsoleerde worker gestart, twaalf stappen op twee breedtes gecontroleerd en echte downloads vergeleken",
        flush=True,
    )
    try:
        kern.write_bytes(inhoud + b" ")
        geweigerd(pakket, START_BROWSER, "bestanden wijken af")
    finally:
        kern.write_bytes(inhoud)
    geweigerd(pakket, START, "instelling van de browserproef wijkt af")
    assert marker.read_bytes() == oud
    print(
        "F215 PASS Gewijzigde workerbestanden en een afwijkend startprofiel geweigerd zonder de opgeslagen werkplaats te wijzigen",
        flush=True,
    )
    # De tweede start gebruikt uitsluitend de al geïnstalleerde browser.
    assert proberen(pakket, "terug", ("--browser",)) == eerste
    assert kern.read_bytes() == inhoud
    assert not (pakket / "bron/node_modules").exists()
    meting = k / "logs/zipbrowser"
    document = (meting / "bewijs.json").read_bytes()
    resultaat = json.loads((meting / "meting.json").read_bytes())
    assert resultaat["terug"] == resultaat["nieuw"]
    assert resultaat["terug"]["bewijs"] == hashlib.sha256(document).hexdigest()
    print(
        "F216 PASS Werkplaats en browserkoppeling heropend, dezelfde uitgave teruggelezen en een volgende pagina automatisch en handmatig bediend",
        flush=True,
    )


def main(uitgave=None, archief=None):
    if not __debug__ or os.getuid() == 0 or bool(uitgave) != bool(archief):
        raise SystemExit(
            "Vereist een gewone gebruiker en actieve controles. Geef beide archieven of geen."
        )
    with tempfile.TemporaryDirectory(dir=k / "tmp", prefix="browserpakket-") as pad:
        werk = Path(pad)
        pakket = werk / "Gebruiksklare Studio"
        extra = ["--browser"]
        if uitgave is None:
            bron = werk / "inhoud"
            uitgave = werk / "gebruik.zip"
            basis(bron, git("rev-parse", "HEAD"))
            schrijf_hashes(bron)
            maak_zip(bron, uitgave)
        else:
            extra.extend(["--archief", archief.resolve()])
        uitpakken(uitgave, pakket)
        controleer(pakket, werk, extra)
    assert not werk.exists()
    print("Gekoppelde browser, twee sessies en tijdelijke databases opgeruimd")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--zip", type=Path)
    parser.add_argument("--archief", type=Path)
    args = parser.parse_args()
    main(args.zip, args.archief)
