# QA-UX-ROUND-15 — a11y polish live: combobox keyboard, focus ring, breadcrumb sep, search-row semantics, 390 edge

```
QA ROUND 15 — a11y polish (combobox keyboard, focus ring, breadcrumb sep, search rows, 390 edge)
deployed_sha   c35d3699fa326a299bca8b4cba8369b3337b624da7bf5bdf45be3b99bb64d414
target_sha     c35d3699fa326a299bca8b4cba8369b3337b624da7bf5bdf45be3b99bb64d414   (PR #51, source 55237ce)
manifest_code  c35d3699fa326a299bca8b4cba8369b3337b624da7bf5bdf45be3b99bb64d414
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200 https://notthott.weedlun.me
verdict        MATCH
```

## Scope & method

- Live public URL only; real browser + CDP real key/mouse events (Input.dispatchKeyEvent),
  no synthetic DOM events. Both viewports (1440x900 / 390x844 emulation).
- Detector: impeccable v4.13.20 (`~/.hermes/profiles/dwight/skills/creative/impeccable/scripts/impeccable`).
- URLs scanned (both widths, `--json`): `/`, `/search`, `/ask`, `/items/19019`, `/spells/87`,
  `/spells/21992`, `/quests/5`, `/npcs/3`, `/objects/2739`, `/dungeons/36` — **20 runs, 0 findings**.
- All 10 URLs HTTP 200. Console: no JS errors collected on `/`, `/spells/87`, `/spells/21992`, `/dungeons/36`, `/search`, `/ask`.

## Checks & results

| Check | Result |
|---|---|
| Combobox ARIA (both inputs) | role=combobox, aria-expanded toggles, aria-haspopup=listbox, aria-controls=omnibar-listbox-mini/-hero; role=listbox + role=option present — PASS |
| Header mini: type/ArrowDown/Up/Escape | dropdown renders 8 options; activedescendant steps opt-0→opt-1→opt-0; Escape closes, expanded=false — PASS (fresh state) |
| Header mini: Enter on selection | opens /items/19019 — PASS (fresh state) |
| Hero: Enter on selection | opens /items/289294 — PASS |
| Header: Enter after Escape+retype | **FAIL — RED-1** (selection lost, form submit wins) |
| JS-off form submit | home form action=/search; /ask form action=/ask; real JS-off submit landed on `/ask?q=thunderfury` — PASS |
| Focus ring (real Tab) | `.minibar` and `.omni` wrappers get 2px solid rgb(94,185,138) on :focus-within, on `/`, `/search`, `/ask` — PASS. Hero reached at tabstop 17 on `/` |
| Breadcrumb sep | `span.sep` aria-hidden="true"; color rgb(107,112,120) on rgb(13,14,17) = **3.87:1** ≥3:1 — PASS |
| Search rows semantics | `ul.results role=list` > `li` > `a.srow`; order matches API (item 19019, 289294, 17802, spell 21992, …) — PASS; accname issues → RED-2/YELLOW-1 |
| 390 disclaimer | p.disclaimer left 16 / right 374 at vw 390 — no bleed on `/`, `/search`, `/ask`, `/dungeons/36` — PASS; `/spells/87` h-scroll → RED-3 |
| 390 other | no h-scroll except /spells/87; min font 12px; no interactive targets <24px — PASS |
| /spells/87 type hierarchy | crumb 13px → h1 21px (1.62×); typeline 14.5px → h1 21px (1.45×) — title step ≥1.25× PASS. Supporting steps (13→14.5→15) below 1.25× are metadata, not hierarchy — WHITE-1 |
| Regression QA-11/12/13 | /api/v1/search?q=thunderfury ordering correct (exact-name items first, spell 21992 before 27648/468156/468157); all 10 URLs 200 — PASS |

## Tickets

### RED-1 — Combobox keyboard selection lost after Escape+retype; Enter falls back to form submit
- Seen on: c35d3699 (live, gate MATCH).
- Repro (header mini, but same pattern any combobox): focus input → type `thunderfury` →
  dropdown opens (expanded=true) → **Escape** (closes, expanded=false) → type one more char
  (`t`) → dropdown reopens (expanded=true) → **ArrowDown** → `aria-activedescendant` stays
  **null**, no option has aria-selected=true → **Enter** navigates to
  `/search?q=thunderfuryt` instead of opening the highlighted record.
- Expected: re-opened dropdown accepts ArrowDown and sets aria-activedescendant/aria-selected;
  Enter opens the selected record. Actual: first ArrowDown after a re-query is a no-op for
  the selection model; Enter submits the raw query string.
- Impact: any keyboard user who peeks (Escape) and refines loses keyboard activation once per
  re-query; Enter "randomly" dumps them to /search.
- Evidence: pre-Enter probe `{exp:true, act:null, val:"thunderfuryt"}` → URL `/search?q=thunderfuryt`.
- Fix hint: after re-rendering options on a new query, reset/rebind the activedescendant index
  (opt-0 selected by default or lazily on first ArrowDown) — the stale-index guard is dropping
  the first move.

### RED-2 — Search-row accessible names still carry raw `#id` (spec bar for this round)
- Seen on: c35d3699. `/search?q=thunderfury` row links computed accname:
  `ITEM Thunderfury, Blessed Blade of the Windseeker #19019`, `SPELL Thunderfury #21992`, etc.
- The `?` glyph is fixed (`.ric` is aria-hidden — confirmed in AX tree), but the
  `.id span` text `#19019` still lands in the accessible name, against this round's
  "no ? glyph / raw #id in the name" bar. Screen readers announce "number 19019" per row.
- Expected: id out of the name (visually hidden from AT or `aria-hidden` on the id span).
- Not counted as RED-1-severity breakage, but it is the named acceptance bar of this build —
  fix before calling a11y polish done.

### YELLOW-1 — "DEPRECATED" duplicated in accessible name
- Seen on: c35d3699. `/search?q=thunderfury` row for item 17802 accname reads
  `ITEM Thunderfury, Blessed Blade of the Windseeker DEPRECATED DEPRECATED`.
- Badge text likely appears both as text node and CSS-generated/aria duplication. Clean to one instance.

### RED-3 — /spells/87 horizontal scroll at 390px
- Seen on: c35d3699, 390x844 emulation. `scrollWidth` 459 vs viewport 390; culprits
  `span.idchip.spell` (right edge 431) and `p.badge.good` (right edge 459) in the
  title row overflow the viewport.
- The impeccable detector reports 0 findings here — this is a detector blind spot; the
  measurement above is real (documentElement.scrollWidth vs clientWidth + element rects).
- Expected: title row wraps/chips shrink; no h-scroll (every other page in scope passes).

### WHITE-1 — Supporting type steps below 1.25× on /spells/87
- crumb 13 → typeline 14.5 → firstline 15 are 1.03–1.12× steps. These are metadata lines,
  not hierarchy levels; the title step (the target of this round's fix) is 1.45×. Noted, no action.

### GREEN — none this round
- No feature ideas worth stealing; the Escape-to-peek + retype flow (RED-1 aside) is good UX.

## Verdict

**REFUSED** — 3 RED (RED-1 combobox Escape+retype selection loss, RED-2 #id still in
search-row accname vs this round's own bar, RED-3 /spells/87 h-scroll at 390), 1 YELLOW,
1 WHITE. Everything else in scope passes: focus rings, breadcrumb separator, list semantics,
JS-off fallback, detector 0/20, regressions green.

All findings observed on deployed sha c35d3699fa326a299bca8b4cba8369b3337b624da7bf5bdf45be3b99bb64d414
(build 1.60.1.71542, key 8974db196b2e67b4609f41ce1a88f552).
