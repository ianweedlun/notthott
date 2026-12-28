package apiv1

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

func TestParseReputationBoolParamHermeticQA87(t *testing.T) {
	cases := []struct {
		raw     string
		wantNil bool
		wantVal bool
		wantOK  bool
	}{
		{"", true, false, true},
		{"1", false, true, true},
		{"true", false, true, true},
		{"TRUE", false, true, true},
		{"0", false, false, true},
		{"false", false, false, true},
		{"False", false, false, true},
		{"banana", false, false, false},
		{"2", false, false, false},
		{"-1", false, false, false},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		got, ok := parseReputationBoolParam(tc.raw, "conflict", rec)
		if ok != tc.wantOK {
			t.Fatalf("parseReputationBoolParam(%q) ok=%v, want %v", tc.raw, ok, tc.wantOK)
		}
		if !tc.wantOK {
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("parseReputationBoolParam(%q) status=%d, want 400", tc.raw, rec.Code)
			}
			continue
		}
		if (got == nil) != tc.wantNil || (!tc.wantNil && *got != tc.wantVal) {
			t.Fatalf("parseReputationBoolParam(%q) = %v, want nil=%v val=%v", tc.raw, got, tc.wantNil, tc.wantVal)
		}
	}
}

func TestReputationQuestFiltersLiveQA87(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live reputation filter gate")
	}
	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	store := livePGStore{pool: pool}
	cfg := Config{Limiter: NewRateLimiter(), AskRateLimit: 1000}

	getTotal := func(path string) (int64, []any) {
		t.Helper()
		code, body, _ := doRouter(t, store, cfg, path)
		if code != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%v", path, code, body)
		}
		if err := schemaVal.validate(body, schemaFor("ReputationList")); err != nil {
			t.Fatalf("GET %s schema: %v", path, err)
		}
		totalF, ok := body["total"].(float64)
		if !ok {
			t.Fatalf("GET %s missing numeric total: %#v", path, body["total"])
		}
		rows, _ := body["rows"].([]any)
		return int64(totalF), rows
	}

	// Ground-truth SQL counts using the exact row predicates (client-layer
	// statement for in_client; reputation_rewards conflict_with_layer for conflict).
	sqlCount := func(faction *int64, conflict, inClient *bool) int64 {
		t.Helper()
		q := `SELECT count(*) FROM public.field_provenance_mat q
		 WHERE q.kind = 'quest' AND q.property = 'reputation_rewards'`
		var args []any
		if faction != nil {
			args = append(args, *faction)
			q += fmt.Sprintf(` AND EXISTS (SELECT 1 FROM jsonb_array_elements(q.value_json) el
			 WHERE (el->>'faction') ~ '^-?[0-9]+$' AND (el->>'faction')::bigint = $%d)`, len(args))
		}
		confExists := `EXISTS(SELECT 1 FROM public.qualifiers cq JOIN public.statements cs2 ON cs2.guid = cq.guid
		 WHERE cq.qualifier = 'conflict_with_layer' AND cs2.kind = 'quest' AND cs2.entity_id = q.entity_id AND cs2.property = 'reputation_rewards')`
		inExists := `EXISTS(SELECT 1 FROM public.statements cs WHERE cs.kind = 'quest' AND cs.entity_id = q.entity_id AND cs.layer = 'client')`
		if conflict != nil {
			if *conflict {
				q += " AND " + confExists
			} else {
				q += " AND NOT " + confExists
			}
		}
		if inClient != nil {
			if *inClient {
				q += " AND " + inExists
			} else {
				q += " AND NOT " + inExists
			}
		}
		var n int64
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatalf("count query: %v", err)
		}
		return n
	}

	f72 := int64(72)
	bTrue, bFalse := true, false

	unfilteredTotal, _ := getTotal("/api/v1/reputation?view=quests&faction=72")
	if unfilteredTotal != 700 {
		t.Fatalf("faction=72 unfiltered total = %d, want 700", unfilteredTotal)
	}

	// Cross-check against faction record counts (rep_quest_count / conflict_quest_count).
	fcode, fbody, _ := doRouter(t, store, cfg, "/api/v1/factions/72")
	if fcode != http.StatusOK {
		t.Fatalf("GET /api/v1/factions/72 status = %d", fcode)
	}
	ffields, _ := fbody["fields"].(map[string]any)
	if ffields["rep_quest_count"] != float64(700) || ffields["conflict_quest_count"] != float64(658) {
		t.Fatalf("faction 72 fields rep_quest_count=%v conflict_quest_count=%v, want 700 / 658", ffields["rep_quest_count"], ffields["conflict_quest_count"])
	}

	wantConf1 := sqlCount(&f72, &bTrue, nil)
	wantConf0 := sqlCount(&f72, &bFalse, nil)
	wantIn1 := sqlCount(&f72, nil, &bTrue)
	wantIn0 := sqlCount(&f72, nil, &bFalse)
	if wantConf1 != 658 || wantConf0 != 42 || wantConf1+wantConf0 != unfilteredTotal {
		t.Fatalf("SQL conflict partition = %d + %d (unfiltered %d), want 658 + 42 = 700", wantConf1, wantConf0, unfilteredTotal)
	}

	gotConf1, _ := getTotal("/api/v1/reputation?view=quests&faction=72&conflict=1")
	gotConfTrue, _ := getTotal("/api/v1/reputation?view=quests&faction=72&conflict=true")
	gotConf0, rows0 := getTotal("/api/v1/reputation?view=quests&faction=72&conflict=0")
	gotConfFalse, _ := getTotal("/api/v1/reputation?view=quests&faction=72&conflict=false")
	if gotConf1 != wantConf1 || gotConfTrue != wantConf1 {
		t.Fatalf("conflict=1/true totals = %d/%d, want %d", gotConf1, gotConfTrue, wantConf1)
	}
	if gotConf0 != wantConf0 || gotConfFalse != wantConf0 {
		t.Fatalf("conflict=0/false totals = %d/%d, want %d", gotConf0, gotConfFalse, wantConf0)
	}

	// Collect full ID sets across pages to verify disjointness and row flags.
	collectIDs := func(base string) map[int64]bool {
		t.Helper()
		out := map[int64]bool{}
		for page := 1; ; page++ {
			_, rows := getTotal(fmt.Sprintf("%s&page=%d&page_size=100", base, page))
			if len(rows) == 0 {
				break
			}
			for _, r := range rows {
				m := r.(map[string]any)
				out[int64(m["id"].(float64))] = true
			}
			if len(out) >= 10000 {
				t.Fatalf("pagination did not terminate for %s", base)
			}
		}
		return out
	}
	ids1 := collectIDs("/api/v1/reputation?view=quests&faction=72&conflict=1")
	ids0 := collectIDs("/api/v1/reputation?view=quests&faction=72&conflict=0")
	if int64(len(ids1)) != wantConf1 || int64(len(ids0)) != wantConf0 {
		t.Fatalf("collected ID counts = %d / %d, want %d / %d", len(ids1), len(ids0), wantConf1, wantConf0)
	}
	for id := range ids0 {
		if ids1[id] {
			t.Fatalf("quest ID %d appears in both conflict=1 and conflict=0", id)
		}
	}
	if _, ok := ids0[int64(rows0[0].(map[string]any)["id"].(float64))]; !ok {
		t.Fatal("conflict=0 sample row missing from collected conflict=0 IDs")
	}
	for _, r := range rows0 {
		if r.(map[string]any)["conflict"] != false {
			t.Fatalf("conflict=0 row has conflict != false: %v", r)
		}
	}

	gotIn1, rowsIn1 := getTotal("/api/v1/reputation?view=quests&faction=72&in_client=1")
	gotInTrue, _ := getTotal("/api/v1/reputation?view=quests&faction=72&in_client=true")
	gotIn0, _ := getTotal("/api/v1/reputation?view=quests&faction=72&in_client=0")
	gotInFalse, _ := getTotal("/api/v1/reputation?view=quests&faction=72&in_client=false")
	if gotIn1 != wantIn1 || gotInTrue != wantIn1 || gotIn0 != wantIn0 || gotInFalse != wantIn0 {
		t.Fatalf("in_client totals = 1:%d/%d 0:%d/%d, want SQL %d / %d", gotIn1, gotInTrue, gotIn0, gotInFalse, wantIn1, wantIn0)
	}
	for _, r := range rowsIn1 {
		if r.(map[string]any)["in_client"] != true {
			t.Fatalf("in_client=1 row has in_client != true: %v", r)
		}
	}

	// Sample >=10 IDs per non-empty filter value and verify directly in DB.
	sampleCheck := func(rows []any, wantPred string) {
		t.Helper()
		var ids []string
		for i, r := range rows {
			if i >= 10 {
				break
			}
			ids = append(ids, fmt.Sprint(int64(r.(map[string]any)["id"].(float64))))
		}
		if len(ids) < 10 {
			t.Fatalf("sample size %d < 10", len(ids))
		}
		q := `SELECT count(DISTINCT entity_id) FROM public.statements WHERE kind = 'quest' AND entity_id = ANY($1::text[]) AND ` + wantPred
		var n int
		if err := pool.QueryRow(ctx, q, ids).Scan(&n); err != nil {
			t.Fatalf("sample DB check: %v", err)
		}
		if n != len(ids) {
			t.Fatalf("DB sample predicate matched %d of %d IDs (%v)", n, len(ids), ids)
		}
	}
	sampleCheck(rowsIn1, `layer = 'client'`)
	// conflict=1 page 1 (10 rows) verified against qualifiers predicate:
	_, confPage1 := getTotal("/api/v1/reputation?view=quests&faction=72&conflict=1&page_size=50")
	sampleCheck(confPage1, `property = 'reputation_rewards' AND guid IN (SELECT guid FROM public.qualifiers WHERE qualifier = 'conflict_with_layer')`)

	// Global quests without faction filter: conflict=1 is a strict subset of 2,644.
	globalUnfiltered, _ := getTotal("/api/v1/reputation?view=quests")
	globalConf1, _ := getTotal("/api/v1/reputation?view=quests&conflict=1")
	globalConf0, _ := getTotal("/api/v1/reputation?view=quests&conflict=0")
	if globalUnfiltered != 2644 || globalConf1 <= 0 || globalConf1 >= globalUnfiltered {
		t.Fatalf("global totals unfiltered=%d conflict=1=%d, want conflict=1 in (0, %d)", globalUnfiltered, globalConf1, globalUnfiltered)
	}
	if globalConf1+globalConf0 != globalUnfiltered {
		t.Fatalf("global partition sum %d + %d != %d", globalConf1, globalConf0, globalUnfiltered)
	}
	gcode, gbody, _ := doRouter(t, store, cfg, "/api/v1/reputation?view=quests")
	if gcode != http.StatusOK || gbody["counts"] == nil {
		t.Fatalf("unfiltered global list missing counts object: %v", gbody["counts"])
	}
	_, fconfBody, _ := doRouter(t, store, cfg, "/api/v1/reputation?view=quests&faction=72&conflict=1")
	if _, hasCounts := fconfBody["counts"]; hasCounts {
		t.Fatal("filtered list must omit counts")
	}

	// Combined filters + OOR pagination + invalid param values.
	gotBoth, _ := getTotal("/api/v1/reputation?view=quests&faction=72&conflict=1&in_client=1")
	if gotBoth != wantConf1 {
		t.Fatalf("combined conflict=1&in_client=1 total = %d, want %d", gotBoth, wantConf1)
	}
	oorTotal, oorRows := getTotal("/api/v1/reputation?view=quests&faction=72&conflict=1&page=99999&page_size=50")
	if oorTotal != wantConf1 || len(oorRows) != 0 {
		t.Fatalf("OOR page total/rows = %d/%d, want %d/0", oorTotal, len(oorRows), wantConf1)
	}
	maxTotal, maxRows := getTotal(fmt.Sprintf("/api/v1/reputation?view=quests&faction=72&conflict=1&page=%d&page_size=50", int64(^uint64(0)>>1)))
	if maxTotal != wantConf1 || len(maxRows) != 0 {
		t.Fatalf("MaxInt64 page total/rows = %d/%d, want %d/0", maxTotal, len(maxRows), wantConf1)
	}
	for _, tc := range []struct{ param, wantErr string }{
		{"conflict=banana", "invalid_conflict"},
		{"conflict=2", "invalid_conflict"},
		{"in_client=banana", "invalid_in_client"},
		{"in_client=2", "invalid_in_client"},
	} {
		bcode, bbody, _ := doRouter(t, store, cfg, "/api/v1/reputation?view=quests&faction=72&"+tc.param)
		if bcode != http.StatusBadRequest || bbody["error"] != tc.wantErr {
			t.Fatalf("%s: status=%d error=%v, want 400 %s", tc.param, bcode, bbody["error"], tc.wantErr)
		}
	}

	// Warmup + p95 benchmark over 40 sequential requests.
	const target = "/api/v1/reputation?view=quests&faction=72&conflict=1"
	for i := 0; i < 3; i++ {
		getTotal(target)
	}
	h := newTestRouter(store, cfg)
	times := make([]time.Duration, 40)
	for i := 0; i < len(times); i++ {
		start := time.Now()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = req.WithContext(WithStore(req.Context(), store))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		times[i] = time.Since(start)
		if rec.Code != http.StatusOK {
			t.Fatalf("bench request %d status = %d", i, rec.Code)
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	p95 := times[int(float64(len(times))*0.95)-1]
	t.Logf("perf p95 over %d requests = %.2f ms (unfiltered f72=%d conflict_1=%d conflict_0=%d in_client_1=%d in_client_0=%d global_conf1=%d)",
		len(times), float64(p95.Microseconds())/1000.0, unfilteredTotal, gotConf1, gotConf0, gotIn1, gotIn0, globalConf1)
	if p95 >= 100*time.Millisecond {
		t.Fatalf("perf p95 = %v, want < 100ms", p95)
	}
}
