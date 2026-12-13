#!/usr/bin/env python3
"""Bouw alleen de voorganger van de lokale migratieproef uit de Git-bundel."""

import os
from pathlib import Path
import subprocess as sp
import tarfile
import tempfile

from forgejobouw import haal

versie = "c3f27d6a2123d9501da6b599e47038e35dc91259"
k = Path(os.environ["KETEN"]).resolve()
tag = os.environ["LDS_IMAGE"] + "-schema3"


def main():
    if not tag.startswith("lds-") or "/" in tag:
        raise SystemExit("Gebruik een eigen lokale LDS-testtag")
    if sp.run(["docker", "image", "inspect", tag], capture_output=True).returncode == 0:
        raise SystemExit(
            "Deze tag bestaat al. Gebruik de bestaande testversie of kies een eigen LDS_IMAGE."
        )
    with tempfile.TemporaryDirectory(dir=k / "tmp") as pad:
        root = Path(pad) / "bron"
        root.mkdir()
        tar = Path(pad) / "git.tar"
        sp.run(["git", "archive", "--format=tar", "--output", tar, versie], check=True)
        with tarfile.open(tar) as bron:
            bron.extractall(root, filter="data")
        recept = root / "packaging/truenas/maak-image.sh"
        data = recept.read_text()
        # Git metadata ontbreekt na archive. Geef exact dezelfde commit aan het imagelabel door.
        marker = "sha=$(git rev-parse --verify HEAD)"
        if data.count(marker) != 1:
            raise RuntimeError("Verkeerd basisrecept")
        # Alleen het beheerimage wordt gemigreerd. De twee oude workerimages
        # zouden een afgeschreven externe runner vereisen die hier nooit draait.
        regels = data.splitlines()
        beheer = 'docker build --build-arg REVISION="$sha" -t "$LDS_IMAGE" "$ctx"'
        if regels.count(beheer) != 1:
            raise RuntimeError("Beheerimage in de voorganger ontbreekt")
        regels = [
            regel
            for regel in regels[: regels.index(beheer) + 1]
            if "forgejo-runner" not in regel and "lds-proefworker" not in regel
        ]
        # Behoud bij de oude commit ook de oorspronkelijke Git-dienst.
        # Laat de gecontroleerde nieuwe bouw in de eigen bin-map ongemoeid.
        oud = haal(
            k,
            "forgejo-15.0.13-linux-amd64",
            "https://codeberg.org/forgejo/forgejo/releases/download/v15.0.13/forgejo-15.0.13-linux-amd64",
            "6c37fb0e4aa4525391b46c8682fa86c83efa09e1bd9fb90b0acfd6e6e01321ae",
        )
        tekst = ("\n".join(regels) + "\n").replace(marker, "sha=" + versie)
        if tekst.count('"$KETEN/bin/forgejo"') != 3:
            raise RuntimeError("Onbekend pad in het oude bouwrecept")
        recept.write_text(tekst.replace('"$KETEN/bin/forgejo"', '"$LDS_OUDE_SMID"'))
        sp.run(
            ["bash", recept],
            cwd=root,
            env=dict(
                os.environ,
                LDS_IMAGE=tag,
                LDS_OUDE_SMID=str(oud),
                GIT_CEILING_DIRECTORIES=str(root.parent),
            ),
            check=True,
        )
    label = sp.check_output(
        [
            "docker",
            "image",
            "inspect",
            "-f",
            '{{index .Config.Labels "org.opencontainers.image.revision"}}',
            tag,
        ],
        text=True,
    )
    if label.strip() != versie:
        raise RuntimeError("Verschillende bronversies")
    print("Oudere testversie beschikbaar voor de migratieproef")


if __name__ == "__main__":
    main()
