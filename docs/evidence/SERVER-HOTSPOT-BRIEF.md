# SERVER-HOTSPOT-BRIEF — break the `server.py` hotspot (1-3-1: measured cost, three options, one pick)

**Status:** discovery / decision brief only. No code, no cards, no push. This file is the only file
written.
**Date:** 2026-12-23 (measurements 17:03–17:20 EST). **Task:** `t_6bb8757d` (fry).
**Base anchor:** `origin/main` `dc26e29482b49ec5a6af39c2af0a846b5d2380cfe492ccd9df6dd39d8596cc34`
(`docs: record owner ruling Option A (server.py decomposition) (#169)`). `toolkit/notthott/server.py`
at this base is byte-identical to `90ec2f0` (`sha256 b9c08c22b934767345ed7df4c32d4eb3382f85044bc5629167fe5dcc64b9990f`,
verified by `git show origin/main:toolkit/notthott/server.py | sha256sum`).
**Build pin:** wowf `1.60.1.71619` (live demo `https://notthott.weedlun.me`, build_key `2544a6cb…`,
hotfix applied; `check-sha.sh` MATCH at `dc26e29` per orchestrator comment #2553 at 17:17 EST —
I did not re-run the live check in this brief).
**Read for this brief:** `PLAN.md` §17 (incl. the 2026-12-23 Option-A work-stream ruling),
`DECISIONS-LOG.md`, `docs/evidence/DIFF-PAGE-BRIEF.md` §9, `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §8,
`docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md` §9, `scripts/land.sh`, `.github/workflows/ci.yml`,
`toolkit/pyproject.toml`, `toolkit/density-budget.json`, `toolkit/openapi.yaml`, the live board
(`kanban.db`), and the code/measures cited below.

**Evidence labels:** **V** = observed today by a named command/file read; **I** = inference from V;
**D** = decision someone must rule. Every number in §1 carries its command. Numbers the operator
steer supplied that did **not** survive re-measurement are corrected, not repeated.

---

## 0. Verdict (read this first)

**RECOMMENDED PICK — Option B: extract the route registry / dispatch table plus per-surface handler
modules (behavior-preserving).** Not A (keep serialization) and not C (framework-level split).

**Label collision — read carefully.** `PLAN.md` §17's dated entry "**Option A: server.py decomposition
approved as a scoped work stream**" (`dc26e29`, owner chat 2026-12-23) is the *authorization* for
this brief. Its "Option A" is the owner's earlier chat menu ("approve the decomposition as a work
stream"), **not** this brief's Option A ("keep serialization as the baseline"). This brief's menu is
the 1-3-1 the card asked for: **A = status quo**, **B = route registry + per-surface modules**,
**C = full framework split**. The pick is **B**, which is the decomposition the owner ruled in
favour of. Cards that say "(Option A)" (e.g. `t_21a3e301`) mean the PLAN ruling label; their body
describes Option B of this brief (route registry + per-surface modules).

**Cross-domain evidence status (operator steer 17:1x EST).** `t_93fdcacc` (fry, running at the
17:20 snapshot) is producing `docs/evidence/COMPARABLE-SITES-RESEARCH.md`; it had **not** landed when this brief
was written (checked its workspace: no `docs/evidence/COMPARABLE-SITES-RESEARCH.md`). This brief therefore makes
**no comparable-site claim**. Where an option asserts a structural pattern it is tagged
`[EJ]` (engineering judgment, pending cross-domain verification); §2.4 lists the exact observations
from the research that would confirm or falsify each claim and §4.6 states which evidence would
change the pick.

---

## 1. Problem statement (all numbers measured)

### 1.1 `server.py` is a single 9,899-line file whose whole GET surface is one 1,031-line function

| Measure (V) | Value | Command |
| --- | --- | --- |
| `server.py` size | **9,899 lines / 485,727 bytes** | `git show origin/main:toolkit/notthott/server.py \| wc -lc` |
| `def` / `class` nodes | **229 `def` + 2 `class` = 231** AST nodes (140 top-level functions, 59 nested, 30 methods) | `ast.parse` on `origin/main:toolkit/notthott/server.py` |
| Classes | `RateLimiter` 8200–8219 (20 lines); `SliceHandler` 8222–9801 (1,580 lines) | same AST |
| `_handle_get` | **8597–9627 = 1,031 lines**; 39 dispatch arms (35 `if` tests on `path`, 1 dict lookup at 8895, 3 regex arms); 110 `self._send_*` calls (54 JSON / 48 HTML / 8 bytes); 147 `if`s; 108 `return`s | same AST + arm census |
| `_handle_post` | 9629–9759 = 131 lines | same AST |
| `do_GET` | 9761–9766 = 6 lines — sets timing/status, calls `_allow()` (rate limiter), then `_handle_get()` | same AST |
| `_handle_get` → `do_GET` span | 8597→9761 = **1,164 lines** (both handlers, 1,162 lines) | arithmetic on AST spans |
| Largest functions after dispatch | `_quest_html` 386, `_detail_html` 351, `_reputation_data` 275, `_faction_html` 235, `_reputation_html` 224, `_ask_map_html` 222, `_npc_object_html` 215, `_ask_chain_html` 196, `_dungeon_html` 180, `_search_html` 143, `_item_set_html` 140, `_models_coverage_html` 132 | same AST |
| Module-level renderers | 140 top-level functions = **6,549 lines**; remaining ~1,770 lines are imports/constants/templates | same AST |

**Corrections to the operator-supplied numbers** (measured, not accepted):
- "228 `def`/`class`" → **231** AST nodes (229 `def` + 2 `class`).
- "`_handle_get` … `do_GET` — >1,100 lines of route dispatch in ONE function" → `_handle_get` itself
  is **1,031 lines**; 1,164 is the `_handle_get`-through-`do_GET` span including `_handle_post`.
  The dispatch point is still a single >1,000-line function; the precise number is 1,031.
- "18 of the last ~20 feature commits touch it" → **not reproduced**. Measured on `origin/main`:
  last 20 commits overall = **6** touch `server.py`; last 20 non-docs commits = **12** touch it;
  last 20 commits touching anything under `toolkit/` = **14** touch it. Over the last 30 days,
  **65 of 210** commits touch `server.py` (31%). `git log origin/main --oneline -20 -- toolkit/notthott/server.py`
  lists the 20 commits themselves. The hotspot claim stands on 65/210 and 14/20 toolkit commits, not 18/20.

### 1.2 The Diff page card is the largest single `server.py` edit — +1,042/−49, and only 76 lines were dispatch

- At 16:58 EST the card's `server.py` diff was **uncommitted** (+1,042/−49). It is now committed:
  `776dfc96eb380a3b069b37cbfa1da9d84ff45fe9051a6ba28167eeaea453c95d`
  (`feat: implement /diff and /data-releases pages + APIs (t_a979eda4)`, 2026-12-23 17:01:46 EST) on
  branch `diff-page-t_a979eda4`. `git show --numstat 776dfc9 -- toolkit/notthott/server.py` →
  **`1042 49 toolkit/notthott/server.py`** (V). Full commit: 13 files, +3,930/−52; branch `server.py`
  is 10,592 lines / 518,366 bytes.
- **94.6% of the added lines (986/1,042) are outside `_handle_get`**: new module-level renderers
  (`_diff_page_html` +257, `_data_release_detail_html` +102, `_diff_html` +75, `_diff_api` +72,
  `_release_manifest_block` +53, `_releases_api` +49, …). Only **+56/−20** lands in `_handle_get`
  (its span becomes 1,026 lines). **This is the load-bearing finding for Option B:** extracting
  `_handle_get` alone would not stop a Diff-page-shaped change from colliding in `server.py`; new
  surfaces' renderers must live in their own modules too.
- New helper modules on the Diff branch: `toolkit/notthott/diff_store.py` (423 lines) and
  `toolkit/notthott/releases.py` (157 lines). On `origin/main` only `server.py` exists among those
  named in the brief; `held_drops.py`, `vendors_surface.py`, `zone_levels_surface.py` exist on
  **neither** ref (they are planned in the parity and zone briefs). The "mitigations already in use"
  are therefore **2 helper modules on one branch**, not five in production.

### 1.3 `land.sh` turns any `server.py` conflict into "PR never opens"

`scripts/land.sh` lines **53–59** (V):
```
53  for sha in "${SHAS[@]}"; do
54    git -C "$WT" rev-parse --verify --quiet "${sha}^{commit}" >/dev/null || die "not a commit: $sha"
55    if ! git -C "$WT" cherry-pick --empty=drop "$sha" >/dev/null 2>&1; then
56      git -C "$WT" cherry-pick --abort >/dev/null 2>&1 || true
57      die "cherry-pick failed (conflict?) for $sha — nothing pushed"
58    fi
59  done
```
It lands by cherry-picking the card's commit(s) onto a fresh `origin/main` worktree and **aborts on
the first conflict** (die at line 57). Because almost every feature branch edits `server.py`, every
non-tip branch must sit on the tip of `server.py`'s history or hand-resolve. Measured recent
instances:
- `c77ddad` (#147) commit subject: *"Density S1-S3: coverage/zone/record distill (…; S3 server.py
  conflict vs Rare Slice 3 resolved: rare chip kept + detail badge rail)"* — arbiter-class resolution.
- 2026-12-23 17:0x EST, Diff-page land (`t_b57d1279`, comment #2551): stale candidate `776dfc96`
  against `origin/main` `90ec2f0` (23 commits later) → `scripts/land.sh diff-page 776dfc96 --dry-run`
  → `cherry-pick failed (conflict?) … nothing pushed` (exit 1). The orchestrator hand-resolved **5
  conflict hunks, 3 of them in `server.py`** (imports `coverage` vs `diff_store`/`releases`; navlinks
  `/coverage` vs `/diff` + `/data-releases`; `/ask` `ask_oconn.close()` vs `release=` drawer arg),
  producing candidate `7aa74c06`; comment #2552 flags it as `hotspot: toolkit/notthott/server.py`.

### 1.4 The rules that turn the hotspot into a single-lane queue

- `docs/evidence/DIFF-PAGE-BRIEF.md` §9: *"`toolkit/notthott/server.py` — HOTSPOT … No slice starts while another
  card holds `server.py`."* and *"`toolkit/openapi.yaml` + `openapi.json` — shared contract hotspot;
  one card at a time; always regenerate … never hand-edit the JSON."* (V)
- `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §8: *"Slices 1–4 each touch `server.py`. **Rule:** slices 1–4 run
  **one at a time** … Do not run two slice implementations on `server.py` concurrently."* (V)
- `docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md` §9: *"**Slice Z2** touches `server.py` → serial **behind Parity
  Slice 3** … re-read `server.py` from disk before patching."* (V)
- Secondary contention: `toolkit/openapi.yaml` **3,132 lines / 115,873 bytes**; generated
  `toolkit/notthott/data/openapi.json` **5,232 lines / 162,808 bytes**; generator
  `toolkit/scripts/generate_openapi_json.py` (36 lines); **22** documented paths; CI drift guard
  `python scripts/generate_openapi_json.py` + `git diff --exit-code -- toolkit/notthott/data/openapi.json`;
  `toolkit/tests/test_openapi_contract.py` = 566 lines / **28 tests** (V).

### 1.5 The test surface a refactor must not break

- **54 test files, 848 test functions** (`git ls-tree -r --name-only origin/main toolkit/tests/ | grep -cE 'test_.*\.py$'`;
  `git grep -c "def test_" origin/main -- 'toolkit/tests/test_*.py'` summed). The suite drives the
  server over real HTTP (`make_server` + `urllib.request` in 32 of 54 test files), so route output is
  exercised end-to-end, not by calling `_handle_get` directly.
- **Suite command** (README + `.github/workflows/ci.yml`):
  `cd toolkit && python -m unittest discover -s tests -v` (CI: Python 3.12, `pip install -e "./toolkit[test]"`, 10-minute timeout).
- **Measured runtime** (V): full suite in an isolated copy of the tree:
  `1 failed, 847 passed, 182 subtests passed in 391.38s (0:06:31)`. The single failure was
  `test_data_boundary.py::test_no_sqlite_or_audit_files_tracked` failing only because the copy had no
  `.git`; re-run in the real repo → `4 passed in 2.85s`. Expected in-repo result: **848 passed,
  ~6m32s** (V/I).
- **No byte-identical HTML snapshot tests exist** (`git grep -niE "snapshot|golden|byte.?identical" origin/main -- toolkit/tests`:
  only density-receipt JSON, diff export JSON equality, world fixtures). A refactor needs to add
  the control-route hash baseline (§3.2) — it cannot lean on an existing golden test.
- Density gate: `toolkit/scripts/density_budget.py` (287 lines) + `toolkit/density-budget.json`
  (150 lines, **9 routes**); `toolkit/tests/test_density_budget.py` (9 tests + `ReceiptFunctionsTest`).
  Current budget includes `/` 219, `/quests/5` 471, `/npcs/2671` 279, `/items/19019` 328,
  `/items/733` 301, `/models/coverage` 1,500 (hard, after S1), `/zones/44` 800 + 600 map-label cap
  (hard, after S2), `/ask` answer card 142, `/ask` dungeon card 142 (V).
- `impeccable detect` CLI present at
  `/home/ian/.hermes/profiles/fry/skills/creative/impeccable/scripts/impeccable` (and in the default
  profile skills dir); `check-sha.sh` at `/home/ian/notthott-serve/check-sha.sh` prints
  `verdict MATCH|MISMATCH|UNKNOWN` and exits 0 only on MATCH (V).

### 1.6 Throughput cost stated as numbers

- **At 16:58 EST (owner steer, the reason this brief exists):** **1 running card, 15 todo, all 15
  with a transitive dependency root at the single running card `t_a979eda4`** (Diff page impl);
  **1 of 10 global dispatch slots active** (bender 1/3, amy/dwight/orchestrator 0/3). The slot cap is
  real and configured: `~/.hermes/config.yaml` → `kanban: {max_in_progress: 10,
  max_in_progress_per_profile: 3}` (V).
- **At 17:20:12 EST snapshot** (V, `kanban.db`; the board moved while this brief was written —
  docs/ruling landings added cards and two verifier cards started): **5 running, 22 todo**; root
  incidence among the 22 todo: **10 rooted at `t_e78212d8`** (Parity Slice 1, running, edits
  `server.py`), **8 at `t_b57d1279`** (Diff page land, parked behind amy verify `t_a6cafe96` +
  density re-baseline chain), 5 at this brief, 5 at research, 4 at Diff verify.
- **Elapsed time already lost (V):** Parity Slices 2–3 (`t_30baf732`, `t_2d5af55c`), their land
  cards (`t_be85bb1a`, `t_06150429`) and the combined land card (`t_06150429`) were created 12:50
  EST and are still `todo` at 17:20 — **4.5 h waiting behind `t_e78212d8`**. Zone Z2 (`t_0dd69969`)
  and its QA/land/triage cards created 15:06–15:07 — **2.2 h waiting** behind the same root
  (they are also gated on the Diff land). The Diff page implementation card `t_a979eda4` itself ran
  **5.66 h** (`started_at` 11:22:12 → `completed_at` 17:01:55 EST; `completed_at − started_at` =
  20,383 s).
- **The serial lane after Slice 1:** Parity Slice 2 → Parity Slice 3 → Zone Z2 are **4 implementation
  cards on `server.py`** (Slice 1 running, then 2, 3, Z2), each with QA + land cards, and every
  non-tip branch hits `land.sh` cherry-pick conflict. With `Slice 1` gating 10 todo cards, the
  measured cost is not hypothetical: **4.5 h blocked so far, 10 cards queued behind one file.**
- **One nuance the numbers force:** the 10-card chain is not only `_handle_get`. Parity Slices
  1–3 add sections to the item/spell detail renderer (`_detail_html`, 351 lines, in `server.py`)
  and new pages via helper modules; Z2 edits the `/zones/` page. Unless the decomposition also
  co-locates those two render surfaces, queued slices would still edit `server.py`.

---

## 2. The three options (exactly three)

Costs below are **measured spans** (V) plus **estimates** where the work has not been done (tagged
**I**). Estimator basis: recent card durations on this board — Density S1/S2/S3 (single-function
edits) 0.18–0.31 h; Parity Slice 0 headless 0.21 h; Zone Z1 headless 0.23 h; Diff-page card
(3,930 insertions, 13 files, one new page pair) 5.66 h.

### Option A — keep serialization as the baseline (status quo)

- **Migration cost:** 0 files, 0 lines, 0 tests.
- **What it does to the hotspots:** keeps `_handle_get` 1,031 lines and `server.py` as the single
  merge point; keeps the three hotspot rules (§1.4); `openapi.yaml`/`openapi.json` remain secondary.
- **`land.sh` cherry-picks:** unchanged — every non-tip `server.py` branch aborts on conflict and
  needs an arbiter-class resolution (measured: `776dfc96` dry-run failed; `7aa74c06` 3 `server.py`
  hunks; `c77ddad` #147).
- **Risk:** no regression risk, but a **certain, measured throughput ceiling** (4.5 h already waited
  by 5 cards; 10 todo cards rooted at one running card at 17:20; two verifier/land cards parked at
  16:58 with 1/10 slots used). Every queued surface serializes: Slice 2 → Slice 3 → Z2.
- **Board after:** identical — one `server.py` implementation lane; Z2 cannot start until Slice 3
  lands; Parity Slices 2–3 cannot start until Slice 1 lands; QA/land cards stack behind them.
- **Structural claim:** none (baseline).
- **Verdict:** rejected — it is the measured problem.

### Option B — route registry / dispatch table + per-surface handler modules (RECOMMENDED)

**Design (the pick, specified):**
1. `toolkit/notthott/routes.py`: an explicit, **ordered** list of route matchers → handler callables
   (exact current first-match order: the 35 `if path` arms in `_handle_get` order, the
   `INDEX_PLURALS` dict arm, and the 3 regex arms), plus the shared request context (path, query,
   headers, connections) and one dispatch loop. First-match semantics and fallbacks (JSON 404 under
   `/api/v1/`, HTML 404 otherwise, JSON-vs-HTML 503 on DB failure) are preserved exactly.
2. Per-surface handler modules (flat files in `toolkit/notthott/`, matching the `*_surface.py`
   naming already used by the parity/zone briefs): `api_surface.py` (13 `/api/v1/*` arms + JSON 404,
   **346 lines**), `zones_surface.py` (`/zones/` arm **143 lines** + zone page render helpers),
   `static_surface.py` (openapi.json, `/embed/tooltips.js`, `/embed`, icons, `/model-files/`,
   `/vendor/`, `/map-art/` — **118 lines**), `records_surface.py` (items/spells 16, quests 25,
   npcs/objects 23, dungeons 20, item-sets 22 + `_detail_html` and its item/spell helpers),
   `index_surface.py` (INDEX_PLURALS index pages, 82 lines), `reputation_surface.py`
   (factions 60 + reputation 39), `search_surface.py` (21), `ask_surface.py` (17),
   `coverage_surface.py` (25), `misc_surface.py` (`/` 17, `/dungeons` 4, corrections 13, HTML 404 1).
   `_handle_get` keeps only the prologue (parse URL), the dispatch loop, DB/FTS connect/finally
   close and the 503 fallbacks — **target ≤ 120 lines** (from 1,031).
3. Co-locate the renderers for the surfaces on the queued critical path so slices stop editing
   `server.py`: `_detail_html` (351) + `_item_field_display` (21) + `_item_set_memberships` (20) +
   `_oracle_drawer_rows` (41) into `records_surface.py`; the `/zones/` render block (143) +
   `_zone_record` (72) + `_zone_candidates` (38) into `zones_surface.py`. Estimated moved total
   with dispatch: **~1,600 lines** (V spans; I grouping). **All new surface renderers live in their
   surface module from day one**; the other ~4,900 lines of existing renderers stay in `server.py`
   (moving them is not required for this bottleneck and is out of scope).
4. Shared render helpers used across surfaces (`_html_page`, escaping, banner/footer/provenance
   rows, nav) move to `toolkit/notthott/render_common.py` **only if** surface modules cannot import
   them without a cycle; otherwise they stay where they are and surfaces import from `render_common`
   after the move. Exact boundary is D2/D4 in §6 (proposed default: move only what creates a
   circular import).
5. OpenAPI: no spec change in the refactor; the generated JSON must round-trip identically
   (`generate_openapi_json.py` then `git diff --exit-code`); the stable seam is that each surface
   module owns its route table so the generator/contract test keeps reading the same 22 paths.

**Measured migration cost:**
- **Files (I, from V spans):** ~10 new modules (`routes.py` + 9 surface modules, optionally
  `render_common.py`), `server.py` edited (net **~−1,500 lines**, estimate), 2 new test files
  (registry/structural guard; control-route hash test), 1 script
  `scripts/verify_server_decomposition.sh`; **no DB, no data, no OpenAPI spec text change**.
- **Lines:** 1,031 lines of `_handle_get` dispatch moved + ~600 lines of records/zones renderers
  co-located (measured function spans) ≈ **1,600 lines moved**; `_handle_get` → ≤120 lines.
- **Tests:** 0 existing tests expected to change (848 baseline unchanged); add ~15 tests
  (structural guard that a new surface adds zero lines to `_handle_get`; registry order/parity
  matrix; control-route hash check) → expected suite ~863 tests. Runtime stays ~6m32s + added tests.
- **Effort (I):** one bender implementation card, **~1–4 h** by comparison to measured cards
  (mechanical code motion of ~1,600 lines, no new behavior); one amy binding verify; one
  land+deploy card; one QA round.
- **Risk (I, named):** medium-low. Main hazards: (a) first-match order across 39 arms and regex
  arms (mitigated by an ordered list + registry-order test); (b) connection lifecycle (`conn`,
  `fts_conn`, `world_conn`, `oracle_conn` open/`finally` close) and the JSON-vs-HTML 503 fallbacks
  (must move verbatim into the context/dispatch loop); (c) circular imports when surface modules
  need shared render helpers (mitigated by `render_common.py`); (d) `do_HEAD` shares `_handle_get`
  and the rate limiter/`_send_*` methods stay on `SliceHandler` — handlers must receive the handler
  instance or a request context, not assume `self`; (e) hidden use of module-level tables/constants
  in moved functions (mechanical move + full suite + hash check catch). None requires behavior
  change; all are checkable.

**What it does to the hotspots:**
- `_handle_get` stops being an edit point: adding a surface = new/updated surface module + one line
  in `routes.py`; **zero lines of `_handle_get`** (the structural criterion).
- `server.py` remains large (~8,400 lines) but is no longer on the path of new surfaces or of the
  queued record/zone slices. Its residual edit points are the surfaces not moved yet.
- New smaller hotspots replace it: `records_surface.py` (items/spells/quests/NPCs/objects pages) and
  `zones_surface.py`; `openapi.yaml`/`openapi.json` stay a secondary one-at-a-time hotspot.
- **`land.sh` cherry-picks:** conflicts bounded to the surface module a slice actually edits; new
  surface modules never conflict; a `routes.py` append is a 1-line conflict resolved trivially; the
  1,031-line `_handle_get` conflict class disappears.
- **Board after:** at least **two independent implementation lanes** — Z2 (zones surface) in
  parallel with Parity Slice 2/3 (records surface + new `vendors_surface.py`/`trainers_surface.py`).
  Honest caveat: Parity Slice 2 (`sold_by` on items) and Slice 3 (`taught_by` on spells) both edit
  the item/spell detail renderer in `records_surface.py`, so they may still serialize on that
  smaller file (or run parallel and resolve small hunks); the 10-card chain rooted at Slice 1 is no
  longer a single-file chain. The 4.5 h wait class goes away for zones; exact wall-clock saved is an
  estimate (I), not a measured promise.

**Structural claims (`[EJ]`, pending `t_93fdcacc`):**
- `[EJ-1]` Reference-data sites with many surfaces organize routes as per-surface/per-entity modules
  over a shared data/serving layer rather than one dispatch function. Used by: B.
- `[EJ-2]` An in-process ordered route registry (no framework adoption) is sufficient to remove
  cross-slice conflicts at this surface count. Used by: B.
- `[EJ-3]` Pages/routes separated from the data-source pipeline (versioned source data → build →
  serving store) is the common pattern. Used by: B's separation of render/dispatch from engine
  modules (already the repo's direction: `ask.py`, `schema.py`, `zone_map.py`).

### Option C — full framework-level split (app/router/blueprints)

**Definition (priced honestly):** replace the stdlib `BaseHTTPRequestHandler` monolith
(`SliceHandler`, 1,580 lines; `_handle_get`+`_handle_post` 1,162 lines) and its 140 module-level
render helpers (6,549 lines) with a package structure — app object, router, per-surface
blueprints/modules — either on a web framework (Flask/FastAPI/Starlette; currently **zero runtime
dependencies**: `toolkit/pyproject.toml` `[project] dependencies = []`, test extras only PyYAML +
jsonschema) or on a bespoke WSGI/ASGI app. That means touching/re-homing effectively the **whole
9,899-line file** (all 39 arms, 140 top-level functions, 30 methods, constants/templates),
re-implementing or preserving: rate limiter (`RateLimiter` + `_allow`, 429), `do_HEAD`/
`do_OPTIONS` (CORS GET/HEAD-only preflight 204), `_send_json`/`_send_html`/`_send_bytes` headers
and caching, JSON-vs-HTML 404/503 fallbacks, the embed JS, static asset serving, and
`make_server`/`serve` wiring used by 32 test files; adding a runtime dependency (packaging change)
or writing a new server stack; re-verifying all **848 tests**, **28 contract tests**, **22 OpenAPI
paths**, **9 density routes**, both detector widths, `deploy.sh`/`check-sha.sh`/manifest code sha.
- **Migration cost (I from measured surface):** multi-card, multi-day/weeks; hundreds of files/line
  moves at minimum if framework templates replace string HTML; a framework adoption is a new
  dependency in a project whose runtime is deliberately stdlib-only (`server.py` docstring and
  comment at 8603: "the runtime stays stdlib-only"). **Not deliverable in one card.**
- **Risk:** high — silent behavior drift across 100% of routes (headers, statuses, error bodies,
  HTML bytes), dependency/packaging/deploy changes, longer blocked queue (all current slices would
  wait for C). Regression surface is every test and every page.
- **What it does to hotspots / `land.sh`:** removes `server.py` entirely and gives clean per-surface
  files — the same parallel-lane outcome B delivers — but only after a much larger change lands.
  `land.sh` still cherry-picks, but file-level separation becomes near-total.
- **Board after:** parallel lanes like B, after a longer stall; no measured need for it now.
- **Structural claim (`[EJ-4]`):** framework router/blueprints are the dominant organization once a
  site has many route families. Pending `t_93fdcacc`; this brief does not invent comparable-site
  examples.
- **Verdict:** rejected as the pick — the measured bottleneck is a 1,031-line shared dispatch point
  and a same-file conflict surface; B removes both at ~1/5–1/10 of the change and zero new runtime
  dependency. Re-open only on the evidence in §4.6 or an owner scope decision.

### 2.4 What cross-domain evidence would confirm or falsify each structural claim

`t_93fdcacc`'s matrix (seven categories; ≥3 unrelated domains for a transferable pattern) should be
read against these specific questions before dwight rules:
1. **Routing organization (EJ-1, EJ-2):** for each comparable repo read — does it have per-surface/
   per-entity route modules or routers? Is there any comparable with one giant dispatch file at
   similar surface count? Do the repos with the most surfaces use a framework router (C-like) or
   hand-rolled module tables (B-like)?
2. **Conflict/review evidence (EJ-2):** any comparable CI or contributing docs that mention merge
   conflicts in a central server module, or file-size/ownership conventions that keep route modules
   separate? (Only cite what is actually in the repos read.)
3. **Pipeline separation (EJ-3):** how many domains keep versioned source data + build scripts
   separate from serving code (PokeAPI `data/v2/csv` + `build.py`; OSRSBox builders vs schemas;
   MTGJSON pipeline docs; etc.) — supports the repo's existing engine-module direction, not a new claim.
4. **Framework adoption (EJ-4):** how many unrelated domains use framework blueprints with separate
   modules vs one app file; whether any small Python service of comparable size kept stdlib HTTP
   handlers and still grew.

No conclusion from this section is assumed in the pick's measurements; the pick's case rests on §1.

---

## 3. Recommended pick and acceptance criteria

### 3.1 The pick (marked)

> **PICK: Option B — route registry + per-surface handler modules, behavior-preserving.**
> Supersedes serialization only after it lands, deploys, and its QA round is GREEN (PLAN §17
> `dc26e29` binding timing). Option A is rejected: measured 4.5 h blocked on 5 cards, 10 todo cards
> rooted at one running `server.py` card at 17:20, 1/10 slots used at 16:58. Option C is rejected:
> measured regression surface is the whole 9,899-line file, 140 renderers / 6,549 lines, 848 tests,
> 22 API paths, zero runtime dependencies today, for no bottleneck B does not remove.

Reasoning tied to measurements: (i) 1,031-line `_handle_get` with 39 ordered arms + 110 send calls
is the shared edit point; (ii) 986/1,042 of the Diff-page addition was outside `_handle_get`, so B
must co-locate the queued surfaces' renderers — this brief's B does; (iii) the 10-card chain rooted
at Slice 1 and the 3 `server.py` hunks in `7aa74c06` are direct measurements of the conflict cost;
(iv) B moves ~1,600 lines with no new dependency; C re-homes the 9,899-line file and adds a runtime
dependency for the same outcome.

### 3.2 Acceptance criteria (checkable — aligned with `t_21a3e301` C1–C7 and `t_e145d499`)

**C1 — Byte-identical HTML for a named control route set** on the same served DBs, full response
bodies (not fragments), pre-refactor tree vs post-refactor tree at the same base:
HTML routes: `/`, `/ask?q=what+is+the+item+level+of+Worn+Shortsword%3F`,
`/ask?q=what+level+should+I+be+for+Uldaman%3F`, `/quests/5`, `/items/19019`, `/items/733`,
`/npcs/2671`, `/zones/12`, `/zones/12?pins=rares`, `/zones/44`, `/zones/44?pins=rares`,
`/dungeons/2921`, `/search?q=Jitters`, `/coverage`, `/models/coverage`, `/diff`, `/data-releases`.
API/static counterparts: `/api/v1/items/19019`, `/api/v1/spells/87`, `/api/v1/quests/5`,
`/api/v1/npcs/2671`, `/api/v1/zones/12`, `/api/v1/search?q=Jitters`, `/api/v1/manifest`,
`/api/v1/ask?q=what+is+the+item+level+of+Worn+Shortsword%3F`, `/api/v1/coverage`,
`/api/v1/openapi.json`, `/embed/tooltips.js`.
`/diff` and `/data-releases` are included only if they have landed on the decomp base (they are in
flight now); when absent from the base they are excluded from the base manifest and added in the
QA round. **Baseline storage:** commit a sha256 manifest (one hash per route) produced against the
pinned served DBs (build `1.60.1.71619`, same `--db/--world-db/--oracle` serve command), **not** the
raw HTML bodies (third-party/world text boundary). Script exits non-zero on any hash mismatch.
**C2 — Density unchanged:** `toolkit/scripts/density_budget.py` and `toolkit/density-budget.json`
have **zero diff** in the refactor and the gate run on the post-refactor server returns `ok=true`,
`breaches=[]`, every row reported, `/zones/44` ≤ 600 map-label words (`measure_html` on full page).
The pending Diff-page re-baseline (`t_cb5f6920`/`t_314d7d57`/`t_800cc212`) is a separate ruling and
is not part of the decomp diff.
**C3 — OpenAPI contract green:** `generate_openapi_json.py` regenerates
`toolkit/notthott/data/openapi.json` with **no diff** to the committed JSON; served
`/api/v1/openapi.json` == generated spec; `toolkit/tests/test_openapi_contract.py` (28 tests) green;
`test_surface_is_exactly_the_implemented_paths` still pins the same 22 paths.
**C4 — UI gate:** `impeccable detect` at **1440×900** and **390×844** on every touched control route
— 0 findings or each triaged; SSR + JS-off readable.
**C5 — Full suite:** `cd toolkit && python -m unittest discover -s tests` exit 0 with the exact
`Ran N tests` count printed (baseline **848**; expected ≥ 848 + new tests); `python -m unittest
discover` (CI command) green; `git diff --check` clean.
**C6 — Structural:** adding a new surface touches **zero lines of `_handle_get`** (prove with a
structural test/fixture: registry contains every current arm; a dummy surface module registers a
route and `_handle_get`'s AST line count is unchanged by its addition); `_handle_get` ≤ 120 lines;
`git diff --name-only origin/main <sha>` limited to the named file set (modules, `server.py`,
`routes.py`, `render_common.py` only if needed, tests, `scripts/verify_server_decomposition.sh`);
no `*.sqlite`/`*.db`, no bulk-export path, no Blizzard data, no private DB in git.
**C7 — Provenance unchanged:** build/locale/hotfix/source pins and provenance drawer/labels on every
displayed value unchanged; deterministic rendering only (no LLM in the answer path); honest
empty-vs-missing states intact; live-vs-Era-vs-PTR namespace discipline intact.
**C8 — Deploy gate:** `check-sha.sh <full 64-hex deployed sha>` prints `verdict MATCH` after deploy;
public URL 200; live probes of C1's control set and density gate on the live server.
**C9 — Supersession trigger:** QA round on the deployed sha GREEN; only then the dated §17
supersession entry is recorded (§5), never before.

---

## 4. Migration / landing plan (protect in-flight work; checkable stops)

### 4.1 The rule that constrains sequencing

`PLAN.md` §17 `dc26e29` (owner, 2026-12-23): the hotspot serialization rules in
`docs/evidence/DIFF-PAGE-BRIEF.md` §9, `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §8 and `docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md` §9
**stay in force until the refactor lands, is deployed, and its QA round is GREEN; no card may start
parallel `server.py` implementations on the strength of the ruling alone.** This plan does not lift
them early, and this brief (docs only) touches no `server.py`.

### 4.2 In-flight work that must land first (nothing is lost)

| Branch / card | State at 17:20 (V) | Why it must land first |
| --- | --- | --- |
| Diff page v1 + data release: `t_a979eda4` → `776dfc96` → resolved candidate `7aa74c06`; land `t_b57d1279` (running, parked behind amy `t_a6cafe96` + density chain `t_cb5f6920` → `t_314d7d57` → `t_800cc212` → `t_5b57c839`) | **+1,042/−49 `server.py`; 5.66 h of work**; 3 `server.py` conflict hunks already resolved (`7aa74c06`); CI RED known (one density assertion 143 ≤ 142 → re-baseline ruling in flight) | It is the largest in-flight `server.py` edit; cutting decomp from a base without it would force re-resolving all 3 hunks and risk losing the 1,042-line diff. Wait for `t_b57d1279` to land + deploy. |
| Parity Slice 0 (done) → **Parity Slice 1** `t_e78212d8` (running, bender; edits `server.py` + new `held_drops.py`), land `t_672f2fd7` | created 12:49, running; its 10 todo descendants wait on it | It edits `_handle_get`/the item detail page; decomp must be cut after it lands (or it would be re-based over the refactor). It is the **last** `server.py` implementation card under the old rule. |

**Default order:** Diff page land+deploy (`t_b57d1279` chain) → Parity Slice 1 land+deploy
(`t_672f2fd7`) → cut decomp from current `origin/main` → decomp → verify → land/deploy → QA round →
supersession. If `t_b57d1279` is still stalled on the density ruling when the decomp card starts,
the default is to **wait** (the density ruling is a small chain); only if the owner directs an early
start, cut from `7aa74c06`'s tree and rebase onto landed `origin/main` immediately before the PR,
confirming patch-id stability.

**What gets rebased:** nothing that is in flight (both `server.py` branches land first). The
**un-started** cards get their file-touch sets and sequencing text updated after decomp:
Parity Slice 2 `t_30baf732`, Parity Slice 3 `t_2d5af55c` (edit `records_surface.py` and add
`vendors_surface.py`/`trainers_surface.py`), Zone Z2 `t_0dd69969` (edits `zones_surface.py`, no
longer "serial behind Parity Slice 3"), and their land/QA cards (`t_be85bb1a`, `t_06150429`,
`t_9ecbc90f`, `t_28734a04`, `t_0b56a4df`, `t_0b5874f1`). No code branches to rebase because they
were never started.

### 4.3 Decomp slices with a checkable stop condition per slice

One implementation card (`t_21a3e301`) on one branch; each slice is a commit whose stop condition is
checked before the next starts:

- **S0 — Baseline capture (must be first; same card, commit 1).** On the pre-refactor tree and the
  pinned served DBs: record the C1 control-route sha256 manifest, the density gate report, the
  generated `openapi.json` hash, and the full-suite count. **Stop:** manifest + baseline report
  committed; `density_budget.py` exit 0 on base; suite 848 passed.
- **S1 — Registry + API/static extraction (smallest proof slice).** Create `routes.py` (ordered
  matchers → handler context) and move the 13 `/api/v1/*` arms + JSON 404 (346 lines) into
  `api_surface.py`; move static/assets (118 lines) into `static_surface.py`; keep first-match order
  and 503 fallbacks verbatim; `_handle_get` delegates to the registry. **Stop:** all C1 API/static
  hashes MATCH pre-refactor; contract tests 28/28; full suite 848 pass; `_handle_get` drops by ≥ 400
  lines; `git diff --name-only` within S1's file set.
- **S2 — Remaining HTML arms + queued renderer co-location.** Move the remaining `if path` arms into
  `zones_surface.py`, `records_surface.py`, `reputation_surface.py`, `ask_surface.py`,
  `search_surface.py`, `coverage_surface.py`, `index_surface.py`, `misc_surface.py`; co-locate
  `_detail_html` + item/spell helpers and the `/zones/` render helpers; `_handle_get` reduces to
  prologue + registry loop + connect/finally ≤ 120 lines. **Stop:** all C1 HTML hashes MATCH;
  density `ok=true`, `breaches=[]`; full suite green; `_handle_get` ≤ 120 lines;
  `records_surface.py`/`zones_surface.py` import without cycles.
- **S3 — Structural guard + verify script.** Add the zero-`_handle_get` structural test (new dummy
  surface registers without touching `_handle_get`) and `scripts/verify_server_decomposition.sh`
  printing one `PASS|FAIL <criterion> <measured value> <threshold>` line per C1–C8. **Stop:** script
  exits 0 on the branch run against the pinned DBs; all lines PASS; `git diff --check` clean.
- **One PR per branch, stacked commits S0→S3, then amy's binding verify (`t_e145d499`) on the exact
  sha, then land/deploy (`t_574ea967`) per `land.sh`** (use `--dry-run` first; resolve any residual
  conflict in a throwaway worktree per `agent-merge-conflict-arbiter`; never force-push; never
  `git add -A`).

### 4.4 After decomp lands (the board this buys)

- Supersession entry recorded (§5) → the three hotspot rules lift for **new** slices.
- Parity Slice 2 (`t_30baf732`) and Zone Z2 (`t_0dd69969`) can start in parallel (records surface vs
  zones surface); Parity Slice 3 (`t_2d5af55c`) starts after Slice 2 (same item/spell detail renderer
  in `records_surface.py`) or in parallel only if dwight rules the small-hunk risk acceptable (D7).
- New surfaces (vendors, trainers, later maps/quest guide) add their own `*_surface.py` module +
  one `routes.py` line; no `_handle_get` edits, no `server.py` cherry-pick conflicts.
- `openapi.yaml` / `openapi.json` stay a one-card-at-a-time secondary hotspot (unchanged).

### 4.5 Backout / safety

- Decomp is behavior-preserving (C1 hashes); reverting the squash commit on `main` restores the
  pre-refactor tree. Because supersession only happens after deploy + QA GREEN, a revert before that
  point leaves the old rules in force automatically.
- Any FAIL in C1–C8 is a REFUSE-in-advance (never weaken a threshold; never exclude a failing route).

### 4.6 Evidence that would change the pick (for dwight, when `t_93fdcacc` lands)

- **B → C** only if: `docs/evidence/COMPARABLE-SITES-RESEARCH.md` shows that ≥3 unrelated domains of comparable
  surface count all route through framework routers/blueprints and none use a hand-rolled ordered
  registry, **and** the measured cost path for a framework swap comes in at or below B's 1–4 h /
  ~1,600-line move (it cannot on §2's measured surface: 39 arms, 140 funcs/6,549 lines, 848 tests,
  zero runtime deps), **or** the owner adds a scope requirement (auth/middleware/async) B cannot
  serve. Otherwise C stays rejected.
- **B → A** only if: research shows monolith single-file dispatch is common in high-velocity
  reference-data sites without throughput ceilings **and** the measured queue wait is shown to be
  caused by something other than `server.py` serialization. Current measurement contradicts that:
  10 of 22 todo cards root at the running `server.py` slice; `t_a979eda4` took 5.66 h with 1,042
  `server.py` lines; `7aa74c06` needed 3 `server.py` hunk resolutions; `776dfc96` dry-run aborted.
- **B scope change:** if the research shows views/handlers are kept in separate modules *and*
  dispatch is framework-routed everywhere, B's Step 1 still stands as the cheapest conflict fix; if
  research shows the single-registry file itself becomes a contention point, D3's default
  (explicit ordered list) may switch to per-module self-registration with deterministic sort (a
  change dwight can rule before implementation).
- **Research that supports B (no change):** ≥3 unrelated domains with per-surface route modules
  over a shared data/serving layer; versioned source data separated from API code; no giant shared
  dispatch function at comparable surface count.

---

## 5. Rule supersession

### 5.1 Exactly what the pick supersedes (and when)

Superseded **only after** decomp lands, is deployed, and its QA round is GREEN (PLAN §17 `dc26e29`
binding timing). Until then, all three remain in force.

| Record | Exact text superseded | Status after trigger |
| --- | --- | --- |
| `docs/evidence/DIFF-PAGE-BRIEF.md` §9 | the **`toolkit/notthott/server.py` — HOTSPOT** paragraph and the sequencing sentence **"No slice starts while another card holds `server.py`."** | Superseded: a slice edits its own `*_surface.py` + one `routes.py` line; no `server.py` hold. The openapi hotspot paragraph in the same section **stays in force** (one card at a time; regenerate, never hand-edit). |
| `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §8 | the **"Hotspot first"** paragraph's rule: **"Slices 1–4 run one at a time … Do not run two slice implementations on `server.py` concurrently."** | Superseded for new work: Slices 2–4 may run in parallel across different surface modules; Slices 2 and 3 remain serial only on `records_surface.py` (small-file rule) unless dwight rules otherwise (D7). Slice 0/1 already complete under the old rule. |
| `docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md` §9 | the **"Hotspot rule"** sentence making Slice Z2 **serial behind Parity Slice 3** on `server.py`. | Superseded: Z2 edits `zones_surface.py` and may start in parallel with Parity Slices 2–3 once decomp is deployed + QA GREEN. |
| `toolkit/openapi.yaml` / `openapi.json` secondary contention (all three briefs) | — | **Not superseded**; unchanged. |

### 5.2 Dated entries required

- `PLAN.md` §17: a **new dated entry** (owner-only, per §17 delegation) recording that the refactor
  is deployed and QA is GREEN and naming exactly the three superseded sections above (plus the
  openapi rule retained). The authorizing entry already exists at `dc26e29`; this new entry is the
  **trigger record**, not a re-ruling. Draft text is in §5.3.
- `DECISIONS-LOG.md`: a dated entry with the same evidence (deployed full 64-hex sha, QA report
  path, `check-sha.sh` MATCH, control-route manifest hash, density `ok=true`, contract green, suite
  count), what changes (three rule sections superseded; no code/config change in that docs commit),
  overturn status (owner may overturn). **Owner-only** to record, since it lifts a rules constraint
  and is scope.
- Card-text updates to the un-started cards (`t_30baf732`, `t_2d5af55c`, `t_0dd69969`, and their
  land/QA cards) referencing the new file-touch sets — done by the orchestrator, not this brief.

### 5.3 Draft `PLAN.md` §17 entry (for owner to date/sign after QA GREEN)

> ### Hotspot supersession — server.py decomposition deployed and QA GREEN (owner, 2026-12-__)
> - **Decision:** The `server.py` hotspot serialization rules are superseded. `docs/evidence/DIFF-PAGE-BRIEF.md`
>   §9's `server.py` HOTSPOT paragraph and "No slice starts while another card holds `server.py`";
>   `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §8's "slices 1–4 run one at a time / do not run two slice
>   implementations on `server.py` concurrently"; and `docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md` §9's
>   Slice-Z2-serial-behind-Parity-Slice-3 rule no longer apply to new slices.
> - **Evidence:** decomposition landed and deployed at `<full sha>` (`check-sha.sh` MATCH); QA round
>   `<report>` GREEN on that sha; control-route sha256 manifest identical; `density_budget.py`
>   `ok=true`, `breaches=[]`; OpenAPI contract 28/28 + drift guard clean; full suite `Ran N tests`
>   exit 0; `impeccable detect` clean both widths; adding a surface touches zero lines of
>   `_handle_get`.
> - **Retained:** the `openapi.yaml`/`openapi.json` shared-contract rule (one card at a time,
>   regenerate via `generate_openapi_json.py`, never hand-edit the JSON) remains in force.
> - **Bounds:** no rules-version bump, no risk acceptance, no other §17 change. Owner may overturn.

---

## 6. Open-decision batch (proposed DEFAULT per decision; dwight rules delegated ones under §17)

Delegation (PLAN §17, 2026-12-23): dwight rules **brief open decisions where the brief states a
proposed default and evidence supports it**; **amy co-signs** any binding verifier criterion change;
owner-only: rules-version bumps, risk acceptances, scope, legal/ToS, two-refusal escalation, amy
BLESS/REFUSE overrides. Every dwight decision is logged in `DECISIONS-LOG.md` with its evidence.

| # | Decision | Who | Proposed DEFAULT | Evidence / why |
| --- | --- | --- | --- | --- |
| **D1** | Adopt Option B (route registry + per-surface modules) as the decomposition design | **dwight** (delegated; brief open decision on a ruled work stream) | **B** (not A, not C) | §1 measurements: 1,031-line `_handle_get`, 10 cards rooted at one slice, 4.5 h waited, 3-hunk conflict; C re-homes 9,899 lines/848 tests for zero measured gain. Cross-domain claims `[EJ]` pending `t_93fdcacc`; re-evaluate with §4.6 only. |
| **D2** | Module naming/layout and shared-helper module | **dwight** | Flat `toolkit/notthott/*_surface.py` modules (`api_surface.py`, `zones_surface.py`, `static_surface.py`, `records_surface.py`, `index_surface.py`, `reputation_surface.py`, `search_surface.py`, `ask_surface.py`, `coverage_surface.py`, `misc_surface.py`), registry `toolkit/notthott/routes.py`, shared helpers `render_common.py` only if needed to avoid an import cycle | Matches the `*_surface.py` names already used in `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §8 / `docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md` §9; `packages.find include ["notthott*"]` already picks up flat modules; no new package. |
| **D3** | Registry mechanism | **dwight** | Explicit ordered `ROUTES` list in `routes.py` (matcher → handler context), evaluated in exact current order; each new surface appends one import + one entry; no auto-discovery | 35 ordered `if path` arms + `INDEX_PLURALS` lookup + 3 regex arms have first-match semantics; an explicit list makes order reviewable and diffable; auto-discovery risks non-deterministic ordering (rejected as default). |
| **D4** | Renderer co-location scope | **dwight** | Co-locate only the queued critical-path renderers: `_detail_html` (351) + item/spell helpers and the `/zones/` render block (143) + `_zone_record` (72)/`_zone_candidates` (38); leave the other ~4,900 lines of existing renderers in `server.py`; **all new surface renderers live in their surface module from day one** | Diff-page evidence: 986/1,042 lines were renderers outside `_handle_get`; queued slices edit item/spell detail and zones; moving all 140 funcs (6,549 lines) is a big-bang regression surface with no measured need. |
| **D5** | Control route set + baseline storage | **dwight** | The §3.2 route list; commit a **sha256 manifest only** (no raw HTML bodies); baseline computed on the pre-refactor base with the pinned served DBs (build `1.60.1.71619`); `/diff` + `/data-releases` included if landed on the base, else added at QA | Preserves the third-party/world-text boundary (no real data in git); 848 tests confirm HTTP behavior but no golden HTML test exists; `density_budget.py` already reads live HTML on the private DBs. |
| **D6** | Are `density_budget.py` / `density-budget.json` / `test_ask_dungeon.py` editable in the decomp diff? | **dwight** | **No** — zero diff to those three in the decomp PR; the pending Diff-page density re-baseline (`t_cb5f6920` → `t_314d7d57` → `t_800cc212`) is a separate dated ruling | The decomp changes no copy/words; the budget must pass as it stands at the decomp base; any re-baseline needs the dated decision + amy co-sign already routed. |
| **D7** | Scheduling after decomp lands | **dwight** | Start Parity Slice 2 (`t_30baf732`, records surface) and Zone Z2 (`t_0dd69969`, zones surface) **in parallel**; keep Parity Slice 3 (`t_2d5af55c`) after Slice 2 (same item/spell detail renderer in `records_surface.py`); new land lanes per PR | Records vs zones are separate files after B; Slices 2+3 both edit the detail renderer — serial keeps the small-file conflict out of the critical path. |
| **D8** | Verify script location/shape | **dwight** | `scripts/verify_server_decomposition.sh` printing `PASS\|FAIL <criterion> <value> <threshold>` for C1–C8 (as `t_21a3e301` names it); run on the deploy host with private DBs for C1/C2 and in the repo for C5/C6 | Matches `t_21a3e301`'s required script name; `check-sha.sh` already lives in `/home/ian/notthott-serve/` while `land.sh` is in `scripts/`; a single script makes the amy re-run deterministic. |
| **D9** | Record the dated supersession entries (§5.2) after QA GREEN | **OWNER-ONLY** (scope / rule change) | Draft in §5.3; owner dates/signs; `DECISIONS-LOG.md` entry same date | §17 delegation does not delegate rules supersession; the authorizing ruling `dc26e29` only pre-authorizes the supersession *after* the QA GREEN trigger — the trigger entry is the owner's. |
| **D10** | Any scope expansion: moving the remaining ~4,900 renderer lines, adopting a framework (Option C), adding runtime dependencies | **OWNER-ONLY** (scope) | **No** — out of scope for this work stream; re-open via a new brief only if measured residual conflicts remain after QA | §2 C cost; §17 bounds: ruling authorizes the decomposition work stream only, no rules-version bump, no risk acceptance. |
| **D11** | Accepting any non-byte-identical control route (a "justified diff") | **OWNER-ONLY** (risk acceptance) | **Never silently** — a C1 mismatch is a REFUSE; any waiver is a dated owner risk acceptance | `OWNER-RISK-*.md` class; C1 is the core behavior-preservation proof. |

---

## 7. Out of scope (what this explicitly does not do)

- No code edits, no kanban cards created, no push, no PR, no branch other than this brief's
  `brief/server-hotspot-t_6bb8757d`. This brief writes only `docs/evidence/SERVER-HOTSPOT-BRIEF.md`.
- Does not choose a web framework or add any runtime dependency; does not adopt Option C.
- Does not move the remaining ~4,900 lines of existing renderers out of `server.py` (only the
  queued records/zones renderers per D4).
- Does not change any URL, HTML copy, CSS, route order, status code, error envelope, OpenAPI path,
  schema, DB, query, or provenance label; does not regenerate `openapi.json` unless it is
  byte-identical.
- Does not edit `PLAN.md`, `DECISIONS-LOG.md`, `FEATURES.md`, `ORACLE.md`, `GOAL.md`, any existing
  brief, or any historical QA/validation report; does not lift the hotspot rules (owner-only, §5).
- Does not fix `scripts/land.sh` (its cherry-pick abort is cited as the bottleneck; changing the
  landing tool is a separate scope decision).
- Does not re-litigate recorded owner rulings (`OWNER-RISK-*.md`, §17, D1).
- Does not claim any comparable-site structural pattern before `docs/evidence/COMPARABLE-SITES-RESEARCH.md`
  (`t_93fdcacc`) lands.
- No bulk export, no Blizzard data, no DB/`*.sqlite` in git; `sketches/` stays untracked.

---

## 8. Smallest first slice (one card could deliver this as a proof)

**S1 alone — extract the `/api/v1/*` arms (13 arms, 346 lines) + the JSON 404 fallback into
`api_surface.py` behind an ordered `routes.py` registry** (plus the static/asset block, 118 lines,
if the card has room). It proves the seam with zero user-visible HTML change: all 22 OpenAPI paths
still serve, `test_openapi_contract.py` 28/28 green, the C1 API/static sha256 hashes match, the full
848-test suite passes, and `_handle_get` drops by ≥ 400 lines. Everything else (HTML arms, renderer
co-location in `records_surface.py`/`zones_surface.py`, structural guard, verify script) applies the
same pattern and is checked by the same criteria in the same card.

---

## 9. Command evidence appendix (re-runnable)

```sh
# base
git -C /home/ian/projects/notthott rev-parse origin/main            # dc26e294…
git -C /home/ian/projects/notthott show origin/main:toolkit/notthott/server.py | wc -lc   # 9899 485727
git -C /home/ian/projects/notthott show origin/main:toolkit/notthott/server.py | sha256sum # b9c08c22…
# AST census (def/class, spans, dispatch arms, longest functions)
python3 - <<'PY'
import ast, subprocess
src = subprocess.check_output(["git","-C","/home/ian/projects/notthott","show","origin/main:toolkit/notthott/server.py"], text=True)
t = ast.parse(src)
print("def", sum(isinstance(n,(ast.FunctionDef,ast.AsyncFunctionDef)) for n in ast.walk(t)),
      "class", sum(isinstance(n,ast.ClassDef) for n in ast.walk(t)))
print("slicehandler", [ (n.lineno,n.end_lineno) for n in t.body if isinstance(n,ast.ClassDef) and n.name=="SliceHandler"])
print("_handle_get", [ (n.lineno,n.end_lineno) for c in t.body if isinstance(c,ast.ClassDef) for n in c.body if isinstance(n,ast.FunctionDef) and n.name in ("_handle_get","_handle_post")])
PY
# history
git -C /home/ian/projects/notthott log origin/main --oneline -20 -- toolkit/notthott/server.py
git -C /home/ian/projects/notthott log origin/main --since="30 days ago" --oneline -- toolkit/notthott/server.py | wc -l  # 65
git -C /home/ian/projects/notthott log origin/main --since="30 days ago" --oneline | wc -l                           # 210
# Diff page card
git -C /home/ian/projects/notthott show --numstat 776dfc9 -- toolkit/notthott/server.py   # 1042 49
# tests / openapi / budget
cd /home/ian/projects/notthott/toolkit && python -m unittest discover -s tests  # measured 847 pass + 1 scratch-only env failure (391.38s); 848 in repo
git -C /home/ian/projects/notthott show origin/main:toolkit/openapi.yaml | wc -l    # 3132
git -C /home/ian/projects/notthott show origin/main:toolkit/notthott/data/openapi.json | wc -l  # 5232
# board snapshot (17:20:12 EST): 5 running, 22 todo; root incidence t_e78212d8=10, t_b57d1279=8, t_6bb8757d=5, t_93fdcacc=5, t_a6cafe96=4
python3 - <<'PY'
import sqlite3
c = sqlite3.connect('/home/ian/.hermes/kanban/boards/notthott/kanban.db')
print(c.execute("select status,count(*) from tasks group by status").fetchall())
PY
# land.sh
sed -n '53,59p' /home/ian/projects/notthott/scripts/land.sh
# live deploy gate
/home/ian/notthott-serve/check-sha.sh
```

*End of brief. Verdict line: **RECOMMENDED PICK — Option B (route registry + per-surface handler
modules), behavior-preserving; supersession only after land + deploy + QA GREEN.***
