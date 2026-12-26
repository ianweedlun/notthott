#!/usr/bin/env bash
# verify_coverage_maps_truth.sh — Verify /coverage media_map cells and legend
# agree with live NPC/object/quest maps and dungeon entrance maps (issue #293).
#
# Model asserted here (matches head/internal/surfaces/coverage/coverage.go):
#   - npc.media_map, object.media_map, quest.media_map and dungeon.media_map are
#     status=ok when qualifying data is present (SQL world:questie verified zone-%
#     points; quest giver/finisher NPC points; dungeon Entrance map on exterior
#     zone art — interior dungeon floor maps are explicitly not yet surfaced).
#   - item.media_map and spell.media_map are status=ok: item source NPC maps
#     and spell trainer maps render with world:questie positions (honest note
#     when an item/spell has 0 positioned sources/trainers).
#
# Usage: scripts/verify_coverage_maps_truth.sh [BASE]
#        BASE defaults to $BASE env or http://127.0.0.1:8124.
# Prints one PASS|FAIL <criterion> <measured> <threshold> line per criterion and
# exits 0 only when every criterion passes. Never starts or touches a server.
set -uo pipefail

BASE="${1:-${BASE:-http://127.0.0.1:8124}}"
BASE="${BASE%/}"

python3 - "$BASE" <<'PY'
import re
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

base = sys.argv[1]
failures = 0


def report(ok, name, measured, threshold):
    global failures
    if not ok:
        failures += 1
    m = str(measured).replace("\n", " ").replace(" ", "_")[:240]
    t = str(threshold).replace("\n", " ").replace(" ", "_")
    print(f"{'PASS' if ok else 'FAIL'} {name} {m} {t}")


def fetch(path):
    try:
        with urllib.request.urlopen(base + path, timeout=60) as r:
            return r.status, r.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        return e.code, ""
    except Exception as e:
        return 0, f"error={type(e).__name__}:{e}"


class TableRowParser(HTMLParser):
    """Collects <tr> rows as (raw_html, joined_text) plus surface definition text."""

    def __init__(self):
        super().__init__()
        self.in_tr = False
        self.tr_parts = []
        self.tr_text = []
        self.rows = []
        self.in_defs = False
        self.defs_text = []

    def handle_starttag(self, tag, attrs):
        if tag == "tr" and not self.in_tr:
            self.in_tr = True
            self.tr_parts = []
            self.tr_text = []
        elif self.in_tr:
            self.tr_parts.append(self.get_starttag_text() or "<tr>")
        if tag == "section" and dict(attrs).get("aria-label") == "Surface definitions":
            self.in_defs = True

    def handle_endtag(self, tag):
        if tag == "tr" and self.in_tr:
            self.in_tr = False
            self.rows.append((" ".join(self.tr_parts), " ".join(self.tr_text)))
        elif tag == "section" and self.in_defs:
            self.in_defs = False
        if self.in_tr:
            self.tr_parts.append(f"</{tag}>")

    def handle_data(self, data):
        if self.in_tr:
            self.tr_parts.append(data)
            s = data.strip()
            if s:
                self.tr_text.append(s)
        if self.in_defs:
            s = data.strip()
            if s:
                self.defs_text.append(s)


st, html = fetch("/coverage")
report(st == 200, "C0_coverage_http_200", f"status={st}", "status=200")
if st != 200:
    sys.exit(1)

parser = TableRowParser()
parser.feed(html)
cells = {}
for m in re.finditer(r'data-cell="([^"]+)" data-status="([^"]+)" data-disposition="([^"]*)"', html):
    cells[m.group(1)] = (m.group(2), m.group(3))


def row_for(ref):
    found = [txt for raw, txt in parser.rows if ref in txt]
    return " | ".join(found) if found else ""


# C1: npc/object/quest media_map cells ok; detail rows not missing with 0-qualifying
# or no qualifying map data; quest never planned slice D1-6.
c1_details = []
c1_ok = True
for kind in ("npc", "object", "quest"):
    ref = f"{kind}.media_map"
    st_code, disp = cells.get(ref, ("absent", ""))
    rtxt = row_for(ref)
    false_missing = (
        ("qualifying rows: 0" in rtxt or "no qualifying map data" in rtxt)
        and ("missing" in rtxt)
    )
    stale_d16 = kind == "quest" and "planned slice D1-6" in rtxt
    row_ok = st_code == "ok" and disp == "" and not false_missing and not stale_d16 and rtxt == ""
    if not row_ok:
        c1_ok = False
    c1_details.append(f"{ref}=status:{st_code}/disp:{disp or '-'},false_missing:{int(false_missing)},d16:{int(stale_d16)}")
report(c1_ok, "C1_npc_object_quest_maps_truthful_ok", ";".join(c1_details), "all_status_ok_no_false_missing_no_D1-6")

# C2: dungeon.media_map reflects live entrance maps on exterior zone art, not
# bare held D1-5, and legend explicitly names Entrance maps + interior caveat.
dst_code, ddisp = cells.get("dungeon.media_map", ("absent", ""))
drow = row_for("dungeon.media_map")
bare_d15 = "held: planned slice D1-5 (dungeon map)" in html or "planned slice D1-5" in drow
legend_map = ""
m = re.search(r"Media:\s*map\s*</th>\s*<td[^>]*>(.*?)</td>", html, re.S)
if m:
    legend_map = re.sub(r"<[^>]+>", "", m.group(1))
entrance_noted = "Entrance map" in legend_map and "exterior zone art" in legend_map and "interior dungeon" in legend_map
c2_ok = dst_code == "ok" and ddisp == "" and not bare_d15 and "dungeon.media_map" not in row_for("dungeon.media_map") and entrance_noted
report(
    c2_ok,
    "C2_dungeon_entrance_map_truthful",
    f"status={dst_code},disp={ddisp or '-'},bare_d15={int(bare_d15)},legend_entrance_noted={int(entrance_noted)}",
    "status=ok,bare_d15=0,legend_entrance_noted=1",
)

# C3: item.media_map and spell.media_map are live ok (source/trainer maps with
# world:questie positions), disposition empty, legend consistent (not held).
c3_details = []
c3_ok = True
for kind in ("item", "spell"):
    ref = f"{kind}.media_map"
    st_code, disp = cells.get(ref, ("absent", ""))
    stale_held = "planned slice D1-7" in html or "planned slice D1-3" in html
    legend_ok = ("item source maps" in legend_map and "spell trainer maps" in legend_map
                 and "item (source map)" not in legend_map and "spell (trainer map)" not in legend_map)
    ok = st_code == "ok" and disp == "" and not stale_held and legend_ok
    if not ok:
        c3_ok = False
    c3_details.append(f"{ref}=status:{st_code}/disp:{disp or '-'},stale_held:{int(stale_held)},legend_ok:{int(legend_ok)}")
report(c3_ok, "C3_item_spell_maps_live_ok", ";".join(c3_details), "item=ok,spell=ok,legend_live_no_held")

# C4: cross-check live record pages on the same BASE render real /map-art/ images.
for path in ("/npcs/1213", "/quests/65", "/dungeons/36"):
    pst, phtml = fetch(path)
    imgs = re.findall(r'(?:src|data-src)="/map-art/[^"]+\.png"', phtml)
    c4_ok = pst == 200 and len(imgs) > 0
    report(c4_ok, f"C4_live_page_map_art_{path}", f"status={pst},map_art_imgs={len(imgs)}", "status=200,map_art_imgs>=1")

sys.exit(1 if failures else 0)
PY
