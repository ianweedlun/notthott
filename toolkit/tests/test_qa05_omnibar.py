"""QA-UX-ROUND-05 regressions: RED-1 dropdown routing, RED-3 re-search,
YELLOW icons/titles, GREEN-1 per-kind tab totals.

Fixtures are the synthetic client+world miniatures from
test_npc_object_search (no real export, no QuestieDB rows).
"""

from __future__ import annotations

import json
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

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_npc_object_search import make_client_db, make_world_db  # noqa: E402
from notthott.server import make_server  # noqa: E402

EXPECTED_ROUTES = {
    "item": "items",
    "spell": "spells",
    "quest": "quests",
    "npc": "npcs",
    "vendor": "vendors",
    "object": "objects",
    "zone": "zones",
    "faction": "factions",
    "reputation": "factions",
    "dungeon": "dungeons",
}


class Qa05Base(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        root = Path(self.tmp.name)
        self.db = str(root / "export.sqlite")
        make_client_db(self.db)
        # Local dungeon-scope rows so the RED-12-1 dungeon kind is exercised
        # by the six-kind routing assertions below (shared fixture untouched).
        _conn = sqlite3.connect(self.db)
        try:
            _conn.executescript(
                """
                CREATE TABLE Map (ID INTEGER, MapName_lang TEXT, InstanceType INTEGER,
                                  AreaTableID INTEGER);
                CREATE TABLE DungeonEncounter (ID INTEGER, Name_lang TEXT, MapID INTEGER,
                                               DifficultyID INTEGER, OrderIndex INTEGER);
                INSERT INTO Map VALUES (36, 'Synthetic Dungeon', 1, 0);
                INSERT INTO DungeonEncounter VALUES (1, 'Synthetic Dungeon Boss', 36, 0, 0);
                """
            )
            # Local faction rows so the faction/reputation kinds are
            # exercised by the routing assertions below (shared fixture
            # untouched); the name collides with no other query here.
            _conn.executescript(
                """
                CREATE TABLE Faction (ID INTEGER, Name_lang TEXT);
                INSERT INTO Faction VALUES (21, 'Reachwind');
                """
            )
            _conn.commit()
        finally:
            _conn.close()
        self.world = str(root / "world.sqlite")
        make_world_db(self.world)
        self.oracle = str(root / "oracle.sqlite")
        _oc = sqlite3.connect(self.oracle)
        try:
            _oc.executescript(
                """
                CREATE TABLE oracle_meta (key TEXT PRIMARY KEY, value TEXT);
                INSERT INTO oracle_meta VALUES ('rules_version', '1.4');
                INSERT INTO oracle_meta VALUES ('inputs_json', '{"eglink":{"build":"1.60.1.71542"}}');
                INSERT INTO oracle_meta VALUES ('surface_states_json', '{"vendors": "available"}');
                CREATE TABLE oracle_vendors (npc_id INTEGER PRIMARY KEY, name_oracle TEXT, visits INTEGER, sources_players INTEGER);
                CREATE TABLE oracle_vendor_stock (npc_id INTEGER, item_id INTEGER, stack INTEGER, costs_json TEXT, entry_sources INTEGER, client_buy_price INTEGER, price_key5_match INTEGER);
                INSERT INTO oracle_vendors VALUES (66, 'Reachwind Vendor', 5, 2);
                """
            )
            _oc.commit()
        finally:
            _oc.close()
        self.audit = str(root / "corrections.jsonl")
        self.log = str(root / "access.jsonl")
        self._servers = []
        # No --icons-dir, matching the deployed unit in the QA report.
        self.httpd, self.port = self._start(icons_dir=None)

    def tearDown(self):
        for httpd in self._servers:
            httpd.shutdown()
            httpd.server_close()
        self.tmp.cleanup()

    def _start(self, *, icons_dir=None, oracle_db=None):
        httpd = make_server(
            self.db, self.audit, "127.0.0.1", 0,
            log_path=self.log, world_db=self.world, oracle_db=oracle_db, icons_dir=icons_dir,
        )
        threading.Thread(target=httpd.serve_forever, daemon=True).start()
        self._servers.append(httpd)
        return httpd, httpd.server_address[1]

    def _get(self, path, port=None):
        url = f"http://127.0.0.1:{port or self.port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            body = exc.read().decode()
            exc.close()
            return exc.code, body

    def _search_json(self, q, port=None):
        status, body = self._get(f"/api/v1/search?q={urllib.parse.quote(q)}&limit=20", port)
        self.assertEqual(status, 200, body)
        return json.loads(body)

    @staticmethod
    def _ssr_hrefs(html):
        """Map (kind, id) -> href from full-results SSR rows."""
        out = {}
        for m in re.finditer(
            r'<a class="srow" data-kind="(\w+)" href="([^"]+)".*?class="id"(?: aria-hidden="true")?>#(\d+)</span></a>',
            html, re.S,
        ):
            out[(m.group(1), int(m.group(3)))] = m.group(2)
        return out

    @staticmethod
    def _js_routes(html):
        m = re.search(r"var ROUTES = \{([^}]+)\};", html)
        assert m, "shell JS ROUTES map missing"
        return dict(re.findall(r"(\w+):\s*'(\w+)'", m.group(1)))


class DropdownRoutingTests(Qa05Base):
    def test_dropdown_href_equals_full_results_href_all_search_kinds(self):
        # RED-1: every dropdown row href equals the full-results href for the
        # same (kind, id), across all search kinds. Dropdown hrefs come from
        # the API `path` (render() prefers r.path) with the JS ROUTES map as
        # fallback; both are checked against the SSR rows.
        _, home = self._get("/")
        routes = self._js_routes(home)
        self.assertEqual(routes, EXPECTED_ROUTES)

        _, o_port = self._start(oracle_db=self.oracle)
        seen_kinds = set()
        for q in ("Worn", "Test", "Spark", "Synthetic", "Needle", "Reachwind"):
            data = self._search_json(q, o_port)
            _, html = self._get(f"/search?q={urllib.parse.quote(q)}", o_port)
            ssr = self._ssr_hrefs(html)
            self.assertTrue(ssr, q)
            for hit in data["results"]:
                key = (hit["kind"], hit["id"])
                seen_kinds.add(hit["kind"])
                self.assertIn(key, ssr, f"{key} from q={q} missing in SSR rows")
                # API-resolved path (what the dropdown uses first)
                self.assertEqual(hit["path"], ssr[key], f"{key} q={q}")
                # JS fallback map must agree too
                fallback = f"/{routes[hit['kind']]}/{hit['id']}"
                self.assertEqual(fallback, ssr[key], f"{key} q={q} route map")
                self.assertEqual(fallback, hit["path"], f"{key} q={q}")
        self.assertEqual(seen_kinds, set(EXPECTED_ROUTES))

    def test_no_quest_lands_on_items_route(self):
        # The exact QA failure: quest 5 -> /items/5. Synthetic analogue:
        for hit in self._search_json("Synthetic")["results"]:
            if hit["kind"] != "item":
                self.assertTrue(hit["path"].startswith(f"/{EXPECTED_ROUTES[hit['kind']]}/"), hit)
                self.assertNotIn("/items/", hit["path"], hit)


class ReSearchTests(Qa05Base):
    def test_search_form_has_clear_control_inside_omni(self):
        _, html = self._get("/search?q=Worn")
        m = re.search(r'<form class="omni".*?</form>', html, re.S)
        self.assertIsNotNone(m)
        form = m.group(0)
        self.assertIn('class="qclear"', form)
        self.assertIn('aria-label="Clear search"', form)
        self.assertIn(">×</button>", form)
        self.assertIn('type="button" class="qclear"', form)

    def test_select_on_focus_js(self):
        _, html = self._get("/search?q=Worn")
        self.assertIn("input.addEventListener('focus'", html)
        self.assertIn("requestAnimationFrame(function () { input.select(); })", html)
        self.assertIn("input.addEventListener('mouseup'", html)
        self.assertIn("ev.preventDefault();", html)

    def test_clear_button_js_empties_drops_query_refocuses(self):
        _, html = self._get("/search?q=Worn")
        start = html.index("clearBtn.addEventListener('click'")
        segment = html[start:start + 800]
        self.assertIn("input.value = ''", segment)
        self.assertIn("window.history.replaceState(null, '', window.location.pathname)", segment)
        self.assertIn("input.focus()", segment)
        self.assertIn("closeList()", segment)


class IconsAndTitlesTests(Qa05Base):
    def test_no_icons_requests_when_not_configured(self):
        for path in ("/", "/search?q=Worn", "/items/25", "/spells/2"):
            with self.subTest(path=path):
                status, body = self._get(path)
                self.assertEqual(status, 200)
                self.assertNotIn("/icons/", body)
                self.assertNotIn('<img src="/icons/', body)
        _, search = self._get("/search?q=Worn")
        self.assertIn('<span class="noicon">?</span>', search)

    def test_icons_requested_when_configured(self):
        icons = Path(self.tmp.name) / "icons"
        icons.mkdir()
        (icons / "135274.png").write_bytes(b"\x89PNG\r\n\x1a\nfake")
        _, port = self._start(icons_dir=str(icons))
        _, body = self._get("/items/25", port)
        self.assertIn('src="/icons/135274.png"', body)

    def test_titles_use_record_name(self):
        cases = {
            "/": "<title>Notthott — ask the Forever reference</title>",
            "/items/25": "<title>Worn Shortsword — Notthott</title>",
            "/spells/2": "<title>Spark — Notthott</title>",
            "/quests/9001": "<title>Synthetic Quest — Notthott</title>",
            "/npcs/111": "<title>Synthetic Giver — Notthott</title>",
            "/objects/555": "<title>Synthetic Object — Notthott</title>",
        }
        for path, title in cases.items():
            with self.subTest(path=path):
                status, body = self._get(path)
                self.assertEqual(status, 200)
                self.assertIn(title, body)
        _, home = self._get("/")
        self.assertNotIn("<title>Notthott — Notthott</title>", home)


class TabTotalsTests(Qa05Base):
    def test_per_kind_totals_on_tabs_agree_with_headline(self):
        # GREEN-1: q=Needle has 21 quest matches but only 20 rows shown.
        status, html = self._get("/search?q=Needle")
        self.assertEqual(status, 200)
        self.assertIn('<span class="n">21</span> result', html)
        self.assertIn('All<span class="cnt">20 of 21</span>', html)
        self.assertIn('Quests<span class="cnt">20 of 21</span>', html)
        self.assertIn("Showing <strong>20</strong> of <strong>21</strong>", html)

    def test_tab_totals_complete_set(self):
        _, html = self._get("/search?q=Worn")
        self.assertIn('Items<span class="cnt">1 of 1</span>', html)
        self.assertIn('All<span class="cnt">1 of 1</span>', html)


if __name__ == "__main__":
    unittest.main()
