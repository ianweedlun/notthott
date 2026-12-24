# QA-UX-ROUND-20 — Maps v1 live (Card B): flight attribution, enders, pin cards, focus deep links, pan/zoom keyboard, 390px, JS-off

Date: 2026-12-22. Tester: dwight (QA lead, adversarial round).

## Deploy gate (verbatim)

```
deployed_sha   c8ce4ab9b794793a86f38df91d43d675a7b2fdcc37b45805b4527462802ba062
target_sha     c8ce4ab9b794793a86f38df91d43d675a7b2fdcc37b45805b4527462802ba062
manifest_code  c8ce4ab9b794793a86f38df91d43d675a7b2fdcc37b45805b4527462802ba062
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Data provenance (from page footer lines): pins `world:questie 5a68449a (target 1.60.1.69893)`; flight pins `client 1.60.1.71542 TaxiNodes (name-suffix -> AreaTable attribution)`; AreaPOI `client 1.60.1.71542 AreaPOI (world -> UiMap frame)`; eglink pins `world:eglink 36695d33 (target 1.60.1.71542)`; annotations `cjber/tweaks-forever 109698d4 (client 1.60.1.71542)`; art `client 1.60.1.71542 (display-only)`, served from `/map-art/…` sidecar (deploy drop-in per t_469f803c).

## Detector (impeccable, both widths)

| Page | 1440x900 | 390x844 |
|---|---|---|
| `/` | 0 findings, exit 0 | 0 findings, exit 0 |
| `/zones/12` (Elwynn, art) | 0 | 0 |
| `/zones/17` (Barrens, art) | 0 | 0 |
| `/zones/44` (Redridge, art) | 0 | 0 |
| `/zones/1585` (no-table) | 0 | 0 |

Note: the 390 `body-text-viewport-edge` baseline finding on `footer > div` is gone — footer now has horizontal padding at 390. Bonus regression clean.

## Flight attribution (§2.2 method honesty) — PASS

- `/zones/17` Barrens flight layer: Crossroads, Camp Taurajo, Ratchet ONLY. Zero occurrences of Ironforge / Undercity / Southshore / Thunder Bluff anywhere on the page (string census). Thunder Bluff appears once, on a different (giver) row — Mangletooth's context — not as a flight node.
- Method labeled on every zone page: "client 1.60.1.71542 TaxiNodes (name-suffix -> AreaTable attribution)" + exclusion note "…excluded — suffix unresolved or ambiguous (transport/generic/quest-path nodes). Flight networks are faction-specific; this list does not imply cross-faction routes." plus the "21 of 101 TaxiNodes excluded" count. Honest.
- Overlap check: `/zones/1519` (Stormwind City) flight masters = **0 (none in data)** while `/zones/12` (Elwynn) claims 1 — the Stormwind TaxiNode is attributed to Elwynn by AreaTable, exactly one claimant. No double-claim.

## Enders layer + chips + counts parity — PASS

- `enders` chip present on 12/17/44 with SSR toggle links (`?pins=…`), `aria-pressed` state. Chip count == drawn map pins == table rows on all four zone pages (measured by id sets: z12 38/38, z17 67/67, z44 35/35, z1519 69/69 — zero pin-only or row-only ids, no duplicates except the one in YELLOW-2 below).
- Zero-pin layers render an explicit note, not a dead chip: "Named POIs (AreaPOI) **0 (none in data)**", "Dungeon entrances 0 (none in data)".
- "13 of 41 distinct quest enders have no spawn points keyed to zone 17 (not drawn)" — honesty note present. `enders` chip appears and works.

## `?focus=` deep links — PASS (with YELLOW-3)

- `/zones/1519?pins=services&focus=npc-6740`: SSR `pin-focused` on both matching pins + `pin-focused-row` on both rows with **JS off** (plain curl). Client JS then auto-focuses the pin (`focus({preventScroll:true})`) — keyboard lands on the right pin. Good pattern.
- Focus in an unselected layer and unknown ids (`npc-999999`, `npc-288` on 12) → 200 + explicit `.zone-focus-note`: "No pin for X on this map — no pin with that focus id exists in any layer for this zone." Honest, no dead highlight.
- Gap: flight-master pins cannot be focused by any key — see YELLOW-3.

## Pan/zoom (JS, art pages) — PASS

Verified on `/zones/17` with real CDP input + key events:
- Keyboard on focused control: `+` 100%→150%→…→clamps at **400%** (1–4× hold); `−` steps down; arrow keys pan (Left/Right/Down) and zoom (Up/Down step ×1.25); `Home` resets to 100%; `Escape` resets. `aria-live="polite"` region announces "Zoom N%" on every change.
- Wheel zoom works (deltaY −120 → zoom in). Double-click toggles in/out of a zoomed state (100% ↔ 250%).
- Drag pan verified with real `Input.dispatchMouseEvent` press/move/release: transform `translate(-179.25px, -119.5px)` → `translate(-271.25px, -188.5px)`.
- `touch-action: none` only on `.zone-map-zoomable` (the frame); body/chips remain `auto` — no page-scroll trap. Pinch handlers present in JS.
- Schematic-with-controls: not exercisable live — every tested art-backed zone now renders client art (Redridge included); the no-map zone (1585) renders no SVG at all, so there is no live page where a schematic coexists with zoom controls. Structure-wise controls render only inside the art frame.

## Pin cards — PASS

- Hover shows `.zone-pin-card` (`notthott-tip` grammar); keyboard focus (`focusin`, native) opens it too; Escape hides; `aria-describedby="zone-pin-card"` on pins.
- No hover-only facts: card content (kind, id, name, layer, zone %, precision, source) is exactly the table row content. Every pin links to its record page.

## 390px — PASS

- `documentElement.scrollWidth == clientWidth == 390` (0px overflow) on all five pages (detector + explicit measurement).
- Pin hit target measured, not eyeballed: hit circle `r=34` viewBox units, frame 358px / viewBox 1002 → scale 0.357 → **24.30px** rendered diameter (≥24px floor). 12px floor respected.
- Zoom buttons 36×36px, chips 33px tall, chips wrap into 3 rows. Zero console errors observed across all scripted interactions (window error listeners; no `error`/`unhandledrejection` events fired).

## JS-off / v0 semantics parity — PASS

- Pages are fully SSR: 3 inline scripts only, no external JS; chips are links; focus highlight is SSR classes. `/zones/44`, `/zones/17`, `/zones/1585` carry v0 semantics (pin table with name/kind/coords/precision/source, quest list with `#quest-` anchors, `#pin-…-row` anchors — 36/98/36 quest anchors present and resolvable) plus the new enders layer and flight fix.
- `/zones/1585` renders the explicit `area_not_in_client_table` state per the openapi contract.

## API parity

- `https://notthott.weedlun.me/api/v1/openapi.json` parses and validates structurally (OpenAPI 3, 14 paths). Zone route documents SSR HTML semantics, `pins` filter, 404 and `area_not_in_client_table` — matches live behavior.
- Contract drift: see RED-1.

## Findings

### RED-1 — openapi `/zones/{zoneId}` contract drift: `enders` layer missing from `pins` enum, `focus` param undocumented
- Deployed sha `c8ce4ab…`, build key `8974db19…`.
- Repro: `curl -s https://notthott.weedlun.me/api/v1/openapi.json | jq '.paths["/zones/{zoneId}"].get'` — `pins` description reads "(givers, flight-masters, dungeon-entrances, services, pois)"; the shipped page ships and draws an `enders` layer (chip "Quest enders 28" on /zones/17). The `focus` query parameter (shipped, SSR-verified) is absent from the parameter list.
- Expected: contract matches shipped behavior (`enders` in the enum; `focus` documented as string, "no-match renders an explicit note").
- Impact: any consumer building against the spec omits the enders layer and focus deep links. Docs-only fix, but it is the shipped contract.

### YELLOW-1 — duplicate DOM `id` when two pin sources resolve the same NPC (`/zones/1519`)
- `pin-services-6740-0` appears twice (Innkeeper Allison as innkeeper via `world:questie 5a68449a` at 60.39,75.27 AND as vendor via `world:eglink 36695d33` at 60.22,75.42); `pin-services-6740-0-row` likewise duplicated. Invalid HTML; `#pin-services-6740-0` hash resolves only to the first pin; the two table rows are ambiguous under the anchor.
- Honest provenance (two sources, both labeled), but the id suffix must disambiguate (e.g. source index) — same suffix policy that already distinguishes multi-spawn pins (`-0`, `-1`, `-2`).

### YELLOW-2 — flight-master pins are unreachable via `?focus=` under any key
- `/zones/17?pins=flight-masters&focus=taxi-25`, `focus=flight-25`, `focus=npc-8997` (the actual Crossroads flight master) all return the "no pin with that focus id exists in any layer" note while the Crossroads pin (id `pin-flight-masters-25-0`) is drawn and its layer selected.
- Flight pins are keyed by TaxiNode id, npc-keyed focus never matches them. The note stays honest, so this is a contract gap, not a lie: as shipped, deep links cannot target any flight master. Either key flight pins `taxi-<id>` in the focus matcher or document the exclusion in the openapi `focus` description (overlaps RED-1).

### WHITE (grumbling, no ticket)
- Double-click zoom-in lands at 250%, `+` steps at 150% — the toggle factor is not a step multiple; harmless, but a 200% toggle would feel more intentional.
- Horse-emoji page titles on zone pages (known harness artifact, ignored).

### GREEN (worth keeping)
- The `?focus=` SSR-highlight + JS auto-focus-with-preventScroll pairing: the deep link works with JS off and lands keyboard focus when JS is on. This is the right template for any future "highlight X from URL" feature.
- Per-source double pins with fully labeled provenance (YELLOW-1's cause) is the honest way to show conflicting sources — keep the data, just fix the id suffix.

## Verdict

**PASS** (1 RED, 2 YELLOW, all non-blocking of the core Maps v1 acceptance criteria; every §3/§4 Card B acceptance bullet checked and met except the openapi contract completeness in RED-1).

Regression: record pages spot-checked 200 (`/npcs/3292`, `/quests/89`, `/quests/1718`, `/spells/87`, `/items/19019`); detector clean on `/npcs/3292` @390; QA-11/12/13 GREEN items live in rounds 16–19 remain on record — zone work touched only zone_map/server paths.

Report committed by explicit path on worktree of `c8ce4ab`. Nothing pushed.
