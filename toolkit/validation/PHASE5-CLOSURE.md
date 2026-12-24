# Phase 5 closure — P0/P1/P2 evidence inventory

Date: 2026-12-22. Scope: the P0/P1/P2 backlog in the standing goal. This is an
evidence inventory, not a launch approval. Public launch remains **NO-GO**.

## Verification basis (reproduced on 2026-12-22)

- Full suite with test extras: `python -m unittest discover -s tests` → **67 tests, OK**.
- Focused P0/P1/data-boundary suite: `tests.test_data_boundary tests.test_openapi_contract tests.test_p0_p1` → **27 tests, OK**.
- Clean-env packaging smoke: `bash scripts/smoke_install.sh /tmp/nt-smoke-closure` → `packaging smoke ok: console script, serve, manifest, item/spell, search cap, 404s`.
- CLI: `serve --help` 0; `serve --bogus` 2; `item 25` 0; `item 999999` 3; missing DB 2.
- Harness run 01 without acceptance → exit **1** (96 match / 1 mismatch).
- Harness run 02 with `--accept "spell:87:name=<reason>"` → exit **0** (96 match / 1 accepted / 0 unaccepted, 97/97 provenance).
- Harness run 03 against a fresh re-export with a corrected expectation/source and no `--accept` → exit **0** (97 match / 0 mismatch / 97/97 provenance, 3 sources). The spell 87 row was corrected from the WotLK/Cata expectation to the Forever source; the export was not edited.
- Harness run 04 against the same fresh re-export with the 100-entity / 210-check expected CSV and no `--accept` → exit **0** (210 match / 0 mismatch / 210/210 provenance, 4 sources; mismatch CSV header only).
- `git diff --check` clean; worktree clean before this closure doc.

## P0 — slice/OpenAPI/negative tests

| Item | Status | Evidence |
|---|---|---|
| `openapi.yaml` matches the implemented surface | Done + verified | Exactly `/api/v1/items/{itemId}`, `/api/v1/spells/{spellId}`, `/api/v1/search`, `/api/v1/manifest`; no `/export`, `/bulk`, or `/assets` paths. Item/spell: 200/400/404/503; search: 200/400/429/503; manifest: 200/503. |
| 400/404/503 documented | Done + verified | OpenAPI responses and `test_openapi_contract.py` real responses; search additionally documents 429. |
| Old root paths removed or aliased | Done + verified | `/items/...` and `/spells/...` serve the HTML detail pages (aliases); unknown `/api/v1/...` returns JSON 404. No API root aliases. |
| Contract tests for paths/schemas/error codes | Done + verified | `tests/test_openapi_contract.py` (in the 27-test focused run and the 66-test full run). |
| `/api/v1/export`, `/bulk`, `/assets/*` return 404 | Done + verified | `tests/test_p0_p1.py` and `tests/test_data_boundary.py`; live smoke also checks `/api/v1/export` and `/api/v1/assets/icon.png` → 404. |
| `limit=0`, missing `q`, no-op corrections rejected | Done + verified | `tests/test_p0_p1.py`: limit 0/non-integer/out-of-range 400; blank/missing `q` 400; proposed == current 400. |
| Spell-detail, not-found-detail, review-validation tests | Done + verified | `tests/test_p0_p1.py`: spell detail, not-found detail, review status/nonexistent validation. |
| `notthott serve --help` and CLI exit codes 0/2/3 | Done + verified | `serve --help` 0; invalid flags 2; missing item 3; missing DB 2. |

## P1 — hardening/self-host/packaging/observability

| Item | Status | Evidence |
|---|---|---|
| Self-host runbook: prerequisites, DB path, bind host/port, audit path, backup/rotate audit, stop/start, rebuild/upgrade via manifest comparison | Done + verified | `docs/evidence/SELF-HOST.md` §1–§8, plus §9 uptime/incident notes, §10 troubleshooting, §11 public launch. Covers systemd, audit backup/rotate/restore, manifest diff fields, FTS sidecar, secondary/stale checks. |
| Packaging: install, console script, serve from clean env; CI smoke | Done + verified | `scripts/smoke_install.sh` passes from a clean venv (twice, including this closure); `.github/workflows/ci.yml` installs `[test]`, runs unit tests, smoke, and compileall. |
| Stale/conflicting logic per record; source-adapter seam; fixtures | Done + verified | `notthott/sources.py` adapter seam + `merge_records`; optional `--secondary-db`; tests for stale on build change, conflicting field keeping client primary, no-secondary unchanged; stale/conflict server tests. |
| Structured access logs (status/latency/path, no record data); per-route limits; 429 and redaction | Done + verified | JSONL `ts/method/path/status/latency_ms/client`; search limit 30/60 s: 30×200 then 429 with `Retry-After: 60`; secret query token absent from log, path present. Other route limits documented in `docs/evidence/SELF-HOST.md`/code. |
| Data-boundary checks/CI: no bulk/export/asset endpoints, no SQLite/audit committed, client art outside repo/build/source | Done + verified | `tests/test_data_boundary.py` (404s, OpenAPI forbidden paths, no static/asset serving, no `.sqlite`/`.jsonl` tracked) runs in CI with test extras; `git ls-files` clean. |

## P2 — validation/launch

| Item | Status | Evidence |
|---|---|---|
| 50–100 entity harness: expected vs official sources, provenance coverage, mismatch report | Done + verified | `validation/harness.py`: 50–100 entities, per-row external source/URL/retrieved_at, rejects client-export provenance, export provenance + `expected_source_coverage`, mismatch CSV, `--accept` with reasons, exit 0/1/2. Run 01: 64/97, 96/1, exit 1. Run 02: 96/1 accepted/0 unaccepted, 97/97, exit 0 (historical). Run 03 (fresh re-export, corrected expectation/source, no `--accept`): 97/97, 0 mismatch, 97/97 provenance, 3 sources, exit 0. Run 04 (100 entities / 210 checks; adds item `quality` 25/33 and spell `subtext` 52/67, no `--accept`): 210/210, 0 mismatch, 210/210 provenance, 4 sources, exit 0; the export was not edited. |
| Index/optimize capped search; benchmark detail/search on real export; load test without bulk | Done + verified | `benchmark.py` and `loadtest.py`; real 1.60.1.71542 evidence in `RUN-LOG-real-export.md` (LIKE p50 6.110 ms → FTS5 0.184 ms; load p50 237.5 → 221.3 ms, 0 errors, cap 20, `/api/v1/export` 404). Live measurements in `PHASE5-MEASUREMENTS-01.md`. |
| Phase 5 checklist and scorecard template (provenance, uptime, correction turnaround, self-host time, known gaps) | Done + verified | `PHASE5-CHECKLIST.md` (run 01/02 historical + run 03 clean 97/97 + run 04 clean 100/210 + measurements, uptime plan prepared), `scorecard-template.md`, `scorecard-run01.md`, `scorecard-run02.md` (filled, historical/superseded), `scorecard-run03.md` (clean 97/97), `scorecard-run04.md` (clean 100/210), `FIELD-SOURCE-MATRIX.md`, `PHASE5-MEASUREMENTS-01.md`. |
| Update `PLAN.md`; commit | Done + verified | `PLAN.md`/GOAL updated; commits `1b5ad48`, `56d9bbe`, `10859a0`; this closure doc follows. |
| Public launch behind separate explicit owner go-ahead; rights re-check before publish | NO-GO / blocked on owner | Rights matrix re-checked 2026-12-22, unchanged; G1–G8 open. No owner go-ahead recorded. No data/art/API published. |

## Remaining or blocked (not P0/P1/P2 code gaps)

- **Spell 87:** resolved as a source/version issue, not an export defect. Forever 1.60.1 spell 87 is `Windwalk` (50% haste / 25% speed); the original expected row used WotLK 3.3.5a `Automation Mechanic Immunity`. A fresh re-export confirms `Windwalk`; `expected.run03.csv` corrects only that row to a Forever source, and run 03 passes 97/97 with no `--accept` (exit 0). Run 01/02 are historical. No export row was edited.
- **Expansion to 100 entities / more fields:** complete in run 04: 100 entities / 210 checks, clean with no `--accept` (210/210, 0 mismatch, 210/210 provenance, 4 sources). It adds item `quality` for 25/33 items and spell `subtext` for 52/67 spells, with the 8/15 explicit exclusions documented in `FIELD-SOURCE-MATRIX.md`.
- **Run 04 findings:** one expectation error was corrected (item 44 quality `Common` → `Poor`, matching both the wow-forever.gg page and the export); the export was not edited. After correction, 210/210 match with 0 unaccepted findings. No export row was edited to clear any result.
- **Real rebuild/upgrade:** a fresh re-export from the local install/DBCache was verified (8.56 s, same manifest counters/build key, spell 87 `Windwalk`; byte size +12,288, full binary diff TBD). A real upgrade from a new build/locale is still TBD; the manifest comparison method is documented and tested.
- **Production uptime/SLA and self-host numbers:** plan prepared (`docs/evidence/SELF-HOST.md` §9); actual uptime/incident/production-load data requires a deployment. Marked TBD with closure paths.
- **Owner go-ahead / rights G1–G8:** not recorded/cleared; public launch remains NO-GO. This is a separate human/owner gate, not a code gap.

## Findings accounting

- Historical finding: `spell:87:name` (export `Windwalk` vs expected
  `Automation Mechanic Immunity`). Triage corrected: the expected row was WotLK
  3.3.5a data for a Forever 1.60.1 build, not an export defect. Run 03 corrects
  only the expectation/source and passes 97/97 with no `--accept`.
- Run 03: 0 unaccepted findings; 0 mismatches; 0
  `match_without_provenance`; 97/97 export provenance; 97/97 external expected
  rows; 3 sources (Wowhead 87, Wiki 9, WoW Forever 1).
- Run 04: 0 unaccepted findings; 0 mismatches; 0
  `match_without_provenance`; 210/210 export provenance; 210/210 external expected
  rows; 4 sources (Wowhead 87, Wiki 9, WoW Forever item pages 26, class ability
  lists 88).
- The original expected CSV and export were not edited to clear the finding. Run
  03 uses a new `expected.run03.csv` with the one corrected row; the export was
  not edited.

## Closure rule

This phase is **code-complete and evidence-complete for P0/P1/P2**. Run 04 is a
clean 100-entity / 210-check validation against a fresh re-export with no
`--accept` (210/210 match, 0 mismatch, 210/210 provenance, 4 sources). The
100-entity target is met; item quality is 25/33 and spell subtext 52/67 with the
rest explicitly excluded, and the remaining items above are explicitly accepted,
blocked, or remaining. It is not a launch approval: the owner go-ahead and
G1–G8 clearance are separate and still open.