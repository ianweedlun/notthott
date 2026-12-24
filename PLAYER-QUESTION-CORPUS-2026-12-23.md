# PLAYER-QUESTION-CORPUS-2026-12-23

**Research brief (docs only) · card `t_faa297dc` · author fry · date 2026-12-23 (EST)**
**Owner-approved scope:** ground ask/search coverage in what players actually ask a database/reference
site, so eval rows stop growing only from internal parity passes.

```
probe window        2026-12-23 21:00–21:35 EST (2026-12-24 02:00–02:35 UTC)
deployed sha        5d38b4cd71e829123dc65cfddb0ff0d9e700989451c052f16402f488c02c367f  (/api/v1/manifest)
code note           initial pass ran on d0b7d66; deployed sha moved to 5d38b4c at 21:13 EST (PR #186,
                    spell power_cost). All 67 archetypes were re-probed on 5d38b4c; see §0 drift note.
build               1.60.1.71619 · key 2544a6cbf19971cf97258bcc87b3285c · enUS · source cdn
hotfix              applied · dbcache_sha256 0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11
exported_at         2026-12-23T16:05:06Z
oracle              rules v1.3 · generated 2026-12-22T21:13:46.943492+00:00
release             v2026.12.2 · policy live_vs_era · diff_available true
baseline endpoint   https://notthott.weedlun.me/api/v1/ask?q=…
```

**Measured headline:** the ask engine answers **24 of 67** question archetypes fully today
(**35.8%**), **31 of 67** if partial answers count (46.3%), and **36 of 67** are
unanswerable-but-askable (53.7%). Of those 36 gaps, **15 already have their datum served by an
existing `/api/v1/*` endpoint or the ask record** (routing/payload work only), **15 need a query over
held export/world/oracle tables**, and **6 are wait-for-data, by-design declines, or unverified**. 55 add-only
eval-row proposals (3 drop-in CSVs, §7) were verified green on 5d38b4c.

---

## 0. Verdict, baseline, and the one mid-probe drift

| Class | Archetypes | YES | PARTIAL | NO |
| --- | ---: | ---: | ---: | ---: |
| identify (what is / what does) | 11 | 6 | 2 | 3 |
| locate (where is an entity) | 6 | 4 | 1 | 1 |
| source (what produces X) | 9 | 1 | 0 | 8 |
| requirement (what do I need) | 7 | 4 | 0 | 3 |
| cost (how much / how long) | 6 | 1 | 1 | 4 |
| where (what is in a place) | 10 | 3 | 1 | 6 |
| how-many (counts / ranked lists) | 6 | 2 | 1 | 3 |
| compare | 6 | 1 | 1 | 4 |
| when (order / change / schedule) | 6 | 2 | 0 | 4 |
| **Total** | **67** | **24** | **7** | **36** |

Grading rubric used throughout:

- **YES** — live `/api/v1/ask` returns `status: answered` (or `partial` for an honest empty/missing
  field) and the **asked datum** is present in `main`, `body`, `view`, or (in-process) `fields`.
- **PARTIAL** — the datum appears only under a narrower phrasing, only in the typed view and not the
  text answer, or only alongside a named gap/ambiguity; the archetype's natural phrasing still fails.
- **NO** — `not_found`, `clarify`, a misroute, or `answered` with a **different** datum (a confident
  non-answer; listed in §6). A bare `answered` status is never counted as an answer when the asked
  datum is absent.

**Drift note (honesty about the moving target).** The first probe pass ran against deployed
`d0b7d66`; at 21:13 EST PR #186 (`5d38b4c`, "wire spell power_cost from client SpellPower+PowerType")
was deployed. All 67 archetypes were re-probed on `5d38b4c` at 21:20–21:35 EST. Exactly one verdict
moved: `cost.spell.mana_cost` NO → YES (`what is the mana cost of spell 116?` → `Power cost 25 Mana`,
trace `field · power_cost ← client:SpellPower`); PR #186 also added 6 power-cost rows to
`ask-eval-02.csv`. On `d0b7d66` the baseline was 23 YES / 7 PARTIAL / 37 NO. This brief's baseline is
`5d38b4c`. A sibling worktree was observed at 21:05 EST running `test_ask_vendor_trainer.py`
(vendor/trainer ask parity in flight); if that lands, rows #5, #9, #10 and #12–#14 of the gap ranking
will move — re-baseline before cutting duplicate cards.

**Concurrent work observed in the shared repo at 21:25 EST (so the ask lane does not cut duplicates):**

- `ask-item-set-diff-t_59d3cb41` @ `da6cb6d` — "feat(ask): add item_set and diff routing intents
  + extend ask-eval-02" — covers gap ranks **#4** (`identify.item_set.members`) and **#6**
  (`when.build.changed_since_era`).
- `zone-levels-z2-t_0dd69969` @ `a39f220` — "feat(zones): Z2 /zones/{id} level-range line +
  /api/v1/zones/{id}.level_range" — delivers the data side of **#8** (`where.zone.level_range`),
  not an ask intent yet.
- `vendor-ask-search-t_2bf0a33f` worktree — branch at `ab0feff` plus uncommitted work; a
  `test_ask_vendor_trainer.py` run was observed at 21:05 EST — covers **#5 / #9 / #10 / #12–#14**
  (vendor, buy price, training cost, vendor stock, trainer spells, vendor count) if it lands.

These are branch-head facts only (not reviewed or deployed). The measured baseline above is on
`5d38b4c`, before any of them landed. **Uncovered by any observed in-flight branch at 21:25 EST:**
#1 `identify.spell.named_rank`, #2 `source.item.drop`, #7 `identify.reputation.overview`, and the
next tier (`where.zone.npcs`, `requirement.item.usable_class`, `requirement.spell.learn_level`,
`source.npc.drops`, `compare.*`, `when.*`). Re-baseline after the in-flight cards land before
assigning any of the covered gaps.

---

## 1. Method, pin, and limits

**What was measured.** 67 archetypes (9 intent classes × 14 entity kinds) were defined from the
public corpus in §2, then each was probed with one canonical query against the live API on the
deployed sha (plus phrasing variants where the first phrasing misrouted). Every probe query is
quoted in §3. For the in-process checks (`fields` dict, eval rows) the engine was run locally with
the same DBs the server runs: `wowf-1.60.1.71619.sqlite`, `world-questie-5a68449a377a-v2.sqlite`,
`oracle-v1.3-2026-12-23.sqlite`, using `toolkit/validation/run_ask_eval.py` on the `5d38b4c` tree.
Data-availability claims (for closability) were checked against the same pinned export SQLite and
the live `/api/v1/items|spells|quests|dungeons|item-sets|zones|vendors|trainers` responses.

**Public corpus — browsing only.** Pages opened on 2026-12-23 (EST) with the Hermes browser / page
extractor:

- ForeverDB: `/ask`, `/help/site-search-and-ask`, `/item/19019-thunderfury-blessed-blade-of-the-windseeker`,
  `/spell/116`, `/quest/5-jitters-growling-gut`, `/npc/288-jitters`, `/sitemap-pages.xml`.
- Wowhead Classic: `quest=5`, `quest=7`, `quest=11`, `item=19019`, `item=14047`, `spell=116`,
  `spell=21992`, `npc=288`, `npc=66`, `zone=12`.

No bulk scraping, no login, no API reuse of competitor data. Only short surface labels / headings
and phrasing patterns are quoted; no ForeverDB or Wowhead copy is reproduced. The clean extractor
did not return Wowhead **item/spell** comment bodies (quest pages did return them); item/spell
evidence below is therefore page-structure evidence (tables, field panels), not comment-body
evidence. That limit is carried into the frequency evidence in §5.

**What the corpus is not.** The server deliberately does not log query strings (`PAGES.md` §7;
`server.py` suppresses access logs with query strings), so there is no search-log frequency data.
Frequency is therefore **ordinal evidence** (how many independent public surfaces / QA rounds show
the question), not volume counts. No number in §5 pretends to be a query-volume measurement.

---

## 2. What players actually ask — the observed corpus

### 2.1 ForeverDB's own question surfaces (the closest competitor ask surface)

Observed on 2026-12-23:

| ForeverDB surface | Observed question shape | Archetypes it evidences |
| --- | --- | --- |
| `/ask` sample prompts (public page) | "Where does Linen Cloth drop?" · "Who trains Mining in Orgrimmar?" · "What does Holy Strike rank 3 do?" · "Best level 20 caster ring for a Mage?" | item drop source; spell trainer; spell by name+rank; ranked items with class/slot/level |
| `/ask` help page (`/help/site-search-and-ask`) | "Plain lookups are answered straight from ForeverDB's data. Questions that need more go to an AI model… **That AI part is switched off at the moment (November 30, 2026)**" | confirms ask = deterministic lookup surface even at the competitor; not a freeform oracle today |
| `/ask?q=…` input | placeholder "Ask about an item, spell, quest, NPC or zone…"; 300-char cap; answer carries Sources links and labels (`Answered from ForeverDB` / `AI answer from…`) | entity scope includes quest/NPC/zone, not just item/spell |
| Item page 19019 comment prompt | "Add a comment — uses, drop tips, who it suits" / empty-state "Know a good use, where it drops, or who it suits?" | item use, drop source, class suitability |
| Spell page 116 comment prompt | "No comments yet. Know how to get it, beat it, or what it's good for? Say so." | spell source, spell counter/use, spell effect |
| Quest page 5 comment prompt | "Add a comment — shortcuts, hidden NPCs, bug workarounds" / empty-state "Know a shortcut, a hidden NPC spot, or a fix for a bug?" | quest location/shortcut, hidden spawn, workaround |
| NPC page 288 section headings | "Where is Jitters?" · "Which quests does Jitters give?" · "Which quests can you hand in to Jitters?" · "Nearby in Duskwood" | NPC position; NPC→quests given; quests finished at NPC; nearby entities |
| Item page 19019 sections | "Where to get it" · "Which classes can use it" · "Alternatives for this slot" · "Who wants this" · "Best enchant" · "Is this an upgrade for you?" | item source, usable class, alternatives/compare, BiS (out of our data scope) |
| Spell page 116 sections | "Learned from" · "Which rank should I use? Compare every Frostbolt rank →" · "Changed from Classic Era" · "All ranks vs Classic" · "Spell details" (numbers) | spell source, rank compare, changed-vs-Era, numeric spell facts (cost/cast time) |
| Quest page 5 sections | "How to complete" · "Quest chain" · "Rewards" · "Quest locations" | quest giver/location, chain, rewards |

### 2.2 Wowhead comment structure (per-entity question shapes)

Observed on Classic quest pages (comments are server-rendered there):

- `quest=5` (4 comments): subjects/phrases include coords ("coords… in darkshire at 73,43"),
  prerequisite order ("Be sure to do this quest first"), NPC location ("The NPC your looking for is
  called Chef Grual located @ 73,43"), where mobs are ("Venom web spiders are best found at…"), and
  reward amount ("I got 390 experience for this.., anyone else?").
- `quest=11` (26 comments; first 5 visible): "where is it?" · "do u know where to return the
  quest" · "where is deputy rainer someone shared the quest and i dont know where to finish it" ·
  location ("location near stonecairn lake… The camp is at 68,46") · drop-farm tip ("about 5
  riverpaw camps, they drops q items").
- `quest=7`: no comment bodies were in the clean extract (only 2 related news links) — noted.

Page-structure evidence from item/spell/NPC/zone pages:

- Item 14047: a "Related" table with **100 of 145** drop-source rows (NPC, zone, count, % — the
  "where does it drop" surface).
- Spell 116: a "Spell Details" panel listing **Cost 25 Mana, Range 30 yards, Cast time 1.5 sec,
  Cooldown n/a, GCD 1.5 sec**, effects, and a trainer table (26 rows).
- Quest 5: Quick Facts **Level 20 / Requires level 17 / Start Jitters / End Chef Grual / Series**;
  Rewards & Gains (390 XP, +25 Stormwind reputation).
- NPC 66: a "Related" sold-items table (17 items with costs), linking vendor stock to NPC.
- Zone 12: level range 1–10 in Quick Facts, territory, faction, map ID.

### 2.3 Internal seed set — QA rounds 35–41 `player_questions` fields and FEATURES query rows

QA-35..41 reports were read on `5d38b4c` (QA-37 is absent from the tree; QA-41 is present via
PR #179). No literal `player_questions` JSON field exists in those reports — the player questions
are quoted in report prose and re-extracted here; the table below is the **internal seed set**,
already partly represented in eval files.

| QA round / sweep | Player question (verbatim or near-verbatim) | Observed outcome (report / live re-check) | Archetype |
| --- | --- | --- | --- |
| QA-35 | "what level should I be for Uldaman?" | answered (`dungeon.level`, "Level 41–51, 5 players") | requirement.dungeon.level_range |
| QA-35 | "what does spell 21992 actually do?" | answered; unresolved tokens `$x1, $27648s1, $d` labelled | identify.spell.effect |
| QA-35 | "rare mobs in Elwynn" | answered (`npc.rare`, 5 listed) | locate.rare.zone |
| QA-36 | "what changed between Classic Era and Forever?" | `not_found` / `item_not_found`; `/diff` answers it; **GAP-YELLOW-2** | when.build.changed_since_era |
| QA-38 | "What does spell 143 do?" | answered (`spell.fact`) | identify.spell.effect |
| QA-39 | "who sells coarse thread?" | `not_found` / `item_not_found`; `/items/2320` sold_by has 6 vendors; **YELLOW-1** | source.item.vendor |
| QA-39 | "what level is Westfall?" | `not_found` (zone-level phrasing not an ask pattern) | where.zone.level_range |
| QA-39 | "which quests start in zone 40?" | answered ("35 quests in Westfall") | where.zone.quests |
| QA-39 | "which quests start in Westfall?" | ambiguous (`area_zone_ambiguous`, 40 vs 206) | where.zone.quests (phrasing) |
| QA-40 | "what is the mana cost of Frostbolt?" | then `ambiguous / item.fact` (11 Tomes); now `ambiguous / spell.fact` (59 ranks); ID/single-rank path answers | cost.spell.mana_cost |
| QA-40 | "what is the mana cost of spell 116?" | answered identity-only on `d0b7d66`; now `Power cost 25 Mana` on `5d38b4c` | cost.spell.mana_cost |
| QA-41 | "who teaches divine shield rank 2" | `not_found` / `item.fact`; `/spells/1020` #taught-by names Brother Wilhelm; **YELLOW-2** | source.spell.trainer |
| QA-41 | "divine shield rank 2" | `item_not_found` (spell subtext "Rank 2" exists) | identify.spell.named_rank |
| QA-41 | "divine shield" | item-only candidates (two Librams), spell absent | identify.spell.named_rank |
| QA-41 | "how do I get spell Fireball?" | `spell.fact` + 3 suggestions (control) | source.spell.item (miss shape) |
| QA-GAP-SWEEP-05 | "what is in set 201 and what are the bonuses?" | no set intent; zone misroute | identify.item_set.members |
| QA-GAP-SWEEP-07 | "which faction and what rewards?" | `not_found` / `item.fact`; only nav link to `/reputation` | identify.reputation.overview |
| FEATURES §5A/§5B query rows | "what is zone 44 and what is in it?" · "what can I do at 24 in Redridge?" · "what's in Deadmines, what level, how many players, where?" · "what drops X?" · "who sells this / who trains this?" · "which faction and what rewards?" · "what does spell 21992 actually do?" · "what changed between Classic Era and Forever?" | mixed — each row's verdict is in §3 | many |

Also probed and observed during this research (not in QA): "what is the required level of item
19019?" (answered), "how much is the flight from Stormwind to Ironforge?" (answered; cost only in
view), "what does Tharynn Bouden sell?" (not_found), "what does Brother Wilhelm teach?" (not_found),
"what NPCs are in Redridge Mountains?" (confident wrong datum — §6).

---

## 3. Taxonomy — 67 archetypes × intent class × entity kind (live-verified)

Columns: **Archetype** (`class.entity.question`) · **Example phrasings** (2–3) · **Today** ·
**Live evidence (exact query → answer on `5d38b4c`)** · **Closes with** (for NO/PARTIAL).
`main` quotes are shortened where marked `…`; status/intent/reason are exact.

### 3.1 identify — what is / what does (11)

| Archetype | Entity | Example phrasings | Today | Live evidence | Closes with |
| --- | --- | --- | --- | --- | --- |
| `identify.item.attribute` | item | "What is the item level of Thunderfury?" · "What is the quality of Runecloth?" · "What is the required level of item 19019?" | **YES** | `What is the item level of item 19019?` → answered · item.fact · main "Item level 80"; `What is the quality of item 14047?` → "Quality ID 1"; `What is the required level of item 19019?` → "Required level 60" | — |
| `identify.item.description` | item | "What is the description of Sun Shades?" · "What is the description of item 14047?" · "Tell me about item 17" | **YES** (partial for empty/missing) | `What is the description of item 2189?` → partial · item.fact · main "Tigole's Boomstick (TEST) — description present but empty in this build"; item 14047 → `empty_text: description`; item 17 → `missing: description` | — |
| `identify.spell.effect` | spell | "What does Frostbolt do?" · "What does spell 21992 do?" · "Tell me about spell 116" | **YES** | `What does spell 116 do?` → answered · spell.fact · main "Frostbolt — Launches a bolt of frost at the enemy, causing ${$m2$*$<frostdamage>} …"; raw tokens stay explicit | — |
| `identify.spell.named_rank` | spell | "What does Frostbolt rank 2 do?" · "What does Holy Strike rank 3 do?" · "divine shield rank 2" | **NO** | `What does Frostbolt rank 2 do?` → not_found · spell.fact · reason `spell_not_found` · main "No match in build 1.60.1.71619"; `divine shield rank 2` → item_not_found (QA-41) | resolve name+subtext ("Rank 2") to SpellID (Frostbolt Rank 2 = spell 205; Divine Shield Rank 2 = 1020); Spell rows hold `NameSubtext_lang` |
| `identify.quest.summary` | quest | "Tell me about quest 5" · "Tell me about quest 93" · "What is the level of quest 5?" | **YES** | `Tell me about quest 5.` → answered · quest.fact · main "Jitters' Growling Gut — title …, level 20, zone Duskwood, Speak with Chef Grual., givers Jitters, finishers Chef Grual" | — |
| `identify.npc.summary` | npc | "Tell me about NPC 288" · "What level is Jitters?" · "Tell me about NPC 66" | **YES** | `Tell me about NPC 288.` → answered · npc.fact · main "Jitters — level 25, zone Duskwood, gives quests Jitters' Growling Gut, Return to Sven, finishes quests Raven Hill, Return to Jitters, Finding the Shadowy Figure" | — |
| `identify.object.summary` | object | "Tell me about object 31" · "What zone is object Old Lion Statue in?" · "Tell me about object 33" | **YES** | `Tell me about object 31.` → answered · object.fact · main "Old Lion Statue — zone Redridge Mountains, linked quests A Watchful Eye, Looking Further, Morganth, zone 44" | — |
| `identify.zone.overview` | zone | "what is zone 44 and what is in it?" · "What's in Redridge?" · "what NPCs are in Redridge Mountains?" | **PARTIAL** | `what is zone 44 and what is in it?` → answered · area · main "36 quests in Redridge Mountains", body "36 shown of 36 matching quests … By level band: 11–15: 9, 16–20: 12, 21–25: 12, 26–30: 3" — quests only; NPC/object counts absent; the "what NPCs" phrasing returns the same quests (wrong datum, §6) | compose area payload with NPC/object counts (world v2: zone 44 = 36 quests / 118 NPCs / 58 objects per FEATURES §5A) + guard |
| `identify.dungeon.overview` | dungeon | "Tell me about Uldaman" · "What's in the Deadmines?" · "what level should I be for Uldaman?" | **PARTIAL** | `Tell me about Uldaman.` → not_found · item.fact · `item_not_found`; `what level should I be for Uldaman?` → answered · dungeon.level · "Level 41–51, 5 players"; `what bosses are in Uldaman?` → ambiguous · area · `area_zone_ambiguous` | new `dungeon.overview` intent over live `/api/v1/dungeons/{id}` fields (name, encounters, min_level, max_level_suggestion, max_players, zone_name) |
| `identify.item_set.members` | item_set | "what is in set 201 and what are the bonuses?" · "What are the pieces of set 201?" · "how many pieces are in set 201?" | **NO** | `what is in set 201 and what are the bonuses?` → not_found · area · `area_zone_not_found` · body "No area in the pinned export matches “set 201 and what are the bonuses”." | new `item_set` intent over live `/api/v1/item-sets/201` (Arcanist Regalia, 8 members, bonuses thresholds 3/5/8); no new import |
| `identify.reputation.overview` | faction | "which faction and what rewards?" · "what rewards does Stormwind give?" · "which quests give Stormwind rep?" | **NO** | `which faction and what rewards?` → not_found · item.fact · `item_not_found` (QA-GAP-SWEEP-07 same) | `faction` intent with clarify (no faction named → ask which), per-faction rewards from world/Polestar rep layer with conflict disclosure (1,850 shared-quest conflicts pending owner rule, FEATURES §5A) |

### 3.2 locate — where is an entity (6)

| Archetype | Entity | Example phrasings | Today | Live evidence | Closes with |
| --- | --- | --- | --- | --- | --- |
| `locate.npc.position` | npc | "where is Jitters?" · "where is Tharynn Bouden?" · "where is Chef Grual?" | **YES** | `where is Jitters?` → answered · map_locate · main "Jitters in Duskwood", 1 pin `(18.38, 56.37)`, precision approx, source world:questie | — |
| `locate.quest.giver_location` | quest | "where is the giver of quest 5?" · "where is the giver of quest 93?" · "where does quest 5 start?" | **YES** (phrasing-sensitive) | `where is the giver of quest 5?` → answered · map_locate · main "Jitters' Growling Gut — Duskwood", 1 pin (giver Jitters #288); `where does quest 5 start?` → not_found · quest.fact · `quest_not_found` | route "where does quest N start" to the same locate path |
| `locate.zone.place` | zone | "where is Duskwood?" · "where is Redridge Mountains?" · "where is Stormwind?" | **YES** (odd copy / ambiguity) | `where is Redridge Mountains?` → answered · map_locate · main "Redridge Mountains in Redridge Mountains", body "1 pin on the Redridge Mountains map (UiMap 1433)"; `where is Stormwind?` (eval-06) → ambiguous `locate_ambiguous` | fix main copy for zone focus (zone-name echo); keep ambiguity honest |
| `locate.rare.zone` | zone | "rare mobs in Elwynn" · "rare mobs in Duskwood" · "rare mobs in zone 44" | **YES** (phrasing-sensitive) | `rare mobs in Elwynn` → answered · npc.rare · main "5 listed rare NPCs in Elwynn Forest" (listed 5 / drawn 5 / 0 no-spawn); `rares in Redridge Mountains` → answered · area · "36 quests in Redridge Mountains" (wrong datum); `how many rare mobs are in Redridge Mountains?` → clarify · `rare_zone_required` | extend rare parser to "how many rare mobs" and "rares in" (keep honest clarify when no zone) |
| `locate.service_npc` | npc | "where is the flight master in Redridge?" · "where is the innkeeper in Redridge?" · "where is the repair vendor?" | **PARTIAL** | `where is the flight master in Redridge?` → answered · map_locate · main "Redridge in Redridge Mountains" (focus zone), view rows include `taxi_node` "Lakeshire, Redridge" (25.34, 58.99, client) — datum is in the view, not the main line; innkeeper/repair untested | label the focused service row in main; verify service roles (innkeeper, repair) in the locate resolver |
| `locate.dungeon.entrance` | dungeon | "where is the entrance to Deadmines?" · "where is Uldaman?" · "where is dungeon 70?" | **NO** | `where is the entrance to Deadmines?` → not_found · map_locate · `place_not_found` · "No location found: entrance to Deadmines"; `where is Uldaman?` → ambiguous · map_locate · `locate_ambiguous`; `where is dungeon 70?` → not_found · `place_not_found` | `dungeon` locate intent (ID/name → entrance spawn/zone coordinate); entrance-via-world-object-spawn path named in FEATURES §5A — verify coordinate before promising |

### 3.3 source — what produces X (9)

| Archetype | Entity | Example phrasings | Today | Live evidence | Closes with |
| --- | --- | --- | --- | --- | --- |
| `source.item.drop` | item | "where does Linen Cloth drop?" · "what drops Linen Cloth?" · "Where does Thunderfury drop?" | **NO** | `what drops Linen Cloth?` → not_found · item.fact · `item_not_found`; `where does Linen Cloth drop?` → same | `item.sources` intent over live `/api/v1/items/{id}` `drop_sources` (item 14047: availability partial, counts designed 750 / designed_with_chance 744 / recorded_rows 69 / recorded_base_sources 66; item 19019 empty) |
| `source.item.vendor` | item | "who sells Coarse Thread?" · "where can I buy Coarse Thread?" · "who sells Weak Flux?" | **NO** | `who sells Coarse Thread?` → not_found · item.fact · `item_not_found` (QA-39 YELLOW-1 on ab0feff too) | `item.vendor` intent over live `sold_by` (item 2320: count 6, npc 66 Tharynn Bouden, stack 1, client_buy_price 10, price_key5_match true; item 14047: count 0 / empty) |
| `source.item.quest_reward` | item | "which quest gives Thunderfury?" · "what quest rewards Runecloth?" | **NO** | `which quest gives Thunderfury?` → not_found · quest.fact · `quest_not_found`; `/api/v1/items/19019` has no quest-reward block (fields, drop_sources, sold_by only) | quest-reward join; today `/api/v1/quests/5` gaps include `rewards_not_recorded` (wait-for-data) |
| `source.item.craft` | item | "what profession makes a Linen Bag?" · "what's the recipe for Linen Bag?" | **NO** | `what profession makes a Linen Bag?` → not_found · item.fact · `item_not_found` | recipe→skill link missing (`TradeSkillItem` has only ID+ItemLevel; no recipe→skill link, FEATURES §5A) — pending cjber SkillUp / craft data |
| `source.spell.trainer` | spell | "who teaches divine shield rank 2" · "who trains Frostbolt?" · "Who trains Mining in Orgrimmar?" | **NO** | `who teaches divine shield rank 2` → not_found · item.fact · `item_not_found` (QA-41 YELLOW-2) | `spell.trainer` intent over live `taught_by`: spell 1020 → Brother Wilhelm (#927), rank 2, level 50, 23000 copper Friendly; spell 116 → recorded_count 2, class_count 1 (Archmage Shymm 90 copper Honored) |
| `source.spell.item` | spell | "what item teaches Frostbolt?" · "Which item teaches spell 116?" | **NO** | `what item teaches spell 116?` → answered · spell.fact · main is the spell description (no item named; trace only name/subtext/description/aura) | expose item-teach tier if the export holds it — `/api/v1/spells/116` taught_by today returns trainer rows only (recorded_count 2, class_count 1); needs field measurement |
| `source.quest.giver` | quest | "who gives quest 5?" · "who gives quest 93?" · "Who starts Jitters' Growling Gut?" | **YES** | `who gives quest 5?` → answered · quest.fact · main "… givers Jitters, finishers Chef Grual" | — |
| `source.npc.drops` | npc | "what does Jitters drop?" · "what does a kobold vermin drop?" | **NO** | `what does Jitters drop?` → not_found · item.fact · `item_not_found`; `what does NPC 288 drop?` → not_found · npc.fact · `npc_not_found` | reverse index over `drop_sources` (38,105 rows; item-side only today) by source_npc; no per-NPC endpoint yet |
| `source.quest.rewards` | quest | "what does quest 5 reward?" · "What are the rewards for quest 93?" | **NO** | `what does quest 5 reward?` → not_found · quest.fact · `quest_not_found`; `/api/v1/quests/5` gaps: `money_not_recorded`, `typed_objectives_not_recorded`, `rewards_not_recorded` | wire QuestPackageItem/QuestMoneyReward (100 rows) + world reward layer; label conflicts — wait-for-data |

### 3.4 requirement — what do I need (7)

| Archetype | Entity | Example phrasings | Today | Live evidence | Closes with |
| --- | --- | --- | --- | --- | --- |
| `requirement.item.required_level` | item | "What level do I need for Thunderfury?" · "What is the required level of item 19019?" · "Required level of Runecloth?" | **YES** (phrasing-sensitive; name ambiguity) | `What is the required level of item 19019?` → answered · item.fact · main "Required level 60"; `What level do I need for Thunderfury?` → not_found · `item_not_found`; `What is the required level of Runecloth?` → ambiguous "47 possible matches" | route "what level do I need for X" to the item field path; consider disambiguating name→item in field questions |
| `requirement.item.usable_class` | item | "which classes can use Thunderfury?" · "who can use item 19019?" · "Can a mage use Thunderfury?" | **NO** | `which classes can use Thunderfury?` → not_found · item.fact · `item_not_found`; `who can use item 19019?` → answered · item.fact · main "Thunderfury, … item level 80, quality legendary, required level 60" (no class list) | `ItemSparse.AllowableClass` is held and measured (19019 = -1 all; Tome of Frost Shield 966 = 31360; bitmask decode + read-model field) |
| `requirement.spell.learn_level` | spell | "what level do I learn Frostbolt?" · "What is the level of spell 116?" · "what level do I learn Divine Shield rank 2?" | **NO** | `what level do I learn Frostbolt?` → not_found · item.fact · `item_not_found`; `What is the level of spell 116?` → answered · spell.fact · main is the description (no learn level) | learn-level field; `taught_by` rows carry level (1020 → 50; 116 → 0) and SkillLineAbility/SpellCastingRequirements are held — needs a field measurement before promising |
| `requirement.quest.level` | quest | "What level do I need for quest 5?" · "What is the level of quest 5?" · "What is the level of quest 93?" | **YES** | `What level do I need for quest 5?` → answered · quest.fact · main "Level 20" | — |
| `requirement.quest.prereq_before` | quest | "what comes before quest 66" · "what comes before quest 93" · "what's the pre-quest for quest 5?" | **YES** | `what comes before quest 66` → answered · chain · main "Before The Legend of Stalvan", body "1 quest(s). No prerequisite quest is recorded … Reported, not guessed."; `what comes before quest 93` → answered (2 nodes, 1 edge) | — |
| `requirement.dungeon.level_range` | dungeon | "what level should I be for Uldaman?" · "what level is the Deadmines?" · "level range for Uldaman" | **YES** | `what level should I be for Uldaman?` → answered · dungeon.level · main "Level 41–51, 5 players" | — |
| `requirement.reputation_requirement` | item | "what reputation is needed for Thunderfury?" · "what standing does this item need?" | **NO** | `what reputation is needed for Thunderfury?` → not_found · item.fact · `item_not_found` | SpellCastingRequirements MinFactionID/MinReputation (3,326 rows) + ItemSparse.MinReputation; rep model partial (1,850 conflicts, owner rule pending) |

### 3.5 cost — how much / how long (6)

| Archetype | Entity | Example phrasings | Today | Live evidence | Closes with |
| --- | --- | --- | --- | --- | --- |
| `cost.item.buy_price` | item | "how much does Coarse Thread cost?" · "how much is item 2320?" · "What is the price of Weak Flux?" | **NO** | `how much does Coarse Thread cost?` → not_found · spell.fact · `spell_not_found` (on 5d38b4c; "cost" routes to spell first); `how much is item 2320?` → answered · item.fact · main "Coarse Thread — item level 5, quality common, required level 0" (no price) | live `sold_by` rows carry `client_buy_price` (2320: 10 copper, 6 vendors) and `ItemSparse.BuyPrice` is held (2320=10, 14047=1600, 19019=1276777) |
| `cost.item.sell_price` | item | "how much does Thunderfury sell for?" · "What is the sell price of item 14047?" | **NO** | `What is the sell price of item 14047?` → answered · item.fact · main "Runecloth — item level 50, quality common, required level 0" (no sell price); sell-for phrasing → not_found | `ItemSparse.SellPrice` held (14047=400, 19019=255355, 2320=2) — add to the item read model (not in `fields` today) |
| `cost.spell.mana_cost` | spell | "what is the mana cost of Frostbolt?" · "what is the mana cost of spell 116?" · "How much mana does Frostbolt cost?" | **YES** (since 5d38b4c; multi-rank name clarifies) | `what is the mana cost of spell 116?` → answered · spell.fact · main "Power cost 25 Mana", trace `field · power_cost ← client:SpellPower`; `what is the mana cost of Polymorph: Sheep?` → "Power cost 200 Mana"; `what is the mana cost of Frostbolt?` → ambiguous "59 possible matches" | — (wired by PR #186 `5d38b4c`; multi-rank candidate wall is the named-rank gap below) |
| `cost.spell.cast_time` | spell | "What is the cast time of Frostbolt?" · "what is the cast time of spell 116?" · "What is the cooldown of Frostbolt?" | **NO** | `what is the cast time of spell 116?` → answered · spell.fact · main "Frostbolt — Rank 1, Launches a bolt of frost …" (no cast time); name phrasing → ambiguous | SpellMisc.CastingTimeIndex=16 → SpellCastTimes base 1,500 ms (SpellMisc 33,176 rows, SpellCastTimes 73); SpellCooldowns has 116 StartRecoveryTime 1,500 — join held, needs read-model field |
| `cost.training_cost` | spell | "how much does training Frostbolt cost?" · "how much does Brother Wilhelm charge?" · "what does training cost?" | **NO** | `how much does training Frostbolt cost?` → not_found · spell.fact · `spell_not_found` (5d38b4c); `what does training cost?` → not_found | live `taught_by` carries `costs_decoded` (1020: 23000 copper Friendly, key 5; 116: 90 copper Honored, key 6) — same payload as `source.spell.trainer` |
| `cost.travel_cost` | route | "how much is the flight from Stormwind to Ironforge?" · "how much is the flight from Stormwind to Darkshire?" | **PARTIAL** | `how much is the flight from Stormwind to Ironforge?` → answered · route_flight · body "Cost is currency, not time; no flight time or ETA is recorded in the client tables"; number 50 is in `view.legs[0].cost` / rows[0].cost only (main says "Flight from Stormwind, Elwynn to Ironforge, Dun Morogh") | surface cost in the template text; keep `cost_is_currency` / `flight_time_unavailable` gaps |

### 3.6 where — what is in a place (10)

| Archetype | Entity | Example phrasings | Today | Live evidence | Closes with |
| --- | --- | --- | --- | --- | --- |
| `where.zone.quests` | zone | "What quests are in Redridge Mountains?" · "What quests are in Duskwood?" · "What quests are in zone 10?" | **YES** | `What quests are in Redridge Mountains?` → answered · area · main "36 quests in Redridge Mountains" (36 of 36, cap 50); Duskwood → 76 of 76 with rows truncated at 50 (`truncated: true`) | — |
| `where.zone.activities_by_level` | zone | "What can I do at level 24 in Redridge Mountains?" · "What is here at 20–30 in Redridge Mountains?" · "What can I do at level 30 in Duskwood?" | **YES** | `What can I do at level 24 in Redridge Mountains?` → answered · area · main "11 quests in Redridge Mountains at levels 22–26 (level 24 ±2)" | — |
| `where.zone.level_range` | zone | "what level is Westfall?" · "what level is Redridge Mountains?" · "what level is zone 44?" | **NO** | `what level is Redridge Mountains?` → not_found · item.fact · `item_not_found`; `what level is zone 44?` → answered · area · main "36 quests in Redridge Mountains" (wrong datum); QA-39 "what level is Westfall?" → not_found | oracle has `zone_level.level_range` (`oracle.py`; ZONE-LEVEL-DERIVATION-BRIEF D4=B) but `/api/v1/zones/44` fields do not expose it and no ask intent routes it; add derived, labeled zone-level answer |
| `where.zone.npcs` | zone | "what NPCs are in Redridge Mountains?" · "what's in Redridge?" · "what objects are in Duskwood?" | **NO** | `what NPCs are in Redridge Mountains?` → answered · area · main "36 quests in Redridge Mountains" (confident wrong datum, §6) | world v2 has NPC/object counts per zone (FEATURES: zone 44 = 36 quests / 118 NPCs / 58 objects); compose area payload + route guard |
| `where.dungeon.bosses` | dungeon | "what bosses are in Uldaman?" · "Who are the bosses in the Deadmines?" | **NO** | `what bosses are in Uldaman?` → ambiguous · area · `area_zone_ambiguous` · body "… Uldaman (zone 1337), Uldaman (zone 1517). Use a zone ID; no zone was picked." | live `/api/v1/dungeons/70` fields.encounters (Revelosh 6910, The Lost Dwarves, Ironaya 7228, Obsidian Sentinel 7023; gaps `derived_name_match`, `boss_npc_not_matched`) — dungeon intent, no import |
| `where.dungeon.loot` | dungeon | "what loot drops in Uldaman?" · "What does the Deadmines drop?" | **NO** | `what loot drops in Uldaman?` → ambiguous · area · `area_zone_ambiguous` | no client loot table; derive from `drop_sources` filtered by dungeon NPCs/zone, partial + sample labels (wait-for-data/derived) |
| `where.npc.quests_given` | npc | "which quests does Jitters give?" · "What quests can I hand in to Jitters?" · "which quests does Jitters give" | **PARTIAL** | `which quests does Jitters give?` → not_found · area · `area_zone_not_found` ("No such zone"); `Tell me about NPC 288.` → answered · npc.fact · main "… gives quests Jitters' Growling Gut, Return to Sven, finishes quests Raven Hill, Return to Jitters, Finding the Shadowy Figure" | route NPC→quests/question phrasing to the existing npc.fact payload (gives_quests / finishes_quests) |
| `where.vendor.stock` | vendor | "what does Tharynn Bouden sell?" · "What is on vendor 66's stock?" | **NO** | `what does Tharynn Bouden sell?` → not_found · item.fact · `item_not_found`; `Tell me about NPC 66.` → answered · npc.fact · summary only (no stock) | live `/api/v1/vendors/66` (21 stock entries, client buy prices) + `/api/v1/vendors` index (68 vendors, 1,062 entries, 570 distinct items) |
| `where.trainer.spells` | trainer | "what does Brother Wilhelm teach?" · "What spells does a mage trainer teach?" | **NO** | `what does Brother Wilhelm teach?` → not_found · item.fact · `item_not_found`; `Tell me about NPC 927.` → npc.fact summary only | live `/api/v1/trainers/927` (147 recorded services, EG tier; cjber class tier) + spell `taught_by` |
| `where.travel.route` | route | "how do I get from Stormwind to Ironforge?" · "flight path from Ironforge to Stormwind" · "how do I get from Stormwind to Darkshire?" | **YES** | `how do I get from Stormwind to Ironforge` → answered · route_flight · main "Flight from Stormwind, Elwynn to Ironforge, Dun Morogh", body "1 leg(s) (taxi path(s) 13) on the Eastern Kingdoms map…"; gaps `flight_time_unavailable`, `cost_is_currency` | — |

### 3.7 how-many — counts / ranked lists (6)

| Archetype | Entity | Example phrasings | Today | Live evidence | Closes with |
| --- | --- | --- | --- | --- | --- |
| `howmany.zone.quest_count` | zone | "how many quests are in Redridge Mountains?" · "how many quests in zone 44?" · "how many quests are in Duskwood?" | **YES** | `how many quests are in Redridge Mountains?` → answered · area · main "36 quests in Redridge Mountains"; Duskwood → 76 of 76, rows truncated at 50 | — |
| `howmany.zone.rare_count` | zone | "how many rare mobs are in Redridge Mountains?" · "How many rares in Elwynn?" | **PARTIAL** | `how many rare mobs are in Redridge Mountains?` → clarify · npc.rare · `rare_zone_required` · main "Which zone?"; canonical `rare mobs in Redridge Mountains` → answered · "8 listed rare NPCs" (listed 8 / drawn 8) | extend rare parser cues for "how many rare mobs" / "rares in"; keep the honest zone clarify |
| `howmany.rank.items` | item | "Highest item level weapons" · "Best plate chest for level 40" · "Best plate chest for level 45" | **YES** | `Highest item level weapons.` → answered · rank.items · main "Top item level: Tigole's Boomstick (TEST)" (metric disclosed: item_level; cap 5; DEPRECATED-named excluded; total_matching disclosed) | — |
| `howmany.rank.spells` | spell | "Best spell for level 40" · "Highest damage mage spell" | **NO** (by design) | `Best spell for level 40.` → clarify · rank.items · `rank_spells_not_supported` · main "More detail needed" | deliberate: no spell metric in data; needs owner ruling before any "best spell" claim (FEATURES §5A stats wait-for-data) |
| `howmany.vendor.stock_count` | vendor | "how many items does Tharynn Bouden sell?" · "how many vendors are recorded?" | **NO** | `how many items does Tharynn Bouden sell?` → not_found · item.fact · `item_not_found` | vendor intent over live counts (68 vendors / 1,062 stock entries / 570 distinct items) — same payload as `where.vendor.stock` |
| `howmany.set.piece_count` | item_set | "how many pieces are in set 201?" · "How many items in set 201?" | **NO** | `how many pieces are in set 201?` → not_found · item.fact · `item_not_found` | live `/api/v1/item-sets/201` fields.members (8) — same card as `identify.item_set.members` |

### 3.8 compare (6)

| Archetype | Entity | Example phrasings | Today | Live evidence | Closes with |
| --- | --- | --- | --- | --- | --- |
| `compare.items` | item | "Compare item 39 and item 44" · "Compare item 44 and item 121" · "Compare Thunderfury and Ashkandi" | **YES** | `Compare item 2189 and item 208424.` → answered · compare.items · main "Compare Tigole's Boomstick (TEST) vs Sun Shades" | — |
| `compare.spells` | spell | "Compare spell 56 and spell 67" · "Compare spell 116 and spell 143" · "Compare Frostbolt and Fireball" | **PARTIAL** | `Compare spell 56 and spell 67.` → answered · compare.spells · main "Compare Stun vs Vindication"; `Compare Frostbolt and Fireball.` → ambiguous · compare.items · `compare_entity_not_resolved` · "23 possible matches" — IDs work, names don't | name+rank→SpellID resolution (shared with named-rank); then compare.spells by ID already works |
| `compare.spell_ranks` | spell | "Compare Frostbolt rank 1 and rank 2" · "Compare every Frostbolt rank" · "Which Frostbolt rank should I use?" | **NO** | `Compare Frostbolt rank 1 and rank 2.` → not_found · compare.items · `compare_entity_not_resolved` | name+rank resolution (Frostbolt rank 1 = 116, rank 2 = 205) → existing compare.spells; rank table view if desired |
| `compare.quests` | quest | "Compare quest 5 and quest 93" · "Which quest is better, 5 or 93?" | **NO** | `Compare quest 5 and quest 93.` → not_found · compare.items · `compare_entity_not_resolved` | generalize compare to world kinds (quest API fields title/level/zone_name/side/givers/finishers); shared fields only, no "better" claim without a metric |
| `compare.npcs` | npc | "Compare Jitters and Tharynn Bouden" · "Compare NPC 288 and NPC 66" | **NO** | `Compare NPC 288 and NPC 66.` → not_found · compare.items · `compare_entity_not_resolved` | same generalization over npc API fields (name/level/zone_name/gives_quests/finishes_quests/spawns) |
| `compare.sets` | item_set | "Compare set 201 and set 202" · "Which set is better?" | **NO** | `Compare set 201 and set 202.` → not_found · compare.items · `compare_entity_not_resolved` | live `/api/v1/item-sets/{id}` fields name/members/bonuses; compare shared fields only; "better" not claimable |

### 3.9 when — order / change / schedule (6)

| Archetype | Entity | Example phrasings | Today | Live evidence | Closes with |
| --- | --- | --- | --- | --- | --- |
| `when.chain_after` | quest | "what's after quest 5" · "what's after quest 93" · "what's after quest 240" | **YES** | `what's after quest 5` → answered · chain · main "After Jitters' Growling Gut", body "3 quest(s). 1 solid link(s), 1 dashed …"; `what's after quest 240` → answered, 1 node / 0 edges, gaps `chain_no_successors`, `static_relation_layer_only` | — |
| `when.chain_leads` | quest | "what chain leads to The Legend of Stalvan" · "what chain leads to quest 240" · "what chain leads to quest 5" | **YES** | `what chain leads to The Legend of Stalvan` → answered · chain · main "Quest chain leading to The Legend of Stalvan", body "13 quest(s). 12 solid link(s), 0 dashed …"; quest 5 → 1 node, 0 edges, `chain_no_prerequisites` | — |
| `when.build.changed_since_era` | build | "what changed between Classic Era and Forever?" · "What's new in Forever?" · "what changed in this build?" | **NO** | `what changed between Classic Era and Forever?` → not_found · item.fact · `item_not_found` (QA-36 GAP-YELLOW-2: `/diff` answers it; nothing routes from ask) | ask intent returning a typed summary + link to live `/diff` (diff DB `diff-forever-1601-71619-vs-era-1159.sqlite`, policy live_vs_era, release v2026.12.2, `diff_available: true`) |
| `when.item.changed_vs_era` | item | "what changed about Thunderfury in Forever?" · "Was Thunderfury changed from Classic?" | **NO** | `what changed about Thunderfury in Forever?` → not_found · item.fact · `item_not_found` | per-record diff lookup in the diff DB; per-record badge/API not live (FEATURES §5C "New in Forever" parity needed) |
| `when.spell.changed_vs_era` | spell | "is Frostbolt changed from Classic?" · "What changed about Frostbolt in Forever?" | **NO** | `is Frostbolt changed from Classic?` → not_found · item.fact · `item_not_found` | same per-record diff lookup; diff DB holds spell deltas; ForeverDB spell page shows "Changed from Classic Era" |
| `when.event.schedule` | event | "when is the Darkmoon Faire?" · "When does Brewfest start?" | **NO** | `when is the Darkmoon Faire?` → not_found · item.fact · `item_not_found` | Holidays 23 rows + Date/Duration columns held; no schedule semantics per FEATURES §5A — wait-for-data |

---

## 4. Baseline roll-up and phrasing fragility

**Counts (67 archetypes):** YES 24 (35.8%) · PARTIAL 7 (10.4%) · NO 36 (53.7%).
By class: identify 6/2/3 · locate 4/1/1 · source 1/0/8 · requirement 4/0/3 · cost 1/1/4 ·
where 3/1/6 · how-many 2/1/3 · compare 1/1/4 · when 2/0/4.

**Phrasing fragility observed on working archetypes** (why a "YES" still needs eval rows):

| Query | Observed | Native phrasing that works |
| --- | --- | --- |
| `where does quest 5 start?` | not_found · quest.fact · `quest_not_found` | `where is the giver of quest 5?` |
| `What level do I need for Thunderfury?` | not_found · item.fact · `item_not_found` | `What is the required level of item 19019?` |
| `What is the required level of Runecloth?` | ambiguous · "47 possible matches" (name pool) | `What is the required level of item 14047?` |
| `which quests does Jitters give` | not_found · area · `area_zone_not_found` | `Tell me about NPC 288.` (fields.gives_quests) |
| `how many rare mobs are in Redridge Mountains?` | clarify · `rare_zone_required` | `rare mobs in Redridge Mountains` |
| `rares in Redridge Mountains` | answered · area · "36 quests in Redridge Mountains" (wrong datum) | `rare mobs in …` |
| `where is the flight master in Redridge?` | answered · map_locate · main "Redridge in Redridge Mountains"; pin row is correct (`Lakeshire, Redridge`) | existing eval-06 row; main label weak |
| `where is Redridge Mountains?` | answered · main "Redridge Mountains in Redridge Mountains" | zone focus works; copy echoes |
| `what is the mana cost of Frostbolt?` | ambiguous · spell.fact · "59 possible matches" (all ranks) | `what is the mana cost of spell 116?` / single-rank name |
| `What is the level of spell 116?` | answered · spell.fact · description text (no level) | no working phrasing for learn level yet |
| `who can use item 19019?` | answered · item.fact · summary only (no class list) | no working phrasing yet |
| `what is the sell price of item 14047?` | answered · item.fact · summary only (no price) | no working phrasing yet |
| `how much is item 2320?` | answered · item.fact · summary only (no price) | no working phrasing yet |
| `what item teaches spell 116?` | answered · spell.fact · description only (no item) | no working phrasing yet |
| `what level is zone 44?` | answered · area · "36 quests in Redridge Mountains" (wrong datum) | no working phrasing yet |
| `what NPCs are in Redridge Mountains?` | answered · area · "36 quests in Redridge Mountains" (wrong datum) | no working phrasing yet |

**Why these matter for eval:** a single "expected_status: answered" row can pass while the asked
field is absent. The proposed eval rows in §7 assert the requested field/value, empty vs missing,
and view focus/count — not just status.

---

## 5. Gap ranking — top 10 unanswerable-but-askable archetypes

**Scoring (auditable, ordinal).**
`Frequency F` = explicit-player-question evidence: `F3` = ≥2 explicit player-question sources
(ForeverDB `/ask` sample prompts, ForeverDB comment prompts, Wowhead comment bodies, QA 35–41 /
gap-sweep player questions) or 1 explicit + ≥2 structural sources; `F2` = 1 explicit source or ≥2
structural sources (ForeverDB page headings/affordances, Wowhead page tables, FEATURES query rows);
`F1` = 1 structural source or none.
`Closability C` = `C3` datum already served by a live `/api/v1/*` endpoint or already in the ask
record (routing/payload work only); `C2` datum held in the pinned export / world / oracle tables
(measured) but not served; `C1` wait-for-data, by-design decline, or unverified.
`Score = F × C`; ties broken by explicit-source count, then C, then internal QA evidence.

### 5.1 Ranked gap table (all 36 NO archetypes)

| # | Archetype | F | C | Score | Evidence (explicit → structural) | What closes it | Card |
| ---: | --- | ---: | ---: | ---: | --- | --- | --- |
| 1 | `identify.spell.named_rank` | 3 | 3 | **9** | FD-ask 'What does Holy Strike rank 3 do?'; QA-41 'divine shield rank 2'; FD spell page 'Which rank should I use?' | resolve name+subtext ('Rank 2') to SpellID (Frostbolt R2 = 205; Divine Shield R2 = 1020); Spell.NameSubtext_lang held | card 1 |
| 2 | `source.item.drop` | 3 | 3 | **9** | FD-ask 'Where does Linen Cloth drop?'; FD item comment prompt 'where it drops'; WH drop table | item.sources intent over live drop_sources (14047: designed 750, recorded_rows 69; 19019 empty) | card 2 |
| 3 | `source.spell.trainer` | 3 | 3 | **9** | FD-ask 'Who trains Mining in Orgrimmar?'; QA-41 'who teaches divine shield rank 2'; FEATURES 'where do I train' | spell.trainer intent over live taught_by (1020: Brother Wilhelm #927, rank 2, lvl 50, 23000c Friendly) | card 3 |
| 4 | `identify.item_set.members` | 3 | 3 | **9** | QA-GAP-SWEEP-05 'what is in set 201 and what are the bonuses?'; FD sets; FEATURES §5A | item_set intent over live /api/v1/item-sets/201 (8 members, thresholds 3/5/8) | card 4 |
| 5 | `source.item.vendor` | 3 | 3 | **9** | QA-39 'who sells coarse thread?'; FD item 'Where to get it'; WH sold-by; FEATURES §5A | item.vendor intent over live sold_by (2320: 6 vendors, client_buy_price 10c; 14047 empty) | card 5 |
| 6 | `when.build.changed_since_era` | 3 | 3 | **9** | QA-36 'what changed between Classic Era and Forever?'; FD datamine; FEATURES 'What changed?' | diff.summary intent + pointer to live /diff (release v2026.12.2; diff_available true) | card 6 |
| 7 | `identify.reputation.overview` | 3 | 2 | **6** | QA-GAP-SWEEP-07 'which faction and what rewards?'; FD reputation; FEATURES §5A | faction intent + clarify; world/Polestar rep rewards with conflict disclosure (1,850 conflicts need owner rule) | card 7 |
| 8 | `where.zone.level_range` | 3 | 2 | **6** | QA-39 'what level is Westfall?'; FD zone 'estimate'; FEATURES 'what level is this zone?' | oracle zone_level.level_range exists (oracle.py; D4=B) but not in /api/v1/zones/44 fields; add labeled derived answer | card 8 |
| 9 | `cost.item.buy_price` | 2 | 3 | **6** | FD item tooltip/vendor price; WH item price; FEATURES vendors prices | live sold_by client_buy_price (2320=10c) / ItemSparse.BuyPrice held (2320=10, 19019=1276777) | card 5 (bundled) |
| 10 | `cost.training_cost` | 2 | 3 | **6** | FD spell 'Learned from'; WH spell 'Training cost'; FEATURES trainers | taught_by costs_decoded live (1020: 23000c Friendly; 116: 90c Honored) — same payload as card 3 | card 10 |
| 11 | `where.dungeon.bosses` | 2 | 3 | **6** | FD dungeon bosses; WH dungeon bosses; FEATURES 'what's in Deadmines' | live /api/v1/dungeons/70 fields.encounters + gaps derived_name_match/boss_npc_not_matched | — |
| 12 | `where.vendor.stock` | 2 | 3 | **6** | FD vendor page; WH NPC sold items; FEATURES vendors | live /api/v1/vendors/66 stock (21 entries) + index (68 vendors/1,062 entries) | — |
| 13 | `where.trainer.spells` | 2 | 3 | **6** | FD trainers; WH spell trainer table; FEATURES trainers | live /api/v1/trainers/927 (147 services) + spell taught_by | — |
| 14 | `howmany.vendor.stock_count` | 2 | 3 | **6** | FD vendors; FEATURES vendors | vendor intent over live counts (68 vendors/1,062 entries/570 distinct items) — same card as vendor stock | — |
| 15 | `howmany.set.piece_count` | 2 | 3 | **6** | FD sets; FEATURES sets | live /api/v1/item-sets/201 fields.members (8) — same card as card 4 | — |
| 16 | `locate.dungeon.entrance` | 2 | 2 | **4** | FD dungeon page entrance coords; FEATURES 'what's in Deadmines ... where' | dungeon locate intent (ID/name -> entrance spawn/zone coord); verify entrance path first | — |
| 17 | `source.npc.drops` | 2 | 2 | **4** | WH NPC drops; FEATURES drop sources | reverse index over drop_sources (38,105 rows) by source npc; no per-NPC endpoint | — |
| 18 | `requirement.item.usable_class` | 2 | 2 | **4** | FD item 'Which classes can use it'; WH item 'Can be equipped by' | ItemSparse.AllowableClass held (19019=-1 all; 966=31360) + read-model field + bitmask decode | — |
| 19 | `requirement.spell.learn_level` | 2 | 2 | **4** | FD spell 'Requires level 4'; WH spell Quick Facts 'Requires level 4' | learn-level field; taught_by level (1020=50, 116=0) / SkillLineAbility / SpellCastingRequirements held; measure first | — |
| 20 | `requirement.reputation_requirement` | 2 | 2 | **4** | FD item 'needs reputation with Thorium Brotherhood'; FEATURES rep | SpellCastingRequirements MinFactionID/MinReputation (3,326 rows) + ItemSparse.MinReputation; rep model partial | — |
| 21 | `cost.item.sell_price` | 2 | 2 | **4** | FD item tooltip Sell Price; WH item Sell Price | ItemSparse.SellPrice held (14047=400, 19019=255355, 2320=2); add to item read model | — |
| 22 | `cost.spell.cast_time` | 2 | 2 | **4** | FD spell cast time; WH Spell Details Cast time/Cooldown | SpellMisc.CastingTimeIndex=16 -> SpellCastTimes 1,500 ms (33,176 / 73 rows); join held | — |
| 23 | `where.zone.npcs` | 2 | 2 | **4** | FD maps zone NPCs; FEATURES 'what is zone 44 and what is in it?' | world v2 NPC/object counts (zone 44 = 118 NPCs / 58 objects); compose area payload + route guard | — |
| 24 | `when.item.changed_vs_era` | 2 | 2 | **4** | FD item 'Changed from Classic'; FEATURES §5C 'New in Forever' | per-record diff lookup in diff DB; per-record badge/API not live | — |
| 25 | `when.spell.changed_vs_era` | 2 | 2 | **4** | FD spell 'Changed from Classic Era'; FD spell page compare | same per-record diff lookup; diff DB holds spell deltas | — |
| 26 | `source.quest.rewards` | 3 | 1 | **3** | WH comment 'I got 390 experience for this.., anyone else?'; FD/WH Rewards | wire QuestPackageItem/QuestMoneyReward (100 rows) + world rewards; label conflicts | — |
| 27 | `compare.spell_ranks` | 1 | 3 | **3** | FD spell page 'Compare every Frostbolt rank' | name+rank resolution (card 1) -> existing compare.spells by IDs | — |
| 28 | `compare.sets` | 1 | 3 | **3** | FEATURES 'compare set A and B' | live /api/v1/item-sets/{id} fields name/members/bonuses; no 'better' claim | — |
| 29 | `source.item.quest_reward` | 2 | 1 | **2** | FD item 'Where to get it -> Quest reward'; WH related quests | quest-reward join; quest API gaps rewards_not_recorded today (wait-for-data) | — |
| 30 | `source.item.craft` | 2 | 1 | **2** | FD profession pages; FEATURES §5A professions | recipe->skill link missing in export; pending cjber SkillUp / craft data | — |
| 31 | `where.dungeon.loot` | 2 | 1 | **2** | FD dungeon loot; FEATURES dungeon loot | no client loot table; derive from drop_sources by dungeon NPC/zone, partial + sample labels | — |
| 32 | `when.event.schedule` | 2 | 1 | **2** | FD events; FEATURES events | Holidays 23 rows + Date/Duration held; no schedule semantics (wait-for-data) | — |
| 33 | `source.spell.item` | 1 | 2 | **2** | FD spell 'Learned from Tome of Frostbolt' | expose item-teach tier if held; taught_by today trainer-only (recorded_count 2, class_count 1) | — |
| 34 | `compare.quests` | 1 | 2 | **2** | FEATURES 'compare quest A and B' | generalize compare to world kinds (quest fields); shared fields only, no 'better' claim | — |
| 35 | `compare.npcs` | 1 | 2 | **2** | FEATURES 'compare NPC A and B' | generalize compare over npc API fields; shared fields only | — |
| 36 | `howmany.rank.spells` | 1 | 1 | **1** | FEATURES rank/stat wait-for-data | by design: no spell metric; keep rank_spells_not_supported (owner ruling) | — |

### 5.2 Top 10 cards (bender-sized; one per archetype, bundles noted)

Each card is docs-only here — nothing was created on the board. Check the concurrent-work note in
§0 first: in-flight branches already touch item_set/diff (#4, #6), zone levels (#8), and
vendor/trainer (#5, #9, #10, #12–#14).

**1. `identify.spell.named_rank` — card "ask: spell name+rank resolution"** (score 9)
- Scope: one shared resolver for `<name> rank N` / `<name> (Rank N)` / `rank N <name>` →
  SpellID by name + `Spell.NameSubtext_lang`; feeds `spell.fact`, `compare.spells`, trainer/cost
  questions. Preserve today's ambiguity for name-only queries.
- Data: held in `Spell` (33,197 rows; e.g. Frostbolt Rank 2 = 205, Rank 3 = 837; Divine Shield
  Rank 2 = 1020). No new import.
- Eval rows: 8–10 (Frostbolt rank 2 → 205; Divine Shield rank 2 → 1020; unknown rank → not_found;
  rank on a spell without subtext; compare Frostbolt rank 1 vs rank 2; name-only ambiguity kept).
- Acceptance: `What does Frostbolt rank 2 do?` returns spell 205's text; `divine shield rank 2`
  resolves to 1020; `Compare Frostbolt rank 1 and rank 2.` returns `compare.spells` 116 vs 205;
  existing eval files + 55 proposed rows stay green; no regression on the 67-query probe set.
- Size: XS–S (≤1 day). **Smallest first slice candidate.**

**2. `source.item.drop` — card "ask: item drop sources"** (score 9)
- Scope: `item.sources` intent for "what drops X" / "where does X drop" / "who drops X"; returns
  the existing typed `drop_sources` payload (designed + recorded tiers, counts, conflicts,
  availability) + a table view; explicit partial/empty copy.
- Data (live): `/api/v1/items/14047` `drop_sources` availability partial, counts designed 750 /
  designed_with_chance 744 / recorded_rows 69 / recorded_base_sources 66; item 19019
  `availability: empty`; layers `world:polestar` (target 1.60.1.71346) and `world:eglink`.
- Eval rows: 10–12 (14047 answered/partial with counts; 19019 honest empty; unknown item;
  name ambiguity; phrasing variants; no "complete" claim; layer provenance asserted).
- Acceptance: exact query returns typed payload with counts + layers + gaps, never a completion
  claim; empty item says "no drop sources recorded in the loaded layers" (not "does not drop");
  no new import; view degrades to list without JS.
- Size: S (1–2 days).

**3. `source.spell.trainer` — card "ask: who teaches a spell"** (score 9)
- Scope: `spell.trainer` intent over existing `spell.taught_by`; resolve spell by ID/name/rank
  (depends on card 1), return recorded (EG Link) and class (cjber) tiers with npc link, rank_text,
  level, decoded cost, layer build, sparse-sample copy; expected/empty honest.
- Data (live): `/api/v1/spells/1020` taught_by → Brother Wilhelm (#927), rank 2, level 50,
  23,000 copper (Friendly, key 5, `client:GlobalStrings.FACTION_STANDING_LABEL5`); spell 116 →
  recorded_count 2, class_count 1 (Archmage Shymm 90 copper Honored).
- Eval rows: 10–12 (ID, unique name, rank phrasing, multi-rank name → ambiguous, no trainer
  recorded → honest partial, wrong-class control, unknown spell).
- Acceptance: `who teaches divine shield rank 2` answers with trainer + cost + layer; never
  invents a trainer; layer build (1.60.1.71542) vs served build (1.60.1.71619) stated on-page.
- Size: S (1–2 days; shares the rank resolver with card 1).

**4. `identify.item_set.members` — card "ask: item set (members + bonuses)"** (score 9)
- Scope: `item_set` intent for set ID/name; return name, members, bonuses (threshold + spell name
  raw), required skill; count phrasing ("how many pieces") covered by the same payload.
- Data (live): `/api/v1/item-sets/201` → "Arcanist Regalia", 8 members (16802, 16799, 16795,
  16800, 16801, 16796, 16797, 16798), bonuses thresholds 3/5/8 (9346/23545/26175); export
  ItemSet 545 / ItemSetSpell 1,516; 304/541 sets have zero named members (FEATURES §5A).
- Eval rows: 8–10 (set 201 by ID/name; count; bonus thresholds; unknown set; zero-member set
  honest partial; name ambiguity).
- Acceptance: exact FEATURES query answers with members + thresholds; bonus text stays raw spell
  names/templates (no invented prose); gaps rendered, not hidden.
- Size: S (1–2 days).

**5. `source.item.vendor` + `cost.item.buy_price` — card "ask: item vendor & buy price"** (score 9; bundled: same endpoint/payload)
- Scope: `item.vendor` intent for "who sells X" / "where can I buy X" / "how much does X cost";
  returns vendor rows (npc, stack, client_buy_price, costs_decoded, price_key5_match, entry_sources)
  + attribution and sparse-sample disclosure. Bundles `cost.item.buy_price` (archetype 9 in the
  gap table) because the price is a column of the same `sold_by` payload.
- Data (live): `/api/v1/items/2320` sold_by count 6 (Tharynn Bouden #66, stack 1,
  client_buy_price 10, key5 match true; 570 distinct items in sample); 14047 count 0 / empty;
  19019 empty; `/api/v1/vendors` 68 vendors / 1,062 entries.
- Eval rows: 10–12 (2320 vendors + price; empty item honest; unknown item; name ambiguity;
  "how much" routes here; price_key5 provenance; attribution present).
- Acceptance: `who sells Coarse Thread?` returns the 6 vendors incl. 10c price; empty is explicit
  "not recorded in EG Link sample, not a claim no vendor sells it"; attribution CC BY 4.0 on payload.
- Size: S (1–2 days).

**6. `when.build.changed_since_era` — card "ask: what changed (diff pointer + typed summary)"** (score 9)
- Scope: `diff.summary` intent for "what changed between Classic Era and Forever?" / "what's new
  in Forever?"; returns a small typed summary computed from the live diff envelope + link to
  `/diff`; no editorial, no build-vs-build claim, PTR namespace untouched.
- Data (live): `/api/v1/manifest` release v2026.12.2 (policy live_vs_era, diff_available true);
  diff DB `diff-forever-1601-71619-vs-era-1159.sqlite`; `/diff` answers the QA-36 query.
- Eval rows: 6–8 (QA-36 query answered with pointer + computed counts; "what's new in Forever"
  variant; unknown/ambiguous build qualifier → clarify; stale_vs_manifest computed, not asserted).
- Acceptance: query no longer dead-ends at item_not_found; numeric claims come only from the diff
  envelope; link target reachable; no "buffs/nerfs" verdict labels.
- Size: S (1–2 days).

**7. `identify.reputation.overview` — card "ask: faction/reputation overview"** (score 6)
- Scope: `faction` intent; a question with no faction named ("which faction and what rewards?")
  clarifies with faction candidates; a named faction returns rewards/quests from the held layer
  with conflict disclosure. Depends on an owner ruling for the 1,850 shared-quest conflicts
  (FEATURES §5A); until then only unambiguous rows may answer.
- Data: Faction 253 / FactionTemplate 454; world v2 reputation_reward 2,644 quests; Polestar
  3,052 rows / 2,485 quests; 1,850 shared-quest conflicts measured.
- Eval rows: 6–8 (no faction → clarify; Stormwind → answered/partial with conflict gap; unknown
  faction → not_found; conflict row surfaced not hidden).
- Acceptance: never invents a reward; conflict count/gap in trace; honest partial when the model
  is contested.
- Size: S–M (owner input blocks full scope; smallest slice is clarify + per-faction rewards).

**8. `where.zone.level_range` — card "ask: zone level range (derived, labeled)"** (score 6)
- Scope: `zone.level` intent for "what level is Westfall / zone 44 / Redridge Mountains"; returns
  a derived range with method label + candidate handling (Westfall zone 40 vs 206 ambiguous);
  no "exact" claim (derived, per ZONE-LEVEL-DERIVATION-BRIEF D4=B).
- Data: oracle `zone_level.level_range` (`oracle.py`; rules v1.3) — not exposed in
  `/api/v1/zones/44` fields today; zone page shows quest levels only.
- Eval rows: 6–8 (zone 40/44 by ID/name; ambiguous Westfall; unknown zone; derived label in trace;
  no client claim).
- Acceptance: `what level is Westfall?` answers with a derived, labeled range and provenance; no
  client-source claim; ambiguous names clarify.
- Size: S (1–2 days; schema/oracle + payload + template).

**9. `cost.item.buy_price` — same card as #5** (score 6)
- See #5. Separate archetype in the taxonomy because the question is a price, not a vendor list;
  same payload. Do not create a second card.

**10. `cost.training_cost` — card "ask: training cost (taught_by cost)"** (score 6)
- Scope: `spell.train_cost` intent ("how much does training X cost", "what does trainer Y
  charge") over existing `taught_by` costs_decoded; list trainer + cost + standing requirement +
  layer build; multiple trainers listed; no trainer recorded → honest partial. Shares payload with
  card 3 (can ship as one slice).
- Data (live): spell 1020 → 23,000 copper Friendly (key 5) at Brother Wilhelm; spell 116 → 90
  copper Honored (key 6) at Archmage Shymm; costs decoded from client GlobalStrings.
- Eval rows: 6–8 (1020 cost; 116 cost; no-trainer partial; multi-trainer listing; unknown spell;
  standing decode provenance).
- Acceptance: exact cost + standing + trainer + layer; absent trainer never 0/blank-as-fact.
- Size: XS–S (same payload as card 3).

**Next tier (ranks 11 and below; equal or lower score; re-rank after the top 10):**
`where.vendor.stock` (6), `where.trainer.spells` (6), `where.dungeon.bosses` (6),
`howmany.set.pieces` (6, same card as #4), `howmany.vendor.stock_count` (6, same card as #5),
`locate.dungeon.entrance` (4), `source.npc.drops` (4), `requirement.item.usable_class` (4),
`requirement.spell.learn_level` (4), `requirement.reputation_requirement` (4),
`cost.item.sell_price` (4), `cost.spell.cast_time` (4), `where.zone.npcs` (4),
`when.item.changed_vs_era` (4), `when.spell.changed_vs_era` (4), `compare.spell_ranks` (3),
`compare.sets` (3), `source.quest.rewards` (3), and the wait-for-data tail
(`source.item.quest_reward`, `source.item.craft`, `where.dungeon.loot`, `when.event.schedule`,
`source.spell.item`, `compare.quests`, `compare.npcs`, `howmany.rank.spells`).

**Closability tally for the 36 gaps (computed from the table):** C3 = 15 archetypes (live
endpoint/record already serves the datum), C2 = 15 (held tables/derived layer, measured), C1 = 6
(wait-for-data/by-design/unverified). Counts are
classifications of the rows in the gap table; "unverified" (e.g. spell learn level, item-teach
tier) is scored C2 only where a table was measured; otherwise C1.

---

## 6. Engine behaviors found while probing (ask-lane notes)

### 6.1 Confident non-answers (worse than an honest miss)

On `5d38b4c`, these unsupported questions return `status: answered` with a **different** default
datum. Per the house rule ("reported, not guessed"), these should clarify or miss with a reason,
not answer an unrelated field:

| Query | Answer returned | Asked datum | Why it happens (observed) |
| --- | --- | --- | --- |
| `what NPCs are in Redridge Mountains?` | answered · area · "36 quests in Redridge Mountains" | NPC list/count | area intent catches any "what … in <zone>" and returns quests |
| `what level is zone 44?` | answered · area · "36 quests in Redridge Mountains" | zone level range | area intent treats "level" as a quest-level band cue, not zone level |
| `rares in Redridge Mountains` | answered · area · "36 quests in Redridge Mountains" | rare list | rare cue regex requires "rare mobs/creatures/…", not "rares" |
| `what is the sell price of item 14047?` | answered · item.fact · "Runecloth — item level 50, quality common, required level 0" | sell price | unknown field tail falls back to the default item summary |
| `how much is item 2320?` | answered · item.fact · "Coarse Thread — item level 5, quality common, required level 0" | buy price | same default-field fallback |
| `who can use item 19019?` | answered · item.fact · summary (name/ilvl/quality/req level) | usable classes | same default-field fallback |
| `what item teaches spell 116?` | answered · spell.fact · description text | teaching item | spell intent ignores "item teaches" and returns description |
| `What is the level of spell 116?` | answered · spell.fact · description text | learn level | default spell fields |
| `what is the cast time of spell 116?` | answered · spell.fact · description text | cast time | default spell fields |

**Cross-cutting card (not in the top-10 because it is a guard, not a new intent):** "ask: unsupported
field/cue must clarify or miss, never default-summary". Smallest slice: when a recognized entity has
an unrecognized question tail (price, classes, cast time, NPCs-in-zone, level-of-zone), return
`clarify`/`not_found` with a named reason + suggestions instead of the summary; lock with eval rows
that assert the *absence* of a confident wrong answer.

### 6.2 Honest behaviors worth locking with eval rows

- Empty vs missing is already distinct: item 14047 description `""` → `partial` + `empty_text:
  description`; item 17 description null → `partial` + `missing: description` (proposed rows in §7).
- Chain roots/successors report honest gaps: `what comes before quest 66` → `chain_no_prerequisites`;
  `what's after quest 240` → `chain_no_successors`; `what chain leads to quest 5` → 1 node, gaps.
- Area cap honesty: Duskwood has 76 quests; `total_matching 76`, rows capped at 50,
  `truncated: true`; Redridge 36 of 36 not truncated.
- Rare list honesty: `rare mobs in Duskwood` → 6 listed / 6 drawn / 0 no-spawn, provenance
  `community:foreverdb commit c739c0ab`, "annotation, not client data".
- Flight cost is currency: `cost_is_currency` + `flight_time_unavailable` gaps are correct; the
  number (50 copper) is in `view.legs[0].cost` but the body only says "Cost is currency, not
  time" — cost needs surfacing in the text template (archetype `cost.travel_cost`, PARTIAL).

### 6.3 Rank/name candidate walls

- `what is the mana cost of Frostbolt?` → `ambiguous` with 59 candidate IDs (all ranks/NPC
  variants); `What is the required level of Runecloth?` → `ambiguous` with 47 matches.
  The single-rank/ID paths work; multi-rank name questions need the shared rank resolver (card 1)
  or a ranked-candidate view (top 3 with subtext), not a 59-row wall. This is an ask-lane UX
  decision (see §9).

---

## 7. Eval-row proposals (55 rows, add-only, verified on 5d38b4c)

**Status: verified green.** Three drop-in CSVs were written to match `run_ask_eval.py`'s exact
headers (the runner enables area/view/rare checks only when their columns are present, so the rows
are split by column family exactly as `ask-eval-05/06/07` are). Run on the `5d38b4c` tree against
the pinned DBs:

```
ask-eval-09-facts.csv   30/30 passed
ask-eval-10-view.csv    22/22 passed
ask-eval-11-rare.csv     3/3 passed
```

Command (same as §1):

```
python3 toolkit/validation/run_ask_eval.py \
  --db /home/ian/notthott-data/wowf-1.60.1.71619.sqlite \
  --world-db /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite \
  --oracle-db /home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite \
  --template <file.csv> --out <report.json>
```

Every row is add-only (no existing expectation changed or loosened). Rows cover **22 of the 23
YES archetypes** (2–3 each); the 23rd, `cost.spell.mana_cost`, was already covered by PR #186's 6
rows in `ask-eval-02.csv` and is not duplicated here. Four rows are working-phrasing guards for
two PARTIAL archetypes (`compare.spells` by ID; `cost.travel_cost` view cost).

### 7.1 Mapping archetype → proposed file / rows

| Archetype | File | Rows | What the rows assert |
| --- | --- | ---: | --- |
| `identify.item.attribute` | 09-facts | 3 | item 19019 ilvl 80; 14047 quality 1; inventory_type 0 |
| `identify.item.description` | 09-facts | 2 | 14047 empty string (empty_text) vs item 17 null (missing) |
| `identify.spell.effect` | 09-facts | 3 | Divine Shield 1020 / Thunderfury 21992 templates; "Tell me about spell 116" |
| `identify.quest.summary` | 09-facts | 2 | quest 93 title; quest 5 zone |
| `identify.npc.summary` | 09-facts | 2 | NPC 66 zone; NPC 272 level (string "30") |
| `identify.object.summary` | 09-facts | 2 | object 33 zone; object 32 name |
| `source.quest.giver` | 09-facts | 2 | quest 93 / quest 5 (giver nested in fields.givers; noted) |
| `requirement.item.required_level` | 09-facts | 3 | 19019 = 60; 14047 = 0; item 17 partial missing required_level |
| `requirement.quest.level` | 09-facts | 2 | quest 93 = 20; quest 66 = 28 |
| `requirement.dungeon.level_range` | 09-facts | 3 | Deadmines min 17; Shadowfang Keep max 30; Gnomeregan partial (missing 3 fields) |
| `howmany.rank.items` | 09-facts | 2 | plate chest level 45 / 50; same top 5, item_level 65, entity ids pinned |
| `compare.items` | 09-facts | 2 | pair 44;121 and 14047;2320; first-side item_level |
| `compare.spells` (PARTIAL guard) | 09-facts | 2 | 116;143 subtext "Rank 1"; 56;720 name "Stun" |
| `cost.spell.mana_cost` (YES) | (existing) | 0 new | already covered by PR #186 `5d38b4c` — 6 rows in `ask-eval-02.csv` (25 Mana, 200 Mana, 5 Rage, partial spell 56, ambiguous ranks) |
| `locate.npc.position` | 10-view | 2 | Tharynn Bouden (12/1429), Chef Grual (10/1431), 1 pin |
| `locate.quest.giver_location` | 10-view | 2 | quest 93 / quest 5 giver pins (zone 10, UiMap 1431) |
| `locate.zone.place` | 10-view | 2 | Duskwood (10/1431), Redridge Mountains (44/1433) |
| `requirement.quest.prereq_before` | 10-view | 2 | quest 93 / 240: chain 2 nodes, 1 edge, static_relation_layer_only |
| `cost.travel_cost` (PARTIAL guard) | 10-view | 2 | Stormwind→Ironforge path 13 (62 pts, cost 50 noted), →Darkshire path 23 (20 pts, cost 330 noted) |
| `where.travel.route` | 10-view | 2 | "flight path from Stormwind to Ironforge"; question-mark variant; path 13 |
| `where.zone.quests` | 10-view | 2 | Duskwood 76 (cap 50, truncated) and zone 10; ordered quest ids + gaps |
| `where.zone.activities_by_level` | 10-view | 2 | Duskwood level 30 (±2: 28–32, 33 quests); Redridge level 25 (±2: 23–27, 11 quests) |
| `howmany.zone.quest_count` | 10-view | 2 | Duskwood 76; zone 44 36 |
| `when.chain_after` | 10-view | 2 | after 93 (2 nodes/1 edge); after 240 (1 node/0 edges, chain_no_successors) |
| `when.chain_leads` | 10-view | 2 | leads to 240 (3 nodes/2 edges); leads to 5 (1 node, chain_no_prerequisites) |
| `locate.rare.zone` | 11-rare | 3 | Duskwood 6, zone 44 8, Westfall 9; ids ordered; listed=drawn, 0 no-spawn |

### 7.2 Appendix A — `ask-eval-09-facts.csv` (30 rows, core header)

```
query,intent,entity_kind,entity_id,field,expected_status,expected_value,expected_missing,expected_empty_text,expected_event,expected_candidate_ids,expected_session_entity,setup,reset,chain,expected_reason,search_term,notes
What is the item level of item 19019?,item.fact,item,19019,item_level,answered,80,,,,,,,,,,,identify.item.attribute: new entity (Thunderfury); ilvl from client:ItemSparse.ItemLevel.
What is the quality of item 14047?,item.fact,item,14047,quality_id,answered,1,,,,,,,,,,,identify.item.attribute: quality enum from client:ItemSparse.OverallQualityID (1=common).
What is the inventory type of item 14047?,item.fact,item,14047,inventory_type,answered,0,,,,,,,,,,,"identify.item.attribute: inventory_type 0 = non-equip trade good; enum shown as ID, not guessed label."
What is the description of item 14047?,item.fact,item,14047,description,partial,,,description,,,,,,,,,"identify.item.description: empty string in export -> partial + empty_text (present-empty), NOT missing."
What is the description of item 17?,item.fact,item,17,description,partial,,description,,,,,,,,,,"identify.item.description: null in export -> partial + missing (absent), distinct from empty."
What does spell 1020 do?,spell.fact,spell,1020,description,answered,"Protects the paladin from all damage and spells for $d, but reduces all damage you deal by $s3%.  Applies Forbearance for $25771d. Cannot be cast while Forbearance is active.",,,,,,,,,,,identify.spell.effect: Divine Shield Rank 2 raw template text; placeholders stay raw.
What does spell 21992 do?,spell.fact,spell,21992,description,answered,"Blasts your enemy with lightning, dealing $s2 Nature damage and then jumping to additional nearby enemies.  Each jump reduces that victim's Nature resistance by $s1. Affects $x1 targets. Your primary target is also consumed by a cyclone, slowing its attack speed by $27648s1% for $d.",,,,,,,,,,,identify.spell.effect: Thunderfury template text; unwired tokens stay explicit.
Tell me about spell 116.,spell.fact,spell,116,name,answered,Frostbolt,,,,,,,,,,,identify.spell.effect: phrasing variant ('Tell me about spell N').
Tell me about quest 93.,quest.fact,quest,93,title,answered,Dusky Crab Cakes,,,,,,,,,,,identify.quest.summary: new entity (Dusky Crab Cakes); world:questie title.
Tell me about quest 5.,quest.fact,quest,5,zone_name,answered,Duskwood,,,,,,,,,,,identify.quest.summary: ID-anchored phrasing; zone from client:AreaTable.
Tell me about NPC 66.,npc.fact,npc,66,zone_name,answered,Elwynn Forest,,,,,,,,,,,identify.npc.summary: vendor NPC summary; zone_name from client:AreaTable.
Tell me about NPC 272.,npc.fact,npc,272,level,answered,30,,,,,,,,,,,"identify.npc.summary: quest-giver NPC; level is text in world:questie, returned as string."
Tell me about object 33.,object.fact,object,33,zone_name,answered,Westfall,,,,,,,,,,,identify.object.summary: object zone; linked quest data present in fields.
Tell me about object 32.,object.fact,object,32,name,answered,Sunken Chest,,,,,,,,,,,identify.object.summary: object name resolution.
who gives quest 93?,quest.fact,quest,93,title,answered,Dusky Crab Cakes,,,,,,,,,,,source.quest.giver: status/intent/entity assert; giver (Chef Grual #272) is in fields.givers (nested; no runner column).
who gives quest 5?,quest.fact,quest,5,title,answered,Jitters' Growling Gut,,,,,,,,,,,source.quest.giver: giver Jitters #288 in fields.givers (nested).
What is the required level of item 19019?,item.fact,item,19019,required_level,answered,60,,,,,,,,,,,requirement.item.required_level: client:ItemSparse.RequiredLevel.
What is the required level of item 14047?,item.fact,item,14047,required_level,answered,0,,,,,,,,,,,"requirement.item.required_level: 0 rendered as 0, not blank."
What is the required level of item 17?,item.fact,item,17,required_level,partial,,required_level,,,,,,,,,,requirement.item.required_level: partial record -> missing required_level (null in export).
What is the level of quest 93?,quest.fact,quest,93,level,answered,20,,,,,,,,,,,requirement.quest.level: world:questie level.
What is the level of quest 66?,quest.fact,quest,66,level,answered,28,,,,,,,,,,,requirement.quest.level: The Legend of Stalvan level 28 (distinct from required level in client).
what level is the Deadmines?,dungeon.level,dungeon,36,min_level,answered,17,,,,,,,,,,,requirement.dungeon.level_range: GroupFinderActivity MinLevel; 'what level is' phrasing.
what level should I be for Shadowfang Keep?,dungeon.level,dungeon,33,max_level_suggestion,answered,30,,,,,,,,,,,requirement.dungeon.level_range: max level suggestion; second dungeon.
what level should I be for Gnomeregan?,dungeon.level,dungeon,90,,partial,,min_level;max_level_suggestion;max_players,,,,,,,,,,"requirement.dungeon.level_range: partial — GroupFinderActivity rows exist (29-38 Normal, 40-49 10-Player) but top-level fields null; honest partial."
Best plate chest for level 45.,rank.items,item,19822;19825;15413;12895;12106,item_level,answered,65,,,,,,,,,,,howmany.rank.items: same filter family as eval-04 'level 40' with cap 45; ties keep ID order (cap 5).
Best plate chest for level 50.,rank.items,item,19822;19825;15413;12895;12106,item_level,answered,65,,,,,,,,,,,"howmany.rank.items: level 50 variant; same top 5, total_matching grows 44 -> 56."
Compare item 44 and item 121.,compare.items,item,44;121,item_level,answered,1,,,,,,,,,,,compare.items: new pair; all shared fields present.
Compare item 14047 and item 2320.,compare.items,item,14047;2320,item_level,answered,50,,,,,,,,,,,compare.items: new pair; shared fields include inventory_type 0.
Compare spell 116 and spell 143.,compare.spells,spell,116;143,subtext,answered,Rank 1,,,,,,,,,,,compare.spells: name/rank pair by ID (Frostbolt Rank 1 vs Fireball Rank 1).
Compare spell 56 and spell 720.,compare.spells,spell,56;720,name,answered,Stun,,,,,,,,,,,"compare.spells: empty subtext/description on side A is empty_text, not missing; asserted via status/entity/value=name."
```

### 7.3 Appendix B — `ask-eval-10-view.csv` (22 rows, view + area header, no rare columns)

```
query,intent,entity_kind,entity_id,field,expected_status,expected_value,expected_missing,expected_empty_text,expected_event,expected_candidate_ids,expected_session_entity,setup,reset,chain,expected_reason,search_term,notes,expected_suggestion_ids,expected_area_zone_id,expected_area_count,expected_area_quest_ids,expected_area_level_min,expected_area_level_max,expected_area_suggestion_zone_ids,expected_area_gap_codes,expected_area_candidate_zone_ids,expected_view_kind,expected_view_mode,expected_view_zone_id,expected_view_uimap_id,expected_view_focus_kind,expected_view_focus_id,expected_view_pin_count,expected_view_path_id,expected_view_path_points,expected_view_node_count,expected_view_edge_count,expected_view_gap_codes,expected_view_truncated
where is Tharynn Bouden?,map_locate,npc,66,,answered,,,,,,,,,,,,locate.npc.position: vendor NPC pin (world:questie approx coords); UiMap 1429.,,,,,,,,,,map,locate,12,1429,npc,66,1,,,,,,0
where is Chef Grual?,map_locate,npc,272,,answered,,,,,,,,,,,,locate.npc.position: quest-giver NPC pin; UiMap 1431.,,,,,,,,,,map,locate,10,1431,npc,272,1,,,,,,0
where is the giver of quest 93?,map_locate,quest,93,,answered,,,,,,,,,,,,locate.quest.giver: giver-only scope pin (Chef Grual #272) on Duskwood map.,,,,,,,,,,map,locate,10,1431,quest,93,1,,,,,,0
where is the giver of quest 5?,map_locate,quest,5,,answered,,,,,,,,,,,,locate.quest.giver: giver-only scope pin (Jitters #288) on Duskwood map.,,,,,,,,,,map,locate,10,1431,quest,5,1,,,,,,0
where is Duskwood?,map_locate,zone,10,,answered,,,,,,,,,,,,locate.zone.place: zone focus resolves to its map + a service pin; copy names the zone.,,,,,,,,,,map,locate,10,1431,zone,10,1,,,,,,0
where is Redridge Mountains?,map_locate,zone,44,,answered,,,,,,,,,,,,locate.zone.place: zone focus resolves to UiMap 1433.,,,,,,,,,,map,locate,44,1433,zone,44,1,,,,,,0
what comes before quest 93,chain,quest,93,,answered,,,,,,,,,,,,requirement.quest.prereq_before: oriented edge 5 -> 93 (next_in_chain); immediate predecessor only.,,,,,,,,,,chain,,,,quest,93,,,,2,1,static_relation_layer_only,0
what comes before quest 240,chain,quest,240,,answered,,,,,,,,,,,,requirement.quest.prereq_before: oriented edge 93 -> 240; immediate predecessor only.,,,,,,,,,,chain,,,,quest,240,,,,2,1,static_relation_layer_only,0
how much is the flight from Stormwind to Ironforge?,route_flight,,,,answered,,,,,,,,,,,,cost.travel: cost=50 (copper) is in view.rows[0].cost / legs[0].cost; runner has no cost column — add expected_view_leg_cost in the ask lane if asserting the number.,,,,,,,,,,route,flight,,1415,,,,13,62,,,flight_time_unavailable;cost_is_currency,0
how much is the flight from Stormwind to Darkshire?,route_flight,,,,answered,,,,,,,,,,,,"cost.travel: path 23, cost=330 copper in view rows; flight_time_unavailable gap is honest (no timetable in client).",,,,,,,,,,route,flight,,1415,,,,23,20,,,flight_time_unavailable;cost_is_currency,0
flight path from Stormwind to Ironforge,route_flight,,,,answered,,,,,,,,,,,,"where.travel.route: phrasing variant of eval-06 'how do I get...' (path 13, 62 projected points).",,,,,,,,,,route,flight,,1415,,,,13,62,,,flight_time_unavailable;cost_is_currency,0
how do I get from Stormwind to Ironforge?,route_flight,,,,answered,,,,,,,,,,,,where.travel.route: question-mark variant; same path 13.,,,,,,,,,,route,flight,,1415,,,,13,62,,,flight_time_unavailable;cost_is_currency,0
What quests are in Duskwood?,area,,,,answered,,,,,,,,,,,,"where.zone.quests: new zone (Duskwood 76 quests, cap 50 -> truncated=1; count still 76 of 76 matching); gaps listed, not hidden.",,10,76,5;93;163;240;226;245;164;56;148;149;154;156;157;158;159;90;95;101;165;174;175;177;230;262;265;266;268;337;453;57;133;66;67;68;69;70;72;74;75;78;79;80;97;173;323;221;269;270;321;322,,,,objective_text_missing;giver_not_recorded;side_not_recorded,,area,,10,,,,,,,,,objective_text_missing;giver_not_recorded;side_not_recorded,1
What quests are in zone 10?,area,,,,answered,,,,,,,,,,,,"where.zone.quests: zone-ID phrasing; same 76 quests, cap 50 -> truncated=1.",,10,76,5;93;163;240;226;245;164;56;148;149;154;156;157;158;159;90;95;101;165;174;175;177;230;262;265;266;268;337;453;57;133;66;67;68;69;70;72;74;75;78;79;80;97;173;323;221;269;270;321;322,,,,objective_text_missing;giver_not_recorded;side_not_recorded,,area,,10,,,,,,,,,objective_text_missing;giver_not_recorded;side_not_recorded,1
how many quests are in Duskwood?,area,,,,answered,,,,,,,,,,,,howmany.zone.quest_count: count phrasing returns the same area view; total_matching 76 with 50-row cap (truncated=1).,,10,76,5;93;163;240;226;245;164;56;148;149;154;156;157;158;159;90;95;101;165;174;175;177;230;262;265;266;268;337;453;57;133;66;67;68;69;70;72;74;75;78;79;80;97;173;323;221;269;270;321;322,,,,objective_text_missing;giver_not_recorded;side_not_recorded,,area,,10,,,,,,,,,objective_text_missing;giver_not_recorded;side_not_recorded,1
how many quests in zone 44?,area,,,,answered,,,,,,,,,,,,howmany.zone.quest_count: count phrasing by zone id; 36.,,44,36,120;121;143;144;116;129;130;131;3741;125;244;246;92;118;119;122;145;146;89;124;150;20;94;127;248;91;115;178;34;19;126;128;219;169;180;249,,,,giver_not_recorded;side_not_recorded,,area,,44,,,,,,,,,giver_not_recorded;side_not_recorded,0
What can I do at level 30 in Duskwood?,area,,,,answered,,,,,,,,,,,,where.zone.activities_by_level: ±2 band 28-32; 33 quests.,,10,33,66;67;68;69;70;72;74;75;78;79;80;97;173;323;221;269;270;321;322;324;325;526;58;134;160;181;251;252;253;401;222;223;55,28,32,,giver_not_recorded;side_not_recorded,,area,,10,,,,,,,,,giver_not_recorded;side_not_recorded,0
What can I do at level 25 in Redridge Mountains?,area,,,,answered,,,,,,,,,,,,where.zone.activities_by_level: ±2 band 23-27; 11 quests.,,44,11,91;115;178;34;19;126;128;219;169;180;249,23,27,,giver_not_recorded;side_not_recorded,,area,,44,,,,,,,,,giver_not_recorded;side_not_recorded,0
what's after quest 93,chain,quest,93,,answered,,,,,,,,,,,,when.chain_after: immediate successor 240 (solid next_in_chain).,,,,,,,,,,chain,,,,quest,93,,,,2,1,static_relation_layer_only,0
what's after quest 240,chain,quest,240,,answered,,,,,,,,,,,,"when.chain_after: honest zero — 1-node view with chain_no_successors gap, not an error.",,,,,,,,,,chain,,,,quest,240,,,,1,0,chain_no_successors;static_relation_layer_only,0
what chain leads to quest 240,chain,quest,240,,answered,,,,,,,,,,,,when.chain_leads: 3-node chain 5 -> 93 -> 240 (12 solid links analog of eval-06 Stalvan row).,,,,,,,,,,chain,,,,quest,240,,,,3,2,static_relation_layer_only,0
what chain leads to quest 5,chain,quest,5,,answered,,,,,,,,,,,,"when.chain_leads: honest zero — 1-node view with chain_no_prerequisites gap (root quest, reported not guessed).",,,,,,,,,,chain,,,,quest,5,,,,1,0,chain_no_prerequisites;static_relation_layer_only,0
```

### 7.4 Appendix C — `ask-eval-11-rare.csv` (3 rows, rare + view header)

```
query,intent,entity_kind,entity_id,field,expected_status,expected_value,expected_missing,expected_empty_text,expected_event,expected_candidate_ids,expected_session_entity,setup,reset,chain,expected_reason,search_term,notes,expected_suggestion_ids,expected_area_zone_id,expected_area_count,expected_area_quest_ids,expected_area_level_min,expected_area_level_max,expected_area_suggestion_zone_ids,expected_area_gap_codes,expected_area_candidate_zone_ids,expected_view_kind,expected_view_mode,expected_view_zone_id,expected_view_uimap_id,expected_view_focus_kind,expected_view_focus_id,expected_view_pin_count,expected_view_path_id,expected_view_path_points,expected_view_node_count,expected_view_edge_count,expected_view_gap_codes,expected_view_truncated,expected_rare_ids,expected_rare_listed,expected_rare_drawn,expected_rare_no_spawn
rare mobs in Duskwood,npc.rare,,,,answered,,,,,,,,,,,,"locate.rare.zone: new zone (6 listed/drawn, 0 no-spawn); annotation layer community:foreverdb.",,,,,,,,,,rare,,10,,,,,,,,,,0,503;507;521;534;574;771,6,6,0
rare mobs in zone 44,npc.rare,,,,answered,,,,,,,,,,,,"locate.rare.zone: zone-ID phrasing (8 listed/drawn, 0 no-spawn).",,,,,,,,,,rare,,44,,,,,,,,,,0,584;616;947;14269;14270;14271;14272;14273,8,8,0
rare mobs in Westfall,npc.rare,,,,answered,,,,,,,,,,,,"locate.rare.zone: Westfall zone 40 (9 listed/drawn, 0 no-spawn).",,,,,,,,,,rare,,40,,,,,,,,,,0,462;506;519;520;572;573;596;599;1424,9,9,0
```

**Adoption notes for the ask lane:**
- `ask-eval-09-facts.csv` uses only the core 18 columns; safe to merge with any facts-family file.
- `10-view` and `11-rare` are separate because `run_ask_eval.py` turns on area/view/rare checks
  from header presence, and `check_rare` runs on every row in a file that has `expected_rare_ids`
  (a combined file would fail on area/chain rows). Keep the family split.
- Runner gaps the rows expose: `cost.travel` has no cost column (notes say "add
  `expected_view_leg_cost`"), and `source.quest.giver` has no nested-giver column (title asserted;
  givers are in `fields.givers`). Neither is a blocker; both are optional runner extensions.
- Duskwood area rows carry 50 ids + `truncated=1`; do not "simplify" by dropping the ids — the
  runner asserts ordered equality.

---

## 8. Out of scope (what this brief explicitly does not do)

- **No code changes, no cards, no push.** This is a dated research document; the proposed cards in
  §5.2 exist only as proposals.
- **No LLM/freeform answer proposals.** Every suggested answer path is a typed payload + template;
  no generated prose, no "AI answer" tier.
- **No corpus copying or bulk collection.** Public browsing only; no scraping, no storing ForeverDB
  or Wowhead text; only short labels/headings and phrasing patterns are referenced.
- **No new data imports.** All closability claims are about data already served or already in the
  pinned export/world/oracle DBs (measured); wait-for-data rows are labelled C1.
- **No changes to existing eval expectations** and no loosening of any existing row; proposals are
  add-only. No change to the search ranking or FTS sidecar.
- **No editorial/guide/BiS/sim/auction/armory/guide content**, no "best spell" metric, no
  buffs/nerfs classification, no PTR or build-vs-build changelog beyond a `/diff` pointer.
- **No fix to the confident-non-answer class in this brief** — it is documented (§6.1) with a
  proposed guard card, not implemented.

---

## 9. Open decisions (owner / ask-lane must rule)

1. **Which card first?** Recommendation: `identify.spell.named_rank` (smallest, pure parser, no
   data risk, unblocks three other gaps). Alternative: `source.item.drop` (highest player-value,
   S not XS).
2. **Candidate-wall policy for multi-rank names.** "what is the mana cost of Frostbolt?" returns
   59 candidates today (§6.3). Should name+rank disambiguation be a hard requirement for multi-rank
   spell questions (pick rank by level/subtext) or is a capped top-3 candidate list acceptable?
   Affects card 1 and `requirement.spell.learn_level`.
3. **Vendor/price bundling.** Should `who sells X` and `how much does X cost` be one intent/payload
   (recommended — same `sold_by` endpoint) or two cards? Same question for
   set members + set piece count, and spell trainer + training cost.
4. **Reputation conflict rule.** The 1,850 shared-quest conflicts between Questie and Polestar
   (FEATURES §5A) need an owner rule before a reputation overview can answer beyond clarify. What
   is the ruling (surface conflicts vs pick a layer)?
5. **Diff pointer answer shape.** For "what changed between Classic Era and Forever?", is a
   pointer-only answer ("see /diff") acceptable as a first slice, or must it include computed
   counts (new/changed/removed) from the diff envelope? (Data is live; the choice is product copy.)
6. **Zone-level label.** `where.zone.level_range` is derived (D4=B in
   ZONE-LEVEL-DERIVATION-BRIEF). Confirm the on-page label/method wording and whether the range
   should also be added to `/api/v1/zones/{id}` fields.
7. **Buy vs sell vs observed price.** `ItemSparse` holds BuyPrice/SellPrice (19019: 1,276,777 /
   255,355; 2320: 10 / 2) while vendor `sold_by` holds observed `client_buy_price` (2320: 10). Which
   is canonical for "how much does X cost" when both exist, and should sell price be exposed at all?
8. **Confident-non-answer guard.** Accept the behavior change "unsupported field/cue → clarify or
   miss with reason" (§6.1), with eval rows asserting the absence of a wrong answer? This changes
   current outputs for 9 observed queries and must be ruled, not slipped in.
9. **`howmany.rank.spells` remains declined** (no metric in data). Confirm it stays a named
   clarification (`rank_spells_not_supported`) and is not queued as a data-import request.

---

## 10. Smallest first slice (one card, proof-sized)

**Card: "ask: spell name+rank resolution"** (archetype `identify.spell.named_rank`; score 9;
XS–S, ≤1 day; no data import).

- **Deliverable:** one resolver used by `spell.fact` / `compare.spells` that normalizes
  `<name> rank N`, `<name> (Rank N)`, `rank N <name>` into `(name, subtext)` and resolves the
  SpellID (Frostbolt rank 2 → 205; Divine Shield rank 2 → 1020); name-only behavior unchanged
  (ambiguous preserved).
- **Eval rows (first 8):** (1) What does Frostbolt rank 2 do? → spell 205 description; (2) What is
  the name of Frostbolt rank 3? → spell 837; (3) What does Divine Shield rank 2 do? → spell 1020;
  (4) What does Frostbolt rank 99 do? → not_found `spell_not_found`; (5) rank on a spell with no
  subtext → honest partial/not_found per rule; (6) Compare Frostbolt rank 1 and rank 2. →
  `compare.spells` 116;205; (7) Who teaches Divine Shield rank 2? → must not gain a
  confident wrong answer: it either stays an honest miss until card 3 or answers with trainer data;
  it must not return the spell description as if it answered the teach question; (8) `What does
  Frostbolt do?` → unchanged ambiguous (name-only).
- **Verification:** all 8 rows pass in `run_ask_eval.py` on the next deployed sha; the 55 proposed
  rows and existing eval files (`02`–`08`) still pass; the 67-query probe set shows no new
  confidence-wrong answers.
- **Why this proof:** it is the cheapest card that converts a top-scored gap (rank questions appear
  in ForeverDB's own `/ask` sample and QA-41), and it is a dependency of three other gaps
  (`compare.spell_ranks`, `source.spell.trainer` rank phrasing, `cost.training_cost`).

---

*End of brief. Probes were run live on 5d38b4c; if the deployed sha moves before cards are cut,
re-run §3 and §7 before trusting the baseline.*
