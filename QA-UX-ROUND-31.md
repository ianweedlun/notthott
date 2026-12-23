# QA-UX-ROUND-31 — QA-28 RED-2 re-attack: trace-chip `#None` fix (live)

Date: 2026-12-23 · Assignee: dwight (card t_b851e10b) · Parent: t_c3ff34e0 (PR #108)

```
QA ROUND 31 — /ask trace chip, ambiguous chain/locate (QA-28 RED-2 re-attack)
deployed_sha   0dac94f50bee366bce13743c7373ab15a29fcb6547ee30c9c7f7bd609f8e5671
target_sha     0dac94f50bee366bce13743c7373ab15a29fcb6547ee30c9c7f7bd609f8e5671  (card t_b851e10b / PR #108)
manifest_code  0dac94f50bee366bce13743c7373ab15a29fcb6547ee30c9c7f7bd609f8e5671
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

## Verdict: PASS — 0 RED, 0 new YELLOW (1 known /ask detector advisory matches baseline)

## Checks

| # | Check | Method | Result |
| --- | --- | --- | --- |
| 1 | Deploy-SHA gate | `check-sha.sh 0dac94f5…` | MATCH (header above), live HTTP 200 |
| 2 | `#None` in API — C5 ambiguous chain | `GET /api/v1/ask?q=what chain leads to Stalvan` | 0 hits in full JSON body (1,408 bytes) |
| 3 | `#None` in SSR — C5 | `GET /ask?q=…` | 0 hits in HTML |
| 4 | Honest wording — C5 | trace[0] | `chain · Stalvan (unresolved)` + `gap · chain_ambiguous` ✓ |
| 5 | `#None` sweep — 12 more live chain/locate/route queries | API JSON count per query (table below) | 0 hits on every query, all statuses |
| 6 | Honest wording — ambiguous locate | `?q=where is Stormwind` | `locate · Stormwind (unresolved)` + `gap · locate_ambiguous` ✓ |
| 7 | SSR — resolved chain | `?q=what chain leads to Hogger` | 0 `#None`; renders `chain · WANTED: "Hogger" (#176)` ✓ |
| 8 | eval-06 offline | `run_ask_eval.py --db wowf-1.60.1.71542.sqlite --world-db world-questie…-v2.sqlite --template ask-eval-06.csv --no-search-baseline` | **20/20 passed, 0 failed**; parse_failures=0, false_answers=0, answered_with_unreported_gaps=0 |
| 9 | Detector @1440×900 | impeccable detect on `/ask?q=what chain leads to Stalvan` | 1 finding: `nested-cards` (warning) on `div.cands` — the ambiguity candidate chip row; matches the standing Round-22-era `/ask` baseline advisory, not a regression |
| 10 | Detector @390×844 | same URL | 1 finding: same `nested-cards` advisory; **no** `body-text-viewport-edge` on this page |
| 11 | Chain view regression spot | live queries | resolved chain (Hogger #176, Defias Brotherhood #65, 5,882-byte answer) renders with gap rows, 0 `#None` ✓ |
| 12 | Locate view regression spot | live queries | resolved locate (`locate · Hogger (npc #448)`, answered) + ambiguous locate (check 6), 0 `#None` ✓ |
| 13 | Route view regression spot | `?q=route from Stormwind to Ironforge` | status answered; trace `route · Stormwind, Elwynn → Ironforge, Dun Morogh`, 0 `#None` ✓ |

### Query battery (check 5 detail)

| Query | Status | `#None` |
| --- | --- | --- |
| what chain leads to Stalvan (C5) | ambiguous / not answered honestly | 0 |
| where is Stormwind | ambiguous | 0 |
| locate Stalvan | not_found (honest `query ·` trace) | 0 |
| what chain leads to Hogger | answered | 0 |
| quest chain for the Defias brotherhood | answered | 0 |
| where is the Deeprun Tram | not_found (`locate · Deeprun Tram (unresolved)`) | 0 |
| where is Hogger | answered | 0 |
| locate Wildhammer | not_found | 0 |
| what quests lead to Stalvan | not_found (`area · unresolved zone`) | 0 |
| route from Stormwind to Ironforge | answered | 0 |
| how do I get to Ironforge | not_found | 0 |
| what items give fire resistance | not_found | 0 |
| how do I find Stalvan Mistmantle | not_found | 0 |

## Redo check (command line used for eval-06)

```
python3 toolkit/validation/run_ask_eval.py \
  --db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
  --world-db /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite \
  --template toolkit/validation/ask-eval-06.csv --no-search-baseline
```

(Note for future rounds: omitting `--world-db` makes all area/locate rows fail with
`world_layer_unavailable` — that is harness misuse, not a product defect.)

## Carried (not re-filed, no new evidence)

- QA-27 YELLOW-1 (low): unknown query-param NAMES silently ignored on page+API (ab674db) — not re-probed this round, no ask-surface touch.
- 429 limiter aggressiveness (>10 req/s) — known R1 behavior, documented Round 26.
- `/ask` `nested-cards` detector advisory — standing baseline advisory on `div.cands`.

No open REDs. QA-28 RED-2 is verified fixed on the deployed build.
