# QA-UX-ROUND-46 — ask-intent wave 2: named_rank + item.sources (t_787c60d1)

Date: 2026-12-24 (EST). Round owner: dwight (adversarial QA). Card: t_787c60d1.
Under attack: t_cd56b606 / PR #204, merge 9a0f63f1 (ask-intent wave 2), verifier BLESS
t_c8629f1d on 375a1b4e. Triage loop: t_d3b19ae9.

## Report header (deploy-SHA gate — mandatory)

```
deployed_sha   9a0f63f1fc5e1653fbf6d99d6bc90692bf3bc42a2ce344678bd99f400b5c27b3
target_sha     9a0f63f1fc5e1653fbf6d99d6bc90692bf3bc42a2ce344678bd99f400b5c27b3
manifest_code  9a0f63f1fc5e1653fbf6d99d6bc90692bf3bc42a2ce344678bd99f400b5c27b3
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

- Gate re-read at round start; no drift during the round. Provenance: live export build
  1.60.1.71619 / key 2544a6cb…, enUS, hotfix applied (dbcache sha256 0f6e676b…),
  exported_at 2026-12-23T16:05:06Z — identical on every `/api/v1/ask` response probed.
- Layer pins on item.sources responses: `world:polestar 1.60.1.71346`
  (retrieved 2026-12-22T19:07:35Z, 1,774 items) and `world:eglink 1.60.1.71542`
  (retrieved 2026-12-22T19:08:52Z, 773 items / 482 base sources), `rules_version 1.3`.

## Verdict: REFUSED (1 RED, 0 AMBER, 2 YELLOW-for-triage)

Every spec probe passes on the deployed build — the wave-2 answer content is honest,
build-pinned and correctly resolved. The round is refused on exactly one defect: the new
item.sources ask answer card silently truncates its designed-sources table with no cap
disclosure on the reading path, while the API payload, the `rank.items` ask card and the
item detail page all disclose the same truncation. Fix is small (render the existing
capnote pattern when `view.truncated`); re-attack after it lands.

## Spec probes (card surfaces) — all PASS

1. **Holy Strike rank 3** — `curl 'https://notthott.weedlun.me/api/v1/ask?q=What+does+Holy+Strike+rank+3+do%3F'`
   → `status: answered, intent: spell.fact`, spell **1866**; cross-checked
   `GET /api/v1/spells/1866` → `fields.subtext = "Rank 3"` — the named_rank hit is the
   real rank, not a guessed neighbor. `$s1` resolved to 19; `$m2` left unresolved and
   **disclosed** in the reading path as `(unresolved: $m2)`. Honest.
2. **divine shield rank 2** → answered spell **1020**; `GET /api/v1/spells/1020`
   `fields.subtext = "Rank 2"`. Name + subtext + description + aura fetched with per-field
   provenance trace (`client:SpellName.Name_lang`, `client:Spell.NameSubtext_lang`, …).
3. **item 2589 sources** → `status: partial`, main "Linen Cloth: 751 designed, 5 recorded
   drop sources", body carries the layer pins and "Recorded sources only — not a complete
   loot table." API view discloses `cap: 100, truncated: true, total_matching: 756`,
   `designed` len 100, `recorded` len 5, `gaps: [{code: chance_not_recorded, count: 80}]`,
   `conflicts` len 2. 751 designed + 5 recorded = 756 = total_matching (arithmetic checks).
   **API-side disclosure: PASS. Reading-path disclosure: FAIL — see RED-1.**
4. **Linen Cloth by name** → `status: ambiguous`, both candidates (2589 Linen Cloth,
   2996 Bolt of Linen Cloth) in body, trace and `candidates[]`, each with item level /
   quality; candidates link to `/items/2589` and `/items/2996`. Honest ambiguity. PASS.
5. **item 19019 (Thunderfury) combined zero** → `status: partial`,
   `reason: drop_sources_not_recorded`, body: "No drop source recorded in either wired
   layer (world:polestar 1.60.1.71346, world:eglink 1.60.1.71542). This is not a claim
   that the item does not drop: Polestar records sources for 1,774 items and EG Link
   samples 773." Layer pins in trace + `view.layer_pins`. No fabricated rows
   (`designed: [], recorded: [], rows: [], total_matching: 0, truncated: false`). PASS —
   this is the honest-state copy working exactly as intended.
6. **SSR `/ask` pages, same queries** — page↔API parity asserted programmatically:
   `main` + `body` strings from each API response appear verbatim in the SSR page text
   (6/6, after HTML-entity unescape for the quoted-query card). Provenance chips present
   ("Where this came from" trace: query/field/layer/build/hotfix rows; footer: "Data
   release v2026.12.2 · every input layer pinned"). No dict reprs (`'kind':` etc.), no
   `session_mode`/Python reprs in the reading path; the only enum-ish strings live in the
   technical trace panel, which is that panel's job. PASS.

## Acceptance criteria

1. **Zero-source honesty — PASS (API) / FAIL (SSR, RED-1).** No fabricated sources
   anywhere; 19019 carries honest combined-zero copy + both layer pins; 2589 carries
   honest totals. The ask card's *table* truncation, however, is undisclosed — RED-1.
2. **Rank resolution — PASS.** `Frostbolt rank 99` → `status: not_found`,
   `reason: spell_not_found`, main "No match in build 1.60.1.71619", body
   "… Reported, not guessed." No neighbor guess. Cross-check: real ranks resolve to the
   correct spell IDs (1866 = Rank 3, 1020 = Rank 2 subtext). Nonexistent item
   (`item 99999999`) → `reason: item_99999999_not_found`, honest dead end.
3. **D1 — PASS.** All hrefs across the six SSR ask pages enumerated: internal record/nav
   routes only (items/npcs/objects/spells/…); zero external links; no PTR, internal or
   bulk-export surface reachable from the ask views. Ask responses expose no internal
   fields; openapi.json byte-equal to the round-45 recorded sha `7c89177d…` (info.version
   0.6.1), `AskResult.view` documented as a typed envelope.
4. **Detector / impeccable — PASS with advisories (YELLOW-1).** New ask answer cards at
   1440×900 and 390×844: holy + ds2 clean (exit 0); findings below, all same-class as
   amy's t_c8629f1d known set or new instances of known classes.
5. **S1 regression — PASS.** `/data-releases`, `/data-releases/v2026.12.1`,
   `/data-releases/v2026.12.2`, `/api/v1/data-releases/v2026.12.{1,2}`, `/spells/1020`,
   `/items/2589`, `/npcs/80` all 200. v2026.12.1: 7× `not checked — not the current
   release`. v2026.12.2: 7 rows + drawer note (`Matches served` ×8), "Pins vs served:
   7 of 7 match.", API `served_check {release_current: true, ok: true, matched: 7,
   total: 7}`.

## Coverage gate (standing rule, all four steps)

1. Deploy-SHA gate: MATCH (header).
2. `toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me --json`
   (exit 1 = cells MISSING, expected): 10 kinds × 10 surfaces = **66 OK / 32 N-A /
   2 MISSING** — identical to the QA-GAP-SWEEP-04/07 landed baseline
   (`item.media_model`, `npc.media_model`, carried under MODEL-VIEWER-BRIEF /
   t_413a6b35, not re-filed). **0 OK→MISSING flips, 0 MISSING→OK, 0 N-A changes.**
   Raw: `gap-sweep-46.json` in this task's scratch.
3. Unannounced player-question parity pass (omnibar `/api/v1/ask`, on surfaces round 45
   did not touch): "what level is Hogger?" and "what drops from Hogger?" → both route
   `item.fact`/`item.sources` → `item_not_found` honest build-pinned dead end (Hogger is
   an NPC in the record set); "how much does Worn Shortsword sell for?" → dead end
   although "worn shortsword" alone answers (positive control: `status: answered`);
   "where is the Deeprun Tram?" → `map_locate` intent, honest `map_zone_not_found`. Ask
   is healthy and honest; the NPC/vendor-price intents are simply not carded. →
   YELLOW-2 (GAP-YELLOW), triage only.
4. Detector baseline diff: see YELLOW-1 — two new same-class instances, zero new
   antipattern classes.

## Findings

### RED-1 — item.sources ask card truncates its designed-sources table with no cap disclosure (reading-path fake completeness + page↔API parity failure)

- **Repro:** `curl 'https://notthott.weedlun.me/ask?q=where+does+item+2589+drop%3F'`
  → the answer card renders exactly 100 `<tr>` rows in the designed-sources table
  (class `sources-table`, wrapper `sources-tablewrap`), sorted by chance descending,
  and then simply ends (last rows mid-distribution at ~38%). The only post-table note is
  `Full drop-source record: /items/2589#sources.` Grep of the full page for
  `truncat|Showing|of 756|first 100|cap of 100`: zero hits. No sr-only/aria/title
  disclosure either.
- **API side is honest:** `/api/v1/ask?q=where+does+item+2589+drop%3F` →
  `view.cap: 100, view.truncated: true, view.total_matching: 756` (server.py sets these
  at 9a0f63f1 server.py:6446–6452).
- **Sister surfaces disclose the identical truncation:** `/items/2589` renders
  "Showing first 100 of 751 — full list in JSON (/api/v1/items/2589)" via the capnote
  pattern (`held_drops.py:509`, `server.py:2754`, `.capnote` CSS `server.py:314`); the
  `rank.items` ask card discloses "showing {len(rows)} of {total} matches"
  (`server.py:6416`). Wave 2's new ask renderer (`server.py:6509–6551`) is the only
  truncated-table surface in the ask lane that drops the note.
- **Expected:** when `view.truncated` is true, the ask card shows the same capnote
  ("Showing first 100 of 751 — full list in JSON …"), matching the detail page and
  rank.items. **Actual:** silent cap. A player reading the answer card cannot tell the
  table is the top-100 by chance and not the full list; the card's own surface spec
  ("verify the cap is disclosed, no fake completeness") fails on the SSR surface.
- **Evidence file:** `pages/where_does_item_2589_drop.html` in task scratch; table-end
  markup shows `</table></div><p class="muted">Full drop-source record: …` with no note.

### YELLOW-1 — detector advisories on the new wave-2 ask cards (advisory, triage t_d3b19ae9)

All are warnings; **zero new antipattern classes** — they extend classes amy already
triaged-in on t_c8629f1d:

- `skipped-heading` (h1 "Ask" → h3 "Designed drop sources (world:polestar …)", missing
  h2) on the 2589 card at BOTH widths — new instance of the known h1→h3 class (was on
  the 14047 card). The wave-2 renderer emits `h3` section headings
  (`server.py:6522`, `server.py:6541`) under the page `h1` with no `h2`.
- `nested-cards` on `div.cands` (ambiguous-candidates card, Linen Cloth query, both
  widths) — new instance of the known nested-cards class (was `sources-tablewrap`).
- `line-length` on `div.a-body` (19019 card, 1440 only, ~122 chars) — the known finding,
  reconfirmed unchanged; clean at 390.
- holy / ds2 cards: clean, exit 0, both widths.

### YELLOW-2 — ask parity: no NPC / vendor-price intent (GAP-YELLOW, triage only)

- "what level is Hogger?" and "what drops from Hogger?" → `item_not_found` honest dead
  end; the NPC exists in the record set. "how much does Worn Shortsword sell for?" →
  dead end while the bare name answers. FEATURES §4/§5 claims intents
  `item.fact, spell.fact, compare.*, rank.items, item_set, diff, locate, route, chain`
  and 167 eval rows item/spell-centric — no NPC or vendor intent is claimed, so this is
  GAP-YELLOW (sweep-07 / round-45 YELLOW-2 precedent), not GAP-RED. Same class as
  round-45's YELLOW-2 (no release intent): typed, honest dead ends in ≤2 interactions.

## WHITE (discarded, not tickets)

- Trace panel prints `drop_sources · availability empty|partial` — enum-ish, but it is
  the deliberate technical provenance panel; the reading path carries the human copy.
- `session_note` (single-turn notice) rendered on every ask page — honest disclosure,
  by design.
- `div.cands` and `sources-tablewrap` exist as separate card-like containers only on
  answer cards; visual nit, already covered by YELLOW-1.

## GREEN (steal-worthy)

- The combined-zero copy on 19019 ("not a claim that the item does not drop" + corpus
  sizes 1,774/773) is the best honest-empty-state copy on the site so far — reuse it as
  the template for any future empty-state surface.
- The fix for RED-1 is already in the codebase twice: render the `.capnote` pattern
  (`server.py:2754` / `held_drops.py:509`) in `_ask_item_sources_html` when
  `view.truncated` — one conditional, covered by adding one test row.

## Environment / repro notes

- All probes scripted against https://notthott.weedlun.me (deployed 9a0f63f1); raw
  artifacts in task scratch `t_787c60d1/`: `probes/*.json`, `pages/*.html`,
  `detect/*.raw`, `gap-sweep-46.json`, `regress/*`.
- Parity and page assertions were executed programmatically (string-containment checks
  against unescaped page text), not eyeballed; all asserted before verdict.
- No edits to the deployed tree, no historical QA/VALIDATION report edited, no bulk
  export, no DB files in git, no push. Report + DECISIONS-LOG row committed by explicit
  path.
