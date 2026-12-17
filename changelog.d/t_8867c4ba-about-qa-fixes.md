### Fixed

- `/about/` placeholder copy is visitor-facing now ("The portrait is being
  prepared.") instead of build instructions; the build detail moved to a
  stderr note and a code comment. The placeholder keeps the portrait's 2:3
  frame (`aspect-ratio`) so adding the asset later does not shift the layout
  (t_8867c4ba, D3).
- The about renderer logs a build note on stderr when no portrait is supplied,
  so the absence is visible to the builder and never to a visitor (D3).
- **D1:** the generated portrait is committed page art at
  `content/assets/douglas-about-portrait.png`; `.gitignore` now ignores only
  `content/assets/.host/` scratch. A fresh clone, CI, or the deploy-as-written
  build finds it and ships the bust — the placeholder is the explicit absence
  path, not the default. The deploy assertion is
  `python3 testing/about_page_gate.py --asset content/assets/douglas-about-portrait.png`.
- **D2:** the committed portrait is graded, not assumed: zero pixels with a
  255 channel, max channel 250, under 2% yellow cast, a bust bbox inside the
  canvas, and the baked 72%→92.5% fade intact. The built copy is checked
  byte-identical to the input.

### Added

- `testing/about_page_gate.py --asset PATH`: grades the real portrait and
  builds `/about/` with it (one render, no missing marker, content served).
  CI runs it beside the default gate (t_8867c4ba, D1/D2).
- The fixture golden carries the bust markup; the binary is excluded from the
  text baseline and re-verified byte-for-byte by the about gate.

### Notes

- The portrait is generated from the owner's own `Douglas.jpg` (2400×1860) by
  `content/assets/build_portrait.py`; the host-only intermediate
  (`douglas-cut.png`) stays outside the repo. Rebuild on the host:
  `python3 content/assets/build_portrait.py` (paths and provenance are in
  `content/assets/DOUGLAS-ABOUT-ASSET.md`).
- The placeholder state is still built and gated on purpose (0 imgs, named
  absence, no build copy) so the absence path stays tested.