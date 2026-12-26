package oracle

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/pipeline/cjber"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
)

func TestNumericConflictValuesAreJSONNumbers(t *testing.T) {
	b := newBuilder(DefaultTargetBuild)

	if err := b.addBase("quest", 101, "level", int64(60), "client:Quest"); err != nil {
		t.Fatalf("addBase level: %v", err)
	}
	if err := b.addConflict("quest", 101, "level", "client", "world:polestar", int64(33)); err != nil {
		t.Fatalf("addConflict level: %v", err)
	}
	lvlConflict := b.stmts[len(b.stmts)-1]
	var lvlVal any
	if err := json.Unmarshal([]byte(lvlConflict.ValueJSON), &lvlVal); err != nil {
		t.Fatalf("unmarshal level ValueJSON %q: %v", lvlConflict.ValueJSON, err)
	}
	if f, ok := lvlVal.(float64); !ok || f != 33 {
		t.Errorf("level conflict ValueJSON = %s (%T), want JSON number 33", lvlConflict.ValueJSON, lvlVal)
	}
	var s string
	if err := json.Unmarshal([]byte(lvlConflict.ValueJSON), &s); err == nil {
		t.Errorf("level conflict ValueJSON %q unmarshaled into string; want numeric JSON", lvlConflict.ValueJSON)
	}

	if err := b.addBase("quest", 102, "money", int64(250000), "client:Quest"); err != nil {
		t.Fatalf("addBase money: %v", err)
	}
	if err := b.addConflict("quest", 102, "money", "client", "world:polestar", int64(-1500000)); err != nil {
		t.Fatalf("addConflict money: %v", err)
	}
	moneyConflict := b.stmts[len(b.stmts)-1]
	if moneyConflict.ValueJSON != "-1500000" {
		t.Errorf("money conflict ValueJSON = %s, want raw numeric -1500000", moneyConflict.ValueJSON)
	}
	var m any
	if err := json.Unmarshal([]byte(moneyConflict.ValueJSON), &m); err != nil {
		t.Fatalf("unmarshal money ValueJSON: %v", err)
	}
	if f, ok := m.(float64); !ok || f != -1500000 {
		t.Errorf("money conflict decoded = %#v (%T), want float64(-1500000)", m, m)
	}
}

func TestZoneLevelBaseEmittedWithoutConflicts(t *testing.T) {
	cl := &client.Data{
		AreaIDs:      map[int64]bool{1: true, 2: true},
		AreaParents:  map[int64]int64{1: 0, 2: 0},
		AreaExplLvl:  map[int64]int64{1: 30},
		UIMapToArea:  map[int64]int64{101: 1, 102: 2},
		CreatureDiff: map[int64][2]int64{},
	}
	cData := &cjber.Data{
		ZoneLevels: []cjber.ZoneLevelRow{
			{UIMapID: 101, MinLevel: 10, MaxLevel: 20, Attribution: "exact_client"},
			{UIMapID: 102, MinLevel: 15, MaxLevel: 25, Attribution: "wiki_fact"},
		},
	}
	b := newBuilder(DefaultTargetBuild)
	if err := addZoneLevelConflicts(b, cl, cData, nil, nil, nil, nil); err != nil {
		t.Fatalf("addZoneLevelConflicts: %v", err)
	}

	var area1Base, area1Conf, area2Base, area2Conf int
	var a1BaseVal, a1BaseSrc string
	for _, st := range b.stmts {
		if st.Kind != "zone_level" {
			continue
		}
		switch st.EntityID {
		case "1":
			if strings.HasSuffix(st.GUID, ":1") {
				area1Base++
				a1BaseVal = st.ValueJSON
				a1BaseSrc, _ = st.Source.(string)
			} else if strings.HasSuffix(st.GUID, ":c1") {
				area1Conf++
			}
		case "2":
			if strings.HasSuffix(st.GUID, ":1") {
				area2Base++
				if st.ValueJSON != `"15-25"` {
					t.Errorf("area 2 base ValueJSON = %s, want \"15-25\"", st.ValueJSON)
				}
			} else {
				area2Conf++
			}
		}
	}

	if area1Base != 1 || a1BaseVal != `"10-20"` {
		t.Errorf("area 1 base count/value = %d/%s, want 1/\"10-20\"", area1Base, a1BaseVal)
	}
	if a1BaseSrc != "oracle:zone_levels.anchor_client" {
		t.Errorf("area 1 base source = %q, want oracle:zone_levels.anchor_client", a1BaseSrc)
	}
	if area1Conf != 1 {
		t.Errorf("area 1 conflict count = %d, want 1", area1Conf)
	}
	if area2Base != 1 {
		t.Errorf("area 2 conflict-free base count = %d, want 1", area2Base)
	}
	if area2Conf != 0 {
		t.Errorf("area 2 conflict count = %d, want 0", area2Conf)
	}
}
