package askengine

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func vendorUnionStmt(kind, entityID, property, value, layer, source, build string) oracle2.StatementRow {
	return oracle2.StatementRow{
		Kind: kind, EntityID: entityID, Property: property, ValueJSON: value,
		Rank: "normal", Layer: layer, Source: source, TargetBuild: build,
	}
}

func vendorUnionSoldBy(npcID int64, itemIDs ...int64) []oracle2.StatementRow {
	out := make([]oracle2.StatementRow, 0, len(itemIDs))
	for _, item := range itemIDs {
		val := fmt.Sprintf(`{"npc_ids":[%d],"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`, npcID)
		out = append(out, vendorUnionStmt("item_source", fmt.Sprintf("%d", item), "sold_by", val,
			"annot:foreverfraddons", "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", "1.60.1.71542"))
	}
	return out
}

func vendorUnionStock(npcID int64, entries []map[string]any) []oracle2.StatementRow {
	raw, _ := json.Marshal(entries)
	return []oracle2.StatementRow{
		vendorUnionStmt("vendor", fmt.Sprintf("%d", npcID), "stock", string(raw),
			"world:eglink", "eglink/vendors.json", "1.60.1.71542"),
	}
}

func vendorUnionNames(itemIDs []int64) map[int64]string {
	out := map[int64]string{}
	for _, id := range itemIDs {
		out[id] = fmt.Sprintf("Synthetic Item %d", id)
	}
	return out
}

// TestVendorStockAskNPC66OverlapFixture pins the parity contract for the
// NPC 66 fixture: 21 items present in both held vendor layers dedupe to 21
// rows, answer status, full untruncated rows, honest provenance and zero
// wowhead strings.
func TestVendorStockAskNPC66OverlapFixture(t *testing.T) {
	ids := make([]int64, 0, 21)
	stockEntries := make([]map[string]any, 0, 21)
	for i := int64(1); i <= 21; i++ {
		ids = append(ids, i)
		stockEntries = append(stockEntries, map[string]any{
			"item_id": i, "name": fmt.Sprintf("Synthetic EG %d", i),
			"stack": 1, "costs": map[string]int64{"5": 10 * i}, "entry_sources": 1, "client_buy_price": 10 * i,
		})
	}
	sold := vendorUnionSoldBy(66, ids...)
	stock := vendorUnionStock(66, stockEntries)
	res := oracle2.VendorStockForNPCFromStatements(66, sold, stock, vendorUnionNames(ids))
	if len(res.Rows) != 21 || res.InVendTotal != 21 || res.EGObservedTotal != 21 {
		t.Fatalf("union = rows %d vend %d eg %d, want 21/21/21", len(res.Rows), res.InVendTotal, res.EGObservedTotal)
	}

	rec := &RecordData{Kind: "npc", ID: 66, Name: "Synthetic Vendor 66"}
	resp := VendorStockForNPCResponse(rec, &res, "1.60.1.71619")
	resp.Query = "what does Synthetic Vendor 66 sell?"
	if resp.Status != "answered" || resp.Intent != "vendors.stock_by_npc" {
		t.Fatalf("status/intent = %s/%s, want answered/vendors.stock_by_npc", resp.Status, resp.Intent)
	}
	if resp.View == nil || resp.View.Kind != "vendor_stock_by_npc" || resp.View.Mode != "vendor_stock" {
		t.Fatalf("view = %+v", resp.View)
	}
	if resp.View.TotalMatch == nil || *resp.View.TotalMatch != 21 || len(resp.View.Rows) != 21 {
		t.Fatalf("view total=%v rows=%d, want 21/21", resp.View.TotalMatch, len(resp.View.Rows))
	}
	if resp.View.Cap != 200 || resp.View.Truncated {
		t.Errorf("view cap=%d truncated=%v, want max(200,21)=200/false", resp.View.Cap, resp.View.Truncated)
	}
	if n, _ := mapSliceLen(resp.Fields["total_matching"]); n != 21 {
		t.Errorf("fields.total_matching = %v, want 21", resp.Fields["total_matching"])
	}
	if n, _ := mapSliceLen(resp.Fields["vendor_stock_vend_total"]); n != 21 {
		t.Errorf("fields.vendor_stock_vend_total = %v, want 21", resp.Fields["vendor_stock_vend_total"])
	}
	if n, _ := mapSliceLen(resp.Fields["vendor_stock_eg_observed_total"]); n != 21 {
		t.Errorf("fields.vendor_stock_eg_observed_total = %v, want 21", resp.Fields["vendor_stock_eg_observed_total"])
	}

	main, body := Headline(resp)
	if !strings.Contains(main, "21 held vendor-stock items") {
		t.Errorf("main = %q, want honest union count 21", main)
	}
	for _, want := range []string{
		"annot:foreverfraddons",
		"world:eglink",
		"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
		"CC BY 4.0",
		"not a complete live in-game census",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q: %q", want, body)
		}
	}
	if len(resp.Layers) != 2 {
		t.Errorf("layers = %+v, want 2", resp.Layers)
	}
	// Every row is in both layers and has an integer copper cost.
	for _, r := range resp.View.Rows {
		if r["in_vend"] != true || r["eg_observed"] != true {
			t.Errorf("row flags = %v, want both true", r)
		}
		if _, ok := r["cost_copper"]; !ok {
			t.Errorf("EG-priced row missing cost_copper: %v", r)
		}
	}
	assertNoWowhead(t, "vendors.stock_by_npc NPC 66", resp)
}

// TestVendorStockAskMixedUnionParity checks vend-only, EG-only and overlap
// rows: every row carries the shared flags, vend-only costs stay unknown
// (never 0), rows equal the shared helper union set exactly, and the view
// count/cap are not truncated.
func TestVendorStockAskMixedUnionParity(t *testing.T) {
	// Union items: 10,11,12 vend; 12,13,14 EG; 12 overlaps.
	sold := vendorUnionSoldBy(70, 10, 11, 12)
	stock := vendorUnionStock(70, []map[string]any{
		{"item_id": 12, "name": "Synthetic EG 12", "stack": 5, "costs": map[string]int64{"5": 250}, "entry_sources": 1, "client_buy_price": 250},
		{"item_id": 13, "name": "Synthetic EG 13", "stack": 1, "client_buy_price": 25, "entry_sources": 1},
		{"item_id": 14, "name": "Synthetic EG 14", "stack": 1, "entry_sources": 1},
	})
	res := oracle2.VendorStockForNPCFromStatements(70, sold, stock, vendorUnionNames([]int64{10, 11, 12, 13, 14}))
	if len(res.Rows) != 5 {
		t.Fatalf("union rows = %d, want 5", len(res.Rows))
	}
	resp := VendorStockForNPCResponse(&RecordData{Kind: "npc", ID: 70, Name: "Synthetic Vendor 70"}, &res, "1.60.1.71619")
	if resp.Status != "answered" {
		t.Fatalf("status = %s, want answered", resp.Status)
	}
	if resp.View == nil || len(resp.View.Rows) != 5 || resp.View.TotalMatch == nil || *resp.View.TotalMatch != 5 {
		t.Fatalf("view = %+v", resp.View)
	}
	if resp.View.Cap != 200 || resp.View.Truncated {
		t.Errorf("cap=%d truncated=%v, want 200/false", resp.View.Cap, resp.View.Truncated)
	}

	// Row item IDs equal the shared helper union exactly (sorted).
	wantIDs := []int64{10, 11, 12, 13, 14}
	for i, r := range resp.View.Rows {
		if id, ok := mapInt(r, "item_id"); !ok || id != wantIDs[i] {
			t.Errorf("view row %d item_id = %v, want %d", i, r["item_id"], wantIDs[i])
		}
	}
	byID := map[int64]map[string]any{}
	for _, r := range resp.View.Rows {
		if id, ok := mapInt(r, "item_id"); ok {
			byID[id] = r
		}
	}
	// Vend-only row 10: cost fields must be absent/null, never 0.
	if v, present := byID[10]["cost_copper"]; present && v != nil {
		t.Errorf("vend-only row 10 cost_copper = %v, want omitted/null", v)
	}
	if byID[10]["in_vend"] != true || byID[10]["eg_observed"] != false {
		t.Errorf("row 10 flags = %v", byID[10])
	}
	if byID[12]["in_vend"] != true || byID[12]["eg_observed"] != true {
		t.Errorf("overlap row 12 flags = %v", byID[12])
	}
	if cc, ok := mapInt(byID[12], "cost_copper"); !ok || cc != 250 {
		t.Errorf("overlap row 12 cost_copper = %v, want 250", byID[12]["cost_copper"])
	}
	if byID[13]["in_vend"] != false || byID[13]["eg_observed"] != true {
		t.Errorf("EG-only row 13 flags = %v", byID[13])
	}
	if v, present := byID[14]["cost_copper"]; present && v != nil {
		t.Errorf("unpriced EG row 14 cost_copper = %v, want omitted/null", v)
	}
	assertNoWowhead(t, "vendors.stock_by_npc mixed", resp)
}

// TestVendorStockAskLargeNPCNoTruncation pins the max(200, N) cap rule: a
// 286-item vendor returns every row with truncated=false.
func TestVendorStockAskLargeNPCNoTruncation(t *testing.T) {
	ids := make([]int64, 0, 286)
	for i := int64(1); i <= 286; i++ {
		ids = append(ids, i)
	}
	res := oracle2.VendorStockForNPCFromStatements(12792, vendorUnionSoldBy(12792, ids...), nil, vendorUnionNames(ids))
	resp := VendorStockForNPCResponse(&RecordData{Kind: "npc", ID: 12792, Name: "Synthetic Large Vendor"}, &res, "1.60.1.71619")
	if resp.Status != "answered" {
		t.Fatalf("status = %s, want answered", resp.Status)
	}
	if resp.View == nil || resp.View.TotalMatch == nil || *resp.View.TotalMatch != 286 {
		t.Fatalf("view = %+v, want total 286", resp.View)
	}
	if len(resp.View.Rows) != 286 {
		t.Fatalf("view rows = %d, want all 286", len(resp.View.Rows))
	}
	if resp.View.Cap != 286 || resp.View.Truncated {
		t.Errorf("cap=%d truncated=%v, want 286/false", resp.View.Cap, resp.View.Truncated)
	}
	if n, _ := mapSliceLen(resp.Fields["total_matching"]); n != 286 {
		t.Errorf("fields.total_matching = %v, want 286", resp.Fields["total_matching"])
	}
}

// TestVendorStockAskZeroItemsReturnsNotFound keeps the honest not_found
// behavior for an NPC with no union items.
func TestVendorStockAskZeroItemsReturnsNotFound(t *testing.T) {
	res := oracle2.VendorStockForNPCFromStatements(197, nil, nil, nil)
	resp := VendorStockForNPCResponse(&RecordData{Kind: "npc", ID: 197, Name: "Synthetic Non-Vendor"}, &res, "1.60.1.71619")
	resp.Query = "what does Synthetic Non-Vendor sell?"
	if resp.Status != "not_found" || resp.Reason != "vendor_stock_not_recorded" {
		t.Fatalf("status/reason = %s/%s, want not_found/vendor_stock_not_recorded", resp.Status, resp.Reason)
	}
	if resp.View != nil {
		t.Errorf("not_found response must carry nil view, got %+v", resp.View)
	}
	main, body := Headline(resp)
	if !strings.Contains(body, "recorded") {
		t.Errorf("body missing recorded honesty language: %q / %q", main, body)
	}
	if strings.Contains(strings.ToLower(body), "wowhead") {
		t.Errorf("body must never mention wowhead: %q", body)
	}
	assertNoWowhead(t, "vendors.stock_by_npc empty", resp)
}
