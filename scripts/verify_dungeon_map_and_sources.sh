#!/usr/bin/env bash
# verify_dungeon_map_and_sources.sh — Verify S3 entrance map render + held
# item-source loot table on /dungeons/36 (map pin %, layer labels, honest chance).
#
# Usage:
#   bash scripts/verify_dungeon_map_and_sources.sh <BASE_URL>
#   BASE=http://127.0.0.1:PORT bash scripts/verify_dungeon_map_and_sources.sh
#
# Emits one `PASS|FAIL <criterion> <measured> <threshold>` line per criterion and
# exits 0 only when every criterion passes.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASE="${1:-${BASE:-http://127.0.0.1:8124}}"

python3 - "$BASE" "$REPO_ROOT" <<'PY'
import re
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

base = sys.argv[1].rstrip("/")
repo_root = sys.argv[2]
sys.path.insert(0, f"{repo_root}/toolkit/scripts")
from density_budget import measure_html  # noqa: E402


def get_raw(url):
    try:
        with urllib.request.urlopen(url, timeout=30) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as exc:
        body = exc.read()
        exc.close()
        return exc.code, body


class PageParser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.stack = []
        self.sections = {}          # aria-labelledby -> {"html": [...], "text": []}
        self.links = []             # (section_id, href, text)
        self.imgs = []              # (section_id, src)
        self.circles = []           # (section_id, attrs)
        self.svgs = []              # (section_id, viewBox)
        self.rows = []              # (section_id, [td texts])
        self._cur_a = None
        self._cur_a_text = []
        self._cur_row = None
        self._cur_td = None
        self._cur_td_text = []

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        sec_id = None
        for sid in reversed([s[0] for s in self.stack if s[0]]):
            sec_id = sid
            break
        if tag == "section":
            sec_id = a.get("aria-labelledby", "")
            self.sections.setdefault(sec_id, {"text": []})
        self.stack.append((sec_id if tag == "section" else (self.stack[-1][0] if self.stack else None), tag))
        active_sec = self.stack[-1][0]
        if tag == "a":
            self._cur_a = (active_sec, a.get("href", ""))
            self._cur_a_text = []
        elif tag == "img":
            self.imgs.append((active_sec, a.get("src", "")))
        elif tag == "circle":
            self.circles.append((active_sec, a))
        elif tag == "svg":
            self.svgs.append((active_sec, a.get("viewbox", a.get("viewBox", ""))))
        elif tag == "tr":
            self._cur_row = (active_sec, [])
        elif tag == "td" and self._cur_row is not None:
            self._cur_td = True
            self._cur_td_text = []

    def handle_endtag(self, tag):
        if tag == "a" and self._cur_a is not None:
            sec, href = self._cur_a
            self.links.append((sec, href, "".join(self._cur_a_text).strip()))
            self._cur_a = None
            self._cur_a_text = []
        elif tag == "td" and self._cur_td:
            if self._cur_row is not None:
                self._cur_row[1].append("".join(self._cur_td_text).strip())
            self._cur_td = None
            self._cur_td_text = []
        elif tag == "tr" and self._cur_row is not None:
            self.rows.append((self._cur_row[0], self._cur_row[1]))
            self._cur_row = None
        for i in range(len(self.stack) - 1, -1, -1):
            sec, t = self.stack[i]
            if t == tag:
                del self.stack[i]
                break

    def handle_data(self, data):
        if data.strip():
            if self.stack:
                sec = self.stack[-1][0]
                if sec in self.sections:
                    self.sections[sec]["text"].append(data.strip())
            if self._cur_a is not None:
                self._cur_a_text.append(data)
            if self._cur_td:
                self._cur_td_text.append(data)


def norm(parts):
    return re.sub(r"\s+", " ", " ".join(parts)).strip()


overall = 0


def report(ok, name, measured, threshold):
    global overall
    print(f"{'PASS' if ok else 'FAIL'} {name} {measured} {threshold}")
    if not ok:
        overall = 1


st, raw = get_raw(base + "/dungeons/36")
html_text = raw.decode("utf-8", errors="replace")
p = PageParser()
p.feed(html_text)
p.close()

map_txt = norm(p.sections.get("entrance-map-heading", {}).get("text", []))
loot_txt = norm(p.sections.get("loot-sources-heading", {}).get("text", []))
gt_txt = norm(p.sections.get("getting-there-heading", {}).get("text", []))

# C1: page 200 + Entrance map section present right with heading
report(st == 200 and bool(map_txt), "C1_entrance_map_section",
       f"status={st} has_section={bool(map_txt)}", "status=200 section_present")

# C2: /map-art/1436.png <img> present and returns HTTP 200
map_imgs = [src for sid, src in p.imgs if sid == "entrance-map-heading" and src == "/map-art/1436.png"]
art_st, art_raw = get_raw(base + "/map-art/1436.png") if map_imgs else (0, b"")
report(len(map_imgs) == 1 and art_st == 200 and len(art_raw) > 0, "C2_map_art_img_200",
       f"img_count={len(map_imgs)} http_status={art_st} bytes={len(art_raw)}",
       "img_count=1 http_status=200 bytes>0")

# C3: pin at 38.2% / 77.5% within pixel viewBox
pin_pct = None
vb_ok = False
if p.svgs and p.circles:
    _, vb = p.svgs[0]
    parts = vb.split()
    cattrs = p.circles[0][1]
    if len(parts) == 4:
        vw, vh = float(parts[2]), float(parts[3])
        cx, cy = float(cattrs.get("cx", "nan")), float(cattrs.get("cy", "nan"))
        if vw > 0 and vh > 0:
            pin_pct = (cx / vw * 100.0, cy / vh * 100.0)
            vb_ok = True
pin_ok = pin_pct is not None and abs(pin_pct[0] - 38.2) <= 0.01 and abs(pin_pct[1] - 77.5) <= 0.01
pin_m = f"pin_pct=({pin_pct[0]:.3f},{pin_pct[1]:.3f})" if pin_pct else "pin_pct=none"
report(vb_ok and pin_ok and "zone_not_recorded" in map_txt and "annot:cjber" in map_txt, "C3_map_pin_position_provenance",
       f"{pin_m} zone_gap={'zone_not_recorded' in map_txt}", "pin_pct=(38.2,77.5) zone_gap=True")

# C4: Getting there exact derived copy unchanged
want_gt = "Entrance map: [Westfall] (38.2, 77.5) on UiMap 1436 — derived from entrance UiMap (annot:cjber, build 1.60.1.71542); zone not recorded in client dungeon data."
report(want_gt in gt_txt, "C4_getting_there_unchanged",
       f"match={want_gt in gt_txt}", "match=True")

# C5: Loot table present with bracketed item links and layer labels
loot_rows = [cells for sid, cells in p.rows if sid == "loot-sources-heading" and len(cells) == 4]
item_links = [(h, t) for sid, h, t in p.links if sid == "loot-sources-heading" and h.startswith("/items/")]
npc_links = [(h, t) for sid, h, t in p.links if sid == "loot-sources-heading" and h.startswith("/npcs/")]
bracket_items = bool(item_links) and all(t.startswith("[") and t.endswith("]") for _, t in item_links)
layer_labels = ("designed · world:polestar" in loot_txt or "recorded · world:eglink" in loot_txt) and "Basis / layer" in loot_txt
report(bool(loot_rows) and bracket_items and layer_labels and len(npc_links) > 0, "C5_loot_table_links_layers",
       f"rows={len(loot_rows)} item_links={len(item_links)} bracketed={bracket_items} layer_label={layer_labels}",
       "rows>0 bracketed=True layer_label=True")

# C6: No 0% for null chance (no 0% in Chance cells; null chances say not recorded)
chance_cells = [r[2] for r in loot_rows]
zero_cells = sum(1 for c in chance_cells if c == "0%")
bad_cells = [c for c in chance_cells if c != "not recorded" and not re.fullmatch(r"\d+(\.\d+)?%", c)]
report(bool(chance_cells) and zero_cells == 0 and not bad_cells, "C6_chance_honesty",
       f"zero_pct={zero_cells} bad_cells={len(bad_cells)}", "zero_pct=0 bad_cells=0")

# C7: Caption matches rows and <=30 cap, unmatched boss excluded
m = re.search(r"Showing (\d+) of (\d+) item-source links", loot_txt)
cap_ok = bool(m) and int(m.group(1)) == len(loot_rows) and int(m.group(1)) <= 30 and int(m.group(2)) >= int(m.group(1))
no_2741 = all(h != "/npcs/2741" for h, _ in npc_links)
report(cap_ok and no_2741, "C7_loot_cap_caption_unmatched",
       f"caption={m.group(0) if m else 'none'} rendered={len(loot_rows)} npc2741={not no_2741}",
       "caption_matches_rows cap<=30 npc2741=False")

# C8: Method M reading within 800-word cap
reading = measure_html(html_text)["reading"]
report(reading <= 800, "C8_method_m_reading", f"reading={reading}", "max=800")

sys.exit(overall)
PY
