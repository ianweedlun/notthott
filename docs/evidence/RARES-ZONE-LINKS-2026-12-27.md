# Rare detail Zone and Area links — 2026-12-27

Local implementation and verification only. Final base: `6bec6965e238931f5be816baf6f6513f0f8aec7189758346c29e0ddfb458b685` (fetched `origin/main`, then rebased as it moved). The final rebase brought in only the unrelated rare-pin verifier and its evidence; `head/` and `scripts/verify_rares.sh` were identical to the tested base `7b9d12c16cd0d808da7c30dd9bb7a47ed8044595f869830bba13983f9866744f`. On the initial base `65a8c90b66fd80b5f3b79765d8f6484ba6921cc52cf3b16da22f7f8e2df9df90`, the sweep caught `/zones/15` returning HTTP 500. The final base already includes the zone quest NULL scan fix; `/zones/15` returned 200 after rebasing. This patch changes neither zone routes nor the rare browse SQL.

## Lookup and fallbacks

The existing Details Zone ID comes from `npc.zone`; the existing Area column displays `npc_spawn.points[].map` (899/899 sampled points carry `map`, zero carry `area`). Resolve distinct non-empty/non-zero IDs from both fields in one parameterized read-only query:

```sql
SELECT entity_id, value_json #>> '{}'
  FROM public.v_field_provenance
 WHERE kind = 'zone' AND property = 'name'
   AND entity_id = ANY($1::text[]) AND jsonb_typeof(value_json) = 'string'
```

The zone detail query reads its heading from the same entity and property. The map key is used directly, with no translation. Unresolved cells keep their existing text. Of 414 listed rares, SQL found 33 with zone ID `0`, 40 with NULL/absent zone, none with empty-string zone, and two whose nonzero ID has no zone name. The sweep checked all 75 unlinked Details fallbacks. It also checked 512 unresolved Area cells for their original numeric text and no anchor. The hermetic test covers empty ID, ID `0`, missing name, and unresolvable/zero Area; the test failed on the original renderer and passed after the change. No sampled page emitted `/zones/0` or `/zones/` as a link.

## Live accuracy

`PORT=19321 bash scripts/verify_rares_zone_links.sh` exited 0 (`SUMMARY pass_count=16 fail_count=0`). It checked **126 detail pages** across 50 named zones, with at least one marked link on 72 pages. The rendered point-row count matched SQL on all 126. All **438/438** marked links had matching bracketed inner text in their destination `<h1>`, with **50/50** distinct targets returning HTTP 200 without redirects. On `/rares/100`, the Details Zone and all five original Area rows linked to `/zones/12` as `[Elwynn Forest]`.

Sample: 25 linked-detail records plus three fallback examples. The rightmost column counts links whose destination returned 200 and whose heading matched the link's inner name, including Area links.

| Rare ID | Details zone ID | Details cell text | HTML/SQL point rows | Linked Area rows | HTTP 200 + heading match / all links |
| --- | --- | --- | --- | --- | --- |
| 100 | 12 | [Elwynn Forest] | 5/5 | 5 | 6/6 |
| 1119 | 1 | [Dun Morogh] | 1/1 | 0 | 1/1 |
| 503 | 10 | [Duskwood] | 7/7 | 7 | 8/8 |
| 1037 | 11 | [Wetlands] | 1/1 | 1 | 2/2 |
| 10080 | 1176 | [Zul'Farrak] | 1/1 | 1 | 2/2 |
| 61 | 12 | [Elwynn Forest] | 8/8 | 8 | 9/9 |
| 1920 | 130 | [Silverpine Forest] | 1/1 | 1 | 2/2 |
| 14471 | 1377 | [Silithus] | 1/1 | 1 | 2/2 |
| 10821 | 139 | [Eastern Plaguelands] | 4/4 | 4 | 5/5 |
| 5808 | 14 | [Durotar] | 3/3 | 3 | 4/4 |
| 3535 | 141 | [Teldrassil] | 4/4 | 4 | 5/5 |
| 2172 | 148 | [Darkshore] | 1/1 | 1 | 2/2 |
| 4339 | 15 | [Dustwallow Marsh] | 1/1 | 1 | 2/2 |
| 3581 | 1519 | [Stormwind City] | 2/2 | 2 | 3/3 |
| 3586 | 1581 | [The Deadmines] | 1/1 | 1 | 2/2 |
| 9217 | 1583 | [Blackrock Spire] | 1/1 | 1 | 2/2 |
| 6118 | 16 | [Azshara] | 1/1 | 1 | 2/2 |
| 3253 | 17 | [The Barrens] | 1/1 | 1 | 2/2 |
| 10393 | 2017 | [Stratholme] | 1/1 | 1 | 2/2 |
| 3872 | 209 | [Shadowfang Keep] | 1/1 | 1 | 2/2 |
| 12237 | 2100 | [Maraudon] | 1/1 | 1 | 2/2 |
| 3056 | 215 | [Mulgore] | 3/3 | 3 | 4/4 |
| 14276 | 267 | [Hillsbrad Foothills] | 1/1 | 1 | 2/2 |
| 1837 | 28 | [Western Plaguelands] | 1/1 | 1 | 2/2 |
| 2744 | 3 | [Badlands] | 1/1 | 1 | 2/2 |
| 601 | 0 | Not recorded | 0/0 | 0 | 0/0 |
| 1063 | 0 | Not recorded | 1/1 | 0 | 0/0 |
| 8923 | 1585 | Not recorded | 1/1 | 0 | 0/0 |

## Browser and regression gates

- `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_rares_zone_links.sh`: exit 1, `PRE_FIX_SIGNATURE` (`marked_zone_links=0 raw_area_12_rows=5`). Production was probed with GET only; the candidate connected with PostgreSQL read-only options.
- The unchanged `scripts/verify_rares.sh` from the final base ran as `EXTERNAL_BASE=http://127.0.0.1:19321 bash scripts/verify_rares.sh` and returned `SUMMARY pass_count=15 fail_count=0`. Both browse routes returned 200; their totals matched SQL (414 overall, 5 in zone 12). Provenance drawers were unchanged and collapsed on `/rares/100` and `/rares/61`. Method M density passed on `/rares` (522 reading / 594 DOM) and `/rares/61` (180 reading / 341 DOM).
- Chromium Playwright, `isMobile: false`, 1440×900 and 390×844: at each size, Zone link 14px, five Area links 16px, document overflow 0px, both link types navigated to `/zones/12` with HTTP 200. JS-off SSR had six links, five point rows and 50 first-page browse rows. No page errors.
- Impeccable `(antipattern, selector)` comparison: `/rares/100` had 0 baseline, 0 candidate, and 0 new findings at each size. The additional `/rares` scan had 0→0 at 1440×900 and 1→1 at 390×844, with an empty set difference. All eight scans completed.
- Port guards refused 1023, 8123, and an occupied 19321. The candidate trap stopped its own preview; `ss -tln` showed no listeners in 19320–19329 after the passing run.

## Build and test outputs

`go build ./...` and `go vet ./...` exited 0. `templ generate` run from `head/` produced no extra diff on the second run. `git diff --check` exited 0. The doc-lint unittest run reported `Ran 9 tests` and `OK`.

```text
ok  	github.com/ianweedlun/notthott/head/internal/surfaces/layerindex	0.062s
ok  	github.com/ianweedlun/notthott/head/internal/surfaces/layerindex	0.050s
```

The two lines are respectively `go test -count=1 ./internal/surfaces/layerindex/...` with the read-only runtime DSN and with `NOTTHOTT_DSN=`.

`go test -count=1 ./...`: 51 packages passed, 4 had no tests, exit 0. Package output (module prefix omitted):

```text
ok  	cmd/notthott	0.049s
?   	cmd/oracle2load	[no test files]
?   	cmd/reprohash	[no test files]
ok  	internal/askengine	0.360s
ok  	internal/oracle2	3.027s
?   	internal/pipeline	[no test files]
ok  	internal/pipeline/blizzardapi	0.070s
ok  	internal/pipeline/breadthimport	1.829s
ok  	internal/pipeline/cjber	0.664s
ok  	internal/pipeline/client	1.108s
ok  	internal/pipeline/dungeon	0.656s
ok  	internal/pipeline/eglink	0.408s
ok  	internal/pipeline/faction	0.102s
ok  	internal/pipeline/foreverdb	8.907s
ok  	internal/pipeline/itemset	0.492s
ok  	internal/pipeline/oracle	0.506s
ok  	internal/pipeline/polestar	1.053s
ok  	internal/pipeline/questie	58.622s
ok  	internal/pipeline/racepetimport	1.284s
ok  	internal/pipeline/recipes	0.009s
ok  	internal/pipeline/reputation	0.082s
ok  	internal/pipeline/spell	1.628s
ok  	internal/pipeline/talentimport	0.700s
ok  	internal/pipeline/vendor	0.040s
ok  	internal/pipeline/zone	0.182s
ok  	internal/platform	0.123s
ok  	internal/render	0.103s
ok  	internal/semtest	0.010s
ok  	internal/surfaces/apiv1	0.294s
ok  	internal/surfaces/ask	0.203s
ok  	internal/surfaces/consumables	0.111s
ok  	internal/surfaces/corrections	0.067s
ok  	internal/surfaces/coverage	0.120s
ok  	internal/surfaces/debug	0.034s
ok  	internal/surfaces/diff	22.755s
ok  	internal/surfaces/dungeons	0.438s
ok  	internal/surfaces/embed	0.048s
ok  	internal/surfaces/events	0.047s
ok  	internal/surfaces/home	0.068s
ok  	internal/surfaces/itemsets	0.080s
ok  	internal/surfaces/layerindex	0.278s
ok  	internal/surfaces/models	0.163s
ok  	internal/surfaces/mounts	0.076s
ok  	internal/surfaces/pets	0.028s
ok  	internal/surfaces/races	0.050s
ok  	internal/surfaces/records	0.669s
ok  	internal/surfaces/releases	0.228s
ok  	internal/surfaces/reputation	0.019s
ok  	internal/surfaces/search	0.023s
ok  	internal/surfaces/talents	0.074s
ok  	internal/surfaces/titles	0.015s
ok  	internal/surfaces/travel	0.039s
ok  	internal/surfaces/whatsnew	2.525s
ok  	internal/surfaces/zones	0.110s
?   	static	[no test files]
```
