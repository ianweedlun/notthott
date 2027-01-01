package apiv1

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/diff"
)

// Diff envelope types mirror toolkit/openapi.yaml DiffObject / DiffKindCount /
// DiffSummary / DiffKindRows. The values come from the pinned artifact (or the
// manifest comparison), never typed from the served build.

type diffObject struct {
	ID              string            `json:"id"`
	SchemaVersion   string            `json:"schema_version"`
	Live            diffSidePins      `json:"live"`
	Era             diffSidePins      `json:"era"`
	ToolVersion     string            `json:"tool_version"`
	GeneratedFrom   diffGeneratedFrom `json:"generated_from"`
	StaleVsManifest bool              `json:"stale_vs_manifest"`
}

type diffSidePins struct {
	Product       string `json:"product"`
	Build         string `json:"build"`
	Version       string `json:"version"`
	BuildKey      string `json:"build_key"`
	Locale        string `json:"locale"`
	Source        string `json:"source"`
	DbcacheStatus string `json:"dbcache_status"`
}

type diffGeneratedFrom struct {
	Artifacts []string `json:"artifacts"`
}

type diffKindCount struct {
	Kind      string `json:"kind"`
	OnlyLive  int64  `json:"only_live"`
	OnlyEra   int64  `json:"only_era"`
	Changed   int64  `json:"changed"`
	Unchanged int64  `json:"unchanged"`
	Total     int64  `json:"total"`
}

type diffSummaryResponse struct {
	Policy        string                 `json:"policy"`
	Diff          diffObject             `json:"diff"`
	Kinds         []diffKindCount        `json:"kinds"`
	Fields        []oracle2.DiffFieldRow `json:"fields"`
	SkippedTables []string               `json:"skipped_tables"`
	Caveats       []string               `json:"caveats"`
}

type diffKindRowsResponse struct {
	Policy   string                  `json:"policy"`
	Diff     diffObject              `json:"diff"`
	Kind     string                  `json:"kind"`
	Verdict  string                  `json:"verdict"`
	Total    int                     `json:"total"`
	Page     int                     `json:"page"`
	PageSize int                     `json:"page_size"`
	Rows     []oracle2.DiffEntityRow `json:"rows"`
}

// diffSidePinsFrom maps the artifact's DiffSide onto the API pin object. The
// schema requires both build and build_key: build is the side artifact file,
// version its build version, build_key its build hash.
func diffSidePinsFrom(s oracle2.DiffSide) diffSidePins {
	return diffSidePins{
		Product:       s.Product,
		Build:         s.FileName,
		Version:       s.Version,
		BuildKey:      s.BuildKey,
		Locale:        s.Locale,
		Source:        s.Source,
		DbcacheStatus: s.DbcacheStatus,
	}
}

func diffObjectFrom(data diff.DiffData) diffObject {
	return diffObject{
		ID:              data.DiffID,
		SchemaVersion:   data.SchemaVersion,
		Live:            diffSidePinsFrom(data.Live),
		Era:             diffSidePinsFrom(data.Era),
		ToolVersion:     data.ToolVersion,
		GeneratedFrom:   diffGeneratedFrom{Artifacts: data.GeneratedFrom},
		StaleVsManifest: data.Stale,
	}
}

func diffKindCountsFrom(in []oracle2.DiffKindCount) []diffKindCount {
	out := make([]diffKindCount, 0, len(in))
	for _, r := range in {
		out = append(out, diffKindCount{
			Kind:      r.Kind,
			OnlyLive:  r.OnlyLive,
			OnlyEra:   r.OnlyEra,
			Changed:   r.Changed,
			Unchanged: r.Unchanged,
			Total:     r.Total,
		})
	}
	return out
}

func servedBuild(ctx context.Context) string {
	if pool := platform.PoolFromContext(ctx); pool != nil {
		if meta, err := oracle2.QueryBuildMeta(ctx, pool); err == nil {
			return meta.TargetBuild
		}
	}
	return ""
}

// writeDiffError writes a JSON Error, optionally adding the page_not_found
// extras (page, last_page, total).
func writeDiffError(w http.ResponseWriter, status int, code, detail string, extras map[string]any) {
	body := map[string]any{"error": code}
	if detail != "" {
		body["detail"] = detail
	}
	for k, v := range extras {
		body[k] = v
	}
	writeJSON(w, status, body)
}

// handleDiff serves GET /api/v1/diff: with mode=build (or omitted / live_vs_era)
// returns the build-pair snapshot summary or the policy-gated summary of the
// pinned diff artifact. Unknown mode → 400 unknown_mode. For the default
// live_vs_era mode: 503 diff_not_configured only when no artifact is attached;
// an attached artifact the policy gate rejects returns its gate code.
func handleDiff(w http.ResponseWriter, r *http.Request) {
	mode := strings.TrimSpace(r.URL.Query().Get("mode"))
	// Opt-in view=directional (ruling 2B): only runs when view is non-empty so
	// default and view= (empty) requests keep their exact legacy byte output.
	if view := strings.TrimSpace(r.URL.Query().Get("view")); view != "" {
		if view != "directional" {
			writeDiffError(w, http.StatusBadRequest, "unknown_view",
				"Unknown view "+strconv.Quote(view)+". Expected view=directional or omitted view.", nil)
			return
		}
		// view=directional with omitted/empty mode implies build mode; an explicit
		// non-build mode (e.g. live_vs_era) is rejected with 400 invalid_view.
		if mode != "" && mode != "build" {
			writeDiffError(w, http.StatusBadRequest, "invalid_view",
				"view=directional is only supported with mode=build (or omitted mode); got mode="+strconv.Quote(mode)+".", nil)
			return
		}
		payload, ok, reason := diff.LoadBuildDirectionalViewWithPool(r.Context(), platform.PoolFromContext(r.Context()))
		if !ok {
			if reason == "" {
				reason = "build snapshot files are unavailable on this server"
			}
			writeDiffError(w, http.StatusServiceUnavailable, "diff_unavailable", reason, nil)
			return
		}
		writeJSON(w, http.StatusOK, payload)
		return
	}
	switch mode {
	case "build":
		handleDiffBuild(w, r)
		return
	case "", "live_vs_era":
	default:
		writeDiffError(w, http.StatusBadRequest, "unknown_mode",
			"Unknown mode "+strconv.Quote(mode)+". Expected one of: build, live_vs_era (default when omitted: live_vs_era).", nil)
		return
	}
	cfg := getConfig(r.Context())
	if strings.TrimSpace(cfg.DiffPath) == "" {
		writeDiffError(w, http.StatusServiceUnavailable, "diff_not_configured",
			"No pinned diff artifact is attached to this server.", nil)
		return
	}
	store, data, err := diff.LoadDiffDataWithPool(r.Context(), platform.PoolFromContext(r.Context()), cfg.DiffPath, oracle2.ResolveDiffPolicy(), servedBuild(r.Context()))
	if err != nil {
		var pe *diff.DiffPolicyError
		if errors.As(err, &pe) {
			writeDiffError(w, http.StatusServiceUnavailable, pe.Code, pe.Msg, nil)
			return
		}
		writeDiffError(w, http.StatusServiceUnavailable, "diff_unavailable", err.Error(), nil)
		return
	}
	defer store.Close()

	rows, err := store.FieldRows()
	if err != nil {
		writeDiffError(w, http.StatusServiceUnavailable, "diff_unavailable", err.Error(), nil)
		return
	}
	skipped := make([]string, 0, len(data.Census.Skipped))
	for _, s := range data.Census.Skipped {
		skipped = append(skipped, s.Table)
	}
	writeJSON(w, http.StatusOK, diffSummaryResponse{
		Policy:        data.Policy,
		Diff:          diffObjectFrom(data),
		Kinds:         diffKindCountsFrom(data.Summary),
		Fields:        rows,
		SkippedTables: skipped,
		Caveats:       data.Caveats,
	})
}

// Build-pair response types for GET /api/v1/diff?mode=build. Projected from the
// exact cached loader result used by HTML /diff?mode=build (and the same field
// names as its `format=json` summary plus policy: "build").
type diffBuildSideMeta struct {
	Build    string `json:"build"`
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
	BuildKey string `json:"build_key,omitempty"`
}

type diffBuildTableSummary struct {
	Name     string `json:"name"`
	RowsA    int64  `json:"rows_a"`
	RowsB    int64  `json:"rows_b"`
	NetDelta int64  `json:"net_delta"`
	Added    int    `json:"added"`
	Removed  int    `json:"removed"`
	Modified int    `json:"modified"`
}

type diffBuildSkippedTable struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type diffBuildSummaryResponse struct {
	Mode              string                  `json:"mode"`
	Policy            string                  `json:"policy"`
	Available         bool                    `json:"available"`
	From              diffBuildSideMeta       `json:"from"`
	To                diffBuildSideMeta       `json:"to"`
	SnapshotASHA256   string                  `json:"snapshot_a_sha256"`
	SnapshotBSHA256   string                  `json:"snapshot_b_sha256"`
	BuildKeys         map[string]string       `json:"build_keys"`
	TablesCompared    int                     `json:"tables_compared"`
	TotalClientTables int                     `json:"total_client_tables"`
	TablesChanged     int                     `json:"tables_changed"`
	TablesUnchanged   int                     `json:"tables_unchanged"`
	TablesSkipped     int                     `json:"tables_skipped"`
	SkippedTables     []diffBuildSkippedTable `json:"skipped_tables"`
	Tables            []diffBuildTableSummary `json:"tables"`
}

// handleDiffBuild serves GET /api/v1/diff?mode=build from the cached build-pair
// snapshot loader (no live_vs_era artifact or DiffPath required). Unavailable
// snapshots return 503 diff_unavailable with the loader's reason as detail.
func handleDiffBuild(w http.ResponseWriter, r *http.Request) {
	res := diff.LoadBuildDiffSummaryWithPool(r.Context(), platform.PoolFromContext(r.Context()))
	if !res.Available {
		detail := res.Reason
		if detail == "" {
			detail = "build snapshot files are unavailable on this server"
		}
		writeDiffError(w, http.StatusServiceUnavailable, "diff_unavailable", detail, nil)
		return
	}
	skipped := make([]diffBuildSkippedTable, 0, len(res.SkippedTables))
	for _, sk := range res.SkippedTables {
		skipped = append(skipped, diffBuildSkippedTable{Name: sk.Name, Reason: sk.Reason})
	}
	tables := make([]diffBuildTableSummary, 0, len(res.Tables))
	for _, t := range res.Tables {
		tables = append(tables, diffBuildTableSummary{
			Name: t.Name, RowsA: t.RowsA, RowsB: t.RowsB, NetDelta: t.NetDelta,
			Added: t.Added, Removed: t.Removed, Modified: t.Modified,
		})
	}
	bk := res.BuildKeys
	if bk == nil {
		bk = map[string]string{}
	}
	writeJSON(w, http.StatusOK, diffBuildSummaryResponse{
		Mode:              "build",
		Policy:            "build",
		Available:         true,
		From:              diffBuildSideMeta{Build: res.From.Build, Path: res.From.Path, SHA256: res.From.SHA256, BuildKey: res.From.BuildKey},
		To:                diffBuildSideMeta{Build: res.To.Build, Path: res.To.Path, SHA256: res.To.SHA256, BuildKey: res.To.BuildKey},
		SnapshotASHA256:   res.SnapshotASHA256,
		SnapshotBSHA256:   res.SnapshotBSHA256,
		BuildKeys:         bk,
		TablesCompared:    len(res.Tables),
		TotalClientTables: res.TotalClientTables,
		TablesChanged:     res.TablesChanged,
		TablesUnchanged:   res.TablesUnchanged,
		TablesSkipped:     len(res.SkippedTables),
		SkippedTables:     skipped,
		Tables:            tables,
	})
}

// handleDiffKind serves GET /api/v1/diff/kind: one page of per-record verdicts
// for a diffed kind. Unknown kind/verdict or invalid paging → 400; a page past
// the last → 404 page_not_found; unattached/unpublished → 503.
func handleDiffKind(w http.ResponseWriter, r *http.Request) {
	cfg := getConfig(r.Context())
	if strings.TrimSpace(cfg.DiffPath) == "" {
		writeDiffError(w, http.StatusServiceUnavailable, "diff_not_configured",
			"No pinned diff artifact is attached to this server.", nil)
		return
	}

	kind := strings.TrimSpace(chi.URLParam(r, "kind"))
	validKind := false
	for _, k := range oracle2.DiffKinds {
		if k == kind {
			validKind = true
			break
		}
	}
	if !validKind {
		writeDiffError(w, http.StatusBadRequest, "unknown_kind",
			"Unknown diff kind "+strconv.Quote(kind)+". Expected one of: "+strings.Join(oracle2.DiffKinds, ", "), nil)
		return
	}

	q := r.URL.Query()
	verdict := strings.TrimSpace(q.Get("verdict"))
	if verdict == "" {
		verdict = "all"
	}
	validVerdict := false
	for _, v := range oracle2.DiffVerdicts {
		if v == verdict {
			validVerdict = true
			break
		}
	}
	if !validVerdict {
		writeDiffError(w, http.StatusBadRequest, "unknown_verdict",
			"Unknown verdict "+strconv.Quote(verdict)+". Expected one of: "+strings.Join(oracle2.DiffVerdicts, ", "), nil)
		return
	}

	rawID := strings.TrimSpace(q.Get("id"))
	hasID := rawID != ""
	canonicalID := ""
	if hasID {
		parsedID, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil || parsedID <= 0 || strconv.FormatInt(parsedID, 10) != rawID {
			writeDiffError(w, http.StatusBadRequest, "invalid_id", "id must be a positive decimal integer entity_id.", nil)
			return
		}
		canonicalID = strconv.FormatInt(parsedID, 10)
	}

	page, pageSize, code, detail := parsePageParams(q, 50)
	if code != "" {
		writeDiffError(w, http.StatusBadRequest, code, detail, nil)
		return
	}

	store, data, err := diff.LoadDiffDataWithPool(r.Context(), platform.PoolFromContext(r.Context()), cfg.DiffPath, oracle2.ResolveDiffPolicy(), servedBuild(r.Context()))
	if err != nil {
		var pe *diff.DiffPolicyError
		if errors.As(err, &pe) {
			writeDiffError(w, http.StatusServiceUnavailable, pe.Code, pe.Msg, nil)
			return
		}
		writeDiffError(w, http.StatusServiceUnavailable, "diff_unavailable", err.Error(), nil)
		return
	}
	defer store.Close()

	var rows []oracle2.DiffEntityRow
	var total int
	if hasID {
		row, err := store.EntityByID(kind, canonicalID)
		if err != nil {
			writeDiffError(w, http.StatusInternalServerError, "diff_unavailable", "the attached diff artifact could not be read.", nil)
			return
		}
		rows = []oracle2.DiffEntityRow{}
		page = 1
		if row != nil && (verdict == "all" || row.Verdict == verdict) {
			rows = append(rows, *row)
			total = 1
		}
	} else {
		queryPage := page
		if platform.PageOffsetOverflows(page, pageSize) {
			queryPage = 1
		}
		rows, total, err = store.Entities(kind, verdict, queryPage, pageSize)
		if err != nil {
			writeDiffError(w, http.StatusInternalServerError, "diff_unavailable", "the attached diff artifact could not be read.", nil)
			return
		}
		lastPage := (total + pageSize - 1) / pageSize
		if lastPage < 1 {
			lastPage = 1
		}
		if page > lastPage {
			writeDiffError(w, http.StatusNotFound, "page_not_found",
				"Requested page beyond the last page of diff rows.",
				map[string]any{"page": page, "last_page": lastPage, "total": total})
			return
		}
		if rows == nil {
			rows = []oracle2.DiffEntityRow{}
		}
	}
	writeJSON(w, http.StatusOK, diffKindRowsResponse{
		Policy:   data.Policy,
		Diff:     diffObjectFrom(data),
		Kind:     kind,
		Verdict:  verdict,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
		Rows:     rows,
	})
}
