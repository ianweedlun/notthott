# Item pages: the model render leads the card

## Added

- `render_item_page` now calls `renders::figure(Kind::Item, id, name)`, so an
  item page leads its card with the entity's baked render — the model before
  the icon, the name and the fact rows, which is the Wowhead shape the brief
  asked for. Weapons need no second path: a weapon is an item with no route
  of its own, so the one call covers every weapon page.
- `testing/item_page_gate.py`, rule `model-render`, four assertions per item
  page: exactly one model state (never zero, never two, never a hand-placed
  `render-img` outside the component's figure); the state sits inside the
  item card and before the name; a warm figure serves THIS item's id under
  the item kind, at the bake's 320×320 box, with the item's own escaped name
  in its `alt`; and the tree ships the bytes that figure names. Six plants
  kill it by name — block dropped, two states, `npc/` src, another item's
  file, the figure buried under the fact rows, and the served file removed.
- The gate's self-test now renders a second fixture tree with the cache
  override (`NOTTHOTT_RENDERS`) pointed at a scratch store holding four baked
  PNGs, one of them the fixture's only weapon (item 868, `item_class =
  Weapon`). That exercises the component's warm arm through the real
  renderer: the baked pages carry the figure, an unbaked page in the same
  tree still carries the absence, and the hostile-name fixture (874) proves
  the escaped `alt` survives the round trip.

## Changed

- `site/render/src/main.rs` — the build copies each item's render out of the
  cache into `renders/item/<id>.png` in the tree it is staging, for exactly
  the pages that drew one. Without it the served copy a `--serve-dir` bake
  writes under `site/dist/renders/` is deleted by the next build's staging
  swap, and every figure on the fresh tree is a 404.
- `site/render/src/renders.rs` — `png_in`/`source` factor out the "does this
  entity have a render, and where are its bytes" check that `has` already
  used, so the build and the page cannot disagree about which entities have
  renders.
- `testing/item_page_gate.py` — the `external-resources` rule now accepts
  `/renders/<item|npc>/<digits>.png` beside `/icon/<digits>.png`: both are
  in-tree bytes under the artifact boundary, and the former is what the
  model render links. The shape is still anchored, so a scheme, a host or a
  traversal dies exactly as before.
- `site/golden` regenerated (fixture baseline, build 1.60.1.71139): every item
  page gains the model block's named absence, and every page's stylesheet link
  carries the new design hash.
- `site/render/src/design.css` — `.render`/`.render-img`/`.render-none` place
  the render at 320 px, never scaled up, and hold the card's shape when the
  absence sentence stands in its place.

## Not changed

- No embedded viewer and no client-side code: the render is a static PNG the
  bake leaves in the cache, and a page with nothing baked shows the
  component's sentence rather than a placeholder image.
- The absence sentence and the shared reader (`site/render/src/renders.rs`)
  are the parent's contract and are untouched here.
