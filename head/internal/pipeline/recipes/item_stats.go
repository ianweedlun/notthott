package recipes

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Community-verified item-stat recipe sources (pinned commit 57d1ed6b48f46e29de409f64950ed4bc61f63a4f):
//   - Inventory slot propIndex & quality multiplier columns: TrinityCore
//     ItemEnchantmentMgr.cpp GetRandomPropertyPoints:
//     https://github.com/TrinityCore/TrinityCore/blob/57d1ed6b48f46e29de409f64950ed4bc61f63a4f/src/server/game/Entities/Item/ItemEnchantmentMgr.cpp
//   - Value formula value = StatPercentEditor * randPropPoints * 0.0001 and
//     round-half-away-from-zero: TrinityCore Item.cpp Item::GetItemStatValue (line 2397)
//     at the same commit. StatPercentageOfSocket is measured 0 on every item with
//     scored stat slots in build 1.60.1.71619 (its single nonzero row has StatPercentEditor=0).
//   - Stat type IDs: TrinityCore enum ItemModType (ItemTemplate.h) at the same commit:
//     https://github.com/TrinityCore/TrinityCore/blob/57d1ed6b48f46e29de409f64950ed4bc61f63a4f/src/server/game/Entities/Item/ItemTemplate.h
const (
	ItemStatsTrinityCommit  = "57d1ed6b48f46e29de409f64950ed4bc61f63a4f"
	ItemStatsSlotFormulaURL = "https://github.com/TrinityCore/TrinityCore/blob/57d1ed6b48f46e29de409f64950ed4bc61f63a4f/src/server/game/Entities/Item/ItemEnchantmentMgr.cpp"
	ItemStatsEnumURL        = "https://github.com/TrinityCore/TrinityCore/blob/57d1ed6b48f46e29de409f64950ed4bc61f63a4f/src/server/game/Entities/Item/ItemTemplate.h"
)

// ItemStatInput holds unmodified client DB2 ItemSparse stat-budget inputs for one item.
type ItemStatInput struct {
	ItemLevel                     int
	OverallQualityID              int
	InventoryType                 int
	SubClass                      int // Item.SubclassID (wand = 19 on RANGEDRIGHT inventory type 26)
	StatPercentEditor             [10]int64
	BonusStat                     [10]int // ItemSparse.StatModifier_bonusStat_i; -1 is empty padding, 0 is ITEM_MOD_MANA
	StatPercentageOfSocket        [10]float64
	ItemSquishEraID               int64
	PlayerLevelToItemLevelCurveID int64
	ItemLevelOffsetCurveID        int64
}

// ItemStatValue is one decoded item stat row with exact unrounded and rounded values.
type ItemStatValue struct {
	StatTypeID        int
	CanonicalName     string
	ValueInt          int
	ValueUnrounded    float64
	SlotIndex         int
	StatPercentEditor int64
	RandPropPoints    float64
	SourceField       string
}

// StatFilterOption is one deterministic UI/API filter option.
type StatFilterOption struct {
	Token string
	Label string
}

// StatTypeName returns the exact TrinityCore ItemModType name for known IDs and
// "Stat type <id>" for unmapped IDs (never invents a label for unknown IDs).
func StatTypeName(id int) string {
	switch id {
	case 0:
		return "Mana"
	case 1:
		return "Health"
	case 3:
		return "Agility"
	case 4:
		return "Strength"
	case 5:
		return "Intellect"
	case 6:
		return "Spirit"
	case 7:
		return "Stamina"
	case 12:
		return "Defense Rating"
	case 13:
		return "Dodge Rating"
	case 14:
		return "Parry Rating"
	case 15:
		return "Block Rating"
	case 16:
		return "Hit Melee"
	case 17:
		return "Hit Ranged"
	case 18:
		return "Hit Spell"
	case 19:
		return "Crit Melee"
	case 20:
		return "Crit Ranged"
	case 21:
		return "Crit Spell"
	case 26:
		return "Crit Taken Ranged"
	case 27:
		return "Crit Taken Spell"
	case 28:
		return "Haste Melee"
	case 29:
		return "Haste Ranged"
	case 30:
		return "Haste Spell"
	case 31:
		return "Hit Rating"
	case 32:
		return "Crit Rating"
	case 33:
		return "Hit Taken"
	case 34:
		return "Crit Taken"
	case 35:
		return "Resilience Rating"
	case 36:
		return "Haste Rating"
	case 37:
		return "Expertise Rating"
	case 38:
		return "Attack Power"
	case 39:
		return "Ranged Attack Power"
	case 40:
		return "Versatility"
	case 41:
		return "Spell Healing"
	case 42:
		return "Spell Damage"
	case 43:
		return "Mana Regen (MP5)"
	case 44:
		return "Armor Penetration"
	case 45:
		return "Spell Power"
	case 46:
		return "Health Regen"
	case 47:
		return "Spell Penetration"
	case 48:
		return "Block Value"
	case 49:
		return "Mastery Rating"
	case 50:
		return "Extra Armor"
	case 51:
		return "Fire Resistance"
	case 52:
		return "Frost Resistance"
	case 53:
		return "Holy Resistance"
	case 54:
		return "Shadow Resistance"
	case 55:
		return "Nature Resistance"
	case 56:
		return "Arcane Resistance"
	case 61:
		return "Speed"
	case 62:
		return "Lifesteal"
	case 63:
		return "Avoidance"
	default:
		return fmt.Sprintf("Stat type %d", id)
	}
}

// canonicalStatFilters maps canonical filter tokens to a single ItemModType ID
// (crit = 32 ITEM_MOD_CRIT_RATING generic crit rating; school-specific crit tokens 19/21).
func canonicalStatFilters() map[string]int {
	return map[string]int{
		"stamina":       7,
		"strength":      4,
		"agility":       3,
		"intellect":     5,
		"spirit":        6,
		"crit":          32,
		"crit_melee":    19,
		"crit_spell":    21,
		"hit":           31,
		"haste":         36,
		"expertise":     37,
		"attack_power":  38,
		"spell_power":   45,
		"armor_pen":     44,
		"mp5":           43,
		"resilience":    35,
		"mastery":       49,
		"versatility":   40,
		"defense":       12,
		"dodge":         13,
		"parry":         14,
		"block":         15,
		"spell_damage":  42,
		"spell_healing": 41,
		"fire_resist":   51,
		"nature_resist": 55,
		"arcane_resist": 56,
		"frost_resist":  52,
		"shadow_resist": 54,
	}
}

// statTokenAliases maps accepted alias inputs to their canonical filter token.
func statTokenAliases() map[string]string {
	return map[string]string{
		"crit_rating": "crit",
		"hit_rating":  "hit",
		"ap":          "attack_power",
		"sp":          "spell_power",
		"mana_regen":  "mp5",
	}
}

// ResolveStatToken normalizes a case-insensitive filter token (resolving aliases
// to their canonical token) and returns its exact ItemModType ID.
func ResolveStatToken(raw string) (canonical string, statTypeID int, ok bool) {
	key := strings.ToLower(strings.TrimSpace(raw))
	if canon, isAlias := statTokenAliases()[key]; isAlias {
		key = canon
	}
	id, found := canonicalStatFilters()[key]
	if !found {
		return "", 0, false
	}
	return key, id, true
}

// StatFilterTokens returns curated case-insensitive filter tokens (canonical
// tokens plus documented aliases) mapped to their exact ItemModType ID list.
func StatFilterTokens() map[string][]int {
	canon := canonicalStatFilters()
	out := make(map[string][]int, len(canon)+5)
	for tok, id := range canon {
		out[tok] = []int{id}
	}
	for alias, target := range statTokenAliases() {
		out[alias] = []int{canon[target]}
	}
	return out
}

// FilterOptions returns the canonical filter options sorted alphabetically by Label.
func FilterOptions() []StatFilterOption {
	labels := map[string]string{
		"stamina":       "Stamina",
		"strength":      "Strength",
		"agility":       "Agility",
		"intellect":     "Intellect",
		"spirit":        "Spirit",
		"crit":          "Crit rating",
		"crit_melee":    "Crit melee rating",
		"crit_spell":    "Crit spell rating",
		"hit":           "Hit rating",
		"haste":         "Haste rating",
		"expertise":     "Expertise rating",
		"attack_power":  "Attack power",
		"spell_power":   "Spell power",
		"armor_pen":     "Armor penetration",
		"mp5":           "Mana regen (MP5)",
		"resilience":    "Resilience rating",
		"mastery":       "Mastery rating",
		"versatility":   "Versatility",
		"defense":       "Defense rating",
		"dodge":         "Dodge rating",
		"parry":         "Parry rating",
		"block":         "Block rating",
		"spell_damage":  "Spell damage",
		"spell_healing": "Spell healing",
		"fire_resist":   "Fire resistance",
		"nature_resist": "Nature resistance",
		"arcane_resist": "Arcane resistance",
		"frost_resist":  "Frost resistance",
		"shadow_resist": "Shadow resistance",
	}
	canon := canonicalStatFilters()
	out := make([]StatFilterOption, 0, len(canon))
	for tok := range canon {
		out = append(out, StatFilterOption{Token: tok, Label: labels[tok]})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Label != out[j].Label {
			return out[i].Label < out[j].Label
		}
		return out[i].Token < out[j].Token
	})
	return out
}

// AllowedStatTokensText returns sorted canonical filter tokens for error messages.
func AllowedStatTokensText() string {
	canon := canonicalStatFilters()
	toks := make([]string, 0, len(canon))
	for tok := range canon {
		toks = append(toks, tok)
	}
	sort.Strings(toks)
	return strings.Join(toks, ", ")
}

// RandPropPointsForQuality selects the quality-specific 5-column RandPropPoints
// array (GoodF_0..4 for quality 2, SuperiorF_0..4 for quality 3/7, EpicF_0..4 for
// quality 4/5/6). Poor (0) and common (1) items return ok=false (TrinityCore default 0).
func RandPropPointsForQuality(quality int, good, superior, epic [5]float64) (pts [5]float64, ok bool) {
	switch quality {
	case 2:
		return good, true
	case 3, 7:
		return superior, true
	case 4, 5, 6:
		return epic, true
	default:
		return [5]float64{}, false
	}
}

// propIndexForInventory mirrors TrinityCore GetRandomPropertyPoints slot mapping.
func propIndexForInventory(inv, subClass int) (int, bool) {
	switch inv {
	case 1, 4, 5, 7, 15, 17, 20, 25: // HEAD, BODY, CHEST, LEGS, RANGED, 2HWEAPON, ROBE, THROWN
		return 0, true
	case 26: // RANGEDRIGHT: wand subclass 19 -> 3, else 0
		if subClass == 19 {
			return 3, true
		}
		return 0, true
	case 13, 21, 22: // WEAPON, WEAPONMAINHAND, WEAPONOFFHAND
		return 3, true
	case 3, 6, 8, 10, 12: // SHOULDER, WAIST, FEET, HANDS, TRINKET
		return 1, true
	case 2, 9, 11, 14, 16, 23: // NECK, WRIST, FINGER, SHIELD, CLOAK, HOLDABLE
		return 2, true
	case 28: // RELIC
		return 4, true
	default:
		return 0, false
	}
}

// DecodeItemStats applies the community-verified TrinityCore stat formula to one
// item. randPoints is the quality-selected RandPropPoints 5-element row for
// in.ItemLevel (see RandPropPointsForQuality); hasRand reports whether that row
// existed. Caller must pass hasRand=true and quality-specific points matching
// in.OverallQualityID.
//
// Skip rules (deterministic, never fabricate):
//   - any of ItemSquishEraID, PlayerLevelToItemLevelCurveID, ItemLevelOffsetCurveID
//     nonzero -> nil (curve/squish-scaled items are not base-budget decoded).
//   - !hasRand, unscored InventoryType, non-scaling quality (0 poor, 1 common), or
//     non-positive slot points -> nil.
//   - per slot: skip BonusStat < 0 (-1 empty-slot sentinel; BonusStat == 0 is
//     ITEM_MOD_MANA and is preserved), StatPercentEditor <= 0, or rounded
//     ValueInt < 1 (sub-point shares are not meaningful filterable bonuses).
//   - duplicate stat types on one item keep the lowest slot index so
//     (item_id, stat_type_id) is unique for the sidecar primary key.
func DecodeItemStats(in ItemStatInput, randPoints [5]float64, hasRand bool) []ItemStatValue {
	if in.ItemSquishEraID != 0 || in.PlayerLevelToItemLevelCurveID != 0 || in.ItemLevelOffsetCurveID != 0 {
		return nil
	}
	if !hasRand {
		return nil
	}
	pi, ok := propIndexForInventory(in.InventoryType, in.SubClass)
	if !ok {
		return nil
	}
	switch in.OverallQualityID {
	case 2, 3, 4, 5, 6, 7:
	default:
		return nil
	}
	pts := randPoints[pi]
	if pts <= 0 {
		return nil
	}
	seen := map[int]bool{}
	var out []ItemStatValue
	for i := 0; i < 10; i++ {
		b := in.BonusStat[i]
		spe := in.StatPercentEditor[i]
		if b < 0 || spe <= 0 || seen[b] {
			continue
		}
		val := float64(spe) * pts * 0.0001
		vi := int(math.Round(val))
		if vi < 1 {
			continue
		}
		seen[b] = true
		out = append(out, ItemStatValue{
			StatTypeID:        b,
			CanonicalName:     StatTypeName(b),
			ValueInt:          vi,
			ValueUnrounded:    val,
			SlotIndex:         i,
			StatPercentEditor: spe,
			RandPropPoints:    pts,
			SourceField:       fmt.Sprintf("ItemSparse.StatPercentEditor_%d", i),
		})
	}
	return out
}
