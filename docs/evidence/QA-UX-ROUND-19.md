# QA-UX-ROUND-19 — ask-graphics Card C live: route view (SVG+table, no-path honesty, eval-06, OpenAPI)

Date: 2026-12-22 · QA: dwight · Round number: 19 (next free after QA-UX-ROUND-18)
Spec: `docs/evidence/ASK-GRAPHICS-BRIEF.md` §1.5 + §3 + §4.2 (Q8–Q11 slice) + §4.3 Card C acceptance.

## 0. Deploy-SHA gate — MATCH

```
deployed_sha   a1e26b3ae5c27111edb6b299100860cff6a916423864918c665bee4099275b03
target_sha     a1e26b3ae5c27111edb6b299100860cff6a916423864918c665bee4099275b03
manifest_code  a1e26b3ae5c27111edb6b299100860cff6a916423864918c665bee4099275b03
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Target = Card C merge a1e26b3 (PR #75). Site build 1.60.1.71542, key 8974db19…, data export wowf-1.60.1.71542 + world-questie-5a68449a-v2.

## 1. Route answer (Q8) — PASS with 1 RED

`/ask?q=how do I get from Stormwind to Ironforge`:

- API: `status=answered`, `view.kind=route`, `mode=flight`, `from`/`to` (taxi_node 2/6, map %), `legs=[{path_id 13, cost 50, node_count 62, length_yards_3d 7757.3, points 62}]`, `rows` 1 per leg, `alt` present, `gaps` flight_time_unavailable + cost_is_currency, `provenance` on `uimap.art` ("client UiMapArt 1.60.1.71542 (sidecar…)"). Matches brief §1.5 field-for-field.
- SSR: `<svg viewBox="0 0 1002 668" role="img" aria-label="Flight route from Stormwind, Elwynn to Ironforge, Dun Morogh: 1 leg(s). No flight time is recorded in the client tables.">` + table `Showing 1 of 1 legs`, one row per leg ("Path 13 · cost 50 · 62 path nodes · length 7757.3 yards (3D)"). JS-off: full figure+table in the raw HTML (curl, no JS). ✓
- Art: sidecar not served for UiMap 1415 → schematic grid with honest caption "Map art unavailable for UiMap 1415 — schematic grid, not client art." — exactly the §3.6 fallback contract. No broken image. ✓
- Console errors: 0. 390px: `scrollWidth 390 = innerWidth` (no overflow); sub-12px text: 0; targets <24px in the route card: 0.
- **RED-1 (visual): endpoint labels render larger than the page H1.** SVG text nodes carry fixed `font-size="44"` in map units; at 1440 the 659px-wide frame scales that to ~29px rendered vs the 28px `h1`. Bold 29px endpoint names dominate what the brief calls a "quiet panel" (§3.2). Every answered route at desktop shows this. Repro: `/ask?q=how do I get from Stormwind to Ironforge` at ≥1200px. Expected: labels ≤ ~20px rendered (or sized so they never exceed body-heading scale). Fix is one constant (44 → ~18–22 units) or non-scaling label sizing.

## 2. No-path honesty (Q10) — PASS

`Stormwind → Orgrimmar`: `status=not_found`, `reason=route_no_path`, `view=null`, **no `<svg>`/`polyline` in the HTML at all**; copy: "No taxi path from Stormwind, Elwynn to Orgrimmar, Durotar in 1.60.1.71542; boats and zeppelins are not in the data yet. No line drawn." Trace chips `route_no_path · build 1.60.1.71542 · hotfix applied`. Never `clarify`. Faction reality respected — no cross-faction/cross-continent line is invented anywhere (directed BFS only). ✓

## 3. Edge cases (missing data) — PASS

Export has 14 TaxiPath rows with a missing endpoint node and 11 TaxiNodes with no path (verified by SQL against `wowf-1.60.1.71542.sqlite`):

- Orphan node as destination — `Stormwind → Northshire Abbey` (node 1, no path): `not_found`/`route_no_path`, view null, honest copy, no crash. ✓
- Zeppelin ghost node — `Stormwind → Generic, World target for Zeppelin Paths` (node 24, reachable only via missing node 0): `not_found`/`route_no_path`, no crash, no fabricated route. ✓
- Ambiguous duplicate nodes — `Stormwind → Booty Bay`, `→ Powderfuse Port`: `ambiguous`/`route_place_ambiguous`, view null, candidates named, no graphic. ✓
- Unknown place — `Stormwind → Valaar`: `not_found`/`route_place_not_found`. ✓
- Multi-leg — eval expects `Stormwind → Darkshire` = path 23, 1 leg, cost 330, 20 nodes (brief §4.2 Q9 sketched 2 legs 6/250; a direct path 23 exists in the export — deviation recorded in the eval row's notes, not silently accepted). Live matches the eval expectation. ✓

## 4. Eval + harness — PASS

- `ask-eval-06.csv` exists, canonical 40-column header, CRLF, 6 route rows in brief format.
- Harness run (private export + world layer): **6/6 passed, 0 failed, parse_failures=0, false_answers=0, exit 0**.
- `git diff 030fd71..HEAD` on ask-eval-02/03/04/05.csv: **empty** — untouched.

## 5. API contract — PASS

- Live payloads validate against the served OpenAPI `AskResult` (`validate_schema` from `test_openapi_contract.py`): answered route ×2, not_found ×2, clarify, answered non-view (item fact) — all VALID.
- `view: null` on every miss (not_found/ambiguous/clarify) — verified on 4 miss shapes.
- Determinism: same query twice → byte-identical JSON and byte-identical HTML for Ironforge / Orgrimmar / Darkshire (sha256 equal pairs). ✓

## 6. Detector (impeccable v4.13.20) — triaged

4 runs: route answer + no-path answer × 1440x900 / 390x844.

- Route answer: 1 finding `nested-cards` (warning) on `div.route-map-frame` → **WHITE**: the map panel inside the ask card is the brief-mandated quiet panel (§3.2), visually clean in the screenshot; detector slop heuristic, not a defect.
- No-path answer: 0 findings at both widths.

## 7. Regressions — GREEN

Worn Shortsword item-level answered; spell 87 answered; "what quests are in Redridge" → answered `view.kind=area`; Arcanite Reaper → ambiguous; `/quests/118`, `/items/19019`, `/zones/44` all 200.

WHITE note: `where is Jitters` currently resolves as item.fact → honest `not_found` — locate view is Card D, not in this build; not a Card C regression.

## Tickets

| # | Sev | Finding | Evidence |
|---|-----|---------|----------|
| RED-1 | RED | Route endpoint SVG labels at fixed 44 map units → ~29px rendered at 1440, larger than the 28px h1; dominates the quiet map panel on every answered desktop route | `font-size="44"` on `svg text`, viewBox 1002×668, frame 659px; screenshot in session; repro `/ask?q=how do I get from Stormwind to Ironforge` @1440 |
| WHITE-1 | WHITE | Detector `nested-cards` warning on `.route-map-frame` | Brief §3.2 mandates the panel; visually clean |
| WHITE-2 | WHITE | `where is Jitters` → item.fact not_found (locate view is Card D) | Honest miss, pre-existing intent routing |

## Verdict

**PASS with 1 RED** — Card C matches brief §1.5/§3/§4.3 on deployed `a1e26b3`; all functional, honesty, eval, OpenAPI and determinism checks green. RED-1 (oversized endpoint labels) is a one-constant visual fix that should ride along with the next ask-graphics card rather than block Card C.
