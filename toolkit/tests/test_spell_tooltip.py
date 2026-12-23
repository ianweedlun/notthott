"""Spell tooltip P1.1 first slice: /spells/{id} hero $sN/$xN/cross-spell
resolution + found/resolved/unresolved panel (SPELL-TOOLTIP-BRIEF §4, as
amended by ORACLE rulings 3B, 6C+7B, Q1A, Q2). Record page only."""

from __future__ import annotations

import sqlite3
import sys
import threading
import unittest
import urllib.error
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from test_notthott import make_db  # noqa: E402

from notthott import ask, schema  # noqa: E402
from notthott.server import make_server  # noqa: E402


def _add_effects(db_path: str) -> None:
    conn = sqlite3.connect(db_path)
    conn.execute(
        "CREATE TABLE SpellEffect(SpellID INTEGER, EffectIndex INTEGER, "
        "EffectBasePointsF REAL, ScalingClass INTEGER, DifficultyID INTEGER, "
        "EffectChainTargets INTEGER, Effect INTEGER)"
    )
    spells = [
        # 87-shape: two slots, identical Description/AuraDescription
        (87, "", "Attack speed increased by $s1%\r\nMovement speed increased by $s2%",
         "Attack speed increased by $s1%\r\nMovement speed increased by $s2%"),
        # 21992-shape: $s2 $s1 $x1 $27648s1 $d + aura $s1; slot 2 unreferenced zero
        (21992, "", "Deals $s2 damage, reduces resistance by $s1. Affects $x1 targets "
         "for $d at $27648s1%.", "Resistance reduced by $s1."),
        (27648, "", "", "Increases time between attacks by $s1%."),
        # 9101: tokens but no SpellEffect rows at all -> not in export
        (9101, "", "Heals $s1 over $d.", ""),
        # 9102: ambiguous slot within difficulty 0
        (9102, "", "Strikes for $s1.", ""),
        # 9103: difficulty disagreement only -> resolves difficulty-0 value
        (9103, "", "Strikes for $s1.", ""),
        # 9104: scaling slot + referenced zero slot + $s10/$s0 + html payload
        (9104, "", "Scales $s1, zero $s2, tenth $s10, bad $s0 <b>&\"x\"</b>.", ""),
        # 9105: $x arithmetic + lower-confidence bare $x / $x2
        (9105, "", "Hits ${$x1-1} others, bare $x, second $x2.", ""),
    ]
    conn.executemany(
        "INSERT INTO Spell(ID, NameSubtext_lang, Description_lang, AuraDescription_lang) "
        "VALUES (?,?,?,?)", spells)
    conn.executemany(
        "INSERT INTO SpellName(ID, Name_lang) VALUES (?,?)",
        [(sid, f"Fixture {sid}") for sid, *_ in spells])
    effects = [
        (87, 0, 50.0, 0, 0, 0, 128), (87, 1, 25.0, 0, 0, 0, 128),
        (21992, 0, -25.0, 0, 0, 5, 6), (21992, 1, 300.0, 0, 0, 0, 2),
        (21992, 2, 0.0, 0, 0, 0, 64),
        (27648, 0, -20.0, 0, 0, 0, 6),
        (9102, 0, 10.0, 0, 0, 0, 6), (9102, 0, 99.0, 0, 0, 0, 6),
        (9103, 0, 42.0, 0, 0, 0, 6), (9103, 0, 99.0, 0, 1, 0, 6),
        (9104, 0, 10.0, 1, 0, 0, 6), (9104, 1, 0.0, 0, 0, 0, 6),
        (9104, 9, 77.0, 0, 0, 0, 6),
        (9105, 0, 0.0, 0, 0, 6, 6), (9105, 1, 0.0, 0, 0, 3, 6),
    ]
    conn.executemany(
        "INSERT INTO SpellEffect(SpellID, EffectIndex, EffectBasePointsF, ScalingClass, "
        "DifficultyID, EffectChainTargets, Effect) VALUES (?,?,?,?,?,?,?)", effects)
    conn.commit()
    conn.close()


class SpellTooltipUnitTests(unittest.TestCase):
    def setUp(self):
        import tempfile
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        _add_effects(self.db)
        self.conn = schema.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()

    def test_zero_and_negative_resolve(self):
        self.assertEqual(ask.spell_effect_values(self.conn, 9104)["$s2"], "0")
        self.assertEqual(ask.spell_effect_values(self.conn, 21992)["$s1"], "-25")

    def test_multi_digit_slot_and_s0_unresolved(self):
        self.assertEqual(ask.spell_effect_values(self.conn, 9104)["$s10"], "77")
        res = ask.resolve_spell_template(self.conn, 9104, ["$s0"])
        self.assertEqual(res["$s0"]["status"], "unresolved")
        self.assertEqual(res["$s0"]["state"], "slot-absent")

    def test_cross_spell_followed_depth_one(self):
        res = ask.resolve_spell_template(self.conn, 21992, ["$27648s1"])
        self.assertEqual(res["$27648s1"]["status"], "resolved")
        self.assertEqual(res["$27648s1"]["value"], "-20")
        self.assertEqual(res["$27648s1"]["sources"][0]["source_spell"], 27648)
        self.assertEqual(res["$27648s1"]["sources"][0]["via_spell"], 21992)

    def test_x1_d_uppercase(self):
        res = ask.resolve_spell_template(self.conn, 21992, ["$x1", "$d", "$S1"])
        self.assertEqual((res["$x1"]["status"], res["$x1"]["value"]), ("resolved", "5"))
        self.assertEqual(res["$d"]["state"], "duration")
        self.assertEqual(res["$S1"]["state"], "undefined")

    def test_x_uses_effect_the_description_belongs_to(self):
        # 21992 slots 1-2 have chain 0; $x1 must be slot 0's 5, never max/first-nonzero luck.
        res = ask.resolve_spell_template(self.conn, 21992, ["$x1"])
        self.assertEqual(res["$x1"]["sources"][0]["slot"], 0)

    def test_x_lower_confidence_and_arithmetic(self):
        res = ask.resolve_spell_template(self.conn, 9105, ["${$x1-1}", "$x", "$x2"])
        self.assertEqual(res["${$x1-1}"]["value"], "5")
        self.assertEqual(res["$x"]["value"], "6")
        self.assertEqual(res["$x"]["confidence"], "lower")
        self.assertEqual(res["$x2"]["value"], "3")
        self.assertEqual(res["$x2"]["confidence"], "lower")

    def test_ambiguous_within_difficulty0_rejected(self):
        res = ask.resolve_spell_template(self.conn, 9102, ["$s1"])
        self.assertEqual(res["$s1"]["state"], "ambiguous")
        self.assertEqual(res["$s1"]["rows"], 2)

    def test_difficulty0_value_wins_over_other_difficulties(self):
        # Amended fixture #13 (6C+7B): resolve difficulty-0, not ambiguous.
        res = ask.resolve_spell_template(self.conn, 9103, ["$s1"])
        self.assertEqual((res["$s1"]["status"], res["$s1"]["value"]), ("resolved", "42"))

    def test_scaling_rejected(self):
        self.assertNotIn("$s1", ask.spell_effect_values(self.conn, 9104))
        res = ask.resolve_spell_template(self.conn, 9104, ["$s1"])
        self.assertEqual(res["$s1"]["state"], "scales")

    def test_no_effect_rows_not_in_export(self):
        res = ask.resolve_spell_template(self.conn, 9101, ["$s1"])
        self.assertEqual(res["$s1"]["state"], "not-in-export")

    def test_metadata_slot_and_rows(self):
        res = ask.resolve_spell_template(self.conn, 87, ["$s1", "$s2"])
        src = res["$s1"]["sources"][0]
        self.assertEqual((src["slot"], src["rows"]), (0, 1))
        self.assertEqual(res["$s2"]["sources"][0]["slot"], 1)

    def test_slot_absent_when_spell_has_other_slots(self):
        res = ask.resolve_spell_template(self.conn, 87, ["$s9"])
        self.assertEqual(res["$s9"]["state"], "slot-absent")


class SpellTooltipPageTests(unittest.TestCase):
    def setUp(self):
        import tempfile
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        _add_effects(self.db)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self.httpd = make_server(self.db, self.audit, "127.0.0.1", 0, log_path=self.log)
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=5)
        self.tmp.cleanup()

    def _get(self, path: str) -> tuple[int, str]:
        url = f"http://127.0.0.1:{self.port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            body = exc.read().decode()
            exc.close()
            return exc.code, body

    def test_hero_87_fixture(self):
        status, body = self._get("/spells/87")
        self.assertEqual(status, 200)
        self.assertNotIn("$s1", body.split('class="grid"')[0])
        self.assertIn("50", body)
        self.assertEqual(body.count('class="src-chip source-chip"'), 2)
        self.assertIn("2 found · 2 resolved · 0 unresolved", body)
        # identical Description/AuraDescription rendered once in hero
        hero = body.split('class="grid"')[0]
        self.assertEqual(hero.count("Attack speed increased by"), 1)
        self.assertIn("identical to an earlier line — shown once in hero", body)

    def test_hero_21992_fixture_amended_counts(self):
        status, body = self._get("/spells/21992")
        self.assertEqual(status, 200)
        self.assertIn("5 found · 4 resolved · 1 unresolved", body)
        self.assertIn("-20", body)
        self.assertIn("spell 21992 → spell 27648", body)
        self.assertIn("$d", body)
        self.assertIn("not resolved — duration not wired", body)
        hero = body.split('class="grid"')[0]
        self.assertNotIn("$s1", hero)
        self.assertNotIn("$s2", hero)
        self.assertNotIn("$x1", hero)
        self.assertNotIn("$27648s1", hero)
        # slot 2 audit-only: not a hero line, present in panel as unreferenced
        self.assertIn("effect slot 2", body)
        self.assertIn("not referenced by text", body)
        self.assertNotIn("effect slot 2", hero)

    def test_hero_1_fixture_empty_no_panel(self):
        status, body = self._get("/spells/1")
        self.assertEqual(status, 200)
        hero = body.split('class="grid"')[0]
        self.assertIn("empty — present, no text", hero)
        self.assertNotIn("Template variables", body)

    def test_missing_effect_rows_page(self):
        _, body = self._get("/spells/9101")
        self.assertIn("not in export", body)
        self.assertIn("2 found · 0 resolved · 2 unresolved", body)

    def test_ambiguous_slot_page(self):
        _, body = self._get("/spells/9102")
        self.assertIn("not resolved — ambiguous slot (2 rows, values differ)", body)
        self.assertIn("1 found · 0 resolved · 1 unresolved", body)

    def test_panel_counts_distinct_and_repeated_resolves_everywhere(self):
        _, body = self._get("/spells/21992")
        # $s1 occurs in Description and AuraDescription: one panel row for it
        self.assertEqual(body.count('<span class="tok">$s1</span>'), 1)
        hero = body.split('class="grid"')[0]
        self.assertEqual(hero.count("-25"), 2)

    def test_unresolved_has_no_chip(self):
        _, body = self._get("/spells/21992")
        hero = body.split('class="grid"')[0]
        # 5 resolved hero occurrences (s2,s1,x1,cross in desc + s1 in aura) -> 5 chips; $d has none
        self.assertEqual(hero.count('class="src-chip source-chip"'), 5)

    def test_chip_content_includes_build_locale_dbcache(self):
        _, body = self._get("/spells/87")
        self.assertIn("client:SpellEffect.EffectBasePointsF", body)
        self.assertIn("difficulty 0 (base/all)", body)
        self.assertIn("build 1.60.1.71542", body)
        self.assertIn("enUS", body)
        self.assertIn("dbcache applied", body)

    def test_html_escaping(self):
        _, body = self._get("/spells/9104")
        self.assertIn("&lt;b&gt;&amp;", body)
        self.assertNotIn("<b>&\"x\"</b>", body)

    def test_zero_slot_resolves_with_chip(self):
        _, body = self._get("/spells/9104")
        self.assertIn("4 found · 2 resolved · 2 unresolved", body)

    def test_determinism_two_gets_identical_hero_and_panel(self):
        _, a = self._get("/spells/21992")
        _, b = self._get("/spells/21992")
        self.assertEqual(a, b)

    def test_api_unchanged_raw_fields(self):
        import json as _json
        status, body = self._get("/api/v1/spells/87")
        self.assertEqual(status, 200)
        data = _json.loads(body)
        fields = data.get("fields") or data
        text = _json.dumps(fields)
        self.assertIn("$s1", text)
        self.assertNotIn("resolved", text.lower())


if __name__ == "__main__":
    unittest.main()
