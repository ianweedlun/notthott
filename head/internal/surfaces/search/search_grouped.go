package search

import (
	"net/url"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// S2 Variant C (owner-locked): grouped-by-kind results are derived from the
// already-ranked rows. Grouping is presentation only — it never re-ranks:
// groups appear in first-appearance order of the ranked rows and each group
// keeps the ranked order inside it.

// searchGroupPreviewRows is the number of preview rows rendered per kind group
// on the Grouped view. The rest stay reachable through the group's
// "View all <kind>" link (never silently dropped).
const searchGroupPreviewRows = 8

// searchQuickKind is one kind quick-tab entry. Quick-tabs are plain <a> links
// rendered OUTSIDE the filter <form>, so the kind <select> keeps all 20 raw
// option values untouched.
type searchQuickKind struct {
	Kind  string
	Label string
}

var searchQuickKinds = []searchQuickKind{
	{"", "All"},
	{"item", "Items"},
	{"spell", "Spells"},
	{"quest", "Quests"},
	{"npc", "NPCs"},
	{"object", "Objects"},
	{"zone", "Zones"},
}

// SearchKindTab is the view model for one rendered kind quick-tab.
type SearchKindTab struct {
	Kind      string
	Label     string
	Href      string
	Active    bool
	Count     int
	ShowCount bool
}

// SearchGroup is one rendered grouped-by-kind section.
type SearchGroup struct {
	Kind  string
	Label string
	Rows  []oracle2.SearchHit
}

// groupSearchHits buckets already-ranked hits by kind in first-appearance
// order, keeping each group's internal ranked order. preview caps the rendered
// rows per group (<= 0 keeps every row). Internal statement-only kinds
// (searchDeadNameKinds) never form a group on real pages.
func groupSearchHits(hits []oracle2.SearchHit, preview int) []SearchGroup {
	if len(hits) == 0 {
		return nil
	}
	seen := make(map[string]int, len(hits))
	groups := make([]SearchGroup, 0, 8)
	for _, h := range hits {
		if searchDeadNameKinds[h.Kind] {
			continue
		}
		idx, ok := seen[h.Kind]
		if !ok {
			idx = len(groups)
			seen[h.Kind] = idx
			groups = append(groups, SearchGroup{Kind: h.Kind, Label: searchKindLabel(h.Kind)})
		}
		groups[idx].Rows = append(groups[idx].Rows, h)
	}
	if preview > 0 {
		for i := range groups {
			if len(groups[i].Rows) > preview {
				groups[i].Rows = groups[i].Rows[:preview]
			}
		}
	}
	return groups
}

// Groups returns the grouped-by-kind sections for the current ranked hits.
func (vm SearchViewModel) Groups() []SearchGroup {
	return groupSearchHits(vm.Hits, searchGroupPreviewRows)
}

// pageCap is the page size used for the "uncapped exact total" rule: count
// badges may only appear when the returned hit count is below this cap.
func (vm SearchViewModel) pageCap() int {
	if vm.Limit > 0 {
		return vm.Limit
	}
	return 50
}

// SearchURL builds a real /search URL preserving the current query and the
// requested kind filter. An empty kind means the All tab (no kind param).
func (vm SearchViewModel) SearchURL(kind string) string {
	params := make([]string, 0, 2)
	if vm.Query != "" {
		params = append(params, "q="+url.QueryEscape(vm.Query))
	}
	if kind != "" {
		params = append(params, "kind="+url.QueryEscape(kind))
	}
	if len(params) == 0 {
		return "/search"
	}
	return "/search?" + strings.Join(params, "&")
}

// AskHref links the quiet Ask strip to a real /ask query for the current
// non-empty search query.
func (vm SearchViewModel) AskHref() string {
	return "/ask?q=" + url.QueryEscape(vm.Query)
}

// QuickTabs returns the kind quick-tabs offered for this page. Only kinds the
// handler reports as live are offered (plus All); each href is a real
// /search?q=...&kind=... URL. Count badges appear ONLY when KindCounts carries
// an uncapped exact total below the page cap.
func (vm SearchViewModel) QuickTabs() []SearchKindTab {
	live := make(map[string]bool, len(vm.LiveKinds))
	for _, k := range vm.LiveKinds {
		live[k] = true
	}
	cap := vm.pageCap()
	tabs := make([]SearchKindTab, 0, len(searchQuickKinds))
	for _, qk := range searchQuickKinds {
		if qk.Kind != "" && len(vm.LiveKinds) > 0 && !live[qk.Kind] {
			continue
		}
		tab := SearchKindTab{
			Kind:   qk.Kind,
			Label:  qk.Label,
			Href:   vm.SearchURL(qk.Kind),
			Active: vm.KindFilter == qk.Kind,
		}
		if qk.Kind != "" && vm.KindCounts != nil {
			if n := vm.KindCounts[qk.Kind]; n > 0 && n < cap {
				tab.Count = n
				tab.ShowCount = true
			}
		}
		tabs = append(tabs, tab)
	}
	return tabs
}

// ViewAllLabel returns the group header link text ("View all spell").
func searchViewAllLabel(kind string) string {
	return "View all " + strings.ToLower(searchKindBadgeLabel(kind))
}

// searchTabClass returns the class for a kind quick-tab link.
func searchTabClass(t SearchKindTab) string {
	if t.Active {
		return "ktab on"
	}
	return "ktab"
}

// searchNameStyle resolves the house name-color grammar for a row link,
// falling back to the default foreground token when no quality/spell color
// applies.
func searchNameStyle(kind string, qualityID *int) string {
	if s := searchLinkStyle(kind, qualityID); s != "" {
		return s
	}
	return "color: #e8e9ec;"
}
