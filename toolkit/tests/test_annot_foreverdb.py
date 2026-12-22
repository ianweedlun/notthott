"""ForeverDB addon importer tests on a tiny synthetic gzip fixture.

No real ForeverDB data is used: each test builds a hand-written miniature
``forever.json`` document (one or two ``Synthetic ...`` rows per table),
gzips it in a temp dir, and imports it with the fixture's own
hash/build/sha256 pins. The real artifact is imported only outside the
repo by the import card's acceptance run.
"""

from __future__ import annotations

import contextlib
import gzip
import hashlib
import io
import json
import shutil
import sqlite3
import tempfile
import unittest
from pathlib import Path

from notthott import annot_foreverdb
from notthott import cli as cli_mod

RETRIEVED = "2026-12-22T00:00:00+00:00"
DATA_HASH = "synthetic-data-hash"
META_BUILD = "2026-01-01"
SOURCE_COMMIT = "syntheticcommit0000000000000000000000aa"


def _payload() -> dict:
    """One miniature document covering the subset plus excluded tables."""
    subset: dict[str, dict] = {
        "drop": {"19019": [[288, 5000], [999, 0]]},
        "seen": {"19019": {"288": 42}},
        "seenr": {"19019": {"288": 7}},
        "iprice": {"19019": [100, 10]},
        "vp": {"19019": {"2488": 5}},
        "vlim": {"19019": {"6270": 3}},
        "rprice": {"19019": [1, 2, 3, 4, 5]},
        "idis": {"19019": 123},
        "dloot": {"123": [19019, 9000]},
        "drule": {"7": [1, 2, 3, 4, 5, 6, 7]},
        "trainer": {"288": {"t": 1, "cl": 8, "s": {"100": [10, 0, 1, 10]}}},
        "tspell": {"100": {"n": "Synthetic Spell", "learn": 1}},
        "prank": {"1": {"2": [100, 200]}},
        "ptrn": {"1": [288]},
        "recipe": {"100": {"r": [[19019, 1]], "g": 1, "s": 231}},
        "skt": {"100": [1, 50, 100, 150, 200]},
        "sla": {"100": [231]},
        "smake": {"100": 19019},
        "rmade": {"19019": [100]},
        "gnode": {"19019": {"i": 19019, "k": "herb", "sk": 1, "z": 1}},
        "ftime": {"1-2": 300},
        "ftimeEst": {"1-2": 310},
        "tcost": {"1": 10},
        "legacy": {"1": "Synthetic Challenge"},
        "lcrit": {"1": {"455791": 1}},
        "explore": {"1": {"areas": [1], "width": 10, "height": 10}},
        "qrep": {"5": {"529": 10}},
        "nrep": {"288": 69},
        "krep": {"288": [[69, 5]]},
        "repitem": {"19019": {"4": 10, "5": 20, "6": 30}},
        "repkill": {"288": [1, 2, 3]},
        "repnpc": {"288": {"d": 69, "q": 5}},
        "repquest": {"5": [10, 20]},
        "repfoo": {"5": [[1, 2]]},
        "qtext": {"5": {"o": "Synthetic objective", "d": "Synthetic description"}},
    }
    excluded: dict[str, dict] = {
        "kovrep": {"69": 1},
        "kxp": {"288": 10},
        "gold": {"288": 5},
        "skin": {"288": [[1, 5000]]},
        "crit": {"1": [1, 2, 3]},
        "area": {"1": ["Synthetic Zone"]},
        "taxi": {"1": [1, 2]},
        "spell": {"100": ["Synthetic Spell"]},
        "item": {"19019": ["Synthetic Item", 5]},
        "npc": {"288": ["Synthetic NPC", None, 25, 25, 0]},
        "quest": {"5": ["Synthetic Quest", 20, 17]},
    }
    payload: dict = {
        "meta": {"hash": DATA_HASH, "build": META_BUILD, "schema": 1},
        "loc": {"enUS": {"item": {"19019": "Synthetic Item"}}},
        "src": {
            "_names": {"0": "clientloc", "1": "spells", "2": "client", "3": "questie"},
            "item": {"19019": 7, "288": 5},
            "npc": {"288": 3, "19019": 3, "5": 3},
            "quest": {"5": 9, "19019": 9},
            "obj": {"100": 5},
        },
        "sbuild": {"build": "1.60.1.71542"},
    }
    payload.update(subset)
    payload.update(excluded)
    return payload


def _write_gzip(path: Path, payload: dict) -> str:
    raw = json.dumps(payload, ensure_ascii=False, sort_keys=True).encode("utf-8")
    with gzip.open(path, "wb") as fh:
        fh.write(raw)
    return hashlib.sha256(path.read_bytes()).hexdigest()


def _logical_dump(db_path: Path) -> str:
    conn = sqlite3.connect(f"file:{db_path}?mode=ro", uri=True)
    try:
        return "\n".join(conn.iterdump())
    finally:
        conn.close()


class AnnotForeverDBImportTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp(prefix="annot-foreverdb-test-"))
        self.addCleanup(lambda: shutil.rmtree(self.root, ignore_errors=True))
        self.src = self.root / "forever.json.gz"
        self.sha256 = _write_gzip(self.src, _payload())
        self.out = self.root / "annot.sqlite"

    def _import(self, out=None, src=None, **overrides):
        kwargs = {
            "source_commit": SOURCE_COMMIT,
            "expected_sha256": self.sha256,
            "expected_data_hash": DATA_HASH,
            "expected_build": META_BUILD,
            "retrieved_at": RETRIEVED,
        }
        kwargs.update(overrides)
        return annot_foreverdb.import_foreverdb(src or self.src, out or self.out, **kwargs)

    def test_subset_filter_excludes_kovarel_and_duplicates(self):
        report = self._import()
        imported = report["imported_tables"]
        for name in ("drop", "seen", "seenr", "iprice", "idis", "trainer",
                     "recipe", "ftime", "legacy", "qrep", "repitem", "qtext"):
            self.assertIn(name, imported)
        # Dynamic rep* expansion: an unknown rep* table present in the
        # artifact is a reputation table and is imported.
        self.assertIn("repfoo", imported)
        for name in ("kovrep", "kxp", "gold", "skin", "crit", "area", "taxi",
                     "spell", "item", "npc", "quest", "loc", "meta", "src",
                     "sbuild"):
            self.assertNotIn(name, imported)
        self.assertEqual(report["kovarel_excluded"], ["kovrep"])
        self.assertIn("kovrep", report["excluded_tables"])
        self.assertIn("crit", report["excluded_tables"])

        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            tables = {
                row[0]
                for row in conn.execute(
                    "SELECT name FROM sqlite_master WHERE type='table'"
                )
            }
            self.assertEqual(tables, set(imported) | {"import_meta"})
            for name in ("kovrep", "kxp", "gold", "skin", "crit", "item", "npc"):
                self.assertNotIn(name, tables)
            self.assertEqual(report["counts"]["drop"], 1)
            self.assertEqual(report["counts"]["qtext"], 1)
            self.assertEqual(report["counts"]["repfoo"], 1)
            # Census covers every data table in the fixture document.
            self.assertEqual(
                report["census"]["data_tables"],
                len(_payload()) - 3,  # minus meta/loc/src
            )
            self.assertEqual(report["census"]["empty"], [])
        finally:
            conn.close()

    def test_provenance_stamps_and_src_badges(self):
        self._import()
        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            prov = (
                "layer, source, source_commit, data_hash, build, "
                "target_build, retrieved_at"
            )
            expected_prov = (
                "annot:foreverdb-addon",
                "annot:foreverdb-addon",
                SOURCE_COMMIT,
                DATA_HASH,
                META_BUILD,
                "1.60.1.71542",
                RETRIEVED,
            )
            for table in annot_foreverdb.resolve_subset_tables(_payload()):
                for row in conn.execute(f'SELECT {prov} FROM "{table}"'):
                    self.assertEqual(row, expected_prov, table)
            # Per-entity src masks: drop key is an item, trainer key an npc,
            # qtext key a quest; bits decode through src._names. The fixture
            # deliberately collides numeric IDs across entity kinds (19019
            # also has npc/quest masks, 288 an item mask, 5 an npc mask):
            # the table's own kind fills the scalar columns while
            # src_masks_json records every hit.
            row = conn.execute(
                "SELECT src_mask, src_entity, src_badge, seen_json, seenr_json "
                'FROM "drop" WHERE entity_key = \'19019\''
            ).fetchone()
            self.assertEqual(
                row,
                (7, "item", "clientloc,spells,client", '{"288": 42}', '{"288": 7}'),
            )
            row = conn.execute(
                "SELECT src_mask, src_entity, src_badge FROM trainer "
                "WHERE entity_key = '288'"
            ).fetchone()
            self.assertEqual(row, (3, "npc", "clientloc,spells"))
            row = conn.execute(
                "SELECT src_mask, src_entity, src_badge FROM qtext "
                "WHERE entity_key = '5'"
            ).fetchone()
            self.assertEqual(row, (9, "quest", "clientloc,questie"))
            # A key with no src entry (flight-time pair) stays NULL, and its
            # verbatim value survives untouched.
            row = conn.execute(
                "SELECT src_mask, value_json FROM ftime WHERE entity_key = '1-2'"
            ).fetchone()
            self.assertEqual(row, (None, "300"))
            row = conn.execute(
                'SELECT value_json FROM "drop" WHERE entity_key = \'19019\''
            ).fetchone()
            self.assertEqual(json.loads(row[0]), [[288, 5000], [999, 0]])

            meta = dict(conn.execute("SELECT key, value FROM import_meta").fetchall())
            self.assertEqual(meta["layer"], "annot:foreverdb-addon")
            self.assertEqual(meta["data_hash"], DATA_HASH)
            self.assertEqual(meta["sha256"], self.sha256)
            self.assertEqual(meta["qtext_role"], "annotation_only_not_primary_text")
            self.assertEqual(meta["provenance_note"], "source not recorded per field")
            self.assertEqual(meta["count:drop"], "1")
            self.assertEqual(
                json.loads(meta["kovarel_excluded_json"]), ["kovrep"]
            )
            src_names = {int(k): v for k, v in json.loads(meta["src_names_json"]).items()}
            self.assertEqual(src_names[2], "client")
        finally:
            conn.close()

    def test_db_opens_read_only(self):
        self._import()
        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            self.assertEqual(
                conn.execute("SELECT COUNT(*) FROM iprice").fetchone()[0], 1
            )
            with self.assertRaises(sqlite3.OperationalError):
                conn.execute("INSERT INTO iprice (entity_key) VALUES ('1')")
        finally:
            conn.close()

    def test_idempotent_rerun_same_logical_db(self):
        self._import()
        first = _logical_dump(self.out)
        out2 = self.root / "second.sqlite"
        self._import(out=out2)
        self.assertEqual(_logical_dump(out2), first)
        self._import()
        self.assertEqual(_logical_dump(self.out), first)

    def test_malformed_file_refuses(self):
        # Not gzip at all.
        bad = self.root / "bad.json.gz"
        bad.write_bytes(b"this is not gzip")
        with self.assertRaises(ValueError) as ctx:
            self._import(out=self.root / "bad.sqlite", src=bad)
        self.assertIn("sha256 mismatch", str(ctx.exception))
        with self.assertRaises(ValueError) as ctx:
            self._import(
                out=self.root / "bad.sqlite", src=bad, expected_sha256=None
            )
        self.assertIn("gzipped JSON", str(ctx.exception))
        self.assertFalse((self.root / "bad.sqlite").exists())

        # Gzipped but not JSON.
        bad2 = self.root / "bad2.json.gz"
        with gzip.open(bad2, "wb") as fh:
            fh.write(b"{not json")
        sha2 = hashlib.sha256(bad2.read_bytes()).hexdigest()
        with self.assertRaises(ValueError) as ctx:
            self._import(out=self.root / "bad2.sqlite", src=bad2, expected_sha256=sha2)
        self.assertIn("gzipped JSON", str(ctx.exception))
        self.assertFalse((self.root / "bad2.sqlite").exists())

        # Valid gzip/JSON but wrong meta.hash pin.
        with self.assertRaises(ValueError) as ctx:
            self._import(expected_data_hash="some-other-hash")
        self.assertIn("meta.hash mismatch", str(ctx.exception))
        self.assertFalse(self.out.exists())

        # A subset table with the wrong shape (list, not keyed object).
        payload = _payload()
        payload["drop"] = [[288, 5000]]
        src3 = self.root / "bad3.json.gz"
        sha3 = _write_gzip(src3, payload)
        with self.assertRaises(ValueError) as ctx:
            self._import(out=self.root / "bad3.sqlite", src=src3, expected_sha256=sha3)
        self.assertIn("subset table 'drop' is list", str(ctx.exception))
        self.assertFalse((self.root / "bad3.sqlite").exists())

    def test_refuses_to_write_into_repo(self):
        repo_out = Path(annot_foreverdb.__file__).resolve().parents[2] / "nope.sqlite"
        with self.assertRaises(ValueError) as ctx:
            self._import(out=repo_out)
        self.assertIn("refusing to write", str(ctx.exception))
        self.assertFalse(repo_out.exists())

    def test_cli_import_foreverdb(self):
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
            rc = cli_mod.main(
                [
                    "import-foreverdb",
                    "--src", str(self.src),
                    "--out", str(self.out),
                    "--source-commit", SOURCE_COMMIT,
                    "--expected-sha256", self.sha256,
                    "--expected-data-hash", DATA_HASH,
                    "--expected-meta-build", META_BUILD,
                    "--retrieved-at", RETRIEVED,
                ]
            )
        self.assertEqual(rc, 0)
        report = json.loads(buf.getvalue())
        self.assertEqual(report["layer"], "annot:foreverdb-addon")
        self.assertEqual(report["counts"]["drop"], 1)
        self.assertTrue(self.out.exists())

    def test_cli_bad_file_returns_2(self):
        bad = self.root / "bad.json.gz"
        bad.write_bytes(b"junk")
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            rc = cli_mod.main(
                [
                    "import-foreverdb",
                    "--src", str(bad),
                    "--out", str(self.out),
                ]
            )
        self.assertEqual(rc, 2)
        self.assertIn("import-foreverdb failed", err.getvalue())
        self.assertFalse(self.out.exists())


if __name__ == "__main__":
    unittest.main()
