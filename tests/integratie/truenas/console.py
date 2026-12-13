#!/usr/bin/env python3
"""Bedien alleen de console van de eigen wegwerp-VM via de afgeschermde lokale QMP-socket."""

import json
import os
from pathlib import Path
import re
import socket
import sys
import time


class Console:
    def __init__(self):
        lab = Path(os.environ["KETEN"]) / "tmp/truenaslab"
        assert (
            __debug__
            and lab.resolve() == lab
            and lab.stat().st_uid == os.getuid()
            and lab.stat().st_mode & 0o077 == 0
        )
        os.chdir(lab)
        assert Path("omgeving").read_text() == "lds.lokale.app-proef/v1\n"
        assert Path("qmp.sock").is_socket() and not Path("qmp.sock").is_symlink()
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(8)
        self.sock.connect("qmp.sock")
        self.io = self.sock.makefile("rwb", buffering=0)
        assert "QMP" in self.lees()
        self.doe("qmp_capabilities")
        assert self.doe("query-name")["name"] == "LDS-TrueNAS-Lab"

    def lees(self):
        while True:
            regel = self.io.readline()
            if not regel:
                raise EOFError("VM afgesloten")
            obj = json.loads(regel)
            if "event" not in obj:
                return obj

    def doe(self, actie, **args):
        self.io.write(
            json.dumps({"execute": actie, "arguments": args}).encode() + b"\n"
        )
        antwoord = self.lees()
        if "error" in antwoord:
            raise RuntimeError(antwoord["error"]["desc"])
        return antwoord["return"]

    def close(self):
        self.io.close()
        self.sock.close()

    def invoer(self, naam):
        if naam == "status":
            print(self.doe("query-status")["status"])
        elif naam == "uit":
            self.doe("system_powerdown")
        elif naam.startswith("beeld-"):
            n = naam[6:]
            assert re.fullmatch(r"[a-z0-9-]{1,39}", n)
            pad = "/lab/privaat/" + n + ".png"
            self.doe("screendump", filename=pad, format="png")
        elif naam.startswith("wacht-"):
            v = float(naam[6:])
            assert 0 <= v <= 60
            time.sleep(v)
        else:
            assert naam in (
                "up",
                "down",
                "left",
                "right",
                "ret",
                "esc",
                "tab",
                "spc",
                "y",
                "n",
                "1",
                "2",
                "3",
                "4",
                "5",
                "6",
                "7",
                "8",
                "9",
            )
            self.doe(
                "send-key", keys=[{"type": "qcode", "data": naam}], **{"hold-time": 80}
            )
            time.sleep(0.29)


if __name__ == "__main__":
    con = Console()
    try:
        for i in sys.argv[1:]:
            con.invoer(i)
    finally:
        con.close()
