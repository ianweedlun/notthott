# docs/evidence/SPELL-TOOLTIP-BRIEF.md — resolved spell tooltips: measured feasibility, render contract, acceptance

Status: **brief for P1.1; FIRST SLICE SHIPPED** — QA-24 PASS (1 YELLOW: ask headline for 21992 still names $x1/$27648s1 unresolved while the page resolves them per ORACLE.md rules v1.2 — cross-surface fix carded, ask.py, next slice). Live: https://notthott.weedlun.me/spells/21992 (deployed `b1d68dd`, slice `39cfe20`, PR #83). §2.6 rows requiring $x1/$27648s1 raw are superseded by ORACLE.md rules v1.2 (PR #59) + slice-card Amendments 1+2.
Date: 2026-12-22. Card: `t_f648ca87`.
Anchor: client build **`1.60.1.71542`**, locale **enUS**, product **wowf**, deployed main **`5c14ae9`** at briefing (repo main at briefing: `0ae3dfa`).
Measured against the private pinned export **`/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`** (156,950,528 B, opened read-only).

**Text rule for this file:** no extracted spell text values are quoted. No world-layer text is used. Names are deliberately omitted; records are identified by ID and role. All numbers are counts or structural facts from the pinned DB. Placeholder names (`$s1`, `$x1`, …) are token syntax, not text values.

---

## 0. Answer in one paragraph

The `$sN` class is feasible now: **14,031 of 14,160 `$sN` occurrences (99.1%) resolve deterministically** from `SpellEffect.EffectBasePointsF` under a strict rule — one distinct value per `EffectIndex` across all rows for the spell, with `ScalingClass = 0` — and the current implementation already enforces that rule. The unresolved tail is **129 occurrences across 100 spells** (113 slot-absent, 16 ambiguous-value); 7 spells have `$sN` tokens but no resolvable slot. Everything else is not resolvable from `SpellEffect` alone: `$x1` (138 occurrences), `$27648s1` (2, cross-spell), `$d` (4,443), and 14,690 occurrences of other token types. `$d` has a complete duration dictionary for every nonzero `DurationIndex` (15,676 rows; the 17,491 zero-index rows are the explicit “no duration” sentinel), but the current resolver does not implement that join. The hero can therefore ship resolved `$sN` effect lines now; the template-variables panel must be corrected from “N shown of N found” to found/resolved/unresolved with honest per-cause states. Full tooltip parity is not available from these tables alone and needs ORACLE rulings on `$x1`, cross-spell references, duration field precedence, and amount-column precedence.

---

## 1. What the held tables give us

### 1.1 Pin and method

- Source: `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`, opened `mode=ro`. No writes, no export edits, no expected-CSV edits.
- `_meta` (all rows read):

| key | value |
|---|---|
| `build_version` | `1.60.1.71542` |
| `locale` | `enUS` |
| `product` | `wowf` |
| `schema_version` | `2` |
| `tool_version` | `v0.2.0` |
| `exported_at` | `2026-12-22T01:34:11Z` |
| `source` | `local` |
| `dbcache_status` | `applied` |
| `dbcache_sha256` | `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf` |
| `defs_wowdbdefs_commit` | `3a7954cfb8ee4f1132c83cd1859753294ee8964b` |
| `defs_sha256` | `b1599503477195004b00481ba8e77a0a1f9ae150adce6e9e659885c24d94eef1` |
| `build_key` | `8974db196b2e67b4609f41ce1a88f552` |
| `tables_ok` / `tables_failed` | `1161` / `0` |

- `sqlite_master` lists **1,165 tables** (1,161 DB2 data tables per `_tables`, plus 4 exporter-metadata tables). This brief uses only the spell tables named below plus `Spell`/`SpellName` for context.
- The task shorthand “Cooldowns / Range / Duration” maps to the actual tables **`SpellCooldowns` / `SpellRange` / `SpellDuration`** in this export.
- Method: `count(*)`, `count(distinct …)`, null/empty counts, group-by ambiguity checks, and the same token regex the app uses (`toolkit/notthott/ask.py:_PLACEHOLDER_RE`). No text values were copied out. World layers were not queried.

### 1.2 Table census

| table | rows | distinct keys / spells | what it can supply | measured notes |
|---|---:|---:|---|---|
| `Spell` | 33,188 | 33,188 IDs | spell text fields (`Description_lang`, `NameSubtext_lang`, `AuraDescription_lang`) | 0 NULLs in all three; empty strings: Description 14,817; NameSubtext 28,402; AuraDescription 24,955 |
| `SpellName` | 33,191 | 33,191 IDs | display name | 0 NULLs; 13 empty names; 3 IDs not in `Spell`; 0 `Spell` rows without a `SpellName` row |
| `SpellEffect` | **44,526** | 33,174 distinct `SpellID` | effect rows / effect amounts | 44,335 distinct (`SpellID`,`EffectIndex`) groups; 180 groups with >1 row; 5 groups with >1 distinct `Effect` type; 38 groups with >1 distinct `EffectBasePointsF` across **32 spells**; 0 rows with `ScalingClass != 0`; 2,458 negative values; 16,593 zero values; 2,069 distinct amounts; 0 NULLs in `SpellID`/`EffectIndex`/`EffectBasePointsF`; `EffectIndex` 0–29 (30 distinct) |
| `SpellMisc` | **33,167** | 33,056 distinct `SpellID` | per-spell indices (cast/duration/range), icon FDID, attributes | `CastingTimeIndex`, `DurationIndex`, `PvPDurationIndex`, `RangeIndex` are non-null in all 33,167 rows; 135 `Spell` rows without a `SpellMisc` row; 3 `SpellMisc` spells not in `Spell` |
| `SpellCastTimes` | **73** | 73 IDs (range 1–670) | cast-time dictionary | 71 rows `Base != 0`, 68 `Minimum != 0`, 2 both zero; 57 distinct `CastingTimeIndex` values referenced; all 33,164 nonzero indices resolve, 3 rows use index 0 (sentinel) |
| `SpellDuration` | **137** | 137 IDs (range 1–1634) | duration dictionary | 134 rows `Duration != 0`, 134 `MaxDuration != 0`, 9 `DurationPerLevel != 0`, 12 `DurationPerResource != 0`; 109 distinct `DurationIndex` values referenced; all 15,676 nonzero indices resolve, 17,491 rows use index 0 (sentinel) |
| `SpellRange` | **61** | 61 IDs (range 1–585) | range dictionary | 60 rows `RangeMax_0/1 != 0`, 22 `RangeMin_0/1 != 0`; 56 distinct `RangeIndex` values referenced; all 33,157 nonzero indices resolve, 10 rows use index 0 (sentinel) |
| `SpellCooldowns` | **4,589** | 4,588 distinct `SpellID` | cooldown rows | 1 spell has >1 row; `RecoveryTime != 0` in 624 rows, `StartRecoveryTime != 0` in 3,177, `CategoryRecoveryTime != 0` in 1,853 — which field is the tooltip value is an ORACLE question |
| `SpellLevels` | **13,195** | 13,195 distinct `SpellID` | level/rank metadata | one row per spell, all `DifficultyID = 0`, 0 spells with >1 row; `MaxLevel != BaseLevel` in 3,215 rows; `SpellLevel != BaseLevel` in 9,010 |

Context only, not relied on here: `SpellRadius` (54 rows) and `SpellEffectNames` (342 rows / 342 distinct `EnumID` / 180 distinct `Effect` values in `SpellEffect`). The brief does not use effect-name text; the held tables named in the task do not provide a dependable effect-name join.

**Lookup-dictionary finding (important):** the three small lookup tables are dictionaries, not per-spell records. `0` is an explicit “none” sentinel and is deliberately absent from the lookup ID ranges (min IDs are 1). Every **nonzero** `CastingTimeIndex`, `DurationIndex`, and `RangeIndex` in `SpellMisc` resolves; the “missing” counts are entirely zero-sentinel rows:

| index | `SpellMisc` rows with 0 | nonzero rows | nonzero rows missing from lookup |
|---|---:|---:|---:|
| `CastingTimeIndex` | 3 | 33,164 | 0 |
| `DurationIndex` | 17,491 | 15,676 | 0 |
| `RangeIndex` | 10 | 33,157 | 0 |

So duration/cast/range data are present for every spell that carries a nonzero index; the gap is token semantics/implementation, not missing dictionary rows.

### 1.3 `$sN` resolution: what is deterministic

The app’s rule (`toolkit/notthott/ask.py:spell_effect_values`, used by the record page and the Ask headline):

- Token grammar: `$sN` where N ≥ 1 maps to effect slot `N-1`; an optional leading digit group makes a cross-spell reference (e.g. `$27648s1`), which is never substituted by the same-spell resolver; bare `$x` tokens are separate.
- For each spell, group `SpellEffect` rows by `EffectIndex`; collect `EffectBasePointsF` and `ScalingClass`.
- A slot is usable only when it has **exactly one distinct `EffectBasePointsF`** across all its rows **and** no row has `ScalingClass != 0`.
- `$sN` is emitted only for usable slots; the value is formatted as an integer when integral, otherwise compact float. Anything else is omitted and reported unresolved.

This is deterministic: same DB + same rules → same output. It is not “always resolvable”; it is a strict uniqueness rule that refuses to pick among conflicting rows.

Measured on the pin:

| measure | value |
|---|---:|
| `SpellEffect` rows | 44,526 |
| distinct spells with ≥1 effect row | 33,174 |
| distinct (`SpellID`,`EffectIndex`) groups | 44,335 |
| groups with >1 row | 180 |
| groups with >1 distinct `Effect` type | 5 |
| groups with >1 distinct `EffectBasePointsF` | 38 (across 32 spells) |
| rows with `ScalingClass != 0` | 0 |
| negative / zero / distinct amount values | 2,458 / 16,593 / 2,069 |
| `$sN` token occurrences in spell text | 14,160 |
| `$sN` occurrences resolved | 14,031 (99.1%) |
| `$sN` occurrences not resolved | 129 (113 slot-absent + 16 ambiguous-value) |
| unique unresolved `$sN` tokens / spells affected | 106 / 100 |
| spells with ≥1 `$sN` token | 9,770 |
| spells with ≥1 resolvable effect slot | 9,707 |
| spells with ≥1 unresolvable token of any type | 7,778 |
| spells with `$sN` tokens but 0 resolvable slots | 7 |
| spells with 0 resolvable slots overall | 38 |

Most spells have 1–2 resolvable slots; the tail includes 21 spells with 7, 29 with 8, and a few with up to 30. The 129 unresolved occurrences are 113 “slot does not exist for this spell” and 16 “slot exists with differing values”; no occurrence is blocked by scaling because `ScalingClass` is 0 everywhere in this pin.

`$s1`/`$s2`/`$s3` dominate: 10,832 / 2,584 / 629 occurrences. Higher tokens are rare: `$s4` 72, `$s5` 28, `$s6` 3, `$s7` 3, `$s9` 2, and `$s10`/`$s11`/`$s12` 1 each; `$s8` has 0. There are also 4 `$s0` occurrences — an invalid slot reference under the N−1 mapping (it would mean slot −1), so it must stay unresolved, not be clamped to slot 0. This is a small edge case worth an explicit test.

### 1.4 What cannot be resolved from `SpellEffect` (and what would be needed)

| token | occurrences | spells | current behavior | why it is not resolvable from `SpellEffect` alone | route |
|---|---:|---:|---|---|---|
| `$x1` | 138 | 138 | not substituted; reported unresolved | semantics/source are not defined in the app or the held tables | ORACLE ruling; do not guess **— AMENDED 2026-12-22 (rules v1.2, card t_c8964228): ruled $xN → SpellEffect.EffectChainTargets (mapped; evidence 18/18 pages, Wowhead /forever + ForeverDB) — see ORACLE.md "spell tooltips, rules v1.2". The row text above is the original dated record and is superseded, not rewritten.** |
| `$27648s1` | 2 | 2 | not substituted | cross-spell reference; needs another spell’s slot plus a recursion/precedence rule | ORACLE ruling |
| `$d` | 4,443 | 4,443 | not substituted | duration is not a `SpellEffect` amount; it needs `SpellMisc.DurationIndex` → `SpellDuration` (complete for nonzero indices) | ORACLE/product ruling on field + token mapping; then implement |
| other `$…` tokens | 14,690 total, including the three rows above | — | not substituted | 2,085 distinct other token strings; namespaces such as `$t1`, `$m1`, `$w1`, `$o1`, `$l`, `$a1`, `$j1`, `$h`, `$P`, `$S1`, `$M1` are undocumented in code | ORACLE/data-dictionary ruling; most are out of scope for P1.1 |

Top other-token occurrences (for scope triage, not resolution): `$t1` 1,407; `$m1` 686; `$w1` 637; `$t2` 556; `$o1` 421; `$m2` 332; `$l` 321; `$a1` 217; `$j1` 212; `$h` 189; `$w2` 161; `$b1` 156; `$P` 146; `$M1` 130; `$o2` 132; `$u` 109; `$q2` 105; `$n` 103; `$S1` 97; `$m3` 88; `$e` 55; `$w3` 54; `$t3` 53; `$d1` 53; `$a` 45; `$g` 43; `$L` 38; `$t` 38.

Matching is case-sensitive: `$S1` (97) is not treated as `$s1`; `$M1` (130) is not `$m1`. The app does not attempt to map them.

**Amount-column caveat (not a token issue):** the resolver uses only `EffectBasePointsF`. In the same 44,526 rows, 16,585 have `EffectBasePointsF = 0` while `EffectAmplitude` / `EffectChainAmplitude` / `EffectRealPointsPerLevel` / `EffectPointsPerResource` is nonzero, and 27,876 have a nonzero base amount plus a nonzero alt column. `EffectChainAmplitude != 0` in 44,452 rows, so it is mostly a multiplier/default, not a substitute amount. Whether `0` means a true zero or a missing amount, and which alt column is authoritative when both are populated, is an ORACLE data-precedence question (§7), not something the renderer may decide.

### 1.5 Empty vs missing at scale

The house distinction is load-bearing and the current UI does not always honor it:

| state | definition | measured in this pin |
|---|---|---|
| `empty` | row exists, value is `""` (blank string, not NULL) | `Spell.Description_lang` 14,817; `NameSubtext_lang` 28,402; `AuraDescription_lang` 24,955; `SpellName.Name_lang` 13 |
| `missing` | no row / column absent from the export | 135 `Spell` rows without `SpellMisc` (9 have tokens); 17 `Spell` rows without `SpellEffect` (1 has tokens); 13 have neither; 3 `SpellEffect` spells not in `Spell`; 3 `SpellMisc` spells not in `Spell`; 3 `SpellName` IDs not in `Spell` |
| NULL | SQL NULL | 0 in all three `Spell` text columns and in `SpellName.Name_lang`; 0 in the key `SpellEffect` columns |

There are no NULLs in the spell text columns in this pin: “missing” is row absence, not NULL. The current page labels unresolved tokens “not resolved in this view” and does not distinguish absent rows from ambiguous values; the empty record separately uses “empty — present, no text”. The render contract in §2.5 separates all three.

### 1.6 The three reference records

Identified by ID and role only; no names or text are quoted.

| record | role | `SpellEffect` rows | distinct tokens | token occurrences | resolved | unresolved | text fields | `SpellMisc` | expected panel copy |
|---|---|---:|---:|---:|---:|---:|---|---|---|
| **87** | resolved | 2 (slots 0, 1) | 2 (`$s1`, `$s2`) | 4 (2 per line across Description + AuraDescription) | 2 | 0 | Description and AuraDescription carry the two tokens; NameSubtext is `""` | present | **2 found · 2 resolved · 0 unresolved**; 2 rows, both resolved |
| **21992** | templated | 3 (slots 0, 1, 2) | 5 (`$s1`, `$s2`, `$x1`, `$27648s1`, `$d`) | 6 (5 in Description, 1 in AuraDescription) | 2 (`$s1`, `$s2`) | 3 (`$x1`, `$27648s1`, `$d`) | Description and AuraDescription carry tokens; NameSubtext is `""` | present | **5 found · 2 resolved · 3 unresolved**; 5 rows, 2 resolved / 3 unresolved with distinct causes |
| **1** | empty | 1 (slot 0) | 0 | 0 | 0 | 0 | all three text fields are `""` (present, no text) | present | panel omitted (0 found); record-level empty state; per-field empty states in the grid |

Notes:

- 87 has two effect rows and two distinct tokens; both resolve. Its Description and AuraDescription are the same two-token line; the hero must not print duplicate lines for identical adjacent text (see §2.2), while the audit panel notes the field duplication.
- 21992 has three effect rows (slot 2 is an unreferenced zero). Two tokens resolve; three do not. The third effect row is not a token and must not be invented as a line.
- 1 has one effect row but no tokens at all; it is the “empty text” record, not a “missing data” record. Its `Spell` row exists, so the correct state is `empty`, never `not in export`.
- The current live pages show: 87 “2 shown of 2 template variables found” with both values; 21992 “5 shown of 5 … found” with 2 values and 3 “not resolved in this view”; 1 no template panel and three “empty — present” occurrences. The “5 of 5” copy is the defect the contract corrects.

### 1.7 Feasibility read-out

- **$sN hero:** ship-ready for 99.1% of occurrences, with an honest unresolved tail. The main work is rendering/chips/state copy, not new data acquisition.
- **Full tooltip parity:** not available from these tables. `$x1`, cross-spell references, and most other tokens need semantics/precedence rulings; `$d` needs a field/token decision plus an implementation. Cast/duration/range dictionaries are complete for nonzero indices, so those are implementable once the token mapping is approved.
- **Coverage nuance:** 9,707 spells have ≥1 resolvable effect slot, but only 9,770 have any `$sN` token and 100 have an unresolved `$sN`. Resolution rate is occurrence-weighted (14,031/14,160), not spell-weighted; do not describe it as “99% of spells”.
- **No effect-name lines:** the held tables named in the task do not include a dependable effect-name join. The hero’s “effect lines” are the spell’s text lines with placeholders resolved; unreferenced effect slots stay in the audit panel, not invented lines.

---

## 2. Render contract for bender

### 2.1 Surfaces and scope

- **In scope:** the `/spells/{id}` record page hero card (`.ttcard`) and the template-variables panel (`.effects`) on that page, including the three reference records and the fixtures in Appendix A.
- **Shared helper:** the renderer must preserve the semantics of `ask.spell_effect_values` / `ask.render_placeholders` (same-spell `$sN` only; cross-spell and bare tokens unresolved; ambiguous/scaling slots omitted). The current helper returns `{token: value}` only; it does not expose slot/row-count metadata. Bender must either extend it (keeping the existing return shape/tests green) or add a metadata-only helper that uses the same rules. Do not reimplement ambiguity logic with different rules.
- **Out of scope unless the owner rules otherwise:** search hover tooltips, the `/embed/tooltips.js` tooltip, API JSON changes, the Ask headline (it already resolves `$sN` and appends unresolved tokens — keep it consistent), effect-name lines, and corrections flow.
- The page is server-rendered. The API `/api/v1/spells/{id}` currently returns raw fields only (name/subtext/description/aura_description) with no effect values or resolved lines. P1.1 should not change the API contract unless the owner rules; the embed tooltip consumes that API and therefore will not show resolved lines automatically. Record-page-only is the default scope; flag the embed/API scope question in §7.

### 2.2 Hero: resolved effect lines in precedence order

- **Line order:** `Description` → `NameSubtext` (only if non-empty and not identical to Description) → `AuraDescription` (only if non-empty and not identical to the preceding line). This is the client’s stored line order; do not reorder by effect type, because the held tables do not provide dependable effect names.
- **Within a line:** left-to-right token order. Resolve every `$sN` that the resolver can resolve; replace it with its value and source chip. Leave unresolved tokens raw and attach a status tag. Do not hide, reorder, deduplicate across unrelated lines, or guess.
- **Identical adjacent lines:** if AuraDescription is byte-identical to Description (as for 87), render one line and mark the field duplication in the audit panel; do not print the same line twice in the hero.
- **Empty record:** if all three text fields are `""`, render one record-level `.empty-note` reading “empty — present, no text”. Do not emit three duplicate empty paragraphs, and do not render a template panel (0 tokens). The field grid below keeps per-field empty states.
- **Missing row:** if the `Spell` row itself is absent (not the case for these pages), render “not in export” rather than empty. If `SpellMisc`/`SpellEffect` rows are absent for a spell that has tokens, the token state is “not in export”, not “empty” and not “ambiguous”.
- **Unreferenced effect slots:** do not promote them into hero lines. They remain in the audit panel as “effect slot N — not referenced by text” with their value/resolution status. (Whether to promote them is an ORACLE/UX question in §7; the default here is audit-only.)
- Preserve line breaks from `\r\n` → newline and use the existing `white-space: pre-line` behavior. Normalize whitespace per line; do not collapse intentional line breaks.
- No raw `$sN` may remain in the hero for a token the resolver resolved. Raw tokens may remain only for unresolved tokens, each with its status tag.

### 2.3 Source chips

- Every resolved number carries a visible inline source chip. Compact form: a small mono chip with a short label (e.g. `SpellEffect`) plus a `title`/`aria-label` with the full provenance. Required chip content: `client:SpellEffect · slot N · M rows agree · build 1.60.1.71542 · enUS · dbcache applied`. Use “1 row” when M = 1. If the slot’s rows agree across difficulty rows, say “M rows agree”; if they do not, the token is unresolved and gets no chip.
- The chip must appear immediately after the value (inline, wrapping allowed). It is not color-only: the short label and accessible label carry the meaning.
- Unresolved tokens get **no chip**. They get a status tag with one of the exact states in §2.5.
- If a future non-`$sN` token is resolved under an owner-approved rule, its chip must name the exact join path (for example `SpellMisc.DurationIndex N → SpellDuration.ID N`) plus build/locale/hotfix/dbcache. A bare number with no path is a defect.
- The current helper does not provide slot/row metadata. Bender must obtain it without changing the ambiguity rule: either extend the helper to return metadata alongside values (and keep the existing dict behavior for existing callers/tests), or run a second indexed query using the same grouping/uniqueness logic. `SpellEffect(SpellID)` and `SpellMisc(SpellID)` indexes exist, so this is per-spell and not a full scan.

### 2.4 Template-variables panel (audit trail)

- Keep the `.effects` block below the hero/grid. One row per **distinct token**, in first-appearance order across the rendered text fields. A token repeated in multiple fields gets one row; the hero resolves each occurrence.
- **Correct the header copy** to `X found · Y resolved · Z unresolved`, where X = distinct tokens found, Y = resolved, Z = unresolved. The current “N shown of N template variables found” is wrong when any token is unresolved: 21992 currently says “5 shown of 5” while 3 are unresolved. Expected: 87 `2 found · 2 resolved · 0 unresolved`; 21992 `5 found · 2 resolved · 3 unresolved`; 1 no panel.
- Resolved row: token + value + short source (`SpellEffect slot N`; include row count if space allows).
- Unresolved row: raw token + honest state/reason from §2.5. Do not use a single generic “not resolved in this view” for absent rows, ambiguity, scaling, cross-spell references, or undefined token semantics.
- Footer copy should state: “Resolved values come from client:SpellEffect rows for this spell. Anything else is shown as not resolved or not in export rather than guessed.” (The current footer says “not resolved” only; add the not-in-export case.)
- Counts must be distinct-token counts, not occurrences. 87: 2/2/0. 21992: 5/2/3. 1: panel omitted.
- The panel is the audit trail, so it must remain visible in the DOM (it can be visually subordinate to the hero) and must include the full token list even when the hero resolves most of them.

### 2.5 Empty vs missing vs unresolved rendering rules

| state | trigger | hero/panel copy | never |
|---|---|---|---|
| `empty` | row exists, value is `""` | “empty — present, no text” | do not render as NULL, missing, or 0 |
| `missing` | no `Spell`/`SpellMisc`/`SpellEffect` row for the spell | “not in export” | do not say “empty” or guess 0 |
| ambiguous slot | rows exist, ≥2 distinct `EffectBasePointsF` for the slot | “not resolved — ambiguous slot (M rows, values differ)” | do not pick first/highest/lowest |
| scaling | any row for the slot has `ScalingClass != 0` | “not resolved — scales with level” | do not show a flat number |
| cross-spell | token has a leading digit group (e.g. `$27648s1`) | “not resolved — cross-spell reference” | do not fetch/resolve without an ORACLE-approved rule |
| undefined token | bare token not handled by the contract (`$x1`, `$t1`, …) | “not resolved — token semantics not defined” | do not map by guesswork |
| zero value | one row, `EffectBasePointsF = 0` | resolve to `0` with a chip | do not treat 0 as missing |
| no token | no placeholder in the rendered text | omit the row/panel | do not invent a token |

The 129 unresolved `$sN` occurrences split into 113 slot-absent and 16 ambiguous-value. The 113 include the one spell with tokens but no `SpellEffect` row at all (whose tokens are “not in export”) plus slots absent from spells that do have effect rows (those are “not resolved — slot absent”). The renderer must distinguish those two causes; this is a subtle but QA-checkable distinction.

### 2.6 Expected text shape for the three records

Shapes use placeholders and status tags, not extracted text:

- **87 (resolved):** two identical source lines, each of the form `<text with $s1 → <value> [chip SpellEffect slot 0] and $s2 → <value> [chip SpellEffect slot 1]>`. Hero shows one line (duplicate adjacent text collapsed), with both values chipped. Panel: `2 found · 2 resolved · 0 unresolved`, two rows.
- **21992 (templated):** one Description line of the form `<text with $s2 → <value> [chip slot 1] … $s1 → <value> [chip slot 0] … $x1 <status: token semantics not defined> … $27648s1 <status: cross-spell reference> … $d <status: duration not wired>>`, plus one AuraDescription line of the form `<text with $s1 → <value> [chip slot 0]>`. No value is invented for the three unresolved tokens. Panel: `5 found · 2 resolved · 3 unresolved`, five rows with distinct causes.
- **1 (empty):** hero shows one “empty — present, no text” note; no template panel; field grid shows the empty state for all three text fields. No “not in export” for the existing `Spell` row.

These shapes are the acceptance target. Exact surrounding prose may vary; token states, counts, and chips may not.

### 2.7 Layout, accessibility, performance, determinism

- **Responsive:** hero max width 320px as today; at 390px/320px the hero and chips must wrap without horizontal scrolling. The existing responsive rule already anticipates a `.srcwrap` full-width row under 720px; use it for chip metadata if a chip cannot stay inline. No horizontal overflow at 390 or 320.
- **Accessibility:** chips are not interactive; use `title` plus `aria-label` with the full provenance, and ensure the short label is readable. Unresolved states must be text, not color-only. Preserve line-break semantics for screen readers; do not turn lines into a single run-on paragraph.
- **Performance:** resolver is per-page and indexed by `SpellID`; do not load all 44,526 rows into memory. No cross-request cache without the build pin; if cached, key by DB file/build/hotfix and refresh on export change.
- **Determinism:** same export → same HTML/DOM text. No timestamps, random ordering, or freeform/LLM generation. Reload twice and compare hero/panel text and chip values. The page already states “Deterministic answers only — no guessing”; keep that true.
- **Escaping:** existing escaping must apply to tokens/values; never interpolate data as HTML. A value containing `<`, `&`, or quotes must render inert.
- **Provenance:** every resolved number’s chip includes source/build/locale/hotfix/dbcache. The page-level build banner/provenance remains the record-level fallback.

### 2.8 Data dependency, API, and embed scope

- Hero rendering needs per-token metadata (slot, row count, agreement). The current helper returns values only; Bender must extend/extend-adjacent without breaking existing callers. If that is too invasive for the first slice, the minimum viable chip can say `SpellEffect slot N` and “rows agree” after a separate count query, but it must not guess the row count.
- `/api/v1/spells/{id}` stays raw-field-only in P1.1 unless the owner rules otherwise. Do not add resolved lines to the API as a silent contract change; if needed, version it and update `openapi.yaml` only with owner approval (this brief does not edit it).
- The embed tooltip (`/embed/tooltips.js`) fetches the same raw API. It therefore will not show resolved lines unless it gains a new field or client-side resolution. P1.1 default: record page only; embed follow-up flagged in §7. Do not claim embed parity in acceptance.

---

## 3. Acceptance checklist for QA on the live URL

### 3.1 Setup

- Use the deployed/preview URL for the build under test. In this workspace the live server is `http://127.0.0.1:8123` against the pinned DB; confirm the URL/build before the round. The build banner/provenance must show `1.60.1.71542`, `enUS`, `dbcache applied`.
- Test `/spells/87`, `/spells/21992`, `/spells/1`, plus the fixtures selected in Appendix A: a spell with `$sN` tokens but no `SpellEffect` row; a spell with an ambiguous slot; a spell with a referenced zero slot (if one exists; otherwise use a synthetic fixture).
- Record URL, commit/build, viewport (1440×900 and 390×844), and a DOM/screenshot excerpt per checkbox. Console errors must be 0.

### 3.2 Checkboxes

**Resolution — 87**
- [ ] `/spells/87` hero contains no literal `$s1` or `$s2`; both source lines (or the single collapsed line) show resolved values.
- [ ] Each resolved value has a source chip whose accessible/title text includes `client:SpellEffect`, the slot number, “rows agree”, build `1.60.1.71542`, `enUS`, and `dbcache applied`.
- [ ] The panel header reads `2 found · 2 resolved · 0 unresolved`; there are exactly 2 token rows, both resolved.

**Resolution — 21992**
- [ ] `/spells/21992` hero replaces `$s2` and `$s1` with values and chips; `$x1`, `$27648s1`, and `$d` remain as raw tokens (not removed, not replaced with 0 or a guess) and each carries an honest status tag.
- [ ] No chip appears on any of the three unresolved tokens.
- [ ] The panel header reads `5 found · 2 resolved · 3 unresolved`; there are exactly 5 token rows, 2 resolved and 3 unresolved, with distinct causes (undefined semantics / cross-spell / duration not wired). Wording may vary; the state must not be “not in export” because the rows exist.
- [ ] The hero does not print a line for unreferenced effect slot 2; it appears, if at all, only in the audit panel as not referenced by text.

**Empty record — 1**
- [ ] `/spells/1` hero shows one “empty — present, no text” state, not three duplicate empty paragraphs and not a raw blank block.
- [ ] No template panel is rendered (0 tokens).
- [ ] The field grid shows “empty — present, no text” for the three text fields; it does not say “not in export” for the existing `Spell` row.

**State separation**
- [ ] A fixture spell with `$sN` tokens but no `SpellEffect` row shows “not in export” for those tokens, not “not resolved” and not a guessed value.
- [ ] A fixture spell with an ambiguous slot shows “not resolved — ambiguous slot” and no value/chip.
- [ ] A fixture/synthetic spell with a referenced zero slot resolves to `0` with a chip; zero is not treated as missing.
- [ ] A fixture with `ScalingClass != 0` shows “not resolved — scales with level”; no flat value. (This pin has no such row; use a synthetic fixture if the live DB cannot.)
- [ ] An undefined token such as `$x1` is never silently mapped to a number; it remains raw with a status tag.

**Counts/copy**
- [ ] Panel counts are distinct-token counts, not occurrences. 87: 2/2/0. 21992: 5/2/3. 1: omitted.
- [ ] A token repeated in two fields renders once in the panel but resolves in both hero occurrences, with the same value/chip.
- [ ] The header no longer says “N shown of N found” when any token is unresolved.
- [ ] The panel footer mentions both “not resolved” and “not in export” as distinct outcomes.

**Provenance/no leakage**
- [ ] Every chip names `client:SpellEffect` (or the exact approved join path for any non-`$sN` value) and includes build/locale/hotfix/dbcache.
- [ ] No world-layer text or non-client source appears in the hero/panel; no text from outside the pinned client export.
- [ ] No raw token remains in the hero for a resolved token; unresolved raw tokens remain only where intended.
- [ ] Values/tokens are HTML-escaped; a fixture containing `<`/`&` renders inert (if such a fixture is used).

**Layout/a11y**
- [ ] At 1440×900 and 390×844, no horizontal overflow on `/spells/87`, `/spells/21992`, `/spells/1`, and the fixtures; chips wrap; lines remain readable.
- [ ] Unresolved states are text, not color-only; chips have accessible names/full titles.
- [ ] Line breaks from the stored `\r\n` are preserved (not collapsed into one run-on line).

**Determinism/regression**
- [ ] Reload each page twice: hero/panel text and chip values are identical.
- [ ] `/api/v1/spells/87`, `/spells/21992`, `/spells/1` still return the existing field keys/schema and raw text; no new required fields. If the API changes, the change is documented/versioned and owner-approved.
- [ ] Ask headline for 87/21992 still resolves `$sN` and names unresolved tokens; no regression in `toolkit/tests/test_ask.py`.
- [ ] Embed tooltip is explicitly recorded as out of scope for P1.1 (or, if the owner expanded scope, it follows the same states; otherwise do not claim parity).

### 3.3 Evidence to capture

- Screenshots/DOM excerpts at 1440 and 390 for the three IDs plus each fixture.
- The exact panel header strings and row states for 87/21992/1.
- The URL, build/commit, and a note of any fixture SQL used (Appendix A).
- Console errors: 0. Failed requests: none expected.

---

## 4. Test list bender should add

### 4.1 Unit tests (`toolkit/tests/`; keep existing tests green)

1. `test_spell_effect_values_formats_zero_and_negative` — a single zero slot resolves to `"0"`; a single negative slot resolves to `"-25"` (no sign/format drift).
2. `test_spell_effect_values_multi_digit_slot` — `$s10` maps to slot 9 and does not collide with `$s1`; `$s0` remains unresolved (invalid N−1 reference, would be slot −1) and is not clamped to slot 0.
3. `test_render_placeholders_cross_spell_not_substituted` — `$27648s1` remains and is reported unresolved even when the same spell has a slot 1 value.
4. `test_render_placeholders_x1_d_uppercase_unresolved` — `$x1`, `$d`, and `$S1` remain and are listed unresolved; `$S1` is not treated as `$s1`.
5. `test_spell_effect_values_ambiguous_slot_rejected` — existing test plus a case with two difficulty rows that disagree; no value emitted.
6. `test_spell_effect_values_scaling_rejected` — existing test plus a slot with `ScalingClass != 0` and a single value; no value emitted.
7. `test_spell_effect_values_no_table` — existing test: missing `SpellEffect` resolves nothing.
8. `test_spell_effect_metadata_slot_and_rows` — if bender adds metadata: a slot with 3 agreeing rows reports slot N and M=3; an ambiguous slot reports no value and the conflict count.
9. `test_render_hero_87_fixture` — two distinct tokens resolved; no raw `$sN` in hero; two chips; panel 2/2/0; duplicate adjacent text collapsed.
10. `test_render_hero_21992_fixture` — 2 resolved + 3 raw with distinct states; panel 5/2/3; no invented values; no slot-2 line.
11. `test_render_hero_1_fixture` — one empty note; no panel; per-field empty states; no “not in export”.
12. `test_render_missing_spell_effect_row` — fixture with tokens but no `SpellEffect` rows → “not in export”, not “not resolved”.
13. `test_render_ambiguous_slot` — fixture → “not resolved — ambiguous slot”, no value/chip.
14. `test_panel_counts_distinct_tokens` — repeated token in two fields → one panel row, counts correct, both hero occurrences resolved.
15. `test_unresolved_has_no_chip` — DOM assertion: no `.src-chip` inside an unresolved token row/inline token.
16. `test_chip_content_includes_build_locale_dbcache` — metadata fixture asserts the full chip string parts.
17. `test_html_escaping` — token/value with `<`, `&`, `"` renders inert; no injection.

### 4.2 Integration/UI tests

18. HTTP 200 and DOM assertions for `/spells/87`, `/spells/21992`, `/spells/1` matching §3.2.
19. HTTP/DOM assertions for the Appendix A fixtures (no `SpellEffect`, ambiguous slot, referenced zero, optional scaling synthetic).
20. 390×844 layout smoke: `document.documentElement.scrollWidth <= innerWidth` (and hero/panel no overflow); 1440 smoke for chip wrapping.
21. Determinism smoke: two GETs produce identical normalized hero/panel text (ignoring timestamps none exist).
22. API contract regression: `/api/v1/spells/{id}` keys/schema unchanged; existing `test_openapi_contract.py` green.
23. Embed: if scope remains record-page-only, assert the embed test is skipped/documented, not silently claimed.

### 4.3 Regression constraints

- Do not loosen existing expectations. `test_render_placeholders_inlines_only_resolvable_values`, `test_spell_effect_values_skip_ambiguous_slots`, and the no-table test must stay green.
- The panel copy change from “N shown of N found” to found/resolved/unresolved may require updating a UI text assertion; update it deliberately in the same change with a comment, not by weakening a resolution assertion.
- No new non-determinism, no world-layer lookup, no network dependency at render time.

---

## 5. Limits, what was not checked

- Counts only; no spell text/names quoted; no world-layer queries; no hotfix attribution beyond `_meta.dbcache_status=applied`.
- One build/locale (1.60.1.71542/enUS). No PTR, no other branch, no future export with nonzero `ScalingClass`, and no cross-build diff.
- No live API cross-check and no load/performance benchmark. The resolver is indexed per spell, but p95/page latency was not measured.
- No accessibility audit beyond the checklist; no visual/design/impeccable gate run here (that belongs to the UI/QA lane).
- No verification of `$x1`/`$d`/other token semantics; those are ORACLE questions, not measurements.
- The 14,031/14,160 rate is occurrence-weighted; the 9,707 spell count is slot-weighted and includes spells whose text may not reference the slot. Do not conflate the two.
- The 3,868 “spells with tokens but no resolved token” figure includes spells whose tokens are all non-`$sN`; it is not a count of broken `$sN` resolution. The relevant `$sN`-specific tail is 100 spells / 129 occurrences.

---

## 6. Out of scope (what this brief explicitly does not do)

- No code changes by this brief; no edits to `server.py`, `openapi.yaml`, ORACLE.md, the export, or any expected CSV.
- No decision on `$x1`, `$27648s1`, `$d`, or other token semantics; no amount-column precedence; no ambiguous-slot tie-break; no difficulty/scaling rules. Those are §7/ORACLE questions.
- No embed/API parity, no search hover tooltip changes, no effect-name lines, no full tooltip parity, no corrections-flow changes.
- No world-layer text, no asset pack, no legal/publishing determination, no localization beyond enUS, no PTR/future builds.
- No claim that 99.1% means complete tooltip coverage; it is a `$sN` occurrence-resolution rate only.

---

## 7. Data-precedence questions for ORACLE.md (not decided here)

Each item is a question an owner/rules-v1 owner must answer. This brief deliberately does not pick a winner.

| # | Question | Evidence | Why it needs ORACLE |
|---:|---|---|---|
| 1 | Which `SpellEffect` column is the tooltip’s `$sN` amount: `EffectBasePointsF`, or one of `EffectAmplitude` / `EffectChainAmplitude` / `EffectRealPointsPerLevel` / `EffectPointsPerResource`? Is `0` a true zero or a missing amount? | Resolver uses `EffectBasePointsF`; 16,585 rows have base 0 with a nonzero alt column; 27,876 have base nonzero plus a nonzero alt; `EffectChainAmplitude != 0` in 44,452 rows; 16,593 zero base rows | Choosing a column changes every resolved number; treating 0 as missing would invent gaps; treating alt as amount would contradict the current rule |
| 2 | What does `$x1` mean, and which field(s) supply it? | 138 occurrences in 138 spells; never resolved; no semantics in code | Guessing would put a wrong number in a hero tooltip |
| 3 | Should `$27648s1` cross-spell references be followed? If so, which spell/slot, what recursion guard, and what precedence? | 2 occurrences in 2 spells; current resolver never substitutes | Cross-spell resolution can cycle or pull another build’s value; needs an explicit rule |
| 4 | For `$d`, which duration field is authoritative: `Duration`, `MaxDuration`, `DurationPerLevel` (9 rows), or `DurationPerResource` (12 rows)? Is `0` in `SpellMisc.DurationIndex` the “no duration” sentinel? | `SpellDuration` 137 rows; 134 `Duration`/134 `MaxDuration`/9 per-level/12 per-resource nonzero; 17,491 `SpellMisc` rows use index 0; all 15,676 nonzero indices resolve | The dictionary is complete but the field/token mapping is not codified; per-level/resource need a rule |
| 5 | Do any bare tokens (`$t1`, `$t2`, `$m1`, `$w1`, `$o1`, …) map to cast-time/range/cooldown fields (`SpellCastTimes`, `SpellRange`, `SpellCooldowns`)? Which namespace is which? | 14,690 other-token occurrences; 2,085 distinct strings; dictionaries exist (73/61/4,589 rows) | Mapping by resemblance would be a guess; the namespaces are undocumented |
| 6 | For ambiguous slots (38 groups / 32 spells), should the tooltip show “varies”, pick a deterministic row, or stay unresolved? | 38 groups with >1 distinct `EffectBasePointsF`; 16 unresolved `$sN` occurrences; current behavior unresolved | A tie-break changes displayed values; “varies” is a product/UX choice |
| 7 | For the 199 non-zero `DifficultyID` `SpellEffect` rows, should the resolver filter to a display difficulty or require agreement across all difficulties? | 199 rows nonzero; current rule requires all rows to agree; 38 ambiguous groups | Difficulty selection is a data-precedence rule, not a render detail |
| 8 | If a future export has `ScalingClass != 0`, should the tooltip hide the value, say “varies with level”, or compute from `EffectRealPointsPerLevel`/`SpellLevels`? | 0 such rows in this pin; `SpellLevels` has 13,195 rows and differing level fields | No data to compute; a future rule must be explicit |
| 9 | Are the 14,817 empty `Description_lang`, 28,402 empty `NameSubtext_lang`, and 24,955 empty `AuraDescription_lang` values deliberate “no text”, or export completeness gaps? Is `""` ever a stand-in for missing? | 0 NULLs in those columns; 13 empty `SpellName` names; 3 orphan `SpellName` IDs | The house rule distinguishes empty/missing, but the product should know whether empty is meaningful at this scale |
| 10 | Which name source is authoritative when `SpellName` has 33,191 rows vs `Spell` 33,188, 3 orphan name IDs, and 13 empty names? | Counts above | Name precedence affects every hero header |
| 11 | Should resolved effect slots not referenced by text be promoted into hero lines (clearly labeled) or stay audit-only? | 21992 has an unreferenced slot 2; 9,707 spells have ≥1 resolvable slot; text tokens are a subset | Promotion is a UX/accuracy choice; invented lines are the risk |
| 12 | Is P1.1 record-page-only, or must `/embed/tooltips.js` and the API follow the same resolved/unresolved contract? | API returns raw fields only; embed consumes it; no effect values in the payload | Scope determines whether Bender needs API/server changes or a follow-up card |

---

## 8. Smallest first slice (one card proof)

**Scope:** server-rendered `/spells/{id}` hero + template panel, `$sN` only, for all spells, with honest unresolved states and the corrected found/resolved/unresolved header. No new data source, no embed/API change, no non-`$sN` resolution, no ambiguous tie-break, no effect-name lines.

**Proof on the live URL:**
- `/spells/87`: resolved lines/chips; panel `2 found · 2 resolved · 0 unresolved`.
- `/spells/21992`: `$s1`/`$s2` resolved with chips; `$x1`/`$27648s1`/`$d` raw with distinct honest states; panel `5 found · 2 resolved · 3 unresolved`; no slot-2 line.
- `/spells/1`: one empty state; no panel; no “not in export” for the existing row.
- Fixtures from Appendix A: no-`SpellEffect` → “not in export”; ambiguous slot → “not resolved — ambiguous slot”; referenced zero → `0` with chip (if a real fixture exists).
- No regressions in existing resolver/ask tests; API schema unchanged; 390px no overflow; reload deterministic.

**Explicitly deferred:** `$x1`/`$27648s1`/`$d`/other tokens, amount-column precedence, ambiguous tie-breaks, difficulty/scaling rules, embed/API parity, effect-name lines.

---

## Appendix A — reproduction queries (read-only)

Run against `/home/ian/notthott/wowf-1.60.1.71542.sqlite` (adjust path as needed). SQLite has no regex; the token scan uses the same regex as `ask.py`.

```python
import sqlite3, re, collections
con = sqlite3.connect("file:/home/ian/notthott-data/wowf-1.60.1.71542.sqlite?mode=ro", uri=True)
con.row_factory = sqlite3.Row
cur = con.cursor()
RE = re.compile(r"\$(?:(\d+))?([A-Za-z])(\d+)|\$([A-Za-z])")

def tokens(sid):
    row = cur.execute(
        "SELECT Description_lang, NameSubtext_lang, AuraDescription_lang FROM Spell WHERE ID=?",
        (sid,)).fetchone()
    if not row:
        return []
    out = []
    for f in ("Description_lang", "NameSubtext_lang", "AuraDescription_lang"):
        for m in RE.finditer(row[f] or ""):
            out.append(m.group(0))
    return out

# table counts
for t in ("Spell","SpellName","SpellEffect","SpellMisc","SpellCastTimes",
          "SpellDuration","SpellRange","SpellCooldowns","SpellLevels"):
    print(t, cur.execute(f'SELECT count(*) FROM "{t}"').fetchone()[0])

# $sN resolution state per spell
slots = collections.defaultdict(lambda: collections.defaultdict(set))
scaling = collections.defaultdict(set)
for r in cur.execute("SELECT SpellID, EffectIndex, EffectBasePointsF, ScalingClass FROM SpellEffect"):
    slots[r["SpellID"]][r["EffectIndex"]].add(r["EffectBasePointsF"])
    if r["ScalingClass"] != 0:
        scaling[r["SpellID"]].add(r["EffectIndex"])

def resolvable(sid):
    return {
        f"$s{idx+1}"
        for idx, vs in slots.get(sid, {}).items()
        if len(vs) == 1 and idx not in scaling.get(sid, set())
    }

tot = res = 0
unres_spells = set()
ids = [r[0] for r in cur.execute("SELECT ID FROM Spell").fetchall()]
for sid in ids:
    ts_list = [t for t in tokens(sid) if re.fullmatch(r"\$s\d+", t)]
    ts = set(ts_list)
    v = resolvable(sid)
    tot += len(ts_list)
    res += sum(1 for t in ts_list if t in v)
    if ts - v:
        unres_spells.add(sid)
print("$sN occurrences", tot, "resolved", res, "unresolved", tot - res,
      "spells with unresolved", len(unres_spells))

# fixture: tokens but no SpellEffect rows
no_eff = [r[0] for r in cur.execute(
    "SELECT s.ID FROM Spell s LEFT JOIN SpellEffect e ON e.SpellID=s.ID WHERE e.SpellID IS NULL")]
print("no SpellEffect", len(no_eff), "with tokens",
      sum(1 for s in no_eff if tokens(s)))

# fixture: ambiguous slots
amb = []
for sid, d in slots.items():
    for idx, vs in d.items():
        if len(vs) > 1:
            amb.append((sid, idx, sorted(vs)))
print("ambiguous groups", len(amb), "spells", len({a[0] for a in amb}))

# lookup sentinels / complete nonzero joins
for idx, tbl in (("CastingTimeIndex","SpellCastTimes"),
                 ("DurationIndex","SpellDuration"),
                 ("RangeIndex","SpellRange")):
    zero = cur.execute(f"SELECT count(*) FROM SpellMisc WHERE {idx}=0").fetchone()[0]
    nonzero_missing = cur.execute(
        f"SELECT count(*) FROM SpellMisc m LEFT JOIN {tbl} l ON l.ID=m.{idx} "
        f"WHERE m.{idx}!=0 AND l.ID IS NULL").fetchone()[0]
    print(idx, "zero", zero, "nonzero_missing", nonzero_missing)
```

Appendix A can print IDs for the fixtures; keep the output out of this brief (it would identify records, though not text).

---

## Appendix B — headline count reconciliation

| claim | numerator / denominator or basis | note |
|---|---|---|
| `$sN` resolution rate | 14,031 / 14,160 occurrences | 99.1%; occurrence-weighted |
| unresolved `$sN` | 129 occurrences = 113 slot-absent + 16 ambiguous-value | 100 spells / 106 unique tokens |
| spells with ≥1 resolvable slot | 9,707 | includes spells whose text may not reference the slot |
| spells with any `$sN` token | 9,770 | 100 have ≥1 unresolved `$sN`; 7 have `$sN` tokens but 0 resolvable slots |
| spells with any unresolvable token (any type) | 7,778 | includes `$d`/`$t1`/etc., not just `$sN` |
| spells with any placeholder token | 13,575 | 28,850 occurrences; 2,097 distinct token strings |
| effect rows / spells | 44,526 / 33,174 | 44,335 (`SpellID`,`EffectIndex`) groups |
| ambiguous effect groups | 38 groups / 32 spells | >1 distinct `EffectBasePointsF` per group |
| lookup completeness | 0 nonzero missing for cast/duration/range | zero-index rows are sentinels: 3 / 17,491 / 10 |