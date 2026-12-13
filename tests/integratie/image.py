#!/usr/bin/env python3
"""Geïsoleerde Docker-proef zonder publicatie van netwerkpoorten of hostmappen."""

import json
import hashlib
import os
import secrets
import signal
import subprocess as sp
import sys
import time


def docker(*args, body=None, check=True):
    cmd = ["docker", *args]
    p = sp.run(cmd, input=body, capture_output=True, text=True, timeout=100)
    if p.returncode and check:
        raise RuntimeError(f"Docker {args[0]} eindigde met {p.returncode}")
    return p.stdout.strip()


tag = os.environ["LDS_IMAGE"]
if not tag.startswith("lds-") or "/" in tag or not __debug__:
    sys.exit("Gebruik een lokale LDS-testtag")
herstelvm = "--herstelvm" in sys.argv
if herstelvm and not {"--herstel", "--wizard"} <= set(sys.argv[1:]):
    sys.exit("Gebruik --herstelvm alleen met de gewone herstel- en wizardproef")
formulier = "--formulier" in sys.argv
if formulier and set(sys.argv[1:]) != {"--formulier"}:
    sys.exit("Gebruik --formulier afzonderlijk")
upgrade = "--upgrade" in sys.argv
oud = os.environ.get("LDS_UPGRADE_FROM", tag + "-schema3")
signaal = "--signaal" in sys.argv
if signaal and set(sys.argv[1:]) != {"--signaal"}:
    sys.exit("Gebruik --signaal afzonderlijk")
if upgrade and (oud != tag + "-schema3" or {"--wizard", "--herstel", "--proef"}.intersection(sys.argv)):
    sys.exit("Gebruik --upgrade afzonderlijk met de bijbehorende testversie")
label = "lds-proef-" + secrets.token_hex(7)
volume = docker("volume", "create", "--label", "lds.eigenaar=" + label, label)
containers = []
volumes = [volume]
wizard = "--wizard" in sys.argv
probe = "--proef" in sys.argv or wizard
drill = "--herstel" in sys.argv or probe or signaal
network = "none"
domain = "studio.invalid" if formulier else "studio.test" if drill else "localhost"
base = "https://" + domain + ":8443"
if drill:
    network = docker(
        "network",
        "create",
        "--internal",
        "--opt",
        "com.docker.network.bridge.gateway_mode_ipv4=isolated",
        "--label",
        "lds.eigenaar=" + label,
        label + "-net",
    )


def boot(image, store=volume):
    # Vervang uitsluitend het opslagpad, de externe registerverwijzing en de gepubliceerde
    # netwerkpoort. Gebruik de werkelijke standaardrechten van Docker in de formulierproef.
    begin = [
        "--cpus=2",
        "--memory=4096m",
        "--group-add=568",
        "--restart=unless-stopped",
        "--env=TZ=Europe/Amsterdam",
        "--env=NVIDIA_VISIBLE_DEVICES=void",
    ] if formulier else [
        "--read-only",
        "--tmpfs",
        "/run:rw,nosuid,nodev,noexec,size=16m",
        "--cap-drop=ALL",
        "--cap-add=SETUID",
        "--cap-add=SETGID",
        "--cap-add=CHOWN",
        "--cap-add=DAC_OVERRIDE",
        "--cap-add=KILL",
        "--cap-add=FOWNER",
        "--security-opt=no-new-privileges",
        "--cpus=1.5",
        "--memory=1g",
        "--pids-limit=180",
    ]
    cid = docker(
        "create",
        "--pull=never",
        "--network=" + network,
        "--cgroupns=private",
        *(["-e", "LDS_HEALTH_FILE=/run/gezondheid"] if signaal else []),
        *(["--network-alias", domain] if drill else []),
        *begin,
        "--label",
        "lds.eigenaar=" + label,
        "-v",
        store + ":/data",
        "-e",
        "LDS_ORIGIN=" + base,
        image,
    )
    containers.append(cid)
    inspect = json.loads(docker("inspect", cid))[0]
    h = inspect["HostConfig"]
    assert not h["Privileged"] and not h["PidMode"] and h["IpcMode"] != "host"
    assert h["NetworkMode"] == network and not h["Devices"] and not h["PortBindings"]
    if formulier:
        assert not h["ReadonlyRootfs"] and not h["CapAdd"] and not h["CapDrop"]
        assert h["Memory"] == 4096 * 1024**2 and h["NanoCpus"] == 2_000_000_000
        assert h["RestartPolicy"]["Name"] == "unless-stopped" and h["GroupAdd"] == ["568"]
    else:
        assert h["ReadonlyRootfs"]
        assert h["Memory"] == 1024**3 and h["PidsLimit"] == 180 and h["NanoCpus"] == 1_500_000_000
    assert h["CgroupnsMode"] == "private"
    assert all(
        m["Type"] == "volume" and m["Destination"] in ("/data", "/var/lib/postgresql")
        for m in inspect["Mounts"]
    )
    if formulier:
        print("Formulierprofiel met standaardrechten en eigen gegevensvolume, zonder netwerkpublicatie.", flush=True)
    else:
        print("Zonder hostmappen, hostnetwerk of hostapparaten. Rootbestandssysteem alleen-lezen.", flush=True)
    return cid


def controleer_processen(cid):
    velden = docker(
        "exec", cid, "awk",
        'FNR==1 {proc=$2} /^Uid:/ {uid=$2} /^CapBnd:/ {set=$2} /^CapEff:/ {eff=$2} '
        '/^NoNewPrivs:/ {print proc, uid, set, eff, $2}',
        "/proc/1/status",
    )
    assert velden == "tini 0 00000000000000eb 00000000000000eb 1", "Init heeft een afwijkend rechtenprofiel"
    rollen = {"lds-studio": "16321", "forgejo": "16322", "postgres": "999"}
    regels = docker(
        "exec", cid, "bash", "-ec",
        """for f in /proc/[0-9]*/status; do
          awk 'FNR==1 {proc=$2} /^Uid:/ {uid=$2} /^CapBnd:/ {set=$2} /^CapEff:/ {eff=$2}
             /^NoNewPrivs:/ {print proc, uid, set, eff, $2}' "$f" 2>/dev/null || true
        done""",
    )
    gezien = set()
    for regel in regels.splitlines():
        gegevens = regel.split()
        if gegevens[0] not in rollen:
            continue
        proc, uid, begrenzing, actief, nnp = gegevens
        assert uid == rollen[proc] and int(begrenzing, 16) == 235
        assert int(actief, 16) == 0 and nnp == "1"
        gezien.add(proc)
    assert gezien == set(rollen), "Onvolledige procescontrole"
    print("Init heeft zes bevoegdheden. Alle drie de diensten draaien zonder effectieve capabilities met NoNewPrivs.", flush=True)


def start(cid):
    docker("start", cid)
    for i in range(75):
        if docker("inspect", "-f", "{{.State.Running}}", cid) != "true":
            logs = docker("logs", cid, check=False)
            print("Status bij startfout", docker("inspect", "-f", "{{.State.ExitCode}}", cid))
            # Uitsluitend geanonimiseerde foutcategorieën.
            raw = sp.run(["docker", "logs", "--tail", "60", cid], capture_output=True, text=True)
            data = (logs + raw.stderr).lower()
            for word in (
                "read-only",
                "permission denied",
                "not permitted",
                "error",
                "fatal",
                "postgres",
                "no such file",
                "forgejo",
                "onbekende",
                "beheerlaag",
                "geconfigureerd",
                "invalid",
                "ongeldig",
                "authenticat",
                "directory",
                "denied",
                "database",
            ):
                if word in data:
                    print("Diagnose", word)
            raise RuntimeError("De container stopte tijdens initialisatie")
        if (
            docker(
                "exec",
                cid,
                "bash",
                "-c",
                "/usr/local/lib/lds/controle.sh >/dev/null 2>&1 && echo ok",
                check=False,
            )
            == "ok"
        ):
            if docker("inspect", "-f", "{{.Config.Image}}", cid) == tag:
                controleer_processen(cid)
            print("De drie gezondheidsproeven antwoorden", flush=True)
            return
        time.sleep(1)
    raise RuntimeError("Opstarttijd overschreden")


def api(cid, route, payload=None, csrf=None):
    cmd = [
        "exec",
        "-i",
        "-u",
        "studio",
        cid,
        "curl",
        "-q",
        "--noproxy",
        "*",
        "--cacert",
        "/data/studio/tls.crt",
        "-b",
        "/data/studio/tmp/cookies",
        "-c",
        "/data/studio/tmp/cookies",
        "-sS",
        "--max-time",
        "12",
        "-H",
        "Content-Type: application/json",
        "-H",
        "Idempotency-Key: " + secrets.token_hex(10),
    ]
    if formulier:
        cmd.extend(["--connect-to", domain + ":8443:localhost:8443"])
    if csrf:
        cmd.extend(["-H", "X-LDS-CSRF: " + csrf])
    if payload is not None:
        cmd.extend(["-H", "Origin: " + base, "--data-binary", "@-"])
    cmd.append(base + "/v1/" + route)
    r = json.loads(docker(*cmd, body=json.dumps(payload) if payload is not None else None))
    if "error" in r:
        raise RuntimeError("API weigerde operatie " + route.split("/")[0])
    return r


def stop(cid):
    docker("stop", "--timeout", "42", cid)
    exitcode = docker("inspect", "-f", "{{.State.ExitCode}}", cid)
    print("Afsluiting via SIGTERM, exitcode", exitcode, flush=True)
    assert exitcode == "0"


def extra_volume():
    store = docker("volume", "create", "--label", "lds.eigenaar=" + label, label + "-" + str(len(volumes)))
    volumes.append(store)
    return store


def koppel(cid, role, csrf):
    grant = api(cid, "workers/invite", {"name": "Proef " + role, "role": role}, csrf)
    cert = docker("exec", "-u", "studio", cid, "cat", "/data/studio/tls.crt")
    store = extra_volume()
    docker(
        "run",
        "-i",
        "--rm",
        "--network=none",
        "--read-only",
        "--security-opt=no-new-privileges",
        "--entrypoint=bash",
        "-v",
        store + ":/werk",
        tag,
        "-ceu",
        'umask 077; IFS= read -r code; printf %s "$code" > /werk/koppelcode; cat > /werk/ca; chown -R 16323:16323 /werk',
        body=grant["code"] + "\n" + cert + "\n",
    )
    wid = docker(
        "run",
        "-d",
        "--pull=never",
        "--network=" + network,
        "--read-only",
        "--cap-drop=ALL",
        "--security-opt=no-new-privileges",
        "--cpus=0.25",
        "--memory=128m",
        "--pids-limit=40",
        "--label",
        "lds.eigenaar=" + label,
        "-v",
        store + ":/werk",
        tag + ("-proef" if probe and role == "ci" else "-worker"),
        "-role",
        role,
        "-url",
        base,
        "-ca",
        "/werk/ca",
        "-state",
        "/werk/identiteit",
        "-code-file",
        "/werk/koppelcode",
    )
    containers.append(wid)
    config = json.loads(docker("inspect", wid))[0]
    assert config["Config"]["User"] == "16323:16323"
    assert all(m["Destination"] == "/werk" and m["Name"] == store for m in config["Mounts"])
    for _ in range(24):
        if api(cid, "state")["studio"]["nodes"][grant["id"]]["state"] == "READY":
            return grant["id"]
        time.sleep(0.5)
    raise RuntimeError("Geen workerheartbeat voor " + role)


def kluis(action, store, inputdata):
    mount = store + ":/data" + (":ro" if action == "bewaar" else "")
    cmd = [
        "docker",
        "run",
        "-i",
        "--rm",
        "--network=none",
        "--read-only",
        "--security-opt=no-new-privileges",
        "--cpus=1",
        "--memory=256m",
        "--entrypoint=lds-kluis",
        "-v",
        mount,
        tag,
        action,
    ]
    p = sp.run(cmd, input=inputdata, capture_output=True, timeout=140)
    if p.returncode:
        # Alleen bekende foutsoorten rapporteren.
        for term in (
            "bijzonder bestand",
            "onverwachte bestandseigenaar",
            "onvoldoende",
            "invalid",
            "kopie",
            "db",
            "onvolledig",
            "herstel",
            "permission denied",
            "no such file",
        ):
            if term in p.stderr.decode(errors="ignore"):
                print("Kluisdiagnose", term)
        raise RuntimeError("Kluisopdracht gestopt")
    return p.stdout


def extra_kluisproef(cid):
    from pathlib import Path
    import tempfile
    with tempfile.TemporaryDirectory(dir=os.environ["TMPDIR"]) as td:
        plek = Path(td)
        secret, backup = plek/"sleutel", plek/"kopie"
        tool = ["python3","scripts/labkopie.py"]
        def opdracht(act, expected, store=volume, owner=label, key=secret):
            args=[*tool,act,"--sleutel",key,"--kopie",backup,"--volume",store,"--eigenaar",owner]
            result=sp.run(args,capture_output=True,timeout=140,text=True)
            assert result.returncode==expected,(act,expected,result.returncode,result.stderr[:96])
            return result.stdout.strip()
        opdracht("nieuw",0)
        opdracht("nieuw",1)
        assert not secret.stat().st_mode & 0o077
        opdracht("bewaar",1)
        assert not backup.exists()
        stop(cid)
        opdracht("bewaar",1,owner=label+"-ander")
        assert not backup.exists()
        text=opdracht("bewaar",0)
        with backup.open("rb") as f:
            assert text == "SHA-256 " + hashlib.file_digest(f,"sha256").hexdigest()
        assert not backup.stat().st_mode & 0o077
        opdracht("bewaar",1)
        empty=extra_volume()
        wrong=plek/"andere"
        opdracht("nieuw",0,key=wrong)
        opdracht("herstel",1,empty,key=wrong)
        opdracht("herstel",0,empty)
        opdracht("herstel",1,empty)
        print("F111 PASS Lokale kluis weigert een actief of vreemd volume en bewaart de controleerbare kopie")
        print("F112 PASS Herstel geweigerd met een andere sleutel en in bezet doel, juiste sleutel opent leeg volume")
        return empty


def restore_drill(cid, auth, project, job, csrf):
    assert json.loads(docker("network", "inspect", network))[0]["Internal"]
    nodes = {role: koppel(cid, role, csrf) for role in ("maker", "audit", "ci")}
    if wizard:
        result = sp.run(
            ["node", "tests/e2e/registratie.mjs"],
            input=json.dumps(
                {"cid": cid, "owner": label, "login": auth["login"], "password": auth["password"]}
            ),
            text=True,
            capture_output=True,
            timeout=170,
        )
        for part in result.stderr.splitlines():
            if part.startswith("Eerste navigatie "):
                print("Browser",part,flush=True)
        if result.returncode:
            for part in result.stderr.splitlines()[:24]:
                if any(txt in part for txt in ("getBy","Timeout", "Error:", "Expected", "Received", "registratie.mjs:", "net::")):
                    print("Browser", part.strip()[:190])
            raise RuntimeError("De Forgejo-wizard is niet bevestigd")
        runner = json.loads(result.stdout)
        assert runner.pop("hersteld") is True
        print("F166 PASS De aanmeldpagina herkent een onbereikbare dienst met een HTML-fout en laat dezelfde invoer opnieuw indienen", flush=True)
        print(
            "Browser heeft via de wizard de afgeschermde projectproef gestart en gecontroleerd", flush=True
        )
    else:
        runner = api(
            cid,
            "runners/provision",
            {
                "native": probe,
                "name": "Herstelrunner",
                "profile": "linux-docker-amd64",
                "project": project,
                "node": nodes["ci"],
                "cpu": 1,
                "memory": 1024,
                "confirm": True,
            },
            csrf,
        )
    if probe:
        last = None
        for _ in range(77):
            item = api(cid, "state")["studio"]["runners"][runner["id"]]
            if last != item.get("probe"):
                print("Status Forgejo-proef", item.get("probe"), flush=True)
                last = item.get("probe")
            if _ % 5 == 4:
                err = sp.run(["docker", "logs", containers[-1]], capture_output=True, text=True).stderr
                if "Proefdienst beëindigd" in err:
                    break
            if item["state"] != "REGISTERING":
                break
            time.sleep(0.8)
        if item["state"] not in ("READY", "BUSY", "VERIFYING"):
            inspect = sp.run(["docker", "logs", containers[-1]], capture_output=True, text=True)
            for line in inspect.stderr.splitlines()[-10:]:
                for signaal in (
                    "buiten het afgesproken contract",
                    "beëindigd",
                    "geweigerd",
                    "onderbreking",
                    "gestart",
                ):
                    if signaal in line:
                        print("Proefworker meldt", signaal)
            raise RuntimeError("Geen bevestigde pipeline binnen het controlevenster")
        assert item["cleaned"] and item["probe"] == "SYNCED" and item["probe_run"] > 0
        print("Eenmalige workflow voltooid en registratie ingetrokken", flush=True)
    for _ in range(50):
        state = api(cid, "state")["studio"]
        goal = state["goals"][job]
        if goal["state"] == "WAITING_APPROVAL":
            break
        if goal["state"] in ("BLOCKED", "FAILED"):
            raise RuntimeError("Uitgiftepad geblokkeerd")
        time.sleep(0.7)
    assert goal["state"] == "WAITING_APPROVAL", goal["state"]
    app = state["approvals"][goal["approval"]]
    api(
        cid,
        "approvals/" + app["id"] + "/decision",
        {"approve": True, "arguments_hash": app["arguments_hash"], "reason": "Lokale herstelproef"},
        csrf,
    )
    release = api(
        cid, "releases", {"approval_id": app["id"], "arguments_hash": app["arguments_hash"]}, csrf
    )
    for _ in range(35):
        delivery = api(cid, "state")["studio"]["releases"][release["id"]]
        if delivery["forge_status"] == "SYNCED":
            break
        time.sleep(0.5)
    assert delivery["forge_status"] == "SYNCED" and delivery["forge_id"] > 0
    print(
        "Drie geïsoleerde workercontainers leverden één getoetst pakket met bevestigde Forgejo-kopie",
        flush=True,
    )
    assert delivery["image"]["digest"].startswith("sha256:") and goal["used"] == 7
    ticket = api(cid, "issues", {"project": project, "commit": goal["sha"], "title": "Herstel van de catalogus",
                                "body": "Controleer de bron en het pakket na herstel."}, csrf)
    for _ in range(25):
        if api(cid, "state")["studio"]["tickets"][ticket["id"]]["sync"] == "SYNCED":
            break
        time.sleep(0.5)
    else:
        raise RuntimeError("Geen bevestigde melding")
    for wid in containers[1:]:
        docker("stop", "--timeout", "8", wid)
    if herstelvm:
        # Alleen de credentials van de eigen verse proef. Uitsluitend door de
        # vluchtige pijp, geen schijflog of opname in het opstartbestand.
        assert api(cid,"session")["user"]["role"]=="owner"
        oude_sessie = docker("exec","-u","studio",cid,"awk",
            '$6=="__Host-lds" {print $7}',"/data/studio/tmp/cookies")
        assert oude_sessie and "\n" not in oude_sessie
        verwacht = dict(login=auth["login"],password=auth["password"],session=oude_sessie,project=project,
            commit=goal["sha"],release=release["id"],ticket=ticket["id"],digest=release["digest"],
            image=delivery["image"]["archive_sha256"],sbom=delivery["image"]["sbom_sha256"],
            tls=docker("exec","-u","studio",cid,"sha256sum","/data/studio/tls.crt").split()[0])
    extra = extra_kluisproef(cid)
    key = (secrets.token_urlsafe(32) + "\n").encode()
    encrypted = kluis("bewaar", volume, key)
    assert encrypted.startswith(b"LDS-COLD-v1\n") and auth["password"].encode() not in encrypted
    if herstelvm:
        from herstelvm import voer_uit
        voer_uit(tag,verwacht,key+encrypted)
    store = extra_volume()
    kluis("herstel", store, key + encrypted)
    aanvullend = boot(tag, extra)
    start(aanvullend)
    assert "user" not in api(aanvullend,"session")
    api(aanvullend,"login",{"login":auth["login"],"password":auth["password"]})
    herlezen = api(aanvullend,"state")["studio"]
    assert herlezen["stopped"] and herlezen["releases"][release["id"]]["digest"] == release["digest"]
    stop(aanvullend)
    print("F113 PASS Kopie uit het beheercommando start met geldige uitgave en ingetrokken sessie")
    restored = boot(tag, store)
    start(restored)
    assert "user" not in api(restored, "session")
    api(restored, "login", {"login": auth["login"], "password": auth["password"]})
    fresh = api(restored, "state")["studio"]
    result = fresh["releases"][release["id"]]
    assert fresh["stopped"] and all(n["state"] == "REVOKED" for n in fresh["nodes"].values())
    assert result["digest"] == release["digest"] == goal["digest"]
    assert api(restored, "projects/" + project + "/source")["commit"] == goal["sha"]
    b = sp.run(
        [
            "docker",
            "exec",
            "-u",
            "studio",
            restored,
            "curl",
            "-q",
            "--cacert",
            "/data/studio/tls.crt",
            "-b",
            "/data/studio/tmp/cookies",
            "-fsS",
            base + "/v1/artifacts/" + result["artifact"] + "/download",
        ],
        capture_output=True,
        check=True,
    ).stdout
    assert hashlib.sha256(b).hexdigest() == release["digest"]
    assert api(restored, "health")["forgejo"] == "15.0.13+lds.1"
    assert result["image"] == delivery["image"]
    assert fresh["tickets"][ticket["id"]]["number"] >= 1
    assert api(restored, "projects/" + project + "/repository")["tip"] == goal["sha"]
    for route, veld in (("image", "archive_sha256"), ("image-sbom", "sbom_sha256")):
        data = sp.run(["docker", "exec", "-u", "studio", restored,
                       "curl", "-q", "--cacert", "/data/studio/tls.crt", "-b", "/data/studio/tmp/cookies",
                       "-fsS", base + "/v1/releases/" + release["id"] + "/" + route],
                      capture_output=True, check=True, timeout=16).stdout
        assert hashlib.sha256(data).hexdigest() == result["image"][veld]
    print("Melding, branch, OCI-archief en softwarelijst na herstel gecontroleerd")
    print(
        "Herstel in leeg volume behoudt Git, uitgifte en SHA-256. Sessies vervallen en workers ingetrokken.",
        flush=True,
    )
    stop(restored)


def schema(cid):
    versie = docker("exec", "-u", "postgres", cid, "psql", "-XAt", "-d", "studio", "-c",
                    "SELECT count(*) FROM migrations")
    return int(versie)


def upgrade_drill(cid, auth, project, job):
    # Bewaar versie, configuratie en actieve opdrachten op een stilgezet volume.
    van = schema(cid)
    assert van == 3
    oude_id = docker("image", "inspect", oud, "-f", "{{.Id}}")
    nieuwe_id = docker("image", "inspect", tag, "-f", "{{.Id}}")
    assert oude_id != nieuwe_id
    ref = project["commit"]
    pid, gid = project["id"], job["id"]
    stop(cid)
    key = (secrets.token_urlsafe(32) + "\n").encode()
    encrypted = kluis("bewaar", volume, key)
    assert encrypted.startswith(b"LDS-COLD-v1\n") and auth["password"].encode() not in encrypted
    print("Onafhankelijke versleutelde kopie van schema", van, "gemaakt", flush=True)
    newer = boot(tag)
    start(newer)
    naar = schema(newer)
    assert naar > van and api(newer, "health")["schema"] == naar
    assert api(newer, "usage")["assignments"] == 0
    assert api(newer, "projects/" + pid + "/repository")["tip"] == ref
    view = api(newer, "state")["studio"]
    assert view["goals"][gid]["state"] == "QUEUED" and view["projects"][pid]["sha"] == ref
    csrf = api(newer, "session")["user"]["csrf"]
    extra = api(newer, "projects/import", {"name": "Na de migratie", "target": "web", "confirm": True}, csrf)
    for _ in range(35):
        if api(newer, "state")["studio"]["projects"][extra["id"]]["git"] == "SYNCED":
            break
        time.sleep(0.5)
    else:
        raise RuntimeError("Geen nieuwe schrijfactie na de migratie")
    stop(newer)
    start(newer)
    assert schema(newer) == naar
    assert api(newer, "projects/" + extra["id"] + "/repository")["tip"] == extra["commit"]
    stop(newer)
    print("Migratie", van, "naar", naar, "en tweede start behouden sessie, project, taak en nieuwe schrijfactie", flush=True)
    # Controleer dat de oude versie de gemigreerde inhoud nooit opent voor gebruikers.
    refused = boot(oud)
    docker("start", refused)
    for _ in range(75):
        if docker("inspect", "-f", "{{.State.Running}}", refused) == "false":
            break
        time.sleep(1)
    else:
        raise RuntimeError("Oude versie aanvaardde een nieuwer schema")
    rc = docker("inspect", "-f", "{{.State.ExitCode}}", refused)
    raw = sp.run(["docker", "logs", "--tail", "60", refused], capture_output=True, text=True)
    assert rc != "0" and "migratie niet mogelijk" in (raw.stdout + raw.stderr).lower()
    print("Oude versie weigert het nieuwere schema met exitcode", rc, flush=True)
    # Geen in-place teruggang. Een aparte lege bestemming voor de koude kopie.
    store = extra_volume()
    kluis("herstel", store, key + encrypted)
    back = boot(oud, store)
    start(back)
    assert schema(back) == van and "user" not in api(back, "session")
    api(back, "login", {"login": auth["login"], "password": auth["password"]})
    oldview = api(back, "state")["studio"]
    assert oldview["stopped"] and extra["id"] not in oldview["projects"]
    assert oldview["goals"][gid]["state"] == "CANCELED"
    assert api(back, "projects/" + pid + "/repository")["tip"] == ref
    assert api(back, "projects/" + pid + "/source")["commit"] == ref
    stop(back)
    print("Rollback vanuit de kopie bevestigd met oude Git-versie, gestopte taak en ingetrokken sessie", flush=True)


def alarmproef(cid, csrf, doel):
    def meld(status):
        info = {"schema": "lds.health/v1", "health":status, "measured_at": time.strftime("%Y-%m-%dT%H:%M:%SZ",time.gmtime())}
        docker("exec","-i",cid,"bash","-ec",
               "umask 022; cat >/run/nieuw; chmod 0444 /run/nieuw; mv /run/nieuw /run/gezondheid",
               body=json.dumps(info))

    def controle(modus, extern):
        for _ in range(12):
            m = api(cid, "health")["capacity"]
            if m["mode"] == modus and m["external"] == extern:
                return
            time.sleep(0.7)
        raise RuntimeError("Verwachte capaciteitsstand bleef uit")

    def taak():
        return api(cid,"state")["studio"]["goals"][doel]

    controle("STOP","UNKNOWN")
    koppel(cid,"maker",csrf)
    meld("alarm")
    controle("STOP","ALARM")
    assert taak()["used"] == 0
    print("Ontbrekend signaal en bevestigd alarm blokkeren een beschikbare worker",flush=True)
    meld("ok")
    controle("STOP","OK")
    duur = time.monotonic()
    for i in range(10):
        if i%2==0:
            meld("ok")
        assert taak()["used"] == 0
        time.sleep(5)
    assert time.monotonic()-duur>=50
    meld("ok")
    for _ in range(25):
        if taak()["used"] > 0:
            break
        time.sleep(1)
    controle("NORMAL","OK")
    assert taak()["used"] == 1
    print("Eén en dezelfde taak na de afkoeltijd toegewezen. Geen eerdere toewijzing.",flush=True)
    meld("alarm")
    controle("STOP","ALARM")
    assert taak()["used"] == 1
    print("Hernieuwd alarm ontvangen. De administratie van de lopende opdracht blijft intact.",flush=True)
    stop(cid)


def afbreken(signum, frame):
    raise SystemExit(128 + signum)


signal.signal(signal.SIGTERM, afbreken)
try:
    if formulier:
        for extra in [["--cap-drop=ALL"], ["--user=16321:16321"]]:
            geval = sp.run([
                "docker", "run", "--rm", "--label", "lds.eigenaar=" + label, "--pull=never",
                "--network=none", "--read-only", "--memory=96m", "--pids-limit=20", *extra,
                "-e", "LDS_ORIGIN=" + base, tag,
            ], capture_output=True, timeout=20)
            assert geval.returncode == 78
            assert b"initrechten" in geval.stderr or b"standaardstart" in geval.stderr
            print("Onvolledig initprofiel geweigerd met exitcode", geval.returncode)
    cid = boot(oud if upgrade else tag)
    start(cid)
    software=docker("exec","-u","studio",cid,"sha256sum","/usr/local/bin/lds-studio")
    assert len(software.split()[0])==64
    for gebruiker in ("studio","smid","postgres"):
        docker("exec","-u",gebruiker,cid,"test","!","-w","/usr/local/bin/lds-studio")
    if not upgrade:
        import ssl
        leaf = docker("exec", "-u", "studio", cid, "cat", "/data/studio/tls.crt")
        shown = docker("exec", "-u", "studio", cid, "lds-studio", "vingerafdruk")
        assert shown.splitlines()[0] == "SHA-256 " + hashlib.sha256(ssl.PEM_cert_to_DER_cert(leaf)).hexdigest()
        assert len(shown.splitlines()) == 2 and "Geldig tot " in shown
        print("Openbare vingerafdruk onafhankelijk nagerekend voor de eerste aanmelding", flush=True)
    code = docker("exec", "-u", "studio", cid, "cat", "/data/studio/startcode")
    assert len(code) > 30
    auth = {"login": "eigenaar", "password": secrets.token_urlsafe(27), "code": code}
    api(cid, "bootstrap", auth)
    docker("exec","-u","studio",cid,"test","!","-e","/data/studio/startcode")
    csrf = api(cid, "session")["user"]["csrf"]
    p = api(cid, "projects/import", {"name": "Herstartproef", "target": "web", "confirm": True}, csrf)
    job = api(cid, "goals", {"goal": "Controleer na een herstart", "project": p["id"], "build_image": True, "advice": True}, csrf)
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
    refused = sp.run(
        ["docker", "exec", "-u", "smid", cid, "test", "-r", "/data/studio/db.url"], capture_output=True
    )
    assert refused.returncode == 1
    print("Lezen van het databasebestand door de andere procesidentiteit geweigerd", flush=True)
    assert software==docker("exec","-u","studio",cid,"sha256sum","/usr/local/bin/lds-studio")
    print("Drie procesrollen hebben geen schrijfrecht op de Studio-binary. SHA-256 na herstart ongewijzigd.",flush=True)
    if not upgrade:
        meting = api(cid, "health")["capacity"]
        assert meting["valid"] and meting["cpu_milli"] == (2000 if formulier else 1500)
        assert meting["memory_limit_mib"] == (4096 if formulier else 1024)
        assert meting["disk_free_mib"]>1024 and meting["memory_free_mib"]>0
        assert meting["external"]==("UNKNOWN" if signaal else "UNCONFIGURED")
        print("Eigen CPU-grens en geheugenlimiet gemeten. Volumecontrole actief.", flush=True)
    if upgrade:
        upgrade_drill(cid, auth, p, job)
    elif signaal:
        alarmproef(cid, csrf, job["id"])
    elif drill:
        restore_drill(cid, auth, p["id"], job["id"], csrf)
    else:
        stop(cid)
    worker = docker(
        "run",
        "--rm",
        "--pull=never",
        "--network=none",
        "--read-only",
        "--cap-drop=ALL",
        "--security-opt=no-new-privileges",
        "--memory=96m",
        "--pids-limit=30",
        tag + "-worker",
        "version",
    )
    assert worker == "0.1.1"
    print("Afzonderlijk workerimage antwoordt met versie", worker)
finally:
    eigen = docker("ps", "-aq", "--no-trunc", "--filter", "label=lds.eigenaar=" + label)
    for c in set(containers + eigen.splitlines()):
        if docker("inspect", "-f", '{{index .Config.Labels "lds.eigenaar"}}', c, check=False) == label:
            docker("rm", "-f", "-v", c)
    for v in volumes:
        if docker("volume", "inspect", "-f", '{{index .Labels "lds.eigenaar"}}', v, check=False) == label:
            docker("volume", "rm", v)
    if network != "none":
        docker("network", "rm", network)
    print("Eigen proefcontainers, volumes en testnetwerk opgeruimd")
