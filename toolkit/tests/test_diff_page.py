"""Diff page + diff API tests (docs/evidence/DIFF-PAGE-BRIEF.md slices 1+3).

Fixtures are synthetic and engine-produced: two mini client exports are run
through the REAL ``diff_exports.run_diff`` engine, so the artifact under test
is exactly what production attaches — no hand-written diff DDL, and no client
data in git. The policy gate is proven on two artifact classes (cross-product
Forever-vs-Era and live-to-live) plus a PTR artifact that must never serve.

The served client DB is ``test_notthott.make_db`` (build 1.60.1.71542), so
the "fresh" fixtures pin their live side at 71542 (no stale banner) and the
"stale" fixture at 71619 (stale-pin banner names both pins).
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
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_notthott import make_db  # noqa: E402
from notthott import diff_exports  # noqa: E402
from notthott.server import make_server  # noqa: E402

# --- fixture metadata (synthetic pins; shapes mirror docs/evidence/DIFF-V0.md) -----------

LIVE_META_FRESH = {
    "build_version": "1.60.1.71542",
    "build_key": "8974db196b2e67b4609f41ce1a88f552",
    "product": "wowf",
    "dbcache_status": "applied",
    "exported_at": "2026-12-22T01:34:11Z",
    "source": "cdn",
    "defs_wowdbdefs_commit": "3a7954cfb8ee4f1132c83cd1859753294ee8964b",
}
LIVE_META_STALE = dict(LIVE_META_FRESH, build_version="1.60.1.71619",
                       build_key="2544a6cbf19971cf97258bcc87b3285c")
ERA_META = {
    "build_version": "1.15.9.71313",
    "build_key": "e9ece7b81caa1e36953fda756d341de7",
    "product": "wow_classic_era",
    "dbcache_status": "missing",
    "exported_at": "2026-12-22T19:19:18Z",
    "source": "cdn",
}
L2L_OTHER_META = {
    "build_version": "1.60.1.71619",
    "build_key": "2544a6cbf19971cf97258bcc87b3285c",
    "product": "wowf",
    "dbcache_status": "applied",
    "exported_at": "2026-12-23T16:05:06Z",
    "source": "cdn",
}
PTR_OTHER_META = dict(L2L_OTHER_META, build_version="1.60.2.71567")

# Client values the page/API must NEVER carry (hashes only, no values).
RAW_VALUES = ("Worn Shortsword", "Test Sword", "Era Only Item",
              "Live Only Item", "Word of Recall", "A test quest",
              "Test NPC", "Test Object")


def build_side_export(path, side, *, meta):
    """One mini client export; ``side`` switches a few schema details so the
    engine produces every verdict class plus one-side and not-compared fields.

    live side: Creature carries MinLevel; era side does not (npc level_min is
    one-side-only). ``UniqueBitFlag`` is absent on both sides (quest
    unique_bit_flag is not-compared). ``BroadcastText`` has no ID (skipped
    table). Items/spells/quests/objects otherwise share one schema.
    """
    conn = sqlite3.connect(str(path))
    creature_cols = ("ID INTEGER, Name_lang TEXT, MaxLevel INTEGER"
                     + (", MinLevel INTEGER" if side == "live" else ""))
    conn.executescript(
        f"""
        CREATE TABLE _meta(key TEXT, value TEXT);
        CREATE TABLE Item(ID INTEGER, ClassID INTEGER, SubclassID INTEGER,
                          IconFileDataID INTEGER);
        CREATE TABLE ItemSparse(ID INTEGER, Display_lang TEXT,
                                OverallQualityID INTEGER, ItemLevel INTEGER,
                                RequiredLevel INTEGER);
        CREATE TABLE Spell(ID INTEGER, NameSubtext_lang TEXT);
        CREATE TABLE SpellName(ID INTEGER, Name_lang TEXT);
        CREATE TABLE SpellLevels(SpellID INTEGER, BaseLevel INTEGER,
                                 SpellLevel INTEGER);
        CREATE TABLE QuestV2(ID INTEGER, Title_lang TEXT, Level INTEGER,
                             ZoneID INTEGER);
        CREATE TABLE Creature({creature_cols});
        CREATE TABLE GameObjects(ID INTEGER, Name_lang TEXT, TypeID INTEGER);
        CREATE TABLE BroadcastText(Message TEXT);
        """
    )
    conn.executemany("INSERT INTO _meta(key, value) VALUES (?, ?)",
                     sorted(meta.items()))
    if side == "live":
        conn.executemany(
            "INSERT INTO Item VALUES (?,?,?,?)",
            [(25, 2, 7, 0), (18, 4, 4, 0), (30, 2, 7, 0)])
        conn.executemany(
            "INSERT INTO ItemSparse VALUES (?,?,?,?,?)",
            [(25, "Worn Shortsword", 1, 2, 1), (18, "Test Sword", 2, 5, 5),
             (30, "Live Only Item", 1, 1, 1)])
        conn.executemany("INSERT INTO Spell VALUES (?,?)",
                         [(1, "Old Rank"), (2, "Live Rank")])
        conn.executemany("INSERT INTO SpellName VALUES (?,?)",
                         [(1, "Word of Recall"), (2, "Live Spell")])
        conn.executemany("INSERT INTO SpellLevels VALUES (?,?,?)",
                         [(1, 1, 5), (2, 2, 6)])
        conn.executemany("INSERT INTO QuestV2 VALUES (?,?,?,?)",
                         [(9001, "A test quest", 5, 12),
                          (9002, "Second quest", 7, 12),
                          (9003, "Live Only Quest", 9, 33)])
        conn.executemany(f"INSERT INTO Creature VALUES (?,?,?,?)",
                         [(111, "Test NPC", 6, 5), (112, "Live Only NPC", 7, 6)])
        conn.executemany("INSERT INTO GameObjects VALUES (?,?,?)",
                         [(555, "Test Object", 1), (556, "Live Only Object", 2)])
    else:
        conn.executemany(
            "INSERT INTO Item VALUES (?,?,?,?)",
            [(25, 2, 7, 0), (18, 4, 4, 0), (40, 1, 1, 0)])
        conn.executemany(
            "INSERT INTO ItemSparse VALUES (?,?,?,?,?)",
            [(25, "Worn Shortsword", 1, 2, 1), (18, "Test Sword Era", 2, 5, 5),
             (40, "Era Only Item", 1, 3, 1)])
        conn.executemany("INSERT INTO Spell VALUES (?,?)",
                         [(1, "Era Rank"), (3, "Era Rank")])
        conn.executemany("INSERT INTO SpellName VALUES (?,?)",
                         [(1, "Word of Recall"), (3, "Era Spell")])
        conn.executemany("INSERT INTO SpellLevels VALUES (?,?,?)",
                         [(1, 1, 5), (3, 3, 7)])
        conn.executemany("INSERT INTO QuestV2 VALUES (?,?,?,?)",
                         [(9001, "A test quest", 5, 12),
                          (9002, "Second quest Era", 7, 12)])
        conn.executemany("INSERT INTO Creature VALUES (?,?,?)",
                         [(111, "Test NPC", 6)])
        conn.executemany("INSERT INTO GameObjects VALUES (?,?,?)",
                         [(555, "Test Object", 1), (557, "Era Only Object", 3)])
    conn.execute("INSERT INTO BroadcastText VALUES (?)", ("hello",))
    conn.commit()
    conn.close()


def build_diff_artifact(tmpdir, name, live_meta, era_meta):
    """Run the real engine over two mini exports; returns the artifact path."""
    tmp = Path(tmpdir)
    live = tmp / f"{name}-live.sqlite"
    era = tmp / f"{name}-era.sqlite"
    out = tmp / f"{name}-diff.sqlite"
    report = tmp / f"{name}-report.json"
    build_side_export(live, "live", meta=live_meta)
    build_side_export(era, "era", meta=era_meta)
    diff_exports.run_diff(live, era, out, report)
    return str(out)


def artifact_kind_counts(artifact_path):
    """{kind: {verdict: count}} straight from the artifact's SQL."""
    conn = sqlite3.connect(f"file:{artifact_path}?mode=ro", uri=True)
    try:
        out: dict[str, dict[str, int]] = {}
        for kind, verdict, count in conn.execute(
                "SELECT kind, verdict, count FROM diff_kind_summary"):
            out.setdefault(kind, {})[verdict] = count
        return out
    finally:
        conn.close()


def _minimal_release(policy_value, rid="v2026.12.1"):
    """Minimal valid release record carrying one policy value."""
    return {
        "id": rid,
        "created_at": "2026-12-23T12:00:00Z",
        "build": {"product": "wowf", "version": "1.60.1.71542"},
        "layers": [],
        "diff": None,
        "repin_trigger": "other",
        "policy": {"diff_publish": policy_value},
    }


def write_policy_index(path, policy_value, name="policy-index.json"):
    target = Path(path) / name
    doc = {"schema_version": 1,
           "releases": [_minimal_release(policy_value)]}
    target.write_text(json.dumps(doc, indent=2), encoding="utf-8")
    return str(target)


class DiffPageTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.class_tmp = tempfile.TemporaryDirectory()
        cls.fresh_cross = build_diff_artifact(
            cls.class_tmp.name, "fresh-cross", LIVE_META_FRESH, ERA_META)
        cls.stale_cross = build_diff_artifact(
            cls.class_tmp.name, "stale-cross", LIVE_META_STALE, ERA_META)
        cls.l2l = build_diff_artifact(
            cls.class_tmp.name, "l2l", LIVE_META_FRESH, L2L_OTHER_META)
        cls.ptr = build_diff_artifact(
            cls.class_tmp.name, "ptr", LIVE_META_FRESH, PTR_OTHER_META)

    @classmethod
    def tearDownClass(cls):
        cls.class_tmp.cleanup()

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self._servers = []

    def tearDown(self):
        for httpd in self._servers:
            httpd.shutdown()
            httpd.server_close()
        self.tmp.cleanup()

    def _start(self, *, diff_db=None, diff_policy=None, release_index=None):
        httpd = make_server(
            self.db, self.audit, "127.0.0.1", 0, log_path=self.log,
            diff_db=diff_db, diff_policy=diff_policy,
            release_index=release_index)
        threading.Thread(target=httpd.serve_forever, daemon=True).start()
        self._servers.append(httpd)
        return httpd, httpd.server_address[1]

    def _get(self, port, path):
        url = f"http://127.0.0.1:{port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=10) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            return exc.code, exc.read().decode()

    def _getj(self, port, path):
        status, body = self._get(port, path)
        try:
            return status, json.loads(body)
        except json.JSONDecodeError:
            return status, {}

    # -- honest states ------------------------------------------------------

    def test_unattached_diff_is_503_never_empty_200(self):
        _, port = self._start()
        status, body = self._get(port, "/diff")
        self.assertEqual(status, 503)
        self.assertIn("Diff not configured", body)
        self.assertIn("no pinned diff artifact is attached", body)
        status, data = self._getj(port, "/api/v1/diff")
        self.assertEqual(status, 503)
        self.assertEqual(data["error"], "diff_not_configured")
        self.assertNotIn("rows", data)  # never {"rows": []}
        status, body = self._get(port, "/api/v1/diff/item")
        self.assertEqual(status, 503)

    def test_missing_diff_file_is_503_unavailable(self):
        missing = str(Path(self.tmp.name) / "nope.sqlite")
        _, port = self._start(diff_db=missing, diff_policy="live_vs_era")
        status, body = self._get(port, "/diff")
        self.assertEqual(status, 503)
        self.assertIn("could not be read", body)
        status, data = self._getj(port, "/api/v1/diff")
        self.assertEqual(status, 503)
        self.assertEqual(data["error"], "diff_unavailable")

    def test_existing_routes_unchanged_without_diff(self):
        _, port = self._start()
        for path in ("/", "/items/25", "/api/v1/items/25", "/api/v1/manifest"):
            status, _ = self._get(port, path)
            self.assertEqual(status, 200, path)

    # -- policy gate ----------------------------------------------------------

    def test_policy_gate_matrix(self):
        cases = [
            # (artifact, policy, expected status, expected error code or None)
            (self.fresh_cross, "live_only", 503, "policy_live_only"),
            (self.fresh_cross, "live_vs_era", 200, None),
            (self.fresh_cross, None, 503, "policy_unconfigured"),
            (self.fresh_cross, "bogus", 503, "policy_invalid"),
            (self.l2l, "live_only", 200, None),
            (self.l2l, "live_vs_era", 200, None),
            (self.ptr, "live_vs_era", 503, "ptr_internal_only"),
            (self.ptr, "live_only", 503, "ptr_internal_only"),
        ]
        for artifact, policy, want_status, want_code in cases:
            with self.subTest(policy=policy,
                              artifact=Path(artifact).name):
                _, port = self._start(diff_db=artifact, diff_policy=policy)
                status, data = self._getj(port, "/api/v1/diff")
                self.assertEqual(status, want_status)
                if want_code:
                    self.assertEqual(data.get("error"), want_code)
                else:
                    self.assertIn("diff", data)
                hstatus, hbody = self._get(port, "/diff")
                self.assertEqual(hstatus, want_status)
                if want_status == 503:
                    self.assertNotIn("Kind summary", hbody)

    def test_policy_falls_back_to_release_metadata(self):
        # The ruling's durable home (§6): the attached release metadata
        # records the policy; no flag needed. A deploy with --release-index
        # + --diff-db serves per the recorded ruling — never an implicit
        # default, and never silent when nothing is recorded.
        idx = write_policy_index(self.tmp.name, "live_vs_era")
        _, port = self._start(diff_db=self.fresh_cross, release_index=idx)
        status, data = self._getj(port, "/api/v1/diff")
        self.assertEqual(status, 200)
        self.assertEqual(data["policy"], "live_vs_era")
        # live_only recorded -> the cross artifact is not published
        idx2 = write_policy_index(self.tmp.name, "live_only",
                                  name="policy-index-2.json")
        _, port = self._start(diff_db=self.fresh_cross, release_index=idx2)
        status, data = self._getj(port, "/api/v1/diff")
        self.assertEqual(status, 503)
        self.assertEqual(data["error"], "policy_live_only")
        # an explicit flag overrides the recorded policy
        idx3 = write_policy_index(self.tmp.name, "live_only",
                                  name="policy-index-3.json")
        _, port = self._start(diff_db=self.fresh_cross,
                              diff_policy="live_vs_era", release_index=idx3)
        status, data = self._getj(port, "/api/v1/diff")
        self.assertEqual(status, 200)
        self.assertEqual(data["policy"], "live_vs_era")
        # nothing recorded anywhere -> 503 policy_unconfigured (no default)
        _, port = self._start(diff_db=self.fresh_cross)
        status, data = self._getj(port, "/api/v1/diff")
        self.assertEqual(status, 503)
        self.assertEqual(data["error"], "policy_unconfigured")

    def test_live_only_does_not_serve_era_diff_with_fallback(self):
        # Option-A wording: no silent fallback to the Era diff.
        _, port = self._start(diff_db=self.fresh_cross,
                              diff_policy="live_only")
        status, body = self._get(port, "/diff")
        self.assertEqual(status, 503)
        self.assertIn("No publishable live-to-live diff", body)
        self.assertNotIn("wow_classic_era 1.15.9.71313 vs", body)

    # -- page anatomy ----------------------------------------------------------

    def _fresh_server(self):
        return self._start(diff_db=self.fresh_cross,
                           diff_policy="live_vs_era")

    def test_diff_page_200_renders_every_section(self):
        _, port = self._fresh_server()
        status, body = self._get(port, "/diff")
        self.assertEqual(status, 200)
        # shell + crumb + title
        self.assertIn("<!doctype html>", body)
        self.assertIn('<span class="navlinks">', body)
        self.assertIn('<a href="/">Home</a>', body)
        self.assertIn("<h1", body)
        self.assertIn(">Diff</h1>", body)
        # both side pins from diff_meta, in the brief's order
        self.assertIn("Live 1.60.1.71542 (wowf, hotfixes applied)", body)
        self.assertIn("Classic Era 1.15.9.71313 (wow_classic_era, build-only)",
                      body)
        # cross-product banner (Option B labels)
        self.assertIn("Different product/branch", body)
        self.assertIn("not a like-for-like build delta", body)
        # kind summary + field breakdown + per-record + census + provenance
        self.assertIn("Kind summary", body)
        self.assertIn("Field-change breakdown", body)
        self.assertIn("not compared — column absent on both sides", body)
        self.assertIn("Table census", body)
        self.assertIn("Where this came from", body)
        self.assertIn("BroadcastText", body)  # skipped table named
        # GET form (JS-off), verdict options
        self.assertIn('<form class="bfilters" method="get" action="/diff">',
                      body)
        self.assertIn("New in Forever", body)
        # provenance pins from the artifact
        self.assertIn("8974db196b2e67b4609f41ce1a88f552", body)
        self.assertIn("e9ece7b81caa1e36953fda756d341de7", body)
        self.assertIn("3a7954cfb8ee4f1132c83cd1859753294ee8964b", body)
        self.assertIn("diff-v0-1", body)
        # no raw client values anywhere
        for value in RAW_VALUES:
            self.assertNotIn(value, body)

    def test_summary_counts_equal_sql_exactly(self):
        _, port = self._fresh_server()
        status, body = self._get(port, "/diff")
        self.assertEqual(status, 200)
        counts = artifact_kind_counts(self.fresh_cross)
        self.assertEqual(sorted(counts), ["item", "npc", "object", "quest",
                                          "spell"])
        row_re = re.compile(
            r'href="/diff\?kind=(\w+)">[^<]+</a></td>'
            r'<td class="num">([\d,]+)</td><td class="num">([\d,]+)</td>'
            r'<td class="num">([\d,]+)</td><td class="num">([\d,]+)</td>'
            r'<td class="num">([\d,]+)</td>')
        seen = {m[0]: m[1:] for m in row_re.findall(body)}
        self.assertEqual(sorted(seen), sorted(counts))
        for kind, cols in seen.items():
            want = counts[kind]
            self.assertEqual(
                (int(cols[0].replace(",", "")), int(cols[1].replace(",", "")),
                 int(cols[2].replace(",", "")), int(cols[3].replace(",", "")),
                 int(cols[4].replace(",", ""))),
                (want.get("only_live", 0), want.get("only_era", 0),
                 want.get("changed", 0), want.get("unchanged", 0),
                 sum(want.values())),
                kind)

    def test_default_view_sections_all_five_kinds_with_links(self):
        _, port = self._fresh_server()
        status, body = self._get(port, "/diff")
        self.assertEqual(status, 200)
        for kind, label in (("item", "Items"), ("spell", "Spells"),
                            ("quest", "Quests"), ("npc", "NPCs"),
                            ("object", "Objects")):
            self.assertIn(f'<a href="/diff?kind={kind}">{label}</a>', body)
        # per-record rows link to the existing record pages
        self.assertIn('href="/items/30"', body)   # only_live item
        self.assertIn('href="/items/40"', body)   # only_era item
        self.assertIn('href="/spells/2"', body)
        self.assertIn("New in Forever", body)
        self.assertIn("Only in Era", body)
        self.assertIn("Changed", body)

    def test_kind_view_and_filters_round_trip(self):
        _, port = self._fresh_server()
        status, body = self._get(port, "/diff?kind=item&verdict=only_live")
        self.assertEqual(status, 200)
        self.assertIn("Items records", body)
        self.assertIn('href="/items/30"', body)
        self.assertNotIn('href="/items/18"', body)  # changed, not only_live
        status, body = self._get(port, "/diff?kind=item&verdict=changed")
        self.assertEqual(status, 200)
        self.assertIn('href="/items/18"', body)
        self.assertNotIn('href="/items/30"', body)
        status, body = self._get(port, "/diff?kind=npc")
        self.assertEqual(status, 200)
        self.assertIn('href="/npcs/111"', body)
        self.assertIn('href="/npcs/112"', body)
        # invalid inputs: 400/404 HTML, honest notes
        status, body = self._get(port, "/diff?kind=widget")
        self.assertEqual(status, 400)
        self.assertIn("not a diffed kind", body)
        status, body = self._get(port, "/diff?verdict=bogus")
        self.assertEqual(status, 400)
        self.assertIn("not a verdict filter", body)
        status, body = self._get(port, "/diff?kind=item&page=abc")
        self.assertEqual(status, 400)
        self.assertIn("positive whole number", body)
        status, body = self._get(port, "/diff?kind=item&verdict=only_live&page=2")
        self.assertEqual(status, 404)  # only one only_live item -> 1 page
        self.assertIn("beyond the last page", body)
        # honest empty state for a filter with no rows
        status, body = self._get(port, "/diff?kind=npc&verdict=only_era")
        self.assertEqual(status, 200)
        self.assertIn("No entities compared for this kind", body)

    def test_stale_pin_banner_names_both_pins(self):
        _, port = self._start(diff_db=self.stale_cross,
                              diff_policy="live_vs_era")
        status, body = self._get(port, "/diff")
        self.assertEqual(status, 200)
        self.assertIn("Stale diff pin", body)
        self.assertIn("1.60.1.71619", body)   # the served build
        self.assertIn("1.60.1.71542", body)   # the diff's live pin
        self.assertIn("does not describe the served build", body)
        # the pinned diff still renders (never a stale 200 with no content)
        self.assertIn("Kind summary", body)
        status, data = self._getj(port, "/api/v1/diff")
        self.assertEqual(status, 200)
        self.assertTrue(data["diff"]["stale_vs_manifest"])

    def test_fresh_diff_is_not_stale(self):
        _, port = self._fresh_server()
        status, data = self._getj(port, "/api/v1/diff")
        self.assertEqual(status, 200)
        self.assertFalse(data["diff"]["stale_vs_manifest"])
        status, body = self._get(port, "/diff")
        self.assertNotIn("Stale diff pin", body)

    def test_js_off_main_has_no_script(self):
        _, port = self._fresh_server()
        status, body = self._get(port, "/diff")
        self.assertEqual(status, 200)
        main = re.search(r"<main>(.*)</main>", body, re.S)
        self.assertIsNotNone(main)
        self.assertNotIn("<script", main.group(1))

    # -- API -------------------------------------------------------------------

    def test_api_envelope_matches_sql(self):
        _, port = self._fresh_server()
        status, data = self._getj(port, "/api/v1/diff")
        self.assertEqual(status, 200)
        self.assertEqual(data["policy"], "live_vs_era")
        self.assertEqual(data["diff"]["live"]["version"], "1.60.1.71542")
        self.assertEqual(data["diff"]["live"]["product"], "wowf")
        self.assertEqual(data["diff"]["live"]["dbcache_status"], "applied")
        self.assertEqual(data["diff"]["era"]["version"], "1.15.9.71313")
        self.assertEqual(data["diff"]["era"]["product"], "wow_classic_era")
        self.assertEqual(data["diff"]["era"]["dbcache_status"], "missing")
        self.assertEqual(data["diff"]["tool_version"], "diff-v0-1")
        self.assertIn("BroadcastText", data["skipped_tables"])
        self.assertTrue(data["caveats"])
        joined = " ".join(data["caveats"])
        self.assertIn("not a like-for-like build delta", joined)
        self.assertIn("Hotfix boundary", joined)
        # kinds[] equal the artifact's SQL exactly
        counts = artifact_kind_counts(self.fresh_cross)
        self.assertEqual(
            {k["kind"]: {v: k2 for v, k2 in
                         (( "only_live", k["only_live"]),
                          ("only_era", k["only_era"]),
                          ("changed", k["changed"]),
                          ("unchanged", k["unchanged"]))}
             for k in data["kinds"]},
            counts)
        # fields[] equal diff_field_status rows
        conn = sqlite3.connect(f"file:{self.fresh_cross}?mode=ro", uri=True)
        conn.row_factory = sqlite3.Row
        try:
            want = sorted(
                (r["kind"], r["field"], r["status"], r["count"])
                for r in conn.execute(
                    "SELECT kind, field, status, count FROM diff_field_status"))
        finally:
            conn.close()
        got = sorted((f["kind"], f["field"], f["status"], f["count"])
                     for f in data["fields"])
        self.assertEqual(got, want)
        # no raw values in the envelope
        blob = json.dumps(data)
        for value in RAW_VALUES:
            self.assertNotIn(value, blob)

    def test_api_kind_rows_and_pagination(self):
        _, port = self._fresh_server()
        status, data = self._getj(port, "/api/v1/diff/item")
        self.assertEqual(status, 200)
        self.assertEqual(data["kind"], "item")
        self.assertEqual(data["verdict"], "all")
        self.assertEqual(data["page"], 1)
        self.assertEqual(data["page_size"], 50)
        total_all = sum(artifact_kind_counts(self.fresh_cross)["item"].values())
        self.assertEqual(data["total"], total_all)
        rows = {(r["entity_id"], r["verdict"]) for r in data["rows"]}
        self.assertIn(("30", "only_live"), rows)
        self.assertIn(("18", "changed"), rows)
        self.assertIn(("40", "only_era"), rows)
        self.assertIn(("25", "unchanged"), rows)
        for r in data["rows"]:
            self.assertEqual(r["kind"], "item")
            self.assertIsInstance(r["changed_fields"], list)
        # verdict filter + paging
        status, data = self._getj(
            port, "/api/v1/diff/item?verdict=only_live&page_size=10")
        self.assertEqual(status, 200)
        self.assertTrue(all(r["verdict"] == "only_live" for r in data["rows"]))
        self.assertEqual(data["total"], 1)
        status, data = self._getj(
            port, "/api/v1/diff/item?page_size=2&page=2")
        self.assertEqual(status, 200)
        self.assertEqual(data["page"], 2)
        self.assertEqual(len(data["rows"]), 2)
        status, data = self._getj(port, "/api/v1/diff/item?page=99")
        self.assertEqual(status, 404)
        self.assertEqual(data["error"], "page_not_found")
        # error contracts
        status, data = self._getj(port, "/api/v1/diff/widget")
        self.assertEqual(status, 400)
        self.assertEqual(data["error"], "unknown_kind")
        status, data = self._getj(port, "/api/v1/diff/item?verdict=bogus")
        self.assertEqual(status, 400)
        self.assertEqual(data["error"], "unknown_verdict")
        status, data = self._getj(port, "/api/v1/diff/item?page_size=0")
        self.assertEqual(status, 400)
        self.assertEqual(data["error"], "invalid_page_size")
        status, data = self._getj(port, "/api/v1/diff/item?page=abc")
        self.assertEqual(status, 400)
        self.assertEqual(data["error"], "invalid_page")

    def test_page_and_api_agree_on_counts(self):
        _, port = self._fresh_server()
        status, html = self._get(port, "/diff?kind=item")
        self.assertEqual(status, 200)
        status, data = self._getj(port, "/api/v1/diff/item")
        self.assertEqual(status, 200)
        counts = artifact_kind_counts(self.fresh_cross)["item"]
        # the kind-view meta line carries the same total the API reports
        self.assertIn(f"<strong>{data['total']:,}</strong>", html)
        self.assertEqual(data["total"], sum(counts.values()))

    def test_nav_links_present(self):
        _, port = self._fresh_server()
        status, body = self._get(port, "/")
        self.assertEqual(status, 200)
        nav = re.search(r'<span class="navlinks">(.*?)</span>', body, re.S)
        self.assertIsNotNone(nav)
        self.assertIn('href="/diff"', nav.group(1))
        self.assertIn('href="/data-releases"', nav.group(1))


if __name__ == "__main__":
    unittest.main()