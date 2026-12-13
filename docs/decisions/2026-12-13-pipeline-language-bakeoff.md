# Pipeline language bake-off — the sheet first, then the scores

Date: 2026-12-13
Status: research complete, recommendation issued; the decision is the owner's.
Card: `t_b6e3dafd` (docs lane). Base: `docs/decisions/2026-12-13-reboot-founding-intent.md`
on `main` (`bd5f91d8`).
Scope: decision input only. No code, no new repo, no scaffolding. The owner reads
this before any new-repo scaffold begins.

The founding doc leaves the pipeline language open by design:
*"Pipeline language: undecided, decided by research. Python is a candidate, not an
incumbent. Criteria, written before any candidate is scored: SQLite/FTS access
quality, data-provenance ergonomics, SSG tooling maturity, gate-parseability of the
output. TS, Rust, Go score against the same sheet"* (R1). The owner's ruling that
opened it: *"we need to be willing to drop Python. I don't know what the answer is
here, keep it or not."*

---

## 1. The criteria sheet

**This sheet, including the weights, was fixed before any candidate was measured.**
§3 is the measurement log; §4 applies this sheet unchanged to that log. Nothing in
the sheet is written to favour a result.

Each criterion is scored 1–5 by what the candidate gives **this product**, not by
general reputation: 5 = the criterion is satisfied with no bespoke machinery, 1 =
it would have to be hand-built and maintained.

| id | criterion | what a 5 is | what a 1 is | weight | why that weight |
|---|---|---|---|---|---|
| **C1** | SQLite/FTS access quality — the data layer survives; the pipeline must read it well | FTS5 works out of the box, rows arrive with column identity, no compile step to get there | the runtime cannot open the existing read model correctly without a documented compile-time change | 1 | A gate, not a differentiator: every candidate that cannot read `wow_read.db` is disqualified. R7, R8 |
| **C2** | Data-provenance ergonomics — source + age on every number, importer discipline carried over | the language makes an unstamped row unrepresentable, or the miss a type error | provenance is a convention the next author can forget, and nothing in the language objects | 2 | The product *is* "every answer carries a source and an age" (R3); provenance that can be dropped silently is the defect the suite was built to catch (R11) |
| **C3** | SSG tooling maturity in that language — the product is a static-generated site, Pagefind-style client search | a mature generator in the same language, which can page from the databases directly | no general-purpose site generator worth using; the render layer is hand-rolled | 1 | The product is a static site (R4), but the generator is replaceable and Pagefind itself is language-agnostic (R23) |
| **C4** | Gate-parseability of output — honesty gates are re-derived; the pipeline must emit bytes a gate can verify | byte-stable output is the natural default; a gate can read it without a translation layer | the language has undocumented or randomised ordering in ordinary data structures, so determinism is a per-line discipline | 2 | *"Determinism everywhere... the byte-comparable golden page discipline. This is the product's soul"* (R2) |
| **C5** | Rewrite cost of the importer's provenance rules — 24k LOC of evidence, portable as rules even if not as code | zero rewrite: the rules are already this language's | the rules exist only in another language and cost weeks to re-express, with the slips C2 forbids | 1 | A cost, not a capability. The owner is willing to drop Python, not willing to buy a rewrite for its own sake |

Score arithmetic: `sum(score × weight)`, out of 35. Weights were chosen from the
founding doc's own emphasis — provenance (C2) and determinism (C4) at double weight
because the doc calls the latter the product's soul and the former the product's
sentence; C3 and C5 single because the generator is swappable and the importer is
the one thing the doc keeps (R3, R2, R4).

---

## 2. What the candidates have to read

Measured today, not remembered. The read model is real and populated:

| object | value |
|---|---|
| `wow-sync/databases/recipes/wow-forever-db/wow_read.db` | 17,473,536 bytes |
| tables | `r_items`, `r_quests`, `r_npcs`, `r_spells`, `r_sets`, `r_zones`, `r_quest_detail`, `r_quest_objectives`, `r_quest_rewards`, `item_source_overlay`, `read_model_meta` |
| FTS5 indexes | 5 × `CREATE VIRTUAL TABLE … USING fts5(name, tokenize='trigram', content='')` — `items_fts`, `quests_fts`, `npcs_fts`, `spells_fts`, `sets_fts` (R7) |
| row counts | items 32,011 · quests 6,142 · npcs 10,118 · spells 32,498 |
| provenance columns, every read-model row | `source_db`, `source_table`, `source_id`, `built_at` (R8) |
| build manifest | `read_model_meta`: `built_at`, `source_sha256`, `source_mtime`, `counts`, `build` (R8) |

Two things follow from the schema and matter to the whole comparison. First,
provenance in this product is a **schema** property (every row carries its source
and its build stamp) plus a **gate** property (`provenance_gate.py`: one build id,
four independently written places must agree — R11). The language is a third place
it could be enforced, not the place it is enforced today. Second, the FTS indexes
are **contentless** (`content=''`), which the tree already treats as a trap: a
contentless hit returns NULL for a selected column, so `site_gates.py`'s
`search-join` asserts a known term returns names, and `search-trap` proves the
fixture really does return NULL without the rowid join (R9). Any runtime that opens
this file with FTS5 missing will answer `0 rows` rather than fail — exactly the
silent-empty shape that gate exists to catch.

---

## 3. Measurement log — what was run, and what it printed

Every number below is an output on this host, 2026-12-13, against the real read
model. Commands are in §8.

| probe | command shape | result |
|---|---|---|
| **P1** Python | `python3.14` → `sqlite3.connect(wow_read.db, read-only)` | sqlite 3.53.1; `ENABLE_FTS5=1`; trigram `match 'thunder'` → **65 rows**; `cursor.description` types → `[None, None]` (the driver hands back untyped tuples) |
| **P2** TypeScript/Node | `node` → `node:sqlite` `DatabaseSync(readOnly)` | sqlite 3.53.4; `ENABLE_FTS5=1`; same query → **65 rows**; rows arrive as objects keyed by column name |
| **P3** Rust | `rusqlite 0.37` + `bundled`, `cargo build --offline --release` | cold build **44.49 s** (crates already in the local registry cache); bundled sqlite 3.50.2; `ENABLE_FTS5=1`; same query → **65 rows** |
| **P4** Go (default) | `go build` with `github.com/mattn/go-sqlite3` v1.14.55 | build 33.73 s (cgo, gcc 15.3.0); sqlite 3.55.0; **`ENABLE_FTS5=0`**; same query → **0 rows, no error** |
| **P4b** Go (tagged) | same, `-tags sqlite_fts5` | build 39.02 s; `ENABLE_FTS5=1`; same query → **65 rows** |
| **P5** inventory | `grep -rIl -i 'pagefind\|astro\|eleventy\|hugo\|zola\|pelican'` over the tree | 5 hits, none functional: the founding doc itself; `catastrophic` in a prose line in `docs/serving.md`; a cached Blizzard search response (twice, under two vendor cache trees); and `Hugo` as a first name in a comment-author fixture list. **No SSG, no Pagefind, and no language decision anywhere in the tree.** `docs/decisions/` held exactly two files before this doc. |
| **P6** importer size | `find wow-sync/router wow-sync/databases -name '*.py' -not -path '*/polestar/*' -not -path '*/vendor/*'` | **50 files, 25,111 lines** (the card's "24k" is this, measured) |
| **P7** gate suite | `ls testing/*.py \| wc -l`; `check_product.sh` | **54** Python files; one entry point runs every product-honesty gate in subprocess (R12) |
| **P8** host toolchains | `python3 --version`, `node --version`, `cargo --version`, `go version` | python 3.14.9 · node v24.19.0 · cargo/rustc 1.97.1 · go 1.27.1 · gcc 15.3.0. `hugo` and `zola` are **not installed** |

P4 is the single most useful line in this document: Go's most-used SQLite driver
builds the library **without** FTS5 by default, and the failure is silent — the
query returns an empty set, not an error. The README is explicit that cgo and gcc
are required and that FTS5 is a build tag (`sqlite_fts5`), not a default (R19).

---

## 4. Survey, criterion by criterion

### C1 — SQLite/FTS access quality

- **Python 5.** `sqlite3` is stdlib and talks to whatever SQLite the interpreter
  was linked with (R17) — this host's build reports 3.53.1, has FTS5, and reads
  the contentless trigram indexes correctly (P1).
- **TypeScript 5.** `node:sqlite` is built into Node ≥22.5 and is a release
  candidate as of v25.7 per the Node docs (R16); it reads the same file with the
  same 65 hits (P2) and returns column-named objects. `better-sqlite3` is the
  mature fallback (74.2M downloads/month, R24) if the builtin's RC status is a
  problem.
- **Rust 4.** `rusqlite` with `bundled` compiles SQLite in, needs no system
  library, and reads the file correctly (P3, R18). Cost is a crate and a 44 s cold
  compile (P3), not a correctness risk.
- **Go 3.** Works only with cgo + gcc (R19), and the default build has no FTS5 —
  measured as a silent empty result (P4), fixed by `-tags sqlite_fts5` (P4b). It
  is recoverable and documented, but it is a compile-time switch whose failure
  mode is a lie about the data, which is the exact defect class this repo gates
  against (R9).

### C2 — Data-provenance ergonomics

- **Rust 5.** `rusqlite`'s documented pattern maps a row into a struct through
  typed getters (R18); newtypes over `String`/`i64` make `BuiltAt` and
  `SourceTable` unrepresentable if absent, and `serde` makes the same struct the
  JSON surface.
- **Python 3.** The driver returns positional tuples with no type metadata (P1,
  R17); `sqlite3.Row` or a `row_factory` recovers names but not guarantees.
  Dataclasses are advisory at runtime. Provenance is held by the schema's NOT NULL
  columns and `provenance_gate.py`, not by the language (R8, R11) — which works,
  because it is already working.
- **TypeScript 3.** Column names arrive as object keys (P2), which is better than
  tuples and worse than types: the values are whatever the database held, and any
  typing is a build-time claim over the same runtime object. A stamp can be
  required only by validating at the boundary.
- **Go 2.** A struct's zero value is `""`/`0` (R20), so a missing `built_at` and an
  empty one are the same value unless every provenance field is a pointer or
  `sql.NullString` — which is the ceremony a type system was supposed to remove.

### C3 — SSG tooling maturity

- **TypeScript 5.** Astro generated its build-time pages from arbitrary JS,
  including top-level `await` and dynamic routes over data (R29), and moved
  54,787,332 npm downloads last month (R24). Pagefind's own npm package moved
  19.3M in the same window (R24), and its docs are written around `npx` first
  (R23). The client side of this product — tooltips, search UI — is JS whatever
  the pipeline is.
- **Rust 3.** Zola is real, active, and single-binary (17,666 stars; last push
  2026-12-07, R26), with Tera templates (R28). But its data surface is files:
  `load_data` reads JSON/TOML/CSV, so the pipeline must dump data files before the
  SSG can see them — one more contract, in the place the product's credibility
  lives. `zola` is not installed on this host (P8).
- **Go 3.** Hugo is the most mature generator in the comparison (90,713 stars,
  R26) and its data sources are CSV/JSON/TOML/YAML/XML (R27) — the same dump-first
  gap as Zola. `hugo` is not installed (P8).
- **Python 2.** Pelican is the general-purpose option and moves 46,476 downloads a
  month (R25) — two orders of magnitude behind Astro, and blog-shaped: content
  files, not 32k rows of a database. Sphinx (19.6M/month, R25) is documentation,
  not a database site. The current tree does not inherit a generator to soften
  this: `wow-site/` renders HTML by hand over `http.server`, which is precisely
  what the reboot retires (R6).

### C4 — Gate-parseability of the output

- **Python 4.** Dict iteration is insertion-ordered, but set iteration is
  hash-seeded: hash randomisation is on by default and `PYTHONHASHSEED` fixes it
  (R22). The tree already writes "no set iteration" as a rule (R2), so the hazard
  is known and handled by discipline, not by the language.
- **TypeScript 4.** JSON and object key order follow insertion order, so a
  canonical JSON writer is straightforward; there is no randomised iteration in
  ordinary code. The gate still reads text, which is the only property that
  matters.
- **Rust 4.** Determinism is explicit rather than default: `HashMap`'s hasher is
  randomly seeded (R21), so ordering is a choice — `BTreeMap`/`IndexMap` — which
  is exactly the discipline this product wants, at the cost of remembering it.
- **Go 2.** The spec itself says *"The iteration order over maps is not specified
  and is not guaranteed to be the same from one iteration to the next"* (R20).
  Every `range` over a map is a potential byte-difference in a pipeline whose soul
  is byte-identical pages (R2). It is avoidable, but it is the only candidate where
  the language's own default is hostile to the criterion.

### C5 — Rewrite cost of the provenance rules

- **Python 5.** Zero rewrite: 25,111 lines of importer already encode the rules,
  and `import_stress.py` already asserts them as a contract — exit codes, no
  traceback, one folder per character, a manifest whose stamp count equals the
  ledger (R10).
- **Go 3.** `database/sql` + structs transliterates the SQL-and-strings shape
  mechanically; the cost is the zero-value holes in C2, not the syntax.
- **TypeScript 2.** The same 25k lines in TS, with the type system watching the
  JSON boundary and not the data, is the most write-without-guarantees option of
  the three non-Python choices.
- **Rust 2.** The most expensive transliteration of the four (ownership and borrow
  ceremony on string-heavy ETL), even though it would catch the most.

---

## 5. The scored table

| candidate | C1 ×1 | C2 ×2 | C3 ×1 | C4 ×2 | C5 ×1 | weighted |
|---|---|---|---|---|---|---|
| **Python** | 5 (P1, R17) | 3 (P1, R8, R11) | 2 (R25, R6) | 4 (R22, R2) | 5 (P6, R10) | **26** |
| **TypeScript** | 5 (P2, R16) | 3 (P2) | 5 (R24, R29, R23) | 4 (R2) | 2 (P6) | **26** |
| **Rust** | 4 (P3, R18) | 5 (R18) | 3 (R28, R26, P8) | 4 (R21) | 2 (P6) | **27** |
| **Go** | 3 (P4, P4b, R19) | 2 (R20) | 3 (R27, R26, P8) | 2 (R20) | 3 (P6) | **17** |

Read the table honestly: **Rust is nominally first, by one point over Python and
TypeScript, and one point is inside this sheet's own error bars.** Each cell is a
judgement against a 5-level scale; a one-point gap is noise, not a result. What the
sheet does establish, with real margins, is two things: Go is out (17, and it is
out on the two criteria this product cannot compromise), and **Python's advantage —
zero rewrite — exactly cancels the SSG gap it costs.**

---

## 6. Recommendation

**Take TypeScript (Node 24) for the new pipeline and site, and keep Python as the
data module's importer behind a contract.** Confidence: **60%** — a real
preference, not a certainty, and I would not spend a week defending it against
Rust.

The reasoning that the sheet cannot carry, stated as judgement and not as score:

1. The tie between Python and TypeScript is broken by what the product actually
   is. The site's client half — tooltips, search UI, comparison, the 2006 hover
   behaviours — is JavaScript no matter which pipeline wins. TypeScript makes the
   build and the client one language with one type surface; Python buys a second
   language and a JSON contract for every page shape.
2. The SSG gap is the largest single number in this document: Astro 54.8M
   downloads/month against Pelican's 46k (R24, R25). The site *is* the product
   (R4); the pipeline is plumbing. Buying the mature tool where the product lives
   is the cheaper mistake to correct later.
3. Node already reads the surviving data layer correctly and for free (P2). The
   "static site in a language that cannot open the database" problem never
   materialises.
4. Provenance and determinism — the two double-weighted criteria — are not won by
   the language in either case. They are held by the schema (R8), the gates (R11,
   R9) and the written rule (R2). Moving the pipeline does not move those.
5. The importer does not move. The founding doc keeps the data layer and its
   provenance rules (R3), the old tree stays "the reference and the data source",
   and the gate suite stays Python either way (R12, P7). So the 25k-line rewrite
   that C5 punishes is **optional** — the new tree consumes stamped SQLite and a
   manifest, which is a contract, not a rewrite.

**Disproof condition — this is what should flip it.** Two days, in the new tree,
on this host:

- **Pass:** TypeScript reproduces byte-identical output for two pages the current
  tree already freezes (an item page and a search page), carrying `built_at` and
  `source_sha256` from `read_model_meta` through to the rendered page, and the
  Pagefind index builds for a 1,000-page slice in under 60 s.
- **Fail:** if either page cannot be reproduced byte-identically in two days, or
  the provenance stamps require a parallel metadata store, Python wins back by
  default — it is already tied on the sheet and needs no rewrite (C5 = 5).

**If it fails this way, fall back to Python + a hand-built generator, not to
Rust.** Rust is only worth its rewrite cost if the owner decides provenance should
be a *type* rather than a schema-plus-gate, which is a product decision, not a
tooling one.

---

## 7. The strongest case against the winner

The gates are the product's actual differentiator and they are Python — 54 files,
one entry point, re-derived from product needs (R12, P7). TypeScript does not give
you those for free, and it does not give you the importer either. That leaves the
new tree with two languages whose boundary is a JSON contract, and this repo's
record on unchecked contracts is not encouraging: a 0-byte database stub once
answered "no rows" to a real question and cost an hourly Wowhead quota, and a
wrapper pinned a gatekeeper digest that had already drifted — both were invisible
until someone built a gate for them (R9's docstring, R11's rationale). A TS
pipeline talking to a Python importer is a new unchecked contract in the one place
this product cannot afford one.

The steelman for Rust is not "Rust is fast". It is: *provenance is the product, so
make provenance a type.* Rust scores highest on the sheet for exactly that reason
(5 on C2), it makes the JSON dump a typed boundary rather than a convention, and
Zola + rusqlite is one language for the whole build with no cgo and no compile-time
FTS5 switch to forget (P3). If the owner's real objection to Python is "the next
author can silently drop a stamp", the sheet already says Rust, and this
recommendation is wrong.

What decides between them is not in the sheet: how many weeks a one-person project
will spend fighting the borrow checker on ETL in exchange for that type. I bet
those weeks are worse than the contract, so I recommend TypeScript. That bet is the
60%.

---

## 8. Reproducing

```sh
cd ~/projects/notthott
DB=wow-sync/databases/recipes/wow-forever-db/wow_read.db

# P1 python
python3 -c "import sqlite3;c=sqlite3.connect('file:'+'$DB'+'?mode=ro',uri=True);\
print(sqlite3.sqlite_version, c.execute(\"select sqlite_compileoption_used('ENABLE_FTS5')\").fetchone(),\
c.execute(\"select count(*) from items_fts where items_fts match 'thunder'\").fetchone())"

# P2 node
node -e "const {DatabaseSync}=require('node:sqlite');const d=new DatabaseSync('$DB',{readOnly:true});\
console.log(d.prepare(\"select sqlite_version() v, sqlite_compileoption_used('ENABLE_FTS5') f\").get(),\
d.prepare(\"select count(*) c from items_fts where items_fts match 'thunder'\").get())"

# P6 importer size, P7 gates
find wow-sync/router wow-sync/databases -name '*.py' -not -path '*/polestar/*' -not -path '*/vendor/*' | xargs wc -l | tail -1
ls testing/*.py | wc -l
```

The Rust and Go probes are throwaway crates (a `main` that opens the read model
read-only and runs the trigram query); they are not committed, per the card's
"no code". P3 and P4/P4b record their build times and outputs.

---

## 9. Open questions

1. **Does the importer move into the new repo, or stay in the old one behind the
   contract?** This doc assumes it stays (the founding doc keeps the data layer,
   R3). If it moves, C5 stops being a cost and Python's win condition returns.
2. **What does "2-3 modules" (R5) mean for language boundaries?** One language per
   module is a defensible reading; one language for the tree is not what R5 says.
3. **Pagefind: binary or npm dependency?** The stdlib-only rule dies with the
   harness, but "dependency" needs a new definition in the new tree, and Pagefind
   is the first thing to test that definition against.
4. **Does the owner accept Node as a host runtime?** It is installed (P8) and
   "1.0 self-hosts on this PC" (R4), but a Node runtime is a standing `npm`
   surface, which is a supply-chain decision this doc does not make.

---

## 10. References

- **R1** `docs/decisions/2026-12-13-reboot-founding-intent.md:47-51` — pipeline
  language undecided; the four named criteria; TS/Rust/Go on the same sheet.
- **R2** same:20-21 — determinism everywhere, byte-comparable goldens, "the
  product's soul".
- **R3** same:10-11, 24-25 — every answer carries a source and an age; the data
  layer and the importer's provenance rules survive.
- **R4** same:40-42 — static-generated site, Pagefind-style client search, 1.0
  self-hosts on this PC.
- **R5** same:43 — 2-3 modules (site / data / addon), contracts where data crosses.
- **R6** same:31-36 — what dies: `http.server`, stdlib-only, the server-rendered
  view layer; `wow-leveling` is vendored luggage.
- **R7** `wow-sync/router/scripts/wow_read_build.py:1540-1544` — the five
  `fts5(name, tokenize='trigram', content='')` virtual tables.
- **R8** measured schema: `wow_read.db` — `r_items`/`r_quests`/`r_npcs` carry
  `source_db, source_table, source_id, built_at`; `read_model_meta` carries
  `built_at, source_sha256, source_mtime, counts, build`. Query in §8.
- **R9** `testing/site_gates.py:6-9`, `:688` — the contentless-FTS trap and the
  `search-join` assertion against the real query.
- **R10** `testing/import_stress.py:1-15` — the importer's rules as a testable
  contract.
- **R11** `testing/provenance_gate.py:1-20` — one build id, four independent places
  must agree.
- **R12** `check_product.sh:1-10, 53-60` — one product-checks entry point; every
  product-honesty gate runs in subprocess.
- **R16** <https://nodejs.org/api/sqlite.html> — `node:sqlite` added v22.5.0,
  Stability 1.2 (release candidate) as of v25.7; type-conversion table.
- **R17** <https://docs.python.org/3/library/sqlite3.html> — `sqlite3` is an
  optional module requiring a third-party SQLite library.
- **R18** <https://docs.rs/rusqlite/latest/rusqlite/> and
  <https://docs.rs/crate/rusqlite/latest/features> — `query_row` mapping into a
  struct; the `bundled` / `bundled-full` feature flags.
- **R19** `github.com/mattn/go-sqlite3` README lines 80-83, 181-199 — cgo and gcc
  required; `sqlite_fts5` is an opt-in build tag, not a default.
- **R20** <https://go.dev/ref/spec> — "The iteration order over maps is not
  specified and is not guaranteed to be the same from one iteration to the next";
  the zero-value rules.
- **R21** <https://doc.rust-lang.org/std/collections/struct.HashMap.html> — "The
  algorithm is randomly seeded".
- **R22** <https://docs.python.org/3/using/cmdline.html#envvar-PYTHONHASHSEED> —
  hash randomisation is on by default; the seed covers `str`/`bytes` hashes.
- **R23** <https://pagefind.app/docs/> — runs after the generator, any static
  HTML, `npx`/`pip`/binary wrappers, no server component.
- **R24** npm registry, last month 2026-11-13 → 2026-12-12: `astro`
  54,787,332 · `pagefind` 19,287,767 · `better-sqlite3` 74,232,564 ·
  `@11ty/eleventy` 1,286,419.
- **R25** pypistats, last month: `pelican` 46,476 · `sphinx` 19,634,944 ·
  `pagefind` (pypi wrapper) 301,047.
- **R26** GitHub, 2026-12-13: `withastro/astro` 64,650 · `gohugoio/hugo` 90,713 ·
  `getzola/zola` 17,666 · `getpelican/pelican` 13,390 · `pagefind/pagefind` 5,622
  (all pushed within the last week).
- **R27** <https://gohugo.io/content-management/data-sources/> — data sources are
  local and remote CSV/JSON/TOML/YAML/XML.
- **R28** <https://www.getzola.org/documentation/templates/overview/> — Tera
  templates, `load_data` from files, remote requests cached per URL.
- **R29** <https://docs.astro.build/en/guides/data-fetching/> — data loading runs
  at build time, top-level `await`, dynamic routes over CMS or API data.
- **R30** host toolchains measured 2026-12-13: python 3.14.9, node v24.19.0,
  cargo/rustc 1.97.1, go 1.27.1, gcc 15.3.0; `hugo` and `zola` absent.
