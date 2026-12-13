"""Vergelijk vaste bronbytes met de gecontroleerde contracten, zonder netwerk."""

import hashlib
import json
from pathlib import Path
import subprocess
import sys


def main():
    if len(sys.argv) != 2:
        raise SystemExit("Geef de lokale bronmap van de Hub op.")
    bron = Path(sys.argv[1]).resolve(strict=True)
    pin = json.loads(Path("packages/contracts/HERKOMST.json").read_bytes())
    for pad, verwacht in pin["sha256"].items():
        inhoud = subprocess.check_output(
            ["git", "-C", bron, "show", f"{pin['commit']}:{pad}"]
        )
        if hashlib.sha256(inhoud).hexdigest() != verwacht:
            raise SystemExit("Broncontrole wijkt af voor " + pad)
    manifest = json.loads(Path("packaging/gateway/ai-studio.json").read_bytes())
    if (manifest["schema_version"], manifest["kind"], manifest["access_mode"]) != (
        1, "admin", "local_only"
    ) or manifest["name"] != "ai-studio":
        raise SystemExit("Controleer het Gateway-profiel.")
    print("Contract 1.5, herkomst van Peil en lokale Gateway-keuze gecontroleerd")


if __name__ == "__main__":
    main()
