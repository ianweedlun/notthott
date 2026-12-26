# SEARCH-KIND-LABELS — Human labels for `/search` kind facets

**Date:** 2026-12-26
**Base:** `048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391`
**Branch:** `feat/search-kind-labels` (local commit only; no push, PR, merge, deploy, or service restart)
**Scope:** `head/internal/surfaces/search/` display strings only (`search.templ`, regenerated `search_templ.go`, new `search_kind_labels.go` and `search_kind_labels_test.go`), plus `scripts/verify_search_kind_labels.sh` and this evidence record. `search.go`, `density-budget.json`, `references/doc-lint-manifest.json`, `toolkit/`, and all pre-existing `*_test.go` files have 0 diff.

## What changed

- `searchKindLabel(k)` maps the 17 known statement storage kinds to distinct human labels (`item` → `Items`, `item_detail` → `Item detail rows`, `npc_rare` → `Rare NPC records`, `object_spawn` → `Object spawn rows`, `taxi_path` → `Taxi flight paths`, etc.) and falls back to title-cased words over `strings.ReplaceAll(k, "_", " ")` for other kinds.
- `searchLiveKindsSummary(kinds)` joins `searchKindLabel(k)` with `", "`.
- `search.templ` uses `searchLiveKindsSummary(vm.LiveKinds)` in the intro `<span>` and `searchKindLabel(k)` as the `<option>` label text. `<option value={ k } selected?={ vm.KindFilter == k }>` and `"All live kinds"` are unchanged; `strings` import removed (no remaining `strings.` call in template). Result-row `h.Kind` badges were left untouched to keep `search.templ` strictly within the two label expressions.

## Measured gates

- Read-only DB check (`PGOPTIONS='-c default_transaction_read_only=on'`, `oracle_v2_b1_prod_02a730c3`): `statements` = **863,001**.
- `gofmt -l` clean; `cd head && go build ./...` exit 0; `go vet ./internal/surfaces/search/...` exit 0.
- `go test -count=1 ./...` (in `head/`) **exit 0** — all pre-existing `search_test.go` tests pass unmodified.
- New tests `go test -count=1 -v ./internal/surfaces/search/ -run 'KindLabel|SearchKind|LiveKinds'`: **4 PASS, 0 FAIL** (`TestSearchKindLabelKnownDistinct` iterates every entry in `searchKindLabels` and asserts pairwise label uniqueness; `TestSearchKindLabelFallback`; `TestSearchLiveKindsSummary`; `TestSearchKindLabelPageRender`).
- Template regeneration: `go tool templ generate -f internal/surfaces/search/search.templ` from `head/` updates only `search_templ.go`. (In templ v0.3.1118 `-path` expects a directory, so `-f` was used to generate the single file; re-running both `-f` and the card's `-path internal/surfaces/search/search.templ` afterwards produces 0 further diff and clean `git status` for committed files.)
- `bash scripts/verify_search_kind_labels.sh` on `PORT=18407` against `oracle_v2_b1_prod_02a730c3` (read-only): exit **0**, `SUMMARY pass_count=23 fail_count=0`, `port=18407` free after. Checks option `value` parity with live `:8123` on `/search?q=linen` and bare `/search` (22 options each, 21 non-empty values, 100% identical), 21 unique option labels with 0 underscores, exact `Items`/`Item detail rows` labels, intro `<p>` without raw `item_detail`/`taxi_path`/`object_spawn`, result links + result text parity on `/search?q=Frostbolt&kind=item_detail`, `/search?q=linen&kind=npc`, and `/search?q=Frostbolt&kind=spell` (50 ordered links identical), and `<option value="npc" selected>` with label `NPCs`.
- Pre-fix check `PYTHONDONTWRITEBYTECODE=1 EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_search_kind_labels.sh` (GET-only): exit **1**, `SUMMARY pass_count=10 fail_count=13` (raw option labels and intro kinds on prod fail the human-label assertions while option values and result links still match).
- Prod `check-sha.sh 048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391`: `verdict MATCH`.
- Density CLI (`toolkit/scripts/density_budget.py --base http://127.0.0.1:18407 --budget <worktree>/toolkit/density-budget.json --json`): exit 0, `breaches: []`, 13/13 rows `status: "ok"`. Method M reading words on `/search`: 156 before (live) → 188 after; on `/search?q=linen`: 444 → 476 — both well under 800.
- Impeccable (`TMPDIR=/tmp/imp-tmp`, `impeccable detect` on preview `/search?q=linen`):
  - `390x844`: 0 total findings, 0 non-advisory findings.
  - `1440x900`: 1 non-advisory finding — pre-existing `line-length` warning (`severity: warning`, not marked advisory) on `p.text-sm.text-base-content/75`. Live pre-change `http://127.0.0.1:8123/search?q=linen` produces the identical rule/class/selector finding (`~144 chars on 2 of 3 rendered lines`; candidate `~142 chars on 3 of 3 rendered lines`). CSS classes and markup structure were intentionally left unchanged per the card's strict allowlist; label copy was slightly narrower, so this introduces no new finding class or instance.
- `cd toolkit && PYTHONDONTWRITEBYTECODE=1 python3 -B -m unittest discover -s tests -p 'test_doc_lint.py' -v`: 9 tests, OK (exit 0). `git diff --check` clean. Ports `18407`–`18408` free and no preview binaries left behind.
