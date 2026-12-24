# UX-BEAT-PLAN.md — winning UI/UX against Wowhead and ForeverDB

Status: plan of record for the UX lane (drafted 2026-12-22, grounded on deployed `b93354e`, check-sha MATCH).
Companion docs: `DESIGN.md` (locked design language), `FEATURES.md` §2–§6 (competitor teardown + feature menu),
`docs/evidence/MAPS-AND-GRAPHICS-BRIEF.md` (graphics ladder), `PLAN.md` §18 (overall sequence).

## 0. The one-line thesis

Neither competitor can be beaten on breadth. Wowhead is an ad-choked legacy CMS with a news hub on top;
ForeverDB.net is a wide, thin auto-generated surface (player-recording fallbacks, mismatched build pins across
pages, paid API). We beat both on **information design, speed and trust**: one calm screen per question,
answer-first, provenance one click away, zero ads, no JS required to read, and visuals neither of them has
(interactive zone maps + deterministic ask-with-graphics).

## 1. What is already live and beating them (evidence)

| Weapon | Live today | Why it beats them |
| --- | --- | --- |
| Calm locked design language | Dark tokens, AA-safe quality colors, no glows, 12px floor, 24px hit targets, 0 overflow, 0 console errors on the QA set (`QA-UX-ROUND-11` on `343d5d4`) | Wowhead = ad density + layout noise; ForeverDB = generic AI-dashboard look |
| Dual-mode omnibar (search **and** Ask in one input) | `/search` + `/ask`, deterministic answers with `trace[]` chips; 5 intents, 116 eval rows, no LLM | Neither has a deterministic natural-language surface (FEATURES §2.1 #8) |
| Provenance as the aesthetic, not a wall of text | Plain-language line first; provenance in a closed `Where this came from` drawer; conflicts only in the ledger drawer (QA-11 verified: losing layer values appear only inside closed `<details>`) | ForeverDB labels *everything* inline; Wowhead labels nothing |
| Honest empty states | `not in export` (amber) ≠ `empty — present, no text` (neutral); placeholder text treated as a gap; build-pin gaps show real pins | Fake completeness is their failure mode (Classic fallback, per-page build drift) |
| Record pages built like in-game tooltips | Tooltip hero card (icon, quality-colored h1), field grid, deep URLs, SSR + JS-off fallback, 390px verified | Wowhead's Forever pages are bot-walled JS; ForeverDB's are tables |
| Adversarial QA loop with deployed-SHA gate | 11 QA rounds; every RED → fix → land → deploy → re-attack; `check-sha.sh` MATCH required before any sign-off | They ship regressions blindly; we have a measured quality gate |
| Zone maps v0 (SSR, client art sidecar) | `/zones/{id}` live with layer-tagged pins | Their maps are JS widgets; ours degrades to a table/list |

## 2. The honest gaps (what a reviewer sees today)

Measured on the live home page (`b93354e`):

1. ~~**Navigation is 4 links.**~~ **Resolved 2026-12-22:** P0.1 landed on `dc367f6` — sticky nav covers all
   8 kinds + Ask/Corrections/Embed/API; QA-14 verified every kind ≤2 clicks, 0 dead hrefs, counts match DB.
2. **No browse surfaces.** Search and record pages only. No list-by-kind page with filters (quests by
   zone/level/side, items by slot/quality/level) → no "browse like Wowhead/DB" path, and no URL-addressable
   filtered views (our SSR makes those shareable and back-button-safe; theirs don't).
3. **Spells still show raw templates** (`$s1`) in the hero where ForeverDB renders resolved tooltips. The
   template-variables panel is a differentiator, but the hero must be readable first (QA rule: honesty is
   resented when the user must finish the join).
4. **No graphics yet.** Maps v0 pins are static. The `locate` / `chain` / `route` ask views are specified
   (`docs/evidence/MAPS-AND-GRAPHICS-BRIEF.md` §2) and unbuilt — this is the differentiator neither competitor has.
5. **Grandma round not run.** DESIGN.md's beginner-comprehension pass is still gated behind the expert
   surface being feature-complete.

## 3. The plan (ordered by UX leverage per card)

### P0 — Make what exists discoverable and browsable (cheapest, biggest)

- **P0.1 Navigation + home that shows the product. ✅ DONE — QA-UX-ROUND-14 GREEN on deployed `dc367f6` (PR #48).**
  Real chrome: Quests · Spells · Items · NPCs · Objects · Zones · Dungeons · Sets · Ask · More (build drawer, API, Corrections, Embed). Home lists the live kinds with
  counts from the manifest. Acceptance: every live surface reachable in ≤2 clicks from `/`; 0 dead links
  (never `href="#"`); 0 broken routes; 390px + 1440; QA round. Evidence: 13/13 nav hrefs 200, all kinds ≤2
  clicks, 0 `href="#"`, home counts match pinned DBs on all 8 kinds, detector 0 warnings at both widths
  (390 footer bleed gone everywhere), QA-11 regressions clean. Two YELLOWs triaged: OpenAPI documents
  `/api/v1/zones/{zoneId}` but only `/zones/{id}` serves (fix carded, gated on P0.2 — `openapi.yaml` hotspot);
  omnibar arrow-key/combobox semantics already covered by the a11y polish card (P2.3 item 1).
- **P0.2 Browse/filter indexes per kind, SSR, URL-addressable: `/quests` (zone, level, side), `/items`**
  **✅ DONE — QA-UX-ROUND-17 GREEN on deployed `826e4bf6` (PR #52; site build 1.60.1.71542, key `8974db19…`).**
  All six indexes live (`/items` quality/slot/level/rarity/stat, `/spells` class/level band, `/quests` zone/
  level/side, `/npcs`, `/objects`), filter state in the query string (shareable, JS-off GET form, back button
  verified). Acceptance evidence: counts agree exactly with SQL on the same DBs the live server reads (items
  32,080, spells 33,188, zones 1,421, quests 6,362, npcs 15,829, objects 14,716); invalid params 400 with
  honest "Invalid filters" page; pagination + suppressed pager at ≤1 page; 0 raw enum ints; detector
  30 runs / 15 URLs / both widths, 0 findings. Tickets: YELLOW-1 negative `level_min` (400-or-clamp
  suggested), WHITE-1 "Page 9999 of 128" wording, WHITE-2 zones placeholder names.
- **P0.3 Search breadth.** All live kinds in the omnibar dropdown, with kind tabs + counts, degrades cleanly
  to a `/search?q=` page with JS off. Acceptance: `q=thunderfury` item first (existing rule holds) + each kind
  returns its best tier first; FTS and SQL paths agree.

### P1 — The signature screens (the "holy shit, this is better" demos)

- **P1.1 Resolved spell tooltips.** Hero tooltip renders the resolved effect lines (from SpellEffect +
  cast/cooldown/range/duration) with the variables panel kept below as the audit trail. Acceptance: spell 87
  reads like the in-game tooltip; every resolved number carries provenance; templated spells still show raw
  template + honest `not resolved`.
- **P1.2 Interactive zone maps (Maps v1).** Pan/zoom vanilla JS over the sidecar art, layer chips
  (quests/NPCs/objects/rares), pin deep-links to records, hover = record tooltip. JS-off = current v0
  table/list + pins (must not regress QA-11 GREEN). Quest page gets its map section.
- **P1.3 Ask-with-graphics.** Typed answer views rendered by templates: `locate` (pins on a zone map),
  `chain` (prereq DAG as inline SVG), `route` (flight line). Extend the ask eval first (one row per new
  intent, deterministic, no LLM). This is the screenshot that sells the site.

### P2 — Depth, long-tail and trust

- **P2.1 Public Diff / data-release page** with per-record `New` / `Changed` badges on browse rows and record
  pages (pinned Forever vs Era diff; open JSON download + API). Parity with Wowhead `Changes` / ForeverDB
  `/datamine`, beat on openness and field-level detail.
- **P2.2 Cross-linking pass.** Every entity mention anywhere is a link + hover tooltip (player/item/quest/
  object/zone), breadcrumbs everywhere, "related" blocks on record pages. Zero bare IDs in reading paths
  (already enforced by QA-10/11).
- **P2.3 Keyboard + speed budget.** `/` focus, arrows/Enter in dropdown (live), `j/k` rows on indexes, Escape
  closes; keep SSR TTFB < 100 ms (home measured 34 ms) and zero third-party JS. Speed is the thing Wowhead
  cannot have and ForeverDB will never be disciplined about.
- **P2.4 Grandma round (QA).** First-glance comprehension, empty states, terminology, click-count; only after
  P0+P1 land.

### P3 — Explicit no-build list (so this stays a UX plan, not a feature wishlist)

No ads, no popups, no news/editorial, no comments/UGC, no logins, no cookies/analytics, no modal
newsletter, no carousel, no glow/AI-gradient chrome. Every new screen must pass the `impeccable detect`
rules in `DESIGN.md` and a `QA-UX-ROUND` sign-off on the deployed SHA before its `FEATURES.md` §4 row flips.

## 4. Measuring stick

A UX claim is true when all of these hold on the live URL:

- `check-sha.sh` MATCH for the deploy under test;
- `QA-UX-ROUND-<n>.md` signed GREEN on that SHA (0 RED, YELLOW triaged);
- 1440×900 **and** 390×844: 0 overflow, 0 console errors, 12px floor, ≥24px hit targets, AA contrast;
- `impeccable detect <live URL>` clean (0 findings, or each finding triaged in the report) at both widths;
- page↔API parity on sampled records; JS-off baseline still readable;
- every new element either works or is not rendered (no dead controls, no `href="#"`).

## 5. Card queue (when the in-flight chain frees the board)

1. Nav + home IA (P0.1) — bender → land/deploy → QA.
2. Browse/filter indexes (P0.2) — bender, after P0.1 lands (shared `server.py`: coordinate).
3. Spell tooltip rendering (P1.1) — independent of P0, can run in parallel on its own file region.
4. Interactive zone maps v1 (P1.2) — after P0 lands; sits on `docs/evidence/MAPS-AND-GRAPHICS-BRIEF.md` v1.
5. Ask graphics locate/chain/route (P1.3) — eval rows first, then engine+render.

Sequencing note (PLAN.md rules): dungeons land + QA, then item sets land + QA stay ahead of this lane; cards
touching `server.py` carry a sibling coordination comment and a fresh disk read before each patch.

## 6. Skills in the loop — impeccable and friends

The UI lane is skill-driven, not memory-driven. Full `impeccable` bundle (v4.13.20: `SKILL.md`, 23-command
`reference/`, bundled detector CLI `scripts/impeccable`, VERSION `0.1.55`) is installed in **default, bender,
dwight, amy, fry, orchestrator** (`~/.hermes/profiles/<p>/skills/creative/impeccable/`; backups of the old
stub copies in `/home/ian/notthott-backups/impeccable-skills-2026-12-22/`).

| Role | Uses impeccable for |
| --- | --- |
| bender (implementer) | `craft`/`polish`/`harden` while writing any HTML/CSS; runs `detect` on its own build **before** committing |
| dwight (QA lead) | `audit`/`critique` lens + `detect` on the **live URL** at 1440×900 and 390×844 inside every QA round; finding list goes in the report |
| amy (binding verify) | re-runs `detect` when a card's acceptance names design rules; criteria come from the skill, not from memory |
| fry (briefs) | `shape`/`critique` when a card specs a new screen; briefs cite the skill's rules |
| orchestrator | spot-check only; no design authorship |

Detector invocation (host pitfall: the default scratch TMPDIR makes Chromium fail with `SingletonLock:
Permission denied` — point TMPDIR at `/tmp`):

```
B=~/.hermes/skills/creative/impeccable/scripts/impeccable
TMPDIR=/tmp/imp-tmp $B detect https://notthott.weedlun.me/ --json --viewport 1440x900
TMPDIR=/tmp/imp-tmp $B detect https://notthott.weedlun.me/quests/5 --json --viewport 390x844
```

Baseline measured 2026-12-22 on deployed `b93354e`: live home = 0 findings at 1440×900.

Other skills that belong in this lane: `adversarial-ux-test` (grandma round, P2.4), `sketch` (variant
mockups before a new screen), `notthott` → `references/site-design.md` (the locked language, live copy),
`archify` / `concept-diagrams` (if an ask-graphics view needs a diagram spec).
