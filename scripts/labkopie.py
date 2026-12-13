#!/usr/bin/env python3
"""Koude back-up van een gemarkeerd lokaal Docker-testvolume, of herstel in een leeg testvolume."""

import argparse
import hashlib
import os
from pathlib import Path
import re
import secrets
import shutil
import stat
import subprocess as sp
import sys


def eis(ok, message):
    if not ok:
        raise ValueError(message)


def lees(p):
    fd = os.open(p, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    try:
        f = os.fstat(fd)
        eis(
            stat.S_ISREG(f.st_mode)
            and not f.st_mode & 0o077
            and f.st_uid == os.getuid(),
            "Kies een eigen afgeschermd bestand met rechten 0600.",
        )
        return os.fdopen(fd, "rb")
    except BaseException:
        os.close(fd)
        raise


def engine(*args):
    return sp.check_output(
        ["docker", *args], text=True, stderr=sp.DEVNULL, timeout=10
    ).strip()


def controleer(store, owner):
    image = os.environ["LDS_IMAGE"]
    eis(
        re.fullmatch(r"lds-[a-z0-9._-]+:[a-zA-Z0-9._-]+", image)
        and not image.endswith(":latest"),
        "Kies een vaste lokale testtag.",
    )
    eis(
        re.fullmatch("lds-[a-z0-9-]{8,70}", owner)
        and re.fullmatch("lds-[a-z0-9-]{8,90}", store),
        "Gebruik de naam en het label van de eigen proef.",
    )
    eis(
        not os.environ.get("DOCKER_CONTEXT") and not os.environ.get("DOCKER_HOST"),
        "Gebruik de lokale standaardengine.",
    )
    eis(
        engine(
            "context", "inspect", "--format", "{{.Endpoints.docker.Host}}"
        ).startswith("unix:"),
        "Alleen de lokale testengine is toegestaan.",
    )
    eis(
        engine(
            "volume", "inspect", store, "--format", '{{index .Labels "lds.eigenaar"}}'
        )
        == owner,
        "Het volume hoort niet bij deze proef.",
    )
    eis(
        not engine("ps", "-q", "--filter", "volume=" + store),
        "Stop eerst alle gebruikers van dit volume.",
    )
    eis(
        engine(
            "image",
            "inspect",
            image,
            "--format",
            '{{index .Config.Labels "org.opencontainers.image.title"}}',
        )
        == "Leon Development Studio",
        "Het geselecteerde image is geen Studio.",
    )
    return engine("image", "inspect", image, "--format", "{{.Id}}")


def actie(keuze, store, owner, sleutel, kopie):
    image = controleer(store, owner)
    with lees(sleutel) as f:
        key = f.read(48)
    eis(re.fullmatch(rb"[A-Za-z0-9_-]{43}\n", key), "Verkeerde sleutelindeling.")
    mode = "readonly" if keuze == "bewaar" else "rw"
    cmd = [
        "docker",
        "run",
        "-i",
        "--rm",
        "--pull=never",
        "--network=none",
        "--read-only",
        "--security-opt=no-new-privileges",
        "--cpus=1",
        "--memory=256m",
        "--pids-limit=40",
        "--cap-drop=ALL",
        "--cap-add=CHOWN",
        "--cap-add=DAC_OVERRIDE",
        "--cap-add=FOWNER",
        "--label",
        "lds.eigenaar=" + owner,
        "--entrypoint=lds-kluis",
        "--mount",
        f"type=volume,source={store},target=/data,volume-nocopy"
        + (",readonly" if mode == "readonly" else ""),
        image,
        keuze,
    ]
    if keuze == "bewaar":
        with kopie.open("xb") as out:
            try:
                sp.run(cmd, input=key, stdout=out, stderr=sp.DEVNULL, check=True)
                out.flush()
                os.fsync(out.fileno())
            except BaseException:
                kopie.unlink(missing_ok=True)
                raise
        with lees(kopie) as f:
            print("SHA-256", hashlib.file_digest(f, "sha256").hexdigest())
    else:
        with (
            lees(kopie) as bron,
            sp.Popen(cmd, stdin=sp.PIPE, stdout=sp.DEVNULL, stderr=sp.DEVNULL) as child,
        ):
            with child.stdin as pipe:
                pipe.write(key)
                shutil.copyfileobj(bron, pipe, length=131072)
            eis(child.wait() == 0, "Herstel geweigerd. Laat het doel uitgeschakeld.")
        print("Kopie teruggezet. Controleer eerst de herstelde installatie.")


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("keuze", choices=("nieuw", "bewaar", "herstel"))
    parser.add_argument("--sleutel", type=Path, required=True)
    parser.add_argument("--kopie", type=Path)
    parser.add_argument("--volume")
    parser.add_argument("--eigenaar")
    args = parser.parse_args()
    if args.keuze == "nieuw":
        with args.sleutel.open("xb") as f:
            f.write((secrets.token_urlsafe(32) + "\n").encode())
            f.flush()
            os.fsync(f.fileno())
        print("Afzonderlijke herstelsleutel aangemaakt.")
    else:
        if not (args.kopie and args.volume and args.eigenaar):
            parser.error(
                "Geef de kopie, het proefvolume en het bijbehorende eigenaarslabel op."
            )
        actie(args.keuze, args.volume, args.eigenaar, args.sleutel, args.kopie)


if __name__ == "__main__":
    try:
        main()
    except ValueError as e:
        sys.exit(str(e))
    except (OSError, sp.SubprocessError, KeyError):
        sys.exit(
            "Kluisopdracht gestopt. Controleer lokale configuratie, volume, sleutel en bestandsrechten."
        )
