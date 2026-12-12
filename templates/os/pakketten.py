#!/usr/bin/env python3
"""Pak gepinde hulpmiddelen als gewone gebruiker alleen uit in de ketenmap."""

import json
import hashlib
import urllib.request
from pathlib import Path
import subprocess
import os

keten = Path(os.environ["KETEN"]).resolve()
target = keten / "tools" / "virt"
target.mkdir(parents=True, exist_ok=True)
pins = json.loads(Path(__file__).with_name("ubuntu.lock.json").read_text())
for name, item in pins.items():
    path = keten / "downloads" / item["url"].split("/")[-1]
    if not path.exists():
        path.parent.mkdir(parents=True, exist_ok=True)
        with urllib.request.urlopen(item["url"], timeout=90) as r:
            path.write_bytes(r.read(36000000))
    if hashlib.sha256(path.read_bytes()).hexdigest() != item["sha256"]:
        raise SystemExit("Afwijkende pakketdigest")
    subprocess.run(["dpkg-deb", "--extract", path, target], check=True)
    print(name, "gecontroleerd")
