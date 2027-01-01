package pgquestiepolestarvault

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

func findA(out []AssertionOut, origin, kind, prop, id string) *AssertionOut {
	for i := range out {
		if out[i].OriginKey == origin && out[i].Kind == kind && out[i].Property == prop && out[i].EntityID == id {
			return &out[i]
		}
	}
	return nil
}

func TestBuildAssertionsQuestie(t *testing.T) {
	rows := []VaultRow{
		{OriginKey: "questiedb", RecordKind: "questie:items", RecordKey: "1", Payload: map[string]any{"id": int64(1), "name": "Sword "}},
		{OriginKey: "questiedb", RecordKind: "questie:npcs", RecordKey: "2", Payload: map[string]any{"id": int64(2), "name": "Npc ", "zone": int64(7), "level": "24-25"}},
		{OriginKey: "questiedb", RecordKind: "questie:npcs", RecordKey: "3", Payload: map[string]any{"id": int64(3), "name": "Solo", "zone": int64(1), "level": "1"}},
		{OriginKey: "questiedb", RecordKind: "questie:npcs", RecordKey: "4", Payload: map[string]any{"id": int64(4), "name": "Bad", "zone": int64(1), "level": "x-y"}},
		{OriginKey: "questiedb", RecordKind: "questie:objects", RecordKey: "5", Payload: map[string]any{"id": int64(5), "name": "Obj", "zone": int64(2), "quest_ids": []any{}}},
		{OriginKey: "questiedb", RecordKind: "questie:objects", RecordKey: "6", Payload: map[string]any{"id": int64(6), "name": "Obj2", "zone": int64(3), "quest_ids": []int64{10, 20}}},
		{OriginKey: "questiedb", RecordKind: "questie:quests", RecordKey: "7", Payload: map[string]any{"id": int64(7), "title": "Title \t\n", "level": int64(5), "zone": int64(9), "objective_text": "Obj \n", "description": nil}},
		{OriginKey: "questiedb", RecordKind: "questie:items", RecordKey: "99", Payload: map[string]any{"id": int64(99), "name": "Excluded"}},
	}
	es := map[string]bool{"item:1": true, "npc:2": true, "npc:3": true, "npc:4": true, "object:5": true, "object:6": true, "quest:7": true}
	out, err := BuildAssertions(rows, es)
	if err != nil {
		t.Fatal(err)
	}
	if a := findA(out, "questiedb", "item", "name", "1"); a == nil || string(a.ValueJSON) != `"Sword "` {
		t.Errorf("item.name raw expected, got %v", a)
	} else if a.Layer != "world:questie" || a.SourceCommit != "5a68449a377a079b5266ded5ce8bcc132586de17" || a.TargetBuild != "1.60.1.69893" || a.Rank != "preferred" {
		t.Errorf("item meta %+v", a)
	}
	if a := findA(out, "questiedb", "npc", "level", "2"); a == nil || string(a.ValueJSON) != `[24,25]` {
		t.Errorf("npc level range %v", a)
	}
	if a := findA(out, "questiedb", "npc", "level", "3"); a == nil || string(a.ValueJSON) != `[1,1]` {
		t.Errorf("npc level single %v", a)
	}
	if a := findA(out, "questiedb", "npc", "level", "4"); a != nil {
		t.Errorf("unparsable level should skip, got %v", a)
	}
	if a := findA(out, "questiedb", "npc", "name", "2"); a == nil || string(a.ValueJSON) != `"Npc "` {
		t.Errorf("npc name raw %v", a)
	}
	if a := findA(out, "questiedb", "object", "quest_ids", "5"); a == nil || string(a.ValueJSON) != `[]` {
		t.Errorf("quest_ids empty %v", a)
	}
	if a := findA(out, "questiedb", "object", "quest_ids", "6"); a == nil || string(a.ValueJSON) != `[10,20]` {
		t.Errorf("quest_ids %v", a)
	}
	if a := findA(out, "questiedb", "quest", "title", "7"); a == nil || string(a.ValueJSON) != `"Title"` {
		t.Errorf("quest title rstrip %v", a)
	}
	if a := findA(out, "questiedb", "quest", "objective_text", "7"); a == nil || string(a.ValueJSON) != `"Obj"` {
		t.Errorf("objective rstrip %v", a)
	}
	if a := findA(out, "questiedb", "quest", "description", "7"); a != nil {
		t.Errorf("null description should skip %v", a)
	}
	if a := findA(out, "questiedb", "item", "name", "99"); a != nil {
		t.Errorf("entitySet exclusion failed %v", a)
	}
	// sorted by Origin,Kind,Property,numeric id
	for i := 1; i < len(out); i++ {
		a, b := out[i-1], out[i]
		if a.OriginKey == b.OriginKey && a.Kind == b.Kind && a.Property == b.Property {
			ai, _ := strconv.ParseInt(a.EntityID, 10, 64)
			bi, _ := strconv.ParseInt(b.EntityID, 10, 64)
			if ai > bi {
				t.Error("not sorted")
			}
		}
	}
}

func TestBuildAssertionsPolestar(t *testing.T) {
	rows := []VaultRow{
		{OriginKey: "polestar", RecordKind: "polestar:item", RecordKey: "1", Payload: map[string]any{"id": int64(1), "name": "PItem "}},
		{OriginKey: "polestar", RecordKind: "polestar:npc", RecordKey: "2", Payload: map[string]any{"id": int64(2), "name": "PNpc", "subname": "Sub \n", "level_min": int64(3), "level_max": int64(5)}},
		{OriginKey: "polestar", RecordKind: "polestar:npc", RecordKey: "3", Payload: map[string]any{"id": int64(3), "name": "P3", "subname": nil, "level_min": int64(1), "level_max": nil}},
		{OriginKey: "polestar", RecordKind: "polestar:object", RecordKey: "4", Payload: map[string]any{"id": int64(4), "name": "PObj", "type": int64(2)}},
		{OriginKey: "polestar", RecordKind: "polestar:quest", RecordKey: "5", Payload: map[string]any{"id": int64(5), "title": "PQ ", "level": int64(10), "min_level": int64(8), "money_copper": int64(123), "side": int64(1), "type": int64(2), "zone_area": int64(44), "classes": int64(255), "races": int64(8589934770)}},
		{OriginKey: "polestar", RecordKind: "polestar:quest", RecordKey: "6", Payload: map[string]any{"id": json.Number("6"), "title": "Q6", "level": nil, "min_level": nil, "money_copper": nil, "side": nil, "type": nil, "zone_area": nil, "classes": nil, "races": json.Number("0")}},
	}
	es := map[string]bool{"item:1": true, "npc:2": true, "npc:3": true, "object:4": true, "quest:5": true, "quest:6": true}
	out, _ := BuildAssertions(rows, es)
	if a := findA(out, "polestar", "item", "name", "1"); a == nil || string(a.ValueJSON) != `"PItem "` {
		t.Errorf("polestar item raw %v", a)
	}
	if a := findA(out, "polestar", "npc", "subname", "2"); a == nil || string(a.ValueJSON) != `"Sub"` {
		t.Errorf("subname rstrip %v", a)
	}
	if a := findA(out, "polestar", "npc", "level", "2"); a == nil || string(a.ValueJSON) != `[3,5]` {
		t.Errorf("polestar npc level %v", a)
	}
	if a := findA(out, "polestar", "npc", "level", "3"); a != nil {
		t.Errorf("level with null max should skip %v", a)
	}
	if a := findA(out, "polestar", "quest", "title", "5"); a == nil || string(a.ValueJSON) != `"PQ "` {
		t.Errorf("polestar quest title raw %v", a)
	}
	if a := findA(out, "polestar", "quest", "money", "5"); a == nil || string(a.ValueJSON) != `123` {
		t.Errorf("money from money_copper %v", a)
	}
	if a := findA(out, "polestar", "quest", "zone", "5"); a == nil || string(a.ValueJSON) != `44` {
		t.Errorf("zone from zone_area %v", a)
	}
	if a := findA(out, "polestar", "quest", "races", "5"); a == nil || string(a.ValueJSON) != `"8589934770"` {
		t.Errorf("races stringified %v", a)
	} else if a.Layer != "world:polestar" || a.SourceCommit != "ca47a79499df17026c035db02f5f7e173740856e" || a.TargetBuild != "1.60.1.71346" {
		t.Errorf("polestar meta %+v", a)
	}
	if a := findA(out, "polestar", "quest", "races", "6"); a == nil || string(a.ValueJSON) != `"0"` {
		t.Errorf("races 0 %v", a)
	}
	if a := findA(out, "polestar", "quest", "level", "6"); a != nil {
		t.Errorf("null level should skip %v", a)
	}
	// entity exclusion: remove quest:5
	out2, _ := BuildAssertions(rows, map[string]bool{"quest:6": true})
	if findA(out2, "polestar", "quest", "races", "5") != nil {
		t.Error("entity exclusion polestar failed")
	}
}

func TestRunGoPureImportsAST(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "run.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	banned := map[string]bool{"os": true, "database/sql": true, "github.com/jackc/pgx/v5": true, "github.com/jackc/pgx/v5/pgxpool": true, "modernc.org/sqlite": true, "os/exec": true}
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		if banned[p] {
			t.Errorf("run.go imports banned %q", p)
		}
		if strings.HasPrefix(p, "github.com/ianweedlun/notthott/head/internal/") {
			t.Errorf("run.go imports internal %q", p)
		}
	}
}

func TestDigestDeterministicAndExpectedCountsShape(t *testing.T) {
	rows := []VaultRow{{OriginKey: "questiedb", RecordKind: "questie:items", RecordKey: "1", Payload: map[string]any{"id": int64(1), "name": "A"}}}
	out, _ := BuildAssertions(rows, map[string]bool{"item:1": true})
	d1 := AssertionDigest(out)
	rev := append([]AssertionOut(nil), out...)
	if AssertionDigest(rev) != d1 {
		t.Error("digest order dependent")
	}
	if len(ExpectedCountsByKey()) != 27 {
		t.Errorf("expected 27 groups got %d", len(ExpectedCountsByKey()))
	}
	var sum int64
	for _, v := range ExpectedCountsByKey() {
		sum += v
	}
	if sum != 210100 {
		t.Errorf("expected sum 210100 got %d", sum)
	}
}
