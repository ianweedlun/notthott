# Notthott — Pre-Public-Launch Rights/Risk Re-Check Checklist

**Status:** Draft for owner review — 2026-12-22
**Owner:** IanWeedlun / Notthott
**Scope:** WoW: Forever `1.60.1.71542` (enUS) only. No Retail/Classic mixing.
**Public launch candidate:** read-only, noncommercial item/spell search and detail display layer; optional read-only API; no ads, premium features, paywalled core, data sales, asset packs, or bulk exports.
**Private/internal scope:** Phase 4 vertical slice and Phase 5 validation are CONDITIONAL GO for private/local build and internal comparison against official public sources, per `LEGAL-GATE.md` and `PLAN.md` §10/§13. No public site, API, data dump, art pack, or bulk export.

## Verdict

- **Public launch: NO-GO.** G1–G8 are not cleared; no written Blizzard permission or fansite agreement; no separate explicit owner go-ahead recorded.
- **Private/local build and Phase 5 validation: CONDITIONAL GO**, provided data stays private and no public exposure occurs.
- **Owner go-ahead: separate and not given.** Completing this checklist does not change the NO-GO or grant the go-ahead.
- This document is a review checklist, not legal advice, not a waiver, not a license, and not a legal clearance. It does not conclude that any use is permitted.

**Source basis.** This checklist relies on the record in the repo as of 2026-12-21/22: `LEGAL-GATE.md`, `RIGHTS-LAUNCH-MEMO.md`, `PLAN.md` §9–§14, `ART-AND-TAKEDOWN-POLICY.md`, `OWNER-RISK-ACCEPTANCE-ART.md`, and the working matrix `/home/ian/wow-kb/notthott-legal-rights-matrix.md`. Terms were accessed 2026-12-21. They can change without notice; re-check before launch and on the triggers in §16. Nothing here is counsel-reviewed unless the owner records otherwise.

## 1. How to use this checklist

**Status keys**

- `OPEN` — requirement not satisfied for public launch; action or evidence needed.
- `BLOCKED` — cannot close without an external permission, third-party action, or a decision not yet made.
- `CONDITIONAL` — permitted now only within a stated private/local scope; public launch needs the condition met.
- `CLOSED` — requirement satisfied and evidenced for the stated scope; still re-check on triggers.

**What “clear” means**

- For external rights: a written permission/fansite agreement or other documented basis that covers the specific use, or a documented decision to use a different data strategy (API-only or original/user-generated only) that does not need the client-data right.
- For internal choices: an owner/engineering decision recorded with date and scope, plus any required license/notice updates.
- “Clear” is not the same as “no one will complain.” It means the checklist item has a supportable basis or an accepted, documented risk with the owner/counsel record required by §15.

**Every item has an owner or an explicit TBD.** Owner means IanWeedlun/Notthott unless a named engineering/legal role is assigned. A `TBD` is an explicit gap, not an implicit approval. Items that need the owner are consolidated in §17.

**Coverage map**

| Area | Sections / items |
|---|---|
| Data (client DB2/hotfix) | §4 D1–D4; §3 C1/C4/C5 |
| Art, icons, screenshots | §5 A1–A5; §3 C5 |
| API | §6 P1–P4; §3 C3/C4 |
| Monetization / donations / grants / sponsorship | §7 M1–M3; §3 C3 |
| Redistribution / copies / self-host / mirrors | §8 R1–R4; §11 L1–L3; §14 Op3/Op4 |
| Attribution / notices / trademarks | §9 N1–N3; §2 notices |
| Takedown / revocation / incident response | §10 T1–T3; §16 Re1 |
| One copy / home / personal / noncommercial / no alteration | §3 C1–C5 |
| Code/schema/annotation licenses | §11 L1–L3; §8 R2 |
| Name / domain / trademark | §12 K1–K2; §9 N3 |
| Official text / news / patch notes | §13 O1–O2 |
| Operational / compliance | §14 Op1–Op4 |
| Owner go-ahead (separate) | §15 X1–X2; §17 |

**What this checklist does not do**

- It does not grant rights, clear a use, approve a launch, or waive any claim.
- It does not replace counsel review. The record has no counsel sign-off unless the owner adds one.
- It does not make “display-only” a legal basis. The record is explicit that display-only does not solve the client-data question; text-only pages reduce art/icon exposure but names, levels, and item text are still client data.

## 2. Source basis / terms register

| Document | Version/date | Governs | Key limits relevant here | Accessed |
|---|---|---|---|---|
| Blizzard End User License Agreement (EULA) | Last revised 2024-03-21 | Battle.net platform and games | License, not sale; Blizzard owns virtual content, all data and communications generated through it, and software; personal/non-commercial entertainment only; revocable, non-sublicensable, non-exclusive, non-transferable; no unauthorized mining/interception | 2026-12-21 |
| Blizzard Legal FAQ | Undated | Internet fansites / use of Downloaded Content | One copy; home, noncommercial, personal use only; retain notices; no sublicense/assign/transfer; no alter/decompile/reverse engineer; revocable; no hacks/cheats; no emulated servers; patches/demos noncommercial mirroring only; no merch/adaptations; no unsolicited submissions | 2026-12-21 |
| Blizzard Anti-Cheating Agreement | Last updated 2016-02-03 | Unauthorized third-party programs | Defines programs that intercept, mine, or collect information; supports EULA enforcement | 2026-12-21 |
| Blizzard Developer API Terms of Use | Last updated 2019-10-01 | Developer APIs and Data | Registered Application; limited, revocable, non-exclusive, non-assignable, non-sublicensable, non-transferable; distribute Data to end users for personal use; no premium/charges/monetization/marketing; no selling/licensing; no physical product; dynamic data; 30-day maximum TTL; 36,000 calls/hour; 100/sec; 50 clients; attribution; privacy policy; breach notice; no Blizzard trademark in title/URL; no implied endorsement; revocable | 2026-12-21 |
| Blizzard Copyright Notices | Undated | Required notices/trademarks | Retain copyright/trademark notices; WoW © 2004 Blizzard Entertainment, Inc.; other trademarks belong to their owners | 2026-12-21 |
| Wowhead FAQ | Undated | Wowhead’s self-description | “We certainly are! Wowhead is part of the official fansite program.” No terms, date, or application process published; self-attestation only | 2026-12-21 |
| Historical Blizzard Fan Site Program | Pre-Wrath; revamped 2011 | Historical context only | Discontinued/revamped; current terms/application process not located; not a current license | 2026-12-21 |
| Blizzard Website Terms of Use | Not collected | Website use | Separate from the EULA; must be reviewed before launch; do not conflate | Not collected |
| Notthott policy/risk acceptance/plan/memo/matrix | Dated 2026-12-21 (some placeholders) | Product-rights decisions | Operational policy and risk acceptance; not legal advice; no written permission | 2026-12-21 |

## 3. Cross-cutting limits: one copy / home / noncommercial / personal / no alteration

These limits make public client-data display unresolved. They apply to client data and client art. Text-only does not solve the data question: names, levels, and item text are still client data. A public site serving many users a normalized/searchable index is not clearly one home copy or unaltered. “Display-only” is not a defense; the record says it does not solve the client-data question.

| ID | Status | Limit | Verified terms | Application / why it strains a public product | Unknowns | What would clear/change it | Fallback | Owner / decision or TBD |
|---|---|---|---|---|---|---|---|---|
| C1 | `OPEN`/`BLOCKED` for public launch | One copy | FAQ: one copy of downloaded material for home, noncommercial, personal use; no sublicense/assign/transfer. EULA: license limited, revocable, non-sublicensable, non-exclusive. | A public site serving many users a normalized/searchable index is not clearly one copy on this record. Derived/indexed records are not the same single copy. The spike creates multiple copies (CDN export, local hotfix export, validation DBs, backups, caches, dev/CI copies). Whether those are “copies” of Downloaded Content and whether they are permitted is unresolved. | Whether written permission/fansite terms address multiple/public copies; what counts as a copy; whether local/private working copies are covered; whether hotfix/derived copies count; whether backups/mirrors are distribution. | Written permission/terms covering multiple/public copies and derived data; or a data strategy that avoids client data (API-only/original-only); or no public data. | Private/local only; no public data; delete/rotate unnecessary copies; keep a copy inventory. | Owner decision (data strategy) + counsel review; TBD on copy inventory/scope. |
| C2 | `OPEN` for public launch | Home | FAQ: home, noncommercial, personal use only. | Public hosting/serving many users is not “home.” A self-hosted home server still serves the public, so it is not clearly home use. The operator is not a single user at home using the material for personal entertainment. | Whether any fansite/permission covers public display; hosting location/territory; whether self-host is considered home; whether “home” is interpreted geographically/domestically. | Written permission/fansite terms; API-only/original-only; or no public data. | Private/local only; no public data; delay public launch. | Owner decision + counsel; TBD. |
| C3 | `OPEN` for public launch | Noncommercial | EULA: personal/non-commercial entertainment only. API ToU: no premium/charges/monetization/marketing. Plan’s public product is free, noncommercial, no ads/premium/paywall/data sales; donations/grants later with review. | A free display layer is designed to be noncommercial. Whether donations, grants, sponsorship, affiliate links, or paid support are commercial/monetization is not defined in the cited terms. API data explicitly cannot be monetized. A donation model with a data connection may change the analysis. | Owner’s intended monetization; whether donations/grants/sponsorship are allowed; whether any revenue is tied to data; whether ads/affiliates are planned; counsel view. | Owner/counsel policy decision; written permission if commercial/monetized; API-only with strict no-monetization compliance; or no public launch. | Strictly no monetization at launch; no ads/premium/paywall/data sales; no donations/grants/sponsorship tied to data; no donation interstitials for API-dependent features. | Owner decision (monetization/donations policy) + counsel; TBD. |
| C4 | `OPEN` for public launch | Personal | FAQ: personal use. EULA: personal/non-commercial entertainment. API: distribute Data to end users for personal use. | Each end user’s personal use is one thing; the operator’s public display/distribution is another. The cited terms do not clearly grant the operator a public-website right. API data may be distributed to end users for personal use by a registered Application, but that is a separate, narrower license and not a backdoor to client DB2. | Whether the operator’s use can be characterized as personal; whether end-user personal use is covered; whether API-only distribution is enough; whether the public site is a “service” rather than personal use. | Written permission/fansite terms; API-only with a registered compliant Application; original/user-generated only; or no public data. | Private/local only; no public data; no public API. | Owner decision (data strategy) + counsel; TBD. |
| C5 | `OPEN` for public launch | No alteration | FAQ bans alteration, disassembly, decompilation, reverse engineering, modification. EULA gives Blizzard ownership of data. Matrix: derived index/records are alterations/derivative works; high risk; no without written permission. Screenshots/icons: cropping/recoloring may be alteration. | Normalizing DB2 rows, deduplicating, merging hotfixes, building a searchable index, renaming/field-mapping, adding annotations, cropping/recoloring icons, annotating screenshots are all potentially alterations/derivative works. The record treats them as high risk; whether a particular transformation crosses the line is a legal question. The checklist treats them as high risk until clarified. | Which transformations are “necessary format” vs alteration; whether API data has the same restriction; whether hotfix merges/derived indexes are alterations; whether screenshots/crops are alteration; counsel view. | Written permission/terms covering derivative/derived works and transformations; or a data strategy that avoids client data; API-only only if the ToU/written clarification permits the specific use; or no public data. | Private spike only; no public derived data; text-only pages (but text is still client data); no asset pack/downloads. | Owner decision + counsel; TBD. |

## 4. Client data (DB2/hotfix) — G1/G2

The central blocker. The private spike proves extraction and reproducibility, not a license to publish. Text-only pages reduce art/icon exposure but do not solve the client-data question.

### D1. Public display of client-derived data (central blocker)

- **Current status:** `BLOCKED`/`OPEN` for public launch. Private spike only; no public display right established; no written permission.
- **Known facts:** EULA (2024-03-21): license, not sale; Blizzard owns virtual content, all data and communications generated through the platform, and software; limited, revocable, non-sublicensable, non-exclusive, non-transferable; personal/non-commercial entertainment only; no unauthorized mining/interception. FAQ (undated): one copy; home/noncommercial/personal use; retain notices; no sublicense/assign/transfer; no alteration/reverse engineering; revocable. Anti-Cheating Agreement (2016-02-03) defines unauthorized third-party programs that intercept, mine, or collect information. Matrix row 1: private research only; public display is a high-risk derivative, not ordinary display-only; no bulk export; no monetization; attribution; revocable. Wowhead’s official fansite status is self-attestation only; its terms are not public; the historical Fan Site Program was revamped in 2011 and current terms/application were not located. Developer API is a separate, narrower license for registered apps; not a backdoor to client DB2.
- **Unknowns:** Whether any written permission/fansite agreement exists or can be obtained; whether Wowhead’s status creates any enforceable precedent (it does not, on this record); whether the API can supply enough item/spell data to replace client data; whether a derived index is “alteration”; whether automated extraction is “mining”; jurisdiction/territory; whether Website Terms add limits; counsel view.
- **What would clear/change it:** G1 written permission/fansite agreement covering public display, derived/indexed data, API distribution, art/screenshots, duration, revocation, territory, attribution/trademarks; or G2 data strategy (a) written permission, (b) registered API-only, or (c) original/user-generated only, with no silent mixing; or no public client-data site/API. If API-only, the API must be a registered compliant Application and the client DB2 must not be the data source. If original-only, no client data at all.
- **Fallback:** Keep private/local/Phase 5 validation only; no public site/API/data; text-only pages are still not a substitute for data rights; delay public launch.
- **Owner / decision or TBD:** Owner (data strategy, critical path) + counsel if external rights are pursued; TBD on whether to pursue G1 or choose G2(b)/(c).

### D2. Data strategy (a/b/c)

- **Current status:** `OPEN`/`TBD`. No strategy selected. Critical path per `PLAN.md` §9/§10.
- **Known facts:** Options: (a) written permission for client data; (b) registered API-only; (c) original/user-generated only. No silent mixing. G2 clears when one is chosen and documented. API ToU is separate/narrower; not a backdoor. Original-only means no client data. API-only means registered Application, full ToU, rate limits, no monetization, dynamic data, 30-day TTL, delete on termination. Written permission would need to cover public display/derived data/API/art/duration/revocation/territory/attribution.
- **Unknowns:** Owner preference; feasibility/coverage of API-only for the item/spell wedge; cost/rate limits; whether API data is sufficient; whether original-only can meet the product promise; whether hybrid API+client data is allowed (record says no silent mixing; likely not without written clarification); counsel view.
- **What would clear/change it:** Owner documents one strategy with scope, data sources, build/hotfix, API usage, and exclusions; counsel review if external rights; update `PLAN.md`/`LEGAL-GATE.md`/matrix; re-run verdict.
- **Fallback:** Private/local only; no public launch; if strategy changes, re-check all data/art/API items.
- **Owner / decision or TBD:** Owner decision required; TBD until recorded.

### D3. Build/locale/hotfix/production data and automated collection/mining

- **Current status:** `CONDITIONAL` for private spike; `OPEN` for public launch. Build pinned `1.60.1.71542` enUS; PTR `1.60.2` separate; CDN spike 0 hotfixes (`dbcache_status=missing`); local hotfix spike applied DBCache; production self-host/SLA and real upgrade from a new build/locale pending. Automated CDN extraction was used for the private spike; no public collection.
- **Known facts:** CDN spike: 23.23 s, 141 MB, 1,161 tables, 1,980,985 base rows, 4,656 skipped, 0 hotfixes. Local build-only: 8.28 s, 147,804,160 bytes, 1,161 tables, 1,991,540 data rows, 4,656 skipped (4 missing keys), 71 client keys added. Hotfix export: 8.87 s, 156,938,240 bytes, 2,007,670 data rows (+16,130), 46,826 upserts / 13,315 deletes / 37,493 reverts / 0 errors; 172,532 hotfix entries (74,898 ignored); skipped 595 (4,061 recovered, 87.2%); manifest at `/home/ian/wow-kb/notthott-local-spike-manifest.md`. Spike DBs stay private. Anti-Cheating Agreement/EULA mining language; no public collection.
- **Unknowns:** Which build/hotfix set is authoritative for launch; whether hotfix merges create additional derived copies/alterations; whether production data will be client DB2 or API/original; whether automated collection can be characterized as mining/interception; whether private spike copies are covered; counsel/legal review.
- **What would clear/change it:** Documented build/locale/hotfix manifest and production data plan; engineering sign-off; legal review/counsel or written permission for collection/use; or choose API/original-only; no public launch until data strategy and production data are settled.
- **Fallback:** Pin to one build/hotfix manifest; disclose build/locale/hotfix; no mixed builds; private spike only; delay launch.
- **Owner / decision or TBD:** Engineering (build/hotfix/production data) + Owner (data strategy) + counsel if needed; TBD.

### D4. Provenance, availability, completeness, validation, copy inventory, security, deletion

- **Current status:** `CONDITIONAL`/`OPEN` for public launch. Provenance/availability implemented; validation run 04 clean 100/210; run 01/02/03 historical; field/source matrix; open design issue item 25 partial for an empty optional description; production self-host/SLA and data still TBD; copy inventory not documented; backups/encryption/retention per `SELF-HOST.md` plan; API termination deletion not implemented for a public API.
- **Known facts:** Run 04: 100 entities/210 checks, 210 match/0 mismatch/210/210 provenance, 4 sources, exit 0, no `--accept`. Run 03: 97/97 clean. Run 01: 64/97, one WotLK/Forever spell 87 expectation mismatch; run 02 accepted it; historical/superseded. Field/source matrix documents 8 item-quality and 15 spell-subtext exclusions; item 44 quality corrected `Common`→`Poor` after the page check (export not edited). Toolkit implements canonical records, availability, explicit `missing`, per-field provenance, gap IDs, manifest, CLI/SDK/REST/OpenAPI, correction intake/audit, review queue; no bulk/export command; manifest without summary is explicit. `SELF-HOST.md`: single node, no SLA implied; backups encrypted/access-restricted; audit append-only; redacted access logs; rollback; incident roles; no production-scale load test; data TBD.
- **Unknowns:** Coverage gaps and whether public display of partial data is acceptable; core vs optional fields (item 25 issue); production data source/build/hotfix; copy inventory across installs/DBs/backups/CI/caches/logs; deletion/retention on API termination; privacy/security; breach process; counsel view.
- **What would clear/change it:** Finalize field availability semantics; complete production data/build/hotfix plan; run upgrade/self-host/SLA validation; document copy inventory and access controls; implement API deletion/revocation; privacy/security review; update scorecard/manifest.
- **Fallback:** Explicit `not available`/`stale`/`conflicting`; no invented data; label coverage; keep spike DBs private; no public launch until production/data/copy controls are settled.
- **Owner / decision or TBD:** Engineering (provenance/production/copy controls) + Owner (data strategy/launch readiness) + counsel for privacy/legal; TBD.

## 5. Art, icons, screenshots — G3

Art is optional under the owner risk acceptance; text-only is the default/least risky. Client art is separate from data and is not owned by Notthott. No asset pack/downloads. The policy is owner-approved operational but its signature/date/scope fields are blank.

### A1. Inclusion scope and asset register

- **Current status:** `CONDITIONAL` for private design; `OPEN` for public art. Policy defines scope: selected icons/screenshots only; illustrative, minimal, specific informational purpose; no textures/models/broader asset packs; prefer unmodified; no crop/recolor/composite/annotate that alters; each asset listed with source, build/locale, and page(s); new assets require owner approval. Asset list/placeholders not completed. Screenshots may be user in-game or official press assets; separate terms.
- **Known facts:** Art owned by Blizzard/client; screenshots personal use only under FAQ; official assets have separate terms; no asset packs; no alteration; revocable. Matrix rows 2/3: no open license; public use needs permission or official approval; text-only launch preferred; display-only at most under a fansite/permission; not open; no asset pack/download/redistribution; no alteration; no monetization; attribution; revocable.
- **Unknowns:** Which assets are selected; whether user screenshots have author consent/credits; whether official press assets have a usable license; whether any textures/models are present; whether any art exists in repo/build/CI; counsel view.
- **What would clear/change it:** Owner-approved asset register with source/build/locale/pages and rights basis; permission/official approval for any public use; or text-only launch with no art. If art is required, use officially approved assets or written permission; no client asset pack.
- **Fallback:** Text-only pages; remove/pause art; no public art until signed acceptance/permission; delay launch if art cannot be supported.
- **Owner / decision or TBD:** Owner (art scope/asset register) + counsel if needed; TBD.

### A2. Storage, serving, access controls, no downloads

- **Current status:** `POLICY ONLY`; implementation `TBD`. Policy requires art outside repo/build/source/distributable packages; served separately from licensed code; no download buttons, ZIP/asset bundles, bulk exports, or third-party redistribution; images served for page display only; include attribution/not-endorsement. `OWNER-RISK` has `[host/storage]` and `[controlled path/endpoint]` placeholders. No evidence of actual host/path or scans of repo/build/CI.
- **Known facts:** Keeping art out of repo/build/source does not change public display risk. The project license does not cover Blizzard art and must not be represented as covering it. No client art in code/build output/package artifacts/third-party redistribution. Public display is a separate copyright right from distribution; a website image is a public display and may involve reproduction/distribution if downloadable (17 U.S.C. § 106(5), per `OWNER-RISK-ACCEPTANCE-ART.md` §3). Practical risk is license-scope/takedown exposure, not automatically litigation.
- **Unknowns:** Actual host/storage/URL path; whether images are directly downloadable/browser-cacheable; CDN/provider terms; access controls; whether any art leaked into repo/build/CI/backups; whether direct URLs can be guessed; whether hotlinking/third-party redistribution is possible; counsel view.
- **What would clear/change it:** Fill host/storage/endpoint; implement controlled serving; deny direct download/export; scan repo/build/CI/artifacts/backups for art; document access controls/retention; written permission/official approval if public use; or text-only.
- **Fallback:** Text-only; remove/pause art; delay launch if art is found outside approved storage; takedown.
- **Owner / decision or TBD:** Engineering (storage/serving/scan) + Owner (art scope/risk acceptance) + counsel if needed; TBD.

### A3. Alteration, cropping, annotation, redaction

- **Current status:** `POLICY ONLY`; implementation `TBD`. Prefer unmodified; do not crop/recolor/composite/annotate in a way that alters. Cropping/annotation may be alteration; redaction of player names/PII may also alter. No plan documented.
- **Known facts:** FAQ bans alteration/modification; matrix says cropping/processing icons may be alteration; screenshot cropping/annotation is treated as derivative and reviewed; official assets have separate terms.
- **Unknowns:** Whether any planned crops/annotations/redactions; whether icon layout requires modification; whether screenshots contain PII; whether redaction is acceptable; counsel view.
- **What would clear/change it:** Owner approval + no alteration; use unaltered assets; if alteration is necessary, written permission/official approval and counsel review; redaction review/PII process.
- **Fallback:** Unaltered assets or text-only; remove/annotate-free assets; no public art if alteration is required without permission.
- **Owner / decision or TBD:** Owner (art scope) + counsel if alteration/PII; TBD.

### A4. Owner risk acceptance: signature, date, scope, counsel

- **Current status:** Decision recorded in substance (checkboxes `[x]` for risk accepted and client art optional outside repo/build/source; no asset pack/downloads), but owner/date/URL/host/path/attribution/counsel fields are blank or placeholders. No counsel sign-off. This is a risk acceptance, not legal clearance or a launch go-ahead.
- **Known facts:** `OWNER-RISK-ACCEPTANCE-ART.md` §1–§5; policy owner risk position: public display treated as permitted by community practice; no written Blizzard permission/fansite agreement; owner accepts risk for scope; public display is public display/access; keeping assets out of repo does not change that; practical risk is license-scope/takedown exposure, not automatically litigation; no counsel sign-off recorded.
- **Unknowns:** Whether the owner wants counsel; exact scope/assets/pages/host; whether donations/monetization change the risk; whether the acceptance should be broader/narrower; whether next review date is set; whether the policy placeholders are filled.
- **What would clear/change it:** Owner signs/dates the risk acceptance with exact scope, host/path, asset list, attribution, contact/SLA, next review; counsel review if used; update policy/matrix; or choose text-only/no art.
- **Fallback:** Text-only until signed/complete; no public art; delay launch.
- **Owner / decision or TBD:** Owner (signature/date/scope) + counsel if used; TBD/action required.

### A5. Art takedown and text-only fallback

- **Current status:** `POLICY ONLY`; placeholders `[email/form/contact]` and `[24/48]` hours; no recorded request; text-only fallback described but not implemented/tested.
- **Known facts:** Acknowledge promptly, target 2 business days; removal/pause within [24/48] hours where feasible; remove/pause unless the owner documents a confirmed rights basis; preserve record; update pages to text-only fallback; do not restore without owner review/written confirmation; re-check rights before adding assets/scope/going public.
- **Unknowns:** Contact/monitoring; who owns; actual SLA; whether removal can cover CDN/cache/search/derivatives; whether text-only fallback is ready; whether art is in backups/mirrors; counsel view.
- **What would clear/change it:** Fill contact/SLA; assign owner; implement/test takedown runbook; text-only fallback; scan for copies/mirrors; document; or no art/text-only.
- **Fallback:** Immediate pause/remove; text-only; private/local; delay launch.
- **Owner / decision or TBD:** Owner (takedown/ops) + Engineering (fallback) + TBD on contact/SLA.

## 6. Developer API — G4

Public API is blocked. The API ToU is separate/narrower; not a backdoor to client DB2. If there is no API, many data-rights issues remain for pages.

### P1. Public API blocked / registered Application

- **Current status:** `BLOCKED` for public API. Private/internal API stub; `api` layer not wired; no registered Application recorded. Public API requires a registered Application, full ToU, compliance.
- **Known facts:** API ToU (2019-10-01): limited, revocable, non-exclusive, non-assignable, non-sublicensable, non-transferable license for registered Applications to use APIs and distribute Data to end users for personal use. No premium/charges, monetization/marketing, selling/licensing data, physical-product integration, or data mining outside API. 36,000 calls/hour; 100/sec; 50 clients; 30-day maximum TTL; data dynamically available; delete all copies on termination. Attribution; no Blizzard trademark in title/URL; no implied endorsement; privacy policy; breach notice; revocable/suspendable. Matrix: usable only for a registered, compliant Application; no public API without compliance.
- **Unknowns:** Whether to launch an API at all; whether an app is registered; whether the current ToU still matches the 2019 version; whether API data can be cached/derived; whether rate limits suffice; whether the API covers the item/spell wedge; counsel view.
- **What would clear/change it:** Decide no API (simplest) or register an app and implement full compliance; re-read the current ToU; document data strategy API-only or written permission; implement rate limits, attribution, privacy, breach notice, deletion; or no public API.
- **Fallback:** No public API; static pages only if data rights are otherwise cleared; private/internal only; delay launch.
- **Owner / decision or TBD:** Owner/Engineering (API decision) + counsel if needed; TBD.

### P2. API compliance suite

- **Current status:** `POLICY ONLY`; not implemented for public API. Includes rate limits, no premium/charges/monetization/marketing, no selling/licensing, no physical product, no data mining outside API, attribution, no Blizzard trademark in title/URL, no implied endorsement, privacy policy, breach notice, deletion/revocation, dynamic data/30-day TTL.
- **Known facts:** API ToU limits; matrix row 4; `PLAN.md` §9/§10 G4. Donation interstitials/paywalls/ads tied to API data are prohibited; donations need review. No Blizzard trademark in title/URL.
- **Unknowns:** Whether any planned feature (donations, sponsor links, paid tier) would violate; whether app title/URL are clear; privacy/breach process ready; whether caching/derived DB is allowed; whether deletion/revocation is implemented; counsel view.
- **What would clear/change it:** Implement compliance checklist; legal/ToU review; owner approval; update docs/tests; or no public API.
- **Fallback:** No public API; disable monetization/donations tied to API data; private/internal only.
- **Owner / decision or TBD:** Engineering (compliance) + Owner (policy) + counsel; TBD.

### P3. API data vs client DB2 / hybrid / no backdoor

- **Current status:** `DOCUMENTED` as a separate path; `OPEN` if hybrid/derived DB is planned. API is a separate, narrower license for registered apps; not a backdoor to client DB2; does not obviously cover a derived, bulk-friendly database of private-server DB2 data. No silent mixing.
- **Known facts:** Matrix row 4; `PLAN.md` §7/§9; `LEGAL-GATE.md`. API ToU permits distributing Data to end users for personal use via the Application; no broad derived database; “derived data” cannot be sold/licensed; integration into a physical product is prohibited; treat a derived DB as not permitted without written clarification. API data may be used for official context/oracle data where it fits, not as a backdoor to the client spike.
- **Unknowns:** Whether the API can supply item/spell data for pages; whether a derived API database is allowed; whether hybrid API+client data is allowed; whether the API’s 30-day TTL/dynamic-data requirement is compatible with a searchable index; whether cached copies are permitted; counsel/written clarification.
- **What would clear/change it:** Written clarification/permission covering the specific API use/derived data; or pure API-only with no derived bulk DB; or pure original-only; documented data provenance; or no public API/data.
- **Fallback:** No hybrid; no public API; no client DB2; private/local only; delay launch.
- **Owner / decision or TBD:** Owner (data strategy/API) + counsel; TBD.

### P4. API termination/deletion/revocation

- **Current status:** `POLICY ONLY`; not implemented for a public API. API ToU requires deleting all copies on termination; matrix says suspend/terminate; delete all copies on request. G7 requires fast removal.
- **Known facts:** API ToU revocable/suspendable; delete all copies on termination; 30-day maximum TTL; dynamic data; no data mining outside API. Notthott G7: fast removal; no irreversible bulk mirrors; self-host code/schema only, data under separate permission; no bulk export.
- **Unknowns:** Whether a deletion/revocation runbook exists; how to delete caches/backups/CDN/derived indexes/mirrors; who monitors; whether third-party caches retain copies; privacy/retention; counsel view.
- **What would clear/change it:** Implement deletion/revocation runbook; inventory copies; test deletion; document; or no public API.
- **Fallback:** No public API; text-only/private/local; delay launch; immediate takedown if API is live.
- **Owner / decision or TBD:** Engineering + Owner/ops + TBD.

## 7. Monetization / donations / grants / sponsorship

The plan’s public product is free, noncommercial, no ads/premium/paywalled core/data sales; optional donations/grants later; no donation interstitials for API-dependent features. This is a product policy, not a legal conclusion.

### M1. Launch monetization policy

- **Current status:** `POLICY`; not owner-approved as a launch policy in a signed record. `PLAN.md` §1/§6/§9; `RIGHTS-LAUNCH-MEMO.md` §4; API ToU no monetization.
- **Known facts:** Public product free/noncommercial; no ads, premium features, paywalled core, data sales; donations/grants later only with review; no donation interstitials for API-dependent features. EULA personal/non-commercial; API ToU no premium/charges/monetization/marketing. Donations/grants/sponsorship not addressed in the cited terms.
- **Unknowns:** Whether the owner intends any donations/grants/sponsorship at launch; whether any revenue is tied to data; whether ads/affiliates are planned; whether “noncommercial” includes fundraising; counsel view.
- **What would clear/change it:** Owner adopts a written launch monetization policy (including “none” or permitted categories) with scope/limits; counsel review; update `PLAN.md`/memo; or keep strict no monetization.
- **Fallback:** Strictly no monetization at launch; no ads/premium/paywall/data sales; no donations/grants/sponsorship tied to data; no donation interstitials for API-dependent features.
- **Owner / decision or TBD:** Owner decision; TBD.

### M2. Donations / grants / sponsorship

- **Current status:** `LATER` / `REVIEW NEEDED`; not approved. `PLAN.md` says optional donations/grants later; no donation interstitials for API-dependent features. API ToU bans monetization/marketing; EULA noncommercial.
- **Known facts:** Donations/grants later only with review; no data sales; no ads/premium/paywall. Whether voluntary donations count as commercial/monetization is undefined; whether grants/sponsorship are commercial; whether donation links on data pages create a nexus; whether API data can be associated with donations (likely not without review).
- **Unknowns:** Owner intent; tax/legal treatment; donor terms; whether donations are voluntary/unlinked; whether sponsorship is permitted; whether API ToU “monetization/marketing” covers sponsorship/donation appeals; counsel view.
- **What would clear/change it:** Owner/counsel decision and written policy; if permitted, define unlinked/voluntary limits, no data-dependent incentives, no API monetization, no ads; if not, no donations/grants/sponsorship; update docs/tests.
- **Fallback:** No donations/grants/sponsorship at launch; no donation interstitials; no data-linked rewards; private/local only.
- **Owner / decision or TBD:** Owner decision + counsel; TBD.

### M3. Ads / affiliates / merch / data sales

- **Current status:** `PROHIBITED BY PLAN` at launch; no record of approval otherwise. No ads, premium, paywall, data sales; no merch/adaptations per FAQ; no selling/licensing data per API ToU.
- **Known facts:** `PLAN.md` §1/§6/§9; API ToU no selling/licensing data, no physical product; FAQ no merch/adaptations; matrix no monetization for data/art/API.
- **Unknowns:** Whether any affiliate links or merch are contemplated; whether affiliate links count as ads/monetization; whether merch is out of scope; counsel view.
- **What would clear/change it:** Prohibit at launch; if the owner wants any, written permission/counsel and policy; likely incompatible with noncommercial/API terms; no public launch with data.
- **Fallback:** No ads/affiliates/merch/data sales; strict free/noncommercial display.
- **Owner / decision or TBD:** Owner decision (proceed with prohibition); TBD if any exception.

## 8. Redistribution, copies, self-host, mirrors

No bulk export, data dump, asset pack, mirror, or third-party redistribution. Code/schema/annotations may be open under chosen licenses; Blizzard data/art are not. Self-host code/schema only; data under separate permission. No silent mixing.

### R1. No bulk export/dump/asset pack/mirror; CI/artifacts/scraping

- **Current status:** `DESIGN/DEFENSE IN PLACE`; `OPEN` for public launch. API export/bulk/assets return 404; no bulk/export command; spike DBs private; manifests/schema/annotations may be published; no evidence of a full copy inventory or CI/artifact scan; scraping/third-party redistribution not fully addressed.
- **Known facts:** `PLAN.md` §5/§6/§9/§12; toolkit: no bulk/export command; manifest without summary explicit; `/api/v1/export`, `/bulk`, `/assets/*` 404; spike DBs private; manifests/schema/counts open; data dumps/DB exports not; hashes may be data-derived—keep private or use for internal integrity. Matrix row 8: exported metadata/manifests/provenance ours; publish non-data metadata only; keep spike DBs private; no DB exports/data dumps; hashes data-derived—keep private. Anti-Cheating/EULA mining language; no public collection.
- **Unknowns:** All copies of Downloaded Content (installs, spike DBs, validation DBs, backups, CI artifacts, caches, logs, dev machines, third-party mirrors); whether any export/DB exists in CI/release artifacts; whether site scraping is prohibited by ToS; how to mitigate; whether self-hosted copies count as redistribution; counsel view.
- **What would clear/change it:** Complete copy inventory and access-control/deletion plan; scan repo/build/CI/artifacts/backups for data/art; deny export/bulk/asset routes; document no-public-export policy; review ToS/robots/rate limits; or no public data.
- **Fallback:** Delete/rotate unnecessary copies; keep spike DBs private; no public export; delay launch; takedown if leak.
- **Owner / decision or TBD:** Engineering (inventory/scan/controls) + Owner (data strategy/launch) + counsel if needed; TBD.

### R2. Code/schema/annotation redistribution and licenses

- **Current status:** `CONDITIONAL`/`OPEN`. Repo `LICENSE` is AGPL-3.0 (effective); MIT/Apache-2.0 proposed not adopted; schema/OpenAPI ours; annotations CC BY 4.0 proposed; contributor agreement required; annotations never override oracles. No public code/annotation release under a clear license until decisions/agreements.
- **Known facts:** `LEGAL-GATE.md`/`PLAN.md` §9; matrix rows 6–8. AGPL copyleft/network source obligation is a real operational commitment; Apache-2.0 adds patent grant/NOTICE; MIT simpler. Schema can be open but must not smuggle Blizzard data or imply a data license. Annotations: CC BY 4.0 allows attribution/redistribution/derivatives; irrevocable once granted; does not allow relicensing Blizzard data; commercial use permitted, so product policy must match. Contributor agreement required before contributions. Code/schema/OpenAPI ours; no runtime dependencies per matrix (verify). Third-party notices needed.
- **Unknowns:** Final code license (AGPL vs MIT/Apache-2.0); schema license; annotation contributor agreement text; whether schema/artifacts contain any Blizzard data; dependency licenses/NOTICE; whether public code release is planned at launch; counsel view.
- **What would clear/change it:** Owner license decisions; update `LICENSE`/`pyproject.toml`/NOTICE; contributor agreement template; review schema/data-free guarantee; dependency scan; or keep private/no public release.
- **Fallback:** Keep AGPL-3.0; no public code/annotation release until decisions/agreements; no unclear contributions; private/local only.
- **Owner / decision or TBD:** Owner (license decisions) + Engineering (schema/deps) + counsel if needed; TBD.

### R3. Self-host boundary

- **Current status:** `POLICY/DOCS`; `OPEN` for public data. `SELF-HOST.md` documents self-host; matrix/PLAN say self-host code/schema only, data under separate license/permission; no bulk export. Whether self-host users can obtain client data is unresolved.
- **Known facts:** `SELF-HOST.md` §§1–11; `PLAN.md` §5/§9; matrix row 7/G7. Code/schema/OpenAPI can be open; data only under separate permission; no bulk export; no public data. Self-host is not a way to distribute client data without rights.
- **Unknowns:** Whether self-host is offered with client data; what code/schema artifacts are published; whether users can run with their own licensed data; whether the public site/API provides data; hosting/backup/security for self-host; counsel view.
- **What would clear/change it:** Written permission/fansite terms covering self-host data; or API-only/original-only; publish code/schema only with a clear data-free boundary; document support/usage limits; or no self-host with client data.
- **Fallback:** Code/schema only; no client data in self-host artifacts; private/local only; delay launch.
- **Owner / decision or TBD:** Owner (data/self-host policy) + Engineering (packaging) + counsel; TBD.

### R4. Scraping/third-party redistribution/CI artifacts

- **Current status:** `OPEN`/`PARTIAL`. No bulk export by design; third-party scraping, mirrors, and CI/artifact leakage not fully addressed.
- **Known facts:** `PLAN.md` no bulk export; matrix no redistribution; ToS/robots not collected; rate limits/429 implemented; access logs redacted; no uptime/production data. Third-party redistribution of Blizzard data/art is prohibited by the record; scraping may be unauthorized access/mining.
- **Unknowns:** Whether site terms/robots prohibit scraping; how to detect/mitigate; whether mirrors exist; whether CI artifacts contain data/art; whether to add technical/legal measures; counsel view.
- **What would clear/change it:** Review Website Terms/robots; document scraping policy; rate limits/access controls; scan artifacts; monitor mirrors; takedown; or no public data.
- **Fallback:** No public data; text-only (still client data); delay launch; remove mirrors; takedown.
- **Owner / decision or TBD:** Owner/Engineering + counsel if needed; TBD.

## 9. Attribution, notices, trademarks

Required notices, non-endorsement, build/locale/hotfix provenance, asset credits, API attribution, copyright/trademark notices. The exact approved text is not recorded.

### N1. Required notices/copyright/trademark

- **Current status:** `POLICY/DESIGN`; exact text `TBD`. Copyright Notices: retain copyright/trademark notices; WoW © 2004 Blizzard Entertainment, Inc.; other trademarks belong to owners. API requires attribution and no implied endorsement. Policy requires attribution + not-endorsed notice where appropriate. `PLAN.md` display rules: build/locale/hotfix banner; field-level source/status; not available/stale/conflicting; no fake completeness; no Wowhead-replacement claim; independent fan project; no implied endorsement.
- **Known facts:** Copyright Notices; API ToU; matrix rows 1–8; `LEGAL-GATE.md`. No Blizzard trademark in title/URL (API). Non-endorsement disclaimer required. “Notthott” name/domain clearance still required.
- **Unknowns:** Exact approved notice/disclaimer text; placement/footers/pages; whether a data provenance page satisfies attribution; whether screenshots/art need specific credits; whether name/domain are clear; counsel/legal review.
- **What would clear/change it:** Approve notice/disclaimer copy and placement; trademark/domain clearance; legal review; update templates/NOTICE; or use a generic non-endorsement + source/provenance + © notices.
- **Fallback:** Generic non-endorsement and source/provenance pages; © Blizzard notices; remove marketing claims; delay launch if clearance fails.
- **Owner / decision or TBD:** Owner (copy/clearance) + counsel/legal if used; TBD.

### N2. Per-asset credits and data provenance

- **Current status:** `POLICY/DESIGN`; implementation `TBD`. Asset policy requires each asset listed with source, build/locale, page(s); screenshots author/source/date/build; data field-level provenance (source type, citation/URL, build/namespace, retrieval time, status, confidence); API attribution; community author/source/date.
- **Known facts:** `ART-AND-TAKEDOWN-POLICY.md` §1; matrix rows 2/3/4/6/8; `PLAN.md` §5/§6. Provenance is implemented in the toolkit; validation 210/210 provenance. Asset register not complete. Screenshot author/source may be unknown for user screenshots.
- **Unknowns:** Credits for user screenshots; whether the data provenance UI is sufficient; whether hotfix/build attribution is required; whether per-asset credits fit layout; whether annotations need author metadata; counsel view.
- **What would clear/change it:** Complete asset register/provenance UI; credit workflow; review; or generic credits/source links; remove an asset if credit is unavailable.
- **Fallback:** Generic credits/source links; text-only; remove uncredited assets; delay launch.
- **Owner / decision or TBD:** Engineering (provenance/UI) + Owner (asset credits) + TBD.

### N3. Non-endorsement/name/URL disclaimers

- **Current status:** `POLICY`; exact wording/placement `TBD`. Independent fan project; no implied Blizzard/Wowhead endorsement; avoid Blizzard marks in title/URL; API no Blizzard trademark in title/URL; name/domain clearance required.
- **Known facts:** `LEGAL-GATE.md`/`PLAN.md` §6/§9/§10; API ToU; matrix. “Notthott” is in use by the owner’s other projects; formal clearance/domain check required; avoid Blizzard marks; include a non-endorsement disclaimer.
- **Unknowns:** Name/domain clearance; exact disclaimer wording/placement; whether “Forever”/“WoW” marks appear; URL/hosting; social handles; counsel view.
- **What would clear/change it:** Clearance search/domain check; approve wording/placement; legal review; choose another name/domain if needed; update templates.
- **Fallback:** Different name/domain; generic disclaimer; no Blizzard marks; delay launch.
- **Owner / decision or TBD:** Owner (name/domain/clearance) + counsel; TBD.

## 10. Takedown, revocation, incident response

The policy is operational but placeholders/ownership are incomplete. Owner risk acceptance says pause/remove immediately on a request, takedown, or material change. G7 requires fast removal, no irreversible bulk mirrors, self-host code/schema only, and delay launch if not ready.

### T1. Contact/channel/SLA/owner; removal/pause/record/replication

- **Current status:** `OPEN`/`PARTIAL`. Policy has `[email/form/contact]` and `[24/48]` hours; owner risk acceptance says pause/remove immediately; `SELF-HOST.md` has incident roles/severity; no recorded contact/SLA/runbook/test.
- **Known facts:** `ART-AND-TAKEDOWN-POLICY.md` §3: request channel placeholder; acknowledge promptly, target 2 business days; removal/pause within [24/48] hours where feasible; remove/pause unless the owner documents a confirmed rights basis; preserve record; update pages to text-only; do not restore without owner review/written confirmation; re-check rights. `OWNER-RISK-ACCEPTANCE-ART.md` §4: pause/remove immediately on request/takedown/material change. G7: fast removal; no irreversible bulk mirrors; delay launch. Matrix: revocable; takedown/rollback plan required.
- **Unknowns:** Actual contact/form; monitoring/on-call; owner; SLA; escalation; whether removal covers site/API/DB/art/CDN/cache/search/derivatives/backups/mirrors/self-host; text-only fallback readiness; verification; counsel/privacy view.
- **What would clear/change it:** Fill contact/SLA; assign owner; implement/test runbook; inventory copies; document; or no public launch/delay.
- **Fallback:** Immediate pause/remove; text-only; private/local; delay launch; takedown.
- **Owner / decision or TBD:** Owner (takedown/incident) + Engineering (implementation) + TBD on contact/SLA.

### T2. No restore without owner review/written confirmation; terms-change triggers

- **Current status:** `POLICY`; implementation `TBD`. Do not restore art without owner review and, where applicable, written confirmation. Material change in terms triggers re-check. Re-check before adding assets/scope/going public.
- **Known facts:** `ART-AND-TAKEDOWN-POLICY.md` §3–§4; `OWNER-RISK-ACCEPTANCE-ART.md` §4; `RIGHTS-LAUNCH-MEMO.md` §5 review triggers; `LEGAL-GATE.md` re-check. Terms can change without notice.
- **Unknowns:** Who reviews; what counts as written confirmation; how terms changes are monitored; how restore decisions are recorded; whether the owner is available; counsel view.
- **What would clear/change it:** Assign owner; define review/restore criteria; monitor terms; document; or stay removed/text-only.
- **Fallback:** Stay removed/text-only; private/local; delay launch; takedown.
- **Owner / decision or TBD:** Owner (restore/terms review) + TBD on process.

### T3. Incident/complaint/legal process/privacy breach

- **Current status:** `PARTIAL`. `SELF-HOST.md` has incident roles/severity/rollback; no legal complaint/cease-and-desist/privacy breach plan; no uptime/incident data; production security TBD.
- **Known facts:** `SELF-HOST.md` §9 incident roles/severity/rollback; no SLA; production self-host/SLA pending; API ToU breach notice; privacy policy required; legal complaint/takedown possible; practical risk is license-scope/takedown exposure, not automatically litigation.
- **Unknowns:** How to respond to a legal complaint/cease-and-desist; who counsel is; preservation of records; law enforcement; privacy breach process; insurance; communications; uptime/incident data; counsel view.
- **What would clear/change it:** Incident/legal response plan; counsel contact; preservation/retention; privacy breach runbook; owner approval; test; or no public launch/delay.
- **Fallback:** Pause public service; preserve records; consult counsel; text-only/private/local; delay launch.
- **Owner / decision or TBD:** Owner (legal/incident) + counsel if used + Engineering; TBD.

## 11. Code/schema/annotation licenses and third-party notices — G5

The code license decision is a shipping gate for public code/annotation release; a private build can proceed under the current AGPL. Schema can be open but must not smuggle Blizzard data. Annotations are the one part that can be openly licensed with a contributor agreement.

### L1. Code license decision + third-party notices/dependencies

- **Current status:** `OPEN`/`TBD`. Repo `LICENSE` is AGPL-3.0 (effective); MIT/Apache-2.0 is a proposal, not adopted. AGPL network source obligation is a real operational commitment. No runtime dependencies per matrix (verify). Dependency licenses/NOTICE not inventoried in this record.
- **Known facts:** `LEGAL-GATE.md`/`PLAN.md` §9; matrix row 7. AGPL is strong copyleft; network use may require offering source to users interacting with the software. Apache-2.0 adds a patent grant/NOTICE; MIT is simpler. Decide before shipping; update `LICENSE`/`pyproject.toml`/NOTICE. Code/schema/OpenAPI ours; no Blizzard data.
- **Unknowns:** Final choice; implications for hosted service/contributors; dependency licenses; NOTICE requirements; whether public code release is planned at launch; counsel view.
- **What would clear/change it:** Owner decision; update `LICENSE`/`pyproject.toml`/NOTICE; dependency scan; counsel if needed; or keep AGPL/private/no public release.
- **Fallback:** Keep AGPL-3.0; no public code release until decision; remove/replace incompatible deps; private/local only.
- **Owner / decision or TBD:** Owner (license decision) + Engineering (deps/NOTICE) + counsel if needed; TBD.

### L2. Schema/OpenAPI/data-free

- **Current status:** `CONDITIONAL`. Schema/toolkit spike complete; OpenAPI stub; schema can be open; must not smuggle Blizzard data or imply a data license. Exported metadata/manifests/provenance ours; publish non-data metadata only; no DB exports/data dumps.
- **Known facts:** `PLAN.md` §5/§12; matrix rows 7/8. Toolkit implements schema/read model/manifest/OpenAPI; no bulk/export; manifest without summary explicit. Validation 210/210 provenance.
- **Unknowns:** Schema license choice; whether schema/OpenAPI/artifacts contain any Blizzard data; whether generated fixtures are synthetic; whether public schema release is planned; counsel view.
- **What would clear/change it:** Owner schema license decision; data-free review; synthetic fixtures only; publish metadata/manifests; or keep schema internal.
- **Fallback:** No public schema/release; keep internal/private; no data export.
- **Owner / decision or TBD:** Owner (schema license) + Engineering (data-free review); TBD.

### L3. Annotation contributor agreement/CC BY 4.0

- **Current status:** `OPEN`/`TBD`. CC BY 4.0 proposed; contributor agreement required; not settled. Annotations never override oracles; no Blizzard data in annotations. CC BY is irrevocable once granted; allows commercial use; product policy must match.
- **Known facts:** `PLAN.md` §9/§12; matrix row 6; `LEGAL-GATE.md` G5. Community annotations are the one openly licensable part; contributor agreement required; no Blizzard data; no override.
- **Unknowns:** Agreement text; whether contributors exist; whether annotations include Blizzard data; commercial-use implications; whether CC BY 4.0 is final; counsel view.
- **What would clear/change it:** Owner approval; contributor agreement template; data-free review; accept contributions only after; update docs; or no community annotations/public contributions.
- **Fallback:** No annotations/contributions; keep private; no public annotation release.
- **Owner / decision or TBD:** Owner (license/agreement) + counsel if used; TBD.

## 12. Name/domain/trademark — G6

### K1. Name/trademark clearance

- **Current status:** `OPEN`/`TBD`. “Notthott” is in use by the owner’s other projects; formal clearance/domain check still required; avoid Blizzard marks; non-endorsement disclaimer; G6. No clearance search results recorded.
- **Known facts:** `LEGAL-GATE.md`/`PLAN.md` §9/§10; matrix G6. Name in use; formal clearance/domain check required; avoid Blizzard marks; another name/domain fallback.
- **Unknowns:** Trademark searches (US/EU/other classes), common-law uses, domain/social handles, confusion with Blizzard/Forever/Wowhead, “Forever” trademark, owner’s other projects; counsel view.
- **What would clear/change it:** Clearance search; domain/handle check; legal review; choose another name/domain if conflict; update docs/templates.
- **Fallback:** Different name/domain; no Blizzard marks; generic disclaimer; delay launch.
- **Owner / decision or TBD:** Owner (name/clearance) + counsel; TBD.

### K2. Domain/hosting/URL

- **Current status:** `OPEN`/`TBD`. URL `[URL TBD]` in `OWNER-RISK`; domain check required; hosting/CDN/subprocessors not documented; API no Blizzard trademark in title/URL.
- **Known facts:** `OWNER-RISK` placeholders; `LEGAL-GATE.md`/`PLAN.md` §9/§10; matrix G6/G7. Hosting/CDN terms/data location not in record.
- **Unknowns:** Domain availability; hosting provider/terms; CDN; data location/territory; email domain; SSL; third-party subprocessors; trademark in URL; counsel view.
- **What would clear/change it:** Domain check/registration; hosting/CDN review; document data location/subprocessors; clean URL; or alternative domain/hosting.
- **Fallback:** Alternative domain/hosting; no Blizzard marks; delay launch.
- **Owner / decision or TBD:** Owner (domain/hosting) + Engineering + counsel if needed; TBD.

## 13. Official text/news/patch notes and Website Terms — G8

### O1. Website Terms collection/review + news/patch notes quotes/fair use

- **Current status:** `OPEN`/`NOT COLLECTED`. Blizzard Website Terms of Use are separate from the EULA and not collected; must be reviewed before launch; do not conflate. News/patch notes are copyrighted text; short attributed quotes for context are the default, not bulk reproduction; not a data source for the DB; retrieval dates required. Historical Fan Site Program/current terms not located.
- **Known facts:** `LEGAL-GATE.md`/`PLAN.md` §7/§9/§10; matrix row 5/G8; terms register. Official news/patch notes/Blue Tracker; API ToU if accessed via API; Website Terms separate. Short quotes/fair use; no bulk; retrieval dates; Website Terms reviewed. API/own summaries only if not cleared.
- **Unknowns:** Website Terms content; whether quotes/fair use apply; whether automated access is prohibited; patch note terms; Blue Tracker terms; counsel view; whether news is used at launch.
- **What would clear/change it:** Collect/review Website Terms; set a quote policy/retrieval log; counsel review; or API/own summaries only; no quoted bulk; no automated scraping.
- **Fallback:** API/own summaries only; no quotes/bulk; no automated access; delay launch if terms prohibit.
- **Owner / decision or TBD:** Owner/legal review + counsel; TBD.

### O2. Counsel/fair-use review/removal

- **Current status:** `TBD`. No counsel sign-off recorded. Fair use is jurisdiction-specific; the record uses short quotes as a safe default, not a legal opinion. If quotes/art/screenshots are challenged, remove/pause and review.
- **Known facts:** `OWNER-RISK` no counsel sign-off; `LEGAL-GATE.md` not legal advice; matrix “No” means no right found, not that Blizzard would never grant permission. Practical risk is license-scope/takedown exposure, not automatically litigation.
- **Unknowns:** Whether counsel is retained; scope/review; jurisdiction; fair-use analysis; whether any quotes/assets need removal; budget/timing; owner decision.
- **What would clear/change it:** Owner retains counsel or explicitly defers with a risk record; review quotes/assets; document; or remove/minimal quotes/private/local.
- **Fallback:** Minimal quotes/no art; text-only; private/local; delay launch; remove if challenged.
- **Owner / decision or TBD:** Owner (counsel decision) + counsel if used; TBD.

## 14. Operational/compliance

### Op1. Privacy/data map/retention + security/abuse/rate limits

- **Current status:** `OPEN`/`TBD`. API ToU requires a privacy policy; a public site likely collects corrections; privacy/data map not recorded. Security: per-route rate limits/429, redacted access logs (path only), single-node, no SLA implied; production self-host/SLA pending. No public launch without privacy/security review.
- **Known facts:** API ToU privacy/breach/attribution; matrix row 4; `PLAN.md` §5/§6/§12/§13; `SELF-HOST.md` §§7–11. Rate limits implemented; 429/`Retry-After`; redacted logs; backup/restore; incident roles; no production-scale load test; data TBD.
- **Unknowns:** What user data is collected (corrections, analytics, cookies, logs); retention; third parties/cookies; GDPR/CCPA applicability; hosting security; DDoS/abuse; auth for corrections; breach process; uptime/SLA; counsel view.
- **What would clear/change it:** Privacy policy/data map/retention; security review; rate limits/monitoring; incident/breach plan; production runbook; owner approval; or no public launch.
- **Fallback:** No public site/API; private/local only; delay launch.
- **Owner / decision or TBD:** Owner/Engineering (privacy/security) + counsel if needed; TBD.

### Op2. Corrections/audit/moderation/PII

- **Current status:** `CONDITIONAL`/`OPEN`. Structured correction intake/audit/review queue implemented; no direct production writes; contributors cannot override oracle fields; annotations never override oracles; audit append-only; correction text sensitive. Public correction workflow/moderation/PII/retention not fully documented.
- **Known facts:** `PLAN.md` §6/§12; toolkit validation; `SELF-HOST.md` audit/rollback; matrix row 6. Corrections: structured report, audit log, human review; no direct production writes; contributors cannot override oracle fields; annotations never override oracles.
- **Unknowns:** Public submission/moderation; reviewer capacity; PII in corrections; audit retention/access; abuse/spam; data subject requests; counsel view.
- **What would clear/change it:** Finalize public correction workflow/moderation/PII/retention; test; document; or private corrections/no public submissions.
- **Fallback:** Private corrections; no public submission; text-only/private/local; delay launch.
- **Owner / decision or TBD:** Engineering (workflow/audit) + Owner (policy) + counsel if PII; TBD.

### Op3. Hosting/CDN/subprocessors/backup

- **Current status:** `OPEN`/`TBD`. `SELF-HOST.md` covers self-host; production hosting/CDN/subprocessors/backup not documented. Backups should be encrypted/access-restricted; audit append-only; data TBD.
- **Known facts:** `SELF-HOST.md` §§7–11; `PLAN.md` §12/§13; matrix G7. Hosting/CDN terms/data location/subprocessors not in record. Backup/restore drills are planned/measured for the local slice, not production.
- **Unknowns:** Hosting provider/terms; CDN; data location; subprocessors; backup/restore; encryption; retention; deletion; uptime; cost; counsel/legal view.
- **What would clear/change it:** Select/document hosting/CDN/subprocessors; backup/restore drill; security review; data map; owner approval; or no public launch.
- **Fallback:** Different provider/hosting; no public launch; private/local only.
- **Owner / decision or TBD:** Engineering (hosting/backup) + Owner (provider/data) + counsel if needed; TBD.

### Op4. Production build/hotfix/self-host/SLA/validation

- **Current status:** `OPEN`/`PENDING`. Phase 5 tooling complete; run 04 clean 100/210; remaining: real upgrade from a new build/locale, production self-host/SLA numbers, data still TBD, rights matrix re-check, separate owner go-ahead. Uptime/incident plan prepared; no production data.
- **Known facts:** `PLAN.md` §12/§13; `PHASE5-CLOSURE.md`; validation run 04; scorecard; `FIELD-SOURCE-MATRIX.md`; `SELF-HOST.md` §9. Run 04 210/210; run 03 97/97; run 01/02 historical. Real upgrade from a new build/locale pending; production self-host/SLA pending; data TBD.
- **Unknowns:** Production data source/build/hotfix; upgrade path; SLA/uptime; load; cost; owner acceptance; validation coverage; counsel/legal.
- **What would clear/change it:** Complete production data/build/hotfix/self-host/SLA plan; run upgrade/validation; update scorecard/manifest; owner review; or no public launch.
- **Fallback:** Private/local/Phase 5 validation only; no public launch.
- **Owner / decision or TBD:** Engineering (production/validation) + Owner (launch readiness) + TBD.

## 15. Owner go-ahead — separate decision

### X1. Public launch NO-GO / no go-ahead recorded

- **Current status:** **NO-GO**; no explicit owner go-ahead recorded. `RIGHTS-LAUNCH-MEMO.md` §7 checkboxes are unchecked. `PLAN.md` §10/§13 and `LEGAL-GATE.md` say public launch NO-GO until G1–G8 clear and a separate explicit owner go-ahead. Owner decision 2026-12-21: the legal gate is not a blocker for Phase 4/private work; public launch still requires a separate explicit owner go-ahead.
- **Known facts:** Private work/legal gate completion does not imply public launch approval. Without the go-ahead record, public launch remains NO-GO. A checklist completion is not a waiver or approval.
- **Unknowns:** Whether the owner will proceed; scope/conditions; counsel; timing; whether risk will be accepted; whether G1–G8 will clear; owner availability/decision.
- **What would clear/change it:** An explicit written owner go-ahead with scope/date/conditions/fallback, after G1–G8 clear or documented risk acceptance; or continued NO-GO. Update `PLAN.md`/`LEGAL-GATE.md`/memo.
- **Fallback:** Private/local/Phase 5 validation only; no public announcement; delay launch.
- **Owner / decision or TBD:** Owner decision required; TBD/not given.

### X2. If owner proceeds: risk-acceptance record / go-ahead is not a waiver or clearance

- **Current status:** `TEMPLATE ONLY`; not filled. `RIGHTS-LAUNCH-MEMO.md` §5 records who accepts, date, exact scope, what is accepted/forbidden, counsel review or deferral, takedown/rollback/incident plan, review triggers. §7 checkboxes unchecked. ART risk acceptance checkboxes `[x]` but unsigned/undated.
- **Known facts:** Risk acceptance is a business/legal risk decision, not rights clearance. Without the record, public launch remains NO-GO. The go-ahead is separate from the legal gate and from art risk acceptance. A go-ahead is not a waiver or clearance; it documents the owner’s decision and residual risk.
- **Unknowns:** Who/what/date/scope; what remains forbidden (bulk export, asset pack, monetization); counsel review/deferral; takedown/rollback/incident; review triggers; owner signature.
- **What would clear/change it:** Complete/sign the record with exact scope/limits; counsel review or explicit deferral; attach to the launch decision; update `PLAN.md`/memo; or keep NO-GO.
- **Fallback:** NO-GO; private/local only; no public launch.
- **Owner / decision or TBD:** Owner decision/signature required; TBD/not recorded.

## 16. Re-check triggers and review cadence

### Re1. Triggers/record/version control/owner

- **Current status:** `POLICY`; owner/next review blank in the art policy; `RIGHTS-LAUNCH-MEMO.md` lists triggers; no assigned review cadence/record location.
- **Known facts:** Art policy §4 re-check before new assets/scope/going public; `OWNER-RISK` §4 re-check before launch/scope change; `RIGHTS-LAUNCH-MEMO.md` §5 triggers (new terms, takedown request, legal complaint, launch scope change); `LEGAL-GATE.md` terms can change without notice; matrix re-check before launch. Triggers include new/changed EULA/FAQ/API ToU/Website Terms; takedown/legal complaint; launch scope change; new data source/build/hotfix; new art/assets; monetization/donation/sponsorship; name/domain change; jurisdiction/territory; hosting/CDN change; incident/leak; law/regulatory change.
- **Unknowns:** Owner review cadence; monitoring; record location/retention; who updates matrix/`PLAN.md`/checklist; evidence archive; whether a next review date is set.
- **What would clear/change it:** Assign owner/cadence; define record/archive; monitor terms; update checklist/matrix/`PLAN.md`; log review; or periodic manual review.
- **Fallback:** Pause/remove; delay launch; manual review; no public launch.
- **Owner / decision or TBD:** Owner (review governance) + TBD on cadence/record.

## 17. Open items needing the owner (consolidated)

| Priority | Item | Why it matters | Decision/input needed | Owner / decision or TBD | Status |
|---|---|---|---|---|---|
| 1 | Data strategy (a/b/c) | Critical path; decides whether public client data/API is possible; no silent mixing | Choose and document (a) written permission, (b) registered API-only, or (c) original/user-generated only; scope/sources/exclusions | Owner; TBD until recorded | OPEN |
| 2 | G1 written permission/fansite agreement search/negotiation OR choose G2(b)/(c) | No written Blizzard permission/fansite agreement; public client-data display unresolved | Decide whether to pursue G1; if so, authorize search/negotiation and counsel; otherwise commit to API-only/original-only | Owner + counsel; TBD | BLOCKED/OPEN |
| 3 | Art risk acceptance signature/date/scope; asset register; host/path; contact/SLA | Art is optional but the risk acceptance is unsigned/undated; placeholders remain | Sign/date the acceptance; approve scope/assets/host/path/attribution; fill contact/SLA; complete asset register | Owner; TBD/action required | CONDITIONAL/OPEN |
| 4 | Public launch go-ahead | Separate from the legal gate and from private work; not recorded | Explicit written go-ahead with scope/date/conditions/fallback, or keep NO-GO | Owner; TBD/not given | NO-GO |
| 5 | Code license decision (AGPL vs MIT/Apache-2.0) | Public code release shipping gate; AGPL network source obligation; LICENSE/pyproject/NOTICE updates | Choose and record final license; update files/NOTICE; dependency scan | Owner + Engineering; TBD | OPEN/TBD |
| 6 | Annotation contributor agreement/CC BY 4.0 | Accepting contributions requires an agreement; CC BY irrevocable/commercial-use implications | Approve agreement/license; data-free review; only accept after | Owner + counsel if used; TBD | OPEN/TBD |
| 7 | Name/domain/trademark clearance | “Notthott” is in use; launch/announcement gate; avoid Blizzard marks | Clearance search; domain/handle check; legal review; choose another name/domain if conflict | Owner + counsel; TBD | OPEN/TBD |
| 8 | Monetization/donation/grants/sponsorship policy | Noncommercial/API limits; whether donations/grants/sponsorship are commercial is undefined | Adopt written launch policy (including “none”); counsel review; define limits | Owner + counsel; TBD | OPEN/TBD |
| 9 | API decision: public API at launch? registered app/ToU compliance/privacy/breach/deletion | Public API blocked; ToU compliance not implemented; API is not a backdoor | Decide no API or register/implement full compliance; privacy/breach/deletion; data strategy | Owner/Engineering + counsel; TBD | BLOCKED/OPEN |
| 10 | Website Terms collection/review + counsel review or explicit deferral | Website Terms separate from EULA; not collected; quotes/fair use needs review | Collect/review; counsel review or documented deferral; quote policy/retrieval log | Owner/legal + counsel; TBD | OPEN |
| 11 | Takedown owner/contact/SLAs/runbook/incident/legal response | Policy placeholders; no recorded owner; removal must cover CDN/caches/mirrors | Fill contact/SLA; assign owner; implement/test runbook; incident/legal plan | Owner/ops + counsel; TBD | OPEN/PARTIAL |
| 12 | Copy inventory/distribution control; production data/build-hotfix/self-host/SLA | Operational launch readiness; data TBD; copies/artifacts unmapped | Complete inventory/scan; production data/build/hotfix plan; self-host/SLA; backup/restore | Engineering + Owner; TBD | OPEN/PENDING |
| 13 | Privacy/security/corrections/PII | Public site/API compliance; privacy policy, data map, moderation, breach process not documented | Adopt policy/data map/retention; security review; correction workflow/PII | Owner/Engineering + counsel; TBD | OPEN/TBD |
| 14 | Separate explicit owner go-ahead record if risk accepted | Without the record, public launch remains NO-GO; risk acceptance is not clearance | Complete/sign who/date/scope/forbidden items/counsel/takedown/review triggers | Owner; TBD/not recorded | TEMPLATE ONLY |

## 18. Sign-off

**Checklist review**

- Reviewed by: ____________________
- Role: Owner / Engineering / Legal (if used)
- Date: ____________
- Next review: ____________
- Scope: public launch readiness (private/local/Phase 5 validation excluded).

**Owner go-ahead — separate**

- Public launch go-ahead: ☐ NO (current) / ☐ YES (attach record)
- If YES, complete/attach:
  - Who accepts: ____________________
  - Date: ____________
  - Exact scope: ____________________
  - What remains forbidden: bulk export, data dump, asset pack, redistribution, monetization (unless expressly permitted), etc.
  - Counsel review or explicit deferral: ____________________
  - Takedown/rollback/incident plan: ____________________
  - Review triggers: ____________________
- This go-ahead is not a waiver, clearance, or legal opinion. It does not override G1–G8 or the separate art risk acceptance. Without it, public launch remains NO-GO.

**Counsel (if used)**

- Counsel/firm: ____________________
- Review date: ____________
- Scope: ____________________
- Outcome/notes: ____________________

## Appendix A — G1–G8 mapping

| Gate | Checklist sections/items | Current status | If not cleared |
|---|---|---|---|
| G1. Written permission/fansite agreement for public client-data display and derived data | D1, D2, P3 | `BLOCKED`/`OPEN`; no written permission; critical path | No public client-data site or API |
| G2. Data strategy | D2, D3, P3 | `OPEN`/`TBD`; options not chosen; critical path | Private/local only; no launch |
| G3. Art/icon policy | A1–A5, T1–T2 | `CONDITIONAL`/`OPEN`; optional under risk acceptance; unsigned/undated; asset list/host/path/contact TBD | Text-only or no public pages |
| G4. API compliance | P1–P4 | `BLOCKED`/`OPEN`; public API blocked; ToU compliance not implemented | No public API |
| G5. Licenses | L1–L3, R2 | `OPEN`/`TBD`; AGPL current vs MIT/Apache proposed; annotation agreement/schema license TBD | No public code/annotation release under a clear license |
| G6. Name/domain/trademark | K1, K2, N3 | `OPEN`/`TBD`; clearance/domain check not done; name in use | Another name/domain |
| G7. Takedown/revocation and self-host boundary | T1–T3, R3, Op3, Op4 | `OPEN`/`PARTIAL`; contact/SLA/runbook/copy inventory/production hosting TBD | Delay launch |
| G8. Official text/news/patch notes | O1, O2 | `OPEN`; Website Terms not collected; quote policy/retrieval TBD; counsel TBD | API/own summaries only; no quoted bulk |

## Appendix B — Evidence/source log

- `LEGAL-GATE.md` — phase 3 gate summary, 2026-12-21.
- `RIGHTS-LAUNCH-MEMO.md` — public launch rights decision memo, draft 2026-12-21.
- `PLAN.md` — §9 open decisions, §10 legal gate, §12 phase 4 completion, §13 Phase 5 validation/launch readiness, §14 ask engine, 2026-12-22.
- `ART-AND-TAKEDOWN-POLICY.md` — art inclusion/storage/takedown policy, owner-approved operational policy.
- `OWNER-RISK-ACCEPTANCE-ART.md` — owner risk acceptance, unsigned/undated placeholders.
- `/home/ian/wow-kb/notthott-legal-rights-matrix.md` — full asset-by-asset matrix and terms register, draft 2026-12-21.
- `/home/ian/wow-kb/notthott-local-spike-manifest.md` — local hotfix spike manifest, 2026-12-21.
- `SELF-HOST.md` — self-host runbook, incident/rollback notes, public launch NO-GO.
- `toolkit/validation/PHASE5-CLOSURE.md`, `VALIDATION-RUN-04.md`, `scorecard-run04.md`, `FIELD-SOURCE-MATRIX.md` — validation evidence.
- Public terms accessed 2026-12-21: EULA (`battle.net/eula`), Legal FAQ, Copyright Notices, Developer API ToU, Wowhead FAQ, Anti-Cheating Agreement as cited in the matrix.
