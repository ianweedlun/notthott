"""Hermetic offline tests for the ground-truth accuracy probe.

No live network: a localhost ``ThreadingHTTPServer`` serves synthetic payloads
derived from the real pinned fixture (only IDs are used from the fixture; NPC
names in synthetic rows are generated, never world-layer strings). The suite
proves the probe:
  * exits 0 and prints ``PASS <id>`` for every check on a correct site;
  * exits 1 and prints ``FAIL <id>: ...`` on the production-style bad answers
    (2-trainer Frostbolt + Tome headline + item 3090 learn source) even when
    the body carries "not a complete list" / provenance disclaimers;
  * enforces ask-vs-API cross-surface parity, locates a renamed API count
    field and records its name, and checks HTML trainer rows == API count;
  * enforces ``--expect-sha`` against ``/api/v1/manifest`` ``code.sha``;
  * retries once on a transient HTTP 500, caches repeated paths, spaces
    requests, and enforces the 25-request budget.
"""
from __future__ import annotations

import contextlib
import importlib.util
import io
import json
import tempfile
import threading
import unittest
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

TOOLKIT = Path(__file__).resolve().parents[1]
SCRIPT = TOOLKIT / "scripts" / "qa_truth_probe.py"
FIXTURE = TOOLKIT / "validation" / "qa-ground-truth-v1.json"

_SPEC = importlib.util.spec_from_file_location("qa_truth_probe", SCRIPT)
probe_mod = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(probe_mod)

GOOD_SHA = "0123456789abcdef" * 4
SYNTHETIC_BAD_IDS = [3047, 4568]
# Expected frozen facts (pinned in the v1 fixture; see the fixture for source URLs).
FROSTBOLT_R1_IDS = 26
FROSTBOLT_R2_IDS = 22
SMITE_R2_IDS = 31
SPELL_FACTS = {
    116: ("Frostbolt", 1, "25 Mana", 1500),
    205: ("Frostbolt", 2, "35 Mana", 1800),
    5143: ("Arcane Missiles", 1, "85 Mana", 0),
    591: ("Smite", 2, "30 Mana", 2000),
}


def _json_response(obj):
    return 200, "application/json", json.dumps(obj)


class Site:
    """Configurable fake Notthott site driven by the real fixture."""

    def __init__(self, fixture):
        self.fixture = fixture
        self.mode = "good"  # "good" | "bad"
        self.manifest_empty_sha = False
        self.manifest_500_left = 0
        self.manifest_calls = 0
        self.api_count_override = None
        self.rename_count_field = None
        self.html_rows_override = None
        self.wowhead_source = False
        self.ask_checks = {
            c["query"]: c for c in fixture["checks"]
            if c["kind"] in ("ask_trainers", "ask_fact", "ask_no_trainers")
        }
        self.trainer_checks = {
            c["expect"]["expected_spell_id"]: c
            for c in fixture["checks"] if c["kind"] == "ask_trainers"
        }

    # ---- good payload builders -------------------------------------------
    def good_ask_trainers(self, check):
        exp = check["expect"]
        ids = list(exp["must_include_npc_ids"])
        spell_id = exp["expected_spell_id"]
        name = check["spell_name"]
        rows = [
            {"npc_id": nid, "name": f"Trainer {nid}", "href": f"/npcs/{nid}"}
            for nid in ids
        ]
        sources = [{"layer": "annot:foreverfraddons",
        			"provenance": "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / tspell.learn"}]
        if self.wowhead_source:
        	sources.append({"layer": "reference:wowhead-forever"})
        return {
        	"query": check["query"],
        	"status": "answered",
        	"intent": "trainers.taught_by",
        	"main": f"{name} ({check.get('rank', 1)}) is taught by {len(ids)} recorded trainers",
        	"sources": sources,
            "body": ("Recorded trainer NPCs: "
                     + ", ".join(f"Trainer {nid} (#{nid})" for nid in ids) + "."),
            "trace": [f"spell · {spell_id}", f"count · {len(ids)}",
                      "build · 1.60.1.71619", "hotfix · not_recorded"],
            "view": {
                "kind": "trainers_taught_by",
                "total_matching": len(ids),
                "cap": 200,
                "truncated": False,
                "rows": rows,
            },
        }

    def good_ask_fact(self, check):
        return {
            "query": check["query"],
            "status": "answered",
            "intent": "spell.fact",
            "main": "Power cost 25 Mana",
            "body": "",
            "trace": ["spell · 116", "field · client (1.60.1.71619)",
                      "fields · power_cost", "build · 1.60.1.71619"],
            "view": None,
        }

    def good_ask_no_trainers(self, check):
        return {
            "query": check["query"],
            "status": "not_found",
            "intent": "trainers.taught_by",
            "main": "No recorded trainers for Attack in held trainer export",
            "body": ("Spell #6603 exists, but no services are recorded for it. "
                     "The held trainer export records services for 15 trainers and "
                     "703 spells; it is not a complete trainer list."),
            "trace": ["spell · 6603", "reason · trainer_not_found",
                      "build · 1.60.1.71619", "hotfix · not_recorded"],
            "view": None,
        }

    def good_api_spell(self, spell_id):
        name, rank, cost, cast_ms = SPELL_FACTS[spell_id]
        check = self.trainer_checks[spell_id]
        ids = list(check["expect"]["must_include_npc_ids"])
        if self.api_count_override is not None:
            ids = ids[: self.api_count_override]
        fields = {
            "name": name,
            "subtext": f"Rank {rank}",
            "power_cost": cost,
            "cast_time_ms": cast_ms,
            "description": "Launches a bolt of frost at the enemy.",
            "taught_by": [{"npc_id": nid, "npc_name": f"Trainer {nid}"} for nid in ids],
            "taught_by_total": len(ids),
            "learned_from_items": [],
            "learned_from_items_total": 0,
        }
        if self.rename_count_field and self.rename_count_field != "taught_by_total":
            fields[self.rename_count_field] = fields.pop("taught_by_total")
        return {
            "id": spell_id,
            "kind": "spell",
            "availability": "available",
            "fields": fields,
            "build": {"version": "1.60.1.71619"},
        }

    def good_html_spell_116(self):
        check = self.trainer_checks[116]
        ids = list(check["expect"]["must_include_npc_ids"])
        if self.html_rows_override is not None:
            ids = ids[: self.html_rows_override]
        rows = "".join(
            f'<tr class="row"><td><a href="/npcs/{nid}">[Trainer {nid}]</a></td></tr>'
            for nid in ids
        )
        return (
            "<!doctype html><html><body>"
            '<section data-section="spell-trainers" aria-label="Taught by (trainer records)">'
            "<h2>Taught by (trainer records)</h2>"
            '<table class="trainers-table table table-sm"><thead>'
            "<tr><th>Trainer</th><th>Rank</th></tr></thead>"
            f"<tbody>{rows}</tbody></table></section></body></html>"
        )

    def good_manifest(self):
        return {
            "build": {"version": "1.60.1.71619", "build_key": "2544a6cbf19971cf97258bcc87b3285c",
                      "locale": "enUS", "source": "statement-model"},
            "code": {"sha": GOOD_SHA, "short": GOOD_SHA[:7], "source": "env"},
            "release": {"id": "v2026.12.13"},
        }

    # ---- production-style bad payloads (incl. honest-sounding disclaimers) --
    def bad_ask_trainers(self, check):
        exp = check["expect"]
        spell_id = exp["expected_spell_id"]
        name = check["spell_name"]
        rows = [
            {"npc_id": nid, "name": f"Trainer {nid}", "href": f"/npcs/{nid}"}
            for nid in SYNTHETIC_BAD_IDS
        ]
        return {
            "query": check["query"],
            "status": "answered",
            "intent": "trainers.taught_by",
            "main": (f"Tome of {name} (item 3090) teaches {name}; "
                     "2 recorded trainer(s) also teach it"),
            "body": (
                f"Client item learn source: Tome of {name} (item 3090). "
                "Recorded trainer NPCs (world:eglink trainers.json; partial "
                "crowd-sourced slice, not a complete trainer list): "
                "Trainer 3047 (#3047), Trainer 4568 (#4568). The held trainer "
                "export records services for 15 trainers and 703 spells; it is "
                "not a complete trainer list. Layer: world:eglink · build "
                "1.60.1.71542 (crowd-sourced annotation slice, not a "
                "client-verified complete class-trainer census)."
            ),
            "trace": [f"spell · {spell_id}", "count · 2", "build · 1.60.1.71619"],
            "view": {
                "kind": "trainers_taught_by",
                "total_matching": 2,
                "cap": 200,
                "truncated": False,
                "rows": rows,
            },
        }

    def bad_api_spell(self, spell_id):
        name, rank, cost, cast_ms = SPELL_FACTS[spell_id]
        return {
            "id": spell_id,
            "kind": "spell",
            "availability": "available",
            "fields": {
                "name": name,
                "subtext": f"Rank {rank}",
                "power_cost": cost,
                "cast_time_ms": cast_ms,
                "description": "Launches a bolt of frost at the enemy.",
                "taught_by": [{"npc_id": nid, "npc_name": f"Trainer {nid}"}
                              for nid in SYNTHETIC_BAD_IDS],
                "taught_by_total": len(SYNTHETIC_BAD_IDS),
                "learned_from_items": [{
                    "item_id": 3090,
                    "item_name": "Tome of Frostbolt",
                    "href": "/items/3090",
                    "source_layer": "client",
                }],
                "learned_from_items_total": 1,
            },
            "build": {"version": "1.60.1.71619"},
        }

    def bad_html_spell_116(self):
        rows = "".join(
            f'<tr class="row"><td><a href="/npcs/{nid}">[Trainer {nid}]</a></td></tr>'
            for nid in SYNTHETIC_BAD_IDS
        )
        return (
            "<!doctype html><html><body>"
            '<section data-section="spell-trainers">'
            '<div data-block="learned-from"><h2>Learned from (client item)</h2>'
            '<a href="/items/3090">[Tome of Frostbolt]</a></div>'
            '<h2>Taught by (trainer records)</h2>'
            '<table class="trainers-table table table-sm"><thead>'
            "<tr><th>Trainer</th></tr></thead>"
            f"<tbody>{rows}</tbody></table></section></body></html>"
        )

    def bad_manifest(self):
        return {
            "build": {"version": "1.60.1.71619"},
            "code": {"sha": "", "source": "env"},
            "release": {"id": "v2026.12.13"},
        }

    # ---- routing ----------------------------------------------------------
    def respond(self, path, query):
        if path == "/api/v1/ask":
            q = (query.get("q") or [""])[0]
            check = self.ask_checks.get(q)
            if check is None:
                return 404, "application/json", json.dumps({"error": "unknown query"})
            if check["kind"] == "ask_trainers":
                payload = (self.bad_ask_trainers(check) if self.mode == "bad"
                           else self.good_ask_trainers(check))
            elif check["kind"] == "ask_fact":
                payload = self.good_ask_fact(check)
            else:
                payload = self.good_ask_no_trainers(check)
            return _json_response(payload)
        if path.startswith("/api/v1/spells/"):
            try:
                spell_id = int(path.rsplit("/", 1)[-1])
            except ValueError:
                return 404, "application/json", json.dumps({"error": "bad id"})
            if spell_id not in SPELL_FACTS:
                return 404, "application/json", json.dumps({"error": "unknown spell"})
            if self.mode == "bad":
                if self.api_count_override is not None:
                    return 404, "application/json", json.dumps({"error": "unused"})
                return _json_response(self.bad_api_spell(spell_id))
            return _json_response(self.good_api_spell(spell_id))
        if path == "/spells/116":
            html = (self.bad_html_spell_116() if self.mode == "bad"
                    else self.good_html_spell_116())
            return 200, "text/html; charset=utf-8", html
        if path == "/api/v1/manifest":
            self.manifest_calls += 1
            if self.manifest_500_left > 0:
                self.manifest_500_left -= 1
                return 500, "application/json", json.dumps({"error": "transient"})
            payload = (self.bad_manifest()
                       if (self.mode == "bad" and self.manifest_empty_sha)
                       else self.good_manifest())
            return _json_response(payload)
        return 404, "application/json", json.dumps({"error": "not found"})


class _Handler(BaseHTTPRequestHandler):
    site: Site | None = None

    def log_message(self, *args):  # silence test output
        return

    def do_GET(self):
        parsed = urllib.parse.urlparse(self.path)
        query = urllib.parse.parse_qs(parsed.query)
        status, ctype, body = self.site.respond(parsed.path, query)
        data = body.encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)


class ProbeTestBase(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.fixture = json.loads(FIXTURE.read_text(encoding="utf-8"))
        cls.server = ThreadingHTTPServer(("127.0.0.1", 0), _Handler)
        cls.base = f"http://127.0.0.1:{cls.server.server_address[1]}"
        cls.thread = threading.Thread(target=cls.server.serve_forever, daemon=True)
        cls.thread.start()

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()
        cls.thread.join(timeout=5)

    def setUp(self):
        self.site = Site(self.fixture)
        _Handler.site = self.site

    def run_probe(self, *extra):
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
            code = probe_mod.main([
                "--base", self.base,
                "--fixture", str(FIXTURE),
                "--spacing", "0",
                *extra,
            ])
        return code, buf.getvalue().splitlines()


class GoodSiteTests(ProbeTestBase):
    def test_good_site_passes_every_check_and_exits_zero(self):
        code, lines = self.run_probe()
        self.assertEqual(code, 0, "\n".join(lines))
        total = len(self.fixture["checks"])
        pass_lines = [ln for ln in lines if ln.startswith("PASS ")]
        fail_lines = [ln for ln in lines if ln.startswith("FAIL ")]
        self.assertEqual(fail_lines, [])
        self.assertEqual(len(pass_lines), total)
        self.assertEqual(lines[-1], f"truth_gate total={total} passed={total} failed=0")
        for check in self.fixture["checks"]:
            self.assertIn(f"PASS {check['id']}", lines)
        self.assertEqual(self.site.manifest_calls, 1)

    def test_fixture_pins_v1_facts(self):
        self.assertEqual(self.fixture["version"], 1)
        self.assertEqual(self.fixture["build"], "1.60.1.71619")
        self.assertEqual(self.fixture["created_at"], "2026-12-29")
        checks = {c["id"]: c for c in self.fixture["checks"]}
        by_kind = {}
        for check in self.fixture["checks"]:
            by_kind[check["kind"]] = by_kind.get(check["kind"], 0) + 1
        # v1 minima: additive checks may be appended without breaking this pin.
        self.assertGreaterEqual(by_kind.get("ask_trainers", 0), 4)
        self.assertGreaterEqual(by_kind.get("ask_fact", 0), 1)
        self.assertGreaterEqual(by_kind.get("ask_no_trainers", 0), 1)
        self.assertGreaterEqual(by_kind.get("page_or_api", 0), 2)
        self.assertGreaterEqual(by_kind.get("manifest", 0), 1)
        r1 = checks["ask-trainers-frostbolt-rank-1"]["expect"]
        self.assertEqual(len(r1["must_include_npc_ids"]), FROSTBOLT_R1_IDS)
        self.assertEqual(r1["min_trainer_count"], 26)
        self.assertIn(331, r1["must_include_npc_ids"])  # Maginor Dumas covered
        self.assertNotIn(1300, r1["must_include_npc_ids"])
        self.assertEqual(r1["forbid_npc_ids"], [1300])
        r2 = checks["ask-trainers-frostbolt-rank-2"]["expect"]
        self.assertEqual(len(r2["must_include_npc_ids"]), FROSTBOLT_R2_IDS)
        self.assertEqual(r2["min_trainer_count"], 22)
        self.assertEqual(r2["expected_spell_id"], 205)
        am = checks["ask-trainers-arcane-missiles-rank-1"]["expect"]
        self.assertEqual(len(am["must_include_npc_ids"]), FROSTBOLT_R2_IDS)
        self.assertEqual(am["expected_spell_id"], 5143)
        smite = checks["ask-trainers-smite-rank-2"]["expect"]
        self.assertEqual(len(smite["must_include_npc_ids"]), SMITE_R2_IDS)
        self.assertEqual(smite["min_trainer_count"], 31)
        self.assertEqual(smite["expected_spell_id"], 591)
        for check in self.fixture["checks"]:
            if check["id"].startswith("ask-trainers-"):
                self.assertEqual(check["retrieved_at"], "2026-12-29")
                self.assertTrue(check["reference"].startswith("foreverfraddons/"))
                self.assertIn("wowhead", check["expect"]["forbid_main_or_body_substrings"])
                self.assertEqual(check["expect"]["forbid_source_substrings"], ["wowhead"])
            elif check["kind"] in ("ask_trainers", "ask_fact", "ask_no_trainers"):
                self.assertEqual(check["retrieved_at"], "2026-12-29")
                self.assertTrue(check.get("source_url", "").startswith(
                    "https://www.wowhead.com/forever/"))
        api_check = checks["api-spell-116-no-tome-learn-source"]["expect"]
        self.assertEqual(api_check["json_forbid_item_id"],
                         {"field": "fields.learned_from_items", "item_id": 3090})

    def test_forbid_source_substrings_flags_wowhead_in_sources(self):
        self.site.wowhead_source = True
        code, lines = self.run_probe()
        self.assertEqual(code, 1)
        fail = [ln for ln in lines if ln.startswith("FAIL ask-trainers-frostbolt-rank-1")]
        self.assertTrue(fail, lines)
        self.assertIn("forbidden_source_substring='wowhead'", fail[0])

    def test_renamed_api_count_field_is_located_and_recorded(self):
        self.site.rename_count_field = "trainer_count"
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "probe.json"
            code, lines = self.run_probe("--json-out", str(out))
            self.assertEqual(code, 0, "\n".join(lines))
            record = json.loads(out.read_text(encoding="utf-8"))
        r1 = next(r for r in record["results"] if r["id"] == "ask-trainers-frostbolt-rank-1")
        self.assertEqual(r1["status"], "PASS")
        self.assertEqual(r1["measured"]["cross_surface_field"], "fields.trainer_count")
        self.assertEqual(r1["measured"]["cross_surface_count"], FROSTBOLT_R1_IDS)

    def test_expect_sha_flag_exact_and_prefix(self):
        code, lines = self.run_probe("--expect-sha", GOOD_SHA)
        self.assertEqual(code, 0, "\n".join(lines))
        code, lines = self.run_probe("--expect-sha", GOOD_SHA[:7])
        self.assertEqual(code, 0, "\n".join(lines))
        code, lines = self.run_probe("--expect-sha", "deadbeef" * 8)
        self.assertEqual(code, 1)
        fail = next(ln for ln in lines if ln.startswith("FAIL manifest-code-sha-and-build:"))
        self.assertIn("code.sha=", fail)
        self.assertIn("--expect-sha", fail)
        self.assertTrue(lines[-1].endswith("failed=1"), lines[-1])

    def test_transient_500_is_retried_once(self):
        self.site.manifest_500_left = 1
        code, lines = self.run_probe()
        self.assertEqual(code, 0, "\n".join(lines))
        self.assertEqual(self.site.manifest_500_left, 0)
        self.assertEqual(self.site.manifest_calls, 2)

    def test_fetcher_caches_budgets_and_spaces_requests(self):
        sleeps = []
        fetcher = probe_mod.Fetcher(
            base=self.base, spacing=0.25, max_requests=2, sleep=sleeps.append)
        first = fetcher.get("/api/v1/manifest")
        self.assertIsNone(first.error)
        self.assertEqual(fetcher.requests, 1)
        # Same path is served from cache, no new request and no sleep.
        cached = fetcher.get("/api/v1/manifest")
        self.assertIs(cached, first)
        self.assertEqual(fetcher.requests, 1)
        self.assertEqual(sleeps, [])
        second = fetcher.get("/api/v1/spells/116")
        self.assertIsNone(second.error)
        self.assertEqual(fetcher.requests, 2)
        self.assertEqual(sleeps, [0.25])
        # Budget (2) exhausted: the third distinct path must fail loudly.
        third = fetcher.get("/api/v1/spells/205")
        self.assertIn("request budget exceeded", third.error or "")
        self.assertEqual(fetcher.requests, 2)
        self.assertEqual(len(sleeps), 1)


class BadSiteTests(ProbeTestBase):
    def test_production_style_bad_site_fails_and_exits_nonzero(self):
        self.site.mode = "bad"
        code, lines = self.run_probe()
        self.assertEqual(code, 1)
        total = len(self.fixture["checks"])
        # 6 real-fact failures: 4 trainer answers + API tome + HTML tome.
        self.assertEqual(lines[-1], f"truth_gate total={total} passed=3 failed=6")
        for check_id in (
            "ask-trainers-frostbolt-rank-1",
            "ask-trainers-frostbolt-rank-2",
            "ask-trainers-arcane-missiles-rank-1",
            "ask-trainers-smite-rank-2",
            "api-spell-116-no-tome-learn-source",
            "html-spell-116-no-tome-and-trainer-rows",
        ):
            self.assertTrue(
                any(ln.startswith(f"FAIL {check_id}:") for ln in lines),
                f"expected FAIL for {check_id}\n" + "\n".join(lines))
        # The two non-trainer sanity checks and the manifest stay green.
        for check_id in ("ask-fact-frostbolt-rank-1-mana-cost",
                         "ask-innate-attack-6603-no-trainers",
                         "manifest-code-sha-and-build"):
            self.assertIn(f"PASS {check_id}", lines)

    def test_fail_lines_carry_measured_vs_expected_evidence(self):
        self.site.mode = "bad"
        code, lines = self.run_probe()
        self.assertEqual(code, 1)
        r1 = next(ln for ln in lines if ln.startswith("FAIL ask-trainers-frostbolt-rank-1:"))
        self.assertIn("trainer_count=2 < min_trainer_count=26", r1)
        self.assertIn("missing_npc_ids=", r1)
        self.assertIn("forbidden_substring='Tome of Frostbolt'", r1)
        api = next(ln for ln in lines
                   if ln.startswith("FAIL api-spell-116-no-tome-learn-source:"))
        self.assertIn("item_id=3090", api)
        self.assertIn("fields.learned_from_items", api)
        html = next(ln for ln in lines
                    if ln.startswith("FAIL html-spell-116-no-tome-and-trainer-rows:"))
        self.assertIn("/items/3090", html)
        self.assertIn("Tome of Frostbolt", html)

    def test_disclaimers_never_pass(self):
        self.site.mode = "bad"
        check = next(c for c in self.fixture["checks"]
                     if c["kind"] == "ask_trainers")
        bad = self.site.bad_ask_trainers(check)
        body = (bad["main"] + " " + bad["body"]).lower()
        self.assertIn("not a complete", body)
        self.assertIn("partial crowd-sourced slice", body)
        self.assertIn("crowd-sourced annotation slice", body)
        code, lines = self.run_probe()
        self.assertEqual(code, 1)
        fail = next(ln for ln in lines
                    if ln.startswith(f"FAIL {check['id']}:"))
        # The disclaimer text is present in the served answer yet the check fails.
        self.assertIn("forbidden_substring='Tome of Frostbolt'", fail)

    def test_manifest_empty_code_sha_fails(self):
        self.site.mode = "bad"
        self.site.manifest_empty_sha = True
        code, lines = self.run_probe()
        self.assertEqual(code, 1)
        fail = next(ln for ln in lines if ln.startswith("FAIL manifest-code-sha-and-build:"))
        self.assertIn("code.sha is empty/missing", fail)

    def test_cross_surface_mismatch_fails_even_when_ask_looks_right(self):
        self.site.api_count_override = 2
        code, lines = self.run_probe()
        self.assertEqual(code, 1)
        r1 = next(ln for ln in lines if ln.startswith("FAIL ask-trainers-frostbolt-rank-1:"))
        self.assertIn("cross_surface mismatch", r1)
        self.assertIn(f"ask trainer_count={FROSTBOLT_R1_IDS}", r1)
        self.assertIn("fields.taught_by_total=2", r1)
        self.assertNotIn("missing_npc_ids", r1)

    def test_html_trainer_rows_must_equal_api_count(self):
        self.site.html_rows_override = 2
        code, lines = self.run_probe()
        self.assertEqual(code, 1)
        html = next(ln for ln in lines
                    if ln.startswith("FAIL html-spell-116-no-tome-and-trainer-rows:"))
        self.assertIn("trainer table rows=2", html)
        self.assertIn(f"fields.taught_by_total={FROSTBOLT_R1_IDS}", html)

    def test_json_out_records_summary_and_measured(self):
        self.site.mode = "bad"
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "results.json"
            code, lines = self.run_probe("--json-out", str(out))
            self.assertEqual(code, 1)
            record = json.loads(out.read_text(encoding="utf-8"))
        total = len(self.fixture["checks"])
        self.assertEqual(record["fixture"]["version"], 1)
        self.assertEqual(record["fixture"]["build"], "1.60.1.71619")
        self.assertEqual(record["summary"], {
            "total": total, "passed": 3, "failed": 6, "exit_code": 1})
        self.assertEqual(len(record["results"]), total)
        self.assertLessEqual(record["requests"], 25)
        self.assertEqual(
            [r["id"] for r in record["results"]],
            [c["id"] for c in self.fixture["checks"]])
        r1 = record["results"][0]
        self.assertEqual(r1["status"], "FAIL")
        self.assertEqual(r1["measured"]["trainer_count"], 2)
        self.assertTrue(r1["detail"])
        self.assertEqual(r1["expected"]["min_trainer_count"], 26)


class FixtureErrorTests(ProbeTestBase):
    def test_malformed_fixture_exits_two(self):
        with tempfile.TemporaryDirectory() as tmp:
            bad = Path(tmp) / "bad.json"
            bad.write_text(json.dumps({"version": 1, "checks": [
                {"id": "x", "kind": "not_a_kind", "query": "q"}]}), encoding="utf-8")
            buf = io.StringIO()
            with contextlib.redirect_stdout(buf), contextlib.redirect_stderr(io.StringIO()):
                code = probe_mod.main(["--base", self.base, "--fixture", str(bad),
                                       "--spacing", "0"])
            self.assertEqual(code, 2)
            dup = Path(tmp) / "dup.json"
            dup.write_text(json.dumps({"version": 1, "checks": [
                {"id": "x", "kind": "ask_fact", "query": "q"},
                {"id": "x", "kind": "ask_fact", "query": "q2"}]}), encoding="utf-8")
            with contextlib.redirect_stdout(io.StringIO()), \
                    contextlib.redirect_stderr(io.StringIO()):
                code = probe_mod.main(["--base", self.base, "--fixture", str(dup),
                                       "--spacing", "0"])
            self.assertEqual(code, 2)


if __name__ == "__main__":
    unittest.main()
