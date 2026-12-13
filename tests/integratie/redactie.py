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

    def test_gegevens_per_taak(self):
        from unittest.mock import patch

        with tempfile.TemporaryDirectory(dir=os.environ["TMPDIR"]) as td:
            a, b = (Path(td) / x for x in ("ontwerp", "gesprek"))
            a.write_text("bron voor het ontwerp")
            b.write_text("andere bron voor gesprek")
            a.chmod(0o600)
            b.chmod(0o600)
            meting = {"data_sha256": profiel.sha(a), "id": "voorbeeld"}
            env = {"LDS_MATERIAAL": str(a), "LDS_GESPREKSMATERIAAL": str(b)}
            with (
                patch.dict(os.environ, env),
                patch.object(profiel, "lokaal", return_value=dict(meting)),
            ):
                info = profiel.inventariseer("voorbeeld")
                for soort in ("ontwerp", "tegenlezen", "gesprek"):
                    taak = {"profiel": info, "taak": {"soort": soort}}
                    gast, apart = profiel.profiel_voor_gast(taak)
                    self.assertEqual(apart, soort == "gesprek")
                    self.assertEqual(
                        gast["profiel"]["data_sha256"],
                        profiel.sha(profiel.gegevensbestand(apart)),
                    )
                    self.assertNotIn("dialog_sha256", gast["profiel"])
                    self.assertEqual(info["dialog_sha256"], profiel.sha(b))
                    self.assertEqual(info["data_sha256"], profiel.sha(a))
                oud = {"profiel": meting, "taak": {"soort": "gesprek"}}
                self.assertEqual(profiel.profiel_voor_gast(oud), (oud, False))
                b.write_text("vervangen na registratie")
                self.assertNotEqual(
                    profiel.sha(profiel.gegevensbestand(True)), info["dialog_sha256"]
                )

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

    def test_projectantwoord_en_grenzen(self):
        for dienst in ("openai", "opencode"):
            for tekst in ("Kom zaterdag naar de Buurtmarkt!", "De kop van de krant"):
                if dienst == "openai":
                    delen = regels(
                        {
                            "type": "item.completed",
                            "item": {"type": "agent_message", "text": tekst},
                        },
                        self.klaar,
                    )
                else:
                    delen = regels(
                        {"type": "text", "part": {"text": tekst}},
                        {"type": "step_finish", "part": {"reason": "stop"}},
                    )
                self.assertEqual(
                    profiel.uitlezen(dienst, delen, "gesprek"), {"reply": tekst}
                )
        for tekst in (
            "",
            "kort",
            "<h1>Kop</h1>",
            "geen\nregels",
            "x" * 181,
            '{"reply":"tekst"}',
            "a\x00b",
            42,
            None,
        ):
            with self.assertRaises(ValueError):
                profiel.controleer_antwoord({"reply": tekst}, "gesprek")
        with self.assertRaises(ValueError):
            profiel.controleer_antwoord(
                {"reply": "Korte tekst", "tool": "opdracht"}, "gesprek"
            )

    def test_alleen_meegegeven_gesprekscontext(self):
        taak = {
            "soort": "gesprek",
            "project": "Kraampjes",
            "laatste_vraag": "Welke titel?",
            "overig": "buiten-context",
        }
        kort = profiel.vraag(taak)
        self.assertIn("Kraampjes", kort)
        self.assertIn("Welke titel?", kort)
        self.assertNotIn("buiten-context", kort)
        self.assertNotIn("Eerder antwoord", kort)
        lang = profiel.vraag(
            {
                **taak,
                "eerdere_vraag": "Wat doen we?",
                "eerder_antwoord": "Markt organiseren",
            }
        )
        self.assertIn("Wat doen we?", lang)
        self.assertIn("Markt organiseren", lang)

    def test_antwoord_komt_alleen_bij_de_gekoppelde_vraag(self):
        from unittest.mock import patch

        worker = object.__new__(profiel.Worker)
        worker.rol = "audit"
        worker.programma = "openai"
        worker.profiel = {"id": worker.programma}
        verzoek = {
            "schema": profiel.SCHEMA,
            "kind": "gesprek",
            "program": worker.profiel,
            "name": "Zondag",
            "prompt": "Wat zijn de plannen?",
            "commit": "a" * 40,
            "job_id": "vraag",
            "fence": 1,
            "grant": "proef",
            "until": "einde",
        }
        requests = []
        worker.post = lambda pad, data: requests.append((pad, data))
        with patch.object(
            profiel, "lokaal", return_value={"reply": "Een dag op de markt."}
        ) as lokaal:
            worker.werk(verzoek)
            self.assertEqual(
                lokaal.call_args.args[1]["taak"],
                {
                    "soort": "gesprek",
                    "project": "Zondag",
                    "laatste_vraag": "Wat zijn de plannen?",
                },
            )
            self.assertEqual([p for p, _ in requests], ["pulse", "pulse", "result"])
            self.assertEqual(requests[-1][1]["reply"]["question"], verzoek["job_id"])
            self.assertEqual(requests[-1][1]["reply"]["commit"], verzoek["commit"])
            for extra in (
                {"goal": "ander"},
                {"files": {"naam": "inhoud"}},
                {"design": {"title": "naam"}},
                {"delegate": True},
                {"artifact": "bestand"},
                {"requirements": ["andere eis"]},
                {
                    "previous": {
                        "question": "titel",
                        "reply": "Een titel",
                        "extra": True,
                    }
                },
            ):
                with self.assertRaises(ValueError):
                    worker.werk({**verzoek, **extra})
            self.assertEqual(lokaal.call_count, 1)
        with patch.object(profiel, "lokaal", side_effect=profiel.Weigering):
            worker.werk(verzoek)
            self.assertEqual(requests[-1][1]["fault"], "TEST_FAILED")
            self.assertNotIn("reply", requests[-1][1])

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
