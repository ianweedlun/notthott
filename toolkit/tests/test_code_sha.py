"""Deployed code SHA: manifest ``code`` block + build-drawer Code row."""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
import tempfile
import threading
import unittest
import urllib.request
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_notthott import make_db  # noqa: E402
from notthott import manifest, schema  # noqa: E402
from notthott.server import make_server  # noqa: E402

ENV_SHA = "0123456789abcdef0123456789abcdef01234567"


class ResolveCodeShaTests(unittest.TestCase):
    def test_env_override_wins(self):
        got = manifest.resolve_code_sha(environ={"NOTTHOTT_CODE_SHA": ENV_SHA})
        self.assertEqual(got, {"sha": ENV_SHA, "short": ENV_SHA[:7], "source": "env"})

    def test_env_64_hex_accepted(self):
        sha = "a" * 64
        got = manifest.resolve_code_sha(environ={"NOTTHOTT_CODE_SHA": sha})
        self.assertEqual(got["source"], "env")
        self.assertEqual(got["short"], "aaaaaaa")

    def test_invalid_env_falls_through_to_unknown(self):
        with tempfile.TemporaryDirectory() as tmp:
            got = manifest.resolve_code_sha(
                repo_root=tmp, environ={"NOTTHOTT_CODE_SHA": "not-a-sha"}
            )
        self.assertEqual(got, {"sha": "", "short": "", "source": "unknown"})

    def test_unknown_when_not_a_git_repo(self):
        with tempfile.TemporaryDirectory() as tmp:
            got = manifest.resolve_code_sha(repo_root=tmp, environ={})
        self.assertEqual(got, {"sha": "", "short": "", "source": "unknown"})

    @unittest.skipUnless(shutil.which("git"), "git missing")
    def test_git_repo_head(self):
        with tempfile.TemporaryDirectory() as tmp:
            def git(*args):
                subprocess.run(
                    ["git", "-C", tmp, *args],
                    check=True,
                    capture_output=True,
                    text=True,
                )

            git("init", "-q")
            git("config", "user.email", "test@example.invalid")
            git("config", "user.name", "Test")
            Path(tmp, "f.txt").write_text("x\n", encoding="utf-8")
            git("add", "f.txt")
            git("commit", "-qm", "init")
            head = subprocess.run(
                ["git", "-C", tmp, "rev-parse", "HEAD"],
                check=True,
                capture_output=True,
                text=True,
            ).stdout.strip()
            got = manifest.resolve_code_sha(repo_root=tmp, environ={})
        self.assertEqual(got, {"sha": head, "short": head[:7], "source": "git"})

    def test_manifest_code_block_from_env(self):
        with tempfile.TemporaryDirectory() as tmp:
            db = str(Path(tmp) / "export.sqlite")
            make_db(db)
            conn = schema.connect(db)
            try:
                with mock.patch.dict(os.environ, {"NOTTHOTT_CODE_SHA": ENV_SHA}):
                    m = manifest.build_manifest(conn)
            finally:
                conn.close()
        self.assertEqual(m["code"], {"sha": ENV_SHA, "short": ENV_SHA[:7], "source": "env"})
        self.assertEqual(m["schema_version"], 1)


class ServerCodeShaTests(unittest.TestCase):
    def _start(self, tmp, **kwargs):
        db = str(Path(tmp) / "export.sqlite")
        make_db(db)
        audit = str(Path(tmp) / "corrections.jsonl")
        httpd = make_server(db, audit, "127.0.0.1", 0, **kwargs)
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        return httpd, thread, httpd.server_address[1]

    def _get(self, port, path):
        with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=5) as resp:
            return resp.read().decode()

    def test_manifest_and_drawer_from_env_at_startup(self):
        with tempfile.TemporaryDirectory() as tmp:
            with mock.patch.dict(os.environ, {"NOTTHOTT_CODE_SHA": ENV_SHA}):
                httpd, thread, port = self._start(tmp)
            try:
                data = json.loads(self._get(port, "/api/v1/manifest"))
                self.assertEqual(
                    data["code"],
                    {"sha": ENV_SHA, "short": ENV_SHA[:7], "source": "env"},
                )
                home = self._get(port, "/")
                self.assertIn(
                    f'Code<b title="{ENV_SHA}">{ENV_SHA[:7]}</b>', home
                )
            finally:
                httpd.shutdown()
                httpd.server_close()
                thread.join(timeout=5)

    def test_drawer_unknown_when_code_unknown(self):
        unknown = {"sha": "", "short": "", "source": "unknown"}
        with tempfile.TemporaryDirectory() as tmp:
            httpd, thread, port = self._start(tmp, code_sha=unknown)
            try:
                data = json.loads(self._get(port, "/api/v1/manifest"))
                self.assertEqual(data["code"], unknown)
                home = self._get(port, "/")
                self.assertIn('Code<b title="">unknown</b>', home)
            finally:
                httpd.shutdown()
                httpd.server_close()
                thread.join(timeout=5)


if __name__ == "__main__":
    unittest.main()
