#!/usr/bin/env python3
"""Kies in het seriële installatiemenu uitsluitend de lege systeemschijf van de eigen wegwerp-VM."""

import argparse
import os
from pathlib import Path
import re
import subprocess as sp
import sys
import time

MAP = Path(__file__).parent.resolve()
K = Path(os.environ["KETEN"]).resolve()
LAB = K / "tmp/truenaslab"
UIT = LAB / "uitwisseling"
LOG = LAB / "privaat/console-installeren.txt"
MENU = "TrueNAS 25.10.8 Console Setup.*?Install/Upgrade.*?Shutdown System"
KEUZE = (
    r"Choose Destination Media.*?\[ \] vda .{1,40}32 GiB"
    r".{1,60}\[ \] vdb .{1,40}48 GiB.{1,60}\[ \] vdc .{1,40}48 GiB"
)
ROUTE = (
    (MENU, b"\r"),
    (KEUZE, b" \r"),
    (
        r"This erases ALL partitions and data on vda\..{1,310}Proceed with the installation\?",
        b"\r",
    ),
    ("Web UI Authentication Method.*?2 Configure using Web UI", b"2\r"),
    (r"The TrueNAS installation on vda succeeded!", b"\r"),
    (MENU, b"4\r"),
)


def lezen(pad):
    assert not pad.is_symlink() and pad.stat().st_size < 64 << 20
    s = pad.read_bytes().decode(errors="replace")
    tekst = re.sub(r"\x1b(?:\[\??[\d;]*[a-zA-Z]|[()][0B])", "", s)
    return " ".join(re.sub("q{2,}", " ", tekst).split())


def vind(tekst, patroon, start):
    m = re.compile(patroon).search(tekst, start)
    return m.end() if m else None


def controleer(pad):
    s = lezen(pad)
    pos = 0
    for patroon, _ in ROUTE:
        pos = vind(s, patroon, pos)
        assert pos is not None, (
            "Onbekend scherm of geen bevestiging van de gekozen schijf"
        )
    assert not vind(s.replace("data on vda.", "data on vdb."), ROUTE[2][0], 0)
    assert not vind(s.replace("32 GiB", "64 GiB"), KEUZE, 0)
    print(
        "Zes stappen uit de eigen installatie bevestigd. Een andere schijf of grootte geweigerd."
    )


def toets(b):
    pad = UIT / "toets"
    assert (LAB / "serieel.sock").is_socket()
    with pad.open("xb") as f:
        f.write(bytes([b]))
    for _ in range(60):
        time.sleep(0.06)
        if not pad.exists():
            time.sleep(0.35)
            return
    raise RuntimeError("Geen reactie van de proefconsole")


def starten():
    assert not LOG.exists() and not LOG.is_symlink()
    assert not (LAB / "qmp.sock").exists() and not (UIT / "toets").exists()
    for n in ("systeem", "gegevens1", "gegevens2"):
        p = LAB / (n + ".raw")
        assert (
            p.is_file()
            and not p.is_symlink()
            and p.stat().st_nlink == 1
            and p.stat().st_blocks == 0
        )
    p = sp.Popen(
        [sys.executable, "-u", MAP / "open.py", "installeren"], stdin=sp.DEVNULL
    )
    try:
        pos = 0
        for nr, (patroon, invoer) in enumerate(ROUTE, 1):
            eind = time.monotonic() + (1150 if nr == 5 else 360)
            while time.monotonic() < eind:
                assert p.poll() is None
                gevonden = vind(lezen(LOG), patroon, pos) if LOG.exists() else None
                if gevonden:
                    pos = gevonden
                    time.sleep(0.6)
                    for b in invoer:
                        toets(b)
                    print("Scherm en selectie gecontroleerd voor stap", nr, flush=True)
                    break
                time.sleep(0.4)
            else:
                raise RuntimeError("Geen eenduidige bevestiging in het installatiemenu")
        assert p.wait(160) == 0
    finally:
        if p.poll() is None:
            p.terminate()
            p.wait(25)
    controleer(LOG)
    assert (LAB / "systeem.raw").stat().st_blocks
    for n in ("gegevens1", "gegevens2"):
        assert not (LAB / (n + ".raw")).stat().st_blocks
    print(
        "Installatie op de eigen systeemschijf gecontroleerd. De twee overige virtuele schijven zijn nog leeg."
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    groep = parser.add_mutually_exclusive_group(required=True)
    groep.add_argument(
        "--voorwaarden-aanvaard",
        action="store_true",
        help="uitsluitend na eigen aanvaarding van de voorwaarden van de distributie",
    )
    groep.add_argument(
        "--controleer",
        type=Path,
        help="lees alleen de schermvolgorde van de eigen eerdere installatie terug",
    )
    args = parser.parse_args()
    if not __debug__ or not os.getuid() or LAB.resolve() != LAB:
        raise SystemExit("Vereist een gewone testgebruiker en actieve controles")
    if args.controleer:
        pad = args.controleer.resolve(strict=True)
        assert pad.is_relative_to(K / "tmp") and pad.name == "console-installeren.txt"
        controleer(pad)
        return
    assert (LAB / "omgeving").read_text() == "lds.lokale.app-proef/v1\n"
    assert LAB.stat().st_uid == os.getuid() and LAB.stat().st_mode & 0o077 == 0
    starten()


if __name__ == "__main__":
    main()
