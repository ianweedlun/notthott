#!/usr/bin/env bash
# Verify contract for t_7452e0b4: browse list icons on /items and /spells.
#
# Starts a fresh probe server from this candidate tree against the pinned DE
# data + /home/ian/notthott-icons sidecar and asserts:
#   C1: First-page /items and /spells rows carry .ric icon tiles, loading="lazy",
#       non-empty alt text, 200 image/png sidecar URLs, zero empty-src <img>,
#       and reports the measured first-page absent-rate for each kind.
#   C2: Placeholder cases (FDID 0 and sidecar-absent PNG) render
#       data-icon-state="placeholder" with NO <img> element.
#   C3: Filtering + pagination preserve icon rendering (/items?quality=2, page=2).
#   C4: Density budget gate (scripts/density_budget.py) passes and /items + /spells
#       word counts are reported.
# Exits 0 only when every criterion passes; one
# `PASS|FAIL <criterion> <measured> <threshold>` line per criterion.
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
WORLD_DB="${WORLD_DB:-/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
VENV_PY="${VENV_PY:-/home/ian/projects/notthott/toolkit/.venv/bin/python}"
if [[ ! -x "$VENV_PY" ]]; then
  VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
fi

TMPDIR_WORK="$(mktemp -d /tmp/verify-browse-icons.XXXXXX)"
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

"$VENV_PY" - "$PORT" "$CLIENT_DB" "$ICONS_DIR" <<'PY' || OVERALL=1
import re
import sqlite3
import sys
import urllib.error
import urllib.request
from pathlib import Path

port = int(sys.argv[1])
client_db = sys.argv[2]
icons_dir = Path(sys.argv[3])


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


def inspect_browse(path):
    body = get_text(path)
    rows = re.findall(r'<li><a class="srow" href="([^"]+)">(.*?)</a></li>', body, re.DOTALL)
    empty_src = ('src=""' in body) or ("src=''" in body)
    img_rows = 0
    ph_rows = 0
    lazy_ok = True
    alt_ok = True
    sample_src = None
    for _href, inner in rows:
        if 'data-icon-state="image"' in inner:
            img_rows += 1
            m = re.search(r'<img src="(/icons/\d+\.png)" alt="([^"]*)"([^>]*)>', inner)
            if not m:
                lazy_ok = False
                alt_ok = False
            else:
                if sample_src is None:
                    sample_src = m.group(1)
                if 'loading="lazy"' not in m.group(3):
                    lazy_ok = False
                if not m.group(2):
                    alt_ok = False
        elif 'data-icon-state="placeholder"' in inner:
            ph_rows += 1
            if "<img" in inner:
                lazy_ok = False
    return {
        "total": len(rows),
        "img": img_rows,
        "ph": ph_rows,
        "empty_src": empty_src,
        "lazy_ok": lazy_ok,
        "alt_ok": alt_ok,
        "sample_src": sample_src,
        "body": body,
    }


items1 = inspect_browse("/items")
spells1 = inspect_browse("/spells")
ist, itype = get_status(items1["sample_src"]) if items1["sample_src"] else (0, None)
sst, stype = get_status(spells1["sample_src"]) if spells1["sample_src"] else (0, None)

c1_ok = (
    items1["total"] == 50
    and items1["img"] + items1["ph"] == 50
    and items1["img"] > 0
    and not items1["empty_src"]
    and items1["lazy_ok"]
    and items1["alt_ok"]
    and ist == 200 and itype == "image/png"
    and spells1["total"] == 50
    and spells1["img"] + spells1["ph"] == 50
    and spells1["img"] > 0
    and not spells1["empty_src"]
    and spells1["lazy_ok"]
    and spells1["alt_ok"]
    and sst == 200 and stype == "image/png"
)
i_absent_pct = (items1["ph"] / items1["total"] * 100.0) if items1["total"] else 0.0
s_absent_pct = (spells1["ph"] / spells1["total"] * 100.0) if spells1["total"] else 0.0
print(
    f"{'PASS' if c1_ok else 'FAIL'} C1 "
    f"items={items1['img']}/{items1['total']}_absent={items1['ph']}({i_absent_pct:.1f}%),"
    f"spells={spells1['img']}/{spells1['total']}_absent={spells1['ph']}({s_absent_pct:.1f}%),"
    f"png_status={ist}/{sst} "
    f"threshold=50_rows_each,lazy+alt,200_png,no_empty_src"
)

# C2: Placeholder case — verify FDID 0 / absent PNG rows render placeholder and no <img>.
# Find a spell with FDID 0 or absent PNG on its filtered/alphabetical page, plus item placeholder on page 1.
conn = sqlite3.connect(f"file:{client_db}?mode=ro", uri=True)
# Check item page 1 already has >= 1 placeholder (or check slot=0), and find an absent-PNG spell.
ph_item_ok = items1["ph"] >= 1
# Spell 454 has FDID 0; find its name to check its alphabetical neighborhood or check /spells?page=...
# Even simpler: verify /items?page=1 placeholder row has no <img> and check a spell with absent PNG
# by locating its page in Spell order.
spell_order = [
    int(r[0]) for r in conn.execute(
        "SELECT s.ID FROM Spell s LEFT JOIN SpellName n ON n.ID = s.ID "
        "ORDER BY (COALESCE(n.Name_lang, '') = '') ASC, lower(COALESCE(n.Name_lang, '')) ASC, s.ID ASC"
    )
]
conn.close()
page_454 = (spell_order.index(454) // 50) + 1
sp_454_body = get_text(f"/spells?page={page_454}")
m454 = re.search(r'<li><a class="srow" href="/spells/454">(.*?)</a></li>', sp_454_body, re.DOTALL)
ph_spell_zero_ok = bool(m454 and 'data-icon-state="placeholder"' in m454.group(1) and "<img" not in m454.group(1))

page_431567 = (spell_order.index(431567) // 50) + 1
sp_431567_body = get_text(f"/spells?page={page_431567}")
m431567 = re.search(r'<li><a class="srow" href="/spells/431567">(.*?)</a></li>', sp_431567_body, re.DOTALL)
ph_spell_missing_ok = bool(m431567 and 'data-icon-state="placeholder"' in m431567.group(1) and "<img" not in m431567.group(1))

c2_ok = ph_item_ok and ph_spell_zero_ok and ph_spell_missing_ok
print(
    f"{'PASS' if c2_ok else 'FAIL'} C2 "
    f"item_p1_ph={items1['ph']},spell454_zero_ph={ph_spell_zero_ok},spell431567_absent_ph={ph_spell_missing_ok} "
    f"threshold=placeholder_with_no_img_for_zero_and_absent_png"
)

# C3: Filtering + pagination preserve icon rendering.
items_f = inspect_browse("/items?quality=2")
items_p2 = inspect_browse("/items?page=2")
spells_p2 = inspect_browse("/spells?page=2")
c3_ok = (
    items_f["total"] == 50 and items_f["img"] > 0 and not items_f["empty_src"]
    and items_p2["total"] == 50 and items_p2["img"] > 0 and not items_p2["empty_src"]
    and spells_p2["total"] == 50 and spells_p2["img"] > 0 and not spells_p2["empty_src"]
)
print(
    f"{'PASS' if c3_ok else 'FAIL'} C3 "
    f"items_q2={items_f['img']}/{items_f['total']},items_p2={items_p2['img']}/{items_p2['total']},"
    f"spells_p2={spells_p2['img']}/{spells_p2['total']} "
    f"threshold=filter_and_pagination_preserve_icons"
)

if not (c1_ok and c2_ok and c3_ok):
    sys.exit(1)
PY

# C4: Density budget check — regression/guard routes in density-budget.json +
# /items and /spells Method M word counts (icons add 0 words over origin/main).
DENSITY_SUMMARY="$(PYTHONPATH="$REPO_ROOT/toolkit/scripts" "$VENV_PY" - "$PORT" "$REPO_ROOT/toolkit/density-budget.json" "$REPO_ROOT/toolkit/scripts/density_budget.py" <<'PY'
import json, subprocess, sys, urllib.request
from density_budget import measure_html

port = int(sys.argv[1])
budget_path = sys.argv[2]
script_path = sys.argv[3]
budget = json.loads(open(budget_path, encoding="utf-8").read())
reg_routes = [r["route"] for r in budget["routes"] if r.get("gate_type") in ("regression", "guard")]
cmd = [sys.executable, script_path, "--base", f"http://127.0.0.1:{port}", "--budget", budget_path]
for rt in reg_routes:
    cmd.extend(["--route", rt])
proc = subprocess.run(cmd, capture_output=True, text=True)

res = {}
for route in ("/items", "/spells"):
    with urllib.request.urlopen(f"http://127.0.0.1:{port}{route}", timeout=30) as r:
        res[route] = measure_html(r.read().decode("utf-8"))
it, sp = res["/items"], res["/spells"]
print(f"budget_rc={proc.returncode},items_reading={it['reading']}/dom={it['dom']},spells_reading={sp['reading']}/dom={sp['dom']}")
if proc.returncode != 0 or it["reading"] > 954 or sp["reading"] > 418:
    if proc.returncode != 0:
        print(proc.stdout, file=sys.stderr)
        print(proc.stderr, file=sys.stderr)
    sys.exit(1)
PY
)" && C4_OK=1 || C4_OK=0
if [[ "$C4_OK" -eq 1 ]]; then
  echo "PASS C4 $DENSITY_SUMMARY threshold=budget_rc=0,items<=954,spells<=418"
else
  echo "FAIL C4 $DENSITY_SUMMARY threshold=budget_rc=0,items<=954,spells<=418"
  OVERALL=1
fi

exit "$OVERALL"
