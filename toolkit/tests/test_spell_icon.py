"""Spell record icon (MEDIA-NA-DISPOSITION-BRIEF §3 D1-1).

`SpellMisc.SpellIconFileDataID` surfaced on `/api/v1/spells/{id}` as
`fields.icon_id` (with per-row provenance naming the client layer) and in
the `/spells/{id}` hero as an item-style icon tile from the `/icons/`
sidecar. A zero FDID or a sidecar-absent PNG renders the deliberate "?"
placeholder and never an empty-src `<img>`; the tile is server-rendered and
JS-off safe.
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

from notthott import schema  # noqa: E402
from notthott.server import make_server  # noqa: E402


def add_spell_misc(db: str, rows: list[tuple[int, int, int]]) -> None:
    """rows: (SpellID, DifficultyID, SpellIconFileDataID)."""
    conn = sqlite3.connect(db)
    conn.execute(
        "CREATE TABLE IF NOT EXISTS SpellMisc(ID INTEGER PRIMARY KEY, "
        "DifficultyID INTEGER, SpellIconFileDataID INTEGER, SpellID INTEGER)"
    )
    conn.executemany(
        "INSERT INTO SpellMisc(DifficultyID, SpellIconFileDataID, SpellID) "
        "VALUES (?, ?, ?)",
        [(diff, icon, sid) for sid, diff, icon in rows],
    )
    conn.commit()
    conn.close()


def add_png(icons_dir: Path, fdid: int) -> None:
    icons_dir.mkdir(parents=True, exist_ok=True)
    (icons_dir / f"{fdid}.png").write_bytes(b"\x89PNG\r\n\x1a\nfixture")


class SpellIconSchemaTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        # Spell 1 = nonzero icon (two DifficultyID rows, same FDID);
        # Spell 2 = stored 0 sentinel; Spell 3 = no SpellMisc row.
        add_spell_misc(
            self.db, [(1, 0, 4321), (1, 1, 4321), (2, 0, 0)]
        )
        self.conn = schema.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()

    def test_nonzero_icon_and_provenance(self):
        rec = schema.spell(self.conn, 1)
        self.assertEqual(rec["fields"]["icon_id"], 4321)
        p = rec["provenance"]["icon_id"]
        self.assertEqual(p["source"], "client:SpellMisc.SpellIconFileDataID")
        self.assertEqual(p["layer"], "client")
        self.assertEqual(p["status"], "available")
        self.assertEqual(p["build"], "1.60.1.71542")
        self.assertEqual(p["locale"], "enUS")

    def test_zero_icon_is_kept_as_zero_like_item(self):
        rec = schema.spell(self.conn, 2)
        self.assertEqual(rec["fields"]["icon_id"], 0)
        self.assertEqual(rec["provenance"]["icon_id"]["status"], "available")
        # Icon is ancillary; a zero icon does not make the record missing.
        self.assertNotIn("icon_id", rec["missing"])

    def test_absent_spellmisc_row_is_null(self):
        rec = schema.spell(self.conn, 3)
        self.assertIsNone(rec["fields"]["icon_id"])
        p = rec["provenance"]["icon_id"]
        self.assertEqual(p["source"], "client:SpellMisc.SpellIconFileDataID")
        self.assertEqual(p["status"], "not_available")

    def test_missing_spellmisc_table_is_null_not_error(self):
        db2 = str(Path(self.tmp.name) / "slim.sqlite")
        make_db(db2)
        conn2 = schema.connect(db2)
        try:
            rec = schema.spell(conn2, 1)
        finally:
            conn2.close()
        self.assertIsNone(rec["fields"]["icon_id"])
        self.assertEqual(rec["provenance"]["icon_id"]["status"], "not_available")


class SpellIconPageTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.db = str(self.root / "export.sqlite")
        make_db(self.db)
        add_spell_misc(self.db, [(1, 0, 4321), (2, 0, 0)])
        self.icons = self.root / "icons"
        add_png(self.icons, 4321)
        self.audit = str(self.root / "corrections.jsonl")
        self.log = str(self.root / "access.jsonl")
        self.httpd = make_server(
            self.db, self.audit, "127.0.0.1", 0,
            log_path=self.log, icons_dir=str(self.icons),
        )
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
            with urllib.request.urlopen(url, timeout=10) as resp:
                return resp.status, resp.read().decode("utf-8")
        except urllib.error.HTTPError as exc:
            body = exc.read().decode("utf-8")
            exc.close()
            return exc.code, body

    def test_api_matches_sql_for_normal_zero_and_absent(self):
        conn = schema.connect(self.db)
        try:
            expected_normal = conn.execute(
                "SELECT MAX(SpellIconFileDataID) FROM SpellMisc WHERE SpellID = 1"
            ).fetchone()[0]
            expected_zero = conn.execute(
                "SELECT MAX(SpellIconFileDataID) FROM SpellMisc WHERE SpellID = 2"
            ).fetchone()[0]
        finally:
            conn.close()
        status, body = self._get("/api/v1/spells/1")
        self.assertEqual(status, 200)
        data = json.loads(body)
        self.assertEqual(data["fields"]["icon_id"], expected_normal)
        self.assertEqual(
            data["provenance"]["icon_id"]["source"],
            "client:SpellMisc.SpellIconFileDataID",
        )
        status, body = self._get("/api/v1/spells/2")
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body)["fields"]["icon_id"], expected_zero)
        status, body = self._get("/api/v1/spells/3")
        self.assertEqual(status, 200)
        self.assertIsNone(json.loads(body)["fields"]["icon_id"])

    def test_hero_renders_icon_and_provenance_chip(self):
        status, body = self._get("/spells/1")
        self.assertEqual(status, 200)
        self.assertIn('src="/icons/4321.png"', body)
        self.assertIn('data-icon-state="image"', body)
        self.assertIn(
            'title="client:SpellMisc.SpellIconFileDataID · '
            'build 1.60.1.71542 · enUS · dbcache applied"',
            body,
        )
        self.assertIn(">client:SpellMisc.SpellIconFileDataID</span>", body)
        # Raw FDID stays in the provenance disclosure.
        self.assertIn("icon_id", body)

    def test_zero_icon_renders_placeholder_not_empty_img(self):
        status, body = self._get("/spells/2")
        self.assertEqual(status, 200)
        self.assertIn('data-icon-state="placeholder"', body)
        self.assertIn('<span class="noicon">?</span>', body)
        self.assertNotIn('<img src=""', body)
        self.assertNotIn("/icons/4321.png", body)
        # No provenance chip on a zero-icon tile (per-row provenance in the
        # disclosure still cites the client column with value 0).
        self.assertNotIn('class="src-chip icon-chip"', body)
        self.assertIn("client:SpellMisc.SpellIconFileDataID", body)

    def test_absent_spellmisc_row_renders_placeholder(self):
        status, body = self._get("/spells/3")
        self.assertEqual(status, 200)
        self.assertIn('data-icon-state="placeholder"', body)
        self.assertNotIn('<img src=""', body)

    def test_sidecar_absent_png_renders_placeholder(self):
        (self.icons / "4321.png").unlink()
        status, body = self._get("/spells/1")
        self.assertEqual(status, 200)
        self.assertIn('data-icon-state="placeholder"', body)
        self.assertNotIn('src="/icons/', body)
        self.assertNotIn("<img", body)
        # API still reports the client FDID; only the page degrades.
        _s, api_body = self._get("/api/v1/spells/1")
        self.assertEqual(json.loads(api_body)["fields"]["icon_id"], 4321)

    def test_item_path_unchanged(self):
        status, body = self._get("/items/25")
        self.assertEqual(status, 200)
        self.assertIn('src="/icons/135274.png"', body)
        self.assertNotIn("client:SpellMisc.SpellIconFileDataID", body)
        self.assertNotIn('data-icon-state="placeholder"', body)

    def test_server_without_icons_dir_emits_no_icons_url(self):
        db2 = str(self.root / "noicons.sqlite")
        make_db(db2)
        add_spell_misc(db2, [(1, 0, 4321)])
        httpd = make_server(db2, self.audit, "127.0.0.1", 0, log_path=self.log)
        port = httpd.server_address[1]
        t = threading.Thread(target=httpd.serve_forever, daemon=True)
        t.start()
        try:
            with urllib.request.urlopen(
                f"http://127.0.0.1:{port}/spells/1", timeout=10
            ) as resp:
                body = resp.read().decode("utf-8")
        finally:
            httpd.shutdown()
            httpd.server_close()
            t.join(timeout=5)
        self.assertIn('data-icon-state="placeholder"', body)
        self.assertNotIn('src="/icons/', body)


if __name__ == "__main__":
    unittest.main()
