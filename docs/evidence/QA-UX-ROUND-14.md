# QA-UX-ROUND-14 — UX P0.1 nav/home IA live (reachability, hrefs, counts, detector, regressions)

```
QA ROUND 14 — nav/home IA (UX P0.1)
deployed_sha   dc367f6fe8656207d2284987ed3127400c9473595e702505ad857ec7f34aff3c  (deploy.commit)
target_sha     dc367f6fe8656207d2284987ed3127400c9473595e702505ad857ec7f34aff3c  (PR #48 squash, t_e866620f)
manifest_code  dc367f6fe8656207d2284987ed3127400c9473595e702505ad857ec7f34aff3c
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200 https://notthott.weedlun.me
verdict        MATCH
```

Data provenance: hotfix dbcache `5408a3ff9afa…` (applied, 172,532 entries), export
2026-12-22T01:34:11Z (site Details drawer), forever-db v0.2.0, tables ok 1161/0 failed.
World DB `world-questie-5a68449a377a-v2.sqlite`, oracle `oracle-v1-2026-12-22.sqlite`
(server cmdline). check-sha.sh exit 0.

## Verdict: PASS

0 warnings from the design detector at both widths on all 9 pages; all card checks
green except two YELLOWs below, neither blocking P0.1.

## Checks run (counts recorded)

1. **SHA gate** — check-sha.sh verdict MATCH (deployed = target = manifest `dc367f6`).
2. **Nav/index hrefs 200** — all 13 nav targets 200 on the public URL: `/`, `/quests`,
   `/spells`, `/items`, `/npcs`, `/objects`, `/zones`, `/dungeons`, `/item-sets`,
   `/ask`, `/corrections`, `/embed`, `/api/v1/openapi.json`, plus `/search` (200).
3. **Reachability ≤2 clicks** — every live kind is one click from `/` via the sticky
   nav (8 index links + Ask/Corrections/Embed/API); every record page is two clicks
   (home → index → record). Sampled record pages all 200: `/items/19019`, `/spells/87`,
   `/quests/5`, `/npcs/3`, `/objects/2739`, `/dungeons/36`, `/zones/12`.
4. **Dead controls** — `href="#"` count on `/`: **0**. All 13 home hrefs point at
   deployed surfaces; no link to an undeployed surface.
5. **Home counts vs DB** — home numbers recomputed from the exact `_INDEX_QUERIES`
   SQL against the pinned DBs. All 8 MATCH:
   quests 6,362 · spells 33,188 · items 32,080 · NPCs 15,829 · objects 14,716 ·
   zones 1,421 · dungeons 47 · sets 545 (client export + oracle layer counts).
6. **Detector** (impeccable v4.13.20, 18 runs, 9 pages × 1440x900 + 390x844):
   **0 warnings.** `body-text-viewport-edge` on `footer > div` at 390 is **gone on
   every page** — the P0.1 footer fix verified. Advisories (triaged, not tickets):
   - `/ask` @1440: straggler on `p.muted` ("own." alone) — known baseline straggler.
   - `/spells/87` @both: flat-type-hierarchy — known baseline advisory.
   - `/npcs/3` @390: straggler on `p.firstline` ("10).") — new, cosmetic.
   - `/dungeons/36` @both: em-dash overuse (13 in body) — data-derived prose, cosmetic.
7. **Regressions (QA-11 GREEN items)** — 0 elements below the 12px font floor on `/`
   and `/items/19019`; 0 horizontal overflow at 390 (`scrollWidth 375 ≤ innerWidth 390`,
   0 offender elements) on home and item page; 0 console errors (error +
   unhandledrejection collectors) across all 9 pages; nav links 41px tall (≥24px hit
   targets); 0 raw IDs in reading paths (all sampled records show resolved names +
   enum labels, e.g. "Quality: Legendary (5)").
8. **API↔page parity** — names agree on all sampled records: items/19019 Thunderfury…,
   spells/87 Windwalk, quests/5 "Jitters' Growling Gut" (API `title` ↔ page h1),
   npcs/3 Flesh Eater, objects/2739 Chest of the Black Feather, dungeons/36 Deadmines.
9. **JS-off** — with script execution disabled, `/items/19019` renders full SSR
   content (h1 + value table + provenance drawer), readable baseline confirmed.
10. **Keyboard** — `/` focuses the omnibar; typing shows the dropdown; Escape closes
    it; Enter submits to `/search?q=…`; nav is plain links, Tab-reachable.
11. **Screenshots** — `qa14-home-1440.png`, `qa14-item-1440.png`, `qa14-home-390.png`,
    `qa14-item-390.png` (task attachments).

## Tickets

### YELLOW-1 — OpenAPI documents `/api/v1/zones/{zoneId}` but no handler answers there
- **sha seen:** dc367f6. **Repro:** `curl -o /dev/null -w '%{http_code}' \
  https://notthott.weedlun.me/api/v1/zones/12` → 404 (also 1, 10, 33, 1519).
  `toolkit/openapi.yaml` (and the served `openapi.json`) declares
  `GET /zones/{zoneId}` — `operationId: getZonePage`, `200 text/html` — under the
  `/api/v1` server prefix, but the server only answers at `/zones/{id}` (HTML page,
  verified 200 with full SSR map). Expected: the documented path either serves the
  page or the spec path is corrected to `/zones/{zoneId}` outside the API prefix.
- Actual: any client following OpenAPI gets `{"error":"not_found"}`.
- Impact: doc/routing mismatch only; the page itself works and is linked everywhere.

### YELLOW-2 — omnibar dropdown ignores arrow keys, no combobox semantics
- **sha seen:** dc367f6. **Repro:** focus omnibar (via `/`), type `thunderfury`,
  press ArrowDown → no row is highlighted (row classes unchanged, no `aria-*`
  combobox/option roles on the dropdown); ArrowDown+Enter still submits
  `/search?q=thunderfury` exactly like bare Enter.
- Expected per card ("arrows/Enter work"): arrows move an active-descendant
  selection and Enter opens the selected row. Actual: only Enter→search.
- Impact: keyboard users lose nothing functional (rows are real links, Tab reaches
  them; search results page covers the same records) — hence YELLOW, not RED.

### WHITE (discarded)
- `document.title` gains a horse emoji — harness artifact, served HTML is clean
  (per qa-harness-pitfalls; round 01 lesson).
- Detector-run parse hiccup in my own loop (JSON list vs dict) — mine, not the site's.

### GREEN (worth keeping)
- Home counts are honestly derived per layer (client export vs world/oracle layer)
  and match the pinned DBs exactly — provenance that reads true.
- "Description: *empty — present, no text*" on Thunderfury — reported-not-guessed
  distinction rendered in the reading path. Textbook.
- 390 footer fix holds on every page; detector clean at both widths on 8 of 9 pages.

## Count summary
- Checks run: 11 categories, 18 detector runs, 14 HTTP href probes, 8 DB count
  comparisons, 7 API↔page parity probes, 9 console-error page runs, 2 JS-off loads,
  6 keyboard interaction sequences, 4 screenshots.
- Tickets: 2 YELLOW, 0 RED, 2 WHITE (discarded), 3 GREEN. Max-10 discipline held.
