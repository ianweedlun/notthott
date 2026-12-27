# Page-footer provenance — verification evidence, 2026-12-27

Candidate base: `dc106c4c0134d1133ea2c65f6862e8ff5bc8d341e0bde6f51aab49215f085182`. The patch rebased from `44b15e0fdccb576826b0563fe706f0558ceef6f11b60c3dd5a9c2d25b612fa3b` with no overlapping files and the same patch ID before updating this evidence. Preview used the live `oracle_v3_f1_b777b9da` database with read-only transactions; the deployed server at `127.0.0.1:8123` was queried by GET only. This is a UI cutover on the existing `wowf` build `1.60.1.71619`, enUS (`_forever_`, interface `16001`), not a data or build-pin change.

## Rendering scope

`render.Shell` starts a request-local collector before rendering its children, then renders at most one closed footer details element. The generated shell passes the same updated context to both. The standalone row drawer still uses its existing markup when there is no shell collector. Shared row rendering preserves the raw code, source, rank, layer, build, and conflict evidence. Table changes are limited to removing provenance columns and registering their former contents.

Updated templates: shared `components` and `shell`; `records`, `zones`, `zones_maps`, `dungeons`, `events`, `itemsets`, `mounts`, `pets`, `races`, `reputation`, `titles`, `travel`, `trainer_detail`, `talents`, and `talents_depth`. Rare detail moves automatically through the shared renderer. Talent footer groups by property and label and shows a representative raw value and evidence for each; this is not a per-talent raw-value parity claim. Ask and What’s New are deferred. No API, SQL, or talent JavaScript changes.

## Route results

All pairs returned HTTP 200 without redirects. In-scope candidate main content had no provenance drawer, talent-cell drawer, or Provenance table header.

| Route | Deployed drawers | Candidate main | Candidate footer |
| --- | ---: | ---: | ---: |
| `/items/25` | 9 | 0 | 1 |
| `/items/10057` | 9 | 0 | 1 |
| `/spells/116` | 12 | 0 | 1 |
| `/quests/5` | 14 | 0 | 1 |
| `/npcs/3047` | 4 | 0 | 1 |
| `/npcs/100` | 4 | 0 | 1 |
| `/zones/12` | 23 | 0 | 1 |
| `/zones/15` | 23 | 0 | 1 |
| `/maps` | 24 | 0 | 1 |
| `/talents/warrior` | 54 | 0 | 1 |
| `/talents/mage` | 51 | 0 | 1 |
| `/talents/druid` | 49 | 0 | 1 |
| `/travel` | 1 | 0 | 1 |
| `/rares/100` | 2 | 0 | 1 |
| `/rares` | 0 | 0 | 0 |
| `/trainers/927` | 1 | 0 | 1 |
| `/mounts/6` | 9 | 0 | 1 |
| `/pets/1` | 6 | 0 | 1 |
| `/races/1` | 18 | 0 | 1 |
| `/dungeons/109` | 12 | 0 | 1 |
| `/item-sets/1576` | 4 | 0 | 1 |
| `/events/1` | 5 | 0 | 1 |
| `/titles/1017` | 2 | 0 | 1 |
| `/reputation` | 0 | 0 | 0 |
| `/factions/469` | 17 | 0 | 1 |

## Evidence set preservation

Counts below are deployed/candidate. For each column the actual deployed set was a subset of the candidate set, not just equal in size. Raw includes drawer `<code>` strings, including conflict values. No payloads are copied here.

| Route | Raw | Build | Layer | Source |
| --- | ---: | ---: | ---: | ---: |
| `/items/25` | 8/8 | 1/1 | 1/1 | 2/2 |
| `/spells/116` | 10/10 | 1/1 | 1/1 | 12/12 |
| `/quests/5` | 16/16 | 4/4 | 4/4 | 4/4 |
| `/npcs/3047` | 4/4 | 2/2 | 2/2 | 2/2 |
| `/zones/12` | 19/19 | 1/1 | 2/2 | 17/17 |
| `/rares/100` | 2/2 | 2/2 | 2/2 | 2/2 |
| `/races/1` | 12/12 | 1/1 | 1/1 | 18/18 |
| `/dungeons/109` | 12/12 | 2/2 | 2/2 | 9/9 |

GET comparisons found the same API `fields`/`provenance` objects on item 25, spell 116, quest 5, and NPC 3047. Playwright verified the opened font floor at 12px, no nested details or horizontal overflow, and real talent icon allocation and clean hover at 1440×900 and 390×844. With JavaScript disabled, native drawers opened without overflow on item 25, zone 12, warrior talents, and travel at both sizes. Impeccable via CDP found no findings on the opened item 25 drawer at either size. Screenshot: `/home/ian/notthott-artifacts/prov-footer-talent-clean.png`.

## Test and script changes

Base line numbers: dungeons field labels 131–132 and JSON cells 69/85; events 322/355/358; itemsets JSON cells 162; rares 235/250; trainer detail 122 and typography 118/127; mounts 451/462/463/470; races 185/188; records 401–402, record maps 424/574, allowable class 88, spell base labels 120/124; talents 339–379; titles 294/307. Only selectors, migrated structure assertions, and related messages changed; raw and conflict expectations remain.

The typography verifier changes only base lines 220, 445, 453, 463, and 474: the three drawer selectors/messages target the footer, the old `no statement` fallback is required absent, and the obsolete fallback font probe is removed. The footer summary and body font checks still run at both viewports. The talent verifier moves the cell check to one page-footer assertion at the authorized block and corrects its expected prerequisite text to use the existing zero-based rank plus one. No other shipped verifier changes.

## Gate results

| Gate | Clean base | Candidate |
| --- | --- | --- |
| `verify_prov_footer_all.sh` (`PORT=19441`) | — | 48 passed, 0 failed |
| `verify_ux_copy.sh`, unmodified | 67 passed, 1 failed | 67 passed, 1 failed |
| `verify_surface_typography.sh`, live DSN | 61 passed, 0 failed | 57 passed, 0 failed |
| `verify_talents_surface.sh`, live DSN | 48 passed, 6 failed | 52 passed, 2 failed |
| `verify_talent_clean_hover.sh`, unmodified | — | 34 passed, 0 failed |
| `verify_talent_calculator.sh`, unmodified | 23 passed, 2 failed | 23 passed, 2 failed |
| `verify_talent_ui_parity.sh`, unmodified | 46 passed, 0 failed | 46 passed, 0 failed |
| `verify_talent_unspent.sh`, unmodified | 16 passed, 0 failed | 16 passed, 0 failed |

The unchanged UX copy gate fails only `pre_fix_signature_present_on_reference_prod` in both runs, accepted by the final ruling. The current deployed reference has zero `statement model` (Ask) and zero `v_field_provenance` (`/items/25`) matches; Check 3 (`provenance_drawer_collapsed_with_layer_source_build`) passes. The authorized typography rerun confirmed the old fallback is absent and both footer summary and drawer body compute to 12px at each viewport. Calculator failures match the base: `static_talents_js` and `playwright_run` (timeout attempting to click the rank text); the new verifier clicks the actual icons successfully.

The talent surface check passes the three footer/prerequisite checks and the five-sample prereq check. `pw_talents_41_1440_tooltip` and `pw_talents_41_390_tooltip` time out in both runs; the base also failed `tab_41_prereq_resolved`, `tab_61_prereq_resolved`, `tab_81_prereq_resolved`, and `prereq_sample_5`.

The focused Go test packages and full `go test -count=1 ./...` passed. `go build ./...` and `go vet ./...` passed. Repeated `templ generate` produced identical output from `head/`. `uv run --no-project --with pytest python -m pytest -q toolkit/tests/test_doc_lint.py`: 9 passed. The full-page density sweep (`toolkit/scripts/density_budget.py`) passed all 13 entries in the budget from deployed SHA `dc106c4c0134d1133ea2c65f6862e8ff5bc8d341e0bde6f51aab49215f085182`.
