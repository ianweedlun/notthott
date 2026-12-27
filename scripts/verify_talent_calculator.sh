#!/usr/bin/env bash
# verify_talent_calculator.sh — Verify the T3 talent planner / calculator
# (interactive point-picker on /talents/{tabID} + shareable ?b= builds).
#
# Env:
#   PORT          loopback preview port (default 19053; any integer 1024..65535
#                 except 8123 is accepted; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v3_t2a_cafa2ff3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only GET-only probe mode
#                 against an already-running server (no build, no preview spawn, no
#                 non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#   ICONS_DIR     icon sidecar directory for the self-start preview (default
#                 /home/ian/notthott-icons)
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT read-only against the statement model, and checks:
#   - /static/talents.js 200 (javascript, no fetch/XHR usage in the asset).
#   - Tree page loads exactly one deferred talents.js script tag; browse page none.
#   - 10 sampled talents' data-talent-id / data-max-rank / data-tier / data-prereq
#     match SQL facts (spell_ranks count, tier, prereq_talents pairs).
#   - SSR ?b= validation matrix: legal build renders pips + counters; unknown id,
#     rank>max, locked tier, unmet prereq, over tree cap 31, over class total cap 51
#     each render the legal remainder + the honest notice; malformed syntax is a 400
#     (house-mirrored, matching /talents/abc); empty ?b= is ignored; never a 500.
#   - Class-wide build (Fire + Frost) counts 51 total and links the sibling tree.
#   - Disclosure text present once on all 27 tree pages; "Talent planner" heading.
#   - Playwright interaction on /talents/41: tier-0 clicks 3x -> 3/5 pips + 3/31 tree
#     counter; tier-1 locked below 5; tier-1 addable at 5; prereq-locked talent
#     blocked until prereq rank met then addable; max-rank cap; tree cap 31; total cap
#     51 (sibling build); stranded-dependent removal blocked, then allowed; URL ?b=
#     round-trip; Copy link -> JS-off SSR render; Reset; keyboard Enter/Shift+Enter;
#     0 pageerrors, 0 xhr/fetch requests from the planner, overflow <= 1, 12px floor in
#     <main> + planner bar + disclosure at 1440x900 and 390x844.
#   - trap-kills the preview and confirms the port is released.
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created). Prints PASS|FAIL
# lines then SUMMARY pass_count=N fail_count=M; exits 0 iff fail_count == 0.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19053}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_t2a_cafa2ff3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_range port=$PORT (production port 8123 is never used by this script)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-talent-calculator.XXXXXX)"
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
  PORT_NUM=$((PORT))
  if ! [[ "$PORT_NUM" =~ ^[0-9]+$ ]] || [ "$PORT_NUM" -lt 1024 ] || [ "$PORT_NUM" -gt 65535 ] || [ "$PORT_NUM" -eq 8123 ]; then
    echo "FAIL refused_port_range port=$PORT (allowed integer 1024-65535 except 8123)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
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

  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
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

python3 - "$BASE_URL" "$DSN_RO" "$TMP_WORK" "$TMP_WORK/result.json" <<'PY'
import glob
import html.parser
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
TMP_WORK = sys.argv[3]
RESULT_FILE = sys.argv[4]

DISCLOSURE = "Planner follows standard Classic talent rules: level 60 → 51 points, max 31 per tree, 5 points spent per tier row. These are planner conventions, not client-table statements."
NOTICE = "Part of this build link was invalid and has been ignored"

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


def fetch_bytes(path):
    try:
        req = urllib.request.Request(BASE + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()
    except Exception as e:
        return 0, str(e).encode("utf-8", "replace")


def fetch(path):
    code, raw = fetch_bytes(path)
    return code, raw.decode("utf-8", "replace")


def sql_rows(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=120,
    )
    if r.returncode != 0:
        raise RuntimeError("psql failed: " + r.stderr[:400])
    return [json.loads(line) for line in r.stdout.splitlines() if line.strip()]


def sql_tab_ids():
    rows = sql_rows(
        "SELECT json_build_object('id', entity_id)::text FROM public.v_field_provenance "
        "WHERE kind='talent_tab' AND property='name' ORDER BY entity_id::bigint"
    )
    return [r["id"] for r in rows]


def sql_talent_rows(tab_id):
    if not re.fullmatch(r"[0-9]+", tab_id):
        raise RuntimeError("unexpected tab id " + repr(tab_id))
    rows = sql_rows(
        "SELECT json_build_object('id', t.entity_id, 'property', t.property, 'value', t.value_json)::text "
        "FROM public.v_field_provenance t "
        "WHERE t.kind='talent' AND t.entity_id IN ("
        "SELECT entity_id FROM public.v_field_provenance "
        "WHERE kind='talent' AND property='tab_id' AND (value_json #>> '{}') = '%s') "
        "ORDER BY t.entity_id, t.property" % tab_id
    )
    out = {}
    for r in rows:
        out.setdefault(r["id"], {})[r["property"]] = r["value"]
    return out


def max_rank_of(props):
    ranks = props.get("spell_ranks") or []
    return len([r for r in ranks if r])


def prereq_pairs_of(props):
    prq = props.get("prereq_talents") or []
    pairs = [{"id": int(p["talent_id"]), "rank": int(p["rank"])} for p in prq]
    pairs.sort(key=lambda x: (x["id"], x["rank"]))
    return pairs


class TreeParser(html.parser.HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.talents_scripts = 0
        self.tooltips_scripts = 0
        self.talents_script_bare = 0
        self.cells = []
        self._cur = None
        self._mode = None
        self._buf = []

    def handle_startendtag(self, tag, attrs):
        self.handle_starttag(tag, attrs)
        if tag not in ("img", "br", "hr", "input", "meta", "link"):
            self.handle_endtag(tag)

    def handle_starttag(self, tag, attrs):
        attr = dict(attrs)
        if tag == "script":
            src = attr.get("src", "")
            if src == "/static/talents.js":
                if "defer" in attr:
                    self.talents_scripts += 1
                else:
                    self.talents_script_bare += 1
            elif src == "/embed/tooltips.js" and "defer" in attr:
                self.tooltips_scripts += 1
            return
        cls = attr.get("class", "").split()
        if tag == "article" and "talent-cell" in cls:
            self._cur = {
                "id": attr.get("data-talent-id", ""),
                "max_rank": attr.get("data-max-rank"),
                "tier": attr.get("data-tier"),
                "prereq": attr.get("data-prereq"),
                "rank": attr.get("data-rank"),
                "rank_pips": "",
                "rank_text": "",
                "max_pips": "",
            }
            self.cells.append(self._cur)
            return
        if self._cur is None:
            return
        if tag == "span" and "talent-rank-pips" in cls:
            self._mode = "rank_pips"
            self._buf = []
        elif tag == "span" and "talent-rank-text" in cls:
            self._mode = "rank_text"
            self._buf = []
        elif tag == "span" and "talent-pips" in cls:
            self._mode = "max_pips"
            self._buf = []

    def handle_data(self, data):
        if self._cur is not None and self._mode is not None:
            self._buf.append(data)

    def handle_endtag(self, tag):
        if self._cur is not None and tag == "span" and self._mode is not None:
            self._cur[self._mode] = "".join(self._buf).strip()
            self._mode = None
            self._buf = []
        elif tag == "article" and self._cur is not None:
            self._cur = None
            self._mode = None
            self._buf = []


def parse_tree(body):
    p = TreeParser()
    p.feed(body)
    return p


def cell_by_id(parsed, tid):
    for c in parsed.cells:
        if c["id"] == tid:
            return c
    return None


def counter(body, name):
    m = re.search(r"data-" + name + r"[^>]*>(\d+)<", body)
    return int(m.group(1)) if m else None


def other_build(body):
    m = re.search(r'data-other-build="([^"]*)"', body)
    return m.group(1) if m else None


def has_notice(body):
    return NOTICE in body


# --- 0. deploy sha pin (read-only) ---
try:
    deploy_commit_path = "/home/ian/notthott-serve/deploy.commit"
    check_sha = "/home/ian/notthott-serve/check-sha.sh"
    with open(deploy_commit_path) as f:
        deployed = f.read().strip()
    r = subprocess.run([check_sha, deployed], capture_output=True, text=True, timeout=30)
    out = (r.stdout + r.stderr).strip()
    report("MATCH" in out, "deploy_sha_match", f"deployed={deployed[:12]} out={out.splitlines()[0] if out else ''!r}")
except Exception as e:
    report(False, "deploy_sha_match", f"err={e}")

# --- 1. SQL ground truth ---
try:
    tab_ids = sql_tab_ids()
    talent_maps = {tid: sql_talent_rows(tid) for tid in ("41", "61", "81")}
except Exception as e:
    report(False, "sql_ground_truth", f"err={e}")
    tab_ids, talent_maps = [], {}

# --- 2. static asset ---
scode, sraw = fetch_bytes("/static/talents.js")
sbody = sraw.decode("utf-8", "replace")
static_ok = (
    scode == 200
    and len(sbody) > 1500
    and "talent-planner" in sbody
    and "history.replaceState" in sbody
    and "fetch(" not in sbody
    and "XMLHttpRequest" not in sbody
)
report(static_ok, "static_talents_js", f"code={scode} bytes={len(sbody)} has_fetch={'fetch(' in sbody}")

# --- 3. tree page script tag + browse page has none ---
code41, body41 = fetch("/talents/41")
p41 = parse_tree(body41)
report(code41 == 200, "talents_41_http_200", f"code={code41}")
report(
    p41.talents_scripts == 1 and p41.talents_script_bare == 0,
    "tree_talents_script_once_defer",
    f"defer_count={p41.talents_scripts} bare_count={p41.talents_script_bare}",
)
report(p41.tooltips_scripts == 1, "tree_tooltips_script_once", f"count={p41.tooltips_scripts}")
bcode, bbody = fetch("/talents")
report(bcode == 200 and "/static/talents.js" not in bbody, "browse_page_no_planner_script", f"code={bcode}")

# --- 4. 10 sampled talents: data attributes vs SQL ---
sample = [("41", "36"), ("41", "32"), ("41", "26"), ("41", "1141"),
          ("61", "67"), ("61", "37"), ("61", "1649"),
          ("81", "87"), ("81", "421"), ("81", "86")]
page_cache = {"41": (code41, body41, p41)}
attr_ok = True
attr_errs = []
for tid, talent_id in sample:
    if tid not in page_cache:
        c, b = fetch(f"/talents/{tid}")
        page_cache[tid] = (c, b, parse_tree(b))
    c, b, parsed = page_cache[tid]
    cell = cell_by_id(parsed, talent_id)
    props = talent_maps.get(tid, {}).get(talent_id)
    if cell is None or props is None:
        attr_ok = False
        attr_errs.append(f"{tid}/{talent_id} missing cell={cell is not None} props={props is not None}")
        continue
    try:
        got_prereq = json.loads(cell["prereq"] or "[]")
    except Exception:
        got_prereq = None
    checks = {
        "max_rank": cell["max_rank"] == str(max_rank_of(props)),
        "tier": cell["tier"] == str(int(props.get("tier", 0) or 0)),
        "prereq": got_prereq == prereq_pairs_of(props),
        "data_rank_zero": cell["rank"] == "0",
        "has_id": cell["id"] == talent_id,
    }
    if not all(checks.values()):
        attr_ok = False
        attr_errs.append(f"{tid}/{talent_id} {checks} prereq={cell['prereq']!r} want={prereq_pairs_of(props)}")
report(
    attr_ok and len(sample) == 10,
    "data_attributes_match_sql_10",
    f"sampled={len(sample)} errs={attr_errs[:3]}",
)

# --- 5. SSR planner shell on /talents/41 ---
sql41 = talent_maps.get("41", {})
report(
    len(p41.cells) == len(sql41) and len(sql41) > 0,
    "tab_41_cell_count_vs_sql",
    f"rendered={len(p41.cells)} sql={len(sql41)}",
)
report(
    DISCLOSURE in body41 and body41.count(DISCLOSURE) == 1,
    "talents_41_disclosure_once",
    f"count={body41.count(DISCLOSURE)}",
)
report(
    re.search(r"<h2[^>]*>Talent planner</h2>", body41) is not None,
    "talents_41_planner_heading",
    f"len={len(body41)}",
)
report(
    counter(body41, "tree-spent") == 0 and counter(body41, "total-spent") == 0,
    "talents_41_initial_counters_zero",
    f"tree={counter(body41, 'tree-spent')} total={counter(body41, 'total-spent')}",
)

# --- 6. Server ?b= validation matrix ---
# Legal build: Fire 26:3 + 30:2.
code, body = fetch("/talents/41?b=26:3,30:2")
p = parse_tree(body)
c26 = cell_by_id(p, "26")
c30 = cell_by_id(p, "30")
legal_ok = (
    code == 200
    and c26 is not None and c26["rank"] == "3" and c26["rank_pips"] == "●●●○○" and c26["rank_text"] == "3/5"
    and c30 is not None and c30["rank"] == "2" and c30["rank_pips"] == "●●○○○"
    and counter(body, "tree-spent") == 5 and counter(body, "total-spent") == 5
    and not has_notice(body)
)
report(legal_ok, "b_legal_renders_pips_and_counters",
       f"code={code} r26={c26['rank'] if c26 else None} pips26={c26['rank_pips'] if c26 else None} "
       f"tree={counter(body, 'tree-spent')} total={counter(body, 'total-spent')} notice={has_notice(body)}")

code, body = fetch("/talents/41?b=99999:5")
report(code == 200 and has_notice(body) and counter(body, "tree-spent") == 0,
       "b_unknown_id_partial_ignored_notice",
       f"code={code} tree={counter(body, 'tree-spent')} notice={has_notice(body)}")

code, body = fetch("/talents/41?b=99999:5,26:3")
p = parse_tree(body)
c26 = cell_by_id(p, "26")
report(code == 200 and c26 is not None and c26["rank"] == "3" and has_notice(body),
       "b_unknown_id_legal_remainder_notice",
       f"code={code} r26={c26['rank'] if c26 else None} tree={counter(body, 'tree-spent')} notice={has_notice(body)}")

code, body = fetch("/talents/41?b=26:99")
p = parse_tree(body)
c26 = cell_by_id(p, "26")
report(code == 200 and c26 is not None and c26["rank"] == "0" and has_notice(body),
       "b_rank_over_max_ignored_notice",
       f"code={code} r26={c26['rank'] if c26 else None} notice={has_notice(body)}")

code, body = fetch("/talents/41?b=34:5")
p = parse_tree(body)
c34 = cell_by_id(p, "34")
report(code == 200 and c34 is not None and c34["rank"] == "0" and has_notice(body),
       "b_locked_tier_ignored_notice",
       f"code={code} r34={c34['rank'] if c34 else None} notice={has_notice(body)}")

code, body = fetch("/talents/41?b=36:1")
p = parse_tree(body)
c36 = cell_by_id(p, "36")
report(code == 200 and c36 is not None and c36["rank"] == "0" and has_notice(body),
       "b_prereq_locked_ignored_notice",
       f"code={code} r36={c36['rank'] if c36 else None} notice={has_notice(body)}")

# Over tree cap: every Fire talent at max rank (sum > 31) -> 31 rendered + notice.
fire_all = ",".join(f"{tid}:{max_rank_of(props)}" for tid, props in sorted(sql41.items(), key=lambda kv: int(kv[0])))
frost_all = ",".join(
    f"{tid}:{max_rank_of(props)}"
    for tid, props in sorted(talent_maps.get("61", {}).items(), key=lambda kv: int(kv[0]))
)
code, body = fetch("/talents/41?b=" + fire_all)
report(code == 200 and counter(body, "tree-spent") == 31 and has_notice(body),
       "b_over_tree_cap_truncated_notice",
       f"code={code} tree={counter(body, 'tree-spent')} notice={has_notice(body)}")

code, body = fetch("/talents/41?b=" + fire_all + "," + frost_all)
tot = counter(body, "total-spent")
report(code == 200 and tot is not None and 0 < tot <= 51 and has_notice(body),
       "b_over_total_cap_truncated_notice",
       f"code={code} total={tot} tree={counter(body, 'tree-spent')} notice={has_notice(body)}")

# Legal class-wide build: 26 Fire points + 25 Frost points = 51 total.
BUILD_FIRE26 = "26:5,30:5,34:5,27:3,28:2,31:3,29:1,1141:2"
BUILD_FROST25 = "37:4,38:3,63:3,64:2,66:2,69:1,70:2,73:5,1649:3"
BUILD_51 = BUILD_FIRE26 + "," + BUILD_FROST25
code, body = fetch("/talents/41?b=" + BUILD_51)
ob = other_build(body)
report(
    code == 200 and counter(body, "tree-spent") == 26 and counter(body, "total-spent") == 51
    and not has_notice(body) and ob == BUILD_FROST25,
    "b_class_build_51_sibling",
    f"code={code} tree={counter(body, 'tree-spent')} total={counter(body, 'total-spent')} "
    f"notice={has_notice(body)} other={ob!r}",
)
report(
    "Frost" in body and "[Frost]" in body,
    "b_class_build_sibling_line",
    f"has_frost={'Frost' in body}",
)

# Malformed ?b= mirrors the house bad-query-param 400 (same as /talents/abc).
code_abc_talent, _ = fetch("/talents/abc")
mal_ok = code_abc_talent == 400
mal_bad = []
for raw in ("abc", ":", "1:", ":1", "26:3,", "99999999999999999999:1", "26:1:2"):
    mc, mb = fetch("/talents/41?b=" + raw)
    if mc != 400 or "Invalid build link." not in mb:
        mal_ok = False
        mal_bad.append((raw, mc))
report(mal_ok, "b_malformed_400_mirrors_house", f"talents_abc={code_abc_talent} bad={mal_bad[:3]}")

code, body = fetch("/talents/41?b=")
report(code == 200 and not has_notice(body) and counter(body, "tree-spent") == 0,
       "b_empty_ignored_200", f"code={code} notice={has_notice(body)}")

# --- 7. Disclosure on all 27 tree pages (parse check) ---
disc_ok = 0
disc_errs = []
for tid in tab_ids:
    tc, tb = fetch(f"/talents/{tid}")
    heading = re.search(r"<h2[^>]*>Talent planner</h2>", tb) is not None
    if tc == 200 and tb.count(DISCLOSURE) == 1 and heading:
        disc_ok += 1
    else:
        disc_errs.append((tid, tc, tb.count(DISCLOSURE), heading))
report(len(tab_ids) == 27 and disc_ok == 27, "disclosure_all_27_tree_pages",
       f"tabs={len(tab_ids)} ok={disc_ok} errs={disc_errs[:3]}")

# --- 8. Playwright interaction + layout + JS-off ---
# Build fixtures (validated against SQL above):
#   build33one = 30 legal Fire points with 33 at rank 1 (36 prereq-locked, tier 6 unlocked)
#   build31    = 31 legal Fire points (tree cap reached)
#   BUILD_51   = 26 Fire + 25 Frost (class total cap reached)
BUILD33ONE = "23:2,26:5,27:3,28:2,29:1,30:5,31:3,33:1,34:5,25:1,1141:2"
BUILD31 = "23:2,24:2,25:3,26:5,27:3,28:2,29:1,30:5,31:3,34:5"

js_code = r'''
const { chromium } = require('playwright');
const base = process.argv[2];
const BUILD33ONE = process.argv[3];
const BUILD31 = process.argv[4];
const BUILD51 = process.argv[5];
const out = { results: [], keyboard: '', a11y: '' };
function rec(name, ok, detail) { out.results.push({ name, ok: !!ok, detail: detail === undefined ? '' : String(detail) }); }
async function state(page, id) {
  return page.evaluate((tid) => {
    const el = document.querySelector('article.talent-cell[data-talent-id="' + tid + '"]');
    if (!el) return null;
    const panel = document.getElementById('talent-planner');
    return {
      rank: el.dataset.rank,
      pips: el.querySelector('[data-rank-pips]').textContent,
      filled: (el.querySelector('[data-rank-pips]').textContent.match(/●/g) || []).length,
      text: el.querySelector('[data-rank-text]').textContent,
      tree: document.querySelector('[data-tree-spent]').textContent,
      total: document.querySelector('[data-total-spent]').textContent,
      url: location.pathname + location.search,
      noticeVisible: !!(panel.querySelector('[data-planner-notice]') && !panel.querySelector('[data-planner-notice]').hidden),
    };
  }, id);
}
async function clickCell(page, id) {
  await page.locator('article.talent-cell[data-talent-id="' + id + '"] [data-rank-text]').click();
}
async function shiftClickCell(page, id) {
  await page.locator('article.talent-cell[data-talent-id="' + id + '"] [data-rank-text]').click({ modifiers: ['Shift'] });
}
async function rightClickCell(page, id) {
  await page.locator('article.talent-cell[data-talent-id="' + id + '"] [data-rank-text]').click({ button: 'right' });
}
(async () => {
  const browser = await chromium.launch({ headless: true });
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, permissions: ['clipboard-read', 'clipboard-write'] });
  const page = await ctx.newPage();
  const errs = [];
  page.on('pageerror', (e) => errs.push(String(e)));

  // --- interaction: tier gating + 3 clicks + max rank ---
  const netReqs = [];
  page.on('request', (r) => {
    const rt = r.resourceType();
    if (rt === 'xhr' || rt === 'fetch') netReqs.push(r.url());
  });
  await page.goto(base + '/talents/41', { waitUntil: 'networkidle' });
  await clickCell(page, '26'); await clickCell(page, '26'); await clickCell(page, '26');
  let s = await state(page, '26');
  rec('tier0_3clicks_pips_3_of_5_tree_3_of_31',
      s && s.rank === '3' && s.pips === '●●●○○' && s.filled === 3 && s.text === '3/5' && s.tree === '3' && s.total === '3',
      JSON.stringify(s));
  await clickCell(page, '34');
  s = await state(page, '34');
  rec('tier1_locked_below_5', s && s.rank === '0', JSON.stringify(s));
  await clickCell(page, '26'); await clickCell(page, '26');
  await clickCell(page, '34');
  s = await state(page, '34');
  rec('tier1_addable_at_5', s && s.rank === '1' && s.tree === '6', JSON.stringify(s));
  for (let i = 0; i < 5; i++) await clickCell(page, '26');
  s = await state(page, '26');
  rec('max_rank_cap_5', s && s.rank === '5' && s.pips === '●●●●●' && s.filled === 5, JSON.stringify(s));
  rec('planner_no_xhr_or_fetch', netReqs.length === 0, JSON.stringify(netReqs.slice(0, 3)));

  // --- prereq gating ---
  await page.goto(base + '/talents/41?b=' + BUILD33ONE, { waitUntil: 'networkidle' });
  let b36 = await state(page, '36');
  await clickCell(page, '36');
  let a36 = await state(page, '36');
  rec('prereq_locked_at_rank1', b36.rank === '0' && a36.rank === '0' && a36.tree === '30', JSON.stringify(a36));
  await shiftClickCell(page, '25');
  let s25 = await state(page, '25');
  rec('shift_click_removes_point', s25.rank === '0' && s25.tree === '29', JSON.stringify(s25));
  await clickCell(page, '33');
  let s33 = await state(page, '33');
  rec('prereq_to_rank2', s33.rank === '2' && s33.tree === '30', JSON.stringify(s33));
  await clickCell(page, '36');
  let s36 = await state(page, '36');
  rec('prereq_addable_at_required_rank', s36.rank === '1' && s36.tree === '31' && s36.total === '31', JSON.stringify(s36));

  // --- stranded dependents ---
  await rightClickCell(page, '33');
  s33 = await state(page, '33');
  rec('remove_blocked_by_dependent', s33.rank === '2' && s33.tree === '31', JSON.stringify(s33));
  await rightClickCell(page, '36');
  s36 = await state(page, '36');
  rec('right_click_removes_dependent', s36.rank === '0' && s36.tree === '30', JSON.stringify(s36));
  await rightClickCell(page, '33');
  s33 = await state(page, '33');
  rec('remove_allowed_after_dependent_cleared', s33.rank === '1' && s33.tree === '29', JSON.stringify(s33));

  // --- tree cap 31 ---
  await page.goto(base + '/talents/41?b=' + BUILD31, { waitUntil: 'networkidle' });
  let cap = await state(page, '26');
  await clickCell(page, '1639');
  let cap2 = await state(page, '1639');
  rec('tree_cap_31', cap.tree === '31' && cap2.rank === '0' && cap2.tree === '31', JSON.stringify([cap, cap2]));

  // --- total cap 51 with sibling build ---
  await page.goto(base + '/talents/41?b=' + BUILD51, { waitUntil: 'networkidle' });
  let t51 = await state(page, '24');
  await clickCell(page, '24');
  let t51b = await state(page, '24');
  rec('total_cap_51', t51.tree === '26' && t51.total === '51' && t51b.rank === '0' && t51b.total === '51', JSON.stringify([t51, t51b]));
  const otherText = await page.locator('[data-planner-other]').innerText();
  rec('sibling_line_frost_25', otherText.includes('Frost') && otherText.includes('25'), otherText.replace(/\s+/g, ' '));

  // --- URL update + reload restore ---
  await page.goto(base + '/talents/41', { waitUntil: 'networkidle' });
  await clickCell(page, '26'); await clickCell(page, '26'); await clickCell(page, '26');
  await clickCell(page, '30'); await clickCell(page, '30');
  let u = await state(page, '26');
  rec('url_updates_with_b', u.url === '/talents/41?b=26:3,30:2', u.url);
  await page.reload({ waitUntil: 'networkidle' });
  let r26 = await state(page, '26');
  let r30 = await state(page, '30');
  rec('reload_restores_exact_pips',
      r26.rank === '3' && r26.pips === '●●●○○' && r30.rank === '2' && r30.pips === '●●○○○' && r26.tree === '5' && r26.total === '5',
      JSON.stringify([r26, r30]));

  // --- Copy link + JS-off SSR render ---
  await page.locator('[data-planner-copy]').click();
  await page.waitForTimeout(350);
  let copied = '';
  try { copied = await page.evaluate(() => navigator.clipboard.readText()); } catch (e) { copied = ''; }
  if (!copied) {
    copied = await page.locator('[data-planner-url]').innerText();
  }
  rec('copy_link_yields_build_url', copied.includes('/talents/41?b=26:3,30:2'), copied);
  const off = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 1440, height: 900 } });
  const offPage = await off.newPage();
  await offPage.goto(copied.trim(), { waitUntil: 'load' });
  const offState = await offPage.evaluate(() => {
    const el26 = document.querySelector('article.talent-cell[data-talent-id="26"]');
    const el30 = document.querySelector('article.talent-cell[data-talent-id="30"]');
    const pips = (el) => el.querySelector('[data-rank-pips]').textContent;
    return {
      r26: el26.dataset.rank, p26: pips(el26), filled26: (pips(el26).match(/●/g) || []).length,
      r30: el30.dataset.rank, p30: pips(el30),
      tree: document.querySelector('[data-tree-spent]').textContent,
      total: document.querySelector('[data-total-spent]').textContent,
      disclosure: !!document.querySelector('[data-planner-disclosure]'),
    };
  });
  rec('js_off_build_renders_ssr',
      offState.r26 === '3' && offState.filled26 === 3 && offState.r30 === '2' && offState.tree === '5' && offState.total === '5' && offState.disclosure,
      JSON.stringify(offState));
  await off.close();

  // --- keyboard a11y ---
  await page.goto(base + '/talents/41', { waitUntil: 'networkidle' });
  const btn = page.locator('article.talent-cell[data-talent-id="26"] [data-talent-add]');
  await btn.focus();
  const focused = await page.evaluate(() => document.activeElement && document.activeElement.getAttribute('data-talent-add') !== null);
  await page.keyboard.press('Enter');
  let kb = await state(page, '26');
  const enterAdded = kb.rank === '1';
  await page.keyboard.press('Shift+Enter');
  kb = await state(page, '26');
  const shiftRemoved = kb.rank === '0';
  out.keyboard = 'Tab/focus add button=' + focused + ' Enter->rank=' + (enterAdded ? '1' : 'x') + ' Shift+Enter->rank=' + kb.rank;
  rec('keyboard_enter_adds_shift_enter_removes', focused && enterAdded && shiftRemoved, out.keyboard);

  // --- reset ---
  await page.goto(base + '/talents/41?b=26:3,30:2', { waitUntil: 'networkidle' });
  await page.locator('[data-planner-reset]').click();
  let rs = await state(page, '26');
  let rs30 = await state(page, '30');
  rec('reset_clears_build', rs.rank === '0' && rs30.rank === '0' && rs.tree === '0' && rs.total === '0' && rs.url === '/talents/41',
      JSON.stringify([rs.rank, rs30.rank, rs.tree, rs.url]));

  rec('interaction_pageerrors_zero', errs.length === 0, JSON.stringify(errs.slice(0, 3)));
  await ctx.close();

  // --- layout + 12px floor at 1440x900 and 390x844 ---
  const vps = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];
  for (const vp of vps) {
    for (const route of ['/talents/41', '/talents/41?b=' + BUILD51]) {
      const c = await browser.newContext({ viewport: vp });
      const pg = await c.newPage();
      const pe = [];
      pg.on('pageerror', (e) => pe.push(String(e)));
      await pg.goto(base + route, { waitUntil: 'networkidle', timeout: 30000 });
      const info = await pg.evaluate(() => {
        const overflow = document.documentElement.scrollWidth - window.innerWidth;
        const main = document.querySelector('main');
        const bad = [];
        let min = 999;
        if (main) {
          for (const el of main.querySelectorAll('*')) {
            const st = getComputedStyle(el);
            if (st.display === 'none' || st.visibility === 'hidden') continue;
            if (el.getClientRects().length === 0) continue;
            const hasText = Array.from(el.childNodes).some(n => n.nodeType === 3 && n.textContent.trim().length > 0);
            if (!hasText) continue;
            const fs = parseFloat(st.fontSize);
            if (fs < min) min = fs;
            if (fs < 12) bad.push({ tag: el.tagName, cls: String(el.className), fs });
          }
        }
        const disc = document.querySelector('[data-planner-disclosure]');
        const panel = document.getElementById('talent-planner');
        let panelMin = 999;
        if (panel) {
          for (const el of panel.querySelectorAll('*')) {
            const st = getComputedStyle(el);
            if (st.display === 'none' || st.visibility === 'hidden') continue;
            if (el.getClientRects().length === 0) continue;
            const hasText = Array.from(el.childNodes).some(n => n.nodeType === 3 && n.textContent.trim().length > 0);
            if (!hasText) continue;
            const fs = parseFloat(st.fontSize);
            if (fs < panelMin) panelMin = fs;
          }
        }
        return {
          overflow,
          min,
          bad: bad.slice(0, 5),
          totalBad: bad.length,
          discFs: disc ? parseFloat(getComputedStyle(disc).fontSize) : 0,
          panelMin,
          hasMain: !!main,
        };
      });
      const tag = route.replace(/[^a-z0-9]+/gi, '_').replace(/^_+|_+$/g, '');
      rec('layout_' + tag + '_' + vp.width,
          pe.length === 0 && info.hasMain && info.overflow <= 1 && info.totalBad === 0 && info.min >= 12 && info.discFs >= 12 && info.panelMin >= 12,
          JSON.stringify({ errs: pe.length, overflow: info.overflow, min: info.min, bad: info.totalBad, discFs: info.discFs, panelMin: info.panelMin }));
      await c.close();
    }
  }

  await browser.close();
  console.log(JSON.stringify(out));
})().catch((e) => { console.error(String(e)); process.exit(2); });
'''

js_path = os.path.join(TMP_WORK, "pw_check.js")
with open(js_path, "w") as f:
    f.write(js_code)

node_env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
candidates = sorted(glob.glob("/home/ian/.npm/_npx/*/node_modules")) + ["/home/ian/.hermes/hermes-agent/.build/webapp-workspace/node_modules"]
for c in candidates:
    if os.path.isdir(os.path.join(c, "playwright")):
        cur = node_env.get("NODE_PATH") or ""
        node_env["NODE_PATH"] = c + ((":" + cur) if cur else "")
        break

try:
    np = subprocess.run(
        ["node", js_path, BASE, BUILD33ONE, BUILD31, BUILD_51],
        env=node_env, capture_output=True, text=True, timeout=300,
    )
    if np.returncode != 0:
        report(False, "playwright_run", f"rc={np.returncode} stderr={np.stderr[:300]}")
    else:
        pw = json.loads(np.stdout.strip().splitlines()[-1])
        for res in pw.get("results", []):
            report(res["ok"], "pw_" + res["name"], res["detail"][:300])
        if pw.get("keyboard"):
            print("A11Y keyboard: " + pw["keyboard"])
except Exception as e:
    report(False, "playwright_run", f"err={e}")

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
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

rm -rf "$TMP_WORK"
trap - EXIT INT TERM
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
