package oracle2

import "encoding/json"

// LearnedFromItem is one tier-0 client item→teach-spell source row carried on a
// spell entity's `learned_from_items` statement. Derived by rule from
// ItemXItemEffect → ItemEffect (TriggerType=6 "learn spell") on pinned build
// 1.60.1.71619; the item name is resolved from the item entity at render time.
type LearnedFromItem struct {
	ItemID        int64 `json:"item_id"`
	RequiredLevel int64 `json:"required_level"`
	IconID        int64 `json:"icon_id,omitempty"`
	ItemEffectID  int64 `json:"item_effect_id"`
}

// SpellLearnedFromItemsSource is the statement source descriptor stamped by the
// spell kind builder for `learned_from_items`.
const SpellLearnedFromItemsSource = "client:ItemXItemEffect+ItemEffect.TriggerType=6"

// DecodeLearnedFromItems parses a learned_from_items statement value (JSON
// array, or a JSON-encoded string holding the array — the same tolerance the
// other section decoders use).
func DecodeLearnedFromItems(raw string) ([]LearnedFromItem, bool) {
	if raw == "" || raw == "null" {
		return nil, false
	}
	var direct []LearnedFromItem
	if err := json.Unmarshal([]byte(raw), &direct); err == nil {
		return direct, true
	}
	var inner string
	if err := json.Unmarshal([]byte(raw), &inner); err == nil {
		if err := json.Unmarshal([]byte(inner), &direct); err == nil {
			return direct, true
		}
	}
	return nil, false
}
