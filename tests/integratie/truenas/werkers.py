#!/usr/bin/env python3
"""Koppel gedownloade workerpakketten in drie afzonderlijke omgevingen, binnen de lock van de VM."""

from pathlib import Path
import hashlib
import ipaddress
import json
import os
import re
import socket
import signal
import subprocess as sp
import sys
import time
import zipfile

ROLLEN = ("maker", "ci", "audit")
VERWACHT = {"SHA256SUMS", "lds-worker", "doel", "LEESMIJ.txt", "koppel.sh", "tls.crt"}


def soma(p):
    with p.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def uitpakken(lab, werk, rol):
    assert rol in ROLLEN
    doel = werk / rol
    zip = lab / "privaat" / (rol + ".zip")
    assert zip.is_file() and not zip.is_symlink() and zip.stat().st_size < 45 << 20
    with zipfile.ZipFile(zip) as z:
        assert len(z.namelist()) == len(VERWACHT) and set(z.namelist()) == VERWACHT
        doel.mkdir(mode=0o700, exist_ok=True)
        for naam in z.namelist():
            assert z.getinfo(naam).file_size < 36 << 20
            bestand = doel / naam
            data = z.read(naam)
            if bestand.exists():
                assert not bestand.is_symlink() and bestand.read_bytes() == data
            else:
                bestand.write_bytes(data)
                bestand.chmod(0o700 if naam in ("koppel.sh", "lds-worker") else 0o600)
    assert soma(doel / "lds-worker") == soma(
        Path("internal/workerkit/runtime/lds-worker")
    )
    assert soma(doel / "koppel.sh") == soma(Path("internal/workerkit/koppel.sh"))
    info = (doel / "doel").read_text().splitlines()
    assert (
        info[:2] == ["https://studio.invalid:8443", rol]
        and len(info) == 3
        and re.fullmatch("[a-f0-9]{24}", info[2])
    )
    cert = sp.check_output(
        ["openssl", "x509", "-in", doel / "tls.crt", "-outform", "der"]
    )
    assert (
        hashlib.sha256(cert).hexdigest()
        == (lab / "privaat/vergelijk.priv").read_text().strip()
    )
    return doel


def opties(lab, werk):
    p = Path(__file__).parent.resolve()
    return [
        "bwrap",
        "--unshare-all",
        "--die-with-parent",
        "--new-session",
        "--cap-drop",
        "ALL",
        "--clearenv",
        "--ro-bind",
        "/usr",
        "/usr",
        "--symlink",
        "usr/bin",
        "/bin",
        "--symlink",
        "usr/lib",
        "/lib",
        "--symlink",
        "usr/lib64",
        "/lib64",
        "--dev",
        "/dev",
        "--proc",
        "/proc",
        "--ro-bind",
        "/etc/ld.so.cache",
        "/etc/ld.so.cache",
        "--ro-bind",
        werk.parent / "hosts",
        "/etc/hosts",
        "--ro-bind",
        lab / "kanaal",
        "/kanaal",
        "--bind",
        werk,
        "/werk",
        "--dir",
        "/proef",
        "--ro-bind",
        p / "brug.py",
        "/proef/brug.py",
        "--ro-bind",
        p / "werkers.py",
        "/proef/werkers.py",
        "--setenv",
        "TMPDIR",
        "/werk",
        "--setenv",
        "PATH",
        "/usr/bin:/bin",
        "--setenv",
        "HOME",
        "/werk",
        "--setenv",
        "PYTHONDONTWRITEBYTECODE",
        "1",
        "--chdir",
        "/werk",
        "python3",
        "/proef/werkers.py",
        "binnen",
    ]


def binnen():
    from brug import verbind

    assert (
        Path.cwd() == Path("/werk") and os.getuid() != 0 and not Path("/lab").exists()
    )
    assert (
        int(Path("/proc/self/status").read_text().split("CapEff:")[1].split()[0], 16)
        == 0
    )
    with verbind(False):
        proc = sp.Popen(["bash", "koppel.sh"])
        signal.signal(signal.SIGTERM, lambda *_: proc.terminate())
        try:
            while proc.poll() is None and Path("/kanaal/studio.sock").is_socket():
                time.sleep(0.4)
        finally:
            if proc.poll() is None:
                proc.terminate()
            proc.wait(12)


def buiten():
    lab = Path(os.environ["KETEN"]) / "tmp/truenaslab"
    assert os.getuid() != 0 and lab.resolve() == lab and lab.stat().st_mode & 0o077 == 0
    assert (lab / "omgeving").read_text() == "lds.lokale.app-proef/v1\n"
    kanaal = lab / "kanaal/studio.sock"
    assert (lab / "qmp.sock").is_socket() and kanaal.is_socket()
    werk = lab / "werk"
    werk.mkdir(mode=0o700, exist_ok=True)
    lus = socket.gethostbyname("localhost")
    assert ipaddress.ip_address(lus).is_loopback
    (werk / "hosts").write_text(lus + " localhost studio.invalid\n")
    stop = werk / "stop"
    stop.unlink(missing_ok=True)
    procs = {}
    try:
        for rol in ROLLEN:
            mapje = uitpakken(lab, werk, rol)
            code = lab / "privaat" / (rol + ".priv")
            actief = (mapje / "identiteit").is_file()
            if not actief:
                assert not code.is_symlink() and re.fullmatch(
                    "[a-zA-Z0-9_-]{43}", code.read_text().strip()
                )
            with open(lab / "privaat" / (rol + ".worker"), "wb") as f:
                proc = sp.Popen(
                    opties(lab, mapje), stdout=f, stderr=sp.STDOUT, stdin=sp.PIPE
                )
            procs[rol] = proc
            if not actief:
                proc.stdin.write(code.read_bytes().strip() + b"\n")
            proc.stdin.close()
            for _ in range(120):
                if (mapje / "identiteit").is_file() or proc.poll() is not None:
                    break
                time.sleep(0.15)
            ident = mapje / "identiteit"
            assert (
                proc.poll() is None
                and ident.is_file()
                and not ident.is_symlink()
                and ident.stat().st_mode & 0o777 == 0o600
            ), "Koppeling niet actief voor " + rol
            code.unlink(missing_ok=True)
            print(
                "Gecontroleerd programma, TLS-certificaat en persoonlijke proefidentiteit met rechten 0600 voor",
                rol,
            )
        assert len(procs) == 3
        (lab / "meting/workerstart.jsonl").open("a").write(
            json.dumps(
                dict(
                    programma=soma(werk / "ci/lds-worker"),
                    rollen=sorted(procs),
                    nieuw=not actief,
                )
            )
            + "\n"
        )
        while kanaal.is_socket() and not stop.exists():
            if any(p.poll() is not None for p in procs.values()):
                break
            time.sleep(0.4)
    finally:
        for p in procs.values():
            if p.poll() is None:
                p.terminate()
        for p in procs.values():
            p.wait(12)
    print("Drie aparte afgeschermde workerprocessen afgesloten")


if __name__ == "__main__":
    assert __debug__ and sys.argv[1:] in (["binnen"], ["koppel"])
    if sys.argv[1] == "binnen":
        binnen()
    else:
        buiten()
