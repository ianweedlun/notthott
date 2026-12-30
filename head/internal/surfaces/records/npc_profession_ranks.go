package records

import (
	"context"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Additive NPC Profession training block from the held annot:foreverfraddons
// skill_line.rank_trainers statements (held profession-rank trainer lists —
// server trainer-list data plus recorded Forever trainer lists, never a
// complete player-observed census). The entry count rendered in the block
// equals the record API fields.profession_ranks_taught_total by construction.

type NPCProfessionRankEntryVM struct {
	SkillLine     int64
	SkillLineName string
	Step          int
	RankLabel     string
}

type NPCProfessionRanksVM struct {
	Entries     []NPCProfessionRankEntryVM
	Layer       string
	TargetBuild string
	Attribution string
	Note        string
}

// NPCProfessionRanksNote is the honest provenance note rendered on the page
// and echoed in prose.
const NPCProfessionRanksNote = oracle2.ProfessionRankTrainersNote

// professionRankTrainerQuerier is the optional cross-entity statement read
// extension used to read the held skill_line.rank_trainers statements.
type professionRankTrainerQuerier interface {
	ProfessionRankTrainerStatements(ctx context.Context) ([]oracle2.StatementRow, error)
}

func (p pgStatementQuerier) ProfessionRankTrainerStatements(ctx context.Context) ([]oracle2.StatementRow, error) {
	return oracle2.QueryProfessionRankTrainerStatements(ctx, p.pool)
}

// NPCProfessionRanksForIndex builds the Profession training block VM for one
// NPC from the shared profession-rank trainer index. Returns nil when the NPC
// has no held profession-rank entries.
func NPCProfessionRanksForIndex(idx *oracle2.ProfessionRankTrainerIndex, npcID int64) *NPCProfessionRanksVM {
	if idx == nil || npcID <= 0 {
		return nil
	}
	entries := idx.ByNPC[npcID]
	if len(entries) == 0 {
		return nil
	}
	vm := &NPCProfessionRanksVM{
		Entries:     make([]NPCProfessionRankEntryVM, 0, len(entries)),
		Layer:       oracle2.ProfessionRankTrainersLayer,
		TargetBuild: "1.60.1.71542",
		Attribution: oracle2.ForeverFraddonsAttribution,
		Note:        NPCProfessionRanksNote,
	}
	for _, e := range entries {
		vm.Entries = append(vm.Entries, NPCProfessionRankEntryVM{
			SkillLine:     e.SkillLine,
			SkillLineName: e.SkillLineName,
			Step:          e.Step,
			RankLabel:     e.RankLabel,
		})
		if held := idx.BySkillLine[e.SkillLine]; held != nil {
			if held.Layer != "" {
				vm.Layer = held.Layer
			}
			if held.TargetBuild != "" {
				vm.TargetBuild = held.TargetBuild
			}
			if held.Attribution != "" {
				vm.Attribution = held.Attribution
			}
		}
	}
	return vm
}

// attachNPCProfessionRanksDisplay sets vm.NPCProfessionRanks when the NPC is a
// held profession-rank trainer; otherwise the block is omitted.
func attachNPCProfessionRanksDisplay(ctx context.Context, vm *DetailViewModel, id string, stmtSrc StatementQuerier) {
	if vm == nil {
		return
	}
	npcID, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || npcID <= 0 {
		return
	}
	pq, ok := stmtSrc.(professionRankTrainerQuerier)
	if !ok {
		return
	}
	stmts, qerr := pq.ProfessionRankTrainerStatements(ctx)
	if qerr != nil || len(stmts) == 0 {
		return
	}
	vm.NPCProfessionRanks = NPCProfessionRanksForIndex(oracle2.BuildProfessionRankTrainerIndex(stmts), npcID)
}
