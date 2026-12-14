### Added

- **Search & suggest ship over the real corpus (CAPABILITIES row 5).**
  The renderer generates the suggest index from the read model's FTS
  tables — `items_fts`/`quests_fts`/`npcs_fts`/`spells_fts` (contentless
  FTS5, trigram, seam contract §3) — read THROUGH the rowid join (R5,
  never a bare FTS row per R6), with the R7 FTS5 probe and a named
  rowid-drift refusal. The index covers 71,405 named rows on the real
  corpus (24,511 items, 4,244 quests, 10,118 NPCs, 32,532 spells); items
  and spells link to their pages, quests and NPCs ride the index as named
  absences (`url: null`) because their pages do not exist yet and a link
  to a 404 is a defect. The server serves bytes; no query endpoint exists.
- **The search URL scheme: `/search/?q=`** — a static pre-generated shell
  the strict handler already serves. Its states, all at one URL scheme:
  the prompt (`/search/`), the floor (`q` under the R8 trigram minimum of
  3 characters, refused with the reason; an all-digits `q` is an id and
  is exempt), the zero state (a miss means the name is not in the KB),
  and the match state (single or multi). Ranking is a NAME, never a
  score: shortest name first, then the fixed kind order (item, quest,
  npc, spell), then id — two runs order identically because nothing is
  measured.
- **Sandboxed panes degrade loudly.** The landing and the shell carry a
  bounded inline top (64 entries, `data-inline-top="64"`) plus the true
  total; when fetch() cannot run, the visible note names exactly what was
  lost ("showing the first 64 of 71,405 named rows only"). Inlining the
  whole corpus is gone — that was the theater this capability replaced.
- **`notthott-data` reads the FTS groups.** `SuggestKind` (fixed order,
  unit-tested), `SuggestEntry`, and `ReadModel::suggest_kind()`; new
  named refusals `ReadError::FtsUnavailable` (R7: FTS5's absence is
  silent, so the probe is not optional) and `ReadError::FtsRowidDrift`
  (R5's `rowid == id` invariant, re-checked per kind at build).
- **The page gate grows the search rules.** `search-suggest` (the index
  is exactly the model's FTS-joined set, per kind, ascending, in the
  fixed kind order, with URLs only where pages exist),
  `search-floor` (the trigram minimum lives on both search pages) and
  `search-inline` (the bounded top and its visible note) — plants for
  each die by name in `--self-test` (21 planted defects total).

### Fixed

- **The suggest index is valid JSON.** The real corpus carries backslashes
  in names; the index now escapes JSON properly (`json_str`) and stores
  raw names — the client does the one HTML escape at render time, so
  `&`/`<` names can no longer double-escape in the dropdown either.

Evidence: over the production read model (sha256 `70df6ec7…`, KB build
1.60.1.71346), two sequential renders are byte-identical (`diff -rq`
clean); `thunder` → 249 matches, top hit `Thunder` `/spell/474564/` names
its model row; `thunder ale` resolves to `/item/2686/`; every linked URL
in the 71,405-entry index resolves to a real page and only quest/NPC rows
are unlinked; `page_gate.py` and `item_page_gate.py` green plain and in
self-test (21 and 12 plants respectively, each refused by name); fixture
goldens regenerated and committed, `diff -r site/golden <dist>` zero.
