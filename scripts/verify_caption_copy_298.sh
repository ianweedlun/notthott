#!/usr/bin/env bash
# verify_caption_copy_298.sh — Verify #298 caption copy on live record pages:
# NPC primary map uses singular "zone point" when there is 1 zone point (never
# "1 verified zone points"), and item source map per-map caption labels its
# denominator as zone-scoped ("positioned source NPCs in this zone").
#
# Usage: scripts/verify_caption_copy_298.sh [BASE]
#        BASE defaults to positional arg 1, $BASE env, or http://127.0.0.1:8124.
# Prints one PASS|FAIL <criterion> <measured> <threshold> line per criterion and
# exits 0 only when every criterion passes. Never starts or touches a server.
set -uo pipefail

BASE="${1:-${BASE:-http://127.0.0.1:8124}}"
BASE="${BASE%/}"

python3 - "$BASE" <<'PY'
import re
import sys
import urllib.request

base = sys.argv[1]
failures = 0


def report(ok, name, measured, threshold):
    global failures
    tag = "PASS" if ok else "FAIL"
    if not ok:
        failures += 1
    m = str(measured).replace("\n", " ").replace(" ", "_")
    t = str(threshold).replace("\n", " ").replace(" ", "_")
    print(f"{tag} {name} {m} {t}")


def fetch(path):
    try:
        with urllib.request.urlopen(base + path, timeout=20) as r:
            return r.status, r.read().decode("utf-8", "replace")
    except Exception as e:
        return 0, str(e)


st, npc_html = fetch("/npcs/1213")
caps = re.findall(r"<figcaption[^>]*>(.*?)</figcaption>", npc_html, re.S)
loc_cap = next((c for c in caps if "verified zone point" in c), "")
report(
    st == 200 and "1 pin for 1 verified zone point here (1 total)" in loc_cap and "1 verified zone points here" not in loc_cap,
    "npc1213_singular_point_caption",
    f"st={st},caption={loc_cap.strip()[:120]!r}",
    "1_pin_for_1_verified_zone_point_here_(1_total)",
)

st, item_html = fetch("/items/2589")
icaps = re.findall(r"<figcaption[^>]*>(.*?)</figcaption>", item_html, re.S)
in_zone = [c.strip() for c in icaps if "positioned source NPCs in this zone" in c]
old_form = [c.strip() for c in icaps if re.search(r"positioned source NPCs \(", c)]
report(
    st == 200 and len(in_zone) >= 1 and not old_form,
    "item2589_zone_scoped_denominator_caption",
    f"st={st},matched={len(in_zone)},sample={in_zone[0][:120] if in_zone else ''!r}",
    ">=1_caption_with_'in_this_zone'_and_0_old_form",
)

sys.exit(1 if failures else 0)
PY
