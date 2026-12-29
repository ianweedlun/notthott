package oracle2

import (
	"strings"
	"testing"
)

// QA-UX-ROUND-91 RED-2 hermetic guard for the browse deprioritization SQL
// fragments. The live ordering + total reconciliation is exercised by
// TestBrowseDefaultListingsCuratedLiveGate.
func TestBrowseNameDeprioritizedSQLMarkers(t *testing.T) {
	for _, kind := range []string{"item", "spell", "npc", "object", "faction", "zone"} {
		expr := BrowseNameDeprioritizedSQL(kind, "n")
		if expr == "FALSE" || expr == "" {
			t.Fatalf("%s: expected deprioritization expression, got %q", kind, expr)
		}
		for _, marker := range []string{"%TEST%", "%[PH]%", "%DNT%", "%UNUSED%", "%DEPRECATED%", "%DO NOT TRANSLATE%"} {
			if !strings.Contains(expr, marker) {
				t.Errorf("%s: deprioritization expression missing shared marker %s: %s", kind, marker, expr)
			}
		}
	}
	if got := BrowseNameDeprioritizedSQL("item", "n"); !strings.Contains(got, `~ '^[0-9]+ Green '`) {
		t.Errorf("item expression missing NN Green template-item marker: %s", got)
	}
	if got := BrowseNameDeprioritizedSQL("spell", "n"); !strings.Contains(got, `~ '^[0-9]+\.[0-9]'`) {
		t.Errorf("spell expression missing version-prefix dev marker: %s", got)
	}
	if got := BrowseNameDeprioritizedSQL("npc", "n"); !strings.Contains(got, `~ '^[0-9]'`) || !strings.Contains(got, "length(btrim(n)) <= 1") {
		t.Errorf("npc expression missing junk-name markers: %s", got)
	}
	if got := BrowseNameDeprioritizedSQL("object", "n"); !strings.Contains(got, `~ '^[0-9]+$'`) || !strings.Contains(got, "%COLLISION%") {
		t.Errorf("object expression missing numeric/collision markers: %s", got)
	}
	if got := BrowseNameDeprioritizedSQL("quest", "n"); got != "FALSE" {
		t.Errorf("quest must keep its existing ordering, got %q", got)
	}
	if BrowseCuratedKind("quest") {
		t.Error("BrowseCuratedKind(quest) = true, want false")
	}
	occ := BrowseNameOccurrenceNumberSQL("COALESCE(n.value_json #>> '{}', '')", "e.id")
	if !strings.HasPrefix(occ, "ROW_NUMBER() OVER (PARTITION BY lower(") || !strings.HasSuffix(occ, "ASC)") {
		t.Errorf("unexpected occurrence window SQL: %s", occ)
	}
}
