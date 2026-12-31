# CONTRIBUTING.md — Notthott contributor guide

Notthott is a self-hostable World of Warcraft Forever (`wowf`) reference site, JSON API (`/api/v1`), and deterministic Ask service built from pinned client and world data in PostgreSQL. It has a Go/templ HTTP head (`head/`) and a Python extraction/validation toolkit (`toolkit/`). Repo code is licensed under **AGPL-3.0** (`LICENSE`); third-party data licenses and pins are listed in `THIRD_PARTY-NOTICES.md` and served on `/developers`.

## Documentation policy

- Exactly **7 `.md` files** exist in git: `AGENTS.md`, `CONTRIBUTING.md`, three legal/notice files (`THIRD_PARTY-NOTICES.md`, `ART-AND-TAKEDOWN-POLICY.md`, `NAME-CLEARANCE.md`), and the two `.github/ISSUE_TEMPLATE/*.md` templates (`LICENSE` is non-markdown).
- Do **not** add any other markdown files to the repository — no `docs/` evidence files, package READMEs, validation logs, manifests, or roadmap files. The doc-lint script, test, and manifest were removed; verification evidence belongs in PR descriptions and run metadata.

## Repository layout

- `head/` — Go module `github.com/ianweedlun/notthott/head`:
  - `cmd/notthott/` — main server binary (`serve` plus direct-to-PostgreSQL importers such as `world-import`, `import-polestar`, `import-eglink`, `import-cjber`).
  - `cmd/oracle2load/` — loads a staging SQLite oracle into PostgreSQL (`--from <sqlite> --dsn <pg>`).
  - `cmd/dbverify/` — schema/provenance invariants, reprohash, and DB-to-HTTP agreement checks (used by CI).
  - `cmd/reprohash/`, `cmd/inflightload/`, `cmd/itemsetdiffgen/`, `cmd/itemstatsload/` — sidecar and reproducibility helpers.
  - `internal/oracle2/` — PostgreSQL schema (`schema.sql`), migrations (`migrations/*.sql`), queries, and search. `internal/pipeline/oracle/` — oracle cookbook/rules builder (`RulesVersion` in `oracle.go`).
  - `internal/askengine/` — deterministic Ask parser/evaluator/renderers (no LLM in answer path); `eval_all_test.go` runs the live PostgreSQL eval suite.
  - `internal/render/` — global page shell, navigation/footer (`nav.go`), shared UI components; `internal/surfaces/` — page handlers, templ templates, and `apiv1` JSON API (`apiv1/openapi.json`); `internal/gatekit/` — test harness for live server/browser checks; `static/` — embedded `app.css` and JS assets.
- `toolkit/` — Python package `notthott-toolkit`, tests (`toolkit/tests/`), validation eval sets (`toolkit/validation/`), OpenAPI source (`toolkit/scripts/generate_openapi_json.py` writes `toolkit/notthott/data/openapi.json`), and live truth probe (`toolkit/scripts/qa_truth_probe.py`).
- `scripts/` — CI helper scripts (`run_unittest_parallel.py`, `smoke_install.sh`, `ci_change_gate.sh`). Legacy `scripts/verify_*.sh` scripts are historical — CI rejects newly added ones; write Go tests instead.
- `.github/workflows/ci.yml` — CI pipeline (`test`, `python-legacy`, `head` jobs).

## Prerequisites

- **Go `1.27.1`** (from `head/go.mod`); templ runs through Go tooling (`go tool templ` — version `v0.3.1118` from `go.mod`).
- **PostgreSQL 18** with `psql` client for schema and `dbverify` checks. Local PostgreSQL access is configured through `NOTTHOTT_DSN` (or `--dsn` / `DATABASE_URL`).
- **Python `>=3.10`** (CI uses `3.12`) and **LuaJIT** (`luajit` — installed in CI because an importer reads Lua tables).

## Build and run locally

```bash
cd head
go mod verify
go tool templ generate
go build -o bin/notthott ./cmd/notthott
```

Run the server (`go run ./cmd/notthott serve --help` or the built binary for current flags):

```bash
./bin/notthott serve \
  --dsn "postgres://notthott@127.0.0.1:5432/notthott?sslmode=disable" \
  --addr "127.0.0.1:8124" \
  --icons-dir ""
```

`serve` flags (verified in `head/cmd/notthott/main.go`):

- `--dsn` (or `NOTTHOTT_DSN` / `DATABASE_URL`) — required PostgreSQL connection string.
- `--addr` — listen address, default `:8124` (production uses `127.0.0.1:8123` or `:8123` per systemd unit).
- `--icons-dir` — directory of `<icon_id>.png` client icon PNGs served at `/icons/<fdid>.png` (default `/home/ian/notthott-icons`; pass `""` to disable icon serving). `IconsHandler` checks `os.Stat` per request, returns `image/png` with 7-day cache headers when a PNG file exists, and returns 404 when absent.
- `--map-art-dir` — zone map art directory (`zone/art/<id>.png`) served under `/map-art/` (optional, default `""`).
- `--models-dir` — directory containing `manifest.json` and exported 3D model sidecars served under `/model-files/` (optional, default `""`).

Only reference icon FDIDs in page `<img>` tags when the corresponding `<fdid>.png` exists in `--icons-dir`, so rows never emit broken-image requests (icons absent from the sidecar should render a clean non-`data-icon-state` slot span or no icon).

## Database setup and data loading

Apply schema and migrations to a fresh PostgreSQL database (`$NOTTHOTT_DSN`):

```bash
psql "$NOTTHOTT_DSN" -v ON_ERROR_STOP=1 -q -f head/internal/oracle2/schema.sql
psql "$NOTTHOTT_DSN" -v ON_ERROR_STOP=1 -q -f head/internal/oracle2/migrations/001_field_provenance_mat.sql
psql "$NOTTHOTT_DSN" -v ON_ERROR_STOP=1 -q -f head/internal/oracle2/migrations/002_flight_durations.sql
```

(`002_flight_durations.sql` is pure idempotent `IF NOT EXISTS` DDL and safe to run repeatedly.)

Load data through one of the real pipeline entry points:

- Staged oracle SQLite into PostgreSQL: `cd head && go run ./cmd/oracle2load --from <oracle-staging.sqlite> --dsn "$NOTTHOTT_DSN"`.
- Direct Go importers on `notthott` binary: `./bin/notthott world-import`, `import-polestar`, `import-eglink`, `import-cjber` (run `<subcommand> --help` for source directory, commit pin, and `--dry-run` flags).
- Python extraction tools in `toolkit/` produce exports and staging files (after `python -m pip install -e "./toolkit[test]"`, the `notthott` console script provides `notthott --help`).
- Quick CI fixture smoke without a client install: apply `head/cmd/dbverify/testdata/ci_provenance_fixture.sql` on top of schema + migration `001` in a test database and run `go run ./cmd/dbverify -dsn "$NOTTHOTT_DSN" -fixture` (exact expected reprohash and base-URL check commands are in the `test` job of `.github/workflows/ci.yml`).

## Testing

### Go (canonical checks before pushing `head/` changes)

```bash
cd head
go tool templ generate
git diff --exit-code          # commit generated *_templ.go files so this stays clean
go build ./...
go vet ./...
env -u NOTTHOTT_DSN go test ./... -count=1
```

The hermetic suite covers 57 packages and passes without `NOTTHOTT_DSN`. Live-only tests skip when `NOTTHOTT_DSN` is unset.

### Live gates (with `NOTTHOTT_DSN` pointing at a loaded PostgreSQL DB)

```bash
# Live deterministic Ask evaluation (current suite: 442 rows, must pass 100% with 0 skips)
cd head && NOTTHOTT_DSN="<pg-dsn>" go test ./internal/askengine -run '^TestAskEvalAll302Live$' -count=1 -v

# Live truth gate (run from repo root; 9 checks)
python3 toolkit/scripts/qa_truth_probe.py --base http://127.0.0.1:8123 --expect-sha <full64-code-sha>
```

Never loosen existing Ask eval expectations to make a run pass. Never write to a production PostgreSQL database during tests (`SELECT` only).

### Python toolkit (matches `python-legacy` CI job)

```bash
python3 -m pip install -e "./toolkit[test]"
(cd toolkit && python scripts/generate_openapi_json.py)
git diff --exit-code -- toolkit/notthott/data/openapi.json   # OpenAPI drift guard
python3 scripts/run_unittest_parallel.py --root toolkit --jobs 4
python3 toolkit/scripts/validate_model_assets.py
bash scripts/smoke_install.sh
python3 -m compileall -q toolkit/notthott toolkit/validation
```

## Pull requests and merging

- Repo uses **SHA-256 Git object format** — full SHAs are **64 hex characters**.
- `main` is protected by GitHub ruleset `main-gate`: merge via **pull request with `test` status check green, squash merge only**. `ci.yml` also runs `head` and `python-legacy` (the `head` job runs full Go tests on PRs that touch `head/`); keep all three green.
- Branch from `origin/main` in a dedicated worktree (`git worktree add -b <branch> ../<dir> origin/main` or `/home/ian/notthott-wt/<name>`). Commit explicit paths (`git add <files>`) — never `git add -A` on a dirty tree and never commit `sketches/`.
- Never push directly to `main` or force-push. Enable auto-merge only if you do not need non-required checks to finish first; otherwise wait for all three checks to report `SUCCESS` and then merge with `gh pr merge <n> --squash --delete-branch`.
- PR descriptions state **what changed** (files/packages), **what was verified** (exact test commands and pass counts), and link any external evidence files (screenshots, reports stored outside the repo) rather than adding markdown report files.

## Production deployment and verification

In this repository's deployment environment, production is deployed from `origin/main` using scripts in `/home/ian/notthott-serve/`:

```bash
bash /home/ian/notthott-serve/deploy.sh $(git rev-parse origin/main)
bash /home/ian/notthott-serve/check-sha.sh        # must print "verdict MATCH"
TMPDIR=/home/ian/notthott-backups/go-tmp python3 toolkit/scripts/qa_truth_probe.py \
  --base https://notthott.bot --expect-sha "$(git rev-parse origin/main)"
```

`deploy.sh` checks out the deploy worktree, rebuilds and restarts `notthott-go.service`, and runs smoke checks; a non-zero exit means the deploy failed (investigate or re-deploy the previous SHA to roll back). After merge and before resetting local `main` to `origin/main`, run `git fetch origin` and check `git log origin/main..main` so commits pushed mid-merge are never discarded.

## Self-host

A self-hosted Notthott instance needs four things outside git: a PostgreSQL 18 database loaded with statement-model data, the compiled `notthott` Go binary, optional icon/map/model sidecar directories on disk, and a reverse proxy (optional) in front of the HTTP port.

1. Build from a clean checkout (`cd head && go tool templ generate && go build -o notthott ./cmd/notthott`).
2. Create an empty PostgreSQL 18 database and apply schema + migrations (`Database setup and data loading` above), then load oracle/world data via `oracle2load` or the `notthott` import subcommands. Verify with `go run ./cmd/dbverify -dsn "<pg-dsn>"` (fixture flags in CI are for the synthetic CI fixture only — omit `-fixture` and `-expected-reprohash` on real data unless you computed the expected hash yourself).
3. Run under systemd or a process supervisor with `Restart=always`, passing explicit flags. Example production-style unit command:
   ```ini
   ExecStart=/opt/notthott/notthott serve --dsn postgresql:///notthott --addr 127.0.0.1:8123 --icons-dir /srv/notthott-icons --map-art-dir /srv/notthott-maps/zone/art --models-dir /srv/notthott-models
   ```
   In systemd drop-in overrides, the last `ExecStart=` line wins. Pass `--icons-dir ""`, `--map-art-dir ""`, or `--models-dir ""` to run without a sidecar; UI templates already handle missing icon maps (never emit broken `<img>` URLs to non-existent sidecar files).
4. Client icons in `icons-dir` are named `<icon_fdid>.png` and decoded from local WoW CASC (`BLP` to `PNG`) outside the repo; art files are never committed into git (see `ART-AND-TAKEDOWN-POLICY.md` for asset policy). Icons are private display-only client art served by the same Go process (`IconsHandler`), so no separate static icon server is needed.
5. Verify health and identity after starting: `GET /api/v1/manifest` reports `code.sha` (deployed commit), `build.version` (`1.60.1.71619` for the current pinned client), and `layers`; `python3 toolkit/scripts/qa_truth_probe.py --base http://127.0.0.1:8123 --expect-sha <full64-sha>` runs the public truth gate.

## Legal, licenses, and data attribution

- Repo source code is licensed under the **GNU Affero General Public License v3 (`LICENSE`)**.
- Third-party data and tool licenses are in `THIRD_PARTY-NOTICES.md` and displayed on `/developers`. QuestieDB, ForeverDB, and other source attributions must remain visible on `/developers` and in data provenance `<details>` drawers — never strip them.
- Blizzard game names, client strings, and extracted icon/map/model art remain Blizzard Entertainment's property; art sidecars are not redistributed in this repository (`ART-AND-TAKEDOWN-POLICY.md`).
