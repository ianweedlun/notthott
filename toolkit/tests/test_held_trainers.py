"""Tests for Parity Slice 3: Trainers (/trainers, /trainers/{id}, /spells/{id} #taught-by, API).

All fixtures are tiny synthetic SQLite DBs — no real game or world data.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import threading
import unittest
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import urlopen

TOOLKIT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(TOOLKIT))

from notthott import server, trainers_surface  # noqa: E402
from tests.test_notthott import make_db  # noqa: E402


def _make_trainer_client_db(path: Path) -> None:
    """Extend test_notthott.make_db with GlobalStrings, UiMapAssignment, and synthetic spells."""
    make_db(str(path))
    conn = sqlite3.connect(path)
    with conn:
        conn.execute(
            "CREATE TABLE IF NOT EXISTS GlobalStrings ("
            "ID INTEGER PRIMARY KEY, BaseTag TEXT, TagText_lang TEXT, Flags INTEGER)"
        )
        for sid, tag, label in (
            (11135, "FACTION_STANDING_LABEL4", "Neutral"),
            (11136, "FACTION_STANDING_LABEL5", "Friendly"),
            (11137, "FACTION_STANDING_LABEL6", "Honored"),
            (11138, "FACTION_STANDING_LABEL7", "Revered"),
        ):
            conn.execute(
                "INSERT INTO GlobalStrings VALUES (?, ?, ?, 0)", (sid, tag, label)
            )
        conn.execute(
            "CREATE TABLE IF NOT EXISTS UiMapAssignment ("
            "ID INTEGER PRIMARY KEY, UiMapID INTEGER, OrderIndex INTEGER, MapID INTEGER, AreaID INTEGER)"
        )
        conn.execute("INSERT INTO UiMapAssignment VALUES (1, 1429, 0, 0, 12)")

        # Synthetic spells 5001..5108 (5001..5105 for capped trainer 9002; 5002 shared; 5003 empty; 999999 unresolved)
        for sp_id in range(5001, 5109):
            conn.execute(
                "INSERT OR IGNORE INTO SpellName (ID, Name_lang) VALUES (?, ?)",
                (sp_id, f"Synthetic Spell {sp_id}"),
            )
            conn.execute(
                "INSERT OR IGNORE INTO Spell (ID, NameSubtext_lang, Description_lang, AuraDescription_lang) "
                "VALUES (?, 'Rank 1', 'Synthetic spell description.', '')",
                (sp_id,),
            )
    conn.close()


def _make_oracle_v13_trainer_db(
    path: Path,
    *,
    rules_version: str = "1.3",
    surface_states: dict[str, str] | None = None,
) -> None:
    conn = sqlite3.connect(path)
    conn.executescript(
        """
        CREATE TABLE oracle_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
        CREATE TABLE npcs (
            id INTEGER PRIMARY KEY,
            name TEXT,
            name_src TEXT,
            level_min INTEGER,
            level_max INTEGER,
            level_src TEXT,
            zone INTEGER,
            zone_src TEXT,
            subname TEXT,
            subname_src TEXT,
            spawns TEXT,
            spawn_count INTEGER,
            spawn_src TEXT,
            rare_status TEXT,
            rare_src TEXT,
            rare_build TEXT,
            present_in TEXT
        );
        CREATE TABLE objects (id INTEGER PRIMARY KEY, name TEXT);
        CREATE TABLE quests (id INTEGER PRIMARY KEY, title TEXT, givers TEXT, finishers TEXT);
        CREATE TABLE oracle_conflicts (
            kind TEXT NOT NULL,
            entity_id INTEGER NOT NULL,
            field TEXT NOT NULL,
            chosen_layer TEXT NOT NULL,
            chosen_value TEXT,
            chosen_build TEXT,
            other_layer TEXT NOT NULL,
            other_value TEXT,
            other_build TEXT,
            rules_version TEXT NOT NULL
        );
        CREATE TABLE oracle_trainers (
            npc_id INTEGER PRIMARY KEY,
            name_oracle TEXT,
            eg_present INTEGER NOT NULL,
            trainer_type INTEGER,
            tradeskill INTEGER,
            services_count INTEGER,
            sources_players INTEGER,
            last_seen TEXT,
            positions_json TEXT,
            cjber_class TEXT,
            cjber_trainer_index INTEGER,
            cjber_sets_json TEXT,
            rules_version TEXT NOT NULL
        );
        CREATE TABLE oracle_trainer_services (
            npc_id INTEGER NOT NULL,
            spell_id INTEGER NOT NULL,
            rank_text TEXT,
            level INTEGER,
            skill INTEGER,
            skill_rank INTEGER,
            costs_json TEXT,
            entry_sources INTEGER,
            rules_version TEXT NOT NULL,
            PRIMARY KEY (npc_id, spell_id)
        );
        CREATE TABLE oracle_trainer_annotations (
            kind TEXT NOT NULL,
            key_a TEXT NOT NULL,
            key_b INTEGER NOT NULL,
            key_c INTEGER NOT NULL,
            payload_json TEXT NOT NULL,
            derivation TEXT NOT NULL,
            confidence TEXT NOT NULL,
            label TEXT NOT NULL,
            attribution TEXT NOT NULL,
            source_commit TEXT,
            source_build TEXT,
            retrieved_at TEXT,
            rules_version TEXT NOT NULL,
            PRIMARY KEY (kind, key_a, key_b, key_c)
        );
        """
    )
    states = surface_states or {"trainers_eg": "available", "trainers_annot": "available"}
    with conn:
        conn.execute("INSERT INTO oracle_meta VALUES ('rules_version', ?)", (rules_version,))
        conn.execute(
            "INSERT INTO oracle_meta VALUES ('inputs_json', ?)",
            (
                json.dumps(
                    {
                        "eglink": {"build": "1.60.1.71542", "retrieved_at": "2026-12-22T00:00:00Z"},
                        "annot": {"build": "1.60.1.71542", "retrieved_at": "2026-12-22T00:00:00Z"},
                    }
                ),
            ),
        )
        conn.execute(
            "INSERT INTO oracle_meta VALUES ('surface_states_json', ?)",
            (json.dumps(states),),
        )
        conn.execute(
            "INSERT INTO oracle_meta VALUES ('meta_counters_json', ?)",
            (
                json.dumps(
                    {
                        "trainer_eg_count": 3,
                        "trainer_eg_services": 107,
                        "trainer_eg_distinct_spells": 105,
                        "trainer_fee_key5_equal": 7,
                        "trainer_fee_key4_noncomparable": 21,
                    }
                ),
            ),
        )

        # Synthetic NPCs
        for nid, nm in (
            (9001, "Synth EG Only Trainer"),
            (9002, "Synth Overlap Trainer"),
            (9003, "Synth Class Only Trainer"),
            (9004, "Synth Set Only Trainer"),
            (9005, "Synth Empty EG Trainer"),
            (9099, "Synth Non-Trainer NPC"),
        ):
            conn.execute(
                "INSERT INTO npcs (id, name, name_src, present_in) VALUES (?, ?, 'oracle', 'client')",
                (nid, nm),
            )

        pos_json = json.dumps([{"uiMap": 1429, "mapX": 0.411, "mapY": 0.6595, "worldX": -9466, "worldY": 109}])
        conn.execute(
            "INSERT INTO oracle_trainers VALUES (9001, 'Synth EG Only Trainer', 1, 0, 0, 2, 1, '2026-12-19', ?, NULL, NULL, NULL, ?)",
            (pos_json, rules_version),
        )
        conn.execute(
            "INSERT INTO oracle_trainers VALUES (9002, 'Synth Overlap Trainer', 1, 0, 0, 105, 1, '2026-12-20', ?, 'SYNTH_PALADIN', 2, NULL, ?)",
            (pos_json, rules_version),
        )
        conn.execute(
            "INSERT INTO oracle_trainers VALUES (9003, 'Synth Class Only Trainer', 0, NULL, NULL, NULL, NULL, NULL, NULL, 'SYNTH_DRUID', 0, NULL, ?)",
            (rules_version,),
        )
        conn.execute(
            "INSERT INTO oracle_trainers VALUES (9004, 'Synth Set Only Trainer', 0, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '[1]', ?)",
            (rules_version,),
        )
        conn.execute(
            "INSERT INTO oracle_trainers VALUES (9005, 'Synth Empty EG Trainer', 1, 2, 1, 0, 1, '2026-12-21', ?, NULL, NULL, NULL, ?)",
            (pos_json, rules_version),
        )

        # EG services: 9001 has 5001 (key 4), 5002 (key 5); 9002 has 5001..5105 (105 rows)
        conn.execute(
            "INSERT INTO oracle_trainer_services VALUES (9001, 5001, 'Rank 1', 4, NULL, 0, '{\"4\":100}', 1, ?)",
            (rules_version,),
        )
        conn.execute(
            "INSERT INTO oracle_trainer_services VALUES (9001, 5002, 'Rank 1', 10, NULL, 0, '{\"5\":500}', 1, ?)",
            (rules_version,),
        )
        for sp_id in range(5001, 5106):
            conn.execute(
                "INSERT INTO oracle_trainer_services VALUES (9002, ?, 'Rank 1', 10, NULL, 0, '{\"5\":200}', 1, ?)",
                (sp_id, rules_version),
            )

        # cjber annotations
        cj_common = (
            "server_classicdb",
            "low_server_derived",
            "server_derived_cmangos_forever_adjusted",
            "cjber (GPL-3.0-or-later; CMaNGOS classic-db server-derived)",
            "109698d4",
            "1.60.1.71542",
            "2026-12-22T00:00:00+00:00",
            rules_version,
        )
        conn.execute(
            "INSERT INTO oracle_trainer_annotations VALUES ('class_spell', 'SYNTH_PALADIN', 5002, 267, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
            (json.dumps({"class_name": "SYNTH_PALADIN", "spell_id": 5002, "level": 10, "fee_copper": 500, "skill_line": 267}), *cj_common),
        )
        conn.execute(
            "INSERT INTO oracle_trainer_annotations VALUES ('class_spell', 'SYNTH_DRUID', 5004, 574, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
            (json.dumps({"class_name": "SYNTH_DRUID", "spell_id": 5004, "level": 8, "fee_copper": 200, "skill_line": 574}), *cj_common),
        )
        conn.execute(
            "INSERT INTO oracle_trainer_annotations VALUES ('trainer_set', '1', 1, 0, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
            (json.dumps({"set_id": 1, "npc_ids": [9004]}), *cj_common),
        )
        conn.execute(
            "INSERT INTO oracle_trainer_annotations VALUES ('recipe_trainer_set', '5002', 5002, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
            (json.dumps({"spell_id": 5002, "trainer_set_id": 1}), *cj_common),
        )
        conn.execute(
            "INSERT INTO oracle_trainer_annotations VALUES ('recipe_trainer_set', '999999', 999999, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
            (json.dumps({"spell_id": 999999, "trainer_set_id": 1}), *cj_common),
        )
        conn.execute(
            "INSERT INTO oracle_trainer_annotations VALUES ('trainer_fee', '5002', 5002, 0, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
            (json.dumps({"spell_id": 5002, "fee_copper": 50, "required_base_skill": 15, "required_level": 5}), *cj_common),
        )
        conn.execute(
            "INSERT INTO oracle_trainer_annotations VALUES ('trainer_fee', '999999', 999999, 0, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
            (json.dumps({"spell_id": 999999, "fee_copper": 75, "required_base_skill": 25, "required_level": 10}), *cj_common),
        )
        conn.execute(
            "INSERT INTO oracle_trainer_annotations VALUES ('trainer_ability', '9004', 9004, 5001, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
            (json.dumps({"npc_id": 9004, "required_spell_id": 5001}), *cj_common),
        )
    conn.close()


class TrainersSurfaceTests(unittest.TestCase):
    def _start_server(self, client_db: Path, oracle_db: Path | None):
        audit = str(client_db.parent / "corrections.jsonl")
        log = str(client_db.parent / "access.jsonl")
        httpd = server.make_server(
            str(client_db),
            audit,
            "127.0.0.1",
            0,
            log_path=log,
            oracle_db=str(oracle_db) if oracle_db else None,
        )
        port = httpd.server_address[1]
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        return httpd, port, thread

    def _get(self, port: int, path: str) -> tuple[int, str]:
        try:
            with urlopen(f"http://127.0.0.1:{port}{path}", timeout=5) as resp:
                return resp.status, resp.read().decode("utf-8")
        except HTTPError as exc:
            body = exc.read().decode("utf-8")
            exc.close()
            return exc.code, body

    def test_trainers_index_record_spell_parity_and_two_tier_separation(self):
        with tempfile.TemporaryDirectory() as tmp:
            tdir = Path(tmp)
            cdb = tdir / "client.sqlite"
            odb = tdir / "oracle.sqlite"
            _make_trainer_client_db(cdb)
            _make_oracle_v13_trainer_db(odb)
            httpd, port, thread = self._start_server(cdb, odb)
            try:
                # 1. /api/v1/trainers union + groups + two-tier separation
                st, body = self._get(port, "/api/v1/trainers?page=1&page_size=50")
                self.assertEqual(st, 200)
                idx = json.loads(body)
                self.assertEqual(idx["kind"], "trainer_index")
                self.assertEqual(idx["total"], 5)
                self.assertEqual(idx["groups"]["recorded"], 3)
                self.assertEqual(idx["groups"]["class_trainers"], 2)
                self.assertEqual(idx["groups"]["trainer_sets"]["sets"], 1)
                self.assertEqual(idx["groups"]["trainer_sets"]["npcs"], 1)
                self.assertEqual(idx["groups"]["cjber_union"], 3)
                self.assertEqual(idx["groups"]["eg_cjber_overlap"], 1)
                # Verify EG-only row carries no cjber confidence; cjber row carries exact label
                by_id = {r["npc_id"]: r for r in idx["rows"]}
                self.assertIsNone(by_id[9001]["cjber_confidence"])
                self.assertEqual(by_id[9003]["cjber_confidence"], "server-derived, low confidence")
                self.assertEqual(by_id[9002]["layers"], ["world:eglink", "annot:cjber"])

                # 2. /trainers HTML renders three separated sections + attributions + build gap
                st, html = self._get(port, "/trainers")
                self.assertEqual(st, 200)
                self.assertIn("Two layers, never merged", html)
                self.assertIn(trainers_surface.EG_ATTRIBUTION, html)
                self.assertIn("server-derived, low confidence", html)
                self.assertIn("1.60.1.71542", html)
                self.assertIn("unresolved spell id 999999", html)
                self.assertIn("/trainers/9001", html)
                self.assertIn("/trainers/9003", html)
                self.assertIn("/trainers/9004", html)

                # 3. /trainers/9002 (EG + cjber overlap, capped at 100)
                st, t9002_json_raw = self._get(port, "/api/v1/trainers/9002")
                self.assertEqual(st, 200)
                t9002_api = json.loads(t9002_json_raw)
                self.assertEqual(t9002_api["recorded"]["services_count"], 105)
                self.assertEqual(t9002_api["class_trainer"]["class"], "SYNTH_PALADIN")
                self.assertEqual(t9002_api["class_trainer"]["confidence"], "server-derived, low confidence")
                self.assertEqual(t9002_api["recorded"]["services"][0]["costs_decoded"][0]["standing"], "Friendly")

                st, t9002_html = self._get(port, "/trainers/9002")
                self.assertEqual(st, 200)
                self.assertIn("Showing first 100 of 105", t9002_html)
                self.assertIn("Friendly: 2s", t9002_html)
                self.assertIn("different granularity, not a conflict", t9002_html)
                self.assertIn("21 raw key-4 differences", t9002_html)
                self.assertIn('id="eg-recorded"', t9002_html)
                self.assertIn('id="cjber-class"', t9002_html)

                # 4. /trainers/9004 (set + ability + unresolved spell)
                st, t9004_html = self._get(port, "/trainers/9004")
                self.assertEqual(st, 200)
                self.assertIn("unresolved spell id 999999", t9004_html)
                self.assertIn("Requires spell", t9004_html)
                self.assertIn("server-derived, low confidence", t9004_html)

                # 5. /trainers/9005 (0-service EG trainer)
                st, t9005_html = self._get(port, "/trainers/9005")
                self.assertEqual(st, 200)
                self.assertIn("No services recorded for this trainer in EG Link", t9005_html)
                self.assertNotIn("teaches nothing", t9005_html)

                # 6. /spells/5002 #taught-by + /api/v1/spells/5002.taught_by parity
                st, sp5002_raw = self._get(port, "/api/v1/spells/5002")
                self.assertEqual(st, 200)
                sp5002 = json.loads(sp5002_raw)
                self.assertEqual(sp5002["taught_by"]["recorded_count"], 2)
                self.assertEqual(sp5002["taught_by"]["class_count"], 1)
                self.assertEqual(sp5002["taught_by"]["set_count"], 1)
                tiers = {r["tier"] for r in sp5002["taught_by"]["rows"]}
                self.assertEqual(tiers, {"recorded", "cjber_annotation"})

                st, sp5002_html = self._get(port, "/spells/5002")
                self.assertEqual(st, 200)
                self.assertIn('id="taught-by"', sp5002_html)
                self.assertIn("SYNTH_PALADIN", sp5002_html)
                self.assertIn("server-derived, low confidence", sp5002_html)
                self.assertIn("/trainers/9001", sp5002_html)

                # 7. /spells/5108 empty state
                st, sp5108_raw = self._get(port, "/api/v1/spells/5108")
                self.assertEqual(st, 200)
                sp5108 = json.loads(sp5108_raw)
                self.assertEqual(sp5108["taught_by"]["availability"], "empty")
                self.assertIn("taught_by_not_recorded", sp5108["gaps"])

                st, sp5108_html = self._get(port, "/spells/5108")
                self.assertEqual(st, 200)
                self.assertIn("No trainer recorded for this spell in either layer", sp5108_html)

                # 8. /npcs/9001 carries Trainer record link; /npcs/9099 does not
                st, npc9001_html = self._get(port, "/npcs/9001")
                self.assertEqual(st, 200)
                self.assertIn('/trainers/9001', npc9001_html)

                # 9. 404 & 400 states
                st, nf_html = self._get(port, "/trainers/9099")
                self.assertEqual(st, 404)
                self.assertIn("/npcs/9099", nf_html)
                st, nf_api = self._get(port, "/api/v1/trainers/9099")
                self.assertEqual(st, 404)
                self.assertEqual(json.loads(nf_api)["error"], "trainer_not_found")

                st, bad_param = self._get(port, "/api/v1/trainers?page=0")
                self.assertEqual(st, 400)
                self.assertEqual(json.loads(bad_param)["error"], "invalid_param")
                st, bad_id = self._get(port, "/api/v1/trainers/abc")
                self.assertEqual(st, 400)
                self.assertEqual(json.loads(bad_id)["error"], "invalid_id")
            finally:
                httpd.shutdown()
                httpd.server_close()
                thread.join(timeout=5)

    def test_unavailable_states_v12_and_both_layers_absent(self):
        with tempfile.TemporaryDirectory() as tmp:
            tdir = Path(tmp)
            cdb = tdir / "client.sqlite"
            odb_v12 = tdir / "oracle_v12.sqlite"
            odb_unavail = tdir / "oracle_unavail.sqlite"
            _make_trainer_client_db(cdb)
            _make_oracle_v13_trainer_db(odb_v12, rules_version="1.2")
            _make_oracle_v13_trainer_db(
                odb_unavail,
                rules_version="1.3",
                surface_states={"trainers_eg": "unavailable", "trainers_annot": "unavailable"},
            )

            # rules_version < 1.3 -> 503
            httpd, port, thread = self._start_server(cdb, odb_v12)
            try:
                st, body = self._get(port, "/api/v1/trainers")
                self.assertEqual(st, 503)
                self.assertEqual(json.loads(body)["error"], "trainer_layer_unavailable")
                st, _ = self._get(port, "/trainers")
                self.assertEqual(st, 503)
                st, _ = self._get(port, "/api/v1/trainers/9001")
                self.assertEqual(st, 503)
            finally:
                httpd.shutdown()
                httpd.server_close()
                thread.join(timeout=5)

            # Both layers unavailable in surface_states_json -> honest unavailable sentences on /trainers, 503 on API
            httpd, port, thread = self._start_server(cdb, odb_unavail)
            try:
                st, html = self._get(port, "/trainers")
                self.assertEqual(st, 200)
                self.assertIn("Recorded trainer services unavailable", html)
                self.assertIn("Class/profession trainer annotation unavailable", html)
                st, body = self._get(port, "/api/v1/trainers")
                self.assertEqual(st, 503)
            finally:
                httpd.shutdown()
                httpd.server_close()
                thread.join(timeout=5)


if __name__ == "__main__":
    unittest.main()
