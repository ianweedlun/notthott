package askengine

import (
	"context"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func fillField(ids ...int64) map[string]any {
	anyIDs := make([]any, 0, len(ids))
	for _, id := range ids {
		anyIDs = append(anyIDs, id)
	}
	return map[string]any{
		"npc_ids":       anyIDs,
		"count":         len(ids),
		"derivation":    oracle2.QuestGiverFillDerivation,
		"attribution":   oracle2.ForeverFraddonsAttribution,
		"source":        oracle2.QuestGiverFillSource,
		"target_build":  oracle2.QuestNPCFillBuild,
		"slice_build":   oracle2.QuestNPCFillSliceBuild,
		"source_commit": oracle2.QuestNPCFillSourceCommit,
	}
}

func qnpfNewStore() *w2tStore {
	s := w2tNewStore()
	w2tPutRec(s, "npc", 55, "Synthetic Giver 55", map[string]any{"level": int64(10)})
	w2tPutRec(s, "npc", 100, "Synthetic Giver 100", map[string]any{"level": int64(11)})
	w2tPutRec(s, "npc", 200, "Synthetic Giver 200", map[string]any{"level": int64(12)})
	w2tPutRec(s, "npc", 300, "Synthetic Turnin 300", map[string]any{"level": int64(20)})
	w2tPutRec(s, "npc", 400, "Synthetic Turnin 400", map[string]any{"level": int64(21)})
	w2tPutRec(s, "npc", 500, "Synthetic Turnin 500", map[string]any{"level": int64(22)})
	w2tPutRec(s, "item", 100, "Synthetic Item 100", map[string]any{"item_level": int64(1)})

	w2tPutRec(s, "quest", 2001, "Synthetic Fill Quest", map[string]any{
		"givers": []any{
			map[string]any{"id": int64(100), "kind": "item"},
			map[string]any{"id": int64(55), "kind": "npc"},
		},
		oracle2.QuestGiverFillProperty: fillField(100, 200, 55),
	})
	w2tPutRec(s, "quest", 2002, "Synthetic Fill Only Quest", map[string]any{
		oracle2.QuestGiverFillProperty: fillField(300),
	})
	w2tPutRec(s, "quest", 2003, "Synthetic No Giver Quest", map[string]any{
		"zone_name": "Synthetic Zone",
	})
	w2tPutRec(s, "quest", 2004, "Synthetic Finisher Fill Quest", map[string]any{
		oracle2.QuestFinisherFillProperty: fillField(400),
	})
	w2tPutRec(s, "quest", 2005, "Synthetic Finisher Merge Quest", map[string]any{
		"finishers":                       []any{map[string]any{"id": int64(300), "kind": "npc"}},
		oracle2.QuestFinisherFillProperty: fillField(300, 400),
	})
	w2tPutRec(s, "quest", 2006, "Synthetic No Finisher Quest", map[string]any{})
	w2tPutRec(s, "quest", 2007, "Synthetic Empty Finisher Quest", map[string]any{
		"finishers":                       []any{},
		oracle2.QuestFinisherFillProperty: fillField(500),
	})
	return s
}

func TestQuestGiversUnionWithNPCFill(t *testing.T) {
	ctx := context.Background()
	st := qnpfNewStore()

	r := Ask(ctx, st, "who gives quest 2001?", nil)
	if r.Intent != questGiversIntent || r.Status != "answered" {
		t.Fatalf("intent/status = %s/%s reason=%s, want quest.givers/answered", r.Intent, r.Status, r.Reason)
	}
	arr, _ := r.Fields["givers"].([]any)
	if len(arr) != 4 {
		t.Fatalf("givers len = %d, want 4 (npc 55,100,200 + item 100): %+v", len(arr), arr)
	}
	if r.Fields["giver_total"] != 4 || r.Fields["giver_npc_total"] != 3 ||
		r.Fields["giver_item_total"] != 1 || r.Fields["giver_object_total"] != 0 {
		t.Errorf("giver totals = %+v, want total=4 npc=3 item=1 object=0", r.Fields)
	}
	sawNPC100, sawItem100, sawNPC200 := false, false, false
	for _, el := range arr {
		m, ok := el.(map[string]any)
		if !ok {
			continue
		}
		switch {
		case m["kind"] == "npc" && m["id"] == int64(100):
			sawNPC100 = true
			if m["name"] != "Synthetic Giver 100" {
				t.Errorf("npc 100 name = %v", m["name"])
			}
		case m["kind"] == "item" && m["id"] == int64(100):
			sawItem100 = true
			if m["name"] != "Synthetic Item 100" {
				t.Errorf("item 100 name = %v", m["name"])
			}
		case m["kind"] == "npc" && m["id"] == int64(200):
			sawNPC200 = true
		}
	}
	if !sawNPC100 || !sawItem100 || !sawNPC200 {
		t.Errorf("union missing entries: npc100=%v item100=%v npc200=%v (%+v)", sawNPC100, sawItem100, sawNPC200, arr)
	}
	if !containsSubstr(r.Provenance, "annot:foreverfraddons") {
		t.Errorf("provenance missing annot:foreverfraddons layer: %+v", r.Provenance)
	}
	main, body := Headline(r)
	for _, want := range []string{"Synthetic Giver 55 (#55)", "Synthetic Giver 100 (#100)", "Synthetic Giver 200 (#200)", "item Synthetic Item 100 (#100)"} {
		if !containsSubstr([]string{main}, want) {
			t.Errorf("main missing %q: %q", want, main)
		}
	}
	if containsSubstr([]string{body}, "annot:") || !containsSubstr([]string{body}, "community filler links") {
		t.Errorf("body must be clean player text naming community filler links without layer tokens: %q", body)
	}

	// Shared pure helper produces the exact same NPC id set.
	refs := oracle2.MergeQuestNPCRefs(
		oracle2.ExtractQuestNPCRefs([]any{
			map[string]any{"id": int64(100), "kind": "item"},
			map[string]any{"id": int64(55), "kind": "npc"},
		}),
		[]int64{100, 200, 55},
	)
	if want := []int64{55, 100, 200}; !questFillEqualIDs(oracle2.QuestNPCRefsNPCIDs(refs), want) {
		t.Errorf("oracle2 merged NPC ids = %v, want %v", oracle2.QuestNPCRefsNPCIDs(refs), want)
	}

	// Fill-only quest: raw givers absent, fill NPC still answered (never partial).
	r2 := Ask(ctx, st, "who gives quest 2002?", nil)
	if r2.Intent != questGiversIntent || r2.Status != "answered" || len(r2.Missing) != 0 {
		t.Fatalf("fill-only quest: intent=%s status=%s missing=%v reason=%s", r2.Intent, r2.Status, r2.Missing, r2.Reason)
	}
	if r2.Fields["giver_total"] != 1 || r2.Fields["giver_npc_total"] != 1 {
		t.Errorf("fill-only totals = %+v", r2.Fields)
	}
	if arr, _ := r2.Fields["givers"].([]any); len(arr) != 1 {
		t.Errorf("fill-only givers = %+v", r2.Fields["givers"])
	}

	// No fill and no givers stays partial exactly as before.
	r3 := Ask(ctx, st, "who gives quest 2003?", nil)
	if r3.Status != "partial" || r3.Reason != "quest_giver_not_recorded" {
		t.Errorf("no-giver quest: status=%s reason=%s", r3.Status, r3.Reason)
	}
}

func TestQuestTurnInUnionWithNPCFill(t *testing.T) {
	ctx := context.Background()
	st := qnpfNewStore()

	// Raw finishers absent + fill NPC -> answered, no Missing.
	r := Ask(ctx, st, "Who do I turn in quest 2004 to?", nil)
	if r.Intent != questTurnInIntent || r.Status != "answered" {
		t.Fatalf("intent/status = %s/%s reason=%s, want quest.turn_in/answered", r.Intent, r.Status, r.Reason)
	}
	if len(r.Missing) != 0 {
		t.Errorf("Missing = %v, want empty", r.Missing)
	}
	fin, _ := r.Fields["finishers"].([]any)
	if len(fin) != 1 {
		t.Fatalf("finishers = %+v, want 1 fill NPC", fin)
	}
	if m, _ := fin[0].(map[string]any); m["id"] != int64(400) || m["kind"] != "npc" || m["name"] != "Synthetic Turnin 400" {
		t.Errorf("finishers[0] = %+v", fin[0])
	}
	main, body := Headline(r)
	if !containsSubstr([]string{main}, "Turn in to Synthetic Turnin 400 (#400)") {
		t.Errorf("main = %q, want fill NPC", main)
	}
	if !containsSubstr([]string{body}, "held quest finisher links") || !containsSubstr([]string{body}, "annot:foreverfraddons") {
		t.Errorf("body = %q, want neutral finisher wording + layer provenance", body)
	}
	if !containsSubstr(r.Provenance, "annot:foreverfraddons") {
		t.Errorf("provenance missing annot:foreverfraddons: %+v", r.Provenance)
	}

	// Raw finishers present + fill overlapping and new -> deduped union.
	r2 := Ask(ctx, st, "Who do I turn in quest 2005 to?", nil)
	if r2.Intent != questTurnInIntent || r2.Status != "answered" {
		t.Fatalf("2005 intent/status = %s/%s", r2.Intent, r2.Status)
	}
	fin2, _ := r2.Fields["finishers"].([]any)
	if len(fin2) != 2 {
		t.Fatalf("2005 finishers len = %d, want 2 (npc 300 + fill 400): %+v", len(fin2), fin2)
	}
	var gotIDs []int64
	for _, el := range fin2 {
		if m, ok := el.(map[string]any); ok {
			if id, ok := exInt64(m["id"]); ok {
				gotIDs = append(gotIDs, id)
			}
		}
	}
	if !questFillEqualIDs(gotIDs, []int64{300, 400}) {
		t.Errorf("2005 finisher ids = %v, want [300 400]", gotIDs)
	}
	main2, _ := Headline(r2)
	for _, want := range []string{"Synthetic Turnin 300 (#300)", "Synthetic Turnin 400 (#400)"} {
		if !containsSubstr([]string{main2}, want) {
			t.Errorf("2005 main missing %q: %q", want, main2)
		}
	}

	// Raw finishers empty array + fill -> answered (never partial).
	r3 := Ask(ctx, st, "Who do I turn in quest 2007 to?", nil)
	if r3.Status != "answered" || len(r3.Missing) != 0 {
		t.Errorf("2007 status=%s missing=%v, want answered/empty", r3.Status, r3.Missing)
	}
	if fin3, _ := r3.Fields["finishers"].([]any); len(fin3) != 1 {
		t.Errorf("2007 finishers = %+v, want 1", r3.Fields["finishers"])
	}

	// No raw finishers and no fill stays partial with Missing finishers.
	r4 := Ask(ctx, st, "Who do I turn in quest 2006 to?", nil)
	if r4.Status != "partial" || r4.Reason != "quest_finisher_not_recorded" {
		t.Errorf("2006 status=%s reason=%s, want partial/quest_finisher_not_recorded", r4.Status, r4.Reason)
	}
	if len(r4.Missing) != 1 || r4.Missing[0] != "finishers" {
		t.Errorf("2006 Missing = %v, want [finishers]", r4.Missing)
	}
}

func questFillEqualIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
