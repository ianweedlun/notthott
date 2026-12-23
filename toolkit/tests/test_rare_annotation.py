"""Rare Slice 1 (RARE-LAYER-BRIEF §4): headless rarenpc annotation tests.

Synthetic IDs and labels only — no world-layer text values (§8.2).
All fixture databases live in a tempdir outside the repo.
"""

from __future__ import annotations

import gzip
import hashlib
import io
import json
import sqlite3
import sys
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from notthott import oracle, rare_annotation  # noqa: E402
from test_oracle import _client, _polestar, _questie  # noqa: E402

REPO = Path(__file__).resolve().parents[2]
GENERATED_AT = "2026-12-22T00:00:00+00:00"

ENTRIES = {
    101: {"r": 2, "lv": [10, 12], "z": {"1": 3}, "i": [9001]},
    102: {"r": 4, "lv": [11, 11], "z": {"1": 1}, "i": [9002]},
    103: {"r": 4, "lv": [12, 14], "z": {"2": 2}, "i": []},
    104: {"r": 2, "lv": [9, 9], "z": {}, "i": [9004]},
    105: {"r": 4, "lv": [15, 16], "z": {"2": 5}, "i": [9005]},
    106: {"r": 4, "lv": [13, 13], "z": {"2": 1}, "i": [9006]},
}

EXPECTED = {
    "rarenpc_total": 6,
    "r2": 2,
    "r4": 4,
    "in_polestar": 6,
    "polestar_rank_match": 5,
    "polestar_rank24_total": 7,
    "polestar_rank24_not_curated": 2,
    "in_questie": 5,
    "questie_with_spawns": 3,
    "in_questie_no_spawns": 2,
    "not_in_questie": 1,
    "polestar_spawn_npc_kind": 2,
    "polestar_spawn_any_kind": 3,
    "spawn_either": 3,
    "spawn_none": 3,
    "in_client_creature": 1,
    "in_oracle": 6,
    "oracle_total": 8,
    "oracle_listed": 6,
    "oracle_not_listed": 2,
    "oracle_nonzero_zone": 4,
    "oracle_zone_missing": 2,
    "zone_12": 2,
    "zone_44": 2,
    "zone_17": 0,
    "zone_331": 0,
}


def _payload(entries=ENTRIES, *, data_hash=rare_annotation.DATA_HASH,
             meta_build=rare_annotation.META_BUILD, declared=None,
             artifact_build=rare_annotation.ARTIFACT_BUILD):
    return {
        "meta": {
            "hash": data_hash,
            "build": meta_build,
            "counts": {"rarenpc": len(entries) if declared is None else declared},
        },
        "sbuild": {"build": artifact_build},
        "rarenpc": {str(k): v for k, v in entries.items()},
    }


def _write_gz(path: Path, payload: dict) -> str:
    with gzip.open(path, "wt", encoding="utf-8") as fh:
        json.dump(payload, fh)
    return hashlib.sha256(path.read_bytes()).hexdigest()


def _db(path: Path, ddl: list[str], rows: dict[str, list[tuple]]) -> Path:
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


def _joins(tmp: Path) -> dict[str, Path]:
    client = _db(tmp / "client.sqlite",
                 ["CREATE TABLE Creature (ID INTEGER)"],
                 {"Creature": [(101,), (777,)]})
    questie = _db(tmp / "questie.sqlite",
                  ["CREATE TABLE npcs (id INTEGER, spawns TEXT)"],
                  {"npcs": [
                      (101, '{"1": [[1.0, 2.0]]}'),
                      (102, ""),
                      (103, '{"1": [[3.0, 4.0]]}'),
                      (105, None),
                      (106, '{"2": [[5.0, 6.0]]}'),
                  ]})
    polestar = _db(tmp / "polestar.sqlite",
                   ["CREATE TABLE npc (id INTEGER, rank INTEGER)",
                    "CREATE TABLE spawn (kind TEXT, id INTEGER)"],
                   {"npc": [(101, 2), (102, 4), (103, 4), (104, 2),
                            (105, 3), (106, 4), (201, 2), (202, 4)],
                    "spawn": [("npc", 103), ("npc", 106), ("npc", 999),
                              ("object", 105)]})
    oracle_db = _db(tmp / "oracle.sqlite",
                    ["CREATE TABLE npcs (id INTEGER, zone INTEGER)"],
                    {"npcs": [(101, 12), (102, 12), (103, 44), (104, 0),
                              (105, None), (106, 44), (301, 12), (302, 7)]})
    return {"client_db": client, "questie_db": questie,
            "polestar_db": polestar, "oracle_db": oracle_db}


class RareAnnotationTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.dir = Path(self.tmp.name)
        self.joins = _joins(self.dir)
        self.src = self.dir / "forever.json.gz"
        self.sha = _write_gz(self.src, _payload())
        self.out = self.dir / "rare.sqlite"

    def tearDown(self):
        self.tmp.cleanup()

    def build(self, **kw):
        kw.setdefault("expected_sha256", self.sha)
        kw.setdefault("expected_counts", dict(EXPECTED))
        kw.setdefault("retrieved_at", GENERATED_AT)
        return rare_annotation.build_rare_annotation(
            self.src, self.out, **{**self.joins, **kw})

    def test_counts_close_and_match(self):
        report = self.build(dry_run=True)
        self.assertEqual(report["counts"], EXPECTED)
        self.assertTrue(report["dry_run"])
        self.assertFalse(self.out.exists())

    def test_build_writes_provenance_and_status(self):
        manifest = self.dir / "manifest.json"
        self.build(manifest_out=manifest)
        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            rows = conn.execute(
                "SELECT id, source, source_commit, target_build, label,"
                " retrieved_at, r, evidence_json FROM rare_npc ORDER BY id"
            ).fetchall()
            self.assertEqual([r[0] for r in rows], [101, 102, 103, 104, 105, 106])
            for r in rows:
                self.assertEqual(r[1], "community:foreverdb")
                self.assertEqual(r[2], rare_annotation.SOURCE_COMMIT)
                self.assertEqual(r[3], rare_annotation.TARGET_BUILD)
                self.assertEqual(r[4], "rare")
                self.assertEqual(r[5], GENERATED_AT)
                ev = json.loads(r[7])
                self.assertIn("oracle_zone", ev)
                self.assertIn("rank_match", ev)
            by_id = {r[0]: json.loads(r[7]) for r in rows}
            self.assertFalse(by_id[105]["rank_match"])  # rank 3 vs r=4
            self.assertTrue(by_id[101]["rank_match"])
            self.assertTrue(by_id[105]["polestar_has_spawn_any_kind"])
            self.assertFalse(by_id[105]["polestar_has_spawn_npc_kind"])
            self.assertEqual(by_id[101]["oracle_zone"], 12)
            self.assertIsNone(by_id[104]["oracle_zone"])
            status = conn.execute(
                "SELECT rare_status, COUNT(*) FROM npc_rare_status"
                " GROUP BY rare_status").fetchall()
            self.assertEqual(dict(status), {"listed": 6, "not_listed": 2})
            labelled = conn.execute(
                "SELECT COUNT(*) FROM npc_rare_status"
                " WHERE rare_src='community:foreverdb'"
                " AND rare_build=?",
                (rare_annotation.TARGET_BUILD,)).fetchone()[0]
            self.assertEqual(labelled, 8)
            meta = dict(conn.execute("SELECT key, value FROM rare_manifest"))
            self.assertEqual(json.loads(meta["counts_json"]), EXPECTED)
            self.assertEqual(meta["source_sha256"], self.sha)
        finally:
            conn.close()
        doc = json.loads(manifest.read_text(encoding="utf-8"))
        self.assertEqual(doc["ids"], [101, 102, 103, 104, 105, 106])
        self.assertEqual(doc["counts"], EXPECTED)
        self.assertEqual(doc["source"], "community:foreverdb")
        self.assertEqual(doc["artifact_build"], rare_annotation.ARTIFACT_BUILD)
        self.assertEqual(doc["target_build"], rare_annotation.TARGET_BUILD)
        self.assertIn("2026-12-23 re-measure", doc["remeasure_note"])

    def test_drift_refuses_writes_nothing_and_dry_run_prints_table(self):
        bad = dict(EXPECTED, rarenpc_total=7)
        buf = io.StringIO()
        with redirect_stdout(buf), self.assertRaises(rare_annotation.RareAnnotationError):
            self.build(dry_run=True, expected_counts=bad)
        self.assertIn("rarenpc entries (unique IDs): 6", buf.getvalue())
        self.assertFalse(self.out.exists())
        with self.assertRaises(rare_annotation.RareAnnotationError):
            self.build(expected_counts=bad)
        self.assertFalse(self.out.exists())

    def test_rebuild_unchanged_pin_is_noop(self):
        self.build()
        before = self.out.read_bytes()
        report = self.build(retrieved_at="2027-01-01T00:00:00+00:00")
        self.assertTrue(report["noop"])
        self.assertEqual(report["retrieved_at"], GENERATED_AT)
        self.assertEqual(self.out.read_bytes(), before)
        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            self.assertEqual(
                conn.execute("SELECT COUNT(*) FROM rare_npc").fetchone()[0], 6)
        finally:
            conn.close()

    def test_repo_write_refused(self):
        inside = REPO / "toolkit" / "rare-test-should-not-exist.sqlite"
        with self.assertRaises(rare_annotation.RareAnnotationError):
            rare_annotation.build_rare_annotation(
                self.src, inside, **self.joins,
                expected_sha256=self.sha,
                expected_counts=dict(EXPECTED), retrieved_at=GENERATED_AT)
        self.assertFalse(inside.exists())

    def test_artifact_gates(self):
        cases = [
            _payload(data_hash="deadbeef"),
            _payload(meta_build="2099-01-01"),
            _payload(declared=99),
            _payload(artifact_build="9.9.9"),
            _payload({101: {"r": 3, "lv": [1, 2], "z": {}, "i": []}}),
            _payload({101: {"r": 2, "lv": [1], "z": {}, "i": []}}),
        ]
        for i, payload in enumerate(cases):
            with self.subTest(case=i):
                p = self.dir / f"bad{i}.json.gz"
                _write_gz(p, payload)
                with self.assertRaises(rare_annotation.RareAnnotationError):
                    rare_annotation.load_rarenpc(p)


class RareOracleTests(unittest.TestCase):
    """build_oracle rare= input: labelled columns, unknown without it."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.dir = Path(self.tmp.name)
        self.client = _client(self.dir / "client.sqlite")
        self.questie = _questie(self.dir / "questie.sqlite")
        self.polestar = _polestar(self.dir / "polestar.sqlite")
        self.out = self.dir / "oracle.sqlite"

    def tearDown(self):
        self.tmp.cleanup()

    def _annotation(self, source="community:foreverdb", ids=(501,)):
        path = self.dir / "rare.sqlite"
        _db(path,
            ["CREATE TABLE rare_npc (id INTEGER PRIMARY KEY)",
             "CREATE TABLE rare_manifest (key TEXT PRIMARY KEY, value TEXT)"],
            {"rare_npc": [(i,) for i in ids],
             "rare_manifest": [("source", source),
                               ("source_commit", rare_annotation.SOURCE_COMMIT),
                               ("target_build", rare_annotation.TARGET_BUILD)]})
        return path

    def _build(self, rare=None):
        return oracle.build_oracle(
            client=self.client, questie=self.questie, polestar=self.polestar,
            rare=rare, out=self.out, generated_at=GENERATED_AT)

    def test_rare_columns_labelled(self):
        report = self._build(rare=self._annotation())
        self.assertEqual(report["rare"]["listed_in_oracle"], 1)
        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        conn.row_factory = sqlite3.Row
        try:
            rows = {r["id"]: r for r in conn.execute("SELECT * FROM npcs")}
            self.assertEqual(rows[501]["rare_status"], "listed")
            self.assertEqual(rows[501]["rare_src"], "community:foreverdb")
            self.assertEqual(rows[501]["rare_build"],
                             rare_annotation.TARGET_BUILD)
            self.assertEqual(rows[502]["rare_status"], "not_listed")
            self.assertEqual(rows[502]["rare_src"], "community:foreverdb")
            meta = dict(conn.execute("SELECT key, value FROM oracle_meta"))
            self.assertEqual(meta["rare_target_build"],
                             rare_annotation.TARGET_BUILD)
            self.assertEqual(meta["rules_version"], oracle.ORACLE_RULES_VERSION)
        finally:
            conn.close()

    def test_without_rare_input_status_unknown(self):
        self._build()
        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            vals = conn.execute(
                "SELECT DISTINCT rare_status, rare_src, rare_build FROM npcs"
            ).fetchall()
            self.assertEqual(vals, [("unknown", None, None)])
        finally:
            conn.close()

    def test_wrong_source_annotation_refused(self):
        with self.assertRaises(ValueError):
            self._build(rare=self._annotation(source="client"))


class RareManifestTests(unittest.TestCase):
    def test_committed_manifest_matches_pin(self):
        path = (REPO / "toolkit" / "notthott" / "data"
                / "rare-annotation-manifest.json")
        doc = json.loads(path.read_text(encoding="utf-8"))
        self.assertEqual(doc["source"], "community:foreverdb")
        self.assertEqual(doc["source_commit"], rare_annotation.SOURCE_COMMIT)
        self.assertEqual(doc["target_build"], "1.60.1.71619")
        self.assertEqual(doc["target_build"], rare_annotation.TARGET_BUILD)
        self.assertEqual(doc["artifact_build"], "1.60.1.71542")
        self.assertEqual(doc["artifact_build"], rare_annotation.ARTIFACT_BUILD)
        self.assertEqual(doc["previous_target_build"], "1.60.1.71542")
        self.assertIn("no count moved", doc["remeasure_note"])
        self.assertEqual(doc["counts"], rare_annotation.EXPECTED_COUNTS)
        self.assertEqual(len(doc["ids"]), 414)
        self.assertEqual(doc["ids"], sorted(set(doc["ids"])))


if __name__ == "__main__":
    unittest.main()
