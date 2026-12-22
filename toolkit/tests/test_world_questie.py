"""World-layer importer tests on a tiny synthetic QuestieDB-shaped fixture.

No real QuestieDB data is used: the Lua files below are hand-written
miniatures in the same on-disk format, plus one deliberately malformed
entry and one invalid-name entry to prove skips are reported, not dropped.
"""

from __future__ import annotations

import contextlib
import io
import json
import sqlite3
import tempfile
import unittest
from pathlib import Path

from notthott import cli as cli_mod
from notthott import world_questie

COMMIT = "0123456789abcdef0123456789abcdef01234567"
RETRIEVED = "2026-12-22T00:00:00+00:00"

QUEST_LUA = """-- synthetic fixture, not real data
QuestieDB.questKeys = {
    ['name'] = 1,
    ['startedBy'] = 2,
    ['finishedBy'] = 3,
    ['requiredLevel'] = 4,
    ['questLevel'] = 5,
    ['objectivesText'] = 8,
    ['preQuestSingle'] = 13,
    ['zoneOrSort'] = 17,
    ['nextQuestInChain'] = 22,
}

QuestieDB.questData = [[return {
[9001] = {"Synthetic Quest",{{111}},{{222}},3,5,nil,nil,{"Do the synthetic thing."},nil,nil,nil,nil,{9000},nil,nil,nil,12,nil,nil,nil,nil,9003},
[9002] = {"Broken Entry", @@@ },
[9003] = {"Followup Quest",nil,{{111}},1,2,nil,nil,{"Then this."},nil,nil,nil,nil,nil,nil,nil,nil,12},
[9004] = {12345,nil,nil,1,1},
}]]
"""

NPC_LUA = """QuestieDB.npcKeys = {
    ['name'] = 1,
    ['minLevelHealth'] = 2,
    ['maxLevelHealth'] = 3,
    ['minLevel'] = 4,
    ['maxLevel'] = 5,
    ['rank'] = 6,
    ['spawns'] = 7,
    ['waypoints'] = 8,
    ['zoneID'] = 9,
    ['questStarts'] = 10,
    ['questEnds'] = 11,
    ['factionID'] = 12,
    ['friendlyToFaction'] = 13,
    ['subName'] = 14,
    ['npcFlags'] = 15,
}

QuestieDB.npcData = [[return {
[111] = {'Synthetic Giver',10,20,5,6,0,{[12]={{1.5,2.5},{3.5,4.5}}},nil,12,{9001},nil,35,"AH",nil,0},
[222] = {'Synthetic Finisher',10,20,7,7,0,nil,nil,12,nil,{9001},35,"AH",nil,0},
}]]
"""

OBJECT_LUA = """QuestieDB.objectKeys = {
    ['name'] = 1,
    ['questStarts'] = 2,
    ['questEnds'] = 3,
    ['spawns'] = 4,
    ['zoneID'] = 5,
    ['factionID'] = 6,
    ['waypoints'] = 7,
}

QuestieDB.objectData = [[return {
[555] = {"Synthetic Object",{9001},nil,{[12]={{9.5,8.5}}},12},
}]]
"""

ITEM_LUA = """QuestieDB.itemKeys = {
    ['name'] = 1,
    ['npcDrops'] = 2,
    ['objectDrops'] = 3,
    ['itemDrops'] = 4,
    ['startQuest'] = 5,
    ['questRewards'] = 6,
    ['flags'] = 7,
    ['foodType'] = 8,
    ['itemLevel'] = 9,
    ['requiredLevel'] = 10,
    ['ammoType'] = 11,
    ['class'] = 12,
    ['subClass'] = 13,
    ['vendors'] = 14,
    ['relatedQuests'] = 15,
}

QuestieDB.itemData = [[return {
[777] = {'Synthetic Item',nil,nil,nil,9003,{9001},nil,nil,10,0,0,4,1},
}]]
"""


def write_fixture(root: Path) -> Path:
    forever = root / "data" / "Forever"
    forever.mkdir(parents=True)
    (forever / "foreverQuestDB.lua").write_text(QUEST_LUA, encoding="utf-8")
    (forever / "foreverNpcDB.lua").write_text(NPC_LUA, encoding="utf-8")
    (forever / "foreverObjectDB.lua").write_text(OBJECT_LUA, encoding="utf-8")
    (forever / "foreverItemDB.lua").write_text(ITEM_LUA, encoding="utf-8")
    return root


def write_client_db(path: Path) -> None:
    conn = sqlite3.connect(str(path))
    try:
        conn.execute("CREATE TABLE QuestV2 (ID INTEGER)")
        conn.execute("CREATE TABLE Creature (ID INTEGER)")
        conn.execute("CREATE TABLE GameObjects (ID INTEGER)")
        conn.execute("CREATE TABLE Item (ID INTEGER)")
        conn.executemany("INSERT INTO QuestV2 VALUES (?)", [(9001,), (9999,)])
        conn.executemany("INSERT INTO Creature VALUES (?)", [(111,), (222,)])
        conn.executemany("INSERT INTO GameObjects VALUES (?)", [(556,)])
        conn.executemany("INSERT INTO Item VALUES (?)", [(777,), (778,)])
        conn.commit()
    finally:
        conn.close()


class WorldQuestieTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.source = write_fixture(self.root / "questiedb")
        self.out = self.root / "world.sqlite"
        self.client = self.root / "client.sqlite"
        write_client_db(self.client)

    def tearDown(self):
        self.tmp.cleanup()

    def _import(self):
        return world_questie.import_world(
            self.source,
            self.out,
            source_commit=COMMIT,
            retrieved_at=RETRIEVED,
            client_db=self.client,
        )

    def test_import_round_trip(self):
        report = self._import()
        self.assertEqual(
            report["counts"],
            {"quests": 2, "npcs": 2, "objects": 1, "items": 1, "quest_relations": 2},
        )
        conn = sqlite3.connect(str(self.out))
        try:
            quest = conn.execute(
                "SELECT title, level, zone, objective_text, giver_npcs,"
                " finisher_npcs, source, source_commit, target_build,"
                " retrieved_at FROM quests WHERE id = 9001"
            ).fetchone()
            self.assertEqual(
                quest,
                (
                    "Synthetic Quest",
                    5,
                    12,
                    "Do the synthetic thing.",
                    "[111]",
                    "[222]",
                    "world:questie",
                    COMMIT,
                    "1.60.1.69893",
                    RETRIEVED,
                ),
            )
            npc = conn.execute(
                "SELECT name, zone, spawns, level FROM npcs WHERE id = 111"
            ).fetchone()
            self.assertEqual(npc[0], "Synthetic Giver")
            self.assertEqual(npc[1], 12)
            self.assertEqual(json.loads(npc[2]), {"12": [[1.5, 2.5], [3.5, 4.5]]})
            self.assertEqual(npc[3], "5-6")

            obj = conn.execute(
                "SELECT name, zone, quest_ids FROM objects WHERE id = 555"
            ).fetchone()
            self.assertEqual(obj, ("Synthetic Object", 12, "[9001]"))

            item = conn.execute(
                "SELECT name, quest_ids FROM items WHERE id = 777"
            ).fetchone()
            self.assertEqual(item, ("Synthetic Item", "[9001, 9003]"))

            relations = conn.execute(
                "SELECT relation_type, related_quest_id FROM quest_relations"
                " WHERE quest_id = 9001 ORDER BY relation_type"
            ).fetchall()
            self.assertEqual(
                relations,
                [("next_in_chain", 9003), ("pre_quest_single", 9000)],
            )

            # Provenance on EVERY table.
            for table in (
                "quests",
                "npcs",
                "objects",
                "items",
                "quest_relations",
                "skipped_rows",
                "import_meta",
            ):
                distinct = conn.execute(
                    f"SELECT DISTINCT source, source_commit, target_build,"
                    f" retrieved_at FROM {table}"
                ).fetchall()
                self.assertEqual(
                    distinct,
                    [("world:questie", COMMIT, "1.60.1.69893", RETRIEVED)],
                    table,
                )
        finally:
            conn.close()

    def test_bad_entries_are_skipped_and_reported(self):
        report = self._import()
        skipped = report["skipped"]
        # 9002 fails to parse; 9004 parses but has no string name.
        self.assertEqual(skipped["total"], 2)
        self.assertEqual(skipped["by_table"], {"quests": 2})
        skipped_ids = {row["entity_id"] for row in skipped["rows"]}
        self.assertEqual(skipped_ids, {9002, 9004})
        conn = sqlite3.connect(str(self.out))
        try:
            rows = conn.execute(
                "SELECT table_name, entity_id FROM skipped_rows ORDER BY entity_id"
            ).fetchall()
            self.assertEqual(rows, [("quests", 9002), ("quests", 9004)])
            # The entry after the broken one still imported (resync works).
            title = conn.execute(
                "SELECT title FROM quests WHERE id = 9003"
            ).fetchone()[0]
            self.assertEqual(title, "Followup Quest")
        finally:
            conn.close()

    def test_coverage_against_client_db(self):
        report = self._import()
        checks = report["coverage"]["checks"]
        self.assertEqual(checks["quests"]["matched"], 1)
        self.assertEqual(checks["quests"]["world_only"], 1)
        self.assertEqual(checks["quests"]["client_only"], 1)
        self.assertEqual(checks["npcs"]["matched"], 2)
        self.assertEqual(checks["objects"]["matched"], 0)
        self.assertEqual(checks["objects"]["client_only"], 1)
        self.assertEqual(checks["items"]["matched"], 1)
        self.assertEqual(checks["items"]["client_count"], 2)

    def test_parser_handles_escapes_and_holes(self):
        payload = (
            "QuestieDB.questData = [[return {\n"
            "[1] = {'It\\'s \"quoted\"',nil,{{2}},-3,4.5},\n"
            "}]]\n"
        )
        entries, skipped = world_questie.parse_data_payload(payload, "questData")
        self.assertEqual(skipped, [])
        self.assertEqual(entries[1][0], "It's \"quoted\"")
        self.assertIsNone(entries[1][1])
        self.assertEqual(entries[1][2], [[2]])
        self.assertEqual(entries[1][3], -3)
        self.assertEqual(entries[1][4], 4.5)

    def test_cli_world_import(self):
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
            rc = cli_mod.main(
                [
                    "world-import",
                    "--source-dir",
                    str(self.source),
                    "--out",
                    str(self.out),
                    "--source-commit",
                    COMMIT,
                    "--retrieved-at",
                    RETRIEVED,
                    "--client-db",
                    str(self.client),
                ]
            )
        self.assertEqual(rc, 0)
        report = json.loads(buf.getvalue())
        self.assertEqual(report["source_commit"], COMMIT)
        self.assertEqual(report["counts"]["quests"], 2)
        self.assertTrue(self.out.exists())


if __name__ == "__main__":
    unittest.main()
