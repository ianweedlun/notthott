package records

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestParseExtraBrowseValidation(t *testing.T) {
	newReq := func(q string) *http.Request {
		return httptest.NewRequest(http.MethodGet, "/items?"+q, nil)
	}
	ex, err := parseExtraBrowse("item", newReq("class=4&subclass=1&required_level_min=20&required_level_max=50"))
	if err != nil {
		t.Fatalf("valid item extra filter failed: %v", err)
	}
	if ex.Class != "4" || ex.Subclass != "1" || ex.ReqMin == nil || *ex.ReqMin != 20 || ex.ReqMax == nil || *ex.ReqMax != 50 {
		t.Errorf("parsed item extra = %+v", ex)
	}
	if !ex.active() {
		t.Errorf("expected active()=true")
	}

	for _, bad := range []string{
		"class=abc", "class=-1", "subclass=xyz", "subclass=-2",
		"required_level_min=-1", "required_level_min=abc", "required_level_max=-5", "required_level_max=nan",
	} {
		if _, err := parseExtraBrowse("item", newReq(bad)); err == nil {
			t.Errorf("expected error for item query %q", bad)
		}
		rec := httptest.NewRecorder()
		handleBrowse("item")(rec, newReq(bad))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("handleBrowse item?%s status = %d, want 400", bad, rec.Code)
		}
	}

	exs, err := parseExtraBrowse("spell", httptest.NewRequest(http.MethodGet, "/spells?power=Mana&rank=2", nil))
	if err != nil || exs.Power != "Mana" || exs.Rank != "2" {
		t.Fatalf("valid spell extra failed: %+v %v", exs, err)
	}
	for _, bad := range []string{"power=Bogus", "power=mana", "rank=abc", "rank=-1"} {
		req := httptest.NewRequest(http.MethodGet, "/spells?"+bad, nil)
		if _, err := parseExtraBrowse("spell", req); err == nil {
			t.Errorf("expected error for spell query %q", bad)
		}
		rec := httptest.NewRecorder()
		handleBrowse("spell")(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("handleBrowse spell?%s status = %d, want 400", bad, rec.Code)
		}
	}
}

func TestExtraControlsAndHrefsPreserveParams(t *testing.T) {
	ex := extraBrowseParams{Class: "4", Subclass: "1", Power: "", Rank: "3"}
	controls, notes := appendExtraControls("item", nil, extraBrowseOptions{
		Classes:    []int{4},
		Subclasses: []int{1},
	}, ex, nil)
	if len(notes) == 0 || !strings.Contains(notes[0], "item_detail") {
		t.Errorf("expected honest item_detail coverage note, got %v", notes)
	}
	seen := map[string]FilterControl{}
	for _, c := range controls {
		seen[c.Param] = c
	}
	if c, ok := seen["class"]; !ok || c.Label != "Item class" || c.Value != "4" || len(c.Options) != 1 || c.Options[0].Label != "Armor" {
		t.Errorf("item class control wrong: %+v", seen["class"])
	}
	if c, ok := seen["required_level_min"]; !ok || c.Type != "number" {
		t.Errorf("required_level_min control missing/wrong: %+v", seen["required_level_min"])
	}

	href := browsePageHrefExtra("items", oracle2.BrowseFilter{Quality: "3", Page: 1, PageSize: 50}, ex, 2)
	for _, sub := range []string{"class=4", "subclass=1", "rank=3", "quality=3", "page=2"} {
		if !strings.Contains(href, sub) {
			t.Errorf("browsePageHrefExtra %q missing %q", href, sub)
		}
	}
	if bare := browsePageHref("items", oracle2.BrowseFilter{Page: 1, PageSize: 50}, 1); strings.Contains(bare, "class=") {
		t.Errorf("zero-extra browsePageHref unexpectedly carries class: %q", bare)
	}
}
