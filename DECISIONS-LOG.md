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

## 2026-12-23 — SERVER-HOTSPOT-BRIEF open decisions D1–D8 (dwight, §17 delegation; card t_95d16ebd)

- **Decider:** dwight (delegated under PLAN §17 "Decision authority delegation to dwight — 2026-12-23": brief open decisions where the brief states a proposed default and evidence supports it; evidence-backed product/copy choices; QA verdicts; gate/threshold/criterion/density re-baselines subject to §17 rules 1–3).
- **Authority classification FIRST (§17 rule 3, self-grading exclusion):** No decision here is a change to a gate that one of dwight's own *open* QA verdicts depends on. dwight's last QA verdict (QA-UX-ROUND-35, `t_102211b2`) is GREEN and closed; D6 rules *zero* diff to density gates; D5/D8 establish criteria for a FUTURE refactor card (`t_21a3e301`), not an amendment of an existing gate. **Self-grading exclusion does NOT apply** → dwight may rule D1–D8. §17 rule 2 still binds: any change to a binding verifier criterion carries `cosign: amy — PENDING` and is not in effect until amy co-signs; amy's binding verifier card `t_e145d499` (gated on `t_21a3e301`) runs the verify script on the exact sha and is the co-sign point.
- **Scope classification:** An architectural decomposition work stream is SCOPE, OWNER-ONLY. It is **already owner-ruled**: PLAN §17 "Owner ruling 2026-12-23 — Option A: server.py decomposition approved as a scoped work stream" (`dc26e29`, PR #169, deployed, `check-sha.sh` MATCH). dwight does NOT approve it; this entry rules only the DESIGN pick inside that authorized work stream. **Label collision (brief §0):** PLAN's "Option A" = the authorization (owner's chat menu); the brief's 1-3-1 is A = status quo / keep serialization, **B = route registry + per-surface handler modules (PICK)**, C = framework split. Cards titled "(Option A)" (e.g. `t_21a3e301`) use the PLAN label; their bodies describe brief B. The two "A"s did not flip this ruling.
- **Deploy/build header (round traceability):** deployed_sha = target_sha = manifest_code = `dc26e29482b49ec5a6af39c2af0a846b5d2380cfe492ccd9df6dd39d8596cc34`; site_build `1.60.1.71619` (key `2544a6cbf19971cf97258bcc87b3285c`, locale enUS, source cdn, dbcache applied), exported_at `2026-12-23T16:05:06Z` (live `_meta` of `wowf-1.60.1.71619.sqlite`, read-only); live_http 200; `check-sha.sh` verdict **MATCH**. Evidence docs: `SERVER-HOTSPOT-BRIEF.md` (667 lines, `a0a441db`, branch `brief/server-hotspot-t_6bb8757d`, base `dc26e29`) and `COMPARABLE-SITES-RESEARCH.md` (460 lines, `8a940e5`, branch `research/comparable-sites-t_93fdcacc`, base `90ec2f0`; verified NOT on origin/main via `git merge-base --is-ancestor`; read via `git show 8a940e5:...`, sha256 `f83c325f…`, identical to the workspace copy).

### Evidence reproduction (all commands run 2026-12-23 against `origin/main` = `dc26e29`)

| # | Brief claim | Result | Command / measured |
| --- | --- | --- | --- |
| E1 | `server.py` 9,899 lines / 485,727 B; sha256 `b9c08c22…` | **REPRODUCES** | `git show origin/main:toolkit/notthott/server.py \| wc -lc` → `9899 485727`; `sha256sum` → `b9c08c22b934767345ed7df4c32d4eb3382f85044bc5629167fe5dcc64b9990f` |
| E2 | 231 def/class (229 def + 2 class), 140 top-level funcs | **REPRODUCES** | `ast.parse` census; classes `RateLimiter` 8200–8219, `SliceHandler` 8222–9801 |
| E3 | `_handle_get` 8597–9627 = 1,031 lines; `_handle_post` 9629–9759 = 131; `do_GET` 9761–9766 = 6; span 8597→9761 = 1,164 | **REPRODUCES** | AST spans; `do_HEAD` 9768, `do_POST` 9777, `do_OPTIONS` 9784 also checked |
| E4 | +1,042/−49 `server.py` diff | **REPRODUCES as a COMMITTED diff** | `git show --numstat 776dfc9 -- toolkit/notthott/server.py` → `1042 49`; full commit 13 files +3,930/−52 at 17:01:46 EST; on branch `diff-page-t_a979eda4`, **NOT** on origin/main. The brief's "uncommitted at 16:58" wording is stale — it is now commit `776dfc96`. |
| E5 | 986/1,042 (94.6%) of added lines outside `_handle_get`; +56 inside; new span 1,026 | **REPRODUCES exactly** | Hunk analysis of `776dfc9`: 1,042 added lines, 56 inside new `_handle_get` (9261–10286 = 1,026 lines), 986 outside; 38 hunks, largest a 576-line module-level renderer hunk at old line 7962 |
| E6 | `land.sh` cherry-pick abort | **REPRODUCES** | lines 53–59: `cherry-pick --empty=drop` → on failure `cherry-pick --abort` → `die "cherry-pick failed (conflict?) for $sha — nothing pushed"` |
| E7 | `c77ddad` conflict | **REPRODUCES** | `git log -1 c77ddad` subject: *"… S3 server.py conflict vs Rare Slice 3 resolved: rare chip kept + detail badge rail"* (#147) |
| E8 | 15-card single-root closure | **NOT REPRODUCIBLE NOW** (named discrepancy) | This is the 16:58 owner-steer point-in-time snapshot (1 running, 15 todo, all rooted at `t_a979eda4`, 1/10 slots). Current `kanban.db`: 5 running / 20 todo. The brief itself supersedes it with the 17:20:12 snapshot (5 running / 22 todo; root incidence `t_e78212d8`=10, `t_b57d1279`=8). No live reproduction claimed; the hotspot case rests on the 17:20 numbers + E4/E6/E7. |
| E9 | 54 test files / 848 test functions | **REPRODUCES** | `git ls-tree -r --name-only origin/main toolkit/tests/ \| grep -cE 'test_.*\.py$'` → 54; `git grep -c "def test_"` sum → 848 |
| E10 | `openapi.yaml` 3,132/115,873 B; `data/openapi.json` 5,232/162,808 B; `density-budget.json` 150 lines; `generate_openapi_json.py` present | **REPRODUCES** | `wc -lc` on each; generator at `toolkit/scripts/generate_openapi_json.py`; `pyproject.toml` `dependencies = []` (stdlib-only) and `packages.find include = ["notthott*", "validation*"]` verified |
| E11 | No byte-identical HTML snapshot tests | **REPRODUCES** | `git grep -niE "snapshot\|golden\|byte.?identical" origin/main -- toolkit/tests` returns only density-receipt JSON, world synthetic fixtures, and "snapshot lag" wording — no golden HTML test |
| E12 | "39 dispatch arms (35 `if path` + 1 dict + 3 regex)" vs research "38 tests → 34 routes" | **COUNTING-CONVENTION DIFFERENCE (named)** | Line census of `_handle_get`: **37** `if path...` lines + **3** `re.fullmatch` regex arms + **1** `INDEX_PLURALS` dict lookup at 8895 (plus 2 INDEX_PLURALS *uses* at 8926/9249, not arms). All three sources agree on the load-bearing fact: ≈34–39 first-match route branches in one >1,000-line function, no registry. D3's order criterion must be derived from the file, not the prose number. |
| E13 | Orchestrator cold-acceptance defects in the research (17:2x EST) | **NAMED, not quoted as fact** | `mtgjson5/pipeline/stages/@525c3deb` has **13** `.py` (not "nine") — the nine named are a non-exhaustive subset; `data/v2/csv/@acf7a9d` has **187** files (not "188"). Neither count is used as evidence in any ruling below. |

### §4.6 / `[EJ]` verification against `COMPARABLE-SITES-RESEARCH.md` (timing gap closed)

The brief was written before the research landed and tagged structural claims `[EJ]` pending cross-domain verification; §2.4/§4.6 name what would confirm/falsify them. Checked now:

- **EJ-1 (per-surface/per-entity modules over a shared serving layer, not one dispatch function): CONFIRMED.** Research §4.1-1 — declarative resource/route registry in **4 unrelated domains** (PokeAPI DRF `DefaultRouter` 50 `router.register`, open5e-api DRF routers 33 registers, odota/core `api.ts:88–90` looping `spec.paths`, osrsbox-api Eve `DOMAIN`); §4.1-4 (one module/stage per entity, 5 domains); §5 P1; §6 P1 **Adopt**. Counter-examples (§4.1-1/§4.2: aowow one-file-per-endpoint, PokeAPI monolith model files, our if-chain) show it is a deliberate boundary choice.
- **EJ-2 (an in-process ordered registry, no framework adoption, suffices to remove cross-slice conflicts): PARTIALLY SUPPORTED, not falsified.** Declarative registries recur in 4 domains, but only odota/core's `spec.paths` loop is a hand-rolled in-process registry; research §2.4 Q2 (CI/contributing docs citing conflicts in a central server module) has **no comparable-repo answer** in the read files. The "removes cross-slice conflicts" half rests on OUR `land.sh` measurement (E6/E7, brief §1.3), not on cross-domain evidence. Honest limit recorded; does not flip the pick.
- **EJ-3 (pages/routes separated from versioned-source → build → serving-store pipeline): CONFIRMED strongly.** §4.1-2 (6 domains offline build → one derived serving store → thin runtime), §4.1-3 (6 domains), §5 P2/P4, §6 P2 Adopt(shape)/Defer(physical merge), P4 "already largely true".
- **EJ-4 (framework router/blueprints dominant once a site has many route families — used by Option C): does NOT flip.** §6 R1 **Rejects** framework/template transplant for our stdlib single-process read-only site; §4.2 lists stack choices as fit-based accidents; §7.5-1 keeps the scope decision owner-only.
- **§4.6 triggers:** B→C **NOT triggered** — a framework swap cannot come in at or below B's 1–4 h / ~1,600-line move on the measured 9,899-line / 848-test / zero-runtime-dependency surface; research does not show "≥3 comparable domains ALL framework-routed and NONE hand-rolled" (odota/core uses a `spec.paths` loop); no owner scope requirement (auth/middleware/async) was added. B→A **NOT triggered** — the research lists our if-chain as a *counter-example* to the recurring registry pattern, and the queue wait's cause stands on §1. B scope change (D3 switch to self-registration) **NOT triggered** — no research evidence that a single-registry file becomes a contention point (odota's single `spec.ts`, 89,051 B, is not flagged); §6 P1 recommends a static route table.
- **Verdict: the recommended pick B SURVIVES the cross-domain check.** No `[EJ]` item was falsified; one (EJ-2) is only partially corroborated and is recorded as a limit.

### grill-me adversarial stress findings (card step 2; acceptance "adversarial stress findings recorded")

1. **What breaks:** first-match order across ~39 arms incl. 3 regex arms (E12); connection lifecycle (`conn`, `fts_conn`, `world_conn`, `oracle_conn` open/`finally` close) and JSON-vs-HTML 404/503 fallbacks must move verbatim into the context/dispatch loop; circular imports when moved renderers need `_html_page`/`_banner_html`/escaping (`render_common.py` only if a cycle forces it, D2/D4); `do_HEAD` shares `_handle_get`, and `_allow` (rate limiter) / `_send_json|html|bytes` stay on `SliceHandler` — handlers must receive the handler instance or a request context, not assume `self` (brief §2 B risk (d)); hidden module-level tables/constants used by moved functions. Mitigations already exist in C1–C7 and the S0–S3 stop conditions (§4.3).
2. **In-flight work lost: NONE under the ruled order.** Brief §4.2: Diff page (`776dfc9`, +1,042/−49, 5.66 h, 3 resolved `server.py` hunks → `7aa74c06`) and Parity Slice 1 (`t_e78212d8`) land + deploy first; verified `776dfc9` is NOT on origin/main yet (still `diff-page-t_a979eda4`), so the decomp card must wait for those landings. `t_21a3e301`'s migration rules (own worktree from current origin/main, fresh disk read before each patch, rebase + patch-id stability if `server.py` moved, never `checkout/reset/stash` shared files, never revert regions not authored) protect them. Current board: 5 running / 20 todo.
3. **Regression surface:** 848 test functions / 54 files (E9), 28 OpenAPI contract tests, 22 documented paths, 9 density routes, `impeccable detect` at 1440×900 and 390×844, the C1 control route set, and the `land.sh` → `deploy.sh <sha>` → `check-sha.sh` MATCH chain; ~1,600-line mechanical move; NO existing golden HTML test (E11) → S0 must capture the C1 sha256 manifest first.
4. **`land.sh` conflicts:** abort on first conflict (E6); `c77ddad` #147 (E7); `776dfc96` dry-run abort vs `90ec2f0` (23 commits later), 5 conflict hunks / 3 in `server.py`, hand-resolved to `7aa74c06` (brief §1.3, comments #2551/#2552). After B: conflicts bounded to the surface module a slice actually edits plus a 1-line `routes.py` append; the 1,031-line `_handle_get` conflict class disappears. **Honest caveat retained:** `records_surface.py` is still shared by Parity Slices 2/3 (D7 keeps them serial); the 4.5 h wait class goes away for zones, exact wall-clock saved remains an estimate.
5. **Is the control-route byte-identity criterion actually checkable? YES, but with one real defect found (this round's sharpest finding).** `_coverage_report` (`server.py:2573–2601`) calls `retrieved_at=_now()` (`_now` at :133–134 = `datetime.now(timezone.utc).isoformat(timespec="seconds")`); `coverage._prov_line` (`coverage.py:339`) renders it as `retrieved <code>…</code>` into `/coverage` HTML (`server.py:8745`), and the report is returned as `{"retrieved_at": …}` in `/api/v1/coverage` JSON (`server.py:9148`). Both routes are in §3.2's control set. **LIVE VERIFIED:** two `/coverage` fetches 2 s apart returned `2026-12-23T22:28:47+00:00` and `2026-12-23T22:28:49+00:00`; `/api/v1/coverage` returned `2026-12-23T22:28:49+00:00`. Consequence: a sha256-over-full-body C1 comparison of these two routes FAILS for a wall-clock reason unrelated to the refactor unless (i) the clock is frozen/injected for BOTH baseline (S0) and comparison, or (ii) only the `retrieved_at` field is normalized to a fixed sentinel in BOTH before hashing, or (iii) both captures land in the same second (fragile — rejected). `/models/coverage` uses a separate `_models_coverage_html` and is unaffected. This is NOT a "justified diff" waiver (D11 owner-only): it makes the criterion checkable. Carried into D5/D8 as a constraint with `cosign: amy — PENDING`.

### Rulings — D1–D8 (each: named decision, ruling, one-line consequence, evidence)

- **D1 — Adopt Option B as the decomposition design.** **RULING: ADOPT default B** (route registry + per-surface handler modules, behavior-preserving; not A status quo, not C framework split) — a design pick inside the already owner-authorized work stream, **NOT a scope approval**; label collision noted above. **Consequence:** `t_21a3e301` implements B behind C1–C7; supersession of the three hotspot rules only after land + deploy + QA GREEN (§17 timing intact). **Evidence:** E1–E7, E12; §4.6 triggers not fired; research §6 P1 Adopt / R1 Reject / §4.1-1 4-domain recurrence.
- **D2 — Module naming/layout and shared-helper module.** **RULING: ADOPT default** — flat `toolkit/notthott/*_surface.py` modules (`api_`, `zones_`, `static_`, `records_`, `index_`, `reputation_`, `search_`, `ask_`, `coverage_`, `misc_`), registry `routes.py`, `render_common.py` ONLY if an import cycle forces it. **Consequence:** ~10 new modules, no new package, no packaging/runtime change; names match the `*_surface.py` convention already used in the parity/zone briefs. **Evidence:** `pyproject.toml` `packages.find include = ["notthott*", "validation*"]` picks up flat modules and `dependencies = []` (E10); research §6 P1's alternative `handlers/` layout is `[J]` judgment and §7.4 says no implementation of any pattern — flat wins on zero packaging change + name continuity with the queued cards.
- **D3 — Registry mechanism.** **RULING: ADOPT default** — explicit ordered `ROUTES` list in `routes.py` (matcher → handler context), exact current first-match order, one import + one entry per new surface, no auto-discovery. **Constraint attached:** order and arm enumeration must be derived from the actual `_handle_get` (E12's counting-convention difference) and proven by C6's "registry contains every current arm" structural test. **Consequence:** order is reviewable/diffable; adding a surface = +1 `routes.py` line, zero `_handle_get` lines. **Evidence:** §4.1-1 declarative registry (4 domains), §6 P1 "static route table", §4.6's self-registration switch NOT triggered.
- **D4 — Renderer co-location scope.** **RULING: ADOPT default** — co-locate only `_detail_html` (351) + `_item_field_display`/`_item_set_memberships`/`_oracle_drawer_rows` and the `/zones/` render block (143) + `_zone_record`/`_zone_candidates`; leave the other ~4,900 lines of existing renderers in `server.py`; all NEW surface renderers live in their surface module from day one. **Consequence:** ~1,600 lines moved, `_handle_get` ≤ 120, no big-bang 140-function/6,549-line move; new surfaces never touch `server.py`. **Evidence:** E4/E5 (986/1,042 = 94.6% of the Diff-page addition was renderers OUTSIDE `_handle_get` — the load-bearing finding); research §6 P2 Adopt(shape)/Defer(physical merge) supports the narrow boundary; the deferral boundary is scope (owner-only D10).
- **D5 — Control route set + baseline storage.** **RULING: ADOPT default** (the §3.2 route list; commit a **sha256 manifest only**, no raw HTML bodies; baseline computed on the pre-refactor base with the pinned served DBs at build `1.60.1.71619`; `/diff` + `/data-releases` included only if landed on the base, else added at QA) **WITH the evidence-backed C1-checkability constraint from grill-me finding 5**: the verify script must freeze `_now()` or normalize ONLY the `retrieved_at` field in BOTH baseline and comparison before hashing, and its C1 line must name which hashes were normalized; never exclude a failing route (§4.5), never accept a "justified diff" (D11 owner-only). **Consequence:** preserves the third-party/world-text boundary; C1 becomes actually checkable; since no golden HTML test exists (E11), S0 must capture the manifest first. **Evidence:** E10/E11, live `retrieved_at` measurements, brief §3.2. **Cosign: amy — PENDING** for the criterion-measurement change (§17 rule 2; amy's `t_e145d499` verifier on the exact sha is the co-sign point).
- **D6 — Are `density_budget.py` / `density-budget.json` / `test_ask_dungeon.py` editable in the decomp diff?** **RULING: ADOPT default — NO**, zero diff to those three in the decomp PR; the pending Diff-page density re-baseline (`t_cb5f6920`→`t_314d7d57`→`t_800cc212`) is a separate dated ruling already routed through amy's co-sign. **Consequence:** NO gate/threshold/criterion change at all in decomp; the budget must pass as it stands at the decomp base; self-grading exclusion clean. **Evidence:** decomp changes no copy/words; C2 requires zero diff; `density-budget.json` verified 150 lines / 4,589 B (E10).
- **D7 — Scheduling after decomp lands.** **RULING: ADOPT default** — start Parity Slice 2 (`t_30baf732`, records surface) and Zone Z2 (`t_0dd69969`, zones surface) **in parallel**; keep Parity Slice 3 (`t_2d5af55c`) after Slice 2 (same item/spell detail renderer in `records_surface.py`); new land lanes per PR. **Consequence:** ≥2 independent implementation lanes; the 10-card single-file chain and the 4.5 h wait class go away for zones while the honest residual `records_surface.py` contention stays out of the critical path. **Evidence:** separate files after B (D2/D4), Slices 2+3 both edit `_detail_html`, brief §4.4; card-text updates to un-started cards remain the orchestrator's (§5.2), not this entry.
- **D8 — Verify script location/shape.** **RULING: ADOPT default** — `scripts/verify_server_decomposition.sh` printing `PASS|FAIL <criterion> <measured value> <threshold>` for C1–C8 (as `t_21a3e301` names it), run on the deploy host with private DBs for C1/C2 and in the repo for C5/C6; MUST implement the D5 clock-determinism constraint and its C1 line must name the normalized hashes (audit trail). **Consequence:** amy's re-run deterministic; `git diff --name-only origin/main <sha>` stays within C6's named file set (the script is named there); any FAIL is a REFUSE-in-advance. **Evidence:** matches `t_21a3e301`'s required script; `check-sha.sh` lives in `/home/ian/notthott-serve/` while `land.sh` in `scripts/`; amy's verifier runs it on the exact sha. **Cosign: amy — PENDING** for the C1 measurement change (§17 rule 2).

### Owner-only decisions WITHHELD (named for escalation)

- **D9 — Record the dated supersession entries (§5.2/§5.3) after QA GREEN: OWNER-ONLY** (scope / rule change). §17 does not delegate rules supersession; `dc26e29` only *pre-authorizes* supersession after the QA GREEN trigger — the trigger record (PLAN §17 dated entry + DECISIONS-LOG entry) is the owner's; §5.3 stays a draft. Escalation: owner dates/signs after `check-sha.sh` MATCH + QA GREEN.
- **D10 — Any scope expansion (remaining ~4,900 renderer lines, framework Option C, runtime dependencies): OWNER-ONLY** (scope). WITHHOLD; default **NO** stands (out of scope for this work stream; re-open via a new brief only if measured residual conflicts remain after QA). No rules-version bump, no risk acceptance.
- **D11 — Accepting any non-byte-identical control route (a "justified diff" waiver): OWNER-ONLY** (risk acceptance, `OWNER-RISK-*.md` class). WITHHOLD; a C1 mismatch is a REFUSE-in-advance, never silently waived. The D5 clock-normalization constraint is explicitly NOT such a waiver.

**One precise numbered owner question (SCOPE; the work stream is already owner-ruled, so this is a confirmation, not a request for a fresh approval):**
> **Q1.** Confirm that PLAN §17's `dc26e29` entry ("Option A: server.py decomposition approved as a scoped work stream") already constitutes the owner's scope approval for this decomposition, so dwight's D1 (brief **Option B**) is a delegated design pick within it and needs no new scope ruling — **RECOMMENDED PICK: YES / confirm**; consequence: `t_21a3e301` proceeds on dwight's rulings and the §0 label collision is settled as documented. If NO, the owner names the design it authorizes and dwight's D1 stands only as a design recommendation.

- **Cosign:** amy — PENDING on D5 and D8 (criterion-measurement change under §17 rule 2); amy's binding verifier card `t_e145d499` on the exact sha is the co-sign point. D1–D4, D6, D7 are brief open decisions / product-design rulings with no binding-criterion change → no co-sign needed.
- **What it changes:** `DECISIONS-LOG.md` only (append-only; every prior entry retained). No code edits, no `PLAN.md` §17 edit, no briefs/FEATURES/ORACLE/GOAL edits, no historical QA report edits, no cards created, no push, no DB/bulk-export/Blizzard data.
- **Overturn status:** decided by dwight under §17; the owner may overturn any entry and may revoke the delegation at any time.
- **Verdict line:** **RULED** — 8 delegated decisions (D1–D8) ADOPT the brief's defaults with one evidence-backed C1-checkability constraint (amy co-sign pending); 3 owner-only decisions (D9–D11) WITHHELD and named for escalation; pick **B** survives the `[EJ]`/§4.6 cross-domain check; self-grading exclusion classified first and does not apply.

## 2026-12-23 — Option A: §17 standing amendment for self-grading-exclusion re-baselines (amy decides, dwight verifies)

- **Decider:** owner (chat, 2026-12-23 EST)
- **Decision:** Option A — standing amendment to `PLAN.md` §17 for cases where §17:448's self-grading exclusion applies: **amy decides** the gate/threshold/criterion/density re-baseline on measured evidence (measured value + cause + QA report + date), **dwight QA-verifies/co-signs** before it takes effect, and the **owner-override is retained**. Inverts the two-party check from the original §17 delegation (dwight decides, amy co-signs) while preserving decider ≠ checker. This entry is authority only and **does not rule values** (the exact `142→143` threshold and the five `density-budget.json` row values are decided by amy's decision card under this amendment).
- **Evidence:**
  - Escalation chain: `t_cb5f6920` (Diff-page density re-baseline) → `t_314d7d57` (CO-SIGN REFUSE under §17:448 self-grading exclusion because `QA-UX-ROUND-36` `t_647c352c` is dwight's open QA round whose GREEN requires the density gate to pass) → `t_800cc212` (blocked for owner escalation). `t_314d7d57`'s CO-SIGN REFUSE stays on the record as evidence; this amendment grants a new authority and does NOT override that refusal.
  - Precedent: `c77ddad` (#147).
  - Measured `143 > 142` on `7aa74c06` (`diff-page-rebased-t_b57d1279`), caused by the +13/+14 feature-word count on the Diff page.
  - QA report lineage: `t_a6cafe96` / `QA-UX-ROUND-35` (`90ec2f0`, #168).
- **What it changes:** Appends the dated §17 standing amendment in `PLAN.md` (before `## 18`). Supersedes **only** the `"such cases go to the owner"` clause of `PLAN.md:448` (`"3. **Self-grading exclusion:** dwight may not decide a change to a gate that one of his own open QA verdicts depends on; such cases go to the owner."`) for this delegated class (gate/threshold/criterion/density re-baselines where dwight's own open QA verdict depends on that gate). **Bounds:** no rules-version bumps, risk acceptances (`OWNER-RISK-*.md`), scope, legal/ToS changes, escalation after two refused cycles on one card, or overrides of amy's BLESS/REFUSE on implementation cards become delegated; role discipline is unchanged; no prior §17 ruling is otherwise changed. Does not rule values (`142→143` and the five `density-budget.json` rows are decided by amy's decision card under this amendment).
- **Overturn status:** owner may overturn.
