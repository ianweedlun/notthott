package records

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// QuestClassInfo pairs one verified quest RequiredClasses bitmask bit with its
// client class label. Bits equal 1 << (ChrClasses.ID - 1) for the 9 playable
// classes in ChrClasses (wowf-1.60.1.71619.sqlite, mode=ro): Warrior ID 1 -> 1,
// Paladin ID 2 -> 2, Hunter ID 3 -> 4, Rogue ID 4 -> 8, Priest ID 5 -> 16,
// Shaman ID 7 -> 64, Mage ID 8 -> 128, Warlock ID 9 -> 256, Druid ID 11 -> 1024.
// Verified against exact single-bit quest title winners in PG (>=5 titles each):
// 1 Path of Defense / A Warrior's Training; 2 The Tome of Divinity / Seeking the
// Kor Gem; 4 Etched Tablet / Taming the Beast; 8 The Shattered Hand / The
// Deathstalkers; 16 Hallowed Tablet / In Favor of Elune; 64 Call of Water /
// Earth Sapta; 128 Speak with Jennea / Mage-tastic Gizmonitor; 256 Piercing the
// Veil / The Binding; 1024 A Lesson to Learn / Trial of the Sea Lion. Bit 32
// (Death Knight class ID 6, absent from ChrClasses) and bit 512 (Monk ID 10)
// occur in 0 held quest rows, as do all bits outside this 9-bit set.
var questClassBits = []struct {
	Bit  int
	Name string
}{
	{1, "Warrior"},
	{2, "Paladin"},
	{4, "Hunter"},
	{8, "Rogue"},
	{16, "Priest"},
	{64, "Shaman"},
	{128, "Mage"},
	{256, "Warlock"},
	{1024, "Druid"},
}

// QuestClassName returns the verified class label for one supported bit, or "".
func QuestClassName(bit int) string {
	for _, c := range questClassBits {
		if c.Bit == bit {
			return c.Name
		}
	}
	return ""
}

// QuestClassBitForName resolves a case-insensitive class name to its bitmask bit.
func QuestClassBitForName(name string) (int, bool) {
	name = strings.TrimSpace(name)
	for _, c := range questClassBits {
		if strings.EqualFold(c.Name, name) {
			return c.Bit, true
		}
	}
	return 0, false
}

// QuestClassSelectOptions returns the 9 verified classes as name-valued options.
func QuestClassSelectOptions() []oracle2.SelectOption {
	out := make([]oracle2.SelectOption, 0, len(questClassBits))
	for _, c := range questClassBits {
		out = append(out, oracle2.SelectOption{Value: c.Name, Label: c.Name})
	}
	return out
}

// ParseQuestClassFilter validates and resolves `class` (case-insensitive class
// name) and optional `class_bit` (verified bit integer) query parameters for
// quest browse. bit == 0 with nil error means neither filter was supplied.
func ParseQuestClassFilter(q url.Values) (bit int, hasClass bool, hasClassBit bool, err error) {
	rawName := strings.TrimSpace(q.Get("class"))
	rawBit := strings.TrimSpace(q.Get("class_bit"))
	var nameBit, bitVal int
	if rawName != "" {
		if _, numErr := strconv.Atoi(rawName); numErr == nil {
			// Legacy item-class numeric `class` param on /quests is ignored
			// (pinned by TestItemsClassFilterHermeticParams); numeric class
			// mask bits use class_bit. Non-numeric unknown names return 400.
			rawName = ""
		} else if b, ok := QuestClassBitForName(rawName); ok {
			nameBit = b
			hasClass = true
		} else {
			return 0, false, false, fmt.Errorf("invalid class %q: must be a class name (Warrior, Paladin, Hunter, Rogue, Priest, Shaman, Mage, Warlock, Druid)", rawName)
		}
	}
	if rawBit != "" {
		v, convErr := strconv.Atoi(rawBit)
		if convErr != nil || QuestClassName(v) == "" {
			return 0, false, false, fmt.Errorf("invalid class_bit %q: must be a verified quest class bit (1, 2, 4, 8, 16, 64, 128, 256, 1024)", rawBit)
		}
		bitVal = v
		hasClassBit = true
	}
	if hasClass && hasClassBit && nameBit != bitVal {
		return 0, false, false, fmt.Errorf("conflicting class %q and class_bit %q", rawName, rawBit)
	}
	if hasClass {
		return nameBit, hasClass, hasClassBit, nil
	}
	return bitVal, hasClass, hasClassBit, nil
}

// QuestClassRestrictionLabel returns "All classes" for mask 0 and a
// comma-separated list of verified class names for non-zero masks (client
// RequiredClasses semantics: multi-bit masks grant the quest to any of those
// classes — OR overlap). ok=false for negative masks or masks with no known bit.
func QuestClassRestrictionLabel(mask int64) (label string, ok bool) {
	if mask == 0 {
		return "All classes", true
	}
	if mask < 0 {
		return "", false
	}
	var names []string
	for _, c := range questClassBits {
		if mask&int64(c.Bit) != 0 {
			names = append(names, c.Name)
		}
	}
	if len(names) == 0 {
		return "", false
	}
	return strings.Join(names, ", "), true
}

func questClassMaskFromRow(r oracle2.FieldRow) (int64, bool) {
	v, err := strconv.ParseInt(strings.TrimSpace(r.ValueJSON), 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// QuestClassDetailField builds the additive visible "Class restriction" row for
// a quest's held classes row (Property "class_restriction" so the historical
// classes mask=0 omission on data-field="classes" stays untouched). Returns
// false when the quest has no classes row or an unparseable mask.
func QuestClassDetailField(rows []oracle2.FieldRow) (DetailField, bool) {
	for _, r := range rows {
		if r.Property != "classes" {
			continue
		}
		mask, ok := questClassMaskFromRow(r)
		if !ok {
			return DetailField{}, false
		}
		text, ok := QuestClassRestrictionLabel(mask)
		if !ok {
			return DetailField{}, false
		}
		return DetailField{
			Property: "class_restriction",
			Label:    "Class restriction",
			Status:   "present",
			Text:     text,
			HasProv:  true,
			ProvRow:  r,
		}, true
	}
	return DetailField{}, false
}

// AttachQuestClassRestriction adds the top-level class_restriction string and
// its provenance entry to a quest detail API payload. Omitted when the quest
// carries no classes property row (absent != unrestricted).
func AttachQuestClassRestriction(rec map[string]any, rows []oracle2.FieldRow) {
	for _, r := range rows {
		if r.Property != "classes" {
			continue
		}
		mask, ok := questClassMaskFromRow(r)
		if !ok {
			return
		}
		text, ok := QuestClassRestrictionLabel(mask)
		if !ok {
			return
		}
		rec["class_restriction"] = text
		if prov, ok := rec["provenance"].(map[string]any); ok {
			if entry, exists := prov["classes"]; exists {
				prov["class_restriction"] = entry
			}
		}
		return
	}
}

// filterEmptyLabel returns the default <option value=""> label for a select.
func filterEmptyLabel(ctrl FilterControl) string {
	if ctrl.EmptyLabel != "" {
		return ctrl.EmptyLabel
	}
	return "Any"
}
