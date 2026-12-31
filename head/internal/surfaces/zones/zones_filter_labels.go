package zones

import (
	"fmt"
	"strings"
	"unicode"
)

// zoneStateOptionLabel maps raw zone state codes to human-readable option labels.
// Filter values themselves stay unchanged.
func zoneStateOptionLabel(st string) string {
	switch st {
	case "ok":
		return "Area with a map"
	case "no_uimap":
		return "Area without a map"
	case "quest_sort":
		return "Quest category (not a map zone)"
	default:
		human := strings.ReplaceAll(st, "_", " ")
		if human == "" {
			return ""
		}
		r := []rune(human)
		r[0] = unicode.ToUpper(r[0])
		return string(r)
	}
}

// zoneContinentOptionLabel renders a human label for a zone continent_id (a client Map ID).
// World maps 0 and 1 use their clean continent names; placeholder/debug map names
// fall back to a neutral "Map <id>" label so internal strings never leak.
// Map names are read from the PostgreSQL Assertion Ledger (see
// loadZoneMapNames in zones.go); a nil dictionary yields the neutral label.
func zoneContinentOptionLabel(id int64, mapNames ...map[int64]string) string {
	switch id {
	case 0:
		return "Eastern Kingdoms"
	case 1:
		return "Kalimdor"
	}
	var names map[int64]string
	if len(mapNames) > 0 && mapNames[0] != nil {
		names = mapNames[0]
	}
	name := names[id]
	lower := strings.ToLower(name)
	if name != "" && !strings.ContainsAny(name, "<>") && !strings.Contains(lower, "test") && name != "Scott Test" {
		return fmt.Sprintf("%s (map %d)", name, id)
	}
	return fmt.Sprintf("Map %d", id)
}
