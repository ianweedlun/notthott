package records

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func limitedStockRecordsStmt(npcID int64, entries string) oracle2.StatementRow {
	return oracle2.StatementRow{
		GUID:        "npc:" + itoaRecords(npcID) + ":limited_stock:1",
		Kind:        "npc",
		EntityID:    itoaRecords(npcID),
		Property:    "limited_stock",
		ValueJSON:   `{"entries":` + entries + `,"count":1,"derivation":"server_npc_vendor","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vlim","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`,
		Rank:        "normal",
		Layer:       "annot:foreverfraddons",
		Source:      "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vlim",
		TargetBuild: "1.60.1.71542",
	}
}

func itoaRecords(n int64) string {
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

// TestItemSoldBySectionLimitedStockNoteKeepsRowCount pins the HTML side: the
// Sold by list adds an inline base-stock / restock note for limited-stock
// vendors only, without changing the <li> row count or links (Slice 3 parity).
func TestItemSoldBySectionLimitedStockNoteKeepsRowCount(t *testing.T) {
	soldBy := `{"npc_ids":[20,10],"count":2,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	stmts := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "10284", Property: "sold_by", ValueJSON: soldBy,
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", TargetBuild: "1.60.1.71542"},
		limitedStockRecordsStmt(20, `[{"item_id":10284,"max_count":1,"restock_seconds":7200}]`),
	}
	q := fillStubQuerier{stmts: stmts}
	allNames := map[oracle2.EntityRef]string{
		{Kind: "npc", ID: "10"}: "Union Vendor A",
		{Kind: "npc", ID: "20"}: "Union Vendor B",
	}
	vm, err := buildItemSoldBy(context.Background(), "10284", allNames, nil, q)
	if err != nil {
		t.Fatalf("buildItemSoldBy: %v", err)
	}
	if vm == nil || vm.Total != 2 || len(vm.Rows) != 2 {
		t.Fatalf("sold_by rows=%v, want 2", vm)
	}
	if vm.Rows[0].Note != "" || vm.Rows[1].Note != "base stock 1 · restock every 7200s (server config)" {
		t.Errorf("notes = %q / %q, want empty then limited config label", vm.Rows[0].Note, vm.Rows[1].Note)
	}
	var buf bytes.Buffer
	if err := ItemSoldBySection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	annHTML := buf.String()
	if got := strings.Count(annHTML, "<li"); got != 2 {
		t.Errorf("annotated list <li> count = %d, want 2", got)
	}
	if got := strings.Count(annHTML, `data-sold-by-note="1"`); got != 1 {
		t.Errorf("sold-by note count = %d, want 1", got)
	}
	for _, want := range []string{"/npcs/10", "/npcs/20", "base stock 1 · restock every 7200s (server config)"} {
		if !strings.Contains(annHTML, want) {
			t.Errorf("annotated Sold by HTML missing %q", want)
		}
	}
	if strings.Contains(strings.ToLower(annHTML), "wowhead") {
		t.Errorf("Sold by HTML must never mention wowhead")
	}

	// Non-limited render has the same <li> count and no note.
	plainStmts := []oracle2.StatementRow{stmts[0]}
	vmPlain, err := buildItemSoldBy(context.Background(), "10284", allNames, nil, fillStubQuerier{stmts: plainStmts})
	if err != nil {
		t.Fatalf("buildItemSoldBy plain: %v", err)
	}
	var plainBuf bytes.Buffer
	if err := ItemSoldBySection(*vmPlain).Render(context.Background(), &plainBuf); err != nil {
		t.Fatalf("render plain: %v", err)
	}
	plainHTML := plainBuf.String()
	if strings.Count(plainHTML, "<li") != strings.Count(annHTML, "<li") {
		t.Errorf("row count changed: plain %d vs annotated %d", strings.Count(plainHTML, "<li"), strings.Count(annHTML, "<li"))
	}
	if strings.Count(plainHTML, `data-sold-by-note="1"`) != 0 {
		t.Errorf("non-limited render unexpectedly carries a sold-by note")
	}
}

// TestNPCVendorStockSectionLimitedStockNoteKeepsRowCount pins the Sells table:
// limited items carry an inline note inside the existing <td> (never a new
// <tr>), and the row/link counts match the non-limited render.
func TestNPCVendorStockSectionLimitedStockNoteKeepsRowCount(t *testing.T) {
	soldVal := func(npcID int64) string {
		return `{"npc_ids":[` + itoaRecords(npcID) + `],"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	}
	sold := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "10", Property: "sold_by", ValueJSON: soldVal(70),
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", TargetBuild: "1.60.1.71542"},
		{Kind: "item_source", EntityID: "11", Property: "sold_by", ValueJSON: soldVal(70),
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", TargetBuild: "1.60.1.71542"},
	}
	stock := []oracle2.StatementRow{
		{Kind: "vendor", EntityID: "70", Property: "stock",
			ValueJSON: `[{"item_id":10,"name":"Synthetic EG 10","stack":5,"costs":{"5":250},"entry_sources":1,"client_buy_price":250}]`,
			Layer:     "world:eglink", Source: "eglink/vendors.json", TargetBuild: "1.60.1.71542"},
	}
	names := map[int64]string{10: "Synthetic Item 10", 11: "Synthetic Item 11"}
	limited := map[int64]oracle2.HeldLimitedStockEntry{
		11: {ItemID: 11, MaxCount: 2, RestockSeconds: 60},
	}
	plain := oracle2.VendorStockForNPCFromStatements(70, sold, stock, names)
	ann := oracle2.VendorStockForNPCFromStatementsWithLimitedStock(70, sold, stock, limited, names)
	if len(plain.Rows) != len(ann.Rows) || len(ann.Rows) != 2 {
		t.Fatalf("row count changed: plain %d annotated %d", len(plain.Rows), len(ann.Rows))
	}
	vmPlain := NPCVendorStockForResult(&plain)
	vmAnn := NPCVendorStockForResult(&ann)
	var plainBuf, annBuf bytes.Buffer
	if err := NPCVendorStockSection(*vmPlain).Render(context.Background(), &plainBuf); err != nil {
		t.Fatalf("render plain: %v", err)
	}
	if err := NPCVendorStockSection(*vmAnn).Render(context.Background(), &annBuf); err != nil {
		t.Fatalf("render annotated: %v", err)
	}
	plainHTML, annHTML := plainBuf.String(), annBuf.String()
	if got := strings.Count(annHTML, `<tr`); got != strings.Count(plainHTML, `<tr`) {
		t.Errorf("<tr> count changed: plain %d annotated %d", strings.Count(plainHTML, `<tr`), got)
	}
	if got := strings.Count(annHTML, `data-vendor-stock-row="1"`); got != 2 {
		t.Errorf("Sells data rows = %d, want 2", got)
	}
	if got := strings.Count(annHTML, `data-limited-stock-note="1"`); got != 1 {
		t.Errorf("limited stock note count = %d, want 1", got)
	}
	for _, want := range []string{"/items/10", "/items/11", "base stock 2 · restock every 60s (server config)"} {
		if !strings.Contains(annHTML, want) {
			t.Errorf("annotated Sells HTML missing %q", want)
		}
	}
	if strings.Contains(strings.ToLower(annHTML), "wowhead") {
		t.Errorf("Sells HTML must never mention wowhead")
	}
}
