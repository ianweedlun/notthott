"""RELEASE-PIN-PREFLIGHT §11 tests (boot pin preflight + failure policy +
manifest flag + index banner; AC-1..AC-13).

Boot evaluation reuses S1's ``served_checks`` from the startup digest
snapshot plus one read-only client ``_meta`` read. The default policy is
``flag`` (serve + flag); ``--pin-check=strict`` exits 2 before bind on a
confirmed mismatch only.
"""

from __future__ import annotations

import hashlib
import io
import json
import re
import socket
import sqlite3
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.request
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from types import SimpleNamespace
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_notthott import make_db  # noqa: E402
from notthott import cli, releases, schema, server  # noqa: E402
from notthott.server import make_server  # noqa: E402

from test_diff_page import build_diff_artifact, LIVE_META_FRESH, ERA_META  # noqa: E402


def _free_port() -> int:
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


class PinPreflightTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.class_tmp = tempfile.TemporaryDirectory()
        cls.diff_db = build_diff_artifact(
            cls.class_tmp.name, "diff-forever-1601-71619-vs-era-1159",
            LIVE_META_FRESH, ERA_META,
        )

    @classmethod
    def tearDownClass(cls):
        cls.class_tmp.cleanup()

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.db = str(self.root / "wowf-1.60.1.71619.sqlite")
        make_db(self.db)
        conn = sqlite3.connect(self.db)
        conn.execute(
            "UPDATE _meta SET value = ? WHERE key = 'build_version'",
            ("1.60.1.71619",),
        )
        conn.execute(
            "INSERT OR REPLACE INTO _meta(key, value) VALUES ('build_key', ?)",
            ("2544a6cbf19971cf97258bcc87b3285c",),
        )
        conn.commit()
        conn.close()

        self.world_db = str(self.root / "world-questie-5a68449a377a-v2.sqlite")
        self.oracle_v13 = str(self.root / "oracle-v1.3-2026-12-23.sqlite")
        self.oracle_v1 = str(self.root / "oracle-v1-2026-12-23.sqlite")
        self.eglink_db = str(self.root / "world-eglink-36695d33.sqlite")
        self.annot_db = str(self.root / "annot-cjber-2026-12-22.sqlite")
        for p, payload in (
            (self.world_db, b"world-v2-bytes"),
            (self.oracle_v13, b"oracle-v1.3-bytes"),
            (self.oracle_v1, b"oracle-v1-bytes"),
            (self.eglink_db, b"eglink-bytes"),
            (self.annot_db, b"annot-bytes"),
        ):
            Path(p).write_bytes(payload)

        self.audit = str(self.root / "corrections.jsonl")
        self.log = str(self.root / "access.jsonl")
        self._servers = []

    def tearDown(self):
        for httpd in self._servers:
            httpd.shutdown()
            httpd.server_close()
        self.tmp.cleanup()

    def _sha(self, path: str) -> str:
        return hashlib.sha256(Path(path).read_bytes()).hexdigest()

    def _make_rel(self, rid="v2026.12.1", *, oracle_path=None, oracle_sha=None,
                  oracle_name=None, omit_oracle_sha=False):
        oracle_p = oracle_path or self.oracle_v13
        oracle_layer = {
            "artifact": oracle_name or Path(oracle_p).name,
            "layer": "oracle",
            "source_type": "derived",
            "commit": "c739c0ab",
            "namespace": "wowf",
            "target_build": "1.60.1.71619",
            "retrieved_at": "2026-12-23T10:00:00Z",
            "sha256": oracle_sha if oracle_sha is not None else self._sha(oracle_p),
        }
        if omit_oracle_sha:
            oracle_layer.pop("sha256")
        layers = [
            {
                "artifact": Path(self.db).name,
                "layer": "client",
                "source_type": "cdn",
                "namespace": "wowf",
                "target_build": "1.60.1.71619",
                "retrieved_at": "2026-12-23T16:05:06Z",
                "sha256": self._sha(self.db),
            },
            {
                "artifact": Path(self.world_db).name,
                "layer": "world",
                "source_type": "community",
                "namespace": "wowf",
                "target_build": "1.60.1.69893",
                "retrieved_at": "2026-12-22T01:00:00Z",
                "sha256": self._sha(self.world_db),
            },
            oracle_layer,
            {
                "artifact": Path(self.eglink_db).name,
                "layer": "eglink",
                "source_type": "derived",
                "namespace": "wowf",
                "target_build": "1.60.1.71542",
                "retrieved_at": "2026-12-22T02:00:00Z",
                "sha256": self._sha(self.eglink_db),
            },
            {
                "artifact": Path(self.annot_db).name,
                "layer": "annot",
                "source_type": "derived",
                "namespace": "wowf",
                "target_build": "1.60.1.71542",
                "retrieved_at": "2026-12-22T03:00:00Z",
                "sha256": self._sha(self.annot_db),
            },
        ]
        return {
            "id": rid,
            "created_at": "2026-12-23T12:00:00Z",
            "build": {
                "product": "wowf",
                "version": "1.60.1.71619",
                "build_key": "2544a6cbf19971cf97258bcc87b3285c",
                "locale": "enUS",
                "hotfix": {"status": "applied", "dbcache_sha256": "0f6e"},
            },
            "layers": layers,
            "diff": {
                "id": Path(self.diff_db).stem,
                "schema_version": "1",
                "live": {"product": "wowf", "version": "1.60.1.71619",
                         "build_key": "2544a6cbf19971cf97258bcc87b3285c"},
                "era": {"product": "wow_classic_era", "version": "1.15.9.71313",
                        "build_key": "e9ece7b81caa1e36953fda756d341de7"},
                "sha256": self._sha(self.diff_db),
                "policy": "live_vs_era",
            },
            "repin_trigger": "build-pin-change",
            "policy": {"diff_publish": "live_vs_era"},
        }

    def _write_index(self, rels) -> str:
        idx_path = self.root / f"idx-{len(self._servers)}.json"
        idx_path.write_text(
            json.dumps({"schema_version": 1, "releases": rels}, indent=2),
            encoding="utf-8",
        )
        return str(idx_path)

    def _start(self, rels, *, pin_check="flag"):
        idx_path = self._write_index(rels)
        err = io.StringIO()
        with redirect_stderr(err):
            httpd = make_server(
                self.db,
                self.audit,
                "127.0.0.1",
                0,
                log_path=self.log,
                world_db=self.world_db,
                oracle_db=self.oracle_v13,
                eglink_db=self.eglink_db,
                annot_db=self.annot_db,
                diff_db=self.diff_db,
                diff_policy="live_vs_era",
                release_index=idx_path,
                pin_check=pin_check,
            )
        threading.Thread(target=httpd.serve_forever, daemon=True).start()
        self._servers.append(httpd)
        return httpd, httpd.server_address[1], err.getvalue()

    def _get(self, port, path):
        url = f"http://127.0.0.1:{port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=10) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            return exc.code, exc.read().decode()

    def _getj(self, port, path):
        status, body = self._get(port, path)
        return status, json.loads(body)

    # -- AC-1/AC-2/AC-7: all-match ------------------------------------------

    def test_all_match_boot_line_parity_manifest_and_no_banner(self):
        rel = self._make_rel()
        httpd, port, err = self._start([rel])
        self.assertEqual(
            err, "notthott: pins vs served v2026.12.1: 7 of 7 match.\n"
        )
        handler_cls = httpd.RequestHandlerClass
        self.assertEqual(handler_cls.startup_pin_state, "all_match")
        boot_sc = handler_cls.startup_pin_check
        self.assertTrue(boot_sc["ok"])
        self.assertEqual((boot_sc["matched"], boot_sc["total"]), (7, 7))

        status, api = self._getj(port, "/api/v1/data-releases/v2026.12.1")
        self.assertEqual(status, 200)
        self.assertEqual(boot_sc, api["served_check"])

        status, man = self._getj(port, "/api/v1/manifest")
        self.assertEqual(status, 200)
        relb = man["release"]
        self.assertIs(relb["matches_served"], True)
        self.assertEqual(relb["mismatched"], [])
        self.assertIs(relb["matches_served"], api["served_check"]["ok"])
        for key in ("id", "created_at", "policy", "diff_available"):
            self.assertIn(key, relb)

        status, idx = self._get(port, "/data-releases")
        self.assertEqual(status, 200)
        self.assertNotIn("Release pins do not match served data", idx)
        self.assertNotIn("could not be verified", idx)
        self.assertNotIn("Pins vs served:", idx)
        self.assertNotIn('class="annot-line"', idx)

    # -- AC-2/AC-4/AC-7/AC-8: RED-1 mismatch in default flag mode -----------

    def test_red1_mismatch_boot_line_flag_mode_and_banner(self):
        rel = self._make_rel(
            oracle_path=self.oracle_v1,
            oracle_name="oracle-v1-2026-12-23.sqlite",
            oracle_sha="27b1e437" + "0" * 56,
        )
        httpd, port, err = self._start([rel])
        self.assertEqual(
            err,
            "notthott: pins vs served v2026.12.1: 6 of 7 match — "
            "oracle: release pins oracle-v1-2026-12-23.sqlite; "
            "this server serves oracle-v1.3-2026-12-23.sqlite.\n",
        )
        handler_cls = httpd.RequestHandlerClass
        self.assertEqual(handler_cls.startup_pin_state, "mismatch")
        boot_sc = handler_cls.startup_pin_check

        status, api = self._getj(port, "/api/v1/data-releases/v2026.12.1")
        self.assertEqual(status, 200)
        sc = api["served_check"]
        self.assertEqual(boot_sc, sc)
        self.assertFalse(sc["ok"])
        self.assertEqual((sc["matched"], sc["total"]), (6, 7))

        status, man = self._getj(port, "/api/v1/manifest")
        self.assertEqual(status, 200)
        relb = man["release"]
        self.assertIs(relb["matches_served"], False)
        self.assertEqual(relb["mismatched"], ["oracle"])
        self.assertIs(relb["matches_served"], sc["ok"])
        self.assertEqual(
            relb["mismatched"],
            [c["label"] for c in sc["checks"] if c["status"] == "mismatch"],
        )

        # No route status changes in flag mode; /api/v1/health stays 404.
        for path in ("/", "/data-releases", "/data-releases/v2026.12.1",
                     "/api/v1/manifest", "/api/v1/data-releases"):
            self.assertEqual(self._get(port, path)[0], 200, path)
        self.assertEqual(self._get(port, "/api/v1/health")[0], 404)

        # Index banner: .annot-line above the table, exact badge + S1 clause.
        status, idx = self._get(port, "/data-releases")
        self.assertEqual(status, 200)
        self.assertIn(
            '<span class="badge bad">Release pins do not match served data</span>',
            idx,
        )
        self.assertIn(
            "oracle: release pins oracle-v1-2026-12-23.sqlite; "
            "this server serves oracle-v1.3-2026-12-23.sqlite.",
            idx,
        )
        banner_pos = idx.index('<p class="annot-line">')
        self.assertLess(banner_pos, idx.index('<div class="diff-tablewrap">'))
        self.assertRegex(
            idx,
            r'<p class="annot-line"><span class="badge bad">'
            r"Release pins do not match served data</span> "
            r'<span class="muted">oracle: release pins '
            r"oracle-v1-2026-12-23\.sqlite; this server serves "
            r"oracle-v1\.3-2026-12-23\.sqlite\.</span></p>",
        )

        # Detail page keeps S1's mismatch line unchanged.
        status, det = self._get(port, "/data-releases/v2026.12.1")
        self.assertEqual(status, 200)
        self.assertIn("Release pins do not match served data", det)
        self.assertIn(
            "oracle: release pins oracle-v1-2026-12-23.sqlite; "
            "this server serves oracle-v1.3-2026-12-23.sqlite.",
            det,
        )

    # -- AC-5: strict exits 2 before bind on confirmed mismatch ------------

    def _serve_args(self, idx_path, port, pin_check):
        return SimpleNamespace(
            db=self.db,
            audit=self.audit,
            host="127.0.0.1",
            port=port,
            log=self.log,
            secondary_db=None,
            fts_db=None,
            rate_limits=None,
            world_db=self.world_db,
            oracle_db=self.oracle_v13,
            icons_dir=None,
            models_dir=None,
            polestar_db=None,
            eglink_db=self.eglink_db,
            annot_db=self.annot_db,
            map_art_dir=None,
            diff_db=self.diff_db,
            diff_policy="live_vs_era",
            release_index=idx_path,
            pin_check=pin_check,
        )

    def test_strict_mismatch_exits_2_before_bind_no_files(self):
        rel = self._make_rel(
            oracle_path=self.oracle_v1,
            oracle_name="oracle-v1-2026-12-23.sqlite",
            oracle_sha="27b1e437" + "0" * 56,
        )
        idx_path = self._write_index([rel])
        port = _free_port()
        err = io.StringIO()
        with redirect_stderr(err):
            rc = server.serve(self._serve_args(idx_path, port, "strict"))
        expected = (
            "notthott: pins vs served v2026.12.1: 6 of 7 match — "
            "oracle: release pins oracle-v1-2026-12-23.sqlite; "
            "this server serves oracle-v1.3-2026-12-23.sqlite.\n"
        )
        self.assertEqual(rc, 2)
        self.assertEqual(err.getvalue(), expected)
        # Nothing bound the port, no audit/state files written.
        probe = socket.socket()
        probe.settimeout(1.0)
        self.assertNotEqual(probe.connect_ex(("127.0.0.1", port)), 0)
        probe.close()
        self.assertFalse(Path(self.audit).exists())
        self.assertFalse(Path(self.log).exists())

        # make_server itself raises the strict refusal (same line, pre-bind).
        err2 = io.StringIO()
        with redirect_stderr(err2):
            with self.assertRaises(releases.PinCheckError):
                make_server(
                    self.db, self.audit, "127.0.0.1", port,
                    world_db=self.world_db, oracle_db=self.oracle_v13,
                    eglink_db=self.eglink_db, annot_db=self.annot_db,
                    diff_db=self.diff_db, diff_policy="live_vs_era",
                    release_index=idx_path, pin_check="strict",
                )
        self.assertEqual(err2.getvalue(), expected)
        probe = socket.socket()
        probe.settimeout(1.0)
        self.assertNotEqual(probe.connect_ex(("127.0.0.1", port)), 0)
        probe.close()

    def test_strict_serves_on_all_match_and_incomplete(self):
        rel_ok = self._make_rel()
        httpd, _port, err = self._start([rel_ok], pin_check="strict")
        self.assertEqual(
            err, "notthott: pins vs served v2026.12.1: 7 of 7 match.\n"
        )
        self.assertEqual(httpd.RequestHandlerClass.startup_pin_state, "all_match")

        rel_inc = self._make_rel(omit_oracle_sha=True)
        httpd2, port2, err2 = self._start([rel_inc], pin_check="strict")
        self.assertEqual(
            err2,
            "notthott: pins vs served v2026.12.1: 6 of 7 match; "
            "1 could not be verified (oracle).\n",
        )
        self.assertEqual(httpd2.RequestHandlerClass.startup_pin_state, "incomplete")
        status, man = self._getj(port2, "/api/v1/manifest")
        self.assertEqual(status, 200)
        self.assertIs(man["release"]["matches_served"], False)
        self.assertEqual(man["release"]["mismatched"], [])

    # -- AC-3/AC-8: incomplete is flagged, never called a mismatch ----------

    def test_incomplete_boot_line_banner_and_manifest(self):
        rel = self._make_rel(omit_oracle_sha=True)
        httpd, port, err = self._start([rel])
        self.assertEqual(
            err,
            "notthott: pins vs served v2026.12.1: 6 of 7 match; "
            "1 could not be verified (oracle).\n",
        )
        self.assertEqual(
            httpd.RequestHandlerClass.startup_pin_state, "incomplete"
        )
        boot_sc = httpd.RequestHandlerClass.startup_pin_check
        status, api = self._getj(port, "/api/v1/data-releases/v2026.12.1")
        self.assertEqual(status, 200)
        sc = api["served_check"]
        self.assertEqual(boot_sc, sc)
        self.assertFalse(sc["ok"])
        self.assertEqual((sc["matched"], sc["total"]), (6, 7))
        self.assertNotIn("mismatch", [c["status"] for c in sc["checks"]])

        status, man = self._getj(port, "/api/v1/manifest")
        self.assertEqual(status, 200)
        self.assertIs(man["release"]["matches_served"], False)
        self.assertEqual(man["release"]["mismatched"], [])

        status, idx = self._get(port, "/data-releases")
        self.assertEqual(status, 200)
        self.assertIn(
            '<p class="annot-line"><span class="muted">'
            "Pins vs served: 6 of 7 match; 1 could not be verified (oracle)."
            "</span></p>",
            idx,
        )
        self.assertNotIn("Release pins do not match served data", idx)
        self.assertNotIn('class="badge bad"', idx)
        self.assertNotIn("; this server serves", idx)

    # -- AC-11: no new hash function/predicate; one boot _meta read ---------

    def test_boot_no_extra_hashing_and_one_meta_read(self):
        rel = self._make_rel()
        idx_path = self._write_index([rel])
        err = io.StringIO()
        with mock.patch(
            "notthott.releases.hash_file_sha256",
            wraps=releases.hash_file_sha256,
        ) as mock_hash, mock.patch(
            "notthott.diff_surface.schema.meta", wraps=schema.meta
        ) as mock_meta:
            with redirect_stderr(err):
                httpd = make_server(
                    self.db, self.audit, "127.0.0.1", 0,
                    log_path=self.log,
                    world_db=self.world_db, oracle_db=self.oracle_v13,
                    eglink_db=self.eglink_db, annot_db=self.annot_db,
                    diff_db=self.diff_db, diff_policy="live_vs_era",
                    release_index=idx_path,
                )
        httpd.server_close()
        # Same 6 startup hashes as S1 (diff_sha + 5 layer files, diff reused).
        self.assertEqual(mock_hash.call_count, 6)
        # Exactly one read-only client _meta read for the boot evaluation.
        self.assertEqual(mock_meta.call_count, 1)
        self.assertEqual(
            err.getvalue(), "notthott: pins vs served v2026.12.1: 7 of 7 match.\n"
        )

    # -- AC-7/E11: no index -> silent boot, null flag ------------------------

    def test_no_index_boot_silent_and_manifest_null(self):
        err = io.StringIO()
        with redirect_stderr(err):
            httpd = make_server(
                self.db, self.audit, "127.0.0.1", 0, log_path=self.log,
            )
        threading.Thread(target=httpd.serve_forever, daemon=True).start()
        self._servers.append(httpd)
        port = httpd.server_address[1]
        self.assertNotIn("pins vs served", err.getvalue())
        self.assertEqual(httpd.RequestHandlerClass.startup_pin_state, "not_configured")
        self.assertIsNone(httpd.RequestHandlerClass.startup_pin_check)

        status, man = self._getj(port, "/api/v1/manifest")
        self.assertEqual(status, 200)
        relb = man["release"]
        self.assertIsNone(relb["matches_served"])
        self.assertEqual(relb["mismatched"], [])
        self.assertIsNone(relb["id"])
        self.assertEqual(relb["note"], "no data release recorded")
        self.assertEqual(self._get(port, "/data-releases")[0], 503)
        self.assertEqual(
            self._getj(port, "/api/v1/data-releases")[0], 503
        )
        self.assertEqual(
            self._getj(port, "/api/v1/data-releases/v2026.12.1")[0], 503
        )
        self.assertEqual(
            self._get(port, "/data-releases/v2026.12.1")[0], 404
        )

    # -- AC-6: --pin-check CLI flag -----------------------------------------

    def test_serve_help_and_pin_check_cli_default(self):
        parser = cli._build_parser()
        args = parser.parse_args(["serve", "--db", "x.sqlite"])
        self.assertEqual(args.pin_check, "flag")
        args_strict = parser.parse_args(
            ["serve", "--db", "x.sqlite", "--pin-check", "strict"]
        )
        self.assertEqual(args_strict.pin_check, "strict")
        with redirect_stderr(io.StringIO()):
            with self.assertRaises(SystemExit):
                parser.parse_args(
                    ["serve", "--db", "x.sqlite", "--pin-check", "nope"]
                )
        buf = io.StringIO()
        with redirect_stdout(buf):
            with self.assertRaises(SystemExit) as cm:
                parser.parse_args(["serve", "--help"])
        self.assertEqual(cm.exception.code, 0)
        help_text = buf.getvalue()
        self.assertIn("--pin-check {flag,strict}", help_text)
        self.assertIn("default: flag", help_text)


if __name__ == "__main__":
    unittest.main()
