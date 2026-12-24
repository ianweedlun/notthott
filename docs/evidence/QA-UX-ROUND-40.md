# QA-UX-ROUND-40 — re-attack QA-38 RED-1 (client_build provenance) on the deployed fix

Date: 2026-12-24 (EST) / evidence gathered 2026-12-23T~19:30–19:45 EST. New dated report;
historical reports are dated evidence records and were not edited.
Card `t_f2d42295`, parent land+deploy `t_d40ea4a5` (fix `t_1f3416a1` / verifier `t_584b2688` BLESS).
Skills loaded: `notthott`, `adversarial-ux-test`, `impeccable`.
This round re-attacks the QA-38 RED-1 (raw Python build-dict `repr` in the reading path) on the
deployed fix. QA-UX-ROUND-39 (`t_a8e700eb`) is the vendors lane and was not touched.

## 0. Deploy-SHA gate (hard gate #1, first action)

```
$ /home/ian/notthott-serve/check-sha.sh 941459a85444a996846b8987a1087fab0e2ac6dd03d9ee3a1756c8dc9ead8d82
deployed_sha   941459a85444a996846b8987a1087fab0e2ac6dd03d9ee3a1756c8dc9ead8d82
target_sha     941459a85444a996846b8987a1087fab0e2ac6dd03d9ee3a1756c8dc9ead8d82
manifest_code  941459a85444a996846b8987a1087fab0e2ac6dd03d9ee3a1756c8dc9ead8d82
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Full 64-hex, exit 0. `git rev-parse origin/main` after fetch = the same sha (deploy.commit == origin/main).
Served `/api/v1/manifest`: `oracle.rules_version = "1.3"`, `oracle.generated_at = 2026-12-22T21:13:46.943492+00:00`,
build 1.60.1.71619 / key `2544a6cbf19971cf97258bcc87b3285c` / locale enUS / source cdn, hotfix applied
(dbcache_sha256 `0f6e676b…`). Code and DB moved together (served rules-v1.3 DB with this code — not a RED).
Honest-state note: the manifest `export` block reports its counters as "not provided; pass --summary" with
`exported_at` absent — the manifest states its own gap explicitly rather than inventing a timestamp
(explicit-provenance behavior working as designed; the brief's 2026-12-23T16:05:06Z export time is a
deploy-side fact, not re-asserted by the served manifest).

## 1. RED-1 re-attack — the REFUSED gate

`curl -s https://notthott.weedlun.me/items/14047`:

- `served client 1.60.1.71619` ×**2** plain-text occurrences with mono spans:
  1. the closed-drawer layer pin `world:polestar 1.60.1.71346 (served client 1.60.1.71619)`
  2. the `.sources-builds` line `… retrieved 2026-12-22T19:08:52.870828+00:00 · served client 1.60.1.71619`
- Raw-repr tokens **ZERO**: `{'version'` ×0, `&#x27;version&#x27;` ×0, `'build_key'` ×0, `build_key` ×0.
- All 3 former raw-dict sites (1 `.sources-builds` line + 2 closed-drawer layer pins, QA-38 §9 RED-1)
  now render plain mono text. Served copy is `served client 1.60.1.71619` (the brief's "vs served"
  wording lives in the drawer line `target 1.60.1.71346 · retrieved … · served client 1.60.1.71619`).

**Class sweep — 15/15 valid item pages clean, zero raw-repr tokens, `served client 1.60.1.71619` on every page:**

`/items/14047, 19019, 25, 3829, 159, 744, 2686, 4480, 4485, 4895, 4897, 926, 117, 756, 2762`
→ 15/15 HTTP 200, raw-dict tokens 0, clean served-client copy ×2 each. `served_client_clean` = **true**.

**404s — 4/4 clean:** `/items/2544`, `/items/404`, `/items/99999`, `/items/1` → 404 with **0 rendered
sources section**. (One `sources-builds` string appears per 404 body, but it is the shared inline CSS
class definition in `<style>` — `.sources-builds { … font-size: 12px; … }` — not a rendered section.
No `id="sources"`, no Drop-sources markup.)

## 2. Standing regression controls (brief §7 #1–3)

- **Page↔API parity, `/items/14047`:** API `/api/v1/items/14047` returns `drop_sources` **uncapped**:
  `len(designed)=750, len(recorded)=69, len(conflicts)=63`, availability `partial` — exactly the oracle
  meta counts. Page renders designed table 101 `<tr>` (100 rows + header) + footer `Showing first 100
  of 750 — full list in JSON`, recorded 70 `<tr>` (69 rows). Sampled first designed row page vs API:
  `Stormwind Royal Guard / npc / 100% / 1.60.1.71346` matches API `source_id 1756, chance 100.0,
  layer world:polestar, target_build 1.60.1.71346` — identity + chance match.
- **Schema validation, 5/5 API bodies vs served `$defs/DropSources`:** validated all 5
  (`14047, 19019, 25, 3829, 159`) against the **served** OpenAPI
  (`GET /api/v1/openapi.json` → 200, OpenAPI 3.1.0) with `jsonschema.Draft202012Validator`
  (refs `#/components/schemas/DropSource*` dereferenced from the served doc):
  **0 errors on all 5** (`14047 partial, 19019 empty, 25 empty, 3829 partial, 159 partial`).
- **Honest-state copy:** combined-zero `not a claim` on `/items/19019` and `/items/25` (×1 each, 0 sources
  tables); `chance not recorded` ×3 + `No EG Link sample` ×1 on `/items/3829`; no `0%` invented.
- **Conflicts only inside closed drawer:** `/items/14047` `Also in world:eglink` ×63 total, **63/63
  inside** the single closed `<details>` (no `open` attribute), 0 outside.
- **Build-gap drawer pins:** `world:polestar 2026.12.1 (target 1.60.1.71346)` ×1 and
  `world:eglink 36695d33 (target 1.60.1.71542)` ×1 in the drawer; both retrieved dates present
  (`2026-12-22T19:07:35.637842+00:00`, `2026-12-22T19:08:52.870828+00:00`).
- **Attribution:** `CC BY 4.0` ×2, `GPL-3.0` ×1, `Data from Efficient Games` present on `/items/14047`.
- **Per-field pins:** field table headers `Field / Value / Source / Status / Build / Locale` present
  (13 field rows); `1.60.1.71619` ×14, `enUS` ×11 on the page.
- `href="#"` ×0 on all sampled pages.
- **JS-off SSR:** every evidence HTML in §1–2 came from raw `curl` with no JS — tables, leads, drawer,
  conflicts, field pins all in the served bytes.

## 3. Detector (`impeccable`, both widths, deployed URL)

`/items/14047, 19019, 25, 3829, 159` at 1440×900 and 390×844 — **exit 0 on all 10 runs, 0 blocking
findings.** Advisories: `flat-type-hierarchy` ×1 on 14047/25/3829/159 at both widths (8 total),
0 on 19019 — the known accepted YELLOW-1 design note, non-blocking. The 390
`footer > div` `body-text-viewport-edge` advisory from the 2026-12-22 baseline stays **absent** on all
five pages at 390 (consistent with QA-38).

## 4. Density (hard gate)

`git rev-parse origin/main` = `deploy.commit` = `941459a…` (checked first). Budget extracted from the
deployed sha (`git show origin/main:toolkit/density-budget.json` → diff vs working tree: IDENTICAL).

```
$ python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:8123 --budget <deployed budget> --json
→ exit 0, ok: true, breaches: []
```

9 rows, all `status: ok`. Local 8123 serves the same sha (`manifest.code = 941459a…`, oracle 1.3).
Control routes vs gate table: `/quests/5` 471=471 exact; `/` 219=219 exact; `/ask` rows 142/141 within
re-baselined max 142 (amy co-signed 2026-12-23). `/items/19019` now measures **388 reading vs gate
`now.reading` 395** — a −7-word decrease caused by the RED-1 fix itself (the raw dict repr and the
normalized plain copy differ in token count); within `max_reading 395`, `status: ok`, reported honestly.
No breach, no drift bug.

## 5. Gap probe (sample 3) + coverage

`toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me` → matrix **66 OK / 32 N-A /
2 MISSING, zero flips vs sweep 07** (identical cell values; the 2 MISSING are the same known
`item.media_model` / `npc.media_model` template-facet absences, both carded in FEATURES.md §4).
`/coverage` treated as meta-surface.

## 6. Omnibar parity pass (unannounced, surface this round did NOT touch: spells / ask)

- Asked through the omnibar exactly as typed: **`what is the mana cost of Frostbolt?`** →
  `/ask?q=…` served answer: `ambiguous / item.fact` — "Ambiguous name; candidates: Tome of Frostbolt II
  (#986…) … Tome of Frostbolt XI (#21214…)" — **11 item candidates, no spell candidate**, although
  spell `Frostbolt #116` exists in the build and a live `spell.fact` intent exists.
- Cross-checks: `what does Frostbolt do?` → `ambiguous / spell.fact` with spell candidates (works);
  `what is the mana cost of spell 116?` → `answered / spell.fact` but the body is
  `Frostbolt — spell 116.` — identity only, no mana cost (spell record serves only
  `name/subtext/description/aura_description`; no power-cost field is wired into the record surface).
  Page and API answers are byte-consistent (parity holds); the gap is in the answer content, not
  page↔API drift.
- **Verdict: GAP-YELLOW** (triaged §9). A player asking a natural spell-cost question dead-ends in
  ≤2 interactions: name+mana-cost routes to item.fact Tomes; id-anchored cost question "answers" with
  identity only. Not a broken surface (nav, search, record all work for spell 116; ask handles
  id-anchored and "what does X do" spell questions), so not a GAP-RED. Not carded in FEATURES.md §4 —
  cited here for the triage loop; this card files no cards.

## 7. Real-browser controls

CDP, viewport re-applied after navigation:

- `/items/14047` desktop: `window.__qa_errs` empty (no JS errors); scrollWidth ≤ innerWidth, no overflow.
- 390×844 (`mobile=true`, device metrics re-applied post-nav) on `/items/14047`, `/items/19019`,
  `/items/3829`: `documentElement.scrollWidth = 390 = innerWidth`, body width 390 — **0 overflow**;
  0 console errors.
- Targets: one `<a>` at 154×14 (`JSON (/api/v1/items/14047)`) — inline link inside
  `<p class="sources-foot">`, WCAG 2.5.8 "Inline" exception (same as QA-38, triaged WHITE); all other
  interactive elements ≥24px.
- Min meta copy 12px: 0 elements below 12px among `.sources-builds/.sources-foot/.sources-attr/.mono`.
- Footer disclaimer present ("Deterministic answers only — no guessing… Not affiliated with… Blizzard");
  `class="top"` nav present.
- Screenshot of the fixed sources section on `/items/14047`:
  `/home/ian/.config/browser-harness/tmp/p-9e303be04c9e/shot.png` (session artifact).

## §Triage

_Placeholder for the orchestrator (append-only; do not edit §verdict above)._

## §Verdict

**VERDICT: GREEN.**

- Deploy-SHA gate **MATCH** on full sha `941459a85444a996846b8987a1087fab0e2ac6dd03d9ee3a1756c8dc9ead8d82`,
  build 1.60.1.71619 (key `2544a6cbf19971cf97258bcc87b3285c`), enUS, oracle rules 1.3,
  origin/main == deploy.commit.
- **QA-38 RED-1 is fixed and verified on the deployed build**: 15/15 valid item pages and 4/4 404s clean,
  zero raw-repr tokens, plain `served client 1.60.1.71619` at all 3 former sites. The QA-10-class
  provenance defect that cancelled GOAL.md done-when #4 "trustworthy" is closed on this evidence.
- Standing regressions: all controls pass (parity 750/69/63, schema 5/5 × 0 errors, honest-state copy,
  drawer pins, attribution, `href="#"` ×0, density exit 0, gap matrix 66/32/2 zero flips, detector
  0 blocking at both widths, 0 console errors, 0 overflow at 390).
- One **GAP-YELLOW** (§6: name-anchored spell-cost ask questions route to item.fact / answer with
  identity only — missing depth, not a broken surface), triaged, no card (this card forbids cards).
- FEATURES.md §5A line 379 / §5B line 398 remain `Wait-for-data` — not flipped by this round.

Every finding above names its deployed sha `941459a…` + build `1.60.1.71619` / key `2544a6cb…` / oracle
rules 1.3, evidence gathered 2026-12-23–24 EST.

## §Triage footer (orchestrator, 2026-12-23)

_Adjudicated by the orchestrator (t_a4f16ff8, 2026-12-23). The dated §Verdict above is unchanged;
this footer is append-only._

**Verdict recorded: GREEN — accepted as the binding QA result.** The orchestrator independently
re-ran the deploy gate: `check-sha.sh` on full sha
`941459a85444a996846b8987a1087fab0e2ac6dd03d9ee3a1756c8dc9ead8d82` → **verdict MATCH**,
origin/main == deploy.commit, `https://notthott.weedlun.me` HTTP 200. This closes the QA-38 REFUSED
cycle with a GREEN re-attack; no owner escalation (the two-refusal rule never triggered).

Adjudication of every finding:

- **QA-38 RED-1 re-attack**: fixed and verified on the deployed build (15/15 valid item pages +
  4/4 404s clean; plain `served client 1.60.1.71619` at all 3 former sites). Closed.
- **GAP-YELLOW (name-anchored spell-cost ask dead end — e.g. "what is the mana cost of Frostbolt?"
  routes to item.fact Tomes / identity-only answer; spell 116 exists, spell.fact live, no power-cost
  field wired on the spell record)**: **CARDED** to the ask lane (implementation card for the
  spell power-cost fact, eval rows first per FEATURES §5B rules) rather than silently dropped.
  No fix in this round — missing depth, not a broken surface.

**FEATURES.md flips executed per brief §7 (§6.A):** §5A line 379 (`Dungeon loot / drop sources`)
and §5B line 398 (`Drop sources`) flipped from `wait-for-data` to **Delivered**, recording URL
https://notthott.weedlun.me/items/14047, deployed sha
`941459a85444a996846b8987a1087fab0e2ac6dd03d9ee3a1756c8dc9ead8d82`, `check-sha.sh` verdict MATCH,
report `docs/evidence/QA-UX-ROUND-40.md`, impeccable detector clean at both widths (10 runs, 0 blocking), and the
exact counts with the honest-limits cell VISIBLE: no client loot table; Polestar records sources for
1,774 items (38,105 rows, partial, no sample size); EG Link player-recorded samples for 773 items
(545 rows, 1–3 players, 409/482 base sources <10 windows); 750 designed / 744 with chance on item
14047, page capped at 100; 69 recorded rows / 66 base sources; 395 item_source conflicts;
rules v1.3.

**Heading reconciliation:** the §4 matrix has no drop row — the flipped rows are FEATURES.md §5A
("A. Lookup depth after the 5 live kinds") line 379 and §5B ("B. Ask-with-graphics + new intents")
line 398, recorded here explicitly rather than silently calling them §4 rows.

The flips land as their own PR with this footer (docs-only; deployed after merge per the standing
deploy-after-every-merge rule). This report is a dated evidence record and is not edited above the
append line.
