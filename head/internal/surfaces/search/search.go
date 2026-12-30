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

	res, err := q.SearchEntities(ctx, rawQuery, kindFilter, limit)
	if err != nil {
		http.Error(w, "search query failed", http.StatusInternalServerError)
		return
	}

	// Spell rank data (statements property "subtext"): drives exact-name spell
	// tie ordering (lowest rank first) and the visible rank label.
	rankNums := map[string]int{}
	rankLabels := map[string]string{}
	if ids := spellHitIDs(res.Hits); len(ids) > 0 {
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

	hits := rankSearchHits(res.Hits, res.Query, rankNums)

	vm := SearchViewModel{
		Query:          res.Query,
		KindFilter:     res.KindFilter,
		Limit:          limit,
		Hits:           hits,
		LiveKinds:      searchPickerKinds(res.LiveKinds),
		ShortCircuited: res.ShortCircuited,
		SpellRanks:     rankLabels,
	}

	if strings.EqualFold(r.Header.Get("HX-Request"), "true") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := SearchResults(vm).Render(ctx, w); err != nil {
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
