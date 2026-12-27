# Chain Grammar, Trainers 12px Floor & Cookbook Label — Issue #258 Batch

- **Date:** 2026-12-27
- **Task:** `t_14f6f850` (chunk verify child `t_f29104ad`, amy)
- **Base:** `85ecff0377fb4c5141331f4c4ec89b67d7ed5450e9fd1c5318e9295205af3081` (deployed prod at session start; `statements` `867,117` on `oracle_v3_t2a_cafa2ff3`, release index `release-index-2026-12-27-t2a.json`, v2026.12.8 latest)
- **Branch:** `fix/chain-grammar-stragglers`
- **Deliverables:** NEW `scripts/verify_chain_grammar.sh` (`100755`) + this record. **Zero source diffs** — see the base measurement below.

## Base measurement (why there are no source edits)

The card's three defect descriptions were captured from QA-UX-ROUND-57 (issue #258, deployed sha `935fe98…` on 2026-12-25). All three fixes already landed in main **before** base `85ecff03` (2026-12-27 00:11):

| Defect | Fix already in base | Commit |
|---|---|---|
| Dead chain grammar: `prereqs for <title>` fell through to `item.fact`; `chain for <title>` from Wave 2 | `wave2ChainForRe` (`chain for/of <X>` → chain answer); `wave4PrereqForOfRe` / `wave4WhatPrereqsForRe` → `quest.prereq` alias; chain `view.edges` always emitted in API JSON | `c8d2446` (#351; chain-for alias from `828c104` #322) |
| Trainers `text-[11px]` stragglers + line-length | `text-[11px]` → `text-xs`, `btn-xs` gets `text-xs`, prose blocks get `max-w-[65ch]`/`max-w-sm` | `b49918d` (#361) |
| Stale cookbook label `(D2 ask-engine rebuild)` | label corrected to `Recorded baseline reprohash (D3 baseline):` | `9b95976` (#348) |

Verified with `git merge-base --is-ancestor`: `9b95976`, `c8d2446`, `b49918d` are all ancestors of `85ecff03`. The pre-fix sabotage run below (`935fe98`) reproduces the issue's exact failures; base `85ecff03` passes all of them. Because the smallest change that satisfies the card is no source edit, no `parser.go`/`intents_views.go`, `layerindex/*.templ`, or `releases.templ` hunk was made (regen not needed).

**Frozen-eval interaction (why `queryQuestChain` still returns nil for the numeric forms):** `toolkit/validation/ask-eval-12-dungeon.csv` lines 14–15 pin `chain for quest 135` and `prereqs for quest 135` → `quest.fact` `answered` (fall-through unchanged). Routing title aliases in wave2/wave4 keeps those 323 frozen rows green; changing `queryQuestChain`/`parser.go` to consume those phrasings would break the frozen numeric controls.

## Changes

1. **`scripts/verify_chain_grammar.sh` (NEW, mode 100755)** — unified verify script:
   - Self-start `PORT` gate: any integer `1024..65535` except `8123` (always refused, incl. `PORT=8123` with `EXTERNAL_BASE`); `ss -tln` bound-port refusal; trap-kill of the preview PID; port-release probe before `SUMMARY`.
   - Read-only DSN (`PGOPTIONS='-c default_transaction_read_only=on'` + DSN `options=`), default `dbname=oracle_v3_t2a_cafa2ff3` (867,117 statements, matching the card); honors `NOTTHOTT_DSN`/`DSN`.
   - `EXTERNAL_BASE` read-only GET-only mode (no build/start/stop); self-start preview pins `NOTTHOTT_RELEASE_INDEX="$RELEASE_INDEX"` (default card's t2a index) so preview and checks read the same release data.
   - Inline Python only (`PYTHONDONTWRITEBYTECODE=1`, no `.py` files); Playwright via `uv run --with playwright --no-project`; Impeccable detector; `SUMMARY pass_count fail_count`; exit 0 iff 0.
   - Checks: 1) chain grammar + prereq 7/7 + frozen numeric controls + 5 deterministically sampled (`seed 258`) non-chain eval-row queries candidate-vs-prod `(intent,status)` parity; 2) 323-row frozen eval suite via `go test ... -run 'TestAskEvalCount323|TestAskEvalAll302Live'`; 3) trainers served HTML 0 `text-[11px]`, Playwright 1440×900 & 390×844 computed ≥ 12px inside `<main>` outside `details.prov-drawer`/SVG, Impeccable 0 non-advisory with line-length/tiny-text counts; 4) cookbook stale phrase absent, D3 label + hash parity vs `head/README.md`, current release + live reprohash parity vs release-index JSON notes, `/data-releases` 200 + all release rows.
2. **`docs/evidence/CHAIN-GRAMMAR-STRAGGLERS-2026-12-27.md`** — this record.

## Verification Evidence

### 1. Chain grammar (candidate preview at base, t2a DSN + t2a release index)

- `chain for The Forgotten Heirloom` → `intent=chain`, `status=answered`, `main="Quest chain for The Forgotten Heirloom (#64)"`, `view.edges` present (list, len 0 — quest #64 has no `quest_relation` edges; gaps `chain_no_successors`, `static_relation_layer_only`). Never `item.fact`/`not_found`.
- `prereqs for The Forgotten Heirloom` → house prereq intent **`quest.prereq`**, `status=partial`, `reason=prereq_not_recorded`, `main="No prerequisite winner recorded in held data for The Forgotten Heirloom (#64)"`. Why the house prereq intent: `#351` routes `prereqs for <title>` to `quest.prereq` (richer than chain); quest #64 has **0** `prereq` statements in the held data (read-only SQL ground truth `q64_prereqs=0`, confirmed by `scripts/verify_prereq_alias.sh`), so `partial`/`prereq_not_recorded` is the honest house answer — NOT the dead-pattern `item.fact` miss.
- Control `The Forgotten Heirloom quest chain` → `chain/answered`, quest #64, `edges` list present (pre-#351 this control failed on API `edges` omission).
- 7 prereq phrasings → **7/7** (5 Jitters' Growling Gut #5 → `quest.prereq answered` with Raven Hill #163; 2 Heirloom #64 → `quest.prereq partial`).
- Frozen numeric controls: `prereqs for quest 135` and `chain for quest 135` → `quest.fact answered` (unchanged).
- 5 sampled non-chain eval queries (`seed 258`: `Best plate chest for level 45.`, `What is the item level of item 17?`, `Compare item 17 and item 25.`, `rare mobs in Orgrimmar`, `What are the objectives of quest 247?`) → candidate vs prod `(intent,status)` deep-equal **5/5** (e.g. `(rank.items,answered)`, `(item.fact,partial)`, `(compare.items,partial)`, `(npc.rare,answered)`, `(quest.fact,partial)`).

### 2. Frozen eval CSV suite

- `ask-eval-*.csv` rows: **323**; no CSV edits (`toolkit/` 0 diff).
- `PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_DSN="dbname=oracle_v3_t2a_cafa2ff3 user=notthott host=/var/run/postgresql" go test -count=1 -v ./internal/askengine -run 'TestAskEvalCount323|TestAskEvalAll302Live'` → `ASK EVAL ALL 323 LIVE PG: total=323 pass=323 fail=0`, exit 0.
- `cd head && go build ./... && go vet ./internal/askengine/...` → exit 0. `go test -count=1 ./...` (with read-only live DSN) → exit 0. `gofmt -l` on changed Go files: none changed (0 `.go` files).

### 3. Trainers 12px floor

| Route | Viewport | Pre-fix 935fe98 non-advisory (from sabotage run) | Candidate 85ecff03 non-advisory |
|---|---|---:|---:|
| `/trainers/1430` | 1440×900 | 1 (`tiny-text` 1; line-length 0) | 0 |
| `/trainers/1430` | 390×844 | 1 (`tiny-text` 1) | 0 (1 advisory `straggler`, pre-existing) |
| `/trainers/11031` | 1440×900 | 5 (`tiny-text` 3, `line-length` 2) | 0 |
| `/trainers/11031` | 390×844 | 3 (`tiny-text` 3) | 0 (1 advisory `straggler`, pre-existing) |

- Served HTML: `text-[11px]` count **0** (total and inside `<main>`) on both routes.
- Playwright 1440×900 + 390×844: min computed font-size **12.00px** on all four scans (152 text elements on `/trainers/1430`, 467 on `/trainers/11031`; provenance drawer and SVG excluded; 0 page errors, 0 horizontal overflow).
- Line-length: **2 → 0** at `/trainers/11031` 1440×900; nothing remains.
- `scripts/verify_trainer_typography.sh` (existing, EXTERNAL_BASE read-only on `:8123`): `SUMMARY pass_count=32 fail_count=0`.

### 4. Cookbook label

- Rendered label: `Recorded baseline reprohash (D3 baseline):` — stale phrase `D2 ask-engine rebuild` count **0**.
- Baseline hash rendered `f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10` == `head/README.md` "D3 cookbook rebuild baseline reprohash" (2026-12-25 pre-Batch-1 cookbook baseline).
- Release-index reality (`release-index-2026-12-27-t2a.json`, latest `v2026.12.8`): current release rendered as `Pinned source layers — v2026.12.8`; live reprohash `cafa2ff3e7054142158db6d58bf1d60862759bf91cefb5618701eed7843c6da5` == the reprohash recorded verbatim in v2026.12.8 `notes` (`Batch-2b … statements 867,117 (+27); reprohash cafa2ff3…`). (The D3 baseline intentionally predates the Batch-1/2/3 releases — the page shows the live/differs state honestly.)
- `/data-releases` HTTP 200; **8/8** release rows (`v2026.12.1`…`v2026.12.8`) render.
- `scripts/verify_releases_d3_label.sh` (existing, EXTERNAL_BASE read-only): `SUMMARY pass_count=9 fail_count=0`.

## Script runs

- `PORT=19057 bash scripts/verify_chain_grammar.sh` → exit 0, `SUMMARY pass_count=42 fail_count=0`, `port 19057 released`.
- `PORT=19312 bash scripts/verify_chain_grammar.sh` → exit 0, `SUMMARY pass_count=42 fail_count=0`, `port 19312 released`.
- Port gate probes: `PORT=8123`, `PORT=80`, `PORT=70000` → exit 2 `refused_port_range`, `SUMMARY pass_count=0 fail_count=1`; bound-port probe (`PORT=19058` while a preview held it) → exit 2 `FAIL port_already_in_use port=19058`.
- **Pre-fix sabotage run:** preview of pre-fix commit **`935fe98`** (the QA-57 deployed sha from issue #258; built in a temporary detached worktree, served read-only on `127.0.0.1:19058` with the t2a DSN/release index) → `EXTERNAL_BASE=http://127.0.0.1:19058 bash scripts/verify_chain_grammar.sh` → **exit 1, `SUMMARY pass_count=16 fail_count=25`** — fails on `chain for The Forgotten Heirloom` (`item.fact`/`not_found`, `No match in build 1.60.1.71619`), `prereqs for The Forgotten Heirloom` (`item.fact`/`not_found`), all 7 prereq phrasings (`0/7`), chain `edges` omission, both trainers pages (`total_11px=6` / `8`; main `4` / `6`), Playwright min font `11.00px` (4/4 scans, `Build 1.60.1.71619`), Impeccable `1/1/5/3` non-advisory (incl. `line-length` 2 on `/trainers/11031` 1440), and the stale `D2 ask-engine rebuild` label. **Recorded `pre_fix_live_fail_count = 25`.**
- **Prod note (honest):** prod `:8123` no longer serves base `85ecff03` — during this run a concurrent land/deploy moved prod to `3ba9de5fc9f8aa2a61b47cbab1f82521362505a825438d037d7ad672b7e57295` (mega-import, `868,731` statements, `release-index-2026-12-27-mega.json`, `v2026.12.9`) at 00:46. At session start prod was `85ecff03` (verified via `/api/v1/manifest`), and `85ecff03` already contains all three fixes, so `EXTERNAL_BASE=http://127.0.0.1:8123` at base passes (0 fails) rather than failing as the card assumed; the pre-fix failure count above is therefore measured on the issue's pre-fix deployed sha `935fe98`. Cleanup done: prefix worktree removed, binaries deleted, ports `19057`/`19058`/`19312` free.

## Other gates

- Density CLI (`toolkit/scripts/density_budget.py --base http://127.0.0.1:19058 --json`, candidate preview): `breaches: []`, `ok: true`, 13/13 rows.
- `toolkit/tests/test_doc_lint.py`: 9 tests OK, exit 0.
- DB (read-only, t2a DSN): `statements = 867,117`.
- Changed paths: exactly `scripts/verify_chain_grammar.sh` + `docs/evidence/CHAIN-GRAMMAR-STRAGGLERS-2026-12-27.md`; 0 `.py` files, 0 pre-existing `*_test.go` edits, 0 `toolkit/` edits, `git diff --check` clean.
- `origin/main` at verify: `3ba9de5…` (moved past base during the run; changed files do not overlap `git diff --name-only 85ecff03 origin/main`; merge-tree clean). Base stays pinned to the card's `85ecff03`.
