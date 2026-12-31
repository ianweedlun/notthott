package diff

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ianweedlun/notthott/head/internal/render"
	_ "modernc.org/sqlite"
)

const (
	buildDiffDefaultA  = "/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"
	buildDiffDefaultB  = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	buildDiffPageSize  = 50
	buildDiffModCap    = 25
	buildDiffJSONIDCap = 1000
	buildDiffTruncLen  = 60
)

var buildDiffCuratedTables = []string{
	"Spell", "SpellEffect", "Item", "ItemSparse", "ItemSet", "Map", "AreaTable", "ChrRaces", "Mount",
}

var buildDiffLabelCols = []string{
	"Name_lang", "Display_lang", "MapName_lang", "AreaName_lang", "NameSubtext_lang",
}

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
	// AllModifiedRows holds every modified row with ALL changed fields (uncapped),
	// for the opt-in directional rule view. Existing HTML/JSON projections read
	// ModifiedRows (capped at buildDiffModCap rows and 4 changes per row).
	AllModifiedRows []buildDiffModifiedRow
	rowDiscs        map[int64]buildRowDisc
}

// buildRowDisc carries row discriminator columns for SpellEffect / SpellMisc
// rows, captured during the one cold comparison so opt-in directional requests
// need no per-request SQLite open or SQL queries.
type buildRowDisc struct {
	SpellID    int64
	Effect     int64
	EffectAura int64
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
	spellNames        map[int64]string
}

type buildDiffCacheEntry struct {
	mu  sync.Mutex
	key string
	res *buildDiffResult
}

var buildDiffCache buildDiffCacheEntry

func buildDiffResetCache() {
	buildDiffCache.mu.Lock()
	defer buildDiffCache.mu.Unlock()
	buildDiffCache.key = ""
	buildDiffCache.res = nil
}

func buildDiffResolvePaths() (string, string) {
	a := strings.TrimSpace(os.Getenv("NOTTHOTT_BUILD_DIFF_A"))
	if a == "" {
		a = buildDiffDefaultA
	}
	b := strings.TrimSpace(os.Getenv("NOTTHOTT_BUILD_DIFF_B"))
	if b == "" {
		b = buildDiffDefaultB
	}
	return a, b
}

// normalizeDBValue returns a canonical comparison string so numerically equal
// SQLite integer/float values and []byte/string text compare equal.
func normalizeDBValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "\x00NULL"
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case float64:
		return buildDiffFormatFloat(x, false)
	case float32:
		return buildDiffFormatFloat(float64(x), false)
	case bool:
		if x {
			return "1"
		}
		return "0"
	case []byte:
		return string(x)
	case string:
		return x
	case time.Time:
		return x.UTC().Format(time.RFC3339Nano)
	default:
		return fmt.Sprintf("%v", x)
	}
}

func buildDiffFormatFloat(f float64, keepDotZero bool) string {
	if math.IsNaN(f) {
		return "NaN"
	}
	if math.IsInf(f, 0) {
		if f > 0 {
			return "+Inf"
		}
		return "-Inf"
	}
	if f == 0 {
		if keepDotZero {
			return "0.0"
		}
		return "0"
	}
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if keepDotZero && !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}

// buildDiffDisplayVal formats a raw SQLite value for human/JSON display.
func buildDiffDisplayVal(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		if utf8.Valid(x) {
			return string(x)
		}
		return "\x00BLOB"
	case float64:
		return buildDiffFormatFloat(x, true)
	case string:
		return x
	default:
		return normalizeDBValue(v)
	}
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

func buildDiffID(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		if x == math.Trunc(x) {
			return int64(x), true
		}
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		return n, err == nil
	}
	return 0, false
}

func buildDiffBuildLabel(path string, meta map[string]string) string {
	if v := strings.TrimSpace(meta["build_version"]); v != "" {
		return v
	}
	base := strings.TrimSuffix(filepath.Base(path), ".sqlite")
	base = strings.TrimPrefix(base, "wowf-")
	return base
}

// buildDiffBuildNum parses the numeric segment of a dotted build version (the
// last dot-separated integer, e.g. 71619 from 1.60.1.71619) for from/to order.
func buildDiffBuildNum(label string) int64 {
	parts := strings.Split(label, ".")
	for i := len(parts) - 1; i >= 0; i-- {
		if n, err := strconv.ParseInt(parts[i], 10, 64); err == nil {
			return n
		}
	}
	return 0
}

func buildDiffFileSHA(path string) (string, int64, int64, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", 0, 0, err
	}
	if st.IsDir() {
		return "", 0, 0, fmt.Errorf("not a file")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", 0, 0, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", 0, 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), st.Size(), st.ModTime().UnixNano(), nil
}

func buildDiffOpenRO(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func buildDiffMetaMap(db *sql.DB) map[string]string {
	out := map[string]string{}
	rows, err := db.Query(`SELECT key, value FROM _meta`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			out[k] = v
		}
	}
	return out
}

func buildDiffQuoteIdent(table string) string {
	return `"` + strings.ReplaceAll(table, `"`, `""`) + `"`
}

func buildDiffColumns(db *sql.DB, table string) ([]string, bool) {
	rows, err := db.Query(`PRAGMA table_info(` + buildDiffQuoteIdent(table) + `)`)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	var cols []string
	hasID := false
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, false
		}
		cols = append(cols, name)
		if name == "ID" && strings.Contains(strings.ToUpper(ctype), "INT") && pk >= 1 {
			hasID = true
		}
	}
	return cols, hasID && len(cols) > 0
}

func buildDiffTableNames(db *sql.DB) ([]string, error) {
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func buildDiffSameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func buildDiffPickLabelCol(cols []string) string {
	for _, want := range buildDiffLabelCols {
		for _, c := range cols {
			if c == want {
				return c
			}
		}
	}
	return ""
}

func buildDiffCellLabel(row []any, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	s := buildDiffDisplayVal(row[idx])
	if s == "\x00BLOB" || s == "NULL" {
		return ""
	}
	return buildDiffTrunc(strings.TrimSpace(s), 80)
}

func buildDiffCompareTable(dbA, dbB *sql.DB, table string, cols []string) (*buildDiffTableDetail, error) {
	colIdx := make(map[string]int, len(cols))
	idIdx := -1
	for i, c := range cols {
		colIdx[c] = i
		if c == "ID" {
			idIdx = i
		}
	}
	labelIdx := -1
	if lc := buildDiffPickLabelCol(cols); lc != "" {
		labelIdx = colIdx[lc]
	}
	lcName := ""
	if labelIdx >= 0 {
		lcName = cols[labelIdx]
	}

	// Curated constant identifier only (never user input).
	query := `SELECT * FROM ` + buildDiffQuoteIdent(table)
	rowsB, err := dbB.Query(query)
	if err != nil {
		return nil, err
	}
	bMap := make(map[int64][]any)
	bCols, _ := rowsB.Columns()
	for rowsB.Next() {
		vals := make([]any, len(bCols))
		ptrs := make([]any, len(bCols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rowsB.Scan(ptrs...); err != nil {
			rowsB.Close()
			return nil, err
		}
		id, ok := buildDiffID(vals[idIdx])
		if ok {
			bMap[id] = vals
		}
	}
	if err := rowsB.Err(); err != nil {
		rowsB.Close()
		return nil, err
	}
	rowsB.Close()

	d := &buildDiffTableDetail{
		AddedIDs:      []int64{},
		RemovedIDs:    []int64{},
		ModifiedRows:  []buildDiffModifiedRow{},
		AddedLabels:   map[int64]string{},
		RemovedLabels: map[int64]string{},
		LabelCol:      lcName,
	}
	var countB int64
	if err := dbB.QueryRow(`SELECT count(*) FROM ` + buildDiffQuoteIdent(table)).Scan(&countB); err != nil {
		return nil, err
	}
	d.Summary.RowsB = countB

	rowsA, err := dbA.Query(query)
	if err != nil {
		return nil, err
	}
	defer rowsA.Close()
	aIDs := make(map[int64]struct{})
	for rowsA.Next() {
		vals := make([]any, len(bCols))
		ptrs := make([]any, len(bCols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rowsA.Scan(ptrs...); err != nil {
			return nil, err
		}
		id, ok := buildDiffID(vals[idIdx])
		if !ok {
			continue
		}
		bRow, inB := bMap[id]
		if !inB {
			d.RemovedIDs = append(d.RemovedIDs, id)
			d.RemovedLabels[id] = buildDiffCellLabel(vals, labelIdx)
			continue
		}
		aIDs[id] = struct{}{}
		var changes []buildDiffFieldChange
		for c := 0; c < len(cols); c++ {
			if c == idIdx {
				continue
			}
			if normalizeDBValue(vals[c]) != normalizeDBValue(bRow[c]) {
				changes = append(changes, buildDiffFieldChange{
					Field: cols[c],
					From:  buildDiffDisplayVal(vals[c]),
					To:    buildDiffDisplayVal(bRow[c]),
				})
			}
		}
		if len(changes) > 0 {
			d.AllModifiedRows = append(d.AllModifiedRows, buildDiffModifiedRow{
				ID:      id,
				Label:   buildDiffCellLabel(vals, labelIdx),
				Changes: append([]buildDiffFieldChange(nil), changes...),
			})
			if d.rowDiscs == nil {
				d.rowDiscs = map[int64]buildRowDisc{}
			}
			var rd buildRowDisc
			if ix, ok := colIdx["SpellID"]; ok && ix < len(vals) {
				rd.SpellID, _ = buildDiffID(vals[ix])
			}
			if ix, ok := colIdx["Effect"]; ok && ix < len(vals) {
				rd.Effect, _ = buildDiffID(vals[ix])
			}
			if ix, ok := colIdx["EffectAura"]; ok && ix < len(vals) {
				rd.EffectAura, _ = buildDiffID(vals[ix])
			}
			d.rowDiscs[id] = rd
			if len(changes) > 4 {
				changes = changes[:4]
			}
			d.ModifiedRows = append(d.ModifiedRows, buildDiffModifiedRow{
				ID:      id,
				Label:   buildDiffCellLabel(vals, labelIdx),
				Changes: changes,
			})
		}
	}
	if err := rowsA.Err(); err != nil {
		return nil, err
	}
	if err := dbA.QueryRow(`SELECT count(*) FROM ` + buildDiffQuoteIdent(table)).Scan(&d.Summary.RowsA); err != nil {
		return nil, err
	}

	for id, bRow := range bMap {
		if _, ok := aIDs[id]; !ok {
			d.AddedIDs = append(d.AddedIDs, id)
			d.AddedLabels[id] = buildDiffCellLabel(bRow, labelIdx)
		}
	}

	sort.Slice(d.AddedIDs, func(i, j int) bool { return d.AddedIDs[i] < d.AddedIDs[j] })
	sort.Slice(d.RemovedIDs, func(i, j int) bool { return d.RemovedIDs[i] < d.RemovedIDs[j] })
	sort.Slice(d.ModifiedRows, func(i, j int) bool { return d.ModifiedRows[i].ID < d.ModifiedRows[j].ID })

	d.Summary.Added = len(d.AddedIDs)
	d.Summary.Removed = len(d.RemovedIDs)
	d.Summary.Modified = len(d.ModifiedRows)
	if len(d.ModifiedRows) > buildDiffModCap {
		d.ModifiedRows = d.ModifiedRows[:buildDiffModCap]
	}
	d.Summary.NetDelta = d.Summary.RowsB - d.Summary.RowsA
	return d, nil
}

func buildDiffCompute(pathA, pathB string) *buildDiffResult {
	start := time.Now()
	absA, errA := filepath.Abs(pathA)
	absB, errB := filepath.Abs(pathB)
	stA, errSA := os.Stat(pathA)
	stB, errSB := os.Stat(pathB)
	if errA != nil || errB != nil || errSA != nil || errSB != nil || stA.IsDir() || stB.IsDir() {
		return &buildDiffResult{Available: false, Reason: "build snapshot file(s) not present on server"}
	}
	cacheKey := fmt.Sprintf("%s|%d|%d|%s|%d|%d", absA, stA.Size(), stA.ModTime().UnixNano(), absB, stB.Size(), stB.ModTime().UnixNano())

	// Hold the cache mutex across cold compute so concurrent cold requests single-flight
	// (only one goroutine scans the 1,156 tables; waiters reuse the cached result).
	buildDiffCache.mu.Lock()
	defer buildDiffCache.mu.Unlock()
	if buildDiffCache.res != nil && buildDiffCache.key == cacheKey {
		return buildDiffCache.res
	}

	// Cache miss: hash both snapshot files ONCE per cached computation and diff.
	shaA, _, _, errA := buildDiffFileSHA(absA)
	shaB, _, _, errB := buildDiffFileSHA(absB)
	if errA != nil || errB != nil {
		return &buildDiffResult{Available: false, Reason: "build snapshot file(s) could not be read"}
	}
	res := buildDiffComputeFresh(absA, absB, shaA, shaB, start)
	if res.Available {
		buildDiffCache.key = cacheKey
		buildDiffCache.res = res
	}
	return res
}

func buildDiffComputeFresh(absA, absB, shaA, shaB string, start time.Time) *buildDiffResult {
	res := &buildDiffResult{Details: map[string]*buildDiffTableDetail{}, BuildKeys: map[string]string{}, Tables: []buildDiffTableSummary{}, SkippedTables: []buildDiffSkippedTable{}, SnapshotASHA256: shaA, SnapshotBSHA256: shaB}
	dbA, err := buildDiffOpenRO(absA)
	if err != nil {
		res.Reason = "build snapshot file(s) not present on server"
		return res
	}
	defer dbA.Close()
	dbB, err := buildDiffOpenRO(absB)
	if err != nil {
		res.Reason = "build snapshot file(s) not present on server"
		return res
	}
	defer dbB.Close()

	metaA := buildDiffMetaMap(dbA)
	metaB := buildDiffMetaMap(dbB)
	sideA := buildDiffSideMeta{Build: buildDiffBuildLabel(absA, metaA), Path: filepath.Base(absA), SHA256: shaA, BuildKey: metaA["build_key"]}
	sideB := buildDiffSideMeta{Build: buildDiffBuildLabel(absB, metaB), Path: filepath.Base(absB), SHA256: shaB, BuildKey: metaB["build_key"]}
	// Ensure from -> to runs older build to newer build by numeric build number.
	if buildDiffBuildNum(sideA.Build) > buildDiffBuildNum(sideB.Build) {
		sideA, sideB = sideB, sideA
	}
	res.From, res.To = sideA, sideB
	if sideA.BuildKey != "" {
		res.BuildKeys["from"] = sideA.BuildKey
	}
	if sideB.BuildKey != "" {
		res.BuildKeys["to"] = sideB.BuildKey
	}
	namesA, errA := buildDiffTableNames(dbA)
	namesB, errB := buildDiffTableNames(dbB)
	if errA != nil || errB != nil {
		res.Reason = "build snapshot metadata could not be read"
		return res
	}
	res.TotalClientTables = len(namesA)
	inB := make(map[string]bool, len(namesB))
	for _, n := range namesB {
		inB[n] = true
	}
	// namesA is already sorted ascending from SQL ORDER BY name; intersect preserves order.
	common := make([]string, 0, len(namesA))
	for _, t := range namesA {
		if inB[t] {
			common = append(common, t)
		}
	}

	for _, t := range common {
		colsA, okA := buildDiffColumns(dbA, t)
		colsB, okB := buildDiffColumns(dbB, t)
		var skipReason string
		switch {
		case !okA || !okB:
			skipReason = "no integer ID primary key"
		case !buildDiffSameStrings(colsA, colsB):
			skipReason = "column list differs between builds"
		default:
			det, err := buildDiffCompareTable(dbA, dbB, t, colsA)
			if err != nil {
				skipReason = "read error during comparison"
			} else {
				det.Summary.Name = t
				res.Details[t] = det
				res.Tables = append(res.Tables, det.Summary)
				if det.Summary.Added+det.Summary.Removed+det.Summary.Modified > 0 {
					res.TablesChanged++
				} else {
					res.TablesUnchanged++
				}
			}
		}
		if skipReason != "" {
			res.SkippedTables = append(res.SkippedTables, buildDiffSkippedTable{Name: t, Reason: skipReason})
			res.SkippedNotes = append(res.SkippedNotes, t+" ("+skipReason+")")
		}
	}
	sort.Slice(res.Tables, func(i, j int) bool { return res.Tables[i].Name < res.Tables[j].Name })
	// SpellName labels for the opt-in directional rule view, loaded once per cold
	// compute and stored on the existing loader result (no separate cache).
	res.spellNames = map[int64]string{}
	if nameRows, err := dbB.Query(`SELECT ID, Name_lang FROM SpellName`); err == nil {
		for nameRows.Next() {
			var id int64
			var name string
			if nameRows.Scan(&id, &name) == nil {
				res.spellNames[id] = name
			}
		}
		nameRows.Close()
	}
	res.ComputeMS = time.Since(start).Milliseconds()
	res.Available = true
	return res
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

	pathA, pathB := buildDiffResolvePaths()
	res := buildDiffCompute(pathA, pathB)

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
		d, ok := res.Details[tableParam]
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
		res.From.Path, res.From.SHA256[:12], res.To.Path, res.To.SHA256[:12],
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
			aid := detail.AddedIDs
			if len(aid) > idCap {
				aid = aid[:idCap]
			}
			rid := detail.RemovedIDs
			if len(rid) > idCap {
				rid = rid[:idCap]
			}
			mods := detail.ModifiedRows
			if len(mods) > buildDiffModCap {
				mods = mods[:buildDiffModCap]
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
		ids, start, end := buildDiffPageSlice(detail.AddedIDs, page, buildDiffPageSize)
		vm.AddedCaption = buildDiffRangeCaption(start, end, len(detail.AddedIDs), "added")
		for _, id := range ids {
			lbl := detail.AddedLabels[id]
			text := fmt.Sprintf("%s ID %d", detail.Summary.Name, id)
			if lbl != "" {
				text += " — " + lbl
			}
			vm.AddedRows = append(vm.AddedRows, buildDiffPageRow{ID: id, Label: lbl, Text: text})
		}
		rids, rstart, rend := buildDiffPageSlice(detail.RemovedIDs, page, buildDiffPageSize)
		vm.RemovedCaption = buildDiffRangeCaption(rstart, rend, len(detail.RemovedIDs), "removed")
		for _, id := range rids {
			lbl := detail.RemovedLabels[id]
			text := fmt.Sprintf("%s ID %d", detail.Summary.Name, id)
			if lbl != "" {
				text += " — " + lbl
			}
			vm.RemovedRows = append(vm.RemovedRows, buildDiffPageRow{ID: id, Label: lbl, Text: text})
		}
		mods := detail.ModifiedRows
		if len(mods) > buildDiffModCap {
			mods = mods[:buildDiffModCap]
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
		lastAddedPage := (len(detail.AddedIDs) + buildDiffPageSize - 1) / buildDiffPageSize
		if page < lastAddedPage {
			vm.AddedNextHref = buildDiffPageHref(detail.Summary.Name, page+1)
		}
		if page > 1 && page <= lastAddedPage {
			vm.AddedPrevHref = buildDiffPageHref(detail.Summary.Name, page-1)
		}
		lastRemovedPage := (len(detail.RemovedIDs) + buildDiffPageSize - 1) / buildDiffPageSize
		addedOutOfRange := len(detail.AddedIDs) > 0 && page > lastAddedPage
		removedOutOfRange := len(detail.RemovedIDs) > 0 && page > lastRemovedPage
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
