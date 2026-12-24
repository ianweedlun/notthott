# Client `GameObjects` anomaly — investigation

**Task:** `t_10bfed2c` (open decision 7 in `docs/evidence/DEEP-SPIKE-EG-LINK.md`). **Date:** 2026-12-22.
**Read-only investigation** — no code changes, no export edits, `PLAN.md` untouched.

This report quotes **IDs, counts and field names** from our private layers
(`wowf-1.60.1.71542.sqlite`, world v2, Polestar prototype sqlite) and never their
row values. Values quoted from EG Link are public CC BY 4.0 data.

---

## 0. Verdict (one paragraph)

**There is no definitions/export mapping error, and nothing to fix in
`forever-db` or in our reader.** The export's `GameObjects` table matches the
WoWDBDefs definition for build `1.60.1.71542` exactly (same layout hash, same
26 expanded columns, same embedded snapshot that produced it), the exporter
reports 0 skipped rows, and the independent PTR CDN export contains the
identical 1,526 IDs. The client-shipped DB2 is simply **not a game-object
template catalogue**: it is a small placed-object subset — each row carries one
placement (`Pos`/`Rot`/`OwnerID`=Map/`Scale`) — holding almost exclusively
`TypeID` 5 (generic) objects. EG Link's `object_details`, by its own
documentation, is the complementary population: *"every game object a player's
game asked about"* from caches of **server answers**. Objects already shipped
in the client DB2 are never asked about, so they never enter such a cache —
which is why the overlap is exactly 0 rather than merely small. Confidence:
**high** that there is no export/DBD error (direct hash/column evidence);
**medium-high** on the exact EG cache-miss mechanism (see the creature
counterexample in §5.3).

**Operational consequence:** stop treating client `GameObjects` as a validation
oracle for EG `object_details`. There is nothing to join on, by construction.
Object pages must union the layers by ID (§6).

---

## 1. What tables exist (no template table hiding elsewhere)

Tables matching `%GameObject%`/`%Object%` in
`/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (15), with `_tables` rows:

| Table | Rows (`base_rows`) | Layout | Note |
|---|---:|---|---|
| `GameObjects` | 1,526 | `44BD453C` | the anomalous table (§2–4) |
| `GameObjectDisplayInfo` | 3,282 | `16D1DD61` | display models/materials; `DisplayID` FK target |
| `GameObjectDisplayInfoXSoundKit` | 343 | `70E1497B` | display→sound-kit links |
| `GameObjectArtKit` | 16 | `F1996F13` | |
| `GameObjectLabel` | 1 | `E55A8C65` | |
| `SpellFocusObject` | 246 | `782EE721` | spell focus by object — a lookup, not templates |
| `LivingWorldObjectTemplate` | 2 | `C3D5DF0A` | only `ID`, `WorldStateExpressionID` — not a template catalogue |
| `LiquidObject` | 1,270 | `CB0D39E8` | liquid types |
| `ObjectEffect` / `ObjectEffectPackageElem` | 72 / 61 | — | effect packages |
| `GameObjectAnimGroupMember`, `GameObjectDiffAnimMap`, `GameObjectDisplayCondition`, `ObjectEffectModifier`, `QuestObjective` | 0 | — | empty at this build |

There is **no** `GameObject`, `GameObjectTemplate` (or addon) table in the
export, and none in the WoWDBDefs manifest for this client lineage:
`GameObjectsClient.dbd` exists upstream but defines only a `BUILD
5.0.1.15464-5.0.1.15589` (retail) block. The modern template catalogue lives
server-side; the client DB2s contain the display/auxiliary tables above plus
the placed subset in `GameObjects`. (Verified, not assumed: table list from
`sqlite_master`, DBD list from WoWDBDefs `definitions/` at `8121761…`.)

## 2. Export metadata: decoder matched the DBD, skipped nothing

`_tables` row for `GameObjects`: `fdid=841620`, `table_hash=13C403A5`,
`layout_hash=44BD453C`, `matched_by='layout'`, `status='ok'`,
`base_rows=1526`, `hotfix_upserts=0`, `hotfix_deletes=1`,
`hotfix_reverts=221`, `hotfix_errors=0`, **`skipped_rows=0`,
`skipped_sections=0`**, `error=NULL`.

`_meta`: `build_version=1.60.1.71542`, `build_key=8974db19…`,
`dbcache_status=applied`, `exported_at=2026-12-22T01:34:11Z`,
`defs_origin=embedded`, `defs_wowdbdefs_commit=3a7954cf…` (2026-11-20),
`defs_generated_at=2026-11-21T15:04:31Z`.

Independent replication: the PTR probe export
(`wowf-1.60.2.71567-cdn.sqlite`, CDN-sourced, different build) also has
`GameObjects` `layout_hash=44BD453C`, `status='ok'`, `base_rows=1526`,
`skipped_rows=0` — and its ID set is **identical** to 71542's (1,526/1,526,
same `TypeID` split). A player-cache sampling artefact or a one-off exporter
drop cannot produce that; the shipped file itself has 1,526 rows.

## 3. Column layout vs DBD at 1.60.1.71542: exact match, no shift

WoWDBDefs `definitions/GameObjects.dbd` @ `8121761b42268d411e6bc2a3c9294e0c93c609e3`,
`LAYOUT 44BD453C` block (explicitly lists `BUILD 1.60.1.71542`, among
`1.60.1.69876…71542` and retail 12.1/12.2 builds):

```
Name_lang  Pos[3]  Rot[4]  $id$ID<32>  $relation$OwnerID<32>  DisplayID<32>
Flags<32>  Scale  TypeID<32>  PhaseUseFlags<32>  PhaseID<32>
PhaseGroupID<32>  Field_11_0_0_54210_011<u16>  PropValue<32>[8]
```

The export (26 SQL columns, `_columns` ordinals 0–25) is exactly the array
expansion of that block, in order: `Name_lang, Pos_0..2, Rot_0..3, ID (pk,
is_id), OwnerID (relation→Map.ID), DisplayID (→GameObjectDisplayInfo.ID),
Flags, Scale, TypeID, PhaseUseFlags, PhaseID (→Phase.ID), PhaseGroupID
(→PhaseXPhaseGroup.PhaseGroupID), Field_11_0_0_54210_011 (uint16), PropValue_0..7`.
The embedded snapshot that actually generated the export
(`forever.json.gz`, one entry per table) carries the identical `44BD453C`
layout and column list for `GameObjects`, and `manifest.json` agrees:
`tableHash=13C403A5`, `db2FileDataID=841620`.

So the "wrong layout/version → shifted columns" hypothesis is **ruled out**:
`TypeID` really is the DB2's type column, and its values (below) are what the
file contains. (`Field_11_0_0_54210_011` is `0` on all 1,526 rows.)

## 4. The 1,526 rows, measured

| Measure | Value |
|---|---|
| Rows / distinct `ID` | 1,526 / 1,526 |
| `ID` range, median | 80 … 706,263; median 505,665.5 |
| `ID` buckets | <1k: 70 · 1k–10k: 228 · 10k–100k: 205 · 100k–200k: 139 · 200k–400k: **0** · 400k–500k: 102 · 500k–600k: 560 · 600k–700k: 213 · ≥700k: 9 |
| `TypeID` | **5: 1,521** · 48: 3 · 38: 2 (the 5 non-5 rows are IDs 470201, 470212, 560030, 560031, 641919) |
| `Name_lang` | 105 rows empty (all 105 have `ID` ≥300k); 261 distinct non-empty values; length 0–41, mean 11.3 |
| `DisplayID` | 99 distinct; all 99 exist in `GameObjectDisplayInfo` (3,282 rows). Top: 308 (×178), 26 (×175), 27 (×159), 195 (×149), 22 (×139), 388 (×137), 150 (×128), 386 (×57) |
| `OwnerID` (Map relation) | 37 distinct values; top 1 (×391), 0 (×325), 2908 (×178), 2959 (×74), 2980 (×42), 3008 (×39), 3010 (×39). 1,068 rows' owner is in `Map`; 458 rows' owner (e.g. 2908, 2959, …) is **not** among `Map`'s 81 IDs — those owner IDs belong to content `Map` doesn't catalog at this build |
| `Pos_0/1/2` ranges | −14,253.9…15,877.4 · −6,259.4…16,346.3 · −61.3…1,354.5 (world coordinates) |
| `Rot` | 1,315 rows have `Rot_0=Rot_1=0` with `Rot_2/Rot_3` on the unit-quaternion circle (±1, ±0.7071…) — real placements, not garbage bits |
| `Scale` | 1.0 on 1,449 rows |
| `Flags` | 0 on 1,524 rows (8320 on 2) |
| `PhaseUseFlags` / `PhaseID≠0` / `PhaseGroupID≠0` | 1: 493 · 19 rows · 103 rows |
| `PropValue` (TypeID 5 rows) | top patterns: `(1,1,0,0,0,0,0,0)` ×1,356 · `(0,0,0,1,0,0,0,0)` ×113 · `(0,0,0,0,…)` ×26 · `(0,1,0,0,…)` ×26; indices 2, 5, 6 always 0 |

Row sample (IDs only, by design): first IDs 80, 81, 82, …, 99 (a consecutive
run); last IDs include 706263, 701692, 701672, 701663, 701658, 701653, 701651,
701647, 701646. Largest internal gap: 179224→423052.

Two structural facts stand out. First, every row is a **placement**: one
position, one rotation, one owning map, one scale. An abstract template
catalogue has none of those. Second, the population is type-homogeneous to a
degree no template catalogue is (99.7% one type, 99 distinct displays reused
across 1,526 rows, 261 distinct names).

## 5. Cross-layer comparison: same ID space, disjoint populations

Population sizes: client `GameObjects` 1,526 · EG `object_details` 6,212
(pin `36695d33…`, build `1.60.1.71542`) · world v2 `objects` 6,645 (QuestieDB,
`target_build=1.60.1.69893`) · Polestar `object` 10,917 (build 71346).

### 5.1 Overlap matrix (by `ID`)

| ∩ | client | EG | world v2 | Polestar |
|---|---:|---:|---:|---:|
| client (1,526) | — | **0** | 642 | 642 |
| EG (6,212) | 0 | — | 1,831 | 3,298 |
| world v2 (6,645) | 642 | 1,831 | — | 6,640 |
| Polestar (10,917) | 642 | 3,298 | 6,640 | — |

Union of all four: 14,716 IDs. Client-only (in none of EG/world/Polestar):
**884** — exactly the client's `ID` ≥300k rows.

### 5.2 The ID space is genuinely shared (not a numbering coincidence)

- All 642 client IDs <300k are in world v2, and the names agree **642/642**
  exactly; against Polestar 641/642. Client `ID` *is* the template entry ID.
- For those 642, QuestieDB lists exactly **one spawn for 640** (2 rows have an
  unparseable spawn blob): the client row is that single placement.
- EG type-5 records show the same `data[0..3]` pattern distribution as client
  `PropValue_0..3` on TypeID 5 rows — e.g. `(1,1,0,0)`: client ×1,356, EG
  type-5 ×467; `(0,0,0,1)`: client ×113, EG type-5 ×90. Same semantics,
  disjoint ID sets.
- Display space is shared too: 6,208/6,212 EG rows have `displayId` present
  in client `GameObjectDisplayInfo`; all 99 client displays are present, 32
  of them also used by EG rows.
- Buckets make the disjointness precise: client rows ≥300k (884) are in **no**
  other layer; EG rows ≥300k (3,164) are in Polestar 363×, world 0× (world
  v2's snapshot predates that ID block: max ID 300,142). The ≥300k block is
  newer Forever content that the Questie snapshot lacks entirely, split
  between the shipped client file (884 generic placements) and server answers
  EG captured (3,164 mixed types).
- EG's own types are broad (7: 1,753 · 8: 1,588 · 5: 992 · 3: 586 · 0: 262 · …,
  28 distinct types) and include types the client file never ships (38/48 are
  client-only; EG has neither). Object 2739 (the EG spike's sample) is in
  world v2 and Polestar (type 3) but in **neither** client nor EG — a chest
  the sampled players never asked about. Nothing anomalous.

### 5.3 Why zero, and the one caveat

EG's `DATASETS.md`: the six cache datasets come from *"cache files: what a
quest says, what a creature or object is"*, i.e. the game's cache of **server
answers**; `object_details` is *"every game object a player's game asked
about"*. A template already present in the shipped DB2 needs no server query,
so it cannot appear in that cache. The local `_hotfixes` stream tells the same
story from the other side: its 222 distinct `GameObjects` record IDs are
**disjoint from the client base rows** (77 of them are in EG `object_details`,
54 in world v2; all 222 are revert/delete/ignored), and EG's `hotfixes`
dataset (62 tables) does not include the `GameObjects` hash `13C403A5` at all.

Caveat, honestly stated: the analogous creature population is *not* disjoint —
client `Creature` has 190 rows, 86 of them also in EG `creature_details`
(only 1 of the 86 explained by a hotfix). So "never asked about" is not a
universal client rule; either EG's object pipeline additionally excludes
DB2-present IDs, or creature queries are issued even for DB2-known creatures.
From the data alone these two mechanisms are indistinguishable. Both produce
the same operational facts (§6), so the distinction does not block anything.

Name-based joining is not a workaround: client and EG share only **10**
distinct non-empty names (many-to-many generic labels; 454 EG rows share a
name with *some* client row). Do not merge layers by name.

## 6. Impact and recommendations

1. **Cross-validation against client `GameObjects` is permanently unavailable
   for EG object data — and always was.** Close EG-LINK open decision 7 as
   "explained, not a defect". The correct validation partners for
   `object_details` are world v2 (1,831 shared IDs, names equal 1,816/1,821
   named pairs in this re-measure) and Polestar (3,298 shared), plus the
   display check against `GameObjectDisplayInfo` (6,208/6,212 rows).
2. **Object pages should union by ID across layers** (14,716 IDs over the four
   layers) with per-layer provenance chips, because the fields are
   complementary and *never co-occur* client+EG at the current pins:
   client supplies the single placement (`Pos/Rot/OwnerID/Scale/Phase*`),
   `PropValue[0..7]`, name/display/type; EG supplies `type/displayId/name/
   size/data[35]/questItems/sources`; world supplies spawns-by-zone and
   `quest_ids`. A client-only page (884 IDs, 105 of them nameless) and an
   EG-only page each carry honest gaps — render them as missing, per house
   rules, never backfilled from the other layer.
3. **No fix anywhere:** not in `forever-db` (its export is bit-faithful: layout
   match, 0 skipped), not in the DBD (layout `44BD453C` correctly describes
   71542), not in our reader (we read `_columns` correctly). If a full client
   template catalogue is ever wanted, it does not exist in client DB2s at this
   build — the sources are server-answer caches (EG) and the world layers.
4. **Suggested drift guard for a future EG-import card** (not done here, no
   code in this card): assert `client ∩ EG == 0` and re-run the §5.1 matrix on
   every re-pin. A future non-zero overlap would falsify the complementarity
   explanation and should be investigated before trusting either layer.

## 7. What would confirm the mechanism outright

- EG Link's cache reader inspected (or its maintainer asked) whether
  `object_details` excludes DB2-present object IDs — distinguishes §5.3's two
  mechanisms.
- A fresh player cache checked ID-by-ID: shipped IDs (e.g. any of the 642
  classic client IDs) absent from object-template query answers, non-shipped
  IDs present after encounter.
- The retail client's `GameObjects` DB2 row count/type mix (wowdev.wiki was
  Cloudflare-blocked from this environment) — if retail shows the same
  generic-only placed subset, the Forever file is normal product behaviour.

## 8. Reproducibility (scratch only, not committed)

- Probes: `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_10bfed2c/probe.py`
  … `probe6.py` (read-only `sqlite3` mode=`ro` + stdlib `json`); outputs
  alongside. No hex dump of the raw DB2 was taken — the exporter's layout-hash
  match (§3) is stronger evidence than raw bytes, and the PTR reload (§2)
  replicates the row set independently.
- Pins: client export `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`
  (`exported_at 2026-12-22T01:34:11Z`); WoWDBDefs `8121761b…` (local checkout
  `/home/ian/notthott-external/WoWDBDefs`); EG
  `JIVESCORP/eg-link-output-wowf@36695d3301cdd49d4787ae2cca20547ae95e7a7e`
  (local pin copy from `t_8c949926`); world v2
  `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite`; Polestar
  `/home/ian/notthott-data/world-polestar-2026.12.1.sqlite`; PTR probe
  `/home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite`.
- Prior evidence: `docs/evidence/DEEP-SPIKE-EG-LINK.md` §3.5/§8/§9, `docs/evidence/DEEP-SPIKE-WOWDBDEFS.md` §3.
