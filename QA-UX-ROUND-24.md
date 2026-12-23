# QA Round 24 — Maps v1 QA-20 fix + Card C spawn mini-maps

Date: 2026-12-23 · Assignee: dwight (card t_bfc7cd7a) · Verdict: **PASS** (no new findings)

(Numbering: ROUND-21.md = 3D model viewer pre-merge, ROUND-22.md = ask-graphics Card B,
ROUND-23.md = Filters fix batch — this card's live round files as 24.)

## Deploy gate (check-sha.sh 7199e7ba…)

```
QA ROUND 24 — Maps v1 QA-20 fix (8f315fe) + Card C (46e66c9) on deployed 7199e7b
deployed_sha   7199e7ba7c107e128c0d118679773c12117ae3b35000157a04d53acde7eef9d1
target_sha     7199e7ba7c107e128c0d118679773c12117ae3b35000157a04d53acde7eef9d1
manifest_code  7199e7ba7c107e128c0d118679773c12117ae3b35000157a04d53acde7eef9d1
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

## Round-20 fix verification (RED-1 / YELLOW-1 / YELLOW-2) — all fixed

- **RED-1 (openapi /zones/{zoneId} pins)**: `/api/v1/openapi.json` pins description now lists
  `enders` in the layer ids and a `focus` parameter is documented (params: zoneId, pins, focus,
  with kind grammar `npc-<id>`, `taxi-<TaxiNodeId>` (+ `taxinode-` alias), `poi-<AreaPOIId>`,
  `dungeon-<MapID>`). Fixed.
- **YELLOW-1 (duplicate DOM ids, /zones/1519 npc-6740)**: full-page `id="…"` dedupe sweep on
  `/zones/1519?pins=givers,enders,services,dungeon-entrances` — zero duplicate ids; same on
  `/npcs/68`. Fixed.
- **YELLOW-2 (flight pins deep-linkable)**: `/zones/17?pins=flight-masters&focus=taxi-25`
  renders server-side "Focused pin: Crossroads, The Barrens (flight master) at 51.50%, 30.41%"
  with focus ring and highlighted table row, JS off. Error paths honest: `focus=taxi-99999` →
  "No pin for taxi-99999 …"; a focus in an unselected layer names the layer to add. Fixed.
  - Correction to the Round-20 note, not a defect: zone 1519 is Stormwind City, not The Barrens
    (zone 17). Barrens shows exactly its 3 flight masters (TaxiNodes 25/77/80, verified against
    wowf-1.60.1.71542). Stormwind City's flight-masters layer reads "0 (none in data)" with the
    exclusion provenance line (21/101 TaxiNodes excluded, suffix unresolved) — honest, matches DB.

## Card C — spawn mini-maps on /npcs/{id} and /objects/{id}

- **Counts vs SQL** (world-questie 5a68449a377a): `/npcs/6740` (Innkeeper Allison) — 1 pin,
  1 table row, SQL `{"1519": 1}` ✓. `/npcs/68` — 25 pins on the Stormwind map, 25 rows,
  SQL `{"1519": 25, "12": 2}` ✓ with the multi-zone corrected note: "This record also has spawn
  points in other zones, not shown on this map: Elwynn Forest (zone 12) — 2 points. The map
  above shows the zone group with the most points (25 points)." ✓
- **No-spawn honest state**: `/npcs/1` and `/objects/654278` (0 spawns in SQL) render an
  explicit "No spawn points in the world layer for this record." — no invented pins. ✓
- **Object pages with spawns**: `/objects/31`, `/objects/32`, `/objects/33` — 1 pin each
  (matches SQL). ✓ (`/objects/177` is a valid 404; object ids probed from the /objects index.)
- **Provenance**: pins "world:questie 5a68449a (target 1.60.1.69893) — zone % (approximate)";
  art "client 1.60.1.71542 (display-only)". Per convention. ✓
- **JS-off parity**: spawn pin table ("the no-JS equivalent of the map") fully SSR; zone-map
  focus highlighting is server-side. ✓
- **Pan/zoom + keyboard (CDP, /npcs/6740)**: zoom-in ×2 → "Zoom 225%" with translate/scale
  applied; ArrowLeft pans; ArrowUp zooms (125%); Escape/Home reset to 100%; pins are
  `<g tabindex="0">` focusable. No console errors. ✓
- **390×844 (/npcs/6740)**: `scrollWidth − clientWidth = 0` (no horizontal overflow); pin hit
  target ≈30px; zoom buttons 36×36px. ✓
- **Impeccable detector**: `/npcs/6740` and `/zones/1519` — 0 findings at 1440×900 AND 390×844.
  (The 2026-12-22 baseline footer finding at 390 is no longer present on these pages.)

## Regression

`/npcs/3292` `/quests/89` `/quests/1718` `/spells/87` `/items/19019` — all 200 on 7199e7b.
JS-off v0 zone anchors intact (`/zones/1519` still emits `id="quest-212"` … 287 anchors total).

## Findings (pragmatism filter)

- None new. WHITE (discarded): two no-spawn phrasings across npc/objects states — both
  explicit and honest.
- GREEN (future beat): spawn mini-map and zone map now share the same zoom/keyboard/table
  pattern — worth recording as a map-component pattern in DESIGN.md when Maps v2 starts.

## Verdict

**PASS** on deployed 7199e7b. All three Round-20 findings verified fixed; Card C spawn
mini-maps verified end-to-end (counts, honesty states, JS-off, keyboard, 390px, detector).

— dwight, QA round 24, 2026-12-23
