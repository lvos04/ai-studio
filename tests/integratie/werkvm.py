#!/usr/bin/env python3
"""Boot een schijfloze Linux-gast en verbind één TLS-stroom met uitsluitend het eigen lab."""

import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import signal
import socket
import subprocess as sp
import sys
import tempfile
import threading
import time
from urllib.parse import urlparse


def digest(path):
    with Path(path).open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def initramfs(work, source, executable, grens=None):
    tree = work / "inhoud"
    tree.mkdir()
    tree.chmod(0o755)
    for name in ("etc", "sys", "dev", "proc"):
        (tree / name).mkdir()
        (tree / name).chmod(0o755)
    if grens is None:
        for name in ("lds-worker", "tls.crt", "doel"):
            shutil.copyfile(source / name, tree / name)
            (tree / name).chmod(0o555 if name == "lds-worker" else 0o444)
        (tree / "sha256").write_text(digest(source / "lds-worker"))
    else:
        assert len(grens) == 8
        (tree / "grens").write_bytes(grens)
        (tree / "grens").chmod(0o444)
    shutil.copyfile(executable, tree / "init")
    (tree / "init").chmod(0o500 if grens is None else 0o555)
    paths = [b"."] + [
        str(p.relative_to(tree)).encode() for p in sorted(tree.rglob("*"))
    ]
    dest = work / "proef.cpio"
    with dest.open("wb") as target:
        sp.run(
            [
                "cpio",
                "--null",
                "-o",
                "--quiet",
                "--format=newc",
                "--owner=0:0",
                "--reproducible",
            ],
            cwd=tree,
            input=b"\0".join(paths) + b"\0",
            stdout=target,
            check=True,
        )
    return dest


def transport(proc, port, code):
    # De gast kan geen doel opgeven. Alleen deze ene TLS-verbinding mag door de pijp.
    greet = bytearray()
    while len(greet) < 7:
        data = proc.stdout.read(7 - len(greet))
        if not data:
            return
        greet.extend(data)
    if greet != b"LDS-V1\n":
        return
    with socket.create_connection(("localhost", port), timeout=4) as link:
        link.settimeout(70)
        proc.stdin.write(code)

        def terug():
            try:
                while data := link.recv(16384):
                    view = memoryview(data)
                    while view:
                        view = view[proc.stdin.write(view) :]
            except (OSError, ValueError):
                return

        back = threading.Thread(target=terug, daemon=True)
        back.start()
        try:
            while data := proc.stdout.read(16384):
                link.sendall(data)
        except (OSError, ValueError):
            return


def proef(work, k, code=None, port=None, *, grens=None):
    virt = k / "tools/virt/usr"
    lib = virt / "lib/x86_64-linux-gnu"
    initrd = initramfs(work, Path.cwd(), k / "bin/lds-gast", grens)
    kernel = virt.parent / "boot/vmlinuz-7.0.0-48-generic"
    assert (
        digest(kernel)
        == "af669224fdf6b40354f2d54ffa6f50bb56d2464aa73ae012b550e0b80c1fd4d3"
    )
    share = work / "bios"
    share.mkdir()
    for folder in ("qemu", "seabios"):
        for p in (virt / "share" / folder).iterdir():
            if p.is_file() and not (share / p.name).exists():
                (share / p.name).symlink_to(p)
    serial = work / "toestand"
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
        "q35,accel=tcg",
        "-smp",
        "1",
        "-cpu",
        "max",
        "-m",
        "512M",
        "-nic",
        "none",
        "-smbios",
        "type=1,product=LDS-WORKER-LAB",
        "-sandbox",
        "on,obsolete=deny,elevateprivileges=deny,spawn=deny,resourcecontrol=deny",
        "-kernel",
        kernel,
        "-initrd",
        initrd,
        "-append",
        "console=ttyS0,115200n8 quiet panic=1 rdinit=/init -- LDS-WORKER-LAB",
        "-serial",
        "file:" + str(serial),
        "-device",
        "virtio-serial-pci,id=werk",
        "-chardev",
        "stdio,id=lds,signal=off",
        "-device",
        "virtserialport,chardev=lds,name=lab.lds.studio",
    ]
    if grens is not None:
        # Geen kanaal naar de host tijdens deze afzonderlijke negatieve proef.
        cmd = cmd[: cmd.index("-device")]
    env = {
        "PATH": "/usr/bin:/bin",
        "HOME": str(work),
        "TMPDIR": str(work),
        "LD_LIBRARY_PATH": str(lib),
        "QEMU_MODULE_DIR": str(lib / "qemu"),
    }
    begin = time.monotonic()
    with (work / "fout").open("wb") as fout:
        proc = sp.Popen(
            cmd,
            cwd=work,
            env=env,
            stdin=sp.PIPE,
            stdout=sp.PIPE,
            stderr=fout,
            bufsize=0,
        )
        try:
            if grens is None:
                tunnel = threading.Thread(
                    target=transport, args=(proc, port, code), daemon=True
                )
                tunnel.start()
            ret = proc.wait(190)
        finally:
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(8)
                except sp.TimeoutExpired:
                    proc.kill()
                    proc.wait()
    duur = round(time.monotonic() - begin, 2)
    raw = serial.read_text(errors="replace") if serial.exists() else ""
    status = re.findall(r"^LDS ([A-Za-z0-9_]+)", raw, re.MULTILINE)
    ok = [
        "GAST_GESTART",
        "ALLEEN_LOOPBACK",
        "ZELFDE_PROGRAMMA",
        "GEBRUIKER_16323",
        "VERBONDEN",
        "IDENTITEIT_0600",
        "BOUW_EN_VERIFICATIE",
        "VIJF_LEESOPDRACHTEN",
        "INGETROKKEN",
        "PROEF_AFGEROND",
    ]
    if grens is not None:
        ok = [
            "GAST_GESTART",
            "ALLEEN_LOOPBACK",
            "GEBRUIKER_16323",
            "EIGEN_LUS_BEREIKBAAR",
            "BEHEER_EN_LAN_ZONDER_ROUTE",
            "PROEF_AFGEROND",
        ]
    if ret != 0 or sorted(status) != sorted(ok):
        print(
            f"VM-code {ret}, gaststappen {status}, kernfout {'Kernel panic' in raw}",
            file=sys.stderr,
        )
        if os.environ.get("LDS_VM_DIAGNOSE") == "1":
            shutil.copyfile(work / "fout", k / "logs/werkvm-fout")
            if serial.exists():
                shutil.copyfile(serial, k / "logs/werkvm-gast")
        raise SystemExit(1)
    report = {
        "schema": "lds.werkvm/v1",
        "kernel": kernel.name,
        "kernel_sha256": digest(kernel),
        "isolatie": "TCG, geen netwerkkaart of schijf",
        "geheugen_mib": 512,
        "cpu": 1,
        "duur_seconden": duur,
        "stappen": status,
        "exitcode": ret,
    }
    if grens is not None:
        report["schema"] = "lds.grens/v1"
        (k / "logs/grenzen.json").write_text(json.dumps(report, indent=2) + "\n")
        return
    report["worker_sha256"] = digest(Path("lds-worker"))
    (k / "logs/werkvm/meting.json").write_text(json.dumps(report, indent=2))
    print(
        "Bouw en verificatie door gekoppelde virtuele worker bevestigd", file=sys.stderr
    )


def main():
    os.umask(0o077)
    if not __debug__ or os.environ.get("LDS_LAB") != "1" or os.getuid() == 0:
        raise SystemExit("Alleen beschikbaar voor de lokale proef")
    k = Path(os.environ["KETEN"]).resolve()
    root = Path(os.environ["LDS_TEST_ROOT"]).resolve()
    assert (
        root.parent == k / "tmp"
        and root.name.startswith("lab-")
        and Path.cwd() == root / "ci"
    )
    assert digest("tls.crt") == digest(root / "studio/tls.crt")
    assert digest("lds-worker") == digest(
        Path(__file__).resolve().parents[2] / "internal/workerkit/runtime/lds-worker"
    )
    origin, role, ident = Path("doel").read_text().splitlines()
    assert (
        re.fullmatch(r"https://localhost:[0-9]{1,5}", origin)
        and origin == os.environ["LDS_ORIGIN"]
    )
    assert role == "ci" and re.fullmatch("[a-f0-9]{24}", ident)
    code = sys.stdin.buffer.readline(64)
    assert re.fullmatch(rb"[A-Za-z0-9_-]{43}\n", code)
    with tempfile.TemporaryDirectory(dir=k / "tmp") as d:
        proef(Path(d), k, code, urlparse(origin).port)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))
    main()
