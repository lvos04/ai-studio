#!/usr/bin/env python3
"""Protocolgrenzen van de lokale projectworker, zonder netwerk of programmastart."""

import json
import os
from pathlib import Path
import tempfile
import unittest

from scripts import ontwerper as profiel


def regels(*objecten):
    return b"\n".join(json.dumps(obj).encode() for obj in objecten)


class Protocol(unittest.TestCase):
    def setUp(self):
        self.tekst = {
            "title": "Parkrondes",
            "intro": "Tel elke ronde in het park.",
            "accent": "groen",
        }
        self.antwoord = {
            "type": "item.completed",
            "item": {
                "type": "agent_message",
                "text": "```json\n" + json.dumps(self.tekst) + "\n```",
            },
        }
        self.klaar = {"type": "turn.completed"}
        self.lezen = {
            "accepted": False,
            "observation": "Titel wijkt af · Inleiding past · Kleur past",
        }

    def test_definitief_antwoord(self):
        tussen = {
            "type": "item.completed",
            "item": {"type": "reasoning", "text": "ongebruikt"},
        }
        self.assertEqual(
            self.tekst,
            profiel.uitlezen(
                "openai", regels(tussen, self.antwoord, self.klaar), "ontwerp"
            ),
        )
        antwoord = {
            "type": "text",
            "part": {
                "text": json.dumps({"titel": False, "inleiding": True, "kleur": True})
            },
        }
        eind = {"type": "step_finish", "part": {"reason": "stop"}}
        self.assertEqual(
            self.lezen,
            profiel.uitlezen("opencode", regels(antwoord, eind), "tegenlezen"),
        )
        with self.assertRaises(ValueError):
            profiel.uitlezen(
                "opencode",
                regels(antwoord, {"type": "step_finish", "part": {"reason": "length"}}),
                "tegenlezen",
            )

    def test_onvolledig_oordeel_en_fouten_geweigerd(self):
        for fout in (
            {"titel": True, "inleiding": True},
            {"titel": True, "inleiding": True, "kleur": "true"},
            {"titel": True, "inleiding": True, "kleur": True, "score": 16},
        ):
            antwoord = {"type": "text", "part": {"text": json.dumps(fout)}}
            with self.assertRaises(ValueError):
                profiel.uitlezen(
                    "opencode",
                    regels(
                        antwoord, {"type": "step_finish", "part": {"reason": "stop"}}
                    ),
                    "tegenlezen",
                )
        fout = {
            "type": "item.completed",
            "item": {"type": "error", "message": "algemene fout"},
        }
        with self.assertRaises(ValueError):
            profiel.uitlezen(
                "openai", regels(fout, self.antwoord, self.klaar), "ontwerp"
            )

    def test_onvolledig_of_extra_uitvoer_geweigerd(self):
        for stroom in (
            regels(self.antwoord),
            regels(self.antwoord, self.antwoord, self.klaar),
            regels(self.antwoord, {"type": "turn.failed"}, self.klaar),
            regels(
                {"type": "item.started", "item": {"type": "command_execution"}},
                self.antwoord,
                self.klaar,
            ),
            regels(self.antwoord, {"type": "tool_use"}, self.klaar),
        ):
            with self.assertRaises(ValueError):
                profiel.uitlezen("openai", stroom, "ontwerp")

    def test_vreemde_velden_en_markup_geweigerd(self):
        for fout in (
            {"accent": "wit"},
            {"title": "<b>Tekst</b>"},
            {"intro": "Eerste\nnieuwe regel"},
            {"script": ""},
            {"title": " "},
            {"accent": True},
        ):
            with self.assertRaises(ValueError):
                profiel.controleer_antwoord({**self.tekst, **fout}, "ontwerp")
        for fout in (
            {"accepted": "false"},
            {"accepted": 1},
            {"observation": "<img>"},
            {"draft_sha256": "a"},
        ):
            with self.assertRaises(ValueError):
                profiel.controleer_antwoord({**self.lezen, **fout}, "tegenlezen")
        with self.assertRaises(ValueError):
            profiel.lees('{"accepted":false,"accepted":true}')

    def test_identiteit_alleen_uit_eigen_bestand(self):
        with tempfile.TemporaryDirectory(dir=os.environ["TMPDIR"]) as td:
            basis = Path(td)
            pad = basis / "identiteit"
            pad.write_bytes(os.urandom(96))
            pad.chmod(0o600)
            self.assertEqual(profiel.prive(pad), pad.read_bytes())
            ander = basis / "andere"
            ander.symlink_to(pad)
            with self.assertRaises(OSError):
                profiel.prive(ander)
            pad.chmod(0o640)
            with self.assertRaises(ValueError):
                profiel.prive(pad)
            sub = basis / "engine"
            sub.mkdir()
            (sub / "llama-server").symlink_to(pad)
            with self.assertRaises(ValueError):
                profiel.kernbestanden(sub)


if __name__ == "__main__":
    unittest.main(verbosity=2)
