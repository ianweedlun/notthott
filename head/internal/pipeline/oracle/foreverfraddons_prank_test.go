package oracle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
)

func TestDecodeForeverFraddonsPrankBothShapes(t *testing.T) {
	raw := `{` +
		`"164":[[1001,1002,1002],[1003],null,[1004,1005]],` +
		`"197":{"1":[2001],"3":[2002,2003]},` +
		`"242":[[9001],[9001],[9001]],` +
		`"148":[{}],` +
		`"bad":[[1]],` +
		`"165":[[5,"x"]],` +
		`"186":{"7":[3001],"1":[3002]},` +
		`"333":"nope"` +
		`}`
	doc, err := decodeForeverFraddonsPrank([]byte(raw))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if doc.SkippedBadKey != 1 {
		t.Errorf("SkippedBadKey = %d, want 1", doc.SkippedBadKey)
	}
	if doc.SkippedBadStep != 1 {
		t.Errorf("SkippedBadStep = %d, want 1 (step 7)", doc.SkippedBadStep)
	}
	if doc.SkippedBadValue != 2 {
		t.Errorf("SkippedBadValue = %d, want 2 (string npc id + non-container value)", doc.SkippedBadValue)
	}
	if doc.DuplicateTriples != 1 {
		t.Errorf("DuplicateTriples = %d, want 1 (dup 1002)", doc.DuplicateTriples)
	}
	byID := map[int64]foreverPrankSkillLine{}
	for _, sl := range doc.SkillLines {
		byID[sl.SkillLine] = sl
	}
	if _, ok := byID[333]; ok {
		t.Error("bad container value must not emit a skill line")
	}
	sl164 := byID[164]
	wantSteps164 := []foreverPrankStep{
		{Step: 1, NPCIDs: []int64{1001, 1002}},
		{Step: 2, NPCIDs: []int64{1003}},
		{Step: 4, NPCIDs: []int64{1004, 1005}},
	}
	if !reflect.DeepEqual(sl164.Steps, wantSteps164) {
		t.Errorf("164 steps = %+v, want %+v", sl164.Steps, wantSteps164)
	}
	sl197 := byID[197]
	wantSteps197 := []foreverPrankStep{
		{Step: 1, NPCIDs: []int64{2001}},
		{Step: 3, NPCIDs: []int64{2002, 2003}},
	}
	if !reflect.DeepEqual(sl197.Steps, wantSteps197) {
		t.Errorf("197 steps = %+v, want %+v (map keyed step shape)", sl197.Steps, wantSteps197)
	}
	if len(byID[148].Steps) != 0 {
		t.Errorf("148 steps = %+v, want none (empty {} array hole)", byID[148].Steps)
	}
	sl186 := byID[186]
	if len(sl186.Steps) != 1 || sl186.Steps[0].Step != 1 || !reflect.DeepEqual(sl186.Steps[0].NPCIDs, []int64{3002}) {
		t.Errorf("186 steps = %+v, want only step 1 [3002]", sl186.Steps)
	}
	// Raw triples = every raw NPC entry across all valid steps (including dup).
	// 164: 6 raw; 197: 3; 242: 3; 186: 2; 165: 0 valid; 148: 0 -> 14.
	if doc.RawTriples != 14 {
		t.Errorf("RawTriples = %d, want 14", doc.RawTriples)
	}
}

func TestForeverFraddonsPrankEmitGatesAndAccounting(t *testing.T) {
	raw := `{` +
		`"164":[[1001,1002],[1003],null,[1004,1005]],` +
		`"197":{"1":[2001],"3":[2002,2003]},` +
		`"242":[[9001],[9001],[9001]],` +
		`"148":[{}]` +
		`}`
	doc, err := decodeForeverFraddonsPrank([]byte(raw))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	names := map[int64]string{164: "Testcraft", 197: "Testweaving", 148: "Testriding"}
	b := newBuilder("1.60.1.71619")
	// Held NPCs: every referenced id except 1005 (unknown -> skipped).
	for _, id := range []int64{1001, 1002, 1003, 1004, 2001, 2002, 2003} {
		if err := b.addBase("npc", id, "name", "Synthetic NPC", "client"); err != nil {
			t.Fatalf("add npc %d: %v", id, err)
		}
	}
	// Pre-existing statements must stay byte-identical.
	if err := b.addBase("npc", 1001, "zone", 12, "world:questie"); err != nil {
		t.Fatalf("add zone: %v", err)
	}
	snapshot := append([]oracle2.StatementInput(nil), b.stmts...)
	before := len(b.stmts)

	acct, err := addForeverFraddonsPrank(b, doc, names)
	if err != nil {
		t.Fatalf("addForeverFraddonsPrank: %v", err)
	}
	// 164 emitted triples: 2 + 1 + 1 (1005 skipped) = 4; 197: 3; 148: 0.
	if acct.RawPrankTriples != 11 {
		t.Errorf("RawPrankTriples = %d, want 11", acct.RawPrankTriples)
	}
	if acct.SkippedNoClientSkillLineTriples != 3 || !reflect.DeepEqual(acct.SkippedNoClientSkillLineIDs, []int64{242}) {
		t.Errorf("no-client-skill-line = %d %v, want 3 [242]", acct.SkippedNoClientSkillLineTriples, acct.SkippedNoClientSkillLineIDs)
	}
	if acct.SkippedUnknownNPC != 1 || !reflect.DeepEqual(acct.SkippedUnknownNPCIDs, []int64{1005}) {
		t.Errorf("unknown npc = %d %v, want 1 [1005]", acct.SkippedUnknownNPC, acct.SkippedUnknownNPCIDs)
	}
	if acct.EmittedTriples != 7 || acct.EmittedSkillLines != 3 || acct.EmptyRankSkillLines != 1 {
		t.Errorf("emitted triples/lines/empty = %d/%d/%d, want 7/3/1", acct.EmittedTriples, acct.EmittedSkillLines, acct.EmptyRankSkillLines)
	}
	if acct.DistinctTrainerNPCs != 7 {
		t.Errorf("DistinctTrainerNPCs = %d, want 7", acct.DistinctTrainerNPCs)
	}
	if !reflect.DeepEqual(acct.StepTripleTotals, map[int]int{1: 3, 2: 1, 3: 2, 4: 1}) {
		t.Errorf("StepTripleTotals = %v, want map[1:3 2:1 3:2 4:1]", acct.StepTripleTotals)
	}
	if got := len(b.stmts) - before; got != 3 {
		t.Fatalf("emitted %d statements, want 3", got)
	}
	if findStatementByEntity(b.stmts, "skill_line", "242", "rank_trainers") != nil {
		t.Error("skill line 242 (no client SkillLine row) must be excluded")
	}
	if findStatementByEntity(b.stmts, "skill_line", "148", "rank_trainers") == nil {
		t.Error("named empty-rank skill line 148 must emit a statement")
	}
	st164 := findStatementByEntity(b.stmts, "skill_line", "164", "rank_trainers")
	if st164 == nil {
		t.Fatal("missing skill_line:164:rank_trainers")
	}
	if st164.Layer != "annot:foreverfraddons" || st164.Source != foreverPrankSource ||
		st164.TargetBuild != "1.60.1.71542" || st164.SourceCommit != trainerExactSourceCommit {
		t.Errorf("164 provenance = layer %q source %q build %q commit %q", st164.Layer, st164.Source, st164.TargetBuild, st164.SourceCommit)
	}
	var v164 foreverRankTrainersValue
	if err := json.Unmarshal([]byte(st164.ValueJSON), &v164); err != nil {
		t.Fatalf("decode 164 value: %v", err)
	}
	if v164.SkillLine != 164 || v164.SkillLineName != "Testcraft" || v164.Count != 4 {
		t.Errorf("164 header/count = %+v, want 164/Testcraft/4", v164)
	}
	if len(v164.Ranks) != 3 {
		t.Fatalf("164 ranks = %+v, want 3 steps (1,2,4)", v164.Ranks)
	}
	if v164.Ranks[0].Step != 1 || v164.Ranks[0].RankLabel != "Apprentice" ||
		!reflect.DeepEqual(v164.Ranks[0].NPCIDs, []int64{1001, 1002}) {
		t.Errorf("164 rank[0] = %+v", v164.Ranks[0])
	}
	if v164.Ranks[1].Step != 2 || v164.Ranks[1].RankLabel != "Journeyman" {
		t.Errorf("164 rank[1] = %+v", v164.Ranks[1])
	}
	if v164.Ranks[2].Step != 4 || v164.Ranks[2].RankLabel != "Artisan" ||
		!reflect.DeepEqual(v164.Ranks[2].NPCIDs, []int64{1004}) {
		t.Errorf("164 rank[2] = %+v", v164.Ranks[2])
	}
	if v164.Attribution != oracle2.ForeverFraddonsAttribution || v164.Derivation != "trainer_list_and_recorded_lists" ||
		v164.Source != "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank" ||
		v164.SliceBuild != "2026-12-29" || v164.SourceCommit != "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381" {
		t.Errorf("164 value envelope = %+v", v164)
	}
	total := 0
	for _, r := range v164.Ranks {
		total += len(r.NPCIDs)
	}
	if total != v164.Count {
		t.Errorf("164 count = %d, sum of ranks = %d", v164.Count, total)
	}
	st197 := findStatementByEntity(b.stmts, "skill_line", "197", "rank_trainers")
	if st197 == nil {
		t.Fatal("missing skill_line:197:rank_trainers")
	}
	var v197 foreverRankTrainersValue
	if err := json.Unmarshal([]byte(st197.ValueJSON), &v197); err != nil {
		t.Fatalf("decode 197 value: %v", err)
	}
	if v197.Count != 3 || len(v197.Ranks) != 2 || v197.Ranks[0].Step != 1 || v197.Ranks[0].RankLabel != "Apprentice" ||
		v197.Ranks[1].Step != 3 || v197.Ranks[1].RankLabel != "Expert" || !reflect.DeepEqual(v197.Ranks[1].NPCIDs, []int64{2002, 2003}) {
		t.Errorf("197 value = %+v", v197)
	}
	st148 := findStatementByEntity(b.stmts, "skill_line", "148", "rank_trainers")
	var v148 foreverRankTrainersValue
	if err := json.Unmarshal([]byte(st148.ValueJSON), &v148); err != nil {
		t.Fatalf("decode 148 value: %v", err)
	}
	if len(v148.Ranks) != 0 || v148.Count != 0 || v148.SkillLineName != "Testriding" {
		t.Errorf("148 value = %+v, want empty ranks count 0", v148)
	}
	// Pre-existing statements unchanged.
	for _, old := range snapshot {
		var kept *oracle2.StatementInput
		for i := range b.stmts {
			if b.stmts[i].GUID == old.GUID {
				kept = &b.stmts[i]
				break
			}
		}
		if kept == nil || !reflect.DeepEqual(*kept, old) {
			t.Errorf("pre-existing statement %s changed or removed", old.GUID)
		}
	}
}

func TestLoadPinnedForeverFraddonsPrankFailClosedAndOptional(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "prank-good.json")
	if err := os.WriteFile(good, []byte(`{"164":[[1,2]]}`), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	if _, err := loadPinnedForeverFraddonsPrank(good); err == nil {
		t.Fatal("sha256 mismatch must fail closed")
	}
	missing := filepath.Join(dir, "absent.json")
	doc, err := loadPinnedForeverFraddonsPrank(missing)
	if err != nil {
		t.Fatalf("missing optional file should not error: %v", err)
	}
	if doc.Present || len(doc.SkillLines) != 0 {
		t.Errorf("missing file doc = %+v, want empty", doc)
	}
}

func TestForeverFraddonsPrankRealSliceDecodeAndGates(t *testing.T) {
	if _, err := os.Stat(DefaultForeverFraddonsPrank); err != nil {
		t.Skip("pinned foreverfraddons prank json not present on this host")
	}
	doc, err := loadPinnedForeverFraddonsPrank("")
	if err != nil {
		t.Fatalf("loadPinnedForeverFraddonsPrank: %v", err)
	}
	if !doc.Present {
		t.Fatal("expected Present=true for pinned file")
	}
	if len(doc.SkillLines) != 21 || doc.RawTriples != 552 || doc.DuplicateTriples != 0 {
		t.Fatalf("raw decode skill_lines=%d triples=%d dup=%d, want 21/552/0", len(doc.SkillLines), doc.RawTriples, doc.DuplicateTriples)
	}
	if doc.SkippedBadKey != 0 || doc.SkippedBadValue != 0 || doc.SkippedBadStep != 0 {
		t.Fatalf("bad key/value/step = %d/%d/%d, want 0/0/0", doc.SkippedBadKey, doc.SkippedBadValue, doc.SkippedBadStep)
	}
	if _, err := os.Stat(client.DefaultClientDB); err != nil {
		t.Skip("pinned client sqlite not present on this host")
	}
	names, err := loadClientSkillLineNames(client.DefaultClientDB)
	if err != nil {
		t.Fatalf("loadClientSkillLineNames: %v", err)
	}
	b := newBuilder("1.60.1.71619")
	seen := map[int64]bool{}
	for _, sl := range doc.SkillLines {
		for _, st := range sl.Steps {
			for _, id := range st.NPCIDs {
				if !seen[id] {
					seen[id] = true
					if err := b.addBase("npc", id, "name", "Synthetic NPC", "client"); err != nil {
						t.Fatalf("add npc %d: %v", id, err)
					}
				}
			}
		}
	}
	acct, err := addForeverFraddonsPrank(b, doc, names)
	if err != nil {
		t.Fatalf("addForeverFraddonsPrank: %v", err)
	}
	if acct.RawPrankTriples != 552 || acct.SkippedNoClientSkillLineTriples != 9 ||
		!reflect.DeepEqual(acct.SkippedNoClientSkillLineIDs, []int64{242}) {
		t.Fatalf("reconciliation raw=%d skipped_no_client=%d ids=%v, want 552/9/[242]",
			acct.RawPrankTriples, acct.SkippedNoClientSkillLineTriples, acct.SkippedNoClientSkillLineIDs)
	}
	if acct.SkippedUnknownNPC != 0 || acct.EmittedTriples != 543 || acct.EmittedSkillLines != 20 ||
		acct.DistinctTrainerNPCs != 236 || acct.EmptyRankSkillLines != 7 {
		t.Fatalf("accounting = %+v, want emitted 543 triples / 20 lines / 236 npcs / 0 unknown / 7 empty", acct)
	}
	if acct.RawPrankTriples != acct.SkippedNoClientSkillLineTriples+acct.SkippedUnknownNPC+acct.DuplicateTriples+acct.EmittedTriples {
		t.Errorf("reconciliation does not close: %+v", acct)
	}
	wantSteps := map[int]int{1: 235, 2: 176, 3: 72, 4: 60}
	if !reflect.DeepEqual(acct.StepTripleTotals, wantSteps) {
		t.Errorf("step totals = %v, want %v", acct.StepTripleTotals, wantSteps)
	}
	if findStatementByEntity(b.stmts, "skill_line", "242", "rank_trainers") != nil {
		t.Error("242 must not emit")
	}
	// Numeric per-skill-line step counts (no real profession/NPC name strings
	// are committed here).
	for _, tc := range []struct {
		id    string
		steps map[int]int
		total int
	}{
		{"164", map[int]int{1: 20, 2: 10, 3: 3, 4: 1}, 34},
		{"197", map[int]int{1: 23, 2: 13, 3: 5, 4: 3}, 44},
	} {
		st := findStatementByEntity(b.stmts, "skill_line", tc.id, "rank_trainers")
		if st == nil {
			t.Fatalf("missing statement for skill_line %s", tc.id)
		}
		var v foreverRankTrainersValue
		if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil {
			t.Fatalf("decode %s: %v", tc.id, err)
		}
		if v.Count != tc.total || v.SkillLineName == "" {
			t.Errorf("skill_line %s count=%d name=%q, want count %d and non-empty name", tc.id, v.Count, v.SkillLineName, tc.total)
		}
		got := map[int]int{}
		for _, r := range v.Ranks {
			got[r.Step] = len(r.NPCIDs)
		}
		if !reflect.DeepEqual(got, tc.steps) {
			t.Errorf("skill_line %s step counts = %v, want %v", tc.id, got, tc.steps)
		}
	}
	// Every emitted skill line has a non-empty name and the pinned layer/tag.
	for _, st := range b.stmts {
		if st.Kind != "skill_line" || st.Property != "rank_trainers" {
			continue
		}
		var v foreverRankTrainersValue
		if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil {
			t.Errorf("decode %s: %v", st.GUID, err)
			continue
		}
		if v.SkillLineName == "" {
			t.Errorf("emitted skill line %s has empty name", st.EntityID)
		}
	}
}
