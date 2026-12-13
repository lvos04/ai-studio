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


def eerste_sessie(pakket, werk, extra):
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
    return eerste, hashlib.sha256(inhoud).hexdigest()


def heropen(pakket, eerste, kernhash):
    # De tweede start gebruikt uitsluitend de al geïnstalleerde browser.
    kern = pakket / ".proef/browser/playwright-core/package.json"
    assert proberen(pakket, "terug", ("--browser",)) == eerste
    assert hashlib.sha256(kern.read_bytes()).hexdigest() == kernhash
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
        heropen(pakket, *eerste_sessie(pakket, werk, extra))
    assert not werk.exists()
    print("Gekoppelde browser, twee sessies en tijdelijke databases opgeruimd")


def meet_uitgave(boot, fase):
    # Geen account, sessie, URL of sleutel doorgeven aan de testomgeving.
    bewijs = json.loads((k / "logs/zipbrowser/meting.json").read_bytes())[fase]
    assert set(bewijs) == {"commit", "zip", "bewijs", "sbom", "bytes"}
    print(
        "LDS-METING "
        + json.dumps(
            {
                "kernelstart_sha256": hashlib.sha256(boot.encode()).hexdigest(),
                "uitgave": bewijs,
            },
            separators=(",", ":"),
        ),
        flush=True,
    )


def gast(fase, uitgave, archief):
    """Eén sessie per start van de eigen netwerkloze Linux-proefmachine."""
    assert __debug__ and os.getuid() == 16325 and k == Path("/werk")
    assert (
        Path("/sys/class/dmi/id/product_name").read_text().strip() == "LDS-BROWSER-LAB"
    )
    assert os.statvfs("/").f_flag & os.ST_RDONLY
    assert os.path.ismount(k) and not os.statvfs(k).f_flag & os.ST_RDONLY
    boot = Path("/proc/sys/kernel/random/boot_id").read_text().strip()
    werk = k / "tmp/sessies"
    pakket = werk / "Gebruiksklare Studio"
    vergelijking = werk / "sessie.json"
    if fase == "eerste":
        werk.mkdir(mode=0o700)
        uitpakken(uitgave, pakket)
        eerste, kernhash = eerste_sessie(
            pakket, werk, ["--browser", "--archief", archief]
        )
        vergelijking.write_text(json.dumps([boot, eerste, kernhash]))
        meet_uitgave(boot, "nieuw")
        return
    vorige, eerste, kernhash = json.loads(vergelijking.read_bytes())
    assert vorige and boot and boot != vorige
    heropen(pakket, tuple(eerste), kernhash)
    meet_uitgave(boot, "terug")
    print("Nieuwe kernelstart en dezelfde werkplaats bevestigd", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--zip", type=Path)
    parser.add_argument("--archief", type=Path)
    parser.add_argument("--alleen-lus", action="store_true")
    parser.add_argument("--gast-fase", choices=("eerste", "tweede"))
    args = parser.parse_args()
    if args.alleen_lus:
        import socket

        assert {naam for _, naam in socket.if_nameindex()} == {"lo"}, (
            "Voor de offline combinatie is een afgescheiden netwerkruimte vereist."
        )
    if args.gast_fase:
        if not __debug__ or not (args.alleen_lus and args.zip and args.archief):
            parser.error("De Linux-gast vereist actieve controles en beide archieven.")
        gast(args.gast_fase, args.zip, args.archief)
    else:
        main(args.zip, args.archief)
