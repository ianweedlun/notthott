# Notthott toolkit — schema/CLI/SDK spike (phase 2)

Read-only, single-record tooling for a pinned Forever build. This is a **spike**, not a
public service: it reads a private `forever-db` SQLite export and never ships, fetches, or
redistributes game data.

## What this proves

- A canonical read model for items/spells with explicit availability, missing fields,
  provenance, and gap IDs.
- A gap registry covering the spike's known limitations (structural and spike-specific).
- A manifest generator for build/locale/hotfix/tool/definitions and table/row counts.
- A thin CLI and an OpenAPI stub for a future read-only `/v1` surface.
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
with the build/locale/hotfix banner and field provenance, `/api/v1/items/{id}`,
`/api/v1/spells/{id}`, `/api/v1/search?q=&limit=20`, and `/api/v1/manifest`.
`/corrections` appends a proposal to the JSONL audit log; `/admin/corrections` shows the
queue and can append an approved/rejected review entry. Original audit entries are never
modified. No bulk/export paths and no asset serving.

## Tests

```sh
cd toolkit
python -m unittest discover -s tests -v
```

Tests build synthetic SQLite fixtures (no Blizzard data) and cover: available/partial/not-found
items and spells, missing-field reporting, provenance, the gap registry, manifest generation
with and without a summary, exit codes, and the absence of a bulk/export command.

## Privacy and limits

- `.gitignore` excludes `*.sqlite`/`*.db`; keep exports private and do not distribute them.
- `api` and `world` layers are not implemented; do not read them as available.
- `forever-db` v0.2.0 does not export per-table skipped/hotfix-change reports; the gap
  `tool_no_per_table_reports` records that limitation.
- This is not legal clearance, a public API, or a public service. See PLAN.md phases 3–5.

## Next

The phase 4 vertical-slice spec and first local slice are in place (`server.py`,
`notthott serve`). Remaining: build backlog items 7–12, then the phase 5 validation plan.