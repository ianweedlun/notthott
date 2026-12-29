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
	itemTeachesNote         = "Source-backed client item-learn effect kept after the rules-v1.6 item-learn availability gate (non-obsolete ItemClass and >0 held acquisition sources). Source-less DB2 item links are never rendered as a teach source."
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

// ItemTeachesForDetail resolves the Teaches block for an item detail page.
// Injected fixture blocks win; otherwise the kept-edge reverse index comes from
// the querier's optional ItemLearnEdges method. Returns nil when the item has
// no kept edge (zero-source links never render).
func ItemTeachesForDetail(ctx context.Context, itemID string, stmtSrc StatementQuerier) *ItemTeachesResult {
	if inj := ItemTeachesForContext(ctx, itemID); inj != nil {
		return inj
	}
	eq, ok := stmtSrc.(ItemLearnEdgeQuerier)
	if !ok {
		return nil
	}
	all, err := eq.ItemLearnEdges(ctx)
	if err != nil || len(all) == 0 {
		return nil
	}
	iid, err := strconv.ParseInt(strings.TrimSpace(itemID), 10, 64)
	if err != nil || iid <= 0 {
		return nil
	}
	edges := all[iid]
	if len(edges) == 0 {
		return nil
	}
	ids := make([]string, 0, len(edges))
	seen := map[int64]bool{}
	for _, e := range edges {
		if e.SpellID > 0 && !seen[e.SpellID] {
			seen[e.SpellID] = true
			ids = append(ids, strconv.FormatInt(e.SpellID, 10))
		}
	}
	var spellStmts []oracle2.StatementRow
	if stmtSrc != nil && len(ids) > 0 {
		spellStmts, _ = stmtSrc.QueryStatementsByKinds(ctx, []string{"spell"}, ids)
	}
	res := BuildItemTeaches(edges, spellStmts)
	if res == nil || res.Total == 0 {
		return nil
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
		Rule:  ItemLearnedFromGateRule,
		Note:  itemTeachesNote,
		Layer: cp[0].Layer,
		Source: cp[0].Source,
		Build: cp[0].TargetBuild,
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
