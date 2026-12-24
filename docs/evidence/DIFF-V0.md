# Diff v0 — Forever 1.60.1.71542 vs Classic Era 1.15.9.71313

Deterministic per-record diff engine + report only. No page/server/ask
changes and no client values in this file: counts, table/column/field
names, hashes and pins only. Raw per-record verdicts live in the private
diff SQLite (field names + SHA-256 hashes, never raw values).

## Pins

| | Live (Forever) | Era (Classic Era) |
|---|---|---|
| File | `wowf-1.60.1.71542.sqlite` (private, outside repo) | `classicera-1.15.9.71313.sqlite` (private, outside repo) |
| product | `wowf` | `wow_classic_era` |
| build_version | `1.60.1.71542` | `1.15.9.71313` |
| build_key | `8974db196b2e67b4609f41ce1a88f552` | `e9ece7b81caa1e36953fda756d341de7` |
| locale | `enUS` | `enUS` |
| source | `local` | `cdn` |
| dbcache_status | `applied` (hotfixes applied) | `missing` (build-only, no hotfixes) |
| dbcache_sha256 | `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf` | `- (empty)` |
| defs_origin | `embedded` | `local` |
| defs_wowdbdefs_commit | `3a7954cfb8ee4f1132c83cd1859753294ee8964b` | `8121761b42268d411e6bc2a3c9294e0c93c609e3` |
| defs_sha256 | `b1599503477195004b00481ba8e77a0a1f9ae150adce6e9e659885c24d94eef1` | `46d9cd74b0d12761aafca26a2fcaa03bbdb1a0514237644eb9b2ce413ec11568` |
| tool_version | `v0.2.0` | `v0.2.0+eraspike1` |
| exported_at | `2026-12-22T01:34:11Z` | `2026-12-22T19:19:18Z` |
| tables_ok / failed | 1161 / 0 | 967 / 0 |

Inputs are opened read-only (`file:...?mode=ro`); the engine refuses to
run when live and era resolve to the same file, when outputs would
overwrite an input, or when either export lacks `_meta`/`build_version`.
Full `_meta` of both sides is flattened into the diff DB (`diff_meta`
keys `live._meta.*` / `era._meta.*`) and the JSON report.

## Engine

`toolkit/notthott/diff_exports.py` (stdlib `sqlite3` + `json`), wired as
`notthott diff-exports` in `toolkit/notthott/cli.py`. Private diff
SQLite: `/home/ian/notthott-data/diff-forever-1601-vs-era-1159.sqlite`
(16,527,360 bytes, sha256
`8c2fbbbb74e160f6cb9012b97ca0e39caceffda11dd1f8a043a6a03a2b2000a5`,
runtime 49.1 s; re-run produced a byte-identical file).

Diff DB schema (v1): `diff_meta(key, value)`,
`diff_table(...)` (the census below),
`diff_entity(kind, entity_id, verdict, changed_fields_json, live_hash, era_hash)`
(`verdict` in unchanged/changed/only_live/only_era; `changed_fields_json`
maps logical field names to `changed`/`only-live`/`only-era`),
`diff_kind_summary`, `diff_field_status`. No run timestamp is stored, so
re-runs are byte-identical.

Method, per shared table: id column = `ID`/`id` detection (case-insensitive
alignment, live name canonical); row identity by that id; values compared
only on the intersection of column names (layouts are never assumed
shared); duplicate ids per side are counted (0 found on either side).
Metadata tables `_meta`/`_tables`/`_hotfixes`/`_columns` are excluded
from the census (their content is the pins above). Census counts every
other table: **952 shared, 209 live-only, 15 era-only**. Of the shared tables,
156 have differing column lists between the two sides.
Tables skipped for lack of an `ID`/`id` column on both sides
(6): `BroadcastText`, `ModelFileData`, `ModifiedCraftingItem`, `ResearchProject`, `TextureFileData`, `UIEventToast` — their row
counts are in the appendix/JSON, their per-id counts are not computed.

Per-kind display fields (logical field -> resolved column per side; the
JSON report records the exact resolution for each side):

- **item**: `ItemSparse` (name=`Display_lang`, quality=`OverallQualityID`,
  item_level=`ItemLevel`, required_level=`RequiredLevel`) joined with
  `Item` for class=`ClassID`, subclass=`SubclassID`.
- **spell**: `SpellName` (name=`Name_lang`), `Spell` (rank=`NameSubtext_lang`),
  `SpellLevels` joined on `SpellID` (base_level=`BaseLevel`,
  spell_level=`SpellLevel`; if several `SpellLevels` rows exist for a
  spell the lowest `ID` wins, deterministically).
- **quest**: `QuestV2` (fallback `Quest`): title/level/zone/objectives_text
  candidate columns do not exist in either export — only
  `unique_bit_flag` (`UniqueBitFlag`) resolved, so quest verdicts below
  compare that field alone (see Caveats).
- **npc**: `Creature`: only name (`Name_lang`) resolved; level_min/
  level_max/faction/zone candidate columns do not exist in `Creature`
  on either side, so npc verdicts compare name alone.
- **object**: `GameObjects` (fallback `GameObject`): name=`Name_lang`,
  type=`TypeID`.

## Table census (summary)

Shared/live-only/era-only: **952 / 209 / 15**
(excluding `_meta`/`_tables`/`_hotfixes`/`_columns` and `sqlite_%`).
Full per-table census (live/era rows, both, only-live, only-era, changed
over intersecting columns) is in the JSON report and the appendix.
Note the census `changed` counts compare *all intersecting columns*,
so e.g. `ItemSparse` shows far more changed rows there than in the
display-field-only item verdicts below.

Era-only tables (15): `AlliedRaceRacialAbility`, `AoiBox`, `ArenaCcItem`, `CharStartOutfit`, `CreatureSpellData`, `GlyphSlot`, `ItemRandomProperties`, `ItemRandomSuffix`, `ItemUpgrade`, `RulesetItemUpgrade`, `ScalingStatDistribution`, `ScalingStatValues`, `SpellAuraVisXTalentTab`, `SpellCraftUI`, `WorldStateUI`.

Live-only tables (209): `AreaTriggerBoundedPlane`, `AreaTriggerDisk`, `AssistedCombat`, `AssistedCombatRule`, `AssistedCombatStep`, `AuctionHouseRedirect`, `AvailableSuperDistrict`, `AzeriteUnlockMapping`, `BarrageEffect`, `BattlePetTypeModifier`, `BattlePetXP`, `BroadcastTextDuration`, `Cfg_DatacenterLocality`, `Cfg_SuperDistrict`, `ChallengeModeItemBonusOverride`, `CharStartKit`, `CharacterLoadoutPet`, `ChrClassUIChrModelInfo`, `ChrCreateClassAnimTarget`, `ChrCreateClassAnimTargetInfo`, `ChrModelAltVariant`, `ChrModelAltVariantChoice`, `ChrModelAltVariantOption`, `ChrRaceRacialAbility`, `ChrSelectBackgroundCDI`, `CollectableSourceEncounter`, `CollectableSourceEncounterSparse`, `CollectableSourceInfo`, `CollectableSourceQuest`, `CollectableSourceQuestSparse`, `CollectableSourceVendor`, `CollectableSourceVendorSparse`, `ContentRestrictionRule`, `ContentRestrictionRuleSet`, `ContentTuningXExpected`, `ContentTuningXLabel`, `CooldownViewerItemSpell`, `CorruptionEffects`, `Covenant`, `CraftingDataEnchantQuality`, `CraftingDataItemQuality`, `CraftingDifficultyQuality`, `CraftingOrder`, `CraftingOrderHouse`, `CraftingQuality`, `CraftingReagentEffect`, `CraftingReagentRequirement`, `CreatureDifficultyTreasure`, `CreatureDisplayXUIModelScene`, `CreatureFamilyXUIModelScene`, `CreatureLabel`, `ExtraAbilityInfo`, `FFTTile`, `FlightCapabilityXGlideEvent`, `GameObjectLabel`, `GameParameter`, `GarrAutoCombatant`, `GarrAutoSpell`, `GarrAutoSpellEffect`, `GarrMissionSet`, `GarrTalTreeXGarrTalResearch`, `GarrTalent`, `GarrTalentCost`, `GarrTalentMapPOI`, `GarrTalentRank`, `GarrTalentRankGroupEntry`, `GarrTalentRankGroupResearchMod`, `GarrTalentResearch`, `GarrTalentSocketProperties`, `GlideEvent`, `GlideEventBlendTimes`, `GlobalGameContentTuning`, `GossipOptionXUIWidgetSet`, `GossipXGarrTalentTrees`, `ItemBonusList`, `ItemBonusListGroup`, `ItemBonusListGroupEntry`, `ItemBonusListWarforgeLevelDelta`, `ItemBonusSeason`, `ItemBonusSeasonBonusListGroup`, `ItemBonusSeasonUpgradeCost`, `ItemBonusSequenceSpell`, `ItemBonusTree`, `ItemBonusTreeGroupEntry`, `ItemCondition`, `ItemConversion`, `ItemConversionEntry`, `ItemCurrencyValue`, `ItemFixup`, `ItemFixupAction`, `ItemGroupIlvlScalingEntry`, `ItemLogicalCost`, `ItemLogicalCostGroup`, `ItemNameSlotOverride`, `ItemRecraft`, `ItemSalvage`, `ItemSalvageLoot`, `ItemXItemEffect`, `LabelXContentRestrictRuleSet`, `LevelExperience`, `LightDataGlobalVolumeFog`, `LiquidTypeXFFTTile`, `LivingWorldObjectTemplate`, `LoadingScreenSkin`, `LoreText`, `LoreTextPublic`, `MCRSlotXMCRCategory`, `MapRenderScale`, `MawPower`, `MawPowerRarity`, `ModelProperties`, `ModifiedCraftingCategory`, `ModifiedCraftingReagentSlot`, `MountEquipment`, `MountXSpellVisualKitPicker`, `PVPScoreboardCellInfo`, `PVPScoreboardColumnHeader`, `PVPScoreboardLayout`, `PVPStat`, `PathEdge`, `PerksActivity`, `PerksActivityCondition`, `PerksActivityTag`, `PerksActivityThreshold`, `PerksActivityThresholdGroup`, `PerksActivityXHolidays`, `PerksActivityXInterval`, `PerksActivityXTag`, `PerksUITheme`, `PerksVendorCategory`, `PerksVendorItem`, `PerksVendorItemUIGroup`, `PerksVendorItemUIInfo`, `PerksVendorItemXInterval`, `PlayerExpectedStat`, `ProfTraitPathNode`, `ProfTraitPerkNode`, `ProfTraitTree`, `ProfTraitTreeHighlight`, `ProfessionEffectType`, `ProfessionExpansion`, `ProfessionPropPoints`, `ProfessionRating`, `ProfessionTrait`, `ProfessionTraitXEffect`, `ProfessionTraitXLabel`, `ProfessionXRating`, `PvpBrawl`, `PvpSeasonRewardLevels`, `QuestHub`, `QuestXUIQuestDetailsTheme`, `RTPC`, `RTPCData`, `RaceStat`, `RecipeProgressionGroupEntry`, `RopeEffect`, `RuneforgeLegendaryAbility`, `Soulbind`, `SoulbindConduit`, `SoulbindConduitEnhancedSocket`, `SoulbindConduitItem`, `SoulbindConduitRank`, `SoulbindConduitRankProperties`, `SoulbindUIDisplayInfo`, `SoundParameter`, `SpellAuraNames`, `SpellClutterAreaEffectCounts`, `SpellClutterFrameRates`, `SpellClutterImpactModelCounts`, `SpellClutterKitDistances`, `SpellClutterMissileDist`, `SpellClutterWeaponTrailDist`, `SpellEffectNames`, `SpellEmpowerStage`, `SpellOverrideName`, `SpellReplacement`, `SpellScript`, `SpellScriptText`, `SpellVisualKitPicker`, `SpellVisualKitPickerEntry`, `SpellVisualScreenEffect`, `SuperDistrictSet`, `SuperDistrictSetCollection`, `SuperDistrictSetXAvailableSD`, `SuperDistrictTransfer`, `TerrainColorGradingRamp`, `TraitNodeGroupDisplayInfo`, `UIChromieTimeExpansionInfo`, `UICovenantAbility`, `UICovenantPreview`, `UIDeadlyDebuff`, `UIModifiedInstance`, `UISplashScreen`, `UiCovenantDisplayInfo`, `UiItemInteraction`, `UiQuestDetailsTheme`, `UiTextureAtlasSet`, `UiWeeklyReward`, `WarbandSceneAnimChrSpec`, `WarbandSceneAnimation`, `WarbandScenePlacementFilterReq`, `WarbandScenePlacementOption`, `WarbandScenePlcmntAnimOverride`, `WaterfallData`, `WaypointEdge`, `WaypointMapVolume`, `WaypointNode`, `WaypointSafeLocs`, `WeeklyRewardChestActivityTier`.

Largest deltas among shared tables — rows present in both but changed
(all intersecting columns):

| table | changed |
|---|---:|
| SpellMisc | 25,874 |
| SpellEffect | 23,681 |
| ItemSparse | 17,948 |
| ItemModifiedAppearance | 13,315 |
| WMOAreaTable | 9,122 |
| ItemSearchName | 8,782 |
| CreatureDisplayInfo | 7,335 |
| CreatureDisplayInfoExtra | 7,285 |
| SpellLevels | 6,249 |
| SpellVisual | 4,338 |
| Item | 3,787 |
| UiTextureAtlasMember | 3,056 |

Largest live-only id sets among shared tables:

| table | only_live |
|---|---:|
| ManifestInterfaceData | 98,633 |
| WMOMinimapTexture | 97,172 |
| Hotfixes | 93,352 |
| CreatureDisplayInfoOption | 87,928 |
| SoundKitEntry | 78,895 |
| ChrCustomizationMaterial | 51,686 |
| WMOAreaTable | 43,613 |
| CurvePoint | 42,481 |
| ChrCustomizationElement | 39,109 |
| ComponentModelFileData | 34,112 |
| ManifestInterfaceItemIcon | 20,555 |
| Curve | 20,094 |

Largest era-only id sets among shared tables:

| table | only_era |
|---|---:|
| CreatureDisplayInfoOption | 35,409 |
| SpellTargetRestrictions | 24,204 |
| CreatureDisplayInfoGeosetData | 19,123 |
| ItemEffect | 9,724 |
| SpellAuraOptions | 8,157 |
| ChrCustomizationMaterial | 7,186 |
| NamesProfanity | 6,595 |
| WMOMinimapTexture | 6,211 |
| ChrCustomizationElement | 6,134 |
| ItemSparse | 5,806 |
| SpellEffect | 5,563 |
| Spell | 4,869 |

## Per-kind verdicts (display fields only)

`only_live` = new in Forever; `only_era` = only in Era; `changed` =
present on both sides with at least one display field changed.

| kind | only_live (new in Forever) | only_era | changed | unchanged |
|---|---:|---:|---:|---:|
| item | 6,664 | 5,806 | 3,390 | 15,246 |
| spell | 6,811 | 4,869 | 6,838 | 19,542 |
| quest | 1,910 | 2 | 5 | 4,800 |
| npc | 189 | 0 | 0 | 1 |
| object | 670 | 8 | 0 | 856 |

Changed-field breakdown (rows present on both sides; exclusive rows
carry `only-live`/`only-era` on every resolved field):

| kind | changed fields (both-present rows) |
|---|---|
| item | class 610, item_level 604, name 126, quality 316, required_level 457, subclass 2,217 |
| spell | base_level 6,064, name 422, rank 437, spell_level 650 |
| quest | unique_bit_flag 5 |
| npc | - |
| object | - |

## Caveats

- **Hotfix boundary:** the live export has hotfixes applied
  (`dbcache_status=applied`, hash above); the Era export is build-only
  (`dbcache_status=missing`, no hotfix layer). Differences therefore
  can include hotfix effects on the live side. `docs/evidence/CLASSIC-ERA-EXPORT.md`
  warns that the like-for-like comparator for Era is the build-only CDN
  live baseline; this v0 run intentionally used the pinned files above
  per the card, so read deltas with that boundary in mind.
- **Locale:** both exports are `enUS`.
- **Definitions normalization:** the two sides were exported with
  different definitions snapshots (live: embedded wowf snapshot, Era:
  locally generated Era snapshot; commits in Pins). Column sets differ
  on 156 shared tables; comparison is restricted to intersecting
  column names, and display-field resolution is per-side candidate
  columns, never assumed layouts. A logical field present on one side
  only is reported `only-live`/`only-era`, not as a value change.
- **Quests/NPCs are partial by construction:** `QuestV2` in both exports
  carries no title/level/zone/objectives columns and `Creature` carries
  no level/faction/zone columns, so those logical fields are
  unresolved on both sides and excluded from verdicts (recorded in the
  JSON `field_resolution_*`). Quest verdicts rest on `UniqueBitFlag`
  alone; npc verdicts on name alone.
- **Tables without stable ids are skipped** for per-id comparison:
  `BroadcastText`, `ModelFileData`, `ModifiedCraftingItem`, `ResearchProject`, `TextureFileData`, `UIEventToast`.
- No client values appear in this report, the JSON report, or the diff
  DB (hashes + field names only); the diff DB stays private outside the repo.

## Reproduce

```sh
cd toolkit
python3 -m notthott diff-exports \
  --live /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
  --era /home/ian/notthott-data/classicera-1.15.9.71313.sqlite \
  --out /home/ian/notthott-data/diff-forever-1601-vs-era-1159.sqlite \
  --report-json /home/ian/notthott-data/diff-forever-1601-vs-era-1159.json
```

(Equivalently `python3 -m notthott.diff_exports` with the same flags.
Determinism check: re-running with a different `--out` path produced a
byte-identical diff SQLite, sha256 above.)

Tests: `toolkit/tests/test_diff_exports.py` (synthetic two-fixture
SQLite, no real data): shared/live-only/era-only tables, id matching,
changed-field detection, era-only column detection, missing-id table
skipped, same-file refusal, missing-`_meta` refusal, byte-identical
re-run, inputs unmodified (sha256 before/after), CLI wiring.

## Appendix: per-table census (shared tables)

`both`/`only_live`/`only_era`/`changed` by primary id over intersecting
columns; `-` = skipped (no ID/id on both sides).

| table | live rows | era rows | both | only_live | only_era | changed |
|---|---:|---:|---:|---:|---:|---:|
| AccountStoreCategory | 0 | 0 | 0 | 0 | 0 | 0 |
| AccountStoreItem | 0 | 0 | 0 | 0 | 0 | 0 |
| Achievement | 493 | 34 | 31 | 462 | 3 | 31 |
| Achievement_Category | 56 | 13 | 5 | 51 | 8 | 5 |
| ActionBarGroup | 0 | 0 | 0 | 0 | 0 | 0 |
| ActionBarGroupEntry | 0 | 0 | 0 | 0 | 0 | 0 |
| AdventureJournal | 0 | 0 | 0 | 0 | 0 | 0 |
| AdventureJournalItem | 0 | 0 | 0 | 0 | 0 | 0 |
| AdventureMapPOI | 0 | 0 | 0 | 0 | 0 | 0 |
| AlliedRace | 0 | 0 | 0 | 0 | 0 | 0 |
| AltMinimap | 0 | 0 | 0 | 0 | 0 | 0 |
| AltMinimapFiledata | 0 | 0 | 0 | 0 | 0 | 0 |
| AltMinimapWMO | 0 | 0 | 0 | 0 | 0 | 0 |
| AnimKit | 823 | 400 | 399 | 424 | 1 | 0 |
| AnimKitBoneSet | 18 | 18 | 18 | 0 | 0 | 0 |
| AnimKitBoneSetAlias | 10 | 0 | 0 | 10 | 0 | 0 |
| AnimKitConfig | 210 | 203 | 202 | 8 | 1 | 0 |
| AnimKitConfigBoneSet | 266 | 259 | 257 | 9 | 2 | 1 |
| AnimKitPriority | 67 | 66 | 65 | 2 | 1 | 3 |
| AnimKitReplacement | 10 | 1 | 1 | 9 | 0 | 0 |
| AnimKitSegment | 1,099 | 501 | 500 | 599 | 1 | 6 |
| AnimReplacement | 235 | 41 | 41 | 194 | 0 | 0 |
| AnimReplacementSet | 71 | 17 | 17 | 54 | 0 | 0 |
| AnimaCable | 0 | 0 | 0 | 0 | 0 | 0 |
| AnimaCylinder | 0 | 0 | 0 | 0 | 0 | 0 |
| AnimaMaterial | 0 | 0 | 0 | 0 | 0 | 0 |
| AnimationData | 1,806 | 808 | 808 | 998 | 0 | 152 |
| AreaConditionalData | 2 | 0 | 0 | 2 | 0 | 0 |
| AreaFarClipOverride | 0 | 0 | 0 | 0 | 0 | 0 |
| AreaGroupMember | 668 | 269 | 269 | 399 | 0 | 0 |
| AreaPOI | 372 | 359 | 358 | 14 | 1 | 353 |
| AreaPOIState | 20 | 0 | 0 | 20 | 0 | 0 |
| AreaPOIUiWidgetSet | 0 | 0 | 0 | 0 | 0 | 0 |
| AreaTable | 1,421 | 1,212 | 1,212 | 209 | 0 | 1,089 |
| AreaTrigger | 333 | 406 | 331 | 2 | 75 | 4 |
| AreaTriggerActionSet | 246 | 172 | 172 | 74 | 0 | 1 |
| AreaTriggerBox | 0 | 0 | 0 | 0 | 0 | 0 |
| AreaTriggerCreateProperties | 14 | 10 | 10 | 4 | 0 | 2 |
| AreaTriggerCylinder | 0 | 0 | 0 | 0 | 0 | 0 |
| AreaTriggerSphere | 8 | 5 | 4 | 4 | 1 | 0 |
| ArenaTrackedItem | 0 | 0 | 0 | 0 | 0 | 0 |
| ArmorLocation | 23 | 23 | 23 | 0 | 0 | 0 |
| Artifact | 0 | 0 | 0 | 0 | 0 | 0 |
| ArtifactAppearance | 0 | 0 | 0 | 0 | 0 | 0 |
| ArtifactAppearanceSet | 0 | 0 | 0 | 0 | 0 | 0 |
| ArtifactCategory | 0 | 0 | 0 | 0 | 0 | 0 |
| ArtifactItemToTransmog | 0 | 0 | 0 | 0 | 0 | 0 |
| ArtifactPower | 0 | 0 | 0 | 0 | 0 | 0 |
| ArtifactPowerLink | 0 | 0 | 0 | 0 | 0 | 0 |
| ArtifactPowerPicker | 0 | 0 | 0 | 0 | 0 | 0 |
| ArtifactPowerRank | 0 | 0 | 0 | 0 | 0 | 0 |
| ArtifactQuestXP | 0 | 0 | 0 | 0 | 0 | 0 |
| ArtifactTier | 0 | 0 | 0 | 0 | 0 | 0 |
| ArtifactUnlock | 0 | 0 | 0 | 0 | 0 | 0 |
| AuctionHouse | 24 | 8 | 8 | 16 | 0 | 0 |
| AuctionHouseCategory | 0 | 0 | 0 | 0 | 0 | 0 |
| AzeriteEmpoweredItem | 0 | 0 | 0 | 0 | 0 | 0 |
| AzeriteEssence | 0 | 0 | 0 | 0 | 0 | 0 |
| AzeriteEssencePower | 0 | 0 | 0 | 0 | 0 | 0 |
| AzeriteItem | 0 | 0 | 0 | 0 | 0 | 0 |
| AzeriteItemMilestonePower | 0 | 0 | 0 | 0 | 0 | 0 |
| AzeriteKnowledgeMultiplier | 0 | 0 | 0 | 0 | 0 | 0 |
| AzeriteLevelInfo | 0 | 0 | 0 | 0 | 0 | 0 |
| AzeritePower | 0 | 0 | 0 | 0 | 0 | 0 |
| AzeritePowerSetMember | 0 | 0 | 0 | 0 | 0 | 0 |
| AzeriteTierUnlock | 0 | 0 | 0 | 0 | 0 | 0 |
| AzeriteTierUnlockSet | 0 | 0 | 0 | 0 | 0 | 0 |
| BankBagSlotPrices | 12 | 12 | 12 | 0 | 0 | 2 |
| BankTab | 24 | 0 | 0 | 24 | 0 | 0 |
| BannedAddons | 243 | 7 | 0 | 243 | 7 | 0 |
| BarberShopStyle | 2,824 | 0 | 0 | 2,824 | 0 | 0 |
| BattlePetAbility | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlePetAbilityEffect | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlePetAbilityState | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlePetAbilityTurn | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlePetBreedQuality | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlePetBreedState | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlePetDisplayOverride | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlePetEffectProperties | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlePetNPCTeamMember | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlePetSpecies | 122 | 0 | 0 | 122 | 0 | 0 |
| BattlePetSpeciesState | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlePetSpeciesXAbility | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlePetState | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlePetVisual | 0 | 0 | 0 | 0 | 0 | 0 |
| BattlemasterList | 9 | 4 | 4 | 5 | 0 | 4 |
| BattlemasterListXMap | 10 | 5 | 5 | 5 | 0 | 0 |
| BattlepayCurrency | 54 | 54 | 54 | 0 | 0 | 0 |
| BeamEffect | 132 | 64 | 64 | 68 | 0 | 1 |
| BoneWindModifierModel | 279 | 0 | 0 | 279 | 0 | 0 |
| BoneWindModifiers | 54 | 0 | 0 | 54 | 0 | 0 |
| BonusRoll | 0 | 0 | 0 | 0 | 0 | 0 |
| Bounty | 0 | 0 | 0 | 0 | 0 | 0 |
| BountySet | 0 | 0 | 0 | 0 | 0 | 0 |
| BroadcastText | 205 | 0 | - | - | - | - | (skipped: no ID/id column on both sides)
| CameraEffect | 19 | 16 | 16 | 3 | 0 | 0 |
| CameraEffectEntry | 38 | 30 | 30 | 8 | 0 | 0 |
| CameraMode | 26 | 8 | 8 | 18 | 0 | 0 |
| Campaign | 0 | 0 | 0 | 0 | 0 | 0 |
| CampaignXCondition | 0 | 0 | 0 | 0 | 0 | 0 |
| CampaignXQuestLine | 0 | 0 | 0 | 0 | 0 | 0 |
| CastableRaidBuffs | 0 | 0 | 0 | 0 | 0 | 0 |
| CatalogShopGameTitleInfo | 19 | 18 | 18 | 1 | 0 | 2 |
| CelestialBody | 0 | 0 | 0 | 0 | 0 | 0 |
| Cfg_Categories | 100 | 100 | 100 | 0 | 0 | 1 |
| Cfg_Configs | 14 | 14 | 14 | 0 | 0 | 0 |
| Cfg_GameRules | 233 | 232 | 232 | 1 | 0 | 0 |
| Cfg_Regions | 249 | 247 | 247 | 2 | 0 | 0 |
| Cfg_TimeEventRegionGroup | 21 | 21 | 21 | 0 | 0 | 0 |
| ChallengeModeReward | 0 | 0 | 0 | 0 | 0 | 0 |
| ChallengeModeXReward | 0 | 0 | 0 | 0 | 0 | 0 |
| CharBaseInfo | 56 | 40 | 40 | 16 | 0 | 0 |
| CharBaseSection | 16 | 16 | 16 | 0 | 0 | 0 |
| CharComponentTextureLayouts | 89 | 2 | 2 | 87 | 0 | 2 |
| CharComponentTextureSections | 796 | 25 | 24 | 772 | 1 | 24 |
| CharHairGeosets | 389 | 148 | 148 | 241 | 0 | 7 |
| CharSectionCondition | 0 | 0 | 0 | 0 | 0 | 0 |
| CharShipment | 0 | 0 | 0 | 0 | 0 | 0 |
| CharShipmentContainer | 0 | 0 | 0 | 0 | 0 | 0 |
| CharTitles | 41 | 0 | 0 | 41 | 0 | 0 |
| CharacterFacialHairStyles | 186 | 136 | 135 | 51 | 1 | 102 |
| CharacterLoadout | 114 | 40 | 40 | 74 | 0 | 0 |
| CharacterLoadoutItem | 846 | 294 | 294 | 552 | 0 | 0 |
| CharacterServiceInfo | 9 | 2 | 1 | 8 | 1 | 1 |
| ChatChannels | 20 | 8 | 4 | 16 | 4 | 3 |
| ChatProfanity | 3,748 | 3,748 | 3,748 | 0 | 0 | 0 |
| ChrClassRaceSex | 0 | 0 | 0 | 0 | 0 | 0 |
| ChrClassTitle | 0 | 0 | 0 | 0 | 0 | 0 |
| ChrClassUIDisplay | 0 | 0 | 0 | 0 | 0 | 0 |
| ChrClassVillain | 0 | 0 | 0 | 0 | 0 | 0 |
| ChrClasses | 9 | 9 | 9 | 0 | 0 | 9 |
| ChrClassesXPowerTypes | 15 | 14 | 14 | 1 | 0 | 0 |
| ChrCustClientChoiceConversion | 0 | 0 | 0 | 0 | 0 | 0 |
| ChrCustGeoComponentLink | 5 | 0 | 0 | 5 | 0 | 0 |
| ChrCustItemGeoModify | 37 | 0 | 0 | 37 | 0 | 0 |
| ChrCustomization | 76 | 20 | 20 | 56 | 0 | 0 |
| ChrCustomizationBoneSet | 626 | 0 | 0 | 626 | 0 | 0 |
| ChrCustomizationCategory | 62 | 4 | 4 | 58 | 0 | 0 |
| ChrCustomizationChoice | 10,449 | 746 | 0 | 10,449 | 746 | 0 |
| ChrCustomizationCondModel | 0 | 0 | 0 | 0 | 0 | 0 |
| ChrCustomizationConversion | 2,815 | 746 | 0 | 2,815 | 746 | 0 |
| ChrCustomizationDisplayInfo | 47 | 0 | 0 | 47 | 0 | 0 |
| ChrCustomizationElement | 39,109 | 6,134 | 0 | 39,109 | 6,134 | 0 |
| ChrCustomizationGeoset | 4,832 | 890 | 0 | 4,832 | 890 | 0 |
| ChrCustomizationGlyphPet | 0 | 0 | 0 | 0 | 0 | 0 |
| ChrCustomizationMaterial | 51,686 | 7,186 | 0 | 51,686 | 7,186 | 0 |
| ChrCustomizationOption | 1,173 | 91 | 84 | 1,089 | 7 | 76 |
| ChrCustomizationReq | 496 | 4 | 4 | 492 | 0 | 2 |
| ChrCustomizationReqChoice | 450 | 0 | 0 | 450 | 0 | 0 |
| ChrCustomizationSkinnedModel | 1,027 | 0 | 0 | 1,027 | 0 | 0 |
| ChrCustomizationVisReq | 4 | 0 | 0 | 4 | 0 | 0 |
| ChrCustomizationVoice | 3 | 0 | 0 | 3 | 0 | 0 |
| ChrModel | 127 | 18 | 18 | 109 | 0 | 18 |
| ChrModelMaterial | 319 | 6 | 6 | 313 | 0 | 2 |
| ChrModelTextureLayer | 940 | 24 | 24 | 916 | 0 | 2 |
| ChrRaceXChrModel | 116 | 18 | 0 | 116 | 18 | 0 |
| ChrRaces | 58 | 9 | 9 | 49 | 0 | 9 |
| ChrRacesCreateScreenIcon | 22 | 0 | 0 | 22 | 0 | 0 |
| ChrRacesPing | 0 | 0 | 0 | 0 | 0 | 0 |
| ChrSpecialization | 10 | 0 | 0 | 10 | 0 | 0 |
| ChrUpgradeBucket | 0 | 0 | 0 | 0 | 0 | 0 |
| ChrUpgradeBucketSpell | 0 | 0 | 0 | 0 | 0 | 0 |
| ChrUpgradeTier | 0 | 0 | 0 | 0 | 0 | 0 |
| CinematicCamera | 10 | 10 | 10 | 0 | 0 | 0 |
| CinematicSequences | 10 | 10 | 10 | 0 | 0 | 0 |
| ClientSceneEffect | 0 | 0 | 0 | 0 | 0 | 0 |
| ClientSettings | 8 | 5 | 3 | 5 | 2 | 0 |
| CloakDampening | 140 | 0 | 0 | 140 | 0 | 0 |
| CloneEffect | 0 | 0 | 0 | 0 | 0 | 0 |
| CombatCondition | 496 | 414 | 414 | 82 | 0 | 0 |
| CommentatorIndirectSpell | 0 | 0 | 0 | 0 | 0 | 0 |
| CommentatorStartLocation | 2 | 2 | 2 | 0 | 0 | 0 |
| CommentatorTrackedCooldown | 0 | 0 | 0 | 0 | 0 | 0 |
| CommunityIcon | 118 | 0 | 0 | 118 | 0 | 0 |
| ComponentModelFileData | 50,271 | 16,236 | 16,159 | 34,112 | 77 | 6 |
| ComponentTextureFileData | 14,475 | 10,290 | 10,282 | 4,193 | 8 | 0 |
| CompositeSpellsUIRedirect | 0 | 0 | 0 | 0 | 0 | 0 |
| ConditionalChrModel | 5 | 0 | 0 | 5 | 0 | 0 |
| ConditionalContentTuning | 0 | 0 | 0 | 0 | 0 | 0 |
| ConditionalCreatureModelData | 2 | 1 | 1 | 1 | 0 | 0 |
| ConditionalItemAppearance | 0 | 0 | 0 | 0 | 0 | 0 |
| ConfigurationWarning | 8 | 8 | 8 | 0 | 0 | 0 |
| ContentPush | 0 | 0 | 0 | 0 | 0 | 0 |
| ContentTuning | 104 | 4 | 4 | 100 | 0 | 4 |
| ContentTuningXDifficulty | 0 | 0 | 0 | 0 | 0 | 0 |
| Contribution | 0 | 0 | 0 | 0 | 0 | 0 |
| ContributionStyle | 0 | 0 | 0 | 0 | 0 | 0 |
| ContributionStyleContainer | 0 | 0 | 0 | 0 | 0 | 0 |
| ConversationLine | 642 | 3 | 3 | 639 | 0 | 0 |
| CooldownSet | 32 | 0 | 0 | 32 | 0 | 0 |
| CooldownSetLinkedSpell | 1,903 | 0 | 0 | 1,903 | 0 | 0 |
| CooldownSetSpell | 606 | 0 | 0 | 606 | 0 | 0 |
| CraftingData | 0 | 0 | 0 | 0 | 0 | 0 |
| CraftingDifficulty | 0 | 0 | 0 | 0 | 0 | 0 |
| CraftingOrderXLabel | 0 | 0 | 0 | 0 | 0 | 0 |
| CraftingQualityAtlasSet | 0 | 0 | 0 | 0 | 0 | 0 |
| CraftingReagentQuality | 0 | 0 | 0 | 0 | 0 | 0 |
| Creature | 190 | 1 | 1 | 189 | 0 | 0 |
| CreatureDifficulty | 190 | 1 | 1 | 189 | 0 | 0 |
| CreatureDispXUiCamera | 0 | 0 | 0 | 0 | 0 | 0 |
| CreatureDisplayInfo | 14,238 | 11,449 | 11,447 | 2,791 | 2 | 7,335 |
| CreatureDisplayInfoCond | 0 | 0 | 0 | 0 | 0 | 0 |
| CreatureDisplayInfoCondXChoice | 0 | 0 | 0 | 0 | 0 | 0 |
| CreatureDisplayInfoEvt | 0 | 0 | 0 | 0 | 0 | 0 |
| CreatureDisplayInfoExtra | 8,995 | 7,287 | 7,287 | 1,708 | 0 | 7,285 |
| CreatureDisplayInfoGeosetData | 8 | 19,123 | 0 | 8 | 19,123 | 0 |
| CreatureDisplayInfoOption | 87,928 | 35,409 | 0 | 87,928 | 35,409 | 0 |
| CreatureDisplayInfoTrn | 1 | 0 | 0 | 1 | 0 | 0 |
| CreatureFamily | 27 | 26 | 26 | 1 | 0 | 6 |
| CreatureImmunities | 1 | 1 | 1 | 0 | 0 | 0 |
| CreatureModelData | 1,199 | 663 | 663 | 536 | 0 | 649 |
| CreatureMovementInfo | 94 | 87 | 87 | 7 | 0 | 0 |
| CreatureSoundData | 625 | 447 | 447 | 178 | 0 | 34 |
| CreatureSoundFidget | 293 | 72 | 68 | 225 | 4 | 0 |
| CreatureType | 13 | 11 | 11 | 2 | 0 | 0 |
| CreatureXContribution | 0 | 0 | 0 | 0 | 0 | 0 |
| CreatureXDisplayInfo | 287 | 2 | 2 | 285 | 0 | 0 |
| CreatureXUiWidgetSet | 0 | 0 | 0 | 0 | 0 | 0 |
| Criteria | 3,413 | 215 | 214 | 3,199 | 1 | 1 |
| CriteriaTree | 6,799 | 360 | 360 | 6,439 | 0 | 1 |
| CriteriaTreeXEffect | 0 | 0 | 0 | 0 | 0 | 0 |
| CurrencyCategory | 6 | 0 | 0 | 6 | 0 | 0 |
| CurrencyContainer | 0 | 0 | 0 | 0 | 0 | 0 |
| CurrencyTypes | 9 | 0 | 0 | 9 | 0 | 0 |
| Curve | 20,346 | 254 | 252 | 20,094 | 2 | 0 |
| CurvePoint | 43,239 | 776 | 758 | 42,481 | 18 | 25 |
| DBData_M2Light | 2,522 | 184 | 152 | 2,370 | 32 | 53 |
| DamageMeterOverride | 0 | 0 | 0 | 0 | 0 | 0 |
| DataTagGroup | 0 | 0 | 0 | 0 | 0 | 0 |
| DataTagGroupXDataTag | 0 | 0 | 0 | 0 | 0 | 0 |
| DataTagInfo | 0 | 0 | 0 | 0 | 0 | 0 |
| DataTagXHouseDecorRecord | 210 | 0 | 0 | 210 | 0 | 0 |
| DataTagXRecord | 210 | 0 | 0 | 210 | 0 | 0 |
| DeathThudLookups | 45 | 45 | 45 | 0 | 0 | 0 |
| DecalProperties | 21 | 3 | 3 | 18 | 0 | 0 |
| DeclinedWord | 0 | 0 | 0 | 0 | 0 | 0 |
| DeclinedWordCases | 0 | 0 | 0 | 0 | 0 | 0 |
| DecorCategory | 0 | 0 | 0 | 0 | 0 | 0 |
| DecorDyeSlot | 0 | 0 | 0 | 0 | 0 | 0 |
| DecorSubcategory | 0 | 0 | 0 | 0 | 0 | 0 |
| DecorXDecorSubcategory | 0 | 0 | 0 | 0 | 0 | 0 |
| DelvesSeason | 0 | 0 | 0 | 0 | 0 | 0 |
| DelvesSeasonXSpell | 0 | 0 | 0 | 0 | 0 | 0 |
| DestructibleModelData | 1 | 0 | 0 | 1 | 0 | 0 |
| Difficulty | 22 | 18 | 18 | 4 | 0 | 1 |
| DisplaySeason | 2 | 0 | 0 | 2 | 0 | 0 |
| DissolveEffect | 23 | 9 | 9 | 14 | 0 | 0 |
| DriveCapability | 1 | 0 | 0 | 1 | 0 | 0 |
| DriveCapabilityTier | 4 | 0 | 0 | 4 | 0 | 0 |
| DungeonEncounter | 403 | 307 | 307 | 96 | 0 | 307 |
| DurabilityCosts | 100 | 100 | 100 | 0 | 0 | 0 |
| DurabilityQuality | 18 | 18 | 18 | 0 | 0 | 0 |
| DyeColor | 0 | 0 | 0 | 0 | 0 | 0 |
| DyeColorCategory | 0 | 0 | 0 | 0 | 0 | 0 |
| EdgeGlowEffect | 22 | 2 | 2 | 20 | 0 | 0 |
| Emotes | 129 | 91 | 91 | 38 | 0 | 2 |
| EmotesText | 255 | 255 | 255 | 0 | 0 | 0 |
| EmotesTextData | 1,350 | 1,350 | 1,350 | 0 | 0 | 0 |
| EmotesTextSound | 671 | 418 | 418 | 253 | 0 | 0 |
| EncounterEvent | 0 | 0 | 0 | 0 | 0 | 0 |
| EntryNode | 0 | 0 | 0 | 0 | 0 | 0 |
| EntryTemplate | 0 | 0 | 0 | 0 | 0 | 0 |
| EnvironmentalDamage | 6 | 6 | 6 | 0 | 0 | 0 |
| EventSchedulerCategory | 0 | 0 | 0 | 0 | 0 | 0 |
| EventSchedulerEvent | 0 | 0 | 0 | 0 | 0 | 0 |
| Exhaustion | 5 | 5 | 5 | 0 | 0 | 0 |
| ExpectedStat | 133 | 0 | 0 | 133 | 0 | 0 |
| ExpectedStatMod | 9 | 0 | 0 | 9 | 0 | 0 |
| ExteriorComponent | 0 | 0 | 0 | 0 | 0 | 0 |
| ExteriorComponentExitPoint | 0 | 0 | 0 | 0 | 0 | 0 |
| ExteriorComponentGroup | 0 | 0 | 0 | 0 | 0 | 0 |
| ExteriorComponentGroupXHook | 0 | 0 | 0 | 0 | 0 | 0 |
| ExteriorComponentHook | 0 | 0 | 0 | 0 | 0 | 0 |
| ExteriorComponentType | 0 | 0 | 0 | 0 | 0 | 0 |
| ExteriorComponentXGroup | 0 | 0 | 0 | 0 | 0 | 0 |
| Faction | 253 | 209 | 209 | 44 | 0 | 56 |
| FactionGroup | 4 | 4 | 4 | 0 | 0 | 2 |
| FactionTemplate | 454 | 367 | 366 | 88 | 1 | 5 |
| FlightCapability | 0 | 0 | 0 | 0 | 0 | 0 |
| FootprintTextures | 16 | 6 | 6 | 10 | 0 | 0 |
| FootstepTerrainLookup | 308 | 161 | 161 | 147 | 0 | 20 |
| FriendshipRepReaction | 0 | 0 | 0 | 0 | 0 | 0 |
| FriendshipReputation | 1 | 0 | 0 | 1 | 0 | 0 |
| FullScreenEffect | 4 | 3 | 3 | 1 | 0 | 0 |
| GMSurveyAnswers | 113 | 0 | 0 | 113 | 0 | 0 |
| GMSurveyCurrentSurvey | 12 | 8 | 8 | 4 | 0 | 8 |
| GMSurveyQuestions | 25 | 6 | 6 | 19 | 0 | 0 |
| GMSurveySurveys | 5 | 1 | 1 | 4 | 0 | 0 |
| GameClockDebug | 0 | 0 | 0 | 0 | 0 | 0 |
| GameMode | 6 | 5 | 1 | 5 | 4 | 1 |
| GameObjectAnimGroupMember | 0 | 0 | 0 | 0 | 0 | 0 |
| GameObjectArtKit | 16 | 12 | 12 | 4 | 0 | 3 |
| GameObjectDiffAnimMap | 0 | 0 | 0 | 0 | 0 | 0 |
| GameObjectDisplayCondition | 0 | 0 | 0 | 0 | 0 | 0 |
| GameObjectDisplayInfo | 3,282 | 2,256 | 2,255 | 1,027 | 1 | 284 |
| GameObjectDisplayInfoXSoundKit | 343 | 312 | 311 | 32 | 1 | 2 |
| GameObjects | 1,526 | 864 | 856 | 670 | 8 | 1 |
| GameTips | 72 | 74 | 72 | 0 | 2 | 43 |
| GarrAbility | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrAbilityCategory | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrAbilityEffect | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrBuilding | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrBuildingDoodadSet | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrBuildingPlotInst | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrClassSpec | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrClassSpecPlayerCond | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrEncounter | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrEncounterSetXEncounter | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrEncounterXMechanic | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrFollItemSetMember | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrFollSupportSpell | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrFollower | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrFollowerLevelXP | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrFollowerQuality | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrFollowerSetXFollower | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrFollowerType | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrFollowerUICreature | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrFollowerXAbility | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrItemLevelUpgradeData | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrMechanic | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrMechanicSetXMechanic | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrMechanicType | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrMission | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrMissionTexture | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrMissionType | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrMissionXEncounter | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrMissionXFollower | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrMssnBonusAbility | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrPlot | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrPlotBuilding | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrPlotInstance | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrPlotUICategory | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrSiteLevel | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrSiteLevelPlotInst | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrSpecialization | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrString | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrTalentTree | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrType | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrUiAnimClassInfo | 0 | 0 | 0 | 0 | 0 | 0 |
| GarrUiAnimRaceInfo | 0 | 0 | 0 | 0 | 0 | 0 |
| GemProperties | 0 | 0 | 0 | 0 | 0 | 0 |
| GlobalColor | 337 | 206 | 199 | 138 | 7 | 10 |
| GlobalCurve | 46 | 3 | 0 | 46 | 3 | 0 |
| GlobalPlayerCondition | 9 | 3 | 3 | 6 | 0 | 0 |
| GlobalPlayerConditionSet | 9 | 3 | 3 | 6 | 0 | 0 |
| GlobalStrings | 27,404 | 19,628 | 18,913 | 8,491 | 715 | 1,934 |
| GlyphBindableSpell | 0 | 0 | 0 | 0 | 0 | 0 |
| GlyphExclusiveCategory | 0 | 0 | 0 | 0 | 0 | 0 |
| GlyphProperties | 0 | 0 | 0 | 0 | 0 | 0 |
| GlyphRequiredSpec | 0 | 0 | 0 | 0 | 0 | 0 |
| GossipNPCOption | 1,583 | 1,028 | 1,025 | 558 | 3 | 1 |
| GossipNPCOptionDisplayInfo | 50 | 47 | 47 | 3 | 0 | 1 |
| GossipUIDisplayInfoCondition | 0 | 0 | 0 | 0 | 0 | 0 |
| GossipXUIDisplayInfo | 0 | 0 | 0 | 0 | 0 | 0 |
| GradientEffect | 38 | 2 | 2 | 36 | 0 | 0 |
| GroundEffectDoodad | 436 | 412 | 412 | 24 | 0 | 5 |
| GroundEffectTexture | 2,181 | 1,944 | 1,944 | 237 | 0 | 1,937 |
| GroupFinderActivity | 116 | 98 | 98 | 18 | 0 | 4 |
| GroupFinderActivityGrp | 7 | 6 | 6 | 1 | 0 | 0 |
| GroupFinderActivityXPvpBracket | 0 | 0 | 0 | 0 | 0 | 0 |
| GroupFinderCategory | 5 | 5 | 5 | 0 | 0 | 0 |
| GuildColorBackground | 51 | 0 | 0 | 51 | 0 | 0 |
| GuildColorBorder | 17 | 0 | 0 | 17 | 0 | 0 |
| GuildColorEmblem | 17 | 0 | 0 | 17 | 0 | 0 |
| GuildEmblem | 196 | 196 | 196 | 0 | 0 | 0 |
| GuildPerkSpells | 0 | 0 | 0 | 0 | 0 | 0 |
| GuildShirtBackground | 459 | 0 | 0 | 459 | 0 | 0 |
| GuildShirtBorder | 459 | 0 | 0 | 459 | 0 | 0 |
| GuildTabardBackground | 306 | 306 | 306 | 0 | 0 | 0 |
| GuildTabardBorder | 916 | 916 | 916 | 0 | 0 | 0 |
| GuildTabardEmblem | 6,664 | 6,664 | 6,664 | 0 | 0 | 0 |
| Heirloom | 0 | 0 | 0 | 0 | 0 | 0 |
| HelmetAnimScaling | 140 | 0 | 0 | 140 | 0 | 0 |
| HelmetGeosetData | 16,909 | 313 | 0 | 16,909 | 313 | 0 |
| HighlightColor | 74 | 31 | 31 | 43 | 0 | 4 |
| HolidayDescriptions | 17 | 0 | 0 | 17 | 0 | 0 |
| HolidayNames | 16 | 0 | 0 | 16 | 0 | 0 |
| HolidayXTimeEvent | 0 | 0 | 0 | 0 | 0 | 0 |
| Holidays | 23 | 10 | 0 | 23 | 10 | 0 |
| Hotfixes | 94,580 | 1,362 | 1,228 | 93,352 | 134 | 1,228 |
| House | 0 | 1 | 0 | 0 | 1 | 0 |
| HouseDecor | 0 | 0 | 0 | 0 | 0 | 0 |
| HouseDecorMaterial | 0 | 0 | 0 | 0 | 0 | 0 |
| HouseDecorThemeSet | 0 | 0 | 0 | 0 | 0 | 0 |
| HouseExteriorWmoData | 0 | 0 | 0 | 0 | 0 | 0 |
| HouseLevelData | 0 | 0 | 0 | 0 | 0 | 0 |
| HouseLevelRewardInfo | 0 | 0 | 0 | 0 | 0 | 0 |
| HouseRoom | 0 | 0 | 0 | 0 | 0 | 0 |
| HouseTheme | 0 | 0 | 0 | 0 | 0 | 0 |
| ImportPriceArmor | 27 | 27 | 27 | 0 | 0 | 0 |
| ImportPriceQuality | 9 | 9 | 9 | 0 | 0 | 0 |
| ImportPriceShield | 2 | 2 | 2 | 0 | 0 | 0 |
| ImportPriceWeapon | 5 | 5 | 5 | 0 | 0 | 0 |
| InitiativeCycle | 1 | 0 | 0 | 1 | 0 | 0 |
| InitiativeCyclePriority | 0 | 0 | 0 | 0 | 0 | 0 |
| InitiativeMilestone | 0 | 0 | 0 | 0 | 0 | 0 |
| InitiativeReward | 0 | 0 | 0 | 0 | 0 | 0 |
| InitiativeRewardXMilestone | 0 | 0 | 0 | 0 | 0 | 0 |
| InitiativeTask | 0 | 0 | 0 | 0 | 0 | 0 |
| InitiativeXTask | 0 | 0 | 0 | 0 | 0 | 0 |
| InvasionClientData | 0 | 0 | 0 | 0 | 0 | 0 |
| Item | 32,080 | 24,973 | 24,960 | 7,120 | 13 | 3,787 |
| ItemAppearance | 9,128 | 7,128 | 7,127 | 2,001 | 1 | 411 |
| ItemAppearanceXUiCamera | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemArmorQuality | 100 | 100 | 100 | 0 | 0 | 0 |
| ItemArmorShield | 100 | 100 | 100 | 0 | 0 | 0 |
| ItemArmorTotal | 100 | 100 | 100 | 0 | 0 | 0 |
| ItemBagFamily | 24 | 8 | 8 | 16 | 0 | 0 |
| ItemBonus | 1,126 | 0 | 0 | 1,126 | 0 | 0 |
| ItemBonusListLevelDelta | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemBonusTreeNode | 1,936 | 0 | 0 | 1,936 | 0 | 0 |
| ItemChildEquipment | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemClass | 17 | 17 | 17 | 0 | 0 | 0 |
| ItemContextPickerEntry | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemCreationContext | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemCreationContextGroup | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemCurrencyCost | 23 | 0 | 0 | 23 | 0 | 0 |
| ItemDamageAmmo | 1,000 | 1,000 | 1,000 | 0 | 0 | 0 |
| ItemDamageOneHand | 100 | 100 | 100 | 0 | 0 | 0 |
| ItemDamageOneHandCaster | 100 | 100 | 100 | 0 | 0 | 0 |
| ItemDamageRanged | 100 | 100 | 100 | 0 | 0 | 0 |
| ItemDamageThrown | 100 | 100 | 100 | 0 | 0 | 0 |
| ItemDamageTwoHand | 100 | 100 | 100 | 0 | 0 | 0 |
| ItemDamageTwoHandCaster | 100 | 100 | 100 | 0 | 0 | 0 |
| ItemDamageWand | 100 | 100 | 100 | 0 | 0 | 0 |
| ItemDisenchantLoot | 54 | 50 | 50 | 4 | 0 | 2 |
| ItemDisplayInfo | 42,698 | 33,332 | 33,332 | 9,366 | 0 | 0 |
| ItemDisplayInfoMaterialRes | 55,811 | 40,462 | 40,462 | 15,349 | 0 | 6 |
| ItemDisplayInfoModelMatRes | 11,239 | 8,340 | 8,340 | 2,899 | 0 | 0 |
| ItemEffect | 12,727 | 16,965 | 7,241 | 5,486 | 9,724 | 2,347 |
| ItemExtendedCost | 1,102 | 936 | 936 | 166 | 0 | 21 |
| ItemGroupSounds | 24 | 24 | 24 | 0 | 0 | 0 |
| ItemLevelSelector | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemLevelSelectorQuality | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemLevelSelectorQualitySet | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemLevelWatermark | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemLimitCategory | 53 | 39 | 39 | 14 | 0 | 0 |
| ItemLimitCategoryCondition | 1 | 0 | 0 | 1 | 0 | 0 |
| ItemModifiedAppearance | 16,917 | 13,346 | 13,337 | 3,580 | 9 | 13,315 |
| ItemModifiedAppearanceExtra | 41 | 21 | 21 | 20 | 0 | 0 |
| ItemNameDescription | 93 | 22 | 22 | 71 | 0 | 0 |
| ItemOffsetCurve | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemPetFood | 8 | 8 | 8 | 0 | 0 | 0 |
| ItemPriceBase | 1,300 | 1,300 | 1,300 | 0 | 0 | 0 |
| ItemRangedDisplayInfo | 32 | 23 | 23 | 9 | 0 | 0 |
| ItemReforge | 112 | 112 | 112 | 0 | 0 | 0 |
| ItemScalingConfig | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemSearchName | 12,013 | 13,085 | 8,782 | 3,231 | 4,303 | 8,782 |
| ItemSet | 545 | 481 | 481 | 64 | 0 | 38 |
| ItemSetSpell | 1,516 | 1,275 | 1,171 | 345 | 104 | 37 |
| ItemSparse | 25,300 | 24,442 | 18,636 | 6,664 | 5,806 | 17,948 |
| ItemSpec | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemSpecOverride | 9 | 0 | 0 | 9 | 0 | 0 |
| ItemSquishEra | 0 | 0 | 0 | 0 | 0 | 0 |
| ItemSubClass | 100 | 72 | 72 | 28 | 0 | 10 |
| ItemSubClassMask | 3 | 3 | 3 | 0 | 0 | 0 |
| ItemVisuals | 131 | 118 | 118 | 13 | 0 | 0 |
| ItemVisualsXEffect | 503 | 457 | 457 | 46 | 0 | 15 |
| ItemXBonusTree | 2,049 | 0 | 0 | 2,049 | 0 | 0 |
| ItemXTraitSystem | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalEncounter | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalEncounterCreature | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalEncounterItem | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalEncounterSection | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalEncounterXDifficulty | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalEncounterXMapLoc | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalInstance | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalInstanceEntrance | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalInstanceQueueLoc | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalItemXDifficulty | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalSectionXDifficulty | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalTier | 0 | 0 | 0 | 0 | 0 | 0 |
| JournalTierXInstance | 0 | 0 | 0 | 0 | 0 | 0 |
| Keychain | 0 | 0 | 0 | 0 | 0 | 0 |
| KeystoneAffix | 0 | 0 | 0 | 0 | 0 | 0 |
| LFGDungeonGroup | 0 | 0 | 0 | 0 | 0 | 0 |
| LFGDungeons | 76 | 67 | 67 | 9 | 0 | 26 |
| LFGRoleRequirement | 0 | 0 | 0 | 0 | 0 | 0 |
| LanguageWords | 1,592 | 1,481 | 1,481 | 111 | 0 | 0 |
| Languages | 16 | 13 | 13 | 3 | 0 | 0 |
| LfgDungeonsGroupingMap | 0 | 0 | 0 | 0 | 0 | 0 |
| Light | 633 | 512 | 498 | 135 | 14 | 211 |
| LightData | 6,057 | 1,795 | 1,795 | 4,262 | 0 | 15 |
| LightParams | 887 | 452 | 452 | 435 | 0 | 0 |
| LightParamsLightShaft | 8 | 5 | 5 | 3 | 0 | 0 |
| LightShaft | 8 | 5 | 5 | 3 | 0 | 0 |
| LightSkybox | 28 | 9 | 9 | 19 | 0 | 7 |
| LightWorldShadow | 7 | 5 | 5 | 2 | 0 | 0 |
| Lightning | 3 | 0 | 0 | 3 | 0 | 0 |
| Link | 0 | 0 | 0 | 0 | 0 | 0 |
| LiquidMaterial | 5 | 2 | 2 | 3 | 0 | 0 |
| LiquidObject | 1,270 | 904 | 830 | 440 | 74 | 327 |
| LiquidType | 57 | 19 | 19 | 38 | 0 | 6 |
| LiquidTypeXTexture | 1,139 | 0 | 0 | 1,139 | 0 | 0 |
| LoadingScreenTaxiSplines | 18 | 12 | 12 | 6 | 0 | 0 |
| LoadingScreens | 62 | 47 | 47 | 15 | 0 | 2 |
| Locale | 12 | 12 | 12 | 0 | 0 | 0 |
| Location | 106 | 48 | 48 | 58 | 0 | 0 |
| Lock | 315 | 257 | 257 | 58 | 0 | 5 |
| LockType | 23 | 21 | 21 | 2 | 0 | 0 |
| LookAtController | 8 | 0 | 0 | 8 | 0 | 0 |
| MCRCurrency | 0 | 0 | 0 | 0 | 0 | 0 |
| MailTemplate | 114 | 108 | 106 | 8 | 2 | 0 |
| ManagedWorldState | 0 | 0 | 0 | 0 | 0 | 0 |
| ManagedWorldStateBuff | 0 | 0 | 0 | 0 | 0 | 0 |
| ManagedWorldStateInput | 0 | 0 | 0 | 0 | 0 | 0 |
| ManifestInterfaceActionIcon | 2,688 | 1,106 | 1,103 | 1,585 | 3 | 0 |
| ManifestInterfaceData | 134,284 | 35,759 | 35,651 | 98,633 | 108 | 3,034 |
| ManifestInterfaceItemIcon | 25,077 | 4,532 | 4,522 | 20,555 | 10 | 0 |
| Map | 81 | 59 | 58 | 23 | 1 | 19 |
| MapCelestialBody | 0 | 0 | 0 | 0 | 0 | 0 |
| MapChallengeMode | 0 | 0 | 0 | 0 | 0 | 0 |
| MapChallengeModeAffixCriteria | 0 | 0 | 0 | 0 | 0 | 0 |
| MapDifficulty | 146 | 109 | 107 | 39 | 2 | 21 |
| MapDifficultyRedirect | 48 | 48 | 48 | 0 | 0 | 0 |
| MapDifficultyXCondition | 243 | 85 | 84 | 159 | 1 | 3 |
| MapLoadingScreen | 0 | 0 | 0 | 0 | 0 | 0 |
| MarketingPromotionsXLocale | 0 | 0 | 0 | 0 | 0 | 0 |
| Material | 8 | 8 | 8 | 0 | 0 | 3 |
| MinorTalent | 0 | 0 | 0 | 0 | 0 | 0 |
| MissileTargeting | 154 | 153 | 153 | 1 | 0 | 0 |
| ModelAnimCloakDampening | 235 | 0 | 0 | 235 | 0 | 0 |
| ModelFileData | 121,134 | 10,383 | - | - | - | - | (skipped: no ID/id column on both sides)
| ModelRibbonQuality | 23 | 0 | 0 | 23 | 0 | 0 |
| ModelSound | 0 | 0 | 0 | 0 | 0 | 0 |
| ModelSoundAnimEntry | 0 | 0 | 0 | 0 | 0 | 0 |
| ModelSoundEntry | 0 | 0 | 0 | 0 | 0 | 0 |
| ModelSoundOverride | 0 | 0 | 0 | 0 | 0 | 0 |
| ModelSoundSettings | 0 | 0 | 0 | 0 | 0 | 0 |
| ModelSoundTagEntry | 0 | 0 | 0 | 0 | 0 | 0 |
| ModifiedCraftingItem | 0 | 0 | - | - | - | - | (skipped: no ID/id column on both sides)
| ModifiedCraftingReagentItem | 0 | 0 | 0 | 0 | 0 | 0 |
| ModifiedCraftingSpellSlot | 0 | 0 | 0 | 0 | 0 | 0 |
| ModifierTree | 2,900 | 1,189 | 1,173 | 1,727 | 16 | 93 |
| Mount | 144 | 0 | 0 | 144 | 0 | 0 |
| MountCapability | 27 | 0 | 0 | 27 | 0 | 0 |
| MountType | 30 | 0 | 0 | 30 | 0 | 0 |
| MountTypeXCapability | 31 | 0 | 0 | 31 | 0 | 0 |
| MountXDisplay | 219 | 0 | 0 | 219 | 0 | 0 |
| Movie | 3 | 2 | 2 | 1 | 0 | 0 |
| MovieFileData | 6 | 3 | 3 | 3 | 0 | 0 |
| MovieVariation | 6 | 3 | 3 | 3 | 0 | 0 |
| MultiStateProperties | 0 | 0 | 0 | 0 | 0 | 0 |
| MultiTransitionProperties | 0 | 0 | 0 | 0 | 0 | 0 |
| MusicOverride | 23 | 0 | 0 | 23 | 0 | 0 |
| MythicPlusSeason | 1 | 0 | 0 | 1 | 0 | 0 |
| MythicPlusSeasonKeyFloor | 0 | 0 | 0 | 0 | 0 | 0 |
| MythicPlusSeasonRewardLevels | 0 | 0 | 0 | 0 | 0 | 0 |
| MythicPlusSeasonTrackedAffix | 0 | 0 | 0 | 0 | 0 | 0 |
| MythicPlusSeasonTrackedMap | 0 | 0 | 0 | 0 | 0 | 0 |
| NPCCraftingOrderCustomer | 0 | 0 | 0 | 0 | 0 | 0 |
| NPCCraftingOrderCustomerXLabel | 0 | 0 | 0 | 0 | 0 | 0 |
| NPCCraftingOrderSet | 0 | 0 | 0 | 0 | 0 | 0 |
| NPCCraftingOrderSetXCraftOrder | 0 | 0 | 0 | 0 | 0 | 0 |
| NPCCraftingOrderSetXCustomer | 0 | 0 | 0 | 0 | 0 | 0 |
| NPCCraftingOrderSetXTreasure | 0 | 0 | 0 | 0 | 0 | 0 |
| NPCModelItemSlotDisplayInfo | 53,126 | 43,099 | 42,881 | 10,245 | 218 | 13 |
| NPCSounds | 202 | 157 | 157 | 45 | 0 | 0 |
| NameGen | 2,737 | 1,404 | 1,400 | 1,337 | 4 | 25 |
| NamesProfanity | 267 | 6,595 | 0 | 267 | 6,595 | 0 |
| NamesReserved | 703 | 2,560 | 0 | 703 | 2,560 | 0 |
| NamesReservedLocale | 2 | 2 | 2 | 0 | 0 | 0 |
| NeighborhoodInitiative | 0 | 0 | 0 | 0 | 0 | 0 |
| NeighborhoodMap | 0 | 0 | 0 | 0 | 0 | 0 |
| NeighborhoodNameGen | 0 | 0 | 0 | 0 | 0 | 0 |
| NeighborhoodPlot | 0 | 0 | 0 | 0 | 0 | 0 |
| Node | 0 | 0 | 0 | 0 | 0 | 0 |
| NodeGraphParam | 0 | 0 | 0 | 0 | 0 | 0 |
| NodeGraphParamValue | 0 | 0 | 0 | 0 | 0 | 0 |
| NodeTemplate | 0 | 0 | 0 | 0 | 0 | 0 |
| NodeTemplateXPinTemplate | 0 | 0 | 0 | 0 | 0 | 0 |
| NumTalentsAtLevel | 80 | 80 | 80 | 0 | 0 | 0 |
| ObjectEffect | 72 | 11 | 11 | 61 | 0 | 0 |
| ObjectEffectModifier | 0 | 0 | 0 | 0 | 0 | 0 |
| ObjectEffectPackageElem | 61 | 10 | 10 | 51 | 0 | 0 |
| Occluder | 0 | 0 | 0 | 0 | 0 | 0 |
| OccluderCurtain | 0 | 0 | 0 | 0 | 0 | 0 |
| OccluderLocation | 0 | 0 | 0 | 0 | 0 | 0 |
| OccluderNode | 0 | 0 | 0 | 0 | 0 | 0 |
| OutlineEffect | 0 | 0 | 0 | 0 | 0 | 0 |
| OverrideSpellData | 1 | 1 | 1 | 0 | 0 | 0 |
| PVPBracketTypes | 0 | 0 | 0 | 0 | 0 | 0 |
| PVPDifficulty | 24 | 14 | 14 | 10 | 0 | 0 |
| PageTextMaterial | 6 | 6 | 6 | 0 | 0 | 0 |
| PaperDollItemFrame | 48 | 36 | 36 | 12 | 0 | 4 |
| ParagonReputation | 0 | 0 | 0 | 0 | 0 | 0 |
| ParticleColor | 1,947 | 2 | 2 | 1,945 | 0 | 0 |
| Particulate | 6 | 0 | 0 | 6 | 0 | 0 |
| ParticulateSound | 6 | 0 | 0 | 6 | 0 | 0 |
| Path | 13 | 10 | 10 | 3 | 0 | 0 |
| PathNode | 99 | 48 | 48 | 51 | 0 | 0 |
| PathNodeProperty | 0 | 0 | 0 | 0 | 0 | 0 |
| PathProperty | 8 | 6 | 6 | 2 | 0 | 0 |
| PetLoyalty | 8 | 8 | 8 | 0 | 0 | 6 |
| PetPersonality | 2 | 2 | 2 | 0 | 0 | 1 |
| Phase | 105 | 54 | 50 | 55 | 4 | 0 |
| PhaseShiftZoneSounds | 0 | 0 | 0 | 0 | 0 | 0 |
| PhaseXPhaseGroup | 7 | 3 | 3 | 4 | 0 | 0 |
| Pin | 0 | 0 | 0 | 0 | 0 | 0 |
| PinTemplate | 0 | 0 | 0 | 0 | 0 | 0 |
| PingType | 9 | 0 | 0 | 9 | 0 | 0 |
| PlayerCompanionInfo | 0 | 0 | 0 | 0 | 0 | 0 |
| PlayerCondition | 2,038 | 481 | 480 | 1,558 | 1 | 480 |
| PlayerDataElementAccount | 3 | 0 | 0 | 3 | 0 | 0 |
| PlayerDataElementCharacter | 8 | 0 | 0 | 8 | 0 | 0 |
| PlayerDataFlagAccount | 14 | 0 | 0 | 14 | 0 | 0 |
| PlayerDataFlagCharacter | 16 | 0 | 0 | 16 | 0 | 0 |
| PlayerInteractionInfo | 65 | 0 | 0 | 65 | 0 | 0 |
| PointLightConditionMap | 4 | 0 | 0 | 4 | 0 | 0 |
| Positioner | 189 | 135 | 135 | 54 | 0 | 0 |
| PositionerState | 191 | 136 | 136 | 55 | 0 | 0 |
| PositionerStateEntry | 285 | 184 | 184 | 101 | 0 | 0 |
| PowerDisplay | 5 | 5 | 5 | 0 | 0 | 0 |
| PowerType | 6 | 6 | 6 | 0 | 0 | 3 |
| PrestigeLevelInfo | 0 | 0 | 0 | 0 | 0 | 0 |
| Profession | 12 | 0 | 0 | 12 | 0 | 0 |
| ProfessionEffect | 1 | 0 | 0 | 1 | 0 | 0 |
| PvpRating | 0 | 0 | 0 | 0 | 0 | 0 |
| PvpScalingEffect | 0 | 0 | 0 | 0 | 0 | 0 |
| PvpScalingEffectType | 0 | 0 | 0 | 0 | 0 | 0 |
| PvpSeason | 1 | 0 | 0 | 1 | 0 | 0 |
| PvpTalent | 0 | 0 | 0 | 0 | 0 | 0 |
| PvpTalentCategory | 0 | 0 | 0 | 0 | 0 | 0 |
| PvpTalentSlotUnlock | 0 | 0 | 0 | 0 | 0 | 0 |
| PvpTier | 0 | 0 | 0 | 0 | 0 | 0 |
| QuestDrivenScenario | 0 | 0 | 0 | 0 | 0 | 0 |
| QuestFactionReward | 2 | 2 | 2 | 0 | 0 | 0 |
| QuestFeedbackEffect | 256 | 14 | 14 | 242 | 0 | 1 |
| QuestInfo | 7 | 7 | 7 | 0 | 0 | 2 |
| QuestLabel | 2 | 0 | 0 | 2 | 0 | 0 |
| QuestLine | 3 | 0 | 0 | 3 | 0 | 0 |
| QuestLineXQuest | 22 | 0 | 0 | 22 | 0 | 0 |
| QuestMoneyReward | 100 | 100 | 100 | 0 | 0 | 0 |
| QuestObjective | 0 | 0 | 0 | 0 | 0 | 0 |
| QuestPOIBlob | 57 | 0 | 0 | 57 | 0 | 0 |
| QuestPOIPoint | 121 | 0 | 0 | 121 | 0 | 0 |
| QuestPackageItem | 0 | 0 | 0 | 0 | 0 | 0 |
| QuestSort | 39 | 36 | 36 | 3 | 0 | 0 |
| QuestV2 | 6,715 | 4,807 | 4,805 | 1,910 | 2 | 5 |
| QuestV2CliTask | 0 | 0 | 0 | 0 | 0 | 0 |
| QuestXGroupActivity | 0 | 0 | 0 | 0 | 0 | 0 |
| QuestXP | 100 | 100 | 100 | 0 | 0 | 0 |
| QuestXUiWidgetSet | 0 | 0 | 0 | 0 | 0 | 0 |
| RafActivity | 0 | 0 | 0 | 0 | 0 | 0 |
| RandPropPoints | 300 | 300 | 300 | 0 | 0 | 300 |
| RelicSlotTierRequirement | 0 | 0 | 0 | 0 | 0 | 0 |
| RelicTalent | 0 | 0 | 0 | 0 | 0 | 0 |
| RenownRewards | 22 | 0 | 0 | 22 | 0 | 0 |
| RenownRewardsPlunderstorm | 0 | 0 | 0 | 0 | 0 | 0 |
| ResearchBranch | 0 | 0 | 0 | 0 | 0 | 0 |
| ResearchField | 0 | 0 | 0 | 0 | 0 | 0 |
| ResearchProject | 0 | 0 | - | - | - | - | (skipped: no ID/id column on both sides)
| ResearchSite | 0 | 0 | 0 | 0 | 0 | 0 |
| Resistances | 7 | 7 | 7 | 0 | 0 | 0 |
| RetroactiveDecorReward | 0 | 0 | 0 | 0 | 0 | 0 |
| RetroactiveDecorRewardCriteria | 0 | 0 | 0 | 0 | 0 | 0 |
| RewardPack | 0 | 0 | 0 | 0 | 0 | 0 |
| RewardPackXCurrencyType | 0 | 0 | 0 | 0 | 0 | 0 |
| RewardPackXItem | 0 | 0 | 0 | 0 | 0 | 0 |
| RibbonQuality | 20 | 2 | 2 | 18 | 0 | 0 |
| RolodexType | 21 | 0 | 0 | 21 | 0 | 0 |
| RoomComponent | 0 | 0 | 0 | 0 | 0 | 0 |
| RoomComponentOption | 0 | 0 | 0 | 0 | 0 | 0 |
| RoomComponentOptionTexture | 0 | 0 | 0 | 0 | 0 | 0 |
| RoomComponentTexture | 0 | 0 | 0 | 0 | 0 | 0 |
| RoomGridLine | 0 | 0 | 0 | 0 | 0 | 0 |
| RoomWmoData | 0 | 0 | 0 | 0 | 0 | 0 |
| SDReplacementModel | 0 | 0 | 0 | 0 | 0 | 0 |
| SSAOSettings | 8 | 0 | 0 | 8 | 0 | 0 |
| Scenario | 0 | 0 | 0 | 0 | 0 | 0 |
| ScenarioEventEntry | 0 | 0 | 0 | 0 | 0 | 0 |
| ScenarioStep | 0 | 0 | 0 | 0 | 0 | 0 |
| SceneScript | 147 | 1 | 1 | 146 | 0 | 0 |
| SceneScriptGlobalText | 29 | 0 | 0 | 29 | 0 | 0 |
| SceneScriptPackage | 9 | 1 | 1 | 8 | 0 | 1 |
| SceneScriptPackageMember | 69 | 1 | 1 | 68 | 0 | 0 |
| SceneScriptText | 147 | 1 | 1 | 146 | 0 | 0 |
| ScheduledInterval | 39 | 86 | 1 | 38 | 85 | 1 |
| ScreenEffect | 80 | 48 | 48 | 32 | 0 | 1 |
| ScreenEffectType | 7 | 0 | 0 | 7 | 0 | 0 |
| ScreenLocation | 12 | 0 | 0 | 12 | 0 | 0 |
| SeamlessSite | 0 | 0 | 0 | 0 | 0 | 0 |
| ServerMessages | 15 | 16 | 14 | 1 | 2 | 0 |
| ShadowyEffect | 7 | 0 | 0 | 7 | 0 | 0 |
| SharedString | 37 | 0 | 0 | 37 | 0 | 0 |
| SiegeableProperties | 0 | 0 | 0 | 0 | 0 | 0 |
| SkillLine | 154 | 129 | 129 | 25 | 0 | 43 |
| SkillLineAbility | 7,854 | 6,143 | 6,043 | 1,811 | 100 | 1,749 |
| SkillLineCategory | 9 | 9 | 9 | 0 | 0 | 0 |
| SkillLineXTraitTree | 9 | 0 | 0 | 9 | 0 | 0 |
| SkillRaceClassInfo | 186 | 154 | 154 | 32 | 0 | 117 |
| SkySceneXPlayerCondition | 0 | 0 | 0 | 0 | 0 | 0 |
| SoundAmbience | 308 | 93 | 93 | 215 | 0 | 5 |
| SoundAmbienceFlavor | 1,970 | 2 | 2 | 1,968 | 0 | 0 |
| SoundBus | 85 | 161 | 83 | 2 | 78 | 70 |
| SoundBusOverride | 0 | 0 | 0 | 0 | 0 | 0 |
| SoundEmitterPillPoints | 1,722 | 0 | 0 | 1,722 | 0 | 0 |
| SoundEmitters | 1,790 | 13 | 13 | 1,777 | 0 | 0 |
| SoundEnvelope | 267 | 10 | 10 | 257 | 0 | 0 |
| SoundFilter | 0 | 0 | 0 | 0 | 0 | 0 |
| SoundFilterElem | 0 | 0 | 0 | 0 | 0 | 0 |
| SoundKit | 23,526 | 6,301 | 6,285 | 17,241 | 16 | 1,013 |
| SoundKitAdvanced | 16,576 | 1,500 | 1,492 | 15,084 | 8 | 14 |
| SoundKitChild | 2,970 | 301 | 301 | 2,669 | 0 | 0 |
| SoundKitEntry | 91,870 | 13,375 | 12,975 | 78,895 | 400 | 1 |
| SoundKitFallback | 0 | 0 | 0 | 0 | 0 | 0 |
| SoundMixGroup | 210 | 7 | 7 | 203 | 0 | 0 |
| SoundOverride | 17 | 3 | 3 | 14 | 0 | 0 |
| SoundProviderPreferences | 41 | 38 | 38 | 3 | 0 | 9 |
| SoundWaterfallEmitter | 0 | 0 | 0 | 0 | 0 | 0 |
| SourceInfo | 0 | 0 | 0 | 0 | 0 | 0 |
| SpamMessages | 137 | 133 | 132 | 5 | 1 | 0 |
| SpecSetMember | 0 | 0 | 0 | 0 | 0 | 0 |
| SpecializationSpells | 0 | 0 | 0 | 0 | 0 | 0 |
| SpecializationSpellsDisplay | 0 | 0 | 0 | 0 | 0 | 0 |
| Spell | 33,188 | 31,249 | 26,380 | 6,808 | 4,869 | 2,002 |
| SpellActionBarPref | 630 | 0 | 0 | 630 | 0 | 0 |
| SpellActivationOverlay | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellAuraOptions | 12,761 | 20,203 | 12,046 | 715 | 8,157 | 113 |
| SpellAuraRestrictions | 348 | 250 | 245 | 103 | 5 | 0 |
| SpellAuraVisXChrSpec | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellAuraVisibility | 189 | 166 | 166 | 23 | 0 | 0 |
| SpellCastTimes | 73 | 64 | 64 | 9 | 0 | 0 |
| SpellCastingRequirements | 3,324 | 2,377 | 2,336 | 988 | 41 | 30 |
| SpellCategories | 11,080 | 10,094 | 8,951 | 2,129 | 1,143 | 139 |
| SpellCategory | 270 | 229 | 229 | 41 | 0 | 6 |
| SpellChainEffects | 139 | 80 | 80 | 59 | 0 | 4 |
| SpellClassOptions | 6,126 | 6,089 | 5,305 | 821 | 784 | 190 |
| SpellCooldowns | 4,589 | 3,747 | 3,567 | 1,022 | 180 | 205 |
| SpellDescriptionVariables | 46 | 15 | 15 | 31 | 0 | 0 |
| SpellDiminish | 12 | 11 | 11 | 1 | 0 | 0 |
| SpellDispelType | 11 | 11 | 11 | 0 | 0 | 0 |
| SpellDuration | 137 | 116 | 116 | 21 | 0 | 2 |
| SpellEffect | 44,526 | 40,250 | 34,687 | 9,839 | 5,563 | 23,681 |
| SpellEffectAutoDescription | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellEffectEmission | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellEmpower | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellEquippedItems | 1,909 | 1,842 | 1,738 | 171 | 104 | 6 |
| SpellFlyout | 19 | 0 | 0 | 19 | 0 | 0 |
| SpellFlyoutItem | 137 | 0 | 0 | 137 | 0 | 0 |
| SpellFocusObject | 246 | 163 | 163 | 83 | 0 | 1 |
| SpellInterrupts | 10,257 | 9,248 | 7,657 | 2,600 | 1,591 | 32 |
| SpellItemEnchantment | 2,220 | 2,158 | 2,158 | 62 | 0 | 84 |
| SpellItemEnchantmentCondition | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellKeyboundOverride | 1 | 0 | 0 | 1 | 0 | 0 |
| SpellLabel | 4,742 | 1,187 | 1,165 | 3,577 | 22 | 50 |
| SpellLearnSpell | 66 | 0 | 0 | 66 | 0 | 0 |
| SpellLevels | 13,195 | 11,343 | 10,922 | 2,273 | 421 | 6,249 |
| SpellMechanic | 36 | 28 | 28 | 8 | 0 | 0 |
| SpellMisc | 33,167 | 31,282 | 26,413 | 6,754 | 4,869 | 25,874 |
| SpellMissile | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellMissileMotion | 70 | 45 | 45 | 25 | 0 | 3 |
| SpellName | 33,191 | 31,249 | 26,380 | 6,811 | 4,869 | 422 |
| SpellPower | 3,527 | 3,223 | 3,097 | 430 | 126 | 85 |
| SpellPowerDifficulty | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellProceduralEffect | 1,002 | 689 | 688 | 314 | 1 | 69 |
| SpellProcsPerMinute | 11 | 10 | 10 | 1 | 0 | 0 |
| SpellProcsPerMinuteMod | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellRadius | 54 | 48 | 48 | 6 | 0 | 0 |
| SpellRange | 61 | 44 | 44 | 17 | 0 | 0 |
| SpellReagents | 3,337 | 2,305 | 2,282 | 1,055 | 23 | 144 |
| SpellReagentsCurrency | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellScaling | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellShapeshift | 3,459 | 4,145 | 3,323 | 136 | 822 | 74 |
| SpellShapeshiftForm | 32 | 32 | 32 | 0 | 0 | 10 |
| SpellSpecialUnitEffect | 20 | 20 | 20 | 0 | 0 | 0 |
| SpellTargetRestrictions | 4,658 | 27,832 | 3,628 | 1,030 | 24,204 | 2,412 |
| SpellTgtFilterRuleNode | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellTgtFilterRuleSetNode | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellTgtFilterRuleTemplate | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellTgtGatherNode | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellTgtGatherTemplate | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellTotems | 1,124 | 833 | 812 | 312 | 21 | 727 |
| SpellVisual | 6,206 | 4,339 | 4,338 | 1,868 | 1 | 4,338 |
| SpellVisualAnim | 2,875 | 1,792 | 1,791 | 1,084 | 1 | 8 |
| SpellVisualColorEffect | 2 | 0 | 0 | 2 | 0 | 0 |
| SpellVisualEffectName | 3,036 | 1,605 | 1,604 | 1,432 | 1 | 12 |
| SpellVisualEvent | 15,909 | 11,722 | 11,683 | 4,226 | 39 | 482 |
| SpellVisualKit | 8,121 | 4,569 | 4,568 | 3,553 | 1 | 25 |
| SpellVisualKitAreaModel | 22 | 11 | 11 | 11 | 0 | 0 |
| SpellVisualKitDecalAttach | 0 | 0 | 0 | 0 | 0 | 0 |
| SpellVisualKitEffect | 18,609 | 11,393 | 11,314 | 7,295 | 79 | 58 |
| SpellVisualKitModelAttach | 9,160 | 5,909 | 5,897 | 3,263 | 12 | 47 |
| SpellVisualMissile | 744 | 561 | 559 | 185 | 2 | 38 |
| SpellXDescriptionVariables | 193 | 151 | 123 | 70 | 28 | 0 |
| SpellXSpellVisual | 21,238 | 20,523 | 16,620 | 4,618 | 3,903 | 388 |
| SpotLightConditionMap | 1 | 2 | 1 | 0 | 1 | 0 |
| StableSlotPrices | 2 | 2 | 2 | 0 | 0 | 0 |
| StartupFiles | 562 | 278 | 0 | 562 | 278 | 0 |
| Stationery | 6 | 6 | 6 | 0 | 0 | 0 |
| SubgraphNode | 0 | 0 | 0 | 0 | 0 | 0 |
| SummonProperties | 132 | 79 | 78 | 54 | 1 | 1 |
| TactKey | 78 | 10 | 10 | 68 | 0 | 0 |
| TactKeyLookup | 202 | 36 | 36 | 166 | 0 | 0 |
| Talent | 432 | 432 | 432 | 0 | 0 | 432 |
| TalentTab | 27 | 27 | 27 | 0 | 0 | 27 |
| TalentTreePrimarySpells | 0 | 0 | 0 | 0 | 0 | 0 |
| TaxiNodes | 101 | 87 | 87 | 14 | 0 | 87 |
| TaxiPath | 328 | 294 | 294 | 34 | 0 | 0 |
| TaxiPathNode | 10,965 | 9,582 | 9,577 | 1,388 | 5 | 314 |
| TerrainMaterial | 33 | 0 | 0 | 33 | 0 | 0 |
| TerrainType | 23 | 11 | 11 | 12 | 0 | 11 |
| TerrainTypeSounds | 20 | 20 | 20 | 0 | 0 | 0 |
| TextureBlendSet | 49 | 10 | 10 | 39 | 0 | 0 |
| TextureFileData | 58,817 | 23,790 | - | - | - | - | (skipped: no ID/id column on both sides)
| TierTransition | 11 | 2 | 2 | 9 | 0 | 0 |
| TieredEntrance | 0 | 0 | 0 | 0 | 0 | 0 |
| TimeEventData | 40 | 0 | 0 | 40 | 0 | 0 |
| TotemCategory | 29 | 7 | 6 | 23 | 1 | 0 |
| Toy | 22 | 0 | 0 | 22 | 0 | 0 |
| TradeSkillCategory | 216 | 0 | 0 | 216 | 0 | 0 |
| TradeSkillItem | 3,260 | 2,227 | 2,224 | 1,036 | 3 | 66 |
| TraitCond | 171 | 0 | 0 | 171 | 0 | 0 |
| TraitCondAccountElement | 0 | 0 | 0 | 0 | 0 | 0 |
| TraitCost | 11 | 0 | 0 | 11 | 0 | 0 |
| TraitCurrency | 2 | 0 | 0 | 2 | 0 | 0 |
| TraitCurrencySource | 187 | 0 | 0 | 187 | 0 | 0 |
| TraitDefinition | 665 | 9 | 9 | 656 | 0 | 0 |
| TraitDefinitionEffectPoints | 677 | 0 | 0 | 677 | 0 | 0 |
| TraitEdge | 99 | 0 | 0 | 99 | 0 | 0 |
| TraitNode | 556 | 9 | 9 | 547 | 0 | 0 |
| TraitNodeEntry | 666 | 9 | 9 | 657 | 0 | 0 |
| TraitNodeEntryXTraitCond | 0 | 0 | 0 | 0 | 0 | 0 |
| TraitNodeEntryXTraitCost | 0 | 0 | 0 | 0 | 0 | 0 |
| TraitNodeGroup | 372 | 3 | 3 | 369 | 0 | 0 |
| TraitNodeGroupXTraitCond | 171 | 0 | 0 | 171 | 0 | 0 |
| TraitNodeGroupXTraitCost | 0 | 0 | 0 | 0 | 0 | 0 |
| TraitNodeGroupXTraitNode | 2,154 | 9 | 9 | 2,145 | 0 | 0 |
| TraitNodeXTraitCond | 0 | 0 | 0 | 0 | 0 | 0 |
| TraitNodeXTraitCost | 0 | 0 | 0 | 0 | 0 | 0 |
| TraitNodeXTraitNodeEntry | 559 | 9 | 9 | 550 | 0 | 0 |
| TraitSubTree | 0 | 0 | 0 | 0 | 0 | 0 |
| TraitSystem | 2 | 0 | 0 | 2 | 0 | 0 |
| TraitTree | 17 | 1 | 1 | 16 | 0 | 0 |
| TraitTreeLoadout | 0 | 0 | 0 | 0 | 0 | 0 |
| TraitTreeLoadoutEntry | 0 | 0 | 0 | 0 | 0 | 0 |
| TraitTreeXTraitCost | 13 | 0 | 0 | 13 | 0 | 0 |
| TraitTreeXTraitCurrency | 13 | 0 | 0 | 13 | 0 | 0 |
| TransformMatrix | 99 | 50 | 50 | 49 | 0 | 0 |
| TransmogDefaultLevel | 0 | 0 | 0 | 0 | 0 | 0 |
| TransmogHoliday | 6 | 0 | 0 | 6 | 0 | 0 |
| TransmogIllusion | 0 | 0 | 0 | 0 | 0 | 0 |
| TransmogOutfitEntry | 51 | 0 | 0 | 51 | 0 | 0 |
| TransmogOutfitSlotInfo | 15 | 0 | 0 | 15 | 0 | 0 |
| TransmogOutfitSlotOption | 42 | 0 | 0 | 42 | 0 | 0 |
| TransmogSet | 9 | 0 | 0 | 9 | 0 | 0 |
| TransmogSetGroup | 2 | 0 | 0 | 2 | 0 | 0 |
| TransmogSetItem | 75 | 0 | 0 | 75 | 0 | 0 |
| TransmogSituation | 30 | 0 | 0 | 30 | 0 | 0 |
| TransmogSituationGroup | 15 | 0 | 0 | 15 | 0 | 0 |
| TransmogSituationTrigger | 11 | 0 | 0 | 11 | 0 | 0 |
| TransportAnimation | 1,016 | 641 | 641 | 375 | 0 | 11 |
| TransportPhysics | 0 | 0 | 0 | 0 | 0 | 0 |
| TransportRotation | 0 | 0 | 0 | 0 | 0 | 0 |
| Trophy | 0 | 0 | 0 | 0 | 0 | 0 |
| UIArrowCallout | 0 | 0 | 0 | 0 | 0 | 0 |
| UIButton | 10 | 0 | 0 | 10 | 0 | 0 |
| UICinematicIntroInfo | 1 | 0 | 0 | 1 | 0 | 0 |
| UICovenantHighlight | 0 | 0 | 0 | 0 | 0 | 0 |
| UIDungeonScoreRarity | 0 | 0 | 0 | 0 | 0 | 0 |
| UIEventToast | 3 | 0 | - | - | - | - | (skipped: no ID/id column on both sides)
| UIExpansionDisplayInfo | 1 | 9 | 1 | 0 | 8 | 1 |
| UIExpansionDisplayInfoIcon | 3 | 0 | 0 | 3 | 0 | 0 |
| UIGenericWidgetDisplay | 0 | 0 | 0 | 0 | 0 | 0 |
| UIMapPinInfo | 4 | 0 | 0 | 4 | 0 | 0 |
| UIScenarioDisplayInfo | 0 | 0 | 0 | 0 | 0 | 0 |
| UIScriptedAnimationEffect | 15 | 1 | 0 | 15 | 1 | 0 |
| UiCamFbackTalkingHeadChrRace | 44 | 0 | 0 | 44 | 0 | 0 |
| UiCamFbackTransmogChrRace | 374 | 0 | 0 | 374 | 0 | 0 |
| UiCamFbackTransmogWeapon | 19 | 0 | 0 | 19 | 0 | 0 |
| UiCamera | 380 | 0 | 0 | 380 | 0 | 0 |
| UiCameraType | 10 | 0 | 0 | 10 | 0 | 0 |
| UiCanvas | 2 | 2 | 2 | 0 | 0 | 0 |
| UiMap | 60 | 54 | 54 | 6 | 0 | 51 |
| UiMapArt | 144 | 85 | 85 | 59 | 0 | 2 |
| UiMapArtStyleLayer | 6 | 2 | 2 | 4 | 0 | 1 |
| UiMapArtTile | 1,672 | 998 | 974 | 698 | 24 | 14 |
| UiMapAssignment | 61 | 55 | 55 | 6 | 0 | 5 |
| UiMapFogOfWar | 0 | 0 | 0 | 0 | 0 | 0 |
| UiMapFogOfWarVisualization | 0 | 0 | 0 | 0 | 0 | 0 |
| UiMapGroup | 0 | 0 | 0 | 0 | 0 | 0 |
| UiMapGroupMember | 0 | 0 | 0 | 0 | 0 | 0 |
| UiMapLink | 0 | 0 | 0 | 0 | 0 | 0 |
| UiMapXMapArt | 60 | 54 | 53 | 7 | 1 | 51 |
| UiModelScene | 308 | 3 | 3 | 305 | 0 | 0 |
| UiModelSceneActor | 1,019 | 1 | 1 | 1,018 | 0 | 0 |
| UiModelSceneActorDisplay | 72 | 1 | 1 | 71 | 0 | 0 |
| UiModelSceneCamera | 307 | 2 | 2 | 305 | 0 | 0 |
| UiPartyPose | 0 | 0 | 0 | 0 | 0 | 0 |
| UiTextureAtlas | 2,826 | 868 | 821 | 2,005 | 47 | 37 |
| UiTextureAtlasElement | 20,817 | 5,014 | 1,523 | 19,294 | 3,491 | 0 |
| UiTextureAtlasElementSliceData | 334 | 108 | 99 | 235 | 9 | 2 |
| UiTextureAtlasMember | 20,685 | 5,353 | 4,529 | 16,156 | 824 | 3,056 |
| UiTextureKit | 852 | 7 | 7 | 845 | 0 | 0 |
| UiWidget | 31 | 24 | 24 | 7 | 0 | 3 |
| UiWidgetConstantSource | 45 | 29 | 2 | 43 | 27 | 0 |
| UiWidgetDataSource | 59 | 26 | 26 | 33 | 0 | 26 |
| UiWidgetMap | 33 | 24 | 24 | 9 | 0 | 0 |
| UiWidgetSet | 62 | 55 | 55 | 7 | 0 | 1 |
| UiWidgetStringSource | 138 | 70 | 69 | 69 | 1 | 0 |
| UiWidgetVisTypeDataReq | 515 | 116 | 116 | 399 | 0 | 26 |
| UiWidgetVisualization | 648 | 7 | 7 | 641 | 0 | 1 |
| UiWidgetXWidgetSet | 13 | 24 | 0 | 13 | 24 | 0 |
| UnitBlood | 21 | 3 | 3 | 18 | 0 | 0 |
| UnitBloodLevels | 21 | 3 | 3 | 18 | 0 | 0 |
| UnitCondition | 369 | 282 | 282 | 87 | 0 | 10 |
| UnitPowerBar | 0 | 0 | 0 | 0 | 0 | 0 |
| Vehicle | 55 | 24 | 24 | 31 | 0 | 0 |
| VehiclePOIType | 1 | 0 | 0 | 1 | 0 | 0 |
| VehicleSeat | 97 | 32 | 32 | 65 | 0 | 1 |
| VehicleUIIndSeat | 0 | 0 | 0 | 0 | 0 | 0 |
| VehicleUIIndicator | 0 | 0 | 0 | 0 | 0 | 0 |
| Vignette | 2 | 0 | 0 | 2 | 0 | 0 |
| VignetteUiWidgetSet | 0 | 0 | 0 | 0 | 0 | 0 |
| VirtualAttachment | 1 | 1 | 1 | 0 | 0 | 0 |
| VirtualAttachmentCustomization | 12 | 0 | 0 | 12 | 0 | 0 |
| VocalUISounds | 631 | 533 | 533 | 98 | 0 | 0 |
| VoiceOverPriority | 19 | 17 | 17 | 2 | 0 | 4 |
| VolumeFogCondition | 6 | 1 | 1 | 5 | 0 | 0 |
| WMOAreaTable | 52,737 | 11,899 | 9,124 | 43,613 | 2,775 | 9,122 |
| WMOMinimapTexture | 97,172 | 6,211 | 0 | 97,172 | 6,211 | 0 |
| WarbandPlacementDisplayInfo | 0 | 0 | 0 | 0 | 0 | 0 |
| WarbandScene | 0 | 0 | 0 | 0 | 0 | 0 |
| WarbandScenePlacement | 0 | 0 | 0 | 0 | 0 | 0 |
| WarbandSceneSourceInfo | 0 | 0 | 0 | 0 | 0 | 0 |
| WbAccessControlList | 172 | 117 | 97 | 75 | 20 | 1 |
| WeaponImpactSounds | 31 | 30 | 29 | 2 | 1 | 21 |
| WeaponSwingSounds2 | 6 | 6 | 6 | 0 | 0 | 0 |
| WeaponTrail | 2 | 0 | 0 | 2 | 0 | 0 |
| WeaponTrailModelDef | 0 | 0 | 0 | 0 | 0 | 0 |
| WeaponTrailParam | 2 | 0 | 0 | 2 | 0 | 0 |
| Weather | 79 | 21 | 20 | 59 | 1 | 19 |
| WeatherXParticulate | 59 | 1 | 1 | 58 | 0 | 0 |
| WeeklyRewardChestThreshold | 0 | 0 | 0 | 0 | 0 | 0 |
| WindSettings | 24 | 2 | 2 | 22 | 0 | 1 |
| WmoMaxScale | 1,218 | 685 | 675 | 543 | 10 | 8 |
| WorldBossLockout | 0 | 0 | 0 | 0 | 0 | 0 |
| WorldChunkSounds | 16,019 | 196 | 196 | 15,823 | 0 | 0 |
| WorldEffect | 207 | 12 | 12 | 195 | 0 | 0 |
| WorldElapsedTimer | 0 | 0 | 0 | 0 | 0 | 0 |
| WorldLayerMapSet | 0 | 1 | 0 | 0 | 1 | 0 |
| WorldMapOverlay | 1,081 | 526 | 526 | 555 | 0 | 27 |
| WorldMapOverlayTile | 1,739 | 812 | 812 | 927 | 0 | 70 |
| WorldShadow | 7 | 5 | 5 | 2 | 0 | 0 |
| WorldStateExpression | 4,030 | 3,314 | 3,305 | 725 | 9 | 30 |
| WorldStateZoneSounds | 72 | 12 | 12 | 60 | 0 | 0 |
| World_PVP_Area | 0 | 0 | 0 | 0 | 0 | 0 |
| ZoneIntroMusicTable | 54 | 43 | 43 | 11 | 0 | 0 |
| ZoneLight | 24 | 0 | 0 | 24 | 0 | 0 |
| ZoneLightPoint | 616 | 0 | 0 | 616 | 0 | 0 |
| ZoneMusic | 165 | 107 | 107 | 58 | 0 | 0 |
| ZoneStory | 0 | 0 | 0 | 0 | 0 | 0 |
