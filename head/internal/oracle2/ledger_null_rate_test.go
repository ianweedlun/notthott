package oracle2

import (
	"strings"
	"testing"
)

func TestParseLedgerDropValueNullAndMeasured(t *testing.T) {
	cases := []struct {
		name        string
		raw         string
		wantNPC     int64
		wantChance  int64
		wantUnknown bool
		wantOK      bool
	}{
		{"json null", `{"npc_id":639,"chance_per_10000":null}`, 639, 0, true, true},
		{"missing key", `{"npc_id":639}`, 639, 0, true, true},
		{"numeric zero", `{"npc_id":639,"chance_per_10000":0}`, 639, 0, true, true},
		{"positive", `{"npc_id":639,"chance_per_10000":5000}`, 639, 5000, false, true},
		{"invalid npc", `{"npc_id":0,"chance_per_10000":500}`, 0, 0, false, false},
		{"bad json", `not-json`, 0, 0, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			npc, ch, unk, ok := parseLedgerDropValue(tc.raw)
			if npc != tc.wantNPC || ch != tc.wantChance || unk != tc.wantUnknown || ok != tc.wantOK {
				t.Fatalf("parseLedgerDropValue(%s) = (%d,%d,%v,%v), want (%d,%d,%v,%v)", tc.raw, npc, ch, unk, ok, tc.wantNPC, tc.wantChance, tc.wantUnknown, tc.wantOK)
			}
		})
	}
}

func TestDedupeAndMergeLedgerUnknownRatesNeverZeroPercent(t *testing.T) {
	drops := []LedgerDropRate{
		// Item 200 has both a NULL-chance row (higher layer rank) and a measured row.
		{ItemID: 200, NPCID: 639, ChancePer10000: 0, RateUnknown: true, Layer: LedgerWhatItDropsLayer, OriginKey: "wid"},
		{ItemID: 200, NPCID: 639, ChancePer10000: 1500, RateUnknown: false, Layer: LedgerForeverDBLayer, OriginKey: "fdb"},
		// Item 201 is an unknown-rate-only drop: must be kept, never dropped.
		{ItemID: 201, NPCID: 639, ChancePer10000: 0, RateUnknown: true, Layer: LedgerWhatItDropsLayer, OriginKey: "wid"},
		{ItemID: 201, NPCID: 639, ChancePer10000: 0, RateUnknown: true, Layer: LedgerForeverDBLayer, OriginKey: "fdb"},
	}
	dedup := DedupeLedgerDropRates(drops)
	if len(dedup) != 2 {
		t.Fatalf("DedupeLedgerDropRates len = %d, want 2 (%+v)", len(dedup), dedup)
	}
	if dedup[0].ItemID != 200 || dedup[0].ChancePer10000 != 1500 || dedup[0].RateUnknown {
		t.Fatalf("dedup[0] = %+v, want measured 1500 to beat unknown rate", dedup[0])
	}
	if dedup[1].ItemID != 201 || !dedup[1].RateUnknown || dedup[1].ChancePer10000 != 0 {
		t.Fatalf("dedup[1] = %+v, want unknown-rate item 201 kept", dedup[1])
	}

	base := &NPCLootForNPC{
		NPCID: 639,
		Rows: []NPCLootRow{
			{ItemID: 100, Name: "Measured Item", InDroppedBy: true, ChancePer10000: i64p(800), RateText: "8%", Layer: "annot:foreverfraddons"},
		},
		DroppedByLayer: "annot:foreverfraddons",
		DroppedByTotal: 1,
	}
	merged := MergeNPCLootWithLedgerDrops(base, append(drops, LedgerDropRate{ItemID: 100, NPCID: 639, ChancePer10000: 0, RateUnknown: true, Layer: LedgerWhatItDropsLayer}), map[int64]string{200: "Item 200", 201: "Item 201"})
	if len(merged.Rows) != 3 || merged.DroppedByTotal != 3 {
		t.Fatalf("merged rows = %d (droppedBy=%d), want 3", len(merged.Rows), merged.DroppedByTotal)
	}
	byID := map[int64]NPCLootRow{}
	for _, r := range merged.Rows {
		byID[r.ItemID] = r
		if r.RateText == "0%" {
			t.Errorf("row %d rendered 0%%", r.ItemID)
		}
	}
	if r := byID[100]; r.RateText != "8%" || r.ChancePer10000 == nil || *r.ChancePer10000 != 800 {
		t.Errorf("unknown Ledger rate displaced canonical measured rate on item 100: %+v", r)
	}
	if r := byID[200]; r.RateText != "15%" {
		t.Errorf("item 200 RateText = %q, want 15%% (measured dedup winner)", r.RateText)
	}
	r201, ok := byID[201]
	if !ok || !r201.InDroppedBy || r201.RateText != "rate unknown" || r201.ChancePer10000 != nil {
		t.Errorf("item 201 unknown-rate row = %+v (ok=%v), want InDroppedBy with rate unknown and nil chance", r201, ok)
	}
	for _, m := range merged.APIRows() {
		if m["rate"] == "0%" {
			t.Errorf("APIRow rate is 0%%: %+v", m)
		}
		if m["item_id"] == int64(201) {
			if _, present := m["chance_per_10000"]; present {
				t.Errorf("APIRow for unknown Ledger item 201 should omit chance_per_10000 (nil): %+v", m)
			}
		}
	}
	if !strings.Contains(merged.AttributionText(), "WhatItDrops") {
		t.Errorf("AttributionText missing WhatItDrops for unknown-rate layer: %q", merged.AttributionText())
	}
}
