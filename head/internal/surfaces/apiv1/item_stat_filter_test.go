package apiv1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

type itemStatStubStore struct {
	*fixtureStore
	lastFilter oracle2.BrowseFilter
	calls      int
	err        error
}

func (s *itemStatStubStore) Browse(_ context.Context, _ string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	s.lastFilter = f
	s.calls++
	if s.err != nil {
		return oracle2.BrowseResult{}, s.err
	}
	return oracle2.BrowseResult{Rows: []oracle2.BrowseRow{{ID: "19019", Name: "Thunderfury"}}, Total: 1, Page: f.Page, PageSize: f.PageSize}, nil
}

func TestItemsStatFilterAPIHermetic(t *testing.T) {
	newReq := func(target string, st *itemStatStubStore) *httptest.ResponseRecorder {
		router := platform.NewRouter(nil, Routes())
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = req.WithContext(WithStore(req.Context(), st))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	decode := func(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("decode %q: %v", rec.Body.String(), err)
		}
		return m
	}

	t.Run("stat and stat_min pass-through and echo", func(t *testing.T) {
		st := &itemStatStubStore{fixtureStore: newFixtureStore()}
		rec := newReq("/api/v1/items?stat=STAMINA&stat_min=12", st)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		f := st.lastFilter
		if f.StatToken != "stamina" || f.StatTypeID != 7 || f.StatMin != 12 {
			t.Fatalf("BrowseFilter = token %q id %d min %d", f.StatToken, f.StatTypeID, f.StatMin)
		}
		filters := decode(t, rec)["filters"].(map[string]any)
		if filters["stat"] != "stamina" || filters["stat_min"] != float64(12) {
			t.Errorf("filters = %#v", filters)
		}
	})

	t.Run("default stat_min=1 and crit canonical 32", func(t *testing.T) {
		st := &itemStatStubStore{fixtureStore: newFixtureStore()}
		rec := newReq("/api/v1/items?stat=crit", st)
		if rec.Code != http.StatusOK || st.lastFilter.StatTypeID != 32 || st.lastFilter.StatMin != 1 {
			t.Fatalf("status=%d filter=%+v", rec.Code, st.lastFilter)
		}
		filters := decode(t, rec)["filters"].(map[string]any)
		if filters["stat"] != "crit" || filters["stat_min"] != float64(1) {
			t.Errorf("filters = %#v", filters)
		}
	})

	t.Run("absent stat leaves filters and filter struct clean", func(t *testing.T) {
		st := &itemStatStubStore{fixtureStore: newFixtureStore()}
		rec := newReq("/api/v1/items?quality=4", st)
		if rec.Code != http.StatusOK || st.lastFilter.StatTypeID != 0 {
			t.Fatalf("status=%d filter=%+v", rec.Code, st.lastFilter)
		}
		filters := decode(t, rec)["filters"].(map[string]any)
		if _, ok := filters["stat"]; ok {
			t.Errorf("filters should omit stat when not set: %#v", filters)
		}
		if _, ok := filters["stat_min"]; ok {
			t.Errorf("filters should omit stat_min when not set: %#v", filters)
		}
	})

	t.Run("invalid stat params return 400 naming allowed tokens", func(t *testing.T) {
		for _, bad := range []string{
			"/api/v1/items?stat=banana",
			"/api/v1/items?stat_min=5",
			"/api/v1/items?stat=stamina&stat_min=-1",
			"/api/v1/items?stat=stamina&stat_min=0",
			"/api/v1/items?stat=stamina&stat_min=xyz",
		} {
			st := &itemStatStubStore{fixtureStore: newFixtureStore()}
			rec := newReq(bad, st)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("GET %s status = %d, want 400 (%s)", bad, rec.Code, rec.Body.String())
				continue
			}
			if st.calls != 0 {
				t.Errorf("GET %s called Browse on invalid params", bad)
			}
			if strings.Contains(bad, "stat=banana") && !strings.Contains(rec.Body.String(), "stamina") {
				t.Errorf("GET %s 400 body should name allowed tokens: %s", bad, rec.Body.String())
			}
		}
	})

	t.Run("missing sidecar returns 503 exact JSON error", func(t *testing.T) {
		st := &itemStatStubStore{fixtureStore: newFixtureStore(), err: oracle2.ErrItemStatsSidecarMissing}
		rec := newReq("/api/v1/items?stat=stamina", st)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503 (%s)", rec.Code, rec.Body.String())
		}
		m := decode(t, rec)
		if m["error"] != "item_stats sidecar not loaded" {
			t.Errorf("503 error = %#v, want 'item_stats sidecar not loaded'", m["error"])
		}
	})
}
