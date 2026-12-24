# QA-UX-ROUND-43 — spell power_cost ask lane on 5d38b4cd (verify-by-content + live ask probes)

Date: 2026-12-23. Card `t_35e03e6c`, PR #186 (t_4255c935 land+deploy; BLESS t_323a7867 on
rebased sha 36863569, patch-id 6ab3ff61 unchanged). Scope under test: deterministic spell
`power_cost` derived at query time from client `SpellPower`+`PowerType` (no stored column).
Loaded `notthott`, `impeccable`. Raw artifacts in task workspace `t_35e03e6c`
(`probe_raw_43.json`).

## 1. Deploy-SHA gate (first action)

At open, printed verbatim (`/home/ian/notthott-serve/check-sha.sh 5d38b4cd71e829123dc65cfddb0ff0d9e700989451c052f16402f488c02c367f`):

```
deployed_sha   5d38b4cd71e829123dc65cfddb0ff0d9e700989451c052f16402f488c02c367f
target_sha     5d38b4cd71e829123dc65cfddb0ff0d9e700989451c052f16402f488c02c367f
manifest_code  5d38b4cd71e829123dc65cfddb0ff0d9e700989451c052f16402f488c02c367f
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

### Mid-run deploy drift (disclosed, not hidden; two hops, neither touches this scope)

At 21:32:18 EST, mid-round, `deploy.commit` moved to `2bfacc135a818673d91ce7338b3dc6d28e2eb9aa3dca4092133da388ba9c42ba`
(origin/main head, PR #187 "QA-36 RED-1: verify script for data release v2026.12.2 + annot
retrieved_at amber not-recorded state"). `git diff --name-only 5d38b4cd..2bfacc13` =
`scripts/verify_qa36_red1.sh`, `toolkit/notthott/diff_surface.py` (9 lines) — the /diff
surface, **outside this card's scope-under-test**; all six scope files
(schema.py, ask.py, server.py, test_ask.py, ask-eval-02.csv, verify_ask_spell_cost.sh)
are byte-identical between the two shas (diff = empty). Per sweep-07 precedent the gate was
re-run on the successor head — `check-sha.sh 2bfacc13…` → **verdict MATCH** (same site build
1.60.1.71619, key 2544a6cb) — and all four live ask probes were **re-executed on `2bfacc13`**
with identical results (§3). At close the head moved again to `7500b17` (origin/main, PR #191
"player-question-corpus"): `git diff --name-only 2bfacc13..7500b17` = 4 docs-only `.md`
files, no toolkit/server code; `check-sha.sh 7500b17…` → **MATCH**, and a live re-probe on
`7500b17` returns the identical `answered | Power cost 25 Mana | build 1.60.1.71619`. Every
finding below names the sha it was seen on. No deploy was performed by QA.

## 2. C1 — verify by content (origin/main), not branch topology

- `git show origin/main:toolkit/notthott/schema.py`: `_spell_power_cost` (line 229),
  `fields["power_cost"] = _spell_power_cost(conn, spell_id)` (line 303), provenance
  `prov("power_cost", "client:SpellPower")` (line 323). ✅
- `git log origin/main --oneline`: `5d38b4c feat(ask,schema): wire spell power_cost from
  client SpellPower+PowerType (QA-40 GAP-YELLOW) (#186)` is origin/main head at open. ✅
  (Subject carries `power_cost`; the literal string `ask-power-cost` does not appear —
  content verified, per the card's own "by content" rule.)

## 3. C2 — LIVE ask probes (public URL; re-confirmed on drifted head `2bfacc13`)

| Probe | Result | Verdict |
|---|---|---|
| (a) `GET /api/v1/ask?q=what is the mana cost of Frostbolt?` | `intent=spell.fact`, `status=ambiguous`, 59 candidates each carrying power costs; c0 = `#116 Frostbolt, Rank 1, 25 Mana` | ✅ |
| (b) `what is the mana cost of spell 116?` | `answered`, main `Power cost 25 Mana`, trace `field · power_cost ← client:SpellPower`; `/api/v1/spells/116` provenance `{layer: client, source: client:SpellPower, build: 1.60.1.71619, locale: enUS, exported_at: 2026-12-23T16:05:06Z, status: available}` | ✅ |
| (c) Agate #759 | `answered`, main `Power cost 530 Mana` | ✅ |
| (d) spell #56 (no SpellPower rows) | `partial`, main `Power cost not available`; `/api/v1/spells/56` field `power_cost: None`, provenance `status: not_available` — honest null, no fake completeness | ✅ |
| /ask HTML ambiguity page renders candidate costs | `25 Mana` ×8, `35 Mana` ×4, `50 Mana` ×2 in rendered markup | ✅ |
| `/spells/116` record page | renders `power_cost` + `25 Mana` | ✅ |
| Bare `spell 116` ask (control phrasing) | answers full spell fact; `power_cost` not in trace/main (see WHITE-2) | noted |

## 4. C3 — eval + verify script

- `ask-eval-02.csv` at `5d38b4cd` = 100 lines (header + 99 rows); at parent `a9d32c7f` =
  94 lines (93 rows). Set diff: exactly the 6 new spell-cost rows added (Frostbolt ambiguous,
  spell 116, Conjure Mana Agate, Polymorph: Sheep, spell 56 partial, Feral Charge (Bear)
  5 Rage); `comm -23` (rows removed/changed) = **empty** → the existing 93 rows are
  byte-identical. ✅
- `scripts/verify_ask_spell_cost.sh` on a detached worktree at `5d38b4cd`:
  `PASS C1 SpellPower=3528/3476_spells,PowerType=6,spell116='25 Mana'`; `PASS C2
  eval02=99/99,failed=0`; `PASS C3 frostbolt=spell.fact/ambiguous/c0=116,
  s116='Power cost 25 Mana', agate='Power cost 530 Mana', build=1.60.1.71619`. ✅
  (C4 unittest-discover stage on the same worktree: `Ran 911 tests in 527.392s`, exit 0.
  Script overall `VERIFY_EXIT=0`.)

## 5. C4a — density gate (budget file extracted from the deployed sha)

Budget: `git show 5d38b4cd:toolkit/density-budget.json`. Full gate
(`toolkit/scripts/density_budget.py --base https://notthott.weedlun.me --budget <deployed>`):
**exit 0, `breaches: []`, all 11 rows `ok`** — incl. both `/ask` budget rows (158/157 reading
words, within max). Touched-route measures (informational, Method M on full response body):

| Route | reading | dom |
|---|---|---|
| /ask?q=…mana cost of spell 116? | 158 | 188 |
| /ask?q=…mana cost of Conjure Mana Agate? | 161 | 191 |
| /ask?q=…mana cost of Frostbolt? (59 candidates) | 536 | 923 |
| /ask?q=…mana cost of spell 56? | 164 | 194 |
| /spells/116 | 436 | 555 |
| /spells/759 | 393 | 512 |
| /spells/56 | 298 | 396 |

All within the ≤800 reading cap; the heaviest touched page (Frostbolt ambiguity) is 536. ✅

## 6. C4b — impeccable detector (v4.13.20), live URL, both widths

Scanned: `/ask?q=…Frostbolt?` and `/spells/116` at 1440×900 + 390×844; controls
`/ask?q=…item level of Worn Shortsword?` (1440, **0 findings**), `/ask?q=…item level of
Taming Rod?` (ambiguous item, 1440), `/spells/759` (1440). 4 detector 429s early in the run
were rate-limit artifacts of my own probe loop, retried with backoff — not site findings.

| # | Finding (selector) | Where | Triage |
|---|---|---|---|
| Y1a | `line-length` warning on `div.a-body` | /ask ambiguous queries, 1440 | **YELLOW — pre-existing, not this PR.** Fires identically on the untouched ambiguous *item* query (Taming Rod control). The ambiguity answer is one sentence listing all candidates; with 59 Frostbolt variants it is a wall of text. Route to the ask-surface backlog, not PR #186. |
| Y1b | `nested-cards` warning on `div.cands` | /ask ambiguous queries, 1440 + 390 | **YELLOW — same dating as Y1a** (fires on the item-ambiguity control). Candidate card list nesting. |
| Y2 | `text-overflow` warning ×2 on `div.erow:nth-of-type(2/3) > span.tok` | /spells/116, both widths | **YELLOW — pre-existing markup, content-triggered.** Unresolved template tokens (`${$m2$*$<frostdamage>}`, `${$M2*$<frostdamage>}`) overflow their container in the effects table. PR #186 did not touch `erow` CSS or the effects table (diff = SPELL_FIELDS + ask rows only). Control `/spells/759` is clean — the finding is a function of long unresolved tokens, not the new field. Real player-visible on token-heavy spell pages; route to spell-page polish. |
| A1 | `flat-type-hierarchy` advisory on `body` | /spells/* | Matches the 2026-12-22 baseline (`/spells/87` straggler). Known. |
| A2 | `em-dash-overuse` advisory on `body` | /spells/116 | Content-driven (client description text), advisory-only. WHITE. |
| W1 | 390 `body-text-viewport-edge` class | all pages | Known baseline condition (footer padding ≤480px), not re-filed. |

## 7. Coverage gate (standing, four steps)

1. Deploy-SHA gate: MATCH at open (5d38b4cd), re-MATCH at drift (2bfacc13). ✅
2. `live_gap_probe.py --sample 3` (raw kept as `probe_raw_43.json`): matrix 10 kinds × 10
   surfaces = 100 cells → **66 OK / 32 N-A / 2 MISSING — identical to QA-GAP-SWEEP-07,
   0 cell flips**. The 2 MISSING are `item.media_model` / `npc.media_model`, the carried
   PARTIAL depth gap under MODEL-VIEWER-BRIEF (`t_413a6b35`) — cited, not re-filed. 0 GAP-RED.
3. Player-question parity pass on a surface this card did not touch: "what is zone 44 and
   what is in it?" → `answered`, "36 quests in Redridge Mountains" in one interaction. ✅
   "what level is Duskwood?" → honest `not_found` (routed `item.fact`); zone level ranges are
   carded Wait-for-data (FEATURES.md §4, t_419e7b04) — cited, not re-filed.
4. Detector baseline diff: §6 — no new site-wide findings beyond the baseline footer
   condition; the two Y-findings are content-triggered and control-dated.

## §Triage

_Placeholder for the orchestrator (append-only; do not edit §verdict above)._

---

**Verdict: GREEN.** 0 RED / 2 YELLOW / 2 WHITE / 0 GREEN against deployed
`5d38b4cd71e829123dc65cfddb0ff0d9e700989451c052f16402f488c02c367f` (check-sha MATCH at open;
two mid-run drift hops to `2bfacc13` and `7500b17` disclosed, both re-gated MATCH with
re-probes; scope files byte-identical across all three heads), build 1.60.1.71619
(key 2544a6cbf19971cf97258bcc87b3285c), oracle rules v1.3,
exported 2026-12-23T16:05:06Z. ~40 checks: gate ×5, 11 live ask/API probes (+5 re-probes on
drifted heads), 2 HTML render greps, eval CSV byte-diff, verify script exit 0 (C1–C4, 911
tests), density gate (11 rows + 7 touched-route measures), 7 detector runs (2 widths + 3
controls), gap probe (100 cells), 2 parity questions.
