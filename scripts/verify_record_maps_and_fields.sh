#!/usr/bin/env bash
# verify_record_maps_and_fields.sh — Verify record maps, sources, vendor stock/H1,
# spell label and trainer records against a running Notthott Go server.
#
# Usage: BASE (optional positional arg 1 or env BASE, default http://127.0.0.1:8124)
# Prints one PASS|FAIL <criterion> <measured> <threshold> line per criterion and
# exits 0 only when every criterion passes. Never starts or touches a server itself.
set -uo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASE="${1:-${BASE:-http://127.0.0.1:8124}}"
BASE="${BASE%/}"

python3 - "$BASE" "$REPO_ROOT" <<'PY'
import html
import json
import os
import re
import sys
import urllib.request

base, root = sys.argv[1], sys.argv[2]
sys.path.insert(0, os.path.join(root, "toolkit", "scripts"))
from density_budget import check_counts, load_budget, measure_html

failures = 0

def report(ok, name, measured, threshold):
    global failures
    tag = "PASS" if ok else "FAIL"
    if not ok:
        failures += 1
    m = str(measured).replace("\n", " ").replace(" ", "_")
    print(f"{tag} {name} {m} {threshold}")

def fetch(path):
    with urllib.request.urlopen(base + path, timeout=20) as r:
        return r.status, r.read().decode("utf-8")

def art_png_present(uimap):
    d = os.environ.get("NOTTHOTT_MAP_ART_DIR", "").strip() or "/home/ian/notthott-maps/zone/art"
    for rel in (f"{uimap}.png", f"zone/art/{uimap}.png", f"zone/{uimap}.png"):
        if os.path.isfile(os.path.join(d, rel)):
            return True
    return False

# C1: /npcs/1213 Locations table + world:questie + coordinates + map art / schematic
try:
    st, h = fetch("/npcs/1213")
    loc = re.search(r'<section data-section="locations".*?</section>', h, re.S)
    has_loc = bool(loc and "world:questie" in loc.group(0) and "47.69" in loc.group(0) and 'href="/zones/12"' in loc.group(0))
    report(st == 200 and has_loc, "npc1213_locations_questie_47_69", f"status={st},locations_ok={has_loc}", "status=200,locations_ok=True")
    m = re.search(r'<figure class="record-map.*?</figure>', loc.group(0) if loc else "", re.S)
    fig = m.group(0) if m else ""
    pins = len(re.findall(r'data-pin="1"', fig))
    if art_png_present(1429):
        has_img = 'src="/map-art/1429.png"' in fig
        with urllib.request.urlopen(base + "/map-art/1429.png", timeout=10) as ar:
            art_st = ar.status
            _ = ar.read(16)
        report(has_img and art_st == 200 and pins == 1, "npc1213_map_art_1429_one_pin", f"img={has_img},http={art_st},pins={pins}", "img=True,http=200,pins=1")
    else:
        schem = 'viewBox="0 0 100 100"' in fig
        report(schem and pins == 1, "npc1213_schematic_fallback_one_pin", f"schematic={schem},pins={pins}", "schematic=True,pins=1")
except Exception as e:
    report(False, "npc1213_locations", f"error={type(e).__name__}:{e}", "ok")

# C2: /quests/65 rep links (/factions/72 [Stormwind]) and Westfall UiMap 1436 pins
try:
    st, h = fetch("/quests/65")
    rep_a = re.findall(r'<a[^>]*href="/factions/72"[^>]*>(.*?)</a>', h, re.S)
    stormwind = any(html.unescape(re.sub(r"<[^>]+>", "", t)).strip() == "[Stormwind]" for t in rep_a)
    report(st == 200 and stormwind, "quest65_rep_link_stormwind", f"links={len(rep_a)},match={stormwind}", "links>=1,match=True")
    ql = re.search(r'<section data-section="quest-locations".*?</section>', h, re.S)
    figs = re.findall(r'<figure class="record-map.*?</figure>', ql.group(0) if ql else "", re.S)
    westfall = [f for f in figs if ('src="/map-art/1436.png"' in f if art_png_present(1436) else ('/zones/40' in f and "56.33" in f))]
    pins_ok = sum(len(re.findall(r'data-pin="1"', f)) for f in westfall) >= 1
    gryan_link = bool(ql and 'href="/npcs/234"' in ql.group(0))
    report(bool(westfall) and pins_ok and gryan_link, "quest65_westfall_uimap1436_pins", f"maps={len(figs)},westfall_pins={pins_ok},gryan={gryan_link}", "westfall_pins=True,gryan=True")
except Exception as e:
    report(False, "quest65_rep_and_map", f"error={type(e).__name__}:{e}", "ok")

# C3: /vendors/1213 H1/title leads with name, Stock table matches API stock count/prices
try:
    st, h = fetch("/vendors/1213")
    _, api_raw = fetch("/api/v1/vendors/1213")
    api = json.loads(api_raw)
    api_stock = api.get("stock") or []
    h1 = re.findall(r"<h1[^>]*>(.*?)</h1>", h, re.S)
    h1_ok = any(html.unescape(re.sub(r"<[^>]+>", "", x)).strip() == "Godric Rothgar" for x in h1)
    title_ok = "<title>Godric Rothgar — Vendor — Notthott</title>" in h
    report(st == 200 and h1_ok and title_ok, "vendor1213_h1_and_title_name", f"h1={h1_ok},title={title_ok}", "h1=True,title=True")
    rows = re.findall(r'<tr[^>]*data-stock-price="(\d+)"', h)
    expected_copper = [int(s.get("client_buy_price") if s.get("client_buy_price") is not None else 0) for s in api_stock]
    price_ok = [int(r) for r in rows] == expected_copper
    field_cell = re.search(r'<tr[^>]*data-field="stock".*?<td[^>]*>(.*?)</td>', h, re.S)
    visible_raw_only = bool(field_cell and "&quot;item_id&quot;" in field_cell.group(1) and 'data-stock-price=' not in h)
    report(len(rows) == len(api_stock) and len(rows) > 0 and price_ok and not visible_raw_only,
           "vendor1213_stock_table_api_parity", f"rows={len(rows)}/api={len(api_stock)},prices={price_ok},raw_only={visible_raw_only}",
           f"rows={len(api_stock)},prices=True,raw_only=False")
    pos_ok = 'data-section="vendor-positions"' in h and 'href="/npcs/1213"' in h and 'href="/zones/12"' in h
    report(pos_ok, "vendor1213_positions_links", f"positions_links={pos_ok}", "positions_links=True")
except Exception as e:
    report(False, "vendor1213_stock_h1", f"error={type(e).__name__}:{e}", "ok")

# C4: /spells/13375 description label Description; /spells/10 Taught by /npcs/3047
try:
    st, h = fetch("/spells/13375")
    row = re.search(r'<tr[^>]*data-field="description".*?</tr>', h, re.S)
    th = re.search(r"<th[^>]*>(.*?)</th>", row.group(0) if row else "", re.S)
    label = html.unescape(th.group(1)).strip() if th else ""
    report(st == 200 and label == "Description", "spell13375_description_label", label or "missing", "Description")

    st2, h2 = fetch("/spells/10")
    tr_sec = re.search(r'<section data-section="spell-trainers".*?</section>', h2, re.S)
    has_3047 = bool(tr_sec and 'href="/npcs/3047"' in tr_sec.group(0) and "Taught by" in tr_sec.group(0))
    report(st2 == 200 and has_3047, "spell10_taught_by_npc3047", f"has_3047={has_3047}", "has_3047=True")
except Exception as e:
    report(False, "spell_label_and_trainers", f"error={type(e).__name__}:{e}", "ok")

# C5: /items/2589 Sources table capped at 30 with provenance; Method M density budgets
try:
    st, h = fetch("/items/2589")
    ssec = re.search(r'<section data-section="item-sources".*?</section>', h, re.S)
    srows = ssec.group(0).count('<tr class="border-neutral align-top">') if ssec else 0
    # data rows exclude thead row (thead row has text-base-content/70 classes, not align-top)
    cap_ok = bool(ssec and "Showing 30 of" in ssec.group(0) and srows == 30 and "world:polestar" in ssec.group(0) and "world:eglink" in ssec.group(0))
    report(st == 200 and cap_ok, "item2589_sources_capped_provenance", f"rows={srows},Showing30of={bool(ssec and 'Showing 30 of' in ssec.group(0))}", "rows=30,Showing30of=True")

    budget_path = os.path.join(root, "toolkit", "density-budget.json")
    entries = load_budget(budget_path)
    over = []
    for e in entries:
        try:
            _, eh = fetch(e["route"])
        except Exception as exc:
            over.append(f"{e['route']}:fetch_error")
            continue
        c = measure_html(eh)
        br = check_counts(e, c)
        if br:
            over.append(f"{e['route']}:{br[0]['field']}={br[0]['measured']}>{br[0]['gate']}")
    report(not over, "density_budget_all_routes", ";".join(over) if over else f"{len(entries)}/{len(entries)}_within_budget", "0_breaches")
except Exception as e:
    report(False, "item_sources_or_density", f"error={type(e).__name__}:{e}", "ok")

sys.exit(1 if failures else 0)
PY
exit $?
