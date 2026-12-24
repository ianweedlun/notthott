# QA-UX-ROUND-45 — §13 S1 self-verifying release pins (t_b51e8716)

Date: 2026-12-24 (EST). Round owner: dwight (adversarial QA). Card: t_b51e8716.

## Report header (deploy-SHA gate — mandatory)

```
deployed_sha   16a542de5ad114fcee8ae58a78babb9a9b3f586fe5d85010c9094ccf6e14f69f
target_sha     16a542de5ad114fcee8ae58a78babb9a9b3f586fe5d85010c9094ccf6e14f69f
manifest_code  16a542de5ad114fcee8ae58a78babb9a9b3f586fe5d85010c9094ccf6e14f69f
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

- Gate re-read before every live-probe batch (skill rule). Never drifted during the round.
- Target = card sha = PR #202 squash = amy BLESS land (t_93bbd1f5 on b8e22330, patch-id 3366480b).
- Provenance: live export build 1.60.1.71619 / key 2544a6cb…, enUS, hotfix applied
  (dbcache sha256 0f6e676b…), release index `/home/ian/notthott-data/release-index-2026-12-23.json`
  (schema_version, 2 releases; current = v2026.12.2).

## Verdict: GREEN (0 RED, 0 AMBER, 2 YELLOW-for-triage)

All seven card scope items pass on the deployed build. Findings below are report-only;
triage loop t_5553d256 handles follow-ups. FEATURES flip is authorized by this round's GREEN.

## Scope results

### 1. deploy.commit gate — PASS
`check-sha.sh 16a542de…` → MATCH (header above, full 64-hex sha both sides). Re-checked
before each live batch; no served-config drift; no cadence re-pin needed.

### 2. Detail-page `Matches served` rows — PASS (SSR, JS-off)
`curl` (no JS) of both detail pages, deployed build:

- `/data-releases/v2026.12.1` (non-current): 7 rows, every value
  `not checked — not the current release`; note line
  `This is not the current release; the served check applies to v2026.12.2.` No yes/no on a
  non-current release — exactly the brief §5.4 copy table.
- `/data-releases/v2026.12.2` (current): 7 rows, every value `yes` (all-match state).
- 5-state vocabulary verified against the deployed code path
  (`releases.served_checks` + `diff_surface._served_row_value_html` at 16a542de):
  match→`yes`, mismatch→`no — …`, not_checked→`not checked — …`, not_recorded→`not recorded`,
  unverified→`unverified — …`. Live state exercises match + not_checked(non-current) +
  not_recorded (`Commit / release` frow, pre-existing PR #199 row); the other two states are
  exercised in the RED-1 fixture run below and by amy's fixtures (not re-run here).

### 3. Status line — PASS
- v2026.12.2: `Pins vs served: 7 of 7 match.` == 7 rows, 7× `yes` on the same page.
- v2026.12.1: note line only, no counts — per brief §4.5 ("non-current release id → the
  note, no yes/no").

### 4. API `served_check` — PASS
- `GET /api/v1/data-releases/v2026.12.2` → `release_current: true, ok: true, matched: 7,
  total: 7`, `checks[]` = 7 entries (build, client, world, oracle, eglink, annot, diff), each
  with `pin/label/status/release/served` + `release_sha256`/`served_sha256` where applicable;
  all `match`; per-pin sha256 values equal pairwise.
- `GET /api/v1/data-releases/v2026.12.1` → `release_current: false, ok/matched/total: null,
  checks: []` — the brief's specified non-current shape (D2; §6 "Non-current release:
  {release_current: false, ok: null, matched: null, total: null, checks: []}").
- 5-state vocabulary only: OpenAPI `ServedCheckItem.status` enum at the deployed sha is
  exactly `[match, mismatch, not_checked, not_recorded, unverified]`; served responses conform.

### 5. Page↔API equality — PASS
Programmatic comparison on the live deployed build (same spawn/pin source, real export —
the API's `build.version/key` equals the page's frow values and the gate's build):
- v2026.12.2: page row count 7 == `len(checks)` 7; page `yes` count 7 == `matched` 7;
  status line == `Pins vs served: {matched} of {total} match.`
- v2026.12.1: 7 rows all `not checked — not the current release` == `release_current: false`
  null-shape; note names v2026.12.2 == manifest's current release.

### 6. RED-1 repro — PASS (local fixture; live site never mutated)
Fixture: copy of the real index with ONLY the v2026.12.2 oracle layer patched
(`artifact: oracle-v1-2026-12-23.sqlite`, `sha256: ffff…`, 64×f) — written to
`fixtures/release-index-RED1-patched.json` in this task's scratch. Served the deployed-sha
code locally (`git worktree` at 16a542de, `notthott serve` + real six-artifact set, ports
18741/18742, loopback only). Results:

- Patched index, API: `ok: false, matched 6, total 7`; oracle check
  `(pin=layer, status=mismatch)`.
- Patched index, page: oracle row
  `no — release pins oracle-v1-2026-12-23.sqlite; this server serves oracle-v1.3-2026-12-23.sqlite`
  (badge `bad`), status line
  `Release pins do not match served data oracle: release pins oracle-v1-2026-12-23.sqlite; this server serves oracle-v1.3-2026-12-23.sqlite.`
  — the exact RED-1 sentence shape from brief §5.2 (name-mismatch variant; sha-equal-name
  variant `sha256 <first8>…` exists in `_served_mismatch_text` and is the branch taken when
  names match).
- Real index, same code: all-match (`ok: true, 7 of 7`, 7× `yes`) — matches live exactly.
- Adversarial edges on live: `/data-releases/v2099.01.1` → 404; `/data-releases/..%2Fetc` →
  404; `/data-releases/` → 404 (unchanged paths per AC-11). `/data-releases` index has NO
  `Matches served` column — correct for S1 (S2 scope).

### 7. OpenAPI — PASS
Served `/api/v1/openapi.json` sha256 `7c89177dd35ac8c3843da71926917ad1bf7a99b4d8f2e8978c5e255f9dba2fac`
== worktree `toolkit/notthott/data/openapi.json` at 16a542de — **byte-equal**.
`info.version` 0.6.1. `DataRelease.served_check` → `$ref ServedCheck` (required
`release_current, ok, matched, total, checks`; honest `boolean|null` / `integer|null`
nullability, description states the non-current shape); `ServedCheckItem` enum = 5-state
vocabulary; detail 200 response `$ref DataRelease`. Path key is
`/api/v1/data-releases/{releaseId}` (first probe grep used the wrong key; re-verified).

## Coverage gate (standing rule, all four steps)

1. Deploy-SHA gate: MATCH (header).
2. `toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me --json`
   (exit 1 = cells MISSING, expected): 10 kinds × 10 surfaces = **66 OK / 32 N-A / 2
   MISSING**. The 2 MISSING are `item.media_model`, `npc.media_model` — **identical to the
   QA-GAP-SWEEP-04/07 landed baseline**, carried under MODEL-VIEWER-BRIEF / t_413a6b35, not
   re-filed. **0 OK→MISSING flips, 0 MISSING→OK, 0 N-A changes.**
3. Unannounced player-question parity pass (omnibar `/api/v1/ask`, JS-off equivalent): 
   - "is the data current?" → `intent=item.fact, reason=item_not_found`,
     "No match in build 1.60.1.71619. Reported, not guessed." Honest, build-pinned dead end.
     → YELLOW-2 below (triage only).
   - "what release is this site serving?" → same honest dead end (YELLOW-2 evidence).
   - Positive control "thunderfury" → `ambiguous`, 3 candidates — ask engine healthy.
4. Detector baseline diff (live, both changed routes, both widths):
   - `/data-releases/v2026.12.2`: 0 findings @ 1440×900 and 390×844.
   - `/data-releases/v2026.12.1`: 1 advisory @ both widths — see YELLOW-1.
   - 2026-12-22 baseline (`b93354e`) listed `/ask` + `/spells/87` advisories and the
     ≤480px footer finding; the v2026.12.1 advisory is new with S1's non-current rows.

## Findings

**RED:** none.

**AMBER:** none.

**YELLOW-1 — detector advisory `em-dash-overuse` on `/data-releases/v2026.12.1` (both widths).**
Evidence: impeccable detect (live URL, 1440×900 and 390×844): 1 advisory, "8 em-dashes in
body text", selector `body`. Cause: the non-current page renders 7 identical frows whose
mandated copy is `not checked — not the current release` (brief §5.4 copy table) plus the
drawer method note — the saturation heuristic fires on mechanical repetition of the
state—reason row format, not on prose cadence. Triage: advisory only; "fixing" it means
deviating from the owner-ruled copy table. Class YELLOW (valid but niche); no card cut; if
triage wants it quiet, the cheap fix is a single sentence-case variant after the first row —
copy-table change, needs a ruling.

**YELLOW-2 — ask engine has no release/pin intent (parity note, triage only).**
Evidence: omnibar queries "is the data current?" and "what release is this site serving?"
route to `item.fact` → `item_not_found` honest dead end (build-pinned, "Reported, not
guessed"). The pin status IS answerable at `/data-releases` + `served_check` (S1 just made
it queryable) but ask can't route there. Class GAP-YELLOW per the sweep-07 precedent
(GAP-SWEEP-07-YELLOW-1): FEATURES §5A/§4 never claimed a release intent; not a GAP-RED.
The S1 brief §11 explicitly excludes ask-intent work from this slice. Filed for triage
loop t_5553d256 only.

**WHITE (discarded, not tickets):** "Matches served" label appearing 8× per detail page in
raw HTML (7 rows + drawer note) — cosmetic grep artifact; the 8th is the drawer's method
note. Also: RED-1 run needed two local servers on 18741/18742 — harness environment detail, no
product content.

**GREEN (steal-worthy):** the patched-fixture harness (copy of release index + one-layer
patch + loopback serve) is a reusable oracle for every future release-pin QA round; it
reproduces any of the five states in ~15 s without touching live or the real index.

## Explicitly out of scope — confirmed not filed

- `manifest.release.matches_served` / `mismatched` absent on the live manifest — CORRECT
  for S1 (E5 / RELEASE-PIN-PREFLIGHT-BRIEF, DECISIONS-LOG E1–E11, PR #201). Verified the
  live manifest release block is unchanged `{id, created_at, policy, diff_available}` shape.
- `/data-releases` index banner (E4), boot stderr (E2/E7), CLI `--pin-check` (E6): preflight
  slice; not probed as defects.
- S2: excluded.

## Environment / repro notes

- Worktree at deployed sha: `~/.hermes/profiles/dwight/cache/scratch/t_b51e8716/wt`
  (16a542de). Fixture: `fixtures/release-index-RED1-patched.json` (same dir). Gap sweep raw:
  `gap-sweep-16a542de.json` (same dir).
- Local servers stopped after probing (`fuser -k`, ports freed, verified via `ss -tln`).
- No edits to the deployed tree, no edits to the real release index, no DB files in git,
  no historical QA report edited.
- Page↔API equality, RED-1 probe and edge probes were scripted (asserted, not eyeballed);
  assertions passed before any verdict was recorded.


---

## Triage footer — appended 2026-12-24 by orchestrator (triage loops t_5553d256 + t_16f0a6fd)

- **Verdict: GREEN** — this report's own triage (t_5553d256, 2026-12-24) verified the verdict against this on-disk report: deploy-SHA gate MATCH at `16a542de5ad114fcee8ae58a78babb9a9b3f586fe5d85010c9094ccf6e14f69f`, 0 RED / 0 AMBER; both YELLOWs adjudicated recorded-not-fixed. Cross-triage t_16f0a6fd (data-releases QA-45) confirms the same deployed sha and verdict; no fix cards cut.
- **Round-number collision (bookkeeping, not fixed):** the round number 45 was independently used by the data-releases em-dash re-attack round (t_dd087452, `docs/evidence/QA-UX-ROUND-45-DATA-RELEASES.md`, triaged GREEN by t_16f0a6fd). Both are dated evidence records with distinct filenames and their own verdicts; never renumber or edit either to change a verdict. Future round numbering should dedupe against existing `QA-UX-ROUND-*` filenames before assignment.
- **Deployed sha at both rounds:** `16a542de5ad114fcee8ae58a78babb9a9b3f586fe5d85010c9094ccf6e14f69f` (PR #202 S1 included; `check-sha.sh` MATCH). Not redeployed by triage; docs-only evidence records.
