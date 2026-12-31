package home

import (
	"context"
	"fmt"
	"net/http"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/static"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Querier abstracts home page DB lookups for unit tests.
type Querier interface {
	QueryEntityCounts(ctx context.Context) (map[string]int64, error)
	QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	// QueryTalentCount returns the /talents-derived talent total. It is part of
	// the seam (not optional) so the homepage talent card can never fall back
	// to the residual public.entities count (432) when the statement-model
	// derivation (467) is available.
	QueryTalentCount(ctx context.Context) (int64, error)
}

type querierContextKey struct{}

// WithQuerier attaches a custom Querier to ctx (for unit tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, querierContextKey{}, q)
}

func querierFromContext(ctx context.Context) Querier {
	if q, ok := ctx.Value(querierContextKey{}).(Querier); ok && q != nil {
		return q
	}
	return nil
}

// poolQuerier is the production home querier over a *pgxpool.Pool. It mirrors
// the hermetic stubs' surface so handleHome has a single data path, and it
// implements CuratedQuerier so the curated primaries + scope chips render as
// they did before the seam was unified.
type poolQuerier struct{ pool *pgxpool.Pool }

func (q poolQuerier) QueryEntityCounts(ctx context.Context) (map[string]int64, error) {
	return oracle2.QueryEntityCounts(ctx, q.pool)
}

func (q poolQuerier) QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.QueryBuildMeta(ctx, q.pool)
}

func (q poolQuerier) QueryTalentCount(ctx context.Context) (int64, error) {
	return oracle2.QueryTalentCount(ctx, q.pool)
}

func (q poolQuerier) QueryCuratedCounts(ctx context.Context) (map[string]int64, error) {
	return QueryCuratedCounts(ctx, q.pool)
}

var _ CuratedQuerier = poolQuerier{}

// KindCard represents one entity-kind summary card on the home page.
type KindCard struct {
	Kind      string
	Label     string
	Href      string
	CountText string
}

type kindSpec struct {
	kind  string
	label string
	href  string
}

var indexKinds = []kindSpec{
	{kind: "quest", label: "Quests", href: "/quests"},
	{kind: "spell", label: "Spells", href: "/spells"},
	{kind: "item", label: "Items", href: "/items"},
	{kind: "npc", label: "NPCs", href: "/npcs"},
	{kind: "object", label: "Objects", href: "/objects"},
	{kind: "zone", label: "Zones", href: "/zones"},
	{kind: "dungeon", label: "Dungeons", href: "/dungeons"},
	{kind: "item_set", label: "Sets", href: "/item-sets"},
}

func buildKindCards(counts map[string]int64) []KindCard {
	cards := make([]KindCard, 0, len(indexKinds))
	for _, spec := range indexKinds {
		countText := "not available in this build"
		if n, ok := counts[spec.kind]; ok {
			countText = fmt.Sprintf("%s records in this build", render.FormatInt(n))
		}
		cards = append(cards, KindCard{
			Kind:      spec.kind,
			Label:     spec.label,
			Href:      spec.href,
			CountText: countText,
		})
	}
	return cards
}

// IntentCard represents one surface card inside a player-intent group on home.
type IntentCard struct {
	Label        string
	Href         string
	Glyph        string
	CountText    string
	CountKind    string
	HasCount     bool
	HasScope     bool
	ScopeSummary string
	ScopeBody    string
}

// IntentCardGroup is one titled group of intent cards on home.
type IntentCardGroup struct {
	Key   string
	Title string
	Cards []IntentCard
}

// IntentHomeSummary is the SQL-backed summary line above the home intent grid.
type IntentHomeSummary struct {
	Groups    []IntentCardGroup
	Statement int64
	HasStmt   bool
	Kinds     int
	Surfaces  int
	// Showcase holds the three featured preview records read from the held
	// statement store (owner-locked S1 Variant C). Zero value = not rendered.
	Showcase HomeShowcase
}

// applyCardCount fills the count fields of one intent card from the raw and
// curated count maps. The primary figure is the linked destination index
// total (the same raw public.entities count the destination page reports in
// its "Showing … of N results" line, fresh-eyes P0-7): a home card must never
// disagree with the page its href opens. The curated in-game population is
// still measured and disclosed inside the closed "Counts & scope" drawer, not
// shown as the card figure. The talents card carries the rebuilt
// Trait*-derived total (467) with a note naming its source, not the residual
// Classic-Era rows.
func applyCardCount(ic *IntentCard, kind string, counts, curated map[string]int64) {
	n, ok := counts[kind]
	if !ok {
		return
	}
	ic.CountText = render.FormatInt(n)
	ic.CountKind = kind
	ic.HasCount = true
	if cn, isCurated := curated[kind]; isCurated {
		if summary, body, ok := scopeChip(kind, cn, n); ok {
			ic.HasScope = true
			ic.ScopeSummary = summary
			ic.ScopeBody = body
		}
	}
	if kind == "talent" {
		ic.HasScope = true
		ic.ScopeSummary = scopeSummaryText
		ic.ScopeBody = talentScopeBody(n)
	}
}

func buildIntentHomeSummary(counts, curated map[string]int64, meta oracle2.BuildMeta) IntentHomeSummary {
	// Deduplicate shared hub hrefs within a group (Factions and Reputation both
	// point to the /reputation overview hub) and carry over a known count kind.
	var groups []IntentCardGroup
	for _, g := range render.DatabaseGroups() {
		ig := IntentCardGroup{Key: g.Key, Title: g.Title}
		localIdx := map[string]int{}
		for _, l := range g.Links {
			if idx, ok := localIdx[l.Href]; ok {
				if l.CountKind != "" {
					applyCardCount(&ig.Cards[idx], l.CountKind, counts, curated)
				}
				continue
			}
			ic := IntentCard{Label: l.Label, Href: l.Href, Glyph: l.Glyph, CountText: "Browse"}
			if l.CountKind != "" {
				applyCardCount(&ic, l.CountKind, counts, curated)
			}
			localIdx[l.Href] = len(ig.Cards)
			ig.Cards = append(ig.Cards, ic)
		}
		groups = append(groups, ig)
	}
	// Fresh-eyes P2: What's new belongs with the world/events group on the
	// home grid, not in Combat & loot. Only the home grid moves it; the shared
	// render.DatabaseGroups taxonomy (header menu, footer, sitemaps) stays
	// untouched, and the moved card keeps its exact href and label.
	const whatsNewHref = "/whats-new"
	var moved *IntentCard
	for gi := range groups {
		if groups[gi].Title == "The world" {
			continue
		}
		cards := groups[gi].Cards[:0]
		for _, c := range groups[gi].Cards {
			if c.Href == whatsNewHref && moved == nil {
				cc := c
				moved = &cc
				continue
			}
			cards = append(cards, c)
		}
		groups[gi].Cards = cards
	}
	if moved != nil {
		for gi := range groups {
			if groups[gi].Title == "The world" {
				groups[gi].Cards = append(groups[gi].Cards, *moved)
				break
			}
		}
	}
	return IntentHomeSummary{
		Groups:    groups,
		Statement: meta.StatementCount,
		HasStmt:   meta.StatementCount > 0,
		Kinds:     len(counts),
		Surfaces:  len(render.PublicSurfacePaths()),
	}
}

// Routes exports the home surface's HTTP routes (/, HTML sitemap, XML sitemap).
func Routes() []platform.Route {
	return []platform.Route{
		{
			Method:  http.MethodGet,
			Pattern: "/",
			Handler: handleHome,
		},
		{
			Method:  http.MethodGet,
			Pattern: "/sitemap",
			Handler: handleSitemapPage,
		},
		{
			Method:  http.MethodGet,
			Pattern: "/sitemap-pages.xml",
			Handler: handleSitemapXML,
		},
		// F12 honesty stubs: favicon, robots and a sitemap index used to 404.
		{
			Method:  http.MethodGet,
			Pattern: "/favicon.ico",
			Handler: handleFavicon,
		},
		{
			Method:  http.MethodGet,
			Pattern: "/robots.txt",
			Handler: handleRobotsTXT,
		},
		{
			Method:  http.MethodGet,
			Pattern: "/sitemap.xml",
			Handler: handleSitemapIndexRedirect,
		},
	}
}

// handleFavicon serves the embedded SVG glyph at the classic /favicon.ico
// path so browsers stop logging a 404 (dwight F12).
func handleFavicon(w http.ResponseWriter, r *http.Request) {
	data, err := static.FS.ReadFile("favicon.svg")
	if err != nil {
		http.Error(w, "favicon unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

// handleRobotsTXT allows all crawlers and points them at the sitemap index.
// The Sitemap directive requires an absolute URL, derived from the request
// host like /sitemap-pages.xml does.
func handleRobotsTXT(w http.ResponseWriter, r *http.Request) {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	} else if proto := r.Header.Get("X-Forwarded-Proto"); proto == "https" || proto == "http" {
		scheme = proto
	}
	host := r.Host
	if host == "" {
		host = "localhost"
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("User-agent: *\nAllow: /\n\nSitemap: " + scheme + "://" + host + "/sitemap.xml\n"))
}

// handleSitemapIndexRedirect points /sitemap.xml at the existing full
// sitemap-pages.xml (dwight F12) instead of 404ing.
func handleSitemapIndexRedirect(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/sitemap-pages.xml", http.StatusMovedPermanently)
}

func handleHome(w http.ResponseWriter, r *http.Request) {
	q := querierFromContext(r.Context())
	if q == nil {
		pool := platform.PoolFromContext(r.Context())
		if pool == nil {
			http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
			return
		}
		q = poolQuerier{pool}
	}
	counts, err := q.QueryEntityCounts(r.Context())
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	// The talent card must render the /talents-derived statement-model total,
	// never the residual public.entities row count (432), so the seam's
	// QueryTalentCount replaces the raw "talent" entry before the cards build.
	talentCount, err := q.QueryTalentCount(r.Context())
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if counts == nil {
		counts = make(map[string]int64)
	}
	counts["talent"] = talentCount
	meta, err := q.QueryBuildMeta(r.Context())
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	var curated map[string]int64
	if cq, ok := q.(CuratedQuerier); ok {
		if curated, err = cq.QueryCuratedCounts(r.Context()); err != nil {
			http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	pageMeta := render.PageMeta{
		Title:          "Notthott — Don't search. Ask.",
		FullTitle:      true,
		Build:          meta.TargetBuild,
		StatementCount: meta.StatementCount,
	}
	cards := buildKindCards(counts)
	summary := buildIntentHomeSummary(counts, curated, meta)
	if sq, ok := q.(ShowcaseQuerier); ok {
		showcase, serr := sq.QueryHomeShowcase(r.Context())
		if serr != nil {
			http.Error(w, "database error: "+serr.Error(), http.StatusInternalServerError)
			return
		}
		summary.Showcase = showcase
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := HomePageWithSummary(pageMeta, cards, summary).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}
