#!/usr/bin/env bash
# verify_talent_import.sh — Verify the talent + talent_tab statement kinds imported
# from the pinned client export (wowf-1.60.1.71619.sqlite) into PostgreSQL.
#
# Env:
#   PORT          loopback preview port gate. Any integer 1024..65535 EXCEPT 8123
#                 (production port 8123 is always refused) and the port must not be
#                 bound per `ss -tln` (bound port -> refusal). Default 19033.
#                 NOTE: this script needs NO HTTP server and never self-starts one —
#                 the PORT gate exercises the universal port rule only.
#   DSN           PostgreSQL DSN of the database under verification (default:
#                 dbname=oracle_talent_t1_4d2512e1 user=notthott host=/var/run/postgresql;
#                 honors SCRATCH_DSN, then NOTTHOTT_DSN, when DSN is unset).
#                 Always read-only: PGOPTIONS='-c default_transaction_read_only=on'
#                 in the environment plus DSN options (never a `SET` prefix).
#   SCRATCH_DSN   optional scratch database for the two-rebuild reprohash determinism
#                 gate (default: DSN itself when its dbname starts with
#                 oracle_talent_t1_). A rebuild is NEVER run against a database whose
#                 dbname does not start with oracle_talent_t1_ — prod/rollback DBs are
#                 refused.
#   SKIP_REBUILD  set to 1 to skip the two-rebuild determinism gate (read-only checks
#                 only; determinism is then gated in the card's self-gates).
#   CLIENT_DB     pinned client export SQLite, opened read-only with mode=ro (default
#                 /home/ian/notthott-data/wowf-1.60.1.71619.sqlite).
#
# Checks (exit 0 iff fail_count == 0):
#   1. PORT gate (integer 1024..65535 except 8123, not bound per `ss -tln`).
#   2. Build ./cmd/notthott into a mktemp dir outside the worktree.
#   3. ANALYZE; then reprohash on the given DSN (read-only).
#   4. Inline Python: PG entity/statement counts vs SQLite source cross-check
#      (talent=432, talent_tab=27), per-property statement counts, provenance
#      (layer=client, rank=normal, target_build=1.60.1.71619, source non-null),
#      fixed value samples, 20 deterministically sampled talents' prereq/spell-rank
#      statements vs raw Talent rows, and all-432 spell_ranks/spell_id/name/
#      class_mask_resolved cross-check.
#   5. Two scratch rebuilds -> ANALYZE -> reprohash; the two hashes must be identical.
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created). Prints PASS|FAIL|SKIP
# lines then SUMMARY pass_count=N fail_count=M skip_count=K.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19033}"
DSN="${DSN:-${SCRATCH_DSN:-${NOTTHOTT_DSN:-dbname=oracle_talent_t1_4d2512e1 user=notthott host=/var/run/postgresql}}}"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
SKIP_REBUILD="${SKIP_REBUILD:-0}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

P_COUNT=0
F_COUNT=0
S_COUNT=0

pass() { echo "PASS $1"; P_COUNT=$((P_COUNT + 1)); }
fail() { echo "FAIL $1"; F_COUNT=$((F_COUNT + 1)); }
skip() { echo "SKIP $1"; S_COUNT=$((S_COUNT + 1)); }
summary() { echo "SUMMARY pass_count=$P_COUNT fail_count=$F_COUNT skip_count=$S_COUNT"; }

dsn_dbname() {
  printf '%s\n' "${1:-}" | tr ' ' '\n' | sed -n 's/^dbname=//p' | head -1
}

dsn_readonly() {
  case "$1" in
    *"options="*) printf '%s' "$1" ;;
    *) printf '%s options=%s' "$1" "'-c default_transaction_read_only=on'" ;;
  esac
}

TMP_WORK="$(mktemp -d "${TMPDIR:-/tmp}/verify-talent-import.XXXXXX")"
cleanup() { rm -rf "$TMP_WORK"; }
trap cleanup EXIT INT TERM

# --- 1. PORT gate (no server is started by this script) ---
if ! [[ "$PORT" =~ ^[0-9]+$ ]] || [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ] || [ "$PORT" -eq 8123 ]; then
  fail "refused_port_range port=$PORT (allowed integer 1024-65535 except 8123)"
  summary
  exit 2
fi
if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
  fail "port_already_in_use port=$PORT"
  summary
  exit 2
fi
pass "port_gate port=$PORT (valid, unbounded; no HTTP server needed/started)"

ENTITY_DSN_RO="$(dsn_readonly "$DSN")"

if ! psql "$ENTITY_DSN_RO" -qAt -c "select 1" >/dev/null 2>"$TMP_WORK/psql.err"; then
  fail "db_unreachable dsn_dbname=$(dsn_dbname "$DSN") err=$(head -1 "$TMP_WORK/psql.err" 2>/dev/null)"
  summary
  exit 1
fi

if [[ ! -f "$CLIENT_DB" ]]; then
  fail "client_db_missing path=$CLIENT_DB"
  summary
  exit 1
fi

# --- 2. Build the CLI binary outside the worktree ---
if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott) >"$TMP_WORK/build.err" 2>&1; then
  fail "build_binary failed ($(head -3 "$TMP_WORK/build.err" | tr '\n' ' '))"
  summary
  exit 1
fi
pass "build_binary ok"

# --- 3. ANALYZE + reprohash (read-only) ---
if psql "$ENTITY_DSN_RO" -qAt -c "ANALYZE;" >/dev/null 2>"$TMP_WORK/analyze.err"; then
  pass "analyze ok (read-only permitted)"
else
  fail "analyze_failed ($(head -1 "$TMP_WORK/analyze.err" 2>/dev/null))"
fi

if PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" reprohash --dsn "$ENTITY_DSN_RO" >"$TMP_WORK/reprohash.json" 2>"$TMP_WORK/reprohash.err"; then
  RH="$(sed -n 's/.*"reprohash": "\([0-9a-f]\{64\}\)".*/\1/p' "$TMP_WORK/reprohash.json" | head -1)"
  if [[ -n "$RH" ]]; then
    pass "reprohash_readonly hash=$RH"
  else
    fail "reprohash_readonly output missing hash"
  fi
else
  fail "reprohash_readonly failed ($(head -1 "$TMP_WORK/reprohash.err" 2>/dev/null))"
fi

# --- 4. Counts / fields / SQLite cross-check / sampled talents ---
PY_OUT="$(python3 - "$ENTITY_DSN_RO" "$CLIENT_DB" <<'PY'
import json
import sqlite3
import subprocess
import sys

dsn, client_db = sys.argv[1], sys.argv[2]
fails = []


def emit(ok, name, detail=""):
    print(("PASS " if ok else "FAIL ") + name + ((" " + detail) if detail else ""))
    if not ok:
        fails.append(name)


def psql(sql):
    p = subprocess.run(["psql", dsn, "-qAt", "-F", "\t", "-v", "ON_ERROR_STOP=1", "-c", sql],
                       capture_output=True, text=True)
    if p.returncode != 0:
        raise SystemExit("psql failed: " + p.stderr.strip()[:400])
    return [line.split("\t") for line in p.stdout.splitlines() if line != ""]


# --- SQLite source (read-only) ---
sq = sqlite3.connect("file:" + client_db + "?mode=ro", uri=True)
sq.row_factory = sqlite3.Row

tabs = sq.execute("SELECT ID, Name_lang, BackgroundFile, Description_lang, OrderIndex, ClassMask, SpellIconID FROM TalentTab ORDER BY ID").fetchall()
talents = sq.execute("""SELECT ID, TierID, Flags, ColumnIndex, TabID, ClassID, OverridesSpellID, RequiredSpellID,
    CategoryMask_0, CategoryMask_1,
    SpellRank_0, SpellRank_1, SpellRank_2, SpellRank_3, SpellRank_4, SpellRank_5, SpellRank_6, SpellRank_7, SpellRank_8,
    PrereqTalent_0, PrereqTalent_1, PrereqTalent_2, PrereqRank_0, PrereqRank_1, PrereqRank_2
    FROM Talent ORDER BY ID""").fetchall()
spell_names = {r[0]: r[1] for r in sq.execute("SELECT ID, Name_lang FROM SpellName") if r[1] is not None}
sq.close()

tab_by_id = {t["ID"]: t for t in tabs}

emit(len(tabs) == 27, "sqlite_talent_tab_count", "count=%d (want 27)" % len(tabs))
emit(len(talents) == 432, "sqlite_talent_count", "count=%d (want 432)" % len(talents))

# --- expected properties from raw SQLite rows ---
exp_talent_stmts = {}
exp_names = {}
exp_ranks = {}
exp_prereqs = {}
exp_mask = {}
total_rank_elems = 0
empty_names = 0
prereq_rows = 0
required_rows = 0

for r in talents:
    tid = r["ID"]
    ranks = [r["SpellRank_%d" % i] for i in range(9)]
    ranks = [x for x in ranks if x]
    total_rank_elems += len(ranks)
    base = ranks[0] if ranks else 0
    name = spell_names.get(base, "")
    if base and name == "":
        empty_names += 1
    exp_names[tid] = name
    exp_ranks[tid] = ranks
    pre = []
    for i in range(3):
        pt = r["PrereqTalent_%d" % i]
        if pt:
            pr = r["PrereqRank_%d" % i] or 0
            pre.append({"talent_id": pt, "rank": pr})
    if pre:
        prereq_rows += 1
    exp_prereqs[tid] = pre
    tab = tab_by_id.get(r["TabID"])
    exp_mask[tid] = tab["ClassMask"] if tab is not None else None
    if r["RequiredSpellID"]:
        required_rows += 1

# expected per-property counts (house rules)
exp_props = {
    ("talent_tab", "name"): len(tabs),
    ("talent_tab", "class_mask"): len(tabs),
    ("talent_tab", "order_index"): len(tabs),
    ("talent_tab", "spell_icon_id"): len(tabs),
    ("talent_tab", "background_file"): len(tabs),
    ("talent_tab", "class_name"): len(tabs),
    ("talent_tab", "description"): sum(1 for t in tabs if (t["Description_lang"] or "") != ""),
    ("talent", "tab_id"): len(talents),
    ("talent", "class_mask_resolved"): len(talents),
    ("talent", "tier"): len(talents),
    ("talent", "column_index"): len(talents),
    ("talent", "flags"): len(talents),
    ("talent", "class_id"): len(talents),
    ("talent", "spell_ranks"): len(talents),
    ("talent", "spell_id"): len(talents),
    ("talent", "name"): len(talents),
    ("talent", "description"): len(talents),
    ("talent", "icon_fdid"): 416,
    ("talent", "prereq_talents"): prereq_rows,
    ("talent", "required_spell_id"): required_rows,
    ("talent", "category_mask_0"): sum(1 for r in talents if r["CategoryMask_0"]),
    ("talent", "category_mask_1"): sum(1 for r in talents if r["CategoryMask_1"]),
    ("talent", "overrides_spell_id"): sum(1 for r in talents if r["OverridesSpellID"]),
}

# --- PG entity counts ---
ent = {k: int(n) for k, n in psql("SELECT kind, count(*) FROM entities WHERE kind IN ('talent','talent_tab') GROUP BY 1")}
emit(ent.get("talent") == len(talents) == 432 and ent.get("talent_tab") == len(tabs) == 27,
     "pg_entity_counts", "talent=%s talent_tab=%s (want 432/27)" % (ent.get("talent"), ent.get("talent_tab")))

# --- PG statement counts per (kind, property) ---
got_props = {}
for kind, prop, n in psql("SELECT kind, property, count(*) FROM statements WHERE kind IN ('talent','talent_tab') GROUP BY 1,2"):
    got_props[(kind, prop)] = int(n)
props_ok = got_props == {k: v for k, v in exp_props.items() if v > 0}
detail = " ".join("%s.%s=%d" % (k[0], k[1], v) for k, v in sorted(got_props.items()))
emit(props_ok, "pg_statement_properties", "got: " + detail)
if not props_ok:
    for k, v in sorted(exp_props.items()):
        if got_props.get(k, 0) != v:
            print("FAIL pg_statement_property %s.%s got=%s want=%s" % (k[0], k[1], got_props.get(k, 0), v))

tab_total = sum(v for (k, p), v in got_props.items() if k == "talent_tab")
tal_total = sum(v for (k, p), v in got_props.items() if k == "talent")
emit(tab_total == sum(v for (k, p), v in exp_props.items() if k == "talent_tab") and tal_total == sum(v for (k, p), v in exp_props.items() if k == "talent"),
     "pg_statement_counts", "talent_tab=%d talent=%d total=%d" % (tab_total, tal_total, tab_total + tal_total))

# --- provenance on every talent/talent_tab statement ---
bad = int(psql("""SELECT count(*) FROM statements WHERE kind IN ('talent','talent_tab')
    AND (layer <> 'client' OR rank <> 'normal' OR target_build <> '1.60.1.71619'
         OR source IS NULL OR source = '')""")[0][0])
total_ent_stmts = tab_total + tal_total
emit(bad == 0 and total_ent_stmts > 0, "pg_provenance",
     "rows=%d bad=%d (layer=client rank=normal target_build=1.60.1.71619 source=non-null)" % (total_ent_stmts, bad))

# --- fetch all statements for cross-check ---
rows = psql("""SELECT kind, entity_id, property, value_json::text, source, target_build
    FROM statements WHERE kind = 'talent'
      AND property IN ('spell_ranks','spell_id','prereq_talents','name','class_mask_resolved','tab_id','tier','column_index','flags','class_id')""")
pg = {}
for kind, eid, prop, val, src, build in rows:
    pg[(int(eid), prop)] = json.loads(val)

# tabs: verify all 27 name/class_mask/order_index/spell_icon_id/background_file
tab_rows = psql("""SELECT entity_id, property, value_json::text FROM statements
    WHERE kind = 'talent_tab' AND property IN ('name','class_mask','order_index','spell_icon_id','background_file')""")
tab_pg = {}
for eid, prop, val in tab_rows:
    tab_pg[(int(eid), prop)] = json.loads(val)
tab_mismatch = 0
for t in tabs:
    for prop, col in (("name", "Name_lang"), ("class_mask", "ClassMask"), ("order_index", "OrderIndex"),
                      ("spell_icon_id", "SpellIconID"), ("background_file", "BackgroundFile")):
        if tab_pg.get((t["ID"], prop)) != t[col]:
            tab_mismatch += 1
emit(tab_mismatch == 0, "talent_tab_values_all_27", "mismatches=%d" % tab_mismatch)

# --- all-432 cross-check: spell_ranks, spell_id, name, class_mask_resolved ---
mismatch = []
for r in talents:
    tid = r["ID"]
    if pg.get((tid, "spell_ranks")) != exp_ranks[tid]:
        mismatch.append((tid, "spell_ranks", pg.get((tid, "spell_ranks")), exp_ranks[tid]))
    base = exp_ranks[tid][0] if exp_ranks[tid] else None
    if base is not None and pg.get((tid, "spell_id")) != base:
        mismatch.append((tid, "spell_id", pg.get((tid, "spell_id")), base))
    if pg.get((tid, "name")) != exp_names[tid]:
        mismatch.append((tid, "name", pg.get((tid, "name")), exp_names[tid]))
    if exp_mask[tid] is not None and pg.get((tid, "class_mask_resolved")) != exp_mask[tid]:
        mismatch.append((tid, "class_mask_resolved", pg.get((tid, "class_mask_resolved")), exp_mask[tid]))
    if pg.get((tid, "tab_id")) != r["TabID"]:
        mismatch.append((tid, "tab_id", pg.get((tid, "tab_id")), r["TabID"]))
    if pg.get((tid, "tier")) != r["TierID"]:
        mismatch.append((tid, "tier", pg.get((tid, "tier")), r["TierID"]))
    if pg.get((tid, "column_index")) != r["ColumnIndex"]:
        mismatch.append((tid, "column_index", pg.get((tid, "column_index")), r["ColumnIndex"]))
    if pg.get((tid, "flags")) != r["Flags"]:
        mismatch.append((tid, "flags", pg.get((tid, "flags")), r["Flags"]))
    if pg.get((tid, "class_id")) != r["ClassID"]:
        mismatch.append((tid, "class_id", pg.get((tid, "class_id")), r["ClassID"]))
emit(len(mismatch) == 0, "all_432_talent_field_crosscheck", "mismatches=%d" % len(mismatch))
for m in mismatch[:5]:
    print("FAIL all_432_mismatch %s" % (m,))

# --- 20 deterministically sampled talents: prereq + spell-rank statements vs raw rows ---
ids = sorted(r["ID"] for r in talents)
n = len(ids)
sampled = sorted({ids[round(i * (n - 1) / 19)] for i in range(20)})
while len(sampled) < 20:
    for cand in ids:
        if cand not in sampled:
            sampled.append(cand)
            break
    sampled = sorted(sampled)
sample_bad = 0
for tid in sampled:
    got_pre = pg.get((tid, "prereq_talents"))
    if exp_prereqs[tid]:
        if got_pre != exp_prereqs[tid]:
            sample_bad += 1
            print("FAIL sampled_prereq talent=%d got=%s want=%s" % (tid, got_pre, exp_prereqs[tid]))
    elif got_pre is not None:
        sample_bad += 1
        print("FAIL sampled_prereq talent=%d unexpected_statement=%s" % (tid, got_pre))
    if pg.get((tid, "spell_ranks")) != exp_ranks[tid]:
        sample_bad += 1
        print("FAIL sampled_spell_ranks talent=%d got=%s want=%s" % (tid, pg.get((tid, "spell_ranks")), exp_ranks[tid]))
emit(sample_bad == 0, "sampled_talents_20_prereq_spellrank", "ids=%s" % ",".join(str(x) for x in sampled))

# --- summary-derived SQLite cross-checks ---
emit(empty_names == 16 and total_rank_elems == 1357 and prereq_rows == 65 and required_rows == 1,
     "sqlite_crosscheck_rollup",
     "name_empty=%d spell_rank_elements=%d prereq_rows=%d required_spell_id_rows=%d" % (
         empty_names, total_rank_elems, prereq_rows, required_rows))

sys.exit(1 if fails else 0)
PY
)"
PY_RC=$?
if [[ -n "$PY_OUT" ]]; then
  printf '%s\n' "$PY_OUT"
  P_COUNT=$((P_COUNT + $(printf '%s\n' "$PY_OUT" | grep -c '^PASS ' || true)))
  F_COUNT=$((F_COUNT + $(printf '%s\n' "$PY_OUT" | grep -c '^FAIL ' || true)))
fi
if [[ "$PY_RC" -ne 0 && "$(printf '%s\n' "$PY_OUT" | grep -c '^FAIL ' || true)" -eq 0 ]]; then
  fail "crosscheck_script_exit rc=$PY_RC"
fi

# --- 5. Two scratch rebuilds -> identical reprohash ---
if [[ "$SKIP_REBUILD" == "1" ]]; then
  skip "rebuild_determinism (SKIP_REBUILD=1; determinism gated in card self-gates)"
else
  SCRATCH_DB="$(dsn_dbname "${SCRATCH_DSN:-}")"
  if [[ -z "$SCRATCH_DB" && "$(dsn_dbname "$DSN")" == oracle_talent_t1_* ]]; then
    SCRATCH_DSN="$DSN"
    SCRATCH_DB="$(dsn_dbname "$SCRATCH_DSN")"
  fi
  if [[ -z "$SCRATCH_DB" ]]; then
    skip "rebuild_determinism (no SCRATCH_DSN; DSN dbname is not oracle_talent_t1_*)"
  elif [[ "$SCRATCH_DB" != oracle_talent_t1_* ]]; then
    fail "refused_rebuild_target dbname=$SCRATCH_DB (only oracle_talent_t1_* scratch DBs are rebuilt)"
  else
    SCRATCH_RO="$(dsn_readonly "$SCRATCH_DSN")"
    HASHES=()
    REBUILD_OK=1
    for i in 1 2; do
      if ! ( unset PGOPTIONS; "$TMP_WORK/notthott" oracle build --dsn "$SCRATCH_DSN" \
               --retrieved-at "2026-12-26T20:30:00Z" >"$TMP_WORK/rebuild$i.json" 2>"$TMP_WORK/rebuild$i.err" ); then
        fail "rebuild_$i failed ($(head -1 "$TMP_WORK/rebuild$i.err" 2>/dev/null))"
        REBUILD_OK=0
        break
      fi
      if ! psql "$SCRATCH_RO" -qAt -c "ANALYZE;" >/dev/null 2>"$TMP_WORK/rebuild$i.analyze.err"; then
        fail "rebuild_${i}_analyze failed ($(head -1 "$TMP_WORK/rebuild$i.analyze.err" 2>/dev/null))"
        REBUILD_OK=0
        break
      fi
      if ! PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" reprohash --dsn "$SCRATCH_RO" \
             >"$TMP_WORK/rebuild$i.rh.json" 2>"$TMP_WORK/rebuild$i.rh.err"; then
        fail "rebuild_${i}_reprohash failed ($(head -1 "$TMP_WORK/rebuild$i.rh.err" 2>/dev/null))"
        REBUILD_OK=0
        break
      fi
      HASHES+=("$(sed -n 's/.*"reprohash": "\([0-9a-f]\{64\}\)".*/\1/p' "$TMP_WORK/rebuild$i.rh.json" | head -1)")
    done
    if [[ "$REBUILD_OK" == "1" ]]; then
      if [[ -n "${HASHES[0]:-}" && "${HASHES[0]}" == "${HASHES[1]:-}" ]]; then
        pass "rebuild_determinism scratch_db=$SCRATCH_DB reprohash_1=${HASHES[0]} reprohash_2=${HASHES[1]} identical=true"
      else
        fail "rebuild_determinism scratch_db=$SCRATCH_DB reprohash_1=${HASHES[0]:-} reprohash_2=${HASHES[1]:-} identical=false"
      fi
    fi
  fi
fi

summary
if [[ "$F_COUNT" -ne 0 ]]; then
  exit 1
fi
exit 0
