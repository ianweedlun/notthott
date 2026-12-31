package search

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// Querier abstracts search DB lookups for unit tests.
type Querier interface {
	QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	SearchEntities(ctx context.Context, query, kindFilter string, limit int) (oracle2.SearchResponse, error)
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

type pgQuerier struct{}

func (pgQuerier) QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return oracle2.BuildMeta{}, nil
	}
	return oracle2.QueryBuildMeta(ctx, pool)
}

func (pgQuerier) SearchEntities(ctx context.Context, query, kindFilter string, limit int) (oracle2.SearchResponse, error) {
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return oracle2.SearchResponse{}, nil
	}
	return oracle2.SearchEntities(ctx, pool, query, kindFilter, limit)
}

// spellRankQuerier is an optional querier capability: it returns the "subtext"
// statement for each spell entity (e.g. "Rank 1"), used to rank exact-name
// spell ties by their lowest rank and to show the rank label on /search rows.
type spellRankQuerier interface {
	SpellRankSubtexts(ctx context.Context, ids []string) (map[string]string, error)
}

func (pgQuerier) SpellRankSubtexts(ctx context.Context, ids []string) (map[string]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT DISTINCT ON (entity_id)
       entity_id, value_json #>> '{}'
  FROM public.statements
 WHERE kind = 'spell'
   AND property = 'subtext'
   AND entity_id = ANY($1)
 ORDER BY entity_id, rank DESC, guid ASC`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string, len(ids))
	for rows.Next() {
		var id, subtext string
		if err := rows.Scan(&id, &subtext); err != nil {
			return nil, err
		}
		out[id] = subtext
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// spellIconQuerier is an optional querier capability: it returns the held
// icon_id statement for each spell entity. The search JSON payload leaves
// spell icon_id null (API parity), so the /search HTML view enriches its own
// view model with ONE batched read-only query per page (never N+1).
type spellIconQuerier interface {
	SpellIconIDs(ctx context.Context, ids []string) (map[string]int64, error)
}

func (pgQuerier) SpellIconIDs(ctx context.Context, ids []string) (map[string]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT DISTINCT ON (entity_id)
       entity_id, value_json #>> '{}'
  FROM public.statements
 WHERE kind = 'spell'
   AND property = 'icon_id'
   AND entity_id = ANY($1)
 ORDER BY entity_id, rank DESC, guid ASC`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int64, len(ids))
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		if n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && n > 0 {
			out[id] = n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// enrichSpellIcons copies hits and fills IconID for spell rows from the held
// statements (HTML view model only; the JSON API payload is untouched). A
// failed icon lookup degrades to the neutral placeholder tile.
func enrichSpellIcons(ctx context.Context, q Querier, hits []oracle2.SearchHit) []oracle2.SearchHit {
	ids := spellHitIDs(hits)
	if len(ids) == 0 {
		return hits
	}
	iq, ok := q.(spellIconQuerier)
	if !ok {
		return hits
	}
	icons, err := iq.SpellIconIDs(ctx, ids)
	if err != nil || len(icons) == 0 {
		return hits
	}
	out := make([]oracle2.SearchHit, len(hits))
	copy(out, hits)
	for i := range out {
		if out[i].Kind != "spell" || out[i].IconID != 0 {
			continue
		}
		if iconID, ok := icons[out[i].ID]; ok && iconID > 0 {
			out[i].IconID = iconID
		}
	}
	return out
}

// searchDeadNameKinds are live entity kinds that hold zero name/title
// statements in the statement model, so they can never match a name query
// (dwight F4: /search?q=...&kind=<each> returns 0 for every query). The
// routes and the API keep accepting them; they are only hidden from the
// advertised kind picker and the live-kinds summary.
var searchDeadNameKinds = map[string]bool{
	"item_detail":     true,
	"item_source":     true,
	"npc_rare":        true,
	"npc_spawn":       true,
	"object_spawn":    true,
	"quest_relation":  true,
	"taxi_node":       true,
	"taxi_path":       true,
	"trainer_service": true,
	"zone_level":      true,
}

// searchPickerKinds filters the live kinds down to the kinds that can actually
// match a name search (dwight F4): every kind offered by the picker must have
// at least one name/title statement in the fixture.
func searchPickerKinds(live []string) []string {
	out := make([]string, 0, len(live))
	for _, k := range live {
		if !searchDeadNameKinds[k] {
			out = append(out, k)
		}
	}
	return out
}

// filterInternalKindHits drops internal statement-only kinds (item_detail,
// object_spawn, npc_spawn, item_source, quest_relation, trainer_service and
// the other dead-name kinds) from the hits the HTML handler renders, so real
// /search pages never show internal groups such as "Item detail rows" or
// "Object spawn rows" (they surface mainly on exact-ID queries). The
// SearchPage template itself is untouched: it still renders whatever
// LiveKinds/Hits a caller hands it.
func filterInternalKindHits(hits []oracle2.SearchHit) []oracle2.SearchHit {
	out := make([]oracle2.SearchHit, 0, len(hits))
	for _, h := range hits {
		if !searchDeadNameKinds[h.Kind] {
			out = append(out, h)
		}
	}
	return out
}

// Routes exports the search surface's HTTP routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/search", Handler: handleSearch},
	}
}

// SearchViewModel holds template data for /search.
type SearchViewModel struct {
	Query          string
	KindFilter     string
	Limit          int
	Hits           []oracle2.SearchHit
	LiveKinds      []string
	ShortCircuited bool
	// SpellRanks maps spell entity ID -> display rank label ("Rank 1") for
	// spells whose subtext carries rank data. Unranked spells are absent.
	SpellRanks map[string]string
	// KindCounts carries per-kind totals ONLY when the hit set is complete
	// (fewer ranked rows than the page cap); nil on a capped page so kind
	// quick-tabs never print a page-cap number as an exact count.
	KindCounts map[string]int
}

func handleSearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q, ok := getQuerier(ctx)
	if !ok {
		q = pgQuerier{}
	}

	rawQuery := strings.TrimSpace(r.URL.Query().Get("q"))
	if err := oracle2.ValidateSearchQuery(rawQuery); err != nil {
		http.Error(w, "invalid_query: query must be valid UTF-8 without NUL bytes", http.StatusBadRequest)
		return
	}
	kindFilter := strings.TrimSpace(r.URL.Query().Get("kind"))
	limit := 50
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		if n, err := strconv.Atoi(rawLimit); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}

	// Multi-token queries are post-filtered for relevance below, so fetch a
	// deeper candidate pool (oracle2 caps at 100) to keep the filter from
	// starving the page; the response is truncated back to `limit` after
	// filtering and ranking.
	fetchLimit := limit
	if isMultiTokenQuery(rawQuery) {
		fetchLimit = limit * 2
		if fetchLimit < 100 {
			fetchLimit = 100
		}
		if fetchLimit > 100 {
			fetchLimit = 100
		}
	}

	res, err := q.SearchEntities(ctx, rawQuery, kindFilter, fetchLimit)
	if err != nil {
		http.Error(w, "search query failed", http.StatusInternalServerError)
		return
	}
	fetchedRaw := len(res.Hits)

	// HTML presentation filtering (Wave A): internal statement-only kinds
	// never render as groups on real pages, and multi-token queries keep
	// only genuine token-boundary / concatenated matches. The JSON API
	// surface is untouched (it has its own kind allowlist in apiv1).
	candidates := filterMultiTokenHits(filterInternalKindHits(res.Hits), res.Query)

	// Spell rank data (statements property "subtext"): drives exact-name spell
	// tie ordering (lowest rank first) and the visible rank label.
	rankNums := map[string]int{}
	rankLabels := map[string]string{}
	if ids := spellHitIDs(candidates); len(ids) > 0 {
		if rq, ok := q.(spellRankQuerier); ok {
			subtexts, err := rq.SpellRankSubtexts(ctx, ids)
			if err != nil {
				http.Error(w, "search query failed", http.StatusInternalServerError)
				return
			}
			for id, subtext := range subtexts {
				if n, label, ok := parseSpellRank(subtext); ok {
					rankNums[id] = n
					rankLabels[id] = label
				}
			}
		}
	}

	hits := rankSearchHits(candidates, res.Query, rankNums)
	if len(hits) > limit {
		hits = hits[:limit]
	}
	// HTML-only spell icon enrichment: one batched read-only lookup for the
	// page's spell rows (the search JSON keeps icon_id null for parity).
	hits = enrichSpellIcons(ctx, q, hits)

	// Kind tab count badges only carry exact totals: when the hit set is
	// complete (fewer rows than the page cap), per-kind counts from the ranked
	// rows are the true totals. A capped page prints no numeric badge.
	var kindCounts map[string]int
	if res.Query != "" && len(hits) > 0 && len(hits) < limit && fetchedRaw < fetchLimit {
		kindCounts = make(map[string]int)
		for _, h := range hits {
			kindCounts[h.Kind]++
		}
	}

	vm := SearchViewModel{
		Query:          res.Query,
		KindFilter:     res.KindFilter,
		Limit:          limit,
		Hits:           hits,
		LiveKinds:      searchPickerKinds(res.LiveKinds),
		ShortCircuited: res.ShortCircuited,
		SpellRanks:     rankLabels,
		KindCounts:     kindCounts,
	}

	if strings.EqualFold(r.Header.Get("HX-Request"), "true") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// Canonical pushed URL built by the same SearchURL helper the tabs use
		// (single q, kind only when non-empty) so htmx history never records a
		// duplicated q or an empty kind=.
		w.Header().Set("HX-Push-Url", vm.SearchURL(vm.KindFilter))
		if err := searchHTMXResponse(vm).Render(ctx, w); err != nil {
			http.Error(w, "render error", http.StatusInternalServerError)
		}
		return
	}

	buildMeta, _ := q.QueryBuildMeta(ctx)
	title := "Search"
	if vm.Query != "" {
		title = "Search: " + vm.Query
	}
	meta := render.PageMeta{
		Title:          title,
		Build:          buildMeta.TargetBuild,
		StatementCount: buildMeta.StatementCount,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := SearchPage(meta, vm).Render(ctx, w); err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
	}
}
