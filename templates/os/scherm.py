#!/usr/bin/env python3
"""Afgeschermde lokale QEMU-viewer. Alleen vier vaste invoerhandelingen."""

from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
import hmac
import json
import os
import secrets
import ssl
import subprocess as sp
import sys
import tempfile
import threading
import time

from proef import session

folder = Path(__file__).parent
keten = Path(os.environ["KETEN"])
code = secrets.token_urlsafe(27)
token = secrets.token_urlsafe(32)


class Viewer(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send(self, status=403, mime="text/plain", data=b"", pair=False):
        self.send_response(status)
        self.send_header("Content-Type", mime)
        self.send_header("Cache-Control", "no-store")
        self.send_header(
            "Content-Security-Policy",
            "default-src 'none'; script-src 'self'; connect-src 'self'; img-src blob:; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'",
        )
        self.send_header("X-Content-Type-Options", "nosniff")
        if pair:
            self.send_header(
                "Set-Cookie",
                "__Host-scherm=" + token + "; Secure; HttpOnly; SameSite=Strict; Path=/; Max-Age=600",
            )
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.headers.get("Host") != origin[8:]:
            return self.send()
        if self.path == "/":
            return self.send(200, "text/html; charset=utf-8", (folder / "scherm.html").read_bytes())
        if self.path == "/scherm.js":
            return self.send(200, "text/javascript; charset=utf-8", (folder / "scherm.js").read_bytes())
        return self.send(404)

    def do_POST(self):
        global code
        if (
            self.path != "/invoer"
            or self.headers.get("Origin") != origin
            or self.headers.get("Host") != origin[8:]
        ):
            return self.send()
        if self.headers.get("Content-Type") != "application/json" or time.monotonic() >= expires:
            return self.send()
        try:
            n = int(self.headers.get("Content-Length", "0"))
            if not 0 < n <= 512:
                return self.send()
            data = json.loads(self.rfile.read(n))
            key = data["key"]
            if not isinstance(key, str) or not isinstance(data["code"], str):
                return self.send()
        except (ValueError, TypeError, KeyError):
            return self.send()
        pair = key == "koppel"
        if pair:
            if not code or not hmac.compare_digest(code.encode(), data["code"].encode()):
                return self.send()
            code = ""
        else:
            if "__Host-scherm=" + token not in self.headers.get("Cookie", "").split("; ") or key not in (
                "left",
                "right",
                "ret",
                "esc",
            ):
                return self.send()
            before = tv.serial.stat().st_size
            tv.key(key)
            tv.wait("LDS-TV BEELD", timeout=8, start=before)
        return self.send(200, "image/png", tv.screenshot("viewer"), pair)


with session() as tv, tempfile.TemporaryDirectory(dir=keten / "tmp") as work:
    tv.wait("LDS-TV START A")
    tv.wait("LDS-TV INVOER")
    tv.wait("FOCUS=0 OPEN=false")
    server = HTTPServer(("localhost", 0), Viewer)
    origin = f"https://localhost:{server.server_port}"
    expires = time.monotonic() + 600
    root = Path(work)
    (root / "code").write_text(code)
    sp.run(
        [
            "openssl",
            "req",
            "-new",
            "-newkey",
            "ec",
            "-pkeyopt",
            "ec_paramgen_curve:prime256v1",
            "-x509",
            "-noenc",
            "-days",
            "1",
            "-subj",
            "/CN=localhost",
            "-addext",
            "subjectAltName=DNS:localhost",
            "-out",
            root / "cert",
            "-keyout",
            root / "sleutel",
        ],
        check=True,
        capture_output=True,
    )
    tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    tls.load_cert_chain(root / "cert", root / "sleutel")
    server.socket = tls.wrap_socket(server.socket, server_side=True)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        if "--test" in sys.argv:
            sp.run(["node", "tests/e2e/tv.mjs", origin, root / "code"], check=True, timeout=70)
        else:
            print("Open", origin, "met de schermcode uit", root / "code", flush=True)
            print("Het scherm sluit na tien minuten. Stop eerder met Ctrl+C.", flush=True)
            while time.monotonic() < expires:
                time.sleep(1)
    finally:
        server.shutdown()
        thread.join()
        server.server_close()
