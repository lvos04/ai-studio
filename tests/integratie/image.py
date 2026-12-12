#!/usr/bin/env python3
"""Geïsoleerde Docker-proef zonder publicatie van netwerkpoorten of hostmappen."""
import json
import os
import secrets
import subprocess as sp
import sys
import time
from pathlib import Path


def docker(*args, body=None, check=True):
    cmd = ["docker", *args]
    p = sp.run(cmd, input=body, capture_output=True, text=True, timeout=100)
    if p.returncode and check:
        raise RuntimeError(f"Docker {args[0]} eindigde met {p.returncode}")
    return p.stdout.strip()


tag = os.environ["LDS_IMAGE"]
if not tag.startswith("lds-") or "/" in tag:
    sys.exit("Gebruik een lokale LDS-testtag")
label = "lds-proef-" + secrets.token_hex(7)
volume = docker("volume", "create", "--label", "lds.eigenaar=" + label, label)
containers = []


def boot(image):
    cid = docker("create", "--pull=never", "--network=none", "--read-only", "--tmpfs",
                 "/run:rw,nosuid,nodev,noexec,size=16m", "--cap-drop=ALL",
                 "--cap-add=SETUID", "--cap-add=SETGID", "--cap-add=CHOWN",
                 "--cap-add=DAC_OVERRIDE", "--cap-add=KILL", "--cap-add=FOWNER",
                 "--security-opt=no-new-privileges", "--cpus=1.5", "--memory=1g", "--pids-limit=180",
                 "--label", "lds.eigenaar=" + label, "-v", volume + ":/data", "-e",
                 "LDS_ORIGIN=https://localhost:8443", image)
    containers.append(cid)
    inspect = json.loads(docker("inspect", cid))[0]
    h = inspect["HostConfig"]
    assert not h["Privileged"] and not h["PidMode"] and h["IpcMode"] != "host"
    assert h["ReadonlyRootfs"] and h["NetworkMode"] == "none"
    assert h["Memory"] == 1024**3 and h["PidsLimit"] == 180
    assert all(m["Type"] == "volume" and m["Destination"] in ("/data", "/var/lib/postgresql")
               for m in inspect["Mounts"])
    print("Zonder hostmappen, hostnetwerk of hostapparaten. Rootbestandssysteem alleen-lezen.", flush=True)
    return cid


def start(cid):
    docker("start", cid)
    for i in range(75):
        if docker("inspect", "-f", "{{.State.Running}}", cid) != "true":
            logs = docker("logs", cid, check=False)
            print("Status bij startfout", docker("inspect", "-f", "{{.State.ExitCode}}", cid))
            # Uitsluitend geanonimiseerde foutcategorieën.
            raw = sp.run(["docker", "logs", "--tail", "60", cid], capture_output=True, text=True)
            data = (logs + raw.stderr).lower()
            for word in ("read-only", "permission denied", "not permitted", "error", "fatal", "postgres",
                         "no such file", "forgejo", "onbekende", "beheerlaag", "geconfigureerd",
                         "invalid", "ongeldig", "authenticat", "directory", "denied", "database"):
                if word in data:
                    print("Diagnose", word)
            raise RuntimeError("De container stopte tijdens initialisatie")
        if docker("exec", cid, "bash", "-c",
                  "/usr/local/lib/lds/controle.sh >/dev/null 2>&1 && echo ok", check=False) == "ok":
            print("De drie gezondheidsproeven antwoorden", flush=True)
            return
        time.sleep(1)
    raise RuntimeError("Opstarttijd overschreden")


def api(cid, route, payload=None, csrf=None):
    cmd = ["exec", "-i", "-u", "studio", cid, "curl", "-q", "--noproxy", "*",
           "--cacert", "/data/studio/tls.crt", "-b", "/data/studio/tmp/cookies", "-c",
           "/data/studio/tmp/cookies", "-sS", "--max-time", "12", "-H", "Content-Type: application/json",
           "-H", "Idempotency-Key: " + secrets.token_hex(10)]
    if csrf:
        cmd.extend(["-H", "X-LDS-CSRF: " + csrf])
    if payload is not None:
        cmd.extend(["--data-binary", "@-"])
    cmd.append("https://localhost:8443/v1/" + route)
    r = json.loads(docker(*cmd, body=json.dumps(payload) if payload is not None else None))
    if "error" in r:
        raise RuntimeError("API weigerde operatie " + route.split("/")[0])
    return r


def stop(cid):
    docker("stop", "--time", "42", cid)
    exitcode = docker("inspect", "-f", "{{.State.ExitCode}}", cid)
    print("Afsluiting via SIGTERM, exitcode", exitcode, flush=True)
    assert exitcode == "0"


try:
    cid = boot(tag)
    start(cid)
    code = docker("exec", "-u", "studio", cid, "cat", "/data/studio/startcode")
    assert len(code) > 30
    auth = {"login": "eigenaar", "password": secrets.token_urlsafe(27), "code": code}
    api(cid, "bootstrap", auth)
    csrf = api(cid, "session")["user"]["csrf"]
    p = api(cid, "projects/import", {"name": "Herstartproef", "target": "web", "confirm": True}, csrf)
    job = api(cid, "goals", {"goal": "Controleer na een herstart", "project": p["id"]}, csrf)
    for _ in range(26):
        status = api(cid, "state")["studio"]["projects"][p["id"]]["git"]
        if status == "SYNCED":
            break
        time.sleep(1)
    assert status == "SYNCED", status
    print("Privérepository en taak duurzaam opgeslagen", flush=True)
    stop(cid)
    start(cid)
    restored = api(cid, "state")["studio"]
    assert restored["projects"][p["id"]]["sha"] == p["commit"]
    assert restored["goals"][job["id"]]["state"] == "QUEUED"
    assert api(cid, "projects/" + p["id"] + "/source")["commit"] == p["commit"]
    assert not api(cid, "session")["bootstrap"]
    print("Herstart behoudt de sessie, Git-versie, instellingen en wachtende taak", flush=True)
    # De ondersteunde identiteit van een andere dienst heeft geen toegang tot de studio.
    refused = sp.run(["docker", "exec", "-u", "smid", cid, "test", "-r", "/data/studio/db.url"],
                     capture_output=True)
    assert refused.returncode == 1
    print("Lezen van het databasebestand door de andere procesidentiteit geweigerd", flush=True)
    stop(cid)
    worker = docker("run", "--rm", "--pull=never", "--network=none", "--read-only",
                    "--cap-drop=ALL", "--security-opt=no-new-privileges", "--memory=96m",
                    "--pids-limit=30", tag + "-worker", "version")
    assert worker == "0.1.0"
    print("Afzonderlijk workerimage antwoordt met versie", worker)
finally:
    for c in containers:
        if docker("inspect", "-f", '{{index .Config.Labels "lds.eigenaar"}}', c, check=False) == label:
            docker("rm", "-f", "-v", c)
    if docker("volume", "inspect", "-f", '{{index .Labels "lds.eigenaar"}}', volume, check=False) == label:
        docker("volume", "rm", volume)
    print("Eigen proefcontainers en proefvolume opgeruimd")
