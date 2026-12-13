"""Bind het OCI-archief aan de lokaal getoetste images en Git-revisie."""

from hashlib import file_digest
import json
import os
from pathlib import Path
import re
import subprocess as sp
import tarfile


def vereis(voorwaarde, bericht):
    if not voorwaarde:
        raise ValueError(bericht)


def gegevens(commit):
    basis = os.environ["LDS_IMAGE"]
    vereis(
        re.fullmatch(r"lds-[a-z0-9._-]+:[0-9A-Za-z._-]+", basis),
        "Lokale LDS-tag vereist",
    )
    tags = [basis + einde for einde in ("", "-worker", "-proef")]
    data = json.loads(sp.check_output(["docker", "image", "inspect", *tags]))
    images = []
    for tag, obj in zip(tags, data, strict=True):
        digest = obj["Descriptor"]["digest"]
        vereis(
            tag in obj["RepoTags"] and re.fullmatch("sha256:[a-f0-9]{64}", digest),
            "Onverwachte imagetag",
        )
        vereis(
            obj["Config"]["Labels"]["org.opencontainers.image.revision"] == commit,
            "Afwijkend bronlabel",
        )
        vereis(
            obj["Os"] == "linux" and obj["Architecture"] == "amd64",
            "Onverwacht platform",
        )
        images.append(
            {
                "tag": tag,
                "digest": digest,
                "id": obj["Id"],
                "platform": "linux/amd64",
                "commit": commit,
            }
        )
    return images


def controleer(pad: Path, images):
    # Lees het gecomprimeerde archief in één doorgang. Geen laag uitpakken of uitvoeren.
    blobs, maten, meta = {}, {}, {}
    with tarfile.open(pad, "r|*", bufsize=512 * 1024) as archive:
        for obj in archive:
            if obj.isdir() and obj.name in ("blobs", "blobs/sha256"):
                continue
            vereis(obj.isreg(), "Link of bijzonder bestand in OCI-export")
            stream = archive.extractfile(obj)
            if obj.name in ("oci-layout", "index.json", "manifest.json"):
                vereis(
                    obj.name not in meta and obj.size < 2**20,
                    "Onverwachte archiefindex",
                )
                meta[obj.name] = json.load(stream)
                continue
            m = re.fullmatch(r"blobs/sha256/([a-f0-9]{64})", obj.name)
            vereis(m, "Onbekend bestand in OCI-archief")
            sleutel = "sha256:" + m[1]
            vereis(sleutel not in maten, "Dubbele blob")
            # TarFile in stroommodus ondersteunt geen willekeurige leesposities.
            if obj.size < 2**20:
                from hashlib import sha256

                data = stream.read()
                digest = sha256(data).hexdigest()
                if data.startswith(b"{"):
                    blobs[sleutel] = json.loads(data)
            else:
                digest = file_digest(stream, "sha256").hexdigest()
            vereis(digest == m[1], "Hash van een OCI-object wijkt af")
            maten[sleutel] = obj.size
    vereis(
        meta["oci-layout"]["imageLayoutVersion"] == "1.0.0"
        and meta["index.json"]["schemaVersion"] == 2,
        "Onverwacht OCI-formaat",
    )
    root = meta["index.json"]["manifests"]
    verwacht = {i["digest"]: i for i in images}
    vereis(
        len(root) == len(images) and set(verwacht) == {d["digest"] for d in root},
        "Onverwachte verzameling images",
    )
    geraakt = set()

    def info(d):
        sleutel = d["digest"]
        vereis(
            maten.get(sleutel) == d["size"],
            "Verwijzing naar ontbrekend of afwijkend bestand",
        )
        geraakt.add(sleutel)
        return blobs.get(sleutel)

    docker = {}
    for m in meta["manifest.json"]:
        for tag in m["RepoTags"]:
            vereis(tag not in docker, "Dubbele Docker-tag")
            docker[tag] = m
    vereis(set(docker) == {i["tag"] for i in images}, "Verkeerde Docker-export")
    for d in root:
        item = verwacht[d["digest"]]
        index = info(d)
        vereis(index["schemaVersion"] == 2, "Verkeerde index")
        platforms = index.get("manifests", [d])
        aantal = 0
        for manifest in platforms:
            platform = manifest.get(
                "platform", {"os": "linux", "architecture": "amd64"}
            )
            bestand = info(manifest)
            config = info(bestand["config"])
            for laag in bestand["layers"]:
                info(laag)
            if platform["os"] == "unknown" and platform["architecture"] == "unknown":
                vereis(
                    manifest.get("annotations", {}).get("vnd.docker.reference.type")
                    == "attestation-manifest",
                    "Onbekend onderdeel",
                )
                continue
            vereis(
                platform["os"] == config["os"] == "linux"
                and platform["architecture"] == config["architecture"] == "amd64",
                "Verkeerde architectuur",
            )
            vereis(
                config["config"]["Labels"]["org.opencontainers.image.revision"]
                == item["commit"],
                "Bronlabel van opgeslagen image verschilt",
            )
            ref = docker[item["tag"]]

            def path(v):
                return "blobs/" + v["digest"].replace(":", "/")

            vereis(
                ref["Config"] == path(bestand["config"])
                and ref["Layers"] == list(map(path, bestand["layers"])),
                "OCI en Docker verwijzen naar andere lagen",
            )
            aantal += 1
        vereis(aantal == 1, "Onverwacht aantal Linux-images")
    vereis(geraakt == set(maten), "Onverwachte losse OCI-objecten")
    print(
        f"OCI-export gecontroleerd · {len(images)} images en {len(maten)} objecten met passende SHA-256, platform en bronlabel",
        flush=True,
    )
    return len(maten)


def exporteer(doel, images):
    vereis(
        gegevens(images[0]["commit"]) == images,
        "De lokale images zijn na de meting gewijzigd",
    )
    with (
        doel.open("xb") as file,
        sp.Popen(
            ["docker", "image", "save", *[i["tag"] for i in images]], stdout=sp.PIPE
        ) as proc,
    ):
        try:
            sp.run(["gzip", "-n", "-2"], stdin=proc.stdout, stdout=file, check=True)
        finally:
            proc.stdout.close()
        vereis(proc.wait() == 0, "Lokale containerexport mislukt")
    return controleer(doel, images)
