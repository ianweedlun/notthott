#!/usr/bin/env bash
# verify_talent_ui_parity.sh — Verify T4b Wowhead-parity talent calculator UX/UI.
#
# Env:
#   PORT          loopback preview port (default 19061; universal integer gate
#                 1024..65535 except production 8123; refuses an occupied port
#                 via ss -tln when self-starting a preview).
#   DSN           PostgreSQL DSN (default: dbname=oracle_v3_t4a_d9a43fe5 user=notthott
#                 host=/var/run/postgresql; honors NOTTHOTT_DSN when DSN unset).
#                 Always read-only via PGOPTIONS and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only GET-only mode
#                 against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Pre-fix prod fails cleanly with a
#                 non-zero exit and SUMMARY pass_count fail_count line.
#   ICONS_DIR     icon sidecar dir for preview (default /home/ian/notthott-icons).
#   TALENT_BG_DIR tree-background sidecar dir (default
#                 /home/ian/notthott-artifacts/talent-tree-bg-71542), exported to
#                 the preview as NOTTHOTT_TALENT_BG_DIR.
#   EVIDENCE_DIR  screenshot output dir (default
#                 /home/ian/notthott-artifacts/t4b-ui-parity-2026-12-27); on a
#                 failing /talents/mage page shots go to the temp dir instead so
#                 canonical evidence is never overwritten by pre-fix output.
#
# Inline python + inline node Playwright only (PYTHONDONTWRITEBYTECODE=1, no .py
# files created). Prints PASS|FAIL lines then SUMMARY pass_count=N fail_count=M;
# exits 0 iff fail_count == 0.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19061}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_t4a_d9a43fe5 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
TALENT_BG_DIR="${TALENT_BG_DIR:-/home/ian/notthott-artifacts/talent-tree-bg-71542}"
EVIDENCE_DIR="${EVIDENCE_DIR:-/home/ian/notthott-artifacts/t4b-ui-parity-2026-12-27}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

# Universal PORT gate: integer 1024..65535, production 8123 never allowed.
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

TMP_WORK="$(mktemp -d /tmp/verify-talent-ui-parity.XXXXXX)"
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

  PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_TALENT_BG_DIR="$TALENT_BG_DIR" "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "$ICONS_DIR" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/talents" 2>/dev/null || true)"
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

python3 - "$BASE_URL" "$DSN_RO" "$TMP_WORK" "$EVIDENCE_DIR" "$TALENT_BG_DIR" <<'PY'
import glob
import html.parser
import json
import os
import re
import shutil
import subprocess
import sys
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
TMP_WORK = sys.argv[3]
EVIDENCE_DIR = sys.argv[4]
TALENT_BG_DIR = sys.argv[5]

pass_count = 0
fail_count = 0


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""), flush=True)
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""), flush=True)


def fetch_bytes(path):
    try:
        req = urllib.request.Request(BASE + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, dict(r.headers), r.read()
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers or {}), e.read()
    except Exception as e:
        return 0, {}, str(e).encode("utf-8", "replace")


def fetch(path):
    code, hdrs, raw = fetch_bytes(path)
    return code, hdrs, raw.decode("utf-8", "replace")


def sql_rows(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=120,
    )
    if r.returncode != 0:
        raise RuntimeError("psql failed: " + r.stderr[:400])
    return [json.loads(line) for line in r.stdout.splitlines() if line.strip()]


class PageScan(html.parser.HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.tags = []

    def handle_starttag(self, tag, attrs):
        self.tags.append((tag, dict(attrs)))

    def handle_startendtag(self, tag, attrs):
        self.handle_starttag(tag, attrs)


def scan(html_text):
    p = PageScan()
    p.feed(html_text or "")
    return p.tags


def count_attr(tags, attr, val=None):
    n = 0
    for _t, a in tags:
        if attr in a and (val is None or a[attr] == val):
            n += 1
    return n


# ---- SQL facts (read-only) ------------------------------------------------
try:
    tabs = sql_rows(
        "SELECT json_build_object('id', t.entity_id, "
        "'name', (SELECT value_json #>> '{}' FROM public.v_field_provenance WHERE kind='talent_tab' AND entity_id=t.entity_id AND property='name'), "
        "'class_name', (SELECT value_json #>> '{}' FROM public.v_field_provenance WHERE kind='talent_tab' AND entity_id=t.entity_id AND property='class_name'), "
        "'bg', COALESCE((SELECT value_json #>> '{}' FROM public.v_field_provenance WHERE kind='talent_tab' AND entity_id=t.entity_id AND property='background_file'), ''), "
        "'icon', COALESCE((SELECT (value_json #>> '{}')::bigint FROM public.v_field_provenance WHERE kind='talent_tab' AND entity_id=t.entity_id AND property='spell_icon_id'), 0))::text "
        "FROM public.v_field_provenance t WHERE kind='talent_tab' AND property='name' ORDER BY entity_id::bigint"
    )
    tab_ids = [t["id"] for t in tabs]
    tab_map = {t["id"]: t for t in tabs}

    trows = sql_rows(
        "SELECT json_build_object('id', entity_id, 'property', property, 'value', value_json)::text "
        "FROM public.v_field_provenance WHERE kind='talent' "
        "AND property IN ('tab_id','tier','column_index','spell_ranks','prereq_talents','icon_fdid','spell_id') "
        "ORDER BY entity_id, property"
    )
    by_talent = {}
    for r in trows:
        by_talent.setdefault(r["id"], {})[r["property"]] = r["value"]
    tab_talents = {}
    for tid, props in by_talent.items():
        tb = str(props.get("tab_id") or "")
        if tb:
            tab_talents.setdefault(tb, []).append((tid, props))

    spell_icons = {}
    for r in sql_rows(
        "SELECT json_build_object('id', entity_id, 'v', (value_json #>> '{}')::bigint)::text "
        "FROM public.v_field_provenance WHERE kind='spell' AND property='icon_id'"
    ):
        spell_icons[str(r["id"])] = int(r["v"])

    def expected_icon(tid, props):
        fd = props.get("icon_fdid")
        if fd and int(fd) > 0:
            return int(fd)
        sp = props.get("spell_id")
        if sp:
            return spell_icons.get(str(sp), 0)
        return 0

    # Prereq pairs grouped by class slug, plus talent -> class slug mapping.
    prereq_by_slug = {}
    prereq_pair_total = 0
    prereq_bearers = 0
    for tid, props in by_talent.items():
        pr = props.get("prereq_talents") or []
        if not pr:
            continue
        prereq_bearers += 1
        tb = str(props.get("tab_id") or "")
        slug = (tab_map.get(tb, {}).get("class_name") or "").strip().lower()
        if not slug:
            continue
        seen_p = set()
        for p in pr:
            pair = (str(p["talent_id"]), str(tid))
            if pair in seen_p:
                continue
            seen_p.add(pair)
            prereq_by_slug.setdefault(slug, []).append([pair[0], pair[1]])
            prereq_pair_total += 1
    report(prereq_bearers == 65 and prereq_pair_total == 65, "sql_prereq_bearers_65", f"bearers={prereq_bearers} pairs={prereq_pair_total}")
except Exception as e:
    report(False, "sql_facts_load", str(e))
    tabs, tab_ids, tab_map, by_talent, tab_talents = [], [], {}, {}, {}
    prereq_by_slug, prereq_bearers, prereq_pair_total = {}, 0, 0
    expected_icon = lambda tid, props: 0

mage_tabs_rows = [t for t in tabs if (t["class_name"] or "").lower() == "mage"]
mage_slug = "mage"
mage_tab_ids = [t["id"] for t in mage_tabs_rows]

# Expected icons per mage tab and a Fire tier-0 cell with max rank >= 3.
mage_tab_info = []
for t in mage_tabs_rows:
    entries = tab_talents.get(t["id"], [])
    exp_icons = sum(1 for tid, props in entries if expected_icon(tid, props) > 0)
    mage_tab_info.append({
        "id": t["id"], "name": t["name"], "count": len(entries),
        "expIcons": exp_icons, "bg": t["bg"], "icon": t["icon"],
    })
mage_cell_total = sum(x["count"] for x in mage_tab_info)
mage_exp_icons = sum(x["expIcons"] for x in mage_tab_info)

fire_tab = next((t for t in mage_tabs_rows if (t["name"] or "").lower() == "fire"), mage_tabs_rows[0] if mage_tabs_rows else None)
fire_tab_id = fire_tab["id"] if fire_tab else ""
fire_t0_id, fire_t1_id, tip_id = "", "", ""
fire_t0_max = 0
for tid, props in sorted(tab_talents.get(fire_tab_id, []), key=lambda kv: int(kv[0])):
    sr = [x for x in (props.get("spell_ranks") or []) if x]
    tier = int(props.get("tier") or 0)
    pr = props.get("prereq_talents") or []
    if tier == 0 and len(sr) >= 3 and not fire_t0_id:
        fire_t0_id, fire_t0_max = tid, len(sr)
    if tier == 1 and not pr and not fire_t1_id:
        fire_t1_id = tid

# Pick a mage talent whose spell has a non-empty description for tooltip sample.
tip_candidates = []
for t in mage_tab_ids:
    for tid, props in tab_talents.get(t, []):
        sp = props.get("spell_id")
        if sp and props.get("spell_ranks"):
            tip_candidates.append((tid, str(sp), len(props["spell_ranks"])))
if tip_candidates:
    cand_ids = [c[1] for c in tip_candidates[:25]]
    drows = sql_rows(
        "SELECT json_agg(row_to_json(q))::text FROM ("
        "SELECT entity_id AS id, value_json #>> '{}' AS d FROM public.v_field_provenance "
        "WHERE kind='spell' AND property='description' AND entity_id = ANY(ARRAY["
        + ",".join("'" + x + "'" for x in cand_ids) + "]::text[]) "
        "AND value_json #>> '{}' <> '') q"
    )
    desc_map = drows[0] if drows and drows[0] else []
    desc_ids = {str(x["id"]) for x in desc_map}
    chosen = next((c for c in tip_candidates if c[1] in desc_ids), tip_candidates[0])
    tip_id, tip_max = chosen[0], chosen[2]

# ---- Static / HTTP / SQL parity checks ------------------------------------
try:
    code, hdrs, js = fetch("/static/talents.js")
    report(code == 200 and "javascript" in str(hdrs.get("Content-Type", hdrs.get("content-type", ""))).lower(), "talents_js_200_js", f"status={code}")
    report("zamimg.com" not in js and "wow.zamimg" not in js, "talents_js_no_zamimg", "")

    bcode, _h, browse_html = fetch("/talents")
    btags = scan(browse_html)
    class_hrefs = {a.get("href") for _t, a in btags if a.get("data-class-calc")}
    expected_class_slugs = {((t.get("class_name") or "").strip().lower()) for t in tabs if t.get("class_name")}
    expected_class_hrefs = {"/talents/" + s for s in expected_class_slugs}
    report(bcode == 200 and expected_class_hrefs.issubset(class_hrefs),
           "overview_links_class_pages", f"class_links={len(class_hrefs)}/{len(expected_class_hrefs)}")
    report(sum(1 for _t, a in btags if a.get("src") == "/embed/tooltips.js") == 1
           and sum(1 for _t, a in btags if a.get("src") == "/static/talents.js") == 0,
           "browse_scripts_contract", "tooltips=1 talents.js=0")

    ccode, _h, ch = fetch("/talents/mage")
    report(ccode == 200, "class_mage_http_200", f"status={ccode}")
    ctags = scan(ch)
    report(count_attr(ctags, "data-tree-panel") == 3 and count_attr(ctags, "data-tree-header") == 3,
           "ssr_three_tree_headers", f"panels={count_attr(ctags, 'data-tree-panel')} headers={count_attr(ctags, 'data-tree-header')}")
    bgs = {a.get("data-bg") for _t, a in ctags if "data-tree-grid" in a}
    exp_bgs = {t["bg"] for t in mage_tab_info if t["bg"]}
    report(exp_bgs == bgs and len(bgs) == 3,
           "tree_data_bg_attr", f"data-bg={sorted(bgs)} expected={sorted(exp_bgs)}")
    lvl_tags = [a for _t, a in ctags if "data-level-input" in a]
    report(len(lvl_tags) == 1 and lvl_tags[0].get("type") == "number" and lvl_tags[0].get("min") == "10" and lvl_tags[0].get("value") == "60",
           "ssr_level_input_defaults", str(lvl_tags[:1]))
    report(sum(1 for _t, a in ctags if a.get("src") == "/embed/tooltips.js") == 1
           and sum(1 for _t, a in ctags if a.get("src") == "/static/talents.js") == 1,
           "class_scripts_once", "tooltips.js=1 talents.js=1")

    # Tree background composites served 200 image/png (sidecar pattern).
    art_ok, art_detail = True, []
    for t in mage_tab_info:
        if not t["bg"]:
            art_ok = False
            art_detail.append("missing-bg-field")
            continue
        ac, ah, _ab = fetch("/talent-art/" + t["bg"] + ".png")
        ctype = str(ah.get("Content-Type", ah.get("content-type", "")))
        if ac != 200 or "image/png" not in ctype:
            art_ok = False
            art_detail.append(f"{t['bg']}:{ac}:{ctype}")
        else:
            art_detail.append(f"{t['bg']}:200")
    report(art_ok, "tree_bg_art_served_200_png", ",".join(art_detail))

    # 27 single-tree pages: cell counts + SQL parity unchanged + class link.
    t_ok_count, t_total, cell_ok_count, parity_ok, class_link_ok = 0, 0, 0, 0, 0
    parity_samples = 0
    for tid in tab_ids:
        t_total += 1
        tc, _th, thtml = fetch("/talents/" + tid)
        if tc != 200:
            continue
        t_ok_count += 1
        ttags = scan(thtml)
        exp_cells = len(tab_talents.get(tid, []))
        got_cells = sum(1 for _tag, a in ttags if "talent-cell" in (a.get("class") or "").split())
        if got_cells == exp_cells:
            cell_ok_count += 1
        slug = (tab_map.get(tid, {}).get("class_name") or "").lower()
        if slug and any(a.get("href") == "/talents/" + slug for _t2, a in ttags if _t2 == "a"):
            class_link_ok += 1
        for stid, props in tab_talents.get(tid, [])[:3]:
            parity_samples += 1
            cards = [a for _tag, a in ttags if a.get("data-talent-id") == stid]
            if len(cards) != 1:
                continue
            a0 = cards[0]
            exp_max = len([x for x in (props.get("spell_ranks") or []) if x])
            exp_pr = sorted((int(p["talent_id"]), int(p["rank"])) for p in (props.get("prereq_talents") or []))
            try:
                got_pr = sorted((int(x["id"]), int(x["rank"])) for x in json.loads(a0.get("data-prereq") or "[]"))
            except Exception:
                got_pr = None
            if (a0.get("data-max-rank") == str(exp_max) and a0.get("data-tier") == str(int(props.get("tier") or 0))
                    and got_pr == exp_pr and "data-rank" in a0):
                parity_ok += 1
    report(len(tab_ids) == 27 and t_ok_count == 27, "t2_27_single_tree_pages_200", f"{t_ok_count}/{t_total}")
    report(cell_ok_count == 27 and parity_ok == parity_samples and parity_samples > 0,
           "t2_cell_counts_and_sql_parity", f"cell_pages={cell_ok_count}/27 parity={parity_ok}/{parity_samples}")
    report(class_link_ok == 27, "single_tree_links_class_page", f"{class_link_ok}/27")
except Exception as e:
    report(False, "python_http_checks_exception", repr(e))

# ---- Tree background art manifest + raw HTML safety (all 9 classes) --------
class_slugs = sorted({(t.get("class_name") or "").strip().lower() for t in tabs if t.get("class_name")})
class_trees = {}
art_available = {}
all_bgs = sorted({t["bg"] for t in tabs if t.get("bg")})
for bg in all_bgs:
    ac, ah, _ab = fetch("/talent-art/" + bg + ".png")
    ctype = str(ah.get("Content-Type", ah.get("content-type", "")))
    art_available[bg] = (ac == 200 and "image/png" in ctype)
for slug in class_slugs:
    class_trees[slug] = [
        {"tabId": t["id"], "bg": t["bg"]}
        for t in tabs if (t.get("class_name") or "").strip().lower() == slug
    ]
manifest_bgs = []
try:
    with open(os.path.join(TALENT_BG_DIR, "manifest.json")) as mf:
        mdoc = json.load(mf)
    manifest_bgs = sorted({str(x.get("background_file") or "") for x in mdoc.get("tabs", []) if x.get("background_file")})
except Exception:
    manifest_bgs = []

raw_bg_ok, raw_bg_detail = True, []
for slug in class_slugs:
    sc, _sh, shtml = fetch("/talents/" + slug)
    stags = [a for tg, a in scan(shtml) if "data-tree-grid" in a]
    exp_trees = class_trees.get(slug, [])
    if sc != 200 or len(stags) != 3 or len(stags) != len(exp_trees):
        raw_bg_ok = False
        raw_bg_detail.append(f"{slug}:status={sc}:grids={len(stags)}")
        continue
    for et in exp_trees:
        bg = et["bg"]
        match = [a for a in stags if a.get("data-bg") == bg]
        if len(match) != 1:
            raw_bg_ok = False
            raw_bg_detail.append(f"{slug}:{bg}:match={len(match)}")
            continue
        st = match[0].get("style") or ""
        # Safe construction: literal (un-escaped) url(...) in the style attribute and
        # zero HTML-entity debris that a browser would re-parse as a relative URL.
        has_url = (f"url(/talent-art/{bg}.png)" in st or f'url("/talent-art/{bg}.png")' in st) if art_available.get(bg) else True
        if ("&#" in st) or ("&amp;" in st) or not has_url:
            raw_bg_ok = False
            raw_bg_detail.append(f"{slug}:{bg}:style={st[:90]}")
report(raw_bg_ok and len(class_slugs) == 9, "class_tree_bg_raw_html_safe_url",
       f"classes={len(class_slugs)} manifest_bgs={len(manifest_bgs)} art_avail={sum(1 for v in art_available.values() if v)}/{len(all_bgs)} bad={raw_bg_detail[:3]}")

# ---- Playwright checks -----------------------------------------------------
expected = {
    "mageSlug": mage_slug,
    "mageTabIds": mage_tab_ids,
    "mageTabInfo": mage_tab_info,
    "mageCellTotal": mage_cell_total,
    "mageExpIcons": mage_exp_icons,
    "fireTabId": fire_tab_id,
    "fireT0Id": fire_t0_id,
    "fireT0Max": fire_t0_max,
    "fireT1Id": fire_t1_id,
    "tipId": tip_id,
    "tipMax": tip_max,
    "prereqBySlug": prereq_by_slug,
    "prereqPairTotal": prereq_pair_total,
    "classSlugs": class_slugs,
    "classTrees": class_trees,
    "artAvailable": art_available,
    "manifestBgs": manifest_bgs,
}
exp_path = os.path.join(TMP_WORK, "expected.json")
with open(exp_path, "w") as f:
    json.dump(expected, f)

ccode_probe, _h, _b = fetch("/talents/mage")
SHOT_DIR = EVIDENCE_DIR if ccode_probe == 200 else os.path.join(TMP_WORK, "prefail-shots")
os.makedirs(SHOT_DIR, exist_ok=True)

js_code = r'''
const fs = require('fs');
const { chromium } = require('playwright');
(async () => {
  const base = process.argv[2];
  const exp = JSON.parse(fs.readFileSync(process.argv[3], 'utf8'));
  const shotDir = process.argv[4];
  const whRef = '/tmp/wh_mage_full.png';
  const results = [];
  const rec = (name, ok, detail) => results.push({ name, ok: !!ok, detail: String(detail == null ? '' : detail).slice(0, 400) });

  const browser = await chromium.launch({ headless: true });
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, permissions: ['clipboard-read', 'clipboard-write'] });
  const page = await ctx.newPage();
  page.setDefaultTimeout(6000);
  const errs = [];
  const iconNon200 = [];
  page.on('pageerror', e => errs.push(String(e)));
  page.on('response', r => {
    if (r.url().includes('/icons/') || r.url().includes('/talent-art/')) {
      if (r.status() !== 200) iconNon200.push(r.status() + ' ' + r.url());
    }
  });

  const gotoClass = async (slug, query) => {
    await page.goto(base + '/talents/' + slug + (query || ''), { waitUntil: 'networkidle', timeout: 30000 });
  };

  // 1. Class page structure + icons + bubbles + grid at 1440.
  const firstResp = await page.goto(base + '/talents/mage', { waitUntil: 'networkidle', timeout: 30000 });
  const mage200 = !!(firstResp && firstResp.status() === 200);
  const lay = await page.evaluate((exp) => {
    const headers = Array.from(document.querySelectorAll('[data-tree-header]')).map(h => {
      const img = h.querySelector('img[data-tree-icon]');
      return {
        name: (h.querySelector('[data-tree-name]') || {}).textContent || '',
        pts: (h.querySelector('[data-tree-points]') || {}).textContent || '',
        iconOk: !!img && img.complete && img.naturalWidth > 0,
      };
    });
    const panels = Array.from(document.querySelectorAll('[data-tree-panel]')).map(p => {
      const r = p.getBoundingClientRect();
      return { id: p.dataset.tabId, left: r.left, right: r.right, top: r.top, w: r.width, cells: p.querySelectorAll('article.talent-cell').length };
    }).sort((a, b) => a.left - b.left);
    const bubbles = Array.from(document.querySelectorAll('article.talent-cell')).map(c => {
      const b = c.querySelector('[data-rank-text]');
      if (!b) return { ok: false, why: 'no bubble' };
      const st = getComputedStyle(b);
      return { ok: /^0\/\d+$/.test(b.textContent.trim()) && st.pointerEvents === 'none' && parseFloat(st.fontSize) >= 12, t: b.textContent, pe: st.pointerEvents, fs: st.fontSize };
    });
    const imgs = Array.from(document.querySelectorAll('article.talent-cell img.talent-icon'));
    const loaded = imgs.filter(i => i.complete && i.naturalWidth > 0).length;
    const broken = Array.from(document.querySelectorAll('article.talent-cell img')).filter(i => i.complete && i.naturalWidth === 0).length;
    const gridCols = panels.length === 3 && panels[0].right <= panels[1].left + 1 && panels[1].right <= panels[2].left + 1 && Math.abs(panels[0].top - panels[2].top) < 2;
    return { headers, panels, bubbleBad: bubbles.filter(b => !b.ok).length, bubbleN: bubbles.length, imgs: imgs.length, loaded, broken, gridCols, status: (document.querySelector('[data-planner-status]') || {}).innerText || '', tooltipsScript: document.querySelectorAll('script[src="/embed/tooltips.js"]').length };
  }, exp);
  rec('mage_3_headers_icon_name_points',
      lay.headers.length === 3 && lay.headers.every(h => h.iconOk && h.name.trim() && /^\d+\/31$/.test(h.pts)),
      JSON.stringify(lay.headers));
  rec('mage_3col_side_by_side_1440', lay.gridCols && lay.panels.length === 3, JSON.stringify(lay.panels));
  const expCountsOk = lay.panels.length === exp.mageTabInfo.length && exp.mageTabInfo.every(ti => {
    const p = lay.panels.find(x => x.id === ti.id); return p && p.cells === ti.count;
  });
  rec('mage_all3_trees_cells_present', expCountsOk, JSON.stringify(lay.panels.map(p => [p.id, p.cells])));
  rec('mage_cell_icons_loaded_and_200',
      lay.imgs >= exp.mageExpIcons && lay.imgs >= lay.bubbleN - 2 && lay.loaded === lay.imgs && lay.broken === 0 && iconNon200.length === 0,
      JSON.stringify({ imgs: lay.imgs, expIcons: exp.mageExpIcons, loaded: lay.loaded, broken: lay.broken, iconNon200: iconNon200.slice(0, 3) }));
  rec('rank_bubble_0N_pointer_events_none', lay.bubbleBad === 0 && lay.bubbleN === exp.mageCellTotal, JSON.stringify({ bad: lay.bubbleBad, n: lay.bubbleN }));
  rec('level_and_status_0_of_51', lay.status.includes('0/51'), lay.status.replace(/\s+/g, ' ').slice(0, 140));
  rec('mage_initial_pageerrors_zero', errs.length === 0, JSON.stringify(errs.slice(0, 3)));

  // Arrow count on mage equals SQL mage prereq pairs; all 65 verified across class pages.
  const magePrereqN = (exp.prereqBySlug['mage'] || []).length;
  const mageArrowCount = await page.locator('.talent-arrow[data-from][data-to]').count();
  rec('mage_arrow_elements_present', mageArrowCount >= magePrereqN && magePrereqN > 0, `arrows=${mageArrowCount} sqlPairs=${magePrereqN}`);

  let verifiedPairs = 0, totalPairs = 0;
  const pairBad = [];
  for (const slug of Object.keys(exp.prereqBySlug)) {
    await gotoClass(slug);
    const pairs = exp.prereqBySlug[slug];
    totalPairs += pairs.length;
    const res = await page.evaluate((pairs) => {
      const out = [];
      for (const [f, t] of pairs) {
        const arrows = Array.from(document.querySelectorAll(`.talent-arrow[data-from="${f}"][data-to="${t}"]`));
        const fc = document.querySelector(`article.talent-cell[data-talent-id="${f}"] .ticon-wrap`);
        const tc = document.querySelector(`article.talent-cell[data-talent-id="${t}"] .ticon-wrap`);
        if (!arrows.length || !fc || !tc) { out.push({ f, t, ok: false, why: 'missing arrow/cell' }); continue; }
        const ar = arrows[0].getBoundingClientRect();
        const fr = fc.getBoundingClientRect();
        const tr = tc.getBoundingClientRect();
        const cx1 = fr.left + fr.width / 2, cy1 = fr.top + fr.height / 2;
        const cx2 = tr.left + tr.width / 2, cy2 = tr.top + tr.height / 2;
        const mx = ar.left + ar.width / 2, my = ar.top + ar.height / 2;
        const insideX = mx >= Math.min(cx1, cx2) - 14 && mx <= Math.max(cx1, cx2) + 14;
        const insideY = my >= Math.min(cy1, cy2) - 14 && my <= Math.max(cy1, cy2) + 14;
        const sizeOk = ar.width >= 12 && ar.height >= 12;
        out.push({ f, t, ok: insideX && insideY && sizeOk, why: JSON.stringify({ mx: Math.round(mx), my: Math.round(my), cx1, cy1, cx2, cy2, w: ar.width, h: ar.height }) });
      }
      return out;
    }, pairs);
    for (const r of res) { if (r.ok) verifiedPairs++; else pairBad.push(r.f + '->' + r.t + ':' + r.why); }
  }
  rec('prereq_arrows_65_of_65_between_cells', verifiedPairs === exp.prereqPairTotal && exp.prereqPairTotal === 65,
      `verified=${verifiedPairs}/${totalPairs} sample10=${exp.prereqBySlug['mage'].slice(0, 10).map(p => p[0] + '>' + p[1]).join(',')} bad=${pairBad.slice(0, 3).join(' | ')}`);
  fs.writeFileSync(process.argv[3] + '.arrows', JSON.stringify({ verified: verifiedPairs, total: totalPairs }));

  // 2. Interaction: 3 clicks in Fire tier-0, ?b= round-trip on class page, level -> 11.
  try {
  await gotoClass('mage');
  const fireT0 = page.locator(`article.talent-cell[data-talent-id="${exp.fireT0Id}"]`);
  const spendState = async () => page.evaluate((tid) => ({
    rank: document.querySelector(`article.talent-cell[data-talent-id="${tid}"]`).dataset.rank,
    header: (document.querySelector('[data-tree-points]') && Array.from(document.querySelectorAll('[data-tree-points]')).map(e => e.textContent)) || [],
    total: document.querySelector('[data-total-spent]').textContent,
    status: (document.querySelector('[data-planner-status]') || {}).innerText || '',
    avail: document.querySelector('[data-available-points]').textContent,
    cap: document.querySelector('[data-cap-label]').textContent,
    url: location.pathname + location.search,
    borderSpent: getComputedStyle(document.querySelector(`article.talent-cell[data-talent-id="${tid}"] .talent-icon`) || document.querySelector(`article.talent-cell[data-talent-id="${tid}"]`)).borderColor,
  }), exp.fireT0Id);

  // tier-1 blocked at 0 points in Fire
  if (exp.fireT1Id) {
    const t1 = page.locator(`article.talent-cell[data-talent-id="${exp.fireT1Id}"] .ticon-wrap`);
    await t1.click();
    const r0 = await page.locator(`article.talent-cell[data-talent-id="${exp.fireT1Id}"]`).getAttribute('data-rank');
    rec('t3_tier1_locked_initially', r0 === '0', 'tier1 rank=' + r0);
  }

  for (let i = 0; i < 3; i++) await fireT0.locator('.ticon-wrap').click();
  const s3 = await spendState();
  rec('click_3_fire_tier0_tally_status',
      s3.rank === '3' && s3.total === '3' && s3.header.some(h => h === '3/31') && s3.status.includes('3/51') && s3.url.startsWith('/talents/mage?b='),
      JSON.stringify({ rank: s3.rank, total: s3.total, header: s3.header, url: s3.url, border: s3.borderSpent }));

  const unspentBorder = await page.evaluate(() => {
    const c = Array.from(document.querySelectorAll('article.talent-cell')).find(x => x.dataset.rank === '0' && x.querySelector('img.talent-icon'));
    return c ? getComputedStyle(c.querySelector('img.talent-icon')).borderColor : '';
  });
  rec('spent_rank_visually_distinct', !!s3.borderSpent && s3.borderSpent !== unspentBorder, JSON.stringify({ spent: s3.borderSpent, unspent: unspentBorder }));

  const shareUrl = base + s3.url;
  await gotoClass('mage', s3.url.slice('/talents/mage'.length));
  const restored = await page.evaluate((tid) => ({
    rank: document.querySelector(`article.talent-cell[data-talent-id="${tid}"]`).dataset.rank,
    bubble: document.querySelector(`article.talent-cell[data-talent-id="${tid}"] [data-rank-text]`).textContent,
    total: document.querySelector('[data-total-spent]').textContent,
  }), exp.fireT0Id);
  rec('question_b_roundtrip_class_page', restored.rank === '3' && restored.bubble === `3/${exp.fireT0Max}` && restored.total === '3', JSON.stringify({ url: s3.url, restored }));

  await page.locator('[data-level-input]').fill('20');
  await page.waitForTimeout(60);
  const lv20 = await spendState();
  rec('level_20_available_11', lv20.avail === '8' && lv20.cap === '11' && lv20.status.includes('11'), JSON.stringify({ avail: lv20.avail, cap: lv20.cap }));

  // Level cap blocks adding beyond level-9 points: level 10 -> 1 available, existing 3 stay but add blocked.
  await page.locator('[data-level-input]').fill('10');
  await page.waitForTimeout(50);
  const beforeCapRank = await page.locator(`article.talent-cell[data-talent-id="${exp.fireT1Id || exp.fireT0Id}"]`).getAttribute('data-rank');
  if (exp.fireT1Id) await page.locator(`article.talent-cell[data-talent-id="${exp.fireT1Id}"] .ticon-wrap`).click();
  const afterCapRank = await page.locator(`article.talent-cell[data-talent-id="${exp.fireT1Id || exp.fireT0Id}"]`).getAttribute('data-rank');
  const lv10Avail = await page.locator('[data-available-points]').textContent();
  rec('level_10_available_1_add_cap_enforced', lv10Avail === '0' && beforeCapRank === afterCapRank, JSON.stringify({ avail: lv10Avail, beforeCapRank, afterCapRank }));
  await page.locator('[data-level-input]').fill('60');
  await page.waitForTimeout(50);

  // Copy link + per-tree reset + reset all.
  await page.locator('[data-planner-copy]').click();
  await page.waitForTimeout(250);
  let copied = '';
  try { copied = await page.evaluate(() => navigator.clipboard.readText()); } catch (e) {}
  if (!copied) copied = await page.locator('[data-planner-url]').innerText();
  rec('copy_link_class_scoped_url', copied.includes('/talents/mage?b='), copied);

  // Spend 1 in another tree then reset Fire only.
  const otherCell = page.locator(`[data-tree-panel]:not([data-tab-id="${exp.fireTabId}"]) article.talent-cell[data-tier="0"] .ticon-wrap`).first();
  await otherCell.click();
  await page.locator(`[data-tree-reset="${exp.fireTabId}"]`).click();
  const afterTreeReset = await page.evaluate((fid) => ({
    fire: document.querySelector(`[data-tree-points="${fid}"]`).textContent,
    total: document.querySelector('[data-total-spent]').textContent,
  }), exp.fireTabId);
  rec('per_tree_reset_only_resets_that_tree', afterTreeReset.fire === '0/31' && afterTreeReset.total === '1', JSON.stringify(afterTreeReset));
  await page.locator('[data-planner-reset]').click();
  const afterAllReset = await page.evaluate(() => ({ total: document.querySelector('[data-total-spent]').textContent, url: location.pathname + location.search }));
  rec('reset_all_clears_build', afterAllReset.total === '0' && afterAllReset.url === '/talents/mage', JSON.stringify(afterAllReset));

  // JS-off SSR renders saved build on class page.
  const off = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 1440, height: 900 } });
  const op = await off.newPage();
  await op.goto(shareUrl, { waitUntil: 'load' });
  const jsOff = await op.evaluate((tid) => ({
    rank: (document.querySelector(`article.talent-cell[data-talent-id="${tid}"]`) || { dataset: {} }).dataset.rank,
    bubble: (document.querySelector(`article.talent-cell[data-talent-id="${tid}"] [data-rank-text]`) || {}).textContent || '',
    total: (document.querySelector('[data-total-spent]') || {}).textContent || '',
    disc: !!document.querySelector('[data-planner-disclosure]'),
  }), exp.fireT0Id);
  rec('js_off_class_build_ssr', jsOff.rank === '3' && jsOff.bubble === `3/${exp.fireT0Max}` && jsOff.total === '3' && jsOff.disc, JSON.stringify(jsOff));
  await off.close();
  } catch (e) { rec('interaction_block_exception', false, String(e).slice(0, 300)); }

  // 3. Rich tooltip: name + Rank + non-empty description + prereq + provenance + spell link + 1 tooltips script.
  try {
  await gotoClass('mage');
  const tipCell = page.locator(`article.talent-cell[data-talent-id="${exp.tipId}"]`);
  await tipCell.evaluate(el => el.scrollIntoView({ block: 'center' }));
  await page.waitForTimeout(300);
  await page.mouse.move(1, 1);
  await page.waitForTimeout(80);
  const tbox = await tipCell.boundingBox();
  await page.mouse.move(tbox.x + Math.min(tbox.width / 2, 24), tbox.y + 24);
  let tipWaitOk = true;
  try {
    await page.waitForFunction(() => {
      const t = document.getElementById('talent-tooltip');
      const d = t && t.querySelector('.tt-desc');
      return t && !t.hidden && d && d.getAttribute('data-ready') === '1' && d.textContent.trim().length > 0 && !d.textContent.startsWith('Loading');
    }, { timeout: 8000 });
  } catch (e) { tipWaitOk = false; }
  const tipInfo = await page.evaluate(() => {
    const t = document.getElementById('talent-tooltip');
    if (!t) return null;
    return {
      hidden: t.hidden,
      name: (t.querySelector('.tt-name') || {}).textContent || '',
      rank: (t.querySelector('.tt-rank') || {}).textContent || '',
      desc: (t.querySelector('.tt-desc') || {}).textContent || '',
      pre: (t.querySelector('.tt-prereq') || {}).textContent || '',
      prov: (t.querySelector('.tt-prov') || {}).textContent || '',
      link: !!t.querySelector('a.tt-spell[href^="/spells/"]'),
      tipCount: document.querySelectorAll('#talent-tooltip').length,
      tooltipsScript: document.querySelectorAll('script[src="/embed/tooltips.js"]').length,
    };
  });
  const ntPreserved = await tipCell.locator('a[data-notthott^="spell:"]').count();
  rec('tooltip_name_rank_description_prereq_provenance',
      tipWaitOk && !!tipInfo && !tipInfo.hidden && tipInfo.name.trim().length > 0 && /^Rank \d+\/\d+$/.test(tipInfo.rank)
      && tipInfo.desc.trim().length >= 12 && tipInfo.pre.trim().length > 0
      && tipInfo.prov === '' && tipInfo.link && !/source\s*:|build\s*:/i.test(tipInfo.name + ' ' + tipInfo.desc + ' ' + tipInfo.pre),
      JSON.stringify(tipInfo ? { name: tipInfo.name, rank: tipInfo.rank, descLen: tipInfo.desc.length, desc: tipInfo.desc.slice(0, 80), prov: tipInfo.prov } : tipInfo));
  rec('tooltip_notthott_attr_and_scripts_once', ntPreserved === 1 && tipInfo && tipInfo.tipCount === 1 && tipInfo.tooltipsScript === 1,
      JSON.stringify({ ntPreserved, tipCount: tipInfo && tipInfo.tipCount, ts: tipInfo && tipInfo.tooltipsScript }));
  await page.mouse.move(1, 1);
  } catch (e) { rec('tooltip_block_exception', false, String(e).slice(0, 300)); }

  // 4. Typography floor 12px inside <main>, overflow <= 1, 0 pageerrors at 1440 + 390.
  try {
  for (const vp of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
    const c = await browser.newContext({ viewport: vp });
    for (const route of ['/talents/mage', '/talents/41']) {
      const p = await c.newPage();
      const pe = [];
      p.on('pageerror', e => pe.push(String(e)));
      await p.goto(base + route, { waitUntil: 'networkidle', timeout: 30000 });
      const m = await p.evaluate(() => {
        const main = document.querySelector('main');
        let min = 999; const bad = [];
        if (main) {
          for (const el of main.querySelectorAll('*')) {
            const st = getComputedStyle(el);
            if (st.display === 'none' || st.visibility === 'hidden') continue;
            if (el.getClientRects().length === 0) continue;
            if (!Array.from(el.childNodes).some(n => n.nodeType === 3 && n.textContent.trim())) continue;
            const fs = parseFloat(st.fontSize);
            if (fs < min) min = fs;
            if (fs < 12) bad.push(el.tagName + '.' + String(el.className).slice(0, 30) + '=' + fs);
          }
        }
        return { min, bad: bad.slice(0, 4), totalBad: bad.length, sw: document.documentElement.scrollWidth, iw: window.innerWidth, hasMain: !!main };
      });
      rec(`layout_12px_floor_overflow_${route.replace(/\W+/g, '_')}_${vp.width}`,
          m.hasMain && m.totalBad === 0 && m.min >= 12 && m.sw <= m.iw + 1 && pe.length === 0,
          JSON.stringify({ min: m.min, bad: m.bad, sw: m.sw, iw: m.iw, pageerrors: pe.length }));
      await p.close();
    }
    await c.close();
  }

  // 5. A11y: genuine Tab presses until talent + button focused, Enter adds a point.
  await gotoClass('mage');
  await page.evaluate(() => { document.activeElement && document.activeElement.blur(); window.scrollTo(0, 0); });
  let tabFocused = false, tabPresses = 0;
  for (let i = 0; i < 400; i++) {
    await page.keyboard.press('Tab');
    tabPresses++;
    const hit = await page.evaluate((tid) => {
      const a = document.activeElement;
      return !!(a && a.hasAttribute('data-talent-add') && a.closest('article.talent-cell') && a.closest('article.talent-cell').dataset.talentId === tid);
    }, exp.fireT0Id);
    if (hit) { tabFocused = true; break; }
  }
  if (tabFocused) await page.keyboard.press('Enter');
  const kbRank = await page.locator(`article.talent-cell[data-talent-id="${exp.fireT0Id}"]`).getAttribute('data-rank');
  rec('a11y_tab_and_enter_adds_point', tabFocused && kbRank === '1', `tabPresses=${tabPresses} focused=${tabFocused} rankAfterEnter=${kbRank}`);

  // 6. Background art on ALL 9 class pages (27 trees): assert the browser-COMPUTED
  //    background-image resolves to the 200-served PNG (or the recorded CSS fallback
  //    on an honest art miss), never a string-includes on escaped text, and assert
  //    0 bad-status responses and 0 entity-mangled /talents/&... requests on load.
  const allBadStatuses = [], allBadReqs = [], allBgBad = [];
  let bgRendered = 0, bgExpectedArt = 0, bgTotal = 0, bgJsOffOk = false;
  const extractUrls = (css) => Array.from(css.matchAll(/url\((['"]?)([^'")]*)\1\)/g)).map(m => m[2]);
  try {
    const bgCtx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    const bp = await bgCtx.newPage();
    bp.setDefaultTimeout(15000);
    bp.on('response', r => {
      const u = r.url();
      if (r.status() >= 400 || (u.includes('/talent-art/') && r.status() !== 200)) {
        allBadStatuses.push(r.status() + ' ' + u);
      }
    });
    bp.on('requestfailed', r => { allBadStatuses.push('FAILED ' + r.url()); });
    bp.on('request', r => {
      const rawU = r.url();
      const decU = decodeURIComponent(rawU);
      if (rawU.includes('&#') || rawU.includes('%26%23') || decU.includes('&#') || decU.includes('/talents/&')) {
        allBadReqs.push(rawU);
      }
    });
    for (const slug of exp.classSlugs) {
      const stBefore = allBadStatuses.length, rqBefore = allBadReqs.length;
      await bp.goto(base + '/talents/' + slug, { waitUntil: 'networkidle', timeout: 30000 });
      const grids = await bp.evaluate(() => Array.from(document.querySelectorAll('[data-tree-grid]')).map(g => ({
        bg: g.getAttribute('data-bg') || '',
        styleAttr: g.getAttribute('style') || '',
        computed: getComputedStyle(g).backgroundImage,
      })));
      const expTrees = (exp.classTrees && exp.classTrees[slug]) || [];
      if (grids.length !== 3 || grids.length !== expTrees.length) {
        allBgBad.push(slug + ':grid-count=' + grids.length + ' exp=' + expTrees.length);
      }
      for (const et of expTrees) {
        const g = grids.find(x => x.bg === et.bg);
        bgTotal++;
        if (!g) { allBgBad.push(slug + ':' + et.bg + ':grid-missing'); continue; }
        const comp = g.computed || '';
        const urls = extractUrls(comp);
        const mangled = comp.includes('&#') || comp.includes('%26') || g.styleAttr.includes('&#') || g.styleAttr.includes('&amp;');
        const hasArt = !!(et.bg && exp.artAvailable[et.bg]);
        if (hasArt) {
          bgExpectedArt++;
          const wantUrl = base + '/talent-art/' + et.bg + '.png';
          let ok = comp !== 'none' && urls.includes(wantUrl) && !mangled;
          if (ok) {
            const st = await bp.evaluate(async (u) => {
              const r = await fetch(u, { method: 'GET' });
              return { status: r.status, ct: r.headers.get('content-type') || '' };
            }, wantUrl);
            if (st.status !== 200 || st.ct.indexOf('image/png') < 0) {
              ok = false;
              allBgBad.push(slug + '/' + et.bg + ':computed-fetch=' + st.status + ':' + st.ct);
            }
          } else {
            allBgBad.push(slug + '/' + et.bg + ':computed=' + comp.slice(0, 150));
          }
          if (ok) bgRendered++;
        } else {
          // Honest art miss: recorded CSS fallback gradient and no broken art URL.
          const fbOk = comp.indexOf('linear-gradient') === 0 && !urls.some(u => u.includes('/talent-art/'));
          if (!fbOk) allBgBad.push(slug + '/' + et.bg + ':fallback-computed=' + comp.slice(0, 150));
        }
      }
      if (allBadStatuses.length > stBefore || allBadReqs.length > rqBefore) {
        allBgBad.push(slug + ':newBadStatus=' + allBadStatuses.slice(stBefore, stBefore + 2).join(',') + ':newBadReq=' + allBadReqs.slice(rqBefore, rqBefore + 2).join(','));
      }
    }
    // JS-off SSR must still render the computed background art without any script.
    const offBg = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 1440, height: 900 } });
    const opBg = await offBg.newPage();
    await opBg.goto(base + '/talents/mage', { waitUntil: 'load', timeout: 30000 });
    bgJsOffOk = await opBg.evaluate((base) => {
      const gs = Array.from(document.querySelectorAll('[data-tree-grid]'));
      return gs.length === 3 && gs.every(g => {
        const urls = Array.from(getComputedStyle(g).backgroundImage.matchAll(/url\((['"]?)([^'")]*)\1\)/g)).map(m => m[2]);
        return urls.some(u => u.startsWith(base + '/talent-art/') && u.endsWith('.png'));
      });
    }, base);
    await offBg.close();
    await bgCtx.close();
  } catch (e) { allBgBad.push('exception:' + String(e).slice(0, 200)); }
  rec('tree_bg_css_art_and_data_bg',
      bgTotal === 27 && bgExpectedArt === 27 && bgRendered === 27 && bgJsOffOk && allBgBad.length === 0,
      JSON.stringify({ rendered: bgRendered + '/' + bgTotal, artExpected: bgExpectedArt, jsOff: bgJsOffOk, bad: allBgBad.slice(0, 4) }));
  rec('zero_bad_status_and_mangled_bg_requests',
      allBadStatuses.length === 0 && allBadReqs.length === 0,
      JSON.stringify({ badStatusCount: allBadStatuses.length, badStatuses: allBadStatuses.slice(0, 4), mangledReqCount: allBadReqs.length, mangledReqs: allBadReqs.slice(0, 4) }));
  } catch (e) { rec('layout_a11y_bg_block_exception', false, String(e).slice(0, 300)); }

  // 7. Side-by-side screenshots of OUR /talents/mage vs /tmp/wh_mage_full.png.
  try {
  await page.goto(base + '/talents/mage', { waitUntil: 'networkidle' });
  await page.screenshot({ path: shotDir + '/ours_mage_viewport_1440x900.png' });
  await page.screenshot({ path: path_full(shotDir), fullPage: true });
  const treesBox = await page.locator('.tcalc-trees').boundingBox();
  if (treesBox) {
    await page.screenshot({
      path: shotDir + '/ours_mage_trees_crop.png',
      clip: { x: Math.max(0, treesBox.x), y: Math.max(0, treesBox.y), width: Math.min(1440, treesBox.width), height: Math.min(1200, treesBox.height) },
    });
  }
  function path_full(d) { return d + '/ours_mage_full.png'; }
  const shotsOk = mage200 && fs.existsSync(shotDir + '/ours_mage_viewport_1440x900.png') && fs.existsSync(shotDir + '/ours_mage_full.png');
  rec('screenshots_captured_for_side_by_side', shotsOk, shotDir + ' mage200=' + mage200);
  } catch (e) { rec('screenshot_block_exception', false, String(e).slice(0, 300)); }

  rec('interaction_zero_pageerrors', errs.length === 0, JSON.stringify(errs.slice(0, 5)));
  await ctx.close();
  await browser.close();
  console.log(JSON.stringify({ results }));
})().catch(e => { console.error(String(e && e.stack || e)); process.exit(2); });
'''

js_path = os.path.join(TMP_WORK, "pw_parity.js")
with open(js_path, "w") as f:
    f.write(js_code)

node_env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
candidates = sorted(glob.glob("/home/ian/.npm/_npx/*/node_modules")) + ["/home/ian/.hermes/hermes-agent/.build/webapp-workspace/node_modules"]
for c in candidates:
    if os.path.isdir(os.path.join(c, "playwright")):
        cur = node_env.get("NODE_PATH") or ""
        node_env["NODE_PATH"] = c + ((":" + cur) if cur else "")
        break

arrows_info = {"verified": 0, "total": 0}
try:
    np = subprocess.run(
        ["node", js_path, BASE, exp_path, SHOT_DIR],
        env=node_env, capture_output=True, text=True, timeout=420,
    )
    if np.returncode != 0:
        report(False, "playwright_run", f"rc={np.returncode} stderr={np.stderr[-400:]}")
    elif not np.stdout.strip():
        report(False, "playwright_run", f"empty stdout stderr={np.stderr[-300:]}")
    else:
        pw = json.loads(np.stdout.strip().splitlines()[-1])
        for res in pw.get("results", []):
            report(res["ok"], "pw_" + res["name"], res["detail"])
        if os.path.isfile(exp_path + ".arrows"):
            with open(exp_path + ".arrows") as af:
                arrows_info = json.load(af)
except Exception as e:
    report(False, "playwright_run", f"err={e}")

# Copy reference + build side-by-side composite via PIL (outside repo).
side_info = ""
try:
    if os.path.isfile("/tmp/wh_mage_full.png"):
        ref_dst = os.path.join(SHOT_DIR, "wh_mage_reference_1440x900.png")
        shutil.copyfile("/tmp/wh_mage_full.png", ref_dst)
        ours_vp = os.path.join(SHOT_DIR, "ours_mage_viewport_1440x900.png")
        if os.path.isfile(ours_vp):
            from PIL import Image, ImageDraw
            ref_im = Image.open(ref_dst).convert("RGB")
            our_im = Image.open(ours_vp).convert("RGB")
            canvas = Image.new("RGB", (ref_im.width + our_im.width, max(ref_im.height, our_im.height) + 36), (24, 26, 31))
            canvas.paste(ref_im, (0, 36))
            canvas.paste(our_im, (ref_im.width, 36))
            d = ImageDraw.Draw(canvas)
            d.text((16, 12), "Wowhead reference (/tmp/wh_mage_full.png)", fill=(232, 233, 236))
            d.text((ref_im.width + 16, 12), "Notthott OUR /talents/mage", fill=(94, 185, 138))
            side_p = os.path.join(SHOT_DIR, "side_by_side_mage.png")
            canvas.save(side_p)
            side_info = f"composite={side_p} ref={ref_dst} dir={SHOT_DIR}"
except Exception as e:
    side_info = f"side_by_side_note={e} dir={SHOT_DIR}"

print("EVIDENCE_SCREENSHOTS " + (side_info or SHOT_DIR), flush=True)
print("ARROWS_PAIRS " + json.dumps(arrows_info), flush=True)

with open(os.path.join(TMP_WORK, "result.json"), "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count, "arrows": arrows_info}, f)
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
    P_COUNT=$((P_COUNT + 1))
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
