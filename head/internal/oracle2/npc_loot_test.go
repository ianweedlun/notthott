package oracle2

import (
	"encoding/json"
	"strings"
	"testing"
)

func npcLootDropStmt(itemID int64, npcsJSON string) StatementRow {
	return StatementRow{
		GUID: "drop:" + itoa64(itemID), Kind: "item_source", EntityID: itoa64(itemID),
		Property: "dropped_by",
		ValueJSON: `{"npcs":` + npcsJSON + `,"count":3,` +
			`"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",` +
			`"source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop",` +
			`"target_build":"1.60.1.71542","slice_build":"2026-12-29",` +
			`"source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`,
		Rank: "normal", Layer: "annot:foreverfraddons",
		Source:      "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop",
		TargetBuild: "1.60.1.71542",
	}
}

func itoa64(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func f64p(v float64) *float64 { return &v }

// TestNPCLootUnionDedupFlagsAndRates pins the shared union contract: one row
// per item_id sorted ascending, both flags true on an overlap row carrying the
// dropped_by chance, chance_per_10000 == 0 renders "rate unknown" (never
// "0%"), positive chance formats exactly via DropChanceText, and designed-only
// rows never invent a chance_per_10000 or a drop rate.
func TestNPCLootUnionDedupFlagsAndRates(t *testing.T) {
	stmts := []StatementRow{
		npcLootDropStmt(10, `[{"npc_id":4306,"chance_per_10000":8600}]`),
		npcLootDropStmt(11, `[{"npc_id":4306,"chance_per_10000":0}]`),
		npcLootDropStmt(12, `[{"npc_id":4306,"chance_per_10000":2500}]`),
		// Other NPC only: never leaks into 4306's union.
		npcLootDropStmt(99, `[{"npc_id":9999,"chance_per_10000":1000}]`),
	}
	designed := []NPCLootDesignedRow{
		{ItemID: 10, Origin: "designed", Chance: f64p(30), Layer: "world:polestar", Build: "1.60.1.71346", Source: "world:polestar item_source"},
		{ItemID: 13, Origin: "designed", Chance: f64p(0.4), Layer: "world:polestar", Build: "1.60.1.71346", Source: "world:polestar item_source"},
		{ItemID: 14, Origin: "recorded", Layer: "world:eglink", Build: "1.60.1.71542", Source: "world:eglink loot"},
		// Duplicate designed row for item 10 must not create a second union row.
		{ItemID: 10, Origin: "designed", Chance: f64p(30), Layer: "world:polestar", Build: "1.60.1.71346", Source: "world:polestar item_source"},
	}
	names := map[int64]string{10: "Synthetic A", 11: "Synthetic B", 12: "Synthetic C", 13: "Synthetic D", 14: "Synthetic E"}
	res := NPCLootForNPCFromStatements(4306, stmts, designed, names)
	if len(res.Rows) != 5 {
		t.Fatalf("union rows = %d, want 5 (ids 10,11,12,13,14): %+v", len(res.Rows), res.Rows)
	}
	if res.DroppedByTotal != 3 || res.DesignedTotal != 3 || res.DesignedOnlyTotal != 2 || res.BothTotal != 1 {
		t.Errorf("totals dropped=%d designed=%d designed_only=%d both=%d, want 3/3/2/1",
			res.DroppedByTotal, res.DesignedTotal, res.DesignedOnlyTotal, res.BothTotal)
	}
	byID := map[int64]NPCLootRow{}
	for _, r := range res.Rows {
		byID[r.ItemID] = r
	}
	// Sorted ascending by item_id.
	for i := 1; i < len(res.Rows); i++ {
		if res.Rows[i-1].ItemID >= res.Rows[i].ItemID {
			t.Errorf("rows not sorted ascending: %d then %d", res.Rows[i-1].ItemID, res.Rows[i].ItemID)
		}
	}
	// Overlap row 10: both flags, dropped_by chance carried, 8600 -> 86%.
	r10 := byID[10]
	if !r10.InDroppedBy || !r10.Designed {
		t.Errorf("row 10 flags in_dropped_by=%v designed=%v, want both true", r10.InDroppedBy, r10.Designed)
	}
	if r10.ChancePer10000 == nil || *r10.ChancePer10000 != 8600 {
		t.Errorf("row 10 chance_per_10000 = %v, want 8600", r10.ChancePer10000)
	}
	if r10.RateText != "86%" {
		t.Errorf("row 10 rate = %q, want 86%%", r10.RateText)
	}
	if r10.OriginKey() != "dropped_by+designed" {
		t.Errorf("row 10 origin key = %q", r10.OriginKey())
	}
	// Zero-chance dropped_by row: "rate unknown", never "0%".
	r11 := byID[11]
	if r11.ChancePer10000 == nil || *r11.ChancePer10000 != 0 {
		t.Errorf("row 11 chance = %v, want 0", r11.ChancePer10000)
	}
	if r11.RateText != "rate unknown" {
		t.Errorf("row 11 rate = %q, want rate unknown", r11.RateText)
	}
	if strings.Contains(r11.RateText, "0%") {
		t.Errorf("row 11 rate must never render 0%%: %q", r11.RateText)
	}
	// Positive chance 2500 -> 25%.
	if byID[12].RateText != "25%" {
		t.Errorf("row 12 rate = %q, want 25%%", byID[12].RateText)
	}
	// Designed-only row: no chance_per_10000, no drop-roll rate invented.
	r13 := byID[13]
	if !r13.Designed || r13.InDroppedBy {
		t.Errorf("row 13 flags designed=%v in_dropped_by=%v, want designed-only", r13.Designed, r13.InDroppedBy)
	}
	if r13.ChancePer10000 != nil {
		t.Errorf("row 13 chance_per_10000 = %v, want nil (never fabricated)", *r13.ChancePer10000)
	}
	if r13.RateText != NPCLootDesignedOnlyRateText {
		t.Errorf("row 13 rate = %q, want %q", r13.RateText, NPCLootDesignedOnlyRateText)
	}
	row13API := r13.APIRow()
	if _, present := row13API["chance_per_10000"]; present {
		t.Errorf("designed-only APIRow must omit chance_per_10000: %v", row13API)
	}
	if row13API["rate"] != NPCLootDesignedOnlyRateText {
		t.Errorf("designed-only APIRow rate = %v", row13API["rate"])
	}
	if r14 := byID[14]; r14.RateText != NPCLootDesignedOnlyRateText || r14.OriginKey() != "recorded" {
		t.Errorf("recorded-only row 14 = %+v", r14)
	}
	// Metadata/provenance.
	if !res.HasDroppedBy || res.DroppedByBuild != "1.60.1.71542" || res.DroppedByAttribution == "" {
		t.Errorf("dropped_by metadata = %+v", res)
	}
	if !strings.Contains(res.AttributionText(), "GPL-3.0") || !strings.Contains(res.AttributionText(), "CC BY-SA 4.0") {
		t.Errorf("attribution = %q", res.AttributionText())
	}
	layers := res.LayerNames()
	if len(layers) != 2 || layers[0] != "annot:foreverfraddons" || layers[1] != "world:polestar" {
		t.Errorf("layers = %v, want [annot:foreverfraddons world:polestar]", layers)
	}
	if res.TargetBuild() != "1.60.1.71542" {
		t.Errorf("target build = %q", res.TargetBuild())
	}

	// JSON encoding must never contain "0%" as a rendered drop rate.
	raw, _ := json.Marshal(res.APIRows())
	if strings.Contains(string(raw), `"rate":"0%"`) {
		t.Errorf("union rows rendered a 0%% rate: %s", string(raw))
	}
}

// TestNPCLootEmptyAndDesignedOnly exercises the zero-row and designed-only
// paths: an NPC with no rows yields an empty slice; a designed-only NPC has no
// dropped_by metadata and every row carries "no held drop rate".
func TestNPCLootEmptyAndDesignedOnly(t *testing.T) {
	empty := NPCLootForNPCFromStatements(288, nil, nil, nil)
	if len(empty.Rows) != 0 || empty.DroppedByTotal != 0 || empty.DesignedTotal != 0 {
		t.Errorf("empty union = %+v, want 0 rows", empty)
	}
	if len(empty.LayerNames()) != 0 || empty.AttributionText() != "" {
		t.Errorf("empty union layers/attribution = %v / %q", empty.LayerNames(), empty.AttributionText())
	}

	des := []NPCLootDesignedRow{
		{ItemID: 7910, Origin: "designed", Chance: f64p(0.4), Layer: "world:polestar", Build: "1.60.1.71346", Source: "world:polestar item_source"},
		{ItemID: 11018, Origin: "designed", Chance: f64p(58.8), Layer: "world:polestar", Build: "1.60.1.71346", Source: "world:polestar item_source"},
	}
	res := NPCLootForNPCFromStatements(10040, nil, des, nil)
	if len(res.Rows) != 2 || res.DroppedByTotal != 0 || res.DesignedTotal != 2 || res.DesignedOnlyTotal != 2 {
		t.Fatalf("designed-only union totals = %d/%d/%d/%d", len(res.Rows), res.DroppedByTotal, res.DesignedTotal, res.DesignedOnlyTotal)
	}
	for _, r := range res.Rows {
		if r.ChancePer10000 != nil {
			t.Errorf("designed-only row %d fabricated chance_per_10000", r.ItemID)
		}
		if r.RateText != NPCLootDesignedOnlyRateText {
			t.Errorf("designed-only row %d rate = %q, want %q", r.ItemID, r.RateText, NPCLootDesignedOnlyRateText)
		}
		if r.InDroppedBy {
			t.Errorf("designed-only row %d marked in_dropped_by", r.ItemID)
		}
		if r.APIRow()["loot_recorded"] != false {
			t.Errorf("designed-only row %d APIRow loot_recorded = %v", r.ItemID, r.APIRow()["loot_recorded"])
		}
	}
	layers := res.LayerNames()
	if len(layers) != 1 || layers[0] != "world:polestar" {
		t.Errorf("designed-only layers = %v, want [world:polestar]", layers)
	}
	if res.AttributionText() != "" {
		t.Errorf("designed-only attribution = %q, want empty (no foreverfraddons layer)", res.AttributionText())
	}
}
