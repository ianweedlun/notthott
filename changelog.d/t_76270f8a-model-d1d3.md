# NPC figures ship their bytes; the absence sentence names the real reason

Player-voice QA `t_7138201c` (defects D1, D3) found the model renders honest
in a branch render but broken/dishonest on a built site: every NPC figure the
build drew 404'd because only the item path copied baked bytes into the tree,
and one constant sentence blamed the client for models it does record.

### Fixed

- The NPC render loop now copies the baked PNG into the staged tree beside the
  page that draws it, exactly as the item path does (`renders::source` over the
  cache and served copy). A build ships the bytes its NPC pages link, so a
  fresh tree no longer publishes a `<figure>` pointing at a 404.
- The absence is derived from the resolver's terminal reason, not a constant.
  `renders::Reason` classifies the bake report's `why` (texture refusal,
  missing bytes, or no appearance / creature-display row); only the last says
  "the client records no model". A chain that resolved but could not be
  textured, or whose bytes could not be fetched or drawn, gets its own honest
  wording. A build with no bake report (CI, the fixture build) has no terminal
  reason for any entity and keeps the no-appearance sentence the goldens are
  pinned to, so a cold tree stays byte-identical to `site/golden/`.

### Added

- A build-time assertion for BOTH kinds: every model figure `src` a rendered
  page names must resolve to a non-empty file inside the tree, and the build
  is refused by name otherwise. `renders::missing_render_figures` walks the
  item and NPC page directories and checks the bytes, closing the gap where a
  build could draw a figure without shipping it.
- `cargo test` cases: the terminal-reason classifier, a refused bake (both
  refusal classes, both kinds) never printing the client-has-no-model
  sentence, and the both-kinds served-bytes assertion catching a missing or
  empty PNG.
