"""FTS5 sidecar tests: build, capped search, server wiring, and 503 on a bad index."""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_notthott import make_db  # noqa: E402

from notthott import fts  # noqa: E402
from notthott.cli import main  # noqa: E402
from notthott.server import make_server  # noqa: E402
from validation import benchmark, loadtest  # noqa: E402


class FTSIndexTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        self.index = str(Path(self.tmp.name) / "search.fts")

    def tearDown(self):
        self.tmp.cleanup()

    def _get(self, port: int, path: str) -> tuple[int, dict]:
        url = f"http://127.0.0.1:{port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                return resp.status, json.loads(resp.read().decode())
        except urllib.error.HTTPError as exc:
            body = json.loads(exc.read().decode())
            exc.close()
            return exc.code, body

    def test_build_and_search(self):
        counts = fts.build_index(self.db, self.index)
        self.assertGreater(counts["items"], 0)
        self.assertGreater(counts["spells"], 0)
        self.assertEqual(counts["source_build"], "1.60.1.71542")

        conn = fts.open_index(self.index)
        try:
            rows = fts.search(conn, "Worn", 20)
        finally:
            conn.close()
        self.assertLessEqual(len(rows), 20)
        self.assertIn(("item", 25, "Worn Shortsword"), rows)

    def test_build_includes_ids(self):
        counts = fts.build_index(self.db, self.index)
        self.assertEqual(counts["item_ids"], counts["items"])
        self.assertEqual(counts["spell_ids"], counts["spells"])
        conn = fts.open_index(self.index)
        try:
            rows = fts.search(conn, "17", 20)
        finally:
            conn.close()
        # Item 17 has no ItemSparse row, so only the ID table can find it.
        self.assertIn(("item", 17, ""), rows)

    def test_fts_finds_spell_id_without_name(self):
        conn = sqlite3.connect(self.db)
        conn.execute(
            "INSERT INTO Spell(ID, NameSubtext_lang, Description_lang, AuraDescription_lang) "
            "VALUES (77, '', '', '')"
        )
        conn.commit()
        conn.close()
        fts.build_index(self.db, self.index)
        conn = fts.open_index(self.index)
        try:
            rows = fts.search(conn, "77", 20)
        finally:
            conn.close()
        self.assertIn(("spell", 77, ""), rows)

    def test_search_total_counts_uncapped_matches(self):
        fts.build_index(self.db, self.index)
        conn = fts.open_index(self.index)
        try:
            self.assertEqual(fts.search_total(conn, "Worn"), 1)
            self.assertEqual(fts.search_total(conn, "Test"), 2)
            self.assertEqual(fts.search_total(conn, "17"), 1)
            self.assertEqual(fts.search_total(conn, "zzzz"), 0)
            self.assertEqual(fts.search_total(conn, "  "), 0)
        finally:
            conn.close()

    def test_server_uses_fts_and_caps(self):
        fts.build_index(self.db, self.index)
        httpd = make_server(self.db, str(Path(self.tmp.name) / "audit.jsonl"), "127.0.0.1", 0, fts_db=self.index)
        port = httpd.server_address[1]
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        try:
            status, data = self._get(port, "/api/v1/search?q=Worn")
            self.assertEqual(status, 200)
            self.assertLessEqual(data["count"], 20)
            self.assertEqual(data["total"], 1)
            self.assertFalse(data["capped"])
            self.assertTrue(any(r["kind"] == "item" and r["id"] == 25 for r in data["results"]))

            # "Test" matches 2 records; limit=1 must report the cap cut.
            status, data = self._get(port, "/api/v1/search?q=Test&limit=1")
            self.assertEqual(status, 200)
            self.assertEqual(data["count"], 1)
            self.assertEqual(data["total"], 2)
            self.assertTrue(data["capped"])

            status, data = self._get(port, "/api/v1/search?q=Test%20Null")
            self.assertEqual(status, 200)
            self.assertTrue(any(r["id"] == 3 and r["kind"] == "spell" for r in data["results"]))
        finally:
            httpd.shutdown()
            httpd.server_close()
            thread.join(timeout=5)

    def test_server_fts_returns_numeric_ids(self):
        conn = sqlite3.connect(self.db)
        conn.execute(
            "INSERT INTO Spell(ID, NameSubtext_lang, Description_lang, AuraDescription_lang) "
            "VALUES (77, '', '', '')"
        )
        conn.commit()
        conn.close()
        fts.build_index(self.db, self.index)
        httpd = make_server(self.db, str(Path(self.tmp.name) / "audit.jsonl"), "127.0.0.1", 0, fts_db=self.index)
        port = httpd.server_address[1]
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        try:
            status, data = self._get(port, "/api/v1/search?q=17")
            self.assertEqual(status, 200)
            self.assertTrue(
                any(r["id"] == 17 and r["kind"] == "item" for r in data["results"]),
                "FTS sidecar must return item 17 by ID",
            )

            status, data = self._get(port, "/api/v1/search?q=77")
            self.assertEqual(status, 200)
            self.assertTrue(
                any(r["id"] == 77 and r["kind"] == "spell" for r in data["results"]),
                "FTS sidecar must return a spell by ID even without a name",
            )

            status, data = self._get(port, "/api/v1/search?q=Worn")
            self.assertEqual(status, 200)
            self.assertTrue(any(r["id"] == 25 and r["kind"] == "item" for r in data["results"]))
        finally:
            httpd.shutdown()
            httpd.server_close()
            thread.join(timeout=5)

    def test_bad_index_returns_503(self):
        httpd = make_server(
            self.db,
            str(Path(self.tmp.name) / "audit.jsonl"),
            "127.0.0.1",
            0,
            fts_db=str(Path(self.tmp.name) / "missing.fts"),
        )
        port = httpd.server_address[1]
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        try:
            status, data = self._get(port, "/api/v1/search?q=Worn")
            self.assertEqual(status, 503)
            self.assertEqual(data["error"], "unavailable")
            self.assertEqual(data["detail"], "search index unavailable")
        finally:
            httpd.shutdown()
            httpd.server_close()
            thread.join(timeout=5)

    def test_cli_builds_index(self):
        rc = main(["search-index", "--db", self.db, "--out", self.index])
        self.assertEqual(rc, 0)
        self.assertTrue(Path(self.index).exists())

    def test_benchmark_and_load_with_fts(self):
        fts.build_index(self.db, self.index)
        report = benchmark.build_report(self.db, iterations=3, item_id=25, spell_id=1, term="Worn", fts_path=self.index)
        self.assertIn("search_fts", report)
        self.assertTrue(report["search_fts"]["cap_respected"])

        load = loadtest.run_load(self.db, requests=20, concurrency=4, search_term="Worn", fts_db=self.index)
        self.assertEqual(load["errors"], 0)
        self.assertEqual(load["search_backend"], "fts5")
        self.assertTrue(load["search_counts_within_cap"])


if __name__ == "__main__":
    unittest.main()
