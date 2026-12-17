### Changed

- **`/quest/<id>/` and `/spell/<id>/` render through `design::shell`
  (t_8ffb64fe).** 38,274 of the 72,976 rendered pages — 6,090 quest pages
  and 32,184 spell pages — shipped on the pre-shell template: a bare
  `<nav><a href="/">notthott</a></nav>`, no viewport meta, no masthead, and
  therefore no search input anywhere on the page. Both templates now build
  only their content and hand it to the shell, so every one of those pages
  carries the masthead (Home · Prove it · About), the one `design::omnibar()`
  in `.masthead-inner`, the viewport meta, and the shared footer. The bar
  stays form-first: it is still a plain GET to `/search/?q=`, no per-page
  `/search.json` fetch.
- **The quest/spell exemption is gone from the page gate.** `NO_MASTHEAD_KINDS`
  is deleted from `testing/page_gate.py`; `check_shell_omnibar` now fails any
  rendered page without a masthead except the landing, which keeps its own
  hand-written bar. Two plants cover the rollout: `shell-omnibar-coverage`
  (a spell page reverted to the bare pre-shell template must die by name)
  and a quest-page plant that strips the shared bar from the masthead
  (`shell-omnibar`). Self-test now reports 82 plants (80 at the branch base
  fb7150d, +2 for this rollout), all green.
- **Long receipt tokens wrap in table value cells (quest, spell and every
  shell page).** A quest description carrying a 64-char sha256 pin gives its
  cell a min-content width wider than the device: the table pushed the page
  sideways at 390px. `td, .shell-main p, .shell-main li` now take
  `overflow-wrap: anywhere` (`site/render/src/design.css`). Row headers are
  deliberately excluded — they hold short field labels and wrap at the space
  under 40rem, so applying it to `th[scope=row]` broke "Category" into
  "Categor / y". The text is data: it wraps rather than being truncated.

### Fixed

- **Two page-gate plants that had gone quiet.** `meta-build-not-lineage`
  stripped only the first `(KB build <build>)` occurrence; with the shell
  footer printing the model's build as well, one surviving copy vouched for
  the page and the plant stopped failing. `quest-no-wowhead` anchored on
  `<main>`, which the shell renders as `<main id="main" class="shell-main">`,
  so the plant silently no-opped. Both now target the shipped markup;
  neither rule was changed.
