# Releases Baseline Fix Evidence (2026-12-27)

- **Task:** `t_551d47ab` — Fix `/data-releases/cookbook` false baseline warning + stale `head/README.md` prod pin labels
- **Branch:** `fix/releases-baseline`
- **Base SHA:** `2d32b23d9bc584a03f5ce494847d7eac4710d7c7fe273ca4c11f6df05962e267`

## 1. Root Cause & Canonical Pin Source Precedence

`head/internal/surfaces/releases/releases.go` previously compared the live PostgreSQL reprohash against `const RecordedBaselineReproHash = "f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10"` (the superseded pre-Batch-1 D3 rebuild hash), causing `/data-releases/cookbook` to display a false warning (`differs — baseline needs a dated re-baseline ruling`) on healthy production data. Additionally, `releases.templ` rendered cookbook status badges with `badge badge-xs` (~10px, below the 12px house floor).

Inspection of `oracle2.Release`, `oracle2.ReleaseBuild`, and `oracle2.ReleaseLayer` (`head/internal/oracle2/surfaces_c.go`) confirmed that the release index JSON schema does not carry a database reprohash field. The authoritative canonical pin source is the serve-side `canon-reprohash` file consumed by `deploy.sh`.

**Resolved source precedence in `loadCanonicalReproHash()` (`head/internal/surfaces/releases/releases.go`):**
1. Path in `NOTTHOTT_CANON_REPROHASH_FILE` environment variable (trimmed, when non-empty — used by hermetic unit tests and preview verification).
2. Default path `/home/ian/notthott-serve/canon-reprohash`.
3. Content is read with `os.ReadFile`, trimmed via `strings.TrimSpace`, and validated as strictly 64 lowercase hex characters (`[0-9a-f]{64}`).
4. Missing, unreadable, or malformed files return `("", false)` — never falling back to `RecordedBaselineReproHash` (`f3d30488…`).

**Three explicit UI states on `/data-releases/cookbook`:**
- **Pin available + live matches pin:** `Canonical reprohash pin: <64-hex>` + `badge badge-sm badge-success text-xs` labeled `matches canonical reprohash pin`.
- **Pin available + live differs from pin:** `Canonical reprohash pin: <64-hex>` + `badge badge-sm badge-warning text-xs` labeled `differs from canonical reprohash pin`.
- **Pin unavailable (or live reprohash unavailable):** `Canonical pin unavailable for comparison` + neutral `badge badge-sm badge-ghost text-xs` (`canonical pin unavailable`) when live hash is present, or `Live reprohash: unavailable (no database attached)` when DB verification is unavailable.
- **Historical D3 reference:** `RecordedBaselineReproHash` (`f3d30488…`) moved inside a collapsed `<details>` drawer titled `Historical pre-Batch-1 D3 baseline (superseded reference)`.

## 2. Measured Production Facts (Read-Only)

- **Canonical pin (`/home/ian/notthott-serve/canon-reprohash`):** `b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332`
- **`/api/v1/manifest` (`http://127.0.0.1:8123/api/v1/manifest`):** `release.id = "v2026.12.11"`, `release.matches_served = true`, `export.statement_count = 870588`
- **Read-only SQL on `dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql` (`PGOPTIONS='-c default_transaction_read_only=on'`):**
  - `statements`: `870,588`
  - `entities`: `172,585`
  - `qualifiers`: `5,681`
  - `distinct_kinds` (`count(DISTINCT kind)` from `entities`): `28`

## 3. Before / After Rendered Strings (`/data-releases/cookbook`)

- **Before (live `:8123` pre-fix):**
  - `Recorded baseline reprohash (D3 baseline): f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10`
  - `Live reprohash: b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332`
  - `<span class="badge badge-xs badge-warning">differs — baseline needs a dated re-baseline ruling</span>`
- **After (preview `:19183` fixed):**
  - `Canonical reprohash pin: b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332`
  - `Live reprohash: b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332`
  - `<span class="badge badge-sm badge-success text-xs">matches canonical reprohash pin</span>`
  - Collapsed `<details>`: `Historical pre-Batch-1 D3 baseline (superseded reference)` → `f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10`

## 4. Tests & Sabotage Output

- `cd head && /home/ian/go/bin/templ generate -path ./internal/surfaces/releases` → exit 0 (`updates=1`)
- `cd head && go build ./... && go vet ./...` → exit 0
- `cd head && go test -v ./internal/surfaces/releases/...` → PASS (`0.030s`)
- `cd head && NOTTHOTT_CANON_REPROHASH_FILE=/nonexistent/should-not-matter go test -v ./internal/surfaces/releases/...` → PASS (`0.032s`, proves hermetic unit tests do not read host `/home/ian/notthott-serve/canon-reprohash`)
- `cd head && go test ./...` → all packages PASS
- **Sabotage check** (`releases_baseline_test.go` copied into clean `git archive` of base `2d32b23d...`):
  - `TestCookbookCanonicalPinMatch` → FAIL (pre-fix rendered `badge-xs`, `(D3 baseline)`, `differs — baseline needs a dated re-baseline ruling`, missing `Canonical reprohash pin:` and `matches canonical reprohash pin`)
  - `TestCookbookCanonicalPinMismatch` → FAIL
  - `TestCookbookCanonicalPinMissingOrMalformedIsNeutral` (`missing_file`, `malformed_hash`, `uppercase_hex_rejected`) → FAIL
  - `TestCookbookHistoricalD3HashIsNotTreatedAsCurrentPin` → FAIL
  - `SABOTAGE_EXIT_CODE=1`
- `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v` → Ran 9 tests, OK (exit 0)

## 5. Verification Script & Impeccable Detector

- `PORT=19181 bash scripts/verify_releases_baseline.sh` → exit 0, `SUMMARY pass_count=25 fail_count=0`:
  - Canonical pin match verified (`b777b9da2584… == b777b9da2584…`), positive match label present, 0 old D3 warning hits outside `<details>`.
  - Mismatch accuracy control on port `19182` with temp pin `1111…1111` rendered `differs from canonical reprohash pin` and hid `matches canonical reprohash pin`.
  - Negative copy audit outside `<details>`: 0 hits for `statement model`, `held layer`, `v_field_provenance`, `winning statement`.
  - DOM audit: 0 `badge-xs` hits.
  - Playwright computed font floor & overflow:
    - `1440x900`: `overflow_px=0`, `checked=13 min_px=12.00 below12=[]`
    - `390x844`: `overflow_px=0`, `checked=13 min_px=12.00 below12=[]`
  - Density `measure_html` vs `/home/ian/notthott-serve/deploy/toolkit/density-budget.json`: `reading=355 cap=800 dom=480 hidden=0 closed_details=6`.
- `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_releases_baseline.sh` → printed `PRE_FIX_SIGNATURE found_on=http://127.0.0.1:8123/data-releases/cookbook text="baseline needs a dated re-baseline ruling"` and exited 1 cleanly (`pass_count=1 fail_count=1`).
- `PORT=8123 bash scripts/verify_releases_baseline.sh` → refused port 8123 and exited 2 cleanly.
- `impeccable detect http://127.0.0.1:19183/data-releases/cookbook --json` at `1440x900` and `390x844` → 0 non-advisory findings (only 2 pre-existing advisories: `straggler` on disclaimer/rmeta and `em-dash-overuse` on recipe command flags).
