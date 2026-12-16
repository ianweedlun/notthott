### Added

- **The visitor character-state surface: `/character/` — a visitor brings
  their own addon dump, the browser parses it, stores it in localStorage,
  and renders it. Zero user data server-side** (`t_1c717f17`, per the
  owner directive in `docs/decisions/2026-12-14-owner-directives-late.md`
  §3 and the discovery seat's brief in `t_08285491`). The page (`site/render`,
  inline runtime JS over deterministic static bytes) reads
  `HermesAddonDB`/`NotthottDB` dumps with a bounded Lua-table reader — no
  eval, the same cap table and named refusal codes as
  `data/importer/scripts/wow_character_sync.py:128-153`, plus
  `dump_unknown_root` — normalizes them to a `notthott.character.v1`
  projection (export-first, schema 3; full-dump fallback for older
  addons; 256 KB/char and 1 MB caps, refused by name, never truncated)
  and stores it in localStorage (mechanism proved: quota 5,100 KB on the
  real server; cookies rejected because they ride every request to the
  static server). Renders the character header, equipment and bags
  joined to `r_items` names, professions joined via SkillLine
  (171 → Alchemy), reputation as captured, and the quest counts — every
  value labelled "From your exported character state · captured … ·
  addon … · client build …" with `data-origin="visitor"`, never a game
  tier; absent sections say "not captured", empty tables say "none",
  unknown ids are named absences. Learned recipes are deferred honestly
  (window-captured only, 49/175). The KB joins ship as deterministic
  assets: `item-names.json` (every named `r_items` row — exactly the rows
  with pages, so a joined name always links a page that exists) and
  `professions.json` from a pinned SkillLine export passed as
  `--professions-map` (committed fixture CSV for CI; the host-local
  pinned CSV for real renders — `wow-sync/` is not in git).
- **The in-tree dump-format contract** (`addon/DUMP-FORMAT.md`): the root
  global settled (`HermesAddonDB`; readers also accept the fixture's
  `NotthottDB`; anything else refused `dump_unknown_root`), the
  empty-table discrepancy settled (an empty Lua table normalizes to an
  empty LIST — "none", never "not captured"), `last` is a pointer only,
  absence semantics verbatim, the export schema 3 shape, and the shared
  cap/refusal table.
- **The page gate grows the visitor rules** (`testing/page_gate.py`):
  `visitor-page-exists`; `visitor-no-network-write` (no POST form, no
  beacon, no XHR, no `document.cookie`, every fetch an explicit GET —
  planted defects die by name); `visitor-provenance` (the page carries no
  `data-tier`/`data-source` anywhere; visitor values carry
  `data-origin="visitor"`); and `visitor-refusals` — the shipped reader
  code runs in node against the committed fixture and hostile inputs and
  must import, store, render (both characters, joined and linked names,
  absence and empty sentences), refuse all eight codes by name, preserve
  prior state on a quota refusal, delete on clear, and perform zero
  non-GET requests. CAPABILITIES row "character state view" ships at
  `/character/` — named apart from the register's "character & professions
  view" row, which stays `not-yet`: the ask engine cannot answer
  "what did I capture" without the visitor's own dump, and its
  `/professions/` route is a different, still-unshipped product (recipes
  stay honestly deferred).
