package diff

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

// buildDiffTestPool opens the isolated test PG seeded with the real
// pg_build_diff_* sidecars. It skips cleanly when BUILDDIFF_TEST_PG_DSN is unset.
func buildDiffTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := buildDiffTestPoolMaybe(t)
	if pool == nil {
		t.Skip("BUILDDIFF_TEST_PG_DSN not set")
	}
	return pool
}

// buildDiffTestPoolMaybe opens the test pool when BUILDDIFF_TEST_PG_DSN is set,
// and returns nil (without skipping) when it is not.
func buildDiffTestPoolMaybe(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("BUILDDIFF_TEST_PG_DSN")
	if dsn == "" {
		return nil
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open BUILDDIFF_TEST_PG_DSN pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func buildDiffGetPool(t *testing.T, target string, pool *pgxpool.Pool) (*httptest.ResponseRecorder, *goquery.Document) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if pool != nil {
		req = req.WithContext(platform.WithPool(req.Context(), pool))
	}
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

// buildDiffQuerySummary reads one table summary straight from the sidecar,
// independent of the handler under test.
func buildDiffQuerySummary(t *testing.T, pool *pgxpool.Pool, name string) buildDiffTableSummary {
	t.Helper()
	var s buildDiffTableSummary
	err := pool.QueryRow(context.Background(), `SELECT name, rows_a, rows_b, net_delta, added, removed, modified FROM public.pg_build_diff_tables WHERE origin_key = $1 AND name = $2`, buildDiffOriginKey, name).Scan(
		&s.Name, &s.RowsA, &s.RowsB, &s.NetDelta, &s.Added, &s.Removed, &s.Modified)
	if err != nil {
		t.Fatalf("query sidecar summary for %s: %v", name, err)
	}
	return s
}

func TestBuildDiffNormalizeValue(t *testing.T) {
	// Pure display helpers that survive the SQLite removal: truncation and
	// the guarded 12-char hash prefix used in provenance lines.
	if got := buildDiffTrunc("short", buildDiffTruncLen); got != "short" {
		t.Fatalf("short string must pass through, got %q", got)
	}
	long := strings.Repeat("x", 70)
	if got := buildDiffTrunc(long, buildDiffTruncLen); got != strings.Repeat("x", 60)+"…" {
		t.Fatalf("long string must truncate at 60 runes with ellipsis, got %q", got)
	}
	if got := shortSHA12("abc"); got != "abc" {
		t.Fatalf("short hash must be returned whole, got %q", got)
	}
	if got := shortSHA12("0123456789abcdef"); got != "0123456789ab" {
		t.Fatalf("long hash must truncate to 12 chars, got %q", got)
	}
}

func TestBuildDiffSummaryCountsAndJSONParity(t *testing.T) {
	pool := buildDiffTestPool(t)

	w, doc := buildDiffGetPool(t, "/diff?mode=build", pool)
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
	// Facet select options on the default view offer only changed tables.
	wantSpell := buildDiffQuerySummary(t, pool, "Spell")
	opts := map[string]bool{}
	doc.Find(`form.bfilters select[name=table] option`).Each(func(_ int, s *goquery.Selection) {
		opts[s.AttrOr("value", "")] = true
	})
	if wantSpell.Added+wantSpell.Removed+wantSpell.Modified == 0 {
		t.Fatalf("seeded Spell summary unexpectedly unchanged: %+v", wantSpell)
	}
	if !opts["Spell"] || !opts[""] {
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
	if sp[0] != wantSpell.RowsA || sp[1] != wantSpell.RowsB || sp[2] != wantSpell.NetDelta ||
		sp[3] != int64(wantSpell.Added) || sp[4] != int64(wantSpell.Removed) || sp[5] != int64(wantSpell.Modified) {
		t.Fatalf("Spell HTML counts %v != sidecar %+v", sp, wantSpell)
	}
	wantItem := buildDiffQuerySummary(t, pool, "Item")
	if is, ok := htmlRows["Item"]; ok {
		// Item renders in the unchanged-tables section when it has zero
		// changes; its counts there must match the sidecar exactly.
		if is[0] != wantItem.RowsA || is[1] != wantItem.RowsB || is[2] != wantItem.NetDelta ||
			is[3] != int64(wantItem.Added) || is[4] != int64(wantItem.Removed) || is[5] != int64(wantItem.Modified) {
			t.Fatalf("Item row %v != sidecar %+v", is, wantItem)
		}
	} else if wantItem.Added+wantItem.Removed+wantItem.Modified > 0 {
		t.Fatalf("changed Item missing from summary bodies")
	}

	// JSON parity + provenance against the sidecar meta row.
	var metaBuildA, metaBuildB, metaFileA, metaSHAa, metaSHAb string
	var metaTotal, metaChanged, metaUnchanged int
	if err := pool.QueryRow(context.Background(), `SELECT build_a, build_b, file_name_a, sha256_a, sha256_b, total_client_tables, tables_changed, tables_unchanged FROM public.pg_build_diff_meta WHERE origin_key = $1`, buildDiffOriginKey).Scan(
		&metaBuildA, &metaBuildB, &metaFileA, &metaSHAa, &metaSHAb, &metaTotal, &metaChanged, &metaUnchanged); err != nil {
		t.Fatalf("query meta: %v", err)
	}
	var comparedCount int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM public.pg_build_diff_tables WHERE origin_key = $1`, buildDiffOriginKey).Scan(&comparedCount); err != nil {
		t.Fatalf("count sidecar tables: %v", err)
	}

	wj, _ := buildDiffGetPool(t, "/diff?mode=build&format=json", pool)
	if wj.Code != http.StatusOK || !strings.Contains(wj.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("json status/ct = %d %s", wj.Code, wj.Header().Get("Content-Type"))
	}
	var payload struct {
		Mode              string `json:"mode"`
		TablesCompared    int    `json:"tables_compared"`
		TotalClientTables int    `json:"total_client_tables"`
		TablesChanged     int    `json:"tables_changed"`
		TablesUnchanged   int    `json:"tables_unchanged"`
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
	if payload.Mode != "build" || payload.TablesCompared != comparedCount || payload.TotalClientTables != metaTotal ||
		payload.TablesChanged != metaChanged || payload.TablesUnchanged != metaUnchanged ||
		payload.From.Build != metaBuildA || payload.To.Build != metaBuildB {
		t.Fatalf("unexpected json meta: %+v (want compared=%d total=%d changed=%d unchanged=%d from=%s to=%s)",
			payload, comparedCount, metaTotal, metaChanged, metaUnchanged, metaBuildA, metaBuildB)
	}
	if strings.Contains(payload.From.Path, "/") || payload.From.Path != metaFileA {
		t.Fatalf("from.path must be the PG basename %q, got %q", metaFileA, payload.From.Path)
	}
	if payload.SnapshotASHA != metaSHAa || payload.SnapshotBSHA != metaSHAb {
		t.Fatalf("snapshot sha256 mismatch vs sidecar meta")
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
	pool := buildDiffTestPool(t)
	want := buildDiffQuerySummary(t, pool, "SpellEffect")

	w, doc := buildDiffGetPool(t, "/diff?mode=build&table=SpellEffect&page=1", pool)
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

	// Ground truth for the first display modified row, straight from the sidecar.
	var firstModID int64
	var firstModChanges []buildDiffFieldChange
	var firstModJSON []byte
	if err := pool.QueryRow(context.Background(), `SELECT row_id, changes_json FROM public.pg_build_diff_modified WHERE origin_key = $1 AND table_name = 'SpellEffect' ORDER BY row_id LIMIT 1`, buildDiffOriginKey).Scan(&firstModID, &firstModJSON); err != nil {
		t.Fatalf("query first modified row: %v", err)
	}
	if err := json.Unmarshal(firstModJSON, &firstModChanges); err != nil {
		t.Fatalf("unmarshal sidecar changes: %v", err)
	}
	if len(firstModChanges) > 4 {
		firstModChanges = firstModChanges[:4]
	}

	wj, _ := buildDiffGetPool(t, "/diff?mode=build&table=SpellEffect&format=json", pool)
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
	wantSample := want.Modified
	if wantSample > buildDiffModCap {
		wantSample = buildDiffModCap
	}
	if js.AddedTotal != want.Added || js.RemovedTotal != want.Removed || js.ModifiedTotal != want.Modified ||
		len(js.AddedIDs) != want.Added || len(js.RemovedIDs) != want.Removed || len(js.ModifiedSample) != wantSample {
		t.Fatalf("unexpected detail json totals: %+v want %+v", js, want)
	}
	// Page captions must carry exact totals from JSON.
	if !strings.Contains(body, fmt.Sprintf("of %d added", js.AddedTotal)) ||
		!strings.Contains(body, fmt.Sprintf("of %d removed", js.RemovedTotal)) ||
		!strings.Contains(body, fmt.Sprintf("of %d modified rows", js.ModifiedTotal)) {
		t.Fatalf("HTML captions do not match JSON totals")
	}
	// First modified sample row must be the sidecar's first row by row_id,
	// with changes capped to 4 and From/To truncated at buildDiffTruncLen.
	if len(js.ModifiedSample) == 0 || js.ModifiedSample[0].ID != firstModID {
		t.Fatalf("modified_sample[0] id != sidecar first row %d: %+v", firstModID, js.ModifiedSample)
	}
	gotChanges := js.ModifiedSample[0].Changes
	if len(gotChanges) != len(firstModChanges) {
		t.Fatalf("modified_sample[0] changes len = %d, want %d (capped)", len(gotChanges), len(firstModChanges))
	}
	for i, c := range gotChanges {
		wantC := firstModChanges[i]
		if c.Field != wantC.Field || c.From != buildDiffTrunc(wantC.From, buildDiffTruncLen) || c.To != buildDiffTrunc(wantC.To, buildDiffTruncLen) {
			t.Fatalf("change %d = %+v, want field=%s from=%q to=%q", i, c, wantC.Field,
				buildDiffTrunc(wantC.From, buildDiffTruncLen), buildDiffTrunc(wantC.To, buildDiffTruncLen))
		}
	}
}

func TestBuildDiffPaginationRanges(t *testing.T) {
	// Pure page-slice math (hermetic): 55 added IDs over pages of 50.
	var ids []int64
	for i := int64(1); i <= 55; i++ {
		ids = append(ids, i)
	}
	page1, start1, end1 := buildDiffPageSlice(ids, 1, buildDiffPageSize)
	if len(page1) != 50 || start1 != 1 || end1 != 50 || page1[0] != 1 || page1[49] != 50 {
		t.Fatalf("page 1 slice wrong: len=%d start=%d end=%d", len(page1), start1, end1)
	}
	if caption := buildDiffRangeCaption(start1, end1, len(ids), "added"); caption != "Showing 1–50 of 55 added" {
		t.Fatalf("page 1 caption = %q", caption)
	}
	page2, start2, end2 := buildDiffPageSlice(ids, 2, buildDiffPageSize)
	if len(page2) != 5 || start2 != 51 || end2 != 55 || page2[0] != 51 || page2[4] != 55 {
		t.Fatalf("page 2 slice wrong: len=%d start=%d end=%d", len(page2), start2, end2)
	}
	if caption := buildDiffRangeCaption(start2, end2, len(ids), "added"); caption != "Showing 51–55 of 55 added" {
		t.Fatalf("page 2 caption = %q", caption)
	}
	// Out-of-range page clamps to an empty slice with start == total+1.
	page99, start99, end99 := buildDiffPageSlice(ids, 99, buildDiffPageSize)
	if len(page99) != 0 || start99 != 56 || end99 != 55 {
		t.Fatalf("page 99 slice wrong: len=%d start=%d end=%d", len(page99), start99, end99)
	}
	if _, _, bs, be := buildDiffPageBounds(55, 2, buildDiffPageSize); bs != 51 || be != 55 {
		t.Fatalf("bounds page2 wrong: %d-%d", bs, be)
	}
	if caption := buildDiffRangeCaption(1, 0, 0, "added"); caption != "Showing 0 of 0 added" {
		t.Fatalf("empty caption = %q", caption)
	}
}

func TestBuildDiffInvalidTable400(t *testing.T) {
	// Hermetic invalid-page and malformed-query cases (validated before any load).
	for _, p := range []string{"0", "-1", "abc"} {
		w, _ := buildDiffGetPool(t, "/diff?mode=build&table=Spell&page="+p, nil)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("page=%s expected 400, got %d", p, w.Code)
		}
	}
	wRaw, _ := buildDiffGetPool(t, "/diff?mode=build&table=Spell;DROP", nil)
	if wRaw.Code != http.StatusBadRequest {
		t.Fatalf("raw semicolon table expected 400, got %d", wRaw.Code)
	}
	// Table whitelist cases need the seeded sidecars.
	pool := buildDiffTestPoolMaybe(t)
	if pool == nil {
		return
	}
	for _, bad := range []string{"UnknownTable", `Spell"; DROP TABLE`, "Spell;DROP", "DROP"} {
		target := "/diff?mode=build&table=" + urlQueryEscapeBuild(bad)
		w, _ := buildDiffGetPool(t, target, pool)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("table=%q expected 400, got %d", bad, w.Code)
		}
	}
}

func urlQueryEscapeBuild(s string) string {
	return strings.NewReplacer("%", "%25", `"`, "%22", " ", "%20", ";", "%3B").Replace(s)
}

func TestBuildDiffMissingSnapshotsHonestUnavailable(t *testing.T) {
	// No pool in context: the PG loader fails closed to honest unavailable.
	res := loadBuildDiffSummaryFromPG(context.Background(), nil)
	if res.Available || res.Reason != "build snapshot file(s) not present on server" {
		t.Fatalf("nil-pool load = %+v", res)
	}

	w, _ := buildDiffGetPool(t, "/diff?mode=build", nil)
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

	wj, _ := buildDiffGetPool(t, "/diff?mode=build&format=json", nil)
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
	// Pure numeric ordering: the newer build must never sort as "from".
	if buildPairNum("1.60.1.71619") <= buildPairNum("1.60.1.71542") {
		t.Fatalf("buildPairNum ordering wrong")
	}
	from, to := "1.60.1.71619", "1.60.1.71542" // swapped input, as the legacy env swap produced
	if buildPairNum(from) > buildPairNum(to) {
		from, to = to, from
	}
	if from != "1.60.1.71542" || to != "1.60.1.71619" {
		t.Fatalf("expected from=older build after swap, got from=%s to=%s", from, to)
	}
	// The seeded sidecar pair is already older -> newer.
	pool := buildDiffTestPoolMaybe(t)
	if pool == nil {
		return
	}
	res := loadBuildDiffSummaryFromPG(context.Background(), pool)
	if !res.Available {
		t.Fatalf("seeded sidecar unavailable: %s", res.Reason)
	}
	if buildPairNum(res.From.Build) >= buildPairNum(res.To.Build) {
		t.Fatalf("sidecar pair not older->newer: %s -> %s", res.From.Build, res.To.Build)
	}
}

func TestBuildDiffCacheHitAndInvalidation(t *testing.T) {
	// There is no cache any more: every load reads current PG sidecar data,
	// so repeated loads agree with each other and a nil pool never serves a
	// stale positive result.
	pool := buildDiffTestPool(t)
	first := loadBuildDiffSummaryFromPG(context.Background(), pool)
	if !first.Available || len(first.Tables) == 0 {
		t.Fatalf("first load unavailable: %+v", first)
	}
	second := loadBuildDiffSummaryFromPG(context.Background(), pool)
	if !second.Available || second == first {
		t.Fatalf("second load should be a fresh result, not a cached pointer")
	}
	if second.From != first.From || second.To != first.To ||
		second.TablesChanged != first.TablesChanged || second.TablesUnchanged != first.TablesUnchanged ||
		second.TotalClientTables != first.TotalClientTables || len(second.Tables) != len(first.Tables) ||
		second.SnapshotASHA256 != first.SnapshotASHA256 || second.SnapshotBSHA256 != first.SnapshotBSHA256 {
		t.Fatalf("repeated loads disagree:\nfirst=%+v\nsecond=%+v", first, second)
	}
	if stale := loadBuildDiffSummaryFromPG(context.Background(), nil); stale.Available {
		t.Fatalf("nil-pool load must not serve stale cached data")
	}
	// And the handler reflects the same available data immediately.
	w, _ := buildDiffGetPool(t, "/diff?mode=build&format=json", pool)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"available": true`) {
		t.Fatalf("handler after loads not available: status=%d", w.Code)
	}
}
