# SELF-VERIFYING-RELEASE-PINS-BRIEF — a computed pin-vs-served check on /data-releases (QA-36 GREEN-1)

**Status:** discovery / shape brief only — no code, no cards, no push. This file is the only file
written.
**Date:** 2026-12-23 (measurements 20:40–21:10 EST).
**Task:** `t_19ca2fd3` (fry). Brief candidate from **QA-UX-ROUND-36 GREEN-1** (report
`docs/evidence/QA-UX-ROUND-36.md`, branch `qa/t_647c352c-round-36` @ `8677f8f`), adjudicated and carded in
triage `t_24ab4e6a`.
**Base anchor:** `origin/main` `f72c225` (`docs(QA): QA-UX-ROUND-36 report + triage footer, GAP
SWEEP 05 report + triage footer (#182)`). Line numbers below are on that base; the code files are
identical to `HEAD ab0feff` (`git diff --stat HEAD origin/main` = docs +
`toolkit/tests/control_route_hashes.json` only).
**Live state at write time:** `https://notthott.weedlun.me`, build `1.60.1.71619`
(`build_key 2544a6cb…`, hotfix `applied`), manifest `release.id = v2026.12.1`, **pre-fix**:
`/data-releases/v2026.12.2` → 404 and `manifest.release.id == v2026.12.1` (curl, today). The fix
card `t_aa04d9b4` (mint v2026.12.2, oracle v1.3) → verifier `t_8dbb9db4` → land `t_2a29d6e5` →
QA-42 `t_6c90208f` is in flight. **This brief is written to hold in both the broken and the fixed
state** — the mechanism is the deliverable, not the v2026.12.2 record.
**Read for this brief:** `notthott` skill (+ `references/site-design.md`), `impeccable`
`reference/shape.md`, `docs/evidence/DIFF-PAGE-BRIEF.md` §3.2/§4/§5/§6, `docs/evidence/PAGE-DENSITY-BRIEF.md` §4/§5/§8,
`docs/evidence/SERVED-DATA-BRIEF.md` §2/§3, `GOAL.md` done-when #3/#4, `PLAN.md` §17, `docs/evidence/QA-UX-ROUND-36.md`
§3/§9, `toolkit/notthott/{diff_surface,diff_store,releases,server,api_surface,manifest,schema}.py`,
`toolkit/openapi.yaml` `DataRelease*`, `toolkit/density-budget.json`,
`toolkit/tests/{test_data_releases,test_diff_page,test_openapi_contract}.py`, live
`https://notthott.weedlun.me`, `/home/ian/notthott-data/`, `systemctl --user cat notthott-serve`.

**Evidence labels:** **V** = observed today by a named command / file read; **I** = inference from
V; **D** = decision an owner must rule. **[SAID]** quotes the requester; **[INF]** is this brief's
interpretation — implementers may treat only §8's ACs as binding.

---

## 0. Verdict (read this first)

**Build it on the release detail page, from a digest the server already has in hand.**

- Every layer pin row on `/data-releases/{id}` gains a `Matches served` value computed by the
  server from the file it was started with for that layer: `yes` when
  `sha256(served file) == layer.sha256`; `no` when both digests exist and differ (naming the pin
  artifact and the served file); `not checked` / `not recorded` / `unverified` for the honest
  non-comparable states.
- One status line above the Build pin section carries the summary; a `bad` badge + both artifact
  names appear **only** when a pin mismatches. The build pin is checked in the same vocabulary
  (the direct analogue of `/diff`'s computed `stale_vs_manifest`), and the diff pin reuses the
  comparison `release_manifest_block` already performs.
- Additive API: `served_check` on `GET /api/v1/data-releases/{id}`; `matches_served` on the
  manifest `release` block; OpenAPI regenerated.
- **Smallest first slice:** detail page + detail API + tests, from a startup digest snapshot
  (measured 0.47 s for 235.4 MB; no request-path hashing).
- **What it does not do:** mint releases, check freshness/age, validate historical pins against
  files not on this machine, or change `/diff`.

---

## 1. The ask — said, decoded, inferred

### 1.1 [SAID] — verbatim

Card `t_19ca2fd3` body:

> The diff envelope computes `stale_vs_manifest` instead of asserting it — extend the same pattern
> to /data-releases: each layer row rendered with a computed "matches served: yes/no" (or the
> drawer stating e.g. "release pins oracle v1; served oracle v1.3", like the badge pin-gate
> drawer note in the data-release brief §5). It would have surfaced RED-1 on-page instead of
> requiring disk access, converting the cadence rule from a promise into a check. Produce a brief
> (fry `shape`): scope, ruled criteria draft, open decisions with defaults, density impact vs
> PAGE-DENSITY-BRIEF §8. This is a brief card only — no implementation, no code, no commit beyond
> the brief doc.

QA-UX-ROUND-36 §9, **GREEN-1 — self-verifying release pins (steal-worthy)**:

> The diff envelope computes `stale_vs_manifest` instead of asserting it — that pattern should
> extend to the release page: each layer row rendered with a computed "matches served: yes/no"
> (or the drawer stating `release pins oracle v1; served oracle v1.3` like the badge pin-gate
> drawer note in the brief §5). It would have surfaced RED-1 on-page instead of requiring disk
> access, and it converts the cadence rule from a promise into a check.

### 1.2 Decoded — what each phrase has to mean for the check to be real

| [SAID] phrase | Concrete requirement **[INF]** |
| --- | --- |
| "computes `stale_vs_manifest` instead of asserting it" | The status is derived at request time from the **process's own served state** (the file paths it was started with), never from a field the release record asserts about itself. A status that is stored in the release index, or a default `yes`, is not a check. |
| "each layer row rendered with a computed 'matches served: yes/no'" | One computed value per layer pin in the **reading path** of `/data-releases/{id}` (SSR, no JS) — not only in the drawer. |
| "or the drawer stating 'release pins oracle v1; served oracle v1.3'" | When a pin differs, the line names **both** sides: the pin's artifact and the served file. The wording follows the pin-gate grammar in `DIFF-PAGE-BRIEF` §5 (`diff pinned to <old>; served build <new>`). |
| "would have surfaced RED-1 on-page instead of requiring disk access" | The exact pre-fix state (release pins `oracle-v1-2026-12-23.sqlite` sha `27b1e437…`; server serves `oracle-v1.3-2026-12-23.sqlite` sha `ba1ea638…`) must render as a visible mismatch on the page and in the API. |
| "converts the cadence rule from a promise into a check" | The definition line on `/data-releases` ("Each release pins every input layer; re-pinned on every Forever build re-pin and on every layer re-import") stays a promise, but the page now **detects** when the current release no longer describes what is served. |
| "brief (fry `shape`): scope, ruled criteria draft, open decisions with defaults, density impact vs PAGE-DENSITY-BRIEF §8" | This document: §2–§7 scope + shape, §8 ruled criteria draft, §11 out of scope, §12 open decisions with defaults, §7 density impact, §13 smallest first slice. |

### 1.3 [INF] — settled vs this brief's interpretation

**Settled by the task (do not re-decide):** brief-only (no code, no cards); the trigger defect
is RED-1; the pattern to extend is the diff's computed `stale_vs_manifest`; the deliverable is a
brief with scope, ruled-criteria draft, open decisions with defaults, and density impact;
`notthott` skill loaded.

**This brief's interpretation (tagged D or I where it matters):**

- **Comparison basis = sha256 of the served file** (§3.1) — not `target_build` vs served build;
  measured: a build comparison would falsely flag 3 of today's 5 layer pins (§2.6).
- **"Served" = the paths this server process was started with** (§3.4) — the handler already
  holds all six (`db_path`, `world_db`, `oracle_db`, `eglink_db`, `annot_db`, `diff_db`).
- **Five-state vocabulary** (§3.2) — `match / mismatch / not_checked / not_recorded /
  unverified`, so an unconfirmable pin is never rendered `yes` and not silently called `no`.
- **The check describes the current release only** (§3.3; `current_release` = last record, the one
  `/api/v1/manifest` names). Historical releases legitimately differ from the served state.
- **Placement:** per-row in the layer blocks + one status line above Build pin; index page gets
  a column for the current row only (§4.4).
- **Cost control:** one digest snapshot at server start (mirrors the existing `diff_sha`
  computation) + a cheap size/mtime guard; no per-request full-file hashing (§3.4).

---

## 2. What exists today (measured on `f72c225` + the live site)

### 2.1 The release record and its surface

- **Private index** `/home/ian/notthott-data/release-index-2026-12-23.json` — one record,
  `v2026.12.1` (created `2026-12-23T20:59:37Z`), `build` (`wowf 1.60.1.71619`, key `2544a6cb…`,
  `enUS`, hotfix `applied`, `dbcache_sha256 0f6e676b…`), **5 layer pins** (`client, world, oracle,
  eglink, annot`, each with `artifact` + `sha256`, some with `commit`/`retrieved_at`), `diff`
  (`diff-forever-1601-71619-vs-era-1159`, sha `7d53ae4b…`, policy `live_vs_era`),
  `repin_trigger: build-pin-change`, `policy.diff_publish: live_vs_era`. **V** (file read).
- **Loader:** `releases.load_release_index` (`toolkit/notthott/releases.py:76`) validates the
  whole index at startup (id grammar `vYYYY.M.P`, uniqueness, monotonic `created_at`, enums);
  `current_release` (`releases.py:148`) = **last record**. `make_server` calls both and puts
  `release_releases` + `release_current` on the handler class (`server.py:8410-8413`, `8443-8444`).
- **`/data-releases`** index page — `_data_releases_index_html` (`diff_surface.py:498`): table
  columns `Release | Live build | Layers | Diff`; layer names summarised (`annot, client, eglink,
  oracle, world · 5 layer pins`); one muted line per row; "Where this came from" closed drawer.
  **V** (function read + live HTML).
- **`/data-releases/{id}`** detail — `_data_release_detail_html` (`diff_surface.py:538`): `<h1>`,
  a `rmeta` line (`Created … · re-pin trigger: … · policy: …`), **Build pin** (6 `.frow`s),
  **Layer pins** — one `.diff-section` per layer whose `<h2>` is the artifact name and whose
  `grid record-grid` carries 8 `.frow`s (`Layer, Artifact, Source type, Commit / release,
  Namespace, Target build, Retrieved at, sha256`), then **Diff artifact** (6 `.frow`s). **V**.
- **API:** `GET /api/v1/data-releases` → `_release_summary` (`diff_surface.py:474`: `{id,
  created_at, build, layers, diff_id}`) + `total/page/page_size`; `GET /api/v1/data-releases/{id}`
  → **the release record verbatim** (`handle_api_data_releases`, `diff_surface.py:857`).
  OpenAPI: `DataRelease` schema (`toolkit/openapi.yaml:3985`), `DataReleaseSummary` (`:3945`),
  `ReleaseBlock` (`:4014`), `info.version: 0.6.0` (`:4`). **V**.
- **Manifest:** `GET /api/v1/manifest` → `manifest.build_manifest` includes the additive
  `release` block from `release_manifest_block` (`diff_surface.py:427`, called at
  `api_surface.py:213`): `{id, created_at, policy, diff_available, note?}`. **V**.

### 2.2 What the served process actually knows

The serving unit's last `ExecStart` (`systemctl --user cat notthott-serve`, drop-in
`oracle-rare.conf` + `diff`/`release` drop-in) runs:

```
python3 -m notthott serve
  --db /home/ian/notthott-data/wowf-1.60.1.71619.sqlite
  --world-db /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite
  --oracle /home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite
  --eglink-db /home/ian/notthott-data/world-eglink-36695d33.sqlite
  --annot-db /home/ian/notthott-data/annot-cjber-2026-12-22.sqlite
  --diff-db /home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite
  --diff-policy live_vs_era
  --release-index /home/ian/notthott-data/release-index-2026-12-23.json
```

These paths become class attributes on the per-server `SliceHandler` (`server.py:7710-7727`,
populated in `make_server` at `server.py:8424-8451`): `db_path`, `world_db`, `oracle_db`,
`eglink_db`, `annot_db`, `diff_db`, plus `diff_sha` (sha256 of the diff file, computed once at
startup, `server.py:8414-8423`). **V**.

The served state the process can also read cheaply:
- client build: `_meta.build_version = "1.60.1.71619"`, `build_key = "2544a6cb…"`,
  `product = wowf`, `locale = enUS`, `dbcache_status = applied`,
  `dbcache_sha256 = 0f6e676b…` — `schema.meta(conn)` (`schema.py:32`); the diff page already uses
  `served_build = _served_build(conn)` (`diff_surface.py:633`). **V** (sqlite read).
- oracle rules: `oracle_meta.rules_version` from the served oracle DB → `manifest.oracle`
  (`api_surface.py:191-203`); live value **`1.3`**, `generated_at 2026-12-22T21:13:46.943492+00:00`.
  **V** (curl `/api/v1/manifest`).

### 2.3 The precedent: `/diff` computes `stale_vs_manifest`, it does not assert it

- `DiffStore.stale_vs_manifest(served_build)` (`diff_store.py:170`): `True` when the artifact's
  live pin version ≠ the served manifest build, **and an unknown served build counts as stale**
  ("an unconfirmed pin must never render as current"). **V**.
- Envelope: `_diff_envelope` → `"stale_vs_manifest": store.stale_vs_manifest(served_build)`
  (`diff_surface.py:140`). Page: `_diff_page_html` recomputes it (`:162`) and, when stale,
  renders one `annot-line` with a `bad` badge **`Stale diff pin`** and the copy *"This diff is
  pinned to live build {live_v}; this server serves {served_build}. The page renders the pinned
  diff it holds — it does not describe the served build."* (`:179-186`). QA-36 §1 verified it
  computed: `stale_vs_manifest: false` with the live pin 1.60.1.71619 == served build. **V**.
- This is the exact pattern the card asks to extend; **the release page has no analogue yet**.

### 2.4 The release surface already has one partial computed check

`release_manifest_block` (`diff_surface.py:427`) already cross-checks the release's **diff** pin
against the attached diff artifact: when `rel.diff.sha256` (or `id` vs file stem) does not equal
`diff_sha`/stem it sets `diff_available: false` and `note: "release diff pin does not match the
attached diff artifact"`; tests cover it (`test_data_releases.py:255
test_manifest_diff_pin_cross_checked`). **V**.

But: (a) it covers **only the diff pin**; (b) the result surfaces only as
`diff_available` + a manifest `note`, **not per pin on the release page**; (c) the comparison is
inline in `release_manifest_block` (id-or-sha fallback), not a shared check. Extending means
generalising this into one check function used by manifest + page + API.

### 2.5 The defect this would have caught (RED-1, re-measured today)

| Pin | Release pin (`release-index-2026-12-23.json`) | Served file (`sha256sum`) | Verdict |
| --- | --- | --- | --- |
| client | `wowf-1.60.1.71619.sqlite` `88f9458a…` | `wowf-1.60.1.71619.sqlite` `88f9458a…` | **match** |
| world | `world-questie-5a68449a377a-v2.sqlite` `83b2e297…` | same `83b2e297…` | **match** |
| **oracle** | **`oracle-v1-2026-12-23.sqlite` `27b1e437…`** | **`oracle-v1.3-2026-12-23.sqlite` `ba1ea638…`** | **MISMATCH** |
| eglink | `world-eglink-36695d33.sqlite` `86714c79…` | same `86714c79…` | **match** |
| annot | `annot-cjber-2026-12-22.sqlite` `7dba40fe…` | same `7dba40fe…` | **match** |
| diff | `diff-forever-1601-71619-vs-era-1159` `7d53ae4b…` | same `7d53ae4b…` | **match** |

**V** — `sha256sum` of the paths above + the index read + `manifest.oracle.rules_version = 1.3`
(the v1 oracle's `oracle_meta.rules_version` is `1`; the v1.3 file's is `1.3`). This is QA-36
RED-1 exactly: the release page's oracle pin names a file that is **not** what the server is
serving, while the page's definition line promises every layer is re-pinned on re-import. QA-36
needed `sha256sum` on disk + `systemctl --user cat notthott-serve` to find it. **This is the
sentence the proposed check would have printed on the page:** `oracle: release pins
oracle-v1-2026-12-23.sqlite; this server serves oracle-v1.3-2026-12-23.sqlite`.

### 2.6 What the values force: `target_build` is not a served match

Layer pins carry `target_build` — the build each layer's *source* was pinned at — and it is **not**
the served build for most layers today:

| layer | pin `target_build` | served build | build compare would say |
| --- | --- | --- | --- |
| client | 1.60.1.71619 | 1.60.1.71619 | yes |
| world | 1.60.1.69893 | 1.60.1.71619 | **false no** |
| oracle | 1.60.1.71619 | 1.60.1.71619 | yes |
| eglink | 1.60.1.71542 | 1.60.1.71619 | **false no** |
| annot | 1.60.1.71542 | 1.60.1.71619 | **false no** |

**V** values from the index, **I** the false-no consequence (3 of 5 pins). A build/version
comparison is the wrong predicate for layer pins; **file identity (sha256) is the only honest
"matches served"**, and it is the measurement that actually catches RED-1. (For the *build* pin
the comparison is the build version/key against `_meta`, which is exactly `stale_vs_manifest`'s
predicate.)

### 2.7 What the server does not know (limits to state on the page, not to paper over)

- It knows nothing about artifacts it was not started with (no directory scan, no projects).
- It knows the **current** served file, not the history: a historical release's pins cannot be
  verified against a file that is no longer served.
- It cannot see whether a layer was re-imported to a byte-identical file (nothing to detect —
  and nothing to re-pin).
- It does not measure release age / the one-week cadence clock (GOAL done-when #3) — only
  whether the current record's pins equal what is served.
- The startup digest is of the file **at server start**; a swap under a running process is out
  of the normal ops path (new files get new names + a restart) but is guarded (see §3.4).

---

## 3. What "matches served" means — the check definition

### 3.1 Pin → served counterpart → predicate

| pin | release value | served counterpart (handler attr) | predicate | note |
| --- | --- | --- | --- | --- |
| build | `build.version`, `build.build_key` | `_meta.build_version`, `_meta.build_key` from `db_path` (`schema.meta(conn)`) | string equality (normalised build) | the release-level analogue of `stale_vs_manifest` |
| client | `layers[client].sha256` | `sha256(db_path file)` | digest equality | |
| world | `layers[world].sha256` | `sha256(world_db file)` | digest equality | |
| oracle | `layers[oracle].sha256` | `sha256(oracle_db file)` | digest equality | the RED-1 detector |
| eglink | `layers[eglink].sha256` | `sha256(eglink_db file)` | digest equality | |
| annot | `layers[annot].sha256` | `sha256(annot_db file)` | digest equality | |
| diff | `diff.id`, `diff.sha256` | `diff_db` path + `diff_sha` (existing startup digest) | same comparison as `release_manifest_block` | keeps `diff_available` in one source |

The layer key → handler attribute mapping is one small dict in `server.py`/`releases.py`:
`client→db_path, world→world_db, oracle→oracle_db, eglink→eglink_db, annot→annot_db,
diff→diff_db`. A layer key the server has no path for is **`not checked`** (§3.2), never `no`.
**I** (mechanism), **V** (attributes exist, §2.2).

### 3.2 Result vocabulary (five states; only `match` renders `yes`)

| status | when | renders (default copy, §5.4) | token |
| --- | --- | --- | --- |
| `match` | pin digest == served digest (or build key equal) | `Matches served: yes` | neutral / `good` text |
| `mismatch` | both values exist and differ | `Matches served: no — release pins <pin artifact>; this server serves <served artifact>` | `bad` |
| `not_checked` | the release is not the current one **or** the server has no path for that layer | `not checked — this server does not serve this layer` / `not checked — not the current release` | neutral muted |
| `not_recorded` | the pin carries no `sha256` (or no build value) | `not recorded` | amber |
| `unverified` | the served digest cannot be computed (file unreadable, changed since server start) | `unverified — served file changed since server start` / `unverified — served digest unreadable` | amber |

Rules: `matched` counts `match` only; `ok = (matched == total)`; `unverified`/`not_checked`/
`not_recorded` are **not** `yes` and are never folded into `no` (default — see D3 for the diff's
stale-on-unknown alternative). When the pin artifact name and the served file basename are the
**same**, the mismatch copy adds the first 8 hex of both sha256 values so the reader sees the
difference (`… release pins oracle-x.sqlite sha256 27b1e437…; served oracle-x.sqlite sha256
ba1ea638…`). **I** default; copy is D4/D8.

### 3.3 Which release the check describes — the current one only

`current_release` is the last index record (loader enforces monotonic `created_at`,
`releases.py:148`) and is the release `/api/v1/manifest` names (`release.id`). A release that is
no longer last is **historical**: its pins are expected to differ from what is served now.
Default: the check is computed **for the current release only**; on a non-current release the
detail page shows `This is not the current release; the served check applies to v<current>.` and
the API sets `release_current: false` with `checks: []`. **I**; D2.

### 3.4 Where the served truth comes from, and what it costs

- **Startup snapshot.** In `make_server`, after the handler class is built, hash each served
  path that exists (the same way `diff_sha` is computed today at `server.py:8414-8423`): 6
  files, **235,393,024 B** total on today's live set, **0.47 s** measured
  (`sha256` loop, warm page cache, `time`). Store `served_digests: {layer: {path, name, sha256,
  size, mtime_ns}}` on the handler class. Computed **only when a release index is attached**
  (otherwise zero cost). **V** (timing measured) / **I** (wiring).
- **Stat guard (cheap, no rehash).** At request time, `os.stat` each served path; if
  `(size, mtime_ns)` differs from the snapshot the layer renders **`unverified — served file
  changed since server start`** (a restart re-snapshots). No full-file hashing on the request
  path (235 MB/request would be seconds). **I**; D5.
- The digest is of the file the process was started with — the same measurement QA/operators run
  with `sha256sum` (§2.5). A SQLite file with an uncheckpointed WAL could hash differently; the
  artifacts are build-once + read-only in ops, and the guard catches a change after start.

### 3.5 Counts (for the summary line)

`total = 1 (build) + len(layers) + (1 if diff else 0)` → **7** for v2026.12.1 today. `matched` =
number of `match`. `ok` = `matched == total` (only true when nothing is `mismatch`,
`not_checked`, `not_recorded`, or `unverified`). **I**; D6.

---

## 4. Shape — job, audience, outcome, direction

### 4.1 Job and audience

- **Who arrives:** a reader who clicked **Data releases** (nav or footer) to test the page's
  claim that the release pins "every input layer" — a skeptical player, a self-hoster, or a QA
  verifier. Today the only way to test it is shell access (`systemctl`, `sha256sum`), exactly
  the cost QA-36 paid to find RED-1.
- **State of mind:** *"can I believe this page?"* — they are checking the provenance record
  against the thing it describes.
- **Mode:** Read (understand a record) with a verification task: confirm or refute that the
  current release describes what this server is serving.
- **Secondary reader:** the operator / QA, who want the answer as a glanceable status and, in
  the API, a machine-readable value.

### 4.2 Outcome and proof

- **Primary outcome:** in one glance a reader knows whether the *current* release describes the
  served state; if not, the same block names **which** pin differs and **what** the server is
  serving instead (one sentence, no shell).
- **Proof:** the per-pin computed status equals `sha256(served file) == pin.sha256`; on the
  pre-fix record the page prints `oracle: release pins oracle-v1-2026-12-23.sqlite; this server
  serves oracle-v1.3-2026-12-23.sqlite`; page values == API values; a fixture reproduces it.
- **Success looks like:** the next QA round records the RED-1 sentence from `curl` of the page,
  with no disk access. The cadence promise is a check, not a claim.

### 4.3 Selected direction

**Make the pin check a line in the reading path, like `/diff`'s stale banner — not a footnote.**
The design language (`references/site-design.md`) is calm, provenance-as-aesthetic, no badge
shouting: so the normal (all-match) state is a quiet muted line and per-row `yes`; the
exceptional (mismatch) state is the only thing that raises its voice, in the same `bad` badge
`/diff` already uses. The method (digest at server start, what `not checked`/`unverified` mean)
lives in the existing `Where this came from` drawer, not in the reading path.

Not chosen: drawer-only (would not have surfaced RED-1 at a glance — defeats the card); a new
page or section (the check belongs to the record it describes); a big coloured status box (the
site's language is restraint; a `bad` badge + one line is the existing stale-pin idiom).

### 4.4 Interaction and layout (detail first; index optional)

**Detail page `/data-releases/{id}`** (after the `rmeta` line, before `Build pin`):
1. **Status line** — one `.annot-line`. All match: `<span class="muted">Pins vs served: 7 of 7
   match.</span>`. Any mismatch: `<span class="badge bad">Release pins do not match served
   data</span> <span class="muted">oracle: release pins …; this server serves ….</span>` (one
   `label: pin …; served …` clause per mismatched pin, comma-separated).
   Some `unverified`: `Pins vs served: 6 of 7 match; 1 could not be verified (oracle).`
2. **Build pin** section: prepend one `.frow` `Matches served` → `yes` / `no — …`.
3. **Layer pins**: **first `.frow` in each layer's grid** is `Matches served` → the value (the
   reader hits it before the eight provenance rows, not after them).
4. **Diff artifact** section: prepend the same `.frow`.
5. `Where this came from` drawer: a muted method note (hidden words, not reading) — *"Matches
   served compares each pin's sha256 with the sha256 of the file this server was started with
   for that layer (computed at server start); a pin that cannot be compared renders not checked,
   an unreadable or changed digest renders unverified."*

**Index page `/data-releases`**: add a 5th column **`Matches served`**; the current release row
shows `7 of 7` (or `6 of 7` with a `warn` badge), older rows show `—` (muted). Header + cell
copy only; no change to the four existing columns. (Slice 2; D4.)

**No interaction, no JS.** Everything is in the SSR HTML (`<details>` stays closed; `curl` sees
it). No new controls, no focusable elements, no status-code change (200 stays 200).

### 4.5 States and ranges (what the page must survive)

- all pins match (the fixed state after v2026.12.2) → quiet line, every row `yes`;
- one layer mismatches (RED-1 shape) → `bad` banner + oracle row `no` + both names;
- a release with **no diff** (`diff: null`) → `total` = build + layers; diff row `not recorded`;
- a release with **fewer layers** (fixtures: 1–2 layers) → `total` = 1 + len(layers);
- the server started **without** one layer flag → that layer `not checked`;
- a pin with **no sha256** → `not recorded`;
- served file **unreadable** or **changed since start** → `unverified`;
- **non-current** release id → the note, no yes/no;
- **no release index** attached → existing 503 page unchanged (no check line);
- **malformed/unknown id** → existing 404 unchanged.

---

## 5. What the page shows — anatomy, copy, and where it must not go

### 5.1 Detail page — before (V, current live HTML)

```
<h1>v2026.12.1</h1>
<p class="rmeta">Created 2026-12-23T20:59:37Z · re-pin trigger: build-pin-change · policy: live_vs_era</p>
<div class="diff-section"><h2>Build pin</h2> 6 frows </div>
<div class="diff-section"><h2>Layer pins</h2>
  <div class="diff-section"><h2>oracle-v1-2026-12-23.sqlite</h2>
    <div class="grid record-grid"> Layer · Artifact · Source type · Commit / release · Namespace
      · Target build · Retrieved at · sha256 </div></div> … 4 more … </div>
<div class="diff-section"><h2>Diff artifact</h2> 6 frows </div>
<details><summary>Where this came from</summary> … </details>
```

### 5.2 Detail page — after (default copy; all-match case shown for `yes`)

```
<p class="annot-line"><span class="muted">Pins vs served: 7 of 7 match.</span></p>          ← NEW
… Build pin:  <div class="frow"><div class="fl">Matches served</div><div class="fv">yes</div></div>   ← NEW (first row)
… each Layer block: same frow first, value yes | no — … | not recorded | not checked — … | unverified — …
… Diff artifact: same frow first
```

Mismatch case (the RED-1 shape — the whole point):

```
<p class="annot-line"><span class="badge bad">Release pins do not match served data</span>
<span class="muted">oracle: release pins oracle-v1-2026-12-23.sqlite; this server serves oracle-v1.3-2026-12-23.sqlite.</span></p>
… oracle row: <div class="fl">Matches served</div><div class="fv">no — release pins oracle-v1-2026-12-23.sqlite; this server serves oracle-v1.3-2026-12-23.sqlite</div>
```

### 5.3 Index page column (Slice 2)

`<th>Matches served</th>`; current row `<td>7 of 7</td>` (all match) or `<td><span class="badge
warn">6 of 7</span></td>`; non-current rows `<td class="muted">—</td>`. Cell links nowhere; the
release id link already goes to the detail page.

### 5.4 Copy table (state → default string). Owner may rule wording (D8), not the states.

| where | state | default string |
| --- | --- | --- |
| row label | — | `Matches served` |
| row value | match | `yes` |
| row value | mismatch | `no — release pins <pin artifact>; this server serves <served basename>` (add `sha256 <first8>…` on both when names are equal) |
| row value | not checked (no served path) | `not checked — this server does not serve this layer` |
| row value | not checked (non-current) | `not checked — not the current release` |
| row value | not recorded | `not recorded` |
| row value | unverified | `unverified — served file changed since server start` / `unverified — served digest unreadable` |
| status line | all `match` | `Pins vs served: 7 of 7 match.` |
| status line | any mismatch | badge `Release pins do not match served data` + `<label>: release pins <artifact>; this server serves <basename>.` per mismatched pin |
| status line | no mismatch, some unverified | `Pins vs served: 6 of 7 match; 1 could not be verified (oracle).` |
| non-current note | release not current | `This is not the current release; the served check applies to v<current>.` |
| index column | current row | `7 of 7` / `6 of 7`; older rows `—` |
| drawer | method note | plain-English digest + `not checked`/`unverified` meaning (as §4.4) |

### 5.5 What the copy must never do

- **No world-layer values** (names, ids beyond pins, counts of items/NPCs). Everything added is
  meta/prose: status words, artifact basenames, sha256 prefixes, build strings.
- **No overclaim:** do not write "verified", "trusted", "current" where the check only says the
  pin matches the served file. "Matches served: yes" is a statement about **equality of two
  digests**, not about data quality.
- **No ship-date / freshness claim:** the check compares identity, not age; it does not say "fresh".
- **No new colour tokens:** reuse `.badge bad/good/warn`, `.annot-line`, `.frow/.fl/.fv`.

---

## 6. API surface (additive only under v1)

### 6.1 `GET /api/v1/data-releases/{id}` — add `served_check`

The release object stays verbatim; a new top-level key is added:

```json
"served_check": {
  "release_current": true,
  "ok": false,
  "matched": 6,
  "total": 7,
  "checks": [
    {"pin": "build",  "label": "build",  "status": "match",    "release": "1.60.1.71619",                  "served": "1.60.1.71619"},
    {"pin": "layer",  "label": "client", "status": "match",    "release": "wowf-1.60.1.71619.sqlite",      "served": "wowf-1.60.1.71619.sqlite"},
    {"pin": "layer",  "label": "world",  "status": "match",    "release": "world-questie-5a68449a377a-v2.sqlite", "served": "world-questie-5a68449a377a-v2.sqlite"},
    {"pin": "layer",  "label": "oracle", "status": "mismatch", "release": "oracle-v1-2026-12-23.sqlite",   "served": "oracle-v1.3-2026-12-23.sqlite",
     "release_sha256": "27b1e437…", "served_sha256": "ba1ea638…"},
    {"pin": "layer",  "label": "eglink", "status": "match",    "release": "world-eglink-36695d33.sqlite", "served": "world-eglink-36695d33.sqlite"},
    {"pin": "layer",  "label": "annot",  "status": "match",    "release": "annot-cjber-2026-12-22.sqlite", "served": "annot-cjber-2026-12-22.sqlite"},
    {"pin": "diff",   "label": "diff",   "status": "match",    "release": "diff-forever-1601-71619-vs-era-1159", "served": "diff-forever-1601-71619-vs-era-1159"}
  ]
}
```

- `status` ∈ {`match`, `mismatch`, `not_checked`, `not_recorded`, `unverified`}.
- `release` = the pin's artifact name (or build version); `served` = the served file's basename
  (or build version); `release_sha256`/`served_sha256` full values when a digest exists.
- Non-current release: `{"release_current": false, "ok": null, "matched": null, "total": null,
  "checks": []}`.
- No release index attached → the endpoint keeps today's 503 (`releases_not_configured`).

### 6.2 `GET /api/v1/data-releases` — summary

`_release_summary` for the **current** release gains the same summary fields
(`served_check: {release_current, ok, matched, total}` — the `checks` array is on the detail
endpoint only); older rows carry no `served_check` key. `DataReleaseSummary` schema extended
(additive, not required).

### 6.3 `GET /api/v1/manifest` — `release.matches_served`

The existing `release` block (`{id, created_at, policy, diff_available, note?}`) gains:

- `matches_served`: `true` only when the current release's `served_check.ok` is true; `false`
  when any mismatch/unverified/not-recorded; `null` when no release is recorded. Additive,
  existing keys unchanged (`test_manifest_contract` must stay valid plus new assertions).

Optional (D7): `mismatched: ["oracle"]` list. Default: include it — cheap and machine-readable.

### 6.4 OpenAPI (never hand-merged)

Edit `toolkit/openapi.yaml` (`DataRelease.served_check`, `DataReleaseSummary.served_check`,
`ReleaseBlock.matches_served`/`mismatched`, bump `info.version` 0.6.0 → **0.6.1** additive),
run `python toolkit/scripts/generate_openapi_json.py`, commit both `toolkit/openapi.yaml` and
`toolkit/notthott/data/openapi.json`; extend `toolkit/tests/test_openapi_contract.py`. CI drift
guard (`.github/workflows/ci.yml`) must stay green. Existing path/field contracts unchanged.

---

## 7. Density impact vs PAGE-DENSITY-BRIEF (measured)

### 7.1 Measured today (Method M, `toolkit/scripts/density_budget.py::measure_html`, live HTML)

| route | reading | hidden-in-closed-details | dom | closed details |
| --- | ---: | ---: | ---: | ---: |
| `/data-releases` | **168** | 35 | 203 | 1 |
| `/data-releases/v2026.12.1` | **284** | 32 | 316 | 1 |
| `/diff` (control, unchanged) | 1,388 | 324 | 1,712 | 2 |

**V** — measured today on `https://notthott.weedlun.me` with the repo's own `measure_html`; the
index numbers reproduce QA-36 §6 (168 / 35 / 203). `toolkit/density-budget.json` has **no row**
for either route (`routes` = the 11 listed in §4.1; confirmed by JSON read).

### 7.2 Projected addition (word-by-word, Method M token count of the default copy)

| addition | all-match | mismatch state |
| --- | ---: | ---: |
| status line | 7 words (`Pins vs served: 7 of 7 match.`) | 15 words (badge 7 + clause 8 for one mismatch) |
| 7 × `Matches served` label (2 words each) | 14 | 14 |
| 7 × value (`yes` = 1 word) | 7 | 6 × 1 + oracle clause 9 = 15 |
| **detail total** | **+28 → 312** (+9.9 %) | **+44 → 328** (+15.5 %) |
| index: header `Matches served` (2) + cell `N of M` (3) | **+5 → 173** (+3.0 %) | **+5 → 173** (+3.0 %) |

**V** (token counts computed on the exact strings) / **I** (which strings will be used). The
drawer method note adds ~35 hidden words (`hidden_in_closed_details`), **not** reading words.

### 7.3 Gate status and what PAGE-DENSITY-BRIEF §8 implies

- **No gate row exists** for `/data-releases` or `/data-releases/{id}`; nothing to breach.
  `density_budget.py` exits 0 today and will continue to (unchanged budget file). **V**.
- **YELLOW-3 (QA-36)** recorded `/diff` 1,388 reading and deferred any gate-row / re-baseline
  conversation to "any future gate-row proposal". **Default: do not add a gate row in this
  slice** (D10) — record the measured post-change numbers in the card/QA so a future proposal
  starts from real values. If a row is ever added, the honest shape is a regression anchor at
  the post-change value (there is no owner ≤ cap for these meta routes; the record-page ≤800
  cap would not bind at ~330).
- **§8 rulings applied** (all six adopted 2026-12-23):
  1. *"slim = reading density, not payload bytes"* → the added words are counted in reading
     and reported; payload growth (~1–2 KB of HTML) is reported honestly, not a gate.
  5–6. *render in disclosure only / keep measure queries behind the disclosure* → the **verdict**
     stays in the reading path on purpose (a hidden check would not have surfaced RED-1); the
     **method** (digest at start, state meanings) goes in the existing closed drawer.
  Global criterion 6 (no world-layer text) → every added string is meta/prose (§5.5).
- The added copy is ~10–16 % of a 284-word page and stays an order of magnitude below the
  ≤800 record-page cap; the index rises 168 → ~173.

---

## 8. Ruled criteria draft (draft for owner ruling; each is checkable)

> "Ruled" = the owner accepts/adjusts these; the implementer executes them as written. Every
> number below is on the deployed SHA + the repo tests.

**Definition and computation**

- **AC-1 — Computed, not asserted.** For a layer pin, `matches served` is the server's equality
  of `layer.sha256` with the sha256 of the file at the path this server was started with for
  that layer (`db_path`, `world_db`, `oracle_db`, `eglink_db`, `annot_db`). It is computed from
  the process's own wiring at request time — never read from the release record, never from
  `target_build`. A test asserts the status changes when the served path's file changes but the
  record does not.
- **AC-2 — Vocabulary.** Five statuses render distinctly: `match` → `yes`; `mismatch` → `no`;
  `not_checked` (layer not served, or release not current); `not_recorded` (pin lacks sha256);
  `unverified` (digest uncomputable). Only `match` renders the word `yes`; no unknown state is
  counted in `matched`; `ok` is true only when `matched == total`.
- **AC-3 — RED-1 proof (both directions).** With a release record pinning
  `oracle-v1-2026-12-23.sqlite` (sha `27b1e437…`) and a server started with
  `--oracle …/oracle-v1.3-2026-12-23.sqlite` (sha `ba1ea638…`), `/data-releases/<id>` contains the
  line `oracle: release pins oracle-v1-2026-12-23.sqlite; this server serves
  oracle-v1.3-2026-12-23.sqlite.` and the oracle row reads `no`. With a record whose five layer
  pins equal the served files, every layer row reads `yes` and no `bad` badge is rendered. Both
  are test fixtures; the live check is recorded by the next QA round on the deployed build.
- **AC-4 — Placement (SSR, JS off).** The detail page carries: a `.frow` `Matches served` as the
  **first** row of each layer block, of the Build pin block and of the Diff artifact block; and a
  status line in an `.annot-line` between the `rmeta` line and `Build pin`. `/data-releases`
  gains a `Matches served` column whose current row reads `N of M` and whose other rows read
  `—`. All of it is present in `curl` HTML with no JavaScript.
- **AC-5 — Build and diff pins in the same vocabulary.** The build pin compares
  `build.version`/`build.build_key` with the served `_meta` (`build_version`/`build_key`); the
  diff pin uses the **same** comparison that sets `manifest.release.diff_available` (one shared
  function; a diff-pin mismatch still yields `diff_available: false` + the existing `note`).
- **AC-6 — Current release only.** For a release that is not the last record: the detail page
  shows `This is not the current release; the served check applies to v<current>.` with no
  yes/no rows; the API returns `release_current: false`, `ok/matched/total: null`, `checks: []`.
  The current release (last record) is the one `/api/v1/manifest` names.

**Surface and API**

- **AC-7 — API additive + parity.** `GET /api/v1/data-releases/{id}` includes `served_check`
  (`release_current`, `ok`, `matched`, `total`, `checks[{pin, label, status, release, served,
  release_sha256?, served_sha256?}]`); the list summary for the current release includes
  `served_check` summary; `GET /api/v1/manifest` `release` block includes `matches_served`
  (bool, `null` when no release) and `mismatched` (list of labels). Every value rendered on the
  page equals the API value for the same pin (a test compares page text to API per status).
  Existing released fields are unchanged (additive only).
- **AC-8 — Spec and contracts.** `toolkit/openapi.yaml` updated (schemas above,
  `info.version` 0.6.0 → 0.6.1), `toolkit/notthott/data/openapi.json` regenerated (repo copy ==
  served), `toolkit/tests/test_openapi_contract.py` covers the new fields; CI drift guard green.
- **AC-9 — Honest states.** A mismatch names both sides, and adds the first 8 hex of both
  sha256 values when the two artifact names are equal; `not recorded` renders in the amber
  missing token; `not checked` and `unverified` render as neutral/amber distinct from `yes` and
  `no`. No unknown state is ever shown as `yes`.

**Cost, regression, density**

- **AC-10 — Startup cost, no request-path hashing.** Served digests are computed at most once
  per server start (snapshot); a request does `os.stat` per served path only, and marks the
  layer `unverified — served file changed since server start` if `(size, mtime_ns)` drifted.
  Startup time on the live data set reported; measured baseline for 235.4 MB here: 0.47 s.
  A test counts hash calls (no per-request hashing).
- **AC-11 — Regression.** `test_data_releases.py`, `test_diff_page.py`,
  `test_openapi_contract.py` pass; no existing expectation loosened; `manifest.release
  .diff_available` semantics unchanged; `/diff` HTML and `stale_vs_manifest` unchanged;
  `/data-releases` 503 (no index) and 404 (unknown id) paths unchanged; CORS GET/HEAD unchanged.
- **AC-12 — Density + detector.** Method M reading words measured before/after on
  `/data-releases` and `/data-releases/v2026.12.1` and the delta reported (expected: index
  168 → ~173; detail 284 → ~312 all-match / ~328 mismatch); `toolkit/density-budget.json`
  unchanged (no new row); `density_budget.py` exit 0; `impeccable detect --json` 0 findings at
  1440×900 and 390×844 on both routes (baseline today: 0 / 0 / 0 / 0 per QA-36 §5).
- **AC-13 — Copy classification.** Every added string is meta/prose; no world-layer values, no
  ship-date/freshness claim, no "verified/trusted" overclaim; existing palette tokens reused.
- **AC-14 — QA gate for the next round.** The QA round on the deployed build records, from
  `curl` with JS off: each layer's `Matches served` value, the status line, the API
  `served_check` object, page↔API equality, `manifest.release.matches_served`, and (once
  v2026.12.2 is live) that the fixed state reads all-match. RED-1's exact sentence must be
  reproducible from a deliberately mismatched fixture (AC-3).

---

## 9. Slice plan (if the owner cuts cards)

**S1 — core: served digests + detail page + detail API + tests (one card, the smallest proof).**
File-touch set: `toolkit/notthott/releases.py` (pure `served_checks(release, served, digests)`
returning checks + summary — no I/O), `toolkit/notthott/server.py` (in `make_server`: hash the
served layer paths once, reuse/extend the `diff_sha` block, attach `served_digests` +
`(size, mtime_ns)` snapshot to the handler class), `toolkit/notthott/diff_surface.py`
(`_release_served_check(handler, rel)`; detail page rows + status line; `served_check` in the
detail response; `release_manifest_block`'s diff comparison rewired to the shared function without
changing `diff_available` semantics), `toolkit/openapi.yaml` + `toolkit/notthott/data/openapi.json`
(DataRelease.served_check, 0.6.1), `toolkit/tests/test_data_releases.py` (fixtures: all-match,
oracle-mismatch = RED-1 shape, layer-without-served-path, no-sha pin, non-current),
`toolkit/tests/test_openapi_contract.py`.
Stop conditions: AC-1…AC-5, AC-7, AC-9, AC-10, AC-11, AC-12, AC-13 green; page↔API parity test.

**S2 — index + manifest.** `served_check` summary in `_release_summary` +
`/api/v1/data-releases` list; `Matches served` column in `_data_releases_index_html`;
`release.matches_served`/`mismatched` in `release_manifest_block` + `ReleaseBlock` schema;
`test_manifest_release_block_*` extended; AC-4 (index part), AC-6, AC-7 (manifest part).

**S3 — optional / not cut.** Density gate row for the two routes (owner D10), release-record
schema gains `rules_version` on the oracle layer (D9), a release-age/freshness check.

**Not sliced:** anything in §11 (out of scope).

---

## 10. Verification protocol (for whoever implements)

1. Work in the card's worktree from the card base; commit by explicit path only; one commit per
   slice; verify `git show --stat HEAD` lists only files you touched.
2. Run `python -m unittest toolkit.tests.test_data_releases toolkit.tests.test_diff_page
   toolkit.tests.test_openapi_contract` (plus the full suite once) — record the counts.
3. `python toolkit/scripts/generate_openapi_json.py` then diff the generated file against the
   committed one (must be identical).
4. Run the server locally against the live artifact set **with the real release index**
   (`--release-index /home/ian/notthott-data/release-index-2026-12-23.json` + the six layer
   flags from the unit) and capture: `/data-releases/v2026.12.1` HTML, `/api/v1/data-releases/
   v2026.12.1` JSON, `/api/v1/manifest`. On the pre-fix index the oracle row must read `no` and
   the status line must name both oracle files. (Read-only probes; do not edit the index.)
5. Density: `python3 toolkit/scripts/density_budget.py --base <local> --budget
   toolkit/density-budget.json --json` (exit 0) + `measure_html` before/after on both routes;
   `impeccable detect` at 1440×900 and 390×844 on both routes.
6. Report: the numbers (reading/hidden/dom before→after), the startup-hash timing, and the
   exact mismatch sentence observed. Do not write the post-fix "all yes" claim until a release
   for the served state exists (v2026.12.2, t_aa04d9b4 chain).

---

## 11. Out of scope (explicit)

- **Minting or amending releases, operator workflow, cadence enforcement.** The check reports;
  it never mints, blocks, or auto-fixes. v2026.12.2 is `t_aa04d9b4`'s job.
- **A freshness / age check.** "within one week of the build-watch wake" (GOAL done-when #3) is
  not measured here; only pin identity.
- **Historical pin verification** against files not on the machine (only the currently served
  files can be hashed).
- **Any change to `/diff`** (its `stale_vs_manifest` behaviour, copy, or layout) and to record
  pages / badges.
- **Release-record schema change** (e.g. adding `rules_version` to layer pins) — D9.
- **A new density gate row / re-baseline** — D10; YELLOW-3's conversation stays deferred.
- **A new page, section, control, JS, or HTTP status change.** No 5xx "untrusted" state.
- **Background/periodic checking** (watchers, cron, a gate script). The check is on-request,
  from the process's own state.
- **Any card creation, merge, or push.** This brief is docs only.

---

## 12. Open decisions (owner must rule; defaults are this brief's recommendation)

**D1 — What is compared for a layer pin.**
Default: **sha256 of the served file** at the path the server was started with vs the pin's
`sha256` (file identity). Rejected: `target_build` vs served build — measured 3 false `no`s
today (world 1.60.1.69893, eglink/annot 1.60.1.71542 vs served 1.60.1.71619). If the owner wants
a second "build match" line it is a different label, not this one.

**D2 — Which releases get the check.**
Default: **the current release only** (last record; the one `/api/v1/manifest` names). A
non-current release page shows the one-line note and the API returns `release_current: false`.
Alternative: compute for every release — rejected by default because historical releases
legitimately differ from the served state and would raise permanent false alarms.

**D3 — Unknown / unconfirmable pins.**
Default: **separate `unverified` (amber) from `no` (bad)**, and `not checked` for not-served
layers; `unverified` never counts as matched. Alternative (the diff's `stale_vs_manifest`
precedent): an unknown served state counts as stale ⇒ fold into `no` with the copy
`no — served state unknown`. Tradeoff: the diff treats unknown as "must not render as current";
this brief keeps "cannot confirm" distinct from "confirmed different" because the remediation
differs (restart vs mint a release). Owner may rule either.

**D4 — Where it renders.**
Default: detail page per-layer row + status line, index `Matches served` column for the
current row (S2), method note in the drawer. Alternative (cheaper): detail page only — no
index column. Drawer-only is rejected (it would not have surfaced RED-1 at a glance).

**D5 — Digest timing.**
Default: **startup snapshot** (like today's `diff_sha`) + `(size, mtime_ns)` stat guard at
request time (drift → `unverified — served file changed since server start`); no rehash on
request. Alternative: rehash on stat change (live-updating) — more code; ops restarts on deploy,
so not needed. No per-request hashing in any option (235 MB).

**D6 — Denominator.**
Default: `total = 1 (build) + len(layers) + 1 if diff else 0` (7 today); `matched` counts only
`match`; `ok = matched == total`.

**D7 — API shape.**
Default: `served_check` object on the detail response (`release_current, ok, matched, total,
checks[]` with `pin, label, status, release, served, release_sha256?, served_sha256?`); the same
summary (`release_current, ok, matched, total`) on the list summary for the current release;
`manifest.release.matches_served` (bool|null) + `manifest.release.mismatched` (labels).
Additive only; `info.version` 0.6.0 → 0.6.1; OpenAPI regenerated. Owner may choose a different
key name; the fields are the contract.

**D8 — Copy.**
Default: the strings in §5.4 (keeps the card's literal "matches served: yes/no" and the §5
`release pins <x>; served <y>` grammar). Owner may rule wording, not the states. Plain-English
pass per `simple-english` before landing.

**D9 — Release-record schema.**
Default: **no change** — no `rules_version` added to layer pins; the sha256 check and artifact
names already carry the RED-1 fact. Alternative: operators add `rules_version` to derived layer
pins in future releases so a mismatch line can say `release pins rules v1; served rules 1.3` —
a data-owner change, separate card.

**D10 — Density gate row.**
Default: **none added** in this slice (no rows exist today; YELLOW-3 deferred the re-baseline to
a future gate-row proposal); record the measured post-change numbers instead. Alternative: a
regression row anchored at the post-change value, or the ≤800 cap, when a gate-row proposal is
filed.

**D11 — Hotfix/dbcache in the build-pin check.**
Default: compare `build.version` + `build.build_key` only (identity equals
`stale_vs_manifest`'s predicate); `hotfix.status`/`dbcache_sha256` are displayed but not part of
the equality. Alternative: add `dbcache_sha256`/`hotfix.status` equality (cheap string compare,
helps catch a hotfix-layer re-capture without a build change) — a one-line extension if ruled.

---

## 13. Smallest first slice (one card proof)

**S1 = startup served digest + `served_check` on `GET /api/v1/data-releases/{id}` + the detail
page's per-layer `Matches served` row and status line + tests + regenerated OpenAPI (0.6.1).**

Why it is the right proof: it puts the RED-1 sentence on the page and in the API from the
server's own state, with a fixture that reproduces the defect and a fixture that is clean — the
exact two states QA-36 tested. It touches one existing computation (`diff_sha`) and one existing
renderer pair (`_data_release_detail_html` + `handle_api_data_releases`), adds no page, no
control, no gate row, and costs 0.47 s of startup and 0 bytes on the request path. The index
column, list summary and manifest `matches_served` (S2) follow as a tiny second card.

---

## Appendix A — measurements and commands (all run today, 2026-12-23 EST)

| claim | command | result |
| --- | --- | --- |
| served state = release v2026.12.1, pre-fix | `curl -s .../api/v1/manifest` | `release.id v2026.12.1`, `oracle.rules_version 1.3` |
| v2026.12.2 not live | `curl -o /dev/null -w '%{http_code}' .../data-releases/v2026.12.2` | 404 |
| index pins vs served files | `sha256sum` on the 6 unit paths | 5 match, oracle ≠ (`27b1e437…` pin vs `ba1ea638…` served) |
| oracle rules versions | `SELECT key,value FROM oracle_meta` on both oracle files | v1 → `1`; v1.3 → `1.3` |
| unit paths | `systemctl --user cat notthott-serve` (drop-in `oracle-rare.conf` + diff/release drop-in) | `--oracle …/oracle-v1.3-2026-12-23.sqlite` + the six layer flags |
| density (live) | `measure_html` on `/data-releases`, `/data-releases/v2026.12.1`, `/diff` | 168/35/203 · 284/32/316 · 1388/324/1712 |
| density rows | `toolkit/density-budget.json` routes | no `/data-releases`, no `/diff` |
| startup hash cost | sha256 loop over the 6 unit files | 235,393,024 B, 0.47 s |
| manifest served build | `SELECT key,value FROM _meta …` on `wowf-1.60.1.71619.sqlite` | `build_version 1.60.1.71619`, `build_key 2544a6cb…`, `dbcache_sha256 0f6e676b…` |
| target_build values | index read | client 71619 · world 69893 · oracle 71619 · eglink 71542 · annot 71542 |
| test fixtures | `toolkit/tests/test_data_releases.py` `make_db` | served fixture build 1.60.1.71542 (`8974db19…`) — **existing fixtures' `RELEASE_V1` (71619) will render a build-pin mismatch**; new fixtures need served state per case |
| code anchors | `grep -n` on `f72c225` | `diff_store.py:170`; `diff_surface.py:115,140,162,179,427,474,498,538,633,857,915,948`; `server.py:7708-7727,8379,8414-8423,8443-8444`; `openapi.yaml:4,3945,3985,4014`; `releases.py:76,148`; `api_surface.py:183,198-203` |

## Appendix B — what would falsify this brief / change the design

- If the operator's serving state is not the set of paths on the unit (e.g. a proxy or a second
  process serves some layer) → the "served path" premise fails; re-derive the check from the
  actual serving process.
- If the artifact files are rewritten in place under a running server as a normal ops pattern →
  the startup snapshot + stat guard would render `unverified` until restart; the design would
  need rehash-on-change (D5 alternative).
- If the owner rules that an unknown/unconfirmable pin must render as `no` (diff precedent, D3),
  the copy and the count change (unverified folds into mismatch).
- If a release with a *large* layer count lands (e.g. 10+ pins), the per-row addition grows
  linearly (3 words each); revisit the index column / summary density at that point.
- If a future gate row is added for `/data-releases` (D10), the post-change reading words in this
  brief (312 / 328) are the baseline candidate.
