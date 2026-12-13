"""Selecteer alleen nieuw geproduceerde, vooraf benoemde bewijsstukken per stap."""

from hashlib import file_digest
from pathlib import Path
import re
import shutil


# Alleen genummerde afbeeldingen van de gewone routes. Een foutbeeld of een
# mislukt onderzoek mag niet stilzwijgend een plaats in een release krijgen.
afbeeldingen = {
    "bewaren": ("logs/bewaren", 6),
    "zipbrowser": ("logs/zipbrowser", 5),
    "browser": ("logs/beelden", 11),
    "werkvm": ("logs/werkvm", 14),
    "workerwissel": ("logs/workerwissel", 2),
    "functies": ("logs/functies", 22),
    "browserworker": ("logs/browserworker", 8),
    "sjablonen": ("logs/sjablonen", 5),
    "browserjob": ("logs/browserjob", 3),
    "ondertekening": ("logs/ondertekening", 1),
    "import": ("logs/import", 3),
    "incident": ("logs/incident", 3),
    "gitstoring": ("logs/gitstoring", 4),
    "webimage": ("logs/webimage", 4),
    "webdienst": ("logs/webimage", 3),
    "appwizard": ("logs/appformulier", 6),
    "herstel": ("logs/beelden", 3),
    "wizard": ("logs/formulier", 5),
    "emulator": ("android", 2),
    "media": ("windows", 3),
    "vensters": ("logs/vensters", 3),
    "opstartbeeld": ("os", 5),
    "cli-browser": ("logs/cli-browser", 2),
    "ontwerp": ("logs/ontwerp", 6),
    "projectvraag": ("logs/projectvraag", 5),
    "chromium": ("logs/chromium", 2),
    "firefox": ("logs/firefox", 2),
    "webkit": ("logs/webkit", 2),
}

bestanden = {
    "archief": ["logs/browsergast/meting.json"],
    "bewaren": ["logs/bewaren/meting.json"],
    "zipbrowser": ["logs/zipbrowser/meting.json", "logs/zipbrowser/bewijs.json"],
    "browser": ["logs/proefbewijs.json", "logs/proefpakket.zip"],
    "werkvm": [
        "logs/werkvm/meting.json",
        "logs/werkvm/leesproef.json",
        "logs/proefbewijs.json",
        "logs/proefpakket.zip",
    ],
    "afscherming": ["logs/grenzen.json"],
    "belasting": ["logs/belasting.json"],
    "schermdekking": ["logs/schermdekking.json", "logs/SCHERMDEKKING.md"],
    "herstel": ["logs/herstelvm.json"],
    "browserjob": ["logs/browserjob/bewijs.json"],
    "sjablonen": ["logs/sjablonen/atelier.zip", "logs/sjablonen/atelier.json"],
    "rondleiding": [
        "logs/rondleiding/" + f
        for f in (
            "Studio.webm",
            "Studio.vtt",
            "meting.json",
            "webpakket.zip",
            "uitgiftebewijs.json",
        )
    ],
    "functies": [
        "logs/functies/projectrapport.html",
        "logs/functies/projectrapport.pdf",
    ],
    "toegang": [
        "logs/toegang/toegang.json",
        "logs/toegang/functies.json",
        "logs/toegang/contrast.json",
    ],
    "media": ["windows/functies.json"],
    "vensters": ["logs/vensters/meting.json", "logs/vensters/functies.json"],
    "emulator": ["android/meting.json"],
    "incident": ["logs/incident/meting.json"],
    "opstartbeeld": ["os/house-tv-lab.iso.sha256", "os/manifest.sha256"],
    "register": ["logs/register.json"],
    "wizard": [
        "logs/formulier/" + f for f in ("wizard.webm", "aanvraag.json", "meting.json")
    ],
    "koppelingen": [
        "logs/cli/" + f + ".json"
        for f in (
            "multica",
            "antigravity",
            "opencode",
            "openai",
            "anthropic",
            "cursor",
            "kiro",
            "copilot",
        )
    ],
    "webimage": [
        "logs/webimage/" + prefix + f
        for prefix in ("", "nieuw-")
        for f in (
            "bewijs.json",
            "software.cdx.json",
            "installatie.md",
            "wizard.json",
            "webapp.tar",
        )
    ],
    "appwizard": [
        "logs/appformulier/" + f
        for f in (
            "aanvraag.json",
            "nieuw-aanvraag.json",
            "weergave.json",
            "register.json",
        )
    ],
    "webdienst": [
        "logs/webimage/" + f
        for f in (
            "container.json",
            "container-tweede.json",
            "container-terug.json",
            "wissel.json",
        )
    ],
    "projectvraag": [
        "logs/projectvraag/" + f
        for f in ("vraag.json", "vervolg.json", "stop.json", "tweede.json")
    ],
    "ontwerp": [
        "logs/ontwerp/" + f
        for f in ("meting-0.json", "meting-1.json", "uitgiftebewijs.json")
    ],
    "meldingen": ["logs/meldingen.json", "logs/MELDINGEN.md"],
    "software": [
        "logs/software/" + f + ".cdx.json"
        for f in ("studio", "studio-worker", "studio-proef")
    ],
}
for proef in (
    "workerwissel",
    "functies",
    "browserjob",
    "sjablonen",
    "ondertekening",
    "import",
    "incident",
    "gitstoring",
    "webimage",
    "cli-browser",
    "ontwerp",
    "projectvraag",
    "chromium",
    "firefox",
    "webkit",
):
    bestanden.setdefault(proef, []).append(f"logs/{proef}/functies.json")


def verzamel(keten: Path, doel: Path, naam: str, begin: int):
    lijst = [keten / f for f in bestanden.get(naam, [])]
    if naam in afbeeldingen:
        mapnaam, minimum = afbeeldingen[naam]
        beelden = [
            p
            for p in (keten / mapnaam).glob("*.png")
            if re.fullmatch(r"F?[0-9]{2,3}-[a-z0-9-]+\.png", p.name)
            and p.stat().st_mtime_ns >= begin
        ]
        if len(beelden) < minimum:
            raise RuntimeError(
                f"Bij {naam} zijn slechts {len(beelden)} nieuwe schermbeelden vastgelegd"
            )
        lijst.extend(beelden)
    resultaat = []
    for pad in sorted(lijst):
        if (
            pad.is_symlink()
            or not pad.is_file()
            or not pad.resolve().is_relative_to(keten)
            or pad.stat().st_mtime_ns < begin
            or not pad.stat().st_size
        ):
            raise RuntimeError(
                "Ontbrekend of ouder bewijs bij " + naam + " voor " + pad.name
            )
        nieuw = doel / "stukken" / naam / pad.name
        nieuw.parent.mkdir(exist_ok=True, parents=True)
        if nieuw.exists():
            raise RuntimeError("Dubbel bewijsstuk voor " + naam)
        shutil.copyfile(pad, nieuw)
        with nieuw.open("rb") as bestand:
            identificatie = file_digest(bestand, "sha256").hexdigest()
        resultaat.append(
            {
                "bestand": nieuw.relative_to(doel).as_posix(),
                "sha256": identificatie,
                "bytes": nieuw.stat().st_size,
            }
        )
    return resultaat
