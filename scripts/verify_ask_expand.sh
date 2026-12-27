#!/usr/bin/env bash
# verify_ask_expand.sh — deterministic Ask expansion (5 no-model intents + domain miss copy).
# Checks C1-C12 from ASK-NO-MODEL-COVERAGE-BRIEF-2026-12-27.md §7.
# Read-only PG (DSN options + PGOPTIONS default_transaction_read_only=on), loopback only,
# no git push, preview port released before SUMMARY. Never touches port 8123.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19069}"

PASS_COUNT=0
FAIL_COUNT=0
record_pass() { PASS_COUNT=$((PASS_COUNT + 1)); printf 'PASS %s\n' "$1"; }
record_fail() { FAIL_COUNT=$((FAIL_COUNT + 1)); printf 'FAIL %s\n' "$1"; }
note_py_result() {
  # $1 = captured python stdout (lines PASS .../FAIL ... already formatted)
  local out="$1" pc fc
  printf '%s\n' "$out"
  pc=$(printf '%s\n' "$out" | grep -c '^PASS ' || true)
  fc=$(printf '%s\n' "$out" | grep -c '^FAIL ' || true)
  PASS_COUNT=$((PASS_COUNT + pc))
  FAIL_COUNT=$((FAIL_COUNT + fc))
}

# Universal port gate: 1024..65535 except 8123 (amy 19370-19379 included).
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
TMP_WORK="$(mktemp -d "$TMP_BASE/verify-ask-expand.XXXXXX")"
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
import hashlib, csv, sys
root = sys.argv[1]
manifest = {
    "ask-eval-02.csv": "cb835f3c11c071a90bfad51a5250914947fe8c178d76613075026965d06885d0",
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
import os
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
ok = not bad and total == 323
print(("PASS" if ok else "FAIL") + f" C1_frozen_manifest: files={len(manifest)} sha256_equal={not bad} rows={total} (want 323)")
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
  NOTTHOTT_DSN="$DSN_RO" go test -count=1 -run '^TestExpand' -v ./internal/askengine/
) >"$TMP_WORK/test_expand.log" 2>&1
if [ $? -eq 0 ] && grep -q '0 collisions' "$TMP_WORK/test_expand.log"; then
  record_pass "C3_collision_and_unit: all TestExpand unit+collision tests PASS (0 of 323 frozen queries matched)"
else
  record_fail "C3_collision_and_unit: $(tail -5 "$TMP_WORK/test_expand.log")"
fi

C2_OUT=$(python3 - "$ROOT" <<'PY'
import csv, re, sys, os
root = sys.argv[1]
p = os.path.join(root, "toolkit", "validation", "ask-eval-13-expand.csv")
rows = list(csv.DictReader(open(p, newline="")))
counts = {}
for r in rows:
    counts[r["intent"]] = counts.get(r["intent"], 0) + 1
want_counts = {"trainer.profession_in_zone": 4, "trainer.spells_taught_by": 5, "vendors.stock_by_npc": 4, "npc.drops": 4, "item.price": 4}
src = open(os.path.join(root, "head", "internal", "askengine", "eval_test.go")).read()
m = re.search(r'if len\(rows\) != (\d+) \{', src)
ok = len(rows) == 21 and counts == want_counts and m and m.group(1) == "344"
msg = f"C2_additive_csv: new_rows={len(rows)} per_intent={counts} count_test={m.group(1) if m else 'none'} (want 21 / 344)"
print(("PASS" if ok else "FAIL") + " " + msg)
PY
)
note_py_result "$C2_OUT"

(
  cd "$ROOT/head"
  NOTTHOTT_DSN="$DSN_RO" go test -count=1 -run '^TestAskEval(All302Live|Count323|All302RoutingOffline)$' -v ./internal/askengine/
) >"$TMP_WORK/eval_live.log" 2>&1
if [ $? -eq 0 ] && grep -q 'total=344 pass=344 fail=0' "$TMP_WORK/eval_live.log" && ! grep -q -- '--- SKIP' "$TMP_WORK/eval_live.log"; then
  record_pass "C2_live_eval: 344/344 live PG rows green, 0 skips (323 frozen + 21 new)"
else
  record_fail "C2_live_eval: $(grep -E 'FAIL|total=|panic' "$TMP_WORK/eval_live.log" | tail -5)"
fi

# Snapshot DB statement count before preview (C12 no DB writes).
BEFORE_STMTS=$(psql -h /var/run/postgresql -U notthott -d oracle_v3_mega_2dbf92d8 -At -X -c 'SELECT count(*) FROM public.statements' 2>/dev/null || echo unknown)

# ---------------------------------------------------------------- start preview
DSN_FOR_PY="$DSN_RO"
export DSN_FOR_PY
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
export SERVER_PID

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
record_pass "C0_preview_ready: loopback server ready on $PORT (read-only DSN + PGOPTIONS)"

# ---------------------------------------------- C4-C11 live HTTP + SQL + UI gates
MAIN_OUT=$(ROOT="$ROOT" BASE_URL="$BASE_URL" WORK_DIR="$TMP_WORK" DSN_FOR_PY="$DSN_FOR_PY" python3 - <<'PY'
import csv, html, json, os, re, socket, subprocess, sys, urllib.parse, urllib.request
from collections import Counter
import warnings
warnings.filterwarnings("ignore", category=DeprecationWarning)
from jsonschema import Draft202012Validator, RefResolver

root = os.environ["ROOT"]
base = os.environ["BASE_URL"]
work_dir = os.environ["WORK_DIR"]
failures = []

def report(ok, label, detail=""):
    line = f"{label}" + (f": {detail}" if detail and not ok else (f" ({detail})" if detail else ""))
    print(("PASS " if ok else "FAIL ") + line, flush=True)
    if not ok:
        failures.append(line)

def api_raw(q):
    url = base + "/api/v1/ask?q=" + urllib.parse.quote(q, safe="")
    with urllib.request.urlopen(url, timeout=60) as r:
        return r.read()

def api(q):
    return json.loads(api_raw(q))

def html_raw(q):
    url = base + "/ask?q=" + urllib.parse.quote(q, safe="")
    with urllib.request.urlopen(url, timeout=60) as r:
        return r.read().decode("utf-8")

def strip_tags(s):
    s = re.sub(r"(?s)<script.*?</script>", " ", s)
    s = re.sub(r"<[^>]+>", " ", s)
    return re.sub(r"\s+", " ", html.unescape(s)).strip()

def psql(sql, extra_args=()):
    env = dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on", PGDATABASE="oracle_v3_mega_2dbf92d8")
    dsn_env = os.environ.get("DSN_FOR_PY", "")
    m = re.search(r"dbname=([^\s]+)", dsn_env)
    if m:
        env["PGDATABASE"] = m.group(1)
    p = subprocess.run(["psql", "-h", "/var/run/postgresql", "-U", "notthott", "-d", env["PGDATABASE"], "-At", "-X", "-v", "ON_ERROR_STOP=1", *extra_args, "-c", sql],
                       capture_output=True, text=True, env=env, timeout=60)
    if p.returncode != 0:
        raise RuntimeError(f"psql failed: {p.stderr.strip()}")
    return p.stdout.strip()

# DSN read-only enforced via options on psql session too.
ro_out = subprocess.run(["psql", os.environ["DSN_FOR_PY"], "-At", "-X", "-c", "SHOW transaction_read_only"],
                        capture_output=True, text=True, env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"), timeout=30)

# C4 per-intent samples with SQL parity.
samples = [
    # (query, status, intent, view_kind, view_mode)
    ("who trains Mining in Orgrimmar?", "answered", "trainer.profession_in_zone", "trainer_profession_in_zone", "profession_trainers"),
    ("where is the mining trainer in Orgrimmar?", "answered", "trainer.profession_in_zone", "trainer_profession_in_zone", "profession_trainers"),
    ("what does Brother Wilhelm teach?", "partial", "trainer.spells_taught_by", "trainer_spells_taught_by", "trainer_spells"),
    ("which spells does Brother Wilhelm teach?", "partial", "trainer.spells_taught_by", "trainer_spells_taught_by", "trainer_spells"),
    ("how much does training spell 116 cost?", "answered", "trainer.spells_taught_by", "trainer_spells_taught_by", "trainer_cost"),
    ("what does Tharynn Bouden sell?", "answered", "vendors.stock_by_npc", "vendor_stock_by_npc", "vendor_stock"),
    ("how many items does Tharynn Bouden sell?", "answered", "vendors.stock_by_npc", "vendor_stock_by_npc", "vendor_stock"),
    ("what is on vendor 66's stock?", "answered", "vendors.stock_by_npc", "vendor_stock_by_npc", "vendor_stock"),
    ("what can Gorishi Hive Guard drop?", "answered", "npc.drops", "npc_drops", "npc_drops"),
    ("what can NPC 10040 drop?", "answered", "npc.drops", "npc_drops", "npc_drops"),
    ("how much does Coarse Thread cost?", "answered", "item.price", "item_price", "item_price"),
    ("what does item 2320 sell for?", "answered", "item.price", "item_price", "item_price"),
]

c4_errors = []
c8_errors = []
prov_pairs = set()
expected_layers = Counter()
for q, st, intent, vk, vm in samples:
    d = api(q)
    h = html_raw(q)
    v = d.get("view") or {}
    rows = v.get("rows") or []
    tm = v.get("total_matching")
    html_rows = h.count('data-rows-view-row="1"')
    if (d["status"], d["intent"], v.get("kind"), v.get("mode")) != (st, intent, vk, vm):
        c4_errors.append(f"{q!r}: got status={d['status']} intent={d['intent']} kind={v.get('kind')} mode={v.get('mode')}")
    if not (tm == len(rows) == html_rows):
        c4_errors.append(f"{q!r}: total_matching={tm} len(rows)={len(rows)} html_rows={html_rows}")
    for needle in (f'data-ask-status="{st}"', f'data-ask-intent="{intent}"', f'data-rows-view="{vk}"'):
        if needle not in h:
            c4_errors.append(f"{q!r}: HTML missing {needle}")
    if not re.search(r">\[[^\]]+\]</a>", h):
        c4_errors.append(f"{q!r}: HTML has no [Name] bracket link")
    # API/HTML parity (C8)
    hs, hi = re.search(r'data-ask-status="([^"]*)"', h), re.search(r'data-ask-intent="([^"]*)"', h)
    if not hs or not hi or hs.group(1) != d["status"] or hi.group(1) != d["intent"]:
        c8_errors.append(f"{q!r}: HTML status/intent mismatch vs API")
    # Row-level provenance + collect layer/build pairs for C6.
    for r in rows[:20]:
        if not r.get("layer") or not r.get("build"):
            c4_errors.append(f"{q!r}: row missing layer/build")
    for entry in (v.get("provenance") or []):
        m = re.match(r"^(.+) \(([^)]+)\)$", entry)
        if m:
            prov_pairs.add((m.group(1), m.group(2)))
    for l in (d.get("layers") or []):
        if l.get("layer") and l.get("build"):
            prov_pairs.add((l["layer"], l["build"]))

# Direct SQL parity checks per intent.
sql_makaru = psql("""SELECT count(*) FROM v_field_provenance sub
JOIN v_field_provenance z ON z.kind='npc' AND z.entity_id=sub.entity_id AND z.property='zone'
WHERE sub.kind='npc' AND sub.property='subname' AND lower(sub.value_json #>> '{}')=lower('Mining Trainer')
AND z.value_json #>> '{}'='1637'""")
if int(sql_makaru) != api("who trains Mining in Orgrimmar?")["view"]["total_matching"]:
    c4_errors.append(f"SQL Makaru label count {sql_makaru} != API total_matching")
sql_bw = psql("""SELECT count(DISTINCT j.el->>'spell_id') FROM v_field_provenance ts, jsonb_array_elements(ts.value_json::jsonb) AS j(el)
WHERE ts.kind='trainer_service' AND ts.property='trainers' AND j.el->>'npc_id'='927'""")
if int(sql_bw) != 147 or api("what does Brother Wilhelm teach?")["view"]["total_matching"] != int(sql_bw):
    c4_errors.append(f"SQL Brother Wilhelm spell count {sql_bw} != 147")
sql_vend = psql("SELECT jsonb_array_length(value_json::jsonb) FROM v_field_provenance WHERE kind='vendor' AND property='stock' AND entity_id='66'")
if int(sql_vend) != 21 or api("what does Tharynn Bouden sell?")["view"]["total_matching"] != int(sql_vend):
    c4_errors.append(f"SQL Tharynn stock count {sql_vend} != 21")
sql_drops = psql("""SELECT count(*) FROM (SELECT DISTINCT item.entity_id, item.property
FROM v_field_provenance item, jsonb_array_elements(item.value_json::jsonb) AS e(el)
WHERE item.kind='item_source' AND item.property IN ('designed','recorded')
AND e.el->>'source_kind'='npc' AND e.el->>'source_id'='10040') t""")
if int(sql_drops) != api("what can NPC 10040 drop?")["view"]["total_matching"]:
    c4_errors.append(f"SQL NPC 10040 drops count {sql_drops} != API total_matching")
sql_buy = psql("SELECT value_json #>> '{}' FROM v_field_provenance WHERE kind='item' AND property='buy_price' AND entity_id='2320'")
sql_sell = psql("SELECT value_json #>> '{}' FROM v_field_provenance WHERE kind='item' AND property='sell_price' AND entity_id='2320'")
pv = api("how much does Coarse Thread cost?")["view"]["rows"][0]
if pv["buy_price"] != int(sql_buy) or pv["sell_price"] != int(sql_sell) or (pv["buy_price"], pv["sell_price"]) != (10, 2):
    c4_errors.append(f"Coarse Thread price {pv['buy_price']}/{pv['sell_price']} != SQL {sql_buy}/{sql_sell} or expected 10/2")

# Misroute fixes: none of these may land in quest.money.
for q in ("how much does Coarse Thread cost?", "what does Coarse Thread cost?", "what does item 2320 sell for?", "how much does training spell 116 cost?", "how much does training Frostbolt cost?"):
    d = api(q)
    if d["intent"] == "quest.money":
        c4_errors.append(f"{q!r} misrouted to quest.money")
# D5 frozen Jitters row unchanged live.
dj = api("what does Jitters drop?")
if (dj["intent"], dj["reason"]) != ("item.fact", "item_not_found"):
    c4_errors.append(f"frozen 'what does Jitters drop?' changed -> {dj['intent']}/{dj['reason']}")
# Linen Cloth ambiguity preserved.
dl = api("Where does Linen Cloth drop?")
if dl["status"] != "ambiguous":
    c4_errors.append("Linen Cloth ambiguity row not ambiguous")

report(not c4_errors, "C4_per_intent_samples_and_sql_parity", "; ".join(c4_errors[:6]))

# C5 honest-empty + copy rules.
empty_cases = [
    ("what can Jitters drop?", "npc_drop_sources_not_recorded"),
    ("what can NPC 288 drop?", "npc_drop_sources_not_recorded"),
    ("what does Marshal McBride sell?", "vendor_stock_not_recorded"),
    ("what does Marshal McBride teach?", "trainer_services_not_recorded"),
    ("what does Makaru teach?", "trainer_services_not_recorded"),
    ("who trains Engineering in Orgrimmar?", "profession_trainer_not_recorded"),
    ("who trains Mining in Atlantis?", "zone_not_found"),
]
c5_errors = []
for q, reason in empty_cases:
    d = api(q)
    h = html_raw(q)
    txt = strip_tags(h[h.find('id="ask-result"'):])
    bl = d["body"].lower()
    if d["status"] != "not_found" or d.get("reason") != reason:
        c5_errors.append(f"{q!r}: status={d['status']} reason={d.get('reason')} want not_found/{reason}")
    if d.get("view") is not None:
        c5_errors.append(f"{q!r}: view non-null on not_found")
    if "held" not in bl and "not recorded" not in bl:
        c5_errors.append(f"{q!r}: API body lacks held/not recorded")
    for bad in ("does not exist", "never", "sells nothing"):
        if bad in bl or bad in txt.lower():
            c5_errors.append(f"{q!r}: forbidden phrase {bad!r}")
    if "Reported, not guessed." not in d["body"] or "Reported, not guessed." not in txt:
        c5_errors.append(f"{q!r}: Reported, not guessed. missing (api={'Reported, not guessed.' in d['body']}, html={'Reported, not guessed.' in txt})")
    if hs := re.search(r'data-ask-status="([^"]*)"', h):
        if hs.group(1) != "not_found":
            c5_errors.append(f"{q!r}: HTML status {hs.group(1)} != not_found")
    else:
        c5_errors.append(f"{q!r}: HTML missing data-ask-status")
nonv = api("what does Marshal McBride sell?")["body"].lower()
if "no vendor stock rows held for this npc" not in nonv:
    c5_errors.append("non-vendor NPC body missing 'no vendor stock rows held for this NPC'")
report(not c5_errors, "C5_honest_empty_codes_and_bodies", "; ".join(c5_errors[:8]))

# C6 provenance: every layer/build pair exists on statements rows; expected layers present.
prov_reds = 0
prov_bad = []
for layer, build in sorted(prov_pairs):
    cnt = int(psql(f"SELECT count(*) FROM public.statements WHERE layer = '{layer}' AND target_build = '{build}'"))
    if cnt <= 0:
        prov_reds += 1
        prov_bad.append(f"{layer} ({build}) not in statements")
joined_prov = " ".join(f"{l} ({b})" for l, b in prov_pairs)
for want in ("world:eglink (1.60.1.71542)", "world:questie (1.60.1.69893)", "world:polestar", "client (1.60.1.71619)"):
    if want not in joined_prov:
        prov_bad.append(f"expected layer marker missing: {want}")
report(prov_reds == 0 and not prov_bad, "C6_provenance_layers_builds_match_statements", f"provenance_reds={prov_reds} " + "; ".join(prov_bad))

# C7 determinism: byte-identical API JSON and HTML (and HTML result block).
c7_errors = []
for q in [s[0] for s in samples[:10]] + ["what can NPC 288 drop?", "what profession makes a Linen Bag?"]:
    a1, a2 = api_raw(q), api_raw(q)
    h1, h2 = html_raw(q), html_raw(q)
    i1, i2 = h1.find('id="ask-result"'), h2.find('id="ask-result"')
    b1 = h1[i1:h1.find("</section>", i1)] if i1 >= 0 else ""
    b2 = h2[i2:h2.find("</section>", i2)] if i2 >= 0 else ""
    if a1 != a2 or h1 != h2 or b1 != b2 or not b1:
        c7_errors.append(q)
report(not c7_errors, "C7_determinism_byte_identical_json_html", f"mismatches={c7_errors[:3]}")

# C8 parity on miss queries too.
for q, _ in empty_cases:
    d, h = api(q), html_raw(q)
    hs, hi = re.search(r'data-ask-status="([^"]*)"', h), re.search(r'data-ask-intent="([^"]*)"', h)
    if not hs or not hi or hs.group(1) != d["status"] or hi.group(1) != d["intent"]:
        c8_errors.append(f"{q!r}: miss status/intent parity failed")
report(not c8_errors, "C8_api_html_parity_status_intent_counts", "; ".join(c8_errors[:5]))

# C9 OpenAPI conformance: new views + 25-query regression sanity set incl dungeon kinds.
spec = json.loads(urllib.request.urlopen(base + "/api/v1/openapi.json", timeout=30).read())
resolver = RefResolver.from_schema(spec)
validator = Draft202012Validator(spec["components"]["schemas"]["AskResult"], resolver=resolver)
view_kinds_in_spec = {e.get("$ref") for e in spec["components"]["schemas"]["AskResult"]["properties"]["view"]["anyOf"] if "$ref" in e}
new_schema_refs = {"#/components/schemas/AskTrainerProfessionView", "#/components/schemas/AskTrainerSpellsView", "#/components/schemas/AskVendorStockView", "#/components/schemas/AskNPCDropsView", "#/components/schemas/AskItemPriceView"}
oa_queries = [s[0] for s in samples] + [
    "who trains Engineering in Orgrimmar?", "who trains Mining in Atlantis?",
    "what does Marshal McBride sell?", "what does Marshal McBride teach?",
    "how much does training Frostbolt cost?", "what can NPC 288 drop?", "what can Jitters drop?",
    "how much does Coarse Thread cost?", "what does Coarse Thread cost?", "how much is item 2320?",
    "what is the price of item 19019?", "what does item 2320 sell for?", "how many items does Tharynn Bouden sell?",
    "what profession makes a Linen Bag?", "what item teaches Frostbolt?", "what reputation is required for Thunderfury?",
    "what loot drops in Uldaman?", "what level do I learn Frostbolt?", "what trainer service teaches Mining?",
    "Where does Linen Cloth drop?", "What does Holy Strike rank 3 do?",
    "what level is Uldaman?", "what bosses are in Uldaman?", "what is the entrance to Uldaman?",
    "what level is Westfall?", "What level is Westfall?",
]
oa_bad = []
seen_kinds = set()
for q in oa_queries:
    d = api(q)
    errs = list(validator.iter_errors(d))
    if errs:
        oa_bad.append(f"{q!r}: {errs[0].message[:160]}")
    k = (d.get("view") or {}).get("kind")
    if k:
        seen_kinds.add(k)
need_new_kinds = {"trainer_profession_in_zone", "trainer_spells_taught_by", "vendor_stock_by_npc", "npc_drops", "item_price"}
need_dungeons = {"dungeon_level", "dungeon_bosses", "dungeon_entrance"}
report(not oa_bad and new_schema_refs <= view_kinds_in_spec and need_new_kinds <= seen_kinds and need_dungeons <= seen_kinds and len(oa_queries) >= 25,
       "C9_openapi_askresult_conformance", f"queries={len(oa_queries)} new_kinds_seen={sorted(seen_kinds & need_new_kinds)} dungeon_kinds_seen={sorted(seen_kinds & need_dungeons)} errors={oa_bad[:3]}")

# C11 copy: §4 domain miss strings + what-we-hold block.
domain_expect = [
    ("what profession makes a Linen Bag?", "We hold no recipe or profession-craft data"),
    ("what item teaches Frostbolt?", "We hold no item-teaches-spell data"),
    ("what reputation is required for Thunderfury?", "We hold no item reputation-requirement data"),
    ("what loot drops in Uldaman?", "We hold no dungeon loot mapping"),
    ("what trainer service teaches Mining?", "We hold no trainer-service rows for professions (npc trainer labels are held)"),
    ("what level do I learn Frostbolt?", "We hold no spell learn-level table"),
]
c11_errors = []
for q, main_want in domain_expect:
    d = api(q)
    txt = strip_tags(html_raw(q))
    if d["main"] != main_want or d["status"] != "not_found":
        c11_errors.append(f"{q!r}: main={d['main']!r} want {main_want!r}")
    for needle in ("Our held layers have no ", "statements (build ", "We do hold:", "Reported, not guessed."):
        if needle not in d["body"]:
            c11_errors.append(f"{q!r}: API body missing {needle!r}")
    if "Reported, not guessed." not in txt:
        c11_errors.append(f"{q!r}: HTML missing Reported, not guessed.")
lb = api("what profession makes a Linen Bag?")
lh = html_raw("what profession makes a Linen Bag?")
if not re.search(r'<a [^>]*href="/items/\d+"[^>]*>\[Linen Bag\]</a>', lh):
    c11_errors.append("Linen Bag held record bracket link missing in HTML")
if "/items/" not in lb["body"]:
    c11_errors.append("Linen Bag held record URL missing in API body")
report(not c11_errors, "C11_domain_miss_copy_and_held_links", "; ".join(c11_errors[:5]))

# C10 UI gates: JS-off render (plain HTTP already JS-off), script tags, 12px floor, Impeccable, density, tooltips.
ui_errors = []
# One representative non-empty view per intent.
five_queries = [
    "who trains Mining in Orgrimmar?",
    "what does Brother Wilhelm teach?",
    "what does Tharynn Bouden sell?",
    "what can Gorishi Hive Guard drop?",
    "how much does Coarse Thread cost?",
]
for q in five_queries:
    h = html_raw(q)
    if 'data-rows-view=' not in h or 'data-rows-view-row="1"' not in h:
        ui_errors.append(f"{q!r}: JS-off HTML lacks server-rendered rows")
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
    for q in five_queries:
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

# Density CLI against budget file in repo.
dens = subprocess.run(["python3", "-B", os.path.join(root, "toolkit", "scripts", "density_budget.py"),
                       "--base", base, "--budget", os.path.join(root, "toolkit", "density-budget.json"), "--json"],
                      cwd=work_dir, capture_output=True, text=True, env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1"), timeout=180)
try:
    dj = json.loads(dens.stdout)
    if dens.returncode != 0 or dj.get("breaches") != []:
        ui_errors.append(f"density breaches: {dj.get('breaches')}")
except Exception as e:
    ui_errors.append(f"density parse failed: {str(e)[:80]} stdout={dens.stdout[:120]}")

# Link tooltips + overflow via local node playwright (zero network installs).
import glob as _glob
node_paths = [p for p in _glob.glob("/home/ian/.npm/_npx/*/node_modules") if os.path.isdir(os.path.join(p, "playwright"))]
chrome_bins = sorted(_glob.glob("/home/ian/.cache/ms-playwright/chromium-*/chrome-linux64/chrome"))
if not node_paths or not chrome_bins:
    ui_errors.append("local node playwright or chromium binary missing")
else:
    js_path = os.path.join(work_dir, "check_tooltips.js")
    with open(js_path, "w") as _jf:
        _jf.write(r"""
const { chromium } = require('playwright');
(async () => {
  const base = process.argv[2];
  const qs = JSON.parse(process.argv[3]);
  const browser = await chromium.launch({ executablePath: process.argv[4], args: ['--no-sandbox'] });
  let bad = 0;
  for (const q of qs) {
    for (const vp of [{width:1440,height:900},{width:390,height:844}]) {
      const page = await browser.newPage({ viewport: vp });
      const errs = [];
      page.on('pageerror', e => errs.push(String(e)));
      await page.goto(base + '/ask?q=' + encodeURIComponent(q), { waitUntil: 'networkidle' });
      const ov = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
      const link = page.locator('#ask-result a[data-notthott]').first();
      let ok = false;
      if (await link.count() > 0) {
        await link.focus();
        try {
          await page.waitForSelector('#notthott-tip', { state: 'visible', timeout: 5000 });
          const t = await page.locator('#notthott-tip').innerText();
          if (t.trim().length > 0) ok = true;
          await page.keyboard.press('Escape');
        } catch (e) {}
      }
      if (!ok || ov || errs.length) { bad++; console.error('TIPFAIL', q, vp.width, ok, ov, errs.length); }
      await page.close();
    }
  }
  await browser.close();
  process.exit(bad ? 1 : 0);
})();
""")
    np = subprocess.run(["node", js_path, base, json.dumps(five_queries), chrome_bins[-1]],
                        env=dict(os.environ, NODE_PATH=node_paths[0]), capture_output=True, text=True, timeout=180)
    if np.returncode != 0:
        ui_errors.append(f"playwright tooltip/overflow check failed: {(np.stderr or np.stdout)[-200:]}")

report(not ui_errors and imp_nonadv == 0, "C10_ui_gates_js_off_scripts_12px_impeccable_density_tooltips",
       f"impeccable_non_advisory={imp_nonadv} " + "; ".join(ui_errors[:5]))

# C12 read-only session & DB unchanged check (port release verified in bash).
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

# Release port & verify port free BEFORE SUMMARY.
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

AFTER_STMTS=$(psql -h /var/run/postgresql -U notthott -d oracle_v3_mega_2dbf92d8 -At -X -c 'SELECT count(*) FROM public.statements' 2>/dev/null || echo unknown)
if [ "$BEFORE_STMTS" != "unknown" ] && [ "$BEFORE_STMTS" = "$AFTER_STMTS" ]; then
  record_pass "C12_no_db_writes: statements count unchanged ($BEFORE_STMTS)"
else
  record_fail "C12_no_db_writes: statements before=$BEFORE_STMTS after=$AFTER_STMTS"
fi

printf 'SUMMARY pass=%d fail=%d py_rc=%d port_released=%d\n' "$PASS_COUNT" "$FAIL_COUNT" "$PY_RC" "$released"
[ "$FAIL_COUNT" -eq 0 ] && [ "$PY_RC" -eq 0 ] && [ "$released" -eq 1 ]
