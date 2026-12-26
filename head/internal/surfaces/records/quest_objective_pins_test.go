package records_test

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestQuestObjectivePinVMStylingRolesAndKinds(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"quest:12": {
				fieldRow("quest", "12", "title", `"The People's Militia"`),
				fieldRow("quest", "12", "givers", `[{"id":234,"kind":"npc"}]`),
				fieldRow("quest", "12", "finishers", `[{"id":234,"kind":"npc"}]`),
				fieldRow("quest", "12", "typed_objectives",
					`[{"n":1,"kind":"kill","count":15,"target":504},{"n":2,"kind":"kill","count":null,"target":95},{"n":3,"kind":"item","count":6,"target":2251},{"n":4,"kind":"object","count":1,"target":777},{"n":5,"kind":"kill","count":2,"target":234},{"n":6,"kind":"kill","count":1,"target":null},{"n":7,"kind":"kill","count":1,"target":0},{"n":8,"kind":"kill","count":1,"target":504}]`),
			},
		},
		stmts: []oracle2.StatementRow{
			stmtRow("zone", "40", "name", "client", `"Westfall"`),
			stmtRow("zone", "40", "uimap_id", "client", "1436"),
			stmtRow("npc_spawn", "234", "points", "world:questie", `[{"x":56.33,"y":47.52,"map":40}]`),
			stmtRow("npc_spawn", "504", "points", "world:questie", `[{"x":30.93,"y":33.09,"map":40},{"x":40.77,"y":39.55,"map":40},{"x":-1,"y":-1,"map":40}]`),
			stmtRow("npc_spawn", "504", "points", "world:polestar", `[{"x":9000,"y":8000,"map":40}]`),
			stmtRow("npc_spawn", "95", "points", "world:questie", `[{"x":40.8,"y":40.87,"map":40}]`),
			// Item target 2251 and object target 777 have real spawns — must NOT plot.
			stmtRow("npc_spawn", "2251", "points", "world:questie", `[{"x":10,"y":10,"map":40}]`),
			stmtRow("npc_spawn", "777", "points", "world:questie", `[{"x":11,"y":11,"map":40}]`),
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "234"}:  "Gryan Stoutmantle",
			{Kind: "npc", ID: "504"}:  "Defias Trapper",
			{Kind: "npc", ID: "95"}:   "Defias Smuggler",
			{Kind: "npc", ID: "2251"}: "Giant Yeti",
		},
	}
	body := getDetailHTML(t, newExtraRouter(q), "/quests/12")
	if !strings.Contains(body, "#8fb3e8") {
		t.Fatalf("raw HTML missing #8fb3e8 blue objective markers")
	}
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find("section[data-section='quest-locations']")
	if sec.Length() != 1 || sec.Find("figure.record-map").Length() != 1 {
		t.Fatalf("want 1 quest-locations map, got %d", sec.Find("figure.record-map").Length())
	}
	fig := sec.Find("figure.record-map")
	// Exactly 3 pins: 234 (G,T), 504 (O), 95 (O); 2251/777 excluded; polestar/sentinel excluded.
	if n := fig.Find("circle[data-pin='1']").Length(); n != 3 {
		t.Fatalf("map circle count = %d, want 3", n)
	}
	c234 := fig.Find("a[href='/npcs/234'] circle[data-pin='1']")
	c504 := fig.Find("a[href='/npcs/504'] circle[data-pin='1']")
	c95 := fig.Find("a[href='/npcs/95'] circle[data-pin='1']")
	if c234.Length() != 1 || c504.Length() != 1 || c95.Length() != 1 {
		t.Fatalf("expected 1 circle each for 234, 504, 95")
	}
	if fill, _ := c234.Attr("fill"); fill != "#c792ea" {
		t.Errorf("G+T circle fill changed: %s", fill)
	}
	if fill, _ := c504.Attr("fill"); fill != "#8fb3e8" {
		t.Errorf("objective circle fill = %s, want #8fb3e8", fill)
	}
	if cx, _ := c504.Parent().Attr("aria-label"); cx != "(O) Defias Trapper (30.93, 33.09)" {
		t.Errorf("objective pin aria-label = %q", cx)
	}
	if l, _ := c95.Parent().Attr("aria-label"); l != "(O) Defias Smuggler (40.80, 40.87)" {
		t.Errorf("second objective aria-label = %q", l)
	}
	if sec.Find("a[href='/npcs/2251'] circle").Length() != 0 || sec.Find("a[href='/npcs/777'] circle").Length() != 0 {
		t.Errorf("non-kill targets plotted as pins")
	}
	if !strings.Contains(fig.Text(), "G pickup · T turn-in · O kill objective") || !strings.Contains(fig.Text(), "(O)") {
		t.Errorf("legend or (O) suffix missing: %q", fig.Text())
	}
	// Caption RecordLink links match house bracket format, no double brackets.
	capLink := fig.Find("figcaption a[href='/npcs/504']")
	if capLink.Length() != 1 || strings.TrimSpace(capLink.Text()) != "[Defias Trapper]" {
		t.Errorf("caption link text = %q", capLink.Text())
	}
	gLink := fig.Find("figcaption a[href='/npcs/234']")
	if gLink.Length() != 1 || len(gLink.AttrOr("class", "")) != len(capLink.AttrOr("class", "")) {
		t.Errorf("O link class differs from G/T link class")
	}
	if strings.Contains(sec.Text(), "[[") {
		t.Errorf("double bracket found in quest locations")
	}
}

func TestQuestObjectivePinOnlyObjectivesAndLegacyLegend(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"quest:242": {
				fieldRow("quest", "242", "title", `"Objective Only"`),
				fieldRow("quest", "242", "typed_objectives", `[{"n":1,"kind":"kill","count":10,"target":504}]`),
			},
			"quest:243": {
				fieldRow("quest", "243", "title", `"Item Only"`),
				fieldRow("quest", "243", "typed_objectives", `[{"n":1,"kind":"item","count":4,"target":2251}]`),
			},
			"quest:244": {
				fieldRow("quest", "244", "title", `"Giver Only"`),
				fieldRow("quest", "244", "givers", `[{"id":504,"kind":"npc"}]`),
			},
		},
		stmts: []oracle2.StatementRow{
			stmtRow("zone", "40", "name", "client", `"Westfall"`),
			stmtRow("zone", "40", "uimap_id", "client", "1436"),
			stmtRow("npc_spawn", "504", "points", "world:questie", `[{"x":30.93,"y":33.09,"map":40}]`),
			stmtRow("npc_spawn", "2251", "points", "world:questie", `[{"x":10,"y":10,"map":40}]`),
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "504"}:  "Defias Trapper",
			{Kind: "npc", ID: "2251"}: "Giant Yeti",
		},
	}
	h := newExtraRouter(q)
	// Objective-only quest (no givers/finishers) gets a map with O pins.
	doc := semtest.ParseHTML(t, getDetailHTML(t, h, "/quests/242"))
	sec := doc.Find("section[data-section='quest-locations']")
	if sec.Length() != 1 || sec.Find("a[href='/npcs/504'] circle[fill='#8fb3e8']").Length() != 1 {
		t.Fatalf("objective-only quest missing O pin section: %s", sec.Text())
	}
	// Item-only quest with no G/F returns no quest-locations section.
	docItem := semtest.ParseHTML(t, getDetailHTML(t, h, "/quests/243"))
	if docItem.Find("section[data-section='quest-locations']").Length() != 0 {
		t.Fatalf("item-only quest should not render quest-locations")
	}
	// Non-objective G-only quest keeps legacy legend byte-identical.
	docG := semtest.ParseHTML(t, getDetailHTML(t, h, "/quests/244"))
	legText := docG.Find("section[data-section='quest-locations'] figure.record-map figcaption").Text()
	if !strings.Contains(legText, "G pickup · T turn-in") || strings.Contains(legText, "O kill objective") || strings.Contains(legText, "(O)") {
		t.Errorf("legacy G-only legend changed: %q", legText)
	}
}
