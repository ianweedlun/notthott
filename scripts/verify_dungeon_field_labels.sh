#!/usr/bin/env bash
# verify_dungeon_field_labels.sh — Verify /dungeons/{id} main Fields & provenance
# Property label cells (both <th> AND <td> first-column cells of tr[data-field], outside
# <details>) are human-readable, structured Value summaries pluralize correctly, and the
# Status badge keeps a >= 12px computed font floor.
#
# Issue #381 (QA-UX-ROUND-79 RED): the Fields table renders its Property label in
# <td class="font-mono"> (not <th>), so the #370 <th>-only sweep missed snake_case
# machine keys (dungeon_zones, group_finder_activities, instance_type_id) and raw
# lowercase keys (encounters, entrance) beside human labels.
#
# Env:
#   PORT          loopback preview port (default 19049; any free loopback port in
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
# checks 15 dungeon pages (36, 109, 229, 409, 48, 249, 33, 47, 70, 129, 209, 349, 230, 90,
# 533 — covering every property in the 13-property Fields union and singular/plural
# counts), sweeps every tr[data-field] first-column label cell (<th> AND <td>) outside
# <details> for 0 underscores and exact expected human labels, asserts structured Value
# pluralization + encounters/entrance summaries + API fields parity vs prod, measures the
# Status badge computed font size with Playwright on /dungeons/36, trap-kills its preview
# PID and verifies the port is free.
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19049}"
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

TMP_WORK="$(mktemp -d /tmp/verify-dungeon-field-labels.XXXXXX)"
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
    if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT_NUM}$"; then
      echo "WARN port_still_bound_after_cleanup port=$PORT"
    fi
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
else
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
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT_NUM}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi

  BASE_URL="http://127.0.0.1:${PORT_NUM}"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT_NUM}" \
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

COUNTS_FILE="$TMP_WORK/counts.json"

python3 - "$BASE_URL" "${PROD_BASE%/}" "$COUNTS_FILE" <<'PY'
import json
import re
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
PROD = sys.argv[2].rstrip("/")
COUNTS_FILE = sys.argv[3]

pass_count = 0
fail_count = 0

DUNGEON_IDS = ["36", "109", "229", "409", "48", "249", "33", "47", "70", "129", "209", "349", "230", "90", "533"]

FIELD_LABELS = {
    "name": "Name",
    "instance_type": "Instance type",
    "instance_type_id": "Instance type ID",
    "zone_id": "Zone ID",
    "zone_name": "Zone name",
    "min_level": "Min level",
    "max_level_suggestion": "Max level suggestion",
    "max_players": "Max players",
    "encounter_count": "Encounter count",
    "encounters": "Encounters",
    "entrance": "Entrance",
    "group_finder_activities": "Group-finder activities",
    "dungeon_zones": "Dungeon zones",
}

NEW_PROPERTIES = ["instance_type_id", "encounters", "entrance", "group_finder_activities", "dungeon_zones"]

VOID_TAGS = {"area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr"}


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
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


class FieldLabelParser(HTMLParser):
    """Collect first-column label cells of tr[data-field] rows in <main> outside <details>,
    for BOTH <th> and <td> label cells; track row count and label cell tag."""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.in_main = False
        self.main_depth = 0
        self.details_depth = 0
        self.rows = []
        self.cur_row = None
        self.cell_index = 0
        self.cell_tag = None
        self.cell_buf = None

    def handle_starttag(self, tag, attrs):
        am = dict(attrs)
        if tag == "main" and not self.in_main:
            self.in_main = True
            self.main_depth = 1
        elif self.in_main and tag not in VOID_TAGS:
            self.main_depth += 1
        if tag == "details":
            self.details_depth += 1
        if self.in_main and tag == "tr" and "data-field" in am:
            self.cur_row = {"field": am.get("data-field", ""), "cells": [], "tags": []}
            self.cell_index = 0
            self.cell_buf = None
        elif self.cur_row is not None and tag in ("td", "th") and self.details_depth == 0:
            self.cell_tag = tag
            self.cell_buf = []

    def handle_data(self, data):
        if self.cur_row is not None and self.cell_buf is not None:
            self.cell_buf.append(data)

    def handle_endtag(self, tag):
        if tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
        if tag in ("td", "th") and self.cur_row is not None and self.cell_buf is not None:
            self.cur_row["cells"].append("".join(self.cell_buf))
            self.cur_row["tags"].append(self.cell_tag)
            self.cell_buf = None
            self.cell_index += 1
        elif tag == "tr" and self.cur_row is not None:
            self.rows.append(self.cur_row)
            self.cur_row = None
            self.cell_buf = None
        if tag == "main" and self.in_main:
            self.main_depth = 0
            self.in_main = False
        elif self.in_main and tag not in VOID_TAGS:
            self.main_depth -= 1
            if self.main_depth <= 0:
                self.in_main = False

    def handle_startendtag(self, tag, attrs):
        self.handle_starttag(tag, attrs)


def norm(s):
    return " ".join((s or "").split())


seen_new_labels = {}
saw_singular_group_finder = []
saw_singular_dungeon_zone = []
saw_plural_group_finder = []
saw_plural_dungeon_zone = []

for did in DUNGEON_IDS:
    st, html = fetch(BASE, f"/dungeons/{did}")
    ast, raw_api = fetch(BASE, f"/api/v1/dungeons/{did}")
    pst, phtml = fetch(PROD, f"/dungeons/{did}")
    past, praw_api = fetch(PROD, f"/api/v1/dungeons/{did}")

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

    p = FieldLabelParser()
    p.feed(html)
    p.close()

    # 1. Label sweep: first-column cells of tr[data-field] (th OR td) outside <details>.
    offenders = []
    unknown = []
    tag_counts = {"th": 0, "td": 0}
    for r in p.rows:
        tag = r["tags"][0] if r["tags"] else ""
        if tag in tag_counts:
            tag_counts[tag] += 1
        label = norm(r["cells"][0]) if r["cells"] else ""
        if "_" in label:
            offenders.append((r["field"], label, tag))
        if r["field"] in FIELD_LABELS and label != FIELD_LABELS[r["field"]]:
            unknown.append((r["field"], label))
    report(
        len(p.rows) > 0 and len(offenders) == 0,
        f"dungeon_{did}_label_cells_th_and_td_no_underscore",
        f"rows={len(p.rows)} th={tag_counts['th']} td={tag_counts['td']} offenders={offenders}",
    )

    # 2. Exact expected human label for every known property row.
    report(
        len(p.rows) > 0 and len(unknown) == 0,
        f"dungeon_{did}_label_cells_exact_human_labels",
        f"mismatches={unknown}",
    )

    rows_by_field = {}
    for r in p.rows:
        rows_by_field[r["field"]] = {
            "label": norm(r["cells"][0]) if r["cells"] else "",
            "value": norm(r["cells"][1]) if len(r["cells"]) > 1 else None,
        }
    for prop in NEW_PROPERTIES:
        if prop in rows_by_field:
            seen_new_labels.setdefault(prop, set()).add(rows_by_field[prop]["label"])

    # 3. group_finder_activities Value summary pluralization vs API count.
    row = rows_by_field.get("group_finder_activities")
    if row is not None:
        act_val = fields.get("group_finder_activities")
        act_list = act_val if isinstance(act_val, list) else []
        n = len(act_list)
        want = f"{n} group-finder {'activity' if n == 1 else 'activities'}"
        report(
            row["value"] == want,
            f"dungeon_{did}_group_finder_value_grammar",
            f"value={row['value']!r} want={want!r}",
        )
        if row["value"] == "1 group-finder activity":
            saw_singular_group_finder.append(did)
        if row["value"] == f"{n} group-finder activities" and n >= 2:
            saw_plural_group_finder.append(did)

    # 4. dungeon_zones Value summary pluralization vs API count.
    row = rows_by_field.get("dungeon_zones")
    if row is not None:
        zone_val = fields.get("dungeon_zones")
        zone_list = zone_val if isinstance(zone_val, list) else []
        n = len(zone_list)
        want = f"{n} dungeon {'zone' if n == 1 else 'zones'}"
        report(
            row["value"] == want,
            f"dungeon_{did}_dungeon_zones_value_grammar",
            f"value={row['value']!r} want={want!r}",
        )
        if row["value"] == "1 dungeon zone":
            saw_singular_dungeon_zone.append(did)
        if row["value"] == f"{n} dungeon zones" and n >= 2:
            saw_plural_dungeon_zone.append(did)

    # 5. encounters summary intact (+ counts match API).
    row = rows_by_field.get("encounters")
    if row is not None:
        enc_val = fields.get("encounters")
        enc_list = enc_val if isinstance(enc_val, list) else []
        m_expected = sum(1 for e in enc_list if isinstance(e, dict) and e.get("boss_npc") is not None)
        m = re.fullmatch(r"(\d+) encounters · (\d+) with boss NPC links", row["value"] or "")
        report(
            m is not None and int(m.group(1)) == len(enc_list) and int(m.group(2)) == m_expected,
            f"dungeon_{did}_encounters_summary_intact",
            f"value={row['value']!r} api={len(enc_list)},{m_expected}",
        )

    # 6. entrance summary intact.
    row = rows_by_field.get("entrance")
    if row is not None:
        ent = fields.get("entrance")
        ent_map = ent.get("ui_map") if isinstance(ent, dict) else None
        m = re.fullmatch(r"\([^)]+\) on UiMap (\d+)", row["value"] or "")
        report(
            m is not None and ent_map is not None and int(m.group(1)) == int(ent_map),
            f"dungeon_{did}_entrance_summary_intact",
            f"value={row['value']!r} api_ui_map={ent_map}",
        )

    # 7. API fields deep-equal vs prod.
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

# 8. Coverage of the 5 new labels across the 15 pages.
missing_new = [
    FIELD_LABELS[prop] for prop in NEW_PROPERTIES
    if FIELD_LABELS[prop] not in seen_new_labels.get(prop, set())
]
report(
    len(missing_new) == 0,
    "five_new_human_labels_rendered_across_15_dungeons",
    f"seen={dict((k, sorted(v)) for k, v in seen_new_labels.items())} missing={missing_new}",
)

# 9. Singular and plural grammar cases both exercised live.
report(
    len(saw_singular_group_finder) > 0 and len(saw_plural_group_finder) > 0,
    "group_finder_singular_and_plural_cases_rendered",
    f"singular_ids={saw_singular_group_finder} plural_ids={saw_plural_group_finder}",
)
report(
    len(saw_singular_dungeon_zone) > 0 and len(saw_plural_dungeon_zone) > 0,
    "dungeon_zones_singular_and_plural_cases_rendered",
    f"singular_ids={saw_singular_dungeon_zone} plural_ids={saw_plural_dungeon_zone}",
)

with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)
PY
PY_RC=$?
if [[ "$PY_RC" != "0" ]]; then
  echo "FAIL label_probe_rc=$PY_RC"
  rm -f "$COUNTS_FILE"
fi

# Playwright: Status badge computed font-size floor >= 12px on /dungeons/36.
TMPDIR=/tmp uv run --with playwright --no-project python - "$BASE_URL" "$COUNTS_FILE" <<'PY'
import json
import os
import sys
from playwright.sync_api import sync_playwright

BASE = sys.argv[1].rstrip("/")
COUNTS_FILE = sys.argv[2]

pass_count = 0
fail_count = 0
if os.path.exists(COUNTS_FILE):
    with open(COUNTS_FILE, "r", encoding="utf-8") as fh:
        counts = json.load(fh)
    pass_count = counts["pass_count"]
    fail_count = counts["fail_count"]


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))


EXE = "/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome"
launch_kwargs = {"headless": True}
if os.path.exists(EXE):
    launch_kwargs["executable_path"] = EXE

with sync_playwright() as p:
    browser = p.chromium.launch(**launch_kwargs)
    try:
        page = browser.new_page(viewport={"width": 1440, "height": 900})
        page_errors = []
        page.on("pageerror", lambda err: page_errors.append(str(err)))
        page.goto(f"{BASE}/dungeons/36", wait_until="networkidle", timeout=30000)

        sizes = page.eval_on_selector_all(
            'tr[data-field] > td:nth-child(3) .badge',
            "els => els.map(e => parseFloat(getComputedStyle(e).fontSize))",
        )
        min_px = min(sizes) if sizes else 0.0
        report(
            len(sizes) > 0 and min_px >= 12.0,
            "pw_dungeon36_status_badge_font_floor_12px",
            f"badges={len(sizes)} min_px={min_px} sizes={sorted(set(sizes))}",
        )

        labels = page.eval_on_selector_all(
            'tr[data-field] > td:first-child, tr[data-field] > th:first-child',
            "els => els.map(e => e.innerText.trim())",
        )
        snake = [t for t in labels if "_" in t]
        report(
            len(labels) > 0 and len(snake) == 0,
            "pw_dungeon36_rendered_label_cells_no_snake",
            f"labels={len(labels)} snake={snake}",
        )
        report(len(page_errors) == 0, "pw_dungeon36_zero_pageerrors", f"errors={page_errors}")
        page.close()
    finally:
        browser.close()

with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)
PY
PW_RC=$?
if [[ "$PW_RC" != "0" ]]; then
  echo "FAIL playwright_probe_rc=$PW_RC"
fi

PASS_COUNT=0
FAIL_COUNT=0
if [[ -f "$COUNTS_FILE" ]]; then
  read -r PASS_COUNT FAIL_COUNT < <(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d["pass_count"], d["fail_count"])' "$COUNTS_FILE")
fi
if [[ "$PY_RC" != "0" || "$PW_RC" != "0" ]]; then
  FAIL_COUNT=$((FAIL_COUNT + 1))
fi

# Stop preview and verify the port is free before reporting (self-start mode only).
if [[ "$SELF_STARTED" == "1" ]]; then
  stop_preview
  PORT_BOUND=0
  for _ in $(seq 1 25); do
    if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT_NUM}$"; then
      PORT_BOUND=1
      sleep 0.2
    else
      PORT_BOUND=0
      break
    fi
  done
  if [[ "$PORT_BOUND" == "1" ]]; then
    FAIL_COUNT=$((FAIL_COUNT + 1))
    echo "FAIL port_free_after_preview port=$PORT"
  else
    PASS_COUNT=$((PASS_COUNT + 1))
    echo "PASS port_free_after_preview port=$PORT"
  fi
fi

echo "SUMMARY pass_count=${PASS_COUNT} fail_count=${FAIL_COUNT}"
if [[ "$FAIL_COUNT" == "0" ]]; then
  exit 0
fi
exit 1
