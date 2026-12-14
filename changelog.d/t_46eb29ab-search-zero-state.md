### Fixed

- **The /search/ zero state no longer lies about what loaded.** The
  qualification keyed on the bootstrap window (`INDEX.total <=
  INDEX.top.length`) instead of on what the page actually holds: on the
  real corpus a zero-hit query printed "the full index did not load
  here — so this is not a full answer" AFTER fetch had delivered all
  57,043 rows, and at fixture scale the same wrong keying fired in the
  other direction. The zero state now keys on `loaded` (fetch delivered
  the full index) or on the bootstrap genuinely being the whole index;
  a miss the full index cannot answer states absence; a miss over a
  bounded slice stays qualified.
- **The page gate now executes the zero state, not just greps for its
  sentence.** Both states of the shipped shell carry honest-looking
  words, so the sentence check passed the lying shell (`t_46eb29ab`).
  `search-zero-state` runs the shipped shell in node twice — fetch
  blocked, fetch delivering the full index — and names the lie in each
  direction; the window-keyed shell that shipped on the #524 merge head
  dies by name as a plant, at fixture scale and on the real corpus.
- **The behavioural search checks finally run at real scale.** The node
  harnesses passed the payload on the command line; the real corpus's
  ~2 MB index burst the argv ceiling (E2BIG), so ranking and the zero
  state were only ever provable at fixture size. The payload now rides
  in a file, and `page_gate.py` grew a supplied-tree mode
  (`--model <db> --dist <tree>`): the model-driven page rules, the
  search index and the executed search shell run against a tree someone
  else rendered. The fixture-literal stamps the plain-mode checks
  carried (built_at `2026-11-18…`, build `1.60.1.71139`) are read from
  the model's meta instead; the hostile-characters and recipe-lineage
  trap rows stay fixture-scoped by flag.
- **The fixture keeps its bounded-slice bounds observable.** The 70
  filler rows (ids 100–169) were quests, which under #524's
  stranded-click rule ride no suggest index — the fixture index fell
  to 10 rows, where top == full made honest and inline-everything bytes
  identical (the D4 bound unobservable) and the zero-state bound
  degenerate. The fillers are items now: an 80-row index (76 items +
  4 spells), both bounds observable, a genuine whole-index plant dies
  by name at fixture scale. The data integration test pins the new id
  set; the page gate's quest-row plant sits in its correct kind slot
  (appended rows died at the kind-order check before the
  no-page-surface clause could speak — `t_ee044337`).

Evidence: over the blessed read model (sha256 `b3ccddbd…`), two
sequential renders are byte-identical (`diff -rq` clean), counts exact
(pages=24511 spell_pages=32532 suggest=57043 skipped_no_name=7500);
`page_gate.py --model --dist` green over the real tree — item/spell
provenance, absence, stamps, search index, and the executed shell —
and the negative control (the shipped window-keyed keying re-planted
on the real shell) dies `FAIL search-zero-state`; fixture gates green
plain and self-test (30 plants page gate, 16 item gate); cargo
`--workspace --locked` 9/9; goldens regenerated and committed.
