#!/usr/bin/env bash
# verify_record_api_section_parity.sh — Verify additive /api/v1 record fields
# (locations, sources, taught_by, loot_sources, map_pins) agree with the SSR
# sections rendered on the HTML record pages.
#
# Usage: BASE (optional positional arg 1 or env BASE, default http://127.0.0.1:8124)
# Prints one PASS|FAIL <criterion> <measured> <threshold> line per criterion and
# exits 0 only when every criterion passes. Never starts or touches a server itself.
set -uo pipefail

BASE="${1:-${BASE:-http://127.0.0.1:8124}}"
BASE="${BASE%/}"

python3 - "$BASE" <<'PY'
import json
import re
import sys
import urllib.request
from html.parser import HTMLParser

base = sys.argv[1]
failures = 0


def report(ok, name, measured, threshold):
    global failures
    tag = "PASS" if ok else "FAIL"
    if not ok:
        failures += 1
    m = str(measured).replace("\n", " ").replace(" ", "_")
    print(f"{tag} {name} {m} {threshold}")


def fetch(path):
    with urllib.request.urlopen(base + path, timeout=30) as r:
        return r.status, r.read().decode("utf-8")


class Node:
    def __init__(self, tag, attrs=None, parent=None):
        self.tag = tag
        self.attrs = dict(attrs or [])
        self.parent = parent
        self.children = []
        self.texts = []

    def text(self):
        raw = "".join(self.texts) + " " + " ".join(
            c.text() for c in self.children if c.tag not in ("script", "style")
        )
        return " ".join(raw.split())

    def walk(self):
        yield self
        for c in self.children:
            yield from c.walk()


class TreeParser(HTMLParser):
    VOID = {
        "br", "img", "input", "meta", "link", "hr", "area", "base", "col",
        "embed", "source", "track", "wbr",
    }

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.root = Node("root")
        self.stack = [self.root]

    def handle_starttag(self, tag, attrs):
        n = Node(tag, attrs, self.stack[-1])
        self.stack[-1].children.append(n)
        if tag not in self.VOID:
            self.stack.append(n)

    def handle_startendtag(self, tag, attrs):
        n = Node(tag, attrs, self.stack[-1])
        self.stack[-1].children.append(n)

    def handle_endtag(self, tag):
        for i in range(len(self.stack) - 1, 0, -1):
            if self.stack[i].tag == tag:
                del self.stack[i:]
                break

    def handle_data(self, data):
        self.stack[-1].texts.append(data)


def parse_html(h):
    p = TreeParser()
    p.feed(h)
    p.close()
    return p.root


def find_section(root, data_section=None, labelledby=None):
    for n in root.walk():
        if n.tag != "section":
            continue
        if data_section and n.attrs.get("data-section") == data_section:
            return n
        if labelledby and n.attrs.get("aria-labelledby") == labelledby:
            return n
    return None


def table_rows(sec):
    rows = []
    for tr in sec.walk():
        if tr.tag != "tr":
            continue
        tds = [c for c in tr.children if c.tag == "td"]
        if tds:
            rows.append(tds)
    return rows


def links_in(node):
    return [a.attrs.get("href", "") for a in node.walk() if a.tag == "a"]


def attr_ci(node, name):
    low = name.lower()
    for k, v in node.attrs.items():
        if k.lower() == low:
            return v
    return None


def viewbox_wh(svg):
    vb = attr_ci(svg, "viewBox") or ""
    parts = vb.replace(",", " ").split()
    if len(parts) != 4:
        raise ValueError(f"bad viewBox {vb!r}")
    return float(parts[2]), float(parts[3])


def api_fields(path):
    st, raw = fetch(path)
    if st != 200:
        raise RuntimeError(f"{path} status {st}")
    doc = json.loads(raw)
    return doc["fields"]


def caption_total(sec):
    m = re.search(r"Showing\s+\d+\s+of\s+(\d+)", sec.text())
    if m:
        return int(m.group(1))
    m = re.search(r"of\s+(\d+)", sec.text())
    if m:
        return int(m.group(1))
    raise ValueError("no 'of N' caption found in section text: " + sec.text()[:120])


# 1. OpenAPI paths count unchanged and RecordBase.fields additionalProperties true.
try:
    st, raw = fetch("/api/v1/openapi.json")
    spec = json.loads(raw)
    npaths = len(spec["paths"])
    fschema = spec["components"]["schemas"]["RecordBase"]["properties"]["fields"]
    addp = fschema.get("additionalProperties")
    documented = fschema.get("properties", {})
    want_doc = {"locations", "sources", "taught_by", "loot_sources", "map_pins"}
    ok = st == 200 and npaths == 30 and addp is True and want_doc.issubset(set(documented))
    report(ok, "openapi_contract_unchanged_additive_fields", f"paths={npaths},additionalProperties={addp},documented={len(want_doc & set(documented))}/5", "paths=30,additionalProperties=True,documented=5/5")
except Exception as e:
    report(False, "openapi_contract_unchanged_additive_fields", f"error={type(e).__name__}:{e}", "paths=30")


def check_locations(kind, entity_id, crit_name):
    try:
        _, h = fetch(f"/{kind}s/{entity_id}")
        sec = find_section(parse_html(h), data_section="locations")
        if sec is None:
            raise RuntimeError("locations section not found")
        html_rows = []
        for tds in table_rows(sec):
            hrefs = links_in(tds[0])
            zids = [int(m.group(1)) for hr in hrefs for m in [re.match(r"^/zones/(\d+)$", hr)] if m]
            if not zids:
                raise RuntimeError(f"no zone link in row: {[t.text() for t in tds]}")
            html_rows.append((zids[0], float(tds[1].text()), float(tds[2].text())))
        f = api_fields(f"/api/v1/{kind}s/{entity_id}")
        locs = f.get("locations") or []
        total = f.get("locations_total")
        matched = 0
        for zid, x, y in html_rows:
            hit = any(
                l.get("zone_id") == zid
                and abs(float(l.get("x_pct", -999)) - x) <= 0.01
                and abs(float(l.get("y_pct", -999)) - y) <= 0.01
                and l.get("layer") == "world:questie"
                for l in locs
            )
            if hit:
                matched += 1
        no_sentinel = all(0 <= float(l.get("x_pct", -1)) <= 100 and 0 <= float(l.get("y_pct", -1)) <= 100 for l in locs)
        ok = len(html_rows) > 0 and matched == len(html_rows) and isinstance(total, int) and total >= len(html_rows) and total >= matched and no_sentinel
        report(ok, crit_name, f"html_rows={len(html_rows)},matched={matched},locations_total={total},api_len={len(locs)}", "matched=html_rows>0,locations_total>=html_rows,no_sentinels=True")
    except Exception as e:
        report(False, crit_name, f"error={type(e).__name__}:{e}", "all_html_rows_matched")


# 2 & 3. NPC and Object Locations parity.
check_locations("npc", 1213, "npc_1213_locations_subset")
check_locations("object", 1731, "object_1731_locations_subset")


# 4. Item Sources parity on /items/2589 (+ honest empty /items/2770).
try:
    _, h = fetch("/items/2589")
    sec = find_section(parse_html(h), data_section="item-sources")
    if sec is None:
        raise RuntimeError("item-sources section not found")
    cap_n = caption_total(sec)
    html_rows = []
    for tds in table_rows(sec):
        hrefs = links_in(tds[0])
        sm = None
        for hr in hrefs:
            m = re.match(r"^/(npcs|objects)/(\d+)$", hr)
            if m:
                sm = ("npc" if m.group(1) == "npcs" else "object", int(m.group(2)))
                break
        if sm is None:
            raise RuntimeError(f"no source link in sources row: {[t.text() for t in tds]}")
        basis = tds[1].text()
        chance_txt = tds[2].text()
        html_rows.append((sm[0], sm[1], basis, chance_txt))
    f = api_fields("/api/v1/items/2589")
    sources = f.get("sources") or []
    stotal = f.get("sources_total")
    matched = 0
    for skind, sid, basis, ctext in html_rows:
        def row_ok(s):
            if s.get("source_kind") != skind or s.get("source_id") != sid or s.get("basis") != basis:
                return False
            ch = s.get("chance")
            if ctext == "not recorded":
                return ch is None
            if ch is None:
                return False
            try:
                want = float(ctext.rstrip("%"))
            except ValueError:
                return False
            return abs(float(ch) - want) <= 0.01
        if any(row_ok(s) for s in sources):
            matched += 1
    ok = len(html_rows) > 0 and matched == len(html_rows) and stotal == cap_n
    report(ok, "item_2589_sources_parity", f"html_rows={len(html_rows)},matched={matched},caption_N={cap_n},sources_total={stotal}", "matched=html_rows>0,sources_total=caption_N")
    _, h2 = fetch("/items/2770")
    sec2 = find_section(parse_html(h2), data_section="item-sources")
    f2 = api_fields("/api/v1/items/2770")
    empty_html = sec2 is not None and not table_rows(sec2) and "No item-source rows in held layers" in sec2.text()
    ok2 = empty_html and (f2.get("sources") in (None, [])) and (f2.get("sources_total") in (None, 0))
    report(ok2, "item_2770_sources_honest_empty", f"empty_html={empty_html},sources_total={f2.get('sources_total')}", "empty_html=True,sources_total=0")
except Exception as e:
    report(False, "item_2589_sources_parity", f"error={type(e).__name__}:{e}", "matched=html_rows>0,sources_total=caption_N")


# 5. Spell Taught by parity on /spells/10.
try:
    _, h = fetch("/spells/10")
    sec = find_section(parse_html(h), data_section="spell-trainers")
    if sec is None:
        raise RuntimeError("spell-trainers section not found")
    cap_n = caption_total(sec)
    html_rows = []
    for tds in table_rows(sec):
        hrefs = links_in(tds[0])
        nids = [int(m.group(1)) for hr in hrefs for m in [re.match(r"^/npcs/(\d+)$", hr)] if m]
        if not nids:
            raise RuntimeError(f"no trainer npc link in row: {[t.text() for t in tds]}")
        html_rows.append((nids[0], tds[3].text(), tds[2].text(), tds[1].text()))
    f = api_fields("/api/v1/spells/10")
    tb = f.get("taught_by") or []
    ttotal = f.get("taught_by_total")
    npc_set = {r.get("npc_id") for r in tb}
    matched = 0
    for nid, rank, cost, lvl in html_rows:
        if nid in npc_set and any(
            r.get("npc_id") == nid and r.get("cost_text") == cost and r.get("rank_text") == rank
            for r in tb
        ):
            matched += 1
    ok = len(html_rows) > 0 and matched == len(html_rows) and ttotal == cap_n
    report(ok, "spell_10_taught_by_parity", f"html_rows={len(html_rows)},matched={matched},caption_N={cap_n},taught_by_total={ttotal}", "matched=html_rows>0,taught_by_total=caption_N")
except Exception as e:
    report(False, "spell_10_taught_by_parity", f"error={type(e).__name__}:{e}", "matched=html_rows>0,taught_by_total=caption_N")


# 6. Dungeon loot table + entrance map pin parity on /dungeons/36.
try:
    _, h = fetch("/dungeons/36")
    root = parse_html(h)
    sec = find_section(root, labelledby="loot-sources-heading")
    if sec is None:
        # Fallback: section whose h2 contains Loot and item sources.
        for s in root.walk():
            if s.tag == "section" and "Loot and item sources" in s.text()[:80]:
                sec = s
                break
    if sec is None:
        raise RuntimeError("dungeon loot section not found")
    cap_n = caption_total(sec)
    html_loot = []
    for tds in table_rows(sec):
        ih = [hr for hr in links_in(tds[0]) if re.match(r"^/items/\d+$", hr)]
        nh = [hr for hr in links_in(tds[1]) if re.match(r"^/npcs/\d+$", hr)]
        if not ih or not nh:
            raise RuntimeError(f"loot row missing item/npc links: {[t.text() for t in tds]}")
        iid = int(ih[0].rsplit("/", 1)[1])
        nid = int(nh[0].rsplit("/", 1)[1])
        html_loot.append((iid, nid, tds[2].text()))
    f = api_fields("/api/v1/dungeons/36")
    ls = f.get("loot_sources") or []
    ltotal = f.get("loot_sources_total")
    matched = sum(
        1 for iid, nid, ctext in html_loot
        if any(r.get("item_id") == iid and r.get("source_npc_id") == nid and r.get("chance_text") == ctext for r in ls)
    )
    ent = f.get("entrance") or {}
    # Entrance map SVG circle (in entrance section/figure, outside loot table).
    ent_sec = find_section(root, labelledby="entrance-map-heading")
    search_root = ent_sec if ent_sec is not None else root
    ent_pins = []
    for fig in [n for n in search_root.walk() if n.tag == "figure"] or [search_root]:
        imgs = [i.attrs.get("src", "") for i in fig.walk() if i.tag == "img"]
        uim = None
        for src in imgs:
            m = re.search(r"/map-art/(\d+)\.png", src)
            if m:
                uim = int(m.group(1))
        for svg in [n for n in fig.walk() if n.tag == "svg"]:
            w, hh = viewbox_wh(svg)
            for c in svg.walk():
                if c.tag == "circle":
                    cx, cy = float(c.attrs["cx"]), float(c.attrs["cy"])
                    ent_pins.append((uim, cx * 100.0 / w, cy * 100.0 / hh))
    ex_pct, ey_pct = float(ent.get("x", 0)) * 100.0, float(ent.get("y", 0)) * 100.0
    eui = ent.get("ui_map")
    ent_ok = any(
        (uim is None or uim == eui) and abs(ex_pct - px) <= 0.2 and abs(ey_pct - py) <= 0.2
        for uim, px, py in ent_pins
    )
    ok = len(html_loot) > 0 and matched == len(html_loot) and ltotal == cap_n and ent_ok
    report(ok, "dungeon_36_loot_and_entrance_parity", f"html_rows={len(html_loot)},matched={matched},caption_N={cap_n},loot_sources_total={ltotal},entrance_pin_match={ent_ok}", "matched=html_rows>0,loot_sources_total=caption_N,entrance_pin_match=True")
except Exception as e:
    report(False, "dungeon_36_loot_and_entrance_parity", f"error={type(e).__name__}:{e}", "loot_and_entrance_parity=True")


# 7. Quest map SVG circle pins parity on /quests/65 and /quests/5.
for qid in (65, 5):
    cname = f"quest_{qid}_map_pins_parity"
    try:
        _, h = fetch(f"/quests/{qid}")
        sec = find_section(parse_html(h), data_section="quest-locations")
        if sec is None:
            raise RuntimeError("quest-locations section not found")
        circles = []  # (uimap_id, x_pct, y_pct)
        for fig in [n for n in sec.walk() if n.tag == "figure"]:
            uim = None
            for i in fig.walk():
                if i.tag == "img":
                    m = re.search(r"/map-art/(\d+)\.png", i.attrs.get("src", ""))
                    if m:
                        uim = int(m.group(1))
            for svg in [n for n in fig.walk() if n.tag == "svg"]:
                w, hh = viewbox_wh(svg)
                for c in svg.walk():
                    if c.tag == "circle" and "cx" in c.attrs and "cy" in c.attrs:
                        cx, cy = float(c.attrs["cx"]), float(c.attrs["cy"])
                        circles.append((uim, cx * 100.0 / w, cy * 100.0 / hh))
        f = api_fields(f"/api/v1/quests/{qid}")
        pins = f.get("map_pins") or []
        matched = 0
        for uim, px, py in circles:
            if any(
                p.get("uimap_id") == uim
                and abs(float(p.get("x_pct", -999)) - px) <= 0.15
                and abs(float(p.get("y_pct", -999)) - py) <= 0.15
                for p in pins
            ):
                matched += 1
        coords_ok = all(
            0 <= float(p.get("x_pct", -1)) <= 100 and 0 <= float(p.get("y_pct", -1)) <= 100 and p.get("layer") == "world:questie"
            for p in pins
        )
        ok = len(circles) > 0 and matched == len(circles) and coords_ok
        report(ok, cname, f"svg_circles={len(circles)},matched={matched},map_pins={len(pins)},coords_valid={coords_ok}", "matched=svg_circles>0,coords_valid=True")
    except Exception as e:
        report(False, cname, f"error={type(e).__name__}:{e}", "all_svg_circles_matched")


sys.exit(1 if failures else 0)
PY
