package askengine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Headline returns the deterministic main/body projection shared by the JSON
// projection and the HTML /ask surface so both agree on the answer wording.
func Headline(resp Response) (string, string) {
	switch resp.Intent {
	case "area":
		return areaHeadline(resp)
	case "map_locate":
		return locateHeadline(resp)
	case "chain":
		return chainHeadline(resp)
	case "quest.prereq":
		return wave4PrereqHeadline(resp)
	case "zone.npcs":
		return wave4ZoneNPCsHeadline(resp)
	case "route_flight":
		return routeHeadline(resp)
	case "flight.departures":
		return flightDeparturesHeadline(resp)
	case travelFlightIntent:
		return travelFlightHeadline(resp)
	case "npc.rare":
		return rareHeadline(resp)
	case "dungeon.level":
		return dungeonHeadline(resp)
	case dungeonOverviewIntent, dungeonBossesIntent, dungeonEntranceIntent:
		return dungeonTopicHeadline(resp)
	case "item_set":
		return itemSetHeadline(resp)
	case "diff":
		return diffHeadline(resp)
	case "item.sources":
		return itemSourcesHeadline(resp)
	case "item.teaches":
		return itemTeachesHeadline(resp)
	case "item.craft_breakpoints":
		return itemCraftBreakpointsHeadline(resp)
	case "item.limited_stock":
		return itemLimitedStockHeadline(resp)
	case "object.quests":
		return objectQuestsHeadline(resp)
	case intentProfessionRankTrainers:
		return professionRankTrainersHeadline(resp)
	case intentNPCServicesFlag:
		if resp.Status == "answered" || resp.Status == "partial" {
			return npcServiceFlagHeadline(resp)
		}
	case intentNPCServices:
		if resp.Status == "answered" || resp.Status == "partial" {
			return npcServicesHeadline(resp)
		}
	case "vendors.sold_by":
		return vendorsHeadline(resp)
	case "trainers.taught_by":
		return trainersHeadline(resp)
	case "reputation":
		return reputationHeadline(resp)
	case questRewardsIntent:
		if resp.Status == "answered" || resp.Status == "partial" {
			return questRewardsHeadline(resp)
		}
	case questMoneyIntent:
		if resp.Status == "answered" || resp.Status == "partial" {
			return questMoneyHeadline(resp)
		}
	case zoneLevelIntent:
		if resp.Status == "answered" || resp.Status == "partial" {
			return zoneLevelHeadline(resp)
		}
	case npcQuestsGivenIntent:
		if resp.Status == "answered" || resp.Status == "partial" {
			return npcQuestsGivenHeadline(resp)
		}
	case spellOverviewIntent:
		if resp.Status == "answered" || resp.Status == "partial" {
			return spellOverviewHeadline(resp)
		}
	case questOverviewIntent:
		if resp.Status == "answered" || resp.Status == "partial" {
			return questOverviewHeadline(resp)
		}
	case questTurnInIntent:
		return wave2TurnInHeadline(resp)
	case questGiversIntent:
		return wave2GiversHeadline(resp)
	case "item.fact":
		if m, b, ok := wave3ItemMaskHeadline(resp); ok {
			return m, b
		}
	case "item.class_mask":
		if m, b, ok := wave3ItemMaskHeadline(resp); ok {
			return m, b
		}
	case "npc.fact":
		if _, hasLevel := resp.Fields["level"]; hasLevel && len(resp.Fields) == 1 {
			return wave2NPCLevelHeadline(resp)
		}
	case "spell.attr":
		if resp.Status == "answered" && exStr(resp.Fields["spell_attr"]) != "" {
			return wave3SpellAttrHeadline(resp)
		}
		if strings.HasPrefix(resp.Reason, "spell_") && strings.HasSuffix(resp.Reason, "_not_held") {
			return wave2SpellAttrPartialHeadline(resp)
		}
	case intentProfTrainer, intentTrainersInPlace, intentTrainerSpells, intentVendorStock, intentNPCDrops, intentItemPrice, intentUnheldDomain:
		return expandHeadline(resp)
	case intentCompareQuests, intentCompareNPCs, intentCompareSets, intentCompareZones, intentHolidaySchedule:
		return expand2Headline(resp)
	case "spell.fact":
		if resp.Status == "answered" && exStr(resp.Fields["spell_attr"]) != "" {
			return wave3SpellAttrHeadline(resp)
		}
		if strings.HasPrefix(resp.Reason, "spell_") && strings.HasSuffix(resp.Reason, "_not_held") {
			return wave2SpellAttrPartialHeadline(resp)
		}
		if strings.HasSuffix(resp.Query, " subtext cost") && resp.Status == "answered" {
			return wave2NamedRankSpellHeadline(resp)
		}
		if resp.Status == "ambiguous" {
			return spellAmbiguousHeadline(resp)
		}
	}
	return fallbackHeadline(resp)
}

func gapNote(v *ViewPayload) string {
	if v == nil || len(v.Gaps) == 0 {
		return ""
	}
	parts := make([]string, 0, len(v.Gaps))
	for _, g := range v.Gaps {
		if g.Count != nil {
			parts = append(parts, fmt.Sprintf("%s (%d)", g.Code, *g.Count))
		} else {
			parts = append(parts, g.Code)
		}
	}
	return " Gaps: " + strings.Join(parts, ", ") + "."
}

func areaHeadline(resp Response) (string, string) {
	v := resp.View
	switch resp.Status {
	case "ambiguous":
		parts := []string{}
		if v != nil {
			for _, c := range v.ZoneCandidates {
				parts = append(parts, fmt.Sprintf("%s (zone %d)", c.Name, c.ID))
			}
		}
		return "Ambiguous zone", "The zone name matches more than one area: " + strings.Join(parts, ", ") + ". Use a zone ID; no zone was picked."
	case "clarify":
		return "Level out of range", "The area level band must be within 1–60. Reason: " + resp.Reason + "."
	case "not_found":
		if resp.Reason == "dungeon_not_found" {
			return "No such dungeon", fmt.Sprintf("No dungeon matches %q in this build.", resp.Query)
		}
		zoneName := "this area"
		if v != nil && v.Zone != nil && v.Zone.Name != "" {
			zoneName = v.Zone.Name
		}
		band := ""
		if v != nil && v.Filters != nil && v.Filters.LevelMin != nil && v.Filters.LevelMax != nil {
			band = fmt.Sprintf(" at levels %d–%d", *v.Filters.LevelMin, *v.Filters.LevelMax)
		}
		if v != nil && v.TotalMatch != nil && v.Zone != nil {
			body := fmt.Sprintf("0 quests in %s%s.", zoneName, band)
			if len(v.Suggestions) > 0 {
				sug := make([]string, 0, len(v.Suggestions))
				for _, s := range v.Suggestions {
					sug = append(sug, fmt.Sprintf("%s (%d)", s.Name, s.CountInBand))
				}
				body += " Neighbouring zones with quests at this level: " + strings.Join(sug, ", ") + "."
			}
			return fmt.Sprintf("0 quests in %s%s", zoneName, band), body
		}
		return "No matching zone", fmt.Sprintf("No area matches %q in this build.", resp.Query)
	}
	if v == nil {
		return "Area answer", resp.Reason
	}
	if v.ZoneFacts != nil || v.DungeonStats != nil {
		return areaFactsHeadline(resp)
	}
	zoneName := "this area"
	if v.Zone != nil && v.Zone.Name != "" {
		zoneName = v.Zone.Name
	}
	band := ""
	if v.Filters != nil && v.Filters.LevelMin != nil && v.Filters.LevelMax != nil {
		band = fmt.Sprintf(" at levels %d–%d", *v.Filters.LevelMin, *v.Filters.LevelMax)
	}
	total := 0
	if v.TotalMatch != nil {
		total = *v.TotalMatch
	}
	main := fmt.Sprintf("%d quests in %s%s", total, zoneName, band)
	titles := make([]string, 0, 5)
	for i, r := range v.Rows {
		if i >= 5 {
			break
		}
		if t, ok := r["title"].(string); ok && t != "" {
			titles = append(titles, t)
		}
	}
	body := fmt.Sprintf("%d quest(s) matched in %s%s.", total, zoneName, band)
	if len(titles) > 0 {
		body += " First: " + strings.Join(titles, "; ") + "."
	}
	if v.Truncated {
		body += fmt.Sprintf(" Showing first %d of %d.", len(v.Rows), total)
	}
	if v.Note != "" {
		body += " " + v.Note + "."
	}
	body += gapNote(v)
	return main, body
}

func locateHeadline(resp Response) (string, string) {
	v := resp.View
	switch resp.Status {
	case "ambiguous":
		names := make([]string, 0, len(resp.Candidates))
		for i, c := range resp.Candidates {
			if i >= 8 {
				break
			}
			names = append(names, fmt.Sprintf("%s (%s #%d)", c.Name, c.Kind, c.ID))
		}
		return "Ambiguous place", "More than one record matches: " + strings.Join(names, ", ") + ". Use a fuller name or an ID; no map was picked."
	case "not_found":
		body := fmt.Sprintf("No map location matches %q in this build. Reason: %s.", resp.Query, resp.Reason)
		if resp.Fields != nil {
			if note, ok := resp.Fields["withheld_note"].(string); ok && note != "" {
				body += " " + note
			}
		}
		return "No location found", body
	case "clarify":
		return "Location unavailable", "The locate data is not available in this build. Reason: " + resp.Reason + "."
	case "partial":
		if resp.Reason == "map_pin_not_held" {
			return mapLocatePinPartialHeadline(resp)
		}
	}
	if v == nil {
		return "Location", resp.Reason
	}
	focusLabel := "Location"
	focusKind := ""
	var focusID int64
	if v.Focus != nil {
		focusLabel = v.Focus.Label
		focusKind = v.Focus.Entity.Kind
		focusID = v.Focus.Entity.ID
	}
	zoneName := "this zone"
	uimap := int64(0)
	if v.Zone != nil {
		if v.Zone.Name != "" {
			zoneName = v.Zone.Name
		}
		if v.Zone.UIMapID != nil {
			uimap = *v.Zone.UIMapID
		}
	}
	shown, pins := 0, 0
	layerBits := []string{}
	for _, l := range v.Layers {
		shown += l.Shown
		pins += l.Total
		src := l.Provenance
		if src == "" {
			src = "not recorded"
		}
		layerBits = append(layerBits, fmt.Sprintf("%s: %d of %d pins (%s, %s)", l.Label, l.Shown, l.Total, src, l.Precision))
	}
	main := fmt.Sprintf("%s — %d pin(s) on %s (UiMap %d)", focusLabel, pins, zoneName, uimap)
	if shown < pins {
		main = fmt.Sprintf("%s — %d of %d pins on %s (UiMap %d)", focusLabel, shown, pins, zoneName, uimap)
	}
	body := fmt.Sprintf("%s %d (%s) located on %s, UiMap %d: %s.", strings.Title(focusKind), focusID, focusLabel, zoneName, uimap, strings.Join(layerBits, "; "))
	if focusKind == "quest" {
		body = fmt.Sprintf("Quest %s (#%d): %s on %s, UiMap %d.", focusLabel, focusID, strings.Join(layerBits, "; "), zoneName, uimap)
	}
	body += " Coordinates are zone percent, not yards."
	if v.Note != "" {
		body += " " + v.Note
	}
	body += gapNote(v)
	return main, body
}

func chainHeadline(resp Response) (string, string) {
	v := resp.View
	switch resp.Status {
	case "ambiguous":
		names := make([]string, 0, len(resp.Candidates))
		for i, c := range resp.Candidates {
			if i >= 6 {
				break
			}
			names = append(names, fmt.Sprintf("%s (%s #%d)", c.Name, c.Kind, c.ID))
		}
		return "Ambiguous chain name", "The name matches more than one record: " + strings.Join(names, ", ") + ". Use a quest ID or a fuller title; no chain was picked."
	case "not_found":
		return "No such quest", fmt.Sprintf("No quest title in the pinned world layer matches %q. No chain drawn.", resp.Query)
	case "clarify":
		return "Chain layer unavailable", "The quest-chain view needs the world layer, which is not available in this build. No chain was guessed."
	}
	if v == nil || v.FocusQuest == nil {
		return "Quest chain", resp.Reason
	}
	fTitle := v.FocusQuest.Title
	if fTitle == "" {
		fTitle = fmt.Sprintf("quest %d", v.FocusQuest.ID)
	}
	total := len(v.Nodes)
	if v.TotalMatch != nil {
		total = *v.TotalMatch
	}
	main := fmt.Sprintf("Quest chain for %s (#%d)", fTitle, v.FocusQuest.ID)
	body := fmt.Sprintf("%d quest(s), %d edge(s). Solid links are next in chain; dashed links are breadcrumbs. Relations are static world-layer data, not verified requirements.", total, len(v.Edges))
	if len(v.Gaps) > 0 {
		body += gapNote(v)
	}
	return main, body
}

func routeHeadline(resp Response) (string, string) {
	v := resp.View
	switch resp.Status {
	case "clarify":
		if resp.Reason == "route_missing_destination" {
			return "Destination required", "Name the destination: for example, 'how do I get from Stormwind to Ironforge'."
		}
		return "Flight route unavailable", "The taxi layer is not available in this build. Reason: " + resp.Reason + "."
	case "not_found":
		switch resp.Reason {
		case "route_no_path":
			return "No flight path", "No directed taxi path of at most 4 legs connects those places in the pinned client tables."
		case "route_place_not_found":
			return "Place not found", "One of the places is not a client TaxiNodes name. Use a flight point name."
		case "route_cross_map":
			return "No single-map route", "The endpoints are not on one continent UiMap, so no route line is drawn."
		}
		return "No flight route", "Reason: " + resp.Reason + "."
	case "ambiguous":
		names := make([]string, 0, len(resp.Candidates))
		for _, c := range resp.Candidates {
			names = append(names, fmt.Sprintf("%s (#%d)", c.Name, c.ID))
		}
		return "Ambiguous flight point", "Matches: " + strings.Join(names, ", ") + ". Use a fuller name."
	}
	if v == nil || v.From == nil || v.To == nil {
		return "Flight route", resp.Reason
	}
	main := fmt.Sprintf("Flight route from %s to %s: %d leg(s)", v.From.Name, v.To.Name, len(v.Legs))
	bits := []string{}
	for i, leg := range v.Legs {
		bits = append(bits, fmt.Sprintf("leg %d: path %d (%d path points, cost %d currency)", i+1, leg.PathID, leg.NodeCount, derefI64(leg.Cost)))
	}
	body := strings.Join(bits, "; ") + ". No flight time is recorded in the client tables; Cost is currency, not time."
	body += gapNote(v)
	return main, body
}

func rareHeadline(resp Response) (string, string) {
	v := resp.View
	switch resp.Status {
	case "clarify":
		if resp.Reason == "rare_zone_required" {
			return "Which zone?", "Name a zone for rare mobs (for example, 'rare mobs in Duskwood')."
		}
		if resp.Reason == "area_level_out_of_range" {
			return "Level out of range", "The level band must be within 1–60."
		}
		return "Rare layer unavailable", "The curated rare annotation is not available in this build. Reason: " + resp.Reason + "."
	case "not_found":
		return "No matching zone", fmt.Sprintf("No area matches %q in this build.", resp.Query)
	case "ambiguous":
		return "Ambiguous zone", "The zone name matches more than one area. Use a zone ID."
	}
	if v == nil {
		return "Rare NPCs", resp.Reason
	}
	zoneName := "this zone"
	if v.Zone != nil && v.Zone.Name != "" {
		zoneName = v.Zone.Name
	}
	listed, drawn, noSpawn := 0, 0, 0
	if v.Listed != nil {
		listed = *v.Listed
	}
	if v.Drawn != nil {
		drawn = *v.Drawn
	}
	if v.NoSpawn != nil {
		noSpawn = *v.NoSpawn
	}
	main := fmt.Sprintf("%d listed rare NPCs in %s", listed, zoneName)
	body := fmt.Sprintf("%d drawn / %d no-spawn. Source: %s ForeverDB rarenpc annotation", drawn, noSpawn, v.RareSrc)
	if v.RareCommit != "" {
		body += " commit " + shortCommit(v.RareCommit)
	}
	body += " — a count of the annotation, not client data and not a claim that no rares exist."
	if v.Note != "" {
		body += " " + v.Note + "."
	}
	return main, body
}

func dungeonHeadline(resp Response) (string, string) {
	switch resp.Status {
	case "ambiguous":
		names := make([]string, 0, len(resp.Candidates))
		for _, c := range resp.Candidates {
			names = append(names, fmt.Sprintf("%s (#%d)", c.Name, c.ID))
		}
		return "Ambiguous dungeon", "Matches: " + strings.Join(names, ", ") + ". Use a dungeon ID."
	case "not_found":
		return "No such dungeon", fmt.Sprintf("No dungeon matches %q in the client tables.", resp.Query)
	case "clarify":
		return "Dungeon layer unavailable", "The dungeon layer is not available in this build. Reason: " + resp.Reason + "."
	}
	name := ""
	if resp.Entity != nil && resp.Entity.Name != "" {
		name = resp.Entity.Name
	}
	val := func(k string) string {
		if v, ok := resp.Fields[k]; ok && v != nil {
			return fmt.Sprintf("%v", v)
		}
		return "not recorded"
	}
	minL := val("min_level")
	maxL := val("max_level_suggestion")
	main := fmt.Sprintf("%s: level %s–%s", name, minL, maxL)
	body := fmt.Sprintf("Recommended levels %s–%s; group size up to %s.", minL, maxL, val("max_players"))
	if len(resp.Missing) > 0 {
		body += " Not present in this build: " + strings.Join(resp.Missing, ", ") + "."
	}
	return main, body
}

func itemSetHeadline(resp Response) (string, string) {
	switch resp.Status {
	case "ambiguous":
		names := make([]string, 0, len(resp.Candidates))
		for i, c := range resp.Candidates {
			if i >= 6 {
				break
			}
			names = append(names, c.Name)
		}
		return "Ambiguous item set", "Matches: " + strings.Join(names, ", ") + ". Use the numeric set ID."
	case "not_found":
		return "No such item set", fmt.Sprintf("No item set matches %q in this build.", resp.Query)
	case "clarify":
		return "Item-set layer unavailable", "The item-set layer is not available in this build. Reason: " + resp.Reason + "."
	}
	name := ""
	if resp.Entity != nil {
		name = resp.Entity.Name
	}
	var members, bonuses int
	if m, ok := resp.Fields["members"].([]any); ok {
		members = len(m)
	}
	if b, ok := resp.Fields["bonuses"].([]any); ok {
		bonuses = len(b)
	}
	main := fmt.Sprintf("Item set: %s", name)
	body := fmt.Sprintf("%d member(s), %d bonus tier(s) recorded.", members, bonuses)
	if len(resp.Missing) > 0 {
		body += " Not present in this build: " + strings.Join(resp.Missing, ", ") + "."
	}
	return main, body
}

func diffHeadline(resp Response) (string, string) {
	return "Build diff", "The build-to-build diff is reported on /diff; no diff rows are generated in the ask answer."
}

func itemSourcesHeadline(resp Response) (string, string) {
	if resp.Status == "not_found" {
		return "No such item", fmt.Sprintf("No item matches %q.", resp.Query)
	}
	if resp.Status == "ambiguous" {
		return "Ambiguous item", "More than one item matches; use the numeric item ID."
	}
	itemName := "this item"
	if resp.Entity != nil && resp.Entity.Name != "" {
		itemName = resp.Entity.Name
	}
	v := resp.View
	designed, recorded := 0, 0
	if d, ok := mapSliceLen(resp.Fields["designed_count"]); ok {
		designed = d
	}
	if r, ok := mapSliceLen(resp.Fields["recorded_rows"]); ok {
		recorded = r
	}
	droppedBy, soldBy := 0, 0
	if n, ok := mapSliceLen(resp.Fields["dropped_by_count"]); ok {
		droppedBy = n
	}
	if n, ok := mapSliceLen(resp.Fields["sold_by_count"]); ok {
		soldBy = n
	}
	dropWording := strings.Contains(strings.ToLower(resp.Query), "drop")
	crafted := int(fieldInt64(resp.Fields, "crafted_by_total"))
	craftFocus, _ := resp.Fields["craft_focus"].(bool)
	if craftFocus {
		return itemCraftHeadline(resp, itemName, crafted, soldBy, droppedBy)
	}

	if v != nil && v.Availability == "empty" {
		main := fmt.Sprintf("Drop sources for %s: %d designed, %d recorded", itemName, designed, recorded)
		body := fmt.Sprintf("No drop source recorded for %s in this build; this is not a claim that the item does not drop.", itemName)
		if soldBy > 0 {
			id := int64(0)
			if resp.Entity != nil {
				id = resp.Entity.ID
			}
			main = fmt.Sprintf("No drop source recorded for %s; %d vendors sell it", itemName, soldBy)
			body += fmt.Sprintf(" %d vendor NPC(s) sell %s per the held vendor layers (annot:foreverfraddons item_source.sold_by + world:eglink vendor stock); ask 'who sells item %d?' for the list.", soldBy, itemName, id)
		}
		if crafted > 0 {
			attr := exStr(resp.Fields["crafted_by_attribution"])
			if attr == "" {
				attr = oracle2.ForeverFraddonsAttribution
			}
			itemID := int64(0)
			if resp.Entity != nil {
				itemID = resp.Entity.ID
			}
			body += fmt.Sprintf(" Also craftable: %d crafting recipe(s) per annot:foreverfraddons item_source.crafted_by (%s); ask 'how do I craft item %d?' for the recipe.", crafted, attr, itemID)
		}
		body += gapNote(v)
		return main, body
	}

	var main string
	if dropWording {
		if droppedBy > 0 {
			main = fmt.Sprintf("Drop sources for %s: %d drop NPCs (%d designed, %d recorded)", itemName, droppedBy, designed, recorded)
		} else {
			main = fmt.Sprintf("Drop sources for %s: %d designed, %d recorded", itemName, designed, recorded)
		}
	} else {
		main = fmt.Sprintf("Sources for %s: %d drop NPCs, %d vendors; %d designed, %d recorded", itemName, droppedBy, soldBy, designed, recorded)
		if crafted > 0 {
			main += fmt.Sprintf("; %d crafting recipe(s)", crafted)
		}
	}

	parts := make([]string, 0, 4)
	if droppedBy > 0 {
		shown := droppedBySampleCap
		if droppedBy < shown {
			shown = droppedBy
		}
		dropLine := fmt.Sprintf("%d loot-drop NPC(s) recorded in the annot:foreverfraddons community loot table (source: %s)", droppedBy, oracle2.ForeverFraddonsAttribution)
		if sample := dropSampleText(v, droppedByBodySampleCap); sample != "" {
			dropLine += fmt.Sprintf("; sample: %s (%d of %d shown; chance is per 10,000 loot-table entries, 0 = rate unknown)", sample, droppedByBodySampleCap, droppedBy)
		} else {
			dropLine += fmt.Sprintf("; sample available in the view (%d of %d shown)", shown, droppedBy)
		}
		dropLine += ". Community loot-table data: a positive chance_per_10000 is a recorded table value, not an observed drop rate, and chance 0 is labeled rate unknown (never a zero percent)."
		parts = append(parts, dropLine)
	}
	if soldBy > 0 {
		parts = append(parts, fmt.Sprintf("%d vendor NPC(s) sell it per the held vendor layers (annot:foreverfraddons item_source.sold_by + world:eglink vendor stock).", soldBy))
	}
	if crafted > 0 {
		attr := exStr(resp.Fields["crafted_by_attribution"])
		if attr == "" {
			attr = oracle2.ForeverFraddonsAttribution
		}
		itemID := int64(0)
		if resp.Entity != nil {
			itemID = resp.Entity.ID
		}
		parts = append(parts, fmt.Sprintf("Also craftable: %d crafting recipe(s) per annot:foreverfraddons item_source.crafted_by (%s); ask 'how do I craft item %d?' for the recipe.", crafted, attr, itemID))
	}
	parts = append(parts, fmt.Sprintf("%s: %d designed drop source(s), %d recorded sample row(s).", itemName, designed, recorded))
	body := strings.Join(parts, " ")
	if v != nil && v.Truncated {
		body += fmt.Sprintf(" Showing first %d rows of %d.", len(v.Rows), derefIntPtr(v.TotalMatch))
	}
	body += gapNote(v)
	return main, body
}

// fieldInt64 reads an integer field from a response fields map.
func fieldInt64(fields map[string]any, key string) int64 {
	if fields == nil {
		return 0
	}
	if v, ok := exInt64(fields[key]); ok {
		return v
	}
	return 0
}

// craftedByRowsFromFields returns the resolved crafted_by recipe rows from the
// item.sources response fields (Go slice in-process, []any after JSON).
func craftedByRowsFromFields(fields map[string]any) []map[string]any {
	if fields == nil {
		return nil
	}
	switch rows := fields["crafted_by"].(type) {
	case []map[string]any:
		return rows
	case []any:
		out := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			if m, ok := r.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

// nestedCraftedRows normalizes a nested crafted_by list ([]map[string]any or
// []any) for trainer_npcs / recipe_items / reagents.
func nestedCraftedRows(v any) []map[string]any {
	switch rows := v.(type) {
	case []map[string]any:
		return rows
	case []any:
		out := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			if m, ok := r.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

// itemCraftHeadline renders the deterministic crafting-answer main/body from
// the same fields.crafted_by projection the API returns.
func itemCraftHeadline(resp Response, itemName string, crafted, soldBy, droppedBy int) (string, string) {
	itemID := int64(0)
	if resp.Entity != nil {
		itemID = resp.Entity.ID
	}
	if crafted == 0 {
		main := fmt.Sprintf("No held crafting recipe for %s", itemName)
		body := fmt.Sprintf("No crafting recipe is recorded for %s in the held recipe layer (annot:foreverfraddons item_source.crafted_by); this is not a claim it cannot be crafted in game.", itemName)
		if soldBy > 0 {
			body += fmt.Sprintf(" %d vendor NPC(s) sell it; ask 'who sells item %d?' for the list.", soldBy, itemID)
		}
		if droppedBy > 0 {
			body += fmt.Sprintf(" %d loot-drop NPC(s) are recorded; ask 'what drops item %d?' for the sample.", droppedBy, itemID)
		}
		body += gapNote(resp.View)
		return main, body
	}
	rows := craftedByRowsFromFields(resp.Fields)
	lines := make([]string, 0, len(rows))
	firstSummary := ""
	for i, row := range rows {
		spellName := exStr(row["recipe_spell_name"])
		spellID := fieldInt64(row, "recipe_spell_id")
		skillName := exStr(row["skill_line_name"])
		if skillName == "" {
			skillName = fmt.Sprintf("SkillLine #%d", fieldInt64(row, "skill_line"))
		}
		req := fieldInt64(row, "learnable_skill")
		src := exStr(row["learnable_skill_source"])
		line := fmt.Sprintf("Recipe [%s] (#%d): %s, required skill %d (learnable skill source: %s).", spellName, spellID, skillName, req, src)
		var trainers []string
		for _, t := range nestedCraftedRows(row["trainer_npcs"]) {
			trainers = append(trainers, fmt.Sprintf("%s (#%d)", exStr(t["name"]), fieldInt64(t, "npc_id")))
		}
		if len(trainers) > 0 {
			line += " Trainers: " + strings.Join(trainers, "; ") + "."
		}
		var recipeItems []string
		for _, it := range nestedCraftedRows(row["recipe_items"]) {
			recipeItems = append(recipeItems, fmt.Sprintf("[%s] (#%d)", exStr(it["name"]), fieldInt64(it, "item_id")))
		}
		if len(recipeItems) > 0 {
			line += " Recipe book: " + strings.Join(recipeItems, ", ") + "."
		}
		var reagents []string
		for _, rg := range nestedCraftedRows(row["reagents"]) {
			reagents = append(reagents, fmt.Sprintf("%d × %s (#%d)", fieldInt64(rg, "count"), exStr(rg["name"]), fieldInt64(rg, "item_id")))
		}
		if len(reagents) > 0 {
			line += " Reagents: " + strings.Join(reagents, ", ") + "."
		} else {
			line += " Reagents: none recorded."
		}
		lines = append(lines, line)
		if i == 0 {
			firstSummary = fmt.Sprintf("%s, required skill %d", skillName, req)
		}
	}
	var main string
	if len(rows) == 1 {
		main = fmt.Sprintf("Crafting recipe for %s: %s", itemName, firstSummary)
	} else {
		main = fmt.Sprintf("Crafting recipes for %s: %d recipes (%s)", itemName, len(rows), firstSummary)
	}
	attr := exStr(resp.Fields["crafted_by_attribution"])
	if attr == "" {
		attr = oracle2.ForeverFraddonsAttribution
	}
	body := strings.Join(lines, " ")
	body += fmt.Sprintf(" Recipe/reagent data: annot:foreverfraddons (source: %s; %s).", exStr(resp.Fields["crafted_by_source"]), attr)
	if skillSrc := exStr(resp.Fields["crafted_by_skill_line_name_source"]); skillSrc != "" {
		body += " Skill-line names: " + skillSrc + "."
	}
	if soldBy > 0 {
		body += fmt.Sprintf(" %d vendor NPC(s) also sell it.", soldBy)
	}
	if droppedBy > 0 {
		body += fmt.Sprintf(" %d loot-drop NPC(s) also record it.", droppedBy)
	}
	return main, body
}

// dropSampleText formats the view's dropped_by sample rows deterministically
// for the answer body: "Name (#id) — 12.5% / rate unknown".
func dropSampleText(v *ViewPayload, limit int) string {
	if v == nil || limit <= 0 {
		return ""
	}
	out := make([]string, 0, limit)
	for i, r := range v.DroppedBy {
		if i >= limit {
			break
		}
		name := fmt.Sprintf("%v", r["name"])
		id := ""
		if n, ok := exInt64(r["npc_id"]); ok {
			id = fmt.Sprintf("#%d", n)
		}
		chance := exStr(r["chance_text"])
		if chance == "" {
			if raw, ok := exInt64(r["chance_per_10000"]); ok {
				chance = oracle2.DropChanceText(raw)
			}
		}
		out = append(out, fmt.Sprintf("%s (%s) — %s", name, id, chance))
	}
	return strings.Join(out, ", ")
}

func vendorsHeadline(resp Response) (string, string) {
	switch resp.Status {
	case "not_found":
		return "No such item", fmt.Sprintf("No item matches %q.", resp.Query)
	case "ambiguous":
		return "Ambiguous item", "More than one item matches; use the numeric item ID."
	case "clarify":
		return "Vendor layer unavailable", "The vendor layers (annot:foreverfraddons item_source.sold_by + world:eglink vendor stock) are not available in this server configuration. Reason: " + resp.Reason + "."
	}
	itemName := "this item"
	if resp.Entity != nil && resp.Entity.Name != "" {
		itemName = resp.Entity.Name
	}
	count := 0
	if n, ok := mapSliceLen(resp.Fields["sold_by_count"]); ok {
		count = n
	}
	inSoldBy, egObserved := 0, 0
	if n, ok := mapSliceLen(resp.Fields["in_sold_by_count"]); ok {
		inSoldBy = n
	}
	if n, ok := mapSliceLen(resp.Fields["eg_observed_count"]); ok {
		egObserved = n
	}
	buy := "not recorded"
	if resp.Fields != nil {
		if bp, ok := resp.Fields["buy_price"]; ok && bp != nil {
			buy = fmt.Sprintf("%v", bp)
		}
	}
	if count == 0 {
		return fmt.Sprintf("No recorded vendor for %s", itemName),
			fmt.Sprintf("0 vendors recorded in the held vendor layers (annot:foreverfraddons item_source.sold_by + world:eglink vendor stock) for %s; client ItemSparse BuyPrice is %s.", itemName, buy)
	}
	names := []string{}
	if v := resp.View; v != nil {
		for i, r := range v.Rows {
			if i >= 6 {
				break
			}
			nm := fmt.Sprintf("%v", r["name"])
			id := fmt.Sprintf("%v", r["npc_id"])
			names = append(names, fmt.Sprintf("%s (#%s)", nm, id))
		}
	}
	sources := make([]string, 0, 2)
	if inSoldBy > 0 {
		sources = append(sources, fmt.Sprintf("annot:foreverfraddons item_source.sold_by (%d NPCs; %s)", inSoldBy, oracle2.ForeverFraddonsAttribution))
	}
	if egObserved > 0 {
		sources = append(sources, fmt.Sprintf("world:eglink observed vendor stock (%d NPCs; %s)", egObserved, oracle2.EGLinkAttribution))
	}
	main := fmt.Sprintf("%d vendors sell %s", count, itemName)
	body := fmt.Sprintf("Sold by %s. Sources: %s. Client ItemSparse BuyPrice %s. Held vendor rows are recorded layers, not a complete in-game census of vendors.",
		strings.Join(names, ", "), strings.Join(sources, " + "), buy)
	return main, body
}

// trainerItemSources reads the client item-taught learn source rows from the
// trainers.taught_by fields (tolerant of in-process and round-tripped shapes).
func trainerItemSources(fields map[string]any) (names []string, ids []int64) {
	if fields == nil {
		return nil, nil
	}
	rows := make([]map[string]any, 0)
	switch v := fields["learned_from_items"].(type) {
	case []map[string]any:
		rows = append(rows, v...)
	case []any:
		for _, el := range v {
			if m, ok := el.(map[string]any); ok {
				rows = append(rows, m)
			}
		}
	}
	for _, m := range rows {
		var id int64
		switch v := m["item_id"].(type) {
		case int64:
			id = v
		case int:
			id = int64(v)
		case float64:
			id = int64(v)
		}
		nm := ""
		if s, ok := m["name"].(string); ok && s != "" {
			nm = s
		} else if s, ok := m["item_name"].(string); ok && s != "" {
			nm = s
		}
		if nm == "" && id <= 0 {
			continue
		}
		if nm == "" {
			nm = fmt.Sprintf("Item %d", id)
		}
		names = append(names, nm)
		ids = append(ids, id)
	}
	return names, ids
}

// trainerRecipeBookSources reads held recipe-book learn source rows from the
// trainers.taught_by fields (tolerant of in-process and round-tripped shapes).
func trainerRecipeBookSources(fields map[string]any) (names []string, ids []int64) {
	if fields == nil {
		return nil, nil
	}
	for _, m := range fieldRowList(fields["recipe_book_items"]) {
		var id int64
		switch v := m["item_id"].(type) {
		case int64:
			id = v
		case int:
			id = int64(v)
		case float64:
			id = int64(v)
		}
		nm := ""
		if s, ok := m["name"].(string); ok && s != "" {
			nm = s
		} else if s, ok := m["item_name"].(string); ok && s != "" {
			nm = s
		}
		if nm == "" && id <= 0 {
			continue
		}
		if nm == "" {
			nm = fmt.Sprintf("Item %d", id)
		}
		names = append(names, nm)
		ids = append(ids, id)
	}
	return names, ids
}

func trainersHeadline(resp Response) (string, string) {
	spellName := "this spell"
	if resp.Entity != nil && resp.Entity.Name != "" {
		spellName = resp.Entity.Name
	}
	switch resp.Status {
	case "not_found":
		if resp.Reason == "trainer_not_found" && resp.Entity != nil {
			main := fmt.Sprintf("No trainers or item learn sources held for %s", resp.Entity.Name)
			body := fmt.Sprintf("Spell #%d exists, but the synthesized trainer relation has no trainer rows and no source-backed client item-taught learn source is held for it.", resp.Entity.ID)
			return main, body
		}
		return "No such spell", fmt.Sprintf("No spell matches %q.", resp.Query)
	case "ambiguous":
		return "Ambiguous spell", "More than one spell matches; use the spell ID or rank."
	case "clarify":
		return "Trainer layer unavailable", "The trainer layer is not available in this server configuration. Reason: " + resp.Reason + "."
	}
	count := 0
	if n, ok := mapSliceLen(resp.Fields["recorded_count"]); ok {
		count = n
	}
	itemNames, itemIDs := trainerItemSources(resp.Fields)
	itemLabels := make([]string, 0, len(itemNames))
	for i, nm := range itemNames {
		itemLabels = append(itemLabels, fmt.Sprintf("%s (item %d)", nm, itemIDs[i]))
	}
	recipeNames, recipeIDs := trainerRecipeBookSources(resp.Fields)
	recipeMainLabels := make([]string, 0, len(recipeNames))
	recipeLinkLabels := make([]string, 0, len(recipeNames))
	for i, nm := range recipeNames {
		recipeMainLabels = append(recipeMainLabels, fmt.Sprintf("%s (item %d)", nm, recipeIDs[i]))
		recipeLinkLabels = append(recipeLinkLabels, fmt.Sprintf("%s (item %d, /items/%d)", nm, recipeIDs[i], recipeIDs[i]))
	}
	exactLayer := trainerSynthString(resp.Fields, "exact_layer")
	exactBuild := trainerSynthString(resp.Fields, "exact_build")
	exactCount := trainerSynthInt(resp.Fields, "per_npc_recorded_count")
	attribution := trainerSynthString(resp.Fields, "attribution")
	observed := trainerSynthInt(resp.Fields, "eg_observed_count")
	if observed == 0 {
		if n, ok := mapSliceLen(resp.Fields["eg_observed_count"]); ok {
			observed = n
		}
	}

	examples := []string{}
	if v := resp.View; v != nil {
		for i, r := range v.Rows {
			if i >= 6 {
				break
			}
			ex := fmt.Sprintf("%v (#%v", r["name"], r["npc_id"])
			if zn, ok := r["zone_name"].(string); ok && strings.TrimSpace(zn) != "" {
				ex += ", " + strings.TrimSpace(zn)
			}
			ex += ")"
			examples = append(examples, ex)
		}
	}

	var main string
	switch {
	case len(itemLabels) > 0 && count > 0:
		main = fmt.Sprintf("%s teaches %s; %d trainers also teach it", itemLabels[0], spellName, count)
	case len(itemLabels) > 0:
		main = fmt.Sprintf("%s teaches %s (client item source, source-backed)", itemLabels[0], spellName)
	case count > 0:
		main = fmt.Sprintf("%d recorded trainers teach %s", count, spellName)
	case len(recipeMainLabels) > 0:
		main = fmt.Sprintf("%s teaches %s (recipe book, client ItemEffect-corroborated)", recipeMainLabels[0], spellName)
	default:
		main = fmt.Sprintf("No trainers or item learn sources held for %s", spellName)
	}

	parts := make([]string, 0, 5)
	if len(itemLabels) > 0 {
		parts = append(parts, "Source-backed client item learn source (client:ItemXItemEffect+ItemEffect TriggerType=6, build 1.60.1.71619): "+strings.Join(itemLabels, ", ")+".")
	}
	if len(recipeLinkLabels) > 0 {
		parts = append(parts, fmt.Sprintf("Held recipe-book item learn source (annot:foreverfraddons item.recipe_teaches, rule %s; %s; %s): %s.",
			oracle2.RecipeBookRule, oracle2.ForeverFraddonsAttribution, oracle2.RecipeBookCorroboration,
			strings.Join(recipeLinkLabels, ", ")))
	}
	if count > 0 {
		if exactCount == 0 {
			exactCount = count
		}
		layerDesc := fmt.Sprintf("%d recorded per-NPC trainer rows (layer %s", exactCount, exactLayer)
		if exactBuild != "" {
			layerDesc += ", build " + exactBuild
		}
		if attribution != "" {
			layerDesc += "; " + attribution
		}
		layerDesc += ")"
		if observed > 0 {
			layerDesc += fmt.Sprintf(" + %d corroborated by world:eglink observed rows (build 1.60.1.71542; world:eglink CC BY 4.0)", observed)
		}
		parts = append(parts, layerDesc+".")
		if len(examples) > 0 {
			parts = append(parts, "Examples: "+strings.Join(examples, ", ")+".")
		}
	} else if len(itemLabels) > 0 || len(recipeLinkLabels) > 0 {
		parts = append(parts, "No trainer rows held for this spell.")
	}
	body := strings.Join(parts, " ")
	return main, body
}

func trainerSynthField(fields map[string]any, key string) any {
	if fields == nil {
		return nil
	}
	if m, ok := fields["trainer_synthesis"].(map[string]any); ok {
		if v, ok := m[key]; ok {
			return v
		}
	}
	return fields[key]
}

func trainerSynthBool(fields map[string]any, key string) bool {
	switch v := trainerSynthField(fields, key).(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(v, "true")
	}
	return false
}

func trainerSynthString(fields map[string]any, key string) string {
	if s, ok := trainerSynthField(fields, key).(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func trainerSynthInt(fields map[string]any, key string) int {
	switch v := trainerSynthField(fields, key).(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func trainerDerivationCount(fields map[string]any, key string) int {
	if fields == nil {
		return 0
	}
	switch v := fields["trainer_derivations"].(type) {
	case map[string]int:
		return v[key]
	case map[string]any:
		switch n := v[key].(type) {
		case int:
			return n
		case int64:
			return int(n)
		case float64:
			return int(n)
		}
	}
	return 0
}

func reputationHeadline(resp Response) (string, string) {
	switch resp.Status {
	case "clarify":
		return "Which faction?", "Name a faction (by name or ID, for example 'Stormwind reputation' or 'faction 72') to see its reputation overview."
	case "not_found":
		return "No such faction", fmt.Sprintf("No faction matches %q in this build.", resp.Query)
	case "ambiguous":
		names := make([]string, 0, len(resp.Candidates))
		for i, c := range resp.Candidates {
			if i >= 5 {
				break
			}
			n := c.Name
			if n == "" {
				n = fmt.Sprintf("Faction #%d", c.ID)
			}
			names = append(names, n)
		}
		return "Which faction?", "Name a faction to see its reputation overview: " + strings.Join(names, ", ") + "."
	}
	name := "Faction"
	if resp.Entity != nil && resp.Entity.Name != "" {
		name = resp.Entity.Name
	}
	quests, markers, disagree := 0, 0, 0
	if n, ok := mapSliceLen(resp.Fields["rep_quest_count"]); ok {
		quests = n
	}
	if n, ok := mapSliceLen(resp.Fields["conflict_count"]); ok {
		markers = n
	}
	if n, ok := mapSliceLen(resp.Fields["amount_disagreement_count"]); ok {
		disagree = n
	} else if v := resp.View; v != nil && v.ConflictsTotal != nil {
		disagree = *v.ConflictsTotal
	}
	avail := "available"
	if v := resp.View; v != nil && v.Availability != "" {
		avail = v.Availability
	}
	main := fmt.Sprintf("%s: %d rep quests", name, quests)
	if markers > 0 || disagree > 0 {
		main = fmt.Sprintf("%s: %d rep quests (%d per-faction amount disagreements; %d ledger conflict markers)", name, quests, disagree, markers)
	}
	body := fmt.Sprintf("Served layer: world:questie (%s).", avail)
	if markers > 0 || disagree > 0 {
		if disagree > 0 {
			body += fmt.Sprintf(" %d quests carry a Polestar conflict marker; %d disagree on per-faction amounts for %s (listed in the per-faction conflict drawer; no layer silently preferred).", markers, disagree, name)
		} else {
			body += fmt.Sprintf(" %d quests carry a Polestar conflict marker; 0 disagree on per-faction amounts for %s (all per-faction amounts agree across wired layers).", markers, name)
		}
	} else if quests == 0 {
		body = fmt.Sprintf("No quest reputation rewards recorded for %s in world:questie (%s).", name, avail)
	} else {
		body += fmt.Sprintf(" All %d quest reward row(s) agree across wired layers.", quests)
	}
	if v := resp.View; v != nil {
		body += gapNote(v)
	}
	return main, body
}

func fallbackHeadline(resp Response) (string, string) {
	switch resp.Status {
	case "not_found":
		return "No match in this build", fmt.Sprintf("No record matched %q in this build.", resp.Query)
	case "ambiguous":
		return fmt.Sprintf("%d possible matches", len(resp.Candidates)), "Ambiguous name; see candidates."
	case "clarify":
		reason := resp.Reason
		if reason == "" {
			reason = "query_not_understood"
		}
		return "Clarification needed", "The query could not be answered as asked. Reason: " + reason + "."
	}
	return "Answer", "Deterministic answer."
}

func mapSliceLen(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	case []any:
		return len(x), true
	}
	return 0, false
}

func derefIntPtr(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func shortCommit(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

var _ = sort.Strings

func derefI64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
