package oracle2

import (
	"context"
	"fmt"
	"sort"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Shared read-only reader for the additive annot:foreverfraddons
// item_source.crafted_by recipe payload. One parser so the record API, the
// HTML record page, and the ask engine report the exact same recipe set.

// ForeverSkillThresholdSource is the provenance label for the client-verified
// yellow/grey skill-up breakpoints on item_source.crafted_by recipes. Values
// come from the first-party client SkillLineAbility table (TrivialSkillLineRankLow
// = yellow, TrivialSkillLineRankHigh = grey) on the pinned build.
const ForeverSkillThresholdSource = "client SkillLineAbility (1.60.1.71619)"

// HeldCraftedByReagent is one exact reagent entry ({item_id, count}).
type HeldCraftedByReagent struct {
	ItemID int64 `json:"item_id"`
	Count  int64 `json:"count"`
}

// HeldCraftedByRecipe is one crafting recipe in the crafted_by payload.
type HeldCraftedByRecipe struct {
	RecipeSpellID        int64                  `json:"recipe_spell_id"`
	SkillLine            int64                  `json:"skill_line"`
	SkillLineName        string                 `json:"skill_line_name"`
	LearnableSkill       int64                  `json:"learnable_skill"`
	YellowSkill          int64                  `json:"yellow_skill"`
	GreySkill            int64                  `json:"grey_skill"`
	SkillThresholdSource string                 `json:"skill_threshold_source"`
	LearnableSkillSource string                 `json:"learnable_skill_source"`
	TrainerNPCIDs        []int64                `json:"trainer_npc_ids"`
	RecipeItemIDs        []int64                `json:"recipe_item_ids"`
	Reagents             []HeldCraftedByReagent `json:"reagents"`
}

// HeldCraftedBy is the parsed item_source.crafted_by payload.
type HeldCraftedBy struct {
	ItemID              int64
	Recipes             []HeldCraftedByRecipe
	DeclaredCount       int
	Attribution         string
	Source              string
	TargetBuild         string
	SliceBuild          string
	SourceCommit        string
	SkillLineNameSource string
}

// ParseCraftedByValue parses an item_source.crafted_by JSON value. ok is false
// when the value cannot be decoded or carries no recipe entries.
func ParseCraftedByValue(raw string) (*HeldCraftedBy, bool) {
	var v struct {
		Recipes             []HeldCraftedByRecipe `json:"recipes"`
		Count               int                   `json:"count"`
		Attribution         string                `json:"attribution"`
		Source              string                `json:"source"`
		TargetBuild         string                `json:"target_build"`
		SliceBuild          string                `json:"slice_build"`
		SourceCommit        string                `json:"source_commit"`
		SkillLineNameSource string                `json:"skill_line_name_source"`
	}
	if !decodeStatementJSON(raw, &v) {
		return nil, false
	}
	seen := map[int64]bool{}
	recipes := make([]HeldCraftedByRecipe, 0, len(v.Recipes))
	for _, r := range v.Recipes {
		if r.RecipeSpellID <= 0 || seen[r.RecipeSpellID] {
			continue
		}
		seen[r.RecipeSpellID] = true
		if r.TrainerNPCIDs == nil {
			r.TrainerNPCIDs = []int64{}
		}
		if r.RecipeItemIDs == nil {
			r.RecipeItemIDs = []int64{}
		}
		if r.Reagents == nil {
			r.Reagents = []HeldCraftedByReagent{}
		}
		sort.Slice(r.TrainerNPCIDs, func(i, j int) bool { return r.TrainerNPCIDs[i] < r.TrainerNPCIDs[j] })
		sort.Slice(r.RecipeItemIDs, func(i, j int) bool { return r.RecipeItemIDs[i] < r.RecipeItemIDs[j] })
		sort.Slice(r.Reagents, func(i, j int) bool { return r.Reagents[i].ItemID < r.Reagents[j].ItemID })
		recipes = append(recipes, r)
	}
	if len(recipes) == 0 {
		return nil, false
	}
	sort.Slice(recipes, func(i, j int) bool { return recipes[i].RecipeSpellID < recipes[j].RecipeSpellID })
	return &HeldCraftedBy{
		Recipes:             recipes,
		DeclaredCount:       v.Count,
		Attribution:         v.Attribution,
		Source:              v.Source,
		TargetBuild:         v.TargetBuild,
		SliceBuild:          v.SliceBuild,
		SourceCommit:        v.SourceCommit,
		SkillLineNameSource: v.SkillLineNameSource,
	}, true
}

// CraftedByStatementsForItem returns the annot:foreverfraddons crafted_by
// statement rows for one item (exact numeric entity_id).
func CraftedByStatementsForItem(ctx context.Context, pool *pgxpool.Pool, itemID int64) ([]StatementRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements
 WHERE kind = 'item_source' AND entity_id = $1 AND property = 'crafted_by'
 ORDER BY rank DESC, guid ASC`, strconv.FormatInt(itemID, 10))
	if err != nil {
		return nil, fmt.Errorf("query item_source crafted_by: %w", err)
	}
	defer rows.Close()
	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan item_source crafted_by: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// QueryHeldCraftedByForItem reads the crafted_by payload for one item from
// PostgreSQL. Returns (nil, nil) when the item holds no crafted_by statement.
func QueryHeldCraftedByForItem(ctx context.Context, pool *pgxpool.Pool, itemID int64) (*HeldCraftedBy, error) {
	stmts, err := CraftedByStatementsForItem(ctx, pool, itemID)
	if err != nil {
		return nil, err
	}
	for i := range stmts {
		st := stmts[i]
		if st.Kind != "item_source" || st.Property != "crafted_by" || st.EntityID != strconv.FormatInt(itemID, 10) {
			continue
		}
		parsed, ok := ParseCraftedByValue(st.ValueJSON)
		if !ok {
			continue
		}
		parsed.ItemID = itemID
		return parsed, nil
	}
	return nil, nil
}
