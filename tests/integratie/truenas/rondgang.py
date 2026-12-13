#!/usr/bin/env python3
"""Bedien alleen de eigen afgeschermde TrueNAS-testmachine. Gebruik de afgesproken stackvergrendeling."""

import argparse
from contextlib import contextmanager
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess as sp
import sys
import time

MAP = Path(__file__).parent.resolve()
LAB = Path(os.environ["KETEN"]).resolve() / "tmp/truenaslab"
UIT = LAB / "uitwisseling"
METING = LAB / "meting"


def programma(naam, *args):
    return [sys.executable, "-u", str(MAP / (naam + ".py")), *args]


def controleer():
    if not __debug__ or not os.getuid() or LAB.resolve() != LAB:
        raise SystemExit("Alleen een eigen testmap als gewone gebruiker toegestaan")
    assert LAB.stat().st_uid == os.getuid() and LAB.stat().st_mode & 0o077 == 0
    assert (LAB / "omgeving").read_text() == "lds.lokale.app-proef/v1\n"
    for pad in (UIT, METING, LAB / "privaat", LAB / "voorraad"):
        assert pad.resolve() == pad and pad.is_dir()
    assert not any(
        (LAB / n).exists() for n in ("qmp.sock", "uitwisseling/beschikbaar", "werk")
    )
    namen = json.loads((LAB / "voorraad/keuze.json").read_bytes())
    assert set(namen) == {"vorige", "studio", "web1", "web2"}
    assert namen["vorige"]["app_name"] == namen["studio"]["app_name"] == "leon-studio"
    assert namen["web1"]["app_name"] == namen["web2"]["app_name"] != "leon-studio"
    assert not (METING / "workerstart.jsonl").exists()


def wacht(proc, seconden, test):
    eind = time.monotonic() + seconden
    while time.monotonic() < eind:
        if proc.poll() is not None:
            raise RuntimeError("De eigen voorgrondtaak stopte voortijdig")
        if test():
            return
        time.sleep(0.25)
    raise RuntimeError("De proefomgeving kwam niet op tijd beschikbaar")


def bedien(opdrachten):
    for stap in opdrachten.split():
        proc = sp.run(
            programma("opdracht", stap, "--tijd", "225"),
            capture_output=True,
            text=True,
            timeout=235,
        )
        # Bewaar vrije tekst over browserfouten uitsluitend binnen de privémap.
        if proc.returncode:
            print(
                "opdracht.py",
                stap,
                "· exit",
                proc.returncode,
                "· controle afgebroken",
                flush=True,
            )
            raise RuntimeError(
                "Geen bevestiging van "
                + stap
                + ". Zie het afgeschermde antwoord van de browser."
            )
        resultaat = proc.stdout.strip().splitlines()[-1]
        assert len(resultaat) < 280
        print("opdracht.py", stap, "· exit 0 ·", resultaat, flush=True)


def stop(proc):
    if proc.poll() is None:
        proc.terminate()
        proc.wait(25)


@contextmanager
def gast():
    assert not (LAB / "qmp.sock").exists()
    p = sp.Popen(programma("open", "gebruiken"), stdin=sp.DEVNULL)
    try:
        wacht(
            p,
            95,
            lambda: (UIT / "beschikbaar").is_file() and (LAB / "qmp.sock").is_socket(),
        )
        bedien("starten open aanmelden")
        yield
        bedien("uit afsluiten")
        if p.wait(160) != 0:
            raise RuntimeError("Onverwachte eindstatus van de gast")
    finally:
        if p.poll() is None:
            if (LAB / "qmp.sock").is_socket():
                sp.run(programma("console", "uit"), timeout=15, check=False)
            try:
                p.wait(115)
            except sp.TimeoutExpired:
                stop(p)


@contextmanager
def werkers(ronde):
    bestand = METING / "workerstart.jsonl"
    p = sp.Popen(programma("werkers", "koppel"), stdin=sp.DEVNULL)
    try:
        wacht(
            p,
            80,
            lambda: bestand.exists() and len(bestand.read_text().splitlines()) == ronde,
        )
        yield
        if p.poll() is not None:
            raise RuntimeError("Onverwacht einde van de eigen workers")
    finally:
        if (LAB / "werk").is_dir():
            (LAB / "werk/stop").touch()
        try:
            p.wait(40)
        except sp.TimeoutExpired:
            stop(p)
    assert p.returncode == 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--nieuw-platform",
        action="store_true",
        help="uitsluitend bij de eerste start op drie lege labdisks",
    )
    args = parser.parse_args()
    controleer()
    nieuw = not (METING / "handelingen.jsonl").exists()
    assert nieuw == args.nieuw_platform
    if not nieuw:
        assert (LAB / "privaat/beheer.priv").is_file()
        assert (METING / "beelden/apps-actief.png").is_file()
        assert not any(
            json.loads(r)["stap"] == "wizard-geopend"
            for r in (METING / "handelingen.jsonl").read_text().splitlines()
        )
    with gast():
        if nieuw:
            bedien("certificaat netwerk opslag spiegelen apps apppool")
        else:
            bedien("apps")
        bedien(
            "controleer-pool ontdekken profiel-vorige installeren portal-voorganger containerconsole vingerafdruk activeren project koppelen"
        )
        with werkers(1):
            bedien("runner bouwen vijf-stappen")
    shutil.copyfile(METING / "diensten.json", METING / "installatie.json")
    with gast():
        bedien("apps controleer-pool opnieuw")
        with werkers(2):
            bedien(
                "bekijk besturen vrijgeven downloads-oud beheer containerconsole procesrechten applijst"
            )
            for versie, fase in (
                ("studio", "nieuw"),
                ("vorige", "terug"),
                ("studio", "hernieuwd"),
            ):
                bedien(
                    f"wissel-{versie} verifieer-{versie} vergelijk-{fase} downloads-{fase} beheer"
                )
            bedien(
                "ontdekken profiel-web1 installeren web-eerste selecteer-webapp wissel-web2 web-tweede verifieer-web2 selecteer-webapp wissel-web1 web-terug verifieer-web1 selecteer-webapp wis-webapp"
            )
            bedien(
                "selecteer-studio herstart vergelijk-opgestart downloads-opgestart beheer containerconsole procesrechten applijst"
            )
        bedien(
            "wis-studio startfilm ontdekken profiel-studio installeren sluitfilm lege-installatie wis-studio"
        )
    assert not (LAB / "qmp.sock").exists() and not (UIT / "beschikbaar").exists()
    print(
        "Twee starts, gebruikersproject, versiewissels, herinstallatie en verwijdering in de TrueNAS-VM voltooid"
    )


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))
    main()
