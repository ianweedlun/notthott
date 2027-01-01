# AGENTS.md — Notthott agent rules

This file and [CONTRIBUTING.md](CONTRIBUTING.md) are the **only** general documentation for Notthott. Read both at the start of a session; they are deliberately short.

Old root docs (`PLAN.md`, `FEATURES.md`, `ORACLE.md`, `DECISIONS-LOG.md`, `GOAL.md`, `PAGES.md`, `DESIGN*.md`, `README.md`, `CLIENT-*.md`, `UX-BEAT-PLAN.md`, `SKILLS-LOOP.md`) and `docs/` were intentionally deleted by owner ruling. **Never recreate them** or add dated prose logs, brief files, roadmap files, or QA evidence markdown to git. Details belong in code, tests, and PR descriptions.

## Project facts (current)

- Notthott is a WoW Forever (`wowf`) reference site, JSON API (`/api/v1`), and deterministic Ask service backed by a PostgreSQL Wikidata/Wikibase statement model (see `CONTRIBUTING.md` `## PostgreSQL statement model (Wikidata and Wikibase)`) and a Go HTTP head (`head/`).
- Repo: `github.com/ianweedlun/notthott`. **Git object format is SHA-256** — full commit SHAs are **64 hex characters** (never `{40}` regexes on commit SHAs).
- Stack: Go `1.27.1` module `github.com/ianweedlun/notthott/head`, templ `v0.3.1118`, chi, pgx/v5, PostgreSQL 18. The retired Python `toolkit/` package and its unit tests were removed.
- Served client build: `1.60.1.71619` (build key `2544a6cbf19971cf97258bcc87b3285c`, enUS).
- Production PostgreSQL DB: `oracle_v3_gqfill_f882c777` (canonical `reprohash` pin lives in `/home/ian/notthott-serve/canon-reprohash` — read it from there, never hardcode an old hash). Production topology: user units `notthott-nginx.service` (`:8123`, Nginx+zstd+sendfile icons, FastCGI `fastcgi_pass`) → `notthott-go.service` (slim binary on Unix socket `/home/ian/notthott-nginx/run/notthott-go.sock`, `--addr unix:` drop-in, zero TCP listeners; legacy `notthott-serve.service` and icon server `:8125` are retired — never restart them).
- Oracle rules version lives **in code** at `RulesVersion` in `head/internal/pipeline/oracle/oracle.go` (currently `1.7.0`). There is no prose spec file to sync with version bumps.
- Repo license is **AGPL-3.0** (`LICENSE`). Third-party data licenses and pins are recorded in `THIRD_PARTY-NOTICES.md` and the `/developers` page — keep them intact.

## Owner-only decisions (never decide autonomously)

- `RulesVersion` bumps, risk acceptances, scope changes beyond an approved spec, legal/ToS decisions, overriding amy's verdict, and second-refusal amy disputes.
- Recording rulings: add or edit **one concise bullet** under `## Owner rulings` at the bottom of this file (edit or supersede stale lines in place). Never create a separate decisions log file.

## Non-negotiable data and safety boundaries

- Production PostgreSQL (`oracle_v3_gqfill_f882c777`): agents run **`SELECT` only** — never write prod data. For live-PG tests/queries use read-only DSN `NOTTHOTT_DSN="$(cat /home/ian/notthott-serve/agent-ro-dsn)"` (never prod writer DSN).
- Never bulk-export competitor sites/databases. Never commit Blizzard data files, icon/model art, or asset packs to git — art lives in sidecar directories outside the repo (`/home/ian/notthott-icons`, `/home/ian/notthott-maps`, model sidecar dirs) served by the Go binary.
- Never copy competitor descriptions or brand strings into served HTML/API payloads (no `wowhead` string in served output). Competitor references (ForeverDB, Wowhead via permitted tools) are for layout inspiration and offline cross-checking only.
- Keep AGPL license and third-party attribution (`THIRD_PARTY-NOTICES.md`, ForeverDB/Questie/etc. credits and layer attributions) present on the `/developers` page and in provenance drawers — never strip attribution to clean up UI.

## Roles and separation of powers (Kanban board `notthott`)

- **orchestrator**: routes the board, pushes branches, opens/squash-merges PRs, deploys production, verifies deploy SHA. Never implementation assignee; never edits worker branches for them.
- **bender**: implements code in a dedicated worktree on a local branch, commits explicit paths, runs tests. **Never pushes, merges, deploys, restarts prod, or writes PostgreSQL.**
- **amy**: independent verifier on the exact candidate `candidate_sha` in a detached worktree. Never edits candidate code; runs gates and reports `BLESS` or `REFUSE` (`verdict` and 64-hex `candidate_sha` in completion metadata). **Amy's verdict is binding.** Never land a refused candidate; after **two amy refusals on the same card**, stop and escalate the exact dispute to the owner — never a third silent loop.
- **dwight**: read-only live QA and design reviewer on deployed production. Checks `check-sha.sh` `verdict MATCH` at open and close (tolerates newer disjoint deploys by verifying reviewed PR is an ancestor and target files unchanged). Reports `verdict: "PASS"` or `"FIX-REQUIRED"` with narrow `passed_surfaces`, `failed_surfaces`, and `blocking_issues`.
  - **Owner away rule (verbatim, 2026-12-30):** *"When you'd otherwise be ready to have me review something, have Dwight review it."* Dwight's `FIX-REQUIRED` triggers a narrow bender fix on only the failed surfaces → pre-gated amy BLESS → land/deploy → narrow Dwight re-review.
- **fry**: briefs/spec shaping only; never touches git history.
- Worker caps and hygiene: global Kanban cap **8 running tasks**, at most **4 concurrent benders** on strictly disjoint package directories. Fill free slots with `hermes kanban --board notthott dispatch` (**never `--max`** — that is a total active cap, not batch size). Give each worker its own unique server port; workers kill only their own PID (never `pkill`/`killall`).

## Git, PR, landing, and deployment

- **`main` is PR-gated** by GitHub ruleset `main-gate` (owner-managed): **pull request + green required status checks `test` and `head` + squash merge ONLY** (both enforced by `main-gate`; never merge with a failing check). Never push directly to `main`, never force-push, never rewrite published history.
- `gh` CLI works with `GH_CONFIG_DIR=/home/ian/.config/gh` (account `damnithermes`, write — not admin). PR titles use `and` rather than `&`. Verify merges via `gh pr view <n> --json state,mergedAt,statusCheckRollup`.
- Commit explicit paths in worktrees (`git worktree add --detach /home/ian/notthott-wt/<name> <sha>` or `git worktree add -b <branch> ... origin/main`) — never `git add -A` in the shared checkout (`/home/ian/projects/notthott`, whose local `main` tracks `origin/main`).
- Never commit `sketches/` or local scratch directories (`.local/`, `qa-logs/`, `qa-tree/`, `repo/`, `wt-sweep/`).
- Push verified work promptly as a branch (`land/<topic>`) and PR; land in batches rather than letting local `main` diverge for hours. Because squash merges mint new SHAs, verify **package git subtree hashes** on merged `origin/main` equal the blessed candidate's for every touched package (`git rev-parse origin/main:<pkg>` == `<blessed_sha>:<pkg>`).
- After merge `git fetch origin` and **check `git log origin/main..main` before resetting local `main`** — never `reset --hard` away commits that landed mid-flight.
- **A merge is not landed until deployed and verified:**
  1. Cut over per the Production deployment steps in `CONTRIBUTING.md` (build `go-bin/notthott-go.next` from target `origin/main` SHA in deploy worktree, verify DB `reprohash` twice matches pin before swapping, back up then update only `NOTTHOTT_CODE_SHA` in `deploy.env`, install binary and `deploy.commit`, `systemctl --user restart notthott-go.service`; restore backed-up binary/commit/env/pin and restart on failure).
  2. `bash /home/ian/notthott-serve/check-sha.sh` prints `verdict MATCH` (and `/api/v1/manifest` `code.sha` equals deployed SHA).
  3. `TMPDIR=/home/ian/notthott-backups/go-tmp python3 scripts/qa_truth_probe.py --base https://notthott.bot --expect-sha <full64_deployed_sha>` prints `passed=9 failed=0`.

## Verification discipline (code gates, not prose)

- Pre-push in `head/`: `go tool templ generate` (commit generated `_templ.go`, never hand-edit) → `go tool templ generate && git diff --exit-code` clean; `go build ./... && go vet ./...`; hermetic `TMPDIR=/home/ian/notthott-backups/go-tmp GOTMPDIR=/home/ian/notthott-backups/go-tmp env -u NOTTHOTT_DSN go test ./... -count=1` → **all packages `ok`** (package count grows — never hardcode it).
- Every bug fix ships a **Go regression gate test** failing on pre-fix code (`gatekit` or package harness for live checks). CI rejects new `scripts/verify_*.sh` files — never add shell verify gates or delete/weaken existing tests to pass.
- Live Ask & truth gates (`NOTTHOTT_DSN` set): `cd head && NOTTHOTT_DSN=<dsn> go test ./internal/askengine -run '^TestAskEvalAll302Live$' -count=1 -v` (**100%** pass — current 442 rows) and `python3 scripts/qa_truth_probe.py --base <base-url>` (**9/9**). Ask is **deterministic** (no LLM in answers; extend eval rows, never loosen). `askengine/` Go logic stays 0-byte on presentation cards.
- Wave/UI guards unless explicitly authorized: `browse_curation_gate_test.go` **0-byte** (pins `<p class="rmeta">` `of N results` == uncapped count and `?all=1` parity); `head/static/app.css` **0-byte** (prebuilt — use unique prefixed component `<style>` blocks); `apiv1/` and `/api/v1` JSON schemas unchanged (check JSON deep-equality when touching HTML); `<option value>` arrays and input `name`s verbatim.
- Tests: aim for `amended_legacy_tests: []`. If locked spec and pinned legacy assertion truly conflict, surface it; equal-or-stricter amendments touch only the pinned literal (never loosen to set/substring) and are listed for amy audit.

## House UI and presentation rules

- Record links render **`[Name]`** in brackets with real `href`s (numeric `#id` sits outside `<a>`). Test links with HTTP **GET** (`HEAD` returns 405).
- Provenance, source labels, build pins, SQL, hashes, and raw caveats stay **verbatim inside closed `<details>` drawers** — never deleted from HTML or API/DB payloads, and never shown outside drawers (`annot:`, `world:`, raw SQL, `client mask`, snake_case table headers). Use human labels (`Artifact`/`Heirloom` with values `6`/`7`, `Allowed classes`).
- Never render page caps (`50`, `40`) as exact totals. On browse pages preserve `<p class="rmeta">` `... of N results` strings and honest states.
- Tooltip hooks: load `/embed/tooltips.js` where used; `data-notthott` only on supported kinds (`item`, `spell`, `quest`, `npc` — preserve test-pinned hooks unchanged).
- **Icons:** emit `<img src="/icons/<fdid>.png">` only if that PNG exists in the icon sidecar dir (`IconsHandler` `os.Stat`s per request — no restart needed to add PNGs); render a plain non-`data-icon-state` slot span or nothing otherwise (`records` browse tests forbid `data-icon-state="placeholder"`).
- **Layout gates (UI changes):** Playwright at **1440, 390, 360px** with `<details>` closed and open: `scrollWidth <= innerWidth`, tables `scrollWidth <= parent.clientWidth+2`, cells `rect.right <= innerWidth+1`, **12px font floor** (also inside open drawers), **0 mid-word splits** via Range first/last char `top` (`break-word` + `word-break:normal` outside `<details>`; `overflow-wrap:anywhere` and `pre{white-space:pre-wrap}` inside `<details>` on `minmax(0,1fr)` tracks), 0 duplicate IDs, 0 `href="#"`, 0 `pageerror`s, Impeccable clean (no `nested-cards`/`cramped-padding`).
- **htmx:** when partials return the target wrapper `<div id="id">` into `hx-target="#id"`, set `hx-swap="outerHTML"` so targets replace instead of nesting (browse forms use `hx-target="#browse-results" hx-swap="outerHTML"`).

## Host environment gotchas (verified on this machine)

- `/tmp` is a small quota tmpfs — **never use `/tmp`** for Go builds, Playwright user-data dirs, or screenshots. Use ext4 `TMPDIR=/home/ian/notthott-backups/go-tmp` (and `GOTMPDIR` same) and store evidence/screenshots outside repo under `/home/ian/notthott-backups/` or `/home/ian/notthott-design-lock/impl-shots/`.
- Run Impeccable with a **non-hidden** ext4 temp dir (snap Chromium fails `SingletonLock` on hidden dirs like `.cache/...`): e.g. `TMPDIR=/home/ian/notthott-backups/go-tmp/imp-<name>` (create distinct dirs for parallel runs) and clean temp browser profiles after.
- Playwright: `PYTHONPATH=/home/ian/.local/lib/python3.14/site-packages`, `/snap/bin/chromium`, `args=['--no-sandbox','--disable-gpu']`. Public `https://notthott.bot` returns 403 to default `urllib` UA — send `User-Agent: Mozilla/5.0`. For local prod review use `http://127.0.0.1:8123` (same deployed binary, no Cloudflare beacon DNS noise).
- Foreground `terminal` rejects literal `&` in command strings (even inside JS `&&`): write Python script files to execute instead of inline `&&` shell chains.

## Documentation and card token discipline (anti-creep)

- Only `AGENTS.md` and `CONTRIBUTING.md` are general docs (plus legal/license notices and package-local README/pin files). **Never add `.md` docs back under `docs/` or root** (the only allowed root additions would be legal files explicitly requested by the owner).
- Only **7 `.md` files** exist in git: this file, `CONTRIBUTING.md`, three legal notices (`THIRD_PARTY-NOTICES.md`, `ART-AND-TAKEDOWN-POLICY.md`, `NAME-CLEARANCE.md`), and the two `.github/ISSUE_TEMPLATE/*.md` files (plus `LICENSE`, non-md). Never add any other `.md` files — doc-lint, its manifest/test, package READMEs and validation logs were removed ("Go lower").
- Put QA evidence, measurements, screenshots, and verification reports in **PR descriptions, Kanban metadata/comments, and ext4 paths outside the repo** — never commit dated report `.md` files. History of a verdict lives in PR/run records (immutable there, never rewritten).
- **Bug → lesson rule (replaces old prose-appending mandate):** close every bug with fix + Go gate test + class-check grep. Do **not** append prose lessons to `AGENTS.md` or skill files per bug. Edit an existing line in `AGENTS.md` only when a standing rule itself changes; keep `AGENTS.md` and `CONTRIBUTING.md` under ~20 KB each.
- **Cards stay small:** state goal, exact file allowlist + 0-byte guards, acceptance checks, and assigned port; point to `AGENTS.md`, `CONTRIBUTING.md`, and spec sections on disk by path rather than pasting boilerplate. Aim **<4,000 characters** per card body. Parallel waves stay inside the 8-worker / 4-bender caps.

## Owner rulings (standing — one line each, supersede in place)

- **2026-12-22:** Separation of powers — bender commits never pushes; amy verifies bindingly; orchestrator alone pushes/lands/deploys; amy REFUSE blocks landing (2 refusals escalate to owner).
- **2026-12-22:** `main` ruleset `main-gate` active — PR + `test` green + squash merge only; never force-push; never push anything other than `ianweedlun/notthott`.
- **2026-12-22:** Work lands, it doesn't go stale — push/land verified commits promptly rather than stacking local `main` for hours; a merge isn't landed until deployed with `check-sha.sh` `verdict MATCH`.
- **2026-12-23:** New data sources prefer git-pinnable, actively maintained, license-clean upstreams; each enters as its own labeled layer cross-checking existing layers (never silently replacing one) with license recorded in `THIRD_PARTY-NOTICES.md`.
- **2026-12-24:** Token-efficiency mandate — smaller cards, fewer sessions, less ceremony; owner ordered cleanups executed directly ("Just perform it now. I don't want the pipeline to have to improve itself."). Issues-to-PR for small independent fixes; thin cards; `amy` binding kept where warranted.
- **2026-12-30:** Design-lock walk complete — owner locked S1 `C`, S2 `C`, S3 `C`, S4 `A`, S5 `B`, S6 `C`, S7 `B`, S8 `B` (all 4 S8 surfaces); implemented and deployed on `main` through PR #615 (spec reference files preserved outside repo at `/home/ian/notthott-design-lock/LOCKED-DESIGNS.md`; locked designs are settled — do not re-litigate). Search ranking unified tier-first across `/api/v1/search`, `/search`, and omnibar (`oracle2`).
- **2026-12-30 (verbatim):** *"I'll be away from my desk for awhile. When you'd otherwise be ready to have me review something, have Dwight review it."* Dwight live reviews act in owner's place while owner is AFK; amy verdicts stay binding over Dwight.
- **2026-12-31 (verbatim):** *"I only want us to only keep what is absolutely necessary. Start by throwing out all the existing documentation. Let's write a fresh AGENTS.md and CONTRIBUTING.md that matches the project state."* — supersedes all prior mandates to read or update `PLAN.md`/`FEATURES.md`/`ORACLE.md`/`DECISIONS-LOG.md`/`GOAL.md`/`docs/evidence` or append prose lessons to skill files per bug. Those files are deleted; rulings live only in this section. Follow-up "Go lower" removed validation markdown, package READMEs and the doc-lint script/test/manifest — only the 7 markdown files above remain.
- 2026-01-01: Derived-synthesis layers (`oracle:synth-trainer`, `oracle:zone_levels`, `derived`, `derived_npc_levels`, `derived_quest_levels`, `derived_client_exploration`) get **Vault-only provenance** (`source_records` + `source_registry` + `source_license_evidence`, zero `statement_assertions`) — derivations are reference-layer provenance (Wikidata `P887 based on heuristic` analog), never independent corroboration (`v_source_corroboration.independent_sources` counts `DISTINCT origin_family`; our own output must never inflate it).
