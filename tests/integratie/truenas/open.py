#!/usr/bin/env python3
"""Start de gescheiden virtuele labomgeving als gewone gebruiker."""

import argparse
import hashlib
import ipaddress
import os
from pathlib import Path
import shutil
import socket
import subprocess as sp
import sys

K = Path(os.environ["KETEN"]).resolve()
VIRT = K / "tools/virt/usr"
LAB = K / "tmp/truenaslab"
ISO = K / "downloads/TrueNAS-SCALE-25.10.8.iso"
SOM = "af5c8cea73d6258429aa0cad4b1a30732bd85db36b1ce9ce14a55be8f419d7bc"
GAST = Path(__file__).parent.resolve()
SCHIJVEN = {"systeem": 32, "gegevens1": 48, "gegevens2": 48}


def sha(p):
    with p.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def maken():
    assert not LAB.exists() and not LAB.is_symlink()
    assert ISO.is_file() and not ISO.is_symlink() and sha(ISO) == SOM
    LAB.mkdir(mode=0o700)
    for n in (
        "home",
        "tmp",
        "etc",
        "meting",
        "register",
        "voorraad",
        "client",
        "privaat",
        "uitwisseling",
    ):
        (LAB / n).mkdir(mode=0o700)
    lus = socket.gethostbyname("localhost")
    assert ipaddress.ip_address(lus).is_loopback
    (LAB / "etc/hosts").write_text(
        lus
        + " localhost nas.invalid studio.invalid webapp.invalid register.invalid voorraad.invalid\n"
    )
    (LAB / "etc/resolv.conf").write_text("nameserver " + lus + "\n")
    (LAB / "etc/passwd").write_text(
        f"proef:x:{os.getuid()}:{os.getgid()}:Proef:/lab/home:/bin/bash\n"
    )
    (LAB / "etc/group").write_text(f"proef:x:{os.getgid()}:\n")
    (LAB / "omgeving").write_text("lds.lokale.app-proef/v1\n")
    for naam, gib in SCHIJVEN.items():
        p = LAB / (naam + ".raw")
        with p.open("xb") as f:
            f.truncate(gib << 30)
        assert not p.stat().st_blocks
    shutil.copyfile(VIRT / "share/OVMF/OVMF_VARS_4M.fd", LAB / "uefi.fd")
    print("Drie lege virtuele schijven en aparte UEFI-gegevens voorbereid", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "modus",
        choices=("voorbereiden", "installeren", "gebruiken", "diensten", "bronnen"),
    )
    args = parser.parse_args()
    if not __debug__ or os.getuid() == 0 or LAB.resolve() != LAB:
        sys.exit("Alleen een eigen labmap met een gewone gebruiker toegestaan")
    if args.modus == "voorbereiden":
        maken()
        return
    assert (LAB / "omgeving").read_text() == "lds.lokale.app-proef/v1\n"
    assert LAB.stat().st_uid == os.getuid() and LAB.stat().st_mode & 0o077 == 0
    # Reserveer vooraf de gehele gast en ruim 2 GiB buiten de VM.
    # De gast wordt bij aanhoudende druk ordelijk afgesloten.
    if args.modus in ("installeren", "gebruiken"):
        beschikbaar = (
            int(Path("/proc/meminfo").read_text().split("MemAvailable:")[1].split()[0])
            >> 10
        )
        if beschikbaar < 10600:
            sys.exit(
                "Wacht op voldoende geheugen voor de gast en de eigen meetprogramma’s"
            )
    for naam, gib in SCHIJVEN.items():
        p = LAB / (naam + ".raw")
        assert (
            p.is_file()
            and not p.is_symlink()
            and p.stat().st_size == gib << 30
            and p.stat().st_uid == os.getuid()
        )
    cmd = [
        "bwrap",
        "--unshare-all",
        "--die-with-parent",
        "--new-session",
        "--cap-drop",
        "ALL",
        "--clearenv",
        "--ro-bind",
        "/usr",
        "/usr",
        "--symlink",
        "usr/bin",
        "/bin",
        "--symlink",
        "usr/lib",
        "/lib",
        "--symlink",
        "usr/lib64",
        "/lib64",
        "--proc",
        "/proc",
        "--dev",
        "/dev",
        "--dev-bind",
        "/dev/kvm",
        "/dev/kvm",
        "--ro-bind",
        "/etc/ld.so.cache",
        "/etc/ld.so.cache",
        "--ro-bind",
        "/etc/fonts",
        "/etc/fonts",
        "--ro-bind",
        "/etc/ssl/openssl.cnf",
        "/etc/ssl/openssl.cnf",
        "--ro-bind",
        "/etc/containers/policy.json",
        "/etc/containers/policy.json",
        "--bind",
        LAB,
        "/lab",
        "--symlink",
        "/lab/tmp",
        "/tmp",
        "--ro-bind",
        VIRT,
        "/qemu",
        "--ro-bind",
        GAST,
        "/meet/proef",
        "--ro-bind",
        Path("node_modules").resolve(),
        "/meet/node_modules",
        "--ro-bind",
        Path(os.environ["LDS_CHROMIUM"]).resolve(strict=True).parent,
        "/browser",
        "--chdir",
        "/lab",
    ]
    for p in (LAB / "etc").iterdir():
        assert p.is_file() and not p.is_symlink()
        cmd += ["--ro-bind", p, "/etc/" + p.name]
    for k, v in {
        "PATH": "/usr/bin:/bin",
        "GOMAXPROCS": "2",
        "GIT_TERMINAL_PROMPT": "0",
        "GIT_CONFIG_NOSYSTEM": "1",
        "HOME": "/lab/home",
        "LANG": "C.UTF-8",
        "TMPDIR": "/lab/tmp",
        "XDG_CACHE_HOME": "/lab/home/cache",
        "PYTHONDONTWRITEBYTECODE": "1",
        "LDS_CHROMIUM": "/browser/chrome-headless-shell",
    }.items():
        cmd += ["--setenv", k, v]
    if args.modus == "installeren":
        assert not (LAB / "systeem.raw").stat().st_blocks
        assert sha(ISO) == SOM
        cmd += ["--ro-bind", ISO, "/installatie.iso"]
    cmd += ["python3", "-u", "/meet/proef/gast.py", args.modus]
    sp.run(cmd, check=True)


if __name__ == "__main__":
    main()
