package records

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func syntheticVendorUnionResult() *oracle2.VendorStockForNPC {
	soldVal := func(npcID int64) string {
		return fmt.Sprintf(`{"npc_ids":[%d],"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`, npcID)
	}
	sold := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "10", Property: "sold_by", ValueJSON: soldVal(70),
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", TargetBuild: "1.60.1.71542"},
		{Kind: "item_source", EntityID: "11", Property: "sold_by", ValueJSON: soldVal(70),
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", TargetBuild: "1.60.1.71542"},
	}
	stock := []oracle2.StatementRow{
		{Kind: "vendor", EntityID: "70", Property: "stock",
			ValueJSON: `[{"item_id":10,"name":"Synthetic EG 10","stack":5,"costs":{"5":250},"entry_sources":1,"client_buy_price":250},{"item_id":12,"name":"Synthetic EG 12","stack":1,"entry_sources":1}]`,
			Layer:     "world:eglink", Source: "eglink/vendors.json", TargetBuild: "1.60.1.71542"},
	}
	names := map[int64]string{10: "Synthetic Item 10", 11: "Synthetic Item 11", 12: "Synthetic Item 12"}
	res := oracle2.VendorStockForNPCFromStatements(70, sold, stock, names)
	return &res
}

type fakeVendorStockStmtSrc struct {
	res *oracle2.VendorStockForNPC
}

func (f fakeVendorStockStmtSrc) QueryStatementsByKinds(ctx context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

func (f fakeVendorStockStmtSrc) VendorStockForNPC(ctx context.Context, npcID int64) (*oracle2.VendorStockForNPC, error) {
	return f.res, nil
}

// TestNPCVendorStockVMRender pins the HTML Sells block: every union row is
// rendered (no cap), item links point at /items/<id>, source flags show which
// held layers contribute, and unknown costs never display as a free 0c.
func TestNPCVendorStockVMRender(t *testing.T) {
	res := syntheticVendorUnionResult()
	vm := NPCVendorStockForResult(res)
	if vm == nil {
		t.Fatal("NPCVendorStockForResult(nil-ish) = nil, want Sells VM")
	}
	if vm.Total != 3 || len(vm.Rows) != 3 || vm.VendTotal != 2 || vm.EGTotal != 2 {
		t.Fatalf("VM totals rows=%d total=%d vend=%d eg=%d, want 3/3/2/2", len(vm.Rows), vm.Total, vm.VendTotal, vm.EGTotal)
	}
	if vm.Build != "1.60.1.71542" {
		t.Errorf("VM build = %q, want 1.60.1.71542", vm.Build)
	}
	if !strings.Contains(vm.Attribution, "GPL-3.0") || !strings.Contains(vm.Attribution, "CC BY 4.0") {
		t.Errorf("VM attribution = %q, want GPL + CC BY 4.0", vm.Attribution)
	}

	var buf bytes.Buffer
	if err := NPCVendorStockSection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render NPCVendorStockSection: %v", err)
	}
	html := buf.String()
	for _, needle := range []string{
		`data-section="npc-sells"`, `aria-label="Sells"`, ">Sells<",
		`data-vendor-stock-row="1"`, `data-item-id="10"`, `data-item-id="11"`, `data-item-id="12"`,
		`/items/10`, `[Synthetic Item 10]`, `/items/11`, `/items/12`,
		`data-source="vend+eg"`, `data-source="vend"`, `data-source="eg"`,
		"2s 50c", "not recorded",
		"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
		"CC BY 4.0", "annot:foreverfraddons", "world:eglink", "1.60.1.71542",
	} {
		if !strings.Contains(html, needle) {
			t.Errorf("Sells HTML missing %q:\n%s", needle, html)
		}
	}
	if got := strings.Count(html, `data-vendor-stock-row="1"`); got != len(vm.Rows) {
		t.Errorf("rendered Sells rows = %d, want %d", got, len(vm.Rows))
	}
	if strings.Contains(strings.ToLower(html), "wowhead") {
		t.Errorf("Sells HTML must never mention wowhead")
	}

	// Row model details: vend-only row 11 has no cost (never 0c); EG-only 12
	// has recorded price? It has no cost fields -> "not recorded".
	byID := map[int64]NPCVendorStockRowVM{}
	for _, r := range vm.Rows {
		byID[r.ItemID] = r
	}
	if byID[10].SourceKey != "vend+eg" || byID[10].CostText != "2s 50c" || byID[10].StackText != "5" {
		t.Errorf("row 10 VM = %+v", byID[10])
	}
	if byID[11].SourceKey != "vend" || byID[11].CostText != "not recorded" || byID[11].StackText != "—" {
		t.Errorf("row 11 VM = %+v, want vend-only with honest unknown cost", byID[11])
	}
	if byID[12].SourceKey != "eg" {
		t.Errorf("row 12 VM = %+v, want eg-only", byID[12])
	}

	// Empty/nil union -> nil VM (no Sells section).
	if got := NPCVendorStockForResult(nil); got != nil {
		t.Errorf("nil union must produce nil VM, got %+v", got)
	}
	empty := oracle2.VendorStockForNPCFromStatements(197, nil, nil, nil)
	if got := NPCVendorStockForResult(&empty); got != nil {
		t.Errorf("0-item NPC must produce nil VM, got %+v", got)
	}
}

// TestAttachNPCVendorStockDisplay pins the detail-view wiring: NPCs with union
// rows get the Sells VM; 0-item NPCs and nil statement sources stay nil.
func TestAttachNPCVendorStockDisplay(t *testing.T) {
	src := fakeVendorStockStmtSrc{res: syntheticVendorUnionResult()}
	dvm := &DetailViewModel{ID: "70"}
	attachNPCVendorStockDisplay(context.Background(), dvm, "70", src)
	if dvm.NPCVendorStock == nil || len(dvm.NPCVendorStock.Rows) != 3 {
		t.Errorf("attachNPCVendorStockDisplay did not attach VM: %+v", dvm.NPCVendorStock)
	}

	emptyRes := oracle2.VendorStockForNPCFromStatements(503, nil, nil, nil)
	empty := &DetailViewModel{ID: "503"}
	attachNPCVendorStockDisplay(context.Background(), empty, "503", fakeVendorStockStmtSrc{res: &emptyRes})
	if empty.NPCVendorStock != nil {
		t.Errorf("0-item NPC must not get a Sells VM: %+v", empty.NPCVendorStock)
	}

	bare := &DetailViewModel{ID: "70"}
	attachNPCVendorStockDisplay(context.Background(), bare, "70", nil)
	if bare.NPCVendorStock != nil {
		t.Errorf("nil statement source must not attach VM: %+v", bare.NPCVendorStock)
	}
}
