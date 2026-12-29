package oracle2

import (
	"encoding/json"
	"testing"
)

func acqSoldByStmt(itemID, value, layer, source, build string) StatementRow {
	return StatementRow{
		Kind: "item_source", EntityID: itemID, Property: "sold_by",
		ValueJSON: value, Rank: "normal", Layer: layer, Source: source, TargetBuild: build,
	}
}

func acqVendorStockStmt(npcID, value string) StatementRow {
	return StatementRow{
		Kind: "vendor", EntityID: npcID, Property: "stock",
		ValueJSON: value, Rank: "normal", Layer: "world:eglink",
		Source: "eglink/vendors.json", TargetBuild: "1.60.1.71542",
	}
}

const acqSoldBy10284 = `{"npc_ids":[30,10,20,10],"count":3,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`

func TestHeldVendorsFromStatementsDedupWhenEGSubsetOfSoldBy(t *testing.T) {
	// 10284-style: sold_by carries 3 NPCs; world:eglink observed 2 of them.
	// The union must be 3 (never the 2 EG-only rows) and both flags set.
	sold := []StatementRow{acqSoldByStmt("10284", acqSoldBy10284, "annot:foreverfraddons",
		"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", "1.60.1.71542")}
	// Vendor 10 also stocks 110284; the exact item match must pick 10284 only.
	stock10 := `[{"item_id":110284,"name":"Other","stack":9,"costs":{"6":99}},` +
		`{"item_id":10284,"name":"Simple Flour","stack":5,"costs":{"6":23},"entry_sources":1,"client_buy_price":25,"price_key5_match":true}]`
	stock20 := `[{"item_id":10284,"name":"Simple Flour","stack":1,"costs":{"5":10},"entry_sources":2,"client_buy_price":12,"price_key5_match":false}]`
	vendor := []StatementRow{acqVendorStockStmt("10", stock10), acqVendorStockStmt("20", stock20)}
	names := map[int64]string{10: "Vendor A", 20: "Vendor B", 30: "Vendor C"}

	res := HeldVendorsFromStatements(10284, sold, vendor, names)
	if len(res.Rows) != 3 {
		t.Fatalf("union rows = %d, want 3 (EG subset of sold_by must not shrink the union): %+v", len(res.Rows), res.Rows)
	}
	if got := res.NPCIDs(); len(got) != 3 || got[0] != 10 || got[1] != 20 || got[2] != 30 {
		t.Fatalf("sorted union ids = %v, want [10 20 30]", got)
	}
	byID := map[int64]HeldVendorForItemRow{}
	for _, r := range res.Rows {
		byID[r.NPCID] = r
	}
	if !byID[10].InSoldBy || !byID[10].EGObserved {
		t.Errorf("npc 10 flags = in_sold_by:%v eg_observed:%v, want both true", byID[10].InSoldBy, byID[10].EGObserved)
	}
	if byID[10].Name != "Vendor A" {
		t.Errorf("npc 10 name = %q, want Vendor A", byID[10].Name)
	}
	if byID[10].Stack == nil || *byID[10].Stack != 5 || byID[10].ClientBuyPrice == nil || *byID[10].ClientBuyPrice != 25 {
		t.Errorf("npc 10 EG details lost: stack=%v buy=%v", byID[10].Stack, byID[10].ClientBuyPrice)
	}
	if byID[10].Costs["6"] != 23 {
		t.Errorf("npc 10 costs = %v, want 6:23", byID[10].Costs)
	}
	if byID[10].PriceKey5Match == nil || *byID[10].PriceKey5Match != true {
		t.Errorf("npc 10 price_key5_match lost: %v", byID[10].PriceKey5Match)
	}
	if byID[20].Stack == nil || *byID[20].Stack != 1 {
		t.Errorf("npc 20 stack = %v, want 1", byID[20].Stack)
	}
	if !byID[30].InSoldBy || byID[30].EGObserved {
		t.Errorf("npc 30 flags = in_sold_by:%v eg_observed:%v, want true/false", byID[30].InSoldBy, byID[30].EGObserved)
	}
	if res.InSoldByTotal != 3 || res.EGObservedTotal != 2 || res.EGRows != 2 {
		t.Errorf("totals = sold_by:%d eg_observed:%d eg_rows:%d, want 3/2/2", res.InSoldByTotal, res.EGObservedTotal, res.EGRows)
	}
	if !res.HasSoldBy || res.SoldByLayer != "annot:foreverfraddons" || res.SoldByBuild != "1.60.1.71542" {
		t.Errorf("sold_by provenance = %+v", res)
	}
	if res.SoldByAttribution == "" || res.SoldBySliceBuild != "2026-12-29" ||
		res.SoldBySourceCommit != "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381" {
		t.Errorf("sold_by attribution/commit lost: %+v", res)
	}
	if res.SoldByDeclaredCount != 3 {
		t.Errorf("sold_by declared count = %d, want 3", res.SoldByDeclaredCount)
	}
	if res.EGBuild != "1.60.1.71542" || res.EGSource != "eglink/vendors.json" {
		t.Errorf("EG provenance = build %q source %q", res.EGBuild, res.EGSource)
	}
}

func TestHeldVendorsFromStatementsUnionEGAddsExtraNPC(t *testing.T) {
	sold := []StatementRow{acqSoldByStmt("2320", `{"npc_ids":[20,10],"count":2}`, "annot:foreverfraddons", "vend", "1.60.1.71542")}
	stock := []StatementRow{
		acqVendorStockStmt("20", `[{"item_id":2320,"name":"Coarse Thread","stack":1,"costs":{"6":9}}]`),
		acqVendorStockStmt("99", `[{"item_id":2320,"name":"Coarse Thread","stack":1,"costs":{"6":9}}]`),
	}
	res := HeldVendorsFromStatements(2320, sold, stock, nil)
	if len(res.Rows) != 3 {
		t.Fatalf("union rows = %d, want 3 (EG adds an NPC outside sold_by): %+v", len(res.Rows), res.Rows)
	}
	got := res.NPCIDs()
	if got[0] != 10 || got[1] != 20 || got[2] != 99 {
		t.Fatalf("sorted ids = %v, want [10 20 99]", got)
	}
	last := res.Rows[2]
	if last.InSoldBy || !last.EGObserved {
		t.Errorf("npc 99 flags = in_sold_by:%v eg_observed:%v, want false/true", last.InSoldBy, last.EGObserved)
	}
	if last.Name != "NPC 99" {
		t.Errorf("unresolved name fallback = %q, want NPC 99", last.Name)
	}
	if res.InSoldByTotal != 2 || res.EGObservedTotal != 2 || res.EGRows != 2 {
		t.Errorf("totals = sold_by:%d eg_observed:%d eg_rows:%d, want 2/2/2", res.InSoldByTotal, res.EGObservedTotal, res.EGRows)
	}
}

func TestHeldVendorsFromStatementsExactItemIDNoSubstringMatch(t *testing.T) {
	// 110284 contains "10284" as a substring: a LIKE '%10284%' query would
	// wrongly treat vendor 55 as selling item 10284. Exact numeric membership
	// must not match.
	sold := []StatementRow{acqSoldByStmt("10284", `{"npc_ids":[10],"count":1}`, "annot:foreverfraddons", "vend", "1.60.1.71542")}
	stock := []StatementRow{
		acqVendorStockStmt("55", `[{"item_id":110284,"name":"Wrong Item","stack":1}]`),
		acqVendorStockStmt("56", `[{"item_id":"102840","name":"Wrong String","stack":1}]`),
	}
	res := HeldVendorsFromStatements(10284, sold, stock, nil)
	if len(res.Rows) != 1 || res.Rows[0].NPCID != 10 {
		t.Fatalf("union rows = %+v, want only npc 10 (no substring false match on 110284)", res.Rows)
	}
	if res.EGObservedTotal != 0 || res.EGRows != 0 {
		t.Errorf("EG rows = %d/%d, want 0 (substring ids must not match)", res.EGObservedTotal, res.EGRows)
	}
	if res.Rows[0].EGObserved {
		t.Error("npc 10 marked eg_observed from an unrelated vendor stock row")
	}

	// A sold_by statement filed under a different item id is never applied.
	otherSold := []StatementRow{acqSoldByStmt("110284", `{"npc_ids":[10,77],"count":2}`, "annot:foreverfraddons", "vend", "1.60.1.71542")}
	res2 := HeldVendorsFromStatements(10284, otherSold, nil, nil)
	if len(res2.Rows) != 0 || res2.HasSoldBy {
		t.Fatalf("sold_by for 110284 leaked into item 10284: %+v", res2)
	}
}

func TestHeldVendorsFromStatementsDoubleEncodedStock(t *testing.T) {
	// Legacy double-encoded value_json strings must decode like arrays.
	inner := `[{"item_id":10284,"name":"Simple Flour","stack":2}]`
	raw, _ := json.Marshal(inner)
	sold := []StatementRow{acqSoldByStmt("10284", `{"npc_ids":[10],"count":1}`, "annot:foreverfraddons", "vend", "1.60.1.71542")}
	stock := []StatementRow{acqVendorStockStmt("10", string(raw))}
	res := HeldVendorsFromStatements(10284, sold, stock, nil)
	if len(res.Rows) != 1 || !res.Rows[0].InSoldBy || !res.Rows[0].EGObserved {
		t.Fatalf("double-encoded vendor stock not decoded: %+v", res.Rows)
	}
}

func TestParseDroppedByValueCountCrossCheck(t *testing.T) {
	payload := `{"npcs":[{"npc_id":2004,"chance_per_10000":10000},{"npc_id":117,"chance_per_10000":1220},{"npc_id":1367,"chance_per_10000":0},{"npc_id":117,"chance_per_10000":5}],"count":3,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	parsed, ok := ParseDroppedByValue(payload)
	if !ok {
		t.Fatal("ParseDroppedByValue rejected a valid payload")
	}
	if len(parsed.NPCs) != 3 {
		t.Fatalf("unique npc entries = %d, want 3 (duplicate npc dropped)", len(parsed.NPCs))
	}
	if parsed.DeclaredCount != 3 {
		t.Errorf("declared count = %d, want 3", parsed.DeclaredCount)
	}
	if parsed.DuplicateCount != 1 {
		t.Errorf("duplicate count = %d, want 1", parsed.DuplicateCount)
	}
	if parsed.NPCs[0].NPCID != 117 || parsed.NPCs[1].NPCID != 1367 || parsed.NPCs[2].NPCID != 2004 {
		t.Fatalf("entries not sorted by npc_id: %+v", parsed.NPCs)
	}
	if parsed.NPCs[0].ChancePer10000 != 1220 || parsed.NPCs[1].ChancePer10000 != 0 || parsed.NPCs[2].ChancePer10000 != 10000 {
		t.Errorf("chances not preserved (first occurrence wins): %+v", parsed.NPCs)
	}
	if parsed.Attribution == "" || parsed.SliceBuild != "2026-12-29" || parsed.SourceCommit == "" {
		t.Errorf("provenance lost: %+v", parsed)
	}

	if _, ok := ParseDroppedByValue(`{"npcs":[],"count":0}`); ok {
		t.Error("empty npcs list must not parse as held drop rows")
	}
	if _, ok := ParseDroppedByValue(`not-json`); ok {
		t.Error("invalid JSON must not parse")
	}
}

func TestDropChanceTextUnknownNeverZeroPercent(t *testing.T) {
	cases := []struct {
		raw  int64
		want string
	}{
		{0, "rate unknown"},
		{-1, "rate unknown"},
		{1, "0.01%"},
		{50, "0.5%"},
		{8600, "86%"},
		{2416, "24.16%"},
		{10000, "100%"},
	}
	for _, tc := range cases {
		if got := DropChanceText(tc.raw); got != tc.want {
			t.Errorf("DropChanceText(%d) = %q, want %q", tc.raw, got, tc.want)
		}
	}
	if DropChanceText(0) == "0%" {
		t.Error("zero chance must never format as 0%")
	}
}
