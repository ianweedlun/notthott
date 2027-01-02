package records

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestFormatItemAllowableClass(t *testing.T) {
	allNine := "Warrior, Paladin, Hunter, Rogue, Priest, Shaman, Mage, Warlock, Druid"
	cases := []struct {
		raw      string
		wantText string
		wantOK   bool
	}{
		{"128", "Mage", true},
		{"5", "Warrior, Hunter", true},
		{"32767", allNine, true},
		{"-1", "Unrestricted (client mask)", true},
		{"  -1  ", "Unrestricted (client mask)", true},
		{"0", "No class bits set (client mask)", true},
		{"32", "Unmapped client mask (32)", true}, // bit for absent class ID 6 only
		{"33", "Warrior", true},                   // Warrior + unmapped ID-6 bit
		{"-2", "Unmapped client mask (-2)", true},
		{"abc", "", false},
		{"", "", false},
		{"1.5", "", false},
	}
	for _, tc := range cases {
		gotText, gotOK := formatItemAllowableClass(tc.raw)
		if gotText != tc.wantText || gotOK != tc.wantOK {
			t.Errorf("formatItemAllowableClass(%q) = (%q, %v), want (%q, %v)",
				tc.raw, gotText, gotOK, tc.wantText, tc.wantOK)
		}
	}
}

func TestItemAllowableClassDetailViewModelAndHTML(t *testing.T) {
	// Locked S3 C display: the visible label stays human ("Allowed classes")
	// and the "(client mask)" jargon moves into the Fields provenance note.
	cases := []struct {
		id      string
		raw     string
		wantVal string
	}{
		{"7508", `128`, "Mage"},
		{"22011", `-1`, "Unrestricted"},
		{"2589", `32767`, "Warrior, Paladin, Hunter, Rogue, Priest, Shaman, Mage, Warlock, Druid"},
		{"209047", `5`, "Warrior, Hunter"},
	}
	for _, tc := range cases {
		rows := []oracle2.FieldRow{
			{Kind: "item", Property: "name", ValueJSON: `"Test Item"`, TargetBuild: "1.60.1.71619"},
			{Kind: "item", Property: "allowable_class", ValueJSON: tc.raw, Layer: "client",
				Source: "client:ItemSparse.AllowableClass", TargetBuild: "1.60.1.71619"},
		}
		vm := buildDetailViewModel("item", tc.id, rows, nil, nil)
		var found *DetailField
		for i := range vm.Fields {
			if vm.Fields[i].Property == "allowable_class" {
				found = &vm.Fields[i]
			}
		}
		if found == nil {
			t.Fatalf("item %s: allowable_class missing from vm.Fields", tc.id)
		}
		if found.Label != itemAllowableCleanLabel || found.Text != tc.wantVal || found.Status != "present" {
			t.Errorf("item %s: field = (label=%q, text=%q, status=%q), want (%q, %q, present)",
				tc.id, found.Label, found.Text, found.Status, itemAllowableCleanLabel, tc.wantVal)
		}
		if itemAllowableCleanLabel != "Allowed classes" {
			t.Errorf("item %s: human label = %q, want %q", tc.id, itemAllowableCleanLabel, "Allowed classes")
		}
		if strings.Contains(found.Label, "(client mask)") || strings.Contains(found.Text, "(client mask)") {
			t.Errorf("item %s: visible label/value still carry client-mask jargon: (%q, %q)", tc.id, found.Label, found.Text)
		}
		if found.ProvRow.ValueJSON != tc.raw {
			t.Errorf("item %s: ProvRow.ValueJSON = %q, want raw %s", tc.id, found.ProvRow.ValueJSON, tc.raw)
		}

		doc := renderDetailFieldsDoc(t, vm)
		tr := doc.Find(`tr[data-field="allowable_class"]`)
		if tr.Length() != 1 {
			t.Fatalf("item %s: tr[data-field=allowable_class] count = %d, want 1", tc.id, tr.Length())
		}
		lblText := strings.TrimSpace(tr.Find("th").First().Text())
		if lblText != "Allowed classes" {
			t.Errorf("item %s: visible th label = %q, want %q", tc.id, lblText, "Allowed classes")
		}
		valText := strings.TrimSpace(tr.Find("td").First().Text())
		if valText != tc.wantVal {
			t.Errorf("item %s: visible td value = %q, want %q", tc.id, valText, tc.wantVal)
		}
		if strings.Contains(valText, "(client mask)") {
			t.Errorf("item %s: visible td value still carries (client mask): %q", tc.id, valText)
		}
		if drawer := doc.Find("details #record-fields, details#record-fields").Text(); !strings.Contains(drawer, "client mask") {
			t.Errorf("item %s: Fields details drawer missing the client mask note", tc.id)
		}
		// Provenance chrome is intentionally absent from page HTML; the raw
		// value and client source remain on the VM's ProvRow (checked above).
		if n := doc.Find("footer [data-page-prov-footer], footer details.prov-drawer").Length(); n != 0 {
			t.Errorf("item %s: provenance footer chrome rendered (%d nodes)", tc.id, n)
		}
		pageText := doc.Text()
		if strings.Contains(pageText, "client:ItemSparse.AllowableClass") || strings.Contains(pageText, "raw: "+tc.raw) {
			t.Errorf("item %s: provenance source/raw leaked into page HTML", tc.id)
		}
	}
}

func TestAllowableClassFormatterScopedToItemKindAndFallback(t *testing.T) {
	// Parse failure falls back to generic present rendering without crashing.
	vm := buildDetailViewModel("item", "1", []oracle2.FieldRow{
		{Kind: "item", Property: "allowable_class", ValueJSON: `"not-a-mask"`},
	}, nil, nil)
	for _, f := range vm.Fields {
		if f.Property == "allowable_class" {
			if f.Text != "not-a-mask" || f.Status != "present" || f.Label != labelForProperty("item", "allowable_class") {
				t.Errorf("unparseable item fallback = (%q, %q, %q)", f.Text, f.Status, f.Label)
			}
		}
	}

	// Non-item kinds never get the item label override.
	qvm := buildDetailViewModel("quest", "5", []oracle2.FieldRow{
		{Kind: "quest", Property: "allowable_class", ValueJSON: `128`},
	}, nil, nil)
	for _, f := range qvm.Fields {
		if f.Property == "allowable_class" && f.Label == itemAllowableLabel {
			t.Errorf("non-item quest received item label override: %#v", f)
		}
	}
}
