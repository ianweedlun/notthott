"""check_defs_coverage tests on a synthetic tiny export + fixture DBDs.

No real export or WOWDBDefs data is used: ``setUp`` writes miniature
``.dbd`` files and a miniature ``_tables``/``_columns``/``_meta`` sqlite
catalogue into a temp directory.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from validation import check_defs_coverage  # noqa: E402

WIDGETS_DBD = """\
COLUMNS
int ID
int<Other::ID> OtherID
int Field_9_9_9_000? // placeholder, renamed upstream
float Values
int<Ghost::ID> GhostID

LAYOUT 11111111
BUILD 1.0.0.100
$id$ID<32>
OtherID<32>
Field_9_9_9_000<32>
Values<32>[2]
GhostID<32>
"""

OTHER_DBD = """\
COLUMNS
int ID
locstring Name_lang

LAYOUT 22222222
BUILD 1.0.0.100
$id$ID<32>
Name_lang
"""

GADGETS_DBD = """\
COLUMNS
int ID
int Amount

LAYOUT 33333333
BUILD 2.0.0.200
$id$ID<32>
Amount<32>
"""


class CheckDefsCoverageTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        root = Path(self.tmp.name)
        self.defs = root / "definitions"
        self.defs.mkdir()
        (self.defs / "Widgets.dbd").write_text(WIDGETS_DBD)
        (self.defs / "Other.dbd").write_text(OTHER_DBD)
        (self.defs / "Gadgets.dbd").write_text(GADGETS_DBD)
        self.db = root / "tiny.sqlite"
        con = sqlite3.connect(self.db)
        con.executescript(
            """
            CREATE TABLE _meta (key TEXT, value TEXT);
            CREATE TABLE _tables (table_name TEXT, layout_hash TEXT, status TEXT);
            CREATE TABLE _columns (
                table_name TEXT, column_name TEXT, ordinal INTEGER,
                dbd_name TEXT, array_index INTEGER, kind TEXT, bits INTEGER,
                is_id INTEGER, is_relation INTEGER,
                ref_table TEXT, ref_column TEXT);
            """
        )
        con.execute("INSERT INTO _meta VALUES ('build_version', '1.0.0.100')")
        con.executemany(
            "INSERT INTO _tables VALUES (?, ?, ?)",
            [
                ("Widgets", "11111111", "ok"),
                ("Other", "22222222", "ok"),
                # Layout 99999999 is in no DBD block and build 1.0.0.100 does
                # not match Gadgets' BUILD 2.0.0.200: undefined layout.
                ("Gadgets", "99999999", "ok"),
                # Exporter skipped it, but the pin DOES define layout
                # 33333333 (only under BUILD 2.0.0.200): snapshot lag.
                ("Ghost", "33333333", "no_definition"),
            ],
        )
        cols = [
            # Widgets: ID, OtherID (FK ok), renamed placeholder, Values[2],
            # GhostID (FK to a table absent from the export).
            ("Widgets", "ID", 0, "ID", None, "int", 32, 1, 0, None, None),
            ("Widgets", "OtherID", 1, "OtherID", None, "int", 32, 0, 0, "Other", "ID"),
            ("Widgets", "Field_9_9_9_000", 2, "Field_9_9_9_000", None, "int", 32, 0, 0, None, None),
            ("Widgets", "Values_0", 3, "Values", 0, "float", 32, 0, 0, None, None),
            ("Widgets", "Values_1", 4, "Values", 1, "float", 32, 0, 0, None, None),
            # DBD pin adds ref Ghost::ID here; the tiny export has none.
            ("Widgets", "GhostID", 5, "GhostID", None, "int", 32, 0, 0, None, None),
            ("Other", "ID", 0, "ID", None, "int", 32, 1, 0, None, None),
            ("Other", "Name_enUS", 1, "Name_lang", None, "string", 0, 0, 0, None, None),
            # Gadgets has no defined layout, so its export columns are
            # not counted as matched.
            ("Gadgets", "ID", 0, "ID", None, "int", 32, 1, 0, None, None),
            ("Gadgets", "Amount", 1, "Amount", None, "int", 32, 0, 0, None, None),
        ]
        con.executemany("INSERT INTO _columns VALUES (?,?,?,?,?,?,?,?,?,?,?)", cols)
        con.commit()
        con.close()

    def tearDown(self):
        self.tmp.cleanup()

    def run_check(self):
        return check_defs_coverage.check_coverage(str(self.db), str(self.defs))

    def test_coverage_math_and_array_expansion(self):
        r = self.run_check()
        self.assertEqual(r["tables_total"], 4)
        # Widgets + Other defined by layout; Gadgets undefined; Ghost has
        # no DBD file at all.
        self.assertEqual(r["tables_with_defined_layout"], 2)
        self.assertEqual(r["matched_by"], {"layout": 2, "build": 0})
        # Widgets 6 (3 scalars + Values[2] + GhostID) + Other 2.
        self.assertEqual(r["columns_total"], 8)
        self.assertEqual(r["columns_matched"], 8)
        self.assertEqual(r["columns_unmatched_export"], 0)
        self.assertEqual(r["columns_unmatched_dbd"], 0)

    def test_no_rename_when_names_match(self):
        # Fixture DBD still uses the placeholder name, matching the export.
        r = self.run_check()
        self.assertEqual(r["renamed_columns"], [])

    def test_rename_detected_when_dbd_name_changes(self):
        (self.defs / "Widgets.dbd").write_text(
            WIDGETS_DBD.replace("Field_9_9_9_000", "RenamedField")
        )
        r = self.run_check()
        self.assertEqual(
            r["renamed_columns"],
            [
                {
                    "table": "Widgets",
                    "ordinal": 2,
                    "export_name": "Field_9_9_9_000",
                    "dbd_name": "RenamedField",
                    "array_index": None,
                }
            ],
        )

    def test_missing_fk_target_and_addition(self):
        r = self.run_check()
        # Ghost IS a _tables row (no_definition), so as an FK target table
        # it is present in the export catalogue: no missing targets. The
        # FK addition (export ref NULL, DBD ref Ghost::ID) is reported.
        self.assertEqual(r["missing_fk_target_tables"], 0)
        self.assertEqual(r["missing_fk_targets"], [])
        self.assertEqual(
            r["fk_additions"],
            [
                {
                    "table": "Widgets",
                    "column": "GhostID",
                    "ordinal": 5,
                    "ref_table": "Ghost",
                    "ref_column": "ID",
                }
            ],
        )
        self.assertEqual(r["fk_differences"], [])

    def test_undefined_layout_and_missing_file(self):
        r = self.run_check()
        self.assertEqual(
            r["undefined_layouts"],
            [{"table": "Gadgets", "layout_hash": "99999999", "build": "1.0.0.100"}],
        )
        # No Ghost.dbd fixture exists.
        self.assertEqual(r["missing_dbd_files"], ["Ghost"])

    def test_no_definition_snapshot_lag_flag(self):
        r = self.run_check()
        self.assertEqual(len(r["no_definition"]), 1)
        nd = r["no_definition"][0]
        self.assertEqual(nd["table"], "Ghost")
        self.assertEqual(nd["status"], "no_definition")
        # Ghost has no .dbd file, so it cannot be pin-defined.
        self.assertFalse(nd["defined_in_dbd_pin"])

    def test_no_definition_defined_in_pin_is_snapshot_lag(self):
        # Gadgets' layout 33333333 IS in the pin; mark it no_definition in
        # the export and it must flag as snapshot lag, not undefined.
        con = sqlite3.connect(self.db)
        con.execute(
            "UPDATE _tables SET status='no_definition', layout_hash='33333333'"
            " WHERE table_name='Gadgets'"
        )
        con.execute("DELETE FROM _columns WHERE table_name='Gadgets'")
        con.commit()
        con.close()
        r = self.run_check()
        gad = [n for n in r["no_definition"] if n["table"] == "Gadgets"]
        self.assertEqual(len(gad), 1)
        self.assertTrue(gad[0]["defined_in_dbd_pin"])
        self.assertNotIn("Gadgets", [u["table"] for u in r["undefined_layouts"]])

    def test_missing_fk_target_absent_table(self):
        # Widgets.GhostID -> Ghost::ID, and Ghost.dbd does not exist, but
        # Ghost IS in _tables, so per the coverage definition (target not
        # in export _tables) it is present. Point the FK at a truly absent
        # table to exercise the missing-target path.
        (self.defs / "Widgets.dbd").write_text(
            WIDGETS_DBD.replace("Ghost::ID", "Nowhere::ID")
        )
        r = self.run_check()
        self.assertEqual(
            r["missing_fk_targets"],
            [{"ref_table": "Nowhere", "columns": ["Widgets.GhostID"]}],
        )

    def test_exit_code_and_json(self):
        out = Path(self.tmp.name) / "report.json"
        rc = check_defs_coverage.main(
            ["--export", str(self.db), "--defs", str(self.defs), "--json", str(out)]
        )
        self.assertEqual(rc, 1)  # undefined layout + no_definition rows
        data = json.loads(out.read_text())
        self.assertEqual(data["tables_total"], 4)
        self.assertEqual(data["build_version"], "1.0.0.100")

    def test_clean_export_exit_zero(self):
        con = sqlite3.connect(self.db)
        con.execute("DELETE FROM _tables WHERE table_name IN ('Gadgets', 'Ghost')")
        con.execute("DELETE FROM _columns WHERE table_name='Gadgets'")
        con.commit()
        con.close()
        rc = check_defs_coverage.main(
            ["--export", str(self.db), "--defs", str(self.defs)]
        )
        self.assertEqual(rc, 0)


if __name__ == "__main__":
    unittest.main()
