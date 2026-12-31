package records

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// TestNPCLootSourceLabelMapping pins the raw-key to player-label map: raw
// snake_case keys never render as visible text, unknown keys fall back to a
// clean generic label, and the empty key stays empty.
func TestNPCLootSourceLabelMapping(t *testing.T) {
	for raw, want := range map[string]string{
		"dropped_by":          "Drop table",
		"dropped_by+designed": "Drop table and game data",
		"designed":            "Game data",
		"recorded":            "Recorded loot",
		"vend":                "Vendor stock",
		"vend+eg":             "Vendor stock and observed stock",
		"eg":                  "Observed stock",
		"":                    "",
		"some_future_key":     "Game data",
	} {
		if got := npcLootSourceLabel(raw); got != want {
			t.Errorf("npcLootSourceLabel(%q) = %q, want %q", raw, got, want)
		}
		if got := npcLootSourceLabel(raw); strings.Contains(got, "_") {
			t.Errorf("npcLootSourceLabel(%q) = %q leaks a raw snake_case key", raw, got)
		}
	}
}

func mixedLootVM() NPCLootVM {
	rows := []NPCLootRowVM{
		{ItemID: 10, ItemLink: LinkedEntity{Href: "/items/10", Name: "Pattern: Heavy Scorpid Belt"}, SourceKey: "dropped_by", RateText: "4%"},
		{ItemID: 11, ItemLink: LinkedEntity{Href: "/items/11", Name: "Synthetic B"}, SourceKey: "dropped_by+designed", RateText: "95.69%"},
		{ItemID: 13, ItemLink: LinkedEntity{Href: "/items/13", Name: "Synthetic D"}, SourceKey: "designed", RateText: "drop rate unknown"},
		{ItemID: 14, ItemLink: LinkedEntity{Href: "/items/14", Name: "Synthetic E"}, SourceKey: "recorded", RateText: "100%"},
	}
	return NPCLootVM{
		Rows: rows, Total: len(rows), DroppedByTotal: 2, DesignedTotal: 2,
		LayerText: "annot:foreverfraddons + world:polestar", Build: "1.60.1.71542",
		Attribution: ForeverFraddonsAttribution, Note: "loot note",
	}
}

// TestNPCLootSourceLabelsOutsideDetails pins the Dwight P1 fix: mixed-source
// loot rows show clean human labels outside <details>, raw keys survive only
// in attributes (and the provenance drawer), and the Source column carries
// the loot-source-cell class plus the scoped mobile-hide CSS.
func TestNPCLootSourceLabelsOutsideDetails(t *testing.T) {
	var buf bytes.Buffer
	if err := NPCLootSection(mixedLootVM()).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render NPCLootSection: %v", err)
	}
	raw := buf.String()
	outside, _, _ := visibleOutsideDetails(t, raw)

	for _, rawKey := range []string{"dropped_by", "designed"} {
		if strings.Contains(outside, rawKey) {
			t.Errorf("raw source key %q visible outside <details>: %q", rawKey, outside)
		}
	}
	for _, want := range []string{
		`data-source-flag="dropped_by"`, `data-source-flag="dropped_by+designed"`,
		`data-source-flag="designed"`, `data-source-flag="recorded"`,
		`data-source="dropped_by+designed"`, `data-source="dropped_by"`, `data-source="designed"`,
		`data-loot-rate="drop rate unknown"`, `@media (max-width: 640px)`, `.loot-source-cell`,
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("loot HTML missing %q", want)
		}
	}
	if strings.Contains(raw, `data-loot-rate="0%"`) {
		t.Errorf("loot HTML rendered a 0%% rate")
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse loot HTML: %v", err)
	}
	var thLabels []string
	doc.Find("th.loot-source-cell").Each(func(_ int, s *goquery.Selection) {
		thLabels = append(thLabels, strings.TrimSpace(s.Text()))
	})
	if len(thLabels) != 1 || thLabels[0] != "Source" {
		t.Errorf("th.loot-source-cell texts = %v, want [Source]", thLabels)
	}
	wantLabels := []string{"Drop table", "Drop table and game data", "Game data", "Recorded loot"}
	var tdLabels []string
	doc.Find("td.loot-source-cell").Each(func(_ int, s *goquery.Selection) {
		tdLabels = append(tdLabels, strings.TrimSpace(s.Text()))
	})
	if fmt.Sprint(tdLabels) != fmt.Sprint(wantLabels) {
		t.Errorf("td.loot-source-cell texts = %v, want %v", tdLabels, wantLabels)
	}
}

// TestNPCLootUniformSourceHiddenOutsideDrawer pins the uniform-source
// declutter: no Source column header/cells outside drawers, while the raw
// "Source: dropped_by" label stays verbatim inside the provenance drawer.
func TestNPCLootUniformSourceHiddenOutsideDrawer(t *testing.T) {
	vm := NPCLootVM{
		Rows: []NPCLootRowVM{
			{ItemID: 10, ItemLink: LinkedEntity{Href: "/items/10", Name: "Synthetic A"}, SourceKey: "dropped_by", RateText: "86%"},
			{ItemID: 11, ItemLink: LinkedEntity{Href: "/items/11", Name: "Synthetic B"}, SourceKey: "dropped_by", RateText: "drop rate unknown"},
		},
		Total: 2, DroppedByTotal: 2,
		LayerText: "annot:foreverfraddons", Build: "1.60.1.71542",
		Attribution: ForeverFraddonsAttribution, Note: "loot note",
	}
	var buf bytes.Buffer
	if err := NPCLootSection(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render NPCLootSection: %v", err)
	}
	raw := buf.String()
	outside, outsideHTML, inside := visibleOutsideDetails(t, raw)
	if strings.Contains(outside, "dropped_by") {
		t.Errorf("uniform raw source key visible outside <details>: %q", outside)
	}
	if strings.Contains(outsideHTML, "loot-source-cell") {
		t.Errorf("uniform loot table rendered a visible Source column: %s", outsideHTML)
	}
	if !strings.Contains(inside, "Source: dropped_by") {
		t.Errorf("uniform loot source label missing from provenance drawer, inside=%q", inside)
	}
}

// TestNPCVendorSellsSourceLabelsClean pins the same clean-label fix on the
// vendor sells table: visible cells use human labels, the raw key remains
// in data-source-flag, and the column keeps its col-source hook.
func TestNPCVendorSellsSourceLabelsClean(t *testing.T) {
	rows := []NPCVendorStockRowVM{
		{ItemID: 2592, ItemLink: LinkedEntity{Href: "/items/2592", Name: "Test Cloth"}, SourceKey: "vend", StackText: "1", CostText: "1s"},
		{ItemID: 2593, ItemLink: LinkedEntity{Href: "/items/2593", Name: "Test Thread"}, SourceKey: "vend+eg", StackText: "1", CostText: "2s"},
	}
	var buf bytes.Buffer
	if err := NPCSellsTable(NPCVendorStockVM{Total: len(rows)}, rows).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render NPCSellsTable: %v", err)
	}
	raw := buf.String()
	for _, want := range []string{`data-source-flag="vend"`, `data-source-flag="vend+eg"`, "Vendor stock", "Vendor stock and observed stock"} {
		if !strings.Contains(raw, want) {
			t.Errorf("sells HTML missing %q", want)
		}
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse sells HTML: %v", err)
	}
	var labels []string
	doc.Find("td.loot-source-cell").Each(func(_ int, s *goquery.Selection) {
		labels = append(labels, strings.TrimSpace(s.Text()))
		if cls, ok := s.Attr("class"); !ok || !strings.Contains(cls, "col-source") {
			t.Errorf("sells source cell class %q missing col-source hook", cls)
		}
	})
	want := []string{"Vendor stock", "Vendor stock and observed stock"}
	if fmt.Sprint(labels) != fmt.Sprint(want) {
		t.Errorf("sells td.loot-source-cell texts = %v, want %v", labels, want)
	}
	if got := doc.Find("th.loot-source-cell").Length(); got != 1 {
		t.Errorf("sells th.loot-source-cell count = %d, want 1", got)
	}
}
