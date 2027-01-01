# AGENTS.md

## Project facts

- Notthott is a WoW Forever (`wowf`) reference site, JSON API (`/api/v1`), and deterministic Ask service backed by a PostgreSQL Wikidata/Wikibase statement model (see `CONTRIBUTING.md` `## PostgreSQL statement model (Wikidata and Wikibase)`) and a Go HTTP head (`head/`).
- Repo `github.com/ianweedlun/notthott` (`GH_CONFIG_DIR=/home/ian/.config/gh gh ...`). **Git object format is SHA-256** — full commit SHAs are 64 hex characters.
- Stack: Go `1.27.1` module `github.com/ianweedlun/notthott/head`, templ `v0.3.1118`, chi, pgx/v5, PostgreSQL 18. License AGPL-3.0 (`LICENSE`). Keep `THIRD_PARTY-NOTICES.md` credits and attributions present on `/developers` and in provenance drawers.
- Served client build: `1.60.1.71619` (build key `2544a6cbf19971cf97258bcc87b3285c`, enUS). All user-facing text is English.
- Production DB: `oracle_v3_gqfill_f882c777`. Canonical `reprohash` pin lives in `/home/ian/notthott-serve/canon-reprohash` (hashes only `statements`, `qualifiers`, `entities` — sidecar, Vault, and Ledger writes do not move it). `RulesVersion` is the const in `head/internal/pipeline/oracle/oracle.go` (`1.7.0`); bumping it changes code, never existing PG rows.
- Production topology: user units `notthott-nginx.service` (`:8123`, Nginx + zstd + sendfile icons, FastCGI `fastcgi_pass`) → `notthott-go.service` (slim `./cmd/notthott-serve` on Unix socket `/home/ian/notthott-nginx/run/notthott-go.sock` via `--addr unix:` drop-in, zero TCP listeners).

## Hard rules

- **Production PostgreSQL is read-only for agents**: `SELECT` only via `NOTTHOTT_DSN="$(cat /home/ian/notthott-serve/agent-ro-dsn)"` (true read-only role). Never use prod writer DSNs or run `INSERT`/`UPDATE`/`DELETE`/`TRUNCATE`/DDL on prod. Scratch DBs: `createdb` + `schema.sql` + `migrations/003`, never `TEMPLATE` prod; drop only DBs you created.
- DSN env name is `NOTTHOTT_DSN` (never `DATABASE_URL` or `DSN`; `askengine` and others read only `NOTTHOTT_DSN`). Agent shell env has no `NOTTHOTT_DSN` preset — export it inline on the command.
- **Git tracks exactly 7 `.md` files** (CI `test` enforces the allowlist): `.github/ISSUE_TEMPLATE/bug_report.md`, `.github/ISSUE_TEMPLATE/work_item.md`, `AGENTS.md`, `ART-AND-TAKEDOWN-POLICY.md`, `CONTRIBUTING.md`, `NAME-CLEARANCE.md`, `THIRD_PARTY-NOTICES.md`. Never add or recreate other `.md` files in git — no dated logs, briefs, roadmaps, or QA evidence markdown. Store evidence and briefs outside git (`/home/ian/notthott-artifacts/`). All `cmd/` and `internal/` helper code is Go — never `.py` under `head/cmd` or `head/internal`.
- Never create `scripts/verify_*.sh` shell verify gates (CI rejects them) and never delete or weaken tests, coverage floors, or guards to pass CI. Every bug fix ships a Go regression test (`gatekit` or package harness).
- Git hygiene: commit by explicit path in a worktree branch (never `git add -A` on dirty trees; pre-commit hook blocks commits on the shared checkout `/home/ian/projects/notthott`). Never force-push, never push directly to `main` (ruleset `main-gate` requires a PR with `test` and `head` green, squash merge only). Never commit `sketches/` or edit `.git/objects` by hand. Use `git status --short` (plain `git status` hangs at repo root). Scratch for builds/tests: `TMPDIR=/home/ian/notthott-backups/go-tmp GOTMPDIR=/home/ian/notthott-backups/go-tmp`.
- Never kill all `python3` processes — kill specific PIDs only. Never bulk-export competitor sites or databases; targeted lookups (ForeverDB direct fetch, Wowhead via Firecrawl) are for offline cross-checking and validation only.
- Never copy competitor descriptions or brand strings into served HTML/API payloads (no `wowhead` string in served output). Never commit Blizzard data files, icon/model art, or asset packs to git — art lives in sidecar directories outside the repo (`/home/ian/notthott-icons`, `/home/ian/notthott-maps`) served by the Go binary.

## Data, provenance, and product rules

- **Single PostgreSQL truth**: prod runtime and canonical facts read only prod PG via indexed SQL (`pg_trgm`, partial/expression indexes, `EXPLAIN ANALYZE` on new queries). Prod binary links zero SQLite. Never bulk-load whole tables into Go slices/maps on startup; `field_provenance_mat` is a materialized table; DB2 field labels live in PG. Sidecars answer non-fact niceties only.
- `UpsertLayerStatements` targets **new `layer` names** only (reusing a layer name replaces its rows; `LoadStatements` truncates). Filter new canonical rows to existing `entities` (including `item_source`).
- **Retroactive provenance hygiene**: improvements to provenance tables or standards apply across existing origins too (`source_registry` metadata complete, `source_license_evidence` populated, snapshot `row_count` matching actual records), not only new waves. Group corroboration by `origin_family` (`dondata` shares `foreverdb`; mirrors of one upstream are not independent); `v_source_corroboration.independent_sources` counts `DISTINCT origin_family`. Give verbatim component credits from upstream `LICENSE-DATA.txt`.
- **Derived layers carry Vault-only provenance**: `source_records` + `source_registry` + `source_license_evidence`, **zero `statement_assertions`** — reference-layer provenance, never independent corroboration. Derived origins use `origin_family='derived'`, `trust_tier='community_designed'`, `license_spdx='AGPL-3.0-only'`.
- Client DB2 producers record real content-addressed extractions as their artifact (the pinned `wowf-*.sqlite` and build key), never a hand-picked blob, and never advance the canonical pin.
- Product conventions: record links in `[Name]` in-game style; `data-notthott` attribute only on `item`/`spell`/`quest`/`npc`/`mount`/`title` (never `dungeon`/`zone`); icons in lists as well as record pages; client-text escapes rendered as the client renders them. Unknown drop rate is `null` in the ledger, never `0%`.
- Surface rules: visible cells use human labels; raw tags/SHAs go in `<details>` or `data-*`; `/api/v1` JSON `fields` stay verbatim (filter only in the HTML view model). Hide narrow columns via scoped `@media` `display:none` on a `th`/`td` class (keep `<td>` in the DOM). Keep tables within their parent width (`scrollWidth <= clientWidth + 2`, rightmost cell `right <= innerWidth + 1`).
- Wave/presentation guards stay 0-byte unless authorized in the task: `head/static/app.css` (use scoped prefixed `<style>` blocks in components), `browse_curation_gate_test.go` (pins `<p class="rmeta">` `of N results` uncapped count and `?all=1` parity). `askengine/` answers are deterministic (no LLM): extend eval rows, never loosen.

## Build, test, and deploy

In `head/`:
- `go tool templ generate` → commit generated `_templ.go` (never hand-edit) → `go tool templ generate && git diff --exit-code` must be clean.
- `go build ./... && go vet ./...`
- Hermetic tests: `TMPDIR=/home/ian/notthott-backups/go-tmp GOTMPDIR=/home/ian/notthott-backups/go-tmp env -u NOTTHOTT_DSN go test ./... -count=1` → all packages `ok`.
- Live gates (with `NOTTHOTT_DSN` set): `go test ./internal/askengine -run '^TestAskEvalAll302Live$' -count=1 -v` (100% pass, currently 442 rows) and `python3 scripts/qa_truth_probe.py --base https://notthott.bot --expect-sha <64hex>` (`9/9`). CI runs Ask and `dbverify` against its own `pg18-postgis` service; live tests skip when `NOTTHOTT_DSN` is unset.

Deploy and cutover runbook: `CONTRIBUTING.md` `## Production deployment and verification`. Build the slim `./cmd/notthott-serve` binary, verify `reprohash` against `canon-reprohash` before swapping, keep the `--addr unix:` drop-in and sidecar environment drop-ins, and finish with `check-sha.sh "<deployed-sha>"` (`verdict MATCH`) and `qa_truth_probe.py` (`9/9`). Never restart services while a live QA review or another cutover is in progress; pass the explicit target SHA to `check-sha.sh` so offline-only `origin/main` advances don't false-fail. Verify commits in a fresh detached worktree and never commit on the shared checkout.

Agent role, routing, and coordination rules for this machine live in the shared `notthott` skill (`/home/ian/notthott-shared-skills/notthott/SKILL.md`). Keep these docs present-tense and concise — record provenance history and rulings context in the skill references, not here.
