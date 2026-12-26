#!/usr/bin/env bash
# verify_coverage_icons_truth.sh — /coverage icons truth check (S2).
#
# Checks GET $BASE/coverage HTML for:
#   C1: Serving layers row icons_sidecar is "available" (and never "not_wired").
#   C2: item.media_icon, spell.media_icon and item_set.media_icon cells are ok.
#   C3: The false "record pages render no icon tile" missing reason is absent.
#
# Usage: scripts/verify_coverage_icons_truth.sh [BASE]
#        BASE defaults to http://127.0.0.1:8124.
# Prints one PASS|FAIL <criterion> <measured> <threshold> line per criterion and
# exits 0 only when every criterion passes.
set -u

BASE="${1:-http://127.0.0.1:8124}"
BASE="${BASE%/}"

python3 - "$BASE" <<'PY'
import re
import sys
import urllib.request

base = sys.argv[1]
try:
    with urllib.request.urlopen(base + "/coverage", timeout=30) as resp:
        html = resp.read().decode("utf-8", errors="replace")
except Exception as exc:
    print(f"FAIL C0 fetch_coverage error={type(exc).__name__} threshold=HTTP_200")
    sys.exit(1)

overall = 0

# C1: icons_sidecar KV row
m = re.search(
    r"<tr[^>]*>\s*<th[^>]*>\s*icons_sidecar\s*</th>\s*<td[^>]*>([^<]*)</td>\s*</tr>",
    html,
)
row_val = m.group(1).strip() if m else "row_missing"
c1 = row_val == "available" and (not m or "not_wired" not in m.group(0))
print(
    f"{'PASS' if c1 else 'FAIL'} C1_icons_sidecar_available "
    f"measured={row_val} threshold=available_no_not_wired"
)
overall |= 0 if c1 else 1

# C2: media_icon matrix cells for item, spell, item_set
statuses = {}
for kind in ("item", "spell", "item_set"):
    cm = re.search(
        rf'data-cell="{re.escape(kind)}\.media_icon"\s+data-status="([^"]+)"',
        html,
    )
    statuses[kind] = cm.group(1) if cm else "absent"
ok_count = sum(1 for v in statuses.values() if v == "ok")
c2 = ok_count == 3
measured2 = ",".join(f"{k}={v}" for k, v in statuses.items())
print(
    f"{'PASS' if c2 else 'FAIL'} C2_media_icon_cells_ok "
    f"measured={measured2} threshold=all_3_ok"
)
overall |= 0 if c2 else 1

# C3: false missing reason absent everywhere (and none of the 3 cells missing for it)
false_reason = "record pages render no icon tile"
hits = html.count(false_reason)
ref_false = sum(
    1
    for ref in ("item.media_icon", "spell.media_icon", "item_set.media_icon")
    if re.search(rf"{re.escape(ref)}.{0,600}{re.escape(false_reason)}", html, re.S)
)
c3 = hits == 0 and ref_false == 0
print(
    f"{'PASS' if c3 else 'FAIL'} C3_no_false_missing_reason "
    f"measured=reason_hits={hits},cell_hits={ref_false} threshold=0_hits"
)
overall |= 0 if c3 else 1

sys.exit(1 if overall else 0)
PY
