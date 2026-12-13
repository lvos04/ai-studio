#!/usr/bin/env python3
"""Verpak alleen gecontroleerde uitvoer. De tijdelijke sleutel verlaat de bouwplek niet."""

from hashlib import sha256
import json
import os
from pathlib import Path
import shutil
import subprocess as sp
import tempfile

k = Path(os.environ["KETEN"]).resolve()
dest = Path(__file__).resolve().parents[1] / "internal/examples/pakket"
spec = [
    ("mediaproef", "windows", "MediaProef.exe"),
    ("media-installatie", "windows", "MediaProef.msi"),
    ("teller-1", "android", "proef-1.apk"),
    ("teller-2", "android", "proef-2.apk"),
]


def werk():
    os.umask(0o077)
    windows = json.loads((k / "windows/functies.json").read_bytes())
    android = json.loads((k / "android/meting.json").read_bytes())
    if [v["id"] for v in windows["stappen"]] != ["F66", "F67", "F68", "F69"] or android[
        "platform"
    ] != "Android 35":
        raise RuntimeError("Geen bewijs voor de proefset")
    proef = json.loads((k / "logs/vensters/meting.json").read_bytes())
    if (
        proef["schema"] != "lds.wine/v1"
        or proef["exe_sha256"] != windows["exe_sha256"]
        or not all(
            proef[stap] is True for stap in ("geinstalleerd", "bediend", "verwijderd")
        )
    ):
        raise RuntimeError("De mediaproef heeft geen overeenkomende installatieproef")
    controles = {
        **android["hashes"],
        "MediaProef.exe": windows["exe_sha256"],
        "MediaProef.msi": proef["msi_sha256"],
    }
    with tempfile.TemporaryDirectory(dir=k / "tmp") as pad:
        start = Path(pad)
        work = start / "publiceerbaar"
        work.mkdir()
        items = []
        for id, platform, name in spec:
            raw = (k / platform / name).read_bytes()
            h = sha256(raw).hexdigest()
            if controles[name] != h or not 1 <= len(raw) <= 16 << 20:
                raise RuntimeError("Afwijkende bouwuitvoer")
            (work / name).write_bytes(raw)
            items.append(
                {
                    "id": id,
                    "platform": platform,
                    "file": name,
                    "size": len(raw),
                    "sha256": h,
                }
            )
        index = work / "inventaris.json"
        index.write_text(
            json.dumps({"schema": "lds.examples/v1", "items": items}, indent=2) + "\n"
        )
        secret, pub = start / "privaat", work / "publiek"
        attest = k / "bin/lds-attest"
        binding = [
            "-bestand",
            index,
            "-bewijs",
            work / "inventaris.sig",
            "-doel",
            "inventaris",
        ]
        sp.run([attest, "nieuw", "-privaat", secret, "-publiek", pub], check=True)
        sp.run([attest, "onderteken", "-privaat", secret, *binding], check=True)
        secret.unlink()
        sp.run([attest, "controleer", "-publiek", pub, *binding], check=True)
        dest.mkdir(exist_ok=True)
        if dest.is_symlink():
            raise RuntimeError("Onveilige uitvoermap")
        for p in work.iterdir():
            if (dest / p.name).is_symlink():
                raise RuntimeError("Onveilige bestemming")
            shutil.copyfile(p, dest / p.name)
    print("Vier proefbestanden gebonden aan de inventaris")


if __name__ == "__main__":
    werk()
