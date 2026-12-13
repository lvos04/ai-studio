#!/usr/bin/env python3
"""Onderbreek na één synthetische stap. Houd oud materiaal uit de herhaling."""

from pathlib import Path
import tempfile
import json
from unittest.mock import patch
import controle as c


def weiger(fn, *args):
    try:
        fn(*args)
    except ValueError:
        return
    raise AssertionError("Onveilige hervatting toegestaan")


def proef():
    with (
        tempfile.TemporaryDirectory(dir=c.k / "tmp", prefix="hervat-") as pad,
        patch.object(c, "logs", Path(pad)),
    ):
        rev = "a" * 40
        d = c.logs / "ci" / (rev[:12] + "-ab123456")
        d.mkdir(parents=True)
        a, b = c.alles[:2]
        assert c.meetmap(rev, d.name) == d
        weiger(c.meetmap, rev, "../" + d.name)
        weiger(c.meetmap, "b" * 40, d.name)
        log = d / (a + ".txt")
        log.write_text("Testuitvoer\n")
        xml = d / (a + ".xml")
        xml.write_text("<testsuites/>")
        stuk = d / "stukken" / a / "voorbeeld.json"
        stuk.parent.mkdir(parents=True)
        stuk.write_text("{}")
        bereik = d / "bereik" / a / "proef.json"
        bereik.parent.mkdir(parents=True)
        bereik.write_text("[]")
        stap = {
            "naam": a,
            "commando": c.tests[a][0],
            "exitcode": 0,
            "bestand": log.name,
            "sha256": c.sha(log),
            "junit_sha256": c.sha(xml),
            "stukken": [
                {
                    "bestand": str(stuk.relative_to(d)),
                    "bytes": stuk.stat().st_size,
                    "sha256": c.sha(stuk),
                }
            ],
            "browser_hash": c.browser_hash(d, a),
        }
        staat = {
            "schema": "lds.controle/v1",
            "commit": rev,
            "gewijzigd": False,
            "keuze": c.alles,
            "stappen": [stap],
        }
        for verschil in [
            {"gewijzigd": True},
            {"commit": "b" * 40},
            {"einde": "afgesloten"},
            {"keuze": c.alles[:-1]},
            {"stappen": [{**stap, "exitcode": 1}]},
            {"stappen": [{**stap, "naam": b}]},
        ]:
            weiger(c.controleer_omgeving, d, {**staat, **verschil}, rev)
        for bestand in (log, xml, stuk, bereik):
            oud = bestand.read_bytes()
            bestand.write_bytes(oud + b" ")
            weiger(c.controleer_omgeving, d, staat, rev)
            bestand.write_bytes(oud)
        fragment = d / (b + ".txt")
        fragment.write_text("Onderbroken\n")
        code = c.sha(fragment)
        restant = d / "bereik" / b
        restant.mkdir()
        (restant / "oud.json").write_text("[]")
        c.schrijf(d / "meting.json", staat)
        resultaat = c.hervat(d, rev)
        assert not fragment.exists() and not restant.exists()
        assert resultaat["stappen"] == [stap]
        assert resultaat["onderbrekingen"][-1]["log_sha256"] == code
        assert resultaat["onderbrekingen"][-1]["bij"] == b
        assert json.loads((d / "meting.json").read_bytes()) == resultaat
        c.controleer_omgeving(d, resultaat, rev)
        print(
            "Hervatting van een onderbroken meting gecontroleerd. Twaalf ongeldige hervattingen geweigerd."
        )


if __name__ == "__main__":
    proef()
