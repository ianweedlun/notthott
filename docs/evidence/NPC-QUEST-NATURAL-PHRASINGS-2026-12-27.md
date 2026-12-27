# Ask NPC quest natural phrasings — 2026-12-27

Base: `d6a84f89a212a31906737f7b3da54b01b79f573495ee2476bffee0cff82cda80`.
Live source: build `1.60.1.71619`, held quest `givers`/`finishers` in
`public.v_field_provenance`; all verifier queries used a read-only connection.

## Root cause and behavior

The existing NPC quest answer already had both counts and provenance. The three
legacy patterns didn't recognize these questions, so they fell through to
`quest.fact`. The new anchored patterns capture the NPC name in group 1 and
re-use the held answer. The turn-in wrapper only adds `mode=turn_in` to
`answered` or `partial` responses. It doesn't promote a zero-giver result or
change the record lookup, view, body copy, or underlying source.

| Archmage Shymm query | Deployed before | Local preview after |
| --- | --- | --- |
| `quests by archmage shymm` | `quest.fact` / `not_found` | `Archmage Shymm gives 1 quest` |
| `what quests does archmage shymm start` | `quest.fact` / `not_found` | `Archmage Shymm gives 1 quest` |
| `quests archmage shymm gives` | `quest.fact` / `not_found` | `Archmage Shymm gives 1 quest` |
| `what quests end at archmage shymm` | `quest.fact` / `not_found` | `Archmage Shymm: 0 quest turn-ins` |
| `quests archmage shymm ends` | `quest.fact` / `not_found` | `Archmage Shymm: 0 quest turn-ins` |
| `quests to turn in to archmage shymm` | `quest.fact` / `not_found` | `Archmage Shymm: 0 quest turn-ins` |
| `quests from archmage shymm` | `npc.quests_given` / `answered`, `gives 1 quests` | `Archmage Shymm gives 1 quest` |
| `what quests does archmage shymm give` | `npc.quests_given` / `answered`, `gives 1 quests` | `Archmage Shymm gives 1 quest` |

All eight candidate rows above were `npc.quests_given` / `answered`.
Singular turn-in copy is `<name>: 1 quest turn-in`; zero and plural use
`<name>: N quest turn-ins`. Missing NPCs remain `not_found` with
`npc_not_found`; unavailable relationship data is not displayed as zero.

## Independent SQL oracle

The verifier ran 96 positive Ask queries (12 phrasings × eight NPCs) and four
zero-giver queries. It checked the exact headline count and singular/plural
copy against `count(DISTINCT entity_id)` for JSONB containment using numeric
NPC IDs. Both groups on each `/npcs/<id>` page also matched the SQL counts or
rendered their explicit zero states. The two zero-giver controls retained
`partial` / `npc_quests_none_recorded`; their giver headlines intentionally
have no numeral.

| NPC ID | SQL givers | Ask giver headline count | SQL finishers | Ask turn-in headline count |
| ---: | ---: | ---: | ---: | ---: |
| 3 | 0 | — | 0 | 0 |
| 153 | 3 | 3 | 3 | 3 |
| 167 | 1 | 1 | 1 | 1 |
| 196 | 1 | 1 | 2 | 2 |
| 197 | 13 | 13 | 5 | 5 |
| 219 | 1 | 1 | 1 | 1 |
| 233 | 2 | 2 | 1 | 1 |
| 234 | 8 | 8 | 11 | 11 |
| 448 | 0 | — | 0 | 0 |
| 3047 | 1 | 1 | 0 | 0 |

## Verification

- RED: `go test -count=1 ./internal/askengine -run '^TestNPCQuestNaturalRouting$' -v`
  failed all 17 subtests before production edits: 16 uncovered phrasings
  missed the NPC intent; the legacy singular case printed `1 quests`.
  GREEN: all 17 passed after the routing and headline changes. The Go
  capture and collision tests also passed: zero matches against 365 existing
  queries. The verifier checked status/intent for 40 of those rows via HTTP.
- `PORT=19490 bash scripts/verify_npc_quest_natural.sh` exited 0:
  `SUMMARY pass_count=157 fail_count=0`.
- From `head/`, `go build ./...`, `go vet ./...`, and `go test -count=1 ./...`
  exited 0 with ext4 `TMPDIR`; 51 packages reported `ok`.
- `go test -count=1 ./internal/askengine -run 'TestAskEval' -v` on the
  live read-only target: `total=379 pass=379 fail=0`, zero skips
  (365 existing + 14 new). The new rows assert the existing view contract
  (`dungeon_level` kind, `npc_quests` mode) and the SQL-confirmed field counts.
- `PORT=19492 bash scripts/verify_ask_quest_chain.sh` exited 0:
  `SUMMARY pass_count=9 fail_count=0` (also 9/9 on the clean base).
- `PORT=19491 bash scripts/verify_ask_expand2.sh` exited 0 with a process-local
  ext4 `/tmp`: `SUMMARY pass=18 fail=0 py_rc=0 port_released=1`, including the
  frozen manifest and browser gates. The first clean-base run hit a Chromium
  launch failure at C10; no legacy verifier was edited for the rerun.
- `/usr/bin/python3 -m unittest discover -s toolkit/tests -p test_doc_lint.py`
  exited 0 (nine tests); `/usr/bin/python3 scripts/doc_lint.py` also exited 0.
