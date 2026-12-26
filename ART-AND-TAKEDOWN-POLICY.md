# Art Inclusion and Takedown Policy — Public Site

**Status:** Owner-approved operational policy. Not legal advice and not a license or clearance from Blizzard.  
**Scope:** Public Notthott site displaying selected client artwork/icons/screenshots from `wowf` `1.60.1.71542` (enUS).  
**Owner risk position:** Public display is treated as permitted by community practice; no written Blizzard permission or fansite agreement has been obtained. The owner accepts the risk for the scope below.

## 1. Inclusion

- Art is limited to selected icons and screenshots used illustratively to identify or explain game content. No textures, models, or broader asset packs.
  - **Superseded in part — 2026-12-22:** the owner's broad art acceptance of 2026-12-22 (docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md §2 "Extension — 2026-12-22": *"Any artwork we can pull from the client data is allowed to be used."*) supersedes the icons/screenshots-only cap above. All client-extracted artwork is in scope on the same terms as the rest of this policy (display-only, sidecar storage outside the repo, no downloads/asset packs, takedown on request). The original limit text is retained as the historical record; the 2026-12-22 acceptance wins where the two conflict.
  - **Derived composites — 2026-12-22 ruling:** stitched map tiles with overlays (composed zone/world maps) are a derived asset class, permitted. Because a derived file is not a single client asset, the composition recipe and the complete list of derived files must be kept in the takedown/audit record so a takedown can identify every derived file, not just its source textures. This ruling does not extend to 3D models, derived binary formats (e.g. M2→GLB), or WMO spatial geometry — those remain open owner decisions (see docs/evidence/ART-PIPELINE-SWEEP.md) and are not accepted here.
  - **3D models — 2026-12-22 ruling (supersedes the "remain open owner decisions" clause of the derived-composites ruling above, which is retained as the historical record):** the owner ruled on all four open 3D questions in an interactive session (full text: kanban card t_ebe1cc91, owner 3D rulings comment, 2026-12-22):
    1. **In scope.** 3D models are IN SCOPE of the 2026-12-22 art acceptance — artwork like icons/maps: display-only, stored in the sidecar outside the repo, same takedown terms.
    2. **Derived binary formats permitted.** M2→GLB conversion is the same derived-asset class as the stitched-map ruling: the conversion recipe and the complete list of derived files are kept in the takedown/audit record so a takedown can identify every derived file.
    3. **Full WMO including spatial data.** Collision, portal, and flag data may be extracted and held. Recorded caveat (not a restriction): glTF is lossy for collision semantics — any future SERVING of spatial data needs its own encoding (e.g. a sidecar OBJ or structured layer), not the viewer mesh. No current page needs it.
    4. **Streaming = display.** Same-origin per-model fetch for rendering is display, not distribution. No download button, no ZIP/bulk endpoint; this is the documented boundary (see §2).
- Art is chosen for a specific informational purpose, not decoration, and is kept minimal.
- Prefer unmodified assets. Do not crop, recolor, composite, or annotate artwork in a way that alters it.
- Each asset must be listed with source, build/locale, and the page(s) where it appears.
- New assets require owner approval before inclusion.

## 2. Storage and serving

- Art is stored outside the project repository, build artifacts, source distributions, and distributable packages.
- Art is served separately from the licensed code. The project’s code license (e.g., AGPL/GPL) does not cover Blizzard artwork and must not be represented as covering it.
- No download buttons, ZIP/asset bundles, bulk exports, or third-party redistribution. Images are served for page display only.
- **Streaming boundary — 2026-12-22 (3D ruling):** per-model, same-origin fetches for in-page rendering are display, not distribution (see the "3D models — 2026-12-22 ruling" in §1). Download affordances and ZIP/bulk endpoints remain prohibited.
- Include attribution and a “not endorsed by Blizzard” notice where appropriate.

## 3. Takedown

- Request channel: `[email/form/contact]`.
- Acknowledge requests promptly, targeting acknowledgment within 2 business days and removal/pause within [24/48] hours where feasible.
- On a request, remove or pause the affected asset/page unless the owner documents a confirmed rights basis. Preserve a record of the request, action, and date.
- Update affected pages to the text-only fallback if art remains disputed or removed.
- Do not restore art without owner review and, where applicable, written confirmation.

## 4. Fallback and review

- Pages must remain useful with text-only content; art is illustrative, not required for the core information.
- Re-check rights before adding new assets, changing scope, or going public if this policy was not already in place.
- Owner review is required for any exception.

**Owner:** ____________________  **Date:** ____________  
**Next review:** ____________
