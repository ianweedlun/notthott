package apiv1

import (
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

type professionRankSectionStore struct {
	*sectionParityStore
	profRanks []oracle2.StatementRow
}

func (s *professionRankSectionStore) ProfessionRankTrainerStatements(ctx context.Context) ([]oracle2.StatementRow, error) {
	return s.profRanks, nil
}

func syntheticProfRanksStatements() []oracle2.StatementRow {
	raw164 := `{"skill_line":164,"skill_line_name":"Testcraft","ranks":[{"step":1,"rank_label":"Apprentice","npc_ids":[500]},{"step":3,"rank_label":"Expert","npc_ids":[502]}],"count":2,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank","derivation":"trainer_list_and_recorded_lists","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	raw197 := `{"skill_line":197,"skill_line_name":"Testweaving","ranks":[{"step":2,"rank_label":"Journeyman","npc_ids":[500]}],"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank","derivation":"trainer_list_and_recorded_lists","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	return []oracle2.StatementRow{
		{GUID: "skill_line:164:rank_trainers:1", Kind: "skill_line", EntityID: "164", Property: "rank_trainers", ValueJSON: raw164,
			Rank: "normal", Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank", TargetBuild: "1.60.1.71542"},
		{GUID: "skill_line:197:rank_trainers:1", Kind: "skill_line", EntityID: "197", Property: "rank_trainers", ValueJSON: raw197,
			Rank: "normal", Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank", TargetBuild: "1.60.1.71542"},
	}
}

func TestSectionNpcProfessionRanksAPIParityWithHTML(t *testing.T) {
	base := buildSectionParityStore()
	base.rows["npc/500"] = []oracle2.FieldRow{
		secField("npc", "500", "name", `"Synthetic Profession Trainer"`, "client"),
	}
	base.rows["npc/501"] = []oracle2.FieldRow{
		secField("npc", "501", "name", `"Synthetic Non-Trainer"`, "client"),
	}
	base.rows["npc/502"] = []oracle2.FieldRow{
		secField("npc", "502", "name", `"Synthetic Other Trainer"`, "client"),
	}
	s := &professionRankSectionStore{
		sectionParityStore: base,
		profRanks:          syntheticProfRanksStatements(),
	}

	code, body, raw := doSectionParityReq(t, s, "GET", "/api/v1/npcs/500?provenance=1")
	requireStatus(t, code, 200, "/api/v1/npcs/500?provenance=1")
	validateSchema(t, body, "NpcRecord")
	fields := body["fields"].(map[string]any)

	entries, ok := fields["profession_ranks_taught"].([]any)
	if !ok {
		t.Fatalf("fields.profession_ranks_taught = %T, want array", fields["profession_ranks_taught"])
	}
	if len(entries) != 2 {
		t.Fatalf("profession_ranks_taught len = %d, want 2", len(entries))
	}
	if total, _ := fields["profession_ranks_taught_total"].(float64); int(total) != len(entries) || int(total) != 2 {
		t.Fatalf("profession_ranks_taught_total = %v, len = %d, want 2", fields["profession_ranks_taught_total"], len(entries))
	}
	e0, _ := entries[0].(map[string]any)
	e1, _ := entries[1].(map[string]any)
	if e0["skill_line"] != float64(164) || e0["skill_line_name"] != "Testcraft" || e0["step"] != float64(1) || e0["rank_label"] != "Apprentice" {
		t.Errorf("entries[0] = %v", e0)
	}
	if e1["skill_line"] != float64(197) || e1["skill_line_name"] != "Testweaving" || e1["step"] != float64(2) || e1["rank_label"] != "Journeyman" {
		t.Errorf("entries[1] = %v (sorted by skill_line, step)", e1)
	}
	prov, ok := fields["profession_ranks_provenance"].(map[string]any)
	if !ok {
		t.Fatalf("profession_ranks_provenance missing: %v", fields)
	}
	if prov["layer"] != "annot:foreverfraddons" ||
		prov["attribution"] != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" ||
		prov["target_build"] != "1.60.1.71542" ||
		prov["source"] != "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank" ||
		!strings.Contains(strings.ToLower(stringifyAny(prov["note"])), "not a complete player-observed census") {
		t.Errorf("profession_ranks_provenance = %v", prov)
	}
	if strings.Contains(strings.ToLower(string(raw)), "wowhead") {
		t.Errorf("NPC API body must never mention wowhead")
	}

	// Same statements -> HTML entry count equals fields.profession_ranks_taught_total.
	idx := oracle2.BuildProfessionRankTrainerIndex(s.profRanks)
	vm := records.NPCProfessionRanksForIndex(idx, 500)
	if vm == nil || len(vm.Entries) != int(fields["profession_ranks_taught_total"].(float64)) {
		t.Fatalf("HTML VM entries = %+v, want %v", vm, fields["profession_ranks_taught_total"])
	}

	// NPC with no held entries: fields omitted entirely (consistent empty/total
	// on API = omission, matching sibling optional sections) and HTML nil.
	code2, body2, raw2 := doSectionParityReq(t, s, "GET", "/api/v1/npcs/501?provenance=1")
	requireStatus(t, code2, 200, "/api/v1/npcs/501?provenance=1")
	validateSchema(t, body2, "NpcRecord")
	fields2 := body2["fields"].(map[string]any)
	for _, k := range []string{"profession_ranks_taught", "profession_ranks_taught_total", "profession_ranks_provenance"} {
		if _, present := fields2[k]; present {
			t.Errorf("non-trainer NPC must omit fields.%s, got %v", k, fields2[k])
		}
	}
	if got := records.NPCProfessionRanksForIndex(idx, 501); got != nil {
		t.Errorf("non-trainer NPC must have no HTML Profession training block: %+v", got)
	}
	if strings.Contains(strings.ToLower(string(raw2)), "wowhead") {
		t.Errorf("non-trainer NPC API body must never mention wowhead")
	}

	// NPC listed in exactly one held rank: one entry, and the HTML count
	// equals the API total.
	code3, body3, _ := doSectionParityReq(t, s, "GET", "/api/v1/npcs/502?provenance=1")
	requireStatus(t, code3, 200, "/api/v1/npcs/502?provenance=1")
	validateSchema(t, body3, "NpcRecord")
	fields3 := body3["fields"].(map[string]any)
	entries3, _ := fields3["profession_ranks_taught"].([]any)
	if len(entries3) != 1 {
		t.Fatalf("NPC 502 profession_ranks_taught len = %d, want 1", len(entries3))
	}
	if total3, _ := fields3["profession_ranks_taught_total"].(float64); int(total3) != 1 {
		t.Errorf("NPC 502 profession_ranks_taught_total = %v, want 1", fields3["profession_ranks_taught_total"])
	}
	if vm502 := records.NPCProfessionRanksForIndex(idx, 502); vm502 == nil || len(vm502.Entries) != 1 {
		t.Errorf("NPC 502 HTML VM = %+v, want one entry", vm502)
	}
}

func stringifyAny(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
