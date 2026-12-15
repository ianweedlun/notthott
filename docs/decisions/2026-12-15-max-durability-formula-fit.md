# Max durability: the formula, fitted and validated against the server extract

**Date:** 2026-12-15
**Status:** validated on the 1.12.1 CMaNGOS extract + the 1.60.1.71427 client tables,
cross-checked against live play observations (433 items) and the wago.tools/db2
1.60.1.71346 export (attribute layer; see the cross-check section below). See
"What ships" below.
**Relates to:** `2026-12-15-client-data-oracle-and-receipts-ruling.md` (max durability is a
tier-2/server field), `docs/data-precedence.md` (`item.max_durability`).

## The question

Does the client compute max durability from type×quality (or type×quality×level), or does it
receive the value from the server? And if a formula derives it, does the documented one
hold on the real stored values?

## Answer in one line

The value is **server-authored** (the `item_template.MaxDurability` column, with per-item
overrides). It is also **derivable** from client data — but the documented formula is
incomplete: it omits the armor-material factor and uses the wrong level ramp. The fitted
model below reproduces the stored values at **98.4% within 5 points (MAE 0.72)**; the
documented formula reproduces them at **20.6% within 5 (MAE 22.5)**.

## Provenance

- **Stored column (authoritative):** `item_template.MaxDurability`, `SMALLINT UNSIGNED`,
  default 0, "The maximum durability of this item" (AzerothCore/TrinityCore/MaNGOS schema).
  The CMaNGOS classic-db extract (`item_template_durability.csv`, 17,718 rows, 8,163 with
  durability > 0) is the tier-2 source the read model already joins.
- **Documented formula (Wowpedia, "Durability → Maximum durability"):**
  - Armor: `5 × round(25 × Cquality × Ctype)`, Cquality poor/common/uncommon 1.00, rare
    1.20, epic 1.43, legendary 1.76; Ctype hand/waist/wrist 0.32, feet 0.44,
    head/shoulder 0.55, legs 0.66, chest 0.92.
  - Weapons/shields: `5 × round(17 × Cquality × Cwtype)`, Cwtype wand/dagger/fist 0.65,
    bow/crossbow/gun 0.79, 1H axe/sword/mace 0.90, shield/staff/polearm/2H 1.00; epic
    two-handers and shields are 5 low.
  - The page presents these as fact **without a derivation citation** (2026-12-15 check:
    editor Gourra, no data source; the 1.12.1 `Item.dbc` has only 8 fields and no
    durability column). That gap is what this note closes by fitting the stored values.

## Data and method

- **Server extract:** `cmangos-item-durability-1.12.1/item_template_durability.csv`
  (17,718 rows; 8,163 with `MaxDurability > 0`; 9,555 undurable/0).
- **Client attributes:** `client-tables/1.60.1.71427/Item.csv` + `ItemSparse.csv`
  (19,377 sparse rows; `OverallQualityID`, `ItemLevel`, `InventoryType`, and `Item.ClassID/
  SubclassID/InventoryType`).
- **Join:** on entry, keeping only rows where class, subclass **and** inventory type agree
  between the extract and the client (3,918 of 8,163; the rest are not in this client build
  or disagree on a slot). 4,245 extract rows do not strict-join; 70 scored rows have no
  ilvl≥28 base for their key.
- **Live cross-check:** `eg-link-output-wowf/.../1.60.1.71346/durability.json` — 804 item
  IDs with max durability observed in live play (Efficient Games, CC BY 4.0); 433 join to
  the client attributes. This is an independent, current-build observation set.

Two structural findings fell out of the data:

1. **Armor durability depends on material (subclass), not just slot.** For a fixed slot and
   quality, modal max rises cleanly cloth → mesh → leather → mail → plate (e.g. chest,
   q0–2, ilvl≥28: inv 5 → 70/85/100/100/115). The documented formula has no material
   factor; that alone is most of its error.
2. **The level ramp is not `ilvl/28`.** Below ilvl 28 the value runs from ~45–50% of the
   ilvl-28 base at ilvl 1 up to 100% at ilvl 28 (e.g. mesh chest: 35 at ilvl 1–4, 40 at
   5, 45 at 8–10, 50 at 12–15, 55 at 17, 60 at 20–22, 65 at 23–26, 70 at 27). A plain
   `ilvl/28` scale under-predicts low-level items badly.

## The fitted model

```
base(cls, inv, subclass, quality) = modal server MaxDurability among ilvl >= 28
max = round(base * ramp(cls, ilvl))

ramp armor  (class 4): 0.45 + 0.50 * ilvl/28      (1.0 at ilvl 28)
ramp weapon (class 2): 0.25 + 0.70 * ilvl/28      (1.0 at ilvl 28)
```

The base table (263 keys = class × inventory type × subclass × quality) is fitted from the
extract, not hand-authored; the ramps were chosen by grid search (best MAE 0.719 vs
0.753 for the rounder 0.25/0.75 weapon split). The base carries the material factor
implicitly, which is why the model needs no separate material term.

## Results (full extract, 3,918 strict-joined / 3,848 scored)

| model | exact | within 5 | > 5 | MAE |
|---|---|---|---|---|
| fitted (base + ramps) | 2,708 (70.4%) | 3,787 (98.4%) | 61 (1.6%) | **0.719** |
| documented Wowpedia | 387 (9.9%) | 808 (20.6%) | 3,110 (79.4%) | 22.5 |

Independent live cross-check (433 observed, 421 scored): 201 exact (47.7%), 412 within 5
(97.9%), 9 > 5, MAE 1.128.

**Exception set:** 61 rows (1.6%) miss by > 5, all one-sided (server lower than the
fit; no row is > +5). All 61 have an ilvl≥28 base key; the misses are low-ilvl
behavior/overrides, not missing keys. Split: 55 low-level shields (class 4 inv 14
sub 6, ilvl 1–16: server 20–55 vs fitted 40–63), 3 crafted ilvl-54 armor pieces
(entries 12018/12021/12041, −10 each), and 3 weapon/item overrides (Cragwood Maul
−15, Staff of Soran'ruk −13, Blackfang −7). The separate 70 scored rows with no
ilvl≥28 base for their key are unscored, not exceptions. Enumerated in full by
`testing/max_durability_fit.py --out report.json`; the gate's committed register
(`testing/fixtures/max-durability/wago-crosscheck.json`) fails on any >5 row not
listed. The 9,555 `MaxDurability == 0` rows are undurable by schema/default and are
excluded from scoring, not residuals.

## Cross-check against wago.tools/db2 (1.60.1.71346)

The ruling's independent-validation step: compare the derivation against the
wago.tools CSV export for 1.60.1.71346 (Forever), enumerate/classify every
disagreement (formula exception vs our bug vs export quirk), and gate it.

**What the export can and cannot answer.** wago.tools/db2 is client DB2. It has
class/subclass/material/inventory type/item level/quality — the formula's inputs —
but **no `MaxDurability` column** (server-side `item_template`). So the export
cross-checks the attribute layer and the fit's inputs; the value cross-check is the
independent live 1.60.1.71346 observation set (Efficient Games, 804 items, 433 that
join to client attributes). This is not a gap in the check: the value oracle is the
server extract/live observations, and the client export cannot carry the column.

**Attribute agreement (1.60.1.71346 wago vs our 1.60.1.71427 client tables).**

| table | common rows | field diffs | wago-only | ours-only |
|---|---|---|---|---|
| Item | 31,984 | 0 | 27 | 0 |
| ItemSparse | 19,377 | 0 | 26 | 0 |

All common rows agree on every compared field (class/subclass/material/inventory type;
item level/quality/inventory type/material). The 27/26 wago-only IDs are the same
encrypted-section export gaps as the same-build control: our 71427 reader skips
TACT-encrypted sections (source.json records 77 Item / 88 Sparse skipped), and all
27/26 are present in wago 1.60.1.71427, so they are export quirks, not build
differences. The same-build control (our 71427 vs wago 71427) is 31,984/0/94 and
19,377/0/89 — the 94/89 gaps, all in encrypted sections, **0 of them in the 8,163
durable server rows or the 804 live observations**. So the scored durability
population is 100% covered by both sides.

**Refit vs the export.** Re-fitting the base table with the wago 1.60.1.71346
attributes (instead of the 71427 client tables) reproduces the fit exactly: 3,918
joined, 263 base keys, 3,848 scored, 61 >5, MAE 0.719, and the same 61
(entry,pred,err) tuples. The independent export does not move a single prediction.

**Exception register (the disagreements, classified).**

| register | n | classification | detail |
|---|---|---|---|
| server >5 | 61 | formula exception, all lower | 55 low-ilvl shields (inv14/sub6, ilvl 1–16; −6…−20), 3 crafted ilvl-54 armor (−10), 3 weapon/item overrides (−15/−13/−7) |
| live >5 | 9 | formula exception, all lower | all low-ilvl inv14/sub6 shields; 7 are in the server 61, 2 are live-only unnamed low-ilvl shields (246265 ilvl14 q2, 263305 ilvl10 q2) |
| export gaps | 94 Item / 89 Sparse | export quirk | encrypted-section IDs absent from our 71427 read; 0 in server/live; not formula exceptions |
| our bug | 0 | — | no unexplained >5 row; no gap in a durability set; no attribute diff |

The 7 live/server overlap entries match on pred/err; the 2 live-only are the same
low-ilvl shield pattern. The live score is 433 observed / 421 scored / 412 within 5
(97.9%) / 9 >5 / MAE 1.128; the server fit is 3,918 joined / 3,848 scored /
3,787 within 5 (98.4%) / 61 >5 / MAE 0.719.

**Epic 2H/shield −5 — corrected.** The "epic 2H/shield −5" is not a clean uniform
residual. The fitted base carries the quality offsets implicitly: for inv 17 and
inv 14, the q4 base is **120**, which equals the documented
`5*round(17*1.43)=120` — no separate −5 at q4. The −5 appears at **q5** for 2H:
inv 17 q5 base **145** vs documented `5*round(17*1.76)=150`. So the documented
"epic two-handers and shields are 5 low" note is not a q4 rule in the stored data;
the base table handles it, and the 61 residuals are low-ilvl shields/crafted armor/
weapon overrides, not the epic carve-out. This corrects the earlier doc phrasing.

**Gate.** `testing/max_durability_wago_gate.py` re-runs the register offline from
the committed fixture (base table + 94 gaps + 61/9 exceptions) and fails on count/ID
drift, stale predictions, a gap in server/live, a 1346-only ID outside the 1427 gaps,
an unexplained classification, or a moved epic-carve-out value.
`--full` re-runs everything from the local wago 1346/1427 CSVs, client tables,
CMaNGOS extract and live json and diffs it against the fixture. `max_durability_gate.py`
runs the wago check first, so the single gate command covers both. CI runs the offline
gate; `--full` is the local/deploy re-validation.

## Does the client compute it or receive it?

- The client **cannot return the authoritative stored value**: across all 1,161 client tables
  there is no `MaxDurability` column. `ItemSparse`/`Item` carry class/subclass,
  `InventoryType`, `ItemLevel`, `OverallQualityID` — the *inputs* — but not the cap, and no
  per-item overrides.
- The UI (`exportInterfaceFiles` dump, 5,163 files) only **reads** it:
  `GetInventoryItemDurability` / `C_Container.GetContainerItemDurability` return
  current+max, and Garrison follower data provides it; the durability frame mixin renders
  those values. There is no `Cquality`/`Ctype`/`Cwtype` and no 25/17/5 formula in the UI.
- So the client either receives the value from the server or computes it internally in
  `Wow.exe` from the same inputs. **The disassembly is the tiebreaker and was not run here**:
  no `Wow.exe` is present locally (the 183M `wow-client/Data` is CASC data, not the exe;
  the repo has no exe), and a static/executable analysis of the retail PE is a separate,
  heavier task than this fit.
- Practical upshot for the read model: the server extract remains the oracle (tier 2), and
  the client can *derive* the same number for formula-following items from its own tables
  — which is what the fitted model demonstrates. If a future build moves the cap into the
  client as a computed value, the fitted model is the fallback; the extract still wins for
  overrides.

## Keeping it current

Trigger: a new client build or a new extract (`testing/client_build_watch.py --check` for
the census pin, manifest pins). Then: re-extract → re-run
`python3 testing/max_durability_fit.py --cmangos <new csv> --client <new tables> --live <new json>`
→ re-fit the base table/ramps if they drift → cross-check the live set → refresh
`testing/fixtures/max-durability/fixtures.json` (full_data block) and
`testing/fixtures/max-durability/wago-crosscheck.json` (regenerate from the new wago
1.60.1.71346/1.60.1.71427 exports and the new exception register) → `python3
testing/max_durability_wago_gate.py --full --cmangos … --client … --live … --wago1346-*
--wago1427-*` → `python3 testing/max_durability_gate.py` → commit. The gate fails if
MAE > 2 or >2% of rows miss by > 5, so a silent formula drift is red by name; the wago
gate fails on any unexplained >5 row, any export gap in a durability set, or any
count/ID/prediction drift.

## What ships

- `testing/max_durability_fit.py` — fit/validate/report (local, study-only inputs; JSON out).
- `testing/max_durability_gate.py` — fixture gate + full-data regression guard; runs the
  wago cross-check fixture first, so one command covers both.
- `testing/max_durability_wago_gate.py` — wago.tools/db2 cross-check gate: offline
  fixture re-run and `--full` recompute vs the local 1.60.1.71346/1.60.1.71427 exports.
- `testing/fixtures/max-durability/fixtures.json` — 33 hand-checked rows (16 base, 10
  low-ilvl, 4 where the documented formula is wrong, 3 known exceptions) + the 24 base keys
  they need + the recorded full-data summary.
- `testing/fixtures/max-durability/wago-crosscheck.json` — the 263-key fitted base, the
  94 export gaps (0 in server/live), the 61 server / 9 live >5 register with classifications,
  and the recorded totals. This is the offline gate fixture.
- This decision note.

Raw extracts and client tables stay in `wow-sync/` (gitignored) and
`/home/ian/notthott/wow-client` (local); nothing client-derived is committed beyond the
33-row hand-checked slice.
