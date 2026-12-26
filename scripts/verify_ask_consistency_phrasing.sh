#!/usr/bin/env bash
# verify_ask_consistency_phrasing.sh — live HTTP gate for QA-61 Ask W3-C:
# Polestar-only / sentinel-only map_locate withheld-point consistency, singular
# vs plural grammar and true source-layer trace, dungeon.entrance paraphrase
# routing parity (what is the entrance to X [?] == where is the entrance to X?),
# and capped map main headline naming BOTH shown and total counts.
#
# Usage:
#   bash scripts/verify_ask_consistency_phrasing.sh [BASE_URL]
#   BASE=http://127.0.0.1:PORT bash scripts/verify_ask_consistency_phrasing.sh
# Default BASE_URL is http://127.0.0.1:8124. Read-only GET probes only.
#
# Output: one "PASS|FAIL <criterion> <measured> <threshold>" line per check.
# Exit code: 0 only if every check passes; 1 otherwise.
set -u

BASE_URL="${1:-${BASE:-http://127.0.0.1:8124}}"

python3 - "$BASE_URL" <<'PY'
import html
import json
import re
import sys
import urllib.error
import urllib.parse
import urllib.request

base = sys.argv[1].rstrip("/")
failures = 0


def emit(ok, criterion, measured, threshold):
    global failures
    if not ok:
        failures += 1
    m = str(measured).replace("\n", " ")
    print(f"{'PASS' if ok else 'FAIL'} {criterion} {m[:110]} {threshold}")


def get(path):
    try:
        with urllib.request.urlopen(base + path, timeout=30) as resp:
            return resp.status, resp.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()
    except Exception as e:
        return 0, str(e).encode()


def ask_json(q):
    st, raw = get("/api/v1/ask?" + urllib.parse.urlencode({"q": q}))
    if st != 200:
        return st, {}
    try:
        return st, json.loads(raw.decode("utf-8"))
    except Exception:
        return st, {}


def ask_html(q):
    st, raw = get("/ask?" + urllib.parse.urlencode({"q": q}))
    return st, raw.decode("utf-8", "replace")


def view_points(doc):
    v = doc.get("view") or {}
    return [p for lay in (v.get("layers") or []) for p in (lay.get("points") or [])]


# 1. Dungeon entrance paraphrase parity (no trailing '?' normalized).
q_what = "what is the entrance to Deadmines"
q_where = "where is the entrance to Deadmines?"
st_w, d_what = ask_json(q_what)
st_b, d_base = ask_json(q_where)
ok_para = (
    st_w == 200 and st_b == 200
    and d_what.get("status") == "answered" and d_base.get("status") == "answered"
    and d_what.get("intent") == "dungeon.entrance"
    and d_what.get("intent") == d_base.get("intent")
)
emit(ok_para, "paraphrase_entrance_status_intent",
     f"http={st_w}/{st_b} status={d_what.get('status')} intent={d_what.get('intent')} base_intent={d_base.get('intent')}",
     "http=200 answered intent=dungeon.entrance match_base")
ok_pbody = d_what.get("main") == d_base.get("main") and d_what.get("body") == d_base.get("body") and bool(d_what.get("main"))
emit(ok_pbody, "paraphrase_entrance_main_body_parity",
     f"main_eq={d_what.get('main') == d_base.get('main')} body_eq={d_what.get('body') == d_base.get('body')}",
     "main_and_body_identical")
st_pw, html_w = ask_html(q_what)
esc_main = html.escape(d_base.get("main") or "")
emit(st_pw == 200 and (esc_main in html_w if esc_main else "Deadmines" in html_w),
     "paraphrase_entrance_html_200", f"http={st_pw}", "http=200_and_matching_entrance_copy")

# 2. Polestar-only yard NPCs: uniform map_zone_not_found + withheld note + polestar layer trace + 0 drawn.
polestar_cases = [
    ("where is Riding Wolf (Winter)", 1),
    ("where is Groundskeeper Lomar", 1),
    ("where is Riding Horse (White Stallion)", 3),
    ("where is npc 219", 1),
]
for q, want_yards in polestar_cases:
    st, d = ask_json(q)
    tag = re.sub(r"[^a-z0-9]+", "_", q.lower()).strip("_")
    body = d.get("body") or ""
    if want_yards == 1:
        note_ok = ("1 world-yard source point withheld from map projection" in body
                   and "1 world-yard source points withheld" not in body)
        gram_thr = "1 world-yard source point (no 1 ... points)"
    else:
        note_ok = f"{want_yards} world-yard source points withheld from map projection" in body
        gram_thr = f"{want_yards} world-yard source points"
    trace_layers = [t for t in (d.get("trace") or []) if t.startswith("layers ·")]
    trace_txt = " | ".join(trace_layers)
    n_pts = len(view_points(d))
    ok_j = (
        st == 200 and d.get("status") == "not_found" and d.get("intent") == "map_locate"
        and d.get("reason") == "map_zone_not_found" and note_ok and n_pts == 0
        and "world:polestar" in trace_txt and "world:questie" not in trace_txt
    )
    emit(ok_j, f"polestar_json_{tag}",
         f"http={st} status={d.get('status')} reason={d.get('reason')} pts={n_pts} note_ok={int(note_ok)} trace={trace_txt.replace(' ', '_')[:40]}",
         f"reason=map_zone_not_found {gram_thr} polestar_layer pts=0")
    hs, htxt = ask_html(q)
    circles = len(re.findall(r"<circle\b", htxt))
    emit(hs == 200 and circles == 0 and ("world-yard source point" in htxt) and ("withheld" in htxt),
         f"polestar_html_{tag}", f"http={hs} circles={circles} note={'world-yard source point' in htxt}", "http=200 circles=0 withheld_note")

# Nonexistent-name control stays place_not_found with NO fake withheld note.
st_n, dn = ask_json("where is ZxqwertyNonexistentNpc123")
nb = dn.get("body") or ""
emit(st_n == 200 and dn.get("status") == "not_found" and dn.get("reason") == "place_not_found"
     and "withheld" not in nb and "sentinel" not in nb and dn.get("view") is None,
     "nonexistent_place_not_found_control",
     f"http={st_n} reason={dn.get('reason')} withheld_in_body={int('withheld' in nb)}",
     "reason=place_not_found withheld_in_body=0")

# 3. Sentinel-only NPC: 0 circles, map_zone_not_found and explicit sentinel note.
st_s, ds = ask_json("where is Defias Miner")
sb = ds.get("body") or ""
s_pts = len(view_points(ds))
emit(st_s == 200 and ds.get("status") == "not_found" and ds.get("reason") == "map_zone_not_found"
     and "sentinel (-1,-1) or out-of-range source point" in sb and s_pts == 0,
     "sentinel_only_json_defias_miner",
     f"http={st_s} reason={ds.get('reason')} pts={s_pts} sentinel_note={int('sentinel (-1,-1)' in sb)}",
     "reason=map_zone_not_found pts=0 sentinel_note=1")
hs_s, hs_html = ask_html("where is Defias Miner")
emit(hs_s == 200 and len(re.findall(r"<circle\b", hs_html)) == 0 and "sentinel (-1,-1)" in hs_html,
     "sentinel_only_html_defias_miner",
     f"http={hs_s} circles={len(re.findall(r'<circle\b', hs_html))} note={int('sentinel (-1,-1)' in hs_html)}",
     "http=200 circles=0 sentinel_note=1")

# 4. Capped headline: main explicitly states shown AND total matching view.layers counts,
#    HTML circles == shown and table body rows == shown.
q_cap = "where is Scourge Invasion Minion, finder"
st_c, dc = ask_json(q_cap)
v = dc.get("view") or {}
lays = v.get("layers") or []
shown_sum = sum(int(l.get("shown") or 0) for l in lays)
total_sum = sum(int(l.get("total") or 0) for l in lays)
main_c = dc.get("main") or ""
ok_mc = (
    st_c == 200 and dc.get("status") == "answered" and len(lays) > 0
    and shown_sum > 0 and shown_sum < total_sum
    and f"{shown_sum} of {total_sum}" in main_c
    and str(shown_sum) in main_c and str(total_sum) in main_c
)
emit(ok_mc, "capped_main_shown_and_total",
     f"shown={shown_sum} total={total_sum} pair_in_main={int(f'{shown_sum} of {total_sum}' in main_c)} main={main_c[:50].replace(' ', '_')}",
     f"main contains '{shown_sum} of {total_sum}' (shown<total)")
hs_c, hc = ask_html(q_cap)
circles_c = len(re.findall(r"<circle\b", hc))
tbodies = re.findall(r"<tbody[^>]*>(.*?)</tbody>", hc, re.S)
trows_c = sum(len(re.findall(r"<tr\b", tb)) for tb in tbodies)
esc_main_c = html.escape(main_c)
emit(hs_c == 200 and circles_c == shown_sum and trows_c == shown_sum and esc_main_c in hc,
     "capped_html_circles_rows_match_shown",
     f"http={hs_c} circles={circles_c} tbody_rows={trows_c} main_in_html={int(esc_main_c in hc)}",
     f"circles=={shown_sum} rows=={shown_sum} main_in_html=1")

# Bonus phrasing wired to existing area intent (non-stealing control for zone locate).
st_q, dq = ask_json("where are the quests in Westfall")
emit(st_q == 200 and dq.get("status") == "answered" and dq.get("intent") == "area",
     "where_quests_westfall_area_intent", f"http={st_q} status={dq.get('status')} intent={dq.get('intent')}", "answered intent=area")

sys.exit(1 if failures else 0)
PY
