package dungeons

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestDungeonLootBasisLabelDesignedRecordedDroppedBy(t *testing.T) {
	cases := map[string]string{
		"designed · world:polestar":              "Game data drop table",
		"recorded · world:eglink":                "Recorded drop table",
		"dropped_by · annot:dondata-quest-rates": "Drop table",
		"dropped_by · annot:whatitdrops":         "Drop table",
		"chance · world:eglink":                  "Recorded drop table",
	}
	for basis, want := range cases {
		got := lootBasisLabel(basis)
		if got != want {
			t.Errorf("lootBasisLabel(%q) = %q, want %q", basis, got, want)
		}
		for _, bad := range []string{"designed", "dropped_by", "world:", "annot:", "held"} {
			if strings.Contains(got, bad) {
				t.Errorf("lootBasisLabel(%q) = %q leaks raw token %q", basis, got, bad)
			}
		}
	}
}

func TestParseItemSourceValueNPCsObjectAndArrayShapes(t *testing.T) {
	obj := parseItemSourceValue(`{"npcs":[{"npc_id":639,"chance_per_10000":9569}],"count":1}`)
	if len(obj) != 1 {
		t.Fatalf("npcs object parse = %+v, want 1 entry", obj)
	}
	if obj[0].SourceKind != "npc" {
		t.Errorf("npcs object source_kind = %q, want npc", obj[0].SourceKind)
	}
	if sid, ok := obj[0].sourceIDInt(); !ok || sid != 639 {
		t.Errorf("npcs object source_id = %d,%v, want 639,true", sid, ok)
	}
	if obj[0].Chance == nil || *obj[0].Chance != 95.69 {
		t.Errorf("npcs object chance = %v, want 95.69", obj[0].Chance)
	}

	arr := parseItemSourceValue(`[{"chance": 100, "source_id": 639, "source_kind": "npc"}]`)
	if len(arr) != 1 || arr[0].Chance == nil || *arr[0].Chance != 100 {
		t.Fatalf("array parse = %+v, want one 100%% entry", arr)
	}
	if sid, ok := arr[0].sourceIDInt(); !ok || sid != 639 {
		t.Errorf("array source_id = %d,%v, want 639,true", sid, ok)
	}

	unknown := parseItemSourceValue(`{"npcs":[{"npc_id":639,"chance_per_10000":0}],"count":1}`)
	if len(unknown) != 1 || unknown[0].Chance != nil {
		t.Fatalf("zero chance_per_10000 parse = %+v, want nil chance (rate unknown)", unknown)
	}
	if got := formatLootChance(unknown[0].Chance); got == "0%" {
		t.Errorf("zero chance_per_10000 rendered %q, never 0%%", got)
	}
}

func TestCollectMatchedLootMeasuredRatePrecedenceAndUnknown(t *testing.T) {
	bosses := map[int64]string{639: "Edwin VanCleef"}
	stmts := []oracle2.StatementRow{
		// whatitdrops listed first on purpose: the dondata measured rate
		// must still win for the same pair, matching /npcs/639.
		{Kind: "item_source", EntityID: "3637", Property: "dropped_by", Layer: "annot:whatitdrops", ValueJSON: `{"npcs":[{"npc_id":639,"chance_per_10000":10000}],"count":1}`},
		{Kind: "item_source", EntityID: "3637", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance": 100, "source_id": 639, "source_kind": "npc"}]`},
		{Kind: "item_source", EntityID: "3637", Property: "dropped_by", Layer: "annot:dondata-quest-rates", ValueJSON: `{"npcs":[{"npc_id":639,"chance_per_10000":9569}],"count":1}`},
		// Unknown measured rate must never displace the game-data chance
		// or render 0%.
		{Kind: "item_source", EntityID: "2589", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance": 13, "source_id": 639, "source_kind": "npc"}]`},
		{Kind: "item_source", EntityID: "2589", Property: "dropped_by", Layer: "annot:whatitdrops", ValueJSON: `{"npcs":[{"npc_id":639,"chance_per_10000":0}],"count":1}`},
		// A dropped_by-only pair is an override layer, not a new row.
		{Kind: "item_source", EntityID: "9999", Property: "dropped_by", Layer: "annot:whatitdrops", ValueJSON: `{"npcs":[{"npc_id":639,"chance_per_10000":5000}],"count":1}`},
	}
	collected, total := collectMatchedLoot(stmts, bosses)
	if total != 2 || len(collected) != 2 {
		t.Fatalf("collectMatchedLoot total/len = %d/%d, want 2/2 (one row per held pair): %+v", total, len(collected), collected)
	}
	meta := []oracle2.StatementRow{
		{Kind: "item", EntityID: "3637", Property: "name", ValueJSON: `"Head of VanCleef"`},
		{Kind: "item", EntityID: "2589", Property: "name", ValueJSON: `"Linen Cloth"`},
	}
	rows := buildLootRows(collected, bosses, meta)
	if len(rows) != 2 {
		t.Fatalf("buildLootRows = %d rows, want 2: %+v", len(rows), rows)
	}
	// Rows sort by item id: 2589 first, then 3637.
	if rows[1].ItemID != "3637" || rows[1].ItemName != "Head of VanCleef" {
		t.Fatalf("second row = %+v, want Head of VanCleef (3637)", rows[1])
	}
	measured := 95.69
	if want := formatLootChance(&measured); rows[1].ChanceText != want || rows[1].ChanceText != "95.69%" {
		t.Errorf("Head of VanCleef chance = %q, want formatLootChance(95.69) = %q", rows[1].ChanceText, want)
	}
	if !strings.HasPrefix(rows[1].Basis, "dropped_by") {
		t.Errorf("Head of VanCleef basis = %q, want measured dropped_by basis", rows[1].Basis)
	}
	if !strings.Contains(rows[1].Basis, "designed · world:polestar") {
		t.Errorf("Head of VanCleef basis = %q, want displaced game-data basis kept for the drawer", rows[1].Basis)
	}
	counts := strings.Join(lootBasisCounts(rows), "\n")
	if !strings.Contains(counts, "designed · world:polestar") || !strings.Contains(counts, "dropped_by · annot:dondata-quest-rates") {
		t.Errorf("lootBasisCounts = %q, want both measured and game-data provenance", counts)
	}
	if got := lootBasisLabel(rows[1].Basis); got != "Drop table" {
		t.Errorf("Head of VanCleef source label = %q, want Drop table", got)
	}
	if rows[0].ChanceText != "13%" || rows[0].ChanceText == "0%" {
		t.Errorf("unknown measured pair chance = %q, want kept game-data 13%%", rows[0].ChanceText)
	}
	if got := lootBasisLabel(rows[0].Basis); got != "Game data drop table" {
		t.Errorf("game-data-only source label = %q, want Game data drop table", got)
	}
	zero := 0.0
	if got := formatLootChance(&zero); got == "0%" || got != "not recorded" {
		t.Errorf("formatLootChance(0) = %q, want not recorded (never 0%%)", got)
	}
}
