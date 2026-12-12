#!/usr/bin/env python3
"""Download uitsluitend de vastgelegde upstream-artefacten naar de ketenmap."""
import hashlib
import os
import pathlib
import shutil
import sys
import tarfile
import urllib.request

pins = {
    "forgejo": ("https://codeberg.org/forgejo/forgejo/releases/download/v15.0.13/forgejo-15.0.13-linux-amd64",
                "6c37fb0e4aa4525391b46c8682fa86c83efa09e1bd9fb90b0acfd6e6e01321ae"),
    "forgejo-runner": ("https://code.forgejo.org/forgejo/runner/releases/download/v12.13.3/forgejo-runner-12.13.3-linux-amd64",
                       "7f3cce915b922e6567272bf706d35c3b9cec6b69ed4d27340ace5cf52abdeefe"),
    "multica": ("https://github.com/multica-ai/multica/releases/download/v0.15.0/multica-cli-0.15.0-linux-amd64.tar.gz",
                "76bc8c7d12d272103516e3a9baae6cda901d1b6807f2066f86c2c5c0b7c73519"),
    "go": ("https://go.dev/dl/go1.26.12.linux-amd64.tar.gz",
           "625e6b3f7170876645a980a9c5813c1bba8b3182ba2d06f002b8dcbb599b9f1f"),
}


def main():
    os.umask(0o077)
    root = pathlib.Path(os.environ["KETEN"]).resolve()
    for path in ("bin", "tmp", "downloads", "cache", "tools"):
        (root / path).mkdir(mode=0o700, parents=True, exist_ok=True)
    for name in sys.argv[1:] or pins:
        url, digest = pins[name]
        dest = root / "downloads" / url.rsplit("/", 1)[-1]
        if not dest.exists():
            with urllib.request.urlopen(url, timeout=100) as response, dest.open("xb") as file:
                shutil.copyfileobj(response, file)
        with dest.open("rb") as file:
            if hashlib.file_digest(file, "sha256").hexdigest() != digest:
                raise SystemExit(f"Afwijkende SHA-256 voor {name}")
        out = root / "bin" / name
        if name == "go":
            with tarfile.open(dest, "r:gz") as archive:
                archive.extractall(root / "tools", filter="data")
            for cmd in ("go", "gofmt"):
                link = root / "bin" / cmd
                if not link.exists():
                    link.symlink_to(root / "tools/go/bin" / cmd)
        elif name == "multica":
            with tarfile.open(dest, "r:gz") as archive:
                archive.extract("multica", root / "bin", filter="data")
        else:
            shutil.copyfile(dest, out)
        out.chmod(0o700)
        print(f"{name} · SHA-256 gecontroleerd")


if __name__ == "__main__":
    main()
