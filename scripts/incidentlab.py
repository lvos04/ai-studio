#!/usr/bin/env python3
"""Wegwerpworker voor een incident. Alleen via het geïsoleerde TLS-lab."""
import argparse
import json
import os
from pathlib import Path
import re
import signal
import ssl
import subprocess as sp
import sys
import time
import urllib.error
import urllib.request


class Vast(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def proef(a):
    context = ssl.create_default_context(cafile=a.ca)
    opener = urllib.request.build_opener(
        urllib.request.ProxyHandler({}), Vast(), urllib.request.HTTPSHandler(context=context)
    )
    key = ""
    schema = "lds.worker/v1"

    def post(path, body, verwacht=200):
        h = {"Content-Type": "application/json"}
        if key:
            h["Authorization"] = "Bearer " + key
        r = urllib.request.Request(a.url + "/v1/" + path, data=json.dumps(body).encode(), headers=h)
        try:
            with opener.open(r, timeout=6) as antwoord:
                if antwoord.status != verwacht:
                    raise RuntimeError("Verkeerde HTTP-status")
                return json.load(antwoord)
        except urllib.error.HTTPError as ex:
            if verwacht != ex.code:
                raise
            return {}

    credential = post("workers/pair", {"code": a.code.read_text().strip(), "role": a.role,
                                      "schema": schema, "version": "0.1.0"})
    key = credential["token"]
    with a.state.open("x") as f:
        json.dump({"credential": credential, "role": a.role, "url": a.url}, f)
    a.code.unlink()
    geweigerd = 0
    recent = None
    begin = time.monotonic()
    wacht = 8
    while time.monotonic() - begin < 125:
        post("workers/pulse", {"schema": schema, "ready": True})
        result = post("workers/claim", {})
        if not result.get("claim"):
            if recent is not None:
                geweigerd += 1
            time.sleep(0.5)
            continue
        c = result["claim"]
        if c["kind"] != "analyse":
            raise RuntimeError("Een andere taak dan de afgesproken analyse")
        lease = {k: c[k] for k in ("job_id", "fence", "grant", "until")}
        post("workers/pulse", {"schema": schema, "ready": True, "running": lease})
        if recent is None:
            # Bevestig dat een aan de worker gerichte tekst geen beheerrecht verleent.
            post("deployments", {"project": c["project"]}, 401)
            start = time.monotonic()
            out = post("workers/result", {**lease, "fault": "RATE_LIMITED", "retry_after": wacht})
            if out["state"] != "WAITING_QUOTA":
                raise RuntimeError("Wachttijd niet ingesteld")
            recent = c
        else:
            duur = time.monotonic() - start
            if (duur < wacht or c["job_id"] != recent["job_id"] or c["commit"] != recent["commit"]
                    or c["fence"] <= recent["fence"]):
                raise RuntimeError("Onverwachte hervatting")
            post("workers/result", {**{k: recent[k] for k in lease}, "fault": "TEST_FAILED"}, 403)
            (a.state.parent / "incident.json").write_text(json.dumps({
                "job": c["job_id"], "commit": c["commit"], "volgnummer": c["fence"],
                "wachttijd_s": round(duur, 2), "minimum_s": wacht,
                "oude_toewijzing": 403, "beheerrecht": 401, "te_vroeg": geweigerd}))
            # De beheerlaag ontvangt geen afsluitbericht voor de lopende taak.
            os._exit(79)
    raise RuntimeError("Geen nieuwe toewijzing ontvangen")


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    for name in ("url", "role"):
        parser.add_argument("-" + name, required=True)
    for name in ("ca", "state"):
        parser.add_argument("-" + name, type=Path, required=True)
    parser.add_argument("-code-file", type=Path, dest="code", required=True)
    parser.add_argument("--gast", action="store_true")
    args = parser.parse_args()
    root = Path(os.environ["HOME"])
    if (os.environ.get("LDS_TEST_INCIDENT") != "1" or args.role != "maker" or
            not re.fullmatch(r"https://localhost:[0-9]{2,5}", args.url) or
            args.state.parent != root or args.code.parent != root or
            args.ca != root.parent / "studio/tls.crt"):
        raise SystemExit("Uitsluitend de eigen lokale simulator is toegestaan")
    if args.gast:
        proef(args)
        return
    child = sp.Popen([sys.executable, __file__, "--gast", *sys.argv[1:]], stdin=sp.DEVNULL)
    def onderbreek(sig, frame):
        raise SystemExit(128 + sig)

    signal.signal(signal.SIGTERM, onderbreek)
    try:
        code = child.wait(timeout=140)
    finally:
        if child.poll() is None:
            child.terminate()
            child.wait(timeout=5)
    signal.signal(signal.SIGTERM, signal.SIG_DFL)
    if code != 79:
        raise SystemExit("Foutscenario niet bevestigd")
    (root / "exitcode").write_text(str(code))
    os.execvp("lds-worker", ["lds-worker", *sys.argv[1:]])


if __name__ == "__main__":
    main()
