#!/usr/bin/env python3
"""Gebruik de uitgepakte ZIP volledig offline met exact de drie gemeten images."""

import argparse
import json
import os
from pathlib import Path
import socket
import subprocess as sp
import sys
import tempfile

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))
from imagebewijs import exporteer, gegevens
from pakket import basis, git, k, maak_zip, schrijf_hashes, sha, uitpakken


def controleer(werk, pakket, archief):
    proef = werk / "proef"
    doel = proef / "tmp" / "Studio uitgepakt"
    (proef / "home").mkdir(parents=True)
    (proef / "tmp").mkdir()
    uitpakken(pakket, doel)
    manifest = json.loads((doel / "UITGAVE.json").read_bytes())
    assert manifest["archief_sha256"] == sha(archief)
    # Het pad met spaties, het archief en de schone gebruikersmap zijn de enige eigen gegevens.
    (werk / "gebruikers").write_text(
        f"proef:x:{os.getuid()}:{os.getgid()}:Proef:/werk/home:/bin/bash\n"
    )
    (werk / "groepen").write_text(f"proef:x:{os.getgid()}:\n")
    (werk / "hosts").write_text(socket.gethostbyname("localhost") + " localhost\n")
    chrome = Path(os.environ["LDS_CHROMIUM"]).resolve(strict=True)
    opdracht = [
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
        "usr/lib",
        "/lib",
        "--symlink",
        "usr/lib64",
        "/lib64",
        "--symlink",
        "usr/bin",
        "/bin",
        "--dev",
        "/dev",
        "--proc",
        "/proc",
        "--ro-bind",
        "/etc/ld.so.cache",
        "/etc/ld.so.cache",
        "--ro-bind",
        "/etc/fonts",
        "/etc/fonts",
        "--ro-bind",
        werk / "gebruikers",
        "/etc/passwd",
        "--ro-bind",
        werk / "groepen",
        "/etc/group",
        "--ro-bind",
        werk / "hosts",
        "/etc/hosts",
        "--ro-bind",
        archief.resolve(),
        "/uitgave/Beheer en workers.tar.gz",
        "--ro-bind",
        chrome.parent,
        "/browser",
        "--ro-bind",
        Path("node_modules").resolve(),
        "/meting/node_modules",
        "--ro-bind",
        Path("tests/e2e/start.mjs").resolve(),
        "/meting/tests/e2e/start.mjs",
        "--ro-bind",
        Path("tests/integratie/start.py").resolve(),
        "/meting/start.py",
        "--bind",
        proef,
        "/werk",
        "--symlink",
        "/werk/tmp",
        "/tmp",
        "--chdir",
        "/meting",
        "--setenv",
        "PATH",
        "/usr/bin:/bin",
        "--setenv",
        "LDS_CHROMIUM",
        "/browser/" + chrome.name,
        "--setenv",
        "KETEN",
        "/werk",
        "--setenv",
        "HOME",
        "/werk/home",
        "--setenv",
        "TMPDIR",
        "/werk/tmp",
        "--setenv",
        "LANG",
        "C.UTF-8",
        "--setenv",
        "PYTHONDONTWRITEBYTECODE",
        "1",
        "python3",
        "start.py",
        "--uitgepakt",
        "/werk/tmp/Studio uitgepakt",
        "--archief",
        "/uitgave/Beheer en workers.tar.gz",
    ]
    sp.run(opdracht, check=True, timeout=220)
    print(
        "F199 PASS Uitgepakte ZIP met de beheerimage offline gestart en via HTTPS met drie workers gebruikt en afgesloten",
        flush=True,
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--archief", type=Path)
    parser.add_argument("--zip", type=Path)
    args = parser.parse_args()
    if bool(args.archief) != bool(args.zip) or os.getuid() == 0 or not __debug__:
        raise SystemExit(
            "Gebruik als gewone gebruiker met Python-controles beide bestanden of geen."
        )
    with tempfile.TemporaryDirectory(dir=k / "tmp", prefix="archiefproef-") as pad:
        werk = Path(pad)
        pakket = args.zip
        archief = args.archief
        if not pakket:
            commit = git("rev-parse", "HEAD")
            archief = werk / "beheer.tar.gz"
            exporteer(archief, gegevens(commit))
            root = werk / "inhoud"
            basis(root, commit)
            (root / "UITGAVE.json").write_text(
                json.dumps({"archief_sha256": sha(archief)})
            )
            schrijf_hashes(root)
            pakket = werk / "proef.zip"
            maak_zip(root, pakket)
        controleer(werk, pakket, archief)


if __name__ == "__main__":
    main()
