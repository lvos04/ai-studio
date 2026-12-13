"""Alleen in de afgesloten labnaamruimte. Twee vaste diensten, geen doorvoer naar buiten."""

from contextlib import contextmanager, ExitStack
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import hashlib
import http.client
import ipaddress
import json
import os
from pathlib import Path
import re
import select
import socket
import ssl
import subprocess as sp
from tempfile import TemporaryDirectory
import threading
import time

VERSIE = "ca83c6a5a95b0825d1431d02cde121bfaedeb645"
REGISTER = "register.invalid"
CATALOGUS = "github.com"
MIRROR = "/truenas/apps"
PORTAAL = "voorraad.invalid"
LOKAAL = "localhost"


def controle():
    assert (
        __debug__
        and os.getuid() != 0
        and Path.cwd() == Path("/lab")
        and Path("omgeving").read_text() == "lds.lokale.app-proef/v1\n"
    )
    assert {n for i, n in socket.if_nameindex()} == {"lo"}
    assert not any(
        regel.split()[0] != "lo"
        for regel in Path("/proc/net/route").read_text().splitlines()[1:]
        if regel.split()
    )
    for naam in (REGISTER, LOKAAL, PORTAAL):
        assert ipaddress.ip_address(socket.gethostbyname(naam)).is_loopback
    assert (
        sp.check_output(
            ["git", "-C", "catalogus/apps", "rev-parse", "HEAD"], text=True
        ).strip()
        == VERSIE
    )


def certs():
    # Sleutels en de aan deze test gebonden CA komen nooit in meetbestanden.
    pad = Path("privaat/tls")
    pad.mkdir(mode=0o700, exist_ok=True)

    def openssl(*args):
        sp.run(
            ["openssl", *args],
            check=True,
            cwd=pad,
            stdin=sp.DEVNULL,
            stderr=sp.PIPE,
            stdout=sp.DEVNULL,
        )

    if not (pad / "ca.crt").exists():
        openssl(
            "req",
            "-new",
            "-newkey",
            "rsa:3072",
            "-nodes",
            "-x509",
            "-sha256",
            "-days",
            "2",
            "-subj",
            "/CN=LDS lokale proefomgeving",
            "-keyout",
            "lab.key",
            "-out",
            "ca.crt",
            "-addext",
            "basicConstraints=critical,CA:TRUE,pathlen:0",
            "-addext",
            "keyUsage=critical,keyCertSign,cRLSign",
            "-addext",
            "nameConstraints=critical,permitted;DNS:"
            + REGISTER
            + ",permitted;DNS:"
            + CATALOGUS,
        )
    for n, h in (("register", REGISTER), ("catalogus", CATALOGUS)):
        openssl(
            "req",
            "-new",
            "-newkey",
            "rsa:2048",
            "-sha256",
            "-nodes",
            "-subj",
            "/CN=Lokale LDS testdienst",
            "-keyout",
            n + ".key",
            "-out",
            n + ".csr",
        )
        (pad / "uitbreiding").write_text(
            "basicConstraints=critical,CA:FALSE\nsubjectAltName=DNS:"
            + h
            + "\nkeyUsage=critical,digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth\n"
        )
        openssl(
            "x509",
            "-req",
            "-days",
            "1",
            "-sha256",
            "-extfile",
            "uitbreiding",
            "-CA",
            "ca.crt",
            "-CAkey",
            "lab.key",
            "-CAcreateserial",
            "-in",
            n + ".csr",
            "-out",
            n + ".crt",
        )
        openssl("verify", "-CAfile", "ca.crt", "-verify_hostname", h, n + ".crt")
        (pad / (n + ".csr")).unlink()
    return pad.absolute()


class LeesCatalogus(BaseHTTPRequestHandler):
    """Alleen de twee leesoperaties van het Git-protocol voor één vastgelegde openbare momentopname."""

    protocol_version = "HTTP/1.1"

    def log_message(self, *a):
        pass

    def serve(self):
        opdracht = (self.command, self.path)
        if opdracht not in (
            ("GET", MIRROR + "/info/refs?service=git-upload-pack"),
            ("POST", MIRROR + "/git-upload-pack"),
        ) or self.headers.get("Authorization"):
            self.send_error(404)
            return
        lengte = int(self.headers.get("Content-Length", 0))
        if lengte < 0 or lengte > 2**20:
            self.send_error(413)
            return
        doel, vraagteken, vraag = self.path.partition("?")
        env = dict(
            os.environ,
            GIT_PROJECT_ROOT="/lab/catalogus",
            GIT_HTTP_EXPORT_ALL="1",
            PATH_INFO="/apps" + doel[len(MIRROR) :],
            QUERY_STRING=vraag,
            REQUEST_METHOD=self.command,
            CONTENT_TYPE=self.headers.get("Content-Type", ""),
            CONTENT_LENGTH=str(lengte),
        )
        if self.headers.get("Git-Protocol") == "version=2":
            env["HTTP_GIT_PROTOCOL"] = "version=2"
        p = sp.run(
            ["git", "http-backend"],
            env=env,
            input=self.rfile.read(lengte),
            capture_output=True,
            timeout=35,
        )
        headers, _, body = p.stdout.partition(b"\r\n\r\n")
        if p.returncode != 0 or b"Status:" in headers or not body:
            self.send_error(502)
            return
        self.send_response(200)
        for h in headers.decode().splitlines():
            naam, waarde = h.split(":", 1)
            if naam.lower() in ("content-type", "cache-control", "expires", "pragma"):
                self.send_header(naam, waarde.strip())
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)
        self.server.telling["catalogus"] += 1

    do_GET = do_POST = serve


class Labserver(ThreadingHTTPServer):
    daemon_threads = True

    def handle_error(self, *_):
        self.telling["afgebroken"] += 1


class VasteDiensten(BaseHTTPRequestHandler):
    """Simuleer uitsluitend het cataloguspad en ons eigen testregister in het gastnetwerk."""

    def log_message(self, *args):
        pass

    def do_CONNECT(self):
        self.close_connection = True
        if self.headers.get("Proxy-Authorization") or self.path not in (
            CATALOGUS + ":443",
            REGISTER + ":5443",
        ):
            self.server.telling["geweigerd"] += 1
            self.send_error(403)
            return
        catalogus = self.path == CATALOGUS + ":443"
        poort = 14443 if catalogus else 5443
        with socket.create_connection((LOKAAL, poort), timeout=10) as dienst:
            self.send_response_only(200, "Connection established")
            self.end_headers()
            self.wfile.flush()
            self.server.telling["git" if catalogus else "register"] += 1
            sockets = (self.connection, dienst)
            for s in sockets:
                s.settimeout(45)
            while True:
                lees = select.select(sockets, [], [], 45)[0]
                if not lees:
                    return
                for bron in lees:
                    data = bron.recv(65536)
                    if not data:
                        return
                    (dienst if bron is self.connection else self.connection).sendall(
                        data
                    )


@contextmanager
def serve(klasse, poort, telling, tls=None):
    with Labserver((LOKAAL, poort), klasse) as httpd:
        httpd.telling = telling
        if tls:
            ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            ctx.minimum_version = ssl.TLSVersion.TLSv1_2
            ctx.load_cert_chain(tls / "catalogus.crt", tls / "catalogus.key")
            (tls / "catalogus.key").unlink()
            httpd.socket = ctx.wrap_socket(httpd.socket, server_side=True)
        t = threading.Thread(target=httpd.serve_forever, daemon=True)
        t.start()
        try:
            yield httpd
        finally:
            httpd.shutdown()
            t.join(10)


def kopie():
    with TemporaryDirectory(dir="/lab/tmp") as tmp:
        opvang = Path(tmp) / "bron"
        sp.run(
            [
                "git",
                "-c",
                "http.proxy=http://voorraad.invalid:13128",
                "-c",
                "http.sslCAInfo=/lab/privaat/tls/ca.crt",
                "clone",
                "-q",
                "--no-tags",
                "--depth=1",
                "--branch",
                "master",
                "--bare",
                "https://" + CATALOGUS + MIRROR,
                opvang,
            ],
            check=True,
            timeout=42,
        )
        assert (
            sp.check_output(
                ["git", "-C", opvang, "rev-parse", "HEAD"], text=True
            ).strip()
            == VERSIE
        )
        sp.run(
            ["git", "-C", opvang, "fsck", "--strict"],
            check=True,
            capture_output=True,
            timeout=35,
        )
    print(
        "Alleen-lezen catalogus op de vastgelegde Git-versie gecontroleerd via de afgescheiden proefdienst"
    )


@contextmanager
def register(tls):
    cfg = {
        "version": "0.1",
        "log": {"level": "error"},
        "storage": {"filesystem": {"rootdirectory": "/lab/register"}},
        "http": {
            "addr": REGISTER + ":5443",
            "tls": {
                "certificate": str(tls / "register.crt"),
                "key": str(tls / "register.key"),
            },
        },
    }
    conf = Path("privaat/register.json")
    conf.write_text(json.dumps(cfg))
    with open("privaat/register.txt", "wb") as log:
        proc = sp.Popen(
            ["voorraad/reg", "serve", conf],
            stdout=log,
            stderr=sp.STDOUT,
            stdin=sp.DEVNULL,
        )
        try:
            ctx = ssl.create_default_context(cafile=str(tls / "ca.crt"))
            for _ in range(65):
                c = http.client.HTTPSConnection(REGISTER, 5443, context=ctx, timeout=5)
                try:
                    c.request("GET", "/v2/")
                    r = c.getresponse()
                    assert r.status == 200 and c.sock.version() == "TLSv1.3"
                    r.read()
                    break
                except ConnectionRefusedError:
                    assert proc.poll() is None
                    time.sleep(0.15)
                finally:
                    c.close()
            else:
                raise RuntimeError("Testregister niet gestart")
            yield proc
        finally:
            if proc.poll() is None:
                proc.terminate()
            proc.wait(12)


def vul(tls):
    lees = tls / "vertrouwen"
    lees.mkdir(mode=0o700, exist_ok=True)
    (lees / "ca.crt").write_bytes((tls / "ca.crt").read_bytes())
    tls = lees
    profielen = json.loads(Path("voorraad/keuze.json").read_bytes())
    for naam, p in profielen.items():
        assert naam in ("vorige", "studio", "web1", "web2") and re.fullmatch(
            r"register\.invalid:5443/ontwikkeling/(leon-studio|lds-web-[0-9a-f]{24})",
            p["repository"],
        )
        tag, h = p["tag"].split("@")
        assert (
            re.fullmatch("sha256:[0-9a-f]{64}", h)
            and h == p["digest"]
            and re.fullmatch(r"[0-9a-z.-]+", tag)
        )
        ref = "docker://" + p["repository"] + ":" + tag
        sp.run(
            [
                "skopeo",
                "copy",
                "--all",
                "--preserve-digests",
                "--quiet",
                "--dest-cert-dir",
                tls,
                "--digestfile",
                "tmp/laatste-index",
                "oci:/lab/voorraad/" + naam,
                ref,
            ],
            check=True,
            timeout=110,
        )
        assert Path("tmp/laatste-index").read_text().strip() == h
        for url in (ref, "docker://" + p["repository"] + "@" + h):
            bytes_ = sp.check_output(
                ["skopeo", "inspect", "--raw", "--cert-dir", tls, url], timeout=45
            )
            assert "sha256:" + hashlib.sha256(bytes_).hexdigest() == h
    print(
        len(profielen),
        "OCI-indexen uit het proefregister via tag en digest ongewijzigd over TLS teruggelezen",
    )


@contextmanager
def diensten():
    controle()
    telling = dict.fromkeys(
        ("git", "catalogus", "register", "afgebroken", "geweigerd"), 0
    )
    tls = certs()
    with ExitStack() as context:
        context.enter_context(serve(LeesCatalogus, 14443, telling, tls))
        context.enter_context(serve(VasteDiensten, 13128, telling))
        context.enter_context(register(tls))
        kopie()
        vul(tls)
        # Ook controle van de vaste route naar ons eigen register.
        c = http.client.HTTPSConnection(
            PORTAAL,
            13128,
            context=ssl.create_default_context(cafile=str(tls / "ca.crt")),
            timeout=10,
        )
        try:
            c.set_tunnel(REGISTER, 5443)
            c.request("GET", "/v2/")
            antwoord = c.getresponse()
            assert antwoord.status == 200 and c.sock.version() == "TLSv1.3"
            antwoord.read()
        finally:
            c.close()
        c = http.client.HTTPConnection(PORTAAL, 13128, timeout=10)
        try:
            c.request("CONNECT", "onbekend.invalid:443")
            assert c.getresponse().status == 403
        finally:
            c.close()
        assert (
            telling["git"] > 0
            and telling["register"] > 0
            and telling["catalogus"] > 1
            and telling["geweigerd"] == 1
        )
        print(
            "Alleen de twee vaste proefdiensten bereikbaar, onbekende bestemming geweigerd"
        )
        start = telling.copy()
        try:
            yield telling
        finally:
            verschil = {k: telling[k] - v for k, v in start.items()}
            Path("meting/diensten.json").write_text(
                json.dumps(verschil, indent=2) + "\n"
            )
            print("Verzoeken uit de testomgeving", verschil)
