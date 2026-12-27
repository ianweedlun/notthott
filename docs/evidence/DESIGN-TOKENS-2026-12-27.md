# Evidence — House design tokens before-state (2026-12-27)

Companion evidence for `DESIGN-tokens.md` (task `t_9d1adc28`). Records what the 5 best existing surfaces **actually compute and declare today**, before any token-spec change, with `file:line` citations for the classes. All paths below are relative to the repo root.

## Provenance and method (no writes to live site)

- **Base commit:** `2d32b23d9bc584a03f5ce494847d7eac4710d7c7fe273ca4c11f6df05962e267` (`origin/main` at card start; branch `docs/design-tokens` cut at this sha).
- **Server:** built `head/cmd/notthott` from that exact worktree to a scratch binary and ran on `127.0.0.1:19087` (assigned port window `19087`–`19088`; `19088` left free) against PostgreSQL DSN `dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'` with `--icons-dir /home/ian/notthott-icons` (display-only sidecar, outside git). Pre-existing site server on port `19077` was left untouched.
- **Routes sampled (5 pages × 2 viewports = 10 page loads):** `/` (home), `/talents/mage`, `/items`, `/quests/5`, `/whats-new` at `1440×900` and `390×844` (DPR 1). HTTP 200 on all 10.
- **Browser measurement:** headless Chromium via Playwright (`chromium.launch({headless:true})`), waiting `domcontentloaded` + 1200ms; non-loopback requests aborted (only `http://127.0.0.1:19087/*`, `data:`, `blob:` loaded). Computed styles (`getComputedStyle`) were read for every visible element; font sizes/line-heights/families/colors counted on visible elements with direct non-empty text nodes; backgrounds, border colors/widths, radii, box-shadows, paddings, gaps, and vertical margins counted on all visible elements. One `<details>` per page was opened programmatically to inspect drawer body styling; screenshots and raw JSON histograms were written to the agent scratch dir (`~/.hermes/profiles/bender/cache/scratch/t_9d1adc28/`), never into the repo (no Blizzard art in git).
- **Impeccable detector:** `/home/ian/.hermes/profiles/bender/skills/creative/impeccable/scripts/impeccable` (skill v4.13.20), `TMPDIR=/tmp/imp-tmp impeccable detect --json --viewport <WxH> <url>` on all 10 combinations. `impeccable context` was also run once per skill instructions (it reported only `NO_PRODUCT_MD` guidance and `CONTEXT_STALE` `design-md-dead-path` on `DESIGN.md` — informational; no doctor/repair run, per instructions).
- **Token spec validation:** `@google/design.md` CLI **v0.5.0** via `npx -y` (`design-md` skill read directly from `/home/ian/.hermes/profiles/bender/skills/creative/design-md/SKILL.md` because `skill_view("design-md")` returned disabled — file inspected on disk as the CLI suggested).

## 1. Summary of measured pages

| Route | H1 text (at 1440 / 390) | Font sizes computed on text-bearing nodes @1440 (count) | Font sizes @390 | Sub-12px nodes (1440 / 390) | Horizontal overflow (`scrollWidth > innerWidth`) |
|---|---|---|---|---|---|
| `/` | `Don’t search. Ask.` (48px / 36px serif) | 12px (121), 14px (17), 16px (10), 18px (2), 48px (2) | 12px (121), 14px (17), 16px (10), 18px (2), 36px (2) | 0 / 0 | false / false |
| `/talents/mage` | `Mage — Talent Calculator` (24px / 24px) | 12px (2103), 15px (3, `.tc-tree-name`), 18px (2), 14px (2), 24px (1) | same | 0 / 0 | false / false |
| `/items` | `Items` (24px / 24px) | 12px (250), 16px (50), 18px (2), 24px (1) | same | 0 / 0 | false / false |
| `/quests/5` | `Jitters' Growling Gut` (24px / 24px) | 12px (332), 14px (40), 16px (3), 18px (2), 24px (1) | same | 0 / 0 | false / false |
| `/whats-new` | `What's new in Forever` (24px / 24px) | 12px (304), 16px (56), 14px (8), 18px (5), 30px (3, `.wn-stat-num`), 24px (1) | same | 0 / 0 | false / false |

Merged @1440 across the 5 pages: **3,110 of 3,312** text-bearing elements (93.9%) compute at **12px**; next sizes are 16px (119), 14px (67), 18px (13), 24px (4), 15px (3 tree names), 30px (3 stat numbers), 48px (2 home hero elements). Zero text nodes computed below 12px.

## 2. Color tokens in use

### 2.1 Theme definitions (`head/assets/app.css`)

`[data-theme="notthott"]` block in `head/assets/app.css:55-97` (CSS `theme-color` values also confirmed live from `getComputedStyle(document.documentElement)`):

| CSS variable | Hex value | Token role (distilled) | Token file key |
|---|---|---|---|
| `--color-base-100` | `#0d0e11` | Page background | `colors.bg` |
| `--color-base-200` | `#14161a` | Panel / navbar / card / table / filter bar bg | `colors.panel` |
| `--color-base-300` | `#181a1f` | Raised surface 2 (icon tile bg, inset rows) | `colors.panel-2` |
| `--color-base-content` | `#e8e9ec` | Foreground text | `colors.fg` |
| `--color-primary` / `--color-accent` / `--color-success` | `#5eb98a` | Mint — Ask/positive/action | `colors.primary` |
| `--color-primary-content` / `-accent-content` / `-success-content` | `#0d0e11` | Dark text on mint | `colors.on-primary` |
| `--color-secondary` / `--color-info` | `#8fb3e8` | Spell-blue / info | `colors.secondary` |
| `--color-secondary-content` / `-info-content` | `#0d0e11` | Dark text on blue | `colors.on-secondary` |
| `--color-warning` | `#c9a86a` | Amber — partial/miss/warning/conflict | `colors.warning` |
| `--color-warning-content` | `#0d0e11` | Dark text on amber | `colors.on-warning` |
| `--color-error` | `#e06c75` | Error red | `colors.error` |
| `--color-error-content` | `#0d0e11` | Dark text on red | `colors.on-error` |
| `--color-neutral` (`--nt-line`) | `#23262c` | Default border (`border-neutral`) | `colors.line` |
| `--color-neutral-content` | `#b0b6be` | Secondary/footer link text | `colors.neutral-content` |
| `--nt-muted` | `#9aa0a8` | Muted text token floor | `colors.muted` |
| `--nt-dim` | `#8f959e` | Dim floor | `colors.dim` |
| `--nt-line` / `--nt-line2` | `#23262c` / `#2e3239` | Hairline / popover border | `colors.line` / `colors.line-strong` |
| `--nt-tooltip-edge` | `#6b5f4a` | Warm metallic tooltip border | `colors.tooltip-edge` |
| `--nt-q0` … `--nt-q5` | `#9d9d9d`, `#ffffff`, `#1eff00`, `#3d8fe8`, `#b06ae8`, `#ff8000` | Item quality 0–5 | `colors.q0-poor` … `colors.q5-legendary` |

`render.QualityColor(qualityID)` in `head/internal/render/render.go:124-140` returns the exact same 6 hex strings for inline `style="color: …"` (`linkStyle`, `head/internal/render/components.templ:16-20`). Inline custom nav CSS adds two measured text hexes: `#d6d9de` on `.navlink-plain` and `.navmenu > summary` (`head/internal/render/nav.templ:12,16` → `colors.nav-link`) and hover fill `#1c1f26` (`nav.templ:14,21,28`).

### 2.2 Computed text and background colors across the 5 pages @1440

| Computed CSS color (merged count on text nodes) | Where used (class + file:line) | WCAG AA contrast on `#0d0e11` / `#14161a` / `#181a1f` |
|---|---|---|
| `rgb(232, 233, 236)` (`#e8e9ec`, 1261) | `text-base-content` logo/links (`shell.templ:29`, `components.templ:29`), table values (`records.templ:240` `table-sm`) | 15.90 / 14.92 / 14.34:1 |
| `oklab(0.934 … / 0.7)` = `text-base-content/70` (704; effective ~`#a8aaad` on panel) | `breadcrumbs text-xs text-base-content/70` (`records.templ:172`, `layerindex.templ:45`), `rmeta text-xs text-base-content/70` (`records.templ:73`), `h2.text-xs…text-base-content/70` (`records.templ:237`, `home.templ:58`), `prov-drawer` summary (`components.templ:56`) | 8.02 / 7.78 / 7.58:1 (composited) |
| `/85` (666; effective ~`#c8c9cc` on panel) | provenance drawer body `text-base-content/85` (`components.templ:62`) | 10.62 / 10.94 / 10.62:1 |
| `rgb(176, 182, 190)` (`#b0b6be`, 194) | footer links (`footer-flat a` `nav.templ:32` / `footer` `text-base-content/70`) | 9.45 / 8.87 / 8.52:1 |
| `/60` (174; effective ~`#939598` on panel) | `#id` row suffix (`records.templ:100`), provenance field keys (`components.templ:64-75`), `th.text-xs` on `/whats-new` | 6.12 / 6.03 / 5.89:1 (composited — passes 4.5:1) |
| `rgb(200, 205, 212)` (`#c8cdd4`, 69) | `details > summary` default text on whats-new provenance | 12.08 / 11.33 / 10.89:1 |
| `rgb(94, 185, 138)` (`#5eb98a`, 39) | `<em class="italic text-primary">Ask.</em>` (`home.templ:17`), logo `<em class="not-italic text-primary">` (`shell.templ:31`), `mode-pill` (`shell.templ:48`), `link link-primary font-medium` (`whatsnew.templ:173-175`) | 8.07 / 7.57 / 7.28:1 |
| `/75` (36; effective ~`#b4b5b9`) | hero `p.sub` (`home.templ`), `p.rmeta` (`records.templ:83`), tooltip type line `text-base-content/75` (`records.templ:192`) | 9.10 / 8.74 / 8.50:1 (composited) |
| `rgb(255, 255, 255)` (29) and `rgb(61, 143, 232)` `#3d8fe8` (24) | `QualityColor(1)` Common and `QualityColor(3)` Rare inline styles on `RecordLink` (`components.templ:27`; `/items` list `records.templ:95`) | Common 19.30/18.11/17.41:1; Rare 5.78/5.43/5.22:1 |
| `rgb(154, 160, 168)` (`#9aa0a8`, 30) | `.navgroup-h` (`nav.templ:27`) | 7.32 / 6.87 / 6.60:1 |
| `rgb(214, 217, 222)` (`#d6d9de`, 28) | `.navlink-plain` (`nav.templ:16`) | 13.64 / 12.80 / 12.30:1 |
| `/80` (28; effective ~`#bebfc2`) | `h3.text-xs.font-semibold.text-base-content/80` (home intent cards), `p.text-sm.text-base-content/80` summary (`records.templ:229`) | 10.27 / 9.85 / 9.55:1 (composited) |
| Quality `q2 #1eff00`, `q4 #b06ae8`, `q5 #ff8000`, `q0 #9d9d9d` | inline `QualityColor` on item links | all ≥ 5.03:1 on all three surfaces (worst Epic on `panel-2` = 5.03:1) |

**Background fills measured (non-transparent):** `rgb(24, 26, 31)` `#181a1f` (144 — icon tiles `.tt-icon` `components.templ:36`), `rgb(20, 22, 26)` `#14161a` (134 — navbar `shell.templ:27`, result/table panels), `rgba(10, 11, 14, 0.95)` (49 — talent rank bubbles `.talent-rank-text.tcell-bubble`), `rgb(13, 14, 17)` `#0d0e11` (19 — inputs `.input.bg-base-100`), `rgb(16, 18, 22)` `#101216` (15 — talent grid `.tgrid` custom CSS), `oklab(0.218 … / 0.6)` (`bg-base-300/60`, 14 — provenance inner box `components.templ:62`), `rgb(201, 168, 106)` (9 — `badge-warning` fill), `rgb(94, 185, 138)` (2 — `bf-btn btn-primary` fill).

**On-accent contrast (verified):** `#0d0e11` text on mint = **8.07:1**, on amber = **8.54:1**, on spell-blue = **8.99:1**, on error red = **6.04:1**. White on those same fills = **2.39 / 2.26 / 2.15 / 3.20:1** (all fail AA for normal text — daisyUI `--color-*-content: #0d0e11` prevents this automatically when using `btn-primary` / `badge-warning`).

## 3. Typography in use (12px floor + locked hero)

Font-family stacks (`getComputedStyle` over text nodes @1440):
- `--font-sans` stack (`-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, ...`) — 2,152 nodes (~65%).
- `ui-monospace` stacks (`--font-mono` `ui-monospace, SFMono-Regular, Menlo, ...` plus `ui-monospace, Menlo, monospace` on `.tc-tree-pts`) — 1,167 nodes (~35%, driven by mono IDs, eyebrows, trace chips).
- `Georgia, "Times New Roman", serif` — **2 nodes** (only the home hero `h1.hero-h` and its inline child), `.hero-h` rule at `head/assets/app.css:100-103`.

| Element / role | Class string and file:line | Computed font-size | Computed line-height | Weight / tracking | Color |
|---|---|---|---|---|---|
| Home hero h1 (**LOCKED**) | `hero-h text-4xl sm:text-5xl font-normal tracking-tight text-center` — `head/internal/surfaces/home/home.templ:16`; `<em class="italic text-primary">Ask.</em>` at `home.templ:17`; `.hero-h` CSS `assets/app.css:100-103` | 48px @1440 (`sm:text-5xl`); 36px @390 (`text-4xl`) | 48px (48px case, ratio 1) | 400; `-0.02em` from `.hero-h` (overrides `tracking-tight`) | `#e8e9ec`; `em` `#5eb98a` italic |
| Page / record h1 | `text-2xl font-semibold tracking-tight` — `records.templ:29,228`, `layerindex.templ:51`, `talents.templ:183`, `whatsnew.templ:168` | 24px | 32px | 600, `tracking-tight` (`-0.025em`) | `#e8e9ec` |
| Tooltip hero h1 (item) | `text-lg font-semibold leading-snug` — `records.templ:187,189` | 18px | 24.75px (`leading-snug` 1.375) | 600 | quality hex inline or `text-base-content` |
| Section h2 | `text-lg font-semibold` — `whatsnew.templ:223,262,272`; `layerindex.templ:19` (not-found h2) | 18px | 28px | 600 | `#e8e9ec` |
| Talent panel h2 | `text-sm font-semibold` — `talents.templ` planner header | 14px | 20px | 600 | `#e8e9ec` |
| Talent tree name h2 | `.tc-tree-name` (custom CSS) — `talents.templ` tree style | 15px | 18.75px | 600 | `#e8e9ec` |
| Subsection h3 | `text-base font-semibold` — `whatsnew.templ:83,122`; `text-sm font-medium text-base-content` on `/quests/5` | 16px (or 14px) | 24px (or 20px) | 600 (or 500) | `#e8e9ec` |
| Eyebrow h2 | `text-xs font-mono uppercase tracking-wider text-base-content/70` — `home.templ:58` (`kinds-h`), `records.templ:237` | 12px | 16px | 400, `0.05em` (`tracking-wider`), uppercase | `base-content/70` (~8:1 on bg) |
| Nav link / summary | `.navlink-plain` (`nav.templ:16`), `.navmenu > summary` (`nav.templ:12`) | 12px | 15.6px (`line-height: 1.3`) | 400 | `#d6d9de` |
| Buttons (`btn-xs` + `text-xs`) | `mode-pill btn btn-xs btn-ghost font-mono text-xs text-primary` (`shell.templ:48`), `bf-btn btn btn-xs btn-primary text-xs` (`records.templ:67`), `btn btn-xs btn-outline border-neutral text-xs` (`records.templ:118`) | 12px | 16px (`--text-xs--line-height`) | 400 (mono on mode pill) | `text-primary` or `#e8e9ec` or `#0d0e11` on primary fill |
| Badges | `badge badge-xs badge-outline font-mono text-xs shrink-0` (`records.templ:93`), `badge badge-sm badge-warning font-mono text-xs` (`components.templ:59`) | 12px (explicit `text-xs`) | 16px | 400 mono | `fg` (outline) / `#0d0e11` on amber fill |
| Filter inputs / selects | `input input-xs input-bordered ... text-xs` (`records.templ:62`, `shell.templ:35`), `select select-xs select-bordered ... text-xs` (`records.templ:42`) | 12px | 16px | 400 | `#e8e9ec` on `#0d0e11` |
| Omnibar input | `input input-ghost w-full bg-transparent focus:outline-none text-base` (`home.templ` inside `form.omni` at `home.templ:24`) | 16px | 24px | 400 | `#e8e9ec` |
| Table header / cell | `tr class="text-xs text-base-content/70"` `th` (`records.templ:240-241`); `td class="text-sm tabular-nums"` / default `td` (`records.templ:239-243`); `th class="text-xs"` on `/whats-new` | `th` 12px; `td` 14px (`text-sm`) or 12px | 16px / 20px | 400 (`th` font-medium 500 per `table-sm` / `th` classes) | `base-content/70` (or `/60` on whats-new) / `#e8e9ec` |
| Record links | `link link-hover font-medium` — `components.templ:27` (`RecordLink`) | **inherits container**: 16px on `/items` `.results` rows, 14px inside `td.text-sm` on `/quests/5` | inherits | 500 (`font-medium`) | quality hex inline, or `text-base-content` (`components.templ:29`) |
| Stat number | `.wn-stat-num` custom CSS (`head/internal/surfaces/whatsnew/whatsnew.templ:17`, rendered at `whatsnew.templ:203`) | 30px | 34.5px (`1.15`) | 700, `tabular-nums`, `-0.02em` | `#e8e9ec` |
| Footer | `footer footer-center border-t border-neutral mt-14 py-6 px-4 text-xs text-base-content/70` — `head/internal/render/shell.templ:83` | 12px | 16px (`footer-flat a` `line-height:1.4` = 16.8px at `nav.templ:32`) | 400 | `base-content/70` |

**12px floor enforcement in code (why 11px note in `DESIGN.md:64` is stale):**
- `head/internal/render/render_typography_test.go:11-12,20-21,58-59` (`TestSharedChromeTypographyFloor`) asserts shell and provenance drawer reject `text-[11px]` and carry `text-xs` on `mode-pill` and `.build-chip`.
- `head/internal/render/nav_test.go:90-92` rejects `text-[11px]` and `font-size:11px` in shell markup; `head/internal/render/nav.templ:13` states the "12px computed floor" comment and sets explicit `font-size: 12px` inline on nav links (e.g. `nav_templ.go:225` / `nav.templ`).
- `head/internal/surfaces/layerindex/trainer_typography_test.go:87-88,187-188` fails if `<main>` contains `text-[11px]`.
- Live measurement confirms: **0 sub-12px computed font sizes on any of the 5 pages at 1440 or 390.**

## 4. Spacing, layout rhythm, and widths

| Context | Measured computed spacing (1440) | Class / CSS + file:line |
|---|---|---|
| Main container | padding `32px 24px` @1440 (`32px 16px` @390); max-width 1152px (`max-w-6xl`), centered | `main.flex-1.w-full.max-w-6xl.mx-auto.px-4.sm:px-6.py-8` — `head/internal/render/shell.templ:82` |
| Navbar | padding `8px 16px`, `min-height: 0`, `1px 0 0 0` bottom border `#23262c`; inner flex `gap: 12px` (`gap-3`), `flex-wrap` | `nav.navbar.bg-base-200.border-b.border-neutral.px-4.py-2.min-h-0` — `shell.templ:27-28` |
| Footer | margin-top `56px` (`mt-14`), padding `24px 16px` (`py-6 px-4`), `1px` top border `line` | `shell.templ:83` |
| Browse filter form | padding `16px` (`p-4`), `gap: 12px` (`gap-3`), `flex-wrap items-end` | `form.bfilters.flex.flex-wrap.items-end.gap-3.p-4...` — `records.templ:31` (also `layerindex.templ:64`); on `/whats-new` custom `.wn-bfilters{gap:12px;padding:12px 16px}` `whatsnew.templ:37` |
| Home intent / kind cards | `intent-card` padding `12px` (`p-3`), flex col `gap: 4px` (`gap-1`); `kindcard` padding `16px` (`p-4`) | `home.templ:73` and `home.templ:90` |
| Item result list rows (`/items`) | `<li>` padding `10px 16px` (`py-2.5 px-4`), flex `gap: 12px` (`gap-3`); `ul.results` vertical `divide-y` hairlines; block `space-y-4` / `space-y-5` (`16px`/`20px` vertical rhythm) | `ul.results.divide-y...` `records.templ:89`, `<li class="px-4 py-2.5 flex items-center gap-3 ...">` `records.templ:91`; wrapper `space-y-5` `records.templ:22` |
| Record detail sections | outer wrapper `space-y-6` (24px), field section `space-y-2` (8px between eyebrow and table box) | `records.templ:171,236` |
| Table cells (`th`, `td`) | padding `8px 12px` (row-gap horizontal `8px`) | measured on `.table.table-sm` cells (`records.templ:239`, `whatsnew.templ:228`) |
| Breadcrumbs | font 12px, margin-bottom `24px` (`mb-6` computed `0/24` marginTB, 9 occurrences across pages); nav/footer secondary `mt-2` (8px) / `mb-2` (8px) | `div.breadcrumbs.text-xs.text-base-content/70` — `records.templ:172`, `talents.templ:175`, `whatsnew.templ:160` |
| Provenance inner box | margin-top `8px` (`mt-2`), padding `10px` (`p-2.5`), `space-y-1.5` (6px), flex meta row `gap-x-4` (16px) `gap-y-1` (4px) | `components.templ:62-63` |
| Nav menus / popovers | `.navdrop` padding `10px`, offset `top: calc(100% + 6px)`, `max-width: 340px` (wide `min(720px, 92vw)`); `.build-chip` `.drawer-inner` width `w-72` (288px), margin-top `8px`, padding `12px`, `space-y-1` (4px) | `nav.templ:19-20`; `shell.templ:61` |
| Nav custom item padding (4px-grid exception) | summary `5px 8px` min-height `28px`; plain link `5px 6px` min-height `28px`; class row `6px 8px` min-height `32px` gap `10px`; row link `5px 8px` min-height `30px` gap `9px`; footer links `2px 0` | `head/internal/render/nav.templ:12,16,21,28,32` |
| Margin / gap histograms (merged @1440) | top gaps `margin-top` most frequent after dividers: `8px` (34), `12px` (`space-y-3`/`mt-3`, 17), `16px` (on lists), `20px` (12), `40px` (`mt-10`, home sections), `56px` (`mt-14`, footer, 5). `gap` most frequent: `8px` (113), `9px` (110, nav rows), `6px` (104), `4px` (100), `10px` (97), `12px` (78) | histograms across all visible elements (see section 2–4 notes) |

## 5. Radius, border, and elevation conventions (measured)

### 5.1 Theme shape/elevation variables (`head/assets/app.css:77-85`)

`--radius-selector: 0.5rem` (8px), `--radius-field: 999px`, `--radius-box: 12px`, `--size-selector: 0.25rem`, `--size-field: 0.25rem`, `--border: 1px`, `--depth: 0`, `--noise: 0`.

### 5.2 Computed border-radius histogram (merged across 5 pages @1440)

- `4px` (228 elements): `rounded` provenance inner box (`components.templ:62`), `.tt-icon` icon tiles (`components.templ:36`), `.wn-icon-img`, `.tcell-bubble`, `.tc-tree-pts`.
- `8px` (174): `.badge` (`badge-xs`/`badge-sm` all 8px via `--radius-selector`), `.navmenu > summary` and `.navclass-row` (`nav.templ:12,21`).
- `6px` (169): `.navlink-plain` and `.navrow-link` (`nav.templ:16,28` — custom CSS `border-radius: 6px`).
- `999px` (87): `.btn` (all variants), `.input`, `.select` (via `--radius-field: 999px`).
- `12px` (62): `.card` (`intent-card`/`kindcard` `home.templ:73,90` via `.card { border-radius: var(--radius-box) }`), `.table` (`table` `records.templ:239`, `whatsnew.templ:228` via `.table` CSS), `.navdrop` (`nav.templ:19` custom CSS), `.wn-bfilters` (`whatsnew.templ:37` custom CSS).
- `2147483647px` (serialized by Chromium as `3.35544e+07px`, 5): `rounded-full` omnibar form (`home.templ:24`) and example chips (`.ex.btn.rounded-full`).
- `5px` (3): `.tc-tree-ico` icon image (custom CSS).

### 5.3 Measured build gotcha — `rounded-box` and `rounded-md` are NOT compiled utilities

- `grep -c 'rounded-box' head/static/app.css` returns **0**; `grep -o '\.rounded[^{]*{[^}]*}' head/static/app.css` returns only `.rounded{border-radius:.25rem}` and `.rounded-full{...}`. `assets/app.css` imports daisyUI `base/` and `components/` CSS files (`head/assets/app.css:1-33`) and does not import daisyUI's utility layer where `rounded-box` lives.
- Consequence observed live:
  - `<div class="bfilters ... rounded-box bg-base-200 ...">` (`records.templ:31`) computed `border-top-left-radius: 0px` on `/items` (and `border-radius: 0px` all corners).
  - `<div class="drawer-inner ... rounded-box ...">` (`shell.templ:61`) and `<ul class="results ... rounded-box ...">` (`records.templ:89`) and `<div class="overflow-x-auto rounded-box ...">` (`records.templ:238`, `whatsnew.templ:227`) all computed `border-radius: 0px` — the inner `<table class="table table-sm">` alone had the 12px radius from daisyUI `.table`.
  - Bare `rounded-md` in templates (3 occurrences, e.g. `internal/surfaces/ask/ask.templ:57`) is not in `static/app.css`; each of those 3 templates compensates with inline `style="...border-radius:6px..."`.
- This is recorded as measured before-state evidence (not fixed here — templates and CSS are outside the allowlist), and `DESIGN-tokens.md` instructs future cards how to achieve the intended 12px/6px radii explicitly.

### 5.4 Borders and shadows

**Borders:** overwhelmingly `1px solid` (456 full-border elements + 555 `1px` top-only + 145 bottom-only @1440). Border colors by count:
- `border-neutral` / `border-neutral/60` — `#23262c` (250 solid) plus alpha-60 `neutral` (`oklab(0.268 … / 0.6)`, 547 — `divide-y divide-neutral` on `/items` and `border-t border-neutral/60` separators in `components.templ:78`).
- `#2e3239` (`line-strong`, 95) — `.navdrop` and `.tcell-drawer` custom borders (`nav.templ:19`).
- `fg` full-opacity (120) — daisyUI `.badge-outline` default border (`border-color: currentColor` in daisyUI badge CSS) and `.badge-outline` chips.
- `border-primary/40` (`oklab(... / 0.4)`, 2 — home `.ex.q` question chips), `border-warning` `#c9a86a` (5 — `badge-warning`), `1px` width default (`--border: 1px`); `kbd` uses `1px 1px 2px 1px` with 2px bottom edge; talent cells use `2px` borders around icons (`img.talent-icon`); `border-l-2 border-warning/50` (2px left) appears on warning note callouts.

**Box-shadows (all non-zero shadows carry positive Y offset; zero chromatic halos):**
- `.navdrop` — `rgba(0,0,0,0.45) 0px 12px 28px 0px` (`nav.templ:19`; disappears on `<768px` via media query at `nav.templ:34` region, observed 15 navdrop instances @1440 and 0 visible @390 closed state).
- `.tcell-drawer` — `rgba(0,0,0,0.5) 0px 12px 32px 0px` (49 talent cell bubbles/drawers on `/talents/mage`).
- `.drawer-inner` `shadow-lg` (`shell.templ:61`) — Tailwind `shadow-lg` multi-layer stack ending `rgba(0,0,0,0.1) 0px 10px 15px -3px, rgba(0,0,0,0.1) 0px 4px 6px -4px`.
- `.btn-primary` — daisyUI subtle inset/button shadow (`oklch(1 0 0 / 0) ...`, effectively flat with `--depth: 0` / button inset hairlines).
- Inputs / most `.btn` — daisyUI zero-alpha base shadow strings (`oklch(0 0 0 / 0) 0px 0px 0px 0px inset`) — visually `none`.

## 6. Component conventions measured (badge / btn / input / drawer / table / card / link)

| Pattern | Exact classes + file:line | Measured computed values @1440 |
|---|---|---|
| Outline ID/kind badge | `badge badge-xs badge-outline font-mono text-xs shrink-0` — `records.templ:93` (on `/items` rendered `ITEM`/`QUEST` kind text; `badge-sm badge-outline font-mono` on `/quests/5` — `badge` also used in home `mode-pill.badge.badge-outline`) | font 12px, line-height 16px, padding `0px 7px` (`badge-xs`) or `0px 9px` (`badge-sm`), radius `8px`, border `1px` (outline currentColor/`fg`), bg transparent |
| Warning/conflict badge | `badge badge-sm badge-warning font-mono text-xs` — `head/internal/render/components.templ:59` | bg `#c9a86a`, text `#0d0e11` (contrast 8.54:1), border `1px #c9a86a`, radius `8px`, font 12px mono |
| Primary filter button | `bf-btn btn btn-xs btn-primary text-xs` — `records.templ:67`, `whatsnew.templ:193` (note `layerindex.templ:95` omits `text-xs` but `btn-xs` still computed 12px) | bg `#5eb98a`, text `#0d0e11`, radius `999px`, padding `0px 8px`, font 12px |
| Outline button / build chip / pager | `build-chip btn btn-xs btn-outline border-neutral font-mono text-xs` (`shell.templ:60`), `btn btn-xs btn-outline border-neutral text-xs` (`records.templ:118`) | bg transparent, text `fg`, border `1px solid #23262c` (`border-neutral`), radius `999px`, padding `0px 8px`, font 12px |
| Ghost accent / example chips | `mode-pill btn btn-xs btn-ghost font-mono text-xs text-primary` (`shell.templ:48`); home examples `ex btn btn-xs btn-ghost border border-neutral rounded-full text-xs` and `ex q btn btn-xs btn-ghost border border-primary/40 text-primary rounded-full text-xs` (`home.templ` examples block) | radius `999px` (and `rounded-full`), bg transparent, padding `0px 8px`, text `#5eb98a` (accent) or `fg` |
| Filter input / select | `input input-xs input-bordered bg-base-100 border-neutral w-44 text-base-content text-xs` (`records.templ:62`), `select select-xs select-bordered bg-base-100 border-neutral text-base-content text-xs` (`records.templ:42`) | bg `#0d0e11`, text `#e8e9ec`, border `1px solid #23262c`, radius `999px`, input padding `0px 12px`, select padding `0px 28px 0px 12px`, font 12px |
| Omnibar form + input | form `omni flex items-center gap-2 rounded-full bg-base-200 border border-neutral px-4 py-2` (`home.templ:24`); inner `input input-ghost ... text-base` | form bg `#14161a`, radius `rounded-full` (fully pill), padding `8px 16px`, `gap: 8px`; inner input transparent bg, 16px font, `focus:outline-none` (contained inside pill border) |
| Card links (home) | `intent-card card bg-base-200 border border-neutral hover:border-primary/50 transition-colors p-3 no-underline flex flex-col gap-1` (`home.templ:73`), `kindcard card bg-base-200 border border-neutral hover:border-primary/50 transition-colors p-4 no-underline` (`home.templ:90`) | `.card` radius `12px`, bg `#14161a`, `1px` border, `transition-colors` `0.15s cubic-bezier(0.4,0,0.2,1)`, hover border `primary/50` |
| Result list rows (`/items`) | `ul class="results divide-y divide-neutral rounded-box bg-base-200 border border-neutral"` + `<li class="px-4 py-2.5 flex items-center gap-3 hover:bg-base-300/40 transition-colors">` (`records.templ:89-91`) + `@render.IconTile` (`components.templ:34-40`, `w-6 h-6` 24px icon tile, `rounded` 4px, `border-neutral`, `bg-base-300`) + kind `badge` + `RecordLink` (`records.templ:95`) + `#id` mono `text-xs text-base-content/60 tabular-nums` (`records.templ:100`) | row padding `10px 16px`, icon 24×24px, link font 16px (inherited) in quality color, badge 12px, row `#id` 12px mono muted; outer `ul` radius `0px` (bare `rounded-box`, see §5.3) |
| Data tables (record fields, whats-new) | wrapper `overflow-x-auto rounded-box bg-base-200 border border-neutral` (`records.templ:238`, `whatsnew.templ:227`) + `table table-sm` (`records.templ:239`, `whatsnew.templ:228`); `th` `w-40` etc. (`records.templ:241`), `td` `text-sm tabular-nums` (`records.templ` field values) / `text-xs` | `table` radius `12px` (from `.table` CSS, visually bounded by `0px`-radius outer wrapper unless border hides corners — measured inner corners 12px), cell padding `8px 12px`, header 12px `base-content/70` (or `/60` on whats-new), values 14px or 12px, borders `1px` horizontal `neutral` hairlines via `table` rules |
| Tooltip hero card (item/spell record — not on `/quests/5`) | `tooltip-hero max-w-sm w-full rounded bg-base-200 border border-[#6b5f4a] p-4 space-y-2 shadow-md` — `records.templ:182`; h1 `text-lg font-semibold leading-snug` quality inline (`records.templ:187`); type line `text-xs text-base-content/75` (`records.templ:192`) | code-declared: `rounded` = 4px radius, `max-w-sm` = 384px width, `bg-base-200` `#14161a`, `border-[#6b5f4a]` 1px warm edge, `p-4` 16px, `shadow-md`; note `DESIGN.md:43` prose still describes older 320px width — current Go template uses `max-w-sm` |
| Provenance drawer (per field) | `<details class="prov-drawer text-xs">` (`components.templ:55`), summary `cursor-pointer select-none inline-flex items-center gap-1.5 text-base-content/70 hover:text-base-content font-mono text-xs` (`components.templ:56`), body `mt-2 p-2.5 rounded bg-base-300/60 border border-neutral space-y-1.5 font-mono text-xs text-base-content/85` (`components.templ:62`) | closed by default in HTML; opened for measurement → summary 12px mono, body 12px mono `#c8c9cc` (`/85`), bg `base-300/60`, border `1px #23262c`, radius `4px`, padding `10px` |
| Build drawer / nav dropdowns | summary `build-chip btn btn-xs btn-outline border-neutral font-mono text-xs` + panel `drawer-inner absolute right-0 mt-2 w-72 rounded-box bg-base-200 border border-neutral p-3 shadow-lg z-50 text-xs space-y-1` (`shell.templ:60-61`); nav `.navdrop` custom CSS (`nav.templ:19-20`) | build panel 288px wide (`w-72`), padding `12px`, font 12px, `shadow-lg`, measured outer radius `0px` (bare `rounded-box`); `.navdrop` `#14161a` bg, `1px solid #2e3239`, radius `12px`, padding `10px`, shadow `0 12px 28px rgba(0,0,0,0.45)`; @390 nav CSS makes `.navdrop` static `width:100%` with `box-shadow: none` (`nav.templ:34` media block) |
| Breadcrumbs & section links | `div.breadcrumbs.text-xs.text-base-content/70` (`records.templ:23,172`, `whatsnew.templ:160`), `link link-primary font-medium` (`whatsnew.templ:173-175`) | 12px muted links with chevron separators; jump links mint `#5eb98a` 12px (8.07:1 on bg) |

**Focus states measured:** focusing `.input` in nav gave `outline: 2px solid rgb(232, 233, 236)` (`#e8e9ec`), `outline-offset: 2px` (daisyUI `.input` focus rule); nav links/summaries declare `:focus-visible { outline: 2px solid #5eb98a; outline-offset: 2px }` (`head/internal/render/nav.templ:15`).

## 7. Impeccable detector baseline on the 5 pages

Commands: `impeccable detect --json --viewport 1440x900 http://127.0.0.1:19087<route>` and `--viewport 390x844`. Every invocation exited with findings array only (`0` error-severity findings everywhere):

| Route | @1440×900 findings (rule: severity — count) | @390×844 findings |
|---|---|---|
| `/` | `italic-serif-display` **warning** ×1 (`h1.hero-h.text-4xl`, `italic serif h1 (georgia) at 48px "Don’t search. Ask."`); `straggler` advisory ×1 (`p.disclaimer.leading-relaxed` `"Inc."` orphan) | `straggler` advisory ×1 (`p.sub.text-center` `"source."` orphan) |
| `/talents/mage` | `straggler` advisory ×1 (`p.disclaimer` `"Inc."`) | none (0 findings) |
| `/items` | `straggler` advisory ×1 (`p.disclaimer` `"Inc."`) | `straggler` advisory ×1 (`div.wrap-wide.space-y-5 > p.rmeta.text-xs` `"filters."` orphan) |
| `/quests/5` | `straggler` advisory ×1 (`p.disclaimer` `"Inc."`) | none (0 findings) |
| `/whats-new` | `straggler` advisory ×1 (`p.disclaimer` `"Inc."`) | `straggler` advisory ×1 (`#buffs-nerfs > p.wn-muted.wn-measure` `"winners."` orphan) |

Interpretation for tokens:
- `italic-serif-display` on `.hero-h` is an **owner-locked brief exception** (`impeccable` skill: "The brief wins. Honor pinned aesthetics… even when they conflict with a saturated-pattern warning"). It is documented in `DESIGN-tokens.md` as the single intentional serif/italic token (`display-hero`), and future cards must not chase that warning.
- `straggler` findings are all `advisory: true` (one-word last lines on footer disclaimer and meta prose). Tokens do not introduce any new anti-pattern triggers, contrast findings, glow findings, or sub-12px type.

## 8. Spec lint/export and post-change verification

- **Spec file:** `DESIGN-tokens.md` (repo root — Google DESIGN.md `version: alpha` YAML front matter + canonical 10 sections in order + trailing verification appendix).
- **`npx -y @google/design.md lint --format json DESIGN-tokens.md`** → exit **0**, JSON summary `{"errors": 0, "warnings": 0, "infos": 1}` — sole info is `token-summary`: "Design system defines 25 colors, 12 typography scales, 5 rounding levels, 8 spacing tokens, 1 motion token, 30 components." No `contrast-ratio`, `broken-ref`, `orphaned-tokens`, `missing-primary`, `missing-typography`, or `section-order` findings (all 25 color tokens are referenced by component entries; border-only hexes use labeled swatch entries and prose tells builders to apply via `border-color`).
- **`export` runs** (executed to scratch ONLY — not written into the repo, because card allowlist admits `.md` files only and task step 3 says "Wire nothing"):
  - `--format json-tailwind` → exit 0, 5,161 bytes, sha256 `8f1b457e676f82ccbf92879fcb5831fac49eb9deab4f1c28bbfdb93910bd20fd`
  - `--format css-tailwind` → exit 0, 3,783 bytes, sha256 `9b23905066f8834793a56184c34ca4d5c2e7954783b55f2607bd18fbc5ea104a` (`@theme { --color-primary: #5eb98a; ... }`)
  - `--format dtcg` → exit 0, 11,407 bytes, sha256 `601e9763969008dd7bed9c326cc43d090fe63f89373edd78437dd6293479088b`
  - `--format css-vars` → exit 0, 1,018 bytes, sha256 `20c7ec04d8a04b15c3d10873dc77859c9f699dfc93ea711073286bbc9189f3ab`
- **Allowlist / hero lock verification:**
  - Files changed in candidate commit: only NEW `DESIGN-tokens.md`, NEW `docs/evidence/DESIGN-TOKENS-2026-12-27.md`, and `DESIGN.md` (+1 appended pointer line, lines 1–93 byte-identical to `origin/main:DESIGN.md`). Zero changes to `.go`, `.templ`, `*_templ.go`, `assets/`, `static/`, `tests`, or `toolkit/`.
  - `head/internal/surfaces/home/home.templ:16-17` (`.hero-h` and `Ask.` markup) and `head/assets/app.css:100-103` (`.hero-h` rule) are untouched (`git diff origin/main` empty on both).
- **Go test gate:** `go test ./...` from `head/` module root on the candidate tree → exit **0** (48 packages `ok`). Full test log kept in scratch `gotest.log`.

## Not verified / out of scope

- No templates, CSS, components, or daisyUI theme variables were wired or altered; the `rounded-box` `0px` corner gap and `.hero-h` Impeccable warning are documented as before-state facts only.
- Hover/focus popover states were not opened exhaustively beyond `.input` focus and static computed checks; interactive tooltip hover cards (client JS hover behavior) were not opened during measurement.
- Exports were validated to scratch files rather than committed JSON/CSS artifacts (allowlist + "wire nothing").
