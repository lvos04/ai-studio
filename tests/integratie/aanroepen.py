#!/usr/bin/env python3
"""Meet routes die vooral door workers en programmatische clients gebruikt worden."""

import hashlib
import http.cookiejar
import json
import os
from pathlib import Path
import re
import secrets
import ssl
import sys
import time
import urllib.error
import urllib.request

import contract

mapnaam = Path(os.environ["LDS_TEST_ROOT"]).resolve()
keten = Path(os.environ["KETEN"]).resolve()
basis = os.environ["LDS_ORIGIN"]
if (
    os.environ.get("LDS_LAB") != "1"
    or not __debug__
    or not mapnaam.is_relative_to(keten / "tmp")
    or not re.fullmatch(r"https://localhost:[0-9]+", basis)
):
    sys.exit("Uitsluitend via scripts/lab.py in de tijdelijke proef")
context = ssl.create_default_context(cafile=mapnaam / "studio" / "tls.crt")
context.minimum_version = ssl.TLSVersion.TLSv1_3


class GeenVervolg(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def verbinding(*extra):
    return urllib.request.build_opener(
        GeenVervolg(),
        urllib.request.ProxyHandler({}),
        urllib.request.HTTPSHandler(context=context),
        *extra,
    )


sessie = verbinding(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
afzonderlijk = verbinding()
csrf = ""


def vraag(pad, data=None, verwacht=200, *, recht=None, sleutel=None):
    volledig = pad if pad == "/healthz" else "/v1/" + pad
    koppen = {"Content-Type": "application/json"}
    if data is not None:
        koppen["Idempotency-Key"] = sleutel or secrets.token_hex(18)
        if recht:
            koppen["Authorization"] = "Bearer " + recht
        if recht is None:
            koppen["Origin"] = basis
        if recht is None and csrf:
            koppen["X-LDS-CSRF"] = csrf
    opdracht = urllib.request.Request(
        basis + volledig, headers=koppen, data=json.dumps(data).encode() if data is not None else None
    )
    try:
        reactie = (sessie if recht is None else afzonderlijk).open(opdracht, timeout=14)
    except urllib.error.HTTPError as fout:
        reactie = fout
    with reactie:
        soort = reactie.headers.get_content_type()
        inhoud = reactie.read()
        code = reactie.status
    assert code == verwacht, (pad.split("/")[0], code, verwacht)
    bericht = {
        "path": volledig,
        "method": opdracht.get_method(),
        "headers": [k.lower() for k in koppen],
        "type": soort,
        "status": code,
        "body": data,
    }
    if soort == "application/json":
        bericht["reply"] = json.loads(inhoud)
    contract.response(bericht)
    return bericht.get("reply", inhoud)


def paar(rol, naam, project, native=False):
    code = vraag("workers/invite", {"role": rol, "name": naam, "project": project})["code"]
    verzoek = {"schema": "lds.worker/v1", "role": rol, "version": "0.1.0", "code": code}
    if native:
        verzoek["native"] = "13.3.0-lds.1"
    sleutel = vraag("workers/pair", verzoek, recht="")["token"]
    vraag("workers/pair", verzoek, 403, recht="")
    vraag("workers/pulse", {"schema": "lds.worker/v1", "ready": True}, recht=sleutel)
    return sleutel


def volgende(identiteit):
    recht = vraag("workers/claim", {}, recht=identiteit)["claim"]
    deel = {k: recht[k] for k in ("job_id", "fence", "grant", "until")}
    vraag("workers/pulse", {"schema": "lds.worker/v1", "ready": True, "running": deel}, recht=identiteit)
    return recht, deel


def controle():
    global csrf
    assert vraag("/healthz")["status"] == "ok"
    req = {
        "login": "beheer",
        "password": secrets.token_urlsafe(27),
        "code": (mapnaam / "studio" / "startcode").read_text().strip(),
    }
    vraag("bootstrap", req)
    csrf = vraag("session")["user"]["csrf"]
    profiel = {"cpu": 12, "free_mb": 8192, "disk_mb": 32768, "health": "ok"}
    vraag("capacity", {**profiel, "cpu": 101}, 400)
    assert vraag("capacity", profiel)["mode"] not in ("DRAIN", "STOP")
    print("F101 PASS Gezondheid, lokale TLS en weigering van een ongeldige capaciteitsmeting")
    staat = vraag("state")
    for item in staat["examples"] or []:
        pad = "examples/" + item["id"] + "/download"
        vraag(pad, verwacht=401, recht="")
        bestand = vraag(pad)
        assert len(bestand) == item["size"] and hashlib.sha256(bestand).hexdigest() == item["sha256"]
    project = vraag(
        "projects/import",
        {
            "name": "Taakcontrole",
            "target": "web",
            "confirm": True,
            "files": {"index.html": "<title>Werkmap</title><h1>Werkmap</h1>"},
        },
        202,
    )
    pid = project["id"]
    for _ in range(40):
        if vraag("state")["studio"]["projects"][pid]["git"] == "SYNCED":
            break
        time.sleep(0.5)
    else:
        raise RuntimeError("Geen Git-bevestiging ontvangen")
    # Een browserdownload levert niet in elke browser een response-event op.
    # Controleer dit projectrapport ook direct tegen het HTTP-contract.
    rapportpad = "projects/" + pid + "/summary"
    vraag(rapportpad, verwacht=401, recht="")
    rapport = vraag(rapportpad)
    assert rapport.startswith(b"<!doctype html>") and b"Taakcontrole" in rapport
    maker = paar("maker", "Bouwer", pid)
    audit = paar("audit", "Beoordeling", pid)
    ci = paar("ci", "Registratie", pid, True)
    vraag("workers/probe", {}, 403, recht=maker)
    assert vraag("workers/probe", {}, recht=ci) == {}
    print(
        "F102 PASS Eenmalige koppeling van drie profielen en een geweigerde registratieaanvraag van de verkeerde rol"
    )
    doel = vraag("builds", {"project": pid, "commit": project["commit"], "max_requests": 8}, 202)
    gid = doel["id"]
    bron = vraag("goals/" + gid + "/requirements")
    assert bron["commit"] == project["commit"] and len(bron["rows"]) == 1
    taak, slot = volgende(maker)
    assert taak["goal"] == gid and taak["recipe"] == "bestaand"
    taakpad = "jobs/" + taak["job_id"]
    assert vraag(taakpad)["state"] == "RUNNING"
    lees = {
        "job_id": taak["job_id"],
        "fence": taak["fence"],
        "name": "get_job",
        "arguments": {"job_id": taak["job_id"]},
    }
    vraag("tools/call", lees, 403, recht=maker)
    assert vraag("tools/call", lees, recht=taak["grant"])["state"] == "RUNNING"
    advies = {
        **slot,
        "task": "Bekijk de lokale versie",
        "commit": taak["commit"],
        "provider": "lokaal",
        "budget": 0,
    }
    vraag("jobs/delegate", {**advies, "budget": 1}, 403, recht=maker)
    sleutel = secrets.token_hex(18)
    nieuw = vraag("jobs/delegate", advies, recht=maker, sleutel=sleutel)
    assert vraag("jobs/delegate", advies, recht=maker, sleutel=sleutel) == nieuw
    assert vraag(taakpad)["state"] == "WAITING_CHILD"
    print(
        "F103 PASS Deeltaak eenmaal toegewezen, betaalruimte geweigerd en taakrecht gescheiden van workeridentiteit"
    )
    kind, rechten = volgende(audit)
    assert kind["job_id"] == nieuw["job_id"]
    storing = {**rechten, "fault": "RATE_LIMITED", "retry_after": 30, "summary": "Wachttijd gemeld"}
    vraag("workers/result", storing, 403, recht=maker)
    assert vraag("workers/result", storing, recht=audit)["state"] == "WAITING_QUOTA"
    vraag("workers/result", storing, 403, recht=audit)
    assert vraag("jobs/" + kind["job_id"] + "/cancel", {})["state"] == "CANCELED"
    assert vraag(taakpad)["state"] == "CANCELED"
    vraag("tools/call", lees, 403, recht=taak["grant"])
    vraag("jobs/delegate", advies, 403, recht=maker, sleutel=sleutel)
    assert not vraag("state")["studio"]["releases"]
    print("F104 PASS Na annuleren zijn hoofdtaak, deeltaak en oude rechten geblokkeerd")
    vraag("logout", {})
    vraag("state", verwacht=401)


if __name__ == "__main__":
    try:
        controle()
    finally:
        doel = keten / "logs" / "contract" / "aanroepen"
        doel.mkdir(parents=True, exist_ok=True)
        overzicht = {
            "routes": contract.observed,
            "gevalideerd": contract.validated,
            "niet_gecontroleerd": contract.skipped,
            "afwijkingen": contract.errors,
        }
        (doel / "verkeer.json").write_text(json.dumps(overzicht, indent=2, sort_keys=True))
        print(
            "Gecontroleerde aanvragen",
            sum(contract.observed.values()),
            "schema-afwijkingen",
            dict(contract.errors),
        )
    assert not contract.errors and not contract.skipped
    print("De aanvullende koppelingen voldoen aan de getoetste contracten")
