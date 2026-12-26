package layerindex

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// filterFakeStore is a hermetic in-memory IndexStore implementing both the
// production SQL vendor-search hook and the union trainer hook with real
// pagination so tests exercise the exact handler pagination/filter contract.
type filterFakeStore struct {
	vendors  []oracle2.VendorIndexRow
	trainers []oracle2.TrainerIndexAPIRow
}

func (s *filterFakeStore) BuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612}, nil
}

func (s *filterFakeStore) VendorsIndex(_ context.Context, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error) {
	return s.VendorsIndexFiltered(context.Background(), "", page, pageSize)
}

func (s *filterFakeStore) VendorsIndexFiltered(_ context.Context, q string, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error) {
	var matched []oracle2.VendorIndexRow
	needle := strings.ToLower(strings.TrimSpace(q))
	for _, r := range s.vendors {
		if needle == "" || strings.Contains(strings.ToLower(nameOr(derefString(r.Name), r.NPCID)), needle) {
			matched = append(matched, r)
		}
	}
	total := int64(len(matched))
	start := (page - 1) * pageSize
	if start > len(matched) {
		start = len(matched)
	}
	end := start + pageSize
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (s *filterFakeStore) TrainersIndex(page, pageSize int) ([]oracle2.TrainerIndexRow, int64, error) {
	return nil, 0, nil
}

func (s *filterFakeStore) TrainersUnion(page, pageSize int) (*oracle2.TrainerIndexAPI, error) {
	if pageSize > 200 {
		pageSize = 200
	}
	total := int64(len(s.trainers))
	start := (page - 1) * pageSize
	if start > len(s.trainers) {
		start = len(s.trainers)
	}
	end := start + pageSize
	if end > len(s.trainers) {
		end = len(s.trainers)
	}
	api := &oracle2.TrainerIndexAPI{
		Kind: "trainer_index", Total: total, Page: page, PageSize: pageSize,
		Rows:        s.trainers[start:end],
		Attribution: map[string]string{"world:eglink": trainersAttribution()},
	}
	api.Groups.Union = total
	return api, nil
}

func makeVendors(n int) []oracle2.VendorIndexRow {
	out := make([]oracle2.VendorIndexRow, 0, n)
	for i := 1; i <= n; i++ {
		name := fmt.Sprintf("Vendor %d", i)
		if i%4 == 1 {
			name = fmt.Sprintf("Blacksmith %d", i)
		}
		out = append(out, oracle2.VendorIndexRow{NPCID: int64(1000 + i), Name: &name, EntriesCount: int64(i)})
	}
	return out
}

func makeTrainers(n int) []oracle2.TrainerIndexAPIRow {
	tiers := []string{"EG", "cjber", "EG+cjber"}
	out := make([]oracle2.TrainerIndexAPIRow, 0, n)
	for i := 1; i <= n; i++ {
		name := fmt.Sprintf("Trainer %d", i)
		if i%5 == 0 {
			name = fmt.Sprintf("Alchemy Master %d", i)
		}
		nm := name
		r := oracle2.TrainerIndexAPIRow{NPCID: int64(2000 + i), Name: &nm, EGRecorded: true}
		switch tiers[i%3] {
		case "EG":
			// EG only
		case "cjber":
			r.EGRecorded = false
			cls := "MAGE"
			r.CjberClass = &cls
		case "EG+cjber":
			cls := "ROGUE"
			r.CjberClass = &cls
		}
		out = append(out, r)
	}
	return out
}

func layerGetHX(handler http.HandlerFunc, store IndexStore, target string, hx bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(WithIndexStore(req.Context(), store))
	if hx {
		req.Header.Set("HX-Request", "true")
	}
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func counterText(doc *goquery.Document) string {
	return strings.Join(strings.Fields(doc.Find("p.rmeta").First().Text()), " ")
}

func TestIndexCountersMatchRenderedRows(t *testing.T) {
	// Small fixture: 3 items, page_size=2 -> 1-2 of 3 on page 1, 3-3 of 3 on page 2.
	smallVendors := &filterFakeStore{vendors: makeVendors(3)}
	for _, tc := range []struct {
		target string
		want   string
		rows   int
	}{
		{"/vendors?page_size=2", "Showing 1–2 of 3 results", 2},
		{"/vendors?page=2&page_size=2", "Showing 3–3 of 3 results", 1},
	} {
		rec := layerGet(handleVendors, smallVendors, tc.target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", tc.target, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		if got := counterText(doc); got != tc.want {
			t.Errorf("%s counter = %q, want %q", tc.target, got, tc.want)
		}
		if n := doc.Find("table.sources-table tbody tr").Length(); n != tc.rows {
			t.Errorf("%s rendered rows = %d, want %d", tc.target, n, tc.rows)
		}
	}

	// Realistic 68 rows at default page_size=60: 1-60 of 68, page 2 61-68 of 68.
	v68 := &filterFakeStore{vendors: makeVendors(68)}
	for _, tc := range []struct {
		target string
		want   string
		rows   int
	}{
		{"/vendors", "Showing 1–60 of 68 results", 60},
		{"/vendors?page=2&page_size=60", "Showing 61–68 of 68 results", 8},
	} {
		rec := layerGet(handleVendors, v68, tc.target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", tc.target, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		if got := counterText(doc); got != tc.want {
			t.Errorf("%s counter = %q, want %q", tc.target, got, tc.want)
		}
		if n := doc.Find("table.sources-table tbody tr").Length(); n != tc.rows {
			t.Errorf("%s rendered rows = %d, want %d", tc.target, n, tc.rows)
		}
	}

	// Trainers counter with default page_size=60 over 68 rows.
	t68 := &filterFakeStore{trainers: makeTrainers(68)}
	for _, tc := range []struct {
		target string
		want   string
		rows   int
	}{
		{"/trainers", "Showing 1–60 of 68 results", 60},
		{"/trainers?page=2&page_size=60", "Showing 61–68 of 68 results", 8},
	} {
		rec := layerGet(handleTrainers, t68, tc.target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", tc.target, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		if got := counterText(doc); got != tc.want {
			t.Errorf("%s counter = %q, want %q", tc.target, got, tc.want)
		}
		if n := doc.Find("table.sources-table tbody tr").Length(); n != tc.rows {
			t.Errorf("%s rendered rows = %d, want %d", tc.target, n, tc.rows)
		}
	}
}

func TestVendorsBfiltersAndSearch(t *testing.T) {
	store := &filterFakeStore{vendors: makeVendors(68)}
	rec := layerGet(handleVendors, store, "/vendors")
	if rec.Code != http.StatusOK {
		t.Fatalf("/vendors status = %d", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	form := doc.Find("form.bfilters").First()
	if form.Length() == 0 {
		t.Fatal("/vendors missing house form.bfilters")
	}
	if action, _ := form.Attr("action"); action != "/vendors" {
		t.Errorf("form action = %q, want /vendors", action)
	}
	if method, _ := form.Attr("method"); strings.ToLower(method) != "get" {
		t.Errorf("form method = %q, want get", method)
	}
	if hxget, _ := form.Attr("hx-get"); hxget != "/vendors" {
		t.Errorf("form hx-get = %q, want /vendors", hxget)
	}
	if target, _ := form.Attr("hx-target"); target != "#browse-results" {
		t.Errorf("form hx-target = %q, want #browse-results", target)
	}
	if form.Find(`input[type="hidden"][name="page"]`).Length() != 0 {
		t.Error("bfilters must never carry a hidden page input")
	}
	qInput := form.Find(`input[type="search"][name="q"]`)
	if qInput.Length() != 1 {
		t.Fatalf("vendors bfilters search input count = %d, want 1", qInput.Length())
	}
	if ph, _ := qInput.Attr("placeholder"); !strings.Contains(ph, "Vendor") {
		t.Errorf("vendors q placeholder = %q", ph)
	}
	// Unfiltered index has no select options without backing; vendors has q only.
	if form.Find("select option").Length() != 0 {
		// Any select options that exist must be backed; vendors may have 0 selects.
		t.Log("vendors optional select present")
	}

	// Search q: counter and rows both reflect filtered result, Clear filters present.
	frec := layerGet(handleVendors, store, "/vendors?q=Blacksmith&page_size=2")
	if frec.Code != http.StatusOK {
		t.Fatalf("filtered /vendors status = %d", frec.Code)
	}
	fdoc := semtest.ParseHTML(t, frec.Body.String())
	// 17 Blacksmith vendors total; page_size=2 -> page 1 shows 1-2 of 17.
	rows := fdoc.Find("table.sources-table tbody tr")
	if rows.Length() != 2 {
		t.Fatalf("filtered rows = %d, want 2", rows.Length())
	}
	rows.Each(func(_ int, s *goquery.Selection) {
		if !strings.Contains(strings.ToLower(s.Text()), "blacksmith") {
			t.Errorf("row %q does not match q=Blacksmith", s.Text())
		}
	})
	gotCounter := counterText(fdoc)
	if !strings.HasPrefix(gotCounter, "Showing 1–2 of ") || strings.Contains(gotCounter, "of 68") {
		t.Errorf("filtered counter = %q, want Showing 1–2 of 17 (not unfiltered 68)", gotCounter)
	}
	if !strings.Contains(gotCounter, "of 17") {
		t.Errorf("filtered counter = %q, want total 17", gotCounter)
	}
	clear := fdoc.Find(`form.bfilters a.bf-clear`).First()
	if clear.Length() == 0 || !strings.Contains(clear.Text(), "Clear filters") {
		t.Fatal("Clear filters link missing when q active")
	}
	// Next link preserves q and page_size and never clobbers them.
	nextHref, _ := fdoc.Find(`nav.pager a[rel="next"]`).Attr("href")
	if nextHref == "" {
		t.Fatal("expected Next link on filtered page 1")
	}
	u, err := url.Parse(nextHref)
	if err != nil || u.Query().Get("q") != "Blacksmith" || u.Query().Get("page_size") != "2" || u.Query().Get("page") != "2" {
		t.Errorf("Next href = %q, want page=2 page_size=2 q=Blacksmith", nextHref)
	}
	nrec := layerGet(handleVendors, store, nextHref)
	ndoc := semtest.ParseHTML(t, nrec.Body.String())
	if got := counterText(ndoc); got != "Showing 3–4 of 17 results" {
		t.Errorf("page 2 filtered counter = %q, want Showing 3–4 of 17", got)
	}

	// HX-Request returns only the #browse-results fragment (no <html> shell).
	hrec := layerGetHX(handleVendors, store, "/vendors?q=Blacksmith", true)
	hbody := hrec.Body.String()
	if strings.Contains(hbody, "<html") || !strings.Contains(hbody, `id="browse-results"`) {
		t.Errorf("HX response must be #browse-results fragment without <html>; got prefix %.120s", hbody)
	}
}

func TestTrainersBfiltersSearchTierAndNext(t *testing.T) {
	store := &filterFakeStore{trainers: makeTrainers(90)}
	rec := layerGet(handleTrainers, store, "/trainers")
	if rec.Code != http.StatusOK {
		t.Fatalf("/trainers status = %d", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	form := doc.Find("form.bfilters").First()
	if form.Length() == 0 {
		t.Fatal("/trainers missing house form.bfilters")
	}
	if action, _ := form.Attr("action"); action != "/trainers" {
		t.Errorf("trainers form action = %q, want /trainers", action)
	}
	if form.Find(`input[type="search"][name="q"]`).Length() != 1 {
		t.Fatal("trainers bfilters missing search q input")
	}
	sel := form.Find(`select[name="tier"]`)
	if sel.Length() != 1 {
		t.Fatal("trainers bfilters missing tier select")
	}
	// Collect real tier values rendered on the unfiltered rows.
	realTiers := map[string]int{}
	doc.Find("table.sources-table tbody tr").Each(func(_ int, s *goquery.Selection) {
		cells := s.Find("td")
		realTiers[strings.TrimSpace(cells.Eq(5).Text())]++
	})
	optCount := 0
	sel.Find("option").Each(func(_ int, o *goquery.Selection) {
		val, _ := o.Attr("value")
		if val == "" {
			return // "Any" option
		}
		optCount++
		if realTiers[val] == 0 {
			t.Errorf("tier option %q has no backing rows on page 1", val)
		}
	})
	if optCount == 0 {
		t.Fatal("tier select has no real tier options")
	}

	// Select every non-empty tier option: returned Tier cells and counter agree.
	sel.Find("option").Each(func(_ int, o *goquery.Selection) {
		val, _ := o.Attr("value")
		if val == "" {
			return
		}
		trec := layerGet(handleTrainers, store, "/trainers?tier="+url.QueryEscape(val))
		if trec.Code != http.StatusOK {
			t.Fatalf("tier=%s status = %d", val, trec.Code)
		}
		tdoc := semtest.ParseHTML(t, trec.Body.String())
		trs := tdoc.Find("table.sources-table tbody tr")
		if trs.Length() == 0 {
			t.Fatalf("tier=%s rendered 0 rows", val)
		}
		trs.Each(func(_ int, s *goquery.Selection) {
			gotTier := strings.TrimSpace(s.Find("td").Eq(5).Text())
			if gotTier != val {
				t.Errorf("tier=%s filter rendered row tier %q", val, gotTier)
			}
		})
		wantCounterPrefix := fmt.Sprintf("Showing 1–%d of ", trs.Length())
		if got := counterText(tdoc); !strings.HasPrefix(got, wantCounterPrefix) {
			t.Errorf("tier=%s counter = %q, want prefix %q", val, got, wantCounterPrefix)
		}
	})

	// Combined q + tier pagination: Next preserves q, tier, page_size and lands on matching rows.
	frec := layerGet(handleTrainers, store, "/trainers?q=Trainer&tier=EG&page_size=5")
	fdoc := semtest.ParseHTML(t, frec.Body.String())
	// Count total EG non-"Alchemy" rows in fixture for exact counter check.
	wantTotal := 0
	for i, r := range makeTrainers(90) {
		_ = i
		if trainerTierLabel(r) == "EG" && strings.Contains(strings.ToLower(derefString(r.Name)), "trainer") {
			wantTotal++
		}
	}
	if got := counterText(fdoc); got != fmt.Sprintf("Showing 1–5 of %d results", wantTotal) {
		t.Errorf("q+tier counter = %q, want Showing 1–5 of %d", got, wantTotal)
	}
	nextHref, _ := fdoc.Find(`nav.pager a[rel="next"]`).Attr("href")
	if nextHref == "" {
		t.Fatalf("expected Next link on q+tier page (wantTotal=%d)", wantTotal)
	}
	u, err := url.Parse(nextHref)
	if err != nil {
		t.Fatalf("Next href parse error: %v", err)
	}
	if u.Query().Get("q") != "Trainer" || u.Query().Get("tier") != "EG" || u.Query().Get("page") != "2" || u.Query().Get("page_size") != "5" {
		t.Errorf("trainers Next href = %q, missing q/tier/page_size params", nextHref)
	}
	nrec := layerGet(handleTrainers, store, nextHref)
	ndoc := semtest.ParseHTML(t, nrec.Body.String())
	if got := counterText(ndoc); got != fmt.Sprintf("Showing 6–10 of %d results", wantTotal) {
		t.Errorf("trainers filtered page 2 counter = %q, want Showing 6–10 of %d", got, wantTotal)
	}
	ndoc.Find("table.sources-table tbody tr").Each(func(_ int, s *goquery.Selection) {
		cells := s.Find("td")
		if !strings.Contains(strings.ToLower(cells.Eq(0).Text()), "trainer") || strings.TrimSpace(cells.Eq(5).Text()) != "EG" {
			t.Errorf("page 2 row does not satisfy q and tier filters: %q", s.Text())
		}
	})

	// Filter matching zero rows: 200 with honest filtered empty note, never "Showing 1–0" and never 503.
	zrec := layerGet(handleTrainers, store, "/trainers?q=zzzznotfound")
	if zrec.Code != http.StatusOK {
		t.Fatalf("zero-match filtered status = %d, want 200", zrec.Code)
	}
	zbody := zrec.Body.String()
	if strings.Contains(zbody, "Showing 1–0") || strings.Contains(zbody, "Showing 0–0") {
		t.Errorf("zero-match filter rendered broken Showing counter")
	}
	if !strings.Contains(zbody, "Clear filters") {
		t.Error("zero-match filtered page missing Clear filters link")
	}

	// Out-of-range page on a filtered result set keeps the 404 contract and filter-aware validHref.
	oor := layerGet(handleTrainers, store, "/trainers?q=Trainer&page=99999")
	if oor.Code != http.StatusNotFound {
		t.Errorf("filtered out-of-range status = %d, want 404", oor.Code)
	}
}

func TestLayerIndexRoutesKeepVendorDetailInRecords(t *testing.T) {
	patterns := map[string]bool{}
	for _, r := range Routes() {
		patterns[r.Method+" "+r.Pattern] = true
		if strings.HasPrefix(r.Pattern, "/vendors/") {
			t.Errorf("layerindex must not register vendor detail route %q (owned by records)", r.Pattern)
		}
	}
	if !patterns["GET /vendors"] || !patterns["GET /trainers"] || !patterns["GET /trainers/{id}"] {
		t.Errorf("layerindex routes changed unexpectedly: %v", patterns)
	}
}
