# QA Round 25 — ask-graphics Card D: locate view (live)

Date: 2026-12-23 · Assignee: dwight (card t_7470a2fc) · Verdict: **PASS with 1 RED (page/API gap), 2 YELLOW**

(Numbering: ROUND-24.md = Maps v1 QA-20 fix + Card C mini-maps — this card's round file as 25.)

## Deploy gate (check-sha.sh, no arg = origin/main)

```
deployed_sha   5451d572695de5c7bff9d15d382fa4dbfc2621d605180da84cc5ce1db9a09b66
target_sha     5451d572695de5c7bff9d15d382fa4dbfc2621d605180da84cc5ce1db9a09b66
manifest_code  5451d572695de5c7bff9d15d382fa4dbfc2621d605180da84cc5ce1db9a09b66
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Data provenance: site build 1.60.1.71542 (key 8974db19…); world layer `world-questie-5a68449a377a-v2`
(target 1.60.1.69893) as reported in the live chips themselves.

## What this round covered

Card D locate view on deployed `5451d57` (PR #92). Brief: docs/evidence/ASK-GRAPHICS-BRIEF.md §1.3, §2 (L1–L8),
§3, §4.2. Note: the local clone was still at `61e8f3c`; Card D files were checked out from
`origin/main` for the offline test/eval runs (working tree now matches `origin/main` for those
files; the staged `docs/evidence/QA-UX-ROUND-24.md` belongs to a prior card and was not touched).

## §4.2 locate rows (Q1–Q7) — API envelope

Probed `/api/v1/ask` for all eight L-rows; every envelope matched §1.3 and the eval expectations:

| Row | Result |
|---|---|
| L1 `where is Jitters` | answered · npc 288 · Duskwood 10/1431 · 1 pin (18.38, 56.37) · `precision: approx` · `world:questie 5a68449a (target 1.60.1.69893)` ✓ |
| L2 `where is the giver of quest 6` | answered · quest 6 · zone 9 → UiMap 1429, spawn zone 12 named in `a-body` copy ("Spawns keyed to zone(s) 12; quest zone 9") ✓ — honest dual-zone statement |
| L3 `what do I kill for quest 9` | answered · giver 233 (1) + target 114 (35) = 36 pins, Westfall 1436, `total_matching 36 / cap 120`, no truncation ✓ |
| L4 `what do I do for quest 5` | answered · giver 288 + finisher 272 · gap `quest_objectives_missing=1` · copy says "no objectives recorded in the world layer", never asserts "talk quest" ✓ |
| L5 flight master Redridge | answered · zone 44 · taxi 5 (25.34, 58.99) · `precision: client` · chip "client TaxiNodes 1.60.1.71542 · client precision" ✓ |
| L6 `what do I kill for quest 6` | answered · giver/finisher 823 1 pin · zero-pin `target-182` layer present with `total: 0` · gap `target_npc_missing=1` ✓ (envelope only — see RED-1) |
| L7 `where is Stormwind` | ambiguous · `view: null` · 21 candidates incl. NPC 68, taxi 2, zone 1519 ✓ |
| L8 `where is NPC 999999` | not_found · `npc_not_found` · `view: null` · no suggestions, no graphic ✓ |

## Rendered page (HTML, 1440 + 390)

- SSR/JS-off parity: figure `<svg role="img">` with `aria-label`, `<img /map-art/N.png>` art, table,
  stacked `<ol class="locate-list">`, chips, provenance `<details>` all present in raw HTML —
  content identical with JS disabled ✓.
- Provenance chips per layer ("Quest giver: world:questie 5a68449a (target 1.60.1.69893) ·
  approximate · 1 of 1 pins"), mono, "showing X of Y" grammar present; trace keeps build/hotfix ✓.
- Pins link to records (`/npcs/288`, `/npcs/823`); no link anywhere for NPC 182 (grep: 0 hits) ✓.
- Escape check: `Jitters&#x27;` in markup — data values escaped ✓.
- Determinism: two identical fetches of the Jitters page → byte-identical HTML ✓.
- 390×844 (real viewport via CDP, not shrink-to-fit): `scrollWidth == 390` on all four probed
  locate/ambiguous pages — no horizontal scroll; ≤520px media query swaps table for stacked list ✓.
  Hit area = transparent `r=34` circle → ~26px tap target at 390 (≥24px) ✓.
- Art fallback: sidecar now covers every probed classic zone (Durotar 1411 … Winterspring 1452, all
  `art.kind: sidecar`, `/map-art/1429.png` → 200), so the live schematic-grid path cannot be
  triggered by zone choice. Verified offline instead: `toolkit/tests/test_ask_locate.py` 21/21 pass
  (covers the grid + "schematic — not client art" caption path); live envelope self-describes the
  fallback ("schematic grid when the sidecar is not served"). Not live-exercisable on this deploy —
  recorded as a coverage note, not a defect.

## Eval + OpenAPI

- `ask-eval-06.csv`: 21 lines = header + 20 rows (locate 8 / route 6 / chain 6) ✓.
- Offline harness (`--db wowf-1.60.1.71542.sqlite --world-db world-questie-5a68449a377a-v2.sqlite`):
  **eval-06 20/20, eval-02 93/93, eval-03 9/9, eval-04 14/14, eval-05 31/31 — 167/167 green,
  nothing loosened.**
- Live `/api/v1/openapi.json`: `AskMapView`/`AskMapLayer`/`AskMapPoint` schemas match the live
  envelopes field-for-field (mode enum `locate`, layer kind enum `pins|flight|pois`, required list
  fully present on live responses) ✓.

## Impeccable detector

- `/ask?q=where is Jitters`, `q=what do I kill for quest 9`, `q=what do I kill for quest 6`:
  **0 findings at 1440×900 AND 390×844.**
- `/ask?q=where is Stormwind`: 2 warnings at 1440 (line-length 118 chars on `div.a-body`;
  nested-cards on `div.cands`), 1 at 390 (line-length) → YELLOW-1 below.

## Findings

| ID | Class | Finding | Evidence |
|---|---|---|---|
| RED-1 | RED | **Locate page drops the missing-target honesty contract the API keeps.** For `what do I kill for quest 6` the API envelope carries gap `target_npc_missing=1` and a zero-pin `target-182` layer, but the rendered HTML card contains no trace of either: no "NPC 182 is not in the world layer; no pin drawn" copy (§3.4), no "none in table" chip for the empty layer (§3.3), no `area-gaps` paragraph, and the string "182" does not occur in the page at all. The user sees one happy pin and is never told a kill target is missing — a silent partial answer, exactly what the brief forbids ("'No data' is not a blank card … not a zero-state that looks like success"). Class: every quest-locate whose objective target does not resolve to an NPC with spawns. Fix path already exists in the codebase: L4's `area-gaps` gap paragraph + per-layer chips; render zero-pin layers with a "none in table" chip and the target-missing gap line. | Live HTML for `/ask?q=what do I kill for quest 6` on `5451d57`: grep "182" = 0 hits, "world layer" = 0 hits; API JSON has the gap + layer |
| YELLOW-1 | YELLOW | Ambiguous-locate candidates render as a 118-char run-on prose sentence in `a-body` (22 candidates listed inline) before the candidate chips that repeat them. Detector `line-length` warning at both 1440 and 390; at 390 it is a wall of text above the already-linked chips. Suggest trimming the prose to the first ~5 candidates + "… and N more — pick below" so the chips are the only candidate surface. | Detector output; screenshot at 390 (candidate wall) |
| YELLOW-2 | YELLOW | Copy defect on every answered locate card: `a-body` and caption read "1 pin(s). on the Northshire Valley map" — "(s)" abbreviation plus a lowercase clause after a full stop, on every locate answer. Pluralize properly ("1 pin", "36 pins") and join with a comma/dash: "1 pin on the Northshire Valley map (UiMap 1429)". | Live HTML, all probed locate pages |

## Carried (not new)

- **Round-19 RED-1 (route endpoint labels `font-size="44"` → ~29px rendered at 1440) is still
  unfixed on `5451d57`** — `server.py:4611/4614`. Round 22 already flagged it as "supposed to ride
  with Card B and didn't"; Card D is the second missed ride. This round's scope is locate, so no
  new ticket — but it now needs a dedicated one-line fix card instead of waiting on the next
  ask-graphics card.

## Triage (pragmatism filter)

- RED-1 → RED: real defect, every quest-locate with an unresolvable target silently under-reports.
- YELLOW-1 → YELLOW: valid, niche (ambiguous-locate answers only).
- YELLOW-2 → YELLOW: real but cosmetic copy flaw on the standard path.
- WHITE (discarded): "(s)" pluralization grumbling folded into YELLOW-2; detector nested-cards on
  `.cands` is the established candidates pattern from the ask view.
- GREEN (worth stealing): L2's dual-zone honesty ("Spawns keyed to zone(s) 12; quest zone 9") is
  exactly right — reuse that grammar when the route/chain views grow cross-zone cases.

## Verdict

**PASS with 1 RED (page/API divergence on missing-target locate), 2 YELLOW.** Envelope, eval,
OpenAPI, determinism, SSR/JS-off parity, 390 layout, and detector are all green on deployed
`5451d57` = target `5451d57` (site build 1.60.1.71542, key 8974db19…). RED-1 is a server-side
render gap (the honest data is already in the envelope) and should be a small `_ask_map_html`
change plus an eval/HTML assertion.
