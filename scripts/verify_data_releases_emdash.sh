#!/usr/bin/env bash
# verify_data_releases_emdash.sh — Verify /data-releases bare em-dash fix (t_1b6ec848).
#
# Prints one PASS|FAIL line per criterion:
#   C1: tests/test_data_releases.py passes
#   C2: /data-releases, /data-releases/v2026.12.1, /data-releases/v2026.12.2
#       over HTTP have 0 bare em-dash data cells and render amber "not recorded"
#       for unrecorded Commit / release rows (3 per detail page)
#   C3: density_budget.py exits 0 against the temporary server and measure_html
#       succeeds on full response bodies of the touched routes
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
RELEASE_INDEX="${RELEASE_INDEX:-/home/ian/notthott-data/release-index-2026-12-23.json}"
VENV_PY="${VENV_PY:-/home/ian/projects/notthott/toolkit/.venv/bin/python}"
if [[ ! -x "$VENV_PY" ]]; then
  VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
fi

TMPDIR_WORK="$(mktemp -d /tmp/verify-data-releases-emdash.XXXXXX)"
SERVER_PID=""

cleanup() {
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMPDIR_WORK"
}
trap cleanup EXIT

OVERALL=0

# C1: Unit tests
if (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest tests/test_data_releases.py >"$TMPDIR_WORK/c1.log" 2>&1); then
  C1_COUNT="$(grep -E '^Ran [0-9]+ tests' "$TMPDIR_WORK/c1.log" | awk '{print $2}')"
  echo "PASS C1 tests_passed=${C1_COUNT}/${C1_COUNT} all_pass"
else
  echo "FAIL C1 test_data_releases_failed all_pass"
  cat "$TMPDIR_WORK/c1.log" >&2
  OVERALL=1
fi

# C2 & C3: Live HTTP check on temporary server
PORT="$("$VENV_PY" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
RATE_JSON='{"default":10000,"search":10000,"ask":10000}'
EXTRA_ARGS=()
[[ -f /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite ]] && EXTRA_ARGS+=(--world-db /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite)
[[ -f /home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite ]] && EXTRA_ARGS+=(--oracle /home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite)
[[ -f /home/ian/notthott-data/world-eglink-36695d33.sqlite ]] && EXTRA_ARGS+=(--eglink-db /home/ian/notthott-data/world-eglink-36695d33.sqlite)
[[ -f /home/ian/notthott-data/annot-cjber-2026-12-22.sqlite ]] && EXTRA_ARGS+=(--annot-db /home/ian/notthott-data/annot-cjber-2026-12-22.sqlite)
[[ -d /home/ian/notthott-artifacts/models-71542 ]] && EXTRA_ARGS+=(--models-dir /home/ian/notthott-artifacts/models-71542)
[[ -f /home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite ]] && EXTRA_ARGS+=(--diff-db /home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite --diff-policy live_vs_era)

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" \
  --release-index "$RELEASE_INDEX" \
  "${EXTRA_ARGS[@]}" \
  --host 127.0.0.1 --port "$PORT" \
  --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/audit.jsonl" \
  --log "$TMPDIR_WORK/access.log" >/dev/null 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 40); do
  if curl -fsS "http://127.0.0.1:${PORT}/api/v1/manifest" >/dev/null 2>&1; then
    break
  fi
  sleep 0.25
done

if ! curl -fsS "http://127.0.0.1:${PORT}/api/v1/manifest" >/dev/null 2>&1; then
  echo "FAIL C2 server_failed_to_start 0_emdash_cells"
  echo "FAIL C3 density_skipped exit_0"
  exit 1
fi

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" - "$PORT" <<'PY' || OVERALL=1
import re
import sys
import urllib.request

from scripts.density_budget import measure_html

port = sys.argv[1]
base = f"http://127.0.0.1:{port}"
NOT_REC_COMMIT = (
    '<div class="fl">Commit / release</div>'
    '<div class="fv"><span class="b warn">not recorded</span></div>'
)

routes = [
    "/data-releases",
    "/data-releases/v2026.12.1",
    "/data-releases/v2026.12.2",
]

emdash_cells = 0
counts = {}
density_summary = []
for route in routes:
    html = urllib.request.urlopen(base + route, timeout=15).read().decode("utf-8")
    # Check <td>...</td> and <div class="fv">...</div> for bare em-dash cells
    for m in re.finditer(r'(<td[^>]*>|<div class="fv">)(.*?)(</td>|</div>)', html, re.S):
        inner = re.sub(r"<[^>]+>", "", m.group(2)).strip()
        if inner == "\u2014":
            emdash_cells += 1
    counts[route] = html.count(NOT_REC_COMMIT)
    m = measure_html(html)
    density_summary.append(f"{route}={m['reading']}/{m['hidden_in_closed_details']}/{m['dom']}")

c2_ok = (
    emdash_cells == 0
    and counts["/data-releases/v2026.12.1"] == 3
    and counts["/data-releases/v2026.12.2"] == 3
)
print(
    f"{'PASS' if c2_ok else 'FAIL'} C2 "
    f"emdash_cells={emdash_cells},v2026.12.1_not_rec_commit={counts['/data-releases/v2026.12.1']},"
    f"v2026.12.2_not_rec_commit={counts['/data-releases/v2026.12.2']} "
    f"emdash=0,v1=3,v2=3"
)
print(f"INFO touched_route_density {';'.join(density_summary)}")
if not c2_ok:
    sys.exit(1)
PY

if PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" "$REPO_ROOT/toolkit/scripts/density_budget.py" \
  --base "http://127.0.0.1:${PORT}" \
  --budget "$REPO_ROOT/toolkit/density-budget.json" \
  --json >"$TMPDIR_WORK/density.json" 2>&1; then
  BREACHES="$("$VENV_PY" -c "import json,sys; print(len(json.load(open(sys.argv[1]))['breaches']))" "$TMPDIR_WORK/density.json")"
  echo "PASS C3 density_gate_exit=0,breaches=${BREACHES} exit=0,breaches=0"
else
  echo "FAIL C3 density_gate_failed exit=0,breaches=0"
  cat "$TMPDIR_WORK/density.json" >&2
  OVERALL=1
fi

exit "$OVERALL"
