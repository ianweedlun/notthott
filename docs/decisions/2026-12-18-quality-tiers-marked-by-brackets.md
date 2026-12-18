# Quality tiers are marked by brackets; the night ink dims

**Status:** project rule. Source: recorded owner decision, 2026-12-18
(owner pick of option C from the §8 contrast mockups, after ruling that
the bracket syntax carries the item signal).

## The rule

An item mention on any page is marked as an item — and its tier signalled —
primarily by the in-game bracket syntax: `[Item Name]`, rendered as a
`class="item-link"` anchor whose text carries the tier's quality class.
Colour is the secondary signal, not the only one.

The §8 contrast criterion from the item-quality brief — "every tier colour
must hold ≥3:1 separation from the default ink" — is **retired**. It was
written as if colour alone had to carry the tier signal; with the bracket
doing that job, a tier colour that sits close to the ink in luminance is
the canonical in-game appearance, not a defect.

## What changes on the night shell

The night default ink dims from `#e8e8ee` to `#8a8f9e` — the smallest dim
at which canonical white (Common) clears 3:1 against the ink, so the
retired bar's letter still holds for the tier that triggered it. Dark
tiers (Rare, Epic, Poor) move closer to the dimmed ink in luminance; that
is accepted: hue plus brackets carry those tiers. The paper shell is
untouched by this ruling.

Tier hexes themselves stay canonical (the `quality.rs` 8-tier table) —
this ruling changes no tier colour.

## Implementation status

The ink dim is **in-flight, not shipped**. Until a PR lands it, the
rendered site keeps the current night ink `#e8e8ee`; the interim fallback
is the existing palette with the retired bar unenforced. The verify card
for the implementing PR must check the dim against this doc's value, not
treat the bar's retirement as licence to skip the dim.

## Boundary

This ruling does not weaken any gate mechanically: `page_gate` /
`design_gate` rules that asserted the ≥3:1 bar are amended to assert the
bracket-plus-tier-class contract instead, with their plants updated to
die by name. Retiring a criterion is not deleting the check that items
are bracketed, classed, and tier-coloured.
