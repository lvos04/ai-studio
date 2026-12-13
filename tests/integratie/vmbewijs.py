#!/usr/bin/env python3
"""Controleer het VM-verslag en weiger bewijs dat niet bij de uitgave hoort."""

import argparse
import json
from pathlib import Path
import shutil
import tempfile

from controle import k, logs, git
from rapport import eis
from vmproef import verifieer, controleer_inhoud, lees, regels


def proef(meting):
    commit = git("rev-parse", "HEAD")
    bron = logs / "truenas" / meting.name
    stukken = meting / "stukken"
    verifieer(bron, stukken, commit)
    aantal = 0
    with tempfile.TemporaryDirectory(dir=k / "tmp") as tmp:
        d = Path(tmp) / "bewijs"
        shutil.copytree(bron, d)

        def weiger(bestand, inhoud, reden, achteraf=False):
            nonlocal aantal
            pad = d / bestand
            origineel = pad.read_bytes()
            try:
                pad.write_bytes(inhoud)
                (verifieer if achteraf else controleer_inhoud)(d, stukken, commit)
            except ValueError as fout:
                eis(reden in str(fout), str(fout))
                aantal += 1
            else:
                raise ValueError(f"Gewijzigd VM-bewijs is geaccepteerd bij {reden}")
            finally:
                pad.write_bytes(origineel)

        def jsonproef(bestand, wijzig, reden):
            origineel = lees(d / bestand)
            wijzig(origineel)
            weiger(bestand, json.dumps(origineel).encode(), reden)

        jsonproef(
            "versies.json",
            lambda d: d["studio"].update(commit="0" * 40),
            "Studio-image",
        )
        jsonproef(
            "versies.json",
            lambda d: d["web1"].update(digest="sha256:" + "a" * 64),
            "webimage",
        )
        jsonproef(
            "downloads-terug.json",
            lambda d: d["bestanden"].update({"software.json": "f" * 64}),
            "Verschillende downloads",
        )
        jsonproef("film.json", lambda d: d.update(beelden=0), "installatieopname")
        jsonproef("diensten.json", lambda d: d.update(register=0), "registerverkeer")
        web = regels(d / "webapp.jsonl")
        web[-1]["pakket"] = web[1]["pakket"]
        weiger(
            "webapp.jsonl",
            ("\n".join(map(json.dumps, web)) + "\n").encode(),
            "Afwijkend pakket",
        )
        for stap, wijzig, reden in (
            ("app-verwijderd", {"controles": 0}, "driemaal"),
            ("daadwerkelijke-procesrechten", {"forgejo": {}}, "Procescontrole"),
            ("verzoek-webinterface", {"privileged": True}, "installatieaanvraag"),
            ("versie-teruggelezen", {"keuze": "afwijkend"}, "editor teruggelezen"),
            ("beoordeling-bewaard", {"stap": "ontbreekt"}, "beoordeling-bewaard"),
        ):
            gebeurtenissen = regels(d / "handelingen.jsonl")
            rij = next(
                r
                for r in gebeurtenissen
                if r["stap"] == stap
                and (stap != "verzoek-webinterface" or r.get("methode") == "app.create")
            )
            rij.update(wijzig)
            weiger(
                "handelingen.jsonl",
                ("\n".join(map(json.dumps, gebeurtenissen)) + "\n").encode(),
                reden,
            )
        foto = "beelden/opnieuw-leeg.png"
        weiger(foto, (d / foto).read_bytes() + b"gewijzigd", "gewijzigd sinds", True)
        verifieer(d, stukken, commit)
    eis(aantal == 12, "Onvolledige negatieve controles")
    print(
        "Twaalf afwijkingen in VM-bewijs geweigerd. De ongewijzigde set vóór en na de proeven geverifieerd."
    )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("meting", type=Path)
    proef(parser.parse_args().meting.resolve())
