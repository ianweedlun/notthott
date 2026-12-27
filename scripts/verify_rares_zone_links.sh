#!/usr/bin/env bash
# verify_rares_zone_links.sh — Verify /rares/{id} Zone and Area cell links to
# /zones/{id} with house [Name] labels, against PostgreSQL and the live page.
#
# What it proves (candidate mode, self-started read-only preview, or EXTERNAL_BASE):
#   a) /rares/100: Details Zone row has exactly one a[data-zone-link][href=/zones/12]
#      with text [Elwynn Forest]; all 5 rare-point rows have exactly one
#      a[data-area-zone-link][href=/zones/12] with text [Elwynn Forest]; row count
#      still 5; no /zones/0 or /zones/ href anywhere.
#   b) SQL sampling: >=25 listed rares, one per distinct non-zero zone first (>=20
#      linked pages), plus EVERY listed rare whose zone id is empty/0/unresolved
#      (missing count reported), plus /rares/100 and /rares/61. For each sampled
#      rare: rendered point-row count equals the npc_spawn.points JSON length, the
#      Area comes from the point's "map" field (not "area"), every resolved map
#      renders exactly one [ZoneName] link to /zones/{map}, unresolved/zero maps
#      render plain text with no link, and the total marked link count equals the
#      expected 1-zone + N-resolved-areas count. Per-rare EVIDENCE lines and
#      MISMATCH strings are printed; aggregate mismatch strings are summarized.
#   c) Every marked link target GETs /zones/{id} with HTTP 200 and no redirect;
#      the bracketed inner name equals or is contained in the parsed /zones/{id}
#      h1. Per-target TARGET lines, mismatch strings and a LINK_SUMMARY line.
#   d) /rares and /rares?zone=12 are 200 with displayed totals equal to independent
#      SQL counts (all listed, and listed zone 12); the unchanged BASE
#      scripts/verify_rares.sh runs once in EXTERNAL_BASE mode and must pass
#      (includes its density measure_html and broader regressions).
#   e) prov-drawer details are present, intact and collapsed on /rares/100 and
#      /rares/61 (content compared with prod :8123 where available).
#   f) Playwright Chromium nonmobile 1440x900 and 390x844: all six /rares/100
#      links (1 zone + 5 area) compute >=12px, no document horizontal overflow on
#      /rares/100, /rares, /rares?zone=12 and /rares/61, clicking one zone link
#      and one area link navigates to /zones/12 and returns HTTP 200 with the
#      matching h1; JS-off SSR still exposes 6 marked links, 5 point rows, the
#      Details zone link and 50 index rows.
#   g) Impeccable detector on prod vs candidate for /rares/100 and /rares at
#      1440x900 and 390x844: scan sets keyed by (antipattern, selector) must have
#      zero new candidate findings; operational scan errors fail.
#
# Env:
#   PORT          loopback preview port (default 19320; any integer 1024..65535
#                 except 8123; refuses an occupied port when self-starting).
#   DSN           PostgreSQL DSN (default prod read-only DSN; forced
#                 default_transaction_read_only=on via PGOPTIONS and DSN options).
#   EXTERNAL_BASE optional base URL — GET-only mode (no build, no preview spawn,
#                 no non-GET requests). Against pre-fix prod prints
#                 PRE_FIX_SIGNATURE and exits 1.
#   PROD_BASE    prod baseline for Impeccable/drawer comparison
#                 (default http://127.0.0.1:8123).
#   CDP_PORT     loopback Chromium debugging port (default adjacent to PORT).
#   ICONS_DIR / MAP_ART_DIR  preview sidecar dirs (defaults below).
#
# Prints PASS/FAIL lines then SUMMARY pass_count=N fail_count=M; exits 0 iff
# fail_count == 0. Trap kills ONLY the preview PID started by this script.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19320}"
DSN="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
PROD_BASE="${PROD_BASE:-http://127.0.0.1:8123}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
MAP_ART_DIR="${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}"
IMPECCABLE_BIN="${IMPECCABLE_BIN:-/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable}"
if [ ! -x "$IMPECCABLE_BIN" ]; then
  IMPECCABLE_BIN="$HOME/.hermes/skills/creative/impeccable/scripts/impeccable"
fi

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

# Universal port gate: integer 1024..65535, never 8123.
if ! [[ "$PORT" =~ ^[0-9]{1,5}$ ]]; then
  echo "FAIL refused_port port=$PORT reason=not_integer (allowed integer 1024..65535 except 8123)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
fi
PORT_NUM=$((10#$PORT))
if [ "$PORT_NUM" -lt 1024 ] || [ "$PORT_NUM" -gt 65535 ] || [ "$PORT_NUM" -eq 8123 ]; then
  echo "FAIL refused_port port=$PORT reason=privileged_or_forbidden (allowed 1024..65535 except 8123)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
fi

DEFAULT_CDP_PORT=$((PORT_NUM + 1))
case "$PORT_NUM" in
  8122) DEFAULT_CDP_PORT=8124 ;;
  65535) DEFAULT_CDP_PORT=65534 ;;
esac
CDP_PORT="${CDP_PORT:-$DEFAULT_CDP_PORT}"
if ! [[ "$CDP_PORT" =~ ^[1-9][0-9]{3,4}$ ]] || ((CDP_PORT < 1024 || CDP_PORT > 65535 || CDP_PORT == 8123 || CDP_PORT == PORT_NUM)); then
  echo "FAIL refused_cdp_port port=$CDP_PORT"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
fi
export CDP_PORT

# Force read-only on the DSN even when a caller supplies a different one.
if [[ "$DSN" != *"default_transaction_read_only"* ]]; then
  if [[ "$DSN" == *"options="* ]]; then
    DSN_RO="$DSN"  # PGOPTIONS below still forces read-only
  else
    DSN_RO="$DSN options='-c default_transaction_read_only=on'"
  fi
else
  DSN_RO="$DSN"
fi

# Scratch on a writable, preferably short ext4 path (avoid full /tmp tmpfs).
TMP_BASE="${TMPDIR:-}"
if [ -z "$TMP_BASE" ] || [ ! -w "$TMP_BASE" ]; then
  TMP_BASE="${XDG_CACHE_HOME:-$HOME/.cache}"
fi
mkdir -p "$TMP_BASE" 2>/dev/null || true
TMP_WORK="$(mktemp -d "$TMP_BASE/verify-rares-zone-links.XXXXXX")" || {
  echo "FAIL mktemp_workdir failed"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
}
IMP_TMP="$TMP_WORK/tmp"
mkdir -p "$IMP_TMP"
export TMPDIR="$TMP_BASE"  # Chromium's Unix singleton socket needs a short path.

SERVER_PID=""
cleanup() {
  if [ -n "${SERVER_PID:-}" ] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    for _ in $(seq 1 25); do
      kill -0 "$SERVER_PID" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
}
trap 'cleanup; rm -rf "$TMP_WORK"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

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
  echo "INFO self_start base=$BASE_URL port=$PORT_NUM mode=preview"

  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  # Standard local preview env/flags: read-only DSN, prod-like build meta, own audit log.
  if [ -f /home/ian/notthott-serve/deploy.env ]; then
    set -a; . /home/ian/notthott-serve/deploy.env; set +a
  fi
  MAP_FLAG=()
  [ -d "$MAP_ART_DIR" ] && MAP_FLAG=(--map-art-dir "$MAP_ART_DIR")

  PGOPTIONS='-c default_transaction_read_only=on' \
    NOTTHOTT_DSN="$DSN_RO" \
    NOTTHOTT_CODE_SHA="$(git -C "$ROOT" rev-parse HEAD 2>/dev/null || echo rares-zone-links-local)" \
    NOTTHOTT_AUDIT_LOG="$TMP_WORK/audit.jsonl" \
    "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT_NUM}" \
    --icons-dir "$ICONS_DIR" "${MAP_FLAG[@]}" \
    >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/health" 2>/dev/null || true)"
    if [ "$CODE" = "200" ]; then READY=1; break; fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      echo "FAIL server_exited_early"
      tail -20 "$TMP_WORK/server.log" 2>/dev/null || true
      echo "SUMMARY pass_count=0 fail_count=1"
      exit 1
    fi
    sleep 0.2
  done
  if [ "$READY" != "1" ]; then
    echo "FAIL server_ready_timeout port=$PORT_NUM"
    tail -20 "$TMP_WORK/server.log" 2>/dev/null || true
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
fi

# Locate Node Playwright (same discovery as verify_rares.sh).
NODE_PATH_VALUE="${NODE_PATH:-}"
for c in /home/ian/.npm/_npx/*/node_modules /home/ian/.hermes/hermes-agent/.build/webapp-workspace/node_modules; do
  if [ -d "$c/playwright" ]; then
    NODE_PATH_VALUE="$c${NODE_PATH_VALUE:+:$NODE_PATH_VALUE}"
    break
  fi
done
export NODE_PATH="$NODE_PATH_VALUE"

# This file is unchanged from the base; run at its real path for density-tool discovery.
OLD_SCRIPT="$ROOT/scripts/verify_rares.sh"
OLD_SOURCE="worktree:scripts/verify_rares.sh"
echo "INFO old_verify_rares_source=$OLD_SOURCE"

python3 - "$BASE_URL" "$DSN_RO" "$TMP_WORK" "$([ -n "$EXTERNAL_BASE" ] && echo 1 || echo 0)" \
  "$PROD_BASE" "$IMPECCABLE_BIN" "$OLD_SCRIPT" "$OLD_SOURCE" "$ROOT" <<'PY'
import concurrent.futures
import json
import os
import re
import subprocess
import sys
import traceback
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
TMP_WORK = sys.argv[3]
IMP_TMP = os.path.join(TMP_WORK, "tmp")
os.makedirs(IMP_TMP, exist_ok=True)
EXTERNAL = sys.argv[4] == "1"
PROD_BASE = sys.argv[5].rstrip("/")
IMPECCABLE_BIN = sys.argv[6]
OLD_SCRIPT = sys.argv[7]
OLD_SOURCE = sys.argv[8]
ROOT = sys.argv[9]
NODE_PATH = os.environ.get("NODE_PATH", "")

pass_count = 0
fail_count = 0


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = " ".join(str(detail).split())
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""), flush=True)
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""), flush=True)


def write_result():
    try:
        with open(os.path.join(TMP_WORK, "result.json"), "w") as f:
            json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
    except Exception:
        pass


# ---- HTTP helpers -----------------------------------------------------------
class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


_NO_REDIRECT = urllib.request.build_opener(_NoRedirect)


def fetch(url, no_redirect=False):
    opener = _NO_REDIRECT if no_redirect else urllib.request.build_opener()
    req = urllib.request.Request(url, method="GET", headers={"User-Agent": "verify-rares-zone-links/1"})
    try:
        with opener.open(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8", "replace"), r.geturl(), dict(r.headers)
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", "replace"), e.geturl(), dict(e.headers)
    except Exception as e:  # connection error, DNS, timeout
        return 0, str(e), url, {}


def sql_json(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-v", "ON_ERROR_STOP=1", "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=120,
    )
    if r.returncode != 0:
        raise RuntimeError("psql failed: " + r.stderr[:500])
    txt = r.stdout.strip()
    return json.loads(txt) if txt else None


def sql_scalar(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-v", "ON_ERROR_STOP=1", "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=120,
    )
    if r.returncode != 0:
        raise RuntimeError("psql failed: " + r.stderr[:500])
    return r.stdout.strip()


# ---- Tiny DOM (stdlib only) --------------------------------------------------
VOID = {"area", "base", "br", "col", "embed", "hr", "img", "input", "link",
        "meta", "param", "source", "track", "wbr"}


class Node:
    __slots__ = ("tag", "attrs", "children", "parent", "text")

    def __init__(self, tag, attrs=None, parent=None):
        self.tag = tag
        self.attrs = attrs or {}
        self.children = []
        self.parent = parent
        self.text = ""


class DOMParser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.root = Node("#document")
        self.stack = [self.root]

    def handle_starttag(self, tag, attrs):
        tag = tag.lower()
        node = Node(tag, {k.lower(): (v if v is not None else "") for k, v in attrs}, self.stack[-1])
        self.stack[-1].children.append(node)
        if tag not in VOID:
            self.stack.append(node)

    def handle_startendtag(self, tag, attrs):
        tag = tag.lower()
        node = Node(tag, {k.lower(): (v if v is not None else "") for k, v in attrs}, self.stack[-1])
        self.stack[-1].children.append(node)

    def handle_endtag(self, tag):
        tag = tag.lower()
        for i in range(len(self.stack) - 1, 0, -1):
            if self.stack[i].tag == tag:
                del self.stack[i:]
                return

    def handle_data(self, data):
        if self.stack:
            self.stack[-1].text += data


def parse(html):
    p = DOMParser()
    p.feed(html or "")
    return p.root


def text(n):
    if n is None:
        return ""
    if n.tag == "#document" or n.tag == "#text":
        return n.text
    return n.text + "".join(text(c) for c in n.children)


def classes(n):
    return (n.attrs.get("class") or "").split()


def has_cls(n, c):
    return c in classes(n)


def find_all(n, pred):
    out = []
    if pred(n):
        out.append(n)
    for c in n.children:
        if c.tag != "#text":
            out.extend(find_all(c, pred))
    return out


def direct(n, tag=None, cls=None):
    return [c for c in n.children
            if c.tag != "#text" and (tag is None or c.tag == tag)
            and (cls is None or cls in classes(c))]


def details_zone_td(doc):
    rows = [n for n in find_all(doc, lambda n: n.tag == "tr" and n.attrs.get("data-field") == "zone")]
    if not rows:
        ths = [n for n in find_all(doc, lambda n: n.tag == "th" and text(n).strip().lower() == "zone")]
        if ths and ths[0].parent is not None:
            rows = [ths[0].parent]
    if not rows:
        return None
    tds = direct(rows[0], "td")
    return tds[0] if tds else None


def point_rows(doc):
    return [n for n in find_all(doc, lambda n: n.tag == "tr"
                               and "rare-point-row" in classes(n)
                               and n.attrs.get("data-point-row") is not None)]


def cells(tr):
    return direct(tr, "td")


def marked_links(doc):
    return [a for a in find_all(doc, lambda n: n.tag == "a")
            if "data-zone-link" in a.attrs or "data-area-zone-link" in a.attrs]


def anchors_in(root, data_attr):
    if root is None:
        return []
    return [a for a in find_all(root, lambda n: n.tag == "a") if data_attr in a.attrs]


def h1_text(doc):
    hs = [n for n in find_all(doc, lambda n: n.tag == "h1")]
    return text(hs[0]).strip() if hs else ""


def href_base(h):
    return (h or "").split("#")[0]


def is_forbidden_zone_href(h):
    h = href_base(h)
    return h in ("/zones/0", "/zones/") or h.startswith("/zones/0/") or h.startswith("/zones/0?")


def name_matches(inner, heading):
    s = (inner or "").strip()
    h = (heading or "").strip()
    bare = s[1:-1].strip() if (s.startswith("[") and s.endswith("]")) else s
    if not bare:
        return False
    return bare == h or bare in h or h in bare or (s and s in h)


def drawer_info(doc):
    out = []
    for d in find_all(doc, lambda n: n.tag == "details" and "prov-drawer" in classes(n)):
        out.append({"open": "open" in d.attrs, "text": text(d)})
    return out


# ---- SQL ground truth --------------------------------------------------------
META_SQL = """
WITH listed AS (
  SELECT DISTINCT entity_id FROM public.statements
  WHERE kind='npc_rare' AND property='status' AND value_json='"listed"'
), npc_f AS (
  SELECT entity_id,
         MAX(CASE WHEN property='name' THEN value_json #>> '{}' END) AS name,
         MAX(CASE WHEN property='zone' THEN value_json #>> '{}' END) AS zone_id
  FROM public.v_field_provenance
  WHERE kind='npc' AND property IN ('name','zone')
  GROUP BY entity_id
), sp AS (
  SELECT entity_id,
         MAX(CASE WHEN jsonb_typeof(value_json)='array' THEN jsonb_array_length(value_json) ELSE 0 END)::int AS point_count
  FROM public.v_field_provenance
  WHERE kind='npc_spawn' AND property='points'
  GROUP BY entity_id
)
SELECT COALESCE(json_agg(t ORDER BY t.id::bigint), '[]'::json)::text
FROM (
  SELECT l.entity_id::int AS id,
         COALESCE(f.name,'') AS name,
         COALESCE(f.zone_id,'') AS zone_id,
         COALESCE(zn.zone_name,'') AS zone_name,
         COALESCE(sp.point_count,0) AS point_count
  FROM listed l
  LEFT JOIN npc_f f ON f.entity_id=l.entity_id
  LEFT JOIN sp ON sp.entity_id=l.entity_id
  LEFT JOIN LATERAL (
    SELECT z.value_json #>> '{}' AS zone_name
    FROM public.v_field_provenance z
    WHERE z.kind='zone' AND z.property='name'
      AND z.entity_id = NULLIF(f.zone_id,'0')
    ORDER BY z.statement_count DESC, z.rank ASC
    LIMIT 1
  ) zn ON true
  ORDER BY l.entity_id::bigint
) t
"""

POINTS_SQL_TMPL = """
SELECT COALESCE(json_agg(t ORDER BY t.id::bigint, t.statement_count DESC, t.rank ASC), '[]'::json)::text
FROM (
  SELECT entity_id::int AS id, value_json::text AS points_json, statement_count, rank
  FROM public.v_field_provenance
  WHERE kind='npc_spawn' AND property='points'
    AND entity_id::int = ANY(ARRAY[{ids}])
) t
"""

ZONE_NAMES_SQL_TMPL = """
SELECT COALESCE(json_agg(t ORDER BY t.id::bigint), '[]'::json)::text
FROM (
  SELECT z.entity_id::int AS id, z.value_json #>> '{{}}' AS name
  FROM public.v_field_provenance z
  WHERE z.kind='zone' AND z.property='name'
    AND z.entity_id::int = ANY(ARRAY[{ids}])
  ORDER BY z.entity_id, z.statement_count DESC, z.rank ASC
) t
"""


def decode_points(raw):
    if not raw:
        return []
    try:
        v = json.loads(raw)
    except Exception:
        return []
    while isinstance(v, str):
        try:
            v = json.loads(v)
        except Exception:
            return []
    if not isinstance(v, list):
        return []
    out = []
    for p in v:
        if not isinstance(p, dict):
            continue
        m = p.get("map")
        if isinstance(m, bool):
            m = int(m)
        if isinstance(m, float) and m.is_integer():
            m = int(m)
        if not isinstance(m, int):
            m = 0
        out.append({"map": m, "x": p.get("x"), "y": p.get("y"), "keys": sorted(p.keys())})
    return out


def int_array_sql(ids):
    return ",".join(str(int(i)) for i in sorted(set(int(i) for i in ids)))


def points_for(ids):
    ids = [int(i) for i in ids]
    if not ids:
        return {}
    rows = sql_json(POINTS_SQL_TMPL.format(ids=int_array_sql(ids))) or []
    out = {}
    for r in rows:
        out.setdefault(int(r["id"]), r.get("points_json") or "")
    return out


def zone_names_for(ids):
    ids = [int(i) for i in ids if str(i).isdigit()]
    if not ids:
        return {}
    rows = sql_json(ZONE_NAMES_SQL_TMPL.format(ids=int_array_sql(ids))) or []
    out = {}
    for r in rows:
        out.setdefault(int(r["id"]), r.get("name") or "")
    return out


def run_old_verify_rares():
    log_path = os.path.join(TMP_WORK, "old_verify_rares.log")
    env = dict(os.environ, EXTERNAL_BASE=BASE, DSN=DSN, PORT="19320",
               PGOPTIONS="-c default_transaction_read_only=on")
    try:
        r = subprocess.run(["bash", OLD_SCRIPT], capture_output=True, text=True,
                           timeout=900, env=env)
    except subprocess.TimeoutExpired:
        report(False, "old_verify_rares_base_regression", "timeout after 900s")
        return
    out = (r.stdout or "") + (r.stderr or "")
    try:
        with open(log_path, "w") as f:
            f.write(out)
    except Exception:
        pass
    summary_lines = [ln for ln in out.splitlines() if ln.startswith("SUMMARY ")]
    old_summary = summary_lines[-1] if summary_lines else "(no SUMMARY line)"
    fail_lines = [ln for ln in out.splitlines() if ln.startswith("FAIL ")]
    density_lines = [ln for ln in out.splitlines()
                     if ln.startswith("PASS density_") or ln.startswith("FAIL density_")]
    for ln in density_lines:
        print("OLD " + ln, flush=True)
    ok = r.returncode == 0 and "fail_count=0" in old_summary
    detail = f"rc={r.returncode} {old_summary} fails={len(fail_lines)} source={OLD_SOURCE}"
    if not ok:
        detail += f" log={log_path}"
    report(ok, "old_verify_rares_base_regression", detail)
    if not ok:
        tail = "\n".join(out.splitlines()[-120:])
        print("----- old verify_rares.sh output (tail) -----")
        print(tail)


# ---- Main --------------------------------------------------------------------
def main():
    # Harness facts: /rares/100 pre-fix signature and the exact six-link target.
    code100, html100, _, _ = fetch(BASE + "/rares/100")
    doc100 = parse(html100) if code100 == 200 else None
    marked100 = len(marked_links(doc100)) if doc100 is not None else 0
    rows100 = point_rows(doc100) if doc100 is not None else []
    raw12 = 0
    for tr in rows100:
        cs = cells(tr)
        if len(cs) >= 5:
            area = cs[4]
            if text(area).strip() == "12" and not anchors_in(area, "data-area-zone-link"):
                raw12 += 1
    signature = (code100 == 200 and marked100 == 0 and raw12 > 0)

    if EXTERNAL and signature:
        print(f"PRE_FIX_SIGNATURE base={BASE} /rares/100 marked_zone_links={marked100} "
              f"raw_area_12_rows={raw12} expected_pre_fix=0/marked>0", flush=True)
        report(False, "pre_fix_signature_not_present",
               f"marked={marked100} raw_area_12={raw12} (expected fixed: >0 marked, 0 raw 12)")
        return 3
    report(not signature, "pre_fix_signature_absent",
           f"/rares/100 marked={marked100} raw_area_12={raw12}")

    # ---- SQL listed-rare metadata + sampling --------------------------------
    listed_rows = sql_json(META_SQL) or []
    by_id = {}
    for r in listed_rows:
        by_id.setdefault(int(r["id"]), r)
    missing_ids = {i for i, r in by_id.items()
                   if str(r["zone_id"]) in ("", "0") or not str(r["zone_name"]).strip()}
    valid_rows = [r for i, r in by_id.items() if i not in missing_ids]

    sample = []
    seen = set()

    def add(r):
        if int(r["id"]) not in seen:
            seen.add(int(r["id"]))
            sample.append(r)

    # 1) one rare per distinct non-zero zone first (diverse).
    seen_zones = set()
    for r in sorted(valid_rows, key=lambda r: (str(r["zone_id"]), int(r["id"]))):
        z = str(r["zone_id"])
        if z in seen_zones:
            continue
        seen_zones.add(z)
        add(r)
    # 2) fill to at least 20 linked (non-zero-zone) pages / 25 total sample.
    valid_added = sum(1 for r in sample if int(r["id"]) not in missing_ids)
    for r in sorted(valid_rows, key=lambda r: int(r["id"])):
        if valid_added >= 25:
            break
        if int(r["id"]) not in seen:
            add(r)
            valid_added += 1
    # 3) EVERY missing/empty/zero-zone listed rare.
    for r in sorted(by_id.values(), key=lambda r: int(r["id"])):
        if int(r["id"]) in missing_ids:
            add(r)
    # 4) required pages, and a hard floor of 25 sampled rares.
    for forced in (100, 61):
        if forced in by_id:
            add(by_id[forced])
    for r in sorted(by_id.values(), key=lambda r: int(r["id"])):
        if len(sample) >= 25:
            break
        add(r)

    sample_ids = [int(r["id"]) for r in sample]
    missing_sample = [i for i in sample_ids if i in missing_ids]
    linked_sample = [i for i in sample_ids if i not in missing_ids]
    distinct_zones = len({str(by_id[i]["zone_id"]) for i in linked_sample})

    print(f"MISSING_ZONE_RARES count={len(missing_ids)} "
          f"ids={sorted(missing_ids)[:50]}{' ...' if len(missing_ids) > 50 else ''}", flush=True)
    print(f"SAMPLING listed={len(by_id)} sample={len(sample)} "
          f"linked_pages={len(linked_sample)} missing_zone_pages={len(missing_sample)} "
          f"distinct_zones={distinct_zones}", flush=True)

    report(len(sample) >= 25 and len(linked_sample) >= 20 and distinct_zones >= 2
           and set(missing_ids) <= set(sample_ids) and 100 in sample_ids and 61 in sample_ids,
           "sql_sampling_coverage",
           f"sample={len(sample)} listed={len(by_id)} linked_pages={len(linked_sample)} "
           f"missing_zone_pages={len(missing_sample)} missing_count={len(missing_ids)} "
           f"distinct_zones={distinct_zones} forced_100_61={'yes' if 100 in sample_ids and 61 in sample_ids else 'no'}")

    # Bulk points + zone names for the sample.
    points_json = points_for(sample_ids)
    all_maps = set()
    decoded = {}
    for i in sample_ids:
        pts = decode_points(points_json.get(i))
        decoded[i] = pts
        all_maps.update(p["map"] for p in pts)
    zone_names = zone_names_for(sorted(all_maps))

    # ---- Ground-truth premise: points carry "map", never "area" ----------------
    total_points = sum(len(v) for v in decoded.values())
    with_map = sum(1 for v in decoded.values() for p in v if "map" in p["keys"])
    with_area = sum(1 for v in decoded.values() for p in v if "area" in p["keys"])
    report(with_map == total_points and with_area == 0,
           "npc_spawn_points_use_map_field",
           f"points={total_points} with_map={with_map} with_area={with_area} "
           f"missing_map={total_points - with_map}")

    # ---- Per-rare assertions + evidence --------------------------------------
    mismatches = []
    pages_ok = rows_ok = links_ok = 0
    linked_pages = 0
    missing_pages = 0
    target_links = {}

    for r in sample:
        rid = int(r["id"])
        exp_zone_id = str(r["zone_id"])
        exp_zone_name = str(r["zone_name"])
        zone_valid = exp_zone_id not in ("", "0") and bool(exp_zone_name)
        pts = decoded.get(rid, [])
        resolved = sum(1 for p in pts if p["map"] > 0 and zone_names.get(p["map"]) not in (None, ""))
        unresolved = len(pts) - resolved
        exp_marked = (1 if zone_valid else 0) + resolved

        rm = []
        code, html, _, _ = fetch(f"{BASE}/rares/{rid}")
        if code != 200:
            rm.append(f"{rid}: status={code} expected=200")
        else:
            pages_ok += 1
            doc = parse(html)
            h1 = h1_text(doc)
            zone_td = details_zone_td(doc)
            prows = point_rows(doc)
            cs_list = [cells(tr) for tr in prows]

            if rid in missing_ids:
                missing_pages += 1
            # Details Zone cell: exactly one correct link when resolvable, plain text otherwise.
            zone_links = anchors_in(zone_td, "data-zone-link")
            if zone_valid:
                if not (len(zone_links) == 1
                        and zone_links[0].attrs.get("href") == f"/zones/{exp_zone_id}"
                        and text(zone_links[0]).strip() == f"[{exp_zone_name}]"):
                    rm.append(f"{rid}: details_zone expected link /zones/{exp_zone_id} "
                              f"[{exp_zone_name}] got "
                              f"{[(a.attrs.get('href'), text(a).strip()) for a in zone_links]}")
                if zone_td is None or not text(zone_td).strip():
                    rm.append(f"{rid}: details_zone empty text")
            else:
                if zone_td is None or text(zone_td).strip() != "Not recorded":
                    rm.append(f"{rid}: details_zone expected Not recorded fallback")
                if zone_td is not None and find_all(zone_td, lambda n: n.tag == "a"):
                    rm.append(f"{rid}: details_zone fallback contains an anchor")

            # Point rows vs SQL npc_spawn.points (order preserved), Area from "map".
            if len(prows) != len(pts):
                rm.append(f"{rid}: point_rows={len(prows)} sql_points={len(pts)}")
            else:
                rows_ok += 1
            if len(pts) == 0:
                if 'data-rare-empty-spawn' not in (html or ""):
                    rm.append(f"{rid}: zero-point page missing data-rare-empty-spawn empty state")
            for i, p in enumerate(pts):
                if i >= len(cs_list):
                    break
                cs = cs_list[i]
                if len(cs) != 5 or prows[i].attrs.get("data-point-row") != str(i + 1):
                    rm.append(f"{rid}: point#{i+1} row marker or cell count mismatch")
                    continue
                area_td = cs[4]
                links = anchors_in(area_td, "data-area-zone-link")
                m = p["map"]
                zname = zone_names.get(m) if m > 0 else None
                if m > 0 and zname:
                    if not (len(links) == 1
                            and links[0].attrs.get("href") == f"/zones/{m}"
                            and text(links[0]).strip() == f"[{zname}]"):
                        rm.append(f"{rid}: point#{i+1} map={m} expected link /zones/{m} "
                                  f"[{zname}] got "
                                  f"{[(a.attrs.get('href'), text(a).strip()) for a in links]}")
                else:
                    if find_all(area_td, lambda n: n.tag == "a") or text(area_td).strip() != str(m):
                        rm.append(f"{rid}: point#{i+1} expected plain fallback {m!r}; got {text(area_td)!r}")
                for a in find_all(area_td, lambda n: n.tag == "a"):
                    if is_forbidden_zone_href(a.attrs.get("href", "")):
                        rm.append(f"{rid}: point#{i+1} forbidden zone href={a.attrs.get('href')!r}")

            # Total marked links and kind counts must equal 1 zone + resolved areas.
            marked = marked_links(doc)
            if marked:
                linked_pages += 1
            zone_marked = [a for a in marked if "data-zone-link" in a.attrs]
            area_marked = [a for a in marked if "data-area-zone-link" in a.attrs]
            if len(marked) != exp_marked:
                rm.append(f"{rid}: marked_links={len(marked)} expected={exp_marked} "
                          f"zone_valid={zone_valid} resolved_areas={resolved} "
                          f"actual_zone={len(zone_marked)} actual_area={len(area_marked)}")
            if len(zone_marked) != (1 if zone_valid else 0):
                rm.append(f"{rid}: zone_marked={len(zone_marked)} expected={1 if zone_valid else 0}")
            if len(area_marked) != resolved:
                rm.append(f"{rid}: area_marked={len(area_marked)} expected={resolved}")

            # No /zones/0 or /zones/ anywhere on the page (anchors + raw href attrs).
            bad = sorted({a.attrs.get("href", "") for a in find_all(doc, lambda n: n.tag == "a")
                          if is_forbidden_zone_href(a.attrs.get("href", ""))})
            if bad:
                rm.append(f"{rid}: forbidden_zone_hrefs={bad[:5]}")

            # Evidence line (per-rare mapping/counts).
            print(f"EVIDENCE id={rid} zone={exp_zone_id or '-'} zone_name={exp_zone_name or '-'} "
                  f"zone_links={len(zone_marked)} area_links={len(area_marked)} "
                  f"point_rows={len(prows)} sql_points={len(pts)} resolved_areas={resolved} "
                  f"unresolved_areas={unresolved} marked={len(marked)} expected_marked={exp_marked} "
                  f"missing_zone={rid in missing_ids} h1={h1[:70]!r} mismatches={len(rm)}",
                  flush=True)

            # Register every marked link target for the target sweep.
            for a in marked:
                h = href_base(a.attrs.get("href", ""))
                if h.startswith("/zones/"):
                    target_links.setdefault(h, []).append((rid, text(a).strip()))

        if rm:
            mismatches.extend(rm)
        else:
            links_ok += 1

    report(not mismatches and linked_pages >= 20 and pages_ok == len(sample) and rows_ok == len(sample)
           and links_ok == len(sample),
           "sampled_details_zone_area_links",
           f"sample={len(sample)} fetched={pages_ok} point_rows_ok={rows_ok} "
           f"link_expectations_ok={links_ok} linked_pages={linked_pages} "
           f"missing_zone_pages={missing_pages} distinct_zones={distinct_zones} "
           f"missing_count={len(missing_ids)} mismatches={mismatches[:5]}")

    # ---- Explicit /rares/100 contract: Details zone + all five Area links ------
    code100b, html100b, _, _ = fetch(BASE + "/rares/100")
    doc100b = parse(html100b) if code100b == 200 else None
    zt100 = details_zone_td(doc100b)
    zl100 = anchors_in(zt100, "data-zone-link")
    pr100 = point_rows(doc100b) if doc100b is not None else []
    area_links100 = []
    for tr in pr100:
        cs = cells(tr)
        area_links100.append(anchors_in(cs[4], "data-area-zone-link") if len(cs) >= 5 else [])
    ok100 = (
        code100b == 200
        and doc100b is not None
        and len(zl100) == 1
        and zl100[0].attrs.get("href") == "/zones/12"
        and text(zl100[0]).strip() == "[Elwynn Forest]"
        and len(pr100) == 5
        and all(len(a) == 1 and a[0].attrs.get("href") == "/zones/12"
                and text(a[0]).strip() == "[Elwynn Forest]" for a in area_links100)
        and not any(is_forbidden_zone_href(a.attrs.get("href", ""))
                    for a in find_all(doc100b, lambda n: n.tag == "a"))
    )
    report(ok100, "rares100_details_and_five_area_links_exact",
           f"status={code100b} point_rows={len(pr100)} "
           f"details_zone={[(a.attrs.get('href'), text(a).strip()) for a in zl100]} "
           f"area_links={[(a.attrs.get('href'), text(a).strip()) for links in area_links100 for a in links]}")

    # ---- Every marked link target: 200, no redirect, bracketed name in h1 -----
    target_rows = []
    target_bad = []
    verified_by_rare = {}
    for href in sorted(target_links):
        links = target_links[href]
        code, body, final, headers = fetch(BASE + href, no_redirect=True)
        if code != 200:
            target_bad.append(f"{href}: status={code} location={headers.get('location')!r} "
                              f"links={len(links)}")
            target_rows.append((href, code, 0, 0, len(links)))
            continue
        if final != BASE + href:
            target_bad.append(f"{href}: redirected_to={final} links={len(links)}")
            target_rows.append((href, code, 0, 0, len(links)))
            continue
        tdoc = parse(body)
        h1 = h1_text(tdoc)
        ok_inner = 0
        for rid, inner in links:
            if name_matches(inner, h1):
                ok_inner += 1
                verified_by_rare[rid] = verified_by_rare.get(rid, 0) + 1
            else:
                target_bad.append(f"{href}: inner={inner!r} h1={h1!r} rare={rid}")
        target_rows.append((href, code, 0, ok_inner, len(links)))
        print(f"TARGET {href} status={code} redirects=0 h1={h1[:90]!r} "
              f"links={len(links)} inner_match={ok_inner}", flush=True)

    ok_targets = sum(1 for t in target_rows if t[1] == 200 and t[3] == t[4])
    non200 = sum(t[1] != 200 for t in target_rows)
    name_mismatches = sum(t[4] - t[3] for t in target_rows if t[1] == 200)
    report(not target_bad and len(target_links) > 0 and ok_targets == len(target_rows),
           "link_targets_200_no_redirect_h1_match",
           f"targets={len(target_rows)} ok={ok_targets} non200_or_redirect={non200} "
           f"name_mismatches={name_mismatches} details={target_bad[:5]}")
    print(f"LINK_SUMMARY marked_links_total={sum(len(v) for v in target_links.values())} "
          f"targets={len(target_rows)} targets_ok={ok_targets} "
           f"non200={non200} name_mismatches={name_mismatches}", flush=True)
    for r in sample:
        rid = int(r["id"])
        print(f"ACCURACY rare={rid} links_matching_200_h1={verified_by_rare.get(rid, 0)}", flush=True)

    # ---- Drawers intact/collapsed on /100 and /61 (and unchanged vs prod) ----
    drawer_bad = []
    for rid in (100, 61):
        code, html, _, _ = fetch(f"{BASE}/rares/{rid}")
        if code != 200:
            drawer_bad.append(f"{rid}: status={code}")
            continue
        ds = drawer_info(parse(html))
        if not ds:
            drawer_bad.append(f"{rid}: no prov-drawer")
            continue
        if any(d["open"] for d in ds):
            drawer_bad.append(f"{rid}: {sum(1 for d in ds if d['open'])} open drawers")
        for d in ds:
            if "raw:" not in d["text"]:
                drawer_bad.append(f"{rid}: drawer missing raw content")
            if "layer:" not in d["text"] and "source:" not in d["text"]:
                drawer_bad.append(f"{rid}: drawer missing provenance fields")
        if rid == 100 and len(ds) < 2:
            drawer_bad.append(f"{rid}: drawers={len(ds)} expected>=2")
        if rid == 61 and len(ds) < 1:
            drawer_bad.append(f"{rid}: drawers={len(ds)} expected>=1")
        # Intact = same drawer set/content as prod (GET-only baseline).
        pcode, phtml, _, _ = fetch(PROD_BASE + f"/rares/{rid}")
        if pcode == 200:
            pds = drawer_info(parse(phtml))
            if len(pds) != len(ds) or [d["text"] for d in pds] != [d["text"] for d in ds]:
                drawer_bad.append(f"{rid}: drawers differ from prod "
                                 f"(cand={len(ds)} prod={len(pds)})")
        else:
            drawer_bad.append(f"{rid}: prod baseline status={pcode}")
    report(not drawer_bad, "prov_drawers_intact_closed_100_61",
           f"bad={drawer_bad[:5]}")

    # ---- /rares and /rares?zone=12 200 + SQL count parity ----------------------
    code_idx, html_idx, _, _ = fetch(BASE + "/rares")
    code_z12, html_z12, _, _ = fetch(BASE + "/rares?zone=12")
    try:
        total_sql = int(sql_scalar(
            "SELECT count(*)::text FROM (SELECT DISTINCT entity_id FROM public.statements "
            "WHERE kind='npc_rare' AND property='status' AND value_json='\"listed\"') t"))
        zone12_sql = int(sql_scalar(
            "SELECT count(*)::text FROM (SELECT DISTINCT entity_id FROM public.statements "
            "WHERE kind='npc_rare' AND property='status' AND value_json='\"listed\"' "
            "AND entity_id IN (SELECT entity_id FROM public.v_field_provenance "
            "WHERE kind='npc' AND property='zone' AND value_json #>> '{}'='12')) t"))
    except Exception as e:
        total_sql = zone12_sql = -1
        print("SQL parity query failed: " + str(e)[:300], flush=True)
    m_idx = re.search(r'data-rare-total="(\d+)"', html_idx or "")
    m_z12 = re.search(r'data-rare-total="(\d+)"', html_z12 or "")
    got_idx = int(m_idx.group(1)) if m_idx else None
    got_z12 = int(m_z12.group(1)) if m_z12 else None
    report(code_idx == 200 and code_z12 == 200 and got_idx == total_sql and got_z12 == zone12_sql,
           "rares_and_zone12_200_counts_match_sql",
           f"/rares={code_idx} total={got_idx}/{total_sql} "
           f"/rares?zone=12={code_z12} total={got_z12}/{zone12_sql}")

    # ---- Unchanged BASE verify_rares.sh in EXTERNAL_BASE mode (density + broad) -
    run_old_verify_rares()

    # ---- Playwright: six links >=12px, overflow, clicks, JS-off SSR ------------
    pw_js = os.path.join(TMP_WORK, "pw_zone_links.js")
    with open(pw_js, "w") as f:
        f.write(r"""
const { chromium } = require('playwright');
(async () => {
  const base = process.argv[2];
  const out = { errors: [] };
  const browser = await chromium.launch({ headless: true, args: ['--no-sandbox'] });

  async function newPage(vp, jsEnabled) {
    const ctx = await browser.newContext({
      viewport: vp, isMobile: false, hasTouch: false, javaScriptEnabled: jsEnabled,
    });
    const p = await ctx.newPage();
    p.on('pageerror', e => out.errors.push(String(e)));
    return { ctx, p };
  }

  async function clickAndWatch(p, selector) {
    const link = p.locator(selector).first();
    if (await link.count() === 0) {
      return { href: null, navigated: false, status: 0, h1: '', error: 'link_not_found' };
    }
    const href = await link.getAttribute('href');
    try {
      const navPromise = p.waitForNavigation({ waitUntil: 'load', timeout: 15000 }).catch(() => null);
      await link.click();
      const nav = await navPromise;
      await p.waitForLoadState('load').catch(() => {});
      const status = nav?.status() ?? 0;
      const h1 = (await p.locator('h1').first().innerText().catch(() => '')).trim();
      return { href, navigated: !!nav, status, h1, url: p.url() };
    } catch (e) {
      return { href: href || null, navigated: false, status: 0, h1: '', error: String(e).slice(0, 300) };
    }
  }

  for (const vp of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
    const { ctx, p } = await newPage(vp, true);
    const resp = await p.goto(base + '/rares/100', { waitUntil: 'networkidle', timeout: 30000 });
    const data = await p.evaluate(() => {
      const links = Array.from(document.querySelectorAll('a[data-zone-link], a[data-area-zone-link]'))
        .map(a => ({
          href: a.getAttribute('href') || '',
          text: a.textContent.trim(),
          kind: a.hasAttribute('data-zone-link') ? 'zone' : 'area',
          fs: parseFloat(getComputedStyle(a).fontSize),
        }));
      const below = [];
      for (const el of document.querySelectorAll('body *')) {
        const st = getComputedStyle(el);
        if (st.display === 'none' || st.visibility === 'hidden') continue;
        if (el.getClientRects().length === 0) continue;
        if (!Array.from(el.childNodes).some(x => x.nodeType === 3 && x.textContent.trim())) continue;
        const fs = parseFloat(st.fontSize);
        if (fs < 12) below.push(el.tagName + ':' + fs);
      }
      return {
        status: 0,
        links,
        overflow: document.documentElement.scrollWidth - window.innerWidth,
        below12: below.length,
        belowSample: below.slice(0, 10),
        pointRows: document.querySelectorAll('tr.rare-point-row[data-point-row]').length,
        detailsZoneLink: document.querySelectorAll('tr[data-field="zone"] a[data-zone-link]').length,
        h1: (document.querySelector('h1') || { textContent: '' }).textContent.trim(),
      };
    });
    data.status = resp.status();
    out['rares100@' + vp.width] = data;

    for (const route of ['/rares', '/rares?zone=12', '/rares/61']) {
      const r2 = await p.goto(base + route, { waitUntil: 'networkidle', timeout: 30000 });
      out['overflow@' + vp.width + route] = {
        status: r2.status(),
        overflow: await p.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
      };
    }

    await p.goto(base + '/rares/100', { waitUntil: 'networkidle' });
    out['click_zone@' + vp.width] = await clickAndWatch(p, 'a[data-zone-link]');
    await p.goto(base + '/rares/100', { waitUntil: 'networkidle' });
    out['click_area@' + vp.width] = await clickAndWatch(p, 'a[data-area-zone-link]');
    await ctx.close();
  }

  // JS-off SSR at 1440x900.
  {
    const { ctx, p } = await newPage({ width: 1440, height: 900 }, false);
    const r = await p.goto(base + '/rares/100', { waitUntil: 'load', timeout: 30000 });
    out.jsoff = {
      status: r.status(),
      markedLinks: await p.locator('a[data-zone-link], a[data-area-zone-link]').count(),
      zoneLink: await p.locator('tr[data-field="zone"] a[data-zone-link]').count(),
      areaLinks: await p.locator('a[data-area-zone-link]').count(),
      pointRows: await p.locator('tr.rare-point-row[data-point-row]').count(),
      h1: (await p.locator('h1').first().innerText().catch(() => '')).trim(),
      listRows: await (async () => {
        await p.goto(base + '/rares', { waitUntil: 'load', timeout: 30000 });
        return p.locator('table.rare-index-table tbody tr').count();
      })(),
      zone12Status: await (async () => {
        const rr = await p.goto(base + '/rares?zone=12', { waitUntil: 'load', timeout: 30000 });
        return rr.status();
      })(),
    };
    await ctx.close();
  }

  await browser.close();
  console.log(JSON.stringify(out));
})().catch(e => { console.error(String(e && e.stack || e)); process.exit(2); });
""")

    pw = None
    if not NODE_PATH:
        report(False, "playwright_run", "Node Playwright NODE_PATH not discovered")
    else:
        try:
            r = subprocess.run(["node", pw_js, BASE], capture_output=True, text=True,
                               timeout=300, env=dict(os.environ, NODE_PATH=NODE_PATH))
            if r.returncode == 0 and r.stdout.strip():
                pw = json.loads(r.stdout.strip().splitlines()[-1])
            else:
                report(False, "playwright_run",
                       f"rc={r.returncode} stderr={r.stderr[-500:]}")
        except Exception as e:
            report(False, "playwright_run", str(e)[:500])

    if pw is not None:
        font_bad = []
        for vp in (1440, 390):
            d = pw.get(f"rares100@{vp}", {})
            links = d.get("links", [])
            if d.get("status") != 200:
                font_bad.append(f"@{vp}: status={d.get('status')}")
            if len(links) != 6:
                font_bad.append(f"@{vp}: marked_links={len(links)} expected=6")
            zones = [l for l in links if l.get("kind") == "zone"]
            areas = [l for l in links if l.get("kind") == "area"]
            if len(zones) != 1 or len(areas) != 5:
                font_bad.append(f"@{vp}: zone_links={len(zones)} area_links={len(areas)} expected 1/5")
            for l in links:
                if l.get("fs", 0) < 12:
                    font_bad.append(f"@{vp}: {l.get('href')} fs={l.get('fs')} text={l.get('text')!r}")
            if d.get("pointRows") != 5:
                font_bad.append(f"@{vp}: point_rows={d.get('pointRows')} expected=5")
            if d.get("detailsZoneLink") != 1:
                font_bad.append(f"@{vp}: details_zone_links={d.get('detailsZoneLink')} expected=1")
            if d.get("overflow") != 0:
                font_bad.append(f"@{vp}: overflow={d.get('overflow')}")
            if d.get("below12", 0) > 0:
                font_bad.append(f"@{vp}: below12={d.get('below12')} sample={d.get('belowSample', [])[:3]}")
        for vp in (1440, 390):
            for route in ("/rares", "/rares?zone=12", "/rares/61"):
                o = pw.get(f"overflow@{vp}{route}", {})
                if o.get("status") != 200 or o.get("overflow") != 0:
                    font_bad.append(f"overflow@{vp}{route}: {o}")
        metrics = {vp: {"fonts": [l["fs"] for l in pw.get(f"rares100@{vp}", {}).get("links", [])],
                        "overflow": pw.get(f"rares100@{vp}", {}).get("overflow")} for vp in (1440, 390)}
        report(not font_bad, "playwright_six_links_font_12px_no_overflow",
               f"viewports={metrics} bad={font_bad[:3]}")

        click_bad = []
        for vp in (1440, 390):
            for label, key in (("zone", "click_zone"), ("area", "click_area")):
                c = pw.get(f"{key}@{vp}", {})
                if (not c.get("navigated") or c.get("status") != 200
                        or c.get("href") != "/zones/12" or c.get("url") != BASE + "/zones/12"
                        or "Elwynn Forest" not in (c.get("h1") or "")):
                    click_bad.append(f"{label}@{vp}: {c}")
        report(not click_bad, "playwright_click_zone_and_area_links_200",
               f"bad={click_bad[:2]}")

        j = pw.get("jsoff", {})
        jo_ok = (j.get("status") == 200 and j.get("markedLinks") == 6
                 and j.get("zoneLink") == 1 and j.get("areaLinks") == 5
                 and j.get("pointRows") == 5 and j.get("listRows") == 50
                 and j.get("zone12Status") == 200)
        report(jo_ok, "playwright_js_off_ssr_links_and_rows",
               json.dumps({k: j.get(k) for k in
                           ("status", "markedLinks", "zoneLink", "areaLinks",
                            "pointRows", "listRows", "zone12Status")}))
        report(not pw.get("errors"), "playwright_no_page_errors",
               f"errors={pw.get('errors', [])[:3]}")
    else:
        report(False, "playwright_six_links_font_12px_no_overflow", "playwright unavailable")
        report(False, "playwright_click_zone_and_area_links_200", "playwright unavailable")
        report(False, "playwright_js_off_ssr_links_and_rows", "playwright unavailable")
        report(False, "playwright_no_page_errors", "playwright unavailable")

    # ---- Impeccable: prod vs candidate sets keyed by (antipattern, selector) ---
    # Dedicated Chromium over CDP with a unique user-data-dir (avoids shared
    # profile/SingletonLock clashes); one Node driver scans all base/route/viewport
    # combinations so prod and candidate are measured identically.
    routes = ["/rares/100", "/rares"]
    viewports = ["1440x900", "390x844"]
    jobs = []
    for route in routes:
        for w, h in ((1440, 900), (390, 844)):
            jobs.append({"label": "prod", "base": PROD_BASE, "route": route,
                         "width": w, "height": h, "vp": f"{w}x{h}"})
            jobs.append({"label": "candidate", "base": BASE, "route": route,
                         "width": w, "height": h, "vp": f"{w}x{h}"})

    imp_js = os.path.join(TMP_WORK, "imp_cdp.js")
    with open(imp_js, "w") as f:
        f.write(r"""
const { chromium } = require('playwright');
const { spawnSync } = require('child_process');
const fs = require('fs');
(async () => {
  const [ud, imp, jobsFile, outFile] = process.argv.slice(2);
  const jobs = JSON.parse(fs.readFileSync(jobsFile, 'utf8'));
  fs.rmSync(ud, { recursive: true, force: true });
  fs.mkdirSync(ud, { recursive: true });
  const ctx = await chromium.launchPersistentContext(ud, {
    headless: true,
    args: ['--no-sandbox', '--disable-gpu', '--remote-debugging-address=127.0.0.1',
           '--remote-debugging-port=' + process.env.CDP_PORT],
  });
  const results = {};
  const errors = [];
  try {
    const port = process.env.CDP_PORT;
    const page = ctx.pages()[0] || await ctx.newPage();
    for (const job of jobs) {
      await page.setViewportSize({ width: job.width, height: job.height });
      await page.goto(job.base + job.route, { waitUntil: 'networkidle', timeout: 30000 });
      const r = spawnSync(imp, ['detect', '--cdp', String(port), '--target', job.route, '--json'],
        { encoding: 'utf8', maxBuffer: 32 * 1024 * 1024,
          env: Object.assign({}, process.env, { TMPDIR: process.env.IMP_TMP || ud }) });
      let findings = null;
      let error = null;
      if (r.stdout && r.stdout.trim()) {
        try { findings = JSON.parse(r.stdout); }
        catch (e) {
          error = 'json_error: ' + String(e).slice(0, 200) +
                  ' stderr=' + String(r.stderr || '').slice(-200);
        }
      }
      if (r.status !== 0 && r.status !== 2) {
        error = error || `rc=${r.status} stderr=${String(r.stderr || '').slice(-300)}`;
      }
      if (error || !Array.isArray(findings)) findings = null;
      const key = job.label + '|' + job.route + '|' + job.vp;
      results[key] = { ok: findings !== null, findings, error };
      if (findings === null) errors.push(`${job.label} ${job.route}@${job.vp}: ${error}`);
    }
  } catch (e) {
    errors.push('driver: ' + String(e && e.stack || e).slice(0, 500));
  } finally {
    try { await ctx.close(); } catch (e) { /* ignore */ }
  }
  fs.writeFileSync(outFile, JSON.stringify({ results, errors }));
  if (errors.length) process.exit(3);
})().catch(e => { console.error(String(e && e.stack || e)); process.exit(2); });
""")

    imp_jobs_file = os.path.join(TMP_WORK, "imp_jobs.json")
    with open(imp_jobs_file, "w") as f:
        json.dump(jobs, f)
    imp_out_file = os.path.join(TMP_WORK, "imp_out.json")
    prod_sets, cand_sets = {}, {}
    ops_bad = []
    if not NODE_PATH:
        ops_bad.append("Node Playwright NODE_PATH not discovered")
    elif subprocess.check_output(["ss", "-H", "-tln", f"sport = :{os.environ['CDP_PORT']}"], text=True).strip():
        ops_bad.append(f"occupied Chromium debugging port {os.environ['CDP_PORT']}")
    else:
        try:
            r = subprocess.run(
                ["node", imp_js, os.path.join(TMP_WORK, "imp-profile"),
                 IMPECCABLE_BIN, imp_jobs_file, imp_out_file],
                capture_output=True, text=True, timeout=400,
                env=dict(os.environ, NODE_PATH=NODE_PATH, IMP_TMP=IMP_TMP),
            )
            if r.returncode not in (0, 3) or not os.path.isfile(imp_out_file):
                ops_bad.append(f"impeccable driver rc={r.returncode} stderr={r.stderr[-400:]}")
            else:
                with open(imp_out_file) as f:
                    imp_out = json.load(f)
                for key, res in (imp_out.get("results") or {}).items():
                    label, route, vp = key.split("|", 2)
                    if not res.get("ok"):
                        ops_bad.append(f"{label} {route}@{vp}: {res.get('error')}")
                        continue
                    s = {(f.get("antipattern", ""), f.get("selector", "")) for f in res["findings"]}
                    if label == "prod":
                        prod_sets[(route, vp)] = s
                    else:
                        cand_sets[(route, vp)] = s
                for e in (imp_out.get("errors") or []):
                    if e not in ops_bad:
                        ops_bad.append(e)
        except Exception as e:
            ops_bad.append("impeccable driver exception: " + str(e)[:400])

    report(not ops_bad, "impeccable_scan_operational",
           "; ".join(ops_bad[:5]) or f"scans={len(routes) * len(viewports) * 2}")

    new_all = []
    for key in sorted(set(prod_sets) & set(cand_sets)):
        new = sorted(cand_sets[key] - prod_sets[key])
        if new:
            new_all.append(f"{key[0]}@{key[1]}: {new[:5]}")
        print(f"IMPECCABLE {key[0]}@{key[1]} prod={len(prod_sets.get(key, []))} "
              f"cand={len(cand_sets.get(key, []))} new={len(new)}", flush=True)
    report(not ops_bad and len(prod_sets) == len(routes) * len(viewports)
           and len(cand_sets) == len(routes) * len(viewports) and not new_all,
           "impeccable_no_new_findings_vs_prod",
           f"new={new_all[:3] or 'none'} "
           f"prod_scans={len(prod_sets)}/{len(routes) * len(viewports)} "
           f"cand_scans={len(cand_sets)}/{len(routes) * len(viewports)} "
           f"ops_errors={len(ops_bad)}")

    write_result()
    return 0 if fail_count == 0 else 1


try:
    RC = main()
except SystemExit as e:
    RC = int(e.code or 0)
except Exception as e:
    print("FAIL harness_exception " + str(e)[:800], flush=True)
    traceback.print_exc()
    fail_count += 1
    RC = 1
finally:
    write_result()

sys.exit(RC)
PY
PY_RC=$?

# Kill ONLY the preview PID this script started, then confirm the port is free.
if [ -n "${SERVER_PID:-}" ]; then
  kill "$SERVER_PID" 2>/dev/null || true
  for _ in $(seq 1 25); do
    kill -0 "$SERVER_PID" 2>/dev/null || break
    sleep 0.2
  done
  kill -9 "$SERVER_PID" 2>/dev/null || true
  wait "$SERVER_PID" 2>/dev/null || true
  SERVER_PID=""
fi

P_COUNT=0
F_COUNT=1
if [ -f "$TMP_WORK/result.json" ]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
else
  echo "FAIL python_harness_crashed rc=$PY_RC"
  F_COUNT=1
fi

if [ -z "$EXTERNAL_BASE" ]; then
  if python3 - "$PORT_NUM" <<'PY'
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
    echo "PASS cleanup_port_released port=$PORT_NUM"
    P_COUNT=$((P_COUNT + 1))
  else
    echo "FAIL cleanup_port_released port=$PORT_NUM still bound"
    F_COUNT=$((F_COUNT + 1))
  fi
fi

rm -rf "$TMP_WORK"
trap - EXIT INT TERM

echo "SUMMARY pass_count=$P_COUNT fail_count=$F_COUNT"
if [ "$F_COUNT" -eq 0 ]; then
  exit 0
fi
exit 1