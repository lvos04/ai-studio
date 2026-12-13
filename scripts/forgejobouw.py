#!/usr/bin/env python3
"""Bouw of installeer de vastgelegde, statische Git-dienst voor het eigen lab."""

import argparse
from hashlib import file_digest
import os
from pathlib import Path, PurePosixPath
import shutil
import subprocess as sp
import tarfile
import tempfile
import urllib.request
import zipfile

versie = "15.0.13+lds.1"
vingerafdruk = "b9efc90f33687a005662d47e6fc025525ce06b218633b6a03d67e28487e8696c"
bron = "forgejo-src-15.0.13.tar.gz"
bron_url = "https://codeberg.org/forgejo/forgejo/releases/download/v15.0.13/" + bron
bron_hash = "1bc3ab087f26103c64441b44a4366e47bb56ea912db3eaaa17f36f239f472150"
# Het bronarchief bevat de assets, gegenereerde Go-bestanden en vendor-map.
# Alleen de drie hieronder genoemde modules worden hierin vervangen.
modules = {
    "github.com/go-chi/chi/v5": (
        "v5.3.2",
        "v5.4.0",
        "1.23",
        "1.24",
        "9ad4c02fc179b71081c86a7166bc871e0a816d5a803da5053ea9ed4cfd97422f",
        "h1:+ufzvFTGKyin26Or5DLrlIDq4ygIDBVcj7oVNeeaYFE=",
        "h1:d1IG7GtKPSjPyBP365PH8sAGVHk3qfB/IhjFNRH1wWM=",
    ),
    "golang.org/x/net": (
        "v0.62.0",
        "v0.64.0",
        "1.26.0",
        "1.26.0",
        "d6118fb0b4e314f520d73c7e3eed71f5442cdeeb49e6ef141b8826f95d5080d7",
        "h1:53ifrhEzp+ONK30skBCpjs0ucZyn/eIpWUhqQQjrFNM=",
        "h1:gOcQcV4PHo2QhD63hJ2d6hB5KrznRWNqYXmFsfIVSWc=",
    ),
    "golang.org/x/crypto": (
        "v0.59.0",
        "v0.60.0",
        "1.26.0",
        "1.26.0",
        "9e6c799df7d9d95a47ca1773ba0d141ca6068059c9169bc79c18fe0e5b5e27a1",
        "h1:ZZMKc4TJTB73XU6H3cfAlI5bOWTnn47DUwAop52Vv/I=",
        "h1:NhOHI5RBk/SM9yMD4GtHS6kNo+dnvAWYDXffMinM6+U=",
    ),
}


def eis(ok, reden):
    if not ok:
        raise ValueError(reden)


def geldig(pad, verwacht=vingerafdruk):
    if pad.is_symlink() or not pad.is_file():
        return False
    with pad.open("rb") as f:
        return file_digest(f, "sha256").hexdigest() == verwacht


def haal(keten, naam, url, verwacht):
    doel = keten / "downloads" / naam
    eis(not doel.is_symlink(), "Een gekoppeld bronbestand is geweigerd.")
    if not doel.exists():
        with tempfile.TemporaryDirectory(dir=keten / "tmp") as pad:
            deel = Path(pad) / "download"
            with (
                urllib.request.urlopen(url, timeout=140) as antwoord,
                deel.open("xb") as f,
            ):
                eis(antwoord.url.startswith("https://"), "Geen versleutelde verbinding")
                shutil.copyfileobj(antwoord, f)
            eis(geldig(deel, verwacht), "Onjuiste controlewaarde van " + naam)
            deel.replace(doel)
    eis(geldig(doel, verwacht), "Afwijkend bronbestand " + naam)
    return doel


def bijwerken(keten, project):
    vendor = project / "vendor"
    metadata = (vendor / "modules.txt").read_text()
    mod = (project / "go.mod").read_text()
    sommen = set((project / "go.sum").read_text().splitlines())
    for module, (oud, nieuw, voor, na, digest, som, modsom) in modules.items():
        kop = f"# {module} {oud}\n## explicit; go {voor}\n"
        eis(
            metadata.count(kop) == mod.count(f"{module} {oud}") == 1,
            "Onverwachte oorspronkelijke module " + module,
        )
        vereist = metadata.split(kop)[1].split("\n#")[0].splitlines()
        eis(
            vereist and all(x == module or x.startswith(module + "/") for x in vereist),
            "Onjuiste pakketlijst",
        )
        bestand = haal(
            keten,
            module.replace("/", "-") + "-" + nieuw + ".zip",
            "https://proxy.golang.org/" + module + "/@v/" + nieuw + ".zip",
            digest,
        )
        doel = vendor / module
        shutil.rmtree(doel)
        doel.mkdir(parents=True)
        prefix = module + "@" + nieuw + "/"
        with zipfile.ZipFile(bestand) as z:
            for info in z.infolist():
                if info.is_dir():
                    continue
                naam = info.filename.removeprefix(prefix)
                rel = PurePosixPath(naam)
                eis(
                    info.filename.startswith(prefix)
                    and not rel.is_absolute()
                    and ".." not in rel.parts,
                    "Onjuist modulepad",
                )
                pakket = str(PurePosixPath(module) / rel.parent)
                if naam not in ("LICENSE", "PATENTS") and not (
                    pakket in vereist
                    and not naam.endswith("_test.go")
                    and rel.suffix in {".go", ".s", ".S", ".c", ".h", ".dat"}
                    or module == "golang.org/x/net"
                    and naam.startswith("publicsuffix/data/")
                ):
                    continue
                uit = doel / rel
                uit.parent.mkdir(parents=True, exist_ok=True)
                with z.open(info) as inp, uit.open("xb") as dst:
                    shutil.copyfileobj(inp, dst)
        eis(
            (doel / "LICENSE").is_file()
            and all((vendor / x).is_dir() for x in vereist),
            "Onvolledige bron van " + module,
        )
        metadata = metadata.replace(kop, f"# {module} {nieuw}\n## explicit; go {na}\n")
        mod = mod.replace(f"{module} {oud}", f"{module} {nieuw}")
        sommen.update([f"{module} {nieuw} {som}", f"{module} {nieuw}/go.mod {modsom}"])
    (vendor / "modules.txt").write_text(metadata)
    (project / "go.mod").write_text(mod)
    (project / "go.sum").write_text("\n".join(sorted(sommen)) + "\n")


def bouw(keten, werk, uit):
    bestand = haal(keten, bron, bron_url, bron_hash)
    project = werk / bron.removesuffix(".tar.gz")
    with tarfile.open(bestand, "r:gz") as t:
        t.extractall(werk, members=(a for a in t if a.name != "."), filter="data")
    eis((project / "VERSION").read_text().strip() == "15.0.13", "Onbekende bronversie")
    bijwerken(keten, project)
    om = {
        **os.environ,
        "GOMAXPROCS": "2",
        "GOMEMLIMIT": "1500MiB",
        "GOWORK": "off",
        "GOOS": "linux",
        "GOARCH": "amd64",
        "GOAMD64": "v1",
        "GOEXPERIMENT": "",
        "GOTOOLCHAIN": "local",
        "GOPROXY": "off",
        "GOFLAGS": "",
        "GOENV": "off",
        "CGO_ENABLED": "0",
    }
    go = keten / "tools/go/bin/go"
    eis(
        sp.check_output([go, "version"], cwd=project, env=om).strip()
        == b"go version go1.26.12 linux/amd64",
        "Gebruik de vastgelegde Go-versie op Linux x86-64.",
    )
    tags = "netgo,osusergo,bindata,timetzdata"
    vlaggen = f"-s -w -buildid= -X main.ReleaseVersion={versie} -X main.Version={versie} -X main.ForgejoVersion={versie} -X main.Tags={tags}"
    sp.run(
        [
            go,
            "build",
            "-mod=vendor",
            "-trimpath",
            "-buildvcs=false",
            "-p",
            "2",
            "-tags",
            tags,
            "-ldflags",
            vlaggen,
            "-o",
            uit,
            ".",
        ],
        check=True,
        cwd=project,
        env=om,
    )
    eis(geldig(uit), "De lokale bouw van de Git-dienst wijkt af.")
    vermelding = sp.check_output(
        [go, "version", "-m", uit], cwd=project, env=om, text=True
    )
    for pad, (_, nieuw, *_) in modules.items():
        eis(
            "\tdep\t" + pad + "\t" + nieuw + "\t" in vermelding,
            "Onbekende module in het gebouwde programma",
        )
    eis("CGO_ENABLED=0" in vermelding, "Geen zelfstandige Linux-bouw")


def installeer(keten, *, pakket=None, archief=None, opnieuw=False):
    bestemming = keten / "bin/forgejo"
    eis(not bestemming.is_symlink(), "Een gekoppelde installatie is geweigerd.")
    if not opnieuw and not archief and pakket is None and geldig(bestemming):
        bestemming.chmod(0o700)
        print("Forgejo · bestaande eigen bouw gecontroleerd")
        return
    with tempfile.TemporaryDirectory(dir=keten / "tmp", prefix="smid-") as pad:
        werk = Path(pad)
        uit = werk / "forgejo"
        if archief:
            from uit_archief import uit_archief

            uit_archief(*archief, uit, vingerafdruk, keten / "tmp")
        elif pakket is not None:
            eis(geldig(pakket), "Ongeldige Git-dienst in het pakket.")
            shutil.copyfile(pakket, uit)
        else:
            bouw(keten, werk, uit)
        eis(geldig(uit), "Installatie van afwijkende Git-dienst geweigerd.")
        uit.chmod(0o700)
        if not geldig(bestemming):
            uit.replace(bestemming)
        else:
            bestemming.chmod(0o700)
    print("Forgejo · gecontroleerde eigen bouw " + versie)


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    groep = parser.add_mutually_exclusive_group()
    groep.add_argument(
        "--opnieuw", action="store_true", help="Herhaal de volledige bronbouw."
    )
    groep.add_argument(
        "--pakket",
        type=Path,
        help="Installeer het lokale bestand uit de gecontroleerde ZIP.",
    )
    args = parser.parse_args()
    try:
        installeer(Path(os.environ["KETEN"]).resolve(), **vars(args))
    except (ValueError, OSError) as exc:
        raise SystemExit("Installatie Git-dienst afgewezen. " + str(exc)) from exc
