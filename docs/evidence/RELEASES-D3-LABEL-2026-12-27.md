# Releases Cookbook D3 Baseline Label & README 21 Kinds Fix (2026-12-27)

- **Scope:** Issue #253 §2 docs/label fixes on `/data-releases/cookbook` and `head/README.md`.
- **Base commit:** `89499ca1a4f5f1d560a27a35d4e58ea3f5aa80bccfd23cf95214eb0716efc2f0`
- **Branch:** `fix/releases-d3-label`

## Changes

1. **`head/internal/surfaces/releases/releases.templ:244`** & regenerated **`head/internal/surfaces/releases/releases_templ.go`** (`templ v0.3.1118`):
   - Changed label text `Recorded baseline reprohash (D2 ask-engine rebuild):` to `Recorded baseline reprohash (D3 baseline):`.
   - Kept `{ vm.Baseline }` (`f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10`), `<span class="text-base-content/60">`, and `<code class="break-all">` unchanged.
   - Preserved compatibility with the `Recorded baseline reprohash[^<]*</span>\s*<code[^>]*>([0-9a-f]{64})</code>` regex in `scripts/verify_d1_provenance_jsonb.sh:77`, `scripts/verify_d2_ask_pg.sh:188`, and `scripts/verify_d3_ask_views.sh:203`.
2. **`head/README.md:84`**:
   - Changed `Expected counts (canonical Go cookbook, 20 kinds incl. the D2 ask-support kinds):` to `21 kinds` to match the 21 distinct kind names listed on line 85 and `SELECT count(DISTINCT kind) FROM public.entities` (`21`) on `oracle_v2_b1_prod_02a730c3`.
   - Left dated historical notes below line 84 unchanged.
3. **`scripts/verify_releases_d3_label.sh`**:
   - Added verification script checking `/data-releases/cookbook` label, canonical hash parity against prod `:8123` and `head/README.md`, `/data-releases` HTTP 200, 3/3 existing regex compatibility, `head/README.md` 21-kind header/list parity with PostgreSQL, and `toolkit/tests/test_doc_lint.py`.

## Verification

- `cd head && go build ./... && go vet ./internal/surfaces/releases/... && go test -count=1 ./...`: exit 0 (all pre-existing tests pass unmodified).
- `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_releases_d3_label.sh` (pre-fix prod): exit 1 (`pass_count=7 fail_count=2` — fails on `D3 baseline` presence and `D2 ask-engine rebuild` absence).
- `PORT=18803 bash scripts/verify_releases_d3_label.sh`: exit 0 (`pass_count=14 fail_count=0`, port released).
- `PORT=18844 bash scripts/verify_releases_d3_label.sh`: exit 0 (`pass_count=14 fail_count=0`, port released).
- `toolkit/scripts/density_budget.py` against preview `:18803`: `breaches: []` (`ok: true`, all 13 rows).
- `impeccable detect` on preview `/data-releases/cookbook` (`1440x900`, `390x844`): 0 `tiny-text` findings on changed label; 4 pre-existing `undersized-ui-text` findings on `badge-xs` match prod `:8123` identically.
- `cd toolkit && PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v`: exit 0 (9 tests OK).
