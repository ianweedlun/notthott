# QA ROUND 30 — Reputation R2: /factions/{id} record page + faction APIs

```
QA ROUND 30 — Reputation R2 (record page, faction APIs, relations, empty states)
deployed_sha   e77f44cc974bd12770c081be7424640f854bb777beaea64fca62bbfb370a6ca3
target_sha     e77f44cc974bd12770c081be7424640f854bb777beaea64fca62bbfb370a6ca3 (PR #105 squash, t_6b13319f landing)
manifest_code  e77f44cc974bd12770c081be7424640f854bb777beaea64fca62bbfb370a6ca3 (Details drawer code 04d7c1c is the content hash of the same tree)
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552, export 2026-12-22T01:34:11Z, enUS, hotfix applied 5408a3ff…)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Method: gate first (`check-sha.sh e77f44cc…` → MATCH, header above), then raw-HTTP probes
(urllib = JS-off-equivalent SSR) + one JS-on browser pass, paced under the known-aggressive
429 limiter (>10 req/s trips it — two probe batches got 429'd and were re-run with backoff;
the limiter itself is carried R1 behavior, not re-filed).

## Verdict: PASS — 0 RED, 0 new YELLOW, 0 GREEN filed (1 WHITE discarded, 1 carried note)

## Checks (37, all ✓ unless noted)

### Record page + API — /factions/{id}
1. Many-rows: /factions/69 — 200 SSR + API; 715 quests, 15 pages, page-1 rows 50, 670 conflict, amount present on all 50 rows ✓
2. One-row: factions 70 (8249 Junkboxes Needed, −250) and 749 (7486 A Hero's Reward, +200, finisher is an object) ✓
3. Zero-row: /factions/1 — "No reputation rewards recorded for this faction. Zero is a real zero here, not a failed lookup." ✓ (empty ≠ missing, exactly the ruled semantics)
4. Unknown ID: /factions/999999 → HTTP 404; API body `availability: not_available` + layers (api: not_wired), HTML 404 "not available" page ✓
5. Invalid params: `?page=0` → 400 invalid_page; `?page=abc` → 400 invalid_page; `?page_size=999` → 400 invalid_page_size; `/api/v1/factions/abc` and `/-5` → 400 invalid_id ✓
6. Beyond-last page: `/api/v1/factions/69/quests?page=99` → 200, total 715, rows [] ✓

### Empty-state matrix (live-corpus reconciled)
7. 253 factions total; hub 50/page × 6 pages, last page 3 rows ✓
8. 194 empty descriptions: all render `empty — present, no description` (state `empty`), never conflated with missing ✓ (API description_state: empty/present only on this export; no 'missing' rows exist here, so that branch is coded but unexercised)
9. 212 zero-quest factions ✓ (re-counted from live API, exact)
10. 443 world-only distinct quests ✓ (re-scanned all 8,370 pair rows → 2,644 distinct; 443 distinct in_client=false; rendered as "Not in this client export" chip, verified on /factions/21 quest 1878)
11. 4 no-giver/finisher rows: distinct quests 8290, 8295, 8856, 9378 ✓ — rendered "no giver/finisher recorded" (verified /factions/529?page=5)
12. Index 0 explicit: faction 87 is the single index-0 faction; API `reputation_index: 0` (not null) with provenance client:Faction.ReputationIndex; HTML shows explicit 0 ✓ (index −1 renders for faction 1; 178 negative-index factions per landing counts)

### Projection rule (§4.3)
13. Wording on every record page: "This list is a projection of the quest's chosen reputation-reward list, filtered to this faction; it is not a second source and does not show other factions' amounts." ✓
14. Summary reconciliation: "0 distinct quests reward this faction (0 faction–quest pairs; for one faction pairs equal quests, as no quest lists a faction twice)" — pair-sum math disclosed; full-corpus row sum = 8,370 = rep_pairs ✓

### Relations (§4.4)
15. FactionTemplate.FactionGroup resolved 1–4 by name (tg example: `{template_id:79, faction_group:3, group_name:"Horde", resolved:true}`) vs raw mono spans for unmapped: `<span class="rep-id">0</span> <span class="muted">unmapped</span>` for group 0/8 (verified /factions/21, /factions/529: "3 resolved, 2 unmapped") — never guessed ✓
16. Item links: resolved-name links `<a href="/items/274022">Tough Guy's Eyepatch</a> <span class="rep-id">(ID 274022)</span>` ✓; full 253-faction scan found 0 null-name items on this export, so the "(name not available)" branch is unexercised live (noted, not a defect)

### Cross-links (both directions)
17. Quest row giver → /npcs/288: 200, page links back `href="/quests/5"` ✓ (browser click-through: hub # cell → /factions/1 → /factions/69 giver link → /npcs/288 "Jitters" → quest-5 link present) ✓
18. Finisher kinds include object (749 → object 179551) ✓

### Hub (QA-26 YELLOW-1 re-check)
19. `#` column cells on /reputation are now `href="/factions/{id}"` links (50 on page 1, IDs matching rows); click navigates ✓ — YELLOW-1 resolved on this build

### Conflict boolean-only
20. `conflict` is JSON bool on every row of /api/v1/factions/69, /quests (all pages), and every row scanned in the corpus sweep; zero non-boolean hits ✓; no ledger amounts leak into faction endpoints ✓

### OpenAPI
21. /api/v1/openapi.json paths include `/api/v1/factions/{factionId}` and `/api/v1/factions/{factionId}/quests`; with R1's `/api/v1/reputation` that is the three Reputation-surface paths ✓ (card's "three paths" read as the Reputation surface; R2 added exactly the 2 new faction paths per landing metadata)

### SSR / JS-off parity & determinism
22. All checks above fetched via raw HTTP (no JS); hub links, tables, chips, empty notes all present in raw HTML ✓
23. Determinism: /factions/69 HTML and /api/v1/factions/69/quests byte-identical across repeat fetches (sha256 match) ✓

### Impeccable gate
24. Detector (bundled CLI) on /factions/69, /factions/1, /factions/87, /reputation at 1440x900 AND 390x844: `[]` (0 findings) on all 8 scans (one 429 retry on factions/69@1440, clean after backoff). No baseline advisories re-reported. ✓
25. Browser overflow: scrollWidth 765 < innerWidth 780 ✓

## WHITE (discarded)
- "empty — present, no description" is clunky copy, but honest and unambiguous. Not a ticket.

## Carried (not re-filed)
- 429 limiter aggressiveness (>10 req/s) — known R1 behavior, documented in Round 26; probes must pace.
- Faction detail page has no reverse link to the faction(s) a quest rewards — nicety, would live on the quest page, out of R2 scope.
