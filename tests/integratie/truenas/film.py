#!/usr/bin/env python3
"""Bundel de echte afgeschermde browserbeelden met hun gemeten tijd en Nederlandse ondertitels."""

from pathlib import Path
import os
import json
import re
import subprocess as sp
import textwrap
import hashlib
from datetime import timedelta


def stamp(t):
    return (
        str(timedelta(milliseconds=t)).split(".")[0].zfill(8)
        + "."
        + str(t % 1000).zfill(3)
    )


def film(lab):
    assert __debug__ and lab.resolve() == lab and lab.stat().st_mode & 0o077 == 0
    assert (lab / "omgeving").read_text() == "lds.lokale.app-proef/v1\n"
    bron = (lab / "privaat/filmmap").read_text().strip()
    assert re.fullmatch("privaat/film-[0-9]{13}", bron)
    bron = lab / bron
    assert bron.resolve() == bron
    tijd = json.loads((bron / "tijdlijn.json").read_bytes())
    frames = tijd["frames"]
    onder = tijd["bijschrift"]
    einde = tijd["ms"]
    assert len(frames) >= 42 and len(onder) >= 7 and 11000 < einde < 245000
    regels = ["ffconcat version 1.0"]
    for i, beeld in enumerate(frames):
        assert beeld["pad"] == str(i).zfill(6) + ".jpg"
        p = bron / beeld["pad"]
        assert (
            p.is_file() and not p.is_symlink() and p.read_bytes()[:3] == b"\xff\xd8\xff"
        )
        tot = frames[i + 1]["ms"] if i < len(frames) - 1 else einde
        assert 0 < tot - beeld["ms"] < 4700
        regels.extend(
            ["file " + p.name, "duration " + format((tot - beeld["ms"]) / 1000, ".3f")]
        )
    regels.append("file " + frames[-1]["pad"])
    (bron / "beelden.txt").write_text("\n".join(regels) + "\n")
    vtt = ["WEBVTT", ""]
    for i, z in enumerate(onder):
        tot = onder[i + 1]["ms"] if i < len(onder) - 1 else einde
        assert 0 <= z["ms"] < tot and not re.search("[<>\r\n]", z["tekst"])
        vtt.extend(
            [
                stamp(z["ms"]) + " --> " + stamp(min(tot, z["ms"] + 7500)),
                textwrap.fill(z["tekst"], 58),
                "",
            ]
        )
    film = lab / "meting/Installatie.webm"
    (lab / "meting/Installatie.vtt").write_text("\n".join(vtt) + "\n")
    sp.run(
        [
            "ffmpeg",
            "-nostdin",
            "-v",
            "error",
            "-n",
            "-f",
            "concat",
            "-safe",
            "1",
            "-i",
            "beelden.txt",
            "-vf",
            "fps=10,format=yuv420p",
            "-an",
            "-map_metadata",
            "-1",
            "-c:v",
            "libvpx-vp9",
            "-deadline",
            "good",
            "-cpu-used",
            "5",
            "-threads",
            "2",
            "-row-mt",
            "1",
            "-crf",
            "27",
            "-b:v",
            "0",
            film,
        ],
        check=True,
        cwd=bron,
        timeout=400,
    )
    doc = json.loads(
        sp.check_output(
            [
                "ffprobe",
                "-v",
                "error",
                "-show_entries",
                "format=duration:stream=width,height,codec_name",
                "-of",
                "json",
                film,
            ]
        )
    )
    assert doc["streams"] == [dict(codec_name="vp9", width=1480, height=1000)]
    assert abs(float(doc["format"]["duration"]) - einde / 1000) < 0.35
    (lab / "meting/film.json").write_text(
        json.dumps(
            dict(
                ms=einde,
                beelden=len(frames),
                tekst=len(onder),
                sha256=hashlib.sha256(film.read_bytes()).hexdigest(),
            ),
            indent=2,
        )
        + "\n"
    )
    print(
        len(frames),
        "schermopnamen van de afgeschermde wizard,",
        einde,
        "ms en",
        len(onder),
        "Nederlandse ondertitels gecontroleerd",
    )


if __name__ == "__main__":
    film(Path(os.environ["KETEN"]) / "tmp/truenaslab")
