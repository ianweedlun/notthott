# The item gate: a committed fixture baseline and a real-model gate

**Date:** 2026-12-15
**Status:** implemented — PR #557's contract job green; the real gate green on
the full real render
**Supersedes:** the mixed `site/golden` slice left by t_11d9a75a (65b0cf2cbd)

## Problem

CI has no real read model: `wow-sync/` is host-local and
`wow-sync/databases/recipes/wow-forever-db/wow_read.db` is untracked. The
contract job therefore builds the item pages from the fixture model
(`testing/fixtures/item-slice/make_kb.py`, build 1.60.1.71139) and compares
them with `site/golden`, which held real-model pages from 1.60.1.71346. A
fresh "Filler Item 100" against the committed "Deprecated Dwarven Squire's
Pants" is a build mismatch, not a comments defect — any PR touching item
goldens would have hit it.

The committed slice was not a coherent real baseline either. At 65b0cf2cbd
the 76 pages split 53 real (1.60.1.71346), 23 fixture (1.60.1.71139) and 23
with neither build stamp: a patchwork of two builds, so it could not serve
as the real pinning.

## Decision

Split the two jobs explicitly, keeping the real-page pinning on the model:

- **CI (contract job):** the plain gate builds the fixture model and compares
  byte-for-byte against `site/golden`, which is now the committed fixture
  baseline (76 pages; `model.json` pins build 1.60.1.71139, the fixture
  builder sha256 and the counts). `testing/golden_split_check.py` re-builds
  the fixture and fails if the baseline drifts, stops being stamped fixture,
  or if the real gate ever accepts the fixture model.
- **Real model:** `testing/real_model_gate.py --model wow_read.db --dist <render>`
  runs the item/page supplied-tree gates and the precedence tier rule (via
  `NOTTHOTT_PRECEDENCE_GOLDEN`) on the full real render. There is no committed
  real golden: the full corpus is ~590 MB and not committable, and a 76-page
  sample was the patchwork above. The model, not a sample, is the pinning.

Why not commit the 20 MB read model (option 1): it is derived and host-local,
and would make CI depend on a binary blob; the real gate runs where the model
already lives (host/deploy), so nothing is lost by not shipping it. A real
slice was probed (904 items / 985 quests) but is not byte-coherent with the
full render: it carries no client icons
(build 1.60.1.71427) and its closure misses 13 quests' required items
(5692–5695, 5737), which render as named absences. Shipping a real slice
would mean fixing both and committing a second golden tree; the full
model-driven gate covers all 24,511 items and needs no second tree. Why not
regenerate the goldens from the fixture and stop there (option 3): that would
leave CI green with no real pinning at all. The real gate above is what keeps
the real build honest, so the fixture baseline is a CI convenience, not the
real-page record.

## Evidence (2026-12-15)

- `python3 testing/item_page_gate.py` — OK: fixture build 1.60.1.71139 vs
  the committed baseline.
- `python3 testing/item_page_gate.py --self-test` — all 22 planted defects
  died by name.
- `python3 testing/golden_split_check.py` — baseline is the stamped fixture
  build; the real gate refuses the fixture model.
- `python3 testing/precedence_gate.py` and `--self-test` — OK; 10 planted
  lies died by name.
- `python3 testing/real_model_gate.py --model
  wow-sync/databases/recipes/wow-forever-db/wow_read.db --dist site/dist` —
  OK on the full real render: 24,511 named items, 6,167 quests, build
  1.60.1.71346 (built 2026-12-14T15:30:03Z), including the precedence tier
  rule on the real tree (~82s).

## How to run

CI (already wired):

```
python3 testing/item_page_gate.py
python3 testing/item_page_gate.py --self-test
python3 testing/golden_split_check.py
python3 testing/precedence_gate.py
```

Local/deploy real:

```
python3 testing/real_model_gate.py \
  --model wow-sync/databases/recipes/wow-forever-db/wow_read.db \
  --dist site/dist
```

Render first with `--render --out <dir> --professions-map <SkillLine.csv>` if
the dist is not current. Refresh the fixture baseline after changing the
fixture builder:

```
python3 testing/make_fixture_golden.py
python3 testing/make_fixture_golden.py --check
```