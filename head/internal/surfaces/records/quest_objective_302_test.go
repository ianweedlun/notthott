package records

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type quest302StmtQuerier struct {
	stmts []oracle2.StatementRow
}

func (q *quest302StmtQuerier) QueryStatementsByKinds(_ context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	km := map[string]bool{}
	im := map[string]bool{}
	for _, k := range kinds {
		km[k] = true
	}
	for _, id := range entityIDs {
		im[id] = true
	}
	var out []oracle2.StatementRow
	for _, st := range q.stmts {
		if km[st.Kind] && im[st.EntityID] {
			out = append(out, st)
		}
	}
	return out, nil
}

func quest302Field(id, prop, val, layer string) oracle2.FieldRow {
	return oracle2.FieldRow{Kind: "quest", EntityID: id, Property: prop, ValueJSON: val, Rank: "normal", Layer: layer, TargetBuild: "1.60.1.71619"}
}

func TestFix302QuestStepTypedObjUnmarshalAndKeep(t *testing.T) {
	cases := []struct {
		raw      string
		wantKeep bool
		wantNilC bool
	}{
		{`{"count":null,"target":5769,"kind":"item"}`, true, true},
		{`{"count":1,"target":null,"kind":"event"}`, false, false},
		{`{"kind":"event","count":null,"target":null}`, false, true},
		{`{"kind":"unidentified","count":-6001,"target":21}`, false, false},
		{`{"kind":"item","count":3,"target":5412}`, true, false},
	}
	for _, tc := range cases {
		var o questStepTypedObjRaw
		if err := json.Unmarshal([]byte(tc.raw), &o); err != nil {
			t.Fatalf("unmarshal %s: %v", tc.raw, err)
		}
		if (o.Count == nil) != tc.wantNilC {
			t.Errorf("Count nil = %v, want %v (%s)", o.Count == nil, tc.wantNilC, tc.raw)
		}
		if got := questKeepObjective(o); got != tc.wantKeep {
			t.Errorf("questKeepObjective(%s) = %v, want %v", tc.raw, got, tc.wantKeep)
		}
	}

	if lbl, _, _, _ := questObjectiveParts("item", nil, 5769, true, "Goblin Race Ticket"); lbl != "Collect [Goblin Race Ticket]" {
		t.Errorf("unquantified item label = %q", lbl)
	}
	if lbl, prefix, href, name := questObjectiveParts("item", nil, 5769, true, "Goblin Race Ticket"); lbl != "Collect [Goblin Race Ticket]" || prefix != "Collect " || href != "/items/5769" || name != "Goblin Race Ticket" {
		t.Errorf("unquantified item link parts = %q %q %q", prefix, href, name)
	}
	if lbl, _, _, _ := questObjectiveParts("item", ptrInt64Rec302(3), 5412, true, "Copper Ore"); lbl != "Collect 3 × [Copper Ore]" {
		t.Errorf("valid item label = %q", lbl)
	}
}

func ptrInt64Rec302(v int64) *int64 { return &v }

func buildFix302VMFixture() (map[string]map[string]oracle2.FieldRow, map[oracle2.EntityRef]string, *quest302StmtQuerier, map[string][]string) {
	byID := map[string]map[string]oracle2.FieldRow{
		"1099": {
			"title":            quest302Field("1099", "title", `"Goblins Win!"`, "world:polestar"),
			"typed_objectives": quest302Field("1099", "typed_objectives", `[{"n": 1, "kind": "item", "count": null, "target": 5769}]`, "world:eglink"),
		},
		"1249": {
			"title":            quest302Field("1249", "title", `"Slim"`, "world:polestar"),
			"typed_objectives": quest302Field("1249", "typed_objectives", `[{"n": 1, "kind": "kill", "count": null, "target": 4962}]`, "world:eglink"),
		},
		"1144": {
			"title":            quest302Field("1144", "title", `"Willix"`, "world:questie"),
			"objective_text":   quest302Field("1144", "objective_text", `"Escort Willix the Importer out of Razorfen Kraul."`, "world:eglink"),
			"typed_objectives": quest302Field("1144", "typed_objectives", `[{"n": 1, "kind": "event", "count": null, "target": null}]`, "world:eglink"),
		},
		"1036": {
			"title":            quest302Field("1036", "title", `"Avast"`, "world:questie"),
			"objective_text":   quest302Field("1036", "objective_text", `"Speak with Fleet Master Firallon."`, "world:eglink"),
			"typed_objectives": quest302Field("1036", "typed_objectives", `[{"n": 1, "kind": "unidentified", "count": 3000, "target": 87}, {"n": 2, "kind": "unidentified", "count": -6001, "target": 21}]`, "world:eglink"),
		},
		"1265": {
			"title":            quest302Field("1265", "title", `"Event"`, "world:questie"),
			"objective_text":   quest302Field("1265", "objective_text", `"Trigger the event."`, "world:eglink"),
			"typed_objectives": quest302Field("1265", "typed_objectives", `[{"n": 1, "kind": "event", "count": 1, "target": null}]`, "world:polestar"),
		},
	}
	sq := &quest302StmtQuerier{stmts: []oracle2.StatementRow{
		{Kind: "item", EntityID: "5769", Property: "name", ValueJSON: `"Goblin Race Ticket"`, Layer: "client"},
		{Kind: "npc", EntityID: "4962", Property: "name", ValueJSON: `"Tapoke \"Slim\" Jahn"`, Layer: "world:eglink"},
	}}
	want := map[string][]string{
		"1099": {"Collect [Goblin Race Ticket]"},
		"1249": {`Kill [Tapoke "Slim" Jahn]`},
		"1144": {},
		"1036": {},
		"1265": {},
	}
	return byID, map[oracle2.EntityRef]string{}, sq, want
}

func TestFix302EndToEndVMHTMLObjectives(t *testing.T) {
	byID, names, sq, want := buildFix302VMFixture()
	for _, qid := range []string{"1099", "1249", "1144", "1036", "1265"} {
		stepsVM, _ := buildQuestStepsAndChain(context.Background(), qid, byID[qid], names, sq)
		if len(stepsVM.Objectives) != len(want[qid]) {
			t.Errorf("quest %s VM objectives len = %d, want %d", qid, len(stepsVM.Objectives), len(want[qid]))
		}
		for i, o := range stepsVM.Objectives {
			if i < len(want[qid]) && o.Label != want[qid][i] {
				t.Errorf("quest %s VM label[%d] = %q, want %q", qid, i, o.Label, want[qid][i])
			}
		}
		var sb strings.Builder
		if err := QuestStepsSection(*stepsVM).Render(context.Background(), &sb); err != nil {
			t.Fatalf("render %s: %v", qid, err)
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(sb.String()))
		if err != nil {
			t.Fatalf("parse html: %v", err)
		}
		lis := doc.Find("li[data-objective-item]")
		if lis.Length() != len(want[qid]) {
			t.Errorf("quest %s HTML li count = %d, want %d", qid, lis.Length(), len(want[qid]))
		}
		lis.Each(func(i int, s *goquery.Selection) {
			lbl := s.AttrOr("data-label", "")
			vis := strings.Join(strings.Fields(s.Find("span[data-label]").First().Text()), " ")
			if i < len(want[qid]) && (lbl != want[qid][i] || vis != want[qid][i]) {
				t.Errorf("quest %s HTML li[%d] label=%q visible=%q want=%q", qid, i, lbl, vis, want[qid][i])
			}
		})
		if len(want[qid]) == 0 {
			if strings.TrimSpace(doc.Find(`[data-step="objectives"]`).Text()) == "Objectivesnot recorded in held layers" && byID[qid]["objective_text"].ValueJSON != `""` {
				t.Errorf("quest %s lost objective_text summary when bullets omitted", qid)
			}
		}
		if txt := doc.Find(`[data-step="objectives"]`).Text(); strings.Contains(txt, "0 ×") || strings.Contains(txt, "#0") || strings.Contains(txt, "-6001") {
			t.Errorf("quest %s HTML contains fabricated text: %q", qid, txt)
		}
	}
}
