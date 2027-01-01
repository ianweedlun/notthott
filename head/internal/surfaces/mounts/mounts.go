// Package mounts serves the /mounts browse index and /mounts/{id} detail pages
// over the canonical `mount` statement kind (client export build 1.60.1.71619).
//
// Every displayed value is a statement from public.v_field_provenance (or a
// documented derivation of one):
//   - name = SpellName.Name_lang of source_spell_id (5 mounts hold an explicit
//     empty string and render the house "(name not available)" state);
//   - source_text / description are explicit empty strings on all 144 mounts
//     in this build (rendered as honest empty states);
//   - icon = spell icon_id statement of source_spell_id, resolved against the
//     self-hosted icon sidecar (a missing sidecar PNG renders an honest
//     placeholder tile with no <img>, mirroring the browse-icon contract);
//   - speed = read from the PG Assertion Ledger (public.statement_assertions
//     kind='mount_type', property='speed', origin_key='client-db2-mount-speed',
//     rank='preferred', layer='client', keyed by MountTypeID). When the
//     Ledger holds no row (or the lookup fails) no speed is rendered.
//     Mount type 485 lists both percentages, rendered as
//     "+100% (or +60%)".
package mounts

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	kindMount         = "mount"
	notAvailableName  = "(name not available)"
	mountsDefaultSize = 50
)

// iconDir is the self-hosted icon sidecar directory (same default as the
// server's --icons-dir flag). It is only read to decide whether an <img> can
// be served (HTTP 200); a missing PNG renders the honest placeholder tile.
var iconDir = func() string {
	if v := strings.TrimSpace(os.Getenv("NOTTHOTT_ICONS_DIR")); v != "" {
		return v
	}
	return "/home/ian/notthott-icons"
}()

func iconSidecarPresent(id int64) bool {
	if id <= 0 {
		return false
	}
	info, err := os.Stat(filepath.Join(iconDir, fmt.Sprintf("%d.png", id)))
	return err == nil && !info.IsDir()
}

// MountSpeed is the flat mounted-speed percentage for one MountTypeID,
// stored in the PG Assertion Ledger as {"primary":…,"alt":…}.
// Primary is the mount type's aura percentage; Alt is a second percentage
// where the Ledger lists one (mount type 485 only).
type MountSpeed struct {
	Primary int `json:"primary"`
	Alt     int `json:"alt"`
}

type mountSpeed = MountSpeed

func speedTextFrom(speeds map[string]mountSpeed, typeID string) string {
	sp, ok := speeds[typeID]
	if !ok {
		return ""
	}
	if sp.Alt > 0 && sp.Alt != sp.Primary {
		return fmt.Sprintf("+%d%% (or +%d%%)", sp.Primary, sp.Alt)
	}
	return fmt.Sprintf("+%d%%", sp.Primary)
}

func speedMatchesFrom(speeds map[string]mountSpeed, typeID, want string) bool {
	if want == "" {
		return true
	}
	sp, ok := speeds[typeID]
	if !ok {
		return false
	}
	n, err := strconv.Atoi(want)
	if err != nil {
		return false
	}
	return sp.Primary == n || sp.Alt == n
}

// Querier is the statement-model surface this package reads. Production wires
// a pool-backed implementation; tests inject a stub so the HTML contract can
// be asserted without a database.
type Querier interface {
	BuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	Mounts(ctx context.Context) ([]MountRecord, error)
	Mount(ctx context.Context, id string) (*MountRecord, error)
	SpellIcons(ctx context.Context, spellIDs []string) (map[string]int64, error)
	Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error)
}

// spellPresenceQuerier is an optional extension a Querier may implement to
// report whether a source spell exists in the spell model. The detail
// handler uses it (when available) to suppress dead /spells/<id> links for
// mounts whose source_spell_id has no spell rows. Queriers that do not
// implement it (existing test stubs) keep the previous always-link behavior.
type spellPresenceQuerier interface {
	SpellPresent(ctx context.Context, spellID string) (bool, error)
}

// mountSpeedQuerier is an optional extension returning MountType speed percentages
// from PostgreSQL (Ledger mount_type.speed assertions). Production poolQuerier
// implements it via indexed SQL; test stubs that do not implement it yield no speed text.
type mountSpeedQuerier interface {
	MountSpeeds(ctx context.Context) (map[string]MountSpeed, error)
}

// resolveMountSpeeds loads MountType speeds once per request from the
// optional mountSpeedQuerier extension. A lookup error (Ledger temporarily
// unavailable) degrades to no speed text rather than failing the page.
func resolveMountSpeeds(ctx context.Context, q Querier) map[string]mountSpeed {
	if sq, ok := q.(mountSpeedQuerier); ok {
		speeds, err := sq.MountSpeeds(ctx)
		if err != nil {
			log.Printf("mounts: mount speeds unavailable: %v", err)
			return map[string]mountSpeed{}
		}
		if speeds != nil {
			return speeds
		}
	}
	return map[string]mountSpeed{}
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

// Routes exports the mounts surface routes (browse index + mount detail page).
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/mounts", Handler: handleBrowse},
		{Method: http.MethodGet, Pattern: "/mounts/{id}", Handler: handleDetail},
	}
}

// MountRecord is one mount entity with its parsed statement values and rows.
type MountRecord struct {
	ID            string
	Name          string
	SourceSpellID string
	MountTypeID   string
	SourceText    string
	Fields        []oracle2.FieldRow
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

func (q poolQuerier) Mounts(ctx context.Context) ([]MountRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'mount' ORDER BY entity_id, property`)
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
	out := make([]MountRecord, 0, len(ids))
	for _, id := range ids {
		out = append(out, buildMountRecord(id, byID[id]))
	}
	return out, nil
}

func (q poolQuerier) Mount(ctx context.Context, id string) (*MountRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'mount' AND entity_id = $1 ORDER BY property`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	rec := buildMountRecord(id, rows)
	return &rec, nil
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

func (q poolQuerier) Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error) {
	return oracle2.QueryEntityStatements(ctx, q.pool, kindMount, id)
}

// SpellPresent reports whether any spell rows exist for spellID in the
// pinned model. It backs the optional spellPresenceQuerier extension.
func (q poolQuerier) SpellPresent(ctx context.Context, spellID string) (bool, error) {
	var present bool
	err := q.pool.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1 FROM public.v_field_provenance
   WHERE kind = 'spell' AND entity_id = $1
)`, spellID).Scan(&present)
	if err != nil {
		return false, fmt.Errorf("query spell presence: %w", err)
	}
	return present, nil
}

// MountSpeeds returns MountType speed percentages from the PG Assertion
// Ledger (kind='mount_type', property='speed'), keyed by MountTypeID
// string. Zero rows yield an empty non-nil map and no error, so pages still
// render (with no speed text) while the Ledger is unloaded.
func (q poolQuerier) MountSpeeds(ctx context.Context) (map[string]mountSpeed, error) {
	rows, err := q.pool.Query(ctx, `
SELECT entity_id, value_json::text
  FROM public.statement_assertions
 WHERE kind = 'mount_type' AND property = 'speed' AND origin_key = 'client-db2-mount-speed'
   AND rank = 'preferred' AND layer = 'client'
 ORDER BY entity_id, assertion_id`)
	if err != nil {
		return nil, fmt.Errorf("query mount speeds: %w", err)
	}
	defer rows.Close()
	out := make(map[string]mountSpeed)
	for rows.Next() {
		var entityID, raw string
		if err := rows.Scan(&entityID, &raw); err != nil {
			return nil, fmt.Errorf("scan mount speed: %w", err)
		}
		var sp mountSpeed
		if err := json.Unmarshal([]byte(raw), &sp); err != nil {
			return nil, fmt.Errorf("decode mount speed for %s: %w", entityID, err)
		}
		out[entityID] = sp
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mount speeds: %w", err)
	}
	return out, nil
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

func jsonIntString(raw string) string {
	if v, ok := jsonInt(raw); ok {
		return strconv.FormatInt(v, 10)
	}
	return ""
}

func buildMountRecord(id string, rows []oracle2.FieldRow) MountRecord {
	rec := MountRecord{ID: id, Fields: rows}
	for _, r := range rows {
		switch r.Property {
		case "name":
			rec.Name = jsonString(r.ValueJSON)
		case "source_spell_id":
			rec.SourceSpellID = jsonIntString(r.ValueJSON)
		case "mount_type_id":
			rec.MountTypeID = jsonIntString(r.ValueJSON)
		case "source_text":
			rec.SourceText = jsonString(r.ValueJSON)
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
	if name == "" {
		return notAvailableName
	}
	return name
}

// BrowseFilter is the /mounts query filter. Only q, speed and page are accepted.
type BrowseFilter struct {
	Query string
	Speed string
	Page  int
}

// SelectOption is one option in a house bfilters select control.
type SelectOption struct {
	Value string
	Label string
}

// BrowseViewModel is the /mounts index view model.
type BrowseViewModel struct {
	Query            string
	Speed            string
	HasFilters       bool
	Items            []MountVM
	Total            int64
	TotalAll         int
	IconCount        int
	SpeedCount       int
	NameEmptyCount   int
	SourceEmptyCount int
	Page             int
	PageSize         int
	Start            int
	End              int
	PrevHref         string
	NextHref         string
	Empty            bool
	SpeedOptions     []SelectOption
}

// MountVM is one mount row (browse) or the detail view model.
type MountVM struct {
	ID            string
	Href          string
	DisplayName   string
	NameEmpty     bool
	IconID        int64
	IconAvailable bool
	SpeedText     string
	SourceText    string
	SourceEmpty   bool
	MountTypeID   string
	Fields        []FieldVM
}

// FieldVM is one human-labelled statement row with its provenance drawer.
type FieldVM struct {
	Property     string
	Label        string
	ValueText    string
	Status       string
	Href         string
	LinkText     string
	DataNotthott string
	ProvRow      oracle2.FieldRow
	Stmts        []oracle2.StatementRow
}

// DetailViewModel is the /mounts/{id} view model.
type DetailViewModel struct {
	ID               string
	DisplayName      string
	NameEmpty        bool
	IconID           int64
	IconAvailable    bool
	SpeedText        string
	MountTypeID      string
	SourceSpellID    string
	SourceSpellHref  string
	SourceSpellLabel string
	SourceText       string
	SourceTextEmpty  bool
	Fields           []FieldVM
	TargetBuild      string
	StatementCount   int64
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
	switch raw := strings.TrimSpace(q.Get("speed")); raw {
	case "", "60", "100":
		f.Speed = raw
	default:
		return f, fmt.Errorf("invalid speed %q", raw)
	}
	return f, nil
}

func mountSpeedOptions() []SelectOption {
	return []SelectOption{
		{Value: "", Label: "Any speed"},
		{Value: "60", Label: "+60% (standard)"},
		{Value: "100", Label: "+100% (epic)"},
	}
}

func browseHref(f BrowseFilter, page int) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Speed != "" {
		v.Set("speed", f.Speed)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	qs := v.Encode()
	if qs == "" {
		return "/mounts"
	}
	return "/mounts?" + qs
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

func buildBrowseVM(recs []MountRecord, icons map[string]int64, speeds map[string]mountSpeed, f BrowseFilter) BrowseViewModel {
	all := make([]MountVM, 0, len(recs))
	iconCount, speedCount := 0, 0
	nameEmptyCount, sourceEmptyCount := 0, 0
	for _, rec := range recs {
		iconID := icons[rec.SourceSpellID]
		avail := iconSidecarPresent(iconID)
		if avail {
			iconCount++
		}
		if rec.Name == "" {
			nameEmptyCount++
		}
		if rec.SourceText == "" {
			sourceEmptyCount++
		}
		sp := speedTextFrom(speeds, rec.MountTypeID)
		if sp != "" {
			speedCount++
		}
		all = append(all, MountVM{
			ID:            rec.ID,
			Href:          "/mounts/" + rec.ID,
			DisplayName:   displayName(rec.Name),
			NameEmpty:     rec.Name == "",
			IconID:        iconID,
			IconAvailable: avail,
			SpeedText:     sp,
			SourceText:    rec.SourceText,
			SourceEmpty:   rec.SourceText == "",
			MountTypeID:   rec.MountTypeID,
		})
	}
	filtered := make([]MountVM, 0, len(all))
	queryLower := strings.ToLower(f.Query)
	for i, vm := range all {
		rec := recs[i]
		if queryLower != "" && !strings.Contains(strings.ToLower(displayName(rec.Name)), queryLower) {
			continue
		}
		if !speedMatchesFrom(speeds, rec.MountTypeID, f.Speed) {
			continue
		}
		filtered = append(filtered, vm)
	}
	vm := BrowseViewModel{
		Query:            f.Query,
		Speed:            f.Speed,
		HasFilters:       f.Query != "" || f.Speed != "",
		Total:            int64(len(filtered)),
		TotalAll:         len(all),
		IconCount:        iconCount,
		SpeedCount:       speedCount,
		NameEmptyCount:   nameEmptyCount,
		SourceEmptyCount: sourceEmptyCount,
		Page:             f.Page,
		PageSize:         mountsDefaultSize,
		SpeedOptions:     mountSpeedOptions(),
	}
	lastPage := lastPageFor(vm.Total, vm.PageSize)
	if f.Page > lastPage {
		vm.Empty = true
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
	vm.Empty = len(vm.Items) == 0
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
	recs, err := q.Mounts(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	spellIDs := make([]string, 0, len(recs))
	for _, rec := range recs {
		if rec.SourceSpellID != "" {
			spellIDs = append(spellIDs, rec.SourceSpellID)
		}
	}
	icons, err := q.SpellIcons(r.Context(), spellIDs)
	if err != nil {
		// Icons are a display-only derivation; a lookup failure leaves
		// placeholders rather than failing an otherwise honest page.
		icons = nil
	}
	// Count filtered total without paginating twice.
	speeds := resolveMountSpeeds(r.Context(), q)
	vm := buildBrowseVM(recs, icons, speeds, filter)
	lastPage := lastPageFor(vm.Total, vm.PageSize)
	if filter.Page > lastPage {
		pageMeta := render.PageMeta{Title: "Mounts", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = OutOfRangePage(pageMeta, filter.Page, lastPage, browseHref(filter, lastPage), vm.TotalAll > 0, vm.HasFilters).Render(r.Context(), w)
		return
	}
	pageMeta := render.PageMeta{Title: "Mounts", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := BrowsePage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func handleDetail(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(platform.URLParam(r, "id"))
	idVal, err := strconv.ParseInt(rawID, 10, 64)
	if rawID == "" || err != nil {
		http.Error(w, "Invalid mount ID.", http.StatusBadRequest)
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
	rec, err := q.Mount(r.Context(), id)
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if rec == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		pageMeta := render.PageMeta{Title: "Mount not available", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		_ = NotFoundPage(pageMeta, id).Render(r.Context(), w)
		return
	}
	stmts, err := q.Statements(r.Context(), id)
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	var icons map[string]int64
	if rec.SourceSpellID != "" {
		if got, ierr := q.SpellIcons(r.Context(), []string{rec.SourceSpellID}); ierr == nil {
			icons = got
		}
	}
	// Suppress the source-spell link when the target spell is absent from
	// the spell model (its /spells/<id> page would 404). Queriers without
	// the optional presence extension keep the previous always-link
	// behavior, and a lookup error also keeps the link rather than
	// suppressing a possibly-valid one.
	sourceSpellPresent := true
	if rec.SourceSpellID != "" && rec.SourceSpellID != "0" {
		if spq, ok := q.(spellPresenceQuerier); ok {
			if present, perr := spq.SpellPresent(r.Context(), rec.SourceSpellID); perr == nil {
				sourceSpellPresent = present
			}
		}
	}
	speeds := resolveMountSpeeds(r.Context(), q)
	vm := buildDetailVM(rec, meta, stmts, icons, speeds, sourceSpellPresent)
	title := vm.DisplayName
	if vm.NameEmpty {
		title = "Mount #" + vm.ID
	}
	pageMeta := render.PageMeta{Title: title, Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DetailPage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func buildDetailVM(rec *MountRecord, meta oracle2.BuildMeta, stmts []oracle2.StatementRow, icons map[string]int64, speeds map[string]mountSpeed, sourceSpellPresent bool) DetailViewModel {
	iconID := icons[rec.SourceSpellID]
	vm := DetailViewModel{
		ID:              rec.ID,
		DisplayName:     displayName(rec.Name),
		NameEmpty:       rec.Name == "",
		IconID:          iconID,
		IconAvailable:   iconSidecarPresent(iconID),
		SpeedText:       speedTextFrom(speeds, rec.MountTypeID),
		MountTypeID:     rec.MountTypeID,
		SourceSpellID:   rec.SourceSpellID,
		SourceText:      rec.SourceText,
		SourceTextEmpty: rec.SourceText == "",
		TargetBuild:     meta.TargetBuild,
		StatementCount:  meta.StatementCount,
	}
	spellLinked := sourceSpellPresent && rec.SourceSpellID != "" && rec.SourceSpellID != "0"
	if spellLinked {
		vm.SourceSpellHref = "/spells/" + rec.SourceSpellID
		if rec.Name != "" {
			vm.SourceSpellLabel = render.BracketName(rec.Name)
		} else {
			vm.SourceSpellLabel = render.BracketName("Spell " + rec.SourceSpellID + " (name not available)")
		}
	}
	stmtsByProp := make(map[string][]oracle2.StatementRow)
	for _, st := range stmts {
		stmtsByProp[st.Property] = append(stmtsByProp[st.Property], st)
	}
	for _, r := range rec.Fields {
		f := FieldVM{
			Property: r.Property,
			Label:    mountFieldLabel(r.Property),
			ProvRow:  r,
			Stmts:    stmtsByProp[r.Property],
		}
		switch r.Property {
		case "source_spell_id":
			if spellLinked {
				f.Href = "/spells/" + rec.SourceSpellID
				f.DataNotthott = "spell:" + rec.SourceSpellID
				if rec.Name != "" {
					f.LinkText = render.BracketName(rec.Name)
				} else {
					f.LinkText = render.BracketName("Spell " + rec.SourceSpellID + " (name not available)")
				}
				f.Status = "present"
			} else if rec.SourceSpellID != "" && rec.SourceSpellID != "0" {
				f.ValueText = "Spell " + rec.SourceSpellID + " (not in model)"
				f.Status = "present"
			} else {
				f.ValueText = "0"
				f.Status = "present"
			}
		case "name":
			if rec.Name == "" {
				f.ValueText = "empty — no SpellName row for the source spell"
				f.Status = "empty"
			} else {
				f.ValueText = rec.Name
				f.Status = "present"
			}
		case "name_lang":
			s := jsonString(r.ValueJSON)
			if s == "" {
				f.ValueText = "empty — no Mount.Name_lang value"
				f.Status = "empty"
			} else {
				f.ValueText = s
				f.Status = "present"
			}
		case "source_text":
			if rec.SourceText == "" {
				f.ValueText = "empty — no acquisition text in client"
				f.Status = "empty"
			} else {
				f.ValueText = rec.SourceText
				f.Status = "present"
			}
		case "description":
			s := jsonString(r.ValueJSON)
			if s == "" {
				f.ValueText = "empty — no description in client"
				f.Status = "empty"
			} else {
				f.ValueText = s
				f.Status = "present"
			}
		case "mount_type_id":
			f.ValueText = rec.MountTypeID
			f.Status = "present"
		case "flags":
			if v, ok := jsonInt(r.ValueJSON); ok && v == 0 {
				f.ValueText = "No bits set"
			} else {
				f.ValueText = "Bitmask — raw value in provenance"
			}
			f.Status = "present"
		case "source_type_enum":
			f.ValueText = "Enum code — raw value in provenance"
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

func mountFieldLabel(prop string) string {
	switch prop {
	case "name":
		return "Name"
	case "name_lang":
		return "Client name"
	case "source_spell_id":
		return "Source spell"
	case "mount_type_id":
		return "Mount type"
	case "flags":
		return "Flags"
	case "source_text":
		return "Source text"
	case "description":
		return "Description"
	case "source_type_enum":
		return "Source type"
	case "player_condition_id":
		return "Player condition"
	case "ui_model_scene_id":
		return "Model scene"
	case "mount_special_rider_anim_kit_id":
		return "Rider animation kit"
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
