# Rare Spawns Surface (`/rares` + `/rares/{id}`) — 2026-12-27

Branch `feat/rares-surface` from base `2d32b23d9bc584a03f5ce494847d7eac4710d7c7fe273ca4c11f6df05962e267`. Local commit only; production PostgreSQL accessed strictly read-only (`PGOPTIONS='-c default_transaction_read_only=on'`). Renderer reads PostgreSQL only — no sidecar SQLite and no external annotation database are opened at render time, and no schema change or DB reimport was performed.

## 1. Held SQL counts and join-key evidence

All measurements below were run with `psql -X` against `dbname=oracle_v3_f1_b777b9da` using a read-only transaction.

| Fact | SQL / rule | Measured |
|---|---|---|
| `npc_rare` status rows | `kind='npc_rare' AND property='status'` | 15,829 (414 `"listed"`, 15,415 `"not_listed"`) |
| Listed rare count | `SELECT count(*) FROM statements WHERE kind='npc_rare' AND property='status' AND value_json='"listed"'` | 414 |
| Listed IDs present in `entities` with `kind='npc'` | `EXISTS (SELECT 1 FROM entities e WHERE e.kind='npc' AND e.id = l.entity_id)` | 414 of 414 |
| `npc.name` held (winning statement in `v_field_provenance`) | `kind='npc' AND property='name'` on listed IDs | 414 of 414 |
| `npc.level` held | `kind='npc' AND property='level'` on listed IDs (`[min, max]` JSON array, e.g. `[12,12]`, `[11,12]`) | 414 of 414 |
| `npc.subname` held | `kind='npc' AND property='subname'` on listed IDs | 23 of 414 (rendered with human label `Subtitle` only when held) |
| `npc.zone` held | `kind='npc' AND property='zone'` on listed IDs | 374 of 414 (339 resolve to a `zone` entity with a `name` statement after excluding sentinel `0` and unnamed IDs) |
| Rank `r2` / `r4` in PG statements | `kind IN ('npc_rare','npc') AND property IN ('rank','rare_rank','classification')` on listed IDs | 0 — rank is not rendered on either page because PG statements do not carry it (sidecar rank columns are never read) |
| Listed rares with `npc_spawn` `points` | `kind='npc_spawn' AND property='points'` on listed IDs | 391 of 414 (`world:questie` 338 rows at build `1.60.1.69893`; `world:polestar` 53 rows at build `1.60.1.71346`) |
| Listed rares with zero spawn points | Listed IDs without a non-empty `npc_spawn` `points` row | 23 |
| Total spawn points on listed rares | Sum of `jsonb_array_length(value_json)` over the 391 rows | 1,684 points (min 1, max 41 per rare) |

Join key evidence: `npc_spawn.entity_id` equals the NPC / rare `entity_id` (same value space as `npc.entity_id` and `entities.id`), not a separate table key. Evidence: (1) `head/internal/oracle2/zone_rare_pins.go` (`QueryZoneRareSpawnPins`) joins `public.statements` rows where `s.kind = 'npc_spawn' AND s.property = 'points' AND s.entity_id = ANY($1)` using candidate `entity_id`s collected from `npc_rare` `status` rows, and joins NPC names on `n.kind = 'npc' AND n.entity_id = s.entity_id`; (2) SQL verification found all 414 listed `entity_id`s present as `npc` entity IDs, and `entity_id` join on `v_field_provenance` for `npc_spawn` `points` matches exactly 391 listed rares (338 `world:questie` + 53 `world:polestar`, with 0 entities holding more than one spawn layer and `statement_count = 1` on every row). Because each listed rare has at most one `points` statement, `v_field_provenance` and raw `statements` yield identical `points` arrays and identical `len(json.loads(points))` counts.

Zone linkage: `npc.zone` and `points[].map` both hold AreaTable-style zone IDs (e.g. `17` for The Barrens). On the index and detail pages, `Zone` displays the resolved `zone` `name` string when available (otherwise `—` or `Not recorded`). A `zone` select is rendered from the 50 resolved named zones with listed-rare counts, and `?zone=<id>` filters by exact `npc.zone` match. `/zones/{id}` hyperlinks are omitted: while `npc` name cross-links `/npcs/{id}` return 200 for all 414 listed IDs, `/zones/` probing found non-200 cases (`/zones/0` = 404, `/zones/10074` = 404, `/zones/1585` = 404, and `/zones/15` = 500 `scan zone quest: can't scan into dest[2]` from a pre-existing zone-page defect outside this card's scope). Omitting `/zones/` links satisfies the verified-200-only rule and avoids dead links.

## 2. Routes and status contract

Routes registered in `layerindex.Routes()` (the only change to `layerindex.go`, two added lines). Handlers live in new prefixed files `rares.go`, `rares_queries.go`, `rares.templ` (generated `rares_templ.go`) with hermetic tests in `rares_test.go`.

| Route / probe | Status | Notes |
|---|---|---|
| `GET /rares` | 200 | SSR, JS-off complete; `bfilters` GET form (`q`, resolved `zone` select); 50 rows per page |
| `GET /rares?page=2` … `?page=9` | 200 | Page indicator `Page N of 9`; `‹ Previous` / `Next ›` links |
| `GET /rares?page=abc`, `?page=0` | 200 | Matches sibling `/vendors` behavior (`parseIndexPage` fallback to page 1) |
| `GET /rares?page=999999` (past last page, or overflow) | 404 | House `OutOfRangePage` (same helper as `/vendors` and `/trainers`) |
| `GET /rares?q=gruff` | 200 | Filtered total 2 == SQL `ILIKE` count 2; also `q=a` total 284 == SQL 284 |
| `GET /rares?zone=36` | 200 | Filtered total 8 == SQL `npc.zone = 36` listed count 8 |
| `GET /rares/abc` | 400 | Non-numeric ID rejected before query |
| `GET /rares/<not_listed id>` (e.g. `1`) | 404 | `npc_rare` `not_listed` IDs rejected |
| `GET /rares/99999999` | 404 | Nonexistent numeric ID |
| `GET /rares` and `/rares/{id}` with nil DB pool (and no test hook) | 503 | Hermetic unit tests assert 503 |
| `EXTERNAL_BASE=http://127.0.0.1:8123` against pre-fix prod | exit 1 | Clean FAIL lines, `PRE_FIX_SIGNATURE base=http://127.0.0.1:8123 /rares=404 /rares_id=404 expected_pre_fix=404`, `SUMMARY pass_count=0 fail_count=2` |

Provenance drawers on detail pages use `render.ProvenanceDrawer` without editing `render/`: closed-by-default `<details class="prov-drawer text-xs">` drawers carry `community:foreverdb` (build `1.60.1.71619`) for status and the real spawn layer + build (`world:questie` `1.60.1.69893` or `world:polestar` `1.60.1.71346`) when spawn points exist. Zero-point rares render the exact honest-empty block `No spawn points recorded in held data` with zero point rows and no fabricated spawn-source drawer. The plain limitation sentence `Static spawn locations from client data; live spawn status is not shown.` appears once on detail. Cross-links: `Back to rares` (`/rares`), `NPC record #id` (`/npcs/{id}`, verified 200 for all 414 on prod and preview), and `JSON` (`/api/v1/npcs/{id}`, existing route returning 200).

## 3. Verification receipts (`scripts/verify_rares.sh`)

Command: `PORT=19171 bash scripts/verify_rares.sh` → exit `0`, final line `SUMMARY pass_count=15 fail_count=0`. The script refuses ports `<1024`, `>65535`, `8123`, non-integers, and occupied ports (all verified with exit 1 and `SUMMARY pass_count=0 fail_count=1`), and kills only its own spawned preview PID (ports `19170`–`19179` verified closed after exit).

- SQL pagination set parity: 9/9 pages fetched (`?page=1`..`?page=9`), 414 distinct `/rares/{id}` link IDs, 414 total links, 0 duplicates, 0 omissions vs the exact 414 SQL `entity_id` set; displayed total 414 == SQL count 414.
- Per-row SQL accuracy oracle: 17 sampled detail pages (including 3 zero-spawn rares and both `world:questie` and `world:polestar` spawn layers). For every sampled page, rendered `<h1>` name equaled PG `npc` name, rendered coordinate point rows (`tr.rare-point-row` and `table[data-rare-points] tbody tr`) equaled `len(json.loads(points))` from PG, and all zero-spawn samples rendered the exact honest-empty text with 0 point rows.
- Link-200 sweeps: 17 unique `/npcs/...` `<a href>` values from sampled detail pages all returned HTTP 200 (0 non-200). All 89 unique internal `<a href>` links on `/rares` page 1 (index links, pagination links, navigation, and footer links) returned HTTP 200 (0 non-200).
- Copy audit: 0 hits outside `<details>` across `/rares` and all 17 sampled detail pages for `statement model`, `held layer`, `v_field_provenance`, `winning statement`, `Provenance-first`, and 0 fabricated respawn-timer / last-seen / loot-drop-chance / drop-rate / tameable claims. All provenance `<details class="prov-drawer">` elements rendered closed (no `open` attribute) and contained the expected layers and builds.
- Playwright (`1440×900` and `390×844`): min computed font size `12` px across visible text, 0 text nodes below 12px, 0 horizontal overflow (`scrollWidth == innerWidth` at both widths), 0 page errors. JS-off context: index rendered 50 table rows, clicking the first bracket link navigated to its `/rares/{id}` detail, and the zero-spawn page rendered its honest-empty block with 0 point rows.
- Impeccable detector (`TMPDIR=/tmp/imp-tmp`, non-advisory findings): 0 non-advisory findings on all four combinations — `/rares` at `1440x900`, `/rares` at `390x844`, `/rares/{sample}` at `1440x900`, and `/rares/{sample}` at `390x844` (only the house shell footer's pre-existing advisory `straggler` note on `p.disclaimer` remains; non-advisory count is 0 everywhere).
- Density `measure_html` (script `/home/ian/notthott-serve/deploy/toolkit/scripts/density_budget.py` `measure_html` checked via `check_counts` against the universal 800-word reading cap and 0 map-label cap consistent with `density-budget.json`; budget file read and never edited):
  - `/rares`: reading = 522 words, dom = 589, hidden in closed details = 67, closed_details = 4 → `PASS`.
  - `/rares/61` (sample detail): reading = 172 words, dom = 328, hidden in closed details = 156, closed_details = 6 → `PASS`.

## 4. Build and test gates

- `cd head && go build ./... && go vet ./... && go test ./internal/surfaces/layerindex/...` → exit 0.
- `cd head && go test ./...` → exit 0 (all packages green).
- `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py'` → exit 0.
- `git diff --check` / `git diff --check 2d32b23d9bc584a03f5ce494847d7eac4710d7c7fe273ca4c11f6df05962e267..HEAD` → exit 0.
