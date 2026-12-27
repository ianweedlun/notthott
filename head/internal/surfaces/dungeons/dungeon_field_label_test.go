package dungeons

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// The union of properties reaching the dungeon Fields & provenance table across
// all 48 served dungeons (kind='dungeon' statements in v_field_provenance).
var dungeonFieldsPropertyLabels = []struct {
	prop  string
	label string
}{
	{"name", "Name"},
	{"instance_type", "Instance type"},
	{"instance_type_id", "Instance type ID"},
	{"zone_id", "Zone ID"},
	{"zone_name", "Zone name"},
	{"min_level", "Min level"},
	{"max_level_suggestion", "Max level suggestion"},
	{"max_players", "Max players"},
	{"encounter_count", "Encounter count"},
	{"encounters", "Encounters"},
	{"entrance", "Entrance"},
	{"group_finder_activities", "Group-finder activities"},
	{"dungeon_zones", "Dungeon zones"},
}

func TestDungeonPropLabelsCoverFieldsTable(t *testing.T) {
	for _, tc := range dungeonFieldsPropertyLabels {
		got := dungeonPropLabel(tc.prop)
		if got != tc.label {
			t.Errorf("dungeonPropLabel(%q) = %q, want %q", tc.prop, got, tc.label)
		}
		if strings.Contains(got, "_") {
			t.Errorf("dungeonPropLabel(%q) = %q contains snake_case underscore", tc.prop, got)
		}
		if got == tc.prop {
			t.Errorf("dungeonPropLabel(%q) fell through to raw property key", tc.prop)
		}
		if got != strings.TrimSpace(got) || got == "" {
			t.Errorf("dungeonPropLabel(%q) = %q is empty or padded", tc.prop, got)
		}
	}
	if a, b := dungeonPropLabel("instance_type"), dungeonPropLabel("instance_type_id"); a == b {
		t.Errorf("instance_type and instance_type_id labels collide: %q", a)
	}
}

func TestDungeonStructuredFieldPluralization(t *testing.T) {
	oneActivity := `[{"id": 799, "min_level": 17, "max_players": 5, "difficulty_id": 1, "difficulty_name": "Normal", "max_level_suggestion": 26}]`
	twoActivities := `[{"id": 799, "difficulty_name": "Normal"}, {"id": 800, "difficulty_name": "Heroic"}]`

	cases := []struct {
		prop string
		raw  string
		want string
	}{
		{"group_finder_activities", `[]`, "0 group-finder activities"},
		{"group_finder_activities", oneActivity, "1 group-finder activity"},
		{"group_finder_activities", twoActivities, "2 group-finder activities"},
		{"dungeon_zones", `[]`, "0 dungeon zones"},
		{"dungeon_zones", `[1436]`, "1 dungeon zone"},
		{"dungeon_zones", `[1427, 1428]`, "2 dungeon zones"},
	}
	for _, tc := range cases {
		got, status := formatFieldValue(oracle2.FieldRow{Property: tc.prop, ValueJSON: tc.raw})
		if got != tc.want || status != "present" {
			t.Errorf("formatFieldValue(%s, %s) = (%q, %q), want (%q, present)", tc.prop, tc.raw, got, status, tc.want)
		}
	}
}

func TestDungeonDetailFieldsRenderHumanLabelsAndBadgeFloor(t *testing.T) {
	encRaw := `[{"id": 2741, "name": "Rhahk'Zor"}, {"id": 2742, "name": "Sneed", "boss_npc": {"id": 643, "name": "Sneed"}}]`
	actRaw := `[{"id": 799, "min_level": 17, "max_players": 5, "difficulty_id": 1, "difficulty_name": "Normal", "max_level_suggestion": 26}]`
	zonesRaw := `[1436]`
	entranceRaw := `{"x": 0.382, "y": 0.775, "ui_map": 1436}`

	rawByProp := map[string]string{
		"name":                    `"Deadmines"`,
		"instance_type":           `"dungeon"`,
		"instance_type_id":        `1`,
		"zone_id":                 `1436`,
		"zone_name":               `"Westfall"`,
		"min_level":               `15`,
		"max_level_suggestion":    `26`,
		"max_players":             `5`,
		"encounter_count":         `2`,
		"encounters":              encRaw,
		"entrance":                entranceRaw,
		"group_finder_activities": actRaw,
		"dungeon_zones":           zonesRaw,
	}
	fields := make([]oracle2.FieldRow, 0, len(dungeonFieldsPropertyLabels))
	for _, tc := range dungeonFieldsPropertyLabels {
		fields = append(fields, oracle2.FieldRow{
			Kind: "dungeon", EntityID: "36", Property: tc.prop, ValueJSON: rawByProp[tc.prop],
			Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1,
		})
	}
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 867090},
		rec: &oracle2.DungeonRecord{
			ID: 36, Name: "Deadmines", InstanceType: "dungeon", Fields: fields,
		},
	}

	resp := newDetailReq(t, "/dungeons/36", q)
	if resp.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200", resp.Code)
	}
	body := resp.Body.String()
	doc := semtest.ParseHTML(t, body)

	labels := make(map[string]string, len(dungeonFieldsPropertyLabels))
	rows := doc.Find("tr[data-field]")
	if rows.Length() != len(dungeonFieldsPropertyLabels) {
		t.Fatalf("tr[data-field] count = %d, want %d", rows.Length(), len(dungeonFieldsPropertyLabels))
	}
	rows.Each(func(_ int, row *goquery.Selection) {
		prop, _ := row.Attr("data-field")
		visible := row.Clone()
		visible.Find("details").Remove()
		cells := visible.Find("td, th")
		if cells.Length() < 3 {
			t.Errorf("row[data-field=%q] cells = %d, want >= 3", prop, cells.Length())
			return
		}
		label := strings.TrimSpace(cells.Eq(0).Text())
		labels[prop] = label
		if strings.Contains(label, "_") {
			t.Errorf("row[data-field=%q] label cell = %q contains underscore", prop, label)
		}
		if label == prop {
			t.Errorf("row[data-field=%q] label cell fell through to raw key", prop)
		}
		statusCell := visible.Find("td").Eq(2)
		badge := statusCell.Find("span.badge")
		if badge.Length() != 1 {
			t.Errorf("row[data-field=%q] status badge count = %d, want 1", prop, badge.Length())
			return
		}
		classes := strings.Fields(badge.AttrOr("class", ""))
		hasXS := false
		for _, c := range classes {
			if c == "text-xs" {
				hasXS = true
			}
		}
		if !hasXS {
			t.Errorf("row[data-field=%q] status badge classes = %q missing text-xs floor", prop, strings.Join(classes, " "))
		}
	})
	for _, tc := range dungeonFieldsPropertyLabels {
		if got := labels[tc.prop]; got != tc.label {
			t.Errorf("rendered label for %q = %q, want %q", tc.prop, got, tc.label)
		}
	}
	for _, want := range []string{"Dungeon zones", "Group-finder activities", "Instance type ID", "Encounters", "Entrance"} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered body missing human label %q", want)
		}
	}
	// Singular grammar reaches the rendered Value cell.
	if !strings.Contains(body, "1 group-finder activity") || strings.Contains(body, "1 group-finder activities") {
		t.Errorf("rendered body did not pluralize 1 group-finder activity correctly")
	}
}
