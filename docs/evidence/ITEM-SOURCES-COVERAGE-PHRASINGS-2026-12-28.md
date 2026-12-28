# ITEM-SOURCES-COVERAGE-PHRASINGS-2026-12-28 — `what drops` / `where can I get` coverage + eval-21 rows

Task: `t_2e2a58f4` (bender). Base `77e6eb550bfeb25bfd03f04766cf15f175583b9702b46a2ac487e0d939de4272` (`origin/main`), branch `fix/ask-coverage-phrasings`. Candidate: this commit (board `metadata.candidate_sha`).

## What changed (exactly 4 files)

- `head/internal/askengine/parser.go` — 2 pure insertions inside `itemSourcesPatterns`; existing lines byte-identical, 0 other edits:
  - `(?i)^what\s+drops\s+(.+?)\s*[?.!]*$` (explicit plural form, inserted before the pre-existing optional-`s` line)
  - `(?i)^where\s+can\s+i\s+get\s+(.+?)\s*[?.!]*$` (canonical acquisition entry)
- `head/internal/askengine/item_sources_coverage_gate_test.go` — NEW. Hermetic
  `TestItemSourcesCoveragePatternsHermetic` (both phrasings match, correct targets, the
  new patterns do not claim `who drops` / `quests in elwynn forest`, no item.sources
  pattern claims a quest query) and live `TestItemSourcesCoverageGate` via
  `gatekit.ReadOnlyPool` / `gatekit.StartServer` / `GetJSON` / `url.Values` (skips cleanly
  without DSN): the two phrasings -> `item.sources` answered/partial with a non-empty,
  non-`Ambiguous item` main; 5 dynamic multi-ID exact-name items still `ambiguous` +
  `item.sources` under `what drops`; controls `who drops copper ore` = partial/
  item.sources and `quests from archmage shymm` = answered/npc.quests_given.
- `toolkit/validation/ask-eval-21-item-sources.csv` — NEW, 6 LF rows, 12-column header
  copied byte-for-byte from `ask-eval-20-item-sources.csv` (incl.
  `expected_view_kind=item_sources`, `expected_view_gap_codes`).
- `docs/evidence/ITEM-SOURCES-COVERAGE-PHRASINGS-2026-12-28.md` — this record.

Forbidden 0 diff: `engine.go`, `projection.go`, `store.go`, `held_drops.go`, `apiv1/`,
`openapi.*`, `eval_test.go`, all existing `*_test.go`, `scripts/` (0 `verify_*.sh`),
`AGENTS.md`, all other CSVs. `git diff 77e6eb5..HEAD --name-only` is exactly the 4 paths
above.

## Root-cause verification on the pinned base (important)

The card's measured premise — that both phrasings fall through to `item.fact` — was not
reproducible on `77e6eb5`. Live pre-patch matrix (read-only DSN, same gatekit harness):

- `what drops silk cloth` already matched the pre-existing
  `(?i)^what\s+drops?\s+(.+?)\s*[?.!]*$` line and returned `item.sources`
  (`partial`, view `item_sources`, gap `chance_not_recorded`, 1121 designed / 55 recorded).
- `where can I get silk cloth` already matched `itemGetPatterns`
  (`head/internal/askengine/ask_excellence.go:82`) and `tryExactItemAcquisition`
  (`ask_excellence.go:1578`), which resolves the exact item and calls
  `itemSourcesAnswer` with a canonical numeric id; it returned `item.sources`
  (`partial`, same counts).

So the patch does not rewrite routing: it adds the card-specified two lines to the
canonical `itemSourcesPatterns` slice. The explicit plural `what drops` line sits before
the pre-existing optional-`s` line (which stays byte-identical and still covers the
singular `what drop` form); the `where can I get` line is the canonical item.sources
entry (for exact items `itemGetPatterns` still wins, as before; for non-exact names it
is now reached through item.sources rather than the item.fact fallback). No
`engine.go`/`projection.go`/`store.go`/`held_drops.go`/`apiv1` change was needed or made.

Separate finding (not changed, outside this card's parser-only allowlist): for a
multi-ID exact name, `where can I get <name>` still returns the first exact ID's sources
instead of `ambiguous`, because `itemGetPatterns` runs before `itemSourcesPatterns` and
`tryExactItemAcquisition` picks the first exact ID. The card's explicit ambiguity
assertion is `what drops <name>`, which passes for all five dynamic names. Fixing the
`where can I get` precedence needs an engine/ask_excellence change and is a follow-up,
not silently folded into this parser-only patch.

## Pre/post live matrix (read-only PG, gatekit harness)

Pre = base `77e6eb5`; Post = candidate. `view` = JSON view kind; `gaps` = view gap codes;
`main` = headline source counts.

| Query | Pre status / intent / view / gaps | Post status / intent / view / gaps |
|---|---|---|
| what drops silk cloth | partial / item.sources / item_sources / chance_not_recorded (151); main 1121 designed, 55 recorded | same |
| where can I get silk cloth | partial / item.sources / item_sources / chance_not_recorded (151); main 1121 / 55 | same |
| what drops linen cloth | partial / item.sources / item_sources / chance_not_recorded (80); main 751 / 5 | same |
| where can I get linen cloth | partial / item.sources / item_sources / chance_not_recorded (80); main 751 / 5 | same |
| what drops copper ore | partial / item.sources / item_sources / (none), reason drop_sources_not_recorded; main 0 / 0 | same |
| where can I get copper ore | partial / item.sources / item_sources / (none), reason drop_sources_not_recorded; main 0 / 0 | same |
| what drops <multi-ID name> (5 names) | ambiguous / item.sources with candidate IDs | same |
| who drops copper ore (control) | partial / item.sources / (none) | same |
| quests from archmage shymm (control) | answered / npc.quests_given | same |

The parser insertions are behavior-neutral for these exact phrases on the pinned base
(the two pre-existing routes still win where they apply); the gate proves the phrasings
resolve to `item.sources` with real counts and that genuine ambiguity stays fail-closed.

## SQL expected-status derivation (`held_drops.go` `pgItemSourceCounts` + `itemSourcesResponse`)

`availability` is `empty` when both designed and recorded arrays are empty; `partial` when
any designed entry has `chance: null` (`hasIncompleteDesigned`); otherwise `available`.
`itemSourcesResponse` maps `empty` -> `partial` + reason `drop_sources_not_recorded`
(no gap entries), `partial` -> `partial` + gap `chance_not_recorded` with count
(designed - designed_with_chance), and `available` -> `answered`.

Read-only live PG (`oracle_v3_f1_b777b9da`, `PGOPTIONS` read-only + 15s timeout):

```sql
SELECT entity_id, property, jsonb_array_length(value_json::jsonb) AS n
FROM public.v_field_provenance
WHERE kind='item_source' AND entity_id::text IN ('4306','2589','2770')
  AND property IN ('designed','recorded')
ORDER BY entity_id, property;
-- 2589|designed|751
-- 2589|recorded|5
-- 4306|designed|1121
-- 4306|recorded|55

SELECT ts.entity_id, ts.property,
       count(*) FILTER (WHERE e->>'chance' IS NULL) AS null_chance
FROM public.v_field_provenance ts
CROSS JOIN LATERAL jsonb_array_elements(ts.value_json::jsonb) e
WHERE ts.kind='item_source' AND ts.entity_id::text IN ('4306','2589','2770')
  AND ts.property IN ('designed','recorded')
GROUP BY ts.entity_id, ts.property
ORDER BY ts.entity_id, ts.property;
-- 2589|designed|80
-- 2589|recorded|0
-- 4306|designed|151
-- 4306|recorded|0

SELECT count(*) FROM public.v_field_provenance
WHERE kind='item_source' AND entity_id::text='2770';
-- 0
```

Derivation:

| Item | ID | designed (null chance) | recorded | availability | status | reason | gaps | headline |
|---|---|---|---|---|---|---|---|---|
| Silk Cloth | 4306 | 1121 (151) | 55 | partial | partial | — | chance_not_recorded (151) | 1121 designed, 55 recorded |
| Linen Cloth | 2589 | 751 (80) | 5 | partial | partial | — | chance_not_recorded (80) | 751 designed, 5 recorded |
| Copper Ore | 2770 | 0 (0) | 0 | empty | partial | drop_sources_not_recorded | (none) | 0 designed, 0 recorded |

Entity IDs come from the exact-name provenance query: `silk cloth`=4306,
`linen cloth`=2589, `copper ore`=2770 (one distinct ID each).

## Ambiguity preservation (5 dynamic multi-ID exact names)

Live query (read-only), the same query the gate uses:

```sql
SELECT lower(value_json #>> '{}') FROM public.v_field_provenance
WHERE kind='item' AND property='name'
GROUP BY 1 HAVING count(DISTINCT entity_id) > 1
   AND lower(value_json #>> '{}') ~ '^[a-z ]+$'
ORDER BY 1 LIMIT 5;
```

Returned 5 clean names; `what drops <name>` was `ambiguous` / `item.sources` for all five
with these candidate IDs (probe, pre and post identical):

- `a bloodstained envelope` -> 22930, 22970
- `a careworn note` -> 22945, 22972
- `a crumpled missive` -> 22944, 22973
- `a dull and flat elven blade` -> 18513, 228695
- `advertising license application` -> 270887, 270888

The gate requires at least 3 names found and asserts every found name is still
`ambiguous` / `item.sources` under `what drops`; the live gate passed with 5/5.

## Eval totals proof

Base rows across `toolkit/validation/ask-eval-*.csv` excluding `21` (Python csv, header
excluded): 390. `ask-eval-21-item-sources.csv` adds 6 rows (12 columns each), so the
candidate total is 396.

Live gate `go test -count=1 -run TestAskEvalAll302Live ./internal/askengine` with the read-only
DSN logged:

```
ASK EVAL ALL 396 LIVE PG: total=396 pass=396 fail=0
--- PASS: TestAskEvalAll302Live (66.24s)
```

`TestAskEvalCount323` floor (>=323) passes at 396; the hermetic coverage test passes in
CI mode (no DSN) and `TestItemSourcesCoverageGate` passes live (not SKIP).

## Gates run on the candidate

- `go build ./... && go vet ./...` (ext4 TMPDIR): exit 0.
- CI-mode `env -u NOTTHOTT_DSN -u DATABASE_URL -u DSN go test -count=1 ./...`: exit 0
  (new hermetic test passes; live gate skips cleanly).
- Live full `go test -count=1 ./...` with the read-only DSN + `PGOPTIONS`: exit 0,
  no FAIL lines; `TestAskEvalAll302Live` 396/396 and `TestItemSourcesCoverageGate` PASS
  (see above).
- `git diff --check`: exit 0. Allowlist vs base: exactly the 4 files above.
- Doc-lint (`toolkit` `tests.test_doc_lint`): exit 0.