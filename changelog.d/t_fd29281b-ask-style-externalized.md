### Changed

- **The `/ask/` surface's stylesheet is externalized — zero inline
  `<style>` in any rendered HTML byte** (t_fd29281b). The strict server's
  `/ask/` route had carried its own mini stylesheet inline
  (`ASK_STYLE` in `site/serve/notthott_site_server.py`,
  `<style>…</style>` in every `/ask/` response) — the last inline
  `<style>` rendering anywhere on the site after #601. The rules now live
  in `site/render/src/ask.css`, the renderer writes it beside `site.css`
  as `/css/ask.css`, and the server links it with a content-hash pin
  (`/css/ask.css?v=<16 hex>` of the served bytes, computed from the served
  file so a link that names no real bytes is refused by the same
  discipline as `site.css`). The rule set is byte-faithful to the old
  `ASK_STYLE` — same declarations, reflowed onto lines, no value changed —
  so the ask surface's look is unchanged; only the bytes move (inline
  `<style>` becomes a hash-pinned `<link>`).

- **The residue class now dies by gate, not vigilance.** `size_gate.py`'s
  asset check admits `css/ask.css` as the second sanctioned sheet (one
  `site.css`, one `ask.css`, nothing else; both must exist non-empty), and
  `testing/ask_serve_smoke.py` asserts over real HTTP that the `/ask/`
  page carries no inline `<style>`, that `/css/ask.css` answers `200`
  `text/css`, and that the page's link pins the exact served bytes. The
  static-tree scan (`size_gate`'s `no-inline-style`) already covered every
  `dist/*.html` page; the ask route is server-rendered, so this closes the
  last gap.

- Committed golden `site/golden/css/ask.css` added to mirror the new
  asset. No HTML golden changed: `site.css` is byte-identical (the design
  tokens are untouched), so every static page re-renders to the same bytes
  its golden already holds — the per-kind page sizes and the `site.css`
  sha256 are unchanged from #601.
