# Deep spike: Polestar `forever-db` data package

Date: 2026-12-22. Stage-2 deep spike for shortlist #1 in `docs/evidence/TOOLS-LANDSCAPE.md`
(commit `c3f8844`), task `t_36ea6598`. Research only — no application code
changed. This report quotes only IDs and counts from the private world layer,
never world-layer values (names, titles, objective text, coordinates).

**Scope check.** `docs/evidence/TOOLS-LANDSCAPE.md` has no dependency/cascade link between
shortlist #1 and any map package. The only map entry is **OpenMap (mirror)**
(`https://github.com/fitzforge/wowforever-openmap`, seen 2026-12-22), a map-UI
addon, unrelated to `forever-db`; **no World-of-MapCraft entry exists** in
`docs/evidence/TOOLS-LANDSCAPE.md` or elsewhere in the repo (searched 2026-12-22). Polestar's
own travel/routing data and guidance sources are `t_730fafaf`'s scope and are
not assessed here. Forge (the Rust tool that generates the package) is shortlist
#4 and only referenced here as the producer.

---

## 0. Pin, sources, access date

| | |
| --- | --- |
| Package | `forever-db/` in Polestar-Guides/polestar — "Polestar quest data for World of Warcraft: Forever" |
| Released version | `2026.12.1` (CalVer), `schemaVersion` 1 |
| Release tag / commit | tag `data-v2026.12.1`, annotated tag object `755293441a9a77840bfd03502b3f76904399db8f` → commit **`ca47a79499df17026c035db02f5f7e173740856e`** |
| Release published | `2026-12-09T15:05:25Z` (GitHub API, seen 2026-12-22) |
| Producer commit in `index.json` / `datapackage.json` | `5308aec7e79de87e0d6fcff13ac9e8c612c8cdbb` |
| `clientBuild` in package | `1.60.1.71346` |
| Repo default branch at access | `next`, HEAD `c2aa758c307089675fc74a975ee6a5be452cca43` (`2026-12-22T16:42:42Z`) |
| Files read | release zip `forever-db-2026.12.1.zip` (sha256 `ded2968d…bdd586`) and `forever-db-2026.12.1.sqlite.zst`; also `next` branch HEAD clone at `/home/ian/notthott-external/polestar` |
| URLs (seen 2026-12-22) | <https://github.com/Polestar-Guides/polestar/tree/data-v2026.12.1/forever-db> · <https://github.com/Polestar-Guides/polestar/tree/next/forever-db> · <https://github.com/Polestar-Guides/polestar/releases/tag/data-v2026.12.1> · <https://api.github.com/repos/Polestar-Guides/polestar> |
| Our comparison layer | `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite` (QuestieDB `5a68449a…`, target build `1.60.1.69893`), v1 raw also used to attribute name differences |
| Our client export | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (`1.60.1.71542`) |

**Pin finding (important).** All 15 data files, all 15 schemas, `datapackage.json`,
`index.json`, `CHANGELOG.md`, README, NOTICE and licenses in the release zip
are byte-identical to the `next` branch at `c2aa758` (44 files compared; the
15 `datapackage.json` sha256/size entries verify against the files, 15/15 OK).
Only `corrections/*.json` differ: `next` carries 49 extra quest, 12 NPC, 3
object, 1 item and 1 mechanic correction entries not yet published (release has
1,259 quests / 296 npcs / 31 objects / 82 items / 6 mechanics / 21 notes).
Pin the **release tag `data-v2026.12.1` / commit `ca47a794…`** (or the attached
`data/` tables, which are equal); do not pin branch `next`, whose corrections
drift between releases.

---

## 1. What exactly does it give? (measured, not README claims)

15 JSONL tables, 15 JSON Schema (2020-12) files, `datapackage.json`
(Frictionless 2.0 profile: per-resource bytes, sha256, licence, schema),
`index.json` (version, clientBuild, schemaVersion, producerCommit, counts, 21
coverage counters), `CHANGELOG.md` (four releases: 2026.10.1, 2026.11.1,
2026.11.2, 2026.12.1), `corrections/{quests,npcs,objects,items,mechanics,notes}.json`
+ `corrections/LEDGER.md`, README, NOTICE, LICENSE (GPL-3.0),
LICENSE-CC-BY-4.0.txt. Package dir 16 MB; data JSONL 14,512,376 bytes.

Counts re-measured by line count, and identical to `index.json` and the
prebuilt release sqlite:

| Table | Rows | Fields (from schema; additionalProperties:false) |
| --- | ---: | --- |
| `quest` | 6,065 | id, title, level, min_level, races, classes, side, xp, money_copper, type, zone_area, repeatable |
| `quest_start` | 6,053 | quest, kind (npc 5,311 / item 399 / object 343), id |
| `quest_end` | 5,990 | quest, kind (npc 5,730 / object 260), id |
| `quest_objective` | 6,114 | quest, n (order), kind (item 4,449 / kill 1,022 / event 299 / talk 233 / object 111), target, count |
| `quest_prereq` | 4,684 | quest, pre, mode (any 3,918 / all 766), breadcrumb |
| `quest_reward` | 6,058 | quest, kind (rep 3,052 / choice 1,533 / item 1,473), id, count |
| `npc` | 15,310 | id, name, subname, level_min, level_max, faction_template, rank |
| `object` | 10,917 | id, name, type |
| `spawn` | 99,745 | kind (npc 61,577 / object 38,168), id, map, n, x, y, z (world yards) |
| `item` | 26,039 | id, name, quest_item |
| `item_source` | 38,105 | item, kind (npc 36,838 / object 1,267), id, chance |
| `ui_map` | 59 | ui_map, map, left, right, top, bottom (frames over 7 map IDs) |
| `mechanic` | 3,290 | quest, kind, params (14 kinds: group/elite 883, other 796, object-click 429, crafted 417, …) |
| `step` | 2,345 | quest, n, id, action, target_kind, target, count, place, text, confidence |
| `note` | 0 | quest, id, kind, text, place, confidence |

Derived coverage facts measured: 3,913 quests have ≥1 objective row; 3,294
quests have ≥1 reward row; 2,485 quests have rep rewards (3,052 rows); 1,818
quests have item/choice rewards; 2,621 of our shared quests have objective
rows; 1,774 distinct items have item sources, 26,525 of 38,105 source rows
carry `chance`; 9,510 NPCs and 7,187 objects have spawns; 1,649 quests have
steps. `note.jsonl` is empty; `step.confidence` is NULL on all 2,345 rows at
this release (the `notes.json` fixes apply to 21 step ids per `LEDGER.md`).

**Important model facts.** Absent fields are omitted, never null; coordinates
are world yards on the client Map id, with `ui_map` frames to convert to map
percent; `x` is north and `y` west per README; `item_source` is *quest-relevant*
items only (1,774 of 26,039), and `chance` exists only where a designed loot
table gives one. `quest_objective` is typed and ordered but carries **no
objective text** — text lives only in the game words quoted in
`corrections/quests.json` (`set.objectives`), and `note`/`step.text` are
Polestar's own prose.

**Target resolution (measured joins).** `quest_objective` targets resolve in
the package's own tables: kill 1,022/1,022 → npc, talk 214/233 → npc (19
unresolved), item 4,448/4,449 → item, object 105/111 → object. `quest_start` /
`quest_end` ids resolve 100% (npc 5,311 / 5,730; object 343 / 260; item 399).
`item_source` ids resolve 100% (npc 36,838 / object 1,267); `spawn` ids resolve
100% (npc 61,577 / object 38,168). 6 distinct spawn map ids, all covered by
`ui_map` (one further `ui_map` map has no spawns).

**Release artifacts (GitHub API, seen 2026-12-22).** `forever-db-2026.12.1.zip`
2,292,078 B (653 downloads), `forever-db-2026.12.1.sqlite.zst` 3,273,381 B
(37 downloads), `SHA256SUMS`. The prebuilt sqlite decompresses to 10,584,064 B
with 15 tables + a `meta` table (dataset/version/clientBuild/schemaVersion/
producerCommit) and primary keys only (no secondary indexes).

---

## 2. Licence / attribution / pin

Read from the release files themselves (`forever-db/LICENSE`,
`forever-db/LICENSE-CC-BY-4.0.txt`, `forever-db/README.md`, `forever-db/NOTICE.md`,
`forever-db/datapackage.json`; seen 2026-12-22):

- **GPL-3.0-only** (`LICENSE`, full GPLv3 text): the database tables
  `data/quest*.jsonl`, `data/npc.jsonl`, `data/object.jsonl`, `data/spawn.jsonl`,
  `data/item.jsonl`, `data/item_source.jsonl`, `data/ui_map.jsonl`.
  `datapackage.json` names GPL-3.0-only per resource for exactly these 12.
- **CC BY 4.0** (`LICENSE-CC-BY-4.0.txt`): Polestar's own layer —
  `data/mechanic.jsonl`, `data/step.jsonl`, `data/note.jsonl`, the schemas,
  the corrections' notes and sources, and the docs. `datapackage.json` names
  CC-BY-4.0 only for mechanic/step/note (not the schemas/docs, which README
  assigns to the same licence).
- **Game's own words are excluded from both licences.** NOTICE/README:
  "The game's own text is limited to names, titles and the quest objective
  lines the corrections carry; that text is Blizzard's and neither of this data
  set's licences covers it."
- **Upstream credit chain** (`NOTICE.md`): EG Link output (CC BY 4.0),
  CMaNGOS classic-db (GPL-3.0), VMaNGOS values through pfQuest and Factoruide
  (GPL-2.0-or-later), ForeverTDB (GPL-2.0), QuestieDB (GPL-3.0 per maintainer;
  historic corpus caveat), client tables, pfQuest (MIT, licence text carried in
  NOTICE). Every value is claimed to be held by at least one independent
  source; no value held only by a closed/web source is included.
- **Repo root caveat:** the repository's top-level `LICENSE` is GPL-3.0 with a
  `LICENSE-EXCEPTION.md` (guide packs / skin addons). That exception does not
  extend to `forever-db/`. GitHub's API reports the repo licence as
  `NOASSERTION`, so cite the `forever-db/LICENSE` + `datapackage.json`
  per-resource licences, not the repo API field.

**Proposed attribution strings** (for `THIRD_PARTY-NOTICES.md` + page
provenance if consumed):

- Core tables: *"Core data from Polestar `forever-db` 2026.12.1 (client build
  1.60.1.71346), © Polestar Guides, licensed GPL-3.0-only. Source:
  https://github.com/Polestar-Guides/polestar/tree/data-v2026.12.1/forever-db
  (accessed 2026-12-22). Names, titles and quest objective lines are Blizzard
  Entertainment's and are not covered by this licence."*
- Own layer: *"Mechanics, steps, notes and schemas from Polestar `forever-db`
  2026.12.1 by Polestar Guides, licensed CC BY 4.0
  (https://creativecommons.org/licenses/by/4.0/). Source: … (accessed
  2026-12-22). Changes: [none / list if adapted]."*
- Package NOTICE also requires preserving the upstream credits (EG Link,
  CMaNGOS, VMaNGOS/pfQuest, Factoruide, ForeverTDB, QuestieDB, client tables,
  pfQuest MIT) if the package or a derivative is redistributed.

**What this means for us.** GPL-3.0-only data consumed alongside our AGPL-3.0
code is compatible with attribution, but any redistribution of the data or a
derived database must follow GPL-3.0 (and the CC BY 4.0 layer its attribution).
Our standing convention already keeps world-layer SQLite outside git and
redistributes no bulk dataset; the private `world:polestar` import stays
external and unpublished, like the Questie layer. We must not commit Polestar
data files or the built sqlite to the repo; a THIRD_PARTY-NOTICES section is
required, and the "does not cover the game's own words" caveat must appear
where names/objective lines are rendered. This is a factual licence caveat, not
a gate — the owner risk decision structure is unchanged.

---

## 3. Era / format fit with `1.60.1.71542` and the 71346→71542 pin gap

Polestar's package targets `clientBuild 1.60.1.71346` (released 2026-12-09).
Our client export is `1.60.1.71542`; our Questie layer targets `1.60.1.69893`.

Measured ID overlap against the 71542 client export (distinct IDs):

| Entity | Polestar | Client 71542 | Matched | Polestar-only | Client-only |
| --- | ---: | ---: | ---: | ---: | ---: |
| quest vs `QuestV2` | 6,065 | 6,715 | 5,271 | 794 | 1,444 |
| item vs `Item` | 26,039 | 32,080 | 26,015 | 24 | 6,065 |
| object vs `GameObjects` | 10,917 | 1,526 | 642 | 10,275 | 884 |
| npc vs `Creature` | 15,310 | 190 | 185 | 15,125 | 5 |

`GameObjects`/`Creature` are sparse DBC exports (as in `docs/evidence/WORLD-LAYER-SPIKE.md`),
so their client-only/polestar-only numbers say little; quests and items are
the meaningful cross-checks.

Quest cross-check detail:

- 1,444 client quest IDs have no Polestar row. 77 of those are in our Questie
  layer too — and those exact 77 are the 77 quests our layer has that Polestar
  lacks; Polestar's `corrections/quests.json` has `remove: true` for 83 quests
  total (77 of them in our layer), i.e. they are deliberate removals as "not in
  the game on Forever", not accidental gaps.
- 1,367 client quest IDs are in neither our Questie layer nor Polestar.
- 794 Polestar quest IDs are not in the 71542 `QuestV2` (all within Polestar's
  ID range). Without a 71346 export on disk we cannot separate "removed
  between 71346 and 71542" from "present in client tables but not in
  `QuestV2`/unpublished"; they are candidates for the gap.
- Polestar's own denominator is 6,195 quests (97.9% published = 6,065), while
  the 71542 client has 6,715 distinct `QuestV2` IDs — a 520-ID difference in
  the baseline itself.
- Items: 24 Polestar items absent from 71542 `Item`; 6,065 client items have
  no Polestar row (Polestar's item set is not the full item table).
- 85 Polestar-only quests are in neither Questie nor the 71542 client export.

**What breaks at the pin gap / how to treat it.** Nothing in the package claims
to be 71542: every row is implicitly at 71346 via `index.json` and
`datapackage.json` (there is no per-row build field). For a 71542 site:
quests/items/NPCs/objects changed or added between 71346 and 71542 will not be
in the 71346 package; rows Polestar removed or that the 71542 client dropped
may still exist; `spawn` coordinates/map frames are the 71346 client's. Pages
must label the layer `target_build=1.60.1.71346` and show "not in this layer at
71346" rather than "missing", and never blend a 71346 coordinate with a 71542
build claim. A future Polestar release at 71542+ would need a fresh by-ID diff;
the package's own changelog shows values moving release-to-release (e.g.
13,335 spawn.x / 13,352 spawn.y values changed in 2026.12.1 alone), so
re-pinning is a real data change, not a no-op.

---

## 4. Liveness

Seen 2026-12-22 via GitHub API and the repo: repo `Polestar-Guides/polestar`,
default branch `next`, 443 stars, 224 forks, 476 open issues, `pushed_at`
`2026-12-22T16:56:14Z`, description "Leveling guides for World of Warcraft:
Forever… plus the data pipeline and authoring toolchain". Latest commit on
`next` `c2aa758` at `2026-12-22T16:42:42Z`. Release `data-v2026.12.1` published
`2026-12-09`; the four data releases (2026.10.1 → 2026.12.1) show an active
monthly cadence, and commits to `forever-db` land daily (e.g. 2026-12-22
commits touching corrections and guides). Multiple maintainers/contributors in
recent merges. Changelog + `forge data publish --check` guard + `LEDGER.md` are
committed, so the produced package is reproducible and regression-checked.
Bus factor is a normal small-team/AI-assisted project risk; the dataset is
generated by the repo's own `forge data publish`, so maintenance cost is tied
to the Polestar project, not a single manual file.

---

## 5. Closed / private data needed?

No keys, no paid source, no local game install, no CASC/DB2 needed to consume
the published package. Everything is public in the repo/release:
`forever-db/*.jsonl` (14.5 MB) or the attached zip (2.3 MB) / sqlite.zst
(3.3 MB). We already have locally: the 1.60.1.71542 export sqlite, QuestieDB
clone (`5a68449a`), and the v2 world layer. What is missing: nothing required
for the import. (Reproducing the package from source would need a client
install + `DBCache.bin` + WoWDBDefs; we do not need to do that — that is
shortlist #4's question, not this card.)

---

## 6. Toolchain + import cost (measured)

stdlib Python 3 + SQLite + `jsonschema` 4.26.0 is enough; no sidecar binary or
service. Probed from the pinned release files, scratch-only (nothing committed
to the repo):

| Measure | Result |
| --- | ---: |
| JSONL on disk (15 tables) | 14,512,376 B (13.84 MiB) |
| Release zip (same files) | 2,292,078 B |
| Prebuilt sqlite.zst → sqlite | 3,273,381 B → 10,584,064 B |
| Rows imported | 230,774 |
| JSON Schema validation errors | 0 (all 230,774 rows validated) |
| Wall time, full run (validate + JSONL parse + sqlite create + indexes) | 7.46 s (validation 6.07 s, inserts 0.14 s) |
| Prototype sqlite size (with lookup indexes on quest/id/kind/item) | 13,185,024 B |
| Prebuilt sqlite (PKs only, no lookup indexes) | 10,584,064 B |

Schema validation is the only notable CPU step (≈6 s for 230k rows with
`jsonschema.Draft202012Validator`); a batched/compiled validator or trusting
`datapackage.json` sha256 + `forge data publish --check` would be optional, but
6 s is trivial and gives a clean 0-error gate. `datapackage.json` sha256 and
byte sizes verified 15/15 against the cloned files. Prototype import shape:
one table per JSONL, schema property names/types as columns (integers/reals
typed, arrays/objects stored as JSON text), `spawn(kind,id)`,
`item_source(item)` and child-table `quest` indexes for page joins. The
prebuilt sqlite is ready to use as-is but has only primary keys, so reading
quest→objectives/rewards/spawns by page would do table scans unless we add
indexes (or import the JSONL ourselves with them). Either way the cost is
seconds and ~10–13 MB, comparable to our 10.4 MB v2 world DB.

---

## 7. Field-level provenance story

**The package has no per-row and no per-field source/build/retrieval-time
columns in any data table.** All 15 JSON Schemas contain only domain fields
(`schema_fields` checked; e.g. `npc`: id/name/subname/level_min/level_max/
faction_template/rank; `spawn`: kind/id/map/n/x/y/z; no `source`, `src`,
`build`, `retrieved_at`). `index.json` / `datapackage.json` give one build
(`1.60.1.71346`), one version (`2026.12.1`), one producerCommit, and
`CHANGELOG.md` gives aggregate per-field change counts per release. That is
**table/package-level provenance only**.

Where provenance is finer:

- `corrections/*.json` entries each carry `source: {kind, ref}` (one or a
  list) and a `note` in Polestar's words, plus optionally a `was` guard. Kinds
  seen in the release: on quests 1,259 entries — eg 627, recording 889,
  questie 527, tdb 284, factoruide 195, in-game-check 167, client 72, cmangos
  62, pfquest 2 (source-kind occurrences; entries can list several); npcs 296,
  objects 31, items 82, mechanics 6, notes 21. These provenance records cover
  only the corrected rows, not the generated bulk.
- `step` and `note` rows have a `confidence` field (`unconfirmed` marks a
  community note not yet confirmed from game data); at 2026.12.1 `note.jsonl`
  is empty and all 2,345 `step` rows have `confidence` NULL. `mechanic` has no
  confidence field.
- README asserts every value is held by at least one independent source and
  NOTICE credits them, but which source holds which generated row is **not**
  stored. So provenance is: package-level (version/build/producer) for all
  rows, per-correction `source.kind+ref` for corrected entries, `confidence`
  only on step/note.

Consequence for Notthott's provenance-first rule: a `world:polestar` row must
render layer + `2026.12.1` + `1.60.1.71346` + (if known) "corrected from
`<kind>:<ref>`" or "generated, source not recorded per row". It cannot claim
per-field source truth; conflicts against `world:questie` must be shown, not
silently resolved. The empty-vs-missing distinction maps cleanly because
absent fields are omitted from JSONL (→ SQL NULL) and are genuinely "no value
from this layer", not empty string.

---

## 8. By-ID overlap diff vs our world layer (full shared intersection, not totals)

Method: whole-intersection census on IDs (larger than the ≥200-per-entity
floor): 4,167 shared quests, 10,024 shared NPCs, 6,640 shared objects, 14,888
shared items. Every section below is measured by ID join of the pinned
release data against `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite`
(and v1 raw to attribute name differences). Prototype scripts live in the task
scratch workspace, not the repo.

### 8.1 Entity overlap

| Entity | Ours (v2) | Polestar | Shared | Ours-only | Polestar-only |
| --- | ---: | ---: | ---: | ---: | ---: |
| quests | 4,244 | 6,065 | 4,167 | 77 | 1,898 |
| npcs | 10,119 | 15,310 | 10,024 | 95 | 5,286 |
| objects | 6,645 | 10,917 | 6,640 | 5 | 4,277 |
| items | 14,889 | 26,039 | 14,888 | 1 | 11,151 |

The 77 ours-only quests are all in the 71542 client and all explicitly removed
by Polestar's corrections (`remove: true`, 83 total). That is a genuine
disagreement about whether those quests exist in the game — display must show
it, not pick silently.

### 8.2 Quest fields (4,167 shared quests)

| Field | Match | Polestar missing/empty | Ours missing/empty | Conflict |
| --- | ---: | ---: | ---: | ---: |
| title | 4,158 | 2 | — | 7 |
| level (ours `level` vs pol `level`) | 4,159 | 1 | — | 7 |
| zone (ours raw `zone` vs pol `zone_area`) | 3,184 | 979 | 3 (ours 0/negative; pol fills) | 1 |
| giver NPCs | 4,063 | 1 | 79 | 24 |
| finisher NPCs | 4,084 | 1 | 69 | 13 |
| item rewards (pair set per quest) | 4,167 (all; on shared pairs 2,812 = 2,812) | — | — | 0 |

Notes:

- Title conflicts: all 7 match our **v1 raw** name (our v2 corrections changed
  them); 2 pol-missing are the two with no title in either. So Polestar's
  quest titles are essentially the pre-correction Questie values — not an
  independent vote against our v2 corrections.
- Level: our `level` equals pol `level` 4,159/4,167; pol's `min_level` equals
  our level on 863 quests (different concept: required vs quest level). 7 real
  conflicts.
- Zone: 979 shared quests have no `zone_area` in Polestar; only 1 true
  conflict; 3 fill our 0/negative raw zone.
- Giver/finisher: our `giver_npcs`/`finisher_npcs` are NPC-only. If any start
  kind is counted (npc/object/item), 515 shared quests where our giver list is
  empty get a start entry, and 273 where our finisher list is empty get an end
  entry. Typed `quest_start`/`quest_end` add object/item givers/finishers our
  columns cannot express (343 object starts, 260 object ends, 399 item starts).

**Objectives.**

- Our 648 quests with NULL `objective_text` are all in Polestar (648/648).
  466 of those 648 have Polestar typed `quest_objective` rows (556 rows);
  the other 182 have no objective rows either.
- 2,621 shared quests have Polestar objective rows; 90 shared quests whose
  our v2 `objectives` JSON is empty get typed rows.
- **Zero of the 648 null-objective-text quests get objective text** from
  Polestar: `quest_objective` is typed-only, and `corrections/quests.json`
  `set.objectives` (452 entries in the release; 461 on `next`) has 0 overlap
  with our 648 nulls (only 52 of those correction quests are in our layer at
  all, and they already have text). So the 648 text gap remains 648 — the
  honest statement stays as in v2.
- Our v2 `objectives` column is a nested Questie structure (e.g. positional
  arrays with target lists); Polestar is a flat ordered typed table
  `(quest, n, kind, target, count)`. Not directly field-comparable; the typed
  table is far cleaner to render and join.

**Rewards.**

- Item/choice reward pairs: ours 2,978 pairs (1,819 quests); Polestar 3,006
  pairs (1,818 quests). On shared quests **both sides are exactly 2,812 pairs,
  identical per quest (4,167/4,167 quests match)**. Our extra 166 pairs are on
  the 77 removed quests; Polestar's extra 194 are on Polestar-only quests.
  Polestar adds a `choice` vs `item` distinction (1,533 vs 1,473 rows) that our
  v2 `quest_rewards` does not carry; and it covers 1,818 quests not in our
  layer.
- Start-item pairs: ours 206 (206 quests); Polestar 399 (399 quests); 204
  shared. On shared quests, 4 more start-item links exist in Polestar than
  ours; 0 ours-only on shared quests.
- Reputation rewards: ours 2,644 non-null quests (ours has multi-faction
  entries on 1,499 quests); Polestar 3,052 rows on 2,485 quests (multi-row on
  367 quests). On shared quests: exact 1,907; Polestar missing 393; ours
  missing 17; **conflict 1,850** — 1,266 partial faction overlap, 571 same
  factions with different amounts, 13 disjoint factions. This is a model
  difference as much as a value difference (our `reputation_reward` is a list
  of [faction, amount] pairs; Polestar is one row per rep reward with count).
  Do not merge or silently prefer either; flag rep as needing an owner rule.
- Prerequisites: our relation rows (`pre_quest_single` + `pre_quest_group`) vs
  Polestar `quest_prereq`: exact 3,815; ours missing 273 (Polestar has
  prereqs we don't); Polestar missing 2; conflict 77. Polestar additionally
  gives `mode` all (766) vs any (3,918) and `breadcrumb` true (232) semantics
  our layer lacks.

### 8.3 NPC fields (10,024 shared)

| Field | Result |
| --- | --- |
| name | 10,005 match, 7 Polestar missing, 12 conflict |
| level | 9,664 exact; 360 differ — 249 are our single value equal to an end of Polestar's range, 69 max matches, 18 min matches, 24 other (range vs single-value representation, mostly) |
| spawn count | 7,135 equal; 2,889 differ (ours more 2,323; Polestar more 566); 185 shared NPCs with 0 spawns in ours get >0 from Polestar |
| zone | not comparable: Polestar `npc` has no zone column; `spawn.map` is a client Map id, and `ui_map` maps frames (7 map IDs) |

Polestar has 9,510 NPCs with spawns vs our 7,958 non-empty spawn columns;
its spawns are world-yard points with 0.5 yd rounding and `ui_map` frames, so
it can back a map/coordinate feature our zone-% spawn JSON cannot.

### 8.4 Object fields (6,640 shared)

| Field | Result |
| --- | --- |
| name | 6,558 match, 80 Polestar missing, 2 conflict |
| spawn count | 5,392 equal; 1,248 differ; 143 shared objects with 0 spawns in ours get >0 from Polestar |
| quest links | 6,617 equal; 23 differ |

### 8.5 Item fields (14,888 shared)

| Field | Result |
| --- | --- |
| name | 13,236 equal our v2 name; 1,652 equal our **v1 raw** name (v2 corrections renamed them); 0 neither |
| item sources | 38,105 rows covering 1,774 distinct items (all shared with our layer); 26,525 rows carry chance; 1,623 shared items that have no `quest_ids` in our layer have Polestar item sources |
| quest links | our `items.quest_ids` is the union of rewards/related/start; Polestar joins are typed per kind (reward item/choice, start item, plus item_source drops/holds) |

The 1,652 item-name differences are **not** an independent disagreement:
Polestar's names match our pre-correction raw Questie table exactly, while our
v2 applied QuestieDB corrections. Same pattern for 7 quest titles. Replacing
our layer with Polestar would drop those v2 corrections.

### 8.6 What structural/derived fields our pages would gain

From `world:polestar` (beyond what our v2 already has):

- Quest page: typed ordered objectives with target kind/id/count and joinable
  NPC/object/item targets (2,621 shared quests; 466 of the 648 null-text
  quests); `min_level`, `races`, `classes`, `side`, `xp`, `money_copper`,
  `type`, `repeatable` (index coverage: min_level 5,945, races/classes 6,063,
  side 6,065, xp 4,843, zone_area 4,631, type 4,527, money_copper 815 of
  6,065); typed `quest_start`/`quest_end` (object/item/npc); `quest_prereq`
  mode all/any + breadcrumb; reward `choice` vs `item` distinction; rep rows
  in a simple per-faction shape (with the conflict caveat above); mechanics
  (3,290 rows, 14 kinds) and steps (2,345 rows / 1,649 quests) in Polestar's
  words under CC BY 4.0.
- NPC page: `subname`, `level_min`/`level_max`, `faction_template` (10,758 of
  15,310), `rank`; world-yard spawns + `ui_map` frames (185 shared NPCs gain
  spawns that our layer lacks).
- Object page: `type`; world-yard spawns + frames (143 shared objects gain
  spawns); typed start/end quest links.
- Item page / cross-links: `quest_item` flag; `item_source` drops/holds with
  `chance` where designed (1,774 items, 26,525 with chance; 1,623 items with
  no quest link get sources).
- Maps: 59 `ui_map` frames over 7 map IDs give world-yards → map-percent
  conversion for all 6 spawn maps.

---

## 9. Effect on world-layer v2 wiring card `t_253fb08a` (gated)

`t_253fb08a` wires **world:questie v2** typed fields (quest_rewards 2,978,
related_quests_items 238, start_items 206, objectives_text_lines,
objectives, reputation_reward, source_item_id) into the quest page/API with a
v1-compatible contract. It is gated on the record skeleton and v2 import
verification, not on this spike. Recommendation: **let `t_253fb08a` proceed
unchanged**. It is correct for the current base and preserves v1 behaviour.

What this spike changes for the follow-up layer, not for that card:

- Item rewards in Polestar equal our v2 `quest_rewards` on every shared quest
  (2,812 pairs), so the v2 reward wiring is not wasted or contradicted; the
  Polestar layer would add choice/item typing and coverage of Polestar-only
  quests later.
- Typed objectives: our v2 `objectives` raw column is awkward; when a
  `world:polestar` layer exists, the quest page should prefer Polestar's typed
  objective rows for structure/targets (and join targets to NPC/object/item),
  while objective *text* still comes from v2/Questie (`objectives_text_lines`
  / `objective_text`) and the 648 nulls stay honestly missing. Do not wire the
  raw `objectives` column as the long-term objective display if Polestar is
  adopted; wire it now only as the v2 card specifies (with provenance) or
  defer objective structure to the Polestar layer — owner/bender call, but do
  not change scope of the gated card from this spike.
- Reputation: `t_253fb08a` says expose `reputation_reward` with provenance and
  honest nulls. Given 1,850/4,167 shared quests conflict with Polestar's rep
  model (our multi-faction list vs Polestar per-row), the UI should label it
  as QuestieDB-derived and not present it as settled/complete; a later
  Polestar layer must show the conflict rather than override.
- If Polestar is adopted as a second layer, the page layer chip/provenance
  must read `world:polestar` + `2026.12.1` + `1.60.1.71346`; `world:questie`
  rows keep `1.60.1.69893`. Never silently override `world:questie` with
  Polestar values (notably the 1,652 item names / 7 titles where our v2
  corrections differ, the 77 removed quests, and rep conflicts).

---

## 10. Risks

- **Pin drift / build gap.** Package is 71346; site is 71542 and our Questie
  base is 69893. Values move every release (2026.12.1 changed 13k+ spawn
  coords, 1,106 NPC ranks, 279 quest zone_area). Re-pin and re-diff each
  release; never treat a 71346 row as 71542 truth.
- **Licence obligations.** GPL-3.0-only core tables + CC BY 4.0 own layer;
  AGPL-3.0 compatibility is fine with attribution, but redistribute only with
  GPL compliance; no package files or built sqlite in git (existing convention
  covers this). Must add a THIRD_PARTY-NOTICES section and preserve NOTICE
  upstream credits. Game's own words (names/titles/objective lines) are
  Blizzard's and excluded from both licences.
- **Data quality / independence.** Many shared values derive from QuestieDB
  itself (NOTICE credits QuestieDB; `corrections/quests.json` source kinds
  include 527 `questie` occurrences), so agreement on shared rows is not
  independent validation. Some values are player recordings (`recording` is
  the largest source kind in quest corrections); `confidence` exists only on
  step/note (and is NULL everywhere at this release). The 77 removed quests
  are an explicit disagreement with our layer.
- **No per-row provenance.** Generated rows cannot say which source held
  them; only corrected entries carry `source.kind+ref`. This conflicts with
  Notthott's provenance-first rule unless rendered as layer/package-level
  provenance with honest "source not recorded per row".
- **Coverage limits.** 1,444 client quest IDs absent (1,367 in neither
  layer); only 1,774 items have sources; 979 shared quests missing
  `zone_area`; objective text absent for all 648 null-text quests; `note`
  empty. Do not market it as complete.
- **Maintenance/bus factor.** Small project, `forge`-generated; if Polestar
  stops, the pinned release remains usable (static data, external sqlite), no
  runtime dependency.
- **Patch-level identity.** `LICENSE-EXCEPTION.md` at repo root does not apply
  to `forever-db`; GitHub API says NOASSERTION. Cite the subfolder licences.

---

## 11. Verdict

**Consume as a separate layer: `world:polestar`, pinned import, never silently
overriding `world:questie`.** Do not replace our layer and do not ignore the
package.

Reasons: (a) on shared quests the core facts largely agree (titles 4,158/4,167,
levels 4,159/4,167, NPC givers 4,063/4,167, item rewards 2,812/2,812 pairs,
NPC names 10,005/10,024, object names 6,558/6,640) — it is a credible,
schema-clean companion, not a contradicting source; (b) it fills real gaps we
cannot fill ourselves — typed objectives (2,621 shared quests; 466 of our 648
null-text quests), world-yard spawns + `ui_map` frames (185 NPCs / 143 objects
with previously zero spawns), typed starts/ends, item sources for 1,774 items
(26,525 with chance), min_level/races/classes/side/xp/type, prereq all/any +
breadcrumb, mechanics/steps (CC BY 4.0); (c) replacing would lose our v2
QuestieDB corrections (1,652 item names / 7 titles differ, 77 removed quests,
1,850 rep conflicts), change the build pin from 69893→71346, import GPL-3.0
data as the base, and still leave the 648 objective-text gap; (d) the package
is small and cheap to import (14.5 MB JSONL, 230,774 rows, 0 schema errors,
~7.5 s + 10–13 MB sqlite) and has clean package-level hashes/versioning.

**Smallest first step (one card):** pin release `data-v2026.12.1` (tag commit
`ca47a79499df17026c035db02f5f7e173740856e`), fetch the release
`forever-db-2026.12.1.zip` (or `.sqlite.zst`), verify `datapackage.json`
sha256/size and JSON Schema (0 errors), import into a private
`/home/ian/notthott-data/world-polestar-2026.12.1.sqlite` with provenance
columns `source='world:polestar'`, `source_version='2026.12.1'`,
`target_build='1.60.1.71346'`, `source_commit='ca47a794…'`, `retrieved_at`,
plus lookup indexes, and attach a `THIRD_PARTY-NOTICES.md` section (text
above). No page/server changes in that card; the by-ID diff in §8 is the
acceptance evidence (same counts, reproducible).

**What evidence would change the verdict:**

- Polestar publishes a package at `1.60.1.71542` (or a release whose
  `clientBuild` matches our export) with a fresh diff — would raise it from
  overlay to first-choice base; re-run the same census.
- Polestar adds objective text for our 648 null quests (currently 0 overlap)
  or per-row source columns — would materially change provenance/value.
- Wider by-ID disagreement on shared values, or an in-game check confirming
  the 77 removed quests exist — would flip toward ignore for those fields.
- Licence/attribution terms that conflict with our distribution rules (e.g.
  owner decides no GPL data even as a private layer) — would reduce to
  reading it as a benchmark only.
- A later QuestieDB release covering the 69893→71542 gap — would change the
  relative value of keeping two layers vs one.

---

## Out of scope (explicitly not done here)

- No application code, importer, schema, server, UI, ask-engine, validation or
  test changes; no `world:polestar` DB created in `/home/ian/notthott-data`
  (only scratch prototype).
- Did not edit `docs/evidence/TOOLS-LANDSCAPE.md` or `PLAN.md`, and did not commit any data
  file, sqlite, or prototype script.
- Did not evaluate Forge (shortlist #4), Polestar/SPF questing guidance
  (`t_730fafaf`), the Polestar addon UI, SPF travel data, or the
  `foreverfraddons/forever-db` addon (shortlist #3).
- Did not resolve zone names against AreaTable, nor design the UI treatment of
  conflicts; those are owner/implementation decisions.

## Open decisions (owner must rule)

1. **Layer policy for conflicts:** on shared IDs where `world:polestar` and
   `world:questie` disagree (1,652 item names, 7 quest titles, 1,850 rep
   quests, 360 NPC level ranges, 24/13 giver/finisher NPC conflicts, 77 removed
   quests, 23 object quest-link conflicts), do pages show both values with
   layer chips (recommended), prefer one per field, or hide the disagreement?
2. **Reputation model:** our `reputation_reward` multi-faction list vs
   Polestar per-row rep rewards conflict on 1,850 shared quests. Which is the
   display source, and do we expose the other as an annotation?
3. **Objective text vs typed objectives:** confirm the page keeps Questie
   text (648 nulls honest) while using Polestar typed targets/counts for
   structure — or defer structure to the Polestar card.
4. **Attribution/layer scope:** approve the `THIRD_PARTY-NOTICES.md` section
   and exact strings (and whether the CC BY 4.0 own layer is in scope now or
   only the GPL core tables).
5. **Pin cadence:** which Polestar release cadence triggers a re-pin/re-diff
   (every data release, or only when `clientBuild` changes), and who owns the
   re-diff.
6. **`t_253fb08a` wording:** approve keeping the gated v2 card as-is and
   putting all `world:polestar` wiring in a new follow-up card that depends on
   it (recommended), rather than re-scoping `t_253fb08a`.

---

## Reproducibility notes (scratch only, not committed)

- Clone: `git clone --depth 1 --branch next https://github.com/Polestar-Guides/polestar.git`
  (or download the release zip / sqlite.zst at tag `data-v2026.12.1`).
- Measured with Python 3.14 (`json`, `sqlite3`, `jsonschema` 4.26.0) from
  `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_36ea6598/` scripts
  `proto_import.py` (schema validation + sqlite import, 7.46 s) and `diff.py`
  (by-ID census against the v2 world DB and 71542 client export). Results
  saved to `import_result.json` / `diff_result.json` in the same scratch
  workspace.
- World-layer values were never printed into the report; only counts and
  table/field names.
