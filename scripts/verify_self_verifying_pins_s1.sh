#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
IMPECCABLE_BIN="${IMPECCABLE_BIN:-/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable}"

CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
WORLD_DB="${WORLD_DB:-/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite}"
EGLINK_DB="${EGLINK_DB:-/home/ian/notthott-data/world-eglink-36695d33.sqlite}"
ANNOT_DB="${ANNOT_DB:-/home/ian/notthott-data/annot-cjber-2026-12-22.sqlite}"
DIFF_DB="${DIFF_DB:-/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite}"
RELEASE_INDEX="${RELEASE_INDEX:-/home/ian/notthott-data/release-index-2026-12-23.json}"

TMPDIR_WORK="$(mktemp -d /tmp/verify-s1.XXXXXX)"
PRE_WT="$TMPDIR_WORK/pre"
POST_PID=""
PRE_PID=""

cleanup() {
  if [[ -n "$POST_PID" ]]; then kill "$POST_PID" 2>/dev/null || true; wait "$POST_PID" 2>/dev/null || true; fi
  if [[ -n "$PRE_PID" ]]; then kill "$PRE_PID" 2>/dev/null || true; wait "$PRE_PID" 2>/dev/null || true; fi
  if [[ -d "$PRE_WT" ]]; then git -C "$REPO_ROOT" worktree remove --force "$PRE_WT" 2>/dev/null || true; fi
  rm -rf "$TMPDIR_WORK"
}
trap cleanup EXIT

pick_port() {
  "$VENV_PY" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()'
}

wait_ready() {
  local port="$1"
  for _ in $(seq 1 60); do
    if curl -sf "http://127.0.0.1:${port}/api/v1/manifest" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.25
  done
  echo "Server on port $port failed to become ready" >&2
  return 1
}

echo "=== 1. Startup snapshot timing (live 6-file set) ==="
PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" - <<PY
import time
from notthott import releases
t0 = time.monotonic()
digests = releases.snapshot_served_digests({
    "client": "$CLIENT_DB",
    "world": "$WORLD_DB",
    "oracle": "$ORACLE_DB",
    "eglink": "$EGLINK_DB",
    "annot": "$ANNOT_DB",
    "diff": "$DIFF_DB",
})
dt = time.monotonic() - t0
total_bytes = sum(d["size"] for d in digests.values() if d.get("size"))
print(f"startup_snapshot_files={len(digests)} total_bytes={total_bytes} elapsed_s={dt:.3f}")
PY

echo "=== 2. OpenAPI JSON drift check ==="
cp "$REPO_ROOT/toolkit/notthott/data/openapi.json" "$TMPDIR_WORK/openapi.json.before"
"$VENV_PY" "$REPO_ROOT/toolkit/scripts/generate_openapi_json.py"
diff -u "$TMPDIR_WORK/openapi.json.before" "$REPO_ROOT/toolkit/notthott/data/openapi.json"

BASE_REF="$(git -C "$REPO_ROOT" merge-base HEAD origin/main 2>/dev/null || git -C "$REPO_ROOT" rev-parse HEAD)"
git -C "$REPO_ROOT" worktree add --detach "$PRE_WT" "$BASE_REF" >/dev/null 2>&1

POST_PORT="$(pick_port)"
PRE_PORT="$(pick_port)"
RATE_JSON='{"default":10000,"search":10000,"ask":10000}'

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" --world-db "$WORLD_DB" --oracle "$ORACLE_DB" \
  --eglink-db "$EGLINK_DB" --annot-db "$ANNOT_DB" \
  --diff-db "$DIFF_DB" --diff-policy live_vs_era \
  --release-index "$RELEASE_INDEX" \
  --host 127.0.0.1 --port "$POST_PORT" \
  --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/post-audit.jsonl" \
  --log "$TMPDIR_WORK/post-access.log" >/dev/null 2>&1 &
POST_PID=$!

PYTHONPATH="$PRE_WT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" --world-db "$WORLD_DB" --oracle "$ORACLE_DB" \
  --eglink-db "$EGLINK_DB" --annot-db "$ANNOT_DB" \
  --diff-db "$DIFF_DB" --diff-policy live_vs_era \
  --release-index "$RELEASE_INDEX" \
  --host 127.0.0.1 --port "$PRE_PORT" \
  --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/pre-audit.jsonl" \
  --log "$TMPDIR_WORK/pre-access.log" >/dev/null 2>&1 &
PRE_PID=$!

wait_ready "$POST_PORT"
wait_ready "$PRE_PORT"

echo "=== 3. Live artifact probe (API + HTML) ==="
CUR_RID="$("$VENV_PY" -c "import json,urllib.request; print(json.loads(urllib.request.urlopen('http://127.0.0.1:${POST_PORT}/api/v1/manifest').read().decode())['release']['id'])")"
"$VENV_PY" - "$POST_PORT" "$CUR_RID" <<'PY'
import json, re, sys, urllib.request
port, cur_rid = int(sys.argv[1]), sys.argv[2]
with urllib.request.urlopen(f"http://127.0.0.1:{port}/api/v1/data-releases/{cur_rid}", timeout=10) as r:
    api = json.loads(r.read().decode())
sc = api["served_check"]
print(f"current={cur_rid} served_check summary:", {k: sc[k] for k in ("release_current", "ok", "matched", "total")})
for c in sc["checks"]:
    print(f"  {c['label']}: {c['status']} (release={c['release']} served={c['served']})")
with urllib.request.urlopen(f"http://127.0.0.1:{port}/data-releases/{cur_rid}", timeout=10) as r:
    html = r.read().decode()
m = re.search(r'<p class="annot-line">(.*?)</p>', html, re.S)
print("status_line:", re.sub(r"<[^>]+>", "", m.group(1)).strip() if m else "MISSING")
assert sc["release_current"] is True
assert sc["total"] == 7
assert len(re.findall(r'<div class="fl">Matches served</div>', html)) == 7
PY

echo "=== 4. Density Method M (before -> after) & budget gate ==="
"$VENV_PY" "$REPO_ROOT/toolkit/scripts/density_budget.py" \
  --base "http://127.0.0.1:${POST_PORT}" \
  --budget "$REPO_ROOT/toolkit/density-budget.json" \
  --json >/dev/null
echo "density_budget.py exit 0"

PYTHONPATH="$REPO_ROOT/toolkit/scripts" "$VENV_PY" - "$PRE_PORT" "$POST_PORT" "$CUR_RID" <<'PY'
import sys, urllib.request
from density_budget import measure_html
pre_port, post_port, cur_rid = int(sys.argv[1]), int(sys.argv[2]), sys.argv[3]
for route in ("/data-releases", f"/data-releases/{cur_rid}"):
    with urllib.request.urlopen(f"http://127.0.0.1:{pre_port}{route}", timeout=10) as r:
        m_pre = measure_html(r.read().decode())
    with urllib.request.urlopen(f"http://127.0.0.1:{post_port}{route}", timeout=10) as r:
        m_post = measure_html(r.read().decode())
    print(
        f"{route}: reading {m_pre['reading']}->{m_post['reading']} "
        f"(+{m_post['reading'] - m_pre['reading']}), "
        f"hidden {m_pre['hidden_in_closed_details']}->{m_post['hidden_in_closed_details']}, "
        f"dom {m_pre['dom']}->{m_post['dom']}"
    )
PY

echo "=== 5. Impeccable detect (1440x900 and 390x844 on both routes) ==="
mkdir -p /tmp/imp-tmp
for route in "/data-releases" "/data-releases/${CUR_RID}"; do
  for vp in "1440x900" "390x844"; do
    out="$(TMPDIR=/tmp/imp-tmp "$IMPECCABLE_BIN" detect "http://127.0.0.1:${POST_PORT}${route}" --json --viewport "$vp")"
    count="$("$VENV_PY" -c 'import json,sys; d=json.loads(sys.argv[1]); print(len(d) if isinstance(d,list) else len(d.get("findings",[])))' "$out")"
    echo "impeccable $route @ $vp: findings=$count"
    if [[ "$count" != "0" ]]; then
      echo "$out"
      exit 1
    fi
  done
done
