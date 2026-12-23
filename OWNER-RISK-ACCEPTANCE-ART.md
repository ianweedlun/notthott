# Owner Risk-Acceptance Note — Client Art on a Hosted Site

**Status:** Owner decision / risk acceptance. Not legal advice and not a license or clearance from Blizzard.  
**Date:** [YYYY-MM-DD]  
**Owner:** [Owner name]  
**Project/site:** Notthott — public site [URL TBD]  
**Build/locale:** `wowf` `1.60.1.71542`, `enUS` (where relevant)

## 1. Decision

The owner decides that Notthott may display selected client artwork/icons/screenshots on the hosted site, even though no written Blizzard permission or fansite agreement has been obtained. The owner understands this is a risk-accepted decision, not legal clearance. **Owner position:** public display is treated as permitted by community practice; no written Blizzard permission has been obtained; the risk is accepted.

## 2. Scope

- **Assets:** **any client artwork that can be extracted or derived from the pinned client data** — icons, world-map textures/tiles and composed zone/world maps, UI atlases, models/renders, screenshots — no broader asset packs. Kept outside the project repo, build artifacts, and any distributable package.
- **Extension — 2026-12-22 (owner-approved in session; broad scope, supersedes the icons/screenshots-only limit and the earlier world-map-textures extension):** *"Any artwork we can pull from the client data is allowed to be used."* All client-extracted artwork is in scope on the same terms: display-only, served from a sidecar outside the repository (e.g. `/home/ian/notthott-maps`, `/home/ian/notthott-icons`; same-origin paths such as `/map-art/`, `/icons/`), never committed to git, never built into packages, no downloads or asset packs, paused/removed on takedown or change of terms.
- **3D rulings — 2026-12-22 (owner-approved in session; settles the four 3D questions the 2026-12-22 reconciliation left open):** (1) 3D models are in scope of this acceptance — artwork like icons/maps, display-only from the sidecar, same takedown terms; (2) derived binary formats (M2→GLB) are permitted, the same derived-asset class as the stitched-map ruling, with the conversion recipe + complete derived-file list kept in the takedown/audit record; (3) FULL WMO including spatial data (collision/portal/flags) may be extracted and held — recorded caveat: glTF is lossy for collision semantics, so any future serving of spatial data needs its own encoding, not the viewer mesh (caveat, not a restriction); (4) streaming = display: same-origin per-model fetch for rendering is display, not distribution — no download button, no ZIP/bulk endpoint. Recorded in ART-AND-TAKEDOWN-POLICY.md §1/§2.
- **Serving:** assets are stored on [host/storage] and served only through [controlled path/endpoint]. No public downloads, asset pack, redistribution, or bulk export.
- **Site mode:** Public. This note is a risk acceptance for public display/access, not a legal clearance.
- **Attribution:** [© Blizzard; source; “not endorsed” disclaimer; build/locale/hotfix context as applicable].
- **No client art** in code, build output, package artifacts, or third-party redistribution.
- **License handling:** Project code may carry its own license (e.g., AGPL/GPL). Blizzard artwork is third-party material and is not covered by the project license. Do not include Blizzard art in the repo, source distribution, or asset package; if it must be present, keep it outside the licensed code and document it as third-party/proprietary.

## 3. Known risk

The reviewed Blizzard EULA and Legal FAQ limit use to a revocable, non-sublicensable, personal/noncommercial context; the FAQ grants a one-copy, home, noncommercial, personal use-and-display license for Downloaded Content and reserves revocation. No written Blizzard permission or fansite agreement has been obtained. A public website is public display/access; keeping assets out of the repo does not change that. Blizzard's current legal page lists video, fan-art submission, custom-game, and related UGC agreements, but I found no current general fan-site artwork policy; the historical Fan Site Program is discontinued. Blizzard's Video Policy separately permits noncommercial website distribution of video productions; there is no equivalent general image/display policy located. Client art remains separate from text data and is not owned by Notthott. Copyright law treats public display as a separate exclusive right from distribution (17 U.S.C. § 106(5)); a website image is a public display, and may also involve reproduction/distribution if downloadable. The practical risk is license-scope/takedown exposure, not automatically litigation. No counsel sign-off is recorded [or: counsel reviewed on [date]].

The owner accepts this risk for the stated scope.

## 4. Limits and fallback

- Pause or remove art immediately on a request, takedown, or material change in terms.
- Text-only or licensed/original-art fallback remains available.
- No public asset downloads, asset pack, or third-party redistribution.
- Re-check rights before public launch or any scope change.
- Record access controls, source/date, and the asset list for audit.

## 5. Sign-off

**Owner:** ____________________  **Date:** ____________  
**Counsel (if used):** ____________________  **Date:** ____________

**Decision:**  
- [x] Risk accepted for the scope above
- [x] Client art optional outside repo/build/source; no asset pack/downloads

**Extension sign-off — 2026-12-22 (art extension scope only):** Owner-approved in session, 2026-12-22, for the §2 "Extension — 2026-12-22" broad client-art scope (*"Any artwork we can pull from the client data is allowed to be used."*). This sign-off covers the art extension only; the general note sign-off fields above remain open.

**Extension sign-off — 2026-12-22 (3D rulings scope only):** Owner-approved in session, 2026-12-22, for the four 3D rulings: 3D models in scope, derived binary formats (M2→GLB), full WMO including spatial data (with the glTF collision-semantics caveat), and the streaming=display boundary (no download button, no ZIP/bulk endpoint). This sign-off covers the 3D rulings scope only; the general note sign-off fields above remain open.