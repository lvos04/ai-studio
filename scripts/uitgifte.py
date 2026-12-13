#!/usr/bin/env python3
"""Maak een gecontroleerde lokale uitgave. Geen push, register of externe CI."""

import argparse
from datetime import datetime, timezone
from hashlib import sha256
import zipfile
import ipaddress
import json
import os
from pathlib import Path
import re
import shutil
import subprocess as sp
import tempfile

from browserpakket import CHROME, KERN
from vmproef import verifieer as verifieer_vm
from controle import git, k, logs, root, schrijf, sha
from imagebewijs import exporteer
from pakket import basis, inhoud, maak_zip, naam, schrijf_hashes, testen, versie
from rapport import (
    controleer,
    eis,
    eisen,
    functies,
    groepen,
    maak_html,
    maak_tabellen,
    overzicht,
    routes,
    statistiek,
)


def tijd():
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def openbaar(tekst):
    # Geen ruwe profielen, bestandspaden van de tester of vluchtige processoridentiteiten.
    tekst = re.sub(r"\x1b\[[0-9;?]*[a-zA-Z]", "", tekst)
    tekst = tekst.replace(str(k), "$KETEN").replace(str(root), "$REPO")
    tekst = re.sub(r"\(node:[0-9]+\)", "(node)", tekst)
    tekst = re.sub(r"\[pid=[0-9]+\]", "[lokaal proces]", tekst)

    def adres(m):
        try:
            ipaddress.ip_address(m[0])
        except ValueError:
            return m[0]
        return "[lokaal adres]"

    tekst = re.sub(r"(?<![\d.])(?:\d{1,3}\.){3}\d{1,3}(?![\d.])", adres, tekst)
    eis(
        not re.search(
            r"/home/[^/\s]+/|file://|BEGIN [A-Z ]*PRIVATE KEY|://[^\s/:]+:[^\s/]+@",
            tekst,
        ),
        "Beoordeel een lokaal pad of gevoelige invoer vóór verdere verspreiding",
    )
    return tekst


def controleer_webapps(stukken):
    beelden = stukken / "webimage"
    wizard = stukken / "appwizard"
    weergave = json.loads((wizard / "weergave.json").read_bytes())
    register = json.loads((wizard / "register.json").read_bytes())
    wissel = json.loads((stukken / "webdienst/wissel.json").read_bytes())
    fasen = wissel["fasen"]
    eis(
        wissel["schema"] == "lds.webwissel/v1"
        and [f["fase"] for f in fasen] == ["eerste", "tweede", "terug"]
        and [f["cpu"] for f in fasen] == ["0.5", "1", "1"]
        and fasen[0]["digest"] == fasen[2]["digest"] != fasen[1]["digest"]
        and fasen[0]["index"] == fasen[2]["index"] != fasen[1]["index"]
        and weergave["schema"] == "lds.formulier/v1"
        and weergave["installatie"] is False
        and len(weergave["versies"]) == 2
        and register["schema"] == "lds.webregister/v1"
        and register["tls"] == "TLSv1.3"
        and len(register["opgehaald"]) == 3
        and register["tijdelijke_tagwissel"] == fasen[1]["digest"]
        and register["tags_hersteld"] is True,
        "De proeven met de webapp komen niet overeen",
    )
    for i, prefix in enumerate(["", "nieuw-", ""]):
        fase, terug = fasen[i], register["opgehaald"][i]
        bewijs = json.loads((beelden / (prefix + "bewijs.json")).read_bytes())
        archief = beelden / (prefix + "webapp.tar")
        sbom = beelden / (prefix + "software.cdx.json")
        profiel = beelden / (prefix + "wizard.json")
        plan = json.loads(profiel.read_bytes())
        kaart = (beelden / (prefix + "installatie.md")).read_text()
        aanvraag = wizard / (prefix + "aanvraag.json")
        opgave = json.loads(aanvraag.read_bytes())["values"]["image"]
        render = weergave["versies"][i % 2]
        eis(
            bewijs["commit"] == fase["versie"] == plan["commit"]
            and bewijs["digest"] == fase["web"]
            and bewijs["checksums"].strip() == fase["index"] + "  index.html"
            and bewijs["image"]["archive_sha256"]
            == sha(archief)
            == plan["archive_sha256"]
            and bewijs["image"]["sbom_sha256"] == sha(sbom)
            and bewijs["install_profile_sha256"] == sha(profiel) == render["profiel"]
            and bewijs["image"]["digest"]
            == plan["digest"]
            == fase["digest"]
            == terug["digest"]
            and plan["published"] is False
            and all(
                plan[k] in kaart
                for k in ("commit", "archive_sha256", "tag", "repository")
            )
            and plan["repository"] == opgave["repository"] == terug["repository"]
            and plan["tag"] == opgave["tag"] == terug["tag"] + "@" + terug["digest"]
            and render["aanvraag"] == sha(aanvraag) == terug["aanvraag"]
            and render["dienst"]["image"] == opgave["repository"] + ":" + opgave["tag"]
            and render["dienst"]["privileged"] is False
            and render["dienst"]["user"] == "16324:16324"
            and render["dienst"]["deploy"]["resources"]["limits"]
            == {"cpus": "1", "memory": "128M"}
            and terug["objecten"] == 4
            and fase["exitcode"] == 0
            and fase["verwijderd"] is True
            and fase["memory_mb"] == plan["memory_mb"] == 128,
            "De uitgegeven webapp, wizard, register en gebruiksproef horen niet bij elkaar",
        )


def controleer_browsergast(linux):
    voor, na = linux["starts"]
    downloads = voor["uitgave"]
    eis(
        linux["schema"] == "lds.browsergast/v1"
        and linux["netwerkkaarten"] == 0
        and linux["werk_mib"] == 4096
        and linux["omgeving"] in ("kvm", "tcg")
        and linux["browserbestanden"]
        == {url.rsplit("/", 1)[1]: h for url, h, _ in (KERN, CHROME)}
        and [voor["start"], na["start"]] == ["eerste", "tweede"]
        and voor["controles"] == ["F213", "F214", "F215"]
        and na["controles"] == ["F216"]
        and voor["kernelstart_sha256"] != na["kernelstart_sha256"]
        and all(
            re.fullmatch(r"[a-f0-9]{64}", s["kernelstart_sha256"]) for s in (voor, na)
        )
        and na["uitgave"] == downloads
        and downloads["bytes"] > 0
        and re.fullmatch(r"[a-f0-9]{40}", downloads["commit"])
        and all(
            re.fullmatch(r"[a-f0-9]{64}", downloads[n])
            for n in ("zip", "sbom", "bewijs")
        ),
        "Ongeldige Linux-herstart of gewijzigde uitgave tijdens de offlineproef.",
    )


def controleer_programmas(pakket, stappen, commit):
    test = {s["naam"]: s for s in stappen}
    linux = test["bouwen"]["linux"]
    for programma, controle in linux.items():
        eis(
            sha(pakket / "linux" / programma) == controle,
            "Linux-bestand verschilt van de bouw",
        )
    toegang = pakket / "bewijs/stukken/toegang"
    schermen = json.loads((toegang / "toegang.json").read_bytes())
    contrast = json.loads((toegang / "contrast.json").read_bytes())
    eis(
        len(schermen) >= 42
        and len({s["naam"] for s in schermen}) == len(schermen)
        and {
            "Mobiele navigatie",
            "Tekst uit een document selecteren",
            "Inhoud van de afgeschermde preview",
            "Leessessie op telefoon",
            "Nieuw project uit een sjabloon",
            "Velden in de webapp",
            "Veldfout op telefoon",
            "Veldindeling in het plan",
        }.issubset({s["naam"] for s in schermen})
        and all(not s["uitval"] and s["regels"] > 5 for s in schermen)
        and {
            "Zoeken",
            "Nieuw project",
            "Nieuw project uit een sjabloon",
            "Runner toevoegen",
            "Veldindeling in het plan",
            "Uitvoeringsplan",
            "Opgeslagen plan",
            "Vrijgavebesluit",
        }.issubset({s["naam"] for s in schermen if s["dialoog"]})
        and all(
            (s["naam"], r)
            in {("Overzicht", "color-contrast"), ("Voorvertoning", "frame-tested")}
            for s in schermen
            for r in s["onbeslist"]
        )
        and len(contrast["verhoudingen"]) == 4
        and min(contrast["verhoudingen"]) == contrast["minimum"] >= 4.5,
        "Er ontbreekt een toegankelijkheidstoets of er is een nieuw onbeslist geval.",
    )
    gast = json.loads((pakket / "bewijs/stukken/werkvm/meting.json").read_bytes())
    eis(
        gast["worker_sha256"] == linux["lds-worker"] and gast["exitcode"] == 0,
        "Gast en meegeleverde worker verschillen",
    )
    vm = pakket / "bewijs/stukken/werkvm"
    lezing = json.loads((vm / "leesproef.json").read_bytes())
    proeve = json.loads((vm / "proefbewijs.json").read_bytes())
    with zipfile.ZipFile(vm / "proefpakket.zip") as archief:
        index = archief.read("index.html")
    eis(
        "VIJF_LEESOPDRACHTEN" in gast["stappen"]
        and lezing["schema"] == "lds.leesproef/v1"
        and lezing["commit"] == proeve["commit"]
        and lezing["pakket"] == proeve["digest"] == sha(vm / "proefpakket.zip")
        and lezing["index_sha256"] == sha256(index).hexdigest()
        and lezing["bytes"] == len(index)
        and lezing["opdrachten"]
        == [
            "ls",
            "wc -c index.html",
            "sha256sum index.html",
            "git rev-parse HEAD",
            "herbouw",
        ],
        "VM en uitgegeven webpakket verschillen.",
    )
    for ding in test["software"]["stukken"]:
        bestand = pakket / "bewijs" / ding["bestand"]
        lijst = json.loads(bestand.read_bytes())
        labels = {x["name"]: x["value"] for x in lijst["metadata"]["properties"]}
        eis(
            labels.get("syft:image:labels:org.opencontainers.image.revision") == commit,
            "Verkeerde imageversie in inventaris",
        )
    lab = pakket / "bewijs/stukken/browser"
    eis(
        sha(lab / "proefpakket.zip")
        == json.loads((lab / "proefbewijs.json").read_bytes())["digest"],
        "Voorbeelduitgave en manifest verschillen",
    )
    formulier = pakket / "bewijs/stukken/wizard"
    meting = json.loads((formulier / "meting.json").read_bytes())
    eis(
        sha(formulier / "wizard.webm") == meting["sha256_video"]
        and sha(formulier / "aanvraag.json") == meting["sha256_aanvraag"],
        "Formulierproef en bewijs wijken af",
    )
    eis(
        meting["digest"] == test["image"]["images"][0]["digest"],
        "Ander image in de wizard",
    )
    register = json.loads(
        (pakket / "bewijs/stukken/register/register.json").read_bytes()
    )
    eis(
        register["digest"] == meting["digest"]
        and register["studio"] == commit
        and register["aanvraag"]
        == json.loads((formulier / "aanvraag.json").read_bytes())["values"]["image"]
        and register["tls"] == "TLSv1.3"
        and register["onbekende_digest"] == "geweigerd",
        "De uitgave, aanvraag en het registerbewijs horen niet bij elkaar",
    )
    controleer_webapps(pakket / "bewijs/stukken")
    sjablonen = pakket / "bewijs/stukken/sjablonen"
    atelier = json.loads((sjablonen / "atelier.json").read_bytes())
    eis(
        atelier["digest"]
        == sha(sjablonen / "atelier.zip")
        == atelier["browser"]["digest"]
        and atelier["commit"] == atelier["browser"]["commit"]
        and atelier["browser"]["recipe"] == "register"
        and [f["kind"] for f in atelier["fields"]]
        == ["tekst", "bedrag", "datum", "aantal", "keuze"]
        and [f["label"] for f in atelier["fields"]]
        == ["Workshop", "Bedrag", "Datum", "Plekken", "Betaald"]
        and len(atelier["browser"]["screens"]) == 2
        and all(
            len(s["checks"]) == 13 and s["denied"] == s["errors"] == 0
            for s in atelier["browser"]["screens"]
        ),
        "Sjabloon, velden en browserbewijs van de proefapp verschillen",
    )
    sessies = json.loads((pakket / "bewijs/stukken/bewaren/meting.json").read_bytes())
    eerste = sessies["nieuw"]
    eis(
        set(sessies) == {"nieuw", "terug", "ingetrokken", "vervanging", "opvolgers"}
        and all(x == eerste for x in sessies.values())
        and eerste["bytes"] > 0
        and re.fullmatch(r"[a-f0-9]{40}", eerste["commit"])
        and all(
            re.fullmatch(r"[a-f0-9]{64}", eerste[n]) for n in ("zip", "sbom", "bewijs")
        ),
        "De uitgave is gewijzigd tussen de starts van de werkplaats.",
    )
    controleer_browsergast(
        json.loads((pakket / "bewijs/stukken/archief/meting.json").read_bytes())
    )
    optioneel = pakket / "bewijs/stukken/zipbrowser"
    met_browser = json.loads((optioneel / "meting.json").read_bytes())
    getoetst = json.loads((optioneel / "bewijs.json").read_bytes())
    browserproef = getoetst["browser"]
    eis(
        set(met_browser) == {"nieuw", "terug"}
        and met_browser["nieuw"] == met_browser["terug"]
        and met_browser["nieuw"]["bewijs"] == sha(optioneel / "bewijs.json")
        and met_browser["nieuw"]["zip"] == getoetst["digest"] == browserproef["digest"]
        and met_browser["nieuw"]["commit"]
        == getoetst["commit"]
        == browserproef["commit"]
        and browserproef["recipe"] == "pagina"
        and [s["width"] for s in browserproef["screens"]] == [1280, 390]
        and all(
            len(s["checks"]) == 6 and s["denied"] == s["errors"] == 0
            for s in browserproef["screens"]
        ),
        "De uitgave en de browsercontrole uit de uitgepakte werkplaats verschillen.",
    )
    gesprekken = pakket / "bewijs/stukken/projectvraag"
    antwoorden = [
        json.loads((gesprekken / (n + ".json")).read_bytes())
        for n in ("vraag", "vervolg", "stop", "tweede")
    ]
    vraag, vervolg, stop, tweede = antwoorden
    eis(
        all(
            a["schema"] == "lds.antwoord/v1"
            and a["data_sha256"]
            == a["program"]["dialog_sha256"]
            != a["program"]["data_sha256"]
            and a["project"] == vraag["project"]
            and a["commit"] == vraag["commit"]
            for a in antwoorden
        )
        and len({a["question"] for a in antwoorden}) == 4
        and len({a["evidence"] for a in antwoorden}) == 4
        and vraag["status"] == vervolg["status"] == tweede["status"] == "SUCCEEDED"
        and stop["status"] == "CANCELED"
        and stop["worker"] == tweede["worker"] != vraag["worker"]
        and vervolg["previous"] == vraag["question"]
        and vraag["program"] == vervolg["program"]
        and vraag["program"]["id"] != tweede["program"]["id"]
        and len(vervolg["reply"]) < len(vraag["reply"])
        and "buurtmarkt" in vervolg["reply"].lower(),
        "De vragen, de intrekking en de antwoorden horen niet bij dezelfde proef.",
    )
    demo = pakket / "bewijs/stukken/rondleiding"
    opname = json.loads((demo / "meting.json").read_bytes())
    bewijs = json.loads((demo / "uitgiftebewijs.json").read_bytes())
    eis(
        opname["video_sha256"] == sha(demo / "Studio.webm")
        and opname["bewijs_sha256"] == sha(demo / "uitgiftebewijs.json")
        and opname["pakket_sha256"]
        == sha(demo / "webpakket.zip")
        == bewijs["digest"]
        == bewijs["browser"]["digest"]
        and opname["commit"] == bewijs["commit"] == bewijs["browser"]["commit"]
        and len(opname["tijdlijn"]) == (demo / "Studio.vtt").read_text().count(" --> "),
        "Film, bijschrift, projectversie en uitgiftebewijs horen niet bij elkaar",
    )
    # Twee proeven vereisen hun eigen striktere omgeving.
    go = (pakket / "bewijs/logs/go.txt").read_text()
    overgeslagen = set(re.findall(r"^--- SKIP: (\S+)", go, re.M))
    eis(
        overgeslagen <= {"TestMulticaCLI", "TestBronnenUitPriverepositories"},
        "Extra overgeslagen Go-proef",
    )
    eis(
        "--- PASS: TestBronnenUitPriverepositories"
        in (pakket / "bewijs/logs/invoer.txt").read_text(),
        "Bronproef ontbreekt",
    )
    mei = json.loads((pakket / "bewijs/stukken/koppelingen/multica.json").read_bytes())
    eis(
        mei.get("snapshot", {}).get("lab") is True and mei["snapshot"]["issues"] == 1,
        "Multica-proef ontbreekt",
    )
    return {
        "go_uitgevoerd": len(re.findall(r"^--- PASS: ", go, re.M)),
        "apart_getoetst": {
            "TestMulticaCLI": "koppelingen",
            "TestBronnenUitPriverepositories": "invoer",
        },
    }


def bewijs(meting, pakket, data, vmproef=False):
    dest = pakket / "bewijs"
    (dest / "logs").mkdir(parents=True)
    (dest / "junit").mkdir()
    shutil.copytree(meting / "stukken", dest / "stukken")
    for s in data["stappen"]:
        naam = s["naam"]
        s["titel"] = groepen[naam]
        log = dest / "logs" / s["bestand"]
        tekst = openbaar((meting / s["bestand"]).read_text(errors="replace"))
        log.write_text(tekst)
        s["bestand"] = "logs/" + s["bestand"]
        s["sha256_origineel"] = s.pop("sha256")
        s["sha256"] = sha(log)
        s["slotregel"] = openbaar(s["slotregel"])
        eis(
            tekst.strip().splitlines()[-1].strip() == s["slotregel"],
            "Slotregel verschilt bij " + naam,
        )
        if "junit_sha256" in s:
            xml = dest / "junit" / (naam + ".xml")
            xml.write_text(openbaar((meting / xml.name).read_text()))
            s["junit_sha256_origineel"] = s.pop("junit_sha256")
            s["junit_sha256"] = sha(xml)
            s["junit"] = "junit/" + xml.name
    if vmproef:
        bron = logs / "truenas" / meting.name
        verifieer_vm(bron, dest / "stukken", data["commit"])
        shutil.copytree(bron, dest / "truenas")
        data["vmproef"] = verifieer_vm(
            dest / "truenas", dest / "stukken", data["commit"]
        )
        print(
            "Aanvullende installatieproef op TrueNAS in de VM aan de uitgave gekoppeld",
            flush=True,
        )
    rijen = eisen(met_vm=vmproef)
    proeven = functies(data)
    api = routes(data)
    n = statistiek(data, rijen, proeven, api)
    data.update(
        schema="lds.bewijs/v1",
        versie=versie,
        omgeving="Linux x86-64, eigen tijdelijke labinstanties en virtuele gasten",
        uitvoering="bash studio.sh testen --alles",
        telling=n,
        criteria=rijen,
        functies="functies.json",
        bewerkingen="api.json",
        controle=controleer_programmas(pakket, data["stappen"], data["commit"]),
        niet_gecontroleerd=[
            "Productiegebruik en externe CI",
            "Echte accountlogin, echte abonnementen en publieke publicatie",
            "Fysieke apparaten en de eigen NAS",
            "Native Windows-omgeving en Apple-platformen",
            "Externe menselijke goedkeuring",
        ],
    )
    if not vmproef:
        data["niet_gecontroleerd"].append(
            "Installatie in een TrueNAS-VM bij deze uitgave"
        )
    data["bouwplan_in_browser"] = (
        "Laatste hoofdstuk uit PDF lokaal gelezen en zonder selectie gesloten"
        in (dest / "logs/browser.txt").read_text()
    )
    maak_tabellen(dest, proeven, api)
    schrijf(dest / "manifest.json", data)
    (pakket / "RAPPORT.md").write_text(overzicht(data, n, rijen))
    maak_html(pakket, data, n, rijen, proeven, api)
    print(
        f"Rapport · {n['functies']} functies, {n['api']} API-bewerkingen, {n['criteria']} criteria en {n['beelden']} schermbeelden",
        flush=True,
    )


def maak_bundel(archief, bron, commit):
    # Alleen de beoogde lokale takken en HEAD. Geen tijdelijke Git-verwijzingen.
    sp.run(
        [
            "git",
            "bundle",
            "create",
            archief,
            "HEAD",
            "refs/heads/main",
            "refs/heads/ontwikkeling",
            "refs/heads/feasibility",
        ],
        check=True,
    )
    sp.run(["git", "bundle", "verify", archief], check=True)
    with tempfile.TemporaryDirectory(dir=k / "tmp") as pad:
        clone = Path(pad) / "controle"
        sp.run(["git", "clone", "-q", archief, clone], check=True)
        sp.run(["git", "-C", clone, "fsck", "--full", "--no-progress"], check=True)
        eis(
            git("-C", str(clone), "rev-parse", "HEAD") == commit
            and git("-C", str(clone), "branch", "--show-current") == "main",
            "Verkeerde bronversie in de bundel",
        )
        files = git("-C", str(clone), "ls-files").splitlines()
        eis(len(files) == len(list(inhoud(bron))), "Andere bestandslijst in de bundel")
        for r in files:
            eis(sha(clone / r) == sha(bron / r), "Verschillende bron in Git en ZIP")
        eis(not git("-C", str(clone), "status", "--porcelain"), "Clone niet schoon")
    print(
        f"Git-bundel geverifieerd · nieuwe kloon, volledige objectcontrole, {len(files)} bronbestanden bytegelijk",
        flush=True,
    )


def opleveren(meting, vmproef=False):
    commit = git("rev-parse", "HEAD")
    eis(
        git("branch", "--show-current") == "main" and not git("status", "--porcelain"),
        "Kies de schone lokale hoofdtak",
    )
    eis(
        meting.parent == (logs / "ci").resolve()
        and re.fullmatch(commit[:12] + r"-[0-9a-f]{8}", meting.name),
        "Verkeerde meetmap",
    )
    data = controleer(meting, commit)
    mapnaam = root / "dist" / meting.name
    eis(not mapnaam.exists(), "Deze uitgave is al aanwezig")
    mapnaam.parent.mkdir(exist_ok=True)
    lock = ["flock", os.environ["LDS_STACK_LOCK"]]
    with tempfile.TemporaryDirectory(dir=k / "tmp", prefix="overdracht-") as pad:
        pakket = Path(pad) / "inhoud"
        uit = Path(pad) / "resultaat"
        uit.mkdir()
        bundle = uit / (naam + ".bundle")
        images = uit / (naam + "-images.tar.gz")
        bronzip = uit / (naam + ".zip")
        groepen_per_stap = {s["naam"]: s for s in data["stappen"]}
        basis(pakket, commit, groepen_per_stap["bouwen"]["linux"])
        maak_bundel(bundle, pakket / "bron", commit)
        aantal = exporteer(images, groepen_per_stap["image"]["images"])
        sp.run(
            [
                "python3",
                "scripts/afhankelijkheden.py",
                "--teksten",
                pakket / "licenties",
            ],
            check=True,
        )
        bewijs(meting, pakket, data, vmproef)
        beschrijving = {
            "schema": "lds.release/v1",
            "naam": "Leon Development Studio",
            "versie": versie,
            "bereik": "Experimentele lokale uitgave",
            "commit": commit,
            "gemaakt": tijd(),
            "tijdzone": "UTC",
            "metingen": data["telling"],
            "bewijs": "bewijs/manifest.json",
            "bewijs_sha256": sha(pakket / "bewijs/manifest.json"),
            "opdracht": "bash studio.sh testen --alles",
            "images": groepen_per_stap["image"]["images"],
            "linux": groepen_per_stap["bouwen"]["linux"],
            "oci_objecten": aantal,
            "archief": images.name,
            "archief_sha256": sha(images),
            "bundel": bundle.name,
            "bundel_sha256": sha(bundle),
            "broninventaris_sha256": sha(pakket / "bron/release/bron.cdx.json"),
        }
        schrijf(pakket / "UITGAVE.json", beschrijving)
        schrijf_hashes(pakket)
        sp.run(["gitleaks", "dir", "--no-banner", "--redact", pakket], check=True)
        maak_zip(pakket, bronzip)
        testen(bronzip)
        sp.run(
            [
                *lock,
                "python3",
                "tests/integratie/offline.py",
                "--zip",
                bronzip,
                "--archief",
                images,
            ],
            check=True,
        )
        sp.run(
            [*lock, "node", "tests/e2e/rapport.mjs", pakket, uit / "Rapport.png"],
            check=True,
        )
        if vmproef:
            for opname in ("Installatie.webm", "Installatie.vtt"):
                shutil.copyfile(pakket / "bewijs/truenas" / opname, uit / opname)
        for bestand in ("RAPPORT.html", "UITGAVE.json"):
            shutil.copyfile(pakket / bestand, uit / bestand)
        for oud, nieuw in (
            ("bron/packaging/lokaal/LEESMIJ.md", "LEESMIJ.md"),
            ("bron/release/bron.cdx.json", "Bron.cdx.json"),
            ("bewijs/stukken/meldingen/MELDINGEN.md", "MELDINGEN.md"),
            ("bewijs/stukken/wizard/wizard.webm", "Wizard.webm"),
            ("bewijs/stukken/rondleiding/Studio.webm", "Studio.webm"),
            ("bewijs/stukken/rondleiding/Studio.vtt", "Studio.vtt"),
            ("bewijs/stukken/rondleiding/webpakket.zip", "Buurtmarkt.zip"),
            ("bewijs/stukken/sjablonen/atelier.zip", "Buurtatelier.zip"),
            ("bewijs/stukken/sjablonen/194-atelier-los.png", "Buurtatelier.png"),
            ("bewijs/stukken/browser/05-werkruimte.png", "Werkruimte.png"),
            ("bewijs/stukken/browser/07-mobiel.png", "Mobiel.png"),
            ("bewijs/stukken/functies/projectrapport.pdf", "Voorbeeldproject.pdf"),
        ):
            shutil.copyfile(pakket / oud, uit / nieuw)
        verwijzingen = re.findall(r"\]\(([^)]+)\)", (uit / "LEESMIJ.md").read_text())
        eis(
            len(verwijzingen) >= 10
            and all(
                Path(naam).name == naam and (uit / naam).is_file()
                for naam in verwijzingen
            ),
            "De leeswijzer verwijst naar een ontbrekend bestand",
        )
        schrijf_hashes(uit)
        sp.run(["unzip", "-tq", bronzip], check=True)
        eis(
            commit == git("rev-parse", "HEAD") and not git("status", "--porcelain"),
            "Bron tijdens oplevering gewijzigd",
        )
        shutil.copytree(uit, mapnaam)
    sp.run(["sha256sum", "--check", "--strict", "SHA256SUMS"], cwd=mapnaam, check=True)
    print(
        "Oplevermap met afzonderlijk gecontroleerde bestanden · " + mapnaam.name,
        flush=True,
    )


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "meting", type=Path, help="meetmap van de volledige lokale reeks"
    )
    parser.add_argument(
        "--vmproef",
        action="store_true",
        help="vereis het teruggelezen bewijs van de afzonderlijke testinstallatie",
    )
    args = parser.parse_args()
    opleveren(args.meting.resolve(), args.vmproef)
