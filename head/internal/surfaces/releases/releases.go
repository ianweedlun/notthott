package releases

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// Querier abstracts build metadata + reproducibility hash lookups for tests.
type Querier interface {
	QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	ComputeReproHash(ctx context.Context) (oracle2.ReproHashResult, error)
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

// RecordedBaselineReproHash is the superseded pre-Batch-1 D3 reference hash (historical only).
const RecordedBaselineReproHash = "f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10"

const (
	defaultCanonReproHashFile = "/home/ian/notthott-serve/canon-reprohash"
	envCanonReproHashFile     = "NOTTHOTT_CANON_REPROHASH_FILE"
)

func isLowerHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// loadCanonicalReproHash reads the expected canonical reprohash pin from
// NOTTHOTT_CANON_REPROHASH_FILE (if set) or /home/ian/notthott-serve/canon-reprohash.
// Returns ("", false) when the file is missing, unreadable, or not a valid
// 64-character lowercase hex digest. Never falls back to RecordedBaselineReproHash.
func loadCanonicalReproHash() (string, bool) {
	path := strings.TrimSpace(os.Getenv(envCanonReproHashFile))
	if path == "" {
		path = defaultCanonReproHashFile
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	pin := strings.TrimSpace(string(raw))
	if !isLowerHex64(pin) {
		return "", false
	}
	return pin, true
}

// Routes exports the data-release surface's HTTP routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/data-releases", Handler: handleDataReleases},
		{Method: http.MethodGet, Pattern: "/data-releases/cookbook", Handler: handleCookbook},
		{Method: http.MethodGet, Pattern: "/data-releases/{id}", Handler: handleDataReleaseDetail},
	}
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

func pageMetaFor(ctx context.Context, title string) render.PageMeta {
	m := buildMetaFor(ctx)
	return render.PageMeta{Title: title, Build: m.TargetBuild, StatementCount: m.StatementCount}
}

// loadIndex resolves the release index. It returns (nil, nil) when the index
// is unattached and an error when an attached index is unreadable/malformed.
func loadIndex() ([]oracle2.Release, error) {
	path := oracle2.ResolveReleaseIndexPath()
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	return oracle2.LoadReleaseIndex(path)
}

// releaseNotes extracts the top-level notes string from the verbatim release
// record kept by oracle2 (the typed Release struct carries no notes field).
func releaseNotes(rel oracle2.Release) string {
	var side struct {
		Notes string `json:"notes"`
	}
	if err := json.Unmarshal(rel.Raw(), &side); err != nil {
		return ""
	}
	return side.Notes
}

// diffArtifact resolves the attached diff artifact's sha256 for pin checks.
func diffArtifact() (path, sha, state string) {
	path = oracle2.ResolveDiffDBPath()
	if strings.TrimSpace(path) == "" {
		return "", "", ""
	}
	got, err := oracle2.FileSHA256(path)
	if err != nil {
		return path, "", "unreadable"
	}
	return path, got, ""
}

func servedBuildFor(ctx context.Context) oracle2.ServedBuild {
	m := buildMetaFor(ctx)
	// Match apiv1's served build_key resolution: the current release's pinned
	// client build_key (cfg.BuildKey), falling back to the release index entry
	// for the running build version when BuildInfo reports a key.
	key := ""
	if rels, err := loadIndex(); err == nil && rels != nil {
		if cur := oracle2.CurrentRelease(rels); cur != nil {
			key = cur.Build.BuildKey
		}
		if key == "" && m.TargetBuild != "" {
			for _, r := range rels {
				if r.Build.Version == m.TargetBuild && r.Build.BuildKey != "" {
					key = r.Build.BuildKey
				}
			}
		}
	}
	return oracle2.ServedBuild{Version: m.TargetBuild, BuildKey: key}
}

// ServedCell is the rendered "Matches served" cell for one pin check.
type ServedCell struct {
	IsCurrent     bool
	Status        string
	Detail        string
	CurrentID     string
	IsMatch       bool
	IsMismatch    bool
	IsNotChecked  bool
	IsUnverified  bool
	IsNotRecorded bool
}

// DetailRow is one label/value row on a data-release detail page.
type DetailRow struct {
	Label     string
	Value     string
	IsCode    bool
	NotRecord bool
	Served    *ServedCell
}

// isHashToken reports whether s is a long lowercase hex commit/digest token
// (40-hex git commit, 32-hex build key, 64-hex sha256).
func isHashToken(s string) bool {
	if len(s) < 16 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// IsHashValue reports whether Value holds a long hex commit/digest (possibly
// inside labels such as the diff live/era side) so narrow mobile pin tables
// wrap it without breaking ordinary words.
func (r DetailRow) IsHashValue() bool {
	if isHashToken(r.Value) {
		return true
	}
	for _, tok := range strings.FieldsFunc(r.Value, func(c rune) bool {
		return !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f'))
	}) {
		if isHashToken(tok) {
			return true
		}
	}
	return false
}

// ReleaseIndexRow is one row of the data-releases index table.
type ReleaseIndexRow struct {
	ID         string
	Href       string
	CreatedAt  string
	Version    string
	Product    string
	LayerNames string
	LayerCount string
	DiffID     string
	HasDiff    bool
}

// PinBanner is the mismatch-only/incomplete-only banner above the index.
type PinBanner struct {
	Show     bool
	Mismatch bool
	Text     string
}

// DataReleasesViewModel is the index page data.
type DataReleasesViewModel struct {
	Meta          render.PageMeta
	Rows          []ReleaseIndexRow
	Banner        PinBanner
	HasIndex      bool
	CookbookHref  string
	LatestRelease string
}

// LayerSection is one layer pin block on the detail page.
type LayerSection struct {
	Title string
	Rows  []DetailRow
}

// DataReleaseDetailViewModel is the detail page data.
type DataReleaseDetailViewModel struct {
	Meta         render.PageMeta
	Rel          oracle2.Release
	Notes        string
	IsCurrent    bool
	StatusLine   string
	StatusBadge  string // "" | "bad" | "muted"
	BuildRows    []DetailRow
	Layers       []LayerSection
	HasLayers    bool
	DiffRows     []DetailRow
	HasDiff      bool
	RepinTrigger string
	Policy       string
}

// StateViewModel is an honest state page (unknown release, unattached index).
type StateViewModel struct {
	Meta      render.PageMeta
	Title     string
	Message   string
	BackHref  string
	BackLabel string
}

func statePage(w http.ResponseWriter, r *http.Request, status int, title, message, backHref, backLabel string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = StatePage(StateViewModel{
		Meta: pageMetaFor(r.Context(), title), Title: title, Message: message,
		BackHref: backHref, BackLabel: backLabel,
	}).Render(r.Context(), w)
}

func servedCell(check *oracle2.ServedCheckEntry, rel oracle2.Release, servedBuild oracle2.ServedBuild, reason string, isCurrent bool, currentID string) *ServedCell {
	c := &ServedCell{IsCurrent: isCurrent, CurrentID: currentID}
	if !isCurrent || check == nil {
		c.Status = "not_current"
		return c
	}
	c.Status = check.Status
	switch check.Status {
	case "match":
		c.IsMatch = true
	case "mismatch":
		c.IsMismatch = true
		c.Detail = oracle2.ServedMismatchText(*check, rel, servedBuild)
	case "not_recorded":
		c.IsNotRecorded = true
	case "not_checked":
		c.IsNotChecked = true
	case "unverified":
		c.IsUnverified = true
		c.Detail = reason
		if c.Detail == "" {
			c.Detail = "served digest unreadable"
		}
	}
	return c
}

func servedStatusLine(sc oracle2.ServedCheck, rel oracle2.Release, servedBuild oracle2.ServedBuild, currentID string) (line, badge string) {
	if !sc.ReleaseCurrent {
		cid := currentID
		if cid == "" {
			cid = "the current release"
		}
		return fmt.Sprintf("This is not the current release; the served check applies to %s.", cid), "muted"
	}
	var mismatches []oracle2.ServedCheckEntry
	var others []string
	for _, c := range sc.Checks {
		if c.Status == "mismatch" {
			mismatches = append(mismatches, c)
		} else if c.Status != "match" {
			others = append(others, c.Label)
		}
	}
	if len(mismatches) > 0 {
		var clauses []string
		for _, c := range mismatches {
			clauses = append(clauses, fmt.Sprintf("%s: %s", c.Label, oracle2.ServedMismatchText(c, rel, servedBuild)))
		}
		return strings.Join(clauses, ", ") + ".", "bad"
	}
	matched, total := 0, len(sc.Checks)
	for _, c := range sc.Checks {
		if c.Status == "match" {
			matched++
		}
	}
	if len(others) > 0 {
		return fmt.Sprintf("Pins vs served: %d of %d match; %d could not be verified (%s).",
			matched, total, len(others), strings.Join(others, ", ")), "muted"
	}
	return fmt.Sprintf("Pins vs served: %d of %d match.", matched, total), "muted"
}

func indexPinBanner(sc oracle2.ServedCheck, rel oracle2.Release, servedBuild oracle2.ServedBuild) PinBanner {
	if !sc.ReleaseCurrent || (sc.OK != nil && *sc.OK) {
		return PinBanner{}
	}
	var mismatches []oracle2.ServedCheckEntry
	var others []string
	for _, c := range sc.Checks {
		if c.Status == "mismatch" {
			mismatches = append(mismatches, c)
		} else if c.Status != "match" {
			others = append(others, c.Label)
		}
	}
	if len(mismatches) > 0 {
		var clauses []string
		for _, c := range mismatches {
			clauses = append(clauses, fmt.Sprintf("%s: %s", c.Label, oracle2.ServedMismatchText(c, rel, servedBuild)))
		}
		return PinBanner{Show: true, Mismatch: true, Text: strings.Join(clauses, ", ") + "."}
	}
	matched := 0
	for _, c := range sc.Checks {
		if c.Status == "match" {
			matched++
		}
	}
	return PinBanner{
		Show: true, Mismatch: false,
		Text: fmt.Sprintf("Pins vs served: %d of %d match; %d could not be verified (%s).",
			matched, len(sc.Checks), len(others), strings.Join(others, ", ")),
	}
}

func buildIndexRows(rels []oracle2.Release) []ReleaseIndexRow {
	rows := make([]ReleaseIndexRow, 0, len(rels))
	for _, rel := range rels {
		layerSet := map[string]bool{}
		for _, l := range rel.Layers {
			name := l.Layer
			if name == "" {
				name = "?"
			}
			layerSet[name] = true
		}
		names := make([]string, 0, len(layerSet))
		for n := range layerSet {
			names = append(names, n)
		}
		sort.Strings(names)
		layerNames := strings.Join(names, ", ")
		if layerNames == "" {
			layerNames = "not recorded"
		}
		row := ReleaseIndexRow{
			ID: rel.ID, Href: "/data-releases/" + rel.ID, CreatedAt: rel.CreatedAt,
			Version: rel.Build.Version, Product: rel.Build.Product,
			LayerNames: layerNames, LayerCount: fmt.Sprintf("%d layer pins", len(rel.Layers)),
		}
		if rel.Diff != nil && rel.Diff.ID != "" {
			row.DiffID = rel.Diff.ID
			row.HasDiff = true
		}
		rows = append(rows, row)
	}
	return rows
}

func handleDataReleases(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rels, err := loadIndex()
	if err != nil {
		statePage(w, r, http.StatusServiceUnavailable, "No data release recorded",
			"The attached release metadata is unreadable or malformed; no partial index is served.",
			"/", "Back to home")
		return
	}
	if rels == nil {
		statePage(w, r, http.StatusServiceUnavailable, "No data release recorded",
			"No release metadata is attached to this server. Releases are minted by an operator at release creation; none is recorded here yet.",
			"/", "Back to home")
		return
	}
	rows := buildIndexRows(rels)
	rowIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		rowIDs = append(rowIDs, row.ID)
	}
	vm := DataReleasesViewModel{
		Meta:          pageMetaFor(ctx, "Data releases"),
		Rows:          rows,
		HasIndex:      true,
		CookbookHref:  "/data-releases/cookbook",
		LatestRelease: maxReleaseID(rowIDs),
	}
	if current := oracle2.CurrentRelease(rels); current != nil {
		diffPath, diffSHA, diffState := diffArtifact()
		served := servedBuildFor(ctx)
		sc := releaseServedCheck(*current, current, served, diffPath, diffSHA, diffState)
		vm.Banner = indexPinBanner(sc, *current, served)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DataReleasesPage(vm).Render(ctx, w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func optionalValue(p *string) (string, bool) {
	if p == nil || *p == "" {
		return "", false
	}
	return *p, true
}

func handleDataReleaseDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rid := platform.URLParam(r, "id")
	rels, err := loadIndex()
	if err != nil {
		statePage(w, r, http.StatusNotFound, "Unknown release",
			"No release metadata is attached to this server.",
			"/data-releases", "Back to Data releases")
		return
	}
	var rel *oracle2.Release
	if rels != nil && oracle2.ValidReleaseID(rid) {
		for i := range rels {
			if rels[i].ID == rid {
				rel = &rels[i]
				break
			}
		}
	}
	if rel == nil {
		msg := fmt.Sprintf("No data release recorded with id “%s”.", rid)
		if rels == nil {
			msg = "No release metadata is attached to this server."
		}
		statePage(w, r, http.StatusNotFound, "Unknown release", msg,
			"/data-releases", "Back to Data releases")
		return
	}
	current := oracle2.CurrentRelease(rels)
	currentID := ""
	if current != nil {
		currentID = current.ID
	}
	diffPath, diffSHA, diffState := diffArtifact()
	served := servedBuildFor(ctx)
	sc := releaseServedCheck(*rel, current, served, diffPath, diffSHA, diffState)
	statusLine, statusBadge := servedStatusLine(sc, *rel, served, currentID)
	isCurrent := sc.ReleaseCurrent

	findCheck := func(pin, label string) *oracle2.ServedCheckEntry {
		if !isCurrent {
			return nil
		}
		for i := range sc.Checks {
			c := &sc.Checks[i]
			if c.Pin == pin && (pin != "layer" || c.Label == label) {
				return c
			}
		}
		return nil
	}

	vm := DataReleaseDetailViewModel{
		Meta:         pageMetaFor(ctx, "Data release "+rel.ID),
		Rel:          *rel,
		Notes:        releaseNotes(*rel),
		IsCurrent:    isCurrent,
		StatusLine:   statusLine,
		StatusBadge:  statusBadge,
		RepinTrigger: rel.RepinTrigger,
		Policy:       rel.Policy.DiffPublish,
	}

	// Build pin rows.
	b := rel.Build
	buildCheck := findCheck("build", "")
	buildReason := ""
	if buildCheck != nil && buildCheck.Status == "unverified" {
		buildReason = "the served build key is not recorded in the PostgreSQL statement store"
	}
	hotfixStatus, dbcacheSHA := "—", "—"
	if b.Hotfix != nil {
		if b.Hotfix.Status != "" {
			hotfixStatus = b.Hotfix.Status
		}
		if b.Hotfix.DbcacheSHA256 != "" {
			dbcacheSHA = b.Hotfix.DbcacheSHA256
		}
	}
	vm.BuildRows = []DetailRow{
		{Label: "Matches served", Served: servedCell(buildCheck, *rel, served, buildReason, isCurrent, currentID)},
		{Label: "Product", Value: dash(b.Product)},
		{Label: "Version", Value: dash(b.Version)},
		{Label: "Build key", Value: dash(b.BuildKey), IsCode: true},
		{Label: "Locale", Value: dash(b.Locale)},
		{Label: "Hotfix status", Value: hotfixStatus},
		{Label: "DBCache sha256", Value: dbcacheSHA, IsCode: true},
	}

	// Layer sections.
	vm.HasLayers = len(rel.Layers) > 0
	for idx, layer := range rel.Layers {
		label := layer.Layer
		var layerCheck *oracle2.ServedCheckEntry
		if isCurrent {
			// Layer checks are appended in order after the build check.
			pos := idx + 1
			if pos < len(sc.Checks) && sc.Checks[pos].Pin == "layer" {
				layerCheck = &sc.Checks[pos]
			}
		}
		commitOrRel := ""
		if v, ok := optionalValue(layer.Commit); ok {
			commitOrRel = v
		} else if v, ok := optionalValue(layer.Release); ok {
			commitOrRel = v
		}
		var commitRow DetailRow
		if commitOrRel != "" {
			commitRow = DetailRow{Label: "Commit / release", Value: commitOrRel}
		} else {
			commitRow = DetailRow{Label: "Commit / release", NotRecord: true}
		}
		var retrievedRow DetailRow
		if v, ok := optionalValue(layer.RetrievedAt); ok {
			retrievedRow = DetailRow{Label: "Retrieved at", Value: v}
		} else {
			retrievedRow = DetailRow{Label: "Retrieved at", NotRecord: true}
		}
		sha := layer.SHA256
		if sha == "" {
			sha = "—"
		}
		title := layer.Artifact
		if title == "" {
			title = layer.Layer
		}
		if title == "" {
			title = "layer"
		}
		vm.Layers = append(vm.Layers, LayerSection{
			Title: title,
			Rows: []DetailRow{
				{Label: "Matches served", Served: servedCell(layerCheck, *rel, served, "", isCurrent, currentID)},
				{Label: "Layer", Value: dash(layer.Layer)},
				{Label: "Artifact", Value: dash(layer.Artifact)},
				{Label: "Source type", Value: dash(layer.SourceType)},
				commitRow,
				{Label: "Namespace", Value: dash(layer.Namespace)},
				{Label: "Target build", Value: dash(layer.TargetBuild)},
				retrievedRow,
				{Label: "sha256", Value: sha, IsCode: true},
			},
		})
		_ = label
	}

	// Diff pin.
	if rel.Diff != nil {
		vm.HasDiff = true
		diffCheck := findCheck("diff", "")
		reason := ""
		if diffCheck != nil && diffCheck.Status == "unverified" {
			if diffState == "changed" {
				reason = "served file changed since server start"
			} else {
				reason = "served digest unreadable"
			}
		}
		d := rel.Diff
		liveSide := fmt.Sprintf("%s %s (%s)", dash(d.Live.Product), dash(d.Live.Version), dash(d.Live.BuildKey))
		eraSide := fmt.Sprintf("%s %s (%s)", dash(d.Era.Product), dash(d.Era.Version), dash(d.Era.BuildKey))
		vm.DiffRows = []DetailRow{
			{Label: "Matches served", Served: servedCell(diffCheck, *rel, served, reason, isCurrent, currentID)},
			{Label: "Diff id", Value: dash(d.ID)},
			{Label: "Schema version", Value: dash(d.SchemaVersion)},
			{Label: "Live side", Value: liveSide},
			{Label: "Other side", Value: eraSide},
			{Label: "sha256", Value: dash(d.SHA256), IsCode: true},
			{Label: "Policy", Value: dash(d.Policy)},
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DataReleaseDetailPage(vm).Render(ctx, w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func dash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// --- cookbook page --------------------------------------------------------

// RecipeStep is one pinned build recipe step.
type RecipeStep struct {
	Title    string
	Detail   string
	Command  string
	LinkHref string
	LinkText string
}

// LayerPinRow is one pinned source layer row on the cookbook page.
type LayerPinRow struct {
	Layer       string
	Artifact    string
	Pin         string
	TargetBuild string
	SHA256      string
	Href        string
}

// CookbookViewModel is the data-release cookbook page data.
type CookbookViewModel struct {
	Meta                 render.PageMeta
	ServedBuild          string
	Statements           string
	HasRepro             bool
	ReproHash            string
	ReproCounts          string
	HasBaseline          bool
	Baseline             string
	BaselineMatch        bool
	HistoricalD3Baseline string
	HasRelease           bool
	CurrentID            string
	CurrentHref          string
	Layers               []LayerPinRow
	Steps                []RecipeStep
	Notice               string
}

// reproCache caches the live reprohash per process (computed once; the
// statements table only changes on a cookbook rebuild).
var (
	reproMu     sync.Mutex
	reproCached *oracle2.ReproHashResult
)

func computeReproCached(ctx context.Context) (*oracle2.ReproHashResult, error) {
	if q := getQuerier(ctx); q != nil {
		res, err := q.ComputeReproHash(ctx)
		if err != nil {
			return nil, err
		}
		return &res, nil
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return nil, fmt.Errorf("database pool not configured")
	}
	reproMu.Lock()
	defer reproMu.Unlock()
	if reproCached != nil {
		return reproCached, nil
	}
	res, err := oracle2.ComputeReproHash(ctx, pool)
	if err != nil {
		return nil, err
	}
	reproCached = &res
	return reproCached, nil
}

func handleCookbook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	buildMeta := buildMetaFor(ctx)
	rels, err := loadIndex()
	canonPin, hasCanonPin := loadCanonicalReproHash()
	vm := CookbookViewModel{
		Meta:                 pageMetaFor(ctx, "Data-release cookbook"),
		ServedBuild:          dash(buildMeta.TargetBuild),
		Statements:           render.FormatInt(buildMeta.StatementCount),
		HasBaseline:          hasCanonPin,
		Baseline:             canonPin,
		HistoricalD3Baseline: RecordedBaselineReproHash,
	}
	if err != nil {
		vm.Notice = "The attached release metadata is unreadable or malformed; no release pins are shown."
	} else if rels == nil {
		vm.Notice = "No data release is recorded on this server yet — the pinned recipes below build the PostgreSQL statement store; a release record is minted separately."
	}
	if repro, err := computeReproCached(ctx); err == nil && repro != nil {
		vm.HasRepro = true
		vm.ReproHash = repro.ReproHash
		vm.ReproCounts = fmt.Sprintf("%s entities · %s statements · %s qualifiers",
			render.FormatInt(repro.Entities), render.FormatInt(repro.Statements), render.FormatInt(repro.Qualifiers))
		vm.BaselineMatch = hasCanonPin && repro.ReproHash == canonPin
	}
	if rels != nil {
		if current := oracle2.CurrentRelease(rels); current != nil {
			vm.HasRelease = true
			vm.CurrentID = current.ID
			vm.CurrentHref = "/data-releases/" + current.ID
			for _, layer := range current.Layers {
				pin := ""
				if v, ok := optionalValue(layer.Commit); ok {
					pin = v
				} else if v, ok := optionalValue(layer.Release); ok {
					pin = v
				}
				vm.Layers = append(vm.Layers, LayerPinRow{
					Layer: layer.Layer, Artifact: layer.Artifact, Pin: pin,
					TargetBuild: layer.TargetBuild, SHA256: layer.SHA256, Href: vm.CurrentHref,
				})
			}
		}
	}
	cookbookCommand := `cd head && go run ./cmd/notthott oracle build --client <pinned-client-db2> --questie-dir /home/ian/notthott-data/questiedb-clean-5a68449a377a --polestar-dir /home/ian/notthott-external/polestar-2026.12.1/forever-db --eglink-dir /home/ian/notthott-external/eglink --cjber-dir /home/ian/notthott-external/cjber --target-build 1.60.1.71619`
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		pool = platform.DefaultPool()
	}
	if pool != nil {
		var clientSQLitePath string
		qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := pool.QueryRow(qctx, `SELECT COALESCE((SELECT file_path FROM public.source_snapshots WHERE origin_key = $1 ORDER BY snapshot_id LIMIT 1), '')`, "client-db2-map").Scan(&clientSQLitePath)
		cancel()
		if err == nil && clientSQLitePath != "" {
			cookbookCommand = fmt.Sprintf(`cd head && go run ./cmd/notthott oracle build --client %s --questie-dir /home/ian/notthott-data/questiedb-clean-5a68449a377a --polestar-dir /home/ian/notthott-external/polestar-2026.12.1/forever-db --eglink-dir /home/ian/notthott-external/eglink --cjber-dir /home/ian/notthott-external/cjber --target-build 1.60.1.71619 --dsn "dbname=oracle_v2_dev user=notthott host=/var/run/postgresql"`, clientSQLitePath)
		}
	}
	vm.Steps = []RecipeStep{
		{
			Title:   "Create a fresh PostgreSQL database",
			Detail:  "PostgreSQL 18; role notthott (peer auth mapped from ian → notthott).",
			Command: "createdb -U notthott oracle_v2_dev",
		},
		{
			Title:   "Build & load straight to PostgreSQL from pinned sources (Go cookbook)",
			Detail:  "Pinned client export + QuestieDB/Polestar/EG Link/CJBEr checkouts; every layer emits provenance statements.",
			Command: cookbookCommand,
		},
		{
			Title:   "Verify reproducibility (content hash)",
			Detail:  "Deterministic SHA-256 over statements, qualifiers and entities; two rebuilds must produce the same hash.",
			Command: `cd head && go run ./cmd/reprohash --dsn "dbname=oracle_v2_dev user=notthott host=/var/run/postgresql"`,
		},
		{
			Title:    "Record a data release (vYYYY.M.P)",
			Detail:   "An operator mints the release record in the private release index (outside git): build pin, layer pins with sha256, diff pin, re-pin trigger and publication policy.",
			LinkHref: "/data-releases", LinkText: "Open /data-releases",
		},
		{
			Title:   "Serve the head & verify pins",
			Detail:  "The server compares release pins against what it serves; the diff pages read the held diff artifact read-only.",
			Command: `cd head && go run ./cmd/notthott --dsn "dbname=oracle_v2_dev user=notthott host=/var/run/postgresql" --addr 127.0.0.1:8124`,
		},
	}
	if vm.HasRelease {
		vm.Steps[3].LinkText = "Open " + vm.CurrentHref
		vm.Steps[3].LinkHref = vm.CurrentHref
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := CookbookPage(vm).Render(ctx, w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}
