QA ROUND 68 — Wave 7 adversarial QA (quest rewards & turn-in costs / NPC quests given & turn-ins + API parity) + §4 sign-off
deployed_sha   2fe7d5c76c704d823f04972660bd59cd0b67a765a120457b9d7936e9bc1138f8
target_sha     2fe7d5c76c704d823f04972660bd59cd0b67a765a120457b9d7936e9bc1138f8
manifest_code  2fe7d5c76c704d823f04972660bd59cd0b67a765a120457b9d7936e9bc1138f8
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH

# QA-UX-ROUND-68 — closure/adversarial QA on Wave 7 (`PR #309`, `2fe7d5c…`) and §4 feature-parity sign-off

**Overall verdict: GREEN — 0 confirmed REDs.** No GitHub issues filed (protocol files issues for confirmed reproducible REDs only; none reproduced). Owner PR #279 never touched. All production, loopback and database access **GET-only / read-only** (`SET default_transaction_read_only=on` on `psql`; 0 POST requests made anywhere). `FEATURES.md`, PG and repo contents were NOT edited. Temporary detached worktree `/tmp/wt-qa68/wt` and temp `/tmp` run dirs were removed and verified gone (`git worktree list` 0 `qa68` entries). Chrome test profile auto-removed (`profile removed: true`).

Skill loading note (same as QA-67): `notthott-qa` is archived at `/home/ian/.hermes/profiles/dwight/skills/.archive/notthott-qa/SKILL.md` and was read directly from disk; `notthott` (plus `references/qa-deploy-gate.md` and `references/live-probing.md`) loaded via `skill_view`. Always passed the explicit target SHA to `check-sha.sh <target-sha>`.

- **W7-1 Quest Rewards + `fields.quest_rewards`:** GREEN. 19 SQL-selected quests spanning all card categories verified three ways — live public HTML (`https://notthott.weedlun.me`), public `/api/v1/quests/<id>`, and independent read-only SQL (`v_field_provenance` + `public.entities`) — with **0 mismatches** on `You receive` vs `Choose one` grouping (`item_rewards` `kind == "choice"` → `Choose one`, else `You receive`), item counts/order/labels/links, money presence/kind/text, reputation values (fractional `37.5`, `18.75`, `6.25`, `2.5` preserved unrounded) and honest empty states. Quest `8906` exact `Turn-in cost: 20 gold (200,000 copper)` with `data-money-kind="cost"` independently confirmed.
- **W7-2 NPC `Quests given & turn-ins` + `fields.npc_quests`:** GREEN. 10 SQL-sampled NPCs (large-count PvP quest NPCs `15350`, `15351`, `230317`, `15192` with 58–74 links, mixed giver+finisher `288`, and five 0-quest NPCs) verified: HTML↔API ordered IDs, titles, totals and SQL sets **100% equal**, bracketed `[Title]` link convention kept, zero-quest empty states honest with clean `<ul>`-free notes (never a broken table or 500). **153 distinct `/quests/<id>` links** across the sample: **0 missing from SQL `public.entities` (100% SQL-existence verified)** and **0 non-200 among 77 HTTP spot-checked links**. Native `verify_quest_rewards_npc_quests.sh` exit **0** with **42 `PASS` / 0 `FAIL`** on both loopback and public.
- **UX / Chromium / regressions / gates:** Chromium (`Chrome/161.0.8219.4` CDP, plus impeccable `4.13.20`) clean: **0 horizontal overflow** on 18/18 1440×900 and 390×844 checks (`mobile:false` and `mobile:true`), **0 duplicate H2s** and **no pre-existing NPC quest-section collision**, **0 JS exceptions and 0 console errors**, **0 raw `4294967373` inside the Rewards panel** (the pre-existing `races 4294967373` string still lives only in the pre-existing field drawer on `/quests/5` outside Rewards), visible 2px solid outline on real Tab keyboard traversal, and real Enter key navigation from a reward link to `/items/955` (`Scroll of Intellect`). Cross-wave routes all HTTP 200 and intact; `go build ./...` rc 0, `go test` on `records` and `apiv1` packages `ok`; Method M density budget **exit 0, `ok: true`, `breaches: []` (13/13 rows `ok`)**; impeccable **0 non-advisory** findings.
- **§4 sign-off:** all **29** rows reviewed on exact `2fe7d5c…`; **0 verdict flips**, **29 verdicts unchanged** (byte-identical to `2fe7d5c:FEATURES.md` baseline); **2 Evidence cells** (`Quest lookup + detail`, `Free JSON API`) supplied as full 3rd-column replacements recording the verified Wave 7 delivery while keeping the honest remaining-depth and endpoint-breadth qualifiers.

## Gate checks (OPEN, MID-RUN, CLOSE — all MATCH)

Target = `2fe7d5c76c704d823f04972660bd59cd0b67a765a120457b9d7936e9bc1138f8` (`2fe7d5c feat(records,apiv1): W7-A quest rewards & NPC quests given/turn-ins + API parity (#309)`). All checks ran `check-sha.sh 2fe7d5c76c704d823f04972660bd59cd0b67a765a120457b9d7936e9bc1138f8` (explicit target, never bare).

| Gate | Time (UTC) | `check-sha.sh` verdict | `/home/ian/notthott-serve/deploy.commit` | Public `/api/v1/manifest` `code.sha` | Local `127.0.0.1:8123` `code.sha` |
|---|---|---|---|---|---|
| OPEN | `~2026-12-26T16:55Z` (immediately after card claim at `2026-12-26T16:54:56Z`, before first DB/page probes) | `MATCH` (exit 0) | exact target | exact target | exact target |
| MID-RUN | `2026-12-26T16:57:23Z` (after SQL + HTML/API parity probes, before Chromium/impeccable) | `MATCH` (exit 0) | exact target | exact target | exact target |
| CLOSE | `2026-12-26T17:01:04Z` (after Chromium, worktree tests and cleanup) | `MATCH` (exit 0, re-verified exact) | `2fe7d5c76c704d823f04972660bd59cd0b67a765a120457b9d7936e9bc1138f8` | exact target | exact target |

All three `check-sha.sh` header blocks were identical:

```text
deployed_sha   2fe7d5c76c704d823f04972660bd59cd0b67a765a120457b9d7936e9bc1138f8
target_sha     2fe7d5c76c704d823f04972660bd59cd0b67a765a120457b9d7936e9bc1138f8
manifest_code  2fe7d5c76c704d823f04972660bd59cd0b67a765a120457b9d7936e9bc1138f8
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

**Operator deploy-pin note (mid-run out-of-band):** orchestrator merged docs/recipes-only `PR #310` (`6d5bac938d41f9a99d26c86cd13a7c5042e195eea41c30ed4a135ee5ef9fa891`) to `origin/main` **without running `deploy.sh`**. Live `deploy.commit` and `code.sha` stayed pinned at `2fe7d5c…` and all explicit-target `check-sha.sh` runs returned `MATCH`. Bare `check-sha.sh` (defaulting to `origin/main`) was never relied on.

Data provenance from `/api/v1/manifest` (public and loopback identical): `build.version` `1.60.1.71619`, `build.build_key` `2544a6cbf19971cf97258bcc87b3285c`, `build.source` `statement-model`, `locale` `enUS`, `export.statement_count` `713466` (`export.exported_at` **not exposed** by manifest), `release.id` `v2026.12.3`, `release.matches_served` `true`, `hotfix.status` `not_recorded` (`dbcache_sha256` `null`). Independent SQL ground truth: read-only `psql` (`SET default_transaction_read_only=on`) on `dbname=oracle_v2_2b1030a5 user=notthott host=/var/run/postgresql`, reading winning `public.v_field_provenance` rows (verified 0 duplicate `(entity_id, property)` reward rows in the quest sample) and `public.entities` for link-target existence, replicating the page's own winning-layer source.

## 1. W7-1 Quest Rewards section and `fields.quest_rewards`

### Money lines (SQL-exact strings, `data-money-kind` and commas)
SQL holds **1,751** quest `money` rows (`v_field_provenance`, layer `world:eglink`): positive min/max (numeric) and negative values from `-300` up to `-1500000` copper; **0 literal `money = 0` rows exist in SQL** (`statements` and `v_field_provenance` both checked). Negative values in corpus are multiples of 100 copper (silver remainders like `-300` = 3 silver and `-3000` = 30 silver tested; copper remainders like `13419` = 1 gold, 34 silver, 19 copper tested on positive money). Positive money ≥ 1,000,000 copper does not exist in SQL (max negative is `1,500,000`, so comma formatting on ≥1,000,000 copper was tested via `97175` → `(1,500,000 copper)` and via `95296` → `(1,000 copper)`).

| Quest ID | SQL `money` (copper) | Live HTML `money_text` == API `money_text` | `data-money-kind` | Result |
|---|---:|---|---|---|
| **8906** | `-200000` | **`Turn-in cost: 20 gold (200,000 copper)`** | `cost` | PASS (independent SQL + browser + API) |
| 97175 | `-1500000` | `Turn-in cost: 150 gold (1,500,000 copper)` | `cost` | PASS (≥1M comma check) |
| 9121 | `-600000` | `Turn-in cost: 60 gold (600,000 copper)` | `cost` | PASS |
| 2945 | `-300` | `Turn-in cost: 3 silver (300 copper)` | `cost` | PASS (silver-only remainder) |
| 2948 | `-3000` | `Turn-in cost: 30 silver (3,000 copper)` | `cost` | PASS (thousands separator on 3,000) |
| 95296 | `-1000` | `Turn-in cost: 10 silver (1,000 copper)` | `cost` | PASS |
| **10** | `6600` | **`Money reward: 66 silver`** (no negative sign) | `reward` | PASS |
| 1125 | `13419` | `Money reward: 1 gold, 34 silver, 19 copper` | `reward` | PASS (mixed gold/silver/copper) |
| 123 | `85` | `Money reward: 85 copper` | `reward` | PASS (copper-only positive) |

Zero/absent money: quests `1` and `100` (and `101`, `102`, `1218`, `1370` where SQL `money` row is absent) emitted **0** money `<div>` (`data-reward-money` absent, `money_text == ""` in API) — **no bogus `Money reward: 0`** anywhere. Quests `1` and `100` have zero structured reward rows of any kind and render the honest note **`No structured rewards recorded in held layers.`** (visually verified in Chromium; clean card, 0 links).

### Item, choice, reputation and API parity sample (19 quests, 0 errors)
All 19 quests checked live HTML `<li>` text and `data-label` (HTML-unescaped) **byte-equal** to `/api/v1/quests/<id>` `fields.quest_rewards` `label` values, ordered identically, with `received`/`choices`/`reputation` array lengths and IDs/counts/faction amounts matching SQL, and `layers` consistent (HTML `Sources:` caption lists each contributing property+layer; API `layers` is sorted set of the same layers):

- **Fixed `You receive`:** `8906` (`[Beastmaster's Bindings]` ×1), `1218` (`count: 20` → `× 20` suffix exact).
- **Choice-only `Choose one`:** `102` (2 choices: `kind: "choice"` items from SQL `world:polestar`, both in `Choose one` and 0 in `You receive`), `1370` (3 choices, `count: 200` → `× 200` preserved, plus 2 rep rows).
- **Mixed fixed + choice:** `103` → SQL has 2 `item` (`955`, `1180`) and 2 `choice` (`118` count 3, `2455` count 3) — live groups exact: `You receive` = `[Scroll of Intellect]`, `[Scroll of Stamina]`; `Choose one` = `[Minor Healing Potion] × 3`, `[Minor Mana Potion] × 3`; `Money reward: 6 silver`. Visually inspected screenshot clean.
- **Fractional reputation preserved:** `1001` renders and returns API labels **`+37.5 [Ironforge]`**, `+150 [Gnomeregan Exiles]`, `+37.5 [Darnassus]`, `+37.5 [Stormwind]`, `+37.5 [Alliance]` (amount `37.5` float in JSON, `+37.5` prefix in HTML, links to real `/factions/...` pages); `1007` (`18.75` amounts), `1000` (rep-only, `2.5` amounts), and `/quests/5` (`+6.25 [Ironforge]` … `+25 [Stormwind]`, API `quest_rewards` parity verified) also exact.
- **Link targets:** all reward item/faction links generated only where the ID exists in `public.entities` (33 distinct `/items/...` and `/factions/...` links on sample checked via HTTP — **all 200**, 0 404s). Corpus-wide check confirmed every `item_rewards` item ID and `reputation_rewards` faction ID currently present in SQL exists in `public.entities`, so the unlinked `Item #id` / `Faction #id` fallback is never needed on live corpus (not a defect; defensive code path).
- **Scoping and OpenAPI:** native verifier confirmed `item` API carries no quest reward fields, `npc` API carries no `quest_rewards`, and `quest` API carries no `npc_quests` (all PASS). Live `/api/v1/openapi.json` (278,965 bytes) contains `quest_rewards` (4 references) and `npc_quests` (2 references).
- **Separation from upstream `kind` recipe question:** this pass verified **renderer mapping parity against SQL** (`kind == "choice"` → `Choose one`, non-choice → `You receive`) at **100% agreement across all sampled entries**. Whether the upstream SQL recipe's `kind` label itself matches external Wowhead pages is explicitly out of scope here and left to card `t_58f98a7e` (not conflated as a renderer/parity bug).

## 2. W7-2 NPC `Quests given & turn-ins` and `fields.npc_quests`

10 NPCs sampled via SQL (`givers`/`finishers` JSONB containment on `v_field_provenance`, distinct numeric quest IDs sorted ascending per property, cap 50 per group, titles from SQL `title`). Max single-group count in the entire corpus is 38 finishers / 37 givers (so the 50-per-group cap is never reached on held data, though total links reach 74):

| NPC ID | Name | SQL given (total) | SQL finished (total) | Count text on page (verbatim) | API totals == SQL | Ordered IDs & titles HTML == API == SQL | Empty state |
|---|---|---:|---:|---|---|---|---|
| 15350 | Horde Warbringer | 37 | 37 | `Showing 37 of 37 quests given` / `Showing 37 of 37 turn-in quests` | yes | exact (0 errs) | n/a |
| 15351 | Alliance Brigadier General | 37 | 37 | same shape 37/37 both | yes | exact | n/a |
| 230317 | Mokvar | 30 | 38 | `Showing 30 of 30 quests given` / `Showing 38 of 38 turn-in quests` | yes | exact | n/a |
| 15192 | Anachronos | 26 | 32 | 26/26 and 32/32 | yes | exact | n/a |
| 288 | Jitters | 2 | 3 | `Showing 2 of 2 quests given` / `Showing 3 of 3 turn-in quests` | yes | exact (`[Jitters' Growling Gut]` etc.) | n/a |
| 8931 | Innkeeper Heather | 0 | 0 | none (no `Showing 0 of 0` noise) | yes (`0`, `0`) | `[]` == `[]` | clean notes both |
| 66 | Tharynn Bouden | 0 | 0 | none | yes | `[]` == `[]` | clean notes both |
| 3 | Flesh Eater | 0 | 0 | none | yes | `[]` == `[]` | clean notes both |
| 1213 | Godric Rothgar | 0 | 0 | none | yes | `[]` == `[]` | clean notes both |
| 2671 | Mechanical Squirrel | 0 | 0 | none | yes | `[]` == `[]` | clean notes both |

- **Zero-quest empty state (verified on 5 NPCs and visually on `/npcs/8931`):** HTTP 200, section present, both subheadings `Quests given` and `Quest turn-ins` present, each followed by plain `<p>` text `No quests in held layers record this NPC as a quest giver.` / `No quests in held layers record this NPC as a quest finisher.` **0 `<ul>` lists, 0 broken/empty `<table>` elements, 0 links**, clean layout with surrounding Locations and 3D-model cards unaffected.
- **Link integrity:** **153 distinct `/quests/<id>` links** across the 10 sample NPCs. SQL existence checked for **100%** of those 153 quest IDs against `public.entities WHERE kind='quest'` → **0 missing (`sql_missing: []`)**. HTTP GET spot-check across **77** of those links (exceeds ≥40 requirement) on public `https://notthott.weedlun.me` → **77/77 HTTP 200, 0 failures**. Every link label is house-bracketed `[Title]` (checked 100% of labels on sample; 0 unbracketed).
- **Heading/section collision check:** on `/npcs/15350` and `/npcs/288`, `<h2>` headings in order are `Fields & provenance`, `Locations`, `3D model`, `Quests given & turn-ins` — the W7 section is appended last after pre-existing sections, has **no duplicate H2 title anywhere on the page** (`dupH2: []` on all tested pages), and is a single `<section data-section="npc-quests" aria-labelledby="npc-quests-heading">` whose `<h3>` children are `Quests given` and `Quest turn-ins`. NPC pages had **no pre-existing quest-list section**, so **no UX section duplication/collision exists** (the card's hypothetical collision concern checked and ruled out).

## 3. Adversarial UX and real Chromium checks (`Chrome/161.0.8219.4` via CDP on public URL)

Harness: Node v24 native `WebSocket` over Chrome DevTools Protocol against headless Chrome for Testing (`/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome`), isolated `--user-data-dir` per run, `Emulation.setDeviceMetricsOverride({mobile:false})` before navigation, `Page.navigate` waited on matching `location.href` and `document.readyState === 'complete'`, real `Input.dispatchKeyEvent` for Tab and Enter. Browser closed cleanly and temp profile removed (`profile removed: true`). Artifacts saved in task workspace `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_0f03b30f/` (`cdp_probe.js`, `cdp_results.json`, `parity_probe.py`, `parity_results.txt`, `npc_results.txt`).

### Viewport, overflow, heading and error results
Routes tested at both 1440×900 and 390×844 (`mobile:false`): `/quests/8906`, `/quests/103`, `/quests/1001`, `/quests/1`, `/npcs/15350`, `/npcs/288`, `/npcs/8931`, `/quests/5`, `/zones/12?map_layers=services` (9 routes × 2 widths = **18/18 checks**):
- Horizontal overflow: **0/18 overflow** (`scrollWidth = 1425 <= innerWidth = 1440` at desktop; `scrollWidth = 375 <= innerWidth = 390` at mobile `mobile:false`, the 375 reflecting the classic desktop-scrollbar emulation width). Separate `mobile:true` layout-viewport emulation at 390 on `/quests/103` and `/npcs/15350` gave `innerW = 390`, `docScrollW = 390`, `exceeds390 = false` — **no mobile layout-viewport expansion either**.
- `4294967373` sentinel check: **0 occurrences** inside `[data-section="quest-rewards"]` or `[data-section="npc-quests"]` on every tested page (including `/quests/5` and `/npcs/288` — `/npcs/288` is quest 5's giver!). The pre-existing `4294967373` token still exists elsewhere in `/quests/5`'s pre-existing field drawer (`raw races 4294967373 anywhere on /quests/5: True`), confirming our section-scoped probe was not trivially satisfied by its absence from the page. Not a Wave 7 defect.
- Heading hierarchy: `h1` → page-level `h2` sections (`Rewards` / `Quests given & turn-ins` are `h2`) → subgroup `h3` (`You receive`, `Choose one`, `Reputation rewards` / `Quests given`, `Quest turn-ins`), `aria-labelledby` pointing to real heading IDs. `dupH2 = []` on all 18 runs.
- Errors: **0 `Runtime.exceptionThrown` JS exceptions and 0 `console.error` calls** across the entire Chromium session.

### Interactive tabs/filters and keyboard navigation / focus
- **Tabs/filters on Rewards:** none exist (`button,[role="tab"],select,input` count inside Rewards and NPC quests sections = **0** on all pages). Rewards are pure server-rendered `<ul>` lists — no client-side tab state to break or dead switches. Screenshot review confirms clean typography (`RECEIVED`/`You receive` and `Choose one` clearly separated, `Sources: item_rewards world:polestar · money world:eglink` provenance caption muted below).
- **Keyboard focus on `/quests/103`:** after focusing the first reward link and sending **real Tab key events**, focus stepped cleanly through consecutive reward anchors (`/items/1180` `[Scroll of Stamina]` → `/items/118` `[Minor Healing Potion]` → `/items/2455` `[Minor Mana Potion]`) with computed `outline: solid 2px` (visible focus ring via `:focus-visible`). Initial programmatic `.focus()` reported `outline: none 3px` before keyboard modality — expected CSS `:focus-visible` behavior, confirmed working once real Tab input arrived.
- **Enter activation:** pressing real Enter on focused reward link `/items/955` navigated the browser to `https://notthott.weedlun.me/items/955` with `<h1>` `Scroll of Intellect` and `<title>` `Scroll of Intellect — Notthott` (page load succeeded, not a dead `javascript:` link). On `/npcs/288`, focusing first NPC quest link focused `/quests/5` `[Jitters' Growling Gut]` cleanly.

### Visually inspected screenshots (task workspace)
- `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_0f03b30f/qa68__quests_103_1440.png` — `You receive` (2 items), `Choose one` (`× 3` quantities), `Money reward: 6 silver`, `Sources:` line, sitting below Chain checklist; zero overlap/clipping.
- `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_0f03b30f/qa68__quests_8906_390.png` — mobile 390 `Turn-in cost: 20 gold (200,000 copper)` fits on one line inside card border; item link and caption legible, no horizontal clip.
- `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_0f03b30f/qa68__npcs_15350_1440.png` — 37 given rows + `Showing 37 of 37 quests given` + `Quest turn-ins` heading; readable, aligned, house-bracketed links.
- `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_0f03b30f/qa68__npcs_8931_1440.png` — zero-quest clean two-paragraph empty state below `3D model` card (plus 390 variant `qa68__npcs_8931_390.png` captured).

## 4. Cross-wave regression spot-check on `2fe7d5c…`

Verified route names against route table (`head/internal/surfaces/releases/releases.go` serves `/data-releases`, `/data-releases/cookbook`, `/data-releases/{id}`; there is no `/build-changelog` route — Build changelog surface lives at `/diff?mode=build`):

| Surface | HTTP | Intact checks on public URL / Chromium |
|---|---:|---|
| `/quests/5` | 200 | `data-section` order = `quest-locations`, `quest-steps`, `quest-chain`, `chain-quest-checklist`, `quest-rewards` — chain steps, chain checklist and new Rewards **coexist cleanly**, `dupH2=[]`, Rewards panel has 5 reputation links (`+6.25 [Ironforge]` etc.) and no `4294967373`. |
| `/zones/12?map_layers=services` | 200 | Service pins render (`zone-service-pin` markers and `data-base-r` circles present, 16 service pins per QA-67 baseline preserved — Chromium `overflow=false` at 1440 and 390, 0 JS errors). |
| `/diff?mode=build` | 200 | Loads (449,294 bytes HTML). |
| `/corrections` | 200 | Loads (22,310 bytes). |
| `/corrections?format=json` | 200 | Valid JSON (302 bytes, `count`/`proposals` shape). |
| `/data-releases` (release-changelog route) | 200 | Loads (18,451 bytes); `/data-releases/v2026.12.3` also 200 (27,044 bytes). |

## 5. Repo gates, native script, Method M density, impeccable

- **Exact-SHA worktree tests:** fresh detached worktree `/tmp/wt-qa68/wt` at `2fe7d5c…` — `cd head && go build ./...` **rc 0**; `go test -count=1 ./internal/surfaces/records/... ./internal/surfaces/apiv1/...` → both packages **`ok`**. Worktree removed after (`git worktree list` has 0 `qa68` entries).
- **Wave 7 native verify script (GET-only source-verified before running):** `scripts/verify_quest_rewards_npc_quests.sh` run against both `http://127.0.0.1:8123` and `https://notthott.weedlun.me` → **exit 0, 42 `^PASS` lines, 0 `^FAIL` lines, final `SUMMARY pass=all fail=0`** on each. Also tested item/NPC API scoping and item/faction link HTTP 200s.
- **Method M density budget** (run from worktree `toolkit/` against loopback `http://127.0.0.1:8123` with worktree `density-budget.json`): **exit 0, `ok: true`, `breaches: []`, 13/13 rows `status: ok`**. Notably `/quests/5` reading metric `347` / max `487` (unchanged within regression budget despite Rewards addition) and `/npcs/2671` `status: ok` (0-quest note adds minimal words and remains within budget).
- **Impeccable detector `4.13.20`** (`/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable`, `TMPDIR=/tmp/imp-tmp`), public URLs at both viewports:
  - `/quests/8906` @ 1440: **0 findings**; @ 390: 1 `advisory` `Straggler` on `p.disclaimer.leading-relaxed` (pre-existing global footer, issue #258 — WHITE).
  - `/quests/103` @ 1440: **0 findings**; @ 390: 1 same footer `advisory`.
  - `/npcs/15350` @ 1440: **0 findings**; @ 390: 1 same footer `advisory`.
  - `/quests/5` @ 1440: **0 findings**; @ 390: 1 same footer `advisory`.
  - **Total: 0 non-advisory findings and 0 new Wave 7-introduced findings.** Issue #258 untouched.

## 6. Pragmatism filter (player voice + strict triage)

- **RED (real defect): 0 confirmed.** No renderer/SQL mismatch, no broken turn-in cost math, no bogus zero-money line, no broken quest/NPC link, no section collision, no overflow, no JS error. **0 GitHub issues filed** (no enhancement spam).
- **YELLOW-lite (niche polish observation, NOT filed as a defect — routed as a sweep polish note only):** on battlemaster NPCs like `/npcs/15350` (`Horde Warbringer`) and `/npcs/15351`, the SQL-exact link list renders many **identically titled sibling quest IDs** — e.g. 15+ separate links all reading `[Battle of Warsong Gulch]` in a row (screenshot `qa68__npcs_15350_1440.png` verbatim). Each link points to a distinct, valid quest ID with a verbatim SQL title and the count `Showing 37 of 37 quests given` is honest, so data and parity are 100% correct — but a player scanning that list cannot tell the PvP bracket/side variants apart without clicking. Future polish idea (not a Wave 7 regression, house links correctly render SQL titles): append a disambiguator such as level range or short ID suffix only when sibling rows share the same title. Left unfixed/unfiled per no-enhancement-spam rule.
- **WHITE (discarded grumbling / pre-existing):** pre-existing `races 4294967373` text in `/quests/5`'s older field drawer (outside Rewards; already queued in Go recipe work — mentioned only because `/quests/5` was regression-tested, not filed); pre-existing 390 footer `Straggler` advisory (#258); `/quests/5` JSON link line below sections is standard house layout.

## 7. §4 feature-parity sign-off on exact deployed SHA `2fe7d5c76c704d823f04972660bd59cd0b67a765a120457b9d7936e9bc1138f8`

Baseline 29 verdict cells parsed directly from `2fe7d5c:FEATURES.md` (`FEATURES.md` untouched by QA; all 29 matched QA-67's signed verdicts). Output JSONs validated by reload:
- `FEATURES-SECTION4-EDITS-QA68.json`: exact **29 keys**, every verdict bold `**...**`, **0** `|` characters, **0** `QA-` strings inside verdict cells, all 29 **byte-identical to `2fe7d5c` baseline** (6 `**skip**` rows, `Pets` `**wait-for-data / skip**`, and `Buffs & nerfs` `**wait-for-data**` untouched).
- `FEATURES-SECTION4-EVIDENCE-QA68.json`: **2 keys** (`Quest lookup + detail`, `Free JSON API`) with full 3rd-column replacement strings (**196** and **178** words, single paragraph each, **0** `|` characters, each citing `QA-UX-ROUND-68` and full SHA `2fe7d5c76c704d823f04972660bd59cd0b67a765a120457b9d7936e9bc1138f8`).

### Verdict changes proposed: 0 rows
Wave 7 shipped renderer/API slices that genuinely strengthen `Quest lookup + detail` and `Free JSON API`, but **no row's overall parity criterion is fully satisfied by Wave 7 alone**, so per the strict partial-criterion rule **no verdict flips**:
- `Quest lookup + detail` → stays **`**exists (live); parity needed**`** (Evidence refreshed). New `quest-rewards` + `Turn-in cost` + `Choose one` + fractional rep rewards close a real content slice, but the named remaining gaps from QA-67 still hold: **648 documented QuestieDB-null objective texts** and **ForeverDB per-zone editorial guide prose breadth** (not re-verified as closed; untouched by Wave 7). No open QA-68 RED exists on this row; keeping the qualifier is conservative and consistent.
- `Free JSON API` → stays **`**we already beat on terms; parity needed on breadth**`** (Evidence refreshed). `fields.quest_rewards` and `fields.npc_quests` parity and OpenAPI docs verified, but endpoint count remains **30 paths** vs ForeverDB's ~35 endpoints, and excluded breadth categories (armory, AH, logs/sim, rankings) stay owner-skip exclusions.
- All other 27 rows (including `Quest guides + checklist` `**exists (live); parity needed on guide depth**`, `Reputation` `**exists (live); parity needed on depth**`, `Spell lookup + detail`, `Item lookup + detail`, `Vendors / trainers`, all `skip`/`wait-for-data` rows) → **verdicts unchanged** and existing Evidence left as-is because Wave 7 did not change their criteria.

### Rows left unflipped (explicit list of all 29, since 0 flip)
Flipped: **none.**
Left unchanged (29): `Item lookup + detail`, `Spell lookup + detail`, `Quest lookup + detail` (reason above: 648 null objective texts + guide prose breadth remain), `Zone pages`, `Item sets`, `Interactive maps + pins`, `Dungeons / raids`, `Vendors / trainers`, `Reputation` (row measures `/reputation` standing-rewards depth, not quest reward rep lines), `Pets / mounts / events / titles / consumables`, `Spell tooltip resolution` (raw `$s1` template tokens remain on spell hero), `Item stat filters` (BiS weights unbuilt), `Quest guides + checklist` (no per-step `Show on map` button / guide prose depth still open), `Forever-vs-Classic labels`, `Build changelog` (already `exists (live)`), `Buffs & nerfs` (buff/nerf classification rule unbuilt — `wait-for-data`), `Search` (breadth qualifier), `Ask (natural language)`, `Corrections`, `Free JSON API` (breadth qualifier — reason above), `Embeddable tooltips`, `Open source / self-host`, `Accounts / social / community`, `Ads / affiliate / auction house`, `Companion addon`, `DPS sim / logs / replay / rankings`, `Armory / live / journal`, `LFG / guild tools / recruit`, `News / guides / blue tracker`.

## Deliverables and cleanup verification (all verified on disk)
1. `/home/ian/.hermes/profiles/orchestrator/cache/scratch/QA-UX-ROUND-68-fdb-wave7.md` (this report).
2. `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EDITS-QA68.json` (29 keys, all bold, 0 `|`, 0 `QA-` inside values, identical to baseline verdicts).
3. `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EVIDENCE-QA68.json` (2 keys, full replacement 3rd-column Evidence cells, 0 `|`).

## Player-voice summary
Turn-in costs that finally say `Turn-in cost: 20 gold (200,000 copper)` instead of making me do negative-copper math in my head, and `Money reward: 66 silver` on quest 10, all match SQL down to the comma and silver remainders. Choice vs fixed loot lands in the right bucket on every quest I threw at it, fractional rep numbers like `+37.5` survive without getting rounded to garbage, and NPC quest links didn't hand me a single dead 404 across 77 clicked-checked targets. The empty states on an innkeeper with zero quests are plain and honest instead of a sad empty table. Only nit: battlemasters with fifteen quests all named "Battle of Warsong Gulch" read like a copy-paste wall — worth tagging brackets later, not worth a bug ticket.
