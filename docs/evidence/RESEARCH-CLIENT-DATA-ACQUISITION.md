# Research brief — pre-existing, automatable client-data acquisition for WoW: Forever

**Status:** research only. No code, no data, no dependency changes. Nothing committed.
**Date:** 2026-12-23 (UTC). **Build under study:** `1.60.1.71542` (`wowf`, enUS, BuildConfig `8974db196b2e67b4609f41ce1a88f552`, CDNConfig `923911cd4be5bfb5bda70fb7d1faef6d`).
**Requester ask:** rank pre-existing, automatable ways to get Forever client data without owning/running a live client; cover headless CDN tools, hosted extracted-data services, hotfix availability; deliver a ranked table + one recommended pipeline + "what each cannot do".

**Method note:** every number below was fetched or parsed on 2026-12-22/23 from the live endpoint or from a pinned checkout, not inferred. The two DBCache files were parsed with a v9 XFTH reader written for this note (44-byte header, then `magic/region/index/unique_id/table_hash/record_id/data_size/status/data` per wowdev.wiki ADB); both consume to EOF with zero bad entries.

---

## 0. Headline

1. **Install-free, automatable data acquisition is real and covers 71542.** `wago.tools` serves 23 `wowf` builds (1.60.1.70245 → 1.60.1.71619), DB2 tables as CSV by build (`/db2/<Table>/csv?build=`), and any CASC file by FDID + build (`/api/casc/<fdid>?download&version=`).
2. **But wago.tools DB2 is the pre-hotfix build file, not the live hotfixed table.** For `Spell` at 71542 its CSV has 33,189 rows vs our 33,188-row hotfix-applied export; 3 rows exist only pre-hotfix, 2 only post-hotfix, and 3 `Description_lang` values differ where our export carries hotfix substitutions (`$o2`/`$o3`) that the CDN text hardcodes. Differences are explainable by DBCache entries, not defects.
3. **Hotfixes are not local-only anymore.** Raidbots hosts a build-specific `DBCache.bin` for Forever at `storage.googleapis.com/raidbots-static/wow/71542/enUS/DBCache.bin` (23,572,638 B, sha256 `c6a1e743…`). It is build 71542 / v9, 381,605 entries, and shares 97,710 records with our local cache, 97,649 of them byte-identical; +1,064 records, 61 differing payloads, +26 pushes. It is a third-party snapshot, not an identical mirror.
4. **Headless CDN tooling is strong for fetching bytes, weak for tables.** cascette-py (CLI, Apache-2.0/MIT, `wowf` in its product list) can fetch a build and files by key; cascette-rs has no CLI and no DB2/DBCache; TACTSharp/TACTTool has a CLI and FDID/CKey/EKey/name modes but is retail-tested only; CascLib-based CLIs vary and several are local-only. None decodes DB2 or reads DBCache.
5. **Recommended pipeline:** CDN headless export (forever-db or cascette-py) → replay a **pinned** DBCache (local when present, Raidbots 71542 as fallback/upgrade) → wago.tools CSV/CASC for cross-checks only, with hotfix-aware diffing. Do not use wago.tools CSVs as the base for hotfix-sensitive fields.

---

## 1. Ranked verdict table

"Install-free automation" = no game install, no GUI, scriptable end-to-end for 71542 today.

| # | Option | Install-free automation | What it serves (verified) | Build coverage for wowf/1.60.x | Automation interface | Rate / limits | Licence (tool code) | Maintenance | What it cannot do |
|---|---|---|---|---|---|---|---|---|---|
| 1 | **wago.tools DB2 CSV** (`wago.tools/db2/<Table>/csv?build=`) | **5/5** | DB2 tables as CSV; `Spell` 71542 = 2,291,201 B / 33,189 rows | 23 wowf builds (70245–71619), incl. 71542 | HTTP GET, no auth | 6 parallel full-size 200s observed; no rate-limit headers seen; `cache-control: private, max-age=14400` | Tool: theirs (not reusable); **no data licence published** (a third-party SOURCES.md notes pages refuse automated reads) | Active (builds appear same-day) | **No hotfix values** (pre-hotfix build file); no binary/BLP; no name→FDID map; no bulk listing (`/api/files` >90 s for 71542) |
| 2 | **wago.tools CASC by FDID** (`/api/casc/<fdid>?download&version=`, `/api/info/<fdid>`) | **4/5** | Any CASC file incl. DB2/BLP by FDID+build; `Spell.db2` 1140089 at 71542 = 1,909,898 B, filename `spell.db2` | Same 23 builds via `version` | HTTP GET; `/api/info` gives per-FDID per-product latest + md5 | Single file per request; no bulk listing; `/api/info` "latest" is not guaranteed newest (1140089 reported wowf 1.60.1.70630, not 71542) | Tool: theirs; no data licence | Active | **No hotfix values** (CASC holds build files only); cannot enumerate files (`/api/files` impractical); needs an FDID or listfile |
| 3 | **Raidbots DBCache mirror** (`/wow/<build>/enUS/DBCache.bin`, `/wow/forever/…`) | **5/5** for hotfixes only | DBCache v9 (hotfix entries) for tracked builds | 71542 present (23,572,638 B, sha `c6a1e743…`); `forever` alias is **71619** (18,548,297 B, sha `e868ff18…`) — do not mix | HTTP GET, no auth | One file; CDN/object storage | Tool: n/a; **no data licence published**; "as-is", no warranty | Active (per-build + current alias) | **No base tables**; verification status per file unknown; unverified files are Raider.io opt-in with ~30-day retention; not per-realm; may include pushes newer than the build_id |
| 4 | **cascette-py** (`wowemulation-dev/cascette-py`) | **4/5** | CDN build manifest/config/encoding/archive fetch; file extract by encoding key; listfile/TACT keys; Wago API client | Products include `wowf`; `cascette cdn build wowf 1.60.1.71542` | Python CLI (`cascette …`), Python API | Downloads whole build metadata (~50 MB per its docs) for a full build; no documented per-FDID batching | Apache-2.0 **or** MIT | Active (pushed 2026-12-19), 1 maintainer, 9 stars | **No DB2/WDC decoder**; **no DBCache**; file-level only (no "export this table"); build fetch is bulk, not table-targeted |
| 5 | **cascette-rs** (`wowemulation-dev/cascette-rs`) | **2/5** | NGDP/TACT/CASC network + storage; build/CDN configs, root/encoding, fetch by CKey/EKey/FDID; agent HTTP :1120; Ribbit server | `wowf` supported explicitly (v0.3.0); live `dump_product_info -- wowf us` returns 71542 + 1,425 archives | **No CLI** — `cascette-agent` (HTTP) and `cascette-ribbit` only; 61 examples; library/git dep (no crates.io release) | Bulk archive-index downloads (hundreds of MB) for file trees | MIT **or** Apache-2.0 | Active but bursty; single maintainer ("nights-and-weekends") | **No DB2/WDC, no DBCache, no BLP**; local `ExtractPipeline` has a content-key vs encoding-key defect at HEAD; not a CLI for cron |
| 6 | **TACTSharp / TACTTool** (`wowdev/TACTSharp`) | **3/5** | CLI extraction by FDID (`-m id`), EKey/CKey, filename, list; online + local; CDN-structured folder as source | `-p/-r/-l` product/region/locale; **not tested on wowf** ("Only tested on WoW") | .NET CLI (`TACTTool`), MIT | Fetch-by-key; bulk via list file | MIT | Active (pushed 2026-12-16), 13 stars | **No DB2 decode, no DBCache**; wowf unverified; needs build/cdn configs (or CDN discovery) |
| 7 | **TACTLib** (`overtools/TACTLib`) | **1/5** | C# CASC library (local install base path); TVFS/static-container work | No wowf evidence; Overwatch-oriented | Library only, no CLI | n/a | MIT | Low activity | **No CLI, no CDN-only workflow, no DB2/DBCache**; not a standalone extractor |
| 8 | **CascLib + CLI wrappers** (CascLib MIT; `casc-modern` `casc` CLI with `online:product:region`; `jybp/casc` `-app/-cdn`; `casc-extractor` local-only; `casc-cli` CascLib bindings) | **3/5** (varies by wrapper) | File listing/extraction; some wrappers fetch from CDN by product/region | Product/wowf support is wrapper-specific and mostly unverified; `casc-extractor` explicitly local-only | CLIs (`casc extract …`, `casc-extractor extract …`) | Wrapper-dependent | CascLib MIT; wrappers vary (some none) | Mixed; several stale | **No DB2/DBCache**; many local-only; wowf coverage unverified; no hotfix |
| 9 | **CASCExplorer / CASCConsole** (`WoW-Tools/CASCExplorer`) | **2/5** | GUI browser + a console app (`CASCConsole`) with `-m pattern|listfile`, `-online`, FDID/listfile modes | Old codebase (pushed 2025-11-10); wowf not evidenced | Console CLI exists (`CASCConsole/Program.cs`) + GUI | Bulk pattern/listfile extraction | **No licence file (all rights reserved by default)** | Low | **No DB2/DBCache**; wowf unverified; licence blocks reuse; GUI-oriented |
| 10 | **wow.export** (`Kruithne/wow.export`) | **2/5** | GUI exporter with "complete online support … without a client"; DB2 viewer; M2/WMO | Retail + Classic claimed; **wowf not evidenced**; no documented CLI | GUI desktop app (Java/JS stack); MIT | N/A (interactive) | MIT | Active (pushed 2026-11-06), 619 stars | **No headless CLI documented**; **no DBCache/hotfix**; wowf unverified; not automatable as-is |
| 11 | **wow.tools** (browser DB2 viewer; `wow.tools.local` self-host) | **1/5** | Browser DB2 browsing/diffs; self-hosted WTL can build `hotfixes.db` from DBCaches | Public API endpoints **404** (`/dbc/api/data/Spell`, `/dbc/api/export/`); WTL needs DBCaches + a full local CDN copy | HTTP UI only; self-host via Docker (needs full CDN copy) | n/a | Site code OSS (PHP/C#); **no data licence** | Active site; WTL maintained | **No working public scripted API** (verified 404); no bulk fetch; self-host is heavy, not a fetcher |
| 12 | **Warcraft Tavern** (`warcrafttavern.com`) | **0/5** | Guides/content; links to wago.tools for data | n/a | n/a | n/a | n/a | n/a | **Not a data API**; no raw DB2/CASC/DBCache endpoint |
| 13 | **wowsims/gamedata** (text exports) + **wowsims/forever db2tool** | **4/5 as consumer / 3/5 as tool** | Pre-built, hotfix-applied text exports of spells/items/tables for Forever builds; `db2tool` does CDN mode + `--carry-hotfixes` + DBCache overlay | Builds/hotfix pushes tracked; uses `wowf` from CDN + Raidbots DBCache | GitHub repo (text files, PRs), scheduled 30-min workflow; Go CLI `db2tool` | Scheduled, not on-demand; repo text size | Tool MIT; **data licence unclear** (repo data) | Active (wowsims/forever pushed 2026-12-23) | **Not a raw fetch API** (curated tables only; "every class spell, every item and the other tables forever reads"); cannot regenerate arbitrary FDIDs; data is text/cards, not DB2; licence of exported data unclear |
| 14 | **theforeverera.com / warcraftmaps.com / foreverdb.net** | **1/5** | Build change summaries (counts, notable changes), not raw data | 71542 → 71619 tracked | Web pages | n/a | n/a | Active | **No raw tables/files**; summaries only; not an acquisition interface |

**Licence reading (tool code vs data):** tools above are MIT/Apache-2.0 (or no licence). None grants rights to Blizzard data. wago.tools, Raidbots, wow.tools and the data repos publish **no data licence**; the data remains Blizzard's, and our house rule is no Blizzard data in git / no bulk export. One factual caveat, recorded once: using these as acquisition/cross-check sources is consistent with our provenance-first rules only if every value keeps its build/locale/hotfix/source and the source is recorded; redistributing bulk extracted data is a separate owner decision.

---

## 2. Headless CDN tools — build support and scriptable APIs

- **Product/build resolution is plain HTTP and keyless:** `https://us.version.battle.net/v2/products/wowf/versions` returns 71542 / BuildConfig `8974db19…` / CDNConfig `923911cd…`; `/v2/products/wowf/cdns` gives `tpr/wow`; ProductConfig `0d21f2f2…`. The PTR/beta channel is product `wow_classic_beta` (1.60.2.71567), not a `wowf` variant. (Verified 2026-12-22; also in `docs/evidence/DEEP-SPIKE-CASCETTE-RS.md`.)
- **cascette-py** is the most scriptable headless CDN tool: `cascette cdn manifests|build|config|encoding|data|batch`, `archive extract-key`, `listfile`, `tact`, `builds export/import`. It lists `wowf` among products. It downloads build metadata (~50 MB) and files by key; it is **not** a DB2 exporter and has no DBCache reader.
- **cascette-rs** proves the endpoints and product name (`dump_product_info -- wowf us`, 71542, 1,425 archives) but ships no CLI; only `cascette-agent` (HTTP :1120) and `cascette-ribbit`. Its local extract path is broken at HEAD (content-key vs encoding-key lookup) and it has no DB2/WDC/DBCache/BLP. Use as reference/fallback, not a dependency.
- **TACTSharp/TACTTool** is a real CLI with `-m id|ekey|ckey|name|list`, `-b/-c` configs, `-p/-r/-l`, and a CDN folder cache. It can fetch by FDID/key, but is "only tested on WoW"; wowf is unverified. No DB2/DBCache.
- **CascLib** is a C library (MIT) with no CDN mode itself; wrappers add online mode (`casc-modern`'s `online:product:region`, `jybp/casc -cdn`). Several wrappers are local-only (`casc-extractor` says so explicitly). No DB2/DBCache.
- **CASCExplorer** has a console app (`CASCConsole`) with `-m pattern|listfile` and `-online`, but the repo has no licence and is stale; wowf unevidenced.
- **wow.export** claims online CDN streaming without a client and has a DB2 viewer, but is a GUI app with no documented CLI and no wowf evidence; no DBCache.
- **Docker:** no maintained image for cascette-rs/cascette-py/TACTSharp/CascLib wrappers was found. The only relevant image is `WoW.tools-docker` (self-hosted wow.tools), which requires a full local CDN copy — the opposite of a fetch tool.
- **What all of them share:** they move bytes from the CDN. Hotfixes live in `DBCache.bin`, not in CASC, so no CDN-only tool can produce hotfixed values. And none decodes WDC5/DB2 into tables with DBD column mapping except a dedicated exporter (our `forever-db`).

---

## 3. Hosted extracted-data services — what they actually serve

### 3.1 wago.tools (Marlamin) — the strongest hosted API
- Builds: `GET /api/builds` → 15 products; `wowf` has **23 builds**, latest 1.60.1.71619 (2026-12-22), oldest 1.60.1.70245; each entry carries build/product/cdn config hashes. `/api/builds/wowf/latest` works.
- Tables: `GET /db2/<Table>/csv?build=<full build>` → CSV, `text/csv`, cached 4 h. Observed `Spell` at 71542 = 2,291,201 B / 33,189 rows. 6 parallel requests all returned 200 with the full 2,291,201 B; no rate-limit headers; no evidence of throttling at that concurrency.
- Files: `GET /api/casc/<fdid>?download&version=<build>` → octet-stream with `content-disposition: attachment; filename=spell.db2`; observed 1,909,898 B for 1140089 at 71542. `/api/info/<fdid>` → per-product latest/md5 (for 1140089 it reported wowf 1.60.1.70630, i.e. "latest" is not the newest build for every FDID — pin the build explicitly).
- File listing: `GET /api/files?version=&format=json` for 71542 **did not return within 90 s** — not usable for build-wide enumeration.
- Hotfix index: `GET /db2/hotfixes/csv?build=1.60.1.71542` → 3,311,613 B, columns `ID,Tablename,Object_ID,Flags,PushID` (3.3 MB). This is a **record index** (which records a push touched), not hotfix values. `/db2/hotfixes/diff?from=&to=` returns the HTML diff page (200, 43,935 B).
- Builds diff: `/builds-diff?from=1.60.1.71542&to=1.60.1.71619` → 200, 41,892 B; `/db2/hotfixes/diff` likewise renders.
- **Pre-hotfix evidence:** `Spell` 71542 CSV vs our hotfix-applied export — 33,189 vs 33,188 rows; 3 only-in-wago, 2 only-in-local; 3 `Description_lang` diffs: rows 15822/24360 (`heals 1200 health and 1200 mana` vs `heals $o2 Health and $o3 Mana`) and 16538 (`Increases all damage you deal` vs `Increases all Physical damage you deal`). These match DBCache substitutions, i.e. wago.tools has the build file, not the hotfix overlay.
- Licence: tool code theirs; **no data licence published**; one third-party SOURCES.md notes the pages refuse automated reads. Treat every response as Blizzard data with a recorded source, not as licensed content.

### 3.2 data.wago.tools
- No separate `data.wago.tools` host or API was found; the API host is `wago.tools` (`/api/*`, `/db2/*`). Nothing to add.

### 3.3 wow.tools (Marlamin)
- Site is open source (PHP `wow.tools`, C# `wow.tools.api`, `DBCDumpHost`, `Hotfix uploader`, `CASCToolHost`, `BuildBackup`), and its own page says DB2 browsing/search/lookups are powered by DBCDumpHost.
- **The public API paths do not respond:** `POST/GET https://wow.tools/dbc/api/data/Spell?build=1.60.1.71542&useHotfixes=true` and `https://wow.tools/dbc/api/export/?name=Spell&build=1.60.1.71542` both returned **404** (nginx) on 2026-12-23. The historical `useHotfixes=true` flag from an old commit is therefore not usable against the live host.
- Self-host (`wow.tools.local`) can build `hotfixes.db` from DBCaches placed in `caches/` or from the install, and can download DBCaches via Raidbots buttons — but it requires DBCaches and (for the full site) a large local CDN copy. It is a self-hosted browser/diff tool, not a headless fetcher.

### 3.4 Warcraft Tavern
- A guides/content site (e.g. SoD data-mining posts, Forever guides). It links readers to wago.tools for data. No acquisition API; not a source for tables/files/DBCache.

### 3.5 Per-build DB2 dumps / change feeds
- **wowsims/gamedata**: scheduled every 30 min; checks the CDN build and the latest hotfix cache; exports spells/items/tables as text cards; opens a PR per update; sources build from `wowf` via `wowsims/forever`'s `db2tool`, and hotfixes from **raidbots' DBCache mirror**, carried with `--carry-hotfixes`. Repo MIT; tool MIT; data licence unclear. Excellent as a change feed / cross-check, not as a raw per-FDID fetch.
- **wowsims/forever `tools/db2tool`**: Go; CDN mode (reads build configs from CDN, `cdncache/`), local-CASC mode, DBCache scan, `--carry-hotfixes`, TACT keys, WDC5 decoder. MIT. This is the most complete open reference pipeline for "CDN + hotfix overlay" and a possible implementation reference (ours already embeds the equivalent via `forever-db`).
- **theforeverera.com / warcraftmaps.com / foreverdb.net**: build change summaries and notable values (e.g. 71542 vs 71427: 8 talents, 13 spells, 350 items, 27 professions; 4 quests). Derived from client files/hotfix caches; no raw endpoint.

### 3.6 Hotfix collections
- **Raidbots DBCache mirror** — the only public, build-addressed DBCache source found. Verified vs unverified; verified files kept, unverified (Raider.io opt-in) ~30 days. URL pattern: `https://storage.googleapis.com/raidbots-static/wow/<build>/enUS/DBCache.bin`, plus `/wow/forever/enUS/DBCache.bin` (current build, observed 71619).
- **wago.tools `/db2/hotfixes/csv`** — index only (Tablename/Object_ID/Flags/PushID), no values; useful to predict which records a diff will touch.
- **wow.tools.local `hotfixes.db`** — built from DBCaches; needs the caches; not hosted by default.
- **Community DBCache for 71542** — the Raidbots file above is the concrete example; no other public 71542 DBCache was found.

---

## 4. The hotfix question

**Is the local `DBCache.bin` path irreplaceable? No — but it is not automatically interchangeable.**

Evidence:
- Raidbots hosts a **build-71542** cache: 23,572,638 B, sha256 `c6a1e743bd7f56c4257090295c48f82225c1dd0262171817f2db9549c7e600a3`, v9, header build 71542, 381,605 entries, 98,774 distinct records, max push 17,069,085 (same max as ours).
- Our local cache: 11,194,886 B, sha256 `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`, 172,569 entries, 97,871 distinct records, same max push.
- Shared records: **97,710**; **97,649 byte-identical** payloads; **61 differing** (mostly one-byte field differences, plus some where ours is status 3/empty and theirs is status 1/data).
- Only in Raidbots: **1,064** records; only local: **161**. Pushes: **26 only in Raidbots**, 2 only local. Both caches include pushes up to 17,069,085.
- Interpretation (inference, tagged): the Raidbots file is a richer/possibly newer snapshot for the same build (its mtime 2026-12-22 20:38 UTC vs our local file 2026-12-21 16:23), likely aggregating multiple clients' pushes. The 61 diffs and 26 extra pushes are plausibly later pushes, not corruption — but that is not proven, and verification status (verified vs unverified) is not stated per file.
- Therefore: a hosted DBCache can supply hotfix-level data without a live client, but it must be **pinned by sha256 + build + entry count**, diffed against the local cache, and treated as a separate provenance line. It is not a drop-in replacement for an authoritative client capture, and it is not per-realm.
- What remains genuinely local-only: a DBCache produced by *our* client on *our* realm/build at a known time, and the ability to re-run a hotfix replay against a fresh CDN base deterministically.

**Practical rule:** keep the local DBCache as the authority when present; use the Raidbots 71542 cache as a pinned fallback/upgrade; never mix the `forever` alias (71619) into 71542 data.

---

## 5. Recommended single pipeline

**Goal:** reproducible 1.60.1.71542 enUS data with correct hotfixes, no live client required, with provenance on every value.

1. **Pin the build keylessly.** GET `https://us.version.battle.net/v2/products/wowf/versions`; assert `VersionsName=1.60.1.71542`, `BuildConfig=8974db196b2e67b4609f41ce1a88f552`, `CDNConfig=923911cd4be5bfb5bda70fb7d1faef6d`. Record the response hash. (PTR/beta is `wow_classic_beta` 1.60.2.71567 — separate namespace.)
2. **Export the build base headless.** `forever-db export --cdn` for `wowf`/`us`/71542 (build-only, `dbcache_status=missing`), or `cascette-py cdn build wowf 1.60.1.71542` when a lower-level file fetch is needed. Keep the 1,161-table base and its manifest; this is the pre-hotfix layer.
3. **Add hotfixes from a pinned DBCache.** Prefer the local client's `DBCache.bin` (sha `5408a3ff…`, 172,569 entries) when a live client exists; otherwise use Raidbots `/wow/71542/enUS/DBCache.bin` (sha `c6a1e743…`, 381,605 entries). Replay with the same v9 reader/ordering (last entry per record by push/file order; status 1+data replaces, other statuses remove). Record sha, size, entry count, and the diff vs the local cache (expected ~97,649 identical / 61 differing / 1,064+161 records) as a provenance note. Do not silently swap bases.
4. **Cross-check with wago.tools, hotfix-aware.** Pull `/db2/<Table>/csv?build=1.60.1.71542` for spot tables and `/api/casc/<fdid>?download&version=1.60.1.71542` for binary files. Treat wago.tools as the **pre-hotfix build file**: diffs are expected on records listed in `/db2/hotfixes/csv?build=1.60.1.71542`, and should be explained by the DBCache entry, not reported as mismatches. Use it to cover tables our extractor cannot parse and to validate the CDN base; never as the base for hotfix-sensitive fields.
5. **Publish with provenance.** Every row/page carries build `1.60.1.71542`, locale enUS, hotfix source (local sha or Raidbots sha + entry count), and base-vs-hotfix layer. Keep the 71542 and 71619 namespaces separate; no bulk data in git.

**Why this and not the alternatives:** it uses the keyless, same-day wago.tools build index and CDN for the base; it does not depend on a GUI or a 48 GB Wine install for routine data; and it acknowledges that hotfixes need a DBCache, which is now available hosted (Raidbots) but should be pinned/diffed rather than trusted blindly.

**Smallest first slice:** re-run one table end-to-end — `Spell` at 71542: CDN/base → local DBCache replay → compare to the existing export (expect 0 rows differing after replay, since the export already applied it) → then Raidbots DBCache replay and diff, quantifying the 61-record/26-push delta. That single card proves the pipeline and the provenance rule before any table-scale work.

---

## 6. Open decisions (owner)

1. **Hotfix base:** keep the local client DBCache as sole authority, or adopt the Raidbots 71542 cache as a fallback/upgrade with the 61-record/26-push delta documented. (Owner risk decision; do not re-litigate the removed legal-gate structure.)
2. **CDN exporter dependency:** keep `forever-db` (AGPL) or add `cascette-py` (Apache-2.0/MIT) as a fetch-only helper; cascette-rs remains reference-only (no CLI, local extract defect).
3. **wago.tools role:** cross-check + coverage fallback only (recommended), given no data licence and pre-hotfix content.
4. **Politeness/rate policy:** 6 parallel DB2 requests were fine; no global limit observed, but `/api/files` is unusable. Set an explicit concurrency/cache policy before bulk table pulls.
5. **Third-party data:** whether any wowsims/gamedata or mirror text exports may be consumed as a change feed, given the unclear data licence.

## 7. Out of scope

- Implementing the pipeline, committing code/data, or downloading bulk Blizzard data into the repo (house rule: no bulk export/asset pack/no Blizzard data in git).
- BLP/M2/WMO decoding and asset pipelines (acquisition only here).
- Legal advice; owner decisions above are recorded, not re-argued.
- PTR/beta 1.60.2.71567 and other products (separate namespaces).

---

## Sources & reproducibility (accessed 2026-12-22/23)

- Battle.net: `https://us.version.battle.net/v2/products/wowf/versions`, `…/wowf/cdns`, `…/v2/summary` (1,328 products); ProductConfig/CDNConfig/BuildConfig URLs observed in `docs/evidence/DEEP-SPIKE-CASCETTE-RS.md`.
- wago.tools: `https://wago.tools/apis`; `/api/builds`, `/api/builds/wowf/latest`; `/db2/Spell/csv?build=1.60.1.71542`; `/api/casc/1140089?download&version=1.60.1.71542`; `/api/info/1140089`; `/api/files?version=1.60.1.71542&format=json` (timeout); `/db2/hotfixes/csv?build=1.60.1.71542`; `/db2/hotfixes/diff?from=…&to=…`; `/builds-diff?from=…&to=…`.
- Raidbots: `https://raidbots.com/developers` (DBCache URL pattern, verified/unverified, 30-day note); `https://storage.googleapis.com/raidbots-static/wow/71542/enUS/DBCache.bin` (23,572,638 B, sha256 `c6a1e743…`); `…/wow/forever/enUS/DBCache.bin` (18,548,297 B, build 71619, sha256 `e868ff18…`).
- Tools: `wowemulation-dev/cascette-py`, `wowemulation-dev/cascette-rs` (v0.3.0 `5ee6193`), `wowdev/TACTSharp`, `overtools/TACTLib`, `ladislav-zezula/CascLib`, `WoW-Tools/CASCExplorer` (`CASCConsole/Program.cs`), `Kruithne/wow.export`, `wowsims/forever` (`tools/db2tool`), `wowsims/gamedata`, `Marlamin/wow.tools.local`, `Marlamin/DBC2CSV`, `wowdev/DBCD`, `zyaga/wow-forever-japanese` (ADR-021).
- Format: wowdev.wiki/ADB (DBCache v9 layout), DBCD `HotfixReader` semantics as described by the ADR and pkg.go.dev `wowsims/forever/tools/db2tool/wdc`.
- Local pins: `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (1,165 tables; 172,532 `_hotfixes` rows; `dbcache_sha256 5408a3ff…`); `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Cache/ADB/enUS/DBCache.bin`.
- Scratch artifacts (not in repo): `parse_dbcache.py`, `cmp_records.py`, `dbcache_71542.bin`, `spell.csv`, `local_spell_full.csv`, `builds.json`, `info.json`.