package apiv1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

type itemsClassStubStore struct {
	*fixtureStore
	lastKind   string
	lastFilter oracle2.BrowseFilter
	calls      int
}

func (s *itemsClassStubStore) Browse(_ context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	s.lastKind = kind
	s.lastFilter = f
	s.calls++
	return oracle2.BrowseResult{Rows: nil, Total: 0, Page: f.Page, PageSize: f.PageSize}, nil
}

func TestItemsClassFilterHermeticParams(t *testing.T) {
	newServer := func() (*itemsClassStubStore, http.Handler) {
		st := &itemsClassStubStore{fixtureStore: newFixtureStore()}
		router := platform.NewRouter(nil, Routes())
		return st, router
	}

	doGet := func(router http.Handler, st *itemsClassStubStore, target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = req.WithContext(WithStore(req.Context(), st))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Parse JSON body helper via map to avoid coupling to internal structs.
	decodeBody := func(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("decode body %q: %v", rec.Body.String(), err)
		}
		return m
	}

	t.Run("class parsed and echoed", func(t *testing.T) {
		st, router := newServer()
		rec := doGet(router, st, "/api/v1/items?class=9")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		if st.lastKind != "item" || st.lastFilter.Class != "9" {
			t.Fatalf("Browse kind/filter = %q/%q, want item Class=9", st.lastKind, st.lastFilter.Class)
		}
		m := decodeBody(t, rec)
		filters, ok := m["filters"].(map[string]any)
		if !ok || filters["class"] != "9" {
			t.Fatalf("filters = %#v, want class=9", m["filters"])
		}
	})

	t.Run("absent class leaves filter empty", func(t *testing.T) {
		st, router := newServer()
		rec := doGet(router, st, "/api/v1/items?quality=3")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if st.lastFilter.Class != "" {
			t.Fatalf("Class = %q, want empty", st.lastFilter.Class)
		}
		m := decodeBody(t, rec)
		filters := m["filters"].(map[string]any)
		if _, present := filters["class"]; present {
			t.Fatalf("filters should omit class when not set: %#v", filters)
		}
	})

	t.Run("leading zeros normalized like HTML", func(t *testing.T) {
		st, router := newServer()
		rec := doGet(router, st, "/api/v1/items?class=09")
		if rec.Code != http.StatusOK || st.lastFilter.Class != "9" {
			t.Fatalf("class=09: status=%d Class=%q, want 200 Class=9", rec.Code, st.lastFilter.Class)
		}
	})

	t.Run("combines with quality slot level", func(t *testing.T) {
		st, router := newServer()
		rec := doGet(router, st, "/api/v1/items?class=2&quality=3&slot=13&level_min=60")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
		}
		f := st.lastFilter
		if f.Class != "2" || f.Quality != "3" || f.Slot != "13" || f.LevelMin == nil || *f.LevelMin != 60 {
			t.Fatalf("parsed filter = %+v", f)
		}
		m := decodeBody(t, rec)
		filters := m["filters"].(map[string]any)
		if filters["class"] != "2" || filters["quality"] != "3" {
			t.Fatalf("filters echo = %#v", filters)
		}
	})

	t.Run("invalid class returns 400 invalid_filters", func(t *testing.T) {
		for _, bad := range []string{"abc", "-1", "1.5", "unknown"} {
			st, router := newServer()
			rec := doGet(router, st, "/api/v1/items?class="+bad)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("class=%s: status = %d, want 400 (%s)", bad, rec.Code, rec.Body.String())
			}
			if st.calls != 0 {
				t.Fatalf("class=%s: Browse called %d times on invalid input", bad, st.calls)
			}
			m := decodeBody(t, rec)
			if m["error"] != "invalid_filters" {
				t.Fatalf("class=%s: error = %#v, want invalid_filters", bad, m["error"])
			}
		}
	})

	t.Run("quality invalid message convention", func(t *testing.T) {
		st, router := newServer()
		rec := doGet(router, st, "/api/v1/items?quality=abc")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("quality=abc status = %d", rec.Code)
		}
		m := decodeBody(t, rec)
		errs, _ := m["errors"].([]any)
		if len(errs) != 1 || !strings.Contains(fmt.Sprint(errs[0]), "must be a whole number") {
			t.Fatalf("quality=abc errors = %#v", m["errors"])
		}
	})

	t.Run("class not applied to quests", func(t *testing.T) {
		st, router := newServer()
		rec := doGet(router, st, "/api/v1/quests?class=9")
		if rec.Code != http.StatusOK || st.lastFilter.Class != "" {
			t.Fatalf("quests?class=9 status=%d Class=%q, want 200 and Class empty", rec.Code, st.lastFilter.Class)
		}
	})
}

type itemsClassAPIBody struct {
	Total   int64          `json:"total"`
	Page    int            `json:"page"`
	Filters map[string]any `json:"filters"`
	Results []struct {
		ID        int64 `json:"id"`
		QualityID *int  `json:"quality_id"`
		ItemLevel *int  `json:"item_level"`
	} `json:"results"`
}

func TestItemsClassFilterLiveGate(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t) // skips when NOTTHOTT_DSN unset
	base := gatekit.StartServer(t)

	sqlClassTotal := func(classID string) int64 {
		var n int64
		err := pool.QueryRow(t.Context(), `
SELECT COUNT(*)::bigint
  FROM public.v_field_provenance v
  JOIN public.entities e ON e.kind = 'item' AND e.id = v.entity_id
 WHERE v.kind = 'item_detail' AND v.property = 'class_id'
   AND (v.value_json #>> '{}') = $1`, classID).Scan(&n)
		if err != nil {
			t.Fatalf("SQL class count: %v", err)
		}
		return n
	}

	wantClass9 := sqlClassTotal("9")
	if wantClass9 >= 32104 {
		t.Fatalf("SQL class=9 count = %d, expected < 32104", wantClass9)
	}

	var body itemsClassAPIBody
	gatekit.GetJSON(t, base, "/api/v1/items?class=9", &body)
	if body.Total != wantClass9 || body.Total >= 32104 {
		t.Fatalf("API class=9 total = %d, SQL predicate count = %d", body.Total, wantClass9)
	}
	if body.Filters["class"] != "9" {
		t.Fatalf("filters[class] = %#v, want \"9\"", body.Filters["class"])
	}
	if len(body.Results) == 0 {
		t.Fatal("class=9 returned 0 rows on page 1")
	}
	ids := make([]string, 0, len(body.Results))
	for _, r := range body.Results {
		ids = append(ids, strconv.FormatInt(r.ID, 10))
	}
	rows, err := pool.Query(t.Context(), `
SELECT entity_id, (value_json #>> '{}')
  FROM public.v_field_provenance
 WHERE kind = 'item_detail' AND property = 'class_id' AND entity_id = ANY($1::text[])`, ids)
	if err != nil {
		t.Fatalf("check page item classes: %v", err)
	}
	gotCls := map[string]string{}
	for rows.Next() {
		var id, cls string
		if err := rows.Scan(&id, &cls); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		gotCls[id] = cls
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if gotCls[id] != "9" {
			t.Fatalf("item %s class_id = %q, want 9", id, gotCls[id])
		}
	}

	// HTML <-> API parity: HTML /items?class=9 uses Item class select (name="class").
	htmlTotalFor := func(path string) int64 {
		doc := gatekit.GetHTML(t, base, path)
		rmeta := ""
		doc.Find("p.rmeta").EachWithBreak(func(_ int, s *goquery.Selection) bool {
			txt := strings.Join(strings.Fields(s.Text()), " ")
			if strings.Contains(txt, "Showing") || strings.Contains(txt, "results matching") {
				rmeta = txt
				return false
			}
			return true
		})
		reTotal := regexp.MustCompile(`of ([0-9,]+) results`)
		m := reTotal.FindStringSubmatch(rmeta)
		if m == nil {
			if strings.Contains(rmeta, "0 results matching these filters") {
				return 0
			}
			t.Fatalf("could not parse HTML total from %q", rmeta)
		}
		n, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	htmlTotal := htmlTotalFor("/items?class=9")
	if htmlTotal != body.Total {
		t.Fatalf("HTML class=9 total %d != API total %d", htmlTotal, body.Total)
	}

	// Combined filters narrow monotonically and agree with SQL predicate count.
	var q3, l60, cQuality, cLevel, combo itemsClassAPIBody
	gatekit.GetJSON(t, base, "/api/v1/items?quality=3", &q3)
	gatekit.GetJSON(t, base, "/api/v1/items?level_min=60", &l60)
	gatekit.GetJSON(t, base, "/api/v1/items?class=9&quality=3", &cQuality)
	gatekit.GetJSON(t, base, "/api/v1/items?class=9&level_min=60", &cLevel)
	if cQuality.Total > q3.Total || cQuality.Total > body.Total || cQuality.Total >= body.Total {
		t.Fatalf("class+quality total %d not monotonically narrowed (q3=%d class9=%d)", cQuality.Total, q3.Total, body.Total)
	}
	if cLevel.Total > l60.Total || cLevel.Total > body.Total || cLevel.Total >= body.Total {
		t.Fatalf("class+level_min total %d not monotonically narrowed (l60=%d class9=%d)", cLevel.Total, l60.Total, body.Total)
	}

	start := time.Now()
	gatekit.GetJSON(t, base, "/api/v1/items?class=9&quality=3&level_min=60", &combo)
	comboDur := time.Since(start)
	if combo.Total <= 0 || combo.Total > cQuality.Total || combo.Total > cLevel.Total || combo.Total >= body.Total {
		t.Fatalf("combined total %d out of expected bounds (cQuality=%d cLevel=%d base=%d)", combo.Total, cQuality.Total, cLevel.Total, body.Total)
	}
	if comboDur >= 200*time.Millisecond {
		t.Fatalf("combined class+quality+level_min took %v, want <200ms", comboDur)
	}
	var sqlCombo int64
	if err := pool.QueryRow(t.Context(), `
SELECT COUNT(*)::bigint
  FROM public.v_field_provenance c
  JOIN public.v_field_provenance q ON q.kind = 'item' AND q.entity_id = c.entity_id AND q.property = 'quality'
  JOIN public.v_field_provenance il ON il.kind = 'item' AND il.entity_id = c.entity_id AND il.property = 'item_level'
  JOIN public.entities e ON e.kind = 'item' AND e.id = c.entity_id
 WHERE c.kind = 'item_detail' AND c.property = 'class_id' AND (c.value_json #>> '{}') = '9'
   AND (q.value_json #>> '{}') = '3'
   AND (il.value_json #>> '{}') ~ '^-?[0-9]+$' AND (il.value_json #>> '{}')::int >= 60`).Scan(&sqlCombo); err != nil {
		t.Fatal(err)
	}
	if combo.Total != sqlCombo {
		t.Fatalf("combined total %d != SQL predicate count %d", combo.Total, sqlCombo)
	}

	// Additional combined-filter shapes from BLESS timeout evidence: all must return
	// HTTP 200 well inside budget and match HTML totals (including honest zero).
	for _, q := range []string{"class=9&level_min=20&level_max=60", "quality=3&slot=13&class=9"} {
		t0 := time.Now()
		var got itemsClassAPIBody
		gatekit.GetJSON(t, base, "/api/v1/items?"+q, &got)
		dur := time.Since(t0)
		if want := htmlTotalFor("/items?" + q); got.Total != want {
			t.Fatalf("combo %s API total %d != HTML total %d", q, got.Total, want)
		}
		if dur >= 500*time.Millisecond {
			t.Fatalf("combo %s took %v, want <500ms", q, dur)
		}
	}

	// Invalid class on live server matches 400 validation convention.
	code, raw := gatekit.RawGet(t, base, "/api/v1/items?class=abc")
	if code != http.StatusBadRequest || !strings.Contains(raw, "invalid_filters") {
		t.Fatalf("live class=abc: status=%d body=%s", code, raw)
	}

	// p95 latency over >=30 sequential requests for ?class=9 (warm up once first).
	gatekit.GetJSON(t, base, "/api/v1/items?class=9", &itemsClassAPIBody{})
	const samples = 40
	durs := make([]time.Duration, 0, samples)
	for i := 0; i < samples; i++ {
		t0 := time.Now()
		gatekit.GetJSON(t, base, "/api/v1/items?class=9", &itemsClassAPIBody{})
		durs = append(durs, time.Since(t0))
	}
	sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
	p95 := durs[int(float64(samples)*0.95)-1]
	t.Logf("perf /api/v1/items?class=9: n=%d p50=%v p95=%v max=%v; total=%d html_total=%d", samples, durs[samples/2], p95, durs[samples-1], body.Total, htmlTotal)
	if p95 >= 100*time.Millisecond {
		t.Fatalf("p95 = %v, want <100ms", p95)
	}
}
