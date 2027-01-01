package oracle2

import (
	"encoding/json"
	"strings"
	"testing"
)

func i64p(v int64) *int64 { return &v }

func TestDedupeLedgerDropRatesPrecedence(t *testing.T) {
	in := []LedgerDropRate{
		{ItemID: 10, NPCID: 639, ChancePer10000: 5000, Layer: LedgerForeverDBLayer, OriginKey: "foreverdb-loot-quests"},
		{ItemID: 10, NPCID: 639, ChancePer10000: 2000, Layer: LedgerWhatItDropsLayer, OriginKey: "whatitdrops-cmangos"},
		{ItemID: 11, NPCID: 639, ChancePer10000: 0, Layer: LedgerForeverDBLayer},
		{ItemID: 12, NPCID: 639, ChancePer10000: 250, Layer: LedgerForeverDBLayer},
	}
	got := DedupeLedgerDropRates(in)
	if len(got) != 2 {
		t.Fatalf("dedup len = %d, want 2 (zero chance excluded): %+v", len(got), got)
	}
	if got[0].ItemID != 10 || got[1].ItemID != 12 {
		t.Fatalf("unexpected sort order: %+v", got)
	}
	for _, d := range got {
		if d.ItemID == 10 && (d.ChancePer10000 != 2000 || d.Layer != LedgerWhatItDropsLayer) {
			t.Errorf("pair 10 precedence = %+v, want whatitdrops 2000", d)
		}
	}
}

func TestMergeNPCLootWithLedgerDrops(t *testing.T) {
	base := &NPCLootForNPC{
		NPCID: 639,
		Rows: []NPCLootRow{
			{ItemID: 100, Name: "Canonical Rated", InDroppedBy: true, ChancePer10000: i64p(800), RateText: "8%", Layer: "annot:foreverfraddons"},
			{ItemID: 101, Name: "Designed No Rate", Designed: true, ChancePer10000: nil, RateText: NPCLootDesignedOnlyRateText, Layer: "world:polestar"},
			{ItemID: 102, Name: "Zero Rate", InDroppedBy: true, ChancePer10000: i64p(0), RateText: "rate unknown", Layer: "annot:foreverfraddons"},
		},
		DroppedByLayer:    "annot:foreverfraddons",
		DroppedByTotal:    2,
		DesignedTotal:     1,
		DesignedOnlyTotal: 1,
	}
	drops := []LedgerDropRate{
		{ItemID: 100, NPCID: 639, ChancePer10000: 9999, Layer: LedgerForeverDBLayer, OriginKey: "foreverdb-loot-quests"},
		{ItemID: 101, NPCID: 639, ChancePer10000: 250, Layer: LedgerForeverDBLayer, OriginKey: "foreverdb-loot-quests"},
		{ItemID: 102, NPCID: 639, ChancePer10000: 1220, Layer: LedgerForeverDBLayer, OriginKey: "foreverdb-loot-quests"},
		{ItemID: 103, NPCID: 639, ChancePer10000: 3333, Layer: LedgerForeverDBLayer, OriginKey: "foreverdb-loot-quests"},
		{ItemID: 103, NPCID: 639, ChancePer10000: 1000, Layer: LedgerWhatItDropsLayer, OriginKey: "whatitdrops-cmangos"},
		{ItemID: 104, NPCID: 999, ChancePer10000: 5000, Layer: LedgerForeverDBLayer}, // other NPC excluded
	}
	names := map[int64]string{103: "New Sword"}

	got := MergeNPCLootWithLedgerDrops(base, drops, names)
	if len(got.Rows) != 4 || got.DroppedByTotal != 4 || len(base.Rows) != 3 || base.DroppedByTotal != 2 {
		t.Fatalf("merged totals rows=%d droppedBy=%d (base rows=%d droppedBy=%d), want 4/4 and untouched base", len(got.Rows), got.DroppedByTotal, len(base.Rows), base.DroppedByTotal)
	}
	wantRates := map[int64]string{100: "8%", 101: "2.5%", 102: "12.2%", 103: "10%"}
	for _, r := range got.Rows {
		if want, ok := wantRates[r.ItemID]; !ok || r.RateText != want {
			t.Errorf("row %d RateText = %q, want %q", r.ItemID, r.RateText, want)
		}
		if strings.Contains(r.RateText, "0%") && r.RateText == "0%" {
			t.Errorf("row %d rendered 0%%", r.ItemID)
		}
		if !r.InDroppedBy {
			t.Errorf("row %d InDroppedBy = false, want true", r.ItemID)
		}
		if r.ItemID == 103 && r.Name != "New Sword" {
			t.Errorf("row 103 name = %q, want New Sword", r.Name)
		}
	}
	// Canonical APIRow shape keys/types preserved and consistent with counts.
	apiRows := got.APIRows()
	if len(apiRows) != len(got.Rows) {
		t.Fatalf("APIRows len = %d", len(apiRows))
	}
	for _, m := range apiRows {
		if m["loot_recorded"] != true || m["in_dropped_by"] != true {
			t.Errorf("APIRow flags = %+v", m)
		}
	}
	layers := got.LayerNames()
	joined := strings.Join(layers, ",")
	for _, want := range []string{"annot:foreverfraddons", "world:polestar", LedgerForeverDBLayer} {
		if !strings.Contains(joined, want) {
			t.Errorf("LayerNames %v missing %s", layers, want)
		}
	}
	attr := got.AttributionText()
	if !strings.Contains(attr, "GPL-3.0") || !strings.Contains(attr, "CC BY-SA") || strings.Contains(strings.ToLower(attr), "wowhead") {
		t.Errorf("AttributionText = %q", attr)
	}
	if !strings.Contains(got.NoteText(), "Ledger") {
		t.Errorf("NoteText should mention Ledger merge: %q", got.NoteText())
	}
}

func TestMergeLedgerQuestRewardsByPropCopyAndDedup(t *testing.T) {
	origJSON := `[{"id":100,"kind":"item","count":1},{"id":200,"kind":"choice","count":1}]`
	byProp := map[string]FieldRow{
		"item_rewards": {Kind: "quest", EntityID: "7", Property: "item_rewards", ValueJSON: origJSON, Layer: "client"},
		"title":        {Kind: "quest", EntityID: "7", Property: "title", ValueJSON: `"Quest Title"`, Layer: "client"},
	}
	m := int64(550)
	rewards := []LedgerItemReward{
		{QuestID: "7", ItemID: 100, Kind: "choice", Count: 2}, // duplicate id of canonical item: canonical wins
		{QuestID: "7", ItemID: 200, Kind: "item", Count: 1},   // duplicate of canonical choice: must not enter Received
		{QuestID: "7", ItemID: 300, Kind: "choice", Count: 1},
		{QuestID: "7", ItemID: 19019, Kind: "item", Count: 1},
	}
	got := MergeLedgerQuestRewardsByProp(byProp, rewards, &m)
	byProp["item_rewards"] = FieldRow{Property: "item_rewards", ValueJSON: "MUTATED"}

	r := got["item_rewards"]
	if r.Layer != LedgerForeverDBLayer {
		t.Errorf("merged Layer = %q, want %s", r.Layer, LedgerForeverDBLayer)
	}
	var arr []struct {
		ID    int64  `json:"id"`
		Kind  string `json:"kind"`
		Count int64  `json:"count"`
	}
	if err := json.Unmarshal([]byte(r.ValueJSON), &arr); err != nil {
		t.Fatalf("unmarshal merged ValueJSON: %v", err)
	}
	if len(arr) != 4 {
		t.Fatalf("merged item count = %d, want 4 (%+v)", len(arr), arr)
	}
	// Canonical items remain first in original order and win on ID.
	if arr[0].ID != 100 || arr[0].Kind != "item" || arr[1].ID != 200 || arr[1].Kind != "choice" {
		t.Errorf("canonical order/preference broken: %+v", arr)
	}
	money, ok := got["money"]
	if !ok || money.ValueJSON != "550" || money.Layer != LedgerForeverDBLayer {
		t.Errorf("merged money = %+v, want 550 layer community:foreverdb", money)
	}
	// Second merge must not re-add Ledger money over existing merged money.
	m2 := int64(999)
	got2 := MergeLedgerQuestRewardsByProp(got, nil, &m2)
	if got2["money"].ValueJSON != "550" {
		t.Errorf("existing money overwritten: %+v", got2["money"])
	}
	// Title field untouched.
	if got["title"].ValueJSON != `"Quest Title"` {
		t.Errorf("title mutated: %+v", got["title"])
	}
}
