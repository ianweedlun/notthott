#!/usr/bin/env bash
# Reproducible check for RELEASE-PIN-PREFLIGHT §11 (boot pin preflight,
# --pin-check={flag,strict}, manifest flag, index banner).
#
# Starts local servers against the real private release index and against
# temp-patched copies (mismatch + incomplete). The real index is NEVER
# edited: only copies under $TMPDIR_WORK are modified and deleted on exit.
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
VENV_PY="${NOTTHOTT_PY:-$REPO_ROOT/toolkit/.venv/bin/python}"
if [[ ! -x "$VENV_PY" && -x /home/ian/projects/notthott/toolkit/.venv/bin/python ]]; then
  VENV_PY=/home/ian/projects/notthott/toolkit/.venv/bin/python
fi

CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
WORLD_DB="${WORLD_DB:-/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite}"
EGLINK_DB="${EGLINK_DB:-/home/ian/notthott-data/world-eglink-36695d33.sqlite}"
ANNOT_DB="${ANNOT_DB:-/home/ian/notthott-data/annot-cjber-2026-12-22.sqlite}"
DIFF_DB="${DIFF_DB:-/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite}"
RELEASE_INDEX="${RELEASE_INDEX:-/home/ian/notthott-data/release-index-2026-12-23.json}"

TMPDIR_WORK="$(mktemp -d /tmp/verify-pin-preflight.XXXXXX)"
PIDS=()

cleanup() {
  for pid in "${PIDS[@]:-}"; do
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  done
  rm -rf "$TMPDIR_WORK"
}
trap cleanup EXIT

pick_port() {
  "$VENV_PY" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()'
}

wait_ready() {
  local port="$1"
  for _ in $(seq 1 80); do
    if curl -sf "http://127.0.0.1:${port}/api/v1/manifest" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.25
  done
  echo "Server on port $port failed to become ready" >&2
  return 1
}

start_server() {  # start_server <release-index> <pin-check-policy> <stderr-file>
  local index="$1" policy="$2" errfile="$3" port
  port="$(pick_port)"
  PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
    --db "$CLIENT_DB" --world-db "$WORLD_DB" --oracle "$ORACLE_DB" \
    --eglink-db "$EGLINK_DB" --annot-db "$ANNOT_DB" \
    --diff-db "$DIFF_DB" --diff-policy live_vs_era \
    --release-index "$index" --pin-check "$policy" \
    --host 127.0.0.1 --port "$port" \
    --rate-limits '{"default":10000,"search":10000,"ask":10000}' \
    --audit "$TMPDIR_WORK/audit-${port}.jsonl" \
    --log "$TMPDIR_WORK/access-${port}.log" \
    >"$TMPDIR_WORK/stdout-${port}.txt" 2>"$errfile" &
  PIDS+=("$!")
  wait_ready "$port"
  echo "$port"
}

REAL_SHA_BEFORE="$(sha256sum "$RELEASE_INDEX" | awk '{print $1}')"

CUR_RID="$("$VENV_PY" - "$RELEASE_INDEX" <<'PY'
import json, sys
doc = json.load(open(sys.argv[1], encoding="utf-8"))
print(doc["releases"][-1]["id"])
PY
)"
echo "release_index=${RELEASE_INDEX} current=${CUR_RID} sha256=${REAL_SHA_BEFORE}"

# ---------------------------------------------------------------------------
echo "=== 1. Real index (all-match) ==="
REAL_ERR="$TMPDIR_WORK/boot-real.err"
REAL_PORT="$(start_server "$RELEASE_INDEX" flag "$REAL_ERR")"
sleep 0.2
REAL_LINE="$(cat "$REAL_ERR")"
echo "boot_line: ${REAL_LINE}"
EXPECTED_REAL="notthott: pins vs served ${CUR_RID}: 7 of 7 match."
if [[ "$REAL_LINE" != "$EXPECTED_REAL" ]]; then
  echo "FAIL: expected boot line: ${EXPECTED_REAL}" >&2
  exit 1
fi
"$VENV_PY" - "$REAL_PORT" "$CUR_RID" <<'PY'
import json, sys, urllib.request
port, rid = int(sys.argv[1]), sys.argv[2]
with urllib.request.urlopen(f"http://127.0.0.1:{port}/api/v1/manifest", timeout=10) as r:
    man = json.loads(r.read().decode())
rel = man["release"]
print(f"manifest: matches_served={json.dumps(rel['matches_served'])} mismatched={json.dumps(rel['mismatched'])}")
assert rel["matches_served"] is True, rel
assert rel["mismatched"] == [], rel
with urllib.request.urlopen(f"http://127.0.0.1:{port}/api/v1/data-releases/{rid}", timeout=10) as r:
    api = json.loads(r.read().decode())
sc = api["served_check"]
print(f"detail served_check: ok={sc['ok']} matched={sc['matched']} total={sc['total']}")
assert sc["ok"] is True and sc["matched"] == 7 and sc["total"] == 7, sc
with urllib.request.urlopen(f"http://127.0.0.1:{port}/data-releases", timeout=10) as r:
    idx = r.read().decode()
assert "Release pins do not match served data" not in idx
assert "could not be verified" not in idx
print("index_banner: none (all-match)")
PY

# ---------------------------------------------------------------------------
echo "=== 2. Temp-patched mismatch index (flag mode) ==="
MISMATCH_INDEX="$TMPDIR_WORK/release-index-mismatch.json"
"$VENV_PY" - "$RELEASE_INDEX" "$MISMATCH_INDEX" <<'PY'
import copy, json, sys
src, dst = sys.argv[1], sys.argv[2]
doc = json.load(open(src, encoding="utf-8"))
rels = doc["releases"]
assert len(rels) >= 2, "expected at least two releases in the real index"
old_oracle = next(l for l in rels[0]["layers"] if l["layer"] == "oracle")
cur = rels[-1]
for i, layer in enumerate(cur["layers"]):
    if layer["layer"] == "oracle":
        cur["layers"][i] = copy.deepcopy(old_oracle)
        break
else:
    raise SystemExit("current release has no oracle layer")
with open(dst, "w", encoding="utf-8") as fh:
    json.dump(doc, fh, indent=2)
print(f"patched_oracle={old_oracle['artifact']} sha256={old_oracle['sha256'][:12]}… (temp copy only)")
PY
MIS_ERR="$TMPDIR_WORK/boot-mismatch.err"
MIS_PORT="$(start_server "$MISMATCH_INDEX" flag "$MIS_ERR")"
sleep 0.2
MIS_LINE="$(cat "$MIS_ERR")"
echo "boot_sentence: ${MIS_LINE}"
EXPECTED_MIS="notthott: pins vs served ${CUR_RID}: 6 of 7 match — oracle: release pins oracle-v1-2026-12-23.sqlite; this server serves oracle-v1.3-2026-12-23.sqlite."
if [[ "$MIS_LINE" != "$EXPECTED_MIS" ]]; then
  echo "FAIL: expected mismatch sentence: ${EXPECTED_MIS}" >&2
  exit 1
fi
"$VENV_PY" - "$MIS_PORT" "$CUR_RID" <<'PY'
import json, re, sys, urllib.request
port, rid = int(sys.argv[1]), sys.argv[2]
with urllib.request.urlopen(f"http://127.0.0.1:{port}/api/v1/manifest", timeout=10) as r:
    rel = json.loads(r.read().decode())["release"]
print(f"manifest: matches_served={json.dumps(rel['matches_served'])} mismatched={json.dumps(rel['mismatched'])}")
assert rel["matches_served"] is False, rel
assert rel["mismatched"] == ["oracle"], rel
with urllib.request.urlopen(f"http://127.0.0.1:{port}/data-releases", timeout=10) as r:
    html = r.read().decode()
m = re.search(r'<p class="annot-line">.*?</p>', html, re.S)
assert m, "index banner missing"
print("index_banner:", m.group(0))
assert '<span class="badge bad">Release pins do not match served data</span>' in html
assert "oracle: release pins oracle-v1-2026-12-23.sqlite; this server serves oracle-v1.3-2026-12-23.sqlite." in html
PY

# ---------------------------------------------------------------------------
echo "=== 3. Strict mode on the mismatch index (must exit 2 before bind) ==="
STRICT_PORT="$(pick_port)"
STRICT_ERR="$TMPDIR_WORK/boot-strict.err"
set +e
PYTHONPATH="$REPO_ROOT/toolkit" timeout 30 "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" --world-db "$WORLD_DB" --oracle "$ORACLE_DB" \
  --eglink-db "$EGLINK_DB" --annot-db "$ANNOT_DB" \
  --diff-db "$DIFF_DB" --diff-policy live_vs_era \
  --release-index "$MISMATCH_INDEX" --pin-check strict \
  --host 127.0.0.1 --port "$STRICT_PORT" \
  --rate-limits '{"default":10000,"search":10000,"ask":10000}' \
  --audit "$TMPDIR_WORK/strict-audit.jsonl" \
  --log "$TMPDIR_WORK/strict-access.log" \
  >"$TMPDIR_WORK/boot-strict.out" 2>"$STRICT_ERR"
STRICT_RC=$?
set -e
STRICT_LINE="$(cat "$STRICT_ERR")"
echo "strict_boot_sentence: ${STRICT_LINE}"
echo "strict exit code: ${STRICT_RC}"
if [[ "$STRICT_RC" != "2" ]]; then
  echo "FAIL: expected strict exit code 2, got ${STRICT_RC}" >&2
  exit 1
fi
if [[ "$STRICT_LINE" != "$EXPECTED_MIS" ]]; then
  echo "FAIL: strict stderr differs from mismatch sentence" >&2
  exit 1
fi
"$VENV_PY" - "$STRICT_PORT" <<'PY'
import socket, sys
port = int(sys.argv[1])
s = socket.socket(); s.settimeout(1.0)
rc = s.connect_ex(("127.0.0.1", port))
s.close()
assert rc != 0, f"port {port} accepted a connection: strict mode bound a socket"
print(f"port_probe: 127.0.0.1:{port} refuses connections (no bind)")
PY
if [[ -e "$TMPDIR_WORK/strict-audit.jsonl" || -e "$TMPDIR_WORK/strict-access.log" ]]; then
  echo "FAIL: strict mode wrote audit/access files" >&2
  exit 1
fi
echo "strict_files: no audit/state files written"

# ---------------------------------------------------------------------------
echo "=== 4. Temp-patched incomplete index (flag + strict both serve) ==="
INCOMPLETE_INDEX="$TMPDIR_WORK/release-index-incomplete.json"
"$VENV_PY" - "$MISMATCH_INDEX" "$INCOMPLETE_INDEX" <<'PY'
import json, sys
src, dst = sys.argv[1], sys.argv[2]
doc = json.load(open(src, encoding="utf-8"))
cur = doc["releases"][-1]
for layer in cur["layers"]:
    if layer["layer"] == "oracle":
        layer.pop("sha256", None)
        break
with open(dst, "w", encoding="utf-8") as fh:
    json.dump(doc, fh, indent=2)
print("dropped sha256 from current oracle layer (temp copy only)")
PY
INC_ERR="$TMPDIR_WORK/boot-incomplete.err"
INC_PORT="$(start_server "$INCOMPLETE_INDEX" flag "$INC_ERR")"
sleep 0.2
INC_LINE="$(cat "$INC_ERR")"
echo "boot_line: ${INC_LINE}"
EXPECTED_INC="notthott: pins vs served ${CUR_RID}: 6 of 7 match; 1 could not be verified (oracle)."
if [[ "$INC_LINE" != "$EXPECTED_INC" ]]; then
  echo "FAIL: expected incomplete boot line: ${EXPECTED_INC}" >&2
  exit 1
fi
"$VENV_PY" - "$INC_PORT" <<'PY'
import json, re, sys, urllib.request
port = int(sys.argv[1])
with urllib.request.urlopen(f"http://127.0.0.1:{port}/api/v1/manifest", timeout=10) as r:
    rel = json.loads(r.read().decode())["release"]
print(f"manifest: matches_served={json.dumps(rel['matches_served'])} mismatched={json.dumps(rel['mismatched'])}")
assert rel["matches_served"] is False and rel["mismatched"] == [], rel
with urllib.request.urlopen(f"http://127.0.0.1:{port}/data-releases", timeout=10) as r:
    html = r.read().decode()
print("index_banner:", re.search(r'<p class="annot-line">.*?</p>', html, re.S).group(0))
assert "Pins vs served: 6 of 7 match; 1 could not be verified (oracle)." in html
assert "Release pins do not match served data" not in html
PY
STRICT_INC_ERR="$TMPDIR_WORK/boot-incomplete-strict.err"
STRICT_INC_PORT="$(start_server "$INCOMPLETE_INDEX" strict "$STRICT_INC_ERR")"
echo "incomplete_strict: serves (port ${STRICT_INC_PORT}, boot line $(cat "$STRICT_INC_ERR"))"

# ---------------------------------------------------------------------------
REAL_SHA_AFTER="$(sha256sum "$RELEASE_INDEX" | awk '{print $1}')"
if [[ "$REAL_SHA_AFTER" != "$REAL_SHA_BEFORE" ]]; then
  echo "FAIL: real release index changed during the verification" >&2
  exit 1
fi
echo "=== 5. Real index untouched ==="
echo "real_index_sha256_before=${REAL_SHA_BEFORE}"
echo "real_index_sha256_after=${REAL_SHA_AFTER}"
echo "ALL CHECKS PASSED"
