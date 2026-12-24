# QA GAP SWEEP 03 — matrix diff vs sweep 02 + item-sets parity pass + detector baseline (t_ed31ef33)

Date: 2026-12-23. Standing gap sweep round 03 (PLAN.md §18). Sweeps 01/02 untouched; this is a new dated report.

## 1. Deploy-SHA gate

```
$ /home/ian/notthott-serve/check-sha.sh
deployed_sha   e1774ff32e17001e47705af77f7a4db3d5101d73fc2ecbab4d909db60f1a51f1
target_sha     e1774ff32e17001e47705af77f7a4db3d5101d73fc2ecbab4d909db60f1a51f1
manifest_code  e1774ff32e17001e47705af77f7a4db3d5101d73fc2ecbab4d909db60f1a51f1
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Deployed build: code e1774ff3 (head of origin/main; PR #133 re-pin labels + PRs #136/#138 rare slices on top of the sweep-02 build), build 1.60.1.71619, key 2544a6cbf19971cf97258bcc87b3285c, hotfix applied, exported 2026-12-23T16:05:06Z, forever-db v0.2.0. Build banner verified live on `/models/coverage` (1.60.1.71619 · key 2544a6cb… · Code e1774ff · locale enUS · base+hotfix).

## 2. Probe + matrix diff vs sweep 02

`toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me --sample 3` run FIRST, before any hand check. Raw JSON retained: task workspace `probe_raw.json`. Exit 1 (expected while any cell is MISSING).

Matrix (10 kinds × 10 surfaces = 100 cells): **66 OK, 32 N-A, 2 MISSING** — identical counts to sweep 02.

Diff vs sweep 02 baseline (66 OK / 32 N-A / 2 MISSING) — cell-by-cell:

| Cell | Sweep 02 | Sweep 03 | Note |
|---|---|---|---|
| item.media_model | MISSING | MISSING | see classification below — surface is now PARTIAL, not a clean flip |
| npc.media_model | MISSING | MISSING | see classification below — surface is now PARTIAL, not a clean flip |

No cell flipped OK→MISSING. No cell flipped MISSING→OK, so there are no flips to verify against fix cards — and none is claimed.

### media_model honest classification: PARTIAL (not a false positive, not a flip)

The 3D slices 0–4 landed (fix cards verified in `git log`: Slice 0 `t_68c7a542` #121, Slice 2 serving `t_781e85bc` #126, Slice 1a/1b `t_5bcd2924`/`t_31c04a08` #128, Slice 3 viewer `t_accb12c7` #132, Slice 4 coverage `t_9d04e6e4` #131; brief `t_413a6b35` #115). Measured on the deployed build:

- `/models/coverage` live (200, server-rendered baseline table, per-FDID rows, build pin + `unverified at install scope` labels, re-measure command quoted on-page).
- `/model-files/148234.glb` serves 200, `model/gltf-binary`, 51,480 B (manifest-exact; immutable+ETag per Slice 2).
- Model section present and verified **in a real browser** on the two positive fixtures: `/items/19019` (canvas 858×536, `data-state="ready"`, byte progress "51,480 of 51,480 bytes received", model rendered — Thunderfury mesh, manifest table Name/FDID/triangles/materials/textures/build) and `/npcs/2671` (`data-model-url="/model-files/126061.glb"`).
- Honest empty states verified live on the two negative controls: `/items/733` = "No model in this client build" with counts + coverage link; `/npcs/1` = "Not in this client build" with counts + coverage link. Matches Slice 3 acceptance criteria 1–2.
- **Every other record renders no model section at all** (`server._model_section_html` returns `""` outside the §11 slice set): the probe's sampled `/items/6292` and `/npcs/246` — both in kinds with 8,891 / 190 model-resolving records per the coverage page — carry no section.

Per the card's classification rule this is a **depth/parity gap, not a broken claimed-live surface**: docs/evidence/MODEL-VIEWER-BRIEF.md §11 scopes the first slice to exactly 2 positives + 2 negatives ("If this slice passes, Slice 1 expands to the full bounded set"), and the code docstring states "slice fixtures only (§11)". So: **0 GAP-RED; 1 GAP-YELLOW (carried under the brief's staged plan — the §6 brief goal "honest, non-empty state for every record" is not yet implemented for general records; the expand-to-bounded-set slice is the brief's own next step, not a new defect).** The probe cell status MISSING stays the honest corpus-level verdict; PARTIAL is the surface-level truth.

### Rare slices 1–3 (landed since sweep 02; not matrix cells — verified, not assumed)

- Rare Slice 1 `t_f39521e8` #127 (rarenpc annotation importer): rarenpc annotation provenance lines render on `/npcs/{id}` (e.g. `/npcs/2671`: "rarenpc annotation · layer community:forever", `rare_status` / `rare verdict` fields).
- Rare Slice 2 `t_491ffb4b` #136 (rare pin layer on zone maps): `/zones/12` renders "Rare (ForeverDB) 5 listed / 5 drawn / 0 no-[spawn]" with per-pin rarenpc attribution.
- Rare Slice 3 `t_a79a5102` #138 (positive-only rare badge + details row on `/npcs/{id}`): covered by the same annotation rendering above.
- Rare Slice 4 (`t_d38f6437`) is RUNNING — its ask intent was not probed and is not counted as a missing surface.

## 3. Parity pass — `/item-sets/{id}` (real browser, live build, unannounced)

Player question: *"what's in this set and what are the bonuses?"* Surface untouched by recent rounds (sweep 02 covered omnibar + `/search`; subsequent rounds covered provenance drawers and reputation).

- `/item-sets` index: 545 set links, each with member count ("(8 member items)"). **0 interactions** to see the list; nav "Sets" is 1 click from `/`.
- Click "Dreadmist Raiment" (interaction **1 of ≤2**) → `/item-sets/183`: H1 "Dreadmist Raiment", breadcrumb `Item sets › Dreadmist Raiment`, Details table (ID, Name, 8 Members each linked to `/items/{id}`, required-skill honest "none recorded"), **Set bonuses** section: (2)–(6) thresholds, each bonus linked to its spell record. Provenance "Where this came from" names both builds (world layer targets 1.60.1.69893 vs client export 1.60.1.71619) with the not-adjusted-across-gap caveat. **Question answered in full within the ≤2-interaction budget. PASS.**

WHITE (grumble, not filed): bonus labels are raw spell names ("S03 - Heal Proc on Cast - Dreadmist Raiment", "Increased All Resist 08") — template-grade text, already the carded spell-tooltip-resolution gap (FEATURES.md §4 "Spell tooltip resolution — parity needed"); not re-filed.

## 4. Detector baseline diff

`impeccable detect --json` at **1440×900** and **390×844** on the probed pages: `/`, `/models/coverage`, `/items/19019`, `/npcs/2671`, `/items/733`, `/npcs/1`, `/item-sets`, `/item-sets/183` (16 page×viewport runs; TMPDIR under /tmp; launcher executable).

Results (16 page×viewport runs):

- **1440×900: exit 0 on all 8 pages — CLEAN.**
- **390×844: exit 0 on 7 of 8 pages.** `/models/coverage` exits 2 with **2 findings, one antipattern**: `text-overflow` (warning) on `p.muted.coverage-firstline` — "overflows its box by 354px" — and its child `p.muted.coverage-firstline > code:nth-of-type(2)` — "overflows its container by 354px". Cause: the unbreakable source-pin span `wowf-1.60.1.71542.sqlite@sha256:102cabc0…` cannot wrap at 390; the sha is visibly clipped mid-hash (screenshot evidence) — on a provenance-first page the one value a verifier needs is unreadable at mobile width.

New finding triage — **GAP-SWEEP-03-YELLOW-1** (not in the known-advisory list): classified YELLOW, not RED — warning severity, single diagnostics route, page content fully usable, no functional block; but the clipped sha256 is a provenance-first smell and the fix is one wrap rule (`overflow-wrap: anywhere` on the coverage firstline code). Not carded here (report-only round); left to the gated triage footer.

All other probed pages — including the four model-section routes (`/items/19019`, `/npcs/2671`, `/items/733`, `/npcs/1`) at both widths, matching the Slice 3 detector gate — are clean. The footer 390 `body-text-viewport-edge` advisory stays fixed (absent on all 8 pages).

## 5. Verdict

**PASS** — gate MATCH (deployed = target = `e1774ff3`, build 1.60.1.71619, key 2544a6cb…). Probe: matrix 66 OK / 32 N-A / 2 MISSING, zero cell flips in either direction vs sweep 02 — 0 regressions, no false-positive flips claimed. The two `media_model` cells are honestly **PARTIAL**: the §11 slice set (2 viewers + 2 honest empty states) is live and hand-verified in-browser on the deployed build; general model-resolving records (8,891 items / 190 creatures) carry no section by the brief's own staged scoping (brief §11 — "Slice 1 expands to the full bounded set" after this slice passes) — carried GAP-YELLOW under the brief, 0 new GAP-RED. Rare Slices 1–3 verified live on records. Parity pass `/item-sets/{id}`: question answered in 1 interaction, PASS. Detector: clean 1440 on all 8 probed pages; 390 clean on 7/8.

Findings this round: **0 RED, 1 YELLOW** (GAP-SWEEP-03-YELLOW-1, new: `text-overflow` warning on `/models/coverage` at 390×844 — unbreakable source-pin sha256 span overflows by 354px and clips mid-hash; one-line wrap fix). Standing `media_model` PARTIAL depth gap remains under docs/evidence/MODEL-VIEWER-BRIEF.md (`t_413a6b35`) and is not re-filed.

---

## 6. Triage footer (orchestrator, 2026-12-23)

Adjudicated every finding from this round (t_3a086325):

- **GAP-SWEEP-03-YELLOW-1** (`text-overflow` on `/models/coverage` at 390×844, unbreakable source-pin sha256 span clips mid-hash, 354px): **adjudicated: fix in code.** Not accepted as-is — on a provenance-first page the clipped sha256 is exactly the value a verifier needs, and the fix is a one-line wrap rule. Fix card **t_946d8b5a** (bender, priority 6, `overflow-wrap` on `.coverage-firstline code` in `toolkit/notthott/server.py`), land+deploy card **t_b0fbe287** (orchestrator, gated on the fix). The next standing QA round re-attacks after deploy and should show 390 clean on `/models/coverage`.
- **media_model PARTIAL / GAP-YELLOW carried under t_413a6b35**: **adjudicated: not-a-failure this round** — the §11 slice set is live and hand-verified; general-record expansion is docs/evidence/MODEL-VIEWER-BRIEF.md's own staged next step, not a new defect. Not re-filed.
- **item-sets WHITE grumble** (template-grade bonus labels): **adjudicated: already carded** under FEATURES.md §4 spell-tooltip-resolution; not re-filed.

No flip claims existed to verify (zero cell flips vs sweep 02). No RED findings — no rollback, no re-deploy. Deploy gate at triage time: no land/deploy card running.
