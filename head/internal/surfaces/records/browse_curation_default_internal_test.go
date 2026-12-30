package records

import (
	"net/url"
	"strings"
	"testing"
)

// Hermetic checks for the curated-default browse helper predicates and
// parameters (live behavior is covered by TestBrowseCuratedDefaultLiveGate).
func TestBrowseCuratedKeepSQLFamilies(t *testing.T) {
	if got := browseCuratedKeepSQL("item"); got != "FALSE" {
		t.Errorf("browseCuratedKeepSQL(item) = %q, want FALSE", got)
	}
	spell := browseCuratedKeepSQL("spell")
	for _, frag := range []string{
		"nm ~ '^[A-Za-z][^A-Za-z0-9]*[A-Za-z0-9]'",
		"%test%",
		"%placeholder%",
		"%[ph%",
		"%dnt%",
		"%unused%",
		"%deprecated%",
		"%do not translate%",
		"%on map dungeon%",
		"%1.60.0%",
		"%1.50 sound%",
		"'ab %'",
		`'ab\_%'`,
		"'about to%'",
		"'qa%'",
		"'dummy'",
		"'dummy %'",
		"'debug %'",
		"[0-9]+\\.[0-9]",
		"[0-9]+d[0-9]+",
		"^-[0-9.]+%",
	} {
		if !strings.Contains(spell, frag) {
			t.Errorf("spell keep predicate missing %q: %s", frag, spell)
		}
	}
	object := browseCuratedKeepSQL("object")
	for _, frag := range []string{
		"nm ~ '^[A-Za-z][^A-Za-z0-9]*[A-Za-z0-9]'",
		"%collision%",
		"%(dnd)%",
		"%[dnd]%",
		"%dnt%",
		`'%\_%'`,
		"%eye portal%",
		"'aqdoorsound'",
		"'aqroot'",
		"'aqrune'",
		"'doodad%'",
		"'abandon hope%'",
		"'aqwar - %'",
		"'temp %'",
	} {
		if !strings.Contains(object, frag) {
			t.Errorf("object keep predicate missing %q: %s", frag, object)
		}
	}
}

func TestBrowseShowAllParamAndToggleHref(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{"all=1", true},
		{"show_all=1", true},
		{"all=0", false},
		{"all=true", false},
		{"", false},
	}
	for _, tc := range cases {
		q, _ := url.ParseQuery(tc.raw)
		if got := browseShowAllEnabled(q); got != tc.want {
			t.Errorf("browseShowAllEnabled(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}

	q, _ := url.ParseQuery("all=1&page=2&q=Frostbolt&page_size=40")
	if got := browseToggleHref("spells", q, true); got != "/spells?all=1&page_size=40&q=Frostbolt" {
		t.Errorf("Show-all href = %q", got)
	}
	if got := browseToggleHref("spells", q, false); got != "/spells?page_size=40&q=Frostbolt" {
		t.Errorf("Back-to-curated href = %q", got)
	}
	if got := browseToggleHref("objects", url.Values{}, false); got != "/objects" {
		t.Errorf("empty curated href = %q", got)
	}
	if got := browseToggleHref("objects", url.Values{}, true); got != "/objects?all=1" {
		t.Errorf("empty show-all href = %q", got)
	}
}

func TestBrowseViewModelCuratedLabels(t *testing.T) {
	vm := BrowseViewModel{Total: 10}
	if got := vm.RmetaTotal(); got != 10 {
		t.Errorf("RmetaTotal without RawTotal = %d, want 10", got)
	}
	vm.RawTotal = 33200
	if got := vm.RmetaTotal(); got != 33200 {
		t.Errorf("RmetaTotal with RawTotal = %d, want 33200", got)
	}
	vm.CuratedTotal = 1
	if got := vm.CuratedNameCountLabel(); got != "1 unique name" {
		t.Errorf("CuratedNameCountLabel(1) = %q", got)
	}
	vm.CuratedTotal = 16583
	if got := vm.CuratedNameCountLabel(); got != "16,583 unique names" {
		t.Errorf("CuratedNameCountLabel(16583) = %q", got)
	}
}
