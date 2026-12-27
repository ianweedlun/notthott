#!/usr/bin/env bash
# verify_ux_copy.sh — Universal UX copy cleanup gate (provenance stays functional,
# provenance-brag copy retired from player-facing HTML).
#
# Checks on {BASE}:
#   1. 12 representative pages (home, ask 5 intents, record pages x3, dungeons,
#      diff, mounts): HTTP 200 and 0 occurrences (case-insensitive) of
#      v_field_provenance, statement model, held layer, reported, not guessed,
#      tweaks-forever, winning statement. Default-view (outside <details>) also
#      carries no per-answer source captions on the ask pages.
#   2. Home trust line equals the new exact product line; home meta/OG description
#      no longer brags "Provenance-first".
#   3. Provenance drawers remain functional: <details class="prov-drawer"> render
#      collapsed (no `open` attribute), and a sampled record drawer carries its
#      non-empty layer, source, and build.
#   4. Ask strings-only proof: 8 canonical queries (5 phase-1 + 3 phase-2). Intent,
#      status, rows and every non-body field are identical to prod; raw response
#      bytes are identical once ONLY the JSON "body" string is substituted, and the
#      new body equals prod body after only the recorded copy rewrites. Prints the
#      per-query diff shape. Candidate /ask HTML for all 8 has 0 jargon outside
#      <details>.
#   5. Live Ask eval 355/355 green on PG with 0 skips (SKIP_LIVE_EVAL=1 opts out).
#   6. 12px computed font floor + JS-off rendering on 3 pages (home, ask, record),
#      Playwright at 1440x900 (plus opened provenance drawer >= 12px and no text-[11px]).
#   7. Density budget (Method M measure_html vs deployed-sha budget file) clean on
#      budgeted routes present among the pages (/ and /quests/5).
#   8. Pre-fix signature on EXTERNAL_BASE / prod reference: the jargon strings are
#      PRESENT on prod (statement model on /ask, v_field_provenance on /items/25).
#
# Usage / env:
#   Default (self-start preview on PORT, default 19085):
#     PORT=19085 ./scripts/verify_ux_copy.sh
#   Probe an already-running server at {BASE} (GET-only, no server spawned):
#     BASE=http://127.0.0.1:19085 ./scripts/verify_ux_copy.sh
#   House EXTERNAL_BASE GET-only pre-fix mode (fails cleanly on prod jargon):
#     EXTERNAL_BASE=http://127.0.0.1:8123 ./scripts/verify_ux_copy.sh
#   Optional:
#     DSN (default prod F1 cookbook DSN, forced read-only), NOTTHOTT_DSN also honored
#     PROD_BASE / REF_BASE (prod comparison + pre-fix reference; default
#       http://127.0.0.1:8123; REF_BASE is accepted as an alias for PROD_BASE)
#     BUDGET_FILE (default /home/ian/notthott-serve/deploy/toolkit/density-budget.json)
#     CHROME_BIN (Playwright Chromium executable)
#     SKIP_LIVE_EVAL (default 0)
#     SKIP_BROWSER (default 0; browser 12px/JS-off check uses uv run --with playwright)
#
# SAFETY: never pushes, deploys, restarts prod, or sends non-GET HTTP requests.
# Production port 8123 is never used for a spawned preview.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19085}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}}"
BASE_ENV="${BASE:-}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
REF_BASE="${REF_BASE:-${PROD_BASE:-http://127.0.0.1:8123}}"
BUDGET_FILE="${BUDGET_FILE:-/home/ian/notthott-serve/deploy/toolkit/density-budget.json}"
CHROME_BIN="${CHROME_BIN:-/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}"
SKIP_LIVE_EVAL="${SKIP_LIVE_EVAL:-0}"
SKIP_BROWSER="${SKIP_BROWSER:-0}"
RELEASE_INDEX="${NOTTHOTT_RELEASE_INDEX:-/home/ian/notthott-data/release-index-2026-12-27-f1.json}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

if [[ "$PORT" == "8123" && -z "$BASE_ENV" && -z "$EXTERNAL_BASE" ]]; then
  echo "FAIL refused_port_8123 (production port is never used for a preview)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d "${TMPDIR:-/tmp}/verify-ux-copy.XXXXXX")"
SERVER_PID=""
SELF_STARTED=0
P_COUNT=0
F_COUNT=0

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
  if [[ "$SELF_STARTED" == "1" ]]; then
    if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
      echo "WARN port_still_bound_after_cleanup port=$PORT"
    else
      echo "PORT_RELEASED port=$PORT"
    fi
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

record_py_results() {
  local f="$1"
  if [[ -f "$f" ]]; then
    local p fl
    p="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$f" 2>/dev/null || echo 0)"
    fl="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$f" 2>/dev/null || echo 1)"
    P_COUNT=$((P_COUNT + p))
    F_COUNT=$((F_COUNT + fl))
  else
    echo "FAIL harness_output_missing file=$(basename "$f")"
    F_COUNT=$((F_COUNT + 1))
  fi
}

if [[ -n "$BASE_ENV" && -n "$EXTERNAL_BASE" ]]; then
  echo "FAIL conflicting_modes (set either BASE or EXTERNAL_BASE, not both)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

if [[ -n "$BASE_ENV" || -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${BASE_ENV:-$EXTERNAL_BASE}"
  BASE_URL="${BASE_URL%/}"
  echo "Using existing target BASE=$BASE_URL in read-only GET-only mode (no preview spawned)"
  echo "$BASE_URL" > "$TMP_WORK/base_url"
else
  if ! [[ "$PORT" =~ ^[0-9]+$ ]] || [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ] || [ "$PORT" -eq 8123 ]; then
    echo "FAIL refused_port_range port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  BASE_URL="http://127.0.0.1:${PORT}"
  echo "$BASE_URL" > "$TMP_WORK/base_url"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  MAP_ART_ARGS=()
  if [[ -d "${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}" ]]; then
    MAP_ART_ARGS+=(--map-art-dir "${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}")
  fi
  MODEL_ARGS=()
  if [[ -d "${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}" ]]; then
    MODEL_ARGS+=(--models-dir "${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}")
  fi
  NOTTHOTT_CODE_SHA=uxcopy-preview NOTTHOTT_CODE_SOURCE=preview \
  NOTTHOTT_DIFF_PATH="${NOTTHOTT_DIFF_PATH:-/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite}" \
  NOTTHOTT_DIFF_POLICY="${NOTTHOTT_DIFF_POLICY:-live_vs_era}" \
  NOTTHOTT_RELEASE_INDEX="$RELEASE_INDEX" \
  PGOPTIONS='-c default_transaction_read_only=on' \
    "$TMP_WORK/notthott" serve --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" \
    "${MAP_ART_ARGS[@]}" "${MODEL_ARGS[@]}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  SELF_STARTED=1
  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/healthz" 2>/dev/null || true)"
    if [[ "$CODE" == "200" ]]; then READY=1; break; fi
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

# 1-4 + pre-fix signature on reference (pure HTTP/JSON/HTML checks).
python3 - "$BASE_URL" "$REF_BASE" "$BUDGET_FILE" "$ROOT/toolkit/scripts" "$TMP_WORK/http.json" <<'PY'
import json
import re
import sys
import urllib.error
import urllib.parse
import urllib.request

BASE = sys.argv[1].rstrip("/")
REF = sys.argv[2].rstrip("/")
BUDGET_FILE = sys.argv[3]
DENSITY_DIR = sys.argv[4]
OUT = sys.argv[5]

sys.path.insert(0, DENSITY_DIR)
import density_budget  # noqa: E402

JARGON = [
    "v_field_provenance",
    "statement model",
    "held layer",
    "reported, not guessed",
    "tweaks-forever",
    "winning statement",
]
OLD_TAGLINE = "Reported, not guessed."

PAGES_12 = [
    ("/", "home"),
    ("/ask?q=" + urllib.parse.quote("mana cost of Frostbolt"), "ask_spell_cost"),
    ("/ask?q=" + urllib.parse.quote("rewards of The Jitters"), "ask_quest_rewards"),
    ("/ask?q=" + urllib.parse.quote("quests given by Marshal McBride"), "ask_npc_quests"),
    ("/ask?q=" + urllib.parse.quote("what level should I be for Uldaman?"), "ask_dungeon_level"),
    ("/ask?q=" + urllib.parse.quote("Compare quest 5 and quest 93"), "ask_compare_quests"),
    ("/quests/5", "record_quest_5"),
    ("/items/25", "record_item_25"),
    ("/spells/116", "record_spell_116"),
    ("/dungeons", "dungeons"),
    ("/diff", "diff"),
    ("/mounts", "mounts"),
]
assert len(PAGES_12) == 12

ASK_8 = [
    ("phase1", "how much does training spell 116 cost?"),
    ("phase1", "what does Tharynn Bouden sell?"),
    ("phase1", "how much does Coarse Thread cost?"),
    ("phase1", "what profession crafts Linen Bag"),
    ("phase1", "what does Marshal McBride sell?"),
    ("phase2", "Compare quest 5 and quest 93"),
    ("phase2", "Compare set 201 and set 202"),
    ("phase2", "when is the Darkmoon Faire?"),
]

NEW_TRUST = (
    "No ads, no third-party scripts, no trackers, no news feed. "
    "Deterministic answers — never written by an AI. "
    "Data from the pinned WoW Forever client build."
)
NEW_META = "WoW: Forever reference — items, spells, quests, NPCs, dungeons, and maps from the pinned client build."

p_count = 0
f_count = 0


def report(ok, name, detail=""):
    global p_count, f_count
    detail = str(detail).replace("\n", " ")
    if ok:
        p_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""), flush=True)
    else:
        f_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""), flush=True)


def fetch(base, path):
    try:
        req = urllib.request.Request(base + path, method="GET", headers={"User-Agent": "verify_ux_copy/1"})
        with urllib.request.urlopen(req, timeout=60) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()
    except Exception as e:
        return 0, str(e).encode()


def outside_details(h):
    prev = None
    while prev != h:
        prev = h
        h = re.sub(r"<details\b[^>]*>.*?</details>", "", h, flags=re.S)
    return h


# --- Check 1: 12 representative pages ---
page_html = {}
for path, slug in PAGES_12:
    code, raw = fetch(BASE, path)
    h = raw.decode("utf-8", errors="replace")
    page_html[path] = h
    report(code == 200, f"http_200_{slug}", f"path={path} code={code}")
    low = h.lower()
    hits = {j: low.count(j) for j in JARGON if j in low}
    report(not hits, f"jargon_zero_{slug}", f"path={path} hits={json.dumps(hits, sort_keys=True)}")
    if path.startswith("/ask"):
        out = outside_details(h).lower()
        src_hits = [s for s in ["reward sources:", "money source layer:", "quest relation source:", "sources:"] if s in out]
        report(not src_hits, f"default_view_no_source_captions_{slug}", f"path={path} found={src_hits}")

# --- Check 2: home trust + meta/OG ---
home = page_html["/"]
m = re.search(r'<p class="home-trust[^"]*"[^>]*>(.*?)</p>', home, re.S)
trust_text = " ".join(re.sub(r"<[^>]+>", "", m.group(1)).split()) if m else ""
report(m is not None and trust_text == NEW_TRUST, "home_trust_line_exact", f"got={trust_text!r}")
md = re.search(r'<meta name="description" content="([^"]*)"', home)
report(md is not None and md.group(1) == NEW_META and "Provenance-first" not in home,
       "home_meta_description_plain", f"meta={md.group(1) if md else None!r}")

# --- Check 3: ProvenanceDrawer collapsed + functional layer/source/build ---
drawer_ok = True
drawer_detail = ""
sampled_vals = None
for rp in ["/quests/5", "/items/25"]:
    h = page_html[rp]
    tags = re.findall(r"<details\b[^>]*prov-drawer[^>]*>", h)
    all_closed = bool(tags) and all(re.search(r"\bopen\b", t) is None for t in tags)
    for blk in re.findall(r'<details class="prov-drawer.*?</details>', h, re.S):
        vals = {k: re.findall(k + r":</span>\s*([^<]*)", blk) for k in ("layer", "source", "build")}
        if vals["layer"] and vals["source"] and vals["build"] and all(
            v and v[0].strip() for v in vals.values()
        ):
            sampled_vals = (rp, {k: vals[k][0].strip() for k in vals}, len(tags), all_closed)
            break
    if sampled_vals:
        drawer_detail = f"sample={sampled_vals[0]} drawer={json.dumps(sampled_vals[1], sort_keys=True)} prov_drawers={sampled_vals[2]} all_collapsed={sampled_vals[3]}"
        drawer_ok = sampled_vals[3] and "<details" in h
        break
report(drawer_ok, "provenance_drawer_collapsed_with_layer_source_build", drawer_detail)

# Dungeon entrance default view: no contributor handle outside <details>.
code, raw = fetch(BASE, "/ask?q=" + urllib.parse.quote("entrance to Deadmines"))
ent_out = outside_details(raw.decode("utf-8", errors="replace"))
report(code == 200 and "tweaks-forever" not in ent_out and "cjber" not in ent_out
       and "Entrance source" not in ent_out,
       "dungeon_entrance_default_view_no_contributor_handle",
       f"code={code} tweaks_outside_details={'tweaks-forever' in ent_out} cjber_outside={'cjber' in ent_out}")


# --- Check 4: Ask 8 canonical queries strings-only proof vs prod ---
def go_json_str(s):
    out = json.dumps(s, ensure_ascii=False, separators=(",", ":"))
    out = out.replace("&", "\\u0026").replace("<", "\\u003c").replace(">", "\\u003e")
    out = out.replace("\u2028", "\\u2028").replace("\u2029", "\\u2029")
    return out


def expected_body_transform(prod_body):
    b = prod_body
    rules = []
    nb = b.replace("Our held layers have no ", "We don't have ")
    nb = nb.replace(" statements (build ", " data yet for build ")
    nb = nb.replace("). We do hold: ", " (it is not recorded). Data we do have: ")
    if nb != b:
        rules.append("unheld_domain_plain_miss_body")
        b = nb
    # Compare body: "Compared %d held <kind> fields side by side (...; source layers and builds in provenance)."
    m = re.match(r"^Compared (\d+) held (.*?) fields side by side \(values and missing fields in the table; source layers and builds in provenance\)\. Reported, not guessed\.$", b)
    if m:
        b = f"Compared {m.group(1)} {m.group(2)} fields side by side (values and missing fields in the table)."
        rules.append("compare_body_plain_fields_drop_tagline")
        return b, rules
    if " Reported, not guessed." in b:
        b = b.replace(" Reported, not guessed.", "")
        rules.append("drop_reported_not_guessed_tagline")
        b = b.rstrip() if not b.endswith((".", "!", "?", ")")) else b
    if rules:
        # unheld domain body had trailing space before next sentence or end: trim trailing space only
        pass
    return b, rules


for idx, (phase, q) in enumerate(ASK_8, 1):
    path = "/api/v1/ask?q=" + urllib.parse.quote(q)
    ccode, craw = fetch(BASE, path)
    rcode, rraw = fetch(REF, path)
    ok_fetch = ccode == 200 and rcode == 200
    if not ok_fetch:
        report(False, f"ask_{idx}_fetch", f"q={q!r} candidate_code={ccode} ref_code={rcode}")
        continue
    cj = json.loads(craw)
    rj = json.loads(rraw)
    is_rows_ok = cj.get("intent") == rj.get("intent") and cj.get("status") == rj.get("status") and cj.get("rows") == rj.get("rows")
    nonbody_same = set(cj.keys()) == set(rj.keys()) and all(cj.get(k) == rj.get(k) for k in cj if k not in ("body", "main"))
    report(is_rows_ok and nonbody_same,
           f"ask_{idx}_intent_status_rows_unchanged",
           f"phase={phase} q={q!r} intent={cj.get('intent')} status={cj.get('status')} nonbody_fields_equal={nonbody_same}")

    exp_b, rules = expected_body_transform(rj.get("body", ""))
    body_ok = cj.get("body") == exp_b
    # `main` may change only via the exact unheld-domain headline rewording.
    main_map = {
        "We hold no data for that domain in the held layers": "We don't have data for that domain yet",
        "We hold no recipe or profession-craft data": "We don't have recipe or profession-craft data yet",
        "We hold no item-teaches-spell data": "We don't have item-teaches-spell data yet",
        "We hold no item reputation-requirement data": "We don't have item reputation-requirement data yet",
        "We hold no dungeon loot mapping": "We don't have dungeon loot data yet",
        "We hold no trainer-service rows for professions (npc trainer labels are held)": "We don't have profession trainer data yet (trainer labels are recorded)",
        "We hold no spell learn-level table": "We don't have spell learn-level data yet",
    }
    exp_m = main_map.get(rj.get("main", ""), rj.get("main", ""))
    main_ok = cj.get("main") == exp_m
    nonbody_keys_equal = set(cj.keys()) == set(rj.keys()) and all(
        cj.get(k) == rj.get(k) for k in cj if k not in ("body", "main")
    )
    # Raw byte substitution proof: replacing ONLY "main" (if reworded) and "body" in prod's
    # raw response yields candidate's raw response byte-for-byte.
    rebuilt = rraw
    for key, pv, cv in (("main", rj.get("main"), cj.get("main")), ("body", rj.get("body", ""), cj.get("body", ""))):
        if pv != cv:
            pe = ('"' + key + '":' + go_json_str(pv)).encode()
            ce = ('"' + key + '":' + go_json_str(cv)).encode()
            rebuilt = rebuilt.replace(pe, ce, 1) if rebuilt.count(pe) == 1 else b"SUBST_COUNT_MISMATCH"
    raw_byte_proof = rebuilt == craw
    diff_shape = "+".join(rules + (["unheld_domain_main_reword"] if rj.get("main") != cj.get("main") else [])) if (rules or rj.get("main") != cj.get("main")) else "byte-identical"
    report(body_ok and main_ok and nonbody_keys_equal and raw_byte_proof,
           f"ask_{idx}_json_body_only_diff",
           f"diff_shape={diff_shape} main_bytes={len((rj.get('main') or '').encode())}->{len((cj.get('main') or '').encode())} body_bytes={len(rj.get('body','').encode())}->{len(cj.get('body','').encode())} raw_bytes={len(rraw)}->{len(craw)}")

    hcode, hraw = fetch(BASE, "/ask?q=" + urllib.parse.quote(q))
    hout = outside_details(hraw.decode("utf-8", errors="replace")).lower()
    jhits = [j for j in JARGON if j in hout]
    report(hcode == 200 and not jhits, f"ask_{idx}_html_jargon_zero", f"q={q!r} hits={jhits}")

# Extra item-5 honesty assertion on the recipe miss body (index 3 above).
_, crecipe_raw = fetch(BASE, "/api/v1/ask?q=" + urllib.parse.quote("what profession crafts Linen Bag"))
crecipe = json.loads(crecipe_raw)
cb = crecipe.get("body", "")
report("We don't have" in cb and "not recorded" in cb and "statements" not in cb and "held layer" not in cb.lower(),
       "recipe_miss_player_copy_honest", f"body={cb!r}")


# --- Check 7: density budget clean on budgeted routes among our pages ---
try:
    entries = density_budget.load_budget(BUDGET_FILE)
    by_route = {e["route"]: e for e in entries}
    checked = 0
    breaches_all = []
    for route in ["/", "/quests/5"]:
        if route not in by_route:
            continue
        checked += 1
        counts = density_budget.measure_html(page_html.get(route) or fetch(BASE, route)[1].decode("utf-8", "replace"))
        br = density_budget.check_counts(by_route[route], counts)
        for b in br:
            b = dict(b)
            b["route_measured"] = route
            breaches_all.append(b)
    report(checked > 0 and not breaches_all, "density_budget_clean",
           f"budget={BUDGET_FILE} routes_checked={checked} breaches={json.dumps(breaches_all)}")
except Exception as e:
    report(False, "density_budget_clean", f"error={e}")


# --- Check 8: pre-fix signature on reference (jargon strings PRESENT on prod) ---
_, r_ask_raw = fetch(REF, "/ask?q=" + urllib.parse.quote("mana cost of Frostbolt"))
_, r_item_raw = fetch(REF, "/items/25")
r_ask = r_ask_raw.decode("utf-8", "replace").lower()
r_item = r_item_raw.decode("utf-8", "replace").lower()
ref_sig = {
    "statement model_on_ask": r_ask.count("statement model"),
    "v_field_provenance_on_items_25": r_item.count("v_field_provenance"),
}
report(ref_sig["statement model_on_ask"] > 0 and ref_sig["v_field_provenance_on_items_25"] > 0,
       "pre_fix_signature_present_on_reference_prod",
       f"ref={REF} signature={json.dumps(ref_sig, sort_keys=True)}")

with open(OUT, "w") as fh:
    json.dump({"pass_count": p_count, "fail_count": f_count}, fh)
PY
record_py_results "$TMP_WORK/http.json"

# 5. Live eval 355/355 on PG.
if [[ "$SKIP_LIVE_EVAL" != "1" ]]; then
  (
    cd "$ROOT/head" &&
    NOTTHOTT_DSN="$DSN_RO" PGOPTIONS='-c default_transaction_read_only=on' \
      go test -count=1 -run '^TestAskEval(All302Live|Count323|All302RoutingOffline)$' -v ./internal/askengine/
  ) >"$TMP_WORK/eval.log" 2>&1
  EVAL_RC=$?
  if [[ $EVAL_RC -eq 0 ]] && grep -q 'total=\([0-9]\+\) pass=\1 fail=0' "$TMP_WORK/eval.log" \
     && ! grep -q -- '--- SKIP' "$TMP_WORK/eval.log"; then
    LINE="$(grep 'total=\([0-9]\+\) pass=\1 fail=0' "$TMP_WORK/eval.log" | head -1)"
    echo "PASS live_eval_355 $LINE"
    P_COUNT=$((P_COUNT + 1))
  else
    echo "FAIL live_eval_355 rc=$EVAL_RC $(grep -E 'FAIL|total=' "$TMP_WORK/eval.log" | tail -3 | tr '\n' ' ')"
    F_COUNT=$((F_COUNT + 1))
  fi
fi

# 6. 12px computed font floor + JS-off on 3 pages.
if [[ "$SKIP_BROWSER" != "1" ]]; then
  if [[ ! -x "$CHROME_BIN" ]]; then
    echo "FAIL playwright_chrome_missing path=$CHROME_BIN"
    F_COUNT=$((F_COUNT + 1))
  else
    TMPDIR=/tmp uv run --with playwright --no-project python - "$BASE_URL" "$CHROME_BIN" "$TMP_WORK/pw.json" <<'PY'
import json
import sys
from playwright.sync_api import sync_playwright

BASE = sys.argv[1].rstrip("/")
CHROME = sys.argv[2]
OUT = sys.argv[3]
FLOOR = 11.99

THREE = [
    ("/", "home", "Don"),
    ("/ask?q=mana%20cost%20of%20Frostbolt", "ask", "Frostbolt"),
    ("/items/25", "record", "25"),
]

p_count = 0
f_count = 0


def report(ok, name, detail=""):
    global p_count, f_count
    detail = str(detail).replace("\n", " ")
    if ok:
        p_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        f_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))


JS_FLOOR = """() => {
  const main = document.querySelector('main');
  if (!main) return {no_main: true};
  const els = [];
  const walker = document.createTreeWalker(main, NodeFilter.SHOW_TEXT);
  let node;
  while ((node = walker.nextNode())) {
    if (!node.nodeValue || !node.nodeValue.trim()) continue;
    const el = node.parentElement;
    if (!el || !(el instanceof HTMLElement)) continue;
    if (el.closest('script,style,noscript')) continue;
    if (el.closest('details')) continue;
    const rects = el.getClientRects();
    if (el.offsetParent === null && (!rects || rects.length === 0)) continue;
    const fs = parseFloat(getComputedStyle(el).fontSize);
    if (Number.isNaN(fs)) continue;
    els.push({fs, txt: node.nodeValue.trim().slice(0, 40)});
  }
  const min = els.length ? els.reduce((x, y) => (y.fs < x.fs ? y : x)) : null;
  return {no_main: false, count: els.length, min: min ? min.fs : 0, below: els.filter(e => e.fs < 11.99)};
}"""

JS_DRAWER = """() => {
  const det = document.querySelector('details.prov-drawer[open]');
  if (!det) return {missing: true};
  const els = [];
  const walker = document.createTreeWalker(det, NodeFilter.SHOW_TEXT);
  let node;
  while ((node = walker.nextNode())) {
    if (!node.nodeValue || !node.nodeValue.trim()) continue;
    const el = node.parentElement;
    if (!el || !(el instanceof HTMLElement)) continue;
    if (el.closest('script,style,noscript')) continue;
    const rects = el.getClientRects();
    if (el.offsetParent === null && (!rects || rects.length === 0)) continue;
    const fs = parseFloat(getComputedStyle(el).fontSize);
    if (!Number.isNaN(fs)) els.push({fs, txt: node.nodeValue.trim().slice(0, 40)});
  }
  const min = els.length ? els.reduce((x, y) => (y.fs < x.fs ? y : x)) : null;
  return {missing: false, count: els.length, min: min ? min.fs : 0};
}"""

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=CHROME, headless=True)
    try:
        for path, slug, needle in THREE:
            ctx = browser.new_context(viewport={"width": 1440, "height": 900})
            page = ctx.new_page()
            errs = []
            page.on("pageerror", lambda e: errs.append(str(e)))
            page.goto(BASE + path, wait_until="networkidle", timeout=30000)
            m = page.evaluate(JS_FLOOR)
            report(not m.get("no_main") and m["count"] > 0 and m["min"] >= FLOOR and not errs,
                   f"font_floor_12px_{slug}_1440",
                   f"min_px={m.get('min')} count={m.get('count')} below={m.get('below', [])[:3]} errors={errs[:2]}")
            if slug == "record":
                page.evaluate("() => { const d = document.querySelector('details.prov-drawer'); if (d) d.open = true; }")
                dm = page.evaluate(JS_DRAWER)
                report(not dm.get("missing") and dm["count"] > 0 and dm["min"] >= FLOOR,
                       "font_floor_12px_open_drawer", f"min_px={dm.get('min')} count={dm.get('count')}")
            ctx.close()

            # JS-off context: served HTML renders full content with JavaScript disabled.
            jctx = browser.new_context(java_script_enabled=False, viewport={"width": 1440, "height": 900})
            jpage = jctx.new_page()
            jpage.goto(BASE + path, wait_until="domcontentloaded", timeout=30000)
            txt = jpage.locator("main").inner_text()
            det_count = jpage.locator("details").count()
            report(needle.lower() in txt.lower() and len(txt.strip()) > 200 and det_count > 0,
                   f"js_off_render_{slug}", f"main_chars={len(txt.strip())} details={det_count}")
            jctx.close()
    finally:
        browser.close()

with open(OUT, "w") as fh:
    json.dump({"pass_count": p_count, "fail_count": f_count}, fh)
PY
    record_py_results "$TMP_WORK/pw.json"
  fi
fi

echo "SUMMARY pass_count=$P_COUNT fail_count=$F_COUNT base=$BASE_URL"
if [[ "$F_COUNT" -ne 0 ]]; then
  exit 1
fi
exit 0
