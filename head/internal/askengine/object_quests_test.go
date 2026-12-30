package askengine

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// objectQuestsFakeStore mirrors the real Oracle2Store union reader and counts
// SearchRecordsByName calls so the numeric-ID exact-resolution rule is
// observable.
type objectQuestsFakeStore struct {
	*memStore
	unions          map[int64]*oracle2.ObjectStarterQuestsForObject
	nameSearchCalls []string
}

func (s *objectQuestsFakeStore) SearchRecordsByName(ctx context.Context, kind, name string) ([]RecordData, error) {
	s.nameSearchCalls = append(s.nameSearchCalls, name)
	return s.memStore.SearchRecordsByName(ctx, kind, name)
}

func (s *objectQuestsFakeStore) nameSearchCount(query string) int {
	n := 0
	for _, q := range s.nameSearchCalls {
		if q == query {
			n++
		}
	}
	return n
}

func (s *objectQuestsFakeStore) ObjectStarterQuests(_ context.Context, objectID int64) (*oracle2.ObjectStarterQuestsForObject, error) {
	if res, ok := s.unions[objectID]; ok {
		return res, nil
	}
	return oracle2.ObjectStartersForObjectFromStatements(objectID, nil, nil, nil), nil
}

func syntheticObjectStarterUnion(objectID int64, qids []int64, givers map[int64][]int64, names map[int64]string) *oracle2.ObjectStarterQuestsForObject {
	objJSON, _ := json.Marshal(qids)
	objStmts := []oracle2.StatementRow{{
		GUID: "obj", Kind: "object", EntityID: strconv.FormatInt(objectID, 10), Property: "quest_ids",
		ValueJSON: string(objJSON), Layer: "world:questie", Source: "world:questie quest", TargetBuild: "1.60.1.69893",
	}}
	var giverStmts []oracle2.StatementRow
	for qid, oids := range givers {
		val, _ := json.Marshal(map[string]any{
			"object_ids":    oids,
			"count":         len(oids),
			"attribution":   oracle2.ForeverFraddonsAttribution,
			"source":        oracle2.ObjectGiversSource,
			"target_build":  oracle2.ObjectGiversBuild,
			"slice_build":   oracle2.ObjectGiversSliceBuild,
			"source_commit": oracle2.ObjectGiversSourceCommit,
		})
		giverStmts = append(giverStmts, oracle2.StatementRow{
			GUID: "g" + strconv.FormatInt(qid, 10), Kind: "quest", EntityID: strconv.FormatInt(qid, 10),
			Property: "object_givers", ValueJSON: string(val), Layer: oracle2.ObjectGiversLayer,
			Source: oracle2.ObjectGiversSource, TargetBuild: oracle2.ObjectGiversBuild,
		})
	}
	return oracle2.ObjectStartersForObjectFromStatements(objectID, objStmts, giverStmts, names)
}

func newObjectQuestsFakeStore() *objectQuestsFakeStore {
	rec := func(kind string, id int64, name string) *RecordData {
		return &RecordData{Kind: kind, ID: id, Name: name, Build: "1.60.1.71619", Fields: map[string]any{"name": name}}
	}
	objects := map[int64]*RecordData{
		31:  rec("object", 31, "Synthetic Target Object"),
		51:  rec("object", 51, "Synthetic Empty Object"),
		41:  rec("object", 41, "Synthetic Twin Object"),
		42:  rec("object", 42, "Synthetic Twin Object"),
		310: rec("object", 310, "Synthetic Decoy 31 Alpha"),
		311: rec("object", 311, "Synthetic Decoy 31 Beta"),
		312: rec("object", 312, "Synthetic Decoy 31 Gamma"),
	}
	mem := &memStore{
		build: "1.60.1.71619",
		records: map[string]map[int64]*RecordData{
			"object": objects,
			"quest": {
				100: {Kind: "quest", ID: 100, Name: "Synthetic Quest In QuestIDs", Fields: map[string]any{"title": "Synthetic Quest In QuestIDs"}},
				200: {Kind: "quest", ID: 200, Name: "Synthetic Quest Object Only", Fields: map[string]any{"title": "Synthetic Quest Object Only"}},
				50:  {Kind: "quest", ID: 50, Name: "Synthetic Quest Both", Fields: map[string]any{"title": "Synthetic Quest Both"}},
			},
			"npc": {
				31: rec("npc", 31, "Synthetic Wrong Kind NPC"),
			},
		},
	}
	u31 := syntheticObjectStarterUnion(31,
		[]int64{100, 50},
		map[int64][]int64{200: {31}, 50: {31}},
		map[int64]string{100: "Synthetic Quest In QuestIDs", 200: "Synthetic Quest Object Only", 50: "Synthetic Quest Both"},
	)
	return &objectQuestsFakeStore{
		memStore: mem,
		unions:   map[int64]*oracle2.ObjectStarterQuestsForObject{31: u31},
	}
}

func TestAskObjectQuestsNumericIDResolvesExactlyWithSubstringDecoys(t *testing.T) {
	queries := []string{
		"what quests does object 31 start?",
		"What quests do object 31 start?",
		"which quests start from object 31?",
		"quests started by object 31",
		"quests from object #31?",
	}
	for _, q := range queries {
		s := newObjectQuestsFakeStore()
		// Fixture guard: a raw substring search for "31" must hit >=3 decoy
		// object names, otherwise name ambiguity could not mask a numeric bug.
		rawRecs, _ := s.memStore.SearchRecordsByName(context.Background(), "object", "31")
		if len(rawRecs) < 3 {
			t.Fatalf("fixture decoy guard: SearchRecordsByName(\"31\") returned %d records, want >=3 substring decoy objects", len(rawRecs))
		}
		s.nameSearchCalls = nil
		resp := Ask(context.Background(), s, q, nil)
		if resp.Status != "answered" || resp.Intent != intentObjectQuests {
			t.Errorf("%q -> status/intent %s/%s reason %s, want answered/object.quests", q, resp.Status, resp.Intent, resp.Reason)
			continue
		}
		if resp.Entity == nil || resp.Entity.Kind != "object" || resp.Entity.ID != 31 {
			t.Errorf("%q entity = %+v, want object 31", q, resp.Entity)
			continue
		}
		if got := fieldInt64(resp.Fields, "object_quests_total"); got != 3 {
			t.Errorf("%q object_quests_total = %d, want 3", q, got)
		}
		if got := fieldInt64(resp.Fields, "net_new_object_giver_total"); got != 1 {
			t.Errorf("%q net_new_object_giver_total = %d, want 1", q, got)
		}
		if resp.View == nil {
			t.Errorf("%q missing view", q)
			continue
		}
		if got := len(resp.View.Rows); got != 3 {
			t.Errorf("%q view rows = %d, want 3", q, got)
		}
		if resp.View.TotalMatch == nil || *resp.View.TotalMatch != len(resp.View.Rows) || *resp.View.TotalMatch != 3 {
			t.Errorf("%q view total_matching = %v, want len(rows)=3", q, resp.View.TotalMatch)
		}
		if resp.View.Cap != 200 || resp.View.Truncated {
			t.Errorf("%q view cap/truncated = %d/%v, want 200/false", q, resp.View.Cap, resp.View.Truncated)
		}
		gotIDs := map[int64]bool{}
		gotSources := map[int64][2]bool{}
		for _, row := range resp.View.Rows {
			qid, _ := exInt64(row["id"])
			gotIDs[qid] = true
			if row["quest_id"] != row["id"] {
				t.Errorf("%q row quest_id/id mismatch: %v", q, row)
			}
			if row["href"] != "/quests/"+strconv.FormatInt(qid, 10) {
				t.Errorf("%q row href = %v, want /quests/%d", q, row["href"], qid)
			}
			if exStr(row["name"]) == "" {
				t.Errorf("%q row missing name: %v", q, row)
			}
			inQ, _ := row["in_quest_ids"].(bool)
			inG, _ := row["in_object_givers"].(bool)
			gotSources[qid] = [2]bool{inQ, inG}
		}
		for _, want := range []int64{100, 200, 50} {
			if !gotIDs[want] {
				t.Errorf("%q view rows missing quest %d (rows=%v)", q, want, resp.View.Rows)
			}
		}
		if gotSources[100] != [2]bool{true, false} || gotSources[200] != [2]bool{false, true} || gotSources[50] != [2]bool{true, true} {
			t.Errorf("%q row source flags = %v, want quest_ids-only / givers-only / both", q, gotSources)
		}
		if n := s.nameSearchCount("31"); n != 0 {
			t.Errorf("%q called SearchRecordsByName(%q) %d times, want 0 (numeric IDs must resolve by exact ID)", q, "31", n)
		}
		main, body := Headline(resp)
		joined := main + " " + body
		for _, want := range []string{"3 held quest link", "object.quest_ids", "object_givers", oracle2.ForeverFraddonsAttribution} {
			if !strings.Contains(joined, want) {
				t.Errorf("%q main/body missing %q: %s | %s", q, want, main, body)
			}
		}
		assertNoWowhead(t, q, resp)
	}
}

func TestAskObjectQuestsByNameAndAmbiguousExactName(t *testing.T) {
	s := newObjectQuestsFakeStore()
	resp := Ask(context.Background(), s, "which quests start from object Synthetic Target Object?", nil)
	if resp.Status != "answered" || resp.Intent != intentObjectQuests {
		t.Fatalf("name query -> %s/%s reason %s, want answered/object.quests", resp.Status, resp.Intent, resp.Reason)
	}
	if resp.Entity == nil || resp.Entity.ID != 31 {
		t.Errorf("name query entity = %+v, want object 31", resp.Entity)
	}
	if resp.View == nil || len(resp.View.Rows) != 3 {
		t.Errorf("name query union rows = %+v, want 3", resp.View)
	}

	amb := Ask(context.Background(), s, "what quests does object Synthetic Twin Object start?", nil)
	if amb.Status != "ambiguous" || amb.Intent != intentObjectQuests || amb.Reason != "object_ambiguous" {
		t.Fatalf("twin-name query -> %s/%s/%s, want ambiguous/object.quests/object_ambiguous", amb.Status, amb.Intent, amb.Reason)
	}
	if len(amb.Candidates) != 2 {
		t.Fatalf("twin-name candidates = %+v, want 2", amb.Candidates)
	}
	ids := []int64{amb.Candidates[0].ID, amb.Candidates[1].ID}
	if !(ids[0] == 41 && ids[1] == 42 || ids[0] == 42 && ids[1] == 41) {
		t.Errorf("twin-name candidate ids = %v, want [41 42]", ids)
	}
	assertNoWowhead(t, "object Synthetic Twin Object", amb)
}

func TestAskObjectQuestsEmptyUnionPartialAndNonObjectFallthrough(t *testing.T) {
	s := newObjectQuestsFakeStore()
	empty := Ask(context.Background(), s, "what quests does object 51 start?", nil)
	if empty.Status != "partial" || empty.Intent != intentObjectQuests || empty.Reason != "object_quests_not_recorded" {
		t.Fatalf("empty union -> %s/%s/%s, want partial/object.quests/object_quests_not_recorded", empty.Status, empty.Intent, empty.Reason)
	}
	if empty.Entity == nil || empty.Entity.ID != 51 {
		t.Errorf("empty union entity = %+v, want object 51", empty.Entity)
	}
	main, body := Headline(empty)
	joined := main + " " + body
	for _, want := range []string{
		"No held quest-starter links recorded for this object",
		"absence from held sources is not proof no quests start here",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("empty-union main/body missing %q: %s | %s", want, main, body)
		}
	}
	assertNoWowhead(t, "object 51 empty union", empty)

	// Target 999 is not a held object entity: must fall through untouched.
	missing := Ask(context.Background(), s, "what quests does object 999 start?", nil)
	if missing.Intent == intentObjectQuests {
		t.Errorf("unresolved target 999 must fall through, got intent %q status %q", missing.Intent, missing.Status)
	}
	// Existing quest-giver phrasing for an NPC target must be untouched.
	npcResp := Ask(context.Background(), s, "what quests does Synthetic Wrong Kind NPC give?", nil)
	if npcResp.Intent == intentObjectQuests {
		t.Errorf("NPC giver phrasing must never route to object.quests: %+v", npcResp)
	}
}
