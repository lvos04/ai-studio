#!/usr/bin/env python3
"""Gebruik uitsluitend publieke pakketversies met een vastgelegde SHA-256."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess as sp
import tempfile
import urllib.request

keten = Path(os.environ["KETEN"]).resolve()
parser = argparse.ArgumentParser(description="Bereid de lokale Wine-proef voor.")
opties = parser.add_mutually_exclusive_group(required=True)
opties.add_argument(
    "--ophalen", action="store_true", help="Download ontbrekende Ubuntu-pakketten."
)
opties.add_argument(
    "--uitpakken",
    type=Path,
    help="Controleer de cache offline en pak de pakketten tijdelijk uit.",
)
optie = parser.parse_args()
tools = None
if optie.uitpakken:
    tools = optie.uitpakken.resolve()
    if (
        tools.parent.parent != keten / "tmp"
        or tools.parent.is_symlink()
        or tools.exists()
    ):
        raise ValueError("Verwacht een nieuwe map binnen de tijdelijke werkmap.")
    tools.mkdir(mode=0o700)
pins = json.loads(Path(__file__).with_name("vensters.lock.json").read_text())


def geldig(file, item):
    if not file.is_file() or file.stat().st_size != item["bytes"]:
        return False
    with file.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest() == item["sha256"]


for naam, item in pins.items():
    pad = item["pad"]
    if not pad.startswith("pool/") or ".." in pad or not pad.endswith(".deb"):
        raise ValueError("Ongeldig pakketpad")
    dest = keten / "downloads" / Path(pad).name
    if not geldig(dest, item):
        if not optie.ophalen:
            raise ValueError("Eerst de gecontroleerde pakketten ophalen met --ophalen.")
        with tempfile.TemporaryDirectory(dir=keten / "tmp") as td:
            proef = Path(td) / "pakket.deb"
            with (
                urllib.request.urlopen(
                    "https://archive.ubuntu.com/ubuntu/" + pad, timeout=140
                ) as r,
                proef.open("xb") as f,
            ):
                while blok := r.read(1 << 20):
                    f.write(blok)
                    if f.tell() > item["bytes"]:
                        raise ValueError("Onverwachte pakketlengte")
            if not geldig(proef, item):
                raise ValueError("Pakketcontrole wijkt af voor " + naam)
            proef.replace(dest)
    if tools:
        sp.run(["dpkg-deb", "--extract", dest, tools], check=True)
    print(naam, item["versie"], "gecontroleerd", flush=True)
