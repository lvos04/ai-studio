#!/usr/bin/env python3
"""Laad uitsluitend de zojuist door de browser geverifieerde eigen proefuitgave."""
import hashlib
import io
import json
import os
from pathlib import Path
import re
import secrets
import subprocess as sp
import sys
import tarfile
import tempfile
import time

keten = Path(os.environ["KETEN"]).resolve()
mapje = keten / "logs" / "webimage"
eigenaar = "lds-webproef-" + secrets.token_hex(7)
archief = mapje / "webapp.tar"
hulplaag = os.environ["LDS_IMAGE"] + "-proef"


def eis(voorwaarde, reden):
    if not voorwaarde:
        raise RuntimeError(reden)


def hashcode(b):
    return hashlib.sha256(b).hexdigest()


def docker(*args, strikt=True):
    r = sp.run(["docker", *args], stdout=sp.PIPE, stderr=sp.PIPE, check=False, timeout=70)
    if strikt and r.returncode:
        raise RuntimeError("Docker-stap mislukt bij " + args[0])
    return r.stdout.decode().strip() if r.returncode == 0 else ""


def controleer():
    bewijs = json.loads((mapje / "bewijs.json").read_bytes())
    info = bewijs["image"]
    naam = info["name"]
    eis(re.fullmatch(r"lds-web-[0-9a-f]{24}:rev-[0-9a-f]{12}", naam), "geen eigen webapp")
    eis(naam == "lds-web-" + bewijs["project"] + ":rev-" + bewijs["commit"][:12], "onjuiste versie")
    eis(archief.stat().st_size <= 9 << 20 and hashcode(archief.read_bytes()) == info["archive_sha256"], "onjuiste download")
    eis(hashcode((mapje / "software.cdx.json").read_bytes()) == info["sbom_sha256"], "onjuiste componenten")
    with tempfile.TemporaryDirectory(dir=keten / "tmp") as pad, tarfile.open(archief, "r:") as tar:
        layout = Path(pad)
        leden = tar.getmembers()
        eis(len(leden) == 7 and len({m.name for m in leden}) == 7, "onverwachte bestanden")
        for m in leden:
            eis(m.isfile() and re.fullmatch(r"oci-layout|index\.json|manifest\.json|blobs/sha256/[a-f0-9]{64}", m.name), "onbekend pad")
            data = tar.extractfile(m).read()
            if m.name.startswith("blobs/"):
                eis(hashcode(data) == m.name.split("/")[-1], "onjuist controlegetal")
            dest = layout / m.name
            dest.parent.mkdir(exist_ok=True, parents=True)
            dest.write_bytes(data)
        raw = sp.check_output(["skopeo", "inspect", "--raw", "oci:" + pad], stderr=sp.PIPE)
        eis("sha256:" + hashcode(raw) == info["digest"], "afwijkende externe manifestcontrole")
        manifest = json.loads(raw)
        index = json.loads((layout / "index.json").read_bytes())
        items = index["manifests"]
        eis(len(items) == 1 and items[0]["annotations"] == {
            "org.opencontainers.image.ref.name": naam,
            "io.containerd.image.name": "docker.io/library/" + naam,
        }, "onverwachte imagenaam")
        blobs = layout / "blobs" / "sha256"
        config = json.loads((blobs / info["config_sha256"]).read_bytes())
        eis(manifest["config"]["digest"] == "sha256:" + info["config_sha256"], "afwijkende configuratie")
        eis(config["config"]["User"] == "16324:16324" and
            config["config"]["Entrypoint"][0] == "/lds-web" and
            config["config"]["Healthcheck"]["Test"] == ["CMD", "/lds-web", "-controle", "-pakket", bewijs["digest"]], "onverwachte instructie")
        eis(len(manifest["layers"]) == 2, "onverwachte lagen")
        paths = []
        for i, naamlaag in enumerate(["lds-web", "web.zip"]):
            laag = blobs / manifest["layers"][i]["digest"].split(":")[-1]
            paths.append(laag.relative_to(layout).as_posix())
            with tarfile.open(fileobj=io.BytesIO(laag.read_bytes()), mode="r:gz") as inhoud:
                lid = inhoud.next()
                eis(lid.isfile() and lid.name == naamlaag and lid.size <= 10 << 20, "onverwachte inhoud")
                data = inhoud.extractfile(lid).read()
                if i == 0:
                    eis(data == Path("internal/webimage/runtime/lds-web").read_bytes(), "andere uitvoerbare code")
                else:
                    eis(hashcode(data) == bewijs["digest"], "ander webpakket")
                eis(inhoud.next() is None, "tweede bestand")
        legacy = json.loads((layout / "manifest.json").read_bytes())
        eis(legacy == [{"Config": "blobs/sha256/" + info["config_sha256"], "RepoTags": [naam], "Layers": paths}], "afwijkende verwijzing")
    print("Skopeo, softwarelijst, vaste webdienst en ingesloten webpakket bevestigen de uitgifte", flush=True)
    return bewijs, config


def kijk(cid):
    v = json.loads(docker("inspect", cid))[0]
    eis(v["Config"]["Labels"].get("lds.eigenaar") == eigenaar, "andere werkruimte")
    return v


def main():
    if not __debug__:
        sys.exit("Controle vereist")
    bewijs, config = controleer()
    naam = bewijs["image"]["name"]
    eis(not docker("image", "inspect", naam, strikt=False), "deze tag bestaat al")
    eis(docker("image", "inspect", hulplaag), "eigen proefimage ontbreekt")
    containers = []
    args = ["run", "--pull=never", "-d", "--label", "lds.eigenaar=" + eigenaar, "--cap-drop=ALL", "--read-only",
            "--security-opt=no-new-privileges", "--user", "16324:16324", "--pids-limit", "32", "--cpus", "0.5",
            "--memory", "128m"]
    try:
        docker("image", "load", "-i", str(archief))
        gemeten = json.loads(docker("image", "inspect", naam))[0]
        descriptor = gemeten.get("Descriptor")
        if descriptor:
            eis(descriptor["digest"] == bewijs["image"]["digest"], "onverwacht Docker-manifest")
        else:
            eis(gemeten["Id"] == "sha256:" + bewijs["image"]["config_sha256"], "onverwachte Docker-configuratie")
        eis(gemeten["RootFS"]["Layers"] == config["rootfs"]["diff_ids"], "onverwachte bestandssysteemlagen")
        for veld, waarde in config["config"].items():
            eis(gemeten["Config"].get(veld) == waarde, "onverwachte Docker-configuratie bij " + veld)
        print("Manifest, configuratie en beide bestandssysteemlagen in Docker geverifieerd", flush=True)
        cid = docker(*args, "--network", "none", "--health-interval=2s", naam)
        containers.append(cid)
        cfg = kijk(cid)
        eis(cfg["HostConfig"]["NetworkMode"] == "none" and not cfg["Mounts"] and
            cfg["HostConfig"]["ReadonlyRootfs"] and not cfg["HostConfig"]["Privileged"], "onjuiste afscherming")
        eis(cfg["HostConfig"]["Memory"] == 128 << 20 and cfg["HostConfig"]["NanoCpus"] == 500000000, "limieten ontbreken")
        for _ in range(45):
            status = kijk(cid)["State"]
            if status.get("Health", {}).get("Status") == "healthy":
                break
            if not status["Running"]:
                raise RuntimeError("webdienst gestopt")
            time.sleep(0.25)
        else:
            raise RuntimeError("gezondheidsproef bleef uit")
        print("Eigen uitgave gezond onder UID 16324 met een halve CPU en 128 MiB, alleen-lezen en zonder netwerk", flush=True)
        helper = docker(*args, "--network", "container:" + cid, "--entrypoint", "/bin/sleep", hulplaag, "90")
        containers.append(helper)
        kijk(helper)
        sp.run(["node", "tests/e2e/webdienst.mjs"], input=json.dumps({"helper": helper, "cid": cid, "owner": eigenaar}).encode(),
               check=True, timeout=75)
        kijk(cid)
        docker("stop", "-t", "8", cid)
        eis(kijk(cid)["State"]["ExitCode"] == 0, "afsluiten mislukt")
        print("Afsluiting van de eigen webdienst via SIGTERM met exitcode 0")
    finally:
        for cid in reversed(containers):
            kijk(cid)
            docker("rm", "-f", "-v", cid)
        if docker("image", "inspect", naam, "--format", "{{.Id}}", strikt=False) in {
            "sha256:" + bewijs["image"]["config_sha256"], bewijs["image"]["digest"]
        }:
            docker("image", "rm", naam)
    print("Eigen proefcontainers en tijdelijke webapp-tag opgeruimd")


if __name__ == "__main__":
    main()
