package embed

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline/recipes"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// DefaultBuild is the pinned-build fallback used when no statement store is
// connected (same fallback as the Python head's embed docs page).
const DefaultBuild = "1.60.1.71619"

const PublicOrigin = "https://notthott.bot"

// Querier abstracts build metadata lookup for unit tests.
type Querier interface {
	QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
}

type querierContextKey struct{}

// WithQuerier attaches a custom Querier to ctx (for unit tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, querierContextKey{}, q)
}

func getQuerier(ctx context.Context) Querier {
	if q, ok := ctx.Value(querierContextKey{}).(Querier); ok && q != nil {
		return q
	}
	return nil
}

// Routes exports the embed surface's HTTP routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/embed/tooltips.js", Handler: handleTooltipsJS},
		{Method: http.MethodHead, Pattern: "/embed/tooltips.js", Handler: handleTooltipsJS},
		{Method: http.MethodOptions, Pattern: "/embed/tooltips.js", Handler: handleTooltipsOptions},
		{Method: http.MethodGet, Pattern: "/embed", Handler: handleEmbedDocs},
		{Method: http.MethodGet, Pattern: "/embed/tooltip/item-stats/{id}", Handler: handleItemStats},
	}
}

func setCORSReadOnly(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
}

func handleTooltipsJS(w http.ResponseWriter, r *http.Request) {
	setCORSReadOnly(w)
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("Content-Length", strconv.Itoa(len(tooltipsJS)))
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write([]byte(tooltipsJS))
}

func handleTooltipsOptions(w http.ResponseWriter, r *http.Request) {
	setCORSReadOnly(w)
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD")
	w.WriteHeader(http.StatusNoContent)
}

type itemStatJSON struct {
	Label string `json:"label"`
	Value int    `json:"value"`
}

// handleItemStats serves the top mapped item_stats bonuses for the tooltip
// script. Unmapped stat_type_id values are omitted from the visible tooltip
// payload. Without a pool or the item_stats sidecar it answers 503 so the
// script simply renders the tooltip without stat lines.
func handleItemStats(w http.ResponseWriter, r *http.Request) {
	setCORSReadOnly(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	id, err := strconv.ParseInt(platform.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid item id"}`))
		return
	}
	pool := platform.PoolFromContext(r.Context())
	if pool == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"item_stats sidecar not loaded"}`))
		return
	}
	ctx := r.Context()
	var hasSidecar bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('item_stats') IS NOT NULL`).Scan(&hasSidecar); err != nil || !hasSidecar {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"item_stats sidecar not loaded"}`))
		return
	}
	rows, err := pool.Query(ctx, `SELECT stat_type_id, value_int FROM item_stats WHERE item_id = $1 ORDER BY stat_type_id LIMIT 12`, id)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"item_stats sidecar not loaded"}`))
		return
	}
	defer rows.Close()
	stats := []itemStatJSON{}
	for rows.Next() {
		var statTypeID, valueInt int
		if err := rows.Scan(&statTypeID, &valueInt); err != nil {
			break
		}
		if valueInt == 0 {
			continue
		}
		label := recipes.StatTypeName(statTypeID)
		if strings.HasPrefix(label, "Stat type ") {
			continue
		}
		stats = append(stats, itemStatJSON{Label: label, Value: valueInt})
		if len(stats) >= 8 {
			break
		}
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "stats": stats})
}

// KindRow describes an example used by the table, snippet and live demos.
type KindRow struct {
	Kind      string
	Plural    string
	ExampleID string
	Name      string
}

func (row KindRow) attribute() string { return row.Kind + ":" + row.ExampleID }
func (row KindRow) path() string      { return "/" + row.Plural + "/" + row.ExampleID }

// EmbedViewModel carries the embed docs page data.
type EmbedViewModel struct {
	Meta           render.PageMeta
	BuildVersion   string
	Attribution    string
	Kinds          []KindRow
	ExampleSnippet string
}

var embedKinds = []KindRow{
	{Kind: "item", Plural: "items", ExampleID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker"},
	{Kind: "spell", Plural: "spells", ExampleID: "21992", Name: "Thunderfury"},
	{Kind: "quest", Plural: "quests", ExampleID: "5", Name: "Jitters' Growling Gut"},
	{Kind: "npc", Plural: "npcs", ExampleID: "3", Name: "Flesh Eater"},
	{Kind: "object", Plural: "objects", ExampleID: "31", Name: "Old Lion Statue"},
	{Kind: "item-set", Plural: "item-sets", ExampleID: "1", Name: "The Gladiator"},
	{Kind: "dungeon", Plural: "dungeons", ExampleID: "36", Name: "Deadmines"},
	{Kind: "zone", Plural: "zones", ExampleID: "145", Name: "Algaz Gate"},
	{Kind: "faction", Plural: "factions", ExampleID: "1", Name: "PLAYER, Human"},
	{Kind: "mount", Plural: "mounts", ExampleID: "45", Name: "Nightsaber"},
	{Kind: "title", Plural: "titles", ExampleID: "144", Name: "Bloodsail Admiral %s"},
}

func exampleSnippet(kinds []KindRow) string {
	var snippet strings.Builder
	fmt.Fprintf(&snippet, `<script src="%s/embed/tooltips.js" defer></script>`, PublicOrigin)
	for _, row := range kinds {
		fmt.Fprintf(&snippet, "\n"+`<a href="%s%s" data-notthott="%s">%s</a>`,
			PublicOrigin, row.path(), row.attribute(), html.EscapeString(row.Name))
	}
	return snippet.String()
}

func handleEmbedDocs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	meta := oracle2.BuildMeta{}
	if q := getQuerier(ctx); q != nil {
		if m, err := q.QueryBuildMeta(ctx); err == nil {
			meta = m
		}
	} else if pool := platform.PoolFromContext(ctx); pool != nil {
		if m, err := oracle2.QueryBuildMeta(ctx, pool); err == nil {
			meta = m
		}
	}
	buildVersion := meta.TargetBuild
	if buildVersion == "" {
		buildVersion = DefaultBuild
	}
	vm := EmbedViewModel{
		Meta: render.PageMeta{
			Title:          "Embed tooltips",
			Build:          meta.TargetBuild,
			StatementCount: meta.StatementCount,
		},
		BuildVersion:   buildVersion,
		Attribution:    "Data: Notthott · WoW: Forever " + buildVersion,
		Kinds:          embedKinds,
		ExampleSnippet: exampleSnippet(embedKinds),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := EmbedPage(vm).Render(ctx, w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}
