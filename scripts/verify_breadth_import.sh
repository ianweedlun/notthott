#!/usr/bin/env bash
# verify_breadth_import.sh — Verify the mount + title + holiday statement kinds
# imported from the pinned client export (wowf-1.60.1.71619.sqlite) into PostgreSQL.
#
# Env:
#   PORT          loopback preview port gate. Any integer 1024..65535 EXCEPT 8123
#                 (production port 8123 is always refused) and the port must not be
#                 bound per `ss -tln` (bound port -> refusal). Default 19055.
#                 NOTE: this script needs NO HTTP server and never self-starts one —
#                 the PORT gate exercises the universal port rule only.
#   DSN           PostgreSQL DSN of the database under verification (default:
#                 dbname=oracle_mega_fef4e24e user=notthott host=/var/run/postgresql;
#                 honors SCRATCH_DSN, then NOTTHOTT_DSN, when DSN is unset).
#                 Always read-only: PGOPTIONS='-c default_transaction_read_only=on'
#                 in the environment plus DSN options (never a `SET` prefix).
#   SCRATCH_DSN   optional scratch database for the two-rebuild reprohash determinism
#                 gate (default: DSN itself when its dbname starts with oracle_mega_).
#                 A rebuild is NEVER run against a database whose dbname does not
#                 start with oracle_mega_ — prod/rollback DBs are refused.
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
#      (mount=144, title=41, holiday=23), per-property statement counts, provenance
#      (layer=client, rank=normal, target_build=1.60.1.71619, source non-null),
#      all-row exact value cross-check of every emitted property against the raw
#      SQLite columns (Mount+SpellName, CharTitles, Holidays+HolidayNames), plus a
#      deterministic 20-entity sample per kind (mounts/titles/holidays) checked
#      property-by-property, and the empty-name rollups (mount 5, holiday 5).
#   5. Two scratch rebuilds -> ANALYZE -> reprohash; the two hashes must be identical
#      (determinism note: the importer reads only pinned read-only sources, writes
#      statements ordered by primary key, and the loader inserts deterministically;
#      `ANALYZE;` runs before every reprohash so plans/indexes are stable).
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created). Prints
# PASS|FAIL|SKIP lines then SUMMARY pass_count=N fail_count=M skip_count=K.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19055}"
DSN="${DSN:-${SCRATCH_DSN:-${NOTTHOTT_DSN:-dbname=oracle_mega_fef4e24e user=notthott host=/var/run/postgresql}}}"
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

TMP_WORK="$(mktemp -d "${TMPDIR:-/tmp}/verify-breadth-import.XXXXXX")"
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

# --- 4. Counts / fields / SQLite cross-check / sampled entities ---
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

mount_cols = [r[1] for r in sq.execute("PRAGMA table_info(Mount)")]
mounts = [dict(r) for r in sq.execute("SELECT * FROM Mount ORDER BY ID")]
title_cols = [r[1] for r in sq.execute("PRAGMA table_info(CharTitles)")]
titles = [dict(r) for r in sq.execute("SELECT * FROM CharTitles ORDER BY ID")]
hol_cols = [r[1] for r in sq.execute("PRAGMA table_info(Holidays)")]
holidays = [dict(r) for r in sq.execute("SELECT * FROM Holidays ORDER BY ID")]
spell_names = {r[0]: r[1] for r in sq.execute("SELECT ID, Name_lang FROM SpellName") if r[1] is not None}
holiday_names = {r[0]: r[1] for r in sq.execute("SELECT ID, Name_lang FROM HolidayNames") if r[1] is not None}
sq.close()

emit(len(mounts) == 144, "sqlite_mount_count", "count=%d (want 144)" % len(mounts))
emit(len(titles) == 41, "sqlite_title_count", "count=%d (want 41)" % len(titles))
emit(len(holidays) == 23, "sqlite_holiday_count", "count=%d (want 23)" % len(holidays))

# --- expected statements built from raw SQLite rows (mirrors the importer) ---
exp = {"mount": {}, "title": {}, "holiday": {}}
mount_empty_names = 0
mount_name_lang_rows = 0
for r in mounts:
    mid = r["ID"]
    sid = r["SourceSpellID"]
    name = spell_names.get(sid, "") if sid else ""
    if name == "":
        mount_empty_names += 1
    exp["mount"][(mid, "name")] = name
    if r["Name_lang"] is not None:
        mount_name_lang_rows += 1
        exp["mount"][(mid, "name_lang")] = r["Name_lang"]
    if sid is not None:
        exp["mount"][(mid, "source_spell_id")] = sid
    if r["MountTypeID"] is not None:
        exp["mount"][(mid, "mount_type_id")] = r["MountTypeID"]
    if r["Flags"] is not None:
        exp["mount"][(mid, "flags")] = r["Flags"]
    if r["SourceText_lang"] is not None:
        exp["mount"][(mid, "source_text")] = r["SourceText_lang"]
    if r["Description_lang"] is not None:
        exp["mount"][(mid, "description")] = r["Description_lang"]
    if r["SourceTypeEnum"]:
        exp["mount"][(mid, "source_type_enum")] = r["SourceTypeEnum"]
    if r["PlayerConditionID"]:
        exp["mount"][(mid, "player_condition_id")] = r["PlayerConditionID"]
    if r["UiModelSceneID"]:
        exp["mount"][(mid, "ui_model_scene_id")] = r["UiModelSceneID"]
    if r["MountSpecialRiderAnimKitID"]:
        exp["mount"][(mid, "mount_special_rider_anim_kit_id")] = r["MountSpecialRiderAnimKitID"]

title_name_alt = 0
for r in titles:
    tid = r["ID"]
    if r["Name_lang"] is not None:
        exp["title"][(tid, "name")] = r["Name_lang"]
    if r["Name1_lang"] is not None and (r["Name_lang"] is None or r["Name1_lang"] != r["Name_lang"]):
        exp["title"][(tid, "name_alt")] = r["Name1_lang"]
        title_name_alt += 1
    if r["Mask_ID"]:
        exp["title"][(tid, "mask_id")] = r["Mask_ID"]
    if r["Flags"]:
        exp["title"][(tid, "flags")] = r["Flags"]

holiday_empty_names = 0
for r in holidays:
    hid = r["ID"]
    hn_id = r["HolidayNameID"] or 0
    resolved = hn_id != 0 and hn_id in holiday_names
    name = holiday_names[hn_id] if resolved else ""
    if name == "":
        holiday_empty_names += 1
    exp["holiday"][(hid, "name")] = name
    if r["Duration_0"] is not None:
        exp["holiday"][(hid, "duration")] = r["Duration_0"]
    if r["Flags"] is not None:
        exp["holiday"][(hid, "flags")] = r["Flags"]
    for col, prop in (("Region", "region"), ("Looping", "looping"), ("HolidayNameID", "holiday_name_id"),
                      ("HolidayDescriptionID", "holiday_description_id"), ("Priority", "priority"),
                      ("CalendarFilterType", "calendar_filter_type")):
        if r[col]:
            exp["holiday"][(hid, prop)] = r[col]
    for i in range(1, 10):
        col = "Duration_%d" % i
        if r[col]:
            exp["holiday"][(hid, "duration_%d" % i)] = r[col]
    dates = [r["Date_%d" % i] for i in range(26) if r["Date_%d" % i]]
    if dates:
        exp["holiday"][(hid, "dates")] = dates
    cflags = [r["CalendarFlags_%d" % i] for i in range(10) if r["CalendarFlags_%d" % i]]
    if cflags:
        exp["holiday"][(hid, "calendar_flags")] = cflags
    textures = [r["TextureFileDataID_%d" % i] for i in range(3) if r["TextureFileDataID_%d" % i]]
    if textures:
        exp["holiday"][(hid, "texture_file_data_ids")] = textures

exp_props = {}
for kind, d in exp.items():
    for (eid, prop) in d:
        exp_props[(kind, prop)] = exp_props.get((kind, prop), 0) + 1

# --- PG entity counts ---
ent = {k: int(n) for k, n in psql("SELECT kind, count(*) FROM entities WHERE kind IN ('mount','title','holiday') GROUP BY 1")}
emit(ent.get("mount") == 144 and ent.get("title") == 41 and ent.get("holiday") == 23,
     "pg_entity_counts", "mount=%s title=%s holiday=%s (want 144/41/23)" % (ent.get("mount"), ent.get("title"), ent.get("holiday")))

# --- PG statement counts per (kind, property) ---
got_props = {}
for kind, prop, n in psql("SELECT kind, property, count(*) FROM statements WHERE kind IN ('mount','title','holiday') GROUP BY 1,2"):
    got_props[(kind, prop)] = int(n)
props_ok = got_props == {k: v for k, v in exp_props.items() if v > 0}
detail = " ".join("%s.%s=%d" % (k[0], k[1], v) for k, v in sorted(got_props.items()))
emit(props_ok, "pg_statement_properties", "got: " + detail)
if not props_ok:
    for k, v in sorted(exp_props.items()):
        if got_props.get(k, 0) != v:
            print("FAIL pg_statement_property %s.%s got=%s want=%s" % (k[0], k[1], got_props.get(k, 0), v))

kind_totals = {k: sum(v for (kk, p), v in got_props.items() if kk == k) for k in ("mount", "title", "holiday")}
exp_totals = {k: sum(v for (kk, p), v in exp_props.items() if kk == k) for k in ("mount", "title", "holiday")}
emit(kind_totals == exp_totals and kind_totals == {"mount": 1303, "title": 111, "holiday": 200},
     "pg_statement_counts", "mount=%d title=%d holiday=%d total=%d (want 1303/111/200/1614)" % (
         kind_totals["mount"], kind_totals["title"], kind_totals["holiday"],
         kind_totals["mount"] + kind_totals["title"] + kind_totals["holiday"]))

# --- provenance on every mount/title/holiday statement ---
total_ent_stmts = sum(kind_totals.values())
bad = int(psql("""SELECT count(*) FROM statements WHERE kind IN ('mount','title','holiday')
    AND (layer <> 'client' OR rank <> 'normal' OR target_build <> '1.60.1.71619'
         OR source IS NULL OR source = '')""")[0][0])
emit(bad == 0 and total_ent_stmts == 1614, "pg_provenance",
     "rows=%d bad=%d (layer=client rank=normal target_build=1.60.1.71619 source=non-null)" % (total_ent_stmts, bad))

# --- fetch all statements for exact cross-check ---
pg = {"mount": {}, "title": {}, "holiday": {}}
for kind, eid, prop, val in psql("""SELECT kind, entity_id, property, value_json::text FROM statements
    WHERE kind IN ('mount','title','holiday')"""):
    pg[kind][(int(eid), prop)] = json.loads(val)

for kind, label in (("mount", "mounts"), ("title", "titles"), ("holiday", "holidays")):
    mism = []
    for key in sorted(set(exp[kind]) | set(pg[kind])):
        if exp[kind].get(key) != pg[kind].get(key):
            mism.append((key[0], key[1], pg[kind].get(key), exp[kind].get(key)))
    emit(len(mism) == 0, "all_%s_field_crosscheck" % label,
         "entities=%d statements=%d mismatches=%d" % (
             len({k[0] for k in exp[kind]}), len(exp[kind]), len(mism)))
    for m in mism[:5]:
        print("FAIL all_%s_mismatch %s" % (label, (m,)))

# --- 20 deterministically sampled entities per kind, every emitted property ---
for kind, label in (("mount", "mounts"), ("title", "titles"), ("holiday", "holidays")):
    ids = sorted({k[0] for k in exp[kind]})
    n = len(ids)
    sampled = sorted({ids[round(i * (n - 1) / 19)] for i in range(20)})
    while len(sampled) < 20:
        for cand in ids:
            if cand not in sampled:
                sampled.append(cand)
                break
        sampled = sorted(sampled)
    sample_bad = 0
    for eid in sampled:
        props = [p for (i, p) in exp[kind] if i == eid] + [p for (i, p) in pg[kind] if i == eid]
        for prop in sorted(set(props)):
            if exp[kind].get((eid, prop)) != pg[kind].get((eid, prop)):
                sample_bad += 1
                print("FAIL sampled_%s entity=%d prop=%s got=%s want=%s" % (
                    label, eid, prop, pg[kind].get((eid, prop)), exp[kind].get((eid, prop))))
    emit(sample_bad == 0, "sampled_%s_20_all_properties" % label,
         "ids=%s" % ",".join(str(x) for x in sampled))

# --- summary-derived SQLite cross-checks ---
emit(mount_empty_names == 5 and mount_name_lang_rows == 144 and holiday_empty_names == 5 and title_name_alt == 1,
     "sqlite_crosscheck_rollup",
     "mount_name_empty=%d mount_name_lang_rows=%d holiday_name_empty=%d title_name_alt_rows=%d" % (
         mount_empty_names, mount_name_lang_rows, holiday_empty_names, title_name_alt))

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
  if [[ -z "$SCRATCH_DB" && "$(dsn_dbname "$DSN")" == oracle_mega_* ]]; then
    SCRATCH_DSN="$DSN"
    SCRATCH_DB="$(dsn_dbname "$SCRATCH_DSN")"
  fi
  if [[ -z "$SCRATCH_DB" ]]; then
    skip "rebuild_determinism (no SCRATCH_DSN; DSN dbname is not oracle_mega_*)"
  elif [[ "$SCRATCH_DB" != oracle_mega_* ]]; then
    fail "refused_rebuild_target dbname=$SCRATCH_DB (only oracle_mega_* scratch DBs are rebuilt)"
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
