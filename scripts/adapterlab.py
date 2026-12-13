#!/usr/bin/env python3
"""Meet officiële CLI's in tijdelijke, netwerkloze containers zonder profiel."""
import hashlib
import json
import os
from pathlib import Path
import secrets
import subprocess as sp
import sys
import tarfile

keten = Path(os.environ["KETEN"]).resolve()
resultaat = keten / "logs" / "cli"
diensten = ("multica", "antigravity", "opencode", "openai", "anthropic", "cursor", "kiro", "copilot")
# De te meten Linux-programma’s kunnen glibc vereisen. Hun vluchtige
# meetomgeving staat los van de beheercontainer die musl gebruikt.
image = "docker.io/library/debian@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0"


def bouw(doel, argumenten):
    pad = keten / "bin" / doel
    sp.run(["go", *argumenten[:1], "-trimpath", "-p", "2", "-o", str(pad), *argumenten[1:]], check=True,
           env=dict(os.environ, CGO_ENABLED="0"))
    return pad


def uitvoer(dienst, programma, controle, proef):
    naam = "lds-controle-" + secrets.token_hex(7)
    if dienst not in diensten or programma.open("rb").read(4) != b"\x7fELF":
        raise ValueError("Alleen een bekende dienst met een Linux-programma.")
    naam_in_gast = "cursor-agent" if dienst == "cursor" else "programma"
    opdracht = 'set -eu\ntar xf -\nexport HOME=/werk TMPDIR=/werk\n'
    if dienst == "multica":
        opdracht += 'export LDS_TEST_MULTICA=1\n./proef -test.v -test.run "^TestMulticaCLI$" -test.timeout 35s'
    else:
        opdracht += 'exec ./controle -dienst ' + dienst + ' -programma /werk/' + naam_in_gast
    args = [
        "docker", "run", "--rm", "--name", naam, "-i", "--network", "none", "--read-only",
        "--pids-limit", "96", "--memory", "1024m", "--cpus", "1", "--user", "16323:16323",
        "--cap-drop=ALL", "--security-opt=no-new-privileges", "--tmpfs",
        "/werk:rw,exec,nosuid,nodev,size=680m,mode=0700,uid=16323,gid=16323",
        "--workdir", "/werk", "--entrypoint", "/bin/bash", image, "-ec", opdracht,
    ]
    with sp.Popen(args, stdin=sp.PIPE, stdout=sp.PIPE, stderr=sp.PIPE) as proces:
        try:
            with tarfile.open(fileobj=proces.stdin, mode="w|") as archief:
                archief.add(programma, arcname=naam_in_gast)
                archief.add(controle, arcname="controle")
                if dienst == "multica":
                    archief.add(proef, arcname="proef")
            proces.stdin.close()
            proces.stdin = None
            uit, _ = proces.communicate(timeout=70)
        except BaseException:
            sp.run(["docker", "rm", "-f", naam], check=False, stdout=sp.DEVNULL, stderr=sp.DEVNULL)
            raise
        if proces.returncode:
            if dienst == "multica":
                for regel in uit.decode(errors="ignore").splitlines():
                    if "probe_test.go:" in regel:
                        print(regel.strip())
            raise RuntimeError(f"procescode {proces.returncode}")
    if dienst == "multica":
        if b"--- PASS: TestMulticaCLI" not in uit:
            raise RuntimeError("Leesproef overgeslagen")
        uit = next(r[8:] for r in uit.splitlines() if r.startswith(b"LDS-LAB "))
    rapport = json.loads(uit)
    with programma.open("rb") as f:
        controlegetal = hashlib.file_digest(f, "sha256").hexdigest()
    if rapport["provider"] != dienst or rapport["digest"] != controlegetal:
        raise RuntimeError("Onjuiste identiteit")
    (resultaat / f"{dienst}.json").write_text(json.dumps(rapport, indent=2) + "\n")
    print(f"{dienst} {rapport['version']} · versie en hulp gelezen zonder netwerk, profiel of project", flush=True)
    if dienst == "multica":
        print("Twee agentvermeldingen, één melding en weigering na intrekking op de lokale simulator.")


def main():
    os.umask(0o077)
    resultaat.mkdir(parents=True, exist_ok=True)
    print("Netwerkloze CLI-proef met " + image, flush=True)
    controle = bouw("lds-meetkoppeling", ["build", "./cmd/koppeling"])
    proef = bouw("lds-meetproef", ["test", "-c", "./internal/runtimecheck"])
    fouten = 0
    for dienst in sys.argv[1:] or diensten:
        if dienst not in diensten:
            sys.exit("Onbekende dienst")
        programma = os.environ.get("LDS_EXEC_" + dienst.upper())
        if not programma and dienst == "multica":
            programma = keten / "bin" / "multica"
        (resultaat / f"{dienst}.json").unlink(missing_ok=True)
        if not programma:
            print(dienst, "BLOCKED · geen gecontroleerd programma opgegeven")
            continue
        try:
            uitvoer(dienst, Path(programma).resolve(strict=True), controle, proef)
        except (ValueError, RuntimeError, OSError, sp.SubprocessError) as fout:
            reden = str(fout) if isinstance(fout, RuntimeError) else type(fout).__name__
            print(dienst, "BLOCKED · meting mislukt", reden)
            fouten += 1
    if fouten:
        sys.exit("Een of meer opgegeven programma's konden niet worden gemeten.")
    print("Alle opgegeven programma’s gemeten. Geen AI-aanvragen verzonden.")


if __name__ == "__main__":
    main()
