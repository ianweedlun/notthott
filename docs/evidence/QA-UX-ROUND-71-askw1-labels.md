# QA-UX-ROUND-71 — Closure QA on deployed Ask Excellence W1 (`2fabb808`) + omit-empty quest labels (`#318`)

**Date:** 2026-12-26 · **QA:** dwight (read-only closure QA) · **Target:** WoW: Forever (`wowf`), live server `notthott.bot` and loopback origin `127.0.0.1:8123`

**Overall verdict: RED — 1 confirmed RED class (non-advisory `impeccable` `tiny-text` gate failure on four new W1 Ask provenance `<p>` captions).** GitHub issue filed: **#319** (`ui-polish` label ONLY — verified no `pilot-issue2pr` label). All other card acceptance checks passed, with exact documented shorthands/edge behaviors and non-blocking phrasing gaps separated below (Sections B.1-note, B.5-note and Coverage Notes — **0 additional issues filed**).

- **Deploy-SHA gate:** explicit `bash /home/ian/notthott-serve/check-sha.sh 2fabb808efaddc7c06774e1f88d49c806453b4370b4c7b38eea50d7f8950085c` returned `verdict MATCH` at **both open and close**. Live process never restarted during the round (PID `2552056`, started `2026-12-26 14:01:25 EST`).
- **Traceability:** deployed SHA = target SHA = manifest `code.sha` = `2fabb808efaddc7c06774e1f88d49c806453b4370b4c7b38eea50d7f8950085c`; site build `1.60.1.71619`, `build_key` `2544a6cbf19971cf97258bcc87b3285c`; locale `enUS`; release `v2026.12.5` (`created_at` `2026-12-26T18:30:01Z`, `matches_served: true`, `mismatched: []`); export `statement_count` = `713,724` (manifest `export.exported_at` / record `exported_at` is `null` / not exposed on this payload, unchanged from QA-70).

## Gate header blocks (verbatim)

OPEN:
```text
deployed_sha   2fabb808efaddc7c06774e1f88d49c806453b4370b4c7b38eea50d7f8950085c
target_sha     2fabb808efaddc7c06774e1f88d49c806453b4370b4c7b38eea50d7f8950085c
manifest_code  2fabb808efaddc7c06774e1f88d49c806453b4370b4c7b38eea50d7f8950085c
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

CLOSE:
```text
deployed_sha   2fabb808efaddc7c06774e1f88d49c806453b4370b4c7b38eea50d7f8950085c
target_sha     2fabb808efaddc7c06774e1f88d49c806453b4370b4c7b38eea50d7f8950085c
manifest_code  2fabb808efaddc7c06774e1f88d49c806453b4370b4c7b38eea50d7f8950085c
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

(`check-sha.sh` probes `https://notthott.weedlun.me` internally; QA additionally probed `https://notthott.bot` directly with browser User-Agent `Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0 Safari/537.36` — all non-WAF HTML/JSON GETs returned HTTP **200**, and `https://notthott.bot/api/v1/manifest` had `code.sha` = target at open and close.)

---

## 0. Served DB, running process DSN, counts, reprohash & release coherence — PASS (open & close)

| Fact | Measured | Result |
|---|---|---|
| `deploy.commit` (open & close) | `2fabb808efaddc7c06774e1f88d49c806453b4370b4c7b38eea50d7f8950085c` | PASS |
| `systemctl --user show notthott-go.service -p ExecStart` & `/proc/2552056/cmdline` | `--dsn dbname=oracle_v2_v151_84888808 user=notthott host=/var/run/postgresql` (last ExecStart = running process cmdline) | PASS |
| Table counts (`SET default_transaction_read_only=on`) | `statements` = **713,724**, `qualifiers` = **5,681**, `entities` = **171,833** | PASS |
| `/home/ian/notthott-serve/canon-reprohash` | `84888808a69503dc2f8a27ec1e976bcdcd7a146b2c5d820338095d3f8179ff12` | PASS |
| Live read-only `/home/ian/notthott-serve/go-bin/notthott-go reprohash --dsn "dbname=oracle_v2_v151_84888808 user=notthott host=/var/run/postgresql"` (binary `--help` confirmed `reprohash` support first; no temp worktree needed or created) | `reprohash` = **`84888808a69503dc2f8a27ec1e976bcdcd7a146b2c5d820338095d3f8179ff12`** (open & close) | PASS |
| Manifest `release` block (loopback + public, open & close) | `id` `v2026.12.5`, `matches_served == true`, `mismatched == []` | PASS |
| Rollback DBs (`count(*) FROM statements`, read-only `SET default_transaction_read_only=on`) | `oracle_v2_v15_afcce807` = **713,601**; `oracle_v2_2b1030a5` = **713,466** | PASS |
| Loopback ↔ public parity | 6/6 sampled HTML pages **byte-identical** after removing Cloudflare's single `beacon.min.js` `<script>` tag (+367 bytes/page; verified via opcode diff = only that one script insertion before `</body>`). 6/6 sampled `/api/v1/*` JSON payloads **byte-identical**; all non-403 JSON responses checked across hosts matched. | PASS |

---

## 1. RED-1 (confirmed, `ui-polish`, issue #319) — NEW non-advisory `impeccable` `tiny-text` warnings on 4 W1 Ask provenance `<p>` captions

### Why this blocks GREEN
Card acceptance gate: *"triage any NEW non-advisory finding on changed templates as RED (pre-existing advisories recorded, non-blocking)"*. `AGENTS.md` House UI conventions: *"`impeccable` detector clean at 1440×900 and 390×844 … are gates on every UI change."*

### Exact measurements on card's 6 required URLs (loopback `http://127.0.0.1:8123`, `~/.hermes/skills/creative/impeccable/scripts/impeccable detect <url> --json --viewport <vp>` with `TMPDIR=/tmp/imp-tmp`)

| URL | 1440×900 non-advisory / advisory | 390×844 non-advisory / advisory | Detector exit codes |
|---|---|---|---|
| `/ask` | **0 / 0** | **0 / 1** (`straggler` advisory: footer `countries.`) | 0 / 0 |
| `/ask?q=What+is+the+mana+cost+of+Frostbolt%3F` | **0 / 0** | **0 / 1** (`straggler` advisory: `countries.`) | 0 / 0 |
| `/ask?q=What+level+is+Westfall%3F` | **1 / 0** — **`tiny-text` (`severity: warning`, `advisory` not set)** | **1 / 1** — **`tiny-text` warning** + `straggler` advisory | **2 / 2** |
| `/ask?q=What+are+the+rewards+for+quest+8906%3F` | **1 / 0** — **`tiny-text` warning** | **1 / 2** — **`tiny-text` warning** + 2 `straggler` advisories (`(1.60.1.71619)` on source caption & `countries.`) | **2 / 2** |
| `/quests/5` | **0 / 0** | **0 / 1** (`straggler` advisory: `countries.`) | 0 / 0 |
| `/quests/1470` | **0 / 0** | **0 / 1** (`straggler` advisory: `countries.`) | 0 / 0 |

Totals on the required 6-URL matrix: **4 non-advisory `tiny-text` findings** (2 routes × 2 viewports) and **7 advisory-only `straggler` notices** (all at 390×844, WHITE / pre-existing footer & provenance wrapping — no ticket).

### Class bound (fix once, not per symptom)
Detector finding object (`selector` escaped in JSON): `antipattern: "tiny-text"`, `severity: "warning"`, `snippet: "11px body text"`, `selector: "p.text-\\[11px\\].font-mono"`. Rendered HTML examples:
- `<p class="text-[11px] font-mono text-base-content/60">Layer: oracle:zone_levels (1.60.1.71619)</p>` (`Westfall`)
- `<p class="text-[11px] font-mono text-base-content/60">Reward sources: world:eglink (1.60.1.71542), world:questie (1.60.1.69893), client (1.60.1.71619)</p>` (`8906`)

All four sites live in **`head/internal/surfaces/ask/ask_view_html.go`** at deployed `2fabb808`:
1. **Line 1149** — `Reward sources: …` (`quest.rewards`; also spot-checked `Jitters` view family)
2. **Line 1200** — `Money source layer: …` (`quest.money`; extra detector run on `How+much+gold+does+An+Earnest+Proposition+cost%3F` at 1440×900 → 1 `tiny-text` warning, exit 2)
3. **Line 1224** — `Layer: …` (`zone.level`; Westfall above)
4. **Line 1295** — `Quest relation source: …` (`npc.quests_given`; extra detector run on `What+quests+does+Marshal+McBride+give%3F` at 1440×900 → 1 `tiny-text` warning, exit 2)

**Newness verified on deployed tree:** `git show 3f5cdb3:head/internal/surfaces/ask/ask_view_html.go` has **0** matches for `<p class="text-[11px] font-mono text-base-content/60">`; `git log -S` attributes all four lines to **`3838c85` (PR #317 Ask Excellence Wave 1)**. (Inline `<span>` 11px badges/IDs did not trigger `tiny-text` — only these `<p>` body captions did.)

**Fix routing:** code / template polish (`ask_view_html.go` `<p>` caption class `text-[11px]` → `text-xs` (12px) or `text-sm` (14px) on all four lines). Issue **#319** filed with label `ui-polish` only; re-verification requires `check-sha.sh <new-sha>` MATCH and `0` non-advisory findings on all four views at both widths.

---

## A. PR #318 — Omit zero-mask Classes/Races rows on quest detail HTML — PASS (0 failures across 62 quest-page checks)

**Sample construction from SQL `v_field_provenance` (`SET default_transaction_read_only=on`):**
- **12 both-zero-mask quests** (`classes=0` and `races=0`): `10, 82, 103, 104, 110, 113, 136, 138, 139, 140, 152, 185`.
- **8 non-zero `classes` quests** spanning masks `1`, `256`, `1024`: `78134` (mask `1` → `Warrior`), `1805` (`256` → `Warlock`), `397` (`256` → `Warlock`), `1470` (`256` → `Warlock`), `98739` (`1024` → `Druid`), `26` (`1024` → `Druid`), plus 2 more from the `1/256/1024` pool.
- **8 non-zero `races` quests** (`1, 2, 5, 6, 7, 8, 9, 11` — varied masks `4294967373`, `8589934770`, etc.).
- **Explicitly required IDs included:** `/quests/5`, `/quests/1470`, `/quests/8266` (deduped union = **31 distinct quests**).

**Per-row oracle executed on EVERY sampled quest on BOTH `http://127.0.0.1:8123` AND `https://notthott.bot`** (SQL `v_field_provenance` value × API `/api/v1/quests/<id>` × `<tr data-field>` outside `<details>` blocks after regex stripping all nested `<details>…</details>`):
- When SQL `classes` == `0`: `tr[data-field="classes"]` count = **0**, `<th>Classes</th>` count = **0**, string `empty — present, no text` / `empty - present, no text` absent from non-drawer DOM, and no raw `0` class list. Same for `Races` when SQL `races` == `0` (e.g. quest `78134` has `races=0` and `Races` row omitted).
- When SQL mask non-zero: row IS present and visible value cell text == API `fields.classes_text` / `fields.races_text` exactly, with no raw integer mask leaked. Examples:
  - `/quests/5`: `Classes` row omitted; `Races` cell = **`Human, Dwarf, Night Elf, Gnome`** (`classes_text` API value `None`/omitted, `races_text` exact).
  - `/quests/1470`: `Classes` = **`Warlock`** (`classes_text` `"Warlock"`), `Races` = **`Orc, Undead, Troll`**.
  - `/quests/8266`: `Classes` omitted (`classes=0`), `Races` = **`Orc, Undead, Tauren, Troll`**.
  - `/quests/1805`: `Classes` = `Warlock`, `Races` = `Orc, Undead, Troll` — **negative control (R55 over-omission class) passes**: 8/8 non-zero class quests on both hosts kept their `Classes` row.
- **Result: 0 failures (31 quests × 2 hosts = 62 HTML pages + 31 API payloads).**

**Quest 5 API & provenance honesty (both loopback & public API verified identical):**
- `/api/v1/quests/5` `fields.races_text == "Human, Dwarf, Night Elf, Gnome"`, `fields.classes == 0`, `classes_text` key **absent** (`.get()` → `None`).
- Raw per-row provenance is **not** stripped from the API or statements: API `provenance.classes` = `{"layer": "world:polestar", "build": "1.60.1.71346", "locale": "enUS", "source": "world:polestar", "status": "available"}`; SQL `v_field_provenance` quest `5` `classes` row = `layer world:polestar`, `target_build 1.60.1.71346`, **`statement_count = 1`**.
- On HTML, each of the **15 remaining visible field rows** retains its intact `<details class="prov-drawer">` drawer (`summary` layer label + `rank:` / `layer:` / `source:` / `build:` / raw lines; 15 `<details>` elements on `/quests/5`). Because PR #318 omits the `classes` row from the visible table/DOM entirely, the per-row HTML drawer for `classes` moves with that omitted row; orchestrator-approved evidence record `docs/evidence/FRIEND-LABELS-OMIT-EMPTY-2026-12-26.md` explicitly states *"API JSON … untouched; full per-row provenance stays in `/api/v1` and statements (orchestrator-approved)"*. Documented here precisely so no reviewer mistakes the omitted row's colocated drawer for a stripped drawer elsewhere. Other `"empty"` properties (e.g. `givers`/`finishers` on other quests) still keep their honest placeholder per code diff (`f.Status == "empty"` guard scoped to `classes`/`races`).

---

## B. PR #317 — Ask Excellence Wave 1

All targeted queries were exercised on **both** `http://127.0.0.1:8123` and `https://notthott.bot` as **JSON `/api/v1/ask?q=…`** and **HTML `/ask?q=…`**. `AskResult` validation against deployed `head/internal/surfaces/apiv1/openapi.json` (`#/components/schemas/AskResult`, `openapi` 3.1.0, Draft 2020-12 via `jsonschema` 4.26.0): **49/49 application-returned JSON envelopes validated, 0 schema errors** (37 saved target-query envelopes re-validated offline + 12 demo-chip API envelopes validated inline; the only non-JSON response was the public edge WAF 403 on the XSS probe — see B.7).

### B.1 Quest rewards & turn-in cost parity — PASS on pinned forms (+ non-blocking phrasing notes)
- **`What are the rewards for quest 8906?`** (both hosts):
  - JSON `intent: "quest.rewards"`, `status: "answered"`, `main: "Rewards for An Earnest Proposition: Beastmaster's Bindings; Turn-in cost: 20 gold (200,000 copper)"`.
  - HTML `#ask-result` has `<a href="/items/22011" data-notthott="item:22011">[Beastmaster's Bindings]</a>` and icon `/icons/132616.png` (`icon_id` `132616` > 0, row `count: null` → no fabricated `×` suffix).
  - Cross-checks: SQL `v_field_provenance` `money` = **`-200000`**; `/quests/8906` record page renders **`Turn-in cost: 20 gold (200,000 copper)`** (`money_text` in API also exact). Negative money is **never** called a reward (`Money reward: 20 gold` absent in `main`/`body`/HTML).
- **Quest 5 data truth cross-check:** SQL `v_field_provenance` for quest `5` has **0** rows for `item_rewards` and **0** rows for `money` (raw `statements` across all layers also **0** rows for both; only `reputation_rewards` — 1 winning row from `world:questie`, `target_build 1.60.1.69893`, and 2 raw statements incl. conflict). API `quest_rewards.received: []`, `choices: []`, `money_text: ""`.
- **`Rewards for Jitters' Growling Gut`** (both hosts): `status: "answered"`, `intent: "quest.rewards"`. Renders exactly **5 distinct `/factions/<id>` links** — `/factions/47` `+6.25 [Ironforge]`, `/factions/54` `+6.25 [Gnomeregan Exiles]`, `/factions/69` `+6.25 [Darnassus]`, `/factions/72` `+25 [Stormwind]`, `/factions/469` `+6.25 [Alliance]` — matching SQL `reputation_rewards` JSON and `/api/v1/quests/5` `quest_rewards.reputation` 5/5 on faction id and amount. **Zero `/items/` links** in the answer container. `body` explicitly states *"No item rewards are recorded for this quest in the held layers (absent, not guessed)… No money reward or turn-in cost is recorded in held layers either."*
- Unpinned variants (`What do I get from Jitters' Growling Gut?` and suffix-order `Jitters' Growling Gut rewards`) fall to `item.fact` `not_found` — recorded in **Coverage notes** below, NOT counted as REDs (see rationale there).

### B.2 Costs — PASS
- `Cost of quest 8906` → `intent: quest.money`, `status: answered`, `main` / HTML **`Turn-in cost: 20 gold (200,000 copper)`** on both hosts.
- Positive-money quests found via SQL `(value_json#>>'{}')::numeric > 0`:
  - Quest `10` (`money = 6600`, `The Scrimshank Redemption`): `status: partial`, `main: "No turn-in cost recorded (money reward: 66 silver)"`, `body` *"pays 66 silver as a completion money reward rather than requiring a turn-in payment"*.
  - Quest `1001` (`money = 1000`, `Buzzbox 411`): `status: partial`, `main: "No turn-in cost recorded (money reward: 10 silver)"`.
  - Neither mislabels positive money as `Turn-in cost` (`Turn-in cost` appears only inside the negated phrase `No turn-in cost recorded` — checked full combined text semantics).

### B.3 Zone level fallback — PASS
- `What level is Westfall?` → `intent: zone.level`, `status: answered`, `main` and HTML **`Westfall: levels 9–18`**. SQL zone `40` `level_range` = `min 9, max 18, rules_version "1.5.1", method anchor_forever` (`layer oracle:zone_levels`), matching `/api/v1/zones/40`. HTML links `href="/zones/40"` with text `[Westfall]` and **no `data-notthott`** attribute (verified anchor tags and in Chromium).
- `What level is Deadmines?` → `intent: dungeon.level`, `Deadmines: level 17–26` unchanged.
- `What level is NPC Jitters?` → `intent: npc.fact`, `Level 25` unchanged.

### B.4 NPC quests given — PASS (counts verified against 3 independent sources)
`What quests does Marshal McBride give?` (both hosts):
- JSON `intent: "npc.quests_given"`, `status: "answered"`, `main` = **`Marshal McBride gives 13 quests`**.
- Count oracle — **13 across all three sources**:
  1. `/api/v1/npcs/197` `fields.npc_quests.given` list length = **13**, `given_total` = **13**.
  2. `/npcs/197` record page `<ul data-npc-quests-list="given">` renders 13 `[Title]` quest links with caption **`Showing 13 of 13 quests given`**.
  3. SQL `v_field_provenance` `kind='quest' property='givers'` rows containing `{"id":197,"kind":"npc"}` via `jsonb_array_elements` = **13** (matches W7-A `npc.quests` source).
- Ask HTML renders **13 given quest links** + **5 turn-in quest links** (`Showing 13 of 13 quests given` and `Showing 5 of 5 turn-in quests` captions, consistent with `given_total 13` / `finished_total 5` on API). All **18** `/quests/<id>` anchors carry `data-notthott="quest:<id>"` and `[Name]` brackets; section headings are `<h2>` under page `<h1>`.
- **0-given NPC control:** NPC `3` (`Flesh Eater`, API `given_total: 0`) — `What quests does Flesh Eater give?` → `status: partial`, `intent: npc.quests_given`, `reason: npc_quests_none_recorded`, `main: "No quests given recorded for Flesh Eater"`, never `quest_not_found` (verified loopback; routing/branch identical on public for `npc.quests_given`).

### B.5 Spell disambiguation & `$` scope — PASS (with fixture-vs-live note on spell 2)
- `What is the mana cost of Frostbolt?`:
  - JSON `intent: "spell.fact"`, `status: "ambiguous"`, `main: "59 possible matches"` (frozen `apiv1` contract — **not** a defect), `len(candidates) == 59`, **`candidates[0].id == 116`**.
  - HTML `#ask-result` headline names **`Frostbolt — 59 possible matches; Rank 1 (#116) costs 25 Mana`**, shows `25 Mana`, links `[Frostbolt]` with `data-notthott="spell:116"`. All 59 candidate `<img>` elements exist in SSR DOM (`icon_id` positive); 12/12 initial visible icons loaded with `naturalWidth > 0`; after opening `<details>` and scrolling lazy images into view, **59/59** loaded `naturalWidth > 0` with **0** failed at both 1440 and 390 (see Section B.7).
- `What does spell 21992 do?` → `intent: spell.fact`, raw CSV description retained (`$s2`, `$s1` present) per `ask-eval-09-facts.csv` frozen contract.
- `What is spell 21992?` → `intent: spell.overview`, `main: "Thunderfury (spell #21992)"` — `$`-free.
- **Card-shorthand note (NOT a RED): `What does spell 2 do?`** — On the **live DB**, spell `2` does not exist: `v_field_provenance` has **0** rows for `kind='spell' AND entity_id='2'` and `/api/v1/spells/2` returns **HTTP 404**. Live Ask on both loopback and public therefore returns `status: "not_found"`, `intent: "spell.fact"`, `reason: "spell_not_found"`, `main: "No match in build 1.60.1.71619"` — honest missing-record behavior, not an unresolved-placeholder failure. The card's `(unresolved: $d)` quote comes from `apiv1_contract_test.go:744-758` (`TestAskClaimNamesUnresolvedPlaceholder`), which calls `d.withUnresolvedSpell()` (`apiv1_fixture_test.go:594-596`) to **inject fixture-only `d.spells[2] = spellRecord(2, "Spark", …, "Stuns for $d.", …)`** into a fake store. Live proof that the `(unresolved: $d)` code path itself works on the deployed binary: real spell `56` (`What does spell 56 do?`) returns `main: "Stun — Stuns target for $d. (unresolved: $d), Stunned."`, and spell `65` returns `… (unresolved: $d, $s1)`.

### B.6 Locate partial & link/tooltip contract — PASS
- `Where is Senir Whitebeard?` (both hosts): `status: "partial"`, `intent: "map_locate"`, `reason: "map_pin_not_held"`, `main: "Senir Whitebeard — map pin not held"`. HTML contains `<a … href="/npcs/1252" data-notthott="npc:1252">[Senir Whitebeard]</a>`. (JSON `view` is `null` on this partial — consistent with `AskMapView` doc that `view` is omitted on unplottable partials.)
- `Where is Jitters?` (both hosts): `intent: "map_locate"`, `status: "answered"`, `view.kind: "map"`, `view.mode: "locate"`. HTML has **1 `<svg>`** with **1 pin `<a>`** and **1 pin `<circle>`** — matching `view.total_matching == 1` and `view.layers[0].shown == 1, total == 1`. Pin count is consistent across headline (`1 pin(s)`), body (`1 of 1 pins`), JSON `view` and SVG DOM.
- **Link convention audit (`#ask-result` outside `<details>`):** **0** non-bracketed prose/record links on all 19 tested queries. The **single** record-URL `<a>` lacking literal `[Name]` text across the entire Ask set is the SVG map pin anchor on `Where is Jitters?`:
  - href: `/npcs/288`
  - exact outerHTML: `<a class="locate-pin zone-pin" href="/npcs/288"><title>Jitters</title><circle cx="184.17" cy="376.55" r="20.04" fill="#2fbf71" stroke="#101418" stroke-width="5.01"/></a>`
  - Classification: **NOT a template bug** — it is the SVG `<circle>` map-pin `<a>` (with `<title>Jitters</title>`) whose exact tag structure is pinned by `map_art_test.go` and explicitly exempted in `ASK-EXCELLENCE-W1-2026-12-26.md` §2 ("SVG map pin anchors also keep their existing exact tags per `map_art_test.go`"). Reported verbatim per card instruction so the orchestrator sees exact markup.

### B.7 Demo chips, XSS, headings, tooltips, JS-off, Chromium & Impeccable

**6 demo chips on `/ask` (href attributes extracted from HTML and followed verbatim on BOTH hosts):**

| # | Actual verbatim `href` on `/ask` | Question decoded | JSON outcome (loopback & public identical) | HTML outcome |
|---|---|---|---|---|
| 1 | `/ask?q=What+is+the+mana+cost+of+Frostbolt%3F` | `What is the mana cost of Frostbolt?` | `status: ambiguous`, `intent: spell.fact`, `main: "59 possible matches"` | HTTP 200; Rank 1 `#116` `25 Mana` view + 59 candidates |
| 2 | `/ask?q=How+much+gold+does+An+Earnest+Proposition+cost%3F` | `How much gold does An Earnest Proposition cost?` | `status: answered`, `intent: quest.money`, `main: "Turn-in cost: 20 gold (200,000 copper)"` | HTTP 200; turn-in cost + quest links |
| 3 | `/ask?q=What+are+the+rewards+for+Jitters%27+Growling+Gut%3F` | `What are the rewards for Jitters' Growling Gut?` | `status: answered`, `intent: quest.rewards`, `main: "Rewards for Jitters' Growling Gut: reputation: +6.25 Ironforge"` | HTTP 200; 5 faction links, honest no-item/money note |
| 4 | `/ask?q=What+level+is+Westfall%3F` | `What level is Westfall?` | `status: answered`, `intent: zone.level`, `main: "Westfall: levels 9–18"` | HTTP 200; `[Westfall]` link |
| 5 | `/ask?q=What+quests+does+Marshal+McBride+give%3F` | `What quests does Marshal McBride give?` | `status: answered`, `intent: npc.quests_given`, `main: "Marshal McBride gives 13 quests"` | HTTP 200; 13 + 5 quest links |
| 6 | `/ask?q=Where+is+Jitters%3F` | `Where is Jitters?` | `status: answered`, `intent: map_locate`, `main: "Jitters — 1 pin(s) on Duskwood (UiMap 1431)"` | HTTP 200; SVG map + pin + `[Jitters]` |

**Demo chip verdict: PASS** — 6/6 resolve to good, non-`not_found` answers with expected intents on both hosts (chip #3 uses `What are the rewards for Jitters' Growling Gut?`, NOT the failing bare suffix form). Note: chips on bespoke W1 answers for chips #2/#4/#5 carry the `tiny-text` provenance `<p>` RED-1 recorded above.

**XSS probe `<script>alert(1)</script>` in `q=`:**
- Loopback origin: HTML escapes query as `&lt;script&gt;alert(1)&lt;/script&gt;` (and URL-encoded form in input `value`); **0** occurrences of raw `<script>alert(1)</script>` anywhere in HTML. JSON returns HTTP 200 valid `not_found` `AskResult` (schema-valid) with plain-string escaped echo; no script execution.
- Public `https://notthott.bot`: Cloudflare/openresty edge returns **HTTP 403 `text/html` (`server: cloudflare`, body `<center>403 Forbidden</center>`)** before the request reaches the Go app. No app content is rendered or reflected (zero XSS exposure); edge WAF blocking is defense-in-depth, not a template bug. Recorded transparently so the exact status code is on record.

**Headless Chromium (Playwright, chromium-1254 engine) at 1440×900 and 390×844 (fixed CSS layout viewport, `mobile=False` equivalent context):**
- Tested 5 URLs at both widths: `/ask` home, `Frostbolt` mana, `Westfall` level, `Where is Jitters?` map, `8906` rewards.
- **Heading order:** `firstHeading = 1` (`<h1>Ask</h1>`) on all 10 page/viewport combos, heading levels `1` then `2` only, **0 skipped levels**.
- **Horizontal overflow:** `document.documentElement.scrollWidth` == `window.innerWidth` on **10/10** checks (`1440 == 1440` and `390 == 390`); overflow = `false` everywhere.
- **`/embed/tooltips.js`:** loaded **exactly once** (`scriptCount = 1`) on all 10 checks.
- **Uncaught JS `pageerror`:** **0** on all 10 runs.
- **Hover tooltip on `[Frostbolt]` (`data-notthott="spell:116"`)** (scrolled into view, real `page.mouse.move`):
  - 1440×900: visible in **119 ms** (< 2 s), contains `Frostbolt` + `Rank 1`, right edge **634** (`<= 1440`, left >= 0), `Escape` hides (`hidden: true, display: "none", height: 0`). Screenshot `frostbolt-1440x900-tooltip.png` saved in card scratch.
  - 390×844: visible in **108 ms** (< 2 s), contains `Frostbolt` + `Rank 1`, right edge **378** (`<= 390`, matches W1 doc's `378 <= 390`), `Escape` hides cleanly. Screenshot `frostbolt-390x844-tooltip.png` saved in card scratch.
- **Keyboard Tab (documented §4.4 carry-over re-verified):**
  - 1440px: Tab #31 focuses `spell:116` (`rectTop 577.8`, `scrollY 0`) and tooltip **is visible** (`visibleCount: 1`).
  - 390px: Tab #31 focuses `spell:116` (`rectTop 409.8` after Chromium focus scroll `scrollY: 436`) and tooltip is **hidden** (`visibleCount: 0`) — **exact match** to documented `embed/tooltips.js` scroll-hide carry-over. Focusing an in-viewport `spell:116` link directly at 390px (`focus()`) **does show the tooltip** (verified). **No worse than documented → non-gating, not double-counted as a new RED.**
- **Icons:** 59 candidate `<img>` elements present; 59/59 load `naturalWidth > 0` and 0 fail once `<details>` is opened and lazy images scrolled into view at 390px as well as 1440px (the 56/59 observed right after opening without scrolling was native `loading="lazy"` deferral, not broken images — confirmed `failed: 0` then 59/59 after scroll).

**JS-off (plain HTTP GET, no JS engine):** All HTML assertions throughout Sections A and B were performed with Python `urllib` GETs (no JS execution). Full answer text (`#ask-result` SSR card, candidate list, links, map SVG/table fallback) and record-page field values/drawers are present directly in server-rendered HTML. **PASS.**

**Impeccable detector:** See **RED-1** table in Section 1 for exact per-URL counts and triage (4 non-advisory `tiny-text` on changed templates = RED #1 → issue #319; 7 advisory-only `straggler` notices at 390px = WHITE, pre-existing, no ticket).

---

## C. Rules v1.5.1 non-regression + provenance trust sweep — PASS (0 failures)

All SQL ran with `psql -X -v ON_ERROR_STOP=1` and `SET default_transaction_read_only=on;` against `oracle_v2_v151_84888808`. API/HTML cross-checks run on loopback and public (where stated both, verified identical JSON / equivalent HTML).

| Check | Measured value | Expected | Result |
|---|---|---|---|
| `quest.prereq` non-`world:polestar` winners in `v_field_provenance` | **0** | 0 | PASS |
| `quest.prereq` conflict rows (`statements` `guid ~ ':c[0-9]+$'`) | **77** | 77 | PASS |
| `quest.prereq` empty-array conflicts (`value_json = '[]'`) | **0** | 0 | PASS |
| `quest.prereq` conflict elements with `quest <= 0` | **0** | 0 | PASS |
| `/quests/5` `prereq` `statement_count` (SQL) | **1** | 1 | PASS |
| `/quests/5` Prerequisites row (`tr[data-field="prereq"]`) conflict badge (loopback & public) | **None** (renders `[Raven Hill]` `/quests/163`) | no badge | PASS |
| `npc.subname` conflict rows | **41** | 41 | PASS |
| `npc.subname` orphan conflict rows lacking `conflict_with_layer` qualifier (`qualifiers.guid = statements.guid`) | **0** | 0 | PASS |
| `npc.subname` blank-string winners (`btrim(value_json#>>'{}')=''`) | **0** | 0 | PASS |
| NPC `15078` winner / loser | Winner **`Fishing Extravaganza Prizes`** (`world:eglink`) in SQL, API `fields.subname` & `provenance.subname.layer`, and visible HTML cell; loser `Fishmaster Apprentice` (`world:polestar`) in HTML drawer AND API `conflicts` | EG win / Polestar drawer | PASS |
| NPC `251364` winner / loser | Winner **`Weapon Merchant`** (`world:eglink`) in API/HTML/SQL; loser **`Cloth & Leather Armor`** present in HTML drawer and API `conflicts` | EG win / Polestar loser | PASS |
| NPC `272633` winner / loser | Winner **`Elder Farseer`** (`world:eglink`); loser **`Earthen Ring`** in drawer & API `conflicts` | EG win / Polestar loser | PASS |
| NPC `264508` winner / loser | Winner **`Messenger of the Wild King`** (`world:eglink`); loser `Blackthorne Pact` in drawer & API `conflicts` | EG win / Polestar loser | PASS |
| Quest `8906` money | API `fields.money` = **`-200000`**, `quest_rewards.money_copper` `-200000`, SQL `-200000`, HTML `Turn-in cost: 20 gold (200,000 copper)` | -200000 | PASS |
| `/zones/40` `level_range` | `min: 9`, `max: 18`, **`rules_version: "1.5.1"`** (API top-level `level_range` & field row; HTML `9–18`) | 9-18 / 1.5.1 | PASS |
| Exact `"0 Rage"` `power_cost` count in `statements` | **0** | 0 | PASS |
| `quest.level` non-number `:cN` conflicts | **0** | 0 | PASS |
| `zone` vs `zone_level` `level_range` winner counts | **734** and **734** (`734\|734`) | 734 / 734 | PASS |
| `zone` vs `zone_level` endpoint mismatches & entity-id set difference | **0** mismatches, **0** missing counterpart IDs | 0 | PASS |
| `/api/v1/coverage` machine JSON | HTTP 200 on both hosts, byte-identical, parseable keys `[build, conflict_count, entities, entity_counts, layers, qualifiers, statements]`, `statements: 713724`, `qualifiers`/`conflict_count: 5681`. `head/internal/surfaces/apiv1/` and `surfaces/coverage/` have **zero diff** from `3f5cdb3` to `2fabb808`; `coverage.go` cell status literals remain exclusively `"ok"` (17), `"missing"` (20), `"n-a"` (5) — machine-read status enum unchanged, additive fields only | unchanged | PASS |

### Provenance spot-check (8 fields across item / spell / quest / npc / zone — exceeds 5 required)
For each row below, checked SQL `v_field_provenance.layer` & `target_build` vs (a) `<details>` `<summary>` layer label, (b) drawer `layer:` text, (c) drawer `build:` text, and (d) API `provenance.<prop>` (`layer`, `build`):

| Kind / ID / Property | SQL `layer` | SQL `target_build` | HTML summary layer | HTML drawer `layer:` / `build:` | API `provenance.layer` / `.build` | Result |
|---|---|---|---|---|---|---|
| item `22011` `name` | `client` | `1.60.1.71619` | `client` | `client` / `1.60.1.71619` | `client` / `1.60.1.71619` | MATCH |
| item `22011` `item_level` | `client` | `1.60.1.71619` | `client` | `client` / `1.60.1.71619` | `client` / `1.60.1.71619` | MATCH |
| spell `116` `power_cost` | `client` | `1.60.1.71619` | `client` | `client` / `1.60.1.71619` | `client` / `1.60.1.71619` | MATCH |
| quest `5` `title` | `world:questie` | `1.60.1.69893` | `world:questie` | `world:questie` / `1.60.1.69893` | `world:questie` / `1.60.1.69893` | MATCH |
| quest `5` `level` | `world:eglink` | `1.60.1.71542` | `world:eglink` | `world:eglink` / `1.60.1.71542` | `world:eglink` / `1.60.1.71542` | MATCH |
| npc `197` `name` | `world:questie` | `1.60.1.69893` | `world:questie` | `world:questie` / `1.60.1.69893` | `world:questie` / `1.60.1.69893` | MATCH |
| zone `40` `name` | `client` | `1.60.1.71619` | `client` | `client` / `1.60.1.71619` | `client` / `1.60.1.71619` | MATCH |
| zone `40` `level_range` | `oracle:zone_levels` | `1.60.1.71619` | `oracle:zone_levels` | `oracle:zone_levels` / `1.60.1.71619` | `oracle:zone_levels` / `1.60.1.71619` | MATCH |

**8/8 provenance labels & build pins exact on every surface — no false provenance label, `trustworthy` provenance claim intact.**

---

## Coverage notes for next Ask wave (NON-BLOCKING — 0 issues filed; orchestrator Wave 2 routing scope)

These are deliberately excluded from the Wave 1 RED count per the card's verdict rules (none is a demo chip, frozen CSV row, or documented W1 §1 trigger family):

1. **`What do I get from Jitters' Growling Gut?`** (missing literal word `quest`) → `item.fact` `not_found`, `reason: "item_not_found"`, `main: "No match in build 1.60.1.71619"`. Matches orchestrator's pre-round observation and W1 §1.2 trigger list (`What do I get from/for quest X` requires `quest`). Adding exact quest-title fallback on this specific wrapper (`crossKindQuestTitleFallback` already handles `Tell me about Jitters' Growling Gut` → `quest.overview` cleanly, verified PASS on both hosts) or extending `quest.rewards` to non-ID `What do I get from X` is a clean Wave 2 candidate.
2. **`Jitters' Growling Gut rewards`** (bare `<quest title> rewards` suffix order) → `item.fact` `not_found` (`item_not_found`) on both hosts. Note card §B.1 named this phrase alongside `Rewards for Jitters' Growling Gut`; it is **not** pinned by W1's own design doc §1.2 (triggers: `What are the rewards for/from X`, `Rewards for/of X`, `What do I get from/for quest X`), **not** used by any demo chip (chip #3 is `What are the rewards for Jitters' Growling Gut?`, which passes), and **not** in `scripts/verify_ask_excellence_w1.sh`. Given the card's explicit instruction not to inflate the W1 verdict with unpinned phrasings, this is routed as a coverage note. Wave 2 fix suggestion: strip a trailing ` rewards` when the remaining prefix is an exact quest `title` (guard against colliding item names).
3. **`Where can I find Jitters?`** (unpinned locate wrapper; card specifically named `Where can I find X` as non-blocking) → `item.fact` `not_found` (`item_not_found`) on loopback; `Where is Jitters?` (pinned form) works.
4. **Literal `"NPC <id>"` name wrapper** (`What quests does NPC 100 give?` — card's example fallback string format) → `npc.quests_given` `not_found` (`npc_not_found`, not `quest_not_found`), because `100` is treated as literal name text after stripping nothing or matching `"NPC 100"`; numeric-ID parsing on `npc.quests_given` is not claimed in W1 §1.5. Clean NPC names (`Marshal McBride`, `Flesh Eater`) resolve accurately. Wave 2 may add `NPC <digits>` ID resolution.
5. **Frozen `how do I get <name>` rows** (W1 §4.2): deliberately remain `item.fact` `not_found` to keep 8 frozen `ask-eval-03.csv` rows green (including exact item `Sun Shades`). Documented frozen contract — listed here only as future product-level tension for owner visibility, never a Wave 1 defect.

---

## Read-only discipline & repository cleanliness audit

- SQL: 100% `SELECT` via `psql -X -v ON_ERROR_STOP=1` with `SET default_transaction_read_only=on;` in every session. HTTP: **GET only** (browser User-Agent on `https://notthott.bot`, ~0.22–0.25s pacing + 3s backoff on any 429; 0 rate-limit failures affected results).
- `reprohash` run via prebuilt `/home/ian/notthott-serve/go-bin/notthott-go` binary (read-only compute); **0 temp git worktrees created by QA** (`git worktree list` never gained a QA entry).
- **0 commits, 0 merges, 0 PRs by QA, 0 DB writes, 0 service restarts, 0 `deploy.sh` runs, 0 `deploy.env` edits.**
- Repo status at open and at close is byte-identical:
  - `/home/ian/notthott-serve/deploy`: `?? _qa44-backup/` (pre-existing), HEAD `2fabb808…` throughout.
  - `/home/ian/projects/notthott`: ` M DECISIONS-LOG.md`, `?? .local/`, `?? wt-parent/` (all pre-existing from before round start; `wt-ask-wave2` sibling branch belongs to orchestrator, untouched by QA).
  - Transparency note: one scratch script (`part_a.py`) was briefly written into `/home/ian/notthott-serve/deploy` because a prior shell command had left cwd there; it failed Python syntax parsing on its first invocation and was **deleted immediately** (`rm -f`) before running any tests. `git status --porcelain` confirms zero tracked/untracked residue beyond pre-existing `_qa44-backup/`.
- `/tmp/imp-tmp` was specified by the card command and contained a pre-existing `out.json` (mtime `11:59`, before this round); left untouched. All QA scripts, JSON/HTML evidence snapshots and screenshots live in the card scratch workspace `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_273bb477`, and this report is written outside any git checkout to `/home/ian/notthott-artifacts/QA-UX-ROUND-71-askw1-labels.md`.

## GitHub issues filed
- **#319** — `Ask W1: 11px provenance <p> captions trip non-advisory impeccable tiny-text gate on 4 answer templates` — labels: **`ui-polish` ONLY** (verified via `gh issue view --json labels`; no `pilot-issue2pr`). URL: https://github.com/ianweedlun/notthott/issues/319
