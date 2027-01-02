package render

import "sort"

// Navigation information architecture organized by player intent rather than
// raw statement kind (owner directive 2026-12-27). DatabaseGroups is the single
// taxonomy source shared by the top-bar Database menu, the footer flat links,
// the home intent card grid, and the HTML/XML sitemaps.

// ClassNavItem is one playable class hub entry in the Classes dropdown.
// Icon is an inline colored SVG glyph (Glyph path key + class accent Color)
// rather than <img>, so text-first detail surfaces that assert zero <img>
// elements in SSR HTML are unaffected by shared chrome.
type ClassNavItem struct {
	Name  string
	Slug  string
	Href  string
	Glyph string
	Color string
}

// ClassNavItems returns the 9 playable Forever classes in canonical order.
// Hrefs are T4b class hub pages (/talents/{class}, all HTTP 200 measured on base).
// Colors are the WoW class accent palette (dark-theme legible variants).
func ClassNavItems() []ClassNavItem {
	return []ClassNavItem{
		{Name: "Warrior", Slug: "warrior", Href: "/talents/warrior", Glyph: "sword", Color: "#c69b6d"},
		{Name: "Paladin", Slug: "paladin", Href: "/talents/paladin", Glyph: "shield", Color: "#f48cba"},
		{Name: "Hunter", Slug: "hunter", Href: "/talents/hunter", Glyph: "bow", Color: "#aad372"},
		{Name: "Rogue", Slug: "rogue", Href: "/talents/rogue", Glyph: "daggers", Color: "#fff468"},
		{Name: "Priest", Slug: "priest", Href: "/talents/priest", Glyph: "sun", Color: "#f4e9d8"},
		{Name: "Shaman", Slug: "shaman", Href: "/talents/shaman", Glyph: "bolt", Color: "#4da3ff"},
		{Name: "Mage", Slug: "mage", Href: "/talents/mage", Glyph: "orb", Color: "#3fc7eb"},
		{Name: "Warlock", Slug: "warlock", Href: "/talents/warlock", Glyph: "skull", Color: "#a58bff"},
		{Name: "Druid", Slug: "druid", Href: "/talents/druid", Glyph: "leaf", Color: "#ff7c0a"},
	}
}

// SurfaceLink is a link to a surface in a menu, footer, home card or sitemap.
// CountKind optionally names the public.entities kind whose SQL row count is
// an exact count of the linked surface (used by home cards; empty = no count
// claimed because the surface count is derived or differs from entity count).
type SurfaceLink struct {
	Label     string
	Href      string
	Glyph     string
	External  bool
	CountKind string
}

// IntentGroup is one named group of player-intent surface links.
type IntentGroup struct {
	Key   string
	Title string
	Links []SurfaceLink
}

// DatabaseGroups returns the four player-intent groups of the Database menu.
// Only destinations that exist and return HTTP 200 are linked.
func DatabaseGroups() []IntentGroup {
	return []IntentGroup{
		{
			Key:   "your-character",
			Title: "Your character",
			Links: []SurfaceLink{
				{Label: "Races", Href: "/races", Glyph: "users"},
				{Label: "Talents", Href: "/talents", Glyph: "spark", CountKind: "talent"},
				{Label: "Titles", Href: "/titles", Glyph: "crown", CountKind: "title"},
				{Label: "Mounts", Href: "/mounts", Glyph: "compass", CountKind: "mount"},
				{Label: "Pets", Href: "/pets", Glyph: "leaf"},
			},
		},
		{
			Key:   "combat-loot",
			Title: "Combat & loot",
			Links: []SurfaceLink{
				{Label: "Items", Href: "/items", Glyph: "sword", CountKind: "item"},
				{Label: "Item sets", Href: "/item-sets", Glyph: "layers", CountKind: "item_set"},
				{Label: "Spells", Href: "/spells", Glyph: "book", CountKind: "spell"},
				{Label: "Consumables", Href: "/consumables", Glyph: "flask"},
				{Label: "What's new", Href: "/whats-new", Glyph: "spark"},
			},
		},
		{
			Key:   "the-world",
			Title: "The world",
			Links: []SurfaceLink{
				{Label: "Zones", Href: "/zones", Glyph: "map", CountKind: "zone"},
				{Label: "Maps", Href: "/maps", Glyph: "map"},
				{Label: "Travel", Href: "/travel", Glyph: "compass"},
				{Label: "Dungeons", Href: "/dungeons", Glyph: "castle", CountKind: "dungeon"},
				{Label: "Quests", Href: "/quests", Glyph: "scroll", CountKind: "quest"},
				{Label: "NPCs", Href: "/npcs", Glyph: "users", CountKind: "npc"},
				{Label: "Rares", Href: "/rares", Glyph: "users"},
				{Label: "Objects", Href: "/objects", Glyph: "box", CountKind: "object"},
				{Label: "Events", Href: "/events", Glyph: "calendar", CountKind: "holiday"},
			},
		},
		{
			Key:   "professions-services",
			Title: "Professions & services",
			Links: []SurfaceLink{
				{Label: "Trainers", Href: "/trainers", Glyph: "hammer"},
				// No count on the Vendors card: /vendors is a sparse
				// community sample (world:eglink), not a vendor census,
				// so the home card shows Browse like every other sampled
				// surface (dwight F1).
				{Label: "Vendors", Href: "/vendors", Glyph: "shop"},
				// No /factions index route exists and no separate Factions
				// entry is kept: /reputation is the faction overview hub
				// listing every /factions/{id} record, so a second
				// "Factions" entry duplicated the destination (dwight F5).
				{Label: "Reputation", Href: "/reputation", Glyph: "chart", CountKind: "faction"},
			},
		},
	}
}

// HeaderDatabaseGroups returns the Database menu groups rendered in the
// primary header (top-bar Database dropdown and the mobile Menu drawer's
// Database group). Destinations promoted to their own top-level header link
// (currently /whats-new, rendered before the Classes dropdown) are omitted
// here. DatabaseGroups itself stays intact: the home intent card grid, the
// sitemaps and the footer taxonomy still list those surfaces.
func HeaderDatabaseGroups() []IntentGroup {
	src := DatabaseGroups()
	out := make([]IntentGroup, 0, len(src))
	for _, g := range src {
		ng := g
		ng.Links = make([]SurfaceLink, 0, len(g.Links)+1)
		for _, l := range g.Links {
			if l.Href == "/whats-new" {
				continue
			}
			ng.Links = append(ng.Links, l)
		}
		if ng.Key == "professions-services" {
			hasProfessions := false
			for _, l := range ng.Links {
				if l.Href == "/professions" {
					hasProfessions = true
					break
				}
			}
			if !hasProfessions {
				prof := SurfaceLink{Label: "Professions", Href: "/professions", Glyph: "hammer"}
				// Insert before Trainers (front of group if Trainers absent).
				pos := 0
				for i, l := range ng.Links {
					if l.Href == "/trainers" {
						pos = i
						break
					}
					pos = i + 1
				}
				ng.Links = append(ng.Links, SurfaceLink{})
				copy(ng.Links[pos+1:], ng.Links[pos:])
				ng.Links[pos] = prof
			}
		}
		out = append(out, ng)
	}
	return out
}

// DataAPILinks returns the Data & API dropdown links (the open wedge, given
// first-class menu exposure). Self-host guide is the public repo runbook file
// (GitHub visibility PUBLIC, HTTP 200 measured 2026-12-27).
func DataAPILinks() []SurfaceLink {
	return []SurfaceLink{
		{Label: "Diff", Href: "/diff", Glyph: "diff"},
		{Label: "Data releases", Href: "/data-releases", Glyph: "tag"},
		{Label: "API docs", Href: "/api/v1/openapi.json", Glyph: "code"},
		{Label: "Self-host guide", Href: "https://github.com/ianweedlun/notthott/blob/main/CONTRIBUTING.md", Glyph: "server", External: true},
	}
}

// SitemapExtraLinks are public utility/doc pages reachable from footer and
// listed on the sitemaps in addition to the Database intent groups.
func SitemapExtraLinks() []SurfaceLink {
	return []SurfaceLink{
		{Label: "Search", Href: "/search", Glyph: "book"},
		{Label: "Ask", Href: "/ask", Glyph: "spark"},
		{Label: "Coverage", Href: "/coverage", Glyph: "layers"},
		{Label: "Model coverage", Href: "/models/coverage", Glyph: "box"},
		{Label: "Data cookbook", Href: "/data-releases/cookbook", Glyph: "code"},
		{Label: "Corrections", Href: "/corrections", Glyph: "tag"},
		{Label: "Embed", Href: "/embed", Glyph: "code"},
		{Label: "Sitemap", Href: "/sitemap", Glyph: "map"},
	}
}

// FooterLinks returns the flat, deduplicated-by-href list of every public
// surface for the footer. Concise one-word surface labels keep the footer
// scannable and keep Method M reading words flat or lower than the old
// 18-link text nav + long footer line on every page.
func FooterLinks() []SurfaceLink {
	return []SurfaceLink{
		{Label: "Reputation", Href: "/reputation"},
		{Label: "Items", Href: "/items"},
		{Label: "Spells", Href: "/spells"},
		{Label: "Quests", Href: "/quests"},
		{Label: "NPCs", Href: "/npcs"},
		{Label: "Objects", Href: "/objects"},
		{Label: "Zones", Href: "/zones"},
		{Label: "Dungeons", Href: "/dungeons"},
		{Label: "Sets", Href: "/item-sets"},
		{Label: "Talents", Href: "/talents"},
		{Label: "Titles", Href: "/titles"},
		{Label: "Mounts", Href: "/mounts"},
		{Label: "Events", Href: "/events"},
		{Label: "Consumables", Href: "/consumables"},
		{Label: "Professions", Href: "/professions"},
		{Label: "Trainers", Href: "/trainers"},
		{Label: "Vendors", Href: "/vendors"},
		{Label: "What's new", Href: "/whats-new"},
		{Label: "Diff", Href: "/diff"},
		{Label: "Releases", Href: "/data-releases"},
		{Label: "API", Href: "/api/v1/openapi.json"},
		{Label: "Self-host", Href: "https://github.com/ianweedlun/notthott/blob/main/CONTRIBUTING.md", External: true},
		{Label: "GitHub", Href: "https://github.com/ianweedlun/notthott", External: true},
		{Label: "Search", Href: "/search"},
		{Label: "Ask", Href: "/ask"},
		{Label: "Coverage", Href: "/coverage"},
		{Label: "Models", Href: "/models/coverage"},
		{Label: "Cookbook", Href: "/data-releases/cookbook"},
		{Label: "Corrections", Href: "/corrections"},
		{Label: "Embed", Href: "/embed"},
		{Label: "Sitemap", Href: "/sitemap"},
	}
}

// SitemapGroups returns the groups used by the HTML sitemap page (intent
// groups plus Classes, Data & API and site/utility sections).
func SitemapGroups() []IntentGroup {
	groups := []IntentGroup{{
		Key:   "classes",
		Title: "Classes",
	}}
	for _, c := range ClassNavItems() {
		groups[0].Links = append(groups[0].Links, SurfaceLink{Label: c.Name, Href: c.Href})
	}
	groups = append(groups, DatabaseGroups()...)
	groups = append(groups, IntentGroup{Key: "data-api", Title: "Data & API", Links: DataAPILinks()})
	groups = append(groups, IntentGroup{Key: "site", Title: "Tools & trust", Links: SitemapExtraLinks()})
	return groups
}

// PublicSurfacePaths returns the unique local page paths that belong in
// sitemap-pages.xml (every href listed on the HTML sitemap's local links plus
// the HTML sitemap itself).
func PublicSurfacePaths() []string {
	seen := map[string]bool{}
	var out []string
	add := func(href string) {
		for i := 0; i < len(href); i++ {
			if href[i] == '#' || href[i] == '?' {
				href = href[:i]
				break
			}
		}
		if href == "" || href[0] != '/' || seen[href] {
			return
		}
		seen[href] = true
		out = append(out, href)
	}
	add("/")
	for _, g := range SitemapGroups() {
		for _, l := range g.Links {
			if l.External {
				continue
			}
			add(l.Href)
		}
	}
	sort.Strings(out)
	return out
}
