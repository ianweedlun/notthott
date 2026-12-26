#!/usr/bin/env bash
# verify_zone_map_spawn_layers.sh — Verify world:questie NPC/object spawn layers
# and SSR map_layers filters on /zones/{id} maps.
#
# Usage: scripts/verify_zone_map_spawn_layers.sh [BASE]
#   BASE defaults to $BASE env or http://127.0.0.1:8124.
# GET-only against BASE (safe against prod). Optional read-only psql cross-check
# when psql and NOTTHOTT_DSN (default oracle_v2_2b1030a5) are reachable.
# Prints PASS|FAIL <criterion> <measured> <threshold> lines; exit 0 iff all pass.
set -uo pipefail

BASE="${1:-${BASE:-http://127.0.0.1:8124}}"
BASE="${BASE%/}"
DSN="${NOTTHOTT_DSN:-dbname=oracle_v2_2b1030a5 user=notthott host=/var/run/postgresql}"

PSQL_OK=0
if command -v psql >/dev/null 2>&1; then
  if psql "$DSN" -Atc "SELECT 1" >/dev/null 2>&1; then
    PSQL_OK=1
  fi
fi

PSQL_TMP=""
cleanup() {
  [[ -n "$PSQL_TMP" ]] && rm -f "$PSQL_TMP"
}
trap cleanup EXIT

if [[ "$PSQL_OK" -eq 1 ]]; then
  PSQL_TMP="$(mktemp)"
  if ! psql "$DSN" -At -F $'\t' -c "SELECT entity_id, value_json FROM statements WHERE kind='npc_spawn' AND property='points' AND layer='world:questie'" > "$PSQL_TMP" 2>/dev/null || [[ ! -s "$PSQL_TMP" ]]; then
    PSQL_OK=0
  fi
fi

python3 - "$BASE" "$PSQL_OK" "$PSQL_TMP" <<'PY'
import json
import math
import re
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
PSQL_OK = sys.argv[2] == "1" and bool(sys.argv[3])
PSQL_RAW = open(sys.argv[3], encoding="utf-8").read() if PSQL_OK else ""

failures = []


def report(ok, name, measured, threshold):
    m = str(measured).replace("\n", " ")
    t = str(threshold).replace("\n", " ")
    print(f"{'PASS' if ok else 'FAIL'} {name} {m} {t}", flush=True)
    if not ok:
        failures.append(name)


def fetch(path):
    try:
        req = urllib.request.Request(BASE + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", "replace")
    except Exception as e:
        return 0, f"error={type(e).__name__}:{e}"


def cls_has(attrs, token):
    return token in dict(attrs).get("class", "").split()


class MapParser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.links = []          # list of dicts: href, kind, circle attrs
        self.zone_pin_count = 0
        self.section_rows = []   # list of list-of-td-text
        self.viewbox = None
        self._cur = None
        self._in_sec = 0
        self._in_tbody = 0
        self._in_tr = False
        self._in_td = False
        self._td_buf = []
        self._tr_cells = []

    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if tag == "svg" and self.viewbox is None and d.get("viewbox"):
            self.viewbox = [float(v) for v in d["viewbox"].split()]
        if tag == "a":
            if cls_has(attrs, "zone-pin"):
                self.zone_pin_count += 1
            if cls_has(attrs, "zone-spawn-pin"):
                self._cur = {"href": d.get("href", ""), "kind": d.get("data-pin-kind", ""), "circle": None}
                self.links.append(self._cur)
        elif tag == "circle" and self._cur is not None and self._cur["circle"] is None:
            self._cur["circle"] = d
        if tag == "section" and d.get("data-section") == "zone-spawn-pins":
            self._in_sec += 1
        elif self._in_sec and tag == "tbody":
            self._in_tbody += 1
        elif self._in_tbody and tag == "tr":
            self._in_tr = True
            self._tr_cells = []
        elif self._in_tr and tag == "td":
            self._in_td = True
            self._td_buf = []

    def handle_endtag(self, tag):
        if tag == "a":
            self._cur = None
        elif tag == "td" and self._in_td:
            self._tr_cells.append("".join(self._td_buf).strip())
            self._in_td = False
        elif tag == "tr" and self._in_tr:
            self.section_rows.append(self._tr_cells)
            self._in_tr = False
        elif tag == "tbody" and self._in_tbody:
            self._in_tbody -= 1
        elif tag == "section" and self._in_sec:
            self._in_sec -= 1

    def handle_data(self, data):
        if self._in_td:
            self._td_buf.append(data)


def parse_map(html):
    p = MapParser()
    p.feed(html)
    return p


st, html = fetch("/zones/40")
mp = parse_map(html)
links = mp.links
rows = mp.section_rows

m_cap = re.search(r"Map layers:[^<]*?—\s*(\d+)\s+of\s+(\d+)\s+distinct", html)
cap_drawn = int(m_cap.group(1)) if m_cap else -1
cap_total = int(m_cap.group(2)) if m_cap else -1
m_sum = re.search(r"Showing\s+(\d+)\s+of\s+(\d+)\s+distinct\s+NPC\s+records\s+with\s+world:questie\s+spawn\s+points", html)
sum_drawn = int(m_sum.group(1)) if m_sum else -1

report(
    st == 200 and len(links) > 0 and len(links) == len(rows) == cap_drawn == sum_drawn,
    "zone40_default_pins_rows_caption_parity",
    f"status={st} links={len(links)} tbody_rows={len(rows)} map_caption_drawn={cap_drawn} summary_drawn={sum_drawn}",
    "200 links>0 links==tbody_rows==map_caption_drawn==summary_drawn",
)

# Coordinate checks: data-x-pct/data-y-pct match table cells byte-for-byte, in
# [0,100], and cx/cy sit inside viewBox at matching relative position (<=1%).
coord_mismatch = 0
for i, lk in enumerate(links):
    c = lk["circle"] or {}
    xp, yp = c.get("data-x-pct", ""), c.get("data-y-pct", "")
    try:
        xpf, ypf = float(xp), float(yp)
        cx, cy = float(c.get("cx", "nan")), float(c.get("cy", "nan"))
    except ValueError:
        coord_mismatch += 1
        continue
    if not (0 <= xpf <= 100 and 0 <= ypf <= 100):
        coord_mismatch += 1
    if mp.viewbox and (cx < 0 or cy < 0 or cx > mp.viewbox[2] or cy > mp.viewbox[3]):
        coord_mismatch += 1
    if mp.viewbox:
        if abs(cx / mp.viewbox[2] * 100 - xpf) > 1.0 or abs(cy / mp.viewbox[3] * 100 - ypf) > 1.0:
            coord_mismatch += 1
    if i >= len(rows) or len(rows[i]) < 4 or rows[i][2] != xp or rows[i][3] != yp:
        coord_mismatch += 1

report(
    len(links) > 0 and coord_mismatch == 0,
    "zone40_circle_coords_match_table_and_viewbox",
    f"checked={len(links)} mismatches={coord_mismatch} viewBox={mp.viewbox}",
    "mismatches=0 (byte-exact data-pct==cells, 0..100, cx/cy within 1%)",
)

# Optional psql ground-truth cross-check on zone 40 NPC spawn points.
if PSQL_OK:
    valid_by_id = {}
    for line in PSQL_RAW.splitlines():
        parts = line.split("\t", 1)
        if len(parts) != 2:
            continue
        eid, raw = parts
        try:
            entries = json.loads(raw)
        except Exception:
            continue
        if not isinstance(entries, list):
            continue
        for e in entries:
            if not isinstance(e, dict) or str(e.get("map")) != "40":
                continue
            x, y = e.get("x"), e.get("y")
            if isinstance(x, (int, float)) and isinstance(y, (int, float)) and 0 <= x <= 100 and 0 <= y <= 100:
                valid_by_id.setdefault(eid, []).append((round(float(x), 2), round(float(y), 2)))
    sql_distinct = len(valid_by_id)
    npc_plotted = [lk for lk in links if lk["kind"] == "npc" and re.fullmatch(r"/npcs/(\d+)", lk["href"])]
    bad_pts = 0
    for lk in npc_plotted:
        eid = lk["href"].rsplit("/", 1)[1]
        c = lk["circle"] or {}
        pair = (round(float(c.get("data-x-pct", -999)), 2), round(float(c.get("data-y-pct", -999)), 2))
        if eid not in valid_by_id or pair not in valid_by_id[eid]:
            bad_pts += 1
    report(
        sql_distinct > 0 and len(npc_plotted) >= 10 and bad_pts == 0 and cap_total == sql_distinct,
        "psql_zone40_npc_point_membership",
        f"sql_distinct={sql_distinct} cap_total={cap_total} plotted_checked={len(npc_plotted)} nonmember_points={bad_pts}",
        "sql_distinct==cap_total, >=10 plotted, all plotted (x,y) in NPC SQL valid map=40 points",
    )
else:
    report(True, "psql_zone40_crosscheck_optional", "psql_not_available_or_unreachable", "optional: HTTP consistency checks still required")

# Layer filter checks.
st_none, b_none = fetch("/zones/40?map_layers=none")
m_none = parse_map(b_none)
report(
    st_none == 200 and len(m_none.links) == 0 and m_none.zone_pin_count == mp.zone_pin_count and "spawn layers off" in b_none,
    "map_layers_none_zero_spawns_base_pins_kept",
    f"status={st_none} spawn_links={len(m_none.links)} base_pins={m_none.zone_pin_count} default_base_pins={mp.zone_pin_count} off_caption={'spawn layers off' in b_none}",
    "200 spawn_links=0 base_pins==default off_caption",
)

st_obj, b_obj = fetch("/zones/40?map_layers=object")
m_obj = parse_map(b_obj)
obj_bad = sum(1 for lk in m_obj.links if lk["kind"] != "object" or not lk["href"].startswith("/objects/"))
report(
    st_obj == 200 and len(m_obj.links) > 0 and obj_bad == 0,
    "map_layers_object_only_object_pins",
    f"status={st_obj} object_links={len(m_obj.links)} wrong_kind_or_href={obj_bad}",
    "200 links>0 wrong_kind_or_href=0 (/objects/ hrefs)",
)

st_both, b_both = fetch("/zones/40?map_layers=both")
m_both = parse_map(b_both)
n_npc_both = sum(1 for lk in m_both.links if lk["kind"] == "npc")
n_obj_both = sum(1 for lk in m_both.links if lk["kind"] == "object")
report(
    st_both == 200 and n_npc_both > 0 and n_obj_both > 0 and len(m_both.links) == len(m_both.section_rows),
    "map_layers_both_includes_npc_and_object",
    f"status={st_both} npc={n_npc_both} object={n_obj_both} rows={len(m_both.section_rows)} links={len(m_both.links)}",
    "200 npc>0 object>0 links==rows",
)

# Sample href liveness: up to 8 NPC hrefs and 5 object hrefs.
npc_hrefs = []
for lk in m_both.links + links:
    if lk["kind"] == "npc" and lk["href"] not in npc_hrefs:
        npc_hrefs.append(lk["href"])
obj_hrefs = []
for lk in m_obj.links + m_both.links:
    if lk["kind"] == "object" and lk["href"] not in obj_hrefs:
        obj_hrefs.append(lk["href"])
sample_hrefs = npc_hrefs[:8] + obj_hrefs[:5]
bad_statuses = []
for h in sample_hrefs:
    code, _ = fetch(h)
    if code != 200:
        bad_statuses.append(f"{h}:{code}")
report(
    len(npc_hrefs[:8]) == min(8, len(npc_hrefs)) and len(sample_hrefs) >= 10 and not bad_statuses,
    "sampled_spawn_record_hrefs_200",
    f"checked={len(sample_hrefs)} (npc={min(8, len(npc_hrefs))}, obj={min(5, len(obj_hrefs))}) bad={bad_statuses or 'none'}",
    "all sampled (up to 8 npc + 5 object, >=10 total) return 200",
)

low = html.lower()
report(
    mp.zone_pin_count == m_none.zone_pin_count and "no spawn layer" not in low,
    "default_base_pins_and_pinnote_truthful",
    f"default_zone_pins={mp.zone_pin_count} none_zone_pins={m_none.zone_pin_count} claims_no_spawn_layer={'no spawn layer' in low}",
    "base zone-pin counts equal and no 'no spawn layer' claim",
)

sys.exit(1 if failures else 0)
PY
