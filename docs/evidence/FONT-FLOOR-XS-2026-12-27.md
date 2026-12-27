# #412 — Computed 12px floor on extra-small controls

Base: `ef6b0589a3ecc4027082cecbe672318ce277d1b222ae24bd237b48df6e6413a0`. Local branch: `fix/font-floor-xs-controls`. The production loopback at `http://127.0.0.1:8123` was used for GETs only; the candidate ran on a separate loopback preview with a read-only PostgreSQL session.

## Patch

Only added a `text-xs` class token, preserving size modifiers, copy, links, form parameters and hooks. Sources below are relative to `head/internal/surfaces/`; each has a matching regenerated `_templ.go`.

| Template | Tokens added |
| --- | ---: |
| `consumables/consumables.templ` | 3 |
| `corrections/corrections.templ` | 10 |
| `diff/builddiff.templ` | 6 |
| `diff/diff.templ` | 6 |
| `dungeons/dungeons.templ` | 8 |
| `events/events.templ` | 1 |
| `layerindex/layerindex.templ` | 5 |
| `layerindex/trainer_detail.templ` | 1 |
| `mounts/mounts.templ` | 2 |
| `reputation/reputation.templ` | 2 |
| `titles/titles.templ` | 1 |
| `zones/zones.templ` | 3 |
| `releases/releases.templ` | 8 |

The 12 original templates account for 48 control tokens. The extra template, `releases/releases.templ`, was added after the live probe found four 10px `badge-xs` elements at each viewport on `/data-releases/v2026.12.1`. Added the font utility to all eight instances of that badge size in the template, including conditional status branches. The package's generated file also picks up the module-relative `FileName` metadata emitted by running `templ generate` from `head/`. No other extras or dynamic class edits were needed. The live sweep measured rendered classes without distinguishing static from dynamic bindings. `embed` and `talents` were not edited; spot checks on their index pages found no sub-floor elements, not a verification of all routes in either lane.

## Chromium verification

`PORT=19231 TMPDIR=/home/ian/.hermes/profiles/bender/cache/scratch/tmp-ff bash scripts/verify_font_floor_xs.sh`: exit 0, `SUMMARY pass_count=55 fail_count=0`. Both Chromium contexts used `is_mobile=False`, at 1440×900 and 390×844. All 52 route–viewport checks returned direct HTTP 200, with `min_px=12 below_12px=0 at_11px=0` for visible elements in `<main>` outside `<details>`. The other three passes are the two layout checks and the distinct-route count. A separate JavaScript-disabled run likewise returned `SUMMARY pass_count=55 fail_count=0`.

The 26 tested routes were:

| Index or view | Discovered or additional routes |
| --- | --- |
| `/dungeons` | `/dungeons/531`, `/dungeons/36` |
| `/consumables` | `/items/274048` (linked item; no consumables detail handler) |
| `/corrections` | No public detail handler |
| `/diff` | `/diff?mode=build` (the Build changelog link), `/diff/item` |
| `/events` | `/events/1` |
| `/vendors` | `/vendors/66` |
| `/trainers` | `/trainers/198`, `/trainers/542` |
| `/mounts` | `/mounts/6` |
| `/reputation` | `/factions/2731` |
| `/titles` | `/titles/144` |
| `/zones` | `/zones/16610` |
| `/data-releases` | `/data-releases/v2026.12.1` |

At **both** viewports, measured `/dungeons` heights were `[24, 24, 24]` px on prod and `[24, 24, 24]` px on the candidate (`[0, 0, 0]` px change), in order: query input, type select and Filter button. The selectors are scoped to the browse form to disambiguate the omnibar's `input[name="q"]`.

`EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_font_floor_xs.sh`: exit 1. At each viewport, the number of 11px elements was 3 on `/dungeons`, 2 on `/dungeons/36`, and 5 on `/consumables`. Output: `PRE_FIX_SIGNATURE at_11px=20` and `SUMMARY pass_count=2 fail_count=6`.

Sabotage: backed up the dungeon template/generated pair, removed `text-xs` from the query input and Filter button, regenerated, and ran the same self-start script on `19233`. Restored and byte-compared both files to their backups before staging. Result:

```text
FAIL 1440x900 /dungeons HTTP=200 min_px=11 below_12px=2 at_11px=2
FAIL 390x844 /dungeons HTTP=200 min_px=11 below_12px=2 at_11px=2
SUMMARY pass_count=53 fail_count=2
sabotage exit=1
```

Port checks rejected `1023`, `8123`, `08123`, `65536`, nonnumeric input and an occupied `19234`. The occupied listener was left alone.

## Impeccable and other checks

Impeccable `detect --json --viewport` at `TMPDIR=/tmp/imp-tmp` against live prod and the preview on `19232`. Sets contain `(antipattern, selector)` pairs:

```text
/dungeons 1440x900 prod=[] candidate=[] new=[]
/dungeons 390x844 prod=[] candidate=[] new=[]
/consumables 1440x900 prod=[] candidate=[] new=[]
/consumables 390x844 prod=[] candidate=[] new=[]
/diff 1440x900 prod=[] candidate=[] new=[]
/diff 390x844 prod=[] candidate=[] new=[]
new_count=0
```

A full-page Method M comparison on 29 URLs (the sweep set plus budgeted sibling URLs) found no configured-budget breaches and no reading-count increases. Five reading counts were lower on preview than prod: `/corrections`, `/data-releases`, `/items/274048`, `/items/19019`, `/items/733`. This was a live-prod vs. standard-sidecar-preview comparison, not an assertion of byte parity between serving configurations. No density budget was edited.

`go build ./...` and `go vet ./...` (from `head/`) both exited 0. Targeted `go test -count=1` passed in all 11 touched packages (`consumables`, `corrections`, `diff`, `dungeons`, `events`, `layerindex`, `mounts`, `releases`, `reputation`, `titles`, `zones`); full `go test -count=1 ./...` exited 0 with 51 `ok`, four `[no test files]`, zero `FAIL`. No tests were edited. `test_doc_lint.py`: 9 tests, `OK`. `git diff --check` passed. No push, merge, or deploy.
