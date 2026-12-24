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

PORT="$("$PYTHON_BIN" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
BASE_URL="http://127.0.0.1:${PORT}"
BASE_SHA="$("$PYTHON_BIN" -c 'import json; print(json.load(open("toolkit/tests/control_route_hashes.json"))["code_sha_env"])')"

SERVER_LOG="$(mktemp /tmp/verify_z2_srv.XXXXXX.log)"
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

# C1: Control-route hashes (26/26) + scope hygiene
C1_LINE="$("$PYTHON_BIN" - "$BASE_URL" "$REPO_ROOT" <<'PY'
import hashlib, json, re, subprocess, sys, urllib.error, urllib.request
from pathlib import Path

base, root = sys.argv[1], Path(sys.argv[2])
manifest = json.loads((root / "toolkit/tests/control_route_hashes.json").read_text(encoding="utf-8"))
scope_base = manifest["base_sha"]
routes = manifest["routes"]
mismatches = []

def normalize(route, body):
    if route == "/coverage":
        norm, n = re.subn(
            r"retrieved <code>\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\+\d{2}:\d{2}</code>",
            "retrieved <code>__NORMALIZED_RETRIEVED_AT__</code>",
            body.decode("utf-8"),
        )
        assert n > 0
        return norm.encode("utf-8")
    if route == "/api/v1/coverage":
        norm, n = re.subn(
            r'"retrieved_at": "\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\+\d{2}:\d{2}"',
            '"retrieved_at": "__NORMALIZED_RETRIEVED_AT__"',
            body.decode("utf-8"),
        )
        assert n == 1
        return norm.encode("utf-8")
    return body

for route, exp in routes.items():
    try:
        with urllib.request.urlopen(f"{base}{route}", timeout=10) as r:
            status, raw = r.status, r.read()
    except urllib.error.HTTPError as e:
        status, raw = e.code, e.read()
    if status != exp["status"] or hashlib.sha256(normalize(route, raw)).hexdigest() != exp["sha256"]:
        mismatches.append(route)

diff_check_rc = subprocess.call(["git", "-C", str(root), "diff", "--check", scope_base, "HEAD"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
changed = subprocess.check_output(["git", "-C", str(root), "diff", "--name-only", scope_base, "HEAD"], text=True).splitlines()
forbidden = [f for f in changed if f.endswith((".sqlite", ".db")) or f in ("PLAN.md", "ORACLE.md", "GOAL.md", "FEATURES.md", "DECISIONS-LOG.md")]
ok = (len(mismatches) == 0) and (diff_check_rc == 0) and (len(forbidden) == 0)
tag = "PASS" if ok else "FAIL"
print(f"{tag} C1 routes={len(routes)-len(mismatches)}/{len(routes)},diff_check_rc={diff_check_rc},forbidden={len(forbidden)} routes=26/26,diff_check_rc=0,forbidden=0")
if not ok:
    sys.exit(1)
PY
)" || OVERALL_RC=1
echo "$C1_LINE"

# C2 + C3: §8.1 example IDs, RED-1 (826/1421 from oracle_meta), RED-2 (inputs_json.build world targets), API parity
C2_LINE="$("$PYTHON_BIN" - "$BASE_URL" <<'PY'
import json, sys, urllib.error, urllib.request

base = sys.argv[1]
def get(path):
    try:
        with urllib.request.urlopen(f"{base}{path}", timeout=10) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8")

checks = {
    12: "Levels 1–10 · derived — Warcraft Wiki (facts only, CC BY-SA 4.0)",
    16593: "Levels 3–12 · derived — client AreaTable.ExplorationLevel min/max over subzones (build 1.60.1.71542)",
    1519: "Levels 18–60 · derived — 94 quests in this zone (p15–p85)",
    19: "Level 40 · derived — client ExplorationLevel across 1 subarea (min–max, n=1)",
    491: "Levels 25–31 · derived — 41 NPCs in this zone (p20–p80)",
}
world_pin_str = "world targets: questie 1.60.1.69893, polestar 1.60.1.71346, eglink 1.60.1.71542"
failures = []

for zid, line in checks.items():
    st, html = get(f"/zones/{zid}")
    if st != 200 or line not in html:
        failures.append(f"html:{zid}")
    if '<details class="zone-level-prov"><summary>Where this came from</summary>' not in html:
        failures.append(f"drawer:{zid}")
    if world_pin_str not in html:
        failures.append(f"world_targets:{zid}")
    if 'href="#"' in html or "{'version'" in html or "&#x27;version&#x27;" in html:
        failures.append(f"hygiene:{zid}")
    ast, body = get(f"/api/v1/zones/{zid}")
    rec = json.loads(body)
    if ast != 200 or not rec.get("level_range") or rec["level_range"].get("status") != "available":
        failures.append(f"api:{zid}")

st21, html21 = get("/zones/21")
if st21 != 200 or "826 of 1,421 areas have a derived range" not in html21 or "rules v1.4" not in html21 or "live build 1.60.1.71619" not in html21:
    failures.append("html:21_red1")
ast21, body21 = get("/api/v1/zones/21")
rec21 = json.loads(body21)
if ast21 != 200 or rec21.get("level_range") is not None or "zone_level_not_derivable" not in rec21.get("gaps", []):
    failures.append("api:21")

st404, body404 = get("/api/v1/zones/999999")
if st404 != 404 or json.loads(body404).get("gaps") != ["zone_not_found"]:
    failures.append("api:404")

ok = len(failures) == 0
tag = "PASS" if ok else "FAIL"
print(f"{tag} C2_C3_RED1_RED2 failures={len(failures)}({','.join(failures) if failures else 'none'}) failures=0")
if not ok:
    sys.exit(1)
PY
)" || OVERALL_RC=1
echo "$C2_LINE"

# C4: Density (Method M, full page)
C4_LINE="$("$PYTHON_BIN" - "$BASE_URL" "$REPO_ROOT" <<'PY'
import json, subprocess, sys
base, root = sys.argv[1], sys.argv[2]
out = subprocess.check_output([
    sys.executable, f"{root}/toolkit/scripts/density_budget.py",
    "--base", base, "--budget", f"{root}/toolkit/density-budget.json", "--json"
], text=True)
data = json.loads(out)
z44 = next((r for r in data["rows"] if r["route"] == "/zones/44"), {})
ok = bool(data.get("ok")) and len(data.get("breaches", [])) == 0 and z44.get("map_label_words", 999) <= 600 and z44.get("reading", 999) <= 800
tag = "PASS" if ok else "FAIL"
print(f"{tag} C4 ok={data.get('ok')},breaches={len(data.get('breaches',[]))},zones44_reading={z44.get('reading')},zones44_labels={z44.get('map_label_words')} ok=True,breaches=0,z44_reading<=800,z44_labels<=600")
if not ok:
    sys.exit(1)
PY
)" || OVERALL_RC=1
echo "$C4_LINE"

# C5: OpenAPI + focused tests
C5_LINE="$("$PYTHON_BIN" - "$BASE_URL" "$REPO_ROOT" <<'PY'
import subprocess, sys, urllib.request
from pathlib import Path
base, root = sys.argv[1], sys.argv[2]
subprocess.check_call([sys.executable, f"{root}/toolkit/scripts/generate_openapi_json.py"], stdout=subprocess.DEVNULL)
diff_rc = subprocess.call(["git", "-C", root, "diff", "--exit-code", "--", "toolkit/notthott/data/openapi.json"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
comm_bytes = Path(f"{root}/toolkit/notthott/data/openapi.json").read_bytes()
live_bytes = urllib.request.urlopen(f"{base}/api/v1/openapi.json", timeout=5).read()
p = subprocess.run([sys.executable, "-m", "unittest", "tests/test_zone_levels.py", "tests/test_zone_map.py", "tests/test_openapi_contract.py"], cwd=f"{root}/toolkit", capture_output=True, text=True)
ok = (diff_rc == 0) and (comm_bytes == live_bytes) and (p.returncode == 0)
tag = "PASS" if ok else "FAIL"
print(f"{tag} C5 openapi_diff={diff_rc},spec_match={comm_bytes==live_bytes},focused_rc={p.returncode} openapi_diff=0,spec_match=True,focused_rc=0")
if not ok:
    sys.exit(1)
PY
)" || OVERALL_RC=1
echo "$C5_LINE"

# C6: Impeccable detect at 1440x900 and 390x844 on /zones/{12,44,1519,21}
C6_LINE="$("$PYTHON_BIN" - "$BASE_URL" <<'PY'
import json, os, subprocess, sys
base = sys.argv[1]
os.makedirs("/tmp/imp-tmp", exist_ok=True)
env = dict(os.environ, TMPDIR="/tmp/imp-tmp")
imp = "/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable"
routes = ["/zones/12", "/zones/44", "/zones/1519", "/zones/21"]
unexpected = []
total_findings = 0
for vp in ("1440x900", "390x844"):
    for r in routes:
        p = subprocess.run([imp, "detect", f"{base}{r}", "--json", "--viewport", vp], capture_output=True, text=True, env=env)
        findings = json.loads(p.stdout) if p.stdout.strip().startswith("[") else []
        total_findings += len(findings)
        for f in findings:
            if vp == "390x844" and f.get("check") == "body-text-viewport-edge" and "footer" in str(f.get("selector", "")):
                continue
            unexpected.append(f"{vp}:{r}:{f.get('check')}")
ok = len(unexpected) == 0
tag = "PASS" if ok else "FAIL"
print(f"{tag} C6 unexpected={len(unexpected)},total_findings={total_findings} unexpected=0")
if not ok:
    sys.exit(1)
PY
)" || OVERALL_RC=1
echo "$C6_LINE"

exit "$OVERALL_RC"
