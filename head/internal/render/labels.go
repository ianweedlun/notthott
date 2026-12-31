package render

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/pipeline/recipes"
)

// foreverClassesByID maps playable Forever class IDs to client names from
// ChrClasses.Name_lang in pinned client export wowf-1.60.1.71619.sqlite
// (build_key 2544a6cbf19971cf97258bcc87b3285c), verified read-only via
// `SELECT ID, Name_lang FROM ChrClasses` (9 rows; ID 6 absent — no Death Knight).
var foreverClassesByID = map[int]string{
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

// foreverRacesByID maps playable Forever race IDs 1..11 to client names from
// ChrRaces.Name_lang in pinned client export wowf-1.60.1.71619.sqlite
// (build_key 2544a6cbf19971cf97258bcc87b3285c), verified read-only via
// `SELECT ID, Name_lang FROM ChrRaces` (IDs 1..11; NPC-only ID 12 Fel Orc and
// non-player rows excluded).
var foreverRacesByID = map[int]string{
	1:  "Human",
	2:  "Orc",
	3:  "Dwarf",
	4:  "Night Elf",
	5:  "Undead",
	6:  "Tauren",
	7:  "Gnome",
	8:  "Troll",
	9:  "Goblin",
	10: "Blood Elf",
	11: "Draenei",
}

func cleanMaskInput(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if unq, err := strconv.Unquote(s); err == nil {
			s = strings.TrimSpace(unq)
		} else {
			s = strings.TrimSpace(s[1 : len(s)-1])
		}
	}
	return s
}

// FormatClassMaskDisplay decodes a quest class bitmask string into a human label.
// Zero or unmapped-only masks return show=false so callers omit a restriction row.
func FormatClassMaskDisplay(raw string) (text string, show bool) {
	mask, err := strconv.ParseUint(cleanMaskInput(raw), 10, 64)
	if err != nil || mask == 0 {
		return "", false
	}
	names := recipes.DecodeClassMask(uint32(mask), foreverClassesByID)
	if len(names) == 0 {
		return "", false
	}
	return strings.Join(names, ", "), true
}

// FormatRaceMaskDisplay decodes the low 32 bits of a quest race bitmask string.
// Zero or unmapped-only masks return show=false; matching every playable race
// (or the all-32-bit sentinel) renders as "All races".
func FormatRaceMaskDisplay(raw string) (text string, show bool) {
	mask, err := strconv.ParseUint(cleanMaskInput(raw), 10, 64)
	if err != nil || mask == 0 {
		return "", false
	}
	low := mask & 0xFFFFFFFF
	names := recipes.DecodeRaceMask(low, foreverRacesByID)
	if low == 0xFFFFFFFF || (len(names) > 0 && len(names) == len(foreverRacesByID)) {
		return "All races", true
	}
	if len(names) == 0 {
		return "", false
	}
	return strings.Join(names, ", "), true
}

// FormatNPCLevelDisplay formats an NPC level ValueJSON scalar or [min, max]
// pair as a bare integer or ASCII "a-b" range. Inverted positive pairs
// normalize to ascending min-max. ok=false signals fallback.
func FormatNPCLevelDisplay(rawJSON string) (text string, ok bool) {
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" || trimmed == "null" {
		return "", false
	}
	var n int64
	if err := json.Unmarshal([]byte(trimmed), &n); err == nil {
		return strconv.FormatInt(n, 10), true
	}
	var pair []int64
	if err := json.Unmarshal([]byte(trimmed), &pair); err == nil && len(pair) == 2 {
		a, b := pair[0], pair[1]
		if a > 0 && b > 0 {
			lo, hi := a, b
			if lo > hi {
				lo, hi = hi, lo
			}
			if lo == hi {
				return strconv.FormatInt(lo, 10), true
			}
			return fmt.Sprintf("%d-%d", lo, hi), true
		}
	}
	return "", false
}
