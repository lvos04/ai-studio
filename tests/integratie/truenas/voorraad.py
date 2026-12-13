#!/usr/bin/env python3
"""Exporteer onze eigen image-indexen naar de lege labvoorraad voor de pakketproef."""

import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess as sp
from tempfile import TemporaryDirectory
import sys

sys.path.insert(0, str(Path.cwd() / "tests/integratie"))
import register
import appformulier

K = Path(os.environ["KETEN"]).resolve()
D = K / "tmp/truenaslab"
assert (
    __debug__
    and os.getuid()
    and D.resolve() == D
    and (D / "omgeving").read_text() == "lds.lokale.app-proef/v1\n"
)
assert D.stat().st_mode & 0o077 == 0 and D.stat().st_uid == os.getuid()


def zet(naam, archief, info):
    bron = D / "voorraad" / naam
    if not bron.exists():
        with TemporaryDirectory(dir=D / "tmp") as tmp:
            mapje = Path(tmp) / "oci"
            register.uitpakken(archief, mapje, info["digest"])
            mapje.rename(bron)
    aantal = register.controleer(bron, info["digest"])
    info["objecten"] = aantal
    print(naam, "met", aantal, "objecten voor", info["digest"])
    return info


def beheer(oud=False):
    naam = os.environ["LDS_IMAGE"]
    assert re.fullmatch(r"lds-[a-z0-9._-]+:[0-9A-Za-z._-]+", naam)
    image = json.loads(sp.check_output(["docker", "image", "inspect", naam]))[0]
    digest = image["Descriptor"]["digest"]
    rev = image["Config"]["Labels"]["org.opencontainers.image.revision"]
    assert rev == (
        os.environ["LDS_VORIGE_VERSIE"]
        if oud
        else sp.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
    )
    sp.run(["git", "merge-base", "--is-ancestor", rev, "HEAD"], check=True)
    tag = register.VERSIE + ("-voorganger" if oud else "")
    repo = register.HOST + ":" + str(register.POORT) + "/" + register.REPO
    info = dict(
        app_name="leon-studio",
        commit=rev,
        digest=digest,
        tag=tag + "@" + digest,
        repository=repo,
    )
    if not oud:
        aanvraag = json.loads((K / "logs/formulier/aanvraag.json").read_bytes())[
            "values"
        ]["image"]
        assert aanvraag == dict(repository=repo, tag=info["tag"], pull_policy="missing")
    with TemporaryDirectory(dir=D / "tmp") as tmp:
        archief = Path(tmp) / "studio.tar"
        sp.run(["docker", "image", "save", "-o", archief, naam], check=True)
        return zet("vorige" if oud else "studio", archief, info)


def web():
    uit = {}
    for prefix, n in [("", "web1"), ("nieuw-", "web2")]:
        info = appformulier.profiel(prefix)
        uit[n] = zet(n, K / "logs/webimage" / (prefix + "webapp.tar"), info)
    assert (
        uit["web1"]["app_name"] == uit["web2"]["app_name"]
        and uit["web1"]["tag"] != uit["web2"]["tag"]
    )
    pakketten = {
        n: json.loads((K / "logs/webimage" / (prefix + "bewijs.json")).read_bytes())[
            "digest"
        ]
        for prefix, n in [("", "web1"), ("nieuw-", "web2")]
    }
    (D / "voorraad/pakketten.json").write_text(json.dumps(pakketten) + "\n")
    return uit


def tools():
    bestand = K / "downloads" / register.PAKKET
    assert register.som(bestand) == register.SOM
    bin = D / "voorraad/reg"
    with TemporaryDirectory(dir=D / "tmp") as tmp:
        sp.run(["dpkg-deb", "-x", bestand, tmp], check=True)
        tool = Path(tmp) / "usr/bin/docker-registry"
        assert "2.8.3+ds1" in sp.check_output([tool, "--version"], text=True)
        shutil.copyfile(tool, bin)
        bin.chmod(0o500)
    print("Register uit het geverifieerde pakket beschikbaar")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("soort", choices=["vorige", "nieuw"])
    args = parser.parse_args()
    assert not (D / "qmp.sock").exists()
    dst = D / "voorraad/keuze.json"
    if args.soort == "vorige":
        assert not dst.exists()
        tools()
        plannen = {"vorige": beheer(True)}
    else:
        vorige = json.loads(dst.read_bytes())["vorige"]
        huidig = beheer()
        assert vorige["digest"] != huidig["digest"]
        plannen = {"vorige": vorige, "studio": huidig, **web()}
    dst.write_text(json.dumps(plannen, indent=2) + "\n")
    print(
        len(plannen), "gecontroleerde OCI-profielen voor de eigen virtuele installatie"
    )


if __name__ == "__main__":
    main()
