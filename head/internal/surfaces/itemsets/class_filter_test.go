package itemsets

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestClassFilterParseAndValidation(t *testing.T) {
	opts := classOptions()
	if len(opts) != 9 {
		t.Fatalf("classOptions count = %d, want 9", len(opts))
	}
	wantBits := []int{1, 2, 4, 8, 16, 64, 128, 256, 1024}
	for i, o := range opts {
		if o.Bit != wantBits[i] || classBitForSlug(o.Slug) != wantBits[i] {
			t.Errorf("class %s bit = %d, want %d", o.Slug, o.Bit, wantBits[i])
		}
		if got, err := parseClassParam(httptest.NewRequest(http.MethodGet, "/item-sets?class="+o.Slug, nil)); err != nil || got != o.Slug {
			t.Errorf("valid class %q rejected: %q %v", o.Slug, got, err)
		}
	}

	for _, bad := range []string{"class=bogus", "class=999", "class=-1", "class=WARRIOR", "class=1"} {
		r := httptest.NewRequest(http.MethodGet, "/item-sets?"+bad, nil)
		if _, err := parseClassParam(r); err == nil {
			t.Errorf("expected error for %q", bad)
		}
		rec := httptest.NewRecorder()
		handleBrowse(rec, r)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("handleBrowse %s status = %d, want 400", bad, rec.Code)
		}
	}
}

func TestClassBrowseHrefAndControl(t *testing.T) {
	f := oracle2.ItemSetBrowseFilter{Query: "tier", Skill: "197", Page: 1, PageSize: 50}
	href := browseHrefClass(f, "mage", 3)
	for _, sub := range []string{"class=mage", "q=tier", "skill=197", "page=3"} {
		if !strings.Contains(href, sub) {
			t.Errorf("browseHrefClass %q missing %q", href, sub)
		}
	}
	ctrl := classSelectControl("druid")
	if ctrl.Param != "class" || ctrl.Value != "druid" || len(ctrl.Options) != 9 {
		t.Errorf("classSelectControl = %+v", ctrl)
	}
}
