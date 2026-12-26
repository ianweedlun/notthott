package oracle

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
	"github.com/ianweedlun/notthott/head/internal/pipeline/polestar"
	"github.com/ianweedlun/notthott/head/internal/pipeline/questie"
)

func strPtr(s string) *string { return &s }

func TestNPCSubnameV151(t *testing.T) {
	cases := []struct {
		name       string
		ec         eglink.CreatureRow
		hasEC      bool
		pn         polestar.NPCRow
		hasP       bool
		wantBase   string // "" means no base row expected
		wantLayer  string
		wantConfs  int
		wantConfV  string
		wantQualTo string
	}{
		{
			name: "EG title beats P subname and logs P conflict when different",
			ec:   eglink.CreatureRow{Title: strPtr("Weapon Merchant")}, hasEC: true,
			pn: polestar.NPCRow{Subname: strPtr("Blacksmith")}, hasP: true,
			wantBase: `"Weapon Merchant"`, wantLayer: eglink.Layer,
			wantConfs: 1, wantConfV: `"Blacksmith"`, wantQualTo: eglink.Layer,
		},
		{
			name: "EG title equal P subname emits EG base and zero conflicts",
			ec:   eglink.CreatureRow{Title: strPtr("Weaponsmith")}, hasEC: true,
			pn: polestar.NPCRow{Subname: strPtr("Weaponsmith\n")}, hasP: true,
			wantBase: `"Weaponsmith"`, wantLayer: eglink.Layer, wantConfs: 0,
		},
		{
			name: "EG blank whitespace title falls back to P",
			ec:   eglink.CreatureRow{Title: strPtr("  \t")}, hasEC: true,
			pn: polestar.NPCRow{Subname: strPtr("Fisherman")}, hasP: true,
			wantBase: `"Fisherman"`, wantLayer: polestar.Layer, wantConfs: 0,
		},
		{
			name: "EG nil title falls back to P",
			ec:   eglink.CreatureRow{}, hasEC: true,
			pn: polestar.NPCRow{Subname: strPtr("Fisherman")}, hasP: true,
			wantBase: `"Fisherman"`, wantLayer: polestar.Layer, wantConfs: 0,
		},
		{
			name:  "EG absent falls back to P",
			hasEC: false,
			pn:    polestar.NPCRow{Subname: strPtr("Fisherman")}, hasP: true,
			wantBase: `"Fisherman"`, wantLayer: polestar.Layer, wantConfs: 0,
		},
		{
			name: "both absent emits nothing",
			ec:   eglink.CreatureRow{}, hasEC: true,
			pn: polestar.NPCRow{}, hasP: true,
		},
		{
			name: "both blank emits nothing",
			ec:   eglink.CreatureRow{Title: strPtr("  ")}, hasEC: true,
			pn: polestar.NPCRow{Subname: strPtr(" \n")}, hasP: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newBuilder(DefaultTargetBuild)
			emitNPCSubname(b, 15078, tc.ec, tc.hasEC, tc.pn, tc.hasP)
			var bases, confs int
			for _, s := range b.stmts {
				if s.GUID == "npc:15078:subname:1" {
					bases++
					if string(s.ValueJSON) != tc.wantBase || s.Layer != tc.wantLayer {
						t.Errorf("base = (%s, %s), want (%s, %s)", s.ValueJSON, s.Layer, tc.wantBase, tc.wantLayer)
					}
				} else if strings.HasPrefix(s.GUID, "npc:15078:subname:c") {
					confs++
					if s.Layer != polestar.Layer || string(s.ValueJSON) != tc.wantConfV {
						t.Errorf("conflict = (%s, %s), want (%s, %s)", s.ValueJSON, s.Layer, tc.wantConfV, polestar.Layer)
					}
				}
			}
			if tc.wantBase == "" && bases != 0 {
				t.Errorf("expected 0 base rows, got %d", bases)
			} else if tc.wantBase != "" && bases != 1 {
				t.Errorf("expected 1 base row, got %d", bases)
			}
			if confs != tc.wantConfs || len(b.quals) != tc.wantConfs {
				t.Fatalf("conflicts stmts=%d quals=%d, want %d", confs, len(b.quals), tc.wantConfs)
			}
			for _, q := range b.quals {
				if q.Qualifier != "conflict_with_layer" || string(q.ValueJSON) != `"`+tc.wantQualTo+`"` {
					t.Errorf("qualifier = %s %s, want conflict_with_layer %s", q.Qualifier, q.ValueJSON, tc.wantQualTo)
				}
			}
		})
	}
}

func TestIndexQuestiePreQuestsV151(t *testing.T) {
	rels := []questie.QuestRelation{
		{QuestID: 11, Relation: "pre_quest_group", Related: 239},
		{QuestID: 11, Relation: "pre_quest_group", Related: -4962},
		{QuestID: 11, Relation: "pre_quest_group", Related: -4963},
		{QuestID: 11, Relation: "pre_quest_group", Related: 0},
		{QuestID: 11, Relation: "pre_quest_group", Related: 76},
		{QuestID: 11, Relation: "pre_quest_single", Related: 76}, // duplicate ID prefers pre_quest_single
		{QuestID: 11, Relation: "breadcrumb", Related: 500},      // breadcrumb kind ignored
		{QuestID: 12, Relation: "next_in_chain", Related: 13},    // non-pre kind ignored
	}
	got := indexQuestiePreQuests(rels)
	want := []prereqOut{
		{Breadcrumb: false, Mode: "pre_quest_single", Quest: 76},
		{Breadcrumb: false, Mode: "pre_quest_group", Quest: 239},
	}
	if len(got) != 1 || len(got[11]) != 2 {
		t.Fatalf("indexQuestiePreQuests = %+v, want only quest 11 with 2 entries", got)
	}
	for i, w := range want {
		if got[11][i] != w {
			t.Errorf("entry %d = %+v, want %+v", i, got[11][i], w)
		}
	}
}

func TestQuestPrereqV151(t *testing.T) {
	t.Run("P set differs from Q logs one conflict with Q IDs and filters negative", func(t *testing.T) {
		rels := []questie.QuestRelation{
			{QuestID: 11, Relation: "pre_quest_single", Related: 76},
			{QuestID: 11, Relation: "pre_quest_group", Related: -4962},
			{QuestID: 11, Relation: "breadcrumb", Related: 999},
		}
		qEdges := indexQuestiePreQuests(rels)[11]
		b := newBuilder(DefaultTargetBuild)
		emitQuestPrereq(b, 11, []polestar.QuestPrereqRow{{Pre: 239, Mode: "all"}, {Pre: 76, Mode: "any"}}, qEdges)
		if len(b.stmts) != 2 || len(b.quals) != 1 {
			t.Fatalf("stmts=%d quals=%d, want 2 stmts (1 base + 1 conflict) and 1 qual", len(b.stmts), len(b.quals))
		}
		base, conf := b.stmts[0], b.stmts[1]
		if base.Layer != polestar.Layer || base.GUID != "quest:11:prereq:1" {
			t.Errorf("base layer/guid = %s/%s, want world:polestar quest:11:prereq:1", base.Layer, base.GUID)
		}
		var baseArr []prereqOut
		if err := json.Unmarshal([]byte(base.ValueJSON), &baseArr); err != nil || len(baseArr) != 2 || baseArr[0].Quest != 76 || baseArr[1].Quest != 239 {
			t.Errorf("base value = %s (err=%v), want P prereqs 76,239", base.ValueJSON, err)
		}
		if conf.Layer != questie.Layer || conf.GUID != "quest:11:prereq:c1" {
			t.Errorf("conflict layer/guid = %s/%s, want world:questie quest:11:prereq:c1", conf.Layer, conf.GUID)
		}
		var qArr []prereqOut
		if err := json.Unmarshal([]byte(conf.ValueJSON), &qArr); err != nil {
			t.Fatal(err)
		}
		if len(qArr) != 1 || qArr[0].Quest != 76 || qArr[0].Mode != "pre_quest_single" || qArr[0].Breadcrumb {
			t.Errorf("conflict value = %+v, want [{false pre_quest_single 76}]", qArr)
		}
		if string(b.quals[0].ValueJSON) != `"`+polestar.Layer+`"` {
			t.Errorf("conflict_with_layer = %s, want %s", b.quals[0].ValueJSON, polestar.Layer)
		}
	})

	t.Run("same ID set with different mode emits zero conflicts", func(t *testing.T) {
		b := newBuilder(DefaultTargetBuild)
		qEdges := []prereqOut{{Breadcrumb: false, Mode: "pre_quest_group", Quest: 76}}
		bc := true
		emitQuestPrereq(b, 11, []polestar.QuestPrereqRow{{Pre: 76, Mode: "any", Breadcrumb: &bc}}, qEdges)
		if len(b.stmts) != 1 || len(b.quals) != 0 || b.stmts[0].Layer != polestar.Layer {
			t.Fatalf("expected only 1 P base row and 0 conflicts, got stmts=%d quals=%d", len(b.stmts), len(b.quals))
		}
	})

	t.Run("P present Q nil or empty slice emits P base and zero conflicts", func(t *testing.T) {
		for _, qEdges := range [][]prereqOut{nil, {}} {
			b := newBuilder(DefaultTargetBuild)
			emitQuestPrereq(b, 11, []polestar.QuestPrereqRow{{Pre: 76, Mode: "any"}, {Pre: 239, Mode: "all"}}, qEdges)
			if len(b.stmts) != 1 || len(b.quals) != 0 || b.stmts[0].Layer != polestar.Layer {
				t.Fatalf("expected 1 P base stmt and 0 conflicts, got stmts=%d quals=%d", len(b.stmts), len(b.quals))
			}
		}
	})

	t.Run("P present Q only non-positive IDs emits P base and zero conflicts", func(t *testing.T) {
		for _, qEdges := range [][]prereqOut{
			{{Breadcrumb: false, Mode: "pre_quest_group", Quest: -4962}},
			indexQuestiePreQuests([]questie.QuestRelation{
				{QuestID: 11, Relation: "pre_quest_group", Related: -4962},
				{QuestID: 11, Relation: "pre_quest_single", Related: -4963},
				{QuestID: 11, Relation: "pre_quest_group", Related: 0},
			})[11],
		} {
			b := newBuilder(DefaultTargetBuild)
			emitQuestPrereq(b, 11, []polestar.QuestPrereqRow{{Pre: 76, Mode: "any"}}, qEdges)
			if len(b.stmts) != 1 || len(b.quals) != 0 || b.stmts[0].Layer != polestar.Layer {
				t.Fatalf("expected 1 P base stmt and 0 conflicts, got stmts=%d quals=%d", len(b.stmts), len(b.quals))
			}
		}
	})

	t.Run("P absent Q present emits zero base and zero conflicts", func(t *testing.T) {
		b := newBuilder(DefaultTargetBuild)
		emitQuestPrereq(b, 11, nil, []prereqOut{{Mode: "pre_quest_single", Quest: 76}})
		if len(b.stmts) != 0 || len(b.quals) != 0 {
			t.Fatalf("expected 0 stmts and 0 quals, got %d/%d", len(b.stmts), len(b.quals))
		}
	})
}
