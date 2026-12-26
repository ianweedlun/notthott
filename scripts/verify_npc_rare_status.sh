#!/usr/bin/env bash
# verify_npc_rare_status.sh — Verify positive-only ForeverDB rare-NPC status on HTML & API.
#
# Env:
#   PORT          loopback preview port (default 18411; any free loopback port in
#                 1024..65535 except 8123; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT (1024..65535 except 8123) against oracle_v2_b1_prod_02a730c3 read-only,
# checks /api/v1/npcs/{id} rare_* fields and /npcs/{id} positive-only Rare status HTML,
# cross-checks SQL ground truth on sampled NPCs, validates >=15 responses against
# served NpcRecord OpenAPI schema and compares served paths with base, trap-kills its
# preview PID and confirms the port is free. Inline python only (PYTHONDONTWRITEBYTECODE=1,
# no .py files created). Prints PASS|FAIL lines then SUMMARY pass_count=N fail_count=M.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18411}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
BASE_SHA="f68cd3f689298f358dcd4d91435b72c62ba4c8f459253bd27e5595014191186f"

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

TMP_WORK="$(mktemp -d /tmp/verify-npc-rare-status.XXXXXX)"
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
  PORT_NUM=$((PORT))
  if ! [[ "$PORT_NUM" =~ ^[0-9]+$ ]] || [ "$PORT_NUM" -lt 1024 ] || [ "$PORT_NUM" -gt 65535 ] || [ "$PORT_NUM" -eq 8123 ]; then
    echo "FAIL refused_port_range port=$PORT (allowed integer 1024-65535 except 8123)"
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
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/npcs/61" 2>/dev/null || true)"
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
import random
import re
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


def sql_rows(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=60,
    )
    if r.returncode != 0:
        raise RuntimeError(f"psql failed: {r.stderr[:400]}")
    return [json.loads(line) for line in r.stdout.splitlines() if line.strip()]


ROW_RE = re.compile(r'<tr\b[^>]*data-field="rare_status"[^>]*>.*?</tr>', re.S)
DETAILS_RE = re.compile(r"<details\b[^>]*>.*?</details>", re.S)
TAG_RE = re.compile(r"<[^>]+>")


def rare_row_parts(html):
    m = ROW_RE.search(html)
    if not m:
        return None, "", ""
    row = m.group(0)
    details = "".join(DETAILS_RE.findall(row))
    visible = DETAILS_RE.sub(" ", row)
    visible_text = " ".join(TAG_RE.sub(" ", visible).split())
    return row, visible_text, details


# --- 1. Specific NPC 61 (listed) & NPC 272 (not_listed) API + HTML checks ---
c61, raw61 = fetch("/api/v1/npcs/61")
api61 = json.loads(raw61) if c61 == 200 else {}
f61 = api61.get("fields") or {}
ok_api61 = (
    c61 == 200
    and f61.get("rare_status") == "listed"
    and f61.get("rare_src") == "community:foreverdb"
    and f61.get("rare_build") == "1.60.1.71619"
    and f61.get("rare_commit") is None
    and "rare_commit" in f61
    and isinstance(f61.get("rare_evidence"), str)
    and "community:foreverdb rarenpc" in f61.get("rare_evidence")
)
report(ok_api61, "api_npc61_listed_fields",
       f"code={c61} rare_status={f61.get('rare_status')!r} src={f61.get('rare_src')!r} build={f61.get('rare_build')!r}")

c272, raw272 = fetch("/api/v1/npcs/272")
api272 = json.loads(raw272) if c272 == 200 else {}
f272 = api272.get("fields") or {}
report(c272 == 200 and f272.get("rare_status") == "not_listed",
       "api_npc272_not_listed_status", f"code={c272} rare_status={f272.get('rare_status')!r}")

h61c, h61 = fetch("/npcs/61")
row61, vis61, det61 = rare_row_parts(h61)
ok_h61 = (
    h61c == 200 and row61 is not None
    and "Rare status" in vis61
    and "Listed in ForeverDB rarenpc set" in vis61
    and "community:foreverdb" in det61
    and "1.60.1.71619" in det61
)
report(ok_h61, "html_npc61_rare_row_and_prov_drawer",
       f"code={h61c} has_row={row61 is not None} visible={vis61!r} prov_layer_build={('community:foreverdb' in det61 and '1.60.1.71619' in det61)}")

h272c, h272 = fetch("/npcs/272")
row272, _, _ = rare_row_parts(h272)
report(h272c == 200 and row272 is None and "not rare" not in h272.lower(),
       "html_npc272_positive_only_no_row_no_not_rare",
       f"code={h272c} has_rare_row={row272 is not None} not_rare_phrase={'not rare' in h272.lower()}")

# --- 2. SQL cross-check on 10 random NPCs (5 listed excl 61, 5 not_listed excl 272) + 20-NPC parity ---
listed_rows = sql_rows(
    "SELECT json_build_object('entity_id', entity_id, 'val', value_json #>> '{}')::text "
    "FROM statements WHERE kind='npc_rare' AND property='status' AND layer='community:foreverdb' "
    "AND value_json = '\"listed\"' AND entity_id <> '61' ORDER BY entity_id::bigint"
)
notlisted_rows = sql_rows(
    "SELECT json_build_object('entity_id', entity_id, 'val', value_json #>> '{}')::text "
    "FROM statements WHERE kind='npc_rare' AND property='status' AND layer='community:foreverdb' "
    "AND value_json = '\"not_listed\"' AND entity_id <> '272' ORDER BY entity_id::bigint"
)
rng = random.Random(20261226)
sample10 = rng.sample(listed_rows, 5) + rng.sample(notlisted_rows, 5)
rng.shuffle(sample10)

mismatch10 = []
html_match10 = 0
bodies_to_validate = []
for r in sample10:
    nid, want = r["entity_id"], r["val"]
    code, raw = fetch(f"/api/v1/npcs/{nid}")
    fields = (json.loads(raw).get("fields") or {}) if code == 200 else {}
    bodies_to_validate.append((nid, code, raw))
    got = fields.get("rare_status")
    hc, htxt = fetch(f"/npcs/{nid}")
    hrow, _, _ = rare_row_parts(htxt)
    row_ok = (hc == 200 and ((hrow is not None) == (want == "listed")))
    if row_ok:
        html_match10 += 1
    if got != want or fields.get("rare_build") != "1.60.1.71619" or not row_ok:
        mismatch10.append((nid, want, got, fields.get("rare_build"), hrow is not None))

report(len(sample10) == 10 and not mismatch10,
       "sql_crosscheck_10_random_api_and_html",
       f"checked={len(sample10)} html_parity={html_match10}/10 mismatches={mismatch10[:5]}")

# 20-NPC build/parity check: 10 from sample10 + 10 more unique NPCs = 20 distinct NPCs.
want_by_id = {r["entity_id"]: r["val"] for r in sample10}
for r in rng.sample(listed_rows + notlisted_rows, 30):
    if len(want_by_id) >= 20:
        break
    want_by_id[r["entity_id"]] = r["val"]
npc20_ok = 0
npc20_total = 0
for nid, want in want_by_id.items():
    code, raw = fetch(f"/api/v1/npcs/{nid}")
    fields = (json.loads(raw).get("fields") or {}) if code == 200 else {}
    bodies_to_validate.append((nid, code, raw))
    npc20_total += 1
    if code == 200 and fields.get("rare_status") == want and fields.get("rare_build") == "1.60.1.71619":
        npc20_ok += 1
for nid in ["61", "272", "3"]:
    code, raw = fetch(f"/api/v1/npcs/{nid}")
    bodies_to_validate.append((nid, code, raw))
report(npc20_total == 20 and npc20_ok == 20,
       "parity_20npcs_client_build_1_60_1_71619",
       f"matched_build_and_status={npc20_ok} of {npc20_total}")

# --- 3. OpenAPI NpcRecord schema validation & paths unchanged vs base ---
cspec, sraw = fetch("/api/v1/openapi.json")
served_spec = json.loads(sraw) if cspec == 200 else {}
report(cspec == 200 and bool(served_spec.get("components")), "served_openapi_fetch", f"code={cspec}")

base_spec = json.loads(subprocess.run(
    ["git", "show", f"{BASE_SHA}:head/internal/surfaces/apiv1/openapi.json"],
    cwd=ROOT, capture_output=True, text=True, check=True,
).stdout)
paths_equal = served_spec.get("paths") == base_spec.get("paths")
report(paths_equal, "openapi_paths_unchanged_vs_base",
       f"served_paths={len(served_spec.get('paths', {}))} base_paths={len(base_spec.get('paths', {}))}")

npc_schema = served_spec.get("components", {}).get("schemas", {}).get("NpcRecord", {})
cls = jsonschema.validators.validator_for(served_spec) if served_spec else jsonschema.Draft202012Validator
valid_n = 0
total_n = 0
for nid, code, raw in bodies_to_validate:
    if code != 200:
        continue
    total_n += 1
    inst = json.loads(raw)
    errs = list(cls(served_spec).evolve(schema=npc_schema).iter_errors(inst))
    if not errs:
        valid_n += 1
    else:
        print(f"INFO schema_err npc {nid}: {errs[0].message[:200]}")
report(total_n >= 15 and valid_n == total_n, "openapi_npcrecord_jsonschema_valid",
       f"openapi_valid={valid_n}/{total_n}")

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
