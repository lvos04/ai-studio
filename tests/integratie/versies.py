#!/usr/bin/env python3
"""Negatieve controles van de rechtstreekse pakketvergelijking, in een privékopie."""

import hashlib
import json
import os
from pathlib import Path
import shutil
import tempfile

import secdb

root = Path(os.environ["KETEN"])
data = json.loads((root / "logs/meldingen.json").read_bytes())["invoer"][1]
oud = data["alpine"]["installatie"]
img = data["identiteit"]
with tempfile.TemporaryDirectory(dir=root / "tmp", prefix="versielijsten-") as td:
    test = Path(td)
    for bron in (*secdb.bronnen, "bronnen"):
        bestand = bron + ".json"
        shutil.copyfile(root / "cache/secdb" / bestand, test / bestand)

    def weiger(labels, verwacht, pkgs=oud):
        try:
            secdb.controleer(test, img, pkgs)
        except RuntimeError as err:
            assert verwacht in str(err), err
            print("Geweigerd", labels)
            return
        raise AssertionError(labels)

    weiger("ontbrekend onderdeel", "inventaris verschillen", oud[1:])
    meta = test / "bronnen.json"
    main = test / "main.json"
    info = json.loads(meta.read_bytes())
    d = json.loads(main.read_bytes())
    next(p["pkg"] for p in d["packages"] if p["pkg"]["name"] == "git")["secfixes"][
        "999.0-r0"
    ] = ["LOKALE-PROEF"]
    main.write_bytes(json.dumps(d).encode())
    weiger("gewijzigde lijst", "gewijzigd")
    info["main"] = hashlib.sha256(main.read_bytes()).hexdigest()
    meta.write_text(json.dumps(info))
    weiger("vereiste reparatie ontbreekt", "reparaties voor git")
    info["opgehaald"] = "2020-01-01T10:00:00+00:00"
    meta.write_text(json.dumps(info))
    weiger("te oud", "Werk de Alpine-lijsten bij")
print("Vier negatieve controles van de rechtstreekse pakketvergelijking bevestigd")
