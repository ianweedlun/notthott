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
