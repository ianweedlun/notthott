# QA-UX-ROUND-38 — adversarial QA on the drop-sources surface (Parity Slice 1, brief §6.A)

Date: 2026-12-23. New dated report; historical QA reports are dated evidence records and were not edited.
Card `t_ebbaf317`, parent land+deploy `t_672f2fd7`. Skills loaded: `notthott`, `adversarial-ux-test`, `impeccable`.
Player-voice attack, then the mandatory pragmatism filter in §9.

## 0. Deploy-SHA gate (hard gate #1, first action)

```
$ /home/ian/notthott-serve/check-sha.sh 90a6535978940a380ffa151c42e41f5d86e401354ba0bf07d94ff126d611a513
deployed_sha   90a6535978940a380ffa151c42e41f5d86e401354ba0bf07d94ff126d611a513
target_sha     90a6535978940a380ffa151c42e41f5d86e401354ba0bf07d94ff126d611a513
manifest_code  90a6535978940a380ffa151c42e41f5d86e401354ba0bf07d94ff126d611a513
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Full 64-hex, exit 0. Served `/api/v1/manifest` at gate time: `oracle.rules_version = "1.3"`,
`oracle.generated_at = 2026-12-22T21:13:46.943492+00:00`. Code and DB moved together —
the `--oracle` unit drop-in points at `/home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite`
(parent handoff `oracle_swap`), and `oracle_meta.rules_version = 1.3` /
`surface_states_json.item_sources = "available"` were read directly from that DB (read-only).
**A served rules-v1 DB with slice-1 code would be a RED; it is not the case here.**

**Data provenance recorded for this round:** build `1.60.1.71619`, build key
`2544a6cbf19971cf97258bcc87b3285c`, locale `enUS`, hotfix `applied`
(DBCache sha256 `0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11`),
**exported `2026-12-23T16:05:06Z`** (from the record APIs and the Details banner; the manifest's
`export.exported_at` is `null` with the honest note "not provided; pass --summary"), tool
`forever-db v0.2.0`, oracle rules `1.3`. Manifest `tables`: 1,161 ok / 0 failed. Oracle `meta_counters_json`:
`item_source_polestar_rows 38105`, `item_source_eg_rows 545`, `item_source_eg_items 773`,
`item_source_eg_base_sources 482`, `item_source_conflicts 395`, `loot_base_sources 482`.
Every number below was read from the live site at the deployed sha / build key above.

### 0.1 Deploy drift at close (re-read the stamp, `references/live-probing.md`)

Re-read at close, **after all probes**: `deploy.commit` moved to
`84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562`.

```
$ /home/ian/notthott-serve/check-sha.sh 90a6535978940a380ffa151c42e41f5d86e401354ba0bf07d94ff126d611a513
deployed_sha   84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562
target_sha     90a6535978940a380ffa151c42e41f5d86e401354ba0bf07d94ff126d611a513
manifest_code  84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MISMATCH — live site is behind/ahead of the target commit     (exit 1)

$ /home/ian/notthott-serve/check-sha.sh            # default = origin/main
deployed_sha   84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562
target_sha     84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562
manifest_code  84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562
verdict        MATCH                                                        (exit 0)
```

`84552bd` is **docs-only** (`git show --stat 84552bd`: `DECISIONS-LOG.md | 12 +`, `PLAN.md | 10 +`,
22 insertions, 2 files; **zero `toolkit/` files**), so the served code and data are unchanged:
build key, hotfix pin, export time and oracle rules 1.3 are identical, and the RED in §9
reproduces byte-for-byte on the successor head (`recheck_head_84552bd.json`: 3 raw dicts per
page on `/items/14047`, `/items/19019`, `/items/3829`, `/items/159`, same counts).
QA did not run `deploy.sh`. Per the standing gate rule, the two SHAs are commented on the card and
the card is blocked `needs_input` for the orchestrator to resolve the pin; **no GREEN sign-off is
claimed on a MISMATCH**. The successor head owes a fresh deploy-gate pass.

## 1. §6.A example URLs — every one measured

Raw responses saved in the task workspace (`page_<id>.html`, `api_<id>.json`,
`probe_results.json`, `parity_results.json`). Probe: `python3 probe.py`, then `python3 parity.py`.
All URLs are the public `https://notthott.weedlun.me`; all page status **200**, all API status **200**,
build pin `1.60.1.71619` in every record API.

| URL | Measured |
| --- | --- |
| `/items/14047` | Heading `Where this item comes from`, `<section id="sources">`. Lead: `Recorded drop sources only — the client export has no loot table. Polestar records sources for 1,774 items; EG Link has player-recorded samples for 773.` **Both tables**: designed 100 rows (`sources-table` 101 `<tr>` incl. header), footer `Showing first 100 of 750 — full list in JSON (/api/v1/items/14047)`; recorded 69 rows (`Sample of` ×69, table 70 `<tr>`), lead `A sample, not a complete drop rate: 409 of 482 sources have fewer than 10 recorded windows (1–97).` Drawer `Where this came from` **closed** (`<details>` ×1, `open` ×0); `Also in world:eglink` ×63 **inside** the closed drawer, **0 outside**; `8.33%` + `12 windows` present inside. `Data from Efficient Games`, `CC BY 4.0`, `GPL-3.0`, `retrieved` ×2, build-gap pins `world:polestar 2026.12.1 (target 1.60.1.71346)` and `world:eglink 36695d33 (target 1.60.1.71542)`. Field table 13 rows, header `Field / Value / Source / Status / Build / Locale`, build `1.60.1.71619`, locale `enUS`. |
| `/items/19019` | Combined-zero honesty: `No drop source recorded in either wired layer.` + `not a claim that the item does not drop`; `1,774` / `773` limits present; 0 sources tables; 0 conflicts; `href="#"` ×0. API `availability=empty`, `missing=["drop_sources"]`, `gaps=["drop_sources_not_recorded"]`. |
| `/items/25` | Same combined-zero copy + `not a claim`; 0 sources tables; `href="#"` ×0. API `availability=empty`, `missing=["drop_sources"]`, `gaps=["drop_sources_not_recorded"]`. |
| `/items/3829` | Polestar-only: designed 3 rows, **`chance not recorded` ×3**, **0 `0%` cells**, `No EG Link sample for this item (773 items sampled).`; no combined-zero. API `designed=3`, `designed_with_chance=0`, 3 × `chance_note="chance_not_recorded"`. |
| `/items/159` | Both tables: designed 100 rows, footer `Showing first 100 of 257 — full list in JSON`; recorded 1 row `Sample of 12 recorded loot windows · 1 player` with `8.33%`; drawer `Also in world:eglink` ×1 inside closed `<details>` with `8.33% over 12 windows`, 0 outside. |
| Polestar-only (extra) | `/items/723` (4 designed), `/items/730` (57 designed, 4 `chance not recorded`), `/items/737` (1 designed): `No EG Link sample for this item` on all three. |
| EG-only (extra) | `/items/537` (1 recorded row), `/items/755` (2), `/items/1074` (5): `No Polestar source recorded for this item.` on all three; `409 of 482` sample lead on all three. |

Oracle denominators re-measured read-only in `oracle-v1.3-2026-12-23.sqlite`
(`oracle_item_sources`, 39,177 rows): **1,606 Polestar-only items, 605 EG-only, 168 both**,
matching the brief's §6.A "honest limits". Item 14047 = 750 Polestar rows / 744 with chance /
66 EG-present; item 159 = 257 / 231 / 1; item 3829 = 3 / 0 / 0.

**Presentation contract:** plain-language lead first; attribution/method/sample_n/pins/conflicts in
the CLOSED drawer; **`href="#"` = 0 on all 11 item pages probed**; **no combined "drop chance"
phrase and no computed combined chance anywhere** (`grep -oi 'drop chance' page_*.html` → no hits).

## 2. Page ↔ API parity (measured, not narrative)

`parity.py` parses the SSR `<table>` rows out of the raw, JS-off HTML and compares source identity
and chance, in order, against the API arrays:

| Item | Designed page rows compared | Recorded page rows compared | Mismatches |
| --- | --- | --- | --- |
| 14047 | 100 | 69 | **0** |
| 159 | 100 | 1 | **0** |
| 3829 | 3 | — | **0** |
| 19019 / 25 | 0 (no tables) | 0 | **0** |

**273 sampled rows, 0 identity/chance mismatches.** API returns **all** rows (no cap):
`len(designed)=750`, `len(recorded)=69`, `len(conflicts)=63` for 14047; 257/1/1 for 159; 3/0/0 for 3829.
`counts` on 14047 = `{designed:750, designed_with_chance:744, recorded_rows:69,
recorded_base_sources:66, recorded_items_with_samples:773}` — exactly the oracle meta values.

Contract details (all 5 APIs): top-level `drop_sources` with keys
`availability, counts, designed, recorded, conflicts, layers`; `layers` =
`{world:polestar: available, world:eglink: available}`; `availability` observed `partial`
(14047, 3829, 159), `empty` (19019, 25), `available` (EG-only 537/755/1074, Polestar-only 723/737).
`partial` semantics verified in `held_drops.py:340-349` (any designed NULL chance or a non-available
layer). `missing` gains `drop_sources` **only** on empty/unavailable (19019, 25); on partial/available
items `missing=[]`. `gaps` = `drop_sources_not_recorded` on the two empty items; the
`drop_sources_unavailable` token is wired at `server.py:8411-8412` for the unavailable path.
`fields` and `provenance` keep the same 10 client item keys (`class_id, description, icon_id,
inventory_type, item_level, material, name, quality_id, required_level, subclass_id`) on all 5.

**Unknown item keeps the existing 404:** `GET /api/v1/items/99999999` → 404 with
`availability=not_available`, `fields={}`, `missing=["record"]`, `gaps=["item_not_found"]`,
`build.version=1.60.1.71619`, no `drop_sources` key. `/items/99999999` → 404 with no `#sources`.

**OpenAPI served-schema validate:** `GET /api/v1/openapi.json` → 200, OpenAPI 3.1.0, 22 paths;
`ItemRecord` declares `drop_sources: $ref DropSources` (`toolkit/openapi.yaml:2656`).
Validated all 5 `drop_sources` objects against the **served** `$defs/DropSources` with
`jsonschema.Draft202012Validator` (`jsonschema 4.26.0`): **0 errors on all 5**.
`source_commit` is `type: [string, 'null']` and required, so the `null` values on designed/recorded
rows are schema-legal, not a contract violation. `designed_with_chance` and the 6 NULL-chance rows
all carry `chance_note: "chance_not_recorded"`.

## 3. Honest-state sweep

- Per-table absence sentences: `No EG Link sample for this item (773 items sampled).` on
  `/items/3829`, `/items/723`, `/items/730`, `/items/737`; `No Polestar source recorded for this item.`
  on `/items/537`, `/items/755`, `/items/1074`. No combined-zero copy on any one-table page.
- Combined-zero copy on `/items/19019`, `/items/25` explicitly says `not a claim that the item does not drop`.
- NULL-chance rows render `chance not recorded`, never `0%`: 3 on `/items/3829`, 4 on `/items/730`;
  0 `0%` cells on every probed page. The 6 NULL-chance rows of 14047 and 26 of 159 sit beyond the
  100-row cap by the specified sort (chance present first desc, NULL last), so 0 shown on those pages.
- Oracle-absent amber `rules v1.3 required`: **code-verified, not live-exercisable** on this build
  (oracle v1.3 present). `held_drops.py:439` and `:583` render
  `Drop sources unavailable — oracle synthesis does not include item sources (rules v1.3 required).`
  for `availability=unavailable`; `_unavailable_context` (`held_drops.py:74-104`) sets counts to 0
  and both layers to `unavailable`; `server.py:8408-8417` adds `drop_sources` to `missing` and the
  `drop_sources_unavailable` gap. No live URL can reach that state with v1.3 wired — stated plainly,
  not claimed as a passed live check.
- Build-gap drawer line on `/items/14047`: `world:polestar 2026.12.1 (target 1.60.1.71346) · retrieved 2026-12-22T19:07:35.637842+00:00 · served client …` and `world:eglink 36695d33 (target 1.60.1.71542) · retrieved 2026-12-22T19:08:52.870828+00:00 · served client …`; the section line shows both layer builds vs served `1.60.1.71619`. **But the "served client" value is a raw dict — see RED-1.**
- Per-field build/locale/hotfix/source pins: field table carries `Source` (`client:Item.ClassID` etc.),
  `Status`, `Build` `1.60.1.71619`, `Locale` `enUS` on all 13 rows; the Details banner carries
  hotfix `applied · 0f6e676bdbc1…` and `Exported 2026-12-23T16:05:06Z`.
- Coverage limits visible, never fake completeness: "the client export has no loot table",
  `1,774 items`, `773` EG-sampled, `409 of 482 sources have fewer than 10 recorded windows (1–97)`,
  `Sample of N recorded loot windows · S player(s)` per EG row, `sample chance` column header.
- Conflicts only inside the closed drawer and only from `oracle_conflicts`: 14047 has 63
  `Also in world:eglink` occurrences inside `<details>` / 0 outside; 159 has 1 / 0.
  `oracle_conflicts` read-only: 5,381 rows total, `item_source.chance` conflicts 395
  (`conflict_counts_json`), all `other_layer=world:eglink` in the API responses.
- No invented numbers: every displayed count ties to the oracle/API values above.

## 4. Coverage gate — probe matrix diff (hard gate #3, step 2)

`python3 toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me --sample 3 --json`
run first, before hand checks. Raw JSON: `gap_probe_38.json` (exit 1 expected while cells MISSING).

10 kinds × 10 surfaces = **100 cells: 66 OK / 32 N-A / 2 MISSING**, MISSING =
`item.media_model`, `npc.media_model`. **Cell-by-cell diff vs the previous sweep report
`docs/evidence/QA-GAP-SWEEP-04.md` (66 OK / 32 N-A / 2 MISSING, same two cells): zero flips in either direction,
0 OK→MISSING regressions, 0 MISSING→OK.** The two MISSING cells are the already-carried PARTIAL
model-viewer depth gap under `docs/evidence/MODEL-VIEWER-BRIEF.md` / `t_413a6b35` (per sweep 04 §2), so a fix
card exists on the board — **no GAP-RED**, and not re-filed. No `FEATURES.md` §4 claim is live-but-broken
on this build. Hand spot-checks of OK cells: `/items` = 50 record links, `/npcs/2671` 200,
`/api/v1/items/6292` 200 with `build.version=1.60.1.71619`.

## 5. Coverage gate step 3 — unannounced player-question parity pass

Surface the last card did **not** touch: the hero omnibar → `/ask` answer card (slice 1 touched
`/items/{id}` + `/api/v1/items/{id}`). Query taken from the FEATURES.md/ask-eval `query` rows
(`toolkit/validation/ask-eval-02.csv`, `spell.fact`): **"What does spell 143 do?"**, typed as a
user with real per-key `Input.dispatchKeyEvent` `keyDown`+`keyUp` events (per
`references/qa-harness-pitfalls.md`; the first attempt doubled characters by adding `char` to every
ordinary keydown — a harness artifact, discarded, then re-run clean).

**1 interaction, no dead end.** Typing → hero bar shows the `ASK` pill; clicking it →
`/ask?q=What%20does%20spell%20143%20do%3F`, 200, answer
`Fireball — Hurls a fiery ball that causes 36 Fire damage and an additional $o2 Fire damage over $d. (unresolved: $o2, $d), 1 Fire damage every $t2 seconds. (unresolved: $t2)`
plus `Fireball — spell 143.`, closed `Where this came from` drawer, footer disclaimer. Resolved
`$s1 = 36`, truly unwired tokens honestly labelled `(unresolved: …)`. No dead end in ≤2 interactions,
so **no parity-pass finding**. Screenshot `shot_ask_parity_1440.png`.

## 6. `impeccable detect` (hard gate #3, step 4) and browser checks

Detector `4.13.20`, `TMPDIR=/tmp/imp-tmp`, JSON mode, `--viewport 1440x900` and `390x844`,
on the 7 routes this round touched (`/items/14047`, `/items/19019`, `/items/25`, `/items/3829`,
`/items/159`, `/items/537`, `/items/723`): **14 runs, every run exit 0**.
12 runs return exactly 1 **advisory** (`severity: advisory`, `advisory: true`):
`flat-type-hierarchy` — `Role sizes: body 13.5px, h3 15px, h1 15.5px, h2 16px (largest adjacent
step 1.11:1; target 1.25:1)`; `/items/25` reports `1.15:1` (no h3). `/items/19019` is `[]` at both
widths. **Diff vs QA-UX-ROUND-35's detector baseline (26 runs, 0 findings, "no straggler /
flat-type-hierarchy advisories"): +12 advisories, 0 blocking findings.** Cause: slice 1 adds two
`<h3>` headings at 15px (`.sources-sec h3` CSS), creating a 4-step role hierarchy with a 1.11:1
max step in an already-flat site-wide type scale. Triaged in §9 as **YELLOW-1** (design advisory,
not a provenance defect, not a functional failure); no card (this card forbids cards).

Real-browser checks (CDP, `browser_exec`, viewport re-applied after every navigation):

- 1440×900 `/items/14047`: `innerWidth=1440`, `documentElement.scrollWidth=1425` (scrollbar),
  **no overflow**; `<details>` ×1 `open:false`; body 16px; **min meta copy 12px** (`.sources-builds`
  12px, `.sources-foot`/`.sources-attr` 12.5px) — meets the 12px floor; `href="#"` ×0;
  tables 101 / 70 / 14 rows. One `<a>` measured 154×14 (`JSON (/api/v1/items/14047)`) — an
  **inline link inside `<p class="sources-foot">`**, excluded by the WCAG 2.5.8 "Inline" target-size
  exception; triaged WHITE, not a defect.
- 390×844 (both `mobile=True` and the `mobile=False` fixed-width model): `docW=390`, `bodyW=390`,
  `documentElement.scrollWidth > 390` = **false**, **0 overflow**, drawer closed,
  **0 small targets**, min meta copy 12px. The known 390 `footer > div` `body-text-viewport-edge`
  advisory from the 2026-12-22 baseline stays absent.
- **JS-off SSR readable**: all evidence HTML came from raw `requests.get` responses with no JS
  execution; tables, leads, footers, closed drawer and conflicts are all in the served bytes —
  100 designed + 69 recorded rows on 14047, 3 designed rows on 3829, combined-zero copy on 19019/25.
- **Console**: `window.__qa_errs` empty after loading `/items/14047`, `/items/19019`, `/items/3829`;
  script count 1–3 per page; no JS errors observed.

## 7. Density (hard gate, full response bodies)

`python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:8123 --budget toolkit/density-budget.json --json`
→ **exit 0, `ok: true`, `breaches: []`**, 9 rows. Expectation file verified from the **deployed sha**:
`git show origin/main:toolkit/density-budget.json` is byte-identical to the local budget file
(`diff -q` → IDENTICAL; `origin/main` at deploy time = 90a6535).

`measure_html` on the **FULL** response body (nav, crumbs, footer, omnibar included):

| Route | reading | dom | closed_details | Gate table `now.reading` | Verdict |
| --- | --- | --- | --- | --- | --- |
| `/items/19019` | **395** | 573 | 1 | **395** | exact match (control) |
| `/quests/5` | **471** | 933 | 1 | **471** | exact match (control) |
| `/` | **219** | 219 | 0 | **219** | exact match (control) |
| `/items/14047` | 1816 | 2556 | 1 | no gate row | no assertion |
| `/items/159` | 827 | 999 | 1 | no gate row | no assertion |
| `/items/25` | 309 | 484 | 1 | no gate row | no assertion |
| `/items/3829` | 291 | 464 | 1 | no gate row | no assertion |

Control routes read the same value as the gate table → no measurement drift, no live breach.

## 8. Standing regressions + ask-eval controls + footer + OpenAPI

- **Link sweep**: 291 unique internal `a[href]` targets collected from the 5 §6.A pages; a
  deterministic 24-target sample status-checked (threaded, `standing_regressions.json`):
  **24/24 return 200**, `non200: []`. Positive control `/` → 200.
- **Ask-eval control queries** (`ask_eval_controls.json`, 8 queries via `/api/v1/ask`): all 200 with
  `build=1.60.1.71619` — `item.fact` "Item level 2"; `dungeon.level` "Level 41–51, 5 players";
  `npc.rare` "5 listed rare NPCs in Elwynn Forest"; `area` "76 quests in Duskwood";
  `route_flight` answered; `item.fact` "18 possible matches" / "3 possible matches" (ambiguous);
  `item.fact` not_found "No match in build 1.60.1.71619". Documented behaviour, no regressions.
- **`/coverage` API**: matrix 10 kinds, counts 10 kinds (200).
- **Footer disclaimer**: `Not affiliated with, endorsed by, or sponsored by Blizzard Entertainment, Inc.`
  present on `/ask`, `/items/14047` and the other probed pages; `class="top"` nav present.
- **OpenAPI served-schema validate**: §2 above, 0 errors on 5 bodies; `/openapi.json` and
  `/openapi.yaml` remain 404 (documented FEATURES.md §3.2 limit, not re-filed).
- Owned limitation: a burst of ~100 probe requests (gap probe sample 3 + 14 detector runs + sweeps)
  tripped the site's rate limiter once (`Too many requests. Retry shortly.`); the window reset after
  a 60s wait and all subsequent checks returned 200. This is a probe-harness artifact, the same
  "rate window reset" noted in QA-UX-ROUND-35, **not a defect**.

## 9. Pragmatism filter — findings

### RED-1 — raw Python build dict `repr` in the reading path (QA-10-class provenance defect)

> *"I typed an item name and the build line reads `{'version': '1.60.1.71619', 'build_key': …}` — am I supposed to read a Python dict on a loot page? Twenty years of Wowhead and this is the first time the server coughed up its internals at me."*

**Class**: **RED** (any user hits it; provenance-presentation defect, QA-10 class "raw value in the
reading path"). It is not a *wrong* build pin — the correct pin is buried inside the raw dict — but
it is a developer data structure printed as player-facing prose, and it violates §6.A's required
"a short line beside the section shows both vs served `1.60.1.71619`" and the drawer's "vs served
1.60.1.71619" pin. GOAL.md done-when #4 names this class of defect as cancelling the
"trustworthy" claim. Acceptance #3 forbids GREEN with any provenance-defect RED.

**Repro / evidence** (deployed sha `90a6535`, build `1.60.1.71619`, key `2544a6cb…`):
```
curl -s https://notthott.weedlun.me/items/14047 | grep -o 'served client[^<]*<[^>]*>[^<]*'
```
Actual (HTML-escaped `&#x27;`):
```
<p class="sources-builds">Layer builds: <span class="mono">world:polestar 1.60.1.71346</span> ·
<span class="mono">world:eglink 1.60.1.71542</span> (served client
<span class="mono">{'version': '1.60.1.71619', 'build_key': '2544a6cbf19971cf97258bcc87b3285c', 'locale': 'enUS', 'source': 'cdn'}</span>).</p>
```
Same raw dict twice more in the closed drawer's `drop_sources` pins:
`world:polestar 2026.12.1 (target 1.60.1.71346) · retrieved … · served client {'version': …}`
and `world:eglink 36695d33 (target 1.60.1.71542) · retrieved … · served client {'version': …}`.
Browser-confirmed at 390×844: `.sources-builds.textContent` =
`Layer builds: world:polestar 1.60.1.71346 · world:eglink 1.60.1.71542 (served client {'version': '1.60.1.71619', 'build_key': '2544a6cbf19971cf97258bcc87b3285c', 'locale': 'enUS', 'source': 'cdn'}).`

**Corpus bound (probe classes, not instances)**: 3 raw dicts on **every** probed item page with a
sources section — **15/15 valid item pages**: the 5 §6.A pages (`probe_results.json`), 4 more from
`class_sweep_raw_dict.json` (`/items/17, 733, 2589, 6292`), and all 6 honest-state pages
(`/items/537, 755, 1074, 723, 730, 737`, `class_sweep_honest_state.json`); 4/4 404 item pages
(`/items/1, 25500, 32364, 99999999`) correctly carry 0 (no sources section). Positive control: `<h1` present
in all 10 sampled responses, `1.60.1.71619` present in all 10. `served_client_clean` (the phrase
`served client 1.60.1.71619`) = **false on all 10**. Denominator: the item-detail page corpus
(32,080 items in this build per the home browse card / 25,300 ItemSparse client items); the
section renders for every valid item, so this is class-wide, not one page.

**File:line**: `toolkit/notthott/server.py:9401` and `toolkit/notthott/server.py:9416` pass
`client_build=rec.get("build")` — the whole `{"version", "build_key", "locale", "source"}` dict —
into a parameter typed `str | None` (`held_drops.py:75`, `:154`, `:403`). The dict propagates
through `meta["client_build"]` (`held_drops.py:383`, `:100`) and is stringified at
`held_drops.py:456` (`escape(str(client_build))`) and at `held_drops.py:590`/`:594`
(`f"… served client {client_build}"`). **Expected**: `served client 1.60.1.71619` (or
`version` + `build_key` as labelled pins) in plain mono text, with no `{'…': …}` structure.
**Actual**: raw `str(dict)` with single-quoted keys in a player-facing sentence and in the
provenance drawer. **Why it violates the criterion**: GOAL.md done-when #4 / card attack item 1 —
a raw structured value in the reading path is a QA-10-class provenance defect; it also fails
§6.A's "vs served 1.60.1.71619" copy and the "per-field build/locale/hotfix/source pins" honesty
requirement by making the pin unreadable. Reproduces identically on the successor head `84552bd`
(`recheck_head_84552bd.json`), so deploy drift does not explain it away.

### YELLOW-1 — new `flat-type-hierarchy` detector advisory on item pages

12/14 detector runs carry one `advisory` (exit 0, non-blocking) where QA-35's baseline had 0
advisories. Cause: the two new `<h3>` headings at 15px create body 13.5 / h3 15 / h1 15.5 / h2 16,
largest step 1.11:1 vs the detector's 1.25:1 target. Valid design note, low priority, no functional
or provenance impact; a hierarchy-strengthening pass on the site-wide type scale would fix it, but
that is a design decision, not this card's defect. Triaged here, no ticket.

### WHITE (discarded, not filed)

- The 154×14 inline `JSON (/api/v1/items/14047)` link at 1440: inline-in-sentence exception
  (WCAG 2.5.8); 0 small targets at 390. Grumble, not a defect.
- "Two tabs to check the build pin": the raw dict in RED-1 is the real problem; the separate
  "why is there a dict" annoyance is the same finding, not a second ticket.
- Rate-limit burst during probing: harness artifact, owned limitation, window reset.
- `/openapi.json` / `/openapi.yaml` 404: documented FEATURES.md §3.2 limit; `/api/v1/openapi.json`
  is the served schema and validates.
- The Details banner `Code 84552bd` seen late in the round is `manifest.resolve_code_sha()` reading
  the checkout HEAD at startup; it matched the live `deploy.commit` after the docs-only deploy at
  close, so it is **not** a false provenance sentence. Traced and dismissed.

### GREEN (feature idea, not a ticket on this card)

Nothing worth stealing this round: the product's honest provenance posture is already the wedge.
The one idea that emerged is a GREEN for a later design pass — label the build-key/hotfix pins in
the `sources-builds` line as named fields instead of a single `mono` span — but that is the fix for
RED-1, not a separate feature.

**Ticket count: 1 RED (recorded here as the QA verdict; the card forbids creating cards). No
provenance-defect-free GREEN is possible.**

## 10. Verdict

**REFUSED** — one QA-10-class provenance-defect RED (RED-1, raw Python build dict in the reading
path on every item detail page, `server.py:9401`/`:9416` → `held_drops.py:456`/`:590`/`:594`).
All other acceptance checks pass: deploy gate MATCH at round start (full 64-hex, rules v1.3
manifest, build 1.60.1.71619 / key 2544a6cb… / exported 2026-12-23T16:05:06Z), every §6.A URL
measured, page↔API parity exact on 273 sampled rows, API bodies validate against the served
OpenAPI schema, density gate exit 0 with control-route agreement, gap-probe matrix zero flips,
parity pass answers in 1 interaction, detector clean (12 advisories triaged), 0 overflow,
12px min meta copy, ≥24px targets (inline exception), JS-off SSR readable, 0 console errors.

**Sign-off additionally BLOCKED by deploy drift at close**: `check-sha.sh <target>` now prints
`MISMATCH` (live `84552bd…` ≠ target `90a65359…`), the two SHAs are commented on the card and the
card is blocked `needs_input` per the standing gate. Redeploy the target or re-cut the QA round on
the successor head; RED-1 reproduces on both. FEATURES.md §5A line 379 / §5B line 398 stay
`Wait-for-data` — the triage loop owns those flips on GREEN only (brief §7), and no GREEN is issued.

## §Triage

_Placeholder for the orchestrator: RED-1 needs a fix card (file:line above, expected copy
"served client 1.60.1.71619"), then a re-attack on a deployed sha whose `check-sha.sh` is MATCH.
YELLOW-1 (type-hierarchy advisory) and the deploy-drift pin question are for triage to route.
No cards created by this QA round._

---

## §Triage footer (orchestrator, 2026-12-23)

_Adjudicated by the orchestrator (`t_32882979`, 2026-12-23). The dated verdict above is unchanged;
this footer is append-only._

**Verdict recorded: REFUSED — accepted as the binding QA result.** Deploy-SHA gate against the
authoritative successor head `84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562`
is MATCH (deployed = target = manifest_code; build 1.60.1.71619 / key 2544a6cb…; oracle rules v1.3).
The mid-round "DEPLOY DRIFT" is **cadence, not drift**: docs-only PR #173 (DECISIONS-LOG.md + PLAN.md,
22 insertions, zero `toolkit/` files) deployed per the standing "deploy after EVERY merge" rule;
served code/data are byte-identical and the RED reproduces on both heads. No GREEN was claimed on the
superseded `90a6535` MISMATCH; no redeploy of it (would roll back the §17 amendment).

**GOAL.md "trustworthy" claim CANCELLED until RED-1 is fixed and re-verified** (provenance-defect RED,
GOAL done-when #4 / QA-10 class). One raw structured value in the reading path is the bound.

Adjudication of every finding:

- **RED-1** (raw Python build-dict repr in the reading path, 3×/item page, `server.py:9401`/`:9416` →
  `held_drops.py:456`/`:590`/`:594`): **FIX IN CODE.** Fix card `t_1f3416a1` (bender) — normalize
  `client_build` at the `held_drops.py` boundary so `served client 1.60.1.71619` renders as clean mono
  text; **scoped to `held_drops.py` only** (the `server.py` decomposition branch does not touch it, so
  the fix sidesteps the hotspot). Binding verifier `t_584b2688` (amy, C1–C7 verify-contract script);
  land+deploy `t_d40ea4a5` (verdict-gated); re-attack `t_f2d42295` (QA-UX-ROUND-40, gated on deploy);
  its triage loop `t_a4f16ff8`.
- **YELLOW-1** (12 `flat-type-hierarchy` detector advisories, exit 0, non-blocking, reproduced on the
  `/items/6292` control): **ACCEPTED AS NOT-A-FAILURE** — a site-wide type-scale design decision, not
  a provenance defect or functional failure; no ticket, consistent with the QA round's own triage.
- **Deploy-drift pin question**: resolved above (cadence, not drift); no owner decision required.

**FEATURES.md §5A line 379 / §5B line 398 stay `Wait-for-data`.** Brief §7 #4/#5 + this loop's GREEN
branch own those flips; no row flips on an unmerged branch, local demo, or before the fix is deployed
and re-attacked. Heading reconciliation: only §4 line 339 is literally a §4 row; 379/398 are §5A/§5B —
recorded here, not silently relabelled.

**Chain cut (PLAN §18): fix → verify → land+deploy → QA-40 → triage-40.** This is refused-cycle **1**;
a second REFUSED on the same RED-1 escalates to the owner with the exact dispute (two-refusal rule),
never a third silent cycle. Deploy gate at triage time: check-sha MATCH, public URL 200.
