package records

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// TestBrowseS2QualityLabels pins the owner-locked S2 C quality label map:
// value 6 -> Artifact and value 7 -> Heirloom (client GlobalStrings
// ITEM_QUALITY6_DESC / ITEM_QUALITY7_DESC), while every other quality keeps
// the existing human label and unknown ids never get an invented name.
func TestBrowseS2QualityLabels(t *testing.T) {
	want := map[int]string{
		0: "Poor", 1: "Common", 2: "Uncommon", 3: "Rare", 4: "Epic", 5: "Legendary",
		6: "Artifact", 7: "Heirloom", 8: "Quality 8",
	}
	for id, label := range want {
		if got := browseQualityLabel(id); got != label {
			t.Errorf("browseQualityLabel(%d) = %q, want %q", id, got, label)
		}
	}
	for _, id := range []int{0, 1, 2, 3, 4, 5, 8, 9, 99} {
		if got := browseQualityLabel(id); got != render.DecodeQuality(id) {
			t.Errorf("browseQualityLabel(%d) = %q must equal render.DecodeQuality %q", id, got, render.DecodeQuality(id))
		}
	}
}

func s2Control(params ...string) []FilterControl {
	out := make([]FilterControl, 0, len(params))
	for _, p := range params {
		typ := "text"
		if p != "q" {
			typ = "select"
		}
		out = append(out, FilterControl{Param: p, Label: p, Type: typ})
	}
	return out
}

func s2FieldParams(fields []BrowseFilterField) [][]string {
	out := make([][]string, 0, len(fields))
	for _, f := range fields {
		var params []string
		for _, c := range f.Controls {
			params = append(params, c.Param)
		}
		out = append(out, params)
	}
	return out
}

func s2FieldWide(fields []BrowseFilterField) []bool {
	out := make([]bool, 0, len(fields))
	for _, f := range fields {
		out = append(out, f.Wide)
	}
	return out
}

func s2Join(groups [][]string) string {
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		parts = append(parts, strings.Join(g, "+"))
	}
	return strings.Join(parts, "|")
}

// TestBrowseS2FilterGrouping pins the shared primary / More filters split for
// all five records browse kinds: every control lands in exactly one group and
// the secondary filters sit in More filters inside the same form.
func TestBrowseS2FilterGrouping(t *testing.T) {
	cases := []struct {
		kind          string
		controls      []FilterControl
		wantPrimary   string
		wantMore      string
		wantWide      []bool
	}{
		{
			kind:        "item",
			controls:    s2Control("q", "quality", "slot", "level_min", "level_max", "class", "subclass", "required_level_min", "required_level_max", "stat"),
			wantPrimary: "q|quality|slot|level_min+level_max",
			wantMore:    "class|subclass|required_level_min+required_level_max|stat",
			wantWide:    []bool{true, false, false, false},
		},
		{
			kind:        "quest",
			controls:    s2Control("q", "side", "class", "level_min", "level_max", "zone"),
			wantPrimary: "q|side|level_min+level_max",
			wantMore:    "zone|class",
			wantWide:    []bool{false, false, false},
		},
		{
			kind:        "spell",
			controls:    s2Control("q", "power", "rank", "class_set"),
			wantPrimary: "q|power",
			wantMore:    "rank|class_set",
			wantWide:    []bool{true, false},
		},
		{
			kind:        "npc",
			controls:    s2Control("q", "zone", "level_min", "level_max"),
			wantPrimary: "q|zone|level_min+level_max",
			wantMore:    "",
			wantWide:    []bool{false, false, false},
		},
		{
			kind:        "object",
			controls:    s2Control("q", "zone"),
			wantPrimary: "q|zone",
			wantMore:    "",
			wantWide:    []bool{true, false},
		},
	}
	for _, tc := range cases {
		primary, more := splitBrowseFilterFields(tc.kind, tc.controls)
		if got := s2Join(s2FieldParams(primary)); got != tc.wantPrimary {
			t.Errorf("%s primary = %q, want %q", tc.kind, got, tc.wantPrimary)
		}
		if got := s2Join(s2FieldParams(more)); got != tc.wantMore {
			t.Errorf("%s more = %q, want %q", tc.kind, got, tc.wantMore)
		}
		if got := s2FieldWide(primary); len(got) != len(tc.wantWide) {
			t.Errorf("%s wide flags = %v, want %v", tc.kind, got, tc.wantWide)
		} else {
			for i := range got {
				if got[i] != tc.wantWide[i] {
					t.Errorf("%s wide[%d] = %v, want %v", tc.kind, i, got[i], tc.wantWide[i])
				}
			}
		}
		// Equal-or-stricter: every input param appears exactly once across the
		// primary + More groups (no control lost, none duplicated).
		seen := map[string]int{}
		for _, f := range append(append([]BrowseFilterField{}, primary...), more...) {
			for _, c := range f.Controls {
				seen[c.Param]++
			}
		}
		for _, c := range tc.controls {
			if seen[c.Param] != 1 {
				t.Errorf("%s control %q appears %d times across primary+more, want 1", tc.kind, c.Param, seen[c.Param])
			}
		}
	}
	// Unknown kinds keep the legacy flat Controls fallback branch.
	if primary, more := splitBrowseFilterFields("vendor", s2Control("q")); primary != nil || more != nil {
		t.Errorf("vendor split = %v / %v, want nil/nil", primary, more)
	}
}

// TestBrowseS2TemplateStructure renders the shared browse template and pins
// the locked structure: one panel-card form, More filters <details> inside the
// form, mapped quality labels, and the unique-names line collapsed into a
// closed scope <details> while the Show-all link stays reachable.
func TestBrowseS2TemplateStructure(t *testing.T) {
	vm := BrowseViewModel{
		Meta: kindMetas["item"],
		PrimaryFields: []BrowseFilterField{
			{Wide: true, Controls: []FilterControl{{Param: "q", Label: "Name", Type: "text", Value: "thunder"}}},
			{Controls: []FilterControl{{Param: "quality", Label: "Quality", Type: "select", Options: []oracle2.SelectOption{
				{Value: "1", Label: browseQualityLabel(1)},
				{Value: "6", Label: browseQualityLabel(6)},
				{Value: "7", Label: browseQualityLabel(7)},
			}}}},
		},
		MoreFields: []BrowseFilterField{
			{Controls: []FilterControl{{Param: "stat", Label: "Stat", Type: "select", EmptyLabel: "All stats"}}},
		},
		Items:          []BrowseItem{{ID: "1", Name: "Thunderfury", Href: "/items/1"}},
		Total:          1,
		Page:           1,
		PageSize:       50,
		Start:          1,
		End:            1,
		CuratedDefault: true,
		RawTotal:       33200,
		CuratedTotal:   16583,
		ShowAllHref:    "/items?all=1",
	}
	var buf bytes.Buffer
	if err := BrowsePage(render.PageMeta{Title: "Items", Build: "1.60.1.71619"}, vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render BrowsePage: %v", err)
	}
	raw := buf.String()
	for _, want := range []string{
		`<form class="bfilters filters" method="get" action="/items"`,
		`<div class="browse-filters-primary">`,
		`<div class="browse-filter-cell b2-wide">`,
		`<details class="browse-more-filters b2-more">`,
		`<summary class="cursor-pointer select-none">More filters</summary>`,
		`<option value="6">Artifact</option>`,
		`<option value="7">Heirloom</option>`,
		`<details class="b2-scope">`,
		`<summary>Counts &amp; scope</summary>`,
		`16,583 unique names`,
		`<a class="b2-showall" href="/items?all=1">Show all items (33,200)</a>`,
		`grid-template-columns: repeat(4, minmax(0, 1fr))`,
		`grid-template-columns: repeat(2, minmax(0, 1fr))`,
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("browse template missing %q", want)
		}
	}
	// The More filters details must sit inside the form element.
	formStart := strings.Index(raw, `<form class="bfilters filters"`)
	moreIdx := strings.Index(raw, `<details class="browse-more-filters b2-more">`)
	formEnd := strings.Index(raw[formStart:], `</form>`)
	if formStart < 0 || moreIdx < 0 || formEnd < 0 || moreIdx > formStart+formEnd {
		t.Errorf("More filters details not inside form (form=%d more=%d formEnd=%d)", formStart, moreIdx, formStart+formEnd)
	}
	// The unique-names line must sit inside the closed scope <details>, and
	// the Showing rmeta line must stay outside every <details>.
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse rendered browse html: %v", err)
	}
	scopeText := strings.Join(strings.Fields(doc.Find("details.b2-scope").Text()), " ")
	if !strings.Contains(scopeText, "16,583 unique names") {
		t.Errorf("unique names not inside b2-scope details: %q", scopeText)
	}
	showingInside := doc.Find("details p.rmeta").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.Contains(s.Text(), "Showing")
	}).Length()
	showingOutside := doc.Find("p.rmeta").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.Contains(s.Text(), "Showing")
	}).Length()
	if showingInside != 0 || showingOutside != 1 {
		t.Errorf("Showing rmeta inside details=%d outside=%d, want 0/1", showingInside, showingOutside)
	}
	// The visible Show-all link sits beside the Showing line, outside details.
	visShowAll := 0
	doc.Find("a.b2-showall[href='/items?all=1']").Each(func(_ int, a *goquery.Selection) {
		if a.ParentsFiltered("details").Length() == 0 {
			visShowAll++
		}
	})
	if visShowAll != 1 {
		t.Errorf("visible Show-all link outside details count = %d, want 1", visShowAll)
	}
	// The form must not carry the old outer/inner bordered utility cards.
	if strings.Contains(raw, `class="bfilters browse-filters`) || strings.Contains(raw, `rounded-box bg-base-200 border border-neutral`) {
		t.Errorf("browse form/table still carries old bordered wrapper classes")
	}
}
