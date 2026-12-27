<!-- Repo snapshot (2026-12-22) of the canonical skill reference ~/.hermes/skills/software-development/notthott/references/site-design.md. The skill reference is the live copy; this file keeps the locked design language in git. See design/README.md. -->

# Notthott site design

Owner-chosen direction (sketch round: 3 home-page variants compared; winner = ask-forward identity + dark palette + dual-mode omnibar). Treat this as the design language for every new screen; keep `sketches/` in the repo root untracked as the exploration area.

## UX maturity roadmap (owner direction)

Two-phase UX strategy, in strict order:
1. **Power-user round (QA-UX-ROUND-01, done)** — dwight tests as ITSELF per its SOUL (veteran WoW player, two decades of Wowhead muscle memory — no third-party persona name). It found 7 REDs; all fix cards are done and blessed.
2. **QA re-attack (QA-UX-ROUND-02)** — re-run the exact repro steps from round 01 to confirm each RED died; hunt fix-induced regressions; confirm the YELLOWs that became cheap.
3. **Grandma round (QA-UX-ROUND-03)** — only after the re-attack passes. The `adversarial-ux-test` skill's default technophobe persona ("if I can't figure it out in 10 seconds I'm gone"): first-glance comprehension, empty states, terminology, click-count, accessibility. Goal per the owner: polish until "a grandma could use it."
Never run the grandma round before the expert REDs are fixed and re-verified — beginner polish on a feature-incomplete surface wastes the pass.

## Feel

Calm, Linear/Stripe-grade restraint. Provenance IS the aesthetic: precision, quiet surfaces, no badges/gradient shouting. Wowhead is the anti-reference — keep its function, drop its noise. In-game-style tooltips, the WoW quality color grammar, and item/spell icons are the Wowhead behaviors we copy deliberately (owner-approved, icons included).

## Tokens (dark, default)

- bg `#0d0e11`, panel `#14161a`, panel2 `#181a1f`, fg `#e8e9ec`, line `#23262c`/`#2e3239`
- accent mint `#5eb98a` (ask/positive), amber `#c9a86a` (partial/miss/requires-level), spell-blue `#8fb3e8` (spells), tooltip edge `#6b5f4a` (warm metallic, the WoW tooltip border)
- WoW quality colors for item names/titles: Poor `#9d9d9d`, Common `#ffffff`, Uncommon `#1eff00`, Rare `#3d8fe8` (AA-safe, 5.43:1 — shipped 2026-12-22, replaced `#0070dd`), Epic `#b06ae8` (AA-safe, 5.24:1 — replaced `#a335ee`), Legendary `#ff8000` — **measure every content-color token against WCAG AA (4.5:1) on all dark surfaces before shipping**: the classic Wowhead Rare/Epic values FAIL here (3.76:1 / 3.71:1) — use AA-safe variants of the same hue family. A recurring vague "contrast" critique across review rounds is almost always one or two specific CONTENT tokens (quality tiers, badges), not the grays — find the culprits by measuring content hues two independent ways (computed style AND pixel-sampling the rendered screenshot).
- Muted text never darker than `#9aa0a8`; secondary/nav/chips around `#b0b6be`; `--dim` floor `#8f959e`
- Sans UI (system stack); serif (Georgia) only for the hero headline ("Don't search. *Ask.*" with `Ask.` in mint italic)
- Pill-shaped omnibar, 999px radius, `--radius: 12px` cards, mono font for IDs/trace chips, tabular numbers for values

## The dual-mode omnibar (core interaction) — FULLY LIVE

One input, no mode switch — behavior is inferred from the query:

- Keyword → live preview dropdown via `GET /api/v1/search?q=…&limit=8` (debounced ~150ms): entity rows with ITEM/SPELL kind chips, icons, `#id`; mode pill reads SEARCH.
- Question (regex: trailing `?` or leading what/who/does/is/compare…) → pill flips to ASK (mint), a green `Ask` row tops the dropdown ("… answer ↵"), entity previews still listed below.
- Click the Ask row (or Enter) → `GET /api/v1/ask?q=…` (deterministic, stateless single-turn): answer card with echoed question, `main` headline claim (one human line — see the ask engine rules in SKILL.md), plain-language `body`, provenance `trace[]` chips straight from the engine. A miss is HTTP 200 with `status: "not_found"` — render the engine's miss copy, never invent. Ambiguity returns candidate objects (name, item_level, quality, deprecated flag) — render them as linked rows, never bare IDs.
- `/` focuses the bar; Escape closes the dropdown; Enter opens the active/top row; ArrowUp/Down moves a visible selection; build chip in the nav opens a metadata drawer.
- Search ranking (owner decision, items-first across tiers): exact-ID first (any kind), then items by tier, then spells; DEPRECATED-named records demote within their tier. `q=thunderfury` → item 19019 first. FTS sidecar path deliberately diverges (comment in server.py).
- Search rows carry `quality_id` + `icon_id` and the response carries `total`/`capped` — clients render colors/icons from the search rows directly (NO per-row detail fetch waterfall; detail fetches are for hover tooltips only). One query = ~1 API request.

The interaction maps 1:1 onto the real engine: question detection = the frame-type switch in `toolkit/notthott/ask.py`; trace chips = the field-level provenance the schema already emits. Mockups should use real IDs and build metadata, not lorem.

## Tooltip grammar (owner-approved Wowhead behavior, with a Notthott twist)

**Record pages lead with the tooltip as the page hero**: the item/spell detail page opens with a static in-game tooltip card (320px, near-black gradient, warm metallic border `#6b5f4a`, 4px radius) containing the h1 name in its quality color (derived from `quality_id` — NEVER a hardcoded stylesheet default), the icon, type line, `Item Level` white / `Requires Level` amber, description (raw template text for spells — never silently resolved), aura in green, partial-record amber line, and the mono provenance footer. The ID chip, type line, and status strip sit beside it; the field grid remains the hero content below. Hover tooltips are for LINKED mentions elsewhere, never a substitute for the record page.

**Record pages have deep URLs** (`?id=N`): result rows, trace chips, and candidates are real anchors pointing at them — middle-click, ⌘-click, Back, and bookmarks all work. This is the product's core loop; a mockup where nothing navigates fails review regardless of polish.

**Never ship a control that looks live but isn't**: a search box or nav item that accepts input and does nothing is worse than no control — wire it to the real code path or remove it entirely; render destinations that don't exist yet as plain text, not `href="#"`.

**Icons**: served by a static sidecar at `http://<host>:8125/<fileDataID>.png` over risk-accepted client art — display-only, extracted from the local install (recipe: `references/icon-sidecar.md`), kept OUTSIDE the repo, never from the toolkit API (its `/api/v1/assets/*` 404 is a tested data boundary). The sidecar must send `Access-Control-Allow-Origin: *` (a plain `python -m http.server` does not — use a small script that adds the header). Item icons come from the API's `icon_id` field; the spell API does not expose its icon field, so spell FDIDs come from the extraction map (`icons-map.json`) or the search rows. Icons appear in: dropdown rows (20px), hover + hero tooltips (36-40px), always with the footer line `icon: client art (display-only)`. Render an icon element only when a FDID exists — never emit an empty-src `<img>`. Where no icon is extracted, show a deliberate neutral placeholder (an unfilled slot reads less like breakage than a "?" glyph to lay users); do NOT bulk-extract the database's icons without an explicit owner call — that is asset-pack territory.

**Hover tooltips** on linked names (search rows): fixed-position, ~130ms delay, built from the LIVE `/api/v1/items|spells/{id}` response, cached per entity, sequence-guarded; hide on mouseleave/scroll AND on re-render (a tooltip outliving its row is a known bug class); flip to stay in viewport. Same card look as the page hero.

**Search dropdown color grammar**: item names in quality colors from the search rows, spell names in spell-blue, kind tabs (All/Items/Spells) with per-kind counts of returned rows, and a "View all search results →" link at the dropdown foot.

**Prose coloring**: the entity an ask answer resolved (first trace chip) gets its name colored in the answer card (`colorAnswer`) — color only, text never altered.

**Honesty limits**: quests are not searchable in this build (QuestV2 is an ID/flags stub) — absent rather than faked. No invented bind/unique/DPS/speed lines — the API doesn't carry them; add when wired. Honesty rule of thumb from QA: honesty is respected when complete and local; resented when it makes the user finish the join (a raw `$s1` headline with the resolved 50% two rows below is unfinished work, not caution).

**Plain-language layer**: provenance and metadata are the product, but never in the primary reading path — one plain-language line first ("reported, not guessed" is the model sentence), the machinery one interaction behind it (a "Details"/"Where this came from" disclosure; decoded enum words in the grid with raw numbers in the expanded provenance; developer panels below the content, not above it).

## Polish rules (from `npx impeccable detect`, 61 rules — run on every new screen; all sketch pages pass clean)

- No zero-offset chromatic glows — the "AI UI" tell. Focus states use `outline` + border-color; neutral elevation shadows only.
- Functional text floor is 11px. Meta/mono labels stay ≥ 11px.
- Heading hierarchy must not skip; the record-page h1 lives inside the tooltip hero card.
- Floating fixed-position controls clip content on scroll — static footer placement instead (hover tooltips exempt: pointer-events none + hide-on-scroll).
- Clean page titles: no decorative emoji in `<title>`; no favicon noise.

## Presentation pitfalls

- Hermes preview pane: iframe-of-local-file renders blank — present each self-contained variant as its own preview tab, or serve over HTTP if even direct file tabs fail.
- Verify each variant in browser_exec and vision-check both the search-preview state and the ask-answer state before showing the user; fix contrast critique before opening the preview.
- Escape any user-input interpolation into `innerHTML`; keep answer templates static.
- Kanban worker profiles each have their own skills/ — the notthott skill and any task-relevant skill must be installed into a profile before assigning it cards (install = copy the skill dir into that profile's skills/ tree). Read a profile's FULL config.yaml before judging its toolsets — a truncated read caused a false "no terminal" call once.

## Item detail page (built — the pattern for every record page)

- Hierarchy: breadcrumb → **tooltip hero card** (icon + h1 name in quality color, in-game look) beside ID chip/type line/quiet mono status strip → **field grid is the hero content**.
- Field rows: label · value (tabular) · source chip (mono); clicking a row expands the full provenance (layer, source, build, hotfixes, status).
- Partial records are a feature: missing fields render `not in export` (italic, amber chip) plus an amber note explaining WHY. Show the partial state on a real record (item 17) — never a staged fixture.
- Every demo record fetches LIVE with the snapshot as strict fallback and a visible `live`/`snapshot` marker — hand-typed snapshots drift from the export and a demo record contradicting the DB is a RED.
- Correction CTA: structured modal closing with the product promise as toast copy: awaiting review, nothing on this page changed, oracle never overwritten silently.
- Don't invent enum labels; render `subclass 4` rather than guess a name.

## Spell detail page (built — extends the record pattern)

- Same skeleton as item detail, spell-blue kind chips/IDs; tooltip hero shows raw template text.
- Signature element: the **template-variables panel** — placeholders (`$s1`, `$s2`, `$x1`) shown per row with the resolved scalar when the export provides it (`50% — attack speed` from `client:SpellEffects`) or an honest `not resolved in this view`. Never merge silently.
- Empty ≠ missing is a distinct state: spell 1's empty strings render `empty — present, no text` (neutral), different from item 17's `not in export` (amber). States to show: 21992 (templated), 87 (resolved), 1 (empty).

## Pipeline state (board)

All build + QA-fix cards done and blessed (navigation, colors, grounding, waterfall, ask readability). Gated queue: QA re-attack (ROUND-02) → grandma round (ROUND-03). After those: production self-host/SLA — the only item needing an owner decision (hosting). The language is locked: build each new screen directly in it and wire to the live API early.
- House design tokens: build new surfaces to [DESIGN-tokens.md](DESIGN-tokens.md) (Google DESIGN.md token spec distilled from shipped pages — 12px floor; the owner-locked serif italic Ask hero above is unchanged).
