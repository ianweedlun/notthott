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
        self.assertTrue(all(r["rules_version"] == "1.4" for r in
                            self.db.execute("SELECT rules_version FROM oracle_conflicts")))
        meta = dict(self.db.execute("SELECT key, value FROM oracle_meta"))
        self.assertEqual(meta["rules_version"], "1.4")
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


class HeldParityOracleTest(unittest.TestCase):
    """Rules v1.3 held-data parity surfaces on synthetic held-tiny fixtures."""

    def setUp(self):
        self.root = Path(tempfile.mkdtemp(prefix="oracle-held-"))
        self.addCleanup(lambda: __import__("shutil").rmtree(self.root, ignore_errors=True))
        spec = json.loads(
            (Path(__file__).resolve().parent / "fixtures" / "held-tiny" / "held_tiny.json").read_text(
                encoding="utf-8"
            )
        )
        self.spec = spec
        self.gen_at = spec["generated_at"]

        c = spec["client"]
        self.client = _make(self.root / "client.sqlite", [
            "CREATE TABLE _meta (key TEXT, value TEXT)",
            "CREATE TABLE ItemSparse (ID INTEGER, Display_lang TEXT, OverallQualityID INTEGER,"
            " ItemLevel INTEGER, RequiredLevel INTEGER, InventoryType INTEGER,"
            " SellPrice INTEGER, BuyPrice INTEGER)",
            "CREATE TABLE Item (ID INTEGER, IconFileDataID INTEGER)",
            "CREATE TABLE AreaTable (ID INTEGER, AreaName_lang TEXT)",
            "CREATE TABLE QuestSort (ID INTEGER, SortName_lang TEXT)",
            "CREATE TABLE Creature (ID INTEGER, Name_lang TEXT)",
            "CREATE TABLE UiMapAssignment (ID INTEGER, UiMapID INTEGER, OrderIndex INTEGER, MapID INTEGER, AreaID INTEGER)",
        ], {
            "_meta": [("build_version", c["build_version"]), ("exported_at", self.gen_at)],
            "ItemSparse": [tuple(r) for r in c["items_sparse"]],
            "Item": [tuple(r) for r in c["items"]],
            "AreaTable": [tuple(r) for r in c["areas"]],
            "UiMapAssignment": [tuple(r) for r in c["uimap_assignments"]],
            "Creature": [tuple(r) for r in c["creatures"]],
        })

        p = spec["polestar"]
        self.polestar = _make(self.root / "polestar.sqlite", [
            "CREATE TABLE import_meta (key TEXT, value TEXT)",
            "CREATE TABLE quest (id INTEGER, title TEXT, level INTEGER, min_level INTEGER,"
            " races INTEGER, classes INTEGER, side INTEGER, type INTEGER, zone_area INTEGER, money_copper INTEGER)",
            "CREATE TABLE quest_start (quest INTEGER, kind TEXT, id INTEGER)",
            "CREATE TABLE quest_end (quest INTEGER, kind TEXT, id INTEGER)",
            "CREATE TABLE quest_objective (quest INTEGER, n INTEGER, kind TEXT, target INTEGER, count INTEGER)",
            "CREATE TABLE quest_prereq (quest INTEGER, pre INTEGER, mode TEXT, breadcrumb INTEGER)",
            "CREATE TABLE quest_reward (quest INTEGER, kind TEXT, id INTEGER, count INTEGER)",
            "CREATE TABLE npc (id INTEGER, name TEXT, subname TEXT, level_min INTEGER, level_max INTEGER)",
            "CREATE TABLE object (id INTEGER, name TEXT, type INTEGER)",
            "CREATE TABLE item (id INTEGER, name TEXT)",
            "CREATE TABLE spawn (kind TEXT, id INTEGER, map INTEGER, x REAL, y REAL, z REAL)",
            "CREATE TABLE item_source (item INTEGER, kind TEXT, id INTEGER, chance REAL)",
        ], {
            "import_meta": [("target_build", p["target_build"]), ("retrieved_at", self.gen_at)],
            "item_source": [tuple(r) for r in p["item_sources"]],
        })

        e = spec["eglink"]
        self.eglink = _make(self.root / "eglink.sqlite", [
            "CREATE TABLE import_meta (key TEXT, value TEXT)",
            "CREATE TABLE quests (quest_id INTEGER, title TEXT, level INTEGER, min_level INTEGER,"
            " quest_type INTEGER, race_mask TEXT, zone_area_id INTEGER, description TEXT,"
            " objectives_text TEXT, objectives_json TEXT, rewards_json TEXT)",
            "CREATE TABLE creature_details (creature_id INTEGER, name TEXT)",
            "CREATE TABLE object_details (object_id INTEGER, name TEXT, type INTEGER)",
            "CREATE TABLE loot_sources (source_key TEXT PRIMARY KEY, kind TEXT, source_id INTEGER,"
            " windows INTEGER, items_json TEXT, sources INTEGER)",
            "CREATE TABLE vendors (npc_id INTEGER PRIMARY KEY, name TEXT, repairs INTEGER,"
            " visits INTEGER, last_seen TEXT, positions_json TEXT, entries_json TEXT, sources INTEGER)",
            "CREATE TABLE trainers (npc_id INTEGER PRIMARY KEY, name TEXT, trainer_type INTEGER,"
            " tradeskill INTEGER, last_seen TEXT, positions_json TEXT, services_json TEXT, sources INTEGER)",
        ], {
            "import_meta": [("target_build", e["target_build"]), ("retrieved_at", self.gen_at)],
            "loot_sources": [
                (r["source_key"], r["source_key"].split(":")[0], None,
                 r["windows"], json.dumps(r["items"]), r["sources"])
                for r in e["loot_sources"]
            ],
            "vendors": [
                (r["npc_id"], r["name"], r["repairs"], r["visits"], r["last_seen"],
                 json.dumps(r["positions"]), json.dumps(r["entries"]), r["sources"])
                for r in e["vendors"]
            ],
            "trainers": [
                (r["npc_id"], r["name"], r["trainer_type"], r["tradeskill"], r["last_seen"],
                 json.dumps(r["positions"]), json.dumps(r["services"]), r["sources"])
                for r in e["trainers"]
            ],
        })

        a = spec["annot"]
        prov = ("annot:cjber", a["source_commit"], a["source_build"], a["retrieved_at"])
        self.annot = _make(self.root / "annot.sqlite", [
            "CREATE TABLE import_meta (key TEXT PRIMARY KEY, value TEXT)",
            "CREATE TABLE zone_levels (ui_map_id INTEGER PRIMARY KEY, min_level INTEGER, max_level INTEGER,"
            " attribution TEXT, derivation TEXT, confidence TEXT, label TEXT,"
            " source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT)",
            "CREATE TABLE class_trainers (class_name TEXT, npc_id INTEGER, trainer_index INTEGER,"
            " source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT,"
            " derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE class_spells (class_name TEXT, spell_id INTEGER, level INTEGER, fee_copper INTEGER,"
            " skill_line INTEGER, needs_json TEXT, races_json TEXT,"
            " source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT,"
            " derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE trainer_fees (spell_id INTEGER PRIMARY KEY, fee_copper INTEGER,"
            " required_base_skill INTEGER, required_level INTEGER, classic_skill INTEGER, inferred INTEGER,"
            " source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT,"
            " derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE trainer_ranks (skill_line INTEGER, rank_index INTEGER, cap INTEGER, fee_copper INTEGER,"
            " required_base_skill INTEGER, required_level INTEGER,"
            " source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT,"
            " derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE trainer_abilities (npc_id INTEGER PRIMARY KEY, required_spell_id INTEGER,"
            " source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT,"
            " derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE trainer_levels (spell_id INTEGER PRIMARY KEY, required_level INTEGER,"
            " source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT,"
            " derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE trainer_sets (set_id INTEGER PRIMARY KEY, npc_ids_json TEXT, npc_count INTEGER,"
            " source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT,"
            " derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE recipe_trainer_sets (spell_id INTEGER PRIMARY KEY, trainer_set_id INTEGER,"
            " source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT,"
            " derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE rank_quests (skill_line INTEGER, rank_index INTEGER, cap INTEGER, quest_id INTEGER,"
            " required_base_skill INTEGER, required_level INTEGER, side TEXT,"
            " source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT,"
            " derivation TEXT, confidence TEXT, label TEXT)",
        ], {
            "import_meta": [("source_build", a["source_build"]), ("retrieved_at", a["retrieved_at"])],
            "zone_levels": [(*r, *prov) for r in a["zone_levels"]],
            "class_trainers": [(*r, *prov, "server_classicdb", "low", "classicdb") for r in a["class_trainers"]],
            "class_spells": [(*r, None, None, *prov, "server_classicdb", "low", "classicdb") for r in a["class_spells"]],
            "trainer_fees": [(*r, *prov, "server_classicdb", "low", "classicdb") for r in a["trainer_fees"]],
            "trainer_ranks": [(*r, *prov, "server_classicdb", "low", "classicdb") for r in a["trainer_ranks"]],
            "trainer_abilities": [(*r, *prov, "server_classicdb", "low", "classicdb") for r in a["trainer_abilities"]],
            "trainer_levels": [(*r, *prov, "server_classicdb", "low", "classicdb") for r in a["trainer_levels"]],
            "trainer_sets": [(*r, *prov, "server_classicdb", "low", "classicdb") for r in a["trainer_sets"]],
            "recipe_trainer_sets": [(*r, *prov, "server_classicdb", "low", "classicdb") for r in a["recipe_trainer_sets"]],
            "rank_quests": [],
        })

    def test_v13_surfaces_and_conflict_ledger(self):
        out = self.root / "oracle-v13.sqlite"
        report = oracle.build_oracle(
            client=self.client, polestar=self.polestar, eglink=self.eglink,
            annot=self.annot, out=out, generated_at=self.gen_at,
        )
        self.assertEqual(report["rules_version"], "1.4")
        self.assertEqual(report["rows"]["oracle_item_sources"], 4)
        self.assertEqual(report["rows"]["oracle_vendors"], 1)
        self.assertEqual(report["rows"]["oracle_vendor_stock"], 1)
        self.assertEqual(report["rows"]["oracle_trainers"], 2)
        self.assertEqual(report["rows"]["oracle_trainer_services"], 2)
        self.assertEqual(report["rows"]["oracle_zone_levels"], 2)
        # 1 item_source.chance conflict (91001 npc:94001 25.0 vs 20.0); 91002 equal; object:95001 polestar NULL; npc:94005 eg-only.
        self.assertEqual(report["conflict_counts"]["item_source.chance"]["world:eglink"], 1)
        self.assertEqual(report["non_comparable"]["trainer_fee_key4_diff"], 1)

        conn = sqlite3.connect(f"file:{out}?mode=ro", uri=True)
        conn.row_factory = sqlite3.Row
        try:
            # EG-only row never fills chosen_chance.
            eg_only = conn.execute(
                "SELECT chosen_chance, chosen_src, eg_chance, eg_windows FROM oracle_item_sources "
                "WHERE item_id=91001 AND source_id=94005"
            ).fetchone()
            self.assertIsNone(eg_only["chosen_chance"])
            self.assertEqual(eg_only["chosen_src"], "world:eglink")
            self.assertEqual(eg_only["eg_chance"], 33.33)
            self.assertEqual(eg_only["eg_windows"], 3)

            # Vendor key5 match vs client BuyPrice.
            stock = conn.execute("SELECT client_buy_price, price_key5_match FROM oracle_vendor_stock").fetchone()
            self.assertEqual((stock["client_buy_price"], stock["price_key5_match"]), (200, 1))

            # Trainer fee key4 non-comparable NOT in oracle_conflicts.
            self.assertEqual(
                conn.execute("SELECT count(*) FROM oracle_conflicts WHERE kind='trainer'").fetchone()[0],
                0,
            )

            # Zone levels mapped via UiMapAssignment -> AreaID.
            zrows = {r["area_id"]: r for r in conn.execute("SELECT * FROM oracle_zone_levels")}
            self.assertEqual(zrows[92001]["derivation"], "wiki_fact")
            self.assertEqual(zrows[92002]["derivation"], "extracted_client")
        finally:
            conn.close()

    def test_missing_annot_and_missing_world_states(self):
        out_no_annot = self.root / "oracle-no-annot.sqlite"
        rep1 = oracle.build_oracle(
            client=self.client, polestar=self.polestar, eglink=self.eglink,
            out=out_no_annot, generated_at=self.gen_at,
        )
        self.assertEqual(rep1["surface_states"]["zone_levels"], "available")
        self.assertEqual(rep1["surface_states"]["trainers_annot"], "unknown")
        self.assertEqual(rep1["rows"]["oracle_zone_levels"], 0)
        self.assertEqual(rep1["rows"]["oracle_trainer_annotations"], 0)

        out_no_world = self.root / "oracle-no-world.sqlite"
        rep2 = oracle.build_oracle(
            client=self.client, out=out_no_world, generated_at=self.gen_at,
        )
        self.assertEqual(rep2["surface_states"]["item_sources"], "unavailable")
        self.assertEqual(rep2["surface_states"]["vendors"], "unavailable")
        self.assertEqual(rep2["surface_states"]["trainers_eg"], "unavailable")

    def test_cli_oracle_build_with_annot(self):
        out = self.root / "oracle-cli-annot.sqlite"
        buf = io.StringIO()
        with redirect_stdout(buf):
            rc = cli_mod.main([
                "oracle", "build",
                "--client", str(self.client),
                "--polestar", str(self.polestar),
                "--eglink", str(self.eglink),
                "--annot", str(self.annot),
                "--out", str(out),
                "--generated-at", self.gen_at,
            ])
        self.assertEqual(rc, 0)
        rep = json.loads(buf.getvalue())
        self.assertEqual(rep["layers"]["annot:cjber"], "present")
        self.assertEqual(rep["rows"]["oracle_zone_levels"], 2)


class ZoneLevelsV14Test(unittest.TestCase):
    """Synthetic-fixture tests for ORACLE v1.4 zone level-range derivation (AC5, AC6)."""

    def setUp(self):
        self._td = tempfile.TemporaryDirectory(prefix="oracle-z1-")
        self.root = Path(self._td.name)
        self.gen_at = "2026-12-23T00:00:00+00:00"

        # Synthetic AreaTable covering:
        # 93001: anchor_wiki (has subareas + quests + npcs -> anchor wins, conflicts emitted)
        # 93002: anchor_client (has derived sources -> anchor wins)
        # 93010 (+ children 93011, 93012): E n=3 -> E wins tier1 (p10-p90)
        # 93020 (+ child 93021): E n=2 (<3), Q n=5 -> Q wins tier1 (p15-p85)
        # 93030 (+ child 93031): E n=1 (<3), Q n=4 (<5), N n=5 -> N wins tier1 (p20-p80)
        # 93040 (+ child 93041): E n=2, Q n=2, N n=1 -> tier2 tie-break E > Q
        # 93050: E n=1, Q n=3, N n=2 -> tier2 largest-n picks Q (n=3, min-max)
        # 93060: N n=4 (<5), no E, no Q -> tier2 N (min-max)
        # 93070: level-0 quest + ExplorationLevel=0/-1 only -> no row (not derivable)
        # 93080: all-missing -> no row (not derivable)
        # 93090: agreeing E and Q bands -> no conflict emitted
        areas = [
            (93001, "Synth Anchor Wiki Zone", 0, 0),
            (930011, "Synth Anchor Wiki Sub", 93001, 15),
            (93002, "Synth Anchor Client Zone", 0, 0),
            (93010, "Synth E Tier1", 0, 10),
            (93011, "Synth E Tier1 Sub1", 93010, 20),
            (93012, "Synth E Tier1 Sub2", 93010, 30),
            (93020, "Synth Q Tier1", 0, 5),
            (93021, "Synth Q Tier1 Sub", 93020, 40),
            (93030, "Synth N Tier1", 0, 8),
            (93031, "Synth N Tier1 Sub", 93030, 0),
            (93040, "Synth Tier2 Tie", 0, 12),
            (93041, "Synth Tier2 Tie Sub", 93040, 18),
            (93050, "Synth Tier2 Largest", 0, 9),
            (93060, "Synth Tier2 N4", 0, 0),
            (93070, "Synth Zero Excluded", 0, -1),
            (93080, "Synth All Missing", 0, 0),
            (93090, "Synth Agreeing", 0, 25),
        ]
        self.client = _make(self.root / "client.sqlite", [
            "CREATE TABLE _meta (key TEXT, value TEXT)",
            "CREATE TABLE ItemSparse (ID INTEGER, Display_lang TEXT, OverallQualityID INTEGER,"
            " ItemLevel INTEGER, RequiredLevel INTEGER, InventoryType INTEGER,"
            " SellPrice INTEGER, BuyPrice INTEGER)",
            "CREATE TABLE Item (ID INTEGER, IconFileDataID INTEGER)",
            "CREATE TABLE AreaTable (ID INTEGER, AreaName_lang TEXT, ParentAreaID INTEGER, ExplorationLevel INTEGER)",
            "CREATE TABLE QuestSort (ID INTEGER, SortName_lang TEXT)",
            "CREATE TABLE Creature (ID INTEGER, Name_lang TEXT)",
            "CREATE TABLE UiMapAssignment (ID INTEGER, UiMapID INTEGER, OrderIndex INTEGER, MapID INTEGER, AreaID INTEGER)",
        ], {
            "_meta": [("build_version", "1.60.1.99999"), ("exported_at", self.gen_at)],
            "AreaTable": areas,
            "UiMapAssignment": [
                (1, 5001, 0, 0, 93001),
                (2, 5002, 0, 0, 93002),
            ],
        })

        # Synthetic quests:
        # 93001: 1 quest lvl 12 (differs from wiki 1-10)
        # 93002: 1 quest lvl 22 (differs from client anchor 20-25)
        # 93020: 5 quests [10, 12, 14, 16, 20] + 1 level-0 quest (excluded) -> p15=11.2->11, p85=17.6->18
        # 93030: 4 quests [30, 31, 32, 33] (<5, so N n=5 wins tier1)
        # 93040: 2 quests [10, 20] (ties E n=2 -> E wins)
        # 93050: 3 quests [11, 13, 15] (largest n -> Q wins tier2 11-15)
        # 93070: 2 quests with level 0 and NULL (excluded)
        # 93090: 1 quest lvl 25 (agrees with E 25-25 -> no conflict)
        q_rows = [
            (94001, "Q1", 12, 93001, None, None, None, None, None, None, None),
            (94002, "Q2", 22, 93002, None, None, None, None, None, None, None),
            (94010, "Q3", 10, 93020, None, None, None, None, None, None, None),
            (94011, "Q4", 12, 93020, None, None, None, None, None, None, None),
            (94012, "Q5", 14, 93020, None, None, None, None, None, None, None),
            (94013, "Q6", 16, 93020, None, None, None, None, None, None, None),
            (94014, "Q7", 20, 93021, None, None, None, None, None, None, None),
            (94015, "Q8-zero", 0, 93020, None, None, None, None, None, None, None),
            (94020, "Q9", 30, 93030, None, None, None, None, None, None, None),
            (94021, "Q10", 31, 93030, None, None, None, None, None, None, None),
            (94022, "Q11", 32, 93030, None, None, None, None, None, None, None),
            (94023, "Q12", 33, 93030, None, None, None, None, None, None, None),
            (94030, "Q13", 10, 93040, None, None, None, None, None, None, None),
            (94031, "Q14", 20, 93040, None, None, None, None, None, None, None),
            (94040, "Q15", 11, 93050, None, None, None, None, None, None, None),
            (94041, "Q16", 13, 93050, None, None, None, None, None, None, None),
            (94042, "Q17", 15, 93050, None, None, None, None, None, None, None),
            (94050, "Q18-zero", 0, 93070, None, None, None, None, None, None, None),
            (94051, "Q19-null", None, 93070, None, None, None, None, None, None, None),
            (94060, "Q20-agree", 25, 93090, None, None, None, None, None, None, None),
        ]
        self.questie = _make(self.root / "questie.sqlite", [
            "CREATE TABLE import_meta (key TEXT, value TEXT)",
            "CREATE TABLE quests (id INTEGER, title TEXT, level INTEGER, zone INTEGER,"
            " objective_text TEXT, description TEXT, starts TEXT, ends TEXT,"
            " giver_npcs TEXT, finisher_npcs TEXT, reputation_reward TEXT)",
            "CREATE TABLE npcs (id INTEGER, name TEXT, zone INTEGER, spawns TEXT, level TEXT)",
            "CREATE TABLE objects (id INTEGER, name TEXT, zone INTEGER, spawns TEXT, quest_ids TEXT)",
            "CREATE TABLE items (id INTEGER, name TEXT)",
            "CREATE TABLE quest_rewards (quest_id INTEGER, item_id INTEGER)",
        ], {
            "import_meta": [("target_build", "1.60.1.99999"), ("retrieved_at", self.gen_at)],
            "quests": q_rows,
            "npcs": [
                # 93001: 1 NPC (agrees with wiki 1-10 -> no conflict for N!)
                (95001, "N1", 93001, None, "1-10"),
                # 93030: 5 NPCs -> p20(mins), p80(maxs)
                (95010, "N2", 93030, None, "20-21"),
                (95011, "N3", 93030, None, "22-23"),
                (95012, "N4", 93030, None, "24-25"),
                (95013, "N5", 93031, None, "26-27"),
                (95014, "N6", 93031, None, "28-29"),
                # 93040: 1 NPC
                (95020, "N7", 93040, None, "14-16"),
                # 93050: 2 NPCs
                (95030, "N8", 93050, None, "10-12"),
                (95031, "N9", 93050, None, "14-16"),
                # 93060: 4 NPCs (<5 -> tier2 min-max)
                (95040, "N10", 93060, None, "30-31"),
                (95041, "N11", 93060, None, "32-33"),
                (95042, "N12", 93060, None, "34-35"),
                (95043, "N13", 93060, None, "36-37"),
            ],
        })

        prov = ("cjber", "deadbeef", "1.60.1.99999", self.gen_at)
        self.annot = _make(self.root / "annot.sqlite", [
            "CREATE TABLE import_meta (key TEXT, value TEXT)",
            "CREATE TABLE zone_levels (ui_map_id INTEGER PRIMARY KEY, min_level INTEGER, max_level INTEGER,"
            " source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT,"
            " derivation TEXT, confidence TEXT, label TEXT, attribution TEXT)",
            "CREATE TABLE class_trainers (npc_id INTEGER, class_id INTEGER, source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT, derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE class_spells (spell_id INTEGER, class_id INTEGER, skill_line INTEGER, min_level INTEGER, max_level INTEGER, source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT, derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE trainer_fees (npc_id INTEGER, spell_id INTEGER, fee_copper INTEGER, required_level INTEGER, classic_skill INTEGER, source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT, derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE trainer_ranks (skill_line INTEGER, rank_index INTEGER, cap INTEGER, fee_copper INTEGER, required_base_skill INTEGER, required_level INTEGER, source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT, derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE trainer_abilities (npc_id INTEGER PRIMARY KEY, required_spell_id INTEGER, source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT, derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE trainer_levels (spell_id INTEGER PRIMARY KEY, required_level INTEGER, source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT, derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE trainer_sets (set_id INTEGER PRIMARY KEY, npc_ids_json TEXT, npc_count INTEGER, source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT, derivation TEXT, confidence TEXT, label TEXT)",
            "CREATE TABLE recipe_trainer_sets (spell_id INTEGER PRIMARY KEY, trainer_set_id INTEGER, source_name TEXT, source_commit TEXT, source_build TEXT, retrieved_at TEXT, derivation TEXT, confidence TEXT, label TEXT)",
        ], {
            "import_meta": [("source_build", "1.60.1.99999"), ("retrieved_at", self.gen_at)],
            "zone_levels": [
                (5001, 1, 10, *prov, "wiki_fact", "high", "warcraft_wiki_curated", "Synth Wiki Attribution"),
                (5002, 20, 25, *prov, "extracted_client", "high", "client_derived_exploration_levels", "Synth Client Attribution"),
            ],
        })

    def tearDown(self):
        self._td.cleanup()

    def test_percentile_half_up_rounding(self):
        self.assertEqual(oracle._percentile_half_up([10, 20], 50), 15)
        self.assertEqual(oracle._percentile_half_up([1, 2], 50), 2)  # 1.5 -> 2 (half-up)
        self.assertEqual(oracle._percentile_half_up([10, 20, 30], 10), 12)
        self.assertEqual(oracle._percentile_half_up([10, 20, 30], 90), 28)

    def test_v14_precedence_thresholds_conflicts_and_determinism(self):
        out1 = self.root / "z1-a.sqlite"
        out2 = self.root / "z1-b.sqlite"
        rep1 = oracle.build_oracle(
            client=self.client, questie=self.questie, annot=self.annot,
            out=out1, generated_at=self.gen_at,
        )
        rep2 = oracle.build_oracle(
            client=self.client, questie=self.questie, annot=self.annot,
            out=out2, generated_at=self.gen_at,
        )
        self.assertEqual(rep1["meta_counters"]["zone_levels_not_derivable"], 2)  # 93070, 93080
        self.assertEqual(rep1["meta_counters"]["zone_levels_anchor_wiki"], 1)
        self.assertEqual(rep1["meta_counters"]["zone_levels_anchor_client"], 1)

        c1 = sqlite3.connect(f"file:{out1}?mode=ro", uri=True)
        c1.row_factory = sqlite3.Row
        c2 = sqlite3.connect(f"file:{out2}?mode=ro", uri=True)
        try:
            z = {r["area_id"]: dict(r) for r in c1.execute("SELECT * FROM oracle_zone_levels")}
            # Anchor precedence
            self.assertEqual((z[93001]["method"], z[93001]["min_level"], z[93001]["max_level"], z[93001]["sample_n"]),
                             ("anchor_wiki", 1, 10, 0))
            self.assertEqual((z[93002]["method"], z[93002]["min_level"], z[93002]["max_level"]),
                             ("anchor_client", 20, 25))
            # E n=3 tier1 (p10-p90 of [10,20,30] = 12-28)
            self.assertEqual((z[93010]["method"], z[93010]["tier"], z[93010]["formula"], z[93010]["min_level"], z[93010]["max_level"]),
                             ("derived_client_exploration", "tier1", "p10-p90", 12, 28))
            # E n=2 (<3), Q n=5 -> Q tier1 (p15-p85 of [10,12,14,16,20] = 11-18)
            self.assertEqual((z[93020]["method"], z[93020]["tier"], z[93020]["formula"], z[93020]["min_level"], z[93020]["max_level"]),
                             ("derived_quest_levels", "tier1", "p15-p85", 11, 18))
            # Q n=4 (<5), N n=5 -> N tier1 (p20([20,22,24,26,28])=22, p80([21,23,25,27,29])=27)
            self.assertEqual((z[93030]["method"], z[93030]["tier"], z[93030]["formula"], z[93030]["min_level"], z[93030]["max_level"]),
                             ("derived_npc_levels", "tier1", "p20-p80", 22, 27))
            # Tier2 tie-break E > Q (both n=2)
            self.assertEqual((z[93040]["method"], z[93040]["tier"], z[93040]["formula"], z[93040]["min_level"], z[93040]["max_level"]),
                             ("derived_client_exploration", "tier2", "min-max", 12, 18))
            # Tier2 largest-n (Q n=3 > N n=2 > E n=1)
            self.assertEqual((z[93050]["method"], z[93050]["tier"], z[93050]["formula"], z[93050]["min_level"], z[93050]["max_level"]),
                             ("derived_quest_levels", "tier2", "min-max", 11, 15))
            # Tier2 N n=4 (<5)
            self.assertEqual((z[93060]["method"], z[93060]["tier"], z[93060]["formula"], z[93060]["min_level"], z[93060]["max_level"]),
                             ("derived_npc_levels", "tier2", "min-max", 30, 37))
            # Level-0 / all-missing -> no row
            self.assertNotIn(93070, z)
            self.assertNotIn(93080, z)

            # Conflicts: 93001 has E (15-15) and Q (12-12) differing from 1-10, while N (1-10) agrees -> 2 conflicts
            c93001 = [r["other_layer"] for r in c1.execute(
                "SELECT other_layer FROM oracle_conflicts WHERE kind='zone_level' AND entity_id=93001 ORDER BY other_layer"
            )]
            self.assertEqual(c93001, ["derived_client_exploration", "derived_quest_levels"])
            # 93090 agreeing E (25-25) and Q (25-25) -> 0 conflicts
            c93090 = c1.execute(
                "SELECT count(*) FROM oracle_conflicts WHERE kind='zone_level' AND entity_id=93090"
            ).fetchone()[0]
            self.assertEqual(c93090, 0)

            # Determinism: identical logical rows across rebuilds
            self.assertEqual(
                [tuple(r) for r in c1.execute("SELECT * FROM oracle_zone_levels ORDER BY area_id")],
                [tuple(r) for r in c2.execute("SELECT * FROM oracle_zone_levels ORDER BY area_id")],
            )
            self.assertEqual(
                [tuple(r) for r in c1.execute("SELECT * FROM oracle_conflicts ORDER BY kind, entity_id, field, other_layer")],
                [tuple(r) for r in c2.execute("SELECT * FROM oracle_conflicts ORDER BY kind, entity_id, field, other_layer")],
            )
        finally:
            c1.close()
            c2.close()

    def test_no_anchor_build(self):
        out = self.root / "z1-no-annot.sqlite"
        rep = oracle.build_oracle(
            client=self.client, questie=self.questie, out=out, generated_at=self.gen_at,
        )
        self.assertEqual(rep["meta_counters"]["zone_levels_anchor_wiki"], 0)
        self.assertEqual(rep["meta_counters"]["zone_levels_anchor_client"], 0)
        self.assertEqual(rep["surface_states"]["zone_levels"], "available")
        conn = sqlite3.connect(f"file:{out}?mode=ro", uri=True)
        conn.row_factory = sqlite3.Row
        try:
            z = {r["area_id"]: dict(r) for r in conn.execute("SELECT * FROM oracle_zone_levels")}
            # Without annot, 93001 falls through to derived_client_exploration (15-15, n=1, tier2)
            self.assertEqual(z[93001]["method"], "derived_client_exploration")
            self.assertNotIn(93070, z)
            self.assertNotIn(93080, z)
        finally:
            conn.close()


if __name__ == "__main__":
    unittest.main()
