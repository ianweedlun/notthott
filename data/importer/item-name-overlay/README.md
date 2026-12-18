# Magister's Regalia named-item overlay

A pinned, named dataset the read-model build (`data/importer/scripts/wow_read_build.py`)
joins additively into `r_items`. It holds exactly the eight ids 16682–16689 of
[Magister's Regalia](https://www.wowhead.com/forever/item-set=181/magisters-regalia),
one set, one encrypted-chunk family.

## Why it exists

`ItemSparse.csv` is the importer's only name source. At the
`client-oracle@1.60.1.71427` re-pin its chunks for these eight ids read back
TACT-encrypted, so no name, quality or sell price reached `wow_forever.db`, and
`r_items` lost the rows. `Item.csv` still carries all eight (with their icon
file data ids) and `ItemSet.csv:17` still names the set. The hole then propagated
to the rendered tree and both indices: `/item/16682/` was a static 404.

This is a **data-source regression**, not a renderer bug. The overlay is a
named dataset with its own `source_db`, never a Wowhead name injected into a
client table, never a hardcoded page in the renderer, and never a silent edit to
`wow_forever.db` (a downloaded artifact the refresh replaces wholesale).

## What is pinned

`source.json` declares the sha256 and version of `magisters-regalia.json`; a
mismatch or an unreadable manifest refuses the build by name. It also declares
`sell_price_source_build` and `sell_price_source_built_at` — the KB build and
read-model stamp of the historical tree the prices are pinned to — and the
build refuses if the dataset's own `sell_price_source` sentence does not name
both. The build records them in `read_model_meta`; the data layer gives ONLY
the `sell_price_copper` field that tree's age, and the renderer prints a fixed
standing (`pinned to KB <build> · built <date>`) through the existing
`Receipt.age` hatch instead of "same build" from the assembly stamp. The other
claim rows and the `max_durability` receipt are unchanged. The build records
the overlay's file, sha256, version and row count in `read_model_meta`, and every
row carries `source_db = magisters-regalia-overlay`, `source_table = items`,
`source_id = <id>` and the items group's own `built_at`.

Names, `Armor` class, `Rare` quality and the icon for 16682 are corroborated by
the Wowhead WoW Forever page for
[Magister's Boots](https://www.wowhead.com/forever/item=16682/magisters-boots)
and its set page. **`sell_price_copper` is pinned to ONE named source**: the
pre-`#623` rendered tree (`KB build 1.60.1.71346`, read model built at
`2026-12-14T15:30:03Z`), which carried all eight rows and their per-id
`sell_price_copper` claim values. The Wowhead page prints `14211` for 16682
while that tree prints `14582`; the disagreement is recorded in the dataset's
`sell_price_conflict` field and in the changelog, not resolved by a guess or a
mix of two sources. `max_durability` is NOT in this dataset: the existing
sha256-pinned CMaNGOS durability extract already carries all eight values
(16682 = 40), and the build joins it exactly as it does for every other item.

## Scope and precedence

The overlay only **backfills**: an id the KB already names keeps its KB row, its
KB stamp and its evidence — the overlay never overrides. An absent or corrupt
overlay is a named absence recorded in `read_model_meta`, never a silently
dropped input. No slot, stats, item level, required level, source or Wowhead
citation is added to the item page; those are absent by design (owner ruling
§2, `docs/decisions/2026-12-14-owner-directives-late.md`).
