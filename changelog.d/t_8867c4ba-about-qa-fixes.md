### Fixed

- `/about/` placeholder copy is visitor-facing now ("The portrait is being
  prepared.") instead of build instructions; the build detail moved to a
  stderr note and a code comment. The placeholder keeps the portrait's 2:3
  frame (`aspect-ratio`) so adding the asset later does not shift the layout
  (t_8867c4ba, D3).
- The about renderer logs a build note on stderr when no portrait is supplied,
  so the absence is visible to the builder and never to a visitor (D3).

### Added

- `testing/about_page_gate.py`: builds `/about/` in both named states —
  portrait (one `about__render` img, asset byte-identical, content served,
  prose from `content/about.toml`) and placeholder (0 imgs, named absence,
  no build copy, 2:3 frame) — and `--self-test` plants five defects that must
  each fail by name. Wired into CI beside the page gate (t_8867c4ba, D1/D3).

### Notes

- The portrait is a host-local, gitignored asset (`content/assets/`). A build
  that ships the bust passes `--portrait <png>`; a build without it renders
  the named placeholder on purpose. The deploy assertion is
  `python3 testing/about_page_gate.py --expect portrait` after rendering with
  the asset.