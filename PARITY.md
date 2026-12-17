# Parity register — notthott vs Wowhead

Seeded beside `CAPABILITIES.md` for the Wave 2 trust-surface batch
(roadmap 2026-12-14, Wave 2 row 4). The rule from the idea inventory
("Release definitions", Dec 7): parity is a **per-behavior register**,
never a blanket claim of "feature-complete". Every row is one of:

- **same** — the behavior exists and is comparable on the axis named.
- **better** — the behavior exists and notthott is ahead on the axis named
  (usually provenance, age, or the answer's shape).
- **absent-with-reason** — not built; the reason is named and carries a
  return condition. An absent row without a reason is a cut, not a parity
  row, and does not belong here.

This is a seed, not an audit: rows are added as capabilities ship and as
the Wowhead surface is measured. A row that cannot name its axis is not
yet a parity claim.

## The register

| # | Wowhead behavior | notthott now | verdict | axis / why, and return condition |
|---|---|---|---|---|
| 1 | Item page: name, class, level, quality, stats, source | item pages shipped (`/item/<id>/`), fields from the client build with receipts | **better** | The values are comparable; the receipt ("The game files say … · built … · N days old") and the named gap are new. Return condition: none for the values; the receipt matrix grows with fields. |
| 2 | Item page: icon, image, tooltip-ish data | client icons from the client's own CASC extraction, stamped `data-tier=client` + build pin | **better** | Art provenance is the site's own extraction, not a hotlink. Return condition: none; a missing icon is a named sentence, not broken art. |
| 3 | Item search: name/id lookup | `/search/` with ranked name/id results and a bounded inline index | **same** | Comparable lookup; the bounded pane degrades visibly instead of pretending. |
| 4 | Item search: faceted filters (the 40-checkbox panel) | editable parse chips + facets that grow from the result set | **better** | The owner's ruling: Wowhead's item search is "a UX disaster". The parse is shown as editable chips; facets count the result set, not a fixed panel. Return condition: a facet that needs server-side aggregation or a dimension the result set cannot carry — then a named filter, not a silent panel. |
| 5 | Search: typo tolerance / fuzzy matching | substring + id/range, deterministic, no model | **same** on exact names; **absent-with-reason** for fuzzy/edit-distance | Fuzzy matching needs a corpus and a measured false-positive policy; not built. Return condition: a measured recall/precision run on the 68-probe corpus before any fuzzy intent. |
| 6 | Natural-language question answering | `/ask/` deterministic menu, no model, no guess | **better** on honesty; **absent-with-reason** on open-ended answers | The site answers with a routed page or a named refusal; it does not invent prose. Return condition: a model would need the no-model contract waived by the owner; not proposed. |
| 7 | Drop rates / drop tables | server drops where the world dump carries them; KB only where silent | **same** where the source exists; **absent-with-reason** for community-rate aggregates | No volunteer telemetry yet: a small base yields meaningless rates. The addon is the path. Return condition: addon base size + visible denominators (observations, not just rates). |
| 8 | User comments / revision history on pages | the Moonbrook Archive: a deterministic fictional cast, explicitly not data | **absent-with-reason** | No comment harvesting or licensing; the archive is provenance-safe fiction, never presented as player data. Return condition: owner-licensed community content with a citation and a delete path. |
| 9 | Guides / walkthroughs / databases of strategy | no guide content; quest data from the KB only | **absent-with-reason** | Guides are prose the site does not author or copy. Return condition: a licensed guide corpus with attribution. |
| 10 | Auction house / market prices | market pages not shipped; first snapshot pinned (PR #545, 104,290 entries) | **absent-with-reason** | The snapshot is data, not a live market; freshness display ships first. Return condition: `/market/` with an "as of" per price and the snapshot/build stamp. |
| 11 | NPC / vendor pages | not shipped | **absent-with-reason** | The tier-2 server world dump is the authority; the server world DB re-stage is the blocker (roadmap Wave 3). Return condition: server DB staged and the NPC page gate green. |
| 12 | Character armory / profile | `/character/` from a visitor's exported character state; armory census done (18 paths) | **better** on privacy | No user data server-side; the visitor's dump is read in the browser. Return condition: none for the export path; live armory integration would need account consent, not proposed. |
| 13 | Profession / recipe calculators | spell & recipe pages; no calculator | **same** on recipe data; **absent-with-reason** on calculators | A calculator needs the full reagent/cost matrix and a defined output; the recipe page carries the data. Return condition: a calculator gate with fixture recipes. |
| 14 | Timeline / hotfix history | not shipped | **absent-with-reason** | Needs two censuses of the same tables to diff. Return condition: the census ladder (levels 0–1 shipped) plus a diff gate. |
| 15 | Report / bug submission | not shipped; no server-side user data | **absent-with-reason** | The site's hard rule is zero server-side user data. Return condition: a client-side report with no upload, or an owner decision to add a consented path. |
| 16 | Comparison / "which is better" tools | not shipped | **absent-with-reason** | Comparisons need a scored axis and a source per axis; the site does not invent rankings. Return condition: a named axis with per-tier sources and a computed receipt. |
| 17 | Data download / raw dumps | not shipped | **absent-with-reason** | The pipeline is internal; redistribution of game data is restricted. Return condition: an owner decision on what may leave the site, with attribution. |
| 18 | Mobile-first layout | 390px is a first-class test width in the design gate | **better** | The design system ships one bounded-centered column and the a11y gate measures at 390px. Return condition: none. |
| 19 | Item page: "Reward from" related table (quests that reward the item) | bottom relation table `Reward from (N)` from the persisted `r_quest_rewards` store; every row links our own quest page; a table with no rows is omitted | **same** | The relation is game data: the KB's own quest sources plus the pinned polestar `quest_reward.jsonl` (item and choice rows; reputation rows are not items). Item 19019 renders `Reward from (1)` — quest 7787 "Rise, Thunderfury!" — the same count Wowhead shows. Return condition: a reward relation Wowhead shows that the pin cannot reproduce → re-pin the dataset; never scrape the page. |
| 20 | Item page: "Transmogrified with" related table (Wowhead-curated item pairings) | not built | **absent-with-reason** | Discovery (t_7c06fc0f, 20 captures) found the tab is a Wowhead-curated pairing — a sword listed beside Naxx T3 cloth — not a relation the game data carries; our client pins hold nothing that reproduces it. Return condition: an owner-licensed export of the curated pairings, with attribution. |
| 21 | Item page: "Outfits" related table (community transmog outfits) | not built | **absent-with-reason** | Community user content on Wowhead, not a game-data relation: `TransmogSet*` exists in the census only (not in the 35-table pin) and copying community outfits would be unlicensed. Return condition: licensed outfit data, or our own visitor-submitted outfits with consent. |

| 22 | NPC page: "Drops" related table (items the NPC drops) | bottom relation table `Drops (N)` from `r_npc_drops`; every column keeps its receipt, every item cell links our own item page; a drop-less NPC keeps its named absence, not an empty table | **same** on row existence; **absent-with-reason** on drop percentages | The rows are the pinned world dump's; 4,186 NPCs carry drop rows in build 1.60.1.71427. The chance column is printed verbatim where the source carries one and no observation denominator is invented (row 7). Return condition: observation counts from the addon, as in row 7. |
| 23 | NPC page: "Sells" related table (vendor stock) | bottom relation table `Sells (N)` from `r_npc_vendor`, with this page's stack / per-standing price / barter / receipt columns | **same** where the EG Link snapshot holds the NPC; **absent-with-reason** where it does not | The snapshot records only the standings it observed and only 176 NPCs in the pin; a missing standing is a named absence, never 0c. Return condition: a complete vendor snapshot, or the server DDL as the authority. |
| 24 | NPC page: "Starts" / "Ends" related tables (quests the NPC begins or turns in) | two relation tables — `Starts (N)` and `Ends (N)` — from the corpus's `start_npc` / `end_npc` columns; a quest that both starts and ends here appears in both | **same** on the relation's shape; **absent-with-reason** on the join's completeness | The merge carries the giver's *name*, not a stable id (1,143 quests name a start NPC by a name a roster row also carries); a quest whose giver name matches no roster row still renders nothing there, so a complete table is not claimed. Return condition: start/end npc ids in the corpus, then the join is id-exact. |
| 25 | Quest page: "Rewards" table (items a quest hands out) | the `Rewards` block inside `Pays` is a relation table with a real row count (`Rewards (N)`) and in-tree item links | **same** | Same persisted `r_quest_rewards` rows that feed the item page's `Reward from`; 1,885 quests carry them. The quest's `Related` strip holds no sourceable tab (brief: only UGC there), so this is the quest page's one relation table. Return condition: a sourceable quest relation the brief did not find. |
| 26 | NPC page: "Pickpocketing", "Abilities", "Outfit" tabs | not built | **absent-with-reason** | No NPC↔pickpocket loot table, no NPC↔spell extract and no abilities table; `Outfit` is the same community UGC as the item `Outfits` tab (row 21). Return condition: a pinned NPC ability/pickpocket extraction, and licensed outfit data for the third. |
| 27 | Object, item-set, faction and profession pages | not built — no route renders them | **absent-with-reason** | The renderer has no `/object/`, `/set/`, `/faction/` or `/profession/` route (`r_sets` feeds search only), and no object or faction source is pinned; building a table on a page that does not exist is not a parity claim. Return condition: a route and its pinned source land first (the set data is the cheapest of the four). |
| 28 | Spell page: "Taught by", "Used by NPC", "Used by Item", "Modified by" related tabs | not built (the recipe `Reagents` body table already renders from `r_recipe_reagents`) | **absent-with-reason** | No NPC↔spell trainer table (SkillLineAbility gives professions, not trainers), no NPC ability table, and no verified talent/rank join; `ItemSparse` on-use spells are unwired. Return condition: a pinned trainer/ability extraction with a verified count before any table promises one. |

## How a row changes
- A capability flips in `CAPABILITIES.md` and this register in the same
  change; the row's verdict is re-asked, not inherited.
- An "absent-with-reason" row may become "same"/"better" only with the
  return condition named in the change and the gate that proves it.
- A row that becomes a cut (no return condition) leaves this register and
  appears in the keep/cut ruling instead. It does not stay here as a
  fake parity row.

The register is a claim surface: every row is checkable against the
capability it names, and the design gate's receipt rules are what make
"better" testable (a value without a source and an age is not a value).