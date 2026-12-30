package apiv1

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func limitedStockNpcStmt(npcID int64, entries string) oracle2.StatementRow {
	return oracle2.StatementRow{
		GUID:        "npc:" + itoaTest(npcID) + ":limited_stock:1",
		Kind:        "npc",
		EntityID:    itoaTest(npcID),
		Property:    "limited_stock",
		ValueJSON:   `{"entries":` + entries + `,"count":1,"derivation":"server_npc_vendor","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vlim","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`,
		Rank:        "normal",
		Layer:       "annot:foreverfraddons",
		Source:      "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vlim",
		TargetBuild: "1.60.1.71542",
	}
}

func itoaTest(n int64) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = digits[n%10]
		n /= 10
	}
	return string(b[i:])
}

// TestItemAPISoldByLimitedStockAnnotations pins the read-only Wave-2 Slice 11
// contract: sold_by rows carry stock_max/restock_seconds ONLY for limited-stock
// vendor rows, and sold_by_total / NPC ids are unchanged.
func TestItemAPISoldByLimitedStockAnnotations(t *testing.T) {
	s := &sectionParityStore{
		rows: map[string][]oracle2.FieldRow{},
		own:  map[string][]oracle2.StatementRow{},
	}
	soldByVal := `{"npc_ids":[30,10,20],"count":3,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	s.rows["item/10284"] = []oracle2.FieldRow{
		secField("item", "10284", "name", `"Synthetic Item"`, "client"),
	}
	s.own["item/10284"] = []oracle2.StatementRow{
		fillStmt("item", "10284", "name", `"Synthetic Item"`, "client", "client", "1.60.1.71619"),
	}
	s.sec = []oracle2.StatementRow{
		fillStmt("item_source", "10284", "sold_by", soldByVal, "annot:foreverfraddons",
			"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", "1.60.1.71542"),
		fillStmt("npc", "10", "name", `"Union Vendor A"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "20", "name", `"Union Vendor B"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "30", "name", `"Union Vendor C"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "40", "name", `"Union Vendor D"`, "client", "client", "1.60.1.71619"),
		limitedStockNpcStmt(10, `[{"item_id":10284,"max_count":3,"restock_seconds":43200}]`),
		// Limited stock for a different item on vendor 30 must not annotate 10284.
		limitedStockNpcStmt(30, `[{"item_id":9999,"max_count":1,"restock_seconds":7200}]`),
	}
	stock10284 := `[{"item_id":10284,"name":"Synthetic Item","stack":5,"costs":{"6":23},"client_buy_price":25}]`
	s.vendorStock = []oracle2.StatementRow{
		fillStmt("vendor", "20", "stock", stock10284, "world:eglink", "eglink/vendors.json", "1.60.1.71542"),
		fillStmt("vendor", "40", "stock", stock10284, "world:eglink", "eglink/vendors.json", "1.60.1.71542"),
	}

	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/items/10284")
	requireStatus(t, code, 200, "/api/v1/items/10284")
	validateSchema(t, body, "ItemRecord")
	fields := body["fields"].(map[string]any)
	sold, ok := fields["sold_by"].([]any)
	if !ok || len(sold) != 4 || fields["sold_by_total"].(float64) != 4 {
		t.Fatalf("sold_by len=%d total=%v, want 4/4 (unchanged by annotations)", len(sold), fields["sold_by_total"])
	}
	byID := map[int]map[string]any{}
	var order []int
	for _, row := range sold {
		m := row.(map[string]any)
		id := int(m["npc_id"].(float64))
		byID[id] = m
		order = append(order, id)
	}
	wantOrder := []int{10, 20, 30, 40}
	for i := range wantOrder {
		if order[i] != wantOrder[i] {
			t.Fatalf("sold_by NPC order = %v, want %v", order, wantOrder)
		}
	}
	if byID[10]["stock_max"].(float64) != 3 || byID[10]["restock_seconds"].(float64) != 43200 {
		t.Errorf("npc 10 limited annotations = %v, want stock_max 3 restock_seconds 43200", byID[10])
	}
	for _, id := range []int{20, 30, 40} {
		if _, present := byID[id]["stock_max"]; present {
			t.Errorf("non-limited sold_by row npc %d unexpectedly carries stock_max: %v", id, byID[id])
		}
		if _, present := byID[id]["restock_seconds"]; present {
			t.Errorf("non-limited sold_by row npc %d unexpectedly carries restock_seconds: %v", id, byID[id])
		}
	}
}

// TestNPCAPIVendorStockLimitedStockAnnotations pins the NPC API side: the
// limited vendor_stock row carries stock_max/restock_seconds while
// vendor_stock_total and the item set stay identical to the non-limited union.
func TestNPCAPIVendorStockLimitedStockAnnotations(t *testing.T) {
	base := buildSectionParityStore()
	ids := []int64{10, 11, 12}
	sold := npcVendorSoldBy(70, ids...)
	stock := npcVendorStockStmt(70, []map[string]any{
		{"item_id": 12, "name": "Synthetic EG 12", "stack": 5, "costs": map[string]int64{"5": 250}, "entry_sources": 1, "client_buy_price": 250},
	})
	limited := map[int64]oracle2.HeldLimitedStockEntry{
		11: {ItemID: 11, MaxCount: 2, RestockSeconds: 3600},
	}
	plain := oracle2.VendorStockForNPCFromStatements(70, sold, stock, npcVendorSyntheticNames(ids...))
	ann := oracle2.VendorStockForNPCFromStatementsWithLimitedStock(70, sold, stock, limited, npcVendorSyntheticNames(ids...))
	if len(ann.Rows) != len(plain.Rows) || len(ann.Rows) != 3 || ann.InVendTotal != plain.InVendTotal || ann.EGObservedTotal != plain.EGObservedTotal {
		t.Fatalf("limited annotation changed counts: plain rows=%d vend=%d eg=%d, ann rows=%d vend=%d eg=%d",
			len(plain.Rows), plain.InVendTotal, plain.EGObservedTotal, len(ann.Rows), ann.InVendTotal, ann.EGObservedTotal)
	}

	base.rows["npc/70"] = []oracle2.FieldRow{secField("npc", "70", "name", `"Synthetic Vendor 70"`, "client")}
	s := &npcVendorStockParityStore{
		sectionParityStore: base,
		stock:              map[int64]*oracle2.VendorStockForNPC{70: &ann},
	}
	code, body, raw := doSectionParityReq(t, s, "GET", "/api/v1/npcs/70")
	requireStatus(t, code, 200, "/api/v1/npcs/70")
	validateSchema(t, body, "NpcRecord")
	fields := body["fields"].(map[string]any)
	if total, _ := fields["vendor_stock_total"].(float64); int(total) != 3 {
		t.Fatalf("vendor_stock_total = %v, want 3 (unchanged)", fields["vendor_stock_total"])
	}
	rows := fields["vendor_stock"].([]any)
	if len(rows) != 3 {
		t.Fatalf("vendor_stock rows = %d, want 3", len(rows))
	}
	byID := map[int64]map[string]any{}
	for _, row := range rows {
		m := row.(map[string]any)
		byID[int64(m["item_id"].(float64))] = m
	}
	if byID[11]["stock_max"].(float64) != 2 || byID[11]["restock_seconds"].(float64) != 3600 {
		t.Errorf("item 11 limited annotations = %v, want stock_max 2 restock_seconds 3600", byID[11])
	}
	for _, id := range []int64{10, 12} {
		if _, present := byID[id]["stock_max"]; present {
			t.Errorf("non-limited item %d unexpectedly carries stock_max: %v", id, byID[id])
		}
		if _, present := byID[id]["restock_seconds"]; present {
			t.Errorf("non-limited item %d unexpectedly carries restock_seconds: %v", id, byID[id])
		}
	}
	if strings.Contains(strings.ToLower(string(raw)), "wowhead") {
		t.Errorf("NPC API body must never mention wowhead")
	}

	// Shared union reader carries the same optional keys when annotations are
	// present (used by the HTML Sells block and Ask vendors.stock_by_npc).
	vmRows := ann.APIRows()
	found := false
	for _, m := range vmRows {
		if m["item_id"].(int64) == 11 {
			found = true
			if m["stock_max"] != int64(2) || m["restock_seconds"] != int64(3600) {
				t.Errorf("union row 11 = %v", m)
			}
		}
	}
	if !found {
		t.Error("union row 11 missing")
	}
}
