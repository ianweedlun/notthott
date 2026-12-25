#!/usr/bin/env bash
# verify_d4b_drawers_icons_trainers_search.sh — probes Q1 RED-6 / YELLOW-2 on a live head + PG DB.
#
# Usage:
#   BASE=http://127.0.0.1:8123 scripts/verify_d4b_drawers_icons_trainers_search.sh
#
# Criteria:
#   C1 /item-sets/1 per-field prov-drawers (layer/source/build), matching copy, hero+list icons.
#   C2 /dungeons/109 per-field prov-drawers, copy, key-aligned max_level_suggestion row.
#   C3 dungeon API fields 109/129/189/229 all carry a provenance entry (or explicit gap).
#   C4 /spells and /item-sets lists + records render icon images where icon_id exists.
#   C5 /trainers/{id} renders the trainer surface (services/positions/fees), not the NPC record.
#   C6 /api/v1/search?q=%00 -> 400 invalid_query; HTML /search?q=%00 -> 400; normal search 200.
set -euo pipefail

BASE="${BASE:-http://127.0.0.1:8123}"
OVERALL=0

fail() { echo "FAIL $1"; OVERALL=1; }
pass() { echo "PASS $1"; }

# --- C1/C2/C3/C4/C5/C6 consolidated python probe ---
python3 - "$BASE" <<'PY' || OVERALL=1
import json
import re
import sys
import urllib.error
import urllib.request

base = sys.argv[1]
failures = []


def check(name, ok, detail=""):
    print(("PASS " if ok else "FAIL ") + name + ((" " + detail) if detail else ""))
    if not ok:
        failures.append(name)


def get(path, expect=200):
    req = urllib.request.Request(base + path)
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read().decode("utf-8", "replace")


# C1: /item-sets/1 drawer + icons
st, html = get("/item-sets/1")
_, is_api_raw = get("/api/v1/item-sets/1")
is_api = json.loads(is_api_raw)
fields = is_api.get("fields") or {}
rows = re.findall(r'<tr[^>]*data-field="([^"]+)"', html)
drawers = html.count("prov-drawer")
icon = fields.get("icon_id")
check("C1.1 item_set1_prov_drawers", st == 200 and drawers >= len(fields) and set(fields) <= set(rows),
      f"status={st} drawers={drawers} fields={len(fields)} rows={len(rows)}")
check("C1.2 item_set1_drawer_labels",
      all(tok in html for tok in ("layer:", "source:", "build:", "rank:")) and drawers > 0)
check("C1.3 item_set1_copy", "expand a row for its layer/source/build provenance" in html)
check("C1.4 item_set1_icon", bool(icon) and f"/icons/{icon}.png" in html and "<img" in html,
      f"icon_id={icon}")

# C2: /dungeons/109 drawer + label mapping
st, html = get("/dungeons/109")
_, d_api_raw = get("/api/v1/dungeons/109")
d_api = json.loads(d_api_raw)
d_fields = d_api.get("fields") or {}
d_rows = re.findall(r'<tr[^>]*data-field="([^"]+)"', html)
d_drawers = html.count("prov-drawer")
check("C2.1 dungeon109_prov_drawers", st == 200 and d_drawers >= 10 and d_drawers == len(d_rows),
      f"status={st} drawers={d_drawers} rows={len(d_rows)}")
check("C2.2 dungeon109_drawer_labels",
      all(tok in html for tok in ("layer:", "source:", "build:", "rank:")) and d_drawers > 0)
check("C2.3 dungeon109_copy",
      "expand a row for its layer/source/build provenance" in html and "The value is the winning statement" in html)
check("C2.4 max_level_suggestion_label",
      "Max level suggestion" in html and "Suggested max level" not in html and "max_level_suggestion" in d_rows)

# C3: dungeon API fields all carry provenance
for did in (109, 129, 189, 229, 3002):
    _, raw = get(f"/api/v1/dungeons/{did}")
    rec = json.loads(raw)
    f = set((rec.get("fields") or {}).keys())
    p = set((rec.get("provenance") or {}).keys())
    missing = sorted(f - p)
    bad_reason = []
    for key in missing:
        pass
    for key in p:
        entry = rec["provenance"][key]
        if entry.get("status") == "not_available" and not entry.get("reason_code"):
            bad_reason.append(key)
    check(f"C3 dungeon_{did}_provenance", len(missing) == 0 and len(bad_reason) == 0,
          f"missing={missing or 'none'} missing_reason={bad_reason or 'none'} gaps={rec.get('gaps')}")

# C4: icons in lists and records (spells + item-sets)
st, html = get("/spells")
spell_imgs = len(re.findall(r"<img\b", html))
_, spell_api_raw = get("/api/v1/spells/116")
spell_api = json.loads(spell_api_raw)
spell_icon = (spell_api.get("fields") or {}).get("icon_id")
_, spell_rec_html = get("/spells/116")
check("C4.1 spells_list_icons", st == 200 and spell_imgs >= 10, f"imgs={spell_imgs}")
check("C4.2 spell_record_icon", bool(spell_icon) and f"/icons/{spell_icon}.png" in spell_rec_html,
      f"icon_id={spell_icon}")

st, html = get("/item-sets")
set_imgs = len(re.findall(r"<img\b", html))
check("C4.3 item_sets_list_icons", st == 200 and set_imgs >= 10, f"imgs={set_imgs}")

# C5: /trainers/{id} renders the trainer surface
st, html = get("/trainers/198")
check("C5.1 trainer_198_surface",
      st == 200
      and "Recorded services (EG Link)" in html
      and "Class trainer list (cjber)" in html
      and "Class spell list with level and fee" in html
      and "MAGE" in html
      and "prov-drawer" in html
      and "/api/v1/trainers/198" in html
      and "Fields &amp; provenance" not in html,
      f"status={st}")
st, html = get("/trainers/927")
check("C5.2 trainer_927_services_positions_fees",
      st == 200
      and "Recorded services (EG Link)" in html
      and "Recorded positions" in html
      and "Recorded costs" in html
      and "Class trainer list (cjber)" in html,
      f"status={st} positions={'Recorded positions' in html} costs={'Recorded costs' in html}")
st, html = get("/trainers/223")
check("C5.3 trainer_223_sets_fees",
      st == 200 and "Set #" in html and "Co-set trainer NPCs" in html and "Fee" in html,
      f"status={st}")
st404, _ = get("/trainers/9099")
st400, _ = get("/trainers/abc")
check("C5.4 trainer_404_400", st404 == 404 and st400 == 400, f"404={st404} 400={st400}")
for cid, tid, cname, cskill in (
    ("C5.5", 1430, "Tomas", "Cooking"),
    ("C5.6", 11031, "Franklin Lloyd", "Engineering"),
):
    st_h, html_t = get(f"/trainers/{tid}")
    st_a, raw_a = get(f"/api/v1/trainers/{tid}")
    api_t = {}
    try:
        api_t = json.loads(raw_a)
    except Exception:
        pass
    svcs = ((api_t.get("recorded") or {}).get("services") or [])
    has_skill = any(s.get("skill") == cskill for s in svcs)
    no_leak = not any(tok in html_t for tok in ("sql:", "Scan error", "driver.Value", "trainer layer unavailable"))
    check(
        f"{cid} trainer_{tid}_text_skill",
        st_h == 200 and st_a == 200 and cname in html_t and f"{cskill} (" in html_t and has_skill and no_leak,
        f"html={st_h} api={st_a} has_skill={has_skill} no_leak={no_leak}",
    )
st542, html542 = get("/trainers/542")
check("C5.7 trainer_542_unchanged", st542 == 200 and "Class trainer list (cjber)" in html542, f"status={st542}")

# C6: NUL/malformed search -> 400 invalid_query
st, raw = get("/api/v1/search?q=%00")
body = {}
try:
    body = json.loads(raw)
except Exception:
    pass
check("C6.1 api_search_nul_400", st == 400 and body.get("error") == "invalid_query",
      f"status={st} body={raw[:80]}")
st, _ = get("/api/v1/search?q=%ff")
check("C6.2 api_search_bad_utf8_400", st == 400, f"status={st}")
st, _ = get("/search?q=%00")
check("C6.3 html_search_nul_400", st == 400, f"status={st}")
st, _ = get("/api/v1/search?q=Worn")
check("C6.4 api_search_normal_200", st == 200, f"status={st}")

sys.exit(1 if failures else 0)
PY

exit "$OVERALL"
