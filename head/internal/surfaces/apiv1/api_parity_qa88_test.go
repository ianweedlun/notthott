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
	"github.com/ianweedlun/notthott/head/internal/surfaces/events"
)

// qa88StubStore records Browse calls and returns deterministic rows per kind.
type qa88StubStore struct {
	*fixtureStore
	lastKind   string
	lastFilter oracle2.BrowseFilter
	calls      int
}

func (s *qa88StubStore) Browse(_ context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	s.lastKind = kind
	s.lastFilter = f
	s.calls++
	return oracle2.BrowseResult{
		Rows: []oracle2.BrowseRow{
			{ID: "101", Name: "Alpha"},
			{ID: "102", Name: "Beta"},
		},
		Total:    2,
		Page:     f.Page,
		PageSize: f.PageSize,
	}, nil
}

type qa88EventQuerier struct {
	recs []events.EventRecord
}

func (q *qa88EventQuerier) BuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.test", StatementCount: 123}, nil
}

func (q *qa88EventQuerier) Events(context.Context) ([]events.EventRecord, error) {
	return q.recs, nil
}

func (q *qa88EventQuerier) Event(_ context.Context, id string) (*events.EventRecord, error) {
	for i := range q.recs {
		if q.recs[i].ID == id {
			return &q.recs[i], nil
		}
	}
	return nil, nil
}

func (q *qa88EventQuerier) Statements(context.Context, string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

func qa88StubEvents() *qa88EventQuerier {
	recs := make([]events.EventRecord, 0, 23)
	for i := 1; i <= 23; i++ {
		id := strconv.Itoa(100 + i)
		name := ""
		if i <= 18 {
			name = fmt.Sprintf("Event %d", i)
		}
		fields := []oracle2.FieldRow{
			{Kind: "holiday", EntityID: id, Property: "name", ValueJSON: fmt.Sprintf("%q", name), Layer: "client", Source: "client:HolidayNames.Name_lang", TargetBuild: "1.60.1.test"},
			{Kind: "holiday", EntityID: id, Property: "duration", ValueJSON: "14", Layer: "client", Source: "client:Holidays.Duration_0", TargetBuild: "1.60.1.test"},
		}
		recs = append(recs, events.EventRecord{
			ID: id, Name: name, Duration: "14", DurationSet: true, Flags: 1, FlagsSet: true, Fields: fields,
		})
	}
	return &qa88EventQuerier{recs: recs}
}

func qa88DoGet(router http.Handler, ctx context.Context, target string) (*httptest.ResponseRecorder, map[string]any) {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if ctx != nil {
		req = req.WithContext(ctx)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec, m
}

func TestAPIParityQA88Hermetic(t *testing.T) {
	t.Run("items required level and subclass filters wire and echo", func(t *testing.T) {
		st := &qa88StubStore{fixtureStore: newFixtureStore()}
		router := platform.NewRouter(nil, Routes())
		ctx := WithStore(context.Background(), st)
		rec, m := qa88DoGet(router, ctx, "/api/v1/items?required_level_min=20&required_level_max=40&subclass=3&quality=3")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		filters, _ := m["filters"].(map[string]any)
		for k, want := range map[string]any{"required_level_min": float64(20), "required_level_max": float64(40), "subclass": "3", "quality": "3"} {
			if got := filters[k]; got != want {
				t.Errorf("filters[%s] = %#v, want %#v (all filters: %#v)", k, got, want, filters)
			}
		}
		if st.calls != 1 {
			t.Fatalf("Browse calls = %d, want 1", st.calls)
		}
	})

	t.Run("items invalid new filter params return 400 without Browse", func(t *testing.T) {
		for _, bad := range []string{
			"required_level_min=abc", "required_level_max=abc", "subclass=abc",
			"required_level_min=-1", "required_level_max=-2", "subclass=-1", "quality=abc",
		} {
			st := &qa88StubStore{fixtureStore: newFixtureStore()}
			router := platform.NewRouter(nil, Routes())
			rec, m := qa88DoGet(router, WithStore(context.Background(), st), "/api/v1/items?"+bad)
			if rec.Code != http.StatusBadRequest || m["error"] != "invalid_filters" {
				t.Fatalf("%s: status=%d error=%#v, want 400 invalid_filters", bad, rec.Code, m["error"])
			}
			if st.calls != 0 {
				t.Fatalf("%s: Browse called on invalid input", bad)
			}
		}
	})

	t.Run("spells list route and supported filters", func(t *testing.T) {
		st := &qa88StubStore{fixtureStore: newFixtureStore()}
		router := platform.NewRouter(nil, Routes())
		ctx := WithStore(context.Background(), st)
		rec, m := qa88DoGet(router, ctx, "/api/v1/spells?q=fire&power=Mana&rank=2")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		if st.lastKind != "spell" || st.lastFilter.Query != "fire" {
			t.Fatalf("Browse kind=%q query=%q, want spell/fire", st.lastKind, st.lastFilter.Query)
		}
		filters, _ := m["filters"].(map[string]any)
		if filters["power"] != "Mana" || fmt.Sprint(filters["rank"]) != "2" || filters["q"] != "fire" {
			t.Fatalf("filters echo = %#v", filters)
		}
		results, _ := m["results"].([]any)
		if len(results) != 2 {
			t.Fatalf("results len = %d, want 2", len(results))
		}
		first, _ := results[0].(map[string]any)
		if first["path"] != "/spells/101" {
			t.Fatalf("spell path = %#v, want /spells/101", first["path"])
		}
		if _, hasLevel := first["level"]; !hasLevel {
			t.Fatalf("spell row missing level key: %#v", first)
		}
		if _, hasCost := first["power_cost"]; !hasCost {
			t.Fatalf("spell row missing power_cost key: %#v", first)
		}

		for _, bad := range []string{"power=Nonsense", "rank=abc", "rank=-1"} {
			rec, m := qa88DoGet(router, ctx, "/api/v1/spells?"+bad)
			if rec.Code != http.StatusBadRequest || m["error"] != "invalid_filters" {
				t.Fatalf("spells %s: status=%d body=%s, want 400 invalid_filters", bad, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("item-sets list route uses item_set kind", func(t *testing.T) {
		st := &qa88StubStore{fixtureStore: newFixtureStore()}
		router := platform.NewRouter(nil, Routes())
		rec, m := qa88DoGet(router, WithStore(context.Background(), st), "/api/v1/item-sets?q=dusk")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		if st.lastKind != "item_set" || st.lastFilter.Query != "dusk" {
			t.Fatalf("Browse kind=%q query=%q, want item_set/dusk", st.lastKind, st.lastFilter.Query)
		}
		results, _ := m["results"].([]any)
		first, _ := results[0].(map[string]any)
		if first["path"] != "/item-sets/101" {
			t.Fatalf("item-set path = %#v, want /item-sets/101", first["path"])
		}
	})

	t.Run("events list and detail handlers", func(t *testing.T) {
		q := qa88StubEvents()
		router := platform.NewRouter(nil, Routes())
		ctx := events.WithQuerier(context.Background(), q)
		rec, m := qa88DoGet(router, ctx, "/api/v1/events")
		if rec.Code != http.StatusOK {
			t.Fatalf("events status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		if m["total"] != float64(23) || m["count"] != float64(23) {
			t.Fatalf("events total/count = %#v/%#v, want 23/23", m["total"], m["count"])
		}
		results, _ := m["results"].([]any)
		missing := 0
		for _, item := range results {
			row := item.(map[string]any)
			if row["name_missing"] == true {
				missing++
				if row["name"] != nil || row["display_name"] != "(name not available)" {
					t.Fatalf("nameless row = %#v", row)
				}
			}
			if row["build"] != "1.60.1.test" || row["layer"] != "client" {
				t.Fatalf("event provenance fields missing: %#v", row)
			}
		}
		if missing != 5 {
			t.Fatalf("name_missing count = %d, want 5", missing)
		}

		// Detail route for a known event returns 200 and full packed fields; unknown -> 404.
		idVal := results[0].(map[string]any)["id"]
		detPath := fmt.Sprintf("/api/v1/events/%v", idVal)
		rec, dm := qa88DoGet(router, ctx, detPath)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", detPath, rec.Code)
		}
		if dm["id"] != idVal {
			t.Fatalf("detail id = %#v, want %#v", dm["id"], idVal)
		}
		if rec, _ := qa88DoGet(router, ctx, "/api/v1/events/999999"); rec.Code != http.StatusNotFound {
			t.Fatalf("unknown event detail status = %d, want 404", rec.Code)
		}
		if rec, _ := qa88DoGet(router, ctx, "/api/v1/events/abc"); rec.Code != http.StatusBadRequest {
			t.Fatalf("non-numeric event detail status = %d, want 400", rec.Code)
		}
	})

	t.Run("OpenAPI documents new paths and items params", func(t *testing.T) {
		spec := loadSpecDoc()
		paths := spec["paths"].(map[string]any)
		for _, p := range []string{"/api/v1/spells", "/api/v1/item-sets", "/api/v1/events", "/api/v1/events/{eventId}"} {
			if _, ok := paths[p]; !ok {
				t.Errorf("OpenAPI missing path %s", p)
			}
		}
		itemsGet := paths["/api/v1/items"].(map[string]any)["get"].(map[string]any)
		paramNames := map[string]bool{}
		for _, raw := range itemsGet["parameters"].([]any) {
			pm := raw.(map[string]any)
			paramNames[pm["name"].(string)] = true
		}
		for _, want := range []string{"q", "quality", "slot", "level_min", "level_max", "class", "subclass", "required_level_min", "required_level_max"} {
			if !paramNames[want] {
				t.Errorf("/api/v1/items OpenAPI missing query parameter %q", want)
			}
		}
	})
}

func qa88HTMLTotal(t *testing.T, doc *goquery.Document) int64 {
	t.Helper()
	found := ""
	doc.Find("p.rmeta").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		txt := strings.Join(strings.Fields(s.Text()), " ")
		if strings.Contains(txt, "Showing") || strings.Contains(txt, "results") {
			found = txt
			return false
		}
		return true
	})
	re := regexp.MustCompile(`of ([0-9,]+) results`)
	if m := re.FindStringSubmatch(found); m != nil {
		n, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if strings.Contains(found, "0 results") {
		return 0
	}
	t.Fatalf("could not parse HTML total from %q", found)
	return 0
}

type qa88SimpleList struct {
	Total   int64 `json:"total"`
	Count   int   `json:"count"`
	Results []struct {
		ID   int64   `json:"id"`
		Name *string `json:"name"`
		Path string  `json:"path"`
	} `json:"results"`
}

func qa88Pairs(b qa88SimpleList) [][2]string {
	out := make([][2]string, 0, len(b.Results))
	for _, r := range b.Results {
		n := ""
		if r.Name != nil {
			n = *r.Name
		}
		out = append(out, [2]string{strconv.FormatInt(r.ID, 10), n})
	}
	return out
}

func TestAPIParityQA88LiveGate(t *testing.T) {
	_ = gatekit.ReadOnlyPool(t) // skips when NOTTHOTT_DSN unset
	base := gatekit.StartServer(t)

	// Served OpenAPI lists all new paths.
	code, raw := gatekit.RawGet(t, base, "/api/v1/openapi.json")
	if code != http.StatusOK {
		t.Fatalf("served openapi status = %d", code)
	}
	var servedSpec map[string]any
	if err := json.Unmarshal([]byte(raw), &servedSpec); err != nil {
		t.Fatal(err)
	}
	servedPaths := servedSpec["paths"].(map[string]any)
	for _, p := range []string{"/api/v1/spells", "/api/v1/item-sets", "/api/v1/events", "/api/v1/events/{eventId}"} {
		if _, ok := servedPaths[p]; !ok {
			t.Errorf("served OpenAPI missing %s", p)
		}
	}

	// --- Events parity ---
	type eventListBody struct {
		Total   int `json:"total"`
		Count   int `json:"count"`
		Results []struct {
			ID          any     `json:"id"`
			Name        *string `json:"name"`
			DisplayName string  `json:"display_name"`
			NameMissing bool    `json:"name_missing"`
			Path        string  `json:"path"`
			APIPath     string  `json:"api_path"`
		} `json:"results"`
	}
	var ev eventListBody
	gatekit.GetJSON(t, base, "/api/v1/events", &ev)
	htmlEvDoc := gatekit.GetHTML(t, base, "/events")
	htmlEvTotal := qa88HTMLTotal(t, htmlEvDoc)
	if ev.Total != 23 || ev.Count != 23 || htmlEvTotal != 23 || int64(ev.Total) != htmlEvTotal {
		t.Fatalf("events API total/count=%d/%d HTML=%d, want 23/23/23", ev.Total, ev.Count, htmlEvTotal)
	}
	nameMissing := 0
	for _, row := range ev.Results {
		if row.NameMissing {
			nameMissing++
			if row.Name != nil || row.DisplayName != "(name not available)" {
				t.Fatalf("unexpected nameless row: %+v", row)
			}
		}
		if c, _ := gatekit.RawGet(t, base, row.Path); c != http.StatusOK {
			t.Fatalf("HTML event detail %s status = %d, want 200", row.Path, c)
		}
		if c, _ := gatekit.RawGet(t, base, row.APIPath); c != http.StatusOK {
			t.Fatalf("API event detail %s status = %d, want 200", row.APIPath, c)
		}
	}
	if nameMissing != 5 {
		t.Fatalf("name_missing events = %d, want 5", nameMissing)
	}

	// --- Item sets parity ---
	var isets qa88SimpleList
	gatekit.GetJSON(t, base, "/api/v1/item-sets", &isets)
	isetDoc := gatekit.GetHTML(t, base, "/item-sets")
	isetHTMLTotal := qa88HTMLTotal(t, isetDoc)
	if isets.Total != isetHTMLTotal || isets.Total == 0 || isets.Count == 0 {
		t.Fatalf("item-sets API total %d vs HTML total %d", isets.Total, isetHTMLTotal)
	}
	qa88AssertSampleInHTML(t, isetHTMLBase, isetDoc, qa88Pairs(isets))

	// --- Spells parity (base + supported filters q, power, rank) ---
	var spells qa88SimpleList
	gatekit.GetJSON(t, base, "/api/v1/spells", &spells)
	spellDoc := gatekit.GetHTML(t, base, "/spells")
	spellHTMLTotal := qa88HTMLTotal(t, spellDoc)
	if spells.Total != spellHTMLTotal || spells.Total == 0 || spells.Count == 0 {
		t.Fatalf("spells API total %d vs HTML total %d", spells.Total, spellHTMLTotal)
	}
	qa88AssertSampleInHTML(t, spellHTMLBase, spellDoc, qa88Pairs(spells))
	for _, q := range []string{"q=fireball", "power=Mana", "rank=2", "power=Mana&rank=2"} {
		var got qa88SimpleList
		gatekit.GetJSON(t, base, "/api/v1/spells?"+q, &got)
		wantHTML := qa88HTMLTotal(t, gatekit.GetHTML(t, base, "/spells?"+q))
		if got.Total != wantHTML || got.Total == 0 {
			t.Fatalf("spells filter %q: API total %d != HTML total %d", q, got.Total, wantHTML)
		}
	}

	// --- Items HTML <-> API filter total parity ---
	itemQueries := []string{
		"required_level_min=60",
		"required_level_max=60",
		"subclass=3",
		"required_level_min=20&required_level_max=40",
		"class=9&quality=3&required_level_min=60",
		"q=sword",
	}
	itemTotals := map[string]int64{}
	for _, q := range itemQueries {
		var got struct {
			Total   int64          `json:"total"`
			Filters map[string]any `json:"filters"`
		}
		gatekit.GetJSON(t, base, "/api/v1/items?"+q, &got)
		wantHTML := qa88HTMLTotal(t, gatekit.GetHTML(t, base, "/items?"+q))
		itemTotals[q] = got.Total
		if got.Total != wantHTML {
			t.Fatalf("items filter %q: API total %d != HTML total %d", q, got.Total, wantHTML)
		}
		for k := range strings.SplitSeq(q, "&") {
			kv := strings.SplitN(k, "=", 2)
			if _, ok := got.Filters[kv[0]]; !ok {
				t.Fatalf("items filter %q: filters missing key %q (%#v)", q, kv[0], got.Filters)
			}
		}
		t.Logf("items parity %s -> total=%d (HTML=%d)", q, got.Total, wantHTML)
	}
	var baseItems struct {
		Total int64 `json:"total"`
	}
	gatekit.GetJSON(t, base, "/api/v1/items", &baseItems)
	if itemTotals["required_level_min=60"] >= baseItems.Total || itemTotals["class=9&quality=3&required_level_min=60"] >= itemTotals["required_level_min=60"] {
		t.Fatalf("filters did not narrow: base=%d req60=%d combo=%d", baseItems.Total, itemTotals["required_level_min=60"], itemTotals["class=9&quality=3&required_level_min=60"])
	}
	if c, raw := gatekit.RawGet(t, base, "/api/v1/items?required_level_min=abc"); c != http.StatusBadRequest || !strings.Contains(raw, "invalid_filters") {
		t.Fatalf("required_level_min=abc: status=%d body=%s, want 400 invalid_filters", c, raw)
	}
	if c, _ := gatekit.RawGet(t, base, "/api/v1/items?quality=abc"); c != http.StatusBadRequest {
		t.Fatalf("quality=abc status = %d, want 400", c)
	}

	// --- Perf p95 over 40 warm requests on required item queries ---
	for _, q := range []string{"class=9", "required_level_min=60", "class=9&required_level_min=60"} {
		path := "/api/v1/items?" + q
		gatekit.GetJSON(t, base, path, &qa88SimpleList{})
		durs := make([]time.Duration, 0, 40)
		for i := 0; i < 40; i++ {
			t0 := time.Now()
			gatekit.GetJSON(t, base, path, &qa88SimpleList{})
			durs = append(durs, time.Since(t0))
		}
		sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
		p95 := durs[37]
		t.Logf("perf %s: p50=%v p95=%v max=%v", path, durs[20], p95, durs[39])
		if p95 >= 100*time.Millisecond {
			t.Fatalf("p95 for %s = %v, want <100ms", path, p95)
		}
	}
}

const (
	isetHTMLBase  = "/item-sets"
	spellHTMLBase = "/spells"
)

// qa88AssertSampleInHTML checks >=10 sample IDs/names from the API list also appear
// with matching bracketed names on the first HTML browse page.
func qa88AssertSampleInHTML(t *testing.T, htmlBase string, doc *goquery.Document, pairs [][2]string) {
	t.Helper()
	matched := 0
	seenIDs := map[string]bool{}
	links := map[string]string{}
	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if strings.HasPrefix(href, htmlBase+"/") {
			id := strings.TrimPrefix(href, htmlBase+"/")
			if !strings.Contains(id, "/") {
				links[id] = strings.TrimSpace(s.Text())
			}
		}
	})
	for _, p := range pairs {
		if seenIDs[p[0]] {
			continue
		}
		seenIDs[p[0]] = true
		txt, ok := links[p[0]]
		if !ok {
			continue
		}
		if p[1] != "" && strings.Contains(txt, "["+p[1]+"]") {
			matched++
		}
	}
	if matched < 10 {
		t.Fatalf("only %d sample IDs/names matched HTML %s links (%d API rows checked)", matched, htmlBase, len(pairs))
	}
}
