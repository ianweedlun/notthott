package records

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Additive NPC Sells block from the shared held vendor-stock union
// (annot:foreverfraddons item_source.sold_by recorded vendor-stock annotation
// + world:eglink observed vendor stock). The rendered Sells table row count
// equals the record API fields.vendor_stock_total by construction.

type NPCVendorStockRowVM struct {
	ItemID     int64
	ItemLink   LinkedEntity
	IconID     int64
	Quality    *int
	InVend     bool
	EGObserved bool
	SourceKey  string
	StackText  string
	CostText   string
	// RestockLabel is the clean human cadence ("Restocks every 2 hours").
	RestockLabel string
	// StockMax/RestockSeconds are set only for limited-stock items: base stock
	// capacity and base restock interval from server config.
	StockMax         *int64
	RestockSeconds   *int64
	LimitedStockNote string
	Layer            string
}

type NPCVendorStockVM struct {
	Rows        []NPCVendorStockRowVM
	Total       int
	VendTotal   int
	EGTotal     int
	Layers      []string
	LayerText   string
	Build       string
	Attribution string
	Note        string
}

// NPCVendorStockForResult converts the shared oracle2 union result into the
// HTML Sells block VM. Returns nil when the NPC holds no union stock rows (no
// Sells section rendered, matching sibling optional sections).
func NPCVendorStockForResult(res *oracle2.VendorStockForNPC) *NPCVendorStockVM {
	if res == nil || len(res.Rows) == 0 {
		return nil
	}
	vm := &NPCVendorStockVM{
		Rows:        make([]NPCVendorStockRowVM, 0, len(res.Rows)),
		Total:       len(res.Rows),
		VendTotal:   res.InVendTotal,
		EGTotal:     res.EGObservedTotal,
		Layers:      res.LayerNames(),
		LayerText:   strings.Join(res.LayerNames(), " + "),
		Build:       res.TargetBuild(),
		Attribution: res.AttributionText(),
		Note:        oracle2.VendorStockNote,
	}
	for _, r := range res.Rows {
		sourceKey := ""
		switch {
		case r.InVend && r.EGObserved:
			sourceKey = "vend+eg"
		case r.InVend:
			sourceKey = "vend"
		case r.EGObserved:
			sourceKey = "eg"
		}
		stackText := "—"
		if r.Stack != nil {
			stackText = strconv.FormatInt(*r.Stack, 10)
		}
		costText := "not recorded"
		if r.CostCopper != nil {
			costText = r.CostText
		}
		note := ""
		if r.StockMax != nil && r.RestockSeconds != nil {
			note = oracle2.LimitedStockConfigLabel(*r.StockMax, *r.RestockSeconds)
		}
		vm.Rows = append(vm.Rows, NPCVendorStockRowVM{
			ItemID:           r.ItemID,
			ItemLink:         LinkedEntity{Href: fmt.Sprintf("/items/%d", r.ItemID), Name: r.Name},
			InVend:           r.InVend,
			EGObserved:       r.EGObserved,
			SourceKey:        sourceKey,
			StackText:        stackText,
			CostText:         costText,
			StockMax:         r.StockMax,
			RestockSeconds:   r.RestockSeconds,
			LimitedStockNote: note,
			RestockLabel:     restockLabel(r.RestockSeconds),
			Layer:            r.Layer,
		})
	}
	return vm
}

// npcVendorStockQuerier is the optional reverse vendor-stock read extension
// used to read the shared oracle2 union for one NPC.
type npcVendorStockQuerier interface {
	VendorStockForNPC(ctx context.Context, npcID int64) (*oracle2.VendorStockForNPC, error)
}

func (p pgStatementQuerier) VendorStockForNPC(ctx context.Context, npcID int64) (*oracle2.VendorStockForNPC, error) {
	return oracle2.QueryVendorStockForNPC(ctx, p.pool, npcID)
}

// attachNPCVendorStockDisplay sets vm.NPCVendorStock when the NPC holds union
// vendor-stock rows; otherwise the Sells block is omitted.
func attachNPCVendorStockDisplay(ctx context.Context, vm *DetailViewModel, id string, stmtSrc StatementQuerier) {
	if vm == nil {
		return
	}
	npcID, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || npcID <= 0 {
		return
	}
	pq, ok := stmtSrc.(npcVendorStockQuerier)
	if !ok {
		return
	}
	res, qerr := pq.VendorStockForNPC(ctx, npcID)
	if qerr != nil {
		return
	}
	vm.NPCVendorStock = NPCVendorStockForResult(res)
	enrichNPCVendorStockRowMeta(ctx, stmtSrc, vm.NPCVendorStock)
}

// enrichNPCVendorStockRowMeta resolves client icons and quality colors for the
// rendered Sells rows in one batched query.
func enrichNPCVendorStockRowMeta(ctx context.Context, stmtSrc StatementQuerier, vm *NPCVendorStockVM) {
	if vm == nil || len(vm.Rows) == 0 {
		return
	}
	ids := make([]int64, 0, len(vm.Rows))
	for _, r := range vm.Rows {
		ids = append(ids, r.ItemID)
	}
	meta := resolveItemRowMeta(ctx, stmtSrc, ids)
	for i := range vm.Rows {
		m, ok := meta[vm.Rows[i].ItemID]
		if !ok {
			continue
		}
		vm.Rows[i].IconID = m.IconID
		vm.Rows[i].Quality = m.Quality
		vm.Rows[i].ItemLink.Quality = m.Quality
	}
}
