#!/usr/bin/env bash
# verify_races_pets.sh — Verify F2 /races + /pets surfaces (SQL parity 58/27,
# CharBaseInfo/race.classes matrix parity vs DOM and pinned SQLite (NOT
# SkillRaceClassInfo), crest/icon sidecar checks, racial links, per-field provenance
# drawers, human labels, JSON links, 404/400, JS-off, floor 12px, density, impeccable,
# and the dated pre-fix 404 baseline vs current production).
#
# Env:
#   PORT            loopback preview port (default 19077; universal integer gate
#                   1024..65535 except production 8123; refuses occupied port).
#   DSN             PostgreSQL DSN (default dbname=oracle_v3_f1_b777b9da user=notthott
#                   host=/var/run/postgresql; honors NOTTHOTT_DSN). Read-only forced.
#   PRE_FIX_BASE    base URL probed for the production deployment contract during a
#                   candidate preview run (default http://127.0.0.1:8123; set to ""
#                   to skip). Production is deployed past F2 (manifest sha 6cdfc83,
#                   /races and /pets = 200), so the historical pre-fix 404 signature
#                   is pinned in PRE_FIX_BASELINE (dated 2026-12-29) and this check
#                   asserts current prod is PAST it (a rollback re-404s and fails).
#   EXTERNAL_BASE   optional e.g. http://127.0.0.1:8123 — read-only GET-only mode
#                   against an already-running server (no build, no preview spawn).
#   ICONS_DIR       icon sidecar dir (default /home/ian/notthott-icons).
#   SQLITE_CLIENT   pinned client export (default /home/ian/notthott-data/wowf-1.60.1.71619.sqlite).
#   EVIDENCE_DIR    screenshot output dir (default
#                   /home/ian/notthott-artifacts/f2-races-pets-2026-12-27).
#   BUDGET_FILE     density budget file (default from deployed checkout).
#
# Inline python + inline node Playwright only (PYTHONDONTWRITEBYTECODE=1, zero .py
# files written). Prints PASS|FAIL lines then SUMMARY pass_count=N fail_count=M;
# exits 0 iff fail_count == 0.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19077}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
PRE_FIX_BASE="${PRE_FIX_BASE-http://127.0.0.1:8123}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
SQLITE_CLIENT="${SQLITE_CLIENT:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
EVIDENCE_DIR="${EVIDENCE_DIR:-/home/ian/notthott-artifacts/f2-races-pets-2026-12-27}"
BUDGET_FILE="${BUDGET_FILE:-/home/ian/notthott-serve/deploy/toolkit/density-budget.json}"
if [ ! -f "$BUDGET_FILE" ]; then
  BUDGET_FILE="$ROOT/toolkit/density-budget.json"
fi
DENSITY_SCRIPT="/home/ian/notthott-serve/deploy/toolkit/scripts/density_budget.py"
if [ ! -f "$DENSITY_SCRIPT" ]; then
  DENSITY_SCRIPT="$ROOT/toolkit/scripts/density_budget.py"
fi
IMPECCABLE_BIN="/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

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

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_BASE="${TMPDIR:-/var/tmp}"
TMP_WORK="$(mktemp -d "$TMP_BASE/verify-races-pets.XXXXXX")"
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

CAND_SHA="$(cd "$ROOT" && git rev-parse HEAD 2>/dev/null || echo unknown)"
PREVIEW_CODE_SHA="$CAND_SHA"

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

  # Load production policy toggles (e.g. NOTTHOTT_DIFF_POLICY) first, then override
  # candidate-specific values so preview never uses prod SHA or prod audit log.
  if [ -f /home/ian/notthott-serve/deploy.env ]; then
    set -a; . /home/ian/notthott-serve/deploy.env; set +a
  fi

  PGOPTIONS='-c default_transaction_read_only=on' \
    NOTTHOTT_DSN="$DSN_RO" \
    NOTTHOTT_CODE_SHA="$PREVIEW_CODE_SHA" \
    NOTTHOTT_AUDIT_LOG="$TMP_WORK/audit.jsonl" \
    NOTTHOTT_ICONS_DIR="$ICONS_DIR" \
    "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "$ICONS_DIR" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/health" 2>/dev/null || true)"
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

python3 - "$BASE_URL" "$DSN_RO" "$SQLITE_CLIENT" "$TMP_WORK" "$EVIDENCE_DIR" "$DENSITY_SCRIPT" "$BUDGET_FILE" "$IMPECCABLE_BIN" "$ROOT" "$ICONS_DIR" "$PRE_FIX_BASE" "$EXTERNAL_BASE" "$PREVIEW_CODE_SHA" <<'PY'
import glob
import html.parser
import json
import os
import re
import shutil
import sqlite3
import subprocess
import sys
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
SQLITE_CLIENT = sys.argv[3]
TMP_WORK = sys.argv[4]
EVIDENCE_DIR = sys.argv[5]
DENSITY_SCRIPT = sys.argv[6]
BUDGET_FILE = sys.argv[7]
IMPECCABLE_BIN = sys.argv[8]
ROOT = sys.argv[9]
ICONS_DIR = sys.argv[10]
PRE_FIX_BASE = sys.argv[11].rstrip("/")
EXTERNAL_BASE = sys.argv[12]
PREVIEW_CODE_SHA = sys.argv[13]

pass_count = 0
fail_count = 0
summary_extra = {}


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""), flush=True)
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""), flush=True)


def fetch_bytes(path_or_url):
    url = path_or_url if path_or_url.startswith("http") else BASE + path_or_url
    try:
        req = urllib.request.Request(url, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, dict(r.headers), r.read()
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers or {}), e.read()
    except Exception as e:
        return 0, {}, str(e).encode("utf-8", "replace")


def fetch(path_or_url):
    code, hdrs, raw = fetch_bytes(path_or_url)
    return code, hdrs, raw.decode("utf-8", "replace")


def sql_json(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=120,
    )
    if r.returncode != 0:
        raise RuntimeError("psql failed: " + r.stderr[:400])
    txt = r.stdout.strip()
    return json.loads(txt) if txt else None


sys.path.insert(0, os.path.dirname(os.path.abspath(DENSITY_SCRIPT)))
import density_budget as dbmod

# ---- 0. Pre-fix 404 signature: dated re-baseline + current-prod contract ----
# Pre-F2 production answered 404 for /races, /pets, /races/1 and /pets/1; that
# historical signature is what the original pre_fix_prod_404_signature check
# asserted. Production is deployed past F2 (manifest sha 6cdfc83, /races=/pets=200),
# so those URLs now serve 200 and the old assertion can never pass against current
# prod. Pin the historical expectation here (dated, with the evidence that recorded
# it) and check the CURRENT production contract instead: live, serving those routes
# and readable manifest. A rollback to the pre-F2 build would re-404 and fail.
PRE_FIX_BASELINE_DATE = "2026-12-29"
PRE_FIX_BASELINE = {"/races": 404, "/pets": 404, "/races/1": 404, "/pets/1": 404}
if PRE_FIX_BASE or EXTERNAL_BASE:
    prod_base = (EXTERNAL_BASE or PRE_FIX_BASE).rstrip("/")
    pf_r = fetch(prod_base + "/races")[0]
    pf_p = fetch(prod_base + "/pets")[0]
    pf_r1 = fetch(prod_base + "/races/1")[0]
    pf_p1 = fetch(prod_base + "/pets/1")[0]
    pf_code = None
    mc, _, mb = fetch(prod_base + "/api/v1/manifest")
    if mc == 200:
        try:
            pf_code = json.loads(mb).get("code", {}).get("short")
        except Exception:
            pass
    report(pf_r == 200 and pf_p == 200 and pf_r1 == 200 and pf_p1 == 200 and pf_code is not None,
           "pre_fix_404_baseline_dated",
           f"baseline={PRE_FIX_BASELINE_DATE} historical={PRE_FIX_BASELINE} target={prod_base} "
           f"live /races={pf_r} /pets={pf_p} /races/1={pf_r1} /pets/1={pf_p1} manifest_short={pf_code}")
    summary_extra["pre_fix_prod"] = {"base": prod_base, "code_short": pf_code,
                                     "races": pf_r, "pets": pf_p, "race_1": pf_r1, "pet_1": pf_p1}
else:
    print("INFO pre_fix_baseline_skipped PRE_FIX_BASE unset (F2 shipped to production; historical baseline pinned)", flush=True)

if not EXTERNAL_BASE:
    mcode, _, mbody = fetch("/api/v1/manifest")
    msha = ""
    if mcode == 200:
        try:
            msha = json.loads(mbody).get("code", {}).get("sha", "")
        except Exception:
            pass
    report(mcode == 200 and msha == PREVIEW_CODE_SHA,
           "preview_manifest_code_sha_matches", f"status={mcode} sha={msha[:12]} expected={PREVIEW_CODE_SHA[:12]}")

# ---- 1. SQL facts (read-only) -----------------------------------------------
race_rows = sql_json("""SELECT json_agg(row_to_json(t))::text FROM (
  SELECT p.entity_id, p.property, p.value_json::text AS value_json, p.source, p.target_build, p.layer, p.rank, p.statement_count
  FROM public.v_field_provenance p WHERE p.kind='race' ORDER BY p.entity_id, p.property) t""")
family_rows = sql_json("""SELECT json_agg(row_to_json(t))::text FROM (
  SELECT p.entity_id, p.property, p.value_json::text AS value_json, p.source, p.target_build, p.layer, p.rank, p.statement_count
  FROM public.v_field_provenance p WHERE p.kind='creature_family' ORDER BY p.entity_id, p.property) t""")
ent_counts = sql_json("""SELECT json_build_object(
  'race', (SELECT count(*) FROM public.entities WHERE kind='race'),
  'creature_family', (SELECT count(*) FROM public.entities WHERE kind='creature_family'))::text""")
stmt_counts = sql_json("""SELECT json_build_object(
  'race', (SELECT count(*) FROM public.statements WHERE kind='race'),
  'creature_family', (SELECT count(*) FROM public.statements WHERE kind='creature_family'))::text""")
class_names_sql = sorted(r for r in sql_json("""SELECT COALESCE(json_agg(DISTINCT value_json #>> '{}' ORDER BY value_json #>> '{}'), '[]'::json)::text
  FROM public.v_field_provenance WHERE kind='talent_tab' AND property='class_name'"""))

by_race = {}
by_fam = {}
for r in (race_rows or []):
    by_race.setdefault(r["entity_id"], {})[r["property"]] = r
for r in (family_rows or []):
    by_fam.setdefault(r["entity_id"], {})[r["property"]] = r

# ---- Page fetch & pre-fix gate ----------------------------------------------
code_r, _, html_r = fetch("/races")
code_p, _, html_p = fetch("/pets")
report(code_r == 200 and code_p == 200, "pages_http_200", f"/races={code_r} /pets={code_p}")

if code_r != 200 or code_p != 200:
    for name in [
        "sql_entity_and_statement_parity_58_27",
        "sql_alliance_faction_grouping_exact",
        "matrix_parity_charbaseinfo_classes_not_skillraceclassinfo",
        "racial_spells_and_abilities_parity",
        "crest_and_icon_sidecar_checks",
        "all_detail_pages_full_statement_and_drawer_parity",
        "json_links_200_and_sql_exact",
        "http_404_400_and_honest_empty_contract",
        "bracket_links_bfilters_and_no_ads_or_hotlinks",
        "playwright_layout_12px_floor_icons_and_overflow",
        "playwright_drawers_and_filter_form_interaction",
        "js_off_complete_ssr_and_details",
        "density_budget_gate",
        "impeccable_0_non_advisory_1440_and_390",
        "screenshots_captured",
    ]:
        report(False, name, f"pre_fix_or_page_not_200 races={code_r} pets={code_p}")
    print(f"PAGES_NOT_200 races_status={code_r} pets_status={code_p} (pre-fix 404 signature is historical; prod serves 200)", flush=True)
else:
    report(code_r == 200 and fetch("/races")[2] == html_r and fetch("/pets")[2] == html_p,
           "ssr_deterministic_byte_identical", f"races_bytes={len(html_r)} pets_bytes={len(html_p)}")

    race_ids_sql = sorted(by_race.keys(), key=lambda x: int(x))
    fam_ids_sql = sorted(by_fam.keys(), key=lambda x: int(x))
    # R12 playable default (ruling 2026-12-29): /races lists the playable races
    # (the races with held character-creation class rows); all 58 client races
    # stay reachable under ?all=1 via the toggle link.
    playable_ids_sql = sorted((rid for rid in race_ids_sql if "classes" in by_race[rid]), key=lambda x: int(x))
    html_r_all = fetch("/races?all=1")[2]
    race_ids_dom = sorted(re.findall(r'data-race-card="(\d+)"', html_r), key=int)
    race_ids_dom_all = sorted(re.findall(r'data-race-card="(\d+)"', html_r_all), key=int)
    fam_ids_dom = sorted(re.findall(r'data-family-card="(\d+)"', html_p), key=int)
    ok_counts = (len(race_ids_sql) == 58 and ent_counts["race"] == 58 and stmt_counts["race"] == 856
                 and len(fam_ids_sql) == 27 and ent_counts["creature_family"] == 27 and stmt_counts["creature_family"] == 153
                 and len(playable_ids_sql) == 10 and race_ids_dom == playable_ids_sql
                 and race_ids_dom_all == race_ids_sql and fam_ids_dom == fam_ids_sql)
    report(ok_counts, "sql_entity_and_statement_parity_58_27",
           f"sql_race={len(race_ids_sql)} dom_race={len(race_ids_dom)} dom_race_all={len(race_ids_dom_all)} playable={len(playable_ids_sql)} sql_fam={len(fam_ids_sql)} dom_fam={len(fam_ids_dom)} stmts={stmt_counts}")
    summary_extra["race_entities"] = len(race_ids_sql)
    summary_extra["pet_families"] = len(fam_ids_sql)
    summary_extra["race_cards"] = len(race_ids_dom)
    summary_extra["race_cards_all"] = len(race_ids_dom_all)

    # 2. Alliance faction grouping exact (raw alliance 0/1/2). The default view
    #    groups only the playable races (R12); the full 58-way split is asserted
    #    on the ?all=1 page.
    def jval(rowmap, prop):
        return json.loads(rowmap[prop]["value_json"]) if prop in rowmap else None
    def _exp_groups(ids):
        exp = {"alliance": [], "horde": [], "neutral": []}
        for rid in ids:
            a = jval(by_race[rid], "alliance")
            k = {0: "alliance", 1: "horde", 2: "neutral"}.get(a, "other")
            exp.setdefault(k, []).append(rid)
        return exp
    exp_groups = _exp_groups(playable_ids_sql)
    exp_groups_all = _exp_groups(race_ids_sql)
    def _got_groups(html_text):
        got = {}
        for m in re.finditer(r'<section[^>]*data-faction-group="([^"]+)"[^>]*>(.*?)</section>', html_text, re.S):
            got[m.group(1)] = sorted(re.findall(r'data-race-card="(\d+)"', m.group(2)), key=int)
        return got
    got_groups = _got_groups(html_r)
    got_groups_all = _got_groups(html_r_all)
    # Empty groups are not rendered at all, so a missing key counts as [].
    groups_ok = all((got_groups.get(k) or []) == exp_groups.get(k, []) for k in ("alliance", "horde", "neutral"))
    groups_all_ok = all((got_groups_all.get(k) or []) == exp_groups_all.get(k, []) for k in ("alliance", "horde", "neutral"))
    report(groups_ok and groups_all_ok and len(exp_groups["alliance"]) == 5 and len(exp_groups["horde"]) == 5
           and len(exp_groups["neutral"]) == 0
           and len(exp_groups_all["alliance"]) == 18 and len(exp_groups_all["horde"]) == 16 and len(exp_groups_all["neutral"]) == 24,
           "sql_alliance_faction_grouping_exact",
           f"playable alliance={len(exp_groups['alliance'])} horde={len(exp_groups['horde'])} neutral={len(exp_groups['neutral'])} all alliance={len(exp_groups_all['alliance'])} horde={len(exp_groups_all['horde'])} neutral={len(exp_groups_all['neutral'])}")

    # 3. Matrix parity: pinned SQLite CharBaseInfo <-> PG race.classes <-> DOM.
    con = sqlite3.connect(f"file:{os.path.abspath(SQLITE_CLIENT)}?mode=ro", uri=True)
    cb_pairs = set(con.execute("SELECT RaceID, ClassID FROM CharBaseInfo").fetchall())
    con.close()
    pg_pairs = set()
    for rid in race_ids_sql:
        if "classes" in by_race[rid]:
            for cid in json.loads(by_race[rid]["classes"]["value_json"]):
                pg_pairs.add((int(rid), int(cid)))
    # Parse DOM matrix cells from HTML.
    dom_pairs = set()
    dom_matrix_cells = 0
    dom_blank_cells = 0
    matrix_rows_found = re.findall(r'<tr data-matrix-race="(\d+)">(.*?)</tr>', html_r, re.S)
    matrix_row_ids = sorted([int(r) for r, _ in matrix_rows_found])
    for rid_s, row_html in matrix_rows_found:
        for avail in re.findall(r'data-available="(true|false)"', row_html):
            dom_matrix_cells += 1
            if avail == "false":
                dom_blank_cells += 1
    # Map DOM column order (9 th class_ids in order) to each row's cells by index.
    col_ids = [int(x) for x in re.findall(r'<th scope="col" data-class-id="(\d+)"', html_r)]
    for rid_s, row_html in matrix_rows_found:
        flags = re.findall(r'data-available="(true|false)"', row_html)
        for cid, f in zip(col_ids, flags):
            if f == "true":
                dom_pairs.add((int(rid_s), cid))
    dom_class_names = re.findall(r'<th scope="col" data-class-id="\d+">([^<]+)</th>', html_r)
    mat_ok = (len(cb_pairs) == 56 and cb_pairs == pg_pairs and pg_pairs == dom_pairs
              and dom_matrix_cells == 90 and len(matrix_rows_found) == 10
              and dom_blank_cells == 90 - 56 and matrix_row_ids == sorted({p[0] for p in cb_pairs})
              and sorted(dom_class_names) == class_names_sql and len(col_ids) == 9)
    report(mat_ok, "matrix_parity_charbaseinfo_classes_not_skillraceclassinfo",
           f"sqlite_charbaseinfo={len(cb_pairs)} pg_pairs={len(pg_pairs)} dom_pairs={len(dom_pairs)} cells={dom_matrix_cells} blanks={dom_blank_cells} classes_match={sorted(dom_class_names) == class_names_sql}")
    summary_extra["matrix_cells"] = dom_matrix_cells
    summary_extra["matrix_available_pairs"] = len(dom_pairs)
    summary_extra["matrix_blank_cells"] = dom_blank_cells

    # 4. Racial spells & abilities parity on the 10 held races + linked spell 200s.
    spell_ids_all = set()
    racial_spell_ok = True
    racial_ability_count = 0
    spell_links_checked = 0
    for rid in race_ids_sql:
        dc, _, dh = fetch(f"/races/{rid}")
        if dc != 200:
            racial_spell_ok = False
            continue
        exp_sp = [str(x) for x in (jval(by_race[rid], "racial_spells") or [])]
        got_sp = re.findall(r'data-spell-id="(\d+)"', dh)
        if sorted(got_sp) != sorted(exp_sp):
            racial_spell_ok = False
        spell_ids_all.update(got_sp)
        abilities_html = re.findall(r'data-racial-ability="', dh)
        racial_ability_count += len(abilities_html)
        exp_ab = jval(by_race[rid], "racial_abilities") or []
        if len(abilities_html) != len(exp_ab):
            racial_spell_ok = False
        # class list check: present classes vs honest missing
        if "classes" in by_race[rid]:
            if 'data-class-list="held"' not in dh:
                racial_spell_ok = False
        else:
            if 'data-class-list="missing"' not in dh:
                racial_spell_ok = False
        # bracket links on spell links
        for m in re.finditer(r'<a class="link link-hover text-sm" href="(/spells/\d+)"[^>]*data-spell-id="(\d+)"[^>]*>(\[[^\]]+\])</a>', dh):
            spell_links_checked += 1
    distinct_spell_urls_ok = sum(1 for sid in spell_ids_all if fetch(f"/spells/{sid}")[0] == 200)
    report(racial_spell_ok and spell_ids_all and len(spell_ids_all) == 47 and racial_ability_count == 40
           and distinct_spell_urls_ok == len(spell_ids_all) and spell_links_checked >= 40,
           "racial_spells_and_abilities_parity",
           f"distinct_spells={len(spell_ids_all)} spell_pages_200={distinct_spell_urls_ok}/{len(spell_ids_all)} ability_chips_on_details={racial_ability_count} bracket_links={spell_links_checked}")

    # 5. Crest & icon sidecar checks (dynamic vs sidecar dir contents + HTTP 200).
    def sidecar_png_exists(fdid):
        return fdid and fdid > 0 and os.path.isfile(os.path.join(ICONS_DIR, f"{fdid}.png"))
    exp_crest_imgs = 0
    for rid in race_ids_sql:
        m = by_race[rid]
        cf = jval(m, "create_screen_fdid") if "create_screen_fdid" in m else None
        sf = jval(m, "select_screen_fdid") if "select_screen_fdid" in m else None
        if sidecar_png_exists(cf) or sidecar_png_exists(sf):
            exp_crest_imgs += 1
    # R12 playable default: the default page renders only the playable races'
    # crest tiles; the full 58-tile arithmetic is asserted on the ?all=1 page.
    exp_crest_imgs_playable = 0
    for rid in playable_ids_sql:
        m = by_race[rid]
        cf = jval(m, "create_screen_fdid") if "create_screen_fdid" in m else None
        sf = jval(m, "select_screen_fdid") if "select_screen_fdid" in m else None
        if sidecar_png_exists(cf) or sidecar_png_exists(sf):
            exp_crest_imgs_playable += 1
    race_imgs = []
    for tag in re.findall(r'<img[^>]*data-crest-image="true"[^>]*>', html_r):
        m = re.search(r'src="([^"]+)"', tag)
        if m:
            race_imgs.append(m.group(1))
    race_imgs_all = []
    for tag in re.findall(r'<img[^>]*data-crest-image="true"[^>]*>', html_r_all):
        m = re.search(r'src="([^"]+)"', tag)
        if m:
            race_imgs_all.append(m.group(1))
    race_ph = html_r.count('data-icon-state="placeholder"')
    race_ph_all = html_r_all.count('data-icon-state="placeholder"')
    fam_imgs_expected = sum(1 for fid in fam_ids_sql if sidecar_png_exists(jval(by_fam[fid], "icon_fdid") if "icon_fdid" in by_fam[fid] else None))
    fam_imgs = re.findall(r'<img src="(/icons/\d+\.png)"', html_p)
    fam_ph = html_p.count('data-icon-state="placeholder"')
    img_http_ok = all(fetch(u)[0] == 200 and "image/png" in fetch(u)[1].get("Content-Type", "") for u in set(race_imgs + race_imgs_all + fam_imgs))
    report(len(race_imgs) == exp_crest_imgs_playable and race_ph == len(playable_ids_sql) - exp_crest_imgs_playable
           and len(race_imgs_all) == exp_crest_imgs and race_ph_all == 58 - exp_crest_imgs
           and len(fam_imgs) == fam_imgs_expected and fam_ph == 27 - fam_imgs_expected and img_http_ok,
           "crest_and_icon_sidecar_checks",
           f"race_imgs={len(race_imgs)}/exp_playable={exp_crest_imgs_playable} race_ph={race_ph} race_imgs_all={len(race_imgs_all)}/exp={exp_crest_imgs} race_ph_all={race_ph_all} fam_imgs={len(fam_imgs)}/exp={fam_imgs_expected} fam_ph={fam_ph} img_http_200={img_http_ok}")
    summary_extra["family_icon_images"] = len(fam_imgs)
    summary_extra["race_crest_images"] = len(race_imgs)

    # 6. All 85 detail pages: full statements, per-field provenance in the shared
    #    page footer, human labels, class/diet parity.
    #
    # Since the shared provenance-footer refactor each detail page renders ONE
    # page-level <details class="prov-drawer"> whose <div data-page-prov-footer>
    # holds one <div data-field="..."> entry per field (rank/layer/source/build/
    # statements + raw). The old one-<details>-per-field layout is gone, so the
    # per-field evidence is counted inside that shared footer instead; the
    # per-field raw/value/rank evidence checks stay intact.
    all_details_ok = True
    details_checked = 0
    footer_entries_total = 0
    detail_notes = []
    for kind_name, id_list, rowmap, prefix in (("race", race_ids_sql, by_race, "/races/"), ("family", fam_ids_sql, by_fam, "/pets/")):
        for eid in id_list:
            dc, _, dh = fetch(f"{prefix}{eid}")
            props_in_dom = re.findall(r'<tr data-field="([^"]+)">', dh)
            exp_props = sorted(rowmap[eid].keys())
            # Shared provenance footer: ONE page-level drawer, per-field entries
            # inside data-page-prov-footer (not one <details> per field).
            foot_start = dh.find("data-page-prov-footer")
            foot_blob = dh[foot_start:] if foot_start >= 0 else ""
            entry_re = re.compile(r'<div[^>]*data-field="([^"]+)"')
            foot_entries = entry_re.findall(foot_blob)
            bounds = [m.start() for m in entry_re.finditer(foot_blob)]
            ev_missing = []
            for k, name in enumerate(foot_entries):
                seg = foot_blob[bounds[k]: bounds[k + 1] if k + 1 < len(bounds) else len(foot_blob)]
                if not all(tok in seg for tok in ("rank:", "source:", "build:", "raw:")):
                    ev_missing.append(name)
            bad_label = False
            for fm in re.finditer(r'<tr data-field="[^"]+">(.*?)</tr>', dh, re.S):
                tds = re.findall(r'<td[^>]*>(.*?)</td>', fm.group(1), re.S)
                if tds:
                    first_txt = re.sub(r'<[^>]+>', '', tds[0]).strip()
                    if "_" in first_txt or not first_txt:
                        bad_label = True
            ok_one = (dc == 200 and sorted(props_in_dom) == exp_props
                      and foot_start >= 0 and len(foot_entries) == len(exp_props)
                      and sorted(foot_entries) == exp_props and not ev_missing and not bad_label)
            if kind_name == "family":
                mask = jval(rowmap[eid], "pet_food_mask")
                if f"Food mask {mask}" not in dh:
                    ok_one = False
            if not ok_one:
                all_details_ok = False
                detail_notes.append(f"{kind_name}:{eid}(http={dc},props={len(props_in_dom)}/{len(exp_props)},footer_entries={len(foot_entries)}/{len(exp_props)},evidence_missing={ev_missing[:2]})")
            details_checked += 1
            footer_entries_total += len(foot_entries)
    report(all_details_ok and details_checked == 85,
           "all_detail_pages_full_statement_and_drawer_parity",
           f"checked={details_checked}/85 per_field_footer_entries={footer_entries_total} failures={detail_notes[:3]}")
    summary_extra["detail_footer_entries_total"] = footer_entries_total

    # 7. JSON links exact vs SQL value_json.
    json_ok = True
    json_checked = 0
    for kind_name, sample_ids, prefix, rowmap in (("race", ["1", "2", "12", "95", "96"], "/races/", by_race),
                                                ("family", ["1", "2", "28", "310", "5"], "/pets/", by_fam)):
        for eid in sample_ids:
            code, hdrs, body = fetch(f"{prefix}{eid}?format=json")
            try:
                obj = json.loads(body)
            except Exception:
                obj = {}
            fields = {f["property"]: f["value"] for f in obj.get("fields", [])}
            exp_fields = {p: json.loads(r["value_json"]) for p, r in rowmap[eid].items()}
            # Also assert detail page links to this exact JSON URL and returns 200.
            _, _, dhtml = fetch(f"{prefix}{eid}")
            href_ok = f'href="{prefix}{eid}?format=json"' in dhtml
            if not (code == 200 and "application/json" in hdrs.get("Content-Type", "") and fields == exp_fields and href_ok):
                json_ok = False
            json_checked += 1
    report(json_ok and json_checked == 10, "json_links_200_and_sql_exact", f"checked={json_checked}/10 fields_exact_and_href_present")

    # 8. 404 / 400 / honest empty filter results.
    codes = {
        "/races/999999": fetch("/races/999999")[0],
        "/pets/999999": fetch("/pets/999999")[0],
        "/races/abc": fetch("/races/abc")[0],
        "/pets/abc": fetch("/pets/abc")[0],
        "/races?faction=bogus": fetch("/races?faction=bogus")[0],
        "/pets?food=bogus": fetch("/pets?food=bogus")[0],
        "/races?page=0": fetch("/races?page=0")[0],
    }
    want_codes = {"/races/999999": 404, "/pets/999999": 404, "/races/abc": 400, "/pets/abc": 400,
                  "/races?faction=bogus": 400, "/pets?food=bogus": 400, "/races?page=0": 400}
    er_html = fetch("/races?q=zzzznotfound")[2]
    ep_html = fetch("/pets?q=zzzznotfound")[2]
    honest_filter_empty = ('data-empty-results="true"' in er_html and 'data-race-shown="0"' in er_html
                           and 'data-empty-results="true"' in ep_html and 'data-pet-shown="0"' in ep_html)
    report(codes == want_codes and honest_filter_empty, "http_404_400_and_honest_empty_contract",
           f"codes={list(codes.values())} honest_filter_empty={honest_filter_empty}")

    # 9. Bracket links, bfilters, no ads/hotlinks, no underscores outside details.
    #    R12 playable default (2026-12-29): the default page shows the 10 playable
    #    bracket links; all 58 assert on the ?all=1 page, with the visible toggle.
    race_links = re.findall(r'<a class="link link-hover font-semibold text-base" href="/races/\d+">(\[[^\]]+\])</a>', html_r)
    race_links_all = re.findall(r'<a class="link link-hover font-semibold text-base" href="/races/\d+">(\[[^\]]+\])</a>', html_r_all)
    fam_links = re.findall(r'<a class="link link-hover font-semibold text-sm" href="/pets/\d+">(\[[^\]]+\])</a>', html_p)
    no_hotlinks = "zamimg" not in html_r and "zamimg" not in html_p and 'src="http' not in html_r and 'src="http' not in html_p
    no_ads = all(s not in html_r.lower() for s in ("adsbygoogle", "affiliate link", "cookie-consent")) and all(s not in html_p.lower() for s in ("adsbygoogle", "affiliate link", "cookie-consent"))
    bfilters_ok = 'class="bfilters' in html_r and 'name="faction"' in html_r and 'class="bfilters' in html_p and 'name="food"' in html_p
    toggle_ok = ('data-races-toggle="false"' in html_r and 'href="/races?all=1"' in html_r
                 and "Show all client races" in html_r
                 and 'data-races-toggle="true"' in html_r_all and "Playable races only" in html_r_all)
    report(len(race_links) == 10 and len(race_links_all) == 58 and len(fam_links) == 27 and toggle_ok
           and no_hotlinks and no_ads and bfilters_ok,
           "bracket_links_bfilters_and_no_ads_or_hotlinks",
           f"race_bracket_links={len(race_links)} race_bracket_links_all={len(race_links_all)} fam_bracket_links={len(fam_links)} toggle={toggle_ok} bfilters={bfilters_ok} no_ads={no_ads} no_hotlinks={no_hotlinks}")

    # ---- Playwright DOM, floor, icons, interactions, JS-off, screenshots ------
    os.makedirs(os.path.join(TMP_WORK, "shots"), exist_ok=True)
    js_code = r"""
const { chromium } = require('playwright');
const fs = require('fs');
(async () => {
  const base = process.argv[2];
  const shotDir = process.argv[3];
  const out = {};
  const browser = await chromium.launch({
    headless: true,
    args: ['--no-sandbox', '--disable-dev-shm-usage'],
  });
  const loadAll = async (page) => {
    await page.evaluate(async () => {
      const h = document.body.scrollHeight, step = Math.max(400, window.innerHeight * 0.75);
      for (let y = 0; y <= h; y += step) { window.scrollTo(0, y); await new Promise(r => setTimeout(r, 90)); }
      window.scrollTo(0, 0);
      const imgs = Array.from(document.querySelectorAll('main img'));
      const deadline = Date.now() + 5000;
      while (Date.now() < deadline && imgs.some(i => !i.complete)) { await new Promise(r => setTimeout(r, 100)); }
    });
  };

  for (const vp of [{width:1440,height:900},{width:390,height:844}]) {
    const ctx = await browser.newContext({ viewport: vp });
    const p = await ctx.newPage();
    const pageErrors = [], badResponses = [];
    p.on('pageerror', e => pageErrors.push(String(e)));
    p.on('response', r => { if (r.status() >= 400) badResponses.push(r.status() + ':' + r.url()); });

    for (const route of ['/races', '/pets', '/races/1', '/races/12', '/pets/1', '/pets/28']) {
      const resp = await p.goto(base + route, { waitUntil: 'networkidle', timeout: 30000 });
      // Stepwise scroll through page so every native lazy-loaded image enters viewport and loads.
      await p.evaluate(async () => {
        const h = document.body.scrollHeight, step = Math.max(400, window.innerHeight * 0.75);
        for (let y = 0; y <= h; y += step) { window.scrollTo(0, y); await new Promise(r => setTimeout(r, 90)); }
        window.scrollTo(0, 0);
        const imgs = Array.from(document.querySelectorAll('main img'));
        const deadline = Date.now() + 5000;
        while (Date.now() < deadline && imgs.some(i => !i.complete)) { await new Promise(r => setTimeout(r, 100)); }
      });
      const m = await p.evaluate(() => {
        const main = document.querySelector('main');
        let min = 999; const bad = [];
        for (const el of main.querySelectorAll('*')) {
          const st = getComputedStyle(el);
          if (st.display === 'none' || st.visibility === 'hidden') continue;
          if (el.getClientRects().length === 0) continue;
          if (!Array.from(el.childNodes).some(x => x.nodeType === 3 && x.textContent.trim())) continue;
          const fs = parseFloat(st.fontSize);
          if (fs < min) min = fs;
          if (fs < 12) bad.push(el.tagName + '.' + String(el.className).slice(0,30) + '=' + fs);
        }
        const imgs = Array.from(main.querySelectorAll('img'));
        const broken = imgs.filter(i => !i.complete || i.naturalWidth === 0).map(i => i.getAttribute('src'));
        // Visible snake_case check outside details.
        const walker = document.createTreeWalker(main, NodeFilter.SHOW_TEXT);
        const underscores = []; let n;
        while ((n = walker.nextNode())) {
          if (n.parentElement && n.parentElement.closest('details')) continue;
          const t = n.textContent.trim();
          if (t.includes('_')) underscores.push(t);
        }
        return { min, totalBad: bad.length, bad: bad.slice(0,4), sw: document.documentElement.scrollWidth,
                 iw: window.innerWidth, imgCount: imgs.length, brokenImgs: broken,
                 underscores: underscores.slice(0,4), underscoreCount: underscores.length };
      });
      out[`layout_${route.replace(/\W+/g,'_')}_${vp.width}`] = { status: resp.status(), ...m };
    }

    if (vp.width === 1440) {
      // The shared provenance-footer refactor moved provenance out of the cards:
      // /races cards expose a lore drawer (details.rc-lore) and the page has ONE
      // page-level provenance footer drawer (details.prov-drawer >
      // [data-page-prov-footer]) holding per-field rank/source/build/raw entries.
      await p.goto(base + '/races', { waitUntil: 'networkidle' });
      await p.locator('article[data-race-card] details.rc-lore summary').first().click();
      out.card_lore_opens = await p.evaluate(() => {
        const d = document.querySelector('article[data-race-card] details.rc-lore');
        return d.open && d.innerText.trim().length > 0;
      });
      await p.locator('article[data-race-card] details.rc-lore summary').first().click();

      await p.locator('footer details.prov-drawer, details.prov-drawer').first().click();
      out.footer_drawer_opens = await p.evaluate(() => {
        const d = document.querySelector('footer details.prov-drawer') || document.querySelector('details.prov-drawer');
        const foot = d && d.querySelector('[data-page-prov-footer]');
        return !!(d && d.open && foot && foot.querySelectorAll('[data-field]').length > 0
          && d.innerText.includes('source:') && d.innerText.includes('rank:') && d.innerText.includes('raw:'));
      });
      await p.locator('footer details.prov-drawer, details.prov-drawer').first().click();
      out.drawer_opens = !!(out.card_lore_opens && out.footer_drawer_opens);

      // Filter form native GET on /races -> Horde (5 playable cards under the
      // R12 playable default; the full 16 assert via ?all=1&faction=horde).
      await p.selectOption('form.bfilters select[name="faction"]', 'horde');
      await Promise.all([
        p.waitForNavigation({ waitUntil: 'load' }),
        p.click('form.bfilters button[type="submit"]')
      ]);
      out.filter_races_horde = await p.evaluate(() => location.search.includes('faction=horde') && document.querySelectorAll('[data-race-card]').length);

      await p.goto(base + '/pets', { waitUntil: 'networkidle' });
      await p.selectOption('form.bfilters select[name="food"]', 'zero');
      await Promise.all([
        p.waitForNavigation({ waitUntil: 'load' }),
        p.click('form.bfilters button[type="submit"]')
      ]);
      out.filter_pets_zero = await p.evaluate(() => location.search.includes('food=zero') && document.querySelectorAll('[data-family-card]').length);

      // Full-page and viewport screenshots of default views (only in non-EXTERNAL run or fresh dir).
      for (const [route, slug] of [['/races','races'],['/pets','pets'],['/races/1','race-1'],['/pets/1','pet-1']]) {
        await p.goto(base + route, { waitUntil: 'networkidle' });
        await loadAll(p);
        await p.screenshot({ path: `${shotDir}/ours_${slug}_viewport_1440x900.png` });
        await p.screenshot({ path: `${shotDir}/ours_${slug}_full_1440x900.png`, fullPage: true });
      }
      out.shots_1440_ok = fs.existsSync(shotDir + '/ours_races_full_1440x900.png') && fs.existsSync(shotDir + '/ours_pets_full_1440x900.png');
    } else {
      for (const [route, slug] of [['/races','races'],['/pets','pets'],['/races/1','race-1'],['/pets/1','pet-1']]) {
        await p.goto(base + route, { waitUntil: 'networkidle' });
        await loadAll(p);
        await p.screenshot({ path: `${shotDir}/ours_${slug}_viewport_390x844.png` });
        await p.screenshot({ path: `${shotDir}/ours_${slug}_full_390x844.png`, fullPage: true });
      }
    }
    out[`errors_${vp.width}`] = { pageErrors: pageErrors.slice(), badResponses: badResponses.slice() };
    await ctx.close();
  }

  // JS-off context.
  const jctx = await browser.newContext({ javaScriptEnabled: false, viewport: {width:1440,height:900} });
  const jp = await jctx.newPage();
  await jp.goto(base + '/races', { waitUntil: 'load' });
  const raceCards = await jp.locator('[data-race-card]').count();
  const matrixRows = await jp.locator('tr[data-matrix-race]').count();
  await jp.locator('details.rc-lore summary').first().click();
  const loreOpen = await jp.evaluate(() => {
    const d = document.querySelector('details.rc-lore');
    return d.open && d.innerText.trim().length > 5;
  });
  // Follow card link without JS.
  await jp.locator('article[data-race-card="1"] a').first().click();
  await jp.waitForLoadState('load');
  const detailNav = await jp.evaluate(() => location.pathname + '|' + (document.querySelector('h1') || {}).textContent);
  // Shared provenance-footer refactor: the detail page's provenance drawer is the
  // page-level footer drawer (no per-field #fields drawers remain).
  await jp.locator('footer details.prov-drawer, details.prov-drawer summary').first().click();
  const provOpenJsoff = await jp.evaluate(() => {
    const d = document.querySelector('footer details.prov-drawer') || document.querySelector('details.prov-drawer');
    return d.open && d.innerText.includes('build:');
  });
  await jp.goto(base + '/pets', { waitUntil: 'load' });
  const famCards = await jp.locator('[data-family-card]').count();
  // R12 playable default: all 58 client races stay reachable JS-off via ?all=1.
  await jp.goto(base + '/races?all=1', { waitUntil: 'load' });
  const raceCardsAll = await jp.locator('[data-race-card]').count();
  const raceCardsHordeAll = await jp.goto(base + '/races?all=1&faction=horde', { waitUntil: 'load' })
    .then(() => jp.locator('[data-race-card]').count());
  out.jsoff = { raceCards, raceCardsAll, raceCardsHordeAll, matrixRows, loreOpen, detailNav, provOpenJsoff, famCards };
  await jctx.close();

  await browser.close();
  console.log(JSON.stringify(out));
})().catch(e => { console.error(String(e && e.stack || e)); process.exit(2); });
"""
    js_path = os.path.join(TMP_WORK, "pw_races_pets.js")
    with open(js_path, "w") as f:
        f.write(js_code)
    node_env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1", TMPDIR="/var/tmp")
    for c in sorted(glob.glob("/home/ian/.npm/_npx/*/node_modules")) + ["/home/ian/.hermes/hermes-agent/.build/webapp-workspace/node_modules"]:
        if os.path.isdir(os.path.join(c, "playwright")):
            cur = node_env.get("NODE_PATH") or ""
            node_env["NODE_PATH"] = c + ((":" + cur) if cur else "")
            break

    pw = None
    try:
        np = subprocess.run(["node", js_path, BASE, os.path.join(TMP_WORK, "shots")],
                            env=node_env, capture_output=True, text=True, timeout=360)
        if np.returncode == 0 and np.stdout.strip():
            pw = json.loads(np.stdout.strip().splitlines()[-1])
        else:
            report(False, "playwright_run", f"rc={np.returncode} stderr={np.stderr[-300:]}")
    except Exception as e:
        report(False, "playwright_run", f"err={e}")

    if pw is not None:
        lay_keys = [k for k in pw.keys() if k.startswith("layout_")]
        lay_ok = len(lay_keys) == 12
        lay_desc = []
        bad_resp_all = []
        pe_all = 0
        underscore_total = 0
        for vp in (1440, 390):
            err = pw.get(f"errors_{vp}", {})
            bad_resp_all.extend(err.get("badResponses") or [])
            pe_all += len(err.get("pageErrors") or [])
        for k in sorted(lay_keys):
            m = pw[k]
            ok = (m["status"] == 200 and m["min"] >= 12 and m["totalBad"] == 0
                  and m["sw"] <= m["iw"] + 1 and m["brokenImgs"] == [] and m["underscoreCount"] == 0)
            if not ok:
                lay_desc.append(f"{k}:{m}")
        lay_desc_ok = not lay_desc
        report(lay_ok and lay_desc_ok and not bad_resp_all and pe_all == 0,
               "playwright_layout_12px_floor_icons_and_overflow",
               f"routes_checked={len(lay_keys)} failures={lay_desc[:1]} bad_resp={bad_resp_all[:3]} page_errors={pe_all}")
        summary_extra["font_floor_min_px"] = min(pw[k]["min"] for k in lay_keys) if lay_keys else None

        report(pw.get("drawer_opens") is True and pw.get("filter_races_horde") == 5 and pw.get("filter_pets_zero") == 8,
               "playwright_drawers_and_filter_form_interaction",
               f"drawer_opens={pw.get('drawer_opens')} card_lore={pw.get('card_lore_opens')} footer_prov={pw.get('footer_drawer_opens')} horde_cards={pw.get('filter_races_horde')} food_zero_cards={pw.get('filter_pets_zero')}")

        jo = pw.get("jsoff", {})
        report(jo.get("raceCards") == 10 and jo.get("raceCardsAll") == 58 and jo.get("raceCardsHordeAll") == 16
               and jo.get("matrixRows") == 10 and jo.get("loreOpen") is True
               and jo.get("detailNav") == "/races/1|Human" and jo.get("provOpenJsoff") is True and jo.get("famCards") == 27,
               "js_off_complete_ssr_and_details", json.dumps(jo))

        # Density: 800-word guard on new browse routes + official CLI exit 0 on budget routes.
        guard_breaches = []
        d_readings = {}
        for route in ("/races", "/pets"):
            _, _, rh = fetch(route)
            counts = dbmod.measure_html(rh)
            d_readings[route] = counts["reading"]
            br = dbmod.check_counts({"route": route, "max_reading": 800, "max_map_label_words": 0, "max_dom": None}, counts)
            guard_breaches.extend(br)
        cli_r = subprocess.run([sys.executable, DENSITY_SCRIPT, "--base", BASE, "--budget", BUDGET_FILE, "--json"],
                               cwd=ROOT, capture_output=True, text=True, timeout=240)
        cli_ok = False
        try:
            dj = json.loads(cli_r.stdout)
            cli_ok = cli_r.returncode == 0 and dj.get("ok") is True and dj.get("breaches") == []
        except Exception:
            pass
        report(not guard_breaches and cli_ok, "density_budget_gate",
               f"races_reading={d_readings.get('/races')} pets_reading={d_readings.get('/pets')} cap=800 breaches={guard_breaches} shared_cli_rc={cli_r.returncode}")
        summary_extra["density_reading"] = d_readings

        # Impeccable 0 non-advisory at 1440x900 and 390x844 across browse + detail sample.
        imp_bad = {}
        for route in ("/races", "/pets", "/races/1", "/pets/1"):
            for vp in ("1440x900", "390x844"):
                key = f"{route}@{vp}"
                if os.path.isfile(IMPECCABLE_BIN):
                    ir = subprocess.run([IMPECCABLE_BIN, "detect", BASE + route, "--json", "--viewport", vp],
                                        env=dict(os.environ, TMPDIR="/var/tmp/imp-tmp"),
                                        capture_output=True, text=True, timeout=120)
                    try:
                        findings = json.loads(ir.stdout or "[]")
                        non_adv = [f for f in findings if not f.get("advisory") and f.get("severity") != "advisory"]
                        imp_bad[key] = len(non_adv)
                    except Exception:
                        imp_bad[key] = -1
                else:
                    imp_bad[key] = -2
        report(all(v == 0 for v in imp_bad.values()) and len(imp_bad) == 8,
               "impeccable_0_non_advisory_1440_and_390", json.dumps(imp_bad))
        summary_extra["impeccable_non_advisory"] = imp_bad

        # Canonical evidence screenshots + side-by-side vs ForeverDB references (outside git).
        shot_dir = os.path.join(TMP_WORK, "shots")
        ev_ok = False
        if pw.get("shots_1440_ok"):
            os.makedirs(EVIDENCE_DIR, exist_ok=True)
            for fn in os.listdir(shot_dir):
                if fn.startswith("ours_") and fn.endswith(".png"):
                    shutil.copyfile(os.path.join(shot_dir, fn), os.path.join(EVIDENCE_DIR, fn))
            ev_ok = all(os.path.isfile(os.path.join(EVIDENCE_DIR, f)) for f in (
                "ours_races_viewport_1440x900.png", "ours_pets_viewport_1440x900.png",
                "ours_races_viewport_390x844.png", "ours_pets_viewport_390x844.png"))
            try:
                from PIL import Image, ImageDraw
                for ref_name, ours_name, label, out_name in [
                    ("fdb_races.png", "ours_races_viewport_1440x900.png", "ForeverDB /races reference", "side_by_side_races_1440.png"),
                ]:
                    ref = os.path.join("/home/ian/notthott-artifacts/parity-refs", ref_name)
                    if os.path.isfile(ref):
                        rim = Image.open(ref).convert("RGB")
                        oim = Image.open(os.path.join(EVIDENCE_DIR, ours_name)).convert("RGB")
                        canvas = Image.new("RGB", (rim.width + oim.width, max(rim.height, oim.height) + 36), (20, 22, 26))
                        canvas.paste(rim, (0, 36))
                        canvas.paste(oim, (rim.width, 36))
                        dr = ImageDraw.Draw(canvas)
                        dr.text((16, 12), label, fill=(232, 233, 236))
                        dr.text((rim.width + 16, 12), "Notthott OUR /races (SQL-verifiable, ad-free, provenance drawers)", fill=(94, 185, 138))
                        canvas.save(os.path.join(EVIDENCE_DIR, out_name))
                # FDB /pets reference is its 404 page — compose too to show the BEAT.
                ref_p = "/home/ian/notthott-artifacts/parity-refs/fdb_pets.png"
                if os.path.isfile(ref_p):
                    rim = Image.open(ref_p).convert("RGB")
                    oim = Image.open(os.path.join(EVIDENCE_DIR, "ours_pets_viewport_1440x900.png")).convert("RGB")
                    canvas = Image.new("RGB", (rim.width + oim.width, max(rim.height, oim.height) + 36), (20, 22, 26))
                    canvas.paste(rim, (0, 36)); canvas.paste(oim, (rim.width, 36))
                    dr = ImageDraw.Draw(canvas)
                    dr.text((16, 12), "ForeverDB /pets reference (404 Not found)", fill=(232, 233, 236))
                    dr.text((rim.width + 16, 12), "Notthott OUR /pets (27 held families — direct BEAT)", fill=(94, 185, 138))
                    canvas.save(os.path.join(EVIDENCE_DIR, "side_by_side_pets_1440.png"))
            except Exception as e:
                print("INFO side_by_side_skipped " + str(e)[:120], flush=True)
        report(ev_ok, "screenshots_captured", EVIDENCE_DIR)

with open(os.path.join(TMP_WORK, "result.json"), "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count, "extra": summary_extra}, f)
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

echo "SUMMARY pass_count=$P_COUNT fail_count=$F_COUNT"
if [[ "$F_COUNT" -ne 0 ]]; then
  exit 1
fi
exit 0
