#!/usr/bin/env python3
"""Controleer Git-historie en de exacte broninhoud, ook buiten de werkmap."""

from pathlib import Path
import ipaddress
import os
import re
import subprocess as sp
import tarfile
import tempfile


def git(*args):
    return sp.check_output(["git", *args])


def historie():
    expected = re.search(
        rb'^const CommitTrailer = "(.+)"$',
        Path("internal/gitstore/git.go").read_bytes(),
        re.M,
    )[1]
    revisions = git("rev-list", "--all").decode().splitlines()
    for rev in revisions:
        body = git("show", "-s", "--format=%B", rev).rstrip(b"\n")
        if body.splitlines()[-1] != expected:
            raise RuntimeError("Verkeerde slotregel van " + rev[:12])
    print(
        f"Vaste slotregel en volledige geschiedenis gecontroleerd voor {len(revisions)} commits",
        flush=True,
    )


def controleer(root):
    count = 0
    for p in sorted(root.rglob("*")):
        r = p.relative_to(root)
        if p.is_symlink() or set(r.parts) & {
            ".git",
            ".lds",
            "node_modules",
            "__pycache__",
            "dist",
            "build",
        }:
            raise RuntimeError("Onverwacht pad in de bronset")
        if p.is_dir():
            continue
        if (
            not p.is_file()
            or p.suffix.lower()
            in {
                ".pem",
                ".key",
                ".crt",
                ".env",
                ".log",
                ".dump",
                ".db",
                ".exe",
                ".msi",
                ".apk",
                ".iso",
                ".zip",
                ".tar",
                ".bundle",
            }
            or p.name in {"identiteit", "koppelcode", "aanmelding", "startcode", ".env"}
        ):
            raise RuntimeError("Onverwacht bestand in de bronset")
        data = p.read_bytes()
        if p.suffix != ".png":
            text = data.decode("utf-8")
            # Houd echte netwerkadressen buiten de bron en documentatie. Versies in lockfiles zijn geen hosts.
            if p.name not in {"package-lock.json", "ubuntu.lock.json"}:
                for found in re.finditer(
                    r"(?<![\d.])(?:\d{1,3}\.){3}\d{1,3}(?![\d.])", text
                ):
                    try:
                        ipaddress.ip_address(found[0])
                    except ValueError:
                        continue
                    raise RuntimeError("Controleer een numeriek adres in " + str(r))
        count += 1
    sp.run(["gitleaks", "dir", "--redact", "--no-banner", str(root)], check=True)
    print(f"Afzonderlijke bronexport met {count} bestanden gecontroleerd")


if __name__ == "__main__":
    historie()
    with tempfile.TemporaryDirectory(dir=Path(os.environ["KETEN"]) / "tmp") as work:
        source = Path(work) / "bron"
        source.mkdir()
        archive = Path(work) / "bron.tar"
        sp.run(["git", "archive", "HEAD", "--output", archive], check=True)
        with tarfile.open(archive) as src:
            src.extractall(source, filter="data")
        controleer(source)
