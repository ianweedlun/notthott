# QA-UX-ROUND-13 — dungeons surface: re-attack of QA-12 REDs

```
QA ROUND 13 — dungeons surface (re-attack of round 12 REDs)
deployed_sha   db70da7387e2aa64ae4c4686a2c067cd9ad39164a2788becd1b2b7b8d0133839  (deploy.commit)
target_sha     db70da7387e2aa64ae4c4686a2c067cd9ad39164a2788becd1b2b7b8d0133839  (PR #56 squash merge)
manifest_code  db70da7387e2aa64ae4c4686a2c067cd9ad39164a2788becd1b2b7b8d0133839
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
hotfix         applied, dbcache 5408a3ff9afa…, export 2026-12-22T01:34:11Z (world:questie @ 5a68449, pin_mismatch disclosed)
live_http      200 https://notthott.weedlun.me
verdict        MATCH
```

Scope: only the four RED-12 criteria + light YELLOW spot-checks. Full round-12 sweep NOT re-run.

## RED re-attack — all four verified FIXED

### RED-1: /dungeons discoverable — FIXED
- `/dungeons` → HTTP 200 on the public URL.
- Nav: home page carries 2× `href="/dungeons"` links; top nav "Dungeons" present on detail pages.
- Search: `GET /api/v1/search?q=deadmines` returns a `kind: "dungeon"` result (`/dungeons/36`) alongside item/spell/object hits.
- Zone path: dungeon detail rows carry a Zone field joined via Map.AreaTableID where the row has one (e.g. Ahn'Qiraj Temple → "Ahn'Qiraj (ID 3428)"); honest "not available — The client Map row records no AreaTableID (0)…" where absent (Deadmines).
- Index enumerates 48 distinct `/dungeons/<id>` links.

### RED-2: level range + group size from GroupFinderActivity — FIXED
- All 48 dungeon pages: 44 render a level range + group size; 4 render an explicit honest gap ("not available — …").
- Deadmines: `Level range 17–26`, `Group size 5 players`; API `/api/v1/dungeons/36` fields `min_level=17, max_level_suggestion, max_players=5, group_finder_activities` — matches the land card's live-verify.
- Spot-checked render (Ahn'Qiraj Temple): `Level range 60`, `Group size 40 players · 25 players`.

### RED-3: no raw enum in reading path — FIXED
- `(raw` / "(raw ID" absent from all 48 dungeon pages and from `/api/v1/dungeons/36` JSON.
- Instance type decoded to words ("dungeon", "raid") with the numeric ID kept as a separate labeled field (`instance_type_id`), not interpolated into prose.

### RED-4: `.pin-note` hidden outside the disclosure — FIXED
- All 48 pages: `.pin-note` sits inside the collapsed `<details>` "Where this came from" disclosure (`open=false`, `pin.closest('details')` non-null, 0 pages with a pin outside a details).
- First probe showed `display:block` via getComputedStyle — false alarm; computed style ignores `details` collapse. Verified collapsed in live DOM.

## YELLOW spot-checks (from round 12)
- Loot reason: Deadmines shows "Loot — not available — no loot source is read for dungeon pages; no loot is synthesised or guessed." Reads true, still honest. No change needed.
- Entrance gap: still no entrance/location field on pages where the data has none; disclosed as a gap rather than invented. Unchanged, still acceptable.
- Duplicate encounter names / DifficultyID: Deadmines 8 encounters, 0 duplicate names, no DifficultyID surfaced in reading path. Not re-swept across all 48 (out of round-13 scope).
- Provenance drawer: build banner + "Where this came from" present on every page sampled; world-layer pin_mismatch (69893 vs 71542) disclosed inside the pin note. Provenance still reads true.
- Observation (WHITE, not a ticket): "40 players · 25 players" on raid pages concatenates multiple GroupFinderActivity sizes without labeling which is which; a player can misread it. Cosmetic ambiguity, honest values.

## Impeccable design gate
- Detector: impeccable 4.13.20. 4 runs, 0 findings:
  - /dungeons @ 1440x900 → 0; /dungeons @ 390x844 → 0
  - /dungeons/36 @ 1440x900 → 0 (first attempt HTTP 429'd by the server rate limiter, retried after 65s → 0); /dungeons/36 @ 390x844 → 0
- Mobile 390 live DOM on /dungeons/36: scrollWidth 390 == clientWidth 390, no horizontal overflow.

## Verdict

**PASS.** All four QA-12 REDs verified fixed on deployed sha `db70da7` (gate MATCH). Zero new RED/YELLOW tickets. One WHITE observation recorded above (raid group-size concatenation) — grumbling, not a ticket.

Checks run: 4 RED criteria × (index + 48 pages + API + search + nav), 4 YELLOW spot-checks, 4 detector runs + 1 mobile DOM probe.
