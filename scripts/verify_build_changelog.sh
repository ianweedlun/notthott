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


def get(path, timeout=60):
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
st, _, raw = get("/diff?mode=build")
hsum = raw.decode("utf-8", "replace")
html_rows, has_bf = parse_summary_rows(hsum)
stj, _, jraw = get("/diff?mode=build&format=json")
try:
    jsum = json.loads(jraw.decode("utf-8"))
except Exception:
    jsum = {}
jmap = {t["name"]: t for t in jsum.get("tables") or []}
core = ("Spell", "ItemSparse", "Item")
present = all(t in html_rows and t in jmap for t in core)
parity = present and all(
    html_rows[t][k] == jmap[t][k]
    for t in core
    for k in ("rows_a", "rows_b", "net_delta", "added", "removed", "modified")
)
all_parity = bool(html_rows) and set(html_rows.keys()) <= set(jmap.keys()) and all(
    html_rows[t][k] == jmap[t][k]
    for t in html_rows
    for k in ("rows_a", "rows_b", "net_delta", "added", "removed", "modified")
)
emit(st == 200 and "Build changelog" in hsum and "not Classic Era" in hsum,
     "build_summary_banner", f"status={st} heading={'Build changelog' in hsum} not_classic_era={'not Classic Era' in hsum}", "status=200 heading + not Classic Era")
emit(has_bf and present, "build_summary_tables_and_bfilters",
     f"bfilters={has_bf} rows_present={sorted(k for k in core if k in html_rows)}", "bfilters + Spell/ItemSparse/Item rows")
emit(stj == 200 and parity and all_parity, "build_summary_page_json_parity",
     f"checked_tables={len(html_rows)} spell={html_rows.get('Spell')}", "all HTML row numbers == JSON tables[]")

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
    for tbl in ("Spell", "ItemSparse"):
        sa = {r[0] for r in ca.execute(f'SELECT ID FROM "{tbl}"')}
        sb = {r[0] for r in cb.execute(f'SELECT ID FROM "{tbl}"')}
        na = ca.execute(f'SELECT count(*) FROM "{tbl}"').fetchone()[0]
        nb = cb.execute(f'SELECT count(*) FROM "{tbl}"').fetchone()[0]
        _, _, rj = get(f"/diff?mode=build&table={urllib.parse.quote(tbl)}&format=json")
        jd = json.loads(rj.decode("utf-8"))
        exp_add, exp_rem = len(sb - sa), len(sa - sb)
        sql_ok = (jd.get("added") == exp_add and jd.get("removed") == exp_rem
                  and jd.get("added_total") == exp_add and jd.get("removed_total") == exp_rem
                  and jd.get("rows_a") == na and jd.get("rows_b") == nb
                  and jd.get("net_delta") == nb - na)
        # ID list accuracy (full equality when under cap).
        if exp_add <= 1000 and isinstance(jd.get("added_ids"), list):
            sql_ok = sql_ok and set(jd["added_ids"]) == (sb - sa)
        if exp_rem <= 1000 and isinstance(jd.get("removed_ids"), list):
            sql_ok = sql_ok and set(jd["removed_ids"]) == (sa - sb)
        emit(sql_ok, f"sql_ground_truth_{tbl}",
             f"added={jd.get('added')} (py {exp_add}) removed={jd.get('removed')} (py {exp_rem}) rows={jd.get('rows_a')}->{jd.get('rows_b')}",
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

sys.exit(1 if failures else 0)
PY
