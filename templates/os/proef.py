#!/usr/bin/env python3
"""Start de eigen virtuele tv zonder netwerksysteem of echte schijven."""

import contextlib
import json
import os
from pathlib import Path
import shutil
import subprocess as sp
import tempfile
import time


class TV:
    def __init__(self, keten, work, stderr):
        virt = keten / "tools/virt/usr"
        self.root = keten / "os"
        self.serial = work / "serieel.log"
        share = work / "bios"
        share.mkdir()
        for folder in ("qemu", "seabios"):
            for p in (virt / "share" / folder).iterdir():
                if p.is_file() and not (share / p.name).exists():
                    (share / p.name).symlink_to(p)
        firmware = virt / "share/OVMF"
        nvram = work / "vars.fd"
        shutil.copy(firmware / "OVMF_VARS_4M.fd", nvram)
        lib = virt / "lib/x86_64-linux-gnu"
        env = {
            "LD_LIBRARY_PATH": str(lib),
            "QEMU_MODULE_DIR": str(lib / "qemu"),
            "HOME": str(work),
            "TMPDIR": str(keten / "tmp"),
            "PATH": "/usr/bin:/bin",
        }
        self.env = env
        cmd = [
            virt / "bin/qemu-system-x86_64",
            "-L",
            share,
            "-machine",
            "q35,accel=tcg",
            "-smp",
            "1",
            "-smbios",
            "type=1,product=LDS-LAB",
            "-cpu",
            "max",
            "-m",
            "512M",
            "-display",
            "none",
            "-device",
            "VGA,vgamem_mb=64,xres=1920,yres=1080",
            "-nic",
            "none",
            "-no-user-config",
            "-nodefaults",
            "-sandbox",
            "on,obsolete=deny,elevateprivileges=deny,spawn=deny,resourcecontrol=deny",
            "-drive",
            f"if=pflash,unit=0,format=raw,readonly=on,file={firmware / 'OVMF_CODE_4M.fd'}",
            "-drive",
            f"if=pflash,unit=1,format=raw,file={nvram}",
            "-drive",
            f"file={self.root / 'house-tv-lab.iso'},format=raw,if=ide,media=cdrom,readonly=on",
            "-boot",
            "order=d",
            "-serial",
            f"file:{self.serial}",
            "-qmp",
            "stdio",
        ]
        self.process = sp.Popen(
            cmd, cwd=work, env=env, stdin=sp.PIPE, stdout=sp.PIPE, stderr=stderr, text=True
        )
        try:
            if "QMP" not in json.loads(self.process.stdout.readline()):
                raise RuntimeError("Geen QMP-begroeting")
            self.request("qmp_capabilities")
        except BaseException:
            self.stop()
            raise

    def request(self, command, **args):
        p = self.process
        p.stdin.write(json.dumps({"execute": command, "arguments": args}) + "\n")
        p.stdin.flush()
        while True:
            msg = json.loads(p.stdout.readline())
            if "return" in msg:
                return msg["return"]
            if "error" in msg:
                raise RuntimeError(msg["error"]["class"])

    def wait(self, mark, timeout=70, start=0):
        end = time.monotonic() + timeout
        while self.process.poll() is None and time.monotonic() < end:
            if self.serial.exists():
                b = self.serial.read_bytes()
                if mark.encode() in b[start:]:
                    print("Waargenomen", mark, flush=True)
                    return len(b)
            time.sleep(0.15)
        raise TimeoutError("Geen bevestiging van " + mark)

    def key(self, name):
        if name not in ("b", "a", "left", "right", "ret", "esc", "q"):
            raise ValueError("Toets geweigerd")
        self.request("send-key", keys=[{"type": "qcode", "data": name}], **{"hold-time": 90})
        time.sleep(0.15)

    def screenshot(self, name):
        path = self.root / (name + ".png")
        for _ in range(12):
            self.request("screendump", filename=str(path), format="png")
            data = path.read_bytes()
            if len(data) > 25000:
                break
            time.sleep(0.15)
        if not data.startswith(b"\x89PNG") or len(data) < 25000:
            raise RuntimeError("Onleesbaar testbeeld")
        return data

    def stop(self):
        if self.process.poll() is None:
            self.process.terminate()
            try:
                self.process.wait(timeout=7)
            except sp.TimeoutExpired:
                self.process.kill()
                self.process.wait()


@contextlib.contextmanager
def session():
    keten = Path(os.environ["KETEN"])
    with tempfile.TemporaryDirectory(dir=keten / "tmp", prefix="tv-") as work:
        with (keten / "os/qemu.log").open("w") as log:
            tv = TV(keten, Path(work), log)
            try:
                yield tv
            finally:
                tv.stop()
                if tv.serial.exists():
                    shutil.copy(tv.serial, keten / "os/serieel.log")


def main():
    with session() as tv:
        tv.wait("LDS-KIES")
        tv.key("b")
        tv.wait("LDS-TV START B")
        n = tv.wait("LDS-TV TERUGVAL naar A")
        tv.wait("LDS-TV START A", start=n)
        tv.wait("LDS-TV INVOER", timeout=14)
        n = tv.wait("SLOT=A FOCUS=0 OPEN=false")
        first = tv.screenshot("01-start")
        tv.key("right")
        n = tv.wait("FOCUS=1 OPEN=false", start=n)
        second = tv.screenshot("02-focus")
        if first == second:
            raise AssertionError("Geen visuele focuswijziging")
        tv.key("ret")
        n = tv.wait("FOCUS=1 OPEN=true", start=n)
        tv.screenshot("03-open")
        tv.key("esc")
        n = tv.wait("FOCUS=1 OPEN=false", start=n)
        tv.key("left")
        tv.wait("FOCUS=0 OPEN=false", start=n)
        if tv.screenshot("04-herstel") != first:
            raise AssertionError("Het oorspronkelijke beeld keert niet terug")
        tv.key("q")
        assert tv.process.wait(timeout=15) == 0
        print("Virtuele UEFI-start, terugval, focus en afsluiting gecontroleerd")


if __name__ == "__main__":
    main()
