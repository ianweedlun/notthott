#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${1:-${BASE_URL:-http://127.0.0.1:8000}}"
BASE_URL="${BASE_URL%/}"

python3 - "$BASE_URL" <<'PY'
import json
import re
import sys
import urllib.request

base = sys.argv[1]

def get_json(path):
    with urllib.request.urlopen(base + path, timeout=10) as r:
        assert r.status == 200, (path, r.status)
        return json.loads(r.read().decode("utf-8"))

def get_text(path):
    with urllib.request.urlopen(base + path, timeout=10) as r:
        assert r.status == 200, (path, r.status)
        return r.read().decode("utf-8")

# RED-2: dungeon 109 annot:cjber
d109 = get_json("/api/v1/dungeons/109")
for k in ("entrance", "dungeon_zones"):
    got = d109["provenance"][k]["layer"]
    assert got == "annot:cjber", f"dungeon 109 {k} layer={got!r}, want 'annot:cjber'"
    assert got in d109["layers"], f"dungeon 109 {k} layer {got!r} missing from layers {d109['layers']}"

# RED-2: trainer 927 annot:cjber
t927 = get_json("/api/v1/trainers/927")
got_t = t927["provenance"]["annotation"]["layer"]
assert got_t == "annot:cjber", f"trainer 927 annotation layer={got_t!r}, want 'annot:cjber'"
assert got_t in t927["layers"], f"trainer 927 layer {got_t!r} missing from layers {t927['layers']}"

# RED-2: zone 44 oracle:zone_levels
z44 = get_json("/api/v1/zones/44")
got_z = z44["provenance"]["level_range"]["layer"]
assert got_z == "oracle:zone_levels", f"zone 44 level_range layer={got_z!r}, want 'oracle:zone_levels'"
assert got_z in z44["layers"], f"zone 44 layer {got_z!r} missing from layers {z44['layers']}"

# RED-3: /quests/1014 renders [Seal of Sylvanas] -> /items/6414 (200), zero /items/0
q1014 = get_text("/quests/1014")
assert "/items/0" not in q1014 and "[Item 0]" not in q1014, "quest 1014 still renders [Item 0] / /items/0"
assert "/items/6414" in q1014 and "[Seal of Sylvanas]" in q1014, "quest 1014 missing [Seal of Sylvanas] -> /items/6414"
with urllib.request.urlopen(base + "/items/6414", timeout=10) as r:
    assert r.status == 200, f"/items/6414 status={r.status}"

print("PASS: Q1R2 RED-2 + RED-3 verified against", base)
PY
