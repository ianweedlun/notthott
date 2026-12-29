"""Live gap probe tests (synthetic stub fetcher only; no live server).

Pins: a fixture site where every kind x surface cell is present exits 0;
dropping a surface (zone search, item model markup) flips exactly that
cell to MISSING and the exit code to 1; markup that appears only inside
<script> never counts as media evidence. The fixture mirrors the live Go
markup: /search rows carry data-notthott="<kind>:<id>" (tooltip kinds) or
a /<record-slug>/<id> link and are filtered by ?kind=; record hero cards
are class="tooltip-hero"; /objects first-page rows are spawn-less and
spawned objects come from the browse Zone filter; /api/v1/search is
judged against the OpenAPI SearchHit.kind enum (vendor excluded).
All names/ids are synthetic and generated here at runtime.
"""

from __future__ import annotations

import importlib.util
import json
import re
import sys
import unittest
import urllib.parse
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

_SPEC = importlib.util.spec_from_file_location(
    "live_gap_probe",
    Path(__file__).resolve().parents[1] / "scripts" / "live_gap_probe.py")
probe_mod = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(probe_mod)

KINDS = probe_mod.KINDS
BASE = "http://fixture.invalid"
# Mirrors the live OpenAPI SearchHit.kind enum: /api/v1/search declares
# these kinds only (vendor and trainer are not API search kinds).
SEARCH_API_CONTRACT_KINDS = frozenset({
    "item", "spell", "quest", "npc", "object", "zone", "faction",
    "reputation", "item_set", "dungeon",
})
LIVE_SEARCH_KINDS = set(KINDS) - {"trainer"}  # /search page kind filter options
ROW_TOOLTIP_KINDS = {"item", "spell", "quest", "npc", "object"}  # data-notthott rows


def sample_name(kind, idx):
    return f"Sample {kind} {idx}"


def slug_to_kind():
    out = {}
    for kind, (browse, record, _api) in KINDS.items():
        out.setdefault(record, kind)
        out[browse] = kind
    out["reputation"] = "reputation"
    return out


class StubFetcher:
    """In-memory site: every surface present unless explicitly dropped."""

    def __init__(self, drop_search=(), drop_model=(), drop_not_found_echo=(),
                 drop_tooltip=(), drop_spawn_map=False,
                 drop_npc_spawn_map=False, drop_npc_icon_tile=False,
                 api_search_kinds=frozenset(SEARCH_API_CONTRACT_KINDS)):
        self.drop_search = set(drop_search)
        self.drop_model = set(drop_model)
        self.drop_not_found_echo = set(drop_not_found_echo)
        self.drop_tooltip = set(drop_tooltip)
        self.drop_spawn_map = drop_spawn_map
        self.drop_npc_spawn_map = drop_npc_spawn_map
        self.drop_npc_icon_tile = drop_npc_icon_tile
        self.api_search_kinds = set(api_search_kinds)

    def __call__(self, url):
        parsed = urllib.parse.urlparse(url)
        path = parsed.path.rstrip("/") or "/"
        query = urllib.parse.parse_qs(parsed.query)
        record_slugs = {v[1]: k for k, v in KINDS.items()}
        if path == "/":
            nav = "".join(
                f'<a href="/{KINDS[k][0]}">{k}</a>'
                for k in KINDS if k != "faction")
            return 200, f'<span class="navlinks">{nav}</span>'
        if path == "/reputation":
            rows = "".join(
                f'<a href="/factions/{201 + i}">{sample_name("faction", i)}</a>'
                for i in range(3))
            return 200, f"<html><body>{rows}</body></html>"
        if path == "/api/v1/reputation":
            rows = [{"id": 201 + i, "name": sample_name("faction", i)}
                    for i in range(3)]
            if query.get("page_size", ["50"])[0] == "1":
                rows = rows[:1]
            return 200, json.dumps({"rows": rows, "total": 3})
        if path == "/api/v1/openapi.json":
            return 200, json.dumps({"components": {"schemas": {"SearchHit": {
                "properties": {"kind": {"enum": sorted(self.api_search_kinds)}}}}}})
        if path == "/api/v1/search":
            name = (query.get("q") or [""])[0]
            kind = name.split()[1] if len(name.split()) > 1 else ""
            api_kind = probe_mod.SEARCH_ALIAS.get(kind, kind)
            if kind in self.drop_search or api_kind not in SEARCH_API_CONTRACT_KINDS:
                return 200, json.dumps({"results": []})
            idx = int(name.rsplit(" ", 1)[1]) if name.rsplit(" ", 1)[1].isdigit() else 0
            idx = min(idx, 2)
            record = "factions" if api_kind in ("faction", "reputation") else KINDS[api_kind][1]
            rid = 201 + idx if record == "factions" else 101 + idx
            return 200, json.dumps({"results": [
                {"kind": api_kind, "id": rid, "name": name,
                 "path": f"/{record}/{rid}"}]})
        if path == "/search":
            name = (query.get("q") or [""])[0]
            kind = name.split()[1] if len(name.split()) > 1 else ""
            want = (query.get("kind") or [""])[0]
            effective = ""
            if kind not in self.drop_search and kind in KINDS:
                if want == kind and kind in LIVE_SEARCH_KINDS:
                    effective = kind
                elif want and probe_mod.SEARCH_ALIAS.get(kind) == want and want in LIVE_SEARCH_KINDS:
                    effective = want
                elif not want and kind in LIVE_SEARCH_KINDS:
                    effective = kind
            rows = ""
            if effective:
                record = "factions" if effective in ("faction", "reputation") else KINDS[effective][1]
                rid = 201 if record == "factions" else 101
                dn = (f' data-notthott="{effective}:{rid}"'
                      if effective in ROW_TOOLTIP_KINDS else "")
                rows = (f'<tr><td><a href="/{record}/{rid}"{dn}>[{name}]</a></td>'
                        f'<td><span class="badge badge-sm badge-ghost font-mono text-xs">'
                        f'{effective}</span></td></tr>')
            return 200, f"<html><body><table><tbody>{rows}</tbody></table></body></html>"
        if path in ("/api/v1/ask", "/ask"):
            q = (query.get("q") or [""])[0]
            if q.startswith("who sells ") and "ZzzMissingProbe" not in q:
                if path == "/api/v1/ask":
                    return 200, json.dumps({
                        "query": q, "intent": "vendors.sold_by", "status": "answered",
                        "body": "Sold by Sample vendor 0 (#101).",
                        "view": {"vendors": [{"npc_id": 101}]}})
                return 200, '<html><body><a href="/vendors/101">Sample vendor 0</a></body></html>'
            if q.startswith("who teaches ") and "ZzzMissingProbe" not in q:
                if path == "/api/v1/ask":
                    return 200, json.dumps({
                        "query": q, "intent": "trainers.taught_by", "status": "answered",
                        "body": "Recorded trainers (1): Sample trainer 0 (#101).",
                        "view": {"trainers": [{"npc_id": 101}]}})
                return 200, '<html><body><a href="/trainers/101">Sample trainer 0</a></body></html>'
            nf_kind = next(
                (k for k, (kq, _) in probe_mod.ASK_NOT_FOUND_QUERIES.items() if kq == q),
                "item",
            )
            if nf_kind in self.drop_not_found_echo:
                body_text = 'No item or spell matched "" in build 0. Reported, not guessed.'
            elif nf_kind == "dungeon":
                body_text = "No dungeon in the pinned export matches “ZzzMissingProbeDungeon”. Reported, not guessed."
            else:
                body_text = f'No match matched "{q}" in build 0. Reported, not guessed.'
            if path == "/api/v1/ask":
                return 200, json.dumps({"query": q, "status": "not_found", "body": body_text})
            import html as _html
            return 200, f"<html><body><p>{_html.escape(body_text)}</p></body></html>"
        parts = path.strip("/").split("/")
        if path.startswith("/api/v1/"):
            slug, raw_id = parts[2], parts[3] if len(parts) > 3 else ""
            kind = next((k for k, v in KINDS.items() if v[2] == slug), None)
            if kind is None or not raw_id.isdigit():
                return 404, "{}"
            payload = {
                "kind": kind, "id": int(raw_id),
                "name": sample_name(kind, int(raw_id) % 3),
                "icon_id": 501, "model_id": 601,
                "fields": {"spawns": {"uimap_id": 9}}}
            if kind == "object" and raw_id != "9001":
                # First-page object rows are spawn-less (no map data).
                payload["fields"] = {"locations": []}
            if kind == "npc" and raw_id != "9001":
                # Curated first-page NPC rows are spawn-less and icon-less;
                # 901 carries a held icon surfaced as API media.
                payload.pop("icon_id", None)
                payload["fields"] = {"locations": []}
                if raw_id == "901":
                    payload["media"] = {
                        "icon_id": 501, "icon_tier": "family",
                        "icon_url": "/icons/501.png"}
            if kind == "vendor":
                payload["stock"] = [{"item_id": 2320, "name": sample_name("item", 0)}]
            elif kind == "trainer":
                payload["recorded"] = {
                    "services": [{"spell_id": 1020, "name": sample_name("spell", 0), "rank_text": "Rank 2"}]}
            return 200, json.dumps(payload)
        record = parts[0]
        kind = record_slugs.get(record)
        if kind is None:
            return 404, "not found"
        if len(parts) == 1:  # browse index
            if record == "objects" and query.get("zone"):
                row = (f'<a href="/objects/9001"><span class="n">'
                       f'{sample_name(kind, 0)}</span></a>')
                return 200, f"<html><body><ul>{row}</ul></body></html>"
            if record == "npcs" and query.get("zone"):
                row = (f'<a href="/npcs/9001"><span class="n">'
                       f'{sample_name(kind, 0)}</span></a>')
                return 200, f"<html><body><ul>{row}</ul></body></html>"
            base_id = 201 if record == "factions" else 101
            rows = "".join(
                f'<a href="/{record}/{base_id + i}">'
                f'<span class="n">{sample_name(kind, i)}</span></a>'
                for i in range(3))
            extra = ""
            if record == "npcs" and not self.drop_npc_icon_tile:
                extra = ('<li class="row"><span class="tt-icon">'
                         '<img src="/icons/501.png" alt="icon"></span>'
                         '<a href="/npcs/901"><span class="n">'
                         f'{sample_name(kind, 1)}</span></a></li>')
            zone_filter = ('<select name="zone"><option value=""></option>'
                           '<option value="1">Zone one</option></select>'
                           if record in ("objects", "npcs") else "")
            return 200, f"<html><body>{zone_filter}<ul>{rows}{extra}</ul></body></html>"
        rid = parts[1]
        if record == "objects" and rid == "9001":
            # Spawned object sampled through the browse Zone filter.
            map_markup = "" if self.drop_spawn_map else '<figure class="record-map"></figure>'
            return 200, (f"<html><body><h1>{sample_name(kind, 0)}</h1>"
                         f"{map_markup}</body></html>")
        if record == "npcs" and rid == "9001":
            # Spawned NPC sampled through the browse Zone filter.
            map_markup = "" if self.drop_npc_spawn_map else '<figure class="record-map"></figure>'
            return 200, (f"<html><body><h1>{sample_name(kind, 0)}</h1>"
                         f"{map_markup}</body></html>")
        model = "" if kind in self.drop_model else "<model-viewer></model-viewer>"
        tooltip = "" if kind in self.drop_tooltip else '<div class="tooltip-hero"></div>'
        icon = "" if kind == "npc" else '<img src="/icons/501.png" alt="">'
        map_markup = "" if kind in ("object", "npc") else '<div class="zone-map-frame"></div>'
        body = (
            f"<html><body><h1>{sample_name(kind, 0)}</h1>"
            f"{icon}"
            f"{tooltip}"
            f"{map_markup}{model}"
            f"</body></html>")
        return 200, body


class TestLiveGapProbe(unittest.TestCase):
    def run_probe(self, fetcher):
        return probe_mod.run_probe(BASE, fetcher=fetcher, sample=3)

    def test_all_present_fixture_exits_zero(self):
        report = self.run_probe(StubFetcher())
        self.assertEqual(list(KINDS), report["kinds"])
        self.assertEqual([], report["missing"])
        self.assertEqual(0, report["exit_code"])
        for kind in KINDS:
            for surface in probe_mod.SURFACES:
                expected = "N-A" if (
                    (surface == "ask" and kind not in ("vendor", "trainer"))
                    or (surface == "search_api" and kind == "vendor")
                ) else "OK"
                self.assertEqual(
                    expected, report["matrix"][kind][surface]["status"],
                    f"{kind}.{surface}: {report['matrix'][kind][surface]}")
        json.dumps(report)  # structurally serialisable for --json

    def test_dropped_vendor_search_exits_one(self):
        report = self.run_probe(StubFetcher(drop_search={"vendor"}))
        self.assertEqual(1, report["exit_code"])
        self.assertIn("vendor.search_tab", report["missing"])
        # /api/v1/search does not declare a vendor kind (OpenAPI enum).
        self.assertNotIn("vendor.search_api", report["missing"])
        self.assertEqual("N-A", report["matrix"]["vendor"]["search_api"]["status"])

    def test_vendor_search_api_contract_drives_the_expectation(self):
        report = self.run_probe(StubFetcher())
        cell = report["matrix"]["vendor"]["search_api"]
        self.assertEqual("N-A", cell["status"])
        self.assertIn("SearchHit", cell["evidence"])
        # If the contract declared vendor while the API still returns no
        # vendor row, the cell must report MISSING again.
        report = self.run_probe(StubFetcher(
            api_search_kinds=SEARCH_API_CONTRACT_KINDS | {"vendor"}))
        self.assertEqual("MISSING", report["matrix"]["vendor"]["search_api"]["status"])
        self.assertIn("vendor.search_api", report["missing"])

    def test_missing_openapi_falls_back_to_expecting_every_kind(self):
        inner = StubFetcher()

        def fetcher(url):
            if urllib.parse.urlparse(url).path == "/api/v1/openapi.json":
                return 404, "{}"
            return inner(url)

        report = self.run_probe(fetcher)
        self.assertEqual("MISSING", report["matrix"]["vendor"]["search_api"]["status"])

    def test_search_tab_accepts_go_kind_filtered_rows(self):
        report = self.run_probe(StubFetcher())
        # data-notthott rows (tooltip kinds) and record-link rows (other kinds)
        self.assertEqual("OK", report["matrix"]["item"]["search_tab"]["status"])
        self.assertEqual("OK", report["matrix"]["zone"]["search_tab"]["status"])
        self.assertEqual("OK", report["matrix"]["vendor"]["search_tab"]["status"])
        # trainer is not a /search kind; its row is probed through the npc alias
        self.assertEqual("OK", report["matrix"]["trainer"]["search_tab"]["status"])

    def test_legacy_data_f_search_markup_is_not_evidence(self):
        inner = StubFetcher()

        def fetcher(url):
            if urllib.parse.urlparse(url).path == "/search":
                return 200, ('<html><body><button class="tab" data-f="item" '
                             'data-kind="item"></button></body></html>')
            return inner(url)

        report = self.run_probe(fetcher)
        self.assertEqual("MISSING", report["matrix"]["item"]["search_tab"]["status"])
        self.assertEqual("OK", report["matrix"]["item"]["search_api"]["status"])

    def test_tooltip_facet_requires_tooltip_hero_markup(self):
        report = self.run_probe(StubFetcher(drop_tooltip={"item"}))
        self.assertEqual(1, report["exit_code"])
        self.assertEqual("MISSING", report["matrix"]["item"]["media_tooltip"]["status"])
        self.assertEqual("OK", report["matrix"]["item"]["media_icon"]["status"])

    def test_legacy_ttcard_markup_is_not_tooltip_evidence(self):
        inner = StubFetcher()

        def fetcher(url):
            status, body = inner(url)
            parsed = urllib.parse.urlparse(url)
            if parsed.path.startswith("/items/") and parsed.path.rsplit("/", 1)[-1].isdigit():
                body = body.replace('class="tooltip-hero"', 'class="ttcard"')
            return status, body

        report = self.run_probe(fetcher)
        self.assertEqual("MISSING", report["matrix"]["item"]["media_tooltip"]["status"])

    def test_object_map_samples_spawned_objects_via_zone_filter(self):
        report = self.run_probe(StubFetcher())
        cell = report["matrix"]["object"]["media_map"]
        self.assertEqual("OK", cell["status"])
        self.assertIn("zone-filtered", cell["evidence"])
        # First-page objects stay spawn-less; a spawned object without
        # record-map is still reported MISSING.
        report = self.run_probe(StubFetcher(drop_spawn_map=True))
        self.assertEqual(1, report["exit_code"])
        self.assertEqual("MISSING", report["matrix"]["object"]["media_map"]["status"])
        self.assertEqual("OK", report["matrix"]["npc"]["media_map"]["status"])

    def test_npc_map_samples_spawned_npcs_via_zone_filter(self):
        report = self.run_probe(StubFetcher())
        cell = report["matrix"]["npc"]["media_map"]
        self.assertEqual("OK", cell["status"])
        self.assertIn("zone-filtered", cell["evidence"])
        self.assertIn("/npcs/9001", cell["evidence"])
        # A spawned NPC without record-map is still reported MISSING; the
        # separate object fallback stays green.
        report = self.run_probe(StubFetcher(drop_npc_spawn_map=True))
        self.assertEqual(1, report["exit_code"])
        self.assertEqual("MISSING", report["matrix"]["npc"]["media_map"]["status"])
        self.assertEqual("OK", report["matrix"]["object"]["media_map"]["status"])

    def test_npc_icon_uses_list_tile_and_api_media(self):
        report = self.run_probe(StubFetcher())
        cell = report["matrix"]["npc"]["media_icon"]
        self.assertEqual("OK", cell["status"])
        self.assertIn("icon tile on /npcs list", cell["evidence"])
        self.assertIn("/api/v1/npcs/901", cell["evidence"])
        self.assertIn("icon_tier=family", cell["evidence"])
        # Without the list tile and with icon-less sampled rows the cell reads
        # N-A (not a false OK).
        report = self.run_probe(StubFetcher(drop_npc_icon_tile=True))
        self.assertEqual("N-A", report["matrix"]["npc"]["media_icon"]["status"])

    def test_empty_not_found_echo_is_missing(self):
        report = self.run_probe(StubFetcher(drop_not_found_echo={"vendor", "trainer"}))
        self.assertEqual(1, report["exit_code"])
        self.assertIn("vendor.ask_not_found", report["missing"])
        self.assertIn("trainer.ask_not_found", report["missing"])

    def test_dropped_zone_search_exits_one(self):
        report = self.run_probe(StubFetcher(drop_search={"zone"}))
        self.assertEqual(1, report["exit_code"])
        self.assertIn("zone.search_api", report["missing"])
        self.assertIn("zone.search_tab", report["missing"])
        self.assertEqual("OK", report["matrix"]["zone"]["browse"]["status"])

    def test_dropped_item_model_is_missing(self):
        report = self.run_probe(StubFetcher(drop_model={"item"}))
        self.assertEqual(1, report["exit_code"])
        cell = report["matrix"]["item"]["media_model"]
        self.assertEqual("MISSING", cell["status"])
        self.assertIn("model", cell["reason"])
        # Present markup counts even where the facet is not template-expected.
        self.assertEqual("OK", report["matrix"]["quest"]["media_model"]["status"])

    def test_script_only_markup_is_not_evidence(self):
        inner = StubFetcher(drop_model={"item"})

        def fetcher(url):
            status, body = inner(url)
            if "/items/" in url and url.rstrip("/").rsplit("/", 1)[-1].isdigit() \
                    and "/api/" not in url:
                body = body.replace(
                    "</body>", "<script>var m = '<model-viewer>';</script></body>")
            return status, body

        report = self.run_probe(fetcher)
        self.assertEqual("MISSING", report["matrix"]["item"]["media_model"]["status"])

    def test_render_text_and_main_exit_code(self):
        report = self.run_probe(StubFetcher(drop_search={"zone"}))
        text = probe_mod.render_text(report)
        self.assertIn("zone", text)
        self.assertIn("MISS", text)
        self.assertIn("zone.search_api", text)
        code = probe_mod.main(["--base-url", BASE, "--sample", "3"],
                              fetcher=StubFetcher())
        self.assertEqual(0, code)


if __name__ == "__main__":
    unittest.main()
