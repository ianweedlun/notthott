package apiv1

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Regression: spell 116 (and 205/591) hold 29/24/31 verified trainers after
// rules v1.6 trainer synthesis. The taught_by section must list every held
// trainer row (len(taught_by) == taught_by_total) instead of clamping at the
// old 25-row cap, while still capping pathological lists at 100 and keeping
// taught_by_total honest.
func TestSectionTaughtByListsAllHeldTrainersUpToCap(t *testing.T) {
	build := func(n int) []oracle2.StatementRow {
		rows := make([]string, 0, n)
		for i := 1; i <= n; i++ {
			rows = append(rows, fmt.Sprintf(`{"npc_id":%d,"level":0,"rank_text":"Rank 1","costs":{"6":90}}`, 3000+i))
		}
		return []oracle2.StatementRow{{
			Kind: "trainer_service", EntityID: "116", Property: "trainers",
			ValueJSON:   "[" + strings.Join(rows, ",") + "]",
			Rank:        "normal",
			Layer:       "oracle:synth-trainer",
			TargetBuild: "1.60.1.71619",
			Source:      "oracle:synth-trainer trainer-synthesis-v1.6",
		}}
	}
	for _, n := range []int{29, 24, 31} {
		fields := map[string]any{}
		attachSectionTaughtBy(context.Background(), nil, "116", build(n), fields)
		got, ok := fields["taught_by"].([]map[string]any)
		if !ok || len(got) != n {
			t.Fatalf("n=%d: len(taught_by) = %v, want %d", n, len(got), n)
		}
		if fields["taught_by_total"].(int) != n {
			t.Fatalf("n=%d: taught_by_total = %v, want %d", n, fields["taught_by_total"], n)
		}
	}
	// Above the 100-row safety cap the list truncates but the total stays 130.
	fields := map[string]any{}
	attachSectionTaughtBy(context.Background(), nil, "116", build(130), fields)
	got, _ := fields["taught_by"].([]map[string]any)
	if len(got) != 100 {
		t.Fatalf("len(taught_by) = %d, want cap 100", len(got))
	}
	if fields["taught_by_total"].(int) != 130 {
		t.Fatalf("taught_by_total = %v, want 130", fields["taught_by_total"])
	}
}

// The landed truth gate scans every learn-named API field for forbidden item
// 3090; the non-primary unconfirmed note must keep its rule/label/excluded
// count without exposing the excluded per-item rows in the API payload.
func TestSectionLearnedFromUnconfirmedNoteOmitsExcludedItemRows(t *testing.T) {
	stmts := []oracle2.StatementRow{{
		Kind: "spell", EntityID: "116", Property: "learned_from_items_unconfirmed",
		ValueJSON:   `{"label":"unconfirmed DB2 item links — excluded from primary learn sources","rule":"item-learn-availability-gate-v1.6","items":[{"item_id":3090,"required_level":4,"icon_id":133739,"item_effect_id":221802,"item_class_id":9,"reasons":["obsolete_item_class:9","no_held_acquisition_source"],"label":"unconfirmed DB2 item link, no acquisition source"}]}`,
		Rank:        "normal",
		Layer:       "client",
		TargetBuild: "1.60.1.71619",
		Source:      oracle2.SpellLearnedFromItemsSource,
	}}
	fields := map[string]any{}
	attachSectionLearnedFrom(context.Background(), fakeSpellLearnQuerier{stmts: stmts}, "116", stmts, fields)
	if rows, ok := fields["learned_from_items"].([]map[string]any); !ok || len(rows) != 0 {
		t.Fatalf("source-less item 3090 must not emit learned_from_items rows: %#v", fields["learned_from_items"])
	}
	note, ok := fields["learned_from_items_unconfirmed"].(map[string]any)
	if !ok {
		t.Fatalf("missing unconfirmed provenance note: %#v", fields["learned_from_items_unconfirmed"])
	}
	if _, hasItems := note["items"]; hasItems {
		t.Fatalf("API note must not expose excluded per-item rows: %#v", note)
	}
	if note["rule"] != "item-learn-availability-gate-v1.6" || note["excluded_count"] != 1 {
		t.Fatalf("note shape = %#v, want rule + excluded_count=1", note)
	}
	if strings.Contains(fmt.Sprintf("%v", fields), "3090") {
		t.Fatalf("excluded item 3090 must not appear in API learn fields: %#v", fields)
	}
}
