#!/usr/bin/env bash
# verify_dunzone_json_cells.sh — Verify dungeon + zone Fields & provenance Value cells
# never leak raw JSON outside <details>; structured values render human summaries and
# the raw payload stays inside the row's provenance drawer.
#
# Env:
#   PORT          loopback preview port (default 19041; any free loopback port in
#                 1024..65535 except 8123; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#   PROD_BASE     candidate-vs-prod comparison base (default http://127.0.0.1:8123,
#                 read-only HTTP GET only).
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT (1024..65535 except 8123) against oracle_v2_b1_prod_02a730c3 read-only,
# checks 10 dungeon pages (36, 109, 249, 349, 531, 209, 13, 409, 0, 189) and 6 zone
# pages (12, 40, 409, 17, 38, 16591), sweeps <main> Value cells outside <details>,
# verifies API fields parity vs prod, trap-kills its preview PID and verifies port free.
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19041}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
PROD_BASE="${PROD_BASE:-http://127.0.0.1:8123}"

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

TMP_WORK="$(mktemp -d /tmp/verify-dunzone-json-cells.XXXXXX)"
SERVER_PID=""
SELF_STARTED=0

stop_preview() {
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
  stop_preview
  if [[ "$SELF_STARTED" == "1" ]]; then
    if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
      echo "WARN port_still_bound_after_cleanup port=$PORT"
    else
      echo "PORT_FREE port=$PORT"
    fi
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
else
  if ! [[ "$PORT" =~ ^[0-9]+$ ]] || [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ] || [ "$PORT" -eq 8123 ]; then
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
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" \
    --map-art-dir "${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  SELF_STARTED=1

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/dungeons/36" 2>/dev/null || true)"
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

PROD_BASE_URL="${PROD_BASE%/}"

python3 - "$BASE_URL" "$PROD_BASE_URL" <<'PY'
import json
import re
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
PROD = sys.argv[2].rstrip("/")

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
        req = urllib.request.Request(base + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


RAW_FRAGMENTS = ('{"', '": "')


def looks_raw_json(text):
    t = (text or "").strip()
    return t.startswith("[") or t.startswith("{") or any(f in t for f in RAW_FRAGMENTS)


class FieldPageParser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.in_main = False
        self.main_depth = 0
        self.details_depth = 0
        self.rows = []
        self.cur_row = None
        self.cur_cell_parts = None
        self.notthott_count = 0
        self.tooltip_scripts = 0
        self.zonemap_scripts = 0
        self.pin_stats = {"zone-pin": 0, "zone-spawn-pin": 0, "rare-spawn-pin": 0, "rare-spawn-pins": 0}
        self.data_pin_kind = 0

    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if tag == "main":
            self.main_depth += 1
            self.in_main = True
        if tag == "details":
            self.details_depth += 1
        if d.get("data-notthott") is not None:
            self.notthott_count += 1
        if tag == "script":
            src = d.get("src", "")
            if src == "/embed/tooltips.js":
                self.tooltip_scripts += 1
            if src == "/static/zonemap.js":
                self.zonemap_scripts += 1
        tokens = d.get("class", "").split()
        if "zone-spawn-pin" in tokens:
            self.pin_stats["zone-spawn-pin"] += 1
        elif "zone-pin" in tokens:
            self.pin_stats["zone-pin"] += 1
        if "rare-spawn-pin" in tokens:
            self.pin_stats["rare-spawn-pin"] += 1
        if "rare-spawn-pins" in tokens:
            self.pin_stats["rare-spawn-pins"] += 1
        if "data-pin-kind" in d:
            self.data_pin_kind += 1

        if self.in_main and tag == "tr" and "data-field" in d:
            self.cur_row = {"field": d["data-field"], "cells": [], "details_parts": []}
            self.cur_cell_parts = None
        elif self.cur_row is not None and tag in ("td", "th") and self.details_depth == 0:
            self.cur_cell_parts = []

    def handle_startendtag(self, tag, attrs):
        self.handle_starttag(tag, attrs)

    def handle_endtag(self, tag):
        if tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
        elif tag in ("td", "th") and self.cur_row is not None and self.cur_cell_parts is not None:
            self.cur_row["cells"].append("".join(self.cur_cell_parts))
            self.cur_cell_parts = None
        elif tag == "tr" and self.cur_row is not None:
            if self.cur_cell_parts is not None:
                self.cur_row["cells"].append("".join(self.cur_cell_parts))
                self.cur_cell_parts = None
            self.cur_row["details"] = "".join(self.cur_row["details_parts"])
            self.rows.append(self.cur_row)
            self.cur_row = None
        if tag == "main":
            self.in_main = False
            self.main_depth = 0

    def handle_data(self, data):
        if not self.in_main:
            return
        if self.details_depth > 0:
            if self.cur_row is not None:
                self.cur_row["details_parts"].append(data)
        elif self.cur_row is not None and self.cur_cell_parts is not None:
            self.cur_cell_parts.append(data)


def parse_page(html):
    p = FieldPageParser()
    p.feed(html)
    p.close()
    return p


def norm(s):
    return " ".join((s or "").split())


def value_cell(row):
    cells = row["cells"]
    if len(cells) < 2:
        return None
    return norm(cells[1])


def row_details(row):
    return " ".join((row.get("details") or "").split())


def find_row(p, field):
    matches = [r for r in p.rows if r["field"] == field]
    return matches[0] if matches else None


def drawer_has_raw(drawer, count):
    if count > 0:
        return '{"' in drawer and '"id"' in drawer
    return "[]" in drawer or "null" in drawer


# 0. /embed/tooltips.js still served.
st_js, body_js = fetch(BASE, "/embed/tooltips.js")
report(st_js == 200 and len(body_js) > 1000 and "data-notthott" in body_js,
       "embed_tooltips_js", f"status={st_js} len={len(body_js)}")

DUNGEONS = [36, 109, 249, 349, 531, 209, 13, 409, 0, 189]
ZONES = [12, 40, 409, 17, 38, 16591]

for did in DUNGEONS:
    st, html = fetch(BASE, f"/dungeons/{did}")
    pst, phtml = fetch(PROD, f"/dungeons/{did}")
    ast, raw_api = fetch(BASE, f"/api/v1/dungeons/{did}")
    past, praw_api = fetch(PROD, f"/api/v1/dungeons/{did}")
    p = parse_page(html)

    if st == 404:
        other_raw = []
        for r in p.rows:
            v = value_cell(r)
            if v is not None and looks_raw_json(v):
                other_raw.append((r["field"], v[:80]))
        report(st == 404 and pst == 404 and ast == 404 and past == 404,
               f"dungeon_{did}_honest_404",
               f"html={st}/{pst} api={ast}/{past}")
        report(len(other_raw) == 0,
               f"dungeon_{did}_main_sweep_other_raw_value_cells",
               f"leaks={other_raw}")
        pp = parse_page(phtml)
        report(p.tooltip_scripts == pp.tooltip_scripts and p.notthott_count == pp.notthott_count,
               f"dungeon_{did}_notthott_unchanged_vs_prod",
               f"scripts={p.tooltip_scripts}/{pp.tooltip_scripts} notthott={p.notthott_count}/{pp.notthott_count}")
        continue

    if st != 200 or ast != 200:
        report(False, f"dungeon_{did}_fetch", f"html={st} api={ast} prod_html={pst} prod_api={past}")
        continue

    try:
        api = json.loads(raw_api)
    except Exception as exc:
        report(False, f"dungeon_{did}_api_parse", f"err={exc}")
        continue
    fields = api.get("fields") or {}
    if not isinstance(fields, dict):
        fields = {}
    enc_val = fields.get("encounters")
    enc_list = enc_val if isinstance(enc_val, list) else []
    act_val = fields.get("group_finder_activities")
    act_list = act_val if isinstance(act_val, list) else []
    m_expected = sum(1 for e in enc_list if isinstance(e, dict) and e.get("boss_npc") is not None)

    # encounters
    row = find_row(p, "encounters")
    val = value_cell(row) if row else None
    report(row is not None and val is not None and not looks_raw_json(val),
           f"dungeon_{did}_encounters_value_no_raw_json",
           f"value={val!r}" if val is not None else "row missing")
    m = re.fullmatch(r"(\d+) encounters · (\d+) with boss NPC links", val or "")
    report(m is not None,
           f"dungeon_{did}_encounters_summary_marker",
           f"value={val!r}")
    n_html, m_html = (int(m.group(1)), int(m.group(2))) if m else (-1, -1)
    report(m is not None and n_html == len(enc_list) and m_html == m_expected,
           f"dungeon_{did}_encounters_counts_match_api",
           f"html={n_html},{m_html} api={len(enc_list)},{m_expected}")
    drawer = row_details(row) if row else ""
    report(row is not None and drawer_has_raw(drawer, len(enc_list)),
           f"dungeon_{did}_encounters_raw_in_drawer",
           f"drawer_len={len(drawer)}")

    # group_finder_activities
    row = find_row(p, "group_finder_activities")
    val = value_cell(row) if row else None
    report(row is not None and val is not None and not looks_raw_json(val),
           f"dungeon_{did}_group_finder_value_no_raw_json",
           f"value={val!r}" if val is not None else "row missing")
    m = re.fullmatch(r"(\d+) group-finder activities", val or "")
    report(m is not None,
           f"dungeon_{did}_group_finder_summary_marker",
           f"value={val!r}")
    n_html = int(m.group(1)) if m else -1
    report(m is not None and n_html == len(act_list),
           f"dungeon_{did}_group_finder_counts_match_api",
           f"html={n_html} api={len(act_list)}")
    drawer = row_details(row) if row else ""
    report(row is not None and drawer_has_raw(drawer, len(act_list)),
           f"dungeon_{did}_group_finder_raw_in_drawer",
           f"drawer_len={len(drawer)}")

    # sweep entire <main> for any OTHER raw-JSON Value cell
    other_raw = []
    for r in p.rows:
        if r["field"] in ("encounters", "group_finder_activities"):
            continue
        v = value_cell(r)
        if v is not None and looks_raw_json(v):
            other_raw.append((r["field"], v[:80]))
    report(len(other_raw) == 0,
           f"dungeon_{did}_main_sweep_other_raw_value_cells",
           f"leaks={other_raw}")

    # boss/loot tooltips intact: data-notthott count unchanged vs prod, script tag 1
    pp = parse_page(phtml)
    report(p.tooltip_scripts == 1 and p.notthott_count == pp.notthott_count,
           f"dungeon_{did}_tooltips_intact",
           f"scripts={p.tooltip_scripts} notthott={p.notthott_count} prod_notthott={pp.notthott_count}")

    # API fields candidate == prod deep-equal
    api_ok = False
    api_detail = f"prod_status={past}"
    if past == 200:
        try:
            papi = json.loads(praw_api)
            pfields = papi.get("fields") or {}
            api_ok = fields == pfields
            api_detail = f"equal={api_ok} keys={len(fields)}/{len(pfields)}"
        except Exception as exc:
            api_detail = f"prod_parse_err={exc}"
    report(api_ok, f"dungeon_{did}_api_fields_equal_prod", api_detail)

for zid in ZONES:
    st, html = fetch(BASE, f"/zones/{zid}")
    pst, phtml = fetch(PROD, f"/zones/{zid}")
    st_rare, html_rare = fetch(BASE, f"/zones/{zid}?rare=1")
    pst_rare, phtml_rare = fetch(PROD, f"/zones/{zid}?rare=1")
    p = parse_page(html)
    pp = parse_page(phtml)
    raw_cells = []
    for r in p.rows:
        v = value_cell(r)
        if v is not None and looks_raw_json(v):
            raw_cells.append((r["field"], v[:80]))
    report(st == 200 and pst == 200 and len(raw_cells) == 0,
           f"zone_{zid}_zero_raw_json_value_cells",
           f"status={st}/{pst} value_cells={sum(1 for r in p.rows if value_cell(r) is not None)} leaks={raw_cells}")
    pr = parse_page(html_rare)
    ppr = parse_page(phtml_rare)
    stats_ok = (
        st_rare == 200 and pst_rare == 200
        and p.zonemap_scripts == 1 and p.zonemap_scripts == pp.zonemap_scripts
        and p.pin_stats == pp.pin_stats and p.data_pin_kind == pp.data_pin_kind
        and pr.zonemap_scripts == ppr.zonemap_scripts
        and pr.pin_stats == ppr.pin_stats and pr.data_pin_kind == ppr.data_pin_kind
    )
    report(stats_ok,
           f"zone_{zid}_map_script_and_rare_pins_unchanged",
           f"scripts={p.zonemap_scripts} pins={p.pin_stats} kind={p.data_pin_kind} "
           f"rare_pins={pr.pin_stats} rare_kind={pr.data_pin_kind} prod_pins={pp.pin_stats}")

print(f"SUMMARY pass_count={pass_count} fail_count={fail_count}")
sys.exit(0 if fail_count == 0 else 1)
PY
PY_RC=$?

if [[ "$SELF_STARTED" == "1" ]]; then
  stop_preview
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL port_still_bound port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  echo "PASS port_free port=$PORT"
fi

exit "$PY_RC"
