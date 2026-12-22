# Phase 5 measurements — 2026-12-22

Live checks against the real `1.60.1.71542` export (`/tmp/nt-real-export/wowf-1.60.1.71542.sqlite`, 156,938,240 bytes, opened read-only) and a synthetic fixture DB for the upgrade case. These are local single-session measurements, not a production SLA.

## Results

| Check | Result |
|---|---|
| Per-route rate limit | Fresh server: 30 × `200` on `/api/v1/search`, then `429`; `Retry-After: 60` (search route limit 30/60 s) |
| Access-log redaction | Request `?q=SUPERSECRET_TOKEN_123` returned 200; the token is absent from the JSONL log; the path `/api/v1/search` is present |
| Correction intake → review | `POST /corrections` 200; audit entry written `open`; `POST /admin/corrections/{id}/review` with `status=approved` 200; audit shows `approved` |
| Correction turnaround | 2.0 s measured (2.2 s deliberate delay; audit timestamps have 1 s resolution). This is local workflow latency, not an operational SLA |
| Backup/restore | `sqlite3` online backup to a fresh file: 0.17 s; served copy returned a byte-identical `/api/v1/manifest` and `/api/v1/items/25` |
| Rebuild/upgrade manifest comparison | Fixture: build `1.60.1.71542` → `1.60.1.71543`, locale `enUS` → `enGB`, `data_rows` unchanged at 2,007,670; manifest diff flags `build.version` and `build.locale`; the upgraded copy's item 25 is `Worn Shortsword (upgrade fixture)` vs `Worn Shortsword` in the original |
| Clean install → serving (warm cache, synthetic DB) | Total 720.2 ms: venv 6.2 ms, install 581.2 ms, DB fixture 73.9 ms, server ready 58.8 ms |
| Clean install → serving (no cache, real export) | Install `--no-cache` 928.5 ms; server ready on the 157 MB / 2,007,670-row export 133.3 ms |
| CLI exit codes | `serve --help` 0; `serve --bogus` 2; `item 25` 0; `item 999999` 3; missing DB 2 |

## Commands / method

- Rate limit and redaction: `notthott serve` on the real export, then 40 sequential `GET /api/v1/search?q=...` requests; first 429 and headers recorded. The access log is JSONL with `path` only (query string excluded by construction).
- Correction: `POST /corrections` for item 25 / `description` with the exported current value and a distinct proposed value; read the audit ID; sleep 2.2 s; `POST /admin/corrections/{id}/review` with `status=approved`; diff the audit JSONL timestamps. The server does not write the export; only the audit file changes.
- Backup: Python `sqlite3.Connection.backup()` from the real export to `/tmp/nt-measure-backup.sqlite`; compare live manifest/item JSON between the original and a second server on the backup.
- Upgrade: copy the export, update `_meta.build_version`/`_meta.locale` and one `ItemSparse.Display_lang`, then compare `notthott manifest` output and the item 25 record. This is a fixture, not a real re-export; it demonstrates what the manifest comparison catches (build/locale) and what it does not (row content, which the API/record diff shows).
- Self-host: fresh `uv venv` + `uv pip install -e ./toolkit`; start `notthott serve`; poll `/api/v1/manifest` until 200. The warm run used the uv cache; the cold run used `--no-cache`.

## Limits

- Single session, localhost, no load balancer, no TLS, no production monitoring.
- 429 was observed on the search route; other routes have their own limits (`page` 120, details 60, manifest 30, correction 5, admin 10 per 60 s).
- Turnaround is clock-limited to whole seconds and was deliberately delayed to make the delta observable.
- The upgrade fixture changes metadata and one row; it is not a rebuild from DBCache and does not prove a real upgrade path.
- Uptime, incident history, production correction SLAs, and real customer load remain unmeasured (`TBD` in the scorecard).