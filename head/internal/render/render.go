package render

import (
	"fmt"
	"strconv"
	"strings"
)

// FooterDisclaimer is the canonical non-affiliation disclaimer rendered in the site footer.
const FooterDisclaimer = "Notthott is an independent fan project. Not affiliated with, endorsed by, " +
	"or sponsored by Blizzard Entertainment, Inc. World of Warcraft and " +
	"Blizzard Entertainment are trademarks or registered trademarks of " +
	"Blizzard Entertainment, Inc."

// DefaultMetaDescription is the fallback share/search description when a page
// supplies no specific summary.
const DefaultMetaDescription = "WoW: Forever reference — items, spells, quests, NPCs, dungeons, and maps from the pinned client build."

// PageMeta carries page-level chrome metadata for Shell.
type PageMeta struct {
	Title          string
	FullTitle      bool
	Description    string
	Build          string
	StatementCount int64
}

func (m PageMeta) DocumentTitle() string {
	if m.FullTitle {
		return m.Title
	}
	if m.Title == "" {
		return "Notthott"
	}
	return m.Title + " — Notthott"
}

// MetaDescription returns the trimmed custom description or DefaultMetaDescription.
func (m PageMeta) MetaDescription() string {
	if desc := strings.TrimSpace(m.Description); desc != "" {
		return desc
	}
	return DefaultMetaDescription
}

// NavItem represents a single link in the primary navigation bar.
type NavItem struct {
	Label     string
	Href      string
	Secondary bool
}

// NavLinks returns the canonical local primary navigation links in the exact
// document order their <a> elements appear inside Shell's <nav> (top-bar links
// and dropdown menu rows). Where two rows share an href (e.g. Factions and
// Reputation both pointing to the /reputation hub), the last rendered label
// wins — matching how DOM nav-link consumers index links by href.
func NavLinks() []NavItem {
	var ordered []NavItem
	ordered = append(ordered, NavItem{Label: "Search", Href: "/search"})
	for _, c := range ClassNavItems() {
		ordered = append(ordered, NavItem{Label: c.Name, Href: c.Href})
	}
	ordered = append(ordered, NavItem{Label: "What's new", Href: "/whats-new"})
	for _, g := range HeaderDatabaseGroups() {
		for _, l := range g.Links {
			ordered = append(ordered, NavItem{Label: l.Label, Href: l.Href})
		}
	}
	for _, l := range DataAPILinks() {
		if !l.External {
			ordered = append(ordered, NavItem{Label: l.Label, Href: l.Href})
		}
	}
	var out []NavItem
	idxByHref := map[string]int{}
	for _, it := range ordered {
		if i, ok := idxByHref[it.Href]; ok {
			out[i].Label = it.Label
			continue
		}
		idxByHref[it.Href] = len(out)
		out = append(out, it)
	}
	return out
}

// FormatInt formats a non-negative integer with thousands separators (e.g. 27,165).
func FormatInt(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
	}
	for i := rem; i < len(s); i += 3 {
		if len(out) > 0 {
			out = append(out, ',')
		}
		out = append(out, s[i:i+3]...)
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

// BracketName formats a linked record name in the house [Name] in-game style.
func BracketName(name string) string {
	return fmt.Sprintf("[%s]", name)
}

// QualityColor returns the WCAG AA-safe hex color for a WoW item quality ID.
func QualityColor(qualityID int) string {
	switch qualityID {
	case 0:
		return "#9d9d9d"
	case 1:
		return "#ffffff"
	case 2:
		return "#1eff00"
	case 3:
		return "#3d8fe8"
	case 4:
		return "#b06ae8"
	case 5:
		return "#ff8000"
	default:
		return "#e8e9ec"
	}
}

// DecodeClientText splits WoW client text on $b / $B and newline line-break tokens.
func DecodeClientText(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "$B", "$b")
	s = strings.ReplaceAll(s, "$b", "\n")
	return strings.Split(s, "\n")
}

var qualityNames = map[int]string{
	0: "Poor",
	1: "Common",
	2: "Uncommon",
	3: "Rare",
	4: "Epic",
	5: "Legendary",
}

// DecodeQuality returns the human-readable quality name or "Quality N".
func DecodeQuality(id int) string {
	if name, ok := qualityNames[id]; ok {
		return name
	}
	return fmt.Sprintf("Quality %d", id)
}

var itemClassNames = map[int]string{
	0: "Consumable",
	1: "Container",
	2: "Weapon",
	3: "Gem",
	4: "Armor",
	5: "Reagent",
	6: "Projectile",
	7: "Trade Goods",
	8: "Recipe",
}

// DecodeItemClass returns the human-readable item class name or "Class N".
func DecodeItemClass(id int) string {
	if name, ok := itemClassNames[id]; ok {
		return name
	}
	return fmt.Sprintf("Class %d", id)
}

var inventoryTypeNames = map[int]string{
	0:  "Non-equippable",
	1:  "Head",
	2:  "Neck",
	3:  "Shoulder",
	4:  "Shirt",
	5:  "Chest",
	6:  "Waist",
	7:  "Legs",
	8:  "Feet",
	9:  "Wrist",
	10: "Hands",
	11: "Finger",
	12: "Trinket",
	13: "One-Hand",
	14: "Shield",
	15: "Ranged",
	16: "Back",
	17: "Two-Hand",
	18: "Bag",
	19: "Tabard",
	20: "Robe",
	21: "Main Hand",
	22: "Off Hand",
	23: "Holdable",
	24: "Ammo",
	25: "Thrown",
}

// DecodeInventoryType returns the human-readable inventory slot name or "Slot N".
func DecodeInventoryType(id int) string {
	if name, ok := inventoryTypeNames[id]; ok {
		return name
	}
	return fmt.Sprintf("Slot %d", id)
}

var questSideNames = map[int]string{
	0: "Both factions",
	1: "Alliance",
	2: "Horde",
}

// DecodeQuestSide returns the human-readable quest side label and whether it is known.
func DecodeQuestSide(id int) (string, bool) {
	name, ok := questSideNames[id]
	return name, ok
}

// questInfoTypeNames maps client QuestInfo ids to their client InfoName_lang
// label. Source: wowf-1.60.1.71619.sqlite QuestInfo (ID 1 Elite, 21 Life,
// 41 PvP, 62 Raid, 81 Dungeon, 82 World Event, 83 Legendary). The oracle quest
// `type` property is a client QuestInfo id (world:polestar quest schema).
// Ids without a QuestInfo row (including 0, "no QuestInfo") are unknown and
// must be rendered honestly rather than given an invented name.
var questInfoTypeNames = map[int]string{
	1:  "Elite",
	21: "Life",
	41: "PvP",
	62: "Raid",
	81: "Dungeon",
	82: "World Event",
	83: "Legendary",
}

// DecodeQuestType returns the client QuestInfo label for a quest type id and
// whether the id is recorded in the client QuestInfo table.
func DecodeQuestType(id int) (string, bool) {
	name, ok := questInfoTypeNames[id]
	return name, ok
}

// FormatMoney formats a copper amount as "Xg Ys Zc".
func FormatMoney(copper int64) string {
	if copper <= 0 {
		return "0c"
	}
	g := copper / 10000
	s := (copper % 10000) / 100
	c := copper % 100
	var parts []string
	if g > 0 {
		parts = append(parts, fmt.Sprintf("%dg", g))
	}
	if s > 0 || (g > 0 && c > 0) {
		parts = append(parts, fmt.Sprintf("%ds", s))
	}
	if c > 0 || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%dc", c))
	}
	return strings.Join(parts, " ")
}
