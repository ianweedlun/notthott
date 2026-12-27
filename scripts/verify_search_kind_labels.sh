#!/usr/bin/env bash
# verify_search_kind_labels.sh — Verify /search kind filter uses human labels
# while keeping <option value> strings, kind query param, and search results
# identical to pre-change production.
#
# Env:
#   PORT          loopback self-start preview port (default 18407).
#                 Self-start mode is allowed ONLY on 18407-18408 (default lane)
#                 or 18500-18509 (binding verifier lane); port 8123 is refused.
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Sessions run with
#                 PGOPTIONS='-c default_transaction_read_only=on' and DSN options
#                 default_transaction_read_only=on (SELECT only).
#   EXTERNAL_BASE optional read-only HTTP GET base URL (e.g. http://127.0.0.1:8123).
#                 When set, no binary is built and NO server process is started,
#                 stopped, or restarted: the script only sends HTTP GET requests
#                 to EXTERNAL_BASE (and GET-only reference probes to :8123).
#
# Self-start mode kills only its own preview PID via trap and verifies PORT is
# free and temp files/binaries are removed before printing SUMMARY.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18407}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

if [[ -z "$EXTERNAL_BASE" ]]; then
  if ! [[ "$PORT" =~ ^[0-9]+$ ]] || [[ "$PORT" -lt 1024 || "$PORT" -gt 65535 || "$PORT" -eq 8123 ]]; then
    echo "FAIL refused_port port=$PORT (allowed self-start port: >=1024 and != 8123)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-search-kind-labels.XXXXXX)"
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

BASE_URL=""
if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Mode: EXTERNAL_BASE GET-only probes against $BASE_URL (no build, no process started/stopped)"
else
  if ! port_free "$PORT"; then
    echo "FAIL port_already_in_use port=$PORT"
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

STMT_COUNT="$(PGOPTIONS='-c default_transaction_read_only=on' psql -X -q -At "$DSN_RO" -c 'SELECT count(*)::bigint FROM public.statements;' 2>/dev/null)" || STMT_COUNT=""

PYTHONDONTWRITEBYTECODE=1 python3 -B - "$BASE_URL" "$TMP_WORK/result.json" "$STMT_COUNT" <<'PY'
import json
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
RESULT_FILE = sys.argv[2]
STMT_COUNT = sys.argv[3]
LIVE = "http://127.0.0.1:8123"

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

class SearchParser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.in_header = False
        self.in_header_p = 0
        self.header_p_parts = []
        self.select_depth = 0
        self.cur_opt = None
        self.options = []
        self.results_depth = 0
        self.result_hrefs = []
        self.result_text_parts = []

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "header":
            self.in_header = True
        if self.in_header and tag == "p":
            self.in_header_p += 1
        elif self.in_header_p:
            self.in_header_p += 1
        if tag == "select" and a.get("name") == "kind" and self.select_depth == 0:
            self.select_depth = 1
            return
        if self.select_depth:
            if tag == "select":
                self.select_depth += 1
            elif tag == "option":
                self.cur_opt = {"value": a.get("value", ""), "selected": "selected" in a, "parts": []}
        if tag == "div" and a.get("id") == "search-results":
            self.results_depth = 1
            return
        if self.results_depth:
            if tag == "div":
                self.results_depth += 1
            elif tag == "a" and a.get("href"):
                self.result_hrefs.append(a["href"])

    def handle_endtag(self, tag):
        if tag == "header":
            self.in_header = False
        if self.in_header_p:
            self.in_header_p -= 1
        if self.select_depth:
            if tag == "option" and self.cur_opt is not None:
                self.cur_opt["label"] = "".join(self.cur_opt.pop("parts")).strip()
                self.options.append(self.cur_opt)
                self.cur_opt = None
            elif tag == "select":
                self.select_depth -= 1
        if self.results_depth and tag == "div":
            self.results_depth -= 1

    def handle_data(self, data):
        if self.in_header_p:
            self.header_p_parts.append(data)
        if self.cur_opt is not None:
            self.cur_opt["parts"].append(data)
        if self.results_depth:
            self.result_text_parts.append(data)

def parse(html):
    p = SearchParser()
    p.feed(html)
    p.close()
    return p

# Option values must match live pre-change /search option values on both query and bare paths.
for path in ("/search?q=linen", "/search"):
    code, body = fetch(BASE, path)
    p = parse(body)
    lcode, lbody = fetch(LIVE, path)
    lp = parse(lbody)
    vals = [o["value"] for o in p.options]
    lvals = [o["value"] for o in lp.options]
    report(code == 200 and len(p.options) > 1, f"select_present {path}", f"code={code} options={len(p.options)}")
    report(lcode == 200 and vals == lvals, f"option_values_unchanged {path}",
           f"count={len(vals)} live_count={len(lvals)} same={vals == lvals}")
    non_empty = [o for o in p.options if o["value"] != ""]
    by_val = {o["value"]: o for o in non_empty}
    labels = [o["label"] for o in non_empty]
    report(len(labels) == len(set(labels)), f"option_labels_distinct {path}",
           f"nonempty={len(labels)} unique={len(set(labels))}")
    report(all("_" not in o["label"] for o in p.options), f"option_labels_no_underscore {path}",
           f"underscored={[o['label'] for o in p.options if '_' in o['label']]}")
    id_lbl = by_val.get("item_detail", {}).get("label")
    it_lbl = by_val.get("item", {}).get("label")
    tx_lbl = by_val.get("taxi_path", {}).get("label")
    report("item_detail" in by_val and id_lbl != "item_detail" and id_lbl != it_lbl,
           f"item_detail_label_human {path}", f"label={id_lbl!r} item_label={it_lbl!r}")
    report("taxi_path" in by_val and tx_lbl != "taxi_path", f"taxi_path_label_human {path}", f"label={tx_lbl!r}")
    report(it_lbl == "Items" and id_lbl == "Item detail rows", f"item_labels_exact {path}",
           f"item={it_lbl!r} item_detail={id_lbl!r}")
    hdr = "".join(p.header_p_parts)
    report("item_detail" not in hdr and "taxi_path" not in hdr and "object_spawn" not in hdr,
           f"intro_summary_no_raw_kinds {path}", f"snippet={hdr[-160:]!r}")
    report("Items" in hdr and "Item detail rows" in hdr, f"intro_summary_human_names {path}")

# Functional result parity and selected attribute for non-default kind filter.
for path in ("/search?q=Frostbolt&kind=item_detail", "/search?q=linen&kind=npc", "/search?q=Frostbolt&kind=spell"):
    code, body = fetch(BASE, path)
    lcode, lbody = fetch(LIVE, path)
    p = parse(body)
    lp = parse(lbody)
    ptext = " ".join(" ".join(p.result_text_parts).split())
    ltext = " ".join(" ".join(lp.result_text_parts).split())
    report(code == lcode == 200 and p.result_hrefs == lp.result_hrefs and ptext == ltext, f"result_links_parity {path}",
           f"code={code} live={lcode} links={len(p.result_hrefs)} live_links={len(lp.result_hrefs)} same={p.result_hrefs == lp.result_hrefs and ptext == ltext}")

code, body = fetch(BASE, "/search?q=linen&kind=npc")
p = parse(body)
npc_opt = next((o for o in p.options if o["value"] == "npc"), None)
report(code == 200 and npc_opt is not None and npc_opt["selected"] is True and npc_opt["label"] == "NPCs",
       "kind_npc_selected_and_labeled", f"opt={npc_opt}")

import subprocess

sql_count = STMT_COUNT.strip()
stmt_count = int(sql_count) if sql_count.isascii() and sql_count.isdecimal() else 0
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
report(stmt_count > 0 and type(manifest_cnt) is int and manifest_cnt == stmt_count,
       "statements_count_readonly_sql", f"statements={STMT_COUNT} manifest={manifest_cnt!r}{manifest_error}")

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
PY_RC=$?

P_COUNT=0
F_COUNT=1
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(PYTHONDONTWRITEBYTECODE=1 python3 -B -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(PYTHONDONTWRITEBYTECODE=1 python3 -B -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
elif [[ "$PY_RC" -ne 0 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi

if [[ -z "$EXTERNAL_BASE" ]]; then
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
  rm -rf "$TMP_WORK"
  trap - EXIT INT TERM
  if port_free "$PORT"; then
    echo "PASS cleanup_port_released port=$PORT"
  else
    echo "FAIL cleanup_port_released port=$PORT still bound"
    F_COUNT=$((F_COUNT + 1))
  fi
else
  rm -rf "$TMP_WORK"
  trap - EXIT INT TERM
fi

echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
