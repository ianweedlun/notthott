# QA-UX-ROUND-24 — spell tooltip P1.1 first slice (live)

Date: 2026-12-22 · QA: dwight · Verdict: **PASS** (1 YELLOW, 1 WHITE, 0 RED)

## Deploy-SHA gate header (check-sha.sh, verbatim)

```
deployed_sha   b1d68dd0599c3b047899709e5d312e47c6dbc4c4561ab160d558185817a796b9
target_sha     b1d68dd0599c3b047899709e5d312e47c6dbc4c4561ab160d558185817a796b9
manifest_code  b1d68dd0599c3b047899709e5d312e47c6dbc4c4561ab160d558185817a796b9
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Slice commit: b557234 → PR #83 squash 39cfe20 (contained in deployed b1d68dd, which also
carries PR #84 ask-graphics Card B — unrelated surface). Data provenance: build
1.60.1.71542, enUS, hotfix dbcache applied (sha 5408a3ff…, from `/api/v1/spells/87`).

**Round-number note:** `git log --all` tops out at QA-UX-ROUND-20, but
QA-UX-ROUND-21.md exists uncommitted on disk (model-viewer round, t_125af438), so this
round takes 22.

**Contract note:** QA'd against the AMENDED contract (ORACLE.md rules v1.2, PR #59 +
slice-card Amendments 1+2), per the pre-round board comment — NOT the original
docs/evidence/SPELL-TOOLTIP-BRIEF.md §2.6 rows. The original "$x1/$27648s1 stay raw" row is superseded.

## Detector (impeccable, live URL)

Version: bundled CLI, `--json`, TMPDIR=/tmp/imp-tmp.

| URL | 1440x900 | 390x844 |
|---|---|---|
| /spells/87 | 0 findings | 0 findings |
| /spells/21992 | 0 findings | 0 findings |
| /spells/1 | 0 findings | 0 findings |

Note: the standing 390px `footer > div` padding finding from the 2026-12-22 baseline is
GONE — footer now passes at 390.

## Checklist results (brief §3, amended)

### /spells/87 (Windwalk)
- Hero: two lines, `Attack speed increased by 50 %` / `Movement speed increased by 25 %`,
  zero raw `$sN`. \r\n line breaks preserved.
- Chips (2): `client:SpellEffect.EffectBasePointsF · spell 87 · slot 0/1 · 1 row agrees ·
  difficulty 0 (base/all) · build 1.60.1.71542 · enUS · dbcache applied` — full provenance
  in title attr (accessible name).
- Panel header exactly `2 found · 2 resolved · 0 unresolved`; 2 rows, both resolved.

### /spells/21992 (Thunderfury) — amended contract
- Hero Description: `dealing 300 [chip] Nature damage`, `Nature resistance by -25 [chip]`,
  `Affects 5 [chip] targets` ($x1→EffectChainTargets), `slowing its attack speed by -20
  [chip] % for $d (not resolved — duration not wired)`. AuraDescription:
  `Nature resistance reduced by -25 [chip].` — **$x1=5 and $27648s1=−20 both resolved,**
  matches v1.2 + Amendment 2. No slot-2 invented hero line.
- Chips (5): 3× EffectBasePointsF slot 0/1, 1× `EffectChainTargets · slot 0`, 1×
  cross-spell `spell 21992 → spell 27648 · slot 0` (two-spell provenance in one chip —
  both IDs named, satisfies 3B).
- Panel header exactly `5 found · 4 resolved · 1 unresolved`; rows: $s2=300, $s1=−25,
  $x1=5, $27648s1=−20, `$d · not resolved — duration not wired`; plus audit-only row
  `effect slot 2 · 0 · not referenced by text` (no invented hero line). Only $d raw —
  matches "only $d unresolved" recompute. Footer names both `not resolved` and
  `not in export` as distinct outcomes.
- The implementation matches rules v1.2, not the old brief. ✓ (the RED the comment asked
  me to check for does not exist)

### /spells/1 (Word of Recall (OLD))
- One `empty — present, no text` hero state (not three dupes, not a blank block); field
  grid shows `(empty)` for subtext/aura_description with `client:Spell.*` sources; no
  template-variables panel; **no "not in export"** anywhere for the existing row. ✓

### State separation (live probes)
- True zero: /spells/8596 (Heal your target for $s1, EffectBasePointsF=0) → hero `for 0
  [chip]`, panel `$s1 · 0 · … 1 row agrees` — zero not treated as missing. ✓
- Difficulty-0 scoping (6C+7B): /spells/7393 (multi-row slot 0, differing base points
  across difficulties) → resolves 30000 with `1 row agrees · difficulty 0 (base/all)`
  context label; no "ambiguous slot" wording. ✓ Fixture #13 amendment verified live.
- `not in export` (tokens, no SpellEffect row): queried the pinned export —
  **0 spells** have a `$sN` in Description_lang without a SpellEffect row, so the state
  cannot occur on live data. Covered by synthetic fixture (9101) in
  toolkit/tests/test_spell_tooltip.py, CI green on 39cfe20. Recorded, not a defect.
- ScalingClass≠0: no such row in this pin (brief §3 anticipated this); test-covered.
- $x1 never silently mapped: raw `$x`-class tokens only appear where intended ($d on
  21992 + raw source listings in the field grid, which correctly show the un-substituted
  client text). ✓

### Counts/copy/provenance
- Panel counts are distinct tokens (87: 2/2/0, 21992: 5/4/1, 1: panel omitted). ✓
- $s1 in 21992 appears in Description AND AuraDescription; one panel row; both hero
  occurrences resolved with the same value/chip. ✓
- No "N shown of N found" header anywhere. ✓
- All chips name client paths + build/locale/dbcache; no world-layer text in hero/panel. ✓

### Layout/a11y/390
- Chromium emulation 390×844 on /spells/21992: scrollWidth 390 == viewport (no overflow);
  18 links/buttons, **0 under 24px**; detector clean at both widths on all 3 pages.
- Unresolved state is text ("not resolved — duration not wired"), not color-only. ✓
- Console: zero resources ≥400 (page is server-rendered, no failed requests); no console
  errors on load.

### Determinism/regression
- Byte-identical HTML on immediate re-fetch for 87, 21992, 1. ✓
- API unchanged: `/api/v1/spells/87` keys = availability, build, exported_at, fields,
  gaps, hotfix, id, kind, layers, missing, provenance — pre-slice shape; description
  still raw (`…$s1%…`), no new fields. openapi at `/api/v1/openapi.json` = 200 JSON,
  14 paths, parses. (Root `/openapi.json` is 404 — the doc lives under /api/v1; not a
  regression, noting the URL so future cards cite the right one.)
- Ask: `spell 87` → "Attack speed increased by 50%, Movement speed increased by 25%" ✓.
  `spell 21992` → resolves $sN (300 / −25) and explicitly names `(unresolved: $x1,
  $27648s1, $d)` — see YELLOW-1. test_ask.py CI green on the merge commit.
- Embed tooltip: out of scope for P1.1, not claimed. ✓ (brief §3 row satisfied by record)
- Spot checks /quests/25, /items/19019, /npcs/4949 → all 200, normal render (no
  QA-11/12/13 regression signs).

## Tickets

### YELLOW-1 — ask headline lags the page on $x1/$27648s1 (cross-surface inconsistency)
- Where: `/api/v1/ask?q=spell 21992` vs `/spells/21992`, deployed b1d68dd.
- Repro: ask returns `Affects $x1 targets … by $27648s1% for $d. (unresolved: $x1,
  $27648s1, $d)` while the record page resolves $x1→5 and $27648s1→−20 per ORACLE v1.2.
- Expected: ask and page agree (either both resolve or both name the gap). Actual: page
  v1.2, ask pre-v1.2. Not a slice violation — the card scope said "record page ONLY, no
  API change" and the checklist row only requires ask to resolve $sN + name unresolved
  tokens (it does) — but the two surfaces now contradict each other on the same spell.
- Fix shape: wire $xN/$27648s1/difficulty-0 into the ask headline resolver next slice
  (ask.py already touched by this slice). No invented numbers — same rules, same chips.

### WHITE (discarded)
- Headless probe title shows "🐴 Thunderfury" — known harness emoji-title trap
  (qa-harness-pitfalls), not a site bug. Real title is correct.

## Evidence
- Detector JSON: `[]` × 6 runs (3 URLs × 2 viewports), exit 0.
- DOM excerpts quoted above from live HTML fetched at 2026-12-22 ~23:19–23:3x UTC-5;
  fixture probes 8596/7393/9101-9103; export queries against
  /home/ian/notthott-data/wowf-1.60.1.71542.sqlite (read-only).
- Fixture SQL used: none (all probes are real export rows).

## Verdict
**PASS.** The first slice does what the amended contract demands: $sN resolved with full
provenance chips, $xN→EffectChainTargets, cross-spell −20 with two-spell chip, difficulty-0
scoping, true zero preserved, $d honestly raw, no invented lines, API byte-compatible,
detector clean at both widths, deterministic reloads. One YELLOW (ask/page inconsistency)
filed for the next slice.
