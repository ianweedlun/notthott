#!/usr/bin/env bash
# verify_d1_provenance_jsonb.sh — probes Q1 RED-1 / RED-5 on a live head + PG DB.
#
# Usage:
#   BASE=http://127.0.0.1:8123 \
#   DSN="dbname=oracle_v2 user=notthott host=/var/run/postgresql" \
#   scripts/verify_d1_provenance_jsonb.sh
#
# Features:
#   C1 0 rows layer='client' with source like 'world:%'; world/annot layers carry
#      their importer layer and per-layer pinned build (release-index mapping).
#   C2 0/5,560 conflict qualifiers contradict the v_field_provenance winner row;
#      live record pages/API show the winner's true layer/source/build.
#   C3 no JSON-string-wrapped array/object command values; 35k+ JSONB arrays;
#      /api/v1/factions/72/quests total 700 with rows and
#      /api/v1/reputation?view=quests lists 2,644 rep quests (no silent empties).
#   C4 cookbook page reports the recorded reprohash as matching the live DB.
set -euo pipefail

BASE="${BASE:-http://127.0.0.1:8123}"
DSN="${DSN:-dbname=oracle_v2 user=notthott host=/var/run/postgresql}"
PSQL=(psql "$DSN" -At -F '|' -v ON_ERROR_STOP=1)
OVERALL=0

fail() { echo "FAIL $1"; OVERALL=1; }
pass() { echo "PASS $1"; }

# --- C1: layer/source/build provenance ---
bad=$( "${PSQL[@]}" -c "SELECT count(*) FROM statements WHERE layer='client' AND source LIKE 'world:%';" )
if [[ "$bad" == "0" ]]; then pass "C1.1 client_world_rows=0"; else fail "C1.1 client_world_rows=$bad (want 0)"; fi

mapping=$( "${PSQL[@]}" -c "SELECT coalesce(string_agg(layer||'='||target_build, ',' ORDER BY layer), '') FROM (SELECT DISTINCT layer, target_build FROM statements WHERE layer IN ('world:questie','world:polestar','world:eglink','annot:cjber')) t;" )
want="annot:cjber=1.60.1.71542,world:eglink=1.60.1.71542,world:polestar=1.60.1.71346,world:questie=1.60.1.69893"
if [[ "$mapping" == "$want" ]]; then pass "C1.2 layer_build_mapping=$mapping"; else fail "C1.2 layer_build_mapping=$mapping (want $want)"; fi

# --- C2: conflict ledger agrees with the winner row ---
IFS='|' read -r total contradict no_winner <<<"$("${PSQL[@]}" -c "
SELECT count(*),
       count(*) FILTER (WHERE w.layer IS NOT NULL AND (q.value_json #>> '{}') <> w.layer),
       count(*) FILTER (WHERE w.layer IS NULL)
FROM qualifiers q
JOIN statements s ON s.guid = q.guid
LEFT JOIN v_field_provenance w ON w.kind=s.kind AND w.entity_id=s.entity_id AND w.property=s.property
WHERE q.qualifier='conflict_with_layer';")"
if [[ "$total" == "5560" && "$contradict" == "0" && "$no_winner" == "0" ]]; then
  pass "C2.1 conflict_qualifiers=$total contradict=0 no_winner=0"
else
  fail "C2.1 conflict_qualifiers=$total contradict=$contradict no_winner=$no_winner (want 5560/0/0)"
fi

# Winner row for quest 5 reputation_rewards: layer world:questie, build 1.60.1.69893;
# losing conflict row: world:polestar at 1.60.1.71346.
win=$( "${PSQL[@]}" -c "SELECT layer||'/'||coalesce(source,'')||'/'||coalesce(target_build,'') FROM v_field_provenance WHERE kind='quest' AND entity_id='5' AND property='reputation_rewards';" )
if [[ "$win" == "world:questie/world:questie/1.60.1.69893" ]]; then pass "C2.2 quest5_winner=$win"; else fail "C2.2 quest5_winner=$win (want world:questie/world:questie/1.60.1.69893)"; fi
con=$( "${PSQL[@]}" -c "SELECT layer||'/'||coalesce(target_build,'') FROM statements WHERE guid='quest:5:reputation_rewards:c1';" )
if [[ "$con" == "world:polestar/1.60.1.71346" ]]; then pass "C2.3 quest5_conflict=$con"; else fail "C2.3 quest5_conflict=$con (want world:polestar/1.60.1.71346)"; fi

# --- C3: JSONB arrays + endpoints ---
dbl=$( "${PSQL[@]}" -c "SELECT count(*) FROM statements WHERE jsonb_typeof(value_json)='string' AND ((value_json #>> '{}') IS JSON ARRAY OR (value_json #>> '{}') IS JSON OBJECT);" )
if [[ "$dbl" == "0" ]]; then pass "C3.1 double_encoded_json_strings=0"; else fail "C3.1 double_encoded_json_strings=$dbl (want 0)"; fi
arr=$( "${PSQL[@]}" -c "SELECT count(*) FROM statements WHERE jsonb_typeof(value_json)='array';" )
if [[ "$arr" -ge 35000 ]]; then pass "C3.2 jsonb_arrays=$arr"; else fail "C3.2 jsonb_arrays=$arr (want >=35000)"; fi

fq=$(curl -sf "${BASE}/api/v1/factions/72/quests?page=1&page_size=50" || true)
fq_total=$(printf '%s' "$fq" | python3 -c 'import sys,json; d=json.load(sys.stdin); print(d.get("total"), len(d.get("rows") or []))' 2>/dev/null || echo "err err")
if [[ "$fq_total" == "700 50" ]]; then pass "C3.3 factions/72/quests total=700 rows=50"; else fail "C3.3 factions/72/quests total/rows=$fq_total (want 700 50)"; fi

rq=$(curl -sf "${BASE}/api/v1/reputation?view=quests&page=1&page_size=1" || true)
rq_total=$(printf '%s' "$rq" | python3 -c 'import sys,json; d=json.load(sys.stdin); print(d.get("total", (d.get("counts") or {}).get("rows")), len(d.get("rows") or []))' 2>/dev/null || echo "err err")
if [[ "$rq_total" == "2644 1" ]]; then pass "C3.4 reputation?view=quests total=2644 rows=1"; else fail "C3.4 reputation?view=quests total/rows=$rq_total (want 2644 1)"; fi

# --- C4: live reprohash matches the recorded baseline on the cookbook page ---
cb=$(curl -sf "${BASE}/data-releases/cookbook" || true)
cb_state=$(printf '%s' "$cb" | python3 -c '
import re, sys
html = sys.stdin.read()
m1 = re.search(r"Recorded baseline reprohash[^<]*</span>\s*<code[^>]*>([0-9a-f]{64})</code>", html)
m2 = re.search(r"Live reprohash:</span>\s*<code[^>]*>([0-9a-f]{64})</code>", html)
match_badge = "badge-success\">match<" in html
print("1" if (m1 and m2 and m1.group(1) == m2.group(1) and match_badge) else "0")
' 2>/dev/null || echo "0")
if [[ "$cb_state" == "1" ]]; then
  pass "C4.1 cookbook_reprohash_match"
else
  fail "C4.1 cookbook_reprohash_match (page missing baseline==live match badge)"
fi

exit "$OVERALL"
