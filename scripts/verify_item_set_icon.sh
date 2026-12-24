#!/usr/bin/env bash
# Verify contract for t_8e233c5d: D1-2 item-set record icon
# (MEDIA-NA-DISPOSITION-BRIEF §3 D1-2, rulings DECISIONS-LOG d3142506 9/9 ADOPT).
#
# Exits 0 only when every criterion passes; one
# `PASS|FAIL <criterion> <measured> <threshold>` line per criterion.
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
WORLD_DB="${WORLD_DB:-/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
MODELS_DIR="${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}"
VENV_PY="${VENV_PY:-/home/ian/projects/notthott/toolkit/.venv/bin/python}"
if [[ ! -x "$VENV_PY" ]]; then
  VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
fi

TMPDIR_WORK="$(mktemp -d /tmp/verify-item-set-icon.XXXXXX)"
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

PORT="$("$VENV_PY" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
RATE_JSON='{"default":10000,"search":10000,"ask":10000}'
EXTRA_ARGS=()
[[ -f "$WORLD_DB" ]] && EXTRA_ARGS+=(--world-db "$WORLD_DB")
[[ -f "$ORACLE_DB" ]] && EXTRA_ARGS+=(--oracle "$ORACLE_DB")
[[ -d "$ICONS_DIR" ]] && EXTRA_ARGS+=(--icons-dir "$ICONS_DIR")
[[ -d "$MODELS_DIR" ]] && EXTRA_ARGS+=(--models-dir "$MODELS_DIR")

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" "${EXTRA_ARGS[@]}" \
  --host 127.0.0.1 --port "$PORT" \
  --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/audit.jsonl" \
  --log "$TMPDIR_WORK/access.log" >"$TMPDIR_WORK/server.log" 2>&1 &
SERVER_PID=$!

READY=0
for _ in $(seq 1 120); do
  if curl -sf "http://127.0.0.1:${PORT}/api/v1/coverage" >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 0.25
done
if [[ "$READY" -ne 1 ]]; then
  echo "FAIL C1 probe_server_not_ready port=$PORT threshold=server_up"
  tail -n 20 "$TMPDIR_WORK/server.log" >&2 || true
  exit 1
fi

# C1–C4: live probe assertions (API parity incl. derivation walk, page tile,
# placeholder set, coverage cell).
"$VENV_PY" - "$PORT" "$CLIENT_DB" <<'PY' || OVERALL=1
import json
import re
import sqlite3
import sys
import urllib.error
import urllib.request

port = int(sys.argv[1])
client_db = sys.argv[2]


def get_json(path):
    with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=30) as r:
        return json.loads(r.read().decode("utf-8"))


def get_text(path):
    with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=30) as r:
        return r.read().decode("utf-8")


def get_status(path):
    try:
        with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=30) as r:
            return r.status, r.headers.get_content_type()
    except urllib.error.HTTPError as exc:
        code = exc.code
        exc.close()
        return code, None


conn = sqlite3.connect(f"file:{client_db}?mode=ro", uri=True)
conn.row_factory = sqlite3.Row
cols = [r[1] for r in conn.execute("PRAGMA table_info(ItemSet)")]
slot_cols = sorted(
    (c for c in cols if c.startswith("ItemID_") and c[7:].isdigit()),
    key=lambda c: int(c[7:]),
)


def sql_derived_icon(set_id):
    row = conn.execute("SELECT * FROM ItemSet WHERE ID = ?", (set_id,)).fetchone()
    if row is None:
        return None
    for c in slot_cols:
        mid = row[c]
        if not mid:
            continue
        ir = conn.execute("SELECT IconFileDataID FROM Item WHERE ID = ?", (mid,)).fetchone()
        if ir is not None and ir["IconFileDataID"] and ir["IconFileDataID"] > 0:
            return int(ir["IconFileDataID"])
    return None


# --- C1: API icon_id equals derived SQL for 3 samples (incl. derivation walk) ---
# 201 = Arcanist Regalia (slot 0 -> 132519)
# 2134 = Violet Sorcerer's Vestments (slots 0..2 icon-less, slot 3 -> 132949)
# 1881 = Kharon's Decree (no member icon -> null)
samples = {sid: sql_derived_icon(sid) for sid in (201, 2134, 1881)}
api_recs = {sid: get_json(f"/api/v1/item-sets/{sid}") for sid in samples}
expected_source = "derived: client:ItemSet.ItemID_* → client:Item.IconFileDataID"
c1_ok = True
c1_parts = []
for sid, exp in samples.items():
    rec = api_recs[sid]
    got = rec["fields"]["icon_id"]
    prov = rec["provenance"]["icon_id"]
    exp_status = "available" if exp is not None else "not_available"
    row_ok = (
        got == exp
        and prov.get("source") == expected_source
        and prov.get("layer") == "derived"
        and prov.get("status") == exp_status
    )
    if not row_ok:
        c1_ok = False
    c1_parts.append(f"{sid}:{got}=={exp}({prov.get('status')})")
print(
    f"{'PASS' if c1_ok else 'FAIL'} C1 {','.join(c1_parts)} "
    "threshold=API icon_id==SQL for 3 samples incl. derivation walk,derived provenance"
)

# --- C2: Page↔API parity + derived icon tile + sidecar PNG HTTP 200 (JS-off safe) ---
c2_ok = True
c2_parts = []
for sid in (201, 2134):
    fdid = api_recs[sid]["fields"]["icon_id"]
    html = get_text(f"/item-sets/{sid}")
    st, ct = get_status(f"/icons/{fdid}.png")
    has_tile = 'data-icon-state="image"' in html and f'<img src="/icons/{fdid}.png" alt="">' in html
    has_prov = "derived: member item icon" in html and "derived: client:ItemSet.ItemID_*" in html
    no_empty_src = 'src=""' not in html
    if not (has_tile and has_prov and no_empty_src and st == 200 and ct == "image/png"):
        c2_ok = False
    c2_parts.append(f"{sid}:fdid={fdid},tile={has_tile},png={st}/{ct}")
print(
    f"{'PASS' if c2_ok else 'FAIL'} C2 {';'.join(c2_parts)} "
    "threshold=page<->API parity,img/icons 200 image/png,derived provenance,no empty-src img"
)

# --- C3: No-member-icon set renders placeholder, no empty-src img, derived provenance ---
c3_ok = True
c3_parts = []
for sid in (1881, 1576):
    html = get_text(f"/item-sets/{sid}")
    has_ph = 'data-icon-state="placeholder"' in html and '<span class="noicon">?</span>' in html
    tile_m = re.search(r'<span class="set-icon"[^>]*>.*?</span></span>', html)
    no_img_in_tile = tile_m is not None and "<img " not in tile_m.group(0)
    no_empty_src = 'src=""' not in html
    has_prov = "derived: client:ItemSet.ItemID_*" in html
    if not (has_ph and no_img_in_tile and no_empty_src and has_prov):
        c3_ok = False
    c3_parts.append(f"{sid}:ph={has_ph},no_img={no_img_in_tile},no_empty_src={no_empty_src}")
print(
    f"{'PASS' if c3_ok else 'FAIL'} C3 {';'.join(c3_parts)} "
    "threshold=placeholder tile,no empty-src img,derived provenance"
)

# --- C4: Coverage API + page ---
cov = get_json("/api/v1/coverage")
page = get_text("/coverage")
cell = cov["matrix"]["item_set"]["media_icon"]
held = cov["n_a_held"]
design = cov["n_a_by_design"]
statuses = {
    cov["matrix"][k][s]["status"]
    for k in cov["matrix"]
    for s in cov["matrix"][k]
}
expected_ev = "520/545 sets have a member-item icon; sidecar holds all chosen FDIDs"
c4_ok = (
    cell.get("status") == "ok"
    and cell.get("disposition") is None
    and cell.get("slice") is None
    and cell.get("evidence") == expected_ev
    and len(held) == 6
    and "item_set.media_icon" not in held
    and len(design) == 23
    and statuses <= {"ok", "missing", "n-a"}
    and "n/a held 6" in page
)
print(
    f"{'PASS' if c4_ok else 'FAIL'} C4 "
    f"status={cell.get('status')},held={len(held)},by_design={len(design)},evidence={cell.get('evidence')!r} "
    f"threshold=item_set.media_icon ok,held=6,by_design=23,brief evidence"
)

sys.exit(0 if (c1_ok and c2_ok and c3_ok and c4_ok) else 1)
PY

# --- C5: live gap probe ---
GAP_JSON="$TMPDIR_WORK/gap_probe.json"
PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" \
  "$REPO_ROOT/toolkit/scripts/live_gap_probe.py" \
  --base-url "http://127.0.0.1:${PORT}" --json --out "$GAP_JSON" \
  >"$TMPDIR_WORK/gap_probe.out" 2>&1 || true
C5_LINE="$("$VENV_PY" - "$GAP_JSON" <<'PY'
import json
import sys

try:
    report = json.load(open(sys.argv[1], encoding="utf-8"))
except Exception as exc:
    print(f"FAIL C5 gap_probe=unreadable({type(exc).__name__}) threshold=item_set.media_icon OK,no new MISSING")
    raise SystemExit(0)

matrix = report.get("matrix") or {}
statuses = sorted({c.get("status") for k in matrix for c in matrix[k].values()})
missing = set(report.get("missing") or [])
baseline_missing = {"item.media_model", "npc.media_model"}
iset_icon = ((matrix.get("item_set") or {}).get("media_icon") or {}).get("status")
ok = (
    set(statuses) <= {"OK", "MISSING", "N-A"}
    and iset_icon == "OK"
    and missing <= baseline_missing
)
print(
    f"{'PASS' if ok else 'FAIL'} C5 "
    f"item_set_media_icon={iset_icon},missing={','.join(sorted(missing)) or 'none'},"
    f"statuses={','.join(statuses)} "
    "threshold=item_set.media_icon OK,no MISSING beyond pre-existing sampled-model misses"
)
PY
)"
echo "$C5_LINE"
if [[ "$C5_LINE" == FAIL* ]]; then
  OVERALL=1
fi

# --- C6: diff scope + git diff --check ---
CHANGED_FILES="$(git -C "$REPO_ROOT" diff --name-only origin/main...HEAD || true)"
if [[ -z "$CHANGED_FILES" ]]; then
  CHANGED_FILES="$(git -C "$REPO_ROOT" status --porcelain | awk '{print $2}')"
fi
SCOPE_CHECK="$("$VENV_PY" - "$CHANGED_FILES" <<'PY'
import sys

allowed = {
    "toolkit/notthott/schema.py",
    "toolkit/notthott/records_surface.py",
    "toolkit/notthott/server.py",
    "toolkit/notthott/coverage.py",
    "toolkit/openapi.yaml",
    "toolkit/notthott/data/openapi.json",
    "toolkit/tests/test_item_set_icon.py",
    "toolkit/tests/test_coverage_dashboard.py",
    "scripts/verify_item_set_icon.sh",
}
files = [f.strip() for f in sys.argv[1].splitlines() if f.strip()]
bad = [f for f in files if f not in allowed]
art = [f for f in files if f.lower().endswith(
    (".png", ".blp", ".jpg", ".jpeg", ".webp", ".sqlite", ".db", ".zip"))]
print(",".join(bad) or "none", ",".join(art) or "none", len(files))
PY
)"
read -r BAD_FILES ART_FILES FILE_COUNT <<<"$SCOPE_CHECK"
DIFF_CHECK=1
git -C "$REPO_ROOT" diff --check origin/main...HEAD >/dev/null 2>&1 || DIFF_CHECK=0
git -C "$REPO_ROOT" diff --check >/dev/null 2>&1 || DIFF_CHECK=0
if [[ "$BAD_FILES" == "none" && "$ART_FILES" == "none" && "$DIFF_CHECK" -eq 1 && "$FILE_COUNT" -ge 1 ]]; then
  echo "PASS C6 files=${FILE_COUNT},out_of_scope=none,art_in_diff=none,diff_check=clean threshold=only named files,no art,diff --check clean"
else
  echo "FAIL C6 files=${FILE_COUNT},out_of_scope=${BAD_FILES},art_in_diff=${ART_FILES},diff_check=$([[ "$DIFF_CHECK" -eq 1 ]] && echo clean || echo dirty) threshold=only named files,no art,diff --check clean"
  OVERALL=1
fi

# --- C7: full unit suite + openapi.json matches openapi.yaml ---
UNIT_LOG="$TMPDIR_WORK/unittest.log"
UNIT_OK=1
if ! (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest discover -s tests -p 'test_*.py') >"$UNIT_LOG" 2>&1; then
  UNIT_OK=0
  tail -n 30 "$UNIT_LOG" >&2 || true
fi
RAN_UNIT="$(grep -E '^Ran [0-9]+ tests' "$UNIT_LOG" | tail -n 1 || echo 'Ran ? tests')"
if grep -qE '^OK' "$UNIT_LOG"; then :; else UNIT_OK=0; fi

OA_OK="$("$VENV_PY" - "$REPO_ROOT" <<'PY'
import json
import sys
from pathlib import Path

root = Path(sys.argv[1])
import yaml
spec = yaml.safe_load((root / "toolkit" / "openapi.yaml").read_text(encoding="utf-8"))
expected = json.dumps(spec, indent=2, ensure_ascii=False) + "\n"
actual = (root / "toolkit" / "notthott" / "data" / "openapi.json").read_text(encoding="utf-8")
print("match" if actual == expected else "drift")
PY
)"
if [[ "$UNIT_OK" -eq 1 && "$OA_OK" == "match" ]]; then
  echo "PASS C7 unittest=OK,${RAN_UNIT},openapi_json_yaml=$OA_OK threshold=all green,openapi.json matches yaml"
else
  echo "FAIL C7 unittest=$([[ "$UNIT_OK" -eq 1 ]] && echo OK || echo FAILED),${RAN_UNIT},openapi_json_yaml=$OA_OK threshold=all green,openapi.json matches yaml"
  OVERALL=1
fi

exit "$OVERALL"
