#!/usr/bin/env bash
# Verify contract for t_77f3a20d: coverage four-state n/a labels (D1 ADOPT)
# + dungeon_icon_absent gaps entry (D6 ADOPT).
#
# Probes a fresh probe server started from this candidate tree against the
# pinned DE data, asserts the four cell states / split lists / claims and the
# gaps registry entry, checks the diff scope, openapi parity, and runs the
# full unit suite. Exits 0 only when every criterion passes; one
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

TMPDIR_WORK="$(mktemp -d /tmp/verify-coverage-disposition.XXXXXX)"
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

# C1–C4: live probe assertions (four states, counts, gaps entry, page).
"$VENV_PY" - "$PORT" "$REPO_ROOT" <<'PY' || OVERALL=1
import json, re, sys, urllib.request
from pathlib import Path

port = int(sys.argv[1])
repo_root = Path(sys.argv[2])


def get_json(path):
    with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=30) as r:
        return json.loads(r.read().decode("utf-8"))


def get_text(path):
    with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=30) as r:
        return r.read().decode("utf-8")


report = get_json("/api/v1/coverage")
page = get_text("/coverage")
matrix = report["matrix"]
cells = {f"{k}.{s}": c for k in matrix for s, c in matrix[k].items()}

# --- C1: status enum unchanged (ok / missing / n-a) ------------------------
statuses = sorted({c["status"] for c in cells.values()})
c1_ok = set(statuses) <= {"ok", "missing", "n-a"} and set(statuses) == {
    "ok", "missing", "n-a"}
print(
    f"{'PASS' if c1_ok else 'FAIL'} C1 "
    f"status_values={','.join(statuses)},cells={len(cells)} "
    f"threshold=enum ok/missing/n-a,100 cells"
)

# --- C2: disposition on every cell + split lists + exact counts -----------
D1_HELD = {
    "spell.media_icon": "D1-1",
    "item_set.media_icon": "D1-2",
    "spell.media_map": "D1-3",
    "npc.media_icon": "D1-4",
    "dungeon.media_map": "D1-5",
    "quest.media_map": "D1-6",
    "item.media_map": "D1-7",
    "object.media_model": "D1-8",
}
D2_BY_DESIGN = {
    "spell.media_model",
    "quest.media_icon", "quest.media_model", "quest.media_tooltip",
    "npc.media_tooltip",
    "object.media_icon", "object.media_tooltip",
    "zone.media_icon", "zone.media_model", "zone.media_tooltip",
    "dungeon.media_model", "dungeon.media_tooltip",
    "item_set.media_map", "item_set.media_model", "item_set.media_tooltip",
    "faction.media_icon", "faction.media_map", "faction.media_model",
    "faction.media_tooltip",
    "reputation.media_icon", "reputation.media_map",
    "reputation.media_model", "reputation.media_tooltip",
}
disp_on_all = all("disposition" in c for c in cells.values())
ok_null = all(c["disposition"] is None for c in cells.values()
              if c["status"] == "ok")
miss_disp = all(c["disposition"] == "data_absent" for c in cells.values()
                if c["status"] == "missing")
held_list = report.get("n_a_held") or []
design_list = report.get("n_a_by_design") or []
held_cells_ok = (
    set(held_list) == set(D1_HELD) and len(held_list) == 8
    and all(
        cells[ref]["status"] == "n-a"
        and cells[ref]["disposition"] == "held_pending_slice"
        and cells[ref].get("slice") == sid
        and sid in cells[ref]["reason"]
        for ref, sid in D1_HELD.items()
    )
)
design_cells_ok = (
    set(design_list) == D2_BY_DESIGN and len(design_list) == 23
    and all(
        cells[ref]["status"] == "n-a"
        and cells[ref]["disposition"] == "by_design"
        and cells[ref]["reason"].startswith("by design")
        for ref in D2_BY_DESIGN
    )
)
dcell = cells["dungeon.media_icon"]
missing_list = report.get("missing") or []
missing_exact = (
    missing_list == ["dungeon.media_icon"]
    and dcell["status"] == "missing"
    and dcell["disposition"] == "data_absent"
    and "dungeon_icon_absent" in dcell["reason"]
)
ok_count = sum(1 for c in cells.values() if c["status"] == "ok")
counts = (ok_count, len(design_list), len(held_list), len(missing_list))
c2_ok = bool(disp_on_all and ok_null and miss_disp and held_cells_ok
             and design_cells_ok and missing_exact)
print(
    f"{'PASS' if c2_ok else 'FAIL'} C2 "
    f"ok={counts[0]},by_design={counts[1]},held={counts[2]},"
    f"missing={counts[3]},missing_list={','.join(missing_list)},"
    f"disposition_all={disp_on_all},ok_null={ok_null},miss_disp={miss_disp},"
    f"held_exact={held_cells_ok},design_exact={design_cells_ok} "
    f"threshold=ok 68/by_design 23/held 8/missing 1 (100 cells),"
    f"missing=[dungeon.media_icon+dungeon_icon_absent]"
)

# --- C3: gaps registry loads + dungeon_icon_absent verbatim + counters ----
brief = (repo_root / "docs/evidence/MEDIA-NA-DISPOSITION-BRIEF.md").read_text(encoding="utf-8")
blocks = re.findall(r"```json\n(.*?)```", brief, re.S)
brief_entry = json.loads(blocks[0])
sys.path.insert(0, str(repo_root / "toolkit"))
from notthott import gaps as gaps_mod  # noqa: E402
registry = gaps_mod.load_gaps()
reg_entry = [g for g in registry if g.get("id") == "dungeon_icon_absent"]
verbatim = len(reg_entry) == 1 and reg_entry[0] == brief_entry
gap_counts = report["gaps"]["counts"]
c3_ok = bool(
    verbatim and gap_counts.get("total") == 14 and gap_counts.get("open") == 7
    and gap_counts.get("tool_limitation") == 1
    and gap_counts.get("accepted") == 6
)
print(
    f"{'PASS' if c3_ok else 'FAIL'} C3 "
    f"registry_total={len(registry)},api_total={gap_counts.get('total')},"
    f"api_open={gap_counts.get('open')},entry={verbatim} "
    f"threshold=14 total/7 open,entry present verbatim"
)

# --- C4: page renders three non-ok tables + legend chips + four-state text -
headings = [
    "Missing (data absent / gaps)",
    "Held — not yet surfaced (planned slices)",
    "N/A by design (no work planned)",
]
chips = ["ok 68", "n/a by design 23", "n/a held 8", "missing 1"]
classes = ["cov-ok", "cov-missing", "cov-held", "cov-na-design"]
labels = ["n/a · held", "n/a · by design"]
c4_ok = bool(
    all(h in page for h in headings)
    and "Missing and n-a cells" not in page
    and all(f">{chip}<" in page for chip in chips)
    and all(f'class="{cls}"' in page for cls in classes)
    and all(lbl in page for lbl in labels)
    and "dungeon.media_icon" in page
    and "dungeon_icon_absent" in page
    and "Hover/embeddable tooltips are a separate surface" in page
)
print(
    f"{'PASS' if c4_ok else 'FAIL'} C4 "
    f"tables={sum(1 for h in headings if h in page)}/3,"
    f"chips={sum(1 for chip in chips if ('>' + chip + '<') in page)}/4,"
    f"classes={sum(1 for cls in classes if ('class=\"' + cls + '\"') in page)}/4,"
    f"labels={sum(1 for l in labels if l in page)}/2 "
    f"threshold=three tables+legend 68/23/8/1+four-state labels"
)

if not (c1_ok and c2_ok and c3_ok and c4_ok):
    sys.exit(1)
PY

# C5: diff scope — only the named files, diff --check clean ----------------
CHANGED_FILES="$(git -C "$REPO_ROOT" diff --name-only origin/main...HEAD || true)"
if [[ -z "$CHANGED_FILES" ]]; then
  CHANGED_FILES="$(git -C "$REPO_ROOT" status --porcelain | awk '{print $2}')"
fi
BAD_FILES="$("$VENV_PY" - "$CHANGED_FILES" <<'PY'
import sys
allowed = {
    "toolkit/notthott/coverage.py",
    "toolkit/notthott/data/gaps.json",
    "toolkit/tests/test_coverage_dashboard.py",
    "toolkit/tests/test_gaps.py",
    "toolkit/tests/test_notthott.py",
    "toolkit/openapi.yaml",
    "toolkit/notthott/data/openapi.json",
    "scripts/verify_coverage_disposition.sh",
}
files = [f.strip() for f in sys.argv[1].splitlines() if f.strip()]
print(",".join(f for f in files if f not in allowed))
PY
)"
FILE_COUNT="$(printf '%s\n' "$CHANGED_FILES" | grep -c . || true)"
DIFF_CHECK=1
git -C "$REPO_ROOT" diff --check origin/main...HEAD >/dev/null 2>&1 || DIFF_CHECK=0
git -C "$REPO_ROOT" diff --check >/dev/null 2>&1 || DIFF_CHECK=0
if [[ -z "$BAD_FILES" && "$FILE_COUNT" -ge 1 && "$DIFF_CHECK" -eq 1 ]]; then
  echo "PASS C5 files=${FILE_COUNT},out_of_scope=none,diff_check=clean threshold=only named files,diff --check clean"
else
  echo "FAIL C5 files=${FILE_COUNT},out_of_scope=${BAD_FILES:-empty},diff_check=$([[ "$DIFF_CHECK" -eq 1 ]] && echo clean || echo dirty) threshold=only named files,diff --check clean"
  OVERALL=1
fi

# C6: full unit suite (touched + all) + openapi.json matches openapi.yaml ---
UNIT_LOG="$TMPDIR_WORK/unittest.log"
UNIT_OK=1
if ! (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest discover -s tests -p 'test_*.py') >"$UNIT_LOG" 2>&1; then
  UNIT_OK=0
  tail -n 30 "$UNIT_LOG" >&2
fi
RAN_UNIT="$(grep -E '^Ran [0-9]+ tests' "$UNIT_LOG" | tail -n 1 || echo 'Ran ? tests')"
if grep -qE '^OK' "$UNIT_LOG"; then :; else UNIT_OK=0; fi

OA_OK="$("$VENV_PY" - "$REPO_ROOT" <<'PY'
import json, sys
from pathlib import Path
root = Path(sys.argv[1])
try:
    import yaml
except ImportError:
    print("no_yaml")
    raise SystemExit(0)
spec = yaml.safe_load((root / "toolkit" / "openapi.yaml").read_text(encoding="utf-8"))
expected = json.dumps(spec, indent=2, ensure_ascii=False) + "\n"
actual = (root / "toolkit" / "notthott" / "data" / "openapi.json").read_text(encoding="utf-8")
print("match" if actual == expected else "drift")
PY
)"
if [[ "$UNIT_OK" -eq 1 && "$OA_OK" == "match" ]]; then
  echo "PASS C6 unittest=OK,${RAN_UNIT},openapi_json_yaml=$OA_OK threshold=all green,openapi.json matches yaml"
else
  echo "FAIL C6 unittest=$([[ "$UNIT_OK" -eq 1 ]] && echo OK || echo FAILED),${RAN_UNIT},openapi_json_yaml=$OA_OK threshold=all green,openapi.json matches yaml"
  OVERALL=1
fi

exit "$OVERALL"
