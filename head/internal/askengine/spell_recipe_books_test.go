package askengine

import (
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// recipeLearnStore is a hermetic Store fixture for the Slice 13 recipe-book
// learn-source path. QueryTrainersTaughtBy mirrors the production
// Oracle2Store response composition using the real recipe helpers
// (trainerRecipeBookRows / trainerAnswerHasLearnSource / trainerTaughtByAlt).
type recipeLearnStore struct {
	*memStore
	recipes  map[int64][]oracle2.RecipeBookLink
	trainers map[int64][]int64
}

func (s *recipeLearnStore) QueryTrainersTaughtBy(_ context.Context, rec *RecordData) (*Response, error) {
	links := s.recipes[rec.ID]
	rows := trainerRecipeBookRows(links)
	trainerIDs := s.trainers[rec.ID]
	fields := map[string]any{
		"recorded_count":           len(trainerIDs),
		"learned_from_items":       []map[string]any{},
		"learned_from_items_total": 0,
		"recipe_book_items":        rows,
		"recipe_book_items_total":  len(rows),
	}
	entity := &Entity{Kind: "spell", ID: rec.ID, Name: rec.Name, Href: kindHref("spell", rec.ID)}
	if !trainerAnswerHasLearnSource(len(trainerIDs), nil, rows) {
		return &Response{Status: "not_found", Intent: "trainers.taught_by", Reason: "trainer_not_found", Entity: entity, Fields: fields}, nil
	}
	entities := make([]Entity, 0, len(rows)+len(trainerIDs))
	for _, rb := range links {
		entities = append(entities, Entity{Kind: "item", ID: rb.ItemID, Name: rb.Name, Href: rb.Href})
	}
	viewRows := make([]map[string]any, 0, len(trainerIDs))
	for i, nid := range trainerIDs {
		entities = append(entities, Entity{Kind: "npc", ID: nid, Name: "NPC " + string(rune('A'+i)), Href: kindHref("npc", nid)})
		viewRows = append(viewRows, map[string]any{"npc_id": nid, "name": "NPC " + string(rune('A'+i))})
	}
	view := &ViewPayload{
		Kind:       "trainers_taught_by",
		Alt:        trainerTaughtByAlt(rec, len(trainerIDs), 0, len(rows), nil, fields),
		TotalMatch: intPtr(len(trainerIDs)), Cap: 200, Rows: viewRows,
		Provenance: []string{}, Gaps: []GapEntry{},
	}
	return &Response{Status: "answered", Intent: "trainers.taught_by", Entity: entity, Entities: entities, Fields: fields, View: view}, nil
}

func syntheticRecipeBookLinks() (map[int64][]oracle2.RecipeBookLink, map[int64][]int64) {
	stmts := []oracle2.StatementRow{
		{Kind: "item", EntityID: "4002", Property: "recipe_teaches", ValueJSON: `{"spell_ids":[500],"count":1}`, Layer: "annot:foreverfraddons"},
		{Kind: "item", EntityID: "4001", Property: "recipe_teaches", ValueJSON: `{"spell_ids":[500, 600],"count":2}`, Layer: "annot:foreverfraddons"},
		{Kind: "item", EntityID: "4001", Property: "name", ValueJSON: `"Synthetic Recipe Book A"`},
		{Kind: "item", EntityID: "4002", Property: "name", ValueJSON: `"Synthetic Recipe Book B"`},
	}
	byItem := oracle2.ParseRecipeTeachesStatements(stmts)
	names := oracle2.ParseItemNameStatements(stmts)
	return map[int64][]oracle2.RecipeBookLink{
		500: oracle2.RecipeBookLinksForSpell(500, byItem, names),
		600: oracle2.RecipeBookLinksForSpell(600, byItem, names),
	}, nil
}

func newRecipeLearnStore() *recipeLearnStore {
	rec := func(id int64, name string) *RecordData {
		return &RecordData{Kind: "spell", ID: id, Name: name, Build: "1.60.1.71619", Fields: map[string]any{"name": name, "subtext": "Rank 1"}}
	}
	mem := &memStore{
		build: "1.60.1.71619",
		records: map[string]map[int64]*RecordData{
			"spell": {
				500: rec(500, "Synthetic Spell X"),
				600: rec(600, "Synthetic Recipe Spell"),
				900: rec(900, "Synthetic Trainer Spell"),
			},
		},
	}
	links, _ := syntheticRecipeBookLinks()
	return &recipeLearnStore{
		memStore: mem,
		recipes:  links,
		trainers: map[int64][]int64{900: {7001, 7002}},
	}
}

func TestTrainerAnswerRecipeBookOnlyIsAnsweredAndNamesBooks(t *testing.T) {
	store := newRecipeLearnStore()
	rec, _ := store.GetRecord(context.Background(), "spell", 500)
	resp, err := store.QueryTrainersTaughtBy(context.Background(), rec)
	if err != nil {
		t.Fatalf("QueryTrainersTaughtBy err = %v", err)
	}
	if resp.Status != "answered" {
		t.Fatalf("status = %q (reason %q), want answered for recipe-book-only spell", resp.Status, resp.Reason)
	}
	if resp.Fields["recipe_book_items_total"].(int) != 2 {
		t.Fatalf("recipe_book_items_total = %v, want 2", resp.Fields["recipe_book_items_total"])
	}
	if resp.View == nil {
		t.Fatalf("missing view")
	}
	if len(resp.View.Rows) != 0 {
		t.Fatalf("recipe books leaked into NPC trainer rows: %#v", resp.View.Rows)
	}
	if !strings.Contains(resp.View.Alt, "2 recipe-book item(s) teach Synthetic Spell X") {
		t.Errorf("alt = %q", resp.View.Alt)
	}
	main, body := trainersHeadline(*resp)
	if strings.Contains(main, "No trainers or item learn sources held") {
		t.Fatalf("recipe-book spell must not headline as not_found: %q", main)
	}
	if !strings.Contains(main, "Synthetic Recipe Book A (item 4001)") || !strings.Contains(main, "recipe book") {
		t.Errorf("main = %q, want recipe-book lead naming the book", main)
	}
	for _, want := range []string{
		"annot:foreverfraddons item.recipe_teaches",
		"recipe-book-client-crosschecked",
		oracle2.ForeverFraddonsAttribution,
		oracle2.RecipeBookCorroboration,
		"Synthetic Recipe Book A (item 4001, /items/4001)",
		"Synthetic Recipe Book B (item 4002, /items/4002)",
		"No trainer rows held for this spell.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q: %q", want, body)
		}
	}
	if strings.Contains(strings.ToLower(main+" "+body), "wowhead") {
		t.Errorf("wowhead leaked into answer")
	}
	// Item book entities are typed as items, never as NPC rows.
	sawBookA := false
	for _, e := range resp.Entities {
		if e.Kind == "item" && e.ID == 4001 && e.Name == "Synthetic Recipe Book A" && e.Href == "/items/4001" {
			sawBookA = true
		}
	}
	if !sawBookA {
		t.Errorf("missing item entity for recipe book 4001: %#v", resp.Entities)
	}
}

func TestAskLearnQueriesAnswerFromRecipeBooks(t *testing.T) {
	for _, q := range []string{
		"where do I learn spell 500?",
		"who teaches spell 500?",
		"how do I learn spell 500?",
	} {
		store := newRecipeLearnStore()
		resp := Ask(context.Background(), store, q, nil)
		if resp.Status != "answered" || resp.Intent != "trainers.taught_by" {
			t.Errorf("%q -> status/intent %s/%s reason %s, want answered/trainers.taught_by", q, resp.Status, resp.Intent, resp.Reason)
			continue
		}
		if resp.Fields["recipe_book_items_total"].(int) != 2 {
			t.Errorf("%q recipe_book_items_total = %v, want 2", q, resp.Fields["recipe_book_items_total"])
		}
		main, body := Headline(resp)
		if strings.Contains(main+" "+body, "No trainers or item learn sources held") {
			t.Errorf("%q still answers no learn sources: %q / %q", q, main, body)
		}
		if !strings.Contains(main+body, "4001") || !strings.Contains(main+body, "4002") {
			t.Errorf("%q answer must include held book item IDs: %q / %q", q, main, body)
		}
		if strings.Contains(strings.ToLower(main+" "+body), "wowhead") {
			t.Errorf("%q leaked wowhead", q)
		}
	}
}

func TestAskTrainerSpellWithNoRecipeBooksLeavesTrainerCountsUntouched(t *testing.T) {
	store := newRecipeLearnStore()
	resp := Ask(context.Background(), store, "who teaches spell 900?", nil)
	if resp.Status != "answered" || resp.Intent != "trainers.taught_by" {
		t.Fatalf("status/intent = %s/%s, want answered/trainers.taught_by", resp.Status, resp.Intent)
	}
	if got := resp.Fields["recorded_count"]; got != 2 {
		t.Fatalf("recorded_count = %v, want 2", got)
	}
	if got := resp.Fields["recipe_book_items_total"]; got != 0 {
		t.Fatalf("recipe_book_items_total = %v, want 0", got)
	}
	if len(resp.View.Rows) != 2 {
		t.Fatalf("view rows = %d, want 2 trainer rows", len(resp.View.Rows))
	}
	main, body := trainersHeadline(resp)
	if main != "2 recorded trainers teach Synthetic Trainer Spell" {
		t.Errorf("main = %q, want unchanged trainer-count lead", main)
	}
	if strings.Contains(body, "recipe-book item learn source") {
		t.Errorf("trainer-only body must not mention recipe books: %q", body)
	}

	// "how do I learn spell 900?" has no recipe books, so the narrow
	// pre-dispatch must not hijack it away from the previous spell.fact path.
	if r, ok := spellLearnHowPreDispatch(context.Background(), store, "how do I learn spell 900?"); ok {
		t.Errorf("how-do-I-learn must not intercept a spell without recipe books: %#v", r)
	}
}

func TestTrainerAnswerHasLearnSourceCases(t *testing.T) {
	rows := []map[string]any{{"item_id": int64(4001)}}
	if trainerAnswerHasLearnSource(0, nil, nil) {
		t.Errorf("0 trainers, 0 items, 0 books must have no source")
	}
	if !trainerAnswerHasLearnSource(0, nil, rows) {
		t.Errorf("recipe books alone must count as a held learn source")
	}
	if !trainerAnswerHasLearnSource(2, nil, nil) {
		t.Errorf("trainers alone must count as a held learn source")
	}
}
