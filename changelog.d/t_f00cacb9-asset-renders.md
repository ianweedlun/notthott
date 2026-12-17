# Model renders: a reusable component, and the bake that fills it

## Added

- `site/render/src/renders.rs` — the read half: `renders::figure(kind, id,
  name)` returns either the `<figure>` a detail page drops in for an entity
  whose render is baked, or a named-absence sentence when the client records
  no model. Keyed on `(kind, id)` because the same number is an item and an
  NPC; digits-only ids, non-empty PNGs, and an escaped `alt` (the entity's own
  name is data). `figure_in`/`has`/`src_for` are the same call against an
  explicit cache root, for gates and tests.
- `wow-sync/router/scripts/asset_renders.py` — the write half: resolves an
  entity's model out of the client's own tables (item through
  `ItemModifiedAppearance` → `ItemAppearance` → `ItemDisplayInfo` →
  `ModelFileData`, plus `ModelMaterialResourcesID_0/1` → `TextureFileData`;
  NPC through `Creature` → `CreatureDisplayInfo` → `CreatureModelData`, plus
  `TextureVariationFileDataID_0..3`), fetches the fdids through
  `cdn_assembler.py` and draws one PNG. Every step the tables cannot answer is
  a named refusal recorded against the entity, never a guess or a silhouette.
  `--plan`, `--force`, `--verify` and `--self-test` (both chains, every
  refusal, over fixture tables).
- A whole-mesh camera in `render_bust.js` (`camera: whole`, `wholeFrame`) that
  fits every drawn vertex on the camera's own axes, so an object comes out
  whole; the bust camera is unchanged and still the default. `draw()` now also
  reports the texture slots it sampled with nothing bound (`untextured`), and
  the bake refuses to serve such a render.
- `testing/asset_render_gate.py` — the renderer's and the bake's
  self-tests, the reader's own `cargo test` (a zero-test pass is refused),
  and no tracked render pixel while both cache paths stay gitignored; wired
  into the `contract` job in `.github/workflows/ci.yml`.
- `docs/asset-renders.md` — where the component goes, what the two states are,
  what the bake needs, and what the pages still owe.

## Fixed

- `testing/avatar_gate.py` was red on a clean host: `avatar-npm-free` walked
  the pinned third-party checkouts under `wow-sync/clones/`, whose own docs
  name `node_modules`, and refused the tree by name. The rule now skips that
  subtree and has a plant proving a clone's prose is not a re-added decoder.

## Not added

- No page embeds the component yet. `render_item_page` and `render_npc_page`
  get their `figure` call in the two follow-on cards; the page goldens are
  byte-identical here.
- No embedded viewer, no WebGL and no vendored 3D runtime — the renders are
  pre-generated static PNGs, as the discovery brief recommended.
- No render bytes and no bake report in version control: the cache, the served
  copy and `wow-sync/router/data/asset-renders.json` stay host-local and
  gitignored.
