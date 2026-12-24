# QA-GAP-SWEEP-01 — cross-surface coverage matrix + player-question parity pass

Date: 2026-12-23 (round: GAP SWEEP 01 — new round shape: absence sweep, not a re-attack)
Target: https://notthott.weedlun.me · Probe commit: `dbb720f` (branch `gap-probe-8b0a8a65`)

## 1. Deploy gate (first, verbatim)

```
deployed_sha   c6992a832312b64a7146249e88f0fe218ba80a8044b0c61ab59612b5667318ab
target_sha     c6992a832312b64a7146249e88f0fe218ba80a8044b0c61ab59612b5667318ab
manifest_code  c6992a832312b64a7146249e88f0fe218ba80a8044b0c61ab59612b5667318ab
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

MATCH — sweep proceeds against deployed = target = `c6992a8`. Live footer confirmed the same
build key `8974db19…`, code `c6992a8`, export `2026-12-22T01:34:11Z`, hotfix state applied.

## 2. Coverage matrix (kind × surface)

Probe run live by this sweep: `live_gap_probe.py --base-url https://notthott.weedlun.me --sample 3`
→ exit 1, 9 MISSING. Identical to the parent card's baseline (t_8b0a8a65, run against :8317) and to
the operator's independent :8123 run — the deployed build did not change any cell. Raw JSON:
`gap-probe-live.json` (workspace copy).

| kind | nav | search API | search tab | browse | record page | record API | icon | map/pin | model/3D | tooltip |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| item | OK | OK | OK | OK | OK | OK | OK | N-A | **MISSING** | OK |
| spell | OK | OK | OK | OK | OK | OK | N-A | N-A | N-A | OK |
| quest | OK | OK | OK | OK | OK | OK | N-A | N-A | N-A | N-A |
| npc | OK | OK | OK | OK | OK | OK | N-A | OK | **MISSING** | N-A |
| object | OK | OK | OK | OK | OK | OK | N-A | OK | N-A | N-A |
| zone | OK | **MISSING** | **MISSING** | OK | OK | **MISSING** | N-A | OK | N-A | N-A |
| dungeon | OK | OK | OK | OK | OK | OK | N-A | N-A | N-A | N-A |
| item_set | OK | OK | OK | OK | OK | OK | N-A | N-A | N-A | N-A |
| faction | OK | **MISSING** | **MISSING** | OK | OK | OK | N-A | N-A | N-A | N-A |
| reputation | OK | **MISSING** | **MISSING** | OK | OK | OK | N-A | N-A | N-A | N-A |

`spell.m-icon` is N-A (sampled spells carry no `icon_id`) — not counted as OK or gap, per probe
semantics and the operator note.

### Hand spot-checks (8 of the probe's OK cells, independent of probe logic)

| # | Cell | Hand evidence (live, 2026-12-23) |
| --- | --- | --- |
| 1 | item.search_api | `GET /api/v1/search?q=elwynn` → JSON rows `kind=item` (Elwynn Treasure Map #203750, …); 16 rows, 0 zone — the original owner observation reproduced |
| 2 | spell.record | `GET /spells/21992` → 200 |
| 3 | quest.rec-api | `GET /api/v1/quests/5` → 200 |
| 4 | npc.map-pin | `GET /npcs/1` → 200, 11 pin/mini-map markup hits |
| 5 | zone.record + map | `GET /zones/44` → 200, Redridge Mountains, 38 pin markup hits, **36 quest links + 60 NPC links** — the page itself answers "what is in this zone" |
| 6 | zone.record_api (probe MISSING) | `GET /api/v1/zones/44` → 404, confirmed by hand |
| 7 | item_set browse + search | `GET /item-sets` → 200; `search?q=stormrage` → 5 `kind=item_set` rows |
| 8 | faction.rec-api | `GET /api/v1/factions/21` → 200 JSON with `build.version 1.60.1.71542` pin |

Nav reachability: home header links all 11 surfaces (/ask, /corrections, /dungeons, /items,
/item-sets, /npcs, /objects, /quests, /reputation, /spells, /zones) — every kind is nav-reachable.

Cells the probe is silent on, extended by hand: search-page tabs confirmed present for
item/spell only on a multi-kind query (`/search?q=fireball` → `data-kind="item"` ×10,
`data-kind="spell"` ×10; `?q=stormwind` → item/npc/object/quest/spell/dungeon rows render but the
faction/reputation hub and zones never appear as rows).

## 3. Player-question parity pass (through the omnibar, as a user types)

Method: real keyboard input into the header omnibar ("Search, or ask…"), suggestions read live,
then Enter; destination and ≤2-interaction outcome recorded.

| Question (FEATURES.md "query" rows) | Answered in ≤2 interactions? | Path taken / dead-end |
| --- | --- | --- |
| "what is zone 44 and what is in it" | **NO via search** (YES via nav) | Typing `elwynn` → 8 suggestions: item ×3, spell ×3, object ×2 — **no zone row**. Enter → `/search?q=elwynn`, tabs item/spell/object only. User must abandon search, click nav "Zones" → `/zones` (50 links + filter) → zone page. Zone page itself is excellent (map, layered pins, 36 quests, 60 NPCs) — the record is not the problem; **discovery is**. |
| "where does X drop" (`Arcanite Rod`) | **NO** | Question routes to Ask (good UX): `/ask?q=where does Arcanite Rod drop` → "No item or spell matched … Reported, not guessed." Honest, but a dead end; no drop-source surface to fall through to. Data-layer carded (see F5). |
| "which quests start in Y" (Elwynn Forest) | **NO** | `/ask?q=which quests start in Elwynn Forest` → "**No such zone** — No area in the pinned export matches 'which'". The area parser matched the first word; the rest of the sentence is dropped. Workaround exists but is not discoverable from this question: `/quests?zone=` filters (API-addressable, QA-27). The `area` ask intent is scoped in FEATURES §5B, not built. |
| "what does this NPC sell" | **NO — by design today** | `/npcs/1` carries zero sell/vendor/stock content. Vendors are `wait-for-data` in FEATURES §5A (EG Link vendors pending) — the site does not claim this, so not a RED; cited, not re-filed. |
| "who is this rare" | **NO** | `rare mobs in Elwynn` typed in omnibar → no Ask suggestion at all, Enter → raw `/search?q=rare mobs in Elwynn` full-text noise. Zone maps have quest-giver/ender/taxi/entrance/innkeeper layers — **no rare layer, no rare designation anywhere**. ForeverDB's parity list includes rare layers on zone maps (FEATURES §4 "Interactive maps + pins" row describes *their* feature). |

Detector baseline diff (part of this round's gate): `impeccable detect` on `/search?q=elwynn` and
`/zones/44`, 1440×900 and 390×844 → **0 findings on all four**. Standing baseline (2026-12-22,
`b93354e`: /ask straggler advisory, /spells/87 advisory, 390 footer padding) — no new detector
findings on the swept surfaces.

## 4. Findings

### GAP-RED

**GAP-RED-1 — Zones are absent from search on every surface while zone pages are claimed live.**
- Repro: `GET /api/v1/search?q=elwynn` → 16 rows, 0 `kind=zone`; `/search?q=elwynn` → no zone tab/rows; omnibar `elwynn` → 0 zone suggestions. `/zones/44` itself is 200 with full content.
- Expected: a player typing a zone name reaches the zone page from search, like all 8 other searchable kinds.
- Owning surface: search (`server._search_rows` kind cap + search page tab markup) and the zone search feed.
- Carding note: FEATURES §4 zone row is carded `t_3d898332` but only for page *depth*; the row's verdict claims zone pages "**exists (live)**" — search-inclusion is not named in any carded scope the report could find. Filed fresh; if `t_3d898332`'s body already includes search wiring, fold this into it.

**GAP-RED-2 — Faction/reputation are absent from search while the hub and record pages are claimed live.**
- Repro: `GET /api/v1/search?q=stormwind` → 20 rows across 6 kinds, 0 faction/reputation; `/search?q=stormwind` → no faction tab. `/reputation` hub, `/factions/{id}` and `/api/v1/factions/{id}` are all 200 and nav-linked.
- Expected: searching a faction name (Stormwind, Stormrage-adjacent faction queries) reaches `/factions/{id}` or the hub in ≤2 interactions.
- Owning surface: search kind feed + search page tabs (same mechanism as GAP-RED-1; fix both in one pass).

### GAP-YELLOW

**GAP-YELLOW-1 — No record has a 3D model; viewer was scoped and never cut.**
- Repro: any `/items/{id}` or `/npcs/{id}` — no model markup (probe `item.media_model`, `npc.media_model` MISSING; no viewer in `server.py`).
- Expected vs competitor: Wowhead/ForeverDB show model viewers on item/NPC pages; FEATURES parity note lists this depth. The site does not claim models live, so YELLOW not RED. 3D brief exists (`docs/evidence/WOW-3D-SPIKE.md`, brief `t_413a6b35`) — needs a cut card, not a new finding of scope.

**GAP-YELLOW-2 — Ask engine cannot parse "which quests start in <zone>"; area intent unbuilt.**
- Repro: `/ask?q=which quests start in Elwynn Forest` → "No such zone — matches 'which'".
- Expected: the §5B `area` intent ("what is here at 20–30", "quests in <zone>"). Parser taking the first whitespace token as the zone candidate makes every multi-word question of this shape fail. Honesty is correct (no guess), but the question is a §5B phase-1 job. Owning surface: ask intent router / area intent (needs eval rows first, per repo rules).

**GAP-YELLOW-3 — No rare-creature layer or designation anywhere.**
- Repro: `rare mobs in Elwynn` → raw search noise; `/zones/44` pin layers have no rare layer; NPC records carry no rare flag.
- Expected vs competitor: ForeverDB zone maps list "flight/service/rare layers". Not claimed by the site; a parity-depth item for the maps/locate surface.

### Cited, not re-filed (carded in FEATURES §4/§5 or parent card)

- Zone per-id record API 404 vs OpenAPI path — already named in FEATURES §4 zone row ("OpenAPI wrongly documents … spec fix carded").
- Drop sources ("where does X drop") — §5A/§5B `wait-for-data`: Polestar `item_source`, EG Link loot (`t_8c949926`).
- Vendors/trainers ("what does this NPC sell") — §5A `wait-for-data`, EG Link vendors pending.
- Zone page depth — carded `t_3d898332`; dungeon depth — `t_8ad85a71`; zone level ranges — `t_419e7b04`.

## 5. Why Round 31 passed

Round 31 (and 14/17/23/24/26/28/30/33 before it) tested **the contract of the last landed card**:
every check asserted that what a card promised works. Nothing in the round template asks *what the
product promises overall and whether each promise is reachable*. Zones were missing from all
search results and no record had a model while both facts were live — but no card had promised
zone search or models *in that round*, so zero checks looked. Absence was structurally invisible:
a PASS verdict meant "no defect in the tested contract", not "the product answers its players".
The probe's coverage matrix now exists (`dbb720f`) but is only evidence — it becomes a gate only
if every round runs it and diffs it.

**Standing checklist addition — every future QA round runs, in order:**

1. **Deploy gate** — `check-sha.sh <target-sha>`; header verbatim in the report; MISMATCH → block, file nothing.
2. **Gap probe + matrix diff** — run `toolkit/scripts/live_gap_probe.py --base-url <live> --sample 3`; diff kind×surface against the last sweep report (baseline: QA-GAP-SWEEP-01, 9 MISSING as listed above). A cell flipped OK→MISSING is a RED; a MISSING cell with no fix card on the board is a GAP-RED. Spot-check ≥6 of the probe's OK cells by hand.
3. **Unannounced player-question parity pass** — take one FEATURES.md "query" row on a surface the last card did NOT touch, type it through the omnibar as a user would, and record question → answered in ≤2 interactions → dead-end. Every dead-end is a finding (classed per §4 rules above).
4. **Detector baseline diff** — `impeccable detect` on one swept URL at 1440×900 and 390×844; diff against the standing baseline; new findings triaged in the report.

---

## Triage — QA-GAP-SWEEP-01 (appended 2026-12-23 by orchestrator, t_bdbfb12e; findings above are untouched)

| Finding | Adjudication | Card / closed-by |
| --- | --- | --- |
| GAP-RED-1 (zone.search_api + search_tab + omnibar) | Fix already in flight at triage time — closed-by, not duplicated | t_11d911d5 → land t_d1c727aa |
| GAP-RED-2 (faction + reputation.search_api + search_tab) | Fixable now — one fix card with the sweep's repro; same mechanism as GAP-RED-1 (`_world_candidates` + search-page tabs) | bender t_b45bc2dc |
| probe cell zone.record_api (report §2: 404, cited in §4 as spec-fixed) | Re-measured 2026-12-23 at deploy 1ca7637: **missing route, not a docs slip** — no `api/v1/zones` handler in `server.py`, `/api/v1/zones/44` and `/api/v1/zone/44` → 404 while HTML `/zones/44` → 200. The t_7e99cfee spec fix removed the wrong docs; the API is genuinely unbuilt. Re-filed as a fix | folded into bender t_b45bc2dc |
| GAP-YELLOW-1 (item/npc.media_model — no 3D anywhere) | Brief already cut; gate the build slices on it, do not re-decide scope (owner rulings 2026-12-23 recorded on the brief card: first set 1,000 item + 500 creature FDIDs, vendored three.js, `no-model-in-export` wording, 71542-pinned) | fry t_413a6b35 (done) + its slice chain |
| GAP-YELLOW-2 (ask area intent fails multi-word zone questions) | Fixable now — bounded parser fix; per repo rules the ask eval gains new rows, no expectations loosened | bender t_66e315de |
| GAP-YELLOW-3 (no rare-creature layer/designation) | Needs a brief — data source in the pinned export is unmeasured; owner decides ask-intent inclusion | fry t_9509bada |
| Cited-not-refiled (drop sources, vendors/trainers, zone/dungeon depth) | Stand as cited — carded in FEATURES §4/§5 and parent card; no new cards | unchanged |

Standing: **QA GAP SWEEP 02** cut as t_45fb4848 (dwight, priority 8, gated on the fix batch t_b45bc2dc + t_66e315de): probe first, diff matrix vs this report, every MISSING→OK flip must match a fix card. Sweep requirement made standing in PLAN.md §18 (dated amendment 2026-12-23). Report itself landed as PR #114 (merge 1ca7637); deployed by the orchestrator 2026-12-23, check-sha MATCH.
