package diff

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

func allDiffGetPool(t *testing.T, target string, pool *pgxpool.Pool) (*httptest.ResponseRecorder, string, *goquery.Document) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if pool != nil {
		req = req.WithContext(platform.WithPool(req.Context(), pool))
	}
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

func allDiffJSONPool(t *testing.T, target string, pool *pgxpool.Pool) map[string]any {
	t.Helper()
	w, body, _ := allDiffGetPool(t, target, pool)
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

// allDiffMeta derives the expected breadth counts straight from the sidecars.
func allDiffMeta(t *testing.T, pool *pgxpool.Pool) (compared, total, changed, unchanged, skipped int) {
	t.Helper()
	ctx := context.Background()
	if err := pool.QueryRow(ctx, `SELECT total_client_tables, tables_changed, tables_unchanged FROM public.pg_build_diff_meta WHERE origin_key = $1`, buildDiffOriginKey).Scan(&total, &changed, &unchanged); err != nil {
		t.Fatalf("query meta: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_build_diff_tables WHERE origin_key = $1`, buildDiffOriginKey).Scan(&compared); err != nil {
		t.Fatalf("count tables: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_build_diff_skipped WHERE origin_key = $1`, buildDiffOriginKey).Scan(&skipped); err != nil {
		t.Fatalf("count skipped: %v", err)
	}
	return compared, total, changed, unchanged, skipped
}

func TestAllDiffDiscoverySummaryAndJSON(t *testing.T) {
	pool := buildDiffTestPool(t)
	compared, total, changed, unchanged, skipped := allDiffMeta(t, pool)

	w, body, doc := allDiffGetPool(t, "/diff?mode=build", pool)
	if w.Code != http.StatusOK {
		t.Fatalf("default status=%d body=%s", w.Code, body)
	}
	for _, want := range []string{
		fmt.Sprintf("Comparing all %d comparable client DB2 tables", compared),
		fmt.Sprintf("of %d client tables", total),
		fmt.Sprintf("%d tables have row or value changes", changed),
		fmt.Sprintf("%d comparable tables have zero changes", unchanged),
		fmt.Sprintf("%d tables skipped", skipped),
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
	if len(srows) != changed {
		t.Errorf("default summary tbody rows = %d, want only %d changed tables", len(srows), changed)
	}
	se, ok := srows["SpellEffect"]
	if !ok {
		t.Errorf("SpellEffect missing from default summary rows")
	} else {
		want := buildDiffQuerySummary(t, pool, "SpellEffect")
		if se[0] != want.RowsA || se[1] != want.RowsB || se[2] != want.NetDelta ||
			se[3] != int64(want.Added) || se[4] != int64(want.Removed) || se[5] != int64(want.Modified) {
			t.Errorf("SpellEffect unexpected nums %v vs sidecar %+v", se, want)
		}
	}
	// Item is unchanged in the seeded pair: absent from default body and facet.
	wantItem := buildDiffQuerySummary(t, pool, "Item")
	if wantItem.Added+wantItem.Removed+wantItem.Modified != 0 {
		t.Fatalf("seeded Item unexpectedly changed: %+v", wantItem)
	}
	if _, bad := srows["Item"]; bad {
		t.Errorf("unchanged Item must not be in default summary table body")
	}
	opts := map[string]bool{}
	doc.Find(`form.bfilters select[name=table] option`).Each(func(_ int, s *goquery.Selection) {
		opts[s.AttrOr("value", "")] = true
	})
	if !opts["SpellEffect"] || !opts["Spell"] || opts["Item"] {
		t.Errorf("default bfilters options wrong: %v", opts)
	}

	// JSON full machine output.
	js := allDiffJSONPool(t, "/diff?mode=build&format=json", pool)
	tables, _ := js["tables"].([]any)
	if len(tables) != compared {
		t.Fatalf("json tables len = %d, want %d", len(tables), compared)
	}
	if js["tables_compared"] != float64(compared) || js["total_client_tables"] != float64(total) ||
		js["tables_changed"] != float64(changed) || js["tables_unchanged"] != float64(unchanged) || js["tables_skipped"] != float64(skipped) {
		t.Fatalf("json breadth counts wrong: compared=%v total=%v changed=%v unchanged=%v skipped=%v",
			js["tables_compared"], js["total_client_tables"], js["tables_changed"], js["tables_unchanged"], js["tables_skipped"])
	}
	skippedJSON, _ := js["skipped_tables"].([]any)
	if len(skippedJSON) != skipped {
		t.Fatalf("skipped_tables len=%d want %d", len(skippedJSON), skipped)
	}
	// Skipped tables must match the sidecar rows in name-ascending order.
	type skipRow struct{ Name, Reason string }
	var wantSkipped []skipRow
	srowsQ, err := pool.Query(context.Background(), `SELECT name, reason FROM public.pg_build_diff_skipped WHERE origin_key = $1 ORDER BY name COLLATE "C" ASC`, buildDiffOriginKey)
	if err != nil {
		t.Fatalf("query skipped: %v", err)
	}
	for srowsQ.Next() {
		var sr skipRow
		if err := srowsQ.Scan(&sr.Name, &sr.Reason); err != nil {
			t.Fatalf("scan skipped: %v", err)
		}
		wantSkipped = append(wantSkipped, sr)
	}
	srowsQ.Close()
	for i, s := range skippedJSON {
		sm, _ := s.(map[string]any)
		if sm["name"] != wantSkipped[i].Name || sm["reason"] != wantSkipped[i].Reason {
			t.Errorf("skipped_tables[%d] = %v, want %v", i, sm, wantSkipped[i])
		}
	}
	reasons := map[string]string{}
	for _, s := range skippedJSON {
		sm, _ := s.(map[string]any)
		reasons[sm["name"].(string)] = sm["reason"].(string)
	}
	if reasons["_meta"] != "no integer ID primary key" {
		t.Errorf("skipped reason for _meta wrong: %v", reasons)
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

	// unchanged=1 view lists compared tables including unchanged Item.
	wu, _, du := allDiffGetPool(t, "/diff?mode=build&unchanged=1", pool)
	if wu.Code != http.StatusOK {
		t.Fatalf("unchanged=1 status=%d", wu.Code)
	}
	if du.Find(`form.bfilters input[type=hidden][name=unchanged][value="1"]`).Length() != 1 {
		t.Errorf("unchanged=1 missing hidden unchanged=1 field in bfilters")
	}
	urows := allDiffSummaryRowMap(du)
	if len(urows) != 50 {
		t.Errorf("unchanged=1 page 1 rows = %d, want one full page of 50", len(urows))
	}
	uopts := map[string]bool{}
	du.Find(`form.bfilters select[name=table] option`).Each(func(_ int, s *goquery.Selection) {
		uopts[s.AttrOr("value", "")] = true
	})
	if !uopts["Item"] || !uopts["SpellEffect"] || !uopts["Spell"] {
		t.Errorf("unchanged=1 bfilters options must cover all compared tables: %v", uopts)
	}

	// Drill-down on unchanged Item and on changed SpellEffect.
	wa, ba, _ := allDiffGetPool(t, "/diff?mode=build&table=Item", pool)
	if wa.Code != 200 || !strings.Contains(ba, "No added IDs on this page") {
		t.Errorf("Item detail status=%d missing honest empty text", wa.Code)
	}
	ja := allDiffJSONPool(t, "/diff?mode=build&table=Item&format=json", pool)
	if ja["added"] != float64(0) || ja["removed"] != float64(0) || ja["modified"] != float64(0) {
		t.Errorf("Item detail json counts wrong: %v", ja)
	}
	jf := allDiffJSONPool(t, "/diff?mode=build&table=SpellEffect&format=json", pool)
	jfe := jByName["SpellEffect"]
	for _, k := range []string{"rows_a", "rows_b", "net_delta", "added", "removed", "modified"} {
		if jf[k] != jfe[k] {
			t.Errorf("single-table json %s=%v != summary %v", k, jf[k], jfe[k])
		}
	}

	// SQL injection table name still 400.
	wbad, _, _ := allDiffGetPool(t, "/diff?mode=build&table=SpellEffect%3BDROP", pool)
	if wbad.Code != http.StatusBadRequest {
		t.Errorf("injection table expected 400 got %d", wbad.Code)
	}
	wbad2, _, _ := allDiffGetPool(t, "/diff?mode=build&table=SpellEffect;DROP", pool)
	if wbad2.Code != http.StatusBadRequest {
		t.Errorf("raw semicolon injection expected 400 got %d", wbad2.Code)
	}
}

func TestAllDiffUnchangedPagination(t *testing.T) {
	pool := buildDiffTestPool(t)
	compared, _, _, _, _ := allDiffMeta(t, pool)

	js := allDiffJSONPool(t, "/diff?mode=build&format=json", pool)
	n := int(js["tables_compared"].(float64))
	if n != compared {
		t.Fatalf("compared = %d want %d", n, compared)
	}
	_, body1, doc1 := allDiffGetPool(t, "/diff?mode=build&unchanged=1&page=1", pool)
	if !strings.Contains(body1, fmt.Sprintf("Showing 1–50 of %d comparable tables", compared)) {
		t.Errorf("page 1 caption wrong")
	}
	if len(allDiffSummaryRowMap(doc1)) != 50 {
		t.Errorf("page 1 should have 50 rows, got %d", len(allDiffSummaryRowMap(doc1)))
	}
	_, body2, doc2 := allDiffGetPool(t, "/diff?mode=build&unchanged=1&page=2", pool)
	if !strings.Contains(body2, fmt.Sprintf("Showing 51–100 of %d comparable tables", compared)) || len(allDiffSummaryRowMap(doc2)) != 50 {
		t.Errorf("page 2 caption/rows wrong")
	}
	lastPage := (compared + buildDiffPageSize - 1) / buildDiffPageSize
	lastCount := compared - (lastPage-1)*buildDiffPageSize
	_, bodyLast, docLast := allDiffGetPool(t, fmt.Sprintf("/diff?mode=build&unchanged=1&page=%d", lastPage), pool)
	if len(allDiffSummaryRowMap(docLast)) != lastCount {
		t.Errorf("last page %d should have %d rows, got %d (body has caption=%v)", lastPage, lastCount, len(allDiffSummaryRowMap(docLast)), strings.Contains(bodyLast, "comparable tables"))
	}
	w3, body3, _ := allDiffGetPool(t, "/diff?mode=build&unchanged=1&page=99", pool)
	if w3.Code != 200 || !strings.Contains(body3, "Back to page 1") {
		t.Errorf("out-of-range unchanged page status=%d has_back=%v", w3.Code, strings.Contains(body3, "Back to page 1"))
	}
}
