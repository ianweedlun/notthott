package apiv1

import (
	"context"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// npcVendorStockQuerier is the optional reverse vendor-stock read extension on
// Store backed by the shared oracle2 union reader (annot:foreverfraddons
// item_source.sold_by + world:eglink observed vendor stock).
type npcVendorStockQuerier interface {
	VendorStockForNPC(ctx context.Context, npcID int64) (*oracle2.VendorStockForNPC, error)
}

func (l livePGStore) VendorStockForNPC(ctx context.Context, npcID int64) (*oracle2.VendorStockForNPC, error) {
	return oracle2.QueryVendorStockForNPC(ctx, l.pool, npcID)
}

// attachSectionNpcVendorStock adds the additive NPC Sells fields from the
// shared vendor-stock union: fields.vendor_stock (full sorted list of every
// union item), vendor_stock_total, vendor_stock_vend_total,
// vendor_stock_eg_observed_total and vendor_stock_provenance. Only new keys
// are added; an NPC with no held vendor-stock rows omits every vendor_stock
// key (matching sibling optional section behavior).
func attachSectionNpcVendorStock(ctx context.Context, store Store, id string, fields map[string]any) {
	if fields == nil || store == nil {
		return
	}
	npcID, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || npcID <= 0 {
		return
	}
	q, ok := store.(npcVendorStockQuerier)
	if !ok {
		return
	}
	res, err := q.VendorStockForNPC(ctx, npcID)
	if err != nil || res == nil || len(res.Rows) == 0 {
		return
	}
	rows := res.APIRows()
	fields["vendor_stock"] = rows
	fields["vendor_stock_total"] = len(rows)
	fields["vendor_stock_vend_total"] = res.InVendTotal
	fields["vendor_stock_eg_observed_total"] = res.EGObservedTotal
	fields["vendor_stock_provenance"] = map[string]any{
		"layers":       res.LayerNames(),
		"attribution":  res.AttributionText(),
		"source":       res.SourceText(),
		"target_build": res.TargetBuild(),
		"note":         oracle2.VendorStockNote,
	}
}
