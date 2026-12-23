# QA-UX-ROUND-17 — UX P0.2 browse/filter indexes (2026-12-22)

```
QA ROUND 17 — UX P0.2 browse/filter indexes live
deployed_sha   826e4bf6ab4568b109359a04a69958314167762c1e02e56a11289bc6d82830cd  (deploy.commit)
target_sha     826e4bf6ab4568b109359a04a69958314167762c1e02e56a11289bc6d82830cd  (PR #52, t_9f27fcfb)
manifest_code  826e4bf6ab4568b109359a04a69958314167762c1e02e56a11289bc6d82830cd
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200 https://notthott.weedlun.me
verdict        MATCH
```

Data provenance: hotfix dbcache `5408a3ff9afa…` (applied, 172,532 entries), forever-db
v0.2.0, export counters not provided (manifest `export.note`). Index sources verified in
code: items/spells/zones read the client export
(`wowf-1.60.1.71542.sqlite`), quests/npcs/objects read the worldlayer (oracle
`oracle-v1-2026-12-22.sqlite`).

## Verdict: PASS

Every card check executed on the public URL; zero RED findings. Two minor YELLOW/WHITE
notes, none blocking.

## Detector (impeccable v4.13.20)

30 runs, **0 findings**, both widths (1440x900, 390x844), on: `/`, `/items`,
`/items?quality=5`, `/quests`, `/quests?side=1`, `/npcs`, `/objects`, `/spells`,
`/spells?class=1`, `/zones`, `/items/19019`, `/quests/610`, `/npcs/6221`, `/zones/33`,
`/spells/17441`. The long-standing 390 footer `body-text-viewport-edge` baseline finding
is gone on every page scanned.

## Checks (player persona, live URL)

**Indexes load, rows answer 200.** All six indexes 200 with 50 rows/page. 24 sampled row
links (4 per index incl. deep pages `?page=5`, `?page=3`) all 200; 0 bad links.

**Count line vs direct DB query (same files the live server reads).**

| index | page line | total (calc) | SQL COUNT on source DB |
|---|---|---|---|
| items | 642 pages | 32,080 | `COUNT(DISTINCT i.ID) FROM Item i` = 32,080 ✓ |
| spells | 664 pages | 33,188 | `COUNT(DISTINCT s.ID) FROM Spell s` = 33,188 ✓ |
| zones | 29 pages | 1,421 | `COUNT(*) FROM AreaTable` = 1,421 ✓ |
| quests | 128 pages | 6,362 | oracle `COUNT(DISTINCT id) FROM quests` = 6,362 ✓ |
| npcs | 317 pages | 15,829 | oracle `COUNT(DISTINCT id) FROM npcs` = 15,829 ✓ |
| objects | 295 pages | 14,716 | oracle `COUNT(DISTINCT id) FROM objects` = 14,716 ✓ |

(First pass mis-queried the world DB for quests/npcs/objects — the code routes worldlayer
kinds to the oracle when configured; recount agreed.)

**Filters narrow.** Alone: `items?quality=5`→110, `quests?side=1`→2,138 (43p),
`quests level 50–60`→57p, `npcs?zone=1`→4 pages, `spells?level_min=1`→231p.
Combined: `quests?side=1&level_min=50&level_max=60`→566,
`items?quality=4&slot=17&class=2`→90, `npcs?zone=1&level_min=40`→9,
`spells?class=8&level_min=20&level_max=30`→62. All totals independently consistent with
page arithmetic.

**Invalid params.** `quality=banana`, `quality=999`, `page=-2`, `page=zzz`,
`level_min=100&level_max=10`, `slot=garbage`, unknown zone id → **400** with a dedicated
honest "Invalid filters" page naming the bad value and how to clear it. Never a 500, no
traceback. `page=9999` → 200 with honest "No records… page is beyond the last record"
plus back-safe URL.

**URL state / back button / JS-off.** Fresh tab on
`/quests?side=1&level_min=50` → same filtered SSR list (Showing 1–50 of 566); Next →
`…&page=2` (Page 2 of 12); history.back() → original filtered URL, Page 1. Forms are
`method="get"` against SSR HTML — curl (JS-off) returns identical rows + working filter
form. By construction and verified.

**Pagination.** prev/next `rel` links on multi-page indexes, absent at single page
(e.g. spells class=1, 47 results — pager correctly suppressed); last page arithmetic
verified per table above; page beyond range honest-empty (see WHITE-1).

**Raw enums.** Reading path decodes everything: "Alliance", "Common", "Uncommon",
"Weapon", "Consumable", zone names + "(ID n)" reference. 0 raw enum ints in rows.

**Keyboard/focus/viewport.** Filter controls and pager targets ≥24px hit area; rows are
real `<a>` in `<ul role="list">`; focus-visible outlines present (`.row:focus-visible`,
form `:focus` accent); 0 horizontal overflow at 1440 and 390 on all scanned pages
(detector + manual `scrollWidth` probe).

**Console.** Browse pages ship exactly one inline script — the shared omnibar, unchanged
this round and exercised clean in rounds 14–16; rows/pager/filters are pure SSR with no
new JS. Headless CDP console-event capture was not wireable in this harness (my probe,
not the site's); structural exposure is nil. Not a pass/fail item; noted for honesty.

**API parity.** No list endpoints were added by UX P0.2 (only `/api/v1/search` exists;
`/openapi.json` 404) — nothing to validate.

**Regressions (QA-11/QA-13 GREEN surfaces).** `/item-sets`, `/dungeons`,
`/items/19019` (bonuses + provenance chips present), `/corrections`, `/ask`, set detail
`/item-sets/1` all 200, build chip intact, nav links (12) present on every page tested.
`/item-sets/249` 404 — 249 is not a valid ItemSet ID in this build (my probe, not a
defect).

## Tickets

- **YELLOW-1 — negative level accepted (sha 826e4bf6).** `/items?level_min=-5` → 200,
  506 pages ("Item level at least -5" silently matches ~25k rows, excluding NULLs).
  Honest SQL semantics, but a negative level is nonsense input; a 400 like the other
  garbage values (or clamp to ≥1) would match the round's own honesty bar. Repro: open
  `/items?level_min=-5`. Expected: 400 or clamp; actual: silently accepted.
- **WHITE-1 — "Page 9999 of 128" header (sha 826e4bf6).** `?page=9999` shows the
  honest empty note but the pager line reads "Page 9999 of 128". Clamping the displayed
  page to the last page (or "page beyond range" in the pmeta) would read less silly.
  Grumbling; behavior is otherwise correct and back-safe.
- **WHITE-2 — zones index shows placeholder names** ("***On Map Dungeon***") as row
  titles from AreaTable. Data-faithful, ugly; fine to leave until zone rows get the same
  browse treatment as the other kinds.

## GREEN worth keeping

The "Invalid filters" 400 page (names the bad value, explains, offers clear-filters) is
exactly the honest-error pattern this project wants — keep it as the template for future
input surfaces.
