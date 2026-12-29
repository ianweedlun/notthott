#!/usr/bin/env bash
# verify_talent_depth.sh — Verify Talent Order + Highest Trainable Ranks on /talents/{class}.
#
# Env:
#   PORT          loopback preview port (default 19190; accepts ANY integer
#                 1024..65535 except 8123; refuses <1024, 8123, non-integers, and
#                 an occupied port when self-starting a preview).
#   DSN           PostgreSQL DSN (default prod oracle_v3_f1_a083a63d as user
#                 notthott over /var/run/postgresql). Always forced read-only
#                 via PGOPTIONS and DSN options='-c default_transaction_read_only=on'.
#   EXTERNAL_BASE optional read-only GET-only mode against an already-running
#                 server URL (no build, no preview spawn, no non-GET HTTP calls).
#   CHROME_BIN    Chromium binary for Playwright (default chromium-1260 path).
#   ICONS_DIR     icon sidecar dir (default /home/ian/notthott-icons).
#   TALENT_BG_DIR tree background sidecar dir (default
#                 /home/ian/notthott-artifacts/talent-tree-bg-71542).
#   IMPECCABLE    detector launcher (default shared Hermes skill).
#   IMP_CDP_PORT  private Chromium DevTools port (default adjacent to PORT).
#
# Highest Trainable Ranks SQL definition (reproducible read-only oracle):
#   Qualifying class trainer_service rows are those where an element e of
#   public.v_field_provenance (kind='trainer_service', property='trainers')
#   has e->>'npc_id' matching an NPC with public.v_field_provenance
#   (kind='npc', property='subname', value_json #>> '{}' = '<ClassName> Trainer').
#   Per distinct spell_id (ts.entity_id), the highest row is ordered by:
#     COALESCE((e->>'level')::int, 0) DESC,
#     (COALESCE(e->>'rank_text', '') <> '') DESC,
#     COALESCE(e->>'rank_text', '') DESC,
#     COALESCE((e->>'npc_id')::bigint, 0) ASC.
#   Rendered row count on /talents/{class} MUST equal COUNT(DISTINCT spell_id).
#
# Prints PASS/FAIL lines then SUMMARY pass_count=N fail_count=M; exits 0 iff
# fail_count == 0. Trap kills ONLY the preview PID started by this script.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19190}"
DSN="${DSN:-dbname=oracle_v3_f1_a083a63d user=notthott host=/var/run/postgresql}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
CHROME_BIN="${CHROME_BIN:-/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
TALENT_BG_DIR="${TALENT_BG_DIR:-/home/ian/notthott-artifacts/talent-tree-bg-71542}"
IMPECCABLE="${IMPECCABLE:-$HOME/.hermes/skills/creative/impeccable/scripts/impeccable}"
BUDGET_JSON="${BUDGET_JSON:-/home/ian/notthott-serve/deploy/toolkit/density-budget.json}"
if [[ ! -f "$BUDGET_JSON" ]]; then
  BUDGET_JSON="$ROOT/toolkit/density-budget.json"
fi

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

# Universal port gate: integer >=1024 (<=65535), never 8123.
if ! [[ "$PORT" =~ ^[0-9]+$ ]]; then
  echo "FAIL refused_port port=$PORT reason=not_integer"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi
PORT_NUM=$((10#$PORT))
if [ "$PORT_NUM" -lt 1024 ] || [ "$PORT_NUM" -gt 65535 ] || [ "$PORT_NUM" -eq 8123 ]; then
  echo "FAIL refused_port port=$PORT reason=privileged_or_forbidden (allowed 1024..65535 except 8123)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

mkdir -p "${XDG_CACHE_HOME:-$HOME/.cache}"
TMP_WORK="$(mktemp -d "${XDG_CACHE_HOME:-$HOME/.cache}/verify-talent-depth.XXXXXX")"
mkdir -p "$TMP_WORK/gotmp"
export GOTMPDIR="$TMP_WORK/gotmp"
SERVER_PID=""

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

P_COUNT=0
F_COUNT=0
report() {
  if [ "$1" = "0" ]; then
    P_COUNT=$((P_COUNT + 1))
    echo "PASS $2${3:+ $3}"
  else
    F_COUNT=$((F_COUNT + 1))
    echo "FAIL $2${3:+ $3}"
  fi
}

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Using EXTERNAL_BASE=$BASE_URL (read-only GET-only mode; no preview started)"
else
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  BASE_URL="http://127.0.0.1:${PORT}"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_TALENT_BG_DIR="$TALENT_BG_DIR" \
    "$TMP_WORK/notthott" serve --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" --icons-dir "$ICONS_DIR" \
    >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/talents" 2>/dev/null || true)"
    if [[ "$CODE" == "200" ]]; then READY=1; break; fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      echo "FAIL server_exited_early"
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

# ---- SQL oracle dump (all 9 classes: count + top-3 spot-check rows) ----
SQL_ORACLE="$TMP_WORK/sql_oracle.json"
psql "$DSN_RO" -X -At -c "
WITH classes(class_name) AS MATERIALIZED (
  SELECT DISTINCT (value_json #>> '{}')
    FROM public.v_field_provenance
   WHERE kind='talent_tab' AND property='class_name'
),
trainer_npcs AS MATERIALIZED (
  SELECT entity_id, (value_json #>> '{}') AS subname
    FROM public.v_field_provenance
   WHERE kind = 'npc' AND property = 'subname'
),
ts_rows AS MATERIALIZED (
  SELECT entity_id AS spell_id, value_json::jsonb AS trainers_json
    FROM public.v_field_provenance
   WHERE kind = 'trainer_service' AND property = 'trainers'
),
expanded AS (
  SELECT c.class_name,
         ts.spell_id,
         COALESCE((e->>'level')::int, 0) AS train_level,
         COALESCE(e->>'rank_text', '') AS rank_text,
         COALESCE((e->>'npc_id')::bigint, 0) AS npc_id
    FROM classes c
    JOIN trainer_npcs tn ON tn.subname = c.class_name || ' Trainer'
    CROSS JOIN ts_rows ts
    CROSS JOIN LATERAL jsonb_array_elements(ts.trainers_json) e
   WHERE (e->>'npc_id') = tn.entity_id
),
ranked AS (
  SELECT class_name, spell_id, train_level, rank_text,
         ROW_NUMBER() OVER (
           PARTITION BY class_name, spell_id
           ORDER BY train_level DESC, (rank_text <> '') DESC, rank_text DESC, npc_id ASC
         ) AS rn
    FROM expanded
),
spell_names AS MATERIALIZED (
  SELECT entity_id, (value_json #>> '{}') AS name
    FROM public.v_field_provenance
   WHERE kind = 'spell' AND property = 'name'
     AND entity_id IN (SELECT spell_id FROM ranked WHERE rn = 1)
),
per_class AS (
  SELECT c.class_name,
         COALESCE(
           jsonb_agg(
             jsonb_build_object(
               'spell_id', r.spell_id,
               'level', r.train_level,
               'rank_text', r.rank_text
             )
             ORDER BY r.train_level DESC, LOWER(COALESCE(sp.name, '')) ASC, r.spell_id ASC
           ) FILTER (WHERE r.spell_id IS NOT NULL),
           '[]'::jsonb
         ) AS rows
    FROM classes c
    LEFT JOIN ranked r ON r.class_name = c.class_name AND r.rn = 1
    LEFT JOIN spell_names sp ON sp.entity_id = r.spell_id
   GROUP BY c.class_name
)
SELECT jsonb_object_agg(LOWER(class_name), rows)::text FROM per_class;
" > "$SQL_ORACLE" 2>/dev/null || true

# ---- SSR checks: Talent Order (3 classes + illegal #401) + Trainable Ranks (all 9 classes + SQL spot-check + link 200s) ----
SSR_RES="$TMP_WORK/ssr_res.json"
BASE_URL="$BASE_URL" SQL_ORACLE="$SQL_ORACLE" SSR_RES="$SSR_RES" python3 - <<'PY'
import json, os, urllib.request
from html.parser import HTMLParser

base = os.environ["BASE_URL"]
oracle = json.load(open(os.environ["SQL_ORACLE"]))

class DepthParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.class_slugs = []
        self.has_order_panel = False
        self.has_ranks_panel = False
        self.has_notice = False
        self.order_steps = []
        self.trainable_rows = []
        self.in_depth = 0
        self.depth_spell_links = []

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "a" and a.get("data-class-calc"):
            self.class_slugs.append(a["data-class-calc"])
        if a.get("data-talent-depth"):
            self.in_depth += 1
        elif self.in_depth > 0:
            self.in_depth += 1
        if a.get("data-talent-order") == "v1":
            self.has_order_panel = True
        if a.get("data-trainable-ranks") == "v1":
            self.has_ranks_panel = True
        if "data-planner-notice" in a:
            self.has_notice = True
        if tag == "li" and a.get("data-order-step"):
            self.order_steps.append({
                "step": int(a["data-order-step"]),
                "level": int(a["data-order-level"]),
                "talent_id": a.get("data-talent-id", ""),
            })
        if tag == "li" and a.get("data-trainable-spell-id"):
            self.trainable_rows.append({
                "spell_id": a["data-trainable-spell-id"],
                "level": int(a.get("data-train-level", "0")),
                "rank_text": a.get("data-rank-text", ""),
            })
        if self.in_depth > 0 and tag == "a" and (a.get("href") or "").startswith("/spells/"):
            self.depth_spell_links.append(a["href"])

    def handle_endtag(self, tag):
        if self.in_depth > 0:
            self.in_depth -= 1

def fetch(path):
    with urllib.request.urlopen(base + path, timeout=20) as r:
        code = r.status
        body = r.read().decode("utf-8")
    p = DepthParser()
    p.feed(body)
    return code, p, body

checks = []

# Discover all 9 class slugs from /talents.
code, bp, _ = fetch("/talents")
slugs = sorted(set(bp.class_slugs))
checks.append(("discover_9_class_slugs", code == 200 and len(slugs) == 9, f"count={len(slugs)} slugs={','.join(slugs)}"))

# (a) Talent Order on 3 classes + prereq-illegal guard.
# Seeds use TraitNode IDs (OD-1): the legacy Talent.ID values (761/762/921/763,
# 74/76/75, 124/127/126) do not exist in the rebuilt talent kind, whose
# entities are the pinned client's TraitNode rows (104724..113636; live oracle
# v2026.12.12 / oracle_v3_f1_a083a63d, reprohash
# a083a63d778168e37b79a990f0ae3c87d85574b97755efa3577f92db45cb69b9).
# Each seed keeps its point total and tier-1/no-prereq shape: druid 8, mage 7,
# warrior 7. The planner unlocks a talent after 5 points per lower tier row in
# the same tab (DB tier 2 needs 5 tier-1 points, tier 3 needs 10), so the
# 7-8 point seeds stay in tier 1 to keep the whole order legal; a tier-2 pick
# would need its own 5-point tier-1 base. Anything illegal is dropped with a
# notice (see the illegal-prereq probe below).
seeded = [
    ("druid", "104923:2,104924:2,104938:2,104939:2", 8),
    ("mage", "105815:2,105813:3,105802:2", 7),
    ("warrior", "105958:2,105957:3,105956:2", 7),
]
sampled_links = []
for slug, build, want_pts in seeded:
    c, p, _ = fetch(f"/talents/{slug}?b={build}")
    levels = [s["level"] for s in p.order_steps]
    want_levels = [10 + i for i in range(want_pts)]
    ok = (c == 200 and p.has_order_panel and len(p.order_steps) == want_pts and levels == want_levels)
    checks.append((f"talent_order_{slug}", ok, f"status={c} rows={len(p.order_steps)}/{want_pts} levels={levels}"))
    sampled_links.extend(p.depth_spell_links[:3])

c_bad, p_bad, _ = fetch("/talents/druid?b=104921:1")
checks.append((
    "talent_order_illegal_prereq_rejected",
    c_bad == 200 and p_bad.has_notice and len(p_bad.order_steps) == 0,
    f"status={c_bad} notice={p_bad.has_notice} rows={len(p_bad.order_steps)}"
))

# (b) Highest Trainable Ranks on all 9 /talents/{class} pages vs SQL oracle.
all_counts_ok = True
count_details = []
spot_ok = True
spot_details = []
for slug in slugs:
    c, p, _ = fetch(f"/talents/{slug}")
    want_rows = oracle.get(slug, [])
    if c != 200 or not p.has_ranks_panel or len(p.trainable_rows) != len(want_rows):
        all_counts_ok = False
    count_details.append(f"{slug}={len(p.trainable_rows)}/{len(want_rows)}")
    # Spot-check up to 3 rows per class against SQL max-level row.
    by_sid = {r["spell_id"]: r for r in p.trainable_rows}
    for exp in want_rows[:3]:
        got = by_sid.get(exp["spell_id"])
        if not got or got["level"] != exp["level"] or got["rank_text"] != exp["rank_text"]:
            spot_ok = False
            spot_details.append(f"{slug}:{exp['spell_id']} got={got} want={exp}")
    if want_rows:
        sampled_links.extend(p.depth_spell_links[:3])

checks.append(("trainable_ranks_sql_count_parity_9_classes", all_counts_ok, " ".join(count_details)))
checks.append(("trainable_ranks_sql_spotcheck_level_and_rank", spot_ok, "all matched" if spot_ok else "; ".join(spot_details[:5])))

# Sample >=10 emitted /spells/{id} links across classes -> all GET 200.
uniq_links = []
seen = set()
for href in sampled_links:
    if href not in seen:
        seen.add(href)
        uniq_links.append(href)
link_sample = uniq_links[:15]
bad_links = []
for href in link_sample:
    try:
        with urllib.request.urlopen(base + href, timeout=15) as r:
            if r.status != 200:
                bad_links.append(f"{href}:{r.status}")
    except Exception as e:
        bad_links.append(f"{href}:{e}")
checks.append(("sampled_spell_links_200", len(link_sample) >= 10 and len(bad_links) == 0, f"checked={len(link_sample)} bad={len(bad_links)}"))

with open(os.environ["SSR_RES"], "w") as f:
    json.dump(checks, f)
PY

if [[ -s "$SSR_RES" ]]; then
  while IFS=$'\t' read -r name ok detail; do
    if [[ "$ok" == "True" ]]; then
      report 0 "$name" "($detail)"
    else
      report 1 "$name" "($detail)"
    fi
  done < <(python3 -c "
import json
for name, ok, detail in json.load(open('$SSR_RES')):
    print(f'{name}\t{ok}\t{detail}')
")
else
  report 1 ssr_probe "(no output produced)"
fi

# ---- (c) JS-off Playwright: DOM presence + 12px font floor + 0 overflow at 1440x900 & 390x844 ----
PW_RES="$TMP_WORK/pw_res.json"
if /usr/bin/python3 -c 'import playwright' 2>/dev/null; then
  PW_RUNNER=(/usr/bin/python3 -)
elif command -v uv >/dev/null 2>&1; then
  PW_RUNNER=(uv run --with playwright python -)
else
  PW_RUNNER=()
fi

if [[ ${#PW_RUNNER[@]} -gt 0 ]]; then
  mkdir -p "$TMP_WORK/chrome-tmp"
  BASE_URL="$BASE_URL" CHROME_BIN="$CHROME_BIN" PW_RES="$PW_RES" TMPDIR="$TMP_WORK/chrome-tmp" "${PW_RUNNER[@]}" <<'PY'
import json, os
from playwright.sync_api import sync_playwright

base = os.environ["BASE_URL"]
chrome = os.environ["CHROME_BIN"]
checks = []

FONT_AND_OVERFLOW_JS = """() => {
  const overflow = document.documentElement.scrollWidth > document.documentElement.clientWidth;
  const sub12 = [];
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  let node;
  while ((node = walker.nextNode())) {
    if (!node.nodeValue || !node.nodeValue.trim()) continue;
    const el = node.parentElement;
    if (!el) continue;
    if (el.closest('details:not([open]) > :not(summary)')) continue;
    const cs = getComputedStyle(el);
    if (cs.display === 'none' || cs.visibility === 'hidden' || cs.opacity === '0') continue;
    const rect = el.getBoundingClientRect();
    if (rect.width <= 1 && rect.height <= 1) continue;
    const fs = parseFloat(cs.fontSize || '16');
    if (fs < 11.95) {
      sub12.append ? null : sub12.push({tag: el.tagName, cls: el.className, fs: fs, txt: node.nodeValue.trim().slice(0, 30)});
    }
  }
  return {
    overflow,
    scrollWidth: document.documentElement.scrollWidth,
    clientWidth: document.documentElement.clientWidth,
    sub12Count: sub12.length,
    sub12Sample: sub12.slice(0, 5),
    orderRows: document.querySelectorAll('[data-talent-order="v1"] li[data-order-step]').length,
    rankRows: document.querySelectorAll('[data-trainable-ranks="v1"] li[data-trainable-spell-id]').length,
    rankEmpty: document.querySelectorAll('[data-trainable-ranks-empty]').length,
  };
}"""

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=chrome, headless=True)
    for vp_name, vp in [("1440x900", {"width": 1440, "height": 900}), ("390x844", {"width": 390, "height": 844})]:
        ctx = browser.new_context(viewport=vp, java_script_enabled=False)
        page = ctx.new_page()
        page.goto(base + "/talents/druid?b=104923:2,104924:2,104938:2,104939:2", wait_until="domcontentloaded", timeout=20000)
        d = page.evaluate(FONT_AND_OVERFLOW_JS)
        ok_d = (d["orderRows"] == 8 and d["rankEmpty"] == 1 and not d["overflow"] and d["sub12Count"] == 0)
        checks.append((f"jsoff_druid_{vp_name}", ok_d, f"order={d['orderRows']} empty={d['rankEmpty']} overflow={d['overflow']}({d['scrollWidth']}/{d['clientWidth']}) sub12={d['sub12Count']}"))

        page.goto(base + "/talents/mage?b=105815:2,105813:3,105802:2", wait_until="domcontentloaded", timeout=20000)
        m = page.evaluate(FONT_AND_OVERFLOW_JS)
        ok_m = (m["orderRows"] == 7 and m["rankRows"] > 0 and not m["overflow"] and m["sub12Count"] == 0)
        checks.append((f"jsoff_mage_{vp_name}", ok_m, f"order={m['orderRows']} ranks={m['rankRows']} overflow={m['overflow']}({m['scrollWidth']}/{m['clientWidth']}) sub12={m['sub12Count']}"))
        ctx.close()
    browser.close()

with open(os.environ["PW_RES"], "w") as f:
    json.dump(checks, f)
PY
  if [[ -s "$PW_RES" ]]; then
    while IFS=$'\t' read -r name ok detail; do
      if [[ "$ok" == "True" ]]; then
        report 0 "$name" "($detail)"
      else
        report 1 "$name" "($detail)"
      fi
    done < <(python3 -c "
import json
for name, ok, detail in json.load(open('$PW_RES')):
    print(f'{name}\t{ok}\t{detail}')
")
  else
    report 1 playwright_jsoff "(no output produced)"
  fi
else
  report 1 playwright_jsoff "(no playwright python runner available)"
fi

# ---- (d) Density measure_html on /talents/druid?b=104923:2,104924:2,104938:2,104939:2 ----
DENS_OUT="$(BASE_URL="$BASE_URL" ROOT="$ROOT" BUDGET_JSON="$BUDGET_JSON" python3 - <<'PY'
import json, os, sys, urllib.request
sys.path.insert(0, os.path.join(os.environ["ROOT"], "toolkit", "scripts"))
import density_budget as db

url = os.environ["BASE_URL"] + "/talents/druid?b=104923:2,104924:2,104938:2,104939:2"
with urllib.request.urlopen(url, timeout=20) as r:
    html = r.read().decode("utf-8")
m = db.measure_html(html)
budget = json.load(open(os.environ["BUDGET_JSON"]))
row = None
for r in budget.get("routes", []):
    if r.get("route") in ("/talents/{class}", "/talents/druid"):
        row = r
        break
ok = True
cap = "none_in_budget"
if row and row.get("max_reading") is not None:
    cap = str(row["max_reading"])
    ok = m["reading"] <= row["max_reading"]
print(f"{ok}\treading={m['reading']} hidden={m['hidden_in_closed_details']} dom={m['dom']} closed_details={m['closed_details']} cap={cap}")
PY
)"
DENS_OK="$(printf '%s' "$DENS_OUT" | cut -f1)"
DENS_DETAIL="$(printf '%s' "$DENS_OUT" | cut -f2-)"
if [[ "$DENS_OK" == "True" ]]; then
  report 0 density_druid_seeded "($DENS_DETAIL)"
else
  report 1 density_druid_seeded "($DENS_DETAIL)"
fi

# ---- (e) Impeccable on both populated Talent Order builds at both sizes ----
# Attach to Playwright's Chromium rather than the detector's system-browser
# launcher, which can fail to create its profile on this host.
if [[ ${#PW_RUNNER[@]} -gt 0 ]] && command -v "$IMPECCABLE" >/dev/null; then
  IMP_CDP_PORT="${IMP_CDP_PORT:-$((PORT_NUM == 65535 || PORT_NUM == 8122 || PORT_NUM % 10 == 9 ? PORT_NUM - 1 : PORT_NUM + 1))}"
  IMP_OUT="$TMP_WORK/imp-results.tsv"
  BASE_URL="$BASE_URL" CHROME_BIN="$CHROME_BIN" IMPECCABLE="$IMPECCABLE" \
    IMP_CDP_PORT="$IMP_CDP_PORT" PORT_NUM="$PORT_NUM" TMPDIR="$TMP_WORK/chrome-tmp" \
    "${PW_RUNNER[@]}" >"$IMP_OUT" <<'PY'
import json, os, socket, subprocess, sys
from playwright.sync_api import sync_playwright

port = int(os.environ["IMP_CDP_PORT"])
if not 1024 <= port <= 65535 or port in (8123, int(os.environ["PORT_NUM"])):
    raise SystemExit("Invalid private Chromium DevTools port")
with socket.socket() as sock:
    if sock.connect_ex(("127.0.0.1", port)) == 0:
        raise SystemExit(f"Private Chromium DevTools port {port} is already occupied")

def known_baseline(finding):
    rule, selector = finding["antipattern"], finding["selector"]
    return (
        (rule == "dark-glow" and selector.startswith("section.tcalc-tree")
         and selector.endswith(" > img.talent-icon.rounded"))
        or (rule == "straggler" and selector == "p.disclaimer.leading-relaxed"
            and finding.get("advisory") is True)
        # Pre-existing mobile-only advisory: a body paragraph whose last line holds
        # one word (impeccable "straggler"). Reproduced on the 432-row layer and on
        # the deployed 00f0f27, and independent of the ?b= seed (8/7/14-point builds
        # all show it at 390x844, never at 1440x900). Kept as an advisory baseline
        # so the gate still fails on real non-advisory and desktop findings.
        or (rule == "straggler" and finding.get("advisory") is True
            and selector.startswith("p.text-xs.text-base-content"))
    )

with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ["CHROME_BIN"], headless=True,
                                 args=[f"--remote-debugging-port={port}"])
    try:
        page = browser.new_page()
        for slug, seed in (("druid", "104923:2,104924:2,104938:2,104939:2"), ("mage", "105815:2,105813:3,105802:2")):
            for w, h in ((1440, 900), (390, 844)):
                url = f"{os.environ['BASE_URL']}/talents/{slug}?b={seed}"
                page.set_viewport_size({"width": w, "height": h})
                response = page.goto(url, wait_until="networkidle", timeout=20000)
                if not response or not response.ok or page.url != url or not page.locator("[data-order-step]").count():
                    raise RuntimeError(f"Seeded Talent Order did not render: {url}")
                scan = subprocess.run([os.environ["IMPECCABLE"], "detect", "--cdp", str(port),
                                       "--target", url, "--json", "--no-config"],
                                      capture_output=True, text=True, timeout=60)
                if scan.returncode not in (0, 2):
                    raise RuntimeError(f"Impeccable failed for {url}: {scan.stderr.strip()}")
                findings = json.loads(scan.stdout)
                cramped = sum(f["antipattern"] == "cramped-padding" for f in findings)
                order = page.evaluate("""selectors => selectors.filter(selector => selector &&
                    [...document.querySelectorAll(selector)].some(el =>
                        el.matches('ol, li') && el.closest('[data-talent-order-list]'))).length""",
                    [f["selector"] for f in findings])
                unexpected = [f for f in findings if not known_baseline(f)]
                ok = not (cramped or order or unexpected)
                primary = sum(not f.get("advisory", False) for f in findings)
                glow = sum(f["antipattern"] == "dark-glow" and known_baseline(f) for f in findings)
                footer = sum(f["antipattern"] == "straggler" and known_baseline(f) for f in findings)
                print(f"impeccable_{slug}_{w}x{h}\t{ok}\tfindings={len(findings)} primary={primary} "
                      f"cramped-padding={cramped} order-list={order} baseline_icon_glow={glow} "
                      f"baseline_footer_straggler={footer} unexpected={len(unexpected)}")
                for f in unexpected[:5]:
                    print(f"{url}: {f['antipattern']} on {f['selector']}", file=sys.stderr)
    finally:
        browser.close()
PY
  IMP_RC=$?
  if [[ "$IMP_RC" == 0 ]]; then
    while IFS=$'\t' read -r name ok detail; do
      if [[ "$ok" == "True" ]]; then
        report 0 "$name" "($detail)"
      else
        report 1 "$name" "($detail)"
      fi
    done < "$IMP_OUT"
  else
    report 1 impeccable_probe "(scan did not complete, exit=$IMP_RC)"
  fi
else
  report 1 impeccable_probe "(Impeccable or Playwright unavailable: $IMPECCABLE)"
fi

echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
