# Ask-Engine Eval — supersession decision for run-05 rows 6 and 33 (2026-12-26)

**Context:** Under Dwight's binding D1 ruling on `t_80ce386d` (2026-12-26) and
GitHub issue #265, exact duplicate zone-name `area` Ask queries resolve to the
sole candidate with `questCounts > 0` while disclosing the chosen zone and
excluded zero-quest duplicate(s) in `body` / `view.note`. Zero-quest and
multi-quest duplicates remain `ambiguous`.

Two pre-existing rows in `toolkit/validation/ask-eval-05.csv` previously pinned
the pre-D1 `ambiguous` behavior for single-quest-bearing exact duplicates:

1. **Line 6 (`What quests are in Westfall at level 15?`):**
   - Before: `ambiguous` (`area_zone_ambiguous`, candidates `40;206`).
   - After: `answered` (zone `40`, 13 quests in level band `13..17`,
     `38;13;102;151;9;117;153;103;136;138;139;140;14`, gaps
     `giver_not_recorded;side_not_recorded`). Zone `206` has 0 quests and is
     disclosed as excluded in `body` / `view.note`.

2. **Line 33 (`which quests start in Elwynn Forest`):**
   - Before: `ambiguous` (`area_zone_ambiguous`, candidates `12;16510`).
   - After: `answered` (zone `12`, 36 quests, gaps
     `objective_text_missing;giver_not_recorded;side_not_recorded`). Zone
     `16510` has 0 quests and is disclosed as excluded in `body` / `view.note`.

Every other pre-existing row across the 11 `ask-eval-*.csv` files is
byte-identical. Seven add-only rows were appended to `ask-eval-05.csv`
(positive controls + explicit zone-ID controls for Elwynn Forest / Westfall /
Stormwind City, and negative controls for Zul'Gurub and Crystal Lake), bringing
the total eval count from 302 to 309.

**Precedent:** `ASK-EVAL-RUN-04-SUPERSESSION.md` and
`ASK-EVAL-RUN-05-SUPERSESSION.md`.
