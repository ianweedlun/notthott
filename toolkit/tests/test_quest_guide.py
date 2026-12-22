"""Quest guide + checklist v1 tests (FEATURES §6.4, PLAN §17).

Synthetic miniatures shaped like the real world v2 / world:polestar /
world:eglink schemas. One real-DB smoke test (skipped when the private
imports are absent) verifies the five §6.4 sample criteria resolve.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from notthott import quest_guide  # noqa: E402
from notthott.server import make_server  # noqa: E402
from test_notthott import make_db  # noqa: E402

V2_BUILD = "1.60.1.69893"
EG_BUILD = "1.60.1.71542"
POLE_BUILD = "1.60.1.71346"

V2_SCHEMA = """
CREATE TABLE quests (
    id INTEGER PRIMARY KEY, title TEXT, level INTEGER, zone INTEGER,
    objective_text TEXT, description TEXT, starts TEXT, ends TEXT,
    giver_npcs TEXT, finisher_npcs TEXT,
    objectives_text_lines TEXT, objectives TEXT, reputation_reward TEXT,
    source_item_id INTEGER, required_source_items TEXT,
    source TEXT NOT NULL, source_commit TEXT NOT NULL,
    target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE npcs (id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT,
    level TEXT, source TEXT NOT NULL, source_commit TEXT NOT NULL,
    target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE objects (id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT,
    quest_ids TEXT, source TEXT NOT NULL, source_commit TEXT NOT NULL,
    target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT, quest_ids TEXT,
    source TEXT NOT NULL, source_commit TEXT NOT NULL,
    target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE quest_relations (
    quest_id INTEGER NOT NULL, relation_type TEXT NOT NULL, related_quest_id INTEGER NOT NULL,
    source TEXT NOT NULL, source_commit TEXT NOT NULL, target_build TEXT NOT NULL,
    retrieved_at TEXT NOT NULL,
    PRIMARY KEY (quest_id, relation_type, related_quest_id));
CREATE TABLE quest_rewards (
    item_id INTEGER NOT NULL, quest_id INTEGER NOT NULL,
    source TEXT NOT NULL, source_commit TEXT NOT NULL, target_build TEXT NOT NULL,
    retrieved_at TEXT NOT NULL, PRIMARY KEY (item_id, quest_id));
CREATE TABLE import_meta (key TEXT PRIMARY KEY, value TEXT,
    source TEXT NOT NULL, source_commit TEXT NOT NULL, target_build TEXT NOT NULL,
    retrieved_at TEXT NOT NULL);
"""

POLE_SCHEMA = """
CREATE TABLE quest (id INTEGER, title TEXT, level INTEGER, min_level INTEGER,
    races INTEGER, classes INTEGER, side INTEGER, xp INTEGER, money_copper INTEGER,
    type INTEGER, zone_area INTEGER, repeatable INTEGER,
    source TEXT NOT NULL, source_version TEXT NOT NULL, target_build TEXT NOT NULL,
    source_commit TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE quest_objective (quest INTEGER, n INTEGER, kind TEXT, target INTEGER,
    count INTEGER, source TEXT NOT NULL, source_version TEXT NOT NULL,
    target_build TEXT NOT NULL, source_commit TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE quest_reward (quest INTEGER, kind TEXT, id INTEGER, count INTEGER,
    source TEXT NOT NULL, source_version TEXT NOT NULL, target_build TEXT NOT NULL,
    source_commit TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE quest_prereq (quest INTEGER, pre INTEGER, mode TEXT, breadcrumb INTEGER,
    source TEXT NOT NULL, source_version TEXT NOT NULL, target_build TEXT NOT NULL,
    source_commit TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE quest_start (quest INTEGER, kind TEXT, id INTEGER,
    source TEXT NOT NULL, source_version TEXT NOT NULL, target_build TEXT NOT NULL,
    source_commit TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE quest_end (quest INTEGER, kind TEXT, id INTEGER,
    source TEXT NOT NULL, source_version TEXT NOT NULL, target_build TEXT NOT NULL,
    source_commit TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE step (quest INTEGER, n INTEGER, id TEXT, action TEXT, target_kind TEXT,
    target INTEGER, count INTEGER, place TEXT, text TEXT, confidence TEXT,
    source TEXT NOT NULL, source_version TEXT NOT NULL, target_build TEXT NOT NULL,
    source_commit TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE npc (id INTEGER, name TEXT, subname TEXT, level_min INTEGER, level_max INTEGER,
    faction_template INTEGER, rank INTEGER, source TEXT NOT NULL, source_version TEXT NOT NULL,
    target_build TEXT NOT NULL, source_commit TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE object (id INTEGER, name TEXT, type INTEGER, source TEXT NOT NULL,
    source_version TEXT NOT NULL, target_build TEXT NOT NULL, source_commit TEXT NOT NULL,
    retrieved_at TEXT NOT NULL);
CREATE TABLE item (id INTEGER, name TEXT, quest_item INTEGER, source TEXT NOT NULL,
    source_version TEXT NOT NULL, target_build TEXT NOT NULL, source_commit TEXT NOT NULL,
    retrieved_at TEXT NOT NULL);
"""

EG_SCHEMA = """
CREATE TABLE quests (quest_id INTEGER PRIMARY KEY, title TEXT, zone_area_id INTEGER,
    objectives_text TEXT, objectives_json TEXT, money INTEGER, next_quest_id INTEGER,
    source TEXT NOT NULL, source_version TEXT NOT NULL, source_commit TEXT NOT NULL,
    target_build TEXT NOT NULL, locale TEXT, collected_on_first TEXT,
    collected_on_last TEXT, retrieved_at TEXT NOT NULL);
"""

VP = ("world:questie", "c" * 40, V2_BUILD, "2026-12-22T00:00:00+00:00")
PP = ("world:polestar", "2026.12.1", POLE_BUILD, "d" * 40, "2026-12-22T00:00:00+00:00")
EP = ("world:eglink", "36695d33", "e" * 40, EG_BUILD, "enUS", "2026-12-01", "2026-12-20",
      "2026-12-22T00:00:00+00:00")
SECRET_STEP_TEXT = "SENTINEL-POLESTAR-PROSE-DO-NOT-QUOTE"


def make_v2(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(V2_SCHEMA)
        for key, value in (("source_commit", "c" * 40), ("target_build", V2_BUILD)):
            conn.execute("INSERT INTO import_meta VALUES (?,?,?,?,?,?)", (key, value, *VP))
        quests = [
            # id, title, level, zone, objective_text, desc, starts, ends, givers, finishers,
            # lines, objectives, rep, source_item, req_items
            (101, "Chain One", 10, 10, "Speak to the chain giver.", "x", "[[201]]", "[[202]]",
             "[201]", "[202]", '["Speak to the chain giver."]', None, None, None, None),
            (102, "Chain Two", 11, 10, "Do chain two.", "x", "[[201]]", "[[202]]",
             "[201]", "[202]", None, None, None, None, None),
            (103, "Chain Three", 12, 10, "Do chain three.", "x", "[[201]]", "[[202]]",
             "[201]", "[202]", None, None, None, None, None),
            (104, "Chain Four", 13, 10, "Do chain four.", "x", "[[201]]", "[[202]]",
             "[201]", "[202]", None, None, None, None, None),
            (105, "Chain Five", 14, 10, "Finish the chain.", "x", "[[201]]", "[[202]]",
             "[201]", "[202]", None, None, None, None, None),
            (200, "Reward Quest", 20, 12, "Bring me three widgets.", "x", "[[201]]", "[[202]]",
             "[201]", "[202]", '["Bring me three widgets."]', None, "[[72, 50]]", None, None),
            (201, "Giver NPC", 20, 12, "Unused.", "x", None, None, "[]", "[]",
             None, None, None, None, None),
            (202, "Finisher NPC", 20, 12, "Unused.", "x", None, None, "[]", "[]",
             None, None, None, None, None),
            (300, "Null Objective Quest", 30, 331, None, None, "[[201]]", "[[202]]",
             "[201]", "[202]", None, "[[null, null, [[401]]]]", None, None, None),
            (400, "Typed Steps Quest", 40, 717, "Slay the dungeon boss.", "x", "[[201]]", "[[202]]",
             "[201]", "[202]", None, None, None, None, None),
            (401, "Dungeon Quest", 41, 717, "Clear the dungeon.", "x", "[[201]]", "[[202]]",
             "[201]", "[202]", None, None, None, None, None),
        ]
        conn.executemany(
            "INSERT INTO quests VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?, ?,?,?,?)",
            [(*q, *VP) for q in quests])
        conn.executemany("INSERT INTO npcs VALUES (?,?,?,?,?, ?,?,?,?)", [
            (201, "Synthetic Giver", 10, "{}", "20", *VP),
            (202, "Synthetic Finisher", 10, "{}", "21", *VP),
            (210, "Synthetic Mob", 10, "{}", "20", *VP),
        ])
        conn.executemany("INSERT INTO items VALUES (?,?,?, ?,?,?,?)", [
            (401, "Synthetic Widget", "[200, 300]", *VP),
        ])
        conn.executemany("INSERT INTO objects VALUES (?,?,?,?,?, ?,?,?,?)", [
            (501, "Synthetic Chest", 12, "{}", "[200]", *VP),
        ])
        rels = [
            (101, "next_in_chain", 102), (102, "next_in_chain", 103),
            (103, "next_in_chain", 104), (104, "next_in_chain", 105),
            (102, "pre_quest_single", 101), (103, "pre_quest_single", 102),
            (104, "pre_quest_single", 103), (105, "pre_quest_single", 104),
        ]
        conn.executemany("INSERT INTO quest_relations VALUES (?,?,?,?,?,?,?)",
                         [(*r, *VP) for r in rels])
        conn.executemany("INSERT INTO quest_rewards VALUES (?,?,?,?,?,?)",
                         [(401, 200, *VP)])
        conn.commit()
    finally:
        conn.close()


def make_polestar(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(POLE_SCHEMA)
        conn.execute("INSERT INTO quest VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                     (200, "Reward Quest", 20, 18, 0, 0, 0, 0, 0, 0, 12, 0, *PP))
        conn.execute("INSERT INTO quest VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                     (300, "Null Objective Quest", 30, 28, 0, 0, 0, 0, 0, 0, 331, 0, *PP))
        conn.executemany("INSERT INTO quest_objective VALUES (?,?,?,?,?, ?,?,?,?,?)", [
            (200, 1, "item", 401, 3, *PP),
            (200, 2, "kill", 210, 5, *PP),
            (300, 1, "item", 401, 1, *PP),
            (400, 1, "kill", 210, 2, *PP),
        ])
        conn.executemany("INSERT INTO quest_reward VALUES (?,?,?,?, ?,?,?,?,?)", [
            (200, "item", 401, 2, *PP),
            (200, "choice", 402, 1, *PP),
            (200, "rep", 72, 150, *PP),
        ])
        conn.executemany("INSERT INTO quest_prereq VALUES (?,?,?,?, ?,?,?,?,?)", [
            (200, 101, "all", 1, *PP),
            (200, 102, "all", None, *PP),
            (300, 101, "any", None, *PP),
        ])
        conn.execute("INSERT INTO quest_start VALUES (?,?,?, ?,?,?,?,?)",
                     (200, "object", 501, *PP))
        conn.execute("INSERT INTO quest_end VALUES (?,?,?, ?,?,?,?,?)",
                     (200, "npc", 202, *PP))
        conn.execute(
            "INSERT INTO step VALUES (?,?,?,?,?,?,?,?,?,?, ?,?,?,?,?)",
            (200, 1, "200:s:1", "accept", "object", 501, None, "Somewhere",
             SECRET_STEP_TEXT, "high", *PP))
        conn.execute(
            "INSERT INTO step VALUES (?,?,?,?,?,?,?,?,?,?, ?,?,?,?,?)",
            (400, 1, "400:s:1", "kill", "npc", 210, 2, "Somewhere",
             SECRET_STEP_TEXT, "high", *PP))
        conn.execute("INSERT INTO npc VALUES (?,?,?,?,?,?,?, ?,?,?,?,?)",
                     (210, "Synthetic Mob", None, 18, 22, 0, 0, *PP))
        conn.execute("INSERT INTO item VALUES (?,?,?,?,?,?,?,?)",
                     (402, "Synthetic Choice", 0, *PP))
        conn.commit()
    finally:
        conn.close()


def make_eglink(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(EG_SCHEMA)
        conn.execute("INSERT INTO quests VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                     (200, "Reward Quest", 12, "EG exact-build objective text.",
                      None, 12345, None, *EP))
        conn.commit()
    finally:
        conn.close()


def make_client(path: str) -> None:
    make_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.execute("CREATE TABLE QuestV2 (ID INTEGER, UniqueBitFlag INTEGER, "
                     "UiQuestDetailsThemeID INTEGER)")
        conn.executemany("INSERT INTO QuestV2 VALUES (?, 0, 0)",
                         [(q,) for q in (101, 102, 103, 104, 105, 200, 300, 400, 401)])
        conn.commit()
    finally:
        conn.close()


class GuideDbMixin:
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.v2 = str(Path(self.tmp.name) / "v2.sqlite")
        self.pole = str(Path(self.tmp.name) / "polestar.sqlite")
        self.eg = str(Path(self.tmp.name) / "eglink.sqlite")
        make_v2(self.v2)
        make_polestar(self.pole)
        make_eglink(self.eg)

    def tearDown(self):
        self.tmp.cleanup()

    def ro(self, path: str) -> sqlite3.Connection:
        conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
        conn.row_factory = sqlite3.Row
        return conn


class BuildGuideTests(GuideDbMixin, unittest.TestCase):
    def test_synthesis_one_value_and_typed_rewards(self):
        v, p, e = self.ro(self.v2), self.ro(self.pole), self.ro(self.eg)
        guide = quest_guide.build_guide(v, 200, polestar=p, eglink=e)
        # EG exact-build text wins; the v2 text is only a drawer alternative.
        self.assertEqual(guide["objective_text"], "EG exact-build objective text.")
        self.assertEqual(guide["provenance"]["objective_text"]["layer"], "world:eglink")
        alts = guide["provenance"]["objective_text"]["alternatives"]
        self.assertEqual([a["value"] for a in alts], ["Bring me three widgets."])
        # Typed structure from Polestar, ordered.
        self.assertEqual(
            [(o["n"], o["kind"], o["target_id"], o["count"]) for o in guide["objectives"]],
            [(1, "item", 401, 3), (2, "kill", 210, 5)])
        self.assertEqual(guide["objectives"][0]["target_name"], "Synthetic Widget")
        self.assertEqual(guide["objectives"][1]["target_name"], "Synthetic Mob")
        # Rewards: polestar item/choice/rep + EG money, one list.
        kinds = {(r["kind"], r["id"]) for r in guide["rewards"]}
        self.assertEqual(kinds, {("item", 401), ("choice", 402), ("rep", 72), ("money", None)})
        money = next(r for r in guide["rewards"] if r["kind"] == "money")
        self.assertEqual((money["count"], money["layer"]), (12345, "world:eglink"))
        self.assertEqual(guide["prerequisites"]["mode"], "all")
        self.assertEqual([q["id"] for q in guide["prerequisites"]["quests"]], [101, 102])
        self.assertEqual(guide["show_on_map_url"], "/zones/12#quest-200")
        self.assertEqual(guide["givers"],
                         [{"kind": "object", "id": 501, "name": "Synthetic Chest",
                           "layer": "world:polestar"}])
        self.assertEqual(guide["finishers"][0]["kind"], "npc")
        self.assertEqual([c["key"] for c in guide["checklist"]],
                         ["quest:200:objective:1", "quest:200:objective:2",
                          "quest:200:turn-in"])

    def test_no_polestar_prose_leaks(self):
        v, p, e = self.ro(self.v2), self.ro(self.pole), self.ro(self.eg)
        guide = quest_guide.build_guide(v, 200, polestar=p, eglink=e)
        self.assertNotIn(SECRET_STEP_TEXT, json.dumps(guide))
        self.assertNotIn(SECRET_STEP_TEXT, quest_guide.render_guide_html(guide))
        self.assertEqual(guide["steps"][0]["action"], "accept")
        self.assertEqual(guide["steps"][0]["target_id"], 501)

    def test_null_objective_text_explicit_state(self):
        v, p = self.ro(self.v2), self.ro(self.pole)
        guide = quest_guide.build_guide(v, 300, polestar=p)
        self.assertEqual(guide["objective_text_state"], "no_objective_text")
        self.assertIsNone(guide["objectives"][0]["text"])
        html = quest_guide.render_guide_html(guide)
        self.assertIn("No objective text", html)
        self.assertIn("Synthetic Widget ×1", html)
        self.assertEqual(guide["prerequisites"]["mode"], "any")

    def test_breadcrumb_chain(self):
        v = self.ro(self.v2)
        guide = quest_guide.build_guide(v, 105)
        self.assertEqual([b["id"] for b in guide["breadcrumb"]], [101, 102, 103, 104])

    def test_v2_only_degrades(self):
        v = self.ro(self.v2)
        guide = quest_guide.build_guide(v, 400)
        self.assertEqual(guide["zone_id"], 717)
        self.assertEqual(guide["objectives"][0]["text"], "Slay the dungeon boss.")
        self.assertEqual(guide["rewards"], [])

    def test_v2_rewards_no_invented_count_pointer_and_provenance(self):
        # RED-07-2/3: v2 quest_rewards has no quantity (never an invented
        # ×1); faction/zone names come from the quest record fields; the
        # guide points at the one Details rewards block instead of
        # re-listing, and guide.rewards provenance carries build + caveat.
        v = self.ro(self.v2)
        fields = {
            "zone_name": "Synthetic Vale",
            "reputation_reward_named": [
                {"faction_id": 72, "faction_name": "Synthetic Faction",
                 "amount": 50}],
        }
        guide = quest_guide.build_guide(v, 200, fields=fields)
        item = next(r for r in guide["rewards"] if r["kind"] == "item")
        self.assertIsNone(item["count"])
        rep = next(r for r in guide["rewards"] if r["kind"] == "rep")
        self.assertEqual(rep["name"], "Synthetic Faction")
        prov = guide["provenance"]["rewards"]
        self.assertEqual(prov["target_build"], V2_BUILD)
        self.assertIn("typed links derived from QuestieDB", prov["caveat"])
        self.assertIn("not from the client export", prov["caveat"])
        html = quest_guide.render_guide_html(guide)
        self.assertIn("listed once, in the Details", html)
        self.assertIn("typed links derived from QuestieDB", html)
        self.assertNotIn("Synthetic Widget", html)
        self.assertNotIn("×1", html)
        self.assertIn("zone page for Synthetic Vale (ID 12)", html)
        self.assertNotIn("(zone page for zone 12;", html)

    def test_polestar_rep_without_name_is_explained(self):
        # RED-07-2 fallback: an unresolved faction ID is never bare.
        v, p, e = self.ro(self.v2), self.ro(self.pole), self.ro(self.eg)
        guide = quest_guide.build_guide(v, 200, polestar=p, eglink=e)
        html = quest_guide.render_guide_html(guide)
        self.assertIn("Reputation with faction 72 (name not resolved): +150", html)

    def test_sample_selection_criteria(self):
        v, p, e = self.ro(self.v2), self.ro(self.pole), self.ro(self.eg)
        samples = quest_guide.select_sample_quests(v, p, e)
        self.assertEqual(samples["item_rewards"]["quest_id"], 200)
        self.assertEqual(samples["chain_ge4"]["quest_id"], 105)
        self.assertEqual(samples["null_objective_text"]["quest_id"], 300)
        self.assertEqual(samples["polestar_typed_steps"]["quest_id"], 400)
        self.assertEqual(samples["dungeon"]["quest_id"], 401)


class GuidePageTests(GuideDbMixin, unittest.TestCase):
    def setUp(self):
        super().setUp()
        self.client = str(Path(self.tmp.name) / "client.sqlite")
        make_client(self.client)
        self.audit = str(Path(self.tmp.name) / "audit.jsonl")
        self.httpd = make_server(
            self.client, self.audit, "127.0.0.1", 0,
            world_db=self.v2, polestar_db=self.pole, eglink_db=self.eg)
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        super().tearDown()

    def _get(self, path: str) -> tuple[int, str]:
        try:
            with urllib.request.urlopen(f"http://127.0.0.1:{self.port}{path}", timeout=5) as r:
                return r.status, r.read().decode()
        except urllib.error.HTTPError as exc:
            return exc.code, exc.read().decode()

    def test_quest_page_has_guide_and_localstorage_checklist(self):
        status, body = self._get("/quests/200")
        self.assertEqual(status, 200)
        self.assertIn('id="guide"', body)
        self.assertIn("Guide &amp; checklist", body)
        self.assertIn("EG exact-build objective text.", body)
        self.assertIn('href="/zones/12#quest-200"', body)
        self.assertIn("Show on map", body)
        self.assertIn("Saved on this device only", body)
        self.assertIn("localStorage", body)
        self.assertIn('id="guide-clear"', body)
        self.assertIn("Clear checklist", body)
        self.assertNotIn(SECRET_STEP_TEXT, body)
        # Losing layer text only inside the provenance drawer.
        drawer = body.split("Where this came from", 1)[1]
        self.assertIn("Other layer (not shown above)", drawer)
        self.assertIn("Bring me three widgets.", drawer)

    def test_zone_page_is_show_on_map_target(self):
        status, body = self._get("/zones/12")
        self.assertEqual(status, 200)
        self.assertIn('id="quest-200"', body)
        self.assertIn("Reward Quest", body)

    def test_api_record_unchanged(self):
        status, body = self._get("/api/v1/quests/200")
        self.assertEqual(status, 200)
        self.assertNotIn('"guide"', body)


REAL_V2 = Path("/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite")
REAL_POLE = Path("/home/ian/notthott-data/world-polestar-2026.12.1.sqlite")
REAL_EG = Path("/home/ian/notthott-data/world-eglink-36695d33.sqlite")
REAL_CLIENT = Path("/home/ian/notthott-data/wowf-1.60.1.71542.sqlite")


@unittest.skipUnless(REAL_V2.exists() and REAL_POLE.exists() and REAL_EG.exists(),
                     "private world imports not present")
class RealSamplesTests(unittest.TestCase):
    def _ro(self, path: Path) -> sqlite3.Connection:
        conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
        conn.row_factory = sqlite3.Row
        return conn

    def test_five_criteria_resolve(self):
        v, p, e = self._ro(REAL_V2), self._ro(REAL_POLE), self._ro(REAL_EG)
        client = self._ro(REAL_CLIENT) if REAL_CLIENT.exists() else None
        samples = quest_guide.select_sample_quests(v, p, e, client)
        self.assertEqual(set(samples), {"item_rewards", "chain_ge4",
                                        "null_objective_text",
                                        "polestar_typed_steps", "dungeon"})
        # Every sample builds a guide without Polestar prose.
        for name, pick in samples.items():
            guide = quest_guide.build_guide(v, pick["quest_id"], polestar=p, eglink=e)
            self.assertEqual(guide["quest_id"], pick["quest_id"], name)
            self.assertTrue(guide["checklist"], name)
        null_guide = quest_guide.build_guide(
            v, samples["null_objective_text"]["quest_id"], polestar=p, eglink=e)
        self.assertEqual(null_guide["objective_text_state"], "no_objective_text")
        chain_guide = quest_guide.build_guide(
            v, samples["chain_ge4"]["quest_id"], polestar=p, eglink=e)
        self.assertGreaterEqual(len(chain_guide["breadcrumb"]), 4)


if __name__ == "__main__":
    unittest.main()
