package search

import "strings"

var searchKindLabels = map[string]string{
	"item":         "Items",
	"item_detail":  "Item detail rows",
	"spell":        "Spells",
	"quest":        "Quests",
	"npc":          "NPCs",
	"npc_rare":     "Rare NPC records",
	"object":       "Objects",
	"object_spawn": "Object spawn rows",
	"zone":         "Zones",
	"dungeon":      "Dungeons",
	"taxi_path":    "Taxi flight paths",
	"vendor":       "Vendor listings",
	"trainer":      "Trainer listings",
	"faction":      "Factions",
	"item_set":     "Item sets",
	"spell_effect": "Spell effects",
	"spell_power":  "Spell power",

	"creature_family": "Creature families",
	"holiday":         "Holidays",
	"item_source":     "Item sources",
	"mount":           "Mounts",
	"npc_spawn":       "NPC spawns",
	"quest_relation":  "Quest relations",
	"race":            "Races",
	"reputation":      "Reputation",
	"talent":          "Talents",
	"talent_tab":      "Talent tabs",
	"taxi_node":       "Flight points",
	"title":           "Titles",
	"trainer_service": "Trainer services",
	"zone_level":      "Zone levels",
}

// searchKindBadgeLabels maps machine kind keys to singular human badge labels.
var searchKindBadgeLabels = map[string]string{
	"item":            "Item",
	"item_detail":     "Item detail",
	"item_set":        "Item set",
	"item_source":     "Item source",
	"spell":           "Spell",
	"spell_effect":    "Spell effect",
	"spell_power":     "Spell power",
	"quest":           "Quest",
	"quest_relation":  "Quest relation",
	"npc":             "NPC",
	"npc_rare":        "Rare NPC",
	"npc_spawn":       "NPC spawn",
	"object":          "Object",
	"object_spawn":    "Object spawn",
	"zone":            "Zone",
	"zone_level":      "Zone level",
	"dungeon":         "Dungeon",
	"vendor":          "Vendor",
	"trainer":         "Trainer",
	"trainer_service": "Trainer service",
	"faction":         "Faction",
	"reputation":      "Reputation",
	"taxi_path":       "Flight path",
	"taxi_node":       "Flight point",
	"talent":          "Talent",
	"talent_tab":      "Talent tab",
	"mount":           "Mount",
	"race":            "Race",
	"creature_family": "Creature family",
	"title":           "Title",
	"holiday":         "Holiday",
}

func searchKindBadgeLabel(k string) string {
	if label, ok := searchKindBadgeLabels[k]; ok {
		return label
	}
	label := titleWords(strings.ReplaceAll(k, "_", " "))
	if label == "" {
		return "Record"
	}
	return label
}

func searchKindLabel(k string) string {
	if label, ok := searchKindLabels[k]; ok {
		return label
	}
	return titleWords(strings.ReplaceAll(k, "_", " "))
}

func titleWords(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func searchLiveKindsSummary(kinds []string) string {
	labels := make([]string, len(kinds))
	for i, k := range kinds {
		labels[i] = searchKindLabel(k)
	}
	return strings.Join(labels, ", ")
}
