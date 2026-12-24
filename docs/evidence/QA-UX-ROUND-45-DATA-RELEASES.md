# docs/evidence/QA-UX-ROUND-45-DATA-RELEASES.md

**Date:** 2026-12-24 (EST)
**Card:** t_dd087452 — adversarial re-attack of /data-releases em-dash honest-state fix + wedge-3 regression
**Worker:** dwight (QA lead) · **Verdict: GREEN** (0 RED, 2 YELLOW, triaged)

## Deploy-SHA gate (open AND close)

```
deployed_sha   16a542de5ad114fcee8ae58a78babb9a9b3f586fe5d85010c9094ccf6e14f69f
target_sha     16a542de5ad114fcee8ae58a78babb9a9b3f586fe5d85010c9094ccf6e14f69f
manifest_code  16a542de5ad114fcee8ae58a78babb9a9b3f586fe5d85010c9094ccf6e14f69f
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH        (identical output at round open ~10:40 EST and close)
```

Data provenance: site build 1.60.1.71619 / wowf / enUS / hotfix applied ·
dbcache 0f6e676bdbc1… · exported 2026-12-23T16:05:06Z · rules_version 1.3
(`/api/v1/manifest` → `oracle.rules_version`).

**Cadence-chain disclosure (accuracy note, not drift):** the card body pinned
`59b17e1d…` (parent deployed `3ebad9df…`, PR #199). While this card was
crash-looping on infra (13 dead worker runs, root cause per orchestrator: dead
`notthott-qa` skill reference; unrelated firecrawl OAuth degradation), origin/main
advanced twice: `9c8e65e` (docs-only, QA-44 GREEN lands) and `16a542de`
(PR #202, §13 S1 startup served digest + served_check API + detail rows).
**PR #202 touches the subject modules** (`diff_surface.py` +246, `releases.py`
+200), so this is NOT a "subject untouched" hop — this round therefore
re-attacked the em-dash fix **on top of the S1 changes** at the deployed tip.
Round ran at `16a542de` with `check-sha.sh` MATCH open+close. `3ebad9df` was
NOT redeployed.

## Attack surface 1 — em-dash honest state (the fix, adversarial re-attack)

- **0 bare em-dash data cells** (`="fv">—<`) on `/data-releases`,
  `/data-releases/v2026.12.2`, `/data-releases/v2026.12.1` (full curl'd bodies,
  54,306 / 60,673 / 61,161 bytes).
- v2026.12.2: exactly **3 amber `not recorded`** Commit/release rows (client,
  oracle, annot) + annot `Retrieved at: not recorded` is NOT present (v2 annot
  records `2026-12-22T00:00:00Z`) — 3 `not recorded` total, matching API JSON.
- v2026.12.1: 3 amber `not recorded` Commit/release rows + **`Retrieved at:
  not recorded` on annot** — matches API (v1 annot has no `retrieved_at`).
- New S1 states render honest sentences, not bare cells:
  - v2026.12.1: 7× `<span class="muted">not checked — not the current release</span>`
    (build + 5 layers + diff), plus visible note "the served check applies to
    v2026.12.2." — correct, this server serves v2026.12.2 as current.
  - v2026.12.2: all 7 `Matches served: yes`.
- **Leak hunt:** query-param fuzz (`?layer=`, `?x={dict}`, `?release=—`,
  `?foo=bar`, `%2e%2e`) → 200s with 0 leaked bare cells / dict reprs / `None`;
  unknown release `/data-releases/v2026.12.999` → 404; `<title>` uses the
  site-brand ` — ` separator (prose, not a data cell); no em-dash in aria-labels.

**Independent hash verification (not trusting the page's own claim):**

| layer | served file (effective ExecStart) | disk sha256 vs API pin |
|---|---|---|
| client | wowf-1.60.1.71619.sqlite | MATCH `88f9458a…` |
| world | world-questie-5a68449a377a-v2.sqlite | MATCH `83b2e297…` |
| oracle | oracle-v1.3-2026-12-23.sqlite | MATCH `ba1ea638…` |
| eglink | world-eglink-36695d33.sqlite | MATCH `86714c79…` |
| annot | annot-cjber-2026-12-22.sqlite | MATCH `7dba40fe…` |
| diff | diff-forever-1601-71619-vs-era-1159.sqlite | MATCH `7d53ae4b…` |

Effective ExecStart verified: `systemctl --user cat notthott-serve.service`
last non-reset entry == live process args (pid 723293, started 2026-12-24
09:47:01 EST, after all file mtimes → startup digests computed from current
bytes). Page claim **"Pins vs served: 7 of 7 match."** independently confirmed
TRUE, layer by layer. QA-note: an apparent oracle "mismatch" mid-round was this
worker comparing v2026.12.**1**'s pin (`27b1e437…` = oracle-v1-2026-12-23.sqlite)
against the served v1.3 file — worker error, product is correct; both oracle
files exist on disk with the pinned hashes recorded truthfully.

## Attack surface 2 — provenance honesty

- Build drawer: build banner, build key, code chip `16a542d` (= deploy.commit),
  locale enUS, **Hotfix state `applied · 0f6e676bdbc1…`**, exported timestamp,
  tool `forever-db v0.2.0`, data release v2026.12.2.
- Both detail pages carry **Hotfix status: applied** + **DBCache sha256:
  0f6e676bdbc1…** rows (new S1 rows, verified present in live HTML).
- Manifest: `/api/v1/manifest` → `oracle.rules_version = 1.3` ✓, top-level
  `hotfix` block ✓.
- "Where this came from" footnote explains both honest states, including that
  `Matches served` digests are computed at server start.
- Per-release API `/api/v1/data-releases/{id}` exposes the full record:
  `served_check` (7/7, all match — same payload the page renders) and the full
  `diff` dict (id, schema_version, live/era sides, sha256, policy). The list
  endpoint is a deliberate projection (`diff_id` only); disk index
  `release-index-2026-12-23.json` vs API diff found no field-level divergence
  beyond that projection. **No fabricated completeness found.**

## Attack surface 3 — wedge-3 regression

- 200s: `/diff`, `/diff?policy=live_vs_era`, `/ask`, `/search`,
  `/search?q=thunderfury`, `/spells/87`, `/coverage`, `/data-releases`,
  `/api/v1/data-releases`, `/api/v1/data-releases/v2026.12.2`, `/api/v1/diff`,
  `/api/v1/manifest`.
- Unit tests at `16a542de` (detached worktree): `tests/test_data_releases.py`
  **22/22 PASS** (incl. new S1 tests).

## Density + detector (coverage-gate step 4)

- Budget gate (budget file from `16a542de`, live site): exit 0, 0 breaches,
  11/11 budgeted routes ok.
- Unbudgeted subject routes, `measure_html` on full bodies:
  index **181/35/216** (delta 0 vs QA-42's 181/35/216 — byte-stable),
  v2026.12.2 **315/72/387**, v2026.12.1 **363/72/435** (growth = the 7 added
  served-check rows + hotfix rows; admin page, honest-state content).
- Impeccable detector, live URLs: `/data-releases` and `/data-releases/v2026.12.2`
  → **0 findings at 1440x900 and 390x844**. `/data-releases/v2026.12.1` →
  1 advisory `em-dash-overuse` at both widths (new vs QA-44 baseline) — triaged
  YELLOW below.
- Scripts at `16a542de` worktree: `verify_data_releases_emdash.sh`
  C1/C2/C3 **all PASS** (emdash=0; v1=3, v2=3 not-recorded commit rows).
  `verify_self_verifying_pins_s1.sh` **all sections PASS** (startup snapshot
  6 files / 235,393,024 bytes / 0.448s; served 7/7 match; density delta 0;
  detector 0 findings index+v2; openapi no drift).

## Coverage gate (step 2+3)

- `live_gap_probe.py` kind×surface matrix: **10 kinds × 10 surfaces, all OK**
  except the 2 pre-existing `item.media_model` / `npc.media_model` cells
  ("absent; template facet for this kind") — identical to the QA-44 baseline,
  no OK→MISSING flip, both already carded in FEATURES §4. No GAP-RED.
- Unannounced player-question parity pass (surface untouched by the last two
  rounds — reputation): typed "how much reputation for exalted with Argent
  Dawn" into the omnibar on `/reputation`, Enter. Ask routes to
  `/ask?q=…` and answers **"No match in build 1.60.1.71619. Reported, not
  guessed."** with example chips — honest dead-end, not a fake answer.
  One nav interaction reaches `/reputation`, faction search "Argent Dawn" →
  faction 529, standing index 13, **217 rep quests**. ≤2 interactions, no
  fabricated answer. (Note: `/reputation` Parent column renders `—` for
  parentless template factions = the documented *not applicable* glyph,
  distinct from `not recorded` — WHITE, by design.)

## Findings (triage: RED / YELLOW / WHITE / GREEN)

- **RED: none.**
- **YELLOW-1 (detector baseline diff):** `em-dash-overuse` advisory on
  `/data-releases/v2026.12.1` (8 em-dashes: 7 repeated
  `not checked — not the current release` rows + prose). Deliberate honest-state
  phrasing per S1 spec, advisory-only; the repetition is per-row parity, not AI
  cadence slop. No ticket; if it ever fires on more pages, consider a variant
  phrasing for rows 2+. Severity: advisory.
- **YELLOW-2 (ops/data, routing: data ops):** release index metadata
  inconsistency — the identical annot artifact (`annot-cjber-2026-12-22.sqlite`,
  sha `7dba40fe…`) is pinned by v2026.12.1 **without** `retrieved_at` and by
  v2026.12.2 **with** `retrieved_at: 2026-12-22T00:00:00Z`. Both pages render
  their own record honestly (`not recorded` on v1), so this is a data-entry
  gap in the index, not false provenance. No product defect; suggest backfilling
  v1's annot `retrieved_at` next time the index is touched.
- **WHITE (discarded):** `—` as not-applicable glyph on /reputation; ` — ` in
  page titles; my own mid-round oracle misread (documented above so the trail
  is auditable).
- **GREEN (worth stealing):** per-release API including `served_check` — the
  page's every "yes" is independently checkable by any consumer in one request.

## Constraints honored

- No code changes by the QA worker (main repo working tree untouched; verify
  scripts ran in a detached `/tmp` worktree at `16a542de`, removed after).
- Deterministic surfaces only; provenance-first; no bulk export; `sketches/`
  untracked; this file is an append-only dated evidence record.

## Verdict

**GREEN.** The live `/data-releases` pages tell the truth at deployed
`16a542de`: the em-dash honest-state sentence set is correct and survived PR
#202's S1 changes intact; every release pin hashes true on disk AND in the
effective `ExecStart`; page ↔ API ↔ disk-index ↔ SQL-deriving record are
consistent (per-release API exposes the same served_check the page renders);
no false provenance found on any probed path.


---

## Triage footer — appended 2026-12-24 by orchestrator (triage loop t_16f0a6fd)

- **Verdict: GREEN** — verified against this report first-hand by triage (t_16f0a6fd): verdict line, deploy-SHA gate MATCH at open AND close on full 64-hex `16a542de5ad114fcee8ae58a78babb9a9b3f586fe5d85010c9094ccf6e14f69f`, 0 RED, findings list matches completion metadata. No fix cards cut.
- **YELLOW-1 (`em-dash-overuse` advisory on `/data-releases/v2026.12.1`, 7 repeated "not checked — not the current release" rows): RECORDED-NOT-FIXED** — advisory-only detector finding from deliberate per-row honest-state prose (S1/brief §5.4); the repetition is per-row parity, not AI cadence slop. No ticket.
- **YELLOW-2 (release-index `annot retrieved_at` data-entry gap: recorded on v2026.12.2, absent on v2026.12.1 for identical artifact sha `7dba40fe…`): RECORDED-NOT-FIXED, routing = data ops (not code)** — both pages render their own record honestly (`not recorded` on v1); backfill v2026.12.1's annot `retrieved_at` next time the index is touched.
- **Round-number collision (bookkeeping, not fixed):** the round number 45 was independently used by the §13 S1 QA round (t_b51e8716, `docs/evidence/QA-UX-ROUND-45-S1-RELEASE-PINS.md`, triaged GREEN by t_5553d256). Both are dated evidence records with distinct filenames and their own verdicts; never renumber or edit either to change a verdict. Future round numbering should dedupe against existing `QA-UX-ROUND-*` filenames before assignment.
- **No FEATURES flip owed:** wedge-3's §4 rows were flipped at QA-42 GREEN (PR #193) and QA-44 GREEN (PR #203); this GREEN closes the follow-up QA round only.
