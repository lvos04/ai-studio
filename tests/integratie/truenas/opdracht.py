#!/usr/bin/env python3
"""Dien één benoemde browserhandeling in bij onze afgeschermde eigen proefsessie."""

from pathlib import Path
import argparse
import os
import re
import secrets
import sys
import json
import time


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("stap")
    parser.add_argument("--tijd", type=int, default=90)
    parser.add_argument("--laatste", action="store_true")
    a = parser.parse_args()
    lab = Path(os.environ["KETEN"]) / "tmp/truenaslab"
    assert (
        __debug__
        and lab.resolve() == lab
        and os.getuid() == lab.stat().st_uid
        and lab.stat().st_mode & 0o077 == 0
    )
    assert (lab / "omgeving").read_text() == "lds.lokale.app-proef/v1\n"
    assert re.fullmatch(r"[a-z0-9-]{2,49}", a.stap)
    mapje = lab / "uitwisseling"
    verzoek = mapje / "opdracht.json"
    antwoord = mapje / "antwoord.json"
    assert (
        mapje.resolve() == mapje
        and not antwoord.is_symlink()
        and (mapje / "beschikbaar").is_file()
    )
    nummer = secrets.token_hex(5)
    if not a.laatste:
        assert not verzoek.exists() and not verzoek.is_symlink()
        tijdelijk = mapje / ("invoer-" + nummer)
        tijdelijk.write_text(json.dumps({"stap": a.stap, "nummer": nummer}))
        tijdelijk.rename(verzoek)
    for _ in range(10 * a.tijd):
        if antwoord.exists():
            taak = json.loads(antwoord.read_bytes())
            if taak["stap"] == a.stap and (a.laatste or taak["nummer"] == nummer):
                regel = taak["resultaat"]
                for priv in (lab / "privaat").glob("*.priv"):
                    h = priv.read_text().strip()
                    if h:
                        assert h not in regel
                assert not re.search(r"\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b", regel)
                print(taak["tab"], taak["stap"], taak["duur_ms"], "ms")
                print(regel)
                sys.exit(0 if taak["ok"] else 1)
        time.sleep(0.1)
    sys.exit("Nog geen uitkomst van deze browserhandeling")


if __name__ == "__main__":
    main()
