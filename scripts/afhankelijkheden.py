#!/usr/bin/env python3
"""Koppel de bronversies aan pakketlicenties en maak een CycloneDX-inventaris."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess as sp
import tempfile
from urllib.parse import quote
from urllib.request import urlopen


def controle(ok, name):
    if not ok:
        raise RuntimeError("Bronmeting komt niet overeen voor " + name)


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def jsonreeks(data):
    d = json.JSONDecoder()
    while data.strip():
        data = data.lstrip()
        obj, n = d.raw_decode(data)
        yield obj
        data = data[n:]


def go():
    # Alleen voor deze inventaris ook de niet-ingebouwde modules van de afhankelijkhedengraaf ophalen.
    with tempfile.TemporaryDirectory(dir=os.environ["TMPDIR"]) as td:
        tmp = Path(td) / "beroep.mod"
        shutil.copyfile("go.mod", tmp)
        shutil.copyfile("go.sum", tmp.with_suffix(".sum"))
        data = sp.check_output(
            ["go", "mod", "download", "-modfile=" + str(tmp), "-json", "all"], text=True
        )
    in_use = set(
        sp.check_output(
            [
                "go",
                "list",
                "-deps",
                "-mod=readonly",
                "-f",
                "{{if .Module}}{{.Module.Path}}{{end}}",
                "./cmd/...",
            ],
            text=True,
        ).splitlines()
    )
    for d in jsonreeks(data):
        name = d["Path"]
        path = Path(d["Dir"])
        file = next(p for p in path.iterdir() if p.name.lower() == "license")
        raw = file.read_text().lower()
        if "apache license" in raw and "mit license" in raw:
            licence = "MIT AND Apache-2.0"
        elif "permission is hereby granted" in raw:
            licence = "MIT"
        elif "permission to use, copy" in raw:
            licence = "ISC"
        elif "redistribution and use" in raw:
            licence = "BSD-3-Clause" if "endorse" in raw else "BSD-2-Clause"
        else:
            raise RuntimeError("Controleer het licentiebestand voor " + name)
        yield (
            {
                "bron": "go",
                "naam": name,
                "versie": d["Version"],
                "licentie": licence,
                "controle": d["Sum"],
                "bereik": "programma" if name in in_use else "modulegraaf",
                "licentiebestand": sha(file),
            },
            [file],
        )


def npm(online):
    lock = json.loads(Path("package-lock.json").read_bytes())["packages"]
    for entry, d in sorted(lock.items()):
        if not entry:
            continue
        name = entry.removeprefix("node_modules/")
        version = d["version"]
        controle(
            re.fullmatch(r"[@a-z0-9._/-]+", name)
            and ".." not in name
            and d["resolved"].startswith("https://registry.npmjs.org/")
            and d["integrity"].startswith("sha512-"),
            name,
        )
        pkg = Path(entry)
        files = []
        if (pkg / "package.json").exists():
            doc = json.loads((pkg / "package.json").read_bytes())
            controle(doc["name"] == name and doc["version"] == version, name)
            licence = doc["license"]
            files = sorted(
                p
                for p in pkg.iterdir()
                if p.is_file()
                and p.name.lower().startswith(("license", "notice", "thirdpartynotice"))
            )
        elif online:
            url = "https://registry.npmjs.org/" + quote(name, safe="@") + "/" + version
            with urlopen(url, timeout=18) as response:
                doc = json.load(response)
            controle(
                doc["version"] == version
                and doc["name"] == name
                and doc["dist"]["integrity"] == d["integrity"],
                name,
            )
            licence = doc["license"]
        else:
            item = next(v for v in expected if v["bron"] == "npm" and v["naam"] == name)
            licence = item["licentie"]
        if name == "lucide-react":
            licence = "ISC AND MIT"
        item = {
            "bron": "npm",
            "naam": name,
            "versie": version,
            "licentie": licence,
            "controle": d["integrity"],
            "bereik": "optioneel"
            if d.get("optional")
            else ("ontwikkeling" if d.get("dev") else "web"),
        }
        if files:
            item["licentiebestand"] = sha(files[0])
        yield item, files


def cyclonedx(items):
    def component(item):
        eco = "golang" if item["bron"] == "go" else "npm"
        name = item["naam"]
        version = item["versie"]
        purl = f"pkg:{eco}/{quote(name, safe='/')}@{version}"
        return {
            "type": "library",
            "bom-ref": purl,
            "purl": purl,
            "name": name,
            "version": version,
            "licenses": [{"expression": item["licentie"]}],
            "properties": [
                {"name": "lds:integriteit", "value": item["controle"]},
                {"name": "lds:bereik", "value": item["bereik"]},
            ],
        }

    return {
        "bomFormat": "CycloneDX",
        "specVersion": "1.6",
        "version": 1,
        "metadata": {
            "component": {
                "type": "application",
                "name": "Leon Development Studio",
                "version": json.loads(Path("package.json").read_text())["version"],
            }
        },
        "components": [component(i) for i in items],
    }


def invullen(items):
    lines = [
        "| Bron | Onderdeel | Versie | Licentieaanduiding | Bereik |",
        "|---|---|---|---|---|",
    ]
    for i in items:
        lines.append(
            "| {bron} | `{naam}` | `{versie}` | {licentie} | {bereik} |".format(**i)
        )
    return "\n".join(lines) + "\n"


def write(path, data):
    if args.bijwerken:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(data)
    else:
        controle(path.read_text() == data, str(path))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--bijwerken",
        action="store_true",
        help="raadpleeg de pakketmetadata en werk de inventaris bij",
    )
    parser.add_argument(
        "--teksten",
        type=Path,
        help="kopieer de licentieteksten van lokaal geïnstalleerde onderdelen",
    )
    args = parser.parse_args()
    base = Path("release")
    pinned = base / "onderdelen.lock.json"
    expected = json.loads(pinned.read_bytes()) if not args.bijwerken else []
    all_items = []
    for item, files in [*go(), *npm(args.bijwerken)]:
        all_items.append(item)
        if args.teksten:
            label = item["bron"] + "-" + item["naam"].replace("/", "_")
            for f in files:
                folder = args.teksten / label
                folder.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(f, folder / f.name)
    if args.teksten:
        goroot = Path(sp.check_output(["go", "env", "GOROOT"], text=True).strip())
        shutil.copyfile(goroot / "LICENSE", args.teksten / "Go-LICENSE")
    write(pinned, json.dumps(all_items, indent=2, ensure_ascii=False) + "\n")
    write(base / "onderdelen.md", invullen(all_items))
    write(
        base / "bron.cdx.json",
        json.dumps(cyclonedx(all_items), indent=2, ensure_ascii=False) + "\n",
    )
    print(
        f"{len(all_items)} versies van bronafhankelijkheden met integriteit en licentie gecontroleerd"
    )
