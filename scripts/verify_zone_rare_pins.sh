#!/usr/bin/env bash
# verify_zone_rare_pins.sh — Verify zone listed-rare NPC pin overlay (?rare=1)
# and 3-way HTML = API = SQL parity.
#
# Env:
#   PORT          loopback preview port (default 18603; any free loopback port in
#                 1024..65535 except 8123; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT (1024..65535 except 8123) against oracle_v2_b1_prod_02a730c3 read-only,
# verifies 3-way parity on /zones/12?rare=1 and /api/v1/zones/12 against independent SQL,
# verifies default /zones/12 non-regression and <select name="map_layers"> option parity
# with prod, validates 15 zone API responses against OpenAPI ZoneRecord, trap-kills its
# preview PID and confirms the port is free. Inline python only (PYTHONDONTWRITEBYTECODE=1,
# no .py files created). Prints PASS|FAIL lines then SUMMARY pass_count=N fail_count=M.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18603}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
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

TMP_WORK="$(mktemp -d /tmp/verify-zone-rare-pins.XXXXXX)"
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

python3 - "$BASE_URL" "$DSN_RO" "$TMP_WORK/result.json" <<'PY'
import json
import math
import os
import re
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request
from html.parser import HTMLParser

import jsonschema

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
RESULT_FILE = sys.argv[3]
PROD_BASE = "http://127.0.0.1:8123"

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


def fetch(url):
    try:
        req = urllib.request.Request(url, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


def sql_rows(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=60,
    )
    if r.returncode != 0:
        raise RuntimeError(f"psql failed: {r.stderr[:400]}")
    return [json.loads(line) for line in r.stdout.splitlines() if line.strip()]


class ZoneHTMLParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_map_layers = False
        self.map_layer_options = []
        self.rare_pins = []
        self.rare_groups = 0
        self.zone_pins = 0
        self.zone_spawn_pins = 0
        self.toggle_links = []
        self._cur_rare = None

    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        cls = set((d.get("class") or "").split())
        if tag == "select" and d.get("name") == "map_layers":
            self.in_map_layers = True
        elif tag == "option" and self.in_map_layers:
            self.map_layer_options.append(d.get("value", ""))
        elif tag == "g" and "rare-spawn-pins" in cls:
            self.rare_groups += 1
        elif tag == "a" and "rare-spawn-pin" in cls:
            self._cur_rare = {
                "href": d.get("href", ""),
                "npc_id": d.get("data-npc-id", ""),
                "aria_label": d.get("aria-label", ""),
                "x_pct": None,
                "y_pct": None,
                "cx": None,
                "cy": None,
            }
            self.rare_pins.append(self._cur_rare)
        elif tag == "circle" and self._cur_rare is not None:
            self._cur_rare["x_pct"] = d.get("data-x-pct")
            self._cur_rare["y_pct"] = d.get("data-y-pct")
            self._cur_rare["cx"] = d.get("cx")
            self._cur_rare["cy"] = d.get("cy")
        elif tag == "a" and "zone-pin" in cls:
            self.zone_pins += 1
        elif tag == "a" and "zone-spawn-pin" in cls:
            self.zone_spawn_pins += 1
        elif tag == "a" and "rare-layer-toggle" in cls:
            self.toggle_links.append(d.get("href", ""))

    def handle_endtag(self, tag):
        if tag == "select" and self.in_map_layers:
            self.in_map_layers = False
        elif tag == "a" and self._cur_rare is not None:
            self._cur_rare = None


def parse_html(html):
    p = ZoneHTMLParser()
    p.feed(html)
    return p


def decode_points(raw_val):
    if isinstance(raw_val, str):
        raw_val = json.loads(raw_val)
    if isinstance(raw_val, list):
        return raw_val
    return []


# --- 0. DB ground truth for Elwynn (area_id = 12) ---
rare_rows = sql_rows(
    "SELECT json_build_object('id', entity_id, 'val', value_json #>> '{}', 'build', COALESCE(target_build, ''))::text "
    "FROM public.statements WHERE kind='npc_rare' AND property='status' AND layer='community:foreverdb'"
)
listed_ids = sorted(
    [r["id"] for r in rare_rows if r["val"] == "listed" and r["build"] == "1.60.1.71619"],
    key=lambda x: int(x),
)
not_listed_set = {int(r["id"]) for r in rare_rows if r["val"] == "not_listed"}

id_list_sql = ",".join("'" + x + "'" for x in listed_ids)
pt_rows = sql_rows(
    f"SELECT json_build_object('id', entity_id, 'pts', value_json)::text "
    f"FROM public.statements WHERE kind='npc_spawn' AND property='points' AND layer='world:questie' "
    f"AND entity_id IN ({id_list_sql})"
)

gt_elwynn = {}
for r in pt_rows:
    nid = int(r["id"])
    for p in decode_points(r["pts"]):
        if not isinstance(p, dict):
            continue
        if p.get("map") != 12:
            continue
        x, y = p.get("x"), p.get("y")
        if isinstance(x, (int, float)) and isinstance(y, (int, float)):
            if math.isfinite(x) and math.isfinite(y) and 0 <= x <= 100 and 0 <= y <= 100:
                gt_elwynn[nid] = (float(x), float(y))
                break

report(len(gt_elwynn) >= 4 and 61 in gt_elwynn, "sql_ground_truth_elwynn",
       f"count={len(gt_elwynn)} ids={sorted(gt_elwynn.keys())}")

# --- 1. 3-way parity on /zones/12?rare=1 and /api/v1/zones/12 ---
h_code, h_rare = fetch(BASE + "/zones/12?rare=1")
a_code, a_raw = fetch(BASE + "/api/v1/zones/12")
api_json = json.loads(a_raw) if a_code == 200 else {}
api_fields = api_json.get("fields") or {}
api_pins = api_fields.get("rare_map_pins")

p_rare = parse_html(h_rare) if h_code == 200 else ZoneHTMLParser()
html_ids = [int(x["npc_id"]) for x in p_rare.rare_pins if x["npc_id"].isdigit()]
api_ids = [int(x["npc_id"]) for x in api_pins] if isinstance(api_pins, list) else []
gt_ids = sorted(gt_elwynn.keys())

report(
    h_code == 200 and a_code == 200 and isinstance(api_pins, list)
    and set(html_ids) == set(api_ids) == set(gt_ids)
    and len(html_ids) == len(api_ids) == len(gt_ids),
    "three_way_parity_elwynn_ids",
    f"html_n={len(html_ids)} api_n={len(api_ids)} sql_n={len(gt_ids)} ids={gt_ids}",
)

coords_ok = len(p_rare.rare_pins) == len(gt_ids) and isinstance(api_pins, list) and len(api_pins) == len(gt_ids)
if coords_ok:
    api_by_id = {int(x["npc_id"]): x for x in api_pins}
    for hp in p_rare.rare_pins:
        nid = int(hp["npc_id"])
        ap = api_by_id.get(nid)
        gx, gy = gt_elwynn[nid]
        if not ap:
            coords_ok = False
            break
        try:
            hx, hy = float(hp["x_pct"]), float(hp["y_pct"])
            cx, cy = float(hp["cx"]), float(hp["cy"])
        except Exception:
            coords_ok = False
            break
        if not (math.isfinite(cx) and math.isfinite(cy)):
            coords_ok = False
            break
        if abs(hx - ap["x_pct"]) > 0.01 or abs(hy - ap["y_pct"]) > 0.01:
            coords_ok = False
            break
        if abs(hx - gx) > 0.01 or abs(hy - gy) > 0.01:
            coords_ok = False
            break
        if hp["href"] != f"/npcs/{nid}" or not hp["aria_label"].strip():
            coords_ok = False
            break

report(coords_ok, "three_way_parity_coords_and_links", f"checked={len(p_rare.rare_pins)}")

expected_keys = {"npc_id", "name", "area_id", "uimap_id", "x_pct", "y_pct", "role", "position_layer", "rare_layer"}
schema_fields_ok = (
    isinstance(api_pins, list)
    and api_ids == sorted(api_ids)
    and all(
        set(x.keys()) == expected_keys
        and x.get("role") == "rare"
        and x.get("position_layer") == "world:questie"
        and x.get("rare_layer") == "community:foreverdb"
        for x in api_pins
    )
)
report(schema_fields_ok, "api_rare_map_pins_shape_and_sorted", f"count={len(api_ids)}")

no_not_listed_api = len(set(api_ids) & not_listed_set) == 0
no_not_rare_phrase = ("not rare" not in h_rare.lower())
report(no_not_listed_api and no_not_rare_phrase, "positive_only_no_not_listed_no_not_rare",
       f"not_listed_overlap={len(set(api_ids) & not_listed_set)} not_rare_in_html={'not rare' in h_rare.lower()}")

# --- 2. Default page non-regression & toggle behavior ---
hd_code, h_def = fetch(BASE + "/zones/12")
p_def = parse_html(h_def) if hd_code == 200 else ZoneHTMLParser()
report(hd_code == 200 and len(p_def.rare_pins) == 0 and p_def.rare_groups == 0 and "not rare" not in h_def.lower(),
       "default_zone_no_rare_pins", f"rare_pins={len(p_def.rare_pins)} rare_groups={p_def.rare_groups}")

hp_code, h_prod = fetch(PROD_BASE + "/zones/12")
p_prod = parse_html(h_prod) if hp_code == 200 else ZoneHTMLParser()
report(hd_code == 200 and hp_code == 200 and p_def.map_layer_options == p_prod.map_layer_options and len(p_def.map_layer_options) >= 4,
       "map_layers_options_unchanged_vs_prod", f"preview={p_def.map_layer_options} prod={p_prod.map_layer_options}")

hn_code, h_none = fetch(BASE + "/zones/12?map_layers=none")
hpn_code, h_pnone = fetch(PROD_BASE + "/zones/12?map_layers=none")
p_none = parse_html(h_none) if hn_code == 200 else ZoneHTMLParser()
p_pnone = parse_html(h_pnone) if hpn_code == 200 else ZoneHTMLParser()
report(hn_code == 200 and p_none.zone_pins == p_pnone.zone_pins and p_none.zone_spawn_pins == 0,
       "map_layers_none_base_pins_unchanged", f"preview_zone_pins={p_none.zone_pins} prod_zone_pins={p_pnone.zone_pins}")

ho_code, h_obj_rare = fetch(BASE + "/zones/12?map_layers=object&rare=1")
p_obj_rare = parse_html(h_obj_rare) if ho_code == 200 else ZoneHTMLParser()
def_toggle_ok = len(p_def.toggle_links) == 1 and "rare=1" in p_def.toggle_links[0]
rare_toggle_ok = len(p_rare.toggle_links) == 1 and "rare=" not in p_rare.toggle_links[0]
obj_toggle_ok = len(p_obj_rare.toggle_links) == 1 and "map_layers=object" in p_obj_rare.toggle_links[0] and "rare=" not in p_obj_rare.toggle_links[0]
report(def_toggle_ok and rare_toggle_ok and obj_toggle_ok, "rare_toggle_hrefs_preserve_params",
       f"def={p_def.toggle_links} rare={p_rare.toggle_links} obj={p_obj_rare.toggle_links}")

# --- 3. API OpenAPI ZoneRecord validation (15 zones) & DB statement count ---
cspec, sraw = fetch(BASE + "/api/v1/openapi.json")
spec = json.loads(sraw) if cspec == 200 else {}
zone_schema = spec.get("components", {}).get("schemas", {}).get("ZoneRecord", {})
cls = jsonschema.validators.validator_for(spec) if spec else jsonschema.Draft202012Validator

z_rows = sql_rows(
    "SELECT to_json(entity_id)::text FROM public.v_field_provenance "
    "WHERE kind='zone' AND property='uimap_id' AND entity_id NOT IN ('17', '40') ORDER BY entity_id::bigint LIMIT 15"
)
zone_ids = ["12"] + [str(z) for z in z_rows if str(z) != "12"]
zone_ids = zone_ids[:15]
valid_15 = 0
for zid in zone_ids:
    zc, zraw = fetch(BASE + f"/api/v1/zones/{zid}")
    if zc != 200:
        continue
    inst = json.loads(zraw)
    if not isinstance((inst.get("fields") or {}).get("rare_map_pins"), list):
        continue
    errs = list(cls(spec).evolve(schema=zone_schema).iter_errors(inst))
    if not errs:
        valid_15 += 1
z40_code, z40_raw = fetch(BASE + "/api/v1/zones/40")
z40_pins = (json.loads(z40_raw).get("fields") or {}).get("rare_map_pins") if z40_code == 200 else None
report(len(zone_ids) == 15 and valid_15 == 15 and isinstance(z40_pins, list), "openapi_zonerecord_15_valid",
       f"valid={valid_15}/{len(zone_ids)} z40_pins={len(z40_pins) if isinstance(z40_pins, list) else None}")

stmt_cnt = sql_rows("SELECT count(*)::bigint FROM public.statements")[0]
manifest_cnt = None
manifest_error = ""
try:
    response = subprocess.run(
        ["curl", "--silent", "--show-error", "--max-time", "5",
         "--write-out", "\n%{http_code}", BASE + "/api/v1/manifest"],
        check=True, capture_output=True, timeout=6,
    )
    body, status = response.stdout.rsplit(b"\n", 1)
    if status != b"200":
        raise ValueError(f"HTTP {status.decode('ascii')}")
    manifest_cnt = json.loads(body)["export"]["statement_count"]
except (OSError, subprocess.SubprocessError, ValueError, KeyError, TypeError) as exc:
    manifest_error = f" error={exc}"
report(type(stmt_cnt) is int and stmt_cnt > 0 and type(manifest_cnt) is int and manifest_cnt == stmt_cnt,
       "db_statements_count_matches_manifest", f"sql={stmt_cnt!r} manifest={manifest_cnt!r}{manifest_error}")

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
