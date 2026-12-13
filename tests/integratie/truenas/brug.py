"""Vast kanaal van de drie losse proefworkers naar de Studio-poort in de afgesloten VM."""

import os
from pathlib import Path
import socketserver
import socket
import select
import threading
from contextlib import contextmanager
import ipaddress


def kanaal(a, b):
    for s in (a, b):
        s.settimeout(35)
    while True:
        lees = select.select([a, b], [], [], 125)[0]
        if not lees:
            return
        for bron in lees:
            data = bron.recv(65536)
            if not data:
                return
            (b if bron is a else a).sendall(data)


def alleen_lus():
    assert (
        __debug__
        and os.getuid() != 0
        and {n for i, n in socket.if_nameindex()} == {"lo"}
    )
    assert ipaddress.ip_address(socket.gethostbyname("studio.invalid")).is_loopback
    assert not any(
        regel.split()[0] != "lo"
        for regel in Path("/proc/net/route").read_text().splitlines()[1:]
        if regel.split()
    )


class Binnen(socketserver.BaseRequestHandler):
    def handle(self):
        try:
            with socket.create_connection(("studio.invalid", 8443), timeout=10) as b:
                kanaal(self.request, b)
        except OSError:
            return


class Buiten(socketserver.BaseRequestHandler):
    def handle(self):
        try:
            with socket.socket(socket.AF_UNIX) as b:
                b.connect("/kanaal/studio.sock")
                kanaal(self.request, b)
        except OSError:
            return


@contextmanager
def verbind(binnen):
    alleen_lus()
    if binnen:
        dir = Path("/lab/kanaal")
        dir.mkdir(mode=0o700, exist_ok=True)
        dst = dir / "studio.sock"
        dst.unlink(missing_ok=True)
        server = socketserver.ThreadingUnixStreamServer(str(dst), Binnen)
        dst.chmod(0o600)
    else:
        assert Path("/kanaal/studio.sock").is_socket()
        server = socketserver.ThreadingTCPServer(("studio.invalid", 8443), Buiten)
    with server:
        server.daemon_threads = True
        t = threading.Thread(target=server.serve_forever, daemon=True)
        t.start()
        try:
            yield
        finally:
            server.shutdown()
            t.join(7)
            if binnen:
                dst.unlink(missing_ok=True)
