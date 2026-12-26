#!/usr/bin/env bash
# verify_dungeons_detail_depth.sh — Verify #277 (D-D1) dungeon record boss->NPC
# links and "Getting there" block on /dungeons/{id}, with /api/v1/dungeons/36
# payload unchanged.
#
# Usage:
#   bash scripts/verify_dungeons_detail_depth.sh <CANDIDATE_BASE_URL> [REF_BASE_URL]
#   BASE=http://127.0.0.1:PORT [REF_BASE=http://127.0.0.1:BASEPORT] bash scripts/verify_dungeons_detail_depth.sh
#
# Emits one `PASS|FAIL <criterion> <measured> <threshold>` line per criterion and
# exits 0 only when every criterion passes.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASE="${1:-${BASE:-http://127.0.0.1:8124}}"
REF_BASE="${2:-${REF_BASE:-}}"

python3 - "$BASE" "$REF_BASE" "$REPO_ROOT" <<'PY'
import json
import re
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

base = sys.argv[1].rstrip("/")
ref_base = sys.argv[2].rstrip("/")
repo_root = sys.argv[3]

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


def get(path):
    st, raw = get_raw(base + path)
    return st, raw.decode("utf-8", errors="replace")


class Extractor(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.skip = 0
        self.text_parts = []
        self.links = []  # (href, inner_text)
        self._cur_href = None
        self._cur_text = []

    def handle_starttag(self, tag, attrs):
        if tag in ("script", "style", "noscript"):
            self.skip += 1
        if self.skip:
            return
        if tag == "a":
            href = dict(attrs).get("href", "")
            self._cur_href = href
            self._cur_text = []

    def handle_endtag(self, tag):
        if tag in ("script", "style", "noscript"):
            if self.skip:
                self.skip -= 1
            return
        if self.skip:
            return
        if tag == "a" and self._cur_href is not None:
            self.links.append((self._cur_href, "".join(self._cur_text)))
            self._cur_href = None
            self._cur_text = []

    def handle_data(self, data):
        if self.skip:
            return
        self.text_parts.append(data)
        if self._cur_href is not None:
            self._cur_text.append(data)


def parse(html_text):
    ex = Extractor()
    ex.feed(html_text)
    text = re.sub(r"\s+", " ", "".join(ex.text_parts)).strip()
    return text, ex.links


overall = 0

# C1: /dungeons/36 matched boss [Name] NPC links, no Sneed Sneed, unmatched Rhahk'Zor note
st36, b36 = get("/dungeons/36")
t36, l36 = parse(b36)
npc_links = {href: txt for href, txt in l36 if href.startswith("/npcs/")}
want_ids = {"/npcs/643", "/npcs/3586", "/npcs/1763", "/npcs/647", "/npcs/646", "/npcs/645", "/npcs/639"}
c1_bad = []
if st36 != 200:
    c1_bad.append(f"status={st36}")
if set(npc_links) != want_ids:
    c1_bad.append(f"npc_hrefs={sorted(npc_links)}")
for href in want_ids:
    if npc_links.get(href, "").startswith("[") is False or not npc_links.get(href, "").endswith("]"):
        c1_bad.append(f"not_bracketed:{href}={npc_links.get(href)!r}")
if "Sneed Sneed" in t36:
    c1_bad.append("has_Sneed_Sneed")
if "derived_name_match" not in t36:
    c1_bad.append("missing_derived_name_match")
if "Rhahk'Zor" not in t36 or "no exact-name NPC match" not in t36:
    c1_bad.append("missing_rhahk_note")
if any("Rhahk" in txt for _, txt in l36):
    c1_bad.append("rhahk_linked")
print(f"{'PASS' if not c1_bad else 'FAIL'} C1 boss_npc_links npc_links={len(npc_links)} failures={c1_bad} expected_7_bracket_links_no_doubles")
if c1_bad:
    overall = 1

# C2: /dungeons/36 derived "Getting there" exact binding copy + zone_not_recorded
want_derived = "Entrance map: [Westfall] (38.2, 77.5) on UiMap 1436 — derived from entrance UiMap (annot:cjber, build 1.60.1.71542); zone not recorded in client dungeon data."
c2_bad = []
if want_derived not in t36:
    c2_bad.append("missing_exact_derived_copy")
if ("href=\"/zones/40\"" not in b36) or ("/zones/40", "[Westfall]") not in l36:
    c2_bad.append("missing_westfall_link")
if "zone_not_recorded" not in t36:
    c2_bad.append("missing_zone_not_recorded_token")
if "Entrance: [Westfall]" in t36:
    c2_bad.append("bare_entrance_label_present")
if "1.60.1.71619" not in t36:
    c2_bad.append("client_build_missing")
print(f"{'PASS' if not c2_bad else 'FAIL'} C2 derived_getting_there failures={c2_bad} exact_dwight_copy_and_gap_token")
if c2_bad:
    overall = 1

# C3: /dungeons/70 client zone statement wins
st70, b70 = get("/dungeons/70")
t70, l70 = parse(b70)
want_client = "Entrance: [Uldaman] (35.2, 10.3) on UiMap 1418 — zone from client dungeon data"
c3_bad = []
if st70 != 200:
    c3_bad.append(f"status={st70}")
if want_client not in t70:
    c3_bad.append("missing_client_copy")
if ("/zones/1337", "[Uldaman]") not in l70:
    c3_bad.append("missing_uldaman_zone_link")
if "Entrance map:" in t70 or "derived from entrance UiMap" in t70:
    c3_bad.append("derived_label_leaked_into_client")
print(f"{'PASS' if not c3_bad else 'FAIL'} C3 client_zone_wins status={st70} failures={c3_bad} uldaman_client_copy")
if c3_bad:
    overall = 1

# C4: /dungeons/2720 neither entrance nor zone -> honest note
st2720, b2720 = get("/dungeons/2720")
t2720, l2720 = parse(b2720)
c4_bad = []
if st2720 != 200:
    c4_bad.append(f"status={st2720}")
if "No entrance or zone recorded in this build." not in t2720:
    c4_bad.append("missing_honest_missing_note")
if "zone_not_recorded" not in t2720:
    c4_bad.append("missing_zone_not_recorded_token")
print(f"{'PASS' if not c4_bad else 'FAIL'} C4 neither_honest_note status={st2720} failures={c4_bad} exact_note")
if c4_bad:
    overall = 1

# C5: /api/v1/dungeons/36 JSON unchanged (byte-identical vs REF_BASE when given)
st_api, raw_api = get_raw(base + "/api/v1/dungeons/36")
c5_bad = []
if st_api != 200:
    c5_bad.append(f"status={st_api}")
try:
    doc = json.loads(raw_api.decode("utf-8"))
    if doc.get("id") != 36 or doc.get("fields", {}).get("zone_id") is not None or doc.get("fields", {}).get("entrance", {}).get("ui_map") != 1436:
        c5_bad.append("api_shape_changed")
except Exception as exc:  # noqa: BLE001
    c5_bad.append(f"json_parse:{exc}")

mode = "contract"
if ref_base:
    mode = "byte_identical"
    st_ref, raw_ref = get_raw(ref_base + "/api/v1/dungeons/36")
    if st_ref != 200 or raw_api != raw_ref:
        c5_bad.append(f"bytes_differ_vs_ref(cand={len(raw_api)}B/{st_api},ref={len(raw_ref)}B/{st_ref})")
print(f"{'PASS' if not c5_bad else 'FAIL'} C5 api_json_unchanged mode={mode} bytes={len(raw_api)} failures={c5_bad} unchanged")
if c5_bad:
    overall = 1

# C6: density Method M reading on /dungeons/36 <= 800
reading = measure_html(b36)["reading"]
c6_ok = reading <= 800
print(f"{'PASS' if c6_ok else 'FAIL'} C6 density_reading reading={reading} cap=800")
if not c6_ok:
    overall = 1

sys.exit(overall)
PY
