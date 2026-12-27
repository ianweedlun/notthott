# Ask quest-chain prefix parity — 2026-12-27

- Base: `24623345f48d60b8d5adcbd87617a51332f05c5a4a6bc1720a8583dbd7970981` (fetched `origin/main`). Branch: `fix/ask-quest-chain-prefix`.
- Scope: deterministic Wave 2 Ask routing only. `normalizeQuestChainQuery` strips a leading case-insensitive `quest` plus whitespace only when the rest matches the existing `chain for/of` grammar. The existing matcher, exact frozen numeric guard, and `what comes after …` translation run on the same input as for the bare form. The parser and Oracle2 store are unchanged.

## Baseline and regressions

GET-only probes of the served API on `:8123`:

| Query | Status / intent | Main where applicable |
| --- | --- | --- |
| `chain for The Forgotten Heirloom` | `answered / chain` | `Quest chain for The Forgotten Heirloom (#64)` |
| `chain of The Forgotten Heirloom` | `answered / chain` | identical to bare `chain for` |
| `chain for The Fargodeep Mine` | `answered / chain` | `Quest chain for The Fargodeep Mine (#62)` |
| `chain for A Threat Within` | `answered / chain` | `Quest chain for A Threat Within (#783)` |
| `quest chain for The Forgotten Heirloom` | `not_found / quest.fact` | |
| `quest chain for The Fargodeep Mine` | `not_found / quest.fact` | |
| `quest chain of The Forgotten Heirloom` | `answered / quest.fact` | |
| `chain for quest 135` | `answered / quest.fact` | |
| `prereqs for The Forgotten Heirloom` | `partial / quest.prereq` | |

`csv.DictReader` scanned all 355 base rows by `query` and found zero `quest chain for` or `quest chain of` collisions. Added three rows in `ask-eval-15-quest-chain.csv` with the `ask-eval-06.csv` header and exact bare-chain focus, node/edge counts and gap codes. Bare `chain of` already works, so the third row is the `of` form; A Threat Within is also covered by hermetic routing and live HTTP checks. New fixture has zero CR bytes; all existing fixtures are byte-identical.

Before production changes, `TestAskEvalAll302Live` returned `total=358 pass=355 fail=3`: the three new aliases routed to `quest.fact`. `TestQuestChainPrefixRouting` failed all five alias cases before the fix (only the bare query sent the expected Wave 2 translation); after the fix, all five and the frozen numeric fallback and pure normalization tests passed.

## Gate changes

Aggregate count only: `head/internal/askengine/eval_test.go:181–182`, `scripts/verify_ask_expand2.sh:168,179` (labels at 169,180), `scripts/verify_ux_copy.sh:478,480`. No per-file count, checksum or pass threshold changed. `git grep -n 'total=355 pass=355'` found this evidence record and five historical evidence lines: `RACE-PET-IMPORT-2026-12-27.md:149` and `UX-COPY-CLEANUP-2026-12-27.md:45,291,299,347`; no executable matches.

## Verification

- `go build ./...` and `go vet ./...` (with the specified `TMPDIR`), isolated `NOTTHOTT_DSN= go test -count=1 ./internal/askengine/...`, and full offline `NOTTHOTT_DSN= go test -count=1 ./...`: all exit 0.
- `uv run --with pytest --no-project pytest -q toolkit/tests/test_doc_lint.py`: `9 passed`. `bash -n` passed on all three verifiers. `git diff --check` passed.
- Read-only PostgreSQL: `PGOPTIONS='-c default_transaction_read_only=on'` and `NOTTHOTT_DSN` for live eval, with the read-only startup option in the DSN. `SHOW default_transaction_read_only` returned `on`.
- `PORT=19271 bash scripts/verify_ask_quest_chain.sh`: exit 0, `SUMMARY pass_count=9 fail_count=0`. Exact live line: `eval_all_test.go:61: ASK EVAL ALL 358 LIVE PG: total=358 pass=358 fail=0` (0 skips). All named aliases match the bare JSON `main` exactly; Heirloom's `main` also renders in HTML. Both neighbouring controls were unchanged.
- Port preflight rejected both `8123` and `1023`, and refused a second invocation on the occupied preview port `19271`.
- The unmodified phase-2 verifier on the exact base passed 355/355 with zero skips, but exited 1 (`SUMMARY pass=17 fail=1 py_rc=1 port_released=1`): C5 expected wording retired by #407. The authorized C5 change requires the exact replacement markers `never invented for missing records`, `not substituted`, and `compare within their own` in both JSON body and HTML, with the original status, reason, null-view, forbidden-phrase, and tie checks intact. C8 unpacks the fourth field but makes the same assertions as before.
- `env -u SKIP_LIVE_EVAL PORT=19277 bash scripts/verify_ask_expand2.sh`: exit 0, `SUMMARY pass=18 fail=0 py_rc=0 port_released=1`. C2 printed `PASS C2_live_eval: 358/358 live PG rows green, 0 skips (323 frozen + 21 phase-1 + 11 phase-2 + 3 quest chain)`; its own `eval_live.log` contained `eval_all_test.go:61: ASK EVAL ALL 358 LIVE PG: total=358 pass=358 fail=0`. C5 and C8 both passed. The verifier confirmed `transaction_read_only = on` and the statements count was unchanged.
- `env -u SKIP_LIVE_EVAL -u SKIP_BROWSER PORT=19272 REF_BASE=http://127.0.0.1:19274 bash scripts/verify_ux_copy.sh`: exit 0, `SUMMARY pass_count=68 fail_count=0 base=http://127.0.0.1:19272`, with Chromium and 358/358 live eval enabled. The script's default reference (`:8123`) is already post-#407 and correctly lacks the negative-control signature. Both required pre-fix signatures passed via the real historical preview; both preview processes were stopped.

The historical reference was built and started using the following commands, with `DSN` and `PGOPTIONS` set to the same read-only settings as the candidate verifiers:

```bash
ref=88b445962e6f689e3082cb4c3b18043d623475c80c00c8367b7249bbbac666df
ref_tree="$HERMES_KANBAN_WORKSPACE/ref-407-final"
ref_tmp=$(mktemp -d "$TMPDIR/ref-407-final.XXXXXX")
git worktree add --detach "$ref_tree" "$ref"
(cd "$ref_tree/head" && go build -o "$ref_tmp/notthott" ./cmd/notthott)
NOTTHOTT_CODE_SHA="$ref" NOTTHOTT_CODE_SOURCE=preview \
  NOTTHOTT_DIFF_PATH=/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite \
  NOTTHOTT_DIFF_POLICY=live_vs_era \
  NOTTHOTT_RELEASE_INDEX=/home/ian/notthott-data/release-index-2026-12-27-f1.json \
  "$ref_tmp/notthott" serve --dsn "$DSN" --addr 127.0.0.1:19274 \
  --icons-dir /home/ian/notthott-icons
```

Nothing pushed, merged, or deployed. The production service was not restarted or modified.
