package records

import "testing"

func TestFormatCooldownMSLifted(t *testing.T) {
	cases := []struct {
		ms   int64
		want string
	}{
		{0, ""},
		{-5, ""},
		{500, "500ms"},
		{1500, "1.5s"},
		{30000, "30s"},
		{45000, "45s"},
		{60000, "1m"},
		{90000, "90s"},
		{120000, "2m"},
	}
	for _, c := range cases {
		if got := formatCooldownMS(c.ms); got != c.want {
			t.Errorf("formatCooldownMS(%d) = %q, want %q", c.ms, got, c.want)
		}
	}
}

func TestParseSpellTriggerValueLifted(t *testing.T) {
	sid, tt, cd, label, ok := parseSpellTriggerValue(`{"spell_id":42,"trigger_type":2,"trigger_label":"Chance on hit","cooldown_ms":30000}`)
	if !ok || sid != 42 || tt != 2 || cd != 30000 || label != "Chance on hit" {
		t.Errorf("numeric parse = (%d,%d,%d,%q,%v)", sid, tt, cd, label, ok)
	}
	sid, tt, cd, label, ok = parseSpellTriggerValue(`{"spell_id":"7","trigger_type":"0","cooldown_ms":"0"}`)
	if !ok || sid != 7 || tt != 0 || cd != 0 || label != "Use" {
		t.Errorf("string parse = (%d,%d,%d,%q,%v)", sid, tt, cd, label, ok)
	}
	if _, _, _, _, ok := parseSpellTriggerValue(`{"spell_id":0,"trigger_type":0}`); ok {
		t.Errorf("spell_id 0 must be rejected")
	}
	if _, _, _, _, ok := parseSpellTriggerValue(`{"trigger_type":0}`); ok {
		t.Errorf("missing spell_id must be rejected")
	}
}

func TestParseInteriorPointsValueLifted(t *testing.T) {
	pts := parseInteriorPointsValue(`[{"map_id":36,"area_id":1581},{"map_id":"34","area_id":2104},{"area_id":9}]`)
	if len(pts) != 2 || pts[0].MapID != 36 || pts[0].AreaID != 1581 || pts[1].MapID != 34 {
		t.Errorf("parse = %+v", pts)
	}
	pts = parseInteriorPointsValue(`{"map_id":36,"area_id":1581}`)
	if len(pts) != 1 || pts[0].MapID != 36 {
		t.Errorf("single-object parse = %+v", pts)
	}
	if pts := parseInteriorPointsValue(`"not json"`); pts != nil {
		t.Errorf("garbage must parse to nil, got %+v", pts)
	}
}

func TestQuestChainOneOfGroupsLifted(t *testing.T) {
	items := []QuestChainItemVM{
		{ID: 1517, Title: "Call of Earth", Relation: "pre_quest_single"},
		{ID: 1520, Title: "Call of Earth", Relation: "pre_quest_single"},
		{ID: 164, Title: "Prev Quest Title", Relation: "pre_quest_single"},
		{ID: 93, Title: "Call of Earth", Relation: "next_in_chain"},
	}
	groups := questChainOneOfGroups(items)
	if len(groups) != 1 || groups[0].Name != "Call of Earth" || len(groups[0].Items) != 2 {
		t.Fatalf("groups = %+v, want one Call of Earth group with 2 pre_quest_single items", groups)
	}
}
