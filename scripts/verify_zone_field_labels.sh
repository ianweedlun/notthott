#!/usr/bin/env bash
# verify_zone_field_labels.sh — Verify /zones/{id} main Fields & provenance <th> labels are human-readable.
#
# Issue #364 (QA-UX-ROUND-77 RED-1): the 12 zone-placement properties exposed by the
# D3 geometry rebuild rendered as raw snake_case <th> row labels outside <details>.
#
# Env:
#   PORT          loopback preview port (default 19025; any free loopback port in
#                 1024..65535 except 8123; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#   PROD_BASE     optional (default http://127.0.0.1:8123) — live prod base used only
#                 for the /zones/12 data-field row-parity comparison in self-start mode.
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT (1024..65535 except 8123) against oracle_v2_b1_prod_02a730c3 read-only,
# parses <main>/<details> with inline html.parser on 6 zone pages (12, 17, 40, 38, 11, 409),
# checks 0 snake_case <th> outside <details>, asserts all 12 new human labels render across
# the 6 pages + spot set on /zones/12, compares /zones/12 data-field row order against live
# prod, checks rare-layer link/anchors + map-art/zonemap script counts, cross-checks the 12
# properties in public.v_field_provenance, trap-kills its preview PID and confirms the port
# is free.
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19025}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
PROD_BASE="${PROD_BASE:-http://127.0.0.1:8123}"
MAP_ART_DIR="${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-zone-field-labels.XXXXXX)"
SERVER_PID=""
SELF_STARTED=0
PORT_NUM=""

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
  MODE="external"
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
  MODE="self-start"

  BASE_URL="http://127.0.0.1:${PORT_NUM}"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  MAP_ART_ARGS=()
  if [[ -d "$MAP_ART_DIR" ]]; then
    MAP_ART_ARGS+=(--map-art-dir "$MAP_ART_DIR")
  fi

  NOTTHOTT_MAP_ART_DIR="$MAP_ART_DIR" PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT_NUM}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" \
    "${MAP_ART_ARGS[@]}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  SELF_STARTED=1

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/zones/12" 2>/dev/null || true)"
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

PY_RC=0
python3 - "$BASE_URL" "$DSN_RO" "$COUNTS_FILE" "$MODE" "${PROD_BASE%/}" <<'PY' || PY_RC=$?
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
COUNTS_FILE = sys.argv[3]
MODE = sys.argv[4]
PROD_BASE = sys.argv[5].rstrip("/")

pass_count = 0
fail_count = 0

ZONE_IDS = ["12", "17", "40", "38", "11", "409"]

NEW_LABELS = {
    "zone_name": "Client zone name",
    "parent_uimap_id": "Parent UiMap ID",
    "continent_uimap_id": "Continent UiMap ID",
    "continent_uimap_name": "Continent UiMap name",
    "region_0": "Map region 0",
    "region_1": "Map region 1",
    "region_3": "Map region 3",
    "region_4": "Map region 4",
    "continent_region_0": "Continent map region 0",
    "continent_region_1": "Continent map region 1",
    "continent_region_3": "Continent map region 3",
    "continent_region_4": "Continent map region 4",
}

ZONE12_SPOT_LABELS = [
    "Client zone name",
    "Parent UiMap ID",
    "Continent UiMap ID",
    "Map region 0",
    "Continent map region 4",
]

EXISTING_LABELS = [
    "Name",
    "Level range",
    "Assignment area ID",
    "Faction group mask",
    "UiMap ID",
]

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


def fetch(path, base=None):
    url = (base or BASE) + path
    try:
        req = urllib.request.Request(url, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


class ZoneHTMLParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_main = False
        self.main_depth = 0
        self.details_depth = 0
        self.th_texts = []           # <th> text outside <details> within <main>
        self._th_buf = None          # list while inside a collected <th>
        self.data_fields = []        # every <tr data-field="..."> attr value in document order
        self.main_hrefs = []         # hrefs of <a> inside <main>
        self.rare_pin_anchors = 0    # <a class="... rare-spawn-pin ...">
        self.zonemap_scripts = 0     # <script src="/static/zonemap.js">
        self.map_art_imgs = 0        # <img src="/map-art/...">

    def handle_starttag(self, tag, attrs):
        am = dict(attrs)
        if tag == "main" and not self.in_main:
            self.in_main = True
            self.main_depth = 1
        elif self.in_main and tag not in VOID_TAGS:
            self.main_depth += 1

        if tag == "details":
            self.details_depth += 1

        if tag == "th" and self.in_main and self.details_depth == 0:
            self._th_buf = []

        if tag == "tr" and "data-field" in am:
            self.data_fields.append(am.get("data-field", ""))

        if tag == "a":
            classes = (am.get("class") or "").split()
            if "rare-spawn-pin" in classes:
                self.rare_pin_anchors += 1
            if self.in_main:
                self.main_hrefs.append(am.get("href", ""))

        if tag == "script":
            if am.get("src") == "/static/zonemap.js":
                self.zonemap_scripts += 1

        if tag == "img":
            src = am.get("src", "")
            if src.startswith("/map-art/"):
                self.map_art_imgs += 1

    def handle_data(self, data):
        if self._th_buf is not None:
            self._th_buf.append(data)

    def handle_endtag(self, tag):
        if tag == "th" and self._th_buf is not None:
            self.th_texts.append("".join(self._th_buf).strip())
            self._th_buf = None
        if tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
        if self.in_main and tag not in VOID_TAGS:
            self.main_depth -= 1
            if self.main_depth <= 0:
                self.in_main = False


def sql_scalar(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=60,
    )
    if r.returncode != 0:
        raise RuntimeError(f"psql failed: {r.stderr[:400]}")
    return r.stdout.strip()


zone_pages = {}
all_th_texts = set()

# 1. Six zone pages: 0 snake_case <th> outside <details> in <main>.
for zid in ZONE_IDS:
    code, html = fetch(f"/zones/{zid}")
    if code != 200:
        report(False, f"zone_{zid}_fetch", f"status={code}")
        continue
    report(True, f"zone_{zid}_fetch", "status=200")
    p = ZoneHTMLParser()
    p.feed(html)
    zone_pages[zid] = (html, p)
    all_th_texts.update(p.th_texts)
    offenders = [t for t in p.th_texts if "_" in t]
    report(
        len(offenders) == 0,
        f"zone_{zid}_no_snake_th_outside_details",
        f"th_outside_details={len(p.th_texts)} offenders={len(offenders)} sample={offenders[:15]}",
    )

# 2. New labels render: spot set on /zones/12 + all 12 across the 6 pages.
if "12" in zone_pages:
    th12 = set(zone_pages["12"][1].th_texts)
    missing_spot = [lbl for lbl in ZONE12_SPOT_LABELS if lbl not in th12]
    report(
        len(missing_spot) == 0,
        "zone_12_spot_human_labels_rendered",
        f"missing={missing_spot}",
    )
else:
    report(False, "zone_12_spot_human_labels_rendered", "zone_12_fetch_failed")

missing_all = [lbl for lbl in NEW_LABELS.values() if lbl not in all_th_texts]
report(
    len(missing_all) == 0,
    "all_12_human_labels_present_across_6_zones",
    f"pages={len(zone_pages)} missing={missing_all}",
)

# 3. Existing human labels still present on /zones/12.
if "12" in zone_pages:
    th12 = set(zone_pages["12"][1].th_texts)
    missing_existing = [lbl for lbl in EXISTING_LABELS if lbl not in th12]
    report(
        len(missing_existing) == 0,
        "zone_12_existing_human_labels_present",
        f"missing={missing_existing}",
    )
else:
    report(False, "zone_12_existing_human_labels_present", "zone_12_fetch_failed")

# 4. Regression parity: /zones/12 <tr data-field> row list equals live prod (self-start only).
if MODE == "self-start":
    cand_fields = zone_pages.get("12", (None, None))[1].data_fields if "12" in zone_pages else []
    p_code, p_html = fetch("/zones/12", base=PROD_BASE)
    if p_code != 200:
        report(False, "parity_data_field_rows_eq_prod", f"prod_status={p_code} prod={PROD_BASE}")
    else:
        pp = ZoneHTMLParser()
        pp.feed(p_html)
        report(
            len(cand_fields) > 0 and cand_fields == pp.data_fields,
            "parity_data_field_rows_eq_prod",
            f"candidate_rows={len(cand_fields)} prod_rows={len(pp.data_fields)} equal={cand_fields == pp.data_fields}",
        )
else:
    report(True, "parity_data_field_rows_eq_prod", "skipped_external_base_mode")

# 5. Rare layer link, rare=1 anchors, map-art + zonemap.js script counts on /zones/12.
if "12" in zone_pages:
    html12, p12 = zone_pages["12"]
    has_rare_href = "/zones/12?rare=1" in p12.main_hrefs
    report(
        has_rare_href,
        "zone_12_rare_toggle_link_present",
        f'href="/zones/12?rare=1" present={has_rare_href}',
    )
    report(
        p12.map_art_imgs == 1 and html12.count("/map-art/") == 1,
        "zone_12_map_art_once",
        f"map_art_imgs={p12.map_art_imgs} map_art_refs={html12.count('/map-art/')}",
    )
    report(
        p12.zonemap_scripts == 1,
        "zone_12_zonemap_js_script_once",
        f"zonemap_js_scripts={p12.zonemap_scripts}",
    )
else:
    report(False, "zone_12_rare_toggle_link_present", "zone_12_fetch_failed")
    report(False, "zone_12_map_art_once", "zone_12_fetch_failed")
    report(False, "zone_12_zonemap_js_script_once", "zone_12_fetch_failed")

r_code, r_html = fetch("/zones/12?rare=1")
if r_code != 200:
    report(False, "zone_12_rare_pins_anchors_5", f"status={r_code}")
else:
    rp = ZoneHTMLParser()
    rp.feed(r_html)
    report(
        rp.rare_pin_anchors == 5,
        "zone_12_rare_pins_anchors_5",
        f"rare_spawn_pin_anchors={rp.rare_pin_anchors}",
    )

# 6. SQL: the 12 zone-placement properties exist on zone 12 in v_field_provenance.
try:
    props_out = sql_scalar(
        "SELECT DISTINCT property FROM public.v_field_provenance WHERE kind='zone' AND entity_id='12'"
    )
    props = set(line.strip() for line in props_out.splitlines() if line.strip())
    missing_props = [prop for prop in NEW_LABELS if prop not in props]
    report(
        len(missing_props) == 0,
        "sql_zone12_12_properties_exist",
        f"distinct_props={len(props)} missing={missing_props}",
    )
except Exception as exc:
    report(False, "sql_zone12_12_properties_exist", f"error={exc}")

with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)
PY

if [[ "$PY_RC" != "0" ]]; then
  echo "FAIL python_probe_rc=$PY_RC"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
fi

PASS_COUNT=0
FAIL_COUNT=0
if [[ -f "$COUNTS_FILE" ]]; then
  read -r PASS_COUNT FAIL_COUNT < <(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d["pass_count"], d["fail_count"])' "$COUNTS_FILE")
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
