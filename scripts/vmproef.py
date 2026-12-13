#!/usr/bin/env python3
"""Koppel de afzonderlijke proef met echte TrueNAS-middleware aan dezelfde uitgave."""

import argparse
from datetime import datetime
import json
from pathlib import Path
import re
import shutil
import stat
import tempfile

from controle import git, k, logs, schrijf, sha
from rapport import eis

FASEN = ("oud", "nieuw", "terug", "hernieuwd", "opgestart")
DOWNLOADS = ("uitleen.zip", "software.json", "bewijs.json")
ROL = ("audit", "ci", "maker")
BASIS = {
    "handelingen.jsonl",
    "webapp.jsonl",
    "begin.json",
    "workerstart.jsonl",
    "installatie.json",
    "diensten.json",
    "Installatie.webm",
    "Installatie.vtt",
    "film.json",
    "versies.json",
    *("downloads-" + t + ".json" for t in FASEN),
}
VORM = "lds.vmproef/v1"


def lees(p):
    return json.loads(p.read_bytes())


def regels(p):
    return list(map(json.loads, p.read_text().splitlines()))


def met_afdruk(r):
    return isinstance(r, str) and re.fullmatch("[a-f0-9]{64}", r)


def regelreeks(log, verwacht, naam):
    volgorde = iter(log)
    for doel in verwacht:
        eis(
            any(i == doel for i in volgorde),
            f"{naam} mist een stap op de verwachte plek ({doel})",
        )


def bestanden(mapje):
    return {
        str(p.relative_to(mapje)): sha(p)
        for p in sorted(mapje.rglob("*"))
        if p.is_file() and p != mapje / "controle.json"
    }


def rechten(rij):
    for proc, uid in {
        "tini": 0,
        "postgres": 999,
        "lds-studio": 16321,
        "forgejo": 16322,
    }.items():
        eis(
            rij.get(proc)
            == dict(
                uid=uid,
                grens=235,
                actief=235 if uid == 0 else 0,
                geen_extra_rechten=True,
            ),
            "Procescontrole ontbreekt of wijkt af voor " + proc,
        )


def versies(d, stukken, commit):
    v = lees(d / "versies.json")
    eis(set(v) == {"vorige", "studio", "web1", "web2"}, "Onbekende VM-profielen")
    for naam, r in v.items():
        eis(
            set(r) == {"digest", "commit"}
            and re.fullmatch("sha256:[a-f0-9]{64}", r["digest"])
            and re.fullmatch("[a-f0-9]{40}", r["commit"]),
            "Onjuist profiel voor " + naam,
        )
    eis(
        len({r["digest"] for r in v.values()}) == 4,
        "Er zijn vier verschillende image-indexen nodig",
    )
    register = lees(stukken / "register/register.json")
    eis(
        v["studio"] == dict(commit=commit, digest=register["digest"])
        and register["studio"] == commit,
        "Studio-image hoort bij een andere meting",
    )
    eis(v["vorige"]["commit"] != commit, "Voorganger ontbreekt")
    for naam, prefix in (("web1", ""), ("web2", "nieuw-")):
        t = lees(stukken / "webimage" / (prefix + "wizard.json"))
        eis(
            v[naam] == dict(commit=t["commit"], digest=t["digest"]),
            "Het geteste webimage komt niet uit de meetreeks",
        )
    return v


def controleer_webapp(d, stukken, v):
    metingen = regels(d / "webapp.jsonl")
    eis(len(metingen) == 3, "Verwacht twee webappversies en een terugkeer")
    for r, fase in zip(metingen, ["eerste", "tweede", "terug"], strict=True):
        prefix, naam = ("nieuw-", "web2") if fase == "tweede" else ("", "web1")
        pakket = lees(stukken / "webimage" / (prefix + "bewijs.json"))
        eis(
            r
            == dict(
                fase=fase,
                commit=pakket["commit"],
                pakket=pakket["digest"],
                image=pakket["image"]["digest"],
                breedtes=[1366, 390],
                post=405,
            )
            and r["image"] == v[naam]["digest"],
            "Afwijkend pakket, antwoord of schermformaat bij de webapp",
        )


def controleer_downloads(d, events):
    voorbeeld = lees(d / "downloads-oud.json")
    eis(
        set(voorbeeld) == {"commit", "bestanden"}
        and set(voorbeeld["bestanden"]) == set(DOWNLOADS)
        and all(met_afdruk(h) for h in voorbeeld["bestanden"].values())
        and re.fullmatch("[a-f0-9]{40}", voorbeeld["commit"]),
        "Onbekende uitgave",
    )
    begin = lees(d / "begin.json")["begin"]
    eind = voorbeeld["commit"][:8]
    eis(re.fullmatch("[a-f0-9]{8}", begin) and begin != eind, "Beginversie ontbreekt")
    for naam in FASEN:
        eis(
            lees(d / ("downloads-" + naam + ".json")) == voorbeeld,
            "Verschillende downloads na " + naam,
        )
        eis(
            any(
                e["stap"] == "drie-downloads"
                and e["fase"] == naam
                and e["vergeleken"] == (naam != "oud")
                and e["commit"] == eind
                for e in events
            ),
            "Ontbrekende browserdownload na " + naam,
        )
        if naam != "oud":
            eis(
                any(
                    e["stap"] == "bewaarproef"
                    and e["fase"] == naam
                    and e["begin"] == begin
                    and e["eind"] == eind
                    for e in events
                ),
                "Git, runner of sessie niet bevestigd na " + naam,
            )
    return voorbeeld


def verzoeken(events):
    namen = []
    for e in events:
        stap = e["stap"]
        if stap == "beeld":
            continue
        if stap == "daadwerkelijke-procesrechten":
            rechten(e)
        if stap == "verzoek-webinterface":
            stap = e["methode"]
            if stap in ("app.create", "app.update"):
                web = e.get("keuze") in ("web1", "web2")
                eis(
                    e["app"] == ("webapp" if web else "studio")
                    and e["privileged"] is False
                    and e["host_network"] is False
                    and e["apparaten"] == 0
                    and e["opslag"] == (0 if web else 1)
                    and e["poorten"] == 1,
                    "Te ruime of onvolledige installatieaanvraag",
                )
                stap += "-" + e["keuze"]
            elif stap in ("app.delete", "app.redeploy"):
                stap += "-" + e["app"]
        if stap == "app-verwijderd":
            eis(e["controles"] == 3, "Verwijderde app is niet driemaal gecontroleerd")
            stap += "-" + e["app"]
        namen.append(stap)
    regelreeks(
        namen,
        [
            "wizard-geopend",
            "app.create-vorige",
            "studio-voorganger-draait",
            "certificaat-portal-gelijk",
            "activatie-code-verwijderd",
            "git-prive-en-beschermd",
            "runner-aangemaakt",
            "vijf-stappen-wachten-op-review",
            "system.shutdown",
            "zelfde-certificaat",
            "studio-opnieuw-geopend",
            "git-beginversie-terug",
            "beoordeling-bewaard",
            "takenlijst-gebruikt",
            "proefversie-vrijgegeven",
            "drie-downloads",
            "daadwerkelijke-procesrechten",
            "app.update-studio",
            "versie-teruggelezen",
            "bewaarproef",
            "drie-downloads",
            "app.update-vorige",
            "versie-teruggelezen",
            "bewaarproef",
            "drie-downloads",
            "app.update-studio",
            "versie-teruggelezen",
            "bewaarproef",
            "drie-downloads",
            "app.create-web1",
            "webapp-bediening",
            "app.update-web2",
            "webapp-bediening",
            "app.update-web1",
            "webapp-bediening",
            "app.delete-webapp",
            "app-verwijderd-webapp",
            "app.redeploy-studio",
            "studio-opnieuw-gestart",
            "bewaarproef",
            "drie-downloads",
            "daadwerkelijke-procesrechten",
            "app.delete-studio",
            "app-verwijderd-studio",
            "app.create-studio",
            "wizard-opgenomen",
            "nieuwe-installatie-leeg",
            "app.delete-studio",
            "app-verwijderd-studio",
            "system.shutdown",
        ],
        "Bediening in TrueNAS",
    )
    eis(
        [e["keuze"] for e in events if e["stap"] == "versie-teruggelezen"]
        == ["studio", "vorige", "studio", "web2", "web1"],
        "Niet alle gebruikte image-indexen zijn in de editor teruggelezen",
    )
    eis(
        {e["rol"] for e in events if e["stap"] == "workerpakket-gedownload"}
        == set(ROL),
        "Geen drie losse workerpakketten",
    )
    eis(
        [e["fase"] for e in events if e["stap"] == "webapp-bediening"]
        == ["eerste", "tweede", "terug"],
        "Onvolledige webappbediening",
    )


def controleer_inhoud(d, stukken, commit):
    eis(
        d.resolve() == d and all(not p.is_symlink() for p in d.rglob("*")),
        "Geen symbolische koppelingen in VM-bewijs",
    )
    gebeurtenissen = regels(d / "handelingen.jsonl")
    tijd = [datetime.fromisoformat(r["utc"]) for r in gebeurtenissen]
    eis(
        tijd == sorted(tijd) and tijd[0] < tijd[-1] and all(x.tzinfo for x in tijd),
        "Ongeldige volgorde van de labproef",
    )
    namen = {r["naam"] + ".png" for r in gebeurtenissen if r["stap"] == "beeld"}
    verwacht = BASIS | {"beelden/" + naam for naam in namen}
    eis(
        set(bestanden(d)) == verwacht,
        "Ontbrekende of ongeplande bestanden in het proefverslag",
    )
    eis(
        {
            "opslag-overzicht",
            "vorige-actief",
            "studio-actief",
            "eerste-portal",
            "rollen-gekoppeld",
            "runner-wizard",
            "vijf-stappen",
            "taak-in-voorbeeld",
            "uitgave-oud",
            "na-herstart-actief",
            "git-na-herstart",
            "uitgave-hernieuwd",
            "opnieuw-leeg",
            "wis-studio-lijst",
            "wis-webapp-lijst",
        }
        | {
            f"webapp-{fase}-{maat}"
            for fase in ("eerste", "tweede", "terug")
            for maat in (390, 1366)
        }
        <= {Path(x).stem for x in namen},
        "Belangrijke schermen ontbreken",
    )
    for naam in namen:
        eis(re.fullmatch(r"[a-z0-9-]{2,52}\.png", naam), "Onverwachte schermafbeelding")
        with (d / "beelden" / naam).open("rb") as f:
            header = f.read(24)
        eis(
            header.startswith(b"\x89PNG\r\n\x1a\n")
            and (
                int.from_bytes(header[16:20], "big"),
                int.from_bytes(header[20:24], "big"),
            )
            in {(1480, 1000), (1366, 865), (390, 844)},
            "Afwijkende afbeelding in VM-proef",
        )
    verzoeken(gebeurtenissen)
    v = versies(d, stukken, commit)
    controleer_webapp(d, stukken, v)
    voorbeeld = controleer_downloads(d, gebeurtenissen)
    binnen = lees(d / "installatie.json")
    na = lees(d / "diensten.json")
    eis(
        all(r["register"] > 0 and r["afgebroken"] == 0 for r in [binnen, na])
        and binnen["catalogus"] > 0
        and binnen["git"] > 0,
        "Geen catalogus of registerverkeer in de afgescheiden omgeving",
    )
    worker = lees(stukken / "werkvm/meting.json")["worker_sha256"]
    start = regels(d / "workerstart.jsonl")
    eis(
        start
        == [
            dict(programma=worker, rollen=list(ROL), nieuw=nieuw)
            for nieuw in (True, False)
        ],
        "Ongelijke programma’s of geen herstart van de drie gekoppelde workers",
    )
    film = lees(d / "film.json")
    eis(
        film["sha256"] == sha(d / "Installatie.webm")
        and film["beelden"] >= 42
        and 11000 < film["ms"] < 245000
        and any(
            e["stap"] == "wizard-opgenomen"
            and e["ms"] == film["ms"]
            and e["aantal"] == film["beelden"]
            for e in gebeurtenissen
        )
        and (d / "Installatie.vtt").read_text().count(" --> ") == film["tekst"] >= 7,
        "De installatieopname en tijdlijn horen niet bij deze sessie",
    )
    return dict(
        schema=VORM,
        commit=commit,
        van=tijd[0].isoformat(),
        tot=tijd[-1].isoformat(),
        versie="25.10.8",
        formulier="1.4.11",
        beelden=len(namen),
        film=film,
        downloads=voorbeeld,
        images=v,
        project="Uitleen voor de wijk",
        gebeurtenissen=len(gebeurtenissen),
        bestanden=bestanden(d),
    )


def verifieer(d, stukken, commit):
    verwacht = lees(d / "controle.json")
    eis(
        verwacht == controleer_inhoud(d, stukken, commit),
        "Het VM-bewijs is gewijzigd sinds de vastlegging",
    )
    return verwacht


def verzamel(meting):
    lab = k / "tmp/truenaslab"
    eis(
        lab.resolve() == lab
        and stat.S_IMODE(lab.stat().st_mode) == 0o700
        and (lab / "omgeving").read_text() == "lds.lokale.app-proef/v1\n"
        and not (lab / "qmp.sock").exists(),
        "De eigen VM moet zijn afgesloten",
    )
    bron = lab / "meting"
    eigendom = git("rev-parse", "HEAD")
    eis(
        meting.parent == (logs / "ci").resolve()
        and re.fullmatch(eigendom[:12] + "-[a-f0-9]{8}", meting.name)
        and lees(meting / "meting.json")["commit"] == eigendom,
        "Verkeerde lokale meetreeks",
    )
    doel = logs / "truenas" / meting.name
    eis(not doel.exists(), "Er is al bewijs voor deze meetreeks")
    doel.parent.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=k / "tmp") as tmp:
        d = Path(tmp) / "bewijs"
        d.mkdir()
        for naam in BASIS - {"versies.json"}:
            bestand = bron / naam
            eis(
                bestand.resolve() == bestand and bestand.is_file(),
                "Onbekende bestandsherkomst",
            )
            shutil.copyfile(bestand, d / naam)
        for f in (bron / "beelden").iterdir():
            eis(
                f.resolve() == f
                and f.is_file()
                and re.fullmatch(r"[a-z0-9-]{2,52}\.png", f.name),
                "Onbekende afbeelding",
            )
        shutil.copytree(bron / "beelden", d / "beelden")
        profielen = lees(lab / "voorraad/keuze.json")
        data = {
            naam: {key: inhoud[key] for key in ["digest", "commit"]}
            for naam, inhoud in profielen.items()
        }
        schrijf(d / "versies.json", data)
        eis(
            git("rev-parse", data["vorige"]["commit"] + "^{commit}")
            == data["vorige"]["commit"],
            "Onbekende voorganger",
        )
        for fase in FASEN:
            mapje = lab / "privaat" / ("proefversie-" + fase)
            vergelijking = lees(d / ("downloads-" + fase + ".json"))
            for naam in DOWNLOADS:
                eis(
                    sha(mapje / naam) == vergelijking["bestanden"][naam],
                    "Onjuiste bestandssom bij " + fase,
                )
            bewijs = lees(mapje / "bewijs.json")
            eis(
                bewijs["commit"] == vergelijking["commit"]
                and bewijs["digest"] == vergelijking["bestanden"]["uitleen.zip"],
                "De gedownloade inhoud hoort bij een andere taak",
            )
        controle = controleer_inhoud(d, meting / "stukken", eigendom)
        schrijf(d / "controle.json", controle)
        verifieer(d, meting / "stukken", eigendom)
        d.rename(doel)
    print(
        f"TrueNAS {controle['versie']} · {controle['beelden']} schermbeelden, {controle['gebeurtenissen']} gebeurtenissen en 15 downloads gecontroleerd"
    )
    print(
        "Studio en de eigen webapp in de afgeschermde VM geïnstalleerd, gewisseld, bediend en verwijderd"
    )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("meting", type=Path)
    verzamel(parser.parse_args().meting.resolve())
