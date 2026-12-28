# Directional change (rule) — Owner ruling 2B evidence (2026-12-28)

## Scope and sources
- Ruling: owner ruling **2B** (`DECISIONS-LOG.md` 2026-12-28, PR #472) — reproducible numeric direction rule on the pinned build pair `1.60.1.71542` → `1.60.1.71619`, labelled `Directional change (rule)` with raw before/after values and verbatim rule text. No editorial buff/nerf labels and no external post scraping.
- Inputs: `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` and `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite`, the exact default snapshots of the existing builddiff loader (`head/internal/surfaces/diff/builddiff.go`).
- Data derivation: `AllModifiedRows` is captured in `buildDiffCompareTable` during the same cold comparison as `ModifiedRows`, with uncapped changes per row and no 25-row cap, and stored alongside the row discriminator columns (`SpellID`, `Effect`, `EffectAura`) and `SpellName` labels on the existing cached `buildDiffResult` / `buildDiffTableDetail`. Default HTML/JSON projections still read only `ModifiedRows` (25-row cap, 4-change cap), so default outputs are unchanged. No new package-level cache was added (owner D1 rule); opt-in requests evaluate `oracle2.EvaluateBuildDirectionality` purely in memory from the existing loader result.
- Scope is strictly modified shared-ID rows (`modified` rows) of `SpellEffect` and `SpellMisc`. Added and removed rows are excluded (stated in `scope` in the JSON and in the HTML header).

## API contract (`GET /api/v1/diff`)
- `view` omitted or `view=` (empty): legacy branch runs untouched. Verified byte-identical via `cmp` and SHA-256 between base server and candidate server on the same read-only PostgreSQL DSN and snapshot env (see Verification below), and against deployed `:8123`.
- `view=directional` with `mode=build`, omitted `mode`, or `mode=`: returns the directional JSON. Omitted `mode` implies build mode (documented in OpenAPI `view` parameter and tested).
- `view=directional` with an explicit non-build `mode` (for example `mode=live_vs_era`): HTTP 400 with `error: "invalid_view"`.
- Any other non-empty `view` value: HTTP 400 with `error: "unknown_view"`.
- Top-level fields: `policy: "build"`, `mode: "build"`, `rule_version: "directional-2026-12-28.1"`, `pair` (`from`/`to` build, path basename, snapshot sha256, build_key), `numeric_increase`, `numeric_decrease`, `context_dependent`, `total_modified_rows_considered`, `note` (`"Deterministic numeric direction rules — not human-written buff/nerf opinions"`), `scope`, and `rows`.
- Each row in `rows` is one modified DB2 row (104 rows total, not per-field-change rows). It carries `table`, `row_id`, `spell_id`, `spell_name`, `field`/`before`/`after` (mirroring the first changed field for single-value readers), `changes` (every changed field on the row with exact loader `From`/`To` strings, equal to Python `str()` of the raw SQLite value), `label` (`Directional change (rule)`), `direction`, `direction_label`, `reason_code`, `rule`, and `reason`.
- Canonical served Go OpenAPI spec updated: `head/internal/surfaces/apiv1/openapi.json` (`view` query parameter, `DiffDirectionalFieldChange`, `DiffDirectionalRow`, `DiffDirectionalSummary` schemas, and `/api/v1/diff` 200 `oneOf` plus descriptions). This matches the precedent of the `mode` parameter, which lives only in `head/internal/surfaces/apiv1/openapi.json`. `toolkit/openapi.yaml` was left untouched so `toolkit/notthott/data/openapi.json` sha pins (`verify_ask46_capnote.sh`) do not drift; `toolkit/scripts/generate_openapi_json.py` was run and left `git status` clean (`wrote ... (30 paths)`).

## HTML contract
- `/diff?mode=build` (default view) adds one link in the summary link group: `Directional change (rule) view` → `/diff?mode=build&view=directional`. Only other change to default HTML is this additive link; all existing diff tests pass.
- `/diff?mode=build&view=directional` renders `BuildDiffDirectionalPage` inside `render.Shell` with three JS-off sections (numeric increase, numeric decrease, context-dependent (no direction assigned)). Each row shows the bracketed spell name link `[Name]` (with numeric ID outside the link, no duplicate name) to `/spells/{id}`, table and row ID, every changed field with raw before and after, direction label, and verbatim rule text; context-dependent rows also render `reason` and `reason_code` text. A JSON download link points at `/api/v1/diff?mode=build&view=directional`.
- Density note: `/diff?mode=build` default measured `reading=538` (budget row is `/diff`, unchanged). The new opt-in URL is not listed in `toolkit/density-budget.json`; its full open-table rendering measured `reading=5026` (`measure_html`) because it shows 104 rows with verbatim rule statements expanded. Impeccable direct browser launch hit the known `SingletonLock` permission-denied environment block and was not run.

## Pre-flight field census (modified rows only)
- `SpellEffect`: 44 added, 0 removed, 82 modified. Changed fields across the 82 modified rows:
  - `EffectBasePointsF` (65 rows), `EffectRealPointsPerLevel` (47 rows), `EffectBonusCoefficient` (17 rows), `EffectAura` (2 rows), `EffectRadiusIndex_0` (1 row), `EffectRadiusIndex_1` (1 row).
  - (Card context line quoted 5 added / 1 removed for SpellMisc; live and snapshot measurement both give SpellMisc 9 added / 0 removed / 22 modified, and SpellEffect 44 added / 0 removed / 82 modified. Modified counts 82 and 22 are exact.)
- `SpellMisc`: 9 added, 0 removed, 22 modified. Changed fields across the 22 modified rows: `Attributes_5` (14 rows), `Attributes_4` (6 rows), `Attributes_8` (2 rows), `Attributes_13` (1 row).
- No cooldown or cast-time millisecond columns changed on modified rows, so none are in the rule map.
- No row has more than 4 changed fields, and 3 rows mix uncovered enum/index fields with `EffectBonusCoefficient`.

## Rule granularity and map
Granularity: two-level key, `(table, Effect, EffectAura, field)` for `EffectBasePointsF` and `EffectRealPointsPerLevel`, and field-intrinsic `(table, field)` for `EffectBonusCoefficient` and `SpellMisc.Attributes_*`.
- Justification: `EffectBasePointsF` meaning/sign conventions depend on the `Effect` and `EffectAura` discriminator (for example damaging effects vs absorb/aura values, or signed base points on other effects). Restricting `EffectBasePointsF` to the two observed discriminator pairs `(Effect=2, EffectAura=0)` and `(Effect=6, EffectAura=85)`, where all observed values are positive raw base points, avoids labelling signed negative base-point increases as positive magnitude gains. `EffectRealPointsPerLevel` was likewise observed only on `(Effect=2, EffectAura=0)` and is scoped to that pair.
- `EffectBonusCoefficient` and `SpellMisc.Attributes_*` rules explicitly define direction as raw numeric column comparison only (coefficient scalar or integer bitmask value), independent of `Effect`/`EffectAura` for the numerical statement; rule text carries the bitmask caveat.
- Row-level classification rule: a row is labelled `numeric increase` only when ALL its changed fields match a rule for its discriminator AND all `after > before`; `numeric decrease` only when all match and all `after < before`. Otherwise the row is `context-dependent (no direction assigned)` with `reason_code` and `reason` (never forced).
- All `EffectBasePointsF` changes on this pair are increases (`after > before`) and every `EffectBonusCoefficient`-only change is a decrease, so no `EffectBasePointsF` decrease occurs on this pair.

| Key granularity | Key | Verbatim `rule` statement |
| --- | --- | --- |
| Scoped 4-tuple | `SpellEffect, Effect=2, EffectAura=0, EffectBasePointsF` | Rule directional-2026-12-28.1 [SpellEffect.EffectBasePointsF, Effect=2 school damage, EffectAura=0]: compares raw positive base-point values; direction states numeric column change only, not spell benefit. |
| Scoped 4-tuple | `SpellEffect, Effect=6, EffectAura=85, EffectBasePointsF` | Rule directional-2026-12-28.1 [SpellEffect.EffectBasePointsF, Effect=6 apply aura, EffectAura=85]: compares raw positive base-point values; direction states numeric column change only, aura benefit polarity not inferred. |
| Scoped 4-tuple | `SpellEffect, Effect=2, EffectAura=0, EffectRealPointsPerLevel` | Rule directional-2026-12-28.1 [SpellEffect.EffectRealPointsPerLevel, Effect=2, EffectAura=0]: compares raw positive per-level scaling values; direction states numeric column change only, not spell benefit. |
| Intrinsic 2-tuple | `SpellEffect, EffectBonusCoefficient` | Rule directional-2026-12-28.1 [SpellEffect.EffectBonusCoefficient]: compares raw numeric scaling-coefficient values; direction states numeric column change only, not standalone spell benefit. |
| Intrinsic 2-tuple | `SpellMisc, Attributes_4` | Rule directional-2026-12-28.1 [SpellMisc.Attributes_4]: compares the raw integer bitmask value numerically; flags set or cleared move the integer, individual flag semantics not interpreted. |
| Intrinsic 2-tuple | `SpellMisc, Attributes_5` | Rule directional-2026-12-28.1 [SpellMisc.Attributes_5]: compares the raw integer bitmask value numerically; flags set or cleared move the integer, individual flag semantics not interpreted. |
| Intrinsic 2-tuple | `SpellMisc, Attributes_8` | Rule directional-2026-12-28.1 [SpellMisc.Attributes_8]: compares the raw integer bitmask value numerically; flags set or cleared move the integer, individual flag semantics not interpreted. |
| Intrinsic 2-tuple | `SpellMisc, Attributes_13` | Rule directional-2026-12-28.1 [SpellMisc.Attributes_13]: compares the raw integer bitmask value numerically; flags set or cleared move the integer, individual flag semantics not interpreted. |

## Context-dependent fields and rows
- Context-dependent (uncovered) fields: `EffectAura` (aura enum ID swap — ordinal change of an enum identifier is not a magnitude change), `EffectRadiusIndex_0` and `EffectRadiusIndex_1` (radius slot index swap on row 701166 where 14 moved from slot 0 to slot 1 — slot relocation is not a numeric radius change). Any `EffectBasePointsF` outside the two scoped `(Effect, EffectAura)` pairs also stays context-dependent by construction.
- On the pinned pair exactly 3 modified rows are context-dependent (`reason_code: uncovered_context_dependent_field`), all also touching `EffectBonusCoefficient` which is NOT applied as a row label because the row mixes uncovered context fields with directional fields:
  1. `SpellEffect` row `699498` (spell `22841` Arcanum of Rapidity): `EffectAura` `319` → `342`, `EffectBonusCoefficient` `1.0` → `0.0`.
  2. `SpellEffect` row `699499` (spell `22841` Arcanum of Rapidity): `EffectAura` `140` → `65`, `EffectBonusCoefficient` `1.0` → `0.0`.
  3. `SpellEffect` row `701166` (spell `23722` Arcane Detonation): `EffectBonusCoefficient` `1.0` → `0.0`, `EffectRadiusIndex_0` `14` → `0`, `EffectRadiusIndex_1` `0` → `14`.

## Measured change counts (pinned pair)
| Class | Count | Composition |
| --- | --- | --- |
| `numeric_increase` | 87 | 65 `SpellEffect` rows (47 `EffectBasePointsF` + `EffectRealPointsPerLevel` both increased; 18 `EffectBasePointsF` only) + 22 `SpellMisc` rows (`Attributes_*` integer bitmask raw values increased) |
| `numeric_decrease` | 14 | 14 `SpellEffect` rows whose only change is `EffectBonusCoefficient` (`1.0` → `0.0` in all 14) |
| `context_dependent` | 3 | `SpellEffect` rows `699498`, `699499`, `701166` (above) |
| `total_modified_rows_considered` | 104 | 82 `SpellEffect` + 22 `SpellMisc` = 87 + 14 + 3 |
- Distinct spells referenced across all 104 rows: 101; all 101 `/spells/{id}` URLs returned HTTP 200 on the candidate server.

## Verification evidence (real commands and outputs)
1. Default JSON byte-identity (base server at `ff53bd4` on `127.0.0.1:18131` vs candidate on `127.0.0.1:18132`, same read-only DSN `dbname=oracle_v3_f1_b777b9da` and snapshot env, `cmp` + `sha256sum`):
   - `/api/v1/diff?mode=build`: byte-identical, sha256 `d180da26fc5d63c55515860565e5f55e104dcab3fe3071c9245226e1cba00cc1` on both; also byte-identical to live `http://127.0.0.1:8123/api/v1/diff?mode=build` on `ff53bd4` deploy.
   - `/api/v1/diff`: byte-identical, sha256 `a3bf2476cac75821e7b0a8f7dcafc4af09c0b0c2c2b9a4c77bfb01151617b863` on both.
   - `/api/v1/diff` OpenAPI `oneOf` (3 branches) validated with Python `jsonschema` `Draft7Validator` for all three responses: 0 errors each. `DiffDirectionalSummary` schema: 0 errors.
2. Independent Python read-only SQLite audit (`mode=ro`) over **all 104 rows** (0 sampled): row exists in modified set per table; every entry in `changes` has `before == str(sqlite_before)` and `after == str(sqlite_after)`; `field`/`before`/`after` mirror first change; every `numeric increase` change satisfies `after > before` and every `numeric decrease` change satisfies `after < before` (149 labelled field-change pairs verified); all context rows carry non-empty `reason` and `reason_code`; no `rule` string contains `buff` or `nerf`. Result: `errors=0`, `total_modified_rows_considered=104` equals independent modified count 82+22=104 and 87+14+3.
3. Spell links: 101 unique spell IDs fetched on candidate `/spells/{id}` — 101 returned 200, 0 non-200.
4. OpenAPI align gate: `EXTERNAL_BASE=http://127.0.0.1:18132 bash scripts/verify_openapi_align.sh` (run under `bwrap` with ext4 `/tmp` to avoid tmpfs `usrquota`) — `SUMMARY pass_count=10 fail_count=0` (exit 0). `view` parameter verified present in served `/api/v1/openapi.json` and validated via live schema checks above.
5. Performance without memo caches: over 100 sequential requests on the candidate server (`GET /api/v1/diff?mode=build&view=directional`), after one cold warm of the existing loader (~8 s cold scan of 1,156 tables), p95 = **5.36 ms**, median = 2.95 ms, max = 6.52 ms (earlier 80-request run: p95 = 3.65 ms; 8-worker concurrent batch of 80: p95 = 6.10 ms). All well below the 100 ms budget.
6. Tests and generation: `cd head && go tool templ generate` touches only `builddiff_templ.go`; after commit `go tool templ generate && git diff --exit-code` clean. Targeted hermetic `go test ./internal/oracle2/ ./internal/surfaces/diff/... ./internal/surfaces/apiv1/...` passed and full `cd head && go test ./...` passed (`exit=0`, 0 FAIL lines). Canonical OpenAPI regen (`toolkit/scripts/generate_openapi_json.py`) leaves `toolkit/` clean. `doc_lint` rules verified on this document via `scripts/doc_lint.py` with a temporary manifest classifying this evidence file as living (0 findings, including `duplicate-blank-lines`).
- Rebase note: branch rebased onto `origin/main` (`c02e1bca797c9dd413a8a74eecffb265cdbf0d7fae8ba60efed1a5c65b4368f2`) after collections API merge; `openapi.json` was re-merged cleanly preserving all main paths (37 paths) plus only this branch's `view` parameter and schemas. `main_overlap_files` vs original base `ff53bd4` = `["head/internal/surfaces/apiv1/openapi.json"]` (generated OpenAPI overlap only; zero source overlap with main's delta).
