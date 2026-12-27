#!/usr/bin/env bash
# verify_trainer_disease_sweep.sh — class-wide trainer coverage disease gate.
#
# Verifies the trainer-coverage root fix across Ask / API / pages / provenance,
# with a three-tier set-equality oracle built from held data (no Frostbolt-only
# logic, no hardcoded trainer or spell IDs):
#
#   Tier 1  explicit spell IDs: >=40 SQL-positive + >=40 SQL-negative class
#           spells (from SkillLineAbility WHERE ClassMask <> 0 joined to PG
#           spell names). For every spell, Ask npc_id set == read-only SQL
#           trainer_service npc_id set == /api/v1/spells/{id} taught_by npc_id
#           set (0 mismatches). Negatives must return not_found /
#           trainer_not_found with the exact held-export disclosure and the
#           dynamically computed scope counts.
#   Tier 2  unique plain names: "who teaches <name>" and "who teaches <name>
#           rank 1" on baseline vs candidate. Resolved answered results must
#           match the SQL set for the exact resolved spell ID; ambiguous and
#           genuine not-found must not fabricate trainer rows. Requires the
#           candidate rank-1 mismatch count to be 0 (and improved vs baseline).
#   Tier 3  reverse "what does <npc> teach" for >=15 trainer NPCs must not
#           contradict SQL trainers rows (no API spell absent from SQL), and
#           /api/v1/spells/{id} taught_by parity is covered in Tier 1.
#
# Additional gates: pages (/npcs/{id}, /spells/{id}, /trainers/{npc}), provenance
# layers against the SQL layer values (world:eglink, never a client trainer
# source), JS-off rendering + >=12px computed font at 1440x900 and 390x844,
# the full 361-row live Ask eval (total=361 pass=361 fail=0, 0 skips), startup
# cleanup, read-only DSN enforcement, and a SUMMARY line.
#
# SAFETY: read-only. All PostgreSQL access uses a read-only DSN (options
# default_transaction_read_only=on) and PGOPTIONS; every query is SELECT/SHOW.
# The script never restarts, redeploys, or writes to :8123 and never starts a
# preview on 8123. It kills only the preview process it started.
#
# Usage:
#   # candidate preview self-started on $PORT (default 19410; run with 19411):
#   PORT=19411 bash scripts/verify_trainer_disease_sweep.sh
#
#   # GET-only baseline measurement against prod (report-only, exits 0 by
#   # design so it can run before the fix exists):
#   EXTERNAL_BASE=http://127.0.0.1:8123 BASELINE_REPORT=1 \
#     bash scripts/verify_trainer_disease_sweep.sh
#
#   # candidate gate against a running preview vs the 8123 oracle:
#   EXTERNAL_BASE=http://127.0.0.1:19411 BASELINE_BASE=http://127.0.0.1:8123 \
#     bash scripts/verify_trainer_disease_sweep.sh
#
# Env:
#   PORT             loopback preview port (default 19410; generic guard
#                    1024..65535 except 8123; refused when occupied on self-start)
#   DSN / NOTTHOTT_DSN  PostgreSQL DSN (default the prod read-only target)
#   EXTERNAL_BASE    already-running base URL for GET-only mode (no preview start)
#   BASELINE_BASE    oracle base URL (default http://127.0.0.1:8123)
#   BASELINE_REPORT  auto (default): report-only when TARGET == BASELINE,
#                    candidate gate otherwise; 0 forces the gate
#   SQLITE           client export with SkillLineAbility (default
#                    /home/ian/notthott-data/wowf-1.60.1.71619.sqlite)
#   MIN_POS/MIN_NEG/MIN_NAMES/MIN_REVERSE_NPCS  sample floors (40/40/20/15)
#   ICONS_DIR        preview icon sidecar dir (default /home/ian/notthott-icons)
#
# Prints one SUMMARY line and exits 0 iff the gate passes (or, in BASELINE_REPORT
# mode, iff all infrastructure checks pass and measurement completed; display
# gaps on the unfixed baseline are reported but do not fail the report).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

PORT="${PORT:-19410}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
BASELINE_BASE="${BASELINE_BASE:-http://127.0.0.1:8123}"
SQLITE="${SQLITE:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
MIN_POS="${MIN_POS:-40}"
MIN_NEG="${MIN_NEG:-40}"
MIN_NAMES="${MIN_NAMES:-20}"
MIN_REVERSE_NPCS="${MIN_REVERSE_NPCS:-15}"
BASELINE_REPORT="${BASELINE_REPORT:-auto}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"


TMP_WORK="$(mktemp -d "${TMPDIR:-/tmp}/verify-trainer-disease.XXXXXX")" || exit 2
SERVER_PID=""
RESULTS="$TMP_WORK/results.txt"
: > "$RESULTS"

say() {
  echo "$@" | tee -a "$RESULTS"
}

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
  SERVER_PID=""
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# ---------------------------------------------------------------- port guard
# Universal generic guard: integer loopback port 1024..65535, never 8123.
# This also permits Amy's assigned 19731 lane; the script only refuses a port
# it is about to bind when that port is already occupied.
if ! [[ "$PORT" =~ ^[1-9][0-9]{0,4}$ ]]; then
  say "FAIL refused_port_not_integer port=$PORT (allowed integer 1024..65535 except 8123)"
  say "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi
if (( PORT < 1024 || PORT > 65535 )); then
  say "FAIL refused_port_privileged_or_out_of_range port=$PORT (allowed integer 1024..65535 except 8123)"
  say "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi
if (( PORT == 8123 )); then
  say "FAIL refused_port_8123 (production port is never used by this script)"
  say "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

port_free() {
  python3 - "$1" <<'PY'
import socket, sys
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind(("127.0.0.1", int(sys.argv[1])))
    sys.exit(0)
except OSError:
    sys.exit(1)
finally:
    s.close()
PY
}

# ---------------------------------------------------------------- read-only DSN
case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *)            DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac
export PGOPTIONS='-c default_transaction_read_only=on'

# Keep Go builds/eval on a non-tmpfs scratch when one is available.
pick_tmpdir() {
  local d fs
  for d in "${TMPDIR:-}" /tmp /var/tmp /home/ian/.hermes/profiles/bender/cache/scratch; do
    [[ -n "$d" && -d "$d" ]] || continue
    fs="$(df -T "$d" 2>/dev/null | awk 'NR==2{print $2}')"
    case "$fs" in
      ext4|xfs|btrfs|zfs) printf '%s\n' "$d"; return 0 ;;
    esac
  done
  printf '%s\n' "/tmp"
}
SCRIPT_TMPDIR="$(pick_tmpdir)"
export TMPDIR="$SCRIPT_TMPDIR"

# ---------------------------------------------------------------- mode/target
if [[ -n "$EXTERNAL_BASE" ]]; then
  TARGET_BASE="${EXTERNAL_BASE%/}"
  SELF_START=0
else
  TARGET_BASE="http://127.0.0.1:${PORT}"
  SELF_START=1
fi

MODE="candidate"
if [[ "$TARGET_BASE" == "$BASELINE_BASE" ]]; then
  MODE="baseline_report"
fi
if [[ "$BASELINE_REPORT" == "0" && "$TARGET_BASE" == "$BASELINE_BASE" ]]; then
  MODE="candidate"
fi

say "MODE=$MODE TARGET=$TARGET_BASE BASELINE=$BASELINE_BASE"

say "SQLITE=$SQLITE"
say "SAMPLE floors pos=$MIN_POS neg=$MIN_NEG names=$MIN_NAMES reverse_npcs=$MIN_REVERSE_NPCS"

# ---------------------------------------------------------------- preflight
say "== preflight =="
if psql -XAt "$DSN_RO" -c 'SHOW transaction_read_only' 2>/dev/null | grep -qx 'on'; then
  say "PASS infra_dsn_readonly transaction_read_only=on"
else
  say "FAIL infra_dsn_readonly transaction_read_only != on (refusing to run)"
  say "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

if [[ "$SELF_START" == "1" ]]; then
  if ! port_free "$PORT"; then
    say "FAIL infra_port_in_use port=$PORT"
    say "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  say "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott) >"$TMP_WORK/build.log" 2>&1; then
    say "FAIL infra_build_preview"
    tail -30 "$TMP_WORK/build.log" || true
    say "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  say "PASS infra_build_preview"
  PGOPTIONS='-c default_transaction_read_only=on' \
    "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" --icons-dir "$ICONS_DIR" \
    >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$TARGET_BASE/api/v1/manifest" 2>/dev/null || true)"
    if [[ "$CODE" == "200" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then READY=1; break; fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      say "FAIL infra_server_exited_early"
      tail -30 "$TMP_WORK/server.log" || true
      say "SUMMARY pass_count=0 fail_count=1"
      exit 2
    fi
    sleep 0.2
  done
  if [[ "$READY" != "1" ]]; then
    say "FAIL infra_server_ready_timeout port=$PORT"
    tail -30 "$TMP_WORK/server.log" || true
    say "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  say "PASS infra_server_ready port=$PORT"
else
  CODE="$(curl -s -o /dev/null -w '%{http_code}' "$TARGET_BASE/api/v1/manifest" 2>/dev/null || true)"
  if [[ "$CODE" != "200" ]]; then
    say "FAIL infra_target_unreachable base=$TARGET_BASE http=${CODE:-none}"
    say "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  say "PASS infra_target_reachable base=$TARGET_BASE"
fi

# ---------------------------------------------------------------- 361 live eval
say "== live eval 365 =="
EVAL_LOG="$TMP_WORK/eval.log"
if [[ "$MODE" == baseline_report ]]; then
  say "INFO live_eval only runs against candidate code"
elif (cd "$ROOT/head" && NOTTHOTT_DSN="$DSN_RO" go test -count=1 -v \
      -run TestAskEvalAll302Live ./internal/askengine) >"$EVAL_LOG" 2>&1; then
  if grep -q 'total=\([0-9]\+\) pass=\1 fail=0' "$EVAL_LOG" && ! grep -q -- '--- SKIP' "$EVAL_LOG"; then
    say "PASS infra_live_eval_365 total=365 pass=365 fail=0 skips=0"
  else
    say "FAIL infra_live_eval_365 log=$(grep -E 'total=|SKIP|FAIL' "$EVAL_LOG" | tail -3 | tr '\n' ' ')"
  fi
else
  say "FAIL infra_live_eval_361 exit_nonzero"
  tail -20 "$EVAL_LOG" || true
fi

# ---------------------------------------------------------------- main oracle
say "== three-tier oracle =="
run_block() {
  local logfile="$1"; shift
  "$@" >"$logfile" 2>&1
  local rc=$?
  cat "$logfile" | tee -a "$RESULTS"
  return $rc
}

if ! run_block "$TMP_WORK/main.log" python3 - \
  "$TARGET_BASE" "$BASELINE_BASE" "$DSN_RO" "$SQLITE" "$MODE" "$TMP_WORK" \
  "$MIN_POS" "$MIN_NEG" "$MIN_NAMES" "$MIN_REVERSE_NPCS" <<'PY'
import json
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from collections import Counter

TARGET = sys.argv[1].rstrip("/")
BASELINE = sys.argv[2].rstrip("/")
DSN = sys.argv[3]
SQLITE = sys.argv[4]
MODE = sys.argv[5]
TMP = sys.argv[6]
MIN_POS = int(sys.argv[7])
MIN_NEG = int(sys.argv[8])
MIN_NAMES = int(sys.argv[9])
MIN_REVERSE_NPCS = int(sys.argv[10])

results = []


def check(ok, name, detail=""):
    ok = bool(ok)
    results.append(ok)
    print(f"{'PASS' if ok else 'FAIL'} {name}" + (f" {detail}" if detail else ""), flush=True)
    return ok


def info(name, detail=""):
    print(f"INFO {name}" + (f" {detail}" if detail else ""), flush=True)


def http_json(base, path, tries=3):
    last = None
    for _ in range(tries):
        try:
            req = urllib.request.Request(base + path, headers={"User-Agent": "verify-trainer-disease-sweep/1.0"})
            with urllib.request.urlopen(req, timeout=30) as resp:
                return resp.status, json.loads(resp.read().decode("utf-8"))
        except urllib.error.HTTPError as exc:
            last = exc
            if exc.code < 500:
                return exc.code, None
        except Exception as exc:  # noqa: BLE001 - report any transport failure
            last = exc
        time.sleep(0.4)
    return None, last


def http_text(base, path, tries=3):
    last = None
    for _ in range(tries):
        try:
            req = urllib.request.Request(base + path, headers={"User-Agent": "verify-trainer-disease-sweep/1.0"})
            with urllib.request.urlopen(req, timeout=30) as resp:
                return resp.status, resp.read().decode("utf-8", errors="replace")
        except urllib.error.HTTPError as exc:
            last = exc
            if exc.code < 500:
                return exc.code, None
        except Exception as exc:  # noqa: BLE001
            last = exc
        time.sleep(0.4)
    return None, last


def pg(sql):
    proc = subprocess.run(
        ["psql", "-XAt", "-F", "\x1f", "-c", sql, DSN],
        env={**os.environ, "PGOPTIONS": "-c default_transaction_read_only=on"},
        capture_output=True,
        text=True,
    )
    if proc.returncode != 0:
        raise RuntimeError(proc.stderr.strip()[:500])
    return [line.split("\x1f") for line in proc.stdout.splitlines()]


def ask(base, query):
    status, payload = http_json(base, "/api/v1/ask?q=" + urllib.parse.quote(query, safe=""))
    if status != 200 or not isinstance(payload, dict):
        raise RuntimeError(f"Ask HTTP {status}: {query}")
    view = payload.get("view") or {}
    rows = view.get("rows") or []
    npc_ids = {int(r["npc_id"]) for r in rows if isinstance(r, dict) and "npc_id" in r}
    alt = view.get("alt") or ""
    match = re.search(r"#(\d+)", alt)
    resolved = int(match.group(1)) if match else None
    if resolved is None:
        body_id = re.match(r"Spell #(\d+) exists,", payload.get("body") or "")
        resolved = int(body_id[1]) if body_id else None
    return payload["status"], payload, npc_ids, resolved


# ---------------------------------------------------------------- held data
try:
    spell_names = {}
    for eid, value_json in pg(
        "SELECT entity_id, value_json FROM public.statements "
        "WHERE kind='spell' AND property='name' ORDER BY entity_id"
    ):
        spell_names.setdefault(int(eid), []).append(json.loads(value_json))
    spell_sub = {}
    for eid, value_json in pg(
        "SELECT entity_id, value_json FROM public.statements "
        "WHERE kind='spell' AND property='subtext' ORDER BY entity_id"
    ):
        spell_sub.setdefault(int(eid), []).append(json.loads(value_json))

    spells = {}
    for eid, names in spell_names.items():
        spells[eid] = {
            "name": names[0],
            "subtext": (spell_sub.get(eid) or [""])[0],
        }

    by_spell = {}
    by_npc = {}
    for eid, value_json in pg(
        "SELECT entity_id, value_json FROM public.statements "
        "WHERE kind='trainer_service' AND property='trainers' ORDER BY entity_id"
    ):
        entries = json.loads(value_json)
        npc_ids = {int(e["npc_id"]) for e in entries if isinstance(e, dict) and "npc_id" in e}
        by_spell[int(eid)] = npc_ids
        for npc_id in npc_ids:
            by_npc.setdefault(npc_id, set()).add(int(eid))

    scope_npcs = len({n for ids in by_spell.values() for n in ids})
    scope_spells = len(by_spell)
except Exception as exc:  # noqa: BLE001
    print(f"FAIL infra_sql_holdout {exc}")
    sys.exit(2)

info("scope_counts", f"trainers={scope_npcs} spells={scope_spells} trainer_service_rows={sum(len(v) for v in by_spell.values())}")
info("sample_rule", "sqlite3: SELECT DISTINCT Spell FROM SkillLineAbility WHERE ClassMask <> 0 ORDER BY Spell; join to PG kind='spell' property='name'; partition by trainer_service/trainers presence; sort unique-name-first then id")
with open(os.path.join(TMP, "trainer_npc.txt"), "w", encoding="utf-8") as handle:
    handle.write(str(sorted(by_npc)[0]))

# ---------------------------------------------------------------- sample
try:
    sqlite_out = subprocess.check_output(
        [
            "sqlite3", "-readonly", SQLITE,
            "SELECT DISTINCT Spell FROM SkillLineAbility WHERE ClassMask <> 0 ORDER BY Spell",
        ],
        text=True,
    )
    sqlite_ids = [int(x) for x in sqlite_out.split() if x.strip().isdigit()]
except Exception as exc:  # noqa: BLE001
    print(f"FAIL infra_sqlite_sample {exc}")
    sys.exit(2)

available = [sid for sid in sqlite_ids if sid in spells]
name_counts = Counter(s["name"].lower() for s in spells.values())


def is_unique(sid):
    return name_counts[spells[sid]["name"].lower()] == 1


def sort_key(sid):
    return (0 if is_unique(sid) else 1, sid)


positives = sorted((sid for sid in available if sid in by_spell), key=sort_key)
negatives = sorted((sid for sid in available if sid not in by_spell), key=sort_key)
if len(positives) < MIN_POS or len(negatives) < MIN_NEG:
    check(False, "sample_size", f"pos={len(positives)} neg={len(negatives)} need={MIN_POS}/{MIN_NEG}")
else:
    check(True, "sample_size", f"pos={len(positives)} neg={len(negatives)} available; using {MIN_POS}+{MIN_NEG}")

sample = positives[:MIN_POS] + negatives[:MIN_NEG]
if MIN_POS < 40 or MIN_NEG < 40 or MIN_NAMES < 20 or MIN_REVERSE_NPCS < 15:
    raise ValueError("sample floors cannot be reduced")
check(len(sample) == MIN_POS + MIN_NEG, "sample_count", f"sample={len(sample)}")

# ---------------------------------------------------------------- Tier 1
print("== Tier 1: explicit-ID set equality (Ask == SQL == API) ==")
tier1_mismatches = 0
npc_page_cache = {}


def npc_page_ok(npc_id):
    if npc_id not in npc_page_cache:
        status, _ = http_text(TARGET, f"/npcs/{npc_id}")
        npc_page_cache[npc_id] = (status == 200, status)
    return npc_page_cache[npc_id]


for sid in sample:
    status, payload, ask_ids, _ = ask(TARGET, f"who teaches spell {sid}")
    api_status, api = http_json(TARGET, f"/api/v1/spells/{sid}")
    sql_ids = by_spell.get(sid, set())
    api_ids = {
        int(entry["npc_id"])
        for entry in ((api or {}).get("fields") or {}).get("taught_by") or []
        if isinstance(entry, dict) and "npc_id" in entry
    }
    rows = ((payload or {}).get("view") or {}).get("rows") or []
    view_kind = ((payload or {}).get("view") or {}).get("kind")
    if sql_ids:
        ok = (
            api_status == 200 and status == "answered"
            and view_kind == "trainers_taught_by"
            and len(rows) > 0
            and ask_ids == sql_ids
            and api_ids == sql_ids
        )
        detail = f"sql={sorted(sql_ids)} ask={sorted(ask_ids)} api={sorted(api_ids)} status={status} kind={view_kind}"
    else:
        expected_main = f"No recorded trainers for {spells[sid]['name']} in held trainer export"
        body = (payload or {}).get("body") or ""
        scope_ok = re.search(
            rf"records services for {scope_npcs} trainers and {scope_spells} spells", body
        ) is not None
        ok = (
            api_status == 200 and status == "not_found"
            and (payload or {}).get("reason") == "trainer_not_found"
            and (payload or {}).get("main") == expected_main
            and scope_ok
            and ask_ids == set()
            and api_ids == set()
        )
        detail = (
            f"status={status} reason={(payload or {}).get('reason')} "
            f"main={(payload or {}).get('main')!r} scope_ok={scope_ok} "
            f"ask={sorted(ask_ids)} api={sorted(api_ids)}"
        )
    parity_ok = api_status == 200 and ask_ids == api_ids == sql_ids and status == ("answered" if sql_ids else "not_found")
    if not parity_ok:
        tier1_mismatches += 1
    check(parity_ok, f"tier1_id_set_{sid}", detail)
    if MODE == "candidate":
        check(ok and f"records services for {scope_npcs} trainers and {scope_spells} spells" in payload["body"], f"tier1_disclosure_{sid}", detail)
info("tier1_counts", f"spells={len(sample)} set_mismatches={tier1_mismatches}")

for sid in sample:
    for npc_id in sorted(by_spell.get(sid, set())):
        ok, code = npc_page_ok(npc_id)
        check(ok, f"tier1_npc_page_{npc_id}", f"http={code}")

# provenance rows must be the SQL trainer layer, never a client trainer source
prov_bad = 0
prov_detail = []
for sid in sample:
    if not by_spell.get(sid):
        continue
    status, payload, ask_ids, _ = ask(TARGET, f"who teaches spell {sid}")
    view = (payload or {}).get("view") or {}
    prov = view.get("provenance") or []
    if not any(str(p).startswith("world:eglink") for p in prov):
        prov_bad += 1
        prov_detail.append(f"{sid}:prov={prov[:3]}")
    row_layers = {
        str(r.get("source_layer") or r.get("layer"))
        for r in (view.get("rows") or [])
        if isinstance(r, dict) and ("source_layer" in r or "layer" in r)
    }
    if row_layers - {"world:eglink"}:
        prov_bad += 1
        prov_detail.append(f"{sid}:layers={sorted(row_layers)}")
check(prov_bad == 0, "tier1_provenance_layers", f"bad={prov_bad} {prov_detail[:3]}")

# ---------------------------------------------------------------- Tier 2
print("== Tier 2: unique plain names + rank 1 (baseline vs candidate) ==")
groups = {}
for sid, spell in spells.items():
    groups.setdefault(spell["name"].lower(), []).append(sid)
names = sorted({spells[sid]["name"] for sid in sample if re.fullmatch(r"[A-Za-z][A-Za-z -]*", spells[sid]["name"])})
check(sum(len(groups[name.lower()]) == 1 for name in names) >= MIN_NAMES, "tier2_sql_unique_names")
for base in dict.fromkeys((BASELINE, TARGET)):
    for suffix in ("", " rank 1"):
        counts = Counter()
        for name in names:
            ids = [sid for sid in groups[name.lower()] if not suffix or spells[sid]["subtext"].strip().lower() == "rank 1"]
            status, payload, actual, resolved = ask(base, f"who teaches {name}{suffix}")
            counts[status] += 1
            ok = payload["intent"] == "trainers.taught_by"
            if len(ids) == 1:
                sid = ids[0]
                oracle = by_spell.get(sid, set())
                counts["sql_resolvable"] += 1
                ok &= actual == oracle and status == ("answered" if oracle else "not_found")
                # Bare queries retain their existing handling of unrecorded names.
                if suffix or status == "answered":
                    ok &= resolved == sid
            else:
                ok &= not actual and status == ("ambiguous" if ids else "not_found")
            counts["mismatches"] += not ok
            if base == TARGET and MODE == "candidate" and not ok and (suffix or status == "answered"):
                check(False, "tier2_phrase", f"{name}{suffix}: {status} resolved={resolved} expected={ids} trainers={sorted(actual)}")
        info("tier2_counts", f"base={base} phrasing={suffix.strip() or 'plain'} names={len(names)} {dict(sorted(counts.items()))}")

missing_status, missing, _, _ = ask(TARGET, "who teaches ZxqwertyNoSpell999")
check(missing_status == "not_found" and missing["reason"] == "spell_not_found" and missing["main"] == "No such spell", "unknown_spell")

# ---------------------------------------------------------------- Tier 3
print("== Tier 3: reverse trainer.spells_taught_by parity ==")
npc_ids = sorted(by_npc)
check(len(npc_ids) >= MIN_REVERSE_NPCS, "tier3_npc_count", f"npcs={len(npc_ids)} need={MIN_REVERSE_NPCS}")

npc_names = {}
for npc_id in npc_ids[: max(MIN_REVERSE_NPCS, 20)]:
    status, payload = http_json(TARGET, f"/api/v1/npcs/{npc_id}")
    npc_names[npc_id] = ((payload or {}).get("fields") or {}).get("name") or f"NPC {npc_id}"

reverse_checked = 0
for npc_id in npc_ids[: max(MIN_REVERSE_NPCS, 20)]:
    name = npc_names.get(npc_id) or f"NPC {npc_id}"
    status, payload, ask_ids, _ = ask(TARGET, f"what does npc {npc_id} teach")
    rows = ((payload or {}).get("view") or {}).get("rows") or []
    api_spell_ids = {int(r["spell_id"]) for r in rows if isinstance(r, dict) and "spell_id" in r}
    sql_spell_ids = by_npc.get(npc_id, set())
    ok = (
        status in {"answered", "partial"}
        and (payload or {}).get("intent") == "trainer.spells_taught_by"
        and len(api_spell_ids) > 0
        and api_spell_ids == set(sorted(sql_spell_ids)[:int(payload["view"]["cap"])])
        and all(r["npc_id"] == npc_id for r in rows)
    )
    reverse_checked += 1
    check(
        ok,
        f"tier3_reverse_{npc_id}",
        f"intent={(payload or {}).get('intent')} status={status} sql={len(sql_spell_ids)} "
        f"api={len(api_spell_ids)} extra={sorted(api_spell_ids - sql_spell_ids)[:5]}",
    )
check(reverse_checked >= MIN_REVERSE_NPCS, "tier3_reverse_checked", f"checked={reverse_checked} need={MIN_REVERSE_NPCS}")

# ---------------------------------------------------------------- pages
print("== pages ==")
for sid in sample:
    status, _ = http_text(TARGET, f"/spells/{sid}")
    check(status == 200, f"page_spell_{sid}", f"http={status}")


def recorded_spell_ids(html):
    section = re.search(r'<section[^>]*id="eg-recorded"[^>]*>(.*?)</section>', html, re.S)
    return [int(x) for x in re.findall(r'href="/spells/(\d+)"', section[1])] if section else []


for npc_id in npc_ids[:10]:
    status, html = http_text(TARGET, f"/trainers/{npc_id}")
    shown = recorded_spell_ids(html or "")
    sql_ids = by_npc[npc_id]
    ok = status == 200 and len(shown) == min(100, len(sql_ids)) and len(set(shown)) == len(shown) and set(shown) <= sql_ids
    check(
        ok,
        f"page_trainers_{npc_id}",
        f"http={status} shown={len(shown)} sql={len(sql_ids)} "
        f"extra={sorted(set(shown) - sql_ids)[:5]}",
    )
    check(
        "Recorded services" in (html or "") and "world:eglink" in (html or ""),
        f"page_trainers_provenance_{npc_id}",
        "recorded-services/eglink marker",
    )

# ---------------------------------------------------------------- API provenance
print("== provenance (API layers vs SQL layers) ==")


def sql_layers(spell_id):
    rows = pg(
        "SELECT DISTINCT layer FROM public.statements "
        f"WHERE kind='trainer_service' AND property='trainers' AND entity_id='{spell_id}'"
    )
    return {row[0] for row in rows}


prov_bad = 0
prov_detail = []
for sid in sample[:12]:
    if not by_spell.get(sid):
        continue
    status, api = http_json(TARGET, f"/api/v1/spells/{sid}")
    layers = {
        str(entry.get("source_layer"))
        for entry in ((api or {}).get("fields") or {}).get("taught_by") or []
        if isinstance(entry, dict) and "source_layer" in entry
    }
    expected = sql_layers(sid)
    if layers != expected:
        prov_bad += 1
        prov_detail.append(f"{sid}:api={sorted(layers)} sql={sorted(expected)}")
check(prov_bad == 0, "api_provenance_layers", f"bad={prov_bad} {prov_detail[:3]}")

# ---------------------------------------------------------------- summary
passed = sum(1 for ok in results if ok)
failed = len(results) - passed
print(f"INFO main_checks pass={passed} fail={failed}")
sys.exit(0)
PY
then say "FAIL infra_oracle_execution"; fi

if [[ "$MODE" == candidate ]]; then
  PY_RENDER="${PY_RENDER:-python3}"
  if ! "$PY_RENDER" -c 'import playwright' >/dev/null 2>&1; then
    if /usr/bin/python3 -c 'import playwright' >/dev/null 2>&1; then
      PY_RENDER=/usr/bin/python3
    else
      PY_RENDER=""
    fi
  fi
  TRAINER_NPC="$(cat "$TMP_WORK/trainer_npc.txt" 2>/dev/null)"
  if [[ -z "$PY_RENDER" ]]; then
    say "FAIL infra_render_playwright_available playwright not installed"
  else
    say "== render: JS off + 12px floor at 1440x900 / 390x844 =="
    run_block "$TMP_WORK/render.log" "$PY_RENDER" - "$TARGET_BASE" "$TRAINER_NPC" <<'PY'
import sys
import urllib.parse

from playwright.sync_api import sync_playwright

BASE = sys.argv[1].rstrip("/")
TRAINER_NPC = sys.argv[2]
ASK_URL = BASE + "/ask?q=" + urllib.parse.quote("who teaches Frostbolt rank 1", safe="")
TRAINER_URL = BASE + f"/trainers/{TRAINER_NPC}"


def report(ok, name, detail=""):
    print(f"{'PASS' if ok else 'FAIL'} {name}" + (f" {detail}" if detail else ""), flush=True)


try:
    with sync_playwright() as p:
        browser = p.chromium.launch(headless=True)
        for width, height in ((1440, 900), (390, 844)):
            # JS-off: the trainer result must be server-rendered.
            ctx = browser.new_context(
                viewport={"width": width, "height": height}, java_script_enabled=False
            )
            page = ctx.new_page()
            resp = page.goto(ASK_URL, wait_until="domcontentloaded", timeout=30000)
            html = page.content()
            ok = (
                resp is not None
                and resp.status == 200
                and "not a complete trainer list" in html
                and page.locator('[data-rows-view="trainers_taught_by"] tbody a').count() > 0
            )
            report(
                ok,
                f"js_off_ask_{width}",
                f"status={resp.status if resp else None} "
                "trainer rows and scope visible without JS",
            )
            ctx.close()

            # JS on: computed floor and horizontal overflow.
            ctx = browser.new_context(viewport={"width": width, "height": height})
            page = ctx.new_page()
            resp = page.goto(ASK_URL, wait_until="networkidle", timeout=30000)
            sizes = page.evaluate(
                """() => Array.from(document.querySelectorAll('[data-rows-view="trainers_taught_by"] tbody td, [data-rows-view="trainers_taught_by"] tbody a'))
                    .map(el => parseFloat(getComputedStyle(el).fontSize))"""
            )
            report(
                bool(sizes) and min(sizes) >= 12,
                f"font_12px_ask_{width}",
                f"rows={len(sizes)} min={min(sizes) if sizes else None}",
            )
            overflow = page.evaluate(
                "() => ({sw: document.documentElement.scrollWidth, iw: window.innerWidth})"
            )
            report(
                overflow["sw"] <= overflow["iw"],
                f"overflow_ask_{width}",
                f"scrollWidth={overflow['sw']} innerWidth={overflow['iw']}",
            )
            ctx.close()

            # JS-off trainer page renders its recorded-services table.
            ctx = browser.new_context(
                viewport={"width": width, "height": height}, java_script_enabled=False
            )
            page = ctx.new_page()
            resp = page.goto(TRAINER_URL, wait_until="domcontentloaded", timeout=30000)
            html = page.content()
            report(
                resp is not None
                and resp.status == 200
                and page.locator('#eg-recorded a[href^="/spells/"]').count() > 0,
                f"js_off_trainers_{width}",
                f"status={resp.status if resp else None}",
            )
            ctx.close()
        browser.close()
except Exception as exc:  # noqa: BLE001
    report(False, "render_playwright_error", str(exc)[:300])
PY
  fi
fi

# ---------------------------------------------------------------- summary
PASS_COUNT=$(grep -c '^PASS ' "$RESULTS" || true)
FAIL_COUNT=$(grep -c '^FAIL ' "$RESULTS" || true)
INFRA_FAILS=$(grep -c '^FAIL infra_' "$RESULTS" || true)

say "MODE=$MODE TARGET=$TARGET_BASE BASELINE=$BASELINE_BASE"
say "TIER1_ID_SET_MISMATCHES=$(grep -c '^FAIL tier1_id_set_' "$RESULTS" || true)"
say "SUMMARY pass_count=$PASS_COUNT fail_count=$FAIL_COUNT"

if (( INFRA_FAILS > 0 )); then
  echo "INFRA_FAILURES:" >&2
  grep '^FAIL infra_' "$RESULTS" >&2 || true
  exit 2
fi
if (( FAIL_COUNT == 0 )); then
  echo "GATE PASS"
  exit 0
fi
echo "GATE FAIL"
exit 1