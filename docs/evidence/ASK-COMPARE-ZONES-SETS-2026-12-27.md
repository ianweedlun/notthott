# Ask: zone comparisons and plural item-set comparisons — 2026-12-27

Base: `561dbbef8bfcc5fc6307f2a8d0d6d6264c59c58e823dedd844fa6432cdf3c5c3`. Production was queried with GET only; the candidate ran on loopback with `PGOPTIONS` and DSN options forcing read-only PostgreSQL (`oracle_v3_f1_b777b9da`). The fixture names and zone continent fields were checked on 2026-12-27 in `public.v_field_provenance` for `wowf` build `1.60.1.71619`, enUS (`_forever_`, interface `16001`). Their selected layer is `client`: `AreaTable.AreaName_lang` for zone names, `UiMap.Name_lang` for continents, and `ItemSet.Name_lang` for set names. The zone table uses the held scalar name and continent fields; `level_range` is a structured derived object and is not rendered as a scalar.

## Before and after

| Query | Production before: status / intent | Candidate: status / intent | Decoded JSON `main` on candidate |
| --- | --- | --- | --- |
| `compare zone 12 and 15` | `not_found` / `compare.items` | `answered` / `compare.zones` | `Compare Elwynn Forest vs Dustwallow Marsh` |
| `compare zones 12 and 15` | `not_found` / `compare.items` | `answered` / `compare.zones` | `Compare Elwynn Forest vs Dustwallow Marsh` |
| `compare sets 1 and 121` | `not_found` / `compare.items` | `answered` / `compare.sets` | `Compare The Gladiator vs Cadaverous Garb` |
| `compare item sets 1 and 121` | `not_found` / `compare.items` | `answered` / `compare.sets` | `Compare The Gladiator vs Cadaverous Garb` |
| `compare set 1 and 121` | `answered` / `compare.sets` | `answered` / `compare.sets` | `Compare The Gladiator vs Cadaverous Garb` |

All four production misses returned `compare_entity_not_resolved`. The four new rows in `toolkit/validation/ask-eval-17-compare-kinds.csv` are the first four queries above. They expect `answered`, `compare_records`, and respectively `zone` / `12;15` / `zones` or `item_set` / `1;121` / `sets`. The file has the exact eval-16 header, four data rows, LF endings, zero CRs and no query duplicates with earlier fixtures. No existing CSV changed. The new fixtures failed on pre-fix code (`365 total, 361 passed, 4 failed`); after routing and projection but before allowing `zone` at `Oracle2Store.GetRecord`, only the two zone rows still failed. The live-store guard fix admits zones only in `GetRecord`, leaving the shared live-kind predicate, search and fields untouched.

## Gates

| Gate | Clean base | Candidate |
| --- | --- | --- |
| Live Ask eval (`TestAskEvalAll302Live`) | 361/361 with original fixtures | `total=365 pass=365 fail=0`, zero skips |
| `verify_ask_expand2.sh` | 18 passed | 18 passed; frozen manifest and 11-row phase-2 checks green. Its old informational PASS prose mentions 358; the gated live literal is 365. |
| `verify_ask_quest_chain.sh` | 9 passed | 9 passed |
| `verify_trainer_disease_sweep.sh` | 346 passed | 346 passed; 365/365 live eval, zero skips |
| `verify_ux_copy.sh` | 67 passed, 1 failed | 67 passed, 1 failed; identical sole failure `pre_fix_signature_present_on_reference_prod`; provenance drawer and 365/365 eval green |
| Unmodified `verify_ask_expand.sh` | 13 passed, 5 failed | 13 passed, 5 failed; frozen C1 passed (12 files, 323 rows, exact hashes), no new failure IDs |

The legacy expand verifier's five baseline failures are `C2_additive_csv`, `C2_live_eval`, `C5_honest_empty_codes_and_bodies`, `C11_domain_miss_copy_and_held_links`, and `C10_ui_gates_js_off_scripts_12px_impeccable_density_tooltips`. The first two still expect 344; the other checks encode older copy or tooltip behavior. They were not changed.

`PORT=19461 CDP_PORT=19462 bash scripts/verify_compare_zones_sets.sh` exited 0 (`SUMMARY pass_count=7 fail_count=0`). It matched live JSON against the SQL names and shipped OpenAPI schema, including ambiguous zone candidates. The frozen item, spell, quest and NPC controls answered with their prior intents. Explicitly mixed zone/spell, zone/item and set/item queries clarified; nonexistent zones returned `not_found`. Playwright found one comparison table with both bracket links reaching HTTP 200 on each of the five answered queries, a 12 px minimum table font, and 0 px page overflow at 1440×900 and 390×844, with JS off and on. Impeccable found zero primary or advisory findings on candidate and the corresponding production queries at both viewports. The deployed density budget passed all 13 routes; the five compare pages measured 167–174 reading words and are not separate fixtures in that manifest. The verifier released both its preview and DevTools ports.

From `head/` with an ext4 scratch directory: `go build ./...`, `go vet ./...`, hermetic `go test -count=1 -run 'Compare|TestExpand' ./internal/askengine/`, `go test -count=1 ./internal/surfaces/apiv1/...`, and full `go test -count=1 ./...` all exited 0 (51 packages passed; four without tests). `python3 -B toolkit/tests/test_doc_lint.py` passed 9 tests. No OpenAPI schema edit was needed.
