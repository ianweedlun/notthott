package oracle2

import (
	"reflect"
	"testing"
)

func TestProfessionRankLabelAndStepMapping(t *testing.T) {
	want := map[int]string{1: "Apprentice", 2: "Journeyman", 3: "Expert", 4: "Artisan"}
	for step, label := range want {
		if got := ProfessionRankLabel(step); got != label {
			t.Errorf("ProfessionRankLabel(%d) = %q, want %q", step, got, label)
		}
		gotStep, ok := ProfessionRankStep(label)
		if !ok || gotStep != step {
			t.Errorf("ProfessionRankStep(%q) = %d, %v; want %d, true", label, gotStep, ok, step)
		}
	}
	for _, bad := range []int{0, 5, -1} {
		if got := ProfessionRankLabel(bad); got != "" {
			t.Errorf("ProfessionRankLabel(%d) = %q, want empty", bad, got)
		}
	}
	if _, ok := ProfessionRankStep("grandmaster"); ok {
		t.Error("ProfessionRankStep(grandmaster) should not match")
	}
}

func TestParseProfessionRankTrainersValueNormalizes(t *testing.T) {
	raw := `{"skill_line":164,"skill_line_name":"Testcraft","ranks":[` +
		`{"step":3,"rank_label":"Expert","npc_ids":[9003,9001,9003]},` +
		`{"step":1,"rank_label":"Apprentice","npc_ids":[9002,9001]},` +
		`{"step":3,"rank_label":"Expert","npc_ids":[9002]},` +
		`{"step":9,"rank_label":"Bogus","npc_ids":[9999]}],` +
		`"count":999,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",` +
		`"source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank",` +
		`"derivation":"trainer_list_and_recorded_lists","target_build":"1.60.1.71542",` +
		`"slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	held, ok := ParseProfessionRankTrainersValue(raw)
	if !ok || held == nil {
		t.Fatal("ParseProfessionRankTrainersValue rejected valid payload")
	}
	if held.SkillLine != 164 || held.SkillLineName != "Testcraft" {
		t.Fatalf("header = %d/%q", held.SkillLine, held.SkillLineName)
	}
	if held.Count != 5 {
		// Step 1: 9001,9002 (2); step 3 merged: 9001,9002,9003 (3) = 5.
		t.Fatalf("count = %d, want 5 (recomputed, unknown step dropped)", held.Count)
	}
	if len(held.Ranks) != 2 {
		t.Fatalf("ranks = %+v, want 2 steps", held.Ranks)
	}
	if held.Ranks[0].Step != 1 || held.Ranks[0].RankLabel != "Apprentice" ||
		!reflect.DeepEqual(held.Ranks[0].NPCIDs, []int64{9001, 9002}) {
		t.Errorf("rank[0] = %+v", held.Ranks[0])
	}
	if held.Ranks[1].Step != 3 || held.Ranks[1].RankLabel != "Expert" ||
		!reflect.DeepEqual(held.Ranks[1].NPCIDs, []int64{9001, 9002, 9003}) {
		t.Errorf("rank[1] = %+v", held.Ranks[1])
	}

	for _, bad := range []string{
		"",
		"not json",
		`{"skill_line":0,"skill_line_name":"Testcraft","ranks":[]}`,
		`{"skill_line":164,"skill_line_name":"","ranks":[]}`,
	} {
		if got, ok := ParseProfessionRankTrainersValue(bad); ok {
			t.Errorf("ParseProfessionRankTrainersValue(%q) = %+v, want rejected", bad, got)
		}
	}

	// Empty-rank payload is valid (held skill line with no held trainer steps).
	empty, ok := ParseProfessionRankTrainersValue(`{"skill_line":148,"skill_line_name":"Testriding","ranks":[],"count":0}`)
	if !ok || empty == nil || empty.Count != 0 || len(empty.Ranks) != 0 {
		t.Fatalf("empty-rank payload = %+v ok=%v, want valid empty", empty, ok)
	}
}

func syntheticRankStmt(skillLine, name string, ranksJSON string) StatementRow {
	return StatementRow{
		GUID:        "skill_line:" + skillLine + ":rank_trainers:1",
		Kind:        ProfessionRankTrainersKind,
		EntityID:    skillLine,
		Property:    ProfessionRankTrainersProperty,
		ValueJSON:   `{"skill_line":` + skillLine + `,"skill_line_name":"` + name + `","ranks":` + ranksJSON + `,"count":0,"layer":"annot:foreverfraddons"}`,
		Rank:        "normal",
		Layer:       ProfessionRankTrainersLayer,
		Source:      "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank",
		TargetBuild: "1.60.1.71542",
	}
}

func TestBuildProfessionRankTrainerIndexReverseAndSort(t *testing.T) {
	stmts := []StatementRow{
		syntheticRankStmt("197", "Testweaving", `[{"step":2,"rank_label":"Journeyman","npc_ids":[7002]},{"step":1,"rank_label":"Apprentice","npc_ids":[7001]}]`),
		syntheticRankStmt("164", "Testcraft", `[{"step":1,"rank_label":"Apprentice","npc_ids":[7002,7001]},{"step":3,"rank_label":"Expert","npc_ids":[7001]}]`),
		syntheticRankStmt("148", "Testriding", `[]`),
		// Malformed / non-participating rows must be ignored.
		{Kind: "skill_line", EntityID: "999", Property: "rank_trainers", ValueJSON: "bad", Layer: ProfessionRankTrainersLayer},
		{Kind: "npc", EntityID: "7001", Property: "service_flags", ValueJSON: `{"services":["vendor"]}`, Layer: ProfessionRankTrainersLayer},
	}
	idx := BuildProfessionRankTrainerIndex(stmts)
	if !reflect.DeepEqual(idx.SkillLineIDs, []int64{148, 164, 197}) {
		t.Fatalf("SkillLineIDs = %v, want [148 164 197]", idx.SkillLineIDs)
	}
	if got := idx.ByNPC[7001]; !reflect.DeepEqual(got, []NPCProfessionRankTaught{
		{SkillLine: 164, SkillLineName: "Testcraft", Step: 1, RankLabel: "Apprentice"},
		{SkillLine: 164, SkillLineName: "Testcraft", Step: 3, RankLabel: "Expert"},
		{SkillLine: 197, SkillLineName: "Testweaving", Step: 1, RankLabel: "Apprentice"},
	}) {
		t.Errorf("ByNPC[7001] = %+v", got)
	}
	if got := idx.ByNPC[7002]; !reflect.DeepEqual(got, []NPCProfessionRankTaught{
		{SkillLine: 164, SkillLineName: "Testcraft", Step: 1, RankLabel: "Apprentice"},
		{SkillLine: 197, SkillLineName: "Testweaving", Step: 2, RankLabel: "Journeyman"},
	}) {
		t.Errorf("ByNPC[7002] = %+v", got)
	}
	if len(idx.ByNPC[7003]) != 0 {
		t.Errorf("unexpected ByNPC[7003] = %+v", idx.ByNPC[7003])
	}
	if got := idx.SkillLineRankStep(164, 1); !reflect.DeepEqual(got, []int64{7001, 7002}) {
		t.Errorf("SkillLineRankStep(164,1) = %v", got)
	}
	if got := idx.SkillLineRankStep(164, 2); got != nil {
		t.Errorf("SkillLineRankStep(164,2) = %v, want nil", got)
	}
	if got := idx.HeldRankLabels(164); !reflect.DeepEqual(got, []string{"Apprentice", "Expert"}) {
		t.Errorf("HeldRankLabels(164) = %v", got)
	}
	if got := idx.HeldRankLabels(148); len(got) != 0 {
		t.Errorf("HeldRankLabels(148) = %v, want empty", got)
	}
}
