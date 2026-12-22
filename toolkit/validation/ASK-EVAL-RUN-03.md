# Ask-Engine Eval Run 03 — miss recovery (round-03 GREEN-1)

**Date:** 2026-12-22
**Export:** `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (wowf 1.60.1.71542, enUS)
**New template:** `toolkit/validation/ask-eval-03.csv` (9 rows, written before the implementation; the red run was 2/9 — every failure was exactly `suggestions: expected [...], got []`)
**Runner:** `toolkit/validation/run_ask_eval.py` (gained an optional `expected_suggestion_ids` column, checked only when a template carries it)
**Reports:** `toolkit/validation/ask-eval-report-03.json`, `toolkit/validation/ask-eval-report-02-rerun03.json`
**Result:** **9/9 passed on the new set, exit 0.** On the extended set (93 + 9 = 102 rows) everything passes: the untouched `ask-eval-02.csv` reruns **93/93, exit 0**.

Row-count note, stated plainly: run 02b reported 90/90. Commit `7f37d39` later appended three rows to `ask-eval-02.csv` (bare-ID 19019, ambiguous Thunderfury, spell 87 about) without a new run report, so the file on disk now carries 93 rows. This card did not edit that file at all — `git diff` on it is empty — and all 93 rows (hence the original 90) still pass with their original expectations byte-identical. No expectation was loosened anywhere.

## The new rows

| # | Query | Status | Suggestions (`kind:id`) |
|---|---|---:|---|
| 1 | how do I get Sun Shades? | not_found | item:208424 |
| 2 | how do I get spell Fireball? | not_found | spell:133; spell:143; spell:145 |
| 3 | how do I get Thunderfury? | not_found | item:19019; item:289294 |
| 4 | how do I get Sun Shadez? | not_found | item:208424 |
| 5 | how do I get spell Firebal? | not_found | spell:133; spell:143; spell:145 |
| 6 | how do I get Tigole's Boomstik? | not_found | item:2189 |
| 7 | how do I get Zzyth's Renderpod? | not_found | *(none)* |
| 8 | how do I get item 999999? | not_found | *(none)* |
| 9 | how do I get Sun Shadez? (session on item 39) | not_found | item:208424, session stays 39 |

Coverage against the card: item (1), spell variant (2, 5), near-miss typo (4, 5, 6), unknown name (7), ID miss (8), session no-commit (9), and the GREEN-1 headline partial name (3).

## What changed

- **`toolkit/notthott/ask.py`** — `_base_response` now always carries `suggestions` (empty for every non-miss). `_item_answer`/`_spell_answer` attach suggestions only on `not_found`, via `_suggestions(conn, query, kind)`:
  - The entity tail is recovered for suggestion purposes only (bounded natural prefixes: "how do I/can/would I get/obtain/find…", "where…", then the existing `_name_fragment` rules). The resolver itself is unchanged, so "how do I get Sun Shades?" is still `not_found`, never silently answered.
  - Primary path is the existing bounded Levenshtein fallback (`_fuzzy_lookup`, banded, budget ≤ 2, parenthetical qualifiers stripped): a suggestion requires exactly one distinct name at the best distance. A best-distance tie between distinct names yields **no** suggestion.
  - When no full name is within budget, the existing substring resolver runs for partial names ("Thunderfury" is not within edit distance 2 of its full name, so full-name Levenshtein alone cannot serve the headline example) — again only when every hit carries one single distinct name.
  - The dispatched kind decides first (an explicit "spell" cue, otherwise the existing item default); the other kind is consulted only on a clean miss there. DEPRECATED-named superseded records are never suggested. Rows carry `id`+`name`+`kind` only, capped at 3 in ID order (row 2/5: the many "Fireball" rank records). A bare-ID miss and an unknown term return `[]`.
  - Suggestions never commit a session: the existing `commit=False` path for `not_found` is unchanged, pinned by row 9 and a unit test.
- **`toolkit/notthott/server.py`** (ask render path only) — `_ask_view` projects `suggestions` as `{kind, id, name}` rows (the same record-link key candidates use: `/items/{id}`, `/spells/{id}`), and the not-found body now says "Did you mean: … Suggestions only — not an answer." with a `suggestion · …` trace chip per row. There is no server-side HTML ask page; this JSON projection is what the ask card renders.
- **`toolkit/openapi.yaml`** — `AskResult.suggestions` (optional, `maxItems: 3`) plus a new `AskSuggestion` schema (`kind`, `id`, `name` required).
- **Tests** — 8 new `test_ask.py` cases (natural-phrasing item, spell variant, cap-at-3 with exact row keys, equidistant tie → none, unknown term → none, partial name never offering DEPRECATED, no-session-commit, answered → `[]`) and 1 new OpenAPI contract test (`test_ask_not_found_suggestions_are_linked_rows`, validates the payload against the updated schema) plus a no-suggestions assertion on the existing unknown-term contract test.

## Metrics

| Metric | Run 03 (9 rows) | Run 02 file rerun (93 rows) |
|---|---|---|
| Passed | **9/9, exit 0** | **93/93, exit 0** |
| Parse failures / false answers / unreported gaps | 0 / 0 / 0 | 0 / 0 / 0 |
| Latency p50 / p95 / max (ms) | ≈75 / 154 / 154 | ≈0.1 / 47 / 186 |

Every run-03 row pays the miss path (two name-index scans), hence the higher p50; answered rows on the 02 file are unchanged at sub-millisecond. The search baseline probe reports 0/9 "found" on run 03 because those rows are `not_found` with no expected entity id — the probe has nothing to look for; the suggestion ids above are the recovery. On the 02 file the baseline is unchanged: direct 48/59 found, top1 39/59, ambiguous all-found 6/6, compare parts 11/14.

Full suite: **168 tests, OK, 0 skipped** (`.venv` interpreter with the test extras, so the OpenAPI contract tests genuinely ran).

## Known limits (recorded, not hidden)

- Suggestion extraction knows a bounded list of acquisition prefixes ("how do I get", "where do I find", …). Other natural phrasings fall back to `_name_fragment`, inheriting its known ` of `-split limitation.
- Untyped queries follow the existing dispatch default (item): "how do I get Thunderfury?" suggests the item records although a spell named Thunderfury also exists; saying "spell" flips the dispatched kind. Suggestions are links, so the cost of the default is one tap back, not a wrong answer.
- Compare misses (`compare_entity_not_resolved`) return empty suggestions — this card covers single-entity fact misses only.
- A fragment that substring-matches several distinct names fails closed (no suggestion), even though a human might rank them.

## Reproduction

```sh
python3 toolkit/validation/run_ask_eval.py \
  --db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
  --template toolkit/validation/ask-eval-03.csv \
  --out toolkit/validation/ask-eval-report-03.json    # 9/9, exit 0

python3 toolkit/validation/run_ask_eval.py \
  --db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
  --template toolkit/validation/ask-eval-02.csv \
  --out toolkit/validation/ask-eval-report-02-rerun03.json   # 93/93, exit 0
```
