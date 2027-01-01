package zones

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

const mapsDefaultPageSize = 24

type MapsCardVM struct {
	ID        string
	Name      string
	Href      string
	HasArt    bool
	ArtURL    string
	ArtW      int
	ArtH      int
	Meta      string
	UIMapText string
	ArtNote   string
}

type MapsViewModel struct {
	Controls   []FilterControl
	HasFilters bool
	Cards      []MapsCardVM
	Total      int64
	Page       int
	PageSize   int
	LastPage   int
	Start      int
	End        int
	ArtOnPage  int
	PrevHref   string
	NextHref   string
}

// parseMapsFilter reuses the /zones browse filter names (q, state, continent,
// page) with a gallery default page size capped at <= 50.
func parseMapsFilter(r *http.Request) (oracle2.ZoneBrowseFilter, error) {
	f, err := parseBrowseFilter(r)
	if err != nil {
		return f, err
	}
	if _, ok := r.URL.Query()["page_size"]; ok {
		if f.PageSize > 50 {
			return f, fmt.Errorf("invalid page_size %d: max 50", f.PageSize)
		}
	} else {
		f.PageSize = mapsDefaultPageSize
	}
	return f, nil
}

func mapsBrowseHref(f oracle2.ZoneBrowseFilter, page int) string {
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
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	if f.PageSize != mapsDefaultPageSize {
		v.Set("page_size", strconv.Itoa(f.PageSize))
	}
	enc := v.Encode()
	if enc == "" {
		return "/maps"
	}
	return "/maps?" + enc
}

func handleMapsGallery(w http.ResponseWriter, r *http.Request) {
	filter, err := parseMapsFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	requestedPage := filter.Page
	queryFilter := filter
	if platform.PageOffsetOverflows(requestedPage, filter.PageSize) {
		queryFilter.Page = 1
	}
	var (
		meta     oracle2.BuildMeta
		opts     oracle2.ZoneBrowseOptions
		res      oracle2.ZoneBrowseResult
		mapNames map[int64]string
	)
	if q, ok := getQuerier(r.Context()); ok {
		meta, err = q.QueryBuildMeta(r.Context())
		if err == nil {
			opts, err = q.QueryZoneBrowseOptions(r.Context())
		}
		if err == nil {
			res, err = q.QueryZonesBrowse(r.Context(), queryFilter)
		}
	} else {
		pool := platform.PoolFromContext(r.Context())
		if pool == nil {
			http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
			return
		}
		meta, err = oracle2.QueryBuildMeta(r.Context(), pool)
		if err == nil {
			opts, err = oracle2.QueryZoneBrowseOptions(r.Context(), pool)
		}
		if err == nil {
			res, err = oracle2.QueryZonesBrowse(r.Context(), pool, queryFilter)
		}
		if err == nil {
			var loadErr error
			mapNames, loadErr = loadZoneMapNames(r.Context(), pool)
			if loadErr != nil {
				log.Printf("maps: load map names: %v", loadErr)
				mapNames = nil
			}
		}
	}
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	controls, hasFilters := buildControls(opts, filter, mapNames)
	lastPage := zoneLastPage(res.Total, res.PageSize)
	pageMeta := render.PageMeta{
		Title: "Maps", Build: meta.TargetBuild, StatementCount: meta.StatementCount,
		Description: "Browse zones and open interactive WoW Forever maps.",
	}
	if requestedPage > lastPage {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		if err := OutOfRangePage(pageMeta, requestedPage, lastPage, mapsBrowseHref(filter, lastPage), res.Total > 0, hasFilters).Render(r.Context(), w); err != nil {
			http.Error(w, "render error", http.StatusInternalServerError)
		}
		return
	}

	cards := make([]MapsCardVM, 0, len(res.Rows))
	artOnPage := 0
	for _, row := range res.Rows {
		card := MapsCardVM{
			ID:   row.ID,
			Name: row.Name,
			Href: "/zones/" + url.PathEscape(row.ID),
		}
		if card.Name == "" {
			card.Name = "Zone " + row.ID
		}
		var metaBits []string
		if row.UIMapID != nil {
			card.UIMapText = "UiMap " + strconv.FormatInt(*row.UIMapID, 10)
			metaBits = append(metaBits, card.UIMapText)
			if full, base := findArtFile(*row.UIMapID, ""); full != "" && base != "" {
				card.HasArt = true
				card.ArtURL = "/map-art/" + base
				card.ArtW, card.ArtH = imageSize(full)
				card.ArtNote = "Map art file: " + base
			}
		} else {
			card.UIMapText = "No UiMap assigned"
			metaBits = append(metaBits, card.UIMapText)
		}
		if !card.HasArt {
			card.ArtNote = "No map art file available"
		}
		if lv := levelRangeText(row.MinLevel, row.MaxLevel); lv != "" {
			metaBits = append(metaBits, lv)
		} else if row.LevelTier != "" {
			metaBits = append(metaBits, "tier "+row.LevelTier)
		}
		card.Meta = strings.Join(metaBits, " · ")
		if card.HasArt {
			artOnPage++
		}
		cards = append(cards, card)
	}

	start, end := 0, 0
	if len(cards) > 0 {
		start = (res.Page-1)*res.PageSize + 1
		end = start + len(cards) - 1
	}
	var prevHref, nextHref string
	if res.Page > 1 {
		prevHref = mapsBrowseHref(filter, res.Page-1)
	}
	if int64(res.Page*res.PageSize) < res.Total {
		nextHref = mapsBrowseHref(filter, res.Page+1)
	}
	vm := MapsViewModel{
		Controls: controls, HasFilters: hasFilters, Cards: cards,
		Total: res.Total, Page: res.Page, PageSize: res.PageSize, LastPage: lastPage,
		Start: start, End: end, ArtOnPage: artOnPage,
		PrevHref: prevHref, NextHref: nextHref,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := MapsGalleryPage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
	}
}

// handleMapsByID bridges ForeverDB-style /maps/{id} URLs to /zones/{id} after
// confirming the zone record exists (never a blind redirect to a 404 page).
func handleMapsByID(w http.ResponseWriter, r *http.Request) {
	rawID := platform.URLParam(r, "id")
	idVal, err := strconv.ParseInt(rawID, 10, 64)
	if rawID == "" || err != nil || idVal < 1 {
		http.Error(w, "Invalid map ID.", http.StatusBadRequest)
		return
	}
	idStr := strconv.FormatInt(idVal, 10)
	var det *oracle2.ZoneDetail
	if q, ok := getQuerier(r.Context()); ok {
		det, err = q.QueryZoneDetail(r.Context(), idStr)
	} else {
		pool := platform.PoolFromContext(r.Context())
		if pool == nil {
			http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
			return
		}
		det, err = oracle2.QueryZoneDetail(r.Context(), pool, idStr)
	}
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if det == nil {
		http.Error(w, "Map not found.", http.StatusNotFound)
		return
	}
	target := "/zones/" + idStr
	if raw := r.URL.RawQuery; raw != "" {
		if _, err := url.ParseQuery(raw); err != nil {
			http.Error(w, "Invalid query string.", http.StatusBadRequest)
			return
		}
		target += "?" + raw
	}
	http.Redirect(w, r, target, http.StatusMovedPermanently)
}
