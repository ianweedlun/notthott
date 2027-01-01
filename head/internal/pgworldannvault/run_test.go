package pgworldannvault

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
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

func TestBuildAssertionsEGLink(t *testing.T) {
	// Real race_mask values verified in pinned SQLite, e.g. 'ffffffffffffffff'
	// (quest 1), 'aa2aaaaa4e0ab3b2' (quest 2), '0000000100000008'.
	rows := []VaultRow{
		{OriginKey: "eglink-world", RecordKind: "eglink:creature_details", RecordKey: "2", Payload: map[string]any{"creature_id": int64(2), "name": "Npc \t\r\n", "title": " Sub \n"}},
		{OriginKey: "eglink-world", RecordKind: "eglink:creature_details", RecordKey: "3", Payload: map[string]any{"creature_id": int64(3), "name": nil, "title": "  "}},
		{OriginKey: "eglink-world", RecordKind: "eglink:object_details", RecordKey: "5", Payload: map[string]any{"object_id": int64(5), "name": "Obj ", "type": int64(2)}},
		{OriginKey: "eglink-world", RecordKind: "eglink:quests", RecordKey: "7", Payload: map[string]any{"quest_id": int64(7), "title": "Title \t\n", "level": int64(5), "min_level": int64(1), "money": int64(123), "quest_type": int64(2), "race_mask": "ffffffffffffffff", "zone_area_id": int64(9), "description": "Hi$B\r\nThere  \r\n", "objectives_text": "Obj$BText\r\n"}},
		{OriginKey: "eglink-world", RecordKind: "eglink:quests", RecordKey: "8", Payload: map[string]any{"quest_id": int64(8), "title": "Q8", "level": nil, "min_level": nil, "money": nil, "quest_type": nil, "race_mask": "ff", "zone_area_id": int64(0), "description": nil, "objectives_text": nil}},
		{OriginKey: "eglink-world", RecordKind: "eglink:quests", RecordKey: "9", Payload: map[string]any{"quest_id": int64(9), "title": "Q9", "level": nil, "min_level": nil, "money": nil, "quest_type": nil, "race_mask": "zz", "zone_area_id": nil, "description": nil, "objectives_text": nil}},
		{OriginKey: "eglink-world", RecordKind: "eglink:quests", RecordKey: "99", Payload: map[string]any{"quest_id": int64(99), "title": "Excluded", "level": int64(1), "min_level": nil, "money": nil, "quest_type": nil, "race_mask": "10", "zone_area_id": nil, "description": nil, "objectives_text": nil}},
	}
	es := map[string]bool{"npc:2": true, "npc:3": true, "object:5": true, "quest:7": true, "quest:8": true, "quest:9": true}
	out, err := BuildAssertions(rows, es)
	if err != nil {
		t.Fatal(err)
	}
	if a := findA(out, "eglink-world", "npc", "name", "2"); a == nil || string(a.ValueJSON) != `"Npc"` {
		t.Errorf("npc name rstrip %v", a)
	} else if a.Layer != "world:eglink" || a.Source != "world:eglink" || a.SourceCommit != "36695d3301cdd49d4787ae2cca20547ae95e7a7e" || a.TargetBuild != "1.60.1.71542" || a.Rank != "preferred" {
		t.Errorf("npc meta %+v", a)
	}
	if a := findA(out, "eglink-world", "npc", "subname", "2"); a == nil || string(a.ValueJSON) != `" Sub"` {
		t.Errorf("npc subname %v", a)
	}
	if a := findA(out, "eglink-world", "npc", "name", "3"); a != nil {
		t.Errorf("null npc name should skip %v", a)
	}
	if a := findA(out, "eglink-world", "npc", "subname", "3"); a != nil {
		t.Errorf("blank npc title should skip %v", a)
	}
	if a := findA(out, "eglink-world", "object", "name", "5"); a == nil || string(a.ValueJSON) != `"Obj"` {
		t.Errorf("object name %v", a)
	}
	if a := findA(out, "eglink-world", "object", "type", "5"); a == nil || string(a.ValueJSON) != `2` {
		t.Errorf("object type %v", a)
	}
	if a := findA(out, "eglink-world", "quest", "title", "7"); a == nil || string(a.ValueJSON) != `"Title"` {
		t.Errorf("quest title %v", a)
	}
	if a := findA(out, "eglink-world", "quest", "races", "7"); a == nil || string(a.ValueJSON) != `"18446744073709551615"` {
		t.Errorf("race_mask uint64 max %v", a)
	}
	if a := findA(out, "eglink-world", "quest", "races", "8"); a == nil || string(a.ValueJSON) != `"255"` {
		t.Errorf("race_mask ff %v", a)
	}
	if a := findA(out, "eglink-world", "quest", "races", "9"); a != nil {
		t.Errorf("invalid hex race_mask should skip %v", a)
	}
	if a := findA(out, "eglink-world", "quest", "type", "7"); a == nil || string(a.ValueJSON) != `2` {
		t.Errorf("quest type from quest_type %v", a)
	}
	if a := findA(out, "eglink-world", "quest", "zone", "7"); a == nil || string(a.ValueJSON) != `9` {
		t.Errorf("quest zone %v", a)
	}
	if a := findA(out, "eglink-world", "quest", "zone", "8"); a != nil {
		t.Errorf("zone 0 should skip %v", a)
	}
	if a := findA(out, "eglink-world", "quest", "description", "7"); a == nil || string(a.ValueJSON) != "\"Hi\\n\\nThere\"" {
		t.Errorf("decodeEGText description %v", a)
	}
	if a := findA(out, "eglink-world", "quest", "objective_text", "7"); a == nil || string(a.ValueJSON) != "\"Obj\\nText\"" {
		t.Errorf("decodeEGText objectives %v", a)
	}
	if a := findA(out, "eglink-world", "quest", "title", "99"); a != nil {
		t.Errorf("entitySet exclusion failed %v", a)
	}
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

func TestBuildAssertionsFF(t *testing.T) {
	rows := []VaultRow{
		{OriginKey: "foreverfraddons-db", RecordKind: "ffdb:vend", RecordKey: "10", Payload: map[string]any{"entity_key": "10", "value": []any{json.Number("3"), float64(2), int64(2), int64(99)}}},
		{OriginKey: "foreverfraddons-db", RecordKind: "ffdb:start", RecordKey: "11", Payload: map[string]any{"entity_key": "11", "value": float64(20)}},
		{OriginKey: "foreverfraddons-db", RecordKind: "ffdb:start", RecordKey: "10", Payload: map[string]any{"entity_key": "10", "value": json.Number("20")}},
		{OriginKey: "foreverfraddons-db", RecordKind: "ffdb:start", RecordKey: "12", Payload: map[string]any{"entity_key": "12", "value": int64(20)}},
		{OriginKey: "foreverfraddons-db", RecordKind: "ffdb:drop", RecordKey: "3", Payload: map[string]any{"entity_key": "3", "value": []any{json.Number("10"), json.Number("3000")}}},
		{OriginKey: "foreverfraddons-db", RecordKind: "ffdb:drop", RecordKey: "2", Payload: map[string]any{"entity_key": "2", "value": []any{int64(10), int64(0), int64(10), int64(5000)}}},
		{OriginKey: "foreverfraddons-db", RecordKind: "ffdb:drop", RecordKey: "4", Payload: map[string]any{"entity_key": "4", "value": []any{int64(10)}}},
	}
	es := map[string]bool{"item:10": true, "item:11": true, "npc:2": true, "npc:3": true, "quest:20": true}
	out, err := BuildAssertions(rows, es)
	if err != nil {
		t.Fatal(err)
	}
	a := findA(out, "foreverfraddons-db", "item_source", "sold_by", "10")
	if a == nil {
		t.Fatal("sold_by missing")
	}
	var sold struct {
		NPCIDs       []int64 `json:"npc_ids"`
		Count        int     `json:"count"`
		Attribution  string  `json:"attribution"`
		Source       string  `json:"source"`
		TargetBuild  string  `json:"target_build"`
		SliceBuild   string  `json:"slice_build"`
		SourceCommit string  `json:"source_commit"`
	}
	if err := json.Unmarshal(a.ValueJSON, &sold); err != nil {
		t.Fatal(err)
	}
	if len(sold.NPCIDs) != 2 || sold.NPCIDs[0] != 2 || sold.NPCIDs[1] != 3 || sold.Count != 2 {
		t.Errorf("sold_by npc_ids/count %+v raw %s", sold, a.ValueJSON)
	}
	if sold.Attribution != FFAttribution || sold.Source != "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend" || sold.TargetBuild != "1.60.1.71542" || sold.SliceBuild != "2026-12-29" || sold.SourceCommit != FFCommit {
		t.Errorf("sold_by envelope %+v", sold)
	}
	if a.Layer != "annot:foreverfraddons" || a.Source != "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend" {
		t.Errorf("sold_by assertion meta %+v", a)
	}
	s := findA(out, "foreverfraddons-db", "quest", "starter_items", "20")
	if s == nil || string(s.ValueJSON) != `[{"id":10,"kind":"item"},{"id":11,"kind":"item"}]` {
		t.Errorf("starter_items links sorted %v", s)
	}
	d := findA(out, "foreverfraddons-db", "item_source", "dropped_by", "10")
	if d == nil {
		t.Fatal("dropped_by missing")
	}
	var dropped struct {
		NPCs []struct {
			NPCID          int64 `json:"npc_id"`
			ChancePer10000 int64 `json:"chance_per_10000"`
		} `json:"npcs"`
		Count int `json:"count"`
	}
	if err := json.Unmarshal(d.ValueJSON, &dropped); err != nil {
		t.Fatal(err)
	}
	if dropped.Count != 2 || len(dropped.NPCs) != 2 || dropped.NPCs[0].NPCID != 2 || dropped.NPCs[0].ChancePer10000 != 0 || dropped.NPCs[1].NPCID != 3 || dropped.NPCs[1].ChancePer10000 != 3000 {
		t.Errorf("dropped_by first-wins chance0 %+v raw %s", dropped, d.ValueJSON)
	}
	if d.Source != "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop" {
		t.Errorf("dropped_by source %q", d.Source)
	}
	// npc 4 entity absent and odd-length: no extra dropped_by entries beyond item 10.
	if findA(out, "foreverfraddons-db", "item_source", "dropped_by", "4") != nil {
		t.Error("odd-length drop row should be skipped")
	}
}

func TestRunGoPureImportsAST(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "run.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	banned := map[string]bool{"os": true, "database/sql": true, "github.com/jackc/pgx/v5": true, "github.com/jackc/pgx/v5/pgxpool": true, "modernc.org/sqlite": true, "os/exec": true, "io/ioutil": true}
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

func TestSourceGuards(t *testing.T) {
	for _, name := range []string{"run.go", "ingest.go", "pg.go"} {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		for _, banned := range []string{"os/exec", "source_domain_stats", "public.statements", "github.com/ianweedlun/notthott/head/internal/"} {
			if strings.Contains(s, banned) {
				t.Errorf("%s contains banned %q", name, banned)
			}
		}
	}
	// Only ingest.go may import database/sql / sqlite driver (non-test).
	for _, name := range []string{"run.go", "pg.go"} {
		b, _ := os.ReadFile(name)
		if strings.Contains(string(b), "modernc.org/sqlite") || strings.Contains(string(b), `"database/sql"`) {
			t.Errorf("%s must not import database/sql or sqlite driver", name)
		}
	}
}

func TestDigestDeterministicAndExpectedCountsShape(t *testing.T) {
	rows := []VaultRow{{OriginKey: "eglink-world", RecordKind: "eglink:object_details", RecordKey: "1", Payload: map[string]any{"object_id": int64(1), "name": "A", "type": int64(1)}}}
	out, _ := BuildAssertions(rows, map[string]bool{"object:1": true})
	d1 := AssertionDigest(out)
	rev := append([]AssertionOut(nil), out...)
	if AssertionDigest(rev) != d1 {
		t.Error("digest order dependent")
	}
	if len(ExpectedCountsByKey()) != 16 {
		t.Errorf("expected 16 groups got %d", len(ExpectedCountsByKey()))
	}
	var sum int64
	for _, v := range ExpectedCountsByKey() {
		sum += v
	}
	if sum != 70676 {
		t.Errorf("expected sum 70676 got %d", sum)
	}
}
