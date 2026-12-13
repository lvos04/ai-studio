#!/usr/bin/env python3
"""Start de eigen TLS-dienst. Vooraf draaien de twee labdatabases en Forgejo."""

import contextlib
import http.cookiejar
import json
import os
from pathlib import Path
import secrets
import signal
import ssl
import subprocess as sp
import sys
import time
import urllib.request
from lab import vrij, stop, wacht
from standplaats import bevestig, poort, terug
from werkers import Werkers, kanaal


def main():
    if os.environ.get("LDS_LAB") != "1":
        sys.exit("Start met scripts/lab.py")
    root = Path(os.environ["LDS_TEST_ROOT"])
    data = root / "studio"
    master = root / "herstelsleutel"
    hervat = terug()
    if not hervat:
        master.write_text(secrets.token_urlsafe(32))
    port = poort("studio", vrij)
    url = f"https://localhost:{port}"
    env = dict(os.environ, LDS_ORIGIN=url, LDS_LISTEN=f"localhost:{port}", LDS_MASTER_FILE=str(master))
    os.environ["LDS_ORIGIN"] = url
    hook = poort("hook", vrij)
    while hook == port:
        hook = vrij()
    env["LDS_HOOK_PORT"] = hook
    with contextlib.ExitStack() as stack:

        def spawn(name, command, environ, **opts):
            log = stack.enter_context((root / (name + ".log")).open("w"))
            proc = sp.Popen(command, env=environ, stdout=log, stderr=log, **opts)
            stack.callback(stop, proc)
            return proc

        if os.environ.get("LDS_TEST_OFFLINE") == "1":
            pad = root / "programma.json"
            with pad.open("x") as f:
                sp.run(["python3", "scripts/ontwerper.py", "inventaris"], stdout=f, check=True, timeout=60)
            env["LDS_LOCAL_RUNTIME_FILE"] = str(pad)
        if os.environ.get("LDS_TEST_IMPORT") == "1":
            sp.run(["python3", "scripts/bronnenlab.py", "maak"], check=True)
            env["LDS_IMPORTS_FILE"] = str(root / "bronkeuze.json")
        if os.environ.get("LDS_TEST_SIGN") == "1":
            # Afzonderlijke testidentiteit. De webserver krijgt alleen het verificatiebestand.
            signer = root / "proefondertekening"
            signer.mkdir(mode=0o700)
            sp.run(
                ["lds-attest", "nieuw", "-privaat", signer / "privaat", "-publiek", signer / "publiek"],
                check=True,
            )
            env["LDS_TRUST_FILE"] = str(signer / "publiek")
        verbinding, kind = kanaal(stack, env)
        srv = spawn("studio", ["lds-studio"], env, pass_fds=(kind.fileno(),) if kind else ())
        if kind:
            kind.close()
            env.pop("LDS_WORKBENCH_FD")
        cert = data / "tls.crt"
        for _ in range(150):
            if cert.is_file() and cert.stat().st_size and (hervat or (data / "startcode").exists()):
                break
            if srv.poll() is not None:
                raise RuntimeError("De beheerlaag is voortijdig gestopt")
            time.sleep(0.1)
        ctx = ssl.create_default_context(cafile=cert)
        wacht(url + "/healthz", srv, ctx)
        print("Studio via lokale TLS bereikbaar", flush=True)
        gekoppeld = len(sys.argv) > 1 and sys.argv[1] == "--gekoppeld"
        if len(sys.argv) > 1 and not gekoppeld:
            sp.run(sys.argv[1:], check=True)
            return
        opener = urllib.request.build_opener(
            urllib.request.HTTPSHandler(context=ctx),
            urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()),
        )
        csrf = ""

        def api(path, body=None):
            request = urllib.request.Request(
                url + "/v1/" + path,
                data=json.dumps(body).encode() if body is not None else None,
                headers={"Content-Type": "application/json", "X-LDS-CSRF": csrf, "Origin": url},
            )
            with opener.open(request, timeout=8) as response:
                return json.load(response)

        if not hervat:
            pw = secrets.token_urlsafe(32)
            (root / "aanmelding").write_text(pw)
            api(
                "bootstrap",
                {"login": "beheer", "password": pw, "code": (data / "startcode").read_text().strip()},
            )
            csrf = api("session")["user"]["csrf"]
        werkers = Werkers(root, spawn, url, cert, hervat, verbinding is not None)
        for role, name in (("ci", "Bouw 01"), ("maker", "Ontwerp 01"), ("audit", "Controle 01")):
            folder = root / role
            folder.mkdir(mode=0o700, exist_ok=hervat)
            code = folder / "koppelcode"
            if not hervat:
                code.write_text(api("workers/invite", {"name": name, "role": role})["code"])
            werkers.eerste(role, None if hervat else code)
        if not hervat:
            api("logout", {})
            bevestig(root, list(werkers.processen.values()))
        if gekoppeld:
            sp.run(sys.argv[2:], check=True)
            return
        sp.run(["lds-studio", "vingerafdruk"], check=True, env=env)
        print(f"Open {url} met gebruiker beheer. Controleer het certificaat in {cert}.", flush=True)
        if "LDS_STANDPLAATS" in os.environ:
            print("Het lokale wachtwoord staat afgeschermd in", root / "aanmelding", flush=True)
            print("Lokale werkplaats met testgegevens. Stop met Ctrl+C en hervat vanuit dezelfde map.", flush=True)
        else:
            print("Het tijdelijke wachtwoord staat afgeschermd in", root / "aanmelding", flush=True)
            print("Dit is een wegwerplab. Exporteer eerst wat je wilt bewaren. Stop met Ctrl+C.", flush=True)
        try:
            status = werkers.luister(verbinding, srv)
            if status:
                raise RuntimeError(f"Studio is voortijdig gestopt met {status}")
        except KeyboardInterrupt:
            pass


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))
    main()
