# Decisions log (delegated and owner)

Append-only. Each entry: date, decider (owner | dwight), decision, evidence (file/commit/command), what it changes, overturn status.

Authority: PLAN.md §17 "Decision authority delegation to dwight — 2026-12-23".

Co-sign rule (PLAN §17 rule 2): any change to a binding verifier criterion takes effect only after amy co-signs. Entries below marked `cosign: amy — PENDING` are decided but NOT in effect until amy's co-sign is recorded in a later entry.

Evidence basis for the 2026-12-23 zone-level entries: `origin/main` at `ae9e0da` (brief unchanged since `b88586b`; ORACLE.md +21 lines in between, not touching the cited rules). All counts below were re-derived read-only (mode=ro) by `o2o5_rederive.py` against `wowf-1.60.1.71619.sqlite`, `oracle-v1-2026-12-23.sqlite`, `annot-cjber-2026-12-22.sqlite`; the script is in the dwight scratch dir, not committed. Not verified: the client-side build 1.60.1.71542 variant of AreaTable (brief §12 says row-identical; not re-checked here); the live server output (no live check was run).

---

## 2026-12-23 — O2 conflict materiality (ZONE-LEVEL-DERIVATION-BRIEF §11)

- **Decider:** dwight (delegated, PLAN §17)
- **Decision:** ADOPT the proposed default — exact integer compare. A ledger row is written when any endpoint of an eligible non-chosen source band differs from the chosen band by ≥1 level. Tolerance is NOT adopted.
- **Evidence:**
  - Re-derivation (`o2o5_rederive.py`, run 2026-12-23): ledger = **179 rows / 93 areas**. Breakdown matches brief §4.5 exactly: anchor_wiki→E 40, →Q 39, →N 38; anchor_client→E 2, →Q 2; derived E→Q 10; Q→E 14; N→E 1; Q→N 25; N→Q 8.
  - Tolerance variants re-derived: `>5` = 49, `>2` = 117 (matches brief).
  - Exact-equal pairs (not logged) = 3 (2 anchor_wiki/N, 1 E/Q); without the "bands that agree are not logged" filter the count would be 182 — the filter is part of the rule, see brief §4.5.
  - `origin/main:ORACLE.md` line 152: "numeric compare on real values. No fuzzy matching at v1."
- **What it changes:** the conflicts-ledger row count for `zone_level` is 179 (brief §7.3, §7.4 `zone_levels_ledger_rows = 179`; Z1 AC3). Build report asserts 179 / 93. Tolerance would reduce the ledger to 49 (>5) or 117 (>2) and hide small anchor-vs-derived differences.
- **Cosign:** amy — PENDING. The 179 / 93 assertion is a binding verifier count (Z1 AC3). Not in effect until amy co-signs.
- **Overturn status:** decided by dwight, owner may overturn.

## 2026-12-23 — O3 band constants and thresholds (§11, §4.2–§4.4)

- **Decider:** dwight (delegated, PLAN §17)
- **Decision:** ADOPT the proposed default — freeze exactly as measured: E = p10–p90 when n≥3 (else raw min–max); Q = p15–p85 when n≥5 (else min–max); N = p20(level_min)–p80(level_max) when n≥5 (else min–max); round half up = `floor(x+0.5)`; linear interpolation on the sorted sample; subtree rollup via `AreaTable.ParentAreaID`; tier-0 anchors, then E>Q>N tier-1, then largest-n tier-2 with E>Q>N tie-break. Constants are re-measured only on a new anchor set or build pin (brief §4.2).
- **Evidence:**
  - Calibration re-run against the 40 wiki anchors (`o3_calib.py`) reproduces brief §4.4 exactly: E p10–p90 (chosen): 40 areas, exact 0, ≤2 = 24, ≤5 = 39, median 2.0, p90 4. E raw min–max: exact 6, ≤2 20, ≤5 30, median 2.5, p90 10. Q p15–p85: 39, 0, 8, 28, median 3.0, p90 10. N p20–p80: 40, 2, 17, 31, median 3.0, p90 10.
  - Method distribution re-derived: anchor_wiki 40, anchor_client 2, derived_client_exploration 706, derived_quest_levels 66, derived_npc_levels 12 (826 rows); tier1 73, tier2 711; single-level 718; not derivable 595 (= 1,421 − 826); world-content 131 covered of 135 zone IDs (4 unresolvable: 1585, 10073, 10074, 10089).
  - Worked examples re-derived: 12→1–10, 44→15–25, 16593→3–12, 16591→36–44, 9→1–5 (n=14), 132→2–5 (n=13), 1519→18–60 (n=94), 1637→34–60 (n=137), 19→40 (n=1, tier2), 131→5 (n=1, tier2), 209→20–24 (n=31), 491→25–31 (n=41), 21/30/65/2/7/13 no row.
  - **Caveat (does not contradict the default):** the threshold/percentile choice was selected on the same 40 wiki anchors that also serve as tier-0 overrides. No holdout exists. In the calibration re-run, E p10–p90 was the best of the five percentile pairs tested on exact-match and ≤5 counts (p5–p95 ties on ≤2 at 24 but is worse on ≤5 at 35 vs 39). Treat the constants as an in-sample fit; the brief's own re-measure rule (§4.2) stands.
- **What it changes:** freezes the band rule; Z1 AC5 synthetic tests will encode the thresholds (E n=2 vs 3; Q n=4 vs 5; N n=4 vs 5), so these are binding verifier criteria.
- **Cosign:** amy — PENDING (binding threshold criteria in Z1 AC5). Not in effect until amy co-signs.
- **Overturn status:** decided by dwight, owner may overturn.

## 2026-12-23 — O4 not-derivable wording and gap token (§6, §8.2)

- **Decider:** dwight (delegated, PLAN §17 — evidence-backed copy/product choice)
- **Decision:** ADOPT the proposed default — gap token `zone_level_not_derivable` for the no-row state (595 areas), with the neutral §6 sentence. This supersedes the `zone_level_not_recorded` / "No level range recorded for this zone (42 zones carry a derived range)" copy in `HELD-DATA-PARITY-BRIEF.md:321` and `:344` for the zone-level no-row state only. Constraint attached to adoption: the "826 of 1,421" figure in the sentence must be rendered from `oracle_meta` (`zone_levels_rows` / area count at build time), not hard-coded in the template, so the copy cannot drift from the built table.
- **Evidence:**
  - The 595 no-row areas are exactly the areas whose subtree has zero positive `ExplorationLevel`, zero oracle quests with level≥1, and zero NPC level observations. Re-derivation: a row is emitted iff at least one source has ≥1 observation, so "no row" ⇔ "no source" (1,421 − 826 = 595).
  - Token not present in code at HEAD: `git grep 'zone_level_not_derivable\|zone_level_not_recorded'` returns only the ZONE-LEVEL brief (lines 406, 538, 577, 702) and `HELD-DATA-PARITY-BRIEF.md:344` (`zone_level_not_recorded`). No toolkit code uses either.
  - "Not recorded" implies a missing record; the zone has no stored level data and no record to be missing (brief §11 O4 alternative rejected on the same ground). HELD copy at `:321` also says "1,379 of 1,421" for the old no-annotation state — that is a different state and is not changed here.
- **What it changes:** gap token name and copy for the 595 zone pages and the `/api/v1/zones/{id}` `gaps` array. Z2 AC2 (`level_range: null` + gap token for area 21) will test this token name → binding criterion.
- **Cosign:** amy — PENDING (Z2 AC2 tests the token). Not in effect until amy co-signs.
- **Overturn status:** decided by dwight, owner may overturn.

## 2026-12-23 — O5 anchor-vs-derived conflicts in the drawer (§11, §5.2)

- **Decider:** dwight (delegated, PLAN §17)
- **Decision:** ADOPT the proposed default — log all differing alternatives, including those under an anchor row (the anchor is the displayed value; the derived alternatives appear in the "Where this came from" drawer, never on the reading path).
- **Evidence:**
  - Re-derivation: anchor-chosen ledger rows = **121** (anchor_wiki 117 = 40 + 39 + 38; anchor_client 4 = 2 + 2), matching brief "121 of the 179". Non-anchor rows = 58 (179 − 121), the rejected alternative.
  - 42 anchors, all 42 appear in the ledger; 2 anchor-vs-N pairs agree exactly and are not logged (consistent with the "agree → not logged" rule).
  - `origin/main:ORACLE.md` line 152 (numeric compare, no silent differences) — "never silent" is the principle in brief §4.5/§7.3.
- **What it changes:** the drawer for the 42 anchor zones lists up to 3 alternative derived bands each; the reading path does not change. Logging only non-anchor rows would make anchor overrides silent, which the brief rejects.
- **Cosign:** none. The binding count (179 / 93) is governed by O2 (cosign routed there). O5 chooses which of those rows the drawer displays; no Z1/Z2 AC in brief §9 asserts the 121 count or drawer conflict copy.
- **Overturn status:** decided by dwight, owner may overturn.

---

## Not decided here (explicit)

- **O1 (rules v1.4 bump)**: owner-only per PLAN §17 and already closed by the owner (v1.4). Not touched.
- No change to `ORACLE.md`, `PLAN.md`, `ZONE-LEVEL-DERIVATION-BRIEF.md`, `HELD-DATA-PARITY-BRIEF.md`, or any gate/criterion file.
- Amy co-signs for O2, O3, O4 are outstanding; these three decisions have no effect on a binding verifier criterion until those co-signs are recorded (append as a later dated entry).

## 2026-12-23 — Binding co-sign by amy (t_a68669c6) for O2, O3, O4

- **Decider:** amy (binding co-sign per PLAN §17 delegation; verifier of record)
- **Result:** O2 AGREE, O3 AGREE, O4 AGREE. O5 needs no co-sign (dwight entry above).
- **Re-derivation (read-only, mode=ro, private DBs; no data copied):** O2 179 ledger rows / 93 areas, 49 at >5 and 117 at >2 reproduced; O3 calibration over 40 anchors: 0 exact, ≤2 = 24, ≤5 = 39, median 2.0, p90 4; O4 1421 − 826 = 595 no-row areas, none with an E/Q/N band.
- **Yellows recorded, not blocking:** (a) O3 p90 is the floor-index statistic (linear interpolation gives 4.1); the calibration statistic's percentile method must be named in the frozen constants. (b) O3 calibration is in-sample on the 40 anchors, accepted as a frozen constant, not a validated generalisation. (c) O4 token absence checked against the working tree, not origin/main; result unchanged.
- **Effect:** O2, O3, O4 are now binding acceptance criteria for zone Z1/Z2 cards. Any change to them needs a new dated entry and amy's co-sign.
- **Overturn status:** owner may overturn; a change needs amy's co-sign again.

## 2026-12-23 — Owner waiver: two-refusal escalation rule, Uldaman criterion-3 card lineage only (owner, chat)

- **Decider:** owner (explicit chat instruction: "Waive just for this card. It was refused under the old workflow.")
- **Decision:** waives the PLAN §17 owner-only escalation after two refused cycles, for the Uldaman criterion-3 lineage (refused t_b7489094 and t_29a8bff1) ONLY. Dwight may decide criterion 3 under the §17 delegation. No other card, lineage, or rule is affected.
- **Evidence the decider will use:** t_80cec1a5 (evidence only): pins=consistent, ask=consistent on deployed sha f7aef874 (check-sha MATCH). The 0-pin mismatch was NOT reproduced on the deployed build; zone 44 and 12 resolve to Redridge Mountains and Elwynn Forest, not Uldaman. ORACLE.md:98 governs spawns.
- **Conditions:** (a) if Dwight chooses B (amend criterion 3), it takes effect only after amy co-signs; (b) if he chooses A (engineering), it runs through the normal bender card and amy BLESS path; (c) if he finds the premise stale, he must say so, and amy re-verifies on the deployed sha before any criterion change.
- **Overturn status:** owner may overturn this waiver at any time.

## 2026-12-23 — Uldaman criterion 3 (pin count = ask count): PREMISE STALE (dwight, card t_f0fc62a3)

- **Decider:** dwight (delegated under PLAN §17; owner waiver of the two-refusal rule for the Uldaman criterion-3 lineage only, entry above)
- **Decision:** PREMISE STALE. The reported mismatch (zone 44 / zone 12 pin layer draws 0 pins while ask reports 8 / 5 drawn) does not reproduce on the deployed sha. Criterion 3 needs no code or criterion change. Amy must re-verify criterion 3 on target 1b5209ca; this entry does not mark it passed.
- **Deploy gate:** `/home/ian/notthott-serve/check-sha.sh 1b5209ca6245fb010067890f1cae3c0ec35612e2a0168f2f8580d626fc42f30b` → verdict MATCH. deployed_sha = target_sha = manifest_code = 1b5209ca6245fb010067890f1cae3c0ec35612e2a0168f2f8580d626fc42f30b; site_build 1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c); live_http 200.
- **Evidence (live, read-only GETs, counts only):**
  - `curl -s https://notthott.weedlun.me/zones/44?pins=rares`: 93 `data-pin-layer="rares"` elements; text "8 listed / 8 drawn / 0 no-spawn". Zone 12: 19 elements; "5 listed / 5 drawn / 0 no-spawn". Both carry `data-pin-build="1.60.1.71619"`.
  - `curl -s "https://notthott.weedlun.me/ask?q=rare+mobs+in+zone+44%3F"`: "8 listed / 8 drawn / 0 no-spawn", resolves to Redridge Mountains · 44. `…zone+12%3F`: "5 listed / 5 drawn / 0 no-spawn", Elwynn Forest · 12.
  - Deployed serve command (`ps`, pid 199243): `--db wowf-1.60.1.71619.sqlite --world-db world-questie-5a68449a377a-v2.sqlite --oracle oracle-v1-2026-12-23.sqlite`.
  - Amy's REFUSE t_29a8bff1 (completion metadata) ran a local server from a fix worktree with `world-blizzardapi` and `oracle-v1.3-2026-12-23`, and the run measured 0 drawn. That is not the deployed configuration (different world DB and oracle version, not the live serve command), so it does not refute the live result.
- **Code (at 1b5209c):** the zone pin layer reads world-layer spawns (`toolkit/notthott/zone_map.py:634-648`, `_rare_pins`; header cites world:questie zone-% spawns), per ORACLE.md spawn row (line 98: NPC spawns = QuestieDB v2). The ask count reads oracle `npcs.spawns` (`toolkit/notthott/ask.py:1776`, `_rare_spawn_count_in_zone`, called at `:1985`). The two sources are different tables. They agree on the deployed build because both are populated for zone 44 / 12. That agreement is data-dependent, not structural.
- **Criterion-number note:** the card body calls it "criterion 3". In the lineage's verification cards, the pin-count-equals-ask check is criterion 4 in t_b7489094 and "criterion 3" in t_29a8bff1 (its six-criteria list). This entry treats it as the pin-count-equals-ask check, which is what the premise concerns.
- **What it changes:** nothing in code, criteria, or verify cards. Records that the mismatch is not current on 1b5209ca.
- **Watch item (not a defect at this sha):** the two spawn sources are different, so a rebuild with a world DB lacking zone-44/12 spawns would reproduce the 0-drawn state. Unify the source on a future bender card if that happens; not requested here.
- **Cosign:** amy re-verify of criterion 3 on 1b5209ca REQUIRED (verify card, normal path). No criterion amended, so no co-sign of a criterion change is needed.
- **Overturn status:** decided by dwight; owner may overturn.

## 2026-12-23 — Owner confirmation of PLAN.md synthesis direction and ORACLE.md precedence

- **Decider:** owner (chat confirmation, 2026-12-23: *"PLAN.md I confirm."*)
- **Decision:** Confirmed the synthesis direction in `PLAN.md` §17 ("One synthesised value per field via a deterministic, documented precedence; differences only in the 'Where this came from' drawer; never a multi-option menu on the reading path") and the documented precedence it refers to in `ORACLE.md` (as implemented in ORACLE v1.3).
- **Evidence:**
  - `PLAN.md:325–328` (pre-edit synthesis bullet in §17).
  - `origin/main` (`ceb1a8d`) `ORACLE.md` precedence sections: `ORACLE.md:7–12` (`## Why`), `ORACLE.md:35–73` (`## Principles`), `ORACLE.md:75–105` (`## Field precedence table — rules v1`), `ORACLE.md:107–131` (`## Field precedence table — spell tooltips, rules v1.2`), `ORACLE.md:133–144` (`## Field precedence table — held-data parity surfaces, rules v1.3`), and `ORACLE.md:173–200` (`## History`).
- **What it changes:** `PLAN.md` §17 synthesis bullet label only (`(draft below, pending owner confirm)` → `(owner-confirmed 2026-12-23 — direction and documented precedence in ORACLE.md; see DECISIONS-LOG.md)`). No `ORACLE.md` text or ruling wording changed.
- **Overturn status:** owner may overturn.

## 2026-12-23 — PTR diffs internal-only on the live site (FEATURES §8 item 3)

- **Decider:** owner (chat, 2026-12-23)
- **Decision:** PTR diffs remain internal-only on the live site (answers `FEATURES.md` §8 item 3: `/changes` will not expose the 1.60.2 PTR diff behind a visible product/namespace switch).
- **Evidence:**
  - `origin/main:PLAN.md` line 336 (`1b5209c`): `"  live-vs-PTR stays internal-only; live-to-live diffs publishable. Resolves the §17"`
  - `origin/main:FEATURES.md` line 608 (`1b5209c`): `"3. **PTR on the live site:** may `/changes` expose the 1.60.2 PTR diff behind a visible product/namespace switch? (open as of 2026-12-23)"`
- **What it changes:** `FEATURES.md` §8 item 3 label only (no change to `PLAN.md` or any §17 text).
- **Overturn status:** owner may overturn.

## 2026-12-23 — Option A: server.py decomposition approved as a scoped work stream

- **Decider:** owner (chat, 2026-12-23 EST)
- **Decision:** Option A — approve `toolkit/notthott/server.py` decomposition as a scoped work stream: brief → dwight's rulings → bender implements behind byte-identical control routes, density, OpenAPI, and detector gates → dated §17 entry superseding the hotspot rules (unblocks parallel slices and kills the single-lane critical path).
- **Evidence:**
  - `toolkit/notthott/server.py`: 9,899 lines / 485,727 bytes, 228 `def`s, `_handle_get` at line 8597 → `do_GET` at line 9761.
  - Queue/dispatch: 15 `todo` cards with a transitive root at one running card; 1/10 dispatch slots active.
  - Landing: `scripts/land.sh` cherry-pick abort on conflict; `c77ddad` (#147) documented `server.py` conflict.
- **What it changes:** Appends the dated §17 ruling in `PLAN.md` authorizing the decomposition work stream. **Supersession timing:** hotspot serialization rules in `DIFF-PAGE-BRIEF.md` §9, `HELD-DATA-PARITY-BRIEF.md` §8, and `ZONE-LEVEL-DERIVATION-BRIEF.md` §9 stay in force until the refactor lands, is deployed, and its QA round is GREEN; no card may start parallel `server.py` implementations on the strength of this ruling alone. **Bounds:** authorizes the decomposition work stream only; does NOT authorize rules-version bumps, risk acceptances (`OWNER-RISK-*.md`), legal/ToS changes, escalation changes, any override of amy's BLESS/REFUSE, or skipping verification/deploy gates; changes no prior §17 ruling; dwight's §17 delegation (brief open decisions with defaults, amy co-signs binding criteria, self-grading exclusion) is unchanged.
- **Overturn status:** owner may overturn.
