#!/usr/bin/env python3
"""Bouw de werkelijke voorganger uit de lokale geschiedenis voor de wisselproef."""

import os
from pathlib import Path
import subprocess as sp
import tarfile
import tempfile

versie = "0d8b19ce13dec75210bc17c5d6a650221b17552b"
keten = Path(os.environ["KETEN"]).resolve()
doel = keten / "bin/lds-worker-voorganger"


def bouw():
    if not __debug__ or os.getuid() == 0:
        raise RuntimeError("Gebruik een gewone gebruiker en ingeschakelde controles")
    with tempfile.TemporaryDirectory(dir=keten / "tmp") as pad:
        basis = Path(pad)
        tar = basis / "bron.tar"
        sp.run(
            [
                "git",
                "archive",
                "--format=tar",
                "--output",
                tar,
                versie,
                "cmd/worker",
                "cmd/webapp",
                "internal",
                "go.mod",
                "go.sum",
            ],
            check=True,
        )
        with tarfile.open(tar) as bron:
            bron.extractall(basis, filter="data")
        env = dict(
            os.environ,
            CGO_ENABLED="0",
            GOOS="linux",
            GOARCH="amd64",
            GOAMD64="v1",
            GOPROXY="off",
            GIT_CEILING_DIRECTORIES=str(basis.parent),
        )
        server = basis / "internal/webimage/runtime/lds-web"
        server.parent.mkdir(exist_ok=True, parents=True)
        for programma, bestand in (("webapp", server), ("worker", basis / "worker")):
            sp.run(
                [
                    "go",
                    "build",
                    "-mod=readonly",
                    "-p",
                    "2",
                    "-trimpath",
                    "-buildvcs=false",
                    "-ldflags=-s -w -buildid=",
                    "-o",
                    bestand,
                    "./cmd/" + programma,
                ],
                cwd=basis,
                env=env,
                check=True,
            )
        if sp.check_output([basis / "worker", "version"]).strip() != b"0.1.0":
            raise ValueError("Verkeerde eerdere worker")
        (basis / "worker").replace(doel)
    print("Oorspronkelijke worker 0.1.0 uit", versie, flush=True)


if __name__ == "__main__":
    bouw()
