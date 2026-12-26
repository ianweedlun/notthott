package records

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/pipeline/recipes"
)

// itemAllowableLabel names item.allowable_class explicitly as the client class
// bitmask — never armor or weapon proficiency.
const itemAllowableLabel = "Allowed classes (client mask)"

// foreverClasses holds the 9 Forever ChrClasses rows by class ID. ID 6 (Death
// Knight, bit value 32) is absent from Forever ChrClasses and is never labeled
// with an invented name.
var foreverClasses = map[int]string{
	1:  "Warrior",
	2:  "Paladin",
	3:  "Hunter",
	4:  "Rogue",
	5:  "Priest",
	7:  "Shaman",
	8:  "Mage",
	9:  "Warlock",
	11: "Druid",
}

// formatItemAllowableClass decodes the signed ItemSparse.AllowableClass bitmask
// into concise display text. ok is false only when raw is not a signed integer
// (caller falls back to the generic present rendering).
func formatItemAllowableClass(raw string) (text string, ok bool) {
	mask, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return "", false
	}
	switch {
	case mask == -1:
		return "Unrestricted (client mask)", true
	case mask == 0:
		return "No class bits set (client mask)", true
	case mask > 0:
		names := recipes.DecodeClassMask(uint32(mask), foreverClasses)
		if len(names) == 0 {
			return fmt.Sprintf("Unmapped client mask (%d)", mask), true
		}
		return strings.Join(names, ", "), true
	default:
		// Unexpected negative mask other than -1: report it honestly without
		// inventing class names.
		return fmt.Sprintf("Unmapped client mask (%d)", mask), true
	}
}
