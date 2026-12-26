# /zones browse filter option human labels (2026-12-26)

Card: `t_971b0cd7` (community feedback C10: raw IDs and machine filter codes are unintuitive).
Base: `048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391`.

## Scope and behavior

Only `<option>` display labels change in `buildControls` (`head/internal/surfaces/zones/zones.go`). Option `value` strings, `Param`/`Type`/group `Label` fields, selected-state matching (`ctrl.Value == opt.Value`), and URL query filter semantics are unchanged. No `.templ`/`_templ.go` edits.

- `head/internal/surfaces/zones/zones_filter_labels.go`:
  - `zoneStateOptionLabel`: `ok` → `Zone with map assigned`; `no_uimap` → `Zone without map assigned (no UiMap)`; `quest_sort` → `QuestSort category (not a map zone)`; unknown strings fall back to underscore-replaced, capitalized text.
  - `zoneContinentOptionLabel`: `0` → `Eastern Kingdoms` (client `Map.MapName_lang`, not `none`), `1` → `Kalimdor`. Other IDs look up `zoneMapNameByID` (all 81 client `Map` rows from pinned DB2 `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite`, opened read-only via `sqlite3 -readonly`, covering all 75 distinct served `continent_id` values — 7 of the 75 are AreaTable-style IDs absent from `Map` and fall back cleanly). Clean non-placeholder names render `<Name> (map <id>)`; names containing `<`/`>`, `test` (case-insensitive), `Scott Test`, or missing/empty names render `Map <id>` so `<unused>` and debug names never leak.

## Measured verification

- `gofmt -l` on `head/internal/surfaces/zones/`: clean (empty output).
- `cd head && go build ./... && go vet ./internal/surfaces/zones/...`: exit `0`.
- `go test -count=1 ./...` in `head/`: exit `0` (all pre-existing tests pass unmodified; zero pre-existing `*_test.go` edits).
- `go test -count=1 -v ./internal/surfaces/zones/ -run 'FilterLabel|OptionLabel'`: `TestZoneStateOptionLabel`, `TestZoneContinentOptionLabel`, `TestBuildControlsFilterLabels` all PASS (3 tests).
- Served DB `statements` count: `863,001` (read-only `SELECT` with `PGOPTIONS='-c default_transaction_read_only=on'` on `oracle_v2_b1_prod_02a730c3`).
- `bash scripts/verify_zones_filter_labels.sh` (preview on `127.0.0.1:18405`): `SUMMARY pass_count=13 fail_count=0`, exit `0`; option value sets match SQL distinct sets exactly (3 state values, 75 continent IDs), `value="0"` label `Eastern Kingdoms`, `value="1"` label `Kalimdor`, `value="33"` label `Shadowfang Keep (map 33)`; `/zones?continent=1` marks `value="1"` selected with `495` results matching SQL count; port `18405` verified free after exit.
- Pre-fix live probe `PYTHONDONTWRITEBYTECODE=1 EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_zones_filter_labels.sh` (HTTP GET-only, no server start/kill): exit `1`, `SUMMARY pass_count=8 fail_count=5` — the 5 label assertions fail on old labels while every option-value, selected-state, and result-count parity assertion passes. `check-sha.sh 048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391` prints `verdict MATCH`.
- `cd toolkit && PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v`: exit `0` (9 tests OK; `doc-lint-manifest.json` 0 diff).
- Density CLI (`python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:18405 --budget /tmp/wt-zones-filter-labels/toolkit/density-budget.json --json`, run from `/tmp` outside worktree): exit `0`, `breaches: []`, all 13 budget rows `status == "ok"`.
- Impeccable (`TMPDIR=/tmp/imp-tmp`, `/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable detect` on preview `/zones`): 1440×900 `total=0 non_advisory=0 advisory=0`; 390×844 `total=1 non_advisory=0 advisory=1` (`straggler`, `severity=advisory`, `advisory=true`). Pre-existing triage: live pre-change `http://127.0.0.1:8123/zones` at 390×844 reports the exact same single `straggler` advisory (1 advisory, 0 non-advisory).
- `git diff --check 048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391..HEAD`: exit `0`; changed paths strictly within allowlist; zero pre-existing `*_test.go` diffs, zero `.py` files, zero `toolkit/` diffs. Ports `18405`–`18406` confirmed free after all previews; temp binaries removed.
