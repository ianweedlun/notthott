#!/usr/bin/env bash
# verify_ask_dungeon_openapi.sh — Verify the three typed Ask dungeon views
# (dungeon_bosses / dungeon_entrance / dungeon_overview) are declared in the
# served OpenAPI AskResult.view schema and that live /api/v1/ask payloads for
# all three validate, with zero regression on the previously-valid view kinds.
#
# Env:
#   PORT          loopback preview port (default 19045; ANY integer 1024..65535
#                 except 8123; port 8123 production is always refused)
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
# on 127.0.0.1:$PORT (1024..65535 except 8123) against oracle_v2_b1_prod_02a730c3
# read-only, and checks against the SERVED candidate spec {BASE}/api/v1/openapi.json:
#   - the 3 dungeon-view queries (issue #379) return the expected view.kind and validate
#     against AskResult (Draft202012 + RefResolver) -> 3/3;
#   - served openapi.json AskResult.view.anyOf permits dungeon_bosses, dungeon_entrance
#     and dungeon_overview via typed AskDungeon*View branches;
#   - AskResult.view.anyOf branch count equals the declared post-fix count (16; pre-fix
#     baseline 13 + 3 new view branches);
#   - 17 regression queries covering the previously-valid views validate 17/17.
# Trap-kills its preview PID and confirms the port is free. Inline python only
# (PYTHONDONTWRITEBYTECODE=1, no .py files created). Prints PASS|FAIL lines then
# SUMMARY pass_count=N fail_count=M; exits 0 iff fail_count == 0.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19045}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-ask-dungeon-openapi.XXXXXX)"
SERVER_PID=""
SELF_STARTED=0
PORT_NUM=""

stop_preview() {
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
}

cleanup() {
  stop_preview
  if [[ "$SELF_STARTED" == "1" ]]; then
    if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT_NUM}$"; then
      echo "WARN port_still_bound_after_cleanup port=$PORT"
    fi
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  MODE="external"
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
else
  if ! [[ "$PORT" =~ ^[0-9]+$ ]]; then
    echo "FAIL refused_port_range port=$PORT (allowed integer 1024-65535 except 8123)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  PORT_NUM=$((10#$PORT))
  if [ "$PORT_NUM" -lt 1024 ] || [ "$PORT_NUM" -gt 65535 ] || [ "$PORT_NUM" -eq 8123 ]; then
    echo "FAIL refused_port_range port=$PORT (allowed integer 1024-65535 except 8123)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT_NUM}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  MODE="self-start"

  BASE_URL="http://127.0.0.1:${PORT_NUM}"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT_NUM}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  SELF_STARTED=1

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s --max-time 20 -o /dev/null -w '%{http_code}' "$BASE_URL/api/v1/openapi.json" 2>/dev/null || true)"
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

PY_RC=0
python3 - "$BASE_URL" "$MODE" <<'PY' || PY_RC=$?
import json
import sys
import urllib.error
import urllib.parse
import urllib.request
import warnings

try:
    from jsonschema import Draft202012Validator
    with warnings.catch_warnings():
        warnings.simplefilter("ignore", DeprecationWarning)
        from jsonschema.validators import RefResolver
except Exception as exc:  # pragma: no cover
    print(f"FAIL jsonschema_import error={exc}")
    print("SUMMARY pass_count=0 fail_count=1")
    sys.exit(1)

BASE = sys.argv[1].rstrip("/")
MODE = sys.argv[2]

# Declared post-fix anyOf branch count on AskResult.view: pre-fix baseline 13
# (12 Ask*View refs + null) plus the 3 new AskDungeon*View branches = 16.
EXPECTED_ANYOF_BRANCHES = 16
PREFIX_ANYOF_BRANCHES = 13

pass_count = 0
fail_count = 0

DUNGEON_VIEWS = [
    ("dungeon_bosses", "Who are the bosses in Deadmines?"),
    ("dungeon_entrance", "Where is the entrance to Deadmines?"),
    ("dungeon_overview", "Dungeon Deadmines"),
]

REGRESSION_VIEWS = [
    ("dungeon_level", "What level is Deadmines?"),
    ("route", "How do I get from Stormwind to Ironforge?"),
    ("area", "What quests are in Duskwood?"),
    ("map", "Where is Chef Grual?"),
    ("reputation", "Stormwind reputation"),
    ("chain", "what chain leads to quest 240"),
    ("rare", "rare mobs in Duskwood"),
    ("item_sources", "where does item 2589 drop?"),
    ("vendors_sold_by", "who sells coarse thread?"),
    ("trainers_taught_by", "who teaches Divine Shield rank 2?"),
    ("diff", "what changed between Classic Era and Forever?"),
    ("item_set", "what is in the Netherwind Regalia set?"),
    ("zone_level", "What level is Westfall?"),
    ("npc_quests", "what quests does Hogger give?"),
    ("quest_prereq", "what do I need to do before quest 240?"),
    ("quest_money", "how much does turn-in for 8906 cost?"),
    ("quest_rewards", "what are the rewards for quest 9?"),
]


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if len(detail) > 260:
        detail = detail[:260] + "..."
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))
    sys.stdout.flush()


def http_get(path, timeout=60):
    req = urllib.request.Request(BASE + path, method="GET")
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            return resp.status, resp.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read().decode("utf-8", errors="replace")
    except Exception as exc:
        return 0, str(exc)


def ask_json(query):
    status, text = http_get("/api/v1/ask?q=" + urllib.parse.quote(query))
    if status != 200:
        raise RuntimeError(f"HTTP {status}: {text[:160]}")
    return json.loads(text)


# 1. Fetch and parse the served OpenAPI document.
spec = None
spec_err = ""
status, text = http_get("/api/v1/openapi.json")
if status != 200:
    spec_err = f"HTTP {status}"
else:
    try:
        spec = json.loads(text)
    except Exception as exc:
        spec_err = f"parse error: {exc}"
report(spec is not None, "served_openapi_fetch_parse", spec_err if spec is None else f"bytes={len(text)}")

validator = None
view_anyof = []
if spec is not None:
    try:
        comps = spec["components"]["schemas"]
        ask_result = comps["AskResult"]
        view_anyof = ask_result["properties"]["view"]["anyOf"]
        resolver = RefResolver.from_schema(spec)
        validator = Draft202012Validator(ask_result, resolver=resolver)
    except Exception as exc:
        report(False, "served_openapi_ask_result_shape", f"{exc}")

# 2. Dungeon view payloads validate against the served schema (3 checks).
for expected_kind, query in DUNGEON_VIEWS:
    try:
        payload = ask_json(query)
    except Exception as exc:
        report(False, f"dungeon_view_{expected_kind}_valid", f"query error: {exc}")
        continue
    view = payload.get("view") or {}
    kind = view.get("kind")
    if kind != expected_kind:
        report(False, f"dungeon_view_{expected_kind}_valid", f"kind={kind!r} want {expected_kind!r}")
        continue
    if validator is None:
        report(False, f"dungeon_view_{expected_kind}_valid", "served schema unavailable")
        continue
    errs = sorted(validator.iter_errors(payload), key=lambda e: list(e.path))
    if errs:
        report(False, f"dungeon_view_{expected_kind}_valid", f"rows={len(view.get('rows') or [])} error={errs[0].message[:180]}")
    else:
        report(True, f"dungeon_view_{expected_kind}_valid", f"rows={len(view.get('rows') or [])}")

# 3. Served schema anyOf permits all three dungeon kinds via typed branches.
allowed_kinds = set()
branch_names = []
for branch in view_anyof:
    if not isinstance(branch, dict):
        continue
    ref = branch.get("$ref")
    if not isinstance(ref, str):
        continue
    name = ref.rsplit("/", 1)[-1]
    branch_names.append(name)
    node = (spec or {}).get("components", {}).get("schemas", {}).get(name, {})
    kind_enum = node.get("properties", {}).get("kind", {}).get("enum", [])
    for value in kind_enum:
        if isinstance(value, str):
            allowed_kinds.add(value)

missing = [k for k, _ in DUNGEON_VIEWS if k not in allowed_kinds]
report(
    not missing,
    "served_anyof_permits_dungeon_kinds",
    f"missing={missing}" if missing else f"kinds=dungeon_bosses,dungeon_entrance,dungeon_overview ref_branches={len(branch_names)}",
)

# 4. Declared anyOf branch count increase (13 -> 16).
actual_branches = len(view_anyof)
report(
    actual_branches == EXPECTED_ANYOF_BRANCHES,
    "askresult_view_anyof_count",
    f"actual={actual_branches} expected={EXPECTED_ANYOF_BRANCHES} (baseline={PREFIX_ANYOF_BRANCHES})",
)

# 5. Regression: 17 previously-valid view samples validate against served schema.
for expected_kind, query in REGRESSION_VIEWS:
    try:
        payload = ask_json(query)
    except Exception as exc:
        report(False, f"regression_{expected_kind}_valid", f"query error: {exc}")
        continue
    view = payload.get("view")
    if not isinstance(view, dict):
        report(False, f"regression_{expected_kind}_valid", "view missing/null")
        continue
    if validator is None:
        report(False, f"regression_{expected_kind}_valid", "served schema unavailable")
        continue
    errs = sorted(validator.iter_errors(payload), key=lambda e: list(e.path))
    if errs:
        report(False, f"regression_{expected_kind}_valid", f"kind={view.get('kind')} error={errs[0].message[:180]}")
    else:
        report(True, f"regression_{expected_kind}_valid", f"kind={view.get('kind')} mode={view.get('mode')}")

print(f"SUMMARY pass_count={pass_count} fail_count={fail_count}")
sys.exit(0 if fail_count == 0 else 1)
PY

exit "$PY_RC"
