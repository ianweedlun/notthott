#!/usr/bin/env bash
# verify_prov_determinism.sh — Verify npc.quests_given provenance determinism and relation-layer truth.
#
# Env:
#   PORT          loopback preview port (default 18431; self-start port gate accepts
#                 ANY integer port 1024..65535 except 8123; refuses an already-bound port)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always read-only via
#                 PGOPTIONS='-c default_transaction_read_only=on'.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests, SQL oracle still read-only SELECT).
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:<PORT> with PGOPTIONS='-c default_transaction_read_only=on', verifies
# 40-of-40 provenance stability and 2 relation layers on Marshal McBride, checks SQL
# relation-layer parity for 5 npc.quests_given NPCs, validates 15 AskResult responses
# against served openapi.json, checks quest.fact control, density budget (13 rows) and
# impeccable (0 non-advisory). Trap-kills its own preview PID, removes temp binaries
# and confirms the port is free. Inline python only (PYTHONDONTWRITEBYTECODE=1).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18431}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

if [[ "$PORT" != 8123 ]] && { [[ ! "$PORT" =~ ^[0-9]+$ ]] || [ "$((10#$PORT))" -lt 1024 ] || [ "$((10#$PORT))" -gt 65535 ]; }; then
  echo "FAIL refused_port port=$PORT (allowed integer 1024-65535 except 8123)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi
if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port port=8123 (production port 8123 is never used for self-start)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

TMP_WORK="$(mktemp -d /tmp/verify-prov-det.XXXXXX)"
SERVER_PID=""
P_COUNT=0
F_COUNT=1

kill_preview() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    for _ in $(seq 1 25); do
      kill -0 "$SERVER_PID" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
}

cleanup() {
  kill_preview
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
else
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
    --dsn "$DSN" --addr "127.0.0.1:${PORT}" \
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

python3 -B - "$BASE_URL" "$DSN" "$ROOT" "$TMP_WORK" <<'PY'
import json
import os
import shutil
import subprocess
import sys
import urllib.parse
import urllib.request

import jsonschema

BASE, DSN, ROOT, TMP_WORK = sys.argv[1:5]
IS_EXTERNAL = bool(os.environ.get("EXTERNAL_BASE"))
pass_count = 0
fail_count = 0
extra = {}


def report(ok, name, detail=""):
    global pass_count, fail_count
    if ok:
        pass_count += 1
        print(f"PASS {name} {detail}")
    else:
        fail_count += 1
        print(f"FAIL {name} {detail}")


def get_json(path_or_url):
    url = path_or_url if path_or_url.startswith("http") else BASE + path_or_url
    with urllib.request.urlopen(url, timeout=30) as r:
        return json.loads(r.read().decode("utf-8"))


def ask(q):
    return get_json("/api/v1/ask?q=" + urllib.parse.quote_plus(q))


def sql(query):
    env = dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on", PYTHONDONTWRITEBYTECODE="1")
    out = subprocess.run(
        ["psql", "-X", "-A", "-t", "-d", DSN, "-c", query],
        env=env, capture_output=True, text=True, timeout=60, check=True,
    )
    return out.stdout.strip()


def sql_labels_for_quests(qids):
    if not qids:
        return []
    in_list = ",".join("'" + str(int(x)) + "'" for x in sorted(set(qids)))
    raw = sql(
        "SELECT DISTINCT layer, COALESCE(target_build,'') FROM v_field_provenance "
        f"WHERE kind='quest' AND property IN ('givers','finishers') AND entity_id IN ({in_list}) "
        "ORDER BY 1,2"
    )
    labels = set()
    for line in raw.splitlines():
        if not line.strip():
            continue
        parts = line.split("|")
        layer = parts[0]
        build = parts[1] if len(parts) > 1 else ""
        labels.add(f"{layer} ({build})" if build else layer)
    return sorted(labels)


# 1) 40 back-to-back Marshal McBride requests: provenance determinism + 2 relation layers.
mc_query = "What quests does Marshal McBride give?"
mc_url = "/api/v1/ask?q=What+quests+does+Marshal+McBride+give%3F"
provs = []
mc_last = None
for _ in range(40):
    mc_last = get_json(mc_url)
    provs.append(json.dumps((mc_last.get("view") or {}).get("provenance")))
distinct_prov = sorted(set(provs))
extra["distinct_prov_values"] = [json.loads(p) for p in distinct_prov]
extra["deterministic_calls"] = 40 if len(distinct_prov) == 1 else 0
sample_str = ", ".join(json.loads(p) and str(json.loads(p)) or str(json.loads(p)) for p in distinct_prov)
print(f"INFO pre_fix_view_provenance_observed distinct_count={len(distinct_prov)} values={sample_str}")
report(len(distinct_prov) == 1, "deterministic_40_of_40", f"distinct={len(distinct_prov)}")
mc_prov = (mc_last.get("view") or {}).get("provenance")
mc_ok_2 = (
    isinstance(mc_prov, list)
    and len(mc_prov) == 2
    and any("world:polestar" in x for x in mc_prov)
    and any("world:questie" in x for x in mc_prov)
)
report(mc_ok_2, "mcbride_two_relation_layers", f"provenance={json.dumps(mc_prov)}")

# 2) SQL accuracy oracle on 5 npc.quests_given NPCs (McBride + 4 unique-named >=3 givers).
cand_raw = sql(
    """
WITH g AS (
  SELECT entity_id AS qid, (elem->>'id')::int AS npc_id
  FROM v_field_provenance, jsonb_array_elements(value_json) elem
  WHERE kind='quest' AND property='givers'
), counts AS (
  SELECT npc_id, count(DISTINCT qid) AS c FROM g GROUP BY npc_id HAVING count(DISTINCT qid) BETWEEN 3 AND 15
), names AS (
  SELECT entity_id AS npc_id, value_json#>>'{}' AS name,
         count(*) OVER (PARTITION BY value_json#>>'{}') AS name_cnt
  FROM v_field_provenance WHERE kind='npc' AND property='name'
)
SELECT c.npc_id, n.name, c.c FROM counts c JOIN names n ON n.npc_id = c.npc_id::text
WHERE n.name_cnt = 1 AND position(chr(39) in n.name) = 0
ORDER BY c.c DESC, c.npc_id LIMIT 40;
"""
)
npc_queries = [mc_query]
for line in cand_raw.splitlines():
    parts = line.split("|")
    if len(parts) != 3:
        continue
    q = f"What quests does {parts[1]} give?"
    if q not in npc_queries:
        npc_queries.append(q)
    if len(npc_queries) >= 14:
        break

chosen = []
records_for_schema = []
for q in npc_queries:
    if len(chosen) >= 5:
        break
    resp = ask(q)
    records_for_schema.append((q, resp))
    if resp.get("intent") != "npc.quests_given":
        print(f"INFO skip_non_intent query={q!r} intent={resp.get('intent')!r}")
        continue
    if q == mc_query or len(chosen) < 5:
        chosen.append((q, resp))

oracle_ok = 0
queries_checked = []
for q, resp in chosen:
    v = resp.get("view") or {}
    rows = v.get("rows") or []
    prov = v.get("provenance")
    qids = sorted({int(r["id"]) for r in rows if isinstance(r, dict) and "id" in r})
    expected = sql_labels_for_quests(qids)
    sql_layers = sorted({lbl.split(" (")[0] for lbl in expected})
    body = resp.get("body") or ""
    if rows:
        parity = isinstance(prov, list) and sorted(prov) == expected
    else:
        parity = prov == []
    rel_ok = all(isinstance(x, str) and x.split(" (")[0] in sql_layers for x in (prov or []))
    body_ok = all(ln in body for ln in sql_layers) and "v_field_provenance" not in body
    queries_checked.append({"query": q, "intent": resp.get("intent"), "prov": prov, "sql_expected": expected})
    ok = parity and rel_ok and body_ok and resp.get("intent") == "npc.quests_given"
    if ok:
        oracle_ok += 1
    report(ok, f"sql_relation_oracle[{len(queries_checked)}]",
           f"query={q!r} intent={resp.get('intent')} prov={json.dumps(prov)} expected={json.dumps(expected)} body_ok={body_ok}")

report(len(chosen) == 5 and oracle_ok == 5, "sql_parity_5_of_5", f"passed={oracle_ok}/5")
extra["sql_parity_quests"] = oracle_ok
extra["queries_checked"] = queries_checked

# 3) 15 AskResult OpenAPI validations + quest.fact control.
more_qs = [
    "prereqs for quest 135",
    "What are the rewards for quest 5?",
    "What does spell 2 do?",
    "Frostbolt",
    "Ley Orb",
    "What level should I be for Uldaman?",
    "quests in Elwynn Forest",
    "npc Marshal McBride",
    "where is Marshal McBride",
    "What is the cast time of Fireball?",
    "quest 135",
]
extra_qs = more_qs[:max(0, 15 - len(records_for_schema))]
for q in extra_qs:
    records_for_schema.append((q, ask(q)))
records_for_schema = records_for_schema[:15]

spec = get_json("/api/v1/openapi.json")
ask_schema = spec["components"]["schemas"]["AskResult"]
cls = jsonschema.validators.validator_for(spec)
cls.check_schema(spec)
validator = cls(spec).evolve(schema=ask_schema)
valid_n = 0
for q, inst in records_for_schema:
    errs = list(validator.iter_errors(inst))
    if not errs:
        valid_n += 1
    else:
        print(f"INFO schema_err q={q!r}: {errs[0].message[:160]}")
report(valid_n == 15 and len(records_for_schema) == 15, "openapi_askresult_15_of_15", f"openapi_valid={valid_n}/15")

ctrl = next((r for q, r in records_for_schema if q == "prereqs for quest 135"), None) or ask("prereqs for quest 135")
report(ctrl.get("intent") == "quest.fact", "control_prereqs_135_quest_fact", f"intent={ctrl.get('intent')}")

# 4) Density CLI and Impeccable (self-start preview mode only).
if not IS_EXTERNAL:
    try:
        env_np = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
        dp = subprocess.run(
            ["python3", "-B", ROOT + "/toolkit/scripts/density_budget.py",
             "--base", BASE, "--budget", ROOT + "/toolkit/density-budget.json", "--json"],
            cwd=TMP_WORK, env=env_np, capture_output=True, text=True, timeout=180)
        dj = json.loads(dp.stdout)
        rows = dj.get("rows", [])
        ok = dp.returncode == 0 and dj.get("breaches") == [] and len(rows) == 13 and all(r.get("status") == "ok" for r in rows)
        report(ok, "density_cli_13_rows_ok", f"rc={dp.returncode} breaches={json.dumps(dj.get('breaches'))} rows={len(rows)}")
        extra["density_breaches"] = len(dj.get("breaches") or [])
    except Exception as e:
        report(False, "density_cli_13_rows_ok", f"err={e}")
        extra["density_breaches"] = -1

    imp_bin = shutil.which("impeccable") or os.path.expanduser("~/.hermes/skills/creative/impeccable/scripts/impeccable")
    imp_url = BASE + "/ask?q=What+quests+does+Marshal+McBride+give%3F"
    nonadv_counts = []
    for vp in ("1440x900", "390x844"):
        try:
            os.makedirs("/tmp/imp-tmp", exist_ok=True)
            env = dict(os.environ, TMPDIR="/tmp/imp-tmp", PYTHONDONTWRITEBYTECODE="1")
            p = subprocess.run([imp_bin, "detect", imp_url, "--json", "--viewport", vp],
                               env=env, capture_output=True, text=True, timeout=180)
            data = json.loads(p.stdout or "[]")
            if isinstance(data, dict):
                data = data.get("findings", [])
            nonadv = [f for f in data if not (isinstance(f, dict) and (f.get("advisory") is True or f.get("severity") == "advisory"))]
            nonadv_counts.append(len(nonadv))
        except Exception as e:
            nonadv_counts.append(-1)
            print(f"INFO impeccable_err vp={vp} err={e}")
    report(nonadv_counts == [0, 0], "impeccable_2viewports_zero_nonadvisory", f"nonadv_1440={nonadv_counts[0]} nonadv_390={nonadv_counts[1]}")
    extra["impeccable_nonadv"] = nonadv_counts

with open(os.path.join(TMP_WORK, "result.json"), "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count, **extra}, f)
PY
PY_RC=$?

P_COUNT="$(python3 -B -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
F_COUNT="$(python3 -B -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
if [[ "$PY_RC" -ne 0 ]] && [[ ! -f "$TMP_WORK/result.json" ]]; then
  echo "FAIL python_harness_crashed rc=$PY_RC"
  F_COUNT=$((F_COUNT + 1))
fi

kill_preview
SERVER_PID=""

if [[ -z "$EXTERNAL_BASE" ]]; then
  PORT_FREE=0
  for _ in $(seq 1 25); do
    if ! ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
      PORT_FREE=1
      break
    fi
    sleep 0.2
  done
  if [[ "$PORT_FREE" == "1" ]]; then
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
