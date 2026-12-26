#!/usr/bin/env bash
# verify_item_spell_source_maps.sh — Verify item Source map and spell Trainer map
# blocks, 0-positioned honest empty states, field label hygiene, field <td> vs API
# parity, and matching /coverage item/spell media_map cells + legend.
#
# Usage: scripts/verify_item_spell_source_maps.sh [BASE]
#        BASE defaults to positional arg 1, $BASE env, or http://127.0.0.1:8124.
# Prints one PASS|FAIL <criterion> <measured> <threshold> line per criterion and
# exits 0 only when every criterion passes. Never starts or touches a server.
set -uo pipefail

BASE="${1:-${BASE:-http://127.0.0.1:8124}}"
BASE="${BASE%/}"

python3 - "$BASE" <<'PY'
import json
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
        with urllib.request.urlopen(base + path, timeout=45) as r:
            ctype = r.headers.get("Content-Type", "")
            raw = r.read()
            if path.endswith(".png") or ctype.startswith("image/"):
                return r.status, raw, ctype
            return r.status, raw.decode("utf-8", errors="replace"), ctype
    except urllib.error.HTTPError as e:
        return e.code, "" if "image/" not in e.headers.get("Content-Type", "") else b"", ""
    except Exception as e:
        return 0, f"error={type(e).__name__}:{e}", ""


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
        "embed", "source", "track", "wbr", "circle", "line", "path", "rect", "polygon",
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


def find_section(root, data_section):
    for n in root.walk():
        if n.tag == "section" and n.attrs.get("data-section") == data_section:
            return n
    return None


def field_cells(root):
    out = {}
    for tr in root.walk():
        if tr.tag != "tr" or "data-field" not in tr.attrs:
            continue
        th = [n.text() for n in tr.children if n.tag == "th"]
        td = [n.text() for n in tr.children if n.tag == "td"]
        out[tr.attrs["data-field"]] = (th[0] if th else "", td[0] if td else "")
    return out


def circle_pcts(sec):
    pcts = []
    bad_vb = 0
    for svg in [n for n in sec.walk() if n.tag == "svg"]:
        vb = (svg.attrs.get("viewbox") or svg.attrs.get("viewBox") or "").replace(",", " ").split()
        if len(vb) != 4:
            bad_vb += 1
            continue
        w, h = float(vb[2]), float(vb[3])
        if w <= 0 or h <= 0:
            bad_vb += 1
            continue
        for c in svg.walk():
            if c.tag == "circle" and "cx" in c.attrs and "cy" in c.attrs:
                pcts.append((float(c.attrs["cx"]) * 100.0 / w, float(c.attrs["cy"]) * 100.0 / h))
    return pcts, bad_vb


# 1. Item 2589 Source map block + item 2770 honest empty (no fake map art).
try:
    st, h, _ = fetch("/items/2589")
    sec = find_section(parse_html(h), "item-source-map") if st == 200 else None
    imgs = [n.attrs.get("src", "") for n in sec.walk() if n.tag == "img" and n.attrs.get("src", "").startswith("/map-art/")] if sec else []
    pcts, bad_vb = circle_pcts(sec) if sec else ([], 0)
    circles_total = sum(1 for n in sec.walk() if n.tag == "circle") if sec else 0
    txt = sec.text() if sec else ""
    art_ok = False
    art_status = -1
    if imgs:
        art_st, art_raw, art_ct = fetch(imgs[0])
        art_status = art_st
        art_ok = art_st == 200 and isinstance(art_raw, bytes) and art_raw[:8] == b"\x89PNG\r\n\x1a\n"
    coords_ok = bool(pcts) and all(0.0 <= x <= 100.0 and 0.0 <= y <= 100.0 for x, y in pcts)
    cap_ok = "world:questie" in txt and "item_source" in txt and "spawn points" in txt and "Sources table" in txt
    cap_circles_ok = len(pcts) == circles_total and 1 <= circles_total <= 30
    ok = st == 200 and sec is not None and bool(imgs) and art_ok and cap_circles_ok and coords_ok and bad_vb == 0 and cap_ok
    report(ok, "item2589_source_map_pins_and_art",
           f"status={st},circles={circles_total},imgs={len(imgs)},png_http={art_status},coords_ok={coords_ok},cap_ok={cap_ok}",
           "circles=1..30,png_http=200,coords_in_0_100=True,caption_world:questie=True")

    st2, h2, _ = fetch("/items/2770")
    sec2 = find_section(parse_html(h2), "item-source-map") if st2 == 200 else None
    t2 = sec2.text() if sec2 else ""
    art_refs = sum(1 for n in sec2.walk() for v in n.attrs.values() if "/map-art/" in str(v)) if sec2 else -1
    z_imgs = sum(1 for n in sec2.walk() if n.tag == "img") if sec2 else -1
    z_circles = sum(1 for n in sec2.walk() if n.tag == "circle") if sec2 else -1
    honest = "No verified world:questie source positions" in t2
    ok2 = st2 == 200 and sec2 is not None and art_refs == 0 and z_imgs == 0 and z_circles == 0 and honest
    report(ok2, "item2770_zero_sources_honest_no_map",
           f"status={st2},map_art_refs={art_refs},imgs={z_imgs},circles={z_circles},honest={honest}",
           "map_art_refs=0,imgs=0,circles=0,honest=True")
except Exception as e:
    report(False, "item_source_map_check", f"error={type(e).__name__}:{e}", "ok")

# 2. Spell 10 Trainer map (canonical DB: N=2 trainers 3047,4568, both positioned -> M=2).
try:
    st, h, _ = fetch("/spells/10")
    root = parse_html(h) if st == 200 else None
    sec = find_section(root, "spell-trainer-map") if root else None
    txt = sec.text() if sec else ""
    imgs = [n.attrs.get("src", "") for n in sec.walk() if n.tag == "img" and n.attrs.get("src", "").startswith("/map-art/")] if sec else []
    pcts, bad_vb = circle_pcts(sec) if sec else ([], 0)
    circles_total = sum(1 for n in sec.walk() if n.tag == "circle") if sec else 0
    npc_hrefs = sorted({n.attrs.get("href", "") for n in sec.walk() if n.tag == "a" and re.match(r"^/npcs/\d+$", n.attrs.get("href", ""))}) if sec else []
    hrefs_ok = bool(npc_hrefs) and set(npc_hrefs).issubset({"/npcs/3047", "/npcs/4568"})
    coords_ok = bool(pcts) and all(0.0 <= x <= 100.0 and 0.0 <= y <= 100.0 for x, y in pcts)
    cap_mn = "2 of 2 trainers positioned in world:questie" in txt
    # Measure both map-art images return HTTP 200 PNG.
    imgs_ok = bool(imgs)
    for u in imgs:
        ist, iraw, _ = fetch(u)
        if ist != 200 or not (isinstance(iraw, bytes) and iraw[:8] == b"\x89PNG\r\n\x1a\n"):
            imgs_ok = False
    ok = st == 200 and sec is not None and imgs_ok and circles_total == 2 and len(pcts) == 2 and coords_ok and bad_vb == 0 and hrefs_ok and cap_mn
    report(ok, "spell10_trainer_map_M_of_N_and_pins",
           f"status={st},circles={circles_total},imgs={len(imgs)},imgs_ok={imgs_ok},M_of_N={cap_mn},links={','.join(npc_hrefs)}",
           "circles=2,imgs>=1_png_ok,M=2_of_N=2,links_subset_3047_4568")

    fc = field_cells(root) if root else {}
    desc_th = fc.get("description", ("", ""))[0]
    pc_th = fc.get("power_cost", ("", ""))[0]
    raw_pc_th = any(th == "power_cost" for th, _ in fc.values())
    ok_lbl = st == 200 and desc_th == "Description" and pc_th == "Power cost" and not raw_pc_th
    report(ok_lbl, "spell10_description_and_power_cost_labels",
           f"description={desc_th},power_cost={pc_th},raw_power_cost_th={raw_pc_th}",
           "description=Description,power_cost=Power_cost,raw_power_cost_th=False")
except Exception as e:
    report(False, "spell_trainer_map_check", f"error={type(e).__name__}:{e}", "ok")

# 3. /quests/5 description <th> Description + field <td> values equal API fields verbatim.
try:
    st, h, _ = fetch("/quests/5")
    _, ah, _ = fetch("/api/v1/quests/5")
    fc = field_cells(parse_html(h)) if st == 200 else {}
    q_desc = fc.get("description", ("", ""))[0]
    q_val = fc.get("description", ("", ""))[1]
    af_q = json.loads(ah).get("fields", {})
    q_td_nonempty = q_val != "" and "ghost town" in q_val
    ok_q = st == 200 and q_desc == "Description" and q_desc != "Completion text" and q_td_nonempty
    report(ok_q, "quest5_description_label_and_td_present",
           f"status={st},label={q_desc},td_nonempty_prose={q_td_nonempty}", "label=Description,td_prose_present=True")

    parity_results = []
    for kind, iid, verbatim_keys in (
        ("items", "2589", ("name",)),
        ("spells", "10", ("name", "description", "power_cost", "subtext", "aura_description")),
    ):
        st_h, h_i, _ = fetch(f"/{kind}/{iid}")
        st_a, a_i, _ = fetch(f"/api/v1/{kind}/{iid}")
        fc_i = field_cells(parse_html(h_i)) if st_h == 200 else {}
        fields = json.loads(a_i).get("fields", {}) if st_a == 200 else {}
        matched = []
        for k in verbatim_keys:
            if k in fields and isinstance(fields[k], str) and fc_i.get(k, (None, ""))[1] == fields[k]:
                matched.append(k)
        icon_td = fc_i.get("icon_id", (None, None))[1]
        icon_ok = icon_td is not None and "icon_id" in fields and icon_td == str(fields["icon_id"])
        non_empty = bool(fc_i) and all(td != "" for _, td in fc_i.values())
        ok_p = st_h == 200 and st_a == 200 and len(matched) >= (1 if kind == "items" else 4) and icon_ok and non_empty
        parity_results.append((ok_p, f"{kind}:{len(matched)}/{len(verbatim_keys)},icon_ok={icon_ok},non_empty={non_empty}"))
    report(all(x[0] for x in parity_results), "record_field_td_equals_api_fields_verbatim",
           ";".join(x[1] for x in parity_results), "all_pages_scalar_td_verbatim_match_and_nonempty")
except Exception as e:
    report(False, "label_and_field_parity_check", f"error={type(e).__name__}:{e}", "ok")

# 4. /coverage via HTMLParser: item.media_map & spell.media_map ok + legend consistent.
try:
    st, h, _ = fetch("/coverage")
    root = parse_html(h) if st == 200 else None
    cells = {}
    for n in root.walk():
        if "data-cell" in n.attrs:
            cells[n.attrs["data-cell"]] = (n.attrs.get("data-status", ""), n.attrs.get("data-disposition", ""))
    legend_map = ""
    for tr in root.walk():
        if tr.tag == "tr":
            tds = [c for c in tr.children if c.tag == "td"]
            ths = [c for c in tr.children if c.tag == "th"]
            if ths and "Media: map" in ths[0].text() and tds:
                legend_map = tds[0].text()
    i_st, i_disp = cells.get("item.media_map", ("absent", "absent"))
    s_st, s_disp = cells.get("spell.media_map", ("absent", "absent"))
    legend_live = "item source maps" in legend_map and "spell trainer maps" in legend_map
    legend_not_held = "Held for item" not in legend_map and "item/spell maps are held" not in legend_map and "item (source map)" not in legend_map
    ok = st == 200 and i_st == "ok" and i_disp == "" and s_st == "ok" and s_disp == "" and legend_live and legend_not_held
    report(ok, "coverage_item_spell_media_map_ok_and_legend",
           f"item={i_st}/{i_disp or '-'},spell={s_st}/{s_disp or '-'},legend_live={legend_live},legend_not_held={legend_not_held}",
           "item=ok,spell=ok,legend_live=True,legend_not_held=True")
except Exception as e:
    report(False, "coverage_map_cells_check", f"error={type(e).__name__}:{e}", "ok")

sys.exit(1 if failures else 0)
PY
