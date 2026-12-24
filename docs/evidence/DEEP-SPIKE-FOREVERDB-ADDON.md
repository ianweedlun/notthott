# Deep spike: ForeverDB addon merged DB (`foreverfraddons/forever-db`)

Date: 2026-12-22. Stage-2 deep spike for shortlist #3 in `docs/evidence/TOOLS-LANDSCAPE.md`
(commit `c3f8844`), task `t_d80e08b5`. Research only — no application code
changed, no data committed. This report quotes only IDs and counts from the
private world layer (`world-questie-5a68449a377a-v2.sqlite`), never
world-layer values; public ForeverDB values are quoted only where they are
the object of the check (and kept to a minimum).

**Scope check.** This is the project behind the CurseForge **ForeverDB** addon
(project 1807282), not `foreverdb.net` and not the Polestar `forever-db`
package (shortlist #1, `t_36ea6598`). Forge, EG Link, SPF/cjber addon data and
the other landscape entries are only referenced for comparison. The addon UI
and the navmesh folders (`ForeverDB_Nav*`) are out of scope.

---

## 0. Pin, sources, access date

| | |
| --- | --- |
| Repository | `https://github.com/foreverfraddons/forever-db` (description `db`, created `2026-11-15T11:31:24Z`, 1★, 1 fork) |
| Default branch / HEAD at access | `main`, commit **`c739c0abd6a98f0e31c386e0c980b3390ca6abd8`** (`2026-12-22T15:02:28Z`), tag **`v2026.12.22.302`** (tag and HEAD resolve to the same commit) |
| Build / data pin in artifact | `meta.build = 2026-12-22`, `meta.hash = 0c26da723291724e`, `meta.schema = 1`; `sbuild.build = 1.60.1.71542`, `legacy.build = 1.60.1.71542` |
| Release | rolling GitHub release tag **`latest`** (created `2026-12-13T09:12:49Z`, assets replaced in place `2026-12-22T15:05:53Z`); release body: “ForeverDB 2026.12.22.302, built 2026-12-22 from … Hash 0c26da723291724e” |
| Release asset measured | `forever.json.gz`, 25,634,393 B, sha256 `939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee`; decompressed `forever.json` 103,791,822 B |
| Other release assets (API, 2026-12-22) | `forever.zip` 4,421,368 B (sha256 `4cf4bb2b…1689`), `forever_full.zip` 8,320,342 B, `forever_locales.zip` 14,299,729 B, `report.md` 18,651 B, `report.json` 89,981 B, `COVERAGE.md` 9,542 B, `coverage.json` 22,016 B; plus `sync-app-v1.0.30` Windows installers |
| Source refs recorded in artifact (`meta.sourceList`) | `questie 5a68449` (= our world-layer commit `5a68449a377a`), `att e7d7629`, `vmangos 89a0aef` (release `db_latest`), `cmangos 9f8848e`, `pfquest 104f356`, `legacy d495526`, `spf f134397`, `droptables 8cd5bf6`, `inflight 38c6a71`; `client`, `terrain`, `kovarel` **ref empty** |
| Client build pin | `1.60.1.71542` (in `sbuild` and `legacy`); wago.tools `wowf` newest at access = `1.60.1.71542` (created 2026-12-18); AllTheThings `.contrib/.db/forever/.config/.wago/` at access carried `*.1.60.1.71542.csv`; ATT HEAD at access was `3a883bae` (later than `e7d7629` used by the build) |
| Local files used for comparison | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (1,165 tables), `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite` (v2 world layer), Polestar `forever-db` data at `/home/ian/notthott-external/polestar/forever-db/data/` |
| Clone / scratch | `/home/ian/notthott-external/forever-db-clone` (full clone) and `/home/ian/notthott-external/forever-db-artifact` (downloaded assets + measurement scripts) |
| URLs (seen 2026-12-22) | <https://github.com/foreverfraddons/forever-db> · <https://github.com/foreverfraddons/forever-db/releases/tag/latest> · <https://api.github.com/repos/foreverfraddons/forever-db> · <https://wago.tools/api/builds> · <https://creativecommons.org/compatible-licenses> |
| Repo size | ≈411 MB clone (186 MB worktree + 226 MB `.git`); 558 commits, 279 tags |

**Pin finding (important).** Release tag `latest` is rolling: its assets were
replaced on 2026-12-22 at 15:05:53Z, after the 15:02:28Z commit. Pin the
**commit `c739c0ab…` + data hash `0c26da723291724e` + asset sha256
`939f51a1…`** (tag `v2026.12.22.302` is the readable alias), not the string
`latest`. Also note the release `forever.zip` TOC says `## Version: 2026-12-22`
(the slice TOC is stale), while the in-repo addon TOC says `2026.12.22.302`;
data inside is the same build. `sources.json`/`meta.sourceList` leave the
`client`, `terrain` and `kovarel` refs empty, so the client-table build is
only inferable from `sbuild.build` and ATT's shipped CSVs (verified below).

---

## 1. What exactly does it give? (measured, not README claims)

`forever.json` is one JSON object of **163 top-level keys**: **160 data tables
+ `meta` + `loc` + `src`**. The manifest's `counts` block has 161 keys
(160 data + `meta`); **every one of the 160 data-table counts equals the
observed length** (only difference: manifest says `meta: 1`, artifact `meta` is
an object with 14 fields). 153 data tables are non-empty; 7 are empty:
`fish, floors, itemx, links, osummon, ptl, secret`. The full observed table
list is Appendix A.

Representation: **positional arrays** keyed by string IDs (`item["19019"] =
[name, quality, reqLevel, itemLevel, class, subclass, slot, icon, classes,
skill, skillRank, races, minFaction, minRep]`), documented in the README table
but with **no JSON Schema, no field names in the file, and no per-table
schema**. Some tables are objects (`qtext`, `recipe`, `trainer`, `legacy`),
some lists. Several keys use `"c123"` (creature) / `"o45"` (object) prefixes;
`drop`/`odrop`/`idrop` use bare IDs and are separated by source kind.

Key tables with observed counts (all re-measured from the artifact):

| Table | Observed | What it is (from README + inspection) |
| --- | ---: | --- |
| `drop` | 11,334 | item → `[[npc, chance_per_10000], …]`; **1,673,877 links**, 648,417 with a non-zero rate, 1,025,460 with `0` (“known drop, rate unknown”) |
| `odrop` / `idrop` | 3,788 / 2,766 | object → item links / item → item (container) links |
| `seen` / `seenr` | 3,921 / 1,885 | sample size behind recorded rates (all-time / last 4 weeks); 19,173 `(source,item)` pairs, 937 not in `drop`, **18,236 drop links (1.09% of rows; 2.8% of non-zero rows)** have a sample size |
| `iinfo` | 19,470 | per-item client details (bonding, stack, max count, bag slots, delay ms, item set, lock, start quest, bag family, PvP rank, description, material, duration) — exactly wago 71542 `ItemSparse` rows |
| `iprice` | 17,618 | `[buy copper, sell copper]` |
| `idis` / `dloot` / `drule` / `dis` / `deskill` | 12,112 / 37 / 54 / 1 / 13 | disenchant loot id, server DE loot rows, 54 client rules, 1 recorded DE, skill table |
| `item` | 32,349 | 14-field item row (name, quality, req, ilvl, class, subclass, slot, icon, classes, skill, rank, races, faction, rep) |
| `npc` / `obj` | 15,113 / 12,563 | name/level/rank, name |
| `quest` / `qg` / `qe` | 6,356 / 5,734 / 6,105 | title/level/minLevel, givers, enders; `qx` 6,147 (`QuestieDB` details), `qrw` 4,236, `rew` 3,305, `qflag` 4,991, `qtext` 6,089 |
| `qtext` | 6,089 | dialog fields: `d` 3,768, `o` 5,500, `p` 3,279, `c` 4,236, `e` 212, `ot` 108; `rec=1` on 187 |
| `trainer` / `tspell` / `prank` / `ptrn` | 506 / 1,882 / 21 / 238 | trainer roster (`{t, cl, need, s:{spell:[cost, skill, skill value, level]}}`), trainer spells, profession ranks, profession trainers |
| `recipe` / `skt` / `sla` / `smake` / `rmade` / `gnode` | 2,255 / 2,505 / 6,265 / 3,553 / 2,242 / 152 | profession recipes, thresholds (yellow/green/grey), skill-line spells, what a spell makes, what makes an item, gathering nodes |
| `ftime` / `ftimeEst` / `taxi` / `tcost` / `spf` | 927 / 254 / 101 / 313 / 34 | flight times (seconds), estimated times, flight masters, flight costs, Shortest Path Forever payload |
| `legacy` / `lcrit` / `explore` | 6 / 6 / 44 | Legacy challenges (zones/completion/feeds/rewards/instance areas), curated criteria anchors, exploration areas |
| `qrep` / `nrep` / `krep` / `rep*` / `kovrep` | 3,670 / 1,415 / 15/626/43/72/43 / 41 | reputation: quest rewards, NPC faction, kill rep, rep items/quests/NPCs, Kovarel table |
| `kxp` / `gold` / `skin` | 1,462 / 3,134 / 60 | XP per kill, coin per kill, skinning chances |
| `crit` / `ctree` / `mtree` / `ach` / `hol` | 3,413 / 6,799 / 2,900 / 493 / 23 | client extracts (identical ID sets to our export; see §3) |
| `area` / `taxi` / `iset` / `bpet` / `toy` / `spell` / `talent` / `ttab` | 1,421 / 101 / 545 / 122 / 22 / 33,176 / 432 / 27 | client extracts |
| `loc` | 10 languages | deDE, enUS, esES, esMX, frFR, koKR, ptBR, ruRU, zhCN, zhTW (README also lists `itIT`, **absent**); ≈76.6 MB of JSON when serialised (~73% of the master) |
| `src` | 5 keys | `_names` + per-entry bitmask for `item`, `npc`, `obj`, `quest` only (see §7) |

Other measured metadata: `meta.recordings = 69`, `meta.combed = 65`,
`meta.waitingForComb = 74`, `meta.chainPrereqs = 160`, `meta.fixes = 65`
(applied corrections; the ledger file has 94 directives — §10),
`meta.dropTables = {kills: 268,188, mobs: 3,687, submissions: 256, built:
1797949012 = 2026-12-22 14:16:52 UTC}`, `recorded = {newSpawns: 3,
questRewardsFromGame: 368}`. `manifest.json` also records `gaps: {npcs 68,
objects 5, quests 99}`.

Addon folders in the repo: `ForeverDB` 18 MB (core, drop lists capped 40 per
item), `ForeverDB_Full` 37 MB (uncapped, includes `src`), `ForeverDB_Locales`
49 MB, plus `ForeverDB_Nav` 48 MB and `ForeverDB_Nav_Instances` 27 MB (built
by hand from client files; not needed by us). The release `forever.zip` is the
core slice only (15 files, 18,155,426 B uncompressed).

---

## 2. Licence / attribution / pin

Read from the repository and release files (seen 2026-12-22):

| Component | Licence stated in `LICENSE-DATA.txt` | Evidence in repo |
| --- | --- | --- |
| Merged ForeverDB data as a whole | **GPL-3.0** | `LICENSE-DATA.txt` (4,610 B, sha256 `586a9081…ee5b`, identical at repo root and in `ForeverDB/`); `ForeverDB/LICENSE-GPL.txt` (full GPLv3, 35,148 B) |
| Drop Tables component (loot counts, money, skinning, kill spots; includes Blackthornes Farmer MIT, EG Link CC BY 4.0, Everloot CC BY-SA 4.0) | **CC BY-SA 4.0** (“the Drop Tables data itself stays under CC BY-SA 4.0”; CC BY-SA material may be shared under GPLv3) | `ForeverDB/LICENSE-DropTables.txt` (24,522 B); credit string: “Drop Tables contributors, https://github.com/valcheffnet/DropTables” |
| QuestieDB | GPL-3.0 (note: repo says older Questie contributions were never formally licensed) | named in `LICENSE-DATA.txt` |
| VMaNGOS / cMaNGOS classic-db | GPL-2.0-or-later (used under GPLv3) / GPL-3.0 | named in `LICENSE-DATA.txt` |
| AllTheThings / pfQuest / InFlight | MIT | `LICENSE-AllTheThings.txt`, `LICENSE-pfQuest.txt`, `LICENSE-InFlight.txt` in `ForeverDB/` |
| LegacyForever / Shortest Path Forever | GPL-3.0-or-later | named in `LICENSE-DATA.txt` |
| Kovarel reputation reference | “used with Kovarel's permission (December 2026)”, credit link; game facts are Blizzard's | named in `LICENSE-DATA.txt`; no separate permission text in repo |
| Client tables/terrain/texts | Blizzard game data (not relicensed by the project) | `LICENSE-DATA.txt`; `sources.json` |
| In-game recordings (Command Center / Questicus + players) | merged under the project's GPL-3.0 | `recorded/`, `combed/`, `incoming/`; no separate licence text |

**Files/paths caveat.** The repo root has **no** `LICENSE` or `LICENSE-GPL.txt`
file; the root `LICENSE-DATA.txt` says “see LICENSE-GPL.txt next to this
file”, but the GPL/CC/MIT texts are actually in `ForeverDB/`,
`ForeverDB_Full/`, `ForeverDB_Locales/` (and inside the packaged zips).
GitHub's API reports the repo licence as `NOASSERTION`. Cite the subfolder
files, not API metadata. The bare `forever.json.gz` asset ships **no licence
files** beside it; the zip assets do.

**Obligation map for our AGPL-3.0 site**

- **Attribution:** carry `LICENSE-DATA.txt` verbatim + the component licence
  texts; add a `THIRD_PARTY-NOTICES.md` entry naming ForeverDB
  (`foreverfraddons/forever-db`, commit `c739c0ab…`, data hash `0c26da72…`),
  its source list, and the Drop Tables credit string above. Keep upstream
  names/marks out of our branding (the project itself avoids Questie's name
  and logo).
- **Share-alike on derivative data:** the merged database is GPL-3.0; any
  derived database we distribute must be offered under GPL-3.0 (with source
  = the pinned input + our derived transformations) and must not be
  relicensed as “AGPL-3.0 only”. The Drop Tables subset stays CC BY-SA 4.0;
  CC lists **CC BY-SA 4.0 as one-way compatible with GPLv3** (adaptations may
  be released under GPLv3 with attribution/ShareAlike satisfied through
  GPLv3 terms) — and **does not list AGPLv3** among compatible licences
  (creativecommons.org/compatible-licenses, seen 2026-12-22). So keep the
  data file’s licence as GPL-3.0 with the CC BY-SA notice, separate from the
  site code’s AGPL-3.0; do not claim the data itself is AGPL-3.0.
- **Committed vs external:** keep the files/data **external** (private
  sqlite/JSON sidecar outside git), consistent with the repo rule “no bulk
  export, no Blizzard data in git”; commit only the notice text and
  provenance metadata, never `forever.json*` or derived rows.
- **Kovarel permission:** the permission was given to this project, not to
  us; the scope is not published. `kovrep` (41) and Kovarel gap-fills inside
  `vend`/`qrep`/`repitem`/`repnpc`/`rfaci` are the one component we cannot
  independently verify; exclude them unless the owner gets explicit
  confirmation.
- **Blizzard facts:** client tables and game names/text are Blizzard's and
  not covered by any of these licences; same factual caveat as our client
  export. The project states Wowhead was not scraped.
- **Practical risk rating:** low-to-moderate and manageable **if** we import
  only as a labelled data layer with the notices above; the CC BY-SA
  share-alike and the unverifiable Kovarel permission are the items to
  record once, not re-litigate (owner risk decisions govern).

**Pin string:**
`foreverfraddons/forever-db@c739c0abd6a98f0e31c386e0c980b3390ca6abd8` (tag
`v2026.12.22.302`), data hash `0c26da723291724e`, `forever.json.gz` sha256
`939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee`.

---

## 3. Era / format fit with `1.60.1.71542`

**Build match is exact.** The artifact records `sbuild.build = 1.60.1.71542`
and `legacy.build = 1.60.1.71542`; wago.tools' newest `wowf` build at access
is `1.60.1.71542` (created 2026-12-18); ATT's shipped client CSVs used by the
build are `*.1.60.1.71542.csv`. The QuestieDB pin `5a68449` is the same commit
as our world layer. `client`, `terrain`, `kovarel` refs are empty in
`sourceList` (provenance gap), but the client-table values match wago 71542
where we can check them.

Measured agreement (samples of 100–300 keys per table, drawn 2026-12-22; exact
counts also checked where the client table allows a full join):

| Table / check | Sample | Result |
| --- | ---: | --- |
| `item` vs wago 71542 `ItemSparse` + client `Item` | 200 | name, quality, reqLevel, itemLevel, class, subclass, inventoryType, icon, allowableClass, requiredSkill, requiredSkillRank, minFaction **200/200**; allowableRaces 198/200; minReputation 198/200 (representation of “all/unset”, not conflicts) |
| `iinfo` vs `ItemSparse` (13 fields) | 200 | **200/200** every field |
| `iprice` vs wago 71542 | 12,705 in wago | 12,696/12,705 buy+sell exact; 4,913 not in wago (mostly 1.12 fallbacks), 3,509/4,108 match our larger export; full join to our export 16,813, 16,205 equal (96.4%) |
| `drule` vs client `ItemDisenchantLoot` | 54 | **54/54** rows equal |
| `idis` on client rules | 300 | 270 match a client rule, 30 no rule; 41 rules seen, 33 single-valued, 8 multi-valued because several server DE loot ids map to one broad client rule; 0 sampled ids missing from `dloot`/`dis` |
| `crit` vs client `Criteria` (8 fields) | 3,413 | **3,413/3,413** exact; ID sets equal |
| `ctree`, `mtree`, `ach`, `iset`, `bpet`, `toy`, `area`, `taxi`, `hol` | full | ID sets **identical** to client tables; `taxi` 101/101 full-row match; `area` 100/100, `bpet` 100/100, `iset` names 100/100, `toy` 22/22 item IDs |
| `npc` vs world v2 names / client `Creature` | 200 / full | world shared 141, names **141/141**; only **189/15,113** (1.3%) present in the client export's `Creature` table (the export's `Creature` has 190 rows, so it cannot validate NPC names) |
| `obj` vs world v2 names | 200 | world shared 96, names **96/96** |
| `quest` vs `QuestV2` / world titles | full / 200 | in `QuestV2` 5,574/6,356 (87.7%); missing **782 = `qnoclient` 782** exactly; world shared 140, titles **140/140** |
| `qg` / `qe` vs world relations | 200 | `qg` exact set 128/133 comparable; `qe` 123/124; differences are extra sources (union); target resolution 215/215 and 204/204 |
| `qtext` objective vs world objective | 110 both | overlap/equal **103/110**; 6,089 quests have dialog, only 187 marked recorded (`rec`) |
| `drop` item IDs / source IDs | 150 / 20,060 | item in client `Item` **150/150**; source resolves 20,059/20,060; full 1,673,854/1,673,877 sources are in `npc` |
| `ftime` / `ftimeEst` node IDs | full | **927/927** and **254/254** resolve in client `TaxiNodes`; times 38–946 s (median 331) |
| `trainer` npc / spells | 100 | npc resolves 100/100; spells in client `SpellName` 200/200 |
| `recipe` | 100 | spell in client 100/100; makes item 99/100; skill line 100/100; reagents 325/325; trainers 195/195 |
| `skt` vs `SkillLineAbility` | 150 | skill line 150/150; yellow=client Low, grey=client High, green=midpoint **150/150** |
| `spell` | 100 | in `SpellName` 100/100, names 100/100 |
| `qrep` / `nrep` / `kxp` | 150 / 100 / 100 | quests resolve 148/150; npc 99/100, faction 100/100; kxp npc 100/100 |

**By-ID spot checks requested in the card**

- **Item 19019**: `item` row `[name, 5, 60, 80, 2, 7, 13, 135349, -1, 0, 0,
  -1, 0, 0]` matches wago 71542 `ItemSparse` + `Item` on every field;
  `iinfo` `[1,1,1,0,1900,None,…,1,None]` matches the 13 ItemSparse fields;
  `iprice` `[1276777, 255355]` matches `BuyPrice`/`SellPrice`; `idis` is
  absent (legendary, no disenchant); `src` mask 238 = spells, client, questie,
  vmangos, cmangos, pfquest.
- **NPC 288**: `npc` `[name, None, 25, 25, 0]`; not in the client export's
  190-row `Creature` table; matches the world v2 name; `src` mask 232 =
  questie, vmangos, cmangos, pfquest; quest 5's giver `c288` matches the
  world relation `288`.
- **Quest 5**: `quest` title/level 20/minLevel 17 matches the world title;
  ID present in `QuestV2`; `qg ['c288']`, `qe ['c272']` match the world
  givers/enders; `qtext` has `c/d/o` and its `o` overlaps the world
  objective text; `src` mask 248 = questie, att, vmangos, cmangos, pfquest.

**Format/era caveats**

- Our client export's `ItemSparse` has **25,300** rows while wago 71542's
  `ItemSparse` CSV has **19,470**; ForeverDB's client layer is the wago
  19,470-row table (`iinfo` = 19,470 exactly). Items outside those 19,470 are
  merged from QuestieDB/1.12 servers, not client data. Do not treat `item`/
  `iprice` rows beyond the wago set as client-verified.
- `npc`/`obj` have **no meaningful client-table validation**: the client
  export's `Creature` table is 190 rows and `GameObjects` is not a name table;
  `src` shows **260 npc / 4,564 obj / 178 quest / 5 item entries only from
  1.12 server sources** (no Forever source). 4,564/12,563 = **36.3% of
  objects** are 1.12-only — a real era-divergence risk for object pages.
- `qrep` has a schema inconsistency: **218 entries keyed by faction name**
  (e.g. `"Undercity"`, `"Darkspear Trolls"`, `"Horde"`) alongside numeric
  faction IDs; only 192 of the sampled faction keys were numeric.
- `idis` values are server disenchant loot IDs, not client rule IDs; the
  rule→server mapping is not published in the artifact (only `drule` rules
  are).
- `src` is absent for 1 npc + 421 objects (recorded names added at build
  time; e.g. object 148518 appears in a `combed/` file) and has 825 npc +
  76 quest stale keys not present in the current entity tables.

---

## 4. Liveness

- **History:** created 2026-11-15; **558 commits / 279 tags in ~37 days**.
  Authors: `forever-db bot` 400 (GitHub Actions), `Claude` 149 (AI-assisted
  commits), `Fatedfr` 8 (3 identities), `ForeverDB chat` 1. One human
  maintainer — **bus factor 1**. The AI co-authorship is not disguised; the
  commit history is mostly automated rebuilds plus an AI-assisted December
  pipeline.
- **Cadence:** README says rebuild twice daily (07:17/19:17 UTC) plus after
  new recordings; observed build runs 301, checkup (`comb.yml`) runs 159.
  Recent build runs all completed `success` (2026-12-22 15:00, 14:39, 06:39,
  01:26, 2026-12-21 23:50, 17:14 …). Commits per day in the last week: 58
  (12-13), 29 (12-14), 6, 2, 5, 5, 7, 12, 11, 6 (12-22); last build
  2026-12-22 15:02:28Z.
- **Tests:** re-ran the Python suite locally: **261 checks, exit 0**; all five
  Lua suites (`collector_test`, `collector_two_test`, `api_test`,
  `bugreport_test`, `bugbutton_test`) exit 0 with `ALL OK`. Tests cover
  importers, merge, build, checkup, slices, hand-fix keys and derived tables.
  CI runs these before publishing; TRUST.md claims and workflow agree.
- **Community:** issue/PR queue is tiny: one open issue (#1, a contribution
  question from `fillmoreb`, unanswered), one open PR (#3 from `Woulve` on
  quest XP/qrw, 1 comment), one closed PR (#2 from `Woulve`). GitHub's
  `open_issues_count = 2` counts #1 + PR #3. 1★/1 fork. The COMB.md table records **32 sender IDs** and 48,587 kept
  recording entries, so **data contributors exist** even though the code
  maintainer is one person.
- **Honest rating:** young (6 weeks old), 1★, single maintainer, largely
  AI-assisted and bot-published — but unusually disciplined for that size:
  documented trust model, 261+ Lua tests, checkup gate, deterministic builds,
  pinned source refs, release notes with hashes. Treat as **fragile upstream
  but high-quality static snapshot**; pin the artifact and do not depend on
  its runtime or future releases.

---

## 5. Closed / private data needed?

**To consume the pinned artifact: nothing.** `forever.json.gz` is a public
release asset; no account, key, game install, or private map.

To **rebuild** it from scratch the pipeline needs public upstream clones +
wago.tools CSVs (all public) **and** private/ops pieces: `ADDON_REPO` +
`PIPELINE_TOKEN` for `collected/`, `SYNC_URL` + `SYNC_EXPORT_KEY` for sync-app
uploads, `CF_API_KEY` for CurseForge, and `SYNC_ADMIN_KEY` for the server;
`recorded/`, `combed/`, `incoming/` are in the repo, and the weekly checkup
reads the published release. `kovarel/kovarel.json` is fetched weekly from
Kovarel's site under permission.

What we already have locally: the exact `1.60.1.71542` client export (1,165
tables), the world layer at the same QuestieDB commit `5a68449a377a`, and the
Polestar package. What is missing if we wanted to reproduce: the recordings
corpus/upload history and the maintainer's external uploads/keys — not needed
for consuming the artifact.

---

## 6. Toolchain + effort to consume

- **Runtime:** Python stdlib (`json`, `sqlite3`). No build, no sidecar
  service. `forever.json` is 103.8 MB; `json.load` measured **2.30 s and
  776 MB peak RSS** in Python 3.14, so load it once in an importer, not per
  request.
- **Release assets:** `forever.json.gz` 25.6 MB (master with `loc` + `src`);
  `forever.zip` 4.4 MB core slice; `forever_full.zip` 8.3 MB; the repo clone
  is 411 MB (of which 226 MB `.git`). No package manager needed.
- **First useful result:** download + verify sha256 + parse (seconds), then
  map the positional arrays using the README table. The master is not
  schema-validated; a small importer must define the array layouts itself.
  `loc` is 73% of the JSON — skip it unless multilingual names are wanted.
- **Fit with our toolkit:** plugs in as a separate private SQLite/JSON layer
  (`world:foreverdb-addon` or `annot:foreverdb-addon`), no server-side
  dependency. Selective import is strongly recommended (import ~20 tables,
  not all 160).
- **Pin/verification cost:** one curl + `sha256sum`; expected counts are in
  Appendix A, so a reproducible census is cheap.

---

## 7. Field-level provenance story

**What exists.** `src` is a **per-entry bitmask for four entity tables only**
(`item`, `npc`, `obj`, `quest`); `_names` maps bits to sources:
`0 clientloc, 1 spells, 2 client, 3 questie, 4 att, 5 vmangos, 6 cmangos,
7 pfquest, 8 legacy, 9 spf, 10 terrain, 11 inflight`. Coverage measured:

| Table | Entries | `src` entries | Missing | Stale | Only-1.12 sources | Only-Forever | Mixed |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `item` | 32,349 | 32,349 | 0 | 0 | 5 | 14,631 | 17,713 |
| `npc` | 15,113 | 15,937 | 1 | 825 | 260 | 5,549 | 10,128 |
| `obj` | 12,563 | 12,142 | 421 | 0 | 4,564 | 849 | 6,729 |
| `quest` | 6,356 | 6,432 | 0 | 76 | 178 | 1,999 | 4,255 |

(Source-class split is computed over the `src` entries, which is why it sums
to `src` entries and includes stale keys where present.)

**What does not exist.** There is **no per-field provenance for any table**:
no column/field can be attributed to a source in the artifact. `src` tells
you which sources had *an entry* for that ID, not which source supplied name,
level, price, or race. The merge algorithm tries sources in priority order
per field (`spells`, `client`, `questie`, `att`, then servers), and a value
from a lower-priority source can win when the higher source has no value —
demonstrated by item 21216 whose `races = 255` came from Questie after
ItemSparse/ItemSearchName omitted the field, while its `src` mask 238
includes `client` and `spells`; similarly `requiredSkill` shows `0` (fallback)
where client stores unset/None. **About 150 other tables carry no `src` at
all** (`drop`, `iprice`, `trainer`, `ftime`, `recipe`, `qrep`, `qtext`, …);
for these the README gives only the table-level merge rule (e.g., flight
times recorded > InFlight, recipes client + trainers, drop rates median of
sources). `meta.build` + `meta.hash` are global; there is no per-row
locale, retrieval time, or confidence. `qtext.rec` (187 rows), `seen`/
`seenr` sample sizes, `gaps`, `qflag`, and `fixes.json` are the only
row-level annotations.

**Conflict report.** `REPORT.md` (18,651 B) lists per-field disagreement
counts and 25 examples each, not per-row: `item.name` 1,769, `item.subclass`
1,742, `item.classes` 1,249, `item.reqLevel` 973, `npc.minLv` 642,
`npc.maxLv` 629, `item.class` 593, `item.ilvl` 561, `item.skillRank` 461,
`item.races` 297, `quest.minLevel` 290, `item.quality` 286, `quest.level`
125, `item.slot` 64, `item.skill` 44, `obj.name` 43, `quest.title` 41,
`npc.name` 33, `npc.rank` 18, `npc.sub` 11; drop rates compared across 2+
sources 231,978, differing >3× 6,776 (2.9%). Examples show client winning
ambiguous suffix names (`"of the Whale"` etc.), which is the intended rule.

**Can we trust it for display?**

- For client-covered fields (item, iinfo, iprice-in-wago, crit/ctree/mtree/
  ach/area/taxi/iset/bpet/hol, skt thresholds, spell names), yes — measured
  100% where tested; but label them as client data at build 71542, not as
  "ForeverDB own data".
- For entity-level provenance, `src` is usable as a **source-set badge**
  (“present in: client, QuestieDB, VMaNGOS, …”), not as a field source. For
  4,564 1.12-only objects and 260 1.12-only NPCs, show the 1.12 caveat.
- For non-entity tables, render **layer-level provenance** (ForeverDB
  c739c0a / build 2026-12-22 / hash 0c26da72) and say “source not recorded
  per field”; for drop rates always show `seen` sample size when present and
  “rate unknown (0)” when absent — never render 0 as 0%.
- Under Notthott's empty-vs-missing rule: absent keys/`None` are `missing`;
  empty strings/0-valued slots in positional rows need mapping rules (e.g.
  `iprice` 0 means unknown/no price; `drop` chance 0 means known drop, rate
  unknown). Do not present FDB derived `gaps`/`qflag` as raw facts.

---

## 8. Value vs Polestar `forever-db` and what only this has

| Dimension | Polestar `forever-db` 2026.12.1 | ForeverDB addon c739c0ab |
| --- | --- | --- |
| Format / schema | 15 JSONL tables + JSON Schema 2020-12 + `datapackage.json` (per-file sha256/licence) + `index.json`; versioned tag; sqlite artifact 10.6 MB | 160 JSON tables (positional arrays) in one 103.8 MB master (25.6 MB gz); Lua addon slices; no schema; rolling `latest` release; repo 411 MB |
| Build pin | `clientBuild 1.60.1.71346` (one build behind us); release 2026-12-09 | `1.60.1.71542` exact (wago + ATT CSVs), build 2026-12-22; QuestieDB pin same as ours (5a68449) |
| Quest model | typed `quest_objective`, `quest_prereq`, `quest_reward`, `quest_start`/`end`, `mechanic` 3,290, `step` 2,345; 6,065 quests | 6,356 quests, `qg`/`qe`/`qx`/`qrw`/`rew`/`qtext` merged; **no typed objectives or steps**; 6,089 dialog records (`o` 5,500, `d` 3,768, …; 187 recorded) |
| World/NPC/objects | 15,310 NPCs, 10,917 objects, 99,745 spawns | 15,113 NPCs, 12,563 objects, `spw` 15,878 + `spz` 16,548 keyed spots; 4,564 objects only 1.12 sources |
| Loot/drop | `item_source` 38,105 rows over **1,774 quest-relevant items**, 26,525 with chance, **no sample sizes** | `drop` 11,334 items / **1,673,877 links**, 648,417 non-zero, 61.3% zero (rate unknown), `seen` sample sizes for 18,236 links + `seenr` 4-week; 1,437 shared items with Polestar and **25,272/25,272 overlapping rates within 1pp** (consistent with shared upstream sources, not independent proof) |
| Prices/ids | none | `iprice` 17,618 buy/sell, `vp` 615 observed, `vlim` 296, `rprice` 1,517 rep-tier prices, `idis` 12,112 + `dloot` 37 + `drule` 54 |
| Trainers/professions | not a standalone table (mechanic/step only) | `trainer` 506, `tspell` 1,882, `prank` 21, `ptrn` 238, `recipe` 2,255, `skt` 2,505, `sla` 6,265, `smake` 3,553, `rmade` 2,242, `gnode` 152 |
| Travel | no flight times | `ftime` 927 + `ftimeEst` 254 times, `taxi` 101, `tcost` 313, `spf` payload |
| Legacy | none (system Legendary/mechanics) | `legacy` 6 challenges (44 zone completion blocks, 130 rewards, 308 instance areas), `lcrit` 6 anchors, `explore` 44 |
| Reputation | no | `qrep` 3,670, `nrep` 1,415, `krep` 626, `repitem/repnpc/repquest/repkill`, `kovrep` 41 |
| Client tables | not shipped | `crit`/`ctree`/`mtree`/`ach`/`hol`/`area`/`taxi`/`iset`/`bpet`/`toy`/`spell`/`talent` — **duplicates of our client export** (no added value) |
| Licence | GPL-3.0 data + CC BY 4.0 own layer | GPL-3.0 merged + CC BY-SA 4.0 Drop Tables + MIT components + Kovarel permission + Blizzard facts |
| Provenance | per-file schema/hash, release notes, corrections with sources; no row source | per-entry bitmask for 4 entity tables only; `src` absent elsewhere; `REPORT.md` conflicts; `fixes.json` ledger separate |
| Liveness | Polestar repo ★443, daily active; Forge-generated | 1★, 6 weeks old, single maintainer + Claude + bot, 558 commits, 279 tags, 301 builds, 261+ Lua tests, 2 open issues/PRs |

**What ONLY the addon has that matters to us:** drop rates with sample sizes
(`drop`/`seen`/`seenr`; Polestar has no sample size and only quest-relevant
items), vendor/rep prices (`iprice`, `vp`, `vlim`, `rprice`), disenchant
mapping (`idis`/`dloot`), trainers and profession tables
(`trainer`/`tspell`/`prank`/`ptrn`/`recipe`/`skt`/`sla`/`smake`/`gnode`),
flight times (`ftime`/`ftimeEst`/`tcost`), Legacy (`legacy`/`lcrit`/`explore`),
reputation (`qrep`/`nrep`/`krep`/`rep*`), `kxp`/`gold`/`skin`, and merged
`qtext` dialog. Of those, the drop/prices/professions/travel/Legacy/reputation
groups are genuinely absent from Polestar and from EG Link (EG has quests,
creatures, objects, flights; no drop rates/prices/trainers/recipes/Legacy).

**What Polestar has that the addon lacks:** typed quest objectives/prereqs/
rewards/mechanics/steps, JSON Schema and per-file hashes, a compact 16 MB
package at a release tag, and a current clientBase 71346 (one behind, where
addon is exact 71542). Polestar is the better **world/quest base**; the addon
is the better **annotation/mechanics/profession/economy layer**.

**Do not duplicate what we already have:** every client-extract table
(`crit`, `ctree`, `mtree`, `ach`, `hol`, `area`, `taxi`, `iset`, `bpet`,
`toy`, `spell`, `talent`, `ttab`, `item`/`iinfo`/`iprice` where in wago 71542)
is already in our `wowf-1.60.1.71542.sqlite`; importing them adds licence and
size cost with zero new facts. Import only the delta tables.

---

## 9. Privacy / consent of recordings

- **What the collector records** (`ForeverDB_Collector/DBCollector.lua`
  header, seen 2026-12-22): game data only — loot counts, vendors, quests,
  NPCs, objects, map spots, pathing/flight times, dungeon runs, auction
  aggregates (seller count, never who), and “Only game data. Never: your
  character or account name, other players, chat, gold you own, settings.”
  In-game sharing broadcasts only to guild/group via hidden addon messages
  under a random collector id, never a name; `/dbc hub off` stops taking
  others' findings; every collector is a hub by default.
- **Sync app** (`sync-app/README.md`): “Only game data leaves the PC … No
  account: the app makes a random key on first start; the server only ever
  sees a hash of it and the name you choose.” The app has a small chatroom
  and nickname settings; server code (`server/src/`) stores users/presence
  and chat, but the repo does not ship the database. Sender IDs in committed
  files are `sha256(account).slice(0,12)` (`sync-app/lib/collector.js:115`),
  48 bits; `fixes.json` `_about_combtrustFull` explicitly notes that the
  12-char `combtrust` entries “can be brute-forced” and records the owner's
  full 20-hex ids in `combtrustFull` (1 value). Relayed senders use random
  12-char ids.
- **What is public in the repo:** `incoming/` 74 files (2,073,714 B),
  `combed/` 65 files (1,448,794 B), `recorded/` 4 files (747,621 B;
  maintainer's Questicus/CommandCenter accounts), plus `comb.json` (9,743 log
  entries) and `COMB.md`. They contain pseudonymous per-sender loot/spawn/
  dungeon/quest traces, localized player-recorded names, few realm keys (e.g.
  a rule-set string `Roleplay||6944`, an id not a name), and (in recorded
  quest text) game dialogue. I found no character/account names, emails, or
  chat in the committed JSON; I did find pseudonymous sender ids and
  location/behaviour traces that are not fully anonymised (short hash,
  long-lived per-account).
- **Consent mechanism found:** opt-in install/run of the collector and sync
  app; in-game guild/group sharing; `/dbc hub off`; no signed consent form,
  privacy policy, or deletion process in the repo (checked README,
  TRUST.md, sync-app README, collector headers). The project's checkup
  (`tools/comb.py`) holds unusual entries until a second player confirms and
  blocks junk senders; `COMB.md` at 2026-12-22 14:39: 74 checked, 65 combed,
  **48,587 kept, 9,496 held, 247 removed**, 32 sender ids.
- **For us:** if we consume only the published `forever.json.gz`, we
  inherit aggregate game facts, **not** raw recordings, and never need the
  repo's `recorded/`/`incoming/` files. If we ever mirror the repository or
  raw recording files, we would be republishing pseudonymous player traces —
  avoid; keep the artifact external and do not import the `meta.recordings`
  provenance beyond citing aggregate counts.

---

## 10. `fixes.json` as community annotations (never an oracle)

`fixes.json` (10,389 B, root, not inside the artifact) contains **94
directives in 17 keys plus 21 `_about_*` source lines**; the build reports
`meta.fixes = 65` applied. Counts by key: `classes` 38, `nyi` 16,
`dropnpc` 9, `ind` 8, `note` 6, `spm` 5, `combtrust` 3, `pre` 2, `spdel` 2,
`qg` 1, `qe` 1, `qeDrop` 1, `qgone` 1, `combtrustFull` 1, `races` 0,
`secret` 0, `combblock` 0. The `_about_*` lines cite their evidence: in-game
checks by the maintainer, user reports (2026-12-06), public guides
(conquestcapped.com, warcraft.wiki.gg, lfcarry.com, method.gg), and
Questicus V2 review notes (R-2, R-6, audits 2026-12-13). Some are
unverified-to-us community claims (guide-sourced spawn spots, class masks,
guild/quest trigger notes); `secret` is empty. They are applied last and
win over every source and recording in the build (`tools/build.py`), but
they are **annotations/corrections with a prose ledger**, not a per-row
signed oracle. If we import them, carry each `_about_*` line alongside the
fix, mark them `annotation:community_fix` with evidence text, and never let
them silently overwrite a client-derived value on our site; keep `fixes` out
of the base layer or in a separate diff view.

---

## 11. Risks

- **Provenance gap:** no per-field source; `src` only 4 entity tables; 421
  obj + 1 npc lack `src`; 825 npc + 76 quest stale keys; `client`/`terrain`/
  `kovarel` refs empty; `qrep` mixes names/IDs; `idis` maps to privately
  chosen server loot ids; README/artifact mismatch (`itIT` language missing,
  root `LICENSE-GPL.txt` missing, `forever.zip` TOC version stale).
- **Era divergence:** 4,564 objects (36.3%), 260 NPCs, 178 quests and 5 items
  are only from 1.12 server sources; no client names for NPC/objects; client
  `ItemSparse` subset is 19,470 rows vs our export's 25,300; iprice fallback
  differs 3.6% from our export on items outside wago.
- **Data quality:** player-recorded values with sparse sample sizes (only
  1.09% of drop links have `seen`); `seenr` 4-week only; 61.3% of drop links
  are rate-unknown zeros; `REPORT.md` disagreements (item.name 1,769);
  community fixes from guides; AI-assisted pipeline with a single human
  reviewer; rolling `latest` tag moves daily.
- **Licence/share-alike:** GPL-3.0 data + CC BY-SA 4.0 Drop Tables + MIT
  components + Kovarel permission (not independently verifiable) + Blizzard
  facts; must not relicense data as AGPL-3.0; keep external; notices must be
  carried; if owner wants zero Kovarel exposure, exclude `kovrep` and
  Kovarel gap-fills.
- **Privacy/consent:** raw pseudonymous player traces committed in the
  public repo (`incoming/`, `combed/`, `recorded/`) with 48-bit sender
  hashes; no formal privacy policy/consent text found; we must not mirror
  those files.
- **Liveness/bus factor:** 1★, created 2026-11-15, one human maintainer;
  data survives if abandoned (static pinned artifact), but new builds, source
  fixes and upstream pins stop.
- **Format:** positional arrays with no schema; 103.8 MB JSON / 776 MB peak
  RSS; Lua slices are addon-oriented; loc dominates size; no importer in the
  repo for our SQLite layout.

---

## 12. Verdict

**Consume — scoped, as a separate pinned annotation layer
(`world:foreverdb-addon`) for a named subset of delta tables; reference-only
for the rest; do not use it as the world base.**

Why consume (scoped), not ignore: the artifact is at our **exact build**
`1.60.1.71542` (and same QuestieDB pin `5a68449`), its client-derived fields
verify 100% on samples, and it uniquely provides drop rates with sample
sizes, vendor/rep prices, disenchant mapping, trainers/professions, flight
times, Legacy and reputation tables that Polestar and EG Link do not have.
The 25,272 shared drop-rate rows agree with Polestar within 1pp, and all
five local test suites + 261 Python checks pass.

Why scoped and not full consume: single-maintainer 1★ project, no per-field
provenance, 36% of objects only from 1.12 servers, 61% zero-rate drop links
with sparse sample sizes, positional-array format, Kovarel permission and
CC BY-SA share-alike. It must never replace `world:questie`/client data; it
can only be an annotation/second-opinion layer with layer-level provenance
and per-entity `src` badges. Client-extract tables (`crit`/`ctree`/…/`area`/
`taxi`/`iset`/`bpet`/`toy`/`spell`) duplicate our export — do not import
them. `fixes.json` and `REPORT.md` are annotations/evidence, never oracles.

**Named subset to consume (if the owner approves):** `drop` + `seen` +
`seenr`, `iprice` + `vp` + `vlim` + `rprice`, `idis` + `dloot` + `drule`,
`trainer` + `tspell` + `prank` + `ptrn`, `recipe` + `skt` + `sla` + `smake` +
`rmade` + `gnode`, `ftime` + `ftimeEst` + `tcost`, `legacy` + `lcrit` +
`explore`, `qrep` + `nrep` + `krep` + `rep*` (minus `kovrep`), `kxp`, `gold`,
`skin`, and optionally `qtext` as a text annotation (not primary text; EG
Link is newer and text-focused). Use `item`/`iinfo`/`npc`/`obj`/`quest`
only for ID resolution or entity-level `src` badges, not as base data.

**Smallest first step (one card):** pin
`foreverfraddons/forever-db@c739c0abd6a98f0e31c386e0c980b3390ca6abd8`
(`v2026.12.22.302`, hash `0c26da723291724e`); download `forever.json.gz`,
verify sha256 `939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee`;
import only the named subset into a private
`/home/ian/notthott-data/annot-foreverdb-c739c0a.sqlite` outside git with
provenance columns (`source='annot:foreverdb-addon'`, `source_commit`,
`target_build='1.60.1.71542'`, `data_hash`, `retrieved_at`, `source_mask`
where present, `seen` sample sizes); add the `THIRD_PARTY-NOTICES.md` section
with the attribution + CC BY-SA/Kovarel caveats; run the reproducible census
and sample diffs (§3) as acceptance evidence. No page/server changes in that
card.

**What evidence would change the verdict:**

- *Up to full consume/world-base:* per-field provenance or a schema in a
  later release; a stable tagged release (not rolling `latest`) at 71542; a
  second maintainer or published governance; Kovarel permission clarified
  for downstream redistribution; much lower 1.12-only object share.
- *Down to reference-only:* repeated build/test failures, maintainer
  abandonment before our card, licence/attribution objection, removal of the
  release artifact, a large conflict rate with our client export in a future
  build, or owner deciding GPL/CC BY-SA/Kovarel data cannot be imported.
- *Up for specific tables:* if a page card needs flight times / trainers /
  Legacy / professions, the verified subset is ready; if drop-rate sample
  sizes rise materially (`seen` coverage) or `fixes` gains audited evidence,
  trust in those annotations rises.

---

## Out of scope (explicitly not done here)

- No application code, importer, schema, server, UI, ask-engine, validation
  or test changes; no `world:foreverdb-addon` DB created in
  `/home/ian/notthott-data` (measurement scripts and clone live only in
  `/home/ian/notthott-external`).
- Did not edit `docs/evidence/TOOLS-LANDSCAPE.md` or `PLAN.md`; did not commit any data
  file, sqlite, Lua addon slice, or prototype script.
- Did not evaluate the ForeverDB addon UI, `ForeverDB_Nav*` navmesh,
  `ForeverDB_Collector`/sync-app server internals beyond privacy, the
  CurseForge distribution page, or the 12 upstream sources individually.
- Did not resolve compatibility of every licence with Blizzard's terms
  beyond the factual caveat; no legal advice is offered.

## Open decisions (owner must rule)

1. **Scope of consumption:** approve the named delta subset (recommended:
   drop/seen, prices, trainers/professions, flight times, Legacy,
   reputation, `qtext` as annotation) or defer all until a specific page
   card needs it? (This spike recommends the subset, not the full 160
   tables.)
2. **Kovarel exposure:** exclude `kovrep` and Kovarel gap-fills entirely
   (safest) or accept them under the project's GPL-3.0 assertion pending
   written permission? Who verifies the permission text?
3. **Layer naming/storage:** separate `annot:foreverdb-addon` SQLite outside
   git (recommended) vs folding rows into the world DB; and whether
   `src` entity masks become a UI badge.
4. **Provenance rendering:** approve the wording “ForeverDB addon
   c739c0ab…, build 1.60.1.71542, data hash 0c26da72…, source not recorded
   per field” and entity-level source chips; decide how 1.12-only objects/
   NPCs are flagged.
5. **Drop-rate display rule:** always show `seen` sample size when present
   and “rate unknown” for `0`; never show a 0% rate; show recorded vs
   merged-server rates distinctly?
6. **Conflicts/fixes:** treat `fixes.json` as community annotations
   (never auto-overwrite client/world values) — confirm read-only diff view
   and whether any fix is allowed into our base.
7. **Pin cadence:** pin this snapshot only, or re-pin on data-hash changes?
   Because builds are daily and `latest` is rolling, state who owns the
   re-diff/drift alarm if re-pinning is wanted.

## Smallest first slice (one card)

Download `forever.json.gz` at commit `c739c0ab…`, verify sha256 `939f51…`
and `meta.hash == 0c26da72…` / `meta.build == 2026-12-22`; parse with Python
stdlib and assert the census in Appendix A (160/160 counts; 153 non-empty;
7 empty) and the named-subset counts; import the named subset into a private
SQLite outside git with layer/commit/hash/build/retrieved-at columns and
`seen` sample sizes; run the §3 by-ID checks as acceptance evidence (item
19019, npc 288, quest 5; 200-item and 100-row samples; `crit`/`taxi`/`area`/
`bpet`/`iset` exact checks; `drule` 54/54; `ftime` 927/927; `drop`–Polestar
25,272/25,272 within 1pp); add the `THIRD_PARTY-NOTICES.md` paragraph with
GPL/CC BY-SA/MIT/Kovarel notes. No page/server changes.

---

## Reproducibility notes (scratch only, not committed)

- Clone: `git clone https://github.com/foreverfraddons/forever-db.git
  /home/ian/notthott-external/forever-db-clone` (full clone needed for
  history/tags; worktree 186 MB, `.git` 226 MB).
- Download: `curl -sSL -o forever.json.gz
  https://github.com/foreverfraddons/forever-db/releases/download/latest/forever.json.gz`;
  `sha256sum` = `939f51a1…2efee`; `gzip -dc` → `forever.json` 103,791,822 B.
- Measured with Python 3.14 (`json`, `sqlite3`, `csv`, `random`) from
  `/home/ian/notthott-external/forever-db-artifact/` (`measure1.py`,
  `measure2.py`, outputs `measure1.out` / `measure2.out`; appendix generated
  from the artifact); wago CSV fetched for `ItemSparse/csv?build=1.60.1.71542`
  (19,470 rows) to distinguish client-sourced from 1.12-fallback rows.
- Tests run against the clone: `python3 tests/run_tests.py` → 261 `ok`,
  exit 0; `lua5.1 tests/{collector_test,collector_two_test,api_test,
  bugreport_test,bugbutton_test}.lua …` → all exit 0.
- World-layer values were never printed into this report; only counts,
  table/field names, and IDs.

---

## Appendix A — full observed table list (`forever.json`, 2026-12-22, commit c739c0ab)

160 data tables + `meta` (14 fields); 7 zero-row tables marked `0`; `loc`
(10 languages) and `src` (5 keys) are extra top-level objects. Every count
equals `manifest.json`’s `counts` (exception: manifest `meta: 1`, artifact
`meta` has 14 fields).

```
abord 833 · ach 493 · agrid 6 · ahhouse 28 · ahprice 28
ahsales 17 · area 1421 · avend 136 · bpet 122 · bpitem 111
chestLock 830 · crit 3413 · ctree 6799 · ctun 104 · ctype 930
deskill 13 · dis 1 · dloot 37 · dng 239 · drop 11334
drule 54 · dstat 29 · enc 18 · explore 44 · fcost 19
fish 0 · floors 0 · fpath 1 · ftime 927 · ftimeEst 254
fvend 350 · gaps 172 · gevent 99 · gift 8 · glock 53
gnode 152 · gofish 33 · gofocus 2805 · gold 3134 · golock 830
hol 23 · idg 6 · idis 12112 · idrop 2766 · ieff 9049
iflight 2 · ihz 977 · iinfo 19470 · ind 502 · iprice 17618
iset 545 · item 32349 · itemx 0 · kovrep 41 · krep 626
kxp 1462 · lcrit 6 · legacy 6 · links 0 · lockpick 49
lockpicking 53 · lockpickingByLock 49 · meta 14 · mside 59 · mtree 2900
nevent 342 · nfac 7452 · note 6 · npc 15113 · nrep 1415
nspell 3861 · nsvc 3457 · nyi 504 · obj 12563 · odrop 3788
oskill 53 · osummon 0 · petstats 26 · prank 21 · ptl 0
ptrn 238 · qe 6105 · qflag 4991 · qg 5734 · qgone 55
qgreet 260 · qinfo 411 · qmiss 32 · qnoclient 782 · qrep 3670
qreplaced 17 · qrw 4236 · qsp 181 · qsrc 64 · qtext 6089
quest 6356 · qwk 145 · qx 6147 · rare 5 · rarenpc 414
rdisc 4 · recipe 2255 · repitem 43 · repkill 15 · repnpc 43
repquest 72 · resp 89 · rew 3305 · rfac 75 · rfaci 75
rmade 2242 · rprice 1517 · sbuild 1 · secret 0 · seen 3921
seenr 1885 · seff 4008 · sfitem 18 · sfobj 137 · sfocus 246
skin 60 · skt 2505 · sla 6265 · slagone 1121 · slaold 4
smake 3553 · sobj 436 · spell 33176 · spf 34 · spfar 67
spm 8713 · spw 15878 · spwz 15112 · spz 16548 · start 718
talent 432 · taxi 101 · tcost 313 · tgrid 6 · toy 22
train 3 · trainer 506 · treasure 213 · trn 15 · tset 9
tspell 1882 · ttab 27 · umaa 61 · umap 60 · vend 3826
vendx 28 · vlim 296 · vp 615 · walls 2 · wmo 1081
world 3136 · zbord 58 · zbordEd 1 · zcross 2 · zcrossDel 1
zsub 43
```
