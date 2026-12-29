package askengine

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func acqStatement(kind, entityID, property, value, layer, source, build string) oracle2.StatementRow {
	return oracle2.StatementRow{
		Kind: kind, EntityID: entityID, Property: property, ValueJSON: value,
		Rank: "normal", Layer: layer, Source: source, TargetBuild: build,
	}
}

func acqSoldByJSON(npcIDs []int64) string {
	ids, _ := json.Marshal(npcIDs)
	return fmt.Sprintf(`{"npc_ids":%s,"count":%d,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`, ids, len(npcIDs))
}

func acqVendorStockJSON(itemID, stack, copper, buyPrice int64) string {
	return fmt.Sprintf(`[{"item_id":%d,"name":"Synthetic Item","stack":%d,"costs":{"6":%d},"client_buy_price":%d}]`,
		itemID, stack, copper, buyPrice)
}

func acqNamesMap(ids []int64) map[int64]string {
	out := map[int64]string{}
	for _, id := range ids {
		out[id] = fmt.Sprintf("Synthetic Vendor %d", id)
	}
	return out
}

// syntheticHeldVendors runs the shared oracle2 union over synthetic statements
// (the exact path every surface uses) so the Ask response reflects the union.
func syntheticHeldVendors(itemID int64, soldBy []int64, egVendors map[int64][]int64, extraSoldBy []oracle2.StatementRow) *oracle2.HeldVendorsForItem {
	var stmts []oracle2.StatementRow
	if soldBy != nil {
		stmts = append(stmts, acqStatement("item_source", fmt.Sprintf("%d", itemID), "sold_by",
			acqSoldByJSON(soldBy), "annot:foreverfraddons",
			"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", "1.60.1.71542"))
	}
	stmts = append(stmts, extraSoldBy...)
	var vendorStmts []oracle2.StatementRow
	for npcID, items := range egVendors {
		// One stock statement per vendor carrying every stock item.
		parts := make([]string, 0, len(items))
		for _, it := range items {
			parts = append(parts, fmt.Sprintf(`{"item_id":%d,"name":"Synthetic Item","stack":1,"costs":{"6":9},"client_buy_price":10}`, it))
		}
		vendorStmts = append(vendorStmts, acqStatement("vendor", fmt.Sprintf("%d", npcID), "stock",
			"["+strings.Join(parts, ",")+"]", "world:eglink", "eglink/vendors.json", "1.60.1.71542"))
	}
	names := map[int64]string{}
	for _, id := range soldBy {
		names[id] = fmt.Sprintf("Synthetic Vendor %d", id)
	}
	for id := range egVendors {
		if names[id] == "" {
			names[id] = fmt.Sprintf("Synthetic Vendor %d", id)
		}
	}
	hv := oracle2.HeldVendorsFromStatements(itemID, stmts, vendorStmts, names)
	return &hv
}

func assertNoWowhead(t *testing.T, label string, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("%s: marshal: %v", label, err)
	}
	if strings.Contains(strings.ToLower(string(raw)), "wowhead") {
		t.Errorf("%s: response contains forbidden wowhead string: %s", label, raw)
	}
}

func TestVendorsSoldByAskCountIsUnion10284Style(t *testing.T) {
	soldIDs := make([]int64, 0, 25)
	for i := int64(1); i <= 25; i++ {
		soldIDs = append(soldIDs, i)
	}
	// world:eglink observed 2 of the 25 (subset) plus a vendor that only
	// stocks 110284 (substring of 10284 — must never be counted).
	hv := syntheticHeldVendors(10284, soldIDs, map[int64][]int64{
		5:  {10284},
		25: {10284},
		99: {110284},
	}, nil)
	if len(hv.Rows) != 25 {
		t.Fatalf("union rows = %d, want 25", len(hv.Rows))
	}

	item := &RecordData{Kind: "item", ID: 10284, Name: "Simple Flour",
		Fields: map[string]any{"buy_price": int64(7500)}}
	resp := vendorSoldByResponse(item, hv, "1.60.1.71619")
	resp.Query = "who sells item 10284?"
	main, body := Headline(*resp)

	if resp.Status != "answered" || resp.Intent != "vendors.sold_by" {
		t.Fatalf("status/intent = %s/%s, want answered/vendors.sold_by", resp.Status, resp.Intent)
	}
	if main != "25 vendors sell Simple Flour" {
		t.Errorf("main = %q, want %q", main, "25 vendors sell Simple Flour")
	}
	if strings.Contains(main, "2 vendors") {
		t.Errorf("main still reports EG-only count: %q", main)
	}
	if strings.Contains(body, "2 vendors") {
		t.Errorf("body reports EG-only count: %q", body)
	}
	if n, ok := mapSliceLen(resp.Fields["sold_by_count"]); !ok || n != 25 {
		t.Errorf("fields.sold_by_count = %v, want 25", resp.Fields["sold_by_count"])
	}
	if n, ok := mapSliceLen(resp.Fields["in_sold_by_count"]); !ok || n != 25 {
		t.Errorf("fields.in_sold_by_count = %v, want 25", resp.Fields["in_sold_by_count"])
	}
	if n, ok := mapSliceLen(resp.Fields["eg_observed_count"]); !ok || n != 2 {
		t.Errorf("fields.eg_observed_count = %v, want 2", resp.Fields["eg_observed_count"])
	}
	if resp.View == nil || resp.View.TotalMatch == nil || *resp.View.TotalMatch != 25 || len(resp.View.Rows) != 25 {
		t.Fatalf("view total/rows mismatch: view=%+v", resp.View)
	}
	for _, r := range resp.View.Rows {
		if id, ok := mapInt(r, "npc_id"); ok && id == 99 {
			t.Errorf("vendor 99 (stocks 110284 only) leaked into union rows: %v", r)
		}
	}
	rowByID := map[int64]map[string]any{}
	for _, r := range resp.View.Rows {
		if id, ok := mapInt(r, "npc_id"); ok {
			rowByID[id] = r
		}
	}
	if r := rowByID[1]; r == nil || r["in_sold_by"] != true || r["eg_observed"] != false || r["href"] != "/npcs/1" {
		t.Errorf("sold_by-only row npc 1 = %v, want in_sold_by=true eg_observed=false href=/npcs/1", r)
	}
	if r := rowByID[5]; r == nil || r["in_sold_by"] != true || r["eg_observed"] != true || r["href"] != "/vendors/5" {
		t.Errorf("EG observed row npc 5 = %v, want both flags + /vendors/5", r)
	}
	for _, want := range []string{
		"annot:foreverfraddons item_source.sold_by",
		"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
		"world:eglink observed vendor stock",
		"CC BY 4.0",
		"not a complete in-game census",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q: %q", want, body)
		}
	}
	if len(resp.Layers) != 2 {
		t.Errorf("layers = %+v, want 2 (annot:foreverfraddons + world:eglink)", resp.Layers)
	}
	assertNoWowhead(t, "vendors.sold_by", resp)

	// Name-variant wording draws the same union count.
	resp2 := vendorSoldByResponse(item, hv, "1.60.1.71619")
	resp2.Query = "where can I buy item 10284?"
	main2, _ := Headline(*resp2)
	if main2 != main {
		t.Errorf("where-can-I-buy main = %q, want same %q", main2, main)
	}
}

func TestVendorsSoldByAskUnionEGExtraNPC(t *testing.T) {
	hv := syntheticHeldVendors(2320, []int64{10, 20}, map[int64][]int64{
		20: {2320},
		99: {2320},
	}, nil)
	if len(hv.Rows) != 3 {
		t.Fatalf("union rows = %d, want 3", len(hv.Rows))
	}
	item := &RecordData{Kind: "item", ID: 2320, Name: "Coarse Thread", Fields: map[string]any{"buy_price": int64(10)}}
	resp := vendorSoldByResponse(item, hv, "1.60.1.71619")
	resp.Query = "who sells coarse thread?"
	main, _ := Headline(*resp)
	if main != "3 vendors sell Coarse Thread" {
		t.Errorf("main = %q, want 3 vendors (sold_by 2 + EG extra 1)", main)
	}
	if n, ok := mapSliceLen(resp.Fields["sold_by_count"]); !ok || n != 3 {
		t.Errorf("sold_by_count = %v, want 3", resp.Fields["sold_by_count"])
	}
	if n, ok := mapSliceLen(resp.Fields["eg_observed_count"]); !ok || n != 2 {
		t.Errorf("eg_observed_count = %v, want 2", resp.Fields["eg_observed_count"])
	}
	found99 := false
	for _, r := range resp.View.Rows {
		if id, _ := mapInt(r, "npc_id"); id == 99 {
			found99 = true
			if r["in_sold_by"] != false || r["eg_observed"] != true {
				t.Errorf("npc 99 flags = %v, want in_sold_by=false eg_observed=true", r)
			}
		}
	}
	if !found99 {
		t.Error("EG-only vendor 99 missing from union view rows")
	}
	assertNoWowhead(t, "vendors.sold_by extra", resp)
}

func TestVendorsSoldByAskEGOnlyCitesOnlyEGLink(t *testing.T) {
	hv := syntheticHeldVendors(777, nil, map[int64][]int64{42: {777}}, nil)
	resp := vendorSoldByResponse(&RecordData{Kind: "item", ID: 777, Name: "EG Only Item"}, hv, "1.60.1.71619")
	resp.Query = "who sells item 777?"
	main, body := Headline(*resp)
	if main != "1 vendors sell EG Only Item" && main != "1 vendor(s) sell EG Only Item" {
		// main is "%d vendors sell %s" today; accept either wording only if it carries 1.
		if !strings.Contains(main, "1 ") || !strings.Contains(main, "EG Only Item") {
			t.Errorf("main = %q, want a 1-vendor headline", main)
		}
	}
	if strings.Contains(body, "annot:foreverfraddons item_source.sold_by") {
		t.Errorf("EG-only body must not claim sold_by contribution: %q", body)
	}
	if !strings.Contains(body, "world:eglink observed vendor stock") || !strings.Contains(body, "CC BY 4.0") {
		t.Errorf("EG-only body missing world:eglink attribution: %q", body)
	}
	assertNoWowhead(t, "vendors.sold_by eg-only", resp)
}

func TestVendorsSoldByAskEmptyIsHonestPartial(t *testing.T) {
	hv := syntheticHeldVendors(19019, nil, nil, nil)
	resp := vendorSoldByResponse(&RecordData{Kind: "item", ID: 19019, Name: "Thunderfury", Fields: map[string]any{"buy_price": int64(0)}}, hv, "1.60.1.71619")
	resp.Query = "who sells item 19019?"
	main, body := Headline(*resp)
	if resp.Status != "partial" || resp.Reason != "sold_by_not_recorded" {
		t.Fatalf("status/reason = %s/%s, want partial/sold_by_not_recorded", resp.Status, resp.Reason)
	}
	if len(resp.Missing) != 1 || resp.Missing[0] != "sold_by" {
		t.Errorf("missing = %v, want [sold_by]", resp.Missing)
	}
	if !strings.Contains(main, "No recorded vendor") {
		t.Errorf("main = %q, want honest no-vendor wording", main)
	}
	if !strings.Contains(body, "0 vendors recorded in the held vendor layers") {
		t.Errorf("body = %q, want zero-vendor layer note", body)
	}
	if resp.View == nil || len(resp.View.Rows) != 0 {
		t.Errorf("empty vendor view rows = %v, want none", resp.View)
	}
	assertNoWowhead(t, "vendors.sold_by empty", resp)
}

func syntheticDroppedByCounts(n int) *heldDropCounts {
	counts := &heldDropCounts{
		Availability:           "available",
		DroppedByDeclaredCount: n,
		DroppedByAttribution:   oracle2.ForeverFraddonsAttribution,
		DroppedBySource:        "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop",
		DroppedByBuild:         "1.60.1.71542",
		DroppedBySliceBuild:    "2026-12-29",
	}
	for i := 0; i < n; i++ {
		chance := int64(0)
		if i == 0 {
			chance = 8600
		} else if i == 1 {
			chance = 12
		}
		name := ""
		if i < 5 {
			name = fmt.Sprintf("Synthetic Dropper %c", 'A'+rune(i))
		}
		counts.DroppedBy = append(counts.DroppedBy, heldDropNPC{
			NPCID: int64(1301 + i), Name: name, ChancePer10000: chance,
		})
	}
	return counts
}

func TestItemSourcesAskDroppedByAnsweredCountAndNeverNoSource(t *testing.T) {
	counts := syntheticDroppedByCounts(64)
	item := &RecordData{Kind: "item", ID: 100, Name: "Synthetic Item 100"}
	resp := itemSourcesResponse(item, counts)
	resp.Query = "what drops item 100?"
	main, body := Headline(*resp)

	if resp.Status != "answered" || resp.Reason != "" {
		t.Fatalf("status/reason = %q/%q, want answered/\"\" (dropped_by rows exist)", resp.Status, resp.Reason)
	}
	if n, ok := mapSliceLen(resp.Fields["dropped_by_count"]); !ok || n != 64 {
		t.Errorf("fields.dropped_by_count = %v, want 64", resp.Fields["dropped_by_count"])
	}
	if n, ok := mapSliceLen(resp.Fields["dropped_by_declared_count"]); !ok || n != 64 {
		t.Errorf("fields.dropped_by_declared_count = %v, want 64", resp.Fields["dropped_by_declared_count"])
	}
	if resp.View == nil || resp.View.DroppedByTotal == nil || *resp.View.DroppedByTotal != 64 {
		t.Fatalf("view.dropped_by_total = %+v, want 64", resp.View)
	}
	if len(resp.View.DroppedBy) != droppedBySampleCap {
		t.Errorf("view dropped_by sample len = %d, want sample cap %d", len(resp.View.DroppedBy), droppedBySampleCap)
	}
	if resp.View.Availability != "available" {
		t.Errorf("availability = %q, want available (not empty when dropped_by exists)", resp.View.Availability)
	}
	if !strings.Contains(main, "64 drop NPCs") {
		t.Errorf("main = %q, want 64 drop NPCs", main)
	}
	for _, want := range []string{
		"64 loot-drop NPC(s) recorded",
		"annot:foreverfraddons",
		"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
		"Synthetic Dropper A (#1301) — 86%",
		"rate unknown",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q: %q", want, body)
		}
	}
	if strings.Contains(body, "No drop source recorded") || strings.Contains(main, "No drop source recorded") {
		t.Errorf("answered dropped_by answer must never say No drop source recorded: main=%q body=%q", main, body)
	}
	if strings.Contains(body, "0%") {
		t.Errorf("body renders 0%% for an unknown chance: %q", body)
	}
	if strings.Contains(main, "0 designed, 0 recorded") && !strings.Contains(main, "64 drop NPCs") {
		t.Errorf("main misstates the drop count: %q", main)
	}
	assertNoWowhead(t, "item.sources dropped_by", resp)

	// Drop-specific phrasing variants all carry the same drop count.
	for _, q := range []string{"where does item 100 drop?", "who drops item 100?", "drop sources for item 100?"} {
		r := itemSourcesResponse(item, counts)
		r.Query = q
		m, _ := Headline(*r)
		if !strings.Contains(m, "64 drop NPCs") {
			t.Errorf("%q: main = %q, want 64 drop NPCs", q, m)
		}
	}

	// General "where can I get" phrasing also reports the drop count.
	gen := itemSourcesResponse(item, counts)
	gen.Query = "where can I get item 100?"
	gm, gb := Headline(*gen)
	if !strings.Contains(gm, "Sources for") || !strings.Contains(gm, "64 drop NPCs") {
		t.Errorf("general phrasing main = %q, want drop count", gm)
	}
	if !strings.Contains(gb, "64 loot-drop NPC(s) recorded") {
		t.Errorf("general phrasing body = %q, want drop rows", gb)
	}
}

func TestItemSourcesAskAllZeroHonestPartial(t *testing.T) {
	counts := &heldDropCounts{Availability: "empty"}
	resp := itemSourcesResponse(&RecordData{Kind: "item", ID: 2770, Name: "Copper Ore"}, counts)
	resp.Query = "where can I get copper ore?"
	main, body := Headline(*resp)

	if resp.Status != "partial" || resp.Reason != "drop_sources_not_recorded" {
		t.Fatalf("status/reason = %q/%q, want partial/drop_sources_not_recorded", resp.Status, resp.Reason)
	}
	if len(resp.Missing) != 1 || resp.Missing[0] != "drop_sources" {
		t.Errorf("missing = %v, want [drop_sources]", resp.Missing)
	}
	if !strings.Contains(main, "0 designed, 0 recorded") {
		t.Errorf("main = %q, want honest 0/0 drop counts", main)
	}
	if !strings.Contains(body, "No drop source recorded") || !strings.Contains(body, "not a claim that the item does not drop") {
		t.Errorf("body = %q, want honest empty note", body)
	}
	if resp.View == nil || resp.View.DroppedByTotal == nil || *resp.View.DroppedByTotal != 0 {
		t.Errorf("view.dropped_by_total = %+v, want 0", resp.View)
	}
	if n, ok := mapSliceLen(resp.Fields["dropped_by_count"]); !ok || n != 0 {
		t.Errorf("fields.dropped_by_count = %v, want 0", resp.Fields["dropped_by_count"])
	}
	if n, ok := mapSliceLen(resp.Fields["sold_by_count"]); !ok || n != 0 {
		t.Errorf("fields.sold_by_count = %v, want 0", resp.Fields["sold_by_count"])
	}
	assertNoWowhead(t, "item.sources empty", resp)
}

func TestItemSourcesAskGeneralGetIncludesSoldByVendorCount(t *testing.T) {
	counts := &heldDropCounts{Availability: "empty", SoldByVendors: 25}
	resp := itemSourcesResponse(&RecordData{Kind: "item", ID: 10284, Name: "Simple Flour"}, counts)
	resp.Query = "where can I get item 10284?"
	main, body := Headline(*resp)

	if n, ok := mapSliceLen(resp.Fields["sold_by_count"]); !ok || n != 25 {
		t.Errorf("fields.sold_by_count = %v, want 25", resp.Fields["sold_by_count"])
	}
	if resp.View == nil || resp.View.SoldByTotal == nil || *resp.View.SoldByTotal != 25 {
		t.Errorf("view.sold_by_total = %+v, want 25", resp.View)
	}
	if !strings.Contains(main, "25 vendors") {
		t.Errorf("main = %q, want the 25 vendor count", main)
	}
	if !strings.Contains(body, "25 vendor NPC(s) sell") {
		t.Errorf("body = %q, want vendor count for general get phrasing", body)
	}
	if !strings.Contains(body, "No drop source recorded") {
		t.Errorf("body = %q, want honest no-drop note when drop rows are all zero", body)
	}
	// Drop-state honesty is unchanged: no drop rows -> partial.
	if resp.Status != "partial" || resp.Reason != "drop_sources_not_recorded" {
		t.Errorf("status/reason = %s/%s, want partial/drop_sources_not_recorded", resp.Status, resp.Reason)
	}
	assertNoWowhead(t, "item.sources general get", resp)
}

func TestItemSourcesAskDesignedRecordedPreservedAlongsideDroppedBy(t *testing.T) {
	counts := &heldDropCounts{
		Availability:           "partial",
		Designed:               []dropSource{{SourceKind: "npc", SourceID: 68, Chance: nil, Layer: "world:polestar"}},
		DesignedWithChance:     0,
		Recorded:               []dropSource{{SourceKind: "npc", SourceID: 1784, Chance: floatPtr(100), Layer: "world:eglink"}},
		RecordedBaseSources:    66,
		DroppedByDeclaredCount: 2,
		DroppedBy: []heldDropNPC{
			{NPCID: 1, Name: "Dropper One", ChancePer10000: 0},
			{NPCID: 2, Name: "Dropper Two", ChancePer10000: 8600},
		},
	}
	resp := itemSourcesResponse(&RecordData{Kind: "item", ID: 14047, Name: "Runecloth"}, counts)
	resp.Query = "where does item 14047 drop?"
	main, body := Headline(*resp)
	if resp.Status != "partial" {
		t.Errorf("status = %q, want partial (designed chance gap preserved)", resp.Status)
	}
	if n, _ := mapSliceLen(resp.Fields["designed_count"]); n != 1 {
		t.Errorf("designed_count = %d, want 1", n)
	}
	if n, _ := mapSliceLen(resp.Fields["recorded_rows"]); n != 1 {
		t.Errorf("recorded_rows = %d, want 1", n)
	}
	if n, _ := mapSliceLen(resp.Fields["dropped_by_count"]); n != 2 {
		t.Errorf("dropped_by_count = %d, want 2", n)
	}
	if !strings.Contains(main, "2 drop NPCs") || !strings.Contains(main, "1 designed, 1 recorded") {
		t.Errorf("main = %q, want both dropped_by and designed/recorded counts", main)
	}
	if !strings.Contains(body, "rate unknown") || !strings.Contains(body, "86%") {
		t.Errorf("body = %q, want both rate unknown and 86%% labels", body)
	}
	if !strings.Contains(body, "chance_not_recorded") {
		t.Errorf("body = %q, want existing designed-chance gap preserved", body)
	}
}

func floatPtr(v float64) *float64 { return &v }
