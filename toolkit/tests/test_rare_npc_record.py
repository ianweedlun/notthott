"""Rare Slice 3 (RARE-LAYER-BRIEF §6): positive-only rare badge +
details row on /npcs/{id}, source-labelled, no negative badges.

Synthetic IDs and labels only — no world-layer text values (§8.2),
no real commit pin. Fixtures: a miniature oracle sqlite (schema from
notthott.oracle) served via --oracle, plus the synthetic world
fallback (no annotation columns -> honest ``unknown``).
"""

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
from test_quest_slice import make_world_db  # noqa: E402
from notthott.oracle import _SCHEMA as ORACLE_SCHEMA  # noqa: E402
from notthott.server import make_server  # noqa: E402

GENERATED_AT = "2026-12-22T21:13:46.943492+00:00"
CLIENT_BUILD = "1.60.1.71542"
DRIFT_BUILD = "1.60.1.99999"
SYNTH_COMMIT = "abc12345deadbeefcafe"
SYNTH_SHORT = SYNTH_COMMIT[:8]
SRC = "community:foreverdb"
Q = "world:questie"
P = "world:polestar"


def make_client_db(path: str) -> None:
    make_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.execute(
            "CREATE TABLE AreaTable (ID INTEGER PRIMARY KEY, ZoneName TEXT, AreaName_lang TEXT)")
        conn.execute("INSERT INTO AreaTable VALUES (1, 'x', 'Synth Vale')")
        conn.execute(
            "CREATE TABLE Creature (ID INTEGER PRIMARY KEY, Name_lang TEXT)")
        conn.executemany(
            "INSERT INTO Creature VALUES (?, ?)",
            [(401, "Synth Listed NPC"), (402, "Synth Unlisted NPC"),
             (403, "Synth Drift NPC"), (404, "Synth Unknown NPC")],
        )
        conn.execute(
            "CREATE TABLE GameObjects (ID INTEGER PRIMARY KEY, Name_lang TEXT)")
        conn.execute("INSERT INTO GameObjects VALUES (55, 'Synth Object')")
        conn.commit()
    finally:
        conn.close()


def _npc_row(nid, name, rare_status, rare_src, rare_build):
    # oracle npcs columns (17): see notthott.oracle._SCHEMA
    return (nid, name, Q, 10, 12, Q, 1, Q, None, None,
            json.dumps([{"map": 1, "x": 1.0, "y": 2.0, "z": None}]),
            1, Q, rare_status, rare_src, rare_build, json.dumps([Q, P]))


def make_oracle_db(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(ORACLE_SCHEMA)
        meta = {
            "rules_version": "1",
            "generated_at": GENERATED_AT,
            "layers_json": json.dumps({k: "present" for k in ("client", Q, P)}),
            "inputs_json": json.dumps(
                {"client": {"build": CLIENT_BUILD}, "questie": {"build": "1.60.1.69893"}}),
            "rare_source": SRC,
            "rare_source_commit": SYNTH_COMMIT,
            "rare_target_build": CLIENT_BUILD,
            "rare_listed_in_oracle": "1",
            "rare_status_counts_json": json.dumps({"listed": 1, "not_listed": 3}),
        }
        conn.executemany("INSERT INTO oracle_meta VALUES (?, ?)", meta.items())
        conn.executemany(
            "INSERT INTO npcs VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
            [
                _npc_row(401, "Synth Listed NPC", "listed", SRC, CLIENT_BUILD),
                _npc_row(402, "Synth Unlisted NPC", "not_listed", SRC, CLIENT_BUILD),
                _npc_row(403, "Synth Drift NPC", "listed", SRC, DRIFT_BUILD),
                _npc_row(404, "Synth Unknown NPC", "unknown", None, None),
            ],
        )
        conn.executemany(
            "INSERT INTO objects VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)",
            [(55, "Synth Object", P, 2, P, None, None, "[]", Q,
              "[]", 0, Q, json.dumps([P, Q]))],
        )
        conn.commit()
    finally:
        conn.close()


class RareNpcRecordTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        root = Path(self.tmp.name)
        self.db = str(root / "export.sqlite")
        make_client_db(self.db)
        self.oracle = str(root / "oracle.sqlite")
        make_oracle_db(self.oracle)
        self.world = str(root / "world.sqlite")
        make_world_db(self.world)
        self.audit = str(root / "corrections.jsonl")
        self.log = str(root / "access.jsonl")
        self._servers: list = []
        self.port = self._start(oracle_db=self.oracle)

    def tearDown(self):
        for httpd in self._servers:
            httpd.shutdown()
            httpd.server_close()
        self.tmp.cleanup()

    def _start(self, **kw):
        httpd = make_server(self.db, self.audit, "127.0.0.1", 0,
                            log_path=self.log, **kw)
        threading.Thread(target=httpd.serve_forever, daemon=True).start()
        self._servers.append(httpd)
        return httpd.server_address[1]

    def _get(self, path, port=None):
        port = self.port if port is None else port
        try:
            with urllib.request.urlopen(
                    f"http://127.0.0.1:{port}{path}", timeout=5) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            return exc.code, exc.read().decode()

    def _get_json(self, path, port=None):
        status, body = self._get(path, port)
        return status, json.loads(body) if body else None

    # -- listed: chip + source line + details row, API parity (§6 AC1/4)
    def test_listed_api_fields_and_provenance(self):
        status, data = self._get_json("/api/v1/npcs/401")
        self.assertEqual(status, 200)
        f, prov = data["fields"], data["provenance"]
        self.assertEqual(f["rare_status"], "listed")
        self.assertEqual(f["rare_src"], SRC)
        self.assertEqual(f["rare_build"], CLIENT_BUILD)
        self.assertEqual(f["rare_commit"], SYNTH_COMMIT)
        self.assertIn(SYNTH_COMMIT, f["rare_evidence"])
        self.assertEqual(prov["rare_status"]["layer"], SRC)
        self.assertEqual(prov["rare_status"]["build"], CLIENT_BUILD)
        self.assertEqual(prov["rare_status"]["status"], "available")
        self.assertNotIn("rare_build_drift", data["gaps"])
        self.assertNotIn("rare_status_unavailable", data["gaps"])

    def test_listed_page_chip_source_line_and_row(self):
        status, body = self._get("/npcs/401")
        self.assertEqual(status, 200)
        self.assertIn('<span class="badge info annot-chip"', body)
        self.assertIn(">Rare</span>", body)
        self.assertIn(
            f"ForeverDB rarenpc, commit {SYNTH_SHORT} (annotation, not client data)",
            body)
        self.assertIn(
            f"listed — ForeverDB rarenpc ({SYNTH_SHORT}), annotation, not client data",
            body)
        self.assertIn(f"source {SRC}", body)
        self.assertIn(f"build {CLIENT_BUILD}", body)
        # Screen-reader / keyboard label carries the full pin (§6 AC5).
        self.assertIn(f"commit {SYNTH_COMMIT}", body)
        self.assertIn("annotation, not client data", body)

    # -- not_listed: no chip, no reading-path row, drawer caveat only
    def test_not_listed_no_chip_no_negative_claim(self):
        status, data = self._get_json("/api/v1/npcs/402")
        self.assertEqual(status, 200)
        self.assertEqual(data["fields"]["rare_status"], "not_listed")
        self.assertEqual(data["fields"]["rare_src"], SRC)
        self.assertEqual(data["fields"]["rare_build"], CLIENT_BUILD)
        self.assertIn("absence is not a non-rare verdict",
                      data["provenance"]["rare_status"]["caveat"])

        status, body = self._get("/npcs/402")
        self.assertEqual(status, 200)
        self.assertNotIn("annot-chip", body)
        self.assertNotIn('<span class="fl">Rare status</span>', body)
        self.assertNotIn("not rare</span>", body)
        self.assertNotIn(">Not rare<", body)
        # The only absence copy is the drawer caveat (§6 AC3).
        self.assertIn("not listed in the ForeverDB 414", body)
        self.assertIn("absence is not a non-rare verdict", body)

    # -- drift: stale annotation never renders a badge (§6 AC4)
    def test_drift_is_unknown_with_unavailable_row(self):
        status, data = self._get_json("/api/v1/npcs/403")
        self.assertEqual(status, 200)
        self.assertEqual(data["fields"]["rare_status"], "unknown")
        self.assertEqual(data["fields"]["rare_build"], DRIFT_BUILD)
        self.assertIsNone(data["fields"]["rare_evidence"])
        self.assertEqual(
            data["provenance"]["rare_status"]["reason_code"], "rare_build_drift")

        status, body = self._get("/npcs/403")
        self.assertEqual(status, 200)
        self.assertNotIn("annot-chip", body)
        self.assertIn("rare status unavailable (source build/commit mismatch)", body)

    # -- unknown: honest unavailable row, no chip (§8.7)
    def test_unknown_is_unavailable_not_zero(self):
        status, data = self._get_json("/api/v1/npcs/404")
        self.assertEqual(status, 200)
        self.assertEqual(data["fields"]["rare_status"], "unknown")
        self.assertIsNone(data["fields"]["rare_src"])
        self.assertIsNone(data["fields"]["rare_build"])
        self.assertEqual(data["provenance"]["rare_status"]["status"], "not_available")

        status, body = self._get("/npcs/404")
        self.assertEqual(status, 200)
        self.assertNotIn("annot-chip", body)
        self.assertIn(
            "rare status unavailable — annotation layer not built for this build",
            body)

    # -- objects are out of scope: no rare fields at all
    def test_object_record_has_no_rare_fields(self):
        status, data = self._get_json("/api/v1/objects/55")
        self.assertEqual(status, 200)
        self.assertNotIn("rare_status", data["fields"])
        status, body = self._get("/objects/55")
        self.assertEqual(status, 200)
        self.assertNotIn("annot-chip", body)
        self.assertNotIn("Rare status", body)

    # -- world fallback (no annotation columns): honest unknown, no chip
    def test_world_fallback_unknown_no_chip(self):
        port = self._start(world_db=self.world)
        status, data = self._get_json("/api/v1/npcs/111", port)
        self.assertEqual(status, 200)
        self.assertEqual(data["fields"]["rare_status"], "unknown")
        self.assertIsNone(data["fields"]["rare_src"])
        status, body = self._get("/npcs/111", port)
        self.assertEqual(status, 200)
        self.assertNotIn("annot-chip", body)
        self.assertIn("rare status unavailable", body)


if __name__ == "__main__":
    unittest.main()
