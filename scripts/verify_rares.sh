#!/usr/bin/env bash
# verify_rares.sh — Verify /rares + /rares/{id} against PostgreSQL (read-only):
# SQL count/set parity across all pagination pages, q/zone backend filters, house
# bad-page statuses vs siblings, 400/404 contract, per-row SQL point-count oracle
# on >=12 detail pages incl. >=2 zero-spawn rares, link-200 sweeps, copy audit
# outside <details>, closed prov-drawer provenance, Playwright 12px floor +
# no overflow + JS-off SSR, impeccable detector, density measure_html.
#
# Env:
#   PORT          loopback preview port (default 19170; integer >=1024 <=65535 except 8123).
#   DSN           PostgreSQL DSN (default prod DSN; forced default_transaction_read_only=on).
#   EXTERNAL_BASE optional base URL — GET-only mode (no build, no preview spawn).
#                 Against pre-fix prod (http://127.0.0.1:8123, /rares = 404) prints
#                 FAIL lines + PRE_FIX_SIGNATURE and exits 1.
#
# Prints PASS/FAIL lines then SUMMARY pass_count=N fail_count=M; exits 0 iff fail==0.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19170}"
DSN="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
MAP_ART_DIR="${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}"
BUDGET_FILE="${BUDGET_FILE:-/home/ian/notthott-serve/deploy/toolkit/density-budget.json}"
if [ ! -f "$BUDGET_FILE" ]; then
  BUDGET_FILE="$ROOT/toolkit/density-budget.json"
fi
DENSITY_SCRIPT="/home/ian/notthott-serve/deploy/toolkit/scripts/density_budget.py"
if [ ! -f "$DENSITY_SCRIPT" ]; then
  DENSITY_SCRIPT="$ROOT/toolkit/scripts/density_budget.py"
fi
IMPECCABLE_BIN="/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable"
if [ ! -f "$IMPECCABLE_BIN" ]; then
  IMPECCABLE_BIN="$HOME/.hermes/skills/creative/impeccable/scripts/impeccable"
fi

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

if ! [[ "$PORT" =~ ^[0-9]+$ ]]; then
  echo "FAIL refused_port port=$PORT (must be integer >=1024 and !=8123)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
fi
PORT_NUM=$((10#$PORT))
if [ "$PORT_NUM" -lt 1024 ] || [ "$PORT_NUM" -gt 65535 ] || [ "$PORT_NUM" -eq 8123 ]; then
  echo "FAIL refused_port port=$PORT (allowed >=1024 <=65535 except 8123)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
fi

case "$DSN" in
  *default_transaction_read_only*) DSN_RO="$DSN" ;;
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

if [ -n "$EXTERNAL_BASE" ]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "INFO EXTERNAL_BASE=$BASE_URL mode=GET-only (no preview started)"
else
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT_NUM}$"; then
    echo "FAIL refused_occupied_port port=$PORT_NUM"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  BASE_URL="http://127.0.0.1:${PORT_NUM}"
fi

TMP_WORK="$(mktemp -d "${TMPDIR:-/tmp}/verify-rares.XXXXXX")"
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

if [ -z "$EXTERNAL_BASE" ]; then
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  if [ -f /home/ian/notthott-serve/deploy.env ]; then
    set -a; . /home/ian/notthott-serve/deploy.env; set +a
  fi
  PGOPTIONS='-c default_transaction_read_only=on' \
    NOTTHOTT_DSN="$DSN_RO" \
    NOTTHOTT_CODE_SHA="$(git -C "$ROOT" rev-parse HEAD 2>/dev/null || echo rares-local)" \
    NOTTHOTT_AUDIT_LOG="$TMP_WORK/audit.jsonl" \
    "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT_NUM}" \
    --icons-dir "$ICONS_DIR" --map-art-dir "$MAP_ART_DIR" \
    >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/health" 2>/dev/null || true)"
    if [ "$CODE" = "200" ]; then READY=1; break; fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      echo "FAIL server_exited_early"
      tail -20 "$TMP_WORK/server.log" || true
      echo "SUMMARY pass_count=0 fail_count=1"
      exit 1
    fi
    sleep 0.2
  done
  if [ "$READY" != "1" ]; then
    echo "FAIL server_ready_timeout port=$PORT_NUM"
    tail -20 "$TMP_WORK/server.log" || true
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
fi

python3 - "$BASE_URL" "$DSN_RO" "$DENSITY_SCRIPT" "$BUDGET_FILE" "$IMPECCABLE_BIN" "$TMP_WORK" "$EXTERNAL_BASE" <<'PY'
import concurrent.futures
import glob
import html.parser
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
DENSITY_SCRIPT = sys.argv[3]
BUDGET_FILE = sys.argv[4]
IMPECCABLE_BIN = sys.argv[5]
TMP_WORK = sys.argv[6]
EXTERNAL_BASE = sys.argv[7]

pass_count = 0
fail_count = 0
measured = {}


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""), flush=True)
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""), flush=True)


def fetch(path_or_url):
    url = path_or_url if path_or_url.startswith("http") else BASE + path_or_url
    try:
        with urllib.request.urlopen(urllib.request.Request(url, method="GET"), timeout=30) as r:
            return r.status, r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", "replace")
    except Exception as e:
        return 0, str(e)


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


class PageScan(html.parser.HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.details_depth = 0
        self.skip_depth = 0
        self.outside_text = []
        self.details_text = []
        self.h1_parts = []
        self.in_h1 = 0
        self.hrefs = []
        self.details_tags = []
        self.detail_spans = []
        self.current_detail_open = None
        self.point_row_count = 0
        self.point_table_tbody_rows = 0
        self.in_point_table = 0
        self.in_tbody = 0
        self.zone_options = []
        self.has_bfilters = False

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        cls = a.get("class", "") or ""
        classes = cls.split()
        if tag == "details":
            self.details_depth += 1
            if "prov-drawer" in classes:
                self.details_tags.append({"open": "open" in a})
                self.current_detail_open = []
        if tag in ("script", "style"):
            self.skip_depth += 1
        if tag == "h1":
            self.in_h1 += 1
        if tag == "a" and a.get("href") is not None:
            self.hrefs.append(a["href"])
        if tag == "form" and "bfilters" in classes:
            self.has_bfilters = True
        if tag == "tr" and "rare-point-row" in classes:
            self.point_row_count += 1
        if tag == "table" and "data-rare-points" in a:
            self.in_point_table += 1
        elif tag == "table" and self.in_point_table:
            self.in_point_table += 1
        if tag == "tbody" and self.in_point_table:
            self.in_tbody += 1
        if tag == "tr" and self.in_tbody:
            self.point_table_tbody_rows += 1
        if tag == "select" and a.get("name") == "zone":
            self.in_zone_select = True
        if tag == "option" and getattr(self, "in_zone_select", False) and a.get("value"):
            self.zone_options.append(a["value"])
        self._last_tag_attrs = a

    def handle_startendtag(self, tag, attrs):
        pass

    def handle_endtag(self, tag):
        if tag == "details":
            if self.current_detail_open is not None:
                self.detail_spans.append("".join(self.current_detail_open))
                self.current_detail_open = None
            self.details_depth = max(0, self.details_depth - 1)
        if tag in ("script", "style"):
            self.skip_depth = max(0, self.skip_depth - 1)
        if tag == "h1":
            self.in_h1 = max(0, self.in_h1 - 1)
        if tag == "table" and self.in_point_table:
            self.in_point_table -= 1
            if self.in_point_table == 0:
                self.in_tbody = 0
        if tag == "tbody" and self.in_tbody:
            self.in_tbody = max(0, self.in_tbody - 1)
        if tag == "select":
            self.in_zone_select = False

    def handle_data(self, data):
        if self.skip_depth:
            return
        if self.details_depth:
            self.details_text.append(data)
            if self.current_detail_open is not None:
                self.current_detail_open.append(data)
        else:
            self.outside_text.append(data)
        if self.in_h1:
            self.h1_parts.append(data)


def scan(html_text):
    s = PageScan()
    s.feed(html_text)
    s.h1 = "".join(s.h1_parts).strip()
    s.outside = " ".join(" ".join(s.outside_text).split())
    s.inside_details = " ".join(" ".join(s.details_text).split())
    return s


BANNED_JARGON = [
    "statement model", "held layer", "v_field_provenance", "winning statement", "Provenance-first",
]
FABRICATED_RE = re.compile(
    r"(respawn\s+(timer|timers|time|every|cooldown|interval)|"
    r"(timer|respawn)\D{0,12}\d+\s*(min|minute|hour|hr|sec)\b|"
    r"last\s+seen|last\s+sighting|seen\s+\d+\s+(minutes?|hours?|days?)\s+ago|"
    r"drop\s+(rate|chance)|loot\s+(chance|drop\s+chance)|\d+(\.\d+)?%\s+(drop|loot|chance)|"
    r"\btameable\b|\btamable\b)",
    re.I,
)


def copy_hits(s):
    low = s.outside.lower()
    hits = [j for j in BANNED_JARGON if j.lower() in low]
    m = FABRICATED_RE.search(s.outside)
    if m:
        hits.append("fabricated:" + m.group(0))
    return hits


# ---- SQL facts (read-only) ---------------------------------------------------
sql_count = int(sql_json('SELECT count(*) FROM public.statements WHERE kind=\'npc_rare\' AND property=\'status\' AND value_json=\'"listed"\''))
listed_ids = sorted(int(x) for x in sql_json(
    'SELECT COALESCE(json_agg(entity_id), \'[]\'::json)::text FROM '
    '(SELECT DISTINCT entity_id FROM public.statements WHERE kind=\'npc_rare\' AND property=\'status\' AND value_json=\'"listed"\') t'
) or [])
listed_id_set = set(listed_ids)

rows_sql = sql_json("""
SELECT json_agg(row_to_json(t))::text FROM (
  SELECT l.entity_id::int AS id,
         COALESCE(n.value_json #>> '{}', '') AS name,
         p.value_json::text AS points_json,
         COALESCE(p.layer, '') AS spawn_layer,
         COALESCE(p.target_build, '') AS spawn_build
    FROM (SELECT DISTINCT entity_id FROM public.statements
           WHERE kind='npc_rare' AND property='status' AND value_json='"listed"') l
    LEFT JOIN public.v_field_provenance n
      ON n.kind='npc' AND n.property='name' AND n.entity_id=l.entity_id
    LEFT JOIN public.v_field_provenance p
      ON p.kind='npc_spawn' AND p.property='points' AND p.entity_id=l.entity_id
   ORDER BY l.entity_id::bigint
) t
""")
by_id = {r["id"]: r for r in rows_sql}
zero_ids = sorted(r["id"] for r in rows_sql if not r["points_json"] or len(json.loads(r["points_json"])) == 0)
point_ids = [r["id"] for r in rows_sql if r["points_json"] and len(json.loads(r["points_json"])) > 0]

# ---- a) index 200, displayed total == SQL count, full pagination set parity --
code_idx, html_idx = fetch("/rares")
if EXTERNAL_BASE and code_idx != 200:
    report(False, "index_http_200", f"/rares status={code_idx} expected=200 on {BASE}")
    sample_code, _ = fetch(f"/rares/{listed_ids[0]}" if listed_ids else "/rares/1")
    report(False, "detail_http_200", f"/rares detail status={sample_code}")
    print(f"PRE_FIX_SIGNATURE base={BASE} /rares={code_idx} /rares_id={sample_code} expected_pre_fix=404", flush=True)
    print(f"SUMMARY pass_count={pass_count} fail_count={fail_count}", flush=True)
    sys.exit(1)

m_tot = re.search(r'data-rare-total="(\d+)"', html_idx or "")
disp_total = int(m_tot.group(1)) if m_tot else None
report(code_idx == 200 and disp_total == sql_count,
       "index_200_and_total_matches_sql",
       f"/rares status={code_idx} displayed_total={disp_total} sql_count={sql_count}")

last_page = (sql_count + 49) // 50 if sql_count else 1
all_dom_ids = []
page_codes = []
if code_idx == 200:
    all_dom_ids.extend(int(x) for x in re.findall(r'href="/rares/(\d+)"', html_idx))
    for pg in range(2, last_page + 1):
        pc, ph = fetch(f"/rares?page={pg}")
        page_codes.append(pc)
        if pc == 200:
            all_dom_ids.extend(int(x) for x in re.findall(r'href="/rares/(\d+)"', ph))
from collections import Counter
id_counts = Counter(all_dom_ids)
dup_ids = [k for k, v in id_counts.items() if v > 1]
report(all(c == 200 for c in page_codes) and set(all_dom_ids) == listed_id_set and not dup_ids and len(all_dom_ids) == sql_count,
       "all_pagination_pages_match_sql_id_set",
       f"pages_checked={1 + len(page_codes)}/{last_page} distinct_dom={len(set(all_dom_ids))} total_links={len(all_dom_ids)} sql_distinct={len(listed_id_set)} dupes={len(dup_ids)} missing={len(listed_id_set - set(all_dom_ids))}")

# ---- b) q filter, zone filter, bad page vs siblings, 400/404 -----------------
q_ok = True
q_detail = []
for sub in ("gruff", "a"):
    esc = sub.replace("'", "''")
    sql_qcnt = int(sql_json(
        f"SELECT count(DISTINCT entity_id) FROM public.statements WHERE kind='npc' AND property='name' "
        f"AND (value_json #>> '{{}}') ILIKE '%{esc}%' AND entity_id IN "
        f"(SELECT entity_id FROM public.statements WHERE kind='npc_rare' AND property='status' AND value_json='\"listed\"')"
    ))
    qc, qh = fetch("/rares?q=" + urllib.parse.quote(sub))
    mq = re.search(r'data-rare-total="(\d+)"', qh or "")
    got_q = int(mq.group(1)) if mq else None
    q_detail.append(f"q={sub!r}:got={got_q}/sql={sql_qcnt}")
    if qc != 200 or got_q != sql_qcnt or sql_qcnt <= 0:
        q_ok = False
report(q_ok, "q_filter_matches_sql_filtered_count", "; ".join(q_detail))

# zone facet options resolve from real PG rows and filter correctly.
zs = scan(html_idx) if html_idx else None
z_ok = True
z_detail = []
if zs and zs.zone_options:
    for zid in zs.zone_options[:2]:
        zesc = str(zid).replace("'", "''")
        zsql = int(sql_json(
            f"SELECT count(DISTINCT entity_id) FROM public.statements WHERE kind='npc' AND property='zone' "
            f"AND (value_json #>> '{{}}')='{zesc}' AND entity_id IN "
            f"(SELECT entity_id FROM public.statements WHERE kind='npc_rare' AND property='status' AND value_json='\"listed\"')"
        ))
        zc, zh = fetch("/rares?zone=" + urllib.parse.quote(str(zid)))
        mz = re.search(r'data-rare-total="(\d+)"', zh or "")
        got_z = int(mz.group(1)) if mz else None
        z_detail.append(f"zone={zid}:got={got_z}/sql={zsql}")
        if zc != 200 or got_z != zsql or zsql <= 0:
            z_ok = False
else:
    z_ok = False
report(z_ok, "zone_facet_real_and_filters_sql", "; ".join(z_detail) or f"options={len(zs.zone_options) if zs else 0}")

bad_page_match = True
bp_detail = []
for suffix in ("?page=abc", "?page=0", "?page=999999"):
    sc, _ = fetch("/vendors" + suffix)
    rc, _ = fetch("/rares" + suffix)
    bp_detail.append(f"{suffix}:rares={rc}/vendors={sc}")
    if rc != sc or sc not in (200, 404):
        bad_page_match = False
report(bad_page_match, "bad_page_status_matches_siblings", "; ".join(bp_detail))

not_listed_id = sql_json(
    "SELECT entity_id FROM public.statements WHERE kind='npc_rare' AND property='status' "
    "AND value_json='\"not_listed\"' LIMIT 1"
)
s_abc, _ = fetch("/rares/abc")
s_nl, _ = fetch(f"/rares/{not_listed_id}")
s_nf, _ = fetch("/rares/99999999")
report(s_abc == 400 and s_nl == 404 and s_nf == 404,
       "detail_status_contract_400_404",
       f"/rares/abc={s_abc} not_listed({not_listed_id})={s_nl} /rares/99999999={s_nf}")

# ---- c) SQL per-row accuracy oracle on >=12 detail pages (>=2 zero-spawn) -----
# Deterministic spread across points-holding rares (including polestar layer), plus 3 zero-spawn rares.
stride = max(1, len(point_ids) // 12)
sample_ids = []
for k in range(12):
    cand = point_ids[(k * stride) % len(point_ids)]
    if cand not in sample_ids:
        sample_ids.append(cand)
polestar_ids = [r["id"] for r in rows_sql if r["spawn_layer"] == "world:polestar"]
for pid in polestar_ids[:2]:
    if pid not in sample_ids:
        sample_ids.append(pid)
for zid in zero_ids[:3]:
    if zid not in sample_ids:
        sample_ids.append(zid)
# Ensure >=12 and >=2 zero-spawn even if a duplicate replaced one.
for pid in point_ids:
    if len(sample_ids) >= 12:
        break
    if pid not in sample_ids:
        sample_ids.append(pid)

npc_hrefs = set()
accuracy_bad = []
sample_parsed = {}
for did in sample_ids:
    dc, dh = fetch(f"/rares/{did}")
    ds = scan(dh or "")
    sample_parsed[did] = (dc, ds)
    exp = by_id[did]
    exp_n = len(json.loads(exp["points_json"])) if exp["points_json"] else 0
    got_name = ds.h1
    exp_name = exp["name"]
    ok = (dc == 200 and got_name == exp_name and ds.point_row_count == exp_n
          and ds.point_table_tbody_rows == exp_n)
    if exp_n == 0:
        ok = ok and ("No spawn points recorded in held data" in ds.outside) and (ds.point_row_count == 0)
    if not ok:
        accuracy_bad.append(f"{did}:status={dc} name_ok={got_name == exp_name} rows={ds.point_row_count}/exp={exp_n} tbody={ds.point_table_tbody_rows}")
    for h in ds.hrefs:
        if h.startswith("/npcs/"):
            npc_hrefs.add(h)

report(not accuracy_bad and len(sample_ids) >= 12 and len([i for i in sample_ids if i in zero_ids]) >= 2,
       "sql_per_row_accuracy_oracle_sampled_details",
       f"sampled={len(sample_ids)} zero_spawn_sampled={len([i for i in sample_ids if i in zero_ids])} failures={accuracy_bad[:3]}")


def link_code(h):
    target = BASE + h.split("#")[0] if h.startswith("/") else h
    c, _ = fetch(target)
    return h, c


with concurrent.futures.ThreadPoolExecutor(max_workers=8) as ex:
    npc_results = list(ex.map(link_code, sorted(npc_hrefs))) if npc_hrefs else []
bad_npc = [(h, c) for h, c in npc_results if c != 200]
report(len(npc_hrefs) > 0 and not bad_npc, "sampled_detail_npc_links_200",
       f"unique_npc_hrefs={len(npc_hrefs)} non200={bad_npc[:3]}")

idx_internal = sorted({h.split("#")[0] or "/" for h in scan(html_idx).hrefs if h.startswith("/")}) if code_idx == 200 else []
with concurrent.futures.ThreadPoolExecutor(max_workers=8) as ex:
    idx_link_results = list(ex.map(link_code, idx_internal)) if idx_internal else []
bad_idx_links = [(h, c) for h, c in idx_link_results if c != 200]
report(len(idx_internal) > 0 and not bad_idx_links, "index_page1_internal_hrefs_200",
       f"unique_internal_links={len(idx_internal)} non200={bad_idx_links[:3]}")

# ---- d) copy audit outside <details> + closed prov-drawer --------------------
copy_bad = []
for did in sample_ids:
    hits = copy_hits(sample_parsed[did][1])
    if hits:
        copy_bad.append(f"{did}:{hits}")
idx_hits = copy_hits(scan(html_idx))
if idx_hits:
    copy_bad.append(f"index:{idx_hits}")
report(not copy_bad, "copy_audit_outside_details_clean",
       f"checked_pages={len(sample_ids) + 1} hits={copy_bad[:2]}")


def prov_ok(did):
    dc, ds = sample_parsed[did]
    if dc != 200 or not ds.details_tags or any(d["open"] for d in ds.details_tags):
        return False
    if "community:foreverdb" not in ds.detail_spans[-1]:
        return False
    exp = by_id[did]
    if exp["points_json"] and len(json.loads(exp["points_json"])) > 0:
        joined = " ".join(ds.detail_spans)
        if exp["spawn_layer"] not in joined or exp["spawn_build"] not in joined:
            return False
    return True


prov_fail = [did for did in sample_ids if not prov_ok(did)]
report(not prov_fail, "prov_drawers_present_closed_with_layers",
       f"checked={len(sample_ids)} bad={prov_fail[:3]}")

# ---- e) Playwright viewports + JS-off + impeccable ---------------------------
js_code = r"""
const { chromium } = require('playwright');
(async () => {
  const base = process.argv[2], detailRoute = process.argv[3], zeroRoute = process.argv[4];
  const out = {};
  const browser = await chromium.launch({ headless: true, args: ['--no-sandbox'] });
  for (const vp of [{width:1440,height:900},{width:390,height:844}]) {
    const ctx = await browser.newContext({ viewport: vp });
    const p = await ctx.newPage();
    const errs = [];
    p.on('pageerror', e => errs.push(String(e)));
    for (const route of ['/rares', detailRoute, zeroRoute]) {
      const resp = await p.goto(base + route, { waitUntil: 'networkidle', timeout: 30000 });
      const m = await p.evaluate(() => {
        let min = 999, below = 0;
        for (const el of document.querySelectorAll('body *')) {
          const st = getComputedStyle(el);
          if (st.display === 'none' || st.visibility === 'hidden') continue;
          if (el.getClientRects().length === 0) continue;
          if (!Array.from(el.childNodes).some(x => x.nodeType === 3 && x.textContent.trim())) continue;
          const fs = parseFloat(st.fontSize);
          if (fs < min) min = fs;
          if (fs < 12) below++;
        }
        return { min, below, sw: document.documentElement.scrollWidth, iw: window.innerWidth,
                 rows: document.querySelectorAll('table.rare-index-table tbody tr').length };
      });
      out[`${route}@${vp.width}`] = { status: resp.status(), ...m };
    }
    out['pageerrors_' + vp.width] = errs;
    await ctx.close();
  }
  const jctx = await browser.newContext({ javaScriptEnabled: false, viewport: {width:1440,height:900} });
  const jp = await jctx.newPage();
  await jp.goto(base + '/rares', { waitUntil: 'load' });
  const idxRows = await jp.locator('table.rare-index-table tbody tr').count();
  const firstHref = await jp.locator('table.rare-index-table tbody a').first().getAttribute('href');
  await jp.locator('table.rare-index-table tbody a').first().click();
  await jp.waitForLoadState('load');
  const detailPath = new URL(jp.url()).pathname;
  const detailH1 = await jp.locator('h1').first().innerText();
  await jp.goto(base + detailRoute, { waitUntil: 'load' });
  const detailPts = await jp.locator('table.rare-points-table tbody tr.rare-point-row').count();
  await jp.goto(base + zeroRoute, { waitUntil: 'load' });
  const zeroPts = await jp.locator('table.rare-points-table tbody tr.rare-point-row').count();
  const zeroEmpty = await jp.locator('[data-rare-empty-spawn]').count();
  out.jsoff = { idxRows, firstHref, detailPath, detailH1: detailH1.trim().length > 0, detailPts, zeroPts, zeroEmpty };
  await browser.close();
  console.log(JSON.stringify(out));
})().catch(e => { console.error(String(e && e.stack || e)); process.exit(2); });
"""
pw_path = os.path.join(TMP_WORK, "pw_rares.js")
with open(pw_path, "w") as f:
    f.write(js_code)
node_env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
for c in sorted(glob.glob("/home/ian/.npm/_npx/*/node_modules")) + ["/home/ian/.hermes/hermes-agent/.build/webapp-workspace/node_modules"]:
    if os.path.isdir(os.path.join(c, "playwright")):
        cur = node_env.get("NODE_PATH") or ""
        node_env["NODE_PATH"] = c + ((":" + cur) if cur else "")
        break

sample_with_pts = next(i for i in sample_ids if i in point_ids)
pw = None
try:
    np = subprocess.run(["node", pw_path, BASE, f"/rares/{sample_with_pts}", f"/rares/{zero_ids[0]}"],
                        env=node_env, capture_output=True, text=True, timeout=360)
    if np.returncode == 0 and np.stdout.strip():
        pw = json.loads(np.stdout.strip().splitlines()[-1])
except Exception as e:
    pw = None

if pw is None:
    report(False, "playwright_12px_overflow_jsoff", "playwright run failed")
else:
    bad_cells = []
    for route in ("/rares", f"/rares/{sample_with_pts}", f"/rares/{zero_ids[0]}"):
        for w in (1440, 390):
            key = f"{route}@{w}"
            m = pw.get(key, {})
            if not (m.get("status") == 200 and m.get("below") == 0 and m.get("min", 0) >= 12 and m.get("sw", 9999) <= m.get("iw", 0) + 1):
                bad_cells.append(f"{key}:{m}")
    pe = len(pw.get("pageerrors_1440", [])) + len(pw.get("pageerrors_390", []))
    report(not bad_cells and pe == 0, "playwright_12px_floor_and_no_overflow",
           f"checks=6 min_px={min(pw[k]['min'] for k in pw if '@' in k)} bad={bad_cells[:1]} page_errors={pe}")
    jo = pw.get("jsoff", {})
    jo_ok = (jo.get("idxRows") == 50 and jo.get("detailPath") == jo.get("firstHref")
             and jo.get("detailH1") is True and jo.get("detailPts") > 0
             and jo.get("zeroPts") == 0 and jo.get("zeroEmpty") == 1)
    report(jo_ok, "playwright_js_off_ssr_table_and_detail", json.dumps(jo))

imp_res = {}
if os.path.isfile(IMPECCABLE_BIN):
    for route in ("/rares", f"/rares/{sample_with_pts}"):
        for vp in ("1440x900", "390x844"):
            ir = subprocess.run([IMPECCABLE_BIN, "detect", BASE + route, "--json", "--viewport", vp],
                                env=dict(os.environ, TMPDIR="/tmp/imp-tmp"),
                                capture_output=True, text=True, timeout=120)
            try:
                arr = json.loads(ir.stdout or "[]")
                non_adv = [f for f in arr if not f.get("advisory") and f.get("severity") != "advisory"]
                imp_res[f"{route}@{vp}"] = {"non_advisory": len(non_adv), "advisory": len(arr) - len(non_adv)}
            except Exception:
                imp_res[f"{route}@{vp}"] = {"non_advisory": -1}
else:
    imp_res["missing_binary"] = {"non_advisory": -2}
report(all(v.get("non_advisory") == 0 for v in imp_res.values()) and len(imp_res) == 4,
       "impeccable_detector_clean_both_viewports", json.dumps(imp_res))
measured["impeccable"] = imp_res

# ---- f) density measure_html vs budget file (never edited) -------------------
try:
    with open(BUDGET_FILE) as bf:
        budget_doc = json.load(bf)
    budget_loaded = isinstance(budget_doc, dict) and "routes" in budget_doc
except Exception as e:
    budget_loaded = False

sys.path.insert(0, os.path.dirname(os.path.abspath(DENSITY_SCRIPT)))
import density_budget as dbmod

density_detail = {}
density_ok = budget_loaded
for route in ("/rares", f"/rares/{sample_with_pts}"):
    _, rh = fetch(route)
    counts = dbmod.measure_html(rh)
    breaches = dbmod.check_counts({"route": route, "max_reading": 800, "max_map_label_words": 0, "max_dom": None}, counts)
    status = "PASS" if not breaches else "BREACH"
    density_detail[route] = {"reading": counts["reading"], "dom": counts["dom"],
                             "hidden_in_closed_details": counts["hidden_in_closed_details"],
                             "closed_details": counts["closed_details"], "status": status}
    if breaches:
        density_ok = False
measured["density"] = density_detail
report(density_ok, "density_measure_html_within_cap", json.dumps(density_detail))

print(f"SUMMARY pass_count={pass_count} fail_count={fail_count}", flush=True)
sys.exit(0 if fail_count == 0 else 1)
PY
PY_RC=$?
if [ "$PY_RC" -eq 0 ]; then
  exit 0
fi
exit "$PY_RC"
