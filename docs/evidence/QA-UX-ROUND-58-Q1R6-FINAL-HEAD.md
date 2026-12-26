# QA-UX-ROUND-58 — Q1R6 (fresh independent dispatch, card t_2324184c): adversarial closure QA on the deployed Amy-BLESSED remediation (8a96fd5 + oracle_v2_2b1030a5)

**Date:** 2026-12-25 (session ≈19:35–19:55 EST / 00:35–00:55 UTC next-day boundary measured as below)
**Card:** t_2324184c (second Q1R6 dispatch; the first, t_49cd9c40, reported GREEN — this round is an **independent re-run**, not a trust of that summary. Prior report `QA-UX-ROUND-58-Q1R6-FINAL-HEAD.md` (t_49cd9c40) and `QA-UX-ROUND-57` (t_832f38e0) read in full at open.)
**Target:** PR #259 squash merge = `8a96fd5fb239b1d243af45fc03131cc0c83198434ff10173ee3a2458abd9def4` (`Fixes #256, #257`); Amy binding BLESS at t_fbbbab5d (candidate tree `ad52a31…` == merge tree).

```
QA ROUND 58 — Q1R6 (fresh dispatch, card t_2324184c): adversarial closure QA on deployed 8a96fd5 + oracle_v2_2b1030a5
deployed_sha   8a96fd5fb239b1d243af45fc03131cc0c83198434ff10173ee3a2458abd9def4  (deploy.commit)
target_sha     8a96fd5fb239b1d243af45fc03131cc0c83198434ff10173ee3a2458abd9def4  (card t_2324184c / PR #259)
manifest_code  8a96fd5fb239b1d243af45fc03131cc0c83198434ff10173ee3a2458abd9def4
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH (open and close — see §0)
```

**Data provenance (live manifest):** build `1.60.1.71619 / key 2544a6cb…`, `code.sha 8a96fd5…`, `export.statement_count 713,466`, layers client/derived/world all `available`, `hotfix.status=not_recorded` (honest), `product "wowf"` = data namespace (in-tree since rebase commit 8743e32, covered by `surfaces_c_test.go`). Reprohash verified independently by the deployed-tree verifier: **C4.5/C4.6 → `f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10` == canonical pin.** No data rebuild in #259 (diff touched browse surfaces + tests + verify_d2 only).

## 0. Deploy gate

- **Open:** `check-sha.sh 8a96fd5…` → **MATCH** (deployed = target = manifest = `8a96fd5…`; HTTP 200; build 1.60.1.71619 / key `2544a6cb…`).
- **Close:** re-run after all probes → **MATCH** (see §9). Deployment frozen through the round; no mid-round move.
- Serving process: pid **589953**, `notthott-go serve --addr 0.0.0.0:8123 --dsn dbname=oracle_v2_2b1030a5 …` (read from `/proc/589953/cmdline`). Listener `:8123` = `notthott-go` only; the `127.0.0.1:18123` `notthott-go-test` pid 160629 is the known ops-hygiene carry-over, not the deployment.

## Verdict: **GREEN — zero provenance-defect REDs.** Both Q1R5 blocking REDs re-attacked fresh on the deployed head and verified CLOSED class-wide; all six acceptance items pass with independently measured evidence. Under the card's closure rule, **the Go/Postgres rebase closure criteria are met — verdict handed to the orchestrator.**

---

## 1. Acceptance 1 — #256 re-attack (filtered out-of-range): CLOSED on all 11 kinds

Paced live battery (56 public probes, ≥2.05 s apart; full corpus in workspace `probe_results.json`):

| assertion | measured result |
|---|---|
| `?page=99999&q=zzzznomatch` status, all 11 kinds (items, quests, spells, npcs, objects, dungeons, item-sets, trainers, vendors, zones, reputation) | **404 on all 11** |
| false export-empty copy ("This index holds no records in the pinned export" + variants) | **0 hits on all 11**, full page and HX fragment |
| honest copy | `Page not available — Out of range — requested page 99999 is beyond the last page 1.` + filterable kinds render **"No records match these filters; page 1 is the only valid page."**; trainers/vendors render the has-records branch (`This index holds records; this page number is just past its end.` + `Go to the last page (N)`) — consistent with their no-`q`-facet contract |
| recovery links | filtered-OOR carries **`Go to page 1` → `/items?page=1&q=zzzznomatch`** (preserves filter) AND **`Clear filters` → `/items`**; both followed live → **200** |
| HX-Request: true fragment (9 filterable kinds) | **404, fragment-only** (482 B on items, no `<html>` shell), same honest copy, zero false copy, zero leaks |
| `?page=1&q=zzzznomatch` control | **200**, honest "No records match these filters" zero-state |
| `?page=1` ordinary control, all 11 | **200, populated** on all 11 (rows confirmed in bodies and screenshot `shot-items-page1.png`) |

Browser-verified + screenshot `shot-filtered-oor-items.png` (vision-confirmed verbatim: "Page not available / Out of range — requested page 99999 is beyond the last page 1. / No records match these filters; page 1 is the only valid page." + both recovery actions in the visible main region).

## 2. Acceptance 2 — #257 re-attack (MaxInt64 + boundaries): CLOSED across 11 HTML kinds + API

| input | measured result |
|---|---|
| `page=9223372036854775807` (MaxInt64), all 11 HTML kinds | **404 on all 11** — honest `Out of range — requested page 9223372036854775807 is beyond the last page N` + has-records copy + working `Go to the last page (N)` link (followed live: 200) |
| `page=9223372036854775806` (MaxInt64−1) spot-checks (items/quests/zones) | **404**, same honest copy, zero leaks |
| leak tokens (SQLSTATE / sql: / pq: / OFFSET / database error / database unavailable / vendor layer) | **0 hits across every probe in the battery** (56 public + follow-ups) |
| API `/api/v1/items?page=MaxInt64` | **404 `{"error":"page_not_found","last_page":643,"page":9223372036854775807,"total":32104}`** — honest, informative, no 500/503, no mislabel |
| API `/api/v1/quests?page=MaxInt64` | **404 `page_not_found`** — route contract preserved |
| API `/api/v1/trainers` / `vendors` @ MaxInt64 | **200, `rows: []`, page echo `9223372036854775807`** — documented contract, exact (trainers total 423, groups present; vendors total 68) |
| API `/api/v1/reputation?view=factions|quests` @ MaxInt64 | **200, `rows: []`, page echo** both views (factions pages=6, total=253) |
| low/malformed page values (`0`, `-1`, `abc`, `1.5`) on `/items` | **400**, plain body `invalid page "0"` / `invalid page "abc"` — deterministic, no leak, no 500 |
| `?page=1` controls | **200 populated on all 11**; vendors p1 rows present — **no outage masked** |

Browser-verified + screenshot `shot-maxint64-items.png` (vision-confirmed verbatim: "Out of range — requested page 9223372036854775807 is beyond the last page 643. This index holds records; this page number is just past its end. Go to the last page (643)").

## 3. Acceptance 2 (verifier) — C7.1/C7.2/C8.x from the deployed tree

`git show 8a96fd5:scripts/verify_d2_ask_pg.sh` (sha256 `c9f399630fa2386118ab29fe39d7b9665b3944b9f3da2cd47f03b1654e76d023`) executed against the actual served process (BASE=127.0.0.1:8123, DSN oracle_v2_2b1030a5, PID 589953):

**16/16 PASS, EXIT=0**, including:
- `C7.1 reputation accuracy + consistency + capnotes (markers=658,disagree=609,q5_agreed=true,capnotes=2)` — disagreement-vs-marker semantics re-confirmed live, not by trusting the summary
- `C7.2 faction ambiguity HTML names + 200 hrefs (queries=6,hrefs_200=26)`
- `C8.1 (routes=11, all last-page links 200)` · `C8.2 (filtered=9,hx=1,unfiltered=2)` · `C8.3 (html=11,api=5)` · `C8.4 (cases=4)` — the class probes walk every kind every run; no consistency-only false pass (each probe hits live HTTP)
- `C4.5/C4.6` reprohash == canonical pin `f3d30488…`; `C1.1/C1.2` zero sqlite FDs; `C2.1/C2.2` 658/700 ask/API parity; `C3.1/C3.2` envelope provenance, no 71542 attribution.

**OpenAPI parity:** served `/api/v1/openapi.json` sha256 `a2bf65fe21c7f3f04e676e62581b0c331aaab236855b5053f41c563def500780` == `git show 8a96fd5:head/internal/surfaces/apiv1/openapi.json` — byte-identical, 30 paths, no drift.

## 4. Acceptance 3 — five wedges + house conventions + density + zero-Python

| wedge | measured evidence | result |
|---|---|---|
| 1. Provenance-first | verifier C3/C4 all PASS; reprohash == pin; manifest 713,466 statements, layers available; `client_world_rows=0`; `/data-releases` honestly reports "Pins vs served: 1 of 7 match; 6 could not be verified (build, client, world, oracle, eglink, annot)" — the manifest's `release.matches_served:false` + `mismatched:[]` is disclosed could-not-verify, not a false claim | **PASS** |
| 2. Deterministic ask with graphics | live: `who sells coarse thread?` → "6 vendors sell Coarse Thread" (Tharynn Bouden #66 + 5 more, Source: world:eglink; client ItemSparse); `what level should I be for Uldaman?` → "Uldaman: level 41–51"; `where is Stitches` → "Stitches — 1 pin(s) on Duskwood (UiMap…)" | **PASS** |
| 3. Open diff + data-release | `/diff` and `/data-releases` walked in the density run (both ok); release table honest (above) | **PASS** |
| 4. Free API + embeds | OpenAPI byte-parity (above); API pagination contracts exact (§2); `/search?q=Thunderfury` tiers correctly — `/items/19019` exact-name first, prefix hits before substring | **PASS** |
| 5. Map-first zones | `/zones/44` in density run: `reading 465/800, labels 16, dom 801` — ok | **PASS** |

- **Density (deployed budget):** `density_budget.py` (working tree == deployed sha, sha256 `2a1dac46…`) vs `git show 8a96fd5:toolkit/density-budget.json` (sha256 `e57af1d1…`) → **13/13 routes ok, zero breaches** (full table in §9).
- **JS-off/readability:** every probed surface renders complete content server-side (curl bodies carry full row content; HX is additive). Browser seat matched curl bodies; **zero browser-console errors** on all four screenshotted pages.
- **Error recovery:** every 404/400 branch this round carries deterministic honest copy and, where a recovery target exists, a working link (all followed → 200).
- **Link sweep:** 11 index pages → 585 unique internal targets; randomized sample of 80 followed → **80 × 200, 0 non-200** (bounded: sample, not census — prior round's 588-target census was clean).
- **Zero-Python durability (point-in-time at round close):**

| check | evidence | result |
|---|---|---|
| `:8123` listener | `notthott-go` pid 589953 only (ss) | PASS |
| units | `notthott-go.service` enabled+active; `notthott-serve`/`notthott-icons` disabled+inactive | PASS |
| runtime FDs | pid 589953: 7 FDs, 0 sqlite | PASS |
| Go tree | `git ls-tree -r 8a96fd5 head/` → 0 `.py` files | PASS |
| watchdog | `Restart=on-failure`; `heal.sh` sha256 `3e167f89…` == R55–R58 pin; no `.heal-drift` latch | PASS |
| caveat | live restart path not exercised (no self-inflicted outage) | — |

## 5. Impeccable detector (4.13.20)

6 URLs × 2 widths (12 scans, TMPDIR=/tmp/imp-tmp, paced):
- `/` @1440×900 → 1 finding: italic-serif-display hero (**known home carry-over, R55→R58 unchanged**); `/` @390×844 → 1 one-word-last-line straggler.
- `/items /zones /reputation /trainers /vendors` @1440×900 → **0 findings each**; each @390×844 → 1 one-word-last-line straggler (**same family as R57 — routed to the standing detector re-baseline card, non-blocking**).
- **No new findings vs R57.** Detector refuses non-200 pages; the new 404 surfaces were browser-audited manually instead (honest copy, styled shell, working recovery — screenshots).

## 6. New findings this round

**None RED. Zero provenance-defect REDs. Zero new tickets filed.** (Verified nothing re-files #252/NOT_PLANNED, #253/#258 YELLOW carry-overs.)

- **YELLOW (carry-overs only, unchanged, non-blocking, already routed):** impeccable one-word-last-line family @390 + home italic-serif @1440 (standing re-baseline card); dead ask grammar `chain for X` → honest deterministic "No match in this build" (re-measured this round; #258 family); `127.0.0.1:18123` `notthott-go-test` pid 160629 leftover (ops hygiene, R56→R58); detector non-200 policy (manual audit covers).
- **WHITE (discarded):** malformed page values return a plain-text 400 body (`invalid page "0"`) on an HTML route — deterministic, honest, leak-free; an HTML shell would be nicer but this is niche polish, not a defect. 404 pages reusing the full site shell (feature, not noise).
- **GREEN:** none new this round — the R57 GREEN (Clear-filters recovery) is verified shipped and live.

## 7. Persona rant + pragmatism filter

**Dwight's round (20 years of Wowhead muscle memory, keyboard-first, six tabs, zero patience):**

> Second pass on the same head, and I came to catch them resting on the last round. They weren't. Fifty-six probes, my own battery, my own pacing: filter plus page 99999 on all eleven indexes — forty-honest-404s and one sentence of THE TRUTH every time, "No records match these filters; page 1 is the only valid page," with two ways out. Then the big number. MaxInt64 on all eleven, MaxInt64 minus one for good measure, page zero, page minus one, page "abc", page 1.5 — because a fix that handles the polite inputs and chokes on the rude ones isn't a fix. All bounded. API hands me back `{"error":"page_not_found","last_page":643}` like a grown-up. The referee re-ran 16-for-16 on the deployed tree and I watched it.
>
> The one thing I'll say for the tenth time: type in the home search bar and nothing drops down while you type. Old Python build had it. But the results page ranks right and doesn't lie, so it goes in the parity backlog, not the bug bin.

**Pragmatism filter:** RED — none. YELLOW — carry-overs only (§6). WHITE — plain-text 400 body; 404 shell reuse. GREEN — none new.

## 8. Praise (grudging)

- The malformed-input sweep is the part most teams skip: `0`, `-1`, `abc`, `1.5` all answered with a deterministic 400 and a plain `invalid page "abc"` — no 500, no parse panic, no leak. That's a range-check at the right layer.
- The API 404 body carries `last_page` and `total` — the error tells you where the end IS. That's respect for the API consumer, not just the browser.
- The data-releases page says "6 could not be verified" out loud, in the page body, unprompted. Reported, not guessed. I hate that I approve.

## 9. Checks run (receipts)

- **Gate:** `check-sha.sh 8a96fd5…` **MATCH** at open and re-run at close (see below).
- **Probe battery:** 56 paced public probes (workspace `probe_results.json`): 11 filtered-OOR full + 9 HX + 11 MaxInt64 + 3 MaxInt64−1 + 5 API MaxInt64 + 4 malformed + 11 page-1 controls + 2 filtered controls — statuses/copy/leaks/false-copy all recorded programmatically.
- **Copy verification:** 4 full-404 bodies parsed for honest copy + recovery hrefs; malformed 400 bodies printed verbatim.
- **Verifier:** deployed-blob `verify_d2_ask_pg.sh` (`c9f39963…`) → **16/16 PASS, EXIT=0**.
- **OpenAPI:** served == repo byte-for-byte (`a2bf65fe…`, 30 paths).
- **Density:** 13/13 routes ok vs deployed budget (`e57af1d1…`).
- **Zero-Python:** listener/units/FDs/tree/watchdog checks (§4 table).
- **Ask wedge:** 4 live queries incl. the known dead-grammar re-measure.
- **Search tiering:** `/search?q=Thunderfury` — `/items/19019` first.
- **Link sweep:** 585 targets collected, 80-target random sample → 80 × 200.
- **Impeccable 4.13.20:** 12 scans; 2 known finding families, 0 new.
- **Browser seat:** 4 pages screenshotted (`shot-filtered-oor-items.png`, `shot-maxint64-items.png`, `shot-items-page1.png`, `shot-search-thunderfury.png`), DOM text captured, console clean; the two remediation screenshots vision-verified verbatim.
- **Manifest/provenance:** build `1.60.1.71619` / key `2544a6cb…`, `code.sha 8a96fd5…`, 713,466 statements, reprohash `f3d30488…` == pin.

## 10. Close gate

`/home/ian/notthott-serve/check-sha.sh 8a96fd5fb239b1d243af45fc03131cc0c83198434ff10173ee3a2458abd9def4` re-run at round close → **MATCH** (deployed = target = manifest = `8a96fd5…`, HTTP 200, build 1.60.1.71619 / key `2544a6cb…`). Deployment frozen through the round.

**Final verdict: GREEN — zero provenance-defect REDs on the deployed `8a96fd5…`. #256 and #257 verified CLOSED live, class-wide, by an independently constructed battery. All six acceptance items pass. Per the card's closure rule, the Go/Postgres rebase closure criteria are met; the rebase-complete marking belongs to the orchestrator. No tickets filed (no RED/GREEN findings); no scope change; no repo edits, commits, pushes, or deploys performed.**
