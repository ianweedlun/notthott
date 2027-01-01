package apiv1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/itemsets"
)

type itemSetDiffStubStore struct {
	Store
	rows []oracle2.BrowseRow
}

func (s *itemSetDiffStubStore) Browse(_ context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	if f.PageSize < 1 {
		f.PageSize = 50
	}
	if f.Page < 1 {
		f.Page = 1
	}
	return oracle2.BrowseResult{Rows: s.rows, Total: int64(len(s.rows)), Page: f.Page, PageSize: f.PageSize}, nil
}

func seedItemSetClassicDiffForTest(t *testing.T) func() {
	t.Helper()
	restore := itemsets.SetClassicDiffTestDataForTest(&itemsets.ClassicDiffTestData{
		Sets: []itemsets.SetDiffInfo{
			{ID: 1968, Status: "new_in_forever"},
			{ID: 1, Status: "changed_vs_classic", MembersChanged: true, BonusIDsChanged: true},
			{ID: 201, Status: "unchanged"},
		},
		Counts: map[string]int{"new_in_forever": 64, "changed_vs_classic": 78, "unchanged": 403, "total": 545},
		Meta: map[string]any{
			"live_build":         "1.60.1.71619",
			"era_build":          "1.15.9.71313",
			"live_sqlite_sha256": "88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad",
			"era_sqlite_sha256":  "5b30a7a688b51c736455f7c8b2cdf99ec10eb20f5330ce0209c0f158ff3fd595",
		},
	})
	t.Cleanup(restore)
	return restore
}

func TestItemSetSetDiffObjectShape(t *testing.T) {
	seedItemSetClassicDiffForTest(t)
	obj := itemSetSetDiffObject(1968)
	if obj == nil || obj["status"] != "new_in_forever" || obj["live_build"] != "1.60.1.71619" || obj["era_build"] != "1.15.9.71313" {
		t.Fatalf("1968 set_diff object = %#v", obj)
	}
	for _, k := range []string{"status", "name_changed", "members_changed", "bonus_ids_changed", "live_build", "era_build"} {
		if _, ok := obj[k]; !ok {
			t.Errorf("set_diff object missing key %q", k)
		}
	}
	if len(obj) != 6 {
		t.Errorf("set_diff object keys = %d, want 6", len(obj))
	}
	// Synthetic/unheld IDs not in the embedded 545 partition return nil honestly.
	if got := itemSetSetDiffObject(999999999); got != nil {
		t.Errorf("unheld ID set_diff = %#v, want nil", got)
	}
}

func TestItemSetBrowseListSetDiffHermetic(t *testing.T) {
	seedItemSetClassicDiffForTest(t)
	st := &itemSetDiffStubStore{rows: []oracle2.BrowseRow{
		{ID: "1968", Name: "Synthetic New Set"},
		{ID: "1", Name: "Synthetic Changed Set"},
		{ID: "201", Name: "Synthetic Unchanged Set"},
	}}
	router := platform.NewRouter(nil, Routes())
	do := func(path string) (*httptest.ResponseRecorder, map[string]any) {
		req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(WithStore(context.Background(), st))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		return rec, m
	}

	rec, m := do("/api/v1/item-sets?set_diff=new_in_forever")
	if rec.Code != http.StatusOK {
		t.Fatalf("filtered list status = %d body=%s", rec.Code, rec.Body.String())
	}
	if m["total"].(float64) != 1 || m["count"].(float64) != 1 {
		t.Fatalf("filtered total/count = %v/%v, want 1/1", m["total"], m["count"])
	}
	if m["filters"].(map[string]any)["set_diff"] != "new_in_forever" {
		t.Errorf("filters echo = %#v", m["filters"])
	}
	res := m["results"].([]any)
	first := res[0].(map[string]any)
	if first["id"].(float64) != 1968 {
		t.Errorf("first filtered row id = %v, want 1968", first["id"])
	}
	sd := first["set_diff"].(map[string]any)
	if sd["status"] != "new_in_forever" || sd["live_build"] != "1.60.1.71619" {
		t.Errorf("row set_diff = %#v", sd)
	}
	// Existing list keys unchanged.
	for _, k := range []string{"kind", "filters", "page", "page_size", "total", "pages", "count", "results"} {
		if _, ok := m[k]; !ok {
			t.Errorf("list payload missing existing key %q", k)
		}
	}

	// Unfiltered list still calls handleBrowseList and now carries per-row set_diff.
	recAll, mAll := do("/api/v1/item-sets")
	if recAll.Code != http.StatusOK {
		t.Fatalf("unfiltered list status = %d", recAll.Code)
	}
	if _, has := mAll["filters"].(map[string]any)["set_diff"]; has {
		t.Error("unfiltered filters must not echo set_diff")
	}

	// Validation: invalid status and invalid page both return 400 invalid_filters.
	for _, bad := range []string{"/api/v1/item-sets?set_diff=bogus", "/api/v1/item-sets?set_diff=new_in_forever&page=0", "/api/v1/item-sets?set_diff=new_in_forever&page_size=101"} {
		recBad, mBad := do(bad)
		if recBad.Code != http.StatusBadRequest || mBad["error"] != "invalid_filters" {
			t.Errorf("%s status=%d body=%v, want 400 invalid_filters", bad, recBad.Code, mBad)
		}
	}
	// Out-of-range page on filter returns 404 page_not_found with filtered total.
	recOOR, mOOR := do("/api/v1/item-sets?set_diff=new_in_forever&page=5")
	if recOOR.Code != http.StatusNotFound || mOOR["error"] != "page_not_found" || mOOR["total"].(float64) != 1 {
		t.Errorf("OOR status=%d body=%v, want 404 page_not_found total=1", recOOR.Code, mOOR)
	}
}

func TestItemSetDetailAttachClassicDiff(t *testing.T) {
	restore := seedItemSetClassicDiffForTest(t)
	defer restore()
	rec := map[string]any{"kind": "item_set", "id": int64(201)}
	attachItemSetClassicDiff(rec, 201)
	sd := rec["set_diff"].(map[string]any)
	info, _ := itemsets.LookupSetClassicDiff(201)
	if sd["status"] != info.Status || sd["name_changed"] != false || sd["members_changed"] != false || sd["bonus_ids_changed"] != false {
		t.Errorf("201 attached set_diff = %#v", sd)
	}
}
