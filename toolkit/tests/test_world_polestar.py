"""Polestar forever-db importer tests on a tiny synthetic fixture package.

No real Polestar data is used: ``tests/fixtures/polestar-tiny`` is a
hand-built miniature package (15 tables, a handful of ``Synthetic ...``
rows, schemas exercising type/enum/minimum/minLength/required/
additionalProperties and nested objects). The real package is imported
only outside the repo by the import card's acceptance run.
"""

from __future__ import annotations

import contextlib
import hashlib
import io
import json
import shutil
import sqlite3
import tempfile
import unittest
from pathlib import Path

from notthott import cli as cli_mod
from notthott import world_polestar

FIXTURE = Path(__file__).resolve().parent / "fixtures" / "polestar-tiny"
RETRIEVED = "2026-12-22T00:00:00+00:00"
EXPECTED_COUNTS = {
    "quest": 2,
    "quest_start": 1,
    "quest_end": 1,
    "quest_objective": 2,
    "quest_prereq": 1,
    "quest_reward": 2,
    "npc": 2,
    "object": 1,
    "spawn": 2,
    "item": 2,
    "item_source": 1,
    "ui_map": 1,
    "mechanic": 1,
    "step": 1,
    "note": 0,
}


def _logical_dump(db_path: Path) -> str:
    conn = sqlite3.connect(f"file:{db_path}?mode=ro", uri=True)
    try:
        return "\n".join(conn.iterdump())
    finally:
        conn.close()


class PolestarImportTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp(prefix="polestar-test-"))
        self.addCleanup(lambda: shutil.rmtree(self.root, ignore_errors=True))
        self.package = self.root / "package"
        shutil.copytree(FIXTURE, self.package)
        self.out = self.root / "world-polestar.sqlite"

    def _import(self, out=None, package=None):
        return world_polestar.import_polestar(
            package or self.package,
            out or self.out,
            retrieved_at=RETRIEVED,
        )

    def test_counts_provenance_and_meta(self):
        report = self._import()
        self.assertEqual(report["counts"], EXPECTED_COUNTS)
        self.assertEqual(report["schema_errors"], 0)
        self.assertEqual(report["source"], "world:polestar")
        self.assertEqual(report["source_version"], "2026.12.1")
        self.assertEqual(report["target_build"], "1.60.1.71346")
        self.assertEqual(
            report["source_commit"],
            "ca47a79499df17026c035db02f5f7e173740856e",
        )

        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            tables = {
                row[0]
                for row in conn.execute(
                    "SELECT name FROM sqlite_master WHERE type='table'"
                )
            }
            self.assertEqual(tables, set(world_polestar.TABLES) | {"import_meta"})
            for table, expected in EXPECTED_COUNTS.items():
                self.assertEqual(
                    conn.execute(f'SELECT COUNT(*) FROM "{table}"').fetchone()[0],
                    expected,
                    table,
                )
            # Provenance stamps on every row of every table.
            prov = (
                "source, source_version, target_build, source_commit, retrieved_at"
            )
            for table in world_polestar.TABLES:
                rows = conn.execute(f'SELECT {prov} FROM "{table}"').fetchall()
                for row in rows:
                    self.assertEqual(
                        row,
                        (
                            "world:polestar",
                            "2026.12.1",
                            "1.60.1.71346",
                            "ca47a79499df17026c035db02f5f7e173740856e",
                            RETRIEVED,
                        ),
                        table,
                    )
            # Absent fields import as NULL (missing, not empty); booleans as 0/1;
            # nested objects as JSON text.
            row = conn.execute(
                "SELECT title, repeatable, money_copper FROM quest WHERE id = 9002"
            ).fetchone()
            self.assertEqual(row, (None, None, None))
            row = conn.execute(
                "SELECT repeatable, side FROM quest WHERE id = 9001"
            ).fetchone()
            self.assertEqual(row, (0, 0))
            place = conn.execute("SELECT place FROM step WHERE quest = 9001").fetchone()[0]
            self.assertEqual(json.loads(place), {"map": 0, "x": 1.0, "y": 2.0})

            meta = dict(conn.execute("SELECT key, value FROM import_meta").fetchall())
            self.assertEqual(meta["source"], "world:polestar")
            self.assertEqual(meta["clientBuild"], "1.60.1.71346")
            self.assertEqual(meta["schemaVersion"], "1")
            self.assertEqual(meta["schema_errors"], "0")
            self.assertEqual(meta["index_counts_match"], "true")
            self.assertEqual(json.loads(meta["counts_json"]), EXPECTED_COUNTS)
            self.assertEqual(
                json.loads(meta["coverage_json"]),
                [{"of": 2, "what": "quests published", "with": 2}],
            )
            # Per-table sha256s match the fixture files on disk.
            for table in world_polestar.TABLES:
                data = (self.package / "data" / f"{table}.jsonl.sample").read_bytes()
                self.assertEqual(
                    meta[f"sha256:{table}"], hashlib.sha256(data).hexdigest(), table
                )
                self.assertEqual(meta[f"count:{table}"], str(EXPECTED_COUNTS[table]))
        finally:
            conn.close()

    def test_db_opens_read_only(self):
        self._import()
        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            self.assertEqual(
                conn.execute("SELECT COUNT(*) FROM quest").fetchone()[0], 2
            )
            with self.assertRaises(sqlite3.OperationalError):
                conn.execute("INSERT INTO quest (id) VALUES (1)")
        finally:
            conn.close()

    def test_lookup_indexes_present_and_used(self):
        """The page-join indexes exist and a spawn lookup uses the index."""
        self._import()
        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            def index_columns(table):
                found = {}
                for row in conn.execute(f'PRAGMA index_list("{table}")'):
                    name = row[1]
                    found[name] = tuple(
                        r[2] for r in conn.execute(f'PRAGMA index_info("{name}")')
                    )
                return found

            spawn_indexes = index_columns("spawn")
            self.assertEqual(
                spawn_indexes.get("idx_spawn_kind_id"), ("kind", "id")
            )
            self.assertIn(("item",), index_columns("item_source").values())
            for table in world_polestar.TABLES:
                columns = {
                    r[1] for r in conn.execute(f'PRAGMA table_info("{table}")')
                }
                if "quest" in columns:
                    self.assertIn(
                        ("quest",), index_columns(table).values(), table
                    )

            plan = [
                r[3]
                for r in conn.execute(
                    "EXPLAIN QUERY PLAN SELECT map, x, y, z FROM spawn "
                    "WHERE kind = 'npc' AND id = 9001"
                )
            ]
            self.assertTrue(
                any("USING INDEX idx_spawn_kind_id" in p for p in plan), plan
            )
            self.assertFalse(any(p.startswith("SCAN") for p in plan), plan)
        finally:
            conn.close()

    def test_schema_violation_refuses_with_first_error_verbatim(self):
        quest_path = self.package / "data" / "quest.jsonl.sample"
        lines = quest_path.read_text(encoding="utf-8").splitlines()
        bad = json.loads(lines[0])
        bad["level"] = "high"
        lines[0] = json.dumps(bad, sort_keys=True)
        quest_path.write_text("\n".join(lines) + "\n", encoding="utf-8")
        with self.assertRaises(ValueError) as ctx:
            self._import()
        message = str(ctx.exception)
        self.assertIn("quest.jsonl.sample:1:", message)
        self.assertIn("$.level: 'high' is not of type 'integer'", message)
        self.assertFalse(self.out.exists())

    def test_missing_required_and_extra_property_refused(self):
        start_path = self.package / "data" / "quest_start.jsonl.sample"
        row = json.loads(start_path.read_text(encoding="utf-8").strip())
        del row["kind"]
        start_path.write_text(json.dumps(row) + "\n", encoding="utf-8")
        with self.assertRaises(ValueError) as ctx:
            self._import()
        self.assertIn("'kind' is a required property", str(ctx.exception))
        self.assertFalse(self.out.exists())

        # Restore, then an enum violation in quest_objective.
        shutil.rmtree(self.package)
        shutil.copytree(FIXTURE, self.package)
        obj_path = self.package / "data" / "quest_objective.jsonl.sample"
        rows = [json.loads(x) for x in obj_path.read_text(encoding="utf-8").splitlines()]
        rows[0]["kind"] = "dance"
        obj_path.write_text(
            "".join(json.dumps(r) + "\n" for r in rows), encoding="utf-8"
        )
        with self.assertRaises(ValueError) as ctx:
            self._import()
        self.assertIn("is not one of", str(ctx.exception))
        self.assertFalse(self.out.exists())

    def test_datapackage_hash_mismatch_refused(self):
        # Corrupt a row in a schema-valid way: sha256 gate must refuse.
        npc_path = self.package / "data" / "npc.jsonl.sample"
        rows = [json.loads(x) for x in npc_path.read_text(encoding="utf-8").splitlines()]
        rows[0]["name"] = "Synthetic Renamed"
        npc_path.write_text(
            "".join(json.dumps(r, sort_keys=True) + "\n" for r in rows), encoding="utf-8"
        )
        with self.assertRaises(ValueError) as ctx:
            self._import()
        self.assertIn("sha256 mismatch for npc", str(ctx.exception))
        self.assertFalse(self.out.exists())

    def test_idempotent_rerun_same_logical_db(self):
        self._import()
        first = _logical_dump(self.out)
        out2 = self.root / "second.sqlite"
        self._import(out=out2)
        second = _logical_dump(out2)
        self.assertEqual(first, second)
        # Re-running onto the same path replaces it with the same content.
        self._import()
        self.assertEqual(_logical_dump(self.out), first)

    def test_refuses_to_write_into_repo(self):
        repo_out = Path(world_polestar.__file__).resolve().parents[2] / "nope.sqlite"
        with self.assertRaises(ValueError) as ctx:
            world_polestar.import_polestar(
                self.package, repo_out, retrieved_at=RETRIEVED
            )
        self.assertIn("refusing to write", str(ctx.exception))
        self.assertFalse(repo_out.exists())

    def test_cli_import_polestar(self):
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
            rc = cli_mod.main(
                [
                    "import-polestar",
                    "--package",
                    str(self.package),
                    "--out",
                    str(self.out),
                    "--retrieved-at",
                    RETRIEVED,
                ]
            )
        self.assertEqual(rc, 0)
        report = json.loads(buf.getvalue())
        self.assertEqual(report["counts"]["quest"], 2)
        self.assertEqual(report["schema_errors"], 0)
        self.assertTrue(self.out.exists())

    def test_cli_bad_package_returns_2(self):
        quest_path = self.package / "data" / "quest.jsonl.sample"
        quest_path.write_text('{"id": -5}\n', encoding="utf-8")
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            rc = cli_mod.main(
                [
                    "import-polestar",
                    "--package",
                    str(self.package),
                    "--out",
                    str(self.out),
                    "--retrieved-at",
                    RETRIEVED,
                ]
            )
        self.assertEqual(rc, 2)
        self.assertIn("is less than the minimum of 1", err.getvalue())
        self.assertFalse(self.out.exists())


if __name__ == "__main__":
    unittest.main()
