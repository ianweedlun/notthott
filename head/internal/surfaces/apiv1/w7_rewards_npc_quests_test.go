package apiv1

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type w7APIDummyStore struct {
	Store
}

func TestW7APIRewardFormatAndMoneyTable(t *testing.T) {
	copperCases := []struct {
		in   int64
		want string
	}{
		{0, "0 copper"},
		{6600, "66 silver"},
		{19800, "1 gold, 98 silver"},
		{10000, "1 gold"},
		{175, "1 silver, 75 copper"},
		{200000, "20 gold"},
	}
	for _, tc := range copperCases {
		if got := w7APIRewardFormatCopper(tc.in); got != tc.want {
			t.Errorf("w7APIRewardFormatCopper(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
	moneyCases := []struct {
		in   int64
		want string
	}{
		{0, ""},
		{6600, "Money reward: 66 silver"},
		{-200000, "Turn-in cost: 20 gold (200,000 copper)"},
		{-1500000, "Turn-in cost: 150 gold (1,500,000 copper)"},
	}
	for _, tc := range moneyCases {
		if got := w7APIRewardMoneyText(tc.in); got != tc.want {
			t.Errorf("w7APIRewardMoneyText(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestW7APIQuestRewardsJSONShapesAndLabels(t *testing.T) {
	byProp := map[string]oracle2.FieldRow{
		"item_rewards": {Property: "item_rewards", Layer: "world:polestar", ValueJSON: `[{"id":2082,"kind":"item","count":5},{"id":4534,"kind":"choice","count":1},{"id":999999,"kind":"item","count":2}]`},
		"money":        {Property: "money", Layer: "world:eglink", ValueJSON: `-200000`},
		"reputation_rewards": {
			Property:  "reputation_rewards",
			Layer:     "world:questie",
			ValueJSON: `[{"amount":2.5,"faction":67},[369,250],{"amount":50,"faction":999999}]`,
		},
	}
	itemNames := map[string]string{"2082": "Linen Shirt", "4534": "Choice Blade"}
	itemExists := map[string]bool{"2082": true, "4534": true}
	facNames := map[string]string{"67": "Argent Dawn", "369": "Darnassus"}
	facExists := map[string]bool{"67": true, "369": true}

	qr := w7APIBuildQuestRewardsFromData(byProp, itemNames, itemExists, facNames, facExists)
	raw, err := json.Marshal(qr)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m["money_copper"] != float64(-200000) || m["money_text"] != "Turn-in cost: 20 gold (200,000 copper)" {
		t.Fatalf("money fields wrong: %v", m)
	}
	rec := m["received"].([]any)
	if rec[0].(map[string]any)["label"] != "[Linen Shirt] × 5" || rec[1].(map[string]any)["label"] != "Item #999999 × 2" {
		t.Fatalf("received labels wrong: %v", rec)
	}
	ch := m["choices"].([]any)
	if ch[0].(map[string]any)["label"] != "[Choice Blade]" {
		t.Fatalf("choice label wrong: %v", ch)
	}
	reps := m["reputation"].([]any)
	if reps[0].(map[string]any)["amount"] != 2.5 || reps[0].(map[string]any)["label"] != "+2.5 [Argent Dawn]" {
		t.Fatalf("float reputation truncated or label wrong: %v", reps[0])
	}
	if reps[1].(map[string]any)["amount"] != float64(250) || reps[1].(map[string]any)["label"] != "+250 [Darnassus]" {
		t.Fatalf("pair reputation wrong: %v", reps[1])
	}
	if reps[2].(map[string]any)["label"] != "+50 Faction #999999" {
		t.Fatalf("unlinked faction fallback label wrong: %v", reps[2])
	}

	// Absent money -> money_copper null, money_text "", non-null [] arrays, sorted unique layers.
	empty := w7APIBuildQuestRewardsFromData(nil, nil, nil, nil, nil)
	eraw, _ := json.Marshal(empty)
	var em map[string]any
	_ = json.Unmarshal(eraw, &em)
	if em["money_copper"] != nil || em["money_text"] != "" {
		t.Fatalf("absent money must be null money_copper and empty money_text: %v", em)
	}
	for _, k := range []string{"received", "choices", "reputation", "layers"} {
		arr, ok := em[k].([]any)
		if !ok || arr == nil || len(arr) != 0 {
			t.Fatalf("%s must be non-null empty array, got %v", k, em[k])
		}
	}
	// Literal zero money -> money_copper 0, money_text "".
	zqr := w7APIBuildQuestRewardsFromData(map[string]oracle2.FieldRow{
		"money": {Property: "money", ValueJSON: "0"},
	}, nil, nil, nil, nil)
	zraw, _ := json.Marshal(zqr)
	var zm map[string]any
	_ = json.Unmarshal(zraw, &zm)
	if zm["money_copper"] != float64(0) || zm["money_text"] != "" {
		t.Fatalf("literal 0 money wrong: %v", zm)
	}
}

func TestW7APINPCQuestsFromRowsAndAttach(t *testing.T) {
	rows := []w7APINPCRawRow{
		{Property: "givers", EntityID: "223", Layer: "world:questie"},
		{Property: "givers", EntityID: "173", Layer: "world:questie"},
		{Property: "givers", EntityID: "222", Layer: "world:questie"},
		{Property: "givers", EntityID: "221", Layer: "world:questie"},
		{Property: "finishers", EntityID: "173", Layer: "world:questie"},
	}
	titles := map[string]string{"173": "Alpha", "221": "Beta", "222": "Gamma", "223": "Delta"}
	nq := w7APINPCQuestBuildFromRows(rows, titles)
	raw, _ := json.Marshal(nq)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	given := m["given"].([]any)
	wantIDs := []int64{173, 221, 222, 223}
	for i, id := range wantIDs {
		if given[i].(map[string]any)["id"] != float64(id) {
			t.Fatalf("given order wrong: %v", given)
		}
	}
	if m["given_total"] != float64(4) || m["finished_total"] != float64(1) {
		t.Fatalf("totals wrong: %v", m)
	}

	// Fake store injection path: nil pool -> best-effort returns 200-shaped data without panic.
	fields := map[string]any{"title": "Keep me"}
	w7APIAttachQuestOrNPCFields(context.Background(), w7APIDummyStore{}, "npc", "663", nil, fields)
	if fields["title"] != "Keep me" {
		t.Fatal("base field mutated")
	}
	if _, ok := fields["npc_quests"]; !ok {
		t.Fatal("expected npc_quests present on npc")
	}
	if _, ok := fields["quest_rewards"]; ok {
		t.Fatal("npc must not get quest_rewards")
	}

	fieldsQ := map[string]any{}
	w7APIAttachQuestOrNPCFields(context.Background(), w7APIDummyStore{}, "quest", "10", nil, fieldsQ)
	if _, ok := fieldsQ["quest_rewards"]; !ok {
		t.Fatal("expected quest_rewards on quest")
	}
	if _, ok := fieldsQ["npc_quests"]; ok {
		t.Fatal("quest must not get npc_quests")
	}

	// Best-effort error isolation: simulated failing SQL lookup via unreachable store
	// is covered by returning early without touching base fields on nil rows error.
}
