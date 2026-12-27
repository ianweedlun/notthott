#!/usr/bin/env bash
# verify_race_pet_import.sh — Verify the race + creature_family statement kinds
# imported from the pinned client export (wowf-1.60.1.71619.sqlite) into PostgreSQL.
#
# Env:
#   PORT          loopback port gate. Any integer 1024..65535 EXCEPT 8123 and not
#                 bound per `ss -tln` (bound port -> refusal). Default 19075.
#                 NOTE: this script needs NO HTTP server and never self-starts one.
#   DSN           PostgreSQL DSN of the database under verification (default:
#                 dbname=oracle_racepet_f1a user=notthott host=/var/run/postgresql;
#                 honors SCRATCH_DSN, then NOTTHOTT_DSN, when DSN is unset).
#                 Always read-only (PGOPTIONS env + DSN options, never `SET`).
#   SCRATCH_DSN   optional scratch database for the two-rebuild reprohash
#                 determinism gate. A rebuild is NEVER run against a database
#                 whose dbname does not start with oracle_racepet_ (prod/rollback
#                 DBs are refused).
#   SKIP_REBUILD  set to 1 to skip the two-rebuild determinism gate.
#   PRE_FIX_DSN   optional read-only DSN of a pre-import database (e.g. prod):
#                 asserts 0 race / creature_family entities and 0 statements.
#   BASE_DSN      optional read-only DSN of the base-only database (e.g. pre-import
#                 prod pin): asserts statements delta = race+creature_family new
#                 statements, entity delta = 85, qualifiers unchanged.
#   CLIENT_DB     pinned client export SQLite, mode=ro (default
#                 /home/ian/notthott-data/wowf-1.60.1.71619.sqlite).
#
# Prints PASS|FAIL|SKIP lines then SUMMARY pass_count=N fail_count=M skip_count=K.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19075}"
DSN="${DSN:-${SCRATCH_DSN:-${NOTTHOTT_DSN:-dbname=oracle_racepet_f1a user=notthott host=/var/run/postgresql}}}"
SCRATCH_DSN="${SCRATCH_DSN:-}"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
SKIP_REBUILD="${SKIP_REBUILD:-0}"
PRE_FIX_DSN="${PRE_FIX_DSN:-}"
BASE_DSN="${BASE_DSN:-}"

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

TMP_WORK="$(mktemp -d "${TMPDIR:-/tmp}/verify-racepet-import.XXXXXX")"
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
pass "port_gate port=$PORT (valid, unbound; no HTTP server needed/started)"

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

# --- 3. ANALYZE + reprohash (read-only session) ---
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

# --- 4. Counts / provenance / SQLite cross-checks (all rows + 20 per kind) ---
PY_OUT="$(python3 - "$ENTITY_DSN_RO" "$CLIENT_DB" "$PRE_FIX_DSN" "$BASE_DSN" <<'PY'
import json
import sqlite3
import subprocess
import sys

dsn, client_db, pre_fix_dsn, base_dsn = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
fails = []


def emit(ok, name, detail=""):
    print(("PASS " if ok else "FAIL ") + name + ((" " + detail) if detail else ""))
    if not ok:
        fails.append(name)


def psql(sql, target=None):
    p = subprocess.run(["psql", target or dsn, "-qAt", "-F", "\t", "-v", "ON_ERROR_STOP=1", "-c", sql],
                       capture_output=True, text=True)
    if p.returncode != 0:
        raise SystemExit("psql failed: " + p.stderr.strip()[:400])
    return [line.split("\t") for line in p.stdout.splitlines() if line != ""]


sq = sqlite3.connect("file:" + client_db + "?mode=ro", uri=True)
sq.row_factory = sqlite3.Row

races = sq.execute("""SELECT ID, Name_lang, Short_name_lang, Lore_name_lang, LoreDescription_lang,
    Flags, FactionID, Alliance, CreatureType, UiDisplayOrder, PlayableRaceBit, BaseLanguage,
    DefaultClassID, CreateScreenFileDataID, SelectScreenFileDataID
    FROM ChrRaces ORDER BY ID""").fetchall()
fams = sq.execute("""SELECT ID, Name_lang, PetFoodMask, PetTalentType, SkillLine_0, IconFileID, SkillLine_1
    FROM CreatureFamily ORDER BY ID""").fetchall()
ct_names = {r[0]: r[1] for r in sq.execute("SELECT ID, Name_lang FROM CreatureType")}

# classes from CharBaseInfo (explicit RaceID/ClassID pairs)
cbi = {}
for rid, cid in sq.execute("SELECT RaceID, ClassID FROM CharBaseInfo"):
    cbi.setdefault(rid, set()).add(cid)
for k in list(cbi):
    cbi[k] = sorted(cbi[k])

# racial_spells from racial SkillLine (CategoryID=9 AND Flags=146) + 64-bit race mask on PlayableRaceBit
rsl = [r[0] for r in sq.execute("SELECT ID FROM SkillLine WHERE CategoryID=9 AND Flags=146 ORDER BY ID")]
abilities = []
if rsl:
    q = "SELECT Spell, RaceMasks_0, RaceMasks_1 FROM SkillLineAbility WHERE SkillLine IN (%s)" % ",".join("?" * len(rsl))
    abilities = sq.execute(q, rsl).fetchall()
spell_names = {r[0]: r[1] for r in sq.execute("SELECT ID, Name_lang FROM SpellName")}

rab = {}
for rid, name, desc, sdesc, icon, order in sq.execute(
        'SELECT ChrRacesID, Name_lang, Description_lang, DescriptionShort_lang, Icon, "Order" FROM ChrRaceRacialAbility ORDER BY ChrRacesID, "Order", ID'):
    rab.setdefault(rid, []).append({
        "name": name if name is not None else "",
        "description": desc if desc is not None else "",
        "short_description": sdesc if sdesc is not None else "",
        "icon_fdid": icon if icon is not None else 0,
        "order": order if order is not None else 0,
    })
sq.close()


def exp_race(r):
    e = {}
    for prop, col in (("name", "Name_lang"), ("short_name", "Short_name_lang"),
                      ("lore_name", "Lore_name_lang"), ("lore_description", "LoreDescription_lang"),
                      ("flags", "Flags"), ("faction_id", "FactionID"), ("alliance", "Alliance"),
                      ("creature_type", "CreatureType"), ("ui_display_order", "UiDisplayOrder"),
                      ("playable_race_bit", "PlayableRaceBit"), ("base_language", "BaseLanguage"),
                      ("default_class_id", "DefaultClassID")):
        if r[col] is not None:
            e[prop] = r[col]
    if r["CreatureType"] is not None:
        e["creature_type_name"] = ct_names.get(r["CreatureType"], "")
    if r["CreateScreenFileDataID"]:
        e["create_screen_fdid"] = r["CreateScreenFileDataID"]
    if r["SelectScreenFileDataID"]:
        e["select_screen_fdid"] = r["SelectScreenFileDataID"]
    if r["ID"] in cbi:
        e["classes"] = cbi[r["ID"]]
    bit = r["PlayableRaceBit"]
    if bit is not None and 0 <= bit < 64:
        sps = set()
        for a in abilities:
            m = (a["RaceMasks_0"] & 0xFFFFFFFF) | ((a["RaceMasks_1"] & 0xFFFFFFFF) << 32)
            if m & (1 << bit):
                sps.add(a["Spell"])
        if sps:
            e["racial_spells"] = sorted(sps)
    if r["ID"] in rab:
        e["racial_abilities"] = rab[r["ID"]]
    return e


def exp_fam(r):
    e = {}
    for prop, col in (("name", "Name_lang"), ("pet_food_mask", "PetFoodMask"),
                      ("pet_talent_type", "PetTalentType"), ("skill_line_0", "SkillLine_0")):
        if r[col] is not None:
            e[prop] = r[col]
    if r["IconFileID"]:
        e["icon_fdid"] = r["IconFileID"]
    if r["SkillLine_1"]:
        e["skill_line_1"] = r["SkillLine_1"]
    return e


exp_r = {r["ID"]: exp_race(r) for r in races}
exp_f = {r["ID"]: exp_fam(r) for r in fams}

emit(len(races) == 58 and len(fams) == 27, "sqlite_source_counts",
     "race=%d (want 58) creature_family=%d (want 27)" % (len(races), len(fams)))

ent = {k: int(n) for k, n in psql("SELECT kind, count(*) FROM entities WHERE kind IN ('race','creature_family') GROUP BY 1")}
emit(ent.get("race") == 58 and ent.get("creature_family") == 27, "pg_entity_counts",
     "race=%s creature_family=%s (want 58/27)" % (ent.get("race"), ent.get("creature_family")))

got_props = {}
for kind, prop, n in psql("SELECT kind, property, count(*) FROM statements WHERE kind IN ('race','creature_family') GROUP BY 1,2"):
    got_props[(kind, prop)] = int(n)
exp_props = {}
for k, e in exp_r.items():
    for p in e:
        exp_props[("race", p)] = exp_props.get(("race", p), 0) + 1
for k, e in exp_f.items():
    for p in e:
        exp_props[("creature_family", p)] = exp_props.get(("creature_family", p), 0) + 1
emit(got_props == exp_props, "pg_statement_properties",
     "race=%d creature_family=%d total=%d" % (
         sum(v for (k, _), v in got_props.items() if k == "race"),
         sum(v for (k, _), v in got_props.items() if k == "creature_family"),
         sum(got_props.values())))
if got_props != exp_props:
    for k in sorted(set(got_props) | set(exp_props)):
        if got_props.get(k, 0) != exp_props.get(k, 0):
            print("FAIL prop_count %s.%s got=%s want=%s" % (k[0], k[1], got_props.get(k, 0), exp_props.get(k, 0)))

r_total = sum(v for (k, _), v in got_props.items() if k == "race")
f_total = sum(v for (k, _), v in got_props.items() if k == "creature_family")
emit(r_total == 856 and f_total == 153 and r_total + f_total == 1009, "pg_statement_totals",
     "race=%d (want 856) creature_family=%d (want 153) total=%d (want 1009)" % (r_total, f_total, r_total + f_total))

bad = int(psql("""SELECT count(*) FROM statements WHERE kind IN ('race','creature_family')
    AND (layer <> 'client' OR rank <> 'normal' OR target_build <> '1.60.1.71619'
         OR source IS NULL OR source = '')""")[0][0])
emit(bad == 0 and (r_total + f_total) > 0, "pg_provenance",
     "rows=%d bad=%d (layer=client rank=normal target_build=1.60.1.71619 source=non-empty)" % (r_total + f_total, bad))

# Fetch all statements for both kinds into per-entity dicts
pg_r = {}
for eid, prop, val in psql("SELECT entity_id, property, value_json::text FROM statements WHERE kind='race'"):
    pg_r.setdefault(int(eid), {})[prop] = json.loads(val)
pg_f = {}
for eid, prop, val in psql("SELECT entity_id, property, value_json::text FROM statements WHERE kind='creature_family'"):
    pg_f.setdefault(int(eid), {})[prop] = json.loads(val)

# Full all-row cross-check (stronger superset of the 20-kind sample)
all_r_bad = sum(1 for rid, e in exp_r.items() if pg_r.get(rid, {}) != e) + len(set(pg_r) - set(exp_r))
all_f_bad = sum(1 for fid, e in exp_f.items() if pg_f.get(fid, {}) != e) + len(set(pg_f) - set(exp_f))
emit(all_r_bad == 0 and all_f_bad == 0, "pg_all_rows_crosscheck",
     "race_bad=%d/58 family_bad=%d/27" % (all_r_bad, all_f_bad))


def sample_ids(ids, n=20):
    ids = sorted(ids)
    if len(ids) <= n:
        return ids
    out = []
    for i in range(n):
        idx = round(i * (len(ids) - 1) / (n - 1))
        if ids[idx] not in out:
            out.append(ids[idx])
    for cand in ids:
        if len(out) >= n:
            break
        if cand not in out:
            out.append(cand)
    return sorted(out[:n])


r_sample = sample_ids(list(exp_r.keys()), 20)
r_s_ok = sum(1 for rid in r_sample if pg_r.get(rid, {}) == exp_r[rid])
emit(r_s_ok == 20 and len(r_sample) == 20, "race_sqlite_crosscheck_20of20",
     "matched=%d/20 ids=%s" % (r_s_ok, ",".join(str(x) for x in r_sample)))

f_sample = sample_ids(list(exp_f.keys()), 20)
f_s_ok = sum(1 for fid in f_sample if pg_f.get(fid, {}) == exp_f[fid])
emit(f_s_ok == 20 and len(f_sample) == 20, "creature_family_sqlite_crosscheck_20of20",
     "matched=%d/20 ids=%s" % (f_s_ok, ",".join(str(x) for x in f_sample)))

# Matrix + racial spells rollups (held data facts)
matrix_pairs = sum(len(v.get("classes", [])) for v in exp_r.values())
spell_links = sum(len(v.get("racial_spells", [])) for v in exp_r.values())
spell_missing_names = sum(1 for v in exp_r.values() for s in v.get("racial_spells", []) if not spell_names.get(s))
emit(matrix_pairs == 56 and sum(1 for v in exp_r.values() if "classes" in v) == 10,
     "charbaseinfo_matrix_rollup", "pairs=%d race_statements=%d (SkillRaceClassInfo not used: skill-line table)" % (
         matrix_pairs, sum(1 for v in exp_r.values() if "classes" in v)))
emit(spell_links == 50 and spell_missing_names == 0 and sum(1 for v in exp_r.values() if "racial_spells" in v) == 10,
     "racial_spells_rollup", "links=%d statements=%d missing_spell_names=%d racial_abilities_rows=%d" % (
         spell_links, sum(1 for v in exp_r.values() if "racial_spells" in v), spell_missing_names,
         sum(len(v.get("racial_abilities", [])) for v in exp_r.values())))

if pre_fix_dsn:
    pe, ps = [int(x) for x in psql(
        "SELECT (SELECT count(*) FROM entities WHERE kind IN ('race','creature_family')), "
        "(SELECT count(*) FROM statements WHERE kind IN ('race','creature_family'))", target=pre_fix_dsn)[0]]
    emit(pe == 0 and ps == 0, "pre_fix_prod_signature", "entities=%d statements=%d (want 0/0)" % (pe, ps))

if base_dsn:
    b_st = int(psql("SELECT count(*) FROM statements", target=base_dsn)[0][0])
    b_en = int(psql("SELECT count(*) FROM entities", target=base_dsn)[0][0])
    b_ql = int(psql("SELECT count(*) FROM qualifiers", target=base_dsn)[0][0])
    t_st = int(psql("SELECT count(*) FROM statements")[0][0])
    t_en = int(psql("SELECT count(*) FROM entities")[0][0])
    t_ql = int(psql("SELECT count(*) FROM qualifiers")[0][0])
    emit(t_st - b_st == r_total + f_total and t_en - b_en == 85 and t_ql == b_ql,
         "statements_delta_exact",
         "statements %d->%d (delta=%d want %d) entities %d->%d (delta=%d want 85) qualifiers %d->%d" % (
             b_st, t_st, t_st - b_st, r_total + f_total, b_en, t_en, t_en - b_en, b_ql, t_ql))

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
  REBUILD_DSN="$DSN"
  if [[ -n "$SCRATCH_DSN" ]]; then
    REBUILD_DSN="$SCRATCH_DSN"
  fi
  SCRATCH_DB="$(dsn_dbname "$REBUILD_DSN")"
  if [[ -z "$SCRATCH_DB" ]]; then
    skip "rebuild_determinism (no SCRATCH_DSN/DSN dbname resolved)"
  elif [[ "$SCRATCH_DB" != oracle_racepet_* ]]; then
    fail "refused_rebuild_target dbname=$SCRATCH_DB (only oracle_racepet_* scratch DBs are rebuilt)"
  else
    SCRATCH_RO="$(dsn_readonly "$REBUILD_DSN")"
    HASHES=()
    REBUILD_OK=1
    for i in 1 2; do
      if ! ( unset PGOPTIONS; "$TMP_WORK/notthott" oracle build --dsn "$REBUILD_DSN" \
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
      if [[ -n "${HASHES[0]:-}" && "${HASHES[0]}" == "${HASHES[1]}" ]]; then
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
