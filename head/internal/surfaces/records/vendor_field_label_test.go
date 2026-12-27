package records

import (
	"strings"
	"testing"
)

func TestVendorFieldHumanLabels(t *testing.T) {
	newLabels := map[string]string{
		"distinct_items": "Distinct items",
		"entries_count":  "Entries",
		"last_seen":      "Last seen",
	}
	for prop, want := range newLabels {
		t.Run("vendor/"+prop, func(t *testing.T) {
			got := labelForProperty("vendor", prop)
			if got != want {
				t.Errorf("labelForProperty(%q, %q) = %q, want %q", "vendor", prop, got, want)
			}
			if strings.Contains(got, "_") {
				t.Errorf("labelForProperty(%q, %q) = %q contains underscore", "vendor", prop, got)
			}
		})
	}

	existing := []struct {
		kind, prop, want string
	}{
		{"spell", "description", "Description"},
		{"quest", "description", "Description"},
		{"item", "description", "Completion text"},
		{"vendor", "name", "Name"},
		{"vendor", "positions", "Positions"},
		{"spell", "aura_description", "Aura description"},
		{"quest", "zone_name", "Zone name"},
		{"object", "quest_ids", "Linked quests"},
	}
	for _, tc := range existing {
		t.Run(tc.kind+"/"+tc.prop, func(t *testing.T) {
			if got := labelForProperty(tc.kind, tc.prop); got != tc.want {
				t.Errorf("labelForProperty(%q, %q) = %q, want %q", tc.kind, tc.prop, got, tc.want)
			}
		})
	}

	t.Run("fallback_unchanged", func(t *testing.T) {
		if got := labelForProperty("vendor", "unmapped_property"); got != "unmapped_property" {
			t.Errorf("labelForProperty(%q, %q) = %q, want raw fallback %q", "vendor", "unmapped_property", got, "unmapped_property")
		}
	})

	t.Run("no_mapped_label_contains_underscore", func(t *testing.T) {
		for prop, lbl := range propertyLabels {
			if strings.Contains(lbl, "_") {
				t.Errorf("propertyLabels[%q] = %q contains underscore", prop, lbl)
			}
		}
	})

	t.Run("no_vendor_page_label_contains_underscore", func(t *testing.T) {
		// Properties rendered in the /vendors/{id} Fields & provenance table.
		for _, prop := range []string{"name", "distinct_items", "entries_count", "last_seen", "positions", "repairs", "sources", "visits"} {
			if lbl := labelForProperty("vendor", prop); strings.Contains(lbl, "_") {
				t.Errorf("labelForProperty(%q, %q) = %q contains underscore", "vendor", prop, lbl)
			}
		}
	})
}
