"""cjber annotation importer tests on tiny synthetic Lua fixtures.

No real cjber data is used: ``setUp`` writes hand-built miniature
``Data/*.lua`` files (``Synthetic`` values only) plus a miniature client
export into a temp directory, in the documented generated-table shapes.
The pinned real import is exercised only outside the repo by the import
card's acceptance run.
"""

from __future__ import annotations

import hashlib
import shutil
import sqlite3
import tempfile
import unittest
from pathlib import Path

from notthott import annot_cjber

RETRIEVED = "2026-12-22T00:00:00+00:00"

THRESHOLDS = """\
local _, ns = ...
ns.Thresholds = {
\t[1001] = { 50, 100, 125, 150 },
\t[1002] = { 1, 10, 15, 20 },
\t[1003] = { 80, 100, 110, 120 },
\t[1004] = { 1, 5, 7, 10 },
}
"""

TRAINER = """\
local _, ns = ...
ns.TrainerFees = {
\t[1001] = { 250, 50 },
\t[1003] = { 100, 25 },
}
ns.TrainerLevels = {
\t[1001] = 10,
}
ns.TrainerSets = {
\t[1] = { 9001, 9002 },
}
ns.RecipeTrainerSets = {
\t[1001] = 1,
\t[1003] = 1,
}
ns.TrainerRanks = {
\t[164] = { { 150, 450, 50, 10 } },
}
ns.TrainerInferred = {
\t[1003] = 20,
}
ns.RankQuests = {
\t[164] = { { 300, 1234, 225, 35, "A" } },
}
ns.TrainerAbilities = {
\t[9001] = 7777,
}
"""

CLASSSPELLS = """\
local _, ns = ...
ns.ClassSpells = {
\tMAGE = {
\t\tlines = { 8 },
\t\tspells = {
\t\t\t{ 5001, 10, 300, 8 },
\t\t\t{ 5002, 12, 400, 8, needs = { 5001 } },
\t\t},
\t\ttrainers = { 9001, 9003 },
\t},
\tWARRIOR = {
\t\tlines = { 26 },
\t\tspells = {
\t\t\t{ 5003, 5, 100, 26, races = { 1 } },
\t\t},
\t\ttrainers = { 9002 },
\t},
}
ns.PetFamilies = {
\t[1] = { lines = { 2 }, spells = { { 6001, 1, 0 } } },
}
"""

ZONELEVELS = """\
local _, ns = ...
ns.ZoneRanges = {
\t[1411] = { 1, 10 },
\t[2521] = { 3, 12 },
\t[2548] = { 36, 44 },
}
"""

DUNGEONS = """\
local _, ns = ...
ns.InstanceEntrances = {
\t[33] = { map = 1411, x = 0.9, y = 0.9 },
\t[34] = { map = 1411, x = 0.8, y = 0.8 },
}
ns.DungeonZones = {
\t[33] = { 1411 },
\t[34] = { 1411, 1413 },
}
ns.RaidInstances = {
\t[34] = true,
}
ns.DungeonEntrances = {
\t[1411] = {
\t\t{ instances = { 33 }, x = 0.9, y = 0.9 },
\t\t{ instances = { 34 }, x = 0.8, y = 0.8, area = 25 },
\t},
}
"""

EXPECTED_COUNTS = {
    "thresholds": 4,
    "dungeon_entrances": 2,
    "zone_levels": 3,
    "zone_levels_wiki": 1,
    "zone_levels_client": 2,
    "trainer_fees": 2,
    "recipe_trainer_sets": 2,
    "trainer_sets": 1,
    "class_spells": 3,
    "class_trainer_npcs": 3,
}


def _make_client_db(path: Path) -> None:
    conn = sqlite3.connect(str(path))
    conn.executescript(
        """
        CREATE TABLE SkillLineAbility (Spell INTEGER, SkillLine INTEGER,
            TrivialSkillLineRankLow INTEGER, TrivialSkillLineRankHigh INTEGER,
            MinSkillLineRank INTEGER);
        CREATE TABLE SpellName (ID INTEGER PRIMARY KEY, Name_lang TEXT);
        CREATE TABLE UiMap (ID INTEGER PRIMARY KEY);
        CREATE TABLE Map (ID INTEGER PRIMARY KEY, CorpseMapID INTEGER,
            Corpse_0 REAL, Corpse_1 REAL);
        CREATE TABLE UiMapAssignment (UiMapID INTEGER, MapID INTEGER, AreaID INTEGER,
            Region_0 REAL, Region_1 REAL, Region_3 REAL, Region_4 REAL,
            UiMin_0 REAL, UiMax_0 REAL, UiMin_1 REAL, UiMax_1 REAL);
        CREATE TABLE AreaTable (ID INTEGER PRIMARY KEY, ParentAreaID INTEGER,
            ExplorationLevel INTEGER);
        """
    )
    conn.executemany(
        "INSERT INTO SkillLineAbility VALUES (?, ?, ?, ?, ?)",
        [
            (1001, 164, 100, 150, 50),   # orange == client Min (>1) -> client
            (1002, 164, 10, 20, 1),      # both placeholder 1
            (1003, 164, 100, 120, 1),    # orange 80 derived; no SpellName row
            (1004, 171, 5, 10, 9),       # orange 1, client Min real -> dropped
            (5001, 8, 0, 0, 1),
            (5002, 8, 0, 0, 1),
            (5003, 26, 0, 0, 1),
        ],
    )
    conn.executemany(
        "INSERT INTO SpellName VALUES (?, ?)",
        [(sid, f"Synthetic {sid}") for sid in (1001, 1002, 1004, 5001, 5002, 5003)],
    )
    conn.executemany(
        "INSERT INTO UiMap VALUES (?)", [(i,) for i in (1411, 1413, 2521, 2548)]
    )
    conn.executemany(
        "INSERT INTO Map VALUES (?, ?, ?, ?)",
        [(33, 0, 10.0, 10.0), (34, 0, 20.0, 20.0)],
    )
    # Dungeon projection assignment (AreaID 0) + zone-level area assignments.
    conn.executemany(
        "INSERT INTO UiMapAssignment VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
        [
            (1411, 0, 0, 0.0, 0.0, 100.0, 100.0, 0.0, 1.0, 0.0, 1.0),
            (2521, 0, 100, 0.0, 0.0, 100.0, 100.0, 0.0, 1.0, 0.0, 1.0),
            (2548, 0, 200, 0.0, 0.0, 100.0, 100.0, 0.0, 1.0, 0.0, 1.0),
        ],
    )
    conn.executemany(
        "INSERT INTO AreaTable VALUES (?, ?, ?)",
        [(100, 0, 3), (101, 100, 12), (200, 0, 36), (201, 200, 44)],
    )
    conn.commit()
    conn.close()


def _write_src(root: Path, *, thresholds: str = THRESHOLDS) -> tuple[Path, dict[str, str]]:
    files = {
        "skillup-forever/Data/Thresholds.lua": thresholds,
        "skillup-forever/Data/Trainer.lua": TRAINER,
        "tweaks-forever/Data/ClassSpells.lua": CLASSSPELLS,
        "tweaks-forever/Data/ZoneLevels.lua": ZONELEVELS,
        "tweaks-forever/Data/DungeonEntrances.lua": DUNGEONS,
    }
    shas: dict[str, str] = {}
    for rel, text in files.items():
        path = root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        data = text.encode("utf-8")
        path.write_bytes(data)
        shas[rel] = hashlib.sha256(data).hexdigest()
    return root, shas


@unittest.skipUnless(shutil.which("luajit"), "luajit not available")
class ImportCjberSyntheticTest(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.root = Path(self._tmp.name)
        self.src, self.shas = _write_src(self.root / "cjber")
        self.client_db = self.root / "client.sqlite"
        _make_client_db(self.client_db)
        self.out = self.root / "private" / "annot-cjber-test.sqlite"

    def _import(self, **kw):
        kw.setdefault("expected_sha256s", self.shas)
        kw.setdefault("expected_counts", EXPECTED_COUNTS)
        kw.setdefault("retrieved_at", RETRIEVED)
        return annot_cjber.import_cjber(self.src, self.out, client_db=self.client_db, **kw)

    def test_imports_all_five_layers_with_provenance(self):
        report = self._import()
        self.assertEqual(report["counts"]["thresholds"], 4)
        self.assertEqual(report["counts"]["class_spells"], 3)
        self.assertEqual(report["counts"]["dungeon_entrance_pins"], 2)
        v = report["validator"]
        self.assertTrue(v["ok"], v["failures"])
        self.assertEqual(v["thresholds_yellow_grey_match"], 4)
        self.assertEqual(v["thresholds_green_match"], 4)
        self.assertEqual(v["thresholds_missing_spellnames"], [1003])
        self.assertEqual(
            v["thresholds_orange_breakdown"],
            {"client": 1, "placeholder": 1, "derived": 1, "dropped": 1},
        )
        self.assertEqual(v["dungeon_projection_match"], 2)
        self.assertEqual(v["class_spells_match"], 3)
        self.assertEqual(v["trainer_fee_spells_match"], 2)

        conn = sqlite3.connect(str(self.out))
        conn.row_factory = sqlite3.Row
        try:
            tables = {
                r[0]
                for r in conn.execute(
                    "SELECT name FROM sqlite_master WHERE type='table'"
                )
            }
            # Excluded layers must not appear.
            for excluded in ("recipes", "vendor", "tools", "sources",
                             "pet_families", "legacy", "explore"):
                self.assertNotIn(excluded, tables)
            self.assertIn("import_meta", tables)

            t = conn.execute(
                "SELECT * FROM thresholds WHERE spell_id = 1003"
            ).fetchone()
            self.assertEqual(t["orange_source"], "derived")
            self.assertEqual(t["label"], "orange_derived")
            self.assertEqual(t["source_name"], "cjber/skillup-forever")
            self.assertEqual(t["source_commit"], annot_cjber.SKILLUP_COMMIT)
            self.assertEqual(t["source_build"], "1.60.1.71542")
            self.assertEqual(t["retrieved_at"], RETRIEVED)
            self.assertEqual(t["derivation"], "extracted_client")

            z = conn.execute(
                "SELECT * FROM zone_levels WHERE ui_map_id = 1411"
            ).fetchone()
            self.assertEqual(z["derivation"], "wiki_fact")
            self.assertIn("CC BY-SA 4.0", z["attribution"])
            z2 = conn.execute(
                "SELECT * FROM zone_levels WHERE ui_map_id = 2521"
            ).fetchone()
            self.assertEqual(z2["derivation"], "extracted_client")

            d = conn.execute(
                "SELECT * FROM dungeon_entrances WHERE instance_map_id = 33"
            ).fetchone()
            self.assertEqual(d["label"], "curated_zone_choice")
            self.assertEqual(d["source_name"], "cjber/tweaks-forever")
            self.assertEqual(
                conn.execute("SELECT COUNT(*) FROM dungeon_zones").fetchone()[0], 3
            )

            fee = conn.execute(
                "SELECT * FROM trainer_fees WHERE spell_id = 1003"
            ).fetchone()
            self.assertEqual(fee["derivation"], "server_classicdb")
            self.assertEqual(fee["classic_skill"], 20)
            self.assertEqual(fee["inferred"], 1)

            cs = conn.execute(
                "SELECT * FROM class_spells WHERE spell_id = 5002"
            ).fetchone()
            self.assertEqual(cs["needs_json"], "[5001]")
            self.assertIn("server_derived", cs["label"])
            # PetFamilies (same file) is excluded.
            self.assertEqual(
                conn.execute(
                    "SELECT COUNT(*) FROM class_spells WHERE spell_id = 6001"
                ).fetchone()[0],
                0,
            )
        finally:
            conn.close()

    def test_idempotent_same_logical_db(self):
        self._import()

        def dump(path):
            conn = sqlite3.connect(str(path))
            try:
                names = [
                    r[0]
                    for r in conn.execute(
                        "SELECT name FROM sqlite_master WHERE type='table' ORDER BY name"
                    )
                ]
                return {
                    name: conn.execute(f"SELECT * FROM {name} ORDER BY 1, 2").fetchall()
                    for name in names
                }
            finally:
                conn.close()

        first = dump(self.out)
        self._import()
        self.assertEqual(first, dump(self.out))

    def test_green_mismatch_refuses_and_leaves_no_db(self):
        bad = THRESHOLDS.replace("{ 50, 100, 125, 150 }", "{ 50, 100, 126, 150 }")
        _src, shas = _write_src(self.root / "cjber-bad", thresholds=bad)
        with self.assertRaises(annot_cjber.CjberImportError):
            annot_cjber.import_cjber(
                _src,
                self.out,
                client_db=self.client_db,
                expected_sha256s=shas,
                expected_counts=EXPECTED_COUNTS,
                retrieved_at=RETRIEVED,
            )
        self.assertFalse(self.out.exists())

    def test_sha_mismatch_refuses(self):
        shas = dict(self.shas)
        shas["skillup-forever/Data/Thresholds.lua"] = "0" * 64
        with self.assertRaises(annot_cjber.CjberImportError):
            self._import(expected_sha256s=shas)
        self.assertFalse(self.out.exists())

    def test_refuses_repo_write(self):
        with self.assertRaises(annot_cjber.CjberImportError):
            annot_cjber.import_cjber(
                self.src,
                Path(__file__).resolve().parents[1] / "annot-cjber-x.sqlite",
                client_db=self.client_db,
                expected_sha256s=self.shas,
                expected_counts=EXPECTED_COUNTS,
                retrieved_at=RETRIEVED,
            )


if __name__ == "__main__":
    unittest.main()
