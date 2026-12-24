# Notthott — Project Plan

**Status:** phase 4 vertical slice complete for private/local work; P0/P1/P2 tooling implemented and closed with an evidence inventory; validation run 04 executed against a fresh re-export with no `--accept`: 100 entities/210 checks, 210 match / 0 mismatch / 0 unaccepted, 210/210 provenance, 4 sources, exit 0. Run 03 was the prior clean 64/97 baseline; run 01/02 are historical; the spell 87 mismatch was a WotLK 3.3.5a vs WoW Forever 1.60.1 version mismatch in the expectation, not an export defect. The legal-gate structure was removed by owner decision 2026-12-22 (`docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`); launch decisions rest with the owner.
**Last updated:** 2026-12-22
**Owner:** IanWeedlun / Notthott  
**Scope:** WoW: Forever only. No Retail/Classic mixing.

## 1. Goal

Build an open-source, Wowhead-like Forever database/reference product that is honest about provenance and coverage. It uses Blizzard game data and official sources as oracles, with community data as annotations/leads. It cannot perfectly replace Wowhead and must not claim perfect completeness.

The public product is a free, noncommercial display layer and API. The open core is a toolkit for research, theorycrafting, and contributing. Blizzard-derived data are display-only until legal review/permission. Client art is optional display-only under the owner’s recorded risk acceptance, kept outside repo/build/source distributions; no asset pack/downloads. Code and community annotations can be openly licensed.

**Launch wedge:** a narrow, useful vertical slice on the current Forever build — item/spell search and detail with build/locale/hotfix status, field-level provenance, and a structured correction flow. No freeform guides, comments, bulk downloads, or asset packs at launch.

## 2. Current anchor

- Product/branch: WoW Forever (`wowf`)
- Current build: `1.60.1.71542` (CDN spike, enUS)
- PTR: `1.60.2` — separate; do not mix with live `1.60.1`
- Level cap: 60; Hardcore/Legacy metadata
- Locale: `enUS` at launch
- Spike tool: `forever-db` v0.2.0
- Spike data: private research output, not a redistribution package
- Legal: phase 3 research complete 2026-12-21; the gate structure was removed by owner decision 2026-12-22 (see `docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`)

## 3. What the CDN spike proved

CDN export of `1.60.1.71542` with `forever-db` v0.2.0:

- 23.23 s; 141 MB SQLite; 1,161 tables; 1,980,985 base rows
- 4,656 skipped rows (0.23%), concentrated in spell/effect tables
- 0 hotfixes applied (`dbcache_status=missing`)
- `Item` 32,013 / `ItemSparse` 19,407
- `Spell` 32,566 / `SpellName` 32,569
- All `ItemSparse` rows have an `Item` row; all `Spell` rows have a `SpellName` row
- 12,606 `Item` rows lack an `ItemSparse` row, mostly class 4 consumables/non-sparse objects
- `QuestV2` is only 6,635 ID/flags rows, not quest text/objectives
- Full report: `../wow-kb/notthott-spike-report.md` (outside this repo; keep the report linked in the project wiki/notes)

**Conclusion:** CDN extraction is reproducible and fast; it proves build extraction, not hotfix-aware indexing. The hotfix path needs a local install and `DBCache.bin`.

## 4. Local hotfix spike

**Status (2026-12-21): complete.** Install finished 17:49:45 EST; `DBCache.bin` applied; 0 errors.

- Build-only export: 8.28 s, 147,804,160 bytes, 1,161 tables, 1,991,540 data rows,
  4,656 skipped (4 missing keys), 71 client keys added.
- Hotfix export: 8.87 s, 156,938,240 bytes, 2,007,670 data rows (+16,130),
  46,826 upserts / 13,315 deletes / 37,493 reverts / 0 errors; 172,532 `_hotfixes` entries
  (74,898 ignored).
- ID reconciliation: 11,878 upserts are new IDs, 5 deletes actually remove rows
  (`SpellAuraOptions` −4, `SpellAuraRestrictions` −1), and 196 shared rows / 243 cells
  are modified across 15 tables. Most deletes/reverts target IDs absent from this build
  and are historical no-ops.
- Skipped rows: 4,656 → 595 (**4,061 recovered, 87.2%**); 595 remain behind 2 missing keys.
- Manifest: `/home/ian/wow-kb/notthott-local-spike-manifest.md`. Spike DBs stay private.

Next: schema/toolkit spike (phase 2) — done 2026-12-21; see §4b.

## 4b. Schema/toolkit spike (phase 2)

**Status: complete.** `toolkit/` implements the read-only schema, gap registry (13),
manifest, CLI/SDK surface, and OpenAPI stub; 13/13 tests pass; run against the private
hotfix export. Report: `/home/ian/wow-kb/notthott-schema-toolkit-spike.md`.

- Canonical item/spell records with `availability`, explicit `missing`, per-field
  provenance, and gap IDs; api/world layers are `not_wired`.
- Real runs: item 25 partial (empty description), item 17 partial
  (`item_sparse_missing`), spell 1 partial (`spell_text_missing`); manifest data rows
  2,007,670, hotfix entries 172,532, skipped 595, gaps 13.
- No bulk/export command; a manifest without a summary is explicit (`null` + note).
- Open design issue: strict availability marks item 25 partial for an empty optional
  description; phase 4 should define core vs optional fields.
- Tool limitation: v0.2.0 still lacks per-table skipped/change reports.

## 5. Data layers and schema direction

Keep these separate; never silently override one layer with another:

- `client`: pinned client DB2/hotfix data; exact for what the client stores, not the whole game.
- `api`: Blizzard API/official news/patch notes/Blue Tracker; oracle for official intent/context.
- `world`: Questie/addon/world data for gaps such as quest text/objectives/NPC positions; labeled non-client.
- `derived`: schema, checks, manifests, community annotations/annotation metadata.

Field-level provenance: source type, citation/URL, build/namespace, retrieval time, status, confidence. Missing fields return explicit `not available`, `stale`, or `conflicting`; do not invent data.

Toolkit default: Python SDK + CLI + REST/OpenAPI + versioned schema; Docker/self-host docs. Exports cover community annotations/manifests/schema, not bulk Blizzard data.

## 6. Public display layer

Read-only, noncommercial display for the pinned build:

- Pages: item/spell search + detail; build/locale/hotfix banner; source/provenance panel; structured correction flow.
- API: read-only `/v1`, OpenAPI, rate limits; no bulk export.
- Corrections: structured report, audit log, human review; no direct production writes; contributors cannot override oracle fields.
- No ads, premium features, or paywalled core. Optional donations/grants later; no donation interstitials for API-dependent features.
- No asset pack, downloadable Blizzard dataset, or bulk client-data export at launch.
- Open code and community annotations; Blizzard data display-only. Client art optional under owner risk acceptance outside repo/build/source; no textures/models/asset pack/downloads.
- Independent fan project; no implied Blizzard/Wowhead endorsement. Check name/domain/trademark risk.

**Display rules:** every page shows build/locale/hotfix status; field-level source/status; explicit `not available`/`stale`/`conflicting`; no fake completeness; no Wowhead-replacement claim.

## 7. Legal/rights position

**Governing terms (accessed 2026-12-21):**

- **Blizzard EULA**, last revised 2024-03-21: use is licensed, not sold. Blizzard owns all right, title, and interest in the platform, including virtual content, all data and communications generated by or through it, and software. The license is limited, revocable, non-sublicensable, and non-exclusive, for personal and non-commercial entertainment only; rights may not be transferred. It prohibits unauthorized processes/software that intercept, collect, read, or "mine" information generated or stored by the platform.
- **Blizzard Legal FAQ** (undated): a personal, non-exclusive, non-transferable, non-assignable license to use and display **one copy** of downloaded material **for home, noncommercial and personal use only**, with notices retained. No sublicensing/assignment/transfer; no alteration, disassembly, decompilation, reverse engineering, or modification. Revocable at any time. No hacks/cheats; no emulated/rogue servers; no merch or adaptations; patches/demos may be mirrored noncommercially if unaltered and complete; domain names containing product names are not condoned; no translations; no unsolicited submissions.
- **Wowhead FAQ** (undated): "We certainly are! Wowhead is part of the official fansite program." This is a self-attestation, not a license or published terms. The historical Blizzard Fan Site Program was revamped in 2011; current terms/application process were not located.
- **Blizzard Developer API Terms of Use**, last updated 2019-10-01: a limited, revocable, non-exclusive, non-assignable, non-sublicensable, non-transferable license for registered Applications to use the APIs and distribute Data to end users for personal use. No premium/charges, monetization/marketing, selling/licensing data, physical-product integration, or data mining outside the API. 36,000 calls/hour; 30-day maximum TTL; data must be dynamically available; delete all copies on termination. Attribution required; Blizzard is the source but does not endorse the app; no Blizzard trademark in the title/URL; privacy policy and breach notice required. Revocable/suspendable.
- **Blizzard Anti-Cheating Agreement**, last updated 2016-02-03: defines unauthorized third-party programs that intercept, mine, or collect information; supports EULA enforcement.
- **Blizzard Website Terms of Use:** separate from the EULA; not yet collected. Do not conflate.

**What this means.** The FAQ is the only document that speaks to a public fansite, and its limits are explicit: one copy, home, noncommercial, personal, no alteration. A public item/spell search/detail site that normalizes client DB2/hotfix rows into a queryable index is not clearly one home copy, and derived/indexed records are alterations. The EULA separately gives Blizzard ownership of the data and grants only a personal, non-commercial license. So **public display of client-derived data is unresolved, not established.** The plan's earlier phrasing — that the FAQ "supports a noncommercial, fansite-style public display layer" — should be read as personal/home use only until a written permission/fansite agreement or other clear basis exists. Wowhead's status is a precedent, not permission.

**Separate paths.** The Developer API is a distinct, narrower license for registered apps; it may cover official API data for personal-use end users, but it is not a backdoor to the client DB2 spike and does not obviously cover a bulk/derived database. Official news/patch notes are copyrighted text; short attributed quotes for context are the default, not bulk reproduction. Community annotations can be openly licensed only with a contributor agreement; they never override oracles.

**Conclusion.** The legal-gate structure was removed by owner decision on 2026-12-22 (`docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`); launch decisions rest with the owner. The factual research is retained as reference: matrix at `/home/ian/wow-kb/notthott-legal-rights-matrix.md`; §7 records that no located document grants public-display rights over client-derived data.

Open legal items: public-display basis for client data; art/icon policy; API distribution; name/domain/trademark; annotation/code license; self-host/data boundary; written permission if needed. Keep a legal/rights matrix per asset type and record terms version/date/permission.

## 8. Plan phases

0. **Durable plan/legal matrix** — this commit; record scope, build, legal matrix, launch wedge.
1. **Local install/DBCache hotfix spike — done 2026-12-21** (see §4 and the manifest).
2. **Schema/toolkit spike — done 2026-12-21** (see §4b, `toolkit/`, spike report).
3. **Legal research — complete 2026-12-21.** Asset-by-asset matrix at `/home/ian/wow-kb/notthott-legal-rights-matrix.md`. The gate structure was later removed by owner decision 2026-12-22 (`docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`); launch decisions rest with the owner.
4. **Vertical slice — implemented 2026-12-21** (`docs/evidence/VERTICAL-SLICE.md`; `toolkit/notthott/server.py`,
   `notthott serve`: capped search, detail pages, banner, provenance, correction intake/audit,
   review queue; 20 original tests). P0 added OpenAPI parity/negative tests, spell/not-found
   detail tests, review validation, and `serve --help`/exit-code checks. P1 added the self-host
   runbook, clean-install packaging smoke + CI, stale/conflict merging with a source-adapter seam,
   structured redacted access logs, per-route rate limits, and data-boundary checks/CI. P2 added
   the 50–100 entity harness, benchmark/load tooling, an optional FTS5 trigram search sidecar,
   phase 5 checklist/scorecard templates, a real-export run log, and this plan update.
   Remaining: a real upgrade from a new build/locale and production self-host/SLA
   data. Run 01/02 are historical; run
   03 is the prior clean 97/97 baseline; run 04 is the clean 100/210 result. No public deployment.
5. **Validate/launch** — 50–100 known entities against official sources; measure provenance coverage, uptime, correction turnaround, self-host; announce known gaps; parity scorecard later, not a launch excuse.

## 9. Open decisions

- **[RULED — inline, PLAN.md:144]** **Launch wedge:** decided — items/spells only for the vertical slice; NPC/quest reference later.
- **[OPEN (as of 2026-12-23)]** **Public-display basis:** unresolved. Need written Blizzard permission/fansite agreement, or a different data strategy (registered API-only or original/user-generated only). This is the critical path.
- **[OPEN (as of 2026-12-23)]** **API auth/rate limits and public API terms:** public API blocked. Any API must be a registered, compliant Application under the 2019-10-01 ToU: 36,000 calls/hour, 30-day maximum TTL, dynamic data, no premium/charges/monetization, privacy policy, breach notice, attribution, no Blizzard trademark in title/URL.
- **[OPEN (as of 2026-12-23)]** **Annotation license:** CC BY 4.0 proposed; contributor agreement required; annotations never override oracles. Not settled.
- **[RULED — inline 2026-12-22, PLAN.md:148; PLAN.md:256]** **Code license:** decided 2026-12-22 — **AGPL-3.0** (owner). Rationale on record: people may improve the code and run their own copy, but must not keep their changes to themselves (AGPL §13 network source obligation). `LICENSE` stays AGPL-3.0; `toolkit/pyproject.toml` declares `AGPL-3.0-only`; MIT/Apache-2.0 is no longer proposed. World-layer data keeps its own attribution in `THIRD_PARTY-NOTICES.md`; the code license does not relicence Blizzard client data or client art.
- **[OPEN (as of 2026-12-23)]** **Donation policy and self-host data boundary:** no monetization tied to data; donations later only with review. Self-host code/schema; data only under a separate license/permission; no bulk export.
- **[OPEN (as of 2026-12-23)]** **Art/icon policy:** optional icons/screenshots under owner risk acceptance; outside repo/build/source; no asset pack/downloads; text-only fallback.
- **[RULED — name kept, PLAN.md:256; clearance and domain check still OPEN]** **Name/domain/trademark:** "Notthott" is in use by the owner's other projects; clearance search and domain check required; avoid Blizzard marks in title/URL; non-endorsement disclaimer.
- **[OPEN (as of 2026-12-23)]** **Data strategy:** choose (a) written permission for client data, (b) registered API-only, or (c) original/user-generated only; no silent mixing.

## 10. Legal gate — removed by owner decision (2026-12-22)

The G1–G8 gate structure and go/no-go verdicts were removed by owner decision; see `docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`. Launch decisions rest with the owner. The factual rights research remains in §7 and in the working matrix at `/home/ian/wow-kb/notthott-legal-rights-matrix.md` (re-checked 2026-12-22: unchanged; no public-display right located).

## 11. New-session goal

Copy into a new session:

> Make Notthott reproducible and shippable without pretending completeness. The local install/DBCache hotfix spike and schema/toolkit spike are done; the legal-gate structure was removed by owner decision (see `docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`), with launch decisions resting with the owner. Drive `PLAN.md` from the phase 4 vertical slice in order. One phase per session unless the user asks for more; finish by updating `PLAN.md`/`GOAL.md` and committing. Do not publish bulk Blizzard data or an asset pack. Definition of done: a manifest with build/locale/hotfix/tool/definitions, tested hotfix upserts/deletes/reverts, a schema/toolkit spike with the item 25 empty-vs-NULL fix, a legal/rights matrix with a go/no-go, and a vertical-slice spec with acceptance criteria and backlog.

**Guardrails:** no fake completeness; no bulk client data/asset packs; data display-only; art optional under owner risk acceptance outside repo/build/source; spike before public site; community annotations never override oracles; stop and ask when scope/legal/version is unclear.

## 12. Phase 4 completion record (2026-12-21)

| Work | Status | Evidence |
|---|---|---|
| P0 OpenAPI surface | Done | `toolkit/openapi.yaml` exposes only `/api/v1/items/{itemId}`, `/api/v1/spells/{spellId}`, `/api/v1/search`, `/api/v1/manifest`; 400/404/503 documented (429 on search); old root paths removed |
| P0 contract parity | Done | `tests/test_openapi_contract.py`: exact paths, schemas, search cap, 400/404/429/503 real responses |
| P0 negative/validation | Done | `/api/v1/export`, `/bulk`, `/assets/*` 404; `limit=0`, missing/blank `q`, non-integer limit 400; no-op corrections 400; spell/not-found detail pages; review status/nonexistent validation; `serve --help` and exit 0/2/3 |
| P1 self-host/packaging | Done | `docs/evidence/SELF-HOST.md`; `scripts/smoke_install.sh`; `.github/workflows/ci.yml`; clean venv install + console script + serve smoke passed |
| P1 stale/conflict/observability | Done | `notthott/sources.py` adapter seam + `merge_records`; optional `--secondary-db`; JSONL access logs (path only, no query/body) with latency/status; per-route rate limits and 429/`Retry-After`; data-boundary tests |
| P2 validation/launch | Done (tooling); runs 01–04 executed | `toolkit/validation/` harness (50–100 entities, provenance coverage, expected-source coverage, mismatch report, `--accept` with reasons, exit 0/1/2), benchmark, load test, template, checklist, scorecard; optional FTS5 trigram sidecar; real-export run log; run 01 `expected.run01.csv` (64 entities/97 checks), report/mismatches, `VALIDATION-RUN-01.md`, `scorecard-run01.md`; run 02 re-run with `spell:87:name` accepted (96 match/1 accepted/0 unaccepted, exit 0; historical — the acceptance was based on a WotLK/Forever version mismatch in the expectation, not an export defect); run 03 against a fresh re-export with a corrected expectation/source and no `--accept` (97 match/0 mismatch/0 unaccepted, 97/97 provenance, 3 sources, exit 0), plus `expected.run03.csv`; `PHASE5-MEASUREMENTS-01.md` (429, redaction, correction turnaround, backup/restore, upgrade fixture, self-host timing); `scorecard-run03.md` (run 01/02 remain historical), `expected.run04.csv` (210 rows / 100 entities), run 04 no-`--accept` result (210 match / 0 mismatch / 210/210 provenance, 4 sources, exit 0), `VALIDATION-RUN-04.md` / `scorecard-run04.md`, `FIELD-SOURCE-MATRIX.md` (8 item-quality and 15 spell-subtext exclusions documented), `PLAN.md` updated |
| Commit | Done in this run | P0/P1/P2 changes committed and pushed to `origin/main`; follow-up commit records this run |

**Verification:** `python -m unittest discover -s tests` passes 89/89 with test extras in a clean venv (78/78 before the ask-engine session tests; +8 for `test_ask.py` follow-up/correction/ambiguity coverage and +3 for the search-merge tests; 2 tests skip without the `test` extras because PyYAML/jsonschema are not installed in the system Python); `bash scripts/smoke_install.sh` passes from a clean venv and exercises the FTS sidecar; `notthott serve --help` exits 0 and CLI exit codes are 0/2/3 as required. Real-export evidence: 1.60.1.71542 (156,938,240 bytes), LIKE search p50 6.110 ms vs FTS5 0.184 ms, load p50 237.5 → 221.3 ms with 0 errors; live 429/redaction/correction/backup/upgrade/self-host measurements are in `toolkit/validation/PHASE5-MEASUREMENTS-01.md`.

## 13. Phase 5 validation/launch readiness

- `toolkit/validation/harness.py` validates 50–100 entities against expected values read from external sources, requires per-row `source`/`url`/`retrieved_at`, rejects client-export provenance, reports export provenance and expected-source coverage, and exits 0/1/2. `--accept kind:id:field=reason` explicitly accepts one known failing check with a non-empty reason; the acceptance is recorded in the report and mismatch CSV, and an unknown key or missing reason exits 2 so it cannot silently clear a finding.
- Run 04 (`VALIDATION-RUN-04.md`) expands the slice to 100 entities / 210 checks: 33 item names + 33 item levels + 25 item qualities, and 67 spell names + 52 spell subtexts. It uses the same fresh re-export, no `--accept`, and passes 210/210 match / 0 mismatch / 210/210 provenance / 4 sources, exit 0. The 8 item-quality and 15 spell-subtext exclusions are documented in `FIELD-SOURCE-MATRIX.md`; item 44 quality was corrected from `Common` to `Poor` after the page check (export not edited). See `VALIDATION-RUN-04.md`, `scorecard-run04.md`, and `FIELD-SOURCE-MATRIX.md`.
- Run 01 (`VALIDATION-RUN-01.md`) executes a real 64-entity / 97-check slice against the 1.60.1.71542 export: 96 match / 1 mismatch; 97/97 export provenance; 97/97 external expected rows across 2 sources (Wowhead 88, Warcraft Wiki 9). The one mismatch is spell 87: export `Windwalk` vs expected `Automation Mechanic Immunity`; the expected row was WotLK 3.3.5a data for a Forever 1.60.1 build, not an export defect. Exit 1 is the harness correctly reporting a finding. Run 02 re-runs the same slice with an explicit `--accept "spell:87:name=<reason>"`: 96 match / 1 accepted / 0 unaccepted, 97/97 export provenance, exit 0; the acceptance is in `validation-report-run02.json` and `mismatches-run02.csv`, and neither the expected CSV nor the export was edited. Run 02 is historical/superseded. Run 03 re-exports from the local install/DBCache (8.56 s, same manifest counters/build key; spell 87 `Windwalk` with 50%/25% effects) and uses `expected.run03.csv`, which changes only that row to a Forever source; with no `--accept` it passes 97/97 match / 0 mismatch / 97/97 provenance / 3 sources, exit 0. See `VALIDATION-RUN-03.md` and `scorecard-run03.md`.
- `toolkit/validation/benchmark.py` and `loadtest.py` measure detail/capped search latency and load the read-only routes without bulk behavior; the load test checks `/api/v1/export` remains 404. Both support `--fts-db` / `serve --fts-db` for an optional trigram sidecar.
- The optional FTS5 sidecar (`notthott search-index` + `serve --fts-db`) builds a read-only `id`/`name` index; the export stays untouched, and a missing/unreadable sidecar returns 503 instead of stale search results. Real 1.60.1.71542 evidence is in `toolkit/validation/RUN-LOG-real-export.md` (search p50 6.110 → 0.184 ms; load p50 237.5 → 221.3 ms, 0 errors).
- `toolkit/validation/PHASE5-CHECKLIST.md` is updated with run 01/02 historical, run 03 clean 97/97, run 04 clean 100/210, and the live measurements; `scorecard-run04.md` and `FIELD-SOURCE-MATRIX.md` are filled; `scorecard-run01.md`/`scorecard-run02.md` are historical. Remaining: production self-host/SLA numbers. The upgrade dry-run is done (2026-12-22): build-only CDN `1.60.1.71542` vs build-only CDN `1.60.2.71567` (different build key), 1,160 common tables, 142 changed, +11,707 / −95,958 / ~1,538 rows (2,511 cells), arithmetic reconciles (95,958 − 11,707 + 72 = 84,323), hotfixes 94,580 → 0, `SpellCastTimes` absent from the new export (`no_definition`, definitions lag), an independent SQL recount matched the tool on 5 tables, and the derived PTR harness run is 100 entities / 643 checks at exit 0 — see `UPGRADE-DIFF-02-PTR.md` and `VALIDATION-RUN-PTR-1.60.2.md`; re-export reproducibility stays in `UPGRADE-DIFF-01.md`. The uptime/incident plan is prepared in `docs/evidence/SELF-HOST.md` §9 (data still TBD).
- `toolkit/validation/PHASE5-CLOSURE.md` inventories P0/P1/P2, records 67/67 full-suite and 27/27 focused verification, the clean smoke, CLI 0/2/3, harness exit paths, findings accounting (historical WotLK/Forever spell 87 source mismatch; run 03 clean 97/97; run 04 clean 100/210 with the item 44 quality correction), and the remaining/blocked launch gates; closure commit `4458147` plus `c285968` and `91955ca`.
- Launch decisions rest with the owner (`docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`). The factual rights research remains in §7 as reference.
- **Site design + API surface (2026-12-22, commits `9b9936e`/`47f36e7`):** read-only CORS on `/api/v1/*` GETs (preflight 204, nothing on HTML paths; 2 tests); a deterministic `GET /api/v1/ask?q=…` route wrapping the unchanged `ask.py` engine (stateless single-turn, `session_mode` in the response; OpenAPI + contract tests); and search ranking exact ID > exact name > prefix > substring (stable ID within tier, `test_search_rank.py`; the FTS sidecar path deliberately diverges, commented in `server.py`). Full suite: 103 tests in the plain venv (8 contract/data-boundary skips without extras), 117 with test extras, 0 skipped. Design language is locked in the `notthott` skill (`references/site-design.md`): ask-forward dark identity, dual-mode omnibar wired live to `/api/v1/search` and `/api/v1/ask`, item + spell detail page patterns (per-field provenance rows, partial/empty states, correction flow), `npx impeccable detect` clean on all three sketch pages. `sketches/` stays untracked as the exploration area.

## 14. Ask-engine spike (complete for the private spike)

**Status:** Complete 2026-12-22 (run 02b: parser gaps closed). `docs/evidence/ASK-ENGINE-SPIKE-SPEC.md` defines `item.fact`, `spell.fact`, and `compare.items`; `toolkit/notthott/ask.py` provides a deterministic rule-based prototype with short-session state (follow-ups reuse the last entity, corrections update the session, ambiguity does not commit, compare pairs are stored, mixed/spell compares clarify explicitly) plus a bounded typo fallback (banded Levenshtein ≤2, unique re-resolved candidate, ties ambiguous) and a trailing-field leading-entity split that only fires after a literal miss; `toolkit/tests/test_ask.py` covers 28 cases including 9 new fallback/ambiguity/precedence/per-database-index cases and export-immutability on correction; `toolkit/validation/ask-eval-02.csv` is a real 90-query set generated from raw SQL (not via `schema`/`ask`), with 24 rows added for typo, synonym, word-order, multi-entity, and unknown-term cases, and it covers known-item, ambiguous, missing-data, empty-text, not-found, comparison, deferred spell-compare, and 15 session turns. `toolkit/validation/run_ask_eval.py` runs it with the same-query search baseline and writes `ask-eval-report-02.json`; run 02 was **85/90 passed, 5 failed** (two documented parser gaps) and run 02b on the same untouched CSV is **90/90 passed, 0 failed, exit 0**, with 0 parse failures, 0 false answers, 0 unreported gaps, 19 clarification-useful rows, ask p50 ≈0.16 ms / p95 ≈70–180 / max ≈130–210 ms vs search p50 ≈13–19 ms / p95 ≈38–58 ms and 2.30 vs 1.0 estimated turns (207); the p95 is the one-time name-index build plus a banded scan on the first fallback row, while ID/LIKE turns stay sub-millisecond. Search findings after the merge fix: 46/57 direct terms (11 misses = 4 true negatives + 3 unknown terms + 4 typo rows), 5/5 ambiguous candidate sets, 11/14 compare parts (2 missing-side compares + the three-way row); exact IDs and item/spell crowding are fixed in `search_merge.py`, with 3 new tests. See `ASK-EVAL-RUN-02.md` for the fix rules, per-row paths, and limits; the custom-vs-reuse decision and the run 02b decision record (options, pick, guards, accepted cost) are in `docs/evidence/ASK-DECISION-MEMO.md`. Full suite passes 88/88 here (2 skipped) and 89/89 with test extras in a clean venv; run 01 is 16/16 with `ASK-EVAL-RUN-01.md`. Public art is separately tracked in `ART-AND-TAKEDOWN-POLICY.md` and `docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md`.

**Next:** phase 5 launch readiness; the ask parser gaps are closed, so any further query-type expansion (ranks/builds, spell compare, NPC/quest) should re-run the 90-row set first and extend it with new rows rather than loosen the existing expectations. Run 04 already covers 100 entities/210 checks; the upgrade dry-run from a new build/locale is done (build-only `1.60.1.71542` → `1.60.2.71567`, see `UPGRADE-DIFF-02-PTR.md`; a full binary diff of the next build remains), production self-host/SLA numbers remain, and the rights matrix re-check was completed 2026-12-22. Ask is at 90/90 with no known gaps. No LLM/freeform generation; no bulk/export paths; art remains outside repo/build/source distributions.

**Guardrails:** deterministic only; explicit gaps; no silent entity guessing; no bulk export; keep spike DB private; launch decisions rest with the owner.

## 15. World-layer decision + sprint plan (2026-12-22)

### World layer: QuestieDB Forever flavor (owner decision)

- **Chosen:** `github.com/Questie/QuestieDB` — its `data/Forever` flavor is the only community dataset on the 1.60.x line (quests, NPCs, items, objects, spawns, quest relations, trace-derived corrections). Its docs target DBC `1.60.1.69893` / UI `1.60.1.69913`; our export is `1.60.1.71542` — same patch line, different build. The world layer must carry that pin mismatch visibly (provenance, not a hidden assumption).
- **Rejected:** `pfQuest` (MIT code, public archive, 1.12 / 2.4.3 data only, VMaNGOS/CMaNGOS-derived database). Adopting it would put 1.12 data on a 1.60.1 site and break the no-mixed-build rule; MIT is one-way compatible with AGPL, not a license match, and covers code, not data.
- **License posture (honest):** QuestieDB's `LICENSE.md` is a disclaimer — GPLv3 covers named consenting contributors; 100+ historic contributors never licensed anything ("when in doubt, all rights reserved"). We consume the data to build a private sqlite outside git, never vendor their files, and ship `THIRD_PARTY-NOTICES.md` with attribution, pinned commit, and the caveat. Underlying quest text/names are Blizzard content — same owner-accepted position as the rest of the site (factual caveat, not a new gate).

### Board — cards in flight (cut 2026-12-22)

| Card | Role | State | Depends on |
|---|---|---|---|
| `t_314efa2c` QA round 04: grandma re-attack on round-03 fixes | dwight | **done** (report committed 98960a2; 5/6 round-03 REDs dead) | — |
| `t_928cd903` QuestieDB Forever world-layer import spike (private sqlite + provenance + NOTICE) | bender | **done** (1f0aaa0; verified 2026-12-22) | — |
| `t_529d271b` Ask miss recovery (round-03 GREEN-1) + eval rows | bender | **done** (51f64ef; verified 2026-12-22) | — |
| `t_7be4c8a1` "Notthott" name/domain/trademark clearance | fry | **done** (53ae925; `NAME-CLEARANCE.md`) | — |
| `t_0840814c` Root README.md: overview + disclaimers (NAME-CLEARANCE §4) | bender | ready | — |
| `t_aeda4c65` Build watcher: detect new Forever live build | default | ready | — |
| `t_8cab4652` NPC/quest slice brief: acceptance criteria + world data contract | fry | **done** (f427148; `docs/evidence/QUEST-SLICE-BRIEF.md`) | `t_928cd903` |
| `t_2229d36b` Binding verification of world-layer importer | amy | ready | `t_928cd903` |
| `t_400d756b` Ask scope v2: spell compare + item rank queries (eval-first) | bender | **done** (65f3a5a; verified 2026-12-22: run-04 14/14, run-03 9/9, run-02 92/93 → supersession accepted → 93/93) | `t_529d271b` |
| `t_b09212cf` Quest slice part 1: `--world-db` + loader + quest detail (brief §12; scoped by comment) | bender | **done** (2c02565; verified 2026-12-22: 189 tests, live curl) | brief |
| `t_3f2f36ef` Quest slice part 2: NPC/object detail + 5-kind search (brief §4.2/§4.3/§8) | bender | **done** (d740ece; verified 2026-12-22: 241 tests, Jitters 4-kind order, npc/object routes live; brief E2 roles discrepancy flagged for amy) | `t_b09212cf` |
| `t_770e0dc6` Binding verification: quest slice vs brief §9 (A–H) | amy | gated | `t_3f2f36ef` |
| `t_cd658307` World-layer v2 import: QuestieDB corrections + typed rewards/objectives (new DB file) | bender | gated | `t_3f2f36ef` |
| `t_3d898332` Zone names v1.1: resolve zone IDs via client AreaTable/QuestSort | bender | gated | `t_3f2f36ef` |
| `t_fd83c9c0` Port the locked sketch design into the built-in server pages (single origin, proxy-safe) | bender | **done** (6b980c0; verified 2026-12-22: 241 tests, live curl home/item/spell/search, disclaimer + no LAN IP, RED-A/6b fixes) | `t_b09212cf` |
| `t_ac51ea2a` QA round 05: grandma sign-off on the ported server pages via the proxy | dwight | gated | `t_fd83c9c0` + `t_4efa121f` (restart) |
| `t_a92f26c4` Page-type census (`PAGES.md`): candidate page types from export + world layer, ranked by demand/data backing | fry | **done** (`PAGES.md`, landed via PR #2 `922bcf5`) | — |
| `t_db3a2a90` Wave 2 pages: item sets (/item-sets/{id} + API, honest partial names) | bender | ready | — |
| `t_8ad85a71` Wave 2 pages: dungeons/encounters (/dungeons/{mapId} + API) | bender | gated | `t_3d898332` |
| `t_0c673218` Ask scope v3: quest/NPC/object facts + miss suggestions (eval-first) | bender | ready | — |
| `t_4efa121f` Ops: restart demo :8123 on merged code with `--world-db` + update heal watchdog (outside repo) | default | gated | `t_3f2f36ef`, `t_fd83c9c0` |

**Name clearance (verified 2026-12-22, `NAME-CLEARANCE.md`):** collision risk low — every exact-name repo/domain found is owner-controlled (`notthott`, `notthott-addon`, earlier `notthott-1`), only unrelated exact handle is a dormant Twitch channel. No "Notthott" mark in USPTO/EUIPO/WIPO; the old US THOTT mark (serial 78596503, class 041, likely Thottbot's) is DEAD/ABANDONED (2006); one live THOTT-root class-041 mark: THOTT VIRTUAL MEDIA (India). No Blizzard mark in the name/domain. TLD fact: `.bot` is managed by Amazon Registry Services (IANA), not Google Registry (corrected from the earlier comparison). Owner keeps the name — report is informational only. Required follow-ups cut: README + footer disclaimer on the design port (`t_fd83c9c0`), root README card `t_0840814c`.

**QA round 04 (dwight, report on disk at repo root — card still finishing/committing at 2026-12-22 12:35 EST):** 5 of 6 round-03 REDs **DEAD** in a real browser (header search/ASK pill, AA Rare/Epic as rendered, zero `href="#"`, 390px no overflow, 11px floor). Two remain: **RED-A** record pages auto-scroll on `?id` so the phone title hides under the 119px sticky header and the breadcrumb is hidden at every width; **RED-6b** three raw numbers (`Inventory type 13`, `Material 1`, `Icon file ID 135349`) + `client:SpellEffect` chips + build/hotfix footer line + "shorter stem" typo copy still in the default view. YELLOW: sub-24px pill/button/input controls, server badge 2.65:1 in dark scheme, 008 micro-labels. Fixes folded into the design port (`t_fd83c9c0`) with a QA-05 sign-off card gated on it.

**Page-type census (PAGES.md, landed 922bcf5):** scanned 1,165 client tables (623 populated; 147 with ID+label) + world layer. Wave 1: items, spells, quests, NPCs, objects. **Wave 2 (carded):** zones (`t_3d898332`; 99/100 world zone IDs resolve), item sets (`t_db3a2a90`; 545 sets, 237 fully nameable, 304 unnamed-member partials), dungeons/encounters (`t_8ad85a71`, gated on zones; 403 encounters, 272/403 exact-name boss↔NPC matches as flagged derived links). **Wave 3:** factions, skills, mounts (after verification), area POIs, classes. **Not shippable:** achievements/talents/mounts as unverified client residue; loot, vendor inventories, typed rewards, armory, maps have no honest data. Demand: 116 ask-eval rows are all item/spell — quests are a product decision (unmeasured); entry rule = nameable ID in pinned build × provenance-capable fields × demand. Open owner calls: privacy-safe zero-result miss counter (logs currently path-only), live-client verification for achievement/mount tables.

**amy binding verify of the world-layer importer (t_2229d36b, 2026-12-22): REFUSED on check 4 only.** Checks 1/2/3/5 pass with independent proof (clean re-import; real Lua 5.1 VM oracle — 0 mismatches across the four entity tables + relations; counts 4,244/10,119/6,645/14,889/4,803, provenance and coverage identical; 159 tests at 1f0aaa0, 241 on d740ece, synthetic fixture). Failed: `docs/evidence/QUEST-SLICE-BRIEF.md` (f427148, public main fda8f95 via PR #1) quotes ≥18 real world-layer strings and `server.py` has one title in a docstring, so `THIRD_PARTY-NOTICES.md`'s "no QuestieDB data committed" sentence is false. Owner call `t_b6dc62e4` (blocked): A) keep short acceptance samples, amend the NOTICE sentences; B) replace samples with ID-only/synthetic (public git history keeps them; history rewrite is a separate call). Boundary lesson added to the notthott skill; two importer hardening notes (clean-tree stamp, \ddd UTF-8) passed to v2 import card `t_cd658307`.

**QA round 05 (dwight, 2026-12-22, report on main via PR #3): sign-off WITHHELD — 3 REDs on the ported server pages.** PASS: dark ported shell on the deployed unit, omnibar live, AA Rare/Epic as rendered, 390px clean, 11px floor, dark-scheme badge, disclaimer 16/16 pages, relative URLs via the proxy, 5-kind search tabs, item/spell record pages fully ported. REDs: **RED-1** omnibar dropdown routes quest/NPC/object rows to `/items/<id>` (quest 5 lands on a shield) → fix card `t_0e7279ed` (+ RED-3 results-page re-search append/no clear, same card); **RED-2** quest/NPC/object record pages still pre-port body (no breadcrumb, raw-ID heading and 'zone 10' first line, build banner in flow, 15px inline links) → fix card `t_46e46559`; YELLOW: icons 404s without `--icons-dir`, `<title>`s generic, tab counts vs total (GREEN-1), 180px mobile header. **Owner call t_b6dc62e4 resolved (Option A):** `THIRD_PARTY-NOTICES.md` amended (commit in `105bf57`, PR #3) to say short quoted acceptance samples are committed; amy re-verify check 4 card `t_01cc470a`.

**Demo vs sketches (2026-12-22):** the `:8123` server (the surface a reverse proxy exposes) renders its own plain `_html_page` slice; the locked dark design exists only in the untracked `sketches/004-009` prototypes (hardcoded `10.0.1.104:8123`/`:8125`). `t_fd83c9c0` closes that gap so the public demo is the designed site on one origin.

**Brief decisions (orchestrator, 2026-12-22, recorded in docs/evidence/QUEST-SLICE-BRIEF.md §11):** v1 ships **raw** world tables with corrections as a separate v2 card; typed rewards/objectives go in the v2 import card; zone-name resolution is a small v1.1 card (raw "zone 10" is round-03 jargon); name conflicts show both layer names and flag `name_conflict`. The slice is split into two cards (quests first per §12, then NPC/object + search) so one worker doesn't hold the whole 842-line brief at once.

| `t_08d0546f` Tools landscape spike (stage 1): WoW/Forever data toolkits + datasets inventory + shortlist | fry | ready | — |
| `t_69dfe8f9` Deep spike (stage 2): cascette-rs (NGDP/CASC/CDN, Rust) | fry | gated | `t_08d0546f` |
| `t_730fafaf` Questing-guidance sources brief = stage-2 deep spike for Polestar `forever-db` + Forge + SPF | fry | ready | — |

**World-layer spike result (verified independently 2026-12-22):** commit `5a68449a`, private DB `/home/ian/notthott-data/world-questie-5a68449a377a.sqlite` — 4,244 quests / 10,119 NPCs / 6,645 objects / 14,889 items / 4,803 relations; provenance (`world:questie`, `1.60.1.69893`, 40-char commit) on every table; 0 skipped; 5 synthetic tests pass. Raw `data/Forever` tables only — QuestieDB corrections are not applied. Client cross-check: `QuestV2` has **6,715** distinct IDs (not the 6,635 in the task card): 3,535 match, 709 world-only, 3,180 client-only. See `docs/evidence/WORLD-LAYER-SPIKE.md` and `THIRD_PARTY-NOTICES.md`.

**Owner calls still open (PLAN §9):** when the public `notthott.bot` cutover happens (the machine behind `notthott.weedlun.me` is already reachable — see below).

**Settled (owner, 2026-12-22):** public name **notthott** is kept (owner: humorous name, "like Dumb Starbucks"; `NAME-CLEARANCE.md` is informational only). Code license is **AGPL-3.0** — improve and self-host freely, but hosted forks must publish their source (PLAN §9). Public domain **notthott.bot** (owned). **Hosting decided:** the same reverse proxy that fronts `notthott.weedlun.me` (10.0.1.2 → this host `:8123`); no VPS move.

**Reverse-proxy check (verified from the host, 2026-12-22):**
- `https://notthott.weedlun.me` resolves to 10.0.1.2 (the proxy) and **already serves the built-in `:8123` app over HTTPS**: `/` 200 (our plain `_html_page`, 2,721 b), `/api/v1/manifest` 200 JSON (1,435 b, build `1.60.1.71542`), `/api/v1/search?q=thunderfury` 200 JSON, `/items/19019` 200 HTML. Host header/paths are proxy-safe.
- `hermes.weedlun.me` resolves to 10.0.1.104 (this host) and hits the host's **default nginx on :80** ("Welcome to nginx!", 404 on `/api/v1/*`, no TLS) — not the demo. The demo URL is `notthott.weedlun.me`.
- Note: the proxy means the **plain slice is publicly reachable now**; the designed site arrives with `t_fd83c9c0`.

---

## 16. Session handoff — 2026-12-22 (end of day)

**State.** `origin/main` = `5b2d878` (PR #5: world-layer v2 import `1a3ad8f/aa04e5c/5989fe8` + report `051fa14`;
QA-05 RED-1+RED-3 fix `a075325`; QA-05 RED-2 record skeleton `e657bcc`; `docs/evidence/TOOLS-LANDSCAPE.md` `c3f8844`;
research plan `822917e`) plus this PR (`docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md` `d5d22e7` + this section +
`docs/evidence/GOAL-NEXT.md`). Local suite: **255 tests OK** (`toolkit/.venv`, ~76 s). Demo deployed from `5b2d878` with
`/home/ian/notthott-serve/deploy.sh 5b2d878` — 7/7 smoke checks 200, proxy `https://notthott.weedlun.me` 200;
unit and heal scripts still point `--world-db` at the **v1** world DB until `t_368b2ea9`.

**Committed research assets (2026-12-22).** `docs/evidence/TOOLS-LANDSCAPE.md` (44-entry inventory, 7-option deep-spike
shortlist, 20-item not-worth list) · `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md` (verdict: consume `world:polestar`
as a separate layer — pin `data-v2026.12.1` / `ca47a794…`; 15 tables / 230,774 rows; fills typed objectives,
99,745 spawns + ui_map frames, 38,105 item sources; conflicts measured and listed) · `PAGES.md` ·
`docs/evidence/WORLD-LAYER-SPIKE-V2.md` · `docs/evidence/QUEST-SLICE-BRIEF.md` · `QA-UX-ROUND-03..05.md` · `NAME-CLEARANCE.md`.

**Beat-foreverdb.net (owner directive 2026-12-22).** Direct competitor `foreverdb.net` (Wowhead-clone
feature surface: maps, quest guides+checklists, vendors/trainers/drops, dungeons, calculators, sim, armory,
paid API $5.99/mo; data = client + player recordings "seen in WoW Forever" + Classic CMaNGOS speculation +
AllTheThings). Our five wedges: (1) trust as a feature — field-level provenance, visible layer conflicts, no
unlabelled speculation; (2) deterministic ask answers WITH graphics (map pins, chain DAG, route, tables);
(3) **The Diff** — Forever-vs-Classic per-record badges + build-to-build changelog/buffs-nerfs from pinned
exports (our diff machinery already exists); (4) OpenMap-class maps (OpenMap MIT code reference,
World-of-MapCraft method only, UiMapAssignment/UiMapXMapArt/WorldMapOverlay/AreaPOI tables on hand);
(5) open AGPL self-host + free JSON API/tooltips. Depth gap closes via the stage-2 imports.
`FEATURES.md` brief (`t_4d21c9c8`, fry) carries the parity matrix + next-6.

**Board queue for the next session** (assignees: fry briefs · bender implements · amy binding verifies ·
dwight QA · default ops/orchestrator):
- running: `t_8c949926` EG Link spike (fry) · `t_4d21c9c8` FEATURES.md (fry) · `t_770e0dc6` amy quest-slice verify.
- ready: `t_99d0bf36` amy v2 verify · `t_01cc470a` amy NOTICE check-4 re-verify · `t_888fc35f` import
  `world:polestar` (bender) · `t_bdde2d30` maps+graphics brief (fry) · `t_730fafaf` guidance brief (fry) ·
  `t_69dfe8f9` cascette-rs · `t_d80e08b5` ForeverDB merged · `t_bf9ea66d` WoWDBDefs · `t_419e7b04` cjber data
  (fry) · `t_9cca483c` QA-06 (dwight, deployed `5b2d878`) · `t_db3a2a90` item sets (bender) · `t_0c673218`
  ask v3 (bender) · `t_0840814c` README (bender) · zones v1.1 `t_3d898332` · build watcher `t_aeda4c65`.
- gated: `t_00336dc1` map art+projection spike ← `t_bdde2d30` · `t_bc14deda` Forge hands-on ← `t_730fafaf` ·
  `t_253fb08a` wire world v2 ← `t_99d0bf36` (t_46e46559 done) · `t_2a1bd3d0` wire `world:polestar` ←
  `t_253fb08a` + `t_888fc35f` · `t_368b2ea9` ops switch unit+heal to v2 + deploy ← `t_253fb08a` ·
  `t_7b064947` QA-07 (typed data live) ← `t_368b2ea9` · `t_8ad85a71` dungeons ← `t_3d898332`.

**Owner decisions open** (recorded in `docs/evidence/GOAL-NEXT.md`): polestar conflict display, reputation display source,
objective text vs typed structure, CC BY 4.0 own-layer scope, polestar re-pin cadence.
*(Amended 2026-12-23: all five were **ruled 2026-12-22 evening** — see §17 below and `ORACLE.md` rules v1;
the list above predates the rulings and is kept for history.)*

**Ops facts learned today**: `gh` needs `export GH_CONFIG_DIR=/home/ian/.config/gh` (XDG_CONFIG_HOME is the
bot-desktop xdg); after `gh pr merge --auto` verify `autoMergeRequest` (it can be null even when the command's
hint prints success — then merge manually when `mergeStateStatus` is CLEAN); the server venv is
`toolkit/.venv` (not repo root); the local Wine client at `/home/ian/Games/battlenet/...` is 1.60.1.71542 /
`wowf` with `DBCache.bin`, and Questie bundle `v12.22.0+v1.1.16` + QuestieDB `1.1.16` are installed in
`_forever_/Interface/AddOns`; Leffe's nav maps are private (asks via Polestar/Fitz; use the data pack's saved
walks or `--nav grid`; never recreate).

**Next-session goal**: `docs/evidence/GOAL-NEXT.md` (copy-paste ready).
*(Superseded 2026-12-23: the standing goal now lives in `GOAL.md` — match foreverdb.net on the baseline
bar, beat it on the five wedges; sequence in §18.)*

## 17. Owner rulings — 2026-12-22 evening (clarify session)

Recorded from the clarify exercise (polestar layer, next-6, EG Link, policy):

- **Synthesis, not option menus (direction).** Owner on conflict display / reputation source / objectives /
  EG storage / rewards.xp: *"We need to chat about differences between our data set and those of others. I
  want a synthesis, not every option shown."* → Pages show ONE synthesised value per field via a
  deterministic, documented precedence (owner-confirmed 2026-12-23 — direction and documented precedence in ORACLE.md; see DECISIONS-LOG.md); differences appear only in the
  "Where this came from" drawer; never a multi-option menu on the reading path.
- **Polestar attribution (ruled):** include both layers — GPL-3.0 core tables + CC BY 4.0 own layer
  (mechanics, steps, notes) with attribution.
- **Polestar re-pin cadence (ruled):** every data release (vYYYY.M.P).
- **Diff publication policy (ruled 2026-12-23, owner chat; D1 in `docs/evidence/DIFF-PAGE-BRIEF.md` §1.3):** **Option B** —
  the pinned Forever-vs-Era diff is publishable on `/diff` once re-run at the current pin, with explicit
  cross-product/namespace labels (`wowf` vs `wow_classic_era`) and the `docs/evidence/DIFF-V0.md` caveats riding along;
  live-vs-PTR stays internal-only; live-to-live diffs publishable. Resolves the §17
  "live-build-to-live-build only" reading vs §18 D in favour of the §18 D basis (the Era diff is the page's
  foundation; "New in Forever" badges derive from `diff_entity.verdict = only_live`). The
  `diff_publish_policy` config switch carries this decision.
- **Next-6 (ruled):** all six. Cut now: maps v0 `t_777c1c74` (gated on art spike `t_00336dc1` + zones
  `t_3d898332`), ask `area` intent `t_be66434d` (12 eval rows first), free API + embeds `t_60a11b5d`;
  layered world already carded (`t_2a1bd3d0`); quest guide + checklist `t_ea5f4e0f` (gated on imports).
- **Open Diff (ruled):** wait for a live-build-to-live-build diff before publishing anything; do not publish
  the live-vs-PTR dry-run. Classic Era 1.15.x export acquisition approved `t_a73ed88c` (private, pinned,
  build-only).
- **Maps v0 pin layers (ruled):** quest givers + flight masters + dungeon entrances + innkeepers/vendors +
  named POIs (AreaPOI) where data allows, with layer filter chips + plain pin table fallback.
- **Quest guide v1 (ruled):** structure only from Polestar's CC BY 4.0 prose (step order, targets, counts);
  no verbatim quoting in v1.
- **EG Link attribution string (ruled):** approve report §2 string ("EG Link · N players · collected … ·
  build 1.60.1.71542 · CC BY 4.0") in the provenance panel + footer.
- **EG Link re-pin (ruled):** pin commit SHA at import; re-pin only on build change or monthly.
- **EG Link sparse sets (ruled):** import now (trainers 15, vendors 68, npcs, loot 545), labelled with per-row
  `sources` counts + windows/kills.
- **Oracle design (owner-approved this session, spec in `ORACLE.md`)** — a derived, deterministic
  "oracle" layer: committed precedence rules merge the pinned layers into a private
  `oracle-<rulesver>-<date>.sqlite` (plus a conflicts ledger); raw layers untouched; pages/ask read
  the oracle. One synthesised value per field; differences only in the provenance drawer. Ruled:
  quest text = EG Link (exact build 71542) → QuestieDB v2 fallback → honest null; spawns = QuestieDB v2
  primary, Polestar fills zero-spawn NPCs/objects; item rewards = Polestar primary (v2 check);
  reputation = v2 multi-faction primary; money = EG observed; xp omitted; tie-break order = client
  export > QuestieDB v2 > Polestar > EG Link with the disagreement logged. Card: `t_8c201020`
  (gated on the two imports) + oracle wiring follow-up.
- **Client tier-0 (owner, 2026-12-22):** client data is always top of the food chain for the Oracle;
  discover everything the client can provide → `CLIENT-COVERAGE.md` (`t_b95976f5`); every field assigned
  to a world layer needs a recorded first-party gap.
- **Blizzard API tier-0 (owner, 2026-12-22; ORACLE.md rules v1.1):** the official Battle.net API joins
  tier 0 alongside the client export — first-party source ahead of QuestieDB/Polestar/EG; client wins
  on fields it stores (API disagreement logged); only probe-confirmed namespaces/fields/build count →
  `docs/evidence/BLIZZARD-API-COVERAGE.md` (`t_1623400a`).
- **Cards added this session:** `t_777c1c74` maps v0 · `t_be66434d` ask area · `t_60a11b5d` API+embeds ·
  `t_a73ed88c` Classic Era export · `t_ea5f4e0f` quest guide+checklist · `t_8c201020` build the Oracle
  (gated on the two imports) · `t_c3a29539` wire the Oracle (gated on the build + v2 wiring) ·
  `t_2a1bd3d0` archived as superseded by the Oracle design · `t_b95976f5` client-data coverage census
  (`CLIENT-COVERAGE.md`: discover everything the 1.60.1.71542 client can provide; client tier-0 audit) ·
  `t_1623400a` Blizzard API coverage spike (`docs/evidence/BLIZZARD-API-COVERAGE.md`: what the official API serves
  for Forever → Oracle tier-0 rows).

### 3D model viewer brief §10 — ruled 2026-12-23 (clarify session)

Owner adopted ALL 6 `docs/evidence/MODEL-VIEWER-BRIEF.md` §10 recommendations wholesale:

- **First-set size (ruled):** 1,000 item + 500 creature FDIDs, deterministic rules per brief §4.
- **three.js delivery (ruled):** vendored same-origin (no CDN); MIT notice added to
  `THIRD_PARTY-NOTICES.md` by the implementation card.
- **no-model wording (ruled):** `no-model-in-export` / "install-wide check pending" until a
  `CLIENT-DISCOVERY-2.md` ledger row exists — never `no-model-in-client` before the install-wide check.
- **Build pin (ruled):** stay 71542-pinned; 1.60.1.71619 is the separate re-pin card (`t_dc67811b`) —
  do not re-measure or block the 3D slices on it.
- **WMO role (ruled):** WMO→GLTF allowed as a labelled side pane/blockout (texture-simplified,
  doodad-free, clearly labelled).
- **390 footer edge (ruled):** fix the pre-existing `body-text-viewport-edge` in Slice 3; do not carry it.

### Re-pin pre-authorization + rare-layer Slice 4 — ruled 2026-12-23 (clarify session)

- **Build re-pin, pre-authorized (ruled):** stay at 1.60.1.71542 for live serving; re-pin to 1.60.1.71619
  per the §9 acceptance criteria once Gate X PASSes — **pre-authorized, no second owner ask**. Gate card
  `t_049b995d`; re-pin card `t_0e8dfd3f`. Basis: fry's measured assessment (PR #124) — blast radius zero
  (0 item-model pairs/items/mesh FDIDs, 0 icon FDIDs), re-pin cheap (~28 s / 158 MB), DBCache is
  load-bearing (base-only export ~620 Spell rows short), and the 71619 DBCache has an unexplained
  173-row BroadcastText removal requiring the gate.
- **Rare layer Slice 4 — build now (ruled):** owner override of the brief's defer recommendation;
  the `npc.rare` ask intent is built NOW, not deferred, and not dropped. Card `t_d38f6437`, gated on
  Slices 2+3.

### Held-data parity rulings D1–D5 — ruled 2026-12-23 (chat, on `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §11)

- **D1 = A — ORACLE.md rules v1.3 approved.** The four precedence rows (Polestar item sources /
  EG vendor stock / EG trainer services with cjber annotation / cjber zone levels), the oracle
  output tables, and the `--annot` input are ruled in. The implementation card (Slice 0) edits
  ORACLE.md with the v1.3 rows + History entry; conflicts land in the ledger (395 item-source rows
  measured).
- **D2 = A — ship with visible build-gap labels.** The 71542-pinned (EG Link, cjber) and
  71346-pinned (Polestar) layers serve on the 71619 live site with per-layer build-gap labels
  beside every section; re-pin happens later when upstream sources update (standing re-pin card).
- **D3 = A — both trainer layers, shown separately, never merged.** EG Link primary (15 observed
  trainers / 867 services / 703 spells, exact build 71542, CC BY 4.0); cjber class-trainer data
  (222 NPCs + 51 sets, union 417) as a separately labelled server-derived low-confidence annotation
  tier. `/trainers` covers the union.
- **D4 = B — zone level ranges derive wider first.** The 42-row held set does NOT ship as v1; a
  derivation methodology (client `AreaTable.ExplorationLevel` + world quest/NPC level aggregation,
  per-row `derived` + method + attribution labels) must be briefed and landed before the surface
  ships. The 42 held rows (40 Warcraft Wiki facts + 2 ExplorationLevel) become anchors inside the
  derived set. Consequence: the zone-level-range FEATURES §5A row flips later, not sooner.
- **D5 = B — decode standing-keyed costs (keys 4–7) now.** One factual caveat, stated once: the
  decode must be grounded in a **measured/cited standing map** (client table / DBDefs / a cited
  source naming the standings) with the raw key preserved in the provenance drawer; the 21
  non-comparable key-4 trainer rows stay non-comparable. If no grounding exists in our layers, the
  card reports back with evidence rather than inventing a mapping (no fake numbers — the QA-10
  defect class).
- **Slice consequence:** Slice 0 (oracle v1.3 + loot key fix, headless) can run in parallel with
  the Diff-page card; Slices 1–3 (drop sources → vendors → trainers) serialize on `server.py`
  after it; the zone-level derivation brief (fry) runs now, its implementation card after Slice 3.
- **Oracle rules v1.4 — approved 2026-12-23 (owner, chat)** for the zone level-range derivation
  (`docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md` §7.1). Prerequisite: Parity Slice 0 (rules v1.3) must land and
  be verified from disk (`oracle.py` `ORACLE_RULES_VERSION`) before the v1.4 bump is made.

### Decision authority delegation to dwight — 2026-12-23 (owner, chat; approved as drafted)

Owner delegates the following decisions to **dwight** (QA lead), revocable at any time:

- **Brief open decisions** (e.g. O2–O5 of ZONE-LEVEL-DERIVATION-BRIEF §11) where the brief states a proposed default and evidence supports it.
- **Evidence-backed product and copy choices** in the WoW domain.
- **QA verdicts** on shipped surfaces.
- **Gate, threshold, criterion, and density re-baseline changes**, subject to all of:
  1. The change cites the measured value, the cause, and the QA report, and is logged with a date.
  2. **amy co-signs** any change to a binding verifier criterion before it takes effect.
  3. **Self-grading exclusion:** dwight may not decide a change to a gate that one of his own open QA verdicts depends on; such cases go to the owner.

Remains **owner-only**, not delegated: rules-version bumps; risk acceptances (`OWNER-RISK-*.md`); scope; legal and ToS; escalation after two refused cycles on one card; any override of amy's BLESS/REFUSE on implementation cards.

Every dwight decision is recorded in `DECISIONS-LOG.md` with its evidence, and the owner may overturn any entry. This ruling does not change any prior ruling in §17.

### Owner ruling 2026-12-23 — Option A: server.py decomposition approved as a scoped work stream

- **Decision:** Owner ruled **Option A** in chat on 2026-12-23 (EST), approving `toolkit/notthott/server.py` decomposition as a scoped work stream: *"Approve the decomposition as a real work stream — brief → dwight's rulings → bender implements behind byte-identical control routes, density, OpenAPI and detector gates → dated §17 entry superseding the hotspot rules. Unblocks parallel slices and kills the single-lane critical path."*
- **Measured evidence:**
  - `toolkit/notthott/server.py`: 9,899 lines / 485,727 bytes, 228 `def`s, `_handle_get` at line 8597 → `do_GET` at line 9761.
  - Dispatch bottleneck: 15 `todo` cards with a transitive root at one running card; 1/10 dispatch slots active.
  - Landing bottleneck: `scripts/land.sh` cherry-pick abort on conflict; `c77ddad` (#147) documented `server.py` conflict.
- **Authorized chain:** brief → dwight's rulings → bender implements behind byte-identical control routes, density, OpenAPI, and detector gates → dated §17 entry superseding the hotspot rules.
- **Supersession timing (binding):** The hotspot serialization rules in `docs/evidence/DIFF-PAGE-BRIEF.md` §9, `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §8, and `docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md` §9 are superseded **only after the refactor lands, is deployed, and its QA round is GREEN**. Until then, those hotspot rules stay in force; no card may start parallel `server.py` implementations on the strength of this ruling alone.
- **Bounds:** This ruling authorizes the decomposition work stream only. It does NOT authorize rules-version bumps, risk acceptances (`OWNER-RISK-*.md`), legal/ToS changes, escalation changes, any override of amy's BLESS/REFUSE, or skipping verification/deploy gates. It changes no prior §17 ruling. §17's dwight delegation is unchanged: dwight rules brief open decisions with defaults, amy co-signs binding criteria, and the self-grading exclusion stands.

### Hotspot supersession — server.py decomposition deployed and QA GREEN (owner, 2026-12-23)

- **Decision:** Owner signs the pre-authorized supersession (`dc26e29` above, "Supersession timing"): the `server.py` hotspot serialization rules are superseded. `docs/evidence/DIFF-PAGE-BRIEF.md` §9's `server.py` HOTSPOT paragraph and "No slice starts while another card holds `server.py`"; `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §8's "slices 1–4 run one at a time / do not run two slice implementations on `server.py` concurrently"; and `docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md` §9's Slice-Z2-serial-behind-Parity-Slice-3 rule no longer apply to new slices.
- **Evidence (full lineage):** decomposition landed and deployed at `24d4027963cd34404800df61ae0689831d3ecc6bcf7bf808c6de33559a896767` (PR #174 squash, `test` SUCCESS; `check-sha.sh` MATCH; public URL 200); binding verifier BLESS `ececd853…` (amy, `t_e145d499`: C1–C7 PASS, 26/26 control routes, 858 tests) + co-sign AGREE on the D5/D8 C1 clock-determinism change; QA round `docs/evidence/QA-UX-ROUND-40.md` (`t_d4a14d1b`) measured every refactor criterion clean (67 routes sampled, 10/10 surfaces, `_handle_get` 43 AST lines, 40-route registry, density exit 0 / `breaches=[]` / zones44=541, OpenAPI byte-identical, ask-eval unchanged, coverage matrix 0 flips) with the sole RED being the pre-existing QA-38 RED-1 (raw `client_build` dict repr in `held_drops.py` — not a refactor defect); that RED was fixed (PR #175, `1eded17`), deployed (`941459a…`), and re-attacked **GREEN** (`docs/evidence/QA-UX-ROUND-40.md` re-attack, `t_f2d42295`, accepted by triage `t_a4f16ff8`) — the GREEN trigger of the supersession-timing rule is satisfied on the lineage above.
- **Retained:** the `openapi.yaml`/`openapi.json` shared-contract rule (one card at a time, regenerate via `generate_openapi_json.py`, never hand-edit the JSON) remains in force.
- **Bounds:** no rules-version bump, no risk acceptance, no other §17 change. Owner may overturn.

### Owner ruling 2026-12-23 — §17 standing amendment: self-grading-exclusion re-baselines (amy decides, dwight verifies)

- **Decision:** Owner ruled **Option A** in chat on 2026-12-23 (EST), amending §17 so self-grading-exclusion cases no longer escalate to the owner: *"Where PLAN.md §17:448's self-grading exclusion applies, **amy decides** the gate/threshold/criterion/density re-baseline on measured evidence (measured value + cause + QA report + date), **dwight QA-verifies/co-signs**, and the owner-override is retained."*
- **Trigger:** Cases where §17 condition 3 (`PLAN.md:448`, `"dwight may not decide a change to a gate that one of his own open QA verdicts depends on; such cases go to the owner"`) applies.
- **Inverted check:** **amy** (binding verifier) decides the gate, threshold, criterion, or density re-baseline under the **same evidence conditions** as the original §17 delegation — citing the measured value, the cause, and the QA report, and logged with a date in `DECISIONS-LOG.md`. **dwight** QA-verifies/co-signs before the change takes effect. The **owner** may overturn any entry (and may revoke the delegation at any time). This inverts the two-party check from the original delegation (dwight decides, amy co-signs) while preserving decider ≠ checker.
- **Why:** The 2026-12-23 Diff-page density re-baseline escalation (`t_cb5f6920` → `t_314d7d57` CO-SIGN REFUSE → `t_800cc212` blocked) showed that the `"such cases go to the owner"` path turns every legitimate feature-word re-baseline into an owner blocker. `QA-UX-ROUND-36` (`t_647c352c`) is dwight's own open QA round whose GREEN requires the density gate to pass, so he cannot both set and grade that bar; amy can decide without that conflict, and dwight's verification supplies the independent check.
- **Exact superseded sentence:** This amendment supersedes **only** the `"such cases go to the owner"` clause in `PLAN.md:448` (`"3. **Self-grading exclusion:** dwight may not decide a change to a gate that one of his own open QA verdicts depends on; such cases go to the owner."`) for this delegated class (gate/threshold/criterion/density re-baseline changes where dwight's own open QA verdict depends on that gate). No prior §17 ruling is otherwise changed.
- **Bounds preserved:** No rules-version bumps, risk acceptances (`OWNER-RISK-*.md`), scope, legal/ToS changes, escalation after two refused cycles on one card, or overrides of amy's BLESS/REFUSE on implementation cards become delegated (all remain owner-only). `t_314d7d57`'s CO-SIGN REFUSE stays on the record as evidence — this amendment grants a **new** authority and does NOT override that refusal. Role discipline is unchanged (fry briefs, bender implements, amy verifies, dwight adversarial QA, orchestrator lands).
- **Does not rule values:** This entry is authority only; the exact `142→143` threshold and the five `density-budget.json` row values are decided by amy's decision card under this amendment.

## 18. Roadmap to beat foreverdb.net — from 2026-12-22 evening (owner directive)

**Where we actually stand** (deployed `a4aa5db` == `origin/main`, check-sha MATCH):
five record kinds live (items, spells, quests, NPCs, objects) reading the owner-approved Oracle
synthesis (`--oracle`, rules v1: 6,362 quests / 15,829 NPCs / 14,716 objects + conflicts ledger),
`/zones/{id}` maps v0 with client art from the sidecar, ask v3 + the `area` intent, quest guide +
checklist v1 (world mode), free JSON API + `/api/v1/openapi.json` + `/embed/tooltips.js`, Diff v0
engine (`diff-forever-1601-vs-era-1159.sqlite`) with the Classic Era 1.15.9.71313 export pinned
privately, Blizzard API pilot importer.

**Built but not landed:** dungeons pages (`cd49f4f`: `/dungeons/{mapId}` + API, 49 dungeons / 403
encounters) and item-sets pages (`dead0e65`: `/item-sets/{id}` + API, 545 sets / 1,516 bonus
spells) — dangling commits on old bases, never merged (live `/dungeons`, `/item-sets` 404).

**Refused:** QA round 10 against the Oracle (`docs/evidence/QA-UX-ROUND-10.md`, target `9f417de`) — 5 REDs (raw
referenced IDs back in the reading path, raw enum/mask rows, EG Link placeholder text shown as
quest text on `/quests/349`, false `build pin gap: 1.60.1.71542 vs 1.60.1.71542` on 802 quests,
OpenAPI `Provenance.layer` enum rejects every oracle record) + 5 YELLOWs. The board cleared with
no fix cards for it: the refusal had no loop back into the board.

**The honest gap.** We do not win by out-breadthing them (FEATURES.md §2.1/§4: dungeons, vendors/
trainers, reputation, sets, pets, travel, gear, sim, logs, armory, LFG, changelog, maps). We win on
five wedges, and only while they are live and true:
1. provenance-first synthesis — one value per field, conflicts only in the drawer, ledger;
2. deterministic ask answers **with graphics** (`area`, `locate`, `chain`) — they have none;
3. an open, pinned, reproducible Diff + data-release page — theirs is closed and curated;
4. free open API + embeds + AGPL self-host — theirs is $5.99/mo, keyed, watermarked;
5. map-first record pages (zones + layer-tagged pins, SSR, JS-off fallback).

**Sequence (not a wishlist):**
- **A. Make the Oracle trustworthy (blocking).** Fix the five QA-10 REDs + the code-level YELLOWs
  (manifest layers + oracle pin, QuestSort attribution, guide button hit-box), land + deploy, QA
  round 11 re-attack. A false provenance sentence on 802 quests and an API failing its own
  published schema cancel wedges 1 and 4 outright.
- **B. Land what is already built.** Rebase + verify + land the two dangling surfaces — dungeons,
  then item sets — each followed by its own QA round on the live URL.
- **C. Breadth on held data**, each surface gated on its own QA round: reputation pages (Faction
  253 + 2,644 rep-reward quests + 1,850-conflict ledger), spell effect breakdown (SpellEffect
  44,526; spells are the measured demand floor), search filters (quests by zone/level/side; items
  by slot/level/quality), `locate` + `chain` ask intents with map/SVG graphics, coverage + gap
  dashboard.
- **D. The open beat.** Diff page + data-release page on the pinned Forever-vs-Era diff (owner
  ruling: publish only a live-build-to-live-build diff; the Era export + diff sqlite now exist),
  per-record New/Changed badges, API breadth matching the page kinds + versioning.

**Measuring stick.** `FEATURES.md` §4 matrix: a surface is shipped only when it is live, QA-signed
on the deployed SHA, and the API agrees with the page; flip the row then, with URL + deploy SHA.

**The feedback loop (standing convention).** A QA card is never the end of a chain. Every QA card
(dwight) is cut together with a gated **triage card** (orchestrator, `parents=[qa card]`):
- sign-off GREEN → verdict comment, complete, no new cards;
- REFUSED / WITHHELD → adjudicate every RED (fix in code / amend the brief / accept as not-a-failure,
  saying which), then cut: fix card (bender) carrying the exact defects + measurements → land +
  deploy card (orchestrator, gated on the fix) → QA round N+1 (dwight, gated on deploy) → its own
  triage card (gated on QA N+1). A refusal can no longer leave the board empty.

**Standing gap sweeps (amended 2026-12-23, from QA-GAP-SWEEP-01 / t_bdbfb12e).** Absence is not
visible to a contract round (report §5: rounds pass while whole surfaces are unreachable). So in
addition to the triage loop above, every QA cycle N also carries a **gap-sweep card** (dwight):
run `live_gap_probe.py` first, diff the kind×surface matrix against the previous sweep report
(baseline: QA-GAP-SWEEP-01, 9 MISSING), and require that every cell flipped MISSING→OK has a
matching fix card on the board; plus a player-question parity pass on a surface the round's cards
did not touch. The sweep runs after the round's fix batch deploys, not before; the sweep report is
a new dated file and its triage footer is appended by the orchestrator. First standing round:
QA GAP SWEEP 02 (t_45fb4848, gated on t_b45bc2dc + t_66e315de).


## 19. Owner directive — no assumed client capabilities (2026-12-22)

Owner: *"We need to make sure we are no longer ASSUMING what the client data can and cannot
provide."* Trigger: the ask-graphics `chain` view depends on QuestieDB relations because
`CLIENT-COVERAGE.md` concluded quest prerequisites are client-cannot — measured on the
1,165-table SQLite export only, not on the whole installed build.

- **"The client cannot provide X" is only allowed with an install-wide measured check**: all
  DB2/DBC tables in the installed build (not only the 1,165-table SQLite export), DBDefs/schemas,
  the CASC file listing, and client Lua/XML where relevant — with counts, method and the build
  pin (1.60.1.71542). A census of the export is a hypothesis about the client, not proof of a gap.
- **Field-level verdicts live in a client-capability ledger** (`CLIENT-DISCOVERY-2.md`,
  card `t_50e2cf47`): field | verdict (client-can / partial / client-cannot) | evidence
  (table.column or file, counts) | checked surface | build pin | date. Re-measure on a new
  build pin. Export-only verdicts stay marked "unverified at install scope" until re-tested.
- **Cite or measure**: any card, brief or QA report asserting a client gap must cite a ledger row
  or run the measurement and name the checked surface. Binding verify (amy) refuses an uncited
  "not in client" / "client-cannot" claim.
- **Community check**: if a data-mining tool reads the datum from client files (wow.tools DBDefs,
  wago.tools, wowdev.wiki, CascLib/cascette-rs, Questie/AllTheThings extraction notes), the claim
  is not settled — check the tool's schema/read against our pinned build before writing it off.
- **No new gate language**: this is a data-honesty rule like the ORACLE precedence — it removes
  assumptions, it does not block work; it tells you what to measure before you say "cannot".
