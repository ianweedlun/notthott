#!/usr/bin/env bash
# verify_openapi_align.sh — Verify OpenAPI ZoneLevelRange / DungeonEncounter / ItemSet
# schema alignment against held zone, dungeon, item-set, and other record responses.
#
# Env:
#   PORT          loopback preview port (default 18605; any free loopback port in
#                 1024..65535 except 8123; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Validates API JSON against
#                 ${EXTERNAL_BASE}/api/v1/openapi.json (the target's own published schema).
#                 Intended for pre-fix sabotage runs against production :8123.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18605}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_range port=$PORT (production port 8123 is never used by this script)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-openapi-align.XXXXXX)"
SERVER_PID=""
P_COUNT=0
F_COUNT=1

cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    for _ in $(seq 1 25); do
      kill -0 "$SERVER_PID" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
else
  if ! [[ "$PORT" =~ ^[0-9]+$ ]] || [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ] || [ "$PORT" -eq 8123 ]; then
    echo "FAIL refused_port_range port=$PORT (allowed integer 1024-65535 except 8123)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi

  BASE_URL="http://127.0.0.1:${PORT}"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/api/v1/openapi.json" 2>/dev/null || true)"
    if [[ "$CODE" == "200" ]]; then
      READY=1
      break
    fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      echo "FAIL server_process_exited_early"
      tail -20 "$TMP_WORK/server.log" || true
      echo "SUMMARY pass_count=0 fail_count=1"
      exit 1
    fi
    sleep 0.2
  done
  if [[ "$READY" != "1" ]]; then
    echo "FAIL server_ready_timeout port=$PORT"
    tail -20 "$TMP_WORK/server.log" || true
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
fi

python3 - "$BASE_URL" "$DSN_RO" "$EXTERNAL_BASE" "$TMP_WORK/result.json" <<'PY'
import copy
import json
import os
import subprocess
import sys
import urllib.error
import urllib.request
import warnings

warnings.filterwarnings("ignore")

import jsonschema

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
IS_EXTERNAL = bool(sys.argv[3])
RESULT_FILE = sys.argv[4]

pass_count = 0
fail_count = 0


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))


def fetch(url):
    try:
        req = urllib.request.Request(url, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


def sql_ids(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True,
        text=True,
        timeout=60,
    )
    if r.returncode != 0:
        raise RuntimeError(f"psql failed: {r.stderr[:400]}")
    return [line.strip() for line in r.stdout.splitlines() if line.strip()]


# 1. Fetch served /api/v1/openapi.json and build RefResolver
c_spec, raw_spec = fetch(BASE + "/api/v1/openapi.json")
spec = json.loads(raw_spec) if c_spec == 200 else {}
report(c_spec == 200 and bool(spec.get("components")), "served_openapi_fetch", f"status={c_spec}")

if not spec:
    with open(RESULT_FILE, "w") as f:
        json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
    sys.exit(1)

resolver = jsonschema.RefResolver.from_schema(spec)


def make_validator(schema_name):
    schema = {"$ref": f"#/components/schemas/{schema_name}"}
    return jsonschema.Draft7Validator(schema, resolver=resolver)


def validate_instance(validator, inst):
    errs = list(validator.iter_errors(inst))
    return [
        f"path={'/'.join(str(p) for p in e.absolute_path) or '$'} validator={e.validator} msg={e.message[:140]}"
        for e in errs
    ]


if not IS_EXTERNAL:
    zlr_method_enum = (
        spec.get("components", {})
        .get("schemas", {})
        .get("ZoneLevelRange", {})
        .get("properties", {})
        .get("method", {})
        .get("enum", [])
    )
    report(
        "anchor_forever" in zlr_method_enum,
        "served_openapi_contains_anchor_forever",
        f"enum_len={len(zlr_method_enum)}",
    )

# 2. Zones: all reference_fact zones (17, 40) + 48 others = 50 zones against ZoneRecord
zone_val = make_validator("ZoneRecord")
ref_zone_ids = sql_ids(
    "SELECT DISTINCT entity_id FROM public.statements "
    "WHERE kind='zone' AND value_json::text LIKE '%reference_fact%' ORDER BY entity_id"
)
for zid in ("17", "40"):
    if zid not in ref_zone_ids:
        ref_zone_ids.append(zid)
other_zone_ids = sql_ids(
    "SELECT DISTINCT entity_id FROM public.v_field_provenance "
    "WHERE kind='zone' AND property='name' ORDER BY entity_id LIMIT 60"
)
zone_ids = list(ref_zone_ids)
for zid in other_zone_ids:
    if zid not in zone_ids:
        zone_ids.append(zid)
    if len(zone_ids) >= 50:
        break

zone_ok = 0
zone_errs = []
zone_payloads = {}
for zid in zone_ids:
    code, raw = fetch(f"{BASE}/api/v1/zones/{zid}")
    if code != 200:
        zone_errs.append(f"zone={zid} status={code}")
        continue
    inst = json.loads(raw)
    zone_payloads[zid] = inst
    errs = validate_instance(zone_val, inst)
    if errs:
        zone_errs.append(f"zone={zid} {errs[0]}")
    else:
        zone_ok += 1

for e in zone_errs[:10]:
    print(f"INFO zone_schema_fail {e}")
report(
    len(zone_ids) == 50 and zone_ok == 50 and not zone_errs,
    "zones_50_schema_valid",
    f"valid={zone_ok}/{len(zone_ids)} errs={len(zone_errs)}",
)

# 3. Dungeons: 140 random IDs + explicit [109, 189, 209, 230, 36, 129]
dungeon_val = make_validator("DungeonRecord")
dungeon_sample_ids = sql_ids(
    "SELECT entity_id FROM public.statements WHERE kind='dungeon' ORDER BY random() LIMIT 140"
)
dungeon_200 = 0
dungeon_ok = 0
dungeon_errs = []
dungeon_cache = {}
for did in dungeon_sample_ids:
    if did in dungeon_cache:
        code, inst = dungeon_cache[did]
    else:
        code, raw = fetch(f"{BASE}/api/v1/dungeons/{did}")
        inst = json.loads(raw) if code == 200 else None
        dungeon_cache[did] = (code, inst)
    if code != 200:
        continue
    dungeon_200 += 1
    errs = validate_instance(dungeon_val, inst)
    if errs:
        dungeon_errs.append(f"dungeon={did} {errs[0]}")
    else:
        dungeon_ok += 1

for e in dungeon_errs[:10]:
    print(f"INFO dungeon_schema_fail {e}")
report(
    dungeon_200 >= 100 and dungeon_ok == dungeon_200 and not dungeon_errs,
    "dungeons_random_sample_schema_valid",
    f"valid={dungeon_ok}/{dungeon_200} (sampled={len(dungeon_sample_ids)}) errs={len(dungeon_errs)}",
)

explicit_dungeons = ["109", "189", "209", "230", "36", "129"]
exp_d_ok = 0
exp_d_errs = []
for did in explicit_dungeons:
    code, raw = fetch(f"{BASE}/api/v1/dungeons/{did}")
    if code != 200:
        exp_d_errs.append(f"dungeon={did} status={code}")
        continue
    inst = json.loads(raw)
    dungeon_cache[did] = (code, inst)
    errs = validate_instance(dungeon_val, inst)
    if errs:
        exp_d_errs.append(f"dungeon={did} {errs[0]}")
    else:
        exp_d_ok += 1

for e in exp_d_errs[:10]:
    print(f"INFO explicit_dungeon_fail {e}")
report(
    exp_d_ok == len(explicit_dungeons) and not exp_d_errs,
    "dungeons_explicit_6_schema_valid",
    f"valid={exp_d_ok}/{len(explicit_dungeons)}",
)

# Negative type-preservation checks on dungeon 109
d109_code, d109_inst = dungeon_cache.get("109", (0, None))
if d109_code == 200 and d109_inst and (d109_inst.get("fields") or {}).get("encounters"):
    neg1 = copy.deepcopy(d109_inst)
    neg1["fields"]["encounters"][0]["match"] = "bogus_value"
    neg1["fields"]["encounters"][0]["boss_npc"] = {"id": "not-an-int"}
    neg1_errs = validate_instance(dungeon_val, neg1)
    report(
        len(neg1_errs) > 0,
        "dungeon_negative_bogus_match_and_boss_npc",
        f"errs={len(neg1_errs)}",
    )

    neg2 = copy.deepcopy(d109_inst)
    neg2["fields"]["encounters"][0]["id"] = "string-id"
    neg2_errs = validate_instance(dungeon_val, neg2)
    report(
        len(neg2_errs) > 0,
        "dungeon_negative_string_encounter_id",
        f"errs={len(neg2_errs)}",
    )
else:
    report(False, "dungeon_negative_bogus_match_and_boss_npc", "dungeon 109 missing encounters")
    report(False, "dungeon_negative_string_encounter_id", "dungeon 109 missing encounters")

# 4. Item sets: 140 random IDs + explicit [1576, 1593]
itemset_val = make_validator("ItemSetRecord")
itemset_sample_ids = sql_ids(
    "SELECT entity_id FROM public.statements WHERE kind='item_set' ORDER BY random() LIMIT 140"
)
itemset_200 = 0
itemset_ok = 0
itemset_errs = []
itemset_cache = {}
for isid in itemset_sample_ids:
    if isid in itemset_cache:
        code, inst = itemset_cache[isid]
    else:
        code, raw = fetch(f"{BASE}/api/v1/item-sets/{isid}")
        inst = json.loads(raw) if code == 200 else None
        itemset_cache[isid] = (code, inst)
    if code != 200:
        continue
    itemset_200 += 1
    errs = validate_instance(itemset_val, inst)
    if errs:
        itemset_errs.append(f"item_set={isid} {errs[0]}")
    else:
        itemset_ok += 1

for e in itemset_errs[:10]:
    print(f"INFO itemset_schema_fail {e}")
report(
    itemset_200 >= 100 and itemset_ok == itemset_200 and not itemset_errs,
    "itemsets_random_sample_schema_valid",
    f"valid={itemset_ok}/{itemset_200} (sampled={len(itemset_sample_ids)}) errs={len(itemset_errs)}",
)

exp_is_ok = 0
exp_is_errs = []
for isid in ("1576", "1593"):
    code, raw = fetch(f"{BASE}/api/v1/item-sets/{isid}")
    if code != 200:
        exp_is_errs.append(f"item_set={isid} status={code}")
        continue
    inst = json.loads(raw)
    itemset_cache[isid] = (code, inst)
    members_val = (inst.get("fields") or {}).get("members")
    members_shape_ok = members_val is None or isinstance(members_val, list)
    errs = validate_instance(itemset_val, inst)
    if errs or not members_shape_ok:
        exp_is_errs.append(f"item_set={isid} members_ok={members_shape_ok} {errs[:1]}")
    else:
        exp_is_ok += 1

for e in exp_is_errs[:10]:
    print(f"INFO explicit_itemset_fail {e}")
report(
    exp_is_ok == 2 and not exp_is_errs,
    "itemsets_explicit_1576_1593_schema_valid",
    f"valid={exp_is_ok}/2",
)

# Negative type check on item set 1576
is1576_code, is1576_inst = itemset_cache.get("1576", (0, None))
if is1576_code == 200 and is1576_inst:
    neg_is = copy.deepcopy(is1576_inst)
    neg_is["fields"]["members"] = "not-an-array"
    neg_is_errs = validate_instance(itemset_val, neg_is)
    report(
        len(neg_is_errs) > 0,
        "itemset_negative_string_members",
        f"errs={len(neg_is_errs)}",
    )
else:
    report(False, "itemset_negative_string_members", "item_set 1576 unavailable")

# 5. Other 6 record kinds (15 each = 90) non-regression sample
other_kinds = [
    ("item", "name", "items", "ItemRecord"),
    ("spell", "name", "spells", "SpellRecord"),
    ("quest", "title", "quests", "QuestRecord"),
    ("npc", "name", "npcs", "NpcRecord"),
    ("object", "name", "objects", "ObjectRecord"),
    ("faction", "name", "factions", "FactionRecord"),
]
other_total = 0
other_ok = 0
other_errs = []
for sql_kind, prop, route_seg, schema_name in other_kinds:
    val = make_validator(schema_name)
    ids = sql_ids(
        f"SELECT DISTINCT entity_id FROM public.v_field_provenance "
        f"WHERE kind='{sql_kind}' AND property='{prop}' ORDER BY entity_id LIMIT 15"
    )
    for eid in ids:
        other_total += 1
        code, raw = fetch(f"{BASE}/api/v1/{route_seg}/{eid}")
        if code != 200:
            other_errs.append(f"{sql_kind}={eid} status={code}")
            continue
        errs = validate_instance(val, json.loads(raw))
        if errs:
            other_errs.append(f"{sql_kind}={eid} {errs[0]}")
        else:
            other_ok += 1

for e in other_errs[:10]:
    print(f"INFO other_kind_fail {e}")
report(
    other_total == 90 and other_ok == 90 and not other_errs,
    "other_6_kinds_90_schema_valid",
    f"valid={other_ok}/{other_total}",
)

# 6. In self-start mode, verify JSON payload parity vs live prod http://127.0.0.1:8123
if not IS_EXTERNAL:
    PROD = "http://127.0.0.1:8123"
    parity_checks = [
        ("zone_17_level_range", f"/api/v1/zones/17", lambda d: d.get("level_range")),
        ("zone_40_level_range", f"/api/v1/zones/40", lambda d: d.get("level_range")),
        ("dungeon_109_fields", f"/api/v1/dungeons/109", lambda d: d.get("fields")),
        ("dungeon_209_fields", f"/api/v1/dungeons/209", lambda d: d.get("fields")),
        ("itemset_1576_members", f"/api/v1/item-sets/1576", lambda d: (d.get("fields") or {}).get("members")),
    ]
    parity_ok = 0
    for label, path, extract in parity_checks:
        c_prev, r_prev = fetch(BASE + path)
        c_prod, r_prod = fetch(PROD + path)
        if c_prev == 200 and c_prod == 200 and extract(json.loads(r_prev)) == extract(json.loads(r_prod)):
            parity_ok += 1
        else:
            print(f"INFO parity_mismatch {label} prev={c_prev} prod={c_prod}")
    report(
        parity_ok == len(parity_checks),
        "prod_payload_parity_5_of_5",
        f"matched={parity_ok}/{len(parity_checks)}",
    )

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
PY_RC=$?

if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
elif [[ "$PY_RC" -ne 0 ]]; then
  echo "FAIL python_harness_crashed rc=$PY_RC"
  F_COUNT=$((F_COUNT + 1))
fi

if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
  kill "$SERVER_PID" 2>/dev/null || true
  for _ in $(seq 1 25); do
    kill -0 "$SERVER_PID" 2>/dev/null || break
    sleep 0.2
  done
  kill -9 "$SERVER_PID" 2>/dev/null || true
  wait "$SERVER_PID" 2>/dev/null || true
fi
SERVER_PID=""

if [[ -z "$EXTERNAL_BASE" ]]; then
  if python3 - "$PORT" <<'PY'
import socket, sys
p = int(sys.argv[1])
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind(("127.0.0.1", p))
    sys.exit(0)
except OSError:
    sys.exit(1)
finally:
    s.close()
PY
  then
    echo "PASS cleanup_port_released port=$PORT"
  else
    echo "FAIL cleanup_port_released port=$PORT still bound"
    F_COUNT=$((F_COUNT + 1))
  fi
fi

rm -rf "$TMP_WORK"
trap - EXIT INT TERM
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
