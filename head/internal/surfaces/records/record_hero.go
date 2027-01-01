package records

import (
	"fmt"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/render"
)

// HeroFact is one label/value cell in the locked S3/S4 record hero fact grid.
type HeroFact struct {
	Label string
	Value string
	Links []LinkedEntity
}

// SummaryItem is one compact source-availability line in the item Sources card.
type SummaryItem struct {
	Label string
	Href  string
}

// QuestEndpointLine is one resolved giver/turn-in line in the quest Objective card.
type QuestEndpointLine struct {
	Prefix string
	Links  []LinkedEntity
}

func detailFieldByProp(fields []DetailField, prop string) (DetailField, bool) {
	for _, f := range fields {
		if f.Property == prop && f.Status == "present" {
			return f, true
		}
	}
	return DetailField{}, false
}

func heroFactFromField(label string, f DetailField) HeroFact {
	lbl := strings.TrimSpace(label)
	if lbl == "" {
		lbl = f.Label
	}
	return HeroFact{Label: lbl, Value: strings.TrimSpace(fieldVisibleText(f)), Links: f.Links}
}

func heroFactsFromSpecs(fields []DetailField, specs [][2]string) []HeroFact {
	out := make([]HeroFact, 0, len(specs))
	for _, spec := range specs {
		f, ok := detailFieldByProp(fields, spec[0])
		if !ok {
			continue
		}
		hf := heroFactFromField(spec[1], f)
		if hf.Value == "" && len(hf.Links) == 0 {
			continue
		}
		out = append(out, hf)
	}
	return out
}

// itemHeroFacts returns the locked S3 C item summary facts from held fields.
func itemHeroFacts(vm DetailViewModel) []HeroFact {
	return heroFactsFromSpecs(vm.Fields, [][2]string{
		{"inventory_type", "Slot"},
		{"item_level", "Item level"},
		{"required_level", "Required level"},
		{"buy_price", "Buy price"},
		{"sell_price", "Sell price"},
		{"allowable_class", "Allowed classes"},
	})
}

// spellHeroFacts mirrors the existing held spell quick-fact strip.
func spellHeroFacts(vm DetailViewModel) []HeroFact {
	out := make([]HeroFact, 0, 7)
	for _, f := range spellQuickFactFields(vm.Fields) {
		hf := heroFactFromField("", f)
		if hf.Value == "" && len(hf.Links) == 0 {
			continue
		}
		out = append(out, hf)
	}
	return out
}

// questHeroFacts returns Level / Minimum level / Side / Zone from held fields.
func questHeroFacts(vm DetailViewModel) []HeroFact {
	return heroFactsFromSpecs(vm.Fields, [][2]string{
		{"level", "Level"},
		{"min_level", "Minimum level"},
		{"side", "Side"},
		{"zone", "Zone"},
	})
}

func npcLevelText(vm DetailViewModel) string {
	if f, ok := detailFieldByProp(vm.Fields, "level"); ok {
		return strings.TrimSpace(fieldVisibleText(f))
	}
	return ""
}

func npcSubnameText(vm DetailViewModel) string {
	if f, ok := detailFieldByProp(vm.Fields, "subname"); ok {
		return strings.TrimSpace(fieldVisibleText(f))
	}
	return ""
}

func npcZoneLink(vm DetailViewModel) *LinkedEntity {
	if vm.Locations != nil && len(vm.Locations.Rows) > 0 && vm.Locations.Rows[0].ZoneHref != "" {
		r := vm.Locations.Rows[0]
		return &LinkedEntity{Href: r.ZoneHref, Name: r.ZoneName}
	}
	if f, ok := detailFieldByProp(vm.Fields, "zone"); ok && len(f.Links) > 0 {
		l := f.Links[0]
		return &l
	}
	return nil
}

func locationRowCoords(r LocationRowVM) string {
	x := strings.TrimSpace(r.XPct)
	y := strings.TrimSpace(r.YPct)
	if x == "" && y == "" {
		return ""
	}
	return strings.TrimPrefix(x, "+") + ", " + strings.TrimPrefix(y, "+")
}

func npcCoordsText(vm DetailViewModel) string {
	if vm.Locations != nil {
		for _, r := range vm.Locations.Rows {
			if c := locationRowCoords(r); c != "" {
				return c
			}
		}
	}
	return ""
}

func npcIsVendor(vm DetailViewModel) bool {
	if vm.NPCVendorStock != nil {
		return true
	}
	if vm.NPCServices != nil {
		for _, e := range vm.NPCServices.Entries {
			if strings.EqualFold(e.Code, "vendor") {
				return true
			}
		}
	}
	return false
}

func npcHeroSubline(vm DetailViewModel) string {
	sub := npcSubnameText(vm)
	if sub != "" {
		return sub + " · NPC #" + vm.ID
	}
	return "NPC #" + vm.ID
}

func npcHeroFacts(vm DetailViewModel) []HeroFact {
	var out []HeroFact
	if lvl := npcLevelText(vm); lvl != "" {
		out = append(out, HeroFact{Label: "Level", Value: lvl})
	}
	if sub := npcSubnameText(vm); sub != "" {
		out = append(out, HeroFact{Label: "Subname", Value: sub})
	} else if z := npcZoneLink(vm); z != nil && z.Name != "" {
		out = append(out, HeroFact{Label: "Zone", Value: z.Name})
	}
	if coords := npcCoordsText(vm); coords != "" {
		out = append(out, HeroFact{Label: "Coords", Value: coords})
	}
	if vm.NPCVendorStock != nil {
		out = append(out, HeroFact{Label: "Stock", Value: pluralCount(vm.NPCVendorStock.Total, "item", "items")})
	} else if vm.NPCLoot != nil {
		out = append(out, HeroFact{Label: "Loot rows", Value: pluralCount(vm.NPCLoot.Total, "item", "items")})
	}
	return out
}

func vendorPositionZone(vm DetailViewModel) *LinkedEntity {
	if vm.Vendor != nil && len(vm.Vendor.Positions) > 0 {
		l := vm.Vendor.Positions[0].ZoneLink
		if l.Href != "" || l.Name != "" {
			return &l
		}
	}
	return nil
}

func vendorPositionCoords(vm DetailViewModel) string {
	if vm.Vendor != nil && len(vm.Vendor.Positions) > 0 {
		return strings.TrimSpace(vm.Vendor.Positions[0].Coords)
	}
	return ""
}

func vendorHeroFacts(vm DetailViewModel) []HeroFact {
	var out []HeroFact
	if z := vendorPositionZone(vm); z != nil && z.Name != "" {
		out = append(out, HeroFact{Label: "Zone", Value: z.Name})
	}
	if c := vendorPositionCoords(vm); c != "" {
		out = append(out, HeroFact{Label: "Coords", Value: c})
	}
	if vm.Vendor != nil && vm.Vendor.StockTotal > 0 {
		out = append(out, HeroFact{Label: "Stock", Value: pluralCount(vm.Vendor.StockTotal, "item", "items")})
	}
	if f, ok := detailFieldByProp(vm.Fields, "last_seen"); ok {
		if v := strings.TrimSpace(fieldVisibleText(f)); v != "" {
			out = append(out, HeroFact{Label: "Last seen", Value: v})
		}
	}
	return out
}

// itemSourcesSummary lists the source blocks rendered below the item hero.
func itemSourcesSummary(vm DetailViewModel) []SummaryItem {
	var out []SummaryItem
	if vm.ItemDroppedBy != nil && len(vm.ItemDroppedBy.Rows) > 0 {
		out = append(out, SummaryItem{Label: "Dropped by " + pluralCount(vm.ItemDroppedBy.Total, "NPC source", "NPC sources"), Href: "#item-dropped-by"})
	}
	if vm.ItemSoldBy != nil && len(vm.ItemSoldBy.Rows) > 0 {
		out = append(out, SummaryItem{Label: "Sold by " + pluralCount(vm.ItemSoldBy.Total, "vendor source", "vendor sources"), Href: "#item-sold-by"})
	}
	if vm.ItemCraftedBy != nil && len(vm.ItemCraftedBy.Recipes) > 0 {
		out = append(out, SummaryItem{Label: "Crafted by " + pluralCount(vm.ItemCraftedBy.Total, "recipe", "recipes"), Href: "#item-crafted-by"})
	}
	if vm.ItemTeaches != nil && len(vm.ItemTeaches.Spells) > 0 {
		out = append(out, SummaryItem{Label: "Teaches " + pluralCount(vm.ItemTeaches.Total, "spell", "spells"), Href: "#item-teaches"})
	}
	if vm.ItemSources != nil && len(vm.ItemSources.Rows) > 0 {
		out = append(out, SummaryItem{Label: pluralCount(vm.ItemSources.Total, "item-source row", "item-source rows") + " recorded", Href: "#item-sources"})
	}
	if vm.ItemSources != nil && len(vm.ItemSources.QuestRewards) > 0 {
		out = append(out, SummaryItem{Label: "Reward from " + pluralCount(len(vm.ItemSources.QuestRewards), "quest", "quests"), Href: "#item-sources"})
	}
	if vm.ItemSourceMap != nil && len(vm.ItemSourceMap.Maps) > 0 {
		out = append(out, SummaryItem{Label: "Source positions map", Href: "#item-source-map"})
	}
	return out
}

// questEndpointLines combines giver and finisher when they are the same set
// and keeps separate lines when they differ.
func questEndpointLines(fields []DetailField) []QuestEndpointLine {
	var givers, finishers []LinkedEntity
	for _, f := range fields {
		switch f.Property {
		case "givers":
			if f.Status == "present" {
				givers = f.Links
			}
		case "finishers":
			if f.Status == "present" {
				finishers = f.Links
			}
		}
	}
	sameSet := func(a, b []LinkedEntity) bool {
		if len(a) == 0 || len(a) != len(b) {
			return false
		}
		seen := make(map[string]int, len(a))
		for _, l := range a {
			seen[l.Href+"|"+l.Name]++
		}
		for _, l := range b {
			k := l.Href + "|" + l.Name
			if seen[k] == 0 {
				return false
			}
			seen[k]--
		}
		return true
	}
	var out []QuestEndpointLine
	switch {
	case len(givers) > 0 && len(finishers) > 0 && sameSet(givers, finishers):
		out = append(out, QuestEndpointLine{Prefix: "Given by and turned in to", Links: givers})
	case len(givers) == 0 && len(finishers) == 0:
		return nil
	default:
		if len(givers) > 0 {
			out = append(out, QuestEndpointLine{Prefix: "Given by", Links: givers})
		}
		if len(finishers) > 0 {
			out = append(out, QuestEndpointLine{Prefix: "Turn in to", Links: finishers})
		}
	}
	return out
}

// itemAllowableCleanLabel is the human label shown for the item class mask.
// The raw "(client mask)" wording lives inside the Fields provenance drawer.
const itemAllowableCleanLabel = "Allowed classes"

// itemAllowableCleanText strips the "(client mask)" jargon suffix from the
// human display value while keeping the raw mask in provenance rows.
func itemAllowableCleanText(text string) string {
	return strings.TrimSuffix(strings.TrimSpace(text), " (client mask)")
}

func recQualityStyle(q int) string {
	return fmt.Sprintf("color: %s;", render.QualityColor(q))
}

// recSpellHeroClass maps a spell hero line to the locked tooltip grammar.
func recSpellHeroClass(line SpellHeroLine) string {
	switch line.Property {
	case "description":
		return "rec-tt-desc"
	case "aura_description":
		return "rec-tt-aura"
	default:
		return "rec-tt-sub"
	}
}

func recordSubnavLabel(kind, id string) string {
	switch kind {
	case "item":
		return "Item #" + id
	case "spell":
		return "Spell #" + id
	case "quest":
		return "Quest #" + id
	}
	return fmt.Sprintf("#%s", id)
}

// recNPCSplitClass marks the NPC/vendor split as single-column when only one
// of Location / Loot-Sells is present.
func recNPCSplitClass(vm DetailViewModel) string {
	hasLoc := vm.Locations != nil
	hasMain := vm.NPCLoot != nil || vm.NPCVendorStock != nil
	if !(hasLoc && hasMain) {
		return " rec-split-single"
	}
	return ""
}

// recVendorSplitClass marks the vendor split single-column when only one card exists.
func recVendorSplitClass(v VendorExtrasVM) string {
	hasLoc := len(v.Positions) > 0 || v.NPCPageLink != nil
	hasStock := v.StockTotal > 0 || len(v.Stock) > 0
	if !(hasLoc && hasStock) {
		return " rec-split-single"
	}
	return ""
}

// bareTrainerCoords strips the percent suffixes for the visible coord-txt span.
func bareTrainerCoords(raw string) string {
	out := strings.ReplaceAll(raw, "%", "")
	out = strings.Join(strings.Fields(out), " ")
	return out
}

// locationNoteText builds the plain-language Location source details sentence.
func locationNoteText(sec LocationsSectionVM) string {
	layer := "held layer"
	if k := uniformLocationLayerString(sec.Rows); k != "" {
		layer = k
	}
	b := strings.TrimSpace(sec.Build)
	out := "Source layer " + layer
	if b != "" {
		out += ", build " + b
	}
	n := len(sec.Rows)
	noun := "position"
	if n != 1 {
		noun = "positions"
	}
	return fmt.Sprintf("%s. %d recorded %s.", out, n, noun)
}
