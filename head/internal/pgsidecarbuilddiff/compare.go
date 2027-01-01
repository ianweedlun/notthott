package pgsidecarbuilddiff

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

var labelCols = []string{
	"Name_lang", "Display_lang", "MapName_lang", "AreaName_lang", "NameSubtext_lang",
}

// Skip reason strings (exact legacy strings).
const (
	skipNoIDPK     = "no integer ID primary key"
	skipColsDiffer = "column list differs between builds"
	skipReadError  = "read error during comparison"
)

func normalizeDBValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "\x00NULL"
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case float64:
		return formatFloat(x, false)
	case float32:
		return formatFloat(float64(x), false)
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

func formatFloat(f float64, keepDotZero bool) string {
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

func displayVal(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		if utf8.Valid(x) {
			return string(x)
		}
		return "\x00BLOB"
	case float64:
		return formatFloat(x, true)
	case string:
		return x
	default:
		return normalizeDBValue(v)
	}
}

func truncStr(s string, maxRunes int) string {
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

// BuildLabel returns the build label for a source file.
func BuildLabel(path string, meta map[string]string) string {
	if v := strings.TrimSpace(meta["build_version"]); v != "" {
		return v
	}
	base := strings.TrimSuffix(filepath.Base(path), ".sqlite")
	base = strings.TrimPrefix(base, "wowf-")
	return base
}

func buildLabel(path string, meta map[string]string) string { return BuildLabel(path, meta) }

// BuildNum parses the numeric segment of a dotted build version.
func BuildNum(label string) int64 {
	parts := strings.Split(label, ".")
	for i := len(parts) - 1; i >= 0; i-- {
		if n, err := strconv.ParseInt(parts[i], 10, 64); err == nil {
			return n
		}
	}
	return 0
}

// FileSHA computes the hex sha256 of a file by streaming io.Copy.
func FileSHA(path string) (string, int64, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", 0, err
	}
	if st.IsDir() {
		return "", 0, fmt.Errorf("not a file")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), st.Size(), nil
}

func fileSHA(path string) (string, error) {
	s, _, err := FileSHA(path)
	return s, err
}

func openSQLiteRO(path string) (*sql.DB, error) {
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

func metaMap(db *sql.DB) map[string]string {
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

func quoteIdent(table string) string {
	return `"` + strings.ReplaceAll(table, `"`, `""`) + `"`
}

func tableColumns(db *sql.DB, table string) ([]string, bool) {
	rows, err := db.Query(`PRAGMA table_info(` + quoteIdent(table) + `)`)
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

// columns is an alias kept for internal tests/readers.
func columns(db *sql.DB, table string) ([]string, bool) { return tableColumns(db, table) }

func tableNames(db *sql.DB) ([]string, error) {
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

func sameStrings(a, b []string) bool {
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

func pickLabelCol(cols []string) string {
	for _, want := range labelCols {
		for _, c := range cols {
			if c == want {
				return c
			}
		}
	}
	return ""
}

func cellLabel(row []any, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	s := displayVal(row[idx])
	if s == "\x00BLOB" || s == "NULL" {
		return ""
	}
	return truncStr(strings.TrimSpace(s), 80)
}

type rowDisc struct {
	spellID    int64
	effect     int64
	effectAura int64
}

func emptyTablePayload(name string) TablePayload {
	return TablePayload{
		Name:           name,
		SkipReason:     "",
		AddedList:      []AddedEntry{},
		RemovedList:    []AddedEntry{},
		ModifiedSample: []ModifiedSampleRow{},
		ModifiedAll:    []ModifiedAllRow{},
	}
}

func compareTable(dbA, dbB *sql.DB, table string, cols []string, spellNames map[int64]string) (TablePayload, error) {
	payload := emptyTablePayload(table)
	colIdx := map[string]int{}
	idIdx := -1
	for i, c := range cols {
		colIdx[c] = i
		if c == "ID" && idIdx < 0 {
			idIdx = i
		}
	}
	lcName := pickLabelCol(cols)
	labelIdx := -1
	if lcName != "" {
		labelIdx = colIdx[lcName]
	}
	payload.LabelCol = lcName
	isDirectionalTable := table == "SpellEffect" || table == "SpellMisc"

	query := `SELECT * FROM ` + quoteIdent(table)

	// Load B fully.
	bRows, err := dbB.Query(query)
	if err != nil {
		return payload, err
	}
	bCols, err := bRows.Columns()
	bRows.Close()
	if err != nil {
		return payload, err
	}
	// Re-query B (Columns closed rows above consumed cursor; redo properly).
	bMap := map[int64][]any{}
	{
		rowsB, err := dbB.Query(query)
		if err != nil {
			return payload, err
		}
		defer rowsB.Close()
		for rowsB.Next() {
			vals := make([]any, len(bCols))
			ptrs := make([]any, len(bCols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rowsB.Scan(ptrs...); err != nil {
				continue
			}
			id, ok := buildDiffID(vals[idIdx])
			if !ok {
				continue
			}
			cp := make([]any, len(vals))
			copy(cp, vals)
			bMap[id] = cp
		}
		if err := rowsB.Err(); err != nil {
			return payload, err
		}
	}

	var rowsBCount int64
	if err := dbB.QueryRow(`SELECT count(*) FROM ` + quoteIdent(table)).Scan(&rowsBCount); err != nil {
		return payload, err
	}
	payload.RowsB = rowsBCount

	aIDs := map[int64]struct{}{}
	var allModified []ModifiedAllRow
	var modifiedSampleAll []ModifiedSampleRow
	discs := map[int64]rowDisc{}

	rowsA, err := dbA.Query(query)
	if err != nil {
		return payload, err
	}
	defer rowsA.Close()
	for rowsA.Next() {
		vals := make([]any, len(bCols))
		ptrs := make([]any, len(bCols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rowsA.Scan(ptrs...); err != nil {
			continue
		}
		id, ok := buildDiffID(vals[idIdx])
		if !ok {
			continue
		}
		bRow, exists := bMap[id]
		if !exists {
			payload.RemovedList = append(payload.RemovedList, AddedEntry{ID: id, Label: cellLabel(vals, labelIdx)})
			continue
		}
		aIDs[id] = struct{}{}
		var changes []FieldChange
		for c := 0; c < len(cols); c++ {
			if c == idIdx {
				continue
			}
			if normalizeDBValue(vals[c]) != normalizeDBValue(bRow[c]) {
				changes = append(changes, FieldChange{
					Field: cols[c],
					From:  displayVal(vals[c]),
					To:    displayVal(bRow[c]),
				})
			}
		}
		if len(changes) > 0 {
			label := cellLabel(vals, labelIdx)
			// Directional discriminator captured from A row.
			var rd rowDisc
			if idx, ok := colIdx["SpellID"]; ok {
				if n, ok2 := buildDiffID(vals[idx]); ok2 {
					rd.spellID = n
				}
			}
			if idx, ok := colIdx["Effect"]; ok {
				if n, ok2 := buildDiffID(vals[idx]); ok2 {
					rd.effect = n
				}
			}
			if idx, ok := colIdx["EffectAura"]; ok {
				if n, ok2 := buildDiffID(vals[idx]); ok2 {
					rd.effectAura = n
				}
			}
			discs[id] = rd
			fullChanges := append([]FieldChange{}, changes...)
			if isDirectionalTable {
				allModified = append(allModified, ModifiedAllRow{
					RowID:      id,
					Label:      label,
					SpellID:    rd.spellID,
					Effect:     rd.effect,
					EffectAura: rd.effectAura,
					SpellName:  spellNames[rd.spellID],
					Changes:    fullChanges,
				})
			}
			capped := fullChanges
			if len(capped) > 4 {
				capped = capped[:4]
			}
			cappedCopy := append([]FieldChange{}, capped...)
			modifiedSampleAll = append(modifiedSampleAll, ModifiedSampleRow{
				RowID:   id,
				Label:   label,
				Changes: cappedCopy,
			})
		}
	}
	if err := rowsA.Err(); err != nil {
		return payload, err
	}

	var rowsACount int64
	if err := dbA.QueryRow(`SELECT count(*) FROM ` + quoteIdent(table)).Scan(&rowsACount); err != nil {
		return payload, err
	}
	payload.RowsA = rowsACount

	for id, bRow := range bMap {
		if _, ok := aIDs[id]; !ok {
			payload.AddedList = append(payload.AddedList, AddedEntry{ID: id, Label: cellLabel(bRow, labelIdx)})
		}
	}

	sort.Slice(payload.AddedList, func(i, j int) bool { return payload.AddedList[i].ID < payload.AddedList[j].ID })
	sort.Slice(payload.RemovedList, func(i, j int) bool { return payload.RemovedList[i].ID < payload.RemovedList[j].ID })
	sort.Slice(modifiedSampleAll, func(i, j int) bool { return modifiedSampleAll[i].RowID < modifiedSampleAll[j].RowID })
	sort.Slice(allModified, func(i, j int) bool { return allModified[i].RowID < allModified[j].RowID })

	payload.Added = len(payload.AddedList)
	payload.Removed = len(payload.RemovedList)
	payload.Modified = len(modifiedSampleAll)

	if len(modifiedSampleAll) > 25 {
		payload.ModifiedSample = modifiedSampleAll[:25]
	} else {
		payload.ModifiedSample = modifiedSampleAll
	}
	if isDirectionalTable {
		payload.ModifiedAll = allModified
	}
	if payload.ModifiedSample == nil {
		payload.ModifiedSample = []ModifiedSampleRow{}
	}
	if payload.ModifiedAll == nil {
		payload.ModifiedAll = []ModifiedAllRow{}
	}
	if payload.AddedList == nil {
		payload.AddedList = []AddedEntry{}
	}
	if payload.RemovedList == nil {
		payload.RemovedList = []AddedEntry{}
	}
	// Ensure every changes slice is non-nil.
	for i := range payload.ModifiedSample {
		if payload.ModifiedSample[i].Changes == nil {
			payload.ModifiedSample[i].Changes = []FieldChange{}
		}
	}
	for i := range payload.ModifiedAll {
		if payload.ModifiedAll[i].Changes == nil {
			payload.ModifiedAll[i].Changes = []FieldChange{}
		}
	}
	payload.NetDelta = payload.RowsB - payload.RowsA
	return payload, nil
}

func loadSpellNames(dbB *sql.DB) map[int64]string {
	out := map[int64]string{}
	rows, err := dbB.Query(`SELECT ID, Name_lang FROM SpellName`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err == nil {
			out[id] = name
		}
	}
	return out
}

// Compute runs the offline comparison of pathA (older) vs pathB (newer).
func Compute(pathA, pathB string) (Result, error) {
	start := time.Now()
	shaA, err := fileSHA(pathA)
	if err != nil {
		return Result{}, err
	}
	shaB, err := fileSHA(pathB)
	if err != nil {
		return Result{}, err
	}
	dbA, err := openSQLiteRO(pathA)
	if err != nil {
		return Result{}, err
	}
	defer dbA.Close()
	dbB, err := openSQLiteRO(pathB)
	if err != nil {
		return Result{}, err
	}
	defer dbB.Close()

	metaA := metaMap(dbA)
	metaB := metaMap(dbB)
	res := Result{
		BuildA:    buildLabel(pathA, metaA),
		BuildB:    buildLabel(pathB, metaB),
		FileNameA: filepath.Base(pathA),
		FileNameB: filepath.Base(pathB),
		SHA256A:   shaA,
		SHA256B:   shaB,
		BuildKeyA: metaA["build_key"],
		BuildKeyB: metaB["build_key"],
		Tables:    []TablePayload{},
	}
	namesA, err := tableNames(dbA)
	if err != nil {
		return Result{}, err
	}
	namesB, err := tableNames(dbB)
	if err != nil {
		return Result{}, err
	}
	res.TotalClientTables = len(namesA)
	inB := map[string]bool{}
	for _, n := range namesB {
		inB[n] = true
	}
	spellNames := loadSpellNames(dbB)

	for _, t := range namesA {
		if !inB[t] {
			continue
		}
		colsA, okA := tableColumns(dbA, t)
		colsB, okB := tableColumns(dbB, t)
		if !okA || !okB {
			p := emptyTablePayload(t)
			p.SkipReason = skipNoIDPK
			res.Tables = append(res.Tables, p)
			continue
		}
		if !sameStrings(colsA, colsB) {
			p := emptyTablePayload(t)
			p.SkipReason = skipColsDiffer
			res.Tables = append(res.Tables, p)
			continue
		}
		p, err := compareTable(dbA, dbB, t, colsA, spellNames)
		if err != nil {
			p2 := emptyTablePayload(t)
			p2.SkipReason = skipReadError
			res.Tables = append(res.Tables, p2)
			continue
		}
		if p.SkipReason == "" && (p.Added+p.Removed+p.Modified) > 0 {
			res.TablesChanged++
		} else if p.SkipReason == "" {
			res.TablesUnchanged++
		}
		res.Tables = append(res.Tables, p)
	}
	res.ComputeMS = time.Since(start).Milliseconds()
	return res, nil
}
