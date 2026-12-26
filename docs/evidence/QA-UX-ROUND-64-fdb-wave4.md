```
QA ROUND 64 — Wave 4 client build-to-build changelog (/diff?mode=build) & quest steps/chain
deployed_sha   6869474a2ada1f4988fc3a00a5b5e0813a6d3cc0dc7fb661d9ed180e43a6ded5        (deploy.commit)
target_sha     6869474a2ada1f4988fc3a00a5b5e0813a6d3cc0dc7fb661d9ed180e43a6ded5        (card t_858fa697 / PR #301)
manifest_code  6869474a2ada1f4988fc3a00a5b5e0813a6d3cc0dc7fb661d9ed180e43a6ded5
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

# QA-UX-ROUND-64 — Wave 4 build diff & quest steps/chain adversarial QA on `6869474a` + §4 sign-offs

- **Round verdict: RED — 1 confirmed RED class (GitHub issue #302, OPEN)** on W4-B typed objective labels; 0 REDs on W4-A build-to-build diff or W4-B chain structure.
- **Confirmed RED issue:** https://github.com/ianweedlun/notthott/issues/302 — `W4-B quest steps: SQL null typed_objectives counts render as fabricated 0 (Collect 0 × / Kill 0 ×) and null targets as #0 on 445 live quests` (label `bug`, state OPEN verified by `gh issue view 302`).
- **Round date:** 2026-12-26 (UTC). Close gate timestamp `2026-12-26T14:10:25Z`.
- **Scope discipline:** production probed with GET/HEAD only (zero POST/PUT/DELETE/write probes against prod; audit log untouched by synthetic writes). `foreverdb.net` never scraped or probed. Owner PR #279 untouched. No `FEATURES.md` or PR edits made by QA. Skill `notthott-qa` (loaded from `.archive/notthott-qa/SKILL.md` plus current `notthott` skill router + `references/qa-deploy-gate.md` and `references/qa-harness-pitfalls.md`) and `impeccable` 4.13.20 followed.

## 1. Deploy-SHA gate (OPEN / MID-RUN / CLOSE)

Exact command: `/home/ian/notthott-serve/check-sha.sh 6869474a2ada1f4988fc3a00a5b5e0813a6d3cc0dc7fb661d9ed180e43a6ded5` plus `/home/ian/notthott-serve/deploy.commit`, `https://notthott.weedlun.me/api/v1/manifest` `code.sha`, and `http://127.0.0.1:8123/api/v1/manifest` `code.sha`.

| Gate point | `check-sha.sh` verdict / rc | `deploy.commit` | public manifest `code.sha` | local (`127.0.0.1:8123`) manifest `code.sha` |
|---|---|---|---|---|
| OPEN | `MATCH` / rc 0 | `6869474a…6ded5` (full 64-hex exact) | `6869474a…6ded5` | `6869474a…6ded5` |
| MID-RUN | `MATCH` / rc 0 | `6869474a…6ded5` | `6869474a…6ded5` | `6869474a…6ded5` |
| CLOSE (`2026-12-26T14:10:25Z`) | `MATCH` / rc 0 (`live_http 200 https://notthott.weedlun.me`) | `6869474a…6ded5` | `6869474a…6ded5` | `6869474a…6ded5` |

Data provenance from live manifest: `build.version` `1.60.1.71619`, `build.build_key` `2544a6cbf19971cf97258bcc87b3285c`, `source` `statement-model`, `export.statement_count` `713,466`, `export.exported_at` **not exposed** (key absent from `/api/v1/manifest` `export` object — recorded honestly), `hotfix.dbcache_sha256` `null` (`hotfix.status` `not_recorded`), `release.id` `v2026.12.3`, `release.policy` `live_vs_era`, `release.matches_served` `true` (under `release` key of manifest JSON — not top-level). Build-to-build diff compares build A `1.60.1.71542` (`build_key` `8974db196b2e67b4609f41ce1a88f552`) → build B `1.60.1.71619` (`2544a6cbf19971cf97258bcc87b3285c`).

---

## 2. Wave 4-A: `/diff?mode=build` build-to-build changelog — PASS (0 REDs)

Evidence: independent Python `sqlite3` opened both files with `file:…?mode=ro` (`uri=True`); live pages/JSON fetched from `http://127.0.0.1:8123` (and public production spot-checked on `/diff?mode=build` 200, `/api/v1/diff` 200, `/api/v1/manifest` 200). Raw results saved in card evidence `evidence/a_build_diff.json`.

### A.1 Three-way equality (Python SQL ↔ HTML summary table ↔ JSON `tables[]`) across ALL 9 tables (exceeds ≥5 requirement)

For every table I compared full row tuples over all non-ID columns (matching Go's numeric normalization where `int64` and integral `float64` compare equal) plus ID sets, for all 6 metrics (`rows_a`, `rows_b`, `net_delta`, `added`, `removed`, `modified`):

| Table | Columns (incl. ID) | Rows A → B | Net delta | Added | Removed | Modified | SQL ↔ JSON | SQL ↔ HTML |
|---|---:|---|---:|---:|---:|---:|---|---|
| AreaTable | 29 | 1,421 → 1,421 | 0 | 0 | 0 | 0 | exact | exact |
| ChrRaces | 62 | 58 → 58 | 0 | 0 | 0 | 0 | exact | exact |
| Item | 17 | 32,080 → 32,080 | 0 | 0 | 0 | 0 | exact | exact |
| ItemSet | 22 | 545 → 545 | 0 | 0 | 0 | 0 | exact | exact |
| ItemSparse | 104 | 25,300 → 25,305 | 5 | 5 | 0 | 4 | exact | exact |
| Map | 30 | 81 → 81 | 0 | 0 | 0 | 0 | exact | exact |
| Mount | 13 | 144 → 144 | 0 | 0 | 0 | 0 | exact | exact |
| Spell | 4 | 33,188 → 33,197 | 9 | 9 | 0 | 0 | exact | exact |
| SpellEffect | 37 | 44,526 → 44,570 | 44 | 44 | 0 | 82 | exact | exact |

- **9/9 tables × 6 numbers = 54/54 values equal across Python SQL, HTML `<td>` summary rows (9 rows parsed), and JSON `tables[]`.**
- Snapshot SHA-256 verified with hashlib over the full files vs JSON: `snapshot_a_sha256` = `102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42` (**match**), `snapshot_b_sha256` = `88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad` (**match**).
- Scoped coverage honesty: page renders verbatim **`9 core DB2 tables compared (of 1165 total client tables). Net row delta = Added IDs − Removed IDs; zero net row delta does not mean unchanged (shared rows can still change values).`** plus banner `client DB2 row changes between two Forever build exports, not Classic Era vs Forever` and detail text `Not human-written buff/nerf notes; unchanged values are omitted from modified rows.` No implication that all 1,165 tables were diffed. (`total_client_tables` = 1,165 comes from `SELECT count(*) FROM sqlite_master WHERE type='table'`.)
- Provenance line on page includes both snapshot filenames, 12-hex sha256 prefixes, and both full build keys (`8974db…` → `2544a6…`).

### A.2 Detail JSON / sample cross-check against raw SQLite by ID

Tables with non-zero diffs: `ItemSparse` (added 5, modified 4), `Spell` (added 9), `SpellEffect` (added 44, modified 82).

- `added_ids` sets match Python SQL `(set(ID_B) − set(ID_A))` **100%** on all 3 tables (5/5, 9/9, 44/44 — all under the `ids_cap` of 1,000); `removed_ids` sets all `[]` matching SQL; `added_total`/`removed_total`/`modified_total` match SQL exact totals.
- `modified_sample` entries: **29 rows verified** (4/4 on `ItemSparse`, 25/25 cap slice on `SpellEffect` — `modified_total` reported as full 82 with honest caption `Showing 25 of 82 modified rows (first 25 shown)`).
- **51 field changes verified, 0 mismatches**: `ItemSparse` 5 fields + `SpellEffect` 46 fields (each row caps at ≤4 changed fields in output; page `<th>` states `Changed fields (up to 4)`). Every listed `(field, from, to)` was re-checked by direct `SELECT "<field>" FROM "<table>" WHERE ID=?` against BOTH SQLite files: old string equals `from` and new string equals `to` after documented 60-rune truncation (`buildDiffTruncLen = 60` runes + `…` suffix; non-UTF8 BLOB → `blob changed`). Zero truncated strings exceeded 60 runes in the verified sample without exact match; direct SELECT matched **51/51 (`direct_select_ok` = 51, `direct_select_bad` = 0)**.
- HTML detail captions matched totals (`Showing 5 of 5 added` / `Showing 4 of 4 modified rows (first 25 shown)` on ItemSparse; `Showing 44 of 44 added` / `Showing 25 of 82 modified rows (first 25 shown)` on SpellEffect; `Showing 9 of 9 added` on Spell).

### A.3 Cold/warm caching + 10-way concurrency

- Cache was already warm from prior server traffic; repeated GETs to `/diff?mode=build&format=json`: wall times **3.26 ms** and **0.77 ms**; `compute_ms` field stayed **`1586`** on both (cached original compute timestamp, not recomputed); `tables[]` numbers byte-identical across warm requests. Server logs show warm `/diff?mode=build` serving in ~0.10–0.23 ms server-side vs ~1.59 s initial compute.
- 10 parallel GETs (ThreadPoolExecutor 10 workers): **10/10 HTTP 200**, all `tables[]` identical, wall min–max **1.05–1.82 ms**.
- `journalctl --user --no-pager --since "45 min ago" | grep -c -E 'panic|concurrent map write|fatal error'` → **0** (live server runs as PID 1925537 `notthott-go` under user `systemd`, not system unit `notthott-serve`).

### A.4 Negatives, boundary, XSS, default `/diff` regression

| Probe | Result |
|---|---|
| `/diff?mode=build&table=NotATable` | **400**, `text/plain`, 51 B (`table is not one of the compared build-diff tables`), 0 SQL/stack strings |
| `/diff?mode=build&table=Spell;DROP` (raw `;`) | **400**, 21 B (`invalid query string` from `url.ParseQuery` guard), 0 SQL/stack leak |
| `/diff?mode=build&table=<script>alert(1)</script>` (URL-encoded) | **400**, plain text 51 B; raw `<script>alert(1)</script>` **absent** from body |
| `table=Item&page=0`, `page=-1`, `page=abc` | all **400** (`page must be a positive whole number`), 37 B |
| `format=xml` on `/diff?mode=build` | **200** `text/html`, full HTML summary rendered (`21,277` B) — unknown format safely ignored |
| Default `/diff` (no `mode`) | **200**, renders Forever-vs-Era (`live_vs_era`), includes `<a href="/diff?mode=build">` link |
| `/api/v1/diff` on public prod and localhost | **200**, `policy: "live_vs_era"`; all **5/5** HTML Kind summary rows match API `kinds` 5-tuple exactly (item `[6668,5805,3390,15247,31110]`, npc `[189,0,0,1,190]`, object `[670,8,0,856,1534]`, quest `[1910,2,5,4800,6717]`, spell `[6820,4869,6838,19542,38069]`) |
| `/diff/item` | **200** unaffected |

**YELLOW-1 (niche boundary caption bug — not a RED):** `/diff?mode=build&table=SpellEffect&page=2` returns HTTP 200 with caption **`Showing 45–44 of 44 added`** above the honest note `No added IDs on this page.`; `page=999` gives the identical `45–44` caption, and `<nav>` pager is not rendered at all (`rel="prev"` also suppressed because `page (2) <= lastAddedPage (1)` is false). Same on `ItemSparse&page=2` → `Showing 6–5 of 5 added`, and affects any table with `1 ≤ added_total ≤ 49` (and `removed` slice computes similar inverted start/end internally, though `removed` total 0 hits the `Showing 0 of 0 removed` guard). Cause in `builddiff.go`: `buildDiffPageSlice` clamps `startIdx` to `total` then returns `startIdx+1` (so `start = total+1 > end = total`) and `buildDiffRangeCaption` only special-cases `total == 0`. **Pragmatism triage: YELLOW, not RED** — no UI link leads to `page=2` for these tables (`lastAddedPage` is 1 for all 9 current tables since max `added` is 44 < page size 50, so Next is never rendered), no infinite loop exists, and the item list correctly renders empty. Fix: clamp `page` to `max(1, lastAddedPage)` or return `start = total`/`0–0` for out-of-range slices and always offer a `Page 1` return link on out-of-range `page`.

---

## 3. Wave 4-B: Quest Steps & Quest chain — chain/parity structure PASS, typed-objective labels RED (#302)

Ground truth: read-only `SELECT` on PG `oracle_v2_2b1030a5` (`psql -X -At "dbname=oracle_v2_2b1030a5 user=notthott host=/var/run/postgresql"`), cross-checked against HTML `section[data-section="quest-steps"]` / `section[data-section="quest-chain"]` and `/api/v1/quests/{id}` `fields.steps` / `fields.chain`. Raw results saved in `evidence/b_quest_chain.json`. OpenAPI group cap confirmed from code and `openapi.json`: **`questChainGroupCap = 15`** (`maxItems: 15` on chain arrays).

### B.1 Sampled 8 quests from SQL (+ 6 supplementary + missing-fallback probe)

SQL discovery facts:
- `typed_objectives` statement layers: 5,438 non-empty statement rows (8,286 array entries total): 4,946 object-shaped rows (3,913 `world:polestar`, 1,033 `world:eglink`) and 492 pair-shaped rows (`[[5520,1],…]`, all `world:eglink` non-winning rows — winning synthesis selects `fields.typed_objectives` cleanly, e.g. quest 1038 serves Polestar dict list `[Collect 1 × [Velinde's Journal]]` — verified, NOT a dropped-objectives bug).
- Distinct served/dict `typed_objectives` `kind` values in SQL: `item` (5,486 entries), `kill` (1,096), `event` (336), `talk` (257), `object` (121), `unidentified` (38) — plus 952 entries on non-winning pair-shaped `world:eglink` rows with SQL-null `->>'kind'`.
- **SQL max per-quest `in_group_with` = 4** (202 `in_group_with` relation edges corpus-wide). **No quest in held data has `in_group_with` > 15**, so a literal `group_total > 15` overflow case is mathematically impossible on the current corpus (reported honestly, not faked). Other group maxima: `previous` (union of `pre_quest_single` + `prereq`) max **40** (quests 97286 n=40, 94972 n=19, 8960 n=18), `next` max **1**, `breadcrumbs` max **6**. Cap 15 overflow therefore verified on `previous` (Q97286) and code-level shared slice helper applies identical cap 15 to all four groups.

The 8 primary quests chosen via SQL:
1–3. Rich chain: **`5`** (previous 1, next 93→[Dusky Crab Cakes]? Q5 next links verified exact; raw SQL next=1, previous=1, breadcrumbs=1), **`7`** (`pre_quest_single` 783, `prereq` 783 deduped into previous=1, next 15, `kill` objective), **`97286`** (`previous` raw 40 / valid 40 → overflow cap test).
4–6. Non-empty `typed_objectives` covering item and non-item kinds: **`46`** (`item` count 8 target 780 Torn Murloc Fin), **`1022`** (`object` count 1 target 19027 → links `/objects/19027`, NOT `/items/`), **`1012`** (3 `kill` objectives targets 3940/3941/3942 → links `/npcs/3940`, `/npcs/3941`, `/npcs/3942`, none to `/items/`).
7–8. Zero `quest_relation` AND absent/empty `prereq`: **`1`** and **`9`** (SQL `quest_relation` row count 0 for both, no non-empty `prereq` statement).

Supplementary spot checks (6 + 1): `2859` (`in_group_with` = 4 group present and exact, plus item objective), `1086` & `1144` (RED null-count cases), `1036` (`unidentified` negative count from winning `world:eglink` layer), `1038`, `100360` (`world:eglink` kill with missing target NPC name → unlinked `Kill 3 × NPC #280673`), and **`4604`** for missing-candidate plain text fallback.

### B.2 Chain groups: HTML ↔ JSON ↔ SQL parity — 100% on all 14 sampled quests

- On **14/14** quests (8 primary + 6 supplementary), `chain_all_ok` (every group `previous`, `next`, `breadcrumbs`, `group`): HTML link ID list **exact ordered equality** with `fields.chain[g]` `id` list and with SQL candidates sorted ascending by ID (deduped across `pre_quest_single` and `prereq` into `previous`) filtered to existence in `kind='quest'` before cap of 15.
- **Zero misgrouped IDs**: every `next` link had SQL `next_in_chain` for that quest; `previous` matched union of `pre_quest_single` and `prereq` (`pr.Quest`); `breadcrumbs` matched `breadcrumb`; `group` matched `in_group_with`. Note relation kinds in raw data include `exclusive_to`, `breadcrumb_for`, `pre_quest_group`, `child_quest`, `parent_quest` — these are intentionally not mapped into the four groups and none leaked in (SQL-derived exact ID lists matched 100%).
- `*_total` semantics: `fields.chain[g + '_total']` equals **pre-cap existence-filtered valid count** (not raw candidate count including non-existent IDs) — matches OpenAPI `chain` description verbatim: *"existence-filtered against kind='quest' before ascending-ID cap of 15 per group; group arrays equal HTML link IDs in DOM order and *_total equals pre-cap valid count."* In all sampled groups raw SQL count and existence-filtered valid count were identical (missing IDs only on `4604`).
- Cap overflow verified on **Q97286 `previous`**: SQL valid total **40**, `previous_total` = **40**, API array length **15**, HTML `/quests/` link count **15** (identical IDs in DOM order: first 15 of 40 sorted ascending), caption **`Showing 15 of 40`** present.
- Missing-candidate fallback on **`/quests/4604`**: SQL `related_quest_id` **2955** is absent from `kind='quest'` statements; HTML renders plain text `<span class="text-xs text-base-content/60">Quest #2955</span>` with **NO** `href="/quests/2955"` — fallback format exact, never linked.
- Link sweep: all **29 unique `/quests/<id>` hrefs** emitted inside the 14 pages' `quest-chain` sections returned **HTTP 200 (29/29, 0 non-200)** — this superset includes **all 22 unique chain hrefs from the 8 primary pages (22/22 HTTP 200)**.

### B.3 Steps checks — givers/finishers/text/layers pass; typed-objective tuple parity FAILS on null fields (RED #302)

- **Givers / finishers**: on 14/14 quests `steps.givers` IDs == HTML `Pick up` `/npcs/<id>` link IDs == `fields.givers` IDs (and same for `finishers` / `Turn in` / `fields.finishers`). All **15 unique `/npcs/<id>` links** sampled from Pick up/Turn in sections returned **HTTP 200 (15/15)**. Unrecorded givers/finishers render honest `Given by: not recorded in held layers` / `Finished by: not recorded in held layers`.
- **Objective label parity (HTML ↔ API)**: on all 14 sampled quests (and native verifier on 5/65/7/46), HTML `<li data-objective-item>` `data-label` attribute **and** rendered visible text both equal `fields.steps.objectives[].label` **verbatim string equality** (HTML entity decoding accounted for, e.g. `'` vs `&#39;`).
- **SQL `(kind, count, target)` tuples vs JSON `objectives`**: **12/14 sampled quests exact (`tuples_match=True`)**; **2/14 FAIL** (`Q1086` and `Q1144`) where SQL `count: null` / `target: null` became JSON `count: 0` / `target: 0`. This is the confirmed RED below.
- `kind='item'` target names verified against SQL `item` `name` statements: Q46 `Collect 8 × [Torn Murloc Fin]` (`target_name` `Torn Murloc Fin` matches SQL item 780 name), plus supplementary Q2859 and Q1038 (`Velinde's Journal` item 5520) — **all exact**.
- Link type discipline on non-item kinds: Q1022 (`object`) links only `/objects/19027`; Q1012 (`kill`) links `/npcs/3940`, `/npcs/3941`, `/npcs/3942` — **zero `/items/` links for NPC/object objectives**; missing/unidentified targets render unlinked text (no bogus href).
- `world:polestar` layer label: when winning `typed_objectives` layer is `world:polestar` and objectives non-empty, page renders `Layer: world:polestar` (verified True on Q7, Q46, Q1022, Q1012, Q2859, etc.). On Q1036 the winning `typed_objectives` statement layer is `world:eglink` and page honestly prints `Layer: world:eglink` — correct per-statement layer attribution (better than hardcoding `world:polestar`).
- Non-chain quests **1** and **9** (and supplementary 1144, 100360): `quest-chain` section renders **`No chain or prerequisite links in held layers.`**, contains **0 `/quests/` links**, and JSON `fields.chain` has `previous`/`next`/`breadcrumbs`/`group` all `[]` and `previous_total`/`next_total`/`breadcrumbs_total`/`group_total` all `0`. Page and API agree.

### CONFIRMED RED-1 — GitHub issue #302 (filed, verified OPEN)

**Summary:** W4-B typed-objective bullets invent zero quantities and fake `#0` targets from SQL `null` and render raw `unidentified` client flags as player-facing quantities.

Source cause at exact deployed SHA `6869474a…` (`git show` / worktree verified in `head/internal/surfaces/apiv1/quest_steps_chain.go` lines 31–36 (`Count int64`, `Target int64`), 191–194 (decode with ignored error — fine for dict rows, null→0), 56–95 (`questStepsObjectiveParts`), and mirrored byte-for-byte label logic in `head/internal/surfaces/records/quest_chain_steps.go` lines 32–36, 93–133, 161–164):
1. JSON `null` unmarshaled into Go `int64` silently leaves `0` with no error. `count: null` (not recorded) thus becomes `0` and formats into `Collect 0 ×`, `Kill 0 ×`, `Use 0 ×`; `target: null` becomes `0` and formats into `target #0`.
2. `kind='event'` with null target and `kind='unidentified'` (winning layer `world:eglink`) fall through to `Event %d × target #%d` / `Objective %d × target #%d` with raw client values (including negative `-6001`).

**Measured live examples (verified BOTH on `127.0.0.1:8123` and public `https://notthott.weedlun.me`, HTTP 200):**

| Quest | Winning SQL `typed_objectives` (row matched verbatim to served `fields.typed_objectives`) | Rendered HTML `data-label` / visible label & API label |
|---|---|---|
| 1099 | `world:polestar` `[{"count": null, "kind": "item", "n": 1, "target": 5769}]` | `Collect 0 × [Goblin Race Ticket]` (API `count: 0`) |
| 1249 | `world:polestar` `[{"count": null, "kind": "kill", "n": 1, "target": 4962}]` | `Kill 0 × [Tapoke "Slim" Jahn]` (API `count: 0`) |
| 1144 | `world:polestar` `[{"count": null, "kind": "event", "n": 1, "target": null}]` | `Event 0 × target #0` (API `count: 0, target: 0`) |
| 1086 | `world:polestar` event `count:null,target:null` + object `count:null,target:19594` | `Event 0 × target #0` and `Use 0 × [Venture Co. Copter Pad]` |
| 1265 | `world:polestar` `[{"count": 1, "kind": "event", "target": null, ...}]` | `Event 1 × target #0` |
| 1036 | winning `world:eglink` `kind:"unidentified"` entries | `Objective 3000 × target #87` and `Objective -6001 × target #21` |

**Served class bound:** SQL union of distinct quests with any dict-shaped `typed_objectives` row having `count IS NULL`, `target IS NULL`, `kind='unidentified'`, or `count < 0` = **458 quests**. Fetching `/api/v1/quests/{id}` for all 458 on live localhost server (0 fetch errors) found **445 quests (97.0% of candidates)** whose served `fields.steps.objectives[].label` contains `0 ×`, ends with `target #0`, or starts with `Objective -` — all rendered identically in HTML `<li data-objective-item>` (HTML↔JSON label parity held, so bad labels ship to players). Narrower null-count/target-only subset sweep: 422 SQL candidate quests → **418 served affected**.

**Why RED (not YELLOW):** players opening ordinary game quests (e.g. `/quests/1249` is told `Kill 0 × [Tapoke "Slim" Jahn]`, `/quests/1099` `Collect 0 × [Goblin Race Ticket]`) get actively wrong gameplay instructions — a direct violation of `AGENTS.md` ("empty ≠ missing is a distinct state; No fake completeness, ever") and Notthott's signature rule never rendering `not recorded` as `0`. SQL null is also lost in JSON (`count: 0`), failing the card's `(kind, count, target)` SQL↔JSON tuple parity criterion.

Screenshots (captured on public production via headless Chrome and visually inspected):
- `RED_quest1099_collect0.png` — shows `Typed objectives [Goblin Race Ticket]` in the field table and `• Collect 0 × [Goblin Race Ticket]` under `2. Objectives` in Quest steps.
- `RED_quest1144_event0.png`
Both verified on disk in orchestrator scratch (`QA64-RED-quest1099-collect0.png`, `QA64-RED-quest1144-event0.png`) and declared in `kanban_complete` `artifacts` so they land as durable attachments on card `t_858fa697` (paths also recorded in `kanban_comment`).

### B.4 Pre-existing values, non-quest endpoints, OpenAPI

- Scalar pre-existing fields (`title`, `level`, `min_level`, `objective_text`, `description`) on sampled quests: where value exists in SQL, API `fields[k]` matched a SQL `statements.value_json` statement exactly and HTML `data-field="<k>"` `<td>` text matched after `$b`/`$B`→newline normalization (all checks True). On Q97286 (no SQL `objective_text` or `description` statements) `objective_text` `<tr>` renders `<span class="missing italic text-warning text-xs">not in export</span>` with `no statement` provenance and `description` `<tr>` is omitted — pre-existing honest missing convention unchanged.
- Non-quest APIs: `/api/v1/items/2589` (200) and `/api/v1/spells/10` (200) have **NO `steps` or `chain` keys** in `fields`. Page↔API scalar parity held (`/items/2589` 7/7 scalar fields checked match HTML `data-field` `<td>`, `/spells/10` 5/5 match; `verify_record_api_section_parity.sh` 9/9 PASS exit 0).
- `/api/v1/openapi.json`: **30 `paths`**. `components.schemas.QuestRecord` `fields` `properties` documents `steps` (`type: object`, required `givers, finishers, objective_text, objectives, layers`, description citing mirroring HTML Quest steps and giver/finisher order matching `fields.givers`/`fields.finishers`) and `chain` (description citing existence filter before ascending-ID cap of 15, group arrays equal HTML link IDs in DOM order, `*_total` pre-cap valid count, `maxItems: 15` on arrays). Contract tests `TestQuestStepsChainOpenAPIProperties` and `TestContractSurfaceIsExactlyTheImplementedPaths` PASS in detached worktree (below).

---

## 4. Cross-wave regression, native verify scripts, coverage/release pins, Method M, impeccable, Chromium

### C.1 Fresh detached worktree at exact `6869474a2ada1f4988fc3a00a5b5e0813a6d3cc0dc7fb661d9ed180e43a6ded5`

Created with `git -C /home/ian/projects/notthott worktree add --detach <ws>/head 6869474a…`; `git rev-parse HEAD` == exact target. Removed cleanly at end (`git status --porcelain` empty, `git worktree remove` rc 0, `git worktree prune` — `git worktree list` confirms removal). Note repo Go module root is `head/` inside the worktree; verify scripts and `toolkit/` live at worktree root.

- `cd head && go build ./...` → **rc 0** (3.08 s wall).
- `go test -count=1 ./...` → **rc 0**, **37 `ok` packages**, 5 packages `[no test files]`, **0 FAIL / 0 panic**.
- `go test -count=1 -v ./internal/surfaces/apiv1/...` → **rc 0**, **56 top-level `--- PASS`** (`ok github.com/ianweedlun/notthott/head/internal/surfaces/apiv1`), including OpenAPI contract tests `TestContractSurfaceIsExactlyTheImplementedPaths`, `TestContractItemAndSpellSchemasMatchResponses`, `TestContractRecordJSONEndpointsQuestsNpcsObjects`, `TestProvenanceLayerMatchesStatementAndOpenAPI`, `TestQuestStepsChainFieldsOnQuest`, `TestQuestStepsChainOpenAPIProperties`.
- `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v` → **9/9 tests OK** (rc 0, 0.144 s).

### C.2 Nine native verify scripts against live deployed server `http://127.0.0.1:8123`

Audited all 9 script sources first: zero `POST`/`PUT`/`DELETE`/`PATCH`/`method=`/`Request(` non-GET patterns (all use Python `urllib.request.urlopen` GETs plus read-only `mode=ro` sqlite in `verify_build_changelog.sh`). Ran each with BOTH positional arg `http://127.0.0.1:8123` and `BASE` env set to `http://127.0.0.1:8123` from the exact-SHA worktree (deployed-blob rule honored via worktree checkout of exact deployed SHA). Never ran legacy Python-wrapper scripts.

| Script | Exit code | PASS lines | FAIL lines |
|---|---:|---:|---:|
| `verify_build_changelog.sh` | **0** | 10 | 0 |
| `verify_quest_chain_steps.sh` | **0** | 25 | 0 |
| `verify_coverage_maps_truth.sh` | **0** | 7 | 0 |
| `verify_coverage_icons_truth.sh` | **0** | 3 | 0 |
| `verify_record_maps_and_fields.sh` | **0** | 11 | 0 |
| `verify_item_spell_source_maps.sh` | **0** | 7 | 0 |
| `verify_record_api_section_parity.sh` | **0** | 9 | 0 |
| `verify_caption_copy_298.sh` | **0** | 2 | 0 |
| `verify_ask_map_accuracy.sh` | **0** | 21 | 0 |
| **Total** | **9/9 exit 0** | **95** | **0** |

Note: `verify_build_changelog.sh` (10 PASS) and `verify_quest_chain_steps.sh` (25 PASS) both pass on the current sample fixtures — they never exercise null-count objectives or out-of-range `page=2`, which is how #302 slipped past CI/verify. Issue #302 explicitly calls for adding these to the verify script.

### C.3 `/coverage` map/icon cells and release pins

- DOM inspection of `<td data-cell="…" data-status="…">` on `/coverage`:
  - `item.media_map`, `spell.media_map`, `npc.media_map`, `object.media_map`, `quest.media_map`, `dungeon.media_map` — **all 6 expected `data-status="ok"`**.
  - `item.media_icon`, `spell.media_icon`, `item_set.media_icon` — **all 3 `data-status="ok"` simultaneously**.
  - `item_set.media_map`, `faction.media_map`, `reputation.media_map` — `data-status="n-a"` (`data-disposition="by_design"`).
- **Why raw string count of `media_map" data-status="ok"` is 7:** the extra legitimate `ok` cell is **`zone.media_map`** (`<td data-cell="zone.media_map" data-status="ok">`) — zones have live interactive map surfaces too. Total `media_map` cells with `data-status` = 10 (7 `ok` + 3 `n-a`); total elements with `data-status` on `/coverage` = 100. No defect.
- `/data-releases/v2026.12.3`: HTTP 200, `data-status="match"` count = **7/7**. `/api/v1/manifest` `release.matches_served` = **`true`** (verified both localhost and public).

### C.4 Method M density budget (public base `https://notthott.weedlun.me`)

Command from exact-SHA worktree: `python3 toolkit/scripts/density_budget.py --base https://notthott.weedlun.me --budget toolkit/density-budget.json --json` → **exit code 0**, top-level `ok: true`, `breaches: []` — **13/13 budgeted rows `status: "ok"`**, 0 breaches.

| Route (label where set) | Gate | Reading words | `max_reading` | Map label words | Status |
|---|---|---:|---:|---:|---|
| `/models/coverage` | hard | 324 | 1500 | 0 (max 0) | ok |
| `/zones/44` | hard | 475 | 800 | 16 (max 600) | ok |
| `/quests/5` | regression | 292 | 487 | 0 | ok |
| `/npcs/2671` | regression | 247 | 295 | 0 | ok |
| `/items/19019` | regression | 296 | 440 | 0 | ok |
| `/items/733` | regression | 240 | 397 | 0 | ok |
| `/ask?q=what+is+the+item+level+of+Worn+Shortsword%3F` (ask answer card) | regression | 139 | 158 | 0 | ok |
| `/ask?q=what+level+should+I+be+for+Uldaman%3F` (ask dungeon level card) | regression | 164 | 164 | 0 | ok (exact at cap) |
| `/` | guard | 199 | 235 | 0 | ok |
| `/vendors/66` | regression | 264 | 665 | 0 | ok |
| `/trainers/542` | regression | 219 | 219 | 0 | ok (exact at cap) |
| `/diff` | guard | 242 | 800 | 0 (max 0) | ok |
| `/data-releases` | guard | 165 | 800 | 0 (max 0) | ok |

Note: Method M counts SVG `<text>` into `map_label_words` separately from `reading` per `density_budget.py` docstring (`/zones/44` reading 475 + map labels 16). No W4-caused breach — W4-touched `/quests/5` and `/diff` both comfortably inside budget.

### C.5 Impeccable design gate (detector version `4.13.20`)

Binary: `/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable` (`--version` → `4.13.20`), run with `TMPDIR=/tmp/imp-tmp` and `detect <public URL> --json --viewport <WxH>`.

| URL scanned | Viewport | Exit | Findings | Details & triage |
|---|---:|---:|---:|---|
| `https://notthott.weedlun.me/diff?mode=build` | 1440x900 | 0 | **1** | `straggler` (severity `advisory`, `category: quality`, `advisory: true`): selector `p.text-xs.text-base-content\/70:nth-of-type(3)` — `"2544a6cbf19971cf97258bcc87b3285c."` alone on last of 2 lines (21% of measure). This is W4's `Provenance:` line with a 32-hex build_key tail. **Triage: WHITE / cosmetic advisory** — zero non-advisory findings; optional polish `text-wrap: pretty` on provenance `<p>`. |
| `https://notthott.weedlun.me/diff?mode=build` | 390x844 | 0 | **1** | `straggler` **advisory** on `p.disclaimer.leading-relaxed` (`"countries."` alone on last of 5 lines) — **pre-existing global footer** (#258 footer class note), unrelated to W4. |
| `https://notthott.weedlun.me/quests/5` | 1440x900 | 0 | **0** | Clean at desktop. |
| `https://notthott.weedlun.me/quests/5` | 390x844 | 0 | **1** | `straggler` **advisory** on same pre-existing `p.disclaimer.leading-relaxed` footer (`"countries."`). **Pre-existing, not W4.** |

Zero `badge-xs` findings on these routes, zero error/warning-severity findings (all 3 findings total are `advisory: true` cosmetic line-break hints; 2 are pre-existing footer, 1 is W4 provenance line wrapping a hex hash). `/tmp/imp-tmp` left empty (0 bytes contents).

### C.6 Headless Chromium viewport/overflow, console, spot checks (public `https://notthott.weedlun.me`)

Chrome for Testing `161.0.8219.4` (`/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome`) driven directly over CDP with native Node 24 `WebSocket`, fresh isolated `--user-data-dir` profile, `Emulation.setDeviceMetricsOverride` with `mobile: false`, re-applied after navigation. Viewports `1440x900` and `390x844` on all 4 card routes:

| Route | Viewport | `innerWidth` | `scrollWidth` | `scrollWidth <= innerWidth + 2` |
|---|---:|---:|---:|---|
| `/diff?mode=build` | 1440x900 | 1440 | 1425 | **PASS** |
| `/diff?mode=build&table=ItemSparse` | 1440x900 | 1440 | 1425 | **PASS** |
| `/quests/5` | 1440x900 | 1440 | 1425 | **PASS** |
| `/quests/65` | 1440x900 | 1440 | 1425 | **PASS** |
| `/diff?mode=build` | 390x844 | 390 | 375 | **PASS** |
| `/diff?mode=build&table=ItemSparse` | 390x844 | 390 | 375 | **PASS** |
| `/quests/5` | 390x844 | 390 | 375 | **PASS** |
| `/quests/65` | 390x844 | 390 | 375 | **PASS** |

- All 4 pages render `section[data-section="quest-steps"]` and `section[data-section="quest-chain"]` on quest pages (`True` on `/quests/5` and `/quests/65` at both widths). Screenshots saved and visually inspected (`vision_analyze`): summary table clean with legible `9 core DB2 tables compared (of 1165 total client tables)` scope note and sha/build_key provenance; mobile ItemSparse filter form wraps cleanly with no clipping; Quest steps (`1. Pick up [Jitters]`, `2. Objectives Speak with Chef Grual.`, `3. Turn in [Chef Grual]`) and Quest chain (`Previous / prerequisite quests [Raven Hill]`, `Next quest [Dusky Crab Cakes]`, `Breadcrumb quests [Raven Hill]`) legible and clean.
- **WHITE polish note:** on Quest chain groups with `space-y-1` inside group vs `space-y-2.5` between groups and identical link/label font sizes, item links sit close above the next group's label — group separation could be slightly clearer, cosmetic only.
- **Console:** 7 of 8 navigations had 0 console/network errors; the first navigation logged a single `Failed to load resource: 404` for `https://notthott.weedlun.me/favicon.ico` — pre-existing site-wide favicon absence, unrelated to W4 (WHITE).
- **`/quests/5` "Copy deep link":** no button or link labelled "Copy deep link"/"Copy link" exists on Go `/quests/5` (checked all `button, a` text contents) — used the card's `or` alternative spot check instead.
- **`/zones/40` zoom spot check (PASS):** clicking native `Zoom in` button changed SVG `viewBox` from `0 0 1002 668` to `100.126765… 66.751176… 801.746469… 534.497646…` and `aria-live` text to `Zoom 1.2×` (truthful rounding of 1.25×).
- **Cleanup:** `Browser.close`, process kill, and profile dir removal verified: **0 leftover `chrome`/`chromium` processes**, 0 leftover `/tmp/qa64-chrome-*` or `/tmp/qa64-shot-*` dirs.

---

## 5. Pragmatism-filter triage summary

| Item | Severity | Disposition |
|---|---|---|
| Typed-objective null `count`/`target` → `0` (`Collect 0 ×`, `Kill 0 ×`, `Use 0 ×`, `Event 0 × target #0`) and `unidentified` raw flags/negative `-6001` labels on 445 live quests; SQL null lost in JSON | **RED** | Filed GitHub **#302** (`bug`, OPEN, verified). Routing: code fix in BOTH `apiv1/quest_steps_chain.go` and `records/quest_chain_steps.go` + regression in `verify_quest_chain_steps.sh`. |
| Out-of-range `?page=2` on build-diff table with 1–49 added rows prints `Showing 45–44 of 44 added` (and `6–5 of 5`), no Page-1 return link | **YELLOW** | Valid niche boundary bug — unreachable from rendered UI links today (max added = 44 < 50 so no Next link exists). Repro + fix given in §2 A.4; not filed as RED and no issue opened to keep RED signal clean. |
| Impeccable `straggler` on W4 provenance hex-hash line (1 advisory at 1440px) | **WHITE** | Advisory-only cosmetic wrap of a 32-hex build_key; optional `text-wrap: pretty`. |
| Impeccable `straggler` on footer `p.disclaimer` `"countries."` at 390px (2 routes) | **WHITE (pre-existing)** | Same pre-existing footer #258 pattern; not caused by W4. |
| Favicon `/favicon.ico` 404 console entry on first browser nav | **WHITE (pre-existing)** | Site-wide pre-existing, unrelated to W4. |
| Quest chain group vertical spacing tight (`space-y-1` vs `space-y-2.5`) | **WHITE** | Cosmetic polish idea only; discarded as ticket. |
| GREEN observation (praise grudgingly) | — | W4-A build diff is genuinely trustworthy: **54/54 three-way numbers exact on all 9 tables**, full SHA-256 exposed and matching, added ID sets exact, 51/51 sample field deltas exact vs direct SQLite SELECT, scoped 9/1,165 coverage stated plainly, 10-way concurrency clean. W4-B chain grouping/existence-filter/cap/plain-fallback and HTML↔JSON link parity were **100% exact across all 14 sampled pages with 29/29 chain hrefs and 15/15 NPC hrefs returning 200**. |

---

## 6. §4 feature-parity sign-off on exact deployed `6869474a` (`FEATURES.md` §4 — all 29 rows reviewed)

Reviewed all 29 rows against `FEATURES.md` at exact target SHA and live deployed evidence on `6869474a2ada1f4988fc3a00a5b5e0813a6d3cc0dc7fb661d9ed180e43a6ded5`. Did **not** modify `FEATURES.md` or open any PR (orchestrator applies approved doc edits via PR). PR #279 never touched.

### Verdict cell format and JSON deliverable

- Current cells in `FEATURES.md` column 4 (`Verdict`) are plain verdict text wrapped in bold `**…**` (no parenthetical `QA-XX sign-off` inside cells). Mirrored that format exactly.
- Proposed JSON at `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EDITS-QA64.json` maps **all 29 exact left-cell strings** (keys stripped of surrounding `**` — all 29 verified exact matches in table, `missing keys = []`) to the proposed replacement **verdict cell string** (`"**…**"`).
- Validated programmatically: JSON loads, `len == 29`, every value is a `str` starting/ending with `**` and containing **zero `|` characters**.

### What changed and why (only 1 verdict cell changed)

1. **`Build changelog`**: `**parity needed / exists (tool)**` → **`**exists (live); parity needed on breadth**`** (in JSON string value without nested bold markers: `"**exists (live); parity needed on breadth**"`).
   - Why: `/diff?mode=build` is a real, live, SSR + JSON-downloadable client build-to-build diff on the deployed SHA — no longer just a tool dry-run. It earns `exists (live)` (we have the surface today, narrower) with raw client DB2 field deltas between two pinned Forever builds (`1.60.1.71542` → `1.60.1.71619`), SHA-256 snapshot hashes, per-snapshot `build_key`s, exact 9/1,165 scoped coverage labeling, and SQL-exact numbers.
   - Why NOT `we already beat`: ForeverDB `/changes` covers ~25 builds (ours compares 2 pinned snapshots), ForeverDB covers broad entity/table summaries whereas ours compares **9 core curated tables out of 1,165** and caps displayed/JSON `modified` sample rows at **25** (up to 4 changed fields per row shown) — plus ForeverDB provides human buff/nerf notes where ours deliberately shows only raw DB2 values. `parity needed on breadth` is honest.
   - House-vocabulary note: old cell `**parity needed / exists (tool)**` mixed non-standard labels; new cell uses standard `exists (live)` base.

2. **`Quest lookup + detail`**: kept **`**exists (live); parity needed**`** unchanged. W4-B closes the *structural* chain/prereq/steps sections on `/quests/{id}` (verified exact against SQL on 14 pages with zero 404 chain links, cap 15 and `Showing 15 of 40` working, plain `Quest #<id>` fallback working) — but open RED #302 corrupts typed-objective bullets on 445 quests, 648 QuestieDB-null objective texts remain a disclosed gap, and ForeverDB's per-zone guide prose breadth remains unmet. Do not inflate while RED #302 is open.

3. **`Quest guides + checklist`**: kept **`**parity needed**`** unchanged. Verified `localStorage` checklist is **NOT live on Go**: `/quests/5` HTML has **0 `localStorage` references, 0 `guide-clear` IDs, 0 `<input type="checkbox">`**; linked JS is only `/static/htmx.min.js` which also has **0** `localStorage`/`checklist`/`guide-clear`; inline scripts also 0. The existing `FEATURES.md` backing claim *"local checklist verified live (QA-11 `343d5d4`: `#guide-clear` 98.7×24 at 1440/390)"* describes the retired Python surface and is **stale/false on Go** — orchestrator must update backing when applying edits (replacement backing string supplied below). With browser checklist absent and typed-objective RED #302 open, `parity needed` stands.

4. **6 pure `skip` rows** (`Accounts / social / community`, `Companion addon`, `DPS sim / logs / replay / rankings`, `Armory / live / journal`, `LFG / guild tools / recruit`, `News / guides / blue tracker`) kept **`skip`** and `Pets / mounts / events / titles / consumables` kept **`wait-for-data / skip`** — untouched per house rule. **`Buffs & nerfs`** kept **`wait-for-data`**: W4-A supplies raw field deltas for 2 builds on 9 tables (one input dataset toward future snapshots), but buff/nerf classification, post/blue-post source layer, multi-build series, and conflict display are not built; page itself explicitly states `Not human-written buff/nerf notes`. All other rows' live backing spot-reconfirmed via the 9 native verify scripts (95 PASS), scalar parity checks, `/coverage` checks, and release pins.

### §4 counts (summing to 29)

Using the cell-verdict bucketing rule **N/A-skip** = verdict is `skip`, `wait-for-data`, or contains `skip`; **parity-needed** = remaining verdict contains `parity needed`; **PASS** = remaining pure `exists (live)` or `we already beat` verdict with no parity-needed qualifier:

- **PASS: 7** — pure `exists (live)` (4: `Item sets`, `Vendors / trainers`, `Forever-vs-Classic labels`, `Embeddable tooltips`) + pure `we already beat` (3: `Ask (natural language)`, `Open source / self-host`, `Ads / affiliate / auction house`).
- **parity-needed: 14** — all rows whose proposed verdict cell carries `parity needed` (6 depth + 2 breadth + `Quest lookup + detail` + 2 bare `parity needed` + `Item stat filters` BiS + `Corrections` public log + `Free JSON API` breadth). Note `Build changelog` moved into this count from the non-standard old bucket, and its live surface is verified `exists (live)`.
- **N/A-skip: 8** — 6 pure `skip` rows + `Pets / mounts / events / titles / consumables` (`wait-for-data / skip`) + `Buffs & nerfs` (`wait-for-data`).
- Sum check: **7 + 14 + 8 = 29**. Separately, on **verdict truthfulness sign-off**, all 29 rows' proposed verdict cells are accurate and signed on `6869474a` (28 confirmed unchanged, 1 strengthened to `exists (live); parity needed on breadth`), subject to applying the stale-backing corrections below.

### Explicit §4 29-row review table

| Feature (exact key) | QA-64 review | Proposed Verdict cell | Live evidence / rationale on `6869474a` |
|---|---|---|---|
| Item lookup + detail | parity-needed (verdict accurate) | `**exists (live); parity needed on depth**` | `/items/2589` scalar parity 7/7 + `verify_item_spell_source_maps.sh` 7 PASS, `verify_record_maps_and_fields.sh` 11 PASS; `item.media_map` ok. Depth gaps unchanged. |
| Spell lookup + detail | parity-needed (verdict accurate) | `**exists (live); parity needed on depth**` | `/spells/10` no steps/chain, scalar parity 5/5, parity script 9 PASS; `spell.media_map` ok; raw template tooltip gap unchanged. |
| Quest lookup + detail | parity-needed (verdict accurate) | `**exists (live); parity needed**` | Chain groups 100% SQL-exact on 14 pages, 22/22 primary chain hrefs 200, steps Pick up/Turn in exact; open typed-objective RED #302 (445 quests) + 648 missing objective texts keep depth parity needed. |
| Zone pages | parity-needed (verdict accurate) | `**exists (live); parity needed on depth**` | `/zones/40` zoom button spot check live (`viewBox` 1002→801.75 wide, `Zoom 1.2×` aria-live), `/zones/44` density ok; zone spawn/service depth gap unchanged. |
| Item sets | PASS | `**exists (live)**` | `item_set.media_icon` `ok` on `/coverage`; untouched by W4, scripts green. |
| Interactive maps + pins | parity-needed (verdict accurate) | `**exists (live); parity needed on depth**` | All 6 expected `media_map` cells `ok` (+ `zone.media_map` ok); zoom works; flight/service/rare layer gaps unchanged. |
| Dungeons / raids | parity-needed (verdict accurate) | `**exists (live); parity needed on depth**` | `dungeon.media_map` `ok`; native map/source scripts green; interior map/breadth gaps unchanged. |
| Vendors / trainers | PASS | `**exists (live)**` | `/vendors/66` and `/trainers/542` Method M rows ok; cross-wave scripts green. |
| Reputation | parity-needed (verdict accurate) | `**exists (live); parity needed on depth**` | Untouched by W4; quest rep links on `/quests/5` (`[Ironforge]` etc.) render with faction hrefs; standing-rewards table gap unchanged. |
| Pets / mounts / events / titles / consumables | N/A-skip | `**wait-for-data / skip**` | Kept unchanged per house rule (owner `skip` component + unwired Mount/CharTitles measurements). |
| Spell tooltip resolution | parity-needed (verdict accurate) | `**parity needed**` | Unchanged: template tooltips still unresolved on Go spell pages; W4 did not wire SpellEffect into tooltip hero. |
| Item stat filters | parity-needed (verdict accurate) | `**exists (live); parity needed on BiS weights**` | Untouched by W4; BiS weights still unbuilt. |
| Quest guides + checklist | parity-needed (verdict accurate; backing stale) | `**parity needed**` | Steps + chains live, but localStorage browser checklist **not on Go** (0 localStorage/checkboxes) and RED #302 open on typed objective counts. Fix stale QA-11 `#guide-clear` backing prose (string below). |
| Forever-vs-Classic labels | PASS | `**exists (live)**` | Default `/diff` renders `live_vs_era`, 5/5 Kind summary rows match `/api/v1/diff` (`policy: live_vs_era` HTTP 200 on prod), link to `/diff?mode=build` additive, `/diff/item` 200. |
| Build changelog | parity-needed (upgraded from `parity needed / exists (tool)`) | `**exists (live); parity needed on breadth**` | Live `/diff?mode=build` SQL-exact on all 9 tables (54/54 numbers 3-way), SHA-256 + build_keys verified, scoped 9/1,165 text explicit; 2 builds & 9 tables vs ForeverDB 25 builds/broader notes = breadth parity needed. |
| Buffs & nerfs | N/A-skip | `**wait-for-data**` | Kept `wait-for-data`: `/diff?mode=build` now supplies raw 2-build DB2 field deltas on 9 tables (partial raw input), but buff/nerf classification, post layer, and multi-build series remain unbuilt. |
| Search | parity-needed (verdict accurate) | `**exists (live); parity needed on breadth**` | Header search form present on all tested pages; untouched by W4, `Ask`/map scripts green; breadth qualifier retained. |
| Ask (natural language) | PASS | `**we already beat**` | `verify_ask_map_accuracy.sh` **21/21 PASS** exit 0 on live deployed server; deterministic trace intact. |
| Corrections | parity-needed (verdict accurate) | `**exists (live); parity needed on public log**` | Write path never POSTed (read-only prod rule honored); verdict unchanged. |
| Free JSON API | parity-needed (verdict accurate) | `**we already beat on terms; parity needed on breadth**` | OpenAPI still **30 paths** with `steps`/`chain` documented and contract tests PASS; keyless GET on all tested APIs; breadth vs ~35 endpoints unchanged. |
| Embeddable tooltips | PASS | `**exists (live)**` | Untouched by W4; `/embed` in nav on all rendered pages. |
| Open source / self-host | PASS | `**we already beat**` | Manifest public exposes exact 64-hex `code.sha` matching `deploy.commit` and `check-sha.sh`; AGPL tree unchanged. |
| Ads / affiliate / auction house | PASS | `**we already beat**` | No ad/affiliate scripts observed; screenshots show zero ad chrome; untouched by W4. |
| Accounts / social / community | N/A-skip | `**skip**` | Pure `skip` preserved. |
| Companion addon | N/A-skip | `**skip**` | Pure `skip` preserved. |
| DPS sim / logs / replay / rankings | N/A-skip | `**skip**` | Pure `skip` preserved. |
| Armory / live / journal | N/A-skip | `**skip**` | Pure `skip` preserved. |
| LFG / guild tools / recruit | N/A-skip | `**skip**` | Pure `skip` preserved. |
| News / guides / blue tracker | N/A-skip | `**skip**` | Pure `skip` preserved. |

### Optional `backing` column strings for orchestrator (pipe-free, ready to paste into column 3)

The JSON deliverable intentionally maps keys to **verdict cell strings only** per card spec. To keep `FEATURES.md` backing prose truthful alongside the verdicts, orchestrator can apply these pipe-free `backing` replacements for 4 rows (validated below to contain no `|`):

- **`Build changelog` backing:**
  `Live client build-to-build raw DB2 diff on Go at /diff?mode=build (linked from /diff) comparing two pinned client SQLite snapshots 1.60.1.71542 → 1.60.1.71619 with HTML summary/detail and format=json download (QA-UX-ROUND-64 on SHA 6869474a2ada1f4988fc3a00a5b5e0813a6d3cc0dc7fb661d9ed180e43a6ded5). Scoped explicitly on page as 9 core DB2 tables compared of 1165 total client tables (Spell, SpellEffect, Item, ItemSparse, ItemSet, Map, AreaTable, ChrRaces, Mount); never implies all 1165 were diffed and states not Classic Era vs Forever and not human buff/nerf notes. SHA-256 of both snapshots exposed in JSON and matched file hashes (snapshot_a 102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42), build_keys 8974db196b2e67b4609f41ce1a88f552 → 2544a6cbf19971cf97258bcc87b3285c. Python sqlite3 ↔ HTML ↔ JSON three-way equality verified 9/9 tables on all 6 metrics (54/54 numbers): ItemSparse 25300→25305 added 5 removed 0 modified 4, Spell 33188→33197 added 9 modified 0, SpellEffect 44526→44570 added 44 modified 82, others 0 change. Added ID sets 100% SQL-exact; 51 modified-sample field changes verified by direct SELECT by ID against both snapshots with 60-rune truncation (modified rows shown capped at 25 with Showing 25 of 82 caption and up to 4 changed fields shown per row). Warm cache confirmed (compute_ms 1586 unchanged, wall <4ms), 10 parallel GETs all 200 identical, invalid table names and XSS strings return 400 without SQL leak. Known niche YELLOW boundary: hand-typed page=2 when added_total < 50 prints inverted caption Showing 45–44 of 44 added with no pager link (not linked from UI since max added is 44). Default /diff remains Forever-vs-Era live_vs_era with 5/5 HTML Kind rows matching /api/v1/diff and /diff/item 200. Breadth gap vs ForeverDB /changes (~25 builds, broader tables/entity summaries, human notes) remains, so verdict is exists (live) with parity needed on breadth.`
- **`Quest lookup + detail` backing:**
  `Live on Go: 6,362 distinct served quest IDs; /quests/5 and /quests/65 return 200 with giver/finisher links, bracketed faction reputation links matching /api/v1/factions/{id}, provenance/conflict drawer, map pins matching map_pins and SQL world:questie, and additive Quest steps and Quest chain sections plus fields.steps/chain on /api/v1/quests/{id} (W4-B). QA-UX-ROUND-64 on SHA 6869474a2ada1f4988fc3a00a5b5e0813a6d3cc0dc7fb661d9ed180e43a6ded5 verified chain groups (previous from pre_quest_single/prereq, next from next_in_chain, breadcrumbs, group from in_group_with) 100% exact vs SQL on 14 sampled quests with existence filtering against kind='quest' before cap 15, *_total equal to pre-cap valid counts (Q97286 previous total 40 renders 15 links and Showing 15 of 40), missing chain IDs rendered as unlinked plain Quest #<id> text (quest 4604 id 2955) and every sampled /quests/ chain link returning HTTP 200 (22/22 unique on 8 primary pages, 29/29 across 14). Pick up/Objectives/Turn in giver and finisher links match fields.givers/finishers and sampled NPC links all return 200; item objectives link /items/, object objectives /objects/ and kill objectives /npcs/. Known open defect: GitHub issue #302 — SQL null typed_objectives count/target become fabricated 0 counts and target #0 in steps labels on 445 live quests (plus unidentified negative labels), and 648 missing objective texts plus ForeverDB per-zone editorial guide breadth keep parity needed.`
- **`Quest guides + checklist` backing:**
  `Quest steps (Pick up givers, Objectives objective_text plus typed_objectives labels with per-statement layer label such as world:polestar, Turn in finishers), Show on map (SSR quest maps with world:questie pins) and Quest chain links are live on Go /quests/{id} (QA-UX-ROUND-64 on SHA 6869474a2ada1f4988fc3a00a5b5e0813a6d3cc0dc7fb661d9ed180e43a6ded5). Browser localStorage checklist is NOT shipped on the Go server: /quests/5 HTML and loaded /static/htmx.min.js contain 0 localStorage references, 0 guide-clear IDs and 0 checkbox inputs (supersedes stale QA-11 Python-surface #guide-clear note). Typed-objective step labels also have open RED issue #302 (445 quests render null counts as 0 such as Collect 0 × or target #0). Remains parity needed on browser checklist and clean typed-objective labels.`
- **`Buffs & nerfs` backing (optional clarification so old prose doesn't deny raw build diff):**
  `Partial raw input now exists: /diff?mode=build (W4-A, QA-UX-ROUND-64 on SHA 6869474a2ada1f4988fc3a00a5b5e0813a6d3cc0dc7fb661d9ed180e43a6ded5) computes raw client DB2 build-to-build field deltas on 2 pinned snapshots 1.60.1.71542 → 1.60.1.71619 across 9 core tables including Spell, SpellEffect and ItemSparse (SQL-exact numbers), explicitly labeled as raw values not human buff/nerf notes. Buff/nerf classification, buff/nerf post source layer, a multi-build snapshot series beyond these 2 builds and conflict display remain not built, so verdict stays wait-for-data.`

---

## 7. Deliverables and file verification

1. This report (verified present on disk, stated path per card's explicit `or state path verified present on disk` option): `/home/ian/.hermes/profiles/orchestrator/cache/scratch/QA-UX-ROUND-64-fdb-wave4.md`. Exact on-disk paths are also posted in a `kanban_comment` on card `t_858fa697`.
2. JSON edits spec (verified present on disk, `json.load` re-read, `len == 29`, zero `|` in values): `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EDITS-QA64.json` — 29 keys (all exact `Feature` strings from `FEATURES.md` §4 at target SHA, outer `**` stripped on keys only), values all `"**…**"` strings. Committed evidence path in `docs/evidence/` left to orchestrator per card instruction (QA made zero repo commits).
3. RED screenshots copied alongside deliverables (verified on disk): `/home/ian/.hermes/profiles/orchestrator/cache/scratch/QA64-RED-quest1099-collect0.png` and `/home/ian/.hermes/profiles/orchestrator/cache/scratch/QA64-RED-quest1144-event0.png`.
4. Supporting raw evidence remains in task workspace `evidence/`: `a_build_diff.json`, `b_quest_chain.json`, `go_test_all.log`, `go_test_apiv1_v.log`, `go_build.log`, `verify_scripts/summary.json` + per-script logs, `density_public.json`, `impeccable/*.json`, `browser/cdp_results.json`, and all browser screenshots.
