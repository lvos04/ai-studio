#!/usr/bin/env python3
"""Vijf normale browserstarts uit één ZIP, plus de beveiliging van de werkplaats."""

from hashlib import sha256
import json
import os
from pathlib import Path
import re
import signal
import socket
import ssl
import subprocess as sp
import tempfile
import threading
from urllib.parse import urlparse
from pakket import basis, git, k, maak_zip, schrijf_hashes, uitpakken

START = ["bash", "Probeer.sh", "--bewaren"]


def omgeving():
    env = {
        naam: waarde
        for naam, waarde in os.environ.items()
        if not naam.startswith("LDS_") and naam not in ("KETEN", "REPO", "PYTHONPATH")
    }
    env["PATH"] = "/usr/lib/postgresql/16/bin:/usr/bin:/bin"
    return env


def proberen(pakket, fase, extra=()):
    root = pakket / ".proef/werkplaats"
    gestart, gereed = threading.Event(), threading.Event()
    vast = {}

    def regels():
        for regel in proces.stdout:
            if regel.startswith("De lokale labproef start nu."):
                gestart.set()
            if regel.startswith("Open https://localhost:"):
                vast["url"] = regel.split()[1]
            if regel.startswith("SHA-256 "):
                vast["hash"] = regel.split()[1]
            if regel.startswith("Het lokale wachtwoord staat afgeschermd in "):
                vast["pad"] = Path(regel.split("afgeschermd in ", 1)[1].strip())
                gereed.set()
            if regel.strip() == "Werkplaats gestopt en bewaard":
                vast["bewaard"] = True
        gestart.set()
        gereed.set()

    with tempfile.TemporaryFile(dir=k / "tmp") as stderr:
        proces = sp.Popen(
            [*START, *extra],
            cwd=pakket,
            env=omgeving(),
            stdout=sp.PIPE,
            stderr=stderr,
            text=True,
            start_new_session=True,
        )
        lezer = threading.Thread(target=regels)
        lezer.start()
        try:
            if not gestart.wait(1200) or not gereed.wait(150) or "pad" not in vast:
                stderr.seek(0)
                fout = stderr.read().decode(errors="replace")
                for onderdeel in (
                    "Verkeerd eigendom",
                    "een lokale poort",
                    "gewijzigd",
                    "onvolledig",
                    "afgeschermd",
                    "initdb",
                    "pg_ctl",
                    "RuntimeError",
                    "Ongeldig",
                    "forgejo",
                ):
                    if onderdeel.casefold() in fout.casefold():
                        print("Startdiagnose", onderdeel)
                raise RuntimeError("De werkplaats startte niet in fase " + fase)
            url = vast["url"]
            assert re.fullmatch(r"https://localhost:[0-9]{1,5}", url)
            assert (
                vast["pad"] == root / "aanmelding" and root.stat().st_mode & 0o077 == 0
            )
            assert not (root / "studio/startcode").exists()
            pem = ssl.get_server_certificate(
                ("localhost", urlparse(url).port),
                ca_certs=str(root / "studio/tls.crt"),
                timeout=6,
            )
            assert sha256(ssl.PEM_cert_to_DER_cert(pem)).hexdigest() == vast["hash"]
            sp.run(
                [
                    "node",
                    "tests/e2e/bewaren.mjs",
                    url,
                    vast["pad"],
                    fase,
                    pakket.parent,
                    *(["--browser"] if "--browser" in extra else []),
                ],
                check=True,
                timeout=140,
            )
            assert proces.poll() is None
        finally:
            if proces.poll() is None:
                os.killpg(proces.pid, signal.SIGINT)
                try:
                    proces.wait(45)
                except sp.TimeoutExpired:
                    os.killpg(proces.pid, signal.SIGTERM)
                    proces.wait(30)
            lezer.join(5)
        stderr.seek(0)
        assert not stderr.read().strip(), "Onverwachte melding bij start of afsluiting"
    assert not lezer.is_alive() and proces.returncode == 0 and vast["bewaard"]
    assert root.is_dir() and not (root / "postgres/postmaster.pid").exists()
    staat = json.loads((root / "werkplaats.json").read_bytes())
    assert staat["browserproef"] is ("--browser" in extra)
    for naam, vingerafdruk in staat["bestanden"].items():
        p = root / naam
        assert p.is_relative_to(root) and not p.is_symlink()
        assert sha256(p.read_bytes()).hexdigest() == vingerafdruk
    return vast["url"], vast["hash"], staat


def bewaken(pakket):
    root = pakket / ".proef/werkplaats"
    kenmerk = (root / "werkplaats.json").read_bytes()

    def weigering(tekst):
        p = sp.run(
            START,
            cwd=pakket,
            env=omgeving(),
            timeout=1250,
            capture_output=True,
            text=True,
        )
        assert (
            p.returncode != 0
            and tekst in p.stderr
            and "Forgejo lokaal actief" not in p.stdout
        )
        assert not (root / "postgres/postmaster.pid").exists()
        assert (root / "werkplaats.json").read_bytes() == kenmerk

    bestand = root / "herstelsleutel"
    tijdelijk = root / "even-weg"
    bestand.rename(tijdelijk)
    try:
        weigering("onvolledig")
        assert not bestand.exists()
        bestand.symlink_to(tijdelijk.name)
        try:
            weigering("toegangsrechten")
        finally:
            bestand.unlink()
    finally:
        tijdelijk.rename(bestand)
    sleutel = bestand.read_bytes()
    try:
        bestand.write_bytes(sleutel + b".")
        weigering("gewijzigd")
    finally:
        bestand.write_bytes(sleutel)
    with socket.socket() as test:
        poort = json.loads(kenmerk)["poorten"]["studio"]
        test.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        test.bind(("localhost", poort))
        test.listen(1)
        weigering("poort is bezet")
    oud = pakket
    pakket = pakket.with_name("Verplaatst")
    pakket_pad = root.relative_to(oud)
    oud.rename(pakket)
    root = pakket / pakket_pad
    try:
        weigering("locatie")
    finally:
        pakket.rename(oud)
    print(
        "F179 PASS Ontbrekende, gelinkte of gewijzigde sleutel, bezette poort en verplaatste map vóór de start geweigerd",
        flush=True,
    )


def main():
    if os.getuid() == 0 or not __debug__:
        raise SystemExit("Voer uit als gewone gebruiker met Python-controles actief")
    with tempfile.TemporaryDirectory(dir=k / "tmp", prefix="bewaarproef-") as pad:
        mapje = Path(pad)
        bron = mapje / "distributie"
        uitgave = mapje / "werkplaats.zip"
        pakket = mapje / "Uitgepakte proef"
        basis(bron, git("rev-parse", "HEAD"))
        schrijf_hashes(bron)
        maak_zip(bron, uitgave)
        uitpakken(uitgave, pakket)
        controle = proberen(pakket, "nieuw")
        print(
            "F176 PASS Werkplaats uit de ZIP gestart, webproject gebouwd, preview bediend en drie uitgavebestanden gedownload",
            flush=True,
        )
        assert proberen(pakket, "terug") == controle
        print(
            "F177 PASS Na stoppen en heropenen hetzelfde certificaat, dezelfde identiteiten en drie gelijke downloads, daarna nieuwe bouw en preview",
            flush=True,
        )
        assert proberen(pakket, "ingetrokken") == controle
        print(
            "F178 PASS Na de volgende start blijft de ingetrokken worker geblokkeerd en blijft de eerdere uitgave beschikbaar",
            flush=True,
        )
        nieuw = proberen(pakket, "vervanging")
        assert nieuw[:2] == controle[:2]
        eerder = controle[2]["bestanden"]
        nu = nieuw[2]["bestanden"]
        rollen = ("ci", "maker", "audit")
        assert set(eerder) - set(nu) == {r + "/identiteit" for r in rollen}
        assert len(nu) == len(eerder)
        for naam in set(eerder) & set(nu):
            assert eerder[naam] == nu[naam]
        for rol in rollen:
            ander = [
                n for n in nu if re.fullmatch(rol + r"/identiteit-[a-f0-9]{24}", n)
            ]
            assert len(ander) == 1 and nu[ander[0]] != eerder[rol + "/identiteit"]
            assert not (pakket / ".proef/werkplaats" / rol / "identiteit").exists()
        print(
            "F200 PASS Drie ingetrokken lokale workers afzonderlijk vervangen. Een onjuiste naam en twee ongeldige herhalingen geweigerd",
            flush=True,
        )
        assert proberen(pakket, "opvolgers") == nieuw
        print(
            "F201 PASS Na de volgende start blijven de oude workers en runner ingetrokken. Nieuwe runner gemaakt en met de drie opvolgers gebouwd",
            flush=True,
        )
        bewaken(pakket)
    assert not mapje.exists()
    print("Vijf sessies afgesloten en uitsluitend de eigen testwerkplaats opgeruimd")


if __name__ == "__main__":
    main()
