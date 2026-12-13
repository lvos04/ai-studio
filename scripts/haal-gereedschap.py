#!/usr/bin/env python3
"""Download uitsluitend de vastgelegde upstream-artefacten naar de ketenmap."""

import hashlib
import os
import pathlib
import shutil
import sys
import subprocess
import tarfile
import tempfile
import urllib.request

pins = {
    "forgejo": (
        "https://codeberg.org/forgejo/forgejo/releases/download/v15.0.13/forgejo-15.0.13-linux-amd64",
        "6c37fb0e4aa4525391b46c8682fa86c83efa09e1bd9fb90b0acfd6e6e01321ae",
    ),
    "postgres-bron": (
        "https://ftp.postgresql.org/pub/source/v18.7/postgresql-18.7.tar.bz2",
        "441dfae4280cae3e0425e5f876f80559fb0731c140f1aae22b3e5a54d0411bfd",
    ),
    "trivy": (
        "https://github.com/aquasecurity/trivy/releases/download/v0.77.0/trivy_0.77.0_Linux-64bit.tar.gz",
        "c9504e6ff8184b91e8e7266c84ad8538f76347f1e5488e07cb083855883cd9a6",
    ),
    "syft": (
        "https://github.com/anchore/syft/releases/download/v1.57.2/syft_1.57.2_linux_amd64.tar.gz",
        "ad92bd3ec1b94a3df01d4d0aec199afa9c42b72e86da436ff5f837914d32706b",
    ),
    "multica": (
        "https://github.com/multica-ai/multica/releases/download/v0.15.0/multica-cli-0.15.0-linux-amd64.tar.gz",
        "76bc8c7d12d272103516e3a9baae6cda901d1b6807f2066f86c2c5c0b7c73519",
    ),
    "go": (
        "https://go.dev/dl/go1.26.12.linux-amd64.tar.gz",
        "625e6b3f7170876645a980a9c5813c1bba8b3182ba2d06f002b8dcbb599b9f1f",
    ),
}


def main():
    os.umask(0o077)
    root = pathlib.Path(os.environ["KETEN"]).resolve()
    for path in ("bin", "tmp", "downloads", "cache", "tools"):
        (root / path).mkdir(mode=0o700, parents=True, exist_ok=True)
    keuze = sys.argv[1:]
    archief = None
    if keuze and keuze[0] == "--archief":
        if len(keuze) != 3:
            raise SystemExit("Vermeld het imagearchief en het uitgavemanifest.")
        archief = keuze[1:]
        keuze = ["forgejo"]
    for name in keuze or ("go", "forgejo", "forgejo-runner"):
        if name == "forgejo-runner":
            subprocess.run(
                [sys.executable, pathlib.Path(__file__).with_name("runner-bouw.py")],
                check=True,
            )
            continue
        if name not in pins:
            raise SystemExit("Onbekend hulpmiddel")
        url, digest = pins[name]
        dest = root / "downloads" / url.rsplit("/", 1)[-1]
        if dest.is_symlink():
            raise SystemExit("Een koppeling in de downloadmap is niet toegestaan.")
        if archief:
            from uit_archief import uit_archief

            uit_archief(*archief, dest, digest, root / "tmp")
        elif not dest.exists():
            with tempfile.TemporaryDirectory(dir=root / "tmp") as pad:
                part = pathlib.Path(pad) / "download"
                with (
                    urllib.request.urlopen(url, timeout=100) as response,
                    part.open("xb") as file,
                ):
                    shutil.copyfileobj(response, file)
                with part.open("rb") as file:
                    if hashlib.file_digest(file, "sha256").hexdigest() != digest:
                        raise SystemExit(f"Afwijkende SHA-256 voor {name}")
                part.replace(dest)
        with dest.open("rb") as file:
            if hashlib.file_digest(file, "sha256").hexdigest() != digest:
                raise SystemExit(f"Afwijkende SHA-256 voor {name}")
        out = root / "bin" / name
        if name == "postgres-bron":
            print("PostgreSQL · SHA-256 van het bronarchief gecontroleerd")
            continue
        if name == "go":
            with tarfile.open(dest, "r:gz") as archive:
                archive.extractall(root / "tools", filter="data")
            for cmd in ("go", "gofmt"):
                link = root / "bin" / cmd
                if not link.exists():
                    link.symlink_to(root / "tools/go/bin" / cmd)
        elif name in ("multica", "syft", "trivy"):
            with tarfile.open(dest, "r:gz") as archive:
                archive.extract(name, root / "bin", filter="data")
        else:
            if out.is_symlink():
                raise SystemExit("Geen koppelingen toegestaan voor " + name)
            if out.is_file():
                with out.open("rb") as bestand:
                    if hashlib.file_digest(bestand, "sha256").hexdigest() == digest:
                        out.chmod(0o700)
                        print(f"{name} · bestaande uitgave gecontroleerd")
                        continue
            with tempfile.TemporaryDirectory(dir=root / "tmp") as pad:
                nieuw = pathlib.Path(pad) / name
                shutil.copyfile(dest, nieuw)
                nieuw.chmod(0o700)
                nieuw.replace(out)
        out.chmod(0o700)
        print(f"{name} · SHA-256 gecontroleerd")


if __name__ == "__main__":
    main()
