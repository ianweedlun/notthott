package apiv1

import (
	"context"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// professionRankTrainerQuerier is the optional cross-entity statement read
// extension on Store for the additive skill_line.rank_trainers layer (the
// profession-rank trainer lists have no public skill_line page route, so the
// NPC record API exposes the reverse view).
type professionRankTrainerQuerier interface {
	ProfessionRankTrainerStatements(ctx context.Context) ([]oracle2.StatementRow, error)
}

func (l livePGStore) ProfessionRankTrainerStatements(ctx context.Context) ([]oracle2.StatementRow, error) {
	return oracle2.QueryProfessionRankTrainerStatements(ctx, l.pool)
}

// attachSectionNpcProfessionRanks adds the additive NPC profession-rank
// training fields from the held annot:foreverfraddons skill_line.rank_trainers
// statements: fields.profession_ranks_taught (sorted by skill_line, step),
// fields.profession_ranks_taught_total and fields.profession_ranks_provenance.
// Only new keys are added; an NPC with no held entries omits the fields
// entirely (matching sibling optional section behavior).
func attachSectionNpcProfessionRanks(ctx context.Context, store Store, id string, fields map[string]any) {
	if fields == nil || store == nil {
		return
	}
	npcID, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || npcID <= 0 {
		return
	}
	pq, ok := store.(professionRankTrainerQuerier)
	if !ok {
		return
	}
	stmts, err := pq.ProfessionRankTrainerStatements(ctx)
	if err != nil || len(stmts) == 0 {
		return
	}
	idx := oracle2.BuildProfessionRankTrainerIndex(stmts)
	entries := idx.ByNPC[npcID]
	if len(entries) == 0 {
		return
	}
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		out = append(out, map[string]any{
			"skill_line":      e.SkillLine,
			"skill_line_name": e.SkillLineName,
			"step":            e.Step,
			"rank_label":      e.RankLabel,
		})
	}
	// Provenance comes from the first skill_line.rank_trainers statement that
	// produced an entry (all rows share the same pinned annot layer).
	layer, attribution, targetBuild, source := oracle2.ProfessionRankTrainersLayer,
		oracle2.ForeverFraddonsAttribution, "1.60.1.71542", ""
	if st, held, ok := oracle2.SelectProfessionRankTrainersStatement(statementsForSkillLine(stmts, entries[0].SkillLine)); ok {
		if st.Layer != "" {
			layer = st.Layer
		}
		if held != nil {
			if held.Attribution != "" {
				attribution = held.Attribution
			}
			if held.TargetBuild != "" {
				targetBuild = held.TargetBuild
			}
			source = held.Source
		}
	}
	fields["profession_ranks_taught"] = out
	fields["profession_ranks_taught_total"] = len(out)
	fields["profession_ranks_provenance"] = map[string]any{
		"layer":        layer,
		"attribution":  attribution,
		"target_build": targetBuild,
		"source":       source,
		"note":         oracle2.ProfessionRankTrainersNote,
	}
}

func statementsForSkillLine(stmts []oracle2.StatementRow, skillLine int64) []oracle2.StatementRow {
	want := strconv.FormatInt(skillLine, 10)
	out := make([]oracle2.StatementRow, 0, 1)
	for _, st := range stmts {
		if st.Kind == oracle2.ProfessionRankTrainersKind && st.Property == oracle2.ProfessionRankTrainersProperty && strings.TrimSpace(st.EntityID) == want {
			out = append(out, st)
		}
	}
	return out
}
