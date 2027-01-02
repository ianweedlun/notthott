package diff

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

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

// Routes exports the diff surface's HTTP routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/diff", Handler: handleDiff},
		{Method: http.MethodGet, Pattern: "/diff/{kind}", Handler: handleDiffKindPath},
	}
}

var kindLabels = map[string]string{
	"item":   "Items",
	"spell":  "Spells",
	"quest":  "Quests",
	"npc":    "NPCs",
	"object": "Objects",
}

var kindPlurals = map[string]string{
	"item":   "items",
	"spell":  "spells",
	"quest":  "quests",
	"npc":    "npcs",
	"object": "objects",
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

func kindPlural(kind string) string {
	if p, ok := kindPlurals[kind]; ok {
		return p
	}
	return kind + "s"
}

func dbcacheNote(status string) string {
	switch status {
	case "applied":
		return "hotfixes applied"
	case "", "missing":
		return "build-only"
	default:
		return "dbcache " + status
	}
}

func eraLabel(live, era oracle2.DiffSide) string {
	if era.Product == "wow_classic_era" {
		return "Classic Era"
	}
	if era.Product == live.Product {
		return "Live"
	}
	return era.Product
}

func dashIfEmpty(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func pinLine(live, era oracle2.DiffSide) string {
	return fmt.Sprintf("Live %s (%s, %s) vs %s %s (%s, %s)",
		dashIfEmpty(live.Version), dashIfEmpty(live.Product), dbcacheNote(live.DbcacheStatus),
		eraLabel(live, era), dashIfEmpty(era.Version), dashIfEmpty(era.Product), dbcacheNote(era.DbcacheStatus))
}

// summaryLine is the one-line totals strip under the /diff heading, summed
// from the same summary rows the Kind summary table renders.
func summaryLine(summary []oracle2.DiffKindCount, cross bool) string {
	if len(summary) == 0 {
		return ""
	}
	var onlyLive, onlyEra, changed, unchanged, total int64
	for _, r := range summary {
		onlyLive += r.OnlyLive
		onlyEra += r.OnlyEra
		changed += r.Changed
		unchanged += r.Unchanged
		total += r.Total
	}
	if cross {
		return fmt.Sprintf("%d kinds: %s new in Forever · %s only in Era · %s changed · %s unchanged · %s total.",
			len(summary), render.FormatInt(onlyLive), render.FormatInt(onlyEra),
			render.FormatInt(changed), render.FormatInt(unchanged), render.FormatInt(total))
	}
	return fmt.Sprintf("%d kinds: %s live only · %s other-side only · %s changed · %s unchanged · %s total.",
		len(summary), render.FormatInt(onlyLive), render.FormatInt(onlyEra),
		render.FormatInt(changed), render.FormatInt(unchanged), render.FormatInt(total))
}

// diffKPICard is one summary KPI card on the /diff Data page, computed from
// the same kind summary rows rendered in the Kind summary table.
type diffKPICard struct {
	Label string
	Count string
	Sub   string
}

func diffKPICards(summary []oracle2.DiffKindCount, cross bool) []diffKPICard {
	var onlyLive, onlyEra, changed int64
	for _, r := range summary {
		onlyLive += r.OnlyLive
		onlyEra += r.OnlyEra
		changed += r.Changed
	}
	liveLabel, eraLabelText := "Live only", "Other side only"
	if cross {
		liveLabel, eraLabelText = "New in Forever", "Only in Era"
	}
	return []diffKPICard{
		{Label: liveLabel, Count: render.FormatInt(onlyLive), Sub: "across all kinds"},
		{Label: "Changed", Count: render.FormatInt(changed), Sub: "same ID, values differ"},
		{Label: eraLabelText, Count: render.FormatInt(onlyEra), Sub: "across all kinds"},
	}
}

// KindOption / VerdictOption are filter form options.
type KindOption struct {
	Value    string
	Label    string
	Selected bool
}

type VerdictOption struct {
	Value    string
	Label    string
	Selected bool
}

// BreakdownGroup is one kind's field-change breakdown rows.
type BreakdownGroup struct {
	Kind  string
	Label string
	Rows  []oracle2.DiffFieldBreakdownRow
}

// RecordSection is one kind section in the default (all kinds) view.
type RecordSection struct {
	Kind   string
	Label  string
	Href   string
	Rows   []oracle2.DiffEntityRow
	Total  int
	Browse string
}

// ProvRow is one "Where this came from" provenance row.
type ProvRow struct {
	Label string
	Value string
}

// DiffViewModel carries everything the diff page renders.
type DiffViewModel struct {
	Meta           render.PageMeta
	Kind           string
	Verdict        string
	EntityID       string
	Page           int
	LastPage       int
	Total          int
	KindView       bool
	Cross          bool
	Stale          bool
	Live           oracle2.DiffSide
	Era            oracle2.DiffSide
	LiveV          string
	EraV           string
	PinLine        string
	SummaryLine    string
	Policy         string
	ServedBuild    string
	DiffID         string
	DiffSHA        string
	KindOptions    []KindOption
	VerdictOptions []VerdictOption
	Summary        []oracle2.DiffKindCount
	Breakdown      []BreakdownGroup
	RecordSections []RecordSection
	Records        []oracle2.DiffEntityRow
	RecordMeta     string
	RecordStart    int
	RecordEnd      int
	PrevHref       string
	NextHref       string
	// UnlinkedRowKeys holds "kind\x00id" keys for era-only rows whose record
	// page is absent from the served store; their ID cell renders as plain text.
	UnlinkedRowKeys map[string]bool
	// RowNames holds resolved display names keyed by "kind\x00id" for linked
	// rows on this page. Optional enrichment: empty in hermetic runs, and a
	// missing entry falls back to the plain linked ID text.
	RowNames      map[string]string
	Census        oracle2.DiffCensus
	CensusSummary string
	SkippedNames  string
	Caveats       []string
	ProvRows      []ProvRow
}

func buildMetaFor(ctx context.Context) oracle2.BuildMeta {
	if q := getQuerier(ctx); q != nil {
		if m, err := q.QueryBuildMeta(ctx); err == nil {
			return m
		}
		return oracle2.BuildMeta{}
	}
	if pool := platform.PoolFromContext(ctx); pool != nil {
		if m, err := oracle2.QueryBuildMeta(ctx, pool); err == nil {
			return m
		}
	}
	return oracle2.BuildMeta{}
}

func effectivePolicy() (policy string, releases []oracle2.Release) {
	path := oracle2.ResolveReleaseIndexPath()
	if strings.TrimSpace(path) != "" {
		if rels, err := oracle2.LoadReleaseIndex(path); err == nil {
			releases = rels
		}
	}
	return oracle2.EffectiveDiffPolicy(oracle2.ResolveDiffPolicy(), releases), releases
}

func statePage(w http.ResponseWriter, r *http.Request, status int, title, message string) {
	meta := render.PageMeta{Title: title, Build: buildMetaFor(r.Context()).TargetBuild}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = DiffStatePage(meta, title, message).Render(r.Context(), w)
}

func verdictLabel(verdict string, cross bool, liveV, eraV string) string {
	switch verdict {
	case "only_live":
		if cross {
			return "New in Forever"
		}
		return "Live only"
	case "only_era":
		if cross {
			return "Only in Era"
		}
		return "Other side only"
	case "changed":
		return "Changed"
	case "unchanged":
		return "unchanged"
	default:
		return verdict
	}
}

func isIntString(s string) bool {
	if s == "" {
		return false
	}
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

// resolveDiffDBPath returns the diff artifact the page serves. It prefers
// NOTTHOTT_DIFF_PATH — the same knob the /api/v1/diff endpoints read — and
// falls back to the held/default path when only that is set.
func resolveDiffDBPath() string {
	if v := strings.TrimSpace(os.Getenv("NOTTHOTT_DIFF_PATH")); v != "" {
		return v
	}
	return oracle2.ResolveDiffDBPath()
}

func handleDiffKindPath(w http.ResponseWriter, r *http.Request) {
	kind := platform.URLParam(r, "kind")
	handleDiffWithKind(w, r, true, kind)
}

func handleDiff(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("mode") == "build" {
		handleBuildDiff(w, r)
		return
	}
	handleDiffWithKind(w, r, false, "")
}

func handleDiffWithKind(w http.ResponseWriter, r *http.Request, kindFromPath bool, pathKind string) {
	ctx := r.Context()
	q := r.URL.Query()
	buildMeta := buildMetaFor(ctx)
	servedBuild := buildMeta.TargetBuild
	baseMeta := render.PageMeta{Title: "Diff", Build: servedBuild, StatementCount: buildMeta.StatementCount}

	path := resolveDiffDBPath()
	if strings.TrimSpace(path) == "" {
		statePage(w, r, http.StatusServiceUnavailable, "Diff unavailable",
			"Diff not configured — no pinned diff artifact is attached to this server.")
		return
	}
	policy, _ := effectivePolicy()
	store, data, err := LoadDiffDataWithPool(ctx, platform.PoolFromContext(ctx), path, policy, servedBuild)
	if err != nil {
		var pe *DiffPolicyError
		if errors.As(err, &pe) {
			statePage(w, r, http.StatusServiceUnavailable, "Diff not published", pe.Msg)
			return
		}
		statePage(w, r, http.StatusInternalServerError, "Diff unavailable",
			"The attached diff artifact could not be read.")
		return
	}
	defer store.Close()

	artifactKinds := append([]string(nil), data.Kinds...)
	sort.Strings(artifactKinds)

	kind := strings.TrimSpace(q.Get("kind"))
	if kindFromPath {
		kind = strings.TrimSpace(pathKind)
	}
	if kind != "" {
		valid := false
		for _, k := range oracle2.DiffKinds {
			if k == kind {
				valid = true
				break
			}
		}
		if !valid {
			statePage(w, r, http.StatusBadRequest, "Bad request",
				fmt.Sprintf("“%s” is not a diffed kind. The artifact covers: %s", kind, strings.Join(artifactKinds, ", ")))
			return
		}
	}
	verdict := strings.TrimSpace(q.Get("verdict"))
	if verdict == "" {
		verdict = "all"
	}
	{
		valid := false
		for _, v := range oracle2.DiffVerdicts {
			if v == verdict {
				valid = true
				break
			}
		}
		if !valid {
			statePage(w, r, http.StatusBadRequest, "Bad request",
				fmt.Sprintf("“%s” is not a verdict filter. Values: %s", verdict, strings.Join(oracle2.DiffVerdicts, ", ")))
			return
		}
	}
	rawID := strings.TrimSpace(q.Get("id"))
	entityID := ""
	if rawID != "" {
		parsedID, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil || parsedID <= 0 || strconv.FormatInt(parsedID, 10) != rawID {
			statePage(w, r, http.StatusBadRequest, "Bad request", "Entity ID must be a positive whole number (invalid_id).")
			return
		}
		entityID = strconv.FormatInt(parsedID, 10)
	}
	page := 1
	if pageRaw := strings.TrimSpace(q.Get("page")); pageRaw != "" {
		if !isIntString(pageRaw) {
			statePage(w, r, http.StatusBadRequest, "Bad request", "Page must be a positive whole number.")
			return
		}
		n, err := strconv.Atoi(pageRaw)
		if err != nil || n < 1 {
			statePage(w, r, http.StatusBadRequest, "Bad request", "Page must be a positive whole number.")
			return
		}
		page = n
	}
	if kind != "" && !store.HasKind(kind) {
		statePage(w, r, http.StatusBadRequest, "Kind not in diff",
			fmt.Sprintf("The attached diff artifact does not cover “%s”. It covers: %s", kind, strings.Join(artifactKinds, ", ")))
		return
	}

	// Beyond-last-page check (kind view).
	if kind != "" && entityID == "" {
		_, total, err := store.Entities(kind, verdict, page, oracle2.DiffPageSize)
		if err != nil {
			statePage(w, r, http.StatusInternalServerError, "Diff unavailable", "The attached diff artifact could not be read.")
			return
		}
		lastPage := (total + oracle2.DiffPageSize - 1) / oracle2.DiffPageSize
		if lastPage < 1 {
			lastPage = 1
		}
		if page > lastPage {
			lastHref := fmt.Sprintf("/diff?kind=%s&verdict=%s&page=%d", url.QueryEscape(kind), url.QueryEscape(verdict), lastPage)
			bodyMeta := render.PageMeta{Title: "Page not found", Build: servedBuild, StatementCount: buildMeta.StatementCount}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_ = PageNotFoundPage(bodyMeta, kindLabel(kind), page, lastPage, lastHref).Render(ctx, w)
			return
		}
	}

	summary := data.Summary
	breakdownRows := data.Breakdown
	census := data.Census

	live := data.Live
	era := data.Era
	cross := data.Cross
	stale := data.Stale
	liveV := dashIfEmpty(live.Version)
	eraV := dashIfEmpty(era.Version)

	vm := DiffViewModel{
		Meta:        baseMeta,
		Kind:        kind,
		Verdict:     verdict,
		EntityID:    entityID,
		Page:        page,
		KindView:    kind != "",
		Cross:       cross,
		Stale:       stale,
		Live:        live,
		Era:         era,
		PinLine:     pinLine(live, era),
		SummaryLine: summaryLine(summary, cross),
		Policy:      policy,
		ServedBuild: servedBuild,
		DiffID:      data.DiffID,
		Summary:     summary,
		Census:      census,
		Caveats:     store.Caveats(),
		LiveV:       liveV,
		EraV:        eraV,
	}
	vm.DiffSHA = data.DiffSHA

	// Filter options.
	vm.KindOptions = append(vm.KindOptions, KindOption{Value: "", Label: "All five kinds (sectioned)", Selected: kind == ""})
	for _, k := range oracle2.DiffKinds {
		vm.KindOptions = append(vm.KindOptions, KindOption{Value: k, Label: kindLabel(k), Selected: kind == k})
	}
	vm.VerdictOptions = append(vm.VerdictOptions, VerdictOption{Value: "all", Label: "All verdicts", Selected: verdict == "all"})
	for _, v := range []string{"only_live", "only_era", "changed", "unchanged"} {
		label := verdictLabel(v, cross, liveV, eraV)
		if v == "only_live" && !cross {
			label = fmt.Sprintf("Live only (%s)", liveV)
		}
		if v == "only_era" && !cross {
			label = fmt.Sprintf("Other side only (%s)", eraV)
		}
		if v == "unchanged" {
			label = "Unchanged"
		}
		vm.VerdictOptions = append(vm.VerdictOptions, VerdictOption{Value: v, Label: label, Selected: verdict == v})
	}

	// Field breakdown grouped by kind in artifact order.
	byKind := map[string][]oracle2.DiffFieldBreakdownRow{}
	for _, row := range breakdownRows {
		byKind[row.Kind] = append(byKind[row.Kind], row)
	}
	for _, k := range store.Kinds {
		if rows, ok := byKind[k]; ok {
			vm.Breakdown = append(vm.Breakdown, BreakdownGroup{Kind: k, Label: kindLabel(k), Rows: rows})
		}
	}

	// Records.
	if entityID != "" {
		var rows []oracle2.DiffEntityRow
		if kind != "" {
			row, err := store.EntityByID(kind, entityID)
			if err != nil {
				statePage(w, r, http.StatusInternalServerError, "Diff unavailable", "The attached diff artifact could not be read.")
				return
			}
			if row != nil && (verdict == "all" || row.Verdict == verdict) {
				rows = append(rows, *row)
			}
		} else {
			for _, k := range oracle2.DiffKinds {
				if !store.HasKind(k) {
					continue
				}
				row, err := store.EntityByID(k, entityID)
				if err != nil {
					statePage(w, r, http.StatusInternalServerError, "Diff unavailable", "The attached diff artifact could not be read.")
					return
				}
				if row != nil && (verdict == "all" || row.Verdict == verdict) {
					rows = append(rows, *row)
				}
			}
		}
		vm.Records = rows
		vm.Total = len(rows)
		vm.Page = 1
		vm.LastPage = 1
		if len(rows) > 0 {
			vm.RecordStart = 1
			vm.RecordEnd = len(rows)
		} else {
			vm.RecordMeta = "0 records"
		}
	} else if kind != "" {
		rows, total, err := store.Entities(kind, verdict, page, oracle2.DiffPageSize)
		if err != nil {
			statePage(w, r, http.StatusInternalServerError, "Diff unavailable", "The attached diff artifact could not be read.")
			return
		}
		lastPage := (total + oracle2.DiffPageSize - 1) / oracle2.DiffPageSize
		if lastPage < 1 {
			lastPage = 1
		}
		vm.Records = rows
		vm.Total = total
		vm.LastPage = lastPage
		if len(rows) > 0 {
			start := (page-1)*oracle2.DiffPageSize + 1
			end := start + len(rows) - 1
			vm.RecordStart = start
			vm.RecordEnd = end
			vm.RecordMeta = fmt.Sprintf("Showing %s–%s of %s %s",
				render.FormatInt(int64(start)), render.FormatInt(int64(end)),
				render.FormatInt(int64(total)), strings.ToLower(kindLabel(kind)))
		} else {
			vm.RecordMeta = "0 records"
		}
		if page > 1 {
			vm.PrevHref = fmt.Sprintf("/diff?kind=%s&verdict=%s&page=%d", url.QueryEscape(kind), url.QueryEscape(verdict), page-1)
		}
		if page*oracle2.DiffPageSize < total {
			vm.NextHref = fmt.Sprintf("/diff?kind=%s&verdict=%s&page=%d", url.QueryEscape(kind), url.QueryEscape(verdict), page+1)
		}
	} else {
		for _, row := range summary {
			k := row.Kind
			rows, total, err := store.Entities(k, verdict, 1, oracle2.DiffPageSize)
			if err != nil {
				continue
			}
			sec := RecordSection{
				Kind: k, Label: kindLabel(k), Href: "/diff/" + k, Rows: rows, Total: total,
			}
			if total > len(rows) {
				browse := "/diff?kind=" + url.QueryEscape(k)
				if verdict != "all" {
					browse += "&verdict=" + url.QueryEscape(verdict)
				}
				sec.Browse = browse
			}
			vm.RecordSections = append(vm.RecordSections, sec)
		}
	}

	vm.UnlinkedRowKeys = unlinkedOnlyEraRows(ctx, vm.Records, vm.RecordSections)
	if pool := platform.PoolFromContext(ctx); pool != nil {
		vm.RowNames = lookupDiffRowNames(ctx, pool, vm.diffNameIDs())
	}

	// Census summary text + skipped names.
	vm.CensusSummary = fmt.Sprintf("%s shared · %s live-only · %s era-only tables. Shared tables without an ID column on both sides are skipped for per-id counts.",
		render.FormatInt(int64(census.Shared)), render.FormatInt(int64(census.LiveOnly)), render.FormatInt(int64(census.EraOnly)))
	var skippedNames []string
	for _, s := range census.Skipped {
		skippedNames = append(skippedNames, s.Table)
	}
	if len(skippedNames) == 0 {
		vm.SkippedNames = "none"
	} else {
		vm.SkippedNames = strings.Join(skippedNames, ", ")
	}

	shaNote := "sha256 not computed for this run"
	if vm.DiffSHA != "" {
		shaNote = "sha256 " + vm.DiffSHA
	}
	vm.ProvRows = []ProvRow{
		{Label: "Tool", Value: fmt.Sprintf("%s (diff_exports.py, schema v%s)", store.ToolVersion(), store.SchemaVersion())},
		{Label: "Live artifact", Value: fmt.Sprintf("%s · exported %s", dashIfEmpty(live.FileName), dashIfEmpty(live.ExportedAt))},
		{Label: "Live build key", Value: dashIfEmpty(live.BuildKey)},
		{Label: "Live defs commit", Value: dashIfEmpty(live.DefsWOWDBDefsCommit)},
		{Label: "Other-side artifact", Value: fmt.Sprintf("%s · exported %s", dashIfEmpty(era.FileName), dashIfEmpty(era.ExportedAt))},
		{Label: "Other-side build key", Value: dashIfEmpty(era.BuildKey)},
		{Label: "Other-side defs commit", Value: dashIfEmpty(era.DefsWOWDBDefsCommit)},
		{Label: "Diff artifact", Value: fmt.Sprintf("%s · %s", vm.DiffID, shaNote)},
		{Label: "Method", Value: "Per-record hash comparison over the intersection of column names, keyed by id; verdicts name changed fields only — the artifact stores hashes, never values."},
		{Label: "Determinism", Value: "No run timestamp is stored; re-runs over the same inputs are byte-identical."},
		{Label: "Publication policy", Value: fmt.Sprintf("%s — the pinned diff this server is allowed to show (owner ruling D1, 2026-12-23); live-vs-PTR stays internal under every policy.", policy)},
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DiffPage(vm).Render(ctx, w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func fileBaseName(p string) string {
	p = strings.TrimRight(p, string(os.PathSeparator))
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

func fileExt(name string) string {
	if i := strings.LastIndex(name, "."); i > 0 {
		return name[i:]
	}
	return ""
}

func verdictBadgeClass(verdict string) string {
	switch verdict {
	case "only_live":
		return "badge badge-sm badge-success"
	case "changed":
		return "badge badge-sm badge-warning"
	case "only_era":
		return "badge badge-sm badge-info"
	default:
		return ""
	}
}

func breakdownText(row oracle2.DiffFieldBreakdownRow) string {
	if row.State == "not_compared" {
		return "not compared — column absent on both sides"
	}
	var parts []string
	if row.Changed > 0 {
		parts = append(parts, fmt.Sprintf("%s changed", render.FormatInt(row.Changed)))
	}
	if row.OnlyLive > 0 {
		parts = append(parts, fmt.Sprintf("%s live-side only", render.FormatInt(row.OnlyLive)))
	}
	if row.OnlyEra > 0 {
		parts = append(parts, fmt.Sprintf("%s other-side only", render.FormatInt(row.OnlyEra)))
	}
	if len(parts) > 0 {
		return strings.Join(parts, " · ")
	}
	if row.State == "compared" {
		return "compared — no changes"
	}
	return "compared — no changes recorded"
}

func entityHref(kind, id string) string {
	return "/" + kindPlural(kind) + "/" + url.PathEscape(id)
}

// recTableClass returns the Records table class string. When a Kind column
// precedes Entity ID the mobile rule must not hide column 2, so the 3-column
// mobile column-hiding variant class is only applied to 3-column tables.
func recTableClass(hasKindColumn bool) string {
	if hasKindColumn {
		return "table table-sm d-rec-table"
	}
	return "table table-sm d-rec-table d-rec-3col"
}

// entityExistenceQuerier is the optional record-lookup capability a diff
// querier can expose (unit tests); the production path uses the oracle pool.
type entityExistenceQuerier interface {
	QueryEntityExists(ctx context.Context, kind, entityID string) (bool, error)
}

// recordExists reports whether (kind, entityID) resolves in the served Forever
// statement store. ok is false when no store is wired to this request.
func recordExists(ctx context.Context, kind, entityID string) (exists bool, ok bool) {
	if q, isQ := getQuerier(ctx).(entityExistenceQuerier); isQ {
		if v, err := q.QueryEntityExists(ctx, kind, entityID); err == nil {
			return v, true
		}
		return false, false
	}
	if pool := platform.PoolFromContext(ctx); pool != nil {
		if v, err := oracle2.QueryEntityExists(ctx, pool, kind, entityID); err == nil {
			return v, true
		}
	}
	return false, false
}

// onlyEraLinkableFallback is the measured default when no store is wired:
// item and object era-only ids resolve on the Forever site, spell/quest do not.
func onlyEraLinkableFallback(kind string) bool {
	return kind == "item" || kind == "object"
}

func diffRowKey(kind, id string) string { return kind + "\x00" + id }

// unlinkedOnlyEraRows marks era-only rows whose Forever record page does not
// exist. The diff artifact compares client exports; era-only entities are not
// in the Forever statement store, so linking them to /{kind}/{id} 404s.
func unlinkedOnlyEraRows(ctx context.Context, rows []oracle2.DiffEntityRow, sections []RecordSection) map[string]bool {
	var out map[string]bool
	seen := map[string]bool{}
	check := func(r oracle2.DiffEntityRow) {
		if r.Verdict != "only_era" {
			return
		}
		key := diffRowKey(r.Kind, r.EntityID)
		if seen[key] {
			return
		}
		seen[key] = true
		exists, ok := recordExists(ctx, r.Kind, r.EntityID)
		if !ok {
			exists = onlyEraLinkableFallback(r.Kind)
		}
		if !exists {
			if out == nil {
				out = map[string]bool{}
			}
			out[key] = true
		}
	}
	for _, r := range rows {
		check(r)
	}
	for _, sec := range sections {
		for _, r := range sec.Rows {
			check(r)
		}
	}
	return out
}

// RowLinked reports whether this diff row's ID cell may link to its Forever
// record page. Rows in the served store (both sides, live-only, and the
// item/object era-only ids that still resolve) stay linked; missing era-only
// rows render as plain IDs.
func (vm DiffViewModel) RowLinked(row oracle2.DiffEntityRow) bool {
	if row.Verdict != "only_era" {
		return true
	}
	return !vm.UnlinkedRowKeys[diffRowKey(row.Kind, row.EntityID)]
}

// RowName returns the resolved display name for a linked row, or "" when the
// optional lookup had no entry (no served store, timeout, or no name held).
func (vm DiffViewModel) RowName(row oracle2.DiffEntityRow) string {
	if len(vm.RowNames) == 0 {
		return ""
	}
	return vm.RowNames[diffRowKey(row.Kind, row.EntityID)]
}

func changedFieldsText(fields []string) string {
	if len(fields) == 0 {
		return "—"
	}
	return strings.Join(fields, ", ")
}
