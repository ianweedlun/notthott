package apiv1

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func newDropParityStore() *sectionParityStore {
	s := &sectionParityStore{
		rows: map[string][]oracle2.FieldRow{},
		own:  map[string][]oracle2.StatementRow{},
	}
	dropVal := `{"npcs":[{"npc_id":2004,"chance_per_10000":10000},{"npc_id":1367,"chance_per_10000":0},{"npc_id":117,"chance_per_10000":1220}],"count":3,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	soldByVal := `{"npc_ids":[117],"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`

	s.rows["item/808"] = []oracle2.FieldRow{
		secField("item", "808", "name", `"Synthetic Drop Item"`, "client"),
		secField("item", "808", "buy_price", `7500`, "client"),
	}
	s.own["item/808"] = []oracle2.StatementRow{
		fillStmt("item", "808", "name", `"Synthetic Drop Item"`, "client", "client", "1.60.1.71619"),
		fillStmt("item", "808", "buy_price", `7500`, "client", "client", "1.60.1.71619"),
	}
	s.rows["item/2589"] = []oracle2.FieldRow{
		secField("item", "2589", "name", `"Synthetic No Drop Item"`, "client"),
		secField("item", "2589", "buy_price", `10`, "client"),
	}
	s.own["item/2589"] = []oracle2.StatementRow{
		fillStmt("item", "2589", "name", `"Synthetic No Drop Item"`, "client", "client", "1.60.1.71619"),
	}
	s.sec = []oracle2.StatementRow{
		fillStmt("item_source", "808", "dropped_by", dropVal, "annot:foreverfraddons",
			"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop", "1.60.1.71542"),
		fillStmt("item_source", "808", "sold_by", soldByVal, "annot:foreverfraddons",
			"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", "1.60.1.71542"),
		fillStmt("item_source", "808", "designed",
			`[{"chance":10,"source_id":40,"source_kind":"npc"}]`, "world:polestar",
			"world:polestar item_source", "1.60.1.71346"),
		fillStmt("item_source", "808", "recorded",
			`[{"chance":5,"source_id":50,"source_kind":"npc"}]`, "world:eglink",
			"world:eglink loot", "1.60.1.71542"),
		fillStmt("npc", "117", "name", `"Synthetic Dropper A"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "1367", "name", `"Synthetic Dropper B"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "2004", "name", `"Synthetic Dropper C"`, "client", "client", "1.60.1.71619"),
	}
	return s
}

func TestItemAPIFieldsDroppedByAlongsideSourcesAndSoldBy(t *testing.T) {
	s := newDropParityStore()
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/items/808")
	requireStatus(t, code, 200, "/api/v1/items/808")
	validateSchema(t, body, "ItemRecord")
	fields := body["fields"].(map[string]any)

	// Existing sources block untouched: only designed + recorded (2 rows).
	sources, ok := fields["sources"].([]any)
	if !ok || len(sources) != 2 {
		t.Fatalf("sources = %v, want 2 (designed+recorded only)", fields["sources"])
	}
	if fields["sources_total"].(float64) != 2 {
		t.Fatalf("sources_total = %v, want 2", fields["sources_total"])
	}
	// Existing sold_by stays intact alongside dropped_by.
	sold, ok := fields["sold_by"].([]any)
	if !ok || len(sold) != 1 || fields["sold_by_total"].(float64) != 1 {
		t.Fatalf("sold_by = %v / total %v, want unchanged 1 row", fields["sold_by"], fields["sold_by_total"])
	}
	if got, ok := fields["buy_price"].(float64); !ok || int(got) != 7500 {
		t.Fatalf("buy_price = %v, want 7500", fields["buy_price"])
	}

	drop, ok := fields["dropped_by"].([]any)
	if !ok || len(drop) != 3 {
		t.Fatalf("fields.dropped_by = %v, want 3 rows", fields["dropped_by"])
	}
	if fields["dropped_by_total"].(float64) != 3 {
		t.Fatalf("dropped_by_total = %v, want 3", fields["dropped_by_total"])
	}
	wantIDs := []int{117, 1367, 2004}
	wantNames := []string{"Synthetic Dropper A", "Synthetic Dropper B", "Synthetic Dropper C"}
	wantChance := []int{1220, 0, 10000}
	for i, row := range drop {
		m := row.(map[string]any)
		if int(m["npc_id"].(float64)) != wantIDs[i] || m["name"] != wantNames[i] {
			t.Errorf("dropped_by[%d] = %v, want npc_id %d name %q", i, m, wantIDs[i], wantNames[i])
		}
		if int(m["chance_per_10000"].(float64)) != wantChance[i] {
			t.Errorf("dropped_by[%d] chance_per_10000 = %v, want %d", i, m["chance_per_10000"], wantChance[i])
		}
	}
	if fields["dropped_by_layer"] != "annot:foreverfraddons" {
		t.Errorf("dropped_by_layer = %v", fields["dropped_by_layer"])
	}
	if fields["dropped_by_build"] != "1.60.1.71542" {
		t.Errorf("dropped_by_build = %v (must be slice build, never 71619)", fields["dropped_by_build"])
	}
	if attr, _ := fields["dropped_by_attribution"].(string); !strings.Contains(attr, "foreverfraddons/forever-db") {
		t.Errorf("dropped_by_attribution = %v", fields["dropped_by_attribution"])
	}
	if fields["dropped_by_slice_build"] != "2026-12-29" {
		t.Errorf("dropped_by_slice_build = %v", fields["dropped_by_slice_build"])
	}
	if fields["dropped_by_source_commit"] != "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381" {
		t.Errorf("dropped_by_source_commit = %v", fields["dropped_by_source_commit"])
	}
	if src, _ := fields["dropped_by_source"].(string); !strings.HasSuffix(src, "/ drop") {
		t.Errorf("dropped_by_source = %v", fields["dropped_by_source"])
	}

	// Item with no dropped_by statement omits the keys (no fabricated empty list).
	code, body2, _ := doSectionParityReq(t, s, "GET", "/api/v1/items/2589")
	requireStatus(t, code, 200, "/api/v1/items/2589")
	fields2 := body2["fields"].(map[string]any)
	if _, present := fields2["dropped_by"]; present {
		t.Errorf("item 2589 unexpectedly exposes dropped_by: %v", fields2["dropped_by"])
	}
	if _, present := fields2["dropped_by_total"]; present {
		t.Errorf("item 2589 unexpectedly exposes dropped_by_total: %v", fields2["dropped_by_total"])
	}
}

func TestItemAPIDroppedByZeroChancePreservedRaw(t *testing.T) {
	s := newDropParityStore()
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/items/808")
	requireStatus(t, code, 200, "/api/v1/items/808")
	fields := body["fields"].(map[string]any)
	drop := fields["dropped_by"].([]any)
	found := false
	for _, row := range drop {
		m := row.(map[string]any)
		if int(m["npc_id"].(float64)) == 1367 {
			found = true
			if m["chance_per_10000"].(float64) != 0 {
				t.Errorf("zero-chance npc 1367 chance_per_10000 = %v, want 0 (rate unknown sentinel preserved)", m["chance_per_10000"])
			}
		}
	}
	if !found {
		t.Fatal("zero-chance npc 1367 missing from fields.dropped_by")
	}
}
