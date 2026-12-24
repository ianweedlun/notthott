# QA-UX-ROUND-33 — Reputation R3 re-attack on the deployed build

Date: 2026-12-23
Scope: adversarial re-attack of Reputation R3 (t_0a56f66c, PR #111) against the deployed site: /quests/6, /quests/822, /quests/1 rep rendering + drawer, derived provenance pins, openapi quest contract, SSR/JS-off parity, 390px, impeccable, full test suite. (Card was numbered 32; `QA-UX-ROUND-32.md` already exists on main as a mislabeled stray copy of the ROUND-29 report — landing-stash renumbering fallout, flagged below — so 33 is the next free number.)

## Deploy gate header

```
deployed_sha   be2a568edea073ccf534dc01b4c23cf5a1c5fa3f9ad7efb6dcd61e348472fef9
target_sha     be2a568edea073ccf534dc01b4c23cf5a1c5fa3f9ad7efb6dcd61e348472fef9
manifest_code  be2a568edea073ccf534dc01b4c23cf5a1c5fa3f9ad7efb6dcd61e348472fef9
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

deployed = target = be2a568 (PR #111 squash, R3 landed). Manifest cross-checked live: `code.sha` matches, build 1.60.1.71542 / enUS.

## Acceptance checks (all against be2a568)

### /quests/6 — Oracle rep row
- **Exactly ONE rep row** in the page (`.frow` with "Reputation reward"): 1. No duplicate from the two historical append sites. (The string "Reputation reward" appears twice in HTML: once as the row label, once inside drawer prose "…shown in the Reputation reward row" — not a second row.)
- Row renders a **linked list**: `<ul><li><a href="/factions/72">Stormwind</a> (faction ID 72): 75</li></ul>`. Not a comma-blob, not raw `[[72,150]]`.
- Drawer pair-level diff with names: `<li><a href="/factions/72">Stormwind</a> (faction ID 72): chosen 75 · also in world:polestar 150</li>`.
- Whole-list-comparison statement present in drawer: "Chosen (world:questie, build 1.60.1.69893) and also-in (world:polestar, build 1.60.1.71346) are whole-list comparisons from the Oracle ledger, not per-faction alternatives…".
- Raw `[[72,150]]` appears only inside the `<details>` "Raw ledger" sub-disclosure (2 occurrences, both inside the drawer disclosure region; zero in the field row).

### /quests/822 — five pairs as list
- Exactly 1 rep row; five linked `<li>`: Horde 67 (12.5), Undercity 68 (12.5), Orgrimmar 76 (50), Thunder Bluff 81 (12.5), Darkspear Trolls 530 (12.5) — each an `<a href="/factions/{id}">`, not a comma-blob.
- Drawer pair-diffs: Orgrimmar "chosen 50 · also in world:polestar 75"; the other four "chosen 12.5 · not in the world:polestar list".
- Build-pin gap note intact: "This quest is in the QuestieDB import but not in this client export's QuestV2 table (build pin gap: 1.60.1.69893 vs 1.60.1.71542)."

### /quests/1 — honest empty voice (unchanged)
- Exactly 1 rep row, field value: `<span class="missing">not available</span> — No layer records a reputation reward for this quest in the Oracle synthesis.` Unchanged from R3 spec. No raw pairs, no ledger sub-disclosure.

### Derived provenance row
- Named rep provenance populated with real pins, no `—` blanks: `build 1.60.1.71542 · locale enUS · status available` on /quests/6 and /quests/822 drawers.
- API: `GET /api/v1/quests/6` → `reputation_reward_named = [{faction_id:72, faction_name:"Stormwind", amount:75}]`; `GET /api/v1/quests/1` → named block `{layer:"derived", build:"1.60.1.71542", locale:"enUS", status:"not_available", reason_code:"reputation_not_registered"→`reputation_not_recorded`, reason:"No layer records a reputation reward for this quest in the Oracle synthesis."}`.

### API contract (openapi.json served live)
- `QuestRecord.fields` carries exactly three rep properties: `reputation_reward` (v2 raw pairs), `reputation_rewards` (Oracle raw chosen pairs, "Oracle mode only"), `reputation_reward_named` (named mirror, derived build+locale pin contract documented). **No third "both layers" array.**
- `reputation_reward_named` items schema: `{faction_id:int, faction_name:string|null, amount:number|int|null}` — matches live payload shape exactly.
- Path surface: `/api/v1/factions/{factionId}` and `/api/v1/factions/{factionId}/quests` both present (R2's paths retained).

### Faction link targets (walk the links, not just the row)
- All six rep-row link targets 200: /factions/72, 67, 68, 76, 81, 530.

### Regression: SSR/JS-off parity
- All lists/links/diffs are server-rendered — present in raw HTML fetched with plain curl (all evidence above is from raw HTML).
- Chromium with script execution disabled: /quests/6 renders 1 rep row with the `/factions/72` link. Parity holds.

### Regression: 390px
- `documentElement.scrollWidth` 375 vs 390 viewport on all three pages — no horizontal overflow.

### Impeccable detector (bundled CLI, live URLs, TMPDIR=/tmp/imp-tmp)
- /quests/6: clean [] at 1440x900 and 390x844.
- /quests/822: clean [] at 1440x900 and 390x844.
- /quests/1: 1 advisory `em-dash-overuse` ("10 em-dashes in body text") at both widths — **pre-existing, triaged in the R3 landing round**: verified identical on pristine origin/main, q1 copy is unchanged per this card's acceptance ("unchanged honest voice"). Carried, not a new finding.

### Test suite
- Fresh worktree at be2a568: `python3 -m unittest discover -s tests` → **Ran 686 tests in 210.896s — OK**, 0 skips.
- `toolkit/tests/test_openapi_contract.py` surface set includes both R2 faction paths (lines 108–109); contract module 28 tests OK.

## Probe pacing
429 limiter carried behavior: all probes run sequential with ≥250 ms spacing; no 429s hit this round. Not re-filed (known carried).

## Verdict

**PASS — 0 RED / 0 new YELLOW.**

Counts: 0 RED, 0 YELLOW (new), 1 GREEN-adjacent process observation below, 1 carried advisory (q1 em-dash, triaged, pre-existing), ~30 checks executed.

## Process observations (not defects against the deployed build)

- **[YELLOW-process] `QA-UX-ROUND-32.md` on main (be2a568 tree) is a mislabeled duplicate of the ROUND-29 report** (`# QA-UX-ROUND-29 — Re-attack QA23-RED-1…`), dating from the landing branch-switch stash note on t_9b95e2b7 ("Leftover identical worker files (QA-UX-ROUND-29/31.md) stashed"). Harmless to the site but it burns the number 32 and confuses round accounting. Suggest a tiny docs-only cleanup card: delete `QA-UX-ROUND-32.md` (ROUND-29 already exists as its own file). Filed here, not as a separate board card — owner can cut it if they want the number back.
