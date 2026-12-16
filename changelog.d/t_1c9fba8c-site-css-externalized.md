### Changed

- **The design system is externalized: one `/css/site.css`, one
  content-hashed `<link>` per page, zero inline `<style>` blocks on any
  page kind** (t_1c9fba8c, per owner ruling
  `docs/decisions/2026-12-15-determinism-artifact-boundary-ruling.md` —
  determinism binds at the artifact boundary; the data layer and the
  design layer iterate independently, and "deterministic" was conflated
  with "self-contained", a conflation now named and refused). The renderer
  writes the stylesheet once as `/css/site.css` (its sha256 joins the
  render's count line as `css_sha256=…`); every page — landing, item,
  spell, quest, search, ask prove-it, character — carries exactly
  `<link rel="stylesheet" href="/css/site.css?v=<16 hex>">`, the 16-hex
  prefix of the asset's sha256, so a design swap replaces one file and
  busts browser caches without re-rendering a byte of HTML. The
  landing/character night theme and the character import controls moved
  from per-page `<style>` blocks into `design.css` (scoped under
  `body.night`; both pages now carry `class="night"`); the quest pages'
  one-line `.comment-name` style was already in the design system and is
  now supplied by the linked sheet. Spell and quest pages, previously
  unstyled, now carry the link too — same paper theme as the shell.
- **The size/duplication gate** (`testing/size_gate.py`, wired into CI):
  one css asset exists and every page links it with the byte-accurate
  hash; zero inline `<style>`; per-kind page-size budgets (derived from
  the first green fixture run — a budget move is intentional and named in
  a changelog entry); no contiguous block >4 KB repeats across two
  distinct pages unless registered with a reason; and the strict server
  answers `/css/site.css` with `200` and `text/css` (the server's suffix
  map gained `.css` — served as `application/octet-stream` it would be a
  refusal wearing a 200). Ten planted defects die by name — including
  shared blocks of exactly 4,097 and 4,098 bytes planted at offsets 1 and
  2222, the review repros — and the threshold's allowed edge is asserted
  too: a shared block of exactly 4,096 bytes must PASS at two offsets. The
  duplication scan rolls THRESHOLD+1-byte windows at stride 1, which is
  exact at BOTH edges of the ruling's >4 KB rule: any block over the
  threshold necessarily contains a sampled window, whatever its offset (a
  coarse stride only guarantees blocks > WINDOW + STRIDE and was shown to
  pass a 4,097-byte plant), while a block of exactly the threshold
  contains no such window and is correctly allowed (refusing
  THRESHOLD-byte windows over-refused the permitted edge and was also
  shown in review). The escape hatch registers a shared block CLASS by
  byte-span
  pattern with the reason and its owning card — not by digest, which
  stride-1 windows would explode into hundreds; the first registration is
  the landing/search inline `var INDEX = …` search-index JSON (first-paint
  search; externalization owned by the search-lane card), and every
  registered span is printed on each green run so it cannot rot silently.
  The plain gate runs the fixture build in CI and accepts `--dist` for
  supplied real-corpus trees (deploy).
- The item gate's external-resources rule and count-line reader follow the
  ruling: the in-tree, hash-pinned stylesheet link is in-tree bytes like
  the render's own icons (anything reaching off-page still dies), and the
  count line tolerates the appended `css_sha256=`. The page gate's
  count-line reader gains the same tolerance — and when the suffix is
  present it must name the actual bytes of `css/site.css`, or the gate
  refuses.
- Committed fixture goldens (`site/golden`) regenerated with intent: the
  design-version input changed, so every page's bytes change — the style
  block is replaced by the link, and the golden tree gains
  `css/site.css`. First green run of `size_gate.py`: 102 fixture pages,
  one hashed link each, zero inline styles, no cross-page block repeats,
  per-kind max bytes `{'character': 28627, 'item': 10845, 'prove-it':
  9202, 'quest': 13079, 'root': 8471, 'search': 23141, 'spell': 6479}`.
