"""Design-port contract tests: the built-in server renders the locked sketch
design on one origin with relative URLs only (proxy-safe), QA-04 fixes folded
in, and the NAME-CLEARANCE footer disclaimer on every page."""

import re
import sqlite3
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from notthott import server as server_mod
from notthott.server import make_server

try:
    from test_notthott import make_db
except ImportError:  # pragma: no cover - discover adds tests/ to path
    from tests.test_notthott import make_db

DISCLAIMER = (
    "Notthott is an independent fan project. Not affiliated with, endorsed by, "
    "or sponsored by Blizzard Entertainment, Inc. World of Warcraft and "
    "Blizzard Entertainment are trademarks or registered trademarks of "
    "Blizzard Entertainment, Inc. in the U.S. and/or other countries."
)

PAGES = [
    "/",
    "/search?q=worn",
    "/search?q=zzzznope",
    "/items/25",
    "/items/999999",
    "/spells/1",
    "/spells/2",
    "/ask",
    "/ask?q=what%20is%20the%20item%20level%20of%20Worn%20Shortsword%3F",
    "/corrections?kind=item&id=25&field=description",
]


class DesignPortTests(unittest.TestCase):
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

    def _get(self, path: str, headers=None) -> tuple[int, str]:
        url = f"http://127.0.0.1:{self.port}{path}"
        req = urllib.request.Request(url, headers=headers or {})
        try:
            with urllib.request.urlopen(req, timeout=5) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            body = exc.read().decode()
            exc.close()
            return exc.code, body

    def test_no_hardcoded_host_or_port_on_any_page(self):
        for path in PAGES:
            with self.subTest(path=path):
                _status, body = self._get(path)
                for forbidden in ("10.0.1.104", ":8123", ":8125", 'href="http', 'src="http'):
                    self.assertNotIn(forbidden, body)

    def test_pages_work_behind_arbitrary_proxy_host(self):
        status, body = self._get("/items/25", headers={"Host": "hermes.weedlun.me"})
        self.assertEqual(status, 200)
        self.assertIn('href="/api/v1/items/25"', body)
        # No --icons-dir on this server: no /icons/ request at all (QA-05).
        self.assertNotIn('src="/icons/', body)
        self.assertIn('<span class="noicon">?</span>', body)

    def test_footer_disclaimer_on_every_page(self):
        for path in PAGES:
            with self.subTest(path=path):
                _status, body = self._get(path)
                self.assertIn(DISCLAIMER, body)

    def test_design_tokens_and_no_autoscroll(self):
        _status, body = self._get("/items/25")
        self.assertIn("#3d8fe8", body)  # AA-safe Rare
        self.assertIn("#b06ae8", body)  # AA-safe Epic
        self.assertIn("color-scheme: dark", body)
        self.assertNotIn("scrollIntoView", body)  # QA-04 RED-A
        sizes = re.findall(r"font-size:\s*([0-9.]+)(rem|px|em)", body)
        self.assertTrue(sizes)
        for value, unit in sizes:
            px = float(value) * (16 if unit in ("rem", "em") else 1)
            self.assertGreaterEqual(px, 11, f"font-size {value}{unit}")

    def test_item_inventory_decoded_material_icon_behind_disclosure(self):
        status, body = self._get("/items/25")
        self.assertEqual(status, 200)
        self.assertIn("Main Hand (21)", body)
        before_disclosure = body.split("<details>", 1)[0]
        self.assertNotIn(">Material<", before_disclosure)
        self.assertNotIn("Icon file ID", before_disclosure)
        inside = body.split("<details>", 1)[1]
        self.assertIn("material", inside)
        self.assertIn("icon_id", inside)

    def test_density_s3_grid_keeps_status_drops_source_build_locale(self):
        # PAGE-DENSITY-BRIEF §3 S3 / §8 ruling 3: the per-row expand keeps
        # the status span; source/build/locale live only in the disclosure.
        status, body = self._get("/items/25")
        self.assertEqual(status, 200)
        before = body.split("<details>", 1)[0]
        provs = re.findall(r'class="prov">(.*?)</div>', before, re.S)
        self.assertTrue(provs)
        for prov in provs:
            self.assertIn("status <b>available</b>", prov)
            self.assertNotIn("source <b>", prov)
            self.assertNotIn("build <b>", prov)
            self.assertNotIn("locale <b>", prov)
        inside = body.split("<details>", 1)[1]
        for needle in ("client:ItemSparse.Display_lang", "enUS"):
            self.assertIn(needle, inside)
        self.assertIn("<th>Source</th><th>Status</th><th>Build</th><th>Locale</th>", inside)

    def test_density_s3_detail_badge_rail(self):
        # §8 ruling 4: AVAILABLE quiet on detail pages, non-normal badges
        # keep rendering, and `_badge` itself is unchanged elsewhere.
        self.assertEqual(server_mod._detail_badge("available"), "")
        self.assertEqual(server_mod._badge("available"), '<p class="badge good">AVAILABLE</p>')
        self.assertEqual(server_mod._detail_badge("partial"), '<p class="badge warn">PARTIAL</p>')
        conn = sqlite3.connect(self.db)
        conn.row_factory = sqlite3.Row
        try:
            rec = {
                "availability": "partial", "missing": ["description"], "gaps": [],
                "conflicts": [], "stale": {},
                "fields": {"name": "Partial Item", "description": None,
                           "item_level": 5, "required_level": 0, "quality_id": 1,
                           "class_id": 2, "subclass_id": 7, "inventory_type": 21},
                "provenance": {
                    "name": {"source": "client:ItemSparse.Display_lang", "status": "available",
                             "build": "x", "locale": "enUS"},
                    "description": {"source": "client:ItemSparse.Description_lang",
                                    "status": "not_available", "build": "x", "locale": "enUS"},
                },
            }
            _status, body = server_mod._detail_html(conn, "item", 25, rec)
        finally:
            conn.close()
        self.assertIn('<p class="badge warn">PARTIAL</p>', body)
        # Amber/missing wording stays in the primary grid, distinct from empty.
        self.assertIn('<span class="missing">not in export</span>', body)
        self.assertIn("status <b>not_available</b>", body.split("<details>", 1)[0])

    def test_spell_empty_is_distinct_from_missing(self):
        status, body = self._get("/spells/1")
        self.assertEqual(status, 200)
        self.assertIn("empty — present, no text", body)

    def test_spell_template_source_behind_disclosure(self):
        conn = sqlite3.connect(self.db)
        conn.row_factory = sqlite3.Row
        try:
            kind_rec = {
                "availability": "available", "missing": [], "gaps": [], "conflicts": [],
                "fields": {"name": "Spark", "subtext": "", "description": "Deals $s1 damage.", "aura_description": ""},
                "provenance": {
                    "name": {"source": "client:SpellName.Name_lang", "status": "available", "build": "x", "locale": "enUS"},
                    "description": {"source": "client:Spell.Description_lang", "status": "available", "build": "x", "locale": "enUS"},
                },
            }
            _status, body = server_mod._detail_html(conn, "spell", 2, kind_rec)
        finally:
            conn.close()
        self.assertIn("Template variables", body)
        # Deliberate copy update (SPELL-TOOLTIP-BRIEF §4.3): the generic
        # "not resolved in this view" is replaced by the honest per-cause
        # state; this fixture has no SpellEffect table, so "not in export".
        self.assertIn("not in export", body)
        panel = body.split("Template variables", 1)[1].split("<details>", 1)[0]
        self.assertNotIn("client:SpellEffect", panel)

    def test_search_results_kind_tabs_rows_and_typo_copy(self):
        status, body = self._get("/search?q=worn")
        self.assertEqual(status, 200)
        self.assertIn('href="/items/25"', body)
        self.assertIn("complete match set", body)
        self.assertIn('data-f="item"', body)
        self.assertIn('data-f="spell"', body)
        _status, typo = self._get("/search?q=zzzznope")
        self.assertIn(
            "Try fewer letters — the search matches numbers first, then exact names, "
            "then names starting with what you typed, then names containing it.",
            typo,
        )

    def test_ask_page_renders_answer_and_disclosure(self):
        status, body = self._get("/ask?q=what%20is%20the%20item%20level%20of%20Worn%20Shortsword%3F")
        self.assertEqual(status, 200)
        self.assertIn("Worn Shortsword", body)
        self.assertIn("<details><summary>Where this came from</summary>", body)

    def test_density_s4_ask_card_trace_behind_one_disclosure(self):
        # PAGE-DENSITY-BRIEF §3 S4 regression: the ask answer card keeps its
        # trace chips and session note behind exactly one closed disclosure;
        # the echoed question and answer body stay outside it.
        status, body = self._get("/ask?q=what%20is%20the%20item%20level%20of%20Worn%20Shortsword%3F")
        self.assertEqual(status, 200)
        card = body.split('<div class="card">', 1)[1].split("</details>", 1)[0]
        self.assertEqual(card.count("<details>"), 1)
        self.assertIn("<summary>Where this came from</summary>", card)
        self.assertIn('class="trace"', card)
        before = body.split('<div class="card">', 1)[1].split("<details>", 1)[0]
        self.assertIn("what is the item level of Worn Shortsword?", before)
        self.assertIn("Item level 2", before)
        self.assertNotIn('class="trace"', before)

    def test_corrections_page_prefills_from_record_link(self):
        status, body = self._get("/corrections?kind=spell&id=2&field=description")
        self.assertEqual(status, 200)
        self.assertIn('value="2"', body)
        self.assertIn('value="description"', body)
        self.assertIn('<option value="spell" selected>', body)


class IconsRouteTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        root = Path(self.tmp.name)
        self.db = str(root / "export.sqlite")
        make_db(self.db)
        self.icons = root / "icons"
        self.icons.mkdir()
        self.icon_bytes = b"\x89PNG\r\n\x1a\nfake"
        (self.icons / "135274.png").write_bytes(self.icon_bytes)
        self.audit = str(root / "corrections.jsonl")
        self.log = str(root / "access.jsonl")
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

    def _get_raw(self, path: str):
        url = f"http://127.0.0.1:{self.port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                return resp.status, resp.headers.get_content_type(), resp.read()
        except urllib.error.HTTPError as exc:
            body = exc.read()
            exc.close()
            return exc.code, None, body

    def test_icon_served_same_origin(self):
        status, ctype, data = self._get_raw("/icons/135274.png")
        self.assertEqual(status, 200)
        self.assertEqual(ctype, "image/png")
        self.assertEqual(data, self.icon_bytes)

    def test_unknown_icon_404(self):
        status, _ctype, _data = self._get_raw("/icons/999999.png")
        self.assertEqual(status, 404)

    def test_icon_immutable_cache_and_etag_304(self):
        url = f"http://127.0.0.1:{self.port}/icons/135274.png"
        with urllib.request.urlopen(url, timeout=5) as resp:
            self.assertEqual(resp.status, 200)
            self.assertEqual(
                resp.headers.get("Cache-Control"),
                "public, max-age=31536000, immutable",
            )
            etag = resp.headers.get("ETag")
            self.assertTrue(etag and etag.startswith('"') and etag.endswith('"'))
            resp.read()
        req = urllib.request.Request(url, headers={"If-None-Match": etag})
        try:
            with urllib.request.urlopen(req, timeout=5) as resp:
                self.fail("matching If-None-Match should revalidate, got %s" % resp.status)
        except urllib.error.HTTPError as exc:
            self.assertEqual(exc.code, 304)
            self.assertEqual(exc.headers.get("ETag"), etag)
            exc.close()

    def test_detail_page_requests_icon_when_configured(self):
        url = f"http://127.0.0.1:{self.port}/items/25"
        with urllib.request.urlopen(url, timeout=5) as resp:
            body = resp.read().decode()
        self.assertIn('src="/icons/135274.png"', body)


if __name__ == "__main__":
    unittest.main()
