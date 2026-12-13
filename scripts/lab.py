#!/usr/bin/env python3
"""Een tijdelijk testlab of de afgeschermde lokale werkplaats."""
import contextlib
import json
import os
from pathlib import Path
import pwd
import secrets
import signal
import socket
import subprocess as sp
import sys
import tempfile
import time
import threading
import urllib.request
from standplaats import Ongeldig, openen, poort, terug


def vrij():
    with socket.socket() as sock:
        sock.bind(("localhost", 0))
        return str(sock.getsockname()[1])


def wacht(url, alive, context=None, timeout=35):
    start = time.monotonic()
    while time.monotonic() - start < timeout:
        if alive.poll() is not None:
            raise RuntimeError(f"Proces gestopt met {alive.returncode}")
        try:
            with urllib.request.urlopen(url, timeout=1, context=context) as res:
                return json.load(res)
        except (OSError, ValueError):
            time.sleep(.15)
    raise RuntimeError("Lokale dienst niet bereikbaar binnen de tijd")


def stop(proc):
    if proc.poll() is None:
        proc.terminate()
        try:
            proc.wait(timeout=12)
        except sp.TimeoutExpired:
            proc.kill()
            proc.wait()


def uitvoeren(args, **kw):
    return sp.run(args, check=True, **kw)


def uitvoeren_stil(*args):
    return uitvoeren(list(args), stdout=sp.PIPE, stderr=sp.PIPE, text=True).stdout.strip()


@contextlib.contextmanager
def database(root):
    port = poort("postgres", vrij)
    password = secrets.token_hex(28)
    pgdata = root / "postgres"
    if not terug():
        passfile = root / "nieuw"
        passfile.write_text(password)
        uitvoeren_stil("initdb", "-D", pgdata, "--username", "beheer", "--encoding=UTF8",
                       "--locale=C", "--auth=scram-sha-256", "--pwfile", passfile)
        passfile.unlink()
    uitvoeren_stil("pg_ctl", "start", "-w", "-D", pgdata, "-l", root / "pg.log",
                   "-o", f"-k '' -h localhost -p {port} -c shared_buffers=24MB -c max_connections=30")
    try:
        if terug():
            print("Bestaande lokale databases actief", flush=True)
            yield port, None
            return
        env = dict(os.environ, PGPASSWORD=password, PGHOST="localhost", PGPORT=port, PGUSER="beheer")
        roles = {}
        for role in ("studio", "smid"):
            pw = secrets.token_hex(28)
            sql = (f"CREATE ROLE {role} LOGIN PASSWORD '{pw}';\n"
                   f"CREATE DATABASE {role} OWNER {role};\n"
                   f"REVOKE ALL ON DATABASE {role} FROM PUBLIC;\n")
            uitvoeren(["psql", "-X", "-v", "ON_ERROR_STOP=1", "-d", "postgres"],
                     env=env, input=sql, text=True, stdout=sp.DEVNULL, stderr=sp.PIPE)
            roles[role] = pw
        url = f"postgres://studio:{roles['studio']}@localhost:{port}/studio?sslmode=disable"
        (root / "db.url").write_text(url)
        print("Twee lokale databases met gescheiden eigenaars actief", flush=True)
        yield port, roles["smid"]
    finally:
        uitvoeren_stil("pg_ctl", "stop", "-D", pgdata, "-m", "fast", "-w")


@contextlib.contextmanager
def forge(root, pgport, pgpass):
    port = poort("smid", vrij)
    base = f"http://localhost:{port}"
    folder = root / "smid"
    folder.mkdir(exist_ok=terug())
    ini = folder / "app.ini"
    if not terug():
        ini.write_text(f"""APP_NAME = Studio Proef
RUN_USER = {pwd.getpwuid(os.getuid()).pw_name}
RUN_MODE = prod
WORK_PATH = {folder}
[database]
DB_TYPE = postgres
HOST = localhost:{pgport}
NAME = smid
USER = smid
PASSWD = {pgpass}
SSL_MODE = disable
[server]
HTTP_ADDR = localhost
HTTP_PORT = {port}
ROOT_URL = {base}/
DISABLE_SSH = true
OFFLINE_MODE = true
[service]
DISABLE_REGISTRATION = true
REQUIRE_SIGNIN_VIEW = true
[repository]
DEFAULT_PRIVATE = private
DEFAULT_BRANCH = main
[security]
INSTALL_LOCK = true
SECRET_KEY = {secrets.token_hex(32)}
INTERNAL_TOKEN = {uitvoeren_stil("forgejo", "generate", "secret", "INTERNAL_TOKEN")}
[oauth2]
JWT_SECRET = {uitvoeren_stil("forgejo", "generate", "secret", "JWT_SECRET")}
[webhook]
ALLOWED_HOST_LIST = localhost
[actions]
ENABLED = true
[log]
MODE = console
LEVEL = Warn
""")
    cmd = ["forgejo", "-w", folder, "-c", ini]
    uitvoeren_stil(*cmd, "migrate")
    if not terug():
        uitvoeren_stil(*cmd, "admin", "user", "create", "--username", "werkplaats",
                       "--email", "werkplaats@lds.invalid", "--random-password", "--must-change-password=false")
        pat = uitvoeren_stil(*cmd, "admin", "user", "generate-access-token", "--username", "werkplaats",
                             "--token-name", "beheer-lokaal", "--scopes", "write:repository,write:user,write:issue", "--raw")
        (root / "forge.token").write_text(pat.splitlines()[-1])
    with (root / "forge.log").open("w") as log:
        proc = sp.Popen([*cmd, "web"], stdout=log, stderr=log)
        try:
            wacht(base + "/api/healthz", proc)
            req = urllib.request.Request(base + "/api/forgejo/v1/version",
                                         headers={"Authorization": "token " + (root / "forge.token").read_text()})
            with urllib.request.urlopen(req, timeout=4) as res:
                version = json.load(res)
            print("Forgejo lokaal actief · versie", version["version"], flush=True)
            if os.environ.get("LDS_TEST_GITSTORING") == "1":
                einde = threading.Event()
                storing = root / "git.storing"
                status = root / "git.status"
                status.write_text("actief")

                def wissel():
                    nonlocal proc
                    # Alleen het proces dat hierboven door dit lab zelf gestart is.
                    try:
                        while not einde.wait(0.1):
                            if storing.exists() and proc.poll() is None:
                                stop(proc)
                                status.write_text("onderbroken")
                            if not storing.exists() and proc.poll() is not None:
                                proc = sp.Popen([*cmd, "web"], stdout=log, stderr=log)
                                wacht(base + "/api/healthz", proc)
                                status.write_text("actief")
                    except Exception:
                        status.write_text("beheerfout")

                beheer = threading.Thread(target=wissel)
                beheer.start()
                try:
                    yield base
                finally:
                    einde.set()
                    beheer.join()
            else:
                yield base
        finally:
            stop(proc)


def interactief():
    # Alleen het lab ontvangt de toetsaanslag. Laat de webdienst en workers zelf stoppen.
    proc = sp.Popen(sys.argv[1:], start_new_session=True)
    try:
        try:
            code = proc.wait()
        except KeyboardInterrupt:
            proc.send_signal(signal.SIGINT)
            code = proc.wait(40)
        if code:
            raise RuntimeError(f"Het lokale lab stopte met {code}")
    finally:
        stop(proc)


def main():
    os.umask(0o077)
    for k in ("LDS_STANDPLAATS", "LDS_POORTEN"):
        os.environ.pop(k, None)
    bewaren = sys.argv[1:2] == ["--bewaren"]
    if bewaren:
        sys.argv.pop(1)
        if sys.argv[1:] != ["python3", "scripts/demolab.py"]:
            sys.exit("Bewaren is alleen mogelijk tijdens een gewone lokale start.")
    if sys.argv[1:] == ["python3", "scripts/demolab.py"]:
        print("De lokale labproef start nu.", flush=True)
    for naam in ("LDS_STANDPLAATS", "LDS_POORTEN", "LDS_WORKBENCH_FD"):
        os.environ.pop(naam, None)
    keten = Path(os.environ["KETEN"]).resolve()
    tmp = keten / "tmp"
    if not tmp.is_dir() or not (keten / "bin").is_dir():
        sys.exit("Initialiseer eerst de ketenmap.")
    os.environ.update({"TMPDIR": str(tmp), "HOME": str(keten / "home"), "NO_PROXY": "localhost",
                       "GIT_CONFIG_NOSYSTEM": "1", "GIT_TERMINAL_PROMPT": "0"})
    (keten / "home").mkdir(exist_ok=True)
    with contextlib.ExitStack() as stack:
        root = openen(keten) if bewaren else Path(stack.enter_context(
            tempfile.TemporaryDirectory(prefix="lab-", dir=tmp)))
        try:
            with database(root) as db, forge(root, *db) as base:
                os.environ.update(LDS_DB_FILE=str(root / "db.url"), LDS_FORGE_URL=base,
                                  LDS_FORGE_TOKEN_FILE=str(root / "forge.token"), LDS_FORGE_USER="werkplaats",
                                  LDS_DATA=str(root / "studio"), LDS_LAB="1", LDS_TEST_ROOT=str(root))
                if sys.argv[1:] == ["python3", "scripts/demolab.py"]:
                    interactief()
                elif len(sys.argv) > 1:
                    uitvoeren(sys.argv[1:])
                else:
                    print("Lokale opstartproef voltooid", flush=True)
        except BaseException:
            # Geen logs met SQL, sleutels of inloggegevens doorgeven.
            for f in root.glob("*.log"):
                s = f.read_text(errors="replace")
                for mark in ("permission denied", "connection refused", "address already in use",
                             "authentication failed", "does not exist", "insufficient", "FATAL", "ERROR"):
                    if mark in s:
                        print(f"{f.name} bevat diagnose {mark}", file=sys.stderr)
            raise
    print("Werkplaats gestopt en bewaard" if bewaren else "Testlab gestopt en opgeruimd", flush=True)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))
    try:
        main()
    except Ongeldig as exc:
        sys.exit(str(exc))
