"""Controleer de Alpine-pakketten ook rechtstreeks tegen de twee reparatielijsten."""

import datetime as dt
import hashlib
import json
import re
import subprocess as sp
from pathlib import Path
from urllib.request import urlopen


tak = "v3.25"
bronnen = ("main", "community")


def eis(ok, reden):
    if not ok:
        raise RuntimeError(reden)


def inhoud(naam, raw):
    d = json.loads(raw)
    eis(
        d["distroversion"] == tak
        and d["reponame"] == naam
        and "x86_64" in d["archs"]
        and len(d["packages"]) > 0,
        "Verkeerde Alpine-reparatielijst",
    )
    return {p["pkg"]["name"]: p["pkg"]["secfixes"] for p in d["packages"]}


def ophalen(mapje):
    mapje = Path(mapje)
    mapje.mkdir(exist_ok=True, parents=True)
    voor = {}
    for naam in bronnen:
        url = f"https://secdb.alpinelinux.org/{tak}/{naam}.json"
        with urlopen(url, timeout=40) as antwoord:
            eis(antwoord.url == url, "Onverwachte omleiding van Alpine")
            raw = antwoord.read(4 << 20)
        inhoud(naam, raw)
        voor[naam] = raw
    info = {"opgehaald": dt.datetime.now(dt.timezone.utc).isoformat(timespec="seconds")}
    for naam, raw in voor.items():
        (mapje / (naam + ".json")).write_bytes(raw)
        info[naam] = hashlib.sha256(raw).hexdigest()
    (mapje / "bronnen.json").write_text(json.dumps(info) + "\n")


def controleer(mapje, identiteit, pakketten):
    # De scanner kent de einddatum van deze tak nog niet. Gebruik daarnaast de
    # versievolgorde van de distributie en de werkelijk geïnstalleerde namen.
    eis(re.fullmatch("sha256:[a-f0-9]{64}", identiteit), "Ongeldige image-identiteit")
    mapje = Path(mapje)
    info = json.loads((mapje / "bronnen.json").read_bytes())
    leeftijd = dt.datetime.now(dt.timezone.utc) - dt.datetime.fromisoformat(
        info["opgehaald"]
    )
    eis(
        dt.timedelta(hours=-1) <= leeftijd <= dt.timedelta(days=7),
        "Werk de Alpine-lijsten bij",
    )
    basis = {}
    for p in pakketten:
        if p["Name"] != "lds-postgresql-18":
            eis(p["SrcVersion"] == p["Version"], "Afwijkende versie van het bronpakket")
            basis[p["Name"]] = (p["SrcName"], p["SrcVersion"])
    eis(
        len(basis) == len(pakketten) - 1 and len(basis) > 0,
        "Een Alpine-pakket ontbreekt",
    )
    paren = set()
    geraakt = set()
    for naam in bronnen:
        raw = (mapje / (naam + ".json")).read_bytes()
        eis(
            hashlib.sha256(raw).hexdigest() == info[naam],
            "De reparatielijst is gewijzigd",
        )
        reparaties = inhoud(naam, raw)
        for bron, versie in basis.values():
            for hersteld in reparaties.get(bron, {}):
                paren.add((bron, versie, hersteld))
                geraakt.add(bron)
    eis(
        {"bash", "git", "openssl", "util-linux"} <= geraakt,
        "Ontbrekende pakketten in Alpine-overzicht",
    )
    regels = ["1.0-r0 1.0-r1", "1.0-r1 1.0-r1", "1.0-r1 1.0-r0"]
    for _, huidig, hersteld in sorted(paren):
        eis(
            all(re.fullmatch(r"[a-zA-Z0-9._+-]{1,48}", v) for v in (huidig, hersteld)),
            "Ongeldige versie",
        )
        regels.append(huidig + " " + hersteld)
    # Geen volumes, netwerk, Linux-bevoegdheden, variabele shellcode of nieuwe images.
    r = sp.run(
        [
            "docker",
            "run",
            "--pull=never",
            "-i",
            "--rm",
            "--network=none",
            "--read-only",
            "--pids-limit=16",
            "--memory=48m",
            "--cpus=1",
            "--user=16321:16321",
            "--cap-drop=ALL",
            "--security-opt=no-new-privileges",
            "--entrypoint=/bin/sh",
            identiteit,
            "-ec",
            """awk '/^P:/{p=substr($0,3)} /^V:/{print p " " substr($0,3)}' /lib/apk/db/installed
echo ===
while read -r oud nieuw; do apk version -t "$oud" "$nieuw"; done""",
        ],
        input="\n".join(regels) + "\n",
        text=True,
        capture_output=True,
        check=True,
        timeout=60,
    )
    aanwezig, uit = r.stdout.split("===\n")
    eis(
        sorted(aanwezig.splitlines())
        == sorted(p["Name"] + " " + p["Version"] for p in pakketten),
        "Alpine- en scannerinventaris verschillen",
    )
    uit = uit.splitlines()
    eis(
        uit[:3] == ["<", "=", ">"] and len(uit) == len(regels),
        "Versievergelijking is onvolledig",
    )
    achter = sorted(
        {
            bron
            for (bron, _, _), v in zip(sorted(paren), uit[3:], strict=True)
            if v not in (">", "=")
        }
    )
    eis(not achter, "Controleer nog benodigde reparaties voor " + ", ".join(achter))
    return {
        "tak": tak,
        "installatie": [
            {k: p.get(k) for k in ("Name", "SrcName", "Version", "SrcVersion")}
            for p in pakketten
        ],
        "bronnen": info,
        "pakketten": len(basis),
        "bronpakketten": len(set(p for p, _ in basis.values())),
        "met_reparaties": len(geraakt),
        "vergelijkingen": len(paren),
        "ontbrekende_reparaties": len(achter),
    }
