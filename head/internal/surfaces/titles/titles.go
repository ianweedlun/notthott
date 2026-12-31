// Package titles serves the /titles browse index and /titles/{id} detail pages
// over the canonical `title` statement kind (client export build 1.60.1.71619).
//
// Statements held for `title` (measured on live prod, read-only):
//   - name (raw CharTitles.Name_lang, 41/41) — the "%s" character-name
//     placeholder is rendered verbatim inside a code/mono span; personalization
//     escapes never receive invented values;
//   - name_alt (raw CharTitles.Name1_lang where it differs, 1 row: title 1312);
//   - mask_id (41/41);
//   - flags (28/41; 0 on the rest).
//
// CharTitles in this build holds NO AssignedByQuestID or other quest/unlock
// column, and no other held statement kind links a title to a quest. The
// how-to-earn column therefore renders the honest gap ("not recorded") and no
// quest link is fabricated. Grouping/filtering beyond the house name search is
// unsupported by the held data and is not offered.
package titles

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	kindTitle          = "title"
	notAvailableName   = "(name not available)"
	titlesDefaultSize  = 50
	howToEarnNotHeld   = "How to earn: not recorded"
	howToEarnDetailGap = "Not recorded in the pinned client export. Build 1.60.1.71619 CharTitles holds no quest, achievement or unlock column, so no quest link can be shown here — nothing is guessed."
)

// Querier is the statement-model surface this package reads.
type Querier interface {
	BuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	Titles(ctx context.Context) ([]TitleRecord, error)
	Title(ctx context.Context, id string) (*TitleRecord, error)
	Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error)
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

// Routes exports the titles surface routes (browse index + title detail page).
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/titles", Handler: handleBrowse},
		{Method: http.MethodGet, Pattern: "/titles/{id}", Handler: handleDetail},
	}
}

// TitleRecord is one title entity with its parsed statement values and rows.
type TitleRecord struct {
	ID       string
	Name     string
	NameAlt  string
	MaskID   string
	Flags    int64
	FlagsSet bool
	Fields   []oracle2.FieldRow
}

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

func (q poolQuerier) Titles(ctx context.Context) ([]TitleRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'title' ORDER BY entity_id, property`)
	if err != nil {
		return nil, err
	}
	byID := make(map[string][]oracle2.FieldRow)
	for _, r := range rows {
		byID[r.EntityID] = append(byID[r.EntityID], r)
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.SliceStable(ids, func(i, j int) bool { return numericIDLess(ids[i], ids[j]) })
	out := make([]TitleRecord, 0, len(ids))
	for _, id := range ids {
		out = append(out, buildTitleRecord(id, byID[id]))
	}
	return out, nil
}

func (q poolQuerier) Title(ctx context.Context, id string) (*TitleRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'title' AND entity_id = $1 ORDER BY property`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	rec := buildTitleRecord(id, rows)
	return &rec, nil
}

func (q poolQuerier) Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error) {
	return oracle2.QueryEntityStatements(ctx, q.pool, kindTitle, id)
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

func buildTitleRecord(id string, rows []oracle2.FieldRow) TitleRecord {
	rec := TitleRecord{ID: id, Fields: rows}
	for _, r := range rows {
		switch r.Property {
		case "name":
			rec.Name = jsonString(r.ValueJSON)
		case "name_alt":
			rec.NameAlt = jsonString(r.ValueJSON)
		case "mask_id":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.MaskID = strconv.FormatInt(v, 10)
			}
		case "flags":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.Flags = v
				rec.FlagsSet = true
			}
		}
	}
	return rec
}

func numericIDLess(a, b string) bool {
	ai, aerr := strconv.ParseInt(a, 10, 64)
	bi, berr := strconv.ParseInt(b, 10, 64)
	if aerr == nil && berr == nil {
		return ai < bi
	}
	return a < b
}

func displayName(name string) string {
	return cleanTitleDisplay(name)
}

// cleanTitleDisplay turns a raw CharTitles name into a player-readable label:
// the "%s" personalization token is stripped, whitespace collapsed, and
// leading/trailing orphan punctuation trimmed. No character name is invented.
// Measured raw shapes on the pinned build: "Bloodsail Admiral %s" ->
// "Bloodsail Admiral"; "%s of the Magram" -> "of the Magram";
// "%s the Alchemist" -> "the Alchemist"; "Private %s" -> "Private";
// "[DNT] Test %s" -> "[DNT] Test". The raw strings stay available verbatim in
// the /titles "Raw game title strings" drawer and the provenance drawers.
func cleanTitleDisplay(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return notAvailableName
	}
	s := strings.Join(strings.Fields(strings.ReplaceAll(raw, "%s", " ")), " ")
	s = strings.Trim(s, " 	\n\r,;:-–—·_/")
	if s == "" {
		return notAvailableName
	}
	return s
}

// splitPercent splits a raw client title on the "%s" character-name placeholder.
// The returned slice always has len(parts) == number of placeholders + 1; the
// placeholder itself is never substituted or decoded.
func splitPercent(name string) []string {
	return strings.Split(name, "%s")
}

// TitleText renders a raw client title, keeping the "%s" character-name
// placeholder verbatim inside a code/mono span (never substituted, never
// decoded into an invented personalization value). Every non-placeholder byte
// is HTML-escaped first; the span carries no inserted whitespace.
func TitleText(name string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		parts := splitPercent(name)
		var b strings.Builder
		for i, part := range parts {
			if i > 0 {
				b.WriteString(`<code class="font-mono text-xs">%s</code>`)
			}
			b.WriteString(html.EscapeString(part))
		}
		_, err := io.WriteString(w, b.String())
		return err
	})
}

// TitleBracket renders the house [Name] link text around a raw client title.
func TitleBracket(name string) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if _, err := io.WriteString(w, "["); err != nil {
			return err
		}
		if err := TitleText(name).Render(ctx, w); err != nil {
			return err
		}
		_, err := io.WriteString(w, "]")
		return err
	})
}

// decodeTitleFlags decodes CharTitles.Flags using the pinned export's WoWDBDefs
// definition: &1 npc-only, &4 suppress earned/lost chat message.
func decodeTitleFlags(v int64) string {
	if v == 0 {
		return "No flags"
	}
	var parts []string
	if v&1 != 0 {
		parts = append(parts, "NPC only")
	}
	if v&4 != 0 {
		parts = append(parts, "Earned/lost chat message suppressed")
	}
	if rest := v &^ int64(1|4); rest != 0 {
		parts = append(parts, fmt.Sprintf("Unknown flag bits %d", rest))
	}
	if len(parts) == 0 {
		return "No flags"
	}
	return strings.Join(parts, " · ")
}

// BrowseFilter is the /titles query filter (q and page only).
type BrowseFilter struct {
	Query string
	Page  int
}

// BrowseViewModel is the /titles index view model.
type BrowseViewModel struct {
	Query      string
	HasFilters bool
	Items      []TitleVM
	Total      int64
	TotalAll   int
	Page       int
	PageSize   int
	Start      int
	End        int
	PrevHref   string
	NextHref   string
}

// TitleVM is one title row on the browse index.
type TitleVM struct {
	ID          string
	Href        string
	Name        string
	DisplayName string
}

// FieldVM is one human-labelled statement row with its provenance drawer.
type FieldVM struct {
	Property    string
	Label       string
	ValueText   string
	Status      string
	MonoPercent bool
	ProvRow     oracle2.FieldRow
	Stmts       []oracle2.StatementRow
}

// DetailViewModel is the /titles/{id} view model.
type DetailViewModel struct {
	ID             string
	Name           string
	DisplayName    string
	MaskID         string
	FlagsText      string
	HowToEarnGap   string
	Fields         []FieldVM
	TargetBuild    string
	StatementCount int64
}

func parseBrowseFilter(r *http.Request) (BrowseFilter, error) {
	q := r.URL.Query()
	f := BrowseFilter{Page: 1}
	f.Query = strings.TrimSpace(q.Get("q"))
	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return f, fmt.Errorf("invalid page %q", raw)
		}
		f.Page = v
	}
	return f, nil
}

func browseHref(f BrowseFilter, page int) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	qs := v.Encode()
	if qs == "" {
		return "/titles"
	}
	return "/titles?" + qs
}

func lastPageFor(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

func buildBrowseVM(recs []TitleRecord, f BrowseFilter) BrowseViewModel {
	filtered := make([]TitleVM, 0, len(recs))
	queryLower := strings.ToLower(f.Query)
	for _, rec := range recs {
		if queryLower != "" {
			hay := strings.ToLower(cleanTitleDisplay(rec.Name) + " " + cleanTitleDisplay(rec.NameAlt))
			if !strings.Contains(hay, queryLower) {
				continue
			}
		}
		filtered = append(filtered, TitleVM{
			ID:          rec.ID,
			Href:        "/titles/" + rec.ID,
			Name:        rec.Name,
			DisplayName: displayName(rec.Name),
		})
	}
	vm := BrowseViewModel{
		Query:      f.Query,
		HasFilters: f.Query != "",
		Total:      int64(len(filtered)),
		TotalAll:   len(recs),
		Page:       f.Page,
		PageSize:   titlesDefaultSize,
	}
	lastPage := lastPageFor(vm.Total, vm.PageSize)
	if f.Page > lastPage {
		return vm
	}
	startIdx := (f.Page - 1) * vm.PageSize
	endIdx := startIdx + vm.PageSize
	if endIdx > len(filtered) {
		endIdx = len(filtered)
	}
	if startIdx > len(filtered) {
		startIdx = len(filtered)
	}
	vm.Items = filtered[startIdx:endIdx]
	if len(vm.Items) > 0 {
		vm.Start = startIdx + 1
		vm.End = endIdx
	}
	if f.Page > 1 {
		vm.PrevHref = browseHref(f, f.Page-1)
	}
	if f.Page < lastPage {
		vm.NextHref = browseHref(f, f.Page+1)
	}
	return vm
}

func handleBrowse(w http.ResponseWriter, r *http.Request) {
	filter, err := parseBrowseFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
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
	recs, err := q.Titles(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	vm := buildBrowseVM(recs, filter)
	lastPage := lastPageFor(vm.Total, vm.PageSize)
	if filter.Page > lastPage {
		pageMeta := render.PageMeta{Title: "Titles", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = OutOfRangePage(pageMeta, filter.Page, lastPage, browseHref(filter, lastPage), vm.TotalAll > 0, vm.HasFilters).Render(r.Context(), w)
		return
	}
	pageMeta := render.PageMeta{Title: "Titles", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := BrowsePage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func handleDetail(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(platform.URLParam(r, "id"))
	idVal, err := strconv.ParseInt(rawID, 10, 64)
	if rawID == "" || err != nil {
		http.Error(w, "Invalid title ID.", http.StatusBadRequest)
		return
	}
	id := strconv.FormatInt(idVal, 10)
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
	rec, err := q.Title(r.Context(), id)
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if rec == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		pageMeta := render.PageMeta{Title: "Title not available", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		_ = NotFoundPage(pageMeta, id).Render(r.Context(), w)
		return
	}
	stmts, err := q.Statements(r.Context(), id)
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	vm := buildDetailVM(rec, meta, stmts)
	pageMeta := render.PageMeta{Title: vm.DisplayName, Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DetailPage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func buildDetailVM(rec *TitleRecord, meta oracle2.BuildMeta, stmts []oracle2.StatementRow) DetailViewModel {
	vm := DetailViewModel{
		ID:             rec.ID,
		Name:           rec.Name,
		DisplayName:    displayName(rec.Name),
		MaskID:         rec.MaskID,
		HowToEarnGap:   howToEarnDetailGap,
		TargetBuild:    meta.TargetBuild,
		StatementCount: meta.StatementCount,
	}
	if rec.FlagsSet {
		vm.FlagsText = decodeTitleFlags(rec.Flags)
	}
	stmtsByProp := make(map[string][]oracle2.StatementRow)
	for _, st := range stmts {
		stmtsByProp[st.Property] = append(stmtsByProp[st.Property], st)
	}
	for _, r := range rec.Fields {
		f := FieldVM{
			Property: r.Property,
			Label:    titleFieldLabel(r.Property),
			ProvRow:  r,
			Stmts:    stmtsByProp[r.Property],
		}
		switch r.Property {
		case "name":
			// Player-facing value is the clean display label; the raw client
			// string (with the "%s" token) stays verbatim in the provenance
			// drawer below this row.
			f.ValueText = cleanTitleDisplay(rec.Name)
			f.Status = "present"
			if rec.Name == "" {
				f.ValueText = "empty — no CharTitles.Name_lang value"
				f.Status = "empty"
			}
		case "name_alt":
			f.ValueText = cleanTitleDisplay(rec.NameAlt)
			f.Status = "present"
			if rec.NameAlt == "" {
				f.ValueText = "empty — no alternate name"
				f.Status = "empty"
			}
		case "mask_id":
			f.ValueText = rec.MaskID
			if f.ValueText == "" {
				f.ValueText = r.ValueJSON
			}
			f.Status = "present"
		case "flags":
			f.ValueText = decodeTitleFlags(rec.Flags)
			f.Status = "present"
		default:
			f.ValueText, f.Status = plainFieldValue(r)
		}
		vm.Fields = append(vm.Fields, f)
	}
	return vm
}

func plainFieldValue(r oracle2.FieldRow) (string, string) {
	if r.ValueJSON == "" || r.ValueJSON == "null" {
		return "missing", "missing"
	}
	s, ok := oracle2.DecodeJSONString(r.ValueJSON)
	if !ok {
		return r.ValueJSON, "present"
	}
	if s == "" {
		return "empty", "empty"
	}
	return s, "present"
}

func titleFieldLabel(prop string) string {
	switch prop {
	case "name":
		return "Name"
	case "name_alt":
		return "Alternate name"
	case "mask_id":
		return "Title mask"
	case "flags":
		return "Flags"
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
