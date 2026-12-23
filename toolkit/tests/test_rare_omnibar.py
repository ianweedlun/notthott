"""Rare Slice 1 addendum (owner ruling 2026-12-23): the omnibar
``rare mobs in <zone>`` query must not dead-end.

No static example chip for that query exists in the served pages at
HEAD (verified: no ``data-q`` carries it); the dead end is the routed
query itself (``/ask`` -> ``item_not_found``, ``/search`` -> no
matches).  The interim fix routes the pattern server-side to the NPC
kind of search over the zone text.  The gated ``npc.rare`` ask intent
(RARE-LAYER-BRIEF §7, Slice 4) supersedes this redirect.
"""

from __future__ import annotations

import http.client
import sys
import unittest
import urllib.parse
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_npc_object_search import NpcObjectSearchBase  # noqa: E402
from notthott.server import _question_like, _rare_query_redirect  # noqa: E402


class RareQueryRedirectUnitTests(unittest.TestCase):
    def test_pattern_variants(self):
        self.assertTrue(_question_like("rare mobs in Elwynn"))
        self.assertTrue(_question_like("rare creatures in Redridge Mountains"))
        self.assertTrue(_question_like("rare mobs"))
        self.assertFalse(_question_like("thunderfury"))
        self.assertEqual(
            _rare_query_redirect("rare mobs in Elwynn"),
            "/search?q=Elwynn&kind=npc")
        self.assertEqual(
            _rare_query_redirect("  Rare Creatures in  Redridge Mountains "),
            "/search?q=Redridge%20Mountains&kind=npc")
        self.assertEqual(
            _rare_query_redirect("rare npc in Testwood"),
            "/search?q=Testwood&kind=npc")

    def test_non_matches(self):
        for q in ("rare", "rare mobs", "rare mobs in", "thunderfury",
                  "what is the item level of Thunderfury?",
                  "rarely mobs in Elwynn", ""):
            self.assertIsNone(_rare_query_redirect(q), q)


class RareOmnibarRouteTests(NpcObjectSearchBase):
    def _raw_get(self, path: str):
        conn = http.client.HTTPConnection("127.0.0.1", self.port, timeout=5)
        try:
            conn.request("GET", path)
            resp = conn.getresponse()
            body = resp.read().decode()
            return resp.status, resp.getheader("Location"), body
        finally:
            conn.close()

    def test_ask_resolves_intent_search_redirects(self):
        # Slice 4 supersession (named change): /ask no longer redirects
        # — "rare mobs in <zone>" resolves to the npc.rare intent (200;
        # the fixture has no oracle configured, so the intent answers
        # with its unavailable state, never an item miss). /search
        # keeps the Slice 1 interim redirect to NPC-kind search.
        path = "/ask?q=" + urllib.parse.quote_plus("rare mobs in Testwood")
        status, location, _ = self._raw_get(path)
        self.assertEqual(status, 200)
        self.assertIsNone(location)

        path = "/search?q=" + urllib.parse.quote_plus("rare mobs in Testwood")
        status, location, _ = self._raw_get(path)
        self.assertEqual(status, 302)
        self.assertEqual(location, "/search?q=Testwood&kind=npc")

    def test_kind_npc_search_marks_npc_tab(self):
        status, _, body = self._get("/search?q=Synthetic&kind=npc")
        self.assertEqual(status, 200)
        self.assertIn('class="tab on" data-f="npc"', body)
        self.assertNotIn('class="tab on" data-f="all"', body)

    def test_plain_search_unchanged(self):
        status, _, body = self._get("/search?q=Synthetic")
        self.assertEqual(status, 200)
        self.assertIn('class="tab on" data-f="all"', body)
        self.assertIn(r"rare\s+(?:mobs|creatures|monsters|npcs?)", body)

    def test_zone_and_npc_pages_carry_no_rare_strings(self):
        # RARE-LAYER-BRIEF §4.6: Slice 1 is headless; the record pages
        # stay functionally unchanged (fixture zones 12/44 stand in for
        # the brief's measured pages). Slice 3 (§6) supersedes this for
        # NPC records only: a non-listed NPC now carries the honest
        # "rare status unavailable" row (world fallback fixture) but
        # never the positive chip or a listed claim; zone pages stay
        # zero-rare until Slice 2.
        import re as _re
        for path in ("/zones/44", "/zones/12"):
            with self.subTest(path=path):
                status, _, body = self._get(path)
                self.assertIn(status, (200, 404))
                body_no_js = _re.sub(r"<script\b[^>]*>.*?</script>", "", body, flags=_re.S | _re.I)
                self.assertNotIn("rare", body_no_js.lower())
        for path in ("/npcs/111", "/npcs/1"):
            with self.subTest(path=path):
                status, _, body = self._get(path)
                self.assertIn(status, (200, 404))
                self.assertNotIn("annot-chip", body)
                self.assertNotIn("listed — ForeverDB", body)


if __name__ == "__main__":
    unittest.main()
