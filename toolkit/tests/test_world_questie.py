"""World-layer importer tests on a tiny synthetic QuestieDB-shaped fixture.

No real QuestieDB data is used: the Lua files below are hand-written
miniatures in the same on-disk format, plus one deliberately malformed
entry and one invalid-name entry to prove skips are reported, not dropped.
"""

from __future__ import annotations

import contextlib
import io
import json
import shutil
import sqlite3
import subprocess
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
    ['requiredRaces'] = 6,
    ['objectivesText'] = 8,
    ['objectives'] = 10,
    ['sourceItemId'] = 11,
    ['preQuestGroup'] = 12,
    ['preQuestSingle'] = 13,
    ['zoneOrSort'] = 17,
    ['requiredSourceItems'] = 21,
    ['nextQuestInChain'] = 22,
    ['reputationReward'] = 26,
}

QuestieDB.questData = [[return {
[9001] = {"Synthetic Quest",{{111}},{{222}},3,5,nil,nil,{"Do the synthetic thing."},nil,nil,nil,nil,{9000},nil,nil,nil,12,nil,nil,nil,nil,9003,nil,nil,nil,{{72,25}}},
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
[777] = {'Synthetic Item',nil,nil,nil,9003,{9001},nil,nil,10,0,0,4,1,nil,{9003}},
}]]
"""


# --- Synthetic correction layers + enums (v2) -----------------------------

ENUM_ZONES_LUA = """local _, LibQuestieDB = ...
local constants = LibQuestieDB.Enum
constants.zoneIDs = {
    TEST_ZONE = 12,
}
"""

ENUM_QUESTS_LUA = """local _, LibQuestieDB = ...
local constants = LibQuestieDB.Enum
constants.questFlags = { NONE = 0 }
constants.specialFlags = { NONE = 0, REPEATABLE = 1 }
constants.sortKeys = {
    SPECIAL = -284,
}
"""

ENUM_ICONS_LUA = """local _, LibQuestieDB = ...
local constants = LibQuestieDB.Enum
constants.iconTypes = {
    ICON_TYPE_TALK = 5,
}
"""

ENUM_EXPANSIONS_LUA = """local _, LibQuestieDB = ...
local constants = LibQuestieDB.Enum
constants.raceMaskById = {
    [1] = 1,
    [2] = 2,
    [3] = 4,
}
local classicAlliance = raceMaskById[1] + raceMaskById[3]
constants.byExpansion = {
    Classic = {
        classKeys = { NONE = 0, WARRIOR = 1 },
    },
    Forever = {
        raceKeys = {
            NONE = 0,
            HUMAN = raceMaskById[1],
            ORC = raceMaskById[2],
            ALL_ALLIANCE = classicAlliance,
        },
        npcFlags = { NONE = 0, VENDOR = 4 },
    },
}
"""

LEGACY_QUEST_FIXES_LUA = """local QuestieQuestFixes = QuestieLoader:CreateModule("QuestieQuestFixes")
local QuestieDB = QuestieLoader:ImportModule("QuestieDB")
local ZoneDB = QuestieLoader:ImportModule("ZoneDB")

function QuestieQuestFixes:Load()
    local questKeys = QuestieDB.questKeys
    local zoneIDs = ZoneDB.zoneIDs
    return {
        [9001] = {
            [questKeys.preQuestSingle] = {},
            [questKeys.preQuestGroup_add] = {9000},
            [questKeys.nextQuestInChain] = 0,
        },
        [9003] = {
            [questKeys.objectivesText] = {"Corrected objective."},
            [questKeys.reputationReward] = {{22, 22}},
        },
        --[[[9001] = { -- commented-out entry (block comment)
            [questKeys.name] = "Commented Away",
        },]]
        [9004] = {
            [questKeys.name] = "Rescued Quest",
        },
        [9999] = {
            [questKeys.name] = "Absent Quest",
        },
    }
end

function QuestieQuestFixes:LoadFactionFixes()
    local questKeys = QuestieDB.questKeys
    return {
        [9001] = { [questKeys.name] = "Faction Variant" },
    }
end
"""

GENERATED_REPUTATION_LUA = """local QuestieClassicQuestReputationFixes = QuestieLoader:CreateModule("QuestieClassicQuestReputationFixes")
local QuestieDB = QuestieLoader:ImportModule("QuestieDB")

function QuestieClassicQuestReputationFixes:Load()
    local questKeys = QuestieDB.questKeys
    return {
        [9003] = { [questKeys.reputationReward] = {{11, 11}} },
    }
end
"""

ITEM_START_FIXES_LUA = """local QuestieItemStartFixes = QuestieLoader:CreateModule("QuestieItemStartFixes")
local QuestieDB = QuestieLoader:ImportModule("QuestieDB")

function QuestieItemStartFixes:LoadAutomaticQuestStarts()
    local itemKeys = QuestieDB.itemKeys
    return {
        [777] = { [itemKeys.startQuest] = 9001 },
        [778] = { [itemKeys.startQuest] = 9003 },
    }
end
"""

GENERATED_BASE_QUEST_LUA = """local ForeverBaseQuest = QuestieLoader:CreateModule("ForeverBaseQuest")
local QuestieDB = QuestieLoader:ImportModule("QuestieDB")

function ForeverBaseQuest:Load()
    local questKeys = QuestieDB.questKeys
    return {
        [9003] = { [questKeys.questLevel] = 9 },
        [8888] = { [questKeys.name] = "Absent Generated" },
    }
end
"""

QUEST_TRACES_LUA = """local ForeverQuestTraces = QuestieLoader:CreateModule("ForeverQuestTraces")
local QuestieDB = QuestieLoader:ImportModule("QuestieDB")

function ForeverQuestTraces:Load()
    local questKeys = QuestieDB.questKeys
    return {
        [9001] = {
            [questKeys.reputationReward] = {{47,50}},
            [questKeys.objectivesText_add] = {"Extra line."},
        },
        [9003] = {
            [questKeys.objectivesText] = nil,
        },
        [9004] = {
            [questKeys.reputationReward] = {},
        },
    }
end
"""

AUTHORED_QUEST_FIXES_LUA = """local ForeverQuestFixes = QuestieLoader:CreateModule("ForeverQuestFixes")
local QuestieDB = QuestieLoader:ImportModule("QuestieDB")
local ZoneDB = QuestieLoader:ImportModule("ZoneDB")

function ForeverQuestFixes:Load()
    local questKeys = QuestieDB.questKeys
    local zoneIDs = ZoneDB.zoneIDs
    local raceIDs = QuestieDB.raceKeys
    local sortKeys = QuestieDB.sortKeys
    return {
        [9001] = {
            [questKeys.reputationReward] = {{72,100},{47,10}},
            [questKeys.objectives] = {{{111, nil, Questie.ICON_TYPE_TALK}}, nil, {{777}}},
            [questKeys.sourceItemId] = 777,
            [questKeys.requiredSourceItems] = {777},
            [questKeys.requiredRaces] = raceIDs.HUMAN + raceIDs.ORC,
        },
        [9003] = {
            [questKeys.zoneOrSort] = sortKeys.SPECIAL,
        },
    }
end

function ForeverQuestFixes:LoadDynamic()
    local questKeys = QuestieDB.questKeys
    return {
        [9001] = { [questKeys.name] = "Dynamic Variant" },
    }
end
"""


def write_fixture(root: Path) -> Path:
    forever = root / "data" / "Forever"
    forever.mkdir(parents=True)
    (forever / "foreverQuestDB.lua").write_text(QUEST_LUA, encoding="utf-8")
    (forever / "foreverNpcDB.lua").write_text(NPC_LUA, encoding="utf-8")
    (forever / "foreverObjectDB.lua").write_text(OBJECT_LUA, encoding="utf-8")
    (forever / "foreverItemDB.lua").write_text(ITEM_LUA, encoding="utf-8")
    corrections = root / "src" / "corrections"
    enum_dir = corrections / "enum"
    enum_dir.mkdir(parents=True)
    (enum_dir / "zones.lua").write_text(ENUM_ZONES_LUA, encoding="utf-8")
    (enum_dir / "quests.lua").write_text(ENUM_QUESTS_LUA, encoding="utf-8")
    (enum_dir / "icons.lua").write_text(ENUM_ICONS_LUA, encoding="utf-8")
    (enum_dir / "expansions.lua").write_text(ENUM_EXPANSIONS_LUA, encoding="utf-8")
    legacy = corrections / "Forever" / "legacy"
    legacy.mkdir(parents=True)
    (legacy / "classicQuestFixes.lua").write_text(LEGACY_QUEST_FIXES_LUA, encoding="utf-8")
    (legacy / "classicQuestReputationFixes.lua").write_text(GENERATED_REPUTATION_LUA, encoding="utf-8")
    (legacy / "itemStartFixes.lua").write_text(ITEM_START_FIXES_LUA, encoding="utf-8")
    generated = corrections / "Forever" / "generated"
    generated.mkdir(parents=True)
    (generated / "foreverBaseQuest.lua").write_text(GENERATED_BASE_QUEST_LUA, encoding="utf-8")
    traces = corrections / "Forever" / "traces"
    traces.mkdir(parents=True)
    (traces / "foreverQuestTraces.lua").write_text(QUEST_TRACES_LUA, encoding="utf-8")
    authored = corrections / "Forever"
    (authored / "foreverQuestFixes.lua").write_text(AUTHORED_QUEST_FIXES_LUA, encoding="utf-8")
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
            {
                "quests": 3,
                "npcs": 2,
                "objects": 1,
                "items": 1,
                "quest_relations": 1,
                "quest_rewards": 1,
                "related_quests_items": 1,
                "start_items": 1,
            },
        )
        totals = report["corrections"]["totals_by_entity"]
        self.assertEqual(totals["quests"]["skipped_absent_entity"], 2)
        self.assertEqual(totals["items"]["skipped_absent_entity"], 1)
        self.assertGreaterEqual(totals["quests"]["rows_changed"], 4)
        self.assertIn("zoneIDs", report["corrections"]["enums_loaded"])
        self.assertIn("raceKeys", report["corrections"]["enums_loaded"])
        conn = sqlite3.connect(str(self.out))
        try:
            quest = conn.execute(
                "SELECT title, level, zone, objective_text, giver_npcs,"
                " finisher_npcs, objectives_text_lines, reputation_reward,"
                " source_item_id, required_source_items,"
                " source, source_commit, target_build,"
                " retrieved_at FROM quests WHERE id = 9001"
            ).fetchone()
            # Title is the base name: dynamic/faction providers are skipped.
            self.assertEqual(
                quest,
                (
                    "Synthetic Quest",
                    5,
                    12,
                    "Do the synthetic thing.\nExtra line.",
                    "[111]",
                    "[222]",
                    '["Do the synthetic thing.", "Extra line."]',
                    "[[72, 100], [47, 10]]",
                    777,
                    "[777]",
                    "world:questie",
                    COMMIT,
                    "1.60.1.69893",
                    RETRIEVED,
                ),
            )
            objectives = conn.execute(
                "SELECT objectives FROM quests WHERE id = 9001"
            ).fetchone()[0]
            self.assertEqual(json.loads(objectives), [[[111, None, 5]], None, [[777]]])
            followup = conn.execute(
                "SELECT title, level, zone, objective_text FROM quests WHERE id = 9003"
            ).fetchone()
            self.assertEqual(
                followup, ("Followup Quest", 9, -284, "Corrected objective.")
            )
            # 9004's base name is not a string; a legacy correction supplies
            # one, so the row imports instead of being skipped.
            rescued = conn.execute(
                "SELECT title FROM quests WHERE id = 9004"
            ).fetchone()[0]
            self.assertEqual(rescued, "Rescued Quest")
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
            # Legacy correction cleared preQuestSingle, added a
            # preQuestGroup member, and set nextQuestInChain = 0 (the
            # "no quest" sentinel), which produces no relation row.
            self.assertEqual(relations, [("pre_quest_group", 9000)])

            # Typed links stored separately; item-start layer is
            # no-overwrites, so base startQuest (9003) stands.
            self.assertEqual(
                conn.execute("SELECT item_id, quest_id FROM quest_rewards").fetchall(),
                [(777, 9001)],
            )
            self.assertEqual(
                conn.execute(
                    "SELECT item_id, quest_id FROM related_quests_items"
                ).fetchall(),
                [(777, 9003)],
            )
            self.assertEqual(
                conn.execute("SELECT item_id, quest_id FROM start_items").fetchall(),
                [(777, 9003)],
            )
            meta_keys = {
                row[0] for row in conn.execute("SELECT key FROM import_meta")
            }
            self.assertIn("corrections_applied", meta_keys)
            self.assertTrue(
                any(k.startswith("corrections_applied:") for k in meta_keys)
            )

            # Provenance on EVERY table.
            for table in (
                "quests",
                "npcs",
                "objects",
                "items",
                "quest_relations",
                "quest_rewards",
                "related_quests_items",
                "start_items",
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

    def test_generated_legacy_before_authored_and_nil_is_noop(self):
        # A: generated classicQuestReputationFixes ({{11,11}} for 9003)
        # applies BEFORE authored classicQuestFixes ({{22,22}}), so the
        # authored value wins. B: traces ``[objectivesText] = nil`` for
        # 9003 is a Lua no-op, so the corrected objective text stays.
        self._import()
        conn = sqlite3.connect(str(self.out))
        try:
            row = conn.execute(
                "SELECT reputation_reward, objective_text FROM quests WHERE id = 9003"
            ).fetchone()
            self.assertEqual(row, ("[[22, 22]]", "Corrected objective."))
            # An explicit ``{}`` is the delete: stored as NULL, not '[]'.
            rep = conn.execute(
                "SELECT reputation_reward FROM quests WHERE id = 9004"
            ).fetchone()[0]
            self.assertIsNone(rep)
        finally:
            conn.close()

    def test_bad_entries_are_skipped_and_reported(self):
        report = self._import()
        skipped = report["skipped"]
        # 9002 fails to parse. (9004's non-string name is rescued by a
        # legacy correction, so it imports — see the round-trip test.)
        self.assertEqual(skipped["total"], 1)
        self.assertEqual(skipped["by_table"], {"quests": 1})
        skipped_ids = {row["entity_id"] for row in skipped["rows"]}
        self.assertEqual(skipped_ids, {9002})
        conn = sqlite3.connect(str(self.out))
        try:
            rows = conn.execute(
                "SELECT table_name, entity_id FROM skipped_rows ORDER BY entity_id"
            ).fetchall()
            self.assertEqual(rows, [("quests", 9002)])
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
        self.assertEqual(checks["quests"]["world_only"], 2)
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

    def test_parser_decodes_utf8_ddd_escapes(self):
        # \195\169 is the two-byte UTF-8 encoding of "é": bytes must be
        # accumulated and decoded together. A lone \195 is invalid UTF-8
        # and must skip that entry, not garble it.
        payload = (
            "QuestieDB.questData = [[return {\n"
            r"[1] = {'caf\195\169',nil}," "\n"
            r"[2] = {'bad \195',nil}," "\n"
            "}]]\n"
        )
        entries, skipped = world_questie.parse_data_payload(payload, "questData")
        self.assertEqual(entries[1][0], "café")
        self.assertEqual(len(skipped), 1)
        self.assertEqual(skipped[0]["entity_id"], 2)

    @unittest.skipUnless(shutil.which("git"), "git not available")
    def test_dirty_worktree_is_refused(self):
        def git(*args):
            subprocess.run(
                ["git", "-C", str(self.source), *args],
                check=True,
                capture_output=True,
                text=True,
            )

        git("init", "-q")
        git("add", "-A")
        git(
            "-c", "user.email=fixture@example.invalid",
            "-c", "user.name=Fixture",
            "commit", "-qm", "fixture",
        )
        report = self._import()
        self.assertTrue(report["source_worktree_clean"])
        marker = self.source / "data" / "Forever" / "foreverQuestDB.lua"
        marker.write_text(
            marker.read_text(encoding="utf-8") + "\n-- edit\n", encoding="utf-8"
        )
        with self.assertRaises(ValueError):
            self._import()

    def test_v1_spike_db_is_never_overwritten(self):
        v1_path = self.root / f"world-questie-{COMMIT[:12]}.sqlite"
        v1_path.write_bytes(b"v1 sentinel")
        with self.assertRaises(ValueError):
            world_questie.import_world(
                self.source,
                v1_path,
                source_commit=COMMIT,
                retrieved_at=RETRIEVED,
            )
        self.assertEqual(v1_path.read_bytes(), b"v1 sentinel")
        self.assertTrue(
            world_questie.default_out_path(COMMIT).name.endswith("-v2.sqlite")
        )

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
        self.assertEqual(report["counts"]["quests"], 3)
        self.assertTrue(self.out.exists())


if __name__ == "__main__":
    unittest.main()
