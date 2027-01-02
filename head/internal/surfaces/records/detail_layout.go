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
		add("#quest-objective", "Objective")
		if vm.QuestRewards != nil {
			add("#quest-rewards", "Rewards")
		}
		if vm.QuestLocations != nil && len(vm.QuestLocations.Maps) > 0 {
			add("#quest-locations", "Quest locations")
		}
		if vm.QuestSteps != nil {
			add("#quest-steps", "Quest steps")
		}
		if vm.QuestChain != nil {
			add("#quest-chain", "Quest chain")
		}
	case "item":
		add("#rec-key-facts", "Key facts")
		if vm.ItemStats != nil && len(vm.ItemStats.Rows) > 0 {
			add("#item-stats", "Stats")
		}
		if len(vm.ItemSets) > 0 {
			add("#item-set", "Item set")
		}
		if vm.ItemTeaches != nil && len(vm.ItemTeaches.Spells) > 0 {
			add("#item-teaches", "Teaches")
		}
		if vm.ItemCraftedBy != nil && len(vm.ItemCraftedBy.Recipes) > 0 {
			add("#item-crafted-by", "Crafted by")
		}
		if vm.ItemSoldBy != nil && len(vm.ItemSoldBy.Rows) > 0 {
			add("#item-sold-by", "Sold by")
		}
		if vm.ItemDroppedBy != nil && len(vm.ItemDroppedBy.Rows) > 0 {
			add("#item-dropped-by", "Dropped by")
		}
		if vm.ItemSources != nil && (len(vm.ItemSources.Rows) > 0 || len(vm.ItemSources.QuestRewards) > 0) {
			add("#item-sources", "How to obtain")
		}
	case "spell":
		if vm.Trainers != nil {
			add("#spell-trainers", "Taught by")
		}
		if vm.TrainerMap != nil && len(vm.TrainerMap.Maps) > 0 {
			add("#spell-trainer-map", "Trainer locations")
		}
		if vm.RankFamily != nil && len(vm.RankFamily.Rows) > 0 {
			add("#spell-ranks", "Classic Era comparison")
		}
		if vm.Trainers != nil && len(vm.Trainers.RecipeBooks) > 0 {
			add("#spell-recipe-books", "Recipe books")
		}
		if vm.ItemSources != nil && len(vm.ItemSources.Rows) > 0 {
			add("#item-sources", "How to obtain")
		}
	default:
		return nil
	}
	return out
}

// locationsSectionHasContent reports whether LocationsSection renders its
// <section> (and any npc #npc-locations anchor) for this view model.
func locationsSectionHasContent(sec LocationsSectionVM) bool {
	return len(sec.Rows) > 0 || sec.VendorLink != nil || len(sec.InteriorLinks) > 0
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
// Zero-value cast-time / max-range stats are omitted from the visible strip
// (passive talents otherwise read "Cast time 0 sec · Max range 0 yd"); the raw
// values stay in the Fields drawer.
func spellQuickFactFields(fields []DetailField) []DetailField {
	picked := pickPresentFields(fields,
		"power_cost", "cast_time_ms", "cooldown_ms", "duration_ms",
		"range_max_yards", "client_learn_level", "client_class")
	out := make([]DetailField, 0, len(picked))
	for _, f := range picked {
		txt := strings.TrimSpace(fieldVisibleText(f))
		if f.Property == "cast_time_ms" && txt == "0 sec" {
			continue
		}
		if f.Property == "range_max_yards" && txt == "0 yd" {
			continue
		}
		out = append(out, f)
	}
	return out
}

// itemDataGapNote returns an honest plain-language note for item pages lacking
// source data (or lacking weapon damage when only non-damage sources exist,
// such as a quest-reward link). It never claims source details are missing
// when source rows or quest-reward links are rendered.
func itemDataGapNote(vm DetailViewModel) string {
	if vm.Meta.Kind != "item" {
		return ""
	}
	if vm.ItemDroppedBy != nil && len(vm.ItemDroppedBy.Rows) > 0 {
		return ""
	}
	if vm.ItemSoldBy != nil && len(vm.ItemSoldBy.Rows) > 0 {
		return ""
	}
	if vm.ItemSources != nil && (len(vm.ItemSources.Rows) > 0 || len(vm.ItemSources.QuestRewards) > 0) {
		// Sources section has rows and/or quest-reward links: never claim source
		// details are missing. Allow only an honest weapon-damage-specific note
		// when weapon damage fields are genuinely absent from PG fields.
		if itemTypeIsWeapon(vm.TypeLine) && !itemHasWeaponDamageFields(vm) {
			return "Weapon damage range is not recorded for this item yet."
		}
		return ""
	}
	if vm.ItemCraftedBy != nil && len(vm.ItemCraftedBy.Recipes) > 0 {
		return ""
	}
	if vm.ItemTeaches != nil && len(vm.ItemTeaches.Spells) > 0 {
		return ""
	}
	for _, f := range vm.Fields {
		if f.Property == "description" && f.Status == "present" && strings.TrimSpace(f.Text) != "" {
			return ""
		}
	}
	if itemTypeIsWeapon(vm.TypeLine) {
		return "We don't have weapon damage or drop-source details for this item yet."
	}
	return "We don't have stats or drop-source details for this item yet."
}

func itemHasWeaponDamageFields(vm DetailViewModel) bool {
	for _, f := range vm.Fields {
		if f.Status != "present" || strings.TrimSpace(f.Text) == "" {
			continue
		}
		switch f.Property {
		case "damage", "damage_min", "damage_max", "min_damage", "max_damage", "weapon_damage", "weapon_damage_min", "weapon_damage_max", "dps":
			return true
		}
	}
	return false
}

func itemTypeIsWeapon(typeLine string) bool {
	t := strings.ToLower(typeLine)
	for _, word := range []string{"hand", "weapon", "wand", "staff", "dagger", "sword", "axe", "mace", "polearm", "fist", "bow", "gun", "crossbow", "thrown"} {
		if strings.Contains(t, word) {
			return true
		}
	}
	return false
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
