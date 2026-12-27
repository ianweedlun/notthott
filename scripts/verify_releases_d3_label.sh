#!/usr/bin/env bash
# verify_releases_d3_label.sh — Verify /data-releases/cookbook D3 baseline label & head/README.md 21 kinds count.
#
# Env:
#   PORT          loopback preview port (default 18803; any free loopback port in
#                 1024..65535 except 8123; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no local README/SQL/doc-lint checks). Intended for pre-fix sabotage runs
#                 against production :8123 (GET only; production is never restarted or written).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18803}"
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

TMP_WORK="$(mktemp -d /tmp/verify-releases-d3-label.XXXXXX)"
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
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/data-releases/cookbook" 2>/dev/null || true)"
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

DOC_LINT_RC=0
if [[ -z "$EXTERNAL_BASE" ]]; then
  if ! (cd "$ROOT/toolkit" && PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v); then
    DOC_LINT_RC=1
  fi
fi

python3 - "$BASE_URL" "$DSN_RO" "$ROOT" "$EXTERNAL_BASE" "$DOC_LINT_RC" "$TMP_WORK/result.json" <<'PY'
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
ROOT = sys.argv[3]
EXTERNAL_BASE = sys.argv[4]
DOC_LINT_RC = int(sys.argv[5])
RESULT_FILE = sys.argv[6]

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


def http_get(url):
    req = urllib.request.Request(url, method="GET")
    with urllib.request.urlopen(req, timeout=15) as resp:
        return resp.status, resp.read().decode("utf-8", errors="replace")


# 1. GET /data-releases/cookbook
try:
    status_cb, html_cb = http_get(f"{BASE}/data-releases/cookbook")
except Exception as exc:
    status_cb, html_cb = 0, ""
    report(False, "cookbook_http_200", f"err={exc}")
else:
    report(status_cb == 200, "cookbook_http_200", f"status={status_cb}")

new_label = "Recorded baseline reprohash (D3 baseline):"
old_label = "D2 ask-engine rebuild"
new_count = html_cb.count(new_label)
old_count = html_cb.count(old_label)
report(new_count == 1, "cookbook_d3_label_present_once", f"count={new_count}")
report(old_count == 0, "cookbook_old_d2_label_absent", f"count={old_count}")

regex_baseline = r"Recorded baseline reprohash[^<]*</span>\s*<code[^>]*>([0-9a-f]{64})</code>"
m_cb = re.search(regex_baseline, html_cb)
h_cand = m_cb.group(1) if m_cb else ""
report(bool(m_cb) and len(h_cand) == 64, "cookbook_baseline_hash_captured", f"hash={h_cand}")

# Compare extracted hash to live prod http://127.0.0.1:8123/data-releases/cookbook when BASE != prod
prod_url = "http://127.0.0.1:8123"
if BASE != prod_url:
    try:
        st_p, html_p = http_get(f"{prod_url}/data-releases/cookbook")
        m_p = re.search(regex_baseline, html_p)
        h_prod = m_p.group(1) if m_p else ""
        report(
            st_p == 200 and bool(h_prod) and h_cand == h_prod,
            "cookbook_hash_matches_prod",
            f"cand={h_cand} prod={h_prod}",
        )
    except Exception as exc:
        report(False, "cookbook_hash_matches_prod", f"err={exc}")
else:
    want_hash = "f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10"
    report(h_cand == want_hash, "cookbook_hash_matches_canonical", f"cand={h_cand}")

# 2. GET /data-releases and verify 3 existing verify scripts' regexes still match
try:
    status_rel, _ = http_get(f"{BASE}/data-releases")
except Exception as exc:
    status_rel = 0
    report(False, "data_releases_http_200", f"err={exc}")
else:
    report(status_rel == 200, "data_releases_http_200", f"status={status_rel}")

# Verify regex compatibility for verify_d1_provenance_jsonb.sh:77, verify_d2_ask_pg.sh:188, verify_d3_ask_views.sh:203
compat_regexes = [
    ("verify_d1_provenance_jsonb.sh:77", r"Recorded baseline reprohash[^<]*</span>\s*<code[^>]*>([0-9a-f]{64})</code>"),
    ("verify_d2_ask_pg.sh:188", r"Recorded baseline reprohash[^<]*</span>\s*<code[^>]*>([0-9a-f]{64})</code>"),
    ("verify_d3_ask_views.sh:203", r"Recorded baseline reprohash[^<]*</span>\s*<code[^>]*>([0-9a-f]{64})</code>"),
]
for src_name, pat in compat_regexes:
    m_compat = re.search(pat, html_cb)
    ok_compat = bool(m_compat) and len(m_compat.group(1)) == 64
    report(ok_compat, f"regex_compat_{src_name}", f"hash={m_compat.group(1) if m_compat else ''}")

# 3. Self-start mode only: local README + SQL + doc_lint
if EXTERNAL_BASE:
    print("SKIP README local check in EXTERNAL_BASE")
else:
    readme_path = os.path.join(ROOT, "head", "README.md")
    with open(readme_path, "r", encoding="utf-8") as f:
        readme_lines = f.read().splitlines()

    # Cross-consistency oracle between README Expected reprohash and page label
    d3_readme_ok = any(
        "D3 ask typed-view" in line and h_cand and h_cand in line
        for line in readme_lines
    )
    report(d3_readme_ok, "readme_d3_reprohash_matches_page", f"hash={h_cand}")

    header_idx = None
    for idx, line in enumerate(readme_lines):
        if "Expected counts (canonical Go cookbook," in line:
            header_idx = idx
            break

    if header_idx is None:
        report(False, "readme_expected_counts_header_found", "missing header line")
        report(False, "readme_21_kinds_header", "missing header line")
        report(False, "readme_kinds_list_21_distinct", "missing header line")
        report(False, "sql_distinct_kinds_matches_readme", "missing header line")
    else:
        hdr_line = readme_lines[header_idx]
        m_hdr = re.search(r"(\d+)\s+kinds", hdr_line)
        hdr_num = int(m_hdr.group(1)) if m_hdr else -1
        report(
            "21 kinds" in hdr_line and "20 kinds" not in hdr_line and hdr_num == 21,
            "readme_21_kinds_header",
            f"line={hdr_line}",
        )

        entities_line = readme_lines[header_idx + 1] if header_idx + 1 < len(readme_lines) else ""
        m_paren = re.search(r"\(([^)]+)\)", entities_line)
        paren_body = m_paren.group(1) if m_paren else ""
        listed_kinds = re.findall(r"`([a-z_]+)`", paren_body)
        distinct_kinds = set(listed_kinds)
        report(
            len(listed_kinds) == 21 and len(distinct_kinds) == 21,
            "readme_kinds_list_21_distinct",
            f"count={len(listed_kinds)} distinct={len(distinct_kinds)}",
        )

        # Dynamic SQL check
        try:
            env = dict(os.environ)
            env["PGOPTIONS"] = "-c default_transaction_read_only=on"
            out = subprocess.check_output(
                ["psql", "-X", "-A", "-t", DSN, "-c", "SELECT count(DISTINCT kind) FROM public.entities;"],
                env=env,
                text=True,
            )
            sql_count = int(out.strip())
            report(
                sql_count == 21 and sql_count == len(distinct_kinds) == hdr_num,
                "sql_distinct_kinds_matches_readme",
                f"sql={sql_count} readme_list={len(distinct_kinds)} header={hdr_num}",
            )
        except Exception as exc:
            report(False, "sql_distinct_kinds_matches_readme", f"err={exc}")

    report(DOC_LINT_RC == 0, "toolkit_test_doc_lint", f"rc={DOC_LINT_RC}")

with open(RESULT_FILE, "w", encoding="utf-8") as f:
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
