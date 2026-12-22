"""Validation harness, benchmark, load-test, and template tests (synthetic data)."""

from __future__ import annotations

import csv
import json
import sqlite3
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_notthott import make_db  # noqa: E402

from validation import benchmark, harness, loadtest, make_template  # noqa: E402


def make_large_db(path: str) -> None:
    make_db(path)
    conn = sqlite3.connect(path)
    existing_items = {row[0] for row in conn.execute("SELECT ID FROM Item")}
    existing_sparse = {row[0] for row in conn.execute("SELECT ID FROM ItemSparse")}
    existing_spells = {row[0] for row in conn.execute("SELECT ID FROM Spell")}
    existing_names = {row[0] for row in conn.execute("SELECT ID FROM SpellName")}
    for ident in range(1, 31):
        if ident not in existing_items:
            conn.execute(
                "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) VALUES (?,?,?,?,?,?)",
                (ident, 2, 7, 1, 21, 1),
            )
        if ident != 17 and ident not in existing_sparse:
            conn.execute(
                "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, "
                "OverallQualityID, InventoryType) VALUES (?,?,?,?,?,?,?)",
                (ident, f"Item {ident}", "", ident, 1, 1, 21),
            )
        if ident not in existing_spells:
            conn.execute(
                "INSERT INTO Spell(ID, NameSubtext_lang, Description_lang, AuraDescription_lang) VALUES (?,?,?,?)",
                (ident, "", "", ""),
            )
        if ident not in existing_names:
            conn.execute("INSERT INTO SpellName(ID, Name_lang) VALUES (?,?)", (ident, f"Spell {ident}"))
    conn.commit()
    conn.close()


def write_expected(path: Path, rows: list[tuple[str, int, str, str]]) -> None:
    with path.open("w", newline="", encoding="utf-8") as fh:
        writer = csv.writer(fh)
        writer.writerow(["kind", "id", "field", "expected", "source", "url", "retrieved_at"])
        for kind, ident, field, expected in rows:
            writer.writerow([kind, ident, field, expected, "synthetic fixture", "https://example.invalid", "2026-12-21T00:00:00Z"])


class ValidationHarnessTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_large_db(self.db)

    def tearDown(self):
        self.tmp.cleanup()

    def _rows(self, include_missing: bool = False) -> list[tuple[str, int, str, str]]:
        rows: list[tuple[str, int, str, str]] = []
        for ident in range(1, 31):
            if ident == 17 and not include_missing:
                continue
            if ident == 17:
                expected = "Missing"
            elif ident == 25:
                expected = "Worn Shortsword"
            elif ident == 18:
                expected = "Test Sword"
            else:
                expected = f"Item {ident}"
            rows.append(("item", ident, "name", expected))
        for ident in range(1, 31):
            if ident == 3:
                expected = "Test Null"
            elif ident == 1:
                expected = "Word of Recall (OLD)"
            elif ident == 2:
                expected = "Spark"
            else:
                expected = f"Spell {ident}"
            rows.append(("spell", ident, "name", expected))
        return rows

    def test_clean_59_entity_run(self):
        expected = Path(self.tmp.name) / "expected.csv"
        write_expected(expected, self._rows(include_missing=False))
        report_path = Path(self.tmp.name) / "report.json"
        mismatch_path = Path(self.tmp.name) / "mismatches.csv"
        rc = harness.main(
            [
                "--db",
                self.db,
                "--expected",
                str(expected),
                "--out",
                str(report_path),
                "--mismatches",
                str(mismatch_path),
            ]
        )
        self.assertEqual(rc, 0)
        report = json.loads(report_path.read_text())
        self.assertEqual(report["entities"], 59)
        self.assertEqual(report["status_counts"].get("match", 0), 59)
        self.assertEqual(report["mismatches"], [])
        self.assertEqual(report["provenance_coverage"]["ratio"], 1.0)
        self.assertEqual(mismatch_path.read_text().strip().splitlines(), ["kind,id,field,expected,actual,source,url,retrieved_at,status,provenance_status"])

    def test_mismatch_and_exit_code(self):
        expected = Path(self.tmp.name) / "expected.csv"
        write_expected(expected, self._rows(include_missing=True))
        report_path = Path(self.tmp.name) / "report.json"
        mismatch_path = Path(self.tmp.name) / "mismatches.csv"
        rc = harness.main(
            [
                "--db",
                self.db,
                "--expected",
                str(expected),
                "--out",
                str(report_path),
                "--mismatches",
                str(mismatch_path),
            ]
        )
        self.assertEqual(rc, 1)
        report = json.loads(report_path.read_text())
        self.assertEqual(report["entities"], 60)
        self.assertEqual(report["status_counts"].get("mismatch", 0), 1)
        self.assertEqual(report["mismatches"][0]["kind"], "item")
        self.assertEqual(report["mismatches"][0]["id"], 17)
        self.assertIn("item,17,name", mismatch_path.read_text().splitlines()[1])

    def test_entity_count_bounds(self):
        expected = Path(self.tmp.name) / "expected.csv"
        write_expected(expected, self._rows(include_missing=False)[:10])
        rc = harness.main(
            [
                "--db",
                self.db,
                "--expected",
                str(expected),
                "--out",
                str(Path(self.tmp.name) / "r.json"),
                "--mismatches",
                str(Path(self.tmp.name) / "m.csv"),
            ]
        )
        self.assertEqual(rc, 2)

    def test_template_generator(self):
        path = Path(self.tmp.name) / "template.csv"
        import io
        from contextlib import redirect_stdout

        with redirect_stdout(io.StringIO()):
            rc = make_template.main(["--entities", "60", "--out", str(path)])
        self.assertEqual(rc, 0)
        with path.open(newline="", encoding="utf-8") as fh:
            rows = list(csv.DictReader(fh))
        self.assertEqual(len(rows), 60)
        self.assertTrue(all(row["expected"] == "" for row in rows))


class BenchmarkLoadTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)

    def tearDown(self):
        self.tmp.cleanup()

    def test_benchmark_report(self):
        report = benchmark.build_report(self.db, iterations=3, item_id=25, spell_id=1, term="Worn")
        self.assertEqual(report["item_detail"]["iterations"], 3)
        self.assertEqual(report["spell_detail"]["iterations"], 3)
        self.assertTrue(report["search"]["cap_respected"])
        self.assertLessEqual(max(report["search"]["result_counts"]), 20)
        self.assertIn("query_plans", report)
        self.assertIn("recommendations", report)

    def test_loadtest_is_read_only_and_capped(self):
        report = loadtest.run_load(self.db, requests=40, concurrency=8, search_term="Worn")
        self.assertEqual(report["errors"], 0)
        self.assertTrue(report["search_counts_within_cap"])
        self.assertLessEqual(report["search_counts_max"], 20)
        self.assertEqual(report["forbidden_negative_check"]["status"], 404)
        self.assertEqual(report["forbidden_requests_made"], 0)


if __name__ == "__main__":
    unittest.main()
