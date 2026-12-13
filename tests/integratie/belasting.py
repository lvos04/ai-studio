#!/usr/bin/env python3
"""Meet de eigen Studio. Alle diensten en media blijven binnen het wegwerplab."""

from contextlib import ExitStack
from datetime import datetime
import hashlib
import json
import math
import os
from pathlib import Path
import subprocess as sp
import time

import aanroepen as lab
import contract


def stop(proces):
    if proces.poll() is None:
        proces.terminate()
        try:
            proces.wait(timeout=6)
        except sp.TimeoutExpired:
            proces.kill()
            proces.wait(timeout=5)


def data():
    return lab.vraag("state")["studio"]


def wacht(voorwaarde, tekst, tijd=95):
    eind = time.monotonic() + tijd
    while time.monotonic() < eind:
        status = data()
        if voorwaarde(status):
            return status
        time.sleep(0.48)
    raise RuntimeError(tekst)


def druk(cpu=20, ruimte=8192, gezond="ok"):
    return lab.vraag(
        "capacity", {"cpu": cpu, "free_mb": ruimte, "disk_mb": 32768, "health": gezond}
    )["mode"]


def verbind(stapel, nummer):
    mapje = lab.mapnaam / ("proefontwerper-" + str(nummer))
    mapje.mkdir(mode=0o700)
    code = mapje / "code"
    code.write_text(
        lab.vraag(
            "workers/invite", {"role": "maker", "name": "Proefontwerper " + str(nummer)}
        )["code"]
    )
    p = sp.Popen(
        [
            lab.keten / "bin/lds-worker",
            "-url",
            lab.basis,
            "-role",
            "maker",
            "-ca",
            lab.mapnaam / "studio/tls.crt",
            "-state",
            mapje / "identiteit",
            "-code-file",
            code,
        ],
        cwd=mapje,
        env={
            "HOME": str(mapje),
            "TMPDIR": str(mapje),
            "GOMAXPROCS": "1",
            "PATH": "/usr/bin:/bin",
        },
        stdin=sp.DEVNULL,
        stdout=sp.DEVNULL,
        stderr=sp.DEVNULL,
    )
    stapel.callback(stop, p)
    return p


def maak_projecten():
    status = wacht(
        lambda s: len([n for n in s["nodes"].values() if n["state"] == "READY"]) == 3,
        "De drie labrollen ontbreken",
    )
    node = next(n["id"] for n in status["nodes"].values() if n["role"] == "ci")
    ids = []
    for n in range(16):
        project = lab.vraag(
            "projects/import",
            {"name": f"Proefproject {n + 1:02}", "target": "web", "confirm": True},
            202,
        )
        ids.append(project["id"])
        lab.vraag(
            "runners/provision",
            {
                "name": f"Proefbouw {n + 1:02}",
                "node": node,
                "project": project["id"],
                "profile": "linux-docker-amd64",
                "cpu": 1,
                "memory": 512,
                "confirm": True,
            },
            202,
        )
    wacht(
        lambda s: all(s["projects"][i]["git"] == "SYNCED" for i in ids)
        and len({r["project"] for r in s["runners"].values() if r["state"] == "READY"})
        == len(ids),
        "Git of runner niet beschikbaar",
        160,
    )
    return ids


def nieuw(pid):
    return lab.vraag(
        "goals",
        {
            "project": pid,
            "recipe": "teller",
            "goal": "Tel bezoekers bij de ingang",
            "max_requests": 5,
            "minutes": 9,
            "budget": 0,
            "provider": "lokaal",
        },
        202,
    )["id"]


def reeks(ms):
    data = sorted(ms)
    return {
        "aantal": len(data),
        "p50_ms": round(data[math.ceil(0.50 * len(data)) - 1], 3),
        "p95_ms": round(data[math.ceil(0.95 * len(data)) - 1], 3),
        "max_ms": round(data[-1], 3),
    }


def lees(latentie):
    begin = time.monotonic_ns()
    with lab.sessie.open(lab.basis + "/v1/state", timeout=12) as res:
        inhoud = res.read()
        duur = (time.monotonic_ns() - begin) / 1000000
        assert (
            res.status == 200 and res.headers.get_content_type() == "application/json"
        )
    latentie.append(duur)
    antwoord = json.loads(inhoud)
    contract.response(
        {
            "method": "GET",
            "path": "/v1/state",
            "type": "application/json",
            "status": 200,
            "headers": [],
            "reply": antwoord,
        }
    )
    return antwoord["studio"]


def procesmeter():
    # Alleen de directe Studio-zuster van dit meetproces. Het vaste pad
    # voorkomt het uitlezen van toevallige andere processen op de bouwmachine.
    ouder = os.getppid()
    kinderen = Path(f"/proc/{ouder}/task/{ouder}/children").read_text().split()
    procs = [
        p
        for p in kinderen
        if Path("/proc", p, "exe").resolve() == (lab.keten / "bin/lds-studio").resolve()
    ]
    assert len(procs) == 1
    mapje = Path("/proc", procs[0])

    def meet():
        assert (mapje / "exe").resolve() == (lab.keten / "bin/lds-studio").resolve()
        r = (mapje / "stat").read_text().split()
        cpu = (int(r[13]) + int(r[14])) / os.sysconf("SC_CLK_TCK")
        geheugen = int(r[23]) * os.sysconf("SC_PAGE_SIZE") / (1 << 20)
        return cpu, geheugen

    return meet


def moment(tekst):
    return datetime.fromisoformat(tekst.replace("Z", "+00:00")).timestamp()


def onderzoek(s, opdracht):
    g = s["goals"][opdracht]
    assert g["state"] == "WAITING_APPROVAL" and g["used"] == 5
    assert (
        g["sha"] == s["projects"][g["project"]]["sha"]
        and s["projects"][g["project"]]["git"] == "SYNCED"
    )
    gebeurtenissen = lab.vraag("projects/" + g["project"] + "/report")["recent_events"]
    begin = moment(g["created"])
    start = begin
    sporen = []
    for nr, id in enumerate(g["plan"]):
        stap = s["jobs"][id]
        assert (
            stap["state"] == "SUCCEEDED" and stap["attempts"] == 1 and stap["evidence"]
        )
        assert nr == 0 or stap["sha"] == g["sha"]
        # De worker is na een taakcommit alweer beschikbaar wanneer Forgejo
        # de synchronisatie nog moet bevestigen. Tel uitsluitend actieve leases.
        gebeurtenissen_stap = sorted(
            [
                e
                for e in gebeurtenissen
                if e["aggregate_id"] == id
                and e["type"] in ("job.leased", "job.verifying", "job.succeeded")
            ],
            key=lambda e: e["sequence"],
        )
        verwacht = ["job.leased", "job.succeeded"]
        if stap["kind"] == "implementatie":
            verwacht.insert(1, "job.verifying")
        assert [e["type"] for e in gebeurtenissen_stap] == verwacht
        eerste, vrij = gebeurtenissen_stap[:2]
        tijd = moment(eerste["occurred_at"])
        terug = moment(vrij["occurred_at"])
        einde = moment(stap["updated"])
        assert (
            tijd >= start - 0.001 and terug >= tijd - 0.001 and einde >= terug - 0.001
        )
        sporen.append(
            {
                "soort": stap["kind"],
                "rol": stap["role"],
                "worker": stap["worker"],
                "wachttijd_ms": round((tijd - start) * 1000, 3),
                "duur_ms": round((einde - tijd) * 1000, 3),
                "werker_ms": round((terug - tijd) * 1000, 3),
                "bevestiging_ms": round((einde - terug) * 1000, 3),
                "toegewezen": eerste["sequence"],
                "vrij": vrij["sequence"],
                "start": tijd,
                "einde": einde,
            }
        )
        start = einde
    bewijs = lab.vraag("artifacts/" + g["artifact"] + "/download")
    assert hashlib.sha256(bewijs).hexdigest() == g["digest"]
    return {
        "commit": g["sha"],
        "pakket": g["digest"],
        "duur_ms": round((start - begin) * 1000, 3),
        "taken": sporen,
    }


def piek(taken, rollen):
    punten = sorted(
        (tijd, stap)
        for j in taken
        if j["rol"] in rollen
        for tijd, stap in ((j["toegewezen"], 1), (j["vrij"], -1))
    )
    actief = 0
    maximum = 0
    for _, extra in punten:
        actief += extra
        maximum = max(maximum, actief)
    assert actief == 0
    return maximum


def meting(ids, meet, media):
    snelheid = []
    cpu, geheugen = meet()
    begin = time.monotonic()
    doelen = [nieuw(p) for p in ids]
    while time.monotonic() - begin < 115:
        assert media.poll() is None
        status = lees(snelheid)
        geheugen = max(geheugen, meet()[1])
        uitkomst = {status["goals"][d]["state"] for d in doelen}
        assert not uitkomst.intersection({"CANCELED", "FAILED", "BLOCKED"}), uitkomst
        if uitkomst == {"WAITING_APPROVAL"}:
            break
        time.sleep(0.24)
    else:
        raise RuntimeError("Niet alle ontwerpen bereikten de vrijgavegrens")
    duur = time.monotonic() - begin
    gebruik = meet()[0] - cpu
    proeven = [onderzoek(status, d) for d in doelen]
    taken = [taak for groep in proeven for taak in groep["taken"]]
    pieken = {
        "bouw_en_verificatie": piek(taken, {"ci"}),
        "ontwerp": piek(taken, {"maker"}),
        "licht": piek(taken, {"maker", "audit"}),
    }
    assert (
        pieken["bouw_en_verificatie"] == 1
        and 1 <= pieken["ontwerp"] <= 3
        and pieken["licht"] <= 4
    ), pieken
    return {
        "aangeboden": len(ids),
        "aangesloten_ontwerpers": len(
            [
                n
                for n in status["nodes"].values()
                if n["role"] == "maker" and n["state"] == "READY"
            ]
        ),
        "gebruikte_ontwerpers": len(
            {j["worker"] for j in taken if j["rol"] == "maker"}
        ),
        "seconden": round(duur, 3),
        "werkproces_cpu_kernen": round(gebruik / duur, 3),
        "werkproces_rss_piek_mib": round(geheugen, 3),
        "http": reeks(snelheid),
        "aanvragen_ms": [round(t, 3) for t in snelheid],
        "wachttijd": reeks([t["wachttijd_ms"] for t in taken]),
        "bouw": reeks([t["duur_ms"] for t in taken if t["soort"] == "bouw"]),
        "fouten": sum(
            bool(j.get("last_fault")) or j["state"] != "SUCCEEDED"
            for d in doelen
            for j in (status["jobs"][id] for id in status["goals"][d]["plan"])
        ),
        "gelijktijdig": pieken,
        "opdrachten": proeven,
    }


def alarm(pid, media):
    assert druk(ruimte=2048) == "DRAIN"
    id = nieuw(pid)

    def uitgesteld(s):
        g = s["goals"][id]
        return all(s["jobs"][j]["state"] == "SUCCEEDED" for j in g["plan"][:2])

    s = wacht(uitgesteld, "De lichte taken stopten bij een begrensde bouwstop")
    g = s["goals"][id]
    job = g["plan"][2]
    assert s["jobs"][job]["attempts"] == 0 and s["jobs"][job]["state"] == "QUEUED"
    assert druk(gezond="alarm") == "STOP"
    assert druk() == "STOP"
    begin = time.monotonic()
    aantal = 0
    while True:
        assert media.poll() is None
        s = data()
        assert s["pressure"]["mode"] == "STOP" and s["jobs"][job]["attempts"] == 0
        aantal += 1
        verloop = time.monotonic() - begin
        if verloop >= 60.1:
            break
        if aantal == 4:
            assert druk() == "STOP"
        time.sleep(1.75)
    assert druk() == "NORMAL"
    s = wacht(
        lambda s: s["goals"][id]["state"] == "WAITING_APPROVAL",
        "Geen automatische hervatting na afkoeling",
    )
    g = s["goals"][id]
    return {
        "blokkade_s": round(verloop, 3),
        "steekproeven": aantal,
        "standen": ["DRAIN", "STOP", "NORMAL"],
        "resultaat": onderzoek(s, id),
    }


def proef():
    lab.vraag(
        "login",
        {
            "login": "beheer",
            "password": (lab.mapnaam / "aanmelding").read_text().strip(),
        },
    )
    lab.csrf = lab.vraag("session")["user"]["csrf"]
    meter = procesmeter()
    projecten = maak_projecten()
    begin = []
    for _ in range(12):
        lees(begin)
        time.sleep(0.12)
    verslag = {
        "schema": "lds.belasting/v1",
        "basis": reeks(begin),
        "basis_ms": [round(x, 3) for x in begin],
        "rondes": [],
    }
    print(
        "Zestien projecten en runners gesynchroniseerd. Basismeting status",
        verslag["basis"]["p95_ms"],
        "ms p95",
        flush=True,
    )
    with ExitStack() as stapel:
        voortgang = lab.mapnaam / "media.log"
        media = sp.Popen(
            [
                "ffmpeg",
                "-v",
                "error",
                "-nostdin",
                "-filter_threads",
                "1",
                "-threads",
                "1",
                "-re",
                "-f",
                "lavfi",
                "-i",
                "testsrc2=size=480x270:rate=12",
                "-t",
                "480",
                "-c:v",
                "mpeg4",
                "-threads",
                "1",
                "-progress",
                voortgang,
                "-f",
                "null",
                "-",
            ],
            stdin=sp.DEVNULL,
            stdout=sp.DEVNULL,
            stderr=sp.DEVNULL,
            env={
                "PATH": "/usr/bin:/bin",
                "HOME": str(lab.mapnaam),
                "TMPDIR": str(lab.mapnaam),
                "OMP_NUM_THREADS": "1",
                "OPENBLAS_NUM_THREADS": "1",
            },
        )
        stapel.callback(stop, media)
        extra = []
        for n in (1, 2, 4, 8):
            while len(extra) + 1 < n:
                extra.append(verbind(stapel, len(extra) + 2))
            wacht(
                lambda s: len(
                    [
                        v
                        for v in s["nodes"].values()
                        if v["role"] == "maker" and v["state"] == "READY"
                    ]
                )
                == n,
                "Aanvullende ontwerper ontbreekt",
            )
            item = meting(projecten[:n], meter, media)
            del projecten[:n]
            assert (
                item["fouten"] == 0
                and item["aangesloten_ontwerpers"] == n
                and all(p.poll() is None for p in extra)
            )
            verslag["rondes"].append(item)
            print(
                "Eén opdracht bij één ontwerper ·"
                if n == 1
                else f"{n} opdrachten bij {n} ontwerpers ·",
                item["seconden"],
                "seconden · status p95",
                item["http"]["p95_ms"],
                "ms · bouw p95",
                item["bouw"]["p95_ms"],
                "ms",
                flush=True,
            )
        print(
            "F167 PASS Vijftien webprojecten op vier belastingsniveaus bouwen en alle pakketvingerafdrukken en taakgrenzen controleren",
            flush=True,
        )
        verslag["alarm"] = alarm(projecten[0], media)
        assert all(p.poll() is None for p in extra)
        frames = [
            int(r.split("=")[1])
            for r in voortgang.read_text().splitlines()
            if r.startswith("frame=")
        ]
        assert frames[-1] > frames[0] and frames[-1] >= 600 and media.poll() is None
        verslag["media"] = {
            "bron": "testsrc2",
            "breedte": 480,
            "hoogte": 270,
            "fps": 12,
            "encoder": "mpeg4",
            "threads": 1,
            "gemeten_frames": frames[-1],
        }
        print(
            "F168 PASS Lichte taken laten doorgaan, bouw uitstellen bij krapte, blokkeren bij een alarm en na afkoeling één keer hervatten",
            flush=True,
        )
    lab.vraag("logout", {})
    verslag["niet_gecontroleerd"] = [
        "Productiebelasting en media-afspeelkwaliteit",
        "Externe AI-programma’s, hardwareversnelling en abonnementen",
        "Prestatiegarantie voor een andere machine",
    ]
    opslag = lab.keten / "logs/belasting.json"
    opslag.write_text(json.dumps(verslag, indent=2, ensure_ascii=False) + "\n")
    doel = lab.keten / "logs/contract/belasting"
    doel.mkdir(mode=0o700, parents=True, exist_ok=True)
    verkeer = {
        "routes": contract.observed,
        "gevalideerd": contract.validated,
        "niet_gecontroleerd": contract.skipped,
        "afwijkingen": contract.errors,
    }
    (doel / "verkeer.json").write_text(json.dumps(verkeer, indent=2, sort_keys=True))
    assert not contract.errors and not contract.skipped
    print(
        "Meting afgerond · 80 taken, alle webpakketten gecontroleerd · status en API-contract vergeleken",
        flush=True,
    )


if __name__ == "__main__":
    proef()
