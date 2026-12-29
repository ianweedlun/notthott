package records

import (
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// TestItemSoldByPageUnionMatchesAPI pins the Slice 3 contract on the HTML
// record side: the Sold by section reads the same held-vendor union
// (item_source.sold_by + exact-item world:eglink vendor stock) as the API and
// ask answer, so the rendered list count equals the API sold_by_total.
func TestItemSoldByPageUnionMatchesAPI(t *testing.T) {
	soldBy := `{"npc_ids":[20,10],"count":2,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	stmts := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "10284", Property: "sold_by", ValueJSON: soldBy,
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", TargetBuild: "1.60.1.71542"},
	}
	vendorStock := []oracle2.StatementRow{
		{Kind: "vendor", EntityID: "20", Property: "stock",
			ValueJSON: `[{"item_id":10284,"name":"Simple Flour","stack":1,"costs":{"6":9}}]`,
			Layer:     "world:eglink", Source: "eglink/vendors.json", TargetBuild: "1.60.1.71542"},
		{Kind: "vendor", EntityID: "40", Property: "stock",
			ValueJSON: `[{"item_id":10284,"name":"Simple Flour","stack":1,"costs":{"6":9}}]`,
			Layer:     "world:eglink", Source: "eglink/vendors.json", TargetBuild: "1.60.1.71542"},
		// Substring decoy: 110284 contains "10284" but is a different item.
		{Kind: "vendor", EntityID: "55", Property: "stock",
			ValueJSON: `[{"item_id":110284,"name":"Wrong Item","stack":1}]`,
			Layer:     "world:eglink", Source: "eglink/vendors.json", TargetBuild: "1.60.1.71542"},
	}
	q := fillStubQuerier{stmts: stmts, vendorStock: vendorStock}
	allNames := map[oracle2.EntityRef]string{
		{Kind: "npc", ID: "10"}: "Union Vendor A",
		{Kind: "npc", ID: "20"}: "Union Vendor B",
		{Kind: "npc", ID: "40"}: "Union Vendor D",
	}
	vm, err := buildItemSoldBy(context.Background(), "10284", allNames, nil, q)
	if err != nil {
		t.Fatalf("buildItemSoldBy: %v", err)
	}
	if vm == nil {
		t.Fatal("buildItemSoldBy returned nil for union item")
	}
	if vm.Total != 3 || len(vm.Rows) != 3 {
		t.Fatalf("sold_by total=%d rows=%d, want 3/3 union rows", vm.Total, len(vm.Rows))
	}
	wantHrefs := []string{"/npcs/10", "/npcs/20", "/npcs/40"}
	wantNames := []string{"Union Vendor A", "Union Vendor B", "Union Vendor D"}
	for i, r := range vm.Rows {
		if r.Href != wantHrefs[i] || r.Name != wantNames[i] {
			t.Errorf("row[%d] = %+v, want %s %q", i, r, wantHrefs[i], wantNames[i])
		}
	}
	for _, r := range vm.Rows {
		if r.Href == "/npcs/55" {
			t.Error("substring decoy vendor 55 leaked into the Sold by list")
		}
	}
	if vm.Layer != "annot:foreverfraddons" || vm.Build != "1.60.1.71542" {
		t.Errorf("union provenance = layer %q build %q, want annot:foreverfraddons/71542", vm.Layer, vm.Build)
	}

	// EG-only item (no sold_by statement) renders the world:eglink row with
	// world:eglink provenance.
	q2 := fillStubQuerier{vendorStock: []oracle2.StatementRow{
		{Kind: "vendor", EntityID: "40", Property: "stock",
			ValueJSON: `[{"item_id":999,"name":"EG Only Item","stack":1}]`,
			Layer:     "world:eglink", Source: "eglink/vendors.json", TargetBuild: "1.60.1.71542"},
	}}
	vm2, err := buildItemSoldBy(context.Background(), "999", allNames, nil, q2)
	if err != nil {
		t.Fatalf("buildItemSoldBy EG-only: %v", err)
	}
	if vm2 == nil || vm2.Total != 1 || len(vm2.Rows) != 1 || vm2.Rows[0].Href != "/npcs/40" {
		t.Fatalf("EG-only sold_by = %+v, want 1 row npc 40", vm2)
	}
	if vm2.Layer != "world:eglink" || vm2.Build != "1.60.1.71542" {
		t.Errorf("EG-only provenance = layer %q build %q", vm2.Layer, vm2.Build)
	}
	if !strings.Contains(vm2.Attribution, "CC BY 4.0") {
		t.Errorf("EG-only attribution = %q, want CC BY 4.0", vm2.Attribution)
	}
}
