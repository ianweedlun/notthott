---
version: alpha
name: Notthott House Tokens
description: Provenance-first WoW reference UI — dark Linear/Stripe-grade restraint, mint/amber/spell-blue semantics, AA-safe WoW quality colors, and a hard 12px type floor.
colors:
  primary: "#5eb98a"
  on-primary: "#0d0e11"
  secondary: "#8fb3e8"
  on-secondary: "#0d0e11"
  warning: "#c9a86a"
  on-warning: "#0d0e11"
  error: "#e06c75"
  on-error: "#0d0e11"
  bg: "#0d0e11"
  panel: "#14161a"
  panel-2: "#181a1f"
  fg: "#e8e9ec"
  line: "#23262c"
  line-strong: "#2e3239"
  muted: "#9aa0a8"
  dim: "#8f959e"
  neutral-content: "#b0b6be"
  nav-link: "#d6d9de"
  tooltip-edge: "#6b5f4a"
  q0-poor: "#9d9d9d"
  q1-common: "#ffffff"
  q2-uncommon: "#1eff00"
  q3-rare: "#3d8fe8"
  q4-epic: "#b06ae8"
  q5-legendary: "#ff8000"
typography:
  display-hero:
    fontFamily: 'Georgia, "Times New Roman", serif'
    fontSize: 48px
    fontWeight: 400
    lineHeight: 48px
    letterSpacing: "-0.02em"
  headline-page:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", "Noto Sans", Arial, sans-serif'
    fontSize: 24px
    fontWeight: 600
    lineHeight: 32px
    letterSpacing: "-0.025em"
  title-tooltip:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", "Noto Sans", Arial, sans-serif'
    fontSize: 18px
    fontWeight: 600
    lineHeight: 24.75px
  title-section:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", "Noto Sans", Arial, sans-serif'
    fontSize: 18px
    fontWeight: 600
    lineHeight: 28px
  title-subsection:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", "Noto Sans", Arial, sans-serif'
    fontSize: 16px
    fontWeight: 600
    lineHeight: 24px
  body:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", "Noto Sans", Arial, sans-serif'
    fontSize: 16px
    fontWeight: 400
    lineHeight: 24px
  body-sm:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", "Noto Sans", Arial, sans-serif'
    fontSize: 14px
    fontWeight: 400
    lineHeight: 20px
  label-md:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", "Noto Sans", Arial, sans-serif'
    fontSize: 14px
    fontWeight: 600
    lineHeight: 20px
  label:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", "Noto Sans", Arial, sans-serif'
    fontSize: 12px
    fontWeight: 400
    lineHeight: 16px
  label-mono:
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace'
    fontSize: 12px
    fontWeight: 400
    lineHeight: 16px
  label-eyebrow:
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace'
    fontSize: 12px
    fontWeight: 400
    lineHeight: 16px
    letterSpacing: "0.05em"
  stat-number:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", "Noto Sans", Arial, sans-serif'
    fontSize: 30px
    fontWeight: 700
    lineHeight: 1.15
    letterSpacing: "-0.02em"
rounded:
  sm: 4px
  md: 6px
  lg: 8px
  xl: 12px
  full: 999px
spacing:
  xs: 4px
  sm: 8px
  md: 12px
  lg: 16px
  xl: 24px
  2xl: 32px
  3xl: 40px
  4xl: 56px
motion:
  fast-colors:
    duration: "150ms"
    delay: "0ms"
    timingFunction: "cubic-bezier(0.4, 0, 0.2, 1)"
components:
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.on-primary}"
    rounded: "{rounded.full}"
    padding: "{spacing.sm}"
    typography: "{typography.label}"
  button-outline:
    backgroundColor: "{colors.bg}"
    textColor: "{colors.fg}"
    rounded: "{rounded.full}"
    padding: "{spacing.sm}"
    typography: "{typography.label}"
  button-ghost-accent:
    backgroundColor: "{colors.bg}"
    textColor: "{colors.primary}"
    rounded: "{rounded.full}"
    padding: "{spacing.sm}"
    typography: "{typography.label-mono}"
  badge-outline:
    backgroundColor: "{colors.bg}"
    textColor: "{colors.fg}"
    rounded: "{rounded.lg}"
    padding: "{spacing.xs}"
    typography: "{typography.label-mono}"
  badge-warning:
    backgroundColor: "{colors.warning}"
    textColor: "{colors.on-warning}"
    rounded: "{rounded.lg}"
    padding: "{spacing.xs}"
    typography: "{typography.label-mono}"
  badge-info:
    backgroundColor: "{colors.secondary}"
    textColor: "{colors.on-secondary}"
    rounded: "{rounded.lg}"
    padding: "{spacing.xs}"
    typography: "{typography.label-mono}"
  badge-error:
    backgroundColor: "{colors.error}"
    textColor: "{colors.on-error}"
    rounded: "{rounded.lg}"
    padding: "{spacing.xs}"
    typography: "{typography.label-mono}"
  input-filter:
    backgroundColor: "{colors.bg}"
    textColor: "{colors.fg}"
    rounded: "{rounded.full}"
    padding: "{spacing.md}"
    typography: "{typography.label}"
  input-omnibar:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.full}"
    padding: "{spacing.md}"
    typography: "{typography.body}"
  card-panel:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.xl}"
    padding: "{spacing.lg}"
    typography: "{typography.body}"
  panel-filter:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.xl}"
    padding: "{spacing.lg}"
    typography: "{typography.label}"
  panel-inset:
    backgroundColor: "{colors.panel-2}"
    textColor: "{colors.fg}"
    rounded: "{rounded.sm}"
    padding: "{spacing.md}"
    typography: "{typography.label-mono}"
  drawer-dropdown:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.xl}"
    padding: "{spacing.md}"
    typography: "{typography.label}"
  nav-item:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.nav-link}"
    rounded: "{rounded.md}"
    padding: "{spacing.sm}"
    typography: "{typography.label}"
  nav-footer-link:
    backgroundColor: "{colors.bg}"
    textColor: "{colors.neutral-content}"
    rounded: "{rounded.sm}"
    padding: "{spacing.xs}"
    typography: "{typography.label}"
  table-surface:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.xl}"
    padding: "{spacing.md}"
    typography: "{typography.label}"
  link-record:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.sm}"
    padding: "{spacing.xs}"
    typography: "{typography.body-sm}"
  link-accent:
    backgroundColor: "{colors.bg}"
    textColor: "{colors.primary}"
    rounded: "{rounded.sm}"
    padding: "{spacing.xs}"
    typography: "{typography.label}"
  link-spell:
    backgroundColor: "{colors.bg}"
    textColor: "{colors.secondary}"
    rounded: "{rounded.sm}"
    padding: "{spacing.xs}"
    typography: "{typography.label}"
  provenance-summary:
    backgroundColor: "{colors.bg}"
    textColor: "{colors.muted}"
    rounded: "{rounded.sm}"
    padding: "{spacing.xs}"
    typography: "{typography.label-mono}"
  meta-dim:
    backgroundColor: "{colors.panel-2}"
    textColor: "{colors.dim}"
    rounded: "{rounded.sm}"
    padding: "{spacing.xs}"
    typography: "{typography.label}"
  quality-poor:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.q0-poor}"
    rounded: "{rounded.sm}"
    typography: "{typography.label}"
  quality-common:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.q1-common}"
    rounded: "{rounded.sm}"
    typography: "{typography.label}"
  quality-uncommon:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.q2-uncommon}"
    rounded: "{rounded.sm}"
    typography: "{typography.label}"
  quality-rare:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.q3-rare}"
    rounded: "{rounded.sm}"
    typography: "{typography.label}"
  quality-epic:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.q4-epic}"
    rounded: "{rounded.sm}"
    typography: "{typography.label}"
  quality-legendary:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.q5-legendary}"
    rounded: "{rounded.sm}"
    typography: "{typography.label}"
  border-swatch:
    backgroundColor: "{colors.line}"
    textColor: "{colors.fg}"
    rounded: "{rounded.sm}"
    typography: "{typography.label}"
  border-swatch-strong:
    backgroundColor: "{colors.line-strong}"
    textColor: "{colors.fg}"
    rounded: "{rounded.sm}"
    typography: "{typography.label}"
  tooltip-border-swatch:
    backgroundColor: "{colors.tooltip-edge}"
    textColor: "{colors.q1-common}"
    rounded: "{rounded.sm}"
    typography: "{typography.label}"
---

## Overview

Notthott is a provenance-first WoW reference. Its visual register is calm, dark, Linear/Stripe-grade restraint: quiet near-black surfaces, hairline 1px borders, no gradients or chromatic glows, and the WoW quality color grammar reserved strictly for item/entity names and semantic signals. Provenance is the aesthetic — plain-language reading line first, build/layer/source machinery one disclosure behind it.

These tokens DISTILL what the best shipped Go/templ surfaces already do (`head/` at commit `2d32b23d9bc584a03f5ce494847d7eac4710d7c7fe273ca4c11f6df05962e267`, measured read-only on loopback over 5 routes at 1440×900 and 390×844). They are documentation only: nothing is wired, and no existing template or CSS is changed by this file. `DESIGN.md` remains the locked design-language document; this file is its machine-readable token companion (Google DESIGN.md `alpha` spec, lintable with the @google/design.md npm CLI). Measured citations and raw distributions live in `docs/evidence/DESIGN-TOKENS-2026-12-27.md`.

Two hard compatibility rules before building any surface:
- **Lock the owner hero:** the home headline (`Don’t search. <em class="italic text-primary">Ask.</em>`, `head/internal/surfaces/home/home.templ:16-17`) is owner-locked. Never restyle, recolor, re-font, or "improve" `.hero-h` or the `Ask.` italic mint emphasis.
- **12px floor, not 11px:** `DESIGN.md` line 64's historical "11px" note is superseded by the enforced 12px computed floor. `text-xs` (12px) is the smallest permitted text size anywhere, including badges, mono chips, nav, footers, and table headers.

## Colors

Theme values come from the `notthott` daisyUI theme in `head/assets/app.css:55-97` and `--nt-*` custom properties at lines 87–97. Semantic mapping (daisyUI variable → token → role):

- **Surfaces:** `bg` `#0d0e11` (`--color-base-100`, page background) → `panel` `#14161a` (`--color-base-200`, navbar, cards, filter bars, tables, tooltip hero) → `panel-2` `#181a1f` (`--color-base-300`, icon tiles, raised inset rows). Keep surface hierarchy flat: never nest a `panel` card inside a `panel` card.
- **Text and borders:** `fg` `#e8e9ec` (`--color-base-content`) for primary copy; `neutral-content` `#b0b6be` and `nav-link` `#d6d9de` (nav menu CSS) for nav/footer links; `muted` `#9aa0a8` (`--nt-muted`) and `dim` `#8f959e` (`--nt-dim`) for secondary/meta labels. `line` `#23262c` (`--color-neutral`, `--nt-line`, `border-neutral`) is the default 1px border; `line-strong` `#2e3239` (`--nt-line2`) is for dropdown/drawer/popover edges.
- **Semantic accents:** `primary` `#5eb98a` (mint — Ask mode pill, positive/success, primary filter button, logo "ott" accent, home `Ask.`); `secondary` `#8fb3e8` (`--color-secondary` / `--color-info` — spell-blue, info chips, spell names in search); `warning` `#c9a86a` (amber — partial/missing `not in export`, `Requires Level`, conflicts); `error` `#e06c75` (`--color-error` — hard error states). On filled accent surfaces always use `*-content` `#0d0e11` (`on-primary`, `on-secondary`, `on-warning`, `on-error`) — white text on these accents fails AA (2.15–3.20:1; dark `#0d0e11` text scores 6.04–8.99:1).
- **Quality colors (`q0`–`q5`):** Poor `#9d9d9d`, Common `#ffffff`, Uncommon `#1eff00`, Rare `#3d8fe8` (AA-safe replacement for `#0070dd`), Epic `#b06ae8` (AA-safe replacement for `#a335ee`), Legendary `#ff8000`. Defined as `--nt-q0`..`--nt-q5` AND returned by `render.QualityColor()` (`head/internal/render/render.go:124`). They are applied inline via `style={ linkStyle(qualityID) }` (`components.templ:27`) — do NOT invent nonexistent `text-q3` Tailwind classes. Classic `#0070dd` / `#a335ee` remain banned.
- **Tooltip edge:** `tooltip-edge` `#6b5f4a` (`--nt-tooltip-edge`) is exclusively the warm metallic border of the item tooltip hero (`border-[#6b5f4a]`, `records.templ:182`), never a text or button fill.
- **WCAG AA measured ratios (computed, composited over opaque surfaces):** `fg` 15.90 / 14.92 / 14.34:1 on `bg` / `panel` / `panel-2`; `muted` 7.32 / 6.87 / 6.60:1; `dim` 6.40 / 6.00 / 5.77:1; `primary` 8.07 / 7.57 / 7.28:1; `secondary` 8.99 / 8.44 / 8.11:1; `warning` 8.54 / 8.01 / 7.70:1; `error` 6.04 / 5.67 / 5.45:1. Alpha text `text-base-content/70` composites to 8.02–7.58:1 and `/60` to 6.12–5.89:1 — all comfortably above 4.5:1. Quality colors all pass on all three surfaces (lowest: Epic on `panel-2` at 5.03:1; Rare 5.43:1 and Epic 5.24:1 on `panel` `#14161a` are the exact numbers cited in `DESIGN.md`).

## Typography

Fonts: system sans stack (`--font-sans`, `-apple-system, BlinkMacSystemFont, "Segoe UI", ...`) for all UI and prose; `ui-monospace` stack (`--font-mono`, plus explicit `font-mono` classes and inline `monospace` in dropdown scripts) for IDs, build numbers, trace chips, provenance keys, and eyebrows. Monospace is for data and provenance, never as a costume. `tabular-nums` is used on numeric values and counts (`span.kcount`, `td.text-sm.tabular-nums`, `.wn-stat-num`).

- **Hard 12px floor (`label`, `label-mono`, `label-eyebrow`):** every functional or meta string renders at ≥12px computed (`text-xs` = `.75rem` = 12px, 16px line height). Across the 5 measured pages at both viewports, 0 text-bearing elements computed below 12px and `12px` was the single most common size (3,110 of 3,312 text-bearing nodes at 1440). Always add `text-xs` explicitly to daisyUI size classes — `badge-xs` alone is smaller by default and `btn-xs` uses 12px only via house classes.
- **Body steps:** `body-sm` (`text-sm`, 14px/20px) for record summaries, table value cells (`td.text-sm`), and prose detail; `body` (`text-base`, 16px/24px) for lead copy, hero sub-line, and the home omnibar input (`input-omnibar`). Never set body copy in 12px for long-form reading if a 14px step fits, and never drop labels below 12px.
- **Headings (`text-2xl` → `text-lg` → `text-base` → eyebrow):** page `h1` is `headline-page` (`text-2xl font-semibold tracking-tight`, 24px/32px, weight 600, tracking `-0.025em`); section `h2` is `title-section` (`text-lg font-semibold`, 18px/28px); subsection `h3` is `title-subsection` (`text-base font-semibold`, 16px/24px). Eyebrows above sections are `label-eyebrow` (`text-xs font-mono uppercase tracking-wider text-base-content/70` — note impeccable craft floor discourages eyebrow kickers on new marketing-style scaffolds; here they serve as compact field-group headers inside record sections, never decorative hero kickers).
- **Tooltip hero h1 exception on items:** item/spell tooltip hero names use `title-tooltip` (`text-lg font-semibold leading-snug`, 18px/24.75px, quality-colored) inside `.tooltip-hero` (`records.templ:182,187`), whereas non-tooltip record pages (e.g., quest 5) use `headline-page` (`records.templ:228`).
- **Stat display (`stat-number`):** `.wn-stat-num` (`whatsnew.templ:17`) is 30px/1.15 weight 700 with `-0.02em` tracking and tabular numerals — reserve it for real summary counts, never decorative hero metrics.
- **LOCKED exception — `display-hero` (`.hero-h`):** Georgia / Times New Roman serif, 36px below `sm` (`text-4xl`) and 48px at `sm:` and up (`sm:text-5xl`), weight 400, line-height 1.0 at 48px (computed 48px), `letter-spacing: -0.02em` from `.hero-h` (`assets/app.css:100-103` — note `.hero-h` overrides `tracking-tight`). `Ask.` inside `<em class="italic text-primary">` is italic mint. This is the ONLY serif text on the site and the only type-scale exception to the sans hierarchy. Impeccable's `italic-serif-display` warning on this selector is an explicitly accepted, owner-pinned exception ("the brief wins"); never "fix" it.

## Layout

Container and rhythm are 4px-based Tailwind spacing (`--spacing: 0.25rem`) with a measured vertical beat:

- **Shell (`shell.templ`):** navbar `bg-base-200 border-b border-neutral px-4 py-2` (measured padding `8px 16px`) wrapping `max-w-6xl mx-auto` (1152px max width); `<main class="flex-1 w-full max-w-6xl mx-auto px-4 sm:px-6 py-8">` (16px horizontal gutter below 640px, 24px at `sm+`; 32px top/bottom padding). Footer `border-t border-neutral mt-14 py-6 px-4` (56px separation above footer).
- **Section and group rhythm (`space-y-6`, `space-y-2`, `mt-*`):** record wrappers use `space-y-6` (24px between major sections); label-to-table grouping uses `space-y-2` (8px) with a `mb-2`/`mb-3` heading gap. Larger home sections step at `mt-10` (40px) and hero omnibar offset `mt-7` (28px); dropdown offsets use `mt-2` (8px).
- **Component internal spacing:** `p-3` (12px) for compact cards (`intent-card`, talent planner) and `p-4` (16px) for filter bars (`bfilters` `gap-3` 12px) and tooltip hero cards; `p-2` (8px) for talent cell drawers; `p-2.5` (10px) for provenance inner boxes (`mt-2 p-2.5`, plus `space-y-1.5` 6px and `gap-x-4 gap-y-1` 16px/4px flex wrap). Table cells (`th`, `td`) measure `8px 12px` (`py-2 px-3`).
- **Measured 4px-baseline exceptions (preserve, don't spread):** custom nav CSS (`head/internal/render/nav.templ:12-32`) uses `padding: 5px 8px` / `5px 6px` with `min-height: 28px` on summaries and links, `30px` on `.navrow-link`, `32px` on `.navclass-row`, and `6px` vertical gaps / `12px` horizontal gaps in `.nav-bar-links` (`gap: 6px 12px`). Nav/footer links use `min-height: 28px` targets; keep small inline links padded (`py-0.5` measured `2px 0` in footer) rather than bare 16px-tall click targets where possible, and verify target sizes with `impeccable detect --element`.
- **Responsive behavior:** layouts wrap (`flex-wrap`) and grids collapse (`grid-cols-2 sm:grid-cols-4` on home cards, nav grid `4 → 2` below 900px and `1` column below 768px). Wide data tables sit inside `<div class="overflow-x-auto ...">` so the PAGE never overflows horizontally — measured `scrollWidth <= innerWidth` (0 horizontal overflow) on all 5 pages at both 1440 and 390.

## Elevation & Depth

Depth comes from surface value steps and hairline borders, NOT shadows (`--depth: 0` and `--noise: 0` in `assets/app.css:84-85`):

- **Default surfaces are flat (`box-shadow: none` or daisyUI zero-alpha shadows).** Never add ambient drop shadows to static cards, filter bars, or field tables.
- **Allowed shadows (all neutral black with positive Y offset and soft blur — zero chromatic halos):**
  - `navdrop` / floating nav dropdowns: `0 12px 28px rgba(0, 0, 0, 0.45)` (`nav.templ` `.navdrop`).
  - Talent cell drawer (`tcell-drawer`): `0 12px 32px rgba(0, 0, 0, 0.5)`.
  - Build metadata `.drawer-inner` (`shell.templ:61` `shadow-lg`): measured Tailwind `shadow-lg` stack `0 10px 15px -3px rgba(0,0,0,0.1), 0 4px 6px -4px rgba(0,0,0,0.1)`.
  - Item tooltip hero (`records.templ:182` `shadow-md`): daisyUI/Tailwind `shadow-md` stack with `0 4px 6px -1px` / `0 2px 4px -2px` alpha stops.
- **Focus states (impeccable craft floor + house rule):** focus uses `outline` + border-color, never zero-offset glow rings. Measured focus on `.input` via daisyUI: `outline: 2px solid rgb(232, 233, 236)` (`fg` currentColor) with `outline-offset: 2px`. Custom nav links/summaries (`nav.templ:15`) use `outline: 2px solid #5eb98a; outline-offset: 2px` (mint). Never remove focus outlines (`focus:outline-none` on the inner omnibar input is contained inside the outlined pill form — apply focus styling to the pill wrapper if touching it).
- **Borders:** default `--border: 1px` solid `line` (`border border-neutral` all around, `border-b` on navbar, `border-t` on footer and provenance separators); dividers inside provenance use `border-neutral/60` (`1px` top hairline).

## Shapes

Radii are modest and role-driven (`rounded:` front-matter scale). **Critical Tailwind/daisyUI build gotcha measured in `head/static/app.css`:**

- daisyUI component CSS is imported wholesale, but `assets/app.css` imports daisyUI `base/` and `components/` only — the daisyUI `rounded-box` utility is NOT compiled (0 occurrences in `static/app.css`). Templates use `rounded-box` 100 times, yet bare `div.rounded-box` computes `border-radius: 0px` (measured on `.bfilters` wrapper and `.drawer-inner`); the 12px corners you see on cards and tables come from daisyUI `.card` and `.table` rules (`border-radius: var(--radius-box)` = 12px) or custom CSS (`.wn-bfilters { border-radius: 12px }`).
- Tailwind utilities in `static/app.css` are tree-shaken from templates: currently `.rounded` (`4px`) and `.rounded-full` (`9999px` / `2147483647px`) exist, while bare `.rounded-md` is NOT emitted (ask templates that use `rounded-md` pair it with inline `style="border-radius:6px"`, e.g. `ask.templ:57`).

Therefore apply shapes by role:
- `rounded.sm` (**4px**, `--radius: 4px`): provenance inner box (`components.templ:62` `rounded`), icon tiles (`components.templ:36` `.tt-icon`), and the item `.tooltip-hero` card (`records.templ:182`) — use Tailwind `rounded` (compiled).
- `rounded.md` (**6px**): `.navlink-plain`, `.navrow-link` (via nav CSS), and compact inline rows (`ask.templ:57`). Until a utility is compiled, pair with explicit `border-radius:6px` CSS or custom class rather than relying on `rounded-box`/`rounded-md` alone.
- `rounded.lg` (**8px**, `--radius-selector: 0.5rem`): `.badge` corners (measured `badge-xs`/`badge-sm` all compute `8px`), `.navmenu > summary` and `.navclass-row` (nav CSS), and `.tcell-drawer` (`border-radius: 8px`).
- `rounded.xl` (**12px**, `--radius-box: 12px`): all standard cards (`card`), field tables (`table`), `.navdrop` menus, and `.wn-bfilters` bars. Put `card` on a block card element (note `.card` sets `display:flex; flex-direction:column` — do not put `card` on `<ul>`/`<table>` unless that layout is wanted; use explicit CSS `border-radius: 12px` or a custom class like `.wn-bfilters` on list/table wrappers).
- `rounded.full` (**999px / `9999px`**, `--radius-field: 999px`): buttons (`.btn` computes `999px`), inputs (`.input` computes `999px`), selects (`.select` computes `999px`), pills, mode pill, build chip, and the home omnibar form (`rounded-full`). Never use `rounded.lg` on `.btn` or `.input` — pill shape is the house input/button signature.
- Do not use side accent bars (one-sided colored borders on rounded boxes) — craft floor refusal rule and consistent with the house full-border + tint/badge idiom.

## Motion & Micro-interaction

Motion is minimal and functional. `--default-transition-duration: 0.15s` with `cubic-bezier(0.4, 0, 0.2, 1)` (`motion.fast-colors`) drives `transition-colors` on cards and links (`intent-card ... hover:border-primary/50 transition-colors`).

- Use color/border-color transitions only (`150ms` exponential-ish ease-out curve); avoid scale bounce, parallax, or animated gradient effects.
- Hover states change `border-color` toward `primary/50` on clickable cards, `color` to `fg`/`#ffffff` on nav links, and background to `#1c1f26` (measured nav hover fill) on menu rows.
- Dropdown `<details>` menus and provenance drawers open/close natively without animation so JS-off rendering and keyboard operation stay intact.
- Respect `prefers-reduced-motion` (daisyUI `.card` already gates its outline transition behind `@media (prefers-reduced-motion: no-preference)`).

## Voice & Content Strategy

The prose rules are part of the design tokens' contract because tokens are applied to these exact patterns:

- **Record links (`link-record`):** always `[Name]` in brackets (`render.BracketName`), via `RecordLink` (`components.templ:23-31`) — never render a linked name twice, and put provenance notes outside the brackets. Item names take quality color inline (`QualityColor`); non-item record links use `fg` (`text-base-content`); section/jump links use `link-accent` (`link link-primary font-medium`, mint) and spell names use `link-spell` (`secondary` `#8fb3e8`).
- **Badges (`badge-outline`, `badge-warning`, `badge-info`):** quiet, mono, small, `badge-sm` or `badge-xs` ALWAYS with explicit `text-xs` (12px) and usually `font-mono` (e.g. `badge badge-xs badge-outline font-mono text-xs shrink-0` on record IDs; `badge badge-sm badge-warning font-mono text-xs` for `conflict (N)`). Outline badges sit transparent with `1px` border on quiet surfaces; filled amber badges signal missing/partial/conflict — never decoration.
- **Buttons (`button-primary`, `button-outline`, `button-ghost-accent`):** all `btn btn-xs` with `text-xs` and pill radius. Primary mint fill (`btn-primary text-xs`) is reserved for form submit actions (`Filter` on `bfilters`); neutral actions and dropdown toggles use `btn-outline border-neutral` (`Details`, talent planner buttons) or `btn-ghost` (`mode-pill` SEARCH/ASK in mono `text-primary` or `text-fg`). Example chips on home combine `btn btn-xs btn-ghost border rounded-full text-xs` with `border-neutral` or `border-primary/40 text-primary` for question examples.
- **Provenance disclosure (closed by default):** `<details class="prov-drawer text-xs">` with a mono 12px summary (`text-base-content/70 hover:text-base-content`), conflict badge if `StatementCount > 1`, and inner mono box (`components.templ:55-62`) listing rank/layer/source/build/statements/raw. Never put provenance in the primary reading path above the answer/field value; keep the raw client string verbatim inside the drawer.
- **Honesty states:** missing in export = italic text + amber chip + explanation (`not in export`); present-but-empty = neutral `empty — present, no text`. Never invent enum labels or fake completeness, and keep unknown destinations as plain text (never `href="#"` on controls that look live).

## Components

Canonical class recipes distilled from measured surfaces (front-matter `components` entries give the normalized token view; these class strings are the exact starting point for `.templ` code). All component entries below have been WCAG-checked by `@google/design.md lint` at ≥4.5:1 for `textColor` on `backgroundColor`. Note: `link-record` sets weight 500 and color while inheriting row font-size (`16px` in the `/items` result list, `14px` in `td.text-sm` on `/quests/5`; `14px` in front matter is the representative row size, never below the 12px floor). Note: `border-swatch`, `border-swatch-strong`, and `tooltip-border-swatch` entries hold border hex values in `backgroundColor` only to reference and lint the palette — apply those three via `border-color` (e.g., `border-neutral` `#23262c`, `#2e3239` custom border, `border-[#6b5f4a]` tooltip edge), never as card background fills.

- **Browse filters (`bfilters`):** `<form class="bfilters flex flex-wrap items-end gap-3 p-4 rounded-box bg-base-200 border border-neutral">` (`layerindex.templ:64`, also `records.templ:31`; on `/whats-new`, `<form class="bfilters wn-bfilters">` uses custom CSS `gap:12px; padding:12px 16px; border:1px solid #2e3239; border-radius:12px` at `whatsnew.templ:37,184`). Inputs: `input input-xs input-bordered bg-base-100 border-neutral text-base-content text-xs` (`records.templ:62`, `layerindex.templ:78` — `layerindex.templ:78` omits explicit `text-xs` in class list and inherits 12px from `input-xs` CSS, measured `12px` computed; still prefer explicit `text-xs` so intent survives theme changes). Selects: `select select-xs select-bordered bg-base-100 border-neutral text-base-content text-xs`. Submit: `btn btn-xs btn-primary text-xs` (`.bf-btn`). Clear link: `link link-hover text-xs text-base-content/70`. Ensure the bar renders 12px text, 999px input/select radius, 12px outer radius (add `card` or custom CSS radius on non-`card` wrappers).
- **Buttons:** primary `btn btn-xs btn-primary text-xs` (`.bf-btn`); outline `btn btn-xs btn-outline border-neutral text-xs`; ghost accent `btn btn-xs btn-ghost font-mono text-xs text-primary` (`mode-pill`); all compute `border-radius: 999px`, `12px` font size, `0px 8px` horizontal padding. For non-pill compact buttons (e.g. `quest 5` `btn btn-xs text-xs`), background defaults to `panel` with pill radius — keep pill default unless a surface has a documented square-button reason.
- **Badges:** outline `badge badge-xs badge-outline font-mono text-xs shrink-0` (ID/kind chip; `badge-sm` also common, measured `0px 9px` horizontal padding, `8px` radius); warning `badge badge-sm badge-warning font-mono text-xs` (dark `#0d0e11` text on `#c9a86a` amber — daisyUI `--color-warning-content` handles this automatically). Never use `badge-xs` without checking computed font-size ≥12px.
- **Drawers & disclosures:**
  - Nav/build metadata drawer (`shell.templ:60-61`): `<details class="relative">` + `<summary class="build-chip btn btn-xs btn-outline border-neutral font-mono text-xs cursor-pointer">` + panel `drawer-inner absolute right-0 mt-2 w-72 rounded-box bg-base-200 border border-neutral p-3 shadow-lg z-50 text-xs space-y-1` (measured `288px` width `w-72`, `12px` text; on `<768px` nav CSS makes dropdowns static full-width with `box-shadow: none`). Remember bare `div.rounded-box` computes `0px` radius today — prefer adding explicit CSS `border-radius: 12px` (or `card` on plain block panels) if you touch this panel (outside this card's scope).
  - Provenance drawer (`components.templ:55-62`): `<details class="prov-drawer text-xs">`, summary `cursor-pointer select-none inline-flex items-center gap-1.5 text-base-content/70 hover:text-base-content font-mono text-xs`, body `mt-2 p-2.5 rounded bg-base-300/60 border border-neutral space-y-1.5 font-mono text-xs text-base-content/85` (4px radius, `10px` padding, 12px mono text).
- **Tables:** wrapper `<div class="overflow-x-auto rounded-box bg-base-200 border border-neutral">` (`records.templ:238`, `whatsnew.templ:227`) + `<table class="table table-sm">` (`table-sm text-xs` on talents `talents.templ:135` if density requires, with 12px floor respected). Measured: `table` itself computes `12px` radius (`var(--radius-box)`); `th` and `td` compute `8px 12px` padding. Header cells: `tr class="text-xs text-base-content/70 border-neutral"` with `th` 12px muted (`text-base-content/60` on whats-new also passes AA at 5.89–6.12:1). Value cells: `td` `text-sm` (14px) or default `text-xs` (12px), `tabular-nums` for numeric columns, and wrap numeric/ID columns with `font-mono text-xs` where house chips apply (whats-new uses `td class="text-xs wn-num font-mono"`). Keep mobile tables horizontally scrollable inside the wrapper — never let the page scroll sideways.
- **Cards & panels:** clickable home cards `intent-card card bg-base-200 border border-neutral hover:border-primary/50 transition-colors p-3 no-underline flex flex-col gap-1` (`home.templ:73`) or `kindcard card bg-base-200 border border-neutral hover:border-primary/50 transition-colors p-4 no-underline` (`home.templ:90`) — `.card` supplies the measured 12px radius. Item tooltip hero (`records.templ:182`): `tooltip-hero max-w-sm w-full rounded bg-base-200 border border-[#6b5f4a] p-4 space-y-2 shadow-md` (measured `max-w-sm` = 384px in current Go port vs older 320px prose note in `DESIGN.md`; use `max-w-sm` in current Go templates for consistency).
- **Nav (`shell.templ:27`, `nav.templ:12-32`):** `<nav class="navbar bg-base-200 border-b border-neutral px-4 py-2 min-h-0">` with logo `text-lg font-bold tracking-tight text-base-content` + `<em class="not-italic text-primary">` accent; links `.navlink-plain` (`12px` font, `#d6d9de` color, `6px` radius, hover `#ffffff`); `<details>` menus `.navmenu` with 12px summary and `.navdrop` panel (`#14161a` bg, `1px solid #2e3239`, `12px` radius, `10px` padding, `0 12px 28px rgba(0,0,0,0.45)` shadow). Active/keyboard focus gets mint `2px` outline.

## Do's and Don'ts

- **Do** build new surfaces to this token file (`DESIGN-tokens.md`) and cite `DESIGN.md` for interaction/provenance policy — future surface cards should state "build to `DESIGN-tokens.md`" instead of re-deriving house style.
- **Do** keep every computed text size at **≥12px** (`text-xs` minimum, explicitly on daisyUI `*-xs`/`*-sm` badges and buttons).
- **Do** use `bg` (`#0d0e11`) → `panel` (`#14161a`) → `panel-2` (`#181a1f`) surface steps with `1px` `border-neutral` (`#23262c`) borders, and dark `on-*` text on filled mint/amber/blue/red chips.
- **Do** apply quality colors from `QualityColor()` / `--nt-q0`–`--nt-q5` inline, and keep `link` brackets `[Name]` on record links.
- **Do** put `card` on a wrapper when you want the measured 12px `--radius-box` corner, or write explicit CSS border-radius; never assume bare `rounded-box` or `rounded-md` emits CSS in the current prebuilt `head/static/app.css`. If you add new Tailwind utilities to `.templ`, rebuild CSS from `head/` via `make css` (owned by that surface's card).
- **Don't** touch the `.hero-h` serif italic `Ask.` hero (`home.templ:16-17`) — including chasing Impeccable's `italic-serif-display` warning on it, and don't rely on `DESIGN.md`'s stale 11px floor note (12px governs).
- **Don't** use `#0070dd` Rare or `#a335ee` Epic (use `#3d8fe8` and `#b06ae8`), white text on mint/amber accents, zero-offset colored glows, side accent bars on cards, or decorative drop shadows on flat surfaces.
- **Don't** introduce decorative emoji in titles, fake `href="#"` controls, or provenance chrome in the primary reading path.

## Impeccable and verification checks

Every token group above is tied to the checks run on the live loopback baseline at commit `2d32b23` (see `docs/evidence/DESIGN-TOKENS-2026-12-27.md` for full tables and command output):

- **WCAG AA contrast (impeccable craft floor: body ≥4.5:1, large ≥3:1; `design.md lint` `contrast-ratio` rule):** all component `textColor`/`backgroundColor` pairs in the YAML pass ≥4.5:1 (minimum in front matter: `button-primary` / `on-primary` on `primary` = 8.07:1, `badge-warning` = 8.54:1; quality links lowest on `panel` = Epic 5.24:1, Rare 5.43:1). Measured pages also pass Impeccable contrast checks (0 contrast findings).
- **No AI-UI glow / depth discipline (craft floor `Depth` + `DESIGN.md` polish rules):** `--depth: 0`, flat cards/tables, shadows only on floating layers with positive Y offset and black alpha (`0.1`–`0.5`), focus via `2px` solid outline + `2px` offset (`fg` on inputs, `#5eb98a` on nav items). Impeccable emitted 0 glow/shadow findings on all 5 pages at both viewports.
- **Type floor and hierarchy (craft floor `Type`, 12px rule, heading order):** measured 0 sub-12px text nodes, no page `h1` jumps (page `h1` → `text-lg` `h2` → `text-base` `h3` or `12px` section eyebrows; record field section uses `h2` eyebrows under `h1`). Only Impeccable type finding at baseline is the pinned `italic-serif-display` warning on `.hero-h` (owner-locked, do not change) plus `straggler` one-word-last-line advisories (0–1 per page, advisory severity only).
- **Responsive and overflow checks (craft floor `Spacing` + AGENTS.md 1440×900 / 390×844 gate):** 0 horizontal overflow at 390px (`overflow-x-auto` table wrappers); nav and filter bars wrap. Run `impeccable detect --viewport 1440x900 <url>` and `--viewport 390x844 <url>` on any new surface and keep non-pinned findings at zero.
- **Static spec gates:** `npx -y @google/design.md lint DESIGN-tokens.md` (exit 0, 0 errors, 0 warnings) and `npx -y @google/design.md export --format ... DESIGN-tokens.md` (`json-tailwind`, `css-tailwind`, `dtcg`, `css-vars` — run on demand into scratch or a future card's allowlist, since this card intentionally wires and exports nothing into the repo tree).
