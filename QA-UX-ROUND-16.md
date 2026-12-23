# QA-UX-ROUND-16 — a11y fix re-attack (QA-15 RED-1/2/3 + YELLOW-1)

```
QA ROUND 16 — a11y fix re-attack (combobox Escape+retype, search-row accnames, /spells/87 390 h-scroll)
deployed_sha   a3203f962728db74db163cc78ea81398fbffb7486c77563c5949bd02f1a1418c
target_sha     a3203f962728db74db163cc78ea81398fbffb7486c77563c5949bd02f1a1418c   (PR #58, source 738585d, card t_0f9db083)
manifest_code  a3203f962728db74db163cc78ea81398fbffb7486c77563c5949bd02f1a1418c
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200 https://notthott.weedlun.me
verdict        MATCH
```

Hotfix: applied, dbcache_sha256 5408a3ff…dcf23bf (172,532 entries, no reported errors).
Export counters: not provided by manifest (`--summary` not passed at deploy; provenance note,
not a blocker — recorded as is).

## Scope & method

- Gate: `/home/ian/notthott-serve/check-sha.sh a3203f96…1418c` → verdict MATCH (exit 0);
  deployed pin, live HTTP and `/api/v1/manifest` `code.sha` all agree.
- Live public URL only; real browser + CDP real key events (Input.dispatchKeyEvent,
  rawKeyDown/char/keyUp), no synthetic DOM events. Viewports 1440x900 / 390x844
  (Emulation.setDeviceMetricsOverride applied AFTER navigation — harness resets on new_tab).
- Detector: impeccable v4.13.20, 10 URLs x 2 widths = 20 runs (see sweep below).

## Fix verification (the four round-15 findings)

### RED-1 — combobox Escape+retype selection loss — FIXED (both inputs)

Header mini: focus → type `thunderfur` (8 options) → Escape (expanded=false, value kept)
→ type `y` (dropdown re-opens, 8 options) → ArrowDown → **aria-activedescendant=
omnibar-listbox-mini-opt-0, option has aria-selected=true** → Enter → **/items/19019**
(record, not /search?q=…). Hero combobox: same flow → activedescendant
omnibar-listbox-hero-opt-0 → Enter → **/items/19019**. PASS.

Fresh-state regression (Enter on selection, no Escape): mini ArrowDown steps
opt-0→opt-1, Enter opens /items/289294 (opt-1's record); hero fresh ArrowDown selects
opt-0, Enter opens /items/19019. PASS.

Note: the literal round-15 repro string `thunderfuryt` returns 0 API results
(`/api/v1/search?q=thunderfuryt` → []), so the re-opened dropdown correctly renders 0
options there and Enter submits the raw query. The fix was therefore verified with a
retype that keeps matches (`thunderfur` → `thunderfury`), which is the flow the finding
was about. The card's literal spec ("type `thunderfury` → Escape → one more char →
ArrowDown sets activedescendant") is unsatisfiable for a 0-result query — ArrowDown has
nothing to select; not a defect.

### RED-2 — raw `#id` in search-row accnames — FIXED

`/search?q=thunderfury` AX tree: every row link accname now has no `#id` — e.g.
`ITEM Thunderfury, Blessed Blade of the Windseeker`, `SPELL Thunderfury`,
`QUEST Rise, Thunderfury!`. DOM: every `a.srow` has `.id span aria-hidden="true"` and
`.ric aria-hidden="true"` (8/8 rows checked: items 19019, 289294, 17802; spells 21992,
27648, 468156, 468157; quest 7787). PASS.

### YELLOW-1 — DEPRECATED duplicated in accname — FIXED

Item 17802 row accname: `ITEM Thunderfury, Blessed Blade of the Windseeker DEPRECATED` —
exactly one occurrence (count verified). PASS.

### RED-3 — /spells/87 horizontal scroll at 390 — FIXED

390x844 emulation: `documentElement.scrollWidth 390 == clientWidth 390 == innerWidth`;
zero element rects past x=391 (scan of all elements). Round-15 culprits (`span.idchip.spell`,
`p.badge.good`) no longer overflow. PASS.

## Regression sweep

| Check | Result |
|---|---|
| Detector impeccable v4.13.20, 10 URLs x 2 widths | 20 runs, every run exit 0 with `[]` — 0 findings |
| All 10 URLs HTTP 200 | 200/200 |
| Search ordering (QA-11/12/13) | API order: item 19019, 289294, 17802, spell 21992, 27648, 468156, 468157, quest 7787 — exact-name items first, 21992 before later spells. PASS |
| Focus ring (real Tab) | tabstop 2 reaches header mini combobox; `.minibar` wrapper outline rgb(94,185,138) solid 2px. PASS |
| Breadcrumb sep contrast | span.sep aria-hidden, rgb(107,112,120) on rgb(13,14,17) = 3.87:1 ≥ 3:1. PASS |
| JS-off form submit | home form action=/search method=get. PASS |
| 390 disclaimer bleed | p.disclaimer left 16 / right 374 at vw 390 on /spells/87 and /dungeons/36; scrollWidth 390. PASS |

## Tickets

- RED: none.
- YELLOW-2 (new, minor): hero omnibar Enter with an empty dropdown (0 results, e.g.
  `zzqqx`) does nothing — stays on `/` — while the header mini submits the raw query to
  `/search?q=zzqqx`. Inconsistent keyboard fallback between the two inputs; the hero
  should also submit to /search so a no-hit query is still searchable. Seen on
  a3203f96. Not a blocker.
- WHITE: card's literal RED-1 repro string `thunderfuryt` has 0 API matches — the spec's
  expected ArrowDown-selects-step is unsatisfiable on that exact input; covered above.
- GREEN: none this round.

## Verdict

**GREEN** — all four round-15 findings (RED-1 mini+hero, RED-2, RED-3, YELLOW-1) verify
fixed on deployed sha a3203f962728db74db163cc78ea81398fbffb7486c77563c5949bd02f1a1418c
(build 1.60.1.71542, key 8974db196b2e67b4609f41ce1a88f552), no new RED. One new YELLOW-2
(hero empty-dropdown Enter inconsistency) and one WHITE note; detector 0/20; all
regressions pass.
