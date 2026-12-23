"""A11y polish (t_2b6d4a51): omnibar combobox pattern, focus ring, breadcrumb
separator, search-row list semantics, spell hero type step, text-wrap pretty."""

import sqlite3
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from notthott.server import make_server  # noqa: E402

try:
    from test_notthott import make_db
except ImportError:  # pragma: no cover
    from tests.test_notthott import make_db


class A11yPolishTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        root = Path(self.tmp.name)
        self.db = str(root / "export.sqlite")
        make_db(self.db)
        self.httpd = make_server(
            self.db, str(root / "corrections.jsonl"), "127.0.0.1", 0,
            log_path=str(root / "access.jsonl"),
        )
        self.port = self.httpd.server_address[1]
        threading.Thread(target=self.httpd.serve_forever, daemon=True).start()

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.tmp.cleanup()

    def _get(self, path):
        url = f"http://127.0.0.1:{self.port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            body = exc.read().decode()
            exc.close()
            return exc.code, body

    def test_combobox_attrs_on_every_omnibar(self):
        for path in ("/", "/search?q=worn", "/ask"):
            status, body = self._get(path)
            self.assertEqual(status, 200, path)
            self.assertIn('role="combobox"', body, path)
            self.assertIn('aria-expanded="false"', body, path)
            self.assertIn('aria-haspopup="listbox"', body, path)
            self.assertIn('aria-autocomplete="list"', body, path)
            self.assertIn('role="listbox"', body, path)
        _, body = self._get("/")
        self.assertIn('aria-controls="omnibar-listbox-mini"', body)
        self.assertIn('id="omnibar-listbox-mini" role="listbox"', body)
        self.assertIn('aria-controls="omnibar-listbox-hero"', body)
        self.assertIn('id="omnibar-listbox-hero" role="listbox"', body)

    def test_combobox_keyboard_js_wiring(self):
        _, body = self._get("/")
        for needle in (
            "ArrowDown", "ArrowUp", "aria-activedescendant",
            "setAttribute('role', 'option')", "aria-selected",
            "opts[activeIdx].href",
        ):
            self.assertIn(needle, body)

    def test_focus_ring_and_pretty_wrap_css(self):
        _, body = self._get("/")
        self.assertIn(
            ".omni:focus-within { border-color: var(--accent); "
            "outline: 2px solid var(--accent); outline-offset: 3px; }", body)
        self.assertIn(
            ".minibar:focus-within { border-color: var(--accent); "
            "outline: 2px solid var(--accent); outline-offset: 2px; }", body)
        self.assertIn("text-wrap: pretty", body)
        self.assertIn(".crumb .sep { margin: 0 7px; color: #6b7078; }", body)
        self.assertIn(".ttcard.spell h1 { font-size: 21px; }", body)
        self.assertIn(".row.active", body)

    def test_breadcrumb_sep_aria_hidden(self):
        for path in ("/search?q=worn", "/spells/2", "/ask"):
            _, body = self._get(path)
            self.assertNotIn('<span class="sep">›</span>', body, path)
            self.assertIn('<span class="sep" aria-hidden="true">›</span>', body, path)

    def test_search_rows_are_list_items_with_hidden_icon(self):
        _, body = self._get("/search?q=worn")
        self.assertIn('<ul class="results" role="list">', body)
        self.assertIn('<li><a class="srow"', body)
        self.assertIn('aria-hidden="true"><span class="noicon">?</span>', body)

    def test_index_rows_are_list_items(self):
        _, body = self._get("/items")
        self.assertIn('<ul class="results" role="list"', body)
        self.assertIn('<li><a class="srow"', body)

    def test_spell_hero_gets_type_step_class(self):
        _, body = self._get("/spells/2")
        self.assertIn('<div class="ttcard spell">', body)
        _, item_body = self._get("/items/25")
        self.assertIn('<div class="ttcard">', item_body)

    def test_search_row_id_hidden_from_accessible_name(self):
        _, body = self._get("/search?q=worn")
        self.assertIn('<span class="id" aria-hidden="true">#25</span>', body)

    def test_index_row_id_hidden_from_accessible_name(self):
        _, body = self._get("/items")
        self.assertIn('<span class="id" aria-hidden="true">#', body)

    def test_deprecated_search_row_shows_deprecated_once(self):
        conn = sqlite3.connect(self.db)
        conn.execute(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (26, 2, 7, 1, 21, 1)"
        )
        conn.execute(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, "
            "OverallQualityID, InventoryType) VALUES (26, 'Worn Shortsword DEPRECATED', '', 3, 1, 1, 21)"
        )
        conn.commit()
        conn.close()
        _, body = self._get("/search?q=worn")
        self.assertEqual(body.count("DEPRECATED"), 1)
        self.assertIn('<span class="dep">DEPRECATED</span>', body)

    def test_hero_detail_stacks_at_mobile_width(self):
        _, body = self._get("/spells/2")
        self.assertIn(
            ".hero-detail { scroll-margin-top: 140px; flex-direction: column; }", body)


if __name__ == "__main__":
    unittest.main()
