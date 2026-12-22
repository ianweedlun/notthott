"""Synthetic-fixture tests for the Blizzard API pilot importer.

No network: a fake transport serves hand-built JSON bodies under a fake
70399 namespace header. No real credentials or API text are used.
"""

from __future__ import annotations

import contextlib
import hashlib
import io
import json
import os
import shutil
import sqlite3
import tempfile
import unittest
from pathlib import Path
from unittest import mock

from notthott import cli as cli_mod
from notthott import world_blizzardapi as wb

ENV = {"BLIZZARD_CLIENT_ID": "fake-id", "BLIZZARD_CLIENT_SECRET": "fake-secret-value"}
GOOD_NS = "static-1.60.1_70399-forever-us"


def _route(payload, *, ns=GOOD_NS, schema="synthetic", status=200, extra=None):
    headers = {"battlenet-namespace": ns, "battlenet-schema": schema, "battlenet-schema-revision": "1"}
    if extra:
        headers.update(extra)
    return (status, headers, json.dumps(payload).encode())


class FakeTransport:
    def __init__(self, routes, *, fail_once=None):
        self.routes = routes
        self.calls = []  # (method, path)
        self.fail_once = fail_once or {}  # path -> (status, headers) consumed once

    def __call__(self, method, url, headers, body):
        from urllib.parse import urlparse

        path = urlparse(url).path
        self.calls.append((method, path))
        if "oauth.battle.net" in url:
            return wb.RawResponse(200, {}, json.dumps({"access_token": "fake-token-123", "token_type": "bearer"}).encode())
        if path in self.fail_once:
            status, hdrs = self.fail_once.pop(path)
            return wb.RawResponse(status, hdrs, b"{}")
        status, hdrs, payload = self.routes[path]
        return wb.RawResponse(status, hdrs, payload)

    def detail_calls(self):
        return [p for _, p in self.calls if "/index" not in p and "playable-class" not in p and "token" not in p]


def make_routes(*, ns=GOOD_NS):
    return {
        "/data/wow/playable-class/index": _route({"classes": []}, ns=ns, schema="playable-class-index"),
        "/data/wow/achievement/index": _route({"achievements": [{"id": 11}, {"id": 12}]}),
        "/data/wow/achievement/11": _route({"id": 11, "name": "Synthetic A"}),
        "/data/wow/achievement/12": _route({"id": 12, "name": "Synthetic B"}),
        "/data/wow/item-set/index": _route({"item_sets": [{"id": 21}]}),
        "/data/wow/item-set/21": _route({"id": 21, "name": "Synthetic Set"}),
        "/data/wow/talent/index": _route({"talents": [{"id": 31}, {"id": 32}]}),
        "/data/wow/talent/31": _route({"id": 31}),
        "/data/wow/talent/32": _route({"id": 32}),
        "/data/wow/talent-tree/index": _route({
            "spec_talent_trees": [{"key": {"href": "https://us.api.blizzard.com/data/wow/talent-tree/41/playable-specialization/3"}, "name": "Synthetic Spec"}],
            "class_talent_trees": [{"key": {"href": "https://us.api.blizzard.com/data/wow/talent-tree/42"}, "name": "Synthetic Class"}],
        }),
        "/data/wow/talent-tree/41/playable-specialization/3": _route({"id": 41}),
        "/data/wow/talent-tree/42": _route({"id": 42}),
    }


class BlizzardApiImportTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp(prefix="blizzapi-test-"))
        self.addCleanup(lambda: shutil.rmtree(self.root, ignore_errors=True))
        self.out = self.root / "private.sqlite"
        self.cache = self.root / "cache"
        self.sleeps = []

    def _import(self, transport, env=None):
        return wb.import_blizzardapi(
            self.out, self.cache, env=ENV if env is None else env,
            transport=transport, sleeper=self.sleeps.append,
            clock=lambda: 0.0, retrieved_at="2026-12-22T00:00:00+00:00", rps=0,
        )

    def test_happy_path_counts_and_provenance(self):
        report = self._import(FakeTransport(make_routes()))
        self.assertEqual(report["counts"], {"achievement": 2, "item-set": 1, "talent": 2, "talent-tree": 2})
        self.assertEqual(report["namespace_resolved"], GOOD_NS)
        self.assertEqual(report["build"], "1.60.1_70399")
        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            rows = conn.execute(
                "SELECT endpoint, path, namespace_requested, namespace_resolved, build, "
                "http_status, schema, schema_revision, response_sha256 FROM api_responses "
                "WHERE endpoint='achievement' ORDER BY path"
            ).fetchall()
            self.assertEqual([r[1] for r in rows], ["/data/wow/achievement/11", "/data/wow/achievement/12", "/data/wow/achievement/index"])
            body = json.dumps({"id": 11, "name": "Synthetic A"}).encode()  # note: fake encodes with default separators
            for r in rows:
                self.assertEqual(r[2:], (wb.REQUESTED_NAMESPACE, GOOD_NS, "1.60.1_70399", 200, "synthetic", "1", r[8]))
            self.assertEqual(rows[0][8], hashlib.sha256(body).hexdigest())
            n = conn.execute("SELECT COUNT(*) FROM entities WHERE endpoint='talent-tree' AND entity_id IS NOT NULL").fetchone()[0]
            self.assertEqual(n, 2)
            meta = dict(conn.execute("SELECT key, value FROM import_meta").fetchall())
            self.assertEqual(meta["source"], "world:blizzardapi")
        finally:
            conn.close()

    def test_build_guard_trips_and_writes_nothing(self):
        transport = FakeTransport(make_routes(ns="static-1.60.1_71542-forever-us"))
        with self.assertRaises(wb.BuildGuardError) as cm:
            self._import(transport)
        self.assertIn("static-1.60.1_71542-forever-us", str(cm.exception))
        self.assertIn("71542", str(cm.exception))
        self.assertFalse(self.out.exists())
        self.assertEqual(transport.detail_calls(), [])

    def test_missing_env_fails_without_network(self):
        transport = FakeTransport(make_routes())
        with self.assertRaises(wb.BlizzardApiError) as cm:
            self._import(transport, env={"BLIZZARD_CLIENT_ID": "x"})
        self.assertIn("BLIZZARD_CLIENT_SECRET", str(cm.exception))
        self.assertEqual(transport.calls, [])

    def test_429_backoff_then_success(self):
        transport = FakeTransport(
            make_routes(),
            fail_once={"/data/wow/achievement/11": (429, {"retry-after": "2"})},
        )
        report = self._import(transport)
        self.assertEqual(report["retries_429"], 1)
        self.assertIn(2.0, self.sleeps)
        self.assertEqual(report["counts"]["achievement"], 2)

    def test_second_run_is_all_cache_hits_except_guard(self):
        first = self._import(FakeTransport(make_routes()))
        transport2 = FakeTransport(make_routes())
        second = self._import(transport2)
        self.assertEqual(transport2.detail_calls(), [])
        self.assertEqual(second["cache_hits"], first["responses"] - 1)  # guard is always live
        self.assertEqual(second["counts"], first["counts"])

    def test_no_secrets_in_report_db_or_errors(self):
        report = self._import(FakeTransport(make_routes()))
        blob = json.dumps(report)
        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            for table in ("api_responses", "import_meta"):
                for row in conn.execute(f"SELECT * FROM {table}"):
                    blob += repr(row)
        finally:
            conn.close()
        self.assertNotIn("fake-secret-value", blob)
        self.assertNotIn("fake-token-123", blob)
        self.assertNotIn("fake-id", blob)

    def test_cli_missing_env_is_clean(self):
        err = io.StringIO()
        with mock.patch.dict(os.environ, {}, clear=True), contextlib.redirect_stderr(err):
            code = cli_mod.main(["import-blizzardapi", "--out", str(self.out), "--cache-dir", str(self.cache)])
        self.assertEqual(code, 2)
        self.assertIn("BLIZZARD_CLIENT_ID", err.getvalue())
        self.assertFalse(self.out.exists())
