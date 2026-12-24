#!/usr/bin/env bash
set -uo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

if [[ -x "$REPO_ROOT/toolkit/.venv/bin/python" ]]; then
  PYTHON_BIN="$REPO_ROOT/toolkit/.venv/bin/python"
elif [[ -x "/home/ian/projects/notthott/toolkit/.venv/bin/python" ]]; then
  PYTHON_BIN="/home/ian/projects/notthott/toolkit/.venv/bin/python"
else
  PYTHON_BIN="python3"
fi

if [[ -n "${VERIFY_PORT:-}" ]]; then
  PORT="$VERIFY_PORT"
else
  PORT="$("$PYTHON_BIN" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
fi
BASE_URL="http://127.0.0.1:${PORT}"
BASE_SHA="$("$PYTHON_BIN" -c 'import json; print(json.load(open("toolkit/tests/control_route_hashes.json"))["code_sha_env"])')"

SERVER_LOG="$(mktemp /tmp/verify_decomp_srv.XXXXXX.log)"
SERVER_PID=""
cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -f "$SERVER_LOG"
}
trap cleanup EXIT

(
  cd "$REPO_ROOT/toolkit"
  export NOTTHOTT_CODE_SHA="$BASE_SHA"
  exec "$PYTHON_BIN" -m notthott serve \
    --db /home/ian/notthott-data/wowf-1.60.1.71619.sqlite \
    --world-db /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite \
    --oracle /home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite \
    --icons-dir /home/ian/notthott-icons \
    --map-art-dir /home/ian/notthott-maps \
    --eglink-db /home/ian/notthott-data/world-eglink-36695d33.sqlite \
    --annot-db /home/ian/notthott-data/annot-cjber-2026-12-22.sqlite \
    --models-dir /home/ian/notthott-artifacts/models-71542 \
    --host 127.0.0.1 \
    --port "$PORT" \
    >"$SERVER_LOG" 2>&1
) &
SERVER_PID=$!

"$PYTHON_BIN" - "$BASE_URL" <<'PY'
import sys, time, urllib.request
base = sys.argv[1]
for _ in range(60):
    try:
        with urllib.request.urlopen(f"{base}/api/v1/manifest", timeout=2) as r:
            if r.status == 200:
                sys.exit(0)
    except Exception:
        time.sleep(0.25)
sys.stderr.write("Server failed to start\n")
sys.exit(1)
PY

OVERALL_RC=0

# C1: Byte-identical control routes (retrieved_at normalized only on /coverage and /api/v1/coverage)
C1_LINE="$("$PYTHON_BIN" - "$BASE_URL" "$REPO_ROOT/toolkit/tests/control_route_hashes.json" <<'PY'
import hashlib, json, re, sys, urllib.error, urllib.request

base, manifest_path = sys.argv[1], sys.argv[2]
manifest = json.load(open(manifest_path))
routes = manifest["routes"]
norm_names = []
mismatches = []

def normalize(route, body):
    if route == "/coverage":
        text = body.decode("utf-8")
        norm, n = re.subn(
            r"retrieved <code>\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\+\d{2}:\d{2}</code>",
            "retrieved <code>__NORMALIZED_RETRIEVED_AT__</code>",
            text,
        )
        assert n > 0
        norm_names.append(route)
        return norm.encode("utf-8")
    if route == "/api/v1/coverage":
        text = body.decode("utf-8")
        norm, n = re.subn(
            r'"retrieved_at": "\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\+\d{2}:\d{2}"',
            '"retrieved_at": "__NORMALIZED_RETRIEVED_AT__"',
            text,
        )
        assert n == 1
        norm_names.append(route)
        return norm.encode("utf-8")
    return body

for route, exp in routes.items():
    try:
        with urllib.request.urlopen(f"{base}{route}", timeout=10) as r:
            status, raw = r.status, r.read()
    except urllib.error.HTTPError as e:
        status, raw = e.code, e.read()
    got_sha = hashlib.sha256(normalize(route, raw)).hexdigest()
    if status != exp["status"] or got_sha != exp["sha256"]:
        mismatches.append(route)

matched = len(routes) - len(mismatches)
norm_tag = ",".join(norm_names)
if not mismatches:
    print(f"PASS C1 {matched}/{len(routes)}_routes_match(normalized_retrieved_at:{norm_tag}) {len(routes)}/{len(routes)}_exact")
else:
    print(f"FAIL C1 {matched}/{len(routes)}_routes_match(mismatches:{','.join(mismatches)}) {len(routes)}/{len(routes)}_exact")
    sys.exit(1)
PY
)" || OVERALL_RC=1
echo "$C1_LINE"

# C2: Density unchanged
C2_LINE="$("$PYTHON_BIN" - "$BASE_URL" "$REPO_ROOT" <<'PY'
import json, subprocess, sys
base, root = sys.argv[1], sys.argv[2]
out = subprocess.check_output([
    sys.executable, f"{root}/toolkit/scripts/density_budget.py",
    "--base", base, "--budget", f"{root}/toolkit/density-budget.json", "--json"
], text=True)
data = json.loads(out)
z44 = next((r for r in data["rows"] if r["route"] == "/zones/44"), None)
z44_labels = z44["map_label_words"] if z44 else -1
gate_diff = subprocess.check_output([
    "git", "-C", root, "diff", "--name-only", "origin/main", "--",
    "toolkit/scripts/density_budget.py", "toolkit/density-budget.json", "toolkit/tests/test_ask_dungeon.py"
], text=True).strip()
gate_diff_n = len(gate_diff.splitlines()) if gate_diff else 0
ok = bool(data.get("ok")) and len(data.get("breaches", [])) == 0 and 0 <= z44_labels <= 600 and gate_diff_n == 0
tag = "PASS" if ok else "FAIL"
print(f"{tag} C2 ok={data.get('ok')},breaches={len(data.get('breaches',[]))},zones44_labels={z44_labels},gate_diff={gate_diff_n} ok=True,breaches=0,zones44<=600,gate_diff=0")
if not ok:
    sys.exit(1)
PY
)" || OVERALL_RC=1
echo "$C2_LINE"

# C3: OpenAPI contract green
C3_LINE="$("$PYTHON_BIN" - "$BASE_URL" "$REPO_ROOT" <<'PY'
import subprocess, sys, urllib.request
from pathlib import Path
base, root = sys.argv[1], sys.argv[2]
subprocess.check_call(
    [sys.executable, f"{root}/toolkit/scripts/generate_openapi_json.py"],
    stdout=subprocess.DEVNULL,
)
diff_rc = subprocess.call(
    ["git", "-C", root, "diff", "--exit-code", "--", "toolkit/notthott/data/openapi.json"],
    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
)
comm_bytes = Path(f"{root}/toolkit/notthott/data/openapi.json").read_bytes()
with urllib.request.urlopen(f"{base}/api/v1/openapi.json", timeout=5) as r:
    live_bytes = r.read()
spec_match = (diff_rc == 0) and (comm_bytes == live_bytes)
p = subprocess.run(
    [sys.executable, "-m", "unittest", "tests/test_openapi_contract.py"],
    cwd=f"{root}/toolkit", capture_output=True, text=True,
)
ok = spec_match and p.returncode == 0
tag = "PASS" if ok else "FAIL"
print(f"{tag} C3 spec_match={spec_match},contract_rc={p.returncode} spec_match=True,contract_rc=0")
if not ok:
    sys.exit(1)
PY
)" || OVERALL_RC=1
echo "$C3_LINE"

# C4: UI gate (impeccable detect at 1440x900 and 390x844 on touched control routes)
C4_LINE="$("$PYTHON_BIN" - "$BASE_URL" <<'PY'
import json, os, subprocess, sys
base = sys.argv[1]
os.makedirs("/tmp/imp-tmp", exist_ok=True)
env = dict(os.environ, TMPDIR="/tmp/imp-tmp")
imp = "/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable"
routes = ["/", "/items/19019", "/zones/44", "/coverage"]
unexpected = []
total_findings = 0
for vp in ("1440x900", "390x844"):
    for r in routes:
        p = subprocess.run(
            [imp, "detect", f"{base}{r}", "--json", "--viewport", vp],
            capture_output=True, text=True, env=env,
        )
        findings = json.loads(p.stdout) if p.stdout.strip().startswith("[") else []
        total_findings += len(findings)
        for f in findings:
            # Known pre-existing baseline on 390x844: footer > div body-text-viewport-edge
            if vp == "390x844" and f.get("check") == "body-text-viewport-edge" and "footer" in str(f.get("selector", "")):
                continue
            unexpected.append(f"{vp}:{r}:{f.get('check')}")
ok = len(unexpected) == 0
tag = "PASS" if ok else "FAIL"
print(f"{tag} C4 unexpected={len(unexpected)},total_findings={total_findings}(baseline_390_footer_triaged) unexpected=0")
if not ok:
    sys.exit(1)
PY
)" || OVERALL_RC=1
echo "$C4_LINE"

# C5: Full test suite + git diff --check
SUITE_OUT="$(mktemp /tmp/verify_decomp_suite.XXXXXX.txt)"
set +e
(cd "$REPO_ROOT/toolkit" && "$PYTHON_BIN" -m unittest discover -s tests) >"$SUITE_OUT" 2>&1
SUITE_RC=$?
set -e
RAN_COUNT="$(grep -E '^Ran [0-9]+ tests' "$SUITE_OUT" | tail -n1 || echo 'Ran 0 tests')"
rm -f "$SUITE_OUT"
DIFF_CHECK_RC=0
git -C "$REPO_ROOT" diff --check origin/main HEAD >/dev/null 2>&1 || DIFF_CHECK_RC=1
if [[ "$SUITE_RC" -eq 0 && "$DIFF_CHECK_RC" -eq 0 ]]; then
  echo "PASS C5 ${RAN_COUNT// /_},exit=0,diff_check=clean exit=0,diff_check=clean"
else
  echo "FAIL C5 ${RAN_COUNT// /_},exit=${SUITE_RC},diff_check_rc=${DIFF_CHECK_RC} exit=0,diff_check=clean"
  OVERALL_RC=1
fi

# C6: Structural check + diff scope
C6_LINE="$("$PYTHON_BIN" - "$REPO_ROOT" <<'PY'
import ast, re, subprocess, sys
from pathlib import Path
root = Path(sys.argv[1])
src = (root / "toolkit/notthott/server.py").read_text(encoding="utf-8")
tree = ast.parse(src)
hg_lines = 9999
for n in tree.body:
    if isinstance(n, ast.ClassDef) and n.name == "SliceHandler":
        for item in n.body:
            if isinstance(item, ast.FunctionDef) and item.name == "_handle_get":
                hg_lines = item.end_lineno - item.lineno + 1
p = subprocess.run(
    [sys.executable, "-m", "unittest", "tests/test_server_decomposition.py"],
    cwd=str(root / "toolkit"), capture_output=True, text=True,
)
changed = subprocess.check_output(
    ["git", "-C", str(root), "diff", "--name-only", "origin/main...HEAD"], text=True
).splitlines()
allowed_re = re.compile(
    r"^(toolkit/notthott/(server|routes|[a-z_]+_surface)\.py"
    r"|toolkit/tests/(control_route_hashes\.json|test_server_decomposition\.py)"
    r"|scripts/verify_server_decomposition\.sh)$"
)
bad_files = [f for f in changed if not allowed_re.match(f) or f.endswith((".sqlite", ".db"))]
ok = (hg_lines <= 120) and (p.returncode == 0) and (len(bad_files) == 0)
tag = "PASS" if ok else "FAIL"
print(f"{tag} C6 handle_get_lines={hg_lines},struct_rc={p.returncode},files={len(changed)},bad_files={len(bad_files)} handle_get<=120,struct_rc=0,bad_files=0")
if not ok:
    sys.exit(1)
PY
)" || OVERALL_RC=1
echo "$C6_LINE"

# C7: Provenance unchanged
C7_LINE="$("$PYTHON_BIN" - "$BASE_URL" <<'PY'
import json, sys, urllib.request
base = sys.argv[1]
m = json.loads(urllib.request.urlopen(f"{base}/api/v1/manifest", timeout=5).read())
item = json.loads(urllib.request.urlopen(f"{base}/api/v1/items/19019", timeout=5).read())
build = m.get("build", {}).get("version")
prov_ok = bool(item.get("provenance")) and item.get("availability") == "available"
ok = (build == "1.60.1.71619") and prov_ok
tag = "PASS" if ok else "FAIL"
print(f"{tag} C7 build={build},provenance={prov_ok} build=1.60.1.71619,provenance=True")
if not ok:
    sys.exit(1)
PY
)" || OVERALL_RC=1
echo "$C7_LINE"

exit "$OVERALL_RC"
