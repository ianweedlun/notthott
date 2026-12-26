#!/usr/bin/env bash
# verify_quest_objective_pins.sh — Verify kill-objective spawn map pins with HTML/API parity.
#
# Env:
#   PORT          loopback preview port (default 18401; allowed preview ranges:
#                 18401-18403 or 18480-18489; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS and options='-c default_transaction_read_only=on'.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT, checks SQL ground-truth spawn points vs API map_pins and HTML
# #8fb3e8 markers / (O) links / legend, checks OpenAPI enum/paths and jsonschema
# QuestRecord validity, trap-kills its preview PID, confirms the port is free, and
# prints one PASS|FAIL line per check followed by SUMMARY pass_count=N fail_count=M.
# Uses inline python heredoc only (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18401}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
BASE_SHA="048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_8123 (production port is never used by this script)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-quest-obj-pins.XXXXXX)"
SERVER_PID=""
PORT_OK=1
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
  PORT_NUM=$((PORT))
  if ! { [[ "$PORT_NUM" -ge 18401 && "$PORT_NUM" -le 18403 ]] || [[ "$PORT_NUM" -ge 18480 && "$PORT_NUM" -le 18489 ]]; }; then
    echo "FAIL refused_port_range port=$PORT (allowed 18401-18403 or 18480-18489)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  # Refuse to start on an already-bound port (never kill another agent's server).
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
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/quests/12" 2>/dev/null || true)"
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

python3 - "$BASE_URL" "$DSN_RO" "$ROOT" "$BASE_SHA" "$TMP_WORK/result.json" <<'PY'
import json
import os
import subprocess
import sys
import urllib.error
import urllib.request

import jsonschema

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
ROOT = sys.argv[3]
BASE_SHA = sys.argv[4]
RESULT_FILE = sys.argv[5]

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


def fetch(path):
    # GET-only: urllib.request.urlopen with no data issues HTTP GET exclusively.
    try:
        req = urllib.request.Request(BASE + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


def sql_json_lines(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=60,
    )
    if r.returncode != 0:
        raise RuntimeError(f"psql failed: {r.stderr[:400]}")
    return [json.loads(line) for line in r.stdout.splitlines() if line.strip()]


def as_arr(v):
    if isinstance(v, str):
        v = json.loads(v)
    return v if isinstance(v, list) else []


# --- SQL ground truth: deterministic >=15 quests with >=1 kill objective + overlaps + no-G/T ---
base_ids = [r["entity_id"] for r in sql_json_lines(
    "SELECT json_build_object('entity_id', f.entity_id)::text FROM ("
    " SELECT f.entity_id FROM v_field_provenance f,"
    " LATERAL jsonb_array_elements(f.value_json::jsonb) el"
    " WHERE f.kind='quest' AND f.property='typed_objectives'"
    " AND el->>'kind'='kill' AND (el->>'target') ~ '^[0-9]+$' AND (el->>'target')::bigint > 0"
    " GROUP BY f.entity_id ORDER BY f.entity_id::bigint LIMIT 15) f"
)]
overlap_ids = [r["entity_id"] for r in sql_json_lines(
    "SELECT json_build_object('entity_id', q.entity_id)::text FROM v_field_provenance q"
    " WHERE q.kind='quest' AND q.property='typed_objectives' AND EXISTS ("
    "   SELECT 1 FROM jsonb_array_elements(q.value_json::jsonb) el"
    "   WHERE el->>'kind'='kill' AND (el->>'target') ~ '^[0-9]+$' AND (el->>'target')::bigint > 0"
    "   AND (EXISTS (SELECT 1 FROM v_field_provenance g WHERE g.kind='quest' AND g.entity_id=q.entity_id"
    "         AND g.property='givers' AND g.value_json::jsonb @> jsonb_build_array(jsonb_build_object('id', (el->>'target')::int)))"
    "     OR EXISTS (SELECT 1 FROM v_field_provenance f WHERE f.kind='quest' AND f.entity_id=q.entity_id"
    "         AND f.property='finishers' AND f.value_json::jsonb @> jsonb_build_array(jsonb_build_object('id', (el->>'target')::int)))))"
    " GROUP BY q.entity_id ORDER BY q.entity_id::bigint LIMIT 3"
)]
nogt_ids = [r["entity_id"] for r in sql_json_lines(
    "SELECT json_build_object('entity_id', q.entity_id)::text FROM v_field_provenance q"
    " WHERE q.kind='quest' AND q.property='typed_objectives' AND EXISTS ("
    "   SELECT 1 FROM jsonb_array_elements(q.value_json::jsonb) el"
    "   WHERE el->>'kind'='kill' AND (el->>'target') ~ '^[0-9]+$' AND (el->>'target')::bigint > 0"
    "     AND EXISTS (SELECT 1 FROM statements s WHERE s.kind='npc_spawn' AND s.entity_id=(el->>'target')"
    "                 AND s.property='points' AND s.layer='world:questie'))"
    "   AND NOT EXISTS (SELECT 1 FROM v_field_provenance g WHERE g.kind='quest' AND g.entity_id=q.entity_id"
    "                  AND g.property='givers' AND g.value_json::jsonb <> '[]'::jsonb)"
    "   AND NOT EXISTS (SELECT 1 FROM v_field_provenance f WHERE f.kind='quest' AND f.entity_id=q.entity_id"
    "                  AND f.property='finishers' AND f.value_json::jsonb <> '[]'::jsonb)"
    " GROUP BY q.entity_id ORDER BY q.entity_id::bigint LIMIT 3"
)]

sample_ids = []
for qid in ["12"] + base_ids + overlap_ids + nogt_ids:
    if qid not in sample_ids:
        sample_ids.append(qid)
qid_list = ",".join("'" + q + "'" for q in sample_ids + ["93"])

fields_by_q = {q: {} for q in sample_ids + ["93"]}
for r in sql_json_lines(
    f"SELECT json_build_object('entity_id', entity_id, 'property', property, 'value', value_json::text)::text"
    f" FROM v_field_provenance WHERE kind='quest' AND entity_id IN ({qid_list})"
    f" AND property IN ('givers','finishers','typed_objectives')"
):
    fields_by_q[r["entity_id"]][r["property"]] = json.loads(r["value"])


def npc_ids(arr):
    out = []
    for el in as_arr(arr):
        if isinstance(el, dict) and el.get("kind") == "npc" and isinstance(el.get("id"), (int, float)) and el["id"] > 0:
            nid = int(el["id"])
            if nid not in out:
                out.append(nid)
    return out


def kill_and_item_targets(arr):
    kills, items = [], []
    for el in as_arr(arr):
        if not isinstance(el, dict):
            continue
        t = el.get("target")
        if not isinstance(t, (int, float)) or int(t) != t or int(t) <= 0:
            continue
        tid = int(t)
        if el.get("kind") == "kill":
            if tid not in kills:
                kills.append(tid)
        elif el.get("kind") == "item" and tid not in items:
            items.append(tid)
    return kills, items


quest_meta = {}
all_npc_ids = {504, 95, 2251}
for qid in sample_ids + ["93"]:
    f = fields_by_q[qid]
    g = npc_ids(f.get("givers"))
    fi = npc_ids(f.get("finishers"))
    kills, items = kill_and_item_targets(f.get("typed_objectives"))
    quest_meta[qid] = {"givers": g, "finishers": fi, "kills": kills, "items": items}
    all_npc_ids.update(g)
    all_npc_ids.update(fi)
    all_npc_ids.update(kills)

npc_list = ",".join("'" + str(n) + "'" for n in sorted(all_npc_ids))
sql_points = {}  # npc_id -> {area_id: set[(x, y)]}
for r in sql_json_lines(
    f"SELECT json_build_object('entity_id', entity_id, 'value', value_json::text)::text"
    f" FROM statements WHERE kind='npc_spawn' AND property='points' AND layer='world:questie'"
    f" AND entity_id IN ({npc_list})"
):
    nid = int(r["entity_id"])
    for p in as_arr(json.loads(r["value"])):
        if not isinstance(p, dict):
            continue
        x, y, m = p.get("x"), p.get("y"), p.get("map")
        if not isinstance(x, (int, float)) or not isinstance(y, (int, float)) or not isinstance(m, (int, float)):
            continue
        if 0 <= x <= 100 and 0 <= y <= 100 and m > 0:
            sql_points.setdefault(nid, {}).setdefault(int(m), set()).add((float(x), float(y)))

area_ids = sorted({a for m in sql_points.values() for a in m})
area_list = ",".join(f"'{a}'" for a in area_ids) or "'40'"
uimap_by_area = {}
for r in sql_json_lines(
    f"SELECT json_build_object('entity_id', entity_id, 'value', value_json::text)::text"
    f" FROM statements WHERE kind='zone' AND property='uimap_id' AND entity_id IN ({area_list})"
    f" ORDER BY entity_id, rank DESC, guid ASC"
):
    a = int(r["entity_id"])
    v = json.loads(r["value"])
    if isinstance(v, str):
        v = json.loads(v) if v.strip().isdigit() else 0
    if a not in uimap_by_area and isinstance(v, (int, float)) and v > 0:
        uimap_by_area[a] = int(v)

uimap_to_areas = {}
for a, u in uimap_by_area.items():
    uimap_to_areas.setdefault(u, []).append(a)


def point_matches_area(nid, uimap, x, y):
    for a in uimap_to_areas.get(int(uimap), []):
        if (x, y) in sql_points.get(nid, {}).get(a, set()):
            return True
    return False


# --- 1. /quests/12 specific checks ---
code12, api12_raw = fetch("/api/v1/quests/12")
api12 = json.loads(api12_raw) if code12 == 200 else {}
pins12 = (api12.get("fields") or {}).get("map_pins")
if not isinstance(pins12, list):
    pins12 = []
uimap40 = uimap_by_area.get(40, 1436)
obj12 = {int(p["npc_id"]): p for p in pins12 if p.get("role") == "objective"}
obj12_ok = (504 in obj12 and 95 in obj12
            and all((obj12[n]["x_pct"], obj12[n]["y_pct"]) in sql_points.get(n, {}).get(40, set())
                    and obj12[n]["uimap_id"] == uimap40 for n in (504, 95)))
report(obj12_ok, "quest12_objective_pins_504_95_sql_match",
       f"obj_npcs={sorted(obj12)} expected_pair_pins={( {n: (obj12[n]['x_pct'], obj12[n]['y_pct']) for n in (504,95) if n in obj12} )} uimap40={uimap40}")

gt234 = [p for p in pins12 if int(p.get("npc_id", -1)) == 234 and p.get("role") in ("giver", "finisher")]
gt234_ok = bool(gt234) and any(
    (p["x_pct"], p["y_pct"]) in sql_points.get(234, {}).get(a, set())
    for p in gt234 for a in sql_points.get(234, {})
)
report(gt234_ok and any(p.get("role") == "giver" for p in gt234),
       "quest12_gryan_gt_pin_preserved", f"pins={gt234}")

hcode12, html12 = fetch("/quests/12")
blue_count12 = html12.count("#8fb3e8")
sec12_start = html12.find('data-section="quest-locations"')
sec12 = html12[sec12_start:] if sec12_start >= 0 else ""
# Bound section to next <section or provenance details so check stays in map section.
end_idx = sec12.find("</section>")
if end_idx >= 0:
    sec12 = sec12[:end_idx + 10]
html12_ok = (hcode12 == 200 and blue_count12 > 0 and 'href="/npcs/504"' in sec12
             and 'href="/npcs/95"' in sec12 and "(O)" in sec12 and "O kill objective" in sec12)
report(html12_ok, "quest12_html_blue_pins_links_legend",
       f"blue_hex_count={blue_count12} has504={'href=\"/npcs/504\"' in sec12} has95={'href=\"/npcs/95\"' in sec12}")

# --- 2. Sampled kill-objective quests accuracy + G/T retention + HTML parity ---
sample_reported = 0
html_checked = 0
html_link_ok = 0
nogt_checked = 0
sample_api_bodies = []
for qid in sample_ids:
    meta = quest_meta[qid]
    pure_kills = [n for n in meta["kills"] if n not in meta["givers"] and n not in meta["finishers"]]
    item_targets = set(meta["items"])
    code, raw = fetch(f"/api/v1/quests/{qid}")
    sample_api_bodies.append((qid, code, raw))
    if code != 200:
        report(False, f"sample_quest_api_200_{qid}", f"code={code}")
        continue
    body = json.loads(raw)
    pins = (body.get("fields") or {}).get("map_pins")
    ok = isinstance(pins, list)
    pins = pins if isinstance(pins, list) else []
    obj_seen = set()
    gt_seen = {}
    for p in pins:
        if not isinstance(p, dict) or p.get("role") not in ("giver", "finisher", "objective"):
            ok = False
            continue
        nid = int(p["npc_id"])
        x, y = float(p["x_pct"]), float(p["y_pct"])
        if not (0 <= x <= 100 and 0 <= y <= 100) or not point_matches_area(nid, p["uimap_id"], x, y):
            ok = False
        if p["role"] == "objective":
            if nid not in pure_kills or nid in item_targets:
                ok = False
            obj_seen.add(nid)
        else:
            gt_seen[nid] = p["role"]
    # Expected G/T pins (first point per area) all still present with correct role.
    expected_gt = set(meta["givers"]) | set(meta["finishers"])
    for nid in expected_gt:
        if not sql_points.get(nid):
            continue
        want_role = "giver" if nid in meta["givers"] else "finisher"
        if gt_seen.get(nid) != want_role:
            ok = False
    report(ok,
           f"sample_sql_accuracy_{qid}",
           f"pure_kills={len(pure_kills)} obj_pins={len(obj_seen)} gt_pins={len(gt_seen)} total={len(pins)}")

    hcode, htxt = fetch(f"/quests/{qid}")
    if hcode == 200:
        sample_reported += 1
    if qid in set(base_ids[:5]) | {"12"} or len(pure_kills) > 0 and html_checked < 5:
        html_checked += 1
        s_idx = htxt.find('data-section="quest-locations"')
        frag = htxt[s_idx:htxt.find("</section>", s_idx) + 10] if s_idx >= 0 else ""
        has_link = any(f'href="/npcs/{nid}"' in frag for nid in obj_seen)
        if has_link:
            html_link_ok += 1
    if qid in nogt_ids[:2] and not meta["givers"] and not meta["finishers"]:
        nogt_checked += 1
        hcode, htxt = fetch(f"/quests/{qid}")
        has_section = hcode == 200 and 'data-section="quest-locations"' in htxt
        has_obj_api = len(obj_seen) > 0
        report(has_section and has_obj_api, f"no_giver_finisher_quest_plotted_{qid}",
               f"html_section={has_section} obj_pins={len(obj_seen)}")

# Aggregate sample checks so pass/fail summary is easy to read (also count per-quest above).
report(len(sample_ids) >= 15 and sample_reported == len(sample_ids),
       "sample_size_and_http_200", f"sample_size={len(sample_ids)} http200={sample_reported} nogt_checked={nogt_checked}")
report(html_checked >= 5 and html_link_ok >= 5,
       "html_objective_pin_links_crosscheck", f"html_checked={html_checked} with_obj_links={html_link_ok}")

# Explicit negative check: quest 93 item objective target 2251 must never be an objective pin.
c93, r93 = fetch("/api/v1/quests/93")
p93 = (json.loads(r93).get("fields") or {}).get("map_pins", []) if c93 == 200 else []
p93 = p93 if isinstance(p93, list) else []
item_leak = [p for p in p93 if p.get("npc_id") == 2251 and p.get("role") == "objective"]
report(c93 == 200 and not item_leak, "quest93_item_target_2251_never_objective_pin",
       f"map_pins_count={len(p93)} item_2251_obj={len(item_leak)}")

# --- 3. OpenAPI & schema validation ---
code_spec, spec_raw = fetch("/api/v1/openapi.json")
served_spec = json.loads(spec_raw) if code_spec == 200 else {}
local_spec = json.load(open(os.path.join(ROOT, "head/internal/surfaces/apiv1/openapi.json")))
base_raw = subprocess.run(
    ["git", "show", f"{BASE_SHA}:head/internal/surfaces/apiv1/openapi.json"],
    cwd=ROOT, capture_output=True, text=True, check=True,
).stdout
base_spec = json.loads(base_raw)

report(served_spec == local_spec, "served_openapi_equals_candidate_worktree",
       f"served_paths={len(served_spec.get('paths', {}))}")

paths_served_bytes = json.dumps(served_spec.get("paths"), sort_keys=True, separators=(",", ":")).encode()
paths_base_bytes = json.dumps(base_spec.get("paths"), sort_keys=True, separators=(",", ":")).encode()
report(paths_served_bytes == paths_base_bytes, "openapi_paths_byte_equal_to_base",
       f"paths_count={len(base_spec.get('paths', {}))} paths_changed={0 if paths_served_bytes == paths_base_bytes else 1}")

try:
    mp_schema = served_spec["components"]["schemas"]["RecordBase"]["properties"]["fields"]["properties"]["map_pins"]
    enum_vals = mp_schema["items"]["properties"]["role"]["enum"]
except Exception:
    enum_vals = []
report(all(r in enum_vals for r in ("giver", "finisher", "objective")),
       "openapi_role_enum_includes_objective", f"enum={enum_vals}")

validate_qids = sample_ids[:20] if len(sample_ids) >= 20 else sample_ids + ["93"]
valid_n = 0
total_n = 0
for qid in validate_qids:
    code, raw = fetch(f"/api/v1/quests/{qid}")
    if code != 200:
        continue
    total_n += 1
    inst = json.loads(raw)
    cls = jsonschema.validators.validator_for(served_spec)
    q_schema = served_spec["components"]["schemas"]["QuestRecord"]
    errs_q = list(cls(served_spec).evolve(schema=q_schema).iter_errors(inst))
    if not errs_q:
        valid_n += 1
    else:
        print(f"INFO schema_err quest {qid}: {errs_q[0].message[:200]}")
report(valid_n >= 15 and valid_n == total_n, "openapi_questrecord_jsonschema_valid",
       f"openapi_valid={valid_n}/{total_n} target_15_plus=True")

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
