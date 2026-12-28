# Trainer positions HTML gate: require >=3 trainers rendering "Zone #"

Task: `t_040988c8` (bender). Date: 2026-12-28.
Branch: `fix/trainer-html-gate-3` (worktree `/.worktrees/trainer-html-gate-3`).
Base: `123f49d1b451277340d34dbaa16b927a16af73c68afd54e46b0265f460ff07d3` (`origin/main`, re-read at cut time; no drift).
Candidate: this commit (board `metadata.candidate_sha`; pinned at `backup/trainer-html-gate-3-candidate`).
Local commit only — no push, no PR, no merge, no deploy, no `:8123` touches.

## Gap (measured)

`head/internal/oracle2/trainer_api_zone_gate_test.go` samples >=8 held trainers
with positions, asserts API `zone_id` against an independent mapping, and then
ran its HTML check inside `if htmlTrainers < 3`. Only the first three pages were
ever fetched, and a non-rendering page was logged as "observation only". So a
page that dropped the Positions section could still pass when the sampled
positions were unmapped: the gate could not prove >=3 trainers render positions
with zones. Backlog item #3's deliverable was an HTML gate asserting Positions
render with zone for >=3 trainers.

## Before (base `123f49d`, gate as shipped)

Live gate at base (`NOTTHOTT_DSN=dbname=oracle_v3_f1_b777b9da ...`, held
`/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite`):

```
sampled 10 trainers with positions from /home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite
SUMMARY trainers=10 positions=11 non_null_zone_id=11 vendors_mapped_ui_maps=20 held_mapped_ui_maps=54
--- PASS: TestTrainerPositionsZoneGate (2.53s)
```

Trainers sampled: **10**. Positions: **11**. Non-null zone_id: **11**.
HTML pages inspected: **3** (capped by `htmlTrainers < 3`); all 3 rendered
`"Zone #"` (1 mention each); the remaining 7 sampled trainers — including
5484, which has 2 mentions — were outside the first three.

To measure the page rather than the cap, a temporary counter (not committed)
fetched HTML for all sampled trainers at base: `MEASURE htmlRenderers=10 of 10
sampled`. So the page already rendered positions with zones for every sampled
trainer — the old cap, not the page, was the limit. No page fix was needed.

## After (candidate)

The gate now inspects every sampled trainer and requires >=3 renderers. Live run:

```
sampled 10 trainers with positions from /home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite
html /trainers/927: Position rows render with zones (1 "Zone #" mentions)
html /trainers/1430: Position rows render with zones (1 "Zone #" mentions)
html /trainers/2492: Position rows render with zones (1 "Zone #" mentions)
html /trainers/3047: Position rows render with zones (1 "Zone #" mentions)
html /trainers/4568: Position rows render with zones (1 "Zone #" mentions)
html /trainers/4732: Position rows render with zones (1 "Zone #" mentions)
html /trainers/4773: Position rows render with zones (1 "Zone #" mentions)
html /trainers/5484: Position rows render with zones (2 "Zone #" mentions)
html /trainers/5957: Position rows render with zones (1 "Zone #" mentions)
html /trainers/5958: Position rows render with zones (1 "Zone #" mentions)
SUMMARY trainers=10 positions=11 non_null_zone_id=11 html_renderers=10 vendors_mapped_ui_maps=20 held_mapped_ui_maps=54
--- PASS: TestTrainerPositionsZoneGate (2.81s)
```

Rendered ids (10): `927 1430 2492 3047 4568 4732 4773 5484 5957 5958`.
Trainers sampled: **10**. HTML renderers: **10**. Positions: **11**. Non-null
zone_id: **11**. Gate reports `--- PASS` (not SKIP).

## New assertion (final)

After the per-trainer loop, before the `nonNullPositions < 5` check:

```go
if htmlRenderers < 3 {
    t.Errorf("trainer positions HTML gate: only %d of %d sampled trainers rendered positions with zones (API positions all non-null zone_id >0 AND /trainers/<id> HTML contains \"Zone #\"); sampled ids=%v rendered ids=%v",
        htmlRenderers, len(sample), sampledIDs, htmlRendererIDs)
}
```

A trainer counts as a renderer only when **all** its API positions carry a
non-null, positive integer `zone_id` (tracked in `allZonesNonNull`, independent
of the `ui_map` mapping checks, so a mapped-but-wrong zone_id still counts as a
rendered zone) **and** the `/trainers/<id>` HTML text contains `"Zone #"`.
HTML is now fetched for every sampled trainer instead of the first three. Every
pre-existing assertion is intact; no ids or expected counts are hardcoded (the
`3` is the card's required threshold). `SUMMARY` gains `html_renderers=%d` so
the count is in the log line.

## Sabotage-run (proves the assertion bites)

Temporary one-line page change (not committed; reverted before the candidate
commit) simulating the Positions section not rendering zones —
`head/internal/surfaces/layerindex/trainer_detail.go:251`
`fmt.Sprintf("Zone #%d", zid)` → `fmt.Sprintf("ZoneX %d", zid)`:

```
SUMMARY trainers=10 positions=11 non_null_zone_id=11 html_renderers=0 vendors_mapped_ui_maps=20 held_mapped_ui_maps=54
trainer positions HTML gate: only 0 of 10 sampled trainers rendered positions with zones (...); sampled ids=[927 1430 2492 3047 4568 4732 4773 5484 5957 5958] rendered ids=[]
--- FAIL: TestTrainerPositionsZoneGate (3.27s)
```

All 10 per-trainer errors also fired. After `git checkout -- trainer_detail.go`,
the gate re-ran green with `html_renderers=10`. The final candidate diff contains
no page files.

## Gates (all green on the candidate)

- `cd head && go build ./... && go vet ./...` → exit 0.
- Hermetic CI-mode: `env -u NOTTHOTT_DSN -u DATABASE_URL -u DSN TMPDIR=<ext4> go test -count=1 ./...` → exit 0; every package `ok` (live tests skip without a DSN).
- Live gate with the card's read-only DSN + `PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=15000'` → `--- PASS`, `html_renderers=10`.
- `git diff --check <base>..<sha>` → exit 0.
- `git diff --name-only <base>..<sha>` == allowlist (2 files below).
- `git status --porcelain` clean in the worktree.

## Allowlist vs base — exact set

- `head/internal/oracle2/trainer_api_zone_gate_test.go` (modified — the >=3 final assertion; HTML checked for every sampled trainer).
- `docs/evidence/TRAINER-POSITIONS-HTML-GATE-3-2026-12-28.md` (this file, new).

No page files: the page already rendered >=3 trainers with zones without a code
change, so the card's conditional page allowlist was not used (and the parallel
render lane's premise is contradicted by `123f49d`: `QueryTrainerRecordCore`
sets `"positions": formatPositionsWithZones(...)` and the template renders the
Recorded positions section). 0 new `verify_*.sh`, no `scripts/` edits, no
`AGENTS.md`, no `openapi`/CSV edits, no budget edits. Page copy/route unchanged,
so the density check was not required (no reading to record).