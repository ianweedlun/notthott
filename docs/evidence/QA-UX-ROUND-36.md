# QA-UX-ROUND-36 — Diff page + data-release page (GOAL.md wedge 3)

**Card:** `t_647c352c` · **Round:** 2026-12-23 (EST) · **Tester:** dwight (player-voice adversarial QA)
**Surface:** `/diff`, `/data-releases`, `/data-releases/{id}`, `/api/v1/diff`, `/api/v1/diff/{kind}`,
`/api/v1/data-releases`, `/api/v1/data-releases/{id}` (docs/evidence/DIFF-PAGE-BRIEF.md, owner ruling D1 active:
pinned Forever-vs-Era publishable, PTR internal-only).

```
QA ROUND 36 — Diff page + data-release page (wedge 3)
deployed_sha   994e8ca47cf88507ca2ecd78c1f3f5382146d5b85a5113749b7301b079695a0c   (deploy.commit)
target_sha     994e8ca47cf88507ca2ecd78c1f3f5382146d5b85a5113749b7301b079695a0c   (card t_647c352c, re-pinned — see §0)
manifest_code  994e8ca47cf88507ca2ecd78c1f3f5382146d5b85a5113749b7301b079695a0c
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200 https://notthott.weedlun.me
verdict        MATCH
```

Data provenance: build `1.60.1.71619`, key `2544a6cbf19971cf97258bcc87b3285c`, locale enUS,
hotfix **applied** (`dbcache_sha256 0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11`,
113,135 entries), export `2026-12-23T16:05:06Z`, data release `v2026.12.1`, diff DB
`diff-forever-1601-71619-vs-era-1159.sqlite` (live 1.60.1.71619 / era 1.15.9.71313). Every number
below was produced on sha `994e8ca` unless a line says otherwise.

---

## 0. Deploy-SHA gate — three gate runs, two mid-round cadence flips (recorded, per protocol)

| When | target | deployed | verdict |
| --- | --- | --- | --- |
| Round open (attempt 1, blocked 20:09–20:15) | `ab0feffe…a451` (parent handoff) | `ab0feffe…a451` → then `36e8903…` at 20:10:04 | MATCH, then MISMATCH → blocked per gate; nothing filed |
| Re-dispatch (orchestrator re-pin to `36e8903…`) | `36e8903d…45d` | `36e8903d…45d` | **MATCH** — probes ran |
| 20:16:48 mid-round (this run, between my probe batches) | `36e8903d…45d` | `994e8ca4…c0c` | **MISMATCH** caught immediately (drawer pin vs manifest) |
| Close (re-pinned per recorded cadence rule) | `994e8ca4…c0c` | `994e8ca4…c0c` | **MATCH** — all decisive probes re-confirmed |

Both flips are the standing deploy-after-every-merge rule firing on docs-only PRs, **not** drift:

- `git diff --stat ab0feff..36e8903` = 2 files, +383, **zero code files** (QA-39/41 reports, PR #179).
- `git diff --stat 36e8903..994e8ca` = `FEATURES.md | 6 +++---`, **zero code files** (PR #180).
- Data pin unchanged across all three shas: build 1.60.1.71619, key 2544a6cb, enUS, hotfix applied
  0f6e676b…, diff-db + release-index unchanged.

Resolution applied: the recorded cadence rule (QA-UX-ROUND-38 §382 "cadence, not drift";
QA-GAP-SWEEP-05 §20; QA-GAP-SWEEP-07 §132 "docs-only PR cadence, not drift; re-gated MATCH and
fully re-probed on the successor head"; orchestrator resolution on this card 2026-12-23 20:15).
Target re-pinned to the successor head `994e8ca…`, gate re-run MATCH, and **every decisive probe
re-confirmed on the successor head** (pages byte-identical pre/post flip — `cmp` verified on
`/diff` and `/data-releases`; counts, policy handling, 404/400 states re-fetched). No verdict was
signed on a MISMATCH; the point-in-time MISMATCH lines above are accurate as cadence.

Process note (reported, not a ticket): two docs-only flips in one round is the cadence rule
working as ruled, but it burned two full gate cycles. If the owner ever wants QA rounds to stop
racing merges, that is an owner process decision, not mine to make.

---

## 1. Attack 1 — provenance on every displayed value (PASS with one exception → §9 RED-1)

- **Both side pins rendered from `diff_meta`, never typed** — API `diff.live`: wowf 1.60.1.71619,
  key `2544a6cbf19971cf97258bcc87b3285c`, enUS, cdn, dbcache `applied`; `diff.era`:
  wow_classic_era 1.15.9.71313, key `e9ece7b81caa1e36953fda756d341de7`, build-only (dbcache
  `missing`). Page header line: `Live 1.60.1.71619 (wowf, hotfixes applied) vs Classic Era
  1.15.9.71313 (wow_classic_era, build-only)`. Matches SQL ground truth in the pinned diff DB
  (`diff_meta` rows quoted verbatim in the probe log).
- **Cross-product banner present:** `Different product/branch — this is not a like-for-like build
  delta (wowf vs wow_classic_era).` Plus the hotfix-boundary caveat:
  `hotfixes applied) vs … build-only`, `hotfix-boundary and column-intersection caveats ride
  along with every value below`, `… may reflect the hotfix layer, not branch differences.`
  API carries 4 `caveats` + 6 `skipped_tables` entries.
- **`stale_vs_manifest: false`** in the diff envelope — computed (diff live pin 1.60.1.71619 ==
  served manifest build), not asserted. No stale-pin banner needed and none rendered.
- **Provenance drawer** (`Where this came from`) present on `/diff` (1 closed `<details>`) and on
  `/data-releases` + detail page; drawer carries build banner + `Data release v2026.12.1` (same
  id as manifest `release.id` — one source, verified equal).
- **No raw values / raw enum or mask rows in the reading path.** The only hex strings on `/diff`
  are provenance pins (build keys, dbcache sha, defs commits, diff artifact sha256) — the diff DB
  stores field names + hashes only and the page shows names (`subclass`, `item_level`, `name`,
  `quality`, `required_level`…), never values. `grep -c 'mask\|0x'` on `/diff` = 1 hit = a CSS
  rule (`.maskrow` gradient), not data.
- **The one exception:** the release record's oracle layer pin is false for the served state —
  §9 RED-1.

## 2. Attack 2 — `/diff` page ↔ diff API parity (PASS, measured)

- Kind summary page vs API vs SQL (`diff_kind_summary`), all three equal:
  item 6,668 / 5,805 / 3,390 / 15,247 (total 31,110); npc 189 / 0 / 0 / 1 (190); object 670 / 8 /
  0 / 856 (1,534); quest 1,910 / 2 / 5 / 4,800 (6,717); spell 6,820 / 4,869 / 6,838 / 19,542
  (38,069). SQL via `sqlite3 file:…diff-forever-1601-71619-vs-era-1159.sqlite?mode=ro`.
- Per-record rows: `/diff?kind=item&verdict=changed` page rows [40, 43, 47, 51, 55, …] (50 links)
  == `/api/v1/diff/item?verdict=changed&page=1&page_size=50` `rows[].entity_id` — **identical
  sequence and set** (programmatic compare, int-normalized). Row shape:
  `{kind, entity_id, verdict, changed_fields:[…]}` — field names only, no values. Verdict badges
  render on-page (`Changed` with field list `subclass`); `only_live` labelled **"New in
  Forever"** per D1 Option B, e.g. `87 New in Forever base_level, name, rank, spell_level`.
- **Field-level diff reproduced from the pinned exports** (not asserted):
  - item 40 `subclass` changed → `Item.SubclassID`: live `1`, era `0` in the pinned source
    exports (`wowf-1.60.1.71619.sqlite` / `classicera-1.15.9.71313.sqlite`, read-only SQL).
  - item 10037 `only_live` → `ItemSparse` ID 10037: live 1 row, era 0 rows.
  - changed spell sample 10017 `{"base_level":"changed"}` from `diff_entity.changed_fields_json`.
- Honest states: `?kind=bogus` → 400; `?verdict=bogus` → 400; `?page=99999` → 404;
  `/api/v1/diff/bogus` → 400 JSON; `/api/v1/diff/item?verdict=bogus` → 400; `page=99999` → 404.
  Badges: `unchanged` entities and entities absent from the diff (`SELECT count(*) … entity_id=1`
  → 0) render no badge — record-page badges are Slice 2, unshipped (FEATURES §4 tracks the
  badge/page slice as pending; absence is scope, not defect).

## 3. Attack 3 — `/data-releases` ↔ release API parity (PASS on parity; RED-1 on the pin itself)

- Index page table: `v2026.12.1 | 2026-12-23T20:59:37Z | 1.60.1.71619 wowf | annot, client, eglink,
  oracle, world (5 layer pins) | diff-forever-1601-71619-vs-era-1159` == list API row (`id`,
  `created_at`, `build`, `layers[5]`, `diff_id`). One release only; **no invented ids** (index
  JSON on disk contains exactly one record).
- Detail page `/data-releases/v2026.12.1` 200 renders the full record from metadata; unknown id
  → 404; malformed id (`/data-releases/not-a-release`) → 404. Detail API `diff` pin:
  `diff-forever-1601-71619-vs-era-1159`, sha256 `7d53ae4b…`, policy `live_vs_era`, both side pins.
- Release id in **manifest** (`release.id v2026.12.1`, `created_at` equal, `policy live_vs_era`,
  `diff_available true`) == **build drawer** (`Data release v2026.12.1` on every page probed) ==
  **index/detail page** — one source, equality verified.
- Re-pin cadence labels present: index definition line `Each release pins every input layer;
  re-pinned on every Forever build re-pin and on every layer re-import. Release ids (vYYYY.M.P)
  are minted by an operator and never reused.`; detail carries `repin_trigger:
  build-pin-change`. Grammar `vYYYY.M.P` holds; no reused/monotonicity violation observable with
  one release.
- Layer pins hash-verified against disk (`sha256sum`): client `88f9458a…` ✓, world `83b2e297…` ✓,
  eglink `86714c79…` ✓, annot `7dba40fe…` ✓, diff artifact `7d53ae4b…` ✓ —
  **oracle ✗ (see RED-1)**.

## 4. Attack 4 — PTR/internal-only unreachable (PASS, D1 respected)

- `/diff?policy=live_vs_ptr` → 200 and **byte-identical** to `/diff` (`cmp`); `/api/v1/diff?policy=live_vs_ptr`
  serves `policy: live_vs_era`. The policy parameter is genuinely ignored, not error-prone.
- Sweep for PTR content on `/`, `/diff`, `/data-releases`: zero `1.60.2` / `71567` strings
  anywhere; the only `PTR` text in the entire surface is the caveat row that cites the ruling:
  `live_vs_era — the pinned diff this server is allowed to show (owner ruling D1, 2026-12-23);
  live-vs-PTR stays internal under every policy.` No PTR route, nav link, or data surface exists.
  This is the honest-provenance pattern done right.

## 5. Attack 5 — impeccable detector, both widths (PASS)

`impeccable detect --json` v4.13.20, `TMPDIR=/tmp/imp-tmp`, live URL:

| URL | 1440×900 | 390×844 |
| --- | --- | --- |
| `/diff` | exit 0, `[]` (0 findings) | exit 0, `[]` (0 findings) |
| `/data-releases` | exit 0, `[]` (0 findings) | exit 0, `[]` (0 findings) |

Detector baseline diff vs 2026-12-22 baseline: the `body-text-viewport-edge` footer advisory is
still gone at 390 on both new routes (the ≤480px footer padding fix holds); no new finding
classes. JSON evidence attached (`det-*.json`).

## 6. Attack 6 — density (PASS, exit 0; new routes measured, no gate rows exist)

- `python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:8123 --budget
  toolkit/density-budget.json --json` → **exit 0, every gate row `ok`**, `breaches: []`.
  Control routes read their gate values exactly: `/models/coverage` 540/1500, `/zones/44`
  521/800 (map labels 541/600), `/quests/5` 487=487, `/npcs/2671` 295=295, both `/ask` rows
  158=158 and 157=157, `/` 235=235 — the control-route check the card demands.
- `/diff` and `/data-releases` have **no density assertion** in the gate table (confirmed —
  no rows), so nothing to breach; measured anyway per the card (Method-M, FULL response body
  via `density_budget.measure_html`): `/diff` reading **1,388** / hidden-in-closed-details 324 /
  dom 1,712; `/data-releases` reading **168** / 35 / 203. See YELLOW-3.

## 7. Attack 7 — SSR/JS-off, nav, deep URLs, footer (PASS)

- SSR: every check above ran on `curl` HTML with **zero JS** — both pages are fully readable
  server-rendered (counts, tables, drawers in the served bytes). Detector clean at 390×844 =
  no overflow; browser pass: `documentElement.scrollWidth` 765 ≤ viewport, 0 horizontal
  overflow; console error hook empty; 4xx subresources on `/diff`: favicon 404 only (known
  harness/asset class, qa-harness-pitfalls — not a finding).
- Nav: `/` carries `href="/diff"` and `href="/data-releases"` (1 click each — ≤2-click rule ✓);
  both new pages carry the full nav; `href="#"` count on both = 0.
- Deep URLs: `/data-releases/v2026.12.1` 200; `/diff?kind=…&verdict=…&page=…` round-trips via
  GET with JS off (form + server-side pager, states in §2).
- Footer disclaimer: rendered by the shared shell on both routes (verified in served bytes).

## 8. Attack 8 — standing regressions, ask-eval controls, OpenAPI, coverage gate (PASS)

- Regressions: `/` 200 · `/items/14047` 200 · `/vendors` 200 · `/vendors/66` 200 · `/trainers`
  200 · `/coverage` 200 · `/items/99999999` 404 · `/api/v1/search?q=&limit=abc` 400 ·
  `/api/v1/items/abc` 400.
- Ask-eval control queries (live `/api/v1/ask`): `what is the item level of Worn Shortsword?` →
  `answered`; `what level should I be for Uldaman?` → `answered`; both also the density-gate
  control rows at exactly their gate readings. Omnibar search `worn shortsword` → exact hit
  item 25. The wedge question `what changed between Classic Era and Forever?` → honest
  `not_found` / `item_not_found` (see GAP-YELLOW-2).
- OpenAPI: served `/api/v1/openapi.json` **sha256-identical** to repo-generated
  `toolkit/notthott/data/openapi.json` (`69fc2674…` both), `info.version` **0.6.0** (bumped from
  0.5.0 per brief §4), 30 paths; `/api/v1/diff`, `/api/v1/diff/{kind}`, `/api/v1/data-releases`,
  `/api/v1/data-releases/{releaseId}` all declared. Regen produces an identical file (no drift).
- Coverage gate: `live_gap_probe.py --base-url https://notthott.weedlun.me` → **66 OK / 32 N-A /
  2 MISSING** — identical to the QA-40/41 baseline, **zero OK→MISSING flips**; both MISSING cells
  are `item.media_model` / `npc.media_model`, already carded in FEATURES §4 (QA-UX-ROUND-40 line
  109). No GAP-RED.

---

## 9. Findings — pragmatism filter

**RED-1 — data release v2026.12.1 pins an oracle layer that is not the one serving (false pin,
provenance defect).** Seen on deployed sha `994e8ca47cf88507ca2ecd78c1f3f5382146d5b85a5113749b7301b079695a0c`,
build 1.60.1.71619, key 2544a6cbf19971cf97258bcc87b3285c.

- **Repro (exact):**
  - `curl -s https://notthott.weedlun.me/api/v1/data-releases/v2026.12.1` →
    `layers[2] = {artifact: "oracle-v1-2026-12-23.sqlite", sha256: "27b1e43708d1a0c964e5d8727f83c7bb236a6992f9ef76a4e0f6e09eeaf0f7b1", …}`
    — rendered verbatim on `/data-releases/v2026.12.1`.
  - `systemctl --user cat notthott-serve` → serving unit `--oracle
    /home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite` (drop-in `oracle-rare.conf`, ops swap
    2026-12-23 17:51:40 EST, land card t_672f2fd7).
  - `sha256sum /home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite` =
    `ba1ea638c9af66f522ce0723b7e0f4b359063ae56d3b6022d25e15a0b425e23f` ≠ `27b1e437…`.
  - `curl -s https://notthott.weedlun.me/api/v1/manifest` → `oracle.rules_version: "1.3"`
    (the v1.3 DB's `oracle_meta` says rules_version 1.3; the pinned v1 DB says rules v1).
- **Why it violates the criterion:** the release page's own definition line promises *"Each
  release pins every input layer; re-pinned on every Forever build re-pin and on every layer
  re-import"* (DIFF-PAGE-BRIEF §6; PLAN §17: every release event — including **layer re-import**
  and **rules-version change** — mints a new release id). The 17:51 oracle swap was exactly such
  an event and minted no `v2026.12.2`; the release was minted 15:59:37 EST (created_at
  `2026-12-23T20:59:37Z`) correctly pinning the then-serving v1 oracle, and is now stale for the
  served state. Result: the public release page + manifest `release` block present v2026.12.1 as
  the current release while its oracle pin (rules v1, `27b1e437…`) misrepresents the oracle
  actually answering (rules 1.3, `ba1ea638…`). This is the QA-10 class the card names — a false
  pin in the reading path cancels the trustworthy claim; card criterion 3 forbids GREEN with any
  provenance-defect RED.
- **Bounded:** all five other layer pins verify byte-exact on disk (client, world, eglink,
  annot, diff artifact — §3). The defect is the oracle row only.
- **Fix routing (not mine to execute):** operator mints `v2026.12.2` pinning the served v1.3
  oracle (or amends the index + re-renders drawer/manifest) — data/ops step, no code change;
  a `stale-release` computation like the diff's `stale_vs_manifest` would prevent recurrence
  (GREEN-1).

**YELLOW-1 — annot layer `retrieved_at` missing → ambiguous em-dash.** The release index JSON
(private artifact `release-index-2026-12-23.json`) has no `retrieved_at` for the annot layer; the
detail page renders `Retrieved at —` while the other four layers carry timestamps. The brief's
grammar (§6) includes `retrieved_at` per layer, and §7 requires missing-vs-empty to be explicit
(`not recorded`, amber), not a bare dash. Minor honesty-copy defect on one provenance cell.
Fix: record the timestamp in the index (preferred) or render `not recorded`.

**GAP-YELLOW-2 — the wedge's own player question dead-ends at ask/omnibar.** Player-voice
round-trip: "what changed between Classic Era and Forever?" through `/api/v1/ask` → honest
`not_found` / `item_not_found` (correctly no guessing — that part is exactly right). But
`/diff` now **answers precisely this question** and nothing routes a player from ask or the
omnibar to it. FEATURES §4 line 400 cards "What changed?" as a parity-needed open beat — cited,
not re-filed; with wedge 3 live, the beat is half-served. Follow-up: an ask-intent row (eval
extension, never loosening existing rows) + a FEATURES §4 flip are the natural next slice; triage
owns the register.

**YELLOW-3 — `/diff` reading density 1,388 words (recorder observation, no gate row).** No
density assertion exists for `/diff` or `/data-releases`, so nothing breaches (budget exit 0,
§6). But when wedge-3 routes get gate rows, `/diff` at 1,388 reading words (324 hidden in closed
details) will need either a ruled cap (like `/models/coverage`'s 1500 — it is the same
all-tiers-index shape, dense by design like `/vendors`) or a distill. Recorded now so the
re-baseline conversation has the number.

**GREEN-1 — self-verifying release pins (steal-worthy).** The diff envelope computes
`stale_vs_manifest` instead of asserting it — that pattern should extend to the release page:
each layer row rendered with a computed "matches served: yes/no" (or the drawer stating
`release pins oracle v1; served oracle v1.3` like the badge pin-gate drawer note in the brief
§5). It would have surfaced RED-1 on-page instead of requiring disk access, and it converts the
cadence rule from a promise into a check.

**WHITE (discarded):** /diff is a wall of numbers on a phone (the tables ARE the product — same
class as /vendors; the density number is already recorded in YELLOW-3); the round got flipped
twice by docs-only deploys (cadence rule worked as ruled both times — §0, process note only);
favicon 404 and the horse-emoji page title (harness artifacts, qa-harness-pitfalls).

**Praise where earned (grudging):** the D1 caveat row quoting its own ruling, `stale_vs_manifest:
false` computed rather than typed, the byte-identical policy-ignore, the enumerated caveats +
skipped tables in the API, and "New in Forever" used strictly as a pinned diff fact with zero
ship-date claims — this is the provenance-first convention actually executed, not laminated.

---

## §Triage

- **RED-1** → route to the release/cadence owner (operator mint of `v2026.12.2` or index
  amendment + re-render; no code change; verify manifest/drawer/page agree after). Card
  criterion 3 makes GREEN impossible until this lands.
- **YELLOW-1** → release-index owner, one-line data fix or a renderer `not recorded` state.
- **GAP-YELLOW-2** → ask-engine owner as a future eval-row slice; FEATURES §4 L400 flip to
  triage.
- **YELLOW-3** → density re-baseline conversation when a `/diff` gate row is proposed.
- **GREEN-1** → wedge-3 follow-up slice candidate (computed pin-vs-served check).

**VERDICT: REFUSED — 1 RED (provenance defect RED-1), 2 YELLOW, 1 GAP-YELLOW, 1 GREEN, 0
tickets against serving code.** Everything else on the attack list passed with measured evidence
on `994e8ca4…`: page↔API↔SQL parity exact, field-level diff reproduced from the pinned exports,
PTR unreachable (D1 held), detector 0/0/0/0, density exit 0 with control routes at gate values,
SSR/JS-off clean, gap probe zero flips, OpenAPI served == generated at 0.6.0. The wedge's code
is good; the release record's oracle pin is not, and the card's own GREEN criterion forbids
signing over it.

*Evidence: probe JSON + detector output + screenshots attached to card t_647c352c
(`evidence/`: gap-probe.json, density-out.json, served-openapi.json, det-*.json,
diff-1440.png, data-releases-1440.png).*

---

## §Triage — orchestrator adjudication (2026-12-23, append-only; the §Triage above is dwight's routing advice, unedited)

**REFUSED verdict ACCEPTED and stands** (orchestrator card `t_24ab4e6a`, adjudicated against deployed sha `994e8ca47cf88507ca2ecd78c1f3f5382146d5b85a5113749b7301b079695a0c`). The provenance-defect RED cancels the GOAL.md "trustworthy" claim for the release record until fixed and re-verified GREEN (QA-UX-ROUND-42). No FEATURES §4 wedge-3 flips this round — a refused round cannot flip parity rows; they re-attack in round 42. Every finding is accounted for:

- **RED-1 — adjudicated FIX (ops/data; the wedge's serving code is not implicated).** Fix card `t_aa04d9b4` (bender): mint data release **v2026.12.2** pinning the served oracle layer (`oracle-v1.3-2026-12-23.sqlite`, sha measured on disk, rules_version 1.3 == served manifest), v2026.12.1 left byte-identical as a dated record. Binding verifier `t_8dbb9db4` (amy) → land+deploy `t_2a29d6e5` → re-attack **QA-UX-ROUND-42** (`t_6c90208f`, dwight, gated on deploy) → triage `t_880e9357`.
- **YELLOW-1 (annot `retrieved_at` → bare em-dash) — folded into the RED-1 fix card** (same release-index lane): record the timestamp from a citable source or implement the renderer's amber `not recorded` state per data-release brief §7.
- **GAP-YELLOW-2 (what-changed question dead-ends at ask while /diff answers it) — carded** to bender in `t_59d3cb41` (ask-intent extension slice, cut together with GAP-SWEEP-05-YELLOW-1 because both touch the same ask.py + eval files — one owner, no hotspot pile-on; verifier `t_8acbde84`). FEATURES §4 L400 flips only after that capability is QA-signed GREEN, not now.
- **YELLOW-3 (/diff density 1,388 reading words) — ACCEPTED as recorded, no card.** No density gate row exists for /diff or /data-releases, so nothing breaches (budget exit 0); the number is banked for the ruled re-baseline conversation any future /diff gate row triggers.
- **GREEN-1 (computed per-layer pin-vs-served check) — carded as a brief** to fry (`t_19ca2fd3`): the self-verifying release-pins slice that would have surfaced RED-1 on-page.

*This footer and the QA-UX-ROUND-36 report land via docs land card `t_1b3d4f74`.*
