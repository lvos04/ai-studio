#!/usr/bin/env python3
"""Herstel een lokale testkopie in een afzonderlijk, leeg Linux-systeem."""

import gzip
import io
import json
import os
from pathlib import Path, PurePosixPath
import re
import secrets
import shutil
import stat
import struct
import subprocess as sp
import tarfile
import tempfile
import threading
import time

from werkvm import digest


def bestand(out, nummer, naam, modus, bron, grootte, uid=0, gid=0):
    # newc is het initramfs-formaat van de Linux-kernel. Niets uit de export
    # wordt in het bestandssysteem van de host uitgepakt.
    pad = naam.encode() + b"\0"
    velden = (nummer, modus, uid, gid, 1, 0, grootte, 0, 0, 0, 0, len(pad), 0)
    kop = b"070701" + b"".join(f"{n:08x}".encode() for n in velden) + pad
    out.write(kop + b"\0" * (-len(kop) % 4))
    if grootte:
        shutil.copyfileobj(bron, out, length=512 * 1024)
        out.write(b"\0" * (-grootte % 4))


def inpakken(export, init, doel):
    gezien = set()
    with (
        tarfile.open(export) as inp,
        gzip.GzipFile(doel, mode="xb", compresslevel=1, mtime=0) as out,
    ):
        totaal = 0
        for obj in inp:
            totaal += inp.getmember(obj.linkname).size if obj.islnk() else obj.size
            if totaal > 800 << 20:
                raise ValueError("Het systeem is te groot voor de begrensde proefgast")
            naam = obj.name
            pad = PurePosixPath(naam)
            assert (
                naam not in gezien
                and not pad.is_absolute()
                and ".." not in pad.parts
                and pad.as_posix() == naam
            )
            if naam in (
                ".dockerenv",
                "etc/hosts",
                "etc/resolv.conf",
                "etc/hostname",
            ) or naam.startswith("dev/"):
                continue
            if naam.startswith("data/") or naam == "init":
                raise ValueError("De lege programmaversie bevat onverwachte inhoud")
            gezien.add(naam)
            modus = obj.mode & 0o1777
            if obj.isdir():
                bestand(
                    out,
                    len(gezien),
                    naam,
                    modus | stat.S_IFDIR,
                    None,
                    0,
                    obj.uid,
                    obj.gid,
                )
            elif obj.issym():
                b = obj.linkname.encode()
                bestand(
                    out, len(gezien), naam, stat.S_IFLNK | 0o777, io.BytesIO(b), len(b)
                )
            elif obj.isfile() or obj.islnk():
                # Een hardlink krijgt een gewone kopie van het doel uit ditzelfde archief.
                origineel = inp.getmember(obj.linkname) if obj.islnk() else obj
                assert origineel.isfile()
                with inp.extractfile(origineel) as data:
                    bestand(
                        out,
                        len(gezien),
                        naam,
                        stat.S_IFREG | modus,
                        data,
                        origineel.size,
                        obj.uid,
                        obj.gid,
                    )
            else:
                raise ValueError("Bijzonder bestand in de programma-export")
        for mapnaam in ("dev", "proc", "sys", "data", "run", "root"):
            if mapnaam not in gezien:
                gezien.add(mapnaam)
                bestand(out, len(gezien), mapnaam, stat.S_IFDIR | 0o755, None, 0)
        assert {
            "usr/local/bin/lds-kluis",
            "usr/local/bin/lds-studio",
            "usr/local/lib/lds/beperk.sh",
        } <= gezien
        with init.open("rb") as file:
            bestand(
                out,
                len(gezien) + 1,
                "init",
                stat.S_IFREG | 0o500,
                file,
                init.stat().st_size,
            )
        bestand(out, 0, "TRAILER!!!", 0, None, 0)


def lege_bron(tag, werk):
    assert re.fullmatch(r"lds-[a-z0-9._-]+:[a-zA-Z0-9._-]+", tag)
    naam = "lds-herstelgast-" + secrets.token_hex(7)
    cmd = [
        "docker",
        "create",
        "--pull=never",
        "--network=none",
        "--name",
        naam,
        "--label",
        "lds.eigenaar=" + naam,
        "--read-only",
        "--cap-drop=ALL",
        "--user",
        "16323:16323",
        tag,
    ]
    cid = sp.check_output(cmd, text=True).strip()
    try:
        assert re.fullmatch(r"[a-f0-9]{64}", cid)
        tar = werk / "systeem.tar"
        with tar.open("xb") as file:
            sp.run(["docker", "export", cid], stdout=file, check=True, timeout=90)
    finally:
        sp.run(["docker", "rm", "-v", cid], stdout=sp.DEVNULL, check=True)
    return tar


def virtueel(keten, werk, initrd, verwachting, kopie, *, weigeren=False):
    virt = keten / "tools/virt/usr"
    lib = virt / "lib/x86_64-linux-gnu"
    kernel = virt.parent / "boot/vmlinuz-7.0.0-48-generic"
    hash_kernel = digest(kernel)
    assert (
        hash_kernel
        == "af669224fdf6b40354f2d54ffa6f50bb56d2464aa73ae012b550e0b80c1fd4d3"
    )
    share = werk / "bios"
    share.mkdir()
    for folder in ("qemu", "seabios"):
        for p in (virt / "share" / folder).iterdir():
            if p.is_file() and not (share / p.name).exists():
                (share / p.name).symlink_to(p)
    serial = werk / "toestand"
    versneld = os.access("/dev/kvm", os.R_OK | os.W_OK)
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
        "1",
        "-cpu",
        "host" if versneld else "max",
        "-m",
        "3072M",
        "-nic",
        "none",
        "-smbios",
        "type=1,product=LDS-HERSTEL-LAB",
        "-sandbox",
        "on,obsolete=deny,elevateprivileges=deny,spawn=deny,resourcecontrol=deny",
        "-kernel",
        kernel,
        "-initrd",
        initrd,
        "-append",
        # Alleen de programmaboom in ramfs. De gegevensmap
        # heeft binnen de begrensde VM een eigen tmpfs met een harde limiet.
        "console=ttyS0,115200n8 quiet rootfstype=ramfs panic=1 rdinit=/init -- LDS-HERSTEL-LAB",
        "-serial",
        "file:" + str(serial),
        "-device",
        "virtio-serial-pci,id=werk",
        "-chardev",
        "stdio,id=lds,signal=off",
        "-device",
        "virtserialport,chardev=lds,name=lab.lds.kopie",
    ]
    env = {
        "PATH": "/usr/bin:/bin",
        "HOME": str(werk),
        "TMPDIR": str(werk),
        "LD_LIBRARY_PATH": str(lib),
        "QEMU_MODULE_DIR": str(lib / "qemu"),
    }
    begin = time.monotonic()
    overdracht = []

    def zend():
        try:
            if proc.stdout.readline(32) != b"LDS-HERSTEL-V1\n":
                return
            data = json.dumps({**verwachting, "length": len(kopie)}).encode()
            proc.stdin.write(struct.pack(">I", len(data)) + data)
            proc.stdin.write(kopie)
            proc.stdin.flush()
            overdracht.append(True)
        except (BrokenPipeError, OSError, ValueError):
            return

    with (werk / "fout").open("xb") as fout:
        proc = sp.Popen(
            cmd, cwd=werk, env=env, stdin=sp.PIPE, stdout=sp.PIPE, stderr=fout
        )
        try:
            kanaal = threading.Thread(target=zend, daemon=True)
            kanaal.start()
            ret = proc.wait(340)
        finally:
            if proc.poll() is None:
                proc.terminate()
                proc.wait(12)
            kanaal.join(2)
            proc.stdin.close()
            proc.stdout.close()
    regels = re.findall(
        r"^LDS ([A-Z_]+)\s*$",
        serial.read_text(errors="replace") if serial.exists() else "",
        re.M,
    )
    verwacht = [
        "HERSTEL_GAST",
        "LEGE_OPSLAG",
        "KOPIE_ONTVANGEN",
        "KLUIS_HERSTELD",
        "BEHEERLAAG_GESTART",
        "HTTPS_ACTIEF",
        "SESSIE_VERVALLEN",
        "WERKERS_INGETROKKEN",
        "GIT_BEVESTIGD",
        "DRIE_HASHES_GELIJK",
        "HERSTEL_AFGEROND",
    ]
    if weigeren:
        verwacht = verwacht[:3] + ["FOUT_KLUIS"]
    if regels != verwacht or ret != 0 or not overdracht:
        print(
            "Laatste gastcontrole",
            regels or ["geen"],
            "· procescode",
            ret,
            flush=True,
        )
        raise ValueError("Virtueel herstel niet volledig bevestigd")
    return {
        "schema": "lds.herstelvm/v1",
        "kernel": kernel.name,
        "kernel_sha256": hash_kernel,
        "versnelling": "KVM" if versneld else "TCG",
        "cpu": 1,
        "geheugen_mib": 3072,
        "netwerk": "alleen lo",
        "gegevens": "nieuwe lege tmpfs",
        "duur_seconden": round(time.monotonic() - begin, 2),
        "stappen": regels,
        "exitcode": ret,
    }


def voer_uit(tag, verwachting, kopie):
    if not __debug__ or os.getuid() == 0 or not os.environ.get("KETEN"):
        raise ValueError("Herstel alleen in het eigen lab")
    keten = Path(os.environ["KETEN"]).resolve()
    init = keten / "bin/lds-herstelgast"
    sp.run(
        [
            "go",
            "build",
            "-p",
            "2",
            "-trimpath",
            "-buildvcs=false",
            "-ldflags=-s -w",
            "-o",
            init,
            "./tests/herstelvm",
        ],
        env={**os.environ, "CGO_ENABLED": "0"},
        check=True,
    )
    with tempfile.TemporaryDirectory(dir=keten / "tmp", prefix="herstel-gast-") as pad:
        werk = Path(pad)
        tar = lege_bron(tag, werk)
        initrd = werk / "initrd.cpio.gz"
        inpakken(tar, init, initrd)
        print(
            "Vers Linux-systeem zonder gegevensvolume opgebouwd. Start herstelgast met één CPU.",
            flush=True,
        )
        afwijzing = werk / "afwijzing"
        afwijzing.mkdir()
        geweigerd = virtueel(
            keten, afwijzing, initrd, {}, b"ongeldige testkopie" * 4, weigeren=True
        )
        print(
            "F124 PASS Een ongeldige kopie is in een aparte gast geweigerd vóór de dienststart",
            flush=True,
        )
        meting = virtueel(keten, werk, initrd, verwachting, kopie)
        meting["negatieve_proef"] = geweigerd
    (keten / "logs/herstelvm.json").write_text(json.dumps(meting, indent=2) + "\n")
    print(
        "F122 PASS Versleutelde kopie in een nieuwe Linux-gast hersteld met een eigen kernel, lege opslag en alleen loopback",
        flush=True,
    )
    print(
        "F123 PASS Oude sessie en workers ongeldig, opnieuw aanmelden, Git en melding bevestigd en drie downloads nagerekend in de gast",
        flush=True,
    )
