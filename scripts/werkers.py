"""Vaste rollen van de lokale proef. Geen netwerkpoort of vrije proceskeuze."""

from hashlib import file_digest
import json
import os
from pathlib import Path
import re
import select
import socket
import subprocess as sp
import time

from lab import stop
from standplaats import Koppelingen, Ongeldig, identiteit


def programma():
    pad = Path(os.environ["KETEN"]) / "bin/lds-worker"
    with pad.open("rb") as f:
        return file_digest(f, "sha256").hexdigest()


def kanaal(stack, env):
    env.pop("LDS_WORKBENCH_FD", None)
    if env.get("LDS_STANDPLAATS") not in ("nieuw", "terug"):
        return None, None
    eigen, studio = socket.socketpair(socket.AF_UNIX, socket.SOCK_SEQPACKET)
    stack.enter_context(eigen)
    stack.enter_context(studio)
    env["LDS_WORKBENCH_FD"] = str(studio.fileno())
    return eigen, studio


class Werkers:
    def __init__(self, root, spawn, url, cert, hervat, vast):
        self.root, self.spawn, self.url, self.cert = root, spawn, url, cert
        self.processen = {}
        self.koppelingen = Koppelingen(root) if hervat else None
        self.digest = programma() if vast else None

    def starten(self, rol, pad, uitnodiging=None, bestand=None):
        mapje = self.root / rol
        proef = rol == "maker" and os.environ.get("LDS_TEST_INCIDENT") == "1"
        if self.digest:
            if programma() != self.digest or proef:
                raise Ongeldig("De lokale worker is gewijzigd.")
            opdracht = [Path(os.environ["KETEN"]) / "bin/lds-worker"]
        else:
            opdracht = (
                ["python3", "scripts/incidentlab.py"] if proef else ["lds-worker"]
            )
        if rol == "audit" and (
            os.environ.get("LDS_TEST_BROWSERJOB") == "1"
            or os.environ.get("LDS_BROWSERPROEF") == "1"
        ):
            standaard = (
                Path(os.environ["KETEN"])
                / "cache/browsers/chromium_headless_shell-1259/chrome-headless-shell-linux64/chrome-headless-shell"
            )
            chrome = Path(os.environ.get("LDS_CHROMIUM") or standaard).resolve()
            kern = Path("node_modules/playwright-core").resolve()
            if os.environ.get("LDS_BROWSERPAKKET") == "1":
                basis = Path(os.environ["KETEN"]) / "browser"
                chrome = basis / "chromium/chrome-headless-shell"
                kern = basis / "playwright-core"
            opdracht += ["-browsermap", chrome.parent, "-playwrightmap", kern]
        opdracht += ["-url", self.url, "-role", rol, "-ca", self.cert, "-state", pad]
        if uitnodiging:
            opdracht += ["-invitation", uitnodiging, "-code-file", "-"]
        elif bestand:
            opdracht += ["-code-file", bestand]
        return self.spawn(
            rol,
            opdracht,
            {
                "PATH": os.environ["PATH"],
                "HOME": str(mapje),
                "TMPDIR": str(mapje),
                "GOMAXPROCS": "1",
                "LDS_TEST_INCIDENT": "1" if proef else "0",
                "PYTHONDONTWRITEBYTECODE": "1",
            },
            stdin=sp.PIPE if uitnodiging else sp.DEVNULL,
        )

    def eerste(self, rol, bestand):
        pad = (
            self.root / self.koppelingen.paden[rol]
            if self.koppelingen
            else self.root / rol / "identiteit"
        )
        self.processen[rol] = self.starten(rol, pad, bestand=bestand)

    def vervang(self, opdracht):
        if set(opdracht) != {"role", "previous", "id", "code"} or not all(
            isinstance(waarde, str) for waarde in opdracht.values()
        ):
            raise Ongeldig("Ongeldige vervangopdracht.")
        rol, oud, nummer = opdracht["role"], opdracht["previous"], opdracht["id"]
        pad = self.koppelingen.kandidaat(rol, oud, nummer)
        code = opdracht["code"]
        if (
            pad.exists()
            or pad.is_symlink()
            or not re.fullmatch(r"[a-zA-Z0-9_-]{43}", code)
        ):
            raise Ongeldig("De nieuwe uitnodiging klopt niet.")
        proces = self.starten(rol, pad, uitnodiging=nummer)
        try:
            with proces.stdin as pijp:
                pijp.write(code.encode("ascii"))
            grens = time.monotonic() + 12
            while proces.poll() is None and time.monotonic() < grens:
                try:
                    if identiteit(pad, rol) == nummer:
                        break
                except (FileNotFoundError, Ongeldig, json.JSONDecodeError):
                    # De worker maakt zijn bestand exclusief aan en schrijft het daarna.
                    pass
                time.sleep(0.06)
            else:
                raise Ongeldig("Geen bevestigde koppeling van de nieuwe worker.")
            self.koppelingen.wissel(rol, oud, nummer)
        except BaseException:
            stop(proces)
            raise
        vorige = self.processen[rol]
        self.processen[rol] = proces
        stop(vorige)

    def luister(self, verbinding, srv):
        if verbinding is None:
            return srv.wait()
        if self.koppelingen is None:
            self.koppelingen = Koppelingen(self.root)
        verbinding.sendall(json.dumps(self.koppelingen.nummers).encode())
        while srv.poll() is None:
            if not select.select([verbinding], [], [], 0.5)[0]:
                continue
            bericht = verbinding.recv(1025)
            if not bericht or len(bericht) > 1024:
                return srv.wait()
            opdracht = json.loads(bericht)
            antwoord = {"id": opdracht["id"], "ok": False}
            try:
                self.vervang(opdracht)
                antwoord["ok"] = True
            except (Ongeldig, OSError, TypeError, KeyError, ValueError):
                print(
                    "Geen bevestigde vervanging. Controleer de lokale werkplaats.",
                    flush=True,
                )
            try:
                verbinding.sendall(json.dumps(antwoord).encode())
            except OSError:
                return srv.wait()
        return srv.returncode
