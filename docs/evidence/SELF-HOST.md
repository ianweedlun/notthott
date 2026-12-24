# Notthott self-host runbook

Private/local read-only slice. This is not a public deployment guide. Launch
decisions rest with the owner; see `docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`.

## 1. Prerequisites

- Python 3.10+ (standard library at runtime; test extras optional).
- A local `forever-db` SQLite export with `_meta`, `Item`, `ItemSparse`,
  `Spell`, `SpellName`, and `_hotfixes` (the last may be empty/absent for a
  build-only export).
- Read access to the export. The toolkit opens it read-only; never point it at
  a writable working copy you intend to keep as the source of truth.
- `curl` and a shell for smoke checks. Optional `jq` for manifest comparisons.
- No runtime dependencies, no bulk/export command, no asset serving.

Data boundary: the operator must have their own licensed/permissioned data.
Do not distribute the export, a bulk dump, or an audit log containing submitted
corrections. Code/schema can be self-hosted; data is separate.

## 2. Install in a clean environment

```sh
cd /path/to/notthott
python3 -m venv .venv
. .venv/bin/activate
python -m pip install -e ./toolkit
notthott --help
```

For a repeatable packaging check:

```sh
bash scripts/smoke_install.sh
```

That script builds a clean venv, installs the toolkit, runs the console script,
starts `notthott serve`, checks item/spell/manifest/search, and verifies
`/api/v1/export` and `/api/v1/assets/...` return 404.

## 3. Configuration

| Setting | Flag | Default | Notes |
|---|---|---|---|
| Database path | `--db` | required | Read-only SQLite export |
| Bind host | `--host` | `127.0.0.1` | Keep localhost unless intentionally exposed |
| Bind port | `--port` | `8000` | Pick a free port |
| Audit path | `--audit` | `corrections.jsonl` | Append-only JSONL corrections/reviews |
| Access log | `--log` | stderr | JSONL: ts/method/path/status/latency_ms/client |
| Secondary source | `--secondary-db` | none | Optional read-only second export for stale/conflict checks |
| Per-route rate limits | `--rate-limits` | shipped defaults | Optional JSON object (`route: requests per 60 s`), e.g. `{"search": 100000}`. Load-test/ops override only; the shipped per-IP defaults stay the default and are the documented ceiling. |

Bind example:

```sh
notthott serve \
  --db /var/lib/notthott/export.sqlite \
  --host 127.0.0.1 --port 8000 \
  --audit /var/lib/notthott/corrections.jsonl \
  --log /var/lib/notthott/access.jsonl
```

Do not expose `0.0.0.0` directly without a trusted reverse proxy, TLS, and a
decision about the public API rights basis. The read API is single-record only;
there is still no bulk/export/asset route.

The DB path must contain the expected tables. If it cannot be opened, API
requests return `503 {"error":"unavailable"}` rather than partial data.

## 4. Start/stop/restart

Foreground:

```sh
notthott serve --db /var/lib/notthott/export.sqlite --audit /var/lib/notthott/corrections.jsonl
```

Ctrl-C stops it cleanly (`serve_forever` handles `KeyboardInterrupt`).

systemd example (adjust paths/user):

```ini
[Unit]
Description=Notthott read-only slice
After=network.target

[Service]
User=notthott
WorkingDirectory=/opt/notthott
ExecStart=/opt/notthott/.venv/bin/notthott serve --db /var/lib/notthott/export.sqlite --audit /var/lib/notthott/corrections.jsonl --log /var/lib/notthott/access.jsonl
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now notthott
sudo systemctl status notthott
sudo systemctl stop notthott
sudo systemctl restart notthott
```

Check the port/log before declaring healthy:

```sh
curl -fsS http://127.0.0.1:8000/api/v1/manifest
curl -fsS http://127.0.0.1:8000/api/v1/items/25
```

## 5. Audit log: backup, rotate, restore

`corrections.jsonl` is append-only. Never edit or rewrite prior entries.

Backup:

```sh
ts=$(date -u +%Y%m%dT%H%M%SZ)
cp /var/lib/notthott/corrections.jsonl "/var/backups/notthott/corrections-$ts.jsonl"
sha256sum "/var/backups/notthott/corrections-$ts.jsonl" > "/var/backups/notthott/corrections-$ts.jsonl.sha256"
```

Rotate (start a new file, keep the old one archived):

```sh
ts=$(date -u +%Y%m%dT%H%M%SZ)
mv /var/lib/notthott/corrections.jsonl "/var/backups/notthott/corrections-$ts.jsonl"
# recreate/append continues in a new corrections.jsonl; the server opens by path per write
sha256sum "/var/backups/notthott/corrections-$ts.jsonl" > "/var/backups/notthott/corrections-$ts.jsonl.sha256"
```

Validate the JSONL before archiving:

```sh
while IFS= read -r line; do printf '%s' "$line" | jq -e . >/dev/null || exit 1; done < /var/backups/notthott/corrections-$ts.jsonl
```

Restore: stop the service, replace the audit path with the verified backup,
start, and confirm the review queue shows the expected entries. Retention is an
operator/legal decision; do not delete audit entries that are under review or
needed for an incident.

Access logs (`access.jsonl`) are operational, not the correction record. Use
the same backup/rotate pattern if policy requires them, and keep them free of
query strings, response bodies, and record data (the server logs path only).

## 6. Rebuild/upgrade via manifest comparison

Pin the build/locale/hotfix/DBCache hash before comparing.

```sh
notthott manifest --db new-export.sqlite --summary new-summary.json > new-manifest.json
notthott manifest --db old-export.sqlite > old-manifest.json
```

Compare the canonical counters explicitly:

```sh
jq '.build, .hotfix, .tables, .export, .gaps' new-manifest.json
jq '.build, .hotfix, .tables, .export, .gaps' old-manifest.json
```

What to check:

- `build.version` / `build_key` / `locale` / `hotfix.status` / `hotfix.dbcache_sha256`.
- `tables.data_rows`, `meta_rows`, `hotfix_rows`, `ok`, `failed`.
- `hotfix.entries` and `entries_total` (upserts/deletes/reverts/ignored).
- `export.skipped_rows`, `missing_keys`, `client_keys_added`, `runtime_s`,
  `storage_bytes`; `export.note` when no summary was supplied.
- `gaps.total` and counts by status; any new gap ID is a finding, not noise.

Report changed counts and gaps explicitly. Keep the old export until the new
one is validated and the manifest diff is reviewed. Rollback = point at the old
export/backup and restart; do not mutate the old export in place.

Packaging upgrade:

```sh
python -m pip install -e "./toolkit[test]"
cd toolkit && python -m unittest discover -s tests -v
bash scripts/smoke_install.sh
```

Then restart the service and re-run the manifest comparison against the previous
release. If the DB changed, the manifest diff is the upgrade record.

## 7. Optional FTS5 sidecar

Build a derived trigram index and point the server at it:

```sh
notthott search-index --db export.sqlite --out index.sqlite
notthott serve --db export.sqlite --fts-db index.sqlite ...
```

The index is derived data: back up the export, not a hand-maintained index, and
rebuild the index after restoring the export or after any export change. If the
sidecar is missing/unreadable, search returns `503` instead of falling back to
stale results. The default LIKE path remains available when `--fts-db` is omitted.

## 8. Secondary source / stale-conflict checks

Optional:

```sh
notthott serve --db primary.sqlite --secondary-db secondary.sqlite ...
```

The secondary export is read-only and must be licensed/permissioned for the
comparison. The server marks records `conflicting` when field values differ or
`stale` when build/locale/hotfix differ, keeps client values primary, and
surfaces the secondary values for review. It never invents a value or silently
picks a winner. Search and manifest remain primary-source unless explicitly
extended.

## 9. Uptime and incident notes

This is a single-node local slice; no SLA is implied. Track and alert on:

- Availability: `/api/v1/manifest` returns 200; alert after 3 consecutive failures or any 5xx burst.
- Latency: p95 detail/search; investigate sustained p95 above the local budget.
  The 200-request/10-concurrency run measured 451 ms p95. The 25-concurrency/
  300 s capacity run (raised rate limits) measured 1,312 ms p95 overall, with
  `/api/v1/manifest` at 1,339 ms p95 because it counts every table per request.
  With the shipped per-IP limits, 25 concurrent clients from one IP get 429 by
  design (~3.05 req/s aggregate sustained), so that run is not a capacity
  number. Set the budget per deployment; see `PHASE5-MEASUREMENTS-02.md`.
- Errors: 5xx rate, 429 rate, and 503 cases (DB/index unavailable). A 503 is a health signal, not a silent fallback.
- Corrections: open count, age of oldest open correction, review lag, and audit write failures.
- Data boundary: backup/restore drill results, audit log integrity, and any unexpected export/asset route (must be 404).

Incident roles: operator (self-host/restore), reviewer (correction queue), owner (launch/legal/rights). Severity: SEV1 data unavailable or a data-boundary leak; SEV2 degradation or search index 503; SEV3 correction backlog/operational issue.

Rollback: stop the service, point `--db` at the previous export/backup (keep the old export), restart, and verify `/api/v1/manifest` and one known detail record. The audit log is append-only; do not rewrite it. Backups should be encrypted at rest and access-restricted; correction text is sensitive even though the access log contains path only.

Known gaps: single node, no TLS/reverse proxy configured here, no uptime history, no production-scale load test, spell 87 remains an export defect, the validation slice is 64 entities, and hotfix entries have no DBCache replay. Record actual incident/uptime data separately; this section is a plan, not a measurement.

## 10. Troubleshooting

- `503 unavailable`: DB path wrong/unreadable, or the export lacks tables. Fix
  the path/permissions; do not run with a partial DB.
- `404` on `/api/v1/export`, `/api/v1/bulk`, `/api/v1/assets/*`: expected; these
  routes do not exist by design.
- `400` on search: missing/blank `q`, non-integer `limit`, or `limit` outside
  1..20. The cap is 20; `limit=21` is rejected, not truncated.
- `429 rate_limited`: per-route sliding window exceeded; honor `Retry-After`.
- `notthott item ...` exits `3` for `not_available`, `2` for DB/usage errors,
  `0` on success. `notthott serve --help` exits `0`.

## 11. Public launch

The legal-gate structure (G1–G8) was removed by owner decision on 2026-12-22;
see `docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`. Launch decisions rest with the owner.
This runbook does not grant rights or clear a public deployment.

## 12. Free API + embeddable tooltips (v0)

The read API is public and credential-free: no API key, no cookies, no
analytics. CORS allows `GET`/`HEAD` only. The machine-readable contract is
served at `/api/v1/openapi.json` (generated from `toolkit/openapi.yaml`; after
editing the YAML, regenerate with
`python toolkit/scripts/generate_openapi_json.py` — the contract tests fail
if the generated JSON drifts).

Embed tooltips on any page by loading the script and marking links with a
`data-notthott="kind:id"` attribute (five live kinds: `item`, `spell`,
`quest`, `npc`, `object`):

```html
<script src="https://notthott.example/embed/tooltips.js" defer></script>
<a href="https://notthott.example/items/19019" data-notthott="item:19019">Thunderfury</a>
<a href="https://notthott.example/spells/1" data-notthott="spell:1">A spell</a>
<a href="https://notthott.example/quests/9001" data-notthott="quest:9001">A quest</a>
<a href="https://notthott.example/npcs/111" data-notthott="npc:111">An NPC</a>
<a href="https://notthott.example/objects/555" data-notthott="object:555">An object</a>
```

On hover/focus (first tap on touch screens) the script fetches that record's
JSON (`GET /api/v1/<kind>s/<id>`) from the same origin that served
`tooltips.js`, credentials omitted, and renders the name (quality-coloured
for items, from the record's own `quality_id`), key facts, and the
attribution line linked to the record page:
`Data: Notthott · WoW: Forever 1.60.1.71542`. An unknown ID renders an
explicit "Not available in this build" tooltip. Self-hosters keep the shipped
per-route rate limits; the script caches per page load and makes no other
requests. Docs page: `/embed`.
