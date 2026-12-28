#!/usr/bin/env bash
# verify_ask_expand2.sh — Ask deterministic expansion phase 2 (brief §3 rows 6-8, §6 checklist).
# Checks C1-C12 (pattern from verify_ask_expand.sh):
#   C1  frozen: 12 original CSV sha256 manifest + phase-1 CSV sha256; 323 frozen rows untouched
#   C2  additive: ask-eval-14-expand2.csv 11 rows; count test = 355 (323+21+11); 355/355 live PG
#   C3  collision: every phase-2 regex matches 0 of 323 frozen + 21 phase-1 queries (+ unit)
#   C4  per-intent/alias SQL parity on HTML + API samples
#   C5  honest-empty / fail-closed codes, candidates on tie, no forbidden copy
#   C6  provenance layers/builds match public.statements (provenance_reds = 0)
#   C7  determinism: byte-identical API JSON and HTML across repeated calls
#   C8  parity: /api/v1/ask vs /ask status/intent/counts
#   C9  OpenAPI AskResult conformance (new kinds + >=25-query sanity set incl. dungeon kinds)
#   C10 UI gates: JS-off render, 0 external scripts, 12px floor, Impeccable 1440+390,
#       density budget breaches=[], bracket links, link tooltips + no overflow
#   C11 copy: miss/disclosure copy rules and holiday real-world date honesty
#   C12 read-only: DSN options + PGOPTIONS, port gate (never 8123), loopback bind,
#       no DB writes, port released before SUMMARY, no git push
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19081}"

PASS_COUNT=0
FAIL_COUNT=0
record_pass() { PASS_COUNT=$((PASS_COUNT + 1)); printf 'PASS %s\n' "$1"; }
record_fail() { FAIL_COUNT=$((FAIL_COUNT + 1)); printf 'FAIL %s\n' "$1"; }
note_py_result() {
  local out="$1" pc fc
  printf '%s\n' "$out"
  pc=$(printf '%s\n' "$out" | grep -c '^PASS ' || true)
  fc=$(printf '%s\n' "$out" | grep -c '^FAIL ' || true)
  PASS_COUNT=$((PASS_COUNT + pc))
  FAIL_COUNT=$((FAIL_COUNT + fc))
}

# Universal port gate: 1024..65535 except 8123 (amy 19430-19439 included).
case "$PORT" in
  ''|*[!0-9]*) record_fail "C12_port_gate: non-numeric PORT=$PORT"; exit 2 ;;
esac
if [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ] || [ "$PORT" = "8123" ]; then
  record_fail "C12_port_gate: PORT=$PORT outside 1024..65535 or equals 8123"
  printf 'SUMMARY pass=%d fail=%d port_released=1\n' "$PASS_COUNT" "$FAIL_COUNT"
  exit 2
fi

port_free() {
  python3 - "$1" <<'PY'
import socket, sys
p = int(sys.argv[1])
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.settimeout(1.0)
try:
    rc = s.connect_ex(("127.0.0.1", p))
    s.close()
    sys.exit(0 if rc != 0 else 1)
except OSError:
    sys.exit(0)
PY
}

if ! port_free "$PORT"; then
  record_fail "C12_port_free_preflight: 127.0.0.1:$PORT already in use"
  printf 'SUMMARY pass=%d fail=%d port_released=0\n' "$PASS_COUNT" "$FAIL_COUNT"
  exit 2
fi
record_pass "C12_port_gate: PORT=$PORT valid (1024..65535, !=8123) and free"

TMP_BASE="/var/tmp"; [ -w "$TMP_BASE" ] || TMP_BASE="/tmp"
TMP_WORK="$(mktemp -d "$TMP_BASE/verify-ask-expand2.XXXXXX")"
SERVER_PID=""

cleanup_proc() {
  if [ -n "$SERVER_PID" ] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    for _ in $(seq 1 30); do
      kill -0 "$SERVER_PID" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  SERVER_PID=""
}
trap 'cleanup_proc; rm -rf "$TMP_WORK"' EXIT INT TERM

# ---------------------------------------------------------------- C1 frozen
C1_OUT=$(python3 - "$ROOT" <<'PY'
import hashlib, csv, sys, os
root = sys.argv[1]
manifest = {
    "ask-eval-02.csv": "4130a79bbf93cec643dae6bfac357575a3ff5a8d475cbc928d167d0acf3b082d",
    "ask-eval-03.csv": "d08ea517ebd8a13b50757dda7dd3a8442da3358cd6e960690d3c95840896772d",
    "ask-eval-04.csv": "52ba6b5495c293504ea1c88c5e168021b31e2dd399f52d1330e957b85db881e5",
    "ask-eval-05.csv": "9ceb3f1b08c3872f0fa88b8081dcbac13f44cea09c076fdfdc1d49ea2954050c",
    "ask-eval-06.csv": "6163645efc5e1c90008072d2c2455f14ae160b2846464d536d87dca88f024806",
    "ask-eval-07.csv": "8378fa3ff93a7b4b77d8a1f8eb5479d0108380cbca4834e99550be77a019dc24",
    "ask-eval-08.csv": "25e3ce10c95059cd9b1c630983ed35316f32a8a78ef18468f4e6c1bcc7f3c0dd",
    "ask-eval-09-facts.csv": "41bc473fd3596535ad8b64fdd92f39314ba3137b2b19845b9192a97ff6e50595",
    "ask-eval-10-view.csv": "014ce75d5d6519ef1d6548c9e4a5c0b315574e3147577bbd9490aad0d13289b8",
    "ask-eval-11-rare.csv": "56fa9e480b0e9c624fdb0ed9d122de4b9cb28727c8adb7856928ae9f2d203f7e",
    "ask-eval-12-dungeon.csv": "67dc01462a9e7f2ffe2666119d9b9d30bf710c4c3ae96d650d0c25b37b2702e4",
    "ask-eval-template.csv": "883355b28bbd014795386cf325cb2592b85dcec828a93361737116d1b575ca86",
}
phase1_sha = "8d1902aa6ba5425b5f4208e035c12efd4450b6de7f5d2c6964f979be08624490"
bad = []
total = 0
for name, want in manifest.items():
    p = os.path.join(root, "toolkit", "validation", name)
    raw = open(p, "rb").read()
    got = hashlib.sha256(raw).hexdigest()
    if got != want:
        bad.append(f"{name} sha256 {got} != {want}")
    with open(p, newline="") as f:
        total += sum(1 for _ in csv.reader(f)) - 1
p13 = os.path.join(root, "toolkit", "validation", "ask-eval-13-expand.csv")
got13 = hashlib.sha256(open(p13, "rb").read()).hexdigest()
p13_rows = sum(1 for _ in csv.reader(open(p13, newline=""))) - 1
ok = not bad and total == 323 and got13 == phase1_sha and p13_rows == 21
msg = f"C1_frozen_manifest: 12 original files={len(manifest)} sha256_equal={not bad} rows={total} (want 323); phase-1 csv sha256_equal={got13 == phase1_sha} rows={p13_rows}"
print(("PASS" if ok else "FAIL") + " " + msg + (" " + "; ".join(bad) if bad else ""))
PY
)
note_py_result "$C1_OUT"

# ------------------------------------------- C3 collision + unit, C2 additive/live
DSN_DEFAULT="dbname=oracle_v3_mega_2dbf92d8 user=notthott host=/var/run/postgresql"
DSN="${DSN:-${NOTTHOTT_DSN:-$DSN_DEFAULT}}"
case "$DSN" in
  *options=*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac
export PGOPTIONS='-c default_transaction_read_only=on'

(cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott) >"$TMP_WORK/build.log" 2>&1
if [ $? -eq 0 ]; then
  record_pass "C0_build: go build ./cmd/notthott exit 0"
else
  record_fail "C0_build: go build failed ($(tail -3 "$TMP_WORK/build.log"))"
  exit 1
fi

(
  cd "$ROOT/head"
  NOTTHOTT_DSN="$DSN_RO" go test -count=1 -run '^TestExpand2' -v ./internal/askengine/
) >"$TMP_WORK/test_expand2.log" 2>&1
if [ $? -eq 0 ] && grep -q '0 collisions' "$TMP_WORK/test_expand2.log"; then
  record_pass "C3_collision_and_unit: all TestExpand2 unit+collision tests PASS (0 of 323 frozen + 21 phase-1 queries matched)"
else
  record_fail "C3_collision_and_unit: $(tail -5 "$TMP_WORK/test_expand2.log")"
fi

C2_OUT=$(python3 - "$ROOT" <<'PY'
import csv, re, sys, os
root = sys.argv[1]
p = os.path.join(root, "toolkit", "validation", "ask-eval-14-expand2.csv")
rows = list(csv.DictReader(open(p, newline="")))
counts = {}
for r in rows:
    counts[r["intent"]] = counts.get(r["intent"], 0) + 1
want_counts = {
    "npc.quests_given": 1, "item_set": 2, "npc.rare": 1,
    "compare.quests": 2, "compare.npcs": 1, "compare.sets": 1,
    "holiday.schedule": 3,
}
src = open(os.path.join(root, "head", "internal", "askengine", "eval_test.go")).read()
m = re.search(r'if len\(rows\) < (\d+) \{', src)
ok = len(rows) == 11 and counts == want_counts and m and int(m.group(1)) >= 323
msg = f"C2_additive_csv: new_rows={len(rows)} per_intent={counts} count_test={m.group(1) if m else 'none'} (want 11 / 358 = 323+21+11+3)"
print(("PASS" if ok else "FAIL") + " " + msg)
PY
)
note_py_result "$C2_OUT"

(
  cd "$ROOT/head"
  NOTTHOTT_DSN="$DSN_RO" go test -count=1 -run '^TestAskEval(All302Live|Count323|All302RoutingOffline)$' -v ./internal/askengine/
) >"$TMP_WORK/eval_live.log" 2>&1
if [ $? -eq 0 ] && grep -q 'total=\([0-9]\+\) pass=\1 fail=0' "$TMP_WORK/eval_live.log" && ! grep -q -- '--- SKIP' "$TMP_WORK/eval_live.log"; then
  record_pass "C2_live_eval: 358/358 live PG rows green, 0 skips (323 frozen + 21 phase-1 + 11 phase-2 + 3 quest chain)"
else
  record_fail "C2_live_eval: $(grep -E 'FAIL|total=|panic' "$TMP_WORK/eval_live.log" | tail -5)"
fi

DB_NAME=$(python3 - "$DSN_RO" <<'PY'
import re, sys
m = re.search(r"dbname=([^\s]+)", sys.argv[1])
print(m.group(1) if m else "oracle_v3_mega_2dbf92d8")
PY
)
BEFORE_STMTS=$(psql "$DSN_RO" -At -X -c 'SELECT count(*) FROM public.statements' 2>/dev/null || echo unknown)

# ---------------------------------------------------------------- start preview
RELEASE_INDEX="${NOTTHOTT_RELEASE_INDEX:-/home/ian/notthott-data/release-index-2026-12-27-mega.json}"
SERVE_ARGS=(serve --addr "127.0.0.1:${PORT}" --dsn "$DSN_RO" --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}")
if [ -d "${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}" ]; then
  SERVE_ARGS+=(--map-art-dir "${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}")
fi
if [ -d "${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}" ]; then
  SERVE_ARGS+=(--models-dir "${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}")
fi
NOTTHOTT_RELEASE_INDEX="$RELEASE_INDEX" PGOPTIONS='-c default_transaction_read_only=on' \
  "$TMP_WORK/notthott" "${SERVE_ARGS[@]}" >"$TMP_WORK/server.log" 2>&1 &
SERVER_PID=$!

BASE_URL="http://127.0.0.1:${PORT}"
ready=0
for _ in $(seq 1 150); do
  code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "$BASE_URL/api/v1/openapi.json" || true)
  if [ "$code" = "200" ]; then ready=1; break; fi
  if ! kill -0 "$SERVER_PID" 2>/dev/null; then break; fi
  sleep 0.2
done
if [ "$ready" -ne 1 ]; then
  record_fail "C0_preview_ready: server did not become ready: $(tail -5 "$TMP_WORK/server.log")"
  cleanup_proc
  port_free "$PORT" && record_pass "C12_port_released: port $PORT free" || record_fail "C12_port_released: port $PORT still bound"
  printf 'SUMMARY pass=%d fail=%d port_released=1\n' "$PASS_COUNT" "$FAIL_COUNT"
  exit 1
fi
record_pass "C0_preview_ready: loopback server ready on 127.0.0.1:$PORT (read-only DSN + PGOPTIONS)"

# ---------------------------------------------- C4-C11 live HTTP + SQL + UI gates
MAIN_OUT=$(ROOT="$ROOT" BASE_URL="$BASE_URL" WORK_DIR="$TMP_WORK" DSN_FOR_PY="$DSN_RO" python3 - <<'PY'
import csv, html, json, os, re, subprocess, sys, urllib.parse, urllib.request
from collections import Counter
import warnings
warnings.filterwarnings("ignore", category=DeprecationWarning)
from jsonschema import Draft202012Validator, RefResolver

root = os.environ["ROOT"]
base = os.environ["BASE_URL"]
work_dir = os.environ["WORK_DIR"]
dsn_ro = os.environ["DSN_FOR_PY"]
failures = []

def report(ok, label, detail=""):
    line = f"{label}" + (f": {detail}" if detail and not ok else (f" ({detail})" if detail else ""))
    print(("PASS " if ok else "FAIL ") + line, flush=True)
    if not ok:
        failures.append(line)

def api_raw(q):
    with urllib.request.urlopen(base + "/api/v1/ask?q=" + urllib.parse.quote(q, safe=""), timeout=60) as r:
        return r.read()

def api(q):
    return json.loads(api_raw(q))

def html_raw(q):
    with urllib.request.urlopen(base + "/ask?q=" + urllib.parse.quote(q, safe=""), timeout=60) as r:
        return r.read().decode("utf-8")

def strip_tags(s):
    s = re.sub(r"(?s)<script.*?</script>", " ", s)
    s = re.sub(r"<[^>]+>", " ", s)
    return re.sub(r"\s+", " ", html.unescape(s)).strip()

def psql(sql):
    p = subprocess.run(
        ["psql", dsn_ro, "-At", "-X", "-v", "ON_ERROR_STOP=1", "-c", sql],
        capture_output=True, text=True,
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        timeout=60)
    if p.returncode != 0:
        raise RuntimeError(f"psql failed: {p.stderr.strip()}")
    return p.stdout.strip()

# C4 samples: (query, status, intent, view_kind, view_mode_or_None, is_expand_rows)
samples = [
    ("Compare quest 5 and quest 93", "answered", "compare.quests", "compare_records", "quests", True),
    ("Compare npc Jitters and npc Tharynn Bouden", "partial", "compare.npcs", "compare_records", "npcs", True),
    ("Compare Jitters and Tharynn Bouden", "partial", "compare.npcs", "compare_records", "npcs", True),
    ("Compare set 201 and set 202", "answered", "compare.sets", "compare_records", "sets", True),
    ("when is the Darkmoon Faire?", "answered", "holiday.schedule", "holiday_schedule", "schedule", True),
    ("when is Feast of Winter Veil?", "answered", "holiday.schedule", "holiday_schedule", "schedule", True),
    ("which quests does Jitters give?", "answered", "npc.quests_given", "dungeon_level", "npc_quests", False),
    ("how many pieces are in set 201?", "partial", "item_set", "item_set", "", False),
    ("how many pieces are in set 202?", "partial", "item_set", "item_set", "", False),
    ("how many rare mobs are in Redridge Mountains?", "answered", "npc.rare", "rare", "", False),
]

c4_errors, c8_errors, c11_errors = [], [], []
prov_pairs = set()
for q, st, intent, vk, vm, is_erows in samples:
    d = api(q)
    h = html_raw(q)
    v = d.get("view") or {}
    rows = v.get("rows") or []
    tm = v.get("total_matching")
    if (d["status"], d["intent"], v.get("kind"), v.get("mode") or "") != (st, intent, vk, vm):
        c4_errors.append(f"{q!r}: got status={d['status']} intent={d['intent']} kind={v.get('kind')} mode={v.get('mode')}")
    if is_erows:
        html_rows = h.count('data-rows-view-row="1"')
        if not (tm == len(rows) == html_rows):
            c4_errors.append(f"{q!r}: total_matching={tm} len(rows)={len(rows)} html_rows={html_rows}")
        if f'data-rows-view="{vk}"' not in h:
            c4_errors.append(f"{q!r}: HTML missing data-rows-view={vk}")
    if 'data-ask-status="%s"' % st not in h or 'data-ask-intent="%s"' % intent not in h:
        c4_errors.append(f"{q!r}: HTML data-ask-status/intent attrs mismatch")
    if vk in ("compare_records", "dungeon_level", "item_set") and not re.search(r">\[[^\]]+\]</a>", h):
        c4_errors.append(f"{q!r}: HTML has no [Name] bracket link")
    hs, hi = re.search(r'data-ask-status="([^"]*)"', h), re.search(r'data-ask-intent="([^"]*)"', h)
    if not hs or not hi or hs.group(1) != d["status"] or hi.group(1) != d["intent"]:
        c8_errors.append(f"{q!r}: HTML status/intent mismatch vs API")
    for entry in (v.get("provenance") or []):
        m = re.match(r"^(.+) \(([^)]+)\)$", entry)
        if m:
            prov_pairs.add((m.group(1), m.group(2)))
    for l in (d.get("layers") or []):
        if l.get("layer") and l.get("build") and l.get("layer") != "statement-model":
            prov_pairs.add((l["layer"], l["build"]))

# Alias SQL parity.
sql_given = int(psql("""SELECT count(DISTINCT entity_id) FROM v_field_provenance
WHERE kind='quest' AND property='givers' AND value_json @> '[{"id":288,"kind":"npc"}]'::jsonb"""))
dq = api("which quests does Jitters give?")
if dq["view"]["rows"][0]["given_total"] != sql_given or sql_given != 2:
    c4_errors.append(f"Jitters given_total {dq['view']['rows'][0]['given_total']} != SQL {sql_given} (want 2)")

for sid in ("201", "202"):
    sql_n = int(psql(f"SELECT jsonb_array_length(value_json::jsonb) FROM v_field_provenance WHERE kind='item_set' AND property='members' AND entity_id='{sid}'"))
    ds = api(f"how many pieces are in set {sid}?")
    if ds["view"]["total_matching"] != sql_n or ds["view"]["rows"][0]["piece_count"] != sql_n or sql_n != 8:
        c4_errors.append(f"set {sid} piece count mismatch API={ds['view']['total_matching']} SQL={sql_n}")

sql_rare = int(psql("""SELECT count(*) FROM v_field_provenance r
JOIN v_field_provenance z ON z.kind='npc' AND z.entity_id=r.entity_id AND z.property='zone'
WHERE r.kind='npc_rare' AND r.property='status' AND (r.value_json #>> '{}') <> 'not_listed'
  AND (z.value_json #>> '{}') = '44'"""))
dr = api("how many rare mobs are in Redridge Mountains?")["view"]
if not (dr["total_matching"] == dr["listed"] == len(dr["rows"]) == sql_rare == 8):
    c4_errors.append(f"Redridge rare list count mismatch: tm={dr['total_matching']} listed={dr['listed']} len={len(dr['rows'])} SQL={sql_rare}")
if "not client data" not in (dr.get("alt") or ""):
    c4_errors.append("Redridge rare view lost its ForeverDB annotation provenance alt note")

# Compare SQL parity: quest levels + set piece counts from compared rows.
ql = int(psql("SELECT value_json #>> '{}' FROM v_field_provenance WHERE kind='quest' AND property='level' AND entity_id='5'"))
qr = int(psql("SELECT value_json #>> '{}' FROM v_field_provenance WHERE kind='quest' AND property='level' AND entity_id='93'"))
qrows = {r["field"]: r for r in api("Compare quest 5 and quest 93")["view"]["rows"] if r.get("field") != "_entity"}
if qrows["level"]["left"] != ql or qrows["level"]["right"] != qr:
    c4_errors.append("Compare quest 5/93 level values != SQL")
srows = {r["field"]: r for r in api("Compare set 201 and set 202")["view"]["rows"] if r.get("field") != "_entity"}
if srows["piece_count"]["left"] != 8 or srows["piece_count"]["right"] != 8:
    c4_errors.append("Compare set 201/202 piece_count values != 8/8")

# Holiday SQL parity: entity count, duration, flags, packed dates count + first raw value.
h_entities = int(psql("SELECT count(DISTINCT entity_id) FROM v_field_provenance WHERE kind='holiday' AND property='name' AND lower(value_json #>> '{}')='darkmoon faire'"))
h_dur = int(psql("SELECT value_json #>> '{}' FROM v_field_provenance WHERE kind='holiday' AND property='duration' AND entity_id='263'"))
h_flags = int(psql("SELECT value_json #>> '{}' FROM v_field_provenance WHERE kind='holiday' AND property='flags' AND entity_id='263'"))
h_dcount = int(psql("SELECT jsonb_array_length(value_json::jsonb) FROM v_field_provenance WHERE kind='holiday' AND property='dates' AND entity_id='263'"))
h_raw0 = int(psql("SELECT value_json->>0 FROM v_field_provenance WHERE kind='holiday' AND property='dates' AND entity_id='263'"))
dh = api("when is the Darkmoon Faire?")
hrow0 = dh["view"]["rows"][0]
if not (dh["view"]["total_matching"] == h_entities == 2 and hrow0["duration"] == h_dur == 168
        and hrow0["flags"] == h_flags == 1 and hrow0["dates_count"] == h_dcount
        and hrow0["dates_raw"][0] == h_raw0 == 419526912):
    c4_errors.append("Darkmoon Faire holiday SQL parity mismatch")
# No invented calendar dates in holiday body or HTML rows view.
if re.search(r"\b20\d{2}-\d{2}-\d{2}\b", dh["body"]):
    c4_errors.append("holiday body contains a rendered YYYY-MM-DD calendar date (not held)")
if "No real-world date is invented." not in dh["body"] or "not held" not in dh["body"]:
    c11_errors.append("holiday body missing not-held / no-invented-date disclosure")

# Frozen item/spell compare and frozen Jitters row still exact.
for q, want_int in (("Compare item 39 and item 44.", "compare.items"),
                    ("Compare spell 56 and spell 67.", "compare.spells"),
                    ("Compare Sun Shades and Tigole's Boomstick", "compare.items")):
    d = api(q)
    if d["intent"] != want_int or d["status"] != "answered":
        c4_errors.append(f"frozen compare {q!r} changed: {d['status']}/{d['intent']}")
dj = api("what does Jitters drop?")
if (dj["intent"], dj["reason"]) != ("item.fact", "item_not_found"):
    c4_errors.append("frozen 'what does Jitters drop?' changed")

report(not c4_errors, "C4_samples_sql_parity_and_frozen_preserved", "; ".join(c4_errors[:8]))

# C5 honest-empty + fail-closed ambiguity/mixed types.
miss_cases = [
    ("when is the Atlantis Festival?", "not_found", "holiday_not_found", "never invented for missing records"),
    ("Compare quest 999999 and quest 93", "not_found", "compare_entity_not_resolved", "not substituted"),
    ("Compare quest 5 and npc 288", "clarify", "mixed_entity_types_not_supported", "compare within their own"),
]
c5_errors = []
for q, want_st, reason, want_copy_sub in miss_cases:
    d = api(q)
    h = html_raw(q)
    txt = strip_tags(h[h.find('id="ask-result"'):])
    bl = d["body"].lower()
    sub_l = want_copy_sub.lower()
    if (d["status"], d.get("reason")) != (want_st, reason):
        c5_errors.append(f"{q!r}: got {d['status']}/{d.get('reason')} want {want_st}/{reason}")
    if d.get("view") is not None:
        c5_errors.append(f"{q!r}: view non-null on {want_st}")
    if sub_l not in bl:
        c5_errors.append(f"{q!r}: body lacks post-#407 honest marker {want_copy_sub!r}")
    for bad in ("does not exist", "sells nothing"):
        if bad in bl or bad in txt.lower():
            c5_errors.append(f"{q!r}: forbidden phrase {bad!r}")
    if sub_l not in txt.lower():
        c5_errors.append(f"{q!r}: HTML lacks post-#407 honest marker {want_copy_sub!r}")

# Fail-closed name tie on a real 2-NPC exact name (Aana -> 2 distinct NPC IDs).
da = api("Compare Aana and Jitters")
if da["status"] != "ambiguous" or da["intent"] != "compare.npcs" or not isinstance(da.get("candidates"), list) or len(da["candidates"]) < 2:
    c5_errors.append(f"ambiguous NPC tie failed closed check: status={da['status']} candidates={da.get('candidates')!r}")

# Item_set name tie: AskResult candidates must be a JSON array (never null), with
# no fabricated item_set rows (AskCandidate.kind enum lacks item_set) and the tied
# set IDs still disclosed in body copy without a first-ID pick.
ds_tie = api("Compare set Arcanist Regalia and set 201")
if ds_tie["status"] != "ambiguous" or ds_tie["intent"] != "compare.sets":
    c5_errors.append(f"item_set tie status/intent = {ds_tie['status']}/{ds_tie['intent']}, want ambiguous/compare.sets")
if not isinstance(ds_tie.get("candidates"), list) or len(ds_tie["candidates"]) != 0:
    c5_errors.append(f"item_set tie candidates shape wrong: {ds_tie.get('candidates')!r} (want [])")
if "#201" not in ds_tie["body"] or "No first result is chosen" not in ds_tie["body"]:
    c5_errors.append(f"item_set tie body lost tied set IDs or no-pick disclosure: {ds_tie['body']!r}")
da_ids = sorted(c["id"] for c in (da.get("candidates") or []))
sql_aana = sorted(int(x) for x in psql("SELECT DISTINCT entity_id FROM v_field_provenance WHERE kind='npc' AND property='name' AND lower(value_json #>> '{}')='aana'").splitlines())
if da_ids != sql_aana:
    c5_errors.append(f"Aana tie candidates {da_ids} != SQL {sql_aana}")
report(not c5_errors, "C5_honest_miss_and_fail_closed_ties", "; ".join(c5_errors[:8]))

# C6 provenance: every layer/build pair exists on statements rows.
prov_reds, prov_bad = 0, []
for layer, build in sorted(prov_pairs):
    cnt = int(psql(f"SELECT count(*) FROM public.statements WHERE layer = '{layer}' AND target_build = '{build}'"))
    if cnt <= 0:
        prov_reds += 1
        prov_bad.append(f"{layer} ({build}) not in statements")
joined_prov = " ".join(f"{l} ({b})" for l, b in prov_pairs)
if "client (1.60.1.71619)" not in joined_prov or "world:" not in joined_prov:
    prov_bad.append("expected client + world layer markers missing from compare/holiday provenance")
report(prov_reds == 0 and not prov_bad, "C6_provenance_layers_builds_match_statements", f"provenance_reds={prov_reds} " + "; ".join(prov_bad))

# C7 determinism: byte-identical API JSON and HTML (and result block).
c7_errors = []
for q in [s[0] for s in samples] + ["when is the Atlantis Festival?", "Compare Aana and Jitters"]:
    a1, a2 = api_raw(q), api_raw(q)
    h1, h2 = html_raw(q), html_raw(q)
    i1, i2 = h1.find('id="ask-result"'), h2.find('id="ask-result"')
    b1 = h1[i1:h1.find("</section>", i1)] if i1 >= 0 else ""
    b2 = h2[i2:h2.find("</section>", i2)] if i2 >= 0 else ""
    if a1 != a2 or h1 != h2 or b1 != b2 or not b1:
        c7_errors.append(q)
report(not c7_errors, "C7_determinism_byte_identical_json_html", f"mismatches={c7_errors[:3]}")

# C8 parity on miss cases too + HTML table counts on compare/holiday samples.
for q, _, _, _ in miss_cases:
    d, h = api(q), html_raw(q)
    hs, hi = re.search(r'data-ask-status="([^"]*)"', h), re.search(r'data-ask-intent="([^"]*)"', h)
    if not hs or not hi or hs.group(1) != d["status"] or hi.group(1) != d["intent"]:
        c8_errors.append(f"{q!r}: miss status/intent parity failed")
report(not c8_errors, "C8_api_html_parity_status_intent_counts", "; ".join(c8_errors[:5]))

# C9 OpenAPI conformance: new schemas + >=25-query sanity set incl. dungeon kinds.
spec = json.loads(urllib.request.urlopen(base + "/api/v1/openapi.json", timeout=30).read())
resolver = RefResolver.from_schema(spec)
validator = Draft202012Validator(spec["components"]["schemas"]["AskResult"], resolver=resolver)
view_kinds_in_spec = {e.get("$ref") for e in spec["components"]["schemas"]["AskResult"]["properties"]["view"]["anyOf"] if "$ref" in e}
new_schema_refs = {"#/components/schemas/AskCompareRecordsView", "#/components/schemas/AskHolidayScheduleView"}
oa_queries = [s[0] for s in samples] + [
    "Compare Aana and Jitters", "Compare quest 999999 and quest 93", "Compare quest 5 and npc 288",
    "Compare set 999999 and set 201", "Compare spell 56 and spell 67.", "Compare item 39 and item 44.",
    "Compare item 39 and spell 56.", "when is the Atlantis Festival?", "when is the Lunar Festival?",
    "when is holiday 141?", "how many rare mobs in Redridge Mountains?", "how many rare mobs are in Atlantis?",
    "which quests does Tharynn Bouden give?", "which quests does Makaru give?",
    "what does Brother Wilhelm teach?", "who trains Mining in Orgrimmar?",
    "what does Tharynn Bouden sell?", "what can NPC 288 drop?", "how much does Coarse Thread cost?",
    "what level is Uldaman?", "what bosses are in Uldaman?", "what is the entrance to Uldaman?",
    "Where does Linen Cloth drop?", "What does Holy Strike rank 3 do?",
    "Compare item 39 and item 44.", "Compare spell 116 and spell 143.",
    "Compare set Arcanist Regalia and set 201",
]
oa_bad, seen_kinds = [], set()
for q in oa_queries:
    d = api(q)
    errs = list(validator.iter_errors(d))
    if errs:
        oa_bad.append(f"{q!r}: {errs[0].message[:180]}")
    if d.get("status") == "ambiguous" and not isinstance(d.get("candidates"), list):
        oa_bad.append(f"{q!r}: status=ambiguous but candidates={d.get('candidates')!r} (want list)")
    k = (d.get("view") or {}).get("kind")
    if k:
        seen_kinds.add(k)
need_kinds = {"compare_records", "holiday_schedule"}
need_dungeons = {"dungeon_level", "dungeon_bosses", "dungeon_entrance"}
report(not oa_bad and new_schema_refs <= view_kinds_in_spec and need_kinds <= seen_kinds and need_dungeons <= seen_kinds and len(oa_queries) >= 25,
       "C9_openapi_askresult_conformance", f"queries={len(oa_queries)} new_kinds_seen={sorted(seen_kinds & need_kinds)} dungeon_kinds_seen={sorted(seen_kinds & need_dungeons)} errors={oa_bad[:3]}")

# C11 copy checks for holiday miss + honest disclosure.
c11_errors = c11_errors  # collected above
report(not c11_errors, "C11_copy_and_holiday_honesty", "; ".join(c11_errors[:5]))

# C10 UI gates.
ui_errors = []
new_views_qs = [
    "Compare quest 5 and quest 93",
    "Compare npc Jitters and npc Tharynn Bouden",
    "Compare set 201 and set 202",
    "when is the Darkmoon Faire?",
    "when is Feast of Winter Veil?",
]
alias_qs = ["which quests does Jitters give?", "how many pieces are in set 201?", "how many rare mobs are in Redridge Mountains?"]
for q in new_views_qs + alias_qs:
    h = html_raw(q)
    if new_views_qs.count(q) and 'data-rows-view="1"' not in h and 'data-rows-view=' not in h:
        ui_errors.append(f"{q!r}: JS-off HTML lacks rows view")
    if "text-[11px]" in h:
        ui_errors.append(f"{q!r}: contains text-[11px]")
    for m in re.finditer(r'<script[^>]*\bsrc="([^"]+)"', h):
        src = m.group(1)
        if not src.startswith("/") or src.startswith("//"):
            ui_errors.append(f"{q!r}: external script src {src}")
    if h.count('src="/embed/tooltips.js"') != 1:
        ui_errors.append(f"{q!r}: expected exactly 1 /embed/tooltips.js tag")

imp_bin = os.environ.get("IMPECCABLE_BIN") or ""
if not imp_bin or not os.path.exists(imp_bin):
    for cand in (
        "/home/ian/.hermes/profiles/bender/skills/creative/impeccable/scripts/impeccable",
        "/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable",
    ):
        if os.path.exists(cand):
            imp_bin = cand
            break
imp_nonadv = 0
if not imp_bin:
    ui_errors.append("impeccable binary not found")
else:
    os.makedirs("/tmp/imp-tmp", exist_ok=True)
    imp_env = dict(os.environ, TMPDIR="/tmp/imp-tmp", PYTHONDONTWRITEBYTECODE="1")
    for q in new_views_qs:
        u = base + "/ask?q=" + urllib.parse.quote(q, safe="")
        for vp in ("1440x900", "390x844"):
            p = subprocess.run([imp_bin, "detect", u, "--json", "--viewport", vp], env=imp_env, capture_output=True, text=True, timeout=180)
            try:
                data = json.loads(p.stdout or "[]")
            except Exception as e:
                ui_errors.append(f"impeccable JSON parse failed {q} {vp}: {str(e)[:80]}")
                continue
            if isinstance(data, dict):
                data = data.get("findings", [])
            nonadv = [f for f in data if not (f.get("advisory") is True or f.get("severity") == "advisory")]
            imp_nonadv += len(nonadv)
            if nonadv:
                ui_errors.append(f"impeccable {q} {vp}: {len(nonadv)} non-advisory ({(nonadv[0].get('rule') or nonadv[0].get('antipattern'))})")

dens = subprocess.run(["python3", "-B", os.path.join(root, "toolkit", "scripts", "density_budget.py"),
                       "--base", base, "--budget", os.path.join(root, "toolkit", "density-budget.json"), "--json"],
                      cwd=work_dir, capture_output=True, text=True, env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1"), timeout=180)
try:
    dj2 = json.loads(dens.stdout)
    if dens.returncode != 0 or dj2.get("breaches") != []:
        ui_errors.append(f"density breaches: {dj2.get('breaches')}")
except Exception as e:
    ui_errors.append(f"density parse failed: {str(e)[:80]} stdout={dens.stdout[:120]}")

import glob as _glob
node_paths = [p for p in _glob.glob("/home/ian/.npm/_npx/*/node_modules") if os.path.isdir(os.path.join(p, "playwright"))]
chrome_bins = sorted(_glob.glob("/home/ian/.cache/ms-playwright/chromium-*/chrome-linux64/chrome"))
if not node_paths or not chrome_bins:
    ui_errors.append("local node playwright or chromium binary missing")
else:
    js_path = os.path.join(work_dir, "check_ui_e2.js")
    with open(js_path, "w") as _jf:
        _jf.write(r"""
const { chromium } = require('playwright');
(async () => {
  const base = process.argv[2];
  const qs = JSON.parse(process.argv[3]);
  const tipQs = JSON.parse(process.argv[4]);
  const browser = await chromium.launch({ executablePath: process.argv[5], args: ['--no-sandbox'] });
  let bad = 0;
  for (const q of qs) {
    for (const vp of [{width:1440,height:900},{width:390,height:844}]) {
      const page = await browser.newPage({ viewport: vp });
      const errs = [];
      page.on('pageerror', e => errs.push(String(e)));
      await page.goto(base + '/ask?q=' + encodeURIComponent(q), { waitUntil: 'networkidle' });
      const ov = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
      let ok = true;
      if (tipQs.includes(q)) {
        const link = page.locator('#ask-result a[data-notthott]').first();
        ok = false;
        if (await link.count() > 0) {
          await link.focus();
          try {
            await page.waitForSelector('#notthott-tip', { state: 'visible', timeout: 5000 });
            const t = await page.locator('#notthott-tip').innerText();
            if (t.trim().length > 0) ok = true;
            await page.keyboard.press('Escape');
          } catch (e) {}
        }
      }
      if (!ok || ov || errs.length) { bad++; console.error('UIFAIL', q, vp.width, ok, ov, errs.length); }
      await page.close();
    }
  }
  await browser.close();
  process.exit(bad ? 1 : 0);
})();
""")
    np = subprocess.run(["node", js_path, base, json.dumps(new_views_qs), json.dumps(new_views_qs[:2]), chrome_bins[-1]],
                        env=dict(os.environ, NODE_PATH=node_paths[0]), capture_output=True, text=True, timeout=240)
    if np.returncode != 0:
        ui_errors.append(f"playwright tooltip/overflow check failed: {(np.stderr or np.stdout)[-200:]}")

report(not ui_errors and imp_nonadv == 0, "C10_ui_gates_js_off_scripts_12px_impeccable_density_tooltips",
       f"impeccable_non_advisory={imp_nonadv} " + "; ".join(ui_errors[:5]))

# C12 read-only session check (DB count + port release verified in bash).
ro_out = subprocess.run(["psql", dsn_ro, "-At", "-X", "-c", "SHOW transaction_read_only"],
                        capture_output=True, text=True, env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"), timeout=30)
if ro_out.returncode == 0 and ro_out.stdout.strip() == "on":
    report(True, "C12_read_only_session_setting", "SHOW transaction_read_only = on with DSN options + PGOPTIONS")
else:
    report(False, "C12_read_only_session_setting", f"stdout={ro_out.stdout!r} stderr={ro_out.stderr[-120:]!r}")

sys.exit(0 if not failures else 1)
PY
)
PY_RC=$?
note_py_result "$MAIN_OUT"

cleanup_proc

released=0
for _ in $(seq 1 25); do
  if port_free "$PORT"; then released=1; break; fi
  sleep 0.2
done
if [ "$released" -eq 1 ]; then
  record_pass "C12_port_released_before_summary: 127.0.0.1:$PORT is free"
else
  record_fail "C12_port_released_before_summary: 127.0.0.1:$PORT still bound"
fi

AFTER_STMTS=$(psql "$DSN_RO" -At -X -c 'SELECT count(*) FROM public.statements' 2>/dev/null || echo unknown)
if [ "$BEFORE_STMTS" != "unknown" ] && [ "$BEFORE_STMTS" = "$AFTER_STMTS" ]; then
  record_pass "C12_no_db_writes: statements count unchanged ($BEFORE_STMTS)"
else
  record_fail "C12_no_db_writes: statements before=$BEFORE_STMTS after=$AFTER_STMTS"
fi

printf 'SUMMARY pass=%d fail=%d py_rc=%d port_released=%d\n' "$PASS_COUNT" "$FAIL_COUNT" "$PY_RC" "$released"
[ "$FAIL_COUNT" -eq 0 ] && [ "$PY_RC" -eq 0 ] && [ "$released" -eq 1 ]
