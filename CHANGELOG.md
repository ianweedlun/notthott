# Changelog

All notable changes to this project are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Pre-release versions are not covered by the stability promise of a final release.

## [Unreleased]

## [1.0.0-beta.1] - 2026-12-16

First public beta of the notthott reboot site.

### Added

- The public beta at `https://notthott.weedlun.me`, built from `main` at
  `395f4bd72b` (includes the Rust BLP decoder, #616, and the externalized
  search index, #631).
- Search index externalization: the renderer writes the bounded slice once to
  `/js/search-index.json` (true total plus the first 64 rows), and the
  landing/search pages fetch it alongside `/search.json` (t_9176b0b0, #631).
- NPC & vendor pages from the combined Wave 3 data (`#633`), including vendor
  prices; the NPC page budget fix (`#641`).
- Character & professions craft join on `/character/` (`#636`): the
  `/craft-index.json` payload and `/js/character-craft.js`, with named
  absences for unnamed KB items/recipes and `canMake: null` when a reagent
  need/have is uncaptured. The separate `/professions/` ask route remains
  `not-yet`.
- Release bindings: `VERSION`, this changelog, `RELEASES/1.0.0-beta.1.md`, and
  `deploy/beta.json` carry the version, beta URL, build, source, smoke checks,
  and rollback path.

### Changed

- The landing/search pages no longer inline a >4 KB `var INDEX` block; the
  shared slice is written once as `/js/search-index.json` and fetched
  (t_9176b0b0, #631).
- The icon pipeline's Node BLP decoder is replaced by the vendored
  `warcraft-rs` `blp` crate; the Node runtime is out of the path (#616).
- The size gate budgets the design shell, not model data (`#632`), and CI
  captures the test list instead of piping it into `grep -q` (`#640`).
- Docs cleanups and the prior-art note (`#637`, `#638`, `#639`).

### Known issues

- Market pages and timeline remain `not-yet` in `CAPABILITIES.md`; the
  separate character & professions ask route (`/professions/`) is also
  `not-yet`. The craft join lives on `/character/`.
- The craft join needs a captured character state; without one, `/character/`
  shows the import prompt. It names unnamed KB items/recipes as absences and
  yields `canMake: null` when a reagent need/have is uncaptured.
- Search returns named absences for entities whose pages do not exist yet.

### Rollback

Restore the pre-deploy `site/dist` snapshot (the exact name is recorded on the
release card) and refresh the `:8765` server. The command is in
`RELEASES/1.0.0-beta.1.md`. No database or migration is involved: the site is
static, so rollback is a file swap.