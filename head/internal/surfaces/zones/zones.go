package zones

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Querier abstracts zone statement-model lookups for unit tests.
type Querier interface {
	QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	QueryZoneBrowseOptions(ctx context.Context) (oracle2.ZoneBrowseOptions, error)
	QueryZonesBrowse(ctx context.Context, f oracle2.ZoneBrowseFilter) (oracle2.ZoneBrowseResult, error)
	QueryZoneDetail(ctx context.Context, id string) (*oracle2.ZoneDetail, error)
	QueryZoneRoster(ctx context.Context, zoneID string) ([]oracle2.ZoneRosterRef, []oracle2.ZoneRosterRef, error)
}

type querierContextKey struct{}

// WithQuerier attaches a custom Querier to ctx (for unit tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, querierContextKey{}, q)
}

func getQuerier(ctx context.Context) (Querier, bool) {
	if q, ok := ctx.Value(querierContextKey{}).(Querier); ok && q != nil {
		return q, true
	}
	return nil, false
}

var mapArtDir string

// SetMapArtDir sets the display-only zone map art sidecar directory
// (--map-art-dir). Files are served same-origin under /map-art/.
func SetMapArtDir(dir string) { mapArtDir = dir }

// Routes exports the zones surface routes (browse, deep record URLs, map art).
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/zones", Handler: handleBrowse},
		{Method: http.MethodGet, Pattern: "/zones/{id}", Handler: handleDetail},
		{Method: http.MethodGet, Pattern: "/map-art/{file}", Handler: handleMapArt},
		{Method: http.MethodGet, Pattern: "/map-art/dungeon/{file}", Handler: handleDungeonMapArt},
		{Method: http.MethodGet, Pattern: "/maps", Handler: handleMapsGallery},
		{Method: http.MethodGet, Pattern: "/maps/{id}", Handler: handleMapsByID},
	}
}

var validMapArtRe = regexp.MustCompile(`^[0-9]+\.(png|webp)$`)

// validDungeonMapArtRe is the strict allowlist for dungeon floor PNGs
// (d<map_id>_f<floor>.png). Anything else is rejected before any path join.
var validDungeonMapArtRe = regexp.MustCompile(`^d[0-9]+_f[0-9]+\.png$`)

// dungeonMapCandidates returns the on-disk locations checked for a dungeon
// floor PNG. The primary location is <mapArtDir>/dungeon/<name>. The second
// covers production, where --map-art-dir points at <maps>/zone/art, so the
// dungeon sidecar lives at <maps>/dungeon/. Both are built only from a
// regex-validated name, so neither can escape its dungeon directory.
func dungeonMapCandidates(mapDir, name string) []string {
	if mapDir == "" || !validDungeonMapArtRe.MatchString(name) {
		return nil
	}
	return []string{
		filepath.Join(mapDir, "dungeon", name),
		filepath.Join(mapDir, "..", "..", "dungeon", name),
	}
}

// DungeonMapImageExists reports whether a dungeon floor PNG passes the
// allowlist and exists as a regular file in the map-art sidecar. Other
// surfaces call it so they only emit <img> tags for art that will serve.
func DungeonMapImageExists(name string) bool {
	for _, full := range dungeonMapCandidates(mapArtDir, name) {
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func handleDungeonMapArt(w http.ResponseWriter, r *http.Request) {
	if mapArtDir == "" {
		http.NotFound(w, r)
		return
	}
	file := platform.URLParam(r, "file")
	if !validDungeonMapArtRe.MatchString(file) {
		http.NotFound(w, r)
		return
	}
	for _, full := range dungeonMapCandidates(mapArtDir, file) {
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
			http.ServeFile(w, r, full)
			return
		}
	}
	http.NotFound(w, r)
}

func findArtFile(uimapID int64, name string) (string, string) {
	if mapArtDir == "" {
		return "", ""
	}
	id := strconv.FormatInt(uimapID, 10)
	for _, cand := range []string{
		filepath.Join("zone", "art", id+".png"),
		filepath.Join("zone", "art", id+".webp"),
		filepath.Join("zone", id+".png"),
		id + ".png",
	} {
		full := filepath.Join(mapArtDir, cand)
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			if name == "" {
				name = filepath.Base(cand)
			}
			return full, filepath.Base(cand)
		}
	}
	return "", ""
}

func handleMapArt(w http.ResponseWriter, r *http.Request) {
	if mapArtDir == "" {
		http.NotFound(w, r)
		return
	}
	file := platform.URLParam(r, "file")
	if !validMapArtRe.MatchString(file) {
		http.NotFound(w, r)
		return
	}
	for _, cand := range []string{
		filepath.Join("zone", "art", file),
		filepath.Join("zone", file),
		file,
	} {
		full := filepath.Join(mapArtDir, cand)
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			if strings.HasSuffix(file, ".webp") {
				w.Header().Set("Content-Type", "image/webp")
			} else {
				w.Header().Set("Content-Type", "image/png")
			}
			w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
			http.ServeFile(w, r, full)
			return
		}
	}
	http.NotFound(w, r)
}

func imageSize(path string) (int, int) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err == nil && cfg.Width > 0 && cfg.Height > 0 {
		return cfg.Width, cfg.Height
	}
	if strings.HasSuffix(strings.ToLower(path), ".webp") {
		if w, h := webpSize(path); w > 0 && h > 0 {
			return w, h
		}
	}
	return 1002, 668
}

// webpSize reads VP8X / VP8 / VP8L canvas dimensions from a WebP header.
func webpSize(path string) (int, int) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) < 30 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, 0
	}
	chunk := string(data[12:16])
	switch chunk {
	case "VP8X":
		w := 1 + (int(data[24]) | int(data[25])<<8 | int(data[26])<<16)
		h := 1 + (int(data[27]) | int(data[28])<<8 | int(data[29])<<16)
		return w, h
	case "VP8 ":
		if len(data) < 30 {
			return 0, 0
		}
		w := (int(data[26]) | int(data[27])<<8) & 0x3fff
		h := (int(data[28]) | int(data[29])<<8) & 0x3fff
		return w, h
	case "VP8L":
		if len(data) < 25 {
			return 0, 0
		}
		b := int(data[21]) | int(data[22])<<8 | int(data[23])<<16 | int(data[24])<<24
		return (b & 0x3fff) + 1, ((b >> 14) & 0x3fff) + 1
	}
	return 0, 0
}

// FilterControl represents one control in the house bfilters form.
type FilterControl struct {
	Param   string
	Label   string
	Type    string // "text" | "select"
	Value   string
	Options []oracle2.SelectOption
}

type BrowseItem struct {
	ID       string
	Name     string
	Href     string
	Detail   string
	LevelTxt string
	State    string
}

type BrowseViewModel struct {
	Controls   []FilterControl
	HasFilters bool
	Items      []BrowseItem
	Total      int64
	// MainZoneCount is the computed curated world-zone count (root, named,
	// UiMap-assigned areas minus capital cities and instanced battlegrounds —
	// the same rule the home Zones card uses). 0 means unknown; the subtitle
	// then omits the "including N main zones" clause rather than inventing one.
	MainZoneCount int64
	Page          int
	PageSize      int
	Start         int
	End           int
	PrevHref      string
	NextHref      string
}

type PinVM struct {
	Kind   string
	Name   string
	Href   string
	XPct   float64
	YPct   float64
	Letter string
	Title  string
}

// ZoneSpawnPinVM is one plotted representative community spawn pin. XText/YText
// are shared byte-for-byte between circle data-* attrs and companion table cells.
type ZoneSpawnPinVM struct {
	Kind      string
	KindLabel string
	ID        string
	Name      string
	Href      string
	XPct      float64
	YPct      float64
	XText     string
	YText     string
	Title     string
}

// RarePinVM is one plotted representative listed-rare NPC pin on a zone map.
type RarePinVM struct {
	ID    string
	Name  string
	Href  string
	XPct  float64
	YPct  float64
	XText string
	YText string
	Title string
}

type DungeonVM struct {
	Href         string
	Name         string
	InstanceType string
	Derived      bool
}

// RosterItemVM is one linked NPC or object row inside a closed zone roster.
type RosterItemVM struct {
	Href    string
	Name    string
	MetaTxt string
}

type QuestVM struct {
	Href     string
	Title    string
	LevelTxt string
}

type FieldVM struct {
	Property   string
	Label      string
	Text       string
	Status     string
	HasProv    bool
	ProvRow    oracle2.FieldRow
	Statements []oracle2.StatementRow
}

// URLPinVM is a user-supplied ?pin=x,y,Label map marker (never a DB record).
type URLPinVM struct {
	XPct       float64
	YPct       float64
	XText      string
	YText      string
	Label      string
	ShortLabel string
}

type DetailViewModel struct {
	ID                string
	Name              string
	State             string
	UIMapText         string
	UIMapName         string
	LevelText         string
	LevelNote         string
	TargetBuild       string
	HasArt            bool
	ArtURL            string
	ArtW              int
	ArtH              int
	Pins              []PinVM
	PinNote           string
	MapLayers         string
	MapLayerAction    string
	SpawnLayerEnabled bool
	SpawnPins         []ZoneSpawnPinVM
	SpawnLayerCaption string
	SpawnTableCaption string
	ShowServiceOption bool
	ServicePins       []ZoneServicePinVM
	ServiceTotal      int
	ServiceProvText   string
	RareOverlayOn     bool
	RarePins          []RarePinVM
	RareLayerNote     string
	RareToggleHref    string
	URLPin            *URLPinVM
	URLPinInvalid     bool
	Dungeons          []DungeonVM
	DerivedDungeons   []DungeonVM
	DungeonEmpty      bool
	Quests            []QuestVM
	QuestEmpty        bool
	QuestChecklist    []ZoneQCheckItemVM
	QuestCheckTotal   int
	NPCs              []RosterItemVM
	Objects           []RosterItemVM
	RosterSource      string
	Fields            []FieldVM
	JSONHref          string
	FieldsHeading     string
	// ContentEmpty is true when the zone holds no held-layer content rows
	// (dungeons, quests, NPCs, objects); the template then folds the zero-count
	// content sections into one closed <details> drawer.
	ContentEmpty bool
}

// zoneFilterGrowClass widens the text filter control in the /zones filter card.
func zoneFilterGrowClass(c FilterControl) string {
	if c.Type != "select" {
		return " zn-fg-grow"
	}
	return ""
}

// zoneQuestsListed renders the header meta count of quests listed for the zone.
func zoneQuestsListed(n int) string {
	word := "quests"
	if n == 1 {
		word = "quest"
	}
	return fmt.Sprintf("%s %s listed", render.FormatInt(int64(n)), word)
}

// zoneShortLevel strips the leading "Level " word for the fact grid value.
func zoneShortLevel(levelText string) string {
	if levelText == "" {
		return "–"
	}
	if strings.HasPrefix(levelText, "Level ") {
		if rest := strings.TrimSpace(strings.TrimPrefix(levelText, "Level ")); rest != "" {
			return rest
		}
	}
	return levelText
}

const zoneQuestPreviewMax = 12

// zoneQuestPreview returns at most the first 12 quests for the side card preview.
func zoneQuestPreview(quests []QuestVM) []QuestVM {
	if len(quests) > zoneQuestPreviewMax {
		return quests[:zoneQuestPreviewMax]
	}
	return quests
}

// zoneQuestPreviewNote is the muted note explaining the full checklist drawer.
func zoneQuestPreviewNote(total, shown, checklist int) string {
	if shown >= total {
		return fmt.Sprintf("Showing all %d quests listed on this page; the full %d-quest checklist table is in the Zone quest checklist drawer below.", total, checklist)
	}
	return fmt.Sprintf("Showing %d of the %d quests listed on this page; the full %d-quest checklist table is in the Zone quest checklist drawer below.", shown, total, checklist)
}

// zoneHasRightColumn reports whether the side-by-side right column has cards.
func zoneHasRightColumn(vm DetailViewModel) bool {
	return len(vm.Dungeons) > 0 || len(vm.DerivedDungeons) > 0 || !vm.QuestEmpty
}

// zoneSplitSingleClass collapses the split to one column when the right column
// has no cards (no empty heading panels).
func zoneSplitSingleClass(vm DetailViewModel) string {
	if zoneHasRightColumn(vm) {
		return ""
	}
	return " zn-split-single"
}

func parseBrowseFilter(r *http.Request) (oracle2.ZoneBrowseFilter, error) {
	q := r.URL.Query()
	f := oracle2.ZoneBrowseFilter{
		Query:     strings.TrimSpace(q.Get("q")),
		State:     strings.TrimSpace(q.Get("state")),
		Continent: strings.TrimSpace(q.Get("continent")),
		Page:      1,
		PageSize:  50,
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
	if f.Continent != "" {
		if _, err := strconv.Atoi(f.Continent); err != nil {
			return f, fmt.Errorf("invalid continent %q", f.Continent)
		}
	}
	return f, nil
}

// validateBrowseFilterOptions rejects filter values the /zones filter selects
// do not offer: unknown state codes and continent IDs outside the distinct
// option set returned by QueryZoneBrowseOptions. Valid option values (and the
// empty "Any" value) always pass so every value the page renders stays
// reachable with HTTP 200.
func validateBrowseFilterOptions(f oracle2.ZoneBrowseFilter, opts oracle2.ZoneBrowseOptions) error {
	if f.State != "" {
		valid := false
		for _, st := range opts.States {
			if st == f.State {
				valid = true
				break
			}
		}
		if !valid {
			return fmt.Errorf("invalid state %q", f.State)
		}
	}
	if f.Continent != "" {
		id, err := strconv.ParseInt(f.Continent, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid continent %q", f.Continent)
		}
		valid := false
		for _, c := range opts.Continents {
			if c == id {
				valid = true
				break
			}
		}
		if !valid {
			return fmt.Errorf("invalid continent %q", f.Continent)
		}
	}
	return nil
}

// loadZoneMapNames reads client Map names from the PostgreSQL Assertion
// Ledger (public.statement_assertions, kind='map', property='name',
// origin_key='client-db2-map', rank='preferred', layer='client'), keyed by
// Map ID. This replaces the former compile-time DB2 copy.
func loadZoneMapNames(ctx context.Context, pool *pgxpool.Pool) (map[int64]string, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `SELECT entity_id, value_json #>> '{}' FROM public.statement_assertions WHERE kind = 'map' AND property = 'name' AND origin_key = 'client-db2-map' AND rank = 'preferred' AND layer = 'client'`)
	if err != nil {
		return nil, fmt.Errorf("load zone map names: %w", err)
	}
	defer rows.Close()
	names := map[int64]string{}
	for rows.Next() {
		var entityID, name string
		if err := rows.Scan(&entityID, &name); err != nil {
			return nil, fmt.Errorf("scan zone map names: %w", err)
		}
		if id, perr := strconv.ParseInt(strings.TrimSpace(entityID), 10, 64); perr == nil {
			names[id] = name
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("zone map name rows: %w", err)
	}
	return names, nil
}

func buildControls(opts oracle2.ZoneBrowseOptions, f oracle2.ZoneBrowseFilter, mapNames ...map[int64]string) ([]FilterControl, bool) {
	controls := []FilterControl{{Param: "q", Label: "Name", Type: "text", Value: f.Query}}
	if len(opts.States) > 0 {
		var sel []oracle2.SelectOption
		for _, st := range opts.States {
			sel = append(sel, oracle2.SelectOption{Value: st, Label: zoneStateOptionLabel(st)})
		}
		controls = append(controls, FilterControl{Param: "state", Label: "State", Type: "select", Value: f.State, Options: sel})
	}
	if len(opts.Continents) > 0 {
		var sel []oracle2.SelectOption
		for _, c := range opts.Continents {
			sel = append(sel, oracle2.SelectOption{Value: strconv.FormatInt(c, 10), Label: zoneContinentOptionLabel(c, mapNames...)})
		}
		controls = append(controls, FilterControl{Param: "continent", Label: "Continent", Type: "select", Value: f.Continent, Options: sel})
	}
	hasFilters := false
	for _, c := range controls {
		if c.Value != "" {
			hasFilters = true
			break
		}
	}
	return controls, hasFilters
}

// zoneLastPage is the number of the last page for a total/page-size pair.
// An empty index still has a valid page 1 (matching the API last_page rule).
func zoneLastPage(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

func browseHref(f oracle2.ZoneBrowseFilter, page int) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.State != "" {
		v.Set("state", f.State)
	}
	if f.Continent != "" {
		v.Set("continent", f.Continent)
	}
	v.Set("page", strconv.Itoa(page))
	if f.PageSize != 50 {
		v.Set("page_size", strconv.Itoa(f.PageSize))
	}
	return "/zones?" + v.Encode()
}

// zoneBrowseSubtitle is the plain-English totals line under the /zones heading.
// Both numbers come from the VM (Total = counted rows; MainZoneCount = computed
// curated world-zone count) — nothing is hardcoded.
func zoneBrowseSubtitle(vm BrowseViewModel) string {
	base := render.FormatInt(vm.Total) + " map areas and sub-areas"
	if vm.MainZoneCount > 0 {
		base += " including " + render.FormatInt(vm.MainZoneCount) + " main zones"
	}
	return base + " — use the filters below to narrow down."
}

func levelRangeText(min, max *int64) string {
	if min == nil && max == nil {
		return ""
	}
	lo, hi := "", ""
	if min != nil {
		lo = strconv.FormatInt(*min, 10)
	}
	if max != nil {
		hi = strconv.FormatInt(*max, 10)
	}
	switch {
	case lo != "" && hi != "" && lo == hi:
		return "Level " + lo
	case lo != "" && hi != "":
		return "Level " + lo + "–" + hi
	case lo != "":
		return "Level " + lo + "+"
	default:
		return "Level up to " + hi
	}
}

func handleBrowse(w http.ResponseWriter, r *http.Request) {
	filter, err := parseBrowseFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	requestedPage := filter.Page
	queryFilter := filter
	if platform.PageOffsetOverflows(requestedPage, filter.PageSize) {
		queryFilter.Page = 1
	}
	pool := platform.PoolFromContext(r.Context())
	stub, hasStub := getQuerier(r.Context())
	var (
		meta oracle2.BuildMeta
		opts oracle2.ZoneBrowseOptions
		res  oracle2.ZoneBrowseResult
	)
	if hasStub {
		meta, err = stub.QueryBuildMeta(r.Context())
		if err == nil {
			opts, err = stub.QueryZoneBrowseOptions(r.Context())
		}
	} else {
		if pool == nil {
			http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
			return
		}
		meta, err = oracle2.QueryBuildMeta(r.Context(), pool)
		if err == nil {
			opts, err = oracle2.QueryZoneBrowseOptions(r.Context(), pool)
		}
	}
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	// Enum filter validation runs against the same option set the page renders
	// in its State and Continent selects, so unknown values return 400 instead
	// of a misleading 200 zero-results page.
	if verr := validateBrowseFilterOptions(filter, opts); verr != nil {
		http.Error(w, verr.Error(), http.StatusBadRequest)
		return
	}
	if hasStub {
		res, err = stub.QueryZonesBrowse(r.Context(), queryFilter)
	} else {
		res, err = oracle2.QueryZonesBrowse(r.Context(), pool, queryFilter)
	}
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	// Out-of-range pages get the honest 404 out-of-range state instead of the
	// ordinary zero-results empty state (which would falsely claim the export
	// holds no zones).
	lastPage := zoneLastPage(res.Total, res.PageSize)
	if requestedPage > lastPage {
		hasFilters := filter.Query != "" || filter.State != "" || filter.Continent != ""
		validHref := browseHref(filter, lastPage)
		pageMeta := render.PageMeta{Title: "Zones", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		setZonesBrowseVaryHXRequest(w)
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
	var mapNames map[int64]string
	if !hasStub && pool != nil {
		var loadErr error
		mapNames, loadErr = loadZoneMapNames(r.Context(), pool)
		if loadErr != nil {
			// Labels degrade to "Map <id>"; the page still renders.
			log.Printf("zones: load map names: %v", loadErr)
			mapNames = nil
		}
	}
	controls, hasFilters := buildControls(opts, filter, mapNames)
	items := make([]BrowseItem, 0, len(res.Rows))
	for _, row := range res.Rows {
		detailBits := []string{}
		if lv := levelRangeText(row.MinLevel, row.MaxLevel); lv != "" {
			detailBits = append(detailBits, lv)
		} else if row.LevelTier != "" {
			detailBits = append(detailBits, "tier "+row.LevelTier)
		}
		// QA-91 RED-2: the raw `state` code (ok / no_uimap / quest_sort) is
		// filter metadata, not row copy — the State select still carries the
		// humanized labels. Keep the default row detail to level info.
		items = append(items, BrowseItem{
			ID:       row.ID,
			Name:     row.Name,
			Href:     "/zones/" + url.PathEscape(row.ID),
			Detail:   strings.Join(detailBits, " · "),
			LevelTxt: levelRangeText(row.MinLevel, row.MaxLevel),
			State:    row.State,
		})
	}
	start, end := 0, 0
	if len(items) > 0 {
		start = (res.Page-1)*res.PageSize + 1
		end = start + len(items) - 1
	}
	var prevHref, nextHref string
	if res.Page > 1 {
		prevHref = browseHref(filter, res.Page-1)
	}
	if int64(res.Page*res.PageSize) < res.Total {
		nextHref = browseHref(filter, res.Page+1)
	}
	vm := BrowseViewModel{
		Controls: controls, HasFilters: hasFilters, Items: items,
		Total: res.Total, Page: res.Page, PageSize: res.PageSize,
		Start: start, End: end, PrevHref: prevHref, NextHref: nextHref,
	}
	// Computed main-zone total for the index subtitle (same curated rule as the
	// home Zones card). Best-effort: on error the subtitle omits the clause
	// instead of printing a fabricated or zero count.
	if hasStub {
		if c, ok := stub.(interface {
			QueryZoneMainCount(context.Context) (int64, error)
		}); ok {
			if n, merr := c.QueryZoneMainCount(r.Context()); merr == nil && n > 0 {
				vm.MainZoneCount = n
			}
		}
	} else if pool != nil {
		if n, merr := queryZoneMainZoneCount(r.Context(), pool); merr == nil && n > 0 {
			vm.MainZoneCount = n
		}
	}
	setZonesBrowseVaryHXRequest(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("Cache-Control", "no-store")
		if err := BrowseResults(vm).Render(r.Context(), w); err != nil {
			http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
		}
		return
	}
	pageMeta := render.PageMeta{Title: "Zones", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	if err := BrowsePage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

// setZonesBrowseVaryHXRequest marks browse HTML responses as varying on
// HX-Request (preserving existing Vary tokens) so caches never serve a fragment
// for a full-document request of the same URL.
func setZonesBrowseVaryHXRequest(w http.ResponseWriter) {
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
	idVal, err := strconv.ParseInt(rawID, 10, 64)
	if rawID == "" || err != nil {
		http.Error(w, "Invalid zone ID.", http.StatusBadRequest)
		return
	}
	zoneID := strconv.FormatInt(idVal, 10)
	var (
		meta    oracle2.BuildMeta
		det     *oracle2.ZoneDetail
		npcs    []oracle2.ZoneRosterRef
		objects []oracle2.ZoneRosterRef
	)
	if q, ok := getQuerier(r.Context()); ok {
		meta, err = q.QueryBuildMeta(r.Context())
		if err == nil {
			det, err = q.QueryZoneDetail(r.Context(), zoneID)
		}
		if err == nil && det != nil {
			npcs, objects, err = q.QueryZoneRoster(r.Context(), zoneID)
		}
	} else {
		pool := platform.PoolFromContext(r.Context())
		if pool == nil {
			http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
			return
		}
		meta, err = oracle2.QueryBuildMeta(r.Context(), pool)
		if err == nil {
			det, err = oracle2.QueryZoneDetail(r.Context(), pool, zoneID)
		}
		if err == nil && det != nil {
			npcs, objects, err = oracle2.QueryZoneRoster(r.Context(), pool, zoneID)
		}
	}
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if det == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		pageMeta := render.PageMeta{Title: fmt.Sprintf("Zone %s not available", rawID), Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		_ = NotFoundPage(pageMeta, rawID).Render(r.Context(), w)
		return
	}

	vm := buildDetailVM(det, meta, npcs, objects)
	parseURLPin(r, &vm)
	_, hasStub := getQuerier(r.Context())
	if err := attachZoneSpawnLayers(r.Context(), r.URL.Query().Get("map_layers"), det, &vm, hasStub); err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := attachZoneServiceLayer(r.Context(), vm.MapLayers, det, &vm, hasStub); err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	areaZoneID, _ := strconv.ParseInt(det.ID, 10, 64)
	rareOn := strings.TrimSpace(r.URL.Query().Get("rare")) == "1"
	qToggle := r.URL.Query()
	if rareOn {
		qToggle.Del("rare")
	} else {
		qToggle.Set("rare", "1")
	}
	vm.RareToggleHref = "/zones/" + url.PathEscape(det.ID)
	if enc := qToggle.Encode(); enc != "" {
		vm.RareToggleHref += "?" + enc
	}
	if rareOn {
		vm.RareOverlayOn = true
		var uimapID int64
		if det.UIMapID != nil {
			uimapID = *det.UIMapID
		}
		if !hasStub {
			if pool := platform.PoolFromContext(r.Context()); pool != nil && areaZoneID > 0 {
				rarePins, err := oracle2.QueryZoneRareSpawnPins(r.Context(), pool, areaZoneID, uimapID, vm.TargetBuild)
				if err != nil {
					http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
					return
				}
				for _, p := range rarePins {
					idStr := strconv.FormatInt(p.NPCID, 10)
					name := p.Name
					if name == "" {
						name = "NPC " + idStr
					}
					xt := fmt.Sprintf("%.2f", p.XPct)
					yt := fmt.Sprintf("%.2f", p.YPct)
					vm.RarePins = append(vm.RarePins, RarePinVM{
						ID:    idStr,
						Name:  name,
						Href:  "/npcs/" + idStr,
						XPct:  p.XPct,
						YPct:  p.YPct,
						XText: xt,
						YText: yt,
						Title: fmt.Sprintf("Listed rare NPC: %s (%s,%s)", name, xt, yt),
					})
				}
			}
		}
		vm.RareLayerNote = fmt.Sprintf(
			"%d build-matched listed rare NPC(s) from community:foreverdb shown at their first recorded world:questie spawn position on this map (position pins, not patrol paths; listing and positions are separate sources).",
			len(vm.RarePins),
		)
	}
	title := vm.Name
	if title == "" {
		title = "Zone #" + rawID
	}
	pageMeta := render.PageMeta{Title: title, Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DetailPage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

// attachZoneSpawnLayers loads world:questie spawn points only when a context
// spawn provider is injected or a PG pool is available with NO Querier stub.
// With a Querier stub and no provider it returns without touching a DB and
// leaves PinNote/SpawnPins untouched. Unknown map_layers values default to npc.
func attachZoneSpawnLayers(ctx context.Context, rawMode string, det *oracle2.ZoneDetail, vm *DetailViewModel, hasStub bool) error {
	mode := zoneSpawnParseMode(rawMode)
	vm.MapLayers = mode
	vm.MapLayerAction = "/zones/" + url.PathEscape(det.ID)
	if det.UIMapID == nil {
		return nil
	}
	zid, err := strconv.ParseInt(det.ID, 10, 64)
	if err != nil || zid <= 0 {
		return nil
	}
	var prov zoneSpawnProvider
	if p, ok := getZoneSpawnProvider(ctx); ok {
		prov = p
	} else if !hasStub {
		if pool := platform.PoolFromContext(ctx); pool != nil {
			prov = pgZoneSpawnProvider{pool: pool}
		}
	}
	if prov == nil {
		return nil
	}

	var npcRaw, objRaw []zoneSpawnPoint
	if mode == zoneSpawnModeNPC || mode == zoneSpawnModeBoth {
		npcRaw, err = prov.QueryZoneSpawnPoints(ctx, "npc", zid)
		if err != nil {
			return err
		}
	}
	if mode == zoneSpawnModeObj || mode == zoneSpawnModeBoth {
		objRaw, err = prov.QueryZoneSpawnPoints(ctx, "object", zid)
		if err != nil {
			return err
		}
	}
	npcItems, npcTotal, npcPoints := zoneSpawnSelect("npc", zid, npcRaw, zoneSpawnNPCCap)
	objItems, objTotal, objPoints := zoneSpawnSelect("object", zid, objRaw, zoneSpawnObjectCap)
	layer := zoneSpawnLayerLabel(npcItems, objItems)

	for _, group := range [][]zoneSpawnItem{npcItems, objItems} {
		for _, it := range group {
			kindLabel, titleKind := "NPC", "NPC"
			if it.Kind == "object" {
				kindLabel, titleKind = "Object", "Object"
			}
			xt, yt := fmt.Sprintf("%.2f", it.XPct), fmt.Sprintf("%.2f", it.YPct)
			vm.SpawnPins = append(vm.SpawnPins, ZoneSpawnPinVM{
				Kind: it.Kind, KindLabel: kindLabel, ID: it.ID, Name: it.Name, Href: it.Href,
				XPct: it.XPct, YPct: it.YPct, XText: xt, YText: yt,
				Title: fmt.Sprintf("%s: %s (%s,%s)", titleKind, it.Name, xt, yt),
			})
		}
	}
	vm.PinNote = zoneSpawnPinNote(mode, layer, zid, npcTotal, objTotal)
	vm.SpawnLayerCaption = zoneSpawnMapCaption(mode, layer, len(vm.Pins), len(npcItems), npcTotal, npcPoints, len(objItems), objTotal, objPoints)
	vm.SpawnTableCaption = zoneSpawnTableSummary(mode, layer, len(npcItems), npcTotal, len(objItems), objTotal)
	vm.SpawnLayerEnabled = true
	return nil
}

// parseURLPin parses ?pin=x,y,Label (0–100 percent coords). Invalid values set
// URLPinInvalid and render no marker; label is rune-truncated to 80 runes.
func parseURLPin(r *http.Request, vm *DetailViewModel) {
	q := r.URL.Query()
	if !q.Has("pin") {
		return
	}
	parts := strings.SplitN(q.Get("pin"), ",", 3)
	if len(parts) < 2 {
		vm.URLPinInvalid = true
		return
	}
	x, errX := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	y, errY := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if errX != nil || errY != nil ||
		math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) ||
		x < 0 || x > 100 || y < 0 || y > 100 {
		vm.URLPinInvalid = true
		return
	}
	label := ""
	if len(parts) == 3 {
		label = parts[2]
	}
	if label == "" {
		label = "Shared pin"
	}
	if runes := []rune(label); len(runes) > 80 {
		label = string(runes[:80])
	}
	short := label
	if runes := []rune(label); len(runes) > 28 {
		short = string(runes[:27]) + "…"
	}
	vm.URLPin = &URLPinVM{
		XPct: x, YPct: y,
		XText: strconv.FormatFloat(x, 'f', -1, 64),
		YText: strconv.FormatFloat(y, 'f', -1, 64),
		Label: label, ShortLabel: short,
	}
}

func buildDetailVM(det *oracle2.ZoneDetail, meta oracle2.BuildMeta, npcs, objects []oracle2.ZoneRosterRef) DetailViewModel {
	vm := DetailViewModel{
		ID:          det.ID,
		Name:        det.Name,
		State:       det.State,
		TargetBuild: meta.TargetBuild,
		JSONHref:    "/api/v1/zones/" + det.ID,
	}
	vm.UIMapName = det.UIMapName
	if det.UIMapID != nil {
		vm.UIMapText = "UiMap " + strconv.FormatInt(*det.UIMapID, 10)
		if det.UIMapName != "" {
			vm.UIMapText += " — " + det.UIMapName
		}
	}
	switch {
	case det.LevelRange != nil && det.LevelRangeSource == "zone":
		vm.LevelText = levelRangeText(det.LevelRange.Min, det.LevelRange.Max)
		if det.LevelRange.Tier != "" || det.LevelRange.Label != "" {
			vm.LevelNote = strings.Trim(strings.Join([]string{det.LevelRange.Tier, det.LevelRange.Label}, " · "), " ·")
		}
	case det.LevelRangeText != "":
		vm.LevelText = "Level " + det.LevelRangeText
		vm.LevelNote = "zone_level"
	default:
		vm.LevelText = "no level range recorded"
	}

	// Map art sidecar + pins.
	if det.UIMapID != nil {
		if full, base := findArtFile(*det.UIMapID, ""); full != "" {
			vm.HasArt = true
			vm.ArtURL = "/map-art/" + base
			vm.ArtW, vm.ArtH = imageSize(full)
		}
	}
	if len(det.Pins) > 0 {
		sorted := append([]oracle2.ZonePin(nil), det.Pins...)
		sort.SliceStable(sorted, func(i, j int) bool {
			if sorted[i].Kind != sorted[j].Kind {
				return sorted[i].Kind < sorted[j].Kind
			}
			if sorted[i].Name != sorted[j].Name {
				return sorted[i].Name < sorted[j].Name
			}
			return sorted[i].ID < sorted[j].ID
		})
		for _, p := range sorted {
			letter := "V"
			href := "/vendors/" + p.ID
			title := "Vendor: " + p.Name
			if p.Kind == "dungeon" {
				letter = "D"
				href = "/dungeons/" + p.ID
				title = "Dungeon: " + p.Name
			}
			if p.Name == "" {
				title = p.Kind + " " + p.ID
			}
			vm.Pins = append(vm.Pins, PinVM{
				Kind: p.Kind, Name: p.Name, Href: href,
				XPct: p.XPct, YPct: p.YPct, Letter: letter, Title: title,
			})
		}
		vm.PinNote = fmt.Sprintf("%d pin(s) from statements: dungeon entrances and vendor positions on this UiMap; no spawn layer is in the statement model.", len(vm.Pins))
	} else if det.UIMapID != nil {
		vm.PinNote = "No statement-backed pins on this UiMap (dungeon entrances and vendor positions only; no spawn layer in the statement model)."
	}

	vm.DungeonEmpty = len(det.Dungeons) == 0
	for _, d := range det.Dungeons {
		name := d.Name
		if name == "" {
			name = fmt.Sprintf("Map %d", d.ID)
		}
		vm.Dungeons = append(vm.Dungeons, DungeonVM{
			Href: "/dungeons/" + strconv.FormatInt(d.ID, 10), Name: name, InstanceType: d.InstanceType,
		})
	}

	// Derived entrance dungeons: ONLY when the client Map table has no
	// `dungeons` statement for this zone (never union/dedupe into client list).
	if len(det.Dungeons) == 0 {
		seen := make(map[string]bool)
		for _, p := range det.Pins {
			if p.Kind != "dungeon" || seen[p.ID] {
				continue
			}
			seen[p.ID] = true
			name := p.Name
			if name == "" {
				name = "Dungeon " + p.ID
			}
			vm.DerivedDungeons = append(vm.DerivedDungeons, DungeonVM{
				Href: "/dungeons/" + p.ID, Name: name, Derived: true,
			})
		}
		sort.SliceStable(vm.DerivedDungeons, func(i, j int) bool {
			if vm.DerivedDungeons[i].Name != vm.DerivedDungeons[j].Name {
				return vm.DerivedDungeons[i].Name < vm.DerivedDungeons[j].Name
			}
			return vm.DerivedDungeons[i].Href < vm.DerivedDungeons[j].Href
		})
	}

	layer, build := "world:questie", ""
	for _, n := range npcs {
		if n.Layer != "" {
			layer = n.Layer
		}
		build = n.Build
		break
	}
	if build == "" {
		for _, o := range objects {
			build = o.Build
			break
		}
	}
	vm.RosterSource = layer
	if build != "" {
		vm.RosterSource += " · build " + build
	}
	for _, n := range npcs {
		name := n.Name
		if name == "" {
			name = "NPC " + n.ID
		}
		lv := ""
		if n.Level != nil {
			lv = "level " + strconv.FormatInt(*n.Level, 10)
		}
		vm.NPCs = append(vm.NPCs, RosterItemVM{
			Href: "/npcs/" + n.ID, Name: name, MetaTxt: lv,
		})
	}
	for _, o := range objects {
		name := o.Name
		if name == "" {
			name = "Object " + o.ID
		}
		tp := ""
		if o.Type != nil {
			tp = "type id " + strconv.FormatInt(*o.Type, 10)
		}
		vm.Objects = append(vm.Objects, RosterItemVM{
			Href: "/objects/" + o.ID, Name: name, MetaTxt: tp,
		})
	}

	vm.QuestEmpty = len(det.Quests) == 0
	for _, qd := range det.Quests {
		title := qd.Title
		if title == "" {
			title = "Quest " + qd.ID
		}
		lv := ""
		if qd.Level != nil {
			lv = "level " + strconv.FormatInt(*qd.Level, 10)
		}
		vm.Quests = append(vm.Quests, QuestVM{Href: "/quests/" + qd.ID, Title: title, LevelTxt: lv})
	}
	vm.QuestChecklist, vm.QuestCheckTotal = zoneQCheckItems(vm.Quests)
	vm.ContentEmpty = len(vm.Dungeons) == 0 && len(vm.DerivedDungeons) == 0 &&
		len(vm.Quests) == 0 && len(vm.NPCs) == 0 && len(vm.Objects) == 0

	// Fields table (generic loop over every v_field_provenance row, never drop one).
	stmtsByProp := make(map[string][]oracle2.StatementRow)
	for _, st := range det.Statements {
		stmtsByProp[st.Property] = append(stmtsByProp[st.Property], st)
	}
	vm.Fields = append(vm.Fields, FieldVM{Property: "id", Label: "ID", Status: "present", Text: det.ID})
	for _, r := range det.Fields {
		text, status := formatFieldValue(r)
		vm.Fields = append(vm.Fields, FieldVM{
			Property: r.Property, Label: zonePropLabel(r.Property),
			Text: text, Status: status, HasProv: true, ProvRow: r, Statements: stmtsByProp[r.Property],
		})
	}
	vm.FieldsHeading = "Fields"
	return vm
}

func zonePropLabel(prop string) string {
	switch prop {
	case "state":
		return "State"
	case "uimap_id":
		return "UiMap ID"
	case "uimap_name":
		return "UiMap name"
	case "continent_id":
		return "Continent ID"
	case "area_bit":
		return "Area bit"
	case "assignment_area_id":
		return "Assignment area ID"
	case "parent_area_id":
		return "Parent area ID"
	case "faction_group_mask":
		return "Faction group mask"
	case "flags_1":
		return "Flags"
	case "level_range":
		return "Level range"
	case "dungeons":
		return "Dungeons"
	case "name":
		return "Name"
	case "zone_name":
		return "Client zone name"
	case "parent_uimap_id":
		return "Parent UiMap ID"
	case "continent_uimap_id":
		return "Continent UiMap ID"
	case "continent_uimap_name":
		return "Continent UiMap name"
	case "region_0":
		return "Map region 0"
	case "region_1":
		return "Map region 1"
	case "region_3":
		return "Map region 3"
	case "region_4":
		return "Map region 4"
	case "continent_region_0":
		return "Continent map region 0"
	case "continent_region_1":
		return "Continent map region 1"
	case "continent_region_3":
		return "Continent map region 3"
	case "continent_region_4":
		return "Continent map region 4"
	}
	return prop
}

func formatFieldValue(r oracle2.FieldRow) (string, string) {
	if r.ValueJSON == "" || r.ValueJSON == "null" {
		return "", "missing"
	}
	if r.Property == "level_range" {
		if lr := parseLR(r.ValueJSON); lr != "" {
			return lr, "present"
		}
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

func parseLR(raw string) string {
	var lr oracle2.ZoneLevelRange
	if err := json.Unmarshal([]byte(raw), &lr); err != nil {
		return ""
	}
	bits := []string{levelRangeText(lr.Min, lr.Max)}
	if lr.Tier != "" {
		bits = append(bits, "tier "+lr.Tier)
	}
	if lr.Label != "" {
		bits = append(bits, lr.Label)
	}
	if lr.Method != "" {
		bits = append(bits, "method "+lr.Method)
	}
	return strings.Join(bits, " · ")
}
