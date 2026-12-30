package oracle2

import (
	"strings"
	"testing"
)

func vendorTestStmt(kind, entityID, property, value, layer, source, build string) StatementRow {
	return StatementRow{
		Kind: kind, EntityID: entityID, Property: property, ValueJSON: value,
		Rank: "normal", Layer: layer, Source: source, TargetBuild: build,
	}
}

const testSoldByBuild = "1.60.1.71542"
const testSoldBySource = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend"
const testEGSource = "eglink/vendors.json"

func testSoldByValue(npcIDs ...int64) string {
	parts := make([]string, 0, len(npcIDs))
	for _, id := range npcIDs {
		parts = append(parts, int64Text(id))
	}
	return `{"npc_ids":[` + strings.Join(parts, ",") + `],"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"` + testSoldBySource + `","target_build":"` + testSoldByBuild + `","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
}

func int64Text(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func TestVendorStockForNPCUnionFlagsSortCostsAndNames(t *testing.T) {
	sold := []StatementRow{
		vendorTestStmt("item_source", "100", "sold_by", testSoldByValue(66, 66), "annot:foreverfraddons", testSoldBySource, testSoldByBuild),
		vendorTestStmt("item_source", "101", "sold_by", testSoldByValue(66), "annot:foreverfraddons", testSoldBySource, testSoldByBuild),
		vendorTestStmt("item_source", "200", "sold_by", testSoldByValue(99), "annot:foreverfraddons", testSoldBySource, testSoldByBuild),
		vendorTestStmt("item_source", "1000", "sold_by", testSoldByValue(660), "annot:foreverfraddons", testSoldBySource, testSoldByBuild),
	}
	stock := []StatementRow{
		vendorTestStmt("vendor", "66", "stock", `[
			{"item_id":103,"name":"Synthetic EG Name C","stack":2,"client_buy_price":7},
			{"item_id":102,"name":"Synthetic EG Name D","stack":1,"entry_sources":1,"client_buy_price":25},
			{"item_id":100,"name":"Synthetic EG Name A","stack":5,"costs":{"6":999},"client_buy_price":250,"entry_sources":1,"price_key5_match":true}
		]`, "world:eglink", testEGSource, testSoldByBuild),
		vendorTestStmt("vendor", "660", "stock", `[{"item_id":1000,"name":"Decoy","stack":1,"client_buy_price":1}]`, "world:eglink", testEGSource, testSoldByBuild),
	}
	names := map[int64]string{100: "Synthetic Item A", 101: "Synthetic Item B"}

	res := VendorStockForNPCFromStatements(66, sold, stock, names)
	if len(res.Rows) != 4 {
		t.Fatalf("rows = %d, want 4 (100,101,102,103); got %+v", len(res.Rows), res.Rows)
	}
	wantIDs := []int64{100, 101, 102, 103}
	for i, want := range wantIDs {
		if res.Rows[i].ItemID != want {
			t.Errorf("rows[%d].ItemID = %d, want %d (sorted asc)", i, res.Rows[i].ItemID, want)
		}
	}
	if res.InVendTotal != 2 || res.EGObservedTotal != 3 {
		t.Errorf("totals vend=%d eg=%d, want 2/3", res.InVendTotal, res.EGObservedTotal)
	}
	if res.MissingEntrySources != 1 {
		t.Errorf("MissingEntrySources = %d, want 1 (row 103 has no entry_sources)", res.MissingEntrySources)
	}

	byID := map[int64]VendorStockForNPCRow{}
	for _, r := range res.Rows {
		byID[r.ItemID] = r
	}
	// Overlap row: both flags true, deduped once, PG name wins.
	r100 := byID[100]
	if !r100.InVend || !r100.EGObserved {
		t.Errorf("item 100 flags = in_vend %v eg_observed %v, want both true", r100.InVend, r100.EGObserved)
	}
	if r100.Name != "Synthetic Item A" {
		t.Errorf("item 100 name = %q, want PG name", r100.Name)
	}
	if r100.CostCopper == nil || *r100.CostCopper != 250 || r100.CostText != "2s 50c" {
		t.Errorf("item 100 cost = %v %q, want 250 / 2s 50c (client buy price fallback)", r100.CostCopper, r100.CostText)
	}
	row100 := r100.APIRow()
	if row100["cost_copper"] != int64(250) || row100["cost_text"] != "2s 50c" {
		t.Errorf("item 100 APIRow cost = %v", row100)
	}
	if row100["stack"] != int64(5) || row100["entry_sources"] != int64(1) || row100["price_key5_match"] != true {
		t.Errorf("item 100 EG details lost: %v", row100)
	}

	// Vend-only row: cost unknown never defaults to free 0.
	r101 := byID[101]
	if !r101.InVend || r101.EGObserved {
		t.Errorf("item 101 flags = in_vend %v eg_observed %v, want vend-only", r101.InVend, r101.EGObserved)
	}
	if r101.CostCopper != nil {
		t.Errorf("vend-only item 101 CostCopper = %v, want nil (never fabricated 0)", *r101.CostCopper)
	}
	row101 := r101.APIRow()
	if v, present := row101["cost_copper"]; present && v != nil {
		t.Errorf("vend-only APIRow cost_copper = %v present=%v, want omitted/null", v, present)
	}
	if row101["in_vend"] != true || row101["eg_observed"] != false || row101["href"] != "/items/101" || row101["id"] != int64(101) {
		t.Errorf("item 101 APIRow = %v", row101)
	}

	// EG-only rows: names fall back to EG stock name then Item <id>.
	if r102 := byID[102]; r102.Name != "Synthetic EG Name D" || r102.InVend || !r102.EGObserved || r102.CostCopper == nil || *r102.CostCopper != 25 {
		t.Errorf("item 102 = %+v, want EG name, eg-only, cost 25", r102)
	}
	if r103 := byID[103]; r103.Name != "Synthetic EG Name C" || r103.InVend || !r103.EGObserved || r103.CostCopper == nil || *r103.CostCopper != 7 {
		t.Errorf("item 103 = %+v, want EG name, eg-only, cost 7", r103)
	}

	if !res.HasVend || res.VendLayer != "annot:foreverfraddons" || res.VendBuild != testSoldByBuild || res.VendAttribution == "" {
		t.Errorf("vend provenance = %+v", res)
	}
	if !res.HasEG || res.EGLayer != "world:eglink" || res.EGBuild != testSoldByBuild {
		t.Errorf("EG provenance = %+v", res)
	}
	layers := res.LayerNames()
	if len(layers) != 2 || layers[0] != "annot:foreverfraddons" || layers[1] != "world:eglink" {
		t.Errorf("LayerNames = %v, want both layers", layers)
	}
	attr := res.AttributionText()
	if !strings.Contains(attr, "GPL-3.0") || !strings.Contains(attr, "CC BY 4.0") {
		t.Errorf("AttributionText = %q, want GPL + CC BY 4.0", attr)
	}

	// Decoy item 1000 (npc 660) from a different NPC stock statement must not
	// leak into NPC 66's union.
	for _, r := range res.Rows {
		if r.ItemID == 1000 || r.ItemID == 200 {
			t.Errorf("decoy item %d leaked into NPC 66 union", r.ItemID)
		}
	}
}

func TestVendorStockForNPCCostUnknownNeverZeroAndEmptyNPC(t *testing.T) {
	sold := []StatementRow{
		vendorTestStmt("item_source", "500", "sold_by", testSoldByValue(70), "annot:foreverfraddons", testSoldBySource, testSoldByBuild),
	}
	stock := []StatementRow{
		vendorTestStmt("vendor", "70", "stock", `[
			{"item_id":501,"name":"Synthetic Priceless","stack":1,"entry_sources":1}
		]`, "world:eglink", testEGSource, testSoldByBuild),
	}
	res := VendorStockForNPCFromStatements(70, sold, stock, nil)
	if len(res.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(res.Rows))
	}
	for _, r := range res.Rows {
		if r.CostCopper != nil {
			t.Errorf("item %d CostCopper = %d, want nil when no cost is recorded", r.ItemID, *r.CostCopper)
		}
		if r.ItemID == 500 && r.Name != "Item 500" {
			t.Errorf("vend-only item 500 name = %q, want fallback Item 500", r.Name)
		}
		if row := r.APIRow(); row["cost_copper"] != nil {
			t.Errorf("item %d APIRow cost_copper = %v, want absent/nil", r.ItemID, row["cost_copper"])
		}
	}

	empty := VendorStockForNPCFromStatements(197, sold, stock, nil)
	if len(empty.Rows) != 0 || empty.InVendTotal != 0 || empty.EGObservedTotal != 0 {
		t.Errorf("NPC 197 union = %+v, want empty", empty)
	}
	if got := empty.LayerNames(); len(got) != 0 {
		t.Errorf("empty NPC LayerNames = %v, want none", got)
	}
	if empty.AttributionText() != "" {
		t.Errorf("empty NPC attribution = %q, want empty", empty.AttributionText())
	}
}
