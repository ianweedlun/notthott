package diff

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ianweedlun/notthott/head/internal/pgsidecarbuilddiff"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	buildDiffPageSize  = 50
	buildDiffModCap    = 25
	buildDiffJSONIDCap = 1000
	buildDiffTruncLen  = 60
)

// buildDiffOriginKey is the fixed PG sidecar origin for the compared build pair.
const buildDiffOriginKey = pgsidecarbuilddiff.OriginKey

type buildDiffTableSummary struct {
	Name     string `json:"name"`
	RowsA    int64  `json:"rows_a"`
	RowsB    int64  `json:"rows_b"`
	NetDelta int64  `json:"net_delta"`
	Added    int    `json:"added"`
	Removed  int    `json:"removed"`
	Modified int    `json:"modified"`
}

type buildDiffSkippedTable struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type buildDiffFieldChange struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

type buildDiffModifiedRow struct {
	ID      int64                  `json:"id"`
	Label   string                 `json:"label,omitempty"`
	Changes []buildDiffFieldChange `json:"changes"`
}

type buildDiffTableDetail struct {
	Summary       buildDiffTableSummary
	AddedIDs      []int64
	RemovedIDs    []int64
	AddedLabels   map[int64]string
	RemovedLabels map[int64]string
	ModifiedRows  []buildDiffModifiedRow
	LabelCol      string
}

type buildDiffSideMeta struct {
	Build    string `json:"build"`
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
	BuildKey string `json:"build_key,omitempty"`
}

type buildDiffResult struct {
	Available         bool
	Reason            string
	From              buildDiffSideMeta
	To                buildDiffSideMeta
	SnapshotASHA256   string
	SnapshotBSHA256   string
	BuildKeys         map[string]string
	TotalClientTables int
	TablesChanged     int
	TablesUnchanged   int
	ComputeMS         int64
	Tables            []buildDiffTableSummary
	Details           map[string]*buildDiffTableDetail
	SkippedNotes      []string
	SkippedTables     []buildDiffSkippedTable
}

func buildDiffTrunc(s string, maxRunes int) string {
	if s == "\x00BLOB" {
		return "blob changed"
	}
	if !utf8.ValidString(s) {
		return "blob changed"
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}

// buildPairNum parses the numeric segment of a dotted build version (the
// last dot-separated integer, e.g. 71619 from 1.60.1.71619) for from/to order.
func buildPairNum(label string) int64 {
	parts := strings.Split(label, ".")
	for i := len(parts) - 1; i >= 0; i-- {
		if n, err := strconv.ParseInt(parts[i], 10, 64); err == nil {
			return n
		}
	}
	return 0
}

func buildDiffUnavailable() *buildDiffResult {
	return &buildDiffResult{Available: false, Reason: "build snapshot file(s) not present on server"}
}

// loadBuildDiffSummaryFromPG loads the build-pair summary from the preloaded
// PG pg_build_diff_* sidecars (one meta row, all table summaries, skipped
// tables). It fails closed to the legacy honest-unavailable result on a nil
// pool, a missing meta row, or any database error.
func loadBuildDiffSummaryFromPG(ctx context.Context, pool *pgxpool.Pool) *buildDiffResult {
	if pool == nil {
		return buildDiffUnavailable()
	}
	var buildA, buildB, fileA, fileB, shaA, shaB, keyA, keyB string
	var total, changed, unchanged int
	var computeMS int64
	err := pool.QueryRow(ctx, `SELECT build_a, build_b, file_name_a, file_name_b, sha256_a, sha256_b, build_key_a, build_key_b, total_client_tables, tables_changed, tables_unchanged, compute_ms FROM public.pg_build_diff_meta WHERE origin_key = $1 LIMIT 1`, buildDiffOriginKey).Scan(
		&buildA, &buildB, &fileA, &fileB, &shaA, &shaB, &keyA, &keyB, &total, &changed, &unchanged, &computeMS)
	if err != nil {
		return buildDiffUnavailable()
	}
	from := buildDiffSideMeta{Build: buildA, Path: fileA, SHA256: shaA, BuildKey: keyA}
	to := buildDiffSideMeta{Build: buildB, Path: fileB, SHA256: shaB, BuildKey: keyB}
	snapA, snapB := shaA, shaB
	if buildPairNum(buildA) > buildPairNum(buildB) {
		from, to = to, from
		snapA, snapB = snapB, snapA
	}
	res := &buildDiffResult{
		Available: true, From: from, To: to,
		SnapshotASHA256: snapA, SnapshotBSHA256: snapB,
		BuildKeys:         map[string]string{},
		TotalClientTables: total, TablesChanged: changed, TablesUnchanged: unchanged,
		ComputeMS: computeMS,
		Tables:    []buildDiffTableSummary{}, Details: map[string]*buildDiffTableDetail{},
		SkippedTables: []buildDiffSkippedTable{},
	}
	if from.BuildKey != "" {
		res.BuildKeys["from"] = from.BuildKey
	}
	if to.BuildKey != "" {
		res.BuildKeys["to"] = to.BuildKey
	}
	rows, err := pool.Query(ctx, `SELECT name, rows_a, rows_b, net_delta, added, removed, modified FROM public.pg_build_diff_tables WHERE origin_key = $1 ORDER BY name COLLATE "C" ASC`, buildDiffOriginKey)
	if err != nil {
		return buildDiffUnavailable()
	}
	for rows.Next() {
		var s buildDiffTableSummary
		if err := rows.Scan(&s.Name, &s.RowsA, &s.RowsB, &s.NetDelta, &s.Added, &s.Removed, &s.Modified); err != nil {
			rows.Close()
			return buildDiffUnavailable()
		}
		res.Tables = append(res.Tables, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return buildDiffUnavailable()
	}
	rows.Close()
	skippedRows, err := pool.Query(ctx, `SELECT name, reason FROM public.pg_build_diff_skipped WHERE origin_key = $1 ORDER BY name COLLATE "C" ASC`, buildDiffOriginKey)
	if err != nil {
		return buildDiffUnavailable()
	}
	for skippedRows.Next() {
		var s buildDiffSkippedTable
		if err := skippedRows.Scan(&s.Name, &s.Reason); err != nil {
			skippedRows.Close()
			return buildDiffUnavailable()
		}
		res.SkippedTables = append(res.SkippedTables, s)
		res.SkippedNotes = append(res.SkippedNotes, s.Name+" ("+s.Reason+")")
	}
	if err := skippedRows.Err(); err != nil {
		skippedRows.Close()
		return buildDiffUnavailable()
	}
	skippedRows.Close()
	return res
}

// loadBuildDiffTableSummaryRow loads one table's summary row by primary key.
// The detail's LabelCol comes from the sidecar label_col column; the
// summary struct itself carries exactly the seven legacy JSON fields.
func loadBuildDiffTableSummaryRow(ctx context.Context, pool *pgxpool.Pool, table string) (*buildDiffTableDetail, bool) {
	if pool == nil {
		return nil, false
	}
	d := &buildDiffTableDetail{
		AddedIDs: []int64{}, RemovedIDs: []int64{},
		AddedLabels: map[int64]string{}, RemovedLabels: map[int64]string{},
		ModifiedRows: []buildDiffModifiedRow{},
	}
	var labelCol string
	err := pool.QueryRow(ctx, `SELECT name, rows_a, rows_b, net_delta, added, removed, modified, label_col FROM public.pg_build_diff_tables WHERE origin_key = $1 AND name = $2`, buildDiffOriginKey, table).Scan(
		&d.Summary.Name, &d.Summary.RowsA, &d.Summary.RowsB, &d.Summary.NetDelta, &d.Summary.Added, &d.Summary.Removed, &d.Summary.Modified, &labelCol)
	if err != nil {
		return nil, false
	}
	d.LabelCol = labelCol
	return d, true
}

func loadBuildDiffIDList(ctx context.Context, pool *pgxpool.Pool, sidecarTable, table string, limit int) ([]int64, error) {
	ids := make([]int64, 0)
	rows, err := pool.Query(ctx, `SELECT id FROM `+sidecarTable+` WHERE origin_key = $1 AND table_name = $2 ORDER BY id LIMIT $3`, buildDiffOriginKey, table, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// loadBuildDiffJSONDetail loads the capped JSON detail projections: added
// and removed IDs capped at buildDiffJSONIDCap and the display modified
// sample (first buildDiffModCap rows, first 4 changes per row).
func loadBuildDiffJSONDetail(ctx context.Context, pool *pgxpool.Pool, table string) ([]int64, []int64, []buildDiffModifiedRow, error) {
	aid, err := loadBuildDiffIDList(ctx, pool, "public.pg_build_diff_added", table, buildDiffJSONIDCap)
	if err != nil {
		return nil, nil, nil, err
	}
	rid, err := loadBuildDiffIDList(ctx, pool, "public.pg_build_diff_removed", table, buildDiffJSONIDCap)
	if err != nil {
		return nil, nil, nil, err
	}
	mods, err := loadBuildDiffModifiedDisplay(ctx, pool, table)
	if err != nil {
		return nil, nil, nil, err
	}
	return aid, rid, mods, nil
}

// loadBuildDiffModifiedDisplay loads the display modified sample for one
// table: first buildDiffModCap rows by row_id, changes capped to the first
// four per row (the legacy ModifiedRows cap rules).
func loadBuildDiffModifiedDisplay(ctx context.Context, pool *pgxpool.Pool, table string) ([]buildDiffModifiedRow, error) {
	mods := []buildDiffModifiedRow{}
	rows, err := pool.Query(ctx, `SELECT row_id, label, changes_json FROM public.pg_build_diff_modified WHERE origin_key = $1 AND table_name = $2 ORDER BY row_id LIMIT $3`, buildDiffOriginKey, table, buildDiffModCap)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var m buildDiffModifiedRow
		var changesJSON []byte
		if err := rows.Scan(&m.ID, &m.Label, &changesJSON); err != nil {
			return nil, err
		}
		if len(changesJSON) > 0 {
			if err := json.Unmarshal(changesJSON, &m.Changes); err != nil {
				return nil, err
			}
		}
		if len(m.Changes) > 4 {
			m.Changes = m.Changes[:4]
		}
		mods = append(mods, m)
	}
	return mods, rows.Err()
}

// loadBuildDiffPageRows loads one SQL-paged page of added/removed rows.
// sidecar is an internal constant ("added" or "removed"), never user input.
func loadBuildDiffPageRows(ctx context.Context, pool *pgxpool.Pool, sidecar, table string, limit, offset int) ([]buildDiffPageRow, error) {
	if limit <= 0 {
		return nil, nil
	}
	sidecarTable := "public.pg_build_diff_added"
	if sidecar == "removed" {
		sidecarTable = "public.pg_build_diff_removed"
	}
	out := []buildDiffPageRow{}
	rows, err := pool.Query(ctx, `SELECT id, label FROM `+sidecarTable+` WHERE origin_key = $1 AND table_name = $2 ORDER BY id LIMIT $3 OFFSET $4`, buildDiffOriginKey, table, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var lbl string
		if err := rows.Scan(&id, &lbl); err != nil {
			return nil, err
		}
		text := fmt.Sprintf("%s ID %d", table, id)
		if lbl != "" {
			text += " — " + lbl
		}
		out = append(out, buildDiffPageRow{ID: id, Label: lbl, Text: text})
	}
	return out, rows.Err()
}

// buildDiffPageBounds returns (startIdx, endIdx, start, end) for one page of
// a counted list, using the exact legacy buildDiffPageSlice arithmetic.
func buildDiffPageBounds(total, page, size int) (int, int, int, int) {
	if page < 1 {
		page = 1
	}
	startIdx := (page - 1) * size
	if startIdx > total {
		startIdx = total
	}
	endIdx := startIdx + size
	if endIdx > total {
		endIdx = total
	}
	return startIdx, endIdx, startIdx + 1, endIdx
}

type buildDiffOption struct {
	Value    string
	Label    string
	Selected bool
}

type buildDiffPageRow struct {
	ID    int64
	Label string
	Text  string
}

type buildDiffModRowView struct {
	ID      int64
	Label   string
	Changes []buildDiffFieldChange
}

type buildDiffVM struct {
	Meta              render.PageMeta
	Available         bool
	Reason            string
	FromBuild         string
	ToBuild           string
	ProvLine          string
	Tables            []buildDiffTableSummary
	TableOptions      []buildDiffOption
	SelectedTable     string
	IsDetail          bool
	Detail            *buildDiffTableDetail
	AddedRows         []buildDiffPageRow
	RemovedRows       []buildDiffPageRow
	AddedCaption      string
	RemovedCaption    string
	ModifiedCaption   string
	ModViews          []buildDiffModRowView
	AddedPrevHref     string
	AddedNextHref     string
	OutOfRangePage    bool
	Page1Href         string
	Page              int
	TotalClientTables int
	JSONHref          string
	ClearHref         string
	ShowUnchanged     bool
	ShowAllHref       string
	ComparedCount     int
	ChangedCount      int
	UnchangedCount    int
	SkippedCount      int
	SkippedTables     []buildDiffSkippedTable
	UnchangedTables   []buildDiffTableSummary
	SummaryCaption    string
	SummaryRangeLine  string
	SummaryOutOfRange bool
	SummaryPage1Href  string
	SummaryPrevHref   string
	SummaryNextHref   string
}

func buildDiffRangeCaption(start, end, total int, noun string) string {
	if total == 0 {
		return fmt.Sprintf("Showing 0 of 0 %s", noun)
	}
	if start > end {
		return fmt.Sprintf("Showing 0 of %d %s", total, noun)
	}
	if start == 1 && end == total {
		return fmt.Sprintf("Showing %d of %d %s", total, total, noun)
	}
	return fmt.Sprintf("Showing %d–%d of %d %s", start, end, total, noun)
}

func buildDiffPageSlice(ids []int64, page, size int) ([]int64, int, int) {
	if page < 1 {
		page = 1
	}
	total := len(ids)
	startIdx := (page - 1) * size
	if startIdx > total {
		startIdx = total
	}
	endIdx := startIdx + size
	if endIdx > total {
		endIdx = total
	}
	return ids[startIdx:endIdx], startIdx + 1, endIdx
}

func buildDiffPageHref(table string, page int) string {
	v := url.Values{}
	v.Set("mode", "build")
	v.Set("table", table)
	v.Set("page", strconv.Itoa(page))
	return "/diff?" + v.Encode()
}

func buildDiffSummaryPageHref(page int, showUnchanged bool) string {
	v := url.Values{}
	v.Set("mode", "build")
	v.Set("page", strconv.Itoa(page))
	if showUnchanged {
		v.Set("unchanged", "1")
	}
	return "/diff?" + v.Encode()
}

func handleBuildDiff(w http.ResponseWriter, r *http.Request) {
	wantJSON := r.URL.Query().Get("format") == "json"
	// Reject malformed raw queries (e.g. unescaped ';' that net/url drops silently).
	if _, err := url.ParseQuery(r.URL.RawQuery); err != nil {
		if wantJSON {
			writeBuildDiffJSONError(w, http.StatusBadRequest, "invalid query string")
			return
		}
		http.Error(w, "invalid query string", http.StatusBadRequest)
		return
	}
	q := r.URL.Query()
	if view := q.Get("view"); view != "" {
		if view != "directional" {
			if wantJSON {
				writeBuildDiffJSONError(w, http.StatusBadRequest, "view must be directional or omitted")
				return
			}
			http.Error(w, "view must be directional or omitted", http.StatusBadRequest)
			return
		}
		handleBuildDirectional(w, r)
		return
	}
	tableParam := q.Get("table")
	showUnchanged := q.Get("unchanged") == "1"
	page := 1
	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			if wantJSON {
				writeBuildDiffJSONError(w, http.StatusBadRequest, "page must be a positive whole number")
				return
			}
			http.Error(w, "page must be a positive whole number", http.StatusBadRequest)
			return
		}
		page = n
	}

	pool := platform.PoolFromContext(r.Context())
	res := loadBuildDiffSummaryFromPG(r.Context(), pool)

	if !res.Available {
		if wantJSON {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"mode":      "build",
				"available": false,
				"reason":    res.Reason,
			})
			return
		}
		meta := render.PageMeta{Title: "Build changelog"}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = BuildDiffPage(buildDiffVM{Meta: meta, Available: false, Reason: res.Reason}).Render(r.Context(), w)
		return
	}

	// Strict whitelist validation: table must match a compared table name.
	var detail *buildDiffTableDetail
	if tableParam != "" {
		d, ok := loadBuildDiffTableSummaryRow(r.Context(), pool, tableParam)
		if !ok {
			if wantJSON {
				writeBuildDiffJSONError(w, http.StatusBadRequest, "table is not one of the compared build-diff tables")
				return
			}
			http.Error(w, "table is not one of the compared build-diff tables", http.StatusBadRequest)
			return
		}
		detail = d
	}

	provLine := fmt.Sprintf("Snapshot files %s (sha256:%s…) → %s (sha256:%s…); build_key %s → %s.",
		res.From.Path, shortSHA12(res.From.SHA256), res.To.Path, shortSHA12(res.To.SHA256),
		dashIfEmpty(res.From.BuildKey), dashIfEmpty(res.To.BuildKey))

	meta := render.PageMeta{Title: "Build changelog", Build: res.To.Build}
	if wantJSON {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		base := map[string]any{
			"mode":                "build",
			"available":           true,
			"from":                res.From,
			"to":                  res.To,
			"snapshot_a_sha256":   res.SnapshotASHA256,
			"snapshot_b_sha256":   res.SnapshotBSHA256,
			"build_keys":          res.BuildKeys,
			"tables_compared":     len(res.Tables),
			"total_client_tables": res.TotalClientTables,
			"tables_changed":      res.TablesChanged,
			"tables_unchanged":    res.TablesUnchanged,
			"tables_skipped":      len(res.SkippedTables),
			"skipped_tables":      res.SkippedTables,
			"compute_ms":          res.ComputeMS,
		}
		if detail == nil {
			base["tables"] = res.Tables
		} else {
			const idCap = buildDiffJSONIDCap
			aid, rid, mods, err := loadBuildDiffJSONDetail(r.Context(), pool, detail.Summary.Name)
			if err != nil {
				writeBuildDiffJSONError(w, http.StatusInternalServerError, "build diff detail could not be read")
				return
			}
			jmods := make([]map[string]any, 0, len(mods))
			for _, m := range mods {
				chs := make([]buildDiffFieldChange, 0, len(m.Changes))
				for _, c := range m.Changes {
					chs = append(chs, buildDiffFieldChange{Field: c.Field, From: buildDiffTrunc(c.From, buildDiffTruncLen), To: buildDiffTrunc(c.To, buildDiffTruncLen)})
				}
				jmods = append(jmods, map[string]any{"id": m.ID, "label": m.Label, "changes": chs})
			}
			base["table"] = detail.Summary
			base["name"] = detail.Summary.Name
			base["rows_a"] = detail.Summary.RowsA
			base["rows_b"] = detail.Summary.RowsB
			base["net_delta"] = detail.Summary.NetDelta
			base["added"] = detail.Summary.Added
			base["removed"] = detail.Summary.Removed
			base["modified"] = detail.Summary.Modified
			base["added_ids"] = aid
			base["removed_ids"] = rid
			base["added_total"] = detail.Summary.Added
			base["removed_total"] = detail.Summary.Removed
			base["modified_total"] = detail.Summary.Modified
			base["modified_sample"] = jmods
			base["ids_cap"] = idCap
		}
		_ = enc.Encode(base)
		return
	}

	vm := buildDiffVM{
		Meta:              meta,
		Available:         true,
		FromBuild:         res.From.Build,
		ToBuild:           res.To.Build,
		ProvLine:          provLine,
		SelectedTable:     tableParam,
		IsDetail:          detail != nil,
		Detail:            detail,
		ClearHref:         "/diff?mode=build",
		JSONHref:          "/diff?mode=build&format=json",
		ShowAllHref:       "/diff?mode=build&unchanged=1",
		Page:              page,
		TotalClientTables: res.TotalClientTables,
		ShowUnchanged:     showUnchanged && detail == nil,
		ComparedCount:     len(res.Tables),
		ChangedCount:      res.TablesChanged,
		UnchangedCount:    res.TablesUnchanged,
		SkippedCount:      len(res.SkippedTables),
		SkippedTables:     res.SkippedTables,
	}
	// Table filter options: default/detail selects offer only tables with real changes;
	// the unchanged=1 browse view offers every comparable table.
	vm.TableOptions = append(vm.TableOptions, buildDiffOption{Value: "", Label: "All compared tables", Selected: tableParam == ""})
	for _, t := range res.Tables {
		if vm.ShowUnchanged || t.Added+t.Removed+t.Modified > 0 {
			vm.TableOptions = append(vm.TableOptions, buildDiffOption{Value: t.Name, Label: t.Name, Selected: tableParam == t.Name})
		}
	}
	if detail == nil {
		if vm.ShowUnchanged {
			total := len(res.Tables)
			startIdx := (page - 1) * buildDiffPageSize
			if startIdx > total {
				startIdx = total
			}
			endIdx := startIdx + buildDiffPageSize
			if endIdx > total {
				endIdx = total
			}
			vm.Tables = append([]buildDiffTableSummary{}, res.Tables[startIdx:endIdx]...)
			start, end := startIdx+1, endIdx
			vm.SummaryRangeLine = buildDiffRangeCaption(start, end, total, "comparable tables")
			vm.SummaryCaption = "All comparable tables (integer ID primary key, matching column lists), sorted by table name ascending."
			lastPage := (total + buildDiffPageSize - 1) / buildDiffPageSize
			if total == 0 {
				lastPage = 1
			}
			if page > 1 && page <= lastPage {
				vm.SummaryPrevHref = buildDiffSummaryPageHref(page-1, true)
			}
			if page < lastPage {
				vm.SummaryNextHref = buildDiffSummaryPageHref(page+1, true)
			}
			if page > lastPage {
				vm.SummaryOutOfRange = true
				vm.SummaryPage1Href = buildDiffSummaryPageHref(1, true)
			}
		} else {
			changed := make([]buildDiffTableSummary, 0, res.TablesChanged)
			for _, t := range res.Tables {
				if t.Added+t.Removed+t.Modified > 0 {
					changed = append(changed, t)
				} else {
					vm.UnchangedTables = append(vm.UnchangedTables, t)
				}
			}
			vm.Tables = changed
			vm.SummaryRangeLine = buildDiffRangeCaption(1, len(changed), len(changed), "changed tables")
			if len(changed) == 0 {
				vm.SummaryRangeLine = "0 tables have row or value changes"
			}
			vm.SummaryCaption = "Tables with row or value changes only (added + removed + modified > 0), sorted by table name ascending."
		}
	}
	if detail != nil {
		vm.JSONHref = "/diff?mode=build&table=" + url.QueryEscape(detail.Summary.Name) + "&format=json"
		totalAdded := detail.Summary.Added
		totalRemoved := detail.Summary.Removed
		aStartIdx, aEndIdx, aStart, aEnd := buildDiffPageBounds(totalAdded, page, buildDiffPageSize)
		vm.AddedCaption = buildDiffRangeCaption(aStart, aEnd, totalAdded, "added")
		addedRows, err := loadBuildDiffPageRows(r.Context(), pool, "added", detail.Summary.Name, aEndIdx-aStartIdx, aStartIdx)
		if err != nil {
			http.Error(w, "build diff detail could not be read", http.StatusInternalServerError)
			return
		}
		vm.AddedRows = addedRows
		rStartIdx, rEndIdx, rStart, rEnd := buildDiffPageBounds(totalRemoved, page, buildDiffPageSize)
		vm.RemovedCaption = buildDiffRangeCaption(rStart, rEnd, totalRemoved, "removed")
		removedRows, err := loadBuildDiffPageRows(r.Context(), pool, "removed", detail.Summary.Name, rEndIdx-rStartIdx, rStartIdx)
		if err != nil {
			http.Error(w, "build diff detail could not be read", http.StatusInternalServerError)
			return
		}
		vm.RemovedRows = removedRows
		mods, err := loadBuildDiffModifiedDisplay(r.Context(), pool, detail.Summary.Name)
		if err != nil {
			http.Error(w, "build diff detail could not be read", http.StatusInternalServerError)
			return
		}
		for _, m := range mods {
			chs := make([]buildDiffFieldChange, 0, len(m.Changes))
			for _, c := range m.Changes {
				chs = append(chs, buildDiffFieldChange{Field: c.Field, From: buildDiffTrunc(c.From, buildDiffTruncLen), To: buildDiffTrunc(c.To, buildDiffTruncLen)})
			}
			vm.ModViews = append(vm.ModViews, buildDiffModRowView{ID: m.ID, Label: m.Label, Changes: chs})
		}
		vm.ModifiedCaption = fmt.Sprintf("Showing %d of %d modified rows (first %d shown)", len(mods), detail.Summary.Modified, buildDiffModCap)
		// Pagination for added/removed lists (shared page param, capped cleanly).
		lastAddedPage := (totalAdded + buildDiffPageSize - 1) / buildDiffPageSize
		if page < lastAddedPage {
			vm.AddedNextHref = buildDiffPageHref(detail.Summary.Name, page+1)
		}
		if page > 1 && page <= lastAddedPage {
			vm.AddedPrevHref = buildDiffPageHref(detail.Summary.Name, page-1)
		}
		lastRemovedPage := (totalRemoved + buildDiffPageSize - 1) / buildDiffPageSize
		addedOutOfRange := totalAdded > 0 && page > lastAddedPage
		removedOutOfRange := totalRemoved > 0 && page > lastRemovedPage
		if addedOutOfRange || removedOutOfRange {
			vm.OutOfRangePage = true
			vm.Page1Href = buildDiffPageHref(detail.Summary.Name, 1)
		}
	}
	_ = buildDiffRenderBuild(w, r, http.StatusOK, vm)
}

func buildDiffRenderBuild(w http.ResponseWriter, r *http.Request, status int, vm buildDiffVM) error {
	ctx := r.Context()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	return BuildDiffPage(vm).Render(ctx, w)
}

func writeBuildDiffJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": strings.TrimSpace(msg)})
}
