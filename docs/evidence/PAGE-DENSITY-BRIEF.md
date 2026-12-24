# PAGE-DENSITY-BRIEF — distill pass (refinement, not redesign)

**Date:** 2026-12-23 · **Owner ask:** "showing our receipts but we need to slim down our pages."
**Lens:** impeccable `distill` — refinement preserves identity. No new palette, no redesign, no rewrite of the primary reading path.
**Binding design language:** `references/site-design.md` (tokens, tooltip hero, "Where this came from" pattern, 11px text floor, provenance one interaction behind the content).
**Build under test:** wowf 1.60.1.71542 · enUS · code `0599567` · live `http://127.0.0.1:8123` (public host `notthott.weedlun.me`, same build per QA-UX-ROUND-33).
**Deliverable:** this file only. Docs only. No code changes, no cards created, no merge, no push.

---

## 0. Summary for the owner

1. **One page carries the problem.** `/models/coverage` is 9,253 words of DOM and 9,253 of reading text — and **8,846 of it (95.6%) is a single manifest table (1,473 data rows)**. Remove that table from the primary path and the page lands near 400 words. This is the whole of the "order of magnitude" problem.
2. **The second page is a table page, not a prose page.** `/zones/44` is 1,484 DOM / 1,002 reading / 482 map-label words. Its 35-pin table is 474 of the reading. The map itself (image + SVG pins + labels) is the hero and stays.
3. **The record pages are already distilled.** `/quests/5` 471 reading, `/npcs/2671` 262, `/items/19019` 328, `/items/733` 301 — the larger headline numbers (933 / 620 / 403 / 371) are closed disclosure text that no reader sees. Where a duplication remains, it is one real one: the item/spell grid repeats, field by field, the "Where this came from" table that sits one click behind it.
4. **The ask answer card already meets the north star.** One closed "Where this came from" row holds the trace chips and the session note (141 reading / 30 hidden). It should be verified, not rebuilt.
5. **The pass is therefore: extend a pattern that already exists to the two pages that lack it, restore the record grid to label · value, and add a measurement that makes "slim" checkable.** No redesign, no copy campaign, no new components.

Recommended order: **S0 measurement gate → S1 coverage → S2 zones → S3 record de-dup → S4 ask verify.** S0 is the slice the brief originally listed last; it must run first, because a distill you cannot measure is not a distill. The five slices are the same five; only the order changes.

---

## 1. What was measured, and how

### 1.1 Method M (the definition of "visible" used by this brief)

Fetch the URL (HTTP 200 required), then, in order:

1. Remove `<script>`, `<style>`, `<noscript>`, `<template>` contents.
2. Remove the content of every **closed** `<details>`, keeping its `<summary>` (an open `<details>` counts as visible).
3. Remove `<svg>` element content into a **separate** counter (`map_label_words`) — SVG text is map artwork, not prose.
4. Strip remaining tags, decode entities, count whitespace-separated tokens.

Report four numbers per route: `reading` (the result of rules 2–3), `map_label_words`, `hidden_in_closed_details`, and `dom` (= their sum). `dom` is the number in the owner's baselines; `reading` is what a person actually reads with everything collapsed.

**Why both numbers are needed.** The owner's baselines are `dom` totals. A budget measured on `dom` cannot verify a distill: closing a disclosure leaves its text in the DOM, so the number does not move and the pass looks like it did nothing. Method M makes the pass observable while keeping the receipt text in the document (requirement below).

**Known limit of Method M.** It is DOM-based, not layout-based. Content hidden by CSS in ways other than `<details>`/`<template>` (e.g. a `display:none` block) is still counted. The impeccable detector and the QA round's browser measurement adjudicate that case; a disagreement between Method M and the browser is itself a finding, not something the script silently resolves.

**Reproduce.** `curl -s http://127.0.0.1:8123<route>` then apply rules 1–4; or run the S0 script (`toolkit/scripts/density_budget.py`) once it lands. All figures below were taken 2026-12-23 against `:8123` with exactly this method.

### 1.2 Measured baseline (2026-12-23, :8123)

| Route | Reading (Method M) | Map-label words | Hidden in closed details | DOM total | Closed `<details>` |
|---|---:|---:|---:|---:|---:|
| `/` | 218 | 0 | 0 | 218 | 0 |
| `/models/coverage` | **9,253** | 0 | 0 | **9,253** | 0 |
| `/zones/44` | 1,002 | 482 | 0 | 1,484 | 0 |
| `/quests/5` | 471 | 0 | 462 | 933 | 1 |
| `/npcs/2671` | 262 | 0 | 358 | 620 | 1 |
| `/items/19019` | 328 | 0 | 75 | 403 | 1 |
| `/items/733` | 301 | 0 | 70 | 371 | 1 |
| `/ask` answer card | 141 | 0 | 30 | 171 | 1 |

Owner's baselines (as given) are the DOM column: 9,253 / 1,484 / 933 / 620 / 403 / 371. They reproduce exactly.

**What the table says.** Coverage has no disclosure at all: every word is primary-path text. The zone page has no disclosure either — the pin table is unconditionally rendered (`zone_map.py:1013–1051`). The four record pages and the ask card already use exactly one closed "Where this came from" disclosure, and their visible text is 141–471 words. The site's pattern is applied to records and not to the two data-dense pages that need it most.

### 1.3 The two bulk blocks, precisely

- **Coverage manifest** — `toolkit/notthott/server.py:2221–2277` (`_models_coverage_html`), table built by `_model_manifest` (1973) over `_model_counts` (1920), queries from `_MODEL_COVERAGE_QUERIES` (1894). 1,473 data rows plus a header row (1,474 `<tr>`), 1,473 distinct `FileDataID` values, all `exported`, no duplicates. The table is 8,846 words; everything else on the page is 407. The summary line can therefore state "1,473 models, one row each" without hedging.
- **Zone pin table** — `toolkit/notthott/zone_map.py:1013–1051`. 35 pins plus a header row (36 `<tr>`): 15 quest givers, 14 quest enders, 4 vendors, 1 flight master, 1 innkeeper. 474 words. The caption (1036–1037) already calls it "the no-JS equivalent of the map".

---

## 2. Distill read: what each page is for

| Surface | The one thing it must do | Primary path | Machinery (one interaction behind) | Must not move |
|---|---|---|---|---|
| Coverage | Answer "how many records in this export resolve to a model" in one glance | The 9-metric measured-baseline table + one plain sentence | The per-model manifest, the measure queries, the negative-control citations | The three-state vocabulary, the build pin, the PLAN.md §19 caveat (export census ≠ client proof) |
| Zone | Show the zone; the map is the answer | The map (image + SVG pins + labels) + a one-line pin count | The full pin table, the art/layer provenance, the truncated notes | The map itself, the alt text, the zoom controls, the honest "no dungeon page" line |
| Record | Answer "what is this item/NPC/quest" | The tooltip hero + the label · value grid | The full provenance per field, the raw ledger values, the 3D manifest | The tooltip hero, the amber partial-record states, the empty vs missing wording, the 3D section |
| Ask | Answer the question in one sentence | The echoed question + the answer line + body | The trace chips, the session note | The deterministic answer path (no LLM/freeform), the miss copy |

Distill operations applied, in the playbook's own terms:

- **Progressive disclosure** — the manifest and the pin table are reference data, not reading copy; they move behind one `<details>` each.
- **Remove redundancy** — the item/spell grid's per-field provenance line repeats the disclosure table directly below it (server.py:2715–2726 vs 2870). The code comment at 2728–2729 states the intended design ("Full provenance behind one disclosure … stay out of the primary grid"); the markup has drifted from its stated intent.
- **Content simplification** — one plain-language line first; the machinery behind it. No new jargon, no removed honesty.
- **No feature removal** — every receipt stays in the DOM, reachable behind one interaction, in DOM order after the content it describes.

---

## 3. Slice plan

### 3.0 Sequencing

S0 (measurement + budget + receipt diff) lands first, with no visual change, so S1–S4 have a gate. S1 and S2 are the only large cuts. S3 is a small de-dup. S4 is verification with (expected) no code change. Each slice is one commit, one concern, docs/tooling where noted.

---

### S0 — Measurement gate (the slice originally listed as #5, moved first)

**Goal.** Make "slim" a machine-checkable number per route family, and make "no receipt lost" a machine-checkable diff.

**File-touch set (new files, no existing file modified):**

- `toolkit/scripts/density_budget.py` — implements Method M; reads a budget table; exits 0 pass / 1 breach / 2 error; `--json` for QA.
- `toolkit/density-budget.json` — the budget table (route → max reading, max map labels, max DOM, gate type).
- `toolkit/scripts/receipt_diff.py` — `--snapshot <dir>` and `--assert <dir>`; snapshots normalized text per route (including closed-disclosure text) and asserts every baseline receipt string still appears after the change.
- `toolkit/tests/test_density_budget.py` — fixture HTML covering: closed details excluded / open details included, SVG split out, entities decoded, `<template>` removed, breach exits 1.
- `docs/evidence/PAGE-DENSITY-BRIEF.md` (this file).

**What it does.** One command sweeps the route list, prints a table (route, reading, labels, hidden, DOM, delta vs budget), and exits nonzero on any breach. The receipt tool snapshots the current DOM once (private QA artifact, outside the repo — derived data, not committed) and later asserts set inclusion: no baseline receipt string may disappear. Text normalization: whitespace collapse, entity decode, no case folding for values (labels are case-sensitive); a receipt "matches" if the normalized string is a substring of the post-change page text.

**Acceptance.**

- Against today's `:8123`, the script reproduces every number in §1.2 exactly (within ±1 word for token counting).
- The budget JSON's "now" values equal those numbers; the gates are the ones in §4.
- Fixture tests pass; a deliberately breached fixture exits 1.
- `receipt_diff.py --snapshot` on the current build succeeds; a fixture with one string removed exits 1.

**Risk.** Low. No rendering, no network beyond localhost, no new dependencies (stdlib only). The method's CSS-hidden limit is documented, not hidden.

**server.py hotspot note.** None — S0 must not touch `server.py`. That is the point of running it first: it establishes the gate before any slice edits the shared file.

---

### S1 — Coverage page

**Goal.** Keep the answer, move the audit behind one interaction.

**Before → after.** Reading 9,253 → target ≤1,500 (expected ~250–450 once the manifest, the queries and the citations are behind one disclosure; the new legend and summary line add back ~50–80).

**File-touch set.**

- `toolkit/notthott/server.py` — `_models_coverage_html` (2221–2277) only. Do not reformat the surrounding file; leave every other line byte-identical.
- Read-only references: `_MODEL_COVERAGE_QUERIES` (1894), `_model_counts` (1920), `_model_manifest` (1973).

**What moves (nothing deleted).**

Into one `<details>` placed **after** the visible content in DOM order:

- the manifest table (1,473 data rows) — unchanged markup, unchanged cells;
- the measure queries (`_MODEL_COVERAGE_QUERIES` pre block);
- the negative-control line and the build-pin/PLAN.md §19 caveat (they are citations, not reading copy).

Stays visible, above the disclosure:

- `h1` "Model coverage";
- one plain-language sentence (the existing `.coverage-firstline`, trimmed only if it repeats the h1 — distill says say it once);
- the three-state legend (new, compact — see below);
- the measured-baseline table (9 rows, 67 words);
- a one-line summary of the moved data: "1,473 models, one row each, all `exported`; full manifest and queries below."

**Three-state legend (new content, owner-sanctioned by the slice scope).** Three plain-language entries, each naming the exact token and stating that these are **export** states, not client verdicts:

- `exported` — the export has a model row for this FileDataID.
- `no-model-in-export` — the record is in the export, but this build carries no model row for it (item 733: 0 display-info rows).
- `not-in-client-export` — this export carries no row for the record at all (NPC 1: 0 Creature rows).

The existing caveat line stays verbatim in substance: a census of this export is a hypothesis about the client, not proof of a gap, until a `CLIENT-DISCOVERY-2.md` ledger row exists. **The legend must not turn "no-model-in-export" into "the client cannot render it."** That is the one place this slice could create a false claim, and it is the reason the caveat moves with the table rather than being dropped.

**What must not move.** All 1,473 data rows and every cell; the build pin string; the three state tokens; the negative-control identities (item 733, NPC 1); the queries; the disclaimer; the nav.

**DOM order.** Visible content first, then `<details><summary>Where these numbers come from</summary> … </details>`. The summary is the control and sits after the content it discloses, per the task rule.

**Acceptance.**

- Method M reading ≤1,500 on `/models/coverage` (target ~250–450); DOM unchanged in content (manifest still 1,473 data rows when the disclosure is opened).
- Receipt diff: 0 missing strings; the 1,473 row values and the query text all still present.
- Keyboard: `<summary>` focusable, Enter/Space toggles, no focus trap, focus visible; summary is the native element (no `role` override).
- Detector `@1440×900` and `@390×844`: 0 findings, or each finding triaged in the QA report. Known baseline advisories (`/ask` straggler, `/spells/87` flat-type, 390 footer edge) are not regressions.
- No palette/typography change: computed-style diff vs the pre-change page for the scoped selectors = 0 differences.

**Risk.** Low–medium. The main risk is the legend's wording drifting into a client-capability claim. Mitigation: the legend text is written in this brief and reviewed against the existing caveat before merge; the QA round re-reads it against PLAN.md §19.

**server.py hotspot note.** This is the first edit to the 9,282-line file in this pass. `_models_coverage_html` is self-contained (banner, counts, rows, manifest, queries, `_html_page`), so the edit should be confined to that function's body. If a new class is needed for the summary/legend, append a rule at the end of `_SHELL_CSS` (line 168 onward) — do not edit existing rules, and add no new tokens. Restart `:8123` to test; the public deploy is a separate gate with its own `deployed_sha`.

---

### S2 — Zone pages

**Goal.** Keep the map as the hero; move the pin table and its provenance behind one disclosure; show the counts in one line.

**Before → after.** `/zones/44` reading 1,002 → target ≤800 (expected ~360–600 depending on how much of the 191-word non-table Map text moves; the map's 482 label words are reported separately and capped, not budgeted as prose).

**File-touch set.**

- `toolkit/notthott/zone_map.py` — the pin-table block (1013–1051): compute the kind counts in the existing row loop, render a visible count line, and wrap `table_html` plus the provenance lines in one `<details>`.
- `toolkit/notthott/server.py` — the zone page assembly around 8813–8860 only if the count line must live outside the section returned by `render_zone_map_html`. Expected: no change; the section is self-contained.

**What moves.**

Into one `<details>` (after the map figure and the count line):

- the 35-pin table, unchanged;
- the figure-caption provenance: art caption, per-layer provenance, truncated notes.

Stays visible:

- the map figure (image + SVG pins + `aria-label`/`alt`);
- the zoom/pan controls and their hint ("Drag, pinch, wheel or double-click…") — this is instruction for the hero interaction, not provenance;
- a new count line: **"35 pins — 15 quest givers · 14 quest enders · 4 vendors · 1 flight master · 1 innkeeper"** (computed, never typed; if a layer yields 0 pins of a kind, omit it rather than printing "0");

The Dungeons and Quests sections are unchanged (17 and 258 words; both are short reading copy).

**What must not move.** All 35 pins and cells; the map image, SVG pins, labels, alt; the zoom behavior; the honest empty states ("No dungeon page records this zone…", "No pins in the selected layers…"); the layer provenance tokens (`world:questie 5a68449a`, target build).

**DOM order.** Map figure → count line → `<details>` (summary "Full pin table and map provenance") → table + provenance. The summary is after the content and is the single control.

**Acceptance.**

- Method M reading ≤800 on `/zones/44` (target ~360–600); map-label words reported and ≤600 (currently 482).
- Opening the disclosure shows all 35 pins; the counts line matches the table exactly (15/14/4/1/1 = 35).
- Receipt diff: 0 missing; every pin name, coordinate, layer, precision and source string still present.
- Map interaction unchanged (zoom/pan/keyboard) — spot-check at 1440 and 390; the disclosure must not intercept map clicks when closed.
- Detector 0 / triaged, as S1.

**Risk.** Low. The count line must be derived from the same `rows` list that renders the table, never hardcoded — otherwise the next zone with different pin kinds drifts. If a zone has pins in layers that are filtered by `?focus=`/`?pins=`, the count must reflect the rendered pins, not the zone total; the brief requires the count to be computed from `rows` after the layer filter.

**server.py hotspot note.** This slice can land without touching `server.py`, which is why it is the safer second slice. If the count line needs a wrapper outside `render_zone_map_html`, the edit is confined to the route assembly at 8813–8860 and must not alter the map data path (`collect_zone_map` → `render_zone_map_html`). Restart `:8123`; public deploy separate.

---

### S3 — Record pages: restore the grid to label · value

**Goal.** Remove the duplication between the per-field provenance line under each grid row and the "Where this came from" table behind the disclosure. Keep the status/amber semantics visible.

**Before → after (Method M reading):**

| Route | Now | After (expected) | Why |
|---|---:|---:|---|
| `/items/19019` | 328 | ~250–280 | 8 grid rows × a ~10-word provenance line removed; the details already carries every field |
| `/items/733` | 301 | ~230–260 | same |
| `/npcs/2671` | 262 | ~220–240 | same rule if the NPC grid carries the line; verify first |
| `/quests/5` | 471 | no change expected | the quest page's provenance is already one closed disclosure; do not touch |

**File-touch set.**

- `toolkit/notthott/server.py` — `_detail_html` (2530 onward): the grid builder at **2715–2726**. Remove the source/build/locale spans from each `.frow` (the `prov_spans` join), keeping `<span class="fl">` and `<span class="fv">`; keep the status span if the grid has no separate status element — see the status rule below. Leave `prov_rows` (2730–2737) and the disclosure at 2870 untouched.
- Check, don't assume: `_npc_object_html` (3560) and `_quest_html` (3172) for the same pattern. If they render a per-row provenance line, apply the same rule there; if they already use only the disclosure, change nothing.
- Do **not** touch `_model_section_html` (2130) — the 3D section is not the target.

**What moves.** The per-row provenance line (source / status / build / locale) out of the grid; it remains, field by field, in the disclosure table — which already includes the raw `Material` / icon file ID values that the grid must not show (the comment at 2728–2729 says so).

**What must not move.**

- The **Status** column/line: it carries the amber "not available / not in export" semantics. Moving it into the disclosure would regress the partial-record states. The rule is: grid keeps value + status; source/build/locale move.
  - If the existing markup has no separate status element in the grid (the `.prov` line is the only place status appears), then the correct minimal change is to keep the status span in the grid and move only source/build/locale. The brief requires the implementer to confirm this per template rather than delete the whole `.prov` line blindly.
- The tooltip hero, the type line, the ID chip, the partial-record amber note, the empty vs missing wording (`not in export` amber vs `empty — present, no text` neutral).
- The 3D section and its "works without JavaScript" table.

**The normal-state badge.** `_badge` (server.py:145) renders the raw status uppercase, including `AVAILABLE`, on every surface that uses it. The task says status strips should be quiet unless non-normal. **Do not change `_badge` globally** — it is shared and a global change would alter every surface outside this slice. Either (a) scope a new rail to the detail pages, or (b) leave the badge and accept the noise. Recommendation: (a), as a separate one-line change inside `_detail_html` only, with the owner ruling recorded in §8. If no ruling, leave the badge: it is not the density problem.

**Acceptance.**

- Method M reading does not increase on any record route; `/items/19019` and `/items/733` reach the targets above.
- Receipt diff: 0 missing. Every source/build/locale string that was in the grid still appears in the disclosure.
- Amber fixture: a record with a genuinely non-available field still shows amber in the grid and the explanatory "why" text in the disclosure. Use a real record, not a staged fixture (the site's existing rule; item 17 / NPC 2671's `zone_name` are candidates — verify which is genuinely partial before the QA round).
- Tooltip hero and 3D section unchanged: spot-check `/items/19019` and `/npcs/2671`.
- Detector 0 / triaged.

**Risk.** Low–medium. The main risk is deleting the status line along with the source line, which would hide the amber. Mitigation: the acceptance includes an amber fixture and a named field to check; the implementer must show the before/after of the specific row.

**server.py hotspot note.** Second edit to the shared file, after S1. `_detail_html` is large (2530–2877) and contains spell-specific branches; confine the diff to the grid builder (2715–2726) and, if needed, the NPC/quest equivalents. Do not reformat the f-strings or the `prov_rows` loop. If S1 and S3 both touch `server.py`, they land on separate commits with separate messages, and `git show --stat <sha>` must list only the intended function's file. Restart `:8123`.

---

### S4 — Ask answer card: verify, do not rebuild

**Goal.** Confirm the card already satisfies the north star, and add a regression check so a future change does not put trace chips back in the primary path.

**Evidence (measured).** `/ask?q=what is the item level of Worn Shortsword?` → 141 reading / 30 hidden / 171 DOM. The card renders one closed `<details><summary>Where this came from</summary>` containing the trace chips and the session note (`toolkit/notthott/server.py:6094–6100`). The echo, the answer line and the body are all outside it. That is exactly the target shape.

**File-touch set.**

- `toolkit/notthott/server.py` — `_ask_view_html` (6586) and `_ask_route_html` (6617) only if a change is proven necessary. Expected: no change.
- `toolkit/tests/` — add a regression assertion that the answer card contains exactly one `<details>` whose summary is "Where this came from" and that the trace string is inside it, not in the primary card. Expected: may pass today without a new test; add only if the suite lacks the assertion.

**What must not move.** The deterministic answer path (no LLM/freeform generation), the miss copy, the candidate links, the session note's content, the trace strings.

**Acceptance.**

- Method M reading ≤ current (141); DOM content unchanged when the disclosure is opened.
- The single disclosure is keyboard-operable and contains all trace chips + the session note.
- Receipt diff: 0 missing.
- Ask eval still passes (the 90-row eval; new rows only, never loosened) — S4 must not touch the engine, and the check confirms it.

**Risk.** Very low if no code changes. The risk is the opposite: a well-meaning "simplification" that rewrites the card and breaks the deterministic contract. Mitigation: no rewrite without a failing check.

**server.py hotspot note.** If no change, this slice has no file-touch and is a verification + test-only card. If a change is needed, it is confined to the card assembly at 6094–6100; do not touch `_ask_html` (6033) or the engine.

---

## 4. Density budgets (machine-checkable) and the checks that enforce them

### 4.1 Budget table (Method M; "now" is measured 2026-12-23)

| Route | Reading now | Reading gate | DOM now | Map-label now | Gate type |
|---|---:|---:|---:|---:|---|
| `/models/coverage` | 9,253 | **≤1,500** (target 250–450) | 9,253 | 0 | hard, after S1 |
| `/zones/44` | 1,002 | **≤800** (target 360–600) | 1,484 | 482 | hard, after S2 |
| `/quests/5` | 471 | ≤800 and not an increase vs 471 | 933 | 0 | regression |
| `/npcs/2671` | 279 | ≤800 and not an increase vs 279 | 663 | 0 | regression |
| `/items/19019` | 328 | ≤800 and not an increase vs 328 | 403 | 0 | regression, after S3 |
| `/items/733` | 301 | ≤800 and not an increase vs 301 | 371 | 0 | regression, after S3 |
| `/ask` answer card | 142 | ≤142 and not an increase | 172 | 0 | regression |
| `/` | 219 | ≤219 and not an increase | 219 | 0 | guard |

Notes:

- **Re-baseline (dated amendment, 2026-12-23, QA-UX-ROUND-34 YELLOW-1):** the regression rows `/` (218→219), `/ask` (141→142) and `/npcs/2671` (262→279) breached on legitimate feature words landed after the S0 baseline was measured (+1 "Coverage" nav word from PR #149; +17 Rare Slice 3 rare-status chip from PR #138). The "no increase" anchors are re-set to the new measured values in `toolkit/density-budget.json`; the gate semantics and every hard gate are unchanged. Not bloat, not a loosening — causes cited in QA-UX-ROUND-34.
- The owner's ≤1,500 / ≤800 targets are applied to **reading**, not DOM. On DOM they would be unreachable for coverage (the manifest stays in the document) and would misjudge the record pages (hidden text). If the owner wants DOM budgets, that is a different ask — see §8, decision 1.
- The zone map-label cap (600) is a separate, looser guard: labels are map artwork, and the cap exists so a future map change cannot silently add prose. It is reported, not the primary gate.
- Regression rows are "no increase" because those pages are already within budget; the slice's job is de-dup, not a new target.

### 4.2 The check (named, and what wires it)

**Check name:** `density-budget` — `python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:8123 --budget toolkit/density-budget.json`.

- Exit 0 = all routes within gate; 1 = at least one breach (prints route, measured, gate, delta); 2 = fetch/parse error.
- Output: one line per route with the four Method M numbers and the gate; `--json` for the QA report.
- Wired as: (a) the implementer's pre-land check for S1–S4; (b) QA-UX-ROUND-34 check #2; (c) not a repository-wide CI gate unless the owner rules for one (there is no existing CI gate for page copy in the repo as far as this brief could establish).

**Receipt check (named):** `receipt-diff` — `python3 toolkit/scripts/receipt_diff.py --snapshot <dir>` then `--assert <dir>`.

- Snapshot captures, per route, the normalized text of the full DOM (including closed disclosures) plus a per-route hash.
- Assert: every snapshot receipt string is a substring of the current page text; 0 missing is the pass. A removed receipt is a failure even if the page is shorter.
- The snapshot is a private QA artifact (outside the repo). It is derived data, not a source file, and is not committed — consistent with the repo's rule that spike/derived data stays private.
- Wired as: QA-UX-ROUND-34 check #3; and as the implementer's gate before landing S1–S3.

### 4.3 What the checks do not cover

- CSS-hidden content outside `<details>`/`<template>` (Method M limit).
- Pixel/visual density: the impeccable detector and the QA round cover that.
- Payload size: see §8 decision 1. Collapsing a table does not shrink the HTML; the page may weigh the same or slightly more.

---

## 5. Acceptance criteria (global, then per slice)

**Global (must hold for the whole pass):**

1. **Word counts** — every route in §4.1 within gate, measured by Method M on the deployed/dev build named in the QA header.
2. **Detector** — `impeccable detect` at 1440×900 and 390×844 on each changed route: 0 findings, or each finding triaged with a reason in the QA report. Known baseline advisories are listed in §6 and are not regressions.
3. **Receipts reachable** — for every disclosure on a changed page: keyboard focus reaches the summary, Enter/Space toggles, the content is present, and every value retains its build/locale/source label. No focus trap; no new tab stops beyond the disclosures.
4. **Nothing deleted** — `receipt-diff` 0 missing on every changed route.
5. **No visual-system drift** — computed-style diff for the scoped selectors vs the pre-change page: 0 differences (no new palette/typography; the existing `summary` rule at server.py:488 is reused, not restyled).
6. **No world-layer text added** — every added string is classified as meta/prose/summary; any world-layer value (item/NPC/quest/zone text) added by the slice is a rejection.
7. **State wording distinct** — empty ≠ missing ≠ partial; amber vs neutral preserved; the three coverage states keep their tokens and the §19 caveat.

**Per slice:** as listed in §3 (S1: reading ≤1,500, 1,473 rows present, legend/caveat correct; S2: reading ≤800, counts match table, map interaction intact; S3: reading not increasing, amber fixture passes, hero/3D unchanged; S4: reading ≤141, one disclosure, eval passes).

---

## 6. Proposed QA round: QA-UX-ROUND-34 (grandma round after the pass)

The next free number is 34 (ROUND-32 is a mislabeled stray copy of ROUND-29 — do not reuse 32). Run **after** S1–S4 land, on the deployed build, with the standard deploy-gate header (`deployed_sha` / `target_sha` / `manifest_code` / `site_build` / `live_http` / `verdict`).

Proposed checks:

| # | Check | Method | Expected |
|---|---|---|---|
| 1 | Deploy-SHA gate | `check-sha.sh` against the target SHA | MATCH |
| 2 | Density budget | `density_budget.py` against the deployed build | exit 0; every row in gate; report deltas |
| 3 | Receipt diff | `receipt_diff.py --assert` on the pre-change snapshot | 0 missing on every changed route |
| 4 | Detector 1440 / 390 | `impeccable detect` per changed route | 0 or triaged; known advisories listed |
| 5 | Disclosure a11y | CDP/Keyboard: Tab to each summary, Enter/Space toggle, check focus visible and not trapped; count tab stops | all disclosures operable; 0 traps; no unexpected tab stops |
| 6 | Grandma path (June Hensley) | the QA-UX-ROUND-03 core task on the slimmed pages: find an item by name, read the plain line, reach the receipt only if needed | core task ≤2 clicks to the answer; receipt reachable in ≤1 extra interaction; no dead control introduced |
| 7 | RED-6 re-test | jargon census on the changed pages (build/hotfix/export/locale/DB2 in the primary path) | the jargon count drops; what remains is behind the disclosure or in the legend's explicit export-state framing |
| 8 | Amber/partial fixture | a real partial record: amber visible, "why" present, empty vs missing wording distinct | passes; no merged states |
| 9 | Token drift | computed-style diff vs pre-change | 0 differences in scoped selectors |
| 10 | World-layer diff | text diff, classify every added string | no world-layer additions; only meta/summary/legend |
| 11 | Payload honesty | HTML KB and transfer size before/after | report honestly: expect KB roughly unchanged (the manifest stays in the document); if the owner expected bytes down, this check is why that is a separate decision |
| 12 | Regression spot | `/items/19019`, `/npcs/2671`, `/quests/5`, `/ask` answer, `/` | no new console errors, no layout overflow at 390 beyond the known footer-edge advisory |

The grandma round runs **after** this pass, as the task requires, so the beginner pass tests the slimmed pages. RED-1/RED-2/RED-3/RED-4 from ROUND-03 remain open and are **not** in this slice; the pass must not regress them (notably: no new dead controls, no new 390 overflow, no contrast regressions).

---

## 7. Out of scope

- **Payload/byte reduction.** Collapsing a disclosure does not shrink the HTML; the manifest stays in the document. If "slim" means transfer size, that needs an on-demand manifest endpoint — a separate design slice, not this distill.
- **Redesign, new palette, new typography, new components.** None.
- **Copy rewrite of the primary path.** Only the coverage legend and the zone count line are new copy, both specified above and both meta/prose.
- **The ask engine, search ranking, corrections intake, or the 90-row eval.** S4 verifies; it does not change behavior.
- **Unrelated open findings:** RED-1 (dead header search on record pages), RED-2 (Rare/Epic contrast), RED-3 (dead nav/breadcrumbs), RED-4 (390 overflow), RED-5 (10.5px), the 390 footer-edge advisory.
- **Any card creation, merge, or push.** This brief is docs only; implementation is separate cards/workers.

---

## 8. Open decisions (owner rulings)

**RULED 2026-12-23 (owner, clarify session): ALL SIX DEFAULTS ADOPTED.** (1) slim = reading density, not payload bytes; (2) SVG map labels reported separately with a 600-word cap, outside the zone ≤800; (3) record grid drops the Source/Build/Locale columns, keeps Status (amber states stay in the primary path); (4) AVAILABLE badge scoped to detail pages via the new rail, `_badge` unchanged elsewhere; (5) coverage manifest rendered in-disclosure only — no download surface; (6) measure queries behind the disclosure, the summary names them. The notes below are the original option text, kept for the record.

1. **Does "slim" mean reading density or payload bytes?** Default (this brief): reading density, with the payload question reported honestly. If bytes are the goal, the manifest needs an on-demand endpoint — a separate slice, and the budget definition changes.
2. **Do SVG map labels count in the zone budget?** Default: no — reported separately, cap 600. Ruling needed if the owner wants them inside the ≤800.
3. **Record grid: drop Source/Build/Locale and keep Status (task prescription), or keep all six columns and drop the duplicate disclosure instead?** Default: drop the three columns, keep Status visible, because the amber states must stay in the primary path.
4. **Normal-state `AVAILABLE` badge:** suppress globally (changes every surface) or scope to detail pages? Default: scope to detail pages via a new rail; leave `_badge` alone. If no ruling, leave the badge.
5. **Should the coverage manifest be downloadable (CSV/JSON) as well as rendered in the disclosure?** Default: no — the disclosure renders the table; a downloadable artifact is a separate surface and would add a second way to read the same receipts. Ruling needed if the data team wants machine-readable access.
6. **Coverage: keep the measure queries behind the disclosure (task scope) or visible for reproducibility?** Default: behind, with the summary naming them. Ruling needed if reproducibility in the primary path outweighs the density win.

---

## 9. Smallest first slice

**S0 alone** is the smallest safe slice: four new stdlib files (two scripts, the budget JSON, one fixture test) and no rendering change, and it produces the exact numbers in §1.2 plus a gate for everything after. If the owner wants a visual change first, **S1 coverage** is the smallest high-value one: one function, one disclosure, 8,846 words moved, no new components, and the risk is concentrated in the legend wording (mitigated by the text specified here).

---

## 10. Commit and verification protocol (for whoever implements)

- Docs only for this brief: one file, repo root, `git add docs/evidence/PAGE-DENSITY-BRIEF.md` then `git commit -m "..." -- docs/evidence/PAGE-DENSITY-BRIEF.md`; verify `git show --stat HEAD` lists only that file.
- Branch: `docs/page-density-2026-12-23` (or the owner's docs branch). Never `git add -A`, never `commit -a`, never `--amend` in the shared checkout, never merge, never push.
- Do not touch the in-flight files already present in the tree (`docs/evidence/QA-GAP-SWEEP-02.md` staged, `docs/evidence/HOTFIX-FIRST-PARTY-GAP-2026-12-23.md` untracked) — other workers hold them.
- After any code slice: restart `:8123`, re-run Method M, re-run the detector at both widths, and run the receipt diff against the pre-change snapshot before reporting.
- The public host is a separate deploy gate with its own SHA header; a green local run is not a green public run.