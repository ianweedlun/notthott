package apiv1

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// TestItemAPIFieldsSoldByUnionMatchesSharedReader pins the Slice 3 contract:
// fields.sold_by / sold_by_total on /api/v1/items/{id} come from the shared
// oracle2 held-vendor union (item_source.sold_by + exact-item world:eglink
// vendor stock), so API length/total equal the page Sold by list and the ask
// vendors.sold_by answer. Substring item ids never match.
func TestItemAPIFieldsSoldByUnionMatchesSharedReader(t *testing.T) {
	s := &sectionParityStore{
		rows: map[string][]oracle2.FieldRow{},
		own:  map[string][]oracle2.StatementRow{},
	}
	soldByVal := `{"npc_ids":[30,10,20],"count":3,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	for _, id := range []string{"10284", "999", "2589"} {
		s.rows["item/"+id] = []oracle2.FieldRow{
			secField("item", id, "name", `"Synthetic Item"`, "client"),
		}
		s.own["item/"+id] = []oracle2.StatementRow{
			fillStmt("item", id, "name", `"Synthetic Item"`, "client", "client", "1.60.1.71619"),
		}
	}
	s.sec = []oracle2.StatementRow{
		fillStmt("item_source", "10284", "sold_by", soldByVal, "annot:foreverfraddons",
			"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", "1.60.1.71542"),
		fillStmt("npc", "10", "name", `"Union Vendor A"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "20", "name", `"Union Vendor B"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "30", "name", `"Union Vendor C"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "40", "name", `"Union Vendor D"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "77", "name", `"EG Only Vendor"`, "client", "client", "1.60.1.71619"),
	}
	stock10284 := `[{"item_id":10284,"name":"Synthetic Item","stack":5,"costs":{"6":23},"client_buy_price":25}]`
	stockWrong := `[{"item_id":110284,"name":"Wrong Item","stack":1,"costs":{"6":9}}]`
	stock999 := `[{"item_id":999,"name":"EG Only Item","stack":1,"costs":{"6":9}}]`
	s.vendorStock = []oracle2.StatementRow{
		fillStmt("vendor", "20", "stock", stock10284, "world:eglink", "eglink/vendors.json", "1.60.1.71542"),
		fillStmt("vendor", "40", "stock", stock10284, "world:eglink", "eglink/vendors.json", "1.60.1.71542"),
		fillStmt("vendor", "55", "stock", stockWrong, "world:eglink", "eglink/vendors.json", "1.60.1.71542"),
		fillStmt("vendor", "77", "stock", stock999, "world:eglink", "eglink/vendors.json", "1.60.1.71542"),
	}

	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/items/10284")
	requireStatus(t, code, 200, "/api/v1/items/10284")
	validateSchema(t, body, "ItemRecord")
	fields := body["fields"].(map[string]any)

	sold, ok := fields["sold_by"].([]any)
	if !ok || len(sold) != 4 {
		t.Fatalf("fields.sold_by = %v, want 4 union rows (sold_by 3 + EG extra 1)", fields["sold_by"])
	}
	if fields["sold_by_total"].(float64) != 4 {
		t.Fatalf("sold_by_total = %v, want 4", fields["sold_by_total"])
	}
	if fields["sold_by_in_sold_by_total"].(float64) != 3 || fields["sold_by_eg_observed_total"].(float64) != 2 {
		t.Errorf("union totals = sold_by %v eg_observed %v, want 3/2",
			fields["sold_by_in_sold_by_total"], fields["sold_by_eg_observed_total"])
	}
	wantIDs := []int{10, 20, 30, 40}
	wantNames := []string{"Union Vendor A", "Union Vendor B", "Union Vendor C", "Union Vendor D"}
	for i, row := range sold {
		m := row.(map[string]any)
		if int(m["npc_id"].(float64)) != wantIDs[i] || m["name"] != wantNames[i] {
			t.Errorf("sold_by[%d] = %v, want npc_id %d name %q", i, m, wantIDs[i], wantNames[i])
		}
	}
	byID := map[int]map[string]any{}
	for _, row := range sold {
		m := row.(map[string]any)
		byID[int(m["npc_id"].(float64))] = m
	}
	if byID[10]["in_sold_by"] != true || byID[10]["eg_observed"] != false {
		t.Errorf("npc 10 flags = %v, want in_sold_by true / eg_observed false", byID[10])
	}
	if byID[20]["in_sold_by"] != true || byID[20]["eg_observed"] != true {
		t.Errorf("npc 20 flags = %v, want both true", byID[20])
	}
	if byID[20]["stack"].(float64) != 5 || byID[20]["client_buy_price"].(float64) != 25 {
		t.Errorf("npc 20 EG observed stock details lost: %v", byID[20])
	}
	if byID[40]["in_sold_by"] != false || byID[40]["eg_observed"] != true {
		t.Errorf("npc 40 flags = %v, want in_sold_by false / eg_observed true", byID[40])
	}
	if _, leaked := byID[55]; leaked {
		t.Error("vendor 55 stocking substring item 110284 leaked into item 10284 sold_by")
	}
	if fields["sold_by_layer"] != "annot:foreverfraddons" || fields["sold_by_build"] != "1.60.1.71542" {
		t.Errorf("sold_by provenance = layer %v build %v", fields["sold_by_layer"], fields["sold_by_build"])
	}

	// EG-only item (no sold_by statement): union exposes the world:eglink row
	// with world:eglink provenance instead of omitting the field.
	code, body2, _ := doSectionParityReq(t, s, "GET", "/api/v1/items/999")
	requireStatus(t, code, 200, "/api/v1/items/999")
	fields2 := body2["fields"].(map[string]any)
	sold2, ok := fields2["sold_by"].([]any)
	if !ok || len(sold2) != 1 || fields2["sold_by_total"].(float64) != 1 {
		t.Fatalf("EG-only item sold_by = %v / total %v, want 1 row", fields2["sold_by"], fields2["sold_by_total"])
	}
	m2 := sold2[0].(map[string]any)
	if int(m2["npc_id"].(float64)) != 77 || m2["in_sold_by"] != false || m2["eg_observed"] != true {
		t.Errorf("EG-only sold_by row = %v", m2)
	}
	if fields2["sold_by_layer"] != "world:eglink" || fields2["sold_by_build"] != "1.60.1.71542" {
		t.Errorf("EG-only provenance = layer %v build %v", fields2["sold_by_layer"], fields2["sold_by_build"])
	}
	if attr, _ := fields2["sold_by_attribution"].(string); !strings.Contains(attr, "CC BY 4.0") {
		t.Errorf("EG-only attribution = %v, want CC BY 4.0", fields2["sold_by_attribution"])
	}

	// Item with no held vendor row still omits the keys (no fabricated list).
	code, body3, _ := doSectionParityReq(t, s, "GET", "/api/v1/items/2589")
	requireStatus(t, code, 200, "/api/v1/items/2589")
	fields3 := body3["fields"].(map[string]any)
	if _, present := fields3["sold_by"]; present {
		t.Errorf("item 2589 unexpectedly exposes sold_by: %v", fields3["sold_by"])
	}
}
