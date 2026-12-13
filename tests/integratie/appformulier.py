#!/usr/bin/env python3
"""Bedien het gewone installatieformulier met beide gedownloade webappversies."""

from copy import deepcopy
import json
import re
import subprocess as sp
import sys

from formulier import (
    BRON,
    KETEN,
    NORMALISEREN,
    WEERGEVEN,
    afgezonderd,
    sha,
    voorbereiden,
)

mapje = KETEN / "logs" / "webimage"
uit = KETEN / "logs" / "appformulier"


def profiel(prefix):
    bewijs = json.loads((mapje / (prefix + "bewijs.json")).read_bytes())
    pad = mapje / (prefix + "wizard.json")
    assert bewijs["install_profile_sha256"] == sha(pad)
    plan = json.loads(pad.read_bytes())
    assert re.fullmatch("[a-f0-9]{24}", bewijs["project"])
    assert re.fullmatch("[a-f0-9]{40}", bewijs["commit"])
    assert re.fullmatch("sha256:[a-f0-9]{64}", bewijs["image"]["digest"])
    naam = "lds-web-" + bewijs["project"]
    tag = "rev-" + bewijs["commit"][:12]
    assert bewijs["image"]["name"] == naam + ":" + tag
    assert bewijs["image"]["archive_sha256"] == sha(mapje / (prefix + "webapp.tar"))
    assert plan == {
        "schema": "lds.custom-app/v1",
        "system": "TrueNAS SCALE 25.10.8",
        "catalog": "ix-app 1.4.11",
        "commit": bewijs["commit"],
        "digest": bewijs["image"]["digest"],
        "archive_sha256": bewijs["image"]["archive_sha256"],
        "app_name": naam,
        "repository": "register.invalid:5443/ontwikkeling/" + naam,
        "tag": tag + "@" + bewijs["image"]["digest"],
        "platform": "linux/amd64",
        "user": 16324,
        "group": 16324,
        "protocol": "tcp",
        "host_port": 18080,
        "container_port": 8080,
        "timezone": "Europe/Amsterdam",
        "restart": "unless-stopped",
        "health": "/healthz",
        "cpus": 1,
        "memory_mb": 128,
        "storage": "none",
        "published": False,
    }
    return plan


def formulier(prefix, plan):
    sp.run(
        [
            "node",
            "tests/e2e/formulier.mjs",
            "--webapp",
            *(["--tweede"] if prefix else []),
        ],
        check=True,
        timeout=70,
    )
    pad = uit / (prefix + "aanvraag.json")
    aanvraag = json.loads(pad.read_bytes())
    v = aanvraag.pop("values")
    assert aanvraag == {
        "app_name": plan["app_name"],
        "train": "stable",
        "catalog_app": "ix-app",
        "version": "1.4.11",
    }
    assert v["run_as_custom_user"] and v["run_as"] == {
        "user": plan["user"],
        "group": plan["group"],
    }
    assert v["image"] == {
        "repository": plan["repository"],
        "tag": plan["tag"],
        "pull_policy": "missing",
    }
    assert v["ports"] == [
        {
            "bind_mode": "published",
            "port_number": plan["host_port"],
            "container_port": plan["container_port"],
            "protocol": "tcp",
            "host_ips": [],
        }
    ]
    assert not any(
        v[k]
        for k in (
            "storage",
            "envs",
            "portals",
            "devices",
            "networks",
            "entrypoint",
            "command",
            "tty",
            "stdin",
            "host_network",
            "privileged",
            "disable_builtin_healthcheck",
        )
    )
    assert not v["resources"]["gpus"]["use_all_gpus"] and not v["capabilities"]["add"]
    return pad


def rendering(prefix, plan, pad):
    inhoud = pad.read_bytes()
    if not prefix:
        proef = deepcopy(json.loads(inhoud))
        proef["values"]["resources"]["limits"]["cpus"] = 0.5
        try:
            afgezonderd(WEERGEVEN, json.dumps(proef).encode(), fout_opvangen=True)
        except sp.CalledProcessError as e:
            assert (
                e.returncode == 78
                and b"minimum 1.0" in e.stderr
                and b"cpus" in e.stderr
            )
        else:
            raise RuntimeError("Verwachte minimale CPU-grens niet toegepast.")
    resultaat = afgezonderd(WEERGEVEN, inhoud)
    assert resultaat["x-portals"] == [] and not resultaat.get("volumes")
    assert resultaat["services"] == {
        plan["app_name"]: {
            "deploy": {"resources": {"limits": {"cpus": "1", "memory": "128M"}}},
            "environment": {"NVIDIA_VISIBLE_DEVICES": "void", "TZ": "Europe/Amsterdam"},
            "group_add": [568],
            "image": plan["repository"] + ":" + plan["tag"],
            "platform": "linux/amd64",
            "ports": [
                {
                    "mode": "ingress",
                    "protocol": "tcp",
                    "published": 18080,
                    "target": 8080,
                }
            ],
            "privileged": False,
            "pull_policy": "missing",
            "restart": "unless-stopped",
            "stdin_open": False,
            "tty": False,
            "user": "16324:16324",
        }
    }
    return {
        "profiel": sha(mapje / (prefix + "wizard.json")),
        "aanvraag": sha(pad),
        "dienst": resultaat["services"][plan["app_name"]],
    }


def main():
    if not __debug__:
        sys.exit("Ingeschakelde controles vereist")
    uit.mkdir(exist_ok=True, parents=True)
    voorbereiden(False)
    catalogus = afgezonderd(NORMALISEREN, (BRON / "apps.json").read_bytes())
    (BRON / "catalogus.json").write_text(json.dumps(catalogus))
    plannen = [("", profiel("")), ("nieuw-", profiel("nieuw-"))]
    eerste, tweede = (dict(plan) for _, plan in plannen)
    for k in ("digest", "archive_sha256", "commit", "tag"):
        assert eerste.pop(k) != tweede.pop(k)
    assert eerste == tweede
    berichten = [(prefix, plan, formulier(prefix, plan)) for prefix, plan in plannen]
    print(
        "F205 PASS Twee afzonderlijke aanvragen uit het officiële formulier vergeleken met de gedownloade webappversies. Middleware gesimuleerd.",
        flush=True,
    )
    gegevens = [rendering(*b) for b in berichten]
    (uit / "weergave.json").write_text(
        json.dumps(
            {"schema": "lds.formulier/v1", "installatie": False, "versies": gegevens},
            indent=2,
        )
        + "\n"
    )
    print(
        "F206 PASS Rechten, poorten en limieten van beide webapps met het officiële sjabloon gecontroleerd. Een halve CPU geweigerd.",
        flush=True,
    )


if __name__ == "__main__":
    main()
