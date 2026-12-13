"""Twee offline starts van de Linux-uitgave op een eigen lege virtuele schijf."""

import json
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess as sp
import sys
import time

from pakket import k, sha


# Dit programma bestaat alleen als /init binnen de proefmachine. De eigen
# systeemschijf is alleen-lezen. De gebruiker mag uitsluitend in /werk schrijven.
INIT = r"""#!/usr/bin/busybox sh
[ "$$" = 1 ] && [ "$1" = LDS-BROWSER-LAB ] || exit 1
set -eu
export PATH=/usr/bin:/bin LANG=C.UTF-8
bb=/usr/bin/busybox
$bb mount -t proc proc /proc
$bb mount -t sysfs sys /sys
[ "$($bb cat /sys/class/dmi/id/product_name)" = LDS-BROWSER-LAB ] || exit 1
[ "$($bb cat /sys/block/vda/ro)" = 1 ] && [ "$($bb cat /sys/block/vdb/ro)" = 0 ] || exit 1
[ "$2" = eerste ] || [ "$2" = tweede ] || exit 1
umask 077
$bb ip link set lo up
$bb mkdir -p /dev/shm /dev/pts
$bb mount -t devpts devpts /dev/pts
$bb mount -t tmpfs -o size=256m,mode=1777,nosuid,nodev shm /dev/shm
$bb mount -t ext4 -o nosuid,nodev /dev/vdb /werk
$bb mkdir -p /werk/tmp /werk/home /werk/logs /werk/cache
$bb chmod 700 /werk
$bb chown 16325:16325 /werk /werk/tmp /werk/home /werk/logs /werk/cache
cd /meting
export KETEN=/werk TMPDIR=/werk/tmp HOME=/werk/home LDS_CHROMIUM=/browser/chrome-headless-shell
export PYTHONPATH=/meting/scripts PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1
echo "LDS-BROWSER-V1 START $2"
resultaat=FOUT
if /usr/bin/setpriv --reuid=16325 --regid=16325 --clear-groups --no-new-privs \
  python3 tests/integratie/zipbrowser.py --alleen-lus --gast-fase "$2" \
    --zip /uitgave/Studio.zip --archief "/uitgave/Beheer en workers.tar.gz"
then
  resultaat=OK
fi
$bb sync
$bb umount /werk
echo "LDS-BROWSER-V1 $resultaat $2"
$bb poweroff -f
"""


def testbrowser():
    standaard = (
        k
        / "cache/browsers/chromium_headless_shell-1259/chrome-headless-shell-linux64/chrome-headless-shell"
    )
    chrome = Path(os.environ.get("LDS_CHROMIUM") or standaard).resolve(strict=True)
    assert (
        chrome.name == "chrome-headless-shell"
        and chrome.parent.name == "chrome-headless-shell-linux64"
    )
    assert (
        sha(chrome)
        == "62404d328d63a83b1c99116d53f3df17e51b9e7a2804edb9d7b99c829b63c06f"
    )
    return chrome


def systeem(root, virt, pakket, archief, extra):
    """Alleen openbare programma's en de eigen meetcode. Geen hostconfiguratie."""
    for naam in (
        "etc/fonts",
        "dev",
        "proc",
        "sys",
        "run",
        "werk",
        "usr/bin",
        "usr/lib64",
    ):
        (root / naam).mkdir(parents=True, exist_ok=True)
    (root / "init").write_text(INIT)
    (root / "init").chmod(0o755)
    etc = root / "etc"
    (etc / "passwd").write_text(
        "root:x:0:0::/:/bin/sh\nproef:x:16325:16325::/werk/home:/bin/bash\n"
    )
    (etc / "group").write_text("root:x:0:\nproef:x:16325:\n")
    (etc / "nsswitch.conf").write_text("passwd: files\ngroup: files\nhosts: files\n")
    (etc / "hosts").write_text(socket.gethostbyname("localhost") + " localhost\n")
    (etc / "ld.so.cache").touch()
    (etc / "fonts/fonts.conf").write_text(
        "<fontconfig><dir>/usr/share/fonts/truetype/dejavu</dir>"
        "<cachedir>/tmp/fonts</cachedir></fontconfig>\n"
    )
    gekopieerd = {}

    def plaats(bron, pad=None):
        bron = Path(bron)
        doel = root / (pad if pad else bron.relative_to("/"))
        assert doel.is_relative_to(root) and ".." not in doel.parts
        if doel.exists():
            return
        doel.parent.mkdir(parents=True, exist_ok=True)
        stat = bron.stat()
        sleutel = (stat.st_dev, stat.st_ino)
        if sleutel in gekopieerd:
            doel.hardlink_to(gekopieerd[sleutel])
        else:
            assert bron.is_file()
            shutil.copyfile(bron, doel)
            doel.chmod(0o755 if stat.st_mode & 0o111 else 0o644)
            gekopieerd[sleutel] = doel

    def boom(bron, pad=None):
        bron = Path(bron)
        basis = Path(pad) if pad else bron.relative_to("/")
        for bestand in bron.rglob("*"):
            if bestand.is_symlink() or not bestand.is_file():
                continue
            if "__pycache__" in bestand.parts or bestand.suffix == ".pyc":
                continue
            plaats(bestand, basis / bestand.relative_to(bron))

    busybox = virt / "bin/busybox"
    assert (
        sha(busybox)
        == "df12634c17fcdca839ae5dc47d7627b7558511f7645de7c99ccf097a0f28ed5b"
    )
    plaats(busybox, "usr/bin/busybox")
    python = Path("/usr/bin/python3").resolve()
    assert python.name == f"python{sys.version_info.major}.{sys.version_info.minor}"
    programma = [
        Path("/usr/bin") / naam
        for naam in (
            "bash sh env stat cat sha256sum cmp id dirname install mkdir chmod uname "
            "git git-upload-pack git-receive-pack git-upload-archive setpriv flock bwrap "
            "node python3 realpath sleep rm cut head grep sed tr basename readlink"
        ).split()
    ]
    programma.extend(
        Path("/usr/lib/git-core") / n
        for n in (
            "git-remote-http",
            "git-remote-https",
            "git-http-backend",
            "git",
            "git-receive-pack",
            "git-upload-pack",
            "git-upload-archive",
        )
    )
    pg = Path("/usr/lib/postgresql/16")
    programma.extend(pg / "bin" / n for n in ("initdb", "postgres", "pg_ctl", "psql"))
    programma.extend([python, Path("/usr/lib64/ld-linux-x86-64.so.2")])
    lib = Path("/usr/lib/x86_64-linux-gnu")
    for patroon in (
        "libnss_files.so.2",
        "libnss_dns.so.2",
        "libnssckbi.so",
        "libfreebl*.so",
        "libsoftokn3.so",
        "libnss3.so",
        "libnssutil3.so",
        "libsmime3.so",
    ):
        programma.extend(lib.glob(patroon))
    for bron in programma:
        plaats(bron)
    for bron in (
        pg / "lib",
        "/usr/share/postgresql/16",
        "/usr/share/git-core/templates",
        "/usr/share/fonts/truetype/dejavu",
        "/usr/lib/locale/C.utf8",
        "/usr/lib/" + python.name,
        lib / "gconv",
        lib / "ossl-modules",
    ):
        boom(bron)
    for zone in ("UTC", "Europe/Amsterdam"):
        plaats(Path("/usr/share/zoneinfo") / zone)
    for naam in (
        "cjs-module-lexer/lexer.js",
        "cjs-module-lexer/dist/lexer.js",
        "acorn/dist/acorn.js",
        "acorn-walk/dist/walk.js",
        "undici/undici-fetch.js",
        "minimatch/dist/cjs/index.bundle.js",
    ):
        plaats(Path("/usr/share/nodejs") / naam)
    chrome = testbrowser()
    boom(chrome.parent, "browser")
    # Alleen ldd op programma's van de distributie en de geverifieerde browser.
    modules = [p for p in (pg / "lib").glob("*.so") if not p.name.startswith("llvmjit")]
    modules.extend((Path("/usr/lib") / python.name / "lib-dynload").glob("*.so"))
    bibliotheken = sp.check_output(
        ["/usr/bin/ldd", *programma, *modules, chrome],
        env={"PATH": "/usr/bin:/bin", "LC_ALL": "C"},
        text=True,
        timeout=30,
    )
    assert "not found" not in bibliotheken
    for pad in set(re.findall(r"(/(?:usr/)?lib\S+)\s+\(0x", bibliotheken)):
        plaats(pad, Path("usr") / pad[1:] if pad.startswith("/lib") else None)
    for naam in ("playwright", "playwright-core", "@playwright/test"):
        boom(Path("node_modules") / naam, Path("meting/node_modules") / naam)
    for bron in [
        *(
            Path("scripts") / (n + ".py")
            for n in (
                "bewijsstukken",
                "broncontrole",
                "controle",
                "forgejobouw",
                "imagebewijs",
                "pakket",
            )
        ),
        *(Path("tests/integratie") / n for n in ("zipbrowser.py", "bewaren.py")),
        *(Path("tests/e2e") / n for n in ("bereik.mjs", "bewaking.mjs", "bewaren.mjs")),
    ]:
        plaats(bron, Path("meting") / bron)
    plaats(pakket, "uitgave/Studio.zip")
    plaats(archief, "uitgave/Beheer en workers.tar.gz")
    for bron in extra:
        plaats(bron, Path("uitgave") / bron.name)
    for pad in [root, *root.rglob("*")]:
        if pad.is_dir():
            pad.chmod(0o755)
        elif pad.is_relative_to(etc):
            pad.chmod(0o644)
    for naam in ("bin", "lib", "lib64"):
        (root / naam).symlink_to("usr/" + naam)
    (root / "tmp").symlink_to("werk/tmp")


def browserproef(werk, pakket, archief, extra):
    assert os.getuid() != 0 and __debug__ and werk.resolve().is_relative_to(k / "tmp")
    werk.mkdir(mode=0o700)
    virt = k / "tools/virt/usr"
    lib = virt / "lib/x86_64-linux-gnu"
    kernel = virt.parent / "boot/vmlinuz-7.0.0-48-generic"
    assert (
        sha(kernel)
        == "af669224fdf6b40354f2d54ffa6f50bb56d2464aa73ae012b550e0b80c1fd4d3"
    )
    share = werk / "bios"
    share.mkdir()
    for folder in ("qemu", "seabios"):
        for p in (virt / "share" / folder).iterdir():
            if p.is_file() and not (share / p.name).exists():
                (share / p.name).symlink_to(p)
    root = werk / "systeem"
    systeem(root, virt, pakket, archief, extra)
    # mke2fs vult uitsluitend twee nieuwe, gewone bestanden in de eigen proefmap.
    # Geen loopdevice, hostmount, hostshare, netwerkkaart of echte schijf.
    for naam, grootte, opties in (
        ("systeem", "2304M", ["-d", root]),
        ("werk", "4096M", []),
    ):
        doel = werk / (naam + ".img")
        with doel.open("xb") as f:
            f.truncate(int(grootte[:-1]) << 20)
        sp.run(
            [
                "/usr/sbin/mke2fs",
                "-q",
                "-t",
                "ext4",
                "-m",
                "0",
                "-O",
                "^has_journal",
                *opties,
                doel,
            ],
            timeout=70,
            check=True,
        )
    shutil.rmtree(root)
    versneld = os.access("/dev/kvm", os.R_OK | os.W_OK)
    env = {
        "PATH": "/usr/bin:/bin",
        "HOME": str(werk),
        "TMPDIR": str(werk),
        "LD_LIBRARY_PATH": str(lib),
        "QEMU_MODULE_DIR": str(lib / "qemu"),
    }
    stappen = []
    for fase, codes in (("eerste", ("F213", "F214", "F215")), ("tweede", ("F216",))):
        console = werk / (fase + ".txt")
        cmd = [
            virt / "bin/qemu-system-x86_64",
            "-L",
            share,
            "-bios",
            "bios-256k.bin",
            "-no-user-config",
            "-nodefaults",
            "-display",
            "none",
            "-monitor",
            "none",
            "-no-reboot",
            "-machine",
            "q35,accel=" + ("kvm" if versneld else "tcg"),
            "-smp",
            "2",
            "-cpu",
            "host" if versneld else "max",
            "-m",
            "2816M",
            "-nic",
            "none",
            "-smbios",
            "type=1,product=LDS-BROWSER-LAB",
            "-sandbox",
            "on,obsolete=deny,elevateprivileges=deny,spawn=deny,resourcecontrol=deny",
            "-drive",
            "file=systeem.img,if=virtio,format=raw,readonly=on",
            "-drive",
            "file=werk.img,if=virtio,format=raw",
            "-kernel",
            kernel,
            "-append",
            "console=ttyS0,115200n8 quiet panic=1 root=/dev/vda rootfstype=ext4 "
            "ro init=/init -- LDS-BROWSER-LAB " + fase,
            "-serial",
            "file:" + console.name,
        ]
        begin = time.monotonic()
        sp.run(cmd, check=True, timeout=235, cwd=werk, env=env)
        regels = console.read_text(errors="replace").splitlines()
        assert regels.count("LDS-BROWSER-V1 START " + fase) == 1, (
            "De Linux-gast startte niet"
        )
        for code in codes:
            assert sum(r.startswith(code + " PASS ") for r in regels) == 1, (
                f"De Linux-gast miste {code} in de {fase} sessie"
            )
        assert regels.count("LDS-BROWSER-V1 OK " + fase) == 1, (
            "Gast niet schoon afgesloten"
        )
        if fase == "tweede":
            assert "Nieuwe kernelstart en dezelfde werkplaats bevestigd" in regels
        [gemeten] = [
            json.loads(r.removeprefix("LDS-METING "))
            for r in regels
            if r.startswith("LDS-METING ")
        ]
        assert set(gemeten) == {"kernelstart_sha256", "uitgave"}
        assert re.fullmatch(r"[a-f0-9]{64}", gemeten["kernelstart_sha256"])
        data = gemeten["uitgave"]
        assert set(data) == {"commit", "zip", "bewijs", "sbom", "bytes"}
        assert re.fullmatch(r"[a-f0-9]{40}", data["commit"])
        assert all(
            re.fullmatch(r"[a-f0-9]{64}", data[n]) for n in ("zip", "bewijs", "sbom")
        )
        assert isinstance(data["bytes"], int) and data["bytes"] > 0
        stappen.append(
            {
                **gemeten,
                "start": fase,
                "controles": codes,
                "seconden": round(time.monotonic() - begin, 2),
            }
        )
        print("Offline Linux-gast", fase, "sessie afgesloten", flush=True)
    assert stappen[0]["kernelstart_sha256"] != stappen[1]["kernelstart_sha256"]
    assert stappen[0]["uitgave"] == stappen[1]["uitgave"]
    verslag = {
        "schema": "lds.browsergast/v1",
        "kernel_sha256": sha(kernel),
        "omgeving": "kvm" if versneld else "tcg",
        "netwerkkaarten": 0,
        "werk_mib": 4096,
        "browserbestanden": {p.name: sha(p) for p in extra},
        "starts": stappen,
    }
    doel = k / "logs/browsergast"
    doel.mkdir(exist_ok=True)
    (doel / "meting.json").write_text(json.dumps(verslag, indent=2) + "\n")
