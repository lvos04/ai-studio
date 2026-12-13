#!/usr/bin/env python3
"""Bouw de geïsoleerde eenmalige Forgejo-runner uit gecontroleerde broncode."""

import argparse
from hashlib import file_digest
import json
import os
from pathlib import Path
import shutil
import subprocess as sp
import tempfile

versie = "v13.3.0"
pad = "code.forgejo.org/forgejo/runner/v13"
bron = "h1:gBRYwHamdUPBl2c0+Qb7vRgJciwB509j1ATWW+et698="
bronmod = "h1:7ctVhHo5aXA+s1yOru2Qg1DgmGKnzzUkAjS3W/f8YMw="
vingerafdruk = "6c0811d438454fa1bad41a4e354fd564a28e7764dba37f4a67ea820f99d6d14f"
repo = Path(__file__).resolve().parents[1]
keten = Path(os.environ["KETEN"]).resolve()


def sha(p):
    with p.open("rb") as bestand:
        return file_digest(bestand, "sha256").hexdigest()


def controle(ok, tekst):
    if not ok:
        raise RuntimeError(tekst)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--opnieuw",
        action="store_true",
        help="Bouw en controleer ook bij een geldige eerdere uitgave",
    )
    opties = parser.parse_args()
    os.umask(0o077)
    doel = keten / "bin/forgejo-runner"
    if (
        not opties.opnieuw
        and doel.is_file()
        and not doel.is_symlink()
        and sha(doel) == vingerafdruk
    ):
        print("Forgejo Runner · eigen bouw gecontroleerd")
        return
    env = dict(
        os.environ,
        GOWORK="off",
        GOTOOLCHAIN="local",
        GOENV="off",
        GOSUMDB="sum.golang.org",
        GOPROXY="https://proxy.golang.org",
        GOOS="linux",
        GOARCH="amd64",
        GOAMD64="v1",
        CGO_ENABLED="0",
        GOFLAGS="",
        GOMAXPROCS="2",
        GOCACHE=str(keten / "cache/go"),
        GOPATH=str(keten / "cache/gopath"),
        TMPDIR=str(keten / "tmp"),
        HOME=str(keten / "home"),
        PATH=str(keten / "bin") + os.pathsep + os.environ["PATH"],
    )
    for sleutel in (
        "GONOSUMDB",
        "GOPRIVATE",
        "GONOPROXY",
        "GOINSECURE",
        "GOMODCACHE",
        "GOROOT",
    ):
        env.pop(sleutel, None)
    with tempfile.TemporaryDirectory(dir=keten / "tmp") as basis:
        werk = Path(basis)

        def go(*args, cwd=werk):
            return sp.check_output(
                ["go", *args], cwd=cwd, env=env, text=True, timeout=900
            )

        controle(
            go("version").strip() == "go version go1.26.12 linux/amd64",
            "Gebruik de vastgelegde Go-versie op Linux x86-64",
        )
        ontvangen = json.loads(go("mod", "download", "-json", pad + "@" + versie))
        controle(
            ontvangen["Path"] == pad
            and ontvangen["Version"] == versie
            and ontvangen["Sum"] == bron
            and ontvangen["GoModSum"] == bronmod,
            "De uitgave wijkt af van de verwachte bron",
        )
        src = Path(ontvangen["Dir"]).resolve()
        controle(
            src.is_relative_to((keten / "cache/gopath/pkg/mod").resolve()),
            "Onbekende bronmap",
        )
        basislijst = src / "go.sum"
        controle(
            sha(basislijst)
            == "558115b90a77fd8815174c71989e8adc9df31a579a1ea00ad63b06f5064f6c2b",
            "De oorspronkelijke lijst met controlesommen wijkt af",
        )
        shutil.copyfile(repo / "release/runner/runner.mod", werk / "runner.mod")
        (werk / "runner.sum").write_bytes(
            basislijst.read_bytes() + (repo / "release/runner/runner.sum").read_bytes()
        )
        verwacht = {
            "runner.mod": sha(repo / "release/runner/runner.mod"),
            "runner.sum": "da50f2b3baae62a78963adac816d056eaaec0c9eca1149bea5886a68317924d3",
        }
        controle(
            sha(werk / "runner.sum") == verwacht["runner.sum"],
            "Verkeerde gecombineerde modulelijst",
        )
        mod = "-modfile=" + str(werk / "runner.mod")
        go(
            "build",
            mod,
            "-p",
            "2",
            "-mod=readonly",
            "-trimpath",
            "-buildvcs=false",
            "-ldflags=-s -w -X "
            + pad
            + "/internal/pkg/ver.version="
            + versie
            + "-lds.1",
            "-o",
            str(werk / "product"),
            ".",
            cwd=src,
        )
        for naam in ("runner.mod", "runner.sum"):
            controle(
                sha(werk / naam) == verwacht[naam],
                "Onverwachte wijziging in runnerafhankelijkheden",
            )
        controle(
            sha(werk / "product") == vingerafdruk,
            "Afwijkend resultaat van de eigen runnerbouw",
        )
        (werk / "product").chmod(0o700)
        (werk / "product").replace(doel)
    print(
        "Forgejo Runner · eigen bouw 13.3.0-lds.1 met gecontroleerde afhankelijkheden"
    )


if __name__ == "__main__":
    main()
