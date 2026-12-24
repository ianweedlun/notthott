# docs/evidence/REPUTATION-PAGES-BRIEF.md — reputation pages: factions, rep-reward quests, conflict ledger (docs only)

**Status:** brief for the reputation wedge (PLAN.md §18 C), docs only. This file writes no code, edits no existing doc, creates no cards, and changes no ORACLE rule.
**Date:** 2026-12-23 · **Author:** fry · **Card:** `t_f8b0c72f` (root, independent of the quest-slice and ORACLE cards)
**Anchor:** client build **`1.60.1.71542`** (live wowf), locale **enUS**, product **wowf**. Code probed at **`d652b25`** (the SHA the running slice reported); main advanced to `a1e26b3` during research, and this brief touches none of that drift.
**Sources read-only:** `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (156,950,528 B), `oracle-v1-2026-12-22.sqlite`, `world-questie-5a68449a377a-v2.sqlite`, `world-polestar-2026.12.1.sqlite`. All opened `mode=ro`; no writes, no export edits, no expected-CSV edits.

**Text rule for this file:** no extracted world-layer text values are quoted. No faction names, quest titles, NPC names or descriptions appear here. Records are identified by ID and role; example labels are synthetic (`Faction A`, `Quest A`, `NPC A`). Every number is a count, a schema fact, or a structural fact from the pinned sources. Faction IDs and quest IDs are used as identifiers, which the data-boundary rule allows.

**Settle vs inference:** the scope counts (253 / 2,644 / 1,850) come from the requester and were re-measured here; they are settled. The hub default, the conflict-chip treatment, the page size, and the card order are my recommendations, not owner rulings — they are listed as open decisions where an owner must rule.

---

## 0. Answer in one paragraph

Reputation pages are feasible on held data, and the binding constraint is presentation and provenance, not coverage: the client export has **253** `Faction` rows and **no quest-keyed faction-reward table** (`QuestFactionReward` is 2 rows keyed by ID with 10 difficulty columns and no faction key; `QuestV2` has 3 columns), while the Oracle carries **2,644** quests with a reputation-reward list (**8,370** faction–quest pairs across **41** factions) and a **1,850-row** reputation-conflict ledger against Polestar. So `/reputation` can be an honest 253-row faction index with per-faction reward counts, `/factions/{id}` a record page that projects that faction's quests from the chosen QuestieDB v2 list, and the existing `/quests/{id}` page already has the data but renders it as plain text with raw JSON in the drawer. The work is: one SSR index + one record page + three read-only API paths, one synthesised value per field, conflicts only in the closed drawer, and a correction to the quest page's rep rendering (links, list form, readable drawer, pinned build/locale on derived names). The smallest honest first slice is the 253-row faction table plus its API and one QA round — no quest list, no faction detail — because that proves counts, pagination, empty-vs-missing, SSR/JS-off parity and the API contract on the smallest surface.

---

## 1. Scope, pins, and boundaries

### 1.1 Pins and sources

| Layer | Pin | What this brief uses it for |
|---|---|---|
| Client export | `wowf-1.60.1.71542.sqlite`, build `1.60.1.71542`, key `8974db196b2e67b4609f41ce1a88f552`, `enUS`, dbcache `applied` (sha `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`), 1,165 tables (1,161 data + 4 exporter metadata) | `Faction`, `FactionTemplate`, `FactionGroup`, `ItemSparse.MinFactionID`, `QuestFactionReward`, `QuestV2`, `AreaTable` for zone names |
| Oracle synthesis | `oracle-v1-2026-12-22.sqlite`, rules v1, generated `2026-12-22T21:13:46Z`, 6 tables | `quests` (6,362 rows) and `oracle_conflicts` (4,986 rows), including the 1,850 reputation rows |
| World: QuestieDB v2 | `world-questie-5a68449a377a-v2.sqlite`, commit `5a68449a`, target build `1.60.1.69893` | `quests.reputation_reward` (2,644 rows) — the chosen rep list and the source of the 1,850 conflicts |
| World: Polestar | `world-polestar-2026.12.1.sqlite`, `data-v2026.12.1` / `ca47a794…`, build `1.60.1.71346` | `quest_reward` where `kind='rep'` (3,052 rows / 2,485 quests) — the losing layer in the ledger, drawer only |

**Method:** `count(*)`, `count(distinct …)`, null/empty counts, `group by` checks, and JSON parsing of the stored reputation lists. No text values were copied out. The live slice was run locally against the private DBs (`/api/v1/manifest` reported build `1.60.1.71542`, locale `enUS`, code `d652b25`); `/reputation` and `/factions/{id}` returned 404, and `/quests/6`, `/quests/822`, `/quests/1` plus their API JSON were probed for current behaviour.

### 1.2 Data boundary and honest states

The repo rule applies: **no bulk export, no Blizzard data in git, no world-layer text fixtures.** This brief therefore carries counts and IDs only. Implementers must use synthetic labels in fixtures and tests, and must not paste real faction/quest/NPC text into code, tests, or docs.

Three states must stay distinct everywhere:

- **empty** — the column/row exists with a blank string (e.g. 194 `Faction.Description_lang = ''`).
- **missing** — no row, no column value, or the layer has nothing for the entity (e.g. 212 factions with no reputation-reward quest; 443 rep quests absent from the client `QuestV2`).
- **not in export** — the entity is outside the pinned client build/table (e.g. a world-only quest is "not listed in this client export's QuestV2 table").

These render differently (see §4.5). They must never collapse into "none" or a blank.

### 1.3 What this card is / is not

This is a **brief**, not an implementation. It specifies routes, render contracts, API parity, acceptance and a card split for the engineers/QA who will build and test it. It does not edit `server.py`, `openapi.yaml`, `PLAN.md`, `ORACLE.md`, `FEATURES.md`, or any other doc, and it creates no kanban cards.

---

## 2. What exists today (measured, not assumed)

### 2.1 Routes and nav

Against the local slice at `d652b25`:

| Route | Status | Note |
|---|---|---|
| `/reputation` | **404** | Not routed; nav has no Reputation link (nav line carries Quests/Spells/Items/NPCs/Objects/Zones/Dungeons/Sets/Ask/Corrections/Embed/API) |
| `/factions/{id}` | **404** | Not routed; `/factions` also 404 |
| `/quests/{id}` | 200 | Live; rep rewards render as plain text today |
| `/api/v1/quests/{id}` | 200 | Live; carries `reputation_rewards` and `reputation_reward_named` |
| `/api/v1/reputation`, `/api/v1/factions/{id}` | **404** | Not implemented |
| `/zones`, `/dungeons`, `/item-sets`, `/quests` | 200 | Existing index patterns to reuse (see §2.4) |

So the brief is additive: two new page routes, three new API paths, one nav link, and a fix to an existing page's rep block.

### 2.2 Current quest-page rep rendering (live probes)

Probed with the private DBs wired (`--oracle` + `--world-db`), on the pinned export:

- **`/quests/6`** (a rep quest with a ledger conflict): the field row renders one faction as plain text — `<name> (faction ID 72): 75` — not a link, not a list. The "Where this came from" drawer shows the chosen layer/build and, for the conflict, raw JSON:
  `also in world:polestar: [[72,150]] · build 1.60.1.71346` / `chosen: world:questie: [[72,75]]`.
  The named-field provenance row reads `layer derived · build — · status available`.
- **`/quests/822`** (a rep quest not in the client `QuestV2`): five pairs render as one comma-joined plain-text string (`<name> (faction ID 67): 12.5, …`), and the "In this client export" row says it is not listed, with a build-pin gap note `1.60.1.69893 vs 1.60.1.71542`.
- **`/quests/1`** (no rep reward): the row renders `not available — No layer records a reputation reward for this quest in the Oracle synthesis.` That is the right empty/missing voice and should be the pattern.

**Defects this brief must fix in the quest page (R3):**

1. Rep pairs are one escaped text blob; faction names are not linked to `/factions/{id}`, and a multi-faction list is not visually a list.
2. The drawer shows raw JSON (`[[72,150]]`) with no names, no pair-level diff, and no statement that the two lists are whole-list comparisons rather than per-faction alternatives.
3. The derived-name provenance carries `build —` and `locale —`, although the names come from the client `Faction.Name_lang` at build `1.60.1.71542` / `enUS`. The build/locale pin must be populated, not left blank.
4. The render has two append sites for reputation rows (the raw fallback and the named-or-raw render), so the acceptance test must assert exactly one rep row per quest and the implementation must merge them into one rather than relying on which branches run.

These are current-code observations, not ORACLE rule changes. The fix is display/provenance only; the stored oracle rows are untouched.

### 2.3 Current API shape for a rep quest

`GET /api/v1/quests/6` returns (abridged, keys only):

- `fields.reputation_rewards` = `[{"amount": 75, "faction": 72}]` — raw IDs/amounts, the chosen QuestieDB v2 list.
- `fields.reputation_reward_named` = `[{"faction_id": 72, "faction_name": "<name>", "amount": 75}]` — names resolved from the client `Faction.Name_lang`; order and values mirror the raw list.
- `provenance.reputation_rewards` = `{layer: "world:questie", source: "oracle:quests.reputation_rewards", build: "1.60.1.69893", status: "available"}`.
- `provenance.reputation_reward_named` = `{layer: "derived", source: "derived: client Faction.Name_lang names for oracle:quests.reputation_rewards faction ids", build: null, locale: null, status: "available"}`.
- `oracle_conflicts` = one row: `{field: "reputation_rewards", chosen_layer: "world:questie", chosen_build: "1.60.1.69893", other_layer: "world:polestar", other_build: "1.60.1.71346", …}`.

`/quests/822` has the same shape with five pairs and one conflict. The named list is the right display contract; the raw list is the stored field. The API must not gain a third "both layers" array.

### 2.4 Index/browse patterns to reuse

The server already has a generic index (`_index_html`, `INDEX_PER_PAGE = 50`) and a browse/filter index (`_parse_browse_params`, `BROWSE_MAX_PAGE_SIZE = 100`, `_INT_RE`, 400 on invalid params, filters omitted when their column is absent, "Showing X–Y of N", Previous/Next pager). `/zones` is the live 1,421-row example (`Showing 1–50 of 1,421 zones`). The reputation/faction pages should reuse these conventions rather than invent a new pager or a new error style:

- 50 per page by default, `page` ≥ 1, `page_size` 1–100, invalid values → 400 with a specific message; page beyond the last → 200 with an explicit "beyond the last record" empty state and the true total (not a 404).
- Server-rendered rows and pagination links; no JS required for any row, filter, or page.
- Filters built only from measured columns; a filter with no data is omitted, not shown dead.
- No hardcoded counts in the template; every total comes from the query.

---

## 3. Data census (counts only)

### 3.1 Faction (client `Faction`, 253 rows)

| Fact | Count |
|---|---:|
| `Faction` rows | 253 |
| Rows with a non-empty `Name_lang` | 253 (0 NULL/empty) |
| `Description_lang` non-empty | 59 |
| `Description_lang` empty string (`''`) | 194 |
| `Description_lang` NULL | 0 |
| `ReputationIndex` > 0 / < 0 / = 0 | 74 / 178 / 1 |
| `ParentFactionID` nonzero (all resolve to a `Faction.ID`) | 24 |
| `ParentFactionID` zero | 229 |
| `Expansion` nonzero | 0 (all 0) |
| `FriendshipRepID` / `RenownFactionID` / `ParagonFactionID` nonzero | 0 / 0 / 0 |
| Rows in `FactionTemplate` | 454 |
| Distinct `FactionTemplate.Faction` with `Faction > 0` | 210 |
| `FactionTemplate` rows with `Faction = 0` | 1 |
| `FactionTemplate.FactionGroup` values in 1–4 (resolve to `FactionGroup` 1–4: Player/Alliance/Horde/Monster) | 156 rows |
| `FactionTemplate.FactionGroup` values 0/5/7/8/9 (no `FactionGroup` row) | 298 rows |
| `ItemSparse.MinFactionID > 0` rows / distinct factions | 521 / 25 |
| Internal/template rows (IDs 1–9, 14, 2794, 2795: the `PLAYER, …` race/renown entries plus `Creature` and `Monster`) | 12 |

`Faction` also carries `ReputationBase_0..3` / `ReputationMax_0..3` (difficulty-indexed) and bitmask columns (`ReputationClassMask_0..3`, `ReputationFlags_0..3`, `ReputationRaceMasks*`). The bitmasks are raw enums/masks and must not be rendered as rows (repo RED-6b). The base/max columns are usable only if labelled as difficulty-indexed thresholds; the brief recommends omitting them from v0 to keep the page about rewards, not class tables.

`FactionGroup` has 4 rows (1 Player, 2 Alliance, 3 Horde, 4 Monster), but `Faction` has no group column and `FactionTemplate.FactionGroup` is not a clean FK (0/5/7/8/9 unmapped). A faction's group must therefore be shown only as a template relation with resolved/unresolved counts, never asserted as the faction's own alignment.

### 3.2 Reputation rewards (QuestieDB v2, target `1.60.1.69893`)

| Fact | Count |
|---|---:|
| Quests with a non-empty `reputation_reward` | 2,644 |
| Faction–quest pairs (sum of list lengths) | 8,370 |
| Distinct factions appearing in rep rewards | 41 |
| Quests with 1 pair / ≥5 pairs / max pairs | 1,145 / 1,291 / 11 |
| Quests with a giver / a finisher / both / neither | 2,640 / 2,640 / 2,640 / 4 |
| Duplicate faction within one quest's list | 0 |
| Negative amounts present (loss rewards) | yes — the list can contain negative values; render sign, do not treat as missing |

All 41 faction IDs resolve to a client `Faction` row (0 unresolved). That is why the derived-name step has a 100% resolution rate today; the brief still requires an explicit "name not resolved" state for future data.

Top five factions by distinct rep-reward quests (ID: quests): **69: 715**, **72: 700**, **47: 690**, **469: 685**, **54: 685**. Of those quests, the share with any reputation-conflict ledger row is 670/715, 658/700, 652/690, 669/685, 653/685 respectively (93.7–97.7%). Across all 41 factions, 7,337 of 8,370 pairs belong to a conflicted quest (87.7%).

### 3.3 Polestar and the 1,850-row ledger

| Fact | Count |
|---|---:|
| Polestar rep quests (`quest_reward.kind='rep'`, distinct quest) | 2,485 |
| Polestar rep rows | 3,052 |
| Polestar distinct factions in rep rows | 43 |
| Polestar negative rep rows | 69 |
| QuestieDB rep quests ∩ Polestar rep quests | 2,247 |
| QuestieDB-only rep quests | 397 |
| Polestar-only rep quests | 238 |
| Oracle quests with a reputation list | 2,644 |
| Oracle reputation conflicts (`kind='quest'`, `field='reputation_rewards'`) | **1,850** |
| Distinct quests behind those 1,850 rows | 1,850 (one row per quest) |
| Rep quests with no conflict row | 794 |
| Overlapping quests that agree | 397 (2,247 − 1,850) |
| Oracle total conflicts (all fields) | 4,986 (item 1,813, npc 398, object 43, quest 2,732) |

Every one of the 1,850 rows is `chosen_layer = world:questie`, `chosen_build = 1.60.1.69893`, `other_layer = world:polestar`, `other_build = 1.60.1.71346`, `rules_version = '1'`, with non-null chosen and other values and no chosen == other. The conflicts are whole-list disagreements: across the 1,850 quests, comparing the chosen list to the Polestar list pair-by-pair gives **247 pairs at the same amount, 2,007 pairs with a different amount, 5,083 pairs only in the chosen layer, and 61 pairs only in Polestar** (7,398 pair comparisons). That pair-level split is a derived presentation summary for the drawer, not a new ledger row and not a second source.

### 3.4 The client-side gap (why every rep reward is a world-layer synthesis)

- Client `QuestFactionReward`: **2 rows** (IDs 1–2), columns `ID` + `Difficulty_0..9`; no faction column and no quest-faction key. It is not a quest→faction reward map and supplies no faction IDs.
- Client `QuestV2`: **3 columns** (`ID`, `UniqueBitFlag`, `UiQuestDetailsThemeID`), 6,715 IDs. It carries no reward or faction data.
- There is no other client table with `faction` in the name: `FactionGroup`, `Faction`, `FactionTemplate`, `QuestFactionReward`.
- Consequence: the client export stores no quest-keyed faction reward. The chosen rep list is `world:questie` (build `1.60.1.69893`), the losing layer is `world:polestar` (build `1.60.1.71346`), and the client build is `1.60.1.71542`. The brief must state this once, plainly, in the page's provenance: rep rewards are a world-layer synthesis; the client neither supplies nor contradicts them at quest granularity.

### 3.5 Coverage reconciliation

| Question | Count | Note |
|---|---:|---|
| Factions in the client export | 253 | the full `/reputation` table |
| Factions with ≥1 rep-reward quest | 41 | 212 with zero (empty state, not 404) |
| Rep-reward quests in the Oracle | 2,644 | the full quest list |
| Faction–quest pairs | 8,370 | sums per faction and per quest |
| Quests with a rep conflict | 1,850 | 70.0% of 2,644; 82.3% of the 2,247 in both layers |
| Quests without a rep conflict | 794 | includes 397 exact agreements and quests Polestar does not cover |
| Rep quests present in client `QuestV2` | 2,201 | 83.2% |
| Rep quests not in client `QuestV2` (world-only) | 443 | 16.8%; render "not in this client export" |
| Oracle quests overall | 6,362 | rep set is a subset |

These counts are the acceptance anchors. They must reproduce exactly after any implementation change that does not alter data; if a count moves, the cause is a query/filter bug or a data re-pin, and the brief's count table must be re-measured, not edited.

---

## 4. Routes and page contracts

### 4.1 Route map

| Route | Purpose | Data sources | Status |
|---|---|---|---|
| `GET /reputation` | Hub: default faction table (253); `?view=quests` for the 2,644-quest list | client `Faction`/`FactionTemplate`/`ItemSparse` + oracle `quests` | new |
| `GET /factions/{id}` | Faction record + its rep-reward quest list | client `Faction`/`FactionTemplate`/`ItemSparse` + oracle rep list | new |
| `GET /quests/{id}` | Existing quest record; rep pairs link to `/factions/{id}` | oracle + client + world (as today) | existing, fix R3 |
| `GET /npcs/{id}` | Existing NPC record; giver/finisher reverse links | existing | existing, no change |
| `GET /api/v1/reputation?view=…` | List API mirroring `/reputation` | same | new |
| `GET /api/v1/factions/{id}` | Faction record API mirroring `/factions/{id}` | same | new |
| `GET /api/v1/factions/{id}/quests?page=&page_size=` | Paginated rep-quest list for one faction | same | new |

Nav: add one `Reputation` link (label; placement next to `Sets` is fine). The link must not 404: it ships with R1.

### 4.2 `/reputation` hub

Default `view=factions`: a 253-row table, 50/page (6 pages, last page 3). Columns (all server-rendered, escaping on):

`#` (mono ID, link to `/factions/{id}`), **Faction** (name; if name unavailable, "Faction {id} (name not available)"), **Standing index** (`ReputationIndex`, signed; 0 rendered as `0`, negatives with minus), **Parent** (`ParentFactionID` + resolved name/link, or "—" for 0), **Template rows** (this faction's `FactionTemplate` row count; 0 = "none recorded"), **Item links** (`ItemSparse.MinFactionID` row count; 0 = "none recorded"), **Rep quests** (distinct quests rewarding this faction; 0 = "none recorded"), **Conflicts** (distinct quests for this faction that have a rep ledger row; 0 = "none recorded"). There is no separate per-row "Pairs" column: for one faction, pairs equal quests because no quest lists a faction twice (0 duplicates measured); the global 8,370 pair total comes from quests appearing in multiple factions. **In client** (all 253 are client rows; omit or show a constant "client" only if it adds information — recommend omit).

Sorting: default by ID ascending (stable, no text collation). Optional `sort=level` is not applicable to factions; support `sort=name` (case-insensitive, unnamed last, ID tiebreak) and `sort=rep_quests` (descending, ID tiebreak) if the owner wants a "biggest" view. Keep ID as the deterministic fallback.

Filters for the faction table: `q` (name substring, case-insensitive; empty name matches none by name but the row is still reachable by ID), `parent=<id>` (direct parent only), `min_rep_quests=<n>`. All optional; all SSR; invalid integer → 400. No filter may produce a dead control: if a filter's domain is empty, omit it.

`?view=quests`: 2,644 rows, 50/page (53 pages, last page 44). Columns: **Quest** (title link to `/quests/{id}`; unnamed → "Quest {id} (name not resolved)"), **Level** (or "—"), **Zone** (resolved name + ID from the oracle/client `AreaTable`; "Zone {id}" if unresolved), **Rep** (the chosen list's faction count and, when the row is filtered by one faction, that faction's projected amount — never a total or a sum), **In client** ("In client export" / "Not in this client export"), **Conflict** (neutral mono chip "ledger conflict" when the quest has a rep row; no values), **Giver/Finisher** (counts or links; see §4.4).

Filters for the quest list: `faction=<id>` (only the 41 factions with rep data, with counts in the select), `q` (quest title/ID substring), `in_client=1|0`, `conflict=1|0`, `sort=id|level|title`, `page`, `page_size` (1–100). `faction` filter must be a real faction with rep data; an unknown or rep-less faction → 400 "unknown faction for this filter" (not an empty page), because the value is invalid rather than zero results. `q` matches ID exactly or title substring; no fuzzy/typo fallback (the ask engine owns that).

Both views share the chrome: breadcrumb (`Home › Reputation`), h1 `Reputation`, a one-line count/scope sentence ("253 factions in the client export; 2,644 quests carry a reputation-reward list in the Oracle synthesis"), a "Where this came from" disclosure naming the layers/builds, and the standard build banner drawer. No hero tooltip: a faction has no icon or in-game tooltip frame, and inventing one would be a fake.

### 4.3 `/factions/{id}`

Structure, top to bottom:

1. Breadcrumb `Home › Reputation › Faction {id}`; h1 = faction name (or "Faction {id} (name not available)"); a quiet status strip: `Faction ID {id}` · `client Faction` · build `1.60.1.71542` · `enUS` · rep rewards `world:questie 1.60.1.69893` / `world:polestar 1.60.1.71346` in the drawer.
2. Identity/relations grid: `ReputationIndex` (signed, 0 explicit), `ParentFactionID` (link or "—"), `Expansion` (0 → "not recorded"), `FriendshipRepID`/`RenownFactionID`/`ParagonFactionID` (all 0 today → "not recorded", not `0` as if meaningful), `FactionTemplate` rows (this faction's count; 0 → "none recorded"), resolved/unresolved group split (156/298 overall is a global fact; per faction, show its own counts), `ItemSparse.MinFactionID` rows (this faction's count; 0 → "none recorded").
3. Reputation summary: **N distinct quests** (for this faction the pair count equals the quest count, since a faction appears at most once per quest), **K quests with a ledger conflict**, and the note that the chosen list is QuestieDB v2 and Polestar appears only in the drawer. No "rewards by standing" table: there is no player-standing data in the held DBs, and a standing table would be invented.
4. Rep-reward quest list (the substance): paginated 50/page via `page`/`page_size` on this page, columns **Quest** (link), **Level**, **Zone**, **Amount to this faction** (the chosen pair's amount for this faction; sign preserved). Every row in this list has the pair by construction, so the amount is always present; a "—" would indicate a join/filter bug, not a real missing pair. **In client** (marker), **Conflict** (neutral chip). A short explanatory line: "This list is a projection of the quest's chosen reputation-reward list, filtered to this faction; it is not a second source and does not show other factions' amounts."
5. Relations disclosure: `FactionTemplate` rows for this faction with `FactionGroup` resolved (1–4) vs unmapped (0/5/7/8/9 rendered as the raw ID in a mono span, never guessed), and `ItemSparse` rows for this faction (item IDs/names where resolvable; unresolved → ID + "name not available"). Full enemy/friend arrays are out of scope (§10).
6. "Where this came from" disclosure: per-field layer/source/build, the ledger summary (this faction's conflicted quest count), and the attribution lines already used by the Oracle drawer.

Unknown faction ID (not in `Faction`): **404** with a plain "not in this export" page, not 503. DB/layer unreadable: **503** with the existing `oracle_unavailable`/`world_unavailable` voice. The page must not claim a faction exists because an ID was guessed.

### 4.4 Quest/NPC cross-links

- **Quest → faction:** every rep pair on `/quests/{id}` links to `/factions/{faction_id}` with the resolved name (fix R3). The pair amount stays next to the link; the list is the field value, not alternatives.
- **Faction → quest:** every row in `/factions/{id}`'s list links to `/quests/{id}`.
- **Quest → NPC:** the oracle `givers`/`finishers` JSON is a list of `{id, kind}`; `kind=npc` links to `/npcs/{id}`, `kind=item` links to `/items/{id}`. 2,640 of 2,644 rep quests have both; the 4 with neither render "no giver/finisher recorded" (not a blank, not a guessed NPC). The faction page's quest rows should carry the same giver/finisher links (or counts that link to the quest), so the quest/NPC cross-link is reachable from both directions.
- **NPC → quest:** `/npcs/{id}` already renders gives/finishes quests; no change needed for this card, but the acceptance task must click one giver NPC from a rep quest and confirm the reverse link returns to the quest.
- No NPC↔faction affiliation is claimed: the held data has no NPC→faction mapping. The faction page must not infer one from `FactionTemplate` (that is creature-template → faction, not NPC record → faction).

### 4.5 Empty vs missing vs not-in-export state matrix

| Situation | State | Render |
|---|---|---|
| `Faction.Description_lang = ''` (194) | empty | "empty — present, no description" (neutral), not "missing" |
| `Faction.Description_lang` NULL (0 today) | missing | "not recorded" with the reason; distinct from empty |
| Faction with 0 rep quests (212) | no data | "No reputation rewards recorded for this faction." + a note that zero is a real zero, not a failed lookup |
| Faction ID not in `Faction` | not in export | 404 page "not in this export"; not 503, not a blank row |
| DB/layer unreadable | unavailable | 503 with the existing layer-unavailable voice |
| Rep quest not in client `QuestV2` (443) | not in export | "Not listed in this client export's QuestV2 table." with the build-pin note; still show the world-layer list |
| Rep quest with no giver/finisher (4) | no data | "no giver/finisher recorded" |
| Quest with no rep reward (not in the 2,644) | no data | `/quests/{id}` keeps today's "No layer records a reputation reward…" |
| Rep pair with unresolved faction name (0 today) | missing | "faction {id} (name not resolved): {amount}" |
| Amount negative | real value | render the minus sign; never "missing" or absolute value |

The 194 empty descriptions are the key trap: they must not be rendered as "missing" or as a generic "no description" that hides the empty-state distinction. The API should expose `description: ""` with a `state: "empty"` (or a parallel `states` map) rather than null, so clients can tell empty from missing.

### 4.6 Render rules (provenance-first, impeccable-compatible)

- **One value per field.** The chosen QuestieDB v2 list is the only rep list on the page or in the API row. Polestar values appear only in the quest page's closed drawer, and only for that quest.
- **Conflicts are metadata, not alternatives.** The index/faction list carry a neutral mono chip `ledger conflict` (not amber, not red) because for this field a world-layer disagreement is the expected outcome, not a defect. Amber is reserved for missing/gap states. The drawer carries the values, both builds, the rules version, and the pair-level diff.
- **Drawer format.** For a conflicted quest, the drawer shows a two-column comparison: chosen (QuestieDB v2, build `1.60.1.69893`) vs other (Polestar, build `1.60.1.71346`), each row `faction ID + resolved name + amount`, plus a derived summary line ("247 pairs agree, 2,007 differ in amount, 5,083 only in the chosen layer, 61 only in Polestar") and a `<details>` with the exact stored JSON for audit. No raw JSON as the primary view.
- **No raw enums/masks.** Do not render `ReputationClassMask_*`, `ReputationFlags_*`, `ReputationRaceMasks*`, or `FactionTemplate.FactionGroup` 0/5/7/8/9 as named labels; the latter render as mono IDs with "unmapped".
- **No icons.** `Faction` has no icon/portrait field. Use typographic rows/headers; do not substitute a generic icon or a client art ID.
- **Numbers.** Tabular figures for IDs/indexes/amounts; amounts formatted compactly (e.g. `12.5`, `1,250` only if the repo's numeric convention requires; do not introduce a new formatter). Negative values keep the sign.
- **Layout/perf.** 50 rows/page; the faction table is one pass over 253 rows plus one pass over 2,644 JSON lists, not 253 queries. No N+1. 390px: tables collapse to stacked definition rows (no horizontal scroll), provenance disclosures remain reachable, tap targets ≥ 24px, 11px floor for meta/mono and 12px for sentence-like text, heading order h1 → h2 → h3, visible focus, table headers associated with cells.
- **Determinism.** Same DB + same query + same build → byte-identical body (the build banner/code SHA are fixed per deploy; no timestamps in the body). Row order is ID-default with a deterministic tiebreak.
- **Escaping/security.** All IDs integer-validated; all text escaped; `page_size` capped at 100; no `innerHTML` from data; the API is GET/HEAD only (no writes, no CORS wildcard); no bulk export.

---

## 5. API parity

### 5.1 Endpoints and envelopes

Mirror the page contracts; the API is a projection, not a second opinion.

1. `GET /api/v1/reputation?view=factions|quests&faction=&q=&in_client=&conflict=&sort=&page=&page_size=`
   - `view=factions`: 253 rows (filtered by `q`/`parent`/`min_rep_quests` if implemented), each `{id, name, description, description_state, reputation_index, parent_id, parent_name, template_rows, item_link_rows, rep_quest_count, rep_pair_count, conflict_quest_count}`.
   - `view=quests`: 2,644 rows (filtered), each `{id, title, level, zone_id, zone_name, in_client, reputation_rewards: [{faction_id, faction_name, amount}], conflict: bool, rules_version}`. `reputation_rewards` is the chosen list (same shape as the existing quest API's named list), never the other layer.
   - Envelope: `{view, total, page, page_size, pages, counts: {...}, rows: [...]}`. `counts` carries the global scope counts only when no filter is applied; with a filter, `total` is the filtered count and `counts` may be omitted to avoid stale global numbers.
2. `GET /api/v1/factions/{id}` — `{kind:"faction", id, build, hotfix, exported_at, layers, availability, fields, missing, provenance, gaps}` in the existing record style: `name`, `description` (+ `description_state`), `reputation_index`, `parent_id`, `parent_name`, `template_rows`, `item_link_rows`, `rep_quest_count`, `rep_pair_count`, `conflict_quest_count`, and per-field provenance. No rep quest list here (that is the sub-resource).
3. `GET /api/v1/factions/{id}/quests?page=&page_size=` — `{total, page, page_size, pages, rows:[{id, title, level, zone_id, zone_name, amount, in_client, conflict}]}`. `amount` is the chosen pair for this faction; the row is a projection, not an independent reward value.
4. Existing `GET /api/v1/quests/{id}` is unchanged in shape; its `reputation_reward_named` remains the display contract. The new quest list must equal it for the same quest (normalized order/floats).

The API must **not** expose `other_value`/the Polestar list anywhere. A consumer needing the ledger uses the private ledger or the correction workflow, not the public API. This is the "conflicts only in the drawer" rule applied consistently: the drawer is the HTML provenance surface; the API's `conflict: true` is metadata only.

### 5.2 Status codes and validation

- 200 for a valid page, including an empty result set that is a real zero (e.g. a valid faction filter with no rows is not expected; an out-of-range page is 200 with `rows: []` and the true `total`).
- 400 for non-integer IDs, unknown `faction` for a rep filter, `page` < 1, `page_size` outside 1–100, unknown `view`, unknown `sort`. Body: `{error: "invalid_<param>"}` or the existing `{error: …}` style; never 500.
- 404 for an unknown faction ID with an explicit `not_available` record (consistent with `/api/v1/quests/{id}`), not a bare `{error:"not_found"}`.
- 503 with `world_unavailable`/`oracle_unavailable` when a required layer is not wired/readable, matching the existing routes. A missing optional layer must not 503 a page that does not need it.
- CORS: GET/HEAD only, as today; no new write endpoints; no `Access-Control-Allow-Origin: *` on POST (there is no POST).

### 5.3 OpenAPI, loadtest, manifest

- Add the three paths and the list/record schemas to `toolkit/openapi.yaml`; update the `/api/v1/quests/{questId}` description to say oracle mode carries the synthesis and that the named list's provenance is derived (the current description says "world layer" and does not mention the derived build-null gap). The implementation card owns this file; this brief only specifies it.
- Extend `toolkit/validation/loadtest.py` `ROUTE_PATHS` with `/api/v1/reputation?view=factions&page_size=50`, `/api/v1/reputation?view=quests&page_size=50`, and `/api/v1/factions/{id}` (choose a real ID with rep data), then run a mix with the existing routes. Report p50/p95/max, non-200 count, 429 count; target **p95 ≤ 2× the current `/quests/{id}` p95 on the same host/mix**, 0 errors. Absolute numbers depend on hardware; the relative target is the checkable part.
- `/api/v1/manifest` needs no new counters for v0, but the card may add `reputation` scope counts only if the manifest schema allows; otherwise keep the manifest as is and put the counts in the API list response. Do not hardcode counts in the manifest.

---

## 6. Acceptance criteria

### 6.1 Automated (must be green, with the numbers recorded)

1. **Counts:** `/reputation` default total 253, page 1 = 50 rows, page 6 = 3; `?view=quests` total 2,644, page 1 = 50, page 53 = 44; `?faction=69` total 715, 15 pages, last page 15. `/factions/{id}` for a 0-quest faction shows 0 rows + "No reputation rewards recorded"; for a 1-quest faction shows 1 row.
2. **Pair math:** the test must assert both the pair sum and the distinct-quest count: summing per-faction quest counts over all 253 factions = 8,370 (each faction–quest pair once), distinct quest IDs with a rep list = 2,644, distinct faction IDs = 41, and the 1,850/794 conflict split. Per faction, its pair count equals its quest count (no duplicate faction within a quest); the 8,370 is not the 2,644 quest count.
3. **API parity:** for all 2,644 quest IDs, `GET /api/v1/quests/{id}` → `reputation_reward_named` equals the corresponding `/api/v1/reputation?view=quests` row's `reputation_rewards` after order-insensitive normalization and float equality; the 443 world-only IDs are present and flagged; the 2,201 in-client IDs are flagged. New `/api/v1/factions/{id}/quests` rows equal the page rows for the same faction/page.
4. **Conflict ledger:** 1,850 quest pages contain a drawer with both layers, both builds, rules `1`, and a pair-level summary; 794 do not. The index/faction list chip count across the full set is 1,850 (not a sum per faction). The drawer's raw JSON is present in a sub-disclosure, not as the primary view.
5. **Empty vs missing:** 194 factions render `description_state=empty` (API) / "empty — present, no description" (page); 212 factions render 0 rep quests with the "no reputation rewards recorded" copy; 443 quests render "not in this client export"; 4 quests render "no giver/finisher recorded"; 1 faction with `ReputationIndex = 0` renders `0`; 178 negative indices render signed values.
6. **SSR/JS-off:** with JS disabled (curl or a JS-off browser), `/reputation`, `?view=quests&page=53`, `?faction=69`, `/factions/{id}` (0/1/many rows) all return full rows, working pagination links, and working filters; counts equal the JS-enabled run; no content is injected by script.
7. **Determinism:** two identical GETs (same build, same query) return identical bodies (normalize nothing; if a timestamp appears, that is a failure).
8. **Performance:** loadtest with the new routes in the mix; p95 ≤ 2× current `/quests/{id}` p95; 0 non-200; 0 unintended 429 (raise the test limit explicitly if the suite is deliberately loading); no N+1 (the faction table uses one aggregation pass; assert query count or profile the endpoint).
9. **A11y/responsive:** 1440 and 390: no `documentElement.scrollWidth > innerWidth`; 11px floor (12px sentence-like); heading order not skipped; table headers/captions; keyboard access to rows, pagination, and the drawer; focus visible; contrast per the repo's existing tokens. The known baseline `body-text-viewport-edge` on `footer > div` at 390 is pre-existing and must not be duplicated or claimed as new.
10. **Impeccable gate:** run `impeccable detect` on the live `/reputation` and `/factions/{id}` at 1440×900 and 390×844; exit 0 or every finding triaged in the QA report. Known baseline at `b93354e`: `/ask` straggler advisory and `/spells/87` flat-type-hierarchy advisory at 1440; every page at 390 has the footer `body-text-viewport-edge`. Do not duplicate those; record new findings separately.
11. **Security/escaping:** a `q` containing `<script>`, quotes, and ID-like strings renders escaped and returns 200 (or a clean 400 for invalid params); `page_size=101` → 400; unknown `view` → 400; no write endpoint accepts POST; CORS preflight for POST is not allowed.
12. **Git/data boundary:** the implementation commits contain only intended source/doc/test files by explicit path; no sqlite/DB/asset/Blizzard data in `git ls-files`; no world-layer text fixtures in tests (synthetic labels only).

### 6.2 QA persona tasks (live URL, 1440 and 390)

| # | Task | Pass looks like |
|---|---|---|
| Q1 | Open `/reputation`; count the faction rows/pages; open a faction with 0 rep quests and faction 69 (the largest set) | 253 total, 6 pages; 0-state copy; 715/15 pages; all rows link |
| Q2 | Open `/factions/69`; page to the last page; open a conflicted quest; open its drawer | 715 quests, 15 pages; amount for faction 69 correct; drawer shows chosen vs Polestar, builds, rules, pair summary, raw JSON in sub-disclosure; no Polestar value on the main list |
| Q3 | Open `/reputation?view=quests`; go to page 53; filter `faction=69`; try `page_size=101`, `page=0`, unknown `faction` | 2,644 total, last page 44; filter 715; 400s with specific messages; no dead controls |
| Q4 | Open a rep quest from the faction list; click a faction link; back | Rep pairs are links; the back/forward state preserves the list filter/page; no duplicate rep row |
| Q5 | Open a world-only rep quest (e.g. ID 822) and a no-rep quest (e.g. ID 1) | "Not listed in this client export…" vs "No layer records…"; both render the rest of the page normally |
| Q6 | Open `/factions/{id}` for one of the 12 internal/template faction IDs and for an unknown ID | Internal row renders with no playable claim; unknown ID → 404 "not in this export", not 503 |
| Q7 | Repeat Q1–Q6 with JS disabled | Same content/counts; no script-dependent rows; filters/pagination work |
| Q8 | 390px: table stacking, provenance, chips, pagination | No horizontal scroll; text ≥ 11px (12 sentence-like); no clipped provenance; tappable targets |
| Q9 | Run the API parity script over 2,644 IDs | 0 mismatches; 443/2,201 flags correct; no other-layer values in any response |
| Q10 | Inspect provenance on a rep row and on a derived name row | Chosen layer/build correct; derived name row shows client build `1.60.1.71542` + `enUS` after R3 (not `build —`) |

At 390, repeat Q1–Q9's navigation checks; no horizontal scroll; lists/tables usable; no clipped drawer.

### 6.3 Known baselines to compare against

- `b93354e`: clean at 1440 except `/ask` (straggler advisory) and `/spells/87` (flat-type-hierarchy advisory); every page at 390 has `body-text-viewport-edge` on `footer > div` (no horizontal padding ≤ 480px).
- The new pages must not add findings; if they do, triage each (design vs a11y vs detector bug) in the QA report, and fix or accept explicitly with a reason.

---

## 7. Tests the implementation cards should add

- **Unit (synthetic fixtures, real IDs not required):** rep-list parsing (1 pair, 11 pairs, duplicate faction rejected, negative amount kept, empty list, null/empty distinction); faction name resolution (resolved, unresolved, faction ID not in `Faction`); pagination math (253/50 → 6 pages, last 3; 2,644/50 → 53, last 44; 715/50 → 15, last 15); filter validation (unknown faction, page_size 101, page 0, unknown view/sort → 400); empty/missing/not-in-export render helpers; conflict drawer pair-diff summary (247/2,007/5,083/61 fixture); no raw JSON primary; one rep row per quest.
- **Integration (live slice, private DBs read-only):** the §6.1 count/parity/JS-off/determinism/perf tests; a script that walks all 2,644 quest IDs through `/api/v1/quests/{id}` and the new list and diffs the pair sets; a 390/1440 browser pass for the two new routes; `impeccable detect` in CI or the QA checklist.
- **Regression:** existing quest page tests (one rep row, no duplicate, existing 648 missing-objective-text case, build-pin gap wording, placeholder-text guard) must stay green; the quest page fix must not change non-rep fields.
- **Determinism:** same input twice → byte-identical body; no timestamps/random order.

---

## 8. Recommended card split (recommended; not created)

One card per view plus a small shared-provenance prerequisite; not one mega-card. Suggested assignees: bender for R1–R4 (implementation/spec/loadtest), dwight for QA1–QA3, fry only for a docs-only follow-up. Owners are suggestions for the orchestrator to ground in real profiles.

| Order | Card | Size | Proves | Depends on |
|---|---|---|---|---|
| R1 | `/reputation` hub (faction view + `?view=quests`) + `/api/v1/reputation` + pagination/filters/empty states + nav link + tests — **DONE 2026-12-23**: landed `afa74ea` (PR #93), QA-UX-ROUND-26 PASS (1 YELLOW, no RED), gate MATCH | M | The index/API contract on 253 and 2,644 rows; SSR/JS-off; 390; one QA round | — |
| R2 | `/factions/{id}` + `/api/v1/factions/{id}` + `/api/v1/factions/{id}/quests` + relations/item links + empty states + tests — **DONE 2026-12-23**: landed `e77f44c` (PR #105), QA-UX-ROUND-30 PASS (0 RED / 0 new YELLOW, 37 checks), gate MATCH | M | The record page, the projection rule, the 194/212/443/4 states, per-faction counts | R1 (shared index/provenance helpers) |
| R3 | `/quests/{id}` rep-rendering fix (links, list form, one row, drawer pair-diff + raw JSON sub-disclosure, derived build/locale pin) + OpenAPI quest description + regression tests + QA — **DONE 2026-12-23**: landed `be2a568` (PR #111), QA-UX-ROUND-33 PASS (0 RED / 0 new YELLOW, ~30 checks), gate MATCH | S–M | Fixes the four defects in §2.2 without touching non-rep fields; keeps existing quest QA green | R1/R2 helpers (can share code); contract frozen by R1 |
| R4 | OpenAPI new paths/schemas + loadtest route mix + manifest/docs links + spec consistency | S | The public surface matches the pages; the load harness covers the new routes | R1–R3 (contracts frozen) |

Why this order: R1 is the smallest complete slice and proves counts/pagination/API parity before the record page adds the projection complexity. R2 depends on R1's helpers and is the largest data-join surface. R3 touches a live page (regression risk) and should follow the new surfaces so QA can compare old vs new rather than debugging both at once. R4 freezes the public contract last, after the routes are stable.

QA convention (repo): a QA card is never the end of a chain; each QA sign-off/refusal is followed by a triage card (orchestrator) that either closes or cuts fix cards. Recommended: QA1 after R1, QA2 after R2, QA3 (combined regression) after R3, with R4's spec/loadtest checks folded into the final QA.

---

## 9. Smallest first slice (one card proof)

**R1, faction view only:** `/reputation` default = 253-row faction table (50/page, 6 pages), `/api/v1/reputation?view=factions`, the nav link, counts/empty states, and tests. No quest list, no faction detail, no quest-page change.

Proof: 253 total / 50 + 50 + 50 + 50 + 50 + 3; 41 factions with >0 rep quests and 212 with the zero state; per-faction pair sums = 8,370; API parity for all 253 faction rows; JS-off and 390 pass; one QA round with Q1/Q6/Q7/Q8. If that is green, R1b adds `?view=quests` (2,644 / 53 pages), then R2 adds the faction record, then R3 fixes the quest page.

---

## 10. Out of scope (what this brief explicitly does not do)

- No data import, re-pin, schema change, ORACLE rule change, or new layer. The 2,644/1,850 numbers are taken as held data.
- No player standing/character data, no "rewards by standing" calculator, no Renown/Paragon/currency logic (all zero in the client `Faction` columns), no faction progression.
- No NPC↔faction affiliation (no data), no full `FactionTemplate` enemy/friend arrays (counts + disclosure only), no faction icons/portraits (no field), no map/coordinate work.
- No bulk export, asset pack, or Blizzard data in git; no art in the repo.
- No changes to `PLAN.md`, `ORACLE.md`, `FEATURES.md`, `server.py`, `openapi.yaml`, or any other doc from this docs-only card; implementation cards own their files.
- No search/omnibar integration for factions (the current search does not cover factions; if wanted, separate card). No `/classic/factions` work.
- No corrections-kind extension for factions/reputation (`POST /corrections` currently accepts item/spell only); that is a separate decision/card (see §11).
- No PTR/Classic Era/diff work; no build-diff analysis.
- No perf/accessibility implementation claims by this brief; it specifies the measurements, not the results.

---

## 11. Open decisions (owner must rule)

| # | Decision | Recommendation | Blocking? |
|---|---|---|---|
| 1 | `/reputation` default view: factions (253) or quests (2,644) | Factions; quests behind `?view=quests` | Yes, for R1 |
| 2 | Include the 12 internal/template faction rows in the default table | Include, with a quiet internal-template marker keyed to IDs 1–9, 14, 2794, 2795; do not hide them | No |
| 3 | Faction relations: counts + resolved/unresolved group split, or full template/enemy lists | Counts + disclosure; no enemy/friend arrays in v0 | No |
| 4 | API conflict exposure: `conflict: true` only, or ledger values | Boolean/count only; no other-layer values in the public API | Yes, for R1/R2 API shape |
| 5 | Page size default/max | 50/100, matching the browse indexes | No |
| 6 | Nav link timing | With R1, after it passes QA; not before | No |
| 7 | Corrections scope for factions/rep rewards | Separate card/kind extension; not this slice | No |
| 8 | Show the 443 world-only rep quests with a distinct "not in this client export" marker | Yes; it is the honest state and already used by `/quests/{id}` | No |

### 11.1 Rulings — 2026-12-22 (owner, interactive clarify session; supersedes "must rule" framing above)

- **1 — RULED: factions default.** `/reputation` defaults to the 253-faction table; the 2,644 rep-quest list sits behind `?view=quests`.
- **2 — RULED (adopted recommendation): include the 12 internal/template rows** with the quiet internal-template marker (IDs 1–9, 14, 2794, 2795); do not hide them.
- **3 — RULED (adopted): relations as counts + disclosure**; no enemy/friend arrays in v0.
- **4 — RULED: boolean/count only.** API exposes `conflict: true` + counts; no other-layer values in the public API.
- **5 — RULED (adopted): page size 50 default / 100 max**, matching the browse indexes.
- **6 — RULED (adopted): nav link ships with R1**, after R1 passes QA — never before.
- **7 — RULED (adopted): corrections are a separate card/kind extension**, not this slice.
- **8 — RULED (adopted): the 443 world-only rep quests carry the distinct "not in this client export" marker**, consistent with `/quests/{id}`.

Sequencing ruling (interactive session): R1 chain cut now (R1 → land → QA → triage); R2–R4 are cut by each GREEN triage per the brief §8 order (R2 after R1, R3 after R1/R2 helpers, R4 last once contracts freeze).

---

## 12. Limits / what I did not check

- Docs-only: I did not implement, render, or perf-test the new pages; the acceptance criteria are targets and measurement methods, not observed results.
- Live probes were local, against the private DBs, at code `d652b25`; I did not test the deployed SHA or a production host. The deploy SHA was not verified for this doc.
- The pair-level conflict summary (247/2,007/5,083/61) is computed from the private Oracle + Polestar files; I did not re-derive it with a second independent tool. It is a presentation summary, not an ORACLE rule.
- Counts are read-only measurements on the pinned files; a re-pin or import changes them and requires re-measurement, not an edit to this brief.
- No a11y scan, no browser visual check, and no `impeccable detect` run for pages that do not exist yet; the baselines quoted are from the repo's 2026-12-22 record (`b93354e`).
- No claim that demand for a standalone `/reputation` page is proven beyond the FEATURES §4 row and the held-data scope; this is a breadth-on-held-data surface, not a validated user need.

---

## Appendix A — reproduction queries (counts only; run read-only)

Against the private DBs, no text selection:

```sql
-- client Faction census
SELECT COUNT(*) FROM Faction;
SELECT COUNT(*) FROM Faction WHERE Description_lang IS NULL;
SELECT COUNT(*) FROM Faction WHERE Description_lang = '';
SELECT COUNT(*) FROM Faction WHERE Description_lang IS NOT NULL AND trim(Description_lang) <> '';
SELECT SUM(ReputationIndex > 0), SUM(ReputationIndex < 0), SUM(ReputationIndex = 0) FROM Faction;
SELECT COUNT(*) FROM Faction WHERE ParentFactionID <> 0;
SELECT COUNT(*), COUNT(DISTINCT Faction) FROM FactionTemplate WHERE Faction > 0;
SELECT COUNT(*) FROM ItemSparse WHERE MinFactionID > 0;
SELECT COUNT(DISTINCT MinFactionID) FROM ItemSparse WHERE MinFactionID > 0;
SELECT COUNT(*) FROM QuestFactionReward;
SELECT COUNT(*) FROM QuestV2;

-- Oracle rep set and ledger
SELECT COUNT(*) FROM quests WHERE reputation_rewards IS NOT NULL AND reputation_rewards <> '';
SELECT COUNT(*) FROM oracle_conflicts WHERE field = 'reputation_rewards';
SELECT COUNT(DISTINCT entity_id) FROM oracle_conflicts WHERE field = 'reputation_rewards';
SELECT chosen_layer, chosen_build, other_layer, other_build, rules_version, COUNT(*)
FROM oracle_conflicts WHERE field = 'reputation_rewards' GROUP BY 1,2,3,4,5;

-- Polestar rep rows
SELECT COUNT(DISTINCT quest), COUNT(*), COUNT(DISTINCT id)
FROM quest_reward WHERE kind = 'rep';
SELECT COUNT(*) FROM quest_reward WHERE kind = 'rep' AND count < 0;

-- QuestieDB v2 rep rows
SELECT COUNT(*) FROM quests WHERE reputation_reward IS NOT NULL AND reputation_reward <> '';
```

Pair-level counts require parsing the JSON lists (Python, read-only): 8,370 pairs / 41 factions / 2,644 quests; 1,850 conflicted quests; 7,337 pairs on conflicted quests; pair-diff 247/2,007/5,083/61. These are the numbers the acceptance tests should recompute, not hardcode in page templates.

## Appendix B — count reconciliation

| Claim in this brief | Where measured | Recompute? |
|---|---|---|
| 253 factions, 59 non-empty descriptions, 194 empty, 0 NULL | client `Faction` | yes |
| 74 positive / 178 negative / 1 zero `ReputationIndex` | client `Faction` | yes |
| 24 nonzero parents, all resolve | client `Faction` join `Faction` | yes |
| 454 template rows / 210 factions / 1 zero-faction row | client `FactionTemplate` | yes |
| 156 rows in groups 1–4 / 298 unmapped | client `FactionTemplate` + `FactionGroup` | yes |
| 521 item-link rows / 25 factions | client `ItemSparse` | yes |
| 2,644 rep quests / 8,370 pairs / 41 factions / max 11 / 1,145 singles / 1,291 ≥5 | oracle `quests.reputation_rewards` (JSON) | yes |
| 2,640 givers / 2,640 finishers / 4 neither | oracle `quests.givers`/`finishers` | yes |
| 2,485 Polestar rep quests / 3,052 rows / 43 factions / 69 negative | Polestar `quest_reward` | yes |
| 2,247 overlap / 397 QuestieDB-only / 238 Polestar-only | QuestieDB v2 rep quest IDs ∩ Polestar rep quest IDs | yes |
| 1,850 conflicts / 1,850 distinct quests / 794 clean / 397 agreements | oracle `oracle_conflicts` + `quests` | yes |
| 2,201 in client `QuestV2` / 443 not | client `QuestV2` ∩ Oracle rep IDs | yes |
| 247 / 2,007 / 5,083 / 61 pair diff | Oracle list vs Polestar list per conflicted quest | yes (presentation summary) |
| 7,337 / 8,370 pairs on conflicted quests | per-faction conflict counts | yes |