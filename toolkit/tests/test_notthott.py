import argparse
import io
import json
import sqlite3
import sys
import tempfile
import threading
import unittest
import unittest.mock
import urllib.error
import urllib.parse
import urllib.request
from contextlib import redirect_stdout
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from notthott import gaps, manifest, schema, server as server_mod
from notthott.cli import _build_parser, main
from notthott.server import make_server


def make_db(path: str) -> None:
    conn = sqlite3.connect(path)
    conn.executescript(
        """
        CREATE TABLE _meta(key TEXT, value TEXT);
        CREATE TABLE Item(ID INTEGER, ClassID INTEGER, SubclassID INTEGER, Material INTEGER,
                          InventoryType INTEGER, IconFileDataID INTEGER);
        CREATE TABLE ItemSparse(ID INTEGER, Display_lang TEXT, Description_lang TEXT,
                                ItemLevel INTEGER, RequiredLevel INTEGER,
                                OverallQualityID INTEGER, InventoryType INTEGER);
        CREATE TABLE Spell(ID INTEGER, NameSubtext_lang TEXT, Description_lang TEXT,
                           AuraDescription_lang TEXT);
        CREATE TABLE SpellName(ID INTEGER, Name_lang TEXT);
        CREATE TABLE _hotfixes(table_name TEXT, record_id INTEGER, push_id INTEGER,
                               status INTEGER, action TEXT);
        """
    )
    meta = {
        "build_key": "8974db196b2e67b4609f41ce1a88f552",
        "build_version": "1.60.1.71542",
        "dbcache_sha256": "abc123",
        "dbcache_status": "applied",
        "defs_generated_at": "2026-11-21T15:04:31Z",
        "defs_origin": "embedded",
        "defs_sha256": "def456",
        "defs_wowdbdefs_commit": "3a7954cfb8ee4f1132c83cd1859753294ee8964b",
        "exported_at": "2026-12-21T23:15:02Z",
        "locale": "enUS",
        "product": "wowf",
        "schema_version": "2",
        "source": "local",
        "tables_failed": "0",
        "tables_ok": "1161",
        "tool_version": "v0.2.0",
    }
    conn.executemany("INSERT INTO _meta(key, value) VALUES (?, ?)", sorted(meta.items()))
    conn.executemany(
        "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) VALUES (?,?,?,?,?,?)",
        [
            (25, 2, 7, 1, 21, 135274),
            (17, 4, 4, 0, 0, 0),
            (18, 2, 7, 1, 21, 135274),
        ],
    )
    conn.executemany(
        "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, "
        "OverallQualityID, InventoryType) VALUES (?,?,?,?,?,?,?)",
        [
            (25, "Worn Shortsword", "", 2, 1, 1, 21),
            (18, "Test Sword", "A test sword.", 5, 5, 2, 21),
        ],
    )
    conn.executemany(
        "INSERT INTO Spell(ID, NameSubtext_lang, Description_lang, AuraDescription_lang) VALUES (?,?,?,?)",
        [
            (1, "", "", ""),
            (2, "Sub", "Desc", "Aura"),
            (3, None, None, None),
        ],
    )
    conn.executemany("INSERT INTO SpellName(ID, Name_lang) VALUES (?,?)", [(1, "Word of Recall (OLD)"), (2, "Spark"), (3, "Test Null")])
    conn.executemany(
        "INSERT INTO _hotfixes(table_name, record_id, push_id, status, action) VALUES (?,?,?,?,?)",
        [
            ("AnimKit", 1, 1, 1, "upsert"),
            ("AnimKit", 2, 1, 2, "delete"),
            ("Spell", 3, 2, 3, "revert"),
            ("Item", 4, 2, 4, "ignored"),
        ],
    )
    conn.commit()
    conn.close()


class ToolkitTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)

    def tearDown(self):
        self.tmp.cleanup()

    def test_item_available(self):
        conn = schema.connect(self.db)
        rec = schema.item(conn, 25)
        conn.close()
        self.assertEqual(rec["availability"], "available")
        self.assertEqual(rec["fields"]["name"], "Worn Shortsword")
        self.assertEqual(rec["fields"]["description"], "")
        self.assertEqual(rec["fields"]["item_level"], 2)
        self.assertEqual(rec["missing"], [])
        self.assertEqual(rec["gaps"], [])
        self.assertEqual(rec["provenance"]["name"]["source"], "client:ItemSparse.Display_lang")
        self.assertEqual(rec["provenance"]["name"]["status"], "available")

    def test_item_empty_description_is_available(self):
        conn = schema.connect(self.db)
        rec = schema.item(conn, 25)
        conn.close()
        self.assertEqual(rec["availability"], "available")
        self.assertEqual(rec["fields"]["description"], "")
        self.assertEqual(rec["missing"], [])
        self.assertEqual(rec["gaps"], [])

    def test_item_partial_without_sparse(self):
        conn = schema.connect(self.db)
        rec = schema.item(conn, 17)
        conn.close()
        self.assertEqual(rec["availability"], "partial")
        self.assertIn("name", rec["missing"])
        self.assertIn("item_level", rec["missing"])
        self.assertIsNone(rec["fields"]["name"])
        self.assertEqual(rec["gaps"], ["item_sparse_missing"])
        self.assertEqual(rec["provenance"]["name"]["status"], "not_available")

    def test_item_not_found(self):
        conn = schema.connect(self.db)
        rec = schema.item(conn, 999)
        conn.close()
        self.assertEqual(rec["availability"], "not_available")
        self.assertEqual(rec["missing"], ["record"])
        self.assertEqual(rec["gaps"], ["item_not_found"])

    def test_spell_partial_text(self):
        conn = schema.connect(self.db)
        rec = schema.spell(conn, 3)
        conn.close()
        self.assertEqual(rec["availability"], "partial")
        self.assertEqual(rec["fields"]["name"], "Test Null")
        self.assertIsNone(rec["fields"]["subtext"])
        self.assertIsNone(rec["fields"]["description"])
        self.assertIsNone(rec["fields"]["aura_description"])
        self.assertEqual(set(rec["missing"]), {"subtext", "description", "aura_description"})
        self.assertEqual(rec["gaps"], ["spell_text_missing"])

    def test_spell_empty_text_is_available(self):
        conn = schema.connect(self.db)
        rec = schema.spell(conn, 1)
        conn.close()
        self.assertEqual(rec["availability"], "available")
        self.assertEqual(rec["fields"]["name"], "Word of Recall (OLD)")
        self.assertEqual(rec["fields"]["subtext"], "")
        self.assertEqual(rec["fields"]["description"], "")
        self.assertEqual(rec["fields"]["aura_description"], "")
        self.assertEqual(rec["missing"], [])
        self.assertEqual(rec["gaps"], [])

    def test_spell_available(self):
        conn = schema.connect(self.db)
        rec = schema.spell(conn, 2)
        conn.close()
        self.assertEqual(rec["availability"], "available")
        self.assertEqual(rec["fields"]["description"], "Desc")
        self.assertIsNone(rec["fields"]["icon_id"])
        self.assertEqual(
            rec["provenance"]["icon_id"]["source"],
            "client:SpellMisc.SpellIconFileDataID",
        )
        self.assertEqual(rec["missing"], [])

    def test_spell_not_found(self):
        conn = schema.connect(self.db)
        rec = schema.spell(conn, 999)
        conn.close()
        self.assertEqual(rec["availability"], "not_available")
        self.assertEqual(rec["gaps"], ["spell_not_found"])

    def test_gap_registry(self):
        ids = set(gaps.ids())
        for required in (
            "item_sparse_missing",
            "quest_v2_stub",
            "encrypted_rows_remaining",
            "hotfix_historical_noops",
            "tool_no_per_table_reports",
            "api_world_layers_not_wired",
            "no_bulk_export",
        ):
            self.assertIn(required, ids)
        self.assertTrue(gaps.by_status("tool-limitation"))
        self.assertTrue(gaps.by_status("open"))

    def test_manifest_with_summary(self):
        summary = {
            "runtime_s": 8.87,
            "storage_bytes": 156938240,
            "skipped_rows": 595,
            "missing_keys": 2,
            "client_keys_added": 145,
            "hotfix_errors": 0,
        }
        conn = schema.connect(self.db)
        m = manifest.build_manifest(conn, summary)
        conn.close()
        self.assertEqual(m["build"]["version"], "1.60.1.71542")
        self.assertEqual(m["hotfix"]["status"], "applied")
        self.assertEqual(m["hotfix"]["entries"]["upsert"], 1)
        self.assertEqual(m["hotfix"]["entries"]["delete"], 1)
        self.assertEqual(m["hotfix"]["entries"]["revert"], 1)
        self.assertEqual(m["hotfix"]["entries"]["ignored"], 1)
        self.assertEqual(m["tables"]["data_rows"], 11)
        self.assertEqual(m["export"]["skipped_rows"], 595)
        self.assertEqual(m["export"]["runtime_s"], 8.87)
        self.assertEqual(m["gaps"]["total"], 14)

    def test_manifest_without_summary_is_explicit(self):
        conn = schema.connect(self.db)
        m = manifest.build_manifest(conn)
        conn.close()
        self.assertIsNone(m["export"]["skipped_rows"])
        self.assertIn("not provided", m["export"]["note"])

    def test_manifest_release_block_additive(self):
        # DIFF-PAGE-BRIEF §6: the release block is additive; the CLI/export
        # manifest (no release kwarg) stays unchanged.
        conn = schema.connect(self.db)
        try:
            bare = manifest.build_manifest(conn)
            self.assertNotIn("release", bare)
            with_rel = manifest.build_manifest(
                conn, release={"id": "v2026.12.1", "diff_available": False})
        finally:
            conn.close()
        self.assertEqual(with_rel["release"],
                         {"id": "v2026.12.1", "diff_available": False})
        for key in bare:
            self.assertIn(key, with_rel)
        self.assertEqual(with_rel["build"], bare["build"])

    def test_manifest_layers_reflect_wiring_when_served(self):
        # YELLOW-07-1: export-only defaults stay not_wired; a serving
        # process reports the layers it actually has.
        conn = schema.connect(self.db)
        try:
            bare = manifest.build_manifest(conn)
            wired = manifest.build_manifest(
                conn, world_available=True, api_available=True)
        finally:
            conn.close()
        self.assertEqual(bare["layers"]["world"], "not_wired")
        self.assertEqual(bare["layers"]["api"], "not_wired")
        self.assertEqual(wired["layers"]["world"], "available")
        self.assertEqual(wired["layers"]["api"], "available")
        self.assertEqual(wired["layers"]["client"], "available")

    def test_cli_item_json(self):
        buf = io.StringIO()
        with redirect_stdout(buf):
            rc = main(["item", "--db", self.db, "25"])
        self.assertEqual(rc, 0)
        data = json.loads(buf.getvalue())
        self.assertEqual(data["kind"], "item")
        self.assertEqual(data["fields"]["name"], "Worn Shortsword")

    def test_cli_not_found_exit_code(self):
        buf = io.StringIO()
        with redirect_stdout(buf):
            rc = main(["item", "--db", self.db, "999"])
        self.assertEqual(rc, 3)
        self.assertEqual(json.loads(buf.getvalue())["availability"], "not_available")

    def test_cli_gaps(self):
        buf = io.StringIO()
        with redirect_stdout(buf):
            rc = main(["gaps"])
        self.assertEqual(rc, 0)
        entries = json.loads(buf.getvalue())
        self.assertIsInstance(entries, list)
        ids = {e["id"] for e in entries}
        self.assertIn("encrypted_rows_remaining", ids)
        self.assertIn("dungeon_icon_absent", ids)

    def test_no_bulk_or_export_command(self):
        parser = _build_parser()
        sub = next(a for a in parser._actions if isinstance(a, argparse._SubParsersAction))
        self.assertNotIn("export", sub.choices)
        self.assertNotIn("bulk", sub.choices)


class ServerTests(unittest.TestCase):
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

    def test_home_and_item_detail(self):
        status, body = self._get("/")
        self.assertEqual(status, 200)
        self.assertIn("Don’t search.", body)
        self.assertIn("<em>Ask.</em>", body)
        status, body = self._get("/items/25")
        self.assertEqual(status, 200)
        self.assertIn("Worn Shortsword", body)
        self.assertIn("Build banner", body)
        self.assertIn("client:ItemSparse.Description_lang", body)
        # Density S3 (§8 ruling 4): the normal AVAILABLE badge is quiet on
        # detail pages; `_badge` is unchanged on other surfaces.
        self.assertNotIn('<p class="badge good">AVAILABLE</p>', body)

    def test_item_detail_decodes_enums_and_orders_fields(self):
        # Round-03 YELLOW #7: the shareable HTML page decodes class/subclass
        # (raw id kept alongside) and leads with name/levels, not raw ids.
        status, body = self._get("/items/25")
        self.assertEqual(status, 200)
        self.assertIn("Weapon (2)", body)
        self.assertIn("Sword (7)", body)
        self.assertIn("Common (1)", body)
        self.assertLess(body.index(">Item level<"), body.index(">Class<"))
        self.assertLess(body.index(">Name<"), body.index(">Class<"))

    def test_required_level_zero_says_no_minimum(self):
        # Round-03 YELLOW #9: export stores 0 for e.g. items 4977/6802; the
        # HTML page must not print a bare "Requires Level 0".
        self.assertEqual(
            server_mod._item_field_display("required_level", 0, {}),
            "0 (no minimum level)",
        )
        self.assertEqual(server_mod._item_field_display("required_level", 5, {}), "5")

    def test_search_html_showing_of_total(self):
        # Round-03 YELLOW #6: HTML /search reports the real total like the API
        # ('Showing X of Y'), and a complete set when the cap did not cut it.
        with tempfile.TemporaryDirectory() as tmp:
            db = Path(tmp) / "fixture.sqlite"
            make_db(str(db))
            conn = sqlite3.connect(str(db))
            conn.row_factory = sqlite3.Row  # _search_rows indexes rows by name
            try:
                with unittest.mock.patch.object(server_mod, "MAX_RESULTS", 1):
                    body = server_mod._search_html(conn, "o")
                self.assertIn("Showing <strong>1</strong> of <strong>3</strong>", body)
                self.assertNotIn("result(s), cap", body)
                complete = server_mod._search_html(conn, "Worn")
                self.assertIn("complete match set", complete)
                self.assertNotIn("result(s), cap", complete)
            finally:
                conn.close()

    def _get_headers(self, path: str) -> tuple[int, dict[str, str]]:
        url = f"http://127.0.0.1:{self.port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                return resp.status, {k.lower(): v for k, v in resp.headers.items()}
        except urllib.error.HTTPError as exc:
            headers = {k.lower(): v for k, v in exc.headers.items()}
            exc.close()
            return exc.code, headers

    def _options(self, path: str) -> tuple[int, dict[str, str], str]:
        url = f"http://127.0.0.1:{self.port}{path}"
        req = urllib.request.Request(url, method="OPTIONS")
        try:
            with urllib.request.urlopen(req, timeout=5) as resp:
                return (
                    resp.status,
                    {k.lower(): v for k, v in resp.headers.items()},
                    resp.read().decode(),
                )
        except urllib.error.HTTPError as exc:
            headers = {k.lower(): v for k, v in exc.headers.items()}
            body = exc.read().decode()
            exc.close()
            return exc.code, headers, body

    def test_cors_allow_origin_on_api_only(self):
        status, headers = self._get_headers("/api/v1/manifest")
        self.assertEqual(status, 200)
        self.assertEqual(headers.get("access-control-allow-origin"), "*")
        # Read-only public data: never credentialed, never method-advertising.
        self.assertNotIn("access-control-allow-credentials", headers)
        self.assertNotIn("access-control-allow-methods", headers)

        for path in ("/", "/spells/1"):
            status, headers = self._get_headers(path)
            self.assertEqual(status, 200)
            self.assertNotIn(
                "access-control-allow-origin",
                headers,
                f"non-API path {path} must not carry CORS",
            )

    def test_cors_preflight_options(self):
        status, headers, body = self._options("/api/v1/search?q=worn")
        self.assertEqual(status, 204)
        self.assertEqual(headers.get("access-control-allow-origin"), "*")
        methods = {m.strip() for m in headers.get("access-control-allow-methods", "").split(",") if m.strip()}
        self.assertEqual(methods, {"GET", "HEAD"})
        self.assertNotIn("access-control-allow-credentials", headers)
        self.assertEqual(body, "")

        status, headers, _ = self._options("/search")
        self.assertEqual(status, 404)
        self.assertNotIn("access-control-allow-origin", headers)

    def test_item_api_empty_description(self):
        status, body = self._get("/api/v1/items/25")
        data = json.loads(body)
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "available")
        self.assertEqual(data["fields"]["description"], "")
        self.assertEqual(data["missing"], [])
        self.assertEqual(data["gaps"], [])
        self.assertEqual(data["provenance"]["description"]["status"], "available")

    def test_spell_states_and_not_found(self):
        status, body = self._get("/api/v1/spells/1")
        data = json.loads(body)
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "available")
        self.assertEqual(data["fields"]["description"], "")

        status, body = self._get("/api/v1/spells/3")
        data = json.loads(body)
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "partial")
        self.assertIn("spell_text_missing", data["gaps"])

        status, body = self._get("/api/v1/items/999")
        data = json.loads(body)
        self.assertEqual(status, 404)
        self.assertEqual(data["availability"], "not_available")

    def test_search_cap(self):
        status, body = self._get("/api/v1/search?q=Worn&limit=21")
        self.assertEqual(status, 400)
        data = json.loads(body)
        self.assertEqual(data["error"], "limit_exceeds_max")

        status, body = self._get("/api/v1/search?q=Worn")
        data = json.loads(body)
        self.assertEqual(status, 200)
        self.assertGreaterEqual(data["count"], 1)
        self.assertTrue(any(r["id"] == 25 and r["kind"] == "item" for r in data["results"]))

        status, body = self._get("/api/v1/search?q=a")
        data = json.loads(body)
        self.assertEqual(status, 200)
        self.assertLessEqual(data["count"], 20)

    def test_search_short_item_id_not_hidden_by_name_cap(self):
        status, body = self._get("/api/v1/search?q=17")
        data = json.loads(body)
        self.assertEqual(status, 200)
        self.assertLessEqual(len(data["results"]), 20)
        self.assertTrue(
            any(r["id"] == 17 and r["kind"] == "item" for r in data["results"]),
            "item 17 has no ItemSparse row and must still be found by exact ID",
        )

    def test_search_short_spell_id_not_hidden_by_name_cap(self):
        status, body = self._get("/api/v1/search?q=3")
        data = json.loads(body)
        self.assertEqual(status, 200)
        self.assertLessEqual(len(data["results"]), 20)
        self.assertTrue(
            any(r["id"] == 3 and r["kind"] == "spell" for r in data["results"]),
            "spell 3 must still be found by exact ID among name matches",
        )

    def test_search_spell_not_crowded_by_item_cap(self):
        # 25 item matches plus one spell: the old items-first cap hid the spell.
        conn = sqlite3.connect(self.db)
        conn.executemany(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (?,?,?,?,?,?)",
            [(1000 + i, 1, 1, 1, 1, 1) for i in range(25)],
        )
        conn.executemany(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, "
            "OverallQualityID, InventoryType) VALUES (?,?,?,?,?,?,?)",
            [(1000 + i, f"Fire Bolt {i}", "", 1, 1, 1, 1) for i in range(25)],
        )
        conn.execute(
            "INSERT INTO Spell(ID, NameSubtext_lang, Description_lang, AuraDescription_lang) "
            "VALUES (9001, '', '', '')"
        )
        conn.execute("INSERT INTO SpellName(ID, Name_lang) VALUES (9001, 'Fireball')")
        conn.commit()
        conn.close()

        status, body = self._get("/api/v1/search?q=Fire")
        data = json.loads(body)
        self.assertEqual(status, 200)
        self.assertLessEqual(len(data["results"]), 20)
        self.assertTrue(
            any(r["kind"] == "spell" for r in data["results"]),
            "a spell must not be hidden behind twenty item matches",
        )

    def test_correction_intake_audit_review(self):
        status, body = self._post(
            "/corrections",
            {
                "kind": "item",
                "id": "25",
                "field": "description",
                "current": "",
                "proposed": "A worn shortsword.",
                "evidence": "https://example.com/quote",
                "notes": "test",
            },
        )
        self.assertEqual(status, 200)
        self.assertIn("Correction recorded", body)

        entries = self._audit_entries()
        self.assertEqual(len(entries), 1)
        audit_id = entries[0]["audit_id"]
        self.assertEqual(entries[0]["proposed"], "A worn shortsword.")

        status, body = self._post(
            "/corrections",
            {
                "kind": "item",
                "id": "25",
                "field": "description",
                "current": "wrong",
                "proposed": "X",
                "evidence": "e",
            },
        )
        self.assertEqual(status, 400)

        status, body = self._post(
            "/corrections",
            {"kind": "item", "id": "25", "field": "description", "proposed": "X", "evidence": ""},
        )
        self.assertEqual(status, 400)

        status, body = self._get("/admin/corrections")
        self.assertEqual(status, 200)
        self.assertIn(audit_id, body)

        status, body = self._post(
            f"/admin/corrections/{audit_id}/review",
            {"status": "approved", "note": "ok"},
        )
        self.assertIn(status, (200, 303))

        status, body = self._get("/admin/corrections")
        self.assertEqual(status, 200)
        self.assertIn("approved", body)

        entries = self._audit_entries()
        reviews = [e for e in entries if "review" in e]
        self.assertEqual(len(reviews), 1)
        self.assertEqual(reviews[0]["review"]["status"], "approved")


if __name__ == "__main__":
    unittest.main()