"""3D slice 0 tests (MODEL-VIEWER-BRIEF §11, synthetic fixtures only).

Pins: manifest-gated /model-files serving (immutable cache, ETag/304,
404 off-manifest), /api/v1/assets/* still 404, viewer section on
/items/19019 + /npcs/2671 with a no-JS text table and no download
affordance, honest empty states on /items/733 + /npcs/1, vendored
three.js serving, and the live-measured /models/coverage page.
"""

from __future__ import annotations

import hashlib
import json
import sqlite3
import subprocess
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
from notthott import server  # noqa: E402
from notthott.server import make_server  # noqa: E402

GLB_BYTES = b"glTF-synthetic-fixture-bytes"
GLTF_BYTES = b'{"asset":{"version":"2.0"},"buffers":[{"uri":"113750.bin"}]}'
BIN_BYTES = b"synthetic-buffer-bytes"
PNG_BYTES = b"\x89PNG\r\n\x1a\nsynthetic-texture"


def _sha(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def make_model_db(path: str) -> None:
    make_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE ItemModifiedAppearance (ID INTEGER, ItemID INTEGER, ItemAppearanceID INTEGER);
            CREATE TABLE ItemAppearance (ID INTEGER, ItemDisplayInfoID INTEGER);
            CREATE TABLE ItemDisplayInfo (ID INTEGER, ModelResourcesID_0 INTEGER, ModelResourcesID_1 INTEGER);
            CREATE TABLE ModelFileData (FileDataID INTEGER, LodCount INTEGER, ModelResourcesID INTEGER);
            CREATE TABLE Creature (ID INTEGER, DisplayID_0 INTEGER);
            CREATE TABLE CreatureDisplayInfo (ID INTEGER, ModelID INTEGER);
            CREATE TABLE CreatureModelData (ID INTEGER, FileDataID INTEGER);
            """
        )
        conn.executemany(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) VALUES (?,?,?,?,?,?)",
            [(19019, 2, 7, 1, 21, 0), (733, 2, 7, 1, 21, 0)],
        )
        conn.executemany(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, OverallQualityID, InventoryType) VALUES (?,?,?,?,?,?,?)",
            [(19019, "Synthetic Blade", "", 80, 60, 5, 21), (733, "Synthetic Stew", "", 5, 5, 1, 21)],
        )
        # Item 19019 resolves a model; item 733 has no display-info row.
        conn.execute("INSERT INTO ItemModifiedAppearance VALUES (1, 19019, 10)")
        conn.execute("INSERT INTO ItemAppearance VALUES (10, 20)")
        conn.execute("INSERT INTO ItemDisplayInfo VALUES (20, 16555, 0)")
        conn.execute("INSERT INTO ModelFileData VALUES (148234, 0, 16555)")
        conn.execute("INSERT INTO Creature VALUES (2671, 30)")
        conn.execute("INSERT INTO CreatureDisplayInfo VALUES (30, 40)")
        conn.execute("INSERT INTO CreatureModelData VALUES (40, 126061)")
        conn.commit()
    finally:
        conn.close()


def make_models_dir(path: Path) -> str:
    path.mkdir(parents=True, exist_ok=True)
    sha = hashlib.sha256(GLB_BYTES).hexdigest()
    for fdid in (148234, 126061):
        (path / f"{fdid}.glb").write_bytes(GLB_BYTES)
    (path / "113750.gltf").write_bytes(GLTF_BYTES)
    (path / "113750.bin").write_bytes(BIN_BYTES)
    (path / "113750-lod1.png").write_bytes(PNG_BYTES)
    manifest = {
        "build": "1.60.1.71542",
        "models": {
            str(fdid): {
                "fdid": fdid,
                "status": "exported",
                "file": f"{fdid}.glb",
                "bytes": len(GLB_BYTES),
                "sha256": sha,
                "triangles": 292,
                "materials": 3,
                "textures": 3,
                "source_path": "synthetic/path.m2",
                "build_pin": "build=1.60.1.71542 locale=enUS layer=base",
            }
            for fdid in (148234, 126061)
        } | {
            "113750": {
                "fdid": 113750,
                "status": "exported",
                "kind": "wmo",
                "format": "gltf",
                "file": "113750.gltf",
                "bytes": len(GLTF_BYTES),
                "sha256": _sha(GLTF_BYTES),
                "files": [
                    {"name": "113750.gltf", "role": "model", "bytes": len(GLTF_BYTES), "sha256": _sha(GLTF_BYTES)},
                    {"name": "113750.bin", "role": "buffer", "bytes": len(BIN_BYTES), "sha256": _sha(BIN_BYTES)},
                    {"name": "113750-lod1.png", "role": "texture", "bytes": len(PNG_BYTES), "sha256": _sha(PNG_BYTES)},
                ],
            },
        },
        "negative_controls": [
            {"id": 733, "kind": "item", "status": "no-model-in-export", "display_rows": 0},
            {"id": 1, "kind": "npc", "status": "not-in-client-export", "creature_rows": 0},
        ],
    }
    (path / "manifest.json").write_text(json.dumps(manifest), encoding="utf-8")
    return sha


class ModelSliceTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.tmp = tempfile.TemporaryDirectory()
        root = Path(cls.tmp.name)
        cls.db = str(root / "fixture.sqlite")
        make_model_db(cls.db)
        cls.sha = make_models_dir(root / "models")
        cls.server = make_server(cls.db, str(root / "audit.jsonl"), "127.0.0.1", 0,
                                 models_dir=str(root / "models"))
        cls.port = cls.server.server_address[1]
        cls.thread = threading.Thread(target=cls.server.serve_forever, daemon=True)
        cls.thread.start()

    @classmethod
    def tearDownClass(cls) -> None:
        cls.server.shutdown()
        cls.tmp.cleanup()

    def fetch(self, path: str, headers: dict | None = None):
        req = urllib.request.Request(
            f"http://127.0.0.1:{self.port}{path}", headers=headers or {})
        try:
            with urllib.request.urlopen(req, timeout=10) as resp:
                return resp.status, resp.headers, resp.read()
        except urllib.error.HTTPError as exc:
            return exc.code, exc.headers, exc.read()

    def test_model_file_served_immutable_with_etag(self):
        status, headers, body = self.fetch("/model-files/148234.glb")
        self.assertEqual(status, 200)
        self.assertEqual(body, GLB_BYTES)
        self.assertEqual(headers.get("Content-Type"), "model/gltf-binary")
        self.assertIn("immutable", headers.get("Cache-Control") or "")
        self.assertEqual(headers.get("ETag"), f'"{self.sha}"')
        self.assertNotIn("attachment", headers.get("Content-Disposition") or "")

    def test_model_file_etag_304(self):
        status, _, body = self.fetch("/model-files/126061.glb",
                                     {"If-None-Match": f'"{self.sha}"'})
        self.assertEqual(status, 304)
        self.assertEqual(body, b"")

    def test_model_file_off_manifest_404(self):
        for path in ("/model-files/999999.glb", "/model-files/202316.glb",
                     "/model-files/../manifest.json", "/api/v1/assets/148234.glb"):
            status, _, _ = self.fetch(path)
            self.assertEqual(status, 404, path)

    def test_gltf_bin_png_served_with_types_and_per_file_etags(self):
        cases = [
            ("/model-files/113750.gltf", GLTF_BYTES, "model/gltf+json"),
            ("/model-files/113750.bin", BIN_BYTES, "model/gltf-binary"),
            ("/model-files/113750-lod1.png", PNG_BYTES, "image/png"),
        ]
        for path, expected, content_type in cases:
            status, headers, body = self.fetch(path)
            self.assertEqual(status, 200, path)
            self.assertEqual(body, expected, path)
            self.assertEqual(headers.get("Content-Type"), content_type, path)
            self.assertEqual(headers.get("ETag"), f'"{_sha(expected)}"', path)
            self.assertIn("immutable", headers.get("Cache-Control") or "", path)
            self.assertNotIn("attachment", headers.get("Content-Disposition") or "", path)

    def test_traversal_listing_and_unregistered_file_404(self):
        models_dir = Path(self.tmp.name) / "models"
        (models_dir / "424242.glb").write_bytes(GLB_BYTES)  # on disk, not in manifest
        for path in ("/model-files/..%2f..%2fetc/passwd", "/model-files/",
                     "/model-files/424242.glb", "/model-files/148234.glb.zip",
                     "/model-files/manifest.json"):
            status, _, _ = self.fetch(path)
            self.assertEqual(status, 404, path)

    def test_range_header_serves_full_body_no_seek(self):
        status, _, body = self.fetch("/model-files/148234.glb", {"Range": "bytes=0-3"})
        self.assertEqual(status, 200)
        self.assertEqual(body, GLB_BYTES)

    def test_file_whose_bytes_mismatch_manifest_sha_not_served(self):
        root = Path(self.tmp.name) / "bad-models"
        root.mkdir(exist_ok=True)
        (root / "148234.glb").write_bytes(b"tampered-bytes")
        (root / "manifest.json").write_text(json.dumps({"models": {"148234": {
            "fdid": 148234, "status": "exported", "file": "148234.glb",
            "sha256": _sha(GLB_BYTES)}}}), encoding="utf-8")
        httpd = make_server(self.db, str(root / "audit.jsonl"), "127.0.0.1", 0,
                            models_dir=str(root))
        port = httpd.server_address[1]
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        try:
            with urllib.request.urlopen(
                    f"http://127.0.0.1:{port}/model-files/148234.glb", timeout=10) as resp:
                status = resp.status
        except urllib.error.HTTPError as exc:
            status = exc.code
        finally:
            httpd.shutdown()
            httpd.server_close()
        self.assertEqual(status, 404)

    def test_cli_models_dir_default_is_artifacts_store(self):
        from notthott import cli
        args = cli._build_parser().parse_args(["serve", "--db", "unused.sqlite"])
        self.assertEqual(args.models_dir, "/home/ian/notthott-artifacts/models-71542")

    def test_vendor_three_served(self):
        status, headers, body = self.fetch("/vendor/three.module.min.js")
        self.assertEqual(status, 200)
        self.assertIn("javascript", headers.get("Content-Type") or "")
        self.assertGreater(len(body), 100_000)
        status, _, _ = self.fetch("/vendor/addons/loaders/GLTFLoader.js")
        self.assertEqual(status, 200)
        status, _, _ = self.fetch("/vendor/evil.js")
        self.assertEqual(status, 404)

    def test_item_viewer_section_and_nojs_table(self):
        status, _, body = self.fetch("/items/19019")
        self.assertEqual(status, 200)
        html = body.decode()
        self.assertIn('data-model-url="/model-files/148234.glb"', html)
        self.assertIn('aria-label="3D model, FileDataID 148234', html)
        self.assertIn("<td>148234</td>", html)
        self.assertIn("works without JavaScript", html)
        # No anchor to the GLB (no download affordance).
        self.assertNotIn('<a href="/model-files/148234.glb"', html)

    def test_item_control_empty_state(self):
        status, _, body = self.fetch("/items/733")
        self.assertEqual(status, 200)
        html = body.decode()
        self.assertIn("No model in this client build", html)
        self.assertIn("no-model-in-export", html)
        self.assertIn("install-wide check pending", html)
        self.assertIn('href="/models/coverage"', html)
        self.assertIn("0 ItemDisplayInfo rows", html)
        self.assertNotIn("data-model-url", html)

    def test_npc_control_empty_state(self):
        # HTTP /npcs/1 needs a world/oracle layer (503 without one, by
        # existing design); the honest state itself is in the section.
        conn = sqlite3.connect(self.db)
        try:
            html = server._model_section_html(conn, "npc", 1, "")
        finally:
            conn.close()
        self.assertIn("Not in this client build", html)
        self.assertIn("not-in-client-export", html)
        self.assertIn("0 Creature rows", html)
        self.assertIn('href="/models/coverage"', html)
        self.assertNotIn("data-model-url", html)

    def test_npc_viewer_section(self):
        conn = sqlite3.connect(self.db)
        try:
            html = server._model_section_html(conn, "npc", 2671, str(Path(self.tmp.name) / "models"))
        finally:
            conn.close()
        self.assertIn('data-model-url="/model-files/126061.glb"', html)
        self.assertIn("<td>126061</td>", html)

    def test_other_records_have_no_model_section(self):
        conn = sqlite3.connect(self.db)
        try:
            self.assertEqual(server._model_section_html(conn, "item", 25, ""), "")
            self.assertEqual(server._model_section_html(conn, "spell", 19019, ""), "")
        finally:
            conn.close()

    def test_coverage_page_live_counts(self):
        status, _, body = self.fetch("/models/coverage")
        self.assertEqual(status, 200)
        html = body.decode()
        self.assertIn("Model coverage", html)
        self.assertIn("build=1.60.1.71619 locale=enUS layer=base+hotfix", html)
        self.assertIn("install-wide check pending", html)
        self.assertIn("148234", html)
        self.assertIn("no-model-in-export", html)
        # Fixture counts are measured, not the pinned-export baseline.
        self.assertIn("Items reaching a display info (appearance chain)</td><td>1</td>", html)

    def test_coverage_page_baseline_three_states_and_labels(self):
        # Brief §7 criteria 1/3/4/5/6 on the synthetic fixture.
        status, _, body = self.fetch("/models/coverage")
        self.assertEqual(status, 200)
        html = body.decode()
        # Criterion 1: pin, provenance sha, base-layer note.
        self.assertIn(server._MODEL_SOURCE_SHA256, html)
        self.assertIn("base+hotfix layer (DBCache replay applied", html)
        # Baseline (fixture-measured): items 5 total / 1 with display /
        # 4 without / 1 resolving / 4 not; creatures 1 / 1 / 0 / 1 / 0.
        self.assertIn("With a display-info row (direct or appearance chain)</td><td>1</td><td>1</td>", html)
        self.assertIn("With no display-info row</td><td>4</td><td>0</td>", html)
        self.assertIn("Resolving a model FDID (union of paths)</td><td>1</td><td>1</td>", html)
        self.assertIn("Not resolving a model in this export</td><td>4</td><td>0</td>", html)
        self.assertIn("Distinct mesh FDIDs (nonzero)</td><td>1</td><td>1</td>", html)
        # Criterion 3: three states, distinct §3.6 wording, scope labels.
        self.assertIn("<code>exported</code>", html)
        self.assertIn("<code>no-model-in-export</code>", html)
        self.assertIn("<code>not-in-client-export</code>", html)
        self.assertIn("No model in this client build", html)
        self.assertIn("Not in this client build", html)
        self.assertGreaterEqual(html.count("unverified at install scope"), 6)
        self.assertIn("<code>exported</code></td><td>3</td>", html)
        # Criterion 4: PLAN.md §19 + ledger citation / no ledger row yet.
        self.assertIn("PLAN.md", html)
        self.assertIn("CLIENT-DISCOVERY-2.md", html)
        self.assertIn("no ledger row yet", html)
        # The install-scope verdict is never claimed on this page.
        self.assertNotIn("no-model-in-" + "client", html)
        # Criterion 5: no world-layer text values (fixture names stay off).
        self.assertNotIn("Synthetic", html)
        # Criterion 6: no asset bytes or model-file links in the page.
        self.assertNotIn(b"glTF-synthetic", body)
        self.assertNotIn("/model-files/", html)

    def test_coverage_density_s1_one_disclosure(self):
        # PAGE-DENSITY-BRIEF §3 S1 / §8 ruling 6: manifest table, measure
        # queries and the build-pin/§19 citations sit behind ONE closed
        # disclosure after the visible content; nothing is deleted and
        # the three-state legend stays in the reading path as export
        # states, not client verdicts.
        status, _, body = self.fetch("/models/coverage")
        self.assertEqual(status, 200)
        html = body.decode()
        self.assertEqual(html.count("<details>"), 1)
        self.assertEqual(html.count("</details>"), 1)
        details_at = html.index("<details>")
        summary_line = html[details_at:html.index("</summary>")]
        # The summary names what it discloses (queries + citations).
        self.assertIn("Where these numbers come from", summary_line)
        self.assertIn("measure queries", summary_line)
        self.assertIn("PLAN.md §19 citations", summary_line)
        visible, hidden = html[:details_at], html[details_at:]
        # Legend (brief wording, live negative-control counts) is visible.
        self.assertIn("These are export states, not client verdicts:", visible)
        self.assertIn(
            "<code>exported</code> — the export has a model row for this FileDataID.",
            visible,
        )
        self.assertIn(
            "the record is in the export, but this build carries no model row "
            "for it (item 733:",
            visible,
        )
        self.assertIn(
            "this export carries no row for the record at all (NPC 1:",
            visible,
        )
        # Brief's never-claim: legend must not become a client verdict.
        self.assertNotIn("the client cannot render", visible)
        # One-line manifest summary, above the disclosure.
        self.assertIn(
            "models, one row each, all <code>exported</code>; "
            "full manifest, measure queries and citations below.",
            visible,
        )
        # Baseline / three-states table / status counts stay visible.
        self.assertIn("Measured baseline", visible)
        self.assertIn("Manifest status counts", visible)
        # Moved verbatim into the disclosure: manifest rows, negative
        # controls, queries, build pin + §19 caveat. DOM content intact.
        for fdid in ("148234", "126061", "113750"):
            self.assertIn(f"<td>{fdid}</td>", hidden)
            self.assertNotIn(f"<td>{fdid}</td>", visible)
        self.assertIn("Negative controls (live counts): item 733 is", hidden)
        self.assertIn("Measure-first queries", hidden)
        self.assertIn("select &#x27;Item&#x27;, count(*) from Item", hidden)
        self.assertIn("Build pin:", hidden)
        self.assertIn("CLIENT-DISCOVERY-2.md", hidden)
        self.assertIn("no ledger row yet", hidden)
        self.assertNotIn("Measure-first queries", visible)
        self.assertNotIn("Build pin:", visible)

    def test_manifest_status_counts_are_live(self):
        root = Path(self.tmp.name) / "status-models"
        root.mkdir(exist_ok=True)
        rows = {
            "1": {"fdid": 1, "status": "exported"},
            "2": {"fdid": 2, "status": "no-model-in-export"},
            "3": {"fdid": 3, "status": "not-in-client-export"},
            "4": {"fdid": 4, "status": "export-failed"},
            "5": {"fdid": 5},
            "6": {"fdid": 6, "status": "something-else"},
        }
        (root / "manifest.json").write_text(json.dumps({"models": rows}), encoding="utf-8")
        counts = server._model_manifest_status_counts(str(root))
        self.assertEqual(counts["exported"], 1)
        self.assertEqual(counts["no-model-in-export"], 1)
        self.assertEqual(counts["not-in-client-export"], 1)
        self.assertEqual(counts["export-failed"], 1)
        self.assertEqual(counts["unstatused"], 1)
        self.assertEqual(counts["other"], 1)

    def test_measure_script_matches_coverage_page(self):
        # Brief §7 criterion 2: the measure-first script's output must
        # match the page's live counts or this test fails.
        script = Path(__file__).resolve().parents[1] / "scripts" / "measure_model_coverage.py"
        proc = subprocess.run(
            [sys.executable, str(script), self.db],
            capture_output=True, text=True, timeout=60, check=True,
        )
        measured = {}
        for line in proc.stdout.splitlines():
            label, _, values = line.partition(": ")
            measured[label] = values
        conn = sqlite3.connect(self.db)
        try:
            counts = server._model_counts(conn)
        finally:
            conn.close()
        self.assertEqual(measured["Item rows"], f"{counts['items_total']:,}".replace(",", ""))
        self.assertEqual(
            measured["Items with a display-info row (direct or appearance chain, Item rows)"],
            str(counts["items_with_display"]))
        self.assertEqual(
            measured["Items resolving a model FDID (union of paths) / distinct FDIDs"],
            f"{counts['items_resolving_union']} / {counts['item_fdids_union']}")
        self.assertEqual(measured["Items with no display-info row"], str(counts["items_no_display"]))
        self.assertEqual(
            measured["Items not resolving a model in this export"],
            str(counts["items_not_resolving"]))
        self.assertEqual(
            measured["Creatures not resolving a model in this export"],
            str(counts["creatures_not_resolving"]))
        # And the same numbers appear on the page.
        _, _, body = self.fetch("/models/coverage")
        html = body.decode()
        self.assertIn(
            f"Not resolving a model in this export</td><td>{counts['items_not_resolving']}</td>",
            html)


if __name__ == "__main__":
    unittest.main()
