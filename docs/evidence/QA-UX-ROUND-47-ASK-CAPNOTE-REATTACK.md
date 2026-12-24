# QA-UX-ROUND-47 — re-attack of QA-46 RED-1: ask item.sources capnote (t_b8f95e15)

Date: 2026-12-24 (EST). Round owner: dwight (adversarial QA). Card: t_b8f95e15.
Under attack: the QA-46 RED-1 capnote fix, PR #207, merge/deploy 178ee572
(verifier BLESS t_d07e9f0f on 5bd7fb42). Land card: t_123a4c0e. Triage loop: t_d3b19ae9.
Lineage: round 46 (t_787c60d1) REFUSED on 9a0f63f1 (gate MATCH at the time, build
1.60.1.71619 key 2544a6cb); live later moved docs-only (PR #206 → 993a907d) before the
fix landed. Round-46 report: `docs/evidence/QA-UX-ROUND-46-ASK-INTENT-WAVE2.md`.

## Report header (deploy-SHA gate — mandatory)

```
deployed_sha   178ee5720c86457f1ae487e6fc098b4884322c8d403928be3f7d9e5c88f275c3
target_sha     178ee5720c86457f1ae487e6fc098b4884322c8d403928be3f7d9e5c88f275c3
manifest_code  178ee5720c86457f1ae487e6fc098b4884322c8d403928be3f7d9e5c88f275c3
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

- Target sha taken from land card t_123a4c0e completion metadata `deployed_sha`
  (= `for_qa47_target_sha`); gate run at round start via `check-sha.sh` — MATCH. No drift
  during the round against the target: origin/main moved docs-only mid-round
  (PR #208 → 439bf58, MEDIA-NA-DISPOSITION-BRIEF), which does not affect the deployed
  pin this verdict is bound to; the report/DECISIONS-LOG commit (26204bb) sits on that
  docs-only tip with only the two named files changed. Provenance on every
  `/api/v1/ask` response probed: build 1.60.1.71619, key 2544a6cb…, locale enUS,
  source cdn, hotfix applied.
- Layer pins on the item.sources view: `world:polestar 1.60.1.71346` (retrieved
  2026-12-22T19:07:35Z, 1,774 items) and `world:eglink 1.60.1.71542` (retrieved
  2026-12-22T19:08:52Z, 773 items / 482 base sources), `rules_version 1.3` — unchanged
  vs round 46.

## Verdict: GREEN (0 RED, 0 AMBER, 0 new YELLOW)

The QA-46 RED-1 fix holds live. The ask item.sources card now discloses its cap on the
reading path with page↔API parity, the negative case is unchanged and honest, every
sister surface and spot spec probe from round 46 still passes, and the standing coverage
gate shows zero regressions. The ask-intent-wave-2 surface flips to GREEN.

### Probe 1 — RED-1 re-probe (the fix itself): PASS

- `GET /ask?q=where+does+item+2589+drop%3F` → the designed-sources table renders exactly
  **100 data rows** (`<tr>` count before the capnote = 101, i.e. 1 thead + 100 rows),
  followed by a rendered capnote:
  `<div class="capnote">Showing first 100 of 756 — full list in <a href="/api/v1/items/2589">JSON (/api/v1/items/2589)</a>.</div>`
  No silent cap; the first-N-of-M disclosure carries the JSON link on the reading path.
- Page↔API parity asserted programmatically against
  `/api/v1/ask?q=where+does+item+2589+drop%3F`: `view.kind=item_sources`,
  **`cap: 100`, `truncated: true`, `total_matching: 756`**, API `designed` list length
  exactly 100. Page capnote values (100 / 756) equal the view values (cap / total_matching)
  — asserted by parse, not eyeball. (`total_matching` 756 = `counts.designed` 751 +
  `counts.recorded_rows` 5; internally consistent.)
- No grep hit for a bare/truncated state: the only "Showing" string on the page is the
  capnote.

### Probe 2 — negative: 19019 combined-zero card: PASS

- `GET /ask?q=where+does+item+19019+drop%3F` → **zero** rendered capnotes
  (no "Showing" string anywhere), matching the API view
  (`kind=item_sources, truncated: false, total_matching: 0`, all counts 0).
- Combined-zero copy intact and honest: "No drop source recorded in either wired layer
  (world:polestar 1.60.1.71346, world:eglink 1.60.1.71542). This is not a claim that the
  item does not drop: Polestar records sources for 1,774 items and EG Link samples 773."
  Disclosure block lists availability empty + both layer pins + build/hotfix. The fix
  did not over-correct into capnoting empty cards.

### Probe 3 — sister surfaces unchanged: PASS

- `/items/2589` capnote still `Showing first 100 of 751 — full list in JSON
  (/api/v1/items/2589)` — unchanged vs amy C3 / round 46.
- `/api/v1/items/2589` structure unchanged: `kind=item`, `drop_sources.counts.designed`
  751, same envelope (kind/id/build/hotfix/exported_at/layers/availability/fields/missing/
  provenance/gaps/drop_sources/sold_by).
- `rank.items` "showing N of M" path untouched by PR #207 (patch-id verified at BLESS,
  t_d07e9f0f); no regression observed on the ask pages probed this round.

### Probe 4 — round-46 spot spec probes (3–6): PASS

- 2589 sources: above (probe 1).
- Linen Cloth ambiguity: honest 2-candidate card, `Ambiguous name; candidates: Linen
  Cloth (#2589 …); Bolt of Linen Cloth (#2996 …)`, both candidates rendered with links,
  build-pinned footer. Unchanged.
- 19019 zero: above (probe 2).
- SSR parity: page↔API values asserted equal on 2589 (probe 1) and 19019 (probe 2);
  `openapi.json` byte-equal to the round-45/46 recorded sha
  `7c89177dd35ac8c3843da71926917ad1bf7a99b4d8f2e8978c5e255f9dba2fac` (sha256sum, live).
- D1 still clean: all 127 hrefs on the 2589 ask page, 22 on the Linen card, 20 on the
  19019 card are internal routes — zero external links, no PTR/internal/bulk-export
  surface reachable from ask views.

### Probe 5 — coverage gate (standing 4 steps): PASS

1. Deploy-SHA gate: MATCH (header).
2. `toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me --json`
   (exit 1 expected): 10 kinds × 10 surfaces = **66 OK / 32 N-A / 2 MISSING** —
   identical to the QA-GAP-SWEEP-04/07 + round-45/46 landed baseline; MISSING cells are
   the known `item.media_model`, `npc.media_model` (carried under MODEL-VIEWER-BRIEF /
   t_413a6b35, not re-filed). **0 OK→MISSING flips, 0 MISSING→OK, 0 N-A changes.**
   Raw: `gap_probe.json` in this task's scratch.
3. Unannounced player-question parity pass through `/api/v1/ask`, on a surface round 46
   did not touch (mount-speed / vendor lookup, not the wave-2 cards):
   "what is the speed of a swift palomino?" → `status: answered`, real item fact
   (Swift Palomino — item level 60, quality epic, required level 60), build-pinned;
   positive control "what is the speed of a swift greensnail?" (nonexistent item) →
   `not_found`, `No match in build 1.60.1.71619`, honest dead end; "who sells recipe:
   undermine joustice?" → `not_found`, `reason: item_not_found`, honest dead end (vendor
   intent still not carded — round-46 YELLOW-2 GAP-YELLOW, unchanged, already triaged).
4. Detector baseline diff (impeccable, live URLs, 1440×900 + 390×844, TMPDIR under /tmp):
   - 2589 ask card: `skipped-heading` (h1→h3) + `nested-cards` on
     `div.sources-tablewrap:nth-of-type(1)` at BOTH widths — the same known classes
     round 46 triaged under YELLOW-1 (the wrapper predates the fix; the capnote is a
     sibling div and introduces no new element class). No new antipattern class.
   - Linen candidates card: `nested-cards` on `div.cands` both widths — unchanged
     instance from round 46.
   - 19019 card: `line-length` on `div.a-body` at 1440 only; **exit 0 clean at 390** —
     unchanged from round 46.
   - **Zero new antipattern classes; the fix introduced zero detector findings.**
- S1 routes: `/data-releases` 200, `/diff` 200, `/ask` 200 (live, this round).

## Findings

None new. Round-46's YELLOW-1 detector advisories and YELLOW-2 (GAP-YELLOW no
NPC/vendor-price intent) carry over unchanged and remain routed to triage loop
t_d3b19ae9; they are not re-filed here.

## Verdict facts

- verdict: GREEN
- red_count: 0, amber_count: 0, yellow_count: 0 (new)
- gate: MATCH — deployed 178ee5720c86457f1ae487e6fc098b4884322c8d403928be3f7d9e5c88f275c3
- build: 1.60.1.71619, key 2544a6cbf19971cf97258bcc87b3285c
- openapi: byte-equal 7c89177dd35ac8c3843da71926917ad1bf7a99b4d8f2e8978c5e255f9dba2fac
- gap probe: 66 OK / 32 N-A / 2 MISSING, 0 flips vs landed baseline
