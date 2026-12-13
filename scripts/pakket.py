#!/usr/bin/env python3
"""Maak de lokale gebruiksversie uit Git en test de volledig uitgepakte ZIP."""

from pathlib import Path, PurePosixPath
import os
import shutil
import stat
import subprocess as sp
import tarfile
import tempfile
import zipfile

from broncontrole import controleer
from controle import git, k, linux_programmas, sha
from forgejobouw import geldig


versie = "0.1.0"
naam = "Leon-Development-Studio-" + versie


def inhoud(root):
    for p in sorted(root.rglob("*")):
        if p.is_symlink() or not (p.is_dir() or p.is_file()):
            raise ValueError("Alleen mappen en gewone bestanden toegestaan")
        if p.is_file():
            r = p.relative_to(root).as_posix()
            if any(ord(x) < 32 or x == "\\" for x in r):
                raise ValueError("Niet-ondersteunde bestandsnaam")
            yield r, p


def schrijf_hashes(root):
    bestand = root / "SHA256SUMS"
    if bestand.exists():
        raise ValueError("Controlelijst bestaat al")
    inhoud_lijst = "".join(sha(p) + "  " + r + "\n" for r, p in inhoud(root))
    bestand.write_text(inhoud_lijst)
    sp.run(
        ["sha256sum", "--check", "--strict", "--quiet", bestand.name],
        cwd=root,
        check=True,
    )


def maak_zip(root, path):
    with zipfile.ZipFile(
        path, "x", compression=zipfile.ZIP_DEFLATED, compresslevel=5
    ) as z:
        for r, p in inhoud(root):
            z.write(p, r)


def uitpakken(path, doel):
    doel.mkdir(mode=0o700)
    namen = set()
    with zipfile.ZipFile(path) as z:
        for item in z.infolist():
            n = item.filename
            relative = PurePosixPath(n)
            if (
                n in namen
                or relative.as_posix() != n
                or relative.is_absolute()
                or ".." in relative.parts
                or "\\" in n
                or not stat.S_ISREG(item.external_attr >> 16)
                or item.file_size > 160 * 2**20
            ):
                raise ValueError("Onverwachte ZIP-inhoud")
            namen.add(n)
            p = doel / relative
            p.parent.mkdir(parents=True, exist_ok=True)
            with p.open("xb") as f, z.open(item) as src:
                shutil.copyfileobj(src, f)
            p.chmod(0o700 if (item.external_attr >> 16) & 0o111 else 0o600)
    sp.run(
        ["sha256sum", "--strict", "--quiet", "--check", "SHA256SUMS"],
        cwd=doel,
        check=True,
    )
    vermeld = {line[66:] for line in (doel / "SHA256SUMS").read_text().splitlines()}
    if namen != vermeld | {"SHA256SUMS"}:
        raise ValueError("De ZIP en de lijst verschillen")
    print(f"ZIP uitgepakt en nagerekend · {len(namen)} bestanden", flush=True)


def basis(root, commit, verwacht=None):
    bron = root / "bron"
    linux = root / "linux"
    bron.mkdir(mode=0o700, parents=True)
    linux.mkdir(mode=0o700)
    with tempfile.TemporaryDirectory(dir=k / "tmp") as pad:
        archive = Path(pad) / "bestanden.tar"
        sp.run(["git", "archive", commit, "--output", archive], check=True)
        with tarfile.open(archive) as inp:
            inp.extractall(bron, filter="data")
    controleer(bron)
    if not geldig(k / "bin/forgejo"):
        raise ValueError("Voor de ZIP is de gecontroleerde eigen Git-dienst vereist.")
    for n in linux_programmas:
        p = k / "bin" / n
        if (
            p.is_symlink()
            or not os.access(p, os.X_OK)
            or verwacht is not None
            and verwacht.get(n) != sha(p)
        ):
            raise ValueError("Ongemeten of gewijzigd Linux-programma " + n)
        shutil.copyfile(p, linux / n)
        (linux / n).chmod(0o700)
    if sp.check_output([linux / "lds-worker", "version"]).strip() != b"0.1.1":
        raise ValueError("De uitgave bevat niet de gemeten worker")
    shutil.copyfile(bron / "packaging/lokaal/Probeer.sh", root / "Probeer.sh")
    (root / "Probeer.sh").chmod(0o700)
    shutil.copyfile(bron / "packaging/lokaal/BEGIN_HIER.md", root / "BEGIN_HIER.md")
    (root / "BRONCOMMIT").write_text(commit + "\n")


def testen(pakket):
    with tempfile.TemporaryDirectory(dir=k / "tmp", prefix="zipproef-") as pad:
        doel = Path(pad) / "Studio uitgepakt"
        uitpakken(pakket, doel)
        # Bewust een kleine afwijking in een niet-uitvoerbaar tekstbestand.
        stuk = doel / "BRONCOMMIT"
        origineel = stuk.read_bytes()
        stuk.write_bytes(origineel + b".")
        afwijzing = sp.run(
            ["bash", "Probeer.sh"], cwd=doel, timeout=25, capture_output=True
        )
        if (
            afwijzing.returncode != 1
            or b"BRONCOMMIT" not in afwijzing.stdout
            or (doel / ".proef").exists()
        ):
            raise ValueError("Afwijkende ZIP moet vóór de start worden geweigerd")
        stuk.write_bytes(origineel)
        print(
            "F120 PASS Hash van een gewijzigd bestand blokkeert de start vóór het maken van de proefomgeving",
            flush=True,
        )
        sp.run(
            ["python3", "tests/integratie/start.py", "--uitgepakt", doel], check=True
        )
        print(
            "F121 PASS Schone ZIP gestart en bediend zonder bronbouw, drie actieve workers en schoon afgesloten",
            flush=True,
        )


def proef():
    if os.getuid() == 0 or not __debug__:
        raise SystemExit("Voer uit als gewone gebruiker met Python-controles actief")
    with tempfile.TemporaryDirectory(dir=k / "tmp") as pad:
        root = Path(pad) / "inhoud"
        basis(root, git("rev-parse", "HEAD"))
        schrijf_hashes(root)
        pakket = Path(pad) / "uitgave.zip"
        maak_zip(root, pakket)
        testen(pakket)


if __name__ == "__main__":
    proef()
