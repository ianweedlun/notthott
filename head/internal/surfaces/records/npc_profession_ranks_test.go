package records

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func syntheticRankTrainersStmt(skillLine, name, ranksJSON string) oracle2.StatementRow {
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

func syntheticProfessionRankStatements() []oracle2.StatementRow {
	return []oracle2.StatementRow{
		syntheticRankTrainersStmt("164", "Testcraft", `[{"step":1,"rank_label":"Apprentice","npc_ids":[7001,7002]},{"step":3,"rank_label":"Expert","npc_ids":[7003]}]`),
		syntheticRankTrainersStmt("197", "Testweaving", `[{"step":1,"rank_label":"Apprentice","npc_ids":[7001]}]`),
	}
}

type fakeProfessionRankStmtSrc struct {
	stmts []oracle2.StatementRow
}

func (f fakeProfessionRankStmtSrc) QueryStatementsByKinds(ctx context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

func (f fakeProfessionRankStmtSrc) ProfessionRankTrainerStatements(ctx context.Context) ([]oracle2.StatementRow, error) {
	return f.stmts, nil
}

func TestNPCProfessionRanksForIndexAndRender(t *testing.T) {
	idx := oracle2.BuildProfessionRankTrainerIndex(syntheticProfessionRankStatements())
	vm := NPCProfessionRanksForIndex(idx, 7001)
	if vm == nil {
		t.Fatal("NPCProfessionRanksForIndex(7001) = nil, want Profession training VM")
	}
	if len(vm.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(vm.Entries))
	}
	if vm.Entries[0].SkillLine != 164 || vm.Entries[0].SkillLineName != "Testcraft" || vm.Entries[0].Step != 1 || vm.Entries[0].RankLabel != "Apprentice" {
		t.Errorf("entry[0] = %+v", vm.Entries[0])
	}
	if vm.Entries[1].SkillLine != 197 || vm.Entries[1].SkillLineName != "Testweaving" || vm.Entries[1].Step != 1 || vm.Entries[1].RankLabel != "Apprentice" {
		t.Errorf("entry[1] = %+v", vm.Entries[1])
	}
	if vm.Layer != "annot:foreverfraddons" || vm.TargetBuild != "1.60.1.71542" ||
		vm.Attribution != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" {
		t.Errorf("vm provenance = layer %q build %q attribution %q", vm.Layer, vm.TargetBuild, vm.Attribution)
	}

	var buf bytes.Buffer
	if err := NPCProfessionRanksSection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render NPCProfessionRanksSection: %v", err)
	}
	html := buf.String()
	for _, needle := range []string{
		`data-section="npc-profession-ranks"`, `aria-label="Profession training"`, ">Profession training<",
		`data-profession-rank-entry="1"`, `data-skill-line="164"`, `data-step="1"`,
		"Testcraft — Apprentice", "Testweaving — Apprentice",
		"server and recorded list data — not a complete player-observed census",
		"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
		"annot:foreverfraddons", "1.60.1.71542",
	} {
		if !strings.Contains(html, needle) {
			t.Errorf("Profession training HTML missing %q:\n%s", needle, html)
		}
	}
	if got := strings.Count(html, `data-profession-rank-entry="1"`); got != len(vm.Entries) {
		t.Errorf("rendered profession-rank entries = %d, want %d", got, len(vm.Entries))
	}
	if strings.Contains(strings.ToLower(html), "wowhead") {
		t.Errorf("Profession training HTML must never mention wowhead: %s", html)
	}

	if got := NPCProfessionRanksForIndex(idx, 7002); got == nil || len(got.Entries) != 1 || got.Entries[0].SkillLine != 164 {
		t.Errorf("NPC 7002 VM = %+v, want one Testcraft entry", got)
	}
	if got := NPCProfessionRanksForIndex(idx, 7999); got != nil {
		t.Errorf("NPC 7999 must yield nil VM, got %+v", got)
	}
	if got := NPCProfessionRanksForIndex(nil, 7001); got != nil {
		t.Errorf("nil index must yield nil VM, got %+v", got)
	}

	// attachNPCProfessionRanksDisplay wires the VM onto the detail view model
	// only for NPCs listed in the held statements.
	src := fakeProfessionRankStmtSrc{stmts: syntheticProfessionRankStatements()}
	dvm := &DetailViewModel{ID: "7001"}
	attachNPCProfessionRanksDisplay(context.Background(), dvm, "7001", src)
	if dvm.NPCProfessionRanks == nil || len(dvm.NPCProfessionRanks.Entries) != 2 {
		t.Errorf("attachNPCProfessionRanksDisplay did not attach VM: %+v", dvm.NPCProfessionRanks)
	}
	empty := &DetailViewModel{ID: "7999"}
	attachNPCProfessionRanksDisplay(context.Background(), empty, "7999", src)
	if empty.NPCProfessionRanks != nil {
		t.Errorf("non-trainer NPC must not get a Profession training VM: %+v", empty.NPCProfessionRanks)
	}
	// Store without the optional extension must not panic or attach.
	bare := &DetailViewModel{ID: "7001"}
	attachNPCProfessionRanksDisplay(context.Background(), bare, "7001", nil)
	if bare.NPCProfessionRanks != nil {
		t.Errorf("nil statement source must not attach VM: %+v", bare.NPCProfessionRanks)
	}
}
