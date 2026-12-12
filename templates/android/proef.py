#!/usr/bin/env python3
"""Afzonderlijke Android-emulator met eigen loopback, procesruimte en lege gebruikersmap."""
from pathlib import Path
import hashlib
import contextlib
import json
import os
import re
import shutil
import signal
import socket
import subprocess as sp
import sys
import tempfile
import time
from xml.etree import ElementTree

pakket = "local.lds.proef"
adres = "emulator-5554"
spoor = Path("/proef")
avd = """AvdId=LDS
PlayStore.enabled=false
abi.type=x86_64
avd.ini.displayname=LDS
avd.ini.encoding=UTF-8
disk.dataPartition.size=2048M
hw.accelerometer=no
hw.audioInput=no
hw.camera.back=none
hw.camera.front=none
hw.cpu.arch=x86_64
hw.cpu.ncore=2
hw.dPad=no
hw.gps=no
hw.gpu.enabled=yes
hw.gpu.mode=swiftshader
hw.keyboard=yes
hw.lcd.density=240
hw.lcd.height=960
hw.lcd.width=540
hw.ramSize=2048
hw.sdCard=no
image.sysdir.1=system-images/android-35/google_apis/x86_64/
runtime.network.latency=none
runtime.network.speed=full
showDeviceFrame=no
skin.dynamic=yes
skin.name=540x960
skin.path=_no_skin
tag.display=Google APIs
tag.id=google_apis
vm.heapSize=256
"""


def stuur(*cmd, timeout=30, check=True):
    r = sp.run(["adb", "-s", adres, *cmd], capture_output=True, timeout=timeout)
    if check and r.returncode:
        raise RuntimeError("Emulatoropdracht mislukt bij " + cmd[0])
    return r.stdout


def zicht(tekst, timeout=50):
    eind = time.monotonic() + timeout
    while time.monotonic() < eind:
        stuur("shell", "uiautomator", "dump", "/data/local/tmp/test.xml", timeout=45, check=False)
        inhoud = stuur("exec-out", "cat", "/data/local/tmp/test.xml", check=False)
        if b"<hierarchy" in inhoud:
            scherm = ElementTree.fromstring(inhoud)
            for n in scherm.iter("node"):
                if n.get("package") == pakket and n.get("text") == tekst:
                    return n.get("bounds")
        time.sleep(1)
    raise RuntimeError("Verwachte tekst ontbreekt in het proefscherm. Gezocht naar " + tekst)


def tik(tekst):
    x, y, rechts, onder = map(int, re.findall(r"\d+", zicht(tekst)))
    stuur("shell", "input", "tap", str((x + rechts) // 2), str((y + onder) // 2))


def scherm(naam):
    png = stuur("exec-out", "screencap", "-p")
    if not png.startswith(b"\x89PNG") or len(png) < 4000:
        raise RuntimeError("Schermopname ontbreekt")
    (spoor / naam).write_bytes(png)


def testen():
    stuur("shell", "input", "keyevent", "KEYCODE_WAKEUP")
    stuur("shell", "wm", "dismiss-keyguard", check=False)
    for instelling in ("window_animation_scale", "transition_animation_scale", "animator_duration_scale"):
        stuur("shell", "settings", "put", "global", instelling, "0")
    for v in (1, 2):
        bestand = f"/proef/proef-{v}.apk"
        status = stuur("install", "-r", bestand, timeout=130)
        if b"Success" not in status:
            raise RuntimeError("Geen bevestigde pakketinstallatie")
        stuur("shell", "am", "start", "-W", "-n", pakket + "/.MainActivity", timeout=90)
        zicht("Lokale proef  ·  0.1." + str(v), timeout=80)
        if v == 1:
            zicht("0")
            tik("Tel erbij")
            zicht("1")
            scherm("01-teller.png")
            print("F63 PASS APK geïnstalleerd, scherm gelezen en teller in de Android-emulator bediend", flush=True)
        else:
            zicht("1")
            tik("Terug naar nul")
            zicht("0")
            scherm("02-update.png")
            print("F64 PASS Update behoudt de tellerstand en de tweede knop herstelt nul", flush=True)
    if b"Success" not in stuur("uninstall", pakket, timeout=80) or pakket.encode() in stuur("shell", "pm", "list", "packages", pakket):
        raise RuntimeError("Pakket niet verwijderd")
    print("F65 PASS Verwijdering via de pakketbeheerder bevestigd", flush=True)


def gast():
    if os.environ.get("LDS_ANDROID_PROEF") != "1" or os.getcwd() != "/proef" or not (spoor / "eigen").is_file():
        raise SystemExit("Alleen de eigen emulator is toegestaan")
    virtueel = os.environ.get("LDS_VIRTUALISATIE") == "1"
    if ({n for i, n in socket.if_nameindex()} != {"lo"} or Path("/dev/bus/usb").exists()
            or Path("/dev/kvm").exists() != virtueel):
        raise SystemExit("Geen geïsoleerde emulator")
    a = spoor / ".android/avd"
    (a / "LDS.avd").mkdir(parents=True)
    (a / "LDS.avd/config.ini").write_text(avd)
    (a / "LDS.ini").write_text("avd.ini.encoding=UTF-8\npath=/proef/.android/avd/LDS.avd\ntarget=android-35\n")
    sp.run(["adb", "start-server"], capture_output=True, timeout=16, check=True)
    cmd = ["emulator", "-avd", "LDS", "-no-window", "-no-audio", "-no-boot-anim", "-no-metrics",
           "-no-snapshot", "-accel", "on" if virtueel else "off", "-gpu", "swiftshader", "-feature", "-Vulkan",
           "-memory", "2048", "-cores", "2", "-port", "5554", "-no-skin"]
    begin = time.monotonic()
    with (spoor / "uitvoer").open("wb") as log, sp.Popen(cmd, stdin=sp.DEVNULL, stdout=log, stderr=sp.STDOUT) as vm:
        try:
            vorm = "KVM" if virtueel else "software"
            print("Android 35 gestart zonder externe netwerken, USB of accounts, modus", vorm, flush=True)
            for poging in range(360):
                if vm.poll() is not None:
                    raise RuntimeError("Emulator stopte tijdens het opstarten")
                if time.monotonic() - begin > 1200:
                    raise RuntimeError("Opstartvenster van twintig minuten verstreken")
                try:
                    if stuur("get-state", timeout=4, check=False).strip() == b"device":
                        if stuur("shell", "getprop", "sys.boot_completed", timeout=6, check=False).strip() == b"1":
                            break
                except sp.TimeoutExpired:
                    pass
                time.sleep(4)
                if poging % 15 == 14:
                    print("Opstartcontrole loopt na", int(time.monotonic() - begin), "seconden", flush=True)
            else:
                raise RuntimeError("Geen Android-opstartbevestiging")
            duur = round(time.monotonic() - begin, 1)
            print("Systeem gereed voor de proef na", duur, "seconden", flush=True)
            if stuur("shell", "getprop", "ro.build.version.sdk").strip() != b"35":
                raise RuntimeError("Verkeerd emulatorplatform")
            try:
                testen()
            except Exception:
                with contextlib.suppress(Exception):
                    scherm("diagnose.png")
                raise
            (spoor / "meting.json").write_text(json.dumps({
                "platform": "Android 35", "opstartduur_s": duur, "modus": vorm, "status": "EXPERIMENTAL",
                "hashes": {p.name: hashlib.sha256(p.read_bytes()).hexdigest() for p in spoor.glob("proef-*.apk")},
                "niet_gecontroleerd": ["fysiek toestel", "winkelpublicatie"]}, indent=2))
        finally:
            if vm.poll() is None:
                vm.send_signal(signal.SIGTERM)
                try:
                    vm.wait(timeout=12)
                except sp.TimeoutExpired:
                    vm.kill()
                    vm.wait(timeout=5)
            sp.run(["adb", "kill-server"], capture_output=True, timeout=12, check=False)


def hoofd():
    os.umask(0o077)
    k = Path(os.environ["KETEN"]).resolve()
    sdk = Path(os.environ["ANDROID_HOME"]).resolve()
    with tempfile.TemporaryDirectory(dir=k / "tmp", prefix="android-") as pad:
        temp = Path(pad)
        for sub in ("tmp", "run"):
            (temp / sub).mkdir()
        (temp / "eigen").touch()
        (temp / "hosts").write_text(socket.gethostbyname("localhost") + " localhost\n")
        for i in (1, 2):
            naam = f"proef-{i}.apk"
            shutil.copyfile(k / "android" / naam, temp / naam)
        opdracht = [
            "bwrap", "--unshare-all", "--die-with-parent", "--new-session", "--clearenv", "--ro-bind", "/usr", "/usr",
            "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64", "--symlink", "usr/bin", "/bin",
            "--ro-bind", "/etc/ld.so.cache", "/etc/ld.so.cache", "--ro-bind", str(temp / "hosts"), "/etc/hosts",
            "--ro-bind", str(sdk), "/sdk", "--bind", pad, "/proef", "--symlink", "/proef/tmp", "/tmp",
            "--ro-bind", str(Path(__file__).resolve()), "/harnas.py", "--dev", "/dev", "--proc", "/proc",
            "--chdir", "/proef",
        ]
        # KVM versnelt alleen de eigen gast. Geen fysiek apparaat wordt doorgegeven.
        if "--virtualisatie" in sys.argv:
            opdracht.extend(["--dev-bind", "/dev/kvm", "/dev/kvm", "--setenv", "LDS_VIRTUALISATIE", "1"])
        for n, v in {"LDS_ANDROID_PROEF": "1", "HOME": "/proef", "TMPDIR": "/proef/tmp", "XDG_RUNTIME_DIR": "/proef/run",
                     "PATH": "/sdk/platform-tools:/sdk/emulator:/usr/bin", "ANDROID_HOME": "/sdk", "USER": "proef",
                     "ANDROID_SDK_ROOT": "/sdk", "ANDROID_EMULATOR_HOME": "/proef/.android",
                     "ANDROID_AVD_HOME": "/proef/.android/avd", "ANDROID_USER_HOME": "/proef/.android",
                     "LANG": "C.UTF-8", "PYTHONDONTWRITEBYTECODE": "1"}.items():
            opdracht.extend(["--setenv", n, v])
        opdracht.extend(["python3", "/harnas.py", "--gast"])
        beschikbaar = sorted(os.sched_getaffinity(0))
        os.sched_setaffinity(0, set(beschikbaar[-2:]))
        os.nice(10)
        proces = sp.run(opdracht, timeout=1770)
        if proces.returncode:
            if (temp / "diagnose.png").is_file():
                shutil.copyfile(temp / "diagnose.png", k / "tmp/android-diagnose.png")
            if (temp / "uitvoer").is_file():
                tekst = (temp / "uitvoer").read_text(errors="replace")
                for term in ("ERROR", "FATAL", "PANIC", "library", "Permission denied", "acceleration", "unsupported"):
                    if term in tekst:
                        print("Signaal in emulatorlog", term)
                shutil.copyfile(temp / "uitvoer", k / "tmp/android-diagnose")
            raise SystemExit("Android-proef afgebroken. Alleen eigen tijdelijke bestanden opgeruimd.")
        for n in ("01-teller.png", "02-update.png", "meting.json"):
            shutil.copyfile(temp / n, k / "android" / n)
    print("Android-proef beëindigd en uitsluitend het eigen testprofiel opgeruimd")


if __name__ == "__main__":
    gast() if "--gast" in sys.argv else hoofd()
