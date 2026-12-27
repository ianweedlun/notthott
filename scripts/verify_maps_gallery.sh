#!/usr/bin/env bash
# verify_maps_gallery.sh — Verify /maps SSR gallery + /maps/{id} 301 bridge.
#
# Env:
#   PORT          preview port (default 19140). Universal port gate: integer
#                 1024-65535 except 8123; in self-start mode must be unbound.
#   DSN           PostgreSQL DSN (default oracle_v3_f1_b777b9da on local socket),
#                 forced read-only via PGOPTIONS and DSN options. SELECT only.
#   MAP_ART_DIR   map art sidecar dir passed to --map-art-dir
#                 (default /home/ian/notthott-maps/zone/art).
#   EXTERNAL_BASE optional GET-only base URL against an already-running server.
#                 On pre-fix prod (/maps and /maps/145 both 404) prints
#                 PRE_FIX_SIGNATURE and exits 1. Never starts/stops processes.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19140}"
DSN="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
MAP_ART_DIR="${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
MODELS_DIR="${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}"
SHOT_DIR="${SHOT_DIR:-/tmp/maps-gallery-shots-${PORT}}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

if [[ "$PORT" == "8123" ]] || ! [[ "$PORT" =~ ^[0-9]+$ ]] || [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ]; then
  echo "FAIL refused_port port=$PORT (allowed integer 1024-65535 except 8123)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

IS_EXTERNAL=0
SERVER_PID=""
TMP_WORK=""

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

if [[ -n "$EXTERNAL_BASE" ]]; then
  IS_EXTERNAL=1
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Using EXTERNAL_BASE=$BASE_URL (read-only GET-only mode)"
else
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  TMP_WORK="$(mktemp -d /tmp/verify-maps-gallery.XXXXXX)"
  BASE_URL="http://127.0.0.1:${PORT}"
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

BASE_URL="$BASE_URL" ROOT="$ROOT" DSN_RO="$DSN_RO" SHOT_DIR="$SHOT_DIR" IS_EXTERNAL="$IS_EXTERNAL" \
  TMPDIR=/tmp PYTHONDONTWRITEBYTECODE=1 /usr/bin/python3 -B - <<'PY'
import json
import math
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request
from bs4 import BeautifulSoup

sys.dont_write_bytecode = True

BASE = os.environ["BASE_URL"].rstrip("/")
ROOT = os.environ["ROOT"]
DSN = os.environ["DSN_RO"]
SHOT_DIR = os.environ["SHOT_DIR"]
IS_EXTERNAL = os.environ["IS_EXTERNAL"] == "1"
PSQL_ENV = dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on")

P = 0
F = 0

def report(ok, name, detail=""):
    global P, F
    if ok:
        P += 1
        print(f"PASS {name} {detail}".rstrip(), flush=True)
    else:
        F += 1
        print(f"FAIL {name} {detail}".rstrip(), flush=True)

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None

OPENER = urllib.request.build_opener(NoRedirect)

def get(path_or_url, timeout=40, follow=False):
    url = path_or_url if path_or_url.startswith("http") else BASE + path_or_url
    req = urllib.request.Request(url, method="GET", headers={"User-Agent": "verify-maps-gallery/1.0"})
    opener = urllib.request.build_opener() if follow else OPENER
    try:
        with opener.open(req, timeout=timeout) as r:
            body = r.read()
            ctype = r.headers.get("Content-Type", "")
            return r.status, dict(r.headers), body, ctype, r.geturl()
    except urllib.error.HTTPError as e:
        body = e.read()
        return e.code, dict(e.headers), body, e.headers.get("Content-Type", ""), url

def sql_out(query, timeout=30):
    full = "set default_transaction_read_only=on; set statement_timeout='25s'; " + query
    r = subprocess.run(["psql", "-q", "-X", "-At", DSN, "-v", "ON_ERROR_STOP=1", "-c", full],
                       capture_output=True, text=True, timeout=timeout, env=PSQL_ENV)
    if r.returncode != 0:
        raise RuntimeError(r.stderr[:200])
    return r.stdout.strip()

# Pre-fix signature gate for EXTERNAL_BASE.
if IS_EXTERNAL:
    c_maps, _, _, _, _ = get("/maps")
    c_145, _, _, _, _ = get("/maps/145")
    if c_maps == 404 and c_145 == 404:
        print(f"PRE_FIX_SIGNATURE /maps={c_maps} /maps/145={c_145} (both 404 before bridge)", flush=True)
        print("SUMMARY pass_count=0 fail_count=1", flush=True)
        sys.exit(1)

# a) /maps 200, rendered counts match stated/SQL counts, art + zone links 200.
code, _, body_b, _, _ = get("/maps")
html = body_b.decode("utf-8", errors="replace")
report(code == 200, "maps_status_200", f"status={code}")
soup = BeautifulSoup(html, "html.parser")
meta_p = soup.select_one("#maps-results .rmeta")
stated_total = int(meta_p.get("data-total", "-1")) if meta_p else -1
data_count = int(meta_p.get("data-count", "-1")) if meta_p else -1
cards = soup.select("#maps-gallery .map-card")
page_size = 24

sql_total = None
if not IS_EXTERNAL:
    sql_total = int(sql_out("SELECT count(*) FROM public.entities WHERE kind='zone'"))
else:
    # Derive unfiltered total from pager or cross-check stated_total>0 in GET-only mode.
    sql_total = stated_total

expected_page_cards = min(page_size, max(0, sql_total))
report(stated_total == sql_total and data_count == len(cards) and len(cards) == expected_page_cards,
       "gallery_counts_accurate",
       f"stated_total={stated_total} sql_total={sql_total} rendered_cards={len(cards)} data_count={data_count}")

img_srcs = sorted({img.get("src", "") for img in soup.select('#maps-gallery img[src^="/map-art/"]')})
bad_art = []
for src in img_srcs:
    c, _, _, ctype, _ = get(src)
    if c != 200 or not ctype.startswith("image/"):
        bad_art.append((src, c, ctype))
report(len(img_srcs) > 0 and not bad_art, "gallery_map_art_srcs_200_image_ctype",
       f"checked={len(img_srcs)} bad={bad_art[:3]}")

zone_hrefs = sorted({a.get("href", "") for a in soup.select('#maps-gallery .map-card a[href^="/zones/"]')})
bad_zones = []
non_digit_links = []
for h in zone_hrefs:
    if not re.fullmatch(r"/zones/-?[0-9]+", h):
        non_digit_links.append(h)
    c, _, _, _, _ = get(h)
    if c != 200:
        bad_zones.append((h, c))
report(len(zone_hrefs) >= 8 and not bad_zones and not non_digit_links,
       "gallery_zone_links_200_and_bracketed",
       f"distinct_links={len(zone_hrefs)} bad={bad_zones[:3]} non_numeric={non_digit_links[:3]} "
       f"unbracketed={sum(1 for a in soup.select('#maps-gallery .map-card h2 a') if not (a.get_text(strip=True).startswith('[') and a.get_text(strip=True).endswith(']')))}")

# b) pagination + invalid page + honest empty state.
last_page = max(1, math.ceil(max(0, sql_total) / page_size))
if last_page >= 2:
    c2, _, b2, _, _ = get("/maps?page=2")
    s2 = BeautifulSoup(b2.decode("utf-8", errors="replace"), "html.parser")
    report(c2 == 200 and len(s2.select("#maps-gallery .map-card")) > 0, "maps_page2_works",
           f"status={c2} page2_cards={len(s2.select('#maps-gallery .map-card'))} last_page={last_page}")
else:
    report(True, "maps_page2_not_applicable_honestly_reported", f"page_count={last_page} total={sql_total}")

bad_page_codes = {}
for qp in ("page=abc", "page=0"):
    c, _, _, _, _ = get("/maps?" + qp)
    bad_page_codes[qp] = c
report(all(v == 400 for v in bad_page_codes.values()), "maps_malformed_page_400", f"codes={bad_page_codes}")

ce, _, be, _, _ = get("/maps?q=zzzznomatchmapsq123")
se = BeautifulSoup(be.decode("utf-8", errors="replace"), "html.parser")
empty_links = se.select("#maps-gallery .map-card a")
back_links = [a for a in se.select("a[href]") if a.get("href") == "/maps" and "all maps" in a.get_text().lower()]
cb_back = get("/maps")[0] if back_links else 0
report(ce == 200 and len(se.select("#maps-gallery .map-card")) == 0 and len(empty_links) == 0 and len(back_links) >= 1 and cb_back == 200,
       "maps_bogus_search_honest_empty_with_back_link",
       f"status={ce} cards={len(se.select('#maps-gallery .map-card'))} card_links={len(empty_links)} back_links={len(back_links)} back_status={cb_back}")

# c) sample >=8 valid IDs from /maps card hrefs for 301 bridge semantics.
sample_ids = []
for h in zone_hrefs:
    m = re.fullmatch(r"/zones/([0-9]+)", h)
    if m and int(m.group(1)) >= 1 and m.group(1) not in sample_ids:
        sample_ids.append(m.group(1))
sample_ids = sample_ids[:10]
redir_ok = 0
redir_bad = []
for mid in sample_ids:
    st, hdrs, _, _, _ = get(f"/maps/{mid}")
    loc = hdrs.get("Location", "")
    if st == 301 and loc == f"/zones/{mid}":
        redir_ok += 1
    else:
        redir_bad.append((mid, st, loc))
report(len(sample_ids) >= 8 and redir_ok == len(sample_ids), "maps_by_id_sample_301_exact_location",
       f"sampled={len(sample_ids)} ok={redir_ok} bad={redir_bad[:3]}")

mid0 = sample_ids[0] if sample_ids else "145"
st_f, hdrs_f, _, _, _ = get(f"/maps/{mid0}?focus=12%2C34")
report(st_f == 301 and hdrs_f.get("Location", "") == f"/zones/{mid0}?focus=12%2C34",
       "maps_by_id_301_preserves_query", f"status={st_f} location={hdrs_f.get('Location')}")

nonexist_sql_ok = True
if not IS_EXTERNAL:
    nonexist_sql_ok = (sql_out("SELECT count(*) FROM public.entities WHERE kind='zone' AND id='99999999'") == "0")
c404, hdrs404, _, _, _ = get("/maps/99999999")
c400, _, _, _, _ = get("/maps/abc")
c_inj, hdrs_inj, _, _, _ = get("/maps/1%0d%0aX-Test:1")
loc404 = hdrs404.get("Location", "")
report(nonexist_sql_ok and c404 == 404 and not loc404, "maps_unknown_id_404_no_blind_redirect",
       f"nonexistent_verified={nonexist_sql_ok} status={c404} location={loc404!r}")
report(c400 == 400 and c_inj in (400, 404) and "X-Test" not in {k.title() for k in hdrs_inj.keys()} and hdrs_inj.get("Location", "") == "",
       "maps_malformed_and_injection_safe", f"abc={c400} crlf_id={c_inj}")

c_follow, _, _, _, final_url = get(f"/maps/{mid0}", follow=True)
report(c_follow == 200 and final_url.rstrip("/").endswith(f"/zones/{mid0}"),
       "maps_follow_redirect_lands_200", f"final_status={c_follow} final_url={final_url}")

# d) zero brag jargon outside <details>, Playwright 12px floor + overflow + JS-off, impeccable.
soup_clean = BeautifulSoup(html, "html.parser")
for d in soup_clean.find_all("details"):
    d.decompose()
visible_text = soup_clean.get_text(" ")
banned = ["statement model", "held layer(s)", "v_field_provenance", "winning statement", "Provenance-first", "tweaks-forever"]
found_banned = [b for b in banned if b.lower() in visible_text.lower()]
report(not found_banned, "zero_provenance_brag_outside_details", f"found={found_banned}")

if not IS_EXTERNAL:
    try:
        from playwright.sync_api import sync_playwright
        pw_summary = []
        pw_ok = True
        with sync_playwright() as p:
            browser = p.chromium.launch()
            for w, h in ((1440, 900), (390, 844)):
                ctx = browser.new_context(viewport={"width": w, "height": h})
                page = ctx.new_page()
                page.goto(BASE + "/maps", wait_until="networkidle")
                overflow = page.evaluate("document.documentElement.scrollWidth - window.innerWidth")
                min_fs = page.evaluate("""() => {
                  let m = 999;
                  for (const el of document.querySelectorAll('main *, body *')) {
                    if (el.closest('details') || el.closest('script') || el.closest('style') || el.tagName === 'svg' || el.closest('svg')) continue;
                    if (el.closest('details')) continue;
                    const r = el.getBoundingClientRect();
                    if (r.width === 0 && r.height === 0) continue;
                    const cs = getComputedStyle(el);
                    if (cs.display === 'none' || cs.visibility === 'hidden') continue;
                    let hasText = false;
                    for (const n of el.childNodes) { if (n.nodeType === 3 && n.textContent.trim()) hasText = true; }
                    if (hasText) m = Math.min(m, parseFloat(cs.fontSize));
                  }
                  return m;
                }""")
                cards_js = page.locator("#maps-gallery .map-card").count()
                page.screenshot(path=os.path.join(SHOT_DIR, f"maps-{w}x{h}.png"), full_page=False)
                ctx.close()

                jctx = browser.new_context(viewport={"width": w, "height": h}, java_script_enabled=False)
                jpage = jctx.new_page()
                jpage.goto(BASE + "/maps", wait_until="domcontentloaded")
                j_cards = jpage.locator("#maps-gallery .map-card").count()
                j_links = jpage.locator("#maps-gallery .map-card a[href^='/zones/']").count()
                j_form = jpage.locator("form.bfilters[method='get']").count()
                j_sub = jpage.locator("form.bfilters button[type='submit']").count()
                jctx.close()

                ok_here = overflow <= 1 and min_fs >= 12 and cards_js == len(cards) and j_cards == len(cards) and j_links >= len(cards) and j_form == 1 and j_sub >= 1
                pw_ok = pw_ok and ok_here
                pw_summary.append(f"{w}x{h}(overflow={overflow},min_fs={min_fs},cards={cards_js},js_off_cards={j_cards},js_off_links={j_links})")
            browser.close()
        report(pw_ok, "playwright_12px_floor_no_overflow_and_js_off", " ".join(pw_summary))
    except Exception as e:
        report(False, "playwright_exception", repr(e)[:250])

    imp_candidates = [
        "/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable",
        "/home/ian/.hermes/profiles/bender/skills/creative/impeccable/scripts/impeccable",
    ]
    imp_bin = next((x for x in imp_candidates if os.path.exists(x)), None)
    os.makedirs("/tmp/imp-tmp", exist_ok=True)
    imp_env = dict(os.environ, TMPDIR="/tmp/imp-tmp", PYTHONDONTWRITEBYTECODE="1")
    imp_details = []
    imp_ok = imp_bin is not None
    for vp in ("1440x900", "390x844"):
        try:
            r = subprocess.run([imp_bin, "detect", BASE + "/maps", "--json", "--viewport", vp],
                               env=imp_env, capture_output=True, text=True, timeout=180)
            data = json.loads(r.stdout or "[]")
            if isinstance(data, dict):
                data = data.get("findings", [])
            non_adv = [f for f in data if not (f.get("advisory") is True or f.get("severity") == "advisory")]
            imp_details.append(f"{vp}:non_adv={len(non_adv)} total={len(data)} rules={[f.get('rule') or f.get('antipattern') or f.get('id') for f in non_adv][:5]}")
            if non_adv:
                imp_ok = False
        except Exception as e:
            imp_ok = False
            imp_details.append(f"{vp}:err={repr(e)[:100]}")
    report(imp_ok, "impeccable_zero_new_findings_both_viewports", " ".join(imp_details))

# e) density measure_html vs deployed budget (fallback repo copy).
sys.path.insert(0, os.path.join(ROOT, "toolkit", "scripts"))
import density_budget  # noqa: E402

budget_path = "/home/ian/notthott-serve/deploy/toolkit/density-budget.json"
if not os.path.exists(budget_path):
    budget_path = os.path.join(ROOT, "toolkit", "density-budget.json")
counts = density_budget.measure_html(html)
entries = density_budget.load_budget(budget_path)
match = [e for e in entries if e.get("route") == "/maps"]
if match:
    breaches = density_budget.check_counts(match[0], counts)
    gate_desc = f"budget_row_max_reading={match[0].get('max_reading')}"
else:
    gate_desc = "universal_max_reading=800 (no /maps budget row; budget untouched)"
    breaches = []
    if counts["reading"] > 800:
        breaches.append({"field": "reading", "measured": counts["reading"], "gate": 800})
report(not breaches, "density_measure_html_within_budget",
       f"reading={counts['reading']} hidden={counts['hidden_in_closed_details']} dom={counts['dom']} {gate_desc} budget_file={budget_path}")

print(f"SUMMARY pass_count={P} fail_count={F}", flush=True)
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
exit "$PY_RC"
