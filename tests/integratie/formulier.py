#!/usr/bin/env python3
"""Proef met de openbare webinterface en cataloguscode. Geen installatie of netwerkverbinding met een NAS."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess as sp
import sys
import tempfile

KETEN = Path(os.environ["KETEN"]).resolve(strict=True)
BASIS = KETEN / "tools" / "formulier"
BRON = BASIS / "controle"
BEWIJS = KETEN / "logs" / "formulier"
CATALOGUS = "https://raw.githubusercontent.com/truenas/apps/ca83c6a5a95b0825d1431d02cde121bfaedeb645/trains/stable/ix-app/"
UPDATE = "https://download.truenas.com/TrueNAS-SCALE-Goldeye/25.10.8/TrueNAS-SCALE-25.10.8.update"
SHA = "c518e5407759686d1ba46512900b887ad4d8f5f7f80e40bc3317bf38b035190d"
ONDERDELEN = [
    ("app_versions.json", "apps.json", "8881f03631f2b2f33e61c8c3374b6df07f1ad5357400d83ab4e134c9de9d9ed8"),
    (
        "1.4.11/app.yaml",
        "ix-app/app.yaml",
        "2dd82221f06eb300b12ecd2bf48ef171a40c27e381613a7118896b6a6ffb7a13",
    ),
    (
        "1.4.11/ix_values.yaml",
        "ix-app/ix_values.yaml",
        "7f8f7e9a83aed7def12718851a5cbed54db88416231032ca6ca819e555524724",
    ),
    (
        "1.4.11/templates/docker-compose.yaml",
        "ix-app/templates/docker-compose.yaml",
        "c5528880b6d72f489eb92e4c986b0cb5c06d63601b6d3f158f7ccb72d01b3dec",
    ),
]


def sha(pad):
    with pad.open("rb") as bestand:
        return hashlib.file_digest(bestand, "sha256").hexdigest()


def haal(url, doel, controle, downloaden):
    if doel.is_symlink():
        raise ValueError("Symbolische koppeling geweigerd")
    if not doel.exists():
        if not downloaden:
            sys.exit("Bron nog niet in eigen cache. Gebruik eerst --ophalen.")
        doel.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(dir=KETEN / "tmp") as mapnaam:
            tijdelijk = Path(mapnaam) / "bron"
            sp.run(
                [
                    "curl",
                    "-q",
                    "--proto",
                    "=https",
                    "--proto-redir",
                    "=https",
                    "--retry",
                    "2",
                    "--limit-rate",
                    "6M",
                    "-fsSL",
                    "-o",
                    tijdelijk,
                    url,
                ],
                check=True,
            )
            if sha(tijdelijk) != controle:
                raise ValueError("Ongeldige controlesom van " + doel.name)
            tijdelijk.replace(doel)
    elif not doel.is_file() or sha(doel) != controle:
        raise ValueError("Controle van de cache mislukt voor " + doel.name)
    return doel


def uitpakken(pakket, doel, *namen):
    sp.run(
        ["unsquashfs", "-processors", "1", "-no-xattrs", "-no-progress", "-d", doel, pakket, *namen],
        stdout=sp.DEVNULL,
        check=True,
    )


def voorbereiden(downloaden):
    BASIS.mkdir(parents=True, mode=0o700, exist_ok=True)
    update = haal(UPDATE, BASIS / "proef.update", SHA, downloaden)
    pakket = "usr/lib/python3/dist-packages/"
    lijst = json.loads(Path("tests/integratie/formulier.lock.json").read_bytes())
    assert len(lijst) == 50
    bronnen = list(ONDERDELEN)
    for naam, controle in lijst.items():
        assert re.fullmatch(r"[a-z0-9_]+\.py", naam)
        relatief = "templates/library/base_v2_3_22/" + naam
        bronnen.append(("1.4.11/" + relatief, "ix-app/" + relatief, controle))
    with tempfile.TemporaryDirectory(dir=KETEN / "tmp") as werk:
        werk = Path(werk)
        uitpakken(update, werk / "bestand", "rootfs.squashfs", "manifest.json")
        versie = json.loads((werk / "bestand/manifest.json").read_bytes())["version"]
        assert versie == "25.10.8"
        doel = werk / "actueel"
        # Geen installatiecode uitvoeren. Alleen het open webformulier, de schemalezer
        # en het sjabloon met hun eigen hulpmiddelen worden opgehaald.
        uitpakken(
            werk / "bestand/rootfs.squashfs",
            doel,
            "usr/share/truenas/webui",
            *(
                pakket + n
                for n in (
                    "catalog_reader/__init__.py",
                    "catalog_reader/names.py",
                    "catalog_reader/questions.py",
                    "catalog_reader/questions_util.py",
                    "catalog_reader/app_utils.py",
                    "catalog_templating/__init__.py",
                    "catalog_templating/render.py",
                    "apps_exceptions",
                    "docker",
                )
            ),
        )
        for bron, relatief, controle in bronnen:
            invoer = haal(CATALOGUS + bron, BASIS / relatief, controle, downloaden)
            nieuw = doel / relatief
            nieuw.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(invoer, nieuw)
        for pad in doel.rglob("*"):
            if pad.is_symlink():
                raise ValueError("Koppeling in de webbestanden geweigerd")
        if BRON.exists():
            assert (BRON / ".lds-formulier").read_text() == SHA
            BRON.rename(werk / "oud")
        (doel / ".lds-formulier").write_text(SHA)
        doel.rename(BRON)
    print("Webinterface 25.10.8 en 54 catalogusbestanden op SHA-256 gecontroleerd", flush=True)


def afgezonderd(taak, inhoud, fout_opvangen=False):
    # Het sjabloon bevat een optionele Docker-client. De naamruimte heeft geen netwerk,
    # Docker-socket, gebruikersmap, apparaten of schrijfrecht op de programmabestanden.
    p = sp.run(
        [
            "bwrap",
            "--unshare-all",
            "--die-with-parent",
            "--new-session",
            "--clearenv",
            "--ro-bind",
            "/usr",
            "/usr",
            "--symlink",
            "usr/lib",
            "/lib",
            "--symlink",
            "usr/lib64",
            "/lib64",
            "--symlink",
            "usr/bin",
            "/bin",
            "--proc",
            "/proc",
            "--dev",
            "/dev",
            "--ro-bind",
            BRON / "usr/lib/python3/dist-packages",
            "/pakketten",
            "--ro-bind",
            BRON / "ix-app",
            "/recept",
            "--setenv",
            "PYTHONPATH",
            "/pakketten",
            "--chdir",
            "/recept",
            "/usr/bin/python3",
            "-B",
            "-c",
            taak,
        ],
        input=inhoud,
        stderr=sp.PIPE if fout_opvangen else None,
        stdout=sp.PIPE,
        check=True,
        timeout=30,
    )
    return json.loads(p.stdout)


NORMALISEREN = """
import sys,json
from catalog_reader.questions import normalize_questions
versies=json.load(sys.stdin)
normalize_questions(versies["1.4.11"],{"timezones":["Europe/Amsterdam","Etc/UTC"],"system.general.config":{"timezone":"Europe/Amsterdam"},"gpu_choices":[],"ip_choices":[],"nic_choices":[],"certificates":[],"certificate_authorities":[]})
json.dump(versies,sys.stdout)
"""
WEERGEVEN = """
import sys,json,yaml
from catalog_templating.render import render_templates
request=json.load(sys.stdin)
v=request["values"]
v["ix_context"]={"app_name":request["app_name"],"app_metadata":yaml.safe_load(open("/recept/app.yaml"))}
v["ix_volumes"]={"studio":"/proef/volume/studio"}
v["ix_certificates"]={}
v["ix_certificate_authorities"]={}
v["ix_host_path_volumes"]={}
v["ix_ports"]=[]
output=render_templates("/recept",v)
json.dump(json.loads(output["docker-compose.yaml"]),sys.stdout,indent=2)
"""


def browser(digest):
    catalogus = afgezonderd(NORMALISEREN, (BRON / "apps.json").read_bytes())
    (BRON / "catalogus.json").write_text(json.dumps(catalogus))
    for argumenten in (["--lezer"], []):
        sp.run(
            ["node", "tests/e2e/formulier.mjs", *argumenten],
            env={**os.environ, "LDS_TEST_DIGEST": digest},
            check=True,
            timeout=70,
        )
    video = json.loads(
        sp.check_output(
            [
                "ffprobe",
                "-v",
                "error",
                "-select_streams",
                "v:0",
                "-show_entries",
                "stream=codec_name,width,height:format=duration",
                "-of",
                "json",
                BEWIJS / "wizard.webm",
            ]
        )
    )
    assert video["streams"] == [{"codec_name": "vp9", "width": 1360, "height": 940}]
    assert float(video["format"]["duration"]) > 3


def controleer(digest):
    bericht = (BEWIJS / "aanvraag.json").read_bytes()
    aanvraag = json.loads(bericht)
    waarden = aanvraag.pop("values")
    assert aanvraag == {
        "app_name": "leon-studio",
        "train": "stable",
        "catalog_app": "ix-app",
        "version": "1.4.11",
    }
    assert waarden["storage"] == [
        {
            "type": "ix_volume",
            "mount_path": "/data",
            "read_only": False,
            "ix_volume_config": {"dataset_name": "studio", "acl_enable": False},
        }
    ]
    assert not any(
        waarden[k]
        for k in (
            "privileged",
            "devices",
            "run_as_custom_user",
            "host_network",
            "entrypoint",
            "command",
            "tty",
            "stdin",
            "disable_builtin_healthcheck",
        )
    )
    assert waarden["capabilities"]["add"] == []
    assert waarden["resources"]["gpus"]["use_all_gpus"] is False
    resultaat = afgezonderd(WEERGEVEN, bericht)
    assert resultaat["x-portals"] == [
        {"host": "studio.invalid", "path": "/", "scheme": "https", "name": "Web UI", "port": 8443}
    ]
    assert list(resultaat["services"]) == ["leon-studio"]
    service = resultaat["services"]["leon-studio"]
    assert service == {
        "deploy": {"resources": {"limits": {"cpus": "2", "memory": "4096M"}}},
        "environment": {
            "LDS_ORIGIN": "https://studio.invalid:8443",
            "NVIDIA_VISIBLE_DEVICES": "void",
            "TZ": "Europe/Amsterdam",
        },
        "group_add": [568],
        "image": "register.invalid:5443/ontwikkeling/leon-studio:0.1.0@" + digest,
        "platform": "linux/amd64",
        "ports": [{"mode": "ingress", "protocol": "tcp", "published": 8443, "target": 8443}],
        "privileged": False,
        "pull_policy": "missing",
        "restart": "unless-stopped",
        "stdin_open": False,
        "tty": False,
        "volumes": [
            {
                "bind": {"create_host_path": False, "propagation": "rprivate"},
                "read_only": False,
                "source": "/proef/volume/studio",
                "target": "/data",
                "type": "bind",
            }
        ],
    }
    # Geen uitvoer als inzetbaar installatiebestand. De paden en registernaam zijn fictief.
    meting = {
        "webinterface": "25.10.8",
        "catalogus": aanvraag,
        "sha256_aanvraag": hashlib.sha256(bericht).hexdigest(),
        "sha256_video": sha(BEWIJS / "wizard.webm"),
        "digest": digest,
        "getoetst": "Webinterface, aanvraag, catalogussjabloon en lokaal containerprofiel",
        "niet_gecontroleerd": [
            "TrueNAS-middleware",
            "werkelijke installatie",
            "Ophalen uit het register door de middleware",
            "poortpublicatie en ixVolume",
        ],
    }
    print(
        "F91 PASS Officieel sjabloon levert één dienst met de vaste digest, TLS-poort, volumekeuze en limieten",
        flush=True,
    )
    sp.run([sys.executable, "tests/integratie/image.py", "--formulier"], check=True)
    (BEWIJS / "meting.json").write_text(json.dumps(meting, ensure_ascii=False, indent=2) + "\n")
    print(
        "F92 PASS Docker met het gecontroleerde profiel start en herstart met behoud van gegevens", flush=True
    )
    print("Werkelijke installatie op TrueNAS buiten deze proef")


if __name__ == "__main__":
    if not __debug__:
        sys.exit("Ingeschakelde controles vereist")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--ophalen", action="store_true", help="Ontbrekende openbare bronnen downloaden en uitpakken"
    )
    args = parser.parse_args()
    voorbereiden(args.ophalen)
    if not args.ophalen:
        image = os.environ["LDS_IMAGE"]
        assert image.startswith("lds-") and "/" not in image
        digest = sp.check_output(
            ["docker", "image", "inspect", image, "--format", "{{.Descriptor.digest}}"], text=True
        ).strip()
        assert re.fullmatch("sha256:[a-f0-9]{64}", digest)
        browser(digest)
        controleer(digest)
