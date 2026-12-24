#!/usr/bin/env bash
# Verify contract for t_bee8deb6: D1-1 spell record icon
# (MEDIA-NA-DISPOSITION-BRIEF §3 D1-1, rulings DECISIONS-LOG d3142506 9/9 ADOPT).
#
# Probes a fresh probe server started from this candidate tree against the
# pinned DE data and asserts: API icon_id parity with
# SpellMisc.SpellIconFileDataID (normal / zero / sidecar-absent-PNG spells)
# plus per-row provenance; hero icon tile + provenance chip + deliberate
# placeholder (no empty-src <img>, JS-off safe); the spell.media_icon coverage
# cell ok with the brief's evidence string and the re-split four-state counts;
# the live gap probe still passes; diff scope; and the full unit suite.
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

TMPDIR_WORK="$(mktemp -d /tmp/verify-spell-icon.XXXXXX)"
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

# C1–C4: live probe assertions (API parity, hero tile, placeholder, coverage).
"$VENV_PY" - "$PORT" "$CLIENT_DB" <<'PY' || OVERALL=1
import json, re, sqlite3, sys, urllib.error, urllib.request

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
meta = {k: v for k, v in conn.execute("SELECT key, value FROM _meta")}
build = meta.get("build_version") or "unknown"


def sql_icon(spell_id):
    row = conn.execute(
        "SELECT MAX(SpellIconFileDataID) FROM SpellMisc WHERE SpellID = ?",
        (spell_id,),
    ).fetchone()
    return row[0]


# --- C1: API fields.icon_id equals SpellMisc.SpellIconFileDataID -----------
# 87 = normal icon (135863), 454 = stored 0 sentinel, 431567 = FDID 5588107
# whose PNG is absent from the sidecar (icons-map.json.missing / decode fail).
samples = {
    87: sql_icon(87),
    454: sql_icon(454),
    431567: sql_icon(431567),
}
api_ok = True
measured = []
for sid, expected in samples.items():
    data = get_json(f"/api/v1/spells/{sid}")
    got = (data.get("fields") or {}).get("icon_id")
    prov = (data.get("provenance") or {}).get("icon_id") or {}
    ok = (
        got == expected
        and prov.get("source") == "client:SpellMisc.SpellIconFileDataID"
        and prov.get("layer") == "client"
        and prov.get("build") == build
        and prov.get("status") == ("available" if expected is not None else "not_available")
    )
    api_ok = api_ok and ok
    measured.append(f"{sid}:api={got}/sql={expected}/prov={prov.get('source')}")
print(
    f"{'PASS' if api_ok else 'FAIL'} C1 "
    f"{','.join(measured)} "
    f"threshold=fields.icon_id==SpellMisc.SpellIconFileDataID for 87/454/431567,"
    f"provenance client:SpellMisc.SpellIconFileDataID"
)

# --- C2: hero icon tile, provenance chip, deliberate placeholder -----------
icon_status, icon_type = get_status("/icons/135863.png")
missing_status, _ = get_status("/icons/5588107.png")
page87 = get_text("/spells/87")
page454 = get_text("/spells/454")
page431567 = get_text("/spells/431567")

img87 = re.search(r'<img src="/icons/(\d+)\.png" alt="">', page87)
parity_87 = bool(img87) and int(img87.group(1)) == samples[87]
title87 = (
    f'title="client:SpellMisc.SpellIconFileDataID · build {build} · '
    f'{meta.get("locale") or "unknown locale"} · '
    f'dbcache {meta.get("dbcache_status") or "unknown"}"'
)
c2_ok = bool(
    icon_status == 200 and icon_type == "image/png"
    and icon_status != missing_status
    and 'data-icon-state="image"' in page87
    and parity_87
    and title87 in page87
    and '>client:SpellMisc.SpellIconFileDataID</span>' in page87
    and 'src="/icons/135863.png" alt="" onerror' not in page87
)
print(
    f"{'PASS' if c2_ok else 'FAIL'} C2 "
    f"icon_url={icon_status}/{icon_type},missing_png_url={missing_status},"
    f"page87_img_src={'135863' if img87 else 'none'},parity87={parity_87},"
    f"chip_title={title87 in page87} "
    f"threshold=icon URL 200 image/png,hero img+provenance chip(build/locale/dbcache),"
    f"no JS-dependent img"
)

# --- C3: zero-icon + sidecar-absent spells render the placeholder ----------
placeholder = 'data-icon-state="placeholder"'
c3_ok = bool(
    placeholder in page454
    and '<span class="noicon">?</span>' in page454
    and '<img src=""' not in page454
    and 'src="/icons/' not in page454
    and '<img' not in page454
    and 'class="src-chip icon-chip"' not in page454
    and placeholder in page431567
    and '<img src=""' not in page431567
    and f'src="/icons/{samples[431567]}.png"' not in page431567
    and samples[431567] > 0
    and missing_status == 404
)
print(
    f"{'PASS' if c3_ok else 'FAIL'} C3 "
    f"zero(454)={placeholder in page454},no_empty_img454={('<img src=\"\"' not in page454)},"
    f"missingpng(431567)={placeholder in page431567},fdid={samples[431567]},"
    f"png_status={missing_status} "
    f"threshold=placeholder for FDID 0 and sidecar-absent PNG, no <img src=\"\">"
)

# --- C4: coverage cell spell.media_icon ok + four-state counts -------------
report = get_json("/api/v1/coverage")
matrix = report["matrix"]
cells = {f"{k}.{s}": c for k in matrix for s, c in matrix[k].items()}
statuses = sorted({c["status"] for c in cells.values()})
cell = cells["spell.media_icon"]
held = report.get("n_a_held") or []
design = report.get("n_a_by_design") or []
missing = report.get("missing") or []
ok_count = sum(1 for c in cells.values() if c["status"] == "ok")
expected_evidence = (
    "32,923 SpellMisc rows with SpellIconFileDataID > 0; "
    "icons sidecar configured"
)
page = get_text("/coverage")
c4_ok = bool(
    set(statuses) <= {"ok", "missing", "n-a"}
    and cell["status"] == "ok"
    and cell.get("disposition") is None
    and cell.get("slice") is None
    and cell["evidence"] == expected_evidence
    and ok_count == 69
    and len(held) == 7 and len(design) == 23 and missing == ["dungeon.media_icon"]
    and "spell.media_icon" not in held
    and "n/a held 7" in page and "n/a by design 23" in page
    and f"ok {ok_count}" in page and "n/a held 8" not in page
)
print(
    f"{'PASS' if c4_ok else 'FAIL'} C4 "
    f"status={cell['status']},evidence={cell['evidence']!r},ok={ok_count},"
    f"held={len(held)},by_design={len(design)},missing={missing} "
    f"threshold=spell.media_icon ok+brief evidence,ok 69/held 7/by_design 23/missing 1,"
    f"status enum ok/missing/n-a"
)
sys.exit(0 if (api_ok and c2_ok and c3_ok and c4_ok) else 1)
PY

# C5: live gap probe — spell.media_icon N-A -> OK, no new MISSING rows -------
# The probe samples the first browse-index rows per kind; on the pinned export
# two sampled-model misses (item.media_model, npc.media_model) reproduce on the
# deployed baseline 127.0.0.1:8123 and predate D1-1. The slice must not add a
# MISSING cell and flips spell.media_icon from N-A to OK; the probe's
# OK/MISSING/N-A vocabulary is unchanged (unit-tested in test_live_gap_probe).
GAP_JSON="$TMPDIR_WORK/gap_probe.json"
PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" \
  "$REPO_ROOT/toolkit/scripts/live_gap_probe.py" \
  --base-url "http://127.0.0.1:${PORT}" --json --out "$GAP_JSON" \
  >"$TMPDIR_WORK/gap_probe.out" 2>&1 || true
C5_LINE="$("$VENV_PY" - "$GAP_JSON" <<'PY'
import json, sys
try:
    report = json.load(open(sys.argv[1], encoding="utf-8"))
except Exception as exc:
    print(f"FAIL C5 gap_probe=unreadable({type(exc).__name__}) threshold=spell.media_icon OK,no new MISSING")
    raise SystemExit(0)
matrix = report.get("matrix") or {}
statuses = sorted({c.get("status") for k in matrix for c in matrix[k].values()})
missing = set(report.get("missing") or [])
baseline_missing = {"item.media_model", "npc.media_model"}
spell_icon = ((matrix.get("spell") or {}).get("media_icon") or {}).get("status")
ok = (
    set(statuses) <= {"OK", "MISSING", "N-A"}
    and spell_icon == "OK"
    and missing <= baseline_missing
)
print(
    f"{'PASS' if ok else 'FAIL'} C5 "
    f"spell_media_icon={spell_icon},missing={','.join(sorted(missing)) or 'none'},"
    f"statuses={','.join(statuses)} "
    f"threshold=spell.media_icon OK,no MISSING beyond pre-existing sampled-model misses"
)
PY
)"
echo "$C5_LINE"
if [[ "$C5_LINE" == FAIL* ]]; then
  OVERALL=1
fi

# C6: diff scope — only the named files, no art, diff --check clean ---------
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
    "toolkit/tests/test_spell_icon.py",
    "toolkit/tests/test_coverage_dashboard.py",
    "toolkit/tests/test_notthott.py",
    "toolkit/tests/test_spell_tooltip.py",
    "scripts/verify_spell_icon.sh",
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

# C7: full unit suite (touched + all) + openapi.json matches openapi.yaml ---
UNIT_LOG="$TMPDIR_WORK/unittest.log"
UNIT_OK=1
if ! (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest discover -s tests -p 'test_*.py') >"$UNIT_LOG" 2>&1; then
  UNIT_OK=0
  tail -n 30 "$UNIT_LOG" >&2 || true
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
  echo "PASS C7 unittest=OK,${RAN_UNIT},openapi_json_yaml=$OA_OK threshold=all green,openapi.json matches yaml"
else
  echo "FAIL C7 unittest=$([[ "$UNIT_OK" -eq 1 ]] && echo OK || echo FAILED),${RAN_UNIT},openapi_json_yaml=$OA_OK threshold=all green,openapi.json matches yaml"
  OVERALL=1
fi

exit "$OVERALL"
