QA ROUND 66 — Wave 5 adversarial QA (zone spawn layers / full build diff / public corrections log) + §4 sign-off
deployed_sha   59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb
target_sha     59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb
manifest_code  59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH

# QA-UX-ROUND-66 — adversarial QA on Wave 5 (`fdb-wave-5`, PR #305) and §4 feature-parity sign-off

**Overall verdict: GREEN — 0 confirmed REDs.** No new GitHub issues filed. Owner PR #279 never touched. Production and loopback traffic GET-only (the sole POST test ran against our own socket-checked spare-port server with a scratch `NOTTHOTT_AUDIT_LOG` copy; prod `corrections.jsonl` sha256 unchanged before and after QA). Deploy gate `verdict MATCH` at **OPEN, MID-RUN and CLOSE**; `/home/ian/notthott-serve/deploy.commit`, public `https://notthott.weedlun.me/api/v1/manifest` `code.sha` and local `http://127.0.0.1:8123/api/v1/manifest` `code.sha` all equal the target SHA at every gate.

- **W5-A Zone map spawn layers:** GREEN. Every plotted pin on `/zones/40`, `/zones/33` and `/zones/45` verified against independent SQL on `statements` (`layer='world:questie'`, `property='points'`, `map == zoneID`): 0 wrong-zone, invented, negative or `-1` sentinel coordinates, 0 duplicates, representative point (min `x` then min `y`) exact, `data-x-pct`/`data-y-pct` byte-identical to table cells, `cx`/`cy` consistent with viewBox, captions/totals exact, base `a.zone-pin` counts unchanged. Visual screenshot and live wheel zoom pass.
- **W5-B Full comparable-table build diff:** GREEN. Independent Python `sqlite3` confirms all `1,156` eligible tables and all `9` skipped tables/reasons exactly, 29 changed / 1,127 unchanged, `Hotfixes` 5,810 added IDs and clean pagination, exact 5-table full-row counts, exact sample field `from`/`to` numeric/raw values, page↔JSON 174/174 numeric cells on default summary, and expected 400s on invalid params.
- **W5-C Public corrections log:** GREEN. Live log `count == returned == HTML rows == 1`, `submitter` value and keys absent from public HTML/JSON, statuses folded identically to `/admin/corrections`, XSS escaped on synthetic test, `ReviewerSecret42` absent, 25/page pagination clean, form byte-identical to pre-W5, prod audit log sha256 unchanged.
- **Gates, 9 native scripts, Method M, Chromium, impeccable:** `go build ./...` rc 0; `go test -count=1 ./...` 37 packages `ok` (5 no-test-file packages, 0 FAIL, rc 0); `apiv1` tests rc 0; `doc_lint` 9/9 OK; 9 native scripts exit 0 with **146 PASS / 0 FAIL**; Method M exit 0 (13/13 rows `ok`); 10/10 Chromium viewport checks pass; impeccable 0 non-advisory findings.
- **§4 sign-off:** all **29** rows reviewed on exact SHA `59d0956…`; **2 verdict cells updated** (`Build changelog` → `**exists (live)**`, `Corrections` → `**exists (live)**`), **27 unchanged** (including 6 `skip`, `Pets` `**wait-for-data / skip**`, and `Buffs & nerfs` `**wait-for-data**`); **5 Evidence cells replaced** (the 4 live-changed rows + `Buffs & nerfs` whose Evidence falsely claimed `/diff` was only live-vs-era). `FEATURES.md` itself was NOT edited by QA.

## Gate checks (OPEN, MID-RUN, CLOSE — all MATCH)

Target = `59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb` (`59d0956 Add zone spawn map layers, full comparable-table build diff, and public corrections log (#305)` on `origin/main`).

| Gate | Time (UTC) | `check-sha.sh` verdict | `/home/ian/notthott-serve/deploy.commit` | Public `/api/v1/manifest` `code.sha` | Local `127.0.0.1:8123` `code.sha` |
|---|---|---|---|---|---|
| OPEN | `2026-12-26T15:25Z` (run started `15:24:47Z`) | `MATCH` (exit 0) | exact target | exact target | exact target |
| MID-RUN | `~2026-12-26T15:30Z` (after live W5-C JSON/HTML checks) | `MATCH` (exit 0) | exact target | exact target | exact target |
| CLOSE | `2026-12-26T15:33:17Z` | `MATCH` (exit 0) | `59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb` | same exact | same exact |

All three `check-sha.sh` printed header blocks were identical:
```text
deployed_sha   59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb
target_sha     59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb
manifest_code  59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Data provenance from live `/api/v1/manifest`: `build.version` `1.60.1.71619`, `build.build_key` `2544a6cbf19971cf97258bcc87b3285c`, `build.source` `statement-model`, `locale` `enUS`, `export.statement_count` `713,466` (`export.exported_at` key not exposed), `hotfix.status` `not_recorded` (`hotfix.dbcache_sha256: null`), `release.id` `v2026.12.3`, `release.policy` `live_vs_era`, `release.matches_served` `true` (public and loopback). OpenAPI `/api/v1/openapi.json` is OpenAPI `3.1.0` with **30 paths**.

## 1. W5-A Zone map spawn layers (`zones/` + `verify_zone_map_spawn_layers.sh`)

### Which SQL layer the code queries (layer-mismatch check)
Source inspection of `zone_spawn.go` (`zoneSpawnSQL`) and live `PinNote`/caption layer strings:
- Code queries table **`statements`** with **`s.layer = 'world:questie'`** AND `s.kind = 'npc_spawn'` / `'object_spawn'` AND `s.property = 'points'`, filtered `EXISTS (... e.value->>'map' = $zoneID)` and again `e.Map != zoneID` in Go — **not** `v_field_provenance`. Display names resolve from `statements` `kind IN ('npc','object')`, `property='name'`, preferring `world:questie` then highest `rank`.
- Live caption cites `(world:questie; ...)` and `PinNote` cites `world:questie` explicitly — the layer named to users matches the layer queried.
- Cross-check against `v_field_provenance`: for all three tested zones, the exact distinct entity count with ≥1 valid `[0,100]` point on `map=zoneID` is **identical** between `statements` (`world:questie`) and `v_field_provenance` (no hidden winning-layer divergence): zone 40 **121 vs 121**, zone 33 **285 vs 285**, zone 45 **146 vs 146**.

### Zone selection and independent ground-truth checks
Zones tested: **`40`** (Westfall, UiMap 1436), **`33`** (`map=33`, UiMap 1434 — also 2nd most object-rich in SQL with 2,399 raw object point entries) and **`45`** (object-rich zone found via SQL — highest raw object point count **2,827**, UiMap check: `det.UIMapID` set and map art rendered; zone 45 distinct counts below). Each zone tested at all 5 modes `npc` (default, bare URL), `none`, `object`, `both`, and `bogus`.

| Zone | Mode | HTTP | Spawn circles | Companion `<tbody>` rows | Base `a.zone-pin` count | Distinct totals (SQL = caption) | Errors |
|---|---|---:|---:|---:|---:|---|---:|
| 40 (Westfall) | `npc` (bare `/zones/40`) | 200 | 80 | 80 | 1 | NPC 80 of 121 (1,426 valid points) | 0 |
| 40 | `none` | 200 | 0 | 0 | 1 | spawn layers off — 1 dungeon/vendor pin only | 0 |
| 40 | `object` | 200 | 60 | 60 | 1 | objects 60 of 130 | 0 |
| 40 | `both` | 200 | 140 | 140 | 1 | 80 of 121 NPCs and 60 of 130 objects | 0 |
| 40 | `bogus` | 200 | 80 | 80 | 1 | falls back to `npc` (selected `<option>` = `npc`) | 0 |
| 33 | `npc` / `none` / `object` / `both` / `bogus` | all 200 | 80 / 0 / 60 / 140 / 80 | same as circles | **6 in all 5 modes** | NPC 80 of **285** (2,098 pts); obj 60 of **211** | 0 |
| 45 | `npc` / `none` / `object` / `both` / `bogus` | all 200 | 80 / 0 / 60 / 140 / 80 | same as circles | **1 in all 5 modes** | NPC 80 of **146** (1,262 pts); obj 60 of **113** | 0 |

Per-pin assertions passed on **all 1,080 rendered spawn circles** across the 15 pages (360 circles per zone × 3 zones):
- **0** wrong-zone pins (every `(entity_id, data-x-pct, data-y-pct)` resolved to that zone's `map == zoneID` SQL set), **0** invented coordinates (every point equalled the SQL independent min-`x`-then-`y` representative within the `%.2f` rounding step, 0.005), **0** `-1` sentinels or out-of-`[0,100]` values, **0** duplicate entity IDs, **0** non-capped sets: top-80 NPC and top-60 object ID sets exactly equal SQL sorted `(Name, numeric ID, ID string)` prefix after cap on all applicable modes.
- **0** `data-x-pct`/`data-y-pct` vs table `<td>` text mismatches (byte-identical strings); **0** SVG `cx/vbW` vs `x/100` inconsistencies (within rounding tolerance; viewBox `0 0 1002 668` on Westfall).
- Every plotted circle carries `data-base-r` and `data-base-stroke`; `<g class="zone-spawn-pins">` appears **after** the original `a.zone-pin` group in DOM string order (base pin idx 6,229 < spawn group idx 6,615 on Westfall).
- `map_layers` `<select>` options are exactly `npc`, `object`, `both`, `none` and selected option matches effective mode (including `bogus` → `npc` HTTP 200 fallback).
- `map_layers=object` links are exclusively `/objects/` links; `npc` exclusively `/npcs/`.

### Westfall visual spot-check (1440×900 Chromium screenshot)
Screenshot of live `/zones/40?map_layers=both` map element captured from Chrome for Testing (`1440×900`, `/tmp/qa66_westfall_both_map.png`) and visually inspected:
- Westfall coastline ("The Great Sea" on the left/west edge, Elwynn Forest and Duskwood to the right/east, labels Jangolode Mine, Saldean's Farm, Moonbrook, Westfall Lighthouse) aligns with pin geography.
- Blue NPC pins and gold object pins are distributed across the Westfall landmass — western coastline farms, Jangolode area upper-left, Saldean's Farm mid-upper, Moonbrook lower-center-left — **not crammed into the top-left corner and not shifted off the coastline/map art**. SQL spot cross-reference: Defias Pillager/Looter reps around `(28.83–28.93, 43.03–43.04)` (west-central coast road), Defias Magician/Watchman `(39.19, 77.55)` (Moonbrook area), Defias Tower Patroller/Sentry `(70.3, 74.2)` (southeast tower) match what is drawn on the map. Original green Deadmines entrance pin remains present (`a.zone-pin` count 1 unchanged).

### Links and `/api/v1/zones/40` non-regression
- 10 sampled spawn pin links (5 NPC `/npcs/7024, /502, /520, /596, /821` and 5 object `/objects/1166, /176573, /177791, /21701, /130666`): **HTTP 200 on 10/10 via loopback AND 10/10 via public** `https://notthott.weedlun.me`.
- `GET /api/v1/zones/40` returns **HTTP 200** JSON; `fields` has the **23 pre-existing keys** (`area_bit` … `zone_name`), **0** new spawn keys added to record `fields`, and all scalar values match SQL `v_field_provenance` (0 scalar mismatches) — pre-existing `fields` unchanged.

## 2. W5-B Full comparable-table build diff (`diff/` + `verify_build_changelog.sh`)

Independent Python `sqlite3` opened `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` and `wowf-1.60.1.71619.sqlite` read-only (`mode=ro`). Both hold **1,165** non-internal `sqlite_master` tables (`total_client_tables == 1,165`, `common_count == 1,165`). All 1,165 snapshot `tables` arrays are sorted by name ascending.

### Eligibility, skipped tables, totals and hashes
| Metric | Independent Python | Served JSON `/diff?mode=build&format=json` | Match |
|---|---:|---:|---|
| `tables_compared` / JSON `tables` array length | 1,156 (exact set equality with JSON names) | 1,156 (`len(tables) == 1,156`) | YES |
| `tables_changed` (non-zero `added+removed+modified`) | 29 | 29 | YES |
| `tables_unchanged` | 1,127 (`1156 - 29`) | 1,127 | YES |
| `tables_skipped` | 9 | 9 | YES |
| `tables_compared + tables_skipped == total_client_tables` | `1156 + 9 = 1165` | `1165` | YES |
| `skipped_tables` names & reasons | matched via `PRAGMA table_info` all 9 | exact 9 entries | YES (`skipped_exact_match: true`) |
| `snapshot_a_sha256` / `snapshot_b_sha256` | match Python `sha256sum` of both 156 MB files | match | YES |

All 9 skipped tables and verified truthful reasons (checked `PRAGMA table_info` on both DBs: every one lacks an integer `ID` PK with `pk >= 1` and `INT` type on at least one side — in fact both):
- Client tables without integer `ID` PK (5): `LoreTextPublic`, `ModelFileData`, `ModifiedCraftingItem`, `TextureFileData`, `UIEventToast` — reason `no integer ID primary key`.
- Internal `_` metadata tables without integer `ID` PK (4): `_columns`, `_hotfixes`, `_meta`, `_tables` — reason `no integer ID primary key`. (0 skipped for `column list differs between builds` — the 1,156 comparable tables all have identical ordered column lists.)

### `Hotfixes` ID-set and pagination attack
- Independent Python `set(B.ID) - set(A.ID)` = **5,810 added IDs**, `set(A.ID) - set(B.ID)` = **0 removed**.
- Drill-down JSON `?mode=build&table=Hotfixes&format=json`: `added == added_total == 5,810`, `removed == 0`, `ids_cap == 1000` (documented cap `buildDiffJSONIDCap = 1000`), `len(added_ids) == 1,000` (bounded — no 5,810-item JSON memory blowup), list sorted ascending, **all 1,000 IDs ∈ Python `set(B)-set(A)`** and first 100 exactly equal `sorted(B-A)[:100]`.
- HTML drill-down `?mode=build&table=Hotfixes`:
  - Page 1: HTTP 200, 50 added `<li>` items = `sorted(B-A)[0:50]` (`94815`–`94864`, caption `Showing 1–50 of 5810 added`), `Removed` caption `Showing 0 of 0 removed`.
  - Page 2: HTTP 200, 50 added items = `sorted(B-A)[50:100]` (positions 51–100: IDs `94865`–`94914`, caption `Showing 51–100 of 5810 added`) — **page 1 and page 2 sets disjoint** and every ID ∈ Python `set(B)-set(A)`. (Note: page slicing is 50 per page on the HTML drill-down via shared `buildDiffPageSize = 50`; the card's "IDs 51–100" describes positions 51–100 of the sorted added list, which is exact.)

### Five-table independent full-row tuple comparison (summary AND drill-down JSON)
Full-row Python tuple compare across all non-`ID` columns (numeric `1 == 1.0` equivalence, NULL distinct, strings/bytes compared directly) matched both the `tables` summary entries and `?mode=build&table=T&format=json` drill-down fields (`added`, `removed`, `modified`, plus `rows_a`/`rows_b`/`net_delta`) **100%**:

| Table | Python `rows_a` → `rows_b` | Python `added` / `removed` / `modified` | Summary JSON match | Drill-down JSON match | Sample `from`/`to` verification |
|---|---|---|---|---|---|
| `SpellEffect` | `44,526` → `44,570` | **44 / 0 / 82** | exact | exact | **46/46** changed field `from`/`to` values across all 25 sample rows equal raw SQLite float/int values (shortest round-trip float formatting; e.g. float32-derived `0.6000000238418579` exact to SQLite float, integer-valued floats rendered `51.0`) |
| `SpellMisc` | `33,167` → `33,176` | 9 / 0 / 22 | exact | exact | 22/22 sample rows exact (every field tuple matched) |
| `BroadcastText` | `205` → `88` | **0 / 117 / 0** | exact | exact | `modified_sample == []` legitimately (0 modified rows); `removed_ids` all ∈ A and ∉ B verified (`removed_ids_all_in_A_not_B: true`) |
| `CooldownSetSpell` | `606` → `607` | 1 / 0 / 28 | exact | exact | 25/25 sample rows exact |
| `SpellCategories` | `11,080` → `11,084` | 5 / 1 / 3 | exact | exact | 3/3 sample rows exact |

- Cross-check to repo doc `docs/evidence/BUILD-REPIN-71542-TO-71619.md`: line `| SpellEffect | 44,526 | 44,570 | 82 | 126 | 82 |` matches live `44,526 → 44,570` and `82 modified` (and Python `+44` net matches doc text `SpellEffect (+44 net)`).
- **Note on card hint vs measurement (harness note, NOT a defect):** card text said "`BroadcastText` (has 78 removed...)". Both independent Python and live served JSON/SQL on this pinned pair (`71542` → `71619`) measure **`117` removed, `0` added, `0` modified** (`rows_a=205`, `rows_b=88`, `net_delta=-117`) — served data is internally consistent and exact against the SQLite ground truth; `78` was a stale hint (likely from an intermediate re-import pair). Every shown `removed_ids` entry is in A and not in B.
- Note on truncation format: Go's `buildDiffTrunc(s, 60)` keeps **60 runes + `…`** (61 runes total on truncated strings); our exact-string comparison accounted for that and for Go's shortest-round-trip `'g'` float formatting.

### `bfilters` `<select name="table">`, Page↔JSON, edge cases, Era non-regression
- Default `/diff?mode=build` `<select name="table">` has **30 options** (`value=""` "All compared tables" + the 29 non-zero-change tables); **0 zero-change tables appear as options** (`zero_change_table_in_opts: []`). On `unchanged=1` view the select lists all 1,156 comparable tables (+ `""` = 1,157 options).
- Default summary `#builddiff-summary` `tbody tr`: **29 rows**, row names and order identical to JSON non-zero subset; **174/174 numeric cells** (`29 × 6` across `rows_a`, `rows_b`, `net_delta`, `added`, `removed`, `modified`) match JSON with **0 mismatches**.
- `1,127` unchanged disclosure: live HTML explicitly states `29 tables have row or value changes, 1127 comparable tables have zero changes, 9 tables skipped.` and renders `<summary>Unchanged comparable tables (1127 with zero changes)</summary>` listing the 1,127 zero-change rows inside a collapsed `<details>`, plus a link `/diff?mode=build&unchanged=1` ("Show all comparable tables (including unchanged)") to the paginated view. The unchanged count is displayed explicitly and equals `1,156 − 29`.

| Check | HTTP | Measured result |
|---|---:|---|
| `?mode=build&unchanged=1&page=1` | 200 | 50 rows == JSON `tables[:50]`, all 300 numeric values match, caption `Showing 1–50 of 1156 comparable tables` |
| `?mode=build&unchanged=1&page=24` (last page = ceil(1156/50) = 24) | 200 | **6 rows** == JSON `tables[1150:1156]`, all numeric values match, caption `Showing 1151–1156 of 1156 comparable tables` |
| `?mode=build&unchanged=1&page=999` | 200 | 0 rows, `expected_slice_len` 0, **0 inverted `start–end` ranges** body-wide, caption `Showing 0 of 1156 comparable tables`, `Back to page 1` link present (href `/diff?mode=build&page=1&unchanged=1`) |
| `table=Map` (unchanged table drill-down) | HTML 200 / JSON 200 | JSON `added: 0, removed: 0, modified: 0`, HTML `Added 0` |
| `?mode=build&table=Foo` | **400** | `table is not one of the compared build-diff tables`, no panic/stack trace |
| `?mode=build&page=0` and `page=-1` (and `unchanged=1&page=0`) | **400** each | `page must be a positive whole number`, no panic/stack trace |
| Default `/diff` (Era) | **200** | Pre-existing Forever-vs-Classic Era page (`Client build-to-build comparison` absent from default Era HTML) |
| `/api/v1/diff` | **200** | `policy: "live_vs_era"` |

### Cold vs warm timing (`compute_ms` and wall time)
- Live server warm `format=json` wall time: **4.34 ms** (server cache already warm; its cached `compute_ms` recorded the cold compute **5,673 ms**).
- Fresh spare server process (our exact-SHA binary, socket-bind-verified free port, verified serving manifest `code.sha` = target) first cold hit to `/diff?mode=build&format=json`:
  - **Cold:** HTTP 200, **`compute_ms` 5,663 ms**, wall time **5,667.71 ms** (scans all 1,156 tables single-flight).
  - **Warm:** wall times across 3 consecutive requests **1.83 ms, 1.50 ms, 1.47 ms** (`compute_ms` field retains cached `5663` ms from initial compute — expected cache semantics).

## 3. W5-C Public corrections proposal log (`corrections/` + new script)

### Live public & loopback results (identical on both)
| Assertion | Measured |
|---|---|
| `GET /corrections` and `/corrections?format=json` HTTP | 200 / 200 on public and loopback |
| JSON `count` / `returned` / `page` / `page_size` | `1` / `1` / `1` / `25` |
| HTML `<tr data-public-proposal="1">` count | **1** (`== returned == count`) |
| JSON `status` / row `data-status` / `/admin/corrections` row status cell | `open` / `open` / **`open`** (all three agree; admin 4th `<td>` verified `open`) |
| `status_label` and HTML status cell | `Pending review` and `Pending review (unreviewed — not applied)` (`(unreviewed — not applied)` note present) |
| `current` / `proposed` / `evidence` HTML `<td>` vs JSON string | **byte-equal on all 3**: `Thunderfury, Blessed Blade of the Windseeker` / `x` / `y` (all under 80/100-rune truncation limits so untruncated) |
| Record link and target status | `/items/19019` (label `Item #19019`) — GET **200** on public and loopback |
| Privacy caption in HTML | present (`Submitter and reviewer names are not published...`) |

### Privacy attack (real prod submitter + synthetic secrets/XSS)
- Prod JSONL (`/home/ian/projects/notthott/toolkit/corrections.jsonl`) `submitter` read read-only: 5-character string `"local"` (not email-like; no full PII exposed beyond noting the value here). Its occurrence count in public `/corrections` HTML body = **0**, and in `/corrections?format=json` body = **0** (also 0 on loopback). Neither `"submitter"` nor `"reviewer"` key appears anywhere in public JSON objects (string scan and object inspection — `publicLogEntry` has neither field).
- **Spare-server synthetic log attack** (28 synthetic proposals — 24 `item`, 4 `spell` — + 3 review records written only to `/tmp/qa66-spare/audit.jsonl` via `NOTTHOTT_AUDIT_LOG` on a socket-bind-tested free port serving manifest `code.sha` = exact target):
  - Secrets `ReviewerSecret42`, `SubmitterSecret99`, `ReviewerNoteSecret42`, `NoteSecretReviewerNote`: **all `false` (0 occurrences) in public log HTML AND JSON**; `"submitter"` and `"reviewer"` keys absent from JSON.
  - XSS payloads `<script>window.__xss1=…</script>`, `<img src=x onerror=window.__xss2=…>`, `<svg onload=window.__xss3=1>` and `<b>field</b>`: **0 raw unescaped tags in HTML** (`<script>window.__xss1` false, `<img src=x onerror=` false, `<svg onload=` false) and HTML-escaped `&lt;script&gt;` entities present. JSON body legitimately carries data strings with `application/json` content type.
  - Review fold: statuses `approved` (`Approved`), `rejected` (`Rejected`), `declined` (`Rejected`) folded exactly from review records and matched expected on all 28 rows; **public JSON statuses == admin statuses on 28/28 proposals** (`expected_status_match_all28: true`, re-verified with proper `<tr>`-anchored admin parser).
  - HTML `<td>` text vs JSON `current`/`proposed`/`evidence` equality on **all 25 page-1 rows** (`true`); max JSON string lengths measured **80 / 80 / 100** runes matching `publicLogTruncate` limits (79 chars + `…` for 80 limit, 99 + `…` for 100).
  - Pagination: `count == 28` across pages, page 1 `returned == 25` (HTML rows 25, caption `Showing 1–25 of 28 proposals`), page 2 `returned == 3` (HTML rows 3, IDs disjoint from page 1), `page=99` `returned == 0` with `proposals: []`, caption `Showing 0 of 28 proposals`, **0 inverted ranges**, `Back to page 1` link present. `log_kind=item` → `count=24, returned=24`; `log_kind=spell` → `count=4, returned=4`.
  - Spare-only POST: a POST `/corrections` with the exact current DB value returned **HTTP 200** and appended the test proposal to the **scratch** audit log (`in_scratch_log: true`). (An earlier attempt with deliberately wrong `current` got HTTP 400 `Current value does not match` — confirms optimistic-concurrency current-value guard works on spare server too.)

### Live edge cases, form parity and JSONL hash integrity (all on public GET)
- `?format=json&page=2`: HTTP 200, `count == 1`, `returned == 0`, `page == 2`, `proposals == []`.
- `?page=2` HTML: HTTP 200, 0 rows, caption `Showing 0 of 1 proposals`, **0 inverted ranges**, `Back to page 1` present.
- `?log_kind=spell` (HTML and JSON): `count == 0`, `returned == 0`, `proposals == []`; HTML caption `Showing 0 of 0 proposals (0 proposals)` and honest empty note `No public correction proposals recorded yet.` present.
- `?log_kind=item`: `count == 1`, `returned == 1`, 1 HTML row. `?log_kind=bogus&format=json` falls back to `all` (`count == 1`).
- Submission `<form method="post" action="/corrections">` template slice is **byte-identical** between pre-W5 `0417051` and `59d0956` (git `corrections.templ` diff touches nothing inside the form, only appends `params.Log` section below). Rendered POST form fields on live HTML: `kind` (select), `id`, `field`, `current`, `proposed` (textarea), `evidence` (textarea), `notes` (textarea). **Never POSTed on production.**
- Prod `toolkit/corrections.jsonl` sha256: before `ae02a40edafe7847951b07107891e9a57e914dd1efcc5c2b251f75fbc362ddc6`, after all QA and spare tests `ae02a40edafe7847951b07107891e9a57e914dd1efcc5c2b251f75fbc362ddc6` — **unchanged**.
- Pre-existing observation (not new, disclosed in existing `FEATURES.md`): `/admin/corrections` is reachable by unauthenticated GET (200) and carries review forms; we only GET-probed it. Pre-existing policy disclosure, not a W5 regression.

## 4. Gates, native scripts (native ONLY), Method M, UX

### Repo diff scope (exact SHAs)
- `0417051..59d0956` contains two commits: `59d0956` (#305, Wave 5) and `eb90bc9` (#304, `docs: sync FEATURES.md §4 to QA-64/QA-65 sign-offs and commit QA reports`).
- `git diff --name-only eb90bc9 59d0956` (the Wave 5 code commit): **ONLY the 3 packages and 3 allowed scripts** — 7 files in `head/internal/surfaces/corrections/`, 4 in `head/internal/surfaces/diff/`, 6 in `head/internal/surfaces/zones/` (14 package files total) plus `scripts/verify_build_changelog.sh`, `scripts/verify_corrections_public_log.sh`, `scripts/verify_zone_map_spawn_layers.sh` (3 scripts).
- Full `git diff --name-only 0417051 59d0956` additionally lists ONLY `FEATURES.md` and `docs/evidence/QA-UX-ROUND-64-fdb-wave4.md`, `docs/evidence/QA-UX-ROUND-65-fdb-fix302.md` (all from the docs-only #304 commit — zero other code/docs outside scope).
- `openapi.json` **untouched** (empty diff stat); served OpenAPI has **30 paths**.

### Go build, tests, doc_lint (fresh detached worktree)
- Worktree `/tmp/wt-qa66-59d0956` detached at exact `59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb`, **removed after QA** via `git worktree remove --force` (verified `git worktree list` has no `qa66` entry, `/tmp/wt-qa66-59d0956` dir gone, 0 spare server processes remaining).
- `cd head && go build ./...` → **rc 0** (also built binary `notthott-go` for spare-server tests).
- `go test -count=1 ./...` → **rc 0**, **37 packages `ok`**, 5 packages `[no test files]`, **0 `FAIL` lines**, 0 panics.
- `go test -count=1 ./internal/surfaces/apiv1/...` → **PASS / rc 0** (`ok github.com/ianweedlun/notthott/head/internal/surfaces/apiv1 0.050s`).
- `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v` → **Ran 9 tests, OK (9/9 pass)**.

### 9 native scripts (native ONLY — GET-only source-verified before running)
Source inspection confirmed all 9 are pure GET (`method="GET"` or `urllib.request.urlopen` without body data / POST methods; `verify_zones_roster.sh` passed `BASE_URL=http://127.0.0.1:8123` so it probed loopback 8123 directly instead of spawning a child server). Run from exact-SHA worktree against `http://127.0.0.1:8123`. Legacy Python-head wrappers (`verify_zone_levels_z2.sh`, `verify_ask_wave2.sh`, `verify_ask_intents.sh`) were **not run**.

| Script | Exit code | PASS lines | FAIL lines |
|---|---:|---:|---:|
| `verify_zone_map_spawn_layers.sh` | 0 | 8 | 0 |
| `verify_zone_map_zoom_pin.sh` | 0 | 19 | 0 |
| `verify_zones_roster.sh` | 0 | 4 | 0 |
| `verify_coverage_maps_truth.sh` | 0 | 7 | 0 |
| `verify_build_changelog.sh` | 0 | 21 | 0 |
| `verify_corrections_public_log.sh` | 0 | 4 | 0 |
| `verify_record_maps_and_fields.sh` | 0 | 11 | 0 |
| `verify_quest_chain_steps.sh` | 0 | 51 | 0 |
| `verify_ask_map_accuracy.sh` | 0 | 21 | 0 |
| **Total (9 native scripts)** | **all 0** | **146** | **0** |

### `/coverage` DOM cell keys, release pins and `matches_served`
Verified via HTML `<td data-cell="..." data-status="...">` parsing on BOTH `https://notthott.weedlun.me` and `http://127.0.0.1:8123` (identical maps):
- Expected 6 `media_map` cells all `ok` — exact `data-cell` keys and statuses: `item.media_map: ok`, `spell.media_map: ok`, `npc.media_map: ok`, `object.media_map: ok`, `quest.media_map: ok`, `dungeon.media_map: ok`.
- **7th `ok` map cell explained:** `zone.media_map` is ALSO `data-status="ok"` — that is why prior string-based counting saw 7 rather than 6. The 10 `.media_map` DOM cells split cleanly into **7 `ok`** (above 6 + `zone.media_map`) and **3 `n-a` (`by_design`)**: `item_set.media_map: n-a`, `faction.media_map: n-a`, `reputation.media_map: n-a`. Zero unexpected statuses. (Raw `media_map` text substring count on page is 14 because legend/keys repeat; DOM `data-cell` keys are the source of truth above.)
- Expected 3 icon cells all `ok` — exact DOM keys: `item.media_icon: ok`, `spell.media_icon: ok`, `item_set.media_icon: ok`.
- Release pins on `/data-releases/v2026.12.3`: `data-status="match"` count = **7/7** on public and loopback. `/api/v1/manifest` `release.matches_served` = **`true`** on public and loopback.

### Method M density budget (public base)
Command run from exact-SHA worktree against public base: `python3 toolkit/scripts/density_budget.py --base https://notthott.weedlun.me --budget density-budget.json --json` → **exit 0**, `ok: true`, `breaches: []`, **13/13 budgeted rows `status: ok`**:

| Route | Reading words | Map label words (`max_map_label_words`) | `max_reading` | Status |
|---|---:|---:|---:|---|
| `/models/coverage` | 324 | 0 | 1500 | ok |
| `/zones/44` | 531 (budget 800; DOM 2,291; closed `<details>` 27) | **322** (`max` 600 — spawn pins stay within map-label cap) | 800 | ok |
| `/quests/5` | 292 | 0 | 487 | ok |
| `/npcs/2671` | 247 | 0 | 295 | ok |
| `/items/19019` | 296 | 0 | 440 | ok |
| `/items/733` | 240 | 0 | 397 | ok |
| `/ask?q=what+is+the+item+level+of+Worn+Shortsword%3F` | 139 | 0 | 158 | ok |
| `/ask?q=what+level+should+I+be+for+Uldaman%3F` | 164 | 0 | 164 | ok |
| `/` | 199 | 0 | 235 | ok |
| `/vendors/66` | 264 | 0 | 665 | ok |
| `/trainers/542` | 160 | 0 | 219 | ok |
| `/diff` | 242 | 0 | 800 | ok |
| `/data-releases` | 165 | 0 | 800 | ok |

### Chromium viewports and live JS zoom (`1440×900` & `390×844`)
Chrome for Testing (`/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome`) driven directly over CDP (Node 24 native `WebSocket`), isolated `--user-data-dir`, `Emulation.setDeviceMetricsOverride` with `mobile: false` applied before AND after every `Page.navigate`, against public `https://notthott.weedlun.me`:

| Route | Viewport | `innerWidth` | `scrollWidth` | `scrollWidth <= innerWidth + 2` |
|---|---|---:|---:|---|
| `/zones/40` | 1440×900 | 1440 | 1440 | PASS |
| `/zones/40?map_layers=both` | 1440×900 | 1440 | 1440 | PASS |
| `/diff?mode=build` | 1440×900 | 1440 | 1440 | PASS |
| `/diff?mode=build&unchanged=1` | 1440×900 | 1440 | 1440 | PASS |
| `/corrections` | 1440×900 | 1440 | 1440 | PASS |
| `/zones/40` | 390×844 | 390 | 390 | PASS |
| `/zones/40?map_layers=both` | 390×844 | 390 | 390 | PASS |
| `/diff?mode=build` | 390×844 | 390 | 390 | PASS |
| `/diff?mode=build&unchanged=1` | 390×844 | 390 | 390 | PASS |
| `/corrections` | 390×844 | 390 | 390 | PASS |

- **10/10 viewport checks PASS**, **0 runtime JS exceptions** captured via `Runtime.exceptionThrown`.
- **Live JS wheel zoom on new spawn pins (tested via CDP `Input.dispatchMouseEvent` `mouseWheel` on `/zones/40?map_layers=both`):** `/static/zonemap.js` initialized all 141 `circle[data-base-r]` elements (140 `.zone-spawn-pin` circles + 1 base pin). On a `.zone-spawn-pin circle`:
  - Initial: `r` attribute `18.22`, viewBox width `1002`, on-screen diameter `40.0403 px`.
  - After 1 wheel notch (`deltaY = -100`): `r` = `14.576` (`r` ratio **0.8000** = inverse of viewBox width ratio 1002/801.6 = **1.25x**), screen width `40.0403 px` (ratio **0.9999985**).
  - After 2nd notch: `r` = `11.661`, viewBox width `641.28` (`1002 / 641.28 = 1.5625x` total zoom, i.e. two `1.25x` steps), screen width `40.0411 px` (ratio **1.000018**). Constant screen size holds on the new spawn pins.
- Browser cleanup verified: `Browser.close`/SIGTERM + `rmSync` of profile — **0 `/tmp/qa66-chrome-prof-*` directories remaining** and **0 leftover Chrome processes** for our profiles. Spare servers terminated cleanly (`proc.terminate()` + `wait()` verified; 0 `/tmp/wt-qa66-59d0956/notthott-go` processes running).

### Impeccable detector (`4.13.20`) triage
Binary `/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable` (`--version` `4.13.20`), `TMPDIR=/tmp/imp-tmp ... detect <url> --json --viewport <vp>` on `https://notthott.weedlun.me/zones/40` and `/corrections`:
- `/zones/40` @1440×900: exit 0, **1 finding — all advisory-only (`severity: advisory`, `advisory: true`)**:
  - `shape-assembled-illustration` on `body` (`inline <svg> scene: 81 primitive shapes, ~1002x668px, 3 fill colors`). **Triage: WHITE / detector false-positive on a data-pin overlay.** The SVG is a pin layer over real Westfall terrain art (`<img>` map art — 3 fill colors are the 3 circle pin fills: blue NPC, gold object, green dungeon pin), not clip-art hero illustration. Pre-existing SVG architecture.
- `/zones/40` @390×844: exit 0, **3 findings — all `advisory: true`**:
  - `straggler` on `figcaption.text-xs.text-base-content/70` (`"1.60.1.71619"` alone on last of 2 lines — build version token).
  - `straggler` on `p.disclaimer.leading-relaxed` (`"countries."` — **pre-existing global footer**, tracked family in issue #258).
  - `shape-assembled-illustration` (same SVG pin-overlay heuristic).
  **Triage: WHITE** (cosmetic one-word wrap advisories; footer is pre-existing #258).
- `/corrections` @1440×900: exit 0, **1 finding — advisory**: `straggler` on `li:nth-of-type(3)` (`"attached."` — pre-existing review-steps list item text, untouched by W5-C).
- `/corrections` @390×844: exit 0, **3 findings — all advisory**: `straggler` on `li:nth-of-type(3)` (`"attached."` — pre-existing), `straggler` on the **new W5-C privacy caption paragraph** (`section.space-y-3 > p` — `"automatically."` alone on last of 4 lines, 21% of measure), and `p.disclaimer` (`"countries."` — pre-existing footer #258).
- **Overall impeccable triage: 0 non-advisory findings on any of the 4 scans.** One genuinely new cosmetic item from W5-C: the privacy caption's last word `"automatically."` wraps alone at 390px (`straggler`, advisory-only, cosmetic — **YELLOW-lite / WHITE cosmetic polish note**, does not justify a RED ticket; candidate for `text-wrap: pretty` or phrasing tightening in a future cosmetic batch alongside the pre-existing `figcaption`/`#258` footer stragglers). Pre-existing issue #258 (OPEN catch-all with straggler family item 2) noted — we did NOT modify or close #258 and did not file a duplicate issue.

## 5. §4 feature-parity sign-off on exact deployed SHA `59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb`

Reviewed all **29** §4 rows against measured evidence on this SHA and baseline verdict cells parsed directly from `FEATURES.md` at `59d0956` (29 keys matched). Outputs:
- `FEATURES-SECTION4-EDITS-QA66.json` — exactly 29 keys, every value bold `**...**`, zero `|` characters, zero `QA-` text inside cells, validated by round-trip load.
- `FEATURES-SECTION4-EVIDENCE-QA66.json` — full 3rd-column replacement Evidence strings for **5 keys** (`Zone pages`, `Interactive maps + pins`, `Build changelog`, `Buffs & nerfs`, `Corrections`), all ~186–221 words, single-paragraph Markdown, **0 `|` characters**, each citing `QA-UX-ROUND-66` and full SHA `59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb` with exact measured numbers. First-column names and 5th-column edge cells are NOT touched (and `FEATURES.md` was not edited by QA). Grep confirmed these 5 rows were the **only** §4 rows carrying now-stale phrases (`no client zone spawn layer`, `only 1 derived`, `layer toggles ... not surfaced`, `9 core`, `0 proposal`, `NOT build-over-build`).

### Verdict changes (2 rows changed, 27 unchanged)

| Row | Previous (`59d0956` `FEATURES.md`) | Signed-off (`QA-UX-ROUND-66`) | Justification from measured evidence |
|---|---|---|---|
| `Build changelog` | `**exists (live); parity needed on breadth**` | `**exists (live)**` | The exact `breadth` qualifier gap (9 core tables) is closed: all **1,156/1,156** structurally comparable tables (integer `ID` PK + identical column lists) compared, with the 9 non-comparable tables (5 lacking an integer `ID` PK + 4 internal `_` tables — physically unkeyable by ID, not cherry-picked omissions) listed by name and reason in UI and JSON. Independent Python verified eligibility 1,156 exact and 5-table counts exact; house 5th-column bar `All tables/cells, hashes, downloadable JSON` is met on comparable tables + hashes + full `tables` JSON. Per `FEATURES.md` §4 vocabulary (`exists (live)` = "we have the surface today, often narrower"), narrower remaining scope is disclosed explicitly in Evidence rather than hidden: single fixed pinned pair `71542 → 71619` (no ForeverDB 25-build series selector), raw DB2 values rather than per-entity summary rollups, and modified drill-down sample capped at 25 rows / 4 changed fields / 60-rune display truncation. |
| `Corrections` | `**exists (live); parity needed on public log**` | `**exists (live)**` | Both exact causes of the `parity needed on public log` qualifier are closed: the public page no longer renders 0 log rows (it renders the folded public log, `count=1` matching the audit log and 1 HTML row on live) and JSON parity exists (`/corrections?format=json` returning `count`/`returned`/`proposals` matching HTML on live and 28-row synthetic). Privacy exclusion of submitter/reviewer names is documented policy (`no accounts` edge, honest caption), unreviewed status is shown truthfully (`Pending review` + `unreviewed — not applied`), and XSS/fold/pagination verified. Narrower scope disclosed in Evidence: no public timestamp column or notes display, JSON at `/corrections?format=json` rather than `/api/v1/corrections`/OpenAPI, and same-day review cadence unmeasured (`exists (live)` = surface live, often narrower). |

### Explicit non-changes (judged strictly, no inflation)
- **`Zone pages` → stays `**exists (live); parity needed on depth**`**: W5-A delivers real NPC/object spawn layers and toggles (big improvement over 1 derived pin), but ForeverDB's depth here includes flight masters, rares, town/service guide overlays and zone guide prose depth — none of those is surfaced (measured: only `world:questie` `npc_spawn`/`object_spawn` layers added; `map_layers` options are strictly `npc`, `object`, `both`, `none`). Evidence cell updated so it no longer claims "no client zone spawn layer".
- **`Interactive maps + pins` → stays `**exists (live); parity needed on depth**`**: ForeverDB column cell explicitly specifies `flight/service/rare layers` — flight master, service and rare overlays are still absent, as are zone quest-guide overlays. Spawn-layer toggles close part of the layer-toggle gap but not the flight/service/rare layer gap. Evidence cell updated to remove stale "plots only 1 derived dungeon-entrance pin ... layer toggles not surfaced" prose.
- **`Buffs & nerfs` → stays `**wait-for-data**`** (NOT flipped to `skip` or `exists`/`we already beat`): raw client build-over-build deltas ARE now queryable on `/diff?mode=build` for one pinned pair (so Evidence text saying `/diff` is only `live_vs_era` was stale and is replaced). However house edge rule is `Reproducible rule + raw values over editorial` and ForeverDB's offering is `Auto from posts + client, conflicts shown`: there is still no reproducible buff-vs-nerf polarity/classification rule, no post-vs-client conflict surfacing, and no multi-build pinned series beyond one pair. Raw unlabelled value diffs alone do not make a buff/nerf feature, so we do not flip the verdict.
- **Skip rows untouched:** **6** pure `**skip**` rows (`Accounts / social / community`, `Companion addon`, `DPS sim / logs / replay / rankings`, `Armory / live / journal`, `LFG / guild tools / recruit`, `News / guides / blue tracker`) and `Pets / mounts / events / titles / consumables` `**wait-for-data / skip**` are byte-identical to baseline. All other 22 rows are byte-identical to baseline verdicts.

## Deliverables (all verified on disk)
1. `/home/ian/.hermes/profiles/orchestrator/cache/scratch/QA-UX-ROUND-66-fdb-wave5.md` (this report).
2. `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EDITS-QA66.json` (29 keys, all bold, no `|`, no `QA-`).
3. `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EVIDENCE-QA66.json` (5 keys, full replacement 3rd-column Evidence cells, no `|`).

## Player-voice summary
Westfall finally has mobs and herbs on the map that sit on Westfall instead of the ocean, and my wheel zoom doesn't turn those dots into dinner plates. The build diff went from peeking at 9 tables to checking every table that can actually be keyed by an ID, and the numbers match my own SQLite row-by-row math down to `SpellEffect` 44/0/82 and `Hotfixes` 5,810 adds — just don't call the fixed two-build dropdown a 25-build history, and don't call a raw `EffectBasePoints` number a buff or nerf without a rule to tell up from down. The public corrections log shows the one real proposal with its real status and keeps everyone's names out of the page. Ship it; keep the depth labels where flight paths and rares still aren't drawn.
