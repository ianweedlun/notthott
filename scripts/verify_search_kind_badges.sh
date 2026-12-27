#!/usr/bin/env bash
# verify_search_kind_badges.sh — Verify /search Kind badges render human labels
# (never raw snake_case kind keys) while <option value="..."> keeps machine keys.
#
# Env:
#   PORT          loopback self-start preview port (default 19110). Must be an
#                 integer >= 1024 and != 8123; occupied ports are refused.
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql).
#                 Forced read-only via DSN options + PGOPTIONS.
#   EXTERNAL_BASE optional GET-only base URL of an already-running server. When
#                 set, nothing is built, started, or stopped; only HTTP GET runs.
#   PRE_FIX_BASE  pre-fix reference base URL (default http://127.0.0.1:8123,
#                 GET-only reference for PRE_FIX_SIGNATURE proof).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19110}"
DSN="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
PRE_FIX_BASE="${PRE_FIX_BASE:-http://127.0.0.1:8123}"

if ! [[ "$PORT" =~ ^[0-9]+$ ]] || [[ "$PORT" -lt 1024 ]] || [[ "$PORT" == "8123" ]]; then
  echo "FAIL port_gate port=$PORT (must be integer >=1024 and !=8123)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *default_transaction_read_only=on*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac
export PGOPTIONS='-c default_transaction_read_only=on'

TMP_WORK="$(mktemp -d /tmp/verify-search-badges.XXXXXX)"
SERVER_PID=""

port_free() {
  PYTHONDONTWRITEBYTECODE=1 python3 -B - "$1" <<'PY'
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

stop_own_server() {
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
}

cleanup() {
  stop_own_server
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

BASE_URL=""
if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Mode: EXTERNAL_BASE GET-only probes against $BASE_URL (no build, no process started/stopped)"
else
  if ! port_free "$PORT"; then
    echo "FAIL port_occupied port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  BASE_URL="http://127.0.0.1:${PORT}"
  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/search" 2>/dev/null || true)"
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

RAW_KINDS="$(PGOPTIONS='-c default_transaction_read_only=on' psql -X -q -At "$DSN_RO" -c 'SELECT DISTINCT kind FROM public.entities' 2>/dev/null | tr '\n' ' ' || true)"

export RESULT_JSON="$TMP_WORK/result.json"
PYTHONDONTWRITEBYTECODE=1 python3 -B - "$BASE_URL" "$ROOT" "$RAW_KINDS" "$PRE_FIX_BASE" <<'PY'
import json
import os
import sys
import urllib.error
import urllib.parse
import urllib.request
from html.parser import HTMLParser
from pathlib import Path

BASE = sys.argv[1].rstrip("/")
ROOT = sys.argv[2]
RAW_KINDS = set(sys.argv[3].split())
PRE_FIX_BASE = sys.argv[4].rstrip("/")
RAW_KINDS |= {
    "item", "item_detail", "spell", "quest", "npc", "npc_rare", "object",
    "object_spawn", "zone", "dungeon", "taxi_path", "vendor", "trainer",
    "faction", "item_set", "spell_effect", "spell_power", "talent_tab",
}

sys.path.insert(0, str(Path(ROOT) / "toolkit" / "scripts"))
import density_budget  # noqa: E402

pass_count = 0
fail_count = 0

def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))

def fetch(base, path):
    try:
        with urllib.request.urlopen(base + path, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")

class SearchHTMLParser(HTMLParser):
    """HTML-parser based row/badge extraction (skips <details> content)."""
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.details_depth = 0
        self.in_td = False
        self.in_tr = False
        self.cur_row = []
        self.rows = []
        self.td_text = []
        self.td_has_kind_badge = False
        self.td_href = ""
        self.options = []
        self.cur_opt = None
        self.select_kind = False

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        cls = a.get("class", "").split()
        if tag == "details":
            self.details_depth += 1
        if tag == "select":
            self.select_kind = (a.get("name") == "kind")
        if self.select_kind and tag == "option":
            self.cur_opt = {"value": a.get("value", ""), "selected": "selected" in a, "parts": []}
        if tag == "tr":
            self.in_tr = True
            self.cur_row = []
        if tag == "td":
            self.in_td = True
            self.td_text = []
            self.td_has_kind_badge = False
            self.td_href = ""
            return
        if self.in_td:
            if tag == "span" and "badge-ghost" in cls and self.details_depth == 0:
                self.td_has_kind_badge = True
            if tag == "a" and not self.td_href:
                self.td_href = a.get("href", "")

    def handle_endtag(self, tag):
        if tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
        if tag == "option" and self.cur_opt is not None:
            self.cur_opt["label"] = "".join(self.cur_opt.pop("parts")).strip()
            self.options.append(self.cur_opt)
            self.cur_opt = None
        if tag == "select":
            self.select_kind = False
        if tag == "td" and self.in_td:
            text = " ".join("".join(self.td_text).split())
            self.cur_row.append({"text": text, "is_badge": self.td_has_kind_badge, "href": self.td_href})
            self.in_td = False
        elif tag == "tr" and self.in_tr:
            self.rows.append(self.cur_row)
            self.cur_row = None
            self.in_tr = False

    def handle_data(self, data):
        if self.cur_opt is not None:
            self.cur_opt["parts"].append(data)
        if self.in_td and self.details_depth == 0:
            self.td_text.append(data)

def parse(html):
    p = SearchHTMLParser()
    p.feed(html)
    p.close()
    badges = []
    pairs = []
    for row in p.rows:
        bcells = [c for c in row if c["is_badge"]]
        links = [c["href"] for c in row if c["href"]]
        for b in bcells:
            badges.append(b["text"])
            pairs.append((b["text"], links[0] if links else ""))
    return p, badges, pairs

# (a) >=12 diverse queries: HTTP 200, human badges outside <details>, accuracy.
queries = [
    "frostbolt", "Wolf", "Thunderfury", "a", "of", "sword",
    "orc", "boots", "ring", "staff", "fireball", "19019",
    "talent", "mount", "faction", "taxi", "rare",
]
all_badges_seen = set()
for q in queries:
    path = "/search?q=" + urllib.parse.quote(q)
    code, body = fetch(BASE, path)
    p, badges, pairs = parse(body)
    raw_badges = [b for b in badges if b in RAW_KINDS]
    underscore_badges = [b for b in badges if "_" in b]
    empty_badges = [b for b in badges if not b.strip()]
    ok = code == 200 and not raw_badges and not underscore_badges and not empty_badges and (len(badges) > 0 or len(q.strip()) < 3)
    report(ok, f"badges_human q={q!r}",
           f"code={code} badges={len(badges)} distinct_labels={sorted(set(badges))[:10]} raw={raw_badges[:4]} underscored={underscore_badges[:4]}")
    all_badges_seen.update(badges)
    href_expect = {
        "/items/": {"Item"},
        "/spells/": {"Spell"},
        "/quests/": {"Quest"},
        "/npcs/": {"NPC", "Rare NPC"},
        "/objects/": {"Object"},
        "/dungeons/": {"Dungeon"},
        "/item-sets/": {"Item set"},
        "/vendors/": {"Vendor"},
    }
    bad_acc = []
    for label, href in pairs:
        for prefix, allowed in href_expect.items():
            if href.startswith(prefix) and label not in allowed:
                bad_acc.append((href, label))
    report(code == 200 and not bad_acc, f"badge_accuracy_href q={q!r}", f"mismatches={bad_acc[:5]}")

# (b) talent_tab label accuracy + raw option value preserved & selected.
code, body = fetch(BASE, "/search?q=frostbolt")
p, badges, _ = parse(body)
report(code == 200 and "Talent tab" in badges, "talent_tab_label_on_frostbolt",
       f"Talent tab count={badges.count('Talent tab')} raw talent_tab count={badges.count('talent_tab')}")

code, body = fetch(BASE, "/search?q=frostbolt&kind=talent_tab")
p, badges, _ = parse(body)
opt = next((o for o in p.options if o["value"] == "talent_tab"), None)
report(code == 200 and len(badges) > 0 and all(b == "Talent tab" for b in badges),
       "filtered_talent_tab_badges", f"code={code} badges={badges[:5]} count={len(badges)}")
report(opt is not None and opt["selected"] and opt["value"] == "talent_tab" and "_" not in opt["label"],
       "filtered_option_raw_value_selected", f"opt={opt}")

# (c) Pre-fix reference: raw talent_tab badge IS present on pre-fix prod (GET only).
rcode, rbody = fetch(PRE_FIX_BASE, "/search?q=frostbolt")
rp, rbadges, _ = parse(rbody)
raw_talent_tab_count = rbadges.count("talent_tab")
if rcode == 200 and raw_talent_tab_count > 0:
    print(f"PRE_FIX_SIGNATURE base={PRE_FIX_BASE} badge_text=talent_tab count={raw_talent_tab_count} sample_badges={sorted(set(rbadges))[:12]}")
    report(True, "pre_fix_signature_present", f"raw talent_tab badges on pre-fix ref = {raw_talent_tab_count}")
else:
    report(False, "pre_fix_signature_present", f"expected raw talent_tab badge on {PRE_FIX_BASE}, code={rcode} sample={sorted(set(rbadges))[:10]}")

# (e) Density budget check via toolkit/scripts/density_budget.py measure_html.
dcode, dbody = fetch(BASE, "/search?q=frostbolt")
counts = density_budget.measure_html(dbody)
budget_path = Path("/home/ian/notthott-serve/deploy/toolkit/density-budget.json")
if not budget_path.exists():
    budget_path = Path(ROOT) / "toolkit" / "density-budget.json"
budget_routes = density_budget.load_budget(budget_path)
pinned = [e for e in budget_routes if e.get("route") in ("/search", "/search?q=frostbolt")]
_, pre_body = fetch(PRE_FIX_BASE, "/search?q=frostbolt")
pre_counts = density_budget.measure_html(pre_body) if pre_body else {}
print(f"DENSITY_MEASURED route=/search?q=frostbolt budget_file={budget_path} counts={counts} pre_fix_counts={pre_counts}")
if pinned:
    breaches = []
    for entry in pinned:
        breaches.extend(density_budget.check_counts(entry, counts))
    report(not breaches, "density_budget_pinned_search",
           f"budget={budget_path} counts={counts} breaches={breaches}")
else:
    report(dcode == 200 and counts["reading"] > 0 and counts["reading"] <= pre_counts.get("reading", counts["reading"]) + 10,
           "density_measured_no_pinned_search_budget",
           f"budget_status=not_pinned_in_{budget_path.name} counts={counts}")

with open(os.environ["RESULT_JSON"], "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
PY_RC=$?

# (d) Playwright checks: 12px computed font floor, zero horizontal overflow, JS-off render.
export PW_RESULT_JSON="$TMP_WORK/pw_result.json"
/usr/bin/python3 -B - "$BASE_URL" <<'PY'
import glob
import json
import os
import sys
from playwright.sync_api import sync_playwright

BASE = sys.argv[1].rstrip("/")
URL = f"{BASE}/search?q=frostbolt"
pass_count = 0
fail_count = 0

def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))

chrome_bins = sorted(glob.glob("/home/ian/.cache/ms-playwright/chromium-*/chrome-linux64/chrome"))
launch_kw = {"headless": True}
if chrome_bins:
    launch_kw["executable_path"] = chrome_bins[-1]

with sync_playwright() as p:
    browser = p.chromium.launch(**launch_kw)
    for w, h in [(1440, 900), (390, 844)]:
        page = browser.new_page(viewport={"width": w, "height": h})
        page.goto(URL, wait_until="networkidle", timeout=45000)
        fonts = page.evaluate("""() => {
          const out = [];
          for (const el of document.querySelectorAll('body *')) {
            const style = getComputedStyle(el);
            if (style.display === 'none' || style.visibility === 'hidden') continue;
            const r = el.getBoundingClientRect();
            if (r.width === 0 || r.height === 0) continue;
            const directText = Array.from(el.childNodes).some(n => n.nodeType === 3 && n.textContent.trim().length > 0);
            if (directText) out.push(parseFloat(style.fontSize));
          }
          return out;
        }""")
        min_font = min(fonts) if fonts else 0
        report(bool(fonts) and min_font >= 12.0, f"pw_{w}x{h}_font_floor_12px", f"min_px={min_font} nodes={len(fonts)}")
        dims = page.evaluate("() => ({sw: document.documentElement.scrollWidth, iw: window.innerWidth})")
        report(dims["sw"] <= dims["iw"] + 1, f"pw_{w}x{h}_no_horizontal_overflow", f"scrollWidth={dims['sw']} innerWidth={dims['iw']}")
        badge_texts = page.locator("td span.badge-ghost").all_inner_texts()
        bad = [t for t in badge_texts if "_" in t or not t.strip()]
        report(len(badges_ok := [t for t in badge_texts if t.strip()]) > 0 and not bad and "Talent tab" in badge_texts,
               f"pw_{w}x{h}_badges_rendered_human", f"sample={sorted(set(badge_texts))[:10]} bad={bad[:5]}")
        page.close()

        # JS-off context: SSR page renders and badges are human labels without JS.
        ctx = browser.new_context(viewport={"width": w, "height": h}, java_script_enabled=False)
        jsp = ctx.new_page()
        jsp.goto(URL, wait_until="load", timeout=45000)
        jbadges = jsp.locator("td span.badge-ghost").all_inner_texts()
        form_cnt = jsp.locator('form.bfilters[action="/search"]').count()
        report(len(jbadges) > 0 and "Talent tab" in jbadges and all("_" not in t for t in jbadges) and form_cnt >= 1,
               f"pw_{w}x{h}_js_off_render", f"badges={len(jbadges)} form={form_cnt} sample={sorted(set(jbadges))[:8]}")
        ctx.close()
    browser.close()

with open(os.environ["PW_RESULT_JSON"], "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
PW_RC=$?

read_counts() {
  PYTHONDONTWRITEBYTECODE=1 python3 -B -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d["pass_count"], d["fail_count"])' "$1" 2>/dev/null
}

P_COUNT=0
F_COUNT=0
if [[ -f "$TMP_WORK/result.json" ]]; then
  read P F <<<"$(read_counts "$TMP_WORK/result.json")"
  P_COUNT=$((P_COUNT + ${P:-0}))
  F_COUNT=$((F_COUNT + ${F:-1}))
elif [[ "$PY_RC" -ne 0 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi
if [[ -f "$TMP_WORK/pw_result.json" ]]; then
  read P F <<<"$(read_counts "$TMP_WORK/pw_result.json")"
  P_COUNT=$((P_COUNT + ${P:-0}))
  F_COUNT=$((F_COUNT + ${F:-1}))
elif [[ "$PW_RC" -ne 0 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi

if [[ -z "$EXTERNAL_BASE" ]]; then
  stop_own_server
  if port_free "$PORT"; then
    echo "PASS cleanup_own_preview_stopped port=$PORT"
  else
    echo "FAIL cleanup_port_still_bound port=$PORT"
    F_COUNT=$((F_COUNT + 1))
  fi
fi

echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
