package diff

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	_ "modernc.org/sqlite"
)

func allDiffExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("exec %s: %v", q, err)
	}
}

func allDiffWriteSnapshot(t *testing.T, dir, filename, version string, colsExtra bool, bulkUnchanged int) string {
	t.Helper()
	path := fmt.Sprintf("%s/%s", dir, filename)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open fixture db: %v", err)
	}
	defer db.Close()
	allDiffExec(t, db, `CREATE TABLE _meta (key TEXT, value TEXT)`)
	allDiffExec(t, db, `INSERT INTO _meta (key, value) VALUES ('build_version', ?)`, version)
	allDiffExec(t, db, `CREATE TABLE Spell (ID INTEGER PRIMARY KEY, Power INT)`)
	if colsExtra {
		allDiffExec(t, db, `INSERT INTO Spell (ID, Power) VALUES (1, 20)`)
	} else {
		allDiffExec(t, db, `INSERT INTO Spell (ID, Power) VALUES (1, 10)`)
	}
	allDiffExec(t, db, `CREATE TABLE FixtureExtraTable (ID INTEGER PRIMARY KEY, Val INT)`)
	if colsExtra {
		allDiffExec(t, db, `INSERT INTO FixtureExtraTable (ID, Val) VALUES (1, 11), (3, 30)`)
	} else {
		allDiffExec(t, db, `INSERT INTO FixtureExtraTable (ID, Val) VALUES (1, 10), (2, 20)`)
	}
	allDiffExec(t, db, `CREATE TABLE FixtureUnchangedTable (ID INTEGER PRIMARY KEY, Val INT)`)
	allDiffExec(t, db, `INSERT INTO FixtureUnchangedTable (ID, Val) VALUES (1, 5)`)
	allDiffExec(t, db, `CREATE TABLE AreaTable (ID INTEGER PRIMARY KEY, Name_lang TEXT)`)
	allDiffExec(t, db, `INSERT INTO AreaTable (ID, Name_lang) VALUES (10, 'Same Area')`)
	allDiffExec(t, db, `CREATE TABLE NoIDTable (Val INT)`)
	allDiffExec(t, db, `INSERT INTO NoIDTable (Val) VALUES (7)`)
	if colsExtra {
		allDiffExec(t, db, `CREATE TABLE DiffCols (ID INTEGER PRIMARY KEY, Val INT, Extra TEXT)`)
	} else {
		allDiffExec(t, db, `CREATE TABLE DiffCols (ID INTEGER PRIMARY KEY, Val INT)`)
	}
	allDiffExec(t, db, `INSERT INTO DiffCols (ID, Val) VALUES (1, 1)`)
	for i := 0; i < bulkUnchanged; i++ {
		tn := fmt.Sprintf("BulkTable%02d", i)
		allDiffExec(t, db, `CREATE TABLE "`+tn+`" (ID INTEGER PRIMARY KEY, Val INT)`)
		allDiffExec(t, db, `INSERT INTO "`+tn+`" (ID, Val) VALUES (1, 42)`)
	}
	return path
}

func allDiffFixture(t *testing.T, bulkUnchanged int) (string, string) {
	t.Helper()
	dir := t.TempDir()
	pa := allDiffWriteSnapshot(t, dir, "wowf-1.0.1.100.sqlite", "1.0.1.100", false, bulkUnchanged)
	pb := allDiffWriteSnapshot(t, dir, "wowf-1.0.1.200.sqlite", "1.0.1.200", true, bulkUnchanged)
	if bulkUnchanged > 0 {
		// Keep Spell identical when testing pure pagination breadth.
	}
	return pa, pb
}

func allDiffGet(t *testing.T, target string) (*httptest.ResponseRecorder, string, *goquery.Document) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	w := httptest.NewRecorder()
	handleDiff(w, req)
	body := w.Body.String()
	var doc *goquery.Document
	if strings.Contains(w.Header().Get("Content-Type"), "text/html") {
		d, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		if err != nil {
			t.Fatalf("parse html: %v", err)
		}
		doc = d
	}
	return w, body, doc
}

func allDiffJSON(t *testing.T, target string) map[string]any {
	t.Helper()
	w, body, _ := allDiffGet(t, target)
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s status=%d body=%s", target, w.Code, body)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatalf("unmarshal %s: %v body=%s", target, err, body)
	}
	return m
}

func allDiffSummaryRowMap(doc *goquery.Document) map[string][]int64 {
	out := map[string][]int64{}
	doc.Find("#builddiff-summary tbody tr").Each(func(_ int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if tds.Length() != 7 {
			return
		}
		name := strings.TrimSpace(tds.Eq(0).Text())
		var nums []int64
		for i := 1; i < 7; i++ {
			n, _ := strconv.ParseInt(strings.TrimSpace(tds.Eq(i).Text()), 10, 64)
			nums = append(nums, n)
		}
		out[name] = nums
	})
	return out
}

func TestAllDiffDiscoverySummaryAndJSON(t *testing.T) {
	pa, pb := allDiffFixture(t, 0)
	t.Setenv("NOTTHOTT_BUILD_DIFF_A", pa)
	t.Setenv("NOTTHOTT_BUILD_DIFF_B", pb)
	buildDiffResetCache()
	t.Cleanup(buildDiffResetCache)

	w, body, doc := allDiffGet(t, "/diff?mode=build")
	if w.Code != http.StatusOK {
		t.Fatalf("default status=%d body=%s", w.Code, body)
	}
	for _, want := range []string{
		"Comparing all 4 comparable client DB2 tables",
		"of 7 client tables",
		"2 tables have row or value changes",
		"2 comparable tables have zero changes",
		"3 tables skipped",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("summary scope banner missing %q", want)
		}
	}
	if doc.Find(`a[href="/diff?mode=build&unchanged=1"]`).Length() == 0 {
		t.Errorf("missing Show all comparable tables link with unchanged=1")
	}
	if doc.Find(`a[href="/diff?mode=build&format=json"]`).Length() == 0 {
		t.Errorf("missing Download build diff JSON link")
	}
	srows := allDiffSummaryRowMap(doc)
	if len(srows) != 2 {
		t.Errorf("default summary tbody rows = %v, want only 2 changed tables", srows)
	}
	fe, ok := srows["FixtureExtraTable"]
	if !ok {
		t.Errorf("FixtureExtraTable missing from default summary rows: %v", srows)
	} else if fe[0] != 2 || fe[1] != 2 || fe[2] != 0 || fe[3] != 1 || fe[4] != 1 || fe[5] != 1 {
		t.Errorf("FixtureExtraTable unexpected nums %v", fe)
	}
	if _, bad := srows["FixtureUnchangedTable"]; bad {
		t.Errorf("FixtureUnchangedTable must not be in default summary table body")
	}
	// bfilters on default only offers changed tables in its select.
	opts := map[string]bool{}
	doc.Find(`form.bfilters select[name=table] option`).Each(func(_ int, s *goquery.Selection) {
		opts[s.AttrOr("value", "")] = true
	})
	if !opts["FixtureExtraTable"] || !opts["Spell"] || opts["FixtureUnchangedTable"] || opts["AreaTable"] {
		t.Errorf("default bfilters options wrong: %v", opts)
	}

	// JSON full machine output.
	js := allDiffJSON(t, "/diff?mode=build&format=json")
	tables, _ := js["tables"].([]any)
	if len(tables) != 4 {
		t.Fatalf("json tables len = %d, want 4: %v", len(tables), js["tables"])
	}
	if js["tables_compared"] != float64(4) || js["total_client_tables"] != float64(7) ||
		js["tables_changed"] != float64(2) || js["tables_unchanged"] != float64(2) || js["tables_skipped"] != float64(3) {
		t.Fatalf("json breadth counts wrong: compared=%v total=%v changed=%v unchanged=%v skipped=%v",
			js["tables_compared"], js["total_client_tables"], js["tables_changed"], js["tables_unchanged"], js["tables_skipped"])
	}
	skipped, _ := js["skipped_tables"].([]any)
	if len(skipped) != 3 {
		t.Fatalf("skipped_tables len=%d want 3: %v", len(skipped), skipped)
	}
	reasons := map[string]string{}
	for _, s := range skipped {
		sm, _ := s.(map[string]any)
		reasons[sm["name"].(string)] = sm["reason"].(string)
	}
	if reasons["NoIDTable"] != "no integer ID primary key" || reasons["_meta"] != "no integer ID primary key" || reasons["DiffCols"] != "column list differs between builds" {
		t.Errorf("skipped reasons wrong: %v", reasons)
	}
	// JSON sorted by name and parity with default HTML changed subset.
	var prevName string
	jByName := map[string]map[string]any{}
	for _, item := range tables {
		tm := item.(map[string]any)
		name := tm["name"].(string)
		if name < prevName {
			t.Errorf("json tables not sorted by name: %q before %q", prevName, name)
		}
		prevName = name
		jByName[name] = tm
	}
	for name, nums := range srows {
		jt := jByName[name]
		keys := []string{"rows_a", "rows_b", "net_delta", "added", "removed", "modified"}
		for i, k := range keys {
			if int64(jt[k].(float64)) != nums[i] {
				t.Errorf("parity mismatch %s %s: html=%d json=%v", name, k, nums[i], jt[k])
			}
		}
	}

	// unchanged=1 view lists all compared tables including FixtureUnchangedTable.
	wu, _, du := allDiffGet(t, "/diff?mode=build&unchanged=1")
	if wu.Code != http.StatusOK {
		t.Fatalf("unchanged=1 status=%d", wu.Code)
	}
	if du.Find(`form.bfilters input[type=hidden][name=unchanged][value="1"]`).Length() != 1 {
		t.Errorf("unchanged=1 missing hidden unchanged=1 field in bfilters")
	}
	urows := allDiffSummaryRowMap(du)
	if len(urows) != 4 || urows["FixtureUnchangedTable"] == nil || urows["AreaTable"] == nil {
		t.Errorf("unchanged=1 rows wrong: %v", urows)
	}
	uopts := map[string]bool{}
	du.Find(`form.bfilters select[name=table] option`).Each(func(_ int, s *goquery.Selection) {
		uopts[s.AttrOr("value", "")] = true
	})
	if !uopts["FixtureUnchangedTable"] || !uopts["AreaTable"] || !uopts["FixtureExtraTable"] {
		t.Errorf("unchanged=1 bfilters options must cover all compared tables: %v", uopts)
	}

	// Drill-down on unchanged non-curated table and on FixtureExtraTable.
	wa, ba, _ := allDiffGet(t, "/diff?mode=build&table=AreaTable")
	if wa.Code != 200 || !strings.Contains(ba, "No added IDs on this page") {
		t.Errorf("AreaTable detail status=%d missing honest empty text", wa.Code)
	}
	ja := allDiffJSON(t, "/diff?mode=build&table=AreaTable&format=json")
	if ja["added"] != float64(0) || ja["removed"] != float64(0) || ja["modified"] != float64(0) {
		t.Errorf("AreaTable detail json counts wrong: %v", ja)
	}
	jf := allDiffJSON(t, "/diff?mode=build&table=FixtureExtraTable&format=json")
	jfe := jByName["FixtureExtraTable"]
	for _, k := range []string{"rows_a", "rows_b", "net_delta", "added", "removed", "modified"} {
		if jf[k] != jfe[k] {
			t.Errorf("single-table json %s=%v != summary %v", k, jf[k], jfe[k])
		}
	}

	// SQL injection table name still 400.
	wbad, _, _ := allDiffGet(t, "/diff?mode=build&table=FixtureExtraTable%3BDROP")
	if wbad.Code != http.StatusBadRequest {
		t.Errorf("injection table expected 400 got %d", wbad.Code)
	}
	wbad2, _, _ := allDiffGet(t, "/diff?mode=build&table=FixtureExtraTable;DROP")
	if wbad2.Code != http.StatusBadRequest {
		t.Errorf("raw semicolon injection expected 400 got %d", wbad2.Code)
	}
}

func TestAllDiffUnchangedPagination(t *testing.T) {
	pa, pb := allDiffFixture(t, 53)
	// Add one more unchanged fixture; keep Spell/FixtureExtra changed only, but use 53 bulk -> 4 base compared + 53 = 57 comparable.
	t.Setenv("NOTTHOTT_BUILD_DIFF_A", pa)
	t.Setenv("NOTTHOTT_BUILD_DIFF_B", pb)
	buildDiffResetCache()
	t.Cleanup(buildDiffResetCache)

	js := allDiffJSON(t, "/diff?mode=build&format=json")
	n := int(js["tables_compared"].(float64))
	if n != 57 {
		t.Fatalf("compared = %d want 57", n)
	}
	_, body1, doc1 := allDiffGet(t, "/diff?mode=build&unchanged=1&page=1")
	if !strings.Contains(body1, "Showing 1–50 of 57 comparable tables") {
		t.Errorf("page 1 caption wrong: %v", strings.Contains(body1, "comparable tables"))
	}
	if len(allDiffSummaryRowMap(doc1)) != 50 {
		t.Errorf("page 1 should have 50 rows, got %d", len(allDiffSummaryRowMap(doc1)))
	}
	_, body2, doc2 := allDiffGet(t, "/diff?mode=build&unchanged=1&page=2")
	if !strings.Contains(body2, "Showing 51–57 of 57 comparable tables") || len(allDiffSummaryRowMap(doc2)) != 7 {
		t.Errorf("page 2 caption/rows wrong")
	}
	w3, body3, _ := allDiffGet(t, "/diff?mode=build&unchanged=1&page=99")
	if w3.Code != 200 || strings.Contains(body3, "58–57") || !strings.Contains(body3, "Back to page 1") {
		t.Errorf("out-of-range unchanged page status=%d has_back=%v", w3.Code, strings.Contains(body3, "Back to page 1"))
	}
}
