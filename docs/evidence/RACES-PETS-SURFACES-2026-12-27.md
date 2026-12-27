# F2 — `/races` + `/pets` surfaces (presentation parity + SQL-verifiable)

Date: 2026-12-27 · Card: `t_243cb5fe` · Branch: `feat/races-pets-surfaces` (candidate
pinned locally on `backup/racespets-surface-candidate`, never pushed, never deployed) ·
Exact base: `2d32b23d9bc584a03f5ce494847d7eac4710d7c7fe273ca4c11f6df05962e267`
(F1 `race` + `creature_family` import landed and promoted as Batch-5 release
`v2026.12.11`, prod `2d32b23`, DB `oracle_v3_f1_b777b9da`, 870,588 statements).

START GATE satisfied by orchestrator comment 2026-12-27 10:42 with exact base SHA
above. Work performed **LOCAL COMMIT ONLY** — no push, PR, merge, deploy, service
restart, or production DB write (all DB connections forced
`default_transaction_read_only=on`).

## Scope / allowlist & nav ruling

Changed files (ONE commit, explicit-path add, `preexisting_test_edits` = 0):

- NEW `head/internal/surfaces/races/` (`races.go`, `races.templ`, generated
  `races_templ.go`, `races_test.go`)
- NEW `head/internal/surfaces/pets/` (`pets.go`, `pets.templ`, generated
  `pets_templ.go`, `pets_test.go`)
- `head/cmd/notthott/main.go` — additive wiring ONLY: 2 imports, 2 `SetIconDir`
  lines, 2 `Routes()` entries (6 added lines, 0 removed)
- NEW `scripts/verify_races_pets.sh` (mode `0755`, inline Python + inline Node
  Playwright only, zero `.py` files written)
- NEW `docs/evidence/RACES-PETS-SURFACES-2026-12-27.md` (this record; only new `.md`)

Untouched: `render/` (`nav.go`, `nav_templ.go`, `nav_test.go` all 0 diff),
`toolkit/`, eval CSVs, `openapi.json`/`openapi.yaml`, `DECISIONS-LOG.md`, legal/gate
docs, `head/static/app.css`, `home/`, `filters/`, `apiv1/`.

**Nav decision (orchestrator 10:42 ruling supersedes the 10:07 body NOTE on nav):**
The body NOTE of 10:07 had extended the allowlist for `render.DatabaseGroups()`;
however the orchestrator's later explicit GO-AHEAD comment (10:42, the same comment
that released the START GATE and supplied the base SHA) stated verbatim: *"Also
note the nav chain landed the shell — your card forbids render/ (nav links for
/races //pets are a follow-up nav card, record it)."* We therefore left `render/`
untouched and record the follow-up nav requirement here and in completion metadata:
add `/races` and `/pets` to `render.DatabaseGroups()`'s *Your character* group (the
group F0's `docs/evidence/NAV-UX-2026-12-27.md` line 45 reserved for F2) in the ONE
serialized wave nav card. Until that nav card lands, `/races` and `/pets` cross-link
to each other on both browse pages and are directly reachable at their URLs.

## Benchmark reference & PARITY-SPEC

Reference screenshots (no extra external crawl):
- `/home/ian/notthott-artifacts/parity-refs/fdb_races.png` — ForeverDB `/races`
  React SPA with an RXP affiliate ad banner ("Affiliate link: we may earn from a
  sale") and a cookie/ad consent popup obscuring cards; shows race tabs/cards with
  racial icons and names and per-class framing.
- `/home/ian/notthott-artifacts/parity-refs/fdb_pets.png` — ForeverDB `/pets` renders
  **Not found** (404 page with suggestions and the same consent popup).

Numbered spec items S1–S14 are defined in
`/home/ian/notthott-artifacts/PARITY-SPEC-RACES-PETS-2026-12-27.md` (outside git,
durable artifact). Skill `impeccable` was loaded mid-build per orchestrator
design-time steering; `craft-floor.md` rules applied (65ch measure + `text-wrap:
pretty` on prose, 14/16/18/24px type scale steps, h1→h2 heading order only, inline
SVG checkmarks in matrix cells rather than unicode glyphs, no nested details, no
invented enum labels).

## Measured held data used by the surfaces (all verified vs SQL at base)

| Fact | Measured value |
|---|---|
| `race` entities / statements (`v_field_provenance`, `entities`, `statements`) | 58 / 856 |
| `creature_family` entities / statements | 27 / 153 |
| Raw `alliance` (`ChrRaces.Alliance`) | `0` → 18 Alliance, `1` → 16 Horde, `2` → 24 Neutral/NPC (used for grouping; never `Faction.Name_lang` internal labels) |
| `race.classes` (`CharBaseInfo` RaceID/ClassID) | 10 statements on races 1–8, 95, 96; 56 `(race, class)` pairs; absent on other 48 (missing, never `[]`) |
| Matrix source cross-check | Pinned SQLite `CharBaseInfo` `SELECT RaceID, ClassID` = 56 pairs == PG `race.classes` 56 pairs == DOM matrix 56 `data-available="true"` cells. `SkillRaceClassInfo` NOT used (skill-line table, 0 race_id/class_id). |
| Matrix grid shape | 9 class columns (names resolved from `talent_tab` `class_mask`↔`class_name` conventions, set-verified equal to distinct `talent_tab.class_name` values) × 10 held-matrix races = **90 cells** (56 available SVG checks, 34 honest blanks). The 48 races with no held `classes` statement get no fabricated matrix rows. |
| `racial_spells` / `racial_abilities` | 10 `racial_spells` statements (50 spell links, 47 distinct spell IDs; 47/47 resolve to non-empty `spell.name` and all 47 `/spells/{id}` return HTTP 200; linked `[SpellName]` once in brackets with `data-notthott="spell:{id}"`). 10 `racial_abilities` statements (40 items); 40/40 `icon_fdid` PNGs present in icon sidecar. |
| Crest FDIDs (`create_screen_fdid`/`select_screen_fdid`) | 36 non-zero rows each; **0/36** PNGs in `/home/ian/notthott-icons` → all 58 cards render honest monogram placeholder tiles (`data-icon-state="placeholder"`, `data-crest-fdid` held value) and detail pages disclose the FDID; zero broken `<img>`. Crest art extraction is a separate art card. |
| Family `icon_fdid` | 25 non-zero statements, 25/25 sidecar PNGs present → 25 real `<img src="/icons/{fdid}.png">` (all 200 `image/png`, naturalWidth > 0) + 2 honest placeholders on ID 28 (`Remote Control`) and ID 310 (`Felguard`). |
| `pet_food_mask` (diet) | 27 rows (19 non-zero, 8 explicit `0`). Raw bitmask displayed as `Food mask N`; food-bit labels not held → **no food names invented**; mask 0 distinguished from missing. |
| `npc` family join probe | `SELECT property, count(*) FROM v_field_provenance WHERE kind='npc' GROUP BY property` → ONLY `name` (15,816), `level` (13,121), `zone` (10,119), `subname` (3,397); 0 rows for `lower(property) LIKE '%famil%'`. Creature-by-family join is **not held** → links omitted and reason stated on `/pets` and `/pets/{id}` (`data-npc-family-note` / `data-creatures-by-family`). |

## MET / BEAT table (spec items S1–S14)

| Item | Verdict | Implementation & live evidence |
|---|---|---|
| **S1** Faction grouping + 58 race cards | **MET** | 3 faction sections from raw `alliance` (Alliance 18, Horde 16, Neutral/NPC 24); legend discloses raw codes 0/1/2; default `/races` renders exactly 58 `[data-race-card]` cards matching all 58 SQL entity IDs. |
| **S2** Crest slot on race cards | **MET** | Sidecar-aware `<img src="/icons/{fdid}.png">` when FDID PNG exists on disk; with current sidecar (0 crest PNGs) renders 58 honest monogram placeholders + FDID disclosure on detail; 0 broken image requests. Extraction follow-up disclosed. |
| **S3** Lore on race cards | **MET** | Every card has native closed `<details class="rc-lore"><summary>Lore</summary>` with `@render.ClientText` (escape-first `$b` decode); the 24 explicit `""` strings render an explicit-empty note inside; full lore on `/races/{id}`. |
| **S4** Racial list on race cards | **MET** | 10 held races render their 4 `racial_abilities` titles with sidecar icons (40 icons, all HTTP 200 + decoded); other 48 render no fabricated racials and show explicit absence on detail. |
| **S5** Race × class matrix | **MET** | 9 class columns × 10 held-matrix races = 90 cells, 56 available SVG check cells and 34 honest blanks; 3-way exact parity across pinned SQLite `CharBaseInfo`, PG `race.classes`, and rendered DOM (never `SkillRaceClassInfo`). |
| **S6** `/pets` family surface | **BEAT** | ForeverDB's own `/pets` reference is a 404 *Not found* page. Notthott ships 200 `/pets` with all 27 `creature_family` cards, sidecar icons, food masks, `bfilters` and 27 detail pages. Side-by-side composite `side_by_side_pets_1440.png`. |
| **S7** Pet cards + diet where held | **MET** | 27 cards, 25 real sidecar icons / 2 honest placeholders, raw `Food mask N` with non-invention note and mask-0 distinction, `bfilters` (name search + food-mask select backed by real counts 19/8). |
| **S8** Related kinds join probe | **MET (honest omission per spec)** | Probed `npc` statements: only `name`, `level`, `zone`, `subname` held — no family key. Links omitted; exact reason stated on `/pets` and every `/pets/{id}`. |
| **S9** Detail pages + full statements + human labels + JSON link | **MET** | All 58 `/races/{id}` + 27 `/pets/{id}` return 200 and render **1,009** statement rows total = every statement in `v_field_provenance` for those kinds (full parity, 0 missing rows), human labels in `th` and first-column `td` (0 underscores outside drawers), class list (held chips vs explicit missing block), linked racial spells, hero, native `ProvenanceDrawer` on every row, and `JSON` link (`?format=json` → 200 `application/json`, field values byte-equal to SQL `value_json`). Unknown numeric IDs → 404; non-numeric IDs / bad filter params → 400. |
| **S10** Per-field provenance drawers | **BEAT** | 1,009 native `<details class="prov-drawer">` disclosures closed by default across the 85 detail pages (layer, rank, source column, target build, statement count, raw `value_json`), plus a lore/diet field provenance drawer on every browse card. ForeverDB renders no per-statement provenance drawers. |
| **S11** Complete JS-off SSR | **BEAT** | With `javaScriptEnabled: false`: all 58 race cards, 10 matrix rows, 27 family cards render; native `Lore` `<details>` toggles open; clicking `[Human]` navigates to `/races/1` with `h1` `Human`; provenance `<details>` opens showing build/raw value. ForeverDB `/races` is a client-rendered React SPA. |
| **S12** No ads / no hotlinks | **BEAT** | Zero ads, zero RXP affiliate banner, zero cookie/consent modal; all images self-hosted `/icons/{fdid}.png` (0 external image URLs, no `zamimg`/CDN hotlinks). ForeverDB reference displays both an affiliate ad and a consent overlay. |
| **S13** Floor 12px, overflow, density, impeccable | **MET** | Playwright computed font size across 12 route×viewport combinations (`/races`, `/pets`, `/races/1`, `/races/12`, `/pets/1`, `/pets/28` at 1440×900 and 390×844): min = **12px**, 0 sub-12px elements, `scrollWidth <= innerWidth + 1`, 0 page errors, 0 HTTP ≥ 400 responses, all `main img` decoded (`naturalWidth > 0`). Method M density reading: `/races` = **711**, `/pets` = **675** (≤ 800 guard cap); official `density_budget.py` CLI on deployed budget routes exit 0. Impeccable `detect` non-advisory findings = **0** across 8 runs (`/races`, `/pets`, `/races/1`, `/pets/1` × 1440×900 & 390×844). |
| **S14** Global nav links | **Follow-up nav card (per orchestrator 10:42)** | Deferred explicitly by orchestrator's latest go-ahead ruling (see nav section above); cross-links `/races` ↔ `/pets` ship on both pages; `render.DatabaseGroups()` addition recorded for the wave's serialized nav card. |

Totals: `spec_items_met` = **9**, `spec_items_beaten` = **4** (S6, S10, S11, S12),
1 item (`S14` global nav) explicitly assigned to the follow-up nav card.

## Verification summary

Verify script: `scripts/verify_races_pets.sh` — universal port gate (1024..65535 except
8123, refuses bound ports; never restricts to bender ports).

- Port refusals: `PORT=8123` → exit 2 (`refused_port_range`); `PORT=22` → exit 2
  (`refused_port_range`); `PORT=5432` (bound) → exit 2 (`port_already_in_use`).
- Pre-fix prod signature: live prod on `http://127.0.0.1:8123` (code `2d32b23`) returns
  HTTP **404** on `/races`, `/pets`, `/races/1`, `/pets/1`.
  `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_races_pets.sh` → exit **1**
  (`SUMMARY pass_count=0 fail_count=16`, `PRE_FIX_SIGNATURE races_status=404 pets_status=404 expected_pre_fix=404`),
  touching no canonical screenshots. The same script passes `pre_fix_prod_404_signature`
  as a PASS gate during candidate runs.
- Candidate script runs: `PORT=19077` and `PORT=19412` — final post-commit results and
  full `SUMMARY` lines recorded in the kanban completion metadata (`verify_output`,
  `tested_ports_pass`).
- Full Go test suite: from `head/` with read-only `oracle_v3_f1_b777b9da` DSN and
  `PGOPTIONS='-c default_transaction_read_only=on'`, `go test -count=1 ./...` →
  exit **0** (50 packages `ok`, 0 `FAIL` lines, all pre-existing tests unedited).

## Durable evidence artifacts (outside git)

- `/home/ian/notthott-artifacts/PARITY-SPEC-RACES-PETS-2026-12-27.md`
- `/home/ian/notthott-artifacts/f2-races-pets-2026-12-27/ours_{races,pets,race-1,pet-1}_{viewport,full}_{1440x900,390x844}.png`
- `/home/ian/notthott-artifacts/f2-races-pets-2026-12-27/side_by_side_races_1440.png`
- `/home/ian/notthott-artifacts/f2-races-pets-2026-12-27/side_by_side_pets_1440.png`
