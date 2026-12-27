#!/usr/bin/env bash
# verify_travel.sh — Verify the /travel and /travel/nodes/{id} surface against
# read-only SQL on the client taxi statements and a self-started loopback preview
# (or an already-running server via EXTERNAL_BASE in GET-only mode).
#
# Env:
#   PORT          preview port (default 19120). Universal port gate: integer
#                 1024..65535 except 8123; ports <1024, 8123 and (in self-start
#                 mode) already-bound ports are refused (exit 2).
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql).
#                 Forced read-only via PGOPTIONS and DSN options. Only SELECT /
#                 read-only session settings are ever issued.
#   EXTERNAL_BASE optional already-running base URL (e.g. http://127.0.0.1:8123).
#                 GET-only mode: no build, no preview spawn, no non-GET HTTP
#                 requests, no browser or impeccable launches. Pre-fix servers
#                 return 404 for /travel and fail cleanly with FAIL lines and a
#                 PRE_FIX_SIGNATURE marker, exiting 1.
#
# Self-start mode runs gates (a)–(g):
#   a) /travel 200 + displayed flight-point / directed-path totals == SQL counts
#   b) >=12 sampled nodes across continent_id 0, 1, 30, 2991: rendered name,
#      outgoing/incoming counts, destination links and copper costs == SQL on
#      public.statements; negative controls 400 / 404 / honest 200 empty state
#   c) zero jargon strings outside <details>; closed details.prov-drawer with
#      layer/build/source strings inside
#   d) every <a href> on /travel page 1 and sampled node pages GETs 200, incl.
#      explicit pagination last-page link
#   e) Playwright at 1440x900 and 390x844: 12px computed font floor (incl. drawer
#      summary and open drawer), 0 horizontal overflow, JS-off rows + SVG +
#      route tables; impeccable detect clean at both viewports on /travel and
#      one node page
#   f) Method M measure_html from toolkit/scripts/density_budget.py against the
#      deploy budget file (fallback repo budget); /travel reading <= 800 and
#      /mounts reading reported alongside (budget file never modified)
#   g) PASS/FAIL lines + SUMMARY pass_count=N fail_count=M; exit 0 iff M == 0;
#      kills ONLY its own preview PID.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19120}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"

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

PY_BIN="/usr/bin/python3"
if [[ ! -x "$PY_BIN" ]]; then
  PY_BIN="$(command -v python3)"
fi

IS_EXTERNAL=0
SERVER_PID=""
TMP_WORK="$(mktemp -d "${TMPDIR:-/var/tmp}/verify-travel.XXXXXX")"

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
  echo "Using EXTERNAL_BASE=$BASE_URL in GET-only mode (no preview started)"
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
  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "$ICONS_DIR" \
    >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  ready=0
  for _ in $(seq 1 80); do
    if curl -sf -o /dev/null "http://127.0.0.1:${PORT}/health"; then
      ready=1
      break
    fi
    sleep 0.25
  done
  if [[ "$ready" != "1" ]]; then
    echo "FAIL preview_not_ready port=$PORT"
    tail -20 "$TMP_WORK/server.log" || true
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
fi

BASE_URL="$BASE_URL" ROOT="$ROOT" DSN_RO="$DSN_RO" IS_EXTERNAL="$IS_EXTERNAL" \
  TMPDIR=/tmp PYTHONDONTWRITEBYTECODE=1 "$PY_BIN" -B - <<'PY'
import copy
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request

from bs4 import BeautifulSoup

sys.dont_write_bytecode = True

BASE = os.environ["BASE_URL"].rstrip("/")
ROOT = os.environ["ROOT"]
DSN = os.environ["DSN_RO"]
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


def get(path_or_url, timeout=40):
    url = path_or_url if path_or_url.startswith("http") else BASE + path_or_url
    req = urllib.request.Request(url, method="GET", headers={"User-Agent": "verify-travel/1.0"})
    try:
        with OPENER.open(req, timeout=timeout) as r:
            return r.status, r.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, repr(e)


def sql_json(query, timeout=60):
    q = "set default_transaction_read_only=on; set statement_timeout='45s'; select coalesce(json_agg(_t), '[]'::json)::text from (" + query + ") _t;"
    r = subprocess.run(
        ["psql", "-q", "-X", "-At", DSN, "-v", "ON_ERROR_STOP=1", "-c", q],
        capture_output=True, text=True, timeout=timeout, env=PSQL_ENV,
    )
    if r.returncode != 0:
        raise RuntimeError("psql failed: " + r.stderr[:300])
    txt = r.stdout.strip()
    return json.loads(txt) if txt else []


# ---------------- SQL ground truth (read-only) ----------------
try:
    sql_node_cnt = int(sql_json(
        "SELECT count(DISTINCT entity_id) AS c FROM public.statements WHERE kind='taxi_node' AND property='node_name'"
    )[0]["c"])
    sql_path_cnt = int(sql_json(
        "SELECT count(DISTINCT entity_id) AS c FROM public.statements WHERE kind='taxi_path' AND property='cost'"
    )[0]["c"])
    nodes_sql = sql_json(
        "SELECT entity_id, "
        "max(value_json #>> '{}') FILTER (WHERE property='node_name') AS name, "
        "(max(value_json::text) FILTER (WHERE property='continent_id'))::int AS continent_id "
        "FROM public.statements WHERE kind='taxi_node' GROUP BY entity_id"
    )
    paths_sql = sql_json(
        "SELECT entity_id, "
        "(max(value_json::text) FILTER (WHERE property='from_node'))::bigint AS from_node, "
        "(max(value_json::text) FILTER (WHERE property='to_node'))::bigint AS to_node, "
        "(max(value_json::text) FILTER (WHERE property='cost'))::bigint AS cost "
        "FROM public.statements WHERE kind='taxi_path' GROUP BY entity_id"
    )
except Exception as e:
    report(False, "sql_ground_truth_query", repr(e)[:200])
    print(f"SUMMARY pass_count={P} fail_count={F}", flush=True)
    sys.exit(1)

nodes_by_id = {str(n["entity_id"]): n for n in nodes_sql}
out_by_from = {}
in_by_to = {}
for p in paths_sql:
    out_by_from.setdefault(str(p["from_node"]), []).append(p)
    in_by_to.setdefault(str(p["to_node"]), []).append(p)

# ---------------- a) /travel 200 + summary totals == SQL ----------------
st_t, html_t = get("/travel")
if st_t != 200:
    report(False, "travel_browse_status", f"status={st_t} expected=200")
    if IS_EXTERNAL:
        print(f"PRE_FIX_SIGNATURE /travel returned HTTP {st_t} on EXTERNAL_BASE={BASE} (expected 200; /travel missing on pre-fix server)", flush=True)
        report(False, "PRE_FIX_SIGNATURE_travel_missing", f"http={st_t}")
    else:
        print("PRE_FIX_SIGNATURE /travel not served (HTTP %d) — cannot run route parity" % st_t, flush=True)
        print(f"SUMMARY pass_count={P} fail_count={F}", flush=True)
        sys.exit(1)
    if IS_EXTERNAL:
        print(f"SUMMARY pass_count={P} fail_count={F}", flush=True)
        sys.exit(1)
else:
    report(True, "travel_browse_status", "status=200")
    soup_t = BeautifulSoup(html_t, "html.parser")
    sum_el = soup_t.select_one(".travel-summary")
    fp_got = int(sum_el.get("data-flight-points", "-1")) if sum_el else -1
    fp_paths = int(sum_el.get("data-flight-paths", "-1")) if sum_el else -1
    txt_has_fp = sum_el is not None and f"{sql_node_cnt} flight points" in sum_el.get_text(" ", strip=True)
    txt_has_path = sum_el is not None and f"{sql_path_cnt} directed flight paths" in sum_el.get_text(" ", strip=True)
    report(
        fp_got == sql_node_cnt and fp_paths == sql_path_cnt and txt_has_fp and txt_has_path,
        "a_totals_match_sql",
        f"flight_points={fp_got}/{sql_node_cnt} paths={fp_paths}/{sql_path_cnt}",
    )

    # ---------------- b) per-row SQL accuracy on >=12 sampled nodes across 0,1,30,2991 ----------------
    sample_ids = []
    for cid, want_n in [(0, 5), (1, 5), (30, 2), (2991, 1)]:
        cand = [n["entity_id"] for n in sorted(nodes_sql, key=lambda x: int(x["entity_id"])) if n["continent_id"] == cid]
        sample_ids.extend(cand[:want_n])
    sample_ok = len(sample_ids) >= 12 and {nodes_by_id[i]["continent_id"] for i in sample_ids} == {0, 1, 30, 2991}

    browse_bad = []
    detail_bad = []
    for nid in sample_ids:
        n = nodes_by_id[nid]
        want_name = n["name"]
        want_out = out_by_from.get(nid, [])
        want_in = in_by_to.get(nid, [])

        # Browse filtered by exact name (case-insensitive substring match still isolates exact node).
        qpath = "/travel?q=" + urllib.parse.quote(want_name)
        st_b, h_b = get(qpath)
        sb = BeautifulSoup(h_b, "html.parser")
        row = sb.select_one(f'tr.travel-row[data-node-id="{nid}"]')
        if st_b != 200 or row is None:
            browse_bad.append((nid, "row_missing", st_b))
        else:
            link = row.select_one("a.node-link[href]")
            link_txt = link.get_text(strip=True) if link else ""
            href = link.get("href") if link else ""
            out_span = row.select_one(".outgoing-count")
            in_span = row.select_one(".incoming-count")
            out_txt = int(out_span.get_text(strip=True)) if out_span and out_span.get_text(strip=True).isdigit() else -1
            in_txt = int(in_span.get_text(strip=True)) if in_span and in_span.get_text(strip=True).isdigit() else -1
            cont_el = row.select_one(".continent-cell")
            cont_txt = cont_el.get_text(strip=True) if cont_el else ""
            cont_ok = cont_txt != ""
            if (link_txt != f"[{want_name}]" or href != f"/travel/nodes/{nid}"
                    or int(row.get("data-outgoing", -1)) != len(want_out) or out_txt != len(want_out)
                    or int(row.get("data-incoming", -1)) != len(want_in) or in_txt != len(want_in)
                    or not cont_ok):
                browse_bad.append((nid, link_txt, href, out_txt, len(want_out), in_txt, len(want_in)))

        # Detail page outgoing routes multiset (to_node, cost) + links + names + copper text.
        st_d, h_d = get(f"/travel/nodes/{nid}")
        sd = BeautifulSoup(h_d, "html.parser")
        h1 = sd.find("h1")
        h1_txt = h1.get_text(strip=True) if h1 else ""
        got_out = []
        got_pairs = []
        link_issues = []
        for tr in sd.select("table.outgoing-table tr.outgoing-row"):
            tid = tr.get("data-to-node", "")
            cc = tr.get("data-cost-copper", "")
            try:
                cc_int = int(cc)
            except ValueError:
                cc_int = None
            got_out.append((int(tid) if tid.lstrip("-").isdigit() else tid, cc_int))
            a = tr.select_one("a.route-link[href]")
            if int(tid) == 0:
                # Endpoint 0 is an unassigned sentinel, never linked.
                if a is not None:
                    link_issues.append(("sentinel_linked", tid))
                continue
            exp_href = f"/travel/nodes/{tid}"
            exp_name = nodes_by_id.get(tid, {}).get("name", "")
            if a is None or a.get("href") != exp_href or a.get_text(strip=True) != f"[{exp_name}]":
                link_issues.append(("link_mismatch", tid, a.get_text(strip=True) if a else None))
            cost_cell = tr.select_one(".route-cost")
            ctext = cost_cell.get_text(" ", strip=True) if cost_cell else ""
            if cc_int == 0 and ctext.strip() != "0 copper":
                link_issues.append(("zero_cost_not_plain", ctext))
            elif cc_int not in (None, 0) and (str(cc_int) not in ctext):
                link_issues.append(("raw_copper_missing_in_text", cc_int, ctext))
        want_out_tuples = sorted((p["to_node"], p["cost"]) for p in want_out)
        if (st_d != 200 or h1_txt != want_name or sorted(got_out) != want_out_tuples
                or len(sd.select("table.incoming-table tr.incoming-row")) != len(want_in)
                or link_issues):
            detail_bad.append((nid, st_d, h1_txt, len(got_out), len(want_out), link_issues[:3]))

    report(sample_ok and not browse_bad and not detail_bad and len(sample_ids) >= 12,
           "b_row_accuracy_sql_oracle_13_nodes_4_continents",
           f"sampled={len(sample_ids)} cids={sorted({nodes_by_id[i]['continent_id'] for i in sample_ids})} browse_bad={browse_bad[:3]} detail_bad={detail_bad[:3]}")

    # Negative controls.
    st_abc, _ = get("/travel/nodes/abc")
    st_999, _ = get("/travel/nodes/999999")
    report(st_abc == 400 and st_999 == 404, "b_negative_id_controls_400_404", f"abc={st_abc} 999999={st_999}")

    st_e, h_e = get("/travel?q=" + urllib.parse.quote("zzzz-no-such-flight-point-99999"))
    se = BeautifulSoup(h_e, "html.parser")
    e_rows = len(se.select("tr.travel-row"))
    e_links = [a.get("href") for a in se.select("main a[href]")]
    e_dead = []
    for h in e_links:
        u = urllib.parse.urljoin(BASE + "/", h)
        sc_e, _ = get(u)
        if sc_e != 200:
            e_dead.append((h, sc_e))
    e_text = se.find("main").get_text(" ", strip=True) if se.find("main") else ""
    report(st_e == 200 and e_rows == 0 and "0" in e_text and ("No flight points match" in e_text) and not e_dead,
           "b_nonexistent_q_honest_empty_no_dead_links",
           f"status={st_e} rows={e_rows} dead_links={e_dead}")

    # Continent filter for 30 and 2991 returns real rows matching SQL continent_id.
    cont_filter_bad = []
    for cid in [0, 1, 30, 2991]:
        st_c, h_c = get(f"/travel?continent={cid}")
        sc = BeautifulSoup(h_c, "html.parser")
        row_cids = {tr.get("data-continent-id") for tr in sc.select("tr.travel-row")}
        want_c = [str(n["entity_id"]) for n in nodes_sql if n["continent_id"] == cid]
        if st_c != 200 or row_cids != {str(cid)} or (len(want_c) <= 50 and len(sc.select("tr.travel-row")) != len(want_c)):
            cont_filter_bad.append((cid, st_c, sorted(row_cids)))
    report(not cont_filter_bad, "b_continent_select_real_values_filter", f"bad={cont_filter_bad}")

    # Pagination invalid / overflow conventions.
    p_codes = {u: get(u)[0] for u in ["/travel?page=abc", "/travel?page=0", "/travel?page=-1", "/travel?page=9999"]}
    report(p_codes["/travel?page=abc"] == 400 and p_codes["/travel?page=0"] == 400
           and p_codes["/travel?page=-1"] == 400 and p_codes["/travel?page=9999"] == 404,
           "b_page_validation_400_and_overflow_404", str(p_codes))

    # ---------------- c) jargon + provenance drawers ----------------
    jargon = ["statement model", "held layer", "v_field_provenance", "winning statement", "Provenance-first", "tweaks-forever"]
    c_pages = [("/travel", html_t)] + [(f"/travel/nodes/{i}", get(f"/travel/nodes/{i}")[1]) for i in sample_ids[:3]]
    jargon_bad = []
    drawer_bad = []
    for pname, html in c_pages:
        soup = BeautifulSoup(html, "html.parser")
        outside = " ".join(t for t in soup.find_all(string=True) if t.find_parent("details") is None).lower()
        for j in jargon:
            if j.lower() in outside:
                jargon_bad.append((pname, j))
        drawers = soup.select("details.prov-drawer")
        if not drawers:
            drawer_bad.append((pname, "none_present"))
        else:
            for d in drawers:
                if d.has_attr("open"):
                    drawer_bad.append((pname, "has_open_attr"))
            dtext = drawers[0].get_text(" ", strip=True)
            for sub in ("layer", "source", "build", "client"):
                if sub not in dtext or ("1.60.1.71619" not in dtext and "build:" not in dtext):
                    drawer_bad.append((pname, "missing_meta_in_drawer", sub))
    report(not jargon_bad and not drawer_bad and len(c_pages) == 4,
           "c_no_jargon_outside_details_and_closed_prov_drawers",
           f"pages={len(c_pages)} jargon_bad={jargon_bad} drawer_bad={drawer_bad[:3]}")

    # ---------------- d) every <a href> 200 + last-page link ----------------
    href_bad = []
    checked_hrefs = 0
    pages_for_links = [("/travel", html_t)] + [(f"/travel/nodes/{i}", c_pages[idx + 1][1]) for idx, i in enumerate(sample_ids[:3])]
    for pname, html in pages_for_links:
        soup = BeautifulSoup(html, "html.parser")
        hrefs = sorted({a["href"] for a in soup.find_all("a", href=True)})
        for h in hrefs:
            u = urllib.parse.urljoin(BASE + "/", h)
            parsed = urllib.parse.urlsplit(u)
            base_p = urllib.parse.urlsplit(BASE)
            if parsed.scheme in ("http", "https") and parsed.netloc != base_p.netloc:
                continue  # external third-party links are not loopback surface routes
            sc, _ = get(u)
            checked_hrefs += 1
            if sc != 200:
                href_bad.append((pname, h, sc))
    last_href = soup_t.select_one("a.pager-last[href]")
    last_ok = False
    if last_href is not None:
        sc_l, _ = get(last_href["href"])
        last_ok = sc_l == 200
    report(not href_bad and last_ok, "d_all_anchors_200_and_last_page_link",
           f"checked_hrefs={checked_hrefs} bad={href_bad[:5]} last_href={(last_href['href'] if last_href else None)} last_ok={last_ok}")

    # ---------------- f) Method M density against budget file ----------------
    budget_path = "/home/ian/notthott-serve/deploy/toolkit/density-budget.json"
    if not os.path.exists(budget_path):
        budget_path = os.path.join(ROOT, "toolkit", "density-budget.json")
    import importlib.util
    spec = importlib.util.spec_from_file_location("density_budget", os.path.join(ROOT, "toolkit", "scripts", "density_budget.py"))
    db = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(db)
    budget_data = json.load(open(budget_path, encoding="utf-8"))
    m_travel = db.measure_html(html_t)
    st_m, html_mounts = get("/mounts")
    m_mounts = db.measure_html(html_mounts) if st_m == 200 else {"reading": -1}
    cap = 800
    report(m_travel["reading"] <= cap,
           "f_density_method_m_within_house_800_reading_cap",
           f"travel_reading={m_travel['reading']} mounts_reading={m_mounts['reading']} budget_routes={len(budget_data.get('routes', []))} budget={budget_path} detail={m_travel}")

# ---------------- e) Playwright + impeccable (self-start only) ----------------
if not IS_EXTERNAL:
    node_with_svg = max((str(n["entity_id"]) for n in nodes_sql), key=lambda x: len(out_by_from.get(x, [])))
    detail_url_path = f"/travel/nodes/{node_with_svg}"

    try:
        from playwright.sync_api import sync_playwright

        font_overflow_fails = []
        with sync_playwright() as p:
            browser = p.chromium.launch(args=["--no-sandbox", "--disable-dev-shm-usage"])
            for w, h in [(1440, 900), (390, 844)]:
                ctx = browser.new_context(viewport={"width": w, "height": h})
                pg = ctx.new_page()
                for path, tag in [("/travel", "browse"), (detail_url_path, "detail")]:
                    pg.goto(BASE + path, wait_until="domcontentloaded")
                    for state in ("closed", "open"):
                        if state == "open":
                            pg.evaluate("() => document.querySelectorAll('details.prov-drawer').forEach(d => { d.open = true; })")
                        res = pg.evaluate("""() => {
                            const out = {sw: document.documentElement.scrollWidth, iw: window.innerWidth, small: [], summaryBad: []};
                            const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT, {
                                acceptNode(n) {
                                    if (!n.textContent || !n.textContent.trim()) return NodeFilter.FILTER_REJECT;
                                    let el = n.parentElement;
                                    while (el) {
                                        const t = el.tagName;
                                        if (t === 'SCRIPT' || t === 'STYLE' || t === 'NOSCRIPT' || t === 'SVG') return NodeFilter.FILTER_REJECT;
                                        el = el.parentElement;
                                    }
                                    return NodeFilter.FILTER_ACCEPT;
                                }
                            });
                            let node;
                            while ((node = walker.nextNode())) {
                                const el = node.parentElement;
                                const fs = parseFloat(getComputedStyle(el).fontSize);
                                if (fs < 12) out.small.push([el.tagName, el.className, fs, node.textContent.trim().slice(0, 30)]);
                            }
                            document.querySelectorAll('details.prov-drawer > summary').forEach(s => {
                                const fs = parseFloat(getComputedStyle(s).fontSize);
                                if (fs < 12) out.summaryBad.push([s.className, fs]);
                            });
                            return out;
                        }""")
                        if res["sw"] > res["iw"] + 1 or res["small"] or res["summaryBad"]:
                            font_overflow_fails.append((w, tag, state, res["sw"], res["iw"], res["small"][:3], res["summaryBad"][:3]))
                ctx.close()

            # JS-off rendering of browse rows + detail SVG + route tables.
            jctx = browser.new_context(viewport={"width": 1440, "height": 900}, java_script_enabled=False)
            jpg = jctx.new_page()
            jpg.goto(BASE + "/travel", wait_until="domcontentloaded")
            js_off_rows = jpg.locator("tr.travel-row").count()
            jpg.goto(BASE + detail_url_path, wait_until="domcontentloaded")
            js_off_poly = jpg.locator('svg[role="img"] polyline').count()
            js_off_routes = jpg.locator("table.route-table tr.route-row").count()
            jctx.close()
            browser.close()

        report(not font_overflow_fails and js_off_rows >= 50 and js_off_poly > 0 and js_off_routes > 0,
               "e_playwright_12px_floor_zero_overflow_and_js_off",
               f"font_fails={font_overflow_fails[:2]} js_off_rows={js_off_rows} js_off_poly={js_off_poly} js_off_routes={js_off_routes} detail={detail_url_path}")
    except Exception as e:
        report(False, "e_playwright_exception", repr(e)[:300])

    # Impeccable detector clean on /travel and one node page at both viewports.
    imp_candidates = [
        os.path.expanduser("~/.hermes/skills/creative/impeccable/scripts/impeccable"),
        os.path.expanduser("~/.hermes/profiles/bender/skills/creative/impeccable/scripts/impeccable"),
    ]
    imp_bin = next((p for p in imp_candidates if os.path.exists(p)), None)
    if not imp_bin:
        report(False, "e_impeccable_binary_found", "impeccable binary not found")
    else:
        os.makedirs("/tmp/imp-tmp", exist_ok=True)
        imp_env = dict(os.environ, TMPDIR="/tmp/imp-tmp", PYTHONDONTWRITEBYTECODE="1")
        imp_bad = []
        for page in ["/travel", detail_url_path]:
            for vp in ["1440x900", "390x844"]:
                try:
                    r = subprocess.run(
                        [imp_bin, "detect", BASE + page, "--json", "--viewport", vp],
                        env=imp_env, capture_output=True, text=True, timeout=180,
                    )
                    data = json.loads(r.stdout or "[]")
                    if isinstance(data, dict):
                        data = data.get("findings", [])
                    non_adv = [f for f in data if not (f.get("advisory") is True or f.get("severity") == "advisory")]
                    if non_adv:
                        imp_bad.append((page, vp, len(data), len(non_adv), non_adv[:2]))
                except Exception as e:
                    imp_bad.append((page, vp, "exception", repr(e)[:150]))
        report(not imp_bad, "e_impeccable_clean_both_viewports", f"findings={imp_bad[:2]}")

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
