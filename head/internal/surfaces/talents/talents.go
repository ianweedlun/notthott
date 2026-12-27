package talents

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Querier is the statement-model surface this package reads. Production wires a
// pool-backed implementation; tests inject a stub so the HTML contract can be
// asserted without a database.
type Querier interface {
	BuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	Tabs(ctx context.Context) ([]TabRecord, error)
	Tab(ctx context.Context, id string) (*TabRecord, error)
	Talents(ctx context.Context, tabID string) ([]TalentRecord, error)
	SpellIcons(ctx context.Context, spellIDs []string) (map[string]int64, error)
}

type storeKey struct{}

// WithQuerier attaches a Querier to ctx (for tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, storeKey{}, q)
}

func querier(ctx context.Context) (Querier, bool) {
	if q, ok := ctx.Value(storeKey{}).(Querier); ok && q != nil {
		return q, true
	}
	return nil, false
}

// resolve returns the Querier for a request, or an error when no database is
// configured.
func resolve(ctx context.Context) (Querier, error) {
	if q, ok := querier(ctx); ok {
		return q, nil
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return nil, fmt.Errorf("database pool not configured")
	}
	return poolQuerier{pool}, nil
}

// Routes exports the talents surface routes (class/tree overview + tree page).
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/talents", Handler: handleBrowse},
		{Method: http.MethodGet, Pattern: "/talents/{id}", Handler: handleTree},
	}
}

// TabRecord is one talent_tab entity with its statement values and talent count.
type TabRecord struct {
	ID             string
	Name           string
	ClassName      string
	ClassMask      int64
	OrderIndex     int
	SpellIconID    int64
	BackgroundFile string
	TalentCount    int64
	Fields         []oracle2.FieldRow
}

// PrereqRef is one entry of the prereq_talents JSON array.
type PrereqRef struct {
	TalentID string
	Rank     int
}

// TalentRecord is one talent entity with its parsed statement values.
type TalentRecord struct {
	ID              string
	Name            string
	TabID           string
	Tier            int
	ColumnIndex     int
	Flags           int64
	ClassID         int64
	ClassMask       int64
	SpellID         string
	SpellRanks      []string
	RequiredSpellID string
	Prereqs         []PrereqRef
	// PrereqNames maps a prerequisite talent id to its own `name` statement
	// value; a missing key or empty string is an honest not-available name.
	PrereqNames map[string]string
	Fields      []oracle2.FieldRow
}

// poolQuerier reads the statement model through public.v_field_provenance.
type poolQuerier struct{ pool *pgxpool.Pool }

func (q poolQuerier) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.QueryBuildMeta(ctx, q.pool)
}

const fieldRowSelect = `
SELECT kind,
       entity_id,
       property,
       value_json::text,
       rank,
       layer,
       COALESCE(source, ''),
       COALESCE(target_build, ''),
       statement_count,
       COALESCE(all_statements, '')
  FROM public.v_field_provenance`

func (q poolQuerier) queryFieldRows(ctx context.Context, where string, args ...any) ([]oracle2.FieldRow, error) {
	rows, err := q.pool.Query(ctx, fieldRowSelect+" "+where, args...)
	if err != nil {
		return nil, fmt.Errorf("query v_field_provenance: %w", err)
	}
	defer rows.Close()
	var out []oracle2.FieldRow
	for rows.Next() {
		var r oracle2.FieldRow
		if err := rows.Scan(
			&r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild,
			&r.StatementCount, &r.AllStatements,
		); err != nil {
			return nil, fmt.Errorf("scan v_field_provenance: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate v_field_provenance: %w", err)
	}
	return out, nil
}

func (q poolQuerier) tabCounts(ctx context.Context) (map[string]int64, error) {
	rows, err := q.pool.Query(ctx, `
SELECT (value_json #>> '{}') AS tab_id, COUNT(*)::bigint
  FROM public.v_field_provenance
 WHERE kind = 'talent' AND property = 'tab_id'
 GROUP BY 1`)
	if err != nil {
		return nil, fmt.Errorf("query talent tab counts: %w", err)
	}
	defer rows.Close()
	out := make(map[string]int64)
	for rows.Next() {
		var tabID string
		var n int64
		if err := rows.Scan(&tabID, &n); err != nil {
			return nil, fmt.Errorf("scan talent tab count: %w", err)
		}
		out[tabID] = n
	}
	return out, rows.Err()
}

func (q poolQuerier) Tabs(ctx context.Context) ([]TabRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'talent_tab' ORDER BY entity_id, property`)
	if err != nil {
		return nil, err
	}
	counts, err := q.tabCounts(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string][]oracle2.FieldRow)
	var order []string
	for _, r := range rows {
		if _, ok := byID[r.EntityID]; !ok {
			order = append(order, r.EntityID)
		}
		byID[r.EntityID] = append(byID[r.EntityID], r)
	}
	out := make([]TabRecord, 0, len(order))
	for _, id := range order {
		out = append(out, buildTabRecord(id, byID[id], counts[id]))
	}
	return out, nil
}

func (q poolQuerier) Tab(ctx context.Context, id string) (*TabRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'talent_tab' AND entity_id = $1 ORDER BY property`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	var count int64
	if err := q.pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint
  FROM public.v_field_provenance
 WHERE kind = 'talent' AND property = 'tab_id' AND (value_json #>> '{}') = $1`, id).Scan(&count); err != nil {
		return nil, fmt.Errorf("query talent tree count: %w", err)
	}
	rec := buildTabRecord(id, rows, count)
	return &rec, nil
}

func (q poolQuerier) Talents(ctx context.Context, tabID string) ([]TalentRecord, error) {
	rows, err := q.queryFieldRows(ctx, `
WHERE kind = 'talent'
  AND entity_id IN (
      SELECT entity_id FROM public.v_field_provenance
       WHERE kind = 'talent' AND property = 'tab_id'
         AND (value_json #>> '{}') = $1)
ORDER BY entity_id, property`, tabID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string][]oracle2.FieldRow)
	var order []string
	for _, r := range rows {
		if _, ok := byID[r.EntityID]; !ok {
			order = append(order, r.EntityID)
		}
		byID[r.EntityID] = append(byID[r.EntityID], r)
	}
	out := make([]TalentRecord, 0, len(order))
	prereqIDs := make(map[string]struct{})
	for _, id := range order {
		rec := buildTalentRecord(id, byID[id])
		for _, p := range rec.Prereqs {
			if p.TalentID != "" {
				prereqIDs[p.TalentID] = struct{}{}
			}
		}
		out = append(out, rec)
	}
	if len(prereqIDs) > 0 {
		names, err := q.talentNames(ctx, prereqIDs)
		if err != nil {
			return nil, err
		}
		for i := range out {
			out[i].PrereqNames = make(map[string]string, len(out[i].Prereqs))
			for _, p := range out[i].Prereqs {
				out[i].PrereqNames[p.TalentID] = names[p.TalentID]
			}
		}
	}
	return out, nil
}

// talentNames resolves each prerequisite talent's own `name` statement value.
// A missing statement (or an explicit empty string) resolves to "", which the
// view renders as the house not-available form.
func (q poolQuerier) talentNames(ctx context.Context, ids map[string]struct{}) (map[string]string, error) {
	list := make([]string, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	sort.Strings(list)
	rows, err := q.pool.Query(ctx, `
SELECT entity_id, value_json::text
  FROM public.v_field_provenance
 WHERE kind = 'talent' AND property = 'name' AND entity_id = ANY($1)`, list)
	if err != nil {
		return nil, fmt.Errorf("query prerequisite talent names: %w", err)
	}
	defer rows.Close()
	out := make(map[string]string, len(list))
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, fmt.Errorf("scan prerequisite talent name: %w", err)
		}
		out[id] = jsonString(raw)
	}
	return out, rows.Err()
}

func (q poolQuerier) SpellIcons(ctx context.Context, spellIDs []string) (map[string]int64, error) {
	if len(spellIDs) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(spellIDs))
	list := make([]string, 0, len(spellIDs))
	for _, id := range spellIDs {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		list = append(list, id)
	}
	if len(list) == 0 {
		return nil, nil
	}
	rows, err := q.pool.Query(ctx, `
SELECT entity_id, value_json::text
  FROM public.v_field_provenance
 WHERE kind = 'spell' AND property = 'icon_id' AND entity_id = ANY($1)`, list)
	if err != nil {
		return nil, fmt.Errorf("query spell icons: %w", err)
	}
	defer rows.Close()
	out := make(map[string]int64, len(list))
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, fmt.Errorf("scan spell icon: %w", err)
		}
		if v, ok := jsonInt(raw); ok && v > 0 {
			out[id] = v
		}
	}
	return out, rows.Err()
}

func jsonString(raw string) string {
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return ""
	}
	return s
}

func jsonInt(raw string) (int64, bool) {
	var v int64
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return 0, false
	}
	return v, true
}

func buildTabRecord(id string, rows []oracle2.FieldRow, count int64) TabRecord {
	rec := TabRecord{ID: id, TalentCount: count, Fields: rows}
	for _, r := range rows {
		switch r.Property {
		case "name":
			rec.Name = jsonString(r.ValueJSON)
		case "class_name":
			rec.ClassName = jsonString(r.ValueJSON)
		case "class_mask":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.ClassMask = v
			}
		case "order_index":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.OrderIndex = int(v)
			}
		case "spell_icon_id":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.SpellIconID = v
			}
		case "background_file":
			rec.BackgroundFile = jsonString(r.ValueJSON)
		}
	}
	return rec
}

func buildTalentRecord(id string, rows []oracle2.FieldRow) TalentRecord {
	rec := TalentRecord{ID: id, Fields: rows}
	for _, r := range rows {
		switch r.Property {
		case "name":
			rec.Name = jsonString(r.ValueJSON)
		case "tab_id":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.TabID = strconv.FormatInt(v, 10)
			}
		case "tier":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.Tier = int(v)
			}
		case "column_index":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.ColumnIndex = int(v)
			}
		case "flags":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.Flags = v
			}
		case "class_id":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.ClassID = v
			}
		case "class_mask_resolved":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.ClassMask = v
			}
		case "spell_id":
			if v, ok := jsonInt(r.ValueJSON); ok && v > 0 {
				rec.SpellID = strconv.FormatInt(v, 10)
			}
		case "required_spell_id":
			if v, ok := jsonInt(r.ValueJSON); ok && v > 0 {
				rec.RequiredSpellID = strconv.FormatInt(v, 10)
			}
		case "spell_ranks":
			var ranks []int64
			if json.Unmarshal([]byte(r.ValueJSON), &ranks) == nil {
				rec.SpellRanks = make([]string, 0, len(ranks))
				for _, rk := range ranks {
					if rk > 0 {
						rec.SpellRanks = append(rec.SpellRanks, strconv.FormatInt(rk, 10))
					}
				}
			}
		case "prereq_talents":
			var ps []struct {
				TalentID int64 `json:"talent_id"`
				Rank     int   `json:"rank"`
			}
			if json.Unmarshal([]byte(r.ValueJSON), &ps) == nil {
				for _, p := range ps {
					rec.Prereqs = append(rec.Prereqs, PrereqRef{
						TalentID: strconv.FormatInt(p.TalentID, 10),
						Rank:     p.Rank,
					})
				}
			}
		}
	}
	return rec
}

// TabVM is one tree link row on the /talents overview.
type TabVM struct {
	ID          string
	Name        string
	Href        string
	OrderIndex  int
	TalentCount int64
}

// ClassGroupVM is one class group (3 trees) on the /talents overview.
type ClassGroupVM struct {
	ClassName string
	ClassMask int64
	Tabs      []TabVM
}

// BrowseViewModel is the /talents overview view model.
type BrowseViewModel struct {
	Groups      []ClassGroupVM
	ClassCount  int
	TabCount    int
	TalentTotal int64
}

// FieldVM is one human-labelled provenance row inside a talent drawer.
type FieldVM struct {
	Property string
	Label    string
	Raw      string
	Evidence string
}

// TalentVM is one talent cell on a tree page.
type TalentVM struct {
	ID          string
	DisplayName string
	SpellID     string
	Href        string
	IconID      int64
	MaxRank     int
	Pips        string
	PrereqText  string
	Fields      []FieldVM
	// Planner data attributes and SSR rank state (the tree page IS the planner
	// data: the browser script reads these attributes and never re-fetches).
	Tier       int
	Rank       int
	PrereqJSON string
	RankPips   string
	RankText   string
}

// TierRowVM is one tier row on the tree grid (columns 0..3).
type TierRowVM struct {
	Tier  int
	Cells [4][]TalentVM
}

// SiblingBuildVM is a sibling tree of the same class that carries points in a
// shared class build link.
type SiblingBuildVM struct {
	TabID string
	Name  string
	Spent int
	Href  string
}

// TreeViewModel is the /talents/{tabID} tree page view model.
type TreeViewModel struct {
	TabID       string
	TabName     string
	ClassName   string
	TalentCount int
	Tiers       []TierRowVM
	Empty       bool
	// Planner state (validated server-side from ?b=, mirrored in the browser).
	TreeSpent   int
	TotalSpent  int
	OtherBuild  string
	Siblings    []SiblingBuildVM
	BuildNotice string
}

const notAvailableName = "(name not available)"

// talentFieldLabel maps raw statement property keys to human labels. Unknown
// properties are humanized so a raw snake_case key never renders visibly.
func talentFieldLabel(prop string, maxRank int) string {
	switch prop {
	case "name":
		return "Name"
	case "tab_id":
		return "Talent tree"
	case "tier":
		return "Tier"
	case "column_index":
		return "Column"
	case "flags":
		return "Flags"
	case "class_id":
		return "Class ID"
	case "class_mask_resolved":
		return "Class"
	case "spell_ranks":
		return fmt.Sprintf("Spell ranks (%d)", maxRank)
	case "spell_id":
		return "Base spell"
	case "required_spell_id":
		return "Required spell"
	case "prereq_talents":
		return "Requires talents"
	case "category_mask_0":
		return "Category mask 0"
	case "category_mask_1":
		return "Category mask 1"
	case "overrides_spell_id":
		return "Overrides spell"
	}
	return humanizeProperty(prop)
}

func humanizeProperty(prop string) string {
	s := strings.TrimSpace(strings.ReplaceAll(prop, "_", " "))
	if s == "" {
		return "Property"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func fieldEvidence(r oracle2.FieldRow) string {
	parts := make([]string, 0, 4)
	if r.Layer != "" {
		parts = append(parts, r.Layer)
	}
	if r.Rank != "" {
		parts = append(parts, "rank "+r.Rank)
	}
	if r.Source != "" {
		parts = append(parts, r.Source)
	}
	if r.TargetBuild != "" {
		parts = append(parts, "build "+r.TargetBuild)
	}
	if r.StatementCount > 1 {
		parts = append(parts, fmt.Sprintf("%d statements", r.StatementCount))
	}
	return strings.Join(parts, " · ")
}

func displayName(name string) string {
	if name == "" {
		return notAvailableName
	}
	return name
}

func prereqText(prereqs []PrereqRef, names map[string]string) string {
	if len(prereqs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(prereqs))
	for _, p := range prereqs {
		nm := names[p.TalentID]
		if nm == "" {
			nm = notAvailableName
		}
		parts = append(parts, fmt.Sprintf("Requires %d points in %s", p.Rank, render.BracketName(nm)))
	}
	return strings.Join(parts, " · ")
}

func talentCountText(n int64) string {
	suffix := "s"
	if n == 1 {
		suffix = ""
	}
	return fmt.Sprintf("%s talent%s", render.FormatInt(n), suffix)
}

func numericIDLess(a, b string) bool {
	ai, aerr := strconv.ParseInt(a, 10, 64)
	bi, berr := strconv.ParseInt(b, 10, 64)
	if aerr == nil && berr == nil {
		return ai < bi
	}
	return a < b
}

func buildBrowseVM(tabs []TabRecord) BrowseViewModel {
	byClass := make(map[string]*ClassGroupVM)
	var order []string
	for _, t := range tabs {
		className := t.ClassName
		if className == "" {
			className = fmt.Sprintf("Class mask %d", t.ClassMask)
		}
		g, ok := byClass[className]
		if !ok {
			g = &ClassGroupVM{ClassName: className, ClassMask: t.ClassMask}
			byClass[className] = g
			order = append(order, className)
		}
		name := t.Name
		if name == "" {
			name = notAvailableName
		}
		g.Tabs = append(g.Tabs, TabVM{
			ID:          t.ID,
			Name:        name,
			Href:        "/talents/" + t.ID,
			OrderIndex:  t.OrderIndex,
			TalentCount: t.TalentCount,
		})
	}
	vm := BrowseViewModel{}
	for _, className := range order {
		g := byClass[className]
		sort.SliceStable(g.Tabs, func(i, j int) bool {
			if g.Tabs[i].OrderIndex != g.Tabs[j].OrderIndex {
				return g.Tabs[i].OrderIndex < g.Tabs[j].OrderIndex
			}
			return numericIDLess(g.Tabs[i].ID, g.Tabs[j].ID)
		})
		vm.Groups = append(vm.Groups, *g)
	}
	sort.SliceStable(vm.Groups, func(i, j int) bool {
		if vm.Groups[i].ClassMask != vm.Groups[j].ClassMask {
			return vm.Groups[i].ClassMask < vm.Groups[j].ClassMask
		}
		return vm.Groups[i].ClassName < vm.Groups[j].ClassName
	})
	for _, g := range vm.Groups {
		for _, t := range g.Tabs {
			vm.TabCount++
			vm.TalentTotal += t.TalentCount
		}
	}
	vm.ClassCount = len(vm.Groups)
	return vm
}

func buildTreeVM(tab *TabRecord, talents []TalentRecord, icons map[string]int64, plan treePlan) TreeViewModel {
	tabName := tab.Name
	if tabName == "" {
		tabName = notAvailableName
	}
	vm := TreeViewModel{
		TabID:       tab.ID,
		TabName:     tabName,
		ClassName:   tab.ClassName,
		TalentCount: len(talents),
		TreeSpent:   plan.TreeSpent,
		TotalSpent:  plan.TotalSpent,
		OtherBuild:  plan.OtherBuild,
		Siblings:    plan.Siblings,
		BuildNotice: plan.Notice,
	}
	if len(talents) == 0 {
		vm.Empty = true
		return vm
	}
	sorted := append([]TalentRecord(nil), talents...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Tier != sorted[j].Tier {
			return sorted[i].Tier < sorted[j].Tier
		}
		if sorted[i].ColumnIndex != sorted[j].ColumnIndex {
			return sorted[i].ColumnIndex < sorted[j].ColumnIndex
		}
		return numericIDLess(sorted[i].ID, sorted[j].ID)
	})
	maxTier := 0
	for _, t := range sorted {
		if t.Tier > maxTier {
			maxTier = t.Tier
		}
	}
	rows := make([]TierRowVM, maxTier+1)
	for i := range rows {
		rows[i].Tier = i
	}
	for _, t := range sorted {
		maxRank := len(t.SpellRanks)
		rank := plan.Ranks[t.ID]
		if rank < 0 {
			rank = 0
		}
		if rank > maxRank {
			rank = maxRank
		}
		tvm := TalentVM{
			ID:          t.ID,
			DisplayName: displayName(t.Name),
			SpellID:     t.SpellID,
			IconID:      icons[t.SpellID],
			MaxRank:     maxRank,
			Pips:        strings.Repeat("●", maxRank),
			PrereqText:  prereqText(t.Prereqs, t.PrereqNames),
			Tier:        t.Tier,
			Rank:        rank,
			PrereqJSON:  prereqAttrJSON(t.Prereqs),
			RankPips:    rankPips(rank, maxRank),
			RankText:    fmt.Sprintf("%d/%d", rank, maxRank),
		}
		if t.SpellID != "" {
			tvm.Href = "/spells/" + t.SpellID
		}
		for _, r := range t.Fields {
			tvm.Fields = append(tvm.Fields, FieldVM{
				Property: r.Property,
				Label:    talentFieldLabel(r.Property, maxRank),
				Raw:      r.ValueJSON,
				Evidence: fieldEvidence(r),
			})
		}
		tier := t.Tier
		if tier < 0 {
			tier = 0
		}
		if tier > maxTier {
			tier = maxTier
		}
		col := t.ColumnIndex
		if col < 0 || col > 3 {
			col = 0
		}
		rows[tier].Cells[col] = append(rows[tier].Cells[col], tvm)
	}
	vm.Tiers = rows
	return vm
}

func handleBrowse(w http.ResponseWriter, r *http.Request) {
	q, err := resolve(r.Context())
	if err != nil {
		http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
		return
	}
	meta, err := q.BuildMeta(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	tabs, err := q.Tabs(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	vm := buildBrowseVM(tabs)
	pageMeta := render.PageMeta{Title: "Talents", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := BrowsePage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func handleTree(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(platform.URLParam(r, "id"))
	idVal, err := strconv.ParseInt(rawID, 10, 64)
	if rawID == "" || err != nil {
		http.Error(w, "Invalid talent tree ID.", http.StatusBadRequest)
		return
	}
	tabID := strconv.FormatInt(idVal, 10)
	q, err := resolve(r.Context())
	if err != nil {
		http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
		return
	}
	meta, err := q.BuildMeta(r.Context())
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	tab, err := q.Tab(r.Context(), tabID)
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if tab == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		pageMeta := render.PageMeta{
			Title:          "Talent tree not available",
			Build:          meta.TargetBuild,
			StatementCount: meta.StatementCount,
		}
		_ = NotFoundPage(pageMeta, tabID).Render(r.Context(), w)
		return
	}
	talents, err := q.Talents(r.Context(), tabID)
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	var spellIDs []string
	seen := make(map[string]struct{}, len(talents))
	for _, t := range talents {
		if t.SpellID == "" {
			continue
		}
		if _, ok := seen[t.SpellID]; ok {
			continue
		}
		seen[t.SpellID] = struct{}{}
		spellIDs = append(spellIDs, t.SpellID)
	}
	icons, err := q.SpellIcons(r.Context(), spellIDs)
	if err != nil {
		// Icons are a display-only derivation; a lookup failure leaves cells
		// text-only rather than failing an otherwise honest page.
		icons = nil
	}
	var plan treePlan
	if rawBuild := strings.TrimSpace(r.URL.Query().Get("b")); rawBuild != "" {
		pairs, perr := ParseBuild(rawBuild)
		if perr != nil {
			// Malformed ?b= syntax mirrors the house bad-query-param answer:
			// 400 (same shape as /talents/abc and /records?page=abc).
			http.Error(w, "Invalid build link.", http.StatusBadRequest)
			return
		}
		classTalents := talents
		var siblingTabs []TabRecord
		if buildNeedsSiblings(talents, pairs) {
			allTabs, terr := q.Tabs(r.Context())
			if terr != nil {
				http.Error(w, "database error: "+terr.Error(), http.StatusInternalServerError)
				return
			}
			for _, st := range allTabs {
				sib := st
				if sib.ID == tabID || !sameTalentClass(tab, &sib) {
					continue
				}
				sibTalents, serr := q.Talents(r.Context(), sib.ID)
				if serr != nil {
					http.Error(w, "database error: "+serr.Error(), http.StatusInternalServerError)
					return
				}
				classTalents = append(classTalents, sibTalents...)
				siblingTabs = append(siblingTabs, sib)
			}
		}
		model := newPlannerModel(classTalents)
		dropped := model.evaluate(pairs)
		plan = buildTreePlan(tabID, talents, model, siblingTabs, dropped)
	}
	vm := buildTreeVM(tab, talents, icons, plan)
	title := vm.TabName
	if vm.ClassName != "" {
		title = vm.ClassName + " — " + vm.TabName
	}
	if vm.TabName == "" {
		title = "Talent tree #" + tabID
	}
	pageMeta := render.PageMeta{Title: title, Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := TreePage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

// Talent planner conventions. These are UI budget rules, not client-table
// statements: the talent data (names, tiers, columns, max ranks, prereqs)
// comes from provenance-backed statements; the 51/31/5-point budget is a
// planner convention disclosed on every tree page and enforced identically in
// the browser script and this package's ?b= validator.
const (
	plannerTreeCap  = 31
	plannerTotalCap = 51
	plannerTierStep = 5
)

// plannerDisclosureText is rendered once per tree page inside the planner
// panel so the convention is never confused with a statement-backed value.
const plannerDisclosureText = "Planner follows standard Classic talent rules: level 60 → 51 points, max 31 per tree, 5 points spent per tier row. These are planner conventions, not client-table statements."

// buildNoticeText is rendered when a ?b= build link carried entries that failed
// validation against the statement model.
const buildNoticeText = "Part of this build link was invalid and has been ignored"

// buildParamMaxPairs bounds ?b= parsing so an oversized query string is a
// clean 400 rather than unbounded work.
const buildParamMaxPairs = 512

// BuildPair is one talentId:rank entry from a ?b= build link.
type BuildPair struct {
	TalentID int64
	Rank     int
}

func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ParseBuild parses the ?b= encoding: comma-separated talentId:rank pairs
// (e.g. "841:5,871:2"). Malformed syntax or numeric overflow returns an error
// (the handler answers 400, mirroring /talents/abc and /records?page=abc).
// Well-formed pairs that fail data validation are not parse errors: the build
// evaluator ignores them and the page renders the honest notice.
func ParseBuild(raw string) ([]BuildPair, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	if len(parts) > buildParamMaxPairs {
		return nil, fmt.Errorf("too many build entries")
	}
	out := make([]BuildPair, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		segs := strings.Split(part, ":")
		if len(segs) != 2 || !digitsOnly(segs[0]) || !digitsOnly(segs[1]) {
			return nil, fmt.Errorf("malformed build entry %q", part)
		}
		id, err := strconv.ParseInt(segs[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid talent id %q", segs[0])
		}
		rank, err := strconv.ParseInt(segs[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid talent rank %q", segs[1])
		}
		out = append(out, BuildPair{TalentID: id, Rank: int(rank)})
	}
	return out, nil
}

// plannerTalent is the rule-relevant projection of one talent record.
type plannerTalent struct {
	ID      string
	TabID   string
	Tier    int
	MaxRank int
	Prereqs []PrereqRef
}

// plannerModel holds the class-wide spend state used to validate point spends
// and removals. A talent id belongs to exactly one tree in its class.
type plannerModel struct {
	talents  []plannerTalent
	byID     map[string]plannerTalent
	ranks    map[string]int
	tabSpent map[string]int
	total    int
}

func newPlannerModel(recs []TalentRecord) *plannerModel {
	m := &plannerModel{
		byID:     make(map[string]plannerTalent, len(recs)),
		ranks:    make(map[string]int),
		tabSpent: make(map[string]int),
	}
	for _, r := range recs {
		pt := plannerTalent{
			ID:      r.ID,
			TabID:   r.TabID,
			Tier:    r.Tier,
			MaxRank: len(r.SpellRanks),
			Prereqs: r.Prereqs,
		}
		m.talents = append(m.talents, pt)
		m.byID[pt.ID] = pt
	}
	return m
}

// tierUnlocked enforces 5 points spent per tier row below the talent (tier 0
// is always open).
func (m *plannerModel) tierUnlocked(t plannerTalent) bool {
	if t.Tier <= 0 {
		return true
	}
	below := 0
	for _, o := range m.talents {
		if o.TabID == t.TabID && o.Tier < t.Tier {
			below += m.ranks[o.ID]
		}
	}
	return below >= t.Tier*plannerTierStep
}

// prereqsMet enforces the talent's prereq_talents pairs: each prerequisite
// talent must hold at least the required rank.
func (m *plannerModel) prereqsMet(t plannerTalent) bool {
	for _, p := range t.Prereqs {
		if m.ranks[p.TalentID] < p.Rank {
			return false
		}
	}
	return true
}

// canAdd reports whether adding one point to t is legal under every rule:
// max rank, prerequisites, tier unlock, tree cap 31, class total cap 51.
func (m *plannerModel) canAdd(t plannerTalent) bool {
	if m.ranks[t.ID] >= t.MaxRank {
		return false
	}
	if !m.prereqsMet(t) {
		return false
	}
	if !m.tierUnlocked(t) {
		return false
	}
	if m.tabSpent[t.TabID]+1 > plannerTreeCap {
		return false
	}
	if m.total+1 > plannerTotalCap {
		return false
	}
	return true
}

func (m *plannerModel) add(t plannerTalent) {
	m.ranks[t.ID]++
	m.tabSpent[t.TabID]++
	m.total++
}

// stateValid reports whether every spent point in the model still satisfies
// the prerequisite and tier rules.
func (m *plannerModel) stateValid() bool {
	for _, t := range m.talents {
		if m.ranks[t.ID] <= 0 {
			continue
		}
		if !m.prereqsMet(t) {
			return false
		}
		if !m.tierUnlocked(t) {
			return false
		}
	}
	return true
}

// removePoint removes one point from talentID only if the remaining build
// stays fully legal: no stranded prerequisite dependents and no stranded tier
// rows (the browser script applies the identical rule on right-click /
// Shift+click).
func (m *plannerModel) removePoint(talentID string) bool {
	if m.ranks[talentID] <= 0 {
		return false
	}
	t, ok := m.byID[talentID]
	if !ok {
		return false
	}
	m.ranks[talentID]--
	if !m.stateValid() {
		m.ranks[talentID]++
		return false
	}
	m.tabSpent[t.TabID]--
	m.total--
	return true
}

// evaluate applies build pairs in a deterministic fixed point: pairs are tried
// in ascending talent-id order and re-tried after other pairs unlock tier and
// prerequisite requirements, so a legal link that lists a higher-tier talent
// before its filler still resolves. Every pair that fails a rule — unknown
// talent id, duplicate id, rank < 1, rank > max rank, unmet prerequisite,
// locked tier, tree cap 31, class total cap 51 — is ignored and counted as
// dropped. It never panics or errors on any parsed pair list.
func (m *plannerModel) evaluate(pairs []BuildPair) (dropped int) {
	sorted := append([]BuildPair(nil), pairs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].TalentID < sorted[j].TalentID
	})
	type pending struct {
		talent plannerTalent
		rank   int
		done   bool
	}
	var queue []*pending
	seen := make(map[string]bool, len(sorted))
	for _, p := range sorted {
		id := strconv.FormatInt(p.TalentID, 10)
		t, ok := m.byID[id]
		if !ok || seen[id] || p.Rank < 1 || p.Rank > t.MaxRank {
			dropped++
			continue
		}
		seen[id] = true
		queue = append(queue, &pending{talent: t, rank: p.Rank})
	}
	for {
		progress := false
		for _, it := range queue {
			if it.done {
				continue
			}
			t := it.talent
			if !m.prereqsMet(t) || !m.tierUnlocked(t) {
				continue
			}
			if m.tabSpent[t.TabID]+it.rank > plannerTreeCap {
				continue
			}
			if m.total+it.rank > plannerTotalCap {
				continue
			}
			m.ranks[t.ID] = it.rank
			m.tabSpent[t.TabID] += it.rank
			m.total += it.rank
			it.done = true
			progress = true
		}
		if !progress {
			break
		}
	}
	for _, it := range queue {
		if !it.done {
			dropped++
		}
	}
	return dropped
}

// treePlan is the validated planner state rendered into one tree page.
type treePlan struct {
	Ranks      map[string]int
	TreeSpent  int
	TotalSpent int
	OtherBuild string
	Siblings   []SiblingBuildVM
	Notice     string
}

// encodeBuild renders the deterministic ?b= form: talentId:rank pairs with
// rank > 0 in ascending numeric talent-id order, comma separated.
func encodeBuild(ranks map[string]int) string {
	ids := make([]string, 0, len(ranks))
	for id, r := range ranks {
		if r > 0 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return numericIDLess(ids[i], ids[j]) })
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, fmt.Sprintf("%s:%d", id, ranks[id]))
	}
	return strings.Join(parts, ",")
}

// prereqAttrJSON renders the cell's data-prereq value: a compact JSON array of
// {"id":N,"rank":R} objects sorted by prerequisite talent id.
func prereqAttrJSON(prereqs []PrereqRef) string {
	type item struct {
		ID   int64 `json:"id"`
		Rank int   `json:"rank"`
	}
	items := make([]item, 0, len(prereqs))
	for _, p := range prereqs {
		id, err := strconv.ParseInt(p.TalentID, 10, 64)
		if err != nil {
			continue
		}
		items = append(items, item{ID: id, Rank: p.Rank})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].ID != items[j].ID {
			return items[i].ID < items[j].ID
		}
		return items[i].Rank < items[j].Rank
	})
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// rankPips renders the planner pips: filled for spent points, hollow for the
// remaining ranks (always exactly maxRank glyphs, mirroring the browser).
func rankPips(rank, maxRank int) string {
	if rank < 0 {
		rank = 0
	}
	if rank > maxRank {
		rank = maxRank
	}
	return strings.Repeat("●", rank) + strings.Repeat("○", maxRank-rank)
}

func buildNeedsSiblings(talents []TalentRecord, pairs []BuildPair) bool {
	known := make(map[string]bool, len(talents))
	for _, t := range talents {
		known[t.ID] = true
	}
	for _, p := range pairs {
		if !known[strconv.FormatInt(p.TalentID, 10)] {
			return true
		}
	}
	return false
}

// sameTalentClass reports whether two tabs are the three-tree group of the
// same class (matched on class_mask; class_name is the fallback).
func sameTalentClass(a, b *TabRecord) bool {
	if a.ClassMask != 0 || b.ClassMask != 0 {
		return a.ClassMask != 0 && a.ClassMask == b.ClassMask
	}
	return a.ClassName != "" && a.ClassName == b.ClassName
}

func buildTreePlan(tabID string, current []TalentRecord, model *plannerModel, siblingTabs []TabRecord, dropped int) treePlan {
	currentIDs := make(map[string]bool, len(current))
	for _, t := range current {
		currentIDs[t.ID] = true
	}
	full := make(map[string]int, len(model.ranks))
	other := make(map[string]int)
	for id, r := range model.ranks {
		if r <= 0 {
			continue
		}
		full[id] = r
		if !currentIDs[id] {
			other[id] = r
		}
	}
	fullEnc := encodeBuild(full)
	plan := treePlan{
		Ranks:      model.ranks,
		TreeSpent:  model.tabSpent[tabID],
		TotalSpent: model.total,
		OtherBuild: encodeBuild(other),
	}
	for _, st := range siblingTabs {
		spent := model.tabSpent[st.ID]
		if spent <= 0 {
			continue
		}
		name := st.Name
		if name == "" {
			name = notAvailableName
		}
		href := "/talents/" + st.ID
		if fullEnc != "" {
			href += "?b=" + fullEnc
		}
		plan.Siblings = append(plan.Siblings, SiblingBuildVM{
			TabID: st.ID,
			Name:  name,
			Spent: spent,
			Href:  href,
		})
	}
	sort.SliceStable(plan.Siblings, func(i, j int) bool {
		return numericIDLess(plan.Siblings[i].TabID, plan.Siblings[j].TabID)
	})
	if dropped > 0 {
		plan.Notice = buildNoticeText
	}
	return plan
}
