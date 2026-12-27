# Quest step map links — 2026-12-27

Local candidate on `feat/quest-step-map-links`, based on `79cddc791cec9be1c17e8f8b7b4ab924c9a984acd4fd00cd678a8d1e46a1c72c` (`origin/main` after fetch). The tracked patch ID did not change when moving to this base. Production at `127.0.0.1:8123` was probed by HTTP GET only. Preview and SQL used the held `oracle_v3_f1_b777b9da` database with `default_transaction_read_only=on`.

## Endpoint and anchor checks

| Quest | SQL pickup NPC | SQL turn-in NPC | SSR map links |
| --- | ---: | ---: | ---: |
| `/quests/5` | 288 | 272 | 2 |
| `/quests/65` | 234 | 266 | 2 |
| `/quests/11` | 963 | 963 | 2 |
| `/quests/84` | 246 | 247 | 2 |

Quests 11 and 84 were selected from quests with a held `zone` statement (both zone 12) and NPC givers and finishers. All four quests returned HTTP 200. Each map link immediately followed its `[Name]` anchor and reused the same NPC path with `#npc-locations`. `[Jitters]` was unchanged, and no objective or bracketed link label included the map action.

NPC paths `/npcs/234`, `/npcs/246`, `/npcs/247`, `/npcs/266`, `/npcs/272`, `/npcs/288`, and `/npcs/963`: **7/7 HTTP 200**, each with exactly one `id="npc-locations"` on `section[data-section="locations"]`. `/items/25` and `/objects/31` returned HTTP 200 and had zero copies of that ID. The object uses the same Locations section template.

The hermetic tests exercised real record-route rendering. On pre-fix code they failed on the missing pickup/turn-in links and missing NPC section ID. They also cover missing NPC records, non-NPC endpoints, an empty turn-in, and absence of the NPC ID on an object. Map links reuse the record route's NPC existence check (once per distinct NPC per page); the old name links are not rewritten. Existing records tests did not need edits.

## Chromium and design checks

The first map link on `/quests/5` navigated to `/npcs/288#npc-locations` in real Chromium Playwright (`is_mobile=False`). These results were the same with JavaScript enabled and disabled:

| Viewport | Scroll Y (px) | Locations top (px) | Horizontal overflow (px) | Map link font / sibling gap (px) |
| --- | ---: | ---: | ---: | ---: |
| 1440 × 900 | 512 | 0 | 0 | 12 / 8 |
| 390 × 844 | 725 | −0.234375 | 0 | 12 / 8 |

`text-xs` is in the compiled stylesheet. Impeccable ran through Playwright-owned CDP on the assigned loopback ports because standalone Chromium could not create its profile lock. The exact `(antipattern, selector)` set was empty for both production and the candidate at both viewports: no new or removed findings. Method M measured the full quest page at 348 reading words on production and 354 on the candidate, below the deployed 487-word cap. Map label words stayed at zero. No budget file changed.

## Gate results

- `PORT=19311 bash scripts/verify_quest_step_map.sh`: exit 0, `SUMMARY pass_count=20 fail_count=0`.
- `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_quest_step_map.sh`: exit 1 with `PRE_FIX_SIGNATURE` (`/quests/5` had zero map links; `/npcs/288` already had Locations but no fragment ID).
- Invalid and occupied ports were refused with exit 2. `ss -tln` showed the assigned 19310–19319 range clear after preview cleanup.
- Go build, vet, targeted records tests (normal and `NOTTHOTT_DSN=`), and full `go test -count=1 ./...`: exit 0. `templ generate` updated only the two expected generated files and the second run added no diff. `test_doc_lint.py`: 9 passed. `git diff --check`: exit 0.
- Allowlist deviations: **0**. `records/record_maps.go` is the one additional detail VM file; it only carries record kind into the shared Locations section. No push, PR, merge, or deploy.
