package askengine

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type professionRankFakeStore struct {
	*memStore
	index *oracle2.ProfessionRankTrainerIndex
}

func (s *professionRankFakeStore) ProfessionRankTrainerIndex(ctx context.Context) (*oracle2.ProfessionRankTrainerIndex, error) {
	return s.index, nil
}

func syntheticProfessionRankStmt(skillLine, name, ranksJSON string) oracle2.StatementRow {
	return oracle2.StatementRow{
		GUID:        "skill_line:" + skillLine + ":rank_trainers:1",
		Kind:        "skill_line",
		EntityID:    skillLine,
		Property:    "rank_trainers",
		ValueJSON:   `{"skill_line":` + skillLine + `,"skill_line_name":"` + name + `","ranks":` + ranksJSON + `,"count":0,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank","derivation":"trainer_list_and_recorded_lists","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`,
		Rank:        "normal",
		Layer:       "annot:foreverfraddons",
		Source:      "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank",
		TargetBuild: "1.60.1.71542",
	}
}

func newProfessionRankFakeStore() *professionRankFakeStore {
	mem := &memStore{
		build: "1.60.1.71619",
		records: map[string]map[int64]*RecordData{
			"npc": {
				7001: {Kind: "npc", ID: 7001, Name: "Synthetic Trainer One", Build: "1.60.1.71619", Fields: map[string]any{"name": "Synthetic Trainer One"}},
				7002: {Kind: "npc", ID: 7002, Name: "Synthetic Trainer Two", Build: "1.60.1.71619", Fields: map[string]any{"name": "Synthetic Trainer Two"}},
				7003: {Kind: "npc", ID: 7003, Name: "Synthetic Trainer Three", Build: "1.60.1.71619", Fields: map[string]any{"name": "Synthetic Trainer Three"}},
				7004: {Kind: "npc", ID: 7004, Name: "Synthetic Trainer Four", Build: "1.60.1.71619", Fields: map[string]any{"name": "Synthetic Trainer Four"}},
			},
			"spell": {
				116: {Kind: "spell", ID: 116, Name: "Frostbolt", Build: "1.60.1.71619", Fields: map[string]any{"name": "Frostbolt"}},
			},
		},
	}
	stmts := []oracle2.StatementRow{
		syntheticProfessionRankStmt("164", "Testcraft", `[{"step":1,"rank_label":"Apprentice","npc_ids":[7001,7002]},{"step":2,"rank_label":"Journeyman","npc_ids":[7003]},{"step":3,"rank_label":"Expert","npc_ids":[7004]}]`),
		syntheticProfessionRankStmt("197", "Testweaving", `[{"step":1,"rank_label":"Apprentice","npc_ids":[7001]},{"step":2,"rank_label":"Journeyman","npc_ids":[7002]},{"step":3,"rank_label":"Expert","npc_ids":[7003]},{"step":4,"rank_label":"Artisan","npc_ids":[7004]}]`),
		syntheticProfessionRankStmt("148", "Testriding", `[]`),
		syntheticProfessionRankStmt("333", "Testfallback", `[{"step":3,"rank_label":"Expert","npc_ids":[7004]}]`),
	}
	return &professionRankFakeStore{
		memStore: mem,
		index:    oracle2.BuildProfessionRankTrainerIndex(stmts),
	}
}

func TestProfessionRankTrainersAskAnswers(t *testing.T) {
	ctx := context.Background()
	store := newProfessionRankFakeStore()

	type tc struct {
		q          string
		intent     string
		status     string
		reason     string
		step       int
		label      string
		count      int
		npcIDs     []int64
		main       string
		mainHas    []string
		bodyHas    []string
		bodyNotHas []string
	}
	cases := []tc{
		{
			q: "where can I learn Testcraft?", intent: intentProfessionRankTrainers, status: "answered",
			step: 1, label: "Apprentice", count: 2, npcIDs: []int64{7001, 7002},
			main:    "2 recorded trainers for Apprentice Testcraft",
			bodyHas: []string{"Other held ranks: Journeyman, Expert.", "annot:foreverfraddons", "1.60.1.71542", "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)", "server and recorded list data", "not a complete player-observed census"},
		},
		{
			q: "where do I learn Expert Testcraft?", intent: intentProfessionRankTrainers, status: "answered",
			step: 3, label: "Expert", count: 1, npcIDs: []int64{7004},
			main:    "1 recorded profession trainers for Expert Testcraft",
			bodyHas: []string{"annot:foreverfraddons", "1.60.1.71542", "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)", "not a complete player-observed census"},
		},
		{
			q: "Where Can I Learn Testcraft?", intent: intentProfessionRankTrainers, status: "answered",
			step: 1, label: "Apprentice", count: 2, npcIDs: []int64{7001, 7002},
			main: "2 recorded trainers for Apprentice Testcraft",
		},
		{
			q: "who teaches Testcraft?", intent: intentProfessionRankTrainers, status: "answered",
			step: 1, label: "Apprentice", count: 2, npcIDs: []int64{7001, 7002},
			main: "2 recorded trainers for Apprentice Testcraft",
		},
		{
			q: "who can teach me Testcraft?", intent: intentProfessionRankTrainers, status: "answered",
			step: 1, label: "Apprentice", count: 2, npcIDs: []int64{7001, 7002},
			main: "2 recorded trainers for Apprentice Testcraft",
		},
		{
			q: "how can I learn Testcraft?", intent: intentProfessionRankTrainers, status: "answered",
			step: 1, label: "Apprentice", count: 2, npcIDs: []int64{7001, 7002},
			main: "2 recorded trainers for Apprentice Testcraft",
		},
		{
			q: "where can I train Testcraft?", intent: intentProfessionRankTrainers, status: "answered",
			step: 1, label: "Apprentice", count: 2, npcIDs: []int64{7001, 7002},
			main: "2 recorded trainers for Apprentice Testcraft",
		},
		{
			q: "how can I learn Expert Testcraft?", intent: intentProfessionRankTrainers, status: "answered",
			step: 3, label: "Expert", count: 1, npcIDs: []int64{7004},
			main: "1 recorded profession trainers for Expert Testcraft",
		},
		{
			q: "where do I learn Artisan Testweaving?", intent: intentProfessionRankTrainers, status: "answered",
			step: 4, label: "Artisan", count: 1, npcIDs: []int64{7004},
			main: "1 recorded profession trainers for Artisan Testweaving",
		},
		{
			q: "where do I learn Artisan Testcraft?", intent: intentProfessionRankTrainers, status: "partial",
			reason: "profession_rank_not_held", step: 4, label: "Artisan", count: 0, npcIDs: []int64{},
			mainHas: []string{
				"No held trainer list for Artisan Testcraft in profession-rank data (held ranks: Apprentice, Journeyman, Expert)",
				"absence from held lists is not proof no trainer exists.",
			},
			bodyHas:    []string{"annot:foreverfraddons", "1.60.1.71542", "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)", "server and recorded list data", "not a complete player-observed census"},
			bodyNotHas: []string{"no such spell", "not_found"},
		},
		{
			q: "where can I learn Testriding?", intent: intentProfessionRankTrainers, status: "partial",
			reason: "profession_rank_not_held", step: 1, label: "Apprentice", count: 0, npcIDs: []int64{},
			mainHas: []string{
				"No held trainer list for Apprentice Testriding in profession-rank data (held ranks: none)",
				"absence from held lists is not proof no trainer exists.",
			},
			bodyHas:    []string{"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)"},
			bodyNotHas: []string{"no such spell"},
		},
		{
			q: "where can I learn Testfallback?", intent: intentProfessionRankTrainers, status: "answered",
			step: 3, label: "Expert", count: 1, npcIDs: []int64{7004},
			main:    "1 recorded trainers for Expert Testfallback",
			bodyHas: []string{"showing the first held rank (Expert)."},
		},
	}
	for _, c := range cases {
		resp := Ask(ctx, store, c.q, nil)
		if resp.Intent != c.intent {
			t.Errorf("%q: intent = %q, want %q (status=%q reason=%q)", c.q, resp.Intent, c.intent, resp.Status, resp.Reason)
			continue
		}
		if resp.Status != c.status {
			t.Errorf("%q: status = %q, want %q (reason=%q)", c.q, resp.Status, c.status, resp.Reason)
		}
		if c.reason != "" && resp.Reason != c.reason {
			t.Errorf("%q: reason = %q, want %q", c.q, resp.Reason, c.reason)
		}
		main, body := Headline(resp)
		if c.main != "" && main != c.main {
			t.Errorf("%q: main = %q, want %q", c.q, main, c.main)
		}
		for _, needle := range append(append([]string{}, c.mainHas...), c.main) {
			if needle != "" && !strings.Contains(main, needle) {
				t.Errorf("%q: main %q missing %q", c.q, main, needle)
			}
		}
		for _, needle := range c.bodyHas {
			if !strings.Contains(body, needle) {
				t.Errorf("%q: body %q missing %q", c.q, body, needle)
			}
		}
		for _, bad := range c.bodyNotHas {
			if strings.Contains(strings.ToLower(body), strings.ToLower(bad)) {
				t.Errorf("%q: body %q must not contain %q", c.q, body, bad)
			}
		}
		if got := fieldInt64(resp.Fields, "step"); int(got) != c.step {
			t.Errorf("%q: step = %d, want %d", c.q, got, c.step)
		}
		if got := exStr(resp.Fields["rank_label"]); got != c.label {
			t.Errorf("%q: rank_label = %q, want %q", c.q, got, c.label)
		}
		if got := exIntDefault(resp.Fields["recorded_count"], -1); got != c.count {
			t.Errorf("%q: recorded_count = %d, want %d", c.q, got, c.count)
		}
		if got := exIntDefault(resp.Fields["total_matching"], -1); got != c.count {
			t.Errorf("%q: total_matching = %d, want %d", c.q, got, c.count)
		}
		if resp.View == nil || resp.View.Kind != viewKindProfessionRankTrainers {
			t.Errorf("%q: view = %+v, want kind %s", c.q, resp.View, viewKindProfessionRankTrainers)
		} else {
			if len(resp.View.Rows) != c.count {
				t.Errorf("%q: view rows = %d, want %d", c.q, len(resp.View.Rows), c.count)
			}
			if resp.View.TotalMatch == nil || *resp.View.TotalMatch != c.count {
				t.Errorf("%q: view total_matching = %v, want %d", c.q, resp.View.TotalMatch, c.count)
			}
			if resp.Status == "answered" {
				if got := len(resp.Entities); got != c.count {
					t.Errorf("%q: entities = %d, want %d", c.q, got, c.count)
				}
				for i, id := range c.npcIDs {
					if i >= len(resp.View.Rows) {
						break
					}
					row := resp.View.Rows[i]
					if got := fieldInt64(row, "npc_id"); got != id {
						t.Errorf("%q: row[%d].npc_id = %d, want %d (sorted by NPC id)", c.q, i, got, id)
					}
					if href, _ := row["href"].(string); href != "/npcs/"+itoa64(id) {
						t.Errorf("%q: row[%d].href = %q, want /npcs/%d", c.q, i, href, id)
					}
					if i < len(resp.Entities) {
						if resp.Entities[i].Kind != "npc" || resp.Entities[i].ID != id {
							t.Errorf("%q: entity[%d] = %+v, want npc %d", c.q, i, resp.Entities[i], id)
						}
					}
				}
			}
		}
		raw, _ := json.Marshal(resp)
		if strings.Contains(strings.ToLower(string(raw)), "wowhead") {
			t.Errorf("%q: response JSON must never mention wowhead", c.q)
		}
		if strings.Contains(strings.ToLower(body), "wowhead") || strings.Contains(strings.ToLower(main), "wowhead") {
			t.Errorf("%q: headline/body must never mention wowhead", c.q)
		}
	}
}

func itoa64(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestProfessionRankTrainersAskDoesNotInterceptNonProfessionQueries(t *testing.T) {
	ctx := context.Background()
	store := newProfessionRankFakeStore()
	// Syntaxes the anchored pattern accepts, but non-profession targets: MUST
	// fall through to the pre-existing trainers.taught_by behavior.
	for _, q := range []string{
		"who teaches Frostbolt rank 1?",
		"where can I learn Frostbolt?",
		"where do I train Frostbolt rank 2?",
		"where can I learn Underwater Basketweaving?",
		"who teaches Fireball?",
	} {
		resp := Ask(ctx, store, q, nil)
		if resp.Intent == intentProfessionRankTrainers {
			t.Errorf("%q must NOT be intercepted by profession.rank_trainers (got %+v)", q, resp)
		}
		if resp.Intent != "trainers.taught_by" {
			t.Errorf("%q: intent = %q, want trainers.taught_by (existing path unchanged)", q, resp.Intent)
		}
		if resp.Status == "answered" && resp.Intent == intentProfessionRankTrainers {
			t.Errorf("%q answered as profession rank trainers", q)
		}
	}
	// A store without the optional index extension must never intercept even
	// held profession names (hermetic memStore only).
	plain := newProfessionRankFakeStore().memStore
	// "where can I learn Testcraft?" would be not_found/other without the index.
	if resp := Ask(ctx, plain, "where can I learn Testcraft?", nil); resp.Intent == intentProfessionRankTrainers {
		t.Errorf("store without index must not intercept: %+v", resp)
	}
}
