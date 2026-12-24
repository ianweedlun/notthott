"""Data-release page + release identity tests (DIFF-PAGE-BRIEF.md slice 3).

The release metadata JSON is a private artifact (outside git); these tests
use synthetic indexes written to temp dirs. The loader is strict (grammar,
uniqueness, monotonicity, enum values) and the server fails fast on a
malformed index; pages/manifest render exactly one source — never a
fabricated id. Missing optional values render "not recorded" (amber),
distinct from present/not-applicable.
"""

from __future__ import annotations

import json
import re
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
from notthott import releases  # noqa: E402
from notthott.server import make_server  # noqa: E402

from test_diff_page import build_diff_artifact, LIVE_META_FRESH, ERA_META  # noqa: E402

RELEASE_V0 = {
    "id": "v2026.11.1",
    "created_at": "2026-11-30T09:00:00Z",
    "build": {
        "product": "wowf", "version": "1.60.1.71542",
        "build_key": "8974db196b2e67b4609f41ce1a88f552", "locale": "enUS",
        "hotfix": {"status": "applied", "dbcache_sha256": "abc123"},
    },
    "layers": [
        {"artifact": "wowf-1.60.1.71542.sqlite", "layer": "client",
         "source_type": "cdn", "namespace": "wowf",
         "target_build": "1.60.1.71542",
         "retrieved_at": "2026-12-22T01:34:11Z", "sha256": "1111"},
    ],
    "diff": None,  # a release without a diff must render "not recorded"
    "repin_trigger": "layer-reimport",
    "policy": {"diff_publish": "live_only"},
}

RELEASE_V1 = {
    "id": "v2026.12.1",
    "created_at": "2026-12-23T12:00:00Z",
    "build": {
        "product": "wowf", "version": "1.60.1.71619",
        "build_key": "2544a6cbf19971cf97258bcc87b3285c", "locale": "enUS",
        "hotfix": {"status": "applied",
                   "dbcache_sha256": "0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11"},
    },
    "layers": [
        {"artifact": "wowf-1.60.1.71619.sqlite", "layer": "client",
         "source_type": "cdn", "namespace": "wowf",
         "target_build": "1.60.1.71619",
         "retrieved_at": "2026-12-23T16:05:06Z", "sha256": "2222"},
        {"artifact": "oracle-v1-2026-12-23.sqlite", "layer": "oracle",
         "source_type": "derived", "commit": "c739c0ab",
         "namespace": "wowf", "target_build": "1.60.1.71619",
         "retrieved_at": "2026-12-23T10:00:00Z", "sha256": "3333"},
    ],
    "diff": {
        "id": "diff-forever-1601-vs-era-1159", "schema_version": "1",
        "live": {"product": "wowf", "version": "1.60.1.71619",
                 "build_key": "2544a6cbf19971cf97258bcc87b3285c"},
        "era": {"product": "wow_classic_era", "version": "1.15.9.71313",
                "build_key": "e9ece7b81caa1e36953fda756d341de7"},
        "sha256": "7d53ae4b232cc9a618a70383c94dbceacb98bd481ee17495010a1942c38cb220",
        "policy": "live_vs_era",
    },
    "repin_trigger": "build-pin-change",
    "policy": {"diff_publish": "live_vs_era"},
}


def make_release_index(path, releases_list=None):
    if releases_list is None:
        releases_list = [RELEASE_V0, RELEASE_V1]
    doc = {"schema_version": 1, "releases": releases_list}
    Path(path).write_text(json.dumps(doc, indent=2), encoding="utf-8")
    return str(path)


class ReleaseIndexLoaderTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()

    def tearDown(self):
        self.tmp.cleanup()

    def _write(self, doc):
        p = Path(self.tmp.name) / "index.json"
        p.write_text(json.dumps(doc), encoding="utf-8")
        return str(p)

    def test_valid_index_loads_in_order(self):
        path = make_release_index(
            str(Path(self.tmp.name) / "index.json"))
        loaded = releases.load_release_index(path)
        self.assertEqual([r["id"] for r in loaded],
                         ["v2026.11.1", "v2026.12.1"])
        self.assertEqual(releases.current_release(loaded)["id"], "v2026.12.1")
        self.assertIsNone(releases.current_release([]))
        self.assertIsNone(releases.current_release(None))

    def test_id_grammar_enforced(self):
        for bad in ("2026.12.1", "v2026.13.1", "vabcd.12.1", "v2026.12",
                    "v2026.12.1.2", "", "vx2026.12.1"):
            with self.subTest(bad=bad):
                self.assertFalse(releases.valid_release_id(bad))
        for good in ("v2026.12.1", "v2026.1.12", "v2026.12.100"):
            with self.subTest(good=good):
                self.assertTrue(releases.valid_release_id(good))

    def test_malformed_indexes_rejected_whole(self):
        base = json.loads(json.dumps({"schema_version": 1,
                                      "releases": [RELEASE_V1]}))
        cases = {
            "bad id": {"releases": [dict(RELEASE_V1, id="2026.12.1")]},
            "duplicate id": {"releases": [RELEASE_V0, dict(RELEASE_V1,
                                                           id="v2026.11.1")]},
            "backwards created_at": {
                "releases": [RELEASE_V1, dict(RELEASE_V0,
                                              created_at="2026-11-01T00:00:00Z")]},
            "bad repin_trigger": {"releases": [dict(RELEASE_V1,
                                                    repin_trigger="whim")]},
            "bad policy": {"releases": [dict(RELEASE_V1,
                                             policy={"diff_publish": "ptr"})]},
            "missing keys": {"releases": [{"id": "v2026.12.1"}]},
            "layers not a list": {"releases": [dict(RELEASE_V1, layers={})]},
            "layer not an object": {"releases": [dict(RELEASE_V1,
                                                      layers=["client"])]},
            "build missing version": {
                "releases": [dict(RELEASE_V1,
                                  build=dict(RELEASE_V1["build"],
                                             version=""))]},
            "created_at not ISO": {"releases": [dict(RELEASE_V1,
                                                     created_at="tomorrow")]},
        }
        for name, doc in cases.items():
            with self.subTest(case=name):
                with self.assertRaises(releases.ReleaseIndexError):
                    releases.load_release_index(self._write(doc))

    def test_non_json_and_wrong_shape_rejected(self):
        p = Path(self.tmp.name) / "index.json"
        p.write_text("{not json", encoding="utf-8")
        with self.assertRaises(releases.ReleaseIndexError):
            releases.load_release_index(str(p))
        with self.assertRaises(releases.ReleaseIndexError):
            releases.load_release_index(self._write({"releases": "nope"}))
        with self.assertRaises(releases.ReleaseIndexError):
            releases.load_release_index(
                str(Path(self.tmp.name) / "missing.json"))

    def test_malformed_index_fails_server_startup(self):
        db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(db)
        audit = str(Path(self.tmp.name) / "corrections.jsonl")
        bad = self._write({"releases": [dict(RELEASE_V1, id="nope")]})
        with self.assertRaises(releases.ReleaseIndexError):
            make_server(db, audit, "127.0.0.1", 0, release_index=bad)


class DataReleasePageTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.class_tmp = tempfile.TemporaryDirectory()
        cls.diff_db = build_diff_artifact(
            cls.class_tmp.name, "rel-cross", LIVE_META_FRESH, ERA_META)

    @classmethod
    def tearDownClass(cls):
        cls.class_tmp.cleanup()

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self.index = make_release_index(
            str(Path(self.tmp.name) / "index.json"))
        self._servers = []

    def tearDown(self):
        for httpd in self._servers:
            httpd.shutdown()
            httpd.server_close()
        self.tmp.cleanup()

    def _matching_index(self, name="match.json"):
        """A release index whose diff block names the attached fixture
        artifact exactly (id = file stem, sha256 = actual digest)."""
        import hashlib
        sha = hashlib.sha256(Path(self.diff_db).read_bytes()).hexdigest()
        matching = json.loads(json.dumps(RELEASE_V1))
        matching["diff"]["id"] = Path(self.diff_db).stem
        matching["diff"]["sha256"] = sha
        return make_release_index(str(Path(self.tmp.name) / name), [matching])

    def _start(self, *, release_index="attach", diff_db=None,
               diff_policy=None):
        ri = None if release_index is None else (
            self.index if release_index == "attach" else release_index)
        httpd = make_server(
            self.db, self.audit, "127.0.0.1", 0, log_path=self.log,
            release_index=ri, diff_db=diff_db, diff_policy=diff_policy)
        threading.Thread(target=httpd.serve_forever, daemon=True).start()
        self._servers.append(httpd)
        return httpd, httpd.server_address[1]

    def _get(self, port, path):
        url = f"http://127.0.0.1:{port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=10) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            return exc.code, exc.read().decode()

    def _getj(self, port, path):
        status, body = self._get(port, path)
        try:
            return status, json.loads(body)
        except json.JSONDecodeError:
            return status, {}

    # -- manifest block -------------------------------------------------------

    def test_manifest_release_block_attached(self):
        _, port = self._start(release_index=self._matching_index(),
                              diff_db=self.diff_db,
                              diff_policy="live_vs_era")
        status, data = self._getj(port, "/api/v1/manifest")
        self.assertEqual(status, 200)
        rel = data["release"]
        self.assertEqual(rel["id"], "v2026.12.1")
        self.assertEqual(rel["created_at"], "2026-12-23T12:00:00Z")
        self.assertEqual(rel["policy"], "live_vs_era")
        self.assertTrue(rel["diff_available"])
        self.assertNotIn("note", rel)
        # existing keys unchanged (additive only)
        for key in ("schema_version", "code", "product", "build", "hotfix",
                    "tool", "export", "tables", "layers", "gaps"):
            self.assertIn(key, data)

    def test_manifest_diff_pin_cross_checked(self):
        # A release naming a DIFFERENT diff artifact must never render
        # diff_available: true while /diff serves another artifact.
        _, port = self._start(diff_db=self.diff_db, diff_policy="live_vs_era")
        status, data = self._getj(port, "/api/v1/manifest")
        self.assertEqual(status, 200)
        rel = data["release"]
        self.assertFalse(rel["diff_available"])
        self.assertIn("does not match", rel.get("note", ""))
        # Exact pin match (id = stem, sha256 = digest) -> available, no note.
        _, port2 = self._start(release_index=self._matching_index(),
                               diff_db=self.diff_db,
                               diff_policy="live_vs_era")
        status, data = self._getj(port2, "/api/v1/manifest")
        self.assertEqual(status, 200)
        self.assertTrue(data["release"]["diff_available"])
        self.assertNotIn("note", data["release"])

    def test_manifest_release_block_diff_available_follows_gate(self):
        # diff attached but policy unconfigured -> not available
        _, port = self._start(diff_db=self.diff_db, diff_policy=None)
        status, data = self._getj(port, "/api/v1/manifest")
        self.assertEqual(status, 200)
        self.assertFalse(data["release"]["diff_available"])
        # no diff attached -> not available
        _, port = self._start()
        status, data = self._getj(port, "/api/v1/manifest")
        self.assertEqual(status, 200)
        self.assertFalse(data["release"]["diff_available"])

    def test_manifest_release_block_unattached_is_explicit_nulls(self):
        _, port = self._start(release_index=None)
        status, data = self._getj(port, "/api/v1/manifest")
        self.assertEqual(status, 200)
        rel = data["release"]
        self.assertEqual(rel["id"], None)
        self.assertEqual(rel["created_at"], None)
        self.assertEqual(rel["policy"], None)
        self.assertEqual(rel["note"], "no data release recorded")
        self.assertFalse(rel["diff_available"])

    # -- pages ------------------------------------------------------------------

    def test_index_page_lists_releases_with_diff_state(self):
        _, port = self._start()
        status, body = self._get(port, "/data-releases")
        self.assertEqual(status, 200)
        self.assertIn("Data releases", body)
        self.assertIn('href="/data-releases/v2026.11.1"', body)
        self.assertIn('href="/data-releases/v2026.12.1"', body)
        self.assertIn("1.60.1.71542", body)
        self.assertIn("1.60.1.71619", body)
        self.assertIn("diff-forever-1601-vs-era-1159", body)
        # a release without a diff: "not recorded" (amber), never blank
        self.assertIn("not recorded", body)
        self.assertIn("Where this came from", body)

    def test_detail_page_renders_metadata_verbatim(self):
        _, port = self._start()
        status, body = self._get(port, "/data-releases/v2026.12.1")
        self.assertEqual(status, 200)
        self.assertIn("v2026.12.1", body)
        self.assertIn("2026-12-23T12:00:00Z", body)
        # build pin from metadata
        self.assertIn("2544a6cbf19971cf97258bcc87b3285c", body)
        self.assertIn("0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11",
                      body)
        # layer pins
        self.assertIn("wowf-1.60.1.71619.sqlite", body)
        self.assertIn("oracle-v1-2026-12-23.sqlite", body)
        self.assertIn("c739c0ab", body)
        self.assertIn("2026-12-23T16:05:06Z", body)
        # diff pin (both sides + sha256 + policy)
        self.assertIn("diff-forever-1601-vs-era-1159", body)
        self.assertIn("wow_classic_era", body)
        self.assertIn("1.15.9.71313", body)
        self.assertIn("7d53ae4b232cc9a618a70383c94dbceacb98bd481ee17495010a1942c38cb220",
                      body)
        # repin trigger + policy
        self.assertIn("build-pin-change", body)
        self.assertIn("live_vs_era", body)
        self.assertIn("Where this came from", body)

    def test_detail_missing_optional_renders_not_recorded(self):
        _, port = self._start()
        not_rec_commit = (
            '<div class="fl">Commit / release</div>'
            '<div class="fv"><span class="b warn">not recorded</span></div>'
        )
        for path in ("/data-releases/v2026.11.1", "/data-releases/v2026.12.1"):
            with self.subTest(path=path):
                status, body = self._get(port, path)
                self.assertEqual(status, 200)
                self.assertIn("not recorded", body)
                self.assertIn(not_rec_commit, body)
                self.assertNotIn('<div class="fv">\u2014</div>', body)
        status, v0_body = self._get(port, "/data-releases/v2026.11.1")
        self.assertEqual(status, 200)
        self.assertIn("layer-reimport", v0_body)

    def test_unknown_and_malformed_ids_404(self):
        _, port = self._start()
        for path in ("/data-releases/v2026.10.9", "/data-releases/v2026.99.1",
                     "/data-releases/2026.12.1", "/data-releases/vabcd.1.1"):
            with self.subTest(path=path):
                status, body = self._get(port, path)
                self.assertEqual(status, 404, path)
                self.assertIn("Unknown release", body)

    def test_unattached_is_explicit_503_not_blank(self):
        _, port = self._start(release_index=None)
        status, body = self._get(port, "/data-releases")
        self.assertEqual(status, 503)
        self.assertIn("No data release recorded", body)
        status, data = self._getj(port, "/api/v1/data-releases")
        self.assertEqual(status, 503)
        self.assertEqual(data["error"], "releases_not_configured")
        status, data = self._getj(port, "/api/v1/data-releases/v2026.12.1")
        self.assertEqual(status, 503)

    # -- API --------------------------------------------------------------------

    def test_api_index_and_detail(self):
        _, port = self._start()
        status, data = self._getj(port, "/api/v1/data-releases")
        self.assertEqual(status, 200)
        self.assertEqual(data["total"], 2)
        self.assertEqual([r["id"] for r in data["releases"]],
                         ["v2026.11.1", "v2026.12.1"])
        v1 = data["releases"][1]
        self.assertEqual(v1["build"]["version"], "1.60.1.71619")
        self.assertEqual(v1["build"]["product"], "wowf")
        self.assertEqual(v1["diff_id"], "diff-forever-1601-vs-era-1159")
        self.assertEqual(len(v1["layers"]), 2)
        self.assertIsNone(data["releases"][0]["diff_id"])
        # pagination
        status, data = self._getj(
            port, "/api/v1/data-releases?page_size=1&page=2")
        self.assertEqual(status, 200)
        self.assertEqual([r["id"] for r in data["releases"]], ["v2026.12.1"])
        status, data = self._getj(port, "/api/v1/data-releases?page=3")
        self.assertEqual(status, 404)
        self.assertEqual(data["error"], "page_not_found")
        # detail
        status, data = self._getj(port, "/api/v1/data-releases/v2026.12.1")
        self.assertEqual(status, 200)
        self.assertEqual(data["id"], "v2026.12.1")
        self.assertEqual(data["repin_trigger"], "build-pin-change")
        self.assertEqual(data["policy"]["diff_publish"], "live_vs_era")
        status, data = self._getj(port, "/api/v1/data-releases/v2026.99.1")
        self.assertEqual(status, 404)
        self.assertEqual(data["error"], "not_found")

    # -- one source: manifest == drawer == pages ---------------------------------

    def test_release_id_one_source_everywhere(self):
        _, port = self._start(diff_db=self.diff_db,
                              diff_policy="live_vs_era")
        status, manifest = self._getj(port, "/api/v1/manifest")
        self.assertEqual(status, 200)
        rid = manifest["release"]["id"]
        self.assertEqual(rid, "v2026.12.1")
        drawer_row = f"<div>Data release<b>{rid}</b></div>"
        for path in ("/", "/items/25", "/data-releases",
                     "/data-releases/v2026.12.1", "/diff"):
            with self.subTest(path=path):
                status, body = self._get(port, path)
                self.assertEqual(status, 200, path)
                self.assertIn(drawer_row, body)       # build drawer line
                self.assertIn(rid, body)
                self.assertIn('class="release-line"', body)  # footer line

    def test_no_release_row_without_index(self):
        _, port = self._start(release_index=None)
        status, body = self._get(port, "/")
        self.assertEqual(status, 200)
        self.assertNotIn("Data release<b>", body)
        self.assertNotIn('class="release-line"', body)


if __name__ == "__main__":
    unittest.main()