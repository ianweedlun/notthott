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
}

// TierRowVM is one tier row on the tree grid (columns 0..3).
type TierRowVM struct {
	Tier  int
	Cells [4][]TalentVM
}

// TreeViewModel is the /talents/{tabID} tree page view model.
type TreeViewModel struct {
	TabID       string
	TabName     string
	ClassName   string
	TalentCount int
	Tiers       []TierRowVM
	Empty       bool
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

func buildTreeVM(tab *TabRecord, talents []TalentRecord, icons map[string]int64) TreeViewModel {
	tabName := tab.Name
	if tabName == "" {
		tabName = notAvailableName
	}
	vm := TreeViewModel{
		TabID:       tab.ID,
		TabName:     tabName,
		ClassName:   tab.ClassName,
		TalentCount: len(talents),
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
		tvm := TalentVM{
			ID:          t.ID,
			DisplayName: displayName(t.Name),
			SpellID:     t.SpellID,
			IconID:      icons[t.SpellID],
			MaxRank:     maxRank,
			Pips:        strings.Repeat("●", maxRank),
			PrereqText:  prereqText(t.Prereqs, t.PrereqNames),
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
	vm := buildTreeVM(tab, talents, icons)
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
