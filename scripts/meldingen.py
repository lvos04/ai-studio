#!/usr/bin/env python3
"""Vergelijk de eigen bronlijst en de drie lokale images met de Trivy-databank."""

import argparse
from collections import Counter
import datetime as dt
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess as sp
import tempfile

from imagebewijs import gegevens
import secdb

repo = Path(__file__).resolve().parents[1]
keten = Path(os.environ["KETEN"]).resolve()
cache = keten / "cache/trivy"
binair = keten / "bin/trivy"
lijsten = keten / "cache/secdb"
bron = repo / "release/bron.cdx.json"
ernst = ("CRITICAL", "HIGH", "MEDIUM", "LOW", "UNKNOWN")
omgevingen = ("Bronlijst", "Beheercontainer", "Worker", "Proefworker")


def eis(ok, tekst):
    if not ok:
        raise RuntimeError(tekst)


def sha(p):
    with p.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def opdracht(werk, *args):
    env = {k: v for k, v in os.environ.items() if not k.startswith("TRIVY_")}
    env.update(
        GOMAXPROCS="1",
        GOMEMLIMIT="540MiB",
        TMPDIR=str(keten / "tmp"),
        HOME=str(keten / "home"),
    )
    r = sp.run(
        ["nice", "-n", "10", binair, *args],
        cwd=werk,
        env=env,
        capture_output=True,
        timeout=520,
    )
    eis(
        r.returncode == 0,
        "Trivy kon de lokale bewerking niet uitvoeren. Controleer de databank en het image.",
    )
    return r.stdout


def samenvatten(nr, identiteit, data):
    eis(
        data.get("SchemaVersion") == 2 and data.get("Results"),
        "Geen herkenbare scanneruitvoer",
    )
    if nr == 0:
        catalogus = json.loads(bron.read_bytes())
        verwacht = len(catalogus["components"])
        eis(identiteit == sha(bron) and verwacht > 0, "De broninventaris is gewijzigd")
    else:
        eis(
            data.get("ArtifactType") == "container_image"
            and data["Metadata"]["ImageID"] == identiteit,
            "Andere container gescand",
        )
    totaal = 0
    typen = Counter()
    lijst = []
    binaries = set()
    for resultaat in data["Results"]:
        soort = resultaat["Type"]
        aantal = len(resultaat.get("Packages", []))
        totaal += aantal
        typen[soort] += aantal
        if soort == "gobinary" and nr:
            binaries.add(Path(resultaat["Target"]).name)
        for v in resultaat.get("Vulnerabilities", []):
            code = v["VulnerabilityID"]
            klasse = v["Severity"]
            eis(
                klasse in ernst and re.fullmatch(r"[a-zA-Z0-9._:-]{3,88}", code),
                "Onbekende vermelding",
            )
            lijst.append(
                {
                    "melding": code,
                    "ernst": klasse,
                    "type": soort,
                    "pakket": v["PkgName"],
                    "in": Path(resultaat["Target"]).name
                    if soort == "gobinary" and nr
                    else soort,
                    "versie": v.get("InstalledVersion", ""),
                    "herstelversie": v.get("FixedVersion", ""),
                    "status": v.get("Status", "unknown"),
                }
            )
    if nr == 0:
        eis(
            totaal == verwacht and {"gobinary", "node-pkg"} <= typen.keys(),
            "De scanner zag niet de volledige bronlijst",
        )
    else:
        benodigd = (
            {"forgejo", "lds-studio", "lds-kluis"},
            {"lds-worker"},
            {"forgejo-runner", "lds-proefworker"},
        )[nr - 1]
        eis(
            benodigd <= binaries and totaal > 0,
            "Een verwacht uitvoerbaar programma ontbreekt in de scan",
        )
        if nr == 1:
            eis(
                typen["alpine"] > 0
                and "gosu" not in binaries
                and data["Metadata"]["OS"]["Name"].startswith(secdb.tak[1:] + "."),
                "De vastgelegde Alpine-basis ontbreekt",
            )
            alpine = [
                p
                for r in data["Results"]
                if r["Type"] == "alpine"
                for p in r["Packages"]
            ]
            versies = {pakket["Name"]: pakket["Version"] for pakket in alpine}
            eis(
                versies.get("lds-postgresql-18") == "18.7-r1"
                and {"git", "bash", "setpriv", "tini"} <= versies.keys()
                and not ({"libxml2", "gosu"} & versies.keys()),
                "Controleer de samenstelling van de databasecontainer",
            )
    lijst.sort(
        key=lambda i: (ernst.index(i["ernst"]), i["melding"], i["pakket"], i["in"])
    )
    totaalbeeld = {
        "onderdeel": omgevingen[nr],
        "identiteit": identiteit,
        "pakketten": totaal,
        "typen": dict(typen),
        "aantal": len(lijst),
        "uniek": len({v["melding"] for v in lijst}),
        "klassen": {
            klasse: sum(v["ernst"] == klasse for v in lijst) for klasse in ernst
        },
        "met_herstelversie": sum(bool(v["herstelversie"]) for v in lijst),
        "meldingen": lijst,
    }
    if nr == 1:
        totaalbeeld["alpine"] = secdb.controleer(lijsten, identiteit, alpine)
    return totaalbeeld


def tabel(items):
    return [
        [
            "Onderdeel",
            "Pakketten",
            "Meldingen",
            "Unieke codes",
            "Kritiek",
            "Hoog",
            "Middel",
            "Laag",
            "Onbekend",
            "Met herstelversie",
        ]
    ] + [
        [
            x["onderdeel"],
            *[
                str(u)
                for u in (
                    x["pakketten"],
                    x["aantal"],
                    x["uniek"],
                    *[x["klassen"][klasse] for klasse in ernst],
                    x["met_herstelversie"],
                )
            ],
        ]
        for x in items
    ]


def tekst(data):
    items = data["invoer"]
    hoog = sum(v["klassen"]["HIGH"] for v in items)
    kritiek = sum(v["klassen"]["CRITICAL"] for v in items)
    onbekend = sum(v["klassen"]["UNKNOWN"] for v in items)
    extra = items[1]["alpine"]
    return (
        f"Trivy vergeleek de bronlijst en drie lokale images met de databank van {data['databank']['bijgewerkt'][:10]}. "
        f"Er zijn {kritiek} kritieke en {hoog} hoge versiemeldingen per pakket. Bij {onbekend} meldingen is de ernst onbekend. "
        f"De afzonderlijke controle van {extra['pakketten']} Alpine-pakketten bestond uit {extra['vergelijkingen']} versievergelijkingen met de reparatielijsten. "
        "Eén melding kan bij meerdere pakketten terugkomen. De telling zegt niet of de betrokken code tijdens gebruik bereikbaar is. "
        "Dit is een gecontroleerde inventarisatie. De uitgave blijft beperkt tot een lokaal testlab."
    )


def verslag(data):
    rijen = tabel(data["invoer"])
    extra = data["invoer"][1]["alpine"]
    bronnen = extra["bronnen"]
    regels = [
        "# Versiemeldingen in de lokale uitgave",
        "",
        tekst(data),
        "",
        f"Scanner {data['scanner']['versie']}. SHA-256 van de databank `{data['databank']['sha256']}`. "
        "De opdracht, UTC-meettijd en afsluitcode staan bij de stap `meldingen` in het testrapport.",
        "",
        "| " + " | ".join(rijen[0]) + " |",
        "|" + "---|" * len(rijen[0]),
    ]
    regels += ["| " + " | ".join(r) + " |" for r in rijen[1:]]
    regels += [
        "",
        "## Onafhankelijke pakketvergelijking",
        "",
        f"Trivy kent de onderhoudstermijn van Alpine {extra['tak']} nog niet. De [versietabel](https://alpinelinux.org/releases/) en "
        f"de [reparatielijsten](https://secdb.alpinelinux.org/{extra['tak']}/) zijn afzonderlijk beschikbaar. "
        "De pakketnamen en versies komen overeen met de lokale installatie. "
        f"Voor {extra['met_reparaties']} van de {extra['bronpakketten']} herkende Alpine-bronpakketten bevat de distributie expliciete reparatieversies. "
        "De eigen versiecontrole van Alpine vond daar geen oudere geïnstalleerde versie. "
        "Over pakketten zonder vermelding, de zelfgebouwde database en nieuwe of onbekende problemen geeft deze vergelijking geen uitsluitsel.",
        "",
        f"Opgehaald op {bronnen['opgehaald']} UTC. Het manifest bevat de controlewaarden van beide bestanden.",
        "",
        "## Opvolging",
        "",
        "* De beheerder van het testlab werkt de databank en de basispakketten vóór elk nieuw gebruik bij en herhaalt de scan. Een reparatie zonder beschikbare pakketversie blijft open.",
        "* De onderhoudsrol voor de Git-dienst volgt het eerstvolgende onderhouden releasekanaal. Ook een gemelde reparatie in een onderliggende bibliotheek moet in de daadwerkelijk gebouwde software terechtkomen.",
        "* De releasebeoordelaar controleert de status vóór iedere bredere inzet. Er is geen acceptatie van restgevaar of toestemming voor productiegebruik vastgelegd.",
        "* De scan dekt de herkende versies van de broninventaris en de in de drie lokale images aanwezige pakketten. De lokaal uit bron gebouwde database, meegeleverde voorbeelden, losse testprogramma’s en apparaatfirmware vereisen ook eigen onderhoud. Ontbrekende metadata en niet-herkende bibliotheken kunnen voor blinde vlekken zorgen.",
        "",
        "## Meldingen per pakket",
        "",
        "`Geen` bij een herstelversie betekent dat de databank voor dit pakket geen reparatieversie vermeldt. Een koppeling aan een pakket is geen bewijs van misbruik. De ruwe paden en procesomgeving zijn buiten het rapport gehouden.",
        "",
        "| Onderdeel | Code | Ernst | Pakket | Versie | Herstelversie |",
        "|---|---|---|---|---|---|",
    ]
    for x in data["invoer"]:
        for v in x["meldingen"]:
            velden = [
                x["onderdeel"] + " · " + v["in"],
                v["melding"],
                v["ernst"],
                v["pakket"],
                v["versie"],
                v["herstelversie"] or "Geen",
            ]
            regels.append(
                "| "
                + " | ".join(w.replace("|", "\\|").replace("\n", " ") for w in velden)
                + " |"
            )
    return "\n".join(regels) + "\n"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--ophalen",
        action="store_true",
        help="Haal de publieke Trivy-databank en de twee Alpine-reparatielijsten op",
    )
    args = parser.parse_args()
    eis(
        sha(binair)
        == "ced1c210b96d6c27142c6d08b2abcd5a818cc3248c9d98deb23e8f93ed39ac37",
        "Andere scanner dan de vastgelegde versie",
    )
    common = [
        "--cache-dir",
        str(cache),
        "--disable-telemetry",
        "--no-progress",
        "--skip-version-check",
    ]
    md = cache / "db/metadata.json"
    db = cache / "db/trivy.db"
    with tempfile.TemporaryDirectory(dir=keten / "tmp") as pad:
        if args.ophalen:
            opdracht(
                pad,
                "image",
                *common,
                "--download-db-only",
                "--skip-check-update",
                "--timeout",
                "6m",
            )
            secdb.ophalen(lijsten)
            print(
                "Alpine-lijsten opgehaald en Trivy-databank bijgewerkt tot",
                json.loads(md.read_bytes())["UpdatedAt"],
            )
            return
        eis(
            md.is_file() and db.is_file(),
            "Haal de databank op met python3 scripts/meldingen.py --ophalen",
        )
        info = json.loads(md.read_bytes())
        datum = dt.datetime.fromisoformat(info["UpdatedAt"])
        leeftijd = dt.datetime.now(dt.timezone.utc) - datum
        eis(
            dt.timedelta(hours=-1) <= leeftijd <= dt.timedelta(days=7),
            "Haal een recente Trivy-databank op",
        )
        controle = (db.stat().st_ino, db.stat().st_size, db.stat().st_mtime_ns)
        dbhash = sha(db)
        commit = sp.check_output(
            ["git", "rev-parse", "HEAD"], cwd=repo, text=True
        ).strip()
        images = gegevens(commit)
        instellingen = [
            *common,
            "--offline-scan",
            "--skip-db-update",
            "--skip-java-db-update",
            "--format",
            "json",
            "--list-all-pkgs",
        ]
        data = {
            "schema": "lds.meldingen/v1",
            "commit": commit,
            "scanner": {"versie": "0.77.0", "sha256": sha(binair)},
            "databank": {"bijgewerkt": info["UpdatedAt"], "sha256": dbhash},
            "invoer": [],
            "productie": "Niet vrijgegeven",
        }
        for n in range(4):
            if n == 0:
                identiteit = sha(bron)
                resultaat = opdracht(pad, "sbom", *instellingen, bron)
            else:
                identiteit = images[n - 1]["id"]
                resultaat = opdracht(
                    pad,
                    "image",
                    *instellingen,
                    "--parallel",
                    "1",
                    "--image-src",
                    "docker",
                    "--skip-check-update",
                    "--scanners",
                    "vuln",
                    identiteit,
                )
            x = samenvatten(n, identiteit, json.loads(resultaat))
            data["invoer"].append(x)
            print(
                x["onderdeel"],
                "·",
                x["pakketten"],
                "onderdelen ·",
                x["aantal"],
                "meldingen ·",
                x["klassen"]["CRITICAL"],
                "kritiek ·",
                x["klassen"]["HIGH"],
                "hoog",
                flush=True,
            )
        eis(
            controle == (db.stat().st_ino, db.stat().st_size, db.stat().st_mtime_ns)
            and json.loads(md.read_bytes()) == info,
            "Databank gewijzigd tijdens de meting",
        )
        (keten / "logs/meldingen.json").write_text(
            json.dumps(data, ensure_ascii=False, indent=2) + "\n"
        )
        (keten / "logs/MELDINGEN.md").write_text(verslag(data))
        print("Vier bron- en imagecontroles vastgelegd. Geen productievrijgave.")


if __name__ == "__main__":
    main()
