# Blizzard API private pilot import — report

**Task:** `t_9b093f18` (from `docs/evidence/BLIZZARD-API-COVERAGE.md` §7 "Smallest first
step" + §9). **Date:** 2026-12-22. **Scope honoured:** private import only —
private SQLite outside the repo, no API bodies/tokens/credentials in git, no
Oracle rows, no display/page/server changes, `ORACLE_RULES_VERSION`
unchanged. Counts only below; no API text or values are reproduced.

## What was delivered

- `toolkit/notthott/world_blizzardapi.py` — stdlib-only
  (`urllib` + `json` + `sqlite3`) importer, CLI `import-blizzardapi`.
  Credentials are read only from `BLIZZARD_CLIENT_ID` /
  `BLIZZARD_CLIENT_SECRET` (clear failure naming the missing variable,
  values never printed/logged/stored); OAuth via `client_credentials`;
  US host; `Battlenet-Namespace: static-forever-us`; `locale=en_US`;
  polite rate limit (default ≤10 req/s, `--rps` override) with 429/5xx
  backoff honouring `Retry-After`; file response cache in the private
  `--cache-dir` so re-runs do not re-burn quota. Output is built in a temp
  file beside `--out` and atomically replaced — a failed run never leaves
  a partial/half-written database.
- **Build guard:** every run makes one always-live (uncached) guard probe
  and refuses to import unless the resolved `battlenet-namespace` header
  is exactly `static-1.60.1_70399-forever-us`; on a mismatch it stops and
  reports the new resolved namespace + build. Covered by a synthetic test
  (fake 71542-resolved response → guard trips, zero detail calls, no
  output file written).
- DB schema: `api_responses(endpoint, path, namespace_requested,
  namespace_resolved, build, retrieved_at, http_status, schema,
  schema_revision, response_sha256)`, `entities(endpoint, entity_id, path,
  response_sha256, body_json)` holding the raw JSON per entity (indexes
  included), and `import_meta` (source, namespaces, build, counts, call /
  cache-hit / 429 counters). Cached rows keep their original
  `retrieved_at`/hash from first fetch.

## Live run results

| Set | Endpoint | Index count | Details fetched | Expected (§4.5/§7) |
|---|---|---:|---:|---:|
| achievements | `achievement/index` + details | 176 | 176 | 176 ✓ |
| item sets | `item-set/index` + details | 163 | 163 | 163 ✓ |
| talents | `talent/index` + details | 652 | 652 | 652 ✓ |
| talent trees | `talent-tree/index` (27 spec + 9 class hrefs) | 36 | 36 | 36 ✓ |

- Resolved namespace / build on every recorded response:
  `static-1.60.1_70399-forever-us` / `1.60.1_70399` (1,032/1,032
  provenance rows, all HTTP 200 — the guard passed live).
- Calls: run 1 (cold cache) 997 live calls incl. token + guard probe,
  301.1 s elapsed, 0 × HTTP 429 retries. Run 2 (after fixing the
  talent-tree `key.href` index shape — see caveats) 38 live calls
  (token + guard + 36 tree details), 995 cache hits, 12.6 s. Total live
  calls across both runs: 1,035 for 1,032 stored responses
  (1 guard + 4 indexes + 1,027 details).
- Private SQLite:
  `/home/ian/notthott-data/world-blizzardapi-static-1.60.1_70399-forever-us.sqlite`,
  3,313,664 bytes. Cache:
  `/home/ian/notthott-data/blizzardapi-cache/` (outside the repo).

## Cross-check vs the 71542 client export (counts only)

Re-measured this run against `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`,
agreeing with `docs/evidence/BLIZZARD-API-COVERAGE.md` §4.5:

- achievements: 176/176 API IDs present in client `Achievement`;
  name/description/points/category each match **176/176** (and each field
  present 176/176 in the API payloads).
- item sets: 163/163 names match client `ItemSet`; per-set API effect
  count equals client `ItemSetSpell` row count for **159/163** sets;
  895 API item refs and 455 API effects in total (159/163 and both totals
  match §4.5 exactly).
- talents: of 652, 556 carry spell + class + rank descriptions and 467
  carry a specialization (presence counts only).
- talent trees: 36 trees, 934 total nodes (467 class + 467 spec; §4.5).
- item icon `file_data_id` match **79/80**: this is the §4.5/§7 media
  sample figure — the pilot slice deliberately does not fetch media
  endpoints, so it was **not** re-measured in this run; cited from §4.5.

## Caveats

- **Build mismatch (flagged):** the API serves build `1.60.1_70399`, our
  client pin is `1.60.1.71542`. Per coverage §7 this layer is flagged and
  not comparable for conflict resolution until the namespace serves 71542
  (the guard will trip loudly if/when it does — the new build will need a
  deliberate re-pin, not a silent import).
- **Terms / display decision pending:** API-derived data sits under the
  Blizzard Developer API terms (registered-app personal-use licence per
  coverage §9 decision 3). This pilot keeps everything in a private layer;
  what may be displayed publicly is still an open owner decision. No
  Oracle rows were written and `ORACLE_RULES_VERSION` is unchanged.
- Talent-tree index entries nest the href under `key.href` (not a flat
  `href`); the importer handles both shapes, and the synthetic fixture
  was updated to the real nested shape after the first live run exposed
  it (0 trees fetched on run 1; fixed and re-run from cache, run 2).
- The guard costs 1 live call per run even on a fully cached re-run, by
  design, so a build flip is always detected before any import.

## Tests

- New `toolkit/tests/test_world_blizzardapi.py` (7 tests, synthetic fake
  transport, no network): happy-path counts + provenance hashing
  (SHA-256 checked against the exact fixture body), build-guard trip on a
  fake 71542-resolved namespace (no output written, no detail calls),
  missing-env failure with zero transport calls, 429 + `Retry-After`
  backoff then success, second run all-cache-hits except the live guard,
  no secrets in report output or DB tables, clean CLI missing-env path.
- Full suite in the worktree with the yaml/jsonschema-equipped
  interpreter: **360 tests, OK** (none skipped).

## Exact re-run command

```sh
cd /home/ian/projects/notthott/toolkit
python3 -m notthott import-blizzardapi \
  --out /home/ian/notthott-data/world-blizzardapi-static-1.60.1_70399-forever-us.sqlite \
  --cache-dir /home/ian/notthott-data/blizzardapi-cache
```

(`BLIZZARD_CLIENT_ID` / `BLIZZARD_CLIENT_SECRET` must be in the
environment; they are never accepted as flags or written anywhere.)
