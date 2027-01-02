package apiv1

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

type npcVendorStockParityStore struct {
	*sectionParityStore
	stock map[int64]*oracle2.VendorStockForNPC
}

func (s *npcVendorStockParityStore) VendorStockForNPC(ctx context.Context, npcID int64) (*oracle2.VendorStockForNPC, error) {
	if res, ok := s.stock[npcID]; ok {
		return res, nil
	}
	empty := oracle2.VendorStockForNPCFromStatements(npcID, nil, nil, nil)
	return &empty, nil
}

func npcVendorStmt(kind, entityID, property, value, layer, source, build string) oracle2.StatementRow {
	return oracle2.StatementRow{
		Kind: kind, EntityID: entityID, Property: property, ValueJSON: value,
		Rank: "normal", Layer: layer, Source: source, TargetBuild: build,
	}
}

func npcVendorSoldBy(npcID int64, itemIDs ...int64) []oracle2.StatementRow {
	out := make([]oracle2.StatementRow, 0, len(itemIDs))
	for _, item := range itemIDs {
		val := fmt.Sprintf(`{"npc_ids":[%d],"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`, npcID)
		out = append(out, npcVendorStmt("item_source", fmt.Sprintf("%d", item), "sold_by", val,
			"annot:foreverfraddons", "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", "1.60.1.71542"))
	}
	return out
}

func npcVendorStockStmt(npcID int64, entries []map[string]any) []oracle2.StatementRow {
	raw, _ := json.Marshal(entries)
	return []oracle2.StatementRow{
		npcVendorStmt("vendor", fmt.Sprintf("%d", npcID), "stock", string(raw),
			"world:eglink", "eglink/vendors.json", "1.60.1.71542"),
	}
}

func npcVendorSyntheticNames(ids ...int64) map[int64]string {
	out := map[int64]string{}
	for _, id := range ids {
		out[id] = fmt.Sprintf("Synthetic Item %d", id)
	}
	return out
}

func npcVendorAPIItemIDs(t *testing.T, fields map[string]any) []int64 {
	t.Helper()
	raw, ok := fields["vendor_stock"].([]any)
	if !ok {
		t.Fatalf("fields.vendor_stock = %T, want array", fields["vendor_stock"])
	}
	ids := make([]int64, 0, len(raw))
	for _, row := range raw {
		m, ok := row.(map[string]any)
		if !ok {
			t.Fatalf("vendor_stock row = %T, want object", row)
		}
		id, _ := m["item_id"].(float64)
		ids = append(ids, int64(id))
	}
	return ids
}

func npcVendorHTMLItemIDs(t *testing.T, html string) []int64 {
	t.Helper()
	re := regexp.MustCompile(`/items/([0-9]+)`)
	seen := map[int64]bool{}
	ids := []int64{}
	for _, m := range re.FindAllStringSubmatch(html, -1) {
		var id int64
		if _, err := fmt.Sscanf(m[1], "%d", &id); err == nil && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func npcVendorAskItemIDs(t *testing.T, resp askengine.Response) []int64 {
	t.Helper()
	if resp.View == nil {
		t.Fatalf("ask response view is nil (status %s reason %s)", resp.Status, resp.Reason)
	}
	ids := make([]int64, 0, len(resp.View.Rows))
	for _, r := range resp.View.Rows {
		switch v := r["item_id"].(type) {
		case int64:
			ids = append(ids, v)
		case int:
			ids = append(ids, int64(v))
		case float64:
			ids = append(ids, int64(v))
		default:
			t.Fatalf("ask row item_id = %T %v", r["item_id"], r["item_id"])
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func equalInt64Slices(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestNPCVendorStockAPIPageAskParity pins the Wave-2 Slice 8 contract: NPC API
// fields.vendor_stock / vendor_stock_total, the HTML Sells table and the Ask
// vendors.stock_by_npc view read the same shared union, so row counts and item
// ID sets agree exactly across all three surfaces.
func TestNPCVendorStockAPIPageAskParity(t *testing.T) {
	base := buildSectionParityStore()
	ids := make([]int64, 0, 21)
	entries := make([]map[string]any, 0, 21)
	for i := int64(1); i <= 21; i++ {
		ids = append(ids, i)
		entries = append(entries, map[string]any{
			"item_id": i, "name": fmt.Sprintf("Synthetic EG %d", i), "stack": 1,
			"costs": map[string]int64{"5": 10 * i}, "entry_sources": 1, "client_buy_price": 10 * i,
		})
	}
	res := oracle2.VendorStockForNPCFromStatements(66, npcVendorSoldBy(66, ids...), npcVendorStockStmt(66, entries), npcVendorSyntheticNames(ids...))
	if len(res.Rows) != 21 {
		t.Fatalf("fixture union rows = %d, want 21", len(res.Rows))
	}
	base.rows["npc/66"] = []oracle2.FieldRow{
		secField("npc", "66", "name", `"Synthetic Vendor 66"`, "client"),
	}
	s := &npcVendorStockParityStore{
		sectionParityStore: base,
		stock:              map[int64]*oracle2.VendorStockForNPC{66: &res},
	}

	code, body, raw := doSectionParityReq(t, s, "GET", "/api/v1/npcs/66?provenance=1")
	requireStatus(t, code, 200, "/api/v1/npcs/66?provenance=1")
	validateSchema(t, body, "NpcRecord")
	fields := body["fields"].(map[string]any)

	apiIDs := npcVendorAPIItemIDs(t, fields)
	if len(apiIDs) != 21 {
		t.Fatalf("API vendor_stock len = %d, want 21", len(apiIDs))
	}
	if total, _ := fields["vendor_stock_total"].(float64); int(total) != len(apiIDs) || int(total) != 21 {
		t.Fatalf("vendor_stock_total = %v, len = %d, want 21", fields["vendor_stock_total"], len(apiIDs))
	}
	if v, _ := fields["vendor_stock_vend_total"].(float64); int(v) != 21 {
		t.Errorf("vendor_stock_vend_total = %v, want 21", fields["vendor_stock_vend_total"])
	}
	if v, _ := fields["vendor_stock_eg_observed_total"].(float64); int(v) != 21 {
		t.Errorf("vendor_stock_eg_observed_total = %v, want 21", fields["vendor_stock_eg_observed_total"])
	}
	wantIDs := append([]int64(nil), ids...)
	sort.Slice(wantIDs, func(i, j int) bool { return wantIDs[i] < wantIDs[j] })
	if !equalInt64Slices(apiIDs, wantIDs) {
		t.Errorf("API item IDs = %v, want %v", apiIDs, wantIDs)
	}
	prov, ok := fields["vendor_stock_provenance"].(map[string]any)
	if !ok {
		t.Fatalf("vendor_stock_provenance missing/type %T", fields["vendor_stock_provenance"])
	}
	layers, _ := prov["layers"].([]any)
	if len(layers) != 2 || layers[0] != "annot:foreverfraddons" || layers[1] != "world:eglink" {
		t.Errorf("vendor_stock_provenance.layers = %v", prov["layers"])
	}
	if attr, _ := prov["attribution"].(string); !strings.Contains(attr, "GPL-3.0") || !strings.Contains(attr, "CC BY 4.0") {
		t.Errorf("vendor_stock_provenance.attribution = %q, want GPL + CC BY 4.0", attr)
	}
	if strings.Contains(strings.ToLower(string(raw)), "wowhead") {
		t.Errorf("NPC API body must never mention wowhead")
	}

	// HTML Sells table: same row count and link IDs.
	vm := records.NPCVendorStockForResult(&res)
	if vm == nil || vm.Total != 21 || len(vm.Rows) != 21 {
		t.Fatalf("records VM = %+v, want 21 rows", vm)
	}
	var buf bytes.Buffer
	if err := records.NPCVendorStockSection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render NPCVendorStockSection: %v", err)
	}
	html := buf.String()
	if got := strings.Count(html, `data-vendor-stock-row="1"`); got != len(apiIDs) {
		t.Errorf("HTML Sells row count = %d, want %d", got, len(apiIDs))
	}
	if got := strings.Count(html, `<tbody>`); got != 1 {
		t.Errorf("HTML Sells table tbody count = %d, want 1", got)
	}
	htmlIDs := npcVendorHTMLItemIDs(t, html)
	if !equalInt64Slices(htmlIDs, apiIDs) {
		t.Errorf("HTML Sells item IDs = %v, want API set %v", htmlIDs, apiIDs)
	}
	for _, id := range apiIDs {
		if !strings.Contains(html, fmt.Sprintf("/items/%d", id)) {
			t.Errorf("HTML Sells missing /items/%d link", id)
		}
	}
	if strings.Contains(strings.ToLower(html), "wowhead") {
		t.Errorf("Sells HTML must never mention wowhead")
	}

	// Ask vendors.stock_by_npc built from the same shared union result.
	askResp := askengine.VendorStockForNPCResponse(&askengine.RecordData{Kind: "npc", ID: 66, Name: "Synthetic Vendor 66"}, &res, "1.60.1.71619")
	if askResp.Status != "answered" || askResp.View == nil {
		t.Fatalf("ask status/view = %s/%+v, want answered", askResp.Status, askResp.View)
	}
	if askResp.View.TotalMatch == nil || *askResp.View.TotalMatch != 21 || len(askResp.View.Rows) != 21 {
		t.Fatalf("ask view total=%v rows=%d, want 21/21", askResp.View.TotalMatch, len(askResp.View.Rows))
	}
	askIDs := npcVendorAskItemIDs(t, askResp)
	if !equalInt64Slices(askIDs, apiIDs) {
		t.Errorf("Ask item IDs = %v, want API/HTML set %v", askIDs, apiIDs)
	}

	// Mixed union: vend-only costs stay unknown (never 0), flags per row.
	mixSold := npcVendorSoldBy(70, 10, 11, 12)
	mixStock := npcVendorStockStmt(70, []map[string]any{
		{"item_id": 12, "name": "Synthetic EG 12", "stack": 5, "costs": map[string]int64{"5": 250}, "entry_sources": 1, "client_buy_price": 250},
		{"item_id": 13, "name": "Synthetic EG 13", "stack": 1, "client_buy_price": 25, "entry_sources": 1},
		{"item_id": 14, "name": "Synthetic EG 14", "stack": 1, "entry_sources": 1},
	})
	mixRes := oracle2.VendorStockForNPCFromStatements(70, mixSold, mixStock, npcVendorSyntheticNames(10, 11, 12, 13, 14))
	s.stock[70] = &mixRes
	s.rows["npc/70"] = []oracle2.FieldRow{secField("npc", "70", "name", `"Synthetic Vendor 70"`, "client")}
	code2, body2, _ := doSectionParityReq(t, s, "GET", "/api/v1/npcs/70?provenance=1")
	requireStatus(t, code2, 200, "/api/v1/npcs/70?provenance=1")
	validateSchema(t, body2, "NpcRecord")
	fields2 := body2["fields"].(map[string]any)
	apiMixIDs := npcVendorAPIItemIDs(t, fields2)
	if !equalInt64Slices(apiMixIDs, []int64{10, 11, 12, 13, 14}) {
		t.Fatalf("mixed union API IDs = %v, want [10 11 12 13 14]", apiMixIDs)
	}
	if total, _ := fields2["vendor_stock_total"].(float64); int(total) != 5 {
		t.Errorf("mixed vendor_stock_total = %v, want 5", fields2["vendor_stock_total"])
	}
	if v, _ := fields2["vendor_stock_vend_total"].(float64); int(v) != 3 {
		t.Errorf("mixed vendor_stock_vend_total = %v, want 3", fields2["vendor_stock_vend_total"])
	}
	if v, _ := fields2["vendor_stock_eg_observed_total"].(float64); int(v) != 3 {
		t.Errorf("mixed vendor_stock_eg_observed_total = %v, want 3", fields2["vendor_stock_eg_observed_total"])
	}
	rowsByID := map[int64]map[string]any{}
	for _, row := range fields2["vendor_stock"].([]any) {
		m := row.(map[string]any)
		rowsByID[int64(m["item_id"].(float64))] = m
	}
	if v, present := rowsByID[10]["cost_copper"]; present && v != nil {
		t.Errorf("vend-only row 10 cost_copper = %v, want omitted/null (never 0)", v)
	}
	if rowsByID[10]["in_vend"] != true || rowsByID[10]["eg_observed"] != false {
		t.Errorf("row 10 flags = %v", rowsByID[10])
	}
	if rowsByID[12]["in_vend"] != true || rowsByID[12]["eg_observed"] != true {
		t.Errorf("overlap row 12 flags = %v", rowsByID[12])
	}
	if cc, _ := rowsByID[12]["cost_copper"].(float64); int(cc) != 250 {
		t.Errorf("overlap row 12 cost_copper = %v, want 250", rowsByID[12]["cost_copper"])
	}
	if rowsByID[13]["in_vend"] != false || rowsByID[13]["eg_observed"] != true {
		t.Errorf("EG-only row 13 flags = %v", rowsByID[13])
	}
	mixVM := records.NPCVendorStockForResult(&mixRes)
	var mixBuf bytes.Buffer
	if err := records.NPCVendorStockSection(*mixVM).Render(context.Background(), &mixBuf); err != nil {
		t.Fatalf("render mixed section: %v", err)
	}
	mixHTML := mixBuf.String()
	if got := strings.Count(mixHTML, `data-vendor-stock-row="1"`); got != 5 {
		t.Errorf("mixed HTML rows = %d, want 5", got)
	}
	if !strings.Contains(mixHTML, "not recorded") {
		t.Errorf("mixed HTML must show honest 'not recorded' price for unpriced rows")
	}
	mixAsk := askengine.VendorStockForNPCResponse(&askengine.RecordData{Kind: "npc", ID: 70, Name: "Synthetic Vendor 70"}, &mixRes, "1.60.1.71619")
	if !equalInt64Slices(npcVendorAskItemIDs(t, mixAsk), apiMixIDs) {
		t.Errorf("mixed Ask IDs = %v, want API set %v", npcVendorAskItemIDs(t, mixAsk), apiMixIDs)
	}

	// NPC with no union items omits every vendor_stock key and yields nil VM.
	s.rows["npc/503"] = []oracle2.FieldRow{secField("npc", "503", "name", `"Synthetic Non-Vendor"`, "client")}
	code3, body3, raw3 := doSectionParityReq(t, s, "GET", "/api/v1/npcs/503?provenance=1")
	requireStatus(t, code3, 200, "/api/v1/npcs/503?provenance=1")
	validateSchema(t, body3, "NpcRecord")
	fields3 := body3["fields"].(map[string]any)
	for _, k := range []string{"vendor_stock", "vendor_stock_total", "vendor_stock_vend_total", "vendor_stock_eg_observed_total", "vendor_stock_provenance"} {
		if _, present := fields3[k]; present {
			t.Errorf("non-vendor NPC must omit fields.%s, got %v", k, fields3[k])
		}
	}
	emptyRes := oracle2.VendorStockForNPCFromStatements(503, nil, nil, nil)
	if got := records.NPCVendorStockForResult(&emptyRes); got != nil {
		t.Errorf("non-vendor NPC must have no HTML Sells VM: %+v", got)
	}
	emptyAsk := askengine.VendorStockForNPCResponse(&askengine.RecordData{Kind: "npc", ID: 503, Name: "Synthetic Non-Vendor"}, &emptyRes, "1.60.1.71619")
	if emptyAsk.Status != "not_found" || emptyAsk.Reason != "vendor_stock_not_recorded" {
		t.Errorf("empty Ask = %s/%s, want not_found/vendor_stock_not_recorded", emptyAsk.Status, emptyAsk.Reason)
	}
	if strings.Contains(strings.ToLower(string(raw3)), "wowhead") {
		t.Errorf("non-vendor NPC API body must never mention wowhead")
	}
}
