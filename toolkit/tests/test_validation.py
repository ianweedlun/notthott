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


def write_raw_expected(
    path: Path,
    rows: list[list[str]],
) -> None:
    with path.open("w", newline="", encoding="utf-8") as fh:
        writer = csv.writer(fh)
        writer.writerow(["kind", "id", "field", "expected", "source", "url", "retrieved_at"])
        writer.writerows(rows)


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

    def test_quality_field_maps_client_id(self):
        expected = Path(self.tmp.name) / "expected.csv"
        write_expected(
            expected,
            [
                ("item", 25, "quality", "Common"),
                ("item", 18, "quality", "Uncommon"),
            ],
        )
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
                "--min-entities",
                "2",
                "--max-entities",
                "2",
            ]
        )
        self.assertEqual(rc, 0)
        report = json.loads(report_path.read_text())
        self.assertEqual(report["entities"], 2)
        self.assertEqual(report["status_counts"].get("match", 0), 2)
        self.assertEqual(report["mismatches"], [])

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

    def test_expected_source_coverage_reported(self):
        expected = Path(self.tmp.name) / "expected.csv"
        write_expected(expected, self._rows())
        report_path = Path(self.tmp.name) / "report.json"
        mismatch_path = Path(self.tmp.name) / "mismatches.csv"
        rc = harness.main(
            [
                "--db", self.db,
                "--expected", str(expected),
                "--out", str(report_path),
                "--mismatches", str(mismatch_path),
            ]
        )
        self.assertEqual(rc, 0)
        report = json.loads(report_path.read_text())
        coverage = report["expected_source_coverage"]
        self.assertEqual(coverage["total"], 59)
        self.assertEqual(coverage["by_source"]["synthetic fixture"], 59)
        self.assertEqual(coverage["distinct_sources"], 1)
        self.assertEqual(coverage["external_rows"], 59)

    def test_run01_csv_shape(self):
        path = Path(__file__).resolve().parents[1] / "validation" / "expected.run01.csv"
        rows = harness.read_expected(str(path))
        entities = {(row["kind"], row["id"]) for row in rows}
        self.assertEqual(len(rows), 97)
        self.assertEqual(len(entities), 64)
        self.assertTrue(50 <= len(entities) <= 100)
        self.assertTrue(all(row["url"] and row["retrieved_at"] for row in rows))
        self.assertFalse(
            any(
                row["source"].startswith(("client:", "export", "local export"))
                for row in rows
            )
        )
        sources = {row["source"] for row in rows}
        self.assertTrue(any("Wowhead" in source for source in sources))
        self.assertTrue(any("Wiki" in source for source in sources))

    def test_missing_url_is_rejected(self):
        expected = Path(self.tmp.name) / "expected.csv"
        write_raw_expected(
            expected,
            [["item", "25", "name", "Worn Shortsword", "synthetic fixture", "", "2026-12-21T00:00:00Z"]],
        )
        rc = harness.main(
            [
                "--db", self.db,
                "--expected", str(expected),
                "--out", str(Path(self.tmp.name) / "r.json"),
                "--mismatches", str(Path(self.tmp.name) / "m.csv"),
            ]
        )
        self.assertEqual(rc, 2)

    def test_client_export_source_is_rejected(self):
        expected = Path(self.tmp.name) / "expected.csv"
        write_raw_expected(
            expected,
            [["item", "25", "name", "Worn Shortsword", "client:ItemSparse.Display_lang", "https://example.invalid", "2026-12-21T00:00:00Z"]],
        )
        rc = harness.main(
            [
                "--db", self.db,
                "--expected", str(expected),
                "--out", str(Path(self.tmp.name) / "r.json"),
                "--mismatches", str(Path(self.tmp.name) / "m.csv"),
            ]
        )
        self.assertEqual(rc, 2)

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

    def test_accept_known_mismatch_and_exit_zero(self):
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
                "--accept",
                "item:17:name=known synthetic fixture mismatch",
            ]
        )
        self.assertEqual(rc, 0)
        report = json.loads(report_path.read_text())
        self.assertEqual(report["status_counts"].get("accepted", 0), 1)
        self.assertEqual(report["status_counts"].get("mismatch", 0), 0)
        self.assertEqual(len(report["accepted"]), 1)
        self.assertEqual(report["accepted"][0]["key"], "item:17:name")
        self.assertEqual(report["accepted"][0]["acceptance_reason"], "known synthetic fixture mismatch")
        self.assertEqual(report["unaccepted_mismatches"], [])
        rows = list(csv.DictReader(mismatch_path.open(newline="", encoding="utf-8")))
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["status"], "accepted")
        self.assertEqual(rows[0]["id"], "17")

    def test_accept_requires_reason(self):
        expected = Path(self.tmp.name) / "expected.csv"
        write_expected(expected, self._rows(include_missing=True))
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
                "--accept",
                "item:17:name",
            ]
        )
        self.assertEqual(rc, 2)

    def test_accept_unknown_check_is_rejected(self):
        expected = Path(self.tmp.name) / "expected.csv"
        write_expected(expected, self._rows(include_missing=False))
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
                "--accept",
                "item:999999:name=no such check",
            ]
        )
        self.assertEqual(rc, 2)

    def test_accept_does_not_hide_unaccepted(self):
        expected = Path(self.tmp.name) / "expected.csv"
        write_expected(expected, self._rows(include_missing=True) + [("item", 18, "name", "Wrong")])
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
                "--accept",
                "item:17:name=known synthetic fixture mismatch",
            ]
        )
        self.assertEqual(rc, 1)
        report = json.loads((Path(self.tmp.name) / "r.json").read_text())
        self.assertEqual(report["status_counts"].get("accepted", 0), 1)
        self.assertEqual(report["status_counts"].get("mismatch", 0), 1)
        self.assertEqual(len(report["unaccepted_mismatches"]), 1)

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

    def test_soak_short_duration_is_read_only_and_capped(self):
        report = loadtest.run_soak(
            self.db,
            duration_s=2,
            concurrency=4,
            rate_limits={
                "page": 100_000,
                "search": 100_000,
                "item_detail": 100_000,
                "spell_detail": 100_000,
                "manifest": 100_000,
            },
            label="test",
        )
        self.assertEqual(report["errors"], 0)
        self.assertTrue(report["search_counts_within_cap"])
        self.assertEqual(report["forbidden_paths_status"]["/api/v1/export"], 404)
        self.assertTrue(report["db"]["read_only_unchanged"])
        self.assertGreater(report["requests_made"], 0)


if __name__ == "__main__":
    unittest.main()
