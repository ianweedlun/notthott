# Beta means feature complete — stage names are a quality bar, not a mood

**Date:** 2026-12-17
**Ruling by:** the owner (Ian), in conversation this date:
*"I want a polished and feature complete product presented to me before
calling it a beta. To me beta means feature complete but still discovering
bugs. Alpha is when features are still unfinished."*
**Status:** recorded owner decision.

## R1 — Stage definitions

- **Alpha:** features are still unfinished. Missing in-scope capabilities
  (whole features, whole page types, whole sections) are expected; the test
  goal is discovering what is missing and what does not work yet.
- **Beta:** feature complete. Every in-scope capability is shipped; what the
  test goal changes to is *discovering bugs* — defects in behaviour,
  correctness and polish, not gaps in the feature set.

"Polished" is part of the bar: a beta presentation is not a scaffolding tour.

## R2 — The label gate

Nothing is presented to the owner labelled beta unless:

1. the beta's in-scope feature set is complete — each item shipped or
   explicitly accepted as out of scope in the release card's scope section;
   the owner named the **ask feature** (the `/ask/` and `/chat` surfaces,
   the hassil engine per the ask-engine & vendoring ruling) as in-scope for
   the beta this date;
2. a QA coverage sweep has passed at the exact candidate head (the pre-ship
   sweep gate in the crew runbook: like-for-like comparison against the
   reference site for every in-scope entity type, ranked gaps, comparative
   verdicts with side-by-side evidence); and
3. the owner's pass/fail test — the ship card cannot complete on gates
   alone.

An unfinished build is presented as an alpha, named as an alpha, and version
labelled as an alpha. Calling it a beta to make it sound further along is a
contract violation, not a naming preference.

## R3 — Retroactive application

Build `1.0.0-beta.1` (deployed 2026-12-17 to the beta URL) was an alpha by
this definition: in-scope features were still missing (zone pages and zone
search, model viewers, the omnibar, Wowhead-style relation tables). Its beta
label is superseded; owner-facing copy and the next owner-facing milestone
follow R1–R2. The defects the owner filed on it are tracked as the alpha
feedback set that, once landed and swept, produces a true beta.

## What this does not change

- The receipts contract and the owner's gates: a beta is still gated,
  receipted and reproducible like any other build.
- The ship card's control structure (one release card, one release PR, one
  deploy, one human test, no auto-merge) — this ruling raises the bar it
  must clear, it does not bypass it.
- Accepted limitations (for example, data we structurally cannot have such
  as drop rates or user comments) remain legitimate beta scope when the
  release card's scope section names them out of scope. Missing *known and
  buildable* features is not an accepted limitation.
