# Forge run spike — Polestar Forge on this host (gamedata/data stages only)

Date: 2026-12-22. Host work done outside the repo under `/home/ian/notthott-external/`
(`polestar/`, `WoWDBDefs/`, `forge-spike/` — 1.2 GB + 92 MB + 49 MB, well under the
~10 GB cleanup threshold; nothing deleted). No repo code, `PLAN.md`, or the live demo
was touched. The walking grid / nav / route stages were **not** run (per card;
Leffe's maps are private/permission-only — see below).

Gate: the parent brief (`docs/evidence/QUEST-GUIDANCE-SOURCES.md`, t_730fafaf) says do not vendor
Forge *code*, but leaves Forge-the-tool open. This spike evaluates it as an external tool.

## Pins used

| Thing | Pin |
|---|---|
| Polestar | `c2aa758c307089675fc74a975ee6a5be452cca43` ("Merge pull request #7106") |
| WoWDBDefs | `8121761b42268d411e6bc2a3c9294e0c93c609e3` |
| Client | wowf `1.60.1.71542`, `_forever_`, read read-only from the Wine install |
| Our export | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (150 MB, hotfix-applied) |
| forge binary | `forge 0.2.0 (c2aa758c3)`, 47 MB |

Docs followed: `docs/FORGE.md` (build `cargo build --release -p forge` in `rust/`,
line 129; doctor/`POLESTAR_WOW_DIR` lines 143–266) and `docs/forge/data.md`
(gamedata export/hotfix/cache lines 105–139; data stage lines 146–178, 393–420).

## Commands run (exact, with timings)

```sh
git clone <polestar> /home/ian/notthott-external/polestar && git checkout c2aa758c307089675fc74a975ee6a5be452cca43
git clone https://github.com/wowdev/WoWDBDefs /home/ian/notthott-external/WoWDBDefs   # --defs / data/sources/wowdbdefs per data.md:58

cd /home/ian/notthott-external/polestar/rust
cargo build --release -p forge        # 3m16s wall, exit 0, max RSS ~2.97 GB (build.log)
                                      # only warnings: redundant package.homepage in forge-core/forge-navbuild manifests

/home/ian/notthott-external/polestar/rust/target/release/forge doctor
# remembered the Wine folder in ~/.config/polestar-forge/config.toml; no writes to the game folder

# gamedata exports (one per table, each ~0.25 s, stderr per table kept beside the CSV):
forge gamedata export --table <T> --out /home/ian/notthott-external/forge-spike/gamedata/<T>.csv --defs /home/ian/notthott-external/WoWDBDefs
forge gamedata hotfix                 # summary -> forge-spike/hotfix-summary.txt
forge gamedata hotfix --table ItemSparse --out forge-spike/hotfix-ItemSparse.csv --db2 --defs <WoWDBDefs>
forge gamedata hotfix --table Spell      --out forge-spike/hotfix-Spell.csv      --db2 --defs <WoWDBDefs>

# data stage only (no forge data fetch needed: run inside the checkout, which has data/sources):
forge data build --root /home/ian/notthott-external/polestar \
  --out /home/ian/notthott-external/forge-spike/data-forever \
  --defs /home/ian/notthott-external/WoWDBDefs --forever-tables client
# 240.30 s of forge work / 4m11s wall, exit 0 (data-build.log)
```

Notes that cost time: `forge gamedata hotfix --table …` without `--defs` fails with
`no WoWDBDefs checkout; git clone https://github.com/wowdev/WoWDBDefs data/sources/wowdbdefs, or pass --defs`
(exit 1) even when a checkout exists elsewhere — the flag is required unless the defs
live at `data/sources/wowdbdefs`. `forge doctor` run outside a checkout reports
`MISS data … or forge data fetch` (no data pack was fetched; the data stage ran from
the checkout instead, which is the documented alternative).

## `forge doctor` against the Wine client

- Finds the install via its remembered config (`~/.config/polestar-forge/config.toml`,
  set once with `--wow`/`POLESTAR_WOW_DIR` per FORGE.md:237–245) and reports:
  `wowf 1.60.1.71542 <- Forge reads this one (the Forever client)`, `ok Forever client … opens`.
- `ok Forever's quest data …/_forever_/Interface/AddOns/QuestieDB` — **the card's premise
  that AddOns is empty is stale** (parent brief corrected this too): Questie, QuestieDB
  and QuestieTrace are installed. QuestieDB is v1.1.16, `QuestieDB_Forever.toc` present
  (Interface 16001). So the Questie prerequisite was met; no addon install was needed.
- `note Leffe's saved walks not found: walks are priced on our grid alone` and
  `ok walking grid … forge build builds it from the client` — a full `forge build` was
  deliberately not attempted (grid/nav stages out of scope).

## Table-for-table comparison vs our pinned export

Counts are CSV-parsed rows (not `wc -l`, which overcounts Spell/ItemSparse because
text fields contain embedded newlines). "Ours-only" = IDs in our sqlite but not in
Forge's raw export; Forge-only was **0 in every table** — Forge's raw export is a
strict subset of ours.

| Table | Forge rows | Ours rows | Both | Forge-only | Ours-only | Forge CSV |
|---|---:|---:|---:|---:|---:|---:|
| Spell | 32,201 | 33,188 | 32,201 | 0 | 987 | 2.1 MB |
| SpellName | 32,201 | 33,191 | 32,201 | 0 | 990 | 825 KB |
| ItemSparse | 19,381 | 25,300 | 19,381 | 0 | 5,919 | 5.2 MB |
| Item | 31,986 | 32,080 | 31,986 | 0 | 94 | 1.4 MB |
| Creature | 180 | 190 | 180 | 0 | 10 | 12 KB |
| QuestV2 | 6,623 | 6,715 | 6,623 | 0 | 92 | 81 KB |
| AreaTable | 1,375 | 1,421 | 1,375 | 0 | 46 | 146 KB |
| TaxiPathNode | 10,965 | 10,965 | 10,965 | 0 | 0 | 751 KB |

### Hotfixes: does Forge read DBCache.bin?

Yes, but as a separate stage — **raw `gamedata export` does not apply hotfixes**:

- `forge gamedata hotfix` read `_forever_/Cache/ADB/enUS/DBCache.bin`:
  `version 9, build 71542, 172569 entries` (summary in `forge-spike/hotfix-summary.txt`).
- ItemSparse: 54,779 hotfix entries, 9,772 valid; `--db2` comparison reports
  2,150 rows compared with the DB2, **7,622 not in it**, and 223,597/223,600 values
  equal (99.91–99.95% per column). 5,830 of our 5,919 ours-only ItemSparse IDs appear
  in the hotfix rows — i.e. most of that gap *is* the hotfix additions we applied and
  a raw export misses. The remaining 89 are not explained by the hotfix file.
- Spell: 2,087 entries, 1,968 valid; 1,908 compared, only 60 not in the DB2.
  Our 987 ours-only Spell IDs (983 of them >1M) are **not** explained by hotfixes —
  Forge also skips TACT-key-encrypted sections (`no key here`; Spell: 494 records
  across 15 sections, ItemSparse: 90, Item: 94 — the Item gap of exactly 94 matches).
  So the Spell gap is a mix of encrypted-section skips and an unexplained remainder;
  do not claim "ours = Forge + hotfix" exactly.
- In Polestar's own pipeline, hotfix rows are fed to the *later* builders
  (`forge data codex` / `forge data gear` read `data/sources/hotfix/<build>/`, produced
  by `forge gamedata hotfix` — data.md:434–435). The `forge data build` stage itself
  reads the client's raw tables (`--forever-tables client`); its `meta.json` sources
  list the raw Forever client tables, with no hotfix source entry.

### Where Forge's output goes

- `forge-spike/gamedata/*.csv` (+ per-table `.stderr`) — raw client DB2 exports, 11 MB total.
- `forge-spike/data-forever/*.json` — the `data/forever` reference model, 34.6 MiB.
- `forge-spike/hotfix-*.csv` — decoded DBCache rows (RecordID, Status, PushID, table columns).

## What `forge data build` produced that our export does not have

`data-forever/` (34.6 MiB), built from the raw client tables **plus** QuestieDB
(Forever store), pfQuest, CMaNGOS classic-db (spawn heights/walks/objective counts)
and wago.tools Classic-Era tables (`meta.json` names every source, revision and licence):

| File | Entries | Notes |
|---|---|---|
| `quests.json` | 6,249 | 96.6% with giver, 96.7% with ender, 4,866 with XP (4,762 from Questie, 176 web fallback); 1,733 corrections applied |
| `npcs.json` / `objects.json` | 15,927 / 10,986 | 59% / 65% with spawns; `spawnz.json` holds 15,588 live + 84,994 Era spawn points |
| `items.json` | 26,909 | 24 MB — the item model behind Polestar's gear advice |
| `zones.json`, `factions.json`, `races.json` | 60 / 75 / 9 | hierarchy + map frames (53 Era + 59 Forever) |
| `moves.json`, `training.json` | — | NPC walks; trainer seeding |

Not produced (deliberately not run): travel timetables/boats/zeppelins
(`forge data travel`, needs the walking grid), gear/spec tables (`forge data gear`,
reads hotfix rows + Codex), nav legs (Leffe's private maps are absent and were not chased).

### Quest facts and the Questie addon

Because QuestieDB **was** installed, the build got them: meta counts
`questieQuests: 6150, questieOnlyQuests: 1898` — i.e. 1,898 of the 6,249 quests are
Forever-only facts that exist only in the addon's baked store, plus 4,866 quest-XP
values. Per data.md:1104, without the addon (or `--no-questie`) the build proceeds
with fewer quest facts and corrections still apply — the missing layer would be
exactly those QuestieDB-only quests/NPCs/objects/items and their spawns/objectives.
Dynamic corrections were applied as documented: 9 providers × Horde/Alliance ×
9 classes, 396 fields kept from the store, 0 writes skipped (data-build.log).

## Blockers / roughness found

1. `--defs` is effectively mandatory for `gamedata hotfix --table` outside
   `data/sources/wowdbdefs`; the error is clear but the run fails hard (exit 1).
2. Encrypted DB2 sections are skipped with a stderr note per section and the affected
   chunks left zero-filled — usable, but a raw Forge export silently carries holes
   (e.g. Spell) that our exporter does not have.
3. `forge doctor` outside a checkout says `forge build cannot run yet` until a data
   pack is fetched into `~/.local/share/polestar/data-pack`; inside the checkout the
   same binary's data stage works with no fetch.
4. The public data pack (`forge data fetch`) was not needed and not fetched, so its
   size/licences were not re-verified here; `data build`'s own source licences are in
   `meta.json` (pfQuest MIT; CMaNGOS GPL-3.0 facts-only; QuestieDB: no licence file,
   "treat as all rights reserved" per its meta entry — facts were read locally only).

## Verdict

**Keep Forge as an external, pinned tool — for two narrow jobs; do not vendor its code
(GPL-3.0-only) and do not replace our exporter with it.**

1. **Hotfix decoder (clear win).** `forge gamedata hotfix --table <T> --db2` turns
   DBCache.bin into comparable CSV rows with a built-in DB2 diff report. A pinned
   import could consume `hotfix-<table>.csv` (+ the summary) as provenance evidence
   for exactly which rows our DBCache application added/changed per build — better
   evidence than our own applicator's word. This is the cheapest, highest-value use.
2. **Independent CASC/DB2 cross-check.** Its raw exports are a strict subset of ours
   with zero Forge-only IDs in 7/7 differing tables — good evidence our export is not
   missing client rows, with the gap attributed (hotfix adds, then encrypted-section
   skips). Useful as a release-gate check, not as a data source.

**Not worth adopting as a source (yet):** the `data/forever` model is 34.6 MiB of
QuestieDB/pfQuest/CMaNGOS-derived JSON whose quest/NPC/object facts largely overlap
the `world:polestar` (forever-db) and `world:questie` layers we already imported.
Before considering it as another annot/world input, diff its `quests.json` against
those layers field-by-field; the likely unique residue is spawn heights, moves, and
the 104 web-XP fallbacks. Travel/gear stages were not run and stay out of scope until
a card names a consumer for them.

Outputs kept outside the repo: `/home/ian/notthott-external/forge-spike/` (logs,
`gamedata/` 11 MB, `data-forever/` 35 MB, hotfix CSVs), Polestar clone + `target/`
(1.2 GB), WoWDBDefs (92 MB). Nothing in the repo but this file.
