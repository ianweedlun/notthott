# Breadth surfaces: `/mounts`, `/titles`, `/events` (ForeverDB parity) — 2026-12-27

- **Card:** `t_f57734e0` — breadth surfaces `/mounts`, `/titles`, `/events` at ForeverDB parity.
- **Base:** `3ba9de5fc9f8aa2a61b47cbab1f82521362505a825438d037d7ad672b7e57295` (deployed prod; verified below).
- **Branch:** `feat/breadth-surfaces` — 1 local commit over base; **local commit only** (no push, no PR, no merge, no deploy, no restart, no DB write).
- **Reference evidence:** ForeverDB `/mounts` ("every mount, speed and source" — icon + name + speed + source rows, 279 imgs) and `/titles` ("every title and how to earn it") screenshots `/tmp/fdb_mounts.png` and `/tmp/fdb_titles.png` were viewed with the vision tool before design. ForeverDB `/mounts` leads with icon + name + speed + source and carries ads + a cookie banner; `/titles` is mostly a text list with a male/female form and how-to-earn notes.
- **Template surface:** `head/internal/surfaces/talents/` and `head/internal/surfaces/itemsets/` (`Querier` + `poolQuerier` + `WithQuerier`, templ + generated `_templ.go`, hermetic `_test.go`; house bfilters form, `[Name]` links, per-field `render.ProvenanceDrawer`, honest not-found/empty states).

## Grounded data (live prod DB `oracle_v3_mega_2dbf92d8`, read-only)

`PGOPTIONS='-c default_transaction_read_only=on'`; `SELECT count(*) FROM public.statements` = **868,731**.

| kind | entities | statements | measured properties (count) |
|---|---|---|---|
| `mount` | 144 | 1303 | `name` 144, `name_lang` 144, `source_spell_id` 144, `mount_type_id` 144, `flags` 144, `source_text` 144, `description` 144, `source_type_enum` 144, `ui_model_scene_id` 144, `player_condition_id` 6, `mount_special_rider_anim_kit_id` 1 |
| `title` | 41 | 111 | `name` 41, `mask_id` 41, `flags` 28, `name_alt` 1 |
| `holiday` | 23 | 200 | `name` 23, `duration` 23, `flags` 23, `dates` 23, `calendar_filter_type` 21, `holiday_description_id` 19, `holiday_name_id` 18, `calendar_flags` 18, `texture_file_data_ids` 13, `priority` 12, `duration_1` 3, `looping` 3, `region` 1 |

Measured gaps and derivations (probed read-only against the pinned client export `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` and the icon sidecar `/home/ian/notthott-icons/`):

- **Mount names:** 139/144 resolve `SpellName.Name_lang` of `source_spell_id`; 5 hold the explicit empty string (mounts 2971, 2978, 3112, 3113, 3114 — also `name_lang` present) and render the house `(name not available)` state.
- **Mount source text / description:** explicit empty string on all 144 mounts (`source_text` 144 empty, `description` 144 empty). The list renders a page-level honest note + no fabricated source text; detail rows render `empty — no acquisition text in client` / `empty — no description in client`.
- **Mount icons (derivable via spell join, sidecar-filtered):** 139/144 mounts have `source_spell_id -> spell.icon_id` (51 distinct FDIDs). 123 mounts resolve to a PNG that exists in `/home/ian/notthott-icons/` and render `<img src="/icons/<fdid>.png">` (GET 200, `naturalWidth > 0`). 16 mounts reference 16 Forever-new FDIDs absent from the sidecar (7949967, 7949968, 7949969, 7949972, 7962715, 7962716, 7962717, 7962718, 7962719, 7967612, 7967613, 7967614, 7967615, 8408196, 8426877, 8517112; mounts 3115–3118, 3120–3124, 3126–3129, 3167–3169) and the 5 no-name mounts have no icon FDID: all 21 render the honest placeholder tile (`data-icon-state="placeholder"`, no `<img>`), so every rendered `<img>` is 200/naturalWidth>0. The 16-FDID sidecar gap is a data/art follow-up (outside this repo).
- **Mount speed (derivable; recorded rule):** `speed_derivable = true`. Rule measured from the pinned export: `Mount.MountTypeID -> MountType.ID -> MountType.Capability_0 (and Capability_1 for type 485) -> MountCapability.ModSpellAuraID -> SpellEffect where SpellID = ModSpellAuraID AND EffectAura = 32 -> EffectBasePointsF`. All 144 mounts resolve: 50 at `+60%` (`EffectBasePointsF 60`), 94 at `+100%` (`100`); mount type 485 ("Veteran Adventurer's Loyal Companion", mount 3130) lists both capabilities (`100` via capability 554 and `60` via capability 553) and renders `+100% (or +60%)`. The resolved map (`mountSpeeds`, 28 used MountTypeIDs) lives in `mounts.go` with the rule in its comment; the verify script recomputes it from the read-only export and compares all 144 rendered rows. `EffectAura 32` is the speed-modify aura; no speed statement exists in PG, so every page discloses that speed is derived and not a stored statement.
- **Title `%s` placeholder:** all 41 `name` values carry the raw `%s` (`CharTitles.Name_lang`), rendered verbatim inside `<code class="font-mono text-xs">%s</code>` (no invented character name). `name_alt` (raw `CharTitles.Name1_lang` where different) is held for 1 title only (1312 `[DNT] Test %s` vs `DNT Test %s`) and renders on `/titles/1312`; the list renders the primary form.
- **Title how-to-earn:** NOT held. `CharTitles` in build 1.60.1.71619 is `(ID, Name_lang, Name1_lang, Mask_ID, Flags)` — no `AssignedByQuestID` or other quest/unlock column; SQL confirms `0` `title` properties matching `%quest%`/`%unlock%`, and no other held kind links a title to a quest. The list and detail render the honest gap ("How to earn: not recorded" / `How to earn` section explaining no quest link can be shown); 0 quest links rendered. Grouping/filtering beyond the house name search (`q`) is unsupported by held data, so `/titles` is a flat 41-row list with a name filter (recorded).
- **Title flags:** 28 emitted rows, all value `4`; decoded via the pinned export's embedded WoWDBDefs definition (`CharTitles.Flags`: `&1 npc-only`, `&4 suppress earned/lost chat message`) to `Earned/lost chat message suppressed`; raw `4` stays in the drawer. 13 titles have no flags statement (not shown as a fake 0).
- **Holiday names:** 18/23 resolve `HolidayNames.Name_lang`; 5 explicit empties (1, 161, 281, 1879, 1896) render `[(name not available)]` / `(name not available)` (detail) and an honest `empty — no HolidayNames row for this holiday name ID` row.
- **Holiday flags decoded (derivable from the export's enums):** the pinned export's embedded WoWDBDefs (export `_meta`: `defs_wowdbdefs_commit 3a7954cf…`, `defs_origin embedded`) defines `Holidays.Flags`: `&1 IsRegionwide; &2 DontShowInCalendar; &4 DontDisplayEnd; &8 DontDisplayBanner; &0x10 NotAvailableClientSide`; `CalendarFlags`: `1 = Alliance, 2 = Horde`; `Region` group-mask bits `0x001 us, 0x002 kr, 0x004 eu, 0x008 tw, 0x010 cn, 0x020 pv, 0x040 at, 0x080 xx, 0x100 qa, 0x200 other qa, 0x400 bl`. Rendered flags values in this build: `0` -> `No flags` (3 rows), `1` -> `Is regionwide` (18 rows), `3` -> `Is regionwide · Don't show in calendar` (2 rows). `calendar_flags` value `3` -> `Alliance · Horde` (18 rows), `region` value `1` -> `US` (1 row). Raw values stay in every drawer. `calendar_filter_type` has no documented enum in the defs (`3`, `2`, `1`, `0`, `255`) -> neutral label `Enum code — raw value in provenance`; `dates` are packed `u32` client values with no export decode (`Date<u32>[26]`) -> neutral count `N recorded calendar value(s) — raw in provenance`; `duration` is rendered as its raw numeric value (the export does not document its unit). No meaning is invented.
- **Holiday icons:** text-first, none held as self-hosted art (`texture_file_data_ids` are client texture FDIDs, not sidecar PNGs); no `<img>` is emitted on `/events` (matches ForeverDB's mostly-text titles page; card allows text-first).

## What shipped

- **NEW `head/internal/surfaces/mounts/`** — `mounts.go`, `mounts.templ`, `mounts_templ.go`, `mounts_test.go`.
  - Routes: `GET /mounts`, `GET /mounts/{id}` (no API routes).
  - `/mounts`: SSR paginated browse, 50/page, URL-addressable (`?page=2`), JS-off pager; house `bfilters` form with Name `q` + Speed select (`60`/`100`, both wired to real derived data); rows carry icon tile (or honest placeholder), `[Name]` link to `/mounts/{id}` carrying `data-notthott="mount:<id>"`, derived speed (`Speed +60%` / `Speed +100% (or +60%)`), raw source text (only rendered when non-empty; all 144 empty -> page-level honest note, `data-source-text=""` on each row), `#id`; honest totals line (`144 mounts · 123 with icons · 144 with derived speed · 5 without a client name`); 0/404/400 out-of-range/invalid-page states; exactly one `tooltips.js` script.
  - `/mounts/{id}`: hero (48px icon or placeholder) + h1 + speed derivation note; fields table renders every `v_field_provenance` statement row with a human label (`data-field=<raw property>`), value cell (decoded/neutral as above; `source_spell_id` renders `[<spell name>]` -> `/spells/<SourceSpellID>` with `data-notthott="spell:<id>"`, missing-name fallback `[Spell <id> (name not available)]`), status badge (`present`/`empty`/`missing`), and `render.ProvenanceDrawer` holding the raw JSON value + layer/source/build. 404 honest not-found page; non-numeric ID -> 400 (mirrors `/talents/abc`, `/zones/abc`).
- **NEW `head/internal/surfaces/titles/`** — `titles.go`, `titles.templ`, `titles_templ.go`, `titles_test.go`.
  - Routes: `GET /titles`, `GET /titles/{id}`.
  - `/titles`: SSR flat list of 41 titles, page size 50, `q` name filter; each row renders `[<raw title>]` link to `/titles/{id}` (`data-notthott="title:<id>"`) with every `%s` inside a code/mono span (zero inserted whitespace; `TitleText`/`TitleBracket` are Go `templ.Component` helpers), plus `How to earn: not recorded` honest gap; page-level disclosure that no quest link can be shown; single `tooltips.js`; JS-off pager + honest out-of-range/empty states.
  - `/titles/{id}`: h1 raw title with `%s` code span; `How to earn` honest gap card; fields table (all statements, human labels: `Name`, `Alternate name`, `Title mask`, `Flags`; flags decoded via WoWDBDefs; raw in drawer); 404/400; one `tooltips.js`.
- **NEW `head/internal/surfaces/events/`** — `events.go`, `events.templ`, `events_templ.go`, `events_test.go`.
  - Routes: `GET /events`, `GET /events/{id}` (world events = client `Holidays`/`holiday` kind).
  - `/events`: SSR list of 23 world events, page size 50, `q` name filter; rows carry `[Name]` link to `/events/{id}` (`data-notthott="holiday:<id>"`), `Duration <n>`, `Flags: <decoded label>`; 5 honest empty names (`[(name not available)]`); single `tooltips.js`; JS-off pager + honest out-of-range/empty states.
  - `/events/{id}`: h1 name/`(name not available)`; hero meta `World event #id · Duration <n> · Flags: <decoded>`; fields table renders every holiday statement with human labels (`Name`, `Duration`, `Flags`, `Region`, `Looping`, `Holiday name ID`, `Holiday description ID`, `Priority`, `Calendar filter`, `Calendar flags`, `Calendar dates`, `Texture file IDs`, `Duration 1..9`) and per-row drawers with raw JSON; flags/calendar flags/region decoded from the pinned export's WoWDBDefs; neutral labels for undocumented/packed fields; 404/400.
- **ONE wiring file `head/cmd/notthott/main.go`** — 3 import lines and 3 `Routes()` entries (`events.Routes()`, `mounts.Routes()`, `titles.Routes()`); no other wiring file exists.
- **NEW `scripts/verify_breadth_surfaces.sh`** (`100755`) — described below.
- **NEW `docs/evidence/BREADTH-SURFACES-PARITY-2026-12-27.md`** (this record; the only new `.md`).

## ForeverDB parity table (MET / BEAT)

| # | Requirement / ForeverDB item | Verdict | Evidence |
|---|---|---|---|
| 1 | `/mounts` icon + name + speed + source rows | **MET** | 144 rows, 123 self-hosted icons + 21 honest placeholders, name 139 + 5 honest empties, derived speed on all 144, source text raw (explicit empty disclosed) — compared to `/tmp/fdb_mounts.png` |
| 2 | `/mounts` detail links all statements with human labels | **MET/BEAT** | `/mounts/{id}` renders all 9–11 statements, human labels, raw JSON in drawers, `/spells/{source_spell_id}` link with `data-notthott`; ForeverDB does not show per-field provenance |
| 3 | `/titles` all titles with client-rendered `%s` | **MET** | 41 rows, raw `%s` in code/mono span (tested 41/41), no invented personalization |
| 4 | `/titles` how-to-earn | **MET (honest gap)** | held export has no quest/unlock column; honest "not recorded" + 0 fabricated quest links (SQL verified 0 quest props). ForeverDB shows how-to-earn from external sources — parity gap is a data-source follow-up, never faked |
| 5 | `/titles` male/female forms | **PARTIAL data** | 40/41 identical in this build; differing alternate held for 1 (1312) and rendered on detail. ForeverDB displays both forms; emitting Name1 always would need an importer change (follow-up) |
| 6 | `/events` list: name, duration, flags decoded to human labels, honest empties | **MET** | 23 rows, 5 honest empties, duration SQL-exact, flags decoded via export WoWDBDefs (`No flags` / `Is regionwide` / `Is regionwide · Don't show in calendar`), raw values in drawers |
| 7 | `/events` detail same pattern | **MET** | all holiday statements with human labels + drawers; calendar flags/region decoded; undocumented codes/packed dates neutral + raw in drawer |
| 8 | 12px floor, `[Name]` link style, density budget, honest empty states, 404/400, human labels, breadcrumbs | **MET** | Playwright 1440/390: font_min 12, 0 bad, 0 pageerrors, overflow 0; density readings 430/538/366 <= 800; 404/400 tests + script; 0 snake_case visible |
| 9 | Per-field provenance drawers | **BEAT** | every statement row has `details.prov-drawer` with raw JSON + layer/source/build; ForeverDB has no per-field provenance |
| 10 | JS-off SSR | **BEAT** | full pagination/filter/list/detail work with JS off (no htmx needed; Playwright networkidle renders full HTML; pagination is plain links) |
| 11 | No ads / tracking / cookie banner | **BEAT** | zero ads/trackers/cookie banner (ForeverDB screenshot carries both affiliate ads and a cookie consent modal) |
| 12 | Self-hosted icons (no hotlinking) | **BEAT** | `/icons/<fdid>.png` served from the local read-only sidecar; no third-party image hosts |
| 13 | No API routes (`openapi.json` 0 diff) | **MET** | `Routes()` contains only HTML routes; details link into existing `/spells/{id}` |

## Allowlist / diff discipline

Changed paths (15; exact allowlist):

1. `docs/evidence/BREADTH-SURFACES-PARITY-2026-12-27.md` (new)
2. `head/cmd/notthott/main.go` (wiring: +3 imports, +3 route entries)
3. `head/internal/surfaces/events/events.go` (new)
4. `head/internal/surfaces/events/events.templ` (new)
5. `head/internal/surfaces/events/events_templ.go` (new, regenerated from `head/`)
6. `head/internal/surfaces/events/events_test.go` (new)
7. `head/internal/surfaces/mounts/mounts.go` (new)
8. `head/internal/surfaces/mounts/mounts.templ` (new)
9. `head/internal/surfaces/mounts/mounts_templ.go` (new, regenerated from `head/`)
10. `head/internal/surfaces/mounts/mounts_test.go` (new)
11. `head/internal/surfaces/titles/titles.go` (new)
12. `head/internal/surfaces/titles/titles.templ` (new)
13. `head/internal/surfaces/titles/titles_templ.go` (new, regenerated from `head/`)
14. `head/internal/surfaces/titles/titles_test.go` (new)
15. `scripts/verify_breadth_surfaces.sh` (new, `100755`)

Zero diff: every other package (`talents/` T4b, `pipeline/`, `askengine/`, `trainers/`, `releases/`, `records/`, `render/`, etc.), `openapi.json`, `toolkit/`, any `.py`, doc-lint manifests, all pre-existing `*_test.go`, root docs. `templ generate` ran from `head/` and touched only the three new packages (no sibling `_templ.go` changed).

## Verification gates (measured)

- `gofmt -l head/internal/surfaces/mounts head/internal/surfaces/titles head/internal/surfaces/events head/cmd/notthott/main.go`: clean (no output).
- `cd head && go build ./...`: exit 0. `go vet ./internal/surfaces/mounts/ ./internal/surfaces/titles/ ./internal/surfaces/events/`: exit 0.
- `cd head && NOTTHOTT_DSN="dbname=oracle_v3_mega_2dbf92d8 user=notthott host=/var/run/postgresql" PGOPTIONS='-c default_transaction_read_only=on' go test -count=1 ./...`: **exit 0** (46 packages `ok`, 0 FAIL; new packages `mounts`, `titles`, `events` each 6 tests PASS = 18 new tests; no pre-existing `*_test.go` edited).
- Read-only SQL: `SELECT count(*) FROM public.statements` = **868,731**; entities `mount` 144 / `title` 41 / `holiday` 23 (statements 1303 / 111 / 200).
- `check-sha.sh 3ba9de5f…`: `verdict MATCH` (live HTTP 200, deploy.commit + manifest code sha = base; prod is the card's base).
- `PORT=19063 bash scripts/verify_breadth_surfaces.sh`: **exit 0**, `SUMMARY pass_count=71 fail_count=0`; port 19063 released after run.
- `PORT=19342 bash scripts/verify_breadth_surfaces.sh`: **exit 0**, `SUMMARY pass_count=71 fail_count=0`; port 19342 released after run.
- Pre-fix live prod (`EXTERNAL_BASE=http://127.0.0.1:8123 PORT=19064 bash scripts/verify_breadth_surfaces.sh`): **exit 1**, `SUMMARY pass_count=17 fail_count=54` (prod returns 404 for `/mounts`, `/titles`, `/events`; deterministic, recorded).
- Verify highlights (both port runs): `mounts_total_matches_sql_144 rendered=144 sql=144`; `mounts_page_rows_le_50 pages=3 counts=[50, 50, 44]`; `mounts_full_sweep_ids_match_sql collected=144 unique=144 dups=0`; `mounts_sample_10_name_icon_source_sql_exact errs=[]`; `mounts_icons_match_sql_and_sidecar rendered=35 unique srcs / placeholders=21 errs=[]`; `mounts_speeds_match_client_export_join rows=144 errs=[]`; `mounts_rendered_icons_get_200 checked=35 bad=[]`; `mount6_spell_link_458_works attr='spell:458' spell_http=200`; `titles_rows_41`; `titles_percent_placeholder_client_text_code_span errs=[]`; `titles_quest_links_sql_exact gathered=0 sql_quest_props=0`; `events_rows_23`; `events_honest_empty_names_5 rendered=5`; `events_flags_decoded_vs_sql_enum errs=[]`; `events_durations_vs_sql errs=[]`; `event62_decoded_values_match_export_definition errs=[]`; 3 bad-ID 404s pass; Playwright all 6 index layouts pass (`font_min=12 font_bad=0 overflow=0 errs=0`), `tip_ready=True` on all 6, `/mounts` 50 imgs naturalWidth>0, `/mounts/6` hover tip visible + `/api/v1/spells/458` 200 + Escape hides at 1440 and 390.
- Official density CLI (`PYTHONDONTWRITEBYTECODE=1 python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:19063 --budget toolkit/density-budget.json --json`): exit 0, `ok: true`, `breaches: []`, 13/13 rows `status: "ok"`. `measure_html` readings for the new index pages: `/mounts` 430, `/titles` 538, `/events` 366 (all <= 800 reading cap).
- Impeccable (`TMPDIR=/tmp/imp-tmp …/impeccable detect <url> --no-advisory --json --viewport <vp>`): `/mounts`, `/titles`, `/events` at 1440×900 and 390×844 -> rc 0, `[]` findings (0 non-advisory on all 6 runs). Without `--no-advisory` at 390×844: only 1–2 advisory `straggler` findings per page (em-dash/footer-style last-line stragglers), 0 non-advisory.
- `cd toolkit && PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v`: exit 0, 9 tests OK; `python3 scripts/doc_lint.py`: exit 0; `references/doc-lint-manifest.json` and `toolkit/doc-lint-manifest.json` 0 diff.
- `git diff --check 3ba9de5f…`: 0; 0 untracked files after commit; worktree clean; branch pinned at `backup/bsurf-candidate`.
- Visual review: 1440 screenshots of `/mounts`, `/mounts/6`, `/titles`, `/events` and a 390 screenshot of `/mounts` were reviewed with the vision tool (house dark palette, icon tiles, row density, bracket links, `%s` code spans, provenance summary chips); screenshots were temp-only and removed.

## Measured limits & follow-ups

1. **Nav/discoverability (no nav edit, `render/` FORBIDDEN diff):** `/mounts`, `/titles`, `/events` are not linked from the primary nav (`render/render.go` `NavLinks()`) nor the home kind grid (`home/`, forbidden). Follow-up: add nav/kind-grid entries in the render/home slice.
2. **Mount icon sidecar gap (16 Forever-new FDIDs):** 16 mounts reference FDIDs absent from `/home/ian/notthott-icons/` (list above); they render honest placeholders. Follow-up: extract those 16 FDIDs into the sidecar (data/art lane outside this repo). Note: `/mounts/{id}` spell tooltips still fetch `/api/v1/spells/{id}` normally.
3. **Titles how-to-earn gap:** pinned build's `CharTitles` has no quest/unlock/achievement column; the surface renders the gap honestly and fabricates no quest links. Follow-up: only if a license-clean, build-pinned source for title acquisition exists (data-source acquisition lane).
4. **Titles male/female forms:** `CharTitles.Name1_lang` is identical to `Name_lang` on 40/41 and differs on 1 (1312); the importer emits `name_alt` only when different, so the surface shows the alternate only for 1312. Follow-up: emit `Name1_lang` always in `breadthimport` if ForeverDB-style dual-form display is wanted.
5. **Mount speed derivation lives in the surface package:** the PG statement store holds no speed statement, so speed is derived from `mount_type_id` through the pinned export's capability/aura join (rule + map in `mounts.go`, verified against the export). Follow-up: if a future importer emits a speed statement, the surface should read that statement instead of the static map.
6. **Events undocumented/packed fields:** `calendar_filter_type` has no documented enum; `dates` are packed u32 client values (no export decode); `duration` unit is undocumented. All render neutral labels + raw values in provenance drawers (never guessed).
7. **Tooltips on `/titles` / `/events`:** the shared `embed/tooltips.js` KINDS map covers item/spell/quest/npc/object only (embed/ is forbidden diff) and titles/events have no API routes; the script is loaded and initialized once on every page and hover is verified on `/mounts/6`'s `/spells/458` link. No API kind exists to hover on titles/events index rows by design.
8. **Density:** the official budget file has no rows for the three new routes (editing manifests/budgets is forbidden); new pages were measured with `density_budget.measure_html` and stay within the 800-reading cap (430/538/366).
9. **No API routes:** `openapi.json` 0 diff; detail pages link into existing `/spells/{source_spell_id}` only.
