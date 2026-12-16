# The read-model seam contract

Date: 2026-12-13
Status: binding on the new tree's data consumer. Written from the old tree at
`main @ 972c901b`; no code changes.
Card: `t_4c31f153`. Base intent:
`docs/decisions/2026-12-13-reboot-founding-intent.md` §"What survives" (the data
layer) and §"What the new thing is"; measurements and citations from
`docs/decisions/archive/2026-12-13-pipeline-language-bakeoff.md` §2 and §8.

This document is the old tree's final gift: the interface the new tree consumes,
written down, so that the new tree reads a contract instead of re-deriving one
from the source. It is language-neutral by design. Every statement below is
either a measured output (dated, reproducible with §9) or a rule the producer's
own code enforces; nothing here is a convention some earlier reader remembered.

## 0. What this is the seam between

| side | who | what it writes | where it lives |
|---|---|---|---|
| **producer** | `wow-sync/router/scripts/wow_read_build.py` (Python) | `wow_read.db`, one file, replaced atomically | here now; travels to the new tree's data module — see §0 |
| **producer** | `wow-sync/router/scripts/wow_character_sync.py` (Python) | `wow-character/<slug>/`, `wow-sync/router/characters.json`, `wow-sync/state/*.json` | same |
| **consumer** | the new tree (language per the bake-off) | pages, indexes, tooltips | the new tree |

The contract does not care which repository the producer sits in, and the owner
has already ruled that it will not sit here: *"The importer is absorbed early,
not last… as soon as the new tree has its data module, the Python importer moves
in **as a move, not a rewrite**"* (founding intent, owner ruling 2026-12-13).
The move changes the boundary's *address*, not its *terms* — which is the reason
this document is written language-neutral and path-free (§0).

Paths are not in this contract. `wow-sync/databases/recipes/wow-forever-db/db_paths.py`
is the single source of truth for them (`READ_DEFAULT`, `KB_DEFAULT`, with
`WOW_READ_DB` / `WOW_KB_TARGET` overrides). A consumer that hardcodes a path has
already broken: the tree moved, and `read_model_meta.source_db` still says
`/home/<owner>/notthott/wow-sync/databases/recipes/wow-forever-db/wow_forever.db`
while that directory no longer exists on this host (measured: `ls` on it answers
`No such file or directory`). That value is a fingerprint of the write, not a
route.

---

## 1. The file

```
wow-sync/databases/recipes/wow-forever-db/wow_read.db
17,473,536 bytes · sha256 2f6e4016e4de307513afc340d87144446586a885936c86711d359ba6e6a2afa4
mtime 2026-12-11 02:15 local · integrity_check ok
pragma journal_mode=delete · page_size=4096 · user_version=0 · application_id=0
read as sqlite 3.53.1 with ENABLE_FTS5=1
```

**R1.** Open it `read-only` (`sqlite3.connect("file:…?mode=ro", uri=True)` or the
equivalent). The consumer never writes, and a write attempt is a defect to
report, not to work around.

**R2.** Identify the file by its content, never by size, mtime or path. Read
`read_model_meta` first (§5). The build stamp is `read_model_meta.built_at`, and
it is not the file's mtime: measured here, meta says `2026-12-09T07:26:36Z` while
the file's mtime is `2026-12-11T02:15Z`, because the file is written to a
temporary name and `os.replace`d into position.

**R3.** Do not assume WAL, and do not assume a second connection sees a
concurrent build. The builder writes a temp file and renames it; a reader that
holds the file open holds the old inode, which is safe, and a reader that opens
by path gets the whole new model or the whole old one, never a half.

---

## 2. The tables

Measured row counts are from the shipped file; they are evidence of shape, not
values a consumer may pin.

### 2.1 Tables carrying answers

| table | columns (type) | rows | provenance columns |
|---|---|---|---|
| `r_items` | `id` INTEGER PK, `name` TEXT, `item_class` TEXT, `quality` INTEGER, `sell_price_copper` INTEGER, `starts_quest` INTEGER, `wowhead` TEXT, `source_db` TEXT, `source_table` TEXT, `source_id` INTEGER, `built_at` TEXT, `max_durability` INTEGER | 32,011 | `source_db`, `source_table`, `source_id`, `built_at` |

`wowhead_forever_page` (t_450225fc) was RETIRED by the owner's citation ruling of 2026-12-14 (§2 of `2026-12-14-owner-directives-late.md`, card t_0f5749e6): no item page renders a Wowhead citation at all — the coverage input, its join and the column are gone, and a model that still carries the column is migrated by the builder (dropped in place, view rebuilt). The KB's own `wowhead` URL column stays in the table — the KB records it, the policy (Tier 4: citation only) allows recording it — but the renderer no longer emits it and the page gates refuse any wowhead.com reference that appears on an item page.
| `r_quests` | `id` INTEGER PK, `name`, `quest_level`, `required_level`, `faction`, `zone`, `start_npc`, `end_npc`, `wowhead`, `source_db`, `source_table`, `source_id`, `built_at`, `start_where`, `end_where` | 6,142 | `source_db`, `source_table`, `source_id`, `built_at` |
| `r_npcs` | `id` INTEGER PK, `name`, `zone`, `faction`, `source_db`, `source_table`, `source_id`, `built_at` | 10,118 | `source_db`, `source_table`, `source_id`, `built_at` |
| `r_spells` | `id` INTEGER PK, `name`, `subtext`, `category_name`, `built_at` | 32,498 | `built_at` only |
| `r_sets` | `id` INTEGER PK, `name`, `profession`, `pieces`, `built_at` | 545 | `built_at` only |
| `r_zones` | `area_id` INTEGER PK, `name` TEXT NOT NULL, `parent_area_id`, `continent_id`, `built_at` | 1,404 | `built_at` only |
| `r_quest_detail` | `quest_id` INTEGER PK, `xp`, `repeatable`, `objective_text`, `required_items`, `reputation`, `pre`, `next`, `source` TEXT, `built_at`, `description`, `completion_text`, `flags`, `provided_items`, `client_build` TEXT, `stale` TEXT, `facts_source` TEXT | 6,268 | `source`, `built_at` (+ `client_build`, `facts_source`, `stale` — see §4.4) |
| `r_quest_objectives` | `quest_id`, `ordinal`, `kind`, `target_id`, `target_name`, `count`, `text`, `built_at`, PK(`quest_id`,`ordinal`) | 6,192 | `built_at` only |
| `r_quest_rewards` | `quest_id`, `item_id`, `name`, `effect`, `built_at`, PK(`quest_id`,`item_id`) | 2,947 | `built_at` only |
| `item_source_overlay` | `item_id`, `kind`, `source_kind`, `source_id`, `name`, `zone`, `min_level`, `max_level`, `extra`, `chance`, `dataset`, `dataset_version`, `dataset_release`, `dataset_commit`, `source_file`, `source_sha256`, `built_at`, PK(`item_id`,`source_kind`,`source_id`) | 3,183 | a **dataset** stamp, not the `r_*` shape — see §4.3 |
| `r_recipes` | `spell_id` INTEGER PK, `name` TEXT, `profession` TEXT, `skill_tier` INTEGER, `required_skill` INTEGER, `skill_source` TEXT, `tool` TEXT, `cooldown` TEXT, `cooldown_ms` INTEGER, `cooldown_source` TEXT, `output_item_id` INTEGER, `output_item_name` TEXT, `output_count` INTEGER, `trivial_low` INTEGER, `trivial_high` INTEGER, `reagent_count` INTEGER, `source` TEXT, `build` TEXT, `generated_at` TEXT, `built_at` TEXT | 2,349 | `built_at`, plus the KB row's own `source`/`build`/`generated_at` copied verbatim — see §4.2 (added `schema_version` 2, 2026-12-14) |
| `r_recipe_reagents` | `spell_id` INTEGER, `slot` INTEGER, `item_id` INTEGER, `item_name` TEXT, `count` INTEGER, `built_at` TEXT, PK(`spell_id`,`slot`) | 8,041 | `built_at` only (added `schema_version` 2, 2026-12-14) |

Three things in that table are traps, and each is measured, not inferred:

- **`item_sources` is not in the read model.** The card that produced this
  document named it; the read model's table is `item_source_overlay`.
  `item_sources` is a table in the KB (`wow_forever.db`), reachable only through
  the builder. A consumer looking for `item_sources` in `wow_read.db` will find
  nothing and should trust that finding over any document that says otherwise.
- **`r_quest_detail` is not a subset of `r_quests`.** 6,268 rows against 6,142
  quests; 126 `quest_id`s exist in the detail table and not in `r_quests`. That
  number equals `read_model_meta.quests_json_placeholders` (`126`), which is the
  reason. A left join from detail to quests silently drops them; state the drop
  or pick the join direction deliberately.
- **Most columns are nullable in the DDL and most are NULL in fact.** In
  `r_items`, 7,500 of 32,011 rows have a NULL `name`, `quality` and
  `sell_price_copper`; in `r_quests`, 477 have no `zone`, 2,277 no `start_where`,
  2,075 no `end_where`. A consumer that formats a NULL as `0` invents a fact.
  Nullable-and-null is the schema's way of saying "the source did not carry it".

### 2.2 Metadata, indexes, views, FTS

| object | shape |
|---|---|
| `read_model_meta` | `key` TEXT PK, `value` TEXT NOT NULL — 40 rows of key/value, see §5 |
| `items_fts`, `quests_fts`, `npcs_fts`, `spells_fts`, `sets_fts` | `CREATE VIRTUAL TABLE … USING fts5(name, tokenize='trigram', content='')` — **contentless**, see §3 |
| `v_items`, `v_quests`, `v_npcs` | `SELECT` projections of the three `r_*` tables, same columns, same stamps; a convenience, not a second contract |
| `ix_r_items_class`, `ix_r_quests_zone`, `ix_r_npcs_zone`, `ix_r_zones_name`, `ix_item_source_overlay_item`, `ix_r_recipes_output`, `ix_r_recipes_profession`, `ix_r_recipe_reagents_item` | ordinary indexes; a consumer may rely on the tables, never on a query plan |

The `_fts_config`, `_fts_data`, `_fts_docsize` and `_fts_idx` tables are FTS5's
own storage. **R4.** Never read or write them; they are not an API.

---

## 3. The contentless-FTS rule

The five full-text indexes are declared `content=''`. They store the inverted
index and nothing else, so **a column selected from the FTS table itself is
`NULL`**, and a `MATCH` returns only rowids. Measured on the shipped file:

```sql
-- returns rowids only; name is NULL
SELECT name, rowid FROM items_fts WHERE items_fts MATCH 'thunder' LIMIT 3;
--   (NULL, 192)  (NULL, 744)  (NULL, 1262)

-- the query a consumer actually needs
SELECT i.name FROM items_fts f JOIN r_items i ON i.id = f.rowid
 WHERE f.items_fts MATCH 'thunder' LIMIT 3;
--   'Martin Thunder'  "Thunderbrew's Boot Flask"  'Keg of Thunderbrew'
```

**R5.** Every FTS hit is resolved with `JOIN <r_table> ON <r_table>.id = <table>_fts.rowid`.
`rowid == primary key id` is a producer invariant, verified for all five indexes
in the shipped file: the row count and the count of rows joining to their `id`
are equal for each (32,011 / 6,142 / 10,118 / 32,498 / 545). The producer inserts
with `insert into <t>_fts(rowid, name) values (?,?)` using the row's id, so the
mapping is by construction, not by luck.

**R6.** Never show a bare FTS row. The old tree gates this twice:
`testing/site_gates.py` case `search-join` asserts a known term returns names,
and case `search-trap` asserts the fixture really does return `NULL` without the
rowid join, so `search-join` cannot pass on an empty table.

**R7. FTS5 must be present in the consumer's runtime, and its absence is silent.**
The bake-off measured this (P4): Go's default `mattn/go-sqlite3` build reports
`ENABLE_FTS5=0` and the same query returns **0 rows with no error**. A consumer
must distinguish "no such name" from "this runtime cannot search". The cheap
check is at start-up, once: `SELECT sqlite_compileoption_used('ENABLE_FTS5')`
must be `1`, and a build that says `0` fails loudly instead of serving blanks.

**R8. Trigram semantics, measured.** The tokenizer is `trigram`, so:

| term | hits | why |
|---|---|---|
| `thunder` | 65 | ≥3 characters |
| `THUNDER` | 65 | case-insensitive |
| `hunder` | 65 | substring, not prefix |
| `under` | 121 | substring |
| `thu` | 98 | exactly 3 characters: the floor |
| `th` | 0 | **two characters: 0 rows, no error** |

The existing consumer encodes the floor as `MIN_TERM = 3` (`wow-site/search.py:20`)
and refuses shorter terms before querying. A new consumer that offers a
two-character search ships a feature that always answers "nothing found".

**R9. A user term is not a query.** Raw `'` is an FTS5 syntax error, not a
literal: `… MATCH "Thunderbrew's"` raises `fts5: syntax error near "'"`. The
reference implementation wraps the term in a quoted phrase and doubles embedded
quotes (`_phrase`, `wow-site/search.py:535`), and treats a residual
`sqlite3.OperationalError` as an empty result rather than a 500 (`_rows`,
`wow-site/search.py:549`).

---

## 4. The provenance stamps

Every number on a page is supposed to carry a source and an age. In this schema
that sentence is spelled by columns, and the spelling differs table by table.
The card that produced this document said "provenance columns, every read-model
row: `source_db`, `source_table`, `source_id`, `built_at`". Measured, that is
true of three tables and false of six. The contract is the measured shape.

### 4.1 What an `r_*` row stamp asserts

`source_db`, `source_table`, `source_id`, `built_at` on `r_items`, `r_quests`
and `r_npcs` assert, in order:

- **`source_db` is a filename, not a path, and it names the *producing* source
  file — not always the KB.** Measured on the shipped model: all 32,011
  `r_items` rows and all 10,118 `r_npcs` rows say `wow_forever.db`
  (`wow_read_build.py:1569`, `:1586`); `r_quests` splits — `wow_forever.db`
  4,244 rows (`:1579`) and `quests.json` 1,898 rows (`:945`), the
  pfquest/questie-forever merge the KB never held, whose builder comment says
  exactly that at `:54-58`. `read_model_meta.quests_by_source` reports the same
  split (§5.1); a consumer that needs the count asks it rather than inferring
  from this column. The KB file's own lineage is `read_model_meta.source_db`
  (§5); `quests.json`'s is `read_model_meta.quests_json_sha256`.
- **`source_table` is the producer's table or key name**, one of `items`,
  `quests`, `npcs`. For the 1,898 merged quests it is `quests`, the merge's own
  key — the row never passed through a KB table of that name. It is not a join,
  a CSV or a hotfix label.
- **`source_id` is that row's primary key in the producer.** For these three
  tables it equals `id` today (for the merged quests, the merge's own quest id);
  a consumer must not generalize that to other tables
  (`item_source_overlay.source_id` is a *creature or object* id, not an item id).
- **`built_at` is as of when the input state was last produced**, ISO-8601 UTC
  with a `Z`: the max mtime over the build group's declared inputs
  (`GROUP_INPUTS` in `wow_read_build.py`), the input's own recorded time —
  inherited, never sampled from a build clock (the importer stamp ruling,
  `docs/decisions/archive/2026-12-13-importer-built-at-ruling.md`). A fact whose source
  data was last produced a year ago carries that year's `built_at`, and two
  rebuilds over an unchanged tree stamp identically.

Completeness measured: all 32,011 / 6,142 / 10,118 rows carry all four columns
non-NULL. The DDL does not enforce that (no `NOT NULL`); the practice does. A
consumer may treat the stamp as present, and must still refuse to render a
number whose stamp is empty rather than printing an age of zero.

### 4.2 The `built_at`-only tables

`r_spells`, `r_sets`, `r_zones`, `r_quest_objectives` and `r_quest_rewards`
carry `built_at` and **no source identity at all**. That is not a gap in the
data; it is the shape of a KB-only table. Their source is the KB's `db2_*`
tables by construction (`wow_read_build.py:1595-1631`), and the KB's own build is
`read_model_meta.build`. **R10.** A consumer that renders one of these numbers
attributes it to `read_model_meta.build`, and never invents a per-row source.

`r_zones` is a special case: it is built from the KB's map tables and prefixed
`r_` for symmetry, but its primary key is `area_id`, not `id`.

Since `schema_version` `"2"` (2026-12-14), the recipes group's `r_recipes` and
`r_recipe_reagents` follow this same shape — `built_at` per row, source the KB
by construction, attribution to `read_model_meta.build` (R10) — with one
addition: the KB's recipe rows carry their own per-row provenance (`source`,
`build`, `generated_at`, plus `skill_source`/`cooldown_source`), which the
builder copies verbatim instead of discarding. A consumer renders those
columns as the KB row's own lineage and never substitutes one of them for the
meta's `build`; the recipe's `spell_id` is the teaching spell's id, so "who
learns it" joins `r_spells` on the same number, and "what it costs" is the
recipe's `r_recipe_reagents` rows. The site's `/spell/<id>/` pages are the
reference consumer: each recipe block carries the row lineage as
`data-lineage-source` / `data-lineage-build` / `data-lineage-generated-at`
verbatim, while the page's build chip stays `read_model_meta.build`, and the
fields themselves are stamped `data-source="kb"` (the KB by construction).

### 4.3 The overlay's dataset stamp

`item_source_overlay` is the one table whose stamp is a **dataset pin**, not a
KB pointer: `dataset`, `dataset_version`, `dataset_release`, `dataset_commit`,
`source_file`, `source_sha256`, and `built_at` per row. Measured, all 3,183 rows
carry `built_at` and `source_sha256` non-NULL. It asserts: these drop/object
rows came from *that file at that commit*, and the sha256 is the file's.

`kind` is the page vocabulary (`drop`, `object`) and `source_kind` the dataset's
(`npc`, `object`). Measured distribution: `drop`/`npc` 2,846 rows,
`object`/`object` 337 rows. The DDL's comment also names `container`; no row
uses it in this build. **R11.** A consumer maps `source_kind` → a page route and
never the reverse, and treats an unrecognised `source_kind` as an absence with a
name, not as a crash.

### 4.4 The three columns that are all NULL

`r_quest_detail.client_build`, `.facts_source` and `.stale` are declared, and in
the shipped model **every one of the 6,268 rows is NULL** for all three. Their
meaning (a ranked source named as `client/<build>`, `snapshot/<build>` or
`server/<dump file>`, with `client_build` set only for the first two) is a merge
that has not happened in this build. `r_quest_detail.source` is populated for
every row and is a JSON array of source names — measured, the six distinct
values are `["pfquest","questie-forever"]` (4,126 rows),
`["questie-forever"]` (1,760), `["pfquest"]` (181),
`["pfquest","polestar-correction","questie-forever"]` (126),
`["polestar-correction","questie-forever"]` (74), and
`["polestar-correction","questie-forever","webdb:xp-chain"]` (1) — 6,268
rows in all. The vocabulary is open: `webdb:xp-chain` is a source name a
consumer will meet and nothing in the schema enumerates it.

**R12.** A consumer MUST NOT render an empty `client_build` as a build claim.
An empty string means "this merge did not run", and the honest page says the
attribution is unrecorded, or says nothing. The old tree's own reader does exactly
that (`wow-site/view.py:305` renders "an unrecorded build" for an empty value).

### 4.5 What a consumer may do with an unstamped read

The producer never writes a row it cannot stamp — the builder stamps every row
in the same `INSERT` — so "a row with no `built_at`" is not a state the pipeline
produces. It is a state a *different* writer produces, or a hand-edited file, or
a build that died between `CREATE` and `COMMIT` (it cannot: the rename is atomic).

**R13.** The consumer's rule for an unstamped or unreadable stamp:

- **Missing `read_model_meta` row or empty `built_at`** → the read model is not
  a built artifact. Refuse to render, name the file you opened, and do not fall
  back to a fresh-looking page. This is the exact defect
  `wow-sync/router/scripts/read_model_status.py` exists to catch: it was written
  after a 0-byte stub answered "no rows" to a real question and cost an hourly
  Wowhead quota proving otherwise.
- **A stamp present but implausible** (a `built_at` in the future, a `build` that
  is not the pinned build) → render the stamp verbatim and name the mismatch;
  never silently substitute a known-good value.
- **A row whose stamp columns are empty where §4.1 says they are populated** →
  the file has been written by something other than the builder. Treat the whole
  file as untrusted, not just that row.

There is no signature on this file and this contract does not pretend there is.
The stamp detects a non-builder write by shape, not by cryptography, and the
honest limit is written down the same way the vault stamp's is (§6.4).

---

## 5. `read_model_meta`

One table, `key`/`value`, both TEXT, `key` unique, 40 rows in the shipped model.
It is a **key/value store, not a one-row table with columns.** The bake-off's R8
says it "carries `built_at`, `source_sha256`, `source_mtime`, `counts`, `build`"
— true of *keys*, and a consumer that writes `SELECT built_at FROM read_model_meta`
gets an error, not a value.

### 5.1 The keys a consumer reads

| key | measured value | semantics |
|---|---|---|
| `built_at` | `2026-12-09T07:26:36Z` | as of when the input state was last produced (the max mtime over the rebuilt groups' declared inputs, UTC, `Z`). Stamp ruling 2026-12-13: input-derived, not a build clock — a rebuild over an unchanged tree restamps the same value, so the key is deterministic across rebuilds |
| `build` | `1.60.1.71139` | the **game/KB build id**. Copied from the KB's `meta.build` (`wow_read_build.py:1665`), which equals `client_items.sqlite3` `meta.build` and the client-tables directory name — the "one build id" `testing/provenance_gate.py` holds four independent places to |
| `client_build` | `` (empty) | the game-client chip. Empty in this model: the client-facts merge has not run. Read it, expect empty, never render it as a claim |
| `source_db` | `/home/<owner>/notthott/wow-sync/databases/recipes/wow-forever-db/wow_forever.db` | which KB file was read — a **literal path from the building host**, kept as provenance of the write and never as a route. It is already stale if the tree moved |
| `source_sha256` | `2c963ae4cb462c42…` | the KB file's digest: the content half of the source pin |
| `source_mtime` | `1796407624.985253` | the KB file's mtime, POSIX seconds as a string: the cheap half. The builder re-builds when either half disagrees (`:1469-1483`) |
| `counts` | `{"items":32011,"npcs":10118,"objectives":6192,"quests":6142,"rewards":2947,"sets":545,"spells":32498,"zones":1404}` | JSON, sorted keys. **Not a complete inventory** — see R14 |
| `rebuilt_tables` | `["items","npcs","quests","sets","spells"]` | JSON array of the groups this build wrote. The only key that tells a partial rebuild from a full one — see R15 |
| `quests_by_source` | `{"quests.json":1898,"wow_forever.db":4244}` | how the 6,142 quests split by producing source |
| `hotfix_stale` | a JSON object with `cache` and `rebuild` | the hotfix sweep's own ledger. **Volatile**: `docs/data-contract.md` names `built_at`, `objectives_checked_at` and `hotfix_stale` as the three keys a content pin must drop, because the sweep writes between builds |

### 5.2 R14 — `counts` is not a census

`counts` has keys for `items`, `npcs`, `objectives`, `quests`, `rewards`,
`spells`, `sets`, `zones`. It has **no key** for `r_quest_detail`,
`item_source_overlay` or any FTS index. A consumer that reports "the model holds
N things" from `counts` alone under-reports. The complete inventory is
`SELECT count(*)` per table; `counts` is a build-time summary that the builder
computes at `wow_read_build.py:1650`.

### 5.3 R15 — a partial rebuild is a different file, honestly labelled

The builder rebuilds by group (`--tables items|quests|npcs|spells|sets|recipes`), because
"a hotfix changes one table, not the model: rebuilding all of it would refresh
rows nobody's evidence moved and restamp them as if it had"
(`wow_read_build.py:1231`). Measured, by rebuilding `--tables items` into a copy of
the shipped file:

| observation | value after the items-only rebuild |
|---|---|
| `r_items.built_at` | `2026-12-13T21:08:59Z` (restamped) |
| `r_quests`, `r_npcs`, `r_spells`, `r_sets` `.built_at` | `2026-12-09T07:26:36Z` (unchanged, correctly) |
| `read_model_meta.built_at` | `2026-12-13T21:08:59Z` (the new build) |
| `read_model_meta.rebuilt_tables` | `["items"]` |
| `read_model_meta.counts.zones` | **`0`** — the zones count is only recomputed when the quests group runs |
| `item_source_overlay` | 3,183 rows, restamped with the new `built_at` — the overlay belongs to the items group (`wow_read_build.py:1645-1648`), so an items-only rebuild **rebuilds** it |

So `read_model_meta.built_at` is **not** the age of every row in the file. It
is the newest of the rebuilt groups' input stamps — and since the stamp ruling
(2026-12-13) that means the input state's own time, not the build moment: an
items-only rebuild over unchanged inputs rewrites the value it already carried.

The overlay is the one table a reader can meet empty and misread, so its rule is
stated by measurement rather than by group membership. It is scoped from the
polestar `quests.json` dataset, not from `r_quests`, and it empties only when
that file is not resolvable (`wow_read_build.py:1127-1129`), under any
`--tables`:

- Measured, this tree with `quests.json` resolvable, `--tables items`:
  `item_source_overlay` 3,183 rows, `item_source_overlay_items` 1,038,
  `item_source_overlay_scope` 2,287, `item_source_overlay_absent` `''`.
- Measured, same command and same head, `NOTTHOTT_HOME` pointed at a tree where
  `quests.json` is absent: 0 rows, `item_source_overlay_absent` =
  `"no quest merge, so no objective set to scope the overlay to"`,
  `item_source_overlay_rows` = `"0"`.

`quests.json` is gitignored local data (`.gitignore:62`), so no checkout arrives
with it: a fresh clone or a CI tree always takes the second shape. That is why
the absence key exists — it is the only honest answer in a tree without the
dataset, and it is the answer the new tree must be able to render.

**R15a.** A consumer that renders an age per row reads the row's own `built_at`.
**R15b.** A consumer that claims coverage of `item_source_overlay` reads
`item_source_overlay_absent` and `item_source_overlay_rows` from the build it
opened; an empty overlay is an absence with a name, never zero sources. The
keys are only rewritten when the items group runs, so after a quests-only
rebuild they — and the overlay rows — still describe the last items build
(measured: `--tables quests` leaves 3,183 overlay rows and
`item_source_overlay_rows = "3183"`). **R15c.** A consumer that
reports "zones: 0" from `counts.zones` after a quests-less rebuild reports a
falsehood. `rebuilt_tables` is the key that says which counts to trust.

A missing overlay dataset is not silent — the builder prints
`WOW_READ_OVERLAY absent: …` and writes the reason into the meta key — but it is
not *refused* either: every other table still builds. That is the honest shape
of the old tree and the new tree must consume it as such: absence with a name,
never as zero.

### 5.4 schema version (the gap the 2026-12-13 ruling closed)

**Historical finding, now answered.** The model this contract first measured
had no schema version key: 40 keys, no `schema`, no `schema_version`, and this
section called that "the single biggest gap in the seam". The importer stamp
ruling (`docs/decisions/archive/2026-12-13-importer-built-at-ruling.md`, Ruling 2)
answered it in the same PR that changed the stamps: the builder now writes
`schema_version = "1"` into `read_model_meta`, and bumps it when a table or
the FTS shape changes. The two probes below remain as the *backup* checks —
for a model built before the key existed, and because a key is only as honest
as the producer that bumps it:

1. **The tables and columns it needs exist** — `SELECT name FROM sqlite_master`,
   and a `PRAGMA table_info(<t>)` per table it reads. Cheap, exact, and it fails
   with a name instead of a `no such column` traceback.
2. **The FTS indexes are the contentless shape this contract describes** — the
   `sql` column of `sqlite_master` for each `*_fts` table still shows
   `content=''`. A producer that ever moves to a stored-content index changes
   every query in §3, and this is the check that notices.

A consumer that skips both *and* never reads `schema_version` is a consumer
that will one day read a rebuilt model as if it were the old one, which is the
exact class of silence the old tree spent 54 gates on.

---

## 6. The importer's process contract

The file-level shape of `wow-character/` is **already written** and is not
restated here: `wow-character/STATE-CONTRACT.md` (folder, slug, file set, quest
document, freshness, the vault stamp) and `wow-character/router/notthott/DUMP-FORMAT.md`
(the dump's own schema) are those contracts. What is not written down anywhere
except in `testing/import_stress.py`'s code is the **process** contract — what a
caller may rely on from outside the process. Measured below by running the
importer on synthetic dumps into a sandbox `--root`.

### 6.1 Exit codes, by name

| rc | name | stdout | stderr | means |
|---|---|---|---|---|
| `0` | ok | one JSON manifest, `ok: true` | notes only (e.g. an absent quest DB) | every character wrote, roster consistent, hashes agree |
| `0` | unchanged | `unchanged: <dump> matches last import hash; use --force to re-run` — **not JSON** | — | the dump's sha256 equals the last clean import's and no folder is missing; nothing was written |
| `1` | refused-by-character | one JSON manifest, `ok: false`, `characters[].mode == "failed"` with a named `error` | notes | the dump parsed and something inside it failed: a slug collision, a reserved folder, a folder owned by another character, a write error, an inconsistent roster. **Other characters still imported.** |
| `2` | refused-by-dump | **empty** | `ERROR <code>: <detail>` | the dump was refused before anything was written |

Measured for each shape: a clean import returned `0` with `ok: true`; a
second identical run returned `0` with the `unchanged:` line and no manifest; two
characters resolving to one slug returned `1` with both entries `mode: failed`,
`error: "slug collides with …"`, zero folders written and **no hash cache**; a
truncated dump returned `2` with empty stdout and
`ERROR dump_unparseable: <path>: unterminated table at line 1`.

The seven dump refusal codes (`dump_codes`, `wow_character_sync.py:140`):
`dump_too_large`, `dump_too_many_characters`, `dump_too_deep`, `dump_too_slow`,
`dump_unparseable`, `dump_not_a_table`, `dump_no_characters`. The caps behind
them: 16 MiB, 200 characters, depth 64, 750,000 nodes, 500,000 entries, 30 s.

**R16.** A consumer reads **stdout as JSON, and only stdout**. A non-JSON stdout is
`0`/unchanged, not an error. A `2` has no manifest at all, so a caller that
parses stdout unconditionally reports a null-pointer where the truth is a named
refusal on stderr.

**R17.** A `1` is not "the import failed". It is per-character: read
`characters[].mode` and `characters[].error`, and never delete a folder on the
strength of `ok: false`.

### 6.2 One folder per character

`wow-character/<slug>/`, slug = lowercased, ASCII-folded `first-last`, owned by
the importer; reserved slugs `router`, `notthott`, `templates`. Roster is
`wow-sync/router/characters.json` with `count` and one row per character.
Details, files and freshness are `STATE-CONTRACT.md`'s; **R18.** nothing in this
seam duplicates them, and a new tree that reads a folder must read that contract
before asserting what a file means.

### 6.3 The manifest stamp is the ledger

A clean full import stamps the vault: `wow-character/.vault-manifest.json`,
`schema: notthott-vault-stamp/1`, with one entry per capture file the vault
holds — `bytes`, `sha256`, `imported_at`, `source {kind, name, sha256}` (the raw
dump it derived from) and `written_by_importer`.

The invariant that `testing/import_stress.py` asserts, and that this contract
makes binding: **`manifest.vault_stamp.captures` equals the number of entries in
the ledger, and the ledger is non-empty.** It is an equality against the ledger,
never a pinned constant — captures accumulate with play.

Measured with the checked-in fixture
(`testing/fixtures/dumps/Notthott-fixture.lua`, two characters): a clean import
produced `vault_stamp.captures: 6` and a ledger with six entries — the
per-character capture documents (`*-completed-quests.json`, `*-exploration.json`,
`*-reputations.json`) and not the armory mirror or the state report, which the
stamp does not cover. `--verify-vault-stamp --vault <dir>` returned `ok: true`,
`captures: 6` / rc `0`; after a non-importer rewrite of one capture (valid JSON,
one extra key) it returned `ok: false` / rc `1` with the problem named — *"sha256
… is not the stamped … — a non-importer wrote this capture since the stamp (or
the stamp is stale); re-run the importer to restamp, or treat the file as
untrusted"*; re-running the importer restamped and the verdict returned to `0`.
§9 is that recipe, command for command.

**R19.** A consumer that reads character state as evidence verifies the ledger
first and refuses an unstamped or moved capture by name. **R20.** A failed import
writes no hash cache and no stamp — so the next run retries. A consumer that sees
a stale ledger plus a fresh `built_at` is looking at a half-run, and says so.

### 6.4 The honest limit

The stamp detects every non-importer write on this machine — a partial dump, a
tool bug, an edit. It does not defend against a tamperer who rewrites the ledger
too; external anchoring is deliberately out of scope. This contract does not
upgrade that claim.

### 6.5 What the process contract does not cover

`--dry-run` writes nothing and is the safe way to ask "does this dump parse".
`--char <name>` narrows a run and, matching nothing, exits `2`. `--armory` and
`--roster` are separate entry points with their own shapes; they are not part of
this seam.

---

## 7. What is explicitly NOT in this contract

Stated so a reviewer can refuse a consumer that asks for more than the seam
promises. Each of these is a real answer owned somewhere else:

- **Wallet gold, character wealth, any per-character number as a product fact.**
  Character state is local-only sample data (`STATE-CONTRACT.md`
  §"The state is local-only"). The seam carries what a folder holds; it does not
  make a character's gold the site's.
- **Auction-house freshness.** The 180-minute bound, the refusal code, the
  one-market-one-book caveat belong to `wow-auction/` and `docs/data.md`. The
  read model has no auction table and will not grow one by this contract.
- **Which tier owns which field.** `docs/data-precedence.md` is the authority;
  the stamp says where a row *came from*, and the precedence ladder says whether
  that source is allowed to answer the field.
- **The product's honesty promises and their gates.** `docs/data-contract.md`
  (sound / reproducible / honest about absence) is the product's obligation, not
  the interface's.
- **The dump's own format.** `wow-character/router/notthott/DUMP-FORMAT.md`.
- **The leveling pipeline's read set.** `STATE-CONTRACT.md` §"What the leveling
  pipeline may read" is narrower than the folder and stays narrower; that
  narrowing is a per-consumer decision, not a seam property.
- **Page shape, rendering, goldens, search ranking.** Not produced here.
- **Anything the old tree gates as its own business**: `hotfix_stale` internals,
  the overlay's scope arithmetic, the durability extract's licence, the retired
  harness-era gates. The seam carries their *stamps*; it does not carry their
  policy.
- **A schema version.** Absent, and §5.4 is where that absence is written down
  rather than hidden.

---

## 8. Conformance checklist

A reviewer who has never read this repository can separate a conforming consumer
from a nonconforming one with this list. Every behavior MUST above is a line
here, cited by rule id, so the list is not a silent subset: all twenty rules are
accounted for — eighteen as lines below (R6 is item 4's join rule reached from
the trap side) and two as review reads, stated below the list (R3, R18).

1. Opens `wow_read.db` read-only, by a path resolved from configuration, never a
   literal (§1 R1).
2. Reads `read_model_meta.built_at` for the build age and does not use the
   file's mtime (§1 R2).
3. Reads no `*_fts_config`, `*_fts_data`, `*_fts_docsize`, `*_fts_idx` (§2 R4).
4. Every FTS hit is joined to its `r_*` table on `rowid` — the same rule as R6,
   which the old tree gates twice so a bare FTS row can never reach a page
   (§3 R5, R6).
5. Does not offer a search term shorter than 3 characters, or answers it without
   claiming the corpus has no such name (§3 R8).
6. Escapes a search term into a quoted phrase and survives a parse error (§3 R9).
7. Proves FTS5 is enabled once at start-up and fails loudly if it is not (§3 R7).
8. Attributes each `r_items`/`r_quests`/`r_npcs` number to its row's
   `source_db`/`source_table`/`source_id`/`built_at`, and each `built_at`-only
   table's number to `read_model_meta.build` (§4.1, §4.2 R10). For 1,898
   quests the stamp says `quests.json`, not the KB — a consumer that renders
   "source: wow_forever.db" for every quest fails this line.
9. Maps `item_source_overlay.source_kind` to a page route, never the reverse,
   and renders an unrecognised `source_kind` as an absence with a name — not a
   crash, not a broken route (§4.3 R11). The DDL already names a `container`
   kind no row uses, so the first new dataset release meets this line.
10. Never renders an empty `r_quest_detail.client_build` as a build claim (§4.4
    R12).
11. Treats a NULL value as an absence to name, never as `0` (§2.1).
12. Treats `counts` as a build-time summary, not a census: never answers "the
    model holds N things" from `counts` alone, and counts the tables it needs
    (§5.2 R14 — `counts` has no key for `r_quest_detail` or
    `item_source_overlay`).
13. Renders a row's age from that row's own `built_at`, never from
    `read_model_meta.built_at` (§5.3 R15a) — one meta age for every row is the
    third failure shape below: measured, an items-only rebuild moves
    `read_model_meta.built_at` and `r_items.built_at` to the new build while
    `r_quests`, `r_npcs`, `r_spells`, `r_sets` and `r_quest_detail` still read
    the earlier build.
14. Reads `rebuilt_tables` before trusting `counts`, and reads
    `item_source_overlay_absent`/`_rows` before claiming overlay coverage —
    an empty overlay is the named absence, never zero sources, and
    `counts.zones: 0` after a quests-less rebuild is a falsehood (§5.3 R15b,
    R15c).
15. Does all three of R13's things: refuses to render when `built_at` is
    missing or empty and names the file it opened; renders an implausible stamp
    (a future `built_at`, a `build` that is not the pinned build) verbatim and
    names the mismatch rather than substituting a known-good value; and treats a
    file whose row stamp columns are empty where §4.1 says they are populated as
    untrusted as a whole, not row by row (§4.5 R13).
16. Probes `sqlite_master` for the tables, columns and contentless-FTS shape it
    needs before using them (§5.4).
17. Parses importer stdout as JSON, treats non-JSON `0` as unchanged, treats `1`
    as per-character and `2` as a named refusal on stderr (§6.1 R16, R17).
18. Verifies the vault ledger before treating a capture as evidence (§6.3 R19).
19. Names a half-run: a stale vault ledger beside a `built_at` newer than the
    ledger's `imported_at` is reported as a half-run by name, never served as
    evidence (§6.3 R20).
20. Claims none of the things in §7.

Two rules are accounted for without being checklist lines, because a reviewer
grades them by reading the consumer's design rather than by watching it run:
**R3** — no WAL assumption, and no assumption that a second connection sees a
concurrent build; a reader holds the whole old model or the whole new one, never
a half (§1) — and **R18** — folder file semantics belong to
`STATE-CONTRACT.md`, and a consumer that asserts what a folder file means from
this document alone is nonconforming (§6.2). A checklist that passes all
twenty lines while failing to name either in review is incomplete, not
passing.

### The three failures that look like success

These are the shapes a conformance checklist is for, and each is a measured
failure mode, not a hypothetical:

| shape | what a nonconforming consumer shows | what is actually true |
|---|---|---|
| contentless FTS read without the join | "no items match `thunder`" | 65 items match; every selected name was `NULL` (§3) |
| runtime without FTS5 | "the database has nothing" | Go's default driver: 0 rows, no error, same file that answers 65 (§3 R7) |
| `built_at` read from the meta table for a row's age | "all data is 4 days old" | a partial rebuild restamped one group and left the others at their own build (§5.3 R15a) |

---

## 9. Reproducing

```sh
cd ~/projects/notthott
DB=wow-sync/databases/recipes/wow-forever-db/wow_read.db
python3 - "$DB" <<'PY'
import sqlite3, sys
c = sqlite3.connect('file:' + sys.argv[1] + '?mode=ro', uri=True)
print(c.execute('pragma integrity_check').fetchone())
print(dict(c.execute('select key, value from read_model_meta').fetchall())['counts'])
print('contentless name:', c.execute(
    "select name from items_fts where items_fts match 'thunder' limit 1").fetchone())
print('joined name:', c.execute(
    "select i.name from items_fts f join r_items i on i.id = f.rowid "
    "where f.items_fts match 'thunder' limit 1").fetchone())
print('trigram floor:', c.execute(
    "select count(*) from items_fts where items_fts match 'th'").fetchone())
PY
```

The importer's process contract, into a throwaway root (writes nothing outside it).
The dump is the checked-in fixture, so these numbers are reproducible as written:

```sh
IMP=wow-sync/router/scripts/wow_character_sync.py
SB=$(mktemp -d)

printf 'NotthottDB = {["characters"] = {' > "$SB/trunc.lua"
python3 $IMP --dump "$SB/trunc.lua" --root "$SB/probe" --no-render; echo "rc=$?"
# rc=2, empty stdout, 'ERROR dump_unparseable: …' on stderr

# The ledger proof starts with a real import: --dry-run writes nothing, so a
# verify after it is green over an empty vault (ok:true, captures:0,
# "the vault holds no capture file to judge") and proves nothing.
python3 $IMP --dump testing/fixtures/dumps/Notthott-fixture.lua --root "$SB/ok" --no-render
# rc=0; the stdout manifest ends
#   "vault_stamp": {"path": "wow-character/.vault-manifest.json", "captures": 6}
python3 $IMP --verify-vault-stamp --vault "$SB/ok/wow-character"
# rc=0: ok true, "captures": 6, "problems": []

# The ledger detects a non-importer write on a capture — valid JSON, one extra key:
python3 - "$SB/ok/wow-character/douglas-falcon/douglas-reputations.json" <<'PY'
import json, sys
p = sys.argv[1]
d = json.load(open(p)); d["__tamper__"] = 1
json.dump(d, open(p, "w"))
PY
python3 $IMP --verify-vault-stamp --vault "$SB/ok/wow-character"
# rc=1: ok false, one problem naming that file —
#   "sha256 … is not the stamped … — a non-importer wrote this capture since the stamp …"
```

The partial-rebuild behaviour in §5.3, on a copy so the shipped model is untouched:

```sh
cp "$DB" /tmp/wow_read_copy.db
WOW_READ_DB=/tmp/wow_read_copy.db python3 wow-sync/router/scripts/wow_read_build.py --tables items
python3 -c "
import sqlite3
c = sqlite3.connect('/tmp/wow_read_copy.db')
print(c.execute('select count(*) from item_source_overlay').fetchone())
print(c.execute(\"select key, value from read_model_meta where key in ('build','built_at','counts','rebuilt_tables','item_source_overlay_absent','item_source_overlay_rows')\").fetchall())
for t in ('r_items','r_quests','r_npcs','r_spells','r_sets','r_quest_detail'):
    print(t, c.execute(f'select min(built_at), max(built_at) from {t}').fetchone())"
```

On a tree whose polestar `quests.json` is present this prints `(3183,)` and an
empty absence key. On a fresh clone — the dataset is gitignored — it prints
`(0,)` with the absence reason filled in; that difference is the dataset, not
the builder. Either way the per-table lines show the R15a failure shape: the
meta `built_at` and `r_items.built_at` are the new build, and the five other
tables printed here still read the build before it.

## 10. Open questions

1. **Should the read model carry a `schema_version` meta key?** *Answered
   2026-12-13* by the importer stamp ruling (Ruling 2): yes — the builder
   writes `schema_version = "1"` and bumps it when a table or the FTS shape
   changes; see §5.4.
2. **Should a build in a tree without the polestar `quests.json` dataset
   succeed?** It does: every other table builds, `item_source_overlay` goes to 0
   rows, and the reason lands in `item_source_overlay_absent` — honest, but
   `counts` has no overlay key (§5.2), so a consumer watching `counts` alone
   cannot see the missing 3,183 source rows. Because the input is gitignored,
   that is a property of a fresh clone, not of an accident. Whether the build
   should refuse, warn louder, or publish an overlay count in `counts` is a
   producer decision, and a code change — outside this card.
3. **When the importer moves, does this document move with it verbatim?** The
   owner's ruling settles *that* it moves — early, as a move, not a rewrite,
   taking `docs/data-precedence.md` with it. What is unsettled is the form: the
   contract is written language-neutral and path-free precisely so it can travel,
   but a data module that owns both sides of the boundary may want to restate it
   as an internal interface and retire the "seam" framing. Either is fine; doing
   neither — moving the code and leaving the contract behind in an archived tree —
   reproduces the archaeology this document exists to end.
4. **`counts` has no key for `r_quest_detail` or `item_source_overlay`** (§5.2). A
   consumer that wants a full inventory must count tables itself. That is fine,
   and it should be a stated rule rather than a discovery.
