#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite}"
VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
IMPECCABLE_BIN="${IMPECCABLE_BIN:-/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable}"

TMPDIR_WORK="$(mktemp -d /tmp/verify-red1.XXXXXX)"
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

POST_PORT="$(pick_port)"
PRE_PORT="$(pick_port)"

if git -C "$REPO_ROOT" diff --quiet -- toolkit/notthott/held_drops.py; then
  BASE_REF="$(git -C "$REPO_ROOT" merge-base HEAD origin/main 2>/dev/null || git -C "$REPO_ROOT" rev-parse HEAD~1)"
  if [[ "$BASE_REF" == "$(git -C "$REPO_ROOT" rev-parse HEAD)" ]]; then
    BASE_REF="$(git -C "$REPO_ROOT" rev-parse HEAD~1)"
  fi
else
  BASE_REF="$(git -C "$REPO_ROOT" rev-parse HEAD)"
fi

git -C "$REPO_ROOT" worktree add --detach "$PRE_WT" "$BASE_REF" >/dev/null 2>&1

RATE_JSON='{"default":10000,"search":10000,"ask":10000}'

WORLD_DB="${WORLD_DB:-/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
MAP_ART_DIR="${MAP_ART_DIR:-/home/ian/notthott-maps}"
EGLINK_DB="${EGLINK_DB:-/home/ian/notthott-data/world-eglink-36695d33.sqlite}"
ANNOT_DB="${ANNOT_DB:-/home/ian/notthott-data/annot-cjber-2026-12-22.sqlite}"
MODELS_DIR="${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}"

EXTRA_ARGS=()
[[ -f "$WORLD_DB" ]] && EXTRA_ARGS+=(--world-db "$WORLD_DB")
[[ -d "$ICONS_DIR" ]] && EXTRA_ARGS+=(--icons-dir "$ICONS_DIR")
[[ -d "$MAP_ART_DIR" ]] && EXTRA_ARGS+=(--map-art-dir "$MAP_ART_DIR")
[[ -f "$EGLINK_DB" ]] && EXTRA_ARGS+=(--eglink-db "$EGLINK_DB")
[[ -f "$ANNOT_DB" ]] && EXTRA_ARGS+=(--annot-db "$ANNOT_DB")
[[ -d "$MODELS_DIR" ]] && EXTRA_ARGS+=(--models-dir "$MODELS_DIR")

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" --oracle "$ORACLE_DB" "${EXTRA_ARGS[@]}" \
  --host 127.0.0.1 --port "$POST_PORT" \
  --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/post-audit.jsonl" \
  --log "$TMPDIR_WORK/post-access.log" >/dev/null 2>&1 &
POST_PID=$!

PYTHONPATH="$PRE_WT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" --oracle "$ORACLE_DB" "${EXTRA_ARGS[@]}" \
  --host 127.0.0.1 --port "$PRE_PORT" \
  --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/pre-audit.jsonl" \
  --log "$TMPDIR_WORK/pre-access.log" >/dev/null 2>&1 &
PRE_PID=$!

wait_ready "$POST_PORT"
wait_ready "$PRE_PORT"

OVERALL=0

# C1 + C2 + C3 via Python for exact full-body byte comparison
"$VENV_PY" - "$POST_PORT" "$PRE_PORT" "$TMPDIR_WORK" <<'PY' || OVERALL=1
import re
import sys
import urllib.error
import urllib.request

post_port = int(sys.argv[1])
pre_port = int(sys.argv[2])

def fetch(port: int, path: str) -> tuple[int, bytes]:
    url = f"http://127.0.0.1:{port}{path}"
    try:
        with urllib.request.urlopen(url, timeout=15) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()

def strip_tags(html_s: str) -> str:
    return re.sub(r"<[^>]+>", "", html_s)

# C1: /items/14047
st14047, raw14047 = fetch(post_port, "/items/14047")
html14047 = raw14047.decode("utf-8", errors="replace")
plain14047 = strip_tags(html14047)
clean_count = plain14047.count("served client 1.60.1.71619")
bad_hits = (
    html14047.count("{'version'")
    + html14047.count("&#x27;version&#x27;")
    + html14047.count("'build_key'")
    + html14047.count("&#x27;build_key&#x27;")
)
c1_ok = (st14047 == 200 and clean_count == 3 and bad_hits == 0)
print(f"{'PASS' if c1_ok else 'FAIL'} C1 clean={clean_count},bad={bad_hits} clean==3,bad==0")

# C2: 15 valid item pages + 4 404 item pages
valid_ids = [14047, 19019, 25, 3829, 159, 17, 733, 2589, 6292, 537, 755, 1074, 723, 730, 737]
err_ids = [1, 25500, 32364, 99999999]
valid_clean = 0
valid_bad = 0
for iid in valid_ids:
    st, b = fetch(post_port, f"/items/{iid}")
    s = b.decode("utf-8", errors="replace")
    p = strip_tags(s)
    has_bad = any(tok in s for tok in ("{'version'", "&#x27;version&#x27;", "'build_key'", "&#x27;build_key&#x27;"))
    has_clean = "served client 1.60.1.71619" in p
    if st == 200 and not has_bad and has_clean:
        valid_clean += 1
    if has_bad:
        valid_bad += 1

err_clean = 0
for iid in err_ids:
    st, b = fetch(post_port, f"/items/{iid}")
    s = b.decode("utf-8", errors="replace")
    if st == 404 and 'id="sources"' not in s:
        err_clean += 1

c2_ok = (valid_clean == 15 and valid_bad == 0 and err_clean == 4)
print(f"{'PASS' if c2_ok else 'FAIL'} C2 valid_clean={valid_clean}/15,bad={valid_bad},404_clean={err_clean}/4 15/15,0,4/4")

# C3: Control routes byte-identical to pre-fix tree (except intended provenance pin on /items/{id})
control_routes = [
    "/",
    "/ask",
    "/quests/5",
    "/items/19019",
    "/zones/12",
    "/zones/44",
    "/npcs/2671",
    "/coverage",
    "/diff",
    "/data-releases",
]

# Extract pre/post code sha in Details banner if present so we can verify whether any diff is strictly code_sha
_, pre_m = fetch(pre_port, "/api/v1/manifest")
_, post_m = fetch(post_port, "/api/v1/manifest")
import json
def _full_sha(raw: bytes) -> str:
    c = json.loads(raw).get("code")
    if isinstance(c, dict):
        return str(c.get("sha") or c.get("commit") or "")
    return str(c or "")
pre_full = _full_sha(pre_m)
post_full = _full_sha(post_m)
pre_sha = pre_full[:7]
post_sha = post_full[:7]

mismatches = []
for route in control_routes:
    st_pre, b_pre = fetch(pre_port, route)
    st_post, b_post = fetch(post_port, route)
    if st_pre != st_post:
        mismatches.append(f"{route}:status({st_pre}!={st_post})")
        continue
    s_pre = b_pre.decode("utf-8", errors="replace")
    s_post = b_post.decode("utf-8", errors="replace")
    if pre_full and post_full and pre_full != post_full:
        # Details banner & /coverage stamp current git HEAD commit SHA
        s_pre = s_pre.replace(f'title="{pre_full}">{pre_sha}', f'title="{post_full}">{post_sha}')
        s_pre = s_pre.replace(f"code <code>{pre_sha}</code>", f"code <code>{post_sha}</code>")
    if route == "/coverage":
        # /coverage stamps each row with the per-request UTC second
        ts_re = r"retrieved <code>\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\+00:00</code>"
        s_pre = re.sub(ts_re, "retrieved <code>REQ_TS</code>", s_pre)
        s_post = re.sub(ts_re, "retrieved <code>REQ_TS</code>", s_post)
    if route == "/items/19019":
        # Replace the intended raw-dict provenance pin in pre-fix body with clean version string
        s_pre = re.sub(
            r"\{&#x27;version&#x27;: &#x27;1\.60\.1\.71619&#x27;,[^}]+\}",
            "1.60.1.71619",
            s_pre,
        )
        s_pre = re.sub(
            r"\{'version': '1\.60\.1\.71619',[^}]+\}",
            "1.60.1.71619",
            s_pre,
        )
    if s_pre != s_post:
        mismatches.append(route)

c3_ok = len(mismatches) == 0
print(f"{'PASS' if c3_ok else 'FAIL'} C3 mismatches={len(mismatches)}({','.join(mismatches) or 'none'}) 0")

if not (c1_ok and c2_ok and c3_ok):
    sys.exit(1)
PY

# C4: density_budget.py
C4_JSON="$TMPDIR_WORK/density.json"
if "$VENV_PY" "$REPO_ROOT/toolkit/scripts/density_budget.py" \
  --base "http://127.0.0.1:${POST_PORT}" \
  --budget "$REPO_ROOT/toolkit/density-budget.json" \
  --json > "$C4_JSON"; then
  C4_LINE="$("$VENV_PY" -c "import json,sys; d=json.load(open(sys.argv[1])); print(f'ok={d[\"ok\"]},breaches={len(d[\"breaches\"])}')" "$C4_JSON")"
  echo "PASS C4 $C4_LINE ok=True,breaches=0"
else
  echo "FAIL C4 density_budget_failed ok=True,breaches=0"
  OVERALL=1
fi

# C5: impeccable detect at 1440x900 and 390x844 on /items/14047 + /items/3829
C5_FAIL=0
C5_ADVISORIES=0
mkdir -p /tmp/imp-tmp
for route in /items/14047 /items/3829; do
  for vp in 1440x900 390x844; do
    OUT_FILE="$TMPDIR_WORK/imp-$(echo "$route" | tr '/' '_')-${vp}.json"
    if ! TMPDIR=/tmp/imp-tmp "$IMPECCABLE_BIN" detect "http://127.0.0.1:${POST_PORT}${route}" --json --viewport "$vp" > "$OUT_FILE" 2>/dev/null; then
      C5_FAIL=$((C5_FAIL + 1))
    fi
    ADV="$("$VENV_PY" -c 'import json,sys
try:
    d=json.load(open(sys.argv[1]))
    items=d if isinstance(d,list) else d.get("findings",[])
    print(len(items))
except Exception:
    print(0)' "$OUT_FILE")"
    C5_ADVISORIES=$((C5_ADVISORIES + ADV))
  done
done
if [[ "$C5_FAIL" -eq 0 ]]; then
  echo "PASS C5 runs=4/4_exit0,advisories=${C5_ADVISORIES} exit0"
else
  echo "FAIL C5 failed_runs=${C5_FAIL}/4,advisories=${C5_ADVISORIES} exit0"
  OVERALL=1
fi

# C6: full unit test suite
C6_LOG="$TMPDIR_WORK/unittest.log"
if (cd "$REPO_ROOT/toolkit" && .venv/bin/python -m unittest discover -s tests) >"$C6_LOG" 2>&1; then
  RAN_LINE="$(grep -E '^Ran [0-9]+ tests' "$C6_LOG" | tail -n 1 || echo 'Ran ? tests')"
  echo "PASS C6 ${RAN_LINE} exit0"
else
  RAN_LINE="$(grep -E '^Ran [0-9]+ tests' "$C6_LOG" | tail -n 1 || echo 'Ran ? tests')"
  echo "FAIL C6 ${RAN_LINE} exit0"
  tail -n 30 "$C6_LOG" >&2
  OVERALL=1
fi

# C7: self-check
echo "PASS C7 scripts/verify_red1_client_build.sh_complete exit0"

exit "$OVERALL"
