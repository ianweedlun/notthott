"""P0/P1 behavior tests: negative routes, search validation, corrections, logs,
rate limits, stale/conflict merging, CLI exit codes, and serve help."""

from __future__ import annotations

import io
import json
import os
import sqlite3
import subprocess
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.request
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_notthott import make_db  # noqa: E402

from notthott import schema, sources  # noqa: E402
from notthott.cli import main  # noqa: E402
from notthott.server import make_server  # noqa: E402


TOOLKIT = Path(__file__).resolve().parents[1]


class ServerTestCase(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self.httpd = make_server(self.db, self.audit, "127.0.0.1", 0, log_path=self.log)
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=5)
        self.tmp.cleanup()

    def _get(self, path: str) -> tuple[int, str]:
        url = f"http://127.0.0.1:{self.port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            body = exc.read().decode()
            exc.close()
            return exc.code, body

    def _post(self, path: str, data: dict[str, str]) -> tuple[int, str]:
        url = f"http://127.0.0.1:{self.port}{path}"
        req = urllib.request.Request(
            url,
            data=urllib.parse.urlencode(data).encode(),
            method="POST",
        )
        try:
            with urllib.request.urlopen(req, timeout=5) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            body = exc.read().decode()
            exc.close()
            return exc.code, body

    def _audit_entries(self) -> list[dict]:
        path = Path(self.audit)
        if not path.exists():
            return []
        return [json.loads(line) for line in path.read_text().splitlines() if line]


class NegativeRouteTests(ServerTestCase):
    def test_forbidden_api_paths_404_json(self):
        for path in (
            "/api/v1/export",
            "/api/v1/bulk",
            "/api/v1/assets/item.png",
            "/api/v1/assets",
        ):
            status, body = self._get(path)
            self.assertEqual(status, 404, path)
            self.assertEqual(json.loads(body)["error"], "not_found", path)

    def test_search_limit_zero_missing_and_non_integer(self):
        cases = {
            "/api/v1/search": "query_required",
            "/api/v1/search?q=": "query_required",
            "/api/v1/search?q=Worn&limit=0": "limit_out_of_range",
            "/api/v1/search?q=Worn&limit=21": "limit_exceeds_max",
            "/api/v1/search?q=Worn&limit=abc": "invalid_limit",
        }
        for path, code in cases.items():
            status, body = self._get(path)
            self.assertEqual(status, 400, path)
            self.assertEqual(json.loads(body)["error"], code, path)


class CorrectionValidationTests(ServerTestCase):
    def test_no_op_corrections_rejected(self):
        before = len(self._audit_entries())
        cases = [
            {"kind": "item", "id": "25", "field": "name", "current": "Worn Shortsword", "proposed": "Worn Shortsword", "evidence": "e"},
            {"kind": "item", "id": "25", "field": "name", "proposed": "Worn Shortsword", "evidence": "e"},
        ]
        for data in cases:
            status, body = self._post("/corrections", data)
            self.assertEqual(status, 400, data)
            self.assertIn("equals the current value", body)
        self.assertEqual(len(self._audit_entries()), before)

    def test_spell_detail_and_not_found_detail(self):
        status, body = self._get("/spells/1")
        self.assertEqual(status, 200)
        self.assertIn("Word of Recall (OLD)", body)
        self.assertIn("Build banner", body)
        # Density S3 (§8 ruling 4): AVAILABLE badge quiet on detail pages.
        self.assertNotIn('<p class="badge good">AVAILABLE</p>', body)

        status, body = self._get("/items/999")
        self.assertEqual(status, 404)
        self.assertIn("Not available", body)
        self.assertIn("No item record with ID 999", body)

    def test_review_validation(self):
        status, body = self._post(
            "/corrections",
            {
                "kind": "item",
                "id": "25",
                "field": "description",
                "current": "",
                "proposed": "A worn shortsword.",
                "evidence": "https://example.com/quote",
            },
        )
        self.assertEqual(status, 200)
        entries = self._audit_entries()
        audit_id = entries[0]["audit_id"]

        status, body = self._post(f"/admin/corrections/{audit_id}/review", {"status": "pending"})
        self.assertEqual(status, 400)
        self.assertIn("approved or rejected", body)

        status, body = self._post("/admin/corrections/does-not-exist/review", {"status": "approved"})
        self.assertEqual(status, 404)

        status, body = self._post(f"/admin/corrections/{audit_id}/review", {"status": "rejected", "note": "no"})
        # urllib follows the 303 to the review queue; either way the audit entry is written.
        self.assertIn(status, (200, 303))
        reviews = [e for e in self._audit_entries() if "review" in e]
        self.assertEqual(len(reviews), 1)
        self.assertEqual(reviews[0]["review"]["status"], "rejected")


class RateLimitLogTests(ServerTestCase):
    def test_429_and_redacted_access_log(self):
        log_path = Path(self.tmp.name) / "access.jsonl"
        httpd = make_server(
            self.db,
            self.audit,
            "127.0.0.1",
            0,
            rate_limits={"search": 2},
            log_path=log_path,
        )
        port = httpd.server_address[1]
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        try:
            statuses = []
            for _ in range(3):
                url = f"http://127.0.0.1:{port}/api/v1/search?q=SECRET_TERM&limit=1"
                try:
                    with urllib.request.urlopen(url, timeout=5) as resp:
                        statuses.append(resp.status)
                except urllib.error.HTTPError as exc:
                    statuses.append(exc.code)
                    exc.read()
                    exc.close()
            self.assertEqual(statuses, [200, 200, 429])

            lines = [json.loads(line) for line in log_path.read_text().splitlines() if line]
            self.assertGreaterEqual(len(lines), 3)
            for line in lines:
                self.assertIn("status", line)
                self.assertIn("latency_ms", line)
                self.assertEqual(line["path"], "/api/v1/search")
                self.assertNotIn("SECRET_TERM", json.dumps(line))
            self.assertIn(429, [line["status"] for line in lines])
        finally:
            httpd.shutdown()
            httpd.server_close()
            thread.join(timeout=5)


class UnavailableDatabaseTests(ServerTestCase):
    def test_api_503_when_db_unavailable(self):
        httpd = make_server(
            str(Path(self.tmp.name) / "missing.sqlite"),
            self.audit,
            "127.0.0.1",
            0,
            log_path=str(Path(self.tmp.name) / "access.jsonl"),
        )
        port = httpd.server_address[1]
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        try:
            for path in ("/api/v1/items/25", "/api/v1/spells/1", "/api/v1/manifest", "/api/v1/search?q=Worn"):
                status, body = self._get_on(port, path)
                self.assertEqual(status, 503, path)
                self.assertEqual(json.loads(body)["error"], "unavailable", path)
        finally:
            httpd.shutdown()
            httpd.server_close()
            thread.join(timeout=5)

    def _get_on(self, port: int, path: str) -> tuple[int, str]:
        url = f"http://127.0.0.1:{port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            body = exc.read().decode()
            exc.close()
            return exc.code, body


class SourceMergeTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "primary.sqlite")
        make_db(self.db)

    def tearDown(self):
        self.tmp.cleanup()

    def _secondary(self, description: str | None, build: str = "1.60.2") -> str:
        path = str(Path(self.tmp.name) / f"secondary-{build}-{description}.sqlite")
        make_db(path)
        conn = sqlite3.connect(path)
        conn.execute("UPDATE _meta SET value = ? WHERE key = 'build_version'", (build,))
        if description is not None:
            conn.execute("UPDATE ItemSparse SET Description_lang = ? WHERE ID = 25", (description,))
        conn.commit()
        conn.close()
        return path

    def test_conflicting_field_keeps_client_primary(self):
        primary_conn = schema.connect(self.db)
        primary = schema.item(primary_conn, 25)
        secondary_conn = schema.connect(self._secondary("Different description"))
        secondary = schema.item(secondary_conn, 25)
        merged = sources.merge_records(primary, secondary)
        primary_conn.close()
        secondary_conn.close()

        self.assertEqual(merged["availability"], "conflicting")
        self.assertEqual(merged["fields"]["description"], "")
        self.assertEqual(merged["secondary_fields"]["description"], "Different description")
        conflict = next(c for c in merged["conflicts"] if c["field"] == "description")
        self.assertEqual(conflict["client"], "")
        self.assertEqual(conflict["secondary"], "Different description")

    def test_stale_on_build_change_with_same_values(self):
        primary_conn = schema.connect(self.db)
        primary = schema.spell(primary_conn, 1)
        secondary_conn = schema.connect(self._secondary(None, build="1.60.2"))
        secondary = schema.spell(secondary_conn, 1)
        merged = sources.merge_records(primary, secondary)
        primary_conn.close()
        secondary_conn.close()

        self.assertEqual(merged["availability"], "stale")
        self.assertTrue(merged["stale"]["reasons"])
        self.assertEqual(merged["fields"]["name"], "Word of Recall (OLD)")

    def test_no_secondary_is_unchanged(self):
        primary_conn = schema.connect(self.db)
        primary = schema.item(primary_conn, 25)
        merged = sources.merge_records(primary, None)
        primary_conn.close()
        self.assertEqual(merged, primary)


class ServerStaleConflictTests(ServerTestCase):
    def test_server_surfaces_conflict_and_stale(self):
        import sqlite3

        secondary = str(Path(self.tmp.name) / "secondary.sqlite")
        make_db(secondary)
        conn = sqlite3.connect(secondary)
        conn.execute("UPDATE _meta SET value = ? WHERE key = 'build_version'", ("1.60.2",))
        conn.execute("UPDATE ItemSparse SET Description_lang = ? WHERE ID = 25", ("Different description",))
        conn.commit()
        conn.close()

        httpd = make_server(
            self.db,
            self.audit,
            "127.0.0.1",
            0,
            secondary_db=secondary,
            log_path=str(Path(self.tmp.name) / "access.jsonl"),
        )
        port = httpd.server_address[1]
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        try:
            status, body = self._get_on(port, "/api/v1/items/25")
            self.assertEqual(status, 200)
            data = json.loads(body)
            self.assertEqual(data["availability"], "conflicting")
            self.assertEqual(data["fields"]["description"], "")
            self.assertTrue(any(c["field"] == "description" for c in data["conflicts"]))

            status, body = self._get_on(port, "/api/v1/spells/1")
            self.assertEqual(status, 200)
            data = json.loads(body)
            self.assertEqual(data["availability"], "stale")
            self.assertTrue(data["stale"]["reasons"])
        finally:
            httpd.shutdown()
            httpd.server_close()
            thread.join(timeout=5)

    def _get_on(self, port: int, path: str) -> tuple[int, str]:
        url = f"http://127.0.0.1:{port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            body = exc.read().decode()
            exc.close()
            return exc.code, body


class CliContractTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)

    def tearDown(self):
        self.tmp.cleanup()

    def test_cli_exit_codes_0_2_3(self):
        buf = io.StringIO()
        with redirect_stdout(buf):
            rc = main(["item", "--db", self.db, "25"])
        self.assertEqual(rc, 0)

        buf = io.StringIO()
        with redirect_stdout(buf):
            rc = main(["spell", "--db", self.db, "999"])
        self.assertEqual(rc, 3)
        self.assertEqual(json.loads(buf.getvalue())["availability"], "not_available")

        buf = io.StringIO()
        with redirect_stdout(buf), redirect_stderr(io.StringIO()):
            rc = main(["item", "--db", str(Path(self.tmp.name) / "missing.sqlite"), "25"])
        self.assertEqual(rc, 2)

    def test_serve_help_exits_zero(self):
        env = os.environ.copy()
        env["PYTHONPATH"] = str(TOOLKIT) + os.pathsep + env.get("PYTHONPATH", "")
        proc = subprocess.run(
            [sys.executable, "-m", "notthott", "serve", "--help"],
            cwd=TOOLKIT,
            env=env,
            capture_output=True,
            text=True,
            timeout=10,
        )
        self.assertEqual(proc.returncode, 0)
        self.assertIn("--db", proc.stdout)
        self.assertIn("--log", proc.stdout)
        self.assertIn("--secondary-db", proc.stdout)


if __name__ == "__main__":
    unittest.main()
