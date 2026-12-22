"""Data-boundary gates: no bulk/export/assets, no SQLite/audit artifacts committed,
client art outside repo/build/source; no downloads/asset packs."""

from __future__ import annotations

import subprocess
import sys
import tempfile
import threading
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

try:
    import yaml
except ImportError:  # pragma: no cover - exercised by the test extra
    yaml = None

from test_notthott import make_db  # noqa: E402
from notthott.server import make_server  # noqa: E402


TOOLKIT = Path(__file__).resolve().parents[1]
REPO = TOOLKIT.parent


class DataBoundaryTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        if yaml is None:
            raise unittest.SkipTest("install test extras: pip install -e './toolkit[test]'")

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
        import urllib.error
        import urllib.request

        try:
            with urllib.request.urlopen(f"http://127.0.0.1:{self.port}{path}", timeout=5) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            body = exc.read().decode()
            exc.close()
            return exc.code, body

    def test_forbidden_paths_are_404(self):
        for path in (
            "/api/v1/export",
            "/api/v1/bulk",
            "/api/v1/assets/icon.png",
            "/api/v1/assets",
            "/export",
            "/bulk",
        ):
            status, _ = self._get(path)
            self.assertEqual(status, 404, path)

    def test_openapi_has_no_bulk_export_or_asset_paths(self):
        spec = yaml.safe_load((TOOLKIT / "openapi.yaml").read_text(encoding="utf-8"))
        joined = "\n".join(spec["paths"])
        for forbidden in ("/export", "/bulk", "/assets"):
            self.assertNotIn(forbidden, joined)

    def test_server_source_has_no_asset_serving_or_static_routes(self):
        source = (TOOLKIT / "notthott" / "server.py").read_text(encoding="utf-8")
        for forbidden in ("send_file", "FileResponse", "StaticFiles", "send_from_directory"):
            self.assertNotIn(forbidden, source)

    def test_no_sqlite_or_audit_files_tracked(self):
        tracked = subprocess.check_output(
            ["git", "ls-files"],
            cwd=REPO,
            text=True,
        ).splitlines()
        bad = [
            path
            for path in tracked
            if path.endswith((".sqlite", ".sqlite3", ".db", ".jsonl"))
        ]
        self.assertEqual(bad, [], f"data/audit artifacts tracked: {bad}")


if __name__ == "__main__":
    unittest.main()
