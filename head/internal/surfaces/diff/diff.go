package diff

import (
	"context"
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
	Census         oracle2.DiffCensus
	CensusSummary  string
	SkippedNames   string
	Caveats        []string
	ProvRows       []ProvRow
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

func handleDiffKindPath(w http.ResponseWriter, r *http.Request) {
	kind := platform.URLParam(r, "kind")
	handleDiffWithKind(w, r, true, kind)
}

func handleDiff(w http.ResponseWriter, r *http.Request) {
	handleDiffWithKind(w, r, false, "")
}

func handleDiffWithKind(w http.ResponseWriter, r *http.Request, kindFromPath bool, pathKind string) {
	ctx := r.Context()
	q := r.URL.Query()
	buildMeta := buildMetaFor(ctx)
	servedBuild := buildMeta.TargetBuild
	baseMeta := render.PageMeta{Title: "Diff", Build: servedBuild, StatementCount: buildMeta.StatementCount}

	path := oracle2.ResolveDiffDBPath()
	if strings.TrimSpace(path) == "" {
		statePage(w, r, http.StatusServiceUnavailable, "Diff unavailable",
			"Diff not configured — no pinned diff artifact is attached to this server.")
		return
	}
	store, err := oracle2.OpenDiffStore(path)
	if err != nil {
		statePage(w, r, http.StatusServiceUnavailable, "Diff unavailable",
			"Diff unavailable — the attached diff artifact could not be read.")
		return
	}
	defer store.Close()

	policy, _ := effectivePolicy()
	ok, _, msg := oracle2.DiffPolicyDecision(store, policy)
	if !ok {
		statePage(w, r, http.StatusServiceUnavailable, "Diff not published", msg)
		return
	}

	artifactKinds := append([]string(nil), store.Kinds...)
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
	if kind != "" {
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

	summary, err := store.KindSummary()
	if err != nil {
		statePage(w, r, http.StatusInternalServerError, "Diff unavailable", "The attached diff artifact could not be read.")
		return
	}
	breakdownRows, err := store.FieldBreakdown()
	if err != nil {
		statePage(w, r, http.StatusInternalServerError, "Diff unavailable", "The attached diff artifact could not be read.")
		return
	}
	census, err := store.Census()
	if err != nil {
		statePage(w, r, http.StatusInternalServerError, "Diff unavailable", "The attached diff artifact could not be read.")
		return
	}

	live := store.LivePin()
	era := store.EraPin()
	cross := store.ArtifactClass() == "cross_product"
	stale := store.StaleVsManifest(servedBuild)
	liveV := dashIfEmpty(live.Version)
	eraV := dashIfEmpty(era.Version)

	vm := DiffViewModel{
		Meta:        baseMeta,
		Kind:        kind,
		Verdict:     verdict,
		Page:        page,
		KindView:    kind != "",
		Cross:       cross,
		Stale:       stale,
		Live:        live,
		Era:         era,
		PinLine:     pinLine(live, era),
		Policy:      policy,
		ServedBuild: servedBuild,
		DiffID:      strings.TrimSuffix(fileBaseName(path), fileExt(path)),
		Summary:     summary,
		Census:      census,
		Caveats:     store.Caveats(),
		LiveV:       liveV,
		EraV:        eraV,
	}
	if sha, err := oracle2.FileSHA256(path); err == nil {
		vm.DiffSHA = sha
	}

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
	if kind != "" {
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

func changedFieldsText(fields []string) string {
	if len(fields) == 0 {
		return "—"
	}
	return strings.Join(fields, ", ")
}
