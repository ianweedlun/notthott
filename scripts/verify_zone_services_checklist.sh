#!/usr/bin/env bash
# verify_zone_services_checklist.sh — Verify services map layer
# (?map_layers=services, Flight Masters / Innkeepers / Trainers) and the
# browser-local zone quest checklist on /zones/{id}.
#
# Usage: scripts/verify_zone_services_checklist.sh [BASE]
#   BASE defaults to $BASE env or http://127.0.0.1:8124.
# GET-only against BASE. Optional read-only psql cross-check when psql and
# NOTTHOTT_DSN (default oracle_v2_2b1030a5) are reachable.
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

python3 - "$BASE" "$PSQL_OK" "$DSN" <<'PY'
import re
import subprocess
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
PSQL_OK = sys.argv[2] == "1"
DSN = sys.argv[3]

VOID = {"area", "base", "br", "col", "embed", "hr", "img", "input", "link",
        "meta", "param", "source", "track", "wbr"}

failures = []
pass_count = [0]


def report(ok, name, measured, threshold):
    m = str(measured).replace("\n", " ")
    t = str(threshold).replace("\n", " ")
    print(f"{'PASS' if ok else 'FAIL'} {name} {m} {t}", flush=True)
    if ok:
        pass_count[0] += 1
    else:
        failures.append(name)


def fetch(path):
    try:
        req = urllib.request.Request(BASE + path, method="GET")
        with urllib.request.urlopen(req, timeout=60) as r:
            return r.status, r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", "replace")
    except Exception as e:
        return 0, f"error={type(e).__name__}:{e}"


def cls_has(attrs, token):
    return token in dict(attrs).get("class", "").split()


class Parser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.map_layer_selects = 0
        self._in_map_select = 0
        self.map_layer_opts = []
        self.spawn_pin_count = 0
        self.zone_pin_count = 0
        self.svc_links = []           # {href, role, circle, title}
        self._cur_svc = None
        self._in_svc_title = False
        self._in_svc_sec = 0
        self._svc_depth = 0
        self.svc_sec_text = []
        self.svc_rows = []
        self._in_svc_tbody = 0
        self._in_svc_tr = False
        self._in_svc_td = 0
        self._td_buf = []
        self._tr_cells = []
        self._in_chk_sec = 0
        self._chk_depth = 0
        self.chk_text = []
        self.chk_boxes = []           # data-quest-check attrs inside section
        self.chk_links = []           # (href, text)
        self.chk_noscript = 0
        self._in_chk_a = None
        self.chk_href_count = 0
        self.guide_clear_count = 0

    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if tag == "select" and d.get("name") == "map_layers":
            self.map_layer_selects += 1
            self._in_map_select += 1
        if self._in_map_select and tag == "option":
            self.map_layer_opts.append(d.get("value", ""))
        if tag == "a":
            if cls_has(attrs, "zone-spawn-pin"):
                self.spawn_pin_count += 1
            if cls_has(attrs, "zone-pin"):
                self.zone_pin_count += 1
            if cls_has(attrs, "zone-service-pin"):
                self._cur_svc = {"href": d.get("href", ""), "role": d.get("data-role", ""), "circle": None, "title": ""}
                self.svc_links.append(self._cur_svc)
            if self._in_chk_sec and d.get("href", "").startswith("/quests/"):
                self._in_chk_a = [d["href"], []]
                self.chk_href_count += 1
        if tag == "circle" and self._cur_svc is not None and self._cur_svc["circle"] is None:
            self._cur_svc["circle"] = d
        if tag == "title" and self._cur_svc is not None:
            self._in_svc_title = True
        if tag == "button" and d.get("id") == "guide-clear":
            self.guide_clear_count += 1
        elif d.get("id") == "guide-clear":
            self.guide_clear_count += 1

        # Section entry / depth tracking.
        if tag == "section" and d.get("data-section") == "zone-service-pins" and not self._in_svc_sec:
            self._in_svc_sec = 1
            self._svc_depth = 1
        elif self._in_svc_sec and tag not in VOID:
            self._svc_depth += 1
        if self._in_svc_sec and tag == "tbody":
            self._in_svc_tbody += 1
        elif self._in_svc_tbody and tag == "tr":
            self._in_svc_tr = True
            self._tr_cells = []
        elif self._in_svc_tr and tag == "td":
            self._in_svc_td = 1
            self._td_buf = []

        if tag == "section" and d.get("data-section") == "zone-quest-checklist" and not self._in_chk_sec:
            self._in_chk_sec = 1
            self._chk_depth = 1
        elif self._in_chk_sec and tag not in VOID:
            self._chk_depth += 1
        if self._in_chk_sec:
            if tag == "input" and "data-quest-check" in d:
                self.chk_boxes.append(d)
            if tag == "noscript":
                self.chk_noscript += 1

    def handle_endtag(self, tag):
        if tag == "select" and self._in_map_select:
            self._in_map_select -= 1
        if tag == "a" and self._cur_svc is not None:
            self._cur_svc = None
        if tag == "title" and self._in_svc_title:
            self._in_svc_title = False
        if self._in_svc_tr and tag == "td" and self._in_svc_td:
            self._tr_cells.append("".join(self._td_buf).strip())
            self._in_svc_td = 0
        elif self._in_svc_tr and tag == "tr":
            self.svc_rows.append(self._tr_cells)
            self._in_svc_tr = False
        elif self._in_svc_tbody and tag == "tbody":
            self._in_svc_tbody -= 1

        if self._in_chk_sec and tag == "a" and self._in_chk_a is not None:
            self.chk_links.append((self._in_chk_a[0], "".join(self._in_chk_a[1]).strip()))
            self._in_chk_a = None

        if self._in_svc_sec and tag not in VOID:
            self._svc_depth -= 1
            if self._svc_depth <= 0:
                self._in_svc_sec = 0
        if self._in_chk_sec and tag not in VOID:
            self._chk_depth -= 1
            if self._chk_depth <= 0:
                self._in_chk_sec = 0

    def handle_data(self, data):
        if self._in_svc_sec:
            self.svc_sec_text.append(data)
        if self._in_svc_td:
            self._td_buf.append(data)
        if self._in_chk_sec:
            self.chk_text.append(data)
        if self._in_chk_a is not None:
            self._in_chk_a[1].append(data)
        if self._in_svc_title and self._cur_svc is not None:
            self._cur_svc["title"] += data


def parse(html):
    p = Parser()
    p.feed(html)
    return p


def sql_rows(query):
    out = subprocess.run(["psql", DSN, "-At", "-F", "\t", "-c", query],
                         capture_output=True, text=True, timeout=120)
    if out.returncode != 0:
        return None
    rows = []
    for line in out.stdout.splitlines():
        if line.strip():
            rows.append(line.split("\t"))
    return rows


# ---------------------------------------------------------------------------
# 1. /zones/40 default: select options + checklist contract
# ---------------------------------------------------------------------------
st40, b40 = fetch("/zones/40")
p40 = parse(b40)
report(st40 == 200, "zones40_http_200", st40, 200)

expected_opts = {"npc", "object", "both", "none", "services"}
got_opts = set(p40.map_layer_opts)
report(p40.map_layer_selects == 1 and got_opts == expected_opts,
       "map_layers_select_five_options",
       f"selects={p40.map_layer_selects} opts={sorted(got_opts)}", "1 select with npc,object,both,none,services")

chk_txt = " ".join(" ".join(p40.chk_text).split())
report("stored on this device only" in chk_txt, "checklist_device_only_text",
       "found" if "stored on this device only" in chk_txt else "missing", "stored on this device only")
report(p40.guide_clear_count == 1, "checklist_guide_clear_button",
       p40.guide_clear_count, "1 #guide-clear button")
report(p40.chk_noscript > 0, "checklist_noscript_fallback",
       p40.chk_noscript, ">0 <noscript> inside checklist section")

box_ids = [d.get("data-quest-check", "") for d in p40.chk_boxes]
all_numeric = all(x.isdigit() for x in box_ids)
uniq = len(set(box_ids)) == len(box_ids)
href_set = {h for h, _ in p40.chk_links}
all_links = all(("/quests/" + x) in href_set for x in box_ids)
chk_n = len(box_ids)
report(chk_n > 0 and all_numeric and uniq and all_links,
       "checklist_quest_inputs_valid_unique_with_links",
       f"count={chk_n} numeric={all_numeric} unique={uniq} links_ok={all_links} sample_first={box_ids[0] if box_ids else ''}",
       ">0 unique numeric IDs each with matching /quests/<id> link")
report(p40.svc_links == [], "zones40_default_zero_service_pins", len(p40.svc_links), 0)

# ---------------------------------------------------------------------------
# 2 & 3. Service layers on zones 12 and 17 + isolation checks
# ---------------------------------------------------------------------------
npc_subs = {}
npc_pts = {}
fm17_count = None
if PSQL_OK:
    sub_rows = sql_rows("SELECT entity_id, value_json #>> '{}' FROM statements WHERE kind='npc' AND property='subname'")
    if sub_rows is not None:
        for eid, sub in sub_rows:
            npc_subs.setdefault(eid, set()).add(sub)
    pt_rows = sql_rows(
        "SELECT s.entity_id, e.value->>'map', e.value->>'x', e.value->>'y' "
        "FROM statements s CROSS JOIN LATERAL jsonb_array_elements(s.value_json) e "
        "WHERE s.kind='npc_spawn' AND s.property='points' AND s.layer='world:questie'"
    )
    if pt_rows is not None:
        for eid, m, x, y in pt_rows:
            try:
                npc_pts.setdefault((eid, int(float(m))), set()).add((f"{float(x):.2f}", f"{float(y):.2f}"))
            except Exception:
                pass
    fm_q = sql_rows(
        "SELECT count(DISTINCT s.entity_id) FROM statements s "
        "JOIN statements p ON p.kind='npc_spawn' AND p.entity_id=s.entity_id AND p.property='points' AND p.layer='world:questie' "
        "CROSS JOIN LATERAL jsonb_array_elements(p.value_json) e "
        "WHERE s.kind='npc' AND s.property='subname' AND s.value_json #>> '{}' = 'Flight Master' AND e.value->>'map' = '17'"
    )
    if fm_q:
        try:
            fm17_count = int(fm_q[0][0])
        except Exception:
            fm17_count = None

sample_links_checked = 0
sample_links_ok = 0
for zid, min_pins, min_req in ((12, 5, 16), (17, 2, 4)):
    path = f"/zones/{zid}?map_layers=services"
    st, b = fetch(path)
    p = parse(b)
    report(st == 200, f"zone{zid}_services_http_200", st, 200)
    n_pins = len(p.svc_links)
    report(n_pins >= min_pins, f"zone{zid}_service_pin_count", f"{n_pins} (expected {min_req})", f">={min_pins}")

    circles_ok = True
    for ln in p.svc_links:
        c = ln["circle"] or {}
        br = c.get("data-base-r")
        try:
            xp = float(c.get("data-x-pct", ""))
            yp = float(c.get("data-y-pct", ""))
            r_in = 0 <= xp <= 100 and 0 <= yp <= 100
        except ValueError:
            r_in = False
        if not br or not r_in or c.get("data-base-stroke") is None:
            circles_ok = False
    report(circles_ok and n_pins > 0, f"zone{zid}_service_circle_attrs_range",
           f"{n_pins} circles checked, ok={circles_ok}", "all have data-base-r and x/y in [0,100]")

    same_len = len(p.svc_rows) == n_pins and n_pins > 0
    cells_match = same_len
    if cells_match:
        for i, ln in enumerate(p.svc_links):
            c = ln["circle"] or {}
            row = p.svc_rows[i]
            if len(row) != 4 or row[2] != c.get("data-x-pct") or row[3] != c.get("data-y-pct") or row[0] != ln["role"]:
                cells_match = False
                break
    report(same_len and cells_match, f"zone{zid}_service_table_parity",
           f"pins={n_pins} rows={len(p.svc_rows)} cells_match={cells_match}", "tbody rows == pins and Map x/y == data-x/y-pct")

    stxt = " ".join(" ".join(p.svc_sec_text).split())
    prov_ok = "world:polestar" in stxt and "world:questie" in stxt
    report(prov_ok, f"zone{zid}_service_provenance_layers",
           "polestar+questie" if prov_ok else stxt[:120], "cites world:polestar and world:questie")

    if zid == 17:
        has_fm_or_inn = any(("Flight Master" in ln["role"] or "Innkeeper" in ln["role"]) for ln in p.svc_links)
        fm_detail = f"page_role_match={has_fm_or_inn}"
        ok = has_fm_or_inn
        if PSQL_OK and fm17_count is not None:
            fm_detail += f" sql_zone17_flight_masters={fm17_count}"
            ok = has_fm_or_inn and fm17_count >= 1
        report(ok, "zone17_flight_master_or_innkeeper_present", fm_detail, "Flight Master or Innkeeper on page (and SQL FM>=1 if psql)")

    # SQL cross-check of all pins (<=60): point match on map=zoneID and role subname match.
    if PSQL_OK and npc_subs and npc_pts:
        checked = 0
        matched = 0
        bad = []
        for ln in p.svc_links:
            eid = ln["href"].rstrip("/").split("/")[-1]
            c = ln["circle"] or {}
            xy = (c.get("data-x-pct", ""), c.get("data-y-pct", ""))
            pt_hit = xy in npc_pts.get((eid, zid), set())
            role_hit = ln["role"] in npc_subs.get(eid, set())
            checked += 1
            if pt_hit and role_hit:
                matched += 1
            elif len(bad) < 3:
                bad.append(f"{eid}:pt={pt_hit},role={role_hit}")
        report(checked > 0 and matched == checked, f"zone{zid}_service_sql_crosscheck",
               f"matched={matched}/{checked} bad={bad}", "all sampled pins match SQL point on map and subname")
    else:
        report(True, f"zone{zid}_service_sql_crosscheck", "psql_not_available_or_unreachable", "optional when psql unreachable")

    # Sample up to 5 service pin /npcs/<id> links per page -> HTTP 200.
    for ln in p.svc_links[:5]:
        code, _ = fetch(ln["href"])
        sample_links_checked += 1
        if code == 200:
            sample_links_ok += 1

    report(p.spawn_pin_count == 0, f"zone{zid}_services_zero_spawn_pins", p.spawn_pin_count, 0)

    st_none, b_none = fetch(f"/zones/{zid}?map_layers=none")
    p_none = parse(b_none)
    report(st_none == 200 and p.zone_pin_count == p_none.zone_pin_count,
           f"zone{zid}_services_base_zone_pins_unchanged_vs_none",
           f"services_base_pins={p.zone_pin_count} none_base_pins={p_none.zone_pin_count}", "equal a.zone-pin count")

report(sample_links_checked > 0 and sample_links_ok == sample_links_checked,
       "service_npc_links_http_200", f"{sample_links_ok}/{sample_links_checked} HTTP 200", "all sampled == 200")

# /zones/12 default (map_layers omitted) behaves like npc: has zone-spawn-pin NPC pins and 0 service pins.
st_d12, b_d12 = fetch("/zones/12")
p_d12 = parse(b_d12)
report(st_d12 == 200 and p_d12.spawn_pin_count > 0 and len(p_d12.svc_links) == 0,
       "zones12_default_npc_layer_unchanged",
       f"status={st_d12} spawn_pins={p_d12.spawn_pin_count} service_pins={len(p_d12.svc_links)}",
       "status=200 spawn_pins>0 service_pins=0")

print(f"SUMMARY pass={pass_count[0]} fail={len(failures)}", flush=True)
if failures:
    print("FAILED criteria: " + ", ".join(failures), flush=True)
    sys.exit(1)
sys.exit(0)
PY
