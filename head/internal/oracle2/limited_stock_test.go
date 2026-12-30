package oracle2

import (
	"reflect"
	"testing"
)

func syntheticLimitedStockStatement(npcID int64, entries string) StatementRow {
	return StatementRow{
		GUID:        "npc:" + itoa(npcID) + ":limited_stock:1",
		Kind:        "npc",
		EntityID:    itoa(npcID),
		Property:    "limited_stock",
		ValueJSON:   `{"entries":` + entries + `,"count":1,"derivation":"server_npc_vendor","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vlim","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`,
		Rank:        "normal",
		Layer:       "annot:foreverfraddons",
		Source:      "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vlim",
		TargetBuild: "1.60.1.71542",
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func TestParseLimitedStockValueEntryOrder(t *testing.T) {
	raw := `{"entries":[{"item_id":500,"max_count":3,"restock_seconds":43200},{"item_id":400,"max_count":1,"restock_seconds":7200}],"count":2,"derivation":"server_npc_vendor","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vlim","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	got, ok := ParseLimitedStockValue(raw)
	if !ok {
		t.Fatal("ParseLimitedStockValue = false, want ok")
	}
	want := []HeldLimitedStockEntry{
		{ItemID: 400, MaxCount: 1, RestockSeconds: 7200},
		{ItemID: 500, MaxCount: 3, RestockSeconds: 43200},
	}
	if !reflect.DeepEqual(got.Entries, want) {
		t.Errorf("entries = %+v, want sorted %+v", got.Entries, want)
	}
	if got.Derivation != LimitedStockDerivation || got.TargetBuild != LimitedStockBuild {
		t.Errorf("provenance = %q/%q", got.Derivation, got.TargetBuild)
	}
	if _, ok := ParseLimitedStockValue(`{"entries":[],"count":0}`); ok {
		t.Error("empty entries should not parse as ok")
	}
}

func TestLimitedStockAnnotationsOnItemAndNPCRows(t *testing.T) {
	soldBy := `{"npc_ids":[20,10],"count":2,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	soldStmts := []StatementRow{{
		Kind: "item_source", EntityID: "10284", Property: "sold_by", ValueJSON: soldBy,
		Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", TargetBuild: "1.60.1.71542",
	}}
	stockStmts := []StatementRow{{
		Kind: "vendor", EntityID: "20", Property: "stock",
		ValueJSON: `[{"item_id":10284,"name":"Synthetic Item","stack":1,"costs":{"6":9}}]`,
		Layer:     "world:eglink", Source: "eglink/vendors.json", TargetBuild: "1.60.1.71542",
	}}
	npcStmts := []StatementRow{
		syntheticLimitedStockStatement(10, `[{"item_id":10284,"max_count":1,"restock_seconds":7200}]`),
		syntheticLimitedStockStatement(20, `[{"item_id":10284,"max_count":2,"restock_seconds":43200}]`),
	}
	limited := LimitedStockForItemFromStatements(10284, npcStmts)
	if len(limited) != 2 {
		t.Fatalf("LimitedStockForItemFromStatements = %v, want 2 npc entries", limited)
	}

	hv := HeldVendorsFromStatementsWithLimitedStock(10284, soldStmts, stockStmts, limited, map[int64]string{10: "Vendor A", 20: "Vendor B"})
	if len(hv.Rows) != 2 || hv.InSoldByTotal != 2 {
		t.Fatalf("HeldVendorsWithLimitedStock rows=%d in_sold_by=%d, want 2/2 (counts unchanged)", len(hv.Rows), hv.InSoldByTotal)
	}
	row10 := hv.Rows[0].APIRow()
	row20 := hv.Rows[1].APIRow()
	if row10["npc_id"].(int64) != 10 || row20["npc_id"].(int64) != 20 {
		t.Fatalf("row order = %v %v", row10["npc_id"], row20["npc_id"])
	}
	if row10["stock_max"] != int64(1) || row10["restock_seconds"] != int64(7200) {
		t.Errorf("npc 10 row = %v, want stock_max 1 restock_seconds 7200", row10)
	}
	if row20["stock_max"] != int64(2) || row20["restock_seconds"] != int64(43200) {
		t.Errorf("npc 20 row = %v, want stock_max 2 restock_seconds 43200", row20)
	}
	// Without limited stock annotations the same union carries no keys.
	hvPlain := HeldVendorsFromStatements(10284, soldStmts, stockStmts, map[int64]string{10: "Vendor A", 20: "Vendor B"})
	for _, r := range hvPlain.Rows {
		m := r.APIRow()
		if _, present := m["stock_max"]; present {
			t.Errorf("non-limited row unexpectedly has stock_max: %v", m)
		}
		if _, present := m["restock_seconds"]; present {
			t.Errorf("non-limited row unexpectedly has restock_seconds: %v", m)
		}
	}

	// NPC-side: only the limited item gets keys, count stays the same.
	npcSold := []StatementRow{
		syntheticSoldByForNPC("10", 100),
		syntheticSoldByForNPC("10", 200),
	}
	npcLimited := map[int64]HeldLimitedStockEntry{
		100: {ItemID: 100, MaxCount: 3, RestockSeconds: 60},
	}
	plain := VendorStockForNPCFromStatements(10, npcSold, nil, map[int64]string{100: "A", 200: "B"})
	ann := VendorStockForNPCFromStatementsWithLimitedStock(10, npcSold, nil, npcLimited, map[int64]string{100: "A", 200: "B"})
	if len(plain.Rows) != len(ann.Rows) || len(ann.Rows) != 2 {
		t.Fatalf("NPC rows plain=%d annotated=%d, want 2", len(plain.Rows), len(ann.Rows))
	}
	byID := map[int64]map[string]any{}
	for _, r := range ann.APIRows() {
		m := r
		byID[m["item_id"].(int64)] = m
	}
	if byID[100]["stock_max"] != int64(3) || byID[100]["restock_seconds"] != int64(60) {
		t.Errorf("item 100 row = %v, want stock_max 3 restock_seconds 60", byID[100])
	}
	if _, present := byID[200]["stock_max"]; present {
		t.Errorf("non-limited item 200 unexpectedly has stock_max: %v", byID[200])
	}
	if _, present := byID[200]["restock_seconds"]; present {
		t.Errorf("non-limited item 200 unexpectedly has restock_seconds: %v", byID[200])
	}
}

func syntheticSoldByForNPC(npcID string, itemID int64) StatementRow {
	return StatementRow{
		Kind: "item_source", EntityID: itoa(itemID), Property: "sold_by",
		ValueJSON:   `{"npc_ids":[` + npcID + `],"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`,
		Rank:        "normal",
		Layer:       "annot:foreverfraddons",
		Source:      "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend",
		TargetBuild: "1.60.1.71542",
	}
}
