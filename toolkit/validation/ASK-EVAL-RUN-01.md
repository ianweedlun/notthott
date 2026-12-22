# Ask-Engine Eval Run 01

**Date:** 2026-12-22  
**Export:** `/tmp/reexport-spell87/wowf-1.60.1.71542.sqlite` (`wowf` 1.60.1.71542, enUS)  
**Template:** `toolkit/validation/ask-eval-template.csv`  
**Runner:** `toolkit/validation/run_ask_eval.py`  
**Result:** **16/16 status checks passed; 0 failed**

## Coverage

| Area | Cases | Notes |
|---|---:|---|
| Item fact by ID | 2 | item 39 ilvl; item 44 quality/required level |
| Item fact by name | 1 | Worn Shortsword resolves to item 25 |
| Item comparison | 2 | 39/44 answered; 17/25 partial for missing sparse fields |
| Spell fact by ID | 3 | spell 56 "do"; spell 67 "about"; spell 143 name |
| Spell missing text | 2 | spell 3 partial when all selected text is empty |
| Explicit not-found | 2 | item 999999; spell 999999 |
| Comparison not-found | 1 | 25/999999 does not silently compare one side |

## Findings

1. **`quality_id` is raw, not a label.** Items 39 and 44 both report `quality_id: 0`. That is the source value, but it is not user-friendly. Decide whether the ask engine should map quality IDs or explicitly label them “raw quality ID.” Do not let `0` look like a quality name.
2. **Empty text semantics are explicit in `schema.py`.** `NULL` is missing; `""` is an explicit no-text value, not a gap. The ask engine now reports `partial` only when all selected spell text fields are empty, and still answers when any text field is present. Spell 67 has an empty description but subtext/aura/name, so it answers; spell 3 has no selected text, so it is partial.
3. **Missing sparse data is explicit.** Compare 17/25 returns `partial` with `name`, `item_level`, `quality_id`, and `required_level` missing. Good.
4. **Name resolution works on the real export**, including an apostrophe name (`Recruit's Pants`), but ambiguity handling is only fixture-tested so far.

## Next

- Expand the template from 16 to a real 50–100 query set, including ambiguous names, typos/corrections, and follow-ups.
- Add follow-up/correction session state; the current CLI is stateless.
- Build a search baseline and compare known-item vs ambiguous behavior.
- Decide custom-vs-reuse after measurement; no LLM/freeform generation.