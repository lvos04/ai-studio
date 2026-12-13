#!/usr/bin/env python3
"""Alleen in de afgescheiden virtuele proef draaien. Geen route naar de host of het LAN."""

from contextlib import contextmanager
import json
import ipaddress
import os
from pathlib import Path
import socket
import subprocess as sp
import sys
import time


def netwerk():
    # Alleen voor het tijdelijke interne segment van QEMU.
    basis = next(
        x
        for x in ipaddress.ip_network((0, 0)).subnets(new_prefix=8)
        if x.is_private
        and x.network_address
        and int(x.network_address) > 0
        and not x.is_loopback
        and not x.is_reserved
    )
    return list(basis.subnets(new_prefix=16))[19].subnets(new_prefix=24).__next__()


@contextmanager
def bediening():
    mapje = Path("uitwisseling")
    stop = mapje / "stop"
    klaar = mapje / "beschikbaar"
    for f in (
        stop,
        klaar,
        mapje / "opdracht.json",
        mapje / "antwoord.json",
        mapje / "toets",
    ):
        f.unlink(missing_ok=True)
    Path("privaat/segment.json").write_text(json.dumps({"kanaal": str(netwerk()[2])}))
    with open("privaat/bediening.txt", "wb") as log:
        proc = sp.Popen(
            ["node", "/meet/proef/doorloop.mjs"],
            stdin=sp.DEVNULL,
            stderr=sp.STDOUT,
            stdout=log,
        )
        try:
            for _ in range(250):
                assert proc.poll() is None, "Browser afgesloten voor de eerste opdracht"
                if klaar.is_file():
                    break
                time.sleep(0.1)
            assert klaar.is_file(), "Browser niet binnen de wachttijd geopend"
            print("Playwright met eigen profiel in dezelfde netwerknaamruimte gestart")
            yield proc
        finally:
            stop.touch()
            try:
                proc.wait(20)
            except sp.TimeoutExpired:
                proc.terminate()
                proc.wait(10)
            klaar.unlink(missing_ok=True)
        assert proc.returncode == 0
        print("Playwright met eigen profiel afgesloten")


def geheugen(proc, laatste):
    if time.monotonic() - laatste["gemeten"] < 1:
        return
    laatste["gemeten"] = time.monotonic()
    try:
        procdata = Path(f"/proc/{proc.pid}/status").read_text()
        if "VmRSS:" not in procdata:
            return
        rss = int(procdata.split("VmRSS:")[1].split()[0]) >> 10
    except (FileNotFoundError, ProcessLookupError):
        return
    laatste["piek_mib"] = max(laatste["piek_mib"], rss)
    vrij = (
        int(Path("/proc/meminfo").read_text().split("MemAvailable:")[1].split()[0])
        >> 10
    )
    laatste["laag"] = laatste["laag"] + 1 if vrij < 2048 else 0
    if laatste["laag"] == 4 and not laatste["sluit"]:
        laatste["sluit"] = True
        print(
            "De geheugenmarge van de gedeelde machine wordt te klein. Sluit de eigen gast ordelijk af."
        )
        with socket.socket(socket.AF_UNIX) as s:
            s.settimeout(4)
            s.connect("qmp.sock")
            f = s.makefile("rwb", buffering=0)
            assert "QMP" in json.loads(f.readline())
            f.write(b'{"execute":"qmp_capabilities"}\n')
            assert "return" in json.loads(f.readline())
            f.write(b'{"execute":"query-name"}\n')
            assert json.loads(f.readline())["return"]["name"] == "LDS-TrueNAS-Lab"
            f.write(b'{"execute":"system_powerdown"}\n')
            f.readline()
            f.close()


def run(modus):
    assert (
        os.getuid() != 0
        and __debug__
        and Path.cwd() == Path("/lab")
        and Path("omgeving").read_text() == "lds.lokale.app-proef/v1\n"
    )
    assert {n for i, n in socket.if_nameindex()} == {"lo"}
    assert not any(
        regel.split()[0] != "lo"
        for regel in Path("/proc/net/route").read_text().splitlines()[1:]
        if regel.split()
    )
    lus = socket.gethostbyname("localhost")
    assert ipaddress.ip_address(lus).is_loopback
    net = netwerk()
    assert net.is_private
    p = Path("/qemu")
    lib = str(p / "lib/x86_64-linux-gnu")
    env = dict(os.environ, LD_LIBRARY_PATH=lib, QEMU_MODULE_DIR=lib + "/qemu")
    print(
        "Buiten de virtuele gast alleen de afgescheiden lokale lus, geen netwerkroute"
    )
    args = [
        p / "bin/qemu-system-x86_64",
        "-name",
        "LDS-TrueNAS-Lab",
        "-L",
        p / "share/qemu",
        "-no-user-config",
        "-nodefaults",
        "-no-reboot",
        "-machine",
        "q35,accel=kvm",
        "-cpu",
        "host",
        "-smp",
        "2",
        "-m",
        "8192M",
        "-smbios",
        "type=1,product=LDS-TRUE-LAB,serial=LDS-TEST",
        "-rtc",
        "base=utc",
        "-display",
        "none",
        "-monitor",
        "none",
        "-qmp",
        "unix:qmp.sock,server=on,wait=off",
        "-serial",
        "unix:serieel.sock,server=on,wait=off",
        "-device",
        "VGA,romfile=/qemu/share/seabios/vgabios-stdvga.bin",
        "-sandbox",
        "on,obsolete=deny,elevateprivileges=deny,spawn=deny,resourcecontrol=deny",
        "-drive",
        "if=pflash,unit=0,format=raw,file=/qemu/share/OVMF/OVMF_CODE_4M.fd,readonly=on",
        "-drive",
        "if=pflash,unit=1,format=raw,file=uefi.fd",
    ]
    if modus == "installeren":
        args += [
            "-drive",
            "if=none,id=medium,media=cdrom,format=raw,readonly=on,file=/installatie.iso",
            "-device",
            "ide-cd,drive=medium,bootindex=1",
        ]
    for i, naam in enumerate(("systeem", "gegevens1", "gegevens2")):
        args += [
            "-drive",
            f"if=none,id=d{i},file={naam}.raw,format=raw,discard=unmap,detect-zeroes=unmap",
            "-device",
            f"virtio-blk-pci,drive=d{i},serial=LDS-{naam.upper()},bootindex={i + 2}",
        ]
    # NAT eindigt uitsluitend in deze lege netwerknaamruimte. Geen externe DNS of hostpoorten.
    kaart = (
        f"user,id=lan,ipv6=off,net={net},host={net[2]},dns={net[3]},dhcpstart={net[15]}"
    )
    for poort, binnen in (
        (10880, 80),
        (10443, 443),
        (8443, 8443),
        (18080, 18080),
        (18081, 18081),
    ):
        kaart += f",hostfwd=tcp:{lus}:{poort}-:{binnen}"
    args += ["-netdev", kaart, "-device", "virtio-net-pci,netdev=lan,romfile="]
    print(
        "Proefmachine met twee CPU’s, 8192 MiB en drie eigen bestanden starten voor",
        modus,
    )
    with open("privaat/uitvoer-" + modus + ".txt", "w") as f:
        proc = sp.Popen(args, env=env, stdout=f, stderr=sp.STDOUT, stdin=sp.DEVNULL)
        try:
            with (
                socket.socket(socket.AF_UNIX) as s,
                open("privaat/console-" + modus + ".txt", "wb", buffering=0) as serial,
            ):
                for _ in range(120):
                    if Path("serieel.sock").is_socket():
                        try:
                            s.connect("serieel.sock")
                            break
                        except ConnectionRefusedError:
                            pass
                    if proc.poll() is not None:
                        break
                    time.sleep(0.1)
                s.settimeout(0.22)
                opstart = b""
                keuze = modus == "installeren"
                toets = Path("uitwisseling/toets")
                laatste = {"gemeten": 0, "piek_mib": 0, "laag": 0, "sluit": False}
                while proc.poll() is None:
                    geheugen(proc, laatste)
                    try:
                        data = s.recv(8192)
                        if not data:
                            break
                        serial.write(data)
                        if keuze:
                            opstart = (opstart + data)[-5000:]
                            if (
                                b"Start TrueNAS SCALE Installation (115200 baud)"
                                in opstart
                            ):
                                keuze = False
                                time.sleep(0.35)
                                s.sendall(b"\033[B")
                                time.sleep(0.45)
                                s.sendall(b"\r")
                                print(
                                    "Seriële installatiemodus via het eigen UEFI-keuzemenu gekozen"
                                )
                    except TimeoutError:
                        pass
                    except ConnectionResetError:
                        break
                    if (
                        toets.is_file()
                        and not toets.is_symlink()
                        and modus == "installeren"
                    ):
                        t = toets.read_bytes()
                        toets.unlink()
                        assert t in (
                            b"\r",
                            b" ",
                            b"\t",
                            b"y",
                            b"n",
                            b"1",
                            b"2",
                            b"3",
                            b"4",
                            b"5",
                            b"\033[A",
                            b"\033[B",
                            b"\033[C",
                            b"\033[D",
                        )
                        s.sendall(t)
            proc.wait(25)
            assert proc.returncode == 0, (
                "De eigen virtuele proefmachine is onverwacht beëindigd"
            )
        finally:
            if proc.poll() is None:
                proc.terminate()
                proc.wait(25)
    print(
        "Hoogste gemeten resident geheugen van deze proef-VM",
        laatste["piek_mib"],
        "MiB",
    )
    assert not laatste["sluit"], "Afgesloten bij hoge geheugendruk"
    print("Eigen proefmachine zonder actieve achtergrondprocessen afgesloten")


if __name__ == "__main__":
    if sys.argv[1] == "installeren":
        run(sys.argv[1])
    else:
        import diensten

        with diensten.diensten():
            if sys.argv[1] != "bronnen":
                from brug import verbind

                with bediening(), verbind(True):
                    if sys.argv[1] == "gebruiken":
                        run(sys.argv[1])
        print("Beide eigen proefdiensten gestopt")
