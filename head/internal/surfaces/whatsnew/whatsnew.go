// Package whatsnew renders /whats-new: a deterministic, SQL-verifiable index of
// the pinned entity diff (New finds, Changed samples, per-kind coverage, and
// links into the /diff browser and /api/v1/diff open API). It reuses the exact
// artifact loader and read-only policy gate of /diff and /api/v1/diff, and
// resolves record names/icons from the served PostgreSQL database read-only.
package whatsnew

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/surfaces/diff"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// DefaultIconDir is the self-hosted icon sidecar directory default (same as
	// the server's --icons-dir flag); it is only stat'ed to decide <img> vs placeholder.
	DefaultIconDir = "/home/ian/notthott-icons"

	// NewSampleSize is how many first-only_live rows per kind "New finds" lists.
	// It matches the deterministic ORDER BY rowid order of store.Entities and /api/v1/diff/{kind}.
	NewSampleSize = 6

	// ChangedSampleSize is the deterministic first-page changed sample size per kind.
	ChangedSampleSize = 4
)

var iconDir = DefaultIconDir

// diffStoreAPI is the subset of oracle2.DiffStore the handler uses; it lets
// hermetic tests substitute an in-memory store when no PG pool is available.
type diffStoreAPI interface {
	HasKind(kind string) bool
	Entities(kind, verdict string, page, pageSize int) ([]oracle2.DiffEntityRow, int, error)
	Close() error
}

// loadDiffDataWithPool is the production loader seam (tests may substitute).
var loadDiffDataWithPool = func(ctx context.Context, pool *pgxpool.Pool, path, policy, servedBuild string) (diffStoreAPI, diff.DiffData, error) {
	return diff.LoadDiffDataWithPool(ctx, pool, path, policy, servedBuild)
}

// SetIconDir sets the icon sidecar directory used for sidecar presence checks
// (wired from the server's --icons-dir flag in main).
func SetIconDir(dir string) {
	if strings.TrimSpace(dir) == "" {
		iconDir = DefaultIconDir
		return
	}
	iconDir = dir
}

// Routes exports the what's-new surface routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/whats-new", Handler: handleWhatsNew},
	}
}

var kindLabels = map[string]string{
	"item":   "Items",
	"spell":  "Spells",
	"quest":  "Quests",
	"npc":    "NPCs",
	"object": "Objects",
}

// kindDisplayOrder puts the player-facing kinds first (items, spells, quests,
// then NPCs and objects), intersected with what the artifact actually holds.
var kindDisplayOrder = []string{"item", "spell", "quest", "npc", "object"}

// EntityMeta carries served-DB display metadata for one diff row.
type EntityMeta struct {
	Name    string
	IconID  int64
	Quality *int
}

// Querier abstracts served-DB build metadata and name/icon resolution for tests.
type Querier interface {
	QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	EntityMeta(ctx context.Context, kind string, ids []string) (map[string]EntityMeta, error)
}

type querierContextKey struct{}

// WithQuerier attaches a custom Querier to ctx (used by hermetic unit tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, querierContextKey{}, q)
}

type poolQuerier struct {
	pool *pgxpool.Pool
}

func (q poolQuerier) QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.QueryBuildMeta(ctx, q.pool)
}

func (q poolQuerier) EntityMeta(ctx context.Context, kind string, ids []string) (map[string]EntityMeta, error) {
	out := make(map[string]EntityMeta, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	nameProp := "name"
	if kind == "quest" {
		nameProp = "title"
	}
	rows, err := q.pool.Query(ctx, `
SELECT entity_id, property, value_json #>> '{}'
  FROM public.v_field_provenance
 WHERE kind = $1 AND entity_id = ANY($2)
   AND (property = $3 OR property = 'icon_id' OR property = 'quality')`, kind, ids, nameProp)
	if err != nil {
		return nil, fmt.Errorf("query entity meta (%s): %w", kind, err)
	}
	defer rows.Close()
	for rows.Next() {
		var eid, prop, val string
		if err := rows.Scan(&eid, &prop, &val); err != nil {
			return nil, fmt.Errorf("scan entity meta (%s): %w", kind, err)
		}
		m := out[eid]
		switch prop {
		case nameProp:
			m.Name = val
		case "icon_id":
			var id int64
			if err := json.Unmarshal([]byte(val), &id); err == nil && id > 0 {
				m.IconID = id
			}
		case "quality":
			var qid int
			if err := json.Unmarshal([]byte(val), &qid); err == nil && qid >= 0 {
				m.Quality = &qid
			}
		}
		out[eid] = m
	}
	return out, rows.Err()
}

func getQuerier(ctx context.Context) Querier {
	if q, ok := ctx.Value(querierContextKey{}).(Querier); ok && q != nil {
		return q
	}
	if pool := platform.PoolFromContext(ctx); pool != nil {
		return poolQuerier{pool: pool}
	}
	return nil
}

func buildMetaFor(ctx context.Context) oracle2.BuildMeta {
	if q := getQuerier(ctx); q != nil {
		if m, err := q.QueryBuildMeta(ctx); err == nil {
			return m
		}
	}
	return oracle2.BuildMeta{}
}

// resolveDiffDBPath mirrors /diff and /api/v1/diff: NOTTHOTT_DIFF_PATH first,
// then oracle2.ResolveDiffDBPath (which honors NOTTHOTT_DIFF_DB or the held default).
func resolveDiffDBPath() string {
	if v := strings.TrimSpace(os.Getenv("NOTTHOTT_DIFF_PATH")); v != "" {
		return v
	}
	return oracle2.ResolveDiffDBPath()
}

// effectivePolicy mirrors /diff's release-index-aware policy resolution.
func effectivePolicy() (string, []oracle2.Release) {
	path := oracle2.ResolveReleaseIndexPath()
	var releases []oracle2.Release
	if strings.TrimSpace(path) != "" {
		if rels, err := oracle2.LoadReleaseIndex(path); err == nil {
			releases = rels
		}
	}
	return oracle2.EffectiveDiffPolicy(oracle2.ResolveDiffPolicy(), releases), releases
}

func iconSidecarPresent(id int64) bool {
	if id <= 0 {
		return false
	}
	info, err := os.Stat(filepath.Join(iconDir, fmt.Sprintf("%d.png", id)))
	return err == nil && !info.IsDir()
}

func recordHref(kind, id string) string {
	switch kind {
	case "item":
		return "/items/" + url.PathEscape(id)
	case "spell":
		return "/spells/" + url.PathEscape(id)
	case "quest":
		return "/quests/" + url.PathEscape(id)
	case "npc":
		return "/npcs/" + url.PathEscape(id)
	case "object":
		return "/objects/" + url.PathEscape(id)
	}
	return "/diff?kind=" + url.QueryEscape(kind) + "&id=" + url.QueryEscape(id)
}

func kindLabel(kind string) string {
	if l, ok := kindLabels[kind]; ok {
		return l
	}
	if kind == "" {
		return kind
	}
	return strings.ToUpper(kind[:1]) + kind[1:]
}

func dbcacheNote(status string) string {
	switch status {
	case "applied":
		return "hotfixes applied"
	case "", "missing":
		return "build-only (no hotfixes)"
	default:
		return "dbcache " + status
	}
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

// HeadlineStat is one of the three item-diff headline cards.
type HeadlineStat struct {
	Verdict   string
	Label     string
	Count     int64
	CountF    string
	SQL       string
	Link      string
	LinkLabel string
}

// KindCountRow is one row of the per-kind coverage table.
type KindCountRow struct {
	Kind      string
	Label     string
	OnlyLive  int64
	OnlyEra   int64
	Changed   int64
	Unchanged int64
	Total     int64
}

// EntityVM is one rendered entity row in New finds or Changed.
type EntityVM struct {
	Kind          string
	ID            string
	Verdict       string
	Name          string
	HasName       bool
	Href          string
	DiffHref      string
	IconID        int64
	IconSrc       string
	IconAvailable bool
	Quality       *int
	ChangedCount  int
}

// displayEntityName turns a served-DB name into a player-facing label that
// never leaks a placeholder token. The raw "DEPRECATED" marker (or a name
// carrying it) becomes a plain deprecated label; an empty name becomes
// "Unnamed record". The served name itself is never rewritten in the data layer.
func displayEntityName(kind, name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "Unnamed record"
	}
	if strings.Contains(strings.ToUpper(trimmed), "DEPRECATED") {
		if kind == "item" {
			return "Deprecated item (no clean name)"
		}
		return "Deprecated record (no clean name)"
	}
	return trimmed
}

// DisplayName is the player-facing label rendered on the page (never a raw
// "DEPRECATED" or "(name not held in served DB)" token).
func (e EntityVM) DisplayName() string {
	return displayEntityName(e.Kind, e.Name)
}

// KindSectionVM is one kind's block inside New finds or Changed.
type KindSectionVM struct {
	Kind           string
	Label          string
	Verdict        string
	Total          int64
	TotalF         string
	Rows           []EntityVM
	HasEmpty       bool
	EmptyText      string
	DiffBrowseHref string
	APIMoreHref    string
	SQLSummary     string
	SQLSample      string
	IDsPreview     string
	NamesResolved  int
	IconsResolved  int
	SampleCount    int
}

// KindKPI is one card in the S8 B Dashboard Workspace KPI strip. It is built
// presentation-side from the held kind summary rows (never hardcoded counts)
// and links to that kind's diff browser view.
type KindKPI struct {
	Kind   string
	Label  string
	Count  int64
	CountF string
	Href   string
}

// FilterOption is one bfilters kind option.
type FilterOption struct {
	Value    string
	Label    string
	Selected bool
}

// ViewModel carries everything /whats-new renders.
type ViewModel struct {
	KindFilter       string
	IsFiltered       bool
	FilterOptions    []FilterOption
	DiffID           string
	DiffSHA          string
	Policy           string
	ToolVersion      string
	SchemaVersion    string
	Live             oracle2.DiffSide
	Era              oracle2.DiffSide
	LiveV            string
	EraV             string
	LiveBuildKey     string
	EraBuildKey      string
	LiveHotfix       string
	EraHotfix        string
	Locale           string
	Cross            bool
	Stale            bool
	ServedBuild      string
	ServedBuildLabel string
	ArtifactKinds    []string
	ArtifactKindsCSV string
	Headlines        []HeadlineStat
	KPIs             []KindKPI
	Counts           []KindCountRow
	NewSections      []KindSectionVM
	ChangedSections  []KindSectionVM
	AllCountsMatch   bool
}

type stateMetaKey struct{}

func statePage(w http.ResponseWriter, r *http.Request, status int, title, message string) {
	meta := render.PageMeta{Title: title, Build: buildMetaFor(r.Context()).TargetBuild}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = StatePage(meta, title, message).Render(r.Context(), w)
}

// buildKindKPIs builds the S8 B KPI strip straight from the held kind summary
// rows: one card per held kind with its real only_live count and a link to
// /diff?kind=<kind>. No count is ever hardcoded in the template.
func buildKindKPIs(counts []KindCountRow) []KindKPI {
	out := make([]KindKPI, 0, len(counts))
	for _, row := range counts {
		out = append(out, KindKPI{
			Kind:   row.Kind,
			Label:  row.Label,
			Count:  row.OnlyLive,
			CountF: render.FormatInt(row.OnlyLive),
			Href:   "/diff?kind=" + url.QueryEscape(row.Kind),
		})
	}
	return out
}

func sortedArtifactKinds(kinds []string) []string {
	out := append([]string(nil), kinds...)
	sort.Strings(out)
	return out
}

// orderedHeldKinds returns the artifact's held kinds in display order, plus
// any extra held kinds the artifact declares (never kinds absent from the artifact).
func orderedHeldKinds(artifactKinds []string) []string {
	held := map[string]bool{}
	for _, k := range artifactKinds {
		held[k] = true
	}
	var out []string
	for _, k := range kindDisplayOrder {
		if held[k] {
			out = append(out, k)
			delete(held, k)
		}
	}
	var extra []string
	for k := range held {
		extra = append(extra, k)
	}
	sort.Strings(extra)
	return append(out, extra...)
}

func handleWhatsNew(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	buildMeta := buildMetaFor(ctx)
	servedBuild := buildMeta.TargetBuild

	path := resolveDiffDBPath()
	if strings.TrimSpace(path) == "" {
		statePage(w, r, http.StatusServiceUnavailable, "What's new unavailable",
			"Diff not configured — no pinned diff artifact is attached to this server.")
		return
	}
	policy, _ := effectivePolicy()
	store, data, err := loadDiffDataWithPool(ctx, platform.PoolFromContext(ctx), path, policy, servedBuild)
	if err != nil {
		var pe *diff.DiffPolicyError
		if errors.As(err, &pe) {
			statePage(w, r, http.StatusServiceUnavailable, "What's new not published", pe.Msg)
			return
		}
		statePage(w, r, http.StatusInternalServerError, "What's new unavailable",
			"The attached diff artifact could not be read.")
		return
	}
	defer store.Close()

	artifactKindsSorted := sortedArtifactKinds(data.Kinds)
	heldOrdered := orderedHeldKinds(data.Kinds)

	kindFilter := strings.TrimSpace(r.URL.Query().Get("kind"))
	if kindFilter != "" {
		valid := false
		for _, k := range oracle2.DiffKinds {
			if k == kindFilter {
				valid = true
				break
			}
		}
		if !valid {
			statePage(w, r, http.StatusBadRequest, "Bad request",
				fmt.Sprintf("“%s” is not a diffed kind. The artifact covers: %s", kindFilter, strings.Join(artifactKindsSorted, ", ")))
			return
		}
		if !store.HasKind(kindFilter) {
			statePage(w, r, http.StatusBadRequest, "Kind not in diff",
				fmt.Sprintf("The attached diff artifact does not cover “%s”. It covers: %s", kindFilter, strings.Join(artifactKindsSorted, ", ")))
			return
		}
	}

	summaryByKind := make(map[string]oracle2.DiffKindCount, len(data.Summary))
	for _, s := range data.Summary {
		summaryByKind[s.Kind] = s
	}

	querier := getQuerier(ctx)
	metaCache := map[string]map[string]EntityMeta{}
	resolveKind := func(kind string, ids []string) map[string]EntityMeta {
		merged := metaCache[kind]
		if merged == nil {
			merged = map[string]EntityMeta{}
			metaCache[kind] = merged
		}
		if querier == nil || len(ids) == 0 {
			return merged
		}
		m, err := querier.EntityMeta(ctx, kind, ids)
		if err == nil {
			for k, v := range m {
				merged[k] = v
			}
		}
		return merged
	}

	counts := make([]KindCountRow, 0, len(heldOrdered))
	allCountsMatch := true
	for _, kind := range heldOrdered {
		s := summaryByKind[kind]
		_, liveTotal, err := store.Entities(kind, "only_live", 1, 1)
		if err != nil || liveTotal != int(s.OnlyLive) {
			allCountsMatch = false
		}
		counts = append(counts, KindCountRow{
			Kind: kind, Label: kindLabel(kind),
			OnlyLive: s.OnlyLive, OnlyEra: s.OnlyEra, Changed: s.Changed,
			Unchanged: s.Unchanged, Total: s.Total,
		})
	}

	var itemSummary oracle2.DiffKindCount
	for _, kc := range counts {
		if kc.Kind == "item" {
			itemSummary = summaryByKind["item"]
			break
		}
	}
	// If the held artifact declares item only_era / only_live / changed, headline cards present them;
	// on an artifact without item kind the counts are honest zeros from an empty query.
	_, itemNewTotal, errNew := store.Entities("item", "only_live", 1, 1)
	_, itemEraTotal, errEra := store.Entities("item", "only_era", 1, 1)
	_, itemChTotal, errCh := store.Entities("item", "changed", 1, 1)
	itemOnlyLive, itemOnlyEra, itemChanged := itemSummary.OnlyLive, itemSummary.OnlyEra, itemSummary.Changed
	if store.HasKind("item") {
		if errNew == nil {
			itemOnlyLive = int64(itemNewTotal)
		}
		if errEra == nil {
			itemOnlyEra = int64(itemEraTotal)
		}
		if errCh == nil {
			itemChanged = int64(itemChTotal)
		}
	}

	buildSections := func(verdict string, sampleSize int) []KindSectionVM {
		scope := heldOrdered
		if kindFilter != "" {
			scope = []string{kindFilter}
		}
		out := make([]KindSectionVM, 0, len(scope))
		for _, kind := range scope {
			s := summaryByKind[kind]
			wantTotal := s.OnlyLive
			if verdict == "changed" {
				wantTotal = s.Changed
			}
			limit := sampleSize
			rows, total, err := store.Entities(kind, verdict, 1, limit)
			sec := KindSectionVM{
				Kind: kind, Label: kindLabel(kind), Verdict: verdict,
				Total: int64(total), TotalF: render.FormatInt(int64(total)),
				DiffBrowseHref: fmt.Sprintf("/diff?kind=%s&verdict=%s", url.QueryEscape(kind), url.QueryEscape(verdict)),
				APIMoreHref:    fmt.Sprintf("/api/v1/diff/%s?verdict=%s&page_size=%d", url.PathEscape(kind), url.QueryEscape(verdict), sampleSize),
				SQLSummary:     fmt.Sprintf("SELECT count FROM diff_kind_summary WHERE kind = '%s' AND verdict = '%s'  -- %d (cross-checked: SELECT count(*) FROM diff_entity WHERE kind = '%s' AND verdict = '%s' -> %d)", kind, verdict, wantTotal, kind, verdict, total),
				SQLSample:      fmt.Sprintf("SELECT entity_id FROM diff_entity WHERE kind = '%s' AND verdict = '%s' ORDER BY rowid LIMIT %d", kind, verdict, sampleSize),
			}
			if err != nil {
				sec.HasEmpty = true
				sec.EmptyText = "The diff artifact could not be queried for this kind's rows."
				out = append(out, sec)
				continue
			}
			if verdict == "only_live" && total != int(wantTotal) {
				allCountsMatch = false
			}
			if verdict == "changed" && total != int(wantTotal) {
				allCountsMatch = false
			}

			ids := make([]string, 0, len(rows))
			for _, r := range rows {
				ids = append(ids, r.EntityID)
			}
			sec.IDsPreview = strings.Join(ids, ", ")
			sec.SampleCount = len(rows)
			if len(rows) == 0 {
				sec.HasEmpty = true
				if verdict == "changed" {
					sec.EmptyText = fmt.Sprintf("0 changed %s (%s new, %s era-only) — measured zero, not missing data.",
						kindLabel(kind), render.FormatInt(s.OnlyLive), render.FormatInt(s.OnlyEra))
				} else {
					sec.EmptyText = fmt.Sprintf("0 new %s — measured zero, not missing data.", kindLabel(kind))
				}
				out = append(out, sec)
				continue
			}

			meta := resolveKind(kind, ids)
			sec.Rows = make([]EntityVM, 0, len(rows))
			for _, r := range rows {
				m := meta[r.EntityID]
				ev := EntityVM{
					Kind: r.Kind, ID: r.EntityID, Verdict: r.Verdict,
					Name: m.Name, HasName: strings.TrimSpace(m.Name) != "",
					Href:     recordHref(kind, r.EntityID),
					DiffHref: fmt.Sprintf("/diff?kind=%s&id=%s", url.QueryEscape(kind), url.QueryEscape(r.EntityID)),
					IconID:   m.IconID, IconSrc: fmt.Sprintf("/icons/%d.png", m.IconID),
					IconAvailable: iconSidecarPresent(m.IconID),
					Quality:       m.Quality, ChangedCount: len(r.ChangedFields),
				}
				if ev.HasName {
					sec.NamesResolved++
				}
				if ev.IconAvailable {
					sec.IconsResolved++
				}
				sec.Rows = append(sec.Rows, ev)
			}
			out = append(out, sec)
		}
		return out
	}

	servedLabel := dashIfEmpty(servedBuild)
	vm := ViewModel{
		KindFilter:       kindFilter,
		IsFiltered:       kindFilter != "",
		DiffID:           data.DiffID,
		DiffSHA:          data.DiffSHA,
		Policy:           data.Policy,
		ToolVersion:      data.ToolVersion,
		SchemaVersion:    data.SchemaVersion,
		Live:             data.Live,
		Era:              data.Era,
		LiveV:            dashIfEmpty(data.Live.Version),
		EraV:             dashIfEmpty(data.Era.Version),
		LiveBuildKey:     dashIfEmpty(data.Live.BuildKey),
		EraBuildKey:      dashIfEmpty(data.Era.BuildKey),
		LiveHotfix:       dbcacheNote(data.Live.DbcacheStatus),
		EraHotfix:        dbcacheNote(data.Era.DbcacheStatus),
		Locale:           dashIfEmpty(data.Live.Locale),
		Cross:            data.Cross,
		Stale:            data.Stale,
		ServedBuild:      servedBuild,
		ServedBuildLabel: servedLabel,
		ArtifactKinds:    artifactKindsSorted,
		ArtifactKindsCSV: strings.Join(artifactKindsSorted, ", "),
		AllCountsMatch:   allCountsMatch,
		Headlines: []HeadlineStat{
			{
				Verdict: "only_live", Label: "New items in Forever", Count: itemOnlyLive, CountF: render.FormatInt(itemOnlyLive),
				SQL:  "SELECT count FROM diff_kind_summary WHERE kind = 'item' AND verdict = 'only_live'",
				Link: "/diff?kind=item&verdict=only_live", LinkLabel: "Browse new items",
			},
			{
				Verdict: "only_era", Label: "Era-only items", Count: itemOnlyEra, CountF: render.FormatInt(itemOnlyEra),
				SQL:  "SELECT count FROM diff_kind_summary WHERE kind = 'item' AND verdict = 'only_era'",
				Link: "/diff?kind=item&verdict=only_era", LinkLabel: "Browse era-only items",
			},
			{
				Verdict: "changed", Label: "Changed items", Count: itemChanged, CountF: render.FormatInt(itemChanged),
				SQL:  "SELECT count FROM diff_kind_summary WHERE kind = 'item' AND verdict = 'changed'",
				Link: "/diff?kind=item&verdict=changed", LinkLabel: "Browse changed items",
			},
		},
		KPIs:            buildKindKPIs(counts),
		Counts:          counts,
		NewSections:     buildSections("only_live", NewSampleSize),
		ChangedSections: buildSections("changed", ChangedSampleSize),
	}

	// Kind filter options (only kinds the artifact holds).
	vm.FilterOptions = append(vm.FilterOptions, FilterOption{Value: "", Label: "All diffed kinds", Selected: kindFilter == ""})
	for _, kind := range heldOrdered {
		vm.FilterOptions = append(vm.FilterOptions, FilterOption{Value: kind, Label: kindLabel(kind), Selected: kindFilter == kind})
	}

	meta := render.PageMeta{
		Title:          "What's new in Forever",
		Description:    "Compare the game data tables between Forever and Classic Era: new, changed and Classic Era-only counts, with examples and links to the diff browser.",
		Build:          servedBuild,
		StatementCount: buildMeta.StatementCount,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = Page(meta, vm).Render(ctx, w)
}
