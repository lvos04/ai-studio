#!/usr/bin/env python3
"""Defensieve proeven uitsluitend met eigen tijdelijke Docker-testdiensten."""

import ipaddress
import json
import os
from pathlib import Path
import secrets
import subprocess as sp
import sys
import tempfile
import time

import werkvm

tag = os.environ["LDS_IMAGE"]
if not tag.startswith("lds-") or "/" in tag or not __debug__:
    sys.exit("Eigen testtag en ingeschakelde controles vereist")
eigenaar = "lds-grens-" + secrets.token_hex(7)
label = "lds.eigenaar=" + eigenaar
images = tag + "-proef"
netten = []
containers = []


def opdracht(*args, check=True):
    return sp.run(
        ["docker", *args], capture_output=True, check=check, timeout=15, text=True
    )


def uitvoer(*args):
    return opdracht(*args).stdout.strip()


def netwerk(naam):
    net = eigenaar + "-" + naam
    uitvoer(
        "network",
        "create",
        "--internal",
        "--opt",
        "com.docker.network.bridge.gateway_mode_ipv4=isolated",
        "--label",
        label,
        net,
    )
    netten.append(net)
    info = json.loads(uitvoer("network", "inspect", net))[0]
    assert (
        info["Internal"]
        and info["Options"]["com.docker.network.bridge.gateway_mode_ipv4"] == "isolated"
    )
    return net


def start(net, rol, actie):
    cid = uitvoer(
        "run",
        "-d",
        "--pull=never",
        "--label",
        label,
        "--network",
        net,
        "--network-alias",
        rol,
        "--user",
        "16323:16323",
        "--read-only",
        "--tmpfs",
        "/werk:uid=16323,gid=16323,mode=0700,noexec,nodev,nosuid,size=1m",
        "--cap-drop=ALL",
        "--security-opt=no-new-privileges",
        "--pids-limit",
        "12",
        "--memory",
        "32m",
        "--cpus",
        "0.1",
        "--entrypoint",
        "/bin/sh",
        images,
        "-ec",
        actie,
    )
    containers.append(cid)
    cfg = json.loads(uitvoer("inspect", cid))[0]
    assert not cfg["HostConfig"]["Privileged"] and cfg["HostConfig"]["ReadonlyRootfs"]
    assert cfg["HostConfig"]["CapDrop"] == ["ALL"]
    assert (
        cfg["HostConfig"]["PidsLimit"] == 12 and cfg["HostConfig"]["Memory"] == 32 << 20
    )
    assert all(
        v["Destination"] == "/werk" and v["Type"] == "tmpfs" for v in cfg["Mounts"]
    )
    assert not cfg["HostConfig"]["PortBindings"]
    assert cfg["Config"]["User"] == "16323:16323"
    return cid


def adres(cid, net):
    assert cid in containers and net in netten
    info = json.loads(uitvoer("inspect", cid))[0]
    assert info["Config"]["Labels"]["lds.eigenaar"] == eigenaar
    return info["NetworkSettings"]["Networks"][net]["IPAddress"]


def probeer(cid, doel, net):
    assert cid in containers
    adres_doel = adres(doel, net)
    assert adres_doel
    return opdracht(
        "exec",
        cid,
        "wget",
        "-q",
        "-Y",
        "off",
        "-T",
        "2",
        "-O",
        "-",
        "http://" + adres_doel + ":8080/",
        check=False,
    )


def controleer():
    k = Path(os.environ["KETEN"]).resolve()
    sp.run(
        [
            "go",
            "build",
            "-p",
            "2",
            "-trimpath",
            "-buildvcs=false",
            "-ldflags=-s -w",
            "-o",
            k / "bin/lds-gast",
            "./tests/werkvm",
        ],
        env={**os.environ, "CGO_ENABLED": "0"},
        check=True,
    )
    werk = netwerk("werk")
    apart = netwerk("apart")
    # Geen productie- of hostbestemmingen. Iedere luisteraar heeft een eigen markering.
    server = "cd /werk; echo {} > index.html; exec httpd -f -p 8080"
    gateway = start(werk, "studio", server.format("werkomgeving"))
    ci = start(werk, "controle", "exec sleep 120")
    beheer = start(apart, "beheerproef", server.format("afzonderlijk"))
    lan = start(apart, "lanproef", server.format("lansimulatie"))
    controle = start(apart, "vergelijking", "exec sleep 120")
    for bron, doel, net, tekst in [
        (ci, gateway, werk, "werkomgeving"),
        (controle, beheer, apart, "afzonderlijk"),
        (controle, lan, apart, "lansimulatie"),
    ]:
        for _ in range(10):
            res = probeer(bron, doel, net)
            if res.returncode == 0 and res.stdout.strip() == tekst:
                break
            time.sleep(0.1)
        else:
            raise RuntimeError("Geen positieve controle op de eigen testdienst")
    print(
        "Drie lokale testdiensten bereikbaar vanaf het eigen, geïsoleerde segment",
        flush=True,
    )
    for bron, doel, net in [
        (ci, beheer, apart),
        (ci, lan, apart),
        (controle, gateway, werk),
    ]:
        res = probeer(bron, doel, net)
        assert res.returncode != 0 and not res.stdout
        assert "default" not in uitvoer("exec", bron, "ip", "route").split()
    print(
        "Oversteek tussen beide testsegmenten in beide richtingen geweigerd. Geen standaardroute."
    )
    uitvoer(
        "exec",
        controle,
        "sh",
        "-ec",
        "umask 077; echo proef > /werk/aanmelding; echo proef > /werk/ondertekening; echo proef > /werk/ander-project",
    )
    for naam in ["aanmelding", "ondertekening", "ander-project"]:
        pad = "/werk/" + naam
        assert uitvoer("exec", controle, "cat", pad) == "proef"
        r = opdracht("exec", ci, "cat", pad, check=False)
        assert r.returncode != 0 and not r.stdout
    print(
        "Andere werkruimte, synthetische aanmelding en ondertekenmateriaal niet leesbaar in de CI-omgeving"
    )
    assert (
        opdracht("exec", ci, "touch", "/niet-schrijfbaar", check=False).returncode != 0
    )
    assert (
        opdracht(
            "exec", ci, "test", "-S", "/var/run/docker.sock", check=False
        ).returncode
        != 0
    )
    assert opdracht("exec", ci, "test", "-e", "/data", check=False).returncode != 0
    print(
        "Rootbestandssysteem, beheervolume en Docker-socket geven de proefworker geen toegang"
    )
    doelen = [ipaddress.ip_address(adres(c, apart)) for c in (beheer, lan)]
    assert len(set(doelen)) == 2 and all(
        d.version == 4 and d.is_private for d in doelen
    )
    with tempfile.TemporaryDirectory(dir=k / "tmp", prefix="grens-") as pad:
        werkvm.proef(Path(pad), k, grens=b"".join(d.packed for d in doelen))
    for doel, tekst in [(beheer, "afzonderlijk"), (lan, "lansimulatie")]:
        res = probeer(controle, doel, apart)
        assert res.returncode == 0 and res.stdout.strip() == tekst
    print(
        "F125 PASS Lokale verbinding in een worker-VM werkt, geen route naar de eigen bereikbare beheer- en LAN-simulator"
    )


try:
    controleer()
finally:
    for cid in reversed(containers):
        if (
            uitvoer("inspect", "-f", '{{index .Config.Labels "lds.eigenaar"}}', cid)
            == eigenaar
        ):
            uitvoer("rm", "-f", "-v", cid)
    for net in reversed(netten):
        if (
            uitvoer("network", "inspect", "-f", '{{index .Labels "lds.eigenaar"}}', net)
            == eigenaar
        ):
            uitvoer("network", "rm", net)
    print("Eigen diensten en netwerksegmenten opgeruimd")
