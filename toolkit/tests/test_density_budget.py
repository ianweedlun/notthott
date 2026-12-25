"""Density budget gate tests (docs/evidence/PAGE-DENSITY-BRIEF.md §3 S0 / §4).

Fixture HTML only — no live server.  Covers Method M: closed <details>
excluded (summary kept) / open <details> included, SVG split into
map_label_words, entities decoded, <template>/<script>/<style>/<noscript>
removed, the baselined nested-disclosure definition that reproduces
§1.2 exactly, breach exits 1, fetch error exits 2, and the receipt diff
(snapshot succeeds; one removed receipt string exits 1).  Also pins
toolkit/density-budget.json to the §1.2 "now" values and §4.1 gates
(re-anchored 2026-12-23 for /, /ask, /npcs/2671 per the dated
re-baseline in docs/evidence/PAGE-DENSITY-BRIEF.md §4.1, causes cited in
QA-UX-ROUND-34 YELLOW-1).
"""

from __future__ import annotations

import importlib.util
import json
import subprocess
import sys
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

TOOLKIT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(TOOLKIT))
sys.path.insert(0, str(TOOLKIT / "scripts"))


def _load(name):
    spec = importlib.util.spec_from_file_location(
        name, TOOLKIT / "scripts" / f"{name}.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


density_budget = _load("density_budget")
receipt_diff = _load("receipt_diff")

FIXTURE = """<html><head><title>Title words</title>
<style>.x { color: red; }</style>
<script>script words here</script></head>
<body><p>Hello &amp; welcome</p>
<details><summary>Where this came from</summary>
<p>hidden receipt words</p></details>
<details open><summary>Open heading</summary><p>open body words</p></details>
<svg><text>Map Label One</text><text>Second Label</text></svg>
<template><p>template words gone</p></template>
<noscript>noscript words gone</noscript>
</body></html>"""

# §1.2 baselines and §4.1 gates, transcribed independently of the JSON.
EXPECTED_BUDGET = {
    "/models/coverage": dict(reading=9253, map_label_words=0, hidden=0,
                             dom=9253, closed=0, max_reading=1500,
                             max_map=0, gate="hard"),
    "/zones/44": dict(reading=1002, map_label_words=482, hidden=0,
                      dom=1484, closed=0, max_reading=800,
                      max_map=600, gate="hard"),
    "/quests/5": dict(reading=487, map_label_words=0, hidden=462,
                      dom=949, closed=1, max_reading=487,
                      max_map=0, gate="regression"),
    "/npcs/2671": dict(reading=295, map_label_words=0, hidden=384,
                       dom=679, closed=1, max_reading=295,
                       max_map=0, gate="regression"),
    "/items/19019": dict(reading=440, map_label_words=0, hidden=218,
                         dom=658, closed=1, max_reading=440,
                         max_map=0, gate="regression"),
    "/items/733": dict(reading=397, map_label_words=0, hidden=213,
                       dom=610, closed=1, max_reading=397,
                       max_map=0, gate="regression"),
    "/ask?q=what+is+the+item+level+of+Worn+Shortsword%3F":
        dict(reading=158, map_label_words=0, hidden=30,
             dom=188, closed=1, max_reading=158,
             max_map=0, gate="regression"),
    # re-anchored 2026-12-25 per dated D3 t_5330ac7e amendment (Q1 RED-3/RED-4) — see toolkit/density-budget.json notes
    "/ask?q=what+level+should+I+be+for+Uldaman%3F":
        dict(reading=164, map_label_words=0, hidden=12,
             dom=176, closed=1, max_reading=164,
             max_map=0, gate="regression"),
    "/": dict(reading=235, map_label_words=0, hidden=0,
              dom=235, closed=0, max_reading=235,
              max_map=0, gate="guard"),
    # re-anchored 2026-12-24 per §17 ruling t_3a4311a8 (dwight + amy co-sign, QA-UX-ROUND-50 YELLOW-1)
    "/vendors/66": dict(reading=665, map_label_words=0, hidden=189,
                        dom=854, closed=1, max_reading=665,
                        max_map=0, gate="regression"),
    "/trainers/542": dict(reading=219, map_label_words=0, hidden=507,
                          dom=726, closed=2, max_reading=219,
                          max_map=0, gate="regression"),
    # rebase S4-C (2026-12-24): guard rows added alongside the Go head's /diff
    # and /data-releases surfaces (universal 800-word cap; no baseline moved).
    "/diff": dict(reading=238, map_label_words=0, hidden=1449,
                  dom=1687, closed=9, max_reading=800,
                  max_map=0, gate="guard"),
    "/data-releases": dict(reading=183, map_label_words=0, hidden=47,
                           dom=230, closed=2, max_reading=800,
                           max_map=0, gate="guard"),
}


class MethodMTest(unittest.TestCase):
    def test_fixture_counts(self):
        counts = density_budget.measure_html(FIXTURE)
        # Title(2) + "Hello & welcome"(3, entity decoded) + closed summary(4)
        # + open summary(2) + open body(3) = 14 reading.
        self.assertEqual(counts["reading"], 14)
        self.assertEqual(counts["map_label_words"], 5)   # SVG split out
        self.assertEqual(counts["hidden_in_closed_details"], 3)
        self.assertEqual(counts["dom"], 22)
        self.assertEqual(counts["closed_details"], 1)    # open one not counted

    def test_skipped_content_absent_from_dom_text(self):
        text = density_budget.full_dom_text(FIXTURE)
        for gone in ("script words", "color: red", "template words",
                     "noscript words"):
            self.assertNotIn(gone, text)
        self.assertIn("hidden receipt words", text)  # closed text in DOM text
        self.assertIn("Map Label One", text)         # SVG labels in DOM text
        self.assertIn("Hello & welcome", text)       # entity decoded

    def test_nested_closed_region_matches_brief_baseline_definition(self):
        # §1.2 lock-in: a closed region ends at the first </details> and
        # keeps only its first summary (see density_budget docstring).
        html = ("<details><summary>Outer sum</summary>outer hidden "
                "<details><summary>Inner sum</summary>inner hidden</details>"
                "after inner words</details><p>tail</p>")
        counts = density_budget.measure_html(html)
        self.assertEqual(counts["reading"], 2 + 3 + 1)
        self.assertEqual(counts["hidden_in_closed_details"], 2 + 2 + 2)
        self.assertEqual(counts["dom"], 12)
        self.assertEqual(counts["closed_details"], 1)


class BudgetJsonTest(unittest.TestCase):
    def test_budget_matches_brief_section_1_2_and_4_1(self):
        entries = density_budget.load_budget(TOOLKIT / "density-budget.json")
        by_route = {e["route"]: e for e in entries}
        self.assertEqual(set(by_route), set(EXPECTED_BUDGET))
        for route, want in EXPECTED_BUDGET.items():
            entry = by_route[route]
            now = entry["now"]
            self.assertEqual(now["reading"], want["reading"], route)
            self.assertEqual(now["map_label_words"], want["map_label_words"], route)
            self.assertEqual(now["hidden_in_closed_details"], want["hidden"], route)
            self.assertEqual(now["dom"], want["dom"], route)
            self.assertEqual(now["closed_details"], want["closed"], route)
            self.assertEqual(
                now["reading"] + now["map_label_words"]
                + now["hidden_in_closed_details"], now["dom"], route)
            self.assertEqual(entry["max_reading"], want["max_reading"], route)
            self.assertEqual(entry["max_map_label_words"], want["max_map"], route)
            self.assertEqual(entry["gate_type"], want["gate"], route)


class _StubHandler(BaseHTTPRequestHandler):
    pages = {}

    def do_GET(self):
        body = self.pages.get(self.path)
        if body is None:
            self.send_response(404)
            self.end_headers()
            return
        data = body.encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, *args):
        pass


class StubServerTest(unittest.TestCase):
    def setUp(self):
        _StubHandler.pages = {"/x": "<p>one two three four five</p>"}
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), _StubHandler)
        self.thread = threading.Thread(target=self.server.serve_forever,
                                       daemon=True)
        self.thread.start()
        self.base = f"http://127.0.0.1:{self.server.server_address[1]}"
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.addCleanup(lambda: (self.server.shutdown(), self.server.server_close()))

    def _run_script(self, script, *args):
        return subprocess.run(
            [sys.executable, str(TOOLKIT / "scripts" / script), *args],
            capture_output=True, text=True, timeout=60)

    def _budget_file(self, max_reading):
        path = Path(self.tmp.name) / "budget.json"
        path.write_text(json.dumps({"routes": [{
            "route": "/x", "gate_type": "hard",
            "now": {"reading": 5, "map_label_words": 0,
                    "hidden_in_closed_details": 0, "dom": 5,
                    "closed_details": 0},
            "max_reading": max_reading, "max_map_label_words": 0,
            "max_dom": None,
        }]}), encoding="utf-8")
        return path

    def test_breach_exits_1_with_route_and_count(self):
        budget = self._budget_file(max_reading=2)
        proc = self._run_script("density_budget.py", "--base", self.base,
                                "--budget", str(budget))
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertIn("BREACH /x reading: measured 5 > gate 2", proc.stdout)

    def test_within_gate_exits_0_and_json_shape(self):
        budget = self._budget_file(max_reading=800)
        proc = self._run_script("density_budget.py", "--base", self.base,
                                "--budget", str(budget), "--json")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        payload = json.loads(proc.stdout)
        self.assertTrue(payload["ok"])
        self.assertEqual(payload["rows"][0]["reading"], 5)
        self.assertEqual(payload["rows"][0]["dom"], 5)

    def test_fetch_error_exits_2(self):
        budget = self._budget_file(max_reading=800)
        proc = self._run_script("density_budget.py", "--base",
                                "http://127.0.0.1:1",
                                "--budget", str(budget))
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)

    def test_receipt_snapshot_then_removed_string_exits_1(self):
        _StubHandler.pages = {
            "/x": "<p>keep this receipt</p>"
                  "<details><summary>Trace</summary>"
                  "<p>secret receipt value</p></details>"}
        budget = self._budget_file(max_reading=800)
        snap_dir = Path(self.tmp.name) / "snap"
        proc = self._run_script("receipt_diff.py", "--snapshot", str(snap_dir),
                                "--base", self.base,
                                "--budget", str(budget))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertTrue((snap_dir / receipt_diff.SNAPSHOT_NAME).exists())

        proc = self._run_script("receipt_diff.py", "--assert", str(snap_dir),
                                "--base", self.base)
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertIn("0 missing", proc.stdout)

        # Remove exactly one receipt string (inside the closed disclosure).
        _StubHandler.pages = {
            "/x": "<p>keep this receipt</p>"
                  "<details><summary>Trace</summary>"
                  "<p>secret value</p></details>"}
        proc = self._run_script("receipt_diff.py", "--assert", str(snap_dir),
                                "--base", self.base)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertIn("MISSING /x", proc.stdout)
        self.assertIn("secret receipt value", proc.stdout)


class ReceiptFunctionsTest(unittest.TestCase):
    def test_missing_receipts_unit(self):
        pages = {"/r": "<p>alpha beta</p><details><summary>S</summary>"
                       "<p>gamma delta</p></details>"}
        fetch = lambda base, route: pages[route]  # noqa: E731
        snap = receipt_diff.snapshot("http://fixture.invalid", ["/r"], fetch)
        self.assertEqual(receipt_diff.assert_snapshot(snap, "x", fetch), [])
        pages["/r"] = pages["/r"].replace("gamma delta", "gamma")
        missing = receipt_diff.assert_snapshot(snap, "x", fetch)
        self.assertEqual(len(missing), 1)
        self.assertEqual(missing[0]["receipt"], "gamma delta")


if __name__ == "__main__":
    unittest.main()
