# Record-link hover tooltips: no provenance footer (2026-12-27)

Owner ruling in `DECISIONS-LOG.md`: “Still seeing provenance hovers too much, especially on the talent calculator. Provenance doesn't need to be advertised everywhere.” This candidate changes only the Go record-link hover renderer, not the separate talent hover or legacy Python renderer. The existing `.nt-prov` row now contains only a plain `Notthott` link to the same record URL. Static `/embed` page attribution, record-page provenance drawers, API provenance, and tooltip facts and interaction behavior are unchanged.

Base: `7b9d12c16cd0d808da7c30dd9bb7a47ed8044595f869830bba13983f9866744f`. Live browser verification used the existing read-only Forever preview DB (`wowf` 1.60.1.71619, enUS, `_forever_`, interface 16001); no client data was exported. All local commands below assume an ext4 `TMPDIR` such as `$HOME/.cache`.

| Command | Observed result |
| --- | --- |
| `MODE=prefixed EXTERNAL_BASE=http://127.0.0.1:8123 PORT=19360 PORT2=19361 bash scripts/verify_no_prov_hover_tooltips.sh` | Expected exit **1**; `PRE_FIX_SIGNATURE` for both `item:25` and `spell:21992`: `Data: Notthott · WoW: Forever 1.60.1.71619`. GET-only. |
| `PORT=19362 PORT2=19363 bash scripts/verify_no_prov_hover_tooltips.sh` | Exit **0**, `SUMMARY pass_count=38 fail_count=0`. Chromium at 1440×900 and 390×844: 11 cross-origin links across nine kinds per viewport, same-origin `/search?q=frostbolt` hover on both, 12 distinct backlink destinations all HTTP 200. No forbidden labels or build versions in tooltip text; no `$` in `spell:21992`; no tooltip console, page, or network errors. The test ignores only Chromium's implicit same-origin `/favicon.ico` console 404 on the standalone preview. |
| `PORT=19364 PORT2=19365 bash scripts/verify_embed_formulas.sh` | Exit **0**, `SUMMARY pass_count=27 fail_count=0`. Formula cleanup and the item-set backlink passed; `/embed` desktop and mobile Impeccable findings were empty. `/embed` reading density was 375 against the deployed universal cap of 800; JS-off mobile overflow check passed. |
| `PORT=19366 PORT2=19367 bash scripts/verify_embed_kinds.sh` | Exit **0**, `SUMMARY pass_count=52 fail_count=0`. Before the authorized one-line verifier correction, both clean base and candidate scored 48/4: the landed #421 behavior intentionally emits only its formula note for `spell:21992`, not a generic missing-fields note. The revised check accepts that exact note only for that spell; nine-kind link, Escape dismissal, font, and viewport checks remain unchanged. |
| In `head/`: `go build ./...`, `go vet ./...`, `go test -count=1 -v ./internal/surfaces/embed/...` | Exit **0** in the normal environment and with `NOTTHOTT_DSN=`; `TestTooltipsScriptContract` passed. `NOTTHOTT_DSN= go test -count=1 ./...` also exited **0**. |
| `python3 -m unittest discover -s toolkit/tests -p test_doc_lint.py` | Exit **0**, 9 tests passed. |

Local candidate only; not pushed, merged, or deployed. The deployed tooltip was used only as the pre-fix control.
