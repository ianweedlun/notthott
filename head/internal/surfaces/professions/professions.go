// Package professions serves /professions and /professions/{id} from the
// canonical item_source.crafted_by winners in PostgreSQL field_provenance_mat.
package professions

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultPageSize = 50
	browseCacheTTL  = 60 * time.Second
	queryTimeout    = 4 * time.Second
)

const browseSummarySQL = `
SELECT (e.r->>'skill_line')::int AS skill_line,
       COALESCE(max(e.r->>'skill_line_name') FILTER (WHERE btrim(COALESCE(e.r->>'skill_line_name', '')) <> ''), '') AS skill_line_name,
       count(DISTINCT v.entity_id)::bigint AS item_count,
       COALESCE(min(v.entity_id) FILTER (WHERE v.entity_id ~ '^[0-9]+$'), '') AS sample_entity_id
  FROM public.field_provenance_mat v
  CROSS JOIN LATERAL jsonb_array_elements(v.value_json->'recipes') AS e(r)
 WHERE v.kind = 'item_source'
   AND v.property = 'crafted_by'
   AND jsonb_typeof(v.value_json->'recipes') = 'array'
   AND (e.r->>'skill_line') ~ '^[0-9]+$'
 GROUP BY (e.r->>'skill_line')::int
 ORDER BY item_count DESC, skill_line_name ASC`

const recipesBySkillSQL = `
SELECT v.entity_id AS item_id,
       COALESCE(e.r->>'skill_line_name', '') AS skill_line_name,
       CASE WHEN (e.r->>'learnable_skill') ~ '^[0-9]+$' THEN (e.r->>'learnable_skill')::int ELSE 0 END AS learnable_skill,
       CASE WHEN (e.r->>'yellow_skill') ~ '^[0-9]+$' THEN (e.r->>'yellow_skill')::int ELSE 0 END AS yellow_skill,
       CASE WHEN (e.r->>'grey_skill') ~ '^[0-9]+$' THEN (e.r->>'grey_skill')::int ELSE 0 END AS grey_skill,
       CASE WHEN (e.r->>'recipe_spell_id') ~ '^[0-9]+$' THEN (e.r->>'recipe_spell_id')::bigint ELSE 0 END AS recipe_spell_id,
       CASE WHEN jsonb_typeof(e.r->'reagents') = 'array' THEN (e.r->'reagents')::text ELSE '[]' END AS reagents_json
  FROM public.field_provenance_mat v
  CROSS JOIN LATERAL jsonb_array_elements(v.value_json->'recipes') AS e(r)
 WHERE v.kind = 'item_source'
   AND v.property = 'crafted_by'
   AND jsonb_typeof(v.value_json->'recipes') = 'array'
   AND (e.r->>'skill_line') ~ '^[0-9]+$'
   AND (e.r->>'skill_line')::int = $1`

const lookupMetaSQL = `
SELECT kind, property, entity_id, COALESCE(value_json #>> '{}', '') AS scalar_text
  FROM public.field_provenance_mat
 WHERE entity_id = ANY($1::text[])
   AND ((kind = 'item' AND property IN ('name', 'icon_id')) OR (kind = 'spell' AND property = 'name'))`

// ProfessionSummary is one profession row on the /professions index.
type ProfessionSummary struct {
	SkillLine    int
	Name         string
	ItemCount    int64
	SampleItemID int64
}

// Reagent is one reagent item and quantity on a crafted recipe.
type Reagent struct {
	ItemID int64
	Count  int64
}

// RecipeRow is one raw crafted recipe match returned from PostgreSQL.
type RecipeRow struct {
	ItemID         int64
	SkillLineName  string
	LearnableSkill int
	YellowSkill    int
	GreySkill      int
	RecipeSpellID  int64
	Reagents       []Reagent
}

// EntityMeta holds batched PG item/spell names and item icon IDs.
type EntityMeta struct {
	ItemNames  map[int64]string
	Icons      map[int64]int64
	SpellNames map[int64]string
}

type professionQuerier interface {
	BrowseSummary(ctx context.Context) ([]ProfessionSummary, error)
	Recipes(ctx context.Context, skillLine int) ([]RecipeRow, error)
	LookupMeta(ctx context.Context, itemIDs []int64, spellIDs []int64) (EntityMeta, error)
}

type storeKey struct{}

// WithQuerier attaches a professionQuerier to ctx (used by hermetic tests).
func WithQuerier(ctx context.Context, q professionQuerier) context.Context {
	return context.WithValue(ctx, storeKey{}, q)
}

func resolve(ctx context.Context) (professionQuerier, error) {
	if q, ok := ctx.Value(storeKey{}).(professionQuerier); ok && q != nil {
		return q, nil
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return nil, fmt.Errorf("database pool not configured")
	}
	return poolQuerier{pool: pool}, nil
}

type poolQuerier struct{ pool *pgxpool.Pool }

type browseCacheEntry struct {
	mu      sync.Mutex
	pool    *pgxpool.Pool
	cached  []ProfessionSummary
	cachedA time.Time
}

var summaryCache browseCacheEntry

func (q poolQuerier) BrowseSummary(ctx context.Context) ([]ProfessionSummary, error) {
	now := time.Now()
	summaryCache.mu.Lock()
	if summaryCache.pool == q.pool && now.Sub(summaryCache.cachedA) < browseCacheTTL && summaryCache.cached != nil {
		out := append([]ProfessionSummary(nil), summaryCache.cached...)
		summaryCache.mu.Unlock()
		return out, nil
	}
	summaryCache.mu.Unlock()

	cctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := q.pool.Query(cctx, browseSummarySQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProfessionSummary
	for rows.Next() {
		var s ProfessionSummary
		var sampleID string
		if err := rows.Scan(&s.SkillLine, &s.Name, &s.ItemCount, &sampleID); err != nil {
			return nil, err
		}
		s.Name = strings.TrimSpace(s.Name)
		if s.Name == "" {
			s.Name = fmt.Sprintf("SkillLine #%d", s.SkillLine)
		}
		if id, err := strconv.ParseInt(sampleID, 10, 64); err == nil {
			s.SampleItemID = id
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	summaryCache.mu.Lock()
	summaryCache.pool = q.pool
	summaryCache.cached = append([]ProfessionSummary(nil), out...)
	summaryCache.cachedA = time.Now()
	summaryCache.mu.Unlock()
	return out, nil
}

func (q poolQuerier) Recipes(ctx context.Context, skillLine int) ([]RecipeRow, error) {
	cctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := q.pool.Query(cctx, recipesBySkillSQL, skillLine)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RecipeRow
	for rows.Next() {
		var r RecipeRow
		var itemIDText, reagentsJSON string
		if err := rows.Scan(&itemIDText, &r.SkillLineName, &r.LearnableSkill, &r.YellowSkill, &r.GreySkill, &r.RecipeSpellID, &reagentsJSON); err != nil {
			return nil, err
		}
		itemID, err := strconv.ParseInt(itemIDText, 10, 64)
		if err != nil {
			continue
		}
		r.ItemID = itemID
		var rawReagents []struct {
			ItemID int64 `json:"item_id"`
			Count  int64 `json:"count"`
		}
		if err := json.Unmarshal([]byte(reagentsJSON), &rawReagents); err == nil {
			for _, rr := range rawReagents {
				if rr.ItemID > 0 {
					r.Reagents = append(r.Reagents, Reagent{ItemID: rr.ItemID, Count: rr.Count})
				}
			}
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (q poolQuerier) LookupMeta(ctx context.Context, itemIDs []int64, spellIDs []int64) (EntityMeta, error) {
	meta := EntityMeta{
		ItemNames:  map[int64]string{},
		Icons:      map[int64]int64{},
		SpellNames: map[int64]string{},
	}
	seen := map[string]bool{}
	var ids []string
	addID := func(id int64) {
		if id <= 0 {
			return
		}
		s := strconv.FormatInt(id, 10)
		if !seen[s] {
			seen[s] = true
			ids = append(ids, s)
		}
	}
	for _, id := range itemIDs {
		addID(id)
	}
	for _, id := range spellIDs {
		addID(id)
	}
	if len(ids) == 0 {
		return meta, nil
	}

	cctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := q.pool.Query(cctx, lookupMetaSQL, ids)
	if err != nil {
		return meta, err
	}
	defer rows.Close()

	for rows.Next() {
		var kind, prop, entityID, val string
		if err := rows.Scan(&kind, &prop, &entityID, &val); err != nil {
			return meta, err
		}
		id, err := strconv.ParseInt(entityID, 10, 64)
		if err != nil {
			continue
		}
		val = strings.TrimSpace(val)
		switch {
		case kind == "item" && prop == "name":
			if val != "" {
				meta.ItemNames[id] = val
			}
		case kind == "item" && prop == "icon_id":
			if iconID, err := strconv.ParseInt(val, 10, 64); err == nil && iconID > 0 {
				meta.Icons[id] = iconID
			}
		case kind == "spell" && prop == "name":
			if val != "" {
				meta.SpellNames[id] = val
			}
		}
	}
	if err := rows.Err(); err != nil {
		return meta, err
	}
	return meta, nil
}

// Routes exports the professions surface routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/professions", Handler: handleBrowse},
		{Method: http.MethodGet, Pattern: "/professions/{id}", Handler: handleDetail},
	}
}

// BrowseCardVM is one profession card on the index.
type BrowseCardVM struct {
	SkillLine int
	Href      string
	Name      string
	ItemCount int64
	IconID    int64
}

// BrowseViewModel is the /professions index view model.
type BrowseViewModel struct {
	TotalAll int
	Items    []BrowseCardVM
}

func handleBrowse(w http.ResponseWriter, r *http.Request) {
	q, err := resolve(r.Context())
	if err != nil {
		http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
		return
	}
	summaries, err := q.BrowseSummary(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	sort.SliceStable(summaries, func(i, j int) bool {
		if summaries[i].ItemCount != summaries[j].ItemCount {
			return summaries[i].ItemCount > summaries[j].ItemCount
		}
		if summaries[i].Name != summaries[j].Name {
			return summaries[i].Name < summaries[j].Name
		}
		return summaries[i].SkillLine < summaries[j].SkillLine
	})

	sampleIDs := make([]int64, 0, len(summaries))
	for _, s := range summaries {
		if s.SampleItemID > 0 {
			sampleIDs = append(sampleIDs, s.SampleItemID)
		}
	}
	var meta EntityMeta
	if len(sampleIDs) > 0 {
		if m, err := q.LookupMeta(r.Context(), sampleIDs, nil); err == nil {
			meta = m
		}
	}

	vm := BrowseViewModel{TotalAll: len(summaries), Items: make([]BrowseCardVM, 0, len(summaries))}
	for _, s := range summaries {
		name := strings.TrimSpace(s.Name)
		if name == "" {
			name = fmt.Sprintf("SkillLine #%d", s.SkillLine)
		}
		vm.Items = append(vm.Items, BrowseCardVM{
			SkillLine: s.SkillLine,
			Href:      "/professions/" + strconv.Itoa(s.SkillLine),
			Name:      name,
			ItemCount: s.ItemCount,
			IconID:    meta.Icons[s.SampleItemID],
		})
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := BrowsePage(render.PageMeta{Title: "Professions", Description: "Browse crafting professions and their recipes."}, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
	}
}

// ReagentVM is one linked reagent with count on the detail page.
type ReagentVM struct {
	ItemID int64
	Href   string
	Name   string
	Count  int64
}

// RecipeVM is one crafted item row on a profession detail page.
type RecipeVM struct {
	ItemID         int64
	ItemHref       string
	ItemName       string
	IconID         int64
	LearnableSkill int
	YellowSkill    int
	GreySkill      int
	SpellID        int64
	SpellHref      string
	SpellName      string
	Reagents       []ReagentVM
}

// DetailViewModel is the /professions/{id} view model.
type DetailViewModel struct {
	SkillLine  int
	Name       string
	Action     string
	Query      string
	HasFilters bool
	Rows       []RecipeVM
	Total      int64
	Page       int
	PageSize   int
	Start      int
	End        int
	PrevHref   string
	NextHref   string
}

type itemAggregate struct {
	itemID         int64
	learnableSkill int
	yellowSkill    int
	greySkill      int
	spellID        int64
	reagents       map[int64]int64
}

func detailHref(skillLine int, query string, page int) string {
	base := "/professions/" + strconv.Itoa(skillLine)
	v := url.Values{}
	if strings.TrimSpace(query) != "" {
		v.Set("q", strings.TrimSpace(query))
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	if enc := v.Encode(); enc != "" {
		return base + "?" + enc
	}
	return base
}

func handleDetail(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(platform.URLParam(r, "id"))
	idVal, err := strconv.ParseInt(rawID, 10, 64)
	if rawID == "" || err != nil || idVal <= 0 || idVal > math.MaxInt32 {
		writeDetailNotFound(w, r, "Profession not available", "No profession matches that path.")
		return
	}
	skillLine := int(idVal)

	q, err := resolve(r.Context())
	if err != nil {
		http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
		return
	}
	rows, err := q.Recipes(r.Context(), skillLine)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if len(rows) == 0 {
		writeDetailNotFound(w, r, "Profession not available", fmt.Sprintf("No crafted recipes are recorded for profession #%d.", skillLine))
		return
	}

	profName := ""
	byItem := map[int64]*itemAggregate{}
	aggOrder := []int64{}
	for _, row := range rows {
		if name := strings.TrimSpace(row.SkillLineName); name != "" && name > profName {
			profName = name
		}
		agg, ok := byItem[row.ItemID]
		if !ok {
			agg = &itemAggregate{
				itemID:         row.ItemID,
				learnableSkill: row.LearnableSkill,
				yellowSkill:    row.YellowSkill,
				greySkill:      row.GreySkill,
				spellID:        row.RecipeSpellID,
				reagents:       map[int64]int64{},
			}
			byItem[row.ItemID] = agg
			aggOrder = append(aggOrder, row.ItemID)
		}
		if agg.spellID == 0 && row.RecipeSpellID > 0 {
			agg.spellID = row.RecipeSpellID
		}
		for _, rg := range row.Reagents {
			if rg.ItemID > 0 {
				agg.reagents[rg.ItemID] += rg.Count
			}
		}
	}
	if profName == "" {
		profName = fmt.Sprintf("SkillLine #%d", skillLine)
	}

	aggs := make([]*itemAggregate, 0, len(aggOrder))
	for _, id := range aggOrder {
		aggs = append(aggs, byItem[id])
	}
	sort.SliceStable(aggs, func(i, j int) bool {
		if aggs[i].learnableSkill != aggs[j].learnableSkill {
			return aggs[i].learnableSkill < aggs[j].learnableSkill
		}
		return aggs[i].itemID < aggs[j].itemID
	})

	itemIDSet := map[int64]bool{}
	spellIDSet := map[int64]bool{}
	var itemIDs, spellIDs []int64
	for _, agg := range aggs {
		if !itemIDSet[agg.itemID] {
			itemIDSet[agg.itemID] = true
			itemIDs = append(itemIDs, agg.itemID)
		}
		if agg.spellID > 0 && !spellIDSet[agg.spellID] {
			spellIDSet[agg.spellID] = true
			spellIDs = append(spellIDs, agg.spellID)
		}
		for rgID := range agg.reagents {
			if !itemIDSet[rgID] {
				itemIDSet[rgID] = true
				itemIDs = append(itemIDs, rgID)
			}
		}
	}
	meta, err := q.LookupMeta(r.Context(), itemIDs, spellIDs)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	itemName := func(id int64) string {
		if n := strings.TrimSpace(meta.ItemNames[id]); n != "" {
			return n
		}
		return fmt.Sprintf("Item #%d", id)
	}

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	qLower := strings.ToLower(query)
	filtered := make([]RecipeVM, 0, len(aggs))
	for _, agg := range aggs {
		iname := itemName(agg.itemID)
		if qLower != "" && !strings.Contains(strings.ToLower(iname), qLower) {
			continue
		}
		rvm := RecipeVM{
			ItemID:         agg.itemID,
			ItemHref:       fmt.Sprintf("/items/%d", agg.itemID),
			ItemName:       iname,
			IconID:         meta.Icons[agg.itemID],
			LearnableSkill: agg.learnableSkill,
			YellowSkill:    agg.yellowSkill,
			GreySkill:      agg.greySkill,
			SpellID:        agg.spellID,
		}
		if agg.spellID > 0 {
			rvm.SpellHref = fmt.Sprintf("/spells/%d", agg.spellID)
			rvm.SpellName = strings.TrimSpace(meta.SpellNames[agg.spellID])
			if rvm.SpellName == "" {
				rvm.SpellName = fmt.Sprintf("Spell #%d", agg.spellID)
			}
		}
		rgIDs := make([]int64, 0, len(agg.reagents))
		for id := range agg.reagents {
			rgIDs = append(rgIDs, id)
		}
		sort.Slice(rgIDs, func(i, j int) bool { return rgIDs[i] < rgIDs[j] })
		for _, id := range rgIDs {
			rvm.Reagents = append(rvm.Reagents, ReagentVM{
				ItemID: id,
				Href:   fmt.Sprintf("/items/%d", id),
				Name:   itemName(id),
				Count:  agg.reagents[id],
			})
		}
		filtered = append(filtered, rvm)
	}

	page := 1
	if rawPage := strings.TrimSpace(r.URL.Query().Get("page")); rawPage != "" {
		if p, err := strconv.Atoi(rawPage); err == nil && p >= 1 {
			page = p
		}
	}
	total := int64(len(filtered))
	lastPage := 1
	if total > 0 {
		lastPage = int((total + defaultPageSize - 1) / defaultPageSize)
	}
	if page > lastPage {
		writeDetailNotFound(w, r, "Page not available", fmt.Sprintf("Requested page %d is beyond the last page %d.", page, lastPage))
		return
	}

	startIdx := (page - 1) * defaultPageSize
	endIdx := startIdx + defaultPageSize
	if endIdx > len(filtered) {
		endIdx = len(filtered)
	}
	if startIdx > len(filtered) {
		startIdx = len(filtered)
	}
	pageRows := filtered[startIdx:endIdx]

	vm := DetailViewModel{
		SkillLine:  skillLine,
		Name:       profName,
		Action:     "/professions/" + strconv.Itoa(skillLine),
		Query:      query,
		HasFilters: query != "",
		Rows:       pageRows,
		Total:      total,
		Page:       page,
		PageSize:   defaultPageSize,
	}
	if len(pageRows) > 0 {
		vm.Start = startIdx + 1
		vm.End = endIdx
	}
	if page > 1 {
		vm.PrevHref = detailHref(skillLine, query, page-1)
	}
	if page < lastPage {
		vm.NextHref = detailHref(skillLine, query, page+1)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DetailPage(render.PageMeta{Title: profName, Description: profName + " crafting recipes."}, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
	}
}

func writeDetailNotFound(w http.ResponseWriter, r *http.Request, title, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_ = NotFoundPage(render.PageMeta{Title: title}, title, message).Render(r.Context(), w)
}
