# NPC detail pages show the creature's model

## Added

- `render_npc_page` now drops the shared `renders::figure(Kind::Npc, id,
  name)` block into the page, right under the intro paragraph, keyed on the
  page's own roster id: a warm bake renders
  `<figure class="render"><img src="/renders/npc/<id>.png" …>` centred in a
  page-local `.npc-render` wrapper; a cold one renders the component's named
  absence sentence. No placeholder image, no broken `<img>`, no client-side
  code, nothing that can log a console error.
- `testing/page_gate.py` gains the `npc-render` rule: every `/npc/<id>/` page
  carries exactly one model block, a figure's `src` is exactly
  `/renders/npc/<that id>.png` (the kind is half the key), and an absence is
  the component's own sentence verbatim — a paraphrased sentence is drift and
  dies by name. A planted page with the block removed proves the rule can
  fail.
- The same gate now renders the fixture model a second time against a
  one-id scratch render cache (`NOTTHOTT_RENDERS`), so the warm shape is
  tested, not assumed: the probe page must show the figure for that exact
  id with the page's own title in the `alt`, and every other NPC page must
  still state the absence. A wiring that passes the item kind or a constant
  id cannot pass this half.
- The four committed NPC page goldens carry the absence block: the fixture
  renders on a host with no render cache, so the cold tree stays
  byte-deterministic.

## Not changed

- No shared template, stylesheet or component was modified. `.render` /
  `.render-img` styling is the item card's shared change; the NPC page adds
  only its own wrapper (`text-align:center`, vertical margin). At a viewport
  narrower than the 320 px render the shared CSS still owns `max-width`.
- No merge: the branch is stacked on the parent's open PR (`#655`) because
  the card names `renders::figure`, which is not on `main` yet.
