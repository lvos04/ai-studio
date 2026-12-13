#!/usr/bin/env python3
"""Sequentiële lokale controles. Geen CI-dienst of productieverbinding nodig."""

import argparse
import datetime as dt
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import signal
import subprocess as sp
import sys
import time

from bewijsstukken import verzamel
from forgejobouw import geldig
from imagebewijs import gegevens

root = Path(__file__).resolve().parents[1]
k = Path(os.environ["KETEN"]).resolve()
logs = k / "logs"
tests = {}
linux_programmas = (
    "lds-studio",
    "lds-worker",
    "lds-kluis",
    "lds-koppeling",
    "lds-attest",
    "lds-mcp",
    "forgejo",
)
lock = 'flock "$LDS_STACK_LOCK" '
lab = lock + "python3 scripts/lab.py "
demo = lab + "python3 scripts/demolab.py "
browser = "LDS_SCENARIO=functies " + demo + "--gekoppeld npm run test:e2e"


def add(name, command, meet="", timeout=600):
    tests[name] = (command, meet, timeout)


def functies(name, env, pattern, timeout=600):
    add(name, env + " " + browser + " -- -g '" + pattern + "'", name, timeout)


add("bouwen", "bash studio.sh bouwen")
add("onderdelen", "python3 scripts/afhankelijkheden.py")
add("software", lock + "python3 scripts/software.py")
add(
    "meldingen",
    lock
    + """bash -ec 'python3 scripts/meldingen.py && PYTHONPATH="$PWD/scripts" python3 tests/integratie/versies.py'""",
)
add(
    "hulpmiddelen",
    "go version && node --version && npm --version && python3 --version && "
    "psql --version && git --version && go mod verify",
)
add(
    "statisch",
    "go vet -p 2 ./... && git diff --check && go run -p 2 ./cmd/schema -controleer",
)
add(
    "schema",
    'PYTHONPATH="$KETEN/cache/openapi" python3 tests/integratie/contract.py --schema --openapi',
)
add("protocol", 'PYTHONPATH="$PWD" python3 tests/integratie/redactie.py')
add("go", lab + "go test -count=1 -p 2 -v ./...")
add(
    "invoer",
    "LDS_TEST_IMPORT=1 " + lab + "bash -ec 'python3 scripts/bronnenlab.py maak && "
    "go test -count=1 -p 2 -v ./internal/upstream && python3 scripts/bronnenlab.py intrekken tuinboek'",
)
add(
    "race",
    lab + "go test -race -p 2 -count=1 -v ./internal/studio ./internal/capacity "
    "./internal/worker ./internal/gitstore ./internal/forge ./internal/broker",
    timeout=1200,
)
add("aanroepen", demo + "python3 tests/integratie/aanroepen.py", "aanroepen")
add(
    "belasting",
    demo + "--gekoppeld python3 tests/integratie/belasting.py",
    "belasting",
    timeout=850,
)
add("gebruik", "python3 tests/integratie/start.py", timeout=1500)
add("pakket", "python3 scripts/pakket.py", timeout=1700)
add(
    "bewaren",
    'PYTHONPATH="$PWD/scripts" python3 tests/integratie/bewaren.py',
    "bewaren",
    timeout=3000,
)
add(
    "zipbrowser",
    'PYTHONPATH="$PWD/scripts" python3 tests/integratie/zipbrowser.py',
    "zipbrowser",
    timeout=1800,
)
add(
    "werkvm",
    'CGO_ENABLED=0 go build -p 2 -trimpath -buildvcs=false -ldflags="-s -w" '
    '-o "$KETEN/bin/lds-gast" ./tests/werkvm && LDS_TEST_WERKVM=1 '
    + demo
    + "npm run test:e2e",
    "werkvm",
)
add(
    "workerwissel",
    "python3 scripts/worker-voorganger.py && LDS_TEST_WISSEL=1 "
    + browser
    + " -- -g 'Worker naar een gecontroleerde opvolger'",
    "workerwissel",
)
add("browser", demo + "npm run test:e2e", "browser")
add(
    "rondleiding", "LDS_TEST_RONDLEIDING=1 LDS_BROWSERPROEF=1 " + browser, "rondleiding"
)
add("functies", browser, "functies", 900)
add(
    "browserworker",
    lock
    + "bash -ec 'go test -p 2 -count=1 -tags browserproef -v ./internal/browserprobe && node tests/e2e/lijsten.mjs'",
)
functies(
    "sjablonen", "LDS_TEST_SJABLOON=1 LDS_BROWSERPROEF=1", "Projectsjablonen en de zelf"
)
functies("browserjob", "LDS_TEST_BROWSERJOB=1", "Automatische browserproef")
functies("toegang", "LDS_TEST_TOEGANG=1", "Toetsenbord en toegankelijke bediening")
functies("ondertekening", "LDS_TEST_SIGN=1", "Losse ondertekening")
functies("import", "LDS_TEST_IMPORT=1", "Bestaande repositories")
functies("incident", "LDS_TEST_INCIDENT=1", "Incident met broninstructie")
functies(
    "gitstoring", "LDS_TEST_GITSTORING=1", "Herstelbediening bij uitgevallen Git-dienst"
)
functies("webimage", "LDS_TEST_APP=1", "Webapp als container")
functies(
    "cli-browser",
    "LDS_TEST_CLI=1 LDS_TEST_KIRO=1 LDS_TEST_CURSOR=1",
    "Programmacontroles",
)
functies(
    "ontwerp",
    "LDS_TEST_OFFLINE=1",
    "Twee lokale programma’s en een aparte functieproef",
    timeout=1400,
)
functies(
    "projectvraag",
    "LDS_TEST_OFFLINE=1 LDS_TEST_VRAAG=1",
    "Projectgesprek met twee lokale programma",
    timeout=1950,
)
for engine in ("chromium", "firefox", "webkit"):
    functies(engine, "LDS_TEST_BROWSER=" + engine, "Browsercontrole op tablet")
add("image", lock + "bash packaging/truenas/maak-image.sh", timeout=1200)
add("archief", lock + "python3 tests/integratie/offline.py")
add("wizard", lock + "python3 tests/integratie/formulier.py")
add(
    "appwizard",
    lock
    + "bash -ec 'python3 tests/integratie/appformulier.py && python3 tests/integratie/register.py --webapp'",
)
add("register", lock + "python3 tests/integratie/register.py")
add("afscherming", lock + "python3 tests/integratie/afscherming.py")
add(
    "herstel",
    lock + "python3 tests/integratie/image.py --herstel --wizard --herstelvm",
    timeout=900,
)
add("upgrade", lock + "python3 tests/integratie/image.py --upgrade")
add("signaal", lock + "python3 tests/integratie/image.py --signaal")
add("koppelingen", lock + "python3 scripts/adapterlab.py")
add("webdienst", lock + "python3 tests/integratie/webimage.py")
add(
    "windows",
    'mkdir -p "$KETEN/windows" && '
    'CGO_ENABLED=0 go build -mod=readonly -p 2 -trimpath -buildvcs=false -ldflags="-s -w -buildid=" '
    '-o "$KETEN/bin/lds-media" ./templates/windows && '
    "GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -mod=readonly -p 2 -trimpath -buildvcs=false "
    '-ldflags="-s -w -buildid= -H windowsgui" -o "$KETEN/windows/MediaProef.exe" ./templates/windows && '
    'file -b "$KETEN/windows/MediaProef.exe" && (cd "$KETEN/windows" && sha256sum MediaProef.exe)',
)
add("media", lock + "node tests/e2e/mediaproef.mjs")
add("vensters", lock + "python3 tests/integratie/vensters.py", timeout=600)
add("android", "python3 templates/android/bouw.py")
add(
    "emulator",
    lock + "python3 templates/android/proef.py --virtualisatie",
    timeout=1500,
)
add(
    "catalogus",
    'CGO_ENABLED=0 go build -p 2 -trimpath -o "$KETEN/bin/lds-attest" ./cmd/attest && '
    "python3 scripts/proefcatalogus.py",
)
add(
    "opstartbeeld",
    lock + "bash -ec 'bash templates/os/iso.sh && python3 templates/os/proef.py && "
    "python3 templates/os/scherm.py --test'",
    timeout=1200,
)
add("hervatten", 'PYTHONPATH="$PWD/scripts" python3 tests/integratie/hervatten.py')
add("schermdekking", "node scripts/schermdekking.mjs")
add("geheimen", "gitleaks git --redact --no-banner && python3 scripts/broncontrole.py")

basis = [
    "bouwen",
    "hulpmiddelen",
    "statisch",
    "protocol",
    "hervatten",
    "go",
    "invoer",
    "browser",
    "aanroepen",
    "gebruik",
]
uitgebreid = [
    "schema",
    "onderdelen",
    "race",
    "belasting",
    "werkvm",
    "workerwissel",
    "pakket",
    "bewaren",
    "zipbrowser",
    "functies",
    "browserworker",
    "sjablonen",
    "browserjob",
    "rondleiding",
    "toegang",
    "ondertekening",
    "import",
    "incident",
    "gitstoring",
    "webimage",
    "chromium",
    "firefox",
    "webkit",
]
containers = [
    "image",
    "archief",
    "software",
    "meldingen",
    "wizard",
    "appwizard",
    "register",
    "afscherming",
    "herstel",
    "upgrade",
    "signaal",
    "webdienst",
]
platforms = [
    "windows",
    "media",
    "vensters",
    "android",
    "emulator",
    "catalogus",
    "opstartbeeld",
]
alles = (
    platforms
    + basis
    + uitgebreid
    + containers
    + [
        "koppelingen",
        "cli-browser",
        "ontwerp",
        "projectvraag",
        "schermdekking",
        "geheimen",
    ]
)


def git(*args):
    return sp.check_output(
        ["git", *args], text=True, cwd=root, stderr=sp.DEVNULL
    ).strip()


def utc():
    return dt.datetime.now(dt.timezone.utc).isoformat(timespec="seconds")


def schrijf(path, obj):
    tmp = path.with_suffix(".nieuw")
    tmp.write_text(json.dumps(obj, indent=2, ensure_ascii=False) + "\n")
    tmp.replace(path)


def sha(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def resultaten(name, summary, start):
    if not name:
        return
    samples = []
    for path in sorted((logs / "contract" / name).glob("*.json")):
        if path.stat().st_mtime_ns >= start:
            obj = json.loads(path.read_bytes())
            if obj.get("afwijkingen"):
                raise RuntimeError("Schema-afwijking in " + name)
            samples.append(obj)
    if not samples or not any(s.get("routes") for s in samples):
        raise RuntimeError("Geen nieuwe contractmeting in " + name)
    summary["contract"] = samples


def browser_hash(dest, name):
    pad = dest / "bereik" / name
    if not pad.exists():
        return None
    if not pad.is_dir() or pad.is_symlink():
        raise ValueError("Ongeldige map voor browserdekking")
    h = hashlib.sha256()
    for entry in sorted(pad.iterdir()):
        if not entry.is_file() or entry.is_symlink() or entry.suffix != ".json":
            raise ValueError("Onverwachte invoer voor browserdekking")
        h.update(entry.name.encode() + b"\0" + sha(entry).encode())
    return h.hexdigest()


def meetmap(rev, naam):
    basis = (logs / "ci").resolve()
    if not re.fullmatch(re.escape(rev[:12]) + r"-[a-f0-9]{8}", naam):
        raise ValueError("Geef de meetmap van deze commit op, zonder pad")
    dest = basis / naam
    if not dest.is_dir() or dest.is_symlink() or dest.resolve().parent != basis:
        raise ValueError("Ongeldige meetmap")
    return dest


def controleer_omgeving(dest, state, rev):
    if (
        state["schema"] != "lds.controle/v1"
        or state["commit"] != rev
        or state["gewijzigd"]
        or "einde" in state
        or state["keuze"] != alles
        or [s["naam"] for s in state["stappen"]] != alles[: len(state["stappen"])]
    ):
        raise ValueError(
            "Hervatten kan alleen bij een onderbroken volledige reeks op dezelfde schone commit"
        )
    for s in state["stappen"]:
        name = s["naam"]
        log = dest / (name + ".txt")
        if (
            s["exitcode"] != 0
            or s["commando"] != tests[name][0]
            or s["bestand"] != log.name
            or log.is_symlink()
            or s["sha256"] != sha(log)
        ):
            raise ValueError("Mislukte of gewijzigde stap " + name)
        if browser_hash(dest, name) != s["browser_hash"]:
            raise ValueError("Afwijkende browserdekking bij " + name)
        if "junit_sha256" in s:
            xml = dest / (name + ".xml")
            if xml.is_symlink() or sha(xml) != s["junit_sha256"]:
                raise ValueError("Andere browserresultaten bij " + name)
        for obj in s["stukken"]:
            pad = dest / obj["bestand"]
            if (
                pad.resolve().parent != dest / "stukken" / name
                or pad.is_symlink()
                or pad.stat().st_size != obj["bytes"]
                or sha(pad) != obj["sha256"]
            ):
                raise ValueError("Gewijzigd bewijs bij " + name)
        if name == "bouwen":
            if set(s["linux"]) != set(linux_programmas) or any(
                sha(k / "bin" / t) != h for t, h in s["linux"].items()
            ):
                raise ValueError("Gewijzigde Linux-bouw")
        if name == "image" and s["images"] != gegevens(rev):
            raise ValueError("Gewijzigd containerimage")
    toegestaan = {s["naam"] for s in state["stappen"]}
    if len(toegestaan) < len(alles):
        toegestaan.add(alles[len(toegestaan)])
    for groep in ("stukken", "bereik"):
        basis = dest / groep
        if basis.is_symlink() or (
            basis.exists()
            and any(p.name not in toegestaan or p.is_symlink() for p in basis.iterdir())
        ):
            raise ValueError("Onverwacht materiaal in " + groep)


def hervat(dest, rev):
    pad = dest / "meting.json"
    if pad.is_symlink() or (dest / "afgebroken").is_symlink():
        raise ValueError("De meetmap moet eigen bestanden bevatten")
    state = json.loads(pad.read_bytes())
    controleer_omgeving(dest, state, rev)
    n = len(state["stappen"])
    naam = alles[n] if n < len(alles) else "afronding"
    onderbroken = dest / "afgebroken" / secrets.token_hex(8)
    onderbroken.mkdir(parents=True)
    voorval = {"bij": naam, "hervat": utc()}
    if n < len(alles):
        for p in [
            dest / (naam + ".txt"),
            dest / (naam + ".xml"),
            dest / "stukken" / naam,
            dest / "bereik" / naam,
        ]:
            if p.is_symlink():
                raise ValueError("Onverwachte koppeling in de afgebroken stap")
            if p.exists():
                if p.suffix == ".txt":
                    voorval["log_sha256"] = sha(p)
                p.rename(onderbroken / (p.parent.name + "-" + p.name))
    state.setdefault("onderbrekingen", []).append(voorval)
    schrijf(pad, state)
    return state


def command(name, dest, env, mapfd):
    cmd, meet, timeout = tests[name]
    file = dest / (name + ".txt")
    print("Start", name, flush=True)
    since, initial = utc(), time.time_ns()
    with file.open("xb") as out:
        proc = sp.Popen(
            ["bash", "-o", "pipefail", "-ec", cmd],
            stderr=sp.STDOUT,
            stdout=out,
            env=env,
            cwd=root,
            start_new_session=True,
            pass_fds=(mapfd,),
        )
        try:
            code = proc.wait(timeout)
        except BaseException as e:
            os.killpg(proc.pid, signal.SIGTERM)
            try:
                proc.wait(40)
            except sp.TimeoutExpired:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait()
            if not isinstance(e, sp.TimeoutExpired):
                raise
            code = 124
    lines = re.sub(
        r"\x1b\[[0-9;?]*[a-zA-Z]", "", file.read_text(errors="replace")
    ).splitlines()
    last = next((s.strip() for s in reversed(lines) if s.strip()), "(geen uitvoer)")
    summary = {
        "naam": name,
        "commando": cmd,
        "begin": since,
        "einde": utc(),
        "exitcode": code,
        "slotregel": last,
        "bestand": file.name,
        "sha256": sha(file),
        "functies": {},
    }
    if not code:
        for line in lines:
            m = re.fullmatch(r"(F\d+) PASS (.+)", line.strip())
            if m:
                if m[1] in summary["functies"]:
                    raise RuntimeError("Dubbel functienummer " + m[1])
                summary["functies"][m[1]] = m[2]
        resultaten(meet, summary, initial)
        summary["stukken"] = verzamel(k, dest, name, initial)
        summary["browser_hash"] = browser_hash(dest, name)
        if name == "image":
            summary["images"] = gegevens(git("rev-parse", "HEAD"))
        if name == "bouwen":
            if not geldig(k / "bin/forgejo"):
                raise RuntimeError(
                    "Onbekende Git-dienst. Voer studio.sh voorbereiden uit."
                )
            summary["linux"] = {p: sha(k / "bin" / p) for p in linux_programmas}
        if meet and meet not in ("aanroepen", "belasting", "bewaren", "zipbrowser"):
            xml = logs / (meet + ".xml")
            if xml.stat().st_mtime_ns < initial:
                raise RuntimeError("Geen actuele XML voor " + meet)
            (dest / xml.name).write_bytes(xml.read_bytes())
            summary["junit_sha256"] = sha(xml)
    print(
        f"{name} · exit {code} · {last if not code else 'bekijk het afgeschermde logboek'}",
        flush=True,
    )
    return summary


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(
        description="Voer de gebruikelijke lokale tests uit, of kies aparte stappen.",
        epilog="Keuzes in uitvoervolgorde voor de volledige lokale meting: "
        + ", ".join(alles),
    )
    parser.add_argument(
        "--alles",
        action="store_true",
        help="alleen in een volledig ingericht wegwerplab",
    )
    parser.add_argument(
        "--schoon", action="store_true", help="eis een ongewijzigde Git-werkmap"
    )
    parser.add_argument(
        "--hervat",
        metavar="MEETMAP",
        help="alleen met --alles, herhaal de onderbroken stap van dezelfde commit",
    )
    parser.add_argument("stappen", nargs="*", help="zonder keuzes volgt de basismeting")
    args = parser.parse_args()
    if args.hervat and not args.alles:
        parser.error("--hervat vereist --alles")
    if args.alles and args.stappen:
        parser.error("Kies --alles of afzonderlijke stappen.")
    choices = alles if args.alles else args.stappen or basis
    if len(set(choices)) != len(choices) or set(choices) - set(tests):
        parser.error("Dubbele of onbekende testkeuze.")
    if not __debug__ or os.getuid() == 0:
        parser.error("Gebruik een gewone gebruiker en Python zonder optimalisatie.")
    rev = git("rev-parse", "HEAD")
    dirty = bool(git("status", "--porcelain"))
    if dirty and (args.schoon or args.alles):
        parser.error("De bron is gewijzigd sinds de commit.")
    env = {
        name: v
        for name, v in os.environ.items()
        if not name.startswith("LDS_")
        or name
        in {
            "LDS_PLAN_PATH",
            "LDS_STACK_LOCK",
            "LDS_CHROMIUM",
            "LDS_IMAGE",
            "LDS_UPGRADE_FROM",
            "LDS_ENGINE_DIR",
            "LDS_MATERIAAL",
            "LDS_GESPREKSMATERIAAL",
            "LDS_VOORBEELDEN",
        }
        or name.startswith("LDS_EXEC_")
    }
    env.update(LDS_TEST_SCHEMA="1", NO_PROXY="localhost", PYTHONDONTWRITEBYTECODE="1")
    if args.alles:
        env["LDS_VOORBEELDEN"] = "1"
    if args.hervat:
        dest = meetmap(rev, args.hervat)
    else:
        dest = logs / "ci" / (rev[:12] + "-" + secrets.token_hex(4))
        dest.mkdir(parents=True)
    mapfd = os.open(dest, os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        try:
            fcntl.flock(mapfd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise SystemExit("Deze meetmap wordt nog gebruikt")
        uitvoeren(dest, rev, dirty, env, args, choices, mapfd)
    finally:
        os.close(mapfd)


def uitvoeren(dest, rev, dirty, env, args, choices, mapfd):
    env["LDS_CI_DIR"] = str(dest)
    print("Meetmap", dest.name, flush=True)
    state = {
        "schema": "lds.controle/v1",
        "commit": rev,
        "gewijzigd": dirty,
        "begin": utc(),
        "tester": "Lokale testprogramma’s en Playwright",
        "stappen": [],
        "keuze": choices,
    }
    path = dest / "meting.json"
    if args.hervat:
        state = hervat(dest, rev)
        print(
            f"{len(state['stappen'])} volledige stappen opnieuw gecontroleerd op integriteit",
            flush=True,
        )
    else:
        schrijf(path, state)
    for name in choices[len(state["stappen"]) :]:
        if git("rev-parse", "HEAD") != rev or (
            not dirty and git("status", "--porcelain")
        ):
            raise SystemExit("Broncommit tussentijds gewijzigd")
        summary = command(name, dest, env, mapfd)
        state["stappen"].append(summary)
        schrijf(path, state)
        if summary["exitcode"]:
            raise SystemExit(summary["exitcode"])
    if git("rev-parse", "HEAD") != rev or (not dirty and git("status", "--porcelain")):
        raise SystemExit("Wijzigingen tijdens de controle")
    if args.alles:
        controleer_omgeving(dest, state, rev)
    state["einde"] = utc()
    schrijf(path, state)
    print(f"{len(choices)} lokale opdrachten uitgevoerd op {rev}", flush=True)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))
    main()
