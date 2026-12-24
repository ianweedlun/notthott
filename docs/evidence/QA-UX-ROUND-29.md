# QA Round 29 — ask-graphics Card D: locate fix re-attack (QA-25 RED-1 + carried QA-19 route font)

Date: 2026-12-23 · Assignee: dwight (card t_a1192756) · Verdict: **PASS — 0 RED, 0 YELLOW**
(all prior findings closed; detector findings triaged below)

(Numbering: card said 26, but ROUND-26/27/28 were taken by the Reputation, F5-parity and
chain-view rounds — this file takes the next free number.)

## Deploy gate (check-sha.sh, card sha 04d7c1c from t_df2e7622)

```
deployed_sha   04d7c1c464366548b7c87a11763eb4d6792d00d123eeabdbf0b31b7157d427d8
target_sha     04d7c1c464366548b7c87a11763eb4d6792d00d123eeabdbf0b31b7157d427d8
manifest_code  04d7c1c464366548b7c87a11763eb4d6792d00d123eeabdbf0b31b7157d427d8
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Data provenance: site build 1.60.1.71542 (key 8974db19…); world layer
`world:questie 5a68449a (target 1.60.1.69893)` as reported in the live chips.

## Prior findings — closure

| Prior | Status | Evidence on `04d7c1c` |
|---|---|---|
| QA-25 RED-1 (locate page dropped missing-target honesty the API keeps) | **CLOSED** | `/ask?q=what do I kill for quest 6` HTML now carries the full contract: `area-gaps` paragraph "Gaps: Target item 182 is not in the world layer; no pin drawn.", a `locate-chip` "Objective target (item 182): world:questie 5a68449a (target 1.60.1.69893) · approximate · **none in table**", and the `a-body` sentence "Target item 182 is not in the world layer; no pin drawn." — page copy is field-identical to the envelope (`gaps: [target_npc_missing]`, zero-pin `target-182` layer, `shown 0/0`). Note "item 182" (not "NPC 182") is **correct**: the envelope itself declares `entity: {kind: "item", id: 182}`; the gap code `target_npc_missing` is the API's own naming, unchanged. |
| Round-19 RED-1 (route endpoint labels `font-size="44"` ≈ 29px > heading scale at 1440) | **CLOSED** | `/ask?q=how do I get from Stormwind to Ironforge`: 0 occurrences of `font-size="44"`; endpoint `<text>` labels now `font-size="22"` vs. `h1 { font-size: 28px }` — labels no larger than heading scale at 1440. |
| QA-25 YELLOW-1 (ambiguous-locate run-on prose wall) | **CLOSED** | `/ask?q=where is Stormwind`: `a-body` no longer emits the 118-char candidate sentence; candidates surface via the `div.cands` chips. Detector `line-length` finding gone at 1440 and 390. |
| QA-25 YELLOW-2 ("1 pin(s). on the …" copy) | **CLOSED** | Live copy reads "1 pin on the Northshire Valley map (UiMap 1429)." — proper pluralization, no "pin(s)" anywhere (grep: 0 hits on the probed pages), no lowercase clause after a full stop. |

## Regression

- **All 8 locate L-rows still honest on the API** (`/api/v1/ask`, deployed `04d7c1c`):
  L1 Jitters answered · npc-288 pins 1/1 · L2 giver-of-6 answered · giver-823 1/1 ·
  L3 kill-for-9 answered · npc-233 1/1 + target-114 35/35 · L4 do-for-5 answered ·
  giver-288 1/1 + finisher-272 1/1 · `quest_objectives_missing` ·
  L5 flight-master-Redridge answered · `flight` layer, `precision: client`, "client TaxiNodes
  1.60.1.71542 · client precision" · L6 kill-for-6 answered · npc-823 1/1 + target-182 **0/0**
  + `target_npc_missing` · L7 Stormwind ambiguous · L8 NPC 999999 not_found.
  No row loosened.
- **Eval 167/167 green offline** (`run_ask_eval`, db `wowf-1.60.1.71542.sqlite`, world-db
  `world-questie-5a68449a377a-v2.sqlite`): eval-02 93/93, eval-03 9/9, eval-04 14/14,
  eval-05 31/31, eval-06 20/20 — all exit 0, nothing loosened.
- **Unit tests**: `toolkit/tests/test_ask_locate.py` + `test_ask_view_envelope.py`
  (the 4 files changed by the fix) — **40 passed**.
- **SSR/JS-off parity**: the gap line, "none in table" chip, `area-gaps` paragraph, figure/table/
  chips all present in raw `curl` HTML — no JS required.
- **Determinism**: two fetches of the q6 page → byte-identical.
- **390×844 overflow** (CDP-forced 390 viewport, not shrink-to-fit):
  `scrollWidth == 390 == innerWidth` on the q6, route, and Stormwind pages — no horizontal scroll.

## Impeccable detector (both widths, three pages)

| Page | 1440×900 | 390×844 |
|---|---|---|
| `/ask?q=what do I kill for quest 6` | 0 findings | 0 findings |
| `/ask?q=how do I get from Stormwind to Ironforge` | 0 findings | 1 `tiny-text` (SVG route label) |
| `/ask?q=where is Stormwind` | 1 `nested-cards` (`div.cands`) | 1 `nested-cards` (`div.cands`) |

Detector findings triaged (pragmatism filter):

- Route `tiny-text` at 390 → **WHITE (discarded)**: the route SVG (`viewBox 0 0 1002 668`)
  scales proportionally at mobile width (22px × ~0.39 ≈ 8.6px rendered label) — schematic map
  geometry scaling, not a copy/type defect; the endpoint names are duplicated in readable prose
  (`a-body`) and the route table at 390. Not a regression: QA-19 demanded the labels get
  *smaller*, and the fix moved 44 → 22.
- `nested-cards` on `div.cands` → **WHITE (established pattern)**: the candidates chip grid is
  the accepted ask-view pattern since the original ask round; re-triaged every round, unchanged.

## Triage

- No RED, no YELLOW this round. All four prior findings verified closed with evidence above.
- GREEN (worth stealing, carried): the "none in table" chip + `area-gaps` grammar now gives the
  zero-pin layer the same visual weight as a populated one — the exact honest-empty pattern other
  views (reputation, detail pages) should reuse when a sub-table is empty.

## Verdict

**PASS — 0 RED, 0 YELLOW** on deployed `04d7c1c` = target `04d7c1c` (PR #103, site build
1.60.1.71542, key 8974db19…). Gate MATCH, 8/8 L-rows honest, 167/167 eval green, 40 unit tests
green, SSR/JS-off parity, determinism, no 390 overflow, detector clean-or-triaged at both widths.
