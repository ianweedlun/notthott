# Max durability: the formula, fitted and validated against the server extract

**Date:** 2026-12-15
**Status:** validated on the 1.12.1 CMaNGOS extract + the 1.60.1.71427 client tables,
cross-checked against live play observations (433 items). See "What ships" below.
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

**Exception set:** 61 rows (1.6%) miss by > 5; the largest are ilvl 1 items whose key has
no ilvl≥28 member (e.g. entries 2362/876/11199/11200/11201, class 4 inv 14 sub 6 q1,
server 20 vs fitted 40). They are enumerated in full by
`testing/max_durability_fit.py --out report.json` and classified per item: mostly
low-ilvl/no-base-key and per-item overrides, not a systematic formula error. The gate
treats > 5 as unexplained and fails unless the row is a listed known exception.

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
`testing/fixtures/max-durability/fixtures.json` (full_data block) → `python3
testing/max_durability_gate.py` → commit. The gate fails if MAE > 2 or >2% of rows miss by
> 5, so a silent formula drift is red by name.

## What ships

- `testing/max_durability_fit.py` — fit/validate/report (local, study-only inputs; JSON out).
- `testing/max_durability_gate.py` — fixture gate + full-data regression guard.
- `testing/fixtures/max-durability/fixtures.json` — 33 hand-checked rows (16 base, 10
  low-ilvl, 4 where the documented formula is wrong, 3 known exceptions) + the 24 base keys
  they need + the recorded full-data summary.
- This decision note.

Raw extracts and client tables stay in `wow-sync/` (gitignored) and
`/home/ian/notthott/wow-client` (local); nothing client-derived is committed beyond the
33-row hand-checked slice.
