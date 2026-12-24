# Ask-Engine Eval Run 04 — spell compare + item ranks (ask scope v2)

**Date:** 2026-12-22
**Export:** `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (wowf 1.60.1.71542, enUS)
**New template:** `toolkit/validation/ask-eval-04.csv` (14 rows, written before the implementation; red run was **0/14, exit 1**)
**Runner:** `toolkit/validation/run_ask_eval.py` (rank top-row value fallback in `_actual_fields`; search probe now covers `compare.spells`; `spell_compare_not_supported` removed from deferred reasons)
**Reports:** `toolkit/validation/ask-eval-report-04.json`, `toolkit/validation/ask-eval-report-03-rerun04.json`, `toolkit/validation/ask-eval-report-02-rerun04.json`
**Result:** **14/14 passed on the new set, exit 0.** `ask-eval-03.csv` reruns **9/9, exit 0**. `ask-eval-02.csv` reruns **92/93** — the single failure is the superseded deferral row, stated plainly below.

## The superseded run-02 row (read this before the counts)

`ask-eval-02.csv` is **byte-identical to HEAD** (`git diff` on it is empty). No existing expectation was edited, appended over, or loosened.

One row in it expects the old behaviour this card replaces: *“Compare spell 56 and spell 67.” → `clarify` / `spell_compare_not_supported`*. Spell compare is now implemented, so that row answers (`answered` / `compare.spells`) and **fails its untouched expectation: 92/93** (before this card: 93/93 on the same file). The row's note (“Spell compare is out of scope”) is exactly what this card scopes in, and `docs/evidence/ASK-ENGINE-SPIKE-SPEC.md` now tables `compare.spells` instead of deferring it. Updating that one expectation is a deliberate supersession decision for the orchestrator — it was not made silently here. Every other run-02 row passes byte-identical, including the mixed-type clarification row immediately above it.

## The new rows

| # | Query | Status | Pinned result |
|---|---|---:|---|
| 1 | Compare spell 56 and spell 67. | answered | Stun vs Vindication; both populated |
| 2 | Compare spell 133 and spell 143. | answered | Fireball Rank 1 vs Rank 2 records |
| 3 | Compare spell 3 and spell 56. | partial | Spell 3 text is `""` everywhere: recorded per side, never presented as content |
| 4 | Compare spell 999999 and spell 56. | not_found | `compare_entity_not_resolved`; never one-sided |
| 5 | Compare spell Fireball and spell 56. | ambiguous | Candidates shown; no rank record guessed (candidate ids unpinned — dozens of Fireball records) |
| 6 | Compare spell Teleport: Thunder Bluff and spell Cobrahn Serpent Form. | answered | Unique-name spell compare |
| 7 | Compare item 39 and spell 56. | clarify | `mixed_entity_types_not_supported` (unchanged) |
| 8 | Highest item level weapons. | answered | 2189;18582;18583;18584;20146 (ilvl 100 tie broken by ID) |
| 9 | Best plate chest for level 40. | answered | 19822;19825;15413;12895;12106, top ilvl 65 |
| 10 | Highest item level items. | answered | 2189;13727;13728;13729;13730 |
| 11 | Best plate ring for level 40. | not_found | `rank_no_matches` — explicit no-data |
| 12 | Highest DPS weapons. | clarify | `rank_metric_not_available` |
| 13 | Best spell for level 40. | clarify | `rank_spells_not_supported` |
| 14 | Highest item level swords. | clarify | `rank_filter_not_supported` |

## What changed

- **`toolkit/notthott/ask.py`**
  - `_compare_entities` generalises the old `_compare_items`: shared resolver, `differing_fields`, `missing_by_side`, `empty_text_by_side` (plus top-level `empty_text` union) now recorded on **both** compares. Item compare keeps its exact previous status rule (partial iff a field is missing on either side); spell compare is additionally partial when a side has no content text, mirroring `spell.fact`. Both-sides-spell-cued → `compare.spells`; exactly one cue → the existing mixed clarification; uncued pairs keep the item default. The follow-up “the other one” now honours the session entity's kind.
  - New `rank.items` intent: deterministic SQL `ORDER BY ItemLevel DESC, ID ASC LIMIT 6` (cap 5 shown), `ItemLevel IS NOT NULL`, DEPRECATED-named records excluded. Bounded vocabulary: weapon/armor class, cloth/leather/mail/plate proficiency, one slot word, `level N` = `RequiredLevel <= N`. The response (`rank`) discloses metric (`item_level`, label “highest item level” — “best” is never a silent stat), filters as export enum values, cap, `total_matching` before the cap, and `tied_at_boundary`. Zero matches → `not_found/rank_no_matches`. DPS-class metrics, weapon-type words, and spell ranks clarify with named reasons. Rank answers never commit a session entity.
  - Dispatch guard: a superlative glued to a hyphenated name (“Top-Right Map Piece”) is not a rank query (pinned by unit test and the untouched run-02 row).
- **`toolkit/notthott/server.py`** (ask path only, 4 hunks) — `_ask_view` renders `compare.spells` through the compare view (now appending differing-fields and per-side-missing notes), adds `_ask_rank_view`, and projects `rank` (null off-intent).
- **`toolkit/openapi.yaml`** — `AskResult.rank` (nullable `AskRank`) plus `AskRank`/`AskRankFilters`/`AskRankRow` schemas.
- **`docs/evidence/ASK-ENGINE-SPIKE-SPEC.md`** — `compare.spells` and `rank.items` added to the intent table; the deferral paragraph replaced.
- **Tests** — 11 new `test_ask.py` cases and 2 new OpenAPI contract tests (`test_ask_contract_spell_compare`, `test_ask_contract_rank`).

## Metrics

| Metric | Run 04 (14 rows) | Run 03 rerun (9) | Run 02 rerun (93) |
|---|---|---|---|
| Passed | **14/14, exit 0** (before: 0/14) | **9/9, exit 0** | **92/93** (before: 93/93; sole failure = superseded deferral row above) |
| Parse failures / false answers / unreported gaps | 0 / 0 / 0 | 0 / 0 / 0 | 0 / 0 / 0 |
| Latency p50 / p95 / max (ms) | ≈0.13 / 9.1 / 12.5 | ≈78 / 163 / 163 | ≈0.13 / 53 / 190 |

Search baseline (the column the runner emits): on run 04, compare parts 5/5 found (both terms typed separately search finds each side; literal full-query search finds 0/5, unchanged semantics); the 9 direct-classified rows are the rank/clarify rows, which carry no single expected entity for the probe (0/9 found, top1 0/9) — search has no ranking-over-filters operation to compare against. On the 02 file the baseline is unchanged: direct 48/59 found, top1 39/59, ambiguous all-found 6/6, compare parts 11/14.

Full suite: **214 tests, OK** (`.venv` interpreter with test extras, so contract tests genuinely ran; note two sibling cards were editing `server.py` in the same tree during this run — one transient failure (`test_surface_is_exactly_the_implemented_paths`) was observed mid-race, passed standalone, and the final full run is green). At the previous card's count the suite was 168; the increase is mostly sibling cards' tests landing in the shared tree, plus 13 new tests here.

## Known limits (recorded, not hidden)

- Spell compare needs the `spell` cue on **both** sides (“compare spell 56 and 67” clarifies as mixed rather than guessing the uncued side). Uncued name pairs still default to items, as before.
- Rank vocabulary is deliberately bounded: no weapon-type words (one word spans several SubclassIDs in the data), no stat/DPS metrics (not columns the export holds for ranking), no spell ranks, one slot + one proficiency per query. Everything outside clarifies by name.
- Rank excludes only DEPRECATED-*named* records (the existing convention). Placeholder/TEST-named records the export holds (e.g. `[PH] …`, Tigole's Boomstick) remain rankable and appear in run-04 rows 8/10 — that is the data ranking itself, disclosed in the eval notes.
- `best` always means “highest item level” in a rank answer, and the answer says so (`metric_label`); there is no build/stat optimisation anywhere in the intent.

## Reproduction

```sh
python3 toolkit/validation/run_ask_eval.py \
  --db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
  --template toolkit/validation/ask-eval-04.csv \
  --out toolkit/validation/ask-eval-report-04.json    # 14/14, exit 0

python3 toolkit/validation/run_ask_eval.py \
  --db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
  --template toolkit/validation/ask-eval-03.csv \
  --out toolkit/validation/ask-eval-report-03-rerun04.json    # 9/9, exit 0

python3 toolkit/validation/run_ask_eval.py \
  --db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
  --template toolkit/validation/ask-eval-02.csv \
  --out toolkit/validation/ask-eval-report-02-rerun04.json    # 92/93: only the superseded deferral row fails
```
