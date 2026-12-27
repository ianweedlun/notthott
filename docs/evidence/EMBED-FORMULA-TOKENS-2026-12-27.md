# Embed spell formula tokens (#421) — 2026-12-27

Base: `fa59af9461c2e657bf7218ac98e87460dde15e51824befc323d0a01abf60e4a7`. Production loopback was probed with GET only. PostgreSQL reported `transaction_read_only=on`; the verifier selected winning fields from `v_field_provenance` and requested each sampled spell's JSON once per run for the comparison. The API reports WoW: Forever `1.60.1.71619`, `enUS`. The filter runs only in the embed's spell branch; API and spell record pages are unchanged.

## Before and after in Chromium

| Spell ID | Before: tokens detected in rendered tooltip | After: visible facts (game prose summarized) |
| --- | --- | --- |
| `21992` | `$s2`, `$s1`, `$x1`, `$27648s1`, `$d` | No fact lines: all description and aura sentences depended on tokens. The name, formula note and attribution remained. |
| `17` | `$s1`, `$14748s1`, `$d`, `$6788d`, `$w1` | Rank subtext and the intact sentence about preventing spellcasting interruption while shielded. |
| `324` | `$n`, `$26364s1`, `$d`, `$26364m1`, `$m1` | Rank subtext and two intact sentences about expending a lightning ball and how often one fires. |

Each showed exactly one `Client formula values on the spell page` note after the fix. No values were computed or inferred.

- Formula-bearing SQL sample: `21992`, `10`, `17`, `120`, `134`, `168`, `184`, `324`, `325`, `552`, `835`, `905`. All 12 rendered tooltips had zero formula-regex matches in `innerText` after the fix (12/12 failed this check before the fix).
- Zero-dollar SQL controls: `45`, `75`, `81`, `107`, `355`. For **each** ID, the nonempty API `fields.description` appeared verbatim in `innerText` before and after the fix; all present subtext, description and aura facts matched the API text exactly and in order. No formula note was added.
- Two browser-only controls also passed: a mixed payload retained `Costs 5 silver. Costs $5.` while discarding unresolved sentences, an incomplete trailing fragment and formula-only fields, and displayed the generic missing-data note and one separate formula note. A clean payload preserved `Costs 5 silver` and `Costs $5` unchanged with no formula note. These controls are not database records.

## Gate results

- Candidate: `PORT=19292 PORT2=19293 bash scripts/verify_embed_formulas.sh` exited **0**, `SUMMARY pass_count=27 fail_count=0`. All 17 real spell hovers on the separate origin succeeded with zero formula matches and zero browser console/page errors. Visible tooltip text computed to at least 12px and each checked tooltip fit the 390×844 viewport.
- Pre-fix: `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_embed_formulas.sh` exited **1**, `SUMMARY pass_count=11 fail_count=12`, and reported `PRE_FIX_SIGNATURE spell:21992 rendered $s2 in tooltip innerText`. The same five unchanged-text controls passed.
- `/embed` returned 200 with all nine demo kinds and no `notthott.example`; `item-set:1` hovered on the separate origin with working attribution to `/item-sets/1`. No horizontal page overflow at 390×844 with or without JavaScript. Full-page density: 375 reading words, 0 map-label words (800-word universal cap). Impeccable returned `[]` for prod and candidate at both 1440×900 and 390×844: zero new `(antipattern, selector)` pairs.
- Ports below 1024, `8123`, equal ports (including a leading-zero alias) and an occupied loopback port all exited 1 before startup. No preview listeners remained in the assigned range.
- `go build ./...`, `go vet ./...`, both `go test -count=1 ./internal/surfaces/embed/...` invocations (default and `NOTTHOTT_DSN=`), and hermetic `go test -count=1 ./...` exited 0 (51 passing Go packages, 4 without tests). `node --check`, `bash -n`, `test_doc_lint.py` (9 tests), and `git diff --check` exited 0. No templ regeneration was needed.
