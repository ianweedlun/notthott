# docs/evidence/DIFF-PAGE-BRIEF.md — The Diff page + data-release page (open beat, wedge 3)

**Status:** acceptance-criteria brief only (no code, no schema/OpenAPI/eval edits, no cards cut).
**Date:** 2026-12-23. **Task:** `t_6b394bda` (fry).
**Anchors:** repo `origin/main` `e1774ff`; live demo `https://notthott.weedlun.me` served build
`1.60.1.71619` (manifest `build_key 2544a6cb…`, hotfix `applied`, `entries_total 113,135`; verified by
curl 2026-12-23). Private data `/home/ian/notthott-data/`.
**Read for this brief:** `PLAN.md` §17/§18 D, `docs/evidence/DIFF-V0.md`, `docs/evidence/CLASSIC-ERA-EXPORT.md`, `GOAL.md`,
`UX-BEAT-PLAN.md`, `PAGES.md`, `ORACLE.md`, `FEATURES.md` §4/§6.5, `docs/evidence/SERVED-DATA-BRIEF.md`,
skill `notthott`, skill `wow-forever-forensics`.

**Evidence labels used here:** **V** = observed today (file read, SQL/read-only query, curl, live
endpoint) with the source named; **I** = inference from V facts; **D** = decision an owner must rule.

---

## 1. Ruling reconciliation — what may be published (core of this brief)

### 1.1 The recorded rulings, in order

| When | Record | What it actually says |
| --- | --- | --- |
| 2026-12-22 clarify session | `PLAN.md` §17, "Open Diff (ruled)" (added in commit `872af31`) | *"wait for a live-build-to-live-build diff before publishing anything; do not publish the live-vs-PTR dry-run. Classic Era 1.15.x export acquisition approved `t_a73ed88c` (private, pinned, build-only)."* |
| 2026-12-22 14:20 EST | `67fa3b6` / `docs/evidence/CLASSIC-ERA-EXPORT.md` | Classic Era `1.15.9.71313` export acquired **privately**, build-only; report counts only. Acquisition followed the approval in §17; **no publication permission is recorded in this commit.** |
| 2026-12-22 15:58 EST | `ca10296` / `docs/evidence/DIFF-V0.md` | Engine `diff_exports.py` + diff SQLite produced for **live Forever `1.60.1.71542` vs Classic Era `1.15.9.71313`** (private SQLite; no page/server changes). |
| 2026-12-22 18:53 EST | `6d96136` / `PLAN.md` §18 D | Roadmap line: *"Diff page + data-release page on the pinned Forever-vs-Era diff (owner ruling: publish only a live-build-to-live-build diff; the Era export + diff sqlite now exist)"* — the same sentence both names the Forever-vs-Era diff as the page's basis **and** restates a ruling that permits only live-build-to-live-build publication. |
| 2026-12-22 (FEATURES brief, written before DIFF-V0 landed) | `FEATURES.md` §6.5, §8 #4 | *"what the Era diff itself may publish is still open — see `PLAN.md`"*; *"what the Era diff publishes follows the `PLAN.md` ruling."* |
| 2026-12-23 | `GOAL.md`, `PLAN.md` §17 amendments | No later owner ruling on Diff publication exists in `PLAN.md` §17 (the 2026-12-23 rulings cover re-pin pre-authorization and rare-layer Slice 4 only). `git log --all` shows no other ruling commit. |

### 1.2 What the record supports (verdict)

- **No recorded ruling authorizes publishing the Forever-vs-Era diff today.** The only publication
  rule on record is `PLAN.md` §17: *wait for a live-build-to-live-build diff before publishing
  anything; do not publish the live-vs-PTR dry-run.* The Era diff is a **cross-product,
  cross-branch** comparison (`wowf 1.60.1.71542` vs `wow_classic_era 1.15.9.71313`), not a
  live-build-to-live-build diff. §18 D's parenthetical re-states that restriction; it does not
  supersede it. `FEATURES.md` §6.5 had already flagged the Era diff's publication as open. → **V**
- **Consequently, on the recorded rulings:** the Forever-vs-Era diff and the live-vs-PTR dry-run
  (`UPGRADE-DIFF-02-PTR.md`, 71542 vs 1.60.2.71567) are **internal-only**; the only publishable
  diff class is **live-to-live** (same product `wowf`, both live builds, e.g. `1.60.1.71542` vs
  `1.60.1.71619`). **No live-to-live diff has been run yet** (`docs/evidence/DIFF-V0.md` is Era-based; the diff
  SQLite pins are 71542 live / 1.15.9.71313 Era — verified by SQL on `diff_meta`).
- **This is genuinely ambiguous** between two owner intents: (A) §17 literally means the Era diff
  must stay internal until an owner ruling says otherwise; (B) §18 D shows the owner expected the
  pinned Forever-vs-Era diff to be the page's basis and the parenthetical was a restatement of the
  PTR exclusion, not a bar on the Era diff. The brief therefore specifies **both options** (§1.3),
  recommends no publication without an explicit ruling, and writes every acceptance criterion so
  either option slots in with a one-line switch (a `diff_publish_policy` value in config/release
  metadata — see §6/§8).

### 1.3 Options and measured consequences (owner picks — D1)

> **RULED 2026-12-23 (owner, interactive chat): Option B** — publish the pinned Forever-vs-Era diff
> (re-run at 71619) with cross-namespace labels; PTR internal-only. Recorded in `PLAN.md` §17; the
> `diff_publish_policy` switch takes the Option-B value. Implementation criteria read with Option B active.

| | **Option A — strict §17** | **Option B — §18 D reading** |
| --- | --- | --- |
| Publishable diffs | live-to-live only (`wowf` build ↔ later `wowf` build) | live-to-live **and** pinned Forever-vs-Era, each with explicit cross-namespace labels |
| Internal-only | Forever-vs-Era diff; live-vs-PTR dry-run | live-vs-PTR dry-run only |
| What `/diff` can show first | the 71542→71619 live↔live diff (must be run with `diff_exports.py`; not yet produced) | the existing 71542-vs-Era diff (must be re-run at 71619 first — §1.4) |
| "New in Forever" badges | **blocked** (requires the Era diff) until the Era diff is publishable; live↔live can drive "Changed since 71542" only | allowed, derived from `diff_entity.verdict = only_live` |
| Measured data volume behind the page (Era diff, `diff_kind_summary` **V** via SQL) | not shown | item 6,664 only_live / 5,806 only_era / 3,390 changed / 15,246 unchanged; spell 6,811 / 4,869 / 6,838 / 19,542; quest 1,910 / 2 / 5 / 4,800; npc 189 / 0 / 0 / 1; object 670 / 8 / 0 / 856 |
| Honesty caveats that must ride along (both options) | build pins on every value; build-only vs hotfix boundary; partial-field kinds; skipped tables | same **plus** cross-product label (`wowf` vs `wow_classic_era`), different defs snapshots, 156 shared tables with differing column lists, `dbcache_status` live `applied` vs Era `missing` (`docs/evidence/DIFF-V0.md` Pins/Caveats) |
| Ship risk (I) | low provenance risk; page v1 ships with a small live↔live census (not yet measured) | defensible only with the explicit "different game branch/product; not a like-for-like build delta" banner; the hotfix boundary means some "changed" rows may reflect hotfixes, not branch differences (`docs/evidence/DIFF-V0.md` Caveats; `docs/evidence/CLASSIC-ERA-EXPORT.md` Caveats) |

**Recommendation (I, not a ruling):** do not publish the Era diff until the owner records a ruling
(D1). Build Slice 1 so it is policy-agnostic and can serve either the live↔live diff or the Era
diff from the same loader/schema. A live↔live diff (71542→71619 or current→next) can be produced
with the existing engine without any new permission; it is the only class §17 permits.

### 1.4 Re-pin consequence (measured — blocks display of the existing diff)

- The held diff SQLite is **71542-based** (`diff_meta`: `live._meta.build_version = 1.60.1.71542`,
  `build_key 8974db19…`), while the live served build is **`1.60.1.71619`** (`build_key 2544a6cb…`,
  verified in `/api/v1/manifest` today). The 71619 export **is held**
  (`/home/ian/notthott-data/wowf-1.60.1.71619.sqlite`, 155,160,576 bytes, created 2026-12-23 11:05)
  — no 71619 diff has been run. → **V**
- Re-pin discipline (`ORACLE.md`, `GOAL.md` done-when #3, `docs/evidence/SERVED-DATA-BRIEF.md` F9): a page must
  not display a diff whose live side is an older pin under a 71619 header. **AC-DIFF-PIN:** every
  diff response/page carries both side pins; if the published diff's live pin ≠ the served manifest
  build, the page renders a visible stale-pin banner naming both pins and badges are suppressed
  (§5). Re-running the engine at 71619 is a prerequisite for Slice 2 and a card-level decision (D3).

---

## 2. What exists today (observed grounding)

| Fact | Evidence |
| --- | --- |
| `/diff`, `/data-releases`, `/api/v1/diff`, `/api/v1/data-releases` all **404** on the live demo | curl 2026-12-23 **V** |
| Engine exists: `toolkit/notthott/diff_exports.py`, CLI `notthott diff-exports --live --era --out --report-json` (`cli.py:286-291,445-455`) | **V** |
| Diff SQLite schema v1: `diff_meta(key,value)`, `diff_table(...)`, `diff_entity(kind, entity_id, verdict, changed_fields_json, live_hash, era_hash)`, `diff_kind_summary`, `diff_field_status`. Verdicts: `unchanged` / `changed` / `only_live` / `only_era`. **No raw values** — field names + hashes only. | `diff_exports.py:10-29,481-500`; `docs/evidence/DIFF-V0.md:42-48` **V** |
| No server loader/route/manifest entry for a diff exists; no `--diff-db` CLI flag | grep + `cli.py:31-79` **V** |
| Server is a single sequential GET chain `SliceHandler._handle_get` at `server.py:8338-9327`; JSON only under `/api/v1/*`; unknown API → JSON 404, unknown HTML → HTML 404 (`9324-9326`) | **V** |
| HTML shell: `_html_page(title, body, drawer_html, icons_enabled, full_title)` at `server.py:1158`; build drawer `_banner_html` at `1196-1226`; shared CSS `_SHELL_CSS` (`.badge`/`.good/.warn/.bad/.info` at `344-350`; `.annot-line/.annot-chip` at `350`; `.crumb` at `279-282`; `.bfilters/.bf-btn/.bf-clear` at `529-537`; `.pager` at `527-528`) | **V** |
| Badge precedent: rare badge on `/npcs/{id}` — `_npc_object_html` at `server.py:3817`, chip emitted `3945-3953` as `<p class="annot-line"><span class="badge info annot-chip" aria-label="…">Rare</span> <span class="muted">…</span></p>`; details row `3953-3966`; placed under the subtitle before the availability badge. Only generic `_badge()` (availability states, `145-153`) exists; **no new/changed badge exists**. | `server.py`; `585b187` **V** |
| `/api/v1/manifest` (live) has 11 keys (`schema_version, code, product, build, hotfix, tool, export, tables, layers, oracle, gaps`); **no release id / `data_release` / `generated_at`** (only `oracle.generated_at`); `manifest.build_manifest` at `manifest.py:69-165` | curl + code **V** |
| OpenAPI: `toolkit/openapi.yaml` → `toolkit/scripts/generate_openapi_json.py` → `toolkit/notthott/data/openapi.json` (served at `/api/v1/openapi.json`, `server.py:8346-8366`); CI drift guard `.github/workflows/ci.yml:84-88`; contract path set `toolkit/tests/test_openapi_contract.py:95-122`. Live spec version `0.5.0`, 21 paths, no diff/release paths. | **V** |
| Home nav has 14 unique hrefs; **no Diff or Data-releases link** | curl 2026-12-23 **V** |
| Snapshots held privately: `wowf-1.60.1.71542.sqlite`, `wowf-1.60.1.71619.sqlite`, `classicera-1.15.9.71313.sqlite`, `diff-forever-1601-vs-era-1159.sqlite` (16,527,360 bytes). **No SoD snapshot.** | `ls /home/ian/notthott-data/` **V**; operator note |
| Tools mapping facts: request kinds `item, spell, quest, npc, object`; tables 952 shared / 209 live-only / 15 era-only; 6 tables skipped (no ID: `BroadcastText`, `ModelFileData`, `ModifiedCraftingItem`, `ResearchProject`, `TextureFileData`, `UIEventToast`); 156 shared tables with differing column lists; quests compare `unique_bit_flag` only, npcs compare name only | `docs/evidence/DIFF-V0.md` §Method/Caveats **V** |

---

## 3. Page specification (design language: SSR, JS-off baseline, 390px, no LLM)

Both pages use the existing shell (`_html_page`), the default build/provenance drawer
(`_banner_html`), the `Where this came from` closed `<details>` block, plain server-rendered tables,
GET-form filters, server-side `?page=N` pagination, and the existing `.badge` classes. No new JS
dependency; no client-side rendering; no LLM text; every displayed number/label carries a build pin.

### 3.1 `/diff` — the diff page

**Route:** `GET /diff` (HTML, 200; 404 for unknown query values is 400/404 HTML with honest note).
**Query params (all optional, shareable, JS-off GET form):** `kind` ∈ {item, spell, quest, npc, object}
(default: all five, sectioned); `verdict` ∈ {all, only_live, only_era, changed, unchanged}
(default `all` or `only_live` for a kind view — spec picks one, see AC); `page` (positive integer;
out-of-range → HTML 404 as browse indexes do, `server.py:8680-8700`).

**Anatomy (top to bottom, 390px-first):**
1. `.crumb` → `Home / Diff`.
2. `<h1>Diff</h1>` + one plain-language line: which two pins are compared, in the order
   **`<left label> <product> <build>` vs `<right label> <product> <build>`**, with each side's
   `dbcache_status` and the scope note. Examples:
   - Option A: `Live 1.60.1.71542 (wowf, hotfixes applied) → Live 1.60.1.71619 (wowf, hotfixes applied)`
   - Option B: `Live 1.60.1.71619 (wowf, hotfixes applied) vs Classic Era 1.15.9.71313 (wow_classic_era, build-only)` + a visible **"Different product/branch — this is not a like-for-like build delta"** note.
3. Provenance paragraph rendered from `diff_meta` (no hard-coded numbers): tool version, schema
   version, both build keys, defs commits, export timestamps, diff SQLite sha256/determinism note
   (`docs/evidence/DIFF-V0.md` Pins/Reproduce).
4. **Kind summary table** (from `diff_kind_summary`): kind, `only_live` (labelled **"New in
   Forever"** only when the pinned diff is Forever-vs-Era; for live↔live label **"Added in <right
   build>"**), `only_era`/removed, `changed`, `unchanged`, total. Counts must match SQL exactly.
5. **Field-change breakdown** (from `diff_field_status`): per kind, per logical field, count of
   rows changed; unresolved fields shown as **"not compared — column absent on both sides"**, not
   as zero (quests/npcs partial by construction, `docs/evidence/DIFF-V0.md` Caveats).
6. **Per-record table** for the selected kind/verdict: entity ID (linked to the existing record
   page `/items/{id}`, `/spells/{id}`, `/quests/{id}`, `/npcs/{id}`, `/objects/{id}`), verdict
   badge, changed field names (from `changed_fields_json`; names only, **no values** — the diff DB
   stores hashes only). Paged (e.g. 100/row per page; exact page size is an implementation
   constant recorded in the test).
7. **Table-census detail** in a closed `<details>` (shared/live-only/era-only table counts, skipped
   tables list with reason, per-table top deltas) — keeps the reading path calm (UX-BEAT-PLAN §1
   "provenance one click away").
8. **Where this came from** closed `<details>`: diff input artifacts, pins, hashes, method note,
   skipped-table note, hotfix-boundary caveat, and the publication-policy value (§6) that decided
   what is shown.
9. Footer disclaimer as the shell provides.

**States (must be distinct, honest empty-vs-missing):**
- diff DB not configured / unset `--diff-db` → **503** HTML page: "Diff not configured — no pinned
  diff artifact is attached to this server" (not an empty 0-count table).
- diff DB missing/unreadable → 503 with the path-less reason; never stale-200.
- diff DB present but zero rows for a kind → honest empty state ("no entities compared for this
  kind") distinct from "kind not in diff" (unknown kind → 400/404).
- published diff's live pin ≠ served manifest build → **stale-pin banner** naming both pins; per
  §1.4 badges are suppressed; the page still renders the pinned diff it actually holds.
- Option A with no live↔live diff artifact → 503/empty "no publishable live-to-live diff yet"
  (do not fall back to the Era diff; a policy switch is explicit).

**Acceptance criteria (see §8 Slice 1 for the full set):** SSR HTML contains the summary counts
matching `diff_kind_summary` exactly; `?kind=&verdict=&page=` round-trips via GET form with JS off;
390×844 no overflow; provenance drawer present; no raw diff values; every pin rendered from the DB.

### 3.2 `/data-releases` — the data-release page

**Route:** `GET /data-releases` (HTML index) and `GET /data-releases/{release_id}` (detail, e.g.
`v2026.12.1`; unknown id → 404 HTML).
**Anatomy:** `.crumb` → `Home / Data releases`; `<h1>Data releases</h1>`; one-line definition
("each release pins every input layer; re-pinned on every Forever build re-pin and on every layer
re-import"); a table of releases (id, date, live build pin, layer pins summary, diff artifact if
any, link to detail); detail page shows the full release record: release id, created date, build
pin (`product`, `version`, `build_key`, `locale`, `hotfix.status`, `dbcache_sha256`), per-layer
pins (client/world/oracle/rules versions/artifacts from `docs/evidence/SERVED-DATA-BRIEF.md` grammar:
artifact id, source type, commit/release/namespace, target build, retrieved_at, sha256), diff
artifact pin (both sides + sha256 if attached), and the re-pin trigger that produced it. All
values come from a release metadata JSON (private artifact, outside git; §6) — no values typed in
templates. Closed `Where this came from` drawer with the manifest/release provenance.

**States:** no release metadata configured → 404/503 explicit "no data release recorded" (not a
blank table); release with missing optional artifact → `not recorded` (amber missing), distinct
from `present`/`not applicable`; release id malformed → 404.

### 3.3 Navigation

Add a `Diff` link and a `Data releases` link to the existing nav (desktop + 390px) and expose the
current release id in the build drawer (`_banner_html`) and footer line. Acceptance: every live
surface reachable in ≤2 clicks from `/` (UX-BEAT-PLAN §4 rule); 0 `href="#"`; nav counts/links
match routes with 200.

---

## 4. API contracts (`/api/v1/*`, OpenAPI-governed)

All new paths are GET/HEAD only (existing CORS GET/HEAD rule), JSON, consistent error shapes
(`error` + `message`); 404 unknown id/kind, 400 invalid params, 503 diff/release store not
configured. **OpenAPI is never hand-merged:** edit `toolkit/openapi.yaml`, run
`python toolkit/scripts/generate_openapi_json.py` (with test extras), commit both
`toolkit/openapi.yaml` and the regenerated `toolkit/notthott/data/openapi.json`; extend
`toolkit/tests/test_openapi_contract.py` path set and contract tests in the same card; CI drift
guard (`.github/workflows/ci.yml:84-88`) must stay green.

| Path | Query / params | Response (fields; values from diff/release store, never hard-coded) |
| --- | --- | --- |
| `GET /api/v1/diff` | — | `policy` (publication-policy value), `diff` object: `{id, schema_version, live:{product,build,version,build_key,locale,source,dbcache_status}, era:{…}, tool_version, generated_from:{artifacts}, stale_vs_manifest: bool}`, `kinds[]` (from `diff_kind_summary`: kind, only_live, only_era, changed, unchanged), `fields[]` (from `diff_field_status`), `skipped_tables[]`, `caveats[]`. 503 when no publishable diff is attached (never an empty 200). |
| `GET /api/v1/diff/{kind}` | `verdict`, `page`, `page_size` | kind, verdict filter, `total`, `page`, `page_size`, `rows[]`: `{kind, entity_id, verdict, changed_fields:[…]}`, same pins/envelope as `/api/v1/diff`. 400 unknown kind/verdict; 404 page out of range. |
| `GET /api/v1/diff/records/{kind}/{entity_id}` (optional v1.1) | — | one record's verdict + changed field names + pins (used by badges/embeds). 404 if absent from diff. |
| `GET /api/v1/data-releases` | `page`, `page_size` | `releases[]`: `{id, created_at, build:{version,build_key,product,locale}, layers[], diff_id?}`, `total`. |
| `GET /api/v1/data-releases/{id}` | — | full release object (same shape as detail page's provenance: pins, artifacts, re-pin trigger, diff pin). 404 unknown. |
| `GET /api/v1/manifest` (extend) | — | add additive `release` block: `{id, created_at, policy, diff_available: bool}` — see §6. Existing keys unchanged (contract test `test_manifest_contract` must remain valid plus new assertions). |

**Versioning (Slice 4):** additive only under `v1`; no removal/rename of existing fields; bump spec
`info.version` (`0.5.0` → `0.6.0` for this feature set) and record the additive-only promise in
`openapi.yaml` description/`docs/evidence/SELF-HOST.md` API section. Breaking change ⇒ new `/api/v2` path prefix,
never in-place. Docs/response include `diff_id`/`release_id` so consumers can pin responses.

---

## 5. Per-record New/Changed badges

**Kinds covered:** the five kinds present in `diff_entity` — `item`, `spell`, `quest`, `npc`,
`object`. Record pages in Slice 2: `/items/{id}`, `/spells/{id}`, `/quests/{id}`,
`/npcs/{id}`, `/objects/{id}`.

> **Amended 2026-12-28 (Go head items parity Slice 2, `t_ef6415ad`):** `/items` browse rows are
> **in scope** alongside `/items/{id}` record detail for `kind = 'item'` (other kinds' record and
> browse pages unchanged here). On `/items` browse rows `only_live` renders **New in Forever**
> (`badge badge-sm badge-success text-xs`), `changed` renders **Changed** plus a capped inline
> changed-field summary (full list in tooltip, API and provenance drawer), `unchanged` and
> live-listed `only_era` rows render **no badge**, and a row absent from `diff_entity` renders
> no badge plus an explicit muted **no verdict in pinned diff** note (so absence is never read
> as unchanged). The pin gate and single drawer note `"diff pinned to <pin>; served build <build>"`
> below apply to both browse and detail; all verdicts come from `diff_entity` only (never
> `diff_table`). Full reconciliation and verification are in
> `docs/evidence/ITEM-DIFF-BADGES-2026-12-28.md`.

**Derivation (single source, no inference):**
- `diff_entity(kind, entity_id, verdict = only_live)` → badge **"New in Forever"** *only when the
  published diff is Forever-live vs Classic Era* (Option B). Under Option A (live↔live only) this
  badge is not rendered; a live↔live `changed` row may render **"Changed since <left build>"**.
- `verdict = changed` → **"Changed"** with the changed logical field names from
  `changed_fields_json` in the tooltip/details row.
- `verdict = only_era` → never rendered on a live record page (the record is not in the live
  kind page set); if an Era-namespace record surface ever exists it is labelled separately.
- `verdict = unchanged` or entity absent from the diff → **no badge** (absence is not "unchanged"
  in the API: the API states "not in diff" distinctly).
- **Pin gate:** badge renders only if the published diff's live pin equals the served manifest
  build and the page's own record provenance matches; otherwise no badge + a single neutral note
  in the drawer ("diff pinned to <old>; served build <new>").

**Placement (follow the rare-badge precedent, `server.py:3945-3953`):** inside the record-page
body, under the subtitle/`.firstline` and before the availability badge, as
`<p class="annot-line"><span class="badge <new|changed>">…</span> <span class="muted">…</span></p>`;
one `.annot-line` per page; no change to the hero `<h1>`, quality colors, or tooltip card. Add the
badge CSS to `_SHELL_CSS` using the existing palette/AA contrast tokens (QA-04 note: server badge
contrast is a checked baseline; measure with `impeccable detect` at 1440×900 and 390×844).

**Provenance / tooltip:** the badge carries an `aria-label` and a visible muted companion line
naming both pins and the diff id (e.g. `present in wowf 1.60.1.71619, absent in wow_classic_era
1.15.9.71313 · diff <id>`), plus a row in the page's existing `Where this came from` drawer
(`Diff status` → verdict · diff id · both build pins · method `diff_exports v1`). No raw values.

**Copy rules (forensics skill pitfalls — measured, binding):**
- "New in Forever" is a **diff fact** ("present in the Forever export, absent in the Era export"),
  **never a ship date**. Ship-date cutoffs are upper bounds and ID-block monotonic dating breaks at
  obfuscation-gap seams; no date claim in badge copy/tooltip/API.
- **Withheld ≠ placeholder names.** Withholding is `ItemSparse` row absence while the `Item` row
  persists; placeholder names (`NOT USED`, `[DNT]`, …) are legacy junk. If any "withheld" depth is
  shown later it is a **separate labelled state** (`client-withheld`), never merged with
  "new-in-Forever".
- **3-way classification (Era / SoD-only / new-in-Forever) is deferred.** No SoD snapshot is held;
  badges v1 are the 2-way Era-vs-Forever diff. SoD acquisition (e.g. wago.tools CSV by build) is a
  separate later slice (§10 D5), not a hidden dependency.
- Do not cite daveondev funnel counts / the sealed-guess set as parity targets (not reproducible
  from local tables; `wow-forever-forensics` "Known open questions"). Methodology reference:
  `docs/research/daveondev/METHODOLOGY.md` on branch `research/daveondev` (commit `b32b870`).

---

## 6. Data-release identity + re-pin cadence

**Gap being closed (V):** live `/api/v1/manifest` has no release id; `FEATURES.md` §5C/§6.5 flags
"a written data-release id shown in manifest + pages" as the missing piece; `/data-releases` is 404.

**Spec:**
- **Release id grammar:** `vYYYY.M.P` (owner ruling on re-pin cadence, `PLAN.md` §17: "every data
  release (vYYYY.M.P)"). One id per data release, monotonic, never reused. Assign by an operator
  at release creation, recorded in a **release metadata JSON** private artifact outside git (path
  supplied to the server via `--release-index`/`--releases-dir`, exact flag name an implementation
  detail; no data in git). The release record fields: `id`, `created_at` (ISO-8601 UTC),
  `build` (product/version/build_key/locale/hotfix/dbcache_sha256), `layers[]` (artifact id, layer,
  source/commit/release/namespace, target_build, retrieved_at, sha256 — `docs/evidence/SERVED-DATA-BRIEF.md`
  provenance block), `diff` (`{id, schema_version, live, era, sha256, policy}` or null),
  `repin_trigger` (enum: build-pin-change / layer-reimport / rules-version-change / other),
  `policy` (`diff_publish`: `live_only` | `live_vs_era`).
- **Manifest (`/api/v1/manifest`):** add additive top-level `release`:
  `{id, created_at, policy, diff_available}` (null/explicit when no release metadata configured —
  never a fabricated id). The build drawer and `/data-releases` render the same id from the same
  source; a page↔manifest disagreement is a test failure.
- **Re-pin cadence tie-in (`PLAN.md` §17, `GOAL.md` done-when #3):** every data release re-pins
  Polestar; each new Forever build is re-pinned and the Diff/data-release page updated within one
  week of the build-watch wake (re-pin pre-authorized). Every release event (build-pin change,
  layer re-import, derived rules-version change — `docs/evidence/SERVED-DATA-BRIEF.md` §4.3 triggers 1-3) mints
  a new release id and, when a diff is attached, a new diff pin. A release without a diff must
  render `diff: not recorded` (amber missing), not a stale diff.

---

## 7. Namespace discipline (never mixed; honest empty vs missing)

- **Three namespaces must stay separate everywhere:** live Forever `wowf 1.60.1.71619` (served),
  Classic Era `wow_classic_era 1.15.9.71313`, PTR `1.60.2.x` (e.g. `1.60.2.71567`, internal-only
  dry-run). `GOAL.md` constraints + `ORACLE.md` + `docs/evidence/SERVED-DATA-BRIEF.md` F9.
- Every diff row, table, API object and page label carries **both side pins** (`product`, `version`,
  `build_key`, `dbcache_status`); no value is shown without its pin. Cross-namespace pages (Option
  B) show a permanent "different product/branch" label; PTR never appears on a public page.
- **Like-for-like caveat:** the live vs Era comparison is hotfix-applied vs build-only; the
  like-for-like comparator for Era is the build-only CDN live baseline (`docs/evidence/CLASSIC-ERA-EXPORT.md`
  Caveats). Cross-branch claims are column-aware/keyed only; `diff_exports.py` compares intersecting
  column names by id, and 156 shared tables differ in column lists.
- **Honest states, rendered differently:** `empty` (present, value blank) vs `missing` (no row /
  absent from export) vs `not compared` (column/table not resolvable — e.g. 6 skipped tables,
  quest/npc partial fields) vs `not configured` (artifact unattached → 503) vs `stale pin`
  (banner). Counts are only ever from the pinned artifact; no rounding up to look complete.

---

## 8. Slice plan (each with checkable stop conditions + file-touch set)

> **Hotspot rule (binding on every implementation card):** `toolkit/notthott/server.py` is a
> **HOTSPOT** — Rare Slice 4 (`t_d38f6437`) is running and touches `server.py` / `ask.py`.
> Implementation cards for this brief must (a) carry a coordination comment on the card naming
> this brief and the files they touch, (b) **land after `t_d38f6437` finishes** (fresh disk read
> before every patch; one card at a time on `server.py`), and (c) not touch `ask.py`.
> `toolkit/openapi.yaml` + `toolkit/notthott/data/openapi.json` are also a shared contract file
> (known hotspot, UX-BEAT-PLAN §5 note): same serialization — coordination comment, fresh read,
> one card at a time.

### Slice 0 — This brief (DONE when committed)
- **Deliverable:** `docs/evidence/DIFF-PAGE-BRIEF.md` only; no code/OpenAPI/PLAN edits.
- **Stop condition:** committed by explicit path; ruling reconciliation + routes + API + badges +
  release-id + namespace + slice ACs + hotspot note present; `git show --stat HEAD` lists only
  `docs/evidence/DIFF-PAGE-BRIEF.md`.

### Slice 1 — Diff page v1 (policy-agnostic)
- **Goal:** `/diff` SSR page + `/api/v1/diff` + `/api/v1/diff/{kind}` reading a private diff
  SQLite via a read-only loader; publication policy gate; honest states; OpenAPI + contract tests.
- **Named file-touch set:** new `toolkit/notthott/diff_store.py` (read-only loader + policy gate);
  `toolkit/notthott/server.py` (HOTSPOT: route chain, page render, `_SHELL_CSS` badge/table styles,
  `_handle_get` additions only); `toolkit/notthott/cli.py` (add `--diff-db` flag + pass to
  `make_server`; `--diff-policy`/release-policy read); `toolkit/openapi.yaml`; regenerated
  `toolkit/notthott/data/openapi.json`; new `toolkit/tests/test_diff_page.py`;
  `toolkit/tests/test_openapi_contract.py` (path set + contract).
- **Acceptance criteria (all checkable):**
  1. `GET /diff` returns 200 HTML with the shell (`_html_page`), crumb, both side pins rendered
     from `diff_meta`, kind summary table whose counts equal `SELECT count(*) FROM
     diff_kind_summary` for all five kinds, field breakdown, paged per-record table, closed
     provenance drawer; `curl` with no JS + a JS-disabled render shows all of the above.
  2. `?kind=item&verdict=only_live&page=2` (and invalid kind/verdict/page) behave per §3.1
     (400/404 HTML, server-side pager); the GET form round-trips without JS.
  3. `GET /api/v1/diff` and `/api/v1/diff/{kind}` return the envelope in §4; counts match SQL;
     unknown kind → 400 JSON; unattached diff → 503 JSON with honest message (not `{"rows":[]}`).
  4. Policy gate: with `policy=live_only` and no live↔live artifact attached, `/diff` + API do
     **not** serve the Era diff; with `policy=live_vs_era`, the pinned Era diff serves with the
     cross-product/branch banner and hotfix-boundary caveat. (A synthetic two-fixture DB test
     proves both branches without real client data.)
  5. Every response/page contains no raw diff values (field names + hashes only); stale-pin
     banner appears when live pin ≠ served manifest build.
  6. OpenAPI regenerated by the script (CI drift guard green); contract test exact-path set +
     new diff routes; `python -m unittest discover -s toolkit/tests` green; no `--diff-db` →
     existing behavior unchanged (503 only on the new route).
  7. Live-URL QA (separate QA card): `/diff` 200 on deployed SHA, detector 0 findings at
     1440×900 + 390×844 after triage, 0 overflow, no `href="#"`.
- **Stop condition:** deployed `/diff` returns 200 with counts matching the diff SQLite, API
  parity on sampled kinds, tests + CI drift guard green, QA-signed on deployed SHA.

### Slice 2 — Badges on record pages
- **Prerequisite:** diff re-run at the **served** build pin (71619) so the live side matches the
  served manifest (§1.4); owner decision D1 if Era diff is the source (Option B).
- **Goal:** per-record New/Changed badge on the five record pages, pin-gated, provenance in the
  existing drawer, forensics-compliant copy; badge lookup API (optional `/api/v1/diff/records/...`).
- **Named file-touch set:** `toolkit/notthott/diff_store.py` (badge lookup by kind/id); 
  `toolkit/notthott/server.py` (HOTSPOT: `_detail_html`, `_quest_html`, `_npc_object_html`
  record-page bodies + `_SHELL_CSS` badge-new/changed styles; `_banner_html` drawer row if
  needed); `toolkit/openapi.yaml` (+ regenerated `openapi.json`) only if the record-lookup API
  is added; new `toolkit/tests/test_diff_badges.py`; `toolkit/tests/test_openapi_contract.py`
  (if API added).
- **Acceptance criteria:**
  1. For the pinned diff, `/items/{id}` (etc.) for a sampled `only_live` entity shows the "New in
     Forever" `.annot-line` badge in the §5 position; a `changed` entity shows "Changed" plus
     field names; an `unchanged` entity and one absent from the diff show no badge.
  2. Badge tooltip/`aria-label` names both pins + diff id; the drawer carries the Diff status
     provenance row; no raw values, no date/ship claim, no withheld/placeholder conflation.
  3. Pin gate: when diff live pin ≠ manifest build, no badge renders and the drawer states both
     pins; when `policy=live_only`, "New in Forever" is not rendered (Changed-since wording only
     for live↔live).
  4. Tests use a synthetic fixture (no client data in git); counts of badges match
     `diff_entity` counts for sampled kinds; full test suite green; detector clean at both widths.
- **Stop condition:** deployed record pages show the correct badge for sample entities of all five
  kinds (or correctly none), drawer provenance present, QA-signed on deployed SHA.

### Slice 3 — Data-release page + release identity
- **Goal:** written release id in manifest + build drawer + `/data-releases` (index/detail) + API,
  backed by a private release metadata JSON; cadence documented and enforced by tests.
- **Named file-touch set:** new `toolkit/notthott/releases.py` (release-index loader + validation);
  `toolkit/notthott/manifest.py` (additive `release` block); `toolkit/notthott/server.py` (HOTSPOT:
  `/data-releases` routes, page render, nav links, build drawer release line, manifest route);
  `toolkit/notthott/cli.py` (`--release-index`/release dir flag); `toolkit/openapi.yaml` (+
  regenerated `openapi.json`); new `toolkit/tests/test_data_releases.py`;
  `toolkit/tests/test_openapi_contract.py`; `toolkit/tests/test_notthott.py` (manifest tests).
- **Acceptance criteria:**
  1. `GET /api/v1/manifest` includes `release` `{id, created_at, policy, diff_available}` when
     release metadata is attached; when unattached it is explicitly absent/null with a note —
     never a fabricated id. Existing manifest contract keys unchanged.
  2. `/data-releases` lists the release id + build pin + diff availability; `/data-releases/{id}`
     renders the full release provenance from metadata; unknown/malformed id → 404; unattached →
     explicit 503/404 (not blank).
  3. Release id appears identically in manifest, build drawer, and `/data-releases` (one source);
     a test asserts equality; `vYYYY.M.P` grammar enforced (invalid id rejected by loader).
  4. Nav + drawer discoverability: Diff + Data releases links reachable in ≤2 clicks from `/`
     (0 `href="#"`); release id visible in drawer; 390px clean.
  5. OpenAPI/contract/CI drift green; full suite green; QA-signed on deployed SHA.
- **Stop condition:** deployed manifest + `/data-releases` agree on one release id; detail page
  renders pins from metadata; tests + QA green.

### Slice 4 — API breadth + versioning
- **Goal:** complete the diff/release API surface (record lookup, filters, pagination caps),
  publish the additive-only v1 policy, bump spec version, and document consumer pinning.
- **Named file-touch set:** `toolkit/openapi.yaml`; `toolkit/notthott/data/openapi.json`
  (regenerated); `toolkit/notthott/server.py` (HOTSPOT: remaining diff/release route handlers);
  `toolkit/notthott/diff_store.py`; `toolkit/notthott/releases.py`; new
  `toolkit/tests/test_diff_api.py`; `toolkit/tests/test_openapi_contract.py`; `docs/evidence/SELF-HOST.md`
  (API policy/versioning paragraph, docs only). (No `PLAN.md`/`FEATURES.md` edits — those are
  owner/phase-closure docs.)
- **Acceptance criteria:**
  1. Every §4 path exists with declared params/schemas, 400/404/503 contracts, and GET/HEAD-only
     CORS; spec `info.version` bumped; `/api/v1/openapi.json` served equals the generated file
     (CI drift green).
  2. Response parity with pages on sampled kinds/records (record lookup returns the same verdict
     and changed field names as the record-page badge); release API matches `/data-releases`.
  3. Pagination caps enforced and documented; unknown query params echoed/ignored consistently
     with existing `/api/v1/items` behavior; no bulk export path exists.
  4. Additive-only promise recorded in spec + `docs/evidence/SELF-HOST.md`; contract test asserts no existing
     path/field removed; full suite green; QA-signed on deployed SHA.
- **Stop condition:** OpenAPI serves the full new surface, page↔API parity holds on samples, CI
  drift guard green, QA-signed.

### Slice 5 — Later / conditional (not cut yet)
- Live-to-live diff production at each build re-pin (needed under Option A; also the changelog
  wedge) and/or the 3-way Era/SoD/new-in-Forever classification once a SoD snapshot is acquired
  (wago.tools CSV by build, keyless) — separate card, separate owner decision (D5).

---

## 9. Hotspot + sequencing notes

- **`toolkit/notthott/server.py`** — HOTSPOT. Rare Slice 4 (`t_d38f6437`) is running and touches
  `server.py`/`ask.py`; every implementation card in §8 must carry a coordination comment naming
  this brief and its file set, read the file fresh from disk before each patch, and **land after
  `t_d38f6437`**. Do not touch `ask.py`. Keep the diff/release additions to new functions/blocks
  plus minimal dispatch lines in `_handle_get`.
- **`toolkit/openapi.yaml` + `openapi.json`** — shared contract hotspot; one card at a time; always
  regenerate via `toolkit/scripts/generate_openapi_json.py`, never hand-edit the JSON.
- **Sequencing:** Slice 1 → Slice 2 (needs a diff re-pinned at the served build) → Slice 3 →
  Slice 4, each gated by its own QA round on the deployed SHA (`check-sha.sh` MATCH required before
  sign-off). No slice starts while another card holds `server.py`.

---

## 10. Open decisions (owner must rule)

1. **D1 — Diff publication policy (blocks Slice 1 content and Slice 2).** Option A (strict
   `PLAN.md` §17: publish only live-to-live; Forever-vs-Era + PTR internal-only; badges blocked
   until the Era diff is approved) vs Option B (`PLAN.md` §18 D reading: publish the pinned
   Forever-vs-Era diff with cross-product/branch labels and hotfix-boundary caveat). Recommendation:
   A until ruled, with the page built policy-agnostic. Record the ruling as a `PLAN.md` §17 line
   and mirror it in the release metadata `policy` value.
2. **D2 — Release id assignment + metadata location.** Confirm `vYYYY.M.P` grammar, who mints the
   id, and the private release-index path/flag; confirm the id appears in manifest + drawer + page.
3. **D3 — Diff re-run at 71619.** Approve running `diff_exports.py` for the served pin (live
   1.60.1.71619 vs Era 1.15.9.71313, and/or live 71542↔71619) before badges ship; confirm whether
   a stale-pin banner is acceptable for a first slice or the re-run is a hard prerequisite.
4. **D4 — Badge copy + display depth.** "New in Forever" vs another wording; whether record pages
   also show a "Changed" field list on the reading path or only in the drawer; whether browse-row
   badges are wanted later.
5. **D5 — SoD snapshot acquisition** for the 3-way classification (deferred; no SoD data held).
6. **D6 — Value display.** Confirm the diff page shows field names/verdicts only (diff DB has
   hashes, not values) and that fetching before/after values from the private exports is out of
   scope for this beat.
7. **D7 — Data-release definition/triggers.** Confirm the release event set (build-pin change,
   layer re-import, derived rules-version change) and that every release re-pins Polestar
   (`PLAN.md` §17).

## 11. Out of scope (explicit)

- No code, schema, OpenAPI, eval CSV, importer, page, or test changes in this brief; no cards cut.
- No edits to `PLAN.md`, `ORACLE.md`, `GOAL.md`, `FEATURES.md`, `docs/evidence/DIFF-V0.md`, `docs/evidence/CLASSIC-ERA-EXPORT.md`
  or any other root doc; the don't-edit list stands.
- No publication of PTR (`1.60.2.x`) data anywhere public; no live-vs-PTR dry-run on the site.
- No raw client/world data values, no bulk export/download, no Blizzard data or art in git; diff
  SQLite and exports stay private outside the repo; counts/IDs only in the brief and deliverables.
- No buffs-and-nerfs classification, no editorial changelog prose, no build watcher/cascette work,
  no SoD 3-way classification, no browse-row badges in v1, no LLM text anywhere.

## 12. Smallest first slice (one card proof)

**Slice 1b — `/api/v1/diff` + a minimal `/diff` summary page** from the existing pinned diff
SQLite, behind the policy gate: one new loader module, one route pair, one SSR page with the kind
summary table (counts from `diff_kind_summary`), both pins, the `Where this came from` drawer, and
the 503/not-configured + stale-pin states; synthetic-fixture tests + OpenAPI regen. It proves the
whole apparatus (loader, policy gate, pins, SSR/JS-off, API-page parity, honest states) with zero
new data and no badge dependency, and its result decides whether D1/D3 need to move before
Slice 2. One card, five files (`diff_store.py`, `server.py`, `cli.py`, `openapi.yaml` +
`openapi.json`, tests).

---

*End of brief. No code, schema, OpenAPI, eval CSV, or don't-edit doc was changed. Next step: owner
rules §10 (D1/D3 first), then the orchestrator cuts Slice 1 behind the `server.py` hotspot
coordination rule.*
