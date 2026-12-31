package consumables

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestConsumableSlotCuratedWhere pins owner ruling C1: the /consumables
// base predicate curates to non-equippable (inventory_type = 0) rows.
func TestConsumableSlotCuratedWhere(t *testing.T) {
	if consumableSlotCuratedWhere == "" {
		t.Fatal("consumableSlotCuratedWhere is empty")
	}
	if !strings.Contains(consumableSlotCuratedWhere, "inventory_type") {
		t.Errorf("predicate %q does not mention inventory_type", consumableSlotCuratedWhere)
	}
	if !strings.Contains(consumableSlotCuratedWhere, "= 0") {
		t.Errorf("predicate %q does not pin = 0", consumableSlotCuratedWhere)
	}
	if !strings.Contains(consumableSlotCuratedWhere, "~ '^-?[0-9]+$'") {
		t.Errorf("predicate %q lacks the numeric guard before ::int cast", consumableSlotCuratedWhere)
	}
}

// TestCuratedInventoryTypeSlots pins the BrowseOptions slot-facet filter:
// only the non-equippable slot (0) survives, whatever distinct values the
// store held.
func TestCuratedInventoryTypeSlots(t *testing.T) {
	if got, want := curatedInventoryTypeSlots([]int{0, 1, 2, 3, 7, 8, 22}), []int{0}; !reflect.DeepEqual(got, want) {
		t.Errorf("curatedInventoryTypeSlots([0 1 2 3 7 8 22]) = %v, want %v", got, want)
	}
	if got := curatedInventoryTypeSlots([]int{1, 2, 22}); len(got) != 0 {
		t.Errorf("curatedInventoryTypeSlots([1 2 22]) = %v, want empty", got)
	}
	if got := curatedInventoryTypeSlots(nil); len(got) != 0 {
		t.Errorf("curatedInventoryTypeSlots(nil) = %v, want empty", got)
	}
}

// TestBrowseSlotFacetCuratedToNonEquippable renders GET /consumables with a
// stub Querier whose BrowseOptions already carries the curated slot facet
// (Slots: [0], as production BrowseOptions now returns) and asserts the
// rendered slot select offers only Any + Non-equippable, while quality
// options are unchanged.
func TestBrowseSlotFacetCuratedToNonEquippable(t *testing.T) {
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		opts: BrowseOptions{Qualities: []int{1, 2, 3}, Slots: []int{0}},
		rows: []BrowseRow{
			{ID: "117", Name: "Tough Jerky", Quality: intPtr(1), ItemLevel: intPtr(5), RequiredLevel: intPtr(1), IconID: 133972},
		},
		total: 1987,
	}
	router := newTestRouter(q)
	req := httptest.NewRequest(http.MethodGet, "/consumables", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /consumables status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	if q.lastFilt.Slot != "" || q.lastFilt.Quality != "" {
		t.Errorf("default filter Slot=%q Quality=%q, want both empty (handler must not inject a slot)", q.lastFilt.Slot, q.lastFilt.Quality)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())

	slotSel := doc.Find(`select[name='slot']`)
	if slotSel.Length() != 1 {
		t.Fatalf("slot select count = %d, want 1", slotSel.Length())
	}
	var slotVals, slotLabels []string
	slotSel.Find("option").Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("value")
		slotVals = append(slotVals, v)
		slotLabels = append(slotLabels, strings.TrimSpace(s.Text()))
	})
	if want := []string{"", "0"}; !reflect.DeepEqual(slotVals, want) {
		t.Errorf("slot option values = %v, want %v (all/default plus Non-equippable only)", slotVals, want)
	}
	if want := []string{"Any", "Non-equippable"}; !reflect.DeepEqual(slotLabels, want) {
		t.Errorf("slot option labels = %v, want %v", slotLabels, want)
	}
	for _, bad := range []string{"1", "2", "7", "8", "22"} {
		if slotSel.Find(`option[value='`+bad+`']`).Length() != 0 {
			t.Errorf("slot select must not offer value=%q", bad)
		}
	}

	qualitySel := doc.Find(`select[name='quality']`)
	if qualitySel.Length() != 1 {
		t.Fatalf("quality select count = %d, want 1", qualitySel.Length())
	}
	var qualityVals []string
	qualitySel.Find("option").Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("value")
		qualityVals = append(qualityVals, v)
	})
	if want := []string{"", "1", "2", "3"}; !reflect.DeepEqual(qualityVals, want) {
		t.Errorf("quality option values = %v, want %v (unchanged)", qualityVals, want)
	}

	if !strings.Contains(rec.Body.String(), "of <strong>1,987</strong> results") {
		t.Errorf("page must display curated total 1,987 (body excerpt missing %q)", "of <strong>1,987</strong> results")
	}
}

// TestBrowseSlotZeroFilterPlumbing asserts the curated slot value plumbing:
// ?slot=0 reaches the Querier unchanged and still reports the curated total.
func TestBrowseSlotZeroFilterPlumbing(t *testing.T) {
	q := &stubQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		opts:  BrowseOptions{Qualities: []int{1, 2, 3}, Slots: []int{0}},
		rows:  []BrowseRow{{ID: "117", Name: "Tough Jerky", Quality: intPtr(1), ItemLevel: intPtr(5), RequiredLevel: intPtr(1), IconID: 133972}},
		total: 1987,
	}
	router := newTestRouter(q)
	req := httptest.NewRequest(http.MethodGet, "/consumables?slot=0", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /consumables?slot=0 status = %d, want 200", rec.Code)
	}
	if q.lastFilt.Slot != "0" {
		t.Errorf("querier Slot = %q, want %q", q.lastFilt.Slot, "0")
	}
	if q.lastFilt.Quality != "" {
		t.Errorf("querier Quality = %q, want empty", q.lastFilt.Quality)
	}
}
