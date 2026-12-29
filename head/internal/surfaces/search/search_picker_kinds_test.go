package search

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

// TestSearchPickerKindsExcludesDeadNameKinds pins dwight F4: the ten live
// kinds that hold zero name/title statements in PG can never match a name
// query, so the advertised picker must not offer them. The routes and the
// kind filter parameter keep accepting every kind.
func TestSearchPickerKindsExcludesDeadNameKinds(t *testing.T) {
	var live []string
	for kind := range searchKindLabels {
		live = append(live, kind)
	}
	got := searchPickerKinds(live)
	seen := map[string]bool{}
	for _, k := range got {
		if searchDeadNameKinds[k] {
			t.Errorf("picker offered dead name kind %q", k)
		}
		if seen[k] {
			t.Errorf("picker kind %q offered twice", k)
		}
		seen[k] = true
	}
	// Every non-dead kind survives the filter.
	for _, k := range live {
		if !searchDeadNameKinds[k] && !seen[k] {
			t.Errorf("picker dropped matchable kind %q", k)
		}
	}
	// Every dead kind is actually part of the known-kind fixture set.
	for kind := range searchDeadNameKinds {
		if _, ok := searchKindLabels[kind]; !ok {
			t.Errorf("dead kind %q has no known label; fixture mismatch", kind)
		}
	}
}

// TestSearchSurfaceHidesDeadKindsFromPicker renders the search page through
// the handler with a mock querier whose LiveKinds include dead kinds, and
// asserts the rendered <select> offers only name-matchable kinds while the
// kind filter parameter still routes (200, not rejected).
func TestSearchSurfaceHidesDeadKindsFromPicker(t *testing.T) {
	mq := mockQuerier{resp: oracle2.SearchResponse{
		KindFilter: "npc_spawn",
		LiveKinds:  []string{"item", "npc_spawn", "trainer_service", "zone_level", "taxi_node", "quest"},
	}}
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, "/search?q=frostbolt&kind=npc_spawn", nil)
	req = req.WithContext(WithQuerier(req.Context(), mq))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("kind=npc_spawn filter status=%d, want 200 (route must keep accepting dead kinds)", rec.Code)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatal(err)
	}
	var offered []string
	doc.Find(`select[name="kind"] option`).Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("value")
		offered = append(offered, v)
	})
	for _, k := range offered {
		if searchDeadNameKinds[k] {
			t.Errorf("picker option %q is a dead name kind; offered=%v", k, offered)
		}
	}
	for _, want := range []string{"", "item", "quest"} {
		found := false
		for _, k := range offered {
			if k == want {
				found = true
			}
		}
		if !found {
			t.Errorf("picker missing option %q; offered=%v", want, offered)
		}
	}
}
