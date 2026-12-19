### Fixed

- **The 179-row #704 NPC re-bake is persisted in the repo.** The bake report
  (sha256 `c4e06f7cd9e6e7f9f12002f7c08e1d03933ddfde50870d9176fac5759974498f`)
  is committed as `wow-sync/router/data/asset-renders.published.json`, and the
  deploy lane publishes it to the renderer's fixed report path before every
  build. A deploy that rebuilds pages from main can no longer keep a stale
  host report and regenerate pages without the re-bake.
- **Named refusals name the chosen display/model.** The renderer now prints
  the report's own `display D, model M` for a texture refusal whose why names
  the entity, so `/npc/61544/` leads with display 13069 / model 124640,
  `/npc/270313/` with 15435 / 124639, and 121295/130357 with 11686 / 124640
  (40 NPC entries in the report carry the pair). Every other refusal keeps
  its fixed sentence, and a why carrying a host path or forge error is never
  quoted.
- **The gate follows.** `page_gate` derives the named sentence from the report
  why, anchored on the entity id, and still refuses a named sentence with the
  wrong ids or a paraphrase; its 110-planted-defect self-test stays green.