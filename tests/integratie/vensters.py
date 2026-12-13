#!/usr/bin/env python3
"""Bouw een MSI en bedien de geïnstalleerde EXE in een afzonderlijke testomgeving zonder externe verbinding."""

import json
from pathlib import Path
import tempfile
import os
import sys
import subprocess as sp
import socket
import hashlib
import shutil

winep = "/usr/lib/x86_64-linux-gnu/wine"
wine = winep + "/wine"
server = winep + "/wineserver"


def controleer(voorwaarde, reden):
    if not voorwaarde:
        raise RuntimeError(reden)


def sha(p):
    with p.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def gast():
    controleer(
        {n for _, n in socket.if_nameindex()} == {"lo"}
        and Path(__file__) == Path("/harnas.py")
        and os.environ.get("WINEPREFIX") == "/werk/venster",
        "De simulator is niet geïsoleerd",
    )
    xvfb = sp.Popen(
        [
            "Xvfb",
            "-displayfd",
            "1",
            "-screen",
            "0",
            "1200x960x24",
            "-nolisten",
            "tcp",
            "-noreset",
        ],
        stdout=sp.PIPE,
        stderr=sp.DEVNULL,
    )
    try:
        num = xvfb.stdout.readline().strip()
        controleer(num.isdigit(), "Geen eigen X-scherm")
        os.environ["DISPLAY"] = ":" + num.decode()
        print("Afzonderlijk scherm beschikbaar", flush=True)

        def voer(*args):
            sp.run([wine, *args], stdin=sp.DEVNULL, check=True, timeout=60)

        for ix, platform in (("x86_64", "system32"), ("i686", "syswow64")):
            locatie = Path("/werk/venster/drive_c/windows") / platform
            locatie.mkdir(parents=True)
            shutil.copyfile(
                Path("/usr") / (ix + "-w64-mingw32/lib/zlib1.dll"),
                locatie / "zlib1.dll",
            )
        versie = sp.check_output([wine, "--version"], timeout=10, text=True).strip()
        controleer(versie.startswith("wine-10.0"), "Onverwachte Wine-versie")
        Path("versie").write_text(versie)
        print(versie, flush=True)
        voer("wineboot", "-i")
        voer("msiexec.exe", "/i", r"Z:\werk\MediaProef.msi", "/qn")
        dest = Path(
            "/werk/venster/drive_c/users/proef/AppData/Local/Leon/MediaProef/MediaProef.exe"
        )
        controleer(
            dest.is_file() and sha(dest) == sha(Path("MediaProef.exe")),
            "De geïnstalleerde EXE wijkt af",
        )
        print(
            "F134 PASS MSI per gebruiker installeren in Wine en de hash van de geïnstalleerde EXE controleren",
            flush=True,
        )
        Path("windows").mkdir()
        sp.run(
            ["node", "/bron/mediaproef.mjs", "--wine-proef"], check=True, timeout=100
        )
        controleer(
            sha(dest) == sha(Path("MediaProef.exe")),
            "De EXE is tijdens het gebruik gewijzigd",
        )
        print(
            "F135 PASS De geïnstalleerde Windows-proef via Playwright gebruiken, herstarten en de tussenstand hervatten",
            flush=True,
        )
        voer("msiexec.exe", "/x", r"Z:\werk\MediaProef.msi", "/qn")
        controleer(not dest.exists(), "Het geïnstalleerde bestand staat er nog")
        print(
            "F136 PASS Het MSI-pakket verwijderen en bevestigen dat het programma weg is",
            flush=True,
        )
    finally:
        sp.run([server, "-k"], check=False, timeout=8)
        xvfb.terminate()
        xvfb.wait(7)


def bouw(bron, plek, project):
    env = {**os.environ, "LD_LIBRARY_PATH": str(bron / "lib/x86_64-linux-gnu")}

    def voer(naam, *args):
        return sp.check_output(
            [bron / "bin" / naam, *args], text=True, timeout=60, env=env, cwd=plek
        )

    bestand = "MediaProef.msi"
    voer("wixl", "-a", "x64", "-o", bestand, project / "MediaProef.wxs")
    controleer(
        "x64" in voer("msiinfo", "suminfo", bestand), "MSI-architectuur wijkt af"
    )
    controleer(
        voer("msiextract", "-l", bestand).splitlines()
        == ["Leon/MediaProef/MediaProef.exe"],
        "Onverwachte inhoud van installatiepakket",
    )
    controleer(
        "ALLUSERS" not in voer("msiinfo", "export", bestand, "Property")
        and "LocalAppDataFolder" in voer("msiinfo", "export", bestand, "Directory"),
        "Installatie buiten het gebruikersprofiel",
    )
    for tabel in (
        "CustomAction",
        "ServiceInstall",
        "ServiceControl",
        "Registry",
        "Binary",
    ):
        controleer(
            len(voer("msiinfo", "export", bestand, tabel).splitlines()) == 3,
            "Extra installatiehandeling in " + tabel,
        )
    controleer(
        0 < (plek / bestand).stat().st_size <= 16 << 20, "Onverwachte pakketlengte"
    )
    print(
        "Alleen de EXE in het x64-pakket. Geen eigen acties, diensten of registeraanpassingen.",
        flush=True,
    )
    return sha(plek / bestand)


def host():
    k = Path(os.environ["KETEN"]).resolve()
    project = Path("templates/windows/installatie").resolve()
    if os.environ.get("LDS_CHROMIUM"):
        chromium = Path(os.environ["LDS_CHROMIUM"]).resolve()
    else:
        versies = json.loads(
            Path("node_modules/playwright-core/browsers.json").read_bytes()
        )["browsers"]
        rev = next(
            i["revision"] for i in versies if i["name"] == "chromium-headless-shell"
        )
        chromium = (
            k
            / f"cache/browsers/chromium_headless_shell-{rev}/chrome-headless-shell-linux64/chrome-headless-shell"
        )
    controleer(chromium.is_file(), "Geen Chromium voor de vensterproef")
    out = k / "logs/vensters"
    out.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=k / "tmp", prefix="venster-") as name:
        root = Path(name)
        bron = root / "gereedschap/usr"
        plek = root / "werk"
        plek.mkdir()
        sp.run(
            [sys.executable, project / "pakketten.py", "--uitpakken", bron.parent],
            check=True,
        )
        program = k / "windows/MediaProef.exe"
        exe = sha(program)
        shutil.copyfile(program, plek / program.name)
        msi = bouw(bron, plek, project)
        (plek / "hosts").write_text(socket.gethostbyname("localhost") + " localhost\n")
        (plek / "passwd").write_text(
            f"proef:x:{os.getuid()}:{os.getgid()}::/werk:/bin/false\n"
        )
        (plek / "group").write_text(f"proef:x:{os.getgid()}:\n")
        (plek / "cache").mkdir()
        (plek / "runtime").mkdir(mode=0o700)
        (plek / "cache/.X11-unix").mkdir()
        for ix, platform in (("x86_64", "x86_64"), ("i686", "i386")):
            locatie = (
                plek / "vereist/lib/x86_64-linux-gnu/wine" / (platform + "-windows")
            )
            locatie.mkdir(parents=True)
            shutil.copyfile(
                bron / (ix + "-w64-mingw32/lib/zlib1.dll"), locatie / "zlib1.dll"
            )
        cmd = [
            "bwrap",
            "--unshare-all",
            "--die-with-parent",
            "--new-session",
            "--clearenv",
            "--overlay-src",
            "/usr",
            "--overlay-src",
            bron,
            "--overlay-src",
            plek / "vereist",
            "--ro-overlay",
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
            "--ro-bind",
            "/etc/ld.so.cache",
            "/etc/ld.so.cache",
            "--ro-bind",
            "/etc/fonts",
            "/etc/fonts",
            "--dev",
            "/dev",
            "--proc",
            "/proc",
            "--ro-bind",
            Path(__file__).resolve(),
            "/harnas.py",
            "--bind",
            plek,
            "/werk",
            "--symlink",
            "/werk/cache",
            "/tmp",
            "--chdir",
            "/werk",
            "--bind",
            plek / "runtime",
            "/run/user/" + str(os.getuid()),
        ]
        cmd.extend(
            [
                "--ro-bind",
                chromium.parent,
                "/browser",
                "--ro-bind",
                Path("node_modules").resolve(),
                "/bron/node_modules",
                "--ro-bind",
                Path("tests/e2e/mediaproef.mjs").resolve(),
                "/bron/mediaproef.mjs",
                "--setenv",
                "LDS_CHROMIUM",
                "/browser/" + chromium.name,
                "--setenv",
                "KETEN",
                "/werk",
            ]
        )
        for f in ["hosts", "passwd", "group"]:
            cmd.extend(["--ro-bind", plek / f, "/etc/" + f])
        for n, v in {
            "PATH": "/usr/bin:/bin:" + winep,
            "HOME": "/werk",
            "TMPDIR": "/werk/cache",
            "XDG_RUNTIME_DIR": "/run/user/" + str(os.getuid()),
            "LANG": "C.UTF-8",
            "WINEPREFIX": "/werk/venster",
            "WINEDLLOVERRIDES": "winemenubuilder.exe,mscoree,mshtml=",
            "WINEDEBUG": "-all",
            "GOMAXPROCS": "2",
        }.items():
            cmd.extend(["--setenv", n, v])
        sp.run(
            [*cmd, "python3", "-I", "-B", "/harnas.py", "gast"], check=True, timeout=150
        )
        record = json.loads((plek / "windows/functies.json").read_bytes())
        controleer(
            [s["id"] for s in record["stappen"]] == ["F66", "F67", "F68", "F69"]
            and record["exe_sha256"] == exe == sha(program)
            and sha(plek / "MediaProef.msi") == msi,
            "De geïnstalleerde bestanden wijken af van de meting",
        )
        for f in (
            "01-proefcontrole.png",
            "02-tussenstand.png",
            "03-hervatten.png",
            "functies.json",
        ):
            shutil.copyfile(plek / "windows" / f, out / f)
        (plek / "MediaProef.msi").replace(k / "windows/MediaProef.msi")
        resultaat = dict(
            schema="lds.wine/v1",
            versie=(plek / "versie").read_text(),
            exe_sha256=exe,
            msi_sha256=msi,
            geinstalleerd=True,
            bediend=True,
            verwijderd=True,
            niet_gecontroleerd=[
                "Native Windows",
                "Standaardbrowser via het besturingssysteem",
                "Certificaat voor Windows",
            ],
        )
        (out / "meting.json").write_text(
            json.dumps(resultaat, indent=2, ensure_ascii=False) + "\n"
        )
    print(
        "Installatie, twee starts, vier mediacontroles en verwijdering in Wine bevestigd"
    )


if __name__ == "__main__":
    if sys.argv[1:] == ["gast"]:
        gast()
    elif not sys.argv[1:]:
        host()
    else:
        raise SystemExit("Onbekende keuze")
