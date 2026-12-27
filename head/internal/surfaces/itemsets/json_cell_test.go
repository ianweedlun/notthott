package itemsets

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestFormatFieldValueStructuredSummaries(t *testing.T) {
	cases := []struct {
		name     string
		row      oracle2.FieldRow
		wantText string
		wantSt   string
	}{
		{
			name:     "members_all_named",
			row:      oracle2.FieldRow{Property: "members", ValueJSON: `[{"id": 1, "name": "Arcanist Belt", "name_source": "world:items.name"}, {"id": 2, "name": "Arcanist Boots", "name_source": "world:items.name"}]`},
			wantText: "2 members listed",
			wantSt:   "present",
		},
		{
			name:     "members_some_unnamed",
			row:      oracle2.FieldRow{Property: "members", ValueJSON: `[{"id": 211506, "name": null, "name_source": null}, {"id": 16802, "name": "Arcanist Belt", "name_source": "world:items.name"}]`},
			wantText: "2 members listed · 1 named",
			wantSt:   "present",
		},
		{
			name:     "members_none_named",
			row:      oracle2.FieldRow{Property: "members", ValueJSON: `[{"id": 1, "name": null}, {"id": 2, "name": null}, {"id": 3, "name": null}]`},
			wantText: "3 members listed · 0 named",
			wantSt:   "present",
		},
		{
			name:     "members_empty_array",
			row:      oracle2.FieldRow{Property: "members", ValueJSON: `[]`},
			wantText: "0 members listed",
			wantSt:   "present",
		},
		{
			name:     "members_null_missing",
			row:      oracle2.FieldRow{Property: "members", ValueJSON: "null"},
			wantText: "",
			wantSt:   "missing",
		},
		{
			name:     "members_malformed_falls_back_to_raw",
			row:      oracle2.FieldRow{Property: "members", ValueJSON: `[{"id": 1`},
			wantText: `[{"id": 1`,
			wantSt:   "present",
		},
		{
			name:     "bonuses_thresholds_min_first",
			row:      oracle2.FieldRow{Property: "bonuses", ValueJSON: `[{"spells": [{"id": 9346, "name": "Increase Spell Dam 18"}], "threshold": 5}, {"spells": [{"id": 26175, "name": "Increased Spell Penetration 10"}], "threshold": 3}]`},
			wantText: "2 set bonuses (first at 3 pieces)",
			wantSt:   "present",
		},
		{
			name:     "bonuses_without_thresholds",
			row:      oracle2.FieldRow{Property: "bonuses", ValueJSON: `[{"spells": []}]`},
			wantText: "1 set bonuses",
			wantSt:   "present",
		},
		{
			name:     "bonuses_empty_array",
			row:      oracle2.FieldRow{Property: "bonuses", ValueJSON: `[]`},
			wantText: "0 set bonuses",
			wantSt:   "present",
		},
		{
			name:     "scalar_name_unchanged",
			row:      oracle2.FieldRow{Property: "name", ValueJSON: `"Duskweave"`},
			wantText: "Duskweave",
			wantSt:   "present",
		},
		{
			name:     "scalar_icon_id_unchanged",
			row:      oracle2.FieldRow{Property: "icon_id", ValueJSON: "132724"},
			wantText: "132724",
			wantSt:   "present",
		},
		{
			name:     "scalar_zero_required_skill_unchanged",
			row:      oracle2.FieldRow{Property: "required_skill", ValueJSON: "0"},
			wantText: "0",
			wantSt:   "present",
		},
		{
			name:     "scalar_empty_string_unchanged",
			row:      oracle2.FieldRow{Property: "name", ValueJSON: `""`},
			wantText: "",
			wantSt:   "empty",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotText, gotSt := formatFieldValue(tc.row)
			if gotText != tc.wantText {
				t.Errorf("formatFieldValue(%s).text = %q, want %q", tc.row.Property, gotText, tc.wantText)
			}
			if gotSt != tc.wantSt {
				t.Errorf("formatFieldValue(%s).status = %q, want %q", tc.row.Property, gotSt, tc.wantSt)
			}
		})
	}
}

func TestDetailPageStructuredFieldsSummarizedAndRawInDrawer(t *testing.T) {
	membersRaw := `[{"id": 16802, "name": "Arcanist Belt", "name_source": "world:items.name"}, {"id": 211506, "name": null, "name_source": null}, {"id": 16800, "name": "Arcanist Boots", "name_source": "world:items.name"}]`
	bonusesRaw := `[{"spells": [{"id": 9346, "name": "Increase Spell Dam 18", "name_source": "client:SpellName.Name_lang"}], "threshold": 3}, {"spells": [{"id": 23545, "name": "Subtlety", "name_source": "client:SpellName.Name_lang"}], "threshold": 8}]`
	rec := &oracle2.ItemSetRecord{
		ID:   "201",
		Name: "Arcanist Regalia",
		Members: []oracle2.ItemSetMember{
			{ID: 16802, Name: strPtr("Arcanist Belt")},
			{ID: 211506, Name: nil},
			{ID: 16800, Name: strPtr("Arcanist Boots")},
		},
		Bonuses: []oracle2.ItemSetBonus{
			{Threshold: 3, Spells: []oracle2.ItemSetBonusSpell{{ID: 9346, Name: strPtr("Increase Spell Dam 18")}}},
			{Threshold: 8, Spells: []oracle2.ItemSetBonusSpell{{ID: 23545, Name: strPtr("Subtlety")}}},
		},
		Fields: []oracle2.FieldRow{
			{Kind: "item_set", EntityID: "201", Property: "bonuses", ValueJSON: bonusesRaw, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "item_set", EntityID: "201", Property: "icon_id", ValueJSON: "132724", Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "item_set", EntityID: "201", Property: "members", ValueJSON: membersRaw, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "item_set", EntityID: "201", Property: "name", ValueJSON: `"Arcanist Regalia"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "item_set", EntityID: "201", Property: "required_skill", ValueJSON: "0", Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		},
	}
	q := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001}, rec: rec}

	res := newDetailReq(t, "/item-sets/201", q)
	if res.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200 (body: %s)", res.Code, res.Body.String())
	}
	body := res.Body.String()
	doc := semtest.ParseHTML(t, body)

	for _, tc := range []struct {
		prop     string
		wantText string
		raw      string
	}{
		{prop: "members", wantText: "3 members listed · 2 named", raw: membersRaw},
		{prop: "bonuses", wantText: "2 set bonuses (first at 3 pieces)", raw: bonusesRaw},
	} {
		row := doc.Find(`tr[data-field="` + tc.prop + `"]`)
		if row.Length() != 1 {
			t.Fatalf("row tr[data-field=%s] count = %d, want 1", tc.prop, row.Length())
		}
		valueCell := strings.TrimSpace(row.Find("td").Eq(1).Text())
		if valueCell != tc.wantText {
			t.Errorf("%s value cell = %q, want %q", tc.prop, valueCell, tc.wantText)
		}
		if strings.Contains(valueCell, `{"`) || strings.Contains(valueCell, `": "`) {
			t.Errorf("%s value cell still carries raw JSON: %q", tc.prop, valueCell)
		}
		drawer := doc.Find("footer div[data-field='" + tc.prop + "']")
		if drawer.Length() != 1 {
			t.Fatalf("%s row provenance drawer count = %d, want 1", tc.prop, drawer.Length())
		}
		code := drawer.Find("code")
		if code.Length() == 0 {
			t.Fatalf("%s drawer missing raw <code> block", tc.prop)
		}
		if got := strings.TrimSpace(code.First().Text()); got != tc.raw {
			t.Errorf("%s drawer raw = %q, want %q", tc.prop, got, tc.raw)
		}
	}

	// Scalar rows render unchanged.
	for prop, want := range map[string]string{"name": "Arcanist Regalia", "icon_id": "132724", "required_skill": "0"} {
		row := doc.Find(`tr[data-field="` + prop + `"]`)
		if row.Length() != 1 {
			t.Fatalf("row tr[data-field=%s] count = %d, want 1", prop, row.Length())
		}
		if got := strings.TrimSpace(row.Find("td").Eq(1).Text()); got != want {
			t.Errorf("scalar %s value = %q, want %q", prop, got, want)
		}
	}

	// Member/bonus section markup stays untouched: link text, placeholders, tooltips attrs.
	if got := strings.TrimSpace(doc.Find(`a[href="/items/211506"]`).Text()); got != "[(name not available)]" {
		t.Errorf("unnamed member link text = %q, want [(name not available)]", got)
	}
	for _, want := range []string{`data-notthott="item:16802"`, `data-notthott="item:211506"`, `data-notthott="spell:9346"`} {
		if !strings.Contains(body, want) {
			t.Errorf("detail page missing %s", want)
		}
	}
}
