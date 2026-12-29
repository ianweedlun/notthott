package oracle

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/pipeline/cjber"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
	"github.com/ianweedlun/notthott/head/internal/pipeline/polestar"
	"github.com/ianweedlun/notthott/head/internal/pipeline/questie"
	"github.com/ianweedlun/notthott/head/internal/pipeline/zone"
)

func i64p(v int64) *int64 { return &v }

// Evidence (LEVEL-POOL-VALIDATION-2026-12-26.md): E->Q->P 13/13 vs live Q->P->E
// 3/13 (E->P->Q 10/13); changes only 19/6,359 quest level winners.
func TestQuestLevelV15LadderAndConflicts(t *testing.T) {
	cases := []struct {
		name       string
		hasQ       bool
		qq         questie.QuestRow
		hasP       bool
		pq         polestar.QuestRow
		hasE       bool
		eq         eglink.QuestRow
		wantLvl    *int64
		wantLayer  string
		wantLayers []string // expected losing layers in conflict order
		wantVals   []string // expected conflict ValueJSON strings
	}{
		{
			name: "E positive beats Q and P",
			hasQ: true, qq: questie.QuestRow{Level: i64p(55)},
			hasP: true, pq: polestar.QuestRow{Level: i64p(58)},
			hasE: true, eq: eglink.QuestRow{Level: i64p(60)},
			wantLvl: i64p(60), wantLayer: eglink.Layer,
			wantLayers: []string{questie.Layer, polestar.Layer}, wantVals: []string{"55", "58"},
		},
		{
			name: "E=0 skipped so Q wins over P",
			hasQ: true, qq: questie.QuestRow{Level: i64p(40)},
			hasP: true, pq: polestar.QuestRow{Level: i64p(35)},
			hasE: true, eq: eglink.QuestRow{Level: i64p(0)},
			wantLvl: i64p(40), wantLayer: questie.Layer,
			wantLayers: []string{polestar.Layer}, wantVals: []string{"35"},
		},
		{
			name: "E negative skipped so Q wins",
			hasQ: true, qq: questie.QuestRow{Level: i64p(41)},
			hasE: true, eq: eglink.QuestRow{Level: i64p(-1)},
			wantLvl: i64p(41), wantLayer: questie.Layer,
		},
		{
			name: "E absent Q wins over P",
			hasQ: true, qq: questie.QuestRow{Level: i64p(30)},
			hasP: true, pq: polestar.QuestRow{Level: i64p(28)},
			wantLvl: i64p(30), wantLayer: questie.Layer,
			wantLayers: []string{polestar.Layer}, wantVals: []string{"28"},
		},
		{
			name: "P wins when E=0 and Q absent",
			hasP: true, pq: polestar.QuestRow{Level: i64p(25)},
			hasE: true, eq: eglink.QuestRow{Level: i64p(0)},
			wantLvl: i64p(25), wantLayer: polestar.Layer,
		},
		{
			name: "P wins when E and Q absent",
			hasP: true, pq: polestar.QuestRow{Level: i64p(26)},
			wantLvl: i64p(26), wantLayer: polestar.Layer,
		},
		{
			name: "equal values emit no conflicts",
			hasQ: true, qq: questie.QuestRow{Level: i64p(60)},
			hasP: true, pq: polestar.QuestRow{Level: i64p(60)},
			hasE: true, eq: eglink.QuestRow{Level: i64p(60)},
			wantLvl: i64p(60), wantLayer: eglink.Layer,
		},
		{
			name: "only E=0 sentinel emits nothing",
			hasE: true, eq: eglink.QuestRow{Level: i64p(0)},
		},
	}

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			qid := int64(9000 + i)
			b := newBuilder(DefaultTargetBuild)
			gotLvl, err := emitQuestLevel(b, qid, tc.hasQ, tc.qq, tc.hasP, tc.pq, tc.hasE, tc.eq)
			if err != nil {
				t.Fatalf("emitQuestLevel: %v", err)
			}
			if tc.wantLvl == nil {
				if gotLvl != nil || len(b.stmts) != 0 {
					t.Fatalf("expected no statements, got lvl=%v stmts=%d", gotLvl, len(b.stmts))
				}
				return
			}
			if gotLvl == nil || *gotLvl != *tc.wantLvl {
				t.Fatalf("returned winner = %v, want %d", gotLvl, *tc.wantLvl)
			}
			wantBaseGUID := fmt.Sprintf("quest:%d:level:1", qid)
			if len(b.stmts) == 0 {
				t.Fatal("expected base statement")
			}
			base := b.stmts[0]
			if base.GUID != wantBaseGUID || base.Layer != tc.wantLayer || base.ValueJSON != fmt.Sprint(*tc.wantLvl) {
				t.Errorf("base = (%s, layer=%s, val=%s), want (%s, %s, %d)",
					base.GUID, base.Layer, base.ValueJSON, wantBaseGUID, tc.wantLayer, *tc.wantLvl)
			}
			if gotLayer := layerForSource(tc.wantLayer); gotLayer != tc.wantLayer {
				t.Errorf("layerForSource(%s) = %s", tc.wantLayer, gotLayer)
			}
			var confStmts []string
			for _, s := range b.stmts[1:] {
				confStmts = append(confStmts, s.ValueJSON)
				if s.GUID != fmt.Sprintf("quest:%d:level:c%d", qid, len(confStmts)) {
					t.Errorf("conflict %d GUID = %s", len(confStmts), s.GUID)
				}
				var num int64
				if err := json.Unmarshal([]byte(s.ValueJSON), &num); err != nil {
					t.Errorf("conflict value %q not numeric JSON: %v", s.ValueJSON, err)
				}
			}
			if !reflect.DeepEqual(confStmts, tc.wantVals) {
				t.Errorf("conflict values = %v, want %v", confStmts, tc.wantVals)
			}
			if len(b.quals) != len(tc.wantVals) {
				t.Fatalf("qualifier count = %d, want %d", len(b.quals), len(tc.wantVals))
			}
			for j, q := range b.quals {
				if q.GUID != fmt.Sprintf("quest:%d:level:c%d", qid, j+1) || q.Qualifier != "conflict_with_layer" {
					t.Errorf("qual %d unexpected: %+v", j, q)
				}
				if q.ValueJSON != fmt.Sprintf("%q", tc.wantLayer) {
					t.Errorf("qual value = %s, want %q", q.ValueJSON, tc.wantLayer)
				}
				confLayer := b.stmts[j+1].Layer
				if j < len(tc.wantLayers) && confLayer != tc.wantLayers[j] {
					t.Errorf("conflict layer = %s, want %s", confLayer, tc.wantLayers[j])
				}
			}
		})
	}
}

func TestNPCLevelV15PointVsSpanAndConflicts(t *testing.T) {
	cdiff := map[int64][2]int64{555: {30, 35}}
	cases := []struct {
		name      string
		q, p, e   []int64
		want      []int64
		wantLayer string
	}{
		{"P span beats Q point (npc 1252)", []int64{8, 8}, []int64{8, 12}, nil, []int64{8, 12}, polestar.Layer},
		{"Q equal point with non-span P stays Q", []int64{40, 40}, []int64{40, 40}, nil, []int64{40, 40}, questie.Layer},
		{"Q span beats equal P span", []int64{14, 16}, []int64{14, 16}, nil, []int64{14, 16}, questie.Layer},
		{"Q non-point span not demoted", []int64{14, 16}, []int64{14, 18}, nil, []int64{14, 16}, questie.Layer},
		{"Q absent P span wins", nil, []int64{8, 12}, nil, []int64{8, 12}, polestar.Layer},
		{"Q and P absent cdiff hit", nil, nil, nil, []int64{30, 35}, "client"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, src := chooseNPCLevel(tc.q, tc.p, cdiff, 555, tc.e)
			if !reflect.DeepEqual(got, tc.want) || src != tc.wantLayer {
				t.Errorf("chooseNPCLevel = (%v, %s), want (%v, %s)", got, src, tc.want, tc.wantLayer)
			}
		})
	}
	// Only eRange (no cdiff row for nid 999) -> eglink.Layer.
	if got, src := chooseNPCLevel(nil, nil, cdiff, 999, []int64{11, 13}); !reflect.DeepEqual(got, []int64{11, 13}) || src != eglink.Layer {
		t.Errorf("only eRange chooseNPCLevel = (%v, %s)", got, src)
	}

	// P span wins over Q point: symmetric conflict carries the Q loser [8,8].
	b := newBuilder(DefaultTargetBuild)
	emitNPCLevel(b, 1252, []int64{8, 8}, []int64{8, 12}, nil, nil)
	if len(b.stmts) != 2 || len(b.quals) != 1 {
		t.Fatalf("expected 2 stmts + 1 qual, got %d/%d", len(b.stmts), len(b.quals))
	}
	if b.stmts[0].GUID != "npc:1252:level:1" || b.stmts[0].ValueJSON != "[8,12]" || b.stmts[0].Layer != polestar.Layer {
		t.Errorf("npc base = %+v", b.stmts[0])
	}
	c := b.stmts[1]
	if c.GUID != "npc:1252:level:c1" || c.ValueJSON != "[8,8]" || c.Layer != questie.Layer {
		t.Errorf("npc conflict = %+v, want [8,8] on questie layer", c)
	}
	if b.quals[0].GUID != c.GUID || b.quals[0].ValueJSON != `"world:polestar"` {
		t.Errorf("npc conflict qual = %+v", b.quals[0])
	}

	// Q wins over differing P span: conflict still carries the P loser.
	b2 := newBuilder(DefaultTargetBuild)
	emitNPCLevel(b2, 2174, []int64{14, 16}, []int64{14, 18}, nil, nil)
	if len(b2.stmts) != 2 || b2.stmts[0].Layer != questie.Layer || b2.stmts[1].ValueJSON != "[14,18]" {
		t.Errorf("Q winner conflict emission wrong: %+v", b2.stmts)
	}
}

func TestLoadForeverZoneAnchorsV15(t *testing.T) {
	dir := t.TempDir()

	missing, err := loadForeverZoneAnchors(filepath.Join(dir, "does-not-exist.json"))
	if err != nil || missing == nil || len(missing) != 0 {
		t.Fatalf("missing file should yield empty non-nil map, got %v err=%v", missing, err)
	}

	validPath := filepath.Join(dir, "anchors.json")
	valid := `{"rules_version":"1.5","retrieved_date":"2026-12-26","anchors":[
		{"area_id":40,"min":9,"max":18,"source_url":"https://www.wowhead.com/forever/zone=40","attribution":"Wowhead Forever ref"},
		{"area_id":17,"min":10,"max":33,"source_url":"https://www.wowhead.com/forever/zone=17","attribution":"Wowhead Forever ref"}
	]}`
	if err := os.WriteFile(validPath, []byte(valid), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := loadForeverZoneAnchors(validPath)
	if err != nil {
		t.Fatalf("load valid: %v", err)
	}
	if len(got) != 2 || got[40].minL != 9 || got[40].maxL != 18 || got[40].method != "anchor_forever" ||
		got[40].attribution != "Wowhead Forever ref — https://www.wowhead.com/forever/zone=40" ||
		got[17].minL != 10 || got[17].maxL != 33 {
		t.Fatalf("unexpected loaded anchors: %+v", got)
	}

	badCases := map[string]string{
		"malformed json": `{"anchors": [`,
		"area_id zero":   `{"anchors":[{"area_id":0,"min":1,"max":5}]}`,
		"min zero":       `{"anchors":[{"area_id":5,"min":0,"max":5}]}`,
		"max below min":  `{"anchors":[{"area_id":5,"min":10,"max":5}]}`,
	}
	for name, body := range badCases {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".json")
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := loadForeverZoneAnchors(p); err == nil {
				t.Fatalf("expected loud error for %s", name)
			}
		})
	}
}

// TestZoneLevelUnifiedV15Emitter verifies the single derivation loop emits both
// zone.level_range (object, rules_version "1.5") and zone_level.level_range
// ("min-max") with identical endpoints for conflict-free and conflicting areas,
// anchor_forever priority, open-world-only exploration, and instance filtering.
func TestZoneLevelUnifiedV15Emitter(t *testing.T) {
	cl := &client.Data{
		AreaIDs: map[int64]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true},
		// area 3: raid instance 2 with stray expl only -> no band (16018 analogue)
		// area 4: open-world 0 with expl levels -> derived_client_exploration
		// area 5: instance 2 with expl + 5 quest levels -> quest derived wins
		// area 6: missing Map row (-1) with expl only -> excluded -> no band
		AreaMapInstanceType: map[int64]int{1: 0, 2: 0, 3: 2, 4: 0, 5: 2, 6: -1},
		AreaExplLvl:         map[int64]int64{3: 37, 4: 22, 5: 30, 6: 25},
		AreaParents:         map[int64]int64{},
		UIMapToArea:         map[int64]int64{101: 1, 102: 2},
	}
	cData := &cjber.Data{
		ZoneLevels: []cjber.ZoneLevelRow{
			{UIMapID: 101, MinLevel: 10, MaxLevel: 20, Attribution: "wiki_fact"},
			{UIMapID: 102, MinLevel: 15, MaxLevel: 25, Attribution: "wiki_fact"},
		},
	}
	questZoneMap := map[int64][]int64{
		1: {10, 11, 12, 13, 20},
		5: {40, 41, 42, 43, 44},
	}
	forever := map[int64]foreverAnchor{
		1: {minL: 9, maxL: 18, method: "anchor_forever", attribution: "Ref attr — https://example.test/zone=1"},
	}

	b := newBuilder(DefaultTargetBuild)
	if err := addZoneLevelConflicts(b, cl, cData, questZoneMap, nil, nil, nil, forever); err != nil {
		t.Fatalf("addZoneLevelConflicts: %v", err)
	}

	type pair struct {
		obj              *zone.LevelRange
		objKeys          int
		objLayer, objSrc string
		strVal           string
		strLayer, strSrc string
	}
	got := make(map[string]*pair)
	zoneConfCount := make(map[string]int)
	zlConfCount := make(map[string]int)

	for _, st := range b.stmts {
		switch st.Kind {
		case "zone":
			if st.Property != "level_range" {
				t.Fatalf("unexpected zone prop %s", st.Property)
			}
			if !strings.HasSuffix(st.GUID, ":1") {
				zoneConfCount[st.EntityID]++
				continue
			}
			p := got[st.EntityID]
			if p == nil {
				p = &pair{}
				got[st.EntityID] = p
			}
			var keys map[string]json.RawMessage
			if err := json.Unmarshal([]byte(st.ValueJSON), &keys); err != nil {
				t.Fatalf("zone value json: %v", err)
			}
			p.objKeys = len(keys)
			var lr zone.LevelRange
			if err := json.Unmarshal([]byte(st.ValueJSON), &lr); err != nil {
				t.Fatalf("decode LevelRange: %v", err)
			}
			p.obj = &lr
			p.objLayer, p.objSrc = st.Layer, st.Source.(string)
		case "zone_level":
			if strings.HasSuffix(st.GUID, ":1") {
				p := got[st.EntityID]
				if p == nil {
					p = &pair{}
					got[st.EntityID] = p
				}
				if err := json.Unmarshal([]byte(st.ValueJSON), &p.strVal); err != nil {
					t.Fatalf("decode zone_level string: %v", err)
				}
				p.strLayer, p.strSrc = st.Layer, st.Source.(string)
			} else {
				zlConfCount[st.EntityID]++
			}
		}
	}

	if len(got) != 4 {
		t.Fatalf("areas with level_range = %d (%v), want 4 (1, 2, 4, 5)", len(got), got)
	}
	for _, aid := range []string{"1", "2", "4", "5"} {
		p := got[aid]
		if p == nil || p.obj == nil {
			t.Fatalf("area %s missing zone object", aid)
		}
		if p.objKeys != 11 {
			t.Errorf("area %s LevelRange JSON keys = %d, want 11", aid, p.objKeys)
		}
		wantStr := fmt.Sprintf("%d-%d", p.obj.Min, p.obj.Max)
		if p.strVal != wantStr {
			t.Errorf("area %s endpoints differ: zone %s vs zone_level %s", aid, wantStr, p.strVal)
		}
		// Emitted rules_version must track builder RulesVersion (no literal test pin).
		if p.obj.RulesVersion != RulesVersion || p.obj.SourceBuild != DefaultTargetBuild {
			t.Errorf("area %s rules/build = %s/%s", aid, p.obj.RulesVersion, p.obj.SourceBuild)
		}
		if p.objLayer != "oracle:zone_levels" || p.strLayer != "oracle:zone_levels" ||
			p.objSrc != "oracle:zone_levels."+p.obj.Method || p.strSrc != p.objSrc {
			t.Errorf("area %s layer/src mismatch: obj=(%s,%s) str=(%s,%s)", aid, p.objLayer, p.objSrc, p.strLayer, p.strSrc)
		}
		if zoneConfCount[aid] != 0 {
			t.Errorf("area %s emitted %d zone.level_range conflicts, want 0", aid, zoneConfCount[aid])
		}
	}

	if p := got["1"]; p.obj.Min != 9 || p.obj.Max != 18 || p.obj.Method != "anchor_forever" ||
		p.obj.Tier != "anchor" || p.obj.Label != "forever_reference_anchor" || p.obj.Derivation != "reference_fact" {
		t.Errorf("area 1 forever anchor not chosen or fields wrong: %+v", p.obj)
	} else {
		if zlConfCount["1"] == 0 {
			t.Errorf("area 1 expected zone_level conflicts against disagreeing derived/wiki values, got 0")
		}
	}
	if p := got["2"]; p.obj.Method != "anchor_wiki" || p.obj.Tier != "anchor" || p.obj.Min != 15 || p.obj.Max != 25 {
		t.Errorf("area 2 anchor_wiki expected when no forever anchor: %+v", p.obj)
	} else if zlConfCount["2"] != 0 {
		// area 2 has no derived candidates so conflict-free; still both rows emitted.
		t.Errorf("area 2 unexpected zone_level conflicts: %d", zlConfCount["2"])
	}
	if p := got["4"]; p.obj.Method != "derived_client_exploration" || p.obj.Min != 22 || p.obj.Max != 22 {
		t.Errorf("area 4 open-world exploration expected: %+v", p.obj)
	}
	if p := got["5"]; p.obj.Method != "derived_quest_levels" || p.obj.Min != 41 || p.obj.Max != 43 {
		t.Errorf("area 5 raid instance must exclude exploration and use quests: %+v", p.obj)
	}
	if _, ok := got["3"]; ok {
		t.Errorf("raid area 3 with only stray exploration must emit no level_range row")
	}
	if _, ok := got["6"]; ok {
		t.Errorf("area 6 with missing Map row (-1) exploration must be excluded -> no band")
	}
}
