package askengine

import (
	"context"
	"strings"
	"testing"
)

// Hermetic quest.givers routing + answer tests. All names/ids are synthetic
// (no committed world-layer text): real data is verified dynamically against
// prod PG in the preview/eval gates.
func qgNewStore() *w2tStore {
	s := w2tNewStore()
	// Givers.
	w2tPutRec(s, "npc", 7724, "Synthetic Giver", map[string]any{"level": int64(40)})
	w2tPutRec(s, "npc", 5000, "Synthetic One Giver", map[string]any{"level": int64(10)})
	w2tPutRec(s, "npc", 77, "Synthetic Dedupe Giver", map[string]any{"level": int64(12)})
	w2tPutRec(s, "npc", 500, "Synthetic Shared NPC", map[string]any{"level": int64(15)})
	w2tPutRec(s, "item", 5791, "Synthetic Book Item", map[string]any{"item_level": int64(1)})
	w2tPutRec(s, "item", 500, "Synthetic Shared Item", map[string]any{"item_level": int64(1)})
	w2tPutRec(s, "object", 31, "Synthetic Door", map[string]any{})
	w2tPutRec(s, "object", 19861, "Synthetic Crate Object", map[string]any{})
	w2tPutRec(s, "object", 500, "Synthetic Shared Object", map[string]any{})

	// Quest 10: NPC giver + zone/finishers that must never be substituted.
	w2tPutRec(s, "quest", 10, "Synthetic Ten", map[string]any{
		"zone_name": "Synthetic Zone",
		"givers":    []any{map[string]any{"id": int64(7724), "kind": "npc"}},
		"finishers": []any{map[string]any{"id": int64(272), "kind": "npc"}},
	})
	// Quest 1100: item giver + object starter (union 2).
	w2tPutRec(s, "quest", 1100, "Synthetic Journal", map[string]any{
		"givers":        []any{map[string]any{"id": int64(5791), "kind": "item"}},
		"object_givers": map[string]any{"object_ids": []any{int64(19861)}},
	})
	// Numeric decoy: a quest whose TITLE is "1100 rocks" must not shadow exact
	// numeric ID 1100 resolution.
	w2tPutRec(s, "quest", 9001, "1100 rocks", map[string]any{
		"givers": []any{map[string]any{"id": int64(5000), "kind": "npc"}},
	})
	w2tPutRec(s, "quest", 1, "Synthetic Quest One", map[string]any{
		"givers": []any{map[string]any{"id": int64(5000), "kind": "npc"}},
	})
	w2tPutRec(s, "quest", 9100, "Synthetic Twin", map[string]any{
		"givers": []any{map[string]any{"id": int64(7724), "kind": "npc"}},
	})
	w2tPutRec(s, "quest", 9101, "Synthetic Twin", map[string]any{
		"givers": []any{map[string]any{"id": int64(288), "kind": "npc"}},
	})
	// Quest 1200: object listed in both givers (kind object) and object_givers
	// must count ONCE.
	w2tPutRec(s, "quest", 1200, "Synthetic Dedupe", map[string]any{
		"givers":        []any{map[string]any{"id": int64(31), "kind": "object"}, map[string]any{"id": int64(77), "kind": "npc"}},
		"object_givers": map[string]any{"object_ids": []any{int64(31)}},
	})
	// Quest 1300: same numeric id across kinds must never collide.
	w2tPutRec(s, "quest", 1300, "Synthetic Shared Id", map[string]any{
		"givers":        []any{map[string]any{"id": int64(500), "kind": "npc"}, map[string]any{"id": int64(500), "kind": "item"}},
		"object_givers": map[string]any{"object_ids": []any{int64(500)}},
	})
	// Quest 1400: no held giver links (zone + finishers present).
	w2tPutRec(s, "quest", 1400, "Synthetic No Giver", map[string]any{
		"zone_name": "Synthetic Zone",
		"finishers": []any{map[string]any{"id": int64(272), "kind": "npc"}},
	})
	// Quest 1500: item-only giver. Quest 1600: object-only starter.
	w2tPutRec(s, "quest", 1500, "Synthetic Item Starter", map[string]any{
		"givers": []any{map[string]any{"id": int64(5791), "kind": "item"}},
	})
	w2tPutRec(s, "quest", 1600, "Synthetic Object Starter", map[string]any{
		"object_givers": map[string]any{"object_ids": []any{int64(19861)}},
	})
	return s
}

func TestQuestGiversExactNumericAndUnion(t *testing.T) {
	ctx := context.Background()
	st := qgNewStore()

	r := Ask(ctx, st, "who gives quest 1100?", nil)
	if r.Intent != questGiversIntent || r.Status != "answered" {
		t.Fatalf("intent/status = %s/%s reason=%s, want quest.givers/answered", r.Intent, r.Status, r.Reason)
	}
	if r.Entity == nil || r.Entity.Kind != "quest" || r.Entity.ID != 1100 {
		t.Fatalf("entity = %+v, want quest 1100", r.Entity)
	}
	if r.Fields["giver_total"] != 2 || r.Fields["giver_item_total"] != 1 || r.Fields["giver_object_total"] != 1 || r.Fields["giver_npc_total"] != 0 {
		t.Fatalf("giver totals = %+v", r.Fields)
	}
	arr, _ := r.Fields["givers"].([]any)
	if len(arr) != 2 {
		t.Fatalf("givers len = %d, want 2: %+v", len(arr), arr)
	}
	g0, _ := arr[0].(map[string]any)
	g1, _ := arr[1].(map[string]any)
	if g0["kind"] != "item" || g0["id"] != int64(5791) || g0["name"] != "Synthetic Book Item" {
		t.Errorf("givers[0] = %+v", g0)
	}
	if g1["kind"] != "object" || g1["id"] != int64(19861) || g1["name"] != "Synthetic Crate Object" {
		t.Errorf("givers[1] = %+v", g1)
	}
	main, body := Headline(r)
	wantMain := "Synthetic Journal (#1100) starts from item Synthetic Book Item (#5791) or object Synthetic Crate Object (#19861)"
	if main != wantMain {
		t.Errorf("main = %q, want %q", main, wantMain)
	}
	for _, want := range []string{"item Synthetic Book Item (#5791)", "object Synthetic Crate Object (#19861)", "2 held giver link"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q: %q", want, body)
		}
	}
	if strings.Contains(main, "$") || strings.Contains(body, "$") {
		t.Errorf("headline leaked $: %q | %q", main, body)
	}

	// Exact numeric ID resolution: quest 1 (not the decoy titled "1100 rocks").
	r1 := Ask(ctx, st, "who gives quest 1?", nil)
	if r1.Intent != questGiversIntent || r1.Entity == nil || r1.Entity.ID != 1 || r1.Fields["giver_total"] != 1 {
		t.Fatalf("numeric exact ID quest 1 failed: intent=%s entity=%+v fields=%+v", r1.Intent, r1.Entity, r1.Fields)
	}
	// Decoy by exact title still resolves the decoy when named explicitly
	// (bare "who gives 1100 rocks" is NOT numeric, so it resolves title 9001).
	rd := Ask(ctx, st, "who gives 1100 rocks?", nil)
	if rd.Intent != questGiversIntent || rd.Status != "answered" || rd.Entity == nil || rd.Entity.ID != 9001 {
		t.Errorf("title decoy resolution = intent=%s status=%s entity=%+v", rd.Intent, rd.Status, rd.Entity)
	}

	// Item-only and object-only starters are answerable.
	ri := Ask(ctx, st, "who gives quest 1500?", nil)
	if ri.Intent != questGiversIntent || ri.Status != "answered" || ri.Fields["giver_total"] != 1 || ri.Fields["giver_item_total"] != 1 {
		t.Errorf("item-only starter failed: %+v", ri)
	}
	ro := Ask(ctx, st, "who gives quest 1600?", nil)
	if ro.Intent != questGiversIntent || ro.Status != "answered" || ro.Fields["giver_total"] != 1 || ro.Fields["giver_object_total"] != 1 {
		t.Errorf("object-only starter failed: %+v", ro)
	}
	if !containsSubstr(ro.Provenance, "annot:foreverfraddons") {
		t.Errorf("object starter provenance missing annot:foreverfraddons layer: %+v", ro.Provenance)
	}
}

func containsSubstr(list []string, sub string) bool {
	for _, s := range list {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func TestQuestGiversNPCPhrasingsAndHeadline(t *testing.T) {
	ctx := context.Background()
	st := qgNewStore()

	queries := []string{
		"who gives quest 10?",
		"where do I pick up quest 10?",
		"where can I get quest 10?",
		"where do I get quest Synthetic Ten?",
		"who gives Synthetic Ten",
		"where do I pick up Synthetic Ten?",
	}
	for _, q := range queries {
		r := Ask(ctx, st, q, nil)
		if r.Intent != questGiversIntent || r.Status != "answered" {
			t.Errorf("%q -> intent=%s status=%s reason=%s", q, r.Intent, r.Status, r.Reason)
			continue
		}
		if r.Entity == nil || r.Entity.ID != 10 {
			t.Errorf("%q entity = %+v, want quest 10", q, r.Entity)
		}
		if r.Fields["giver_total"] != 1 || r.Fields["giver_npc_total"] != 1 {
			t.Errorf("%q totals = %+v", q, r.Fields)
		}
		arr, _ := r.Fields["givers"].([]any)
		if len(arr) != 1 {
			t.Errorf("%q givers = %+v", q, arr)
			continue
		}
		if m, _ := arr[0].(map[string]any); m["kind"] != "npc" || m["id"] != int64(7724) || m["name"] != "Synthetic Giver" {
			t.Errorf("%q givers[0] = %+v", q, arr[0])
		}
		main, body := Headline(r)
		if main != "Pick up Synthetic Ten from Synthetic Giver (#7724)" {
			t.Errorf("%q main = %q", q, main)
		}
		if strings.Contains(main, "Zone") || strings.Contains(body, "Synthetic Zone") || strings.Contains(body, "finisher") {
			t.Errorf("%q substituted zone/finisher: %q | %q", q, main, body)
		}
	}
}

func TestQuestGiversDedupeAndKindSeparation(t *testing.T) {
	ctx := context.Background()
	st := qgNewStore()

	// Object 31 in both givers(kind object) and object_givers -> counted once.
	r := Ask(ctx, st, "who gives quest 1200?", nil)
	if r.Intent != questGiversIntent || r.Status != "answered" {
		t.Fatalf("quest 1200: %s/%s", r.Intent, r.Status)
	}
	if r.Fields["giver_total"] != 2 || r.Fields["giver_object_total"] != 1 || r.Fields["giver_npc_total"] != 1 {
		t.Fatalf("quest 1200 totals = %+v (dedupe failed)", r.Fields)
	}
	arr, _ := r.Fields["givers"].([]any)
	a0, _ := arr[0].(map[string]any)
	a1, _ := arr[1].(map[string]any)
	if a0["kind"] != "npc" || a0["id"] != int64(77) || a1["kind"] != "object" || a1["id"] != int64(31) {
		t.Errorf("quest 1200 order = %+v | %+v", a0, a1)
	}

	// Same numeric id 500 across npc/item/object -> 3 distinct links.
	r2 := Ask(ctx, st, "who gives quest 1300?", nil)
	if r2.Intent != questGiversIntent || r2.Status != "answered" {
		t.Fatalf("quest 1300: %s/%s", r2.Intent, r2.Status)
	}
	if r2.Fields["giver_total"] != 3 || r2.Fields["giver_npc_total"] != 1 || r2.Fields["giver_item_total"] != 1 || r2.Fields["giver_object_total"] != 1 {
		t.Fatalf("quest 1300 totals = %+v (kind collision)", r2.Fields)
	}
	arr2, _ := r2.Fields["givers"].([]any)
	kinds := []string{}
	for _, el := range arr2 {
		m, _ := el.(map[string]any)
		kinds = append(kinds, exStr(m["kind"]))
	}
	if strings.Join(kinds, ",") != "npc,item,object" {
		t.Errorf("quest 1300 order = %v, want npc,item,object", kinds)
	}
	if !containsSubstr(r2.Provenance, "annot:foreverfraddons") {
		t.Errorf("object_givers contribution provenance missing: %+v", r2.Provenance)
	}
}

func TestQuestGiversPartialNotFoundAmbiguous(t *testing.T) {
	ctx := context.Background()
	st := qgNewStore()

	r := Ask(ctx, st, "who gives quest 1400?", nil)
	if r.Intent != questGiversIntent || r.Status != "partial" || r.Reason != "quest_giver_not_recorded" {
		t.Fatalf("quest 1400 = intent=%s status=%s reason=%s", r.Intent, r.Status, r.Reason)
	}
	if len(r.Missing) != 1 || r.Missing[0] != "givers" {
		t.Errorf("missing = %v, want [givers]", r.Missing)
	}
	if r.Fields["giver_total"] != 0 {
		t.Errorf("giver_total = %v, want 0", r.Fields["giver_total"])
	}
	main, body := Headline(r)
	if main != "Giver not recorded for Synthetic No Giver" {
		t.Errorf("partial main = %q", main)
	}
	if strings.Contains(main, "Synthetic Zone") || strings.Contains(body, "Synthetic Zone") || strings.Contains(body, "Chef Grual") {
		t.Errorf("partial substituted zone/finisher: %q | %q", main, body)
	}

	nf := Ask(ctx, st, "who gives quest 999999?", nil)
	if nf.Intent != questGiversIntent || nf.Status != "not_found" || nf.Reason != "quest_not_found" {
		t.Errorf("unknown quest = intent=%s status=%s reason=%s", nf.Intent, nf.Status, nf.Reason)
	}
	if m, _ := Headline(nf); m != "No such quest" {
		t.Errorf("not_found main = %q", m)
	}

	amb := Ask(ctx, st, "who gives quest Synthetic Twin?", nil)
	if amb.Intent != questGiversIntent || amb.Status != "ambiguous" || len(amb.Candidates) != 2 {
		t.Errorf("ambiguous = intent=%s status=%s cands=%+v", amb.Intent, amb.Status, amb.Candidates)
	}
	if m, _ := Headline(amb); m != "Multiple quests share this title" {
		t.Errorf("ambiguous main = %q", m)
	}
	ambBare := Ask(ctx, st, "who gives Synthetic Twin", nil)
	if ambBare.Intent != questGiversIntent || ambBare.Status != "ambiguous" {
		t.Errorf("bare ambiguous = intent=%s status=%s", ambBare.Intent, ambBare.Status)
	}
}

func TestQuestGiversNonHijackControls(t *testing.T) {
	ctx := context.Background()
	st := qgNewStore()

	cases := []struct {
		q          string
		wantIntent string // optional exact pin
	}{
		{q: "who teaches Frostbolt rank 1?", wantIntent: "trainers.taught_by"},
		{q: "where can I get coarse thread?"},
		{q: "where can I get item 10284?"},
		{q: "who gives Frostbolt"},
		{q: "who gives item 100"},
		{q: "where do I pick up Coarse Thread?"},
		{q: "where do I turn in quest 10?", wantIntent: questTurnInIntent},
		{q: "who do I turn in quest 10 to?", wantIntent: questTurnInIntent},
		{q: "chain for quest 135", wantIntent: "quest.fact"},
	}
	for _, tc := range cases {
		r := Ask(ctx, st, tc.q, nil)
		if r.Intent == questGiversIntent {
			t.Errorf("non-hijack control %q rerouted to quest.givers: %+v", tc.q, r)
			continue
		}
		if tc.wantIntent != "" && r.Intent != tc.wantIntent {
			t.Errorf("%q intent = %q, want %q", tc.q, r.Intent, tc.wantIntent)
		}
	}

	// Explicit unknown quest target must be an honest quest.givers not_found,
	// never an item.sources misroute.
	nf := Ask(ctx, st, "where can I get quest Zzzunknown?", nil)
	if nf.Intent != questGiversIntent || nf.Status != "not_found" || nf.Reason != "quest_not_found" {
		t.Errorf("explicit unknown quest = intent=%s status=%s reason=%s", nf.Intent, nf.Status, nf.Reason)
	}
}
