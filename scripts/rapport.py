"""Maak één Nederlandstalig overzicht uit de werkelijk gemeten stappen."""

from collections import Counter
import csv
from html import escape
import json
from pathlib import Path
import re
import xml.etree.ElementTree as ET

from controle import alles, browser_hash, sha, schrijf, tests
import meldingen


titels = {
    "I-01": "Installatiewizard",
    "I-02": "Herstart en upgrade",
    "I-03": "Toegang en sessie",
    "G-01": "Repository en uitgave",
    "G-02": "Bronimport en intrekking",
    "R-01": "Runner aanmaken",
    "R-02": "Runner bijwerken en opruimen",
    "R-03": "Eenmalige koppeling",
    "A-01": "Native accountaanmelding",
    "A-02": "Externe subagent",
    "A-03": "Programmamogelijkheden",
    "A-04": "Samenwerking tussen programma’s",
    "A-05": "Uitval en limieten",
    "A-06": "Delegatie begrenzen",
    "W-01": "Van opdracht tot uitgave",
    "W-02": "Herstel zonder dubbele wijziging",
    "W-03": "Afwijzen en herstellen",
    "W-04": "Gelijktijdige bronwijziging",
    "W-05": "Bewijs per eis",
    "B-01": "Linux en Docker",
    "B-02": "Browser en preview",
    "B-03": "Windows",
    "B-04": "Virtuele opstartproef",
    "B-05": "Installatie in een testomgeving",
    "B-06": "Android",
    "B-07": "Fysieke tv-box",
    "S-01": "Rechten beheercontainer",
    "S-02": "Netwerkgrenzen",
    "S-03": "Gescheiden bevoegdheden",
    "S-04": "Onvertrouwde bron",
    "S-05": "Gebonden goedkeuring",
    "S-06": "Noodstop en herroeping",
    "S-07": "Audit en toegang",
    "O-01": "Belasting en signalen",
    "O-02": "Herstellen op lege opslag",
    "O-03": "Migratie en terugkeer",
    "O-04": "Zelfupdate blokkeren",
    "O-05": "Kosten begrenzen",
}

uitleg = {
    "LOKAAL": "Lokaal aangetoond",
    "DEELS": "Gedeeltelijk getoetst",
    "BLOCKED": "Geblokkeerd",
}

groepen = {
    "windows": "Windows bouwen",
    "media": "Mediaproef",
    "vensters": "Installatie in Wine",
    "android": "Android bouwen",
    "emulator": "Android bedienen",
    "catalogus": "Voorbeelden ondertekenen",
    "opstartbeeld": "Virtueel opstartdoel",
    "bouwen": "Studio bouwen",
    "hulpmiddelen": "Ontwikkelomgeving",
    "statisch": "Bron en contracten",
    "protocol": "Tekstcontrole",
    "hervatten": "Onderbreking van de lokale testreeks",
    "go": "Integratietests",
    "invoer": "Bronnen openen",
    "browser": "Eerste gebruikersroute",
    "belasting": "Belasting en wachttijden",
    "aanroepen": "API en taakrechten",
    "gebruik": "Normale start",
    "pakket": "Uitpakken en starten",
    "archief": "Eerste start zonder internet",
    "bewaren": "Lokale werkplaats heropenen",
    "zipbrowser": "ZIP met browsercontrole",
    "schema": "Schemacontrole",
    "onderdelen": "Afhankelijkheden",
    "race": "Gelijktijdigheid",
    "werkvm": "Worker in een VM",
    "workerwissel": "Worker bijwerken",
    "functies": "Studio bedienen",
    "browserworker": "Webrecepten en afwijkingen",
    "browserjob": "Browserproef per opdracht",
    "sjablonen": "Projectsjablonen en eigen invoervelden",
    "rondleiding": "Studio van opdracht tot download",
    "toegang": "Toetsenbord en toegankelijkheid",
    "schermdekking": "Bereik in Chromium",
    "ondertekening": "Handtekeningen",
    "import": "Import en intrekking",
    "incident": "Uitval van een worker",
    "gitstoring": "Uitval van Git",
    "webimage": "Webapp als image",
    "chromium": "Chromium",
    "firefox": "Firefox",
    "webkit": "WebKit",
    "image": "Beheer- en workerimages",
    "software": "Softwarelijsten",
    "meldingen": "Bekende versiemeldingen",
    "wizard": "Installatiewizard",
    "appwizard": "Webapp in wizard en register",
    "register": "Lokaal OCI-register",
    "afscherming": "Netwerkproeven",
    "herstel": "Kopie en herstel",
    "upgrade": "Migratie en terugkeer",
    "signaal": "Belasting en alarm",
    "webdienst": "Webapp in Docker",
    "koppelingen": "CLI-metingen",
    "cli-browser": "Koppelingen in Studio",
    "ontwerp": "Lokale ontwerpopdracht",
    "projectvraag": "Gesprek met een lokaal programma",
    "geheimen": "Geschiedenis en geheimen",
}


def eis(ok, reden):
    if not ok:
        raise ValueError(reden)


def eisen(met_vm=False):
    rows = []
    for line in Path("REQUIREMENTS.md").read_text().splitlines():
        if not re.match(r"^\| [A-Z]-\d\d \|", line):
            continue
        code, oordeel, stappen, tekst = map(str.strip, line.strip("|").split("|"))
        if code in {"I-01", "B-05"} and not met_vm:
            oordeel = "DEELS"
            tekst = (
                (
                    "De officiële wizard met gesimuleerde middleware en het afzonderlijke lokale register zijn getoetst."
                    if code == "I-01"
                    else "Studio en beide webappversies zijn afzonderlijk met Docker getest."
                )
                + " Voor deze uitgave ontbreekt een aanvullende installatiemeting in een TrueNAS-VM."
            )
        namen = stappen.split(", ") if stappen != "—" else []
        eis((namen or oordeel == "BLOCKED") and not set(namen) - set(alles), code)
        eis(oordeel in uitleg and code in titels, code)
        rows.append(
            {
                "id": code,
                "titel": titels[code],
                "oordeel": oordeel,
                "stappen": namen,
                "waarneming": tekst,
            }
        )
    eis(
        len(rows) == 38 and len({r["id"] for r in rows}) == 38,
        "Onvolledige lijst van acceptatiecriteria",
    )
    return rows


def controleer(meting, commit):
    data = json.loads((meting / "meting.json").read_bytes())
    eis(
        data["schema"] == "lds.controle/v1"
        and data.get("einde")
        and not data["gewijzigd"]
        and data["commit"] == commit,
        "Vereist een afgesloten meting op de schone eindcommit",
    )
    eis(
        data["keuze"] == alles == [x["naam"] for x in data["stappen"]],
        "Vereist alle controles in de afgesproken volgorde",
    )
    eis(set(groepen) == set(alles), "Onbekende proefgroep")
    for stap in data["stappen"]:
        naam = stap["naam"]
        eis(
            stap["commando"] == tests[naam][0]
            and stap["exitcode"] == 0
            and stap["bestand"] == naam + ".txt",
            naam,
        )
        eis(
            sha(meting / stap["bestand"]) == stap["sha256"],
            "Oorspronkelijk log wijkt af voor " + naam,
        )
        eis("stukken" in stap, "Geen inventaris bij " + naam)
        eis(
            stap["browser_hash"] == browser_hash(meting, naam),
            "Andere browserdekking bij " + naam,
        )
        for obj in stap["stukken"]:
            path = meting / obj["bestand"]
            eis(
                path.resolve().parent == meting / "stukken" / naam
                and not path.is_symlink()
                and path.stat().st_size == obj["bytes"]
                and sha(path) == obj["sha256"],
                "Gewijzigd bewijs voor " + naam,
            )
        if naam == "belasting":
            b = json.loads((meting / "stukken/belasting/belasting.json").read_bytes())
            eis(
                b["schema"] == "lds.belasting/v1"
                and [v["aangeboden"] for v in b["rondes"]] == [1, 2, 4, 8]
                and b["alarm"]["blokkade_s"] >= 60
                and b["alarm"]["standen"] == ["DRAIN", "STOP", "NORMAL"],
                "Onvolledig belastingsprofiel",
            )
            for v in b["rondes"]:
                eis(
                    v["fouten"] == 0
                    and v["gelijktijdig"]["bouw_en_verificatie"] == 1
                    and len(v["opdrachten"])
                    == v["aangeboden"]
                    == v["aangesloten_ontwerpers"]
                    and all(len(g["taken"]) == 5 for g in v["opdrachten"]),
                    "Onvolledige meting van een bouwronde",
                )
            data["belasting"] = {
                "basis": b["basis"],
                "blokkade_s": b["alarm"]["blokkade_s"],
                "rondes": [
                    {
                        k: x
                        for k, x in v.items()
                        if k not in ("opdrachten", "aanvragen_ms")
                    }
                    for v in b["rondes"]
                ],
            }
        if naam == "toegang":
            mapje = meting / "stukken" / naam
            schermen = json.loads((mapje / "toegang.json").read_bytes())
            laagste = json.loads((mapje / "contrast.json").read_bytes())["minimum"]
            data["toegang"] = {
                "schermen": len(schermen),
                "contrast": laagste,
                "onbeslist": sum(len(r["onbeslist"]) for r in schermen),
            }
        if naam == "meldingen":
            mapje = meting / "stukken" / naam
            scan = json.loads((mapje / "meldingen.json").read_bytes())
            images = next(s["images"] for s in data["stappen"] if s["naam"] == "image")
            eis(
                scan["schema"] == "lds.meldingen/v1"
                and scan["commit"] == commit
                and scan["productie"] == "Niet vrijgegeven"
                and [x["onderdeel"] for x in scan["invoer"]]
                == list(meldingen.omgevingen)
                and [x["identiteit"] for x in scan["invoer"]]
                == [sha(Path("release/bron.cdx.json"))] + [x["id"] for x in images]
                and (mapje / "MELDINGEN.md").read_text() == meldingen.verslag(scan),
                "De scanneruitvoer hoort niet bij deze software.",
            )
            oslijst = scan["invoer"][1]
            extra = oslijst["alpine"]
            eis(
                extra["tak"] == "v3.25"
                and extra["ontbrekende_reparaties"] == 0
                and extra["pakketten"] + 1
                == len(extra["installatie"])
                == oslijst["typen"]["alpine"]
                and extra["vergelijkingen"] >= extra["met_reparaties"] > 0
                and set(extra["bronnen"]) == {"main", "community", "opgehaald"}
                and scan["scanner"]["versie"] == "0.77.0",
                "De afzonderlijke pakketvergelijking ontbreekt",
            )
            for x in scan["invoer"]:
                eis(
                    x["pakketten"] > 0
                    and x["aantal"] == len(x["meldingen"]) == sum(x["klassen"].values())
                    and x["klassen"]
                    == {
                        k: sum(v["ernst"] == k for v in x["meldingen"])
                        for k in meldingen.ernst
                    }
                    and x["uniek"] == len({v["melding"] for v in x["meldingen"]}),
                    "De meldingentelling is onvolledig.",
                )
                del x["meldingen"]
            data["meldingen"] = scan
        if naam == "schermdekking":
            info = json.loads(
                (meting / "stukken" / naam / "schermdekking.json").read_bytes()
            )
            eis(
                info["schema"] == "lds.schermdekking/v1"
                and info["sha256"] == sha(Path("ui/web/assets/app.js"))
                and {
                    "browser",
                    "functies",
                    "toegang",
                    "werkvm",
                    "ontwerp",
                    "projectvraag",
                    "browserjob",
                    "bewaren",
                    "zipbrowser",
                    "sjablonen",
                    "rondleiding",
                    "herstel",
                }
                <= info["bezoeken"].keys(),
                "De browsertelling hoort niet bij deze bouw of mist een hoofdroute",
            )
            data["schermdekking"] = info["samenvatting"]
        if "junit_sha256" in stap:
            xml = meting / (naam + ".xml")
            eis(sha(xml) == stap["junit_sha256"], "Gewijzigde XML " + naam)
            root = ET.parse(xml).getroot()
            eis(
                root.tag == "testsuites"
                and int(root.get("tests")) > 0
                and all(root.get(x) == "0" for x in ("errors", "failures", "skipped")),
                "Onvolledige browsermeting " + naam,
            )
            stap["browsertests"] = int(root.get("tests"))
        if tests[naam][1]:
            eis(stap.get("contract"), "Metingen ontbreken voor " + naam)
    return data


def functies(data):
    gevonden = {}
    for stap in data["stappen"]:
        naam = stap["naam"]
        for code, titel in stap["functies"].items():
            f = gevonden.setdefault(
                code, {"id": code, "beschrijving": titel, "stappen": []}
            )
            eis(
                f["beschrijving"] == titel and naam not in f["stappen"],
                "Tegenstrijdige functiemeting " + code,
            )
            f["stappen"].append(naam)
    gesorteerd = sorted(gevonden.values(), key=lambda entry: int(entry["id"][1:]))
    verwacht = {f"F{i:02}" for i in range(1, 228)}
    eis(
        gevonden.keys() == verwacht,
        "Onverwachte functienummers " + ", ".join(sorted(gevonden.keys() ^ verwacht)),
    )
    return gesorteerd


def routes(data):
    schema = json.loads(Path("packages/contracts/openapi.json").read_bytes())
    antwoord = {}
    for pad, info in schema["paths"].items():
        for methode, o in info.items():
            if methode not in ("get", "post", "delete", "patch", "put"):
                continue
            naam = methode.upper() + " " + pad
            antwoord[naam] = {
                "bewerking": naam,
                "doel": o["summary"],
                "codes": Counter(),
                "getoetst": Counter(),
                "niet_gecontroleerd": Counter(),
                "stappen": [],
            }
    for stap in data["stappen"]:
        for run in stap.get("contract", []):
            eis(not run.get("afwijkingen"), "Contractafwijking in " + stap["naam"])
            for veld, doel in (
                ("routes", "codes"),
                ("gevalideerd", "getoetst"),
                ("niet_gecontroleerd", "niet_gecontroleerd"),
            ):
                for key, n in run[veld].items():
                    bewerking, code = key.rsplit(" ", 1)
                    eis(bewerking in antwoord and n > 0, "Onverwachte telling " + key)
                    item = antwoord[bewerking]
                    item[doel][code] += n
                    if stap["naam"] not in item["stappen"]:
                        item["stappen"].append(stap["naam"])
    ontbreekt = [
        b for b, v in antwoord.items() if not any(k.startswith("2") for k in v["codes"])
    ]
    eis(not ontbreekt, "Geen positieve controle voor " + ", ".join(ontbreekt))
    return list(antwoord.values())


def statistiek(data, rijen, proeven, api):
    telling = Counter(r["oordeel"] for r in rijen)
    return {
        "criteria": len(rijen),
        **telling,
        "functies": len(proeven),
        "api": len(api),
        "antwoorden": sum(sum(r["codes"].values()) for r in api),
        "niet_gecontroleerd": sum(sum(r["niet_gecontroleerd"].values()) for r in api),
        "stappen": len(data["stappen"]),
        "browsertests": sum(s.get("browsertests", 0) for s in data["stappen"]),
        "beelden": data.get("vmproef", {}).get("beelden", 0)
        + sum(
            p["bestand"].endswith(".png") for s in data["stappen"] for p in s["stukken"]
        ),
    }


def lijst(counter):
    return " · ".join(f"{key} × {n}" for key, n in sorted(counter.items())) or "—"


def maak_tabellen(root, proeven, api):
    with (root / "API.csv").open("w", encoding="utf-8-sig", newline="") as bestand:
        w = csv.writer(bestand, delimiter=";")
        w.writerow(
            [
                "Bewerking",
                "Doel",
                "Statuscodes",
                "Controles",
                "Niet gelezen",
                "Meetstappen",
            ]
        )
        for r in api:
            w.writerow(
                [
                    r["bewerking"],
                    r["doel"],
                    lijst(r["codes"]),
                    lijst(r["getoetst"]),
                    lijst(r["niet_gecontroleerd"]),
                    ", ".join(r["stappen"]),
                ]
            )
    regels = [
        "# Uitgevoerde functiecontroles",
        "",
        "| Nr. | Gecontroleerde handeling | Meetstappen |",
        "|---|---|---|",
    ]
    for f in proeven:
        regels.append(
            "| {} | {} | {} |".format(
                f["id"], f["beschrijving"].replace("|", r"\|"), ", ".join(f["stappen"])
            )
        )
    (root / "FUNCTIES.md").write_text("\n".join(regels) + "\n")
    schrijf(root / "functies.json", proeven)
    schrijf(root / "api.json", api)


def bereik(data):
    m = data["schermdekking"]
    hervat = data.get("onderbrekingen", [])
    info = " ".join(
        "De onderbroken meetreeks is opnieuw gestart bij "
        + x["bij"]
        + " op "
        + x["hervat"]
        + "."
        for x in hervat
    )
    if hervat:
        info += " De eerdere uitvoer van die stap telt niet mee."
    return (
        f"Chromium voerde {m['functies_geraakt']} van {m['functies']} herkende JavaScript-functies "
        f"en {m['regels_geraakt']} van {m['regels']} gekoppelde bronregels uit in de hoofdbundel van Studio. "
        "Dit telt ook hulpfuncties en reacties op gebeurtenissen. De genummerde controles beschrijven wat er in de app is getoetst."
        + (" " + info if hervat else "")
    )


def belasting(data):
    b = data["belasting"]

    def fmt(x):
        return f"{x:.2f}".replace(".", ",")

    tekst = (
        f"Het ophalen van de status had vooraf een p95 van {fmt(b['basis']['p95_ms'])} ms. "
        f"Tijdens de proef liep een afzonderlijke, synthetische video-encoder. "
        f"Na een alarm bleef nieuw zwaar werk {fmt(b['blokkade_s'])} seconden geblokkeerd. "
        "Metingen gelden voor de eigen testmachine. De geheugen- en CPU-cijfers betreffen uitsluitend het Studio-proces. "
        "P95 is de eerste waarneming op of boven het 95e percentiel. Bij minder dan twintig waarnemingen is dat het maximum."
    )
    rijen = [
        [
            "Opdrachten",
            "Ronde (s)",
            "Status p95 (ms)",
            "Wacht p95 (ms)",
            "Bouw p95 (ms)",
            "CPU (kernen)",
            "RSS-piek (MiB)",
        ]
    ]
    for v in b["rondes"]:
        rijen.append(
            [
                str(v["aangeboden"]),
                fmt(v["seconden"]),
                fmt(v["http"]["p95_ms"]),
                fmt(v["wachttijd"]["p95_ms"]),
                fmt(v["bouw"]["p95_ms"]),
                fmt(v["werkproces_cpu_kernen"]),
                fmt(v["werkproces_rss_piek_mib"]),
            ]
        )
    return tekst, rijen


def overzicht(data, samenvatting, rijen):
    n = samenvatting
    uitlegdruk, waarden = belasting(data)
    regels = [
        "# Leon Development Studio · lokaal testrapport",
        "",
        "**Experimentele uitgave 0.1.0 voor Linux x86-64.** De uitgave omvat een eigen webdienst, afzonderlijke workers, PostgreSQL, Forgejo en testprogramma’s. Er is geen vrijgave voor productie.",
        "",
        f"Broncommit `{data['commit']}`. Meetreeks in UTC van {data['begin']} tot {data['einde']}. De bron was schoon aan begin en einde. Gebruikte controleprogramma’s staan per stap bij het commando.",
        "",
        "## Wat is uitgevoerd",
        "",
        f"* {n['functies']} genummerde functiecontroles in {n['stappen']} lokale opdrachten. In de JUnit-bestanden staan {n['browsertests']} Playwright-tests. Afzonderlijke browserprogramma’s en emulatorproeven zijn buiten dat JUnit-aantal gehouden.",
        "* " + bereik(data),
        f"* De toegankelijkheidsproef omvatte {data['toegang']['schermen']} schermtoestanden zonder gemelde overtredingen. Het aantal onbesliste regelcontroles was {data['toegang']['onbeslist']}. Het kleurverloop is apart berekend, met minimaal {str(data['toegang']['contrast']).replace('.', ',')} op 1. De voorvertoning is binnen het afgeschermde frame opnieuw gecontroleerd. De mobiele inhoudslink is via het toetsenbord bediend. [Meetgegevens per scherm](bewijs/stukken/toegang/toegang.json).",
        f"* Voor elk van de {n['api']} HTTP-bewerkingen in het openbare contract is een reactie met een 2xx-status gemeten. In totaal zijn {n['antwoorden']} antwoorden geregistreerd. De negen taakgereedschappen zijn apart getoetst.",
        f"* {n['beelden']} genummerde schermbeelden. De [opname van Studio](bewijs/stukken/rondleiding/Studio.webm) volgt de takenlijst van invoer tot vrijgave. Het HTML-rapport biedt Nederlandse ondertitels. De tweede video toont de officiële installatiewizard met gesimuleerde middleware. De registratie van de runner gebruikt een echte lokale Forgejo.",
        f"* Van de {n['criteria']} criteria zijn er {n['LOKAAL']} lokaal aangetoond, {n['DEELS']} gedeeltelijk getoetst en {n['BLOCKED']} geblokkeerd. Eén criterium kan meerdere proeven nodig hebben.",
        "",
        "De lokale installatietest volgt twee uitgaven van één project door het officiële formulier met gesimuleerde middleware en een tijdelijk TLS-register. In Docker is de teller vervangen door de informatiepagina en daarna teruggezet. Beide TAR-bestanden staan in [de webappmap](bewijs/stukken/webimage/) met de bijbehorende profielen.",
        "",
        "De normale start, een eerste start zonder externe netwerkverbinding, vijf sessies van de uitgepakte werkplaats, twee sessies met de automatische browserproef, het pakket met één worker per rol, de virtuele werkgast en de upgrade zijn apart benaderd. De browser heeft onder meer een eis gekozen uit een testdocument, de webapp bediend, de uitgave beoordeeld en de werkelijke download gecontroleerd. De aanvullende tests voeren ook de gedownloade webapp in een afzonderlijke container uit.",
        "",
        "Zie [alle functiecontroles](bewijs/FUNCTIES.md), [het bereik van de browser](bewijs/stukken/schermdekking/SCHERMDEKKING.md), [de API-telling](bewijs/API.csv), [de bewijsindex](bewijs/manifest.json) en [de omgevingen](bron/COMPATIBILITY.md). De meetstappen in de tabellen verwijzen naar dezelfde namen in de bewijsindex en de logbestanden. Het HTML-rapport kan ook als los bestand worden bekeken.",
        "",
        "## Bekende versiemeldingen",
        "",
        meldingen.tekst(data["meldingen"]),
        "",
        "Zie de [meldingen per pakket en opvolging](bewijs/stukken/meldingen/MELDINGEN.md).",
        "",
        "## Lokale belasting en wachttijd",
        "",
        uitlegdruk,
        "",
        "| " + " | ".join(waarden[0]) + " |",
        "| " + " | ".join(["---:"] * len(waarden[0])) + " |",
        *["| " + " | ".join(v) + " |" for v in waarden[1:]],
        "",
        "Zie [de onderliggende metingen](bewijs/stukken/belasting/belasting.json) en de [werkwijze](bron/TESTEN.md#opdrachten-onder-belasting).",
        "",
        "## Acceptatie per criterium",
        "",
        "| ID | Beoordeling | Meetstappen | Bereik |",
        "|---|---|---|---|",
    ]
    for r in rijen:
        regels.append(
            f"| {r['id']} | {uitleg[r['oordeel']]} | {', '.join(r['stappen']) or '—'} | {r['waarneming']} |"
        )
    regels.extend(
        [
            "",
            "## Bevindingen en herhaling",
            "",
            "Bij de ontwikkeling liepen eerdere metingen vast. De onderstaande bevindingen geven aan waarom aanvullende controles zijn opgenomen. De cijfers hierboven komen alleen uit de volledige herhaling op de genoemde commit.",
            "",
            "* Na een Git-schrijfactie kon een eerste terugleesverzoek te vroeg komen. De synchronisatie wacht begrensd op de verwachte verwijzing. Een andere versie wordt geweigerd. De onderbrekingsproef stopt het eigen proces tussen Git en databasecommit en controleert één synchronisatie en één uitgave.",
            "* Het taaklog plaatste gelijktijdig aangemaakte taken in een willekeurige volgorde. Het gebruikt nu dezelfde volgorde als het taakbord. De VM-proef controleert die vijf titels en vergelijkt de leesuitvoer met de werkelijke browserdownload. Bij geopend mobiel menu is de verwijzing naar de tijdelijk geblokkeerde hoofdinhoud verborgen.",
            "* Er bleek een tijdelijk leesrecht van een eerdere taak te blijven bestaan na annulering. De dienst trekt ook dat recht in. Een extra proef vraagt de oude identiteit na intrekking opnieuw om toegang.",
            "* Het identificatienummer van een beoordeling ontbrak in het eigen bewijsbestand. Het nummer wordt nu vóór het opslaan toegekend. De test vergelijkt de opgeslagen beoordeling met de versie die bij vrijgave is gebruikt.",
            "* De projectzoeker kon na Enter opnieuw openen en de volgende klik tegenhouden. De bediening sluit nu ook bij toetsenbordinvoer. Uitval van de status- en rechtenaanvragen geeft een eigen herstelactie.",
            "* De wizard accepteerde een halve CPU, terwijl het officiële sjabloon die invoer weigerde. Het webappprofiel gebruikt één CPU. F206 controleert zowel de juiste invoer als de weigering.",
            "* Na het vervangen van de workers leek een volgende opdracht onbeschikbaar. Het vorige resultaat wachtte nog op een besluit. De werkruimte geeft nu de reden en een directe knop voor de beoordeling. F201 gebruikt die knop voordat de nieuwe bouw start.",
            "* Bij de invoering van de versiekeuze kon een pakket met een mislukte regelcontrole nog in de preview verschijnen. Webinterface en dienst toetsen nu beide het project, de versie en het bewijs van de afzonderlijke taken. F145 controleert ook het directe adres.",
            "* Het scherm Uitgaven kon vóór het verversen nog de download van een ander project tonen. De nieuwe versie opent de vrijgegeven uitgave op haar eigen identificatienummer. Een ontbrekende versie toont geen oudere download.",
            "* Bij de eerste herstelproeven in een lege VM bleek de programmaboom te groot voor de geheugenmarge. Ook de toegang tot de submappen en de naam voor de lokale verbinding verschilden van de werkende installatie. De gast controleert nu de eigen lus, gebruikt afgeschermde submappen en krijgt 3.072 MiB.",
            "* Bij het openen van een leeg document kon de tekst van een eerder bestand zichtbaar blijven. De wissel wist nu tekst en selectie. Na Ctrl+Home werkte een nieuwe selectie niet in alle browsers. F86–F88 controleren de toetsen, de ongewijzigde brontekst en de gekozen regel. F217–F221 toetsen de documentgrenzen en wat in het voorstel terechtkomt.",
            "* Als de eerste aanvraag van het logboek uitviel, kwamen ook latere gebeurtenissen niet meer binnen. F226 controleert het automatisch teruglezen en de hervatte stroom. F227 onderscheidt een onderbreking van een verlopen sessie.",
            "* Na de wissel van telefoon naar desktop kon de vaste balk de projectgegevens bedekken. De toegankelijkheidsmeting controleert hun positie na Ctrl+Home. Bij vooraf bekeken en opgeslagen plannen wacht de proef op de knop in het geopende dialoogvenster.",
            "* Vijf opdrachtregelprogramma’s konden niet starten in de meetomgeving van de beheerapp. De afzonderlijke netwerkloze controle gebruikt nu een image met de vereiste systeembibliotheek. Een programmameting verleent geen accountrechten.",
            "* Aanvankelijk kon de toetsenbordfocus buiten een open dialoog komen. De terugkeer van de focus, de namen van de bedieningselementen en de kopniveaus worden nu met het toetsenbord en de automatische schermcontrole getoetst. Kleurverloop en frame-inhoud hebben een afzonderlijke controle.",
            "* De eerdere opstartproef met Ctrl+C gaf een fout terug terwijl de testgegevens al waren verwijderd. De gewone start en de uitgepakte uitgave controleren afsluiting, processtatus en verwijdering.",
            "* Een download verscheen niet altijd als browserrespons. De browser leest dezelfde workeruitnodiging ook rechtstreeks via HTTPS en vergelijkt de bytes. Downloads en afgebroken navigaties worden afzonderlijk geteld.",
            "* De Android-proef zonder versnelling overschreed de opstarttijd. De herhaling gebruikt een aparte virtuele omgeving met KVM. Bij de UEFI-proef zijn opstarten, grafische uitvoer en toetsbediening afzonderlijk nagelopen.",
            "* Onregelmatige uitvoer van de lokale tekstprogramma’s werd afgewezen. De tekstproef controleert nu de vorm van het ontwerp en drie afzonderlijke beoordelingen. De proef onderbouwt geen algemene inhoudelijke kwaliteit.",
            "* De geheimencontrole bekeek de volledige Git-geschiedenis en een afzonderlijke bronexport. Er zijn geen uitzonderingsregels aan de scanconfiguratie toegevoegd. Een tussentijdse controle meldde twee openbare modulecontrolesommen als mogelijke sleutel. De bouw hergebruikt de 199 sommen uit de gecontroleerde oorspronkelijke bron en voegt uitsluitend de twaalf nieuwe regels toe. Er is geen scanregel aangepast en er is geen uitzondering per regel gebruikt.",
            "",
            "## Commando’s, exitcodes en laatste uitvoerregel",
            "",
            "De overkoepelende opdracht is `bash studio.sh testen --alles`. De onderstaande opdrachten draaien met de lokale testomgeving uit [TESTEN.md](bron/TESTEN.md). De meetbestanden bevatten tijdstippen, de hash van de oorspronkelijke uitvoer en de controle van de verspreide weergave.",
            "",
            "| Meetstap | Opdracht | Exitcode | Laatste niet-lege regel |",
            "|---|---|---:|---|",
        ]
    )
    for s in data["stappen"]:

        def veld(tekst):
            return tekst.replace("|", r"\|").replace("\n", " ").replace("`", "′")

        regels.append(
            f"| [{s['naam']}](bewijs/logs/{s['naam']}.txt) | `{veld(s['commando'])}` | {s['exitcode']} | {veld(s['slotregel'])} |"
        )
    regels.extend(
        [
            "",
            "## niet_gecontroleerd",
            "",
            f"De automatische contractcontrole heeft {n['niet_gecontroleerd']} reacties zonder volledig uitgelezen inhoud geregistreerd. De kolom *Niet gelezen* van de API-telling laat per bewerking de aantallen zien. Een ontvangen HTTP-status alleen bewijst de inhoud van een bestand niet. De afzonderlijke functionele downloadcontroles staan in het functieoverzicht.",
            "",
            "De volledige native Windows-installatie, fysieke apparaten, herstel op een tweede fysieke computer, productiebelasting en werkelijke accountaanmeldingen zijn niet onderzocht. Er zijn geen pullrequests, externe publicaties of externe CI-runs uitgevoerd. De Git-bundel en lokale meting vormen de afgesproken overdracht.",
            "",
            "De testrollen en automatische controles geven geen onafhankelijke menselijke risicoacceptatie. Raadpleeg [alle beperkingen](bron/KNOWN_LIMITATIONS.md) en [de acceptatiematrix](bron/REQUIREMENTS.md) voor de precieze afbakening.",
        ]
    )
    if "vmproef" in data:
        vm = data["vmproef"]
        regels.insert(
            regels.index("## Wat is uitgevoerd") + 2,
            f"* In een afzonderlijke TrueNAS-VM ({vm['versie']}, formulier {vm['formulier']}) heeft Playwright de [gewone Custom App-wizard](bewijs/truenas/Installatie.webm) bediend. Ook de herstart, de wissel van Studio, de terugkeer, twee versies van de webapp, verwijdering en een lege herinstallatie zijn daar beproefd. De drie projectdownloads kwamen op vijf meetmomenten overeen. Er zijn {vm['gebeurtenissen']} gebeurtenissen en {vm['beelden']} schermbeelden bewaard. De catalogus en het register waren lokale kopieën. [Meetgegevens en bestandscontrole](bewijs/truenas/controle.json).",
        )
        regels.insert(
            regels.index("## Wat is uitgevoerd") + 3,
            "* De wizard meldde dat het containerprofiel de optie `no-new-privileges` mist. In het draaiende systeem stond `NoNewPrivs` op 1 voor het hoofdproces en de drie diensten. Voor losse consoleprocessen en de gezondheidscontrole is dit niet vastgesteld.",
        )
    else:
        regels.append(
            "De volledige installatiecyclus via de TrueNAS-interface ontbreekt bij deze uitgave."
        )
    return "\n".join(regels) + "\n"


def maak_html(root, data, n, rijen, proeven, api):
    from base64 import b64encode
    from hashlib import sha256
    from datetime import datetime, timezone

    template = Path("packaging/rapport")
    html = (template / "weergave.html").read_text()
    script = (template / "bediening.js").read_text().replace("\r\n", "\n")
    stijl = (template / "stijl.css").read_text()
    menu = {
        "eisen": "Acceptatie",
        "functies": "Functies",
        "beelden": "Schermbeelden",
        "api": "API",
        "stappen": "Commando’s",
    }
    nav = "".join(f'<button data-kies="{k}">{v}</button>' for k, v in menu.items())
    vakken = "".join(
        f'<button data-kies="{k}" data-select="{status}">{titel}<strong>{getal}</strong></button>'
        for k, status, titel, getal in [
            ("functies", "", "Functiecontroles", n["functies"]),
            ("eisen", "LOKAAL", "Lokaal aangetoond", n["LOKAAL"]),
            ("eisen", "DEELS", "Gedeeltelijk getoetst", n["DEELS"]),
            ("eisen", "BLOCKED", "Geblokkeerd", n["BLOCKED"]),
        ]
    )
    inhoud = []

    def sectie(naam, beschrijving, regels, klasse="paneel"):
        inhoud.append(
            f'<section id="{naam}" aria-label="{menu[naam]}" hidden><p>{escape(beschrijving)}</p><div class="{klasse}">{"".join(regels)}</div></section>'
        )

    def rij(nr, titel, tekst, subtitel, status=""):
        pil = f'<span class="pil {status}">{uitleg[status]}</span>' if status else ""
        return (
            f'<div class="rij" data-rij data-status="{status}"><span class="nr">{escape(nr)}</span>'
            f'<div><div class="labelrij"><b>{escape(titel)}</b>{pil}</div>'
            + (f"<p>{escape(tekst)}</p>" if tekst else "")
            + f"<small>{escape(subtitel)}</small></div></div>"
        )

    def meting(r):
        return (
            " · ".join(groepen[k] + " (" + k + ")" for k in r["stappen"])
            or "Geen toegestane praktijkopstelling voor deze proef"
        )

    sectie(
        "eisen",
        f"De {n['criteria']} criteria uit het bouwplan. Een lokale test geldt alleen voor de omschreven omgeving.",
        [
            rij(r["id"], r["titel"], r["waarneming"], meting(r), r["oordeel"])
            for r in rijen
        ],
    )
    sectie(
        "functies",
        f"Elke regel verwijst naar een uitgevoerde controle. De Playwright-rapporten bevatten {n['browsertests']} tests. Eén test kan meerdere handelingen bevatten. Er zijn ook afzonderlijke browser-, proces- en emulatorproeven. "
        + bereik(data),
        [rij(r["id"], r["beschrijving"], "", meting(r)) for r in proeven],
    )
    sectie(
        "api",
        f"{n['api']} bewerkingen met een positieve respons. Van de {n['antwoorden']} geregistreerde antwoorden zijn {n['niet_gecontroleerd']} lichamen niet volledig gelezen door de contractcontrole. Downloads hebben daarnaast hun eigen bestandscontroles.",
        [
            rij(
                r["bewerking"].split()[0],
                r["doel"],
                r["bewerking"].split()[1],
                "Statuscodes "
                + lijst(r["codes"])
                + " · Gecontroleerd "
                + lijst(r["getoetst"])
                + " · Niet uitgelezen "
                + lijst(r["niet_gecontroleerd"]),
            )
            for r in api
        ],
    )
    opdrachten = []
    media = []
    video = None
    volgorde = [
        "browser",
        "functies",
        "browserworker",
        "sjablonen",
        "bewaren",
        "zipbrowser",
        "browserjob",
        "ondertekening",
        "workerwissel",
        "werkvm",
        "herstel",
        "wizard",
        "ontwerp",
        "projectvraag",
        "import",
        "webimage",
        "appwizard",
        "webdienst",
        "incident",
        "gitstoring",
        "cli-browser",
        "chromium",
        "firefox",
        "webkit",
        "media",
        "vensters",
        "emulator",
        "opstartbeeld",
    ]
    for s in data["stappen"]:
        naam = s["naam"]
        opdrachten.append(
            f'<details data-rij><summary>{groepen[naam]} · {naam}<span class="pil LOKAAL">Exitcode {s["exitcode"]}</span></summary>'
            f"<div><p>{escape(s['begin'])} tot {escape(s['einde'])}</p><pre>{escape(s['commando'])}</pre>"
            f"<p>Laatste regel</p><pre>{escape(s['slotregel'])}</pre>"
            f"<p>SHA-256 van het oorspronkelijke logbestand</p><code>{s['sha256']}</code></div></details>"
        )
        for bestand in s["stukken"]:
            path = root / "bewijs" / bestand["bestand"]
            if path.suffix == ".png":
                content = b64encode(path.read_bytes()).decode()
                nr, titel = path.stem.split("-", 1)
                titel = titel.replace("-", " ").capitalize()
                uitlegbeeld = groepen[naam] + " · " + titel
                media.append(
                    (
                        volgorde.index(naam),
                        int(nr.lstrip("F")),
                        f'<button class="beeld" data-rij data-zoek="{naam} {nr}">'
                        f'<img alt="{escape(uitlegbeeld)}" loading="lazy" src="data:image/png;base64,{content}">'
                        f"<span>{escape(titel)}</span><small>{groepen[naam]} · {nr}</small></button>",
                    )
                )
            if path.name == "wizard.webm":
                video = b64encode(path.read_bytes()).decode()
    sectie(
        "stappen",
        f"Alle {n['stappen']} opdrachten draaiden op dezelfde commit. Klap een opdracht open voor de exacte aanroep, de meettijd in UTC en de laatste uitvoerregel.",
        opdrachten,
        "opdrachten",
    )
    uitlegdruk, waarden = belasting(data)
    drukproef = (
        '<details class="drukproef"><summary>Lokale belasting en wachttijd</summary>'
        f'<div><p>{escape(uitlegdruk)}</p><div class="tabel" tabindex="0" role="region" aria-label="Belastingsprofiel in vier rondes">'
        "<table><thead><tr>"
        + "".join('<th scope="col">' + escape(k) + "</th>" for k in waarden[0])
        + "</tr></thead><tbody>"
        + "".join(
            "<tr>" + "".join("<td>" + escape(x) + "</td>" for x in v) + "</tr>"
            for v in waarden[1:]
        )
        + "</tbody></table></div></div></details>"
    )
    scan = data["meldingen"]
    rijen = meldingen.tabel(scan["invoer"])
    risico = (
        '<details class="risico"><summary>Bekende versiemeldingen per onderdeel</summary>'
        f'<div><p>{escape(meldingen.tekst(scan))}</p><div class="tabel" tabindex="0" role="region" aria-label="Versiemeldingen per onderdeel">'
        "<table><thead><tr>"
        + "".join('<th scope="col">' + escape(x) + "</th>" for x in rijen[0])
        + "</tr></thead><tbody>"
        + "".join(
            "<tr>" + "".join("<td>" + escape(x) + "</td>" for x in r) + "</tr>"
            for r in rijen[1:]
        )
        + "</tbody></table></div><p>Bekijk de onderliggende meldingen en de opvolging in MELDINGEN.md bij de uitgave.</p></div></details>"
    )
    inhoud[-1] = inhoud[-1].replace("</section>", risico + drukproef + "</section>")
    if "vmproef" in data:
        vmmap = root / "bewijs/truenas"
        gebeurtenissen = (
            json.loads(t)
            for t in (vmmap / "handelingen.jsonl").read_text().splitlines()
        )
        volgorde_vm = list(
            dict.fromkeys(r["naam"] for r in gebeurtenissen if r["stap"] == "beeld")
        )
        for i, bestand in enumerate(volgorde_vm, 1):
            titel = bestand.replace("-", " ").capitalize()
            content = b64encode(
                (vmmap / "beelden" / (bestand + ".png")).read_bytes()
            ).decode()
            media.append(
                (
                    len(volgorde),
                    i,
                    f'<button class="beeld" data-rij data-zoek="TrueNAS VM installatietest VM-{i:02}">'
                    f'<img alt="TrueNAS · {escape(titel)}" loading="lazy" src="data:image/png;base64,{content}">'
                    f"<span>{escape(titel)}</span><small>TrueNAS · VM-{i:02}</small></button>",
                )
            )
    eis(len(media) == n["beelden"] and video, "Ontbrekend beeldmateriaal")
    sectie(
        "beelden",
        "Open een beeld om details te bekijken. Gebruik de pijltjestoetsen om te bladeren en Escape om te sluiten.",
        [v[2] for v in sorted(media)],
        "galerij",
    )
    folder = root / "bewijs/stukken/rondleiding"
    demo = b64encode((folder / "Studio.webm").read_bytes()).decode()
    tekst = b64encode((folder / "Studio.vtt").read_bytes()).decode()
    film = (
        '<details class="film"><summary>Studio van opdracht tot download</summary>'
        "<div><p>Een project, een runner, een opdracht met een eis, de controle op twee breedtes en een vrijgave. In één sessie opgenomen na het aanmelden. Geen geluid. De Nederlandse ondertitels zijn aan of uit te zetten.</p>"
        f'<video aria-label="Studio van opdracht tot download" controls preload="none" src="data:video/webm;base64,{demo}">'
        f'<track default kind="captions" srclang="nl" label="Nederlands" src="data:text/vtt;base64,{tekst}">'
        "</video></div></details>"
        '<details class="film"><summary>Bekijk de wizardproef met gesimuleerde middleware</summary>'
        "<div><p>De video toont het invullen van de officiële interface en stopt bij de lokaal onderschepte aanvraag. De video heeft geen geluid.</p>"
        f'<video aria-label="Ingevuld formulier in het lokale testlab" controls preload="none" src="data:video/webm;base64,{video}"></video></div></details>'
    )
    if "vmproef" in data:
        opname = b64encode((vmmap / "Installatie.webm").read_bytes()).decode()
        ondertitels = b64encode((vmmap / "Installatie.vtt").read_bytes()).decode()
        film += (
            '<details class="film"><summary>Studio installeren in een tijdelijke TrueNAS-VM</summary>'
            "<div><p>Playwright bedient de gewone Custom App-wizard tot de container draait. De installatie gebruikt een eigen opslagvolume en een afgeschermd register. De schermopname begint na aanmelding en stopt vóór de activatie. Adressen zijn afgedekt.</p>"
            f'<video aria-label="Studio installeren in een TrueNAS-VM" controls preload="none" src="data:video/webm;base64,{opname}">'
            f'<track default kind="captions" srclang="nl" label="Nederlands" src="data:text/vtt;base64,{ondertitels}">'
            "</video></div></details>"
        )
    inhoud[-1] = inhoud[-1].replace(
        '<div class="galerij">', film + '<div class="galerij">', 1
    )
    moment = datetime.fromisoformat(data["einde"]).astimezone(timezone.utc)
    vervang = {
        "OMGEVING": (
            "Naast de formulierproef met gesimuleerde middleware draaide de installatie van Studio en de webapp in een afgeschermde TrueNAS-VM. De catalogus en het register waren lokale kopieën. Zoek bij Schermbeelden op ‘TrueNAS’ om de aanvullende proef te bekijken."
            if "vmproef" in data
            else "De installatiewizard is bediend met gesimuleerde middleware. De container, upgrade en terugkeer zijn apart getest. Deze uitgave bevat geen aanvullende proef in een TrueNAS-VM."
        ),
        "SCRIPT_HASH": b64encode(sha256(script.encode()).digest()).decode(),
        "CSS": stijl,
        "SCRIPT": script,
        "VAKKEN": vakken,
        "NAV": nav,
        "KORT": escape(data["commit"][:12]),
        "COMMIT": escape(data["commit"]),
        "DATUM": moment.strftime("%d-%m-%Y %H:%M UTC"),
        "SECTIES": "".join(inhoud),
    }
    html = re.sub("@([A-Z_]+)@", lambda m: vervang[m[1]], html)
    (root / "RAPPORT.html").write_text(html, encoding="utf-8", newline="\n")
