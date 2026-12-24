"""Tests for the reputation overview ask intent (corpus card 7, owner ruling R2)."""

from __future__ import annotations

import json
import sqlite3
import tempfile
import threading
import unittest
import urllib.parse
import urllib.request
from pathlib import Path

import yaml

from notthott import ask, schema, server
from scripts.density_budget import measure_html
from tests.test_openapi_contract import validate_schema
from tests.test_notthott import make_db

TOOLKIT = Path(__file__).resolve().parent.parent


def _make_reputation_dbs(tmpdir: str) -> tuple[str, str]:
    db_path = str(Path(tmpdir) / "export.sqlite")
    make_db(db_path)
    conn = sqlite3.connect(db_path)
    conn.executescript(
        """
        CREATE TABLE IF NOT EXISTS Faction (
            ID INTEGER PRIMARY KEY,
            Name_lang TEXT,
            Description_lang TEXT,
            ReputationIndex INTEGER,
            ParentFactionID INTEGER
        );
        CREATE TABLE IF NOT EXISTS FactionTemplate (
            ID INTEGER PRIMARY KEY,
            Faction INTEGER,
            FactionGroup INTEGER
        );
        INSERT INTO Faction (ID, Name_lang, Description_lang, ReputationIndex, ParentFactionID) VALUES
            (72, 'Stormwind', 'Capital of humanity.', 19, 469),
            (469, 'Alliance', 'The Alliance.', -1, 0),
            (749, 'Hydraxian Waterlords', 'Elementals of Azshara.', 34, 0),
            (576, 'Timbermaw Hold', 'Furbolg tribe.', 31, 0),
            (2745, 'Timbermaw Hold - Unbound Spirit - Enemies', NULL, -1, 0),
            (529, 'Argent Dawn', '', 13, 0);
        INSERT INTO FactionTemplate (ID, Faction, FactionGroup) VALUES
            (11, 72, 1),
            (12, 72, 1),
            (55, 749, 0);
        ALTER TABLE ItemSparse ADD COLUMN MinFactionID INTEGER DEFAULT 0;
        UPDATE ItemSparse SET MinFactionID = 72 WHERE ID = 25;
        """
    )
    conn.commit()
    conn.close()

    oracle_path = str(Path(tmpdir) / "oracle.sqlite")
    oconn = sqlite3.connect(oracle_path)
    oconn.executescript(
        """
        CREATE TABLE oracle_meta (
            key TEXT PRIMARY KEY,
            value TEXT
        );
        INSERT INTO oracle_meta (key, value) VALUES ('rules_version', '1.4');
        CREATE TABLE quests (
            id INTEGER PRIMARY KEY,
            title TEXT,
            level INTEGER,
            zone INTEGER,
            reputation_rewards TEXT,
            reputation_rewards_src TEXT
        );
        CREATE TABLE oracle_conflicts (
            kind TEXT,
            entity_id INTEGER,
            field TEXT,
            chosen_layer TEXT,
            chosen_value TEXT,
            chosen_build TEXT,
            other_layer TEXT,
            other_value TEXT,
            other_build TEXT,
            rules_version TEXT
        );
        INSERT INTO quests (id, title, level, zone, reputation_rewards, reputation_rewards_src) VALUES
            (5, 'Jitters'' Growling Gut', 20, 10, '[{"faction": 47, "amount": 6.25}, {"faction": 72, "amount": 25}]', 'world:questie'),
            (6, 'Bounty on Garrick Padfoot', 5, 12, '[{"faction": 72, "amount": 75}]', 'world:questie'),
            (7, 'Kobold Camp Cleanup', 2, 12, '[{"faction": 72, "amount": 100}]', 'world:questie'),
            (2, 'Sharptalon''s Claw', 30, 331, '[{"faction": 81, "amount": 100}]', 'world:questie'),
            (6804, 'Poisoned Water', 60, 16, '[{"faction": 749, "amount": 100}]', 'world:questie'),
            (999, 'Argent Duty', 55, 139, '[{"faction": 529, "amount": 50}]', 'world:questie');
        INSERT INTO oracle_conflicts (
            kind, entity_id, field, chosen_layer, chosen_value, chosen_build,
            other_layer, other_value, other_build, rules_version
        ) VALUES
            ('quest', 5, 'reputation_rewards', 'world:questie', '[[47,6.25],[72,25]]', '1.60.1.69893', 'world:polestar', '[[72,25]]', '1.60.1.71346', '1.4'),
            ('quest', 6, 'reputation_rewards', 'world:questie', '[[72,75]]', '1.60.1.69893', 'world:polestar', '[[72,150]]', '1.60.1.71346', '1.4'),
            ('quest', 2, 'reputation_rewards', 'world:questie', '[[81,100]]', '1.60.1.69893', 'world:polestar', '[[81,250]]', '1.60.1.71346', '1.4'),
            ('quest', 999, 'reputation_rewards', 'world:questie', '[[529,50]]', '1.60.1.69893', 'world:polestar', '[[529,100]]', '1.60.1.71346', '1.4');
        """
    )
    oconn.commit()
    oconn.close()
    return db_path, oracle_path


class AskReputationUnitTests(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.db_path, self.oracle_path = _make_reputation_dbs(self.tmp.name)
        self.conn = schema.connect(self.db_path)
        self.oconn = sqlite3.connect(f"file:{self.oracle_path}?mode=ro", uri=True)
        self.oconn.row_factory = sqlite3.Row

    def tearDown(self) -> None:
        self.conn.close()
        self.oconn.close()
        self.tmp.cleanup()

    def test_no_faction_named_clarifies_with_candidates(self) -> None:
        for q in ("which faction and what rewards?", "which faction?", "reputation", "reputation overview"):
            res = ask.ask(self.conn, q, oracle_conn=self.oconn)
            self.assertEqual(res["intent"], "reputation", q)
            self.assertEqual(res["status"], "clarify", q)
            self.assertEqual(res["reason"], "faction_not_specified", q)
            self.assertTrue(res["candidates"], q)
            self.assertEqual(res["candidates"][0]["kind"], "faction", q)

    def test_per_faction_conflict_drawer_excludes_agreed_and_unrelated(self) -> None:
        res = ask.ask(self.conn, "Stormwind reputation", oracle_conn=self.oconn)
        self.assertEqual(res["intent"], "reputation")
        self.assertEqual(res["status"], "partial")
        self.assertEqual(res["entity"]["id"], 72)
        self.assertEqual(res["fields"]["rep_quest_count"], 3)
        self.assertEqual(res["fields"]["conflict_count"], 1)
        self.assertEqual(res["fields"]["served_layer"], "world:questie")
        self.assertEqual(res["fields"]["template_rows"], 2)
        self.assertEqual(res["fields"]["item_link_rows"], 1)

        view = res["view"]
        self.assertEqual(view["kind"], "reputation")
        self.assertEqual(view["conflicts_total"], 1)
        # Quest 6 (75 vs 150) is in the drawer; quest 5 (25 vs 25) agreed for Stormwind;
        # quests 2 and 999 belong to other factions and must NEVER appear.
        self.assertEqual([c["quest_id"] for c in view["conflicts"]], [6])
        c6 = view["conflicts"][0]
        self.assertEqual(c6["chosen_layer"], "world:questie")
        self.assertEqual(c6["chosen_amount"], 75)
        self.assertEqual(c6["other_layer"], "world:polestar")
        self.assertEqual(c6["other_amount"], 150)

        rows_by_qid = {r["quest_id"]: r for r in view["rows"]}
        self.assertTrue(rows_by_qid[5]["agreed"])
        self.assertFalse(rows_by_qid[5]["conflict"])
        self.assertTrue(rows_by_qid[7]["agreed"])
        self.assertFalse(rows_by_qid[6]["agreed"])
        self.assertTrue(rows_by_qid[6]["conflict"])

    def test_clean_faction_answers_without_conflicts(self) -> None:
        res = ask.ask(self.conn, "What rewards does Hydraxian Waterlords give?", oracle_conn=self.oconn)
        self.assertEqual(res["intent"], "reputation")
        self.assertEqual(res["status"], "answered")
        self.assertEqual(res["fields"]["rep_quest_count"], 1)
        self.assertEqual(res["fields"]["conflict_count"], 0)
        self.assertEqual(res["view"]["conflicts_total"], 0)
        self.assertEqual(res["view"]["rows"][0]["layer"], "world:questie")
        self.assertTrue(res["view"]["rows"][0]["agreed"])

    def test_honest_partial_when_oracle_missing_or_description_missing(self) -> None:
        res_no_oracle = ask.ask(self.conn, "faction 72", oracle_conn=None)
        self.assertEqual(res_no_oracle["intent"], "reputation")
        self.assertEqual(res_no_oracle["status"], "partial")
        self.assertEqual(res_no_oracle["reason"], "oracle_unavailable")
        self.assertIn("reputation_rewards", res_no_oracle["missing"])

        res_missing_desc = ask.ask(self.conn, "faction 2745", oracle_conn=self.oconn)
        self.assertEqual(res_missing_desc["status"], "partial")
        self.assertIn("description", res_missing_desc["missing"])

        res_empty_desc = ask.ask(self.conn, "Argent Dawn reputation", oracle_conn=self.oconn)
        self.assertEqual(res_empty_desc["status"], "partial")
        self.assertIn("description", res_empty_desc["empty_text"])
        self.assertEqual(res_empty_desc["view"]["conflicts_total"], 1)

    def test_ambiguous_and_not_found_and_requirement_guard(self) -> None:
        amb = ask.ask(self.conn, "Timbermaw reputation", oracle_conn=self.oconn)
        self.assertEqual(amb["intent"], "reputation")
        self.assertEqual(amb["status"], "ambiguous")
        self.assertEqual([c["id"] for c in amb["candidates"]], [576, 2745])

        nf = ask.ask(self.conn, "faction 999999", oracle_conn=self.oconn)
        self.assertEqual(nf["intent"], "reputation")
        self.assertEqual(nf["status"], "not_found")
        self.assertEqual(nf["reason"], "faction_not_found")

        # Requirement archetype must NOT be hijacked by reputation overview.
        req = ask.ask(self.conn, "what reputation is needed for Thunderfury?", oracle_conn=self.oconn)
        self.assertNotEqual(req["intent"], "reputation")


class AskReputationServerAndContractTests(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.db_path, self.oracle_path = _make_reputation_dbs(self.tmp.name)
        self.httpd = server.make_server(
            self.db_path,
            str(Path(self.tmp.name) / "audit.jsonl"),
            host="127.0.0.1",
            port=0,
            oracle_db=self.oracle_path,
            rate_limits={"default": 1000, "search": 1000, "ask": 1000},
        )
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self) -> None:
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=5)
        self.tmp.cleanup()

    def _get(self, path: str) -> tuple[int, str]:
        with urllib.request.urlopen(f"http://127.0.0.1:{self.port}{path}") as resp:
            return resp.status, resp.read().decode("utf-8")

    def test_api_validates_against_openapi_and_ssr_renders_drawer(self) -> None:
        spec = yaml.safe_load((TOOLKIT / "openapi.yaml").read_text("utf-8"))
        schemas = spec["components"]["schemas"]

        for q in ("Stormwind reputation", "Timbermaw reputation", "which faction and what rewards?"):
            st, raw = self._get(f"/api/v1/ask?q={urllib.parse.quote(q)}")
            self.assertEqual(st, 200)
            payload = json.loads(raw)
            validate_schema(payload, "AskResult", schemas)
            if q == "Stormwind reputation":
                self.assertEqual(payload["status"], "partial")
                self.assertEqual(payload["view"]["conflicts_total"], 1)

        st_html, html = self._get(f"/ask?q={urllib.parse.quote('Stormwind reputation')}")
        self.assertEqual(st_html, 200)
        self.assertIn('class="rep-conflicts-drawer"', html)
        self.assertIn("world:questie", html)
        self.assertIn("world:polestar", html)
        self.assertIn("/factions/72", html)
        self.assertIn("/quests/6", html)
        # Unrelated faction quests must not appear on the Stormwind card.
        self.assertNotIn("Sharptalon", html)
        self.assertNotIn("Argent Duty", html)
        density = measure_html(html)
        self.assertLessEqual(density["reading"], 800)
        self.assertGreater(density["hidden_in_closed_details"], 0)

    def test_ask_reputation_heading_hierarchy_and_card_tablewrap(self) -> None:
        import re

        st_html, html = self._get(f"/ask?q={urllib.parse.quote('Stormwind reputation')}")
        self.assertEqual(st_html, 200)
        levels = [int(m) for m in re.findall(r"<h([1-6])\b", html)]
        self.assertGreaterEqual(len(levels), 2)
        self.assertEqual(levels[0], 1)
        for prev, nxt in zip(levels, levels[1:]):
            self.assertLessEqual(nxt, prev + 1, f"Skipped heading level in {levels}")
        self.assertIn("<h2>Quest reputation rewards", html)
        self.assertNotIn("<h3>Quest reputation rewards", html)
        self.assertIn(".card .sources-tablewrap { border: 0; border-radius: 0; background: transparent; }", html)


if __name__ == "__main__":
    unittest.main()
