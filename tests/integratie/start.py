#!/usr/bin/env python3
"""Start de gewone lokale gebruiksroute en stuur Ctrl+C naar uitsluitend deze proefgroep."""

import argparse
from hashlib import file_digest, sha256
import os
from pathlib import Path
import re
import signal
import ssl
import subprocess as sp
import threading
import tempfile
import urllib.parse

keten = Path(os.environ["KETEN"]).resolve()
if not __debug__ or os.getuid() == 0:
    raise SystemExit("Gebruik een gewone gebruiker zonder Python-optimalisatie.")


def controleer(pakket=None, archief=None, alleen_lus=False):
    werk = (pakket / ".proef") if pakket else keten
    start = ["bash", "Probeer.sh"] if pakket else ["bash", "studio.sh", "starten"]
    env = os.environ.copy()
    if pakket:
        if (
            not pakket.is_relative_to(keten / "tmp")
            or not (pakket / "Probeer.sh").is_file()
            or werk.exists()
        ):
            raise RuntimeError(
                "Gebruik een verse uitgave binnen de eigen tijdelijke ketenmap."
            )
        env = {
            naam: waarde
            for naam, waarde in env.items()
            if not naam.startswith("LDS_") and naam not in ("KETEN", "REPO")
        }
        env["PATH"] = "/usr/lib/postgresql/16/bin:/usr/bin:/bin"

    if archief or alleen_lus:
        import socket

        assert pakket and {naam for _, naam in socket.if_nameindex()} == {"lo"}, (
            "De offlineproef vereist een eigen netwerkruimte met alleen de lokale lus."
        )
    if alleen_lus:
        assert not archief and not Path("/uitgave").exists()
        # Afwijkende bytes en een koppeling naar een geldig programma moeten
        # beide stranden, ook buiten de controle van de ZIP-inventaris.
        tijdelijk = keten / "tmp" / "bronproef"
        (tijdelijk / "tmp").mkdir(parents=True)
        (tijdelijk / "bin").mkdir()
        vals = tijdelijk / "koppeling"
        vals.symlink_to(pakket / "linux/forgejo")
        for bron in (pakket / "BRONCOMMIT", vals):
            geweigerd = sp.run(
                ["python3", "bron/scripts/forgejobouw.py", "--pakket", bron],
                cwd=pakket,
                env={**env, "KETEN": str(tijdelijk)},
                capture_output=True,
                timeout=10,
            )
            assert (
                geweigerd.returncode == 1
                and b"Ongeldige Git-dienst" in geweigerd.stderr
            )
            assert not any((tijdelijk / "bin").iterdir()) and not any(
                (tijdelijk / "tmp").iterdir()
            )
        print(
            "F223 PASS Gewijzigde Git-dienst en gekoppeld bestand vóór installatie geweigerd",
            flush=True,
        )
    if archief:
        for opties in (
            ["--archief"],
            ["--archief", "--bewaren"],
            ["--bewaren", "--bewaren"],
        ):
            fout = sp.run(
                start + opties, cwd=pakket, env=env, capture_output=True, timeout=12
            )
            assert fout.returncode == 2 and not werk.exists()
        fout = sp.run(
            start + ["--archief", "BRONCOMMIT"],
            cwd=pakket,
            env=env,
            capture_output=True,
            timeout=20,
        )
        assert fout.returncode == 1 and b"Imagearchief geweigerd" in fout.stderr
        assert not (werk / "bin/forgejo").exists() and not any(
            (werk / "downloads").iterdir()
        )
        assert not any((werk / "tmp").iterdir()) and not (werk / "werkplaats").exists()
        werk.rename(pakket.parent / "afgewezen")
        print(
            "F198 PASS Ontbrekende opties, dubbel opgegeven opties en een afwijkend imagearchief geweigerd zonder download",
            flush=True,
        )
        start += ["--archief", os.path.relpath(archief, pakket)]
    toegang = threading.Event()
    einde = threading.Event()
    vast = {}

    def regels():
        for regel in proc.stdout:
            if "Forgejo uit het gecontroleerde imagearchief gelezen" in regel:
                vast["archief"] = True
            if regel.strip() == "De lokale labproef start nu.":
                toegang.set()
            if regel.startswith("Open https://localhost:"):
                vast["url"] = regel.split()[1]
            if regel.startswith("SHA-256 "):
                vast["hash"] = regel.split()[1]
            if regel.startswith("Het tijdelijke wachtwoord staat afgeschermd in "):
                vast["pad"] = Path(
                    regel.removeprefix(
                        "Het tijdelijke wachtwoord staat afgeschermd in "
                    ).strip()
                )
                einde.set()
            if "Testlab gestopt en opgeruimd" in regel:
                vast["opgeruimd"] = True
        toegang.set()
        einde.set()

    with tempfile.TemporaryFile(dir=keten / "tmp") as errors:
        proc = sp.Popen(
            start,
            cwd=pakket,
            env=env,
            text=True,
            start_new_session=True,
            stdout=sp.PIPE,
            stderr=errors,
        )
        lezer = threading.Thread(target=regels)
        lezer.start()
        try:
            # De buitenste vergrendeling staat ook open voor andere lokale proefstapels.
            if not toegang.wait(1200):
                raise RuntimeError("De gedeelde proefomgeving bleef bezet.")
            if not einde.wait(140) or "pad" not in vast:
                raise RuntimeError("De interactieve start is niet bereikbaar.")
            if archief:
                assert vast.get("archief"), "Onbevestigde lokale herkomst van Forgejo"
            if pakket:
                lokaal = werk / "bin/forgejo"
                assert not lokaal.is_symlink() and lokaal.is_file()
                for bestand in (lokaal, pakket / "linux/forgejo"):
                    with bestand.open("rb") as f:
                        assert (
                            file_digest(f, "sha256").hexdigest()
                            == "b9efc90f33687a005662d47e6fc025525ce06b218633b6a03d67e28487e8696c"
                        )
                assert not any((werk / "downloads").iterdir())
            url = vast["url"]
            assert re.fullmatch(r"https://localhost:[0-9]{1,5}", url)
            port = urllib.parse.urlparse(url).port
            pad = vast["pad"].resolve()
            assert pad.name == "aanmelding" and pad.parent.parent == werk / "tmp"
            assert (
                pad.parent.name.startswith("lab-") and pad.stat().st_mode & 0o077 == 0
            )
            crt = pad.parent / "studio" / "tls.crt"
            cert = ssl.get_server_certificate(
                ("localhost", port), ca_certs=str(crt), timeout=5
            )
            assert sha256(ssl.PEM_cert_to_DER_cert(cert)).hexdigest() == vast["hash"]
            sp.run(["node", "tests/e2e/start.mjs", url, pad], check=True, timeout=65)
            print(
                "Uitgepakte ZIP · lokale HTTPS-start, beheerder en drie workers in de browser bevestigd"
                if pakket
                else "F107 PASS Gewone start, onafhankelijke TLS-controle, aanmelden en drie beschikbare workers",
                flush=True,
            )
            assert proc.poll() is None
        finally:
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGINT)
                try:
                    proc.wait(40)
                except sp.TimeoutExpired:
                    os.killpg(proc.pid, signal.SIGTERM)
                    proc.wait(30)
            lezer.join(5)
        errors.seek(0)
        alsnog = bool(errors.read().strip())
    assert not lezer.is_alive() and not pad.parent.exists()
    assert proc.returncode == 0 and vast.get("opgeruimd"), (
        "De proef sloot niet schoon af"
    )
    assert not alsnog, "Onverwachte melding bij stoppen"
    print(
        "Uitgepakte ZIP · Ctrl+C met exitcode nul en tijdelijke projectgegevens verwijderd"
        if pakket
        else "F108 PASS Ctrl+C sluit het lab met exitcode nul en verwijdert de tijdelijke gegevens"
    )


if __name__ == "__main__":
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument("--uitgepakt", type=Path)
    args.add_argument("--alleen-lus", action="store_true")
    args.add_argument("--archief", type=Path)
    opties = args.parse_args()
    controleer(
        opties.uitgepakt.resolve() if opties.uitgepakt else None,
        opties.archief,
        opties.alleen_lus,
    )
