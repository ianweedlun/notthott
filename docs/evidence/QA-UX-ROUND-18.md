# QA-UX-ROUND-18 — ask-graphics Card A live: view envelope + eval harness + OpenAPI

Date: 2026-12-22 · QA: dwight · Verdict: **PASS**

## Deploy-SHA gate (header, verbatim)

```
deployed_sha   1788d26cc05d887441757cd401fdc5105092ed48df2c9b6c27bf8a34d236bde6
target_sha     1788d26cc05d887441757cd401fdc5105092ed48df2c9b6c27bf8a34d236bde6
manifest_code  1788d26cc05d887441757cd401fdc5105092ed48df2c9b6c27bf8a34d236bde6
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Scope under test: ask-graphics Card A (commit `27e314d`, PR #67, squash merge `1788d26`):
`view` envelope in `/api/v1/ask`, 13 eval-harness columns + header-gated `check_view`,
OpenAPI `view` documentation. Spec: `docs/evidence/ASK-GRAPHICS-BRIEF.md` §1, §2.1, §4.3 (Card A slice).

## Results

### 1. `/api/v1/ask` envelope contract — PASS

| Query | status | intent | view |
|---|---|---|---|
| what quests are in redridge | answered | area | `kind:"area"`, zone 44, total 36 |
| quests in dun morogh | answered | area | `kind:"area"`, total 31 |
| Tell me about quest 247 | partial | quest.fact | `null` (non-area answer — correct, area is the only kind) |
| atlantis | not_found | item.fact | `null` |
| thunder | ambiguous | item.fact | `null` |
| what quests are in redridge at level 99 (eval row 04) | clarify | — | `null` (engine-side; eval green) |

- `view` present only on answered/partial; null for not_found / ambiguous / clarify; `error`
  case covered by `test_envelope_null_off_answered_partial` (asserts all four null statuses) — 19/19 envelope tests pass.
- Legacy keys intact on every probed response: `query,status,intent,main,body,trace,candidates,suggestions,rank,session_mode,session_note,reason,build,hotfix,exported_at` — no key renamed or removed; `view` is the only addition.
- `view.kind == "area"` on all answered area probes; area shape unchanged (alt, rows, cap, gaps, provenance, total_matching, truncated, zone, by_level_band, filters, source_fragment, suggestions, zone_candidates).
- Determinism: same query twice → byte-identical `view` (sha256 equal, `594329d34c56…`); full not_found response also byte-identical across repeats.
- No invented views: "where is hogger", "fly from stormwind to orgrimmar", "quest chain for the defias brotherhood", "show me a map of redridge" → all `view: null`, no map/route/chain content anywhere.

### 2. Eval harness — PASS

- `run_ask_eval.py` FIELDNAMES now 40 = 27 legacy + 13 `expected_view_*` columns (`expected_view_kind/mode/zone_id/uimap_id/focus_kind/focus_id/pin_count/path_id/path_points/node_count/edge_count/gap_codes/truncated`) — no silent drop; comment at the projection site names the gotcha.
- `check_view` is header-gated (`"expected_view_kind" in header_keys`) — eval files 02–04 keep their original checks.
- `ask-eval-02/03/04/05.csv` unmodified: `git diff 030fd71..HEAD` on all four is empty.
- Run on `ask-eval-05.csv` (private export wowf-1.60.1.71542 + world layer): **31/31 passed, 0 failed**, parse_failures=0, false_answers=0, exit 0.

### 3. OpenAPI — PASS

- Live `/api/v1/openapi.json` == packaged `toolkit/notthott/data/openapi.json` (canonical-JSON sha256 identical).
- `AskResult.view` documented (typed envelope description: present only on answered/partial, area the only kind) with `AskAreaView` schema.
- Live payloads validated with `validate_schema` from `toolkit/tests/test_openapi_contract.py`: answered, not_found, and ambiguous responses all validate against the live `AskResult` schema.

### 4. UI / detector (impeccable v4.13.20) — CLEAN

4 runs, 0 findings: `/ask` and `/ask?q=what quests are in redridge` × 1440x900 and 390x844.
The round-17 baseline finding (`body-text-viewport-edge` on `footer > div` at ≤480px) is **gone** — footer now carries horizontal padding at 390.

### 5. Browser probes (real viewports via device-metrics override) — CLEAN

- Overflow (`documentElement.scrollWidth > innerWidth`): 0 of 4 runs (1440: 1440/1425; 390: 390/375).
- Sub-12px text: 0 elements, all runs.
- Console errors: 0 on all four runs (console.error + window.onerror capture).
- Targets <24px: 48 at 1440 / 68 at 390 on the answered page — all inline prose links (quest/NPC names inside sentence text, e.g. "Gryan Stoutmantle", 11–15px tall). WCAG 2.5.8 exempts inline links → **WHITE** (probe noise, not a defect).

### 6. QA-11/12/13 regression spot checks — GREEN

`/dungeons` 200, `/dungeons/531` 200, `/item-sets` 200, `/item-sets/41` 200 (bonuses present),
`/search?q=arcanite` 200, `/zones/44` 200, `/zones/87` 200, `/quests/118` 200.

## Tickets

None RED. 1 WHITE (inline-link target size, exempted). 0 YELLOW, 0 GREEN this round.

## Verdict

**PASS** — Card A matches brief §1 envelope rules, §2.1 harness rules, and the Card A OpenAPI slice on deployed `1788d26`. Successor cards (map/route/chain views) owe fresh QA per SHA gate.
