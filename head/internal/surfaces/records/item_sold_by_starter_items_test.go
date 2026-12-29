package records

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type fillStubQuerier struct {
	stmts       []oracle2.StatementRow
	vendorStock []oracle2.StatementRow
}

func (q fillStubQuerier) VendorStockStatementsForItem(_ context.Context, _ int64) ([]oracle2.StatementRow, error) {
	return q.vendorStock, nil
}

func (q fillStubQuerier) QueryStatementsByKinds(_ context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	km := map[string]bool{}
	for _, k := range kinds {
		km[k] = true
	}
	im := map[string]bool{}
	for _, id := range entityIDs {
		im[id] = true
	}
	var out []oracle2.StatementRow
	for _, st := range q.stmts {
		if km[st.Kind] && im[st.EntityID] {
			out = append(out, st)
		}
	}
	return out, nil
}

func TestItemSoldBySectionAndSourcesSeparation(t *testing.T) {
	soldBy := `{"npc_ids":[20,10],"count":2,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	stmts := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "10284", Property: "sold_by", ValueJSON: soldBy,
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", TargetBuild: "1.60.1.71542"},
		{Kind: "item_source", EntityID: "10284", Property: "designed",
			ValueJSON: `[{"chance":10,"source_id":40,"source_kind":"npc"}]`,
			Layer:     "world:polestar", Source: "world:polestar item_source", TargetBuild: "1.60.1.71346"},
	}
	q := fillStubQuerier{stmts: stmts}
	allNames := map[oracle2.EntityRef]string{
		{Kind: "npc", ID: "10"}: "Synthetic Vendor A",
		{Kind: "npc", ID: "20"}: "Synthetic Vendor B",
	}
	vm, err := buildItemSoldBy(context.Background(), "10284", allNames, nil, q)
	if err != nil {
		t.Fatalf("buildItemSoldBy: %v", err)
	}
	if vm == nil {
		t.Fatal("buildItemSoldBy returned nil")
	}
	if vm.Total != 2 || len(vm.Rows) != 2 {
		t.Fatalf("sold_by total=%d rows=%d, want 2/2", vm.Total, len(vm.Rows))
	}
	if vm.Rows[0].Href != "/npcs/10" || vm.Rows[0].Name != "Synthetic Vendor A" ||
		vm.Rows[1].Href != "/npcs/20" || vm.Rows[1].Name != "Synthetic Vendor B" {
		t.Errorf("sold_by rows = %+v", vm.Rows)
	}
	if vm.Layer != "annot:foreverfraddons" || vm.Build != "1.60.1.71542" ||
		!strings.Contains(vm.Attribution, "foreverfraddons/forever-db") {
		t.Errorf("sold_by provenance = layer %s build %s attr %s", vm.Layer, vm.Build, vm.Attribution)
	}

	var buf bytes.Buffer
	if err := ItemSoldBySection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render ItemSoldBySection: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`data-section="item-sold-by"`, "Sold by", "[Synthetic Vendor A]", "[Synthetic Vendor B]",
		`href="/npcs/10"`, `href="/npcs/20"`, "Showing 2 of 2 vendor NPC sources",
		"annot:foreverfraddons", "1.60.1.71542", "foreverfraddons/forever-db",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("ItemSoldBySection missing %q in:\n%s", want, html)
		}
	}

	// sold_by must never leak into the existing designed/recorded sources block.
	sources, err := buildItemSources(context.Background(), "10284", allNames, nil, q, "1.60.1.71619")
	if err != nil {
		t.Fatalf("buildItemSources: %v", err)
	}
	if sources.Total != 1 || len(sources.Rows) != 1 || sources.Rows[0].Basis != "designed" {
		t.Errorf("buildItemSources = %+v, want only the designed row (sold_by excluded)", sources)
	}
}

func TestQuestStarterItemsFieldLinksAndSection(t *testing.T) {
	starterVal := `[{"id":6497,"kind":"item"},{"id":7777,"kind":"item"}]`
	giversVal := `[{"id":100,"kind":"npc"}]`
	rows := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "1", Property: "title", ValueJSON: `"Synthetic Quest"`, Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "quest", EntityID: "1", Property: "givers", ValueJSON: giversVal, Layer: "world:questie", TargetBuild: "1.60.1.69893"},
		{Kind: "quest", EntityID: "1", Property: "starter_items", ValueJSON: starterVal,
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / start", TargetBuild: "1.60.1.71542"},
	}
	names := map[oracle2.EntityRef]string{
		{Kind: "item", ID: "6497"}: "Synthetic Starter",
		{Kind: "item", ID: "7777"}: "Synthetic Other",
		{Kind: "npc", ID: "100"}:   "Synthetic Giver",
	}
	vm := buildDetailViewModel("quest", "1", rows, nil, names)
	var starterField *DetailField
	for i := range vm.Fields {
		if vm.Fields[i].Property == "starter_items" {
			starterField = &vm.Fields[i]
		}
	}
	if starterField == nil {
		t.Fatal("starter_items field row missing from quest detail view model")
	}
	if len(starterField.Links) != 2 ||
		starterField.Links[0].Href != "/items/6497" || starterField.Links[0].Name != "Synthetic Starter" ||
		starterField.Links[1].Href != "/items/7777" || starterField.Links[1].Name != "Synthetic Other" {
		t.Errorf("starter_items field links = %+v", starterField.Links)
	}

	byProp := map[string]oracle2.FieldRow{}
	for _, r := range rows {
		byProp[r.Property] = r
	}
	sv := buildQuestStarterItems(context.Background(), byProp, names, nil)
	if sv == nil {
		t.Fatal("buildQuestStarterItems returned nil")
	}
	if sv.Total != 2 || len(sv.Rows) != 2 ||
		sv.Rows[0].Href != "/items/6497" || sv.Rows[0].Name != "Synthetic Starter" {
		t.Errorf("starter items VM = %+v", sv)
	}
	if sv.Layer != "annot:foreverfraddons" || sv.Build != "1.60.1.71542" ||
		!strings.Contains(sv.Attribution, "foreverfraddons/forever-db") {
		t.Errorf("starter items provenance = %+v", sv)
	}

	var buf bytes.Buffer
	if err := QuestStarterItemsSection(*sv).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render QuestStarterItemsSection: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`data-section="quest-starter-items"`, "Started by item", "[Synthetic Starter]", "[Synthetic Other]",
		`href="/items/6497"`, "2 starter item(s)", "annot:foreverfraddons", "1.60.1.71542",
		"foreverfraddons/forever-db",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("QuestStarterItemsSection missing %q in:\n%s", want, html)
		}
	}
	if strings.Contains(html, "Given by") || strings.Contains(html, "Synthetic Giver") {
		t.Errorf("starter items section must be distinct from NPC givers:\n%s", html)
	}
}
