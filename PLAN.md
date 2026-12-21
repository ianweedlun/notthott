# Notthott — Project Plan

**Status:** draft v0.1  
**Last updated:** 2026-12-21  
**Owner:** IanWeedlun / Notthott  
**Scope:** WoW: Forever only. No Retail/Classic mixing.

## 1. Goal

Build an open-source, Wowhead-like Forever database/reference product that is honest about provenance and coverage. It uses Blizzard game data and official sources as oracles, with community data as annotations/leads. It cannot perfectly replace Wowhead and must not claim perfect completeness.

The public product is a free, noncommercial display layer and API. The open core is a toolkit for research, theorycrafting, and contributing. Blizzard-derived data and client art are display-only by default until legal review/permission; code and community annotations can be openly licensed.

**Launch wedge:** a narrow, useful vertical slice on the current Forever build — item/spell search and detail with build/locale/hotfix status, field-level provenance, and a structured correction flow. No freeform guides, comments, bulk downloads, or asset packs at launch.

## 2. Current anchor

- Product/branch: WoW Forever (`wowf`)
- Current build: `1.60.1.71542` (CDN spike, enUS)
- PTR: `1.60.2` — separate; do not mix with live `1.60.1`
- Level cap: 60; Hardcore/Legacy metadata
- Locale: `enUS` at launch
- Spike tool: `forever-db` v0.2.0
- Spike data: private research output, not a redistribution package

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
- Open code and community annotations; Blizzard data/art display-only. No client textures/models/asset pack without rights review.
- Independent fan project; no implied Blizzard/Wowhead endorsement. Check name/domain/trademark risk.

**Display rules:** every page shows build/locale/hotfix status; field-level source/status; explicit `not available`/`stale`/`conflicting`; no fake completeness; no Wowhead-replacement claim.

## 7. Legal/rights position

Blizzard's Legal FAQ grants a personal, non-exclusive, non-transferable, non-assignable license to use and display downloaded material/screenshots for home, noncommercial, personal use only, with notices retained. It is revocable and bans alteration, disassembly, decompilation, reverse engineering, and hacks/cheats. Wowhead states it is in Blizzard's official fansite program.

That supports a noncommercial, fansite-style public display layer. It does not grant open licensing, bulk redistribution, derivative works, fan games, or monetization. Those need a separate policy or written permission. The Website Terms of Use and EULA add separate limits; do not conflate them.

Open legal items: client-data indexing/API distribution; art/icon policy; name/domain/trademark; whether any future data export needs written permission. Keep a legal/rights matrix per asset type and record terms version/date/permission.

## 8. Plan phases

0. **Durable plan/legal matrix** — this commit; record scope, build, legal matrix, launch wedge.
1. **Local install/DBCache hotfix spike — done 2026-12-21** (see §4 and the manifest).
2. **Schema/toolkit spike — done 2026-12-21** (see §4b, `toolkit/`, spike report).
3. **Legal gate** — asset-by-asset matrix, art/icon policy, API distribution, name/domain; written permission if needed.
4. **Vertical slice** — one build, item/spell, search/detail/provenance/corrections, audit log, self-host docs; no guides/comments/bulk data.
5. **Validate/launch** — 50–100 known entities against official sources; measure provenance coverage, uptime, correction turnaround, self-host; announce known gaps; parity scorecard later, not a launch excuse.

## 9. Open decisions

- Launch wedge: items/spells only, or add NPC/quest reference later.
- API auth/rate limits and public API terms.
- Annotation license (e.g. CC BY) and code license (MIT/Apache-2.0) — confirm.
- Donation policy and self-host data boundary.
- Art/icon policy: official screenshots/approved assets vs client art.
- Name/domain/trademark clearance for Notthott.

## 10. New-session goal

Copy into a new session:

> Make Notthott reproducible and shippable without pretending completeness. Start with the local install/DBCache hotfix spike for Forever 1.60.1.71542, then the schema/toolkit spike, then the legal gate, then one vertical slice. Do not publish bulk Blizzard data or an asset pack. Definition of done: a manifest with build/locale/hotfix/tool/definitions, tested hotfix upserts/deletes/reverts, a schema/toolkit spike, a legal/rights matrix, and a validated vertical-slice plan.

**Guardrails:** no fake completeness; no bulk client data/asset packs; display-only by default; spike before public site; community annotations never override oracles; stop and ask when scope/legal/version is unclear.
