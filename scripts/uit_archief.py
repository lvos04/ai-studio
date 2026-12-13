"""Lees alleen het gepinde programma uit de bijbehorende gecontroleerde OCI-uitgave."""

from hashlib import file_digest
import json
import os
from pathlib import Path
import re
import shutil
import stat
import tarfile
import tempfile


def uit_archief(archief, manifest, uit, sha256, tmp):
    """Pak geen paden uit en installeer alleen exact de goedgekeurde bytes."""
    try:
        bewijs = json.loads(Path(manifest).read_bytes())
        verwacht = bewijs["archief_sha256"]
        if not isinstance(verwacht, str) or not re.fullmatch("[a-f0-9]{64}", verwacht):
            raise ValueError
        with (
            tempfile.TemporaryDirectory(dir=tmp) as pad,
            os.fdopen(
                os.open(archief, os.O_RDONLY | os.O_NONBLOCK | os.O_NOFOLLOW), "rb"
            ) as invoer,
        ):
            info = os.fstat(invoer.fileno())
            if not stat.S_ISREG(info.st_mode) or not 1 <= info.st_size <= 1024**3:
                raise ValueError
            # Gebruik dezelfde privé-kopie voor de controle en het lezen van de lagen.
            kopie = Path(pad) / "export"
            with kopie.open("x+b") as f:
                rest = info.st_size
                while rest:
                    stuk = invoer.read(min(2**20, rest))
                    if not stuk:
                        raise ValueError
                    f.write(stuk)
                    rest -= len(stuk)
                if invoer.read(1):
                    raise ValueError
                f.seek(0)
                if file_digest(f, "sha256").hexdigest() != verwacht:
                    raise ValueError
                f.seek(0)
                part = Path(pad) / "programma"
                vind_programma(f, part)
            with part.open("rb") as src:
                if file_digest(src, "sha256").hexdigest() != sha256:
                    raise ValueError
            part.chmod(0o600)
            part.replace(uit)
        print(
            "Forgejo uit het gecontroleerde imagearchief gelezen. Geen download nodig.",
            flush=True,
        )
    except (
        OSError,
        EOFError,
        ValueError,
        KeyError,
        TypeError,
        tarfile.TarError,
    ) as exc:
        raise SystemExit(
            "Imagearchief geweigerd. Gebruik het ongewijzigde archief bij deze ZIP."
        ) from exc


def vind_programma(invoer, part):
    # De grote lagen in deze uitgave bevatten alleen gewone tar- of gzipstromen.
    with tarfile.open(fileobj=invoer, mode="r|gz", bufsize=512 * 1024) as container:
        for obj in container:
            if not (
                obj.isreg()
                and 32 * 2**20 < obj.size < 512 * 2**20
                and re.fullmatch(r"blobs/sha256/[a-f0-9]{64}", obj.name)
            ):
                continue
            with tarfile.open(
                fileobj=container.extractfile(obj), mode="r|*", bufsize=512 * 1024
            ) as laag:
                for bestand in laag:
                    if bestand.name != "usr/local/bin/forgejo":
                        continue
                    if (
                        not bestand.isreg()
                        or not 32 * 2**20 < bestand.size < 256 * 2**20
                    ):
                        raise ValueError
                    with part.open("xb") as dest:
                        shutil.copyfileobj(
                            laag.extractfile(bestand), dest, length=2**20
                        )
