package records

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func negZoneField(t *testing.T, vm DetailViewModel) DetailField {
	t.Helper()
	for _, f := range vm.Fields {
		if f.Property == "zone" {
			return f
		}
	}
	t.Fatalf("no zone field in %+v", vm.Fields)
	return DetailField{}
}

func TestNegativeZoneIDHeroFieldClean(t *testing.T) {
	fields := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "1521", Property: "title", ValueJSON: `"Shaman quest"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "1521", Property: "zone", ValueJSON: `-82`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "1521", Property: "zone_name", ValueJSON: `"Shaman"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}
	vm := buildDetailViewModel("quest", "1521", fields, nil, nil)
	f := negZoneField(t, vm)
	if f.Text != "Shaman" {
		t.Errorf("zone field Text = %q, want %q", f.Text, "Shaman")
	}
	if strings.Contains(f.Text, "(ID") || strings.Contains(f.Text, "-82") {
		t.Errorf("zone field Text %q leaks raw negative ID suffix", f.Text)
	}
	if len(f.Links) != 0 {
		t.Errorf("zone field Links = %+v, want none for pseudo-zone -82", f.Links)
	}
	if f.Label != "Zone" {
		t.Errorf("zone field Label = %q, want Zone", f.Label)
	}
}

func TestZeroZoneIDHeroFieldClean(t *testing.T) {
	fields := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "1", Property: "title", ValueJSON: `"T"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "1", Property: "zone", ValueJSON: `0`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "1", Property: "zone_name", ValueJSON: `"Nowhere"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}
	vm := buildDetailViewModel("quest", "1", fields, nil, nil)
	f := negZoneField(t, vm)
	if f.Text != "Nowhere" {
		t.Errorf("zero zone field Text = %q, want %q", f.Text, "Nowhere")
	}
}

func TestPositiveZoneIDLinkIntact(t *testing.T) {
	fields := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "10", Property: "title", ValueJSON: `"The Scrimshank Redemption"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "10", Property: "zone", ValueJSON: `440`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "10", Property: "zone_name", ValueJSON: `"Tanaris"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}
	names := map[oracle2.EntityRef]string{{Kind: "zone", ID: "440"}: "Tanaris"}
	vm := buildDetailViewModel("quest", "10", fields, nil, names)
	f := negZoneField(t, vm)
	if len(f.Links) != 1 || f.Links[0].Href != "/zones/440" || f.Links[0].Name != "Tanaris" {
		t.Errorf("positive zone Links = %+v, want [{/zones/440 Tanaris}]", f.Links)
	}
	if f.Text != "" {
		t.Errorf("positive linked zone Text = %q, want empty", f.Text)
	}
}

func TestPositiveZoneIDFallbackKeepsLink(t *testing.T) {
	fields := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "2", Property: "title", ValueJSON: `"T"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "2", Property: "zone", ValueJSON: `999`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "2", Property: "zone_name", ValueJSON: `"Foo"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}
	vm := buildDetailViewModel("quest", "2", fields, nil, nil)
	f := negZoneField(t, vm)
	if len(f.Links) != 1 || f.Links[0].Href != "/zones/999" || f.Links[0].Name != "Foo" {
		t.Errorf("positive fallback Links = %+v, want [{/zones/999 Foo}] (pre-existing behavior)", f.Links)
	}
}

func TestNegativeZoneFilterLabelsCleanPositiveUnchanged(t *testing.T) {
	opts := oracle2.BrowseOptions{
		Zones:     []int{-82, 440},
		ZoneNames: map[int]string{-82: "Shaman", 440: "Tanaris"},
	}
	for _, kind := range []string{"quest", "npc", "object"} {
		controls, _, _ := buildControls(kind, opts, oracle2.BrowseFilter{})
		var zoneCtrl *FilterControl
		for i := range controls {
			if controls[i].Param == "zone" {
				zoneCtrl = &controls[i]
				break
			}
		}
		if zoneCtrl == nil {
			t.Fatalf("%s: no zone filter control", kind)
		}
		got := map[string]string{}
		for _, o := range zoneCtrl.Options {
			got[o.Value] = o.Label
		}
		if got["-82"] != "Shaman" {
			t.Errorf("%s zone option -82 label = %q, want Shaman", kind, got["-82"])
		}
		if strings.Contains(got["-82"], "(ID") || strings.Contains(got["-82"], "-82") {
			t.Errorf("%s zone option -82 label %q leaks raw suffix", kind, got["-82"])
		}
		if got["440"] != "Tanaris (ID 440)" {
			t.Errorf("%s zone option 440 label = %q, want Tanaris (ID 440)", kind, got["440"])
		}
	}
}
