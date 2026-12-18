# A cold build no longer claims the client records no model

Adversarial QA (`t_25fe3cee`, defect card `t_a1e7e4df`) found 34,699 pages
(19,385 item, 15,314 npc) printing "The client records no model for this
item/creature, so the page shows none." while 179 npc pages listed a World DB
"Display ids" row on the same page and 18,456 item pages stamped a client-tier
icon. The build had no `asset-renders.json` run report, so no resolver terminal
reason existed for any entity — `Reasons::get` turned that missing source into
`NoAppearance`, a claim about the client that the page's own data disproved.
Landing PR #679 could not fix it: its squash `f729271690` was already in the
pinned head `fb8011dc`; the defect is the cold-tree fallback, not the refusals.

### Fixed

- `renders::Reason::Unknown` is the verdict for "no report names a terminal
  reason for this entity". `Reasons::get` returns it instead of `NoAppearance`,
  and `Kind::absence` gives both kinds an honest refusal naming the missing
  baked render and report. "The client records no model" is now reachable only
  through an explicit `NoAppearance` verdict in the bake's own report.
- The 80 committed fixture goldens are regenerated from a fresh fixture build;
  `testing/item_page_gate.py`'s `RENDER_ABSENCE` and `testing/page_gate.py`'s
  `NPC_RENDER_ABSENCE` copies now name the cold sentence, so a wording drift
  still dies by name.

### Added

- `testing/page_gate.py` rule `render-absence-reason`: the absence sentence must
  be one of the four resolver terminal-reason sentences for its kind, and a
  page carrying a client-recorded display/appearance id ("Display ids" row,
  stamped appearance/display id, or client-tier icon fdid) must never say
  "the client records no model" — `render-absence-client-lie` refuses by name.
  Runs in fixture, `--self-test`, and supplied-tree (`--model/--dist`) modes
  over both kinds.
- Self-test plants for both refusal classes (`texture-refusal`,
  `missing-bytes`) and both kinds as positive controls that must stay green,
  plus the shipped lie and a guessed sentence as defects that die by name.
- `cargo test` case: a build with no report never prints the
  client-has-no-model sentence, for either kind.
