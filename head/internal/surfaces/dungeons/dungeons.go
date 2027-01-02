package dungeons

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Querier is the statement-model surface this package reads. Production wires a
// pool-backed implementation; tests inject a stub so the HTML contract can be
// asserted without a database.
type Querier interface {
	BuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	Browse(ctx context.Context, f oracle2.DungeonBrowseFilter) (oracle2.DungeonBrowseResult, error)
	Detail(ctx context.Context, id string) (*oracle2.DungeonRecord, error)
	Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error)
	ZoneByUIMap(ctx context.Context, uimapID int64) (int64, string, error)
}

type poolQuerier struct{ pool *pgxpool.Pool }

func (q poolQuerier) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.QueryBuildMeta(ctx, q.pool)
}

func (q poolQuerier) Browse(ctx context.Context, f oracle2.DungeonBrowseFilter) (oracle2.DungeonBrowseResult, error) {
	return oracle2.QueryDungeonsBrowse(ctx, q.pool, f)
}

func (q poolQuerier) Detail(ctx context.Context, id string) (*oracle2.DungeonRecord, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid dungeon id %q", id)
	}
	return oracle2.QueryDungeonRecord(ctx, q.pool, n)
}

func (q poolQuerier) Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error) {
	return oracle2.QueryEntityStatements(ctx, q.pool, "dungeon", id)
}

func (q poolQuerier) ZoneByUIMap(ctx context.Context, uimapID int64) (int64, string, error) {
	return oracle2.QueryOverworldZoneByUIMap(ctx, q.pool, uimapID)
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

// Routes exports the dungeons surface routes (browse, deep record URL).
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/dungeons", Handler: handleBrowse},
		{Method: http.MethodGet, Pattern: "/dungeons/{id}", Handler: handleDetail},
	}
}

type FilterControl struct {
	Param   string
	Label   string
	Type    string // "text" | "select"
	Value   string
	Options []oracle2.SelectOption
}

type BrowseItem struct {
	ID            string
	Name          string
	Href          string
	Detail        string
	Type          string
	Encounters    int64
	HasEncounters bool
	ZoneID        *int64
	ZoneName      string
	// Disambig is a muted suffix (Raid/Dungeon) shown only when two rows share
	// the same display name (e.g. Naxxramas #533 and Naxxramas #2921).
	Disambig string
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

type FieldVM struct {
	Property string
	Label    string
	Text     string
	Status   string
	HasProv  bool
	ProvRow  oracle2.FieldRow
	Stmts    []oracle2.StatementRow
}

type EncounterVM struct {
	ID        string
	Name      string
	Boss      string
	BossNPCID string
	Href      string
}

// EntranceVM models the "Getting there" block without inventing coordinates or
// blending client zone statements with derived entrance-map labels. The visible
// line stays player-clean ("Entrance: Westfall (38.2, 77.5)"); UiMap IDs and gap
// tokens are kept in UIMapText/GapToken and rendered only inside the closed
// details drawer. ProvNote is not rendered on the page.
type EntranceVM struct {
	Kind      string // "client" | "client_zone_only" | "derived" | "derived_zone" | "coords_only" | "none"
	HasLink   bool
	ZoneHref  string
	ZoneName  string
	Prefix    string
	Suffix    string
	PlainText string
	ProvNote  string
	UIMapText string
	GapToken  string
}

// ActivityVM is one group-finder activity rendered with a player-facing line
// and its machine ID kept in data-activity-id (never visible text).
type ActivityVM struct {
	ID   string
	Text string
}

type DetailViewModel struct {
	ID              string
	Name            string
	InstanceType    string
	ZoneName        string
	MinLevel        string
	MaxLevel        string
	MaxPlayers      string
	Entrance        EntranceVM
	EntranceMap     EntranceMapVM
	LootRows        []LootRowVM
	LootShown       int
	LootTotal       int
	FloorMap        FloorMapPanelVM
	Encounters      []EncounterVM
	EncountersEmpty bool
	Activities      []ActivityVM
	ActivitiesEmpty bool
	Fields          []FieldVM
	FieldsHeading   string
	JSONHref        string
	TargetBuild     string
	StatementCount  int64
}

// HeroFactVM is one cell of the locked S7 B detail summary fact grid.
type HeroFactVM struct {
	Label string
	Value string
}

// HeroFacts returns the held dungeon facts shown in the summary fact grid.
// Every value is derived from fields already present on the view model and
// missing data is labelled "Not recorded" — nothing is invented.
func (vm DetailViewModel) HeroFacts() []HeroFactVM {
	level := "Not recorded"
	switch {
	case vm.MinLevel != "" && vm.MaxLevel != "" && vm.MinLevel == vm.MaxLevel:
		level = vm.MinLevel
	case vm.MinLevel != "" && vm.MaxLevel != "":
		level = vm.MinLevel + "–" + vm.MaxLevel
	case vm.MinLevel != "":
		level = vm.MinLevel + "+"
	case vm.MaxLevel != "":
		level = "Up to " + vm.MaxLevel
	}
	zone := strings.TrimSpace(vm.Entrance.ZoneName)
	if zone == "" {
		zone = strings.TrimSpace(vm.ZoneName)
	}
	if zone == "" {
		zone = "Not recorded"
	}
	typ := dungeonTypeLabel(vm.InstanceType)
	if typ == "" {
		typ = "Not recorded"
	}
	group := "Not recorded"
	if vm.MaxPlayers != "" && vm.MaxPlayers != "0" {
		group = maxPlayersText(vm.MaxPlayers)
	}
	return []HeroFactVM{
		{Label: "Level range", Value: level},
		{Label: "Entrance zone", Value: zone},
		{Label: "Instance type", Value: typ},
		{Label: "Group size", Value: group},
	}
}

func parseFilter(r *http.Request) (oracle2.DungeonBrowseFilter, error) {
	q := r.URL.Query()
	f := oracle2.DungeonBrowseFilter{
		Query:    strings.TrimSpace(q.Get("q")),
		Type:     strings.TrimSpace(q.Get("type")),
		Page:     1,
		PageSize: 50,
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

func buildControls(res oracle2.DungeonBrowseResult, f oracle2.DungeonBrowseFilter) ([]FilterControl, bool) {
	controls := []FilterControl{{Param: "q", Label: "Name", Type: "text", Value: f.Query}}
	if len(res.TypeOptions) > 0 {
		opts := make([]oracle2.SelectOption, 0, len(res.TypeOptions))
		for _, t := range res.TypeOptions {
			opts = append(opts, oracle2.SelectOption{Value: t, Label: t})
		}
		controls = append(controls, FilterControl{Param: "type", Label: "Instance type", Type: "select", Value: f.Type, Options: opts})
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

// dungeonLastPage is the number of the last page for a total/page-size pair.
// An empty index still has a valid page 1 (matching the API last_page rule).
func dungeonLastPage(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

func browseHref(f oracle2.DungeonBrowseFilter, page int) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Type != "" {
		v.Set("type", f.Type)
	}
	v.Set("page", strconv.Itoa(page))
	if f.PageSize != 50 {
		v.Set("page_size", strconv.Itoa(f.PageSize))
	}
	return "/dungeons?" + v.Encode()
}

func buildBrowseVM(res oracle2.DungeonBrowseResult, f oracle2.DungeonBrowseFilter, resolved map[string]ZoneRef) BrowseViewModel {
	controls, hasFilters := buildControls(res, f)
	nameCounts := make(map[string]int, len(res.Rows))
	for _, row := range res.Rows {
		if raw := strings.ToLower(strings.TrimSpace(row.Name)); raw != "" {
			nameCounts[raw]++
		}
	}
	items := make([]BrowseItem, 0, len(res.Rows))
	for _, row := range res.Rows {
		rawName := strings.TrimSpace(row.Name)
		displayName := rawName
		if displayName == "" {
			displayName = "Unnamed instance"
		}
		item := BrowseItem{
			ID:            row.ID,
			Name:          displayName,
			Href:          "/dungeons/" + url.PathEscape(row.ID),
			Type:          row.InstanceType,
			Encounters:    derefInt64(row.EncounterCount),
			HasEncounters: row.EncounterCount != nil,
			ZoneID:        row.ZoneID,
			ZoneName:      row.ZoneName,
		}
		if rawName != "" && nameCounts[strings.ToLower(rawName)] > 1 {
			item.Disambig = dungeonTypeLabel(row.InstanceType)
		}
		applyBrowseZoneResolution(&item, rawName, resolved)
		items = append(items, item)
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
		vm.PrevHref = browseHref(f, res.Page-1)
	}
	if int64(res.Page*res.PageSize) < res.Total {
		vm.NextHref = browseHref(f, res.Page+1)
	}
	return vm
}

func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// dungeonTypeLabel humanizes the raw instance_type statement value for display.
// Filter option values keep the raw value (filter contract).
func dungeonTypeLabel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return ""
	case "dungeon":
		return "Dungeon"
	case "raid":
		return "Raid"
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	return strings.ToUpper(trimmed[:1]) + trimmed[1:]
}

// encounterCountText renders a proper singular/plural count (never "encounter(s)").
func encounterCountText(n int) string {
	if n == 1 {
		return "1 encounter"
	}
	return render.FormatInt(int64(n)) + " encounters"
}

// maxPlayersText renders a proper singular/plural group-size count.
func maxPlayersText(raw string) string {
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return raw + " players"
	}
	if n == 1 {
		return "1 player"
	}
	return render.FormatInt(n) + " players"
}

// activityText renders a group-finder activity in plain player language:
// difficulty first, then a compact level range, then party size. The numeric
// activity ID never appears in this text (it rides on data-activity-id).
func activityText(a oracle2.DungeonActivity) string {
	bits := make([]string, 0, 3)
	if a.DifficultyName != "" {
		bits = append(bits, a.DifficultyName)
	}
	switch {
	case a.MinLevel != nil && a.MaxLevelSuggestion != nil && *a.MinLevel == *a.MaxLevelSuggestion:
		bits = append(bits, "level "+render.FormatInt(*a.MinLevel))
	case a.MinLevel != nil && a.MaxLevelSuggestion != nil:
		bits = append(bits, "levels "+render.FormatInt(*a.MinLevel)+"–"+render.FormatInt(*a.MaxLevelSuggestion))
	case a.MinLevel != nil:
		bits = append(bits, "levels "+render.FormatInt(*a.MinLevel)+"+")
	case a.MaxLevelSuggestion != nil:
		bits = append(bits, "levels up to "+render.FormatInt(*a.MaxLevelSuggestion))
	}
	if a.MaxPlayers != nil {
		bits = append(bits, render.FormatInt(*a.MaxPlayers)+" "+pluralNoun(int(*a.MaxPlayers), "player", "players"))
	}
	return strings.Join(bits, " · ")
}

// dungeonBrowseZoneCell returns the zone label only when it differs from the
// dungeon name (no repeated identical words in a row); otherwise an em dash.
func dungeonBrowseZoneCell(item BrowseItem) string {
	name := strings.TrimSpace(item.ZoneName)
	if name == "" || strings.EqualFold(name, strings.TrimSpace(item.Name)) {
		return ""
	}
	return name
}

func handleBrowse(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r)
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
	res, err := q.Browse(r.Context(), queryFilter)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	// Out-of-range pages get the honest 404 out-of-range state instead of the
	// ordinary zero-results empty state (which would falsely claim the export
	// holds no dungeons).
	lastPage := dungeonLastPage(res.Total, res.PageSize)
	if requestedPage > lastPage {
		hasFilters := f.Query != "" || f.Type != ""
		validHref := browseHref(f, lastPage)
		pageMeta := render.PageMeta{Title: "Dungeons", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		setBrowseVaryHXRequest(w)
		if r.Header.Get("HX-Request") == "true" {
			w.Header().Set("Cache-Control", "no-store")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		if r.Header.Get("HX-Request") == "true" {
			_ = OutOfRangeResults(requestedPage, lastPage, validHref, res.Total > 0, hasFilters).Render(r.Context(), w)
			return
		}
		_ = OutOfRangePage(pageMeta, requestedPage, lastPage, validHref, res.Total > 0, hasFilters).Render(r.Context(), w)
		return
	}
	var resolved map[string]ZoneRef
	if zr, ok := q.(BrowseZoneResolver); ok {
		need := make([]string, 0, len(res.Rows))
		for _, row := range res.Rows {
			zn := strings.TrimSpace(row.ZoneName)
			nm := strings.TrimSpace(row.Name)
			if zn == "" || strings.EqualFold(zn, nm) {
				need = append(need, row.ID)
			}
		}
		if len(need) > 0 {
			resolved, err = zr.ResolveDungeonBrowseZones(r.Context(), need)
			if err != nil {
				http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
				return
			}
		}
	}
	vm := buildBrowseVM(res, f, resolved)
	pageMeta := render.PageMeta{Title: "Dungeons", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	setBrowseVaryHXRequest(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("Cache-Control", "no-store")
		if err := BrowseResultsPartial(vm).Render(r.Context(), w); err != nil {
			http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
		}
		return
	}
	if err := BrowsePage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

// setBrowseVaryHXRequest marks browse HTML responses as varying on HX-Request
// (preserving existing Vary tokens and never duplicating HX-Request) so caches
// never serve an htmx fragment for a full-page navigation of the same URL.
func setBrowseVaryHXRequest(w http.ResponseWriter) {
	h := w.Header()
	for _, v := range h.Values("Vary") {
		for _, token := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(token), "HX-Request") {
				return
			}
		}
	}
	h.Add("Vary", "HX-Request")
}

func handleDetail(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(platform.URLParam(r, "id"))
	n, err := strconv.Atoi(rawID)
	if err != nil || n <= 0 {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = NotFoundPage(render.PageMeta{Title: "Dungeon not available"}, rawID).Render(r.Context(), w)
		return
	}
	id := strconv.Itoa(n)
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
		_ = NotFoundPage(render.PageMeta{Title: "Dungeon not available", Build: meta.TargetBuild, StatementCount: meta.StatementCount}, id).Render(r.Context(), w)
		return
	}
	stmts, err := q.Statements(r.Context(), id)
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	var derivedZoneID int64
	var derivedZoneName string
	if rec.ZoneID == nil || rec.ZoneName == "" {
		if rec.Entrance != nil {
			id, name, zerr := q.ZoneByUIMap(r.Context(), rec.Entrance.UIMap)
			if zerr != nil {
				if !errors.Is(zerr, pgx.ErrNoRows) {
					http.Error(w, "database error: "+zerr.Error(), http.StatusInternalServerError)
					return
				}
			} else {
				derivedZoneID, derivedZoneName = id, name
			}
		}
		if derivedZoneID == 0 || derivedZoneName == "" {
			for _, uim := range rec.DungeonZones {
				id, name, zerr := q.ZoneByUIMap(r.Context(), uim)
				if zerr != nil {
					if errors.Is(zerr, pgx.ErrNoRows) {
						continue
					}
					http.Error(w, "database error: "+zerr.Error(), http.StatusInternalServerError)
					return
				}
				if id > 0 && name != "" {
					derivedZoneID, derivedZoneName = id, name
					break
				}
			}
		}
	}
	vm := buildDetailVM(rec, meta, stmts, derivedZoneID, derivedZoneName)
	vm.EntranceMap = buildEntranceMapVM(rec, mapArtSidecarDir())
	lootRows, lootTotal, err := loadDungeonLoot(r.Context(), q, rec)
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	vm.LootRows = lootRows
	vm.LootTotal = lootTotal
	vm.LootShown = len(lootRows)
	vm.FloorMap = loadDungeonFloorPanel(r.Context(), q, int64(n), vm.Name, r.URL.Query().Get("floor"))
	title := vm.Name
	if title == "" {
		title = "Dungeon #" + id
	}
	pageMeta := render.PageMeta{Title: title, Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DetailPage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func formatMapPercent(frac float64) string {
	return strconv.FormatFloat(math.Round(frac*1000)/10, 'f', -1, 64)
}

func buildEntranceVM(rec *oracle2.DungeonRecord, derivedZoneID int64, derivedZoneName string) EntranceVM {
	derivedNote := "Zone mapped from entrance map location"
	if rec.ZoneID != nil && rec.ZoneName != "" {
		zhref := "/zones/" + strconv.FormatInt(*rec.ZoneID, 10)
		if rec.Entrance != nil {
			coords := fmt.Sprintf("(%s, %s)", formatMapPercent(rec.Entrance.X), formatMapPercent(rec.Entrance.Y))
			return EntranceVM{
				Kind: "client", HasLink: true, ZoneHref: zhref, ZoneName: rec.ZoneName,
				Prefix: "Entrance: ", Suffix: " " + coords,
				ProvNote:  "zone from client dungeon data",
				UIMapText: "on UiMap " + strconv.FormatInt(rec.Entrance.UIMap, 10),
			}
		}
		return EntranceVM{
			Kind: "client_zone_only", HasLink: true, ZoneHref: zhref, ZoneName: rec.ZoneName,
			Prefix:   "Zone: ",
			ProvNote: "zone from client dungeon data (no entrance coordinates recorded in this build).",
		}
	}
	if rec.Entrance != nil {
		coords := fmt.Sprintf("(%s, %s)", formatMapPercent(rec.Entrance.X), formatMapPercent(rec.Entrance.Y))
		uiMapText := "on UiMap " + strconv.FormatInt(rec.Entrance.UIMap, 10)
		if derivedZoneID > 0 && derivedZoneName != "" {
			return EntranceVM{
				Kind: "derived", HasLink: true,
				ZoneHref: "/zones/" + strconv.FormatInt(derivedZoneID, 10), ZoneName: derivedZoneName,
				Prefix: "Entrance: ", Suffix: " " + coords,
				ProvNote: derivedNote, UIMapText: uiMapText, GapToken: "gaps: zone_not_recorded",
			}
		}
		return EntranceVM{
			Kind: "coords_only", PlainText: "Entrance: " + coords,
			UIMapText: uiMapText, GapToken: "gaps: zone_not_recorded",
		}
	}
	if derivedZoneID > 0 && derivedZoneName != "" {
		return EntranceVM{
			Kind: "derived_zone", HasLink: true,
			ZoneHref: "/zones/" + strconv.FormatInt(derivedZoneID, 10), ZoneName: derivedZoneName,
			Prefix: "Zone: ",
		}
	}
	return EntranceVM{Kind: "none", PlainText: "No entrance or zone recorded in this build.", GapToken: "gaps: zone_not_recorded"}
}

func buildDetailVM(rec *oracle2.DungeonRecord, meta oracle2.BuildMeta, stmts []oracle2.StatementRow, derivedZoneID int64, derivedZoneName string) DetailViewModel {
	vm := DetailViewModel{
		ID:             strconv.FormatInt(rec.ID, 10),
		Name:           rec.Name,
		InstanceType:   rec.InstanceType,
		ZoneName:       rec.ZoneName,
		TargetBuild:    meta.TargetBuild,
		StatementCount: meta.StatementCount,
		JSONHref:       "/api/v1/dungeons/" + strconv.FormatInt(rec.ID, 10),
		FieldsHeading:  "Fields",
		Entrance:       buildEntranceVM(rec, derivedZoneID, derivedZoneName),
	}
	stmtsByProp := make(map[string][]oracle2.StatementRow)
	for _, st := range stmts {
		stmtsByProp[st.Property] = append(stmtsByProp[st.Property], st)
	}
	if rec.MinLevel != nil {
		vm.MinLevel = strconv.FormatInt(*rec.MinLevel, 10)
	}
	if rec.MaxLevelSuggestion != nil {
		vm.MaxLevel = strconv.FormatInt(*rec.MaxLevelSuggestion, 10)
	}
	if rec.MaxPlayers != nil {
		vm.MaxPlayers = strconv.FormatInt(*rec.MaxPlayers, 10)
	}
	vm.EncountersEmpty = len(rec.Encounters) == 0
	for _, e := range rec.Encounters {
		ev := EncounterVM{ID: strconv.FormatInt(e.ID, 10), Name: e.Name}
		if e.BossNPC != nil {
			ev.Boss = e.BossNPC.Name
			if e.BossNPC.ID > 0 {
				idStr := strconv.FormatInt(e.BossNPC.ID, 10)
				ev.BossNPCID = idStr
				ev.Href = "/npcs/" + idStr
			}
		}
		vm.Encounters = append(vm.Encounters, ev)
	}
	vm.ActivitiesEmpty = len(rec.GroupFinderActivities) == 0
	for _, a := range rec.GroupFinderActivities {
		vm.Activities = append(vm.Activities, ActivityVM{
			ID:   strconv.FormatInt(a.ID, 10),
			Text: activityText(a),
		})
	}
	for _, r := range rec.Fields {
		text, status := formatFieldValue(r)
		vm.Fields = append(vm.Fields, FieldVM{
			Property: r.Property,
			Label:    dungeonPropLabel(r.Property),
			Text:     text,
			Status:   status,
			HasProv:  true,
			ProvRow:  r,
			Stmts:    stmtsByProp[r.Property],
		})
	}
	return vm
}

func dungeonPropLabel(prop string) string {
	switch prop {
	case "name":
		return "Name"
	case "instance_type":
		return "Instance type"
	case "instance_type_id":
		return "Instance type ID"
	case "zone_id":
		return "Zone ID"
	case "zone_name":
		return "Zone name"
	case "min_level":
		return "Min level"
	case "max_level_suggestion":
		return "Max level suggestion"
	case "max_players":
		return "Max players"
	case "encounter_count":
		return "Encounter count"
	case "encounters":
		return "Encounters"
	case "entrance":
		return "Entrance"
	case "group_finder_activities":
		return "Group-finder activities"
	case "dungeon_zones":
		return "Dungeon zones"
	}
	return prop
}

func pluralNoun(n int, singular, plural string) string {
	if n == 1 {
		return singular
	}
	return plural
}

func formatFieldValue(r oracle2.FieldRow) (string, string) {
	if r.ValueJSON == "" || r.ValueJSON == "null" {
		return "", "missing"
	}
	if s, ok := formatStructuredField(r); ok {
		return s, "present"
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

// formatStructuredField summarizes array/object statement values as human text;
// the raw payload stays in the row's provenance drawer (row.ValueJSON).
func formatStructuredField(r oracle2.FieldRow) (string, bool) {
	switch r.Property {
	case "encounters":
		var encs []oracle2.DungeonEncounter
		if err := json.Unmarshal([]byte(r.ValueJSON), &encs); err != nil {
			return "", false
		}
		withBoss := 0
		for _, e := range encs {
			if e.BossNPC != nil {
				withBoss++
			}
		}
		return fmt.Sprintf("%d encounters · %d with boss NPC links", len(encs), withBoss), true
	case "group_finder_activities":
		var acts []oracle2.DungeonActivity
		if err := json.Unmarshal([]byte(r.ValueJSON), &acts); err != nil {
			return "", false
		}
		return fmt.Sprintf("%d group-finder %s", len(acts), pluralNoun(len(acts), "activity", "activities")), true
	case "dungeon_zones":
		var zones []int64
		if err := json.Unmarshal([]byte(r.ValueJSON), &zones); err != nil {
			return "", false
		}
		return fmt.Sprintf("%d dungeon %s", len(zones), pluralNoun(len(zones), "zone", "zones")), true
	case "entrance":
		var e oracle2.DungeonEntrance
		if err := json.Unmarshal([]byte(r.ValueJSON), &e); err != nil {
			return "", false
		}
		return fmt.Sprintf("(%s, %s) on UiMap %s", formatMapPercent(e.X), formatMapPercent(e.Y), strconv.FormatInt(e.UIMap, 10)), true
	}
	return "", false
}
