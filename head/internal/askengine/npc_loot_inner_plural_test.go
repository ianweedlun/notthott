package askengine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestNPCLootInnerDropTablePluralization(t *testing.T) {
	rec := &RecordData{Kind: "npc", ID: 288, Name: "Jitters"}

	mixed := NPCLootForNPCResponse(rec, &oracle2.NPCLootForNPC{
		Rows:              append(lootCopyRows(1, true), lootCopyRows(2, false)...),
		DroppedByTotal:    1,
		DesignedTotal:     2,
		DesignedOnlyTotal: 2,
	}, 6496, "1.60.1.71619")
	if mixed.View == nil {
		t.Fatalf("mixed: view is nil")
	}
	if !strings.Contains(mixed.View.Alt, "1 drop-table entry with recorded drop rates") {
		t.Errorf("mixed alt = %q, want singular drop-table entry phrase", mixed.View.Alt)
	}
	if strings.Contains(mixed.View.Alt, "1 drop-table entries") {
		t.Errorf("mixed alt = %q, must not contain plural for count 1", mixed.View.Alt)
	}

	singular := NPCLootForNPCResponse(rec, &oracle2.NPCLootForNPC{
		Rows:           lootCopyRows(1, true),
		DroppedByTotal: 1,
	}, 6496, "1.60.1.71619")
	if singular.View == nil {
		t.Fatalf("singular: view is nil")
	}
	if !strings.Contains(singular.View.Alt, "1 drop-table entry from") {
		t.Errorf("singular alt = %q, want singular drop-table entry phrase", singular.View.Alt)
	}
	if strings.Contains(singular.View.Alt, "1 drop-table entries") {
		t.Errorf("singular alt = %q, must not contain plural for count 1", singular.View.Alt)
	}

	// Fields must be unaffected by the alt-text pluralization change.
	wantScalars := map[string]any{
		"total_matching":        1,
		"dropped_by_count":      1,
		"designed_count":        0,
		"designed_only_count":   0,
		"both_count":            0,
		"item_source_npcs_held": 6496,
	}
	for k, want := range wantScalars {
		if got := singular.Fields[k]; !reflect.DeepEqual(got, want) {
			t.Errorf("Fields[%q] = %#v, want %#v", k, got, want)
		}
	}
	if len(singular.Fields) != len(wantScalars)+1 {
		t.Errorf("Fields has %d keys, want %d (scalars plus loot_provenance): %v", len(singular.Fields), len(wantScalars)+1, singular.Fields)
	}
	if _, ok := singular.Fields["loot_provenance"]; !ok {
		t.Errorf("Fields missing loot_provenance: %v", singular.Fields)
	}
	// Fields key set must be identical between mixed and singular fixtures.
	if len(mixed.Fields) != len(singular.Fields) {
		t.Errorf("Fields key count differs: mixed=%d singular=%d", len(mixed.Fields), len(singular.Fields))
	}
	for k := range singular.Fields {
		if _, ok := mixed.Fields[k]; !ok {
			t.Errorf("mixed Fields missing key %q present in singular", k)
		}
	}
	if mixed.Fields["item_source_npcs_held"] != singular.Fields["item_source_npcs_held"] {
		t.Errorf("item_source_npcs_held differs: mixed=%#v singular=%#v", mixed.Fields["item_source_npcs_held"], singular.Fields["item_source_npcs_held"])
	}

	for _, n := range []int{2, 10} {
		resp := NPCLootForNPCResponse(rec, &oracle2.NPCLootForNPC{
			Rows:           lootCopyRows(n, true),
			DroppedByTotal: n,
		}, 6496, "1.60.1.71619")
		if resp.View == nil {
			t.Fatalf("plural %d: view is nil", n)
		}
		want := "drop-table entries"
		if !strings.Contains(resp.View.Alt, want) {
			t.Errorf("plural %d alt = %q, want containing %q", n, resp.View.Alt, want)
		}
	}
}
