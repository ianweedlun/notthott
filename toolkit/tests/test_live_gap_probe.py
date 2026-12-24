"""Live gap probe tests (synthetic stub fetcher only; no live server).

Pins: a fixture site where every kind x surface cell is present exits 0;
dropping a surface (zone search, item model markup) flips exactly that
cell to MISSING and the exit code to 1; markup that appears only inside
<script> never counts as media evidence. All names/ids are synthetic
and generated here at runtime.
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
                 bracket_browse=()):
        self.drop_search = set(drop_search)
        self.drop_model = set(drop_model)
        self.drop_not_found_echo = set(drop_not_found_echo)
        self.bracket_browse = set(bracket_browse)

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
        if path == "/api/v1/search":
            name = (query.get("q") or [""])[0]
            if name.startswith("[") or name.endswith("]"):
                return 200, json.dumps({"results": []})
            kind = name.split()[1] if len(name.split()) > 1 else ""
            if kind in self.drop_search or kind not in KINDS:
                return 200, json.dumps({"results": []})
            idx = int(name.rsplit(" ", 1)[1]) if name.rsplit(" ", 1)[1].isdigit() else 0
            idx = min(idx, 2)
            record = "factions" if kind in ("faction", "reputation") else KINDS[kind][1]
            rid = 201 + idx if record == "factions" else 101 + idx
            return 200, json.dumps({"results": [
                {"kind": kind, "id": rid, "name": name,
                 "path": f"/{record}/{rid}"}]})
        if path == "/search":
            name = (query.get("q") or [""])[0]
            if name.startswith("[") or name.endswith("]"):
                return 200, "<html><body></body></html>"
            kind = name.split()[1] if len(name.split()) > 1 else ""
            tab = "" if kind in self.drop_search else \
                f'<button class="tab" data-f="{kind}"></button>'
            return 200, f"<html><body>{tab}</body></html>"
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
            base_id = 201 if record == "factions" else 101
            def _row_label(idx):
                label = sample_name(kind, idx)
                return f"[{label}]" if kind in self.bracket_browse else label
            rows = "".join(
                f'<a href="/{record}/{base_id + i}">'
                f'<span class="n">{_row_label(i)}</span></a>'
                for i in range(3))
            return 200, f"<html><body><ul>{rows}</ul></body></html>"
        rid = parts[1]
        model = "" if kind in self.drop_model else "<model-viewer></model-viewer>"
        body = (
            f"<html><body><h1>{sample_name(kind, 0)}</h1>"
            f'<img src="/icons/501.png" alt="">'
            f'<div class="ttcard"></div>'
            f'<div class="zone-map-frame"></div>{model}'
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
                expected = "N-A" if (surface == "ask" and kind not in ("vendor", "trainer")) else "OK"
                self.assertEqual(
                    expected, report["matrix"][kind][surface]["status"],
                    f"{kind}.{surface}: {report['matrix'][kind][surface]}")
        json.dumps(report)  # structurally serialisable for --json

    def test_dropped_vendor_search_exits_one(self):
        report = self.run_probe(StubFetcher(drop_search={"vendor"}))
        self.assertEqual(1, report["exit_code"])
        self.assertIn("vendor.search_api", report["missing"])
        self.assertIn("vendor.search_tab", report["missing"])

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

    def test_house_bracketed_browse_links_strip_brackets_for_search(self):
        # Regression for #241 (GAP SWEEP 06 PROBE-1): house [Name] browse links
        # must be stripped before querying /api/v1/search and /search.
        report = self.run_probe(StubFetcher(bracket_browse={"dungeon"}))
        self.assertEqual(0, report["exit_code"])
        self.assertEqual([], report["missing"])
        self.assertEqual("OK", report["matrix"]["dungeon"]["search_api"]["status"])
        self.assertEqual("OK", report["matrix"]["dungeon"]["search_tab"]["status"])

        rows = probe_mod._browse_rows(
            '<a class="srow" href="/dungeons/531"><span class="n">[Ahn&#x27;Qiraj Temple]</span></a>',
            "dungeons",
        )
        self.assertEqual([(531, "Ahn'Qiraj Temple")], rows)
        self.assertEqual([(531, "Ahn'Qiraj Temple")], probe_mod._pick_samples([(531, "[Ahn'Qiraj Temple]")], 3))


if __name__ == "__main__":
    unittest.main()
