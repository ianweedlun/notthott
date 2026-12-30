package records

import "strings"

// DetailAnchor is one quick-jump link in the detail page section nav strip.
type DetailAnchor struct {
	Href  string
	Label string
}

// detailSectionAnchors returns the quick-jump anchors for record kinds that
// carry the section nav strip (item, npc, spell, quest). Anchors are emitted
// only for sections that actually render for this view model, so the strip
// never links at a missing id. The generic Fields drawer is always the last
// anchor (id="record-fields").
func detailSectionAnchors(vm DetailViewModel) []DetailAnchor {
	var out []DetailAnchor
	add := func(href, label string) {
		out = append(out, DetailAnchor{Href: href, Label: label})
	}
	switch vm.Meta.Kind {
	case "quest":
		if questObjectiveText(vm.Fields) != "" {
			add("#quest-objective", "Objective")
		}
		if vm.QuestRewards != nil {
			add("#quest-rewards", "Rewards")
		}
		if vm.QuestLocations != nil {
			add("#quest-locations", "Quest locations")
		}
		if vm.QuestSteps != nil {
			add("#quest-steps", "Quest steps")
		}
		if vm.QuestChain != nil {
			add("#quest-chain", "Quest chain")
		}
	case "item":
		if vm.ItemTeaches != nil && len(vm.ItemTeaches.Spells) > 0 {
			add("#item-teaches", "Teaches")
		}
		if vm.ItemCraftedBy != nil {
			add("#item-crafted-by", "Crafted by")
		}
		if vm.ItemSoldBy != nil {
			add("#item-sold-by", "Sold by")
		}
		if vm.ItemDroppedBy != nil {
			add("#item-dropped-by", "Dropped by")
		}
		if vm.ItemSources != nil && len(vm.ItemSources.Rows) > 0 {
			add("#item-sources", "Sources")
		}
		if vm.ItemSourceMap != nil && len(vm.ItemSourceMap.Maps) > 0 {
			add("#item-source-map", "Source map")
		}
	case "npc":
		if vm.NPCQuests != nil && (len(vm.NPCQuests.Given) > 0 || len(vm.NPCQuests.Finished) > 0 || vm.NPCQuests.Caption != "") {
			add("#npc-quests", "Quests")
		}
		if vm.NPCServices != nil {
			add("#npc-services", "Services")
		}
		if vm.NPCProfessionRanks != nil {
			add("#npc-profession-ranks", "Profession training")
		}
		if vm.NPCVendorStock != nil {
			add("#npc-sells", "Sells")
		}
		if vm.NPCLoot != nil {
			add("#npc-loot", "Loot")
		}
		if vm.Locations != nil && (len(vm.Locations.Rows) > 0 || vm.Locations.VendorLink != nil) {
			add("#npc-locations", "Locations")
		}
	case "spell":
		if vm.RankFamily != nil && len(vm.RankFamily.Rows) > 0 {
			add("#spell-ranks", "Ranks")
		}
		if vm.Trainers != nil && len(vm.Trainers.Rows) > 0 {
			add("#spell-trainers", "Taught by")
		}
		if vm.TrainerMap != nil && len(vm.TrainerMap.Maps) > 0 {
			add("#spell-trainer-map", "Trainer map")
		}
		if vm.Trainers != nil && len(vm.Trainers.RecipeBooks) > 0 {
			add("#spell-recipe-books", "Recipe books")
		}
	default:
		return nil
	}
	// Keep the strip compact: at most 5 player anchors plus Fields.
	if len(out) > 5 {
		out = out[:5]
	}
	out = append(out, DetailAnchor{Href: "#record-fields", Label: "Fields"})
	return out
}

// questEndpointFields returns the visible Given by / Finished by field rows
// (present with at least one resolved link) for the quest endpoint strip.
func questEndpointFields(fields []DetailField) []DetailField {
	var out []DetailField
	for _, f := range fields {
		if f.Property != "givers" && f.Property != "finishers" {
			continue
		}
		if (f.Status == "empty" || f.Status == "missing") || len(f.Links) == 0 {
			continue
		}
		out = append(out, f)
	}
	return out
}

func pickPresentFields(fields []DetailField, props ...string) []DetailField {
	byProp := make(map[string]DetailField, len(fields))
	for _, f := range fields {
		if f.Status == "present" {
			byProp[f.Property] = f
		}
	}
	out := make([]DetailField, 0, len(props))
	for _, p := range props {
		if f, ok := byProp[p]; ok {
			if len(f.Links) == 0 && strings.TrimSpace(f.Text) == "" {
				continue
			}
			out = append(out, f)
		}
	}
	return out
}

// npcQuickFactFields picks the compact player facts kept at the top of an NPC
// detail page once the generic Fields table moves into its closed drawer.
func npcQuickFactFields(fields []DetailField) []DetailField {
	return pickPresentFields(fields, "subname", "level", "zone")
}

// spellQuickFactFields picks the compact caster facts kept at the top of a
// spell detail page (cost, cast, cooldown, duration, range, learn level, class).
func spellQuickFactFields(fields []DetailField) []DetailField {
	return pickPresentFields(fields,
		"power_cost", "cast_time_ms", "cooldown_ms", "duration_ms",
		"range_max_yards", "client_learn_level", "client_class")
}

// splitRecordMapNote splits a map figure note into the human pin-count text
// and its provenance suffix ("world:questie", "annot:...", etc.). The suffix
// is rendered inside the caption disclosure so raw layer tokens never sit
// outside <details>, while the human count stays readable.
func splitRecordMapNote(note string) (human, prov string) {
	for _, tok := range []string{" · world:", " · annot:", " · client"} {
		if i := strings.Index(note, tok); i >= 0 {
			return strings.TrimSpace(note[:i]), strings.TrimSpace(note[i+3:])
		}
	}
	return note, ""
}

// splitTrainerMapCaption splits the trainer-map coverage caption so the
// visible disclosure summary is the plain count clause ("8 of 26 trainers
// positioned") and the drawer body carries the layer token and caveat
// ("in world:questie; 18 trainer(s) lack ...").
func splitTrainerMapCaption(caption string) (head, tail string) {
	if i := strings.Index(caption, " in world:"); i >= 0 {
		return strings.TrimSpace(caption[:i]), strings.TrimSpace(caption[i+1:])
	}
	if i := strings.Index(caption, "; "); i >= 0 {
		return caption[:i], caption[i+2:]
	}
	return caption, ""
}

// recordMapCaptionParts splits a map figure note into the human pin-count text
// and the provenance suffix (layer token + build) rendered inside the caption
// disclosure.
func recordMapCaptionParts(m RecordMapVM) (human, prov string) {
	human, prov = splitRecordMapNote(m.Note)
	if b := strings.TrimSpace(m.Build); b != "" {
		if prov != "" {
			prov += " · build " + b
		} else {
			prov = "build " + b
		}
	}
	return human, prov
}
