### Added

- **One omnibar in the masthead, on every page that has a shell
  (t_9bd162ea).** `design::omnibar()` is a single form-first component —
  `<form class="omnibar" role="search" action="/search/" method="get">`
  with the `#omnibar` field — rendered inside `.masthead-inner`, so a
  result page like `/item/<id>/` now carries the search-or-ask box the
  landing always had instead of two masthead nav links. The bar is a
  plain GET form: with the script blocked, Enter still lands on
  `/search/?q=`, whose zero state already hands unmatched text to the
  ask engine. `/character/` renders the same component in its own header
  (and gains the viewport meta it never had); `/` and `/ask/` keep their
  own pre-masthead inputs.
- **`/js/omnibar.js?v=<hash>`**, the external, hash-pinned keyboard asset:
  `/` focuses the bar unless focus is already in a field, `Esc` clears it
  and a second `Esc` leaves it. It fetches nothing — the index is not
  loaded per page.
- **A page-gate rule for it** (`check_shell_omnibar`): every masthead page
  carries exactly one search input in the masthead and it is the shared
  form; the script asset is linked once, pinned to its bytes; no masthead
  anchor is named exactly `Search` or `Ask`; no page carries both
  `#omnibar` and `#q`; and the only pages without a masthead are the
  named exemptions (the landing, and the pre-shell quest/spell templates
  that are waiting on their own shell rollout). Three plants
  (`shell-omnibar`, `shell-nav-links`, `shell-omnibar-double`) must die by
  name in `--self-test`.

### Changed

- **The masthead nav is Home · Prove it · About.** `Search` and `Ask` left
  the masthead (the omnibar is the control; the footer keeps
  `Search the KB` and `Ask the site` as the two doors). `design_gate`'s
  recorded click path follows the surviving door.
- **`/search/` has one box, not two.** That page's `#q` field moved into
  the masthead as the omnibar; the in-body form and its `Query` label are
  gone, and the app (chips, floor, zero state) reads the header field.
