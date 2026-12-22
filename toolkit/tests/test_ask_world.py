"""Tests for the deterministic world-entity `*.fact` ask intents (synthetic fixtures).

Client fixture: `make_db` plus QuestV2, AreaTable, and one Thunderfury item.
World fixture: a miniature v2-shaped quests/npcs/objects/items/quest_relations
database, no real export rows. Mirrors the ask-eval-05 world rows.
"""

from __future__ import annotations

import sqlite3
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_notthott import make_db  # noqa: E402
from test_quest_slice import COMMIT, PROV, RETRIEVED, TARGET_BUILD, WORLD_SCHEMA  # noqa: E402
from notthott import ask, schema  # noqa: E402


def make_world_dbs(directory: str) -> tuple[str, str]:
    client_path = str(Path(directory) / "export.sqlite")
    world_path = str(Path(directory) / "world.sqlite")
    make_db(client_path)
    conn = sqlite3.connect(client_path)
    try:
        conn.execute(
            "CREATE TABLE QuestV2 (ID INTEGER, UniqueBitFlag INTEGER, UiQuestDetailsThemeID INTEGER)"
        )
        conn.execute("INSERT INTO QuestV2 VALUES (1, 0, 0)")
        conn.execute(
            "CREATE TABLE AreaTable(ID INTEGER, ZoneName TEXT, AreaName_lang TEXT, "
            "ContinentID INTEGER, ParentAreaID INTEGER, AreaBit INTEGER, "
            "FactionGroupMask INTEGER, Flags_1 INTEGER)"
        )
        conn.executemany(
            "INSERT INTO AreaTable VALUES (?,?,?,?,?,?,?,?)",
            [(44, "RedridgeMountains", "Redridge Mountains", 0, 0, 149, 0, 0)],
        )
        conn.execute(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (19019, 2, 7, 1, 21, 1)"
        )
        conn.execute(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, "
            "OverallQualityID, InventoryType) VALUES "
            "(19019, 'Thunderfury, Blessed Blade of the Windseeker', 'Desc', 80, 60, 5, 21)"
        )
        conn.commit()
    finally:
        conn.close()

    world = sqlite3.connect(world_path)
    try:
        world.executescript(WORLD_SCHEMA)
        for key, value in (
            ("source_commit", COMMIT),
            ("target_build", TARGET_BUILD),
            ("retrieved_at", RETRIEVED),
        ):
            world.execute("INSERT INTO import_meta VALUES (?,?,?,?,?,?)", (key, value, *PROV))
        quests = [
            # id, title, level, zone, objective, description, starts, ends, givers, finishers
            (5, "Jitters' Growling Gut", 20, 44, "Speak with Chef Grual.",
             "Speak with Chef Grual.", "[[288]]", "[[288]]", "[288]", "[288]"),
            (247, "The Hunt Completed", 30, 44, None, None,
             "[[288]]", "[[288]]", "[288]", "[288]"),
            (1641, "The Tome of Divinity", 60, 44, "Read the tome.",
             "Read the tome.", "[[288]]", "[[288]]", "[288]", "[288]"),
            (1642, "The Tome of Divinity (2)", 60, 44, "Read it again.",
             "Read it again.", "[[288]]", "[[288]]", "[288]", "[288]"),
            (1643, "The Tome of Divinity", 60, 44, "Read the third tome.",
             "Read the third tome.", "[[288]]", "[[288]]", "[288]", "[288]"),
        ]
        world.executemany(
            "INSERT INTO quests VALUES (?,?,?,?,?,?,?,?,?,?, ?,?,?,?)",
            [(*quest, *PROV) for quest in quests],
        )
        world.executemany(
            "INSERT INTO npcs VALUES (?,?,?,?,?, ?,?,?,?)",
            [
                (288, "Jitters", 44, '{"44": [[1.0, 2.0]]}', "25", *PROV),
                (3, "Flesh Eater", 44, '{"44": [[3.0, 4.0]]}', "10", *PROV),
            ],
        )
        world.executemany(
            "INSERT INTO objects VALUES (?,?,?,?,?, ?,?,?,?)",
            [
                (31, "Old Lion Statue", 44, '{"44": [[5.0, 6.0]]}', "[5]", *PROV),
                (3265, "", 0, None, "[]", *PROV),
            ],
        )
        world.executemany(
            "INSERT INTO items VALUES (?,?,?, ?,?,?,?)",
            [(777, "Synthetic Item", "[5]", *PROV)],
        )
        world.executemany(
            "INSERT INTO quest_relations VALUES (?,?,?, ?,?,?,?)",
            [(5, "next_in_chain", 247, *PROV)],
        )
        world.commit()
    finally:
        world.close()
    return client_path, world_path


class AskWorldTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db, self.world_db = make_world_dbs(self.tmp.name)
        self.conn = schema.connect(self.db)
        self.world = sqlite3.connect(f"file:{self.world_db}?mode=ro", uri=True)
        self.world.row_factory = sqlite3.Row

    def tearDown(self):
        self.conn.close()
        self.world.close()
        self.tmp.cleanup()

    def _ask(self, query, state=None):
        return ask.ask(self.conn, query, state=state, world_conn=self.world)

    def test_quest5_by_name_default_fields_answered(self):
        result = self._ask("Tell me about quest Jitters' Growling Gut.")
        self.assertEqual(result["intent"], "quest.fact")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["entity"], {"kind": "quest", "id": 5, "name": "Jitters' Growling Gut"})
        self.assertEqual(
            list(result["fields"].keys()),
            ["title", "level", "zone_name", "objective_text", "givers", "finishers"],
        )
        self.assertEqual(result["fields"]["title"], "Jitters' Growling Gut")
        self.assertEqual(result["fields"]["level"], 20)
        self.assertEqual(result["fields"]["zone_name"], "Redridge Mountains")
        self.assertEqual(result["fields"]["objective_text"], "Speak with Chef Grual.")
        self.assertEqual(result["fields"]["givers"]["npcs"][0]["name"], "Jitters")
        self.assertEqual(result["missing"], [])
        self.assertEqual(result["empty_text"], [])
        self.assertIn("target_build", result["world"])

    def test_quest_by_id_level_only(self):
        result = self._ask("What is the level of quest 5?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(list(result["fields"].keys()), ["level"])
        self.assertEqual(result["fields"]["level"], 20)

    def test_null_objective_quest_is_partial(self):
        result = self._ask("Tell me about quest 247.")
        self.assertEqual(result["intent"], "quest.fact")
        self.assertEqual(result["status"], "partial")
        self.assertEqual(result["entity"]["id"], 247)
        self.assertEqual(result["fields"]["title"], "The Hunt Completed")
        self.assertEqual(result["missing"], ["objective_text"])

    def test_objectives_only_cue_reports_missing(self):
        result = self._ask("What are the objectives of quest 247?")
        self.assertEqual(result["status"], "partial")
        self.assertEqual(list(result["fields"].keys()), ["objective_text"])
        self.assertIsNone(result["fields"]["objective_text"])
        self.assertEqual(result["missing"], ["objective_text"])

    def test_client_only_quest_is_partial_with_all_defaults_missing(self):
        result = self._ask("Tell me about quest 1.")
        self.assertEqual(result["intent"], "quest.fact")
        self.assertEqual(result["status"], "partial")
        self.assertEqual(result["entity"]["id"], 1)
        self.assertEqual(
            result["missing"],
            ["title", "level", "zone_name", "objective_text", "givers", "finishers"],
        )

    def test_quest_id_not_present_anywhere_is_not_found(self):
        result = self._ask("Tell me about quest 999.")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "quest_999_not_found")
        self.assertEqual(result["suggestions"], [])

    def test_npc_by_id_default_fields_answered(self):
        result = self._ask("Tell me about NPC 288.")
        self.assertEqual(result["intent"], "npc.fact")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["fields"]["name"], "Jitters")
        self.assertEqual(result["fields"]["level"], "25")
        self.assertEqual(result["fields"]["zone_name"], "Redridge Mountains")
        self.assertTrue(result["fields"]["gives_quests"])
        self.assertEqual(result["missing"], [])

    def test_npc_by_name_level_only(self):
        result = self._ask("What level is NPC Jitters?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(list(result["fields"].keys()), ["level"])
        self.assertEqual(result["fields"]["level"], "25")

    def test_npc_empty_gives_is_present_not_missing(self):
        result = self._ask("Tell me about NPC 3.")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["fields"]["name"], "Flesh Eater")
        self.assertEqual(result["fields"]["gives_quests"], [])
        self.assertEqual(result["fields"]["finishes_quests"], [])
        self.assertEqual(result["missing"], [])

    def test_object_by_id_default_fields(self):
        result = self._ask("Tell me about object 31.")
        self.assertEqual(result["intent"], "object.fact")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["fields"]["name"], "Old Lion Statue")
        self.assertEqual(result["fields"]["zone_name"], "Redridge Mountains")
        self.assertEqual(result["fields"]["zone_id"], 44)
        self.assertEqual(result["missing"], [])

    def test_object_by_name_zone_cue_resolves_after_cue(self):
        result = self._ask("What zone is object Old Lion Statue in?")
        self.assertEqual(result["intent"], "object.fact")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["entity"]["id"], 31)
        self.assertEqual(list(result["fields"].keys()), ["zone_name", "zone_id"])
        self.assertEqual(result["fields"]["zone_name"], "Redridge Mountains")

    def test_empty_name_zone0_object_is_partial(self):
        result = self._ask("Tell me about object 3265.")
        self.assertEqual(result["status"], "partial")
        self.assertEqual(result["fields"]["name"], "")
        self.assertEqual(result["fields"]["zone_id"], 0)
        self.assertEqual(result["empty_text"], ["name"])
        self.assertEqual(result["missing"], ["zone_name"])

    def test_ambiguous_title_substring_returns_candidates(self):
        result = self._ask("Tell me about quest The Tome of Divinity.")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual([c["id"] for c in result["candidates"]], [1641, 1642, 1643])
        self.assertEqual(result["suggestions"], [])

    def test_typo_quest_is_not_found_with_suggestion(self):
        result = self._ask("Tell me about quest Jitters' Growling Gutt.")
        self.assertEqual(result["intent"], "quest.fact")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "quest_not_found")
        self.assertEqual(result["suggestions"], [{"kind": "quest", "id": 5, "name": "Jitters' Growling Gut"}])
        self.assertEqual(result["candidates"], [])

    def test_typo_npc_is_kind_aware_suggestion(self):
        result = self._ask("Tell me about NPC Jitterz.")
        self.assertEqual(result["intent"], "npc.fact")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "npc_not_found")
        self.assertEqual(result["suggestions"], [{"kind": "npc", "id": 288, "name": "Jitters"}])

    def test_unknown_quest_has_no_suggestion(self):
        result = self._ask("Tell me about quest Zzyth's Renderpod.")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "quest_not_found")
        self.assertEqual(result["suggestions"], [])

    def test_two_world_cues_clarify(self):
        result = self._ask("Tell me about quest NPC 288.")
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["intent"], "unknown")
        self.assertEqual(result["reason"], "kind_ambiguous")

    def test_plural_quests_does_not_cue_world_kind(self):
        result = self._ask("What quests are in Redridge Mountains?")
        self.assertEqual(result["intent"], "area")
        self.assertEqual(result["status"], "answered")

    def test_uncued_thunderfury_miss_still_item_suggestion(self):
        result = self._ask("how do I get Thunderfury?")
        self.assertEqual(result["intent"], "item.fact")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["suggestions"], [
            {"kind": "item", "id": 19019, "name": "Thunderfury, Blessed Blade of the Windseeker"}
        ])

    def test_followup_objectives_reuses_quest_session(self):
        first = self._ask("Tell me about quest Jitters' Growling Gut.", state=ask._new_session())
        self.assertEqual(first["status"], "answered")
        self.assertEqual(first["session"]["entity"]["kind"], "quest")
        self.assertEqual(first["session"]["entity"]["id"], 5)
        followup = self._ask("What about its objectives?", state=first["session"])
        self.assertEqual(followup["status"], "answered")
        self.assertEqual(followup["intent"], "quest.fact")
        self.assertEqual(followup["entity"]["id"], 5)
        self.assertEqual(list(followup["fields"].keys()), ["objective_text"])
        self.assertEqual(followup["fields"]["objective_text"], "Speak with Chef Grual.")
        self.assertEqual(followup["session_event"], "followup")
        self.assertEqual(followup["session"]["entity"]["id"], 5)

    def test_world_miss_does_not_commit_or_replace_session(self):
        state = ask._new_session()
        first = self._ask("What is the item level of item 25?", state=state)
        self.assertEqual(first["session"]["entity"]["id"], 25)
        miss = self._ask("Tell me about quest Jitters' Growling Gutt.", state=first["session"])
        self.assertEqual(miss["status"], "not_found")
        self.assertEqual(miss["suggestions"][0]["id"], 5)
        self.assertEqual(miss["session"]["entity"]["kind"], "item")
        self.assertEqual(miss["session"]["entity"]["id"], 25)

    def test_ambiguous_does_not_commit_session(self):
        state = ask._new_session()
        first = self._ask("What is the item level of item 25?", state=state)
        amb = self._ask("Tell me about quest The Tome of Divinity.", state=first["session"])
        self.assertEqual(amb["status"], "ambiguous")
        self.assertEqual(amb["session"]["entity"]["id"], 25)

    def test_world_conn_none_clarifies(self):
        result = ask.ask(self.conn, "Tell me about quest 5.")
        self.assertEqual(result["intent"], "quest.fact")
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["reason"], "world_layer_unavailable")

    def test_world_followup_without_world_conn_clarifies(self):
        state = ask._new_session()
        state["entity"] = {"kind": "quest", "id": 5, "name": "Jitters' Growling Gut"}
        state["last_entity_id"] = 5
        result = ask.ask(self.conn, "What about its objectives?", state=state)
        self.assertEqual(result["intent"], "quest.fact")
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["reason"], "world_layer_unavailable")

    def test_server_view_world_trace_and_candidate_title(self):
        from notthott.server import _ask_view

        view = _ask_view(self.conn, "Tell me about quest Jitters' Growling Gut.", self.world)
        self.assertEqual(view["status"], "answered")
        self.assertIn(f"world · {TARGET_BUILD}", view["trace"])
        self.assertIn("Chef Grual", view["main"])
        miss = _ask_view(self.conn, "Tell me about quest Jitters' Growling Gutt.", self.world)
        self.assertIn("No quest matched", miss["body"])
        self.assertEqual(miss["suggestions"][0]["kind"], "quest")
        amb = _ask_view(self.conn, "Tell me about quest The Tome of Divinity.", self.world)
        self.assertEqual(amb["candidates"][0]["name"], "The Tome of Divinity")


if __name__ == "__main__":
    unittest.main()
