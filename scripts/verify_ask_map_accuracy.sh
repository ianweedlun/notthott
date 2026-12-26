#!/usr/bin/env bash
# verify_ask_map_accuracy.sh — live HTTP gate for Ask map coordinate accuracy
# (#290: Polestar world-yard tuples never plotted as zone-%, (-1,-1) sentinels
# never plotted/counted, true DB layer provenance) and real client sidecar map
# art in Ask locate / route / dungeon entrance views.
#
# Usage:
#   bash scripts/verify_ask_map_accuracy.sh <CANDIDATE_BASE_URL>
#   BASE=http://127.0.0.1:PORT bash scripts/verify_ask_map_accuracy.sh
#
# BASE= env is the fallback when no positional argument is passed. The target
# server must already be running (local spare-port server or staging URL) with
# --map-art-dir serving /map-art/<uimap>.png. Read-only GET probes only.
#
# Output: one "PASS|FAIL <criterion> <measured> <threshold>" line per check.
# Exit code: 0 only if every check passes; 1 otherwise.
set -u

TARGET="${1:-${BASE:-http://127.0.0.1:8123}}"

python3 - "$TARGET" <<'PY'
import json
import re
import sys
import urllib.error
import urllib.parse
import urllib.request

base = sys.argv[1].rstrip("/")
failures = 0


def emit(ok, criterion, measured, threshold):
    global failures
    if not ok:
        failures += 1
    print(f"{'PASS' if ok else 'FAIL'} {criterion} {measured} {threshold}")


def get(path):
    url = base + path
    try:
        with urllib.request.urlopen(url, timeout=30) as resp:
            return resp.status, dict(resp.headers), resp.read()
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers), e.read()
    except Exception as e:
        return 0, {}, str(e).encode()


def get_json_ask(q):
    st, _, body = get("/api/v1/ask?" + urllib.parse.urlencode({"q": q}))
    if st != 200:
        return {}
    return json.loads(body.decode("utf-8"))


def get_html_ask(q):
    st, _, body = get("/ask?" + urllib.parse.urlencode({"q": q}))
    return st if isinstance(st, int) else 0, body.decode("utf-8", "replace")


def all_view_points(doc):
    view = doc.get("view") or {}
    out = []
    for lay in view.get("layers") or []:
        for pt in lay.get("points") or []:
            out.append((lay, pt))
    return out


# 1. Riding Wolf (Winter) NPC 359 — Polestar world yards must not plot on Dun Morogh.
rw = get_json_ask("where is Riding Wolf (Winter)")
pts = all_view_points(rw)
zone = (rw.get("view") or {}).get("zone") or {}
bad_pins = [p for _, p in pts if p.get("x") == 2153 or p.get("y") == -4657 or not (0 <= p.get("x", -1) <= 100 and 0 <= p.get("y", -1) <= 100)]
bad_zone = zone.get("uimap_id") == 1426 or (zone.get("name") == "Dun Morogh" and len(pts) > 0)
emit(not bad_pins and not bad_zone and not (zone.get("uimap_id") == 1426),
     "riding_wolf_no_dun_morogh_2153_pin",
     f"pins={len(pts)}_uimap={zone.get('uimap_id', 'none')}",
     "no_1426_or_2153_pins")
rw_main = rw.get("main") or ""
emit("Dun Morogh" not in rw_main or "0 pin(s)" in rw_main,
     "riding_wolf_headline_not_dun_morogh_pins",
     str(rw_main).replace(" ", "_")[:60],
     "no_Dun_Morogh_pin_answer")
body = rw.get("body") or ""
emit("world-yard source points withheld from map projection" in body,
     "riding_wolf_withheld_note", "present" if "withheld from map projection" in body else "absent", "present")
prov = " ".join(rw.get("provenance") or [])
emit("world:polestar" in prov and "world:questie" not in prov,
     "riding_wolf_provenance_layer", "world:polestar" if "world:polestar" in prov else prov.replace(" ", "_")[:40], "world:polestar_only")
rw_html_code, rw_html = get_html_ask("where is Riding Wolf (Winter)")
emit(rw_html_code == 200 and "world-yard source points withheld from map projection" in rw_html and 'cx="2153' not in rw_html,
     "riding_wolf_html_note", f"http={rw_html_code}", "http=200_and_note")

# 2. Locate views with real zone-% pins (Godric Elwynn 1429, Jitters Duskwood 1431).
for name, query, want_uimap in (("godric", "where is Godric Rothgar", 1429), ("jitters", "where is Jitters", 1431)):
    doc = get_json_ask(query)
    pts = all_view_points(doc)
    z = (doc.get("view") or {}).get("zone") or {}
    ok_pins = len(pts) > 0 and all(0 <= p["x"] <= 100 and 0 <= p["y"] <= 100 and p.get("source") == "world:questie" for _, p in pts)
    emit(z.get("uimap_id") == want_uimap and ok_pins,
         f"{name}_json_pins_sources", f"uimap={z.get('uimap_id')}_pins={len(pts)}", f"uimap={want_uimap}_world:questie")
    rows = (doc.get("view") or {}).get("rows") or []
    row_sources_ok = bool(rows) and all(r.get("source") == "world:questie" for r in rows)
    emit(row_sources_ok, f"{name}_row_sources", f"rows={len(rows)}", "all_source=world:questie")
    layer_prov_ok = all(l.get("provenance") == "world:questie" for l in ((doc.get("view") or {}).get("layers") or []))
    emit(layer_prov_ok, f"{name}_layer_provenance", "match" if layer_prov_ok else "mismatch", "world:questie")

    code, html = get_html_ask(query)
    m = re.search(r'<img src="(/map-art/(\d+)\.png)" alt="([^"]+)"', html)
    img_ok = code == 200 and m is not None and int(m.group(2)) == want_uimap
    emit(img_ok, f"{name}_html_art_img", m.group(1) if m else "missing", f"/map-art/{want_uimap}.png")
    art_code, art_hdrs, art_body = get(m.group(1)) if m else (0, {}, b"")
    ct = (art_hdrs.get("Content-Type") or art_hdrs.get("content-type") or "").lower()
    png_ok = art_code == 200 and art_body[:8] == b"\x89PNG\r\n\x1a\n"
    emit(png_ok, f"{name}_map_art_http200_png", f"http={art_code}_png={int(art_body[:8] == b'\x89PNG\r\n\x1a\n')}", "http=200_png=1")

    vb = re.search(r'viewBox="0 0 (\d+) (\d+)"', html)
    circles = re.findall(r'<circle cx="([0-9.]+)" cy="([0-9.]+)"', html)
    in_bounds = False
    measured = "no_viewbox_or_circles"
    if vb and circles and m and int(m.group(2)) == want_uimap:
        w, h = int(vb.group(1)), int(vb.group(2))
        in_bounds = w > 100 and h > 100 and all(0 <= float(cx) <= w and 0 <= float(cy) <= h for cx, cy in circles)
        measured = f"{len(circles)}_in_{w}x{h}"
        # Sabotage guard: raw percent coordinates must not sit tiny in a pixel viewBox.
        in_bounds = in_bounds and any(float(cx) > 100 for cx, cy in circles)
    emit(in_bounds, f"{name}_circles_in_pixel_bounds", measured, "all_circles_within_ArtW_ArtH")
    emit("Map art unavailable" not in html, f"{name}_caption_truthful", "sidecar_caption" if "Client sidecar map art" in html else "other", "no_false_unavailable")

# 3. Route/taxi map and dungeon entrance map render sidecar art when served.
route_doc = get_json_ask("how do I get from Stormwind to Ironforge")
rcode_html, rhtml = get_html_ask("how do I get from Stormwind to Ironforge")
rm = re.search(r'<img src="(/map-art/(\d+)\.png)"', rhtml)
route_uimap = ((route_doc.get("view") or {}).get("uimap") or {}).get("id")
if route_doc.get("status") in ("answered", "partial") and route_uimap:
    emit(rcode_html == 200 and rm is not None, "route_map_art_img", rm.group(1) if rm else "missing", f"/map-art/{route_uimap}.png")
else:
    emit(True, "route_map_art_img", "route_not_available_skipped", "when_route_answered")

de_doc = get_json_ask("where is the entrance to Deadmines?")
de_html_code, de_html = get_html_ask("where is the entrance to Deadmines?")
dem = re.search(r'<img src="(/map-art/(\d+)\.png)"', de_html)
de_uimap = (de_doc.get("view") or {}).get("rows", [{}])[0].get("ui_map")
emit(de_uimap is not None and dem is not None and int(dem.group(2)) == int(de_uimap) and de_html_code == 200,
     "dungeon_entrance_art_img", dem.group(1) if dem else "missing", f"/map-art/{de_uimap}.png")

sys.exit(1 if failures else 0)
PY
