package askengine

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestFormatLootItemCountPluralization(t *testing.T) {
	cases := []struct {
		n    int
		want string
	}{
		{0, "0 loot-drop items"},
		{1, "1 loot-drop item"},
		{2, "2 loot-drop items"},
		{10, "10 loot-drop items"},
	}
	for _, tc := range cases {
		if got := formatLootItemCount(tc.n); got != tc.want {
			t.Errorf("formatLootItemCount(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

func lootCopyRows(n int, dropped bool) []oracle2.NPCLootRow {
	rows := make([]oracle2.NPCLootRow, 0, n)
	for i := 1; i <= n; i++ {
		rows = append(rows, oracle2.NPCLootRow{
			ItemID:      int64(1000 + i),
			Name:        fmt.Sprintf("Synthetic Item %d", i),
			InDroppedBy: dropped,
			Designed:    !dropped,
			RateText:    "86%",
			Layer:       "annot:foreverfraddons",
		})
	}
	return rows
}

func TestNPCLootCopyPolishMainAltAndFields(t *testing.T) {
	rec := &RecordData{Kind: "npc", ID: 288, Name: "Jitters"}

	cases := []struct {
		name     string
		res      *oracle2.NPCLootForNPC
		wantMain string
		wantAlt  string
	}{
		{
			name: "branch1 mixed total=3",
			res: &oracle2.NPCLootForNPC{
				Rows:              append(lootCopyRows(2, true), lootCopyRows(1, false)...),
				DroppedByTotal:    2,
				DesignedTotal:     1,
				DesignedOnlyTotal: 1,
			},
			wantMain: "3 loot-drop items",
			wantAlt:  "3 loot-drop items (2 drop-table entries with recorded drop rates, 1 game-data-only item-source entries from",
		},
		{
			name: "branch2 dropped-only total=1",
			res: &oracle2.NPCLootForNPC{
				Rows:           lootCopyRows(1, true),
				DroppedByTotal: 1,
			},
			wantMain: "1 loot-drop item",
			wantAlt:  "1 loot-drop item (1 drop-table entries from",
		},
		{
			name: "branch2 dropped-only total=10",
			res: &oracle2.NPCLootForNPC{
				Rows:           lootCopyRows(10, true),
				DroppedByTotal: 10,
			},
			wantMain: "10 loot-drop items",
			wantAlt:  "10 loot-drop items (10 drop-table entries from",
		},
		{
			name: "branch3 designed-only",
			res: &oracle2.NPCLootForNPC{
				Rows:              lootCopyRows(2, false),
				DesignedTotal:     2,
				DesignedOnlyTotal: 2,
			},
			wantMain: "2 loot-drop items",
			wantAlt:  "2 designed item-source entries (world:polestar; game-data acquisition, not mob drop rolls; rate not recorded)",
		},
	}

	wantFieldKeys := []string{
		"total_matching", "dropped_by_count", "designed_count",
		"designed_only_count", "both_count", "item_source_npcs_held", "loot_provenance",
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := NPCLootForNPCResponse(rec, tc.res, 6496, "1.60.1.71619")
			if resp.Status != "answered" || resp.View == nil {
				t.Fatalf("status=%q view=%v", resp.Status, resp.View)
			}
			main, _ := Headline(resp)
			if !strings.Contains(main, tc.wantMain) {
				t.Errorf("main = %q, want containing %q", main, tc.wantMain)
			}
			if !strings.Contains(resp.View.Alt, tc.wantAlt) {
				t.Errorf("alt = %q, want containing %q", resp.View.Alt, tc.wantAlt)
			}
			for _, bad := range []string{"held loot-drop", "dropped_by"} {
				if strings.Contains(main, bad) {
					t.Errorf("main contains %q: %q", bad, main)
				}
				if strings.Contains(resp.View.Alt, bad) {
					t.Errorf("alt contains %q: %q", bad, resp.View.Alt)
				}
			}
			if strings.Contains(resp.View.Alt, "held") {
				t.Errorf("alt contains %q jargon: %q", "held", resp.View.Alt)
			}
			// Singular must not use the plural noun.
			if strings.Contains(main, "1 loot-drop items") || strings.Contains(resp.View.Alt, "1 loot-drop items") {
				t.Errorf("singular total rendered as plural: main=%q alt=%q", main, resp.View.Alt)
			}
			for _, k := range wantFieldKeys {
				if _, ok := resp.Fields[k]; !ok {
					t.Errorf("Fields missing key %q (keys unchanged contract): %v", k, resp.Fields)
				}
			}
		})
	}
}
