"""Coverage dashboard tests: /coverage + /api/v1/coverage (synthetic fixtures)."""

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
from notthott import coverage, manifest, schema  # noqa: E402
from notthott.server import make_server  # noqa: E402

# MEDIA-NA-DISPOSITION-BRIEF §2/§3: the 6 still-held
# cells and their planned slice ids (spell.media_icon left when D1-1
# shipped; item_set.media_icon left when D1-2 shipped); §4: the 23 by-design cells.
D1_HELD_SLICES = {
    "spell.media_map": "D1-3",
    "npc.media_icon": "D1-4",
    "dungeon.media_map": "D1-5",
    "quest.media_map": "D1-6",
    "item.media_map": "D1-7",
    "object.media_model": "D1-8",
}
D2_BY_DESIGN = {
    "spell.media_model",
    "quest.media_icon", "quest.media_model", "quest.media_tooltip",
    "npc.media_tooltip",
    "object.media_icon", "object.media_tooltip",
    "zone.media_icon", "zone.media_model", "zone.media_tooltip",
    "dungeon.media_model", "dungeon.media_tooltip",
    "item_set.media_map", "item_set.media_model", "item_set.media_tooltip",
    "faction.media_icon", "faction.media_map", "faction.media_model",
    "faction.media_tooltip",
    "reputation.media_icon", "reputation.media_map",
    "reputation.media_model", "reputation.media_tooltip",
}


def make_world_db(path: str) -> None:
    conn = sqlite3.connect(path)
    conn.executescript(
        """
        CREATE TABLE import_meta(key TEXT, value TEXT);
        CREATE TABLE quests(id INTEGER, title TEXT);
        CREATE TABLE npcs(id INTEGER, name TEXT, spawns TEXT, spawn_count INTEGER);
        CREATE TABLE objects(id INTEGER, name TEXT, spawns TEXT, spawn_count INTEGER);
        """
    )
    conn.execute("INSERT INTO quests VALUES (5, 'Fixture Quest')")
    conn.execute("INSERT INTO npcs VALUES (7, 'Fixture NPC', '[1]', 1)")
    conn.execute("INSERT INTO objects VALUES (9, 'Fixture Object', NULL, 0)")
    conn.commit()
    conn.close()


class CoverageServer:
    def __init__(self, root: Path, **kwargs):
        self.db = str(root / "fixture.sqlite")
        make_db(self.db)
        self.server = make_server(
            self.db, str(root / "audit.jsonl"), "127.0.0.1", 0, **kwargs)
        self.port = self.server.server_address[1]
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    def fetch(self, path: str):
        req = urllib.request.Request(f"http://127.0.0.1:{self.port}{path}")
        try:
            with urllib.request.urlopen(req, timeout=10) as resp:
                return resp.status, resp.read()
        except urllib.error.HTTPError as exc:
            return exc.code, exc.read()

    def close(self):
        self.server.shutdown()


class CoverageDashboardTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.servers = []

    def tearDown(self):
        for srv in self.servers:
            srv.close()
        self.tmp.cleanup()

    def start(self, **kwargs):
        srv = CoverageServer(self.root, **kwargs)
        self.servers.append(srv)
        return srv

    def test_api_matrix_counts_and_honest_missing(self):
        srv = self.start()
        status, body = srv.fetch("/api/v1/coverage")
        self.assertEqual(status, 200)
        data = json.loads(body)
        self.assertEqual(set(data["matrix"]), set(coverage.KINDS))
        for kind in coverage.KINDS:
            self.assertEqual(set(data["matrix"][kind]), set(coverage.SURFACES))
        self.assertEqual(data["counts"]["item"], 3)
        self.assertEqual(data["counts"]["spell"], 3)
        # No world layer wired: quest count is unknown (None), not zero.
        self.assertIsNone(data["counts"]["quest"])
        self.assertEqual(data["matrix"]["quest"]["browse"]["status"], "missing")
        self.assertIn("unavailable", data["matrix"]["quest"]["browse"]["reason"])
        # Items without an icons sidecar: icon facet honestly missing.
        self.assertEqual(data["matrix"]["item"]["media_icon"]["status"], "missing")
        self.assertIn("sidecar", data["matrix"]["item"]["media_icon"]["reason"])
        self.assertEqual(data["matrix"]["item"]["media_map"]["status"], "n-a")
        self.assertEqual(data["matrix"]["spell"]["media_tooltip"]["status"], "ok")
        # Factions need the oracle layer.
        self.assertEqual(data["matrix"]["faction"]["browse"]["status"], "missing")
        self.assertEqual(data["matrix"]["reputation"]["record_api"]["status"], "missing")
        # Provenance + definitions ride along.
        self.assertEqual(data["build"]["version"], "1.60.1.71542")
        self.assertTrue(data["retrieved_at"])
        self.assertEqual(set(data["definitions"]), set(coverage.SURFACES))
        # Counts only: fixture record names never appear in the payload.
        self.assertNotIn("Worn Shortsword", body.decode())
        self.assertNotIn("Test Sword", body.decode())

    def test_gaps_block_matches_manifest_with_definitions(self):
        srv = self.start()
        _status, body = srv.fetch("/api/v1/coverage")
        data = json.loads(body)
        conn = schema.connect(srv.db)
        try:
            expected = manifest.build_manifest(conn)["gaps"]
        finally:
            conn.close()
        self.assertEqual(data["gaps"]["counts"], expected)
        self.assertEqual(
            set(data["gaps"]["counter_definitions"]),
            {"total", "open", "tool_limitation", "accepted"})
        for text in data["gaps"]["counter_definitions"].values():
            self.assertTrue(text.strip())
        self.assertEqual(len(data["gaps"]["entries"]), expected["total"])
        # Brief §5 / ruled D6: the registry gains dungeon_icon_absent.
        self.assertEqual(data["gaps"]["counts"]["total"], 14)
        self.assertEqual(data["gaps"]["counts"]["open"], 7)
        ids = {g["id"] for g in data["gaps"]["entries"]}
        self.assertIn("dungeon_icon_absent", ids)

    def test_four_state_dispositions_and_split_lists(self):
        srv = self.start()
        _status, body = srv.fetch("/api/v1/coverage")
        data = json.loads(body)
        for kind in coverage.KINDS:
            for surface in coverage.SURFACES:
                cell = data["matrix"][kind][surface]
                self.assertIn("disposition", cell)
                self.assertIn(cell["status"], {"ok", "missing", "n-a"})
                if cell["status"] == "ok":
                    self.assertIsNone(cell["disposition"])
                elif cell["status"] == "missing":
                    self.assertEqual(cell["disposition"], "data_absent")
        self.assertEqual(set(data["n_a_held"]), set(D1_HELD_SLICES))
        self.assertEqual(set(data["n_a_by_design"]), D2_BY_DESIGN)
        self.assertEqual(len(data["n_a_held"]), 6)
        self.assertEqual(len(data["n_a_by_design"]), 23)
        # The three split lists partition every non-ok cell exactly once.
        non_ok = {f"{k}.{s}" for k in coverage.KINDS
                  for s in coverage.SURFACES
                  if data["matrix"][k][s]["status"] != "ok"}
        buckets = (set(data["missing"]) | set(data["n_a_held"])
                   | set(data["n_a_by_design"]))
        self.assertEqual(buckets, non_ok)
        self.assertEqual(len(data["missing"]) + 6 + 23, len(non_ok))
        for ref, slice_id in D1_HELD_SLICES.items():
            k, s = ref.split(".")
            cell = data["matrix"][k][s]
            self.assertEqual(cell["status"], "n-a")
            self.assertEqual(cell["disposition"], "held_pending_slice")
            self.assertEqual(cell["slice"], slice_id)
            self.assertIn(slice_id, cell["reason"])
        for ref in D2_BY_DESIGN:
            k, s = ref.split(".")
            cell = data["matrix"][k][s]
            self.assertEqual(cell["status"], "n-a")
            self.assertEqual(cell["disposition"], "by_design")
            self.assertTrue(cell["reason"].startswith("by design: "))
        # The one genuinely-missing media cell carries its gap id.
        dcell = data["matrix"]["dungeon"]["media_icon"]
        self.assertEqual(dcell["status"], "missing")
        self.assertEqual(dcell["disposition"], "data_absent")
        self.assertIn("dungeon_icon_absent", dcell["reason"])
        self.assertIn("dungeon.media_icon", data["missing"])

    def test_page_renders_three_tables_legend_and_four_state_labels(self):
        srv = self.start()
        _status, api_body = srv.fetch("/api/v1/coverage")
        data = json.loads(api_body)
        status, page = srv.fetch("/coverage")
        self.assertEqual(status, 200)
        html = page.decode()
        self.assertIn("Missing (data absent / gaps)", html)
        self.assertIn("Held — not yet surfaced (planned slices)", html)
        self.assertIn("N/A by design (no work planned)", html)
        self.assertNotIn("Missing and n-a cells", html)
        for cls in ("cov-ok", "cov-missing", "cov-held", "cov-na-design"):
            self.assertIn(f'class="{cls}"', html)
        self.assertIn("n/a · held", html)
        self.assertIn("n/a · by design", html)
        ok_count = sum(1 for k in coverage.KINDS for s in coverage.SURFACES
                       if data["matrix"][k][s]["status"] == "ok")
        self.assertIn(f"ok {ok_count}", html)
        self.assertIn("n/a by design 23", html)
        self.assertIn("n/a held 6", html)
        self.assertIn(f"missing {len(data['missing'])}", html)
        self.assertIn("dungeon.media_icon", html)
        self.assertIn("dungeon_icon_absent", html)
        for slice_id in D1_HELD_SLICES.values():
            self.assertIn(slice_id, html)
        # Rewritten definitions (brief §4.5): scope moved into wording.
        self.assertIn("Dungeon has an icon slot that is 0-populated", html)
        self.assertIn("Hover/embeddable tooltips are a separate surface", html)
        self.assertIn("By design for quest/object/zone/faction/reputation", html)

    def test_page_agrees_with_api(self):
        srv = self.start()
        _status, api_body = srv.fetch("/api/v1/coverage")
        data = json.loads(api_body)
        status, page = srv.fetch("/coverage")
        self.assertEqual(status, 200)
        html = page.decode()
        self.assertIn("Kind × surface", html)
        self.assertIn("Manifest gaps", html)
        self.assertIn("Build <code>1.60.1.71542</code>", html)
        self.assertIn("retrieved <code>", html)
        for name in ("total", "open", "tool_limitation", "accepted"):
            self.assertIn(name, html)
        for cell_ref in data["missing"]:
            self.assertIn(cell_ref, html)
        self.assertIn("white-space: nowrap; overflow-wrap: normal;", html)
        self.assertNotIn("Worn Shortsword", html)

    def test_icons_sidecar_flips_media_icon_ok(self):
        srv = self.start(icons_dir=str(self.root / "icons"))
        _status, body = srv.fetch("/api/v1/coverage")
        data = json.loads(body)
        self.assertEqual(data["matrix"]["item"]["media_icon"]["status"], "ok")
        self.assertEqual(data["layers"]["icons_sidecar"], "available")

    def test_spell_media_icon_ok_after_d1_1(self):
        # D1-1: spell.media_icon is in scope; ok only with SpellMisc icon
        # data *and* a configured sidecar, with the brief's measured wording.
        conn = sqlite3.connect(str(self.root / "fixture.sqlite"))
        conn.execute(
            "CREATE TABLE SpellMisc(ID INTEGER, DifficultyID INTEGER, "
            "SpellIconFileDataID INTEGER, SpellID INTEGER)"
        )
        conn.executemany(
            "INSERT INTO SpellMisc(DifficultyID, SpellIconFileDataID, SpellID) "
            "VALUES (0, ?, ?)",
            [(100, 1), (100, 1), (200, 2), (0, 3)],
        )
        conn.commit()
        conn.close()
        srv = self.start(icons_dir=str(self.root / "icons"))
        _status, body = srv.fetch("/api/v1/coverage")
        data = json.loads(body)
        cell = data["matrix"]["spell"]["media_icon"]
        self.assertEqual(cell["status"], "ok")
        self.assertIsNone(cell["disposition"])
        self.assertIsNone(cell["slice"])
        self.assertEqual(
            cell["evidence"],
            "2 SpellMisc rows with SpellIconFileDataID > 0; "
            "icons sidecar configured",
        )
        self.assertNotIn("spell.media_icon", data["n_a_held"])

    def test_spell_media_icon_missing_without_sidecar(self):
        conn = sqlite3.connect(str(self.root / "fixture.sqlite"))
        conn.execute(
            "CREATE TABLE SpellMisc(ID INTEGER, DifficultyID INTEGER, "
            "SpellIconFileDataID INTEGER, SpellID INTEGER)"
        )
        conn.execute(
            "INSERT INTO SpellMisc(DifficultyID, SpellIconFileDataID, SpellID) "
            "VALUES (0, 100, 1)"
        )
        conn.commit()
        conn.close()
        srv = self.start()
        _status, body = srv.fetch("/api/v1/coverage")
        cell = json.loads(body)["matrix"]["spell"]["media_icon"]
        self.assertEqual(cell["status"], "missing")
        self.assertIn("sidecar", cell["reason"])
        self.assertEqual(
            cell["evidence"], "1 SpellMisc rows with SpellIconFileDataID > 0"
        )

    def test_spell_media_icon_missing_without_spellmisc(self):
        srv = self.start(icons_dir=str(self.root / "icons"))
        _status, body = srv.fetch("/api/v1/coverage")
        cell = json.loads(body)["matrix"]["spell"]["media_icon"]
        self.assertEqual(cell["status"], "missing")
        self.assertEqual(cell["reason"], "no spell row with SpellIconFileDataID > 0")

    def test_item_set_media_icon_ok_after_d1_2(self):
        conn = sqlite3.connect(str(self.root / "fixture.sqlite"))
        slot_cols = ", ".join(f"ItemID_{i} INTEGER" for i in range(17))
        conn.execute(
            "CREATE TABLE ItemSet(ID INTEGER, Name_lang TEXT, SetFlags INTEGER, "
            f"RequiredSkill INTEGER, RequiredSkillRank INTEGER, {slot_cols})"
        )
        zeros = [0] * 16
        conn.execute(
            f"INSERT INTO ItemSet VALUES (?,?,?,?,?,{', '.join('?' * 17)})",
            (1, "Set With Icon", 0, 0, 0, 25, *zeros),
        )
        conn.execute(
            f"INSERT INTO ItemSet VALUES (?,?,?,?,?,{', '.join('?' * 17)})",
            (2, "Set Without Icon", 0, 0, 0, 0, *zeros),
        )
        conn.commit()
        conn.close()
        srv = self.start(icons_dir=str(self.root / "icons"))
        _status, body = srv.fetch("/api/v1/coverage")
        data = json.loads(body)
        cell = data["matrix"]["item_set"]["media_icon"]
        self.assertEqual(cell["status"], "ok")
        self.assertIsNone(cell["disposition"])
        self.assertIsNone(cell["slice"])
        self.assertEqual(
            cell["evidence"],
            "1/2 sets have a member-item icon; sidecar holds all chosen FDIDs",
        )
        self.assertNotIn("item_set.media_icon", data["n_a_held"])

    def test_item_set_media_icon_missing_without_sidecar(self):
        conn = sqlite3.connect(str(self.root / "fixture.sqlite"))
        slot_cols = ", ".join(f"ItemID_{i} INTEGER" for i in range(17))
        conn.execute(
            "CREATE TABLE ItemSet(ID INTEGER, Name_lang TEXT, SetFlags INTEGER, "
            f"RequiredSkill INTEGER, RequiredSkillRank INTEGER, {slot_cols})"
        )
        zeros = [0] * 16
        conn.execute(
            f"INSERT INTO ItemSet VALUES (?,?,?,?,?,{', '.join('?' * 17)})",
            (1, "Set With Icon", 0, 0, 0, 25, *zeros),
        )
        conn.commit()
        conn.close()
        srv = self.start()
        _status, body = srv.fetch("/api/v1/coverage")
        cell = json.loads(body)["matrix"]["item_set"]["media_icon"]
        self.assertEqual(cell["status"], "missing")
        self.assertIn("sidecar", cell["reason"])
        self.assertEqual(cell["evidence"], "1/1 sets have a member-item icon")

    def test_world_layer_flips_quest_and_map_cells(self):
        world = str(self.root / "world.sqlite")
        make_world_db(world)
        srv = self.start(world_db=world)
        _status, body = srv.fetch("/api/v1/coverage")
        data = json.loads(body)
        self.assertEqual(data["counts"]["quest"], 1)
        self.assertEqual(data["matrix"]["quest"]["record"]["status"], "ok")
        self.assertEqual(data["matrix"]["npc"]["media_map"]["status"], "ok")
        # Object rows exist but none carry spawns: honest missing, not n-a.
        self.assertEqual(data["matrix"]["object"]["media_map"]["status"], "missing")
        self.assertNotIn("Fixture", body.decode())


if __name__ == "__main__":
    unittest.main()
