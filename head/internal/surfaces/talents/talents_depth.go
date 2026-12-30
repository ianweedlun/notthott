package talents

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// plannerFirstPointLevel is the character level that grants talent point #1
// under the on-page "level minus 9" convention (level 10 -> 1 point,
// level 60 -> 51 points).
const plannerFirstPointLevel = 10

// talentPointLevel returns the character level at which 1-based talent point
// index i is earned under the on-page level-minus-9 convention:
// level = 10 + (i - 1) = i + 9 (point 1 -> level 10, point 51 -> level 60).
func talentPointLevel(pointIndex int) int {
	return plannerFirstPointLevel + (pointIndex - 1)
}

// TalentOrderStepVM is one spent-point row in the Talent Order panel.
type TalentOrderStepVM struct {
	PointIndex int
	Level      int
	TalentID   string
	Name       string
	SpellID    string
	Href       string
	Rank       int
	MaxRank    int
	TreeName   string
}

// TrainableRankRecord is one highest-level class trainer service row for a
// distinct spell_id, read from public.v_field_provenance (kind='trainer_service').
type TrainableRankRecord struct {
	SpellID     string
	SpellName   string
	Level       int
	RankText    string
	Layer       string
	Source      string
	TargetBuild string
}

// TrainableRanksProvenance summarizes the data source for the Highest
// Trainable Ranks panel's collapsed provenance drawer.
type TrainableRanksProvenance struct {
	TrainerSubname string
	Layer          string
	Source         string
	TargetBuild    string
}

// TrainableRankVM is one rendered row in the Highest Trainable Ranks panel.
type TrainableRankVM struct {
	SpellID   string
	SpellName string
	Href      string
	Level     int
	RankText  string
}

// TrainableRanksQuerier is an optional extension to Querier for class trainer
// service lookups. poolQuerier implements it in production; hermetic stubs
// that do not implement it render an empty trainable-ranks list.
type TrainableRanksQuerier interface {
	ClassTrainableRanks(ctx context.Context, className string) ([]TrainableRankRecord, TrainableRanksProvenance, error)
}

// talentDepthLayoutClass returns the wrapper layout for the depth panels. With
// no allocated points both panels are single-line collapsed rows, so they
// stack in one compact column; once a talent order exists the panels sit side
// by side on desktop as before.
func talentDepthLayoutClass(orderCount int) string {
	if orderCount == 0 {
		return "space-y-2 min-w-0"
	}
	return "grid grid-cols-1 lg:grid-cols-2 gap-4 items-start"
}

// buildTalentOrder simulates spending the validated targetRanks one point at a
// time from an empty plannerModel using canAdd legality. At each step it picks
// the next legal candidate in deterministic order:
//   tier ASC -> tree order ASC -> numeric talent ID ASC.
// Because every step passes sim.canAdd from empty state, every 1..N prefix
// state is guaranteed to satisfy sim.stateValid(), and multi-rank talents emit
// ranks 1..k in order.
func buildTalentOrder(classTabs []TabRecord, allTalents []TalentRecord, targetRanks map[string]int) []TalentOrderStepVM {
	if len(allTalents) == 0 || len(targetRanks) == 0 {
		return nil
	}
	tabOrder := make(map[string]int, len(classTabs))
	tabName := make(map[string]string, len(classTabs))
	for i, t := range classTabs {
		tabOrder[t.ID] = i
		name := t.Name
		if name == "" {
			name = notAvailableName
		}
		tabName[t.ID] = name
	}

	candidates := make([]TalentRecord, 0, len(allTalents))
	totalTarget := 0
	for _, t := range allTalents {
		r := targetRanks[t.ID]
		if r <= 0 {
			continue
		}
		if r > len(t.SpellRanks) {
			r = len(t.SpellRanks)
		}
		if r <= 0 {
			continue
		}
		candidates = append(candidates, t)
		totalTarget += r
	}
	if totalTarget == 0 {
		return nil
	}
	if totalTarget > plannerTotalCap {
		totalTarget = plannerTotalCap
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Tier != candidates[j].Tier {
			return candidates[i].Tier < candidates[j].Tier
		}
		oi, oki := tabOrder[candidates[i].TabID]
		oj, okj := tabOrder[candidates[j].TabID]
		if oki && okj && oi != oj {
			return oi < oj
		}
		return numericIDLess(candidates[i].ID, candidates[j].ID)
	})

	sim := newPlannerModel(allTalents)
	steps := make([]TalentOrderStepVM, 0, totalTarget)
	for len(steps) < totalTarget && len(steps) < plannerTotalCap {
		progressed := false
		for _, c := range candidates {
			want := targetRanks[c.ID]
			if sim.ranks[c.ID] >= want {
				continue
			}
			pt, ok := sim.byID[c.ID]
			if !ok || !sim.canAdd(pt) {
				continue
			}
			sim.add(pt)
			ptIdx := len(steps) + 1
			href := ""
			if c.SpellID != "" {
				href = "/spells/" + c.SpellID
			}
			steps = append(steps, TalentOrderStepVM{
				PointIndex: ptIdx,
				Level:      talentPointLevel(ptIdx),
				TalentID:   c.ID,
				Name:       displayName(c.Name),
				SpellID:    c.SpellID,
				Href:       href,
				Rank:       sim.ranks[c.ID],
				MaxRank:    len(c.SpellRanks),
				TreeName:   tabName[c.TabID],
			})
			progressed = true
			break
		}
		if !progressed {
			break
		}
	}
	return steps
}

// buildTrainableRankVMs converts TrainableRankRecord rows into deterministically
// sorted view-model rows: highest train level DESC, spell name ASC (case-insensitive),
// numeric spell ID ASC.
func buildTrainableRankVMs(rows []TrainableRankRecord) []TrainableRankVM {
	if len(rows) == 0 {
		return nil
	}
	out := make([]TrainableRankVM, 0, len(rows))
	for _, r := range rows {
		if r.SpellID == "" {
			continue
		}
		out = append(out, TrainableRankVM{
			SpellID:   r.SpellID,
			SpellName: displayName(r.SpellName),
			Href:      "/spells/" + r.SpellID,
			Level:     r.Level,
			RankText:  strings.TrimSpace(r.RankText),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Level != out[j].Level {
			return out[i].Level > out[j].Level
		}
		ni := strings.ToLower(out[i].SpellName)
		nj := strings.ToLower(out[j].SpellName)
		if ni != nj {
			return ni < nj
		}
		return numericIDLess(out[i].SpellID, out[j].SpellID)
	})
	return out
}

// ClassTrainableRanks queries public.v_field_provenance for the highest
// trainable rank per distinct spell_id taught by NPCs whose npc.subname equals
// "<ClassName> Trainer".
//
// Highest-row definition per spell_id:
//   train_level DESC, non-empty rank_text DESC, rank_text DESC, npc_id ASC.
// Output row count equals SQL COUNT(DISTINCT spell_id) for that class trainer.
func (q poolQuerier) ClassTrainableRanks(ctx context.Context, className string) ([]TrainableRankRecord, TrainableRanksProvenance, error) {
	cn := strings.TrimSpace(className)
	if cn == "" {
		return nil, TrainableRanksProvenance{}, nil
	}
	subname := cn + " Trainer"
	prov := TrainableRanksProvenance{TrainerSubname: subname}

	rows, err := q.pool.Query(ctx, `
WITH trainer_npcs AS MATERIALIZED (
    SELECT entity_id
      FROM public.v_field_provenance
     WHERE kind = 'npc'
       AND property = 'subname'
       AND (value_json #>> '{}') = $1
),
ts_rows AS MATERIALIZED (
    SELECT entity_id AS spell_id,
           value_json::jsonb AS trainers_json,
           layer,
           COALESCE(source, '') AS source,
           COALESCE(target_build, '') AS target_build
      FROM public.v_field_provenance
     WHERE kind = 'trainer_service'
       AND property = 'trainers'
),
expanded AS (
    SELECT ts.spell_id,
           COALESCE((e->>'level')::int, 0) AS train_level,
           COALESCE(e->>'rank_text', '') AS rank_text,
           COALESCE((e->>'npc_id')::bigint, 0) AS npc_id,
           ts.layer,
           ts.source,
           ts.target_build
      FROM ts_rows ts
      CROSS JOIN LATERAL jsonb_array_elements(ts.trainers_json) e
      JOIN trainer_npcs tn ON tn.entity_id = (e->>'npc_id')
),
ranked AS (
    SELECT spell_id,
           train_level,
           rank_text,
           layer,
           source,
           target_build,
           ROW_NUMBER() OVER (
               PARTITION BY spell_id
               ORDER BY train_level DESC,
                        (rank_text <> '') DESC,
                        rank_text DESC,
                        npc_id ASC
           ) AS rn
      FROM expanded
)
SELECT spell_id,
       train_level,
       rank_text,
       layer,
       source,
       target_build
  FROM ranked
 WHERE rn = 1`, subname)
	if err != nil {
		return nil, prov, fmt.Errorf("query class trainable ranks: %w", err)
	}
	defer rows.Close()

	var out []TrainableRankRecord
	var spellIDs []string
	for rows.Next() {
		var r TrainableRankRecord
		if err := rows.Scan(
			&r.SpellID, &r.Level, &r.RankText,
			&r.Layer, &r.Source, &r.TargetBuild,
		); err != nil {
			return nil, prov, fmt.Errorf("scan class trainable rank: %w", err)
		}
		if prov.Layer == "" && r.Layer != "" {
			prov.Layer = r.Layer
		}
		if prov.Source == "" && r.Source != "" {
			prov.Source = r.Source
		}
		if prov.TargetBuild == "" && r.TargetBuild != "" {
			prov.TargetBuild = r.TargetBuild
		}
		out = append(out, r)
		spellIDs = append(spellIDs, r.SpellID)
	}
	if err := rows.Err(); err != nil {
		return nil, prov, fmt.Errorf("iterate class trainable ranks: %w", err)
	}
	if len(spellIDs) > 0 {
		names, nerr := q.spellNames(ctx, spellIDs)
		if nerr != nil {
			return nil, prov, nerr
		}
		for i := range out {
			out[i].SpellName = names[out[i].SpellID]
		}
	}
	return out, prov, nil
}

func (q poolQuerier) spellNames(ctx context.Context, spellIDs []string) (map[string]string, error) {
	rows, err := q.pool.Query(ctx, `
SELECT entity_id, value_json::text
  FROM public.v_field_provenance
 WHERE kind = 'spell' AND property = 'name' AND entity_id = ANY($1)`, spellIDs)
	if err != nil {
		return nil, fmt.Errorf("query trainable spell names: %w", err)
	}
	defer rows.Close()
	out := make(map[string]string, len(spellIDs))
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, fmt.Errorf("scan trainable spell name: %w", err)
		}
		out[id] = jsonString(raw)
	}
	return out, rows.Err()
}

func trainableLevelLabel(level int) string {
	if level <= 0 {
		return "—"
	}
	return fmt.Sprintf("Lv %d", level)
}

func trainableRankLabel(rankText string) string {
	if rankText == "" {
		return "—"
	}
	return rankText
}

func trainableProvSummary(p TrainableRanksProvenance) string {
	parts := make([]string, 0, 4)
	if p.TrainerSubname != "" {
		parts = append(parts, p.TrainerSubname)
	}
	if p.Layer != "" {
		parts = append(parts, p.Layer)
	}
	if p.Source != "" {
		parts = append(parts, p.Source)
	}
	if p.TargetBuild != "" {
		parts = append(parts, "build "+p.TargetBuild)
	}
	if len(parts) == 0 {
		return "trainer_service"
	}
	return strings.Join(parts, " · ")
}
