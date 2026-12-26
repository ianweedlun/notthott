# Notthott toolkit — schema/CLI/SDK spike (phase 2)

Read-only, single-record tooling for a pinned Forever build. This is a **spike**, not a
public service: it reads a private `forever-db` SQLite export and never ships, fetches, or
redistributes game data.

## What this proves

- A canonical read model for items/spells with explicit availability, missing fields,
  provenance, and gap IDs.
- A gap registry covering the spike's known limitations (structural and spike-specific).
- A manifest generator for build/locale/hotfix/tool/definitions and table/row counts.
- A CLI and OpenAPI contract for the read-only `/api/v1` surface.
- Tests that run without any game data (synthetic fixtures only).

No bulk export command exists by design. The public product is display-only; the spike DBs
stay private.

## Layers

| Layer | Status in this spike |
|---|---|
| `client` | Available: pinned CASC/`forever-db` export (build + hotfix) |
| `api` | Not wired: official API/news/patch notes are a separate oracle |
| `world` | Not wired: questie/addon/world data for gaps is a later layer |
| `derived` | Available: schema, gap registry, manifest, provenance |

Missing layers are reported as `not_wired`, never filled with guesses.

## Quick start

No runtime dependencies (Python 3.10+ standard library only).

```sh
cd toolkit
python -m notthott item --db /path/to/wowf-1.60.1.71542.sqlite 25
python -m notthott spell --db /path/to/wowf-1.60.1.71542.sqlite 1
python -m notthott gaps
python -m notthott manifest --db /path/to/export.sqlite --summary summary.json
```

Example item output (abridged):

```json
{
  "kind": "item",
  "id": 25,
  "availability": "available",
  "fields": {"name": "Worn Shortsword", "item_level": 2, "required_level": 1},
  "missing": [],
  "gaps": []
}
```

An item with no `ItemSparse` row is returned as `"availability": "partial"` with the missing
fields named explicitly and `gaps: ["item_sparse_missing"]`. A missing ID returns
`"availability": "not_available"` and exit code 3. DB errors exit 2; success exits 0.

`--summary` is optional JSON with export counters:

```json
{
  "runtime_s": 8.87,
  "storage_bytes": 156938240,
  "skipped_rows": 595,
  "missing_keys": 2,
  "client_keys_added": 145,
  "hotfix_errors": 0
}
```

Without it, the manifest's `export` fields are `null` with an explicit note — never invented.

## Local slice (read-only)

```sh
cd toolkit
python -m notthott serve --db /path/to/export.sqlite --host 127.0.0.1 --port 8000 \
  --audit corrections.jsonl
```

Serves `/` and `/search?q=` (capped at 20), `/items/{id}` and `/spells/{id}` detail pages
with the build/locale/hotfix banner and field provenance, and the JSON API:
`/api/v1/items/{id}`, `/api/v1/spells/{id}`, `/api/v1/search?q=&limit=20`,
and `/api/v1/manifest`. Unknown or forbidden API paths (`/api/v1/export`,
`/api/v1/bulk`, `/api/v1/assets/*`) return JSON 404; search rejects missing `q`,
`limit=0`, and `limit>20` with 400; a missing/unreadable export returns 503 JSON.
Per-route rate limits return 429 with `Retry-After`.

`/corrections` appends a proposal to the JSONL audit log; `/admin/corrections` shows the
queue and can append an approved/rejected review entry. Original audit entries are never
modified. No-op corrections (proposed equals current) are rejected. Access logs are
JSONL with `ts`, `method`, `path` (no query string), `status`, `latency_ms`, and `client`;
they contain no record data or response bodies.

Optional stale/conflict checks: `--secondary-db path` reads a second read-only export and
merges per record. Field disagreements become `conflicts` with client values primary;
build/locale/hotfix disagreements become `stale`. No value is invented or silently
preferred. See `docs/evidence/SELF-HOST.md` for the full runbook.

## Tests

```sh
cd toolkit
python -m pip install -e "./toolkit[test]"
python -m unittest discover -s tests -v
```

Tests build synthetic SQLite fixtures (no Blizzard data) and cover: available/partial/not-found
items and spells, missing-field reporting, provenance, the gap registry, manifest generation
with and without a summary, exit codes, the absence of a bulk/export command, OpenAPI/server
parity (paths, schemas, 400/404/429/503), forbidden routes, search validation, no-op
corrections, review validation, rate-limit 429, redacted access logs, stale/conflict merging,
CLI `serve --help` and exit codes 0/2/3, FTS5 sidecar build/capped search/503, the 50–100
entity harness, benchmark/load behavior (including `--fts-db`), and the data-boundary gates.

Clean-env packaging check:

```sh
bash scripts/smoke_install.sh
```

It installs the toolkit into a fresh venv, runs the `notthott` console script and
`notthott serve`, and exercises the real API and forbidden routes. CI runs the same checks
via `.github/workflows/ci.yml`.

## Phase 5 validation/launch tooling

`validation/` contains the expected-vs-actual harness (50–100 entities, provenance coverage,
mismatch CSV/JSON), a read-only benchmark for detail/capped search, and a load test that never
uses bulk behavior and checks `/api/v1/export` is still 404. See
`validation/PHASE5-CHECKLIST.md` and `validation/scorecard-template.md`.
On a new build: `forever-db defs update` → re-export →
`validation/check_defs_coverage.py` must report 0 `no_definition` rows
(build-watch card `t_aeda4c65`).

## Optional FTS5 sidecar

The default capped search is a leading-wildcard `LIKE` scan, which is simple but
does not scale with name length. `notthott search-index` builds an optional
FTS5 sidecar (derived data, ~11 MB for the current 1.60.1.71542 export) and
`serve --fts-db` uses it for `/api/v1/search` and `/search` when present:

```sh
notthott search-index --db export.sqlite --out index.sqlite
notthott serve --db export.sqlite --fts-db index.sqlite ...
```

The export stays read-only; the sidecar contains only `id`/`name` for items and
spells. Trigram tables handle substring name search; small unicode61 ID tables
index every item/spell ID so numeric queries return records by ID even when they
have no sparse display name (e.g. item 17). A query that is entirely digits is
matched against both the name and ID tables, matching the LIKE path's ID branch.
Rebuild it when the export changes (including a restore) and restart
the service. If the sidecar is missing or unreadable, search returns `503` rather
than silently serving stale results. Without `--fts-db`, behavior is unchanged.

## Privacy and limits

- `.gitignore` excludes `*.sqlite`/`*.db`; keep exports private and do not distribute them.
- `api` and `world` layers are not implemented; do not read them as available.
- `forever-db` v0.2.0 does not export per-table skipped/hotfix-change reports; the gap
  `tool_no_per_table_reports` records that limitation.
- This is not legal clearance, a public API, or a public service. See PLAN.md phases 3–5
  and `docs/evidence/SELF-HOST.md`.

## Next

The phase 4 vertical slice, P0 contract/negative tests, P1 self-host/packaging/stale-log
work, and the P2 validation/launch tooling are in place. The current 1.60.1.71542
export was regenerated locally and benchmarked/load-tested with the default LIKE
path and the optional FTS5 trigram path (search p50 6.11 ms → 0.184 ms; 200-request
load p50 237.5 → 221.3 ms, all 200 requests OK). Remaining: run the 50–100 entity
validation against real official-source expectations (the current run uses a
synthetic 60-entity fixture), and record the scorecard.
