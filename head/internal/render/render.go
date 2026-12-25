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
	"Blizzard Entertainment, Inc. in the U.S. and/or other countries."

// PageMeta carries page-level chrome metadata for Shell.
type PageMeta struct {
	Title          string
	FullTitle      bool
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

// NavItem represents a single link in the primary navigation bar.
type NavItem struct {
	Label     string
	Href      string
	Secondary bool
}

// NavLinks returns the canonical primary navigation links in display order.
func NavLinks() []NavItem {
	return []NavItem{
		{Label: "Quests", Href: "/quests"},
		{Label: "Spells", Href: "/spells"},
		{Label: "Items", Href: "/items"},
		{Label: "NPCs", Href: "/npcs"},
		{Label: "Objects", Href: "/objects"},
		{Label: "Zones", Href: "/zones"},
		{Label: "Dungeons", Href: "/dungeons"},
		{Label: "Sets", Href: "/item-sets"},
		{Label: "Reputation", Href: "/reputation"},
		{Label: "Vendors", Href: "/vendors"},
		{Label: "Trainers", Href: "/trainers"},
		{Label: "Coverage", Href: "/coverage"},
		{Label: "Diff", Href: "/diff"},
		{Label: "Data releases", Href: "/data-releases"},
		{Label: "Ask", Href: "/ask"},
		{Label: "Corrections", Href: "/corrections"},
		{Label: "Embed", Href: "/embed", Secondary: true},
		{Label: "API", Href: "/api/v1/openapi.json", Secondary: true},
	}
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

// DecodeClientText splits WoW client text on $b / $B line-break tokens.
func DecodeClientText(s string) []string {
	s = strings.ReplaceAll(s, "$B", "$b")
	return strings.Split(s, "$b")
}
