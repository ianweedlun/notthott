#!/usr/bin/env bash
# verify_home_trust.sh — Verify homepage p.home-trust promise copy and its
# claim-truth backing (no ads, no third-party scripts, no trackers, no AI text).
#
# Env:
#   PORT          loopback preview port (default 18413; port 8123 is refused).
#                 Self-starts a preview on 127.0.0.1:$PORT when EXTERNAL_BASE is unset.
#                 Callers (including detached verification lanes) may pass a free
#                 loopback PORT outside 18413-18414; this script always cleans up
#                 only the preview process it started and verifies $PORT is free.
#   DSN           PostgreSQL DSN (default served DB read-only target:
#                 dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Both DSN options and
#                 PGOPTIONS force default_transaction_read_only=on.
#   EXTERNAL_BASE Optional base URL (e.g. http://127.0.0.1:8123) for read-only
#                 HTTP GET mode against an already-running server (no preview is
#                 started). Used for pre-fix prod comparison where p.home-trust is
#                 expected absent (non-zero exit, fail_count > 0).
#   BASELINE_BASE Base URL for read-only GET before/after density comparison
#                 (default http://127.0.0.1:8123 — GET requests only, never restarted).
#
# Checks (inline Python via PYTHONDONTWRITEBYTECODE=1 — zero .py files written):
#   1. p.home-trust present once on / with exact trust phrases, text-xs, no 11px.
#   2. Claim-truth on /, /items/19019, /spells/116, /ask?q=Frostbolt: every external
#      <script src> starts with '/' (0 non-first-party script loads; first-party
#      inline shell <script> blocks are counted and reported separately), and 0
#      src=/href= attributes start with http://, https://, or // outside the
#      explicit allowlist of intentional GitHub documentation/repository links.
#   3. Official toolkit/scripts/density_budget.py CLI on all 13 budget rows:
#      breaches == [], '/' reading <= 235, and before/after reading vs BASELINE_BASE.
#   4. Served DB statements count matches manifest export.statement_count via read-only SELECT.
# Trap-kills its own preview, removes temp binaries, verifies port free, prints
# one SUMMARY line, and exits 0 iff fail_count == 0.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18413}"
# Default DSN updated 2026-12-28 to current served DB oracle_v3_f1_b777b9da (issue #430).
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
BASELINE_BASE="${BASELINE_BASE:-http://127.0.0.1:8123}"

if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_8123 (production port is never started by this script)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-home-trust.XXXXXX)"
SERVER_PID=""

stop_server() {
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
  stop_server
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

port_free() {
  PYTHONDONTWRITEBYTECODE=1 python3 - "$1" <<'PY'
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

if [[ -n "$EXTERNAL_BASE" ]]; then
  TARGET_BASE="${EXTERNAL_BASE%/}"
  echo "Using EXTERNAL_BASE=$TARGET_BASE (read-only GET mode; no preview started)"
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

  TARGET_BASE="http://127.0.0.1:${PORT}"
  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$TARGET_BASE/" 2>/dev/null || true)"
    if [[ "$CODE" == "200" ]]; then
      READY=1
      break
    fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      echo "FAIL server_process_exited_early port=$PORT"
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

PYTHONDONTWRITEBYTECODE=1 python3 - "$TARGET_BASE" "$BASELINE_BASE" "$ROOT" "$DSN_RO" "$TMP_WORK/result.json" <<'PY'
import importlib.util
import json
import os
import subprocess
import sys
import tempfile
import urllib.request
from html.parser import HTMLParser

sys.dont_write_bytecode = True

BASE = sys.argv[1].rstrip("/")
BASELINE_BASE = sys.argv[2].rstrip("/")
ROOT = sys.argv[3]
DSN_RO = sys.argv[4]
RESULT_FILE = sys.argv[5]

pass_count = 0
fail_count = 0

def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""), flush=True)
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""), flush=True)

def fetch(base, path):
    req = urllib.request.Request(base + path, headers={"User-Agent": "verify-home-trust/1"})
    with urllib.request.urlopen(req, timeout=30) as r:
        return r.status, r.read().decode("utf-8", "replace")

class Probe(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.trust_count = 0
        self.trust_texts = []
        self.trust_classes = []
        self._trust_depth = 0
        self._trust_buf = []
        self.script_total = 0
        self.script_src_local = 0
        self.script_src_non_first_party = []
        self.script_inline = 0
        self.external_attrs = []

    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        cls = d.get("class") or ""
        classes = cls.split()
        if tag == "p" and "home-trust" in classes:
            self.trust_count += 1
            self.trust_classes.append(cls)
            self._trust_depth = 1
            self._trust_buf = []
        elif self._trust_depth:
            self._trust_depth += 1
        if tag == "script":
            self.script_total += 1
            src = d.get("src")
            if src is None:
                self.script_inline += 1
            elif src.startswith("/"):
                self.script_src_local += 1
            else:
                self.script_src_non_first_party.append(src)
        for k, v in attrs:
            if k in ("src", "href") and v and (v.startswith("http://") or v.startswith("https://") or v.startswith("//")):
                self.external_attrs.append((tag, k, v))

    def handle_endtag(self, tag):
        if self._trust_depth:
            self._trust_depth -= 1
            if self._trust_depth == 0:
                self.trust_texts.append(" ".join(" ".join(self._trust_buf).split()))

    def handle_data(self, data):
        if self._trust_depth:
            self._trust_buf.append(data)

# 1. Homepage trust copy
code, home_html = fetch(BASE, "/")
p = Probe()
p.feed(home_html)
p.close()
phrases = ["No ads", "no third-party scripts", "no trackers", "no news feed", "never written by an AI"]
txt = p.trust_texts[0] if p.trust_texts else ""
cls = p.trust_classes[0] if p.trust_classes else ""
ok_trust = (
    code == 200 and p.trust_count == 1
    and all(ph in txt for ph in phrases)
    and "text-xs" in cls.split() and "11px" not in cls
)
report(ok_trust, "home_trust_copy", f"status={code} count={p.trust_count} text={txt!r} class={cls!r}")

# 2. Claim-truth probe on 4 routes
# Exact intentional GitHub documentation/repository hrefs (issue #430); allowed by URL, never by count or origin wildcard.
ALLOWED_EXTERNAL_HREFS = frozenset({
    "https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md",
    "https://github.com/ianweedlun/notthott",
})

def unexpected_external_attrs(external_attrs):
    return [a for a in external_attrs if a[2] not in ALLOWED_EXTERNAL_HREFS]

for route in ["/", "/items/19019", "/spells/116", "/ask?q=Frostbolt"]:
    code, html = fetch(BASE, route)
    sp = Probe()
    sp.feed(html)
    sp.close()
    unexpected = unexpected_external_attrs(sp.external_attrs)
    print(f"INFO claim_truth route={route} scripts_total={sp.script_total} script_src_local={sp.script_src_local} script_inline_first_party={sp.script_inline} non_first_party_script_src={len(sp.script_src_non_first_party)} external_src_href={len(sp.external_attrs)}", flush=True)
    report(code == 200 and len(sp.script_src_non_first_party) == 0 and sp.script_src_local > 0,
           f"non_first_party_scripts_{route}", f"bad={sp.script_src_non_first_party[:3]} local={sp.script_src_local}")
    report(code == 200 and len(unexpected) == 0,
           f"external_src_href_{route}", f"unexpected={unexpected[:3]} external={sp.external_attrs[:3]}")

# 3. Served DB statements count (read-only SELECT)
env_ro = dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on")
psql = subprocess.run(
    ["psql", "-X", "-At", DSN_RO, "-c", "SELECT count(*)::bigint FROM public.statements;"],
    env=env_ro, capture_output=True, text=True, timeout=30,
)
sql_count = psql.stdout.strip()
stmt_count = int(sql_count) if psql.returncode == 0 and sql_count.isascii() and sql_count.isdecimal() else 0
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
       "served_db_statements_count", f"count={stmt_count} rc={psql.returncode} manifest={manifest_cnt!r}{manifest_error}")

# 4. Official density CLI (all 13 rows) + before/after '/' reading
spec = importlib.util.spec_from_file_location("density_budget", os.path.join(ROOT, "toolkit", "scripts", "density_budget.py"))
db = importlib.util.module_from_spec(spec)
spec.loader.exec_module(db)

before_reading = db.measure_html(fetch(BASELINE_BASE, "/")[1])["reading"]
cli_cwd = tempfile.mkdtemp(prefix="density-cli-cwd-", dir="/tmp")
try:
    cli = subprocess.run(
        [sys.executable, os.path.join(ROOT, "toolkit", "scripts", "density_budget.py"),
         "--base", BASE, "--budget", os.path.join(ROOT, "toolkit", "density-budget.json"), "--json"],
        cwd=cli_cwd, env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1"),
        capture_output=True, text=True, timeout=180,
    )
finally:
    import shutil
    shutil.rmtree(cli_cwd, ignore_errors=True)

if cli.returncode in (0, 1):
    dres = json.loads(cli.stdout)
    rows = dres.get("rows", [])
    home_row = next((r for r in rows if r["route"] == "/"), None)
    after_reading = home_row["reading"] if home_row else -1
    report(len(rows) == 13 and dres.get("breaches") == [] and dres.get("ok") is True and cli.returncode == 0,
           "density_budget_cli_13_rows", f"rows={len(rows)} breaches={dres.get('breaches')}")
    report(home_row is not None and 0 <= after_reading <= 235 and after_reading <= home_row.get("max_reading", 235),
           "home_reading_within_budget", f"before={before_reading} after={after_reading} max_reading={home_row.get('max_reading') if home_row else None}")
    print(f"INFO density_home_reading before={before_reading} after={after_reading} delta={after_reading - before_reading}", flush=True)
else:
    report(False, "density_budget_cli_13_rows", f"cli rc={cli.returncode} stderr={cli.stderr[:200]}")
    report(False, "home_reading_within_budget", f"before={before_reading} after=unavailable")

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
PY_RC=$?

P_COUNT=0
F_COUNT=1
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
elif [[ "$PY_RC" -ne 0 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi

if [[ -z "$EXTERNAL_BASE" ]]; then
  stop_server
  if port_free "$PORT"; then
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
