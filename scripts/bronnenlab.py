#!/usr/bin/env python3
"""Maak en verwijder uitsluitend toegangen van de wegwerpbare Forgejo-proef."""

import base64
import json
import os
from pathlib import Path
import re
import subprocess as sp
import sys
import urllib.error
import urllib.request

root = Path(os.environ["LDS_TEST_ROOT"])
url = os.environ["LDS_FORGE_URL"]
account = "aanlevering"
if (
    os.environ.get("LDS_LAB") != "1"
    or not url.startswith("http://localhost:")
    or root.parent != Path(os.environ["KETEN"]) / "tmp"
    or not root.name.startswith("lab-")
):
    sys.exit("Alleen een eigen lokaal lab is toegestaan.")
folder = root / "smid"
catalogus = root / "bronkeuze.json"
identity = root / "tijdelijke-identiteit"


def api(path, body=None, remove=False, token=None):
    if token is not None:
        auth = "token " + token
    else:
        auth = "Basic " + base64.b64encode((account + ":" + identity.read_text()).encode()).decode()
    req = urllib.request.Request(
        url + "/api/v1/" + path,
        data=None if body is None else json.dumps(body).encode(),
        method="DELETE" if remove else "GET" if body is None else "POST",
        headers={"Authorization": auth, "Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(req, timeout=8) as r:
            return json.loads(r.read() or "null")
    except urllib.error.HTTPError as error:
        if token and (error.code in (401, 403, 404)):
            return None
        raise RuntimeError(
            f"Lokale bronproef {req.method} {path.split('/')[-1]} leverde {error.code}"
        ) from None


def maak():
    if identity.exists():
        raise RuntimeError("De bronproef bestaat al")
    run = sp.run(
        [
            "forgejo",
            "-w",
            folder,
            "-c",
            folder / "app.ini",
            "admin",
            "user",
            "create",
            "--username",
            account,
            "--email",
            account + "@lds.invalid",
            "--random-password",
            "--random-password-length",
            "36",
            "--must-change-password=false",
        ],
        capture_output=True,
        check=True,
        text=True,
    )
    found = re.search(r"generated random password is '(.{36})'", run.stdout)
    if not found or len(found[1]) != 36:
        raise RuntimeError("Uitvoer van accountaanmaak wijkt af")
    identity.write_text(found[1])
    identity.chmod(0o600)
    config = []
    trailer = next(
        line.split('"')[1]
        for line in Path("internal/gitstore/git.go").read_text().splitlines()
        if line.startswith("const CommitTrailer =")
    )
    for name in ("tuinboek", "bouwarchief"):
        repo = api(
            "user/repos", {"name": name, "private": True, "auto_init": False, "default_branch": "main"}
        )
        assert repo["private"]
        filename = "index.html"
        html = f"<title>{name}</title><h1>{name}</h1><p>Een eigen testcollectie.</p>"
        prefix = "repos/" + account + "/" + name
        commit = api(
            prefix + "/contents/" + filename,
            {
                "branch": "main",
                "message": "Leg de bestaande proefbron vast\n\n" + trailer,
                "content": base64.b64encode(html.encode()).decode(),
            },
        )
        assert commit["commit"]["sha"]
        token = api(
            "users/" + account + "/tokens",
            {
                "name": name,
                "repositories": [{"name": name, "owner": account}],
                "scopes": ["read:repository"],
            },
        )
        key = root / ("lezen-" + name)
        key.write_text(token["sha1"])
        key.chmod(0o600)
        assert (
            api(prefix + "/branches/main", token=token["sha1"])["commit"]["id"] == commit["commit"]["sha"]
        )
        config.append(
            {
                "id": name,
                "kind": "forgejo",
                "base": url,
                "owner": account,
                "repository": name,
                "key_file": str(key),
            }
        )
    assert (
        api("repos/" + account + "/bouwarchief/branches/main", token=(root / "lezen-tuinboek").read_text())
        is None
    )
    catalogus.write_text(json.dumps(config))
    catalogus.chmod(0o600)
    print(
        "Twee bestaande, gescheiden privérepositories en twee afzonderlijke leesrechten aangemaakt",
        flush=True,
    )


def intrekken(name):
    if name not in ("tuinboek", "bouwarchief"):
        raise RuntimeError("Onbekende proefbron")
    api("users/" + account + "/tokens/" + name, remove=True)
    assert (
        api(
            "repos/" + account + "/" + name + "/branches/main", token=(root / ("lezen-" + name)).read_text()
        )
        is None
    )
    print("Recht ingetrokken in het eigen Forgejo-lab en hergebruik geweigerd", flush=True)


if __name__ == "__main__":
    if sys.argv[1:] == ["maak"]:
        maak()
    elif len(sys.argv) == 3 and sys.argv[1] == "intrekken":
        intrekken(sys.argv[2])
    else:
        sys.exit("Kies maak of intrekken")
