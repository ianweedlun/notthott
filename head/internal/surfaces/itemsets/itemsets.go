package itemsets

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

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
	Browse(ctx context.Context, f oracle2.ItemSetBrowseFilter) (oracle2.ItemSetBrowseResult, error)
	Detail(ctx context.Context, id string) (*oracle2.ItemSetRecord, error)
	Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error)
}

type itemIconQuerier interface {
	MemberIcons(ctx context.Context, itemIDs []int64) (map[int64]int64, error)
}

type poolQuerier struct{ pool *pgxpool.Pool }

func (q poolQuerier) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.QueryBuildMeta(ctx, q.pool)
}

func (q poolQuerier) Browse(ctx context.Context, f oracle2.ItemSetBrowseFilter) (oracle2.ItemSetBrowseResult, error) {
	return oracle2.QueryItemSetsBrowse(ctx, q.pool, f)
}

func (q poolQuerier) Detail(ctx context.Context, id string) (*oracle2.ItemSetRecord, error) {
	return oracle2.QueryItemSetRecord(ctx, q.pool, id)
}

func (q poolQuerier) Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error) {
	return oracle2.QueryEntityStatements(ctx, q.pool, "item_set", id)
}

func (q poolQuerier) MemberIcons(ctx context.Context, itemIDs []int64) (map[int64]int64, error) {
	if len(itemIDs) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(itemIDs))
	seen := make(map[int64]struct{}, len(itemIDs))
	for _, id := range itemIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.pool.Query(ctx, `
		SELECT entity_id, value_json::text
		FROM public.v_field_provenance
		WHERE kind = 'item' AND property = 'icon_id' AND entity_id = ANY($1)
	`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]int64, len(ids))
	for rows.Next() {
		var eid, valJSON string
		if err := rows.Scan(&eid, &valJSON); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		var iconID int64
		if json.Unmarshal([]byte(valJSON), &iconID) == nil && iconID > 0 {
			out[id] = iconID
		}
	}
	return out, rows.Err()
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

// Routes exports the item-sets surface routes (browse, deep record URL).
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/item-sets", Handler: handleBrowse},
		{Method: http.MethodGet, Pattern: "/item-sets/{id}", Handler: handleDetail},
	}
}

type FilterControl struct {
	Param      string
	Label      string
	Type       string // "text" | "select"
	Value      string
	EmptyLabel string
	Options    []oracle2.SelectOption
}

type BrowseItem struct {
	ID              string
	Name            string
	Href            string
	PiecesText      string
	SkillText       string
	IconID          *int64
	SetDiffStatus   string
	SetDiffBadge    string
	SetDiffBadgeCSS string
}

type BrowseViewModel struct {
	Controls   []FilterControl
	HasFilters bool
	Items      []BrowseItem
	Total      int64
	Page       int
	PageSize   int
	Start      int64
	End        int64
	PrevHref   string
	NextHref   string
}

type MemberVM struct {
	ID     string
	Name   string
	Href   string
	IconID int64
}

type BonusSpellVM struct {
	ID   string
	Name string
	Href string
}

type BonusVM struct {
	Threshold int64
	Spells    []BonusSpellVM
}

type FieldVM struct {
	Property string
	Label    string
	Text     string
	Status   string
	HasProv  bool
	ProvRow  oracle2.FieldRow
	Stmts    []oracle2.StatementRow
}

type DetailViewModel struct {
	ID             string
	Name           string
	RequiredSkill  string
	MemberCount    int
	IconID         *int64
	Members        []MemberVM
	MembersEmpty   bool
	Bonuses        []BonusVM
	BonusesEmpty   bool
	Fields         []FieldVM
	FieldsHeading  string
	JSONHref       string
	TargetBuild    string
	StatementCount int64
	SetDiff        *SetDiffDetailVM
}

func parseFilter(r *http.Request) (oracle2.ItemSetBrowseFilter, error) {
	q := r.URL.Query()
	f := oracle2.ItemSetBrowseFilter{
		Query:    strings.TrimSpace(q.Get("q")),
		Skill:    strings.TrimSpace(q.Get("skill")),
		Page:     1,
		PageSize: 50,
	}
	if rawQ := q.Get("q"); strings.ContainsRune(rawQ, 0) || !utf8.ValidString(rawQ) {
		return f, fmt.Errorf("invalid search query text")
	}
	if f.Skill != "" {
		if _, err := strconv.Atoi(f.Skill); err != nil {
			return f, fmt.Errorf("invalid skill filter: %q", f.Skill)
		}
	}
	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return f, fmt.Errorf("invalid page %q", raw)
		}
		f.Page = v
	}
	if raw := strings.TrimSpace(q.Get("page_size")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 100 {
			return f, fmt.Errorf("invalid page_size %q", raw)
		}
		f.PageSize = v
	}
	return f, nil
}

func buildControls(res oracle2.ItemSetBrowseResult, f oracle2.ItemSetBrowseFilter) ([]FilterControl, bool) {
	controls := []FilterControl{{Param: "q", Label: "Name", Type: "text", Value: f.Query}}
	if len(res.SkillOptions) > 0 {
		opts := make([]oracle2.SelectOption, 0, len(res.SkillOptions))
		for _, sk := range res.SkillOptions {
			opts = append(opts, oracle2.SelectOption{Value: strconv.FormatInt(sk, 10), Label: "Skill " + strconv.FormatInt(sk, 10)})
		}
		controls = append(controls, FilterControl{Param: "skill", Label: "Required skill", Type: "select", Value: f.Skill, Options: opts})
	}
	has := false
	for _, c := range controls {
		if c.Value != "" {
			has = true
			break
		}
	}
	return controls, has
}

// itemSetLastPage is the number of the last page for a total/page-size pair.
// An empty index still has a valid page 1 (matching the API last_page rule).
func itemSetLastPage(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

func browseHref(f oracle2.ItemSetBrowseFilter, page int) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Skill != "" {
		v.Set("skill", f.Skill)
	}
	v.Set("page", strconv.Itoa(page))
	if f.PageSize != 50 {
		v.Set("page_size", strconv.Itoa(f.PageSize))
	}
	return "/item-sets?" + v.Encode()
}

func buildBrowseVM(res oracle2.ItemSetBrowseResult, f oracle2.ItemSetBrowseFilter, classSlug string) BrowseViewModel {
	controls, hasFilters := buildControls(res, f)
	if classSlug != "" {
		hasFilters = true
	}
	controls = append(controls, classSelectControl(classSlug))
	items := make([]BrowseItem, 0, len(res.Rows))
	for _, row := range res.Rows {
		// Columnar cells: the piece count and required-skill value each get
		// their own numeric column; an absent or zero required skill is an
		// empty dash instead of a repeated "skill 0" suffix on every row.
		skillText := "–"
		if row.RequiredSkill != nil && *row.RequiredSkill > 0 {
			skillText = strconv.FormatInt(*row.RequiredSkill, 10)
		}
		bi := BrowseItem{
			ID:         row.ID,
			Name:       row.Name,
			Href:       "/item-sets/" + url.PathEscape(row.ID),
			PiecesText: render.FormatInt(row.MemberCount),
			SkillText:  skillText,
			IconID:     row.IconID,
		}
		if sid, err := strconv.ParseInt(row.ID, 10, 64); err == nil {
			if info, ok := LookupSetClassicDiff(sid); ok {
				bi.SetDiffStatus = info.Status
				bi.SetDiffBadge, bi.SetDiffBadgeCSS = setDiffBadge(info.Status)
			}
		}
		items = append(items, bi)
	}
	start, end := int64(0), int64(0)
	if len(items) > 0 {
		start = int64(res.Page-1)*int64(res.PageSize) + 1
		end = start + int64(len(items)) - 1
	}
	vm := BrowseViewModel{
		Controls: controls, HasFilters: hasFilters, Items: items,
		Total: res.Total, Page: res.Page, PageSize: res.PageSize,
		Start: start, End: end,
	}
	if res.Page > 1 {
		vm.PrevHref = browseHrefClass(f, classSlug, res.Page-1)
	}
	if int64(res.Page*res.PageSize) < res.Total {
		vm.NextHref = browseHrefClass(f, classSlug, res.Page+1)
	}
	return vm
}

func handleBrowse(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	classSlug, err := parseClassParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	setDiff, err := ValidateSetDiffStatus(r.URL.Query().Get("set_diff"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	requestedPage := f.Page
	queryFilter := f
	if platform.PageOffsetOverflows(requestedPage, f.PageSize) {
		queryFilter.Page = 1
	}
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
	res, err := func() (oracle2.ItemSetBrowseResult, error) {
		pool := platform.PoolFromContext(r.Context())
		_, hasCustomQuerier := querier(r.Context())
		if setDiff != "" {
			if pool != nil && !hasCustomQuerier {
				return browseItemSetsWithSetDiff(r.Context(), pool, queryFilter, setDiff, classSlug)
			}
			r0, berr := q.Browse(r.Context(), queryFilter)
			if berr != nil {
				return r0, berr
			}
			return filterStubRowsBySetDiff(r0, setDiff), nil
		}
		if classSlug != "" && pool != nil {
			return browseItemSetsWithClass(r.Context(), pool, queryFilter, classBitForSlug(classSlug))
		}
		return q.Browse(r.Context(), queryFilter)
	}()
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	// Out-of-range pages get the honest 404 out-of-range state instead of the
	// ordinary zero-results empty state (which would falsely claim the export
	// holds no item sets).
	lastPage := itemSetLastPage(res.Total, res.PageSize)
	if requestedPage > lastPage {
		hasFilters := f.Query != "" || f.Skill != "" || classSlug != "" || setDiff != ""
		validHref := withSetDiffQuery(browseHrefClass(f, classSlug, lastPage), setDiff)
		pageMeta := render.PageMeta{Title: "Item sets", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		if r.Header.Get("HX-Request") == "true" {
			_ = OutOfRangeResults(requestedPage, lastPage, validHref, res.Total > 0, hasFilters).Render(r.Context(), w)
			return
		}
		_ = OutOfRangePage(pageMeta, requestedPage, lastPage, validHref, res.Total > 0, hasFilters).Render(r.Context(), w)
		return
	}
	vm := buildBrowseVM(res, f, classSlug)
	applySetDiffBrowseVM(&vm, f, classSlug, setDiff)
	pageMeta := render.PageMeta{Title: "Item sets", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Header.Get("HX-Request") == "true" {
		if err := BrowseResultsFragment(vm).Render(r.Context(), w); err != nil {
			http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
		}
		return
	}
	if err := BrowsePage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func handleDetail(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(platform.URLParam(r, "id"))
	if id == "" {
		http.Error(w, "Invalid item-set ID.", http.StatusBadRequest)
		return
	}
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
	rec, err := q.Detail(r.Context(), id)
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if rec == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = NotFoundPage(render.PageMeta{Title: "Item set not available", Build: meta.TargetBuild, StatementCount: meta.StatementCount}, id).Render(r.Context(), w)
		return
	}
	stmts, err := q.Statements(r.Context(), id)
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	var memberIcons map[int64]int64
	if iq, ok := q.(itemIconQuerier); ok && len(rec.Members) > 0 {
		ids := make([]int64, 0, len(rec.Members))
		for _, m := range rec.Members {
			ids = append(ids, m.ID)
		}
		if icons, err := iq.MemberIcons(r.Context(), ids); err == nil {
			memberIcons = icons
		}
	}
	vm := buildDetailVM(rec, meta, stmts, memberIcons)
	title := vm.Name
	if title == "" {
		title = "Item set #" + id
	}
	pageMeta := render.PageMeta{Title: title, Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DetailPage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func buildDetailVM(rec *oracle2.ItemSetRecord, meta oracle2.BuildMeta, stmts []oracle2.StatementRow, memberIcons map[int64]int64) DetailViewModel {
	vm := DetailViewModel{
		ID:             rec.ID,
		Name:           rec.Name,
		TargetBuild:    meta.TargetBuild,
		StatementCount: meta.StatementCount,
		JSONHref:       "/api/v1/item-sets/" + rec.ID,
		FieldsHeading:  "Fields & provenance",
		SetDiff:        buildSetDiffDetailVM(rec.ID),
	}
	stmtsByProp := make(map[string][]oracle2.StatementRow)
	for _, st := range stmts {
		stmtsByProp[st.Property] = append(stmtsByProp[st.Property], st)
	}
	if rec.RequiredSkill != nil {
		vm.RequiredSkill = strconv.FormatInt(*rec.RequiredSkill, 10)
	}
	vm.IconID = rec.IconID
	vm.MemberCount = len(rec.Members)
	for _, m := range rec.Members {
		name := ""
		if m.Name != nil {
			name = *m.Name
		}
		vm.Members = append(vm.Members, MemberVM{
			ID:     strconv.FormatInt(m.ID, 10),
			Name:   name,
			Href:   "/items/" + strconv.FormatInt(m.ID, 10),
			IconID: memberIcons[m.ID],
		})
	}
	vm.MembersEmpty = len(vm.Members) == 0
	for _, b := range rec.Bonuses {
		bvm := BonusVM{Threshold: b.Threshold}
		for _, sp := range b.Spells {
			name := ""
			if sp.Name != nil {
				name = *sp.Name
			}
			bvm.Spells = append(bvm.Spells, BonusSpellVM{ID: strconv.FormatInt(sp.ID, 10), Name: name, Href: "/spells/" + strconv.FormatInt(sp.ID, 10)})
		}
		vm.Bonuses = append(vm.Bonuses, bvm)
	}
	vm.BonusesEmpty = len(vm.Bonuses) == 0

	for _, r := range rec.Fields {
		text, status := formatFieldValue(r)
		vm.Fields = append(vm.Fields, FieldVM{
			Property: r.Property,
			Label:    itemSetPropLabel(r.Property),
			Text:     text,
			Status:   status,
			HasProv:  true,
			ProvRow:  r,
			Stmts:    stmtsByProp[r.Property],
		})
	}
	return vm
}

// iconIDValue dereferences an optional icon id, returning 0 when absent.
func iconIDValue(p *int64) int64 {
	if p == nil || *p <= 0 {
		return 0
	}
	return *p
}

func itemSetPropLabel(prop string) string {
	switch prop {
	case "name":
		return "Name"
	case "required_skill":
		return "Required skill"
	case "required_skill_rank":
		return "Required skill rank"
	case "icon_id":
		return "Icon ID"
	case "members":
		return "Members"
	case "bonuses":
		return "Bonuses"
	}
	return prop
}

func formatFieldValue(r oracle2.FieldRow) (string, string) {
	if r.ValueJSON == "" || r.ValueJSON == "null" {
		return "", "missing"
	}
	if summary, ok := formatStructuredFieldCell(r.Property, r.ValueJSON); ok {
		return summary, "present"
	}
	s, ok := oracle2.DecodeJSONString(r.ValueJSON)
	if !ok {
		return "", "missing"
	}
	if s == "" {
		return "", "empty"
	}
	return s, "present"
}

// itemSetStructuredCell is the minimal typed shape parsed from the members and
// bonuses array payloads summarized in the Fields table.
type itemSetStructuredCell struct {
	Name      *string `json:"name"`
	Threshold *int64  `json:"threshold"`
}

// formatStructuredFieldCell renders an honest count summary for the structured
// array properties instead of the serialized JSON; the raw payload stays in the
// row's provenance drawer. ok=false keeps the scalar fallback unchanged.
func formatStructuredFieldCell(property, raw string) (string, bool) {
	switch property {
	case "members", "bonuses":
	default:
		return "", false
	}
	var rows []itemSetStructuredCell
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return "", false
	}
	if property == "members" {
		named := 0
		for _, m := range rows {
			if m.Name != nil && *m.Name != "" {
				named++
			}
		}
		s := fmt.Sprintf("%d members listed", len(rows))
		if named != len(rows) {
			s += fmt.Sprintf(" · %d named", named)
		}
		return s, true
	}
	s := fmt.Sprintf("%d set bonuses", len(rows))
	first, hasFirst := int64(0), false
	for _, b := range rows {
		if b.Threshold != nil && (!hasFirst || *b.Threshold < first) {
			first, hasFirst = *b.Threshold, true
		}
	}
	if hasFirst {
		s += fmt.Sprintf(" (first at %d pieces)", first)
	}
	return s, true
}
