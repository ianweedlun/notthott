# RELEASE-PIN-PREFLIGHT-BRIEF — boot-time pin check + served failure behavior (QA-42 GREEN-1 follow-up)

**Status:** discovery / shape brief only — no code, no cards, no push. This file is the only file
written.
**Date:** 2026-12-23 (measurements 21:36–21:46 EST / 2026-12-24T02:36–02:46Z).
**Task:** `t_5df9b993` (fry). Source: **QA-UX-ROUND-42 GREEN-1** (`QA-UX-ROUND-42.md`, report commit
`b37de555`, card `t_6c90208f`), re-noted from QA-UX-ROUND-36 GREEN-1; triage entry `t_880e9357`.
**Base anchor:** `origin/main` **`86f8d72`** (`GOAL: restore wedge-3 trustworthy claim (QA-42 GREEN)…`
#193). Its code files are identical to `2bfacc1` (verified: `git diff --stat 2bfacc1 origin/main` =
docs only — `BUILD-WATCH-RECIPE`, `HELD-DATA-FEASIBILITY`, `PLAYER-QUESTION-CORPUS`,
`QA-UX-ROUND-43`, `GOAL.md`, `FEATURES.md`, `DECISIONS-LOG.md`). Line numbers below are on `86f8d72`.
**Companion brief (already landed):** `docs/evidence/SELF-VERIFYING-RELEASE-PINS-BRIEF.md` (PR #183 at `7eda544`),
whose §12 decisions **D1–D11 were ruled ADOPT-default by dwight** (`t_1aa76bfe`; `DECISIONS-LOG.md`
entry 2026-12-23). Its §13 **S1 implementation** exists at **`fd0d5c6`** (branch
`self-verifying-pins-s1-t_154eeb9c`, `amy` BLESS `t_997851ef`) but is **not on `origin/main`** and
not deployed: land card `t_e1c9701f` is `scheduled`. S1's branch is cut from `d0b7d66` and is four
PRs behind `origin/main` in code (`#185` docs, `#186` spell `power_cost`, `#187` `2bfacc1` docs
script + diff_surface annot amber); the port will shift line numbers, so **S1 function names, not
its line numbers, are the interface anchor in this brief.** This brief holds both before and after
S1 lands.
**Live state at write time:** `https://notthott.weedlun.me` serves `origin/main` `86f8d72`
(`/api/v1/manifest` `code.sha 86f8d721…`; unit `ExecMainStartTimestamp` 21:36:35 EST); manifest
`release.id = v2026.12.2`; current release pins vs disk: **all 6 files match** (observed `sha256sum`
first-12 prefixes: client `88f9458a…`, world `83b2e297…`, oracle `ba1ea638…`, eglink `86714c79…`,
annot `7dba40fe…`, diff `7d53ae4b…`); S1 is **not** live (`/api/v1/data-releases/v2026.12.2` has no
`served_check` key; `/data-releases` reading 181).
**Read for this brief:** `notthott` skill, `docs/evidence/SELF-VERIFYING-RELEASE-PINS-BRIEF.md` §3/§5/§6/§8/§11–§13,
`DECISIONS-LOG.md` SVRP D1–D11 entry, `PLAN.md` §17 (delegation + 2026-12-23 amendments),
`QA-UX-ROUND-42.md` §GREEN-1 — plus the code/files measured in §2 and the S1 branch
`fd0d5c6` in a read-only worktree (`toolkit/notthott/{releases,diff_surface,server,manifest,api_surface,routes,diff_store,schema}.py`,
`toolkit/notthott/cli.py`, `toolkit/openapi.yaml`, `toolkit/tests/{test_data_releases,test_openapi_contract,test_server_decomposition}.py`,
`toolkit/tests/control_route_hashes.json`, `toolkit/density-budget.json`, `scripts/verify_self_verifying_pins_s1.sh`,
`systemctl --user cat notthott-serve`, `/home/ian/notthott-data/release-index-2026-12-23.json`).

**Evidence labels:** **V** = observed today by a named command / file read / probe; **I** = inference
from V; **D** = decision an owner must rule (presented with a default per PLAN §17).
**[SAID]** quotes the requester; **[INF]** is this brief's interpretation — implementers may treat
only §7's acceptance criteria as binding once ruled.

---

## 0. Verdict (read this first)

**Make the check run at boot and be unavoidable — do not write a second check.**

- S1 (pending land) already computes the check (`releases.served_checks`: sha256 of the file this
  process was started with vs the current release's pin; 5-state vocabulary; build + layers + diff)
  — but only when someone opens `/data-releases/{id}`. At boot the server computes the same digests
  and then **never evaluates or reports them**. Measured on a deliberately mismatched index: both
  `main` and the S1 branch boot cleanly to 200, log nothing about pins, and `/api/v1/manifest`,
  `/api/v1/data-releases`, `/data-releases` all read as if nothing is wrong (§2.2).
- The follow-up slice is **boot-time evaluation + a served flag + a failure policy**:
  evaluate `served_checks` once at startup from the snapshot the server already holds, print one
  stderr line, put the D7-ruled fields on `manifest.release` (`matches_served`, `mismatched`), add
  a mismatch-only banner on `/data-releases`, and offer `--pin-check=strict` that exits `2` before
  binding. **Default failure behavior on a confirmed mismatch: honest degraded state (serve +
  flag), with strict as an opt-in** (E1; the alternative default is fail-loud).
- **No new check, no new page, no new endpoint, no HTTP status change, no release-index write.**
- **Smallest first slice:** boot preflight + stderr line + `--pin-check` flag/strict + manifest
  `release.matches_served`/`mismatched` + OpenAPI + tests/verify script. The `/data-releases` index
  banner is a tiny second card (or folds into the same card if the orchestrator prefers).

---

## 1. The ask — said, decoded, inferred

### 1.1 [SAID] — verbatim

Card `t_5df9b993` body (orchestrator comment):

> Source: QA-UX-ROUND-42 GREEN-1 (re-noted from QA-36, report `QA-UX-ROUND-42.md` commit
> `b37de555`, card `t_6c90208f`): today's data-release pins are verified by QA rounds reading disk +
> effective `ExecStart` by hand — the pin being true is a promise enforced by process, not by the
> system itself.
>
> **Ask:** write a brief (open decisions WITH defaults per PLAN §17) for a slice that makes release
> pins self-verifying — e.g. the server hash-checks its own `--oracle`/layer pins against the release
> index at startup (fail-loud or honest degraded state on mismatch) so a wrong pin is a served
> 500/flag, not a silent provenance lie. Survey what exists (release index, manifest,
> `data-releases` envelope `stale_vs_manifest`), propose the check surface and failure behavior, and
> keep it inside the wedge-3 provenance story.
>
> Constraints: open decisions presented WITH defaults (dwight-decision path per PLAN §17 carve-out);
> no gate/NO-GO language (owner ruling); no client-capability claims without the ledger; brief only —
> cut no implementation cards.

QA-UX-ROUND-42 §GREEN-1 (the sentence carried over from QA-36):

> **GREEN re-noted (QA-36 GREEN-1, still steal-worthy):** self-verifying release pins — a computed
> "matches served" per layer row would have surfaced RED-1 on-page instead of needing disk access.
> The v2026.12.2 mint proves the manual process works, but the check is still a promise, not a
> computation.

QA-UX-ROUND-36 §9 GREEN-1 (origin):

> The diff envelope computes `stale_vs_manifest` instead of asserting it — that pattern should
> extend to the release page: each layer row rendered with a computed "matches served: yes/no"
> (or the drawer stating `release pins oracle v1; served oracle v1.3` like the badge pin-gate drawer
> note in the brief §5). It would have surfaced RED-1 on-page instead of requiring disk access, and
> it converts the cadence rule from a promise into a check.

### 1.2 Decoded — what each phrase has to mean for this slice to be real

| [SAID] phrase | Concrete requirement **[INF]** |
| --- | --- |
| "the server hash-checks its own `--oracle`/layer pins against the release index at startup" | Evaluate the **existing** S1 predicate at boot, once, from the startup digest snapshot (`served_digests`): current release only (D2), sha256 file identity (D1), 5-state vocabulary (D3), denominator per D6. No second predicate; no new full-file hashing (D5). |
| "fail-loud or honest degraded state on mismatch" | A process-level **failure policy** the operator picks: either the process refuses to bind (fail-loud, exit non-zero before serving) or it serves and makes the defect visible on surfaces (`flag`). One default + one opt-in switch; strict must be testable by exit code, flag by HTTP/API/HTML. |
| "so a wrong pin is a served 500/flag, not a silent provenance lie" | At least one **served** payload (API/HTML) plus the **startup log** must state the mismatch when the process boots on a false pin. Measured today (§2.2): with a mismatched index, `main` and S1 both boot clean and `manifest` / list / index show nothing. The 500 is *not* adopted as the default (E1) — the flag is; strict exit is the loud option. |
| "Survey what exists (release index, manifest, `data-releases` envelope `stale_vs_manifest`)" | See §2. **Correction [V]:** there is no `stale_vs_manifest` on the data-releases envelope. The field is `diff.stale_vs_manifest` on `GET /api/v1/diff` (`diff_surface.py:140`, computed by `DiffStore.stale_vs_manifest`, `diff_store.py:170`), rendered as the `/diff` "Stale diff pin" banner (`diff_surface.py:162`). `GET /api/v1/data-releases` returns `{releases, total, page, page_size}`; detail returns the record verbatim (S1 adds `served_check`). The diff envelope is the precedent to copy; the data-release surfaces get their own fields. |
| "propose the check surface and failure behavior" | §3 (design), §6 (API delta), §7 (acceptance criteria), §10 (open decisions with defaults). |
| "keep it inside the wedge-3 provenance story" | Surfaces limited to `GET /api/v1/manifest`, `/data-releases` (index banner), `/data-releases/{id}` (S1, unchanged), and the startup log. `/diff`, record pages, badges, and the release record itself untouched. |

### 1.3 [INF] — settled vs this brief's interpretation

**Settled by the card (do not re-decide):** brief-only (no code, no cards, no push); open decisions
presented **with defaults** for the dwight ruling path (PLAN §17: brief open decisions where the brief
states a proposed default and evidence supports it → ruled by dwight, recorded in `DECISIONS-LOG.md`,
owner may overturn); no gate/NO-GO language; no client-capability claims without the ledger; keep to
the wedge-3 provenance story; `notthott` skill loaded.

**Already ruled for the check predicate (D1–D11, ADOPT defaults — reuse, do not reopen):** sha256 of
the served file at the process's own path (D1); current release only (D2); `unverified`/`not_checked`/
`not_recorded` distinct from `mismatch`, never counted as matched (D3); detail rows + status line
(D4); startup snapshot + `(size, mtime_ns)` guard, no per-request rehash (D5); denominator = build +
layers + diff-if-recorded; `ok = matched == total` (D6); API names `served_check` /
`manifest.release.matches_served` + `mismatched` (D7); copy grammar (D8); no release-record schema
change (D9); no density budget row by default (D10); build predicate = `version` + `build_key` (D11).

**This brief's interpretation (tagged, ruled via §10):**

- **Boot evaluation is an evaluation, not a new check** — it calls the same `served_checks` (E3).
- **Default failure behavior = flag (degraded state), with `--pin-check=strict` opt-in** (E1).
- **Only a confirmed `mismatch` triggers strict exit; incomplete states flag but never exit** (E2).
- **Check surface = boot stderr line + `manifest.release.matches_served`/`mismatched` + `/data-releases`
  mismatch banner + S1's existing detail rows**; no `/health` endpoint, no site-wide banner, no
  drawer change (E4/E5).
- **Startup line on stderr with S1's sentence grammar** (E9).
- **No release-index mutation, no minting, no auto-fix** (out of scope).

---

## 2. What exists today (measured on `86f8d72` + the live site)

### 2.1 The pieces, with anchors

| piece | where | behavior today |
| --- | --- | --- |
| release index loader | `releases.py:49` (`ReleaseIndexError`), `:76` (`load_release_index`), `:148` (`current_release` = last record) | strict: malformed id/dup/backwards `created_at`/unknown trigger/policy rejects the whole index; `current_release` = last record (the one `/api/v1/manifest` names). |
| `serve` CLI | `cli.py:60–96` (`--release-index` at `:93`; help: "malformed index fails startup"; `--diff-db` `:82`, `--diff-policy` `:87`) | flags only; no pin-check option exists (`grep -n pin toolkit/notthott/cli.py` → only help text about *pinned* data sources). |
| server startup | `server.py:8388` `make_server`; release index load at `:8411–8414`; `diff_sha` hash at `:8417–8424`; `serve()` at `:8463`; error print `:8502–8504` (`notthott: {exc}` → `return 2`); listening line `:8505` (`print("Notthott slice listening on …")`) | loads index + computes diff sha; **no pin evaluation, no pin log, no exit on false pin**. Both pre-DB and DB handler built from the same path list. |
| S1 check machinery (**branch `fd0d5c6`, not on main**) | `releases.py:161` `LAYER_HANDLER_ATTRS` (`client→db_path, world→world_db, oracle→oracle_db, eglink→eglink_db, annot→annot_db`); `:179` `snapshot_served_digests` (sha256 + `(size, mtime_ns)`, 1 MiB chunks, precomputed diff sha reuse); `:213` `check_diff_pin`; `:268` `served_checks(rel, current, served_build, served_layers, diff_db, diff_sha, diff_stat_state)` (pure; 5-state; `total = 1 + len(layers) + (1 if diff else 0)`; `ok = matched == total`). `server.py:8423` attaches `served_digests` to the handler when `release_releases` is truthy. `diff_surface.py:509` `_release_served_check(handler, conn, rel)` builds `served_build` from `schema.meta(conn)` (`build_version` normalized, `build_key`) and stats each served path against the snapshot; `:581`/`:609` renderers; detail API adds `served_check`; detail page prepends `Matches served` rows + status line; OpenAPI `0.6.1`. | after S1, the check is computed **per request** for the current release and visible on `/data-releases/{id}` (page) and `GET /api/v1/data-releases/{id}` only. No boot evaluation, no flag on manifest/list/index, no exit path. |
| `GET /api/v1/manifest` | `api_surface.py:183` `handle_api_manifest` → `manifest.py:69` `build_manifest` (release block at `:169`) → `diff_surface.py:427` `release_manifest_block` | release block = `{id, created_at, policy, diff_available, note?}`. `diff_available` goes false + `note = "release diff pin does not match the attached diff artifact"` when the release's diff pin ≠ attached artifact (`:429–460`). **No layer/build pin flag.** Live now: `{id: v2026.12.2, created_at: 2026-12-24T01:38:45Z, policy: live_vs_era, diff_available: true}`. |
| `GET /api/v1/diff` | `diff_surface.py:115` `_diff_envelope`; `:140` `diff.stale_vs_manifest = store.stale_vs_manifest(served_build)`; `diff_store.py:170` (live pin version ≠ served build, or served build unknown ⇒ stale); page banner at `diff_surface.py:162` ("Stale diff pin … this server serves …") | **the precedent**: a computed boolean on an API envelope + a visible page banner; the page still serves. However the check is **build version only**, not sha256, and applies only to the diff artifact. Live now: `stale_vs_manifest: false`. |
| `GET /api/v1/data-releases` | `diff_surface.py:864` `handle_api_data_releases`; `_release_summary` at `:474` | envelope `{releases, total, page, page_size}`; summary keys `{id, created_at, build, layers, diff_id}`. **No computed field.** Live now: same keys (probe). |
| `/data-releases` index page | `diff_surface.py:922` `handle_data_releases_page`; `_data_releases_index_html` at `:498` | table of all releases + definition line. **No check.** Live now: 181 reading words / 35 hidden / 216 dom. |
| `/data-releases/{id}` detail page | `diff_surface.py:955` `handle_data_release_detail_page` | renders record verbatim + drawer; pre-S1 no check. Live now: `v2026.12.2` 284 reading / 32 hidden / 316 dom. |
| header "Build banner" drawer | `server.py:1225` `_banner_html` | shows `Build banner`, `Build key`, `Code`, `Locale`, `Hotfix state`, `Exported`, `Tool`, and `Data release <id>` on every page (behind the disclosure). No check. |
| health route | `routes.py:53–109` | **none exists**; `/api/v1/health` → 404 (probe). `api.manifest` at `:84`, `api.diff` at `:93`, `api.data_releases` at `:94`. |
| release index (private, outside git) | `/home/ian/notthott-data/release-index-2026-12-23.json` | two records: `v2026.12.1` (created `2026-12-23T20:59:37Z`, `build-pin-change`, oracle `oracle-v1-2026-12-23.sqlite` `27b1e437…`) and `v2026.12.2` (current; created `2026-12-24T01:38:45Z`, `layer-reimport`, build `wowf 1.60.1.71619` key `2544a6cb…`, 5 layer pins + diff pin). |
| systemd unit | `systemctl --user cat notthott-serve` (+ drop-ins) | last ExecStart: `--db wowf-1.60.1.71619.sqlite --world-db world-questie-…-v2.sqlite --oracle oracle-v1.3-2026-12-23.sqlite --eglink-db world-eglink-36695d33.sqlite --annot-db annot-cjber-2026-12-22.sqlite --diff-db diff-forever-1601-71619-vs-era-1159.sqlite --diff-policy live_vs_era --release-index …/release-index-2026-12-23.json --host 0.0.0.0 --port 8123` (`Restart=on-failure`, `RestartSec=2`, `StartLimitBurst=5`, `StartLimitIntervalUSec=10s` — queried, `NRestarts=0`). |

### 2.2 The measured gap — a wrong pin is silent at boot (probe, 21:40–21:41 EST)

Method: copied the live index to a scratch file, replaced the current release's oracle pin with the
`v2026.12.1` record's oracle layer (`oracle-v1-2026-12-23.sqlite`, sha `27b1e437…` — the exact
QA-36 RED-1 shape), then started the server on a loopback port with the unit's six layer flags +
the patched index (`--audit` in scratch; no live data touched). Probed `/api/v1/manifest`,
`/api/v1/data-releases`, `/api/v1/data-releases/v2026.12.2`, `/data-releases`, `/data-releases/v2026.12.2`,
`/api/v1/health`; then the same against the S1 branch worktree (`PYTHONPATH` = its `toolkit`).

| observation | main `86f8d72` | S1 branch `fd0d5c6` |
| --- | --- | --- |
| process boots? | **yes** (alive, `/api/v1/manifest` 200) | **yes** (alive, 200) |
| startup output about pins | **none** (only `Notthott slice listening…`; see §2.3 on buffering) | **none** |
| `manifest.release` | `{id, created_at, policy, diff_available: true}` — **no pin flag** | identical — **no pin flag** |
| `GET /api/v1/data-releases` envelope | `{releases, total, page, page_size}` — no flag | identical — no flag |
| `/data-releases` index HTML | no mismatch wording | no mismatch wording |
| `/data-releases/v2026.12.2` HTML | no check at all | **has** the S1 mismatch line (`oracle: release pins oracle-v1-2026-12-23.sqlite; this server serves oracle-v1.3-2026-12-23.sqlite.`) |
| `GET /api/v1/data-releases/v2026.12.2` | record only | `served_check.ok = false` |
| `/api/v1/health` | 404 | 404 |

**V.** The RED-1 shape boots silently on both; after S1 it is visible **only** if a reader opens the
current release's detail page/API. Boot, manifest, list, and index remain silent.

### 2.3 Failure-behavior vocabulary that exists today (the options in this repo)

- **Loader error → fail startup:** malformed/missing index raises `ReleaseIndexError`; `serve()` prints
  `notthott: <exc>` to stderr and returns `2`. Observed: `notthott: release index unreadable
  (FileNotFoundError)` → `exit=2` (server.py:8502–8504; test `test_malformed_index_fails_server_startup`
  `test_data_releases.py:164`). **V**
- **Semantic diff-pin mismatch → serve + flag:** `/diff` stays 200 with a "Stale diff pin" banner
  (`diff_surface.py:162`) and `diff.stale_vs_manifest: true`; `manifest.release.diff_available`
  becomes false + note. **V** (code + live all-match state).
- **Unattached layer → 503 with an honest code:** e.g. `/api/v1/data-releases` → 503
  `releases_not_configured`; `/data-releases` → 503 page; detail unknown id → 404. **V** (S1 tests/code).
- **No provenance condition produces a 5xx today.** **V**
- **systemd restart semantics (matters for fail-loud):** unit has `Restart=on-failure`,
  `RestartSec=2`, default `StartLimitBurst=5` / `StartLimitIntervalUSec=10s`. An exit `2` at boot
  therefore retries 5× in ~10 s and then leaves the unit **failed** (`systemctl --user show`
  observed: `Restart=on-failure`, `RestartSec=2s`, `StartLimitBurst=5`, `StartLimitIntervalUSec=10s`,
  `NRestarts=0`). **V**
- **Startup output stream:** the only startup line is `print("Notthott slice listening on …")` on
  **stdout** (`server.py:8505`). Observed: when stdout is redirected to a file, the line is
  block-buffered and is **lost on SIGTERM** unless run with `python -u` (probe: 4 s `timeout` run
  produced empty stdout; `-u` produced the line); stderr is where the loader errors already go and is
  unbuffered. **V** → the new pin line should go to **stderr** (E9).
- **No health endpoint** exists (`/api/v1/health` 404; `routes.py` has no health route). **V**

---

## 3. What the follow-up slice means concretely (design)

### 3.1 Boot evaluation (reuse S1, once)

1. In `make_server` (after the release index load and the S1 `served_digests` snapshot — i.e. after
   `server.py`'s equivalent of S1's `:8423`): if a release index is attached and `release_current`
   exists, open the client DB read-only once (`schema.connect(db_path)` — same helper the CLI uses,
   `schema.py:26`), read `schema.meta(conn)` (`build_version`, `build_key`; `schema.py:32`) and call
   **`releases.served_checks(current, current, served_build, served_layers, diff_db, diff_sha)`**
   with the six startup digests (`served_digests`). The pure function already returns
   `{release_current, ok, matched, total, checks[]}` with the 5-state vocabulary.
2. Store the result on the handler class (e.g. `startup_pin_check` — the same object shape as S1's
   `served_check`), plus a small derived `state`:
   - `all_match` — `ok` true;
   - `mismatch` — at least one check has `status == "mismatch"` (a confirmed contradiction; names
     both sides);
   - `incomplete` — `ok` false and no `mismatch` (`unverified` / `not_checked` / `not_recorded`
     present);
   - `not_configured` — no release index attached / no current release.
3. If no release index is attached: no evaluation, no line, no flag (`matches_served: null` on
   manifest per D7).
4. Cost: reuses the snapshot that S1 already computes (0.472 s / 235,393,024 B measured in S1 card
   meta) + one read-only `SELECT key, value FROM _meta` on the client DB (milliseconds). No per-request
   rehash (D5).

### 3.2 Failure behavior (default + opt-in; see E1/E2/E6/E7)

- **`--pin-check=flag` (default):** the process serves. `mismatch` → honest degraded state: every
  check surface in §3.3 is flagged; `incomplete` → flagged (`ok: false` / `matches_served: false`)
  with the neutral sentence, never called a mismatch; `all_match` → quiet.
- **`--pin-check=strict`:** `mismatch` → **fail loud**: print the mismatch sentence to stderr and
  `return 2` from `serve()` **before** binding (no socket opened, no HTML, no file writes).
  `all_match` → serve. `incomplete` → serve (an unconfirmable/absent pin is not a lie; D3/D6).
- The default is deliberately the degraded state because (a) the diff precedent serves a stale pin
  with a banner; (b) the measured systemd restart behavior turns a boot exit into a crash loop then a
  failed unit on any metadata typo; (c) the flag surfaces (boot stderr, manifest, index, detail) keep
  the mismatch visible. Strict is the operator/QA lever for "refuse to serve a lie". (Owner may
  choose the opposite default — E1.)

### 3.3 Check surface (where the result is observable; default E4)

1. **Startup stderr line — always when a release index is attached** (grammar = S1 §5.4 status-line
   grammar, `notthott: ` prefix like the loader error):
   - all-match: `notthott: pins vs served v2026.12.2: 7 of 7 match.`
   - mismatch: `notthott: pins vs served v2026.12.2: 6 of 7 match — oracle: release pins oracle-v1-2026-12-23.sqlite; this server serves oracle-v1.3-2026-12-23.sqlite.`
     (one `label: release pins …; this server serves …` clause per mismatched pin, comma-separated;
     the same sentence steps S1 already produces — reuse `_served_mismatch_text` or an equivalent
     pure helper in `releases.py` so boot and HTML cannot drift).
   - incomplete: `notthott: pins vs served v2026.12.2: 6 of 7 match; 1 could not be verified (oracle).`
   - stderr, unbuffered, one line per boot; printed in both modes (in strict-mismatch the same line
     precedes exit 2). Silent when no release index is attached.
2. **`GET /api/v1/manifest` — D7-ruled fields on the existing `release` block** (no new top-level
   block): `matches_served` (`true` only when `served_check.ok` is true; `false` when any
   mismatch/unverified/not-recorded; `null` when no release is recorded) and `mismatched` (labels of
   pins whose status is `mismatch`; `[]` when none). Computed by the same `served_checks` as the
   detail API (request-time stat guard — so every surface agrees if a file changes after boot).
   Example: `{"id":"v2026.12.2","created_at":"2026-12-24T01:38:45Z","policy":"live_vs_era","diff_available":true,"matches_served":false,"mismatched":["oracle"]}`.
3. **`/data-releases` index page** — when the current release has `ok: false`, one `.annot-line` above
   the table, using S1's exact strings:
   - mismatch: `<span class="badge bad">Release pins do not match served data</span> <span class="muted">oracle: release pins …; this server serves ….</span>`
   - incomplete: `<span class="muted">Pins vs served: 6 of 7 match; 1 could not be verified (oracle).</span>`
   - all-match: **nothing added** (index reading words unchanged at 181 on today's live data).
   SSR only, no JS, no new column (the `Matches served` column is S2).
4. **`/data-releases/{id}` detail page + `GET /api/v1/data-releases/{id}`** — unchanged from S1
   (already show per-row `Matches served`, status line, `served_check`). Boot log and manifest reuse
   its strings; tests assert page↔API↔manifest agreement for the same fixture.
5. **Not in the surface (default):** no `/api/v1/health` or other new endpoint; no new page; no
   site-wide banner; no change to the header drawer (`_banner_html`); no HTTP status change in `flag`
   mode (200 stays 200, 503/404 paths unchanged).

### 3.4 What must not happen

- No minting, editing, or auto-fixing of the release index or any artifact; no file writes by the
  check; no release-record schema change (D9).
- No change to `/diff` (`stale_vs_manifest`, banner, copy) or record pages/badges.
- `strict` never binds a socket and never writes; it only prints + exits `2`.
- No new state words: reuse S1's five statuses and its sentence grammar (D8). Never write
  "verified", "trusted", "fresh".

---

## 4. Boundaries and interactions with the S1/S2 work

- **S1 is not landed yet** (`fd0d5c6`; amy BLESS `t_997851ef`; land card `t_e1c9701f` scheduled; its
  branch is four PRs behind `origin/main` in code). This brief **presumes S1** (function names:
  `releases.LAYER_HANDLER_ATTRS`, `snapshot_served_digests`, `check_diff_pin`, `served_checks`;
  `diff_surface._release_served_check`, `_served_row_value_html`, `_served_status_line_html`;
  `server.py` `served_digests` attr). An implementation card cut from this brief must start from the
  sha where S1 actually landed (or be rebased with it) and re-verify line anchors; the brief's
  anchors are `86f8d72`. If S1's shape changes in porting, the contract (the five states, the
  `served_check` shape, `ok = matched == total`) is what this slice relies on, not the helper names.
- **S2 (brief §9: `served_check` list summary + index `Matches served` column; D7 manifest fields) is
  not cut.** This slice delivers the **D7 manifest fields** (as the machine flag) and the
  **mismatch-only index banner**; S2's list-summary `served_check` object and the `Matches served`
  column remain S2 unless the orchestrator folds them into the same card. Do not introduce a second
  name for the same fact: use `release.matches_served` / `release.mismatched` (D7) exactly.
- **Control-route hash note:** `toolkit/tests/control_route_hashes.json` includes `/api/v1/manifest`
  (26 routes; observed). Adding manifest fields changes that route's bytes/hash;
  `scripts/verify_server_decomposition.sh` (not CI; the one-off decomposition verifier) would need
  that entry re-baselined or the difference documented; `toolkit/tests/test_server_decomposition.py`
  only asserts count=26 and the two `retrieved_at`-normalized routes, so the unit suite is unaffected.
  Record the choice in card metadata; do not hand-edit hashes silently.
- **Live truth today is all-match** (6 of 6 disk pins vs `v2026.12.2`; S1's `served_check` on the
  branch reads 7 of 7). So live evidence after deploy will show the all-match line; the mismatch
  states are **fixture evidence** (patched temp index copy, as QA/amy did for S1). Never edit the
  real index to demo a mismatch.
- **No client-capability claim** appears in this brief and none is needed: nothing here asserts what
  the client can or cannot provide; the client-capability ledger is neither cited nor changed.

---

## 5. Density impact vs PAGE-DENSITY-BRIEF (measured)

### 5.1 Measured today (Method M `measure_html`, live HTML, `86f8d72`; 21:44 EST)

| route | reading | hidden (closed drawer) | dom |
| --- | ---: | ---: | ---: |
| `/data-releases` | **181** | 35 | 216 |
| `/data-releases/v2026.12.2` | **284** | 32 | 316 |
| `/data-releases/v2026.12.1` | 285 | 32 | 317 |
| `/` (control) | 235 | 0 | 235 |

(Note: the earlier brief §7.1 measured 168 on the single-release `v2026.12.1` index; today's index with
two records reads 181 — the baseline for this slice. **V**)
`toolkit/density-budget.json` has **no row** for `/data-releases` or `/data-releases/{id}` (11 rows,
read today). **V**

### 5.2 S1's already-measured delta (from `t_154eeb9c` metadata / amy BLESS)

- `/data-releases`: 181 → 181 (+0) — S1 does not touch the index.
- `/data-releases/v2026.12.2`: 284 → 312 (+28), hidden 32 → 72, dom 316 → 384; detector 0 findings at
  1440×900 and 390×844 on both routes. **V** (self-reported by bender, re-run by amy).

### 5.3 Projected addition from this slice (Method M tokenizer `_count` on the exact strings)

| addition | all-match | mismatch (one pin) | incomplete |
| --- | ---: | ---: | ---: |
| `/data-releases` banner | **+0** (nothing rendered) | **+15** → **196** (badge 7 + clause 8) | **+13** → **194** (status line) |
| `/data-releases/{id}` | +0 (unchanged from S1: 312) | +0 (S1 already renders the mismatch) | +0 |
| `manifest` JSON | +~60 B; not a measured route | idem | idem |

**V** (token counts from `density_budget._count`), **I** (the exact insertion will be confirmed by
the implementer's before/after run). No budget row is added by default (E10); `density_budget.py`
exits 0; rerun `impeccable detect` on `/data-releases` and `/data-releases/v2026.12.2` at 1440×900
and 390×844 (all-match live + mismatch local fixture); the index banner must not add a 390
`body-text-viewport-edge` finding (the pre-existing footer edge is out of scope).

---

## 6. API / contract delta (exact)

### 6.1 `GET /api/v1/manifest` — `release` block (additive)

```json
"release": {
  "id": "v2026.12.2",
  "created_at": "2026-12-24T01:38:45Z",
  "policy": "live_vs_era",
  "diff_available": true,
  "matches_served": false,
  "mismatched": ["oracle"]
}
```

| state | `matches_served` | `mismatched` |
| --- | --- | --- |
| all pins match | `true` | `[]` |
| any confirmed `mismatch` | `false` | labels with `status == "mismatch"`, e.g. `["oracle"]` |
| no mismatch but `ok` false (`unverified` / `not_checked` / `not_recorded`) | `false` | `[]` |
| no release index attached / no release recorded | `null` | `[]` |

Existing keys (`id, created_at, policy, diff_available, note`) unchanged; `note` keeps its current
meaning (diff-pin mismatch / no release). `matches_served` follows D7 wording: true only when
`served_check.ok` is true; false when any mismatch/unverified/not-recorded; null when no release.

### 6.2 OpenAPI (never hand-merged)

- `toolkit/openapi.yaml` `ReleaseBlock`: add `matches_served` (`type: [boolean, 'null']`) and
  `mismatched` (`type: array`, `items: {type: string}`); `required` list unchanged (additive optional
  fields, as S1 did for `DataRelease.served_check`).
- Bump `info.version` additively: **`0.6.1` → `0.6.2`** if S1 (0.6.1) lands first; otherwise the next
  unused additive version after whatever is on main at implementation time.
- Run `python toolkit/scripts/generate_openapi_json.py`; commit `toolkit/openapi.yaml` **and**
  `toolkit/notthott/data/openapi.json`; extend `toolkit/tests/test_openapi_contract.py` (the
  `ReleaseBlock` contract assertions around line 593 on `86f8d72` keep passing and gain the new fields). CI drift
  guard must stay green.

### 6.3 Startup output (exact grammar; see §3.3)

```
notthott: pins vs served <release-id>: <matched> of <total> match.
notthott: pins vs served <release-id>: <matched> of <total> match — <label>: release pins <pin artifact>; this server serves <served basename>[; sha256 <first8>… on both when names equal].
notthott: pins vs served <release-id>: <matched> of <total> match; <n> could not be verified (<labels>).
```

Strict mode on mismatch: same mismatch line on stderr, then exit code `2`, before bind.

### 6.4 Unchanged contracts

- `GET /api/v1/data-releases/{id}` `served_check` object (S1) — unchanged.
- `GET /api/v1/data-releases` envelope `{releases, total, page, page_size}` — unchanged (S2 may add
  the current summary; not this slice).
- `/data-releases/{id}` rows/status (S1) — unchanged.
- `/api/v1/diff` `diff.stale_vs_manifest`, `/diff` banner — unchanged.
- `/data-releases` 503 (no index) and 404 (unknown/malformed id) paths — unchanged.

---

## 7. Acceptance criteria draft (checkable; each is verifiable on a fixture + the repo tests)

**Boot evaluation**

- **AC-1 — One predicate, one source.** Boot evaluation calls `releases.served_checks` with the same
  inputs as the request path (current release = last index record; served build from client `_meta`
  `build_version`/`build_key`; the six startup digests; diff db + sha). A test asserts the stored
  boot record equals `GET /api/v1/data-releases/{current}`'s `served_check` for the same fixture
  (all-match and RED-1 mismatch). No new hash function/predicate is introduced (`hash_file_sha256`
  call count unchanged from S1's `test_no_per_request_hashing`).
- **AC-2 — Boot stderr line, three states + absent.** Starting the module with the real index
  (`v2026.12.2`, all match) writes to **stderr** exactly `notthott: pins vs served v2026.12.2: 7 of 7
  match.`; with a patched mismatch index (current release's oracle pin rewritten to
  `oracle-v1-2026-12-23.sqlite` / `27b1e437…`) writes `notthott: pins vs served v2026.12.2: 6 of 7
  match — oracle: release pins oracle-v1-2026-12-23.sqlite; this server serves
  oracle-v1.3-2026-12-23.sqlite.`; with an incomplete fixture (e.g. a layer pin without `sha256`,
  or a layer flag omitted) writes the `… N could not be verified (…)` sentence; with no
  `--release-index` writes no `pins vs served` line. Captured with stderr redirected to a file
  **without `python -u`** (line is flushed; stdout buffering is not relied on).
- **AC-3 — `incomplete` vs `mismatch` distinction.** A fixture with a missing/unreadable digest (no
  confirmed contradiction) reports `ok: false`, `matches_served: false`, `mismatched: []`, and its
  boot line uses the "could not be verified" wording — never "release pins …; this server serves …".

**Failure behavior**

- **AC-4 — Default (`flag`) serves with the flag.** With the RED-1 mismatch index and no new flag,
  the process keeps running and binds; `GET /api/v1/manifest` → 200 with `release.matches_served:
  false`, `release.mismatched: ["oracle"]`; `/data-releases` → 200 with the banner (AC-6);
  `/data-releases/v2026.12.2` → 200 with S1's mismatch line; no route's status code changes.
- **AC-5 — Strict (`--pin-check=strict`) fails loud before bind.** With the mismatch index the
  process exits `2` without listening (a bound-port probe refuses; stderr carries the AC-2 mismatch
  sentence; no audit/state files written). With the all-match index strict mode serves normally
  (exit 0 on SIGTERM / normal shutdown). With the incomplete fixture strict mode serves (does not
  exit). A unit-style test invokes `serve(args)`/a subprocess and asserts the return code `2` and
  the stderr text.
- **AC-6 — Flag default + switch exists.** `notthott serve --help` lists `--pin-check` with choices
  `flag` (default) and `strict`; omitting it behaves as `flag` (AC-4). (Name/default per E6; help
  text names both.)

**Check surface**

- **AC-7 — Manifest flag parity.** `GET /api/v1/manifest` `release.matches_served` equals the detail
  API's `served_check.ok` (true/false; `null` when no release index) and `release.mismatched` equals
  the ordered labels whose `checks[].status == "mismatch"`; covered for all-match (`true`/`[]`),
  RED-1 (`false`/`["oracle"]`), incomplete (`false`/`[]`), no release index (`null`/`[]`). Existing
  release keys unchanged.
- **AC-8 — Index banner (SSR, JS off).** `/data-releases` HTML on the mismatch fixture contains an
  `.annot-line` with `<span class="badge bad">Release pins do not match served data</span>` and the
  S1 clause (`oracle: release pins …; this server serves …`); on the incomplete fixture the muted
  `Pins vs served: … could not be verified (…)` line; on the all-match state **no banner** and
  Method M reading words equal the before value (181 on the live index). No new column, no JS.
- **AC-9 — Detail page/API unchanged.** S1's `ServedCheckTests` pass unmodified; page↔API parity
  still holds; `checks[]` shape unchanged; no new element on the detail page.
- **AC-10 — No new surface, no status changes.** `routes.ROUTES` unchanged (no health route;
  `/api/v1/health` still 404); no new page; in `flag` mode every route keeps its current status
  code; `strict` never serves.

**Cost, contracts, tests**

- **AC-11 — Startup cost.** Boot preflight reuses `served_digests` (no extra full-file hash) and
  adds at most one read-only `_meta` read on the client DB; measured startup on the live 6-file set
  reported alongside the S1 baseline (0.472 s / 235,393,024 B); request path unchanged (stat guard
  only). `hash_file_sha256` call count test still passes.
- **AC-12 — OpenAPI + spec.** `ReleaseBlock` gains `matches_served` (`[boolean, 'null']`) and
  `mismatched` (array of strings); `info.version` bumped additively; generated
  `toolkit/notthott/data/openapi.json` equals the committed file (drift check); `test_openapi_contract.py`
  extended and green.
- **AC-13 — Tests and regression.** New tests cover all-match, RED-1 mismatch in `flag` mode, strict
  exit 2, incomplete-not-strict, no-index, manifest parity, index banner/no-banner; full suite
  recorded (S1 base count 912 OK); no existing expectation loosened; `test_data_releases.py`,
  `test_diff_page.py`, `test_openapi_contract.py` pass; control-route hash delta for
  `/api/v1/manifest` reported and either re-baselined or documented (not hand-silenced).

**Density, copy, evidence**

- **AC-14 — Density + detector.** Method M before→after for `/data-releases` (all-match and
  mismatch/incomplete fixture) and `/data-releases/v2026.12.2`; expected: index 181 → 181 all-match /
  196 mismatch / 194 incomplete; detail stays at S1's 312 (v2026.12.2); `toolkit/density-budget.json`
  unchanged; `density_budget.py` exit 0; `impeccable detect --json` 0 findings at 1440×900 and
  390×844 on both routes (mismatch fixture from a local server).
- **AC-15 — Copy and provenance.** All added strings reuse S1's vocabulary/grammar (no new state
  words); no "verified/trusted/fresh" overclaim; no world-layer values; no release-record/index
  edits; no client-capability claim; `simple-english` pass on the new sentence.
- **AC-16 — Reproducible check + QA evidence.** A script (new `scripts/verify_pin_preflight.sh` or
  an extension of `scripts/verify_self_verifying_pins_s1.sh`) starts local servers and prints:
  real-index boot stderr line (`7 of 7`), manifest `matches_served: true` / `mismatched: []`;
  temp-patched mismatch-index boot stderr sentence, manifest `false` / `["oracle"]`, index banner,
  strict-mode exit code `2`; the real index is never edited. The next QA round on the deployed build
  records: the deployed startup line re-read from the unit's journal / a local repro, manifest fields,
  index banner (fixture), and strict exit (fixture), and confirms the live all-match state reads
  `7 of 7`.

---

## 8. Verification protocol (for whoever implements)

1. Work in the card's worktree from the card base; commit by explicit path (`git add <file> && git
   commit -m … -- <file>`); verify `git show --stat HEAD` lists only files touched. Do not `git
   commit -a`/`--amend` in the shared checkout.
2. Targeted: `python -m unittest toolkit.tests.test_data_releases toolkit.tests.test_diff_page
   toolkit.tests.test_openapi_contract` then the full suite once (record counts).
3. `python toolkit/scripts/generate_openapi_json.py` then `git diff --exit-code -- toolkit/notthott/data/openapi.json`.
4. Live artifacts (read-only, real index, unit's six flags): start on a loopback port and capture
   the **stderr** boot line, `/api/v1/manifest`, `/api/v1/data-releases`, `/api/v1/data-releases/v2026.12.2`,
   `/data-releases`, `/data-releases/v2026.12.2`. Expect `7 of 7`, `matches_served: true`,
   `mismatched: []`, no index banner.
5. Mismatch fixture: copy `release-index-2026-12-23.json` to a scratch dir, replace the current
   release's oracle layer with `v2026.12.1`'s oracle layer (`oracle-v1-2026-12-23.sqlite`, sha
   `27b1e437…`), start with `--release-index <scratch copy>`; capture the same endpoints in `flag`
   mode (serve + banner + manifest false/`["oracle"]`) and `strict` mode (exit 2, stderr line, no
   bind). Delete the scratch copy. Never edit the real index.
6. Incomplete fixture: a temp copy with that layer's `sha256` removed (or a layer flag omitted from
   the command) — expect `ok: false`, `mismatched: []`, "could not be verified" wording, strict does
   not exit.
7. Density/detector: `python3 toolkit/scripts/density_budget.py --base <local> --budget
   toolkit/density-budget.json --json` (exit 0); `measure_html` before/after on `/data-releases`;
   `impeccable detect` at 1440×900 and 390×844 on both routes (all-match + mismatch fixture).
8. Report: boot lines observed (exact text), manifest JSON, strict exit code, Method M numbers,
   detector counts, startup timing, and the control-route hash note.

---

## 9. Out of scope (explicit)

- **Minting, editing, or auto-fixing releases; operator workflow; cadence enforcement.** The check
  reports and (in strict mode) refuses to start; it never writes the index or any artifact.
- **A freshness / age check**; "within one week" (GOAL done-when #3) is not measured here.
- **Historical pin verification** against files not on the machine.
- **New HTTP status semantics** for provenance (no 503/500 on data routes in default mode); **no new
  endpoint** (`/api/v1/health` or similar); **no new page**; **no site-wide banner**; **no drawer
  change** — unless one of E4's alternatives is ruled.
- **Changes to `/diff`** (`stale_vs_manifest`, its copy or layout) and to record pages / badges.
- **Release-record schema change** (D9) — no `rules_version` added to layer pins.
- **A density budget row** (default E10; the earlier deferred conversation stays deferred).
- **Background / periodic re-checking** (cron/watcher/re-check on SIGHUP) — boot evaluation + the
  existing request-time stat guard only.
- **S2's list-summary `served_check` and index `Matches served` column** (unless the orchestrator
  folds them into this slice; boundary in §4).
- **Any card creation, PR, merge, or push.** This brief is docs only.
- **Any client-capability claim** — none appears here; the client-capability ledger is unchanged.

---

## 10. Open decisions — WITH DEFAULTS (dwight ruling path, PLAN §17)

> Each decision below is a brief open decision with a stated default and evidence, ruleable by
> **dwight** under the PLAN §17 delegation (recorded in `DECISIONS-LOG.md`; owner may overturn).
> None proposes a rules-version bump, risk acceptance, legal/ToS change, or override of amy's
> BLESS/REFUSE.

**E1 — Failure behavior on a confirmed mismatch.**
Default: **honest degraded state (`flag` mode — serve + flag)**, plus `--pin-check=strict` as an
opt-in that exits `2` before binding. Evidence: the diff precedent serves a stale pin with a banner
(`diff_surface.py:162`); systemd `Restart=on-failure`/`RestartSec=2`/`StartLimitBurst=5`/10 s
(measured) would crash-loop then leave the unit failed on any metadata typo if fail-loud were
default; flags land on boot stderr, manifest, index, and detail. **Alternative:** fail-loud by
default (`strict` default, `flag` opt-out) — strongest "no wrong pin is ever served", at the cost of
site downtime + a failed unit until a release is minted and redeployed. A third option, 503 on data
routes, is rejected as default (breaks the read API for a provenance defect).

**E2 — Which states trigger the loud/gating behavior.**
Default: **only a confirmed `mismatch` triggers strict exit**; `incomplete`
(`unverified`/`not_checked`/`not_recorded`) always flags (`ok: false`, `matches_served: false`,
`mismatched: []`) but never exits; `all_match` is quiet. Evidence: D3/D6 keep "cannot confirm"
distinct from "confirmed different"; a missing optional layer or a record lacking a digest is not a
lie. **Alternative:** any `ok: false` triggers strict — rejected by default (crashes on incomplete
fixtures).

**E3 — When the check is evaluated.**
Default: **once at boot** (from the startup digest snapshot + one client `_meta` read) for the boot
decision/log/surface-consistent record; served surfaces (detail API, manifest, index) report the
same `served_checks` at request time via the S1 stat guard so all surfaces agree if a file changes
after boot (drift → `unverified`). **Alternative:** freeze the boot result and serve it verbatim
until restart (cheaper, but detail and manifest could then disagree after a drift; rejected by
default). Evidence: S1 D5 (snapshot + stat guard; 0.472 s / 235,393,024 B).

**E4 — Check surface.**
Default: **boot stderr line + `manifest.release.matches_served`/`mismatched` + `/data-releases`
index banner (only when `ok: false`) + S1's existing detail rows/status**; nothing else. **Alternatives
(not adopted by default):** add a `/api/v1/health` endpoint (new surface; none exists today —
`/api/v1/health` 404 observed); add a site-wide banner; add a drawer line in `_banner_html` on every
page (touches every route's HTML). Evidence: manifest is the existing machine-readable status surface
and the D7 contract; `/data-releases` is the entry point to the release record; the diff precedent
uses an envelope field + a page banner, not an endpoint.

**E5 — Manifest flag shape.**
Default: **the D7-ruled fields** on the existing `release` block: `matches_served` (`bool | null`) +
`mismatched` (`string[]`), request-time value equal to detail `served_check.ok` and the mismatch
labels; `null`/`[]` when no release index; existing keys unchanged and no new top-level block.
**Alternative:** embed the full `served_check` summary (`{ok, matched, total}`) or a top-level
`served_check`. Evidence: D7 already names these fields and §6.3 of the companion brief; avoid a
second name for one fact.

**E6 — Switch name and default.**
Default: **`--pin-check {flag,strict}`**, default `flag`, CLI only (no environment variable in this
slice); help text names both. **Alternative:** an env var (`NOTTHOTT_PIN_CHECK`) or another flag
name. Evidence: existing `serve` options are CLI flags (`cli.py:60–96`); env vars are used for DB
paths, not mode switches.

**E7 — Strict exit contract.**
Default: **exit code `2`** (same as the existing config/loader errors), the same mismatch sentence
on stderr, emitted **before** binding; no HTML, no file writes. Evidence: observed loader failure
(`notthott: release index unreadable (FileNotFoundError)`, `exit=2`, `server.py:8502–8504`);
systemd limits measured above. **Alternative:** a distinct exit code (e.g. `3`) — only if a caller
needs to distinguish pin failure from config failure.

**E8 — Index banner in the all-match / incomplete states.**
Default: **nothing added when `ok` is true**; render the muted status line when `ok` is false and no
mismatch; render the `bad` badge + clause on mismatch. **Alternative:** always show
`Pins vs served: N of M match.` on the index (+7 words; 181 → 188). Evidence: index is a list page
(181 reading words today); the S1 status line lives on the detail; mismatch-only keeps the index
density flat in the good state.

**E9 — Startup log stream and format.**
Default: **stderr, one line per boot, `notthott: pins vs served <id>: …`**, always printed when a
release index is attached (so the journal shows the check ran), silent when none is attached; flush
not left to stdout buffering. **Alternative:** log only on non-`ok`. Evidence: observed stdout
listening line is block-buffered when redirected and lost on SIGTERM without `-u`; stderr is
unbuffered and is where loader errors already go (`server.py:8502–8504`).

**E10 — Density budget row.**
Default: **none added**; record the measured Method M numbers in the card metadata/QA report
(D10 lineage). **Alternative:** add a regression anchor row for `/data-releases` at the post-change
value. Evidence: `toolkit/density-budget.json` has no `/data-releases` row today (11 rows read);
`density_budget.py` exits 0.

**E11 — No release index attached.**
Default: **no boot evaluation, no stderr line, no flag**; `manifest.release.matches_served: null`,
`mismatched: []`; `/data-releases` keeps the existing 503/404 paths; `/data-releases/{id}` detail
keeps S1's pre-existing behavior. **Alternative:** treat no index as an error — rejected (dev/test
and export-only runs must stay able to start without a release index; `--release-index` is
optional, `cli.py:93–96`).

---

## 11. Smallest first slice (one card proof)

**Card A (the smallest proof): boot pin preflight + failure policy + manifest flag.**
In `make_server`/`serve`: evaluate `releases.served_checks` once at boot from the S1 snapshot + one
client `_meta` read; print the stderr line; add `--pin-check {flag,strict}` (default `flag`; strict
exits `2` on `mismatch`); expose `release.matches_served` / `release.mismatched` on
`GET /api/v1/manifest`; OpenAPI `0.6.1 → 0.6.2` + regenerated JSON; tests + `scripts/verify_pin_preflight.sh`.
File-touch set: `toolkit/notthott/releases.py` (a small pure helper for the boot state / line if
needed; `served_checks` unchanged), `toolkit/notthott/server.py` (boot evaluation + stderr line +
exit in `serve`), `toolkit/notthott/diff_surface.py` (`release_manifest_block` inputs),
`toolkit/notthott/cli.py` (`--pin-check`), `toolkit/openapi.yaml` + `toolkit/notthott/data/openapi.json`,
`toolkit/tests/{test_data_releases,test_openapi_contract}.py` (plus a new test module if preferred),
`scripts/verify_pin_preflight.sh`.

Why it is the right proof: it turns "the pin is true" from a QA-by-hand promise into a boot-time
computation with a served machine-readable flag and an opt-in hard stop, without touching any page,
any route status, or the release record. A wrong pin becomes a stderr line + `matches_served: false`
on the manifest immediately at boot; S1's detail page already names both sides for the reader; the
index banner is the only user-facing addition left.

**Card B (tiny follow-on): `/data-releases` mismatch/incomplete banner** + density/detector evidence
(§3.3.3, AC-8, AC-14). Cut after Card A (or fold into Card A if the orchestrator prefers one card).

---

## Appendix A — measurements and commands (all run 2026-12-23 21:36–21:46 EST)

| claim | command / probe | result |
| --- | --- | --- |
| base anchor | `git rev-parse origin/main` / `git diff --stat 2bfacc1 origin/main` | `86f8d72`; docs-only delta (7 files) |
| local main vs origin | `git log --oneline -3` / `git ls-remote origin refs/heads/main` | local checkout `2bfacc1`; `origin/main` `86f8d72` |
| live deployed code | `curl -s …/api/v1/manifest` → `code.sha` | `86f8d721…` (matches origin/main) |
| S1 not on main / not live | `git branch -r --contains fd0d5c6` (empty) / detail API keys | absent; live detail has no `served_check` |
| S1 base gap | `git merge-base --is-ancestor 2bfacc1 fd0d5c6` | `1` (false) — S1 branch is before `#186`/`#187` code |
| live release | `curl …/api/v1/manifest` | `release = {id: v2026.12.2, created_at: 2026-12-24T01:38:45Z, policy: live_vs_era, diff_available: true}` |
| live list envelope | `curl …/api/v1/data-releases` | keys `[releases, total, page, page_size]`; current summary `[id, created_at, build, layers, diff_id]` |
| live diff envelope | `curl …/api/v1/diff?kind=item` | keys `[policy, diff, kinds, fields, skipped_tables, caveats]`; `diff.stale_vs_manifest false` |
| disk pins vs `v2026.12.2` | `sha256sum` on the six unit paths | 6 of 6 prefixes match the index (`88f9458a…, 83b2e297…, ba1ea638…, 86714c79…, 7dba40fe…, 7d53ae4b…`) |
| live density | `measure_html` via `toolkit/scripts/density_budget.py` | index 181/35/216 · detail v2026.12.2 284/32/316 · v2026.12.1 285/32/317 · `/` 235/0/235 |
| density budget rows | `toolkit/density-budget.json` | 11 rows; none for `/data-releases` / `/data-releases/{id}` |
| RED-1-shape probe (main + S1) | local server with patched temp index copy + unit six flags; curl probes; `PYTHONPATH` main then S1 worktree | both boot clean, no pin line; manifest/list/index silent on both; S1 detail shows mismatch + `served_check.ok false`; `/api/v1/health` 404 both |
| loader failure | `serve --release-index /nonexistent.json` | stderr `notthott: release index unreadable (FileNotFoundError)`, `exit=2` |
| startup stdout buffering | `timeout 4 … serve … > file` (no `-u`) vs `python -u` | no stdout without `-u`; listening line with `-u` |
| systemd limits | `systemctl --user show notthott-serve -p Restart -p RestartUSec -p StartLimitBurst -p StartLimitIntervalUSec -p NRestarts` | `Restart=on-failure`, `RestartSec=2s`, `StartLimitBurst=5`, `StartLimitIntervalUSec=10s`, `NRestarts=0` |
| S1 measured deltas | `t_154eeb9c` run metadata (bender; amy BLESS `t_997851ef`) | startup snapshot 6 files / 235,393,024 B / 0.472 s; index 181→181; detail 284→312 (+28), hidden 32→72, dom 316→384; detector 0/0/0/0; full suite 912 OK; OpenAPI 0.6.1 |
| token counts | `density_budget._count([...])` on the exact strings | badge 7, clause 8 (mismatch 15 → 196); incomplete 13 → 194; all-match status line 7 (unused by default on index) |
| code anchors | `git grep -n … origin/main` | `server.py:1225, 8388, 8411–8424, 8463, 8502–8505`; `releases.py:49, 76, 148`; `diff_surface.py:115, 140, 162, 427, 474, 498, 864, 922, 955`; `diff_store.py:170`; `manifest.py:69, 169`; `api_surface.py:183`; `routes.py:84, 93, 94`; `openapi.yaml:4, 3823, 3845, 4014`; `schema.py:26, 32`; `cli.py:60–96` |

## Appendix B — what would falsify this brief / change the design

- **S1's ported shape changes** (`served_checks` signature/names, `served_check` object shape): this
  brief's ACs are written against the ruled contract (five states, `ok = matched == total`, D7
  fields). Re-anchor names after S1 lands; do not fork the predicate.
- **The owner rules fail-loud by default (E1):** then the systemd unit's restart behavior becomes
  operational reality (5 restarts in ~10 s, then failed unit) and the deploy/ops notes need a line on
  how a strict failure is cleared (mint the corrected release, or pass `--pin-check=flag`).
- **The owner rules any `ok: false` exits (E2):** then a missing optional layer flag or a record
  without a digest would stop the server; the fixtures and copy change accordingly.
- **Artifacts are rewritten in place under a running server** (D5's recorded falsifier): the boot
  snapshot goes stale and request-time checks read `unverified` (E3's alternative rehash-on-change
  would be needed); today's ops pattern is build-once + read-only + restart-on-swap.
- **A release index is hot-swapped without restart** (loaded once in `make_server`): boot/log would
  reflect the old index; re-reading on SIGHUP is out of scope.
- **Manifest bytes are part of a pinned control baseline** (`control_route_hashes.json` includes
  `/api/v1/manifest`): adding fields changes that hash; if the decomposition verifier is re-run,
  re-baseline that entry explicitly (never hand-silence).
- **A health-check consumer appears** (monitoring needs 200/503 rather than reading the manifest):
  would reopen E4 for an `/api/v1/health` endpoint; none exists today (`/api/v1/health` 404).
- **The layer count grows** (10+ pins): the startup line's clause list grows linearly; keep one
  line, comma-separated, as specified; revisit only if the line becomes unreadable.
