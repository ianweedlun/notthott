"""Oracle v1 synthesis tests on synthetic fixture layers.

All values are hand-built "Synth ..." strings in tempdir SQLite files with
the exact column shapes the real loaders read. No real layer data is used.
"""

from __future__ import annotations

import hashlib
import io
import json
import sqlite3
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

from notthott import cli as cli_mod
from notthott import oracle

GENERATED_AT = "2026-12-22T00:00:00+00:00"
REPO_ROOT = Path(__file__).resolve().parents[2]


def _make(path: Path, ddl: list[str], rows: dict[str, list[tuple]]) -> Path:
    conn = sqlite3.connect(path)
    try:
        with conn:
            for stmt in ddl:
                conn.execute(stmt)
            for table, values in rows.items():
                if values:
                    conn.executemany(
                        f"INSERT INTO {table} VALUES ({','.join('?' * len(values[0]))})",
                        values)
    finally:
        conn.close()
    return path


def _client(path: Path) -> Path:
    name = "Synth Client Item"
    return _make(path, [
        "CREATE TABLE _meta (key TEXT, value TEXT)",
        "CREATE TABLE ItemSparse (ID INTEGER, Display_lang TEXT, OverallQualityID INTEGER,"
        " ItemLevel INTEGER, RequiredLevel INTEGER, InventoryType INTEGER,"
        " SellPrice INTEGER, BuyPrice INTEGER)",
        "CREATE TABLE Item (ID INTEGER, IconFileDataID INTEGER)",
        "CREATE TABLE AreaTable (ID INTEGER, AreaName_lang TEXT)",
        "CREATE TABLE QuestSort (ID INTEGER, SortName_lang TEXT)",
        "CREATE TABLE Creature (ID INTEGER, Name_lang TEXT)",
        "CREATE TABLE CreatureDifficulty (ID INTEGER, MinLevel INTEGER, MaxLevel INTEGER)",
        "CREATE TABLE GameObjects (ID INTEGER, Name_lang TEXT)",
    ], {
        "_meta": [("build_version", "1.60.1.71542"), ("exported_at", GENERATED_AT)],
        "ItemSparse": [(1001, name, 2, 10, 5, 1, 123, 456)],
        "Item": [(1001, 777), (1002, 888)],
        "AreaTable": [(7, "Synth Zone Seven")],
        "QuestSort": [(5, "Synth Sort Five")],
        "Creature": [(501, "Synth Client NPC")],
        "CreatureDifficulty": [(501, 20, 22)],
        "GameObjects": [(601, "Synth Client Object")],
    })


def _questie(path: Path) -> Path:
    return _make(path, [
        "CREATE TABLE import_meta (key TEXT, value TEXT)",
        "CREATE TABLE quests (id INTEGER, title TEXT, level INTEGER, zone INTEGER,"
        " objective_text TEXT, description TEXT, starts TEXT, ends TEXT,"
        " giver_npcs TEXT, finisher_npcs TEXT, reputation_reward TEXT)",
        "CREATE TABLE npcs (id INTEGER, name TEXT, zone INTEGER, spawns TEXT, level TEXT)",
        "CREATE TABLE objects (id INTEGER, name TEXT, zone INTEGER, spawns TEXT, quest_ids TEXT)",
        "CREATE TABLE items (id INTEGER, name TEXT)",
        "CREATE TABLE quest_rewards (quest_id INTEGER, item_id INTEGER)",
    ], {
        "import_meta": [("target_build", "1.60.1.69893"), ("retrieved_at", GENERATED_AT)],
        "quests": [
            # id, title, level, zone, objective, description, starts, ends, giver, finisher, rep
            (1, "Synth Title Q  ", 10, -5, "Synth objective Q", "Synth trigger Q",
             "[[11], null, [301]]", "[[12]]", "[11]", "[12]", "[[100, 10]]"),
            (2, None, 5, 0, None, None, "[]", "[]", "[]", "[]", None),
            (5, "Synth Five", 3, 7, "Synth objective Q five", "Synth desc Q five",
             "[[15]]", "[[16]]", "[15]", "[16]", None),
            (6, "Synth Six", 3, 7, "", "Synth desc Q six", "[[15]]", "[[16]]", "[15]", "[16]", None),
            (8, "Synth Eight", 4, 7, "Line one\nLine two", "Synth desc Q eight",
             "[[15]]", "[[16]]", "[15]", "[16]", None),
            (9, "Synth Nine", 4, 7, "Synth obj Q nine", None,
             "[[15]]", "[[16]]", "[15]", "[16]", "[[100, 6.25]]"),
            (10, "Synth Ten", 4, 7, None, None, "[[15]]", "[[16]]", "[15]", "[16]", None),
        ],
        "npcs": [
            (501, "Synth NPC Q", 7, '{"1519": [[1.5, 2.5]]}', "10-12"),
            (502, None, None, "{}", "9"),
        ],
        "objects": [
            (601, "Synth Object Q", 7, '{"14": [[3.5, 4.5]]}', "[1]"),
            (602, "Synth Object Q Two", None, None, "[]"),
        ],
        "items": [(1002, "Synth Item Q Name"), (1003, "Synth Item Q Only")],
        "quest_rewards": [(9, 2001)],
    })


def _polestar(path: Path) -> Path:
    return _make(path, [
        "CREATE TABLE import_meta (key TEXT, value TEXT)",
        "CREATE TABLE quest (id INTEGER, title TEXT, level INTEGER, min_level INTEGER,"
        " races INTEGER, classes INTEGER, side INTEGER, type INTEGER, zone_area INTEGER,"
        " money_copper INTEGER)",
        "CREATE TABLE quest_start (quest INTEGER, kind TEXT, id INTEGER)",
        "CREATE TABLE quest_end (quest INTEGER, kind TEXT, id INTEGER)",
        "CREATE TABLE quest_objective (quest INTEGER, n INTEGER, kind TEXT, target INTEGER, count INTEGER)",
        "CREATE TABLE quest_prereq (quest INTEGER, pre INTEGER, mode TEXT, breadcrumb INTEGER)",
        "CREATE TABLE quest_reward (quest INTEGER, kind TEXT, id INTEGER, count INTEGER)",
        "CREATE TABLE npc (id INTEGER, name TEXT, subname TEXT, level_min INTEGER, level_max INTEGER)",
        "CREATE TABLE object (id INTEGER, name TEXT, type INTEGER)",
        "CREATE TABLE item (id INTEGER, name TEXT)",
        "CREATE TABLE spawn (kind TEXT, id INTEGER, map INTEGER, x REAL, y REAL, z REAL)",
    ], {
        "import_meta": [("target_build", "1.60.1.71346"), ("retrieved_at", GENERATED_AT)],
        "quest": [
            (1, "Synth Title P", 11, 9, 512, 3, 1, 2, 7, 999),
            (2, "Synth Title P Two", None, None, None, 4, 2, None, None, None),
            (5, "Synth Five", 3, None, None, None, 1, 5, 7, None),
            (9, "Synth Nine", 4, None, None, None, 1, None, 7, None),
        ],
        "quest_start": [(1, "npc", 12), (2, "npc", 21), (2, "object", 601)],
        "quest_end": [(1, "npc", 13)],
        "quest_objective": [
            (1, 1, "kill", 501, 3),
            (9, 1, "kill", 501, 3),
            (10, 1, "item", 1001, 1),
        ],
        "quest_prereq": [(1, 99, "any", 0)],
        "quest_reward": [
            (1, "item", 2001, 1), (1, "choice", 2002, 2), (1, "rep", 100, 25),
            (9, "rep", 100, 25),
        ],
        "npc": [
            (501, "Synth NPC P", "Synth Sub", 10, 13),
            (502, "Synth NPC P Two", None, 9, 9),
            (503, "Synth NPC P Three", None, 8, 8),
        ],
        "object": [
            (601, "Synth Object P", 5),
            (602, "Synth Object P Two", 9),
        ],
        "item": [(1003, "Synth Item P Name")],
        "spawn": [
            ("npc", 502, 14, 1.0, 2.0, 3.0),
            ("object", 602, 14, 4.0, 5.0, 6.0),
        ],
    })


def _eglink(path: Path) -> Path:
    return _make(path, [
        "CREATE TABLE import_meta (key TEXT, value TEXT)",
        "CREATE TABLE quests (quest_id INTEGER, title TEXT, level INTEGER, min_level INTEGER,"
        " quest_type INTEGER, race_mask TEXT, zone_area_id INTEGER, description TEXT,"
        " objectives_text TEXT, objectives_json TEXT, rewards_json TEXT)",
        "CREATE TABLE creature_details (creature_id INTEGER, name TEXT)",
        "CREATE TABLE object_details (object_id INTEGER, name TEXT, type INTEGER)",
        "CREATE TABLE npcs (id INTEGER, name TEXT, levels_json TEXT)",
    ], {
        "import_meta": [("target_build", "1.60.1.71542"), ("retrieved_at", GENERATED_AT)],
        "quests": [
            (1, "Synth Title E", 10, None, None, None, None, "Synth desc E one$Bsecond",
             "Synth objective E", None, '{"money": 500}'),
            (3, "Synth Title E Only", 2, 1, 6, "0000000000000101", 7, "Synth desc E only",
             "Synth objective E only", '[{"type": "monster", "objectId": 501, "amount": 2}]',
             '{"money": 42}'),
            (5, "Synth Five", 3, 2, None, None, None, None, "",
             '[{"type": "monster", "objectId": 501, "amount": 3}]', None),
            (8, "Synth Eight", 4, None, None, None, None, None,
             "Line one$BLine two\r\n", None, None),
            (9, "Synth Nine", 4, None, None, None, None, "Synth desc E nine",
             "Synth obj E nine", '[{"type": "monster", "objectId": 501, "amount": 4}]', None),
            (10, "Synth Ten", 4, None, None, None, None, None, None,
             '[{"type": "item", "objectId": 1001, "amount": 1}]', None),
        ],
        "creature_details": [(504, "Synth NPC E")],
        "object_details": [(603, "Synth Object E", 3)],
        "npcs": [(505, "Synth NPC E Scan", "[14, 16]")],
    })


def _api(path: Path) -> Path:
    return _make(path, [
        "CREATE TABLE import_meta (key TEXT, value TEXT)",
        "CREATE TABLE entities (endpoint TEXT, entity_id INTEGER, path TEXT,"
        " response_sha256 TEXT, body_json TEXT)",
    ], {
        "import_meta": [("build", "1.60.1_70399"), ("retrieved_at", GENERATED_AT)],
        "entities": [("achievement", 1, "/synth", "0" * 64, "{}")],
    })


class OracleTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp(prefix="oracle-test-"))
        self.addCleanup(lambda: __import__("shutil").rmtree(self.root, ignore_errors=True))
        self.client = _client(self.root / "client.sqlite")
        self.questie = _questie(self.root / "questie.sqlite")
        self.polestar = _polestar(self.root / "polestar.sqlite")
        self.eglink = _eglink(self.root / "eglink.sqlite")
        self.api = _api(self.root / "api.sqlite")
        self.out = self.root / "oracle.sqlite"
        self.report = oracle.build_oracle(
            client=self.client, questie=self.questie, polestar=self.polestar,
            eglink=self.eglink, out=self.out, generated_at=GENERATED_AT)
        self.db = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        self.db.row_factory = sqlite3.Row
        self.addCleanup(self.db.close)

    def quest(self, qid):
        return self.db.execute("SELECT * FROM quests WHERE id=?", (qid,)).fetchone()

    def conflicts(self, field, other=None, kind=None):
        sql = "SELECT * FROM oracle_conflicts WHERE field=?"
        args = [field]
        if other:
            sql += " AND other_layer=?"
            args.append(other)
        if kind:
            sql += " AND kind=?"
            args.append(kind)
        return self.db.execute(sql, args).fetchall()

    def test_title_precedence_fill_and_ledger(self):
        row = self.quest(1)
        self.assertEqual(row["title"], "Synth Title Q")  # trailing trim
        self.assertEqual(row["title_src"], "world:questie")
        self.assertEqual(len(self.conflicts("title", "world:polestar")), 1)
        self.assertEqual(len(self.conflicts("title", "world:eglink")), 1)
        self.assertEqual(self.quest(2)["title_src"], "world:polestar")
        self.assertEqual(self.quest(3)["title"], "Synth Title E Only")
        self.assertEqual(self.quest(3)["title_src"], "world:eglink")

    def test_level_zone_and_client_zone_name(self):
        row = self.quest(1)
        self.assertEqual((row["level"], row["level_src"]), (10, "world:questie"))
        self.assertEqual(len(self.conflicts("level", "world:polestar", kind="quest")), 1)
        self.assertEqual(row["zone_name"], "Synth Sort Five")  # negative -> QuestSort
        self.assertEqual(row["zone_name_src"], "client:QuestSort.SortName_lang")
        # Q zone 0 is missing: Polestar zone_area fills (quest 2 has none; EG id used in 3)
        self.assertEqual(self.quest(3)["zone"], 7)
        self.assertEqual(self.quest(3)["zone_src"], "world:eglink")
        self.assertEqual(self.quest(5)["zone_name"], "Synth Zone Seven")

    def test_polestar_owned_fields_and_eg_fills(self):
        row = self.quest(1)
        self.assertEqual((row["side"], row["side_src"]), (1, "world:polestar"))
        self.assertEqual((row["races"], row["races_src"]), ("512", "world:polestar"))
        self.assertEqual((row["classes"], row["classes_src"]), (3, "world:polestar"))
        self.assertEqual(self.quest(3)["min_level"], 1)  # EG fill, Polestar absent
        self.assertEqual(self.quest(3)["min_level_src"], "world:eglink")
        self.assertEqual(self.quest(3)["races"], "257")  # hex raceMask parsed
        self.assertEqual(self.quest(3)["type"], 6)
        self.assertIsNone(self.quest(3)["side_src"])

    def test_objective_text_eg_primary_decode_empty_vs_missing(self):
        # EG present -> EG primary, $B decoded to newline.
        self.assertEqual(self.quest(1)["objective_text"], "Synth objective E")
        self.assertEqual(self.quest(1)["objective_text_src"], "world:eglink")
        # Conflicts vs Questie on quests 1, 5 ("" vs text) and 9.
        self.assertEqual(len(self.conflicts("objective_text", "world:questie")), 3)
        # EG "" is present-empty: chosen, never filled over (quest 5).
        self.assertEqual(self.quest(5)["objective_text"], "")
        self.assertEqual(self.quest(5)["objective_text_src"], "world:eglink")
        # EG NULL -> Questie "" chosen as present-empty (quest 6).
        self.assertEqual(self.quest(6)["objective_text"], "")
        self.assertEqual(self.quest(6)["objective_text_src"], "world:questie")
        # $B/CRLF decode makes quest 8 texts equal: no conflict row.
        self.assertEqual(self.quest(8)["objective_text"], "Line one\nLine two")
        self.assertEqual(
            self.db.execute("SELECT count(*) FROM oracle_conflicts"
                            " WHERE field='objective_text' AND entity_id=8").fetchone()[0], 0)
        # All layers NULL -> honest NULL with null src (quest 10 objective via EG None/Q None).
        self.assertIsNone(self.quest(10)["objective_text"])
        self.assertIsNone(self.quest(10)["objective_text_src"])

    def test_description_eg_primary_questie_fill_no_ledger(self):
        self.assertEqual(self.quest(1)["description"], "Synth desc E one\nsecond")
        self.assertEqual(self.quest(5)["description"], "Synth desc Q five")
        self.assertEqual(self.quest(5)["description_src"], "world:questie")
        self.assertEqual(self.conflicts("description"), [])

    def test_givers_finishers_typed_and_npc_ledger(self):
        row = self.quest(1)
        self.assertEqual(json.loads(row["givers"]), [
            {"kind": "item", "id": 301}, {"kind": "npc", "id": 11}])
        self.assertEqual(row["givers_src"], "world:questie")
        self.assertEqual(len(self.conflicts("giver_npcs")), 1)
        self.assertEqual(len(self.conflicts("finisher_npcs")), 1)
        # Q empty starts -> Polestar typed fill (quest 2).
        self.assertEqual(json.loads(self.quest(2)["givers"]), [
            {"kind": "npc", "id": 21}, {"kind": "object", "id": 601}])
        self.assertEqual(self.quest(2)["givers_src"], "world:polestar")

    def test_typed_objectives_rewards_rep_money_prereq(self):
        self.assertEqual(json.loads(self.quest(1)["typed_objectives"]),
                         [{"n": 1, "kind": "kill", "target": 501, "count": 3}])
        # EG fill where Polestar has none (quest 3), kind mapped.
        self.assertEqual(json.loads(self.quest(3)["typed_objectives"]),
                         [{"n": 1, "kind": "kill", "target": 501, "count": 2}])
        # target/count differ on quest 9 -> one ledger row; kind-only counted in meta.
        self.assertEqual(len(self.conflicts("typed_objectives")), 1)
        self.assertEqual(self.report["meta_counters"]["typed_objectives_kind_only_diff"], 0)
        # Polestar rewards incl. choice typing; reputation conflict 1.
        rewards = json.loads(self.quest(1)["item_rewards"])
        self.assertIn({"kind": "choice", "id": 2002, "count": 2}, rewards)
        self.assertEqual(len(self.conflicts("item_rewards")), 0)
        self.assertEqual(self.quest(9)["item_rewards_src"], "world:questie")
        self.assertEqual(len(self.conflicts("reputation_rewards")), 2)
        # Float amounts (6.25) are preserved, not dropped by an int filter.
        self.assertEqual(json.loads(self.quest(9)["reputation_rewards"]),
                         [{"amount": 6.25, "faction": 100}])
        self.assertEqual(json.loads(self.quest(1)["prereq"]),
                         [{"quest": 99, "mode": "any", "breadcrumb": False}])
        self.assertEqual((self.quest(1)["money"], self.quest(1)["money_src"]),
                         (500, "world:eglink"))
        self.assertEqual(len(self.conflicts("money", "world:polestar")), 1)
        # XP is omitted entirely (no column, no derived value).
        cols = [r[1] for r in self.db.execute("PRAGMA table_info(quests)")]
        self.assertNotIn("xp", cols)

    def test_npcs_name_level_spawns(self):
        rows = {r["id"]: r for r in self.db.execute("SELECT * FROM npcs")}
        self.assertEqual(rows[501]["name"], "Synth NPC Q")
        self.assertEqual(rows[503]["name_src"], "world:polestar")
        self.assertEqual(rows[504]["name"], "Synth NPC E")
        self.assertEqual(rows[505]["name_src"], "world:eglink")
        self.assertEqual((rows[505]["level_min"], rows[505]["level_max"]), (14, 16))
        self.assertEqual((rows[501]["level_min"], rows[501]["level_max"]), (10, 12))
        self.assertEqual(len(self.conflicts("level", "world:polestar", kind="npc")), 1)
        self.assertEqual(rows[502]["spawn_src"], "world:polestar")  # fill where Q zero
        self.assertEqual(rows[502]["spawn_count"], 1)
        self.assertEqual(self.report["meta_counters"]["spawn_fill_polestar_npcs"], 1)

    def test_objects_links_spawns_and_items(self):
        rows = {r["id"]: r for r in self.db.execute("SELECT * FROM objects")}
        self.assertEqual(rows[601]["name"], "Synth Object Q")
        self.assertEqual(rows[603]["name_src"], "world:eglink")
        self.assertEqual(json.loads(rows[601]["quest_ids"]), [1])
        self.assertEqual(len(self.conflicts("quest_links")), 1)  # Q {1} vs P {2}
        self.assertEqual(rows[602]["spawn_src"], "world:polestar")
        self.assertEqual(self.report["meta_counters"]["spawn_fill_polestar_objects"], 1)
        items = {r["id"]: r for r in self.db.execute("SELECT * FROM items")}
        self.assertEqual(items[1001]["name"], "Synth Client Item")
        self.assertEqual(items[1001]["name_src"], "client")
        self.assertEqual(items[1001]["quality"], 2)
        self.assertEqual(items[1001]["icon_id"], 777)
        self.assertEqual(items[1002]["name"], "Synth Item Q Name")  # no ItemSparse row
        self.assertEqual(items[1002]["name_src"], "world:questie")
        self.assertEqual(items[1003]["name_src"], "world:questie")  # Q beats Polestar

    def test_ledger_shape_and_meta(self):
        cols = [r[1] for r in self.db.execute("PRAGMA table_info(oracle_conflicts)")]
        self.assertEqual(cols, ["kind", "entity_id", "field", "chosen_layer",
                                "chosen_value", "chosen_build", "other_layer",
                                "other_value", "other_build", "rules_version"])
        self.assertTrue(all(r["rules_version"] == "1" for r in
                            self.db.execute("SELECT rules_version FROM oracle_conflicts")))
        meta = dict(self.db.execute("SELECT key, value FROM oracle_meta"))
        self.assertEqual(meta["rules_version"], "1")
        self.assertEqual(meta["generated_at"], GENERATED_AT)
        self.assertEqual(meta["blizzard_api_note"], "absent")
        layers = json.loads(meta["layers_json"])
        self.assertEqual(layers["blizzard_api"], "absent")
        self.assertEqual(layers["world:eglink"], "present")
        inputs = json.loads(meta["inputs_json"])
        self.assertEqual(len(inputs["questie"]["sha256"]), 64)
        self.assertEqual(inputs["questie"]["build"], "1.60.1.69893")
        chosen = json.loads(meta["chosen_counts_json"])
        self.assertEqual(chosen["quests.title"]["world:questie"], 6)

    def test_absent_layers_degrade_with_meta_notes(self):
        out = self.root / "oracle-solo.sqlite"
        report = oracle.build_oracle(
            questie=self.questie, out=out, generated_at=GENERATED_AT)
        self.assertEqual(report["layers"]["world:polestar"], "absent")
        self.assertEqual(report["layers"]["client"], "absent")
        conn = sqlite3.connect(f"file:{out}?mode=ro", uri=True)
        conn.row_factory = sqlite3.Row
        row = conn.execute("SELECT * FROM quests WHERE id=1").fetchone()
        self.assertEqual(row["objective_text"], "Synth objective Q")
        self.assertIsNone(row["side"])  # Polestar-only field honestly missing
        self.assertEqual(conn.execute(
            "SELECT count(*) FROM oracle_conflicts").fetchone()[0], 0)
        conn.close()

    def test_api_layer_present_is_pinned_not_used(self):
        out = self.root / "oracle-api.sqlite"
        oracle.build_oracle(
            questie=self.questie, api=self.api, out=out, generated_at=GENERATED_AT)
        conn = sqlite3.connect(f"file:{out}?mode=ro", uri=True)
        meta = dict(conn.execute("SELECT key, value FROM oracle_meta"))
        self.assertIn("present; pilot endpoints", meta["blizzard_api_note"])
        inputs = json.loads(meta["inputs_json"])
        self.assertEqual(inputs["api"]["endpoints"], {"achievement": 1})
        conn.close()

    def test_determinism_logical_dump_digest(self):
        digests = []
        for name in ("oracle-a.sqlite", "oracle-b.sqlite"):
            out = self.root / name
            oracle.build_oracle(
                client=self.client, questie=self.questie, polestar=self.polestar,
                eglink=self.eglink, out=out, generated_at=GENERATED_AT)
            conn = sqlite3.connect(f"file:{out}?mode=ro", uri=True)
            dump = "\n".join(conn.iterdump())
            conn.close()
            digests.append(hashlib.sha256(dump.encode()).hexdigest())
        self.assertEqual(digests[0], digests[1])

    def test_repo_write_refused_and_input_overwrite_refused(self):
        with self.assertRaises(oracle.OracleError):
            oracle.build_oracle(
                questie=self.questie, out=REPO_ROOT / "oracle-refused.sqlite",
                generated_at=GENERATED_AT)
        with self.assertRaises(oracle.OracleError):
            oracle.build_oracle(
                questie=self.questie, out=self.questie, generated_at=GENERATED_AT)
        self.assertFalse((REPO_ROOT / "oracle-refused.sqlite").exists())

    def test_cli_oracle_build(self):
        out = self.root / "oracle-cli.sqlite"
        buf = io.StringIO()
        with redirect_stdout(buf):
            rc = cli_mod.main([
                "oracle", "build", "--questie", str(self.questie),
                "--out", str(out), "--generated-at", GENERATED_AT])
        self.assertEqual(rc, 0)
        report = json.loads(buf.getvalue())
        self.assertEqual(report["rows"]["quests"], 7)
        self.assertEqual(report["layers"]["world:polestar"], "absent")
        # Failure path: missing input file -> rc 2, no crash.
        with redirect_stdout(io.StringIO()):
            rc = cli_mod.main([
                "oracle", "build", "--questie", str(self.root / "nope.sqlite"),
                "--out", str(self.root / "x.sqlite"),
                "--generated-at", GENERATED_AT])
        self.assertEqual(rc, 2)


if __name__ == "__main__":
    unittest.main()
