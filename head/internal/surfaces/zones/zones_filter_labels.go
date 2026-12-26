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
		return "Zone with map assigned"
	case "no_uimap":
		return "Zone without map assigned (no UiMap)"
	case "quest_sort":
		return "QuestSort category (not a map zone)"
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

// Source: client:Map.MapName_lang, build 1.60.1.71619 (pinned client DB2 — compile-time constant, no runtime SQLite).
var zoneMapNameByID = map[int64]string{
	0:    "Eastern Kingdoms",
	1:    "Kalimdor",
	13:   "Test Dungeon",
	25:   "Scott Test",
	29:   "CashTest",
	30:   "Alterac Valley",
	33:   "Shadowfang Keep",
	34:   "Stormwind Stockade",
	35:   "<unused>StormwindPrison",
	36:   "Deadmines",
	37:   "Azshara Crater",
	42:   "Collin's Test",
	43:   "Wailing Caverns",
	44:   "<unused> Monastery",
	47:   "Razorfen Kraul",
	48:   "Blackfathom Deeps",
	70:   "Uldaman",
	90:   "Gnomeregan",
	109:  "Sunken Temple",
	129:  "Razorfen Downs",
	169:  "Emerald Dream",
	189:  "Scarlet Monastery",
	209:  "Zul'Farrak",
	229:  "Blackrock Spire",
	230:  "Blackrock Depths",
	249:  "Onyxia's Lair",
	269:  "Caverns of Time",
	289:  "Scholomance",
	309:  "Zul'Gurub",
	329:  "Stratholme",
	349:  "Maraudon",
	369:  "Deeprun Tram",
	389:  "Ragefire Chasm",
	409:  "Molten Core",
	429:  "Dire Maul",
	449:  "Alliance PVP Barracks",
	450:  "Horde PVP Barracks",
	469:  "Blackwing Lair",
	489:  "Warsong Gulch",
	509:  "Ruins of Ahn'Qiraj",
	529:  "Arathi Basin",
	531:  "Ahn'Qiraj Temple",
	533:  "Naxxramas",
	2720: "The Searing Basin",
	2784: "Demon Fall Canyon",
	2789: "The Tainted Scar",
	2791: "Storm Cliffs",
	2804: "The Crystal Vale",
	2806: "Shadow Hold",
	2807: "Burning of Andorhal",
	2817: "Starfall Barrow Den",
	2832: "Nightmare Grove",
	2853: "Deadwind Pass",
	2856: "Scarlet Enclave",
	2868: "Eastern Plaguelands (Scarlet Raid Phase)",
	2875: "Karazhan Crypts",
	2902: "The Scarab Dais",
	2921: "Naxxramas",
	2959: "City of Dalaran",
	2970: "The Drowned City",
	2974: "Blackmaw Hold",
	2980: "Dalaran City",
	2981: "Hyjal Summit",
	2991: "Zephras Isle",
	2994: "Alcaz Prison",
	2995: "Hyjal Crater",
	2996: "Warsong Gulch (Winter)",
	2997: "Darkspear Islands",
	2998: "Excavation Site: Wetlands",
	2999: "Ruins of Lordaeron",
	3001: "The Shaper's Terrace",
	3005: "Battle for Gilneas",
	3021: "Eastern Kingdoms Preserved",
	3039: "Krol'dok Stronghold",
	3049: "Archimonde's Fall",
	3052: "The Barrow Deeps",
	3065: "The Hall of Thanes",
	3104: "nothing to see here",
	3109: "Manor Mistmantle",
	3217: "Dalaran Skycuter",
	3218: "Mulgore Skycuter",
}

// zoneContinentOptionLabel renders a human label for a zone continent_id (a client Map ID).
// World maps 0 and 1 use their clean continent names; placeholder/debug map names
// fall back to a neutral "Map <id>" label so internal strings never leak.
func zoneContinentOptionLabel(id int64) string {
	switch id {
	case 0:
		return "Eastern Kingdoms"
	case 1:
		return "Kalimdor"
	}
	name := zoneMapNameByID[id]
	lower := strings.ToLower(name)
	if name != "" && !strings.ContainsAny(name, "<>") && !strings.Contains(lower, "test") && name != "Scott Test" {
		return fmt.Sprintf("%s (map %d)", name, id)
	}
	return fmt.Sprintf("Map %d", id)
}
