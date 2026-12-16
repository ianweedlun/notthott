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
  `6e3fbbdeae` (includes the Rust BLP decoder, #616, and the externalized
  search index, #631).
- Search index externalization: the renderer writes the bounded slice once to
  `/js/search-index.json` (true total plus the first 64 rows), and the
  landing/search pages fetch it alongside `/search.json` (t_9176b0b0, #631).
- Release bindings: `VERSION`, this changelog, `RELEASES/1.0.0-beta.1.md`, and
  `deploy/beta.json` carry the version, beta URL, build, source, smoke checks,
  and rollback path.

### Changed

- The landing/search pages no longer inline a >4 KB `var INDEX` block; the
  shared slice is written once as `/js/search-index.json` and fetched
  (t_9176b0b0, #631).
- The icon pipeline's Node BLP decoder is replaced by the vendored
  `warcraft-rs` `blp` crate; the Node runtime is out of the path (#616).

### Known issues

- NPC & vendor pages (`#633`) and the character & professions "What can I
  make?" join (`#636`) are open PRs, not in this beta.
- Market pages and timeline remain `not-yet` in `CAPABILITIES.md`.
- Search returns named absences for entities whose pages do not exist yet
  (for example NPC rows while NPC pages are out of this beta).

### Rollback

Restore the pre-deploy `site/dist` snapshot (the exact name is recorded on the
release card) and refresh the `:8765` server. The command is in
`RELEASES/1.0.0-beta.1.md`. No database or migration is involved: the site is
static, so rollback is a file swap.