package layerindex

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
)

const rarePageSize = 50

// RareQuerier abstracts the PostgreSQL lookups for the /rares surfaces so unit
// tests can run hermetically without a database pool.
type RareQuerier interface {
	BuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	RareList(ctx context.Context, q, zone string, page, pageSize int) ([]RareListRow, int64, error)
	RareZoneOptions(ctx context.Context) ([]RareZoneOption, error)
	RareDetail(ctx context.Context, id int64) (*RareDetailData, error)
}

// RareListRow is one listed rare row read from PostgreSQL.
type RareListRow struct {
	ID         int64
	Name       string
	LevelMin   int
	LevelMax   int
	HasLevel   bool
	ZoneName   string
	SpawnCount int
}

// RareZoneOption is one resolved zone facet option backed by listed rare rows.
type RareZoneOption struct {
	ID    string
	Name  string
	Count int64
}

// RarePoint is one decoded spawn coordinate from npc_spawn.points.
type RarePoint struct {
	X            float64
	Y            float64
	Z            *float64
	Map          int64
	AreaZoneName string
}

// RareDetailData is one listed rare detail read from PostgreSQL. A nil result
// with a nil error means the ID is not among the listed rares.
type RareDetailData struct {
	ID            int64
	Name          string
	Subname       string
	HasSubname    bool
	LevelMin      int
	LevelMax      int
	HasLevel      bool
	ZoneID        string
	ZoneName      string
	StatusProv    oracle2.FieldRow
	HasStatusProv bool
	LevelProv     oracle2.FieldRow
	HasLevelProv  bool
	SpawnProv     oracle2.FieldRow
	HasSpawnProv  bool
	Points        []RarePoint
}

type rareQuerierContextKey struct{}

// WithRareQuerier attaches a custom RareQuerier to ctx (for unit tests).
func WithRareQuerier(ctx context.Context, q RareQuerier) context.Context {
	return context.WithValue(ctx, rareQuerierContextKey{}, q)
}

func getRareQuerier(ctx context.Context) (RareQuerier, bool) {
	if q, ok := ctx.Value(rareQuerierContextKey{}).(RareQuerier); ok && q != nil {
		return q, true
	}
	return nil, false
}

// rareQuerierFor resolves the test hook first, then the request pool. When
// neither is present it returns nil and the handler responds 503.
func rareQuerierFor(ctx context.Context) RareQuerier {
	if q, ok := getRareQuerier(ctx); ok {
		return q
	}
	if pool := platform.PoolFromContext(ctx); pool != nil {
		return pgRareQuerier{pool: pool}
	}
	return nil
}

// RareRowVM is one rendered row on the /rares index.
type RareRowVM struct {
	ID         int64
	Href       string
	Name       string
	LevelText  string
	ZoneText   string
	SpawnText  string
	SpawnCount int
}

// RareIndexVM is the view model for /rares.
type RareIndexVM struct {
	Meta         render.PageMeta
	Title        string
	Lead         string
	Query        string
	Zone         string
	HasFilters   bool
	Zones        []RareZoneOption
	HasZoneFacet bool
	Rows         []RareRowVM
	Total        int64
	Page         int
	LastPage     int
	PageSize     int
	Start        int64
	End          int64
	PrevHref     string
	NextHref     string
	Unavailable  bool
}

// RarePointVM is one rendered spawn coordinate row.
type RarePointVM struct {
	Row          int
	X            string
	Y            string
	Z            string
	Area         string
	AreaZoneName string
}

// RareDetailVM is the view model for /rares/{id}.
type RareDetailVM struct {
	Meta          render.PageMeta
	ID            int64
	Name          string
	Subtitle      string
	HasSubtitle   bool
	LevelText     string
	ZoneText      string
	ZoneHref      string
	NPCHref       string
	JSONHref      string
	Points        []RarePointVM
	HasPoints     bool
	PointCount    int
	StatusProv    oracle2.FieldRow
	HasStatusProv bool
	SpawnProv     oracle2.FieldRow
	HasSpawnProv  bool
}

// rareZoneValid reports whether a non-empty /rares?zone= value is a positive
// integer present in the rendered rare zone option set. When the option facet
// query is unavailable (empty set) only the positive-integer shape is required
// so a facet outage does not reject every filter.
func rareZoneValid(zone string, zones []RareZoneOption) bool {
	id, err := strconv.ParseInt(zone, 10, 64)
	if err != nil || id <= 0 {
		return false
	}
	if len(zones) == 0 {
		return true
	}
	for _, opt := range zones {
		if optID, err := strconv.ParseInt(opt.ID, 10, 64); err == nil && optID == id {
			return true
		}
	}
	return false
}

func rarePageFromRequest(r *http.Request) int {
	// Match sibling layerindex page handling: non-numeric or <=0 falls back to 1.
	page := 1
	if raw := strings.TrimSpace(r.URL.Query().Get("page")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			page = v
		}
	}
	return page
}

func rareLastPage(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

func rareIndexHref(page int, q, zone string) string {
	v := url.Values{}
	v.Set("page", strconv.Itoa(page))
	if q != "" {
		v.Set("q", q)
	}
	if zone != "" {
		v.Set("zone", zone)
	}
	return "/rares?" + v.Encode()
}

func rareFormatLevel(minV, maxV int) string {
	if minV <= 0 && maxV <= 0 {
		return "Not recorded"
	}
	if maxV <= minV {
		return strconv.Itoa(minV)
	}
	return fmt.Sprintf("%d–%d", minV, maxV)
}

func rareFormatCoord(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func rareBuildMeta(ctx context.Context, q RareQuerier, title string) render.PageMeta {
	meta := render.PageMeta{Title: title}
	if bm, err := q.BuildMeta(ctx); err == nil {
		meta.Build = bm.TargetBuild
		meta.StatementCount = bm.StatementCount
	}
	return meta
}

func rareDetailRawID(r *http.Request) string {
	if v := strings.TrimSpace(platform.URLParam(r, "id")); v != "" {
		return v
	}
	if p := strings.TrimPrefix(r.URL.Path, "/rares/"); p != r.URL.Path {
		return strings.TrimSpace(p)
	}
	return ""
}

// handleRareIndex serves GET /rares.
func handleRareIndex(w http.ResponseWriter, r *http.Request) {
	if rawQ := r.URL.Query().Get("q"); strings.ContainsRune(rawQ, 0) || !utf8.ValidString(rawQ) {
		http.Error(w, "invalid search query text", http.StatusBadRequest)
		return
	}
	qsrc := rareQuerierFor(r.Context())
	if qsrc == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = RareIndexPage(RareIndexVM{
			Meta:        render.PageMeta{Title: "Rares"},
			Title:       "Rares",
			Unavailable: true,
		}).Render(r.Context(), w)
		return
	}

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	zone := strings.TrimSpace(r.URL.Query().Get("zone"))
	page := rarePageFromRequest(r)
	queryPage := page
	if platform.PageOffsetOverflows(page, rarePageSize) {
		queryPage = 1
	}

	zones, err := qsrc.RareZoneOptions(r.Context())
	if err != nil {
		zones = nil
	}
	if zone != "" && !rareZoneValid(zone, zones) {
		writeInvalidFilter(w, "zone must be a known rare zone id.", "/rares", "rares")
		return
	}

	rows, total, err := qsrc.RareList(r.Context(), q, zone, queryPage, rarePageSize)
	if err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = RareIndexPage(RareIndexVM{
			Meta:        rareBuildMeta(r.Context(), qsrc, "Rares"),
			Title:       "Rares",
			Unavailable: true,
		}).Render(r.Context(), w)
		return
	}

	lastPage := rareLastPage(total, rarePageSize)
	if page > lastPage {
		writeOutOfRange(w, r, rareBuildMeta(r.Context(), qsrc, "Rares"), "rares", "Rares",
			page, lastPage, rareIndexHref(lastPage, q, zone), total > 0)
		return
	}

	vm := RareIndexVM{
		Meta:         rareBuildMeta(r.Context(), qsrc, "Rares"),
		Title:        "Rares",
		Lead:         "Listed rare creatures and their static spawn locations.",
		Query:        q,
		Zone:         zone,
		HasFilters:   q != "" || zone != "",
		Zones:        zones,
		HasZoneFacet: len(zones) > 0,
		Rows:         make([]RareRowVM, 0, len(rows)),
		Total:        total,
		Page:         page,
		LastPage:     lastPage,
		PageSize:     rarePageSize,
	}
	for _, row := range rows {
		name := strings.TrimSpace(row.Name)
		if name == "" {
			name = fmt.Sprintf("Rare %d", row.ID)
		}
		levelText := "Not recorded"
		if row.HasLevel {
			levelText = rareFormatLevel(row.LevelMin, row.LevelMax)
		}
		zoneText := strings.TrimSpace(row.ZoneName)
		if zoneText == "" {
			zoneText = "Not recorded"
		}
		spawnText := "No spawn points recorded"
		if row.SpawnCount > 0 {
			spawnText = strconv.Itoa(row.SpawnCount)
		}
		vm.Rows = append(vm.Rows, RareRowVM{
			ID:         row.ID,
			Href:       fmt.Sprintf("/rares/%d", row.ID),
			Name:       name,
			LevelText:  levelText,
			ZoneText:   zoneText,
			SpawnText:  spawnText,
			SpawnCount: row.SpawnCount,
		})
	}
	if len(rows) > 0 {
		start := int64((page-1)*rarePageSize) + 1
		end := start + int64(len(rows)) - 1
		if end > total {
			end = total
		}
		vm.Start, vm.End = start, end
	}
	if page > 1 {
		vm.PrevHref = rareIndexHref(page-1, q, zone)
	}
	if int64(page*rarePageSize) < total {
		vm.NextHref = rareIndexHref(page+1, q, zone)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Header.Get("HX-Request") == "true" {
		_ = RareBrowseResultsFragment(vm).Render(r.Context(), w)
		return
	}
	_ = RareIndexPage(vm).Render(r.Context(), w)
}

// handleRareDetail serves GET /rares/{id}.
func handleRareDetail(w http.ResponseWriter, r *http.Request) {
	rawID := rareDetailRawID(r)
	id, err := strconv.ParseInt(rawID, 10, 64)
	if rawID == "" || err != nil {
		http.Error(w, "Invalid rare ID.", http.StatusBadRequest)
		return
	}
	qsrc := rareQuerierFor(r.Context())
	if qsrc == nil {
		http.Error(w, "Rare data is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	}
	data, err := qsrc.RareDetail(r.Context(), id)
	if err != nil {
		http.Error(w, "Rare data is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	}
	if data == nil {
		http.NotFound(w, r)
		return
	}

	name := strings.TrimSpace(data.Name)
	if name == "" {
		name = fmt.Sprintf("Rare %d", data.ID)
	}
	levelText := "Not recorded"
	if data.HasLevel {
		levelText = rareFormatLevel(data.LevelMin, data.LevelMax)
	}
	zoneText := strings.TrimSpace(data.ZoneName)
	zoneHref := ""
	if zoneText == "" {
		zoneText = "Not recorded"
	} else if data.ZoneID != "" && data.ZoneID != "0" {
		zoneHref = "/zones/" + data.ZoneID
	}
	vm := RareDetailVM{
		Meta:          rareBuildMeta(r.Context(), qsrc, name),
		ID:            data.ID,
		Name:          name,
		Subtitle:      data.Subname,
		HasSubtitle:   data.HasSubname && strings.TrimSpace(data.Subname) != "",
		LevelText:     levelText,
		ZoneText:      zoneText,
		ZoneHref:      zoneHref,
		NPCHref:       fmt.Sprintf("/npcs/%d", data.ID),
		JSONHref:      fmt.Sprintf("/api/v1/npcs/%d", data.ID),
		HasPoints:     len(data.Points) > 0,
		PointCount:    len(data.Points),
		StatusProv:    data.StatusProv,
		HasStatusProv: data.HasStatusProv,
		SpawnProv:     data.SpawnProv,
		HasSpawnProv:  data.HasSpawnProv && len(data.Points) > 0,
	}
	for i, p := range data.Points {
		zText := "—"
		if p.Z != nil {
			zText = rareFormatCoord(*p.Z)
		}
		vm.Points = append(vm.Points, RarePointVM{
			Row:          i + 1,
			X:            rareFormatCoord(p.X),
			Y:            rareFormatCoord(p.Y),
			Z:            zText,
			Area:         strconv.FormatInt(p.Map, 10),
			AreaZoneName: strings.TrimSpace(p.AreaZoneName),
		})
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = RareDetailPage(vm).Render(r.Context(), w)
}

// rareParseLevelJSON decodes npc.level values like [12, 12] or [11, 12].
func rareParseLevelJSON(raw string) (minV, maxV int, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return 0, 0, false
	}
	var pair []int
	if err := json.Unmarshal([]byte(raw), &pair); err == nil && len(pair) > 0 {
		lo, hi := pair[0], pair[0]
		if len(pair) > 1 && pair[1] > 0 {
			hi = pair[1]
		}
		if lo <= 0 {
			return 0, 0, false
		}
		return lo, hi, true
	}
	var single int
	if err := json.Unmarshal([]byte(raw), &single); err == nil && single > 0 {
		return single, single, true
	}
	return 0, 0, false
}
