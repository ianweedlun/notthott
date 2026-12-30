package askengine

import (
	"fmt"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// VendorStockForNPCResponse builds the vendors.stock_by_npc answer from the
// shared oracle2 held vendor-stock union (annot:foreverfraddons
// item_source.sold_by recorded vendor-stock annotation + world:eglink observed
// vendor stock). The row set/count equals the record API fields.vendor_stock
// and the HTML Sells table by construction (both read the same shared union).
// Pure so the union/count/provenance behavior is unit-testable without
// PostgreSQL.
func VendorStockForNPCResponse(rec *RecordData, res *oracle2.VendorStockForNPC, build string) Response {
	const intent = intentVendorStock
	if rec == nil {
		rec = &RecordData{Kind: "npc"}
	}
	npcEnt := entityFromRecord(rec)
	if res == nil || len(res.Rows) == 0 {
		return Response{
			Status: "not_found", Intent: intent, Reason: "vendor_stock_not_recorded",
			Entity: &npcEnt,
		}
	}

	rows := res.APIRows()
	total := len(rows)

	ls := newLayerSet()
	if res.InVendTotal > 0 {
		ls.add(res.VendLayerName(), res.VendBuild, res.VendSource)
	}
	if res.EGObservedTotal > 0 {
		ls.add(res.EGLayerName(), res.EGBuild, res.EGSource)
	}
	prov := ls.provenance()
	layers := ls.refs()

	capN := expandRowCap
	if total > capN {
		capN = total
	}
	status := "answered"
	if res.MissingEntrySources > 0 {
		status = "partial"
	}

	sourceNames := strings.Join(res.LayerNames(), " + ")
	if sourceNames == "" {
		sourceNames = res.VendLayerName()
	}
	alt := fmt.Sprintf("%s (#%d): %d held vendor-stock items (%s).", rec.Name, rec.ID, total, sourceNames)

	view := &ViewPayload{
		Kind: viewKindVendorStock, Mode: "vendor_stock",
		Alt: clampExpandAlt(alt), TotalMatch: intPtr(total), Cap: capN, Truncated: false,
		Provenance: prov, Gaps: []GapEntry{}, Rows: rows,
	}
	fields := map[string]any{
		"total_matching":                 total,
		"missing_entry_sources_count":    res.MissingEntrySources,
		"vendor_stock_vend_total":        res.InVendTotal,
		"vendor_stock_eg_observed_total": res.EGObservedTotal,
		"vendor_stock_provenance": map[string]any{
			"layers":       res.LayerNames(),
			"attribution":  res.AttributionText(),
			"source":       res.SourceText(),
			"target_build": res.TargetBuild(),
			"note":         oracle2.VendorStockNote,
		},
	}
	return Response{
		Status: status, Intent: intent,
		Entity: &npcEnt,
		Fields: fields,
		View:   view, Provenance: prov, Layers: layers, Build: build,
	}
}
