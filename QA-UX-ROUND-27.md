# QA Round 27 — F5 API parity live: /api/v1/quests + /api/v1/items filter parity, OpenAPI, page-vs-API set parity, 400 semantics

Date: 2026-12-23 · Assignee: dwight (card t_4b47bebb) · Verdict: **PASS (1 YELLOW-low, no RED)**

## Deploy gate (check-sha.sh, target = card sha ab674db from t_97f1d394 landing handoff, PR #97)

```
deployed_sha   ab674db8169dcd85d89cb71b5602a9cff3662bfcb3e3bf31687f75f42bcf4f2e
target_sha     ab674db8169dcd85d89cb71b5602a9cff3662bfcb3e3bf31687f75f42bcf4f2e
manifest_code  ab674db8169dcd85d89cb71b5602a9cff3662bfcb3e3bf31687f75f42bcf4f2e
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Data provenance: site build 1.60.1.71542 (key 8974db19…); hotfix 5408a3ff (172,532 entries,
`/api/v1/manifest`); manifest `export.exported_at` is null on this pin (no fresh export row) —
per-field provenance on detail endpoints carries its own exported_at (e.g. client item fields
`2026-12-22T01:34:11Z`, quest title `oracle:quests.title` from world:questie 1.60.1.69893).

## Ruled semantics — all verified live (deployed ab674db)

| Ruling | Expected | Live | |
|---|---|---|---|
| quest level band 0–60 | `level_min=-1` and `level_max=61` → 400 "must be between 0 and 60"; 0–60 accepted | 400/400 with that exact rationale; 200 with results | ✓ |
| inverted band | `level_min=40&level_max=10` → 400 | 400 "at least cannot be greater than at most" | ✓ |
| unknown option values | `zone=999999`, `side=999`, `side=horde`, `slot=999`, `class=999`, `quality=purple` → 400 | all 400, "Unknown … value … for this index" style rationale | ✓ |
| NULL sentinel | `zone=unknown` → 200 with rows (D5) | 200, 50 rows page 1 | ✓ |
| Non-equippable bucket | `slot=0` is a real option (INVTYPE_NON_EQUIP) | 200, rows returned | ✓ |
| item level band unbounded above | `item_level_max=9999` (i.e. `level_max` on /items) → 200; negative → 400 | 200 / 400 | ✓ |
| pagination rules | `page=abc` → 400; `page_size=101` → 400; `page_size=100` → 100 rows; beyond last → 404 `page_not_found` with `page`/`last_page`/`total` | all as ruled (quests total 6,362, last_page 128) | ✓ |
| set parity quests | HTML `/quests?level_min=10&level_max=20&side=1` rows == API same query, same order | identical ID sequences | ✓ |
| set parity items | HTML `/items?quality=4&slot=15` == API same query | identical ID sequences | ✓ |
| set parity sentinel | HTML `/quests?zone=unknown` == API same query | identical | ✓ |
| 400/404 semantics match HTML | HTML indexes return the SAME status codes for the same bad inputs (shared `_parse_browse_params` path) | `/quests?level_min=-1` 400 (same rationale text), `/quests?page=99999` 404, `/items?slot=999` 400, `/items?quality=purple` 400 | ✓ |
| envelope shape | `kind/filters/page/page_size/pages/total/count/results` with per-row `id/name/path/detail` + layer extras | exactly that; e.g. quest 610 carries `zone_id/level/side` | ✓ |
| provenance intact | detail endpoints keep full per-field provenance | `/api/v1/items/19019` provenance: per-field layer/source/build/locale/tool/exported_at/status; `/api/v1/quests/87` per-field world:questie provenance — F5 did not touch them | ✓ |
| OpenAPI regenerated, not hand-merged | `toolkit/scripts/generate_openapi_json.py` output on ab674db byte-equals the deployed `/api/v1/openapi.json` | reran the generator in a clean ab674db worktree → **identical** to live (17 paths) | ✓ |
| OpenAPI documents every param | /quests: zone, level_min, level_max, side, level_unknown, page, page_size; /items: quality, slot, class, level_min, level_max, page, page_size; responses 200/400/404/503 | both paths document exactly those params and all four statuses | ✓ |

Design note (from source): the API route calls the same `_browse_spec`/`_parse_browse_params`/
`_browse_query` path as the HTML indexes, so param parity and 400 semantics are identical by
construction — verified live, not just read.

## Tickets

### YELLOW-1 (low) — unknown query param NAMES are silently ignored on both surfaces (ab674db)
`/api/v1/items?item_level_min=-5` → 200 **unfiltered** (the param name doesn't exist; the
item level filter is `level_min`). The HTML form only emits real names, but an API consumer
who guesses `item_level_min` gets a 200 with `filters: {}` and a row count that silently
changes meaning. Assessment: parity-consistent (HTML behaves identically — same parser), and
the envelope's echoed `filters` object does honestly reveal that nothing was applied, so this
is a footgun, not a rule break. Suggested follow-up: 400 `unknown_filter` for unrecognized
filter-shaped params, or at minimum document "unknown params are ignored" in OpenAPI.
Evidence: `curl /api/v1/items?item_level_min=-5` → 200, `filters: {}`; same on HTML.

## WHITE (discarded)

- Manifest `export.exported_at` is null — pre-existing data-provenance gap, out of F5 scope;
  per-field provenance on details is intact.
- `X-Served-By` is the only custom header on list responses; build pin lives in
  `/api/v1/manifest`. Consistent with prior rounds, not re-filed.

GREEN: none this round. (The shared-parse-path design is the right call — worth keeping as
the pattern for any future list API.)

## Full test suite

`python3 -m unittest discover -s tests -q` on clean ab674db worktree:
**Ran 672 tests in 303.172s — OK** (matches the landing handoff's count exactly).

## Impeccable gate

Detector (bundled CLI): `https://notthott.weedlun.me/quests` and `/items` at 1440x900 and
390x844 → **0 findings on all four** (exit 0). No page markup changed in PR #97 (server.py,
openapi.yaml/json, tests only) — the two affected indexes were still scanned as the touched
surface. Prior known advisories on other routes out of scope.

## Check count

24 checks (18 ruled-semantics/probe rows incl. 400-validation trio + 3 set-parity sweeps +
beyond-last 404 body assertions + OpenAPI regeneration diff + param/status inventory + 2
detail provenance reads + 4 detector runs + HTML-vs-API status quartet). Verdict: **PASS**.
