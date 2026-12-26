package diff

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	_ "modernc.org/sqlite"
)

type buildDiffFixtureRow struct {
	ID      int
	Name    string
	Power   int
	Val     any
	ValReal bool
}

func buildDiffExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("exec %s: %v", q, err)
	}
}

func buildDiffWriteSnapshot(t *testing.T, dir, filename, version, key string, spell []buildDiffFixtureRow) string {
	t.Helper()
	path := filepath.Join(dir, filename)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open fixture db: %v", err)
	}
	defer db.Close()
	buildDiffExec(t, db, `CREATE TABLE _meta (key TEXT, value TEXT)`)
	buildDiffExec(t, db, `INSERT INTO _meta (key, value) VALUES ('build_version', ?), ('build_key', ?)`, version, key)
	buildDiffExec(t, db, `CREATE TABLE Spell (ID INTEGER PRIMARY KEY, Name_lang TEXT, Power INT, Val)`)
	buildDiffExec(t, db, `CREATE TABLE ItemSparse (ID INTEGER PRIMARY KEY, Display_lang TEXT)`)
	buildDiffExec(t, db, `INSERT INTO ItemSparse (ID, Display_lang) VALUES (900, 'Same Item')`)
	for _, r := range spell {
		if r.ValReal {
			// Force REAL storage without REAL column affinity by casting.
			buildDiffExec(t, db, `INSERT INTO Spell (ID, Name_lang, Power, Val) VALUES (?, ?, ?, CAST(? AS REAL))`, r.ID, r.Name, r.Power, r.Val)
		} else {
			buildDiffExec(t, db, `INSERT INTO Spell (ID, Name_lang, Power, Val) VALUES (?, ?, ?, ?)`, r.ID, r.Name, r.Power, r.Val)
		}
	}
	return path
}

func buildDiffBaseFixture(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	rowsA := []buildDiffFixtureRow{
		{ID: 1, Name: "Unchanged", Power: 100, Val: int64(5)},
		{ID: 2, Name: "PowerMod", Power: 10, Val: int64(7)},
		{ID: 3, Name: "OnlyA", Power: 30, Val: int64(1)},
		{ID: 4, Name: "TypeMix", Power: 40, Val: int64(5)}, // int 5 in A vs REAL 5.0 in B -> equal
		{ID: 5, Name: "Alpha", Power: 50, Val: int64(7)},
	}
	rowsB := []buildDiffFixtureRow{
		{ID: 1, Name: "Unchanged", Power: 100, Val: float64(5), ValReal: true},
		{ID: 2, Name: "PowerMod", Power: 20, Val: int64(7)},
		{ID: 4, Name: "TypeMix", Power: 40, Val: float64(5), ValReal: true},
		{ID: 5, Name: "Beta", Power: 50, Val: int64(8)},
		{ID: 10, Name: "NewOne", Power: 11, Val: int64(1)},
		{ID: 11, Name: "NewTwo", Power: 12, Val: int64(1)},
	}
	pa := buildDiffWriteSnapshot(t, dir, "wowf-1.0.1.100.sqlite", "1.0.1.100", "key-a-100", rowsA)
	pb := buildDiffWriteSnapshot(t, dir, "wowf-1.0.1.200.sqlite", "1.0.1.200", "key-b-200", rowsB)
	return pa, pb
}

func buildDiffSetEnv(t *testing.T, pa, pb string) {
	t.Helper()
	t.Setenv("NOTTHOTT_BUILD_DIFF_A", pa)
	t.Setenv("NOTTHOTT_BUILD_DIFF_B", pb)
	buildDiffResetCache()
	t.Cleanup(buildDiffResetCache)
}

func buildDiffGet(t *testing.T, target string) (*httptest.ResponseRecorder, *goquery.Document) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	w := httptest.NewRecorder()
	handleDiff(w, req)
	var doc *goquery.Document
	if ct := w.Header().Get("Content-Type"); strings.Contains(ct, "text/html") {
		d, err := goquery.NewDocumentFromReader(strings.NewReader(w.Body.String()))
		if err != nil {
			t.Fatalf("parse html: %v", err)
		}
		doc = d
	}
	return w, doc
}

func TestBuildDiffNormalizeValue(t *testing.T) {
	if normalizeDBValue(int64(5)) != normalizeDBValue(float64(5)) {
		t.Fatalf("int64(5) and float64(5) must normalize equal: %q vs %q", normalizeDBValue(int64(5)), normalizeDBValue(float64(5)))
	}
	if normalizeDBValue([]byte("x")) != normalizeDBValue("x") {
		t.Fatalf("[]byte(x) and string(x) must normalize equal")
	}
	if normalizeDBValue(nil) == normalizeDBValue("") {
		t.Fatalf("nil and empty string must stay distinct")
	}
	if normalizeDBValue(int64(5)) != "5" || normalizeDBValue(float64(5)) != "5" {
		t.Fatalf("unexpected canonical numeric form")
	}
}

func TestBuildDiffSummaryCountsAndJSONParity(t *testing.T) {
	pa, pb := buildDiffBaseFixture(t)
	buildDiffSetEnv(t, pa, pb)

	w, doc := buildDiffGet(t, "/diff?mode=build")
	if w.Code != http.StatusOK {
		t.Fatalf("summary status = %d, body=%s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, "Build changelog") || !strings.Contains(body, "not Classic Era") {
		t.Fatalf("missing heading or distinction banner")
	}
	if !strings.Contains(body, `href="/diff?mode=build&amp;format=json"`) {
		t.Fatalf("missing Download JSON href")
	}
	if doc.Find("form.bfilters").Length() == 0 {
		t.Fatalf("missing bfilters form")
	}
	if doc.Find(`form.bfilters input[type=hidden][name=mode][value=build]`).Length() != 1 {
		t.Fatalf("missing hidden mode=build input")
	}
	// Facet select options: only changed tables (Spell), never zero-change ItemSparse.
	opts := map[string]bool{}
	doc.Find(`form.bfilters select[name=table] option`).Each(func(_ int, s *goquery.Selection) {
		opts[s.AttrOr("value", "")] = true
	})
	if !opts["Spell"] || opts["ItemSparse"] || !opts[""] {
		t.Fatalf("unexpected table facet options: %v", opts)
	}

	// Parse HTML summary rows by table name.
	htmlRows := map[string][]int64{}
	doc.Find("tbody tr").Each(func(_ int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if tds.Length() != 7 {
			return
		}
		name := strings.TrimSpace(tds.Eq(0).Text())
		var nums []int64
		for i := 1; i < 7; i++ {
			n, err := strconv.ParseInt(strings.TrimSpace(tds.Eq(i).Text()), 10, 64)
			if err != nil {
				t.Fatalf("bad numeric cell %q: %v", tds.Eq(i).Text(), err)
			}
			nums = append(nums, n)
		}
		htmlRows[name] = nums
	})
	sp, ok := htmlRows["Spell"]
	if !ok {
		t.Fatalf("no Spell summary row in HTML")
	}
	// Expected: rows_a 5 -> rows_b 6, net +1, added 2, removed 1, modified 2 (ID 4 int/float equal, ID 1 unchanged).
	if sp[0] != 5 || sp[1] != 6 || sp[2] != 1 || sp[3] != 2 || sp[4] != 1 || sp[5] != 2 {
		t.Fatalf("unexpected Spell summary counts: %v", sp)
	}
	if is := htmlRows["ItemSparse"]; is[3] != 0 || is[4] != 0 || is[5] != 0 {
		t.Fatalf("unchanged ItemSparse must have 0 added/removed/modified: %v", is)
	}

	// JSON parity + SHA-256 check.
	wj, _ := buildDiffGet(t, "/diff?mode=build&format=json")
	if wj.Code != http.StatusOK || !strings.Contains(wj.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("json status/ct = %d %s", wj.Code, wj.Header().Get("Content-Type"))
	}
	var payload struct {
		Mode              string `json:"mode"`
		TablesCompared    int    `json:"tables_compared"`
		TotalClientTables int    `json:"total_client_tables"`
		SnapshotASHA      string `json:"snapshot_a_sha256"`
		SnapshotBSHA      string `json:"snapshot_b_sha256"`
		From              struct {
			Build string `json:"build"`
			Path  string `json:"path"`
		} `json:"from"`
		To struct {
			Build string `json:"build"`
		} `json:"to"`
		Tables []buildDiffTableSummary `json:"tables"`
	}
	if err := json.Unmarshal(wj.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if payload.Mode != "build" || payload.TablesCompared != 2 || payload.From.Build != "1.0.1.100" || payload.To.Build != "1.0.1.200" {
		t.Fatalf("unexpected json meta: %+v", payload)
	}
	if strings.Contains(payload.From.Path, "/") {
		t.Fatalf("from.path must be basename only, got %q", payload.From.Path)
	}
	shaFile := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:])
	}
	if payload.SnapshotASHA != shaFile(pa) || payload.SnapshotBSHA != shaFile(pb) {
		t.Fatalf("snapshot sha256 mismatch")
	}
	jByName := map[string]buildDiffTableSummary{}
	for _, ts := range payload.Tables {
		jByName[ts.Name] = ts
		if ts.NetDelta != ts.RowsB-ts.RowsA || ts.NetDelta != int64(ts.Added-ts.Removed) {
			t.Fatalf("net delta consistency failed for %+v", ts)
		}
	}
	jsp := jByName["Spell"]
	if int64(jsp.RowsA) != sp[0] || int64(jsp.RowsB) != sp[1] || jsp.NetDelta != sp[2] ||
		int64(jsp.Added) != sp[3] || int64(jsp.Removed) != sp[4] || int64(jsp.Modified) != sp[5] {
		t.Fatalf("page vs JSON mismatch: html=%v json=%+v", sp, jsp)
	}
}

func TestBuildDiffDetailAndJSONSample(t *testing.T) {
	pa, pb := buildDiffBaseFixture(t)
	buildDiffSetEnv(t, pa, pb)

	w, doc := buildDiffGet(t, "/diff?mode=build&table=Spell&page=1")
	if w.Code != http.StatusOK {
		t.Fatalf("detail status = %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Raw client DB2 values from build snapshots (IDs keyed by client table ID). Not human-written buff/nerf notes; unchanged values are omitted from modified rows.") {
		t.Fatalf("missing raw-value honesty note")
	}
	if doc.Find(`form.bfilters input[name=page_size][value="50"]`).Length() != 1 {
		t.Fatalf("missing fixed page_size=50 field")
	}
	if doc.Find(`a[href="/diff?mode=build"]`).Length() == 0 {
		t.Fatalf("missing Clear filters link to /diff?mode=build")
	}

	wj, _ := buildDiffGet(t, "/diff?mode=build&table=Spell&format=json")
	var js struct {
		AddedIDs       []int64 `json:"added_ids"`
		RemovedIDs     []int64 `json:"removed_ids"`
		AddedTotal     int     `json:"added_total"`
		RemovedTotal   int     `json:"removed_total"`
		ModifiedTotal  int     `json:"modified_total"`
		ModifiedSample []struct {
			ID      int64 `json:"id"`
			Changes []struct {
				Field, From, To string
			} `json:"changes"`
		} `json:"modified_sample"`
	}
	if err := json.Unmarshal(wj.Body.Bytes(), &js); err != nil {
		t.Fatalf("detail json unmarshal: %v", err)
	}
	if js.AddedTotal != 2 || js.RemovedTotal != 1 || js.ModifiedTotal != 2 || len(js.AddedIDs) != 2 || len(js.RemovedIDs) != 1 || len(js.ModifiedSample) != 2 {
		t.Fatalf("unexpected detail json totals: %+v", js)
	}
	// Page captions must carry exact totals from JSON.
	if !strings.Contains(body, fmt.Sprintf("of %d added", js.AddedTotal)) ||
		!strings.Contains(body, fmt.Sprintf("of %d removed", js.RemovedTotal)) ||
		!strings.Contains(body, fmt.Sprintf("of %d modified rows", js.ModifiedTotal)) {
		t.Fatalf("HTML captions do not match JSON totals")
	}
	// Verify modified sample ID 2 Power change 10 -> 20 (formatted raw values).
	foundPower := false
	for _, m := range js.ModifiedSample {
		if m.ID == 2 {
			for _, c := range m.Changes {
				if c.Field == "Power" && c.From == "10" && c.To == "20" {
					foundPower = true
				}
			}
		}
	}
	if !foundPower {
		t.Fatalf("expected Power 10 -> 20 change in modified_sample, got %+v", js.ModifiedSample)
	}
}

func TestBuildDiffPaginationRanges(t *testing.T) {
	dir := t.TempDir()
	// A has 0 rows in Spell; B has 55 added IDs 1..55.
	// Add unchanged anchor row? Simpler: A has ID 999 unchanged, B has 999 + 1..55.
	var rowsA, rowsB []buildDiffFixtureRow
	rowsA = append(rowsA, buildDiffFixtureRow{ID: 999, Name: "Anchor", Power: 1, Val: int64(1)})
	rowsB = append(rowsB, rowsA[0])
	for i := 1; i <= 55; i++ {
		rowsB = append(rowsB, buildDiffFixtureRow{ID: i, Name: fmt.Sprintf("New%d", i), Power: i, Val: int64(i)})
	}
	pa := buildDiffWriteSnapshot(t, dir, "wowf-1.0.1.100.sqlite", "1.0.1.100", "ka", rowsA)
	pb := buildDiffWriteSnapshot(t, dir, "wowf-1.0.1.200.sqlite", "1.0.1.200", "kb", rowsB)
	buildDiffSetEnv(t, pa, pb)

	w1, _ := buildDiffGet(t, "/diff?mode=build&table=Spell&page=1")
	b1 := w1.Body.String()
	if w1.Code != 200 || !strings.Contains(b1, "Showing 1–50 of 55 added") || !strings.Contains(b1, "Spell ID 1") || strings.Contains(b1, "Spell ID 55") {
		t.Fatalf("page 1 range or IDs wrong")
	}
	w2, _ := buildDiffGet(t, "/diff?mode=build&table=Spell&page=2")
	b2 := w2.Body.String()
	if w2.Code != 200 || !strings.Contains(b2, "Showing 51–55 of 55 added") || !strings.Contains(b2, "Spell ID 55") || strings.Contains(b2, "Spell ID 1 —") {
		t.Fatalf("page 2 range or IDs wrong")
	}
	// Pagination links preserve mode=build&table=Spell.
	if !strings.Contains(b2, `href="/diff?mode=build&amp;page=1&amp;table=Spell"`) && !strings.Contains(b2, `page=1`) {
		t.Fatalf("expected previous page link on page 2")
	}
}

func TestBuildDiffInvalidTable400(t *testing.T) {
	pa, pb := buildDiffBaseFixture(t)
	buildDiffSetEnv(t, pa, pb)
	for _, bad := range []string{"UnknownTable", `Spell"; DROP TABLE`, "Spell;DROP", "DROP"} {
		target := "/diff?mode=build&table=" + urlQueryEscapeBuild(bad)
		w, _ := buildDiffGet(t, target)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("table=%q expected 400, got %d", bad, w.Code)
		}
	}
	// Raw unescaped semicolon in query string must also 400 (not be silently dropped by ParseQuery).
	wRaw, _ := buildDiffGet(t, "/diff?mode=build&table=Spell;DROP")
	if wRaw.Code != http.StatusBadRequest {
		t.Fatalf("raw semicolon table expected 400, got %d", wRaw.Code)
	}
	for _, p := range []string{"0", "-1", "abc"} {
		w, _ := buildDiffGet(t, "/diff?mode=build&table=Spell&page="+p)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("page=%s expected 400, got %d", p, w.Code)
		}
	}
}

func urlQueryEscapeBuild(s string) string {
	return strings.NewReplacer("%", "%25", `"`, "%22", " ", "%20", ";", "%3B").Replace(s)
}

func TestBuildDiffMissingSnapshotsHonestUnavailable(t *testing.T) {
	dir := t.TempDir()
	buildDiffSetEnv(t, filepath.Join(dir, "missing-a.sqlite"), filepath.Join(dir, "missing-b.sqlite"))

	w, _ := buildDiffGet(t, "/diff?mode=build")
	if w.Code != http.StatusOK {
		t.Fatalf("unavailable HTML status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "unavailable") && !strings.Contains(body, "not present on server") {
		t.Fatalf("missing unavailable banner text")
	}
	if strings.Contains(body, "33,188") || strings.Contains(body, "33188") {
		t.Fatalf("unavailable page must not contain fabricated numbers")
	}

	wj, _ := buildDiffGet(t, "/diff?mode=build&format=json")
	if wj.Code != http.StatusOK {
		t.Fatalf("unavailable JSON status = %d, want 200", wj.Code)
	}
	var js map[string]any
	if err := json.Unmarshal(wj.Body.Bytes(), &js); err != nil {
		t.Fatal(err)
	}
	if js["available"] != false || js["reason"] != "build snapshot file(s) not present on server" {
		t.Fatalf("unexpected unavailable JSON: %v", js)
	}
}

func TestBuildDiffBuildOrderSwapsNewerA(t *testing.T) {
	pa, pb := buildDiffBaseFixture(t)
	// Point env A at the newer snapshot and env B at the older one.
	buildDiffSetEnv(t, pb, pa)
	wj, _ := buildDiffGet(t, "/diff?mode=build&format=json")
	if wj.Code != 200 {
		t.Fatalf("status %d", wj.Code)
	}
	var js struct {
		From struct {
			Build string `json:"build"`
		} `json:"from"`
		To struct {
			Build string `json:"build"`
		} `json:"to"`
	}
	if err := json.Unmarshal(wj.Body.Bytes(), &js); err != nil {
		t.Fatal(err)
	}
	if js.From.Build != "1.0.1.100" || js.To.Build != "1.0.1.200" {
		t.Fatalf("expected from=older build after swap, got from=%s to=%s", js.From.Build, js.To.Build)
	}
}

func TestBuildDiffCacheHitAndInvalidation(t *testing.T) {
	pa, pb := buildDiffBaseFixture(t)
	buildDiffSetEnv(t, pa, pb)

	// Cold compute populates cache.
	_ = buildDiffCompute(pa, pb)
	buildDiffCache.mu.Lock()
	cachedPtr := buildDiffCache.res
	cachedKey := buildDiffCache.key
	buildDiffCache.mu.Unlock()
	if cachedPtr == nil {
		t.Fatal("expected cache populated after compute")
	}

	// Second HTTP request hits memory cache and is fast.
	start := time.Now()
	w, _ := buildDiffGet(t, "/diff?mode=build")
	elapsed := time.Since(start)
	if w.Code != 200 || elapsed > 50*time.Millisecond {
		t.Fatalf("warm cached request took %v or status %d", elapsed, w.Code)
	}
	_ = buildDiffCompute(pa, pb)
	buildDiffCache.mu.Lock()
	samePtr := buildDiffCache.res == cachedPtr
	buildDiffCache.mu.Unlock()
	if !samePtr {
		t.Fatal("expected cache hit to return identical cached result pointer")
	}

	// Mutate B (add a row -> size and mtime change) WITHOUT resetting cache manually.
	db, err := sql.Open("sqlite", pb)
	if err != nil {
		t.Fatal(err)
	}
	buildDiffExec(t, db, `INSERT INTO Spell (ID, Name_lang, Power, Val) VALUES (77, 'CacheBust', 1, 1)`)
	db.Close()
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(pb, future, future); err != nil {
		t.Fatal(err)
	}

	w2, _ := buildDiffGet(t, "/diff?mode=build&format=json")
	var js struct {
		Tables []buildDiffTableSummary `json:"tables"`
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &js); err != nil {
		t.Fatal(err)
	}
	for _, ts := range js.Tables {
		if ts.Name == "Spell" && (ts.Added != 3 || ts.NetDelta != 2) {
			t.Fatalf("expected cache invalidation after file change; Spell added=%d net=%d", ts.Added, ts.NetDelta)
		}
	}
	buildDiffCache.mu.Lock()
	newKey := buildDiffCache.key
	buildDiffCache.mu.Unlock()
	if newKey == cachedKey {
		t.Fatal("cache key did not change after mtime/size change")
	}
}
