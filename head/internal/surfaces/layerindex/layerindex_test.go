package layerindex

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
