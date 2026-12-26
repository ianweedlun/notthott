# ORACLE-SPELL-TOOLTIP-DECISIONS.md — 1-3-1 decisions for the 12 spell-tooltip precedence questions

Status: **decision input for the owner (2026-12-22)**. Card `t_c8964228`. This document does **not**
edit `ORACLE.md`; the owner/orchestrator lands the chosen rules there after answering.
Answer format: **`1A, 2A, 3B, 4A, 5A, 6C, 7B, 8A, 9A, 10A, 11A, 12A`** (one letter per question).

Anchor: client build **`1.60.1.71542`**, locale **enUS**, product **wowf**; export
`/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (156,950,528 B), opened read-only;
`_meta`: `dbcache_status=applied`, `dbcache_sha256=5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`,
`schema_version=2`, `tool_version=v0.2.0`, `defs_wowdbdefs_commit=3a7954cfb8ee4f1132c83cd1859753294ee8964b`,
1,161 DB2 data tables + 4 exporter-metadata tables, 0 failed tables.

---

## 0. Governing rule used for every pick

**Resolve what the pinned export evidences; leave what it does not, raw with an honest state.**
One synthesized value per field (ORACLE principle 4); client tier 0; `empty` ≠ `missing`; no
invention; deterministic. Where a choice needs a semantic guess that no source publishes, the
recommendation is to leave the token unresolved and open an evidence ticket — not to pick a column
by resemblance. That single rule produces most of the picks below, and it is why several answers
are "do not resolve yet" rather than a new heuristic.

**Rules-version note:** `ORACLE.md` rules v1/v1.1 contain no spell-effect rows, and
`toolkit/notthott/oracle.py` contains **no spell logic** (0 matches for `spell`). Every pick below
that lands is therefore a **new rule** (recommend: rules v1.2 + a `History` entry), not a
modification of an existing row — except Q9/Q10, which refine the existing row
`Spell name / text / subtext → client (SpellName, Spell)`.

## 1. How to read the options

Each option states **what the live `/spells/{id}` hero + template panel would show** and **what it
costs / what data it needs**. "Shows" means the P1.1 surface unless stated. Costs are relative to
the current implementation, which already resolves `$sN` from `EffectBasePointsF` under the strict
rule (one distinct value per `EffectIndex` across all rows, `ScalingClass = 0`) and leaves every
other token raw. Nothing here requires a new data source.

## 2. Verification and corrections to the brief's §7 evidence

I re-measured the §1/§7 numbers on the pin (read-only) on 2026-12-22. No recommendation depends
on the deltas below, but the owner should cite the corrected values:

| Item | Brief §7 | Measured on the pin |
|---|---|---|
| `$d` | 4,443 occurrences / 4,443 spells | **4,443 occurrences / 4,275 spells**; 4,225 with a nonzero `DurationIndex` (resolvable), 49 with index 0 (explicit no-duration), 1 with no `SpellMisc` row (1309678 → not in export) |
| `$x1` | 138 occurrences / 138 spells | **138 occurrences / 137 spells** (one spell carries it twice, in Description + AuraDescription) |
| `$s1` | 10,832 occurrences (occurrences only) | 10,832 occurrences / **9,038 spells** |
| 21992 | "SpellMisc: present" | Confirmed: 3 effect rows (slot 0 −25, slot 1 300, slot 2 0 unreferenced), 1 `SpellMisc` row (`DurationIndex=29`, `RangeIndex=2`), 5 distinct tokens, 2 resolved / 3 unresolved |
| 13 empty `SpellName` names | "13 empty names" | All 13 also have **all three text fields empty** — coherent fully-empty records |
| 3 orphan `SpellName` IDs | "3 orphan name IDs" | 308853, 464808, 464847 — all with non-empty names; 0 `Spell` rows lack a name row |
| Ambiguous slots | 38 groups / 32 spells / 16 occurrences | Confirmed; **all** span `DifficultyID` 0 vs 186/198 (2 groups span 3 IDs); **36/38 have identical alt columns**, so the conflict is the base amount, not the alts |
| Duration dictionary | 137 rows; 134 `Duration` / 134 `MaxDuration` / 9 per-level / 12 per-resource nonzero | Confirmed; both nonzero in 132, equal in 111, different in 21; per-level or per-resource in 21, never both; `MinDuration` ≠ 0 in 65 rows and is in seconds (0.4–6.0), never equal to `Duration`/`MaxDuration` where both exist |
| Zero-text spells | not in brief | 12,049 spells have zero non-empty text lines; 12,033 have ≥1 effect row; 12,026 have ≥1 resolvable slot; 16 have no effect rows |
| Spells with a resolvable slot | 9,707 (brief §1.3/Appendix B) | **33,153**; of the 9,770 spells with a `$sN` token, 9,763 have ≥1 resolvable slot and 7 have none; **23,390** have a resolvable slot but no `$sN` token (the brief's 9,707 does not match this definition — likely a token-referenced subset) |
| Resolvable slot but no `$sN` token | not in brief | **23,390 spells** |

---

## 3. The 12 decisions

### Q1 — Which `SpellEffect` column is the tooltip's `$sN` amount, and is `0` a true zero or a missing amount?

*Measured:* the resolver uses `EffectBasePointsF`. 44,526 rows; 16,585 have base 0 with a nonzero alt;
27,876 have base nonzero and an alt nonzero; `EffectChainAmplitude` ≠ 0 in 44,452 rows (a
multiplier/default, not an amount). Of 14,160 `$sN` occurrences, **170 sit on a slot where base = 0
and some alt ≠ 0** — an alt-first rule would change 170 displayed numbers (1.2%). The 38 ambiguous
groups are base conflicts (36/38 have identical alt columns), so switching columns would not fix
ambiguity either.

| | Option | What the live tooltip shows | Cost / data |
|---|---|---|---|
| **A** | `EffectBasePointsF` is the amount; `0` is a true zero (current) | 14,031 numbers, including 170 that read `0` where an alt is nonzero; no alt is ever imported | None — already implemented; no new data |
| **B** | Base 0 means "missing": fall back to the first nonzero alt in a fixed order (Amplitude → RealPointsPerLevel → PointsPerResource), excluding `ChainAmplitude` as a multiplier | The same 14,031 minus 170 zeros, plus 170 alt values; `0` only when base ≠ 0 and all alts are 0 | One rule + a documented order; needs an owner ruling that the alts carry the amount when base is 0. Risk: `Amplitude`/`RealPointsPerLevel` may be modifiers for periodic/per-level effects, so B could import a modifier as an amount |
| **C** | Base is authoritative; when base = 0 and any alt ≠ 0, render an explicit `0 (alt N)` / ambiguous-amount state instead of a bare 0 | 14,031 − 170 clean numbers + 170 qualified/ambiguous states; no silent choice | A new render/panel state + copy + tests; no data work |

**Recommended: A.** Base is the only column that is an amount by construction, `ChainAmplitude` is a
multiplier, and B's premise (base 0 = missing) is not evidenced — the 170 are a known risk, not a
proven bug. A keeps one synthesized value and the current strict rule. The 170 should be an
**evidence ticket** (find spells whose visible text distinguishes base from alt), not a silent
reinterpretation.

*Unblocks:* the `$sN` hero numbers (14,031) and the P1.1 slice; amount semantics for every future
effect line. *Slice:* none — the slice already uses `EffectBasePointsF`; A is its existing rule.

---

### Q2 — What does `$x1` mean, and which field(s) supply it?

*Measured:* 138 occurrences / 137 spells (one spell has it twice); 88 of those spells also have
`$sN`; no semantics in code, the brief, or the export; the Blizzard spell endpoint serves only
5/100 random IDs, so it cannot supply a cross-check.

| | Option | What the live tooltip shows | Cost / data |
|---|---|---|---|
| **A** | Leave unresolved; register `$xN` as an undeclared namespace; state `not resolved — undeclared token`; no guess | 138 raw tokens with a distinct state; no wrong numbers | A registry entry + copy; no data |
| **B** | Evidence sweep first: compare candidate columns (`EffectMiscValue_0/_1`, `EffectAttributes`) against numbers visible in the same strings across many spells; map only if a consistent 1:1 appears | Unchanged today (still raw) until the sweep lands; possibly resolved later | A research task (high), uncertain payoff; needs an evidence threshold |
| **C** | Guess a column now (e.g. `EffectMiscValue_0` = attribute 1) and resolve | 138 numbers; risk of wrong values in hero tooltips | One join; needs a mapping no source publishes |

**Recommended: A now; B is the only acceptable path to resolution; C rejected.** Nothing defines
`$x`; a guess would put a wrong number in a hero and set a precedent for every undeclared token.
**The measured data cannot support any resolution option here — only non-resolution.**

*Unblocks:* an honest unresolved state for 138 tokens + a data-dictionary ticket (B). *Slice:* none
(`$x1` stays raw).

---

### Q3 — Should `$27648s1` cross-spell references be followed?

*Measured:* 2 occurrences / 2 spells. 27648 is a real spell: 1 `Spell` row, 1 `SpellName` row, 1
`SpellEffect` row (slot 0 = −20, `DifficultyID` 0), and no `Item`/`ItemSparse` row. The token
grammar already encodes an optional spell ID + slot; the current resolver never substitutes.

| | Option | What the live tooltip shows | Cost / data |
|---|---|---|---|
| **A** | Never follow; raw with `not resolved — cross-spell reference`; register as out of scope | 2 raw tokens | None |
| **B** | Follow with a hard gate: same export, depth 1, no cycles, strict uniqueness on the target slot; chip names both spells and the slot; log the join | 2 resolved values (−20) with two-chip provenance; target visible | Small resolver change + tests; the target is unambiguous in this pin |
| **C** | B plus an extra "only if the reference is confirmed to be a spell reference" check (ruling or dictionary confirmation) | Same on this pin (27648 is a spell), stricter on future data | Same as B plus a ruling dependency |

**Recommended: B, with C's gate as the implementation condition.** The target exists and is
unambiguous, the grammar already says spell+slot, and the chip makes provenance visible; A leaves
two raw tokens for no benefit. Risk is low and bounded (2 occurrences). If the owner wants zero
cross-spell behavior in v1, run A for the slice and land B in the follow-up.

*Unblocks:* `$27648s1` in 21992 (2 occurrences) — a future step, or an amended slice expectation.
*Slice:* **changes one expected string** (21992's `$27648s1` becomes resolved −20 with two chips).
The slice is not started, so this is a one-line amendment to a not-started card, not a regression;
if the owner wants the slice frozen, pick A for the slice.

---

### Q4 — For `$d`, which duration field is authoritative, and is `SpellMisc.DurationIndex` 0 the no-duration sentinel?

*Measured:* `SpellDuration` 137 rows; `Duration` ≠ 0 in 134, `MaxDuration` ≠ 0 in 134, both nonzero
in 132 — equal in 111, different in 21; `Duration`=0 / `MaxDuration`=0 in 1; `Duration`=0 /
`MaxDuration`≠0 in 2. `DurationPerLevel` ≠ 0 in 9, `DurationPerResource` ≠ 0 in 12, either in 21,
never both. Values are in the thousands for multi-second durations (10000/30000/60000/120000/300000)
— consistent with milliseconds (**inference; confirm before dividing**). `SpellMisc.MinDuration` ≠ 0
in 65 rows and is in seconds (0.4–6.0); for the 11 rows with both `MinDuration` and a duration index
it never equals `Duration` or `MaxDuration`, so it is a different quantity, not the tooltip duration.
17,491 `SpellMisc` rows use `DurationIndex` 0 (sentinel); 15,676 nonzero, all resolving. Of 4,275
spells with `$d`: 4,225 nonzero index (resolvable), 49 index 0 (explicit no duration), 1 no
`SpellMisc` row (→ not in export).

| | Option | What the live tooltip shows | Cost / data |
|---|---|---|---|
| **A** | `Duration` authoritative; `MaxDuration` only when `Duration` = 0 (fills 2 rows); ignore per-level/per-resource in v1 (base only) | A duration for 4,225 spells; 49 "no duration"; 1 "not in export"; the 21 per-level/resource spells show the base | One join + unit formatting; dictionary complete |
| **B** | `MaxDuration` authoritative; `Duration` only when `MaxDuration` = 0 | Same as A for 111 rows; 21 different numbers (where they differ) plus the 2 zero-`Duration` rows A fills from `MaxDuration`; B fills 1 row A leaves at 0 | Same join. Risk: `MaxDuration` is a cap, not the duration; it would overstate 21 spells |
| **C** | `Duration` base, and where per-level/per-resource ≠ 0, show a qualifier ("base 8s; +1s/level" / per-resource) | 21 spells get extra qualifier text; 15,676 spells with a nonzero duration index | More render states + unit/resource semantics; needs a per-resource rule |

**Recommended: A.** `Duration` and `MaxDuration` agree in 111/132 and `MaxDuration` is explicitly a
cap; per-level/per-resource are a small, mutually exclusive subset (21 rows, never both);
`MinDuration` is a different unit and must not be mixed. C is a reasonable later enhancement, not a
v1 blocker. *Unblocks:* the `$d` duration line (4,225 spells) — a future step; the slice does not
render `$d`. *Slice:* none.

---

### Q5 — Do bare tokens (`$t1`, `$m1`, `$w1`, `$o1`, …) map to cast-time/range/cooldown fields, and which namespace is which?

*Measured:* 14,690 other-token occurrences, including `$d` (4,443), `$x1` (138), `$27648s1` (2),
and 2,085 distinct strings in total; top bare namespaces: `$t1` 1,407, `$m1` 686, `$w1` 637,
`$t2` 556, `$o1` 421, `$m2` 332, `$l` 321, `$a1` 217, `$j1` 212, `$h` 189 (`$d` is handled in
Q4). Dictionaries exist and are complete for nonzero indices (`SpellCastTimes` 73,
`SpellRange` 61, `SpellCooldowns` 4,589), but no code or document maps a namespace to a table.
Matching by resemblance would be a guess.

| | Option | What the live tooltip shows | Cost / data |
|---|---|---|---|
| **A** | No mapping; all bare tokens unresolved and listed as undeclared; P1.1 out of scope | Raw tokens with honest states; no wrong numbers | Registry + copy; none now |
| **B** | Map only namespaces proven 1:1 by evidence, one at a time, highest occurrence first (`$t1` 1,407) | Whatever the proven namespaces resolve; the rest stay raw; incremental | An evidence task per namespace (high); dictionaries complete; a wrong map is a wrong number at high scale |
| **C** | Map by resemblance (`$t` = cast, `$r` = range, `$c` = cooldown, …) | Numbers for many tokens; assumes a convention no source states | Low implementation, high risk |

**Recommended: A now; B is the only acceptable path later; C rejected.** 2,085 distinct strings and
no published mapping; a resemblance guess would put unverified numbers in tooltips at a large scale
(`$t1` alone is 1,407). **The measured data cannot support any mapping option — only "no mapping".**

*Unblocks:* an undeclared-token registry + an evidence-gated mapping roadmap. *Slice:* none (out of scope).

---

### Q6 — For ambiguous slots (38 groups / 32 spells / 16 occurrences), should the tooltip show "varies", pick a deterministic row, or stay unresolved?

*Measured:* every ambiguous group spans `DifficultyID` 0 vs 186/198 (2 groups span 3 IDs); 0 groups
are ambiguous within one difficulty; 142 multi-row groups are single-value duplicates at one
difficulty; 36/38 have identical alt columns, so the conflict is the base amount.

| | Option | What the live tooltip shows | Cost / data |
|---|---|---|---|
| **A** | Stay unresolved (`not resolved — ambiguous value`) | 16 raw tokens | None |
| **B** | Show "varies" (a non-numeric state) without picking | 16 tokens as an explicit non-number | New state + copy + test; no data |
| **C** | Pick a deterministic row (the display difficulty's value, default 0) | 16 numbers, each with a difficulty-context state | Needs the Q7 ruling (display difficulty) + a documented rule; risk: showing a difficulty the player may not be in |

**Recommended: C, conditional on Q7 B; if the owner declines to name a display difficulty, B.**
The ambiguity is entirely cross-difficulty, so a scoped rule resolves all 16 deterministically and
stays one synthesized value; "varies" is honest but leaves 16 unresolved when the data can decide.

*Unblocks:* ambiguous slots resolving to the difficulty-0 value (16 occurrences) — future step.
*Slice:* **changes fixture #13's expected string** (ambiguous slot → the difficulty-0 value, not
"not resolved"). Not started → amend before start, or run the slice with A.

---

### Q7 — For the 199 non-zero `DifficultyID` `SpellEffect` rows, should the resolver filter to a display difficulty or require agreement across all difficulties?

*Measured:* 199 rows with `DifficultyID` ≠ 0 across **7 distinct IDs** (9, 184, 186, 197, 198,
215, 226); all 38 ambiguous groups are cross-difficulty; 142 multi-row groups are duplicates at
one difficulty; 16 occurrences affected.

| | Option | What the live tooltip shows | Cost / data |
|---|---|---|---|
| **A** | Require agreement across all difficulties (current): 16 unresolved | 16 raw tokens | None |
| **B** | Filter to a declared display difficulty (0 = base/all) and require agreement within it: 16 resolved | 16 numbers with a stated difficulty context | A rule + a context label; `DifficultyID` exists on every row; 199 nonzero rows. Risk: 186/198 may be PvP/level-specific; 0 must be explicitly defined as the display context |
| **C** | Show all distinct values (`205 / 186`) | 16 tokens with two numbers | Render + panel. Risk: breaks one-value-per-field (ORACLE principle 4) unless treated as a genuine range; clutters |

**Recommended: B, with 0 explicitly defined as the base/all display context.** The ambiguity is
exactly cross-difficulty, so a scoped rule is deterministic and keeps one value; C violates the
synthesis principle; A leaves 16 resolvable occurrences unresolved. If the owner will not show a
difficulty context, A is the honest fallback (and Q6 falls back to B).

*Unblocks:* the same 16 occurrences as Q6. *Slice:* same as Q6 — fixture #13; amend before start
or run with A.

---

### Q8 — If a future export has `ScalingClass != 0`, should the tooltip hide the value, say "varies with level", or compute from `EffectRealPointsPerLevel`/`SpellLevels`?

*Measured:* **0 rows** with `ScalingClass != 0` in this pin; `SpellLevels` 13,195 rows, one per
spell, all `DifficultyID` 0; `MaxLevel != BaseLevel` in 3,215; `SpellLevel != BaseLevel` in 9,010.
There is no row to validate a computation.

| | Option | What the live tooltip shows | Cost / data |
|---|---|---|---|
| **A** | Hide/reject the slot (`not resolved — scaling`); never compute | Scaled slots raw/hidden with a distinct state | A future rule; the code already rejects such slots (existing test #6 expects no value emitted) |
| **B** | Say "varies with level" as the user-facing state, backed by A | An explicit non-number; no computation | New copy/state; no data |
| **C** | Compute from `EffectRealPointsPerLevel` and `SpellLevels` | Numbers — but no formula, rounding, or level context is defined, and 0 rows exist to validate it | High; needs a formula and a level-context rule |

**Recommended: A now, with B as the wording when a future build has rows; C rejected.** With 0
rows, C cannot be validated and would invent a formula; A is already the implemented strict
behavior and B is a presentation of it. Write the rule now so a future build is deterministic.
**The data cannot rank A/B/C on this pin — this is a risk-based pick.** *Unblocks:* future-proofing,
no current unblock. *Slice:* none (A matches the slice's scaling expectation; no scaling fixture
in the 3 reference records).

---

### Q9 — Are the 14,817 empty `Description_lang`, 28,402 empty `NameSubtext_lang`, and 24,955 empty `AuraDescription_lang` values deliberate "no text" or export completeness gaps? Is `""` ever a stand-in for missing?

*Measured:* 0 NULLs in all three columns; empty counts as above; 13 empty `SpellName` names, and
**all 13 have all three text fields empty** (coherent fully-empty records); 12,049 spells have zero
non-empty text lines, 12,033 with ≥1 effect row, 12,026 with ≥1 resolvable slot; 135 `Spell` rows
without `SpellMisc` (9 with tokens), 17 without `SpellEffect` (1 with tokens), 13 with neither; 3
orphan name IDs. ORACLE.md's existing row `Spell name / text / subtext → client` does not define
empty handling.

*API check:* `schema.spell()` treats `""` as present (it tests `is None`), so a fully empty spell
(e.g. ID 1, all three text fields empty) returns `availability: available`, `missing: []`,
`gaps: []` with empty field strings. The empty/missing distinction is therefore **not enforced in
the API envelope today** — the empty state has to be explicit in the render and, if the API contract
is kept, in the envelope too.

| | Option | What the live tooltip shows | Cost / data |
|---|---|---|---|
| **A** | Empty is a distinct "no text" state; render it; never fill; document the counts | `empty — present, no text` per field; no world text; coherent with the fully-empty records | None (already the house rule); an optional aggregate coverage count |
| **B** | Empty is a completeness gap: treat as missing and backfill from QuestieDB/Polestar where present | More text on ~14.8k spells — but world text in a client-stored field, with **no recorded first-party gap** (the column exists and is empty, not absent) | High (world joins on 14.8k rows); violates client tier-0; empty may be intentional (e.g. no aura description) |
| **C** | Empty is "not authored in enUS": render empty but disclose an aggregate coverage note/count per field (display-only) | Same as A plus a coverage disclosure; no data change | A cheap count/query + copy; risk: noise if shown per record |

**Recommended: A, with C's aggregate count if the owner wants transparency.** The house rule already
distinguishes empty from missing, and the data shows coherence (the 13 empty names are exactly the
fully empty spells; 12,049 zero-text spells), which supports absence as a state rather than random
gaps. B would break tier-0 without a gap. **The data supports A but cannot prove intent**
(deliberate vs gap) — say so in `ORACLE.md`.

*Unblocks:* honest empty states + optional coverage counts. *Slice:* none (the slice already renders
empty; 87/21992/1 include one empty-text record, ID 1).

---

### Q10 — Which name source is authoritative when `SpellName` has 33,191 rows vs `Spell` 33,188, with 3 orphan name IDs and 13 empty names?

*Measured:* `SpellName` 33,191 rows / 33,191 IDs; `Spell` 33,188 IDs; 3 orphan name IDs
(308853, 464808, 464847, all non-empty names); 0 `Spell` rows without a name row; 13 empty names,
all with all three text fields empty; `Spell` has **no name column** (ID + 3 text fields only);
`schema.spell()` would serve the 3 orphans as partial records (name set, text null,
gaps `spell_missing_row`/`spell_text_missing`).

| | Option | What the live tooltip shows | Cost / data |
|---|---|---|---|
| **A** | `SpellName.Name_lang` is the sole name source; 13 empties render `empty — present, no name`; the 3 orphan IDs are excluded from the spell surface (not a spell / 404) | 33,188 spell headers; 13 empty-name states; 3 orphan IDs not served | A filter/exclusion + empty copy; no new data (client-only) |
| **B** | Fill the 13 empty names from a world layer (recorded exception) | Names on 13 more spells; violates tier-0 (client has a row with `""`, not a gap) and adds a world layer to a client field | A world join for 13; low volume but a principle violation; a name alone on a fully empty record may mislead |
| **C** | Use the ID as the header when the name is empty (no empty text in the hero) | 13 headers as `#ID`; hides the empty state; conflates empty with missing | A render branch; low risk, but less honest |

**Recommended: A.** `SpellName` is the only name source; the 13 empties are coherent with fully
empty records; the 3 orphans are not spells and should not be served. B is rejected on tier-0; C is
a fallback only if the owner prefers no empty text in headers. Note: the orphan exclusion is an
**API-surface change outside the slice** — ship separately or with the Q12 follow-up.

*Unblocks:* correct headers + API 404s for 3 IDs; a small separate fix. *Slice:* none for
87/21992/1 (none are orphans; all have non-empty names).

---

### Q11 — Should resolved effect slots not referenced by text be promoted into hero lines (clearly labeled) or stay audit-only?

*Measured:* 21992 has slot 2 = 0 unreferenced; 33,153 spells have ≥1 resolvable slot; 9,770 have
≥1 `$sN` token (9,763 of those also have a resolvable slot; 7 have none); **23,390 spells have a
resolvable slot but no `$sN` token**; 12,049 spells have
zero non-empty text lines, 12,033 with effect rows, 12,026 with ≥1 resolvable slot; 16 zero-text
spells have no effect rows; spell 1 is a zero-text spell with 1 effect (slot 0 = 3) and a non-empty
name.

| | Option | What the live tooltip shows | Cost / data |
|---|---|---|---|
| **A** | Audit-only (current/default): unreferenced slots stay in the panel; no hero lines | 23,390 spells with extra slots in the panel only; hero stays text-driven; 21992's slot 2 stays out | None; already the brief's default and the slice's constraint. Risk: a player can't see effects absent from text — but text is the player-facing copy |
| **B** | Promote all unreferenced slots as labeled lines (`Effect slot N — value`) after text | Up to 23,390 spells get extra lines; 21992 would show a `0` line; risk of noise and invented-feeling content | Large render/panel change; data exists. Risk: real data, but not part of the spell's text; violates the no-invented-lines contract |
| **C** | Promote only when the spell has no text lines (zero non-empty text): 12,026 spells | Effect slots as the only content for 12,026 zero-text spells (including spell 1's `slot 0 — 3`); otherwise audit-only | A conditional rule + copy; data same. Risk: those spells may be placeholders/auras; raw effect numbers as a hero could still mislead, but better than an empty page |

**Recommended: A now; C is the only defensible promotion rule later, with explicit "effect slot"
labeling and never as prose. B rejected.** The hero's contract is the spell's text; 23,390 spells
have unreferenced slots and 21992's is a zero — promoting all would add noise and a `0` line. For
the 12,026 zero-text spells, an empty page with a panel is worse than labeled effect slots, so C is
a narrow future exception. *Unblocks:* a clean first slice; C later (would need a slice amendment).
*Slice:* none — the slice already mandates audit-only, and 21992's slot 2 stays out.

---

### Q12 — Is P1.1 record-page-only, or must `/embed/tooltips.js` and the API follow the same resolved/unresolved contract?

*Measured:* `/api/v1/spells/{id}` returns raw fields only (`name`/`subtext`/`description`/
`aura_description` via `schema.spell`), no effect values or resolved lines; `/embed/tooltips.js`
consumes that API; the Blizzard spell endpoint serves 5/100 random IDs (95% 404), so an API-first
path cannot cover the catalog; the record page is server-rendered; P1.1 scope is record-page-only.

| | Option | What the live tooltip shows | Cost / data |
|---|---|---|---|
| **A** | Record-page-only; API/embed stay raw; follow-up only if needed | Resolved lines on `/spells/{id}` only; embed/API unchanged | Smallest; no openapi/contract change; satisfies the slice. Risk: embed/API users don't see resolved values |
| **B** | Additive API fields (resolved + unresolved per token) while keeping raw keys; embed switches when present, falls back to raw | API consumers and embed get resolved values; raw keys unchanged (additive, backward-compatible) | Medium — a new API capability (not a pass-through), openapi update, embed change, tests; intersects queued card `t_60a11b5d` (free API + embeds). Risk: the embed is a public consumer; changing its contract is a consumer change; rate limits |
| **C** | Full embed parity: embed renders the hero (lines, chips, panel) client-side from the API | Parity — but duplicates the resolver in JS (drift risk) and requires the API to ship resolved values | High (JS resolver + API + tests); two implementations of the precedence rule |

**Recommended: A now; B as the follow-up if embed parity is wanted; C rejected.** The slice is
record-page-only and the API has no effect data today; adding it is a separate capability with its
own contract/tests; the Blizzard API can't be the source (5/100); C duplicates the resolver.

*Unblocks:* the slice; B later, and it changes `t_60a11b5d`'s scope. *Slice:* none
(record-page-only is the slice's scope).

---

## 4. Summary — 12 recommendations

| # | Question (short) | Recommended pick | What it unblocks | `t_8e6249bf` slice impact |
|---|---|---|---|---|
| 1 | Amount column + `0` semantics | **A** — `EffectBasePointsF`, `0` = true zero | `$sN` hero numbers (14,031); amount semantics for future effect lines; an evidence ticket for the 170 base-0/alt cases | None (slice already uses base) |
| 2 | `$x1` meaning | **A** — leave unresolved, register undeclared; B later by evidence | Honest state for 138 tokens; data-dictionary ticket | None (`$x1` stays raw) |
| 3 | `$27648s1` cross-spell | **B** — follow, depth-1/cycle/same-export/strict-uniqueness gate, two-chip provenance | 2 cross-spell resolutions (21992 → −20) | **Amend one expectation** (21992 `$27648s1` resolves) before start, or run A for the slice |
| 4 | `$d` duration field | **A** — `Duration`; `MaxDuration` only when `Duration`=0; ignore per-level/resource in v1 | The `$d` duration line (4,225 spells) — future step | None (`$d` not rendered) |
| 5 | Bare-token namespaces | **A** — no mapping; B later by evidence; C rejected | Undeclared-token registry + mapping roadmap | None (out of scope) |
| 6 | Ambiguous slots presentation | **C** conditional on 7B — pick the difficulty-0 row; else B "varies" | 16 ambiguous occurrences resolving deterministically | **Amend fixture #13** before start, or run A |
| 7 | Difficulty scoping | **B** — filter to declared display difficulty 0 (base/all), require agreement within it | The same 16 occurrences; a documented difficulty context | **Amend fixture #13** before start, or run A |
| 8 | Future `ScalingClass != 0` | **A** now (hide/reject), **B** wording later; C rejected | Future-proofing only; no current unblock | None (matches slice scaling expectation) |
| 9 | Empty text: deliberate vs gap | **A** — empty is "no text", never fill; optional C aggregate count | Honest empty states; optional coverage counts | None (slice already renders empty) |
| 10 | Name source / orphans / empty names | **A** — `SpellName` sole source; 13 empty-name states; 3 orphans excluded | Correct headers; API 404s for 3 orphan IDs; small separate fix | None for 87/21992/1 |
| 11 | Promote unreferenced slots | **A** now (audit-only); **C** later for zero-text spells (12,026); B rejected | A clean first slice; C as a narrow future exception | None (slice mandates audit-only; 21992 slot 2 stays out) |
| 12 | Record-page-only vs embed/API parity | **A** now; **B** later (additive API + embed fallback); C rejected | The slice; B later, changing `t_60a11b5d`'s scope | None (record-page-only is the slice's scope) |

**Answer line:** `1A, 2A, 3B, 4A, 5A, 6C, 7B, 8A, 9A, 10A, 11A, 12A`
(with 6C conditional on 7B; if 7B is not adopted, 6B).

---

## 5. Where the measured data cannot support an option

- **Q2 and Q5:** the data supports **non-resolution only**. No source publishes `$x` or the bare-token
  namespaces, so there is no evidence-backed option that resolves them. Any resolution needs an
  evidence ticket (Q2B / Q5B) with a stated threshold; a column guess is not an option the data
  can rank.
- **Q8:** 0 `ScalingClass != 0` rows, so the data cannot rank A/B/C at all. The pick is risk-based
  (A + B wording), written now for future determinism.
- **Q1:** the data supports the **impact** (170/14,160 = 1.2%) and the column semantics by
  construction (base is the amount; `ChainAmplitude` is a multiplier), but not that base 0 is a
  true zero versus a missing amount. A is a risk-based pick, not a measured optimum; the 170 need
  an evidence check.
- **Q9:** the data shows coherence (empty names ⇔ fully empty records; 12,049 zero-text spells) but
  cannot prove intent — deliberate "no text" versus a completeness gap. The pick assumes absence
  is a state; ORACLE.md should record that intent is not provable from the export.
- **Q11:** the data supports both A and C (counts: 23,390 vs 12,026), but the choice is product/UX,
  not measurement. A is recommended on the text-contract argument.
- **Q12:** the data supports A (no API effect data; 5/100 API coverage) but not whether embed parity
  is wanted — that is a product decision for B.
- **Q3, Q4, Q6, Q7, Q10:** the data does support the recommended option (target 27648 is a real,
  unambiguous spell; the duration dictionary is complete for nonzero indices; ambiguity is
  cross-difficulty; `SpellName` is the only name source; the 3 orphans and 13 empties are countable).

---

## 6. Out of scope (this document)

- No code changes, no `ORACLE.md` edit, no export/expected-CSV edit, no server/API/embed change.
- Does not resolve token semantics beyond the picks; no world-layer data; no effect-name lines; no
  corrections-flow change; no localization beyond enUS; no PTR/future builds.
- Does not rule on the 170 base-0/alt cases beyond opening the evidence ticket; does not implement
  any option; does not decide embed parity timing.
- No legal/publishing determination, no asset-pack or data-redistribution question.

## 7. Open decisions only the owner can rule

1. Is display difficulty 0 (base/all) a legitimate tooltip context? (Q7 — gates Q6 C vs B)
2. Are cross-spell references in v1 or later? (Q3 — gates 21992's expectation)
3. Does the 170 base-0/alt evidence ticket run before v1? (Q1)
4. Are per-level/per-resource duration qualifiers wanted in v1 or later? (Q4)
5. Is any bare-token namespace in scope for v1? (Q5)
6. Is effect-slot promotion for zero-text spells (C, 12,026) in v1 or later? (Q11)
7. Is embed/API parity a v1.1 goal, and does it land in `t_60a11b5d`? (Q12)
8. Are the 3 orphan `SpellName` IDs a 404, or a quarantine in the export? (Q10)
9. Rules version and home: v1.2 rows in `ORACLE.md`, or a separate spell-oracle section?
10. Should the 13 empty-name / empty-text records be called "empty" consistently everywhere (headers, panel, API)?

## 8. Smallest first slice after the answers

Keep `t_8e6249bf` as the proof: record page, `$sN` only, with honest unresolved states and the
corrected `N found · M resolved · K unresolved` header.

- `/spells/87` — 2 found · 2 resolved · 0 unresolved; two chips; duplicate adjacent text collapsed.
- `/spells/21992` — 5 found · 2 resolved · 3 unresolved; `$s1`/`$s2` resolved with chips;
  `$x1`/`$d` raw with distinct states; `$27648s1` raw **unless pick 3B**, in which case it resolves
  to −20 with a two-chip provenance; no slot-2 line.
- `/spells/1` — one empty state; no panel; no "not in export" for the existing row.
- Appendix A fixtures: no `SpellEffect` → "not in export"; ambiguous slot → per Q6 (difficulty-0
  value if 7B, else "not resolved — ambiguous slot"); referenced zero → `0` with chip; optional
  scaling synthetic → rejected (Q8A).
- No regressions in existing resolver/ask tests; API schema unchanged; 390px no overflow; reload
  deterministic; detector 0 warnings at 1440 and 390.

If picks 3B and/or 7B/6C are chosen, amend the card's 21992/fixture-#13 expectations **before**
bender starts; do not land a slice that contradicts its own out-of-scope list.

## 9. Effect on already-queued work (`t_8e6249bf`)

`t_8e6249bf` is **not started** (blocked on Maps v1 Card B `t_469f803c`). No recommendation
requires a code change to it. Two picks would change its **expected strings**, both in a not-started
card → one-line amendments before start, not a regression:

- **3B** — 21992's `$27648s1` would resolve to −20 instead of staying raw.
- **7B/6C** — the ambiguous-slot fixture would show the difficulty-0 value instead of
  "not resolved — ambiguous slot".

All other picks are slice-neutral or future-only. Q12B would intersect `t_60a11b5d` (free API +
embeds); Q10A's orphan exclusion is an API-surface change outside the slice. No pick changes the
Maps v1 gate or the `server.py` hotspot work. If the owner wants the slice frozen exactly as
written, pick 3A and 7A/6A for the slice and land 3B/7B in follow-up cards.
