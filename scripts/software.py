#!/usr/bin/env python3
"""Meet de drie gebouwde images en valideer CycloneDX zonder externe schemaverzoeken."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess as sp
from urllib.request import urlopen
from jsonschema import Draft7Validator
from referencing import Registry
from referencing.jsonschema import DRAFT7

pins = {
    "bom-1.6.schema.json": "1ebcb88a2c845ecb6ff7bee7aeabdff9422cb0347f3d6875b241bd444b7e098f",
    "bom-1.7.schema.json": "71152f97948eeeca2fd4a1434a9d29aab35d377be11828b504d029dfeeb1925a",
    "cryptography-defs.schema.json": "95897594e42f7229523fd7a03272da284e0591b1c49550a8b62a355df6357249",
    "jsf-0.82.schema.json": "2faf5eb3651f2ae5f46091a131770d8d847bbd121139d19c85fc7051bfa58c46",
    "spdx.schema.json": "33863a360fc4d348e183d89c1ca7aa0877f481e7eb55be2d4102a30386188a10",
}
root = Path(os.environ["KETEN"])
folder = root / "cache/schema"


def schema(ophalen):
    register = Registry()
    docs = {}
    folder.mkdir(parents=True, exist_ok=True)
    for name, pin in pins.items():
        path = folder / name
        if not path.exists() and ophalen:
            with urlopen("https://cyclonedx.org/schema/" + name, timeout=30) as resp:
                data = resp.read(4 << 20)
            if hashlib.sha256(data).hexdigest() != pin:
                raise RuntimeError(
                    "Onverwacht nieuw schema. Beoordeel eerst de wijziging in " + name
                )
            path.write_bytes(data)
        data = path.read_bytes()
        if hashlib.sha256(data).hexdigest() != pin:
            raise RuntimeError("Afwijkend lokaal controleschema " + name)
        docs[name] = json.loads(data)
        resource = DRAFT7.create_resource(docs[name])
        for url in ["http://cyclonedx.org/schema/", "https://cyclonedx.org/schema/"]:
            register = register.with_resource(url + name, resource)
    return {
        v: Draft7Validator(docs["bom-" + v + ".schema.json"], registry=register)
        for v in ("1.6", "1.7")
    }


def controleer(file, checks):
    doc = json.loads(file.read_bytes())
    version = doc["specVersion"]
    problem = next(checks[version].iter_errors(doc), None)
    if problem:
        raise RuntimeError(
            f"{file.name}, {problem.json_path}, regel {problem.validator}"
        )
    if not doc["components"]:
        raise RuntimeError("Lege softwarelijst")
    print(
        f"{file.name} · CycloneDX {version} · {len(doc['components'])} vermeldingen · schema gecontroleerd",
        flush=True,
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--ophalen",
        action="store_true",
        help="alleen de gepinde publieke controleschema’s voorbereiden",
    )
    parser.add_argument(
        "--controleren",
        action="store_true",
        help="bestaande inventaris controleren zonder Docker",
    )
    args = parser.parse_args()
    checks = schema(args.ophalen)
    controleer(Path("release/bron.cdx.json"), checks)
    if args.ophalen:
        return
    target = root / "logs/software"
    target.mkdir(exist_ok=True, parents=True)
    for suffix in ("", "-worker", "-proef"):
        file = target / ("studio" + suffix + ".cdx.json")
        if not args.controleren:
            image = os.environ["LDS_IMAGE"] + suffix
            if not re.fullmatch(r"lds-[a-z0-9._-]+:[0-9A-Za-z._-]+", image):
                raise ValueError("Kies een vaste lokale testtag")
            sp.run(["docker", "image", "inspect", image], check=True, stdout=sp.DEVNULL)
            sp.run(
                [
                    "syft",
                    "scan",
                    "--quiet",
                    "docker:" + image,
                    "-o",
                    "cyclonedx-json=" + str(file),
                ],
                env=dict(os.environ, SYFT_CHECK_FOR_APP_UPDATE="false"),
                check=True,
                timeout=180,
            )
        controleer(file, checks)


if __name__ == "__main__":
    main()
