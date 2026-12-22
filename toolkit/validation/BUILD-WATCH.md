# Build watch — WoW: Forever live build (pinned 1.60.1.71542)

**Date:** 2026-12-22
**Script:** `scripts/watch_build.py` (stdlib only, no install step)
**Pinned export:** `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (`_meta.build_version = 1.60.1.71542`, `_meta.product = wowf`, `_meta.build_key = 8974db196b2e67b4609f41ce1a88f552`)
**State file:** `/home/ian/notthott-data/build-watch.json`
**Result:** live source returns `1.60.1.71542`, matching the pin. Real run #1 (no state) silent + created state; real run #2 silent and left the state byte-identical; a temp state seeded with `1.60.1.71427` produced exactly one alert line and the immediate re-run was silent. Error paths exit 2 with one stderr line and leave state untouched. **No cron job was registered from this card** — the command and schedule are in [Cron wiring](#cron-wiring).

## Source choice

**Chosen: Blizzard's NGDP version service, BPSV plaintext table over HTTPS.**

```
https://us.version.battle.net/v2/products/wowf/versions     (primary, TLS)
https://eu.version.battle.net/v2/products/wowf/versions     (fallback, same table)
http://us.patch.battle.net:1119/wowf/versions               (legacy fallback, plaintext)
http://eu.patch.battle.net:1119/wowf/versions               (legacy fallback, plaintext)
```

All four return the same 752-byte table today (`HTTP/2 200`, `content-type: text/plain; charset=utf-8`, `content-length: 752`, `cache-control: max-age=1, stale-if-error=86400`, `content-id: 4204291`). Response on 2026-12-22:

```
Region!STRING:0|BuildConfig!HEX:16|CDNConfig!HEX:16|KeyRing!HEX:16|BuildId!DEC:4|VersionsName!String:0|ProductConfig!HEX:16
## seqn = 4204291
us|8974db196b2e67b4609f41ce1a88f552|923911cd4be5bfb5bda70fb7d1faef6d||71542|1.60.1.71542|0d21f2f209a32c57f8c9b838cb35fd0a
eu|8974db196b2e67b4609f41ce1a88f552|923911cd4be5bfb5bda70fb7d1faef6d||71542|1.60.1.71542|0d21f2f209a32c57f8c9b838cb35fd0a
...
```

- **Field used:** `VersionsName` of the `us` row (falling back to the first row) → `1.60.1.71542`. `BuildId` (`71542`) is carried into the state file as a sanity value.
- **Why it's the right source:** this is Blizzard's own version metadata for the launcher — a build is "live" here before any third-party index notices. One anonymous GET, ~750 bytes, no key/token. `BuildConfig` (`8974db19…`) and `ProductConfig` (`0d21f2f2…`) match `_meta.build_key` / the export manifest, so the pin and the source are cross-checked on every alerting run. HTTPS v2 is primary; the plaintext `patch.battle.net:1119` hosts are kept only as a fallback.
- **Operator note incorporated:** the `/v2/products/wowf/versions` endpoint and the `wow_classic_beta` PTR mapping were verified live in `t_69dfe8f9` (`DEEP-SPIKE-CASCETTE-RS.md` §3, commit `21d18a1`); this watcher uses that endpoint. `https://us.version.battle.net/v1/products/wowf/versions` returns 404 — v2 only.
- **Corroborated 2026-12-22:** `https://wago.tools/api/builds` lists `wowf` newest = `1.60.1.71542` (`build_config 8974db196b2e67b4609f41ce1a88f552`, `created_at 2026-12-18 00:58:07`) and a `wow_classic_beta` row `1.60.2.71567` (`build_config 9014e1bae2db2fbab584501f1ad5e600`) — identical to the CDN rows.

Rejected as primary:

| Candidate | Why not primary |
|---|---|
| `https://wago.tools/api/builds` | Works and agrees today, but it is a third-party cache of the same CDN data, the whole product map is one file per poll, and its rows are **not ordered by version/date** (`wow_classic_beta[0]` is `5.5.0.62071` from 2025-07-18 even though the product also has `1.60.2.71567` from 2026-12-19), so "latest" needs sorting logic and trust. Fine as a manual cross-check, not as the watcher's only source. |
| `https://wow.tools/api.php?request=versions` | `404 Not Found` on 2026-12-22 — no such endpoint. Scraping its HTML would be brittle. |
| `https://us.version.battle.net/v2/summary` | 1,328 product rows, works, but you then have to fetch and filter the product row; the per-product `/versions` call is the direct answer. |
| `cascette-rs` | Verified in `DEEP-SPIKE-CASCETTE-RS.md` as the reference that proved the endpoint/product names, but it is not a dependency: no CLI (only `cascette-agent`/`cascette-ribbit`), no current crates.io release, no DB2/WDC decode, and a broken local-extract path at HEAD. For a version string it would be a Rust toolchain for one HTTP GET + BPSV parse. Keep the report as reference only. |

Notes on the endpoint:

- HTTPS v2 is the primary; if both `version.battle.net` hosts fail, the script falls back to the legacy `http://{us,eu}.patch.battle.net:1119/wowf/versions` plaintext endpoints (verified identical table today). `https://…patch.battle.net:1119/...` fails with `TLS ... wrong version number` — that port is plaintext only.
- All five regions (`us`, `eu`, `cn`, `kr`, `tw`) listed `1.60.1.71542` today; the script always reads the `us` row.

## The watcher

```
python3 /home/ian/projects/notthott/scripts/watch_build.py
```

Defaults (no arguments needed):

| Item | Default |
|---|---|
| Source | `https://us.version.battle.net/v2/products/wowf/versions`, then `eu` (TLS), then the two legacy plaintext `patch.battle.net:1119` hosts |
| Pin | `_meta.build_version` from `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (opened read-only). If the default manifest is absent, falls back to the compiled-in constant `1.60.1.71542`. A manifest whose `_meta.product` is not `wowf` is refused. |
| State | `/home/ian/notthott-data/build-watch.json` |
| Timeout | 15 s per URL |
| Exit codes | `0` = fetched OK (changed or not); `2` = fetch/parse/config/state failure (one diagnostic line on stderr, state untouched) |

Flags: `--manifest PATH` (explicit pin; must exist and be a wowf export), `--state PATH` (temp/alternate watermark), `--timeout SECONDS`.

Behaviour contract:

- **Unchanged → prints nothing, exit 0.** On the very first run (no state file) it writes the state from the pinned build and prints nothing.
- **Changed → one line on stdout, exit 0:** `wowf live build changed: <old> → <new>`, e.g. `wowf live build changed: 1.60.1.71542 → 1.60.1.71600`. The arrow is UTF-8 `→` (bytes `e2 86 92`), written through `sys.stdout.buffer` so cron's `C`/`POSIX` locale cannot mangle it.
- **Alert once per new build:** the `build` field in the state file is the watermark. After alerting it is set to the new build, so the next run is silent until an even newer build appears. Deleting the state file resets the watermark to the pin (it would re-alert for whatever is live then).
- **Ordering on change:** alert line is printed first, then state saved atomically (tmpfile in the same dir + `os.replace`, fsync'd). A kill between the two re-alerts next tick rather than dropping the build — at-least-once.
- **Fetch/parse errors never move the watermark** and never print to stdout, so a CDN hiccup cannot cause a missed alert or a false "unchanged" 0.
- State fields: `product` (`wowf`), `build`, `build_id`, `build_config`, `product_config`, `region`, `source_url`, `observed_at`, `pinned_build`, `pinned_source` (`manifest:wowf-1.60.1.71542.sqlite` or `constant`).

## Test evidence

Run 2026-12-22 19:42 UTC against the live HTTPS source with the real default state file. Script sha256 at test time: `c4bd8ff46e5456dda742ce5ac145a34ea30f91b0736174f095254c4ec02ca223`.

```text
### T1 real live run #1 (no state; expect silent, exit 0, state created)
2026-12-22T19:42:42Z
exit=0 stdout_bytes=0
elapsed=0.20s
--- state:
{
  "build": "1.60.1.71542",
  "build_config": "8974db196b2e67b4609f41ce1a88f552",
  "build_id": 71542,
  "observed_at": "2026-12-22T19:42:42Z",
  "pinned_build": "1.60.1.71542",
  "pinned_source": "manifest:wowf-1.60.1.71542.sqlite",
  "product": "wowf",
  "product_config": "0d21f2f209a32c57f8c9b838cb35fd0a",
  "region": "us",
  "source_url": "https://us.version.battle.net/v2/products/wowf/versions"
}
state_sha=5078f4efb1aedbc73a250b80183c2ba8f8d4d365b16b8ea72478d36f888bcb45

### T2 real live run #2 (unchanged; expect silent, exit 0, state untouched)
exit=0 stdout_bytes=0
state_sha=5078f4efb1aedbc73a250b80183c2ba8f8d4d365b16b8ea72478d36f888bcb45
state_mtime=2026-12-22 14:42:42.458154546 -0500

### T3 synthetic change via temp state file (state says 1.60.1.71427)
exit=0 stdout_bytes=55
--- stdout:
wowf live build changed: 1.60.1.71427 → 1.60.1.71542
--- stderr: (empty)
--- state after alert: build = "1.60.1.71542" (rest as in T1)

### T4 synthetic re-run (same temp state; expect silent, exit 0)
exit=0 stdout_bytes=0

### T5 negative: explicit manifest missing
watch_build: manifest not found: /nonexistent/nope.sqlite
exit=2

### T6 negative: wrong-product manifest (classic era export)
watch_build: manifest classicera-1.15.9.71313.sqlite is product 'wow_classic_era', not 'wowf'
exit=2

### T7 negative: corrupt state file (left untouched)
watch_build: state file .../bad.json is not valid JSON: Expecting property name enclosed in double quotes: line 1 column 2 (char 1)
exit=2 state_after={not json

### T8 PTR vs live on the HTTPS v2 endpoint (limits evidence)
us/versions  -> us|8974db19...|71542|1.60.1.71542|0d21f2f2...
wow_classic_beta/versions -> us|9014e1ba...|71567|1.60.2.71567|108527c1...
wowf_beta status=404 body=No matched data for selector 'v2/products/wowf_beta/versions'

### T9 source failover (bad first URL -> next URL wins)
fallback ok: 1.60.1.71542 via https://us.version.battle.net/v2/products/wowf/versions
legacy-only ok: 1.60.1.71542
all-bad error: fetch failed: http://127.0.0.1:1119/wowf/versions: <urlopen error [Errno 111] Connection refused>
```

Also verified by direct import: `read_pinned_build("/nonexistent/x.sqlite", explicit=False)` → `('1.60.1.71542', 'constant')` (fallback constant when the default manifest is not on disk).

Reproduce the synthetic alert without touching the real watermark:

```sh
printf '{"product":"wowf","build":"1.60.1.71427"}\n' > "$TMPDIR/watch-test.json"
python3 scripts/watch_build.py --state "$TMPDIR/watch-test.json"   # prints: wowf live build changed: 1.60.1.71427 → 1.60.1.71542
python3 scripts/watch_build.py --state "$TMPDIR/watch-test.json"   # silent, exit 0
```

## Cron wiring

Not registered by this card. Suggested schedule: **every 6 hours at :05** (6 h is frequent enough for a client patch cycle and cheap — one TLS GET, ~0.2 s wall).

Shell / system crontab line:

```cron
5 */6 * * * /usr/bin/python3 /home/ian/projects/notthott/scripts/watch_build.py
```

If the orchestrator wraps it in a Hermes cron job, use the same command with schedule `0 */6 * * *` and prompt semantics: *run the command; if stdout has a line, deliver that line verbatim; if stdout is empty, stay silent; if it exits 2, include the stderr line*. The "silent when unchanged" contract means an unchanged run produces no notification. The alert is one line per build, so no rotation concern beyond the job's own output capture.

## Limits

- **Watches the live `wowf` product only.** It does not watch PTR. PTR is a different NGDP product on the same endpoint: `https://us.version.battle.net/v2/products/wow_classic_beta/versions` currently returns `1.60.2.71567` (`BuildConfig 9014e1ba…`) while `wowf` returns `1.60.1.71542`; `wowf_beta` / `wowf_ptr` do not exist (`404 No matched data for selector`, `/v2/summary` has 1,328 products, per `DEEP-SPIKE-CASCETTE-RS.md` §3). Manual PTR check: `curl -s https://us.version.battle.net/v2/products/wow_classic_beta/versions | sed -n 3p`. Note the trap: the PTR export `/home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite` still carries `_meta.product = wowf` (with `build_version = 1.60.2.71567`), so an export's `product` field does **not** tell you live vs PTR — the CDN product id does. The script intentionally refuses a non-`wowf` manifest and has no PTR mode.
- **A build alert is not a data-readiness signal.** DB2 definitions lag new builds — the earlier 1.60.2 PTR diff reported `SpellCastTimes no_definition` against wowdbdefs/wago DBDefs. On every alert, check whether wowdbdefs (or wago DBDefs) has definitions for the new `BuildId` before exporting; then re-export, re-run `diff_exports`/`diff_upgrade`, and refresh the pin manifest. The watcher does not fetch config/install manifests, table definitions, or the new build's CASC data, and it does not trigger anything — it only tells you the live build moved.
- **No content diff.** It reports the build string only; it cannot say what changed between builds.
- **Region coverage:** reads the `us` row only. All regions agreed today; if a regional rollout ever splits (`cn` via NetEase can lag), this watcher will not notice the other regions.
- **Fallback to plaintext HTTP is unauthenticated.** The primary path is TLS (`version.battle.net`); only if both TLS hosts fail does the script fall back to the legacy `patch.battle.net:1119` table, which is plaintext HTTP. Either way the payload is public patch metadata and `build_config` can be cross-checked against a manifest or wow.tools/wago if a line looks wrong.
- **Rollbacks alert too** (any `live != watermark` prints `old → new`, including downward moves); there is no special handling.
- **State is the watermark.** If `/home/ian/notthott-data/build-watch.json` is deleted, the next run compares against the pinned manifest again, so it will re-alert on the current build once. A corrupt state file is a hard exit 2 (no silent suppression, no overwrite) — fix or delete it deliberately.
- **Concurrent runs** are not locked: two simultaneous runs on the same state file could both alert once. With a 6-hour cron this cannot happen unless someone runs it by hand at the same moment; the save is atomic, so the file cannot be half-written.
