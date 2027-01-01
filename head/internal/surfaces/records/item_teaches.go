package records

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Source-backed item "Teaches" block (blueprint audit I2/I3, re-scoped by the
// dated orchestrator amendment 2026-12-29: ONLY items whose teach-spell edge
// survived the rules-v1.6 availability gate — kept `learned_from_items`
// statements from the already-served oracle — render here. Zero-source DB2 item
// links such as item 3090 live only in `learned_from_items_unconfirmed` and
// therefore render NO teaches link and NO Use text implying acquisition.)
const (
	ItemLearnedFromGateRule = "item-learn-availability-gate-v1.6"
	// ItemRecipeTeachRule labels recipe-book teach links from the additive
	// annot:foreverfraddons `item.recipe_teaches` property. Every link is
	// corroborated by a first-party client ItemEffect TriggerType=6 pair on
	// build 1.60.1.71619, so it is never mislabeled as the learned_from_items
	// availability gate.
	ItemRecipeTeachRule   = "recipe-book-client-crosschecked"
	itemTeachesNote       = "Source-backed client item-learn effect kept after the rules-v1.6 item-learn availability gate (non-obsolete ItemClass and >0 held acquisition sources). Source-less DB2 item links are never rendered as a teach source."
	itemRecipeTeachesNote = "Recipe-book teach links come from annot:foreverfraddons recipe data (Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)) and are corroborated by first-party client ItemEffect TriggerType=6 on build 1.60.1.71619. Zero-source non-crosschecked DB2 tome links (e.g. item 3090) remain excluded."
)

// ItemTeachesSpell is one taught spell row shared by the HTML Teaches section
// and the /api/v1/items/{id} JSON payload so page and API cannot disagree.
type ItemTeachesSpell struct {
	SpellID           int64  `json:"spell_id"`
	Name              string `json:"name"`
	RankText          string `json:"rank_text,omitempty"`
	Href              string `json:"href"`
	RequiredLevel     int64  `json:"required_level,omitempty"`
	Description       string `json:"description,omitempty"`
	DescriptionSource string `json:"description_source,omitempty"`
	DescriptionBuild  string `json:"description_build,omitempty"`
	DescriptionLabel  string `json:"description_label,omitempty"`
	DescriptionStatus string `json:"description_status,omitempty"` // resolved | not_computed
}

// ItemTeachesResult is the complete Teaches block for one source-backed item.
type ItemTeachesResult struct {
	Spells []ItemTeachesSpell `json:"spells"`
	Total  int                `json:"total"`
	Rule   string             `json:"rule"`
	Layer  string             `json:"layer"`
	Build  string             `json:"build"`
	Source string             `json:"source"`
	Note   string             `json:"note"`
}

type itemTeachesCtxKey struct{}

// WithItemTeachesForTest injects pre-built item Teaches blocks keyed by item ID
// for hermetic tests (no live PG required).
func WithItemTeachesForTest(ctx context.Context, byItem map[string]*ItemTeachesResult) context.Context {
	return context.WithValue(ctx, itemTeachesCtxKey{}, byItem)
}

// ItemTeachesForContext returns the injected fixture block, if any.
func ItemTeachesForContext(ctx context.Context, itemID string) *ItemTeachesResult {
	if byItem, ok := ctx.Value(itemTeachesCtxKey{}).(map[string]*ItemTeachesResult); ok {
		return byItem[itemID]
	}
	return nil
}

// ItemLearnEdgeQuerier is the optional StatementQuerier extension exposing the
// kept learned_from_items reverse index (item_id -> edges).
type ItemLearnEdgeQuerier interface {
	ItemLearnEdges(ctx context.Context) (map[int64][]oracle2.SpellLearnEdge, error)
}

// ItemRecipeTeachesQuerier is the optional StatementQuerier extension exposing
// the additive annot:foreverfraddons item.recipe_teaches index (item_id ->
// client-corroborated recipe-book teach links). It is a separate optional
// interface so hermetic querier stubs that only implement ItemLearnEdgeQuerier
// keep returning 0 recipe edges unchanged.
type ItemRecipeTeachesQuerier interface {
	ItemRecipeTeachMap(ctx context.Context) (map[int64]oracle2.HeldRecipeTeach, error)
}

// ItemLearnEdgeForItemQuerier is the targeted per-item extension checked
// first; live PG queriers implement it via the pg_spell_learn_edge sidecar.
type ItemLearnEdgeForItemQuerier interface {
	ItemLearnEdgesForItem(ctx context.Context, itemID int64) ([]oracle2.SpellLearnEdge, error)
}

// ItemRecipeTeachForItemQuerier is the targeted per-item extension checked
// first; live PG queriers implement it via the pg_item_recipe_teach_item sidecar.
type ItemRecipeTeachForItemQuerier interface {
	ItemRecipeTeachForItem(ctx context.Context, itemID int64) (*oracle2.HeldRecipeTeach, error)
}

// ItemTeachesForDetail resolves the Teaches block for an item detail page.
// Injected fixture blocks win; otherwise it merges the kept learned_from_items
// reverse index (optional ItemLearnEdgeQuerier) with the additive
// item.recipe_teaches map (optional ItemRecipeTeachesQuerier). Returns nil when
// the item has neither (zero-source links such as item 3090 never render).
func ItemTeachesForDetail(ctx context.Context, itemID string, stmtSrc StatementQuerier) *ItemTeachesResult {
	if inj := ItemTeachesForContext(ctx, itemID); inj != nil {
		return inj
	}
	iid, err := strconv.ParseInt(strings.TrimSpace(itemID), 10, 64)
	if err != nil || iid <= 0 {
		return nil
	}
	var edges []oracle2.SpellLearnEdge
	if iq, ok := stmtSrc.(ItemLearnEdgeForItemQuerier); ok {
		if e, lerr := iq.ItemLearnEdgesForItem(ctx, iid); lerr == nil {
			edges = e
		}
	} else if eq, ok := stmtSrc.(ItemLearnEdgeQuerier); ok {
		if all, lerr := eq.ItemLearnEdges(ctx); lerr == nil {
			edges = all[iid]
		}
	}
	var recipe *oracle2.HeldRecipeTeach
	if ir, ok := stmtSrc.(ItemRecipeTeachForItemQuerier); ok {
		if r, rerr := ir.ItemRecipeTeachForItem(ctx, iid); rerr == nil {
			recipe = r
		}
	} else if rq, ok := stmtSrc.(ItemRecipeTeachesQuerier); ok {
		if all, rerr := rq.ItemRecipeTeachMap(ctx); rerr == nil {
			if rt, okRT := all[iid]; okRT {
				rtc := rt
				recipe = &rtc
			}
		}
	}
	if len(edges) == 0 && (recipe == nil || len(recipe.SpellIDs) == 0) {
		return nil
	}
	ids := make([]string, 0, len(edges)+4)
	seen := map[int64]bool{}
	for _, e := range edges {
		if e.SpellID > 0 && !seen[e.SpellID] {
			seen[e.SpellID] = true
			ids = append(ids, strconv.FormatInt(e.SpellID, 10))
		}
	}
	if recipe != nil {
		for _, sid := range recipe.SpellIDs {
			if sid > 0 && !seen[sid] {
				seen[sid] = true
				ids = append(ids, strconv.FormatInt(sid, 10))
			}
		}
	}
	var spellStmts []oracle2.StatementRow
	if stmtSrc != nil && len(ids) > 0 {
		spellStmts, _ = stmtSrc.QueryStatementsByKinds(ctx, []string{"spell"}, ids)
	}
	return BuildItemTeachesMerged(edges, recipe, spellStmts)
}

// BuildItemTeachesMerged builds the Teaches block from the union of kept
// learned_from_items edges and additive item.recipe_teaches links (deduped by
// spell_id, sorted deterministically). Provenance rule/layer/build are set
// explicitly per source combination; a recipe-book edge is never mislabeled
// with the learned_from_items availability-gate rule.
func BuildItemTeachesMerged(learnEdges []oracle2.SpellLearnEdge, recipe *oracle2.HeldRecipeTeach, spellStmts []oracle2.StatementRow) *ItemTeachesResult {
	learnUsed := len(learnEdges) > 0
	var recipeIDs []int64
	if recipe != nil {
		recipeIDs = recipe.SpellIDs
	}
	recipeUsed := len(recipeIDs) > 0
	if !learnUsed && !recipeUsed {
		return nil
	}
	combined := append([]oracle2.SpellLearnEdge(nil), learnEdges...)
	learnSeen := map[int64]bool{}
	for _, e := range learnEdges {
		if e.SpellID > 0 {
			learnSeen[e.SpellID] = true
		}
	}
	if recipeUsed {
		for _, sid := range recipeIDs {
			if sid <= 0 || learnSeen[sid] {
				continue
			}
			learnSeen[sid] = true
			combined = append(combined, oracle2.SpellLearnEdge{
				SpellID:     sid,
				ItemID:      recipe.ItemID,
				Layer:       recipe.Layer,
				Source:      recipe.Source,
				TargetBuild: recipe.TargetBuild,
			})
		}
	}
	res := BuildItemTeaches(combined, spellStmts)
	if res == nil || res.Total == 0 {
		return nil
	}
	switch {
	case learnUsed && recipeUsed:
		res.Rule = ItemRecipeTeachRule + "+" + ItemLearnedFromGateRule
		res.Note = itemTeachesNote + " " + itemRecipeTeachesNote
		res.Layer, res.Source, res.Build = learnEdges[0].Layer, learnEdges[0].Source, learnEdges[0].TargetBuild
	case recipeUsed:
		res.Rule = ItemRecipeTeachRule
		res.Note = itemRecipeTeachesNote
		res.Layer, res.Source, res.Build = recipe.Layer, recipe.Source, recipe.TargetBuild
	}
	return res
}

// BuildItemTeaches builds the Teaches block from kept edges plus the taught
// spells' statements (name, subtext, description raw template). The taught
// spell's tooltip text runs through the shipped ComputeSpellDescriptionForID
// token pipeline; an unresolved template is marked not_computed instead of
// showing bare [value]/[duration] placeholders.
func BuildItemTeaches(edges []oracle2.SpellLearnEdge, spellStmts []oracle2.StatementRow) *ItemTeachesResult {
	if len(edges) == 0 {
		return nil
	}
	names := map[int64]string{}
	subtext := map[int64]string{}
	descRaw := map[int64]string{}
	descBuild := map[int64]string{}
	for _, st := range spellStmts {
		if st.Kind != "spell" {
			continue
		}
		sid, err := strconv.ParseInt(strings.TrimSpace(st.EntityID), 10, 64)
		if err != nil || sid <= 0 {
			continue
		}
		v, ok := oracle2.DecodeJSONString(st.ValueJSON)
		if !ok {
			continue
		}
		switch st.Property {
		case "name":
			if names[sid] == "" {
				names[sid] = strings.TrimSpace(v)
			}
		case "subtext":
			if subtext[sid] == "" {
				subtext[sid] = strings.TrimSpace(v)
			}
		case "description":
			if descRaw[sid] == "" {
				descRaw[sid] = v
				descBuild[sid] = st.TargetBuild
			}
		}
	}

	// Deterministic order by (spell_id, required_level, item_effect_id).
	cp := append([]oracle2.SpellLearnEdge(nil), edges...)
	sort.SliceStable(cp, func(i, j int) bool {
		if cp[i].SpellID != cp[j].SpellID {
			return cp[i].SpellID < cp[j].SpellID
		}
		if cp[i].RequiredLevel != cp[j].RequiredLevel {
			return cp[i].RequiredLevel < cp[j].RequiredLevel
		}
		return cp[i].ItemEffectID < cp[j].ItemEffectID
	})

	res := &ItemTeachesResult{
		Rule:   ItemLearnedFromGateRule,
		Note:   itemTeachesNote,
		Layer:  cp[0].Layer,
		Source: cp[0].Source,
		Build:  cp[0].TargetBuild,
	}
	seenSpell := map[int64]bool{}
	for _, e := range cp {
		if e.SpellID <= 0 || seenSpell[e.SpellID] {
			continue
		}
		seenSpell[e.SpellID] = true
		idStr := strconv.FormatInt(e.SpellID, 10)
		row := ItemTeachesSpell{
			SpellID:       e.SpellID,
			Name:          names[e.SpellID],
			RankText:      subtext[e.SpellID],
			Href:          "/spells/" + idStr,
			RequiredLevel: e.RequiredLevel,
		}
		if row.Name == "" {
			row.Name = "Spell " + idStr
		}
		if raw := descRaw[e.SpellID]; raw != "" {
			r := ComputeSpellDescriptionForID(idStr, raw)
			if r.Text != "" && !strings.Contains(r.Text, "[value]") && !strings.Contains(r.Text, "[duration]") && !strings.Contains(r.Text, "$") {
				row.Description = r.Text
				row.DescriptionSource = "client:Spell.Description_lang"
				row.DescriptionBuild = descBuild[e.SpellID]
				if row.DescriptionBuild == "" {
					row.DescriptionBuild = e.TargetBuild
				}
				row.DescriptionLabel = r.Label
				row.DescriptionStatus = "resolved"
			} else {
				row.DescriptionStatus = "not_computed"
			}
		}
		res.Spells = append(res.Spells, row)
	}
	res.Total = len(res.Spells)
	return res
}
