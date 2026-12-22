import hashlib
import json
import sqlite3
import tempfile
import unittest
from pathlib import Path

import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from notthott.diff_exports import run_diff
from notthott.cli import main as cli_main


def _make(path, *, live_extra_table=False, era_extra_table=False,
            item_class_on_sparse=False, meta=True):
    conn = sqlite3.connect(path)
    conn.executescript(
        """
        CREATE TABLE _meta(key TEXT, value TEXT);
        CREATE TABLE ItemSparse(ID INTEGER, Display_lang TEXT, OverallQualityID INTEGER,
                                ItemLevel INTEGER, RequiredLevel INTEGER);
        CREATE TABLE Item(ID INTEGER, ClassID INTEGER, SubclassID INTEGER);
        CREATE TABLE SpellName(ID INTEGER, Name_lang TEXT);
        CREATE TABLE Spell(ID INTEGER, NameSubtext_lang TEXT);
        CREATE TABLE SpellLevels(ID INTEGER, SpellID INTEGER, BaseLevel INTEGER, SpellLevel INTEGER);
        CREATE TABLE QuestV2(ID INTEGER, UniqueBitFlag INTEGER);
        CREATE TABLE Creature(ID INTEGER, Name_lang TEXT, FactionID INTEGER);
        CREATE TABLE GameObjects(ID INTEGER, Name_lang TEXT, TypeID INTEGER);
        CREATE TABLE NoIdTable(name TEXT, value TEXT);
        CREATE TABLE SharedExtra(ID INTEGER, Val TEXT, EraOnlyCol TEXT);
        """
    )
    if meta:
        conn.executemany("INSERT INTO _meta VALUES (?,?)", [
            ("build_version", "1.0.0.1" if live_extra_table else "2.0.0.2"),
            ("build_key", "livekey" if live_extra_table else "erakey"),
            ("product", "wowf" if live_extra_table else "wow_classic_era"),
            ("locale", "enUS"),
        ])
    if live_extra_table:
        conn.execute("CREATE TABLE LiveOnly(ID INTEGER, Val TEXT)")
        conn.execute("INSERT INTO LiveOnly VALUES (1,'x')")
    if era_extra_table:
        conn.execute("CREATE TABLE EraOnly(ID INTEGER, Val TEXT)")
        conn.execute("INSERT INTO EraOnly VALUES (1,'y')")
    # Items: 1 unchanged, 2 changed name+quality (live side differs),
    # 3 only on this side, 4 unchanged.
    conn.executemany("INSERT INTO ItemSparse VALUES (?,?,?,?,?)", [
        (1, "Same", 1, 10, 5),
        (2, "ChangedLive" if live_extra_table else "ChangedEra", 3 if live_extra_table else 2, 10, 5),
        (3, "OnlySide", 1, 1, 1),
        (4, "Same2", 2, 20, 10),
    ])
    conn.executemany("INSERT INTO Item VALUES (?,?,?)", [
        (1, 2, 7), (2, 2, 7), (3, 4, 1), (4, 2, 7),
    ])
    conn.executemany("INSERT INTO SpellName VALUES (?,?)", [(10, "Fireball"), (11, "Frost")])
    conn.executemany("INSERT INTO Spell VALUES (?,?)", [(10, "Rank 5"), (11, "")])
    conn.executemany("INSERT INTO SpellLevels VALUES (?,?,?,?)", [(1, 10, 1, 1), (2, 11, 1, 1)])
    conn.executemany("INSERT INTO QuestV2 VALUES (?,?)", [(100, 7), (101, 8)])
    conn.executemany("INSERT INTO Creature VALUES (?,?,?)", [(200, "Wolf", 1), (201, "Boar", 2)])
    conn.executemany("INSERT INTO GameObjects VALUES (?,?,?)", [(300, "Chest", 3), (301, "Door", 1)])
    conn.executemany("INSERT INTO NoIdTable VALUES (?,?)", [("a", "1"), ("b", "2")])
    conn.executemany("INSERT INTO SharedExtra VALUES (?,?,?)", [(1, "v", "e1"), (2, "w", "e2")])
    conn.commit()
    conn.close()


def _sha(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


class DiffExportsTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.dir = Path(self.tmp.name)
        self.live = self.dir / "live.sqlite"
        self.era = self.dir / "era.sqlite"
        _make(self.live, live_extra_table=True)
        _make(self.era, era_extra_table=True)
        # Era-side tweaks: item 3 only live (remove from era), item 2 class changed.
        conn = sqlite3.connect(self.era)
        conn.execute("DELETE FROM ItemSparse WHERE ID=3")
        conn.execute("DELETE FROM Item WHERE ID=3")
        conn.execute("UPDATE Item SET ClassID=9 WHERE ID=2")
        conn.execute("DELETE FROM SpellName WHERE ID=11")
        conn.execute("DELETE FROM Spell WHERE ID=11")
        conn.execute("DELETE FROM SpellLevels WHERE SpellID=11")
        conn.execute("ALTER TABLE SharedExtra ADD COLUMN ExtraEraCol TEXT")
        conn.execute("UPDATE SharedExtra SET ExtraEraCol='z'")
        conn.commit()
        conn.close()
        self.out = self.dir / "diff.sqlite"
        self.report = self.dir / "report.json"

    def tearDown(self):
        self.tmp.cleanup()

    def test_census_and_kinds(self):
        rep = run_diff(self.live, self.era, self.out, self.report)
        self.assertEqual(rep["live"]["meta"]["build_version"], "1.0.0.1")
        self.assertEqual(rep["era"]["meta"]["product"], "wow_classic_era")
        self.assertEqual(rep["tables"]["live_only"], 1)
        self.assertEqual(rep["tables"]["era_only"], 1)
        self.assertIn("NoIdTable", rep["tables"]["skipped_no_id"])
        census = {c["table"]: c for c in rep["census"]}
        self.assertEqual(census["LiveOnly"]["status"], "live_only")
        self.assertEqual(census["EraOnly"]["status"], "era_only")
        item = census["ItemSparse"]
        self.assertEqual((item["both"], item["only_live"], item["only_era"], item["changed"]), (3, 1, 0, 1))
        self.assertTrue(census["NoIdTable"]["skipped_no_id"])
        self.assertIsNone(census["NoIdTable"]["both"])
        # SharedExtra: EraOnlyCol only on era side (both fixtures have it, so none) -- check only_* empty
        self.assertEqual(census["SharedExtra"]["only_live_columns"], [])
        self.assertEqual(census["SharedExtra"]["only_era_columns"], ["ExtraEraCol"])
        kinds = rep["kinds"]
        # item 1,4 unchanged; 2 changed (name, quality, class); 3 only-live
        self.assertEqual(kinds["item"]["counts"], {"unchanged": 2, "changed": 1, "only_live": 1, "only_era": 0})
        self.assertEqual(kinds["spell"]["counts"]["unchanged"], 1)
        self.assertEqual(kinds["spell"]["counts"]["only_live"], 1)
        self.assertEqual(kinds["quest"]["counts"]["unchanged"], 2)
        self.assertEqual(kinds["npc"]["counts"]["unchanged"], 2)
        self.assertEqual(kinds["object"]["counts"]["unchanged"], 2)
        # Diff DB contents
        conn = sqlite3.connect(self.out)
        rows = conn.execute(
            "SELECT entity_id, verdict, changed_fields_json FROM diff_entity WHERE kind='item' ORDER BY CAST(entity_id AS INTEGER)"
        ).fetchall()
        self.assertEqual([r[0] for r in rows], ["1", "2", "3", "4"])
        changed2 = json.loads(rows[1][2])
        self.assertEqual(changed2.get("name"), "changed")
        self.assertEqual(changed2.get("quality"), "changed")
        self.assertEqual(changed2.get("class"), "changed")
        self.assertNotIn("item_level", changed2)
        changed3 = json.loads(rows[2][2])
        self.assertEqual(changed3.get("name"), "only-live")
        meta = dict(conn.execute("SELECT key, value FROM diff_meta"))
        self.assertEqual(meta["live._meta.build_key"], "livekey")
        self.assertEqual(meta["era._meta.build_key"], "erakey")
        conn.close()

    def test_same_file_refused(self):
        with self.assertRaises(ValueError):
            run_diff(self.live, self.live, self.out, self.report)

    def test_missing_meta_refused(self):
        bad = self.dir / "bad.sqlite"
        _make(bad, meta=False)
        # _meta table exists but empty here; build a truly meta-less file instead
        bad2 = self.dir / "bad2.sqlite"
        conn = sqlite3.connect(bad2)
        conn.execute("CREATE TABLE Foo(ID INTEGER)")
        conn.commit(); conn.close()
        with self.assertRaises(ValueError):
            run_diff(bad2, self.era, self.out, self.report)

    def test_determinism_and_readonly(self):
        live_hash, era_hash = _sha(self.live), _sha(self.era)
        run_diff(self.live, self.era, self.out, self.report)
        first = Path(self.out).read_bytes()
        out2, report2 = self.dir / "diff2.sqlite", self.dir / "report2.json"
        run_diff(self.live, self.era, out2, report2)
        self.assertEqual(first, Path(out2).read_bytes())
        self.assertEqual(_sha(self.live), live_hash)
        self.assertEqual(_sha(self.era), era_hash)

    def test_cli_diff_exports(self):
        rc = cli_main(["diff-exports", "--live", str(self.live), "--era", str(self.era),
                       "--out", str(self.out), "--report-json", str(self.report)])
        self.assertEqual(rc, 0)
        self.assertTrue(self.report.is_file())


if __name__ == "__main__":
    unittest.main()
