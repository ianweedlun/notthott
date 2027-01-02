package layerindex

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type stubIndexStore struct {
	meta         oracle2.BuildMeta
	vendorRows   []oracle2.VendorIndexRow
	vendorTotal  int64
	vendorErr    error
	trainerRows  []oracle2.TrainerIndexRow
	trainerTotal int64
	trainerErr   error
}

func (s *stubIndexStore) BuildMeta(context.Context) (oracle2.BuildMeta, error) { return s.meta, nil }

func (s *stubIndexStore) VendorsIndex(_ context.Context, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error) {
	if (page-1)*pageSize < 0 {
		return nil, 0, errors.New("ERROR: OFFSET must not be negative (SQLSTATE 2201X)")
	}
	if s.vendorErr != nil {
		return nil, 0, s.vendorErr
	}
	// Realistic stub: pages past the last page return zero rows while the true
	// total is still reported, as the live query does.
	if s.vendorTotal > 0 && int64(page) > int64(indexLastPage(s.vendorTotal, pageSize)) {
		return nil, s.vendorTotal, nil
	}
	if s.vendorTotal == 0 {
		return nil, 0, nil
	}
	return s.vendorRows, s.vendorTotal, nil
}

func (s *stubIndexStore) TrainersIndex(page, pageSize int) ([]oracle2.TrainerIndexRow, int64, error) {
	if (page-1)*pageSize < 0 {
		return nil, 0, errors.New("ERROR: OFFSET must not be negative (SQLSTATE 2201X)")
	}
	if s.trainerErr != nil {
		return nil, 0, s.trainerErr
	}
	if s.trainerTotal > 0 && int64(page) > int64(indexLastPage(s.trainerTotal, pageSize)) {
		return nil, s.trainerTotal, nil
	}
	if s.trainerTotal == 0 {
		return nil, 0, nil
	}
	return s.trainerRows, s.trainerTotal, nil
}

func strp(s string) *string { return &s }

func newLayerStore() *stubIndexStore {
	return &stubIndexStore{
		meta:        oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		vendorTotal: 120, // page size 60 -> last page 2
		vendorRows: []oracle2.VendorIndexRow{
			{NPCID: 10, Name: strp("Susan"), EntriesCount: 4, DistinctItems: 3, Layer: "world:eglink"},
		},
		trainerTotal: 120, // page size 60 -> last page 2
		trainerRows: []oracle2.TrainerIndexRow{
			{NPCID: 1430, Name: "Tomas", TrainerType: "cooking", ServicesCount: 3, PositionsCnt: 1, Layer: "world:eglink"},
		},
	}
}

func layerGet(handler http.HandlerFunc, store IndexStore, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(WithIndexStore(req.Context(), store))
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func TestIndexOutOfRangeReturnsHonest404(t *testing.T) {
	store := newLayerStore()
	cases := []struct {
		name       string
		handler    http.HandlerFunc
		base       string
		emptyText  string
		rowText    string
		validHref  string
		unavailKey string
	}{
		{"trainers", handleTrainers, "/trainers", "No trainers in this index", "[Tomas]", "/trainers?page=2&page_size=60", "trainer_layer_unavailable"},
		{"vendors", handleVendors, "/vendors", "No vendors in this index", "[Susan]", "/vendors?page=2&page_size=60", "vendor_layer_unavailable"},
	}
	for _, tc := range cases {
		rec := layerGet(tc.handler, store, tc.base+"?page=99999")
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s page=99999 status = %d, want 404", tc.name, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "requested page 99999 is beyond the last page 2") {
			t.Errorf("%s out-of-range missing explicit page/last-page wording", tc.name)
		}
		if strings.Contains(body, "the export holds none of this kind") || strings.Contains(body, tc.emptyText) {
			t.Errorf("%s out-of-range emitted a false empty state", tc.name)
		}
		doc := semtest.ParseHTML(t, body)
		href, _ := doc.Find("a.link-primary").First().Attr("href")
		if href != tc.validHref {
			t.Errorf("%s out-of-range link href = %q, want %q", tc.name, href, tc.validHref)
		}
		lrec := layerGet(tc.handler, store, href)
		if lrec.Code != http.StatusOK {
			t.Errorf("%s valid-page link %s status = %d, want 200", tc.name, href, lrec.Code)
		}
		if !strings.Contains(lrec.Body.String(), tc.rowText) {
			t.Errorf("%s valid-page link did not render the index rows", tc.name)
		}

		// page=1 valid-page non-regression.
		okRec := layerGet(tc.handler, store, tc.base)
		if okRec.Code != http.StatusOK {
			t.Errorf("%s page=1 status = %d, want 200", tc.name, okRec.Code)
		}
		if !strings.Contains(okRec.Body.String(), tc.rowText) {
			t.Errorf("%s page=1 missing row", tc.name)
		}

		// total=0 edge: out-of-range links page 1 (the only valid page).
		empty := &stubIndexStore{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}}
		zrec := layerGet(tc.handler, empty, tc.base+"?page=99999")
		if zrec.Code != http.StatusNotFound {
			t.Errorf("%s page=99999 (total=0) status = %d, want 404", tc.name, zrec.Code)
		}
		zbody := zrec.Body.String()
		if !strings.Contains(zbody, "requested page 99999 is beyond the last page 1") {
			t.Errorf("%s total=0 out-of-range missing explicit page/last-page wording", tc.name)
		}
		if strings.Contains(zbody, "the export holds none of this kind") {
			t.Errorf("%s total=0 out-of-range emitted the false empty state", tc.name)
		}
		zdoc := semtest.ParseHTML(t, zbody)
		zhref, _ := zdoc.Find("a.link-primary").First().Attr("href")
		wantZHref := tc.base + "?page=1&page_size=60"
		if zhref != wantZHref {
			t.Errorf("%s total=0 out-of-range link href = %q, want %q", tc.name, zhref, wantZHref)
		}
		// The page-1 link lands on the existing honest unavailable state (not 404).
		zpage1 := layerGet(tc.handler, empty, zhref)
		if zpage1.Code != http.StatusServiceUnavailable {
			t.Errorf("%s total=0 page=1 status = %d, want existing 503 unavailable", tc.name, zpage1.Code)
		}
		if !strings.Contains(zpage1.Body.String(), tc.unavailKey) {
			t.Errorf("%s total=0 page=1 missing %s note", tc.name, tc.unavailKey)
		}
	}
}

func TestIndexMalformedOrBelowRangePageStillDefaultsToOne(t *testing.T) {
	store := newLayerStore()
	cases := []struct {
		name    string
		handler http.HandlerFunc
		target  string
	}{
		{"trainers page=0", handleTrainers, "/trainers?page=0"},
		{"trainers page=-1", handleTrainers, "/trainers?page=-1"},
		{"vendors page=0", handleVendors, "/vendors?page=0"},
		{"vendors page=-1", handleVendors, "/vendors?page=-1"},
	}
	for _, tc := range cases {
		rec := layerGet(tc.handler, store, tc.target)
		if rec.Code != http.StatusOK {
			t.Errorf("%s status = %d, want 200 (existing default-to-page-1 handling preserved)", tc.name, rec.Code)
		}
	}
}

func TestIndexMaxInt64AndLayerUnavailableDistinct(t *testing.T) {
	store := newLayerStore()
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		base    string
	}{
		{"trainers", handleTrainers, "/trainers"},
		{"vendors", handleVendors, "/vendors"},
	} {
		for _, p := range []string{"9223372036854775807", "153722867280912932"} {
			rec := layerGet(tc.handler, store, tc.base+"?page="+p)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("%s page=%s status = %d, want 404", tc.name, p, rec.Code)
			}
			body := rec.Body.String()
			if strings.Contains(body, "OFFSET must not be negative") || strings.Contains(body, "SQLSTATE") {
				t.Errorf("%s page=%s leaked SQL/driver text", tc.name, p)
			}
			if !strings.Contains(body, "requested page "+p+" is beyond the last page 2") {
				t.Errorf("%s page=%s missing requested-page wording", tc.name, p)
			}
		}

		// MaxInt64+1 falls back to page 1 (layerindex existing non-integer handling).
		if ok := layerGet(tc.handler, store, tc.base+"?page=9223372036854775808"); ok.Code != http.StatusOK {
			t.Errorf("%s page=MaxInt64+1 status = %d, want 200", tc.name, ok.Code)
		}
	}

	// Honest service outage: when vendor layer is genuinely unavailable (error),
	// even MaxInt64 returns 503 vendor_layer_unavailable, never a manufactured 404.
	outage := &stubIndexStore{
		meta:      oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		vendorErr: errors.New("vendor layer missing"),
	}
	vout := layerGet(handleVendors, outage, "/vendors?page=9223372036854775807")
	if vout.Code != http.StatusServiceUnavailable {
		t.Fatalf("vendors outage page=MaxInt64 status = %d, want 503", vout.Code)
	}
	if !strings.Contains(vout.Body.String(), "vendor_layer_unavailable") {
		t.Error("vendors outage missing vendor_layer_unavailable")
	}
}

// unionStubStore exercises the production trainerUnionStore branch and fails
// loudly if handleTrainers falls back to the legacy thin TrainersIndex method.
type unionStubStore struct {
	meta         oracle2.BuildMeta
	api          *oracle2.TrainerIndexAPI
	err          error
	legacyCalled bool
}

func (s *unionStubStore) BuildMeta(context.Context) (oracle2.BuildMeta, error) { return s.meta, nil }

func (s *unionStubStore) VendorsIndex(context.Context, int, int) ([]oracle2.VendorIndexRow, int64, error) {
	return nil, 0, nil
}

func (s *unionStubStore) TrainersIndex(int, int) ([]oracle2.TrainerIndexRow, int64, error) {
	s.legacyCalled = true
	return nil, 0, errors.New("legacy thin TrainersIndex must not be used")
}

func (s *unionStubStore) TrainersUnion(int, int) (*oracle2.TrainerIndexAPI, error) {
	return s.api, s.err
}

func TestTrainersUnionIndexColumnsAndTiers(t *testing.T) {
	khelden, egName, bothName := "Khelden Bremen", "Recorded Only", "Both Tiers"
	mage, rogue := "MAGE", "ROGUE"
	svc := int64(7)
	lastSeen := "2026-12-20"
	api := &oracle2.TrainerIndexAPI{
		Kind: "trainer_index", Total: 423, Page: 1, PageSize: 60,
		Attribution: map[string]string{
			"world:eglink": "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0.",
			"annot:cjber":  "Data from cjber SkillUp Forever & Tweaks Forever (GPL-3.0-or-later; CMaNGOS classic-db server-derived, low confidence).",
		},
		Rows: []oracle2.TrainerIndexAPIRow{
			{NPCID: 198, Name: &khelden, EGRecorded: false, CjberClass: &mage, CjberSetIDs: []int64{1, 3}, Layers: []string{"annot:cjber"}},
			{NPCID: 223, Name: &egName, EGRecorded: true, ServicesCount: &svc, LastSeen: &lastSeen, CjberSetIDs: []int64{}, Layers: []string{"world:eglink"}},
			{NPCID: 927, Name: &bothName, EGRecorded: true, ServicesCount: &svc, CjberClass: &rogue, CjberSetIDs: []int64{2}, Layers: []string{"world:eglink", "annot:cjber"}},
		},
	}
	api.Groups.Recorded = 15
	api.Groups.ClassTrainers = 222
	api.Groups.TrainerSets.Sets = 51
	api.Groups.TrainerSets.NPCs = 216
	api.Groups.CjberUnion = 417
	api.Groups.Union = 423
	api.Groups.Overlap = 21
	api.Groups.EgCjberOverlap = 9

	store := &unionStubStore{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, api: api}
	rec := layerGet(handleTrainers, store, "/trainers")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if store.legacyCalled {
		t.Fatal("handler called legacy thin TrainersIndex instead of union query")
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	var headers []string
	doc.Find("table.sources-table thead th").Each(func(_ int, s *goquery.Selection) {
		headers = append(headers, strings.TrimSpace(s.Text()))
	})
	wantHeaders := []string{"Trainer", "Class", "Sets", "Last seen"}
	if strings.Join(headers, "|") != strings.Join(wantHeaders, "|") {
		t.Errorf("headers = %v, want %v", headers, wantHeaders)
	}

	rows := doc.Find("table.sources-table tbody tr")
	if rows.Length() != 3 {
		t.Fatalf("tbody rows = %d, want 3", rows.Length())
	}
	wantTiers := []string{"cjber", "EG", "EG+cjber"}
	wantLastSeen := []string{"Not observed", "2026-12-20", "Not observed"}
	wantClass := []string{"Mage", "Not recorded", "Rogue"}
	wantHrefs := []string{"/trainers/198", "/trainers/223", "/trainers/927"}
	for i := 0; i < rows.Length(); i++ {
		r := rows.Eq(i)
		cells := r.Find("td")
		if cells.Length() != len(wantHeaders) {
			t.Errorf("row %d td count = %d, want %d", i, cells.Length(), len(wantHeaders))
		}
		href, _ := cells.Eq(0).Find("a").First().Attr("href")
		if href != wantHrefs[i] {
			t.Errorf("row %d href = %q, want %q (API npc_id order)", i, href, wantHrefs[i])
		}
		tier, _ := r.Attr("data-tier")
		if tier != wantTiers[i] {
			t.Errorf("row %d data-tier = %q, want %q", i, tier, wantTiers[i])
		}
		if strings.TrimSpace(cells.Eq(3).Text()) != wantLastSeen[i] {
			t.Errorf("row %d Last seen = %q, want %q", i, strings.TrimSpace(cells.Eq(3).Text()), wantLastSeen[i])
		}
		if wantLastSeen[i] == "Not observed" {
			ph := cells.Eq(3).Find("span.miss-txt")
			if ph.Length() != 1 || strings.TrimSpace(ph.Text()) != "Not observed" {
				t.Errorf("row %d Last seen missing muted 'Not observed' placeholder span", i)
			}
		}
		// S4 A: held all-caps class strings render Title Case; an empty class
		// renders the muted "Not recorded" placeholder instead of an em dash.
		if got := strings.TrimSpace(cells.Eq(1).Text()); got != wantClass[i] {
			t.Errorf("row %d Class = %q, want %q", i, got, wantClass[i])
		}
		if wantClass[i] == "Not recorded" {
			ph := cells.Eq(1).Find("span.miss-txt")
			if ph.Length() != 1 || strings.TrimSpace(ph.Text()) != "Not recorded" {
				t.Errorf("row %d Class missing muted 'Not recorded' placeholder span", i)
			}
		}
		for j := 0; j < cells.Length(); j++ {
			if strings.Contains(cells.Eq(j).Text(), "world:eglink") {
				t.Errorf("row %d cell %d renders world:eglink: %q", i, j, cells.Eq(j).Text())
			}
		}
	}
	firstCells := rows.Eq(0).Find("td")
	if got := strings.TrimSpace(firstCells.Eq(0).Text()); got != "[Khelden Bremen]#198" {
		t.Errorf("first row name cell = %q, want [Khelden Bremen]#198", got)
	}
	if n := firstCells.Eq(0).Find(`a[href="/trainers/198"]`).Length(); n != 1 {
		t.Errorf("first row name link count = %d, want 1", n)
	}
	if got := strings.TrimSpace(firstCells.Eq(0).Find("span.id-inline").Text()); got != "#198" {
		t.Errorf("first row id-inline span = %q, want #198", got)
	}
	if got := strings.TrimSpace(firstCells.Eq(1).Text()); got != "Mage" {
		t.Errorf("first row Class = %q, want Mage", got)
	}
	if got := strings.TrimSpace(firstCells.Eq(2).Text()); got != "2" {
		t.Errorf("first row Sets = %q, want 2", got)
	}

	lead := strings.TrimSpace(doc.Find("p.sources-lead").Text())
	wantLead := "423 trainers — 222 class trainers and 216 profession-set trainers (counts overlap)."
	if lead != wantLead {
		t.Errorf("lead = %q, want %q", lead, wantLead)
	}
	for _, forbidden := range []string{"423 trainers recorded by players through EG Link", "not part of this thin index"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("forbidden string %q still present", forbidden)
		}
	}
	// Tier filter option VALUES stay identical to the API tier keys; the
	// visible labels are plain English (no contributor username).
	var tierVals []string
	doc.Find(`form.bfilters select[name="tier"] option`).Each(func(_ int, o *goquery.Selection) {
		v, _ := o.Attr("value")
		tierVals = append(tierVals, v)
		if strings.Contains(strings.ToLower(o.Text()), "cjber") {
			t.Errorf("visible tier option label leaks cjber: %q", o.Text())
		}
	})
	if got := strings.Join(tierVals, "|"); got != "|EG|EG+cjber|cjber" {
		t.Errorf("tier option values = %q, want |EG|EG+cjber|cjber", got)
	}
	if strings.Count(body, "[Khelden Bremen]") != 1 {
		t.Errorf("linked name [Khelden Bremen] rendered %d times, want 1", strings.Count(body, "[Khelden Bremen]"))
	}

	// Provenance/attribution moved into the collapsed counting drawer: zero
	// layer/licence strings visible outside <details>, all preserved inside.
	visDoc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse trainers html: %v", err)
	}
	if visDoc.Find("nav.site-nav").Length() != 1 || visDoc.Find("footer").Length() < 1 {
		t.Fatalf("trainers shell chrome missing nav.site-nav or footer")
	}
	visDoc.Find("details, script, style, nav.site-nav, footer").Remove()
	visible := visDoc.Find("body").First().Text()
	for _, banned := range []string{"world:", "annot:", "Data from", "CC BY", "cjber", "EG Link", "union", "1.60.", "EG services"} {
		if strings.Contains(visible, banned) {
			t.Errorf("/trainers still renders %q outside <details>: %s", banned, visible)
		}
	}
	drawer := detailsDrawerText(t, doc, "How this is counted")
	for _, want := range []string{
		"Data from", "CC BY 4.0", "GPL-3.0-or-later", "world:eglink", "annot:cjber", "Pinned build 1.60.1.71619.",
		"423 trainers across the EG Link and cjber union (build 1.60.1.71619): 15 EG-recorded, 222 class trainers, 216 set NPCs in 51 sets, 423 union (21 class/set overlap, 9 EG and cjber overlap). Class and set counts are class-level, not per-NPC; the cjber tier is server-derived, low confidence.",
		"EG services", "Tier",
	} {
		if !strings.Contains(drawer, want) {
			t.Errorf("/trainers counting drawer missing %q", want)
		}
	}
	detailItems := doc.Find("details.li-details .li-detail-list .li-detail-item")
	if detailItems.Length() != 3 {
		t.Fatalf("/trainers drawer detail items = %d, want 3", detailItems.Length())
	}
	firstItem := detailItems.Eq(0)
	if got := strings.TrimSpace(firstItem.Find(".li-detail-name").Text()); got != "Khelden Bremen" {
		t.Errorf("/trainers drawer detail item 0 name = %q, want Khelden Bremen", got)
	}
	var detailRow0 []string
	firstItem.Find("dl.li-kv dt, dl.li-kv dd").Each(func(_ int, s *goquery.Selection) { detailRow0 = append(detailRow0, strings.TrimSpace(s.Text())) })
	if got := strings.Join(detailRow0, "|"); got != "EG services|—|Tier|cjber" {
		t.Errorf("/trainers drawer detail item 0 pairs = %q, want EG services|—|Tier|cjber", got)
	}
	if n := doc.Find("details.li-details table.li-detail-table").Length(); n != 0 {
		t.Errorf("/trainers drawer still renders %d multi-column li-detail-table(s)", n)
	}
}

func TestVendorsIndexNonRegression(t *testing.T) {
	vis, src := int64(5), int64(2)
	store := &stubIndexStore{
		meta:        oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		vendorTotal: 1,
		vendorRows: []oracle2.VendorIndexRow{
			{NPCID: 10, Name: strp("Susan"), EntriesCount: 4, DistinctItems: 3, Visits: &vis, Sources: &src, LastSeen: strp("2026-12-19"), Layer: "world:eglink"},
		},
	}
	rec := layerGet(handleVendors, store, "/vendors")
	if rec.Code != http.StatusOK {
		t.Fatalf("/vendors status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	var headers []string
	doc.Find("table.sources-table thead th").Each(func(_ int, s *goquery.Selection) {
		headers = append(headers, strings.TrimSpace(s.Text()))
	})
	wantHeaders := []string{"Vendor", "Items"}
	if strings.Join(headers, "|") != strings.Join(wantHeaders, "|") {
		t.Errorf("/vendors headers changed: %v want %v", headers, wantHeaders)
	}
	rows := doc.Find("table.sources-table tbody tr")
	if rows.Length() != 1 {
		t.Fatalf("/vendors rows = %d, want 1", rows.Length())
	}
	var cells []string
	rows.Eq(0).Find("td").Each(func(_ int, s *goquery.Selection) { cells = append(cells, strings.TrimSpace(s.Text())) })
	if len(cells) != len(headers) {
		t.Errorf("/vendors cells = %d, want %d headers", len(cells), len(headers))
	}
	if got := strings.Join(cells, "|"); got != "[Susan]#10|3" {
		t.Errorf("/vendors cell output changed: %q", got)
	}
	// One clean numeric Items count (distinct items, right-aligned) is the only
	// visible numeric column; seen/last-seen values live in the drawer table.
	rowCells := rows.Eq(0).Find("td")
	if cls, _ := rowCells.Eq(1).Attr("class"); !strings.Contains(cls, "li-num") {
		t.Errorf("/vendors Items cell class = %q, want li-num", cls)
	}
	if n := rowCells.Eq(0).Find(`a[href="/vendors/10"]`).Length(); n != 1 {
		t.Errorf("/vendors name cell link count = %d, want 1", n)
	}
	if got := strings.TrimSpace(rowCells.Eq(0).Find("span.id-inline").Text()); got != "#10" {
		t.Errorf("/vendors id-inline span = %q, want #10", got)
	}
	if n := rowCells.Eq(0).Find("span.muted").Length(); n != 0 {
		t.Errorf("/vendors still renders %d old glued (muted) id span(s)", n)
	}
	// Shared helper signature/output guard: direct appendVendorRows call.
	vm := IndexVM{}
	appendVendorRows(&vm, store.vendorRows)
	if len(vm.Rows) != 1 || strings.Join(vm.Rows[0].Cells, "|") != "3" ||
		strings.Join(vm.Rows[0].DetailCells, "|") != "4|3|5 / 2|2026-12-19" || vm.Rows[0].Href != "/vendors/10" {
		t.Errorf("appendVendorRows output changed: %+v", vm.Rows)
	}
	lead := strings.TrimSpace(doc.Find("p.sources-lead").Text())
	if lead != "Stock recorded for 1 vendors so far (observed by players — not every vendor in the game)." {
		t.Errorf("/vendors lead changed: %q", lead)
	}
	// Provenance/attribution/layer/build strings live only inside the one
	// collapsed counting drawer, and the per-vendor stock-entry vs distinct-item
	// values stay in the served HTML there.
	body := rec.Body.String()
	visDoc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse vendors html: %v", err)
	}
	if visDoc.Find("nav.site-nav").Length() != 1 || visDoc.Find("footer").Length() < 1 {
		t.Fatalf("vendors shell chrome missing nav.site-nav or footer")
	}
	visDoc.Find("details, script, style, nav.site-nav, footer").Remove()
	visible := visDoc.Find("body").First().Text()
	for _, banned := range []string{"world:", "annot:", "Data from", "CC BY", "1.60", "Visits / players", "Last seen", "sparse sample"} {
		if strings.Contains(visible, banned) {
			t.Errorf("/vendors still renders %q outside <details>: %s", banned, visible)
		}
	}
	drawer := detailsDrawerText(t, doc, "How this is counted")
	for _, want := range []string{
		"Data from Efficient Games", "licensed under CC BY 4.0", "world:eglink",
		"Pinned build 1.60.1.71619.", "Stock entries", "Distinct items", "Seen (sessions / players)", "Last seen",
	} {
		if !strings.Contains(drawer, want) {
			t.Errorf("/vendors counting drawer missing %q", want)
		}
	}
	detailItems := doc.Find("details.li-details .li-detail-list .li-detail-item")
	if detailItems.Length() != 1 {
		t.Fatalf("/vendors drawer detail items = %d, want 1", detailItems.Length())
	}
	firstItem := detailItems.Eq(0)
	if got := strings.TrimSpace(firstItem.Find(".li-detail-name").Text()); got != "Susan" {
		t.Errorf("/vendors drawer detail item 0 name = %q, want Susan", got)
	}
	var detailCells []string
	firstItem.Find("dl.li-kv dt, dl.li-kv dd").Each(func(_ int, s *goquery.Selection) { detailCells = append(detailCells, strings.TrimSpace(s.Text())) })
	if got := strings.Join(detailCells, "|"); got != "Stock entries|4|Distinct items|3|Seen (sessions / players)|5 / 2|Last seen|2026-12-19" {
		t.Errorf("/vendors drawer detail pairs = %q, want Stock entries|4|Distinct items|3|Seen (sessions / players)|5 / 2|Last seen|2026-12-19", got)
	}
	if n := doc.Find("details.li-details table.li-detail-table").Length(); n != 0 {
		t.Errorf("/vendors drawer still renders %d multi-column li-detail-table(s)", n)
	}
	reading := semtest.MeasureHTML(body).Reading
	// +3 words vs the pre-bfilters 145 baseline: Name label, Filter button, and the
	// house counter "results" suffix (matches /dungeons "Showing 1–N of M results").
	if reading > 200 {
		t.Errorf("/vendors reading words = %d, budget max 200", reading)
	}
}

// textOutsideDetails returns the visible text of body with <details>, <script>
// and <style> subtrees removed, matching the outside-drawer provenance audit.
func textOutsideDetails(t *testing.T, body string) string {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse html with goquery: %v", err)
	}
	doc.Find("details, script, style").Remove()
	return doc.Find("body").First().Text()
}

// detailsDrawerText returns the text of the collapsed <details> whose summary
// matches summaryText (empty when absent).
func detailsDrawerText(t *testing.T, doc *goquery.Document, summaryText string) string {
	t.Helper()
	var out string
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Find("summary").First().Text()) == summaryText {
			out = s.Text()
		}
	})
	return out
}
