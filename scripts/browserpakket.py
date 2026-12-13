#!/usr/bin/env python3
"""Maak het optionele browserprofiel van de uitgepakte Linux-proef."""

import argparse
import hashlib
import os
from pathlib import Path, PurePosixPath
import shutil
import stat
import subprocess as sp
import sys
import tarfile
import tempfile
import urllib.request
import zipfile

CHROME = (
    "https://cdn.playwright.dev/builds/cft/160.0.8195.19/linux64/chrome-headless-shell-linux64.zip",
    "0809928b7d89fff5fbb0f135afd93b950be8d4260631eda83f9ab7bda23e5e2b",
    150 << 20,
)
KERN = (
    "https://registry.npmjs.org/playwright-core/-/playwright-core-1.66.0.tgz",
    "48c71e982a7bfa578df2dd534f26aab915d19e85ea7aa931ea550da25ef30890",
    5 << 20,
)


def vereist(ok, tekst):
    if not ok:
        raise ValueError(tekst)


class AlleenTLS(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        vereist(newurl.startswith("https://"), "Geen beveiligde downloadlocatie.")
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def kopie(pakket, basis, naast):
    url, digest, grens = pakket
    naam = url.rsplit("/", 1)[1]
    doel = basis / naam
    if naast:
        pad = naast.parent / naam
        vereist(
            not pad.is_symlink() and pad.is_file(),
            "Voor een eerste start met --browser en --archief is ook "
            + naam
            + " naast het imagearchief nodig. Zie BEGIN_HIER.md.",
        )
        bron = pad.open("rb")
    else:
        print("Openbaar testonderdeel ophalen", naam, flush=True)
        bron = urllib.request.build_opener(AlleenTLS).open(url, timeout=100)
    with bron, doel.open("xb") as f:
        while deel := bron.read(1 << 20):
            vereist(f.tell() + len(deel) <= grens, "Onverwachte bestandsgrootte.")
            f.write(deel)
    with doel.open("rb") as f:
        vereist(
            hashlib.file_digest(f, "sha256").hexdigest() == digest,
            "Afwijkende SHA-256 van " + naam + ".",
        )
    return doel


def plaatsen(bron, pad, voor, mapje):
    deel = PurePosixPath(pad)
    vereist(
        not deel.is_absolute()
        and ".." not in deel.parts
        and deel.parts[0] == voor
        and len(deel.parts) > 1
        and "\\" not in pad,
        "Afwijkend pad in het browserpakket.",
    )
    doel = mapje.joinpath(*deel.parts[1:])
    doel.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    with bron, doel.open("xb") as f:
        shutil.copyfileobj(bron, f, 1 << 20)
    doel.chmod(0o700 if doel.name == "chrome-headless-shell" else 0o600)


def controleer(keten, mapje):
    # De worker valideert beide bomen ook vóór het uitvoeren van elke opdracht.
    opdracht = [
        "flock",
        os.environ["LDS_STACK_LOCK"],
        keten / "bin/lds-worker",
        "browserproef",
        mapje / "chromium",
        mapje / "playwright-core",
    ]
    sp.run(opdracht, check=True)


def voorbereiden(keten, naast):
    for bestand in ("/usr/bin/node", "/usr/bin/bwrap"):
        vereist(
            os.access(bestand, os.X_OK),
            "Ontbrekend programma " + bestand + ". Zie BEGIN_HIER.md.",
        )
    doel = keten / "browser"
    vereist(not doel.is_symlink(), "Koppeling als browsermap geweigerd.")
    if doel.exists():
        vereist(
            doel.is_dir() and doel.stat().st_mode & 0o077 == 0,
            "Er is geen afgeschermde browsermap.",
        )
        controleer(keten, doel)
        return
    with tempfile.TemporaryDirectory(dir=keten / "tmp") as pad:
        basis = Path(pad)
        nieuw = basis / "browser"
        nieuw.mkdir(mode=0o700)
        with tarfile.open(kopie(KERN, basis, naast), "r:gz") as tgz:
            for deel in tgz:
                if not deel.isdir():
                    vereist(deel.isfile(), "Onverwacht bestand in de Playwright-kern.")
                    plaatsen(
                        tgz.extractfile(deel),
                        deel.name,
                        "package",
                        nieuw / "playwright-core",
                    )
        with zipfile.ZipFile(kopie(CHROME, basis, naast)) as archief:
            for deel in archief.infolist():
                if not deel.is_dir():
                    vereist(
                        stat.S_ISREG(deel.external_attr >> 16),
                        "Onverwacht browserbestand.",
                    )
                    plaatsen(
                        archief.open(deel),
                        deel.filename,
                        "chrome-headless-shell-linux64",
                        nieuw / "chromium",
                    )
        controleer(keten, nieuw)
        nieuw.rename(doel)
    print("De gecontroleerde browser staat in de privémap van deze proef.")


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--naast",
        type=Path,
        help="Neem alleen bestanden naast het imagearchief, zonder internet.",
    )
    try:
        voorbereiden(Path(os.environ["KETEN"]), parser.parse_args().naast)
    except sp.CalledProcessError:
        sys.exit("De browserproef is afgebroken. Er is geen nieuwe worker gekoppeld.")
    except (OSError, ValueError, tarfile.TarError, zipfile.BadZipFile) as fout:
        bericht = (
            str(fout)
            if isinstance(fout, ValueError)
            else "Controleer de bron, vrije ruimte en bestandsrechten."
        )
        sys.exit("Het browserpakket is niet geïnstalleerd. " + bericht)
