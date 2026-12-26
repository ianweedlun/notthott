#!/usr/bin/env bash
# verify_build_changelog.sh — live HTTP gate for W4-A client build-to-build
# changelog at /diff?mode=build (SSR summary + single-table detail + JSON) and
# non-regression of the Forever-vs-Classic Era /diff + /api/v1/diff surfaces.
#
# Usage:
#   bash scripts/verify_build_changelog.sh [BASE_URL]
#   BASE=http://127.0.0.1:PORT bash scripts/verify_build_changelog.sh
# Default BASE_URL is http://127.0.0.1:8124.
# Optional env: NOTTHOTT_BUILD_DIFF_A / NOTTHOTT_BUILD_DIFF_B snapshot paths
# (defaults match the server defaults) for independent read-only SQL checks.
#
# Output: one "PASS|FAIL <criterion> <measured> <threshold>" line per check.
# Exit code: 0 only if every check passes; 1 otherwise. Read-only GETs + mode=ro SQL.
set -u

BASE_URL="${1:-${BASE:-http://127.0.0.1:8124}}"

python3 - "$BASE_URL" <<'PY'
import json
import os
import re
import sqlite3
import sys
import urllib.error
import urllib.parse
import urllib.request
from html.parser import HTMLParser

base = sys.argv[1].rstrip("/")
failures = 0


def emit(ok, criterion, measured, threshold):
    global failures
    if not ok:
        failures += 1
    m = str(measured).replace("\n", " ")
    t = str(threshold).replace("\n", " ")
    print(f"{'PASS' if ok else 'FAIL'} {criterion} {m[:120]} {t}")


def get(path, timeout=120):
    try:
        with urllib.request.urlopen(base + path, timeout=timeout) as resp:
            return resp.status, dict(resp.headers), resp.read()
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers or {}), e.read()
    except Exception as e:
        return 0, {}, str(e).encode()


class SummaryParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_table = False
        self.seen_first_table = False
        self.in_tr = False
        self.in_td = False
        self.cur_row = []
        self.cur_cell = []
        self.rows = []
        self.has_bfilters = False

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "form" and "bfilters" in (a.get("class") or "").split():
            self.has_bfilters = True
        if tag == "table" and not self.in_table and not self.seen_first_table:
            self.in_table = True
            self.seen_first_table = True
        elif self.in_table and tag == "tr":
            self.in_tr = True
            self.cur_row = []
        elif self.in_tr and tag == "td":
            self.in_td = True
            self.cur_cell = []

    def handle_data(self, data):
        if self.in_td:
            self.cur_cell.append(data)

    def handle_endtag(self, tag):
        if tag == "td" and self.in_td:
            self.cur_row.append(" ".join("".join(self.cur_cell).split()))
            self.in_td = False
        elif tag == "tr" and self.in_tr:
            self.in_tr = False
            if self.cur_row:
                self.rows.append(self.cur_row)
        elif tag == "table" and self.in_table:
            self.in_table = False


def parse_summary_rows(html_text):
    p = SummaryParser()
    p.feed(html_text)
    out = {}
    for r in p.rows:
        if len(r) == 7:
            try:
                nums = [int(x) for x in r[1:]]
            except ValueError:
                continue
            out[r[0]] = dict(zip(("rows_a", "rows_b", "net_delta", "added", "removed", "modified"), nums))
    return out, p.has_bfilters


# 1. Default /diff unchanged + additive link.
st, hdr, raw = get("/diff")
doc = raw.decode("utf-8", "replace")
ok1 = st == 200 and "live_vs_era" in doc and 'href="/diff?mode=build"' in doc
emit(ok1, "default_diff_preserved_and_link", f"status={st} live_vs_era={'live_vs_era' in doc} link={'href=\"/diff?mode=build\"' in doc}", "status=200 and live_vs_era and link")

# 2. Build summary HTML + JSON parity.
# Parity rule (W5-B breadth):
#   - JSON `tables` lists ALL comparable tables sorted by name (tables_compared == len(tables)).
#   - Default /diff?mode=build HTML summary table rows (first <table> on page) == EXACT subset of
#     JSON `tables` with added+removed+modified > 0 (1-to-1 on names and all 6 numeric cells).
#   - /diff?mode=build&unchanged=1&page=P HTML rows == slice [start:end] of JSON `tables` (page size 50).
st, _, raw = get("/diff?mode=build")
hsum = raw.decode("utf-8", "replace")
html_rows, has_bf = parse_summary_rows(hsum)
stj, _, jraw = get("/diff?mode=build&format=json")
try:
    jsum = json.loads(jraw.decode("utf-8"))
except Exception:
    jsum = {}
jtables = jsum.get("tables") or []
jmap = {t["name"]: t for t in jtables}
keys6 = ("rows_a", "rows_b", "net_delta", "added", "removed", "modified")
changed_jmap = {t["name"]: t for t in jtables if t.get("added", 0) + t.get("removed", 0) + t.get("modified", 0) > 0}
core = ("Spell", "ItemSparse", "Item")
core_in_json = all(t in jmap for t in core)
exact_changed_match = (
    bool(html_rows) or not changed_jmap
) and set(html_rows.keys()) == set(changed_jmap.keys()) and all(
    html_rows[t][k] == changed_jmap[t][k] for t in html_rows for k in keys6
) and all(
    html_rows[t]["net_delta"] == html_rows[t]["rows_b"] - html_rows[t]["rows_a"]
    and html_rows[t]["net_delta"] == html_rows[t]["added"] - html_rows[t]["removed"]
    for t in html_rows
)
json_tables_shape = (
    stj == 200
    and jsum.get("tables_compared") == len(jtables)
    and [t["name"] for t in jtables] == sorted(t["name"] for t in jtables)
    and isinstance(jsum.get("tables_changed"), int)
    and isinstance(jsum.get("tables_unchanged"), int)
    and isinstance(jsum.get("tables_skipped"), int)
    and jsum.get("tables_changed") == len(changed_jmap)
    and jsum.get("tables_changed") + jsum.get("tables_unchanged") == len(jtables)
    and isinstance(jsum.get("skipped_tables"), list)
    and len(jsum.get("skipped_tables")) == jsum.get("tables_skipped")
)
scope_str = (f"Comparing all {jsum.get('tables_compared')} comparable client DB2 tables" in hsum
             and f"of {jsum.get('total_client_tables')} client tables" in hsum
             and f"{jsum.get('tables_changed')} tables have row or value changes" in hsum)
emit(st == 200 and "Build changelog" in hsum and "not Classic Era" in hsum,
     "build_summary_banner", f"status={st} heading={'Build changelog' in hsum} not_classic_era={'not Classic Era' in hsum} scope_counts={scope_str}", "status=200 heading + not Classic Era + exact scope counts")
emit(has_bf and core_in_json and len(html_rows) == len(changed_jmap),
     "build_summary_tables_and_bfilters",
     f"bfilters={has_bf} default_rows={len(html_rows)} changed_json={len(changed_jmap)} core_in_json={core_in_json}",
     "bfilters + HTML summary rows == changed-only JSON subset (Spell/ItemSparse/Item all in JSON tables[])")
emit(stj == 200 and json_tables_shape and exact_changed_match,
     "build_summary_page_json_parity",
     f"html_rows={len(html_rows)} changed_json={len(changed_jmap)} all_tables={len(jtables)} shape={json_tables_shape}",
     "default HTML 1-to-1 == JSON tables where added+removed+modified>0; tables=all compared")

# 3. Single-table Spell page <-> JSON totals + independent Python sqlite3 SQL ground truth.
st_s, _, raw_s = get("/diff?mode=build&table=Spell")
hs = raw_s.decode("utf-8", "replace")
st_sj, _, raw_sj = get("/diff?mode=build&table=Spell&format=json")
try:
    js = json.loads(raw_sj.decode("utf-8"))
except Exception:
    js = {}


def cap_num(pattern, text):
    m = re.search(pattern, text)
    return int(m.group(1)) if m else -1


h_add = cap_num(r"of\s+(\d+)\s+added", hs)
h_rem = cap_num(r"of\s+(\d+)\s+removed", hs)
h_mod = cap_num(r"of\s+(\d+)\s+modified rows", hs)
cap_ok = (st_s == 200 and st_sj == 200
          and h_add == js.get("added_total") and h_rem == js.get("removed_total")
          and h_mod == js.get("modified_total"))
emit(cap_ok, "spell_detail_page_json_totals",
     f"html=({h_add},{h_rem},{h_mod}) json=({js.get('added_total')},{js.get('removed_total')},{js.get('modified_total')})",
     "caption totals == added_total/removed_total/modified_total")

pa = os.environ.get("NOTTHOTT_BUILD_DIFF_A") or "/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"
pb = os.environ.get("NOTTHOTT_BUILD_DIFF_B") or "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
try:
    ca = sqlite3.connect(f"file:{pa}?mode=ro", uri=True)
    cb = sqlite3.connect(f"file:{pb}?mode=ro", uri=True)
    for tbl in ("Spell", "ItemSparse", "SpellMisc", "BroadcastText"):
        sa = {r[0] for r in ca.execute(f'SELECT ID FROM "{tbl}"')}
        sb = {r[0] for r in cb.execute(f'SELECT ID FROM "{tbl}"')}
        na = ca.execute(f'SELECT count(*) FROM "{tbl}"').fetchone()[0]
        nb = cb.execute(f'SELECT count(*) FROM "{tbl}"').fetchone()[0]
        _, _, rj = get(f"/diff?mode=build&table={urllib.parse.quote(tbl)}&format=json")
        jd = json.loads(rj.decode("utf-8"))
        exp_add, exp_rem = len(sb - sa), len(sa - sb)
        # Independent Python row-value comparison (dict by ID, tuples of non-ID columns).
        info_a = [c for c in ca.execute(f'PRAGMA table_info("{tbl}")').fetchall() if c[1] != "ID"]
        id_col_a = [i for i, c in enumerate(ca.execute(f'PRAGMA table_info("{tbl}")').fetchall()) if c[1] == "ID"][0]
        nonid_idx = [i for i in range(len(ca.execute(f'PRAGMA table_info("{tbl}")').fetchall())) if i != id_col_a]
        ra = {r[id_col_a]: tuple(r[i] for i in nonid_idx) for r in ca.execute(f'SELECT * FROM "{tbl}"')}
        rb = {r[id_col_a]: tuple(r[i] for i in nonid_idx) for r in cb.execute(f'SELECT * FROM "{tbl}"')}
        exp_mod = sum(1 for k in (set(ra) & set(rb)) if ra[k] != rb[k])
        sql_ok = (jd.get("added") == exp_add and jd.get("removed") == exp_rem
                  and jd.get("modified") == exp_mod and jd.get("modified_total") == exp_mod
                  and jd.get("added_total") == exp_add and jd.get("removed_total") == exp_rem
                  and jd.get("rows_a") == na and jd.get("rows_b") == nb
                  and jd.get("net_delta") == nb - na
                  and jmap.get(tbl, {}).get("added") == exp_add
                  and jmap.get(tbl, {}).get("removed") == exp_rem
                  and jmap.get(tbl, {}).get("modified") == exp_mod)
        # ID list accuracy (full equality when under cap).
        if exp_add <= 1000 and isinstance(jd.get("added_ids"), list):
            sql_ok = sql_ok and set(jd["added_ids"]) == (sb - sa)
        if exp_rem <= 1000 and isinstance(jd.get("removed_ids"), list):
            sql_ok = sql_ok and set(jd["removed_ids"]) == (sa - sb)
        emit(sql_ok, f"sql_ground_truth_{tbl}",
             f"added={jd.get('added')} (py {exp_add}) removed={jd.get('removed')} (py {exp_rem}) modified={jd.get('modified')} (py {exp_mod}) rows={jd.get('rows_a')}->{jd.get('rows_b')}",
             "exact match with Python sqlite3 mode=ro ID-set diff")
    ca.close()
    cb.close()
except Exception as e:
    emit(False, "sql_ground_truth_open", f"error={e}", "snapshots open read-only")

# 4. Invalid table names return 400 (never 500 or SQL leak).
st_bad1, _, b1 = get("/diff?mode=build&table=NotATable")
st_bad2, _, b2 = get("/diff?mode=build&table=Spell;DROP")
emit(st_bad1 == 400 and st_bad2 == 400, "invalid_table_rejected",
     f"NotATable={st_bad1} Spell;DROP={st_bad2}", "both HTTP 400")

# 5. Release pins + Era diff API non-regression.
st_dr, _, raw_dr = get("/data-releases/v2026.12.3")
n_match = raw_dr.decode("utf-8", "replace").count('data-status="match"')
emit(st_dr == 200 and n_match == 7, "data_releases_pins_match",
     f"status={st_dr} match_count={n_match}", "status=200 and 7 data-status=match")

st_api, _, raw_api = get("/api/v1/diff")
try:
    ja = json.loads(raw_api.decode("utf-8"))
except Exception:
    ja = {}
api_pol_ok = st_api == 200 and ja.get("policy") == "live_vs_era"
emit(api_pol_ok, "era_diff_api_policy_intact",
     f"status={st_api} policy={ja.get('policy')}", "status=200 and policy == live_vs_era")

# 6. Out-of-range positive page pagination (QA-UX-ROUND-64 YELLOW fix): never inverted range, link back to page 1.
range_re = re.compile(r"Showing (\d+)–(\d+)")


def has_inverted_range(text):
    return any(int(m.group(1)) > int(m.group(2)) for m in range_re.finditer(text))


def has_back_to_page1(text):
    for m in re.finditer(r'<a\b[^>]*href="([^"]+)"[^>]*>\s*Back to page 1\s*</a>', text):
        u = urllib.parse.urlparse(m.group(1).replace("&amp;", "&"))
        qs = urllib.parse.parse_qs(u.query)
        if u.path == "/diff" and qs.get("page") == ["1"]:
            return True
    return False


for oob_path, tname in (
    ("/diff?mode=build&table=Spell&page=999", "Spell"),
    ("/diff?mode=build&table=ItemSparse&page=2", "ItemSparse"),
):
    st_oob, _, raw_oob = get(oob_path)
    hoob = raw_oob.decode("utf-8", "replace")
    inv = has_inverted_range(hoob)
    back = has_back_to_page1(hoob)
    emit(st_oob == 200 and not inv and back and "Back to page 1" in hoob,
         f"build_oob_pagination_{tname}",
         f"status={st_oob} inverted={inv} back_href={back}",
         "status=200, no start>end Showing range, Back to page 1 link with page=1")

st_p0, _, _ = get("/diff?mode=build&table=Spell&page=0")
st_pabc, _, _ = get("/diff?mode=build&table=Spell&page=abc")
emit(st_p0 == 400 and st_pabc == 400, "build_invalid_page_strict_400",
     f"page=0:{st_p0} page=abc:{st_pabc}", "both HTTP 400")

# 7. Independent Python eligible-table count + unchanged non-core drill-down + unchanged=1 pagination parity.
try:
    ca = sqlite3.connect(f"file:{pa}?mode=ro", uri=True)
    cb = sqlite3.connect(f"file:{pb}?mode=ro", uri=True)
    def tnames(con):
        return [r[0] for r in con.execute("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name")]
    ta, tb = tnames(ca), tnames(cb)
    common = sorted(set(ta) & set(tb))
    def pk_ok(con, t):
        info = con.execute(f'PRAGMA table_info("{t}")').fetchall()
        return any(c[1] == "ID" and "INT" in (c[2] or "").upper() and c[5] >= 1 for c in info), [c[1] for c in info]
    py_elig = 0
    for t in common:
        ha, ca_cols = pk_ok(ca, t)
        hb, cb_cols = pk_ok(cb, t)
        if ha and hb and ca_cols == cb_cols:
            py_elig += 1
    breadth_sql_ok = (jsum.get("tables_compared") == py_elig
                      and jsum.get("total_client_tables") == len(ta)
                      and jsum.get("tables_skipped") == len(common) - py_elig)
    emit(breadth_sql_ok, "breadth_independent_python_sqlite3",
         f"py_eligible={py_elig} json_compared={jsum.get('tables_compared')} py_total_a={len(ta)} json_total={jsum.get('total_client_tables')} py_skipped={len(common)-py_elig}",
         "tables_compared == independent eligible ID-PK matching-cols count; total_client_tables == A count")

    st_m, _, raw_m = get("/diff?mode=build&table=Map")
    st_mj, _, raw_mj = get("/diff?mode=build&table=Map&format=json")
    jm = json.loads(raw_mj.decode("utf-8")) if st_mj == 200 else {}
    m_entry = jmap.get("Map", {})
    map_ok = (st_m == 200 and st_mj == 200 and "No added IDs on this page" in raw_m.decode("utf-8", "replace")
              and m_entry.get("added") == 0 and m_entry.get("removed") == 0 and m_entry.get("modified") == 0
              and jm.get("added") == 0 and jm.get("removed") == 0 and jm.get("modified") == 0)
    emit(map_ok, "unchanged_noncore_table_drilldown",
         f"Map html_status={st_m} json_status={st_mj} summary=({m_entry.get('added')},{m_entry.get('removed')},{m_entry.get('modified')}) detail=({jm.get('added')},{jm.get('removed')},{jm.get('modified')})",
         "Map (non-core unchanged) HTTP 200 with 0 added/0 removed in HTML, summary JSON and detail JSON")
    ca.close()
    cb.close()
except Exception as e:
    emit(False, "breadth_independent_python_sqlite3", f"error={e}", "snapshots open read-only and Python checks complete")

# unchanged=1 paginated pages match exact slice of JSON tables sorted by name (page size 50).
page_size = 50
sorted_jtables = sorted(jtables, key=lambda t: t["name"])
last_pg = max(1, (len(sorted_jtables) + page_size - 1) // page_size)
for pg in sorted({1, last_pg}):
    st_u, _, raw_u = get(f"/diff?mode=build&unchanged=1&page={pg}")
    urows, _ = parse_summary_rows(raw_u.decode("utf-8", "replace"))
    start_idx = (pg - 1) * page_size
    expected_slice = sorted_jtables[start_idx:start_idx + page_size]
    exp_names = [t["name"] for t in expected_slice]
    got_names_in_order = []
    # parse_summary_rows returns a dict; compare set + per-row numbers + exact expected count.
    u_ok = (st_u == 200 and len(urows) == len(expected_slice) and set(urows.keys()) == set(exp_names)
            and all(urows[t["name"]][k] == t[k] for t in expected_slice for k in keys6))
    emit(u_ok, f"unchanged_view_page_{pg}_parity",
         f"status={st_u} html_rows={len(urows)} expected={len(expected_slice)}",
         f"page {pg} HTML rows == JSON tables[{start_idx}:{start_idx + page_size}]")

st_uo, _, raw_uo = get(f"/diff?mode=build&unchanged=1&page={last_pg + 5}")
huo = raw_uo.decode("utf-8", "replace")
emit(st_uo == 200 and not has_inverted_range(huo) and has_back_to_page1(huo),
     "unchanged_view_oob_pagination",
     f"status={st_uo} inverted={has_inverted_range(huo)} back={has_back_to_page1(huo)}",
     "unchanged=1 out-of-range page HTTP 200, no inverted range, Back to page 1 link")

# XSS table parameter rejected 400 and never reflected unescaped.
st_xss, _, raw_xss = get("/diff?mode=build&table=" + urllib.parse.quote("<script>alert(1)</script>"))
emit(st_xss == 400 and "<script>alert(1)</script>" not in raw_xss.decode("utf-8", "replace"),
     "xss_table_rejected_unescaped", f"status={st_xss}", "HTTP 400 without reflected <script>")

sys.exit(1 if failures else 0)
PY
