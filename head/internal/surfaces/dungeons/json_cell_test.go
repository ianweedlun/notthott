package dungeons

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestDungeonStructuredFieldsRenderSummariesAndRawInDrawer(t *testing.T) {
	const encRaw = `[{"id": 2741, "name": "Rhahk'Zor"}, {"id": 2742, "name": "Sneed", "match": "derived_name_match", "boss_npc": {"id": 643, "name": "Sneed"}}, {"id": 2747, "name": "Edwin VanCleef", "match": "derived_name_match", "boss_npc": {"id": 639, "name": "Edwin VanCleef"}}]`
	const actRaw = `[{"id": 799, "min_level": 17, "max_players": 5, "difficulty_id": 1, "difficulty_name": "Normal", "max_level_suggestion": 26}]`
	const zonesRaw = `[1436]`
	const entranceRaw = `{"x": 0.382, "y": 0.775, "ui_map": 1436}`

	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		rec: &oracle2.DungeonRecord{
			ID:           36,
			Name:         "Deadmines",
			InstanceType: "dungeon",
			Fields: []oracle2.FieldRow{
				{Kind: "dungeon", EntityID: "36", Property: "name", ValueJSON: `"Deadmines"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
				{Kind: "dungeon", EntityID: "36", Property: "encounters", ValueJSON: encRaw, Rank: "normal", Layer: "client", Source: "client:DungeonEncounter", TargetBuild: "1.60.1.71619", StatementCount: 1},
				{Kind: "dungeon", EntityID: "36", Property: "group_finder_activities", ValueJSON: actRaw, Rank: "normal", Layer: "client", Source: "client:GroupFinderActivity", TargetBuild: "1.60.1.71619", StatementCount: 1},
				{Kind: "dungeon", EntityID: "36", Property: "dungeon_zones", ValueJSON: zonesRaw, Rank: "normal", Layer: "client", Source: "client:Dungeon", TargetBuild: "1.60.1.71619", StatementCount: 1},
				{Kind: "dungeon", EntityID: "36", Property: "entrance", ValueJSON: entranceRaw, Rank: "normal", Layer: "annot:cjber", Source: "annot:cjber", TargetBuild: "1.60.1.71619", StatementCount: 1},
			},
		},
	}

	resp := newDetailReq(t, "/dungeons/36", q)
	if resp.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200", resp.Code)
	}
	body := resp.Body.String()
	doc := semtest.ParseHTML(t, body)

	cases := []struct {
		prop     string
		want     string
		rawCheck string
	}{
		{"encounters", "3 encounters · 2 with boss NPC links", `"boss_npc"`},
		{"group_finder_activities", "1 group-finder activity", `"difficulty_id"`},
		{"dungeon_zones", "1 dungeon zone", `[1436]`},
		{"entrance", "(38.2, 77.5) on UiMap 1436", `"ui_map"`},
	}
	for _, tc := range cases {
		row := doc.Find(`tr[data-field="` + tc.prop + `"]`)
		if row.Length() != 1 {
			t.Fatalf("row[data-field=%q] count = %d, want 1", tc.prop, row.Length())
		}
		visible := row.Clone()
		visible.Find("details").Remove()
		cells := visible.Find("td")
		if cells.Length() < 2 {
			t.Fatalf("row[data-field=%q] cells = %d, want >= 2", tc.prop, cells.Length())
		}
		got := strings.TrimSpace(cells.Eq(1).Text())
		if got != tc.want {
			t.Errorf("row[data-field=%q] visible value = %q, want %q", tc.prop, got, tc.want)
		}
		if strings.Contains(got, `{"`) || strings.Contains(got, `": "`) || strings.HasPrefix(got, "[") {
			t.Errorf("row[data-field=%q] visible value leaks raw JSON: %q", tc.prop, got)
		}
		drawer := strings.TrimSpace(doc.Find("footer div[data-field='" + tc.prop + "']").Text())
		if !strings.Contains(drawer, tc.rawCheck) {
			t.Errorf("row[data-field=%q] drawer missing raw payload fragment %q: %q", tc.prop, tc.rawCheck, drawer)
		}
		if !strings.Contains(drawer, "raw:") {
			t.Errorf("row[data-field=%q] drawer missing raw: label", tc.prop)
		}
	}

	// Scalar fields keep their previous rendering.
	nameRow := doc.Find(`tr[data-field="name"]`)
	nameVisible := nameRow.Clone()
	nameVisible.Find("details").Remove()
	if got := strings.TrimSpace(nameVisible.Find("td").Eq(1).Text()); got != "Deadmines" {
		t.Errorf("scalar name value = %q, want Deadmines", got)
	}
	if got := strings.TrimSpace(doc.Find("footer div[data-field='name'] code").First().Text()); got != `"Deadmines"` {
		t.Errorf("scalar name drawer raw = %q, want %q", got, `"Deadmines"`)
	}
}

func TestDungeonStructuredFieldEmptyArraysSummarize(t *testing.T) {
	cases := []struct {
		prop string
		raw  string
		want string
	}{
		{"encounters", `[]`, "0 encounters · 0 with boss NPC links"},
		{"group_finder_activities", `[]`, "0 group-finder activities"},
		{"dungeon_zones", `[]`, "0 dungeon zones"},
		{"dungeon_zones", `[1427, 1428]`, "2 dungeon zones"},
	}
	for _, tc := range cases {
		got, status := formatFieldValue(oracle2.FieldRow{Property: tc.prop, ValueJSON: tc.raw})
		if got != tc.want || status != "present" {
			t.Errorf("formatFieldValue(%s, %s) = (%q, %q), want (%q, present)", tc.prop, tc.raw, got, status, tc.want)
		}
	}
	// Scalar values are unchanged.
	if got, status := formatFieldValue(oracle2.FieldRow{Property: "name", ValueJSON: `"Deadmines"`}); got != "Deadmines" || status != "present" {
		t.Errorf("scalar formatFieldValue = (%q, %q), want (Deadmines, present)", got, status)
	}
	if got, status := formatFieldValue(oracle2.FieldRow{Property: "encounters", ValueJSON: ""}); got != "" || status != "missing" {
		t.Errorf("missing formatFieldValue = (%q, %q), want (\"\", missing)", got, status)
	}
}
