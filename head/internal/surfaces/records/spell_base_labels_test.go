package records

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestSpellBaseLabelsFormat(t *testing.T) {
	cases := []struct {
		prop     string
		raw      string
		wantLbl  string
		wantText string
		wantOK   bool
	}{
		{"cast_time_ms", "1500", "Cast time", "1.5 sec (1500 ms)", true},
		{"cast_time_ms", "1800", "Cast time", "1.8 sec (1800 ms)", true},
		{"cast_time_ms", "1000", "Cast time", "1 sec (1000 ms)", true},
		{"cast_time_ms", "1250", "Cast time", "1.25 sec (1250 ms)", true},
		{"cast_time_ms", " 1500 ", "Cast time", "1.5 sec (1500 ms)", true},
		{"duration_ms", "5000", "Duration", "5 sec (5000 ms)", true},
		{"duration_ms", "6000", "Duration", "6 sec (6000 ms)", true},
		{"duration_ms", "0", "Duration", "0 sec (0 ms)", true},
		{"cooldown_ms", "0", "Cooldown", "No cooldown", true},
		{"cooldown_ms", "60000", "Cooldown", "60 sec (60000 ms)", true},
		{"cooldown_ms", "1500", "Cooldown", "1.5 sec (1500 ms)", true},
		{"cooldown_ms", "-50", "Cooldown", "-50 ms", true},
		{"gcd_ms", "1500", "Global cooldown", "1.5 sec (1500 ms)", true},
		{"gcd_ms", "0", "Global cooldown", "0 sec (0 ms)", true},
		{"range_min_yards", "0", "Min range", "0 yd", true},
		{"range_min_yards", "2.5", "Min range", "2.5 yd", true},
		{"range_max_yards", "30", "Max range", "30 yd", true},
		{"range_max_yards", "35.5", "Max range", "35.5 yd", true},
		{"cast_time_ms", "1500.5", "Cast time", "1.5005 sec (1500.5 ms)", true},
		{"cast_time_ms", "abc", "", "", false},
		{"cast_time_ms", "", "", "", false},
		{"cast_time_ms", "1.2.3", "", "", false},
		{"cast_time_ms", "NaN", "", "", false},
		{"cooldown_ms", "null", "", "", false},
		{"range_min_yards", "yards", "", "", false},
		{"unknown_prop", "1500", "", "", false},
	}
	for _, tc := range cases {
		lbl, txt, ok := formatSpellBaseFact(tc.prop, tc.raw)
		if lbl != tc.wantLbl || txt != tc.wantText || ok != tc.wantOK {
			t.Errorf("formatSpellBaseFact(%q, %q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.prop, tc.raw, lbl, txt, ok, tc.wantLbl, tc.wantText, tc.wantOK)
		}
	}
}

func TestSpellBaseLabelsDetailViewModelAndHTML(t *testing.T) {
	rows := []oracle2.FieldRow{
		{Kind: "spell", Property: "name", ValueJSON: `"Frostbolt"`, TargetBuild: "1.60.1.71619"},
		{Kind: "spell", Property: "cast_time_ms", ValueJSON: `1500`, Layer: "client",
			Source: "client:SpellCastTimes.Base", TargetBuild: "1.60.1.71619"},
		{Kind: "spell", Property: "cooldown_ms", ValueJSON: `0`, Layer: "client",
			Source: "client:SpellCooldowns.RecoveryTime", TargetBuild: "1.60.1.71619"},
		{Kind: "spell", Property: "duration_ms", ValueJSON: `5000`, Layer: "client",
			Source: "client:SpellDuration.Duration", TargetBuild: "1.60.1.71619"},
		{Kind: "spell", Property: "gcd_ms", ValueJSON: `1500`, Layer: "client",
			Source: "client:SpellCooldowns.StartRecoveryTime", TargetBuild: "1.60.1.71619"},
		{Kind: "spell", Property: "range_min_yards", ValueJSON: `0`, Layer: "client",
			Source: "client:SpellRange.RangeMin_0", TargetBuild: "1.60.1.71619"},
		{Kind: "spell", Property: "range_max_yards", ValueJSON: `30`, Layer: "client",
			Source: "client:SpellRange.RangeMax_0", TargetBuild: "1.60.1.71619"},
	}
	want := map[string][2]string{
		"cast_time_ms":    {"Cast time", "1.5 sec (1500 ms)"},
		"cooldown_ms":     {"Cooldown", "No cooldown"},
		"duration_ms":     {"Duration", "5 sec (5000 ms)"},
		"gcd_ms":          {"Global cooldown", "1.5 sec (1500 ms)"},
		"range_min_yards": {"Min range", "0 yd"},
		"range_max_yards": {"Max range", "30 yd"},
	}
	// Visible HTML display drops the redundant "(N ms)" suffix (explicit
	// duration display helper); the view-model Text and raw provenance keep it.
	wantVisible := map[string]string{
		"cast_time_ms":    "1.5 sec",
		"cooldown_ms":     "No cooldown",
		"duration_ms":     "5 sec",
		"gcd_ms":          "1.5 sec",
		"range_min_yards": "0 yd",
		"range_max_yards": "30 yd",
	}
	rawByProp := map[string]string{}
	for _, r := range rows {
		rawByProp[r.Property] = r.ValueJSON
	}

	vm := buildDetailViewModel("spell", "116", rows, nil, nil)
	seen := map[string]bool{}
	for _, f := range vm.Fields {
		w, ok := want[f.Property]
		if !ok {
			continue
		}
		seen[f.Property] = true
		if f.Label != w[0] || f.Text != w[1] || f.Status != "present" {
			t.Errorf("field %s = (label=%q, text=%q, status=%q), want (%q, %q, present)",
				f.Property, f.Label, f.Text, f.Status, w[0], w[1])
		}
		if f.ProvRow.ValueJSON != rawByProp[f.Property] {
			t.Errorf("field %s ProvRow.ValueJSON = %q, want raw %s", f.Property, f.ProvRow.ValueJSON, rawByProp[f.Property])
		}
	}
	for prop := range want {
		if !seen[prop] {
			t.Errorf("property %s missing from vm.Fields", prop)
		}
	}

	doc := renderDetailFieldsDoc(t, vm)
	for prop, w := range want {
		tr := doc.Find(`tr[data-field="` + prop + `"]`)
		if tr.Length() != 1 {
			t.Fatalf("tr[data-field=%s] count = %d, want 1", prop, tr.Length())
		}
		thText := strings.TrimSpace(tr.Find("th").First().Text())
		valText := strings.TrimSpace(tr.Find("td").First().Text())
		if thText != w[0] || valText != wantVisible[prop] {
			t.Errorf("row %s visible = (%q, %q), want (%q, %q)", prop, thText, valText, w[0], wantVisible[prop])
		}
		if strings.Contains(valText, "empty — present, no text") {
			t.Errorf("row %s rendered empty placeholder for present numeric value: %q", prop, valText)
		}
	}
	drawer116 := strings.Join(strings.Fields(doc.Find(`footer div[data-field="cast_time_ms"]`).Text()), " ")
	if !strings.Contains(drawer116, "client:SpellCastTimes.Base") || !strings.Contains(drawer116, "raw: 1500") {
		t.Errorf("cast_time_ms drawer lost raw provenance: %q", drawer116)
	}
	drawerCD := strings.Join(strings.Fields(doc.Find(`footer div[data-field="cooldown_ms"]`).Text()), " ")
	if !strings.Contains(drawerCD, "client:SpellCooldowns.RecoveryTime") || !strings.Contains(drawerCD, "raw: 0") {
		t.Errorf("cooldown_ms drawer lost raw provenance: %q", drawerCD)
	}

	// Parse failure falls back to generic present rendering; non-spell kinds untouched.
	fbVM := buildDetailViewModel("spell", "1", []oracle2.FieldRow{
		{Kind: "spell", Property: "cast_time_ms", ValueJSON: `"not-a-number"`},
	}, nil, nil)
	for _, f := range fbVM.Fields {
		if f.Property == "cast_time_ms" {
			if f.Status != "present" || f.Text != "not-a-number" || f.Label == "Cast time" {
				t.Errorf("parse-failure fallback = (%q, %q, %q)", f.Status, f.Text, f.Label)
			}
		}
	}
	itemVM := buildDetailViewModel("item", "1", []oracle2.FieldRow{
		{Kind: "item", Property: "cooldown_ms", ValueJSON: `0`},
	}, nil, nil)
	for _, f := range itemVM.Fields {
		if f.Property == "cooldown_ms" && (f.Label == "Cooldown" || f.Text == "No cooldown") {
			t.Errorf("non-spell item received spell cooldown label override: %#v", f)
		}
	}
}
