#!/usr/bin/env bash
# verify_d3_ask_views.sh — probes Q1 RED-3 / RED-4 (D3) acceptance on a live
# Go head + PostgreSQL statement-model DB.
#
# Usage:
#   BASE=http://127.0.0.1:8123 \
#   DSN="dbname=oracle_v2 user=notthott host=/var/run/postgresql" \
#   [PID=<go pid>] [BIN=/path/to/notthott-go] \
#   scripts/verify_d3_ask_views.sh
#
# Checks:
#   C1 FD delta 0 over 100 /api/v1/ask requests (fixed client pool / lazy ask
#      pool; no per-request SQLite or conn leak; sqlite_fds=0).
#   C2 /api/v1/ask and /ask agree on all 105 typed-view/area/rare/reputation
#      rows: no "More detail needed", view non-null for answered/partial,
#      HTML has no Go pointers/heap addresses or map[...] dumps, typed views
#      render SVG/markup (locate/chain/route/rare) or their tables (area).
#   C3 Go eval asserts expected_view_* and passes 302/302 live.
#   C4 rebuilt statement-model DB matches the D3 canonical reprohash, counts,
#      provenance/conflict gates and the cookbook recorded baseline.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASE="${BASE:-http://127.0.0.1:8123}"
DSN="${DSN:-dbname=oracle_v2 user=notthott host=/var/run/postgresql}"
PORT="$(printf '%s' "$BASE" | sed -E 's#.*:([0-9]+).*#\1#')"
PSQL=(psql "$DSN" -At -F '|' -v ON_ERROR_STOP=1)
OVERALL=0
WANT_HASH="f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10"

fail() { echo "FAIL $1"; OVERALL=1; }
pass() { echo "PASS $1"; }

# --- C1: FD delta 0 over 100 /api/v1/ask requests -----------------------------
PID="${PID:-$(pgrep -f "notthott.*serve.*:${PORT}" | head -1 || true)}"
if [[ -z "$PID" || ! -d "/proc/$PID/fd" ]]; then
  fail "C1.0 go_pid pid=${PID:-none} (cannot inspect /proc/<pid>/fd for port $PORT)"
else
  fd_count() { ls "/proc/$PID/fd" 2>/dev/null | wc -l | tr -d ' '; }
  # Warm the ask pool so the measurement is steady-state (no first-use conns).
  for q in "Stormwind+reputation" "where+is+Chef+Grual%3F"; do
    for _ in 1 2 3 4 5; do curl -sf -m 20 -o /dev/null "$BASE/api/v1/ask?q=$q" || true; done
  done
  sleep 0.3
  fd_before=$(fd_count)
  i=0
  while [[ $i -lt 100 ]]; do
    for q in \
      "Stormwind+reputation" \
      "what+chain+leads+to+quest+240" \
      "where+is+Chef+Grual%3F" \
      "how+much+is+the+flight+from+Stormwind+to+Ironforge%3F" \
      "rare+mobs+in+Duskwood" \
      "What+quests+are+in+Duskwood%3F" \
      "where+does+item+2589+drop%3F" \
      "who+teaches+Divine+Shield+rank+2%3F" \
      "who+sells+coarse+thread%3F" \
      "what+level+should+I+be+for+Uldaman%3F"; do
      [[ $i -ge 100 ]] && break
      curl -sf -m 20 -o /dev/null "$BASE/api/v1/ask?q=$q" || fail "C1.1 request failed: $q"
      i=$((i + 1))
    done
  done
  sleep 0.5
  fd_after=$(fd_count)
  delta=$((fd_after - fd_before))
  if [[ "$delta" -eq 0 ]]; then
    pass "C1.1 FD delta 0 over 100 asks (before=$fd_before after=$fd_after)"
  else
    fail "C1.1 FD delta=$delta over 100 asks (before=$fd_before after=$fd_after)"
  fi
  sqlite_fds=$(ls -l "/proc/$PID/fd" 2>/dev/null | grep -c "\.sqlite" || true)
  legacy=$(ls -l "/proc/$PID/fd" 2>/dev/null | grep -E "oracle-v1\.4|world-questie|rare-annotation|wowf-1\.60\.1" || true)
  if [[ "$sqlite_fds" == "0" && -z "$legacy" ]]; then
    pass "C1.2 sqlite_fds=0 and no legacy held-export fds (pid $PID)"
  else
    fail "C1.2 sqlite_fds=$sqlite_fds legacy=${legacy:-none}"
  fi
fi

# --- C2: /api/v1/ask and /ask agree on the 105 typed-view rows ----------------
python3 - "$BASE" "$ROOT" <<'PY' || OVERALL=1
import csv, glob, html, json, sys, urllib.parse, urllib.request, re

base, root = sys.argv[1], sys.argv[2]
ints = {"area", "map_locate", "chain", "dungeon.level", "route_flight", "npc.rare",
        "item.sources", "reputation", "vendors.sold_by", "item_set", "diff",
        "trainers.taught_by", "unknown"}
rows = []
for f in sorted(glob.glob(root + "/toolkit/validation/ask-eval-*.csv")):
    for i, r in enumerate(csv.DictReader(open(f, encoding="utf-8")), 2):
        if r.get("intent") in ints and not r.get("chain") and not r.get("setup"):
            rows.append((f.split("/")[-1], i, r))

bad = []
ptr = re.compile(r"0x[0-9a-f]{6,}")
graphic = {"area": ["area-table"], "map": ["locate-svg", "locate-pin", "zone-pin"],
           "route": ["route-svg", "route-map"], "chain": ["chain-svg", "chain-dag"],
           "rare": ["rare-svg"]}
for fn, i, r in rows:
    q = r["query"]
    try:
        with urllib.request.urlopen(base + "/api/v1/ask?q=" + urllib.parse.quote(q), timeout=30) as resp:
            api = json.loads(resp.read().decode())
        with urllib.request.urlopen(base + "/ask?q=" + urllib.parse.quote(q), timeout=30) as resp:
            page = resp.read().decode()
    except Exception as exc:  # noqa: BLE001
        bad.append((fn, i, q, "fetch_error", str(exc)))
        continue
    st = api.get("status")
    if st in ("answered", "partial"):
        if not api.get("main") or "More detail needed" in api.get("main", "") or "More detail needed" in (api.get("body") or ""):
            bad.append((fn, i, q, "more_detail_needed", api.get("main")))
        if api.get("view") is None:
            bad.append((fn, i, q, "view_null", st))
        # API claim must be present in the HTML page (compare on unescaped text).
        html_text = html.unescape(page)
        if api.get("main") and api["main"] not in html_text:
            bad.append((fn, i, q, "html_main_mismatch", api.get("main")))
        vk = (api.get("view") or {}).get("kind")
        toks = graphic.get(vk, [])
        if r.get("expected_status") in ("answered", "partial"):
            for tok in toks:
                if tok not in page:
                    bad.append((fn, i, q, "html_missing_markup", vk, tok))
        if vk == "rare" and (api.get("view") or {}).get("rows"):
            if "zone-pin" not in page:
                bad.append((fn, i, q, "html_missing_markup", "rare", "zone-pin"))
    if ptr.search(page):
        bad.append((fn, i, q, "html_go_pointer", ptr.search(page).group(0)))
    if "map[" in page:
        bad.append((fn, i, q, "html_go_map_dump"))
    if "0xc0" in page:
        bad.append((fn, i, q, "html_heap_address"))

if bad:
    print(f"FAIL C2.1-C2.4 typed-view agreement: {len(bad)} problem(s) across {len(rows)} rows")
    for b in bad[:25]:
        print("  ", b)
    sys.exit(1)
print(f"PASS C2.1 API/HTML agree on {len(rows)} rows: no pending view, no 'More detail needed'")
print("PASS C2.2 HTML has no Go pointers/heap addresses/map[...] dumps")
print("PASS C2.3 typed views render graphic markup (locate/route/chain/rare) and area tables")
print("PASS C2.4 view kinds present for every answered/partial typed-view row")
PY

# --- C3: Go eval asserts expected_view_* and passes 302/302 live --------------
eval_out=$( (cd "$ROOT/head" && NOTTHOTT_DSN="$DSN" go test ./internal/askengine \
  -run TestAskEvalAll302Live -v -count=1 2>&1 || true) | grep -E "ASK EVAL ALL 302 LIVE PG|FAIL|^ok|no test files" | tail -8 || true)
if printf '%s' "$eval_out" | grep -q "ASK EVAL ALL 302 LIVE PG: total=302 pass=302 fail=0"; then
  pass "C3.1 ask eval 302/302 live with expected_view_*/expected_area_*/expected_rare_* asserted"
else
  fail "C3.1 ask eval (got: $eval_out)"
fi
if grep -q "expected_view_kind" "$ROOT/head/internal/askengine/eval_test.go"; then
  pass "C3.2 eval_test.go asserts expected_view_* columns"
else
  fail "C3.2 eval_test.go missing expected_view_* assertions"
fi

# --- C4: rebuild/reprohash recorded + provenance/conflict gates intact --------
counts=$("${PSQL[@]}" -c "SELECT (SELECT count(*) FROM entities), (SELECT count(*) FROM statements), (SELECT count(*) FROM qualifiers);")
if [[ "$counts" == "171192|713466|5560" ]]; then
  pass "C4.1 counts entities=171192 statements=713466 qualifiers=5560"
else
  fail "C4.1 counts=$counts (want 171192|713466|5560)"
fi
mapping=$("${PSQL[@]}" -c "SELECT coalesce(string_agg(layer||'='||target_build, ',' ORDER BY layer), '') FROM (SELECT DISTINCT layer, target_build FROM statements WHERE layer IN ('world:questie','world:polestar','world:eglink','annot:cjber')) t;")
if [[ "$mapping" == "annot:cjber=1.60.1.71542,world:eglink=1.60.1.71542,world:polestar=1.60.1.71346,world:questie=1.60.1.69893" ]]; then
  pass "C4.2 import layer/build mapping exact"
else
  fail "C4.2 layer/build mapping=$mapping"
fi
conflict=$("${PSQL[@]}" -c "
SELECT count(*) || '|' ||
       count(*) FILTER (WHERE w.layer IS NOT NULL AND (q.value_json #>> '{}') <> w.layer) || '|' ||
       count(*) FILTER (WHERE w.layer IS NULL)
FROM qualifiers q
JOIN statements s ON s.guid = q.guid
LEFT JOIN v_field_provenance w ON w.kind=s.kind AND w.entity_id=s.entity_id AND w.property=s.property
WHERE q.qualifier='conflict_with_layer';")
if [[ "$conflict" == "5560|0|0" ]]; then
  pass "C4.3 conflict_qualifiers=5560 contradict=0 no_winner=0 (D1/D2 gate intact)"
else
  fail "C4.3 conflict ledger=$conflict (want 5560|0|0)"
fi
zgeom=$("${PSQL[@]}" -c "SELECT count(*) FROM statements WHERE kind='zone' AND property IN ('region_0','region_1','region_3','region_4','parent_uimap_id','continent_uimap_id','continent_uimap_name','continent_region_0','continent_region_1','continent_region_3','continent_region_4');")
if [[ "$zgeom" == "5630" ]]; then
  pass "C4.4 zone geometry statements=5630 (region boxes, parents, continent frames)"
else
  fail "C4.4 zone geometry statements=$zgeom (want 5630)"
fi
repro=$( (cd "$ROOT/head" && go run ./cmd/notthott reprohash --dsn "$DSN" 2>/dev/null) | python3 -c 'import json,sys; print(json.load(sys.stdin).get("reprohash",""))' 2>/dev/null || true)
if [[ "$repro" == "$WANT_HASH" ]]; then
  pass "C4.5 reprohash --dsn = $WANT_HASH"
else
  fail "C4.5 reprohash=$repro (want $WANT_HASH)"
fi
cook=$(curl -sf "$BASE/data-releases/cookbook" || true)
cook_state=$(printf '%s' "$cook" | python3 -c '
import re, sys
h = sys.stdin.read()
m1 = re.search(r"Recorded baseline reprohash[^<]*</span>\s*<code[^>]*>([0-9a-f]{64})</code>", h)
m2 = re.search(r"Live reprohash:</span>\s*<code[^>]*>([0-9a-f]{64})</code>", h)
print((m1.group(1) if m1 else "") + " " + (m2.group(1) if m2 else ""))
' 2>/dev/null || echo "err err")
if [[ "$cook_state" == "$WANT_HASH $WANT_HASH" ]]; then
  pass "C4.6 cookbook recorded baseline == live reprohash == $WANT_HASH"
else
  fail "C4.6 cookbook reprohash baseline/live=$cook_state (want $WANT_HASH $WANT_HASH)"
fi

if [[ "$OVERALL" -eq 0 ]]; then
  echo "verify_d3_ask_views: ALL PASS"
else
  echo "verify_d3_ask_views: FAILURES"
fi
exit "$OVERALL"
