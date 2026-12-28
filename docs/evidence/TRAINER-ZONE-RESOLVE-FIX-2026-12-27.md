# Profession-trainer zone resolution — 2026-12-27

Base: `91359a1a217a1cf7e5edc41908e4aad3b7b0f2b26186f0cedca91ad5b80735ee`.
Under [PLAN §17](../../PLAN.md), this takes the `GO_NARROW` default and only the smallest slice in [Fry's brief §12](file:///home/ian/notthott-artifacts/brief-trainer-place-intent-2026-12-27.md#12-smallest-first-slice-one-card). The `trainers.in_place` listing is deferred. This intent still answers from winning `npc.subname` and `npc.zone` values, not from `trainer_service`, and does not claim complete trainer coverage.

## Before and after

Before: GET-only probes of the deployed base at `127.0.0.1:8123`. After: Ask JSON and SSR HTML from the local candidate on `19500`. Answered trainer rows show the same headline and NPC link in both surfaces.

| Query | Base JSON | Candidate JSON and HTML |
| --- | --- | --- |
| `where is the mining trainer in Stormwind` | `not_found / zone_not_found` | Answered: 1, NPC 5513, zone 1519 |
| `who trains Mining in Stormwind` | `not_found / zone_not_found` | Answered: 1, NPC 5513, zone 1519 |
| `who trains Mining in Stormwind City` | `ambiguous / zone_ambiguous` | Answered: 1, NPC 5513, zone 1519 |
| `who trains Fishing in Stormwind City?` | `ambiguous / zone_ambiguous` | Answered: 1, NPC 5493, zone 1519 |
| `who trains Herbalism in Elwynn Forest?` | `ambiguous / zone_ambiguous` | Answered: 1, NPC 1218, zone 12 (live eval with `?`, verifier HTML/JSON without it) |
| `fishing trainer in stormwind` | `item.fact / item_not_found` | Answered by `trainer.profession_in_zone`: 1, NPC 5493, zone 1519 |
| `fishing trainer in elwynn forest` | `item.fact / item_not_found` | `trainer.profession_in_zone / not_found / profession_trainer_not_recorded` |
| `who trains Mining in Orgrimmar?` | Answered: 1, NPC 3357 | Unchanged |
| `where is the mining trainer in Ironforge` | Answered: 1, zone 1537 | Unchanged |
| `who trains Mining in Atlantis?` | `not_found / zone_not_found` | Unchanged |
| `quests in stormwind` | `answered / area`, 77 quests | Same status, intent, headline, and count |

The deployed exact-name ambiguity lists show discarded IDs `16509` for Stormwind City and `16118`, `16147`, `16510` for Elwynn Forest. Containment for `Stormwind` yielded `80`, `1519`, `16509`, and `17203` in the winning zone view; only `1519` survives the held-quest filter. The resolver reuses `loadAreaQuests` and the area duplicate rule: multiple quest-bearing candidates stay ambiguous even when their counts differ. The successful answers retain zone provenance. Explicit `#1519` also returned NPC 5493, and `storm_ind` stayed `zone_not_found` (literal substring, not a wildcard). Ranked Frostbolt and Divine Shield matched their frozen CSV intents; unranked Divine Shield and plural `trainers in stormwind` matched production routing. No shared area, projection, or engine files changed.

## Independent read-only SQL oracle

The verifier counted distinct NPC IDs from winning subname/zone rows, using case-insensitive exact `<Skill> Trainer` labels and exact zone IDs. An Ask zero below means the typed `profession_trainer_not_recorded` response, not a numeric claim on an absent view. All 12 pairs matched.

| Skill | Input place | Zone ID | SQL | Ask |
| --- | --- | --- | --- | --- |
| Fishing | Elwynn Forest | 12 | 0 | 0 |
| Herbalism | Elwynn Forest | 12 | 1 | 1 |
| Mining | Elwynn Forest | 12 | 0 | 0 |
| Fishing | Ironforge | 1537 | 1 | 1 |
| Herbalism | Ironforge | 1537 | 1 | 1 |
| Mining | Ironforge | 1537 | 1 | 1 |
| Fishing | Orgrimmar | 1637 | 1 | 1 |
| Herbalism | Orgrimmar | 1637 | 1 | 1 |
| Mining | Orgrimmar | 1637 | 1 | 1 |
| Fishing | Stormwind | 1519 | 1 | 1 |
| Herbalism | Stormwind | 1519 | 2 | 2 |
| Mining | Stormwind | 1519 | 1 | 1 |

## Gate results

- Clean-base live eval: `total=379 pass=379 fail=0`, no skips. With only the five new CSV rows and no implementation, it went red: `total=384 pass=379 fail=5`, all five failures in the new CSV. Candidate `go test -count=1 ./internal/askengine -run 'TestAskEval' -v`: `total=384 pass=384 fail=0`, no skips.
- `go build ./...`, `go vet ./...`, and full `go test -count=1 ./...` from `head/` with ext4 temp storage: exit 0. Hermetic grammar and disambiguation tests passed; the frozen gate printed `22 expansion regexes x 323 frozen queries -> 0 collisions`.
- From `toolkit/`: `PYTHONDONTWRITEBYTECODE=1 /usr/bin/python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v`: 9 tests, `OK`.
- `PORT=19500 bash scripts/verify_trainer_in_place.sh`: `SUMMARY pass_count=30 fail_count=0`, exit 0. Explicit `PORT=8123` refused before server start.
- `PORT=19503 bash scripts/verify_ask_quest_chain.sh`: `SUMMARY pass_count=9 fail_count=0`, exit 0. Its historical success-label suffix is unchanged; the actual current live total was 384.
- Unmodified `verify_ask_expand2.sh`, paired with explicit identical read-only DB settings and `REF_BASE=http://127.0.0.1:8123`: clean base (`19501`) and candidate (`19502`) each printed `SUMMARY pass=18 fail=0 py_rc=0 port_released=1` and exited 0. Candidate C1 frozen manifest and C2 additive/live checks passed. Candidate-minus-base failure set was empty. The earlier baseline attempt had one intermittent `C10_ui_gates_js_off_scripts_12px_impeccable_density_tooltips` Playwright tooltip/overflow check failure (17/18); the paired rerun did not reproduce it.
- Production was queried read-only with a 15-second PostgreSQL statement timeout; no deployment or service restart. Preview ports `19500`–`19509` were clear after verification.
