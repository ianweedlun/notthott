#!/usr/bin/env bash
# verify_nav_ux.sh — Verify F0 global intent navigation, browse filters, home card
# grid and sitemaps against a live preview server (or EXTERNAL_BASE read-only probe).
#
# Env:
#   PORT          preview port (default 19073). Universal port gate: integer
#                 1024..65535 except 8123 (production refused always, exit 2);
#                 in self-start mode the port must be unbound (`ss -tln`).
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v3_t4a_d9a43fe5 user=notthott host=/var/run/postgresql;
#                 honors NOTTHOTT_DSN when DSN unset). Forced read-only via
#                 PGOPTIONS and DSN options. Read-only SELECT queries only.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only GET-only mode
#                 against an already-running server: no build, no preview spawn,
#                 no non-GET HTTP requests, no browser/impeccable launches.
#                 Pre-fix production fails with explicit `nav_missing` fail lines.
#   SHOT_DIR      screenshot output dir (default /tmp/nav-ux-shots-$PORT).
#   ICONS_DIR     icon sidecar dir (default /home/ian/notthott-icons).
#   MAP_ART_DIR   map art dir (default /home/ian/notthott-maps/zone/art).
#   MODELS_DIR    models dir (default /home/ian/notthott-artifacts/models-71542).
#   PRE_FIX_BASE  pre-fix server for impeccable non-advisory baseline comparison
#                 in self-start mode (default http://127.0.0.1:8123).
#
# Checks (PASS/FAIL lines + SUMMARY pass_count=N fail_count=M; exit 0 iff M == 0):
#   - top-bar omnibar + Search + Classes/Database/Data & API menus + What's new
#     link + footer flat links + 12px floor + SSR JS-off menu links present;
#   - every concrete public surface route in the measured 37-route inventory is
#     linked in nav/footer (ONE click from any page) and GETs 200; every local
#     nav/footer link GETs 200; record detail patterns spot-checked 200;
#   - 22 filter+value combos on /items, /item-sets, /spells match SQL counts and
#     rendered rows are a subset of SQL matches; filter controls on-page; 12
#     invalid params return 400; honest empty state; pagination preserves filters;
#   - home intent card grid counts SQL-exact per kind + statement/kind summary exact;
#   - /sitemap-pages.xml valid XML containing all surface routes (all loc paths 200)
#     and /sitemap HTML linking all surface routes;
#   - (self-start) Playwright at 1440x900 and 390x844 across all 4 nav states +
#     filtered pages: 0 pageerrors, scrollWidth <= innerWidth+1, computed 12px floor,
#     22px row icons, keyboard Enter/Escape menu toggle, JS-off native toggle+nav,
#     screenshots saved; official density CLI 0 breaches; 0 new non-advisory
#     impeccable findings vs pre-fix base.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19073}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_t4a_d9a43fe5 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
PRE_FIX_BASE="${PRE_FIX_BASE:-http://127.0.0.1:8123}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
MAP_ART_DIR="${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}"
MODELS_DIR="${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}"
SHOT_DIR="${SHOT_DIR:-/var/tmp/nav-ux-shots-${PORT}}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

if [[ "$PORT" == "8123" ]] || ! [[ "$PORT" =~ ^[0-9]+$ ]] || [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ]; then
  echo "FAIL refused_port_range port=$PORT (allowed integer 1024-65535 except 8123)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_BASE="${TMPDIR:-/var/tmp}"
TMP_WORK="$(mktemp -d "${TMP_BASE%/}/verify-nav-ux.XXXXXX")"
SERVER_PID=""

cleanup_proc() {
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
  if [[ -n "${TMP_WORK:-}" && -d "${TMP_WORK:-}" ]]; then
    rm -rf "$TMP_WORK"
  fi
}
trap cleanup_proc EXIT INT TERM

IS_EXTERNAL=0
if [[ -n "$EXTERNAL_BASE" ]]; then
  IS_EXTERNAL=1
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
else
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  BASE_URL="http://127.0.0.1:${PORT}"
  mkdir -p "$SHOT_DIR"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "$ICONS_DIR" --map-art-dir "$MAP_ART_DIR" --models-dir "$MODELS_DIR" \
    >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  ready=0
  for _ in $(seq 1 60); do
    if curl -sf -o /dev/null "http://127.0.0.1:${PORT}/health"; then
      ready=1
      break
    fi
    sleep 0.5
  done
  if [[ "$ready" != "1" ]]; then
    echo "FAIL preview_not_ready port=$PORT"
    tail -20 "$TMP_WORK/server.log" || true
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
fi

mkdir -p "$SHOT_DIR"

BASE_URL="$BASE_URL" ROOT="$ROOT" DSN_RO="$DSN_RO" SHOT_DIR="$SHOT_DIR" IS_EXTERNAL="$IS_EXTERNAL" PRE_FIX_BASE="$PRE_FIX_BASE" \
  TMPDIR=/var/tmp PYTHONDONTWRITEBYTECODE=1 /usr/bin/python3 -B - <<'PY'
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
import xml.etree.ElementTree as ET
from bs4 import BeautifulSoup

sys.dont_write_bytecode = True

BASE = os.environ["BASE_URL"].rstrip("/")
ROOT = os.environ["ROOT"]
DSN = os.environ["DSN_RO"]
SHOT_DIR = os.environ["SHOT_DIR"]
IS_EXTERNAL = os.environ["IS_EXTERNAL"] == "1"
PRE_FIX_BASE = os.environ["PRE_FIX_BASE"].rstrip("/")
PSQL_ENV = dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on")

P = 0
F = 0
fail_names = []

def report(ok, name, detail=""):
    global P, F
    if ok:
        P += 1
        print(f"PASS {name} {detail}".rstrip(), flush=True)
    else:
        F += 1
        fail_names.append(name)
        print(f"FAIL {name} {detail}".rstrip(), flush=True)

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None

OPENER = urllib.request.build_opener(NoRedirect)

def get(path_or_url, timeout=40):
    url = path_or_url if path_or_url.startswith("http") else BASE + path_or_url
    req = urllib.request.Request(url, method="GET", headers={"User-Agent": "verify-nav-ux/1.0"})
    try:
        with OPENER.open(req, timeout=timeout) as r:
            body = r.read()
            return r.status, dict(r.headers), body.decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        body = e.read().decode("utf-8", errors="replace")
        return e.code, dict(e.headers), body

def get_external_ok(url):
    for attempt in (1, 2):
        try:
            code, _, _ = get(url, timeout=20)
            return code
        except Exception:
            if attempt == 2:
                return 0
            time.sleep(1)

def sql_out(query, timeout=45):
    full = "set default_transaction_read_only=on; set statement_timeout='30s'; " + query
    r = subprocess.run(["psql", "-q", "-X", "-At", DSN, "-v", "ON_ERROR_STOP=1", "-c", full],
                       capture_output=True, text=True, timeout=timeout, env=PSQL_ENV)
    if r.returncode != 0:
        raise RuntimeError(r.stderr[:300])
    return r.stdout.strip()

def sql_ids(query):
    out = sql_out(f"SELECT entity_id FROM ({query}) _s")
    return set(out.splitlines()) if out else set()

SURFACES = [
    "/", "/ask", "/consumables", "/corrections", "/coverage", "/models/coverage",
    "/diff", "/dungeons", "/embed", "/events", "/item-sets", "/mounts", "/titles",
    "/vendors", "/trainers", "/items", "/spells", "/quests", "/npcs", "/objects",
    "/data-releases", "/data-releases/cookbook", "/reputation", "/search", "/talents",
    "/whats-new", "/zones", "/sitemap",
] + [f"/talents/{s}" for s in ["warrior", "paladin", "hunter", "rogue", "priest", "shaman", "mage", "warlock", "druid"]]

# 1. Nav IA + SSR JS-off menu structure on /
code, hdrs, home_html = get("/")
soup = BeautifulSoup(home_html, "html.parser")
nav_el = soup.find("nav")
nav_links = {}
if nav_el:
    for a in nav_el.find_all("a", href=True):
        nav_links[a["href"]] = a.get_text(strip=True)
footer_links = {}
for a in soup.select("footer a[href]"):
    footer_links[a["href"]] = a.get_text(strip=True)

classes_menu = soup.select_one("details.nav-classes")
db_menu = soup.select_one("details.nav-database")
api_menu = soup.select_one("details.nav-dataapi")
cls_rows = classes_menu.select("a.navclass-row") if classes_menu else []
cls_names = ["Warrior", "Paladin", "Hunter", "Rogue", "Priest", "Shaman", "Mage", "Warlock", "Druid"]
cls_slugs = ["warrior", "paladin", "hunter", "rogue", "priest", "shaman", "mage", "warlock", "druid"]
cls_ok = (
    len(cls_rows) == 9
    and [r.get_text(strip=True) for r in cls_rows] == cls_names
    and [r.get("href") for r in cls_rows] == [f"/talents/{s}" for s in cls_slugs]
    and all(len(r.select("svg")) == 1 for r in cls_rows)
)
report(cls_ok and classes_menu is not None, "nav_classes_menu_9_icon_links",
       f"rows={len(cls_rows)} found={classes_menu is not None}")

grp_titles = [d.get_text(strip=True) for d in db_menu.select(".navgroup-h")] if db_menu else []
db_rows = db_menu.select("a.navrow-link") if db_menu else []
db_icons_ok = all(len(r.select("svg.navrow-ic")) == 1 and r.select_one("svg.navrow-ic").get("width") == "22" for r in db_rows)
report(db_menu is not None and grp_titles == ["Your character", "Combat & loot", "The world", "Professions & services"] and db_icons_ok,
       "nav_database_four_intent_groups_22px_icons",
       f"groups={grp_titles} rows={len(db_rows)} icons22={db_icons_ok}")

api_hrefs = [a.get("href") for a in api_menu.select("a[href]")] if api_menu else []
api_expected = ["/diff", "/data-releases", "/api/v1/openapi.json"]
api_ok = api_menu is not None and all(h in api_hrefs for h in api_expected) and any(h and "SELF-HOST.md" in h for h in api_hrefs)
report(api_ok, "nav_data_api_menu_open_wedge", f"hrefs={api_hrefs}")

top_search = nav_el is not None and any(a.get("href") == "/search" and a.get_text(strip=True) == "Search" for a in nav_el.find_all("a"))
top_wn = nav_el is not None and any(a.get("href") == "/whats-new" for a in nav_el.find_all("a"))
omni_ok = nav_el is not None and nav_el.select_one('[data-omni] form[method="get"][action="/search"]') is not None
report(top_search and top_wn and omni_ok and footer_links.get("/sitemap") is not None,
       "topbar_and_footer_skeleton_js_off_ssr",
       f"search={top_search} whats_new={top_wn} omni={omni_ok} footer_links={len(footer_links)}")

nav_missing = not (cls_ok and db_menu is not None and api_ok and omni_ok)
if IS_EXTERNAL and nav_missing:
    report(False, "nav_missing", "EXTERNAL_BASE lacks F0 intent menus (nav_missing signature)")

# 2. Reachability + link 200s (skip heavy sweeps on pre-fix external once nav_missing recorded)
if not (IS_EXTERNAL and nav_missing):
    missing_nav_footer = [s for s in SURFACES if s not in nav_links and s not in footer_links]
    statuses_bad = []
    for s in SURFACES:
        sc, _, _ = get(s)
        if sc != 200:
            statuses_bad.append((s, sc))
    report(not missing_nav_footer and not statuses_bad,
           f"routes_one_click_nav_footer_200 count={len(SURFACES)-len(missing_nav_footer)}/{len(SURFACES)}",
           f"missing_links={missing_nav_footer} non200={statuses_bad}")

    # Every local nav and footer link on / and /items returns direct 200.
    local_hrefs = set()
    for a in soup.select("nav a[href], footer a[href]"):
        h = a["href"]
        if h.startswith("/"):
            local_hrefs.add(urllib.parse.urlsplit(h).path)
    ic, _, ihtml = get("/items")
    isoup = BeautifulSoup(ihtml, "html.parser")
    for a in isoup.select("nav a[href], footer a[href]"):
        h = a["href"]
        if h.startswith("/"):
            local_hrefs.add(urllib.parse.urlsplit(h).path)
    bad_local = []
    for h in sorted(local_hrefs):
        sc, _, _ = get(h)
        if sc != 200:
            bad_local.append((h, sc))
    report(not bad_local, "all_local_nav_footer_links_200", f"checked={len(local_hrefs)} bad={bad_local}")

    ext_href = next((a["href"] for a in soup.select("nav a[href]") if a["href"].startswith("https://")), None)
    ext_code = get_external_ok(ext_href) if ext_href else 0
    report(ext_code == 200, "external_self_host_link_200", f"url={ext_href} status={ext_code}")

    # Record detail route patterns from inventory: sample real detail links from
    # each live index page and assert they GET 200 (never hardcodes IDs).
    detail_prefixes = [("/items", "/items/"), ("/spells", "/spells/"), ("/quests", "/quests/"),
                       ("/npcs", "/npcs/"), ("/objects", "/objects/"), ("/item-sets", "/item-sets/"),
                       ("/mounts", "/mounts/"), ("/titles", "/titles/"), ("/zones", "/zones/"),
                       ("/events", "/events/"), ("/vendors", "/vendors/"), ("/trainers", "/trainers/"),
                       ("/reputation", "/factions/"), ("/dungeons", "/dungeons/")]
    detail_bad = []
    detail_ok_n = 0
    for idx_path, pref in detail_prefixes:
        _, _, ih = get(idx_path)
        cand = sorted({a["href"] for a in BeautifulSoup(ih, "html.parser").find_all("a", href=True)
                       if a["href"].startswith(pref) and a["href"][len(pref):].isdigit()})
        if not cand:
            detail_bad.append((idx_path, "no_detail_links"))
            continue
        sc, _, _ = get(cand[0])
        if sc == 200:
            detail_ok_n += 1
        else:
            detail_bad.append((cand[0], sc))
    report(not detail_bad and detail_ok_n == len(detail_prefixes), "record_detail_patterns_spotcheck_200",
           f"ok={detail_ok_n}/{len(detail_prefixes)} bad={detail_bad}")

# 3. Filter controls + SQL parity (22 combos) + 400-on-invalid + empty + pagination
def prop_sel(kind, prop, cond):
    return f"SELECT entity_id FROM v_field_provenance WHERE kind='{kind}' AND property='{prop}'" + (" AND " + cond if cond else "")

filter_cases = [
    ("/items?class=4", [prop_sel('item_detail', 'class_id', "(value_json #>> '{}')::int = 4")]),
    ("/items?class=2", [prop_sel('item_detail', 'class_id', "(value_json #>> '{}')::int = 2")]),
    ("/items?class=4&subclass=1", [
        prop_sel('item_detail', 'class_id', "(value_json #>> '{}')::int = 4"),
        prop_sel('item_detail', 'subclass_id', "(value_json #>> '{}')::int = 1")]),
    ("/items?subclass=7", [prop_sel('item_detail', 'subclass_id', "(value_json #>> '{}')::int = 7")]),
    ("/items?required_level_min=40", [prop_sel('item', 'required_level', "(value_json #>> '{}')::int >= 40")]),
    ("/items?required_level_min=20&required_level_max=40", [
        prop_sel('item', 'required_level', "(value_json #>> '{}')::int >= 20"),
        prop_sel('item', 'required_level', "(value_json #>> '{}')::int <= 40")]),
    ("/items?quality=3&class=4", [
        prop_sel('item', 'quality', "(value_json #>> '{}') = '3'"),
        prop_sel('item_detail', 'class_id', "(value_json #>> '{}')::int = 4")]),
    ("/items?class=99", [prop_sel('item_detail', 'class_id', "(value_json #>> '{}') = '99'")]),
]
for slug, bit in [("warrior", 1), ("paladin", 2), ("hunter", 4), ("rogue", 8), ("priest", 16), ("shaman", 64), ("mage", 128), ("warlock", 256), ("druid", 1024)]:
    q = (f"WITH mi AS MATERIALIZED (SELECT s.entity_id AS set_id, (ac.value_json #>> '{{}}') AS mask "
         f"FROM public.v_field_provenance s CROSS JOIN LATERAL jsonb_array_elements("
         f"CASE WHEN jsonb_typeof(s.value_json)='array' THEN s.value_json ELSE '[]'::jsonb END) mem "
         f"JOIN public.v_field_provenance ac ON ac.kind='item' AND ac.entity_id=(mem #>> '{{id}}') AND ac.property='allowable_class' "
         f"WHERE s.kind='item_set' AND s.property='members') SELECT DISTINCT set_id AS entity_id FROM mi WHERE mask='{bit}'")
    filter_cases.append((f"/item-sets?class={slug}", q))
filter_cases += [
    ("/spells?power=Mana", [prop_sel('spell', 'power_cost', "substring(value_json #>> '{}' from '^[0-9]+%? ([A-Za-z]+)') = 'Mana'")]),
    ("/spells?power=Rage", [prop_sel('spell', 'power_cost', "substring(value_json #>> '{}' from '^[0-9]+%? ([A-Za-z]+)') = 'Rage'")]),
    ("/spells?power=Focus", [prop_sel('spell', 'power_cost', "substring(value_json #>> '{}' from '^[0-9]+%? ([A-Za-z]+)') = 'Focus'")]),
    ("/spells?power=Mana&rank=2", [
        prop_sel('spell', 'power_cost', "substring(value_json #>> '{}' from '^[0-9]+%? ([A-Za-z]+)') = 'Mana'"),
        prop_sel('spell', 'subtext', "(value_json #>> '{}') = 'Rank 2'")]),
    ("/spells?rank=1", [prop_sel('spell', 'subtext', "(value_json #>> '{}') = 'Rank 1'")]),
]

def parse_total(html):
    m = re.search(r"of <strong>([0-9,]+)</strong>", html)
    if m:
        return int(m.group(1).replace(",", ""))
    m = re.search(r"<strong>([0-9,]+)</strong>\s*results matching", html)
    if m:
        return int(m.group(1).replace(",", ""))
    return None

parity_fail = []
for path, br in filter_cases:
    if isinstance(br, str):
        q = br
    else:
        q = "(" + " INTERSECT ".join(f"({b})" for b in br) + ")"
    try:
        ids = sql_ids(q)
    except Exception as e:
        parity_fail.append((path, "sql_error", str(e)[:80]))
        continue
    sc, _, h = get(path, timeout=60)
    got = parse_total(h)
    ps = BeautifulSoup(h, "html.parser")
    row_ids = set()
    for a in ps.select("ul.results li a[href]"):
        m = re.match(r"^/(?:items|spells|item-sets)/([^/?#]+)$", a["href"])
        if m:
            row_ids.add(m.group(1))
    if not (sc == 200 and got == len(ids) and row_ids.issubset(ids)):
        parity_fail.append((path, f"http={sc} page={got} sql={len(ids)} subset={row_ids.issubset(ids)}"))

report(not parity_fail and len(filter_cases) >= 10, "filters_sql_parity_combos",
       f"pass={len(filter_cases)-len(parity_fail)}/{len(filter_cases)} fails={parity_fail}")

ctrl_expect = {
    "/items": ["select[name=class]", "select[name=subclass]", "input[name=required_level_min]", "input[name=required_level_max]"],
    "/item-sets": ["select[name=class]"],
    "/spells": ["select[name=power]", "select[name=rank]"],
}
missing_ctrl = []
for u, sels in ctrl_expect.items():
    _, _, h = get(u)
    ds = BeautifulSoup(h, "html.parser")
    for s in sels:
        if not ds.select_one(f"form.bfilters {s}"):
            missing_ctrl.append(f"{u}:{s}")
report(not missing_ctrl, "filters_on_page_bfilters_controls", f"missing={missing_ctrl}")

bad400 = [
    "/items?class=abc", "/items?class=-1", "/items?subclass=xyz", "/items?required_level_min=-3",
    "/items?required_level_max=abc", "/item-sets?class=bogus", "/item-sets?class=999",
    "/item-sets?class=-1", "/spells?power=Bogus", "/spells?rank=abc", "/spells?rank=-1",
    "/spells?power=Focus&rank=-2",
]
bad400_status = []
for u in bad400:
    sc_b, _, _ = get(u)
    if sc_b != 400:
        bad400_status.append((u, sc_b))
report(not bad400_status and len(bad400) >= 12, "filters_400_on_invalid", f"checked={len(bad400)} bad={bad400_status}")

_, _, eh = get("/items?class=99")
empty_ok = "0</strong> results matching these filters" in eh or "0 results matching these filters" in eh
_, _, ph = get("/items?class=4")
pg_next = None
for a in BeautifulSoup(ph, "html.parser").find_all("a", href=True):
    qs = urllib.parse.parse_qs(urllib.parse.urlsplit(a["href"]).query)
    if qs.get("page") == ["2"]:
        pg_next = a["href"]
        break
pg_ok = pg_next is not None and "class=4" in pg_next
report(empty_ok and pg_ok, "filters_honest_empty_and_pagination_keeps_params", f"empty={empty_ok} next={pg_next}")

# 4. Home card-grid counts: curated primaries + their stated SQL rules
#    (front-page counts honesty, ruling 2026-12-29; mirrors the home surface's
#    curatedCountsSQL in head/internal/surfaces/home/curated.go). Kinds without
#    a curation rule keep the raw public.entities count check.
if not (IS_EXTERNAL and nav_missing):
    cards = soup.select(".intent-card")
    groups = soup.select("section.kinds .intent-group")
    counted = soup.select(".intent-card .icount[data-count-kind]")
    zone_excl = "('Alterac Valley','Arathi Basin','Warsong Gulch','Darnassus','Ironforge','Orgrimmar','Stormwind City','Thunder Bluff','Undercity')"
    marker_rule = ("name <> '' AND name NOT ILIKE '%[PH]%' AND name NOT ILIKE '%[DNT]%'"
                   " AND name NOT ILIKE '%TEST%' AND name NOT ILIKE '%DEPRECATED%'"
                   " AND name NOT ILIKE '%***On Map Dungeon***%'")
    def _rank_pinned(kind, extra):
        return ("SELECT count(*) FROM (SELECT DISTINCT ON (s.entity_id) s.value_json #>> '{}' AS name"
                " FROM public.statements s WHERE s.kind='" + kind + "' AND s.property='name'"
                " ORDER BY s.entity_id, s.rank DESC, s.guid) n WHERE " + extra)
    curated_sql = {
        "zone": ("SELECT count(*) FROM (SELECT s.entity_id,"
                 " MIN(s.value_json #>> '{}') FILTER (WHERE s.property='name') AS name,"
                 " MIN(s.value_json #>> '{}') FILTER (WHERE s.property='parent_area_id') AS parent,"
                 " MIN(s.value_json #>> '{}') FILTER (WHERE s.property='uimap_id') AS uimap"
                 " FROM public.statements s WHERE s.kind='zone'"
                 " AND s.property IN ('name','parent_area_id','uimap_id') GROUP BY s.entity_id) z"
                 " WHERE COALESCE(z.name,'') <> '' AND z.parent='0' AND COALESCE(z.uimap,'') <> ''"
                 " AND z.name NOT IN " + zone_excl),
        "faction": ("SELECT count(*) FROM (SELECT s.entity_id,"
                    " MIN(s.value_json #>> '{}') FILTER (WHERE s.property='name') AS name,"
                    " MIN(s.value_json #>> '{}') FILTER (WHERE s.property='reputation_index') AS rep"
                    " FROM public.statements s WHERE s.kind='faction'"
                    " AND s.property IN ('name','reputation_index') GROUP BY s.entity_id) f"
                    " WHERE COALESCE(f.name,'') <> '' AND f.rep ~ '^[0-9]+$' AND f.rep::int > 0"
                    " AND f.name <> 'DNT Test Reputation'"),
        "item": _rank_pinned("item", marker_rule),
        "spell": _rank_pinned("spell", marker_rule),
        "title": _rank_pinned("title", "name <> '' AND name <> '[DNT] Test %s'"),
        "mount": _rank_pinned("mount", "name <> ''"),
        "holiday": ("SELECT count(DISTINCT s.value_json #>> '{}') FROM public.statements s"
                    " WHERE s.kind='holiday' AND s.property='name' AND s.value_json #>> '{}' <> ''"),
        "dungeon": _rank_pinned("dungeon", "name <> ''"),
    }
    count_bad = []
    kind_cache = {}
    curated_cache = {}
    for el in counted:
        k = el.get("data-count-kind")
        if k in curated_sql:
            if k not in curated_cache:
                curated_cache[k] = int(sql_out(curated_sql[k]).splitlines()[-1])
            want = curated_cache[k]
        else:
            if k not in kind_cache:
                kind_cache[k] = int(sql_out("SELECT count(*) FROM public.entities WHERE kind='" + k + "'").splitlines()[-1])
            want = kind_cache[k]
        txt = el.get_text(strip=True)
        num = int(txt.replace(",", "")) if txt.replace(",", "").isdigit() else None
        if num != want:
            count_bad.append((k, txt, want))
    # Scope chips: every curated primary carries a closed disclosure chip with
    # the raw client row figure; the talents card carries its Classic Era note.
    scope_bad = []
    for el in soup.select("details.iscope[data-scope-kind]"):
        k = el.get("data-scope-kind")
        if el.has_attr("open"):
            scope_bad.append((k, "open"))
            continue
        body_txt = el.get_text(" ", strip=True)
        if k in curated_sql:
            raw = kind_cache.get(k) or int(sql_out("SELECT count(*) FROM public.entities WHERE kind='" + k + "'").splitlines()[-1])
            if f"{raw:,}" not in body_txt:
                scope_bad.append((k, f"raw {raw:,} not disclosed"))
        elif k == "talent" and "Classic Era data in the held export" not in body_txt:
            scope_bad.append((k, "missing Classic Era note"))
    for k in curated_sql:
        if not soup.select(f"details.iscope[data-scope-kind='{k}']"):
            scope_bad.append((k, "missing scope chip"))
    bstats = soup.select_one("p.bstats")
    stmt_ok = False
    kinds_ok = False
    if bstats:
        stmt_sql = int(sql_out("SELECT count(*) FROM public.statements").splitlines()[-1])
        kinds_sql = int(sql_out("SELECT count(DISTINCT kind) FROM public.entities").splitlines()[-1])
        stmt_ok = int(bstats.get("data-statements", "0")) == stmt_sql
        kinds_ok = int(bstats.get("data-kinds", "0")) == kinds_sql
    report(len(groups) == 4 and len(cards) >= 15 and len(counted) >= 12 and not count_bad and not scope_bad and stmt_ok and kinds_ok,
           "home_intent_card_grid_counts_sql_exact",
           f"groups={len(groups)} cards={len(cards)} counted={len(counted)} count_bad={count_bad} scope_bad={scope_bad} stmt_ok={stmt_ok} kinds_ok={kinds_ok}")

    # 5. Sitemaps
    sc, ch, xml_body = get("/sitemap-pages.xml")
    xml_paths = set()
    xml_parse_ok = False
    if sc == 200:
        try:
            # Parsing our own local server's generated static sitemap (no DTDs,
            # no external entities fetched by stdlib ElementTree).
            root = ET.fromstring(xml_body)
            for el in root.iter():
                if el.tag.endswith("loc") and el.text:
                    xml_paths.add(urllib.parse.urlsplit(el.text).path)
            xml_parse_ok = True
        except Exception:
            xml_parse_ok = False
    missing_in_xml = [s for s in SURFACES if s not in xml_paths]
    xml_non200 = []
    for p in sorted(xml_paths):
        if p == "/sitemap-pages.xml":
            continue
        sc2, _, _ = get(p)
        if sc2 != 200:
            xml_non200.append((p, sc2))
    report(sc == 200 and "xml" in ch.get("Content-Type", "") and xml_parse_ok and not missing_in_xml and not xml_non200,
           "sitemap_xml_contains_all_routes_200",
           f"count={len(xml_paths)} missing={missing_in_xml} non200={xml_non200}")

    sc_s, _, sm_html = get("/sitemap")
    sm_soup = BeautifulSoup(sm_html, "html.parser")
    sm_hrefs = {a["href"] for a in sm_soup.find_all("a", href=True)}
    sm_missing = [s for s in SURFACES if s not in sm_hrefs]
    report(sc_s == 200 and "/sitemap-pages.xml" in sm_hrefs and not sm_missing,
           "sitemap_html_lists_all_routes",
           f"status={sc_s} missing={sm_missing}")

# 6. Playwright browser gates (self-start only)
if not IS_EXTERNAL:
    pw_errors = []
    pw_checks = {}
    shots_before = set(os.listdir(SHOT_DIR))
    pw_prof = None
    browser = None
    try:
        from playwright.sync_api import sync_playwright
        chrome_path = "/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome"
        # Fresh per-run Chromium profile on a short ext4 TMPDIR: concurrent
        # worktree previews contend on SingletonLock/SingletonSocket and the
        # browser dies with TargetClosedError at Page.screenshot (reproduced on
        # clean base). /tmp is tmpfs and nearly full; /var/tmp is ext4.
        pw_prof = tempfile.mkdtemp(prefix="pw-nav-", dir="/var/tmp")
        with sync_playwright() as p:
            browser = p.chromium.launch(executable_path=chrome_path,
                                       args=["--no-sandbox", "--disable-dev-shm-usage"],
                                       env={**os.environ, "TMPDIR": pw_prof})
            for w, h in [(1440, 900), (390, 844)]:
                ctx = browser.new_context(viewport={"width": w, "height": h})
                pg = ctx.new_page()
                perrs = []
                pg.on("pageerror", lambda e, lst=perrs: lst.append(str(e)))
                for page_path, tag in [("/", "home"), ("/items", "items"), ("/item-sets", "itemsets"), ("/spells", "spells"), ("/sitemap", "sitemap")]:
                    pg.goto(BASE + page_path, wait_until="domcontentloaded")
                    pg.wait_for_timeout(200)
                    res = pg.evaluate("""() => {
                        const out = {sw: document.documentElement.scrollWidth, iw: window.innerWidth, small: []};
                        document.querySelectorAll('nav, footer, form.bfilters, .intent-grid').forEach(root => {
                            root.querySelectorAll('a, span, summary, label, select, input, button').forEach(e => {
                                const r = e.getBoundingClientRect();
                                if (r.width === 0 && r.height === 0) return;
                                const tag = e.tagName;
                                const leaf = e.children.length === 0 || ['SELECT','INPUT','SUMMARY','BUTTON'].includes(tag);
                                if (!leaf) return;
                                const txt = e.innerText || e.getAttribute('aria-label') || '';
                                if (!txt.trim()) return;
                                const fs = parseFloat(getComputedStyle(e).fontSize);
                                if (fs < 12) out.small.push([tag, e.getAttribute('class') || '', fs, txt.trim().slice(0, 20)]);
                            });
                        });
                        return out;
                    }""")
                    key = (w, tag, "default")
                    pw_checks[key] = (res["sw"] <= res["iw"] + 1, len(res["small"]), res["small"][:3])
                    if page_path in ("/", "/items"):
                        for mname in ["classes", "database", "dataapi"]:
                            pg.evaluate("""(m) => {
                                document.querySelectorAll('details.navmenu').forEach(d => d.open = false);
                                const el = document.querySelector(`details[data-nav-menu="${m}"]`);
                                if (el) el.open = true;
                            }""", mname)
                            pg.wait_for_timeout(120)
                            mres = pg.evaluate("""() => {
                                const out = {sw: document.documentElement.scrollWidth, iw: window.innerWidth, small: 0, badIcon: 0, iconN: 0};
                                document.querySelectorAll('details.navmenu[open] a, details.navmenu[open] span, details.navmenu[open] div.navgroup-h').forEach(e => {
                                    const r = e.getBoundingClientRect();
                                    if ((r.width === 0 && r.height === 0) || !e.innerText.trim()) return;
                                    if (parseFloat(getComputedStyle(e).fontSize) < 12) out.small++;
                                });
                                document.querySelectorAll('details.nav-database[open] svg.navrow-ic').forEach(s => {
                                    const r = s.getBoundingClientRect();
                                    if (r.width === 0) return;
                                    out.iconN++;
                                    if (Math.abs(r.width - 22) > 0.5) out.badIcon++;
                                });
                                return out;
                            }""")
                            pw_checks[(w, tag, mname)] = (mres["sw"] <= mres["iw"] + 1 and mres["small"] == 0, mres["badIcon"], mres["iconN"])
                            pg.screenshot(path=os.path.join(SHOT_DIR, f"{w}_{tag}_menu_{mname}.png"), full_page=False)
                    else:
                        pg.screenshot(path=os.path.join(SHOT_DIR, f"{w}_{tag}_default.png"), full_page=False)
                    if page_path in ("/", "/items"):
                        pg.screenshot(path=os.path.join(SHOT_DIR, f"{w}_{tag}_nav_default.png"), full_page=False)
                    pg.evaluate("() => { document.querySelectorAll('details.navmenu').forEach(d => d.open = false); }")

                for fpath, ftag in [("/items?class=4&required_level_min=20", "items_filtered"),
                                    ("/item-sets?class=warrior", "itemsets_filtered"),
                                    ("/spells?power=Mana", "spells_filtered")]:
                    pg.goto(BASE + fpath, wait_until="domcontentloaded")
                    pg.wait_for_timeout(200)
                    pg.screenshot(path=os.path.join(SHOT_DIR, f"{w}_{ftag}.png"), full_page=False)
                    sw_ok = pg.evaluate("() => document.documentElement.scrollWidth <= window.innerWidth + 1")
                    pw_checks[(w, ftag, "filter")] = (sw_ok, 0, [])
                pw_errors.extend(perrs)
                ctx.close()

            # Keyboard toggle test (Enter opens, Escape closes and restores focus)
            kctx = browser.new_context(viewport={"width": 1440, "height": 900})
            kpg = kctx.new_page()
            kpg.goto(BASE + "/", wait_until="domcontentloaded")
            kpg.focus('details[data-nav-menu="classes"] summary')
            kpg.keyboard.press("Enter")
            kpg.wait_for_timeout(100)
            opened_k = kpg.evaluate("() => document.querySelector('details[data-nav-menu=\"classes\"]').open")
            kpg.keyboard.press("Escape")
            kpg.wait_for_timeout(100)
            closed_k = kpg.evaluate("() => !document.querySelector('details[data-nav-menu=\"classes\"]').open && document.activeElement && document.activeElement.tagName === 'SUMMARY'")
            kctx.close()

            # JS-off native menu toggle + plain link navigation
            jctx = browser.new_context(viewport={"width": 1440, "height": 900}, java_script_enabled=False)
            jpg = jctx.new_page()
            jpg.goto(BASE + "/", wait_until="domcontentloaded")
            js_links_dom = jpg.locator('details.nav-database .navrow-link').count()
            jpg.click('details[data-nav-menu="database"] summary')
            jpg.click('details.nav-database .navrow-link[href="/quests"]')
            jpg.wait_for_load_state("domcontentloaded")
            js_off_ok = jpg.url.rstrip("/").endswith("/quests") and js_links_dom >= 15
            jctx.close()
            browser.close()
            browser = None

        floor_fails = []
        for k, v in pw_checks.items():
            ok_flag, m, info = v
            small_bad = len(info) if isinstance(info, list) else 0
            if not ok_flag or small_bad > 0 or (isinstance(m, int) and m > 0 and k[2] != "default"):
                floor_fails.append((k, v))
        report(not floor_fails, "playwright_scrollwidth_12px_floor_and_22px_icons",
               f"states={len(pw_checks)} fails={floor_fails[:5]} shots_dir={SHOT_DIR}")
        report(len(pw_errors) == 0, "playwright_zero_pageerrors", f"count={len(pw_errors)} sample={pw_errors[:3]}")
        report(opened_k and closed_k, "keyboard_enter_escape_menu_toggle", f"opened={opened_k} esc_closed={closed_k}")
        report(js_off_ok, "js_off_native_menu_and_plain_links", f"links_in_dom={js_links_dom}")
    except Exception as e:
        report(False, "playwright_exception", repr(e)[:300])
    finally:
        if browser is not None:
            try:
                browser.close()
            except Exception:
                pass
        if pw_prof:
            shutil.rmtree(pw_prof, ignore_errors=True)

    # 7. Official density CLI + impeccable new non-advisory vs pre-fix
    dens = subprocess.run(["/usr/bin/python3", "-B", os.path.join(ROOT, "toolkit", "scripts", "density_budget.py"),
                           "--base", BASE, "--budget", os.path.join(ROOT, "toolkit", "density-budget.json")],
                          capture_output=True, text=True, timeout=180)
    breach_lines = [ln for ln in dens.stdout.splitlines() if "BREACH" in ln]
    report(dens.returncode == 0 and not breach_lines, "density_cli_zero_breaches",
           f"exit={dens.returncode} breaches={len(breach_lines)} {breach_lines[:2]}")

    imp_candidates = [
        "/home/ian/.hermes/profiles/bender/skills/creative/impeccable/scripts/impeccable",
        "/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable",
    ]
    imp_bin = next((p for p in imp_candidates if os.path.exists(p)), None)
    if not imp_bin:
        report(False, "impeccable_binary_found", "not found")
    else:
        os.makedirs("/var/tmp/imp-tmp", exist_ok=True)
        imp_env = dict(os.environ, TMPDIR="/var/tmp/imp-tmp", PYTHONDONTWRITEBYTECODE="1")
        new_imp = []
        imp_err = []
        for page in ["/", "/items", "/item-sets", "/spells"]:
            for vp in ["1440x900", "390x844"]:
                def run_imp(base_u):
                    r = subprocess.run([imp_bin, "detect", base_u + page, "--json", "--viewport", vp],
                                       env=imp_env, capture_output=True, text=True, timeout=180)
                    data = json.loads(r.stdout or "[]")
                    if isinstance(data, dict):
                        data = data.get("findings", [])
                    return [f for f in data if not (f.get("advisory") is True or f.get("severity") == "advisory")]
                try:
                    pre = run_imp(PRE_FIX_BASE)
                    cur = run_imp(BASE)
                    pre_rules = {}
                    for f in pre:
                        rn = f.get("rule") or f.get("antipattern") or f.get("id") or str(sorted(f.items())[:2])
                        pre_rules[rn] = pre_rules.get(rn, 0) + 1
                    new_here = []
                    for f in cur:
                        rn = f.get("rule") or f.get("antipattern") or f.get("id") or str(sorted(f.items())[:2])
                        if pre_rules.get(rn, 0) > 0:
                            pre_rules[rn] -= 1
                        else:
                            new_here.append(rn)
                    if new_here:
                        new_imp.append((page, vp, new_here))
                except Exception as e:
                    imp_err.append(f"{page} {vp} {e}")
        report(not new_imp and not imp_err, "impeccable_zero_new_non_advisory_findings",
               f"new_non_advisory={sum(len(x[2]) for x in new_imp)} detail={new_imp[:2]} errs={imp_err[:2]}")

print(f"SUMMARY pass_count={P} fail_count={F}")
sys.exit(0 if F == 0 else 1)
PY

PY_RC=$?

cleanup_proc

if [[ "$IS_EXTERNAL" == "0" ]]; then
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL preview_port_not_released port=$PORT"
    exit 1
  fi
fi

echo "SHOT_DIR=$SHOT_DIR"
exit "$PY_RC"
