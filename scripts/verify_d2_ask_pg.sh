#!/usr/bin/env bash
# verify_d2_ask_pg.sh — probes Q1 RED-2 / D2 acceptance on a live head + PG DB.
#
# Usage:
#   BASE=http://127.0.0.1:8123 \
#   DSN="dbname=oracle_v2 user=notthott host=/var/run/postgresql" \
#   PID=<go pid> [BIN=/path/to/notthott-go] \
#   scripts/verify_d2_ask_pg.sh
#
# Features:
#   C1 no legacy SQLite file descriptors in the Go process after probing every
#      ask intent (oracle-v1.4 / world-questie / rare-annotation /
#      wowf-1.60.1.71542); the ask engine opens no SQLite file at runtime.
#   C2 /ask "Stormwind reputation" conflict_count 658 and rep_quest_count 700,
#      matching /api/v1/factions/72 (658/700) — no 612/700 split.
#   C3 the /api/v1/ask envelope surfaces source layer/build (provenance +
#      layers + build.version/build_key 2544a6cb…); no stale wowf-1.60.1.71542
#      or client-71542 attribution.
#   C4 cookbook rebuild/reprohash recorded and matching; D1 conflict/provenance
#      gates intact; the ask-support statement kinds the rebuild adds are present.
#   C7 reputation-consistency: /ask and /api/v1/ask "Stormwind reputation"
#      headline == body == table == view.alt == view.gaps == drawer count (658).
set -euo pipefail

BASE="${BASE:-http://127.0.0.1:8123}"
DSN="${DSN:-dbname=oracle_v2 user=notthott host=/var/run/postgresql}"
PORT="$(printf '%s' "$BASE" | sed -E 's#.*:([0-9]+).*#\1#')"
PSQL=(psql "$DSN" -At -F '|' -v ON_ERROR_STOP=1)
OVERALL=0
WANT_HASH="6616b591a676a53e56917f65495a319be3a0df52f268d5143c02a0e9021e40b1"

fail() { echo "FAIL $1"; OVERALL=1; }
pass() { echo "PASS $1"; }

# --- C1: no legacy SQLite fds in the serving Go process -----------------------
PID="${PID:-$(pgrep -f "notthott-go.*serve.*:${PORT}" | head -1 || true)}"
if [[ -z "$PID" || ! -d "/proc/$PID/fd" ]]; then
  fail "C1.0 go_pid pid=${PID:-none} (cannot inspect /proc/<pid>/fd for port $PORT)"
else
  # Probe one query per ask intent that used to read the held SQLite exports.
  for q in \
    "Stormwind+reputation" \
    "what+chain+leads+to+quest+240" \
    "how+much+is+the+flight+from+Stormwind+to+Ironforge%3F" \
    "where+is+Chef+Grual%3F" \
    "rare+mobs+in+Duskwood" \
    "where+does+item+14047+drop%3F" \
    "who+teaches+Divine+Shield+rank+2%3F" \
    "Best+plate+chest+for+level+40." \
    "What+is+the+description+of+item+208424%3F"; do
    curl -sf -m 20 -o /dev/null "$BASE/api/v1/ask?q=$q" || true
  done
  sleep 0.3
  legacy=$(ls -l "/proc/$PID/fd" 2>/dev/null | grep -E "oracle-v1\.4|world-questie|rare-annotation|wowf-1\.60\.1\.71542" || true)
  if [[ -z "$legacy" ]]; then
    pass "C1.1 no legacy sqlite fds (pid $PID)"
  else
    fail "C1.1 legacy sqlite fds still open: $legacy"
  fi
  anysql=$(ls -l "/proc/$PID/fd" 2>/dev/null | grep -c "\.sqlite" || true)
  if [[ "$anysql" == "0" ]]; then
    pass "C1.2 ask runtime opens no sqlite files (sqlite_fds=0)"
  else
    fail "C1.2 sqlite_fds=$anysql (want 0: the ask engine reads the PG statement model only)"
  fi
fi

# --- C2: Stormwind reputation agrees across /ask and /api/v1/factions/72 -----
html=$(curl -sf "$BASE/ask?q=Stormwind+reputation" || true)
ask_counts=$(printf '%s' "$html" | python3 -c '
import re, sys
h = sys.stdin.read()
def val(lbl):
    m = re.search(r">" + lbl + r"</th><td[^>]*>\s*([0-9]+)\s*<", h)
    return m.group(1) if m else "missing"
print(val("conflict_count"), val("rep_quest_count"))
' 2>/dev/null || echo "err err")
if [[ "$ask_counts" == "658 700" ]]; then
  pass "C2.1 /ask Stormwind reputation conflict_count=658 rep_quest_count=700"
else
  fail "C2.1 /ask Stormwind reputation counts=$ask_counts (want 658 700)"
fi

fac=$(curl -sf "$BASE/api/v1/factions/72" || true)
fac_counts=$(printf '%s' "$fac" | python3 -c '
import json, sys
d = json.load(sys.stdin)
f = d.get("fields") or {}
print(f.get("conflict_quest_count"), f.get("rep_quest_count"))
' 2>/dev/null || echo "err err")
if [[ "$fac_counts" == "658 700" ]]; then
  pass "C2.2 /api/v1/factions/72 conflict_quest_count=658 rep_quest_count=700 (parity)"
else
  fail "C2.2 /api/v1/factions/72 counts=$fac_counts (want 658 700)"
fi

# --- C3: answer envelope surfaces layer/build; no stale 71542 attribution ----
env=$(curl -sf "$BASE/api/v1/ask?q=Stormwind+reputation" || true)
env_res=$(printf '%s' "$env" | python3 -c '
import json, sys
raw = sys.stdin.read()
d = json.loads(raw)
b = d.get("build") or {}
prov = d.get("provenance") or []
layers = d.get("layers") or []
ok = (
    b.get("version") == "1.60.1.71619"
    and str(b.get("build_key") or "").startswith("2544a6cb")
    and b.get("source") == "statement-model"
    and any("world:questie (1.60.1.69893)" == p for p in prov)
    and any(l.get("layer") == "world:questie" and l.get("build") == "1.60.1.69893" for l in layers)
    and "1.60.1.71542" not in raw
    and "wowf-1.60.1.71542" not in raw
)
print("ok" if ok else "bad")
' 2>/dev/null || echo "err")
if [[ "$env_res" == "ok" ]]; then
  pass "C3.1 ask envelope build=1.60.1.71619/2544a6cb + layer provenance world:questie (1.60.1.69893), no 71542"
else
  fail "C3.1 ask envelope missing layer/build provenance or carries stale 71542 (res=$env_res)"
fi

route_env=$(curl -sf "$BASE/api/v1/ask?q=how+much+is+the+flight+from+Stormwind+to+Ironforge%3F" || true)
route_res=$(printf '%s' "$route_env" | python3 -c '
import json, sys
raw = sys.stdin.read()
d = json.loads(raw)
prov = d.get("provenance") or []
ok = ("client (1.60.1.71619)" in prov) and ("1.60.1.71542" not in raw) and ("wowf" not in raw)
print("ok" if ok else "bad")
' 2>/dev/null || echo "err")
if [[ "$route_res" == "ok" ]]; then
  pass "C3.2 route envelope provenance=client (1.60.1.71619), no wowf/71542 attribution"
else
  fail "C3.2 route envelope attribution stale (res=$route_res)"
fi

# --- C4: rebuild/reprohash recorded + D1 gates + ask-support kinds present ----
mapping=$("${PSQL[@]}" -c "SELECT coalesce(string_agg(layer||'='||target_build, ',' ORDER BY layer), '') FROM (SELECT DISTINCT layer, target_build FROM statements WHERE layer IN ('world:questie','world:polestar','world:eglink','annot:cjber')) t;")
want="annot:cjber=1.60.1.71542,world:eglink=1.60.1.71542,world:polestar=1.60.1.71346,world:questie=1.60.1.69893"
if [[ "$mapping" == "$want" ]]; then pass "C4.1 layer_build_mapping=$mapping"; else fail "C4.1 layer_build_mapping=$mapping (want $want)"; fi

bad=$("${PSQL[@]}" -c "SELECT count(*) FROM statements WHERE layer='client' AND source LIKE 'world:%';")
if [[ "$bad" == "0" ]]; then pass "C4.2 client_world_rows=0"; else fail "C4.2 client_world_rows=$bad (want 0)"; fi

IFS='|' read -r total contradict no_winner <<<"$("${PSQL[@]}" -c "
SELECT count(*),
       count(*) FILTER (WHERE w.layer IS NOT NULL AND (q.value_json #>> '{}') <> w.layer),
       count(*) FILTER (WHERE w.layer IS NULL)
FROM qualifiers q
JOIN statements s ON s.guid = q.guid
LEFT JOIN v_field_provenance w ON w.kind=s.kind AND w.entity_id=s.entity_id AND w.property=s.property
WHERE q.qualifier='conflict_with_layer';")"
if [[ "$total" == "5560" && "$contradict" == "0" && "$no_winner" == "0" ]]; then
  pass "C4.3 conflict_qualifiers=$total contradict=0 no_winner=0 (D1 gate intact)"
else
  fail "C4.3 conflict_qualifiers=$total contradict=$contradict no_winner=$no_winner (want 5560/0/0)"
fi

kind_counts=$("${PSQL[@]}" -c "
SELECT string_agg(kind||'='||n, ',' ORDER BY kind) FROM (
  SELECT kind, count(*) AS n FROM statements
   WHERE (kind='npc_spawn' AND property='points')
      OR (kind='object_spawn' AND property='points')
      OR (kind='npc_rare' AND property='status')
      OR (kind='quest_relation' AND property='relations')
      OR (kind='item_detail' AND property='description')
      OR (kind='taxi_node' AND property='node_name')
      OR (kind='taxi_path' AND property='from_node')
      OR (kind='trainer_service' AND property='trainers')
      OR (kind='item_source' AND property='designed')
      OR (kind='item_source' AND property='recorded')
      OR (kind='npc' AND property='level')
      OR (kind='zone' AND property='zone_name')
   GROUP BY kind) t;")
want_kinds="item_detail=25305,item_source=1774,npc=13418,npc_rare=15829,npc_spawn=10631,object_spawn=7677,quest_relation=3320,taxi_node=101,taxi_path=328,trainer_service=703,zone=1421"
# item_source has both designed (1774) and recorded (773) rows; the string_agg groups by kind only.
if [[ "$kind_counts" == *"npc_spawn=10631"* && "$kind_counts" == *"object_spawn=7677"* && "$kind_counts" == *"npc_rare=15829"* && "$kind_counts" == *"quest_relation=3320"* && "$kind_counts" == *"item_detail=25305"* && "$kind_counts" == *"taxi_node=101"* && "$kind_counts" == *"taxi_path=328"* && "$kind_counts" == *"trainer_service=703"* && "$kind_counts" == *"item_source=2547"* && "$kind_counts" == *"npc=13418"* && "$kind_counts" == *"zone=1421"* ]]; then
  pass "C4.4 ask-support kinds present ($kind_counts)"
else
  fail "C4.4 ask-support kind counts=$kind_counts"
fi

cb=$(curl -sf "$BASE/data-releases/cookbook" || true)
cb_state=$(printf '%s' "$cb" | python3 -c '
import re, sys
html = sys.stdin.read()
m1 = re.search(r"Recorded baseline reprohash[^<]*</span>\s*<code[^>]*>([0-9a-f]{64})</code>", html)
m2 = re.search(r"Live reprohash:</span>\s*<code[^>]*>([0-9a-f]{64})</code>", html)
match_badge = "badge-success\">match<" in html
want = "'"$WANT_HASH"'"
print("ok" if (m1 and m2 and m1.group(1) == want and m2.group(1) == want and match_badge) else "bad")
' 2>/dev/null || echo "err")
if [[ "$cb_state" == "ok" ]]; then
  pass "C4.5 cookbook page recorded baseline == live reprohash == $WANT_HASH"
else
  fail "C4.5 cookbook reprohash gate (state=$cb_state want $WANT_HASH)"
fi

if [[ -n "${BIN:-}" && -x "${BIN}" ]]; then
  rh=$("${BIN}" reprohash --dsn "$DSN" 2>/dev/null | python3 -c 'import json,sys; print(json.load(sys.stdin).get("reprohash",""))' 2>/dev/null || true)
  if [[ "$rh" == "$WANT_HASH" ]]; then
    pass "C4.6 reprohash --dsn = $rh"
  else
    fail "C4.6 reprohash --dsn=$rh (want $WANT_HASH)"
  fi
fi

# --- C7: Stormwind reputation headline == alt/gap/drawer count consistency ---
c7_res=$(python3 - "$env" "$html" <<'PY'
import json, re, sys
raw_json, raw_html = sys.argv[1], sys.argv[2]
try:
    d = json.loads(raw_json)
except Exception as e:
    print(f"json_err={e}")
    sys.exit(0)
v = d.get("view") or {}
main = d.get("main") or ""
body = d.get("body") or ""
alt = v.get("alt") or ""
ct = v.get("conflicts_total")
gap = None
for g in (v.get("gaps") or []):
    if g.get("code") == "rep_reward_conflicts":
        gap = g.get("count")

def rx1(pat, s):
    m = re.search(pat, s)
    return int(m.group(1)) if m else None

counts = {
    "api_main": rx1(r"(\d+) per-faction conflicts", main),
    "api_body_disagree": rx1(r"(\d+) quest\(s\) disagree", body),
    "api_body_gap": rx1(r"rep_reward_conflicts \((\d+)\)", body),
    "api_alt": rx1(r"(\d+) per-faction conflicts", alt),
    "api_gap": gap,
    "api_drawer": ct,
    "html_table": rx1(r">conflict_count</th><td[^>]*>\s*(\d+)\s*<", raw_html),
    "html_main": rx1(r"Stormwind: \d+ rep quests \((\d+) per-faction conflicts\)", raw_html),
    "html_gap": rx1(r"rep_reward_conflicts \((\d+)\)", raw_html),
    "html_drawer": rx1(r"Per-faction reward conflicts \((\d+)\)", raw_html),
}
vals = set(counts.values())
if None in vals or len(vals) != 1:
    print("mismatch:" + ",".join(f"{k}={val}" for k, val in sorted(counts.items())))
else:
    print(f"ok:{next(iter(vals))}")
PY
)
if [[ "$c7_res" == ok:* ]]; then
  pass "C7.1 reputation-consistency all surfaces agree (${c7_res#ok:})"
else
  fail "C7.1 reputation-consistency ($c7_res)"
fi

exit "$OVERALL"
