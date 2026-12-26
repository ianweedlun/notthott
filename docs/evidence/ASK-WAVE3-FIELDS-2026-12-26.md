# Ask Wave 3A — Batch-1 PG spell/item field answers, level variant and /ask density clearance (2026-12-26)

- Base: `828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b` (`origin/main` at cut time, contains Wave 2 + Batch-1).
- Branch: `feat/ask-wave3-fields`, worktree `/tmp/wt-ask-wave3`. Local commit only: no push, no PR, no merge, no deploy, no service restart, no DB writes.
- Live preview and test DB: `oracle_v2_b1_prod_02a730c3` (served DB), always read-only via `PGOPTIONS='-c default_transaction_read_only=on'` plus DSN `options='-c default_transaction_read_only=on'`.
- Port 8123 was never touched (only read-only HTTP GET comparison of pre-fix JSON). Preview ports used: 18351 (`verify_ask_wave3.sh`), 18352 (`verify_ask_wave2.sh` with `PORT=18352`), and 18354 (official density check). All were verified released afterwards.
- Served DB `statements` count before and after live tests and previews: **863,001** (unchanged, zero writes).

## 1. Spell attribute answers from held PG fields

`spellExactCandidates` resolves the spell and rank (bare phrasings pick Rank 1 first, e.g. spell 116 `Frostbolt` subtext `Rank 1`; `Frostbolt rank 2` picks 205 `Rank 2`). `heldSpellAttrAnswer` checks the required `Fields` properties (accepting `float64`, `int64`, etc. via `exInt64`) and returns `status: "answered"`, `intent: "spell.fact"`, `reason` empty when all are present. Otherwise it returns the exact Wave 2 partial fallback (`status: "partial"`, `reason: "spell_<attr>_not_held"`), so hermetic Wave 2 fallback tests pass with `ask_wave2_test.go` 0 diff.

Required properties per attribute: `cast_time` -> `cast_time_ms`; `range` -> BOTH `range_min_yards` and `range_max_yards`; `cooldown` -> `cooldown_ms`; `duration` -> `duration_ms`; bonus `gcd` -> `gcd_ms`.

Deterministic answer wording (returned by `askengine.Headline` and rendered as `main` on the HTML `/ask` card; the `/spells/<id>` link renders `[Frostbolt]` with `data-notthott="spell:116"`):

- Cast time: `Frostbolt (Rank 1) — Cast time: 1.5 sec (1500 ms)` (1500 ms -> `1.5 sec`, 1800 ms -> `1.8 sec`; exact ms is both in `main` and in `Fields["cast_time_ms"]` as `int64`).
- Range: `Frostbolt (Rank 1) — Range: 0–30 yd` (preserves both min and max; `Fields` keeps `range_min_yards` and `range_max_yards`).
- Cooldown 0 ms: `Frostbolt (Rank 1) — Cooldown: none` (body states `cooldown_ms = 0 ms` is the client value for no spell-specific cooldown, never unexplained `0 ms`). Positive `cooldown_ms` renders e.g. `Cooldown: 1 min (60000 ms)` or `Cooldown: 45 sec (45000 ms)`; `Fields["cooldown_ms"]` stays exact integer `0` for zero.
- Duration: `Frostbolt (Rank 1) — Duration: 5 sec (5000 ms)` (`Fields["duration_ms"]` exact).
- Bonus GCD (`What is Frostbolt's GCD?`, `What is the GCD of Frostbolt?`): included because grep over `toolkit/validation/ask-eval-*.csv` found **0** rows matching `\bgcd\b|global cooldown` (all 323 CSV rows parsed, 0 exact or pattern collisions) and 0 pre-existing test assertions for GCD. Main: `Frostbolt (Rank 1) — Global cooldown (GCD): 1.5 sec (1500 ms)`; missing `gcd_ms` falls back to `partial` `spell_gcd_not_held`.

JSON `/api/v1/ask` projection with zero `apiv1` edits: `apiv1/ask_api.go` maps `spell.fact` and `item.fact` `answered`/`partial` responses through its internal `factAskView` (`selectFactFields` over `resp.Fields`). Because `Fields` intentionally carries only clean non-template fields (`name`, `subtext`, exact numeric values, clean labels — never raw `description` with `$` escapes), the JSON `main` for `spell.fact` answered is the clean `$`-free `Frostbolt — Rank 1`, `reason` is `null` (empty), `trace` starts with `spell · 116` and `field · client (1.60.1.71619)`, and the response validates against `AskResult`. The full Wave 3 main/body strings are the `Headline` outputs and HTML card text. Wave 2's `Frostbolt rank 2` and `Frostbolt` ` subtext cost` paths are unchanged, and `What is the mana cost of Frostbolt?` stays `spell.fact` ambiguous with `candidates[0].id == 116`.

## 2. Item AllowableClass class-mask usability

`intent` is `"item.fact"` (schema-valid with `Entity` kind `item`, `View` nil). Class masks are decoded ONLY via `recipes.DecodeClassMask(uint32(int32(mask)), classesByID)` using the 9 Forever client classes `{1:Warrior, 2:Paladin, 3:Hunter, 4:Rogue, 5:Priest, 7:Shaman, 8:Mage, 9:Warlock, 11:Druid}`. Absent class ID 6 (bit 32) is never decoded (`bit 5` bit-value `32` emits no label; verified hermetically on mask 33 -> `Warrior` only and live on a real bit-32 item).

Target cleaning strips trailing `?` and leading article `a ` (exact name tried first, then `a `-stripped). Exact item IDs come from `ExactNameEntityIDs` (`v_field_provenance` exact lower-trim equality) with `SearchRecordsByName` fallback, and `allowable_class` is read from record `Fields` (supplemented by `BatchEntityProps` where present).

Decision table (`Fields` always carries `allowable_class` as `int64` and `allowed_classes` as `[]string` equal to `recipes.DecodeClassMask(uint32(int32(mask)), classesByID)` — for `-1` that helper on `0xFFFFFFFF` yields the 9 Forever names, while `main` never prints a list for `-1`):

- `mask == -1` list: `<Item> — No explicit class restriction (client mask)`; body starts with verbatim `Client AllowableClass = -1 (all class bits); armor/skill proficiency rules are separate.` Never prints a class list implying universal proficiency.
- Positive mask list: `<Item> — Classes (client mask): <decoded names>` (mask 5 -> `Warrior, Hunter`, ascending class ID). Body begins verbatim `From client AllowableClass mask; armor/skill proficiency rules are separate.`
- `Can a <class> use <item>?` — ONE consistent status on held mask: **`status: "answered"` for BOTH allowed and blocked**, because the question answered is explicitly scoped to the client class mask (stated in every main and body; armor/skill proficiency rules explicitly kept separate):
  - Allowed by bit (`mask == -1` or `(uint32(int32(mask)) & (1 << (classID-1))) != 0`): `<Item> — Allowed by client class mask: <Class>`; for `-1`: `<Item> — Allowed by client class mask: no class restriction recorded`.
  - Blocked by mask: `<Item> — Not allowed by client class mask: <Class>`, body names the allowed classes from `DecodeClassMask`.
- Any of the 9 Forever class names works case-insensitively. Unsupported class names (e.g. `death knight`, `necromancer`) return `status: "clarify"`, `reason: "unsupported_class_for_forever"`, HTML main `<Class> is not a Forever client class` naming the unsupported class and the 9 Forever classes — never inventing.
- Multiple exact-name items with different `allowable_class` masks -> `status: "ambiguous"`, `reason: "allowable_class_conflict"`, linked `item` candidates (never guessing across conflicting masks). If all masks agree, answers from the agreed mask. Missing `allowable_class` -> `partial` `allowable_class_not_held`. No exact item -> `not_found` `item.fact` `item_not_found` with suggestions.
- HTML `/ask` renders `[<Item>]` linking to `/items/<id>` with `data-notthott="item:<id>"` and no raw JSON array in `main`.

Live SQL-verified fixture facts on `oracle_v2_b1_prod_02a730c3` (all recorded in tests):

- Item `7508` = `Ley Orb`, `allowable_class = 128` -> `Mage` only. `Can a mage use Ley Orb?` allowed; `Can a hunter use Ley Orb?` blocked.
- Mask `5` item = `209047` `Gnarled Harpoon` -> `Warrior, Hunter`.
- `mask == -1` unique exact-name item = `10001` `Black Mageweave Robe` (`allowable_class = -1`).
- Blocked-Mage real restricted item = `16400` `Knight-Captain's Chain Girdle`, `allowable_class = 4` (bit 2 = class ID 3 `Hunter`) -> Mage blocked, allowed list `Hunter`.
- Live name note on `Beastmaster's Bindings`: the card cited `22011` as the unique exact name, but live SQL shows **two** items named `Beastmaster's Bindings`: `22011` (`allowable_class = -1`) and `226885` (`allowable_class = 4`). Per the card's explicit conflict rule, this query deterministically returns `ambiguous` with linked candidates for both IDs (asserted against live SQL in `TestAskWave3LivePG` and in `verify_ask_wave3.sh`).

## 3. `How many levels is <X>?` level-chain variant

`How many levels is/are <X>?` (0 CSV rows for `How many levels is`; pattern also 0 rows) runs the identical Wave 2 chain as `What level are X?`: `QueryDungeonLevel` -> on `not_found` `levelMissFallback` (`zoneLevelFallback` -> exact NPC `level` fallback). Results verified live and hermetically: `How many levels is Westfall?` -> `zone.level` `Westfall: levels 9–18` (zone 40); `How many levels is Deadmines?` -> `dungeon.level` (dungeon 36); `How many levels is Marshal McBride?` -> `npc.fact` level `20`. Guarded by `len(worldCues(text)) == 0` so explicit quest/NPC cue queries are not stolen.

## 4. `/ask` copy trim and official density result (no budget edit)

Changes in `head/internal/surfaces/ask/ask.templ` (regenerated `ask_templ.go` only, via `cd head && go tool templ generate -path internal/surfaces/ask`; no other `_templ.go` file touched):

1. Six demo chip `href` values kept **byte-identical**; display labels shortened to `Frostbolt mana cost`, `An Earnest Proposition cost`, `Jitters rewards`, `Westfall levels`, `Marshal McBride quests`, `Where is Jitters?` (36 -> 17 reading words, saves 19 words on every `/ask` page). Exact full question strings are preserved in `aria-label` on each chip (accessible name for screen readers, and satisfies `ask_excellence_test.go` `strings.Contains` check without contributing to Method M text nodes). All tests pass unmodified.
2. Header helper `<p>` shortened from 30 words to 14: `Deterministic answers from the pinned statement model; no guessing. Hover linked names for tooltips.` (saves 16 reading words). Grep confirmed zero tests pin the old copy. Layer/build provenance strings on result cards are untouched (`build: ...`, `layers: ...`).

Official measurement (`python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:18354 --json` run from `/tmp/wt-ask-wave3`, budget file `toolkit/density-budget.json` unmodified):

- `/ask?q=what+is+the+item+level+of+Worn+Shortsword%3F`: reading **172 -> 137** (`max_reading` 158, status `ok`).
- `/ask?q=what+level+should+I+be+for+Uldaman%3F`: reading **197 -> 162** (`max_reading` 164, status `ok`).
- Top-level `breaches == []`, all **13** budget rows `status == "ok"`, exit code 0. Non-`/ask` routes unchanged and all `ok`.

## 5. Verification and gate evidence

- `gofmt -l` clean on touched `.go`; `go vet` on `internal/askengine/...` and `internal/surfaces/ask/...` exit 0; `cd head && go build ./...` and `go test -count=1 ./...` exit 0 with `NOTTHOTT_DSN` unset (live PG tests skip cleanly on bare CI runner). `ask_wave2_test.go` and `store.go` have 0 diff; `Store` interface unchanged.
- Live PG read-only (`PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_DSN='dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql'`):
  - `go test -count=1 ./internal/askengine/...` exit 0.
  - `-run TestAskEval -v`: `ASK EVAL ALL 323 LIVE PG: total=323 pass=323 fail=0`, `ASK EVAL KINDS_C LIVE PG: overall_pass=323/323 kinds_c_pass=19/19`, `TestAskEvalCount323` PASS, offline routing `matched=300/300`. Executed, not skipped.
  - `TestAskWave2LivePG` (with the 5 narrow spell-attribute rows updated) PASS and `TestAskWave3LivePG` PASS (9 subtests asserting against SQL `v_field_provenance` and `DecodeClassMask`).
  - `statements` count after: `863001`.
- `verify_ask_wave2.sh` run with `PORT=18352 DSN="dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql"`: exit 0, `SUMMARY pass_count=67 fail_count=0`, port 18352 released. Only the 5 named spell-attribute tuples and header line changed; all other tuples untouched.
- `verify_ask_wave3.sh` run with defaults (`PORT=18351`, default served DSN): exit 0, `SUMMARY pass_count=36 fail_count=0`, port 18351 released (trap cleanup + socket bind check). Covers API + HTML, chip href byte-identity, tooltips.js once, OpenAPI `AskResult` on 26+ sampled JSON responses, density CLI, Impeccable, and Playwright Chromium checks.
- Impeccable (`TMPDIR=/tmp/imp-tmp ~/.hermes/skills/creative/impeccable/scripts/impeccable detect ...`) on `/ask?q=What+is+the+cast+time+of+Frostbolt%3F`, `/ask?q=Which+classes+can+use+Ley+Orb%3F`, `/ask?q=What+is+the+cooldown+of+Frostbolt%3F` at `1440x900` and `390x844`: all 6 runs `rc=0`, `0` non-advisory findings, `0` non-advisory `tiny-text` findings.
- Headless Chromium (Playwright) on 2 of those pages at `1440x900` and `390x844` (4 viewport/page combinations): `scrollWidth <= innerWidth` on all (`1440<=1440`, `390<=390`), hover on `data-notthott` link shows `[role="tooltip"]` and `Escape` hides it on all 4, `0` `pageerror` events.
- Sabotage check: clean `git archive 828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b` tree into a temp dir with ONLY `ask_wave3_test.go` copied in: `go test -count=1 -run 'TestAskWave3Golden' -v ./internal/askengine/` exited **1**, with **48** subtests: **37 FAIL** (all newly answered spell/item/GCD/level prompts) and **11 PASS** (exact controls and missing-field `partial`/`not_found` fallbacks that also hold on base). On candidate the same 48 subtests are **48 PASS, 0 FAIL**. Temp tree removed afterwards.
- `git diff --check` clean; `toolkit` doc-lint unittest (`test_doc_lint.py`) passes 9/9 read-only with `PYTHONDONTWRITEBYTECODE=1`.
