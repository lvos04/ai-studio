#!/usr/bin/env python3
"""Bewijs een ronde door een echt lokaal OCI-register, zonder externe poorten of netwerk."""

import argparse
import hashlib
import http.client
import ipaddress
import json
import os
from pathlib import Path
import re
import shutil
import socket
import ssl
import subprocess as sp
import tarfile
import tempfile
import time

PAKKET = "docker-registry_2.8.3+ds1-2build1_amd64.deb"
BRON = "https://archive.ubuntu.com/ubuntu/pool/universe/d/docker-registry/" + PAKKET
SOM = "7668b4f4c0858691b45992cac2eaf95d62584c151e225a035ee11b7f05b49706"
HOST = "register.invalid"
POORT = 5443
VERSIE = "0.1.0"
REPO = "ontwikkeling/leon-studio"


def eis(ok, fout):
    if not ok:
        raise RuntimeError(fout)


def som(pad):
    with pad.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def haal(k, ophalen):
    pad = k / "downloads" / PAKKET
    eis(not pad.is_symlink(), "Ongeldige cache")
    with tempfile.TemporaryDirectory(dir=k / "tmp") as basis:
        tmp = Path(basis)
        if not pad.exists():
            eis(ophalen, "Haal het registerpakket eerst op met --ophalen")
            leeg = tmp / "pakket"
            sp.run(
                [
                    "curl",
                    "-q",
                    "--proto",
                    "=https",
                    "--proto-redir",
                    "=https",
                    "--fail",
                    "--silent",
                    "--show-error",
                    "--location",
                    "--max-time",
                    "120",
                    "--retry",
                    "2",
                    "-o",
                    leeg,
                    BRON,
                ],
                check=True,
            )
            eis(som(leeg) == SOM, "Pakketcontrole mislukt")
            leeg.rename(pad)
        eis(som(pad) == SOM, "Afwijkend registerpakket")
        sp.run(["dpkg-deb", "-x", pad, tmp / "inhoud"], check=True)
        register = tmp / "inhoud/usr/bin/docker-registry"
        versie = sp.check_output([register, "--version"], text=True).strip().split()[-1]
        eis(versie == "2.8.3+ds1", "Onverwachte registerversie")
        if ophalen:
            print("Registerpakket gecontroleerd", versie)
            return
        studio(k, tmp, register, versie)


def uitpakken(pad, bron, digest):
    bron.mkdir(mode=0o700)
    geziene = set()
    with tarfile.open(pad, "r:") as archief:
        for obj in archief:
            if obj.isdir() and obj.name in ("blobs", "blobs/sha256"):
                continue
            naam = obj.name
            eis(
                obj.isfile()
                and re.fullmatch(
                    r"oci-layout|index\.json|manifest\.json|blobs/sha256/[a-f0-9]{64}",
                    naam,
                )
                and naam not in geziene,
                "Onverwacht bestand in de export",
            )
            geziene.add(naam)
            doel = bron / naam
            doel.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
            with doel.open("xb") as f, archief.extractfile(obj) as inhoud:
                shutil.copyfileobj(inhoud, f, 1 << 20)
            if naam.startswith("blobs/"):
                eis(som(doel) == doel.name, "Afwijkend OCI-object")
    controleer(bron, digest)


def controleer(root, digest):
    index = json.loads((root / "index.json").read_bytes())["manifests"]
    eis(len(index) == 1 and index[0]["digest"] == digest, "Onverwachte OCI-index")
    geraakt = set()

    def lees(ref):
        naam = ref["digest"]
        if naam in geraakt:
            return
        eis(re.fullmatch("sha256:[a-f0-9]{64}", naam), "Onbekende referentie")
        geraakt.add(naam)
        pad = root / "blobs" / "sha256" / naam[7:]
        eis(
            pad.is_file()
            and not pad.is_symlink()
            and pad.stat().st_size == ref["size"]
            and som(pad) == naam[7:],
            "Afwijkende objectinhoud",
        )
        if "image.index" in ref["mediaType"] or "manifest.list" in ref["mediaType"]:
            for d in json.loads(pad.read_bytes())["manifests"]:
                lees(d)
        elif "manifest" in ref["mediaType"]:
            d = json.loads(pad.read_bytes())
            lees(d["config"])
            for obj in d["layers"]:
                lees(obj)

    lees(index[0])
    eis(len(geraakt) > 3, "Ontbrekende lagen")
    return len(geraakt)


def studio(k, tmp, register, versie):
    naam = os.environ["LDS_IMAGE"]
    eis(
        re.fullmatch(r"lds-[a-z0-9._-]+:[0-9A-Za-z._-]+", naam),
        "Geef de eigen lokale tag",
    )
    image = json.loads(sp.check_output(["docker", "image", "inspect", naam]))[0]
    digest = image["Descriptor"]["digest"]
    broncommit = sp.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
    eis(
        image["Config"]["Labels"]["org.opencontainers.image.revision"] == broncommit,
        "Onjuiste bronversie",
    )
    aanvraag = json.loads((k / "logs/formulier/aanvraag.json").read_bytes())["values"][
        "image"
    ]
    eis(
        aanvraag["repository"] == HOST + ":" + str(POORT) + "/" + REPO
        and aanvraag["tag"] == VERSIE + "@" + digest,
        "Andere versie in formulier",
    )
    bestand = tmp / "studio.tar"
    sp.run(["docker", "image", "save", "-o", bestand, naam], check=True)
    uitpakken(bestand, tmp / "bron", digest)
    bestand.unlink()
    werk = tmp / "werk"
    werk.mkdir(mode=0o700)
    host = socket.gethostbyname("localhost")
    eis(ipaddress.ip_address(host).is_loopback, "Geen lokaal adres")
    (tmp / "hosts").write_text(host + " localhost " + HOST + "\n")
    args = [
        "bwrap",
        "--unshare-all",
        "--new-session",
        "--die-with-parent",
        "--cap-drop",
        "ALL",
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
        "--ro-bind",
        "/etc/ld.so.cache",
        "/etc/ld.so.cache",
        "--ro-bind",
        "/etc/containers/policy.json",
        "/etc/containers/policy.json",
        "--ro-bind",
        tmp / "hosts",
        "/etc/hosts",
        "--dev",
        "/dev",
        "--proc",
        "/proc",
        "--ro-bind",
        register,
        "/register",
        "--ro-bind",
        tmp / "bron",
        "/bron",
        "--ro-bind",
        Path(__file__).resolve(),
        "/proef.py",
        "--bind",
        werk,
        "/werk",
        "--chdir",
        "/werk",
        "--symlink",
        "/werk",
        "/tmp",
        "--setenv",
        "PATH",
        "/usr/bin:/bin",
        "--setenv",
        "TMPDIR",
        "/werk",
        "--setenv",
        "HOME",
        "/werk",
        "--setenv",
        "GOMAXPROCS",
        "2",
        "--setenv",
        "LANG",
        "C.UTF-8",
        "/usr/bin/python3",
        "-B",
        "/proef.py",
        "--binnen",
        digest,
    ]
    sp.run(args, check=True, timeout=240)
    info = json.loads((werk / "meting.json").read_bytes())
    aantal = controleer(werk / "terug", digest)
    eis(aantal == info["objecten"] and digest == info["digest"], "Ongelijke inhoud")
    info.update(
        {
            "studio": broncommit,
            "versie": versie,
            "pakket_sha256": SOM,
            "aanvraag": aanvraag,
            "niet_gecontroleerd": [
                "Extern register",
                "Ophalen door TrueNAS-middleware",
            ],
        }
    )
    doel = k / "logs/register.json"
    doel.write_text(json.dumps(info, indent=2, ensure_ascii=False) + "\n")
    print(
        "Gelijke index en",
        aantal,
        "gecontroleerde OCI-objecten uit de afgescheiden registerproef",
    )


def binnen(digest):
    eis(
        Path.cwd() == Path("/werk")
        and os.environ.get("HOME") == "/werk"
        and [i[1] for i in socket.if_nameindex()] == ["lo"],
        "Geen eigen netwerkruimte",
    )
    eis(
        ipaddress.ip_address(socket.gethostbyname(HOST)).is_loopback
        and not Path("/var/run/docker.sock").exists(),
        "Geen lokale proefomgeving",
    )
    eis(re.fullmatch("sha256:[a-f0-9]{64}", digest), "Onverwachte digest")
    tls = Path("tls")
    tls.mkdir(mode=0o700)
    crt = tls / "ca.crt"
    sp.run(
        [
            "openssl",
            "req",
            "-x509",
            "-newkey",
            "rsa:2048",
            "-nodes",
            "-days",
            "1",
            "-config",
            "/dev/null",
            "-subj",
            "/CN=" + HOST,
            "-addext",
            "subjectAltName=DNS:" + HOST,
            "-addext",
            "basicConstraints=critical,CA:TRUE",
            "-keyout",
            "geheim.pem",
            "-out",
            crt,
        ],
        check=True,
        stdout=sp.DEVNULL,
        stderr=sp.PIPE,
    )
    cfg = {
        "version": "0.1",
        "log": {"level": "error"},
        "storage": {"filesystem": {"rootdirectory": "/werk/opslag"}},
        "http": {
            "addr": HOST + ":" + str(POORT),
            "tls": {"certificate": "/werk/tls/ca.crt", "key": "/werk/geheim.pem"},
        },
    }
    Path("proef.json").write_text(json.dumps(cfg))
    reg = sp.Popen(
        ["/register", "serve", "proef.json"], stdout=sp.DEVNULL, stderr=sp.DEVNULL
    )
    try:
        ctx = ssl.create_default_context(cafile=str(crt))
        for _ in range(80):
            c = http.client.HTTPSConnection(HOST, POORT, context=ctx, timeout=3)
            try:
                c.request("GET", "/v2/")
                antwoord = c.getresponse()
                eis(antwoord.status == 200, "Register niet beschikbaar")
                antwoord.read()
                tlsversie = c.sock.version()
                eis(tlsversie == "TLSv1.3", "Afwijkend TLS-profiel")
                break
            except ConnectionRefusedError:
                eis(reg.poll() is None, "Register voortijdig gestopt")
                time.sleep(0.1)
            finally:
                c.close()
        else:
            raise RuntimeError("Geen verbinding met het register")
        pad = "docker://" + HOST + ":" + str(POORT) + "/" + REPO
        shell = ["skopeo", "copy", "--all", "--preserve-digests", "--quiet"]
        sp.run(
            [
                *shell,
                "--dest-cert-dir",
                "tls",
                "--digestfile",
                "versie",
                "oci:/bron",
                pad + ":" + VERSIE,
            ],
            check=True,
            timeout=90,
        )
        eis(
            Path("versie").read_text().strip() == digest,
            "Index gewijzigd tijdens upload",
        )
        print(
            "F161 PASS Het Studio-image onder de opgegeven tag in het eigen TLS-register bewaren met behoud van de indexdigest",
            flush=True,
        )
        nodig = ["skopeo", "inspect", "--raw", "--cert-dir", "tls"]
        data = sp.check_output([*nodig, pad + ":" + VERSIE], timeout=20)
        eis(
            "sha256:" + hashlib.sha256(data).hexdigest() == digest,
            "Tag verwijst naar andere versie",
        )
        verkeerd = pad + "@sha256:" + hashlib.sha256(b"onbekend").hexdigest()
        p = sp.run([*nodig, verkeerd], stdout=sp.PIPE, stderr=sp.PIPE, timeout=20)
        eis(
            p.returncode != 0
            and not p.stdout
            and b"manifest unknown" in p.stderr.lower(),
            "Onbekend manifest niet correct geweigerd",
        )
        print(
            "F162 PASS Een onbekende digest levert geen image op en de bestaande tag geeft de verwachte versie",
            flush=True,
        )
        sp.run(
            [*shell, "--src-cert-dir", "tls", pad + "@" + digest, "oci:terug:proef"],
            check=True,
            timeout=90,
        )
        aantal = controleer(Path("terug"), digest)
        Path("meting.json").write_text(
            json.dumps(
                {
                    "digest": digest,
                    "objecten": aantal,
                    "tls": tlsversie,
                    "netwerk": "alleen lokale lus",
                    "onbekende_digest": "geweigerd",
                }
            )
        )
        print(
            "F163 PASS De volledige index met platform, herkomstverklaring en lagen op digest teruglezen en controleren",
            flush=True,
        )
    finally:
        if reg.poll() is None:
            reg.terminate()
            try:
                reg.wait(6)
            except sp.TimeoutExpired:
                reg.kill()
                reg.wait()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--ophalen", action="store_true")
    parser.add_argument("--binnen", help=argparse.SUPPRESS)
    args = parser.parse_args()
    if args.binnen:
        binnen(args.binnen)
    else:
        haal(Path(os.environ["KETEN"]).resolve(), args.ophalen)
