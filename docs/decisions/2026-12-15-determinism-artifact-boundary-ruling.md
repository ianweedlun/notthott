# Ruling: determinism binds at the artifact boundary — 2026-12-15

**Status:** owner ruling, recorded from the 2026-12-15 chat (~18:20–18:30 ET).
**Scope:** how the founding contract "determinism everywhere" applies to
`site/`. This ruling **interprets** the founding intent; it does not amend it.

## The owner's words (substance, from chat)

> The determinism is for the data, the recipes, the formula, the database.
> It's not supposed to handcuff designing the site itself. I think we have
> handcuffed ourselves again.

## The ruling

1. **Determinism binds at the artifact boundary.** A rendered corpus is a
   pure function of two inputs: the data (read model) and the design version.
   Same inputs, same bytes — this is the founding contract, unchanged, and it
   holds for the site exactly as it holds for `data/`.

2. **Within that boundary, the data layer and the design layer iterate
   independently.** A design change (style, markup structure, client script)
   is a change to the design-version input; a data change (build bump,
   snapshot refresh) is a change to the data input. Neither requires the
   other to move. Concretely: externalized, content-hashed design assets
   (stylesheets, scripts, icons) may be swapped without re-rendering a
   single HTML byte, and HTML bytes carry no design payload beyond a
   content-hash reference.

3. **"Deterministic" was conflated with "self-contained" — that conflation
   is now named and refused.** Rendering every page as a single file with
   inline styles was an inference workers made from the determinism
   contract, not a requirement of it. The founding contract demands
   byte-comparable outputs; it never demanded monolithic outputs. Evidence
   of the cost (measured 2026-12-15): an 11.8 KB inline `<style>` block is
   ~60% of every item page, ~400 MB of byte-identical CSS duplicated across
   ~54k pages — and every gate called the corpus healthy because no gate
   ever measured size or cross-page duplication.

4. **Gates catch what is measured.** The render pipeline gains a
   size/duplication gate with explicit budgets (per-kind page size;
   contiguous-block repetition across pages). Repeated byte blocks must be
   externalized (link/file/icon) or carry a recorded reason.

5. **Design iteration happens on the fixture and on asset swaps, not on
   corpus re-renders.** The 77-item fixture renders in seconds and is the
   design surface; the corpus render is a ship event, not a design event.

## Consequences recorded the same day

- The in-flight deploy renders (t_7f06ed32) were **killed by owner order**
  at ~18:30 ET: they were rendering the superseded single-file
  implementation, and their output would be invalidated by the
  externalization work. Sunk cost is not an argument.
- The site/design cards cut 2026-12-15 evening (market pages, NPC & vendor,
  character & professions, render performance, CSS externalization) are
  paused and recut under this ruling; the recut sequences asset
  externalization and render performance ahead of the page cards so no
  golden bakes twice.
- Committed WIP that is unaffected by the ruling (the NPC/vendor data-layer
  work: read model, readers, six WIP commits on
  `wave3-npc-vendor-pages`) is **preserved**; the recut resumes it, it does
  not discard it.

## What does not change

- Byte-comparable outputs, no clock, no random, no set iteration in
  anything that renders or verifies.
- No model in the loop; every number carries a source and an age;
  provenance is a type, not a comment.
- The double render → diff → gate → swap deploy recipe, applied to
  whatever the current design version is.
