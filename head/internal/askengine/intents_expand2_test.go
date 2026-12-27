package askengine

import (
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadCSVQueriesByName(t *testing.T, names []string) []string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "toolkit", "validation")
	var out []string
	for _, name := range names {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		r := csv.NewReader(f)
		r.FieldsPerRecord = -1
		recs, err := r.ReadAll()
		f.Close()
		if err != nil || len(recs) < 2 {
			t.Fatalf("read %s: err=%v rows=%d", name, err, len(recs))
		}
		qi := -1
		for i, h := range recs[0] {
			if h == "query" {
				qi = i
				break
			}
		}
		if qi < 0 {
			t.Fatalf("no query column in %s", name)
		}
		for _, row := range recs[1:] {
			if qi < len(row) {
				out = append(out, row[qi])
			}
		}
	}
	return out
}

// Collision gate: every new phase-2 regex must match 0 of the 323 frozen rows
// AND 0 of phase-1's 21 rows (ask-eval-13-expand.csv).
func TestExpand2PatternsMatchZeroFrozenAndPhase1(t *testing.T) {
	queries := loadCSVQueriesByName(t, append(append([]string{}, frozenAskEvalFiles...), "ask-eval-13-expand.csv"))
	if len(queries) != 344 {
		t.Fatalf("frozen+phase1 query count = %d, want 344", len(queries))
	}
	patterns := expand2AllPatterns()
	if len(patterns) == 0 {
		t.Fatal("no phase-2 patterns registered")
	}
	for i, re := range patterns {
		for _, q := range queries {
			if re.MatchString(q) {
				t.Errorf("expand2AllPatterns[%d] %s matches existing query %q", i, re.String(), q)
			}
		}
	}
	t.Logf("phase-2 collision check: %d new patterns x %d (323 frozen + 21 phase-1) queries = 0 collisions", len(patterns), len(queries))
}

// alwaysHitStore pretends every record exists so non-interception tests catch
// any pattern that would claim an existing query and then resolve it.
type alwaysHitStore struct {
	memStore
}

func (s *alwaysHitStore) SearchRecordsByName(_ context.Context, kind, _ string) ([]RecordData, error) {
	if kind == "item" {
		// Item domain populated in double: bare-name pairs defer to item compare.
		return []RecordData{{Kind: "item", ID: 1, Name: "Item", Fields: map[string]any{"name": "Item"}}}, nil
	}
	return nil, nil
}

func (s *alwaysHitStore) GetRecord(_ context.Context, kind string, id int64) (*RecordData, error) {
	return &RecordData{
		Kind: kind, ID: id, Name: "Synthetic Record", Build: "1.60.1.71619",
		Fields: map[string]any{"name": "Synthetic Record", "title": "Synthetic Title", "level": 10},
	}, nil
}

func (s *alwaysHitStore) QueryItemSet(_ context.Context, _ string) (*Response, error) {
	return &Response{Status: "answered", Intent: "item_set", Fields: map[string]any{}}, nil
}

func (s *alwaysHitStore) QueryRareNPCs(_ context.Context, _ string) (*Response, error) {
	v := &ViewPayload{Kind: "rare", Rows: []map[string]any{{"id": 1}}, TotalMatch: expand2IntPtr(1), Listed: expand2IntPtr(1)}
	return &Response{Status: "answered", Intent: "npc.rare", View: v}, nil
}

func TestExpand2PreDispatchNeverClaimsExistingQueries(t *testing.T) {
	queries := loadCSVQueriesByName(t, append(append([]string{}, frozenAskEvalFiles...), "ask-eval-13-expand.csv"))
	st := &alwaysHitStore{}
	ctx := context.Background()
	for _, q := range queries {
		if _, ok := expand2PreDispatch(ctx, st, q); ok {
			t.Errorf("expand2PreDispatch claimed existing query %q", q)
		}
		if _, ok := compareGenericBranch(ctx, st, q); ok {
			t.Errorf("compareGenericBranch hijacked existing query %q", q)
		}
	}
}

func TestExpand2PreDispatchClaimsNewShapes(t *testing.T) {
	st := &alwaysHitStore{}
	ctx := context.Background()
	for _, q := range []string{
		"which quests does Jitters give?",
		"how many pieces are in set 201?",
		"how many rare mobs are in Redridge Mountains?",
		"how many rare mobs in Redridge Mountains?",
		"when is the Darkmoon Faire?",
		"when is Feast of Winter Veil?",
	} {
		r, ok := expand2PreDispatch(ctx, st, q)
		if !ok || r == nil {
			t.Fatalf("expected expand2PreDispatch to claim %q", q)
		}
	}
}

func TestExpand2GenericCompareUnit(t *testing.T) {
	st := &memStore{
		build: "1.60.1.71619",
		records: map[string]map[int64]*RecordData{
			"quest": {
				5:  {Kind: "quest", ID: 5, Name: "A", Fields: map[string]any{"title": "A", "level": 20, "min_level": 17, "side": 1, "type": 0, "zone_name": "Duskwood"}, Provenance: []string{"client (1.60.1.71619)"}},
				93: {Kind: "quest", ID: 93, Name: "B", Fields: map[string]any{"title": "B", "level": 20, "min_level": 17, "side": 1, "type": 0, "zone_name": "Duskwood"}, Provenance: []string{"client (1.60.1.71619)"}},
			},
			"npc": {
				10: {Kind: "npc", ID: 10, Name: "Twin", Fields: map[string]any{"name": "Twin", "level": 10}},
				11: {Kind: "npc", ID: 11, Name: "Twin", Fields: map[string]any{"name": "Twin", "level": 11}},
				12: {Kind: "npc", ID: 12, Name: "Other", Fields: map[string]any{"name": "Other", "level": 5}},
			},
			"item_set": {
				201: {Kind: "item_set", ID: 201, Name: "Set A", Fields: map[string]any{"name": "Set A", "members": []any{1, 2, 3}, "required_skill": 0, "required_skill_rank": 0}, Provenance: []string{"client (1.60.1.71619)"}},
				202: {Kind: "item_set", ID: 202, Name: "Set B", Fields: map[string]any{"name": "Set B", "members": []any{1, 2}, "required_skill": 0, "required_skill_rank": 0}, Provenance: []string{"client (1.60.1.71619)"}},
			},
		},
	}
	ctx := context.Background()

	r := genericCompareAnswer(ctx, st, "quest", "quest 5", "quest 93")
	if r.Status != "answered" || r.Intent != intentCompareQuests || len(r.Entities) != 2 || r.View == nil || r.View.Kind != viewKindCompareRecords {
		t.Fatalf("quest compare got %+v", r)
	}

	// Piece count derives from the members list.
	gs, ok := compareGenericBranch(ctx, st, "Compare set 201 and set 202")
	if !ok || gs.Status != "answered" || gs.Intent != intentCompareSets || gs.View == nil {
		t.Fatalf("set compare got ok=%v %+v", ok, gs)
	}
	pieceOK := false
	for _, row := range gs.View.Rows {
		if row["field"] == "piece_count" && row["left"] == 3 {
			pieceOK = true
		}
	}
	if !pieceOK {
		t.Fatalf("set 201 piece_count row missing or wrong in %+v", gs.View.Rows)
	}

	// Bare NPC compare via branch + fail-closed tie on name "Twin".
	r2, ok := compareGenericBranch(ctx, st, "Compare Twin and Other")
	if !ok || r2.Status != "ambiguous" || r2.Intent != intentCompareNPCs || len(r2.Candidates) == 0 {
		t.Fatalf("tie compare expected ambiguous candidates, got ok=%v %+v", ok, r2)
	}

	// Holiday schedule on non-PG store is an honest layer clarify with stable intent.
	h := handleHolidaySchedule(ctx, st, "Darkmoon Faire")
	if h.Status != "clarify" || h.Intent != intentHolidaySchedule || h.Reason != "holiday_layer_unavailable" {
		t.Fatalf("non-PG holiday got %+v", h)
	}
	_, hb := expand2Headline(h)
	if strings.Contains(hb, "Reported, not guessed.") {
		t.Fatalf("holiday clarify body still carries retired tagline: %q", hb)
	}
}

func TestExpand2ItemSetTieCandidatesNonNil(t *testing.T) {
	// Item_set name tie: Candidates must be non-nil empty (never nil -> JSON null),
	// with the tied set IDs still disclosed in the body rather than fabricated as
	// out-of-enum AskCandidate rows.
	tieStore := &memStore{
		build: "1.60.1.71619",
		records: map[string]map[int64]*RecordData{
			"item_set": {
				201:  {Kind: "item_set", ID: 201, Name: "Arcanist Regalia", Fields: map[string]any{"name": "Arcanist Regalia"}},
				2138: {Kind: "item_set", ID: 2138, Name: "Arcanist Regalia", Fields: map[string]any{"name": "Arcanist Regalia"}},
			},
		},
	}
	ctx := context.Background()
	tie, ok := compareGenericBranch(ctx, tieStore, "Compare set Arcanist Regalia and set 201")
	if !ok || tie.Status != "ambiguous" || tie.Intent != intentCompareSets {
		t.Fatalf("item_set tie expected compare.sets ambiguous, got ok=%v %+v", ok, tie)
	}
	if tie.Candidates == nil || len(tie.Candidates) != 0 {
		t.Fatalf("item_set tie Candidates = %#v, want non-nil empty slice", tie.Candidates)
	}
	_, tieBody := expand2Headline(*tie)
	if !strings.Contains(tieBody, "#201") || !strings.Contains(tieBody, "#2138") {
		t.Fatalf("item_set tie body must list both held set IDs: %q", tieBody)
	}
}
