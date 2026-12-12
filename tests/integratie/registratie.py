#!/usr/bin/env python3
"""Contractproef met een lege privérepo zonder externe acties of projectcode."""
import json
import os
from pathlib import Path
import secrets
import subprocess as sp
import time
import urllib.request
from urllib.error import HTTPError

base = os.environ["LDS_FORGE_URL"]
root = Path(os.environ["LDS_TEST_ROOT"])
assert os.environ.get("LDS_LAB") == "1" and base.startswith("http://localhost:")
pat = Path(os.environ["LDS_FORGE_TOKEN_FILE"]).read_text().strip()


def api(route, method="GET", body=None):
    req = urllib.request.Request(base + "/api/v1/" + route, method=method,
                                 data=json.dumps(body).encode() if body is not None else None,
                                 headers={"Authorization": "token " + pat, "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=7) as res:
            return json.loads(res.read() or "null")
    except HTTPError as error:
        raise RuntimeError(f"{method} {route.split('/')[-1]} leverde {error.code}") from None


name = "proef-" + secrets.token_hex(5)
repo = api("user/repos", "POST", {"name": name, "private": True, "auto_init": False,
                                 "default_branch": "main"})
assert repo["private"]
route = "repos/" + repo["full_name"] + "/actions/runners"
ident = api(route, "POST", {"name": "controle", "ephemeral": True})
assert ident["id"] and ident["uuid"] and ident["token"]
print("Eenmalige runner op repositoryniveau geregistreerd", flush=True)
work = root / "runner"
work.mkdir(mode=0o700)
config = work / "config.yml"
config.write_text(f"""log:
  level: warn
runner:
  capacity: 1
  labels: ["lds-registratie:host"]
  fetch_interval: 1s
  timeout: 1m
  shutdown_timeout: 5s
cache:
  enabled: false
container:
  docker_host: "-"
  valid_volumes: []
  privileged: false
host:
  workdir_parent: {work}/taken
server:
  connections:
    proef:
      url: {base}
      uuid: {ident["uuid"]}
      token: {ident["token"]}
""")
config.chmod(0o600)
env = {k: os.environ[k] for k in ("PATH", "TMPDIR", "NO_PROXY")}
env["HOME"] = str(work)
with (work / "registratie.log").open("w") as log:
    proc = sp.Popen(["forgejo-runner", "-c", config, "daemon"], cwd=work, stdout=log, stderr=log, env=env)
    try:
        for i in range(50):
            res = api(route)
            items = res["runners"] if isinstance(res, dict) else res
            if len(items) == 1 and items[0]["status"] == "idle":
                assert items[0]["ephemeral"] and items[0]["uuid"] == ident["uuid"]
                assert items[0]["labels"] == ["lds-registratie"]
                print("Heartbeat en beperkt label ontvangen", flush=True)
                break
            if proc.poll() is not None:
                raise RuntimeError("Runner stopte tijdens registratie")
            time.sleep(.25)
        else:
            raise TimeoutError("Geen heartbeat")
    finally:
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=8)
            except sp.TimeoutExpired:
                proc.kill()
                proc.wait()
        api(route + "/" + str(ident["id"]), "DELETE")
        config.unlink()
remaining = api(route)
assert not (remaining["runners"] if isinstance(remaining, dict) else remaining)
print("Registratie ingetrokken en lege runnerlijst gecontroleerd")
