package records

import (
	"context"
	"html"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestW7FormatCopperTable(t *testing.T) {
	cases := []struct {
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
	for _, tc := range cases {
		if got := w7FormatCopper(tc.in); got != tc.want {
			t.Errorf("w7FormatCopper(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestW7RewardMoneyTextTable(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, ""},
		{6600, "Money reward: 66 silver"},
		{10000, "Money reward: 1 gold"},
		{175, "Money reward: 1 silver, 75 copper"},
		{-200000, "Turn-in cost: 20 gold (200,000 copper)"},
		{-1500000, "Turn-in cost: 150 gold (1,500,000 copper)"},
	}
	for _, tc := range cases {
		got := w7RewardMoneyText(tc.in)
		if got != tc.want {
			t.Errorf("w7RewardMoneyText(%d) = %q, want %q", tc.in, got, tc.want)
		}
		if tc.in < 0 && strings.Contains(got, "Money reward") {
			t.Errorf("negative money produced a Money reward label: %q", got)
		}
	}
}

func w7TestStripTags(s string) string {
	re := regexp.MustCompile(`<[^>]*>`)
	return strings.TrimSpace(html.UnescapeString(re.ReplaceAllString(s, "")))
}

func TestW7QuestRewardsLabelsAndRenderParity(t *testing.T) {
	byProp := map[string]oracle2.FieldRow{
		"item_rewards": {
			Property:  "item_rewards",
			Layer:     "world:polestar",
			ValueJSON: `[{"id": 2082, "kind": "item", "count": 5}, {"id": 4534, "kind": "choice", "count": 1}, {"id": 999999, "kind": "item", "count": 2}]`,
		},
		"money": {Property: "money", Layer: "world:eglink", ValueJSON: `-200000`},
		"reputation_rewards": {
			Property:  "reputation_rewards",
			Layer:     "world:questie",
			ValueJSON: `[{"amount": 2.5, "faction": 67}, [369, 250], {"amount": 50, "faction": 999999}]`,
		},
	}
	itemNames := map[string]string{"2082": "Linen Shirt", "4534": "Choice Blade"}
	itemExists := map[string]bool{"2082": true, "4534": true}
	facNames := map[string]string{"67": "Argent Dawn", "369": "Darnassus"}
	facExists := map[string]bool{"67": true, "369": true}

	vm := w7BuildQuestRewardsFromData(byProp, itemNames, itemExists, facNames, facExists)
	if len(vm.Received) != 2 || vm.Received[0].Label != "[Linen Shirt] × 5" {
		t.Fatalf("received mismatch: %+v", vm.Received)
	}
	if vm.Received[1].Label != "Item #999999 × 2" || vm.Received[1].Href != "" {
		t.Fatalf("non-existent item must be unlinked Item #id: %+v", vm.Received[1])
	}
	if len(vm.Choices) != 1 || vm.Choices[0].Label != "[Choice Blade]" || vm.Choices[0].Href != "/items/4534" {
		t.Fatalf("choices mismatch: %+v", vm.Choices)
	}
	if !vm.HasMoney || vm.MoneyKind != "cost" || vm.MoneyCopper != -200000 || vm.MoneyText != "Turn-in cost: 20 gold (200,000 copper)" {
		t.Fatalf("negative money mismatch: %+v", vm)
	}
	if len(vm.Reputation) != 3 {
		t.Fatalf("expected 3 reputation entries, got %d", len(vm.Reputation))
	}
	if vm.Reputation[0].Amount != 2.5 || vm.Reputation[0].Label != "+2.5 [Argent Dawn]" || vm.Reputation[0].Href != "/factions/67" {
		t.Fatalf("dict float reputation mismatch: %+v", vm.Reputation[0])
	}
	if vm.Reputation[1].Amount != 250 || vm.Reputation[1].Label != "+250 [Darnassus]" {
		t.Fatalf("pair reputation mismatch: %+v", vm.Reputation[1])
	}
	if vm.Reputation[2].Href != "" || vm.Reputation[2].Label != "+50 Faction #999999" {
		t.Fatalf("non-existent faction must be unlinked: %+v", vm.Reputation[2])
	}

	// Positive money on another quest omits Money reward for 0 only.
	posVM := w7BuildQuestRewardsFromData(map[string]oracle2.FieldRow{
		"money": {Property: "money", Layer: "world:eglink", ValueJSON: `6600`},
	}, nil, nil, nil, nil)
	if posVM.MoneyKind != "reward" || posVM.MoneyText != "Money reward: 66 silver" {
		t.Fatalf("positive money text mismatch: %+v", posVM)
	}
	zeroVM := w7BuildQuestRewardsFromData(map[string]oracle2.FieldRow{
		"money": {Property: "money", Layer: "world:eglink", ValueJSON: `0`},
	}, nil, nil, nil, nil)
	if zeroVM.HasMoney || zeroVM.MoneyText != "" || zeroVM.HasAnyContent {
		t.Fatalf("zero money must be omitted: %+v", zeroVM)
	}

	var buf strings.Builder
	if err := W7QuestRewardsSection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `data-section="quest-rewards"`) || !strings.Contains(out, `>Rewards</h2>`) {
		t.Fatalf("section or h2 missing in rendered HTML")
	}
	liRe := regexp.MustCompile(`(?s)<li data-reward-item="received"[^>]*>(.*?)</li>`)
	matches := liRe.FindAllStringSubmatch(out, -1)
	if len(matches) != 2 {
		t.Fatalf("rendered received li count = %d", len(matches))
	}
	for i, m := range matches {
		if got := w7TestStripTags(m[1]); got != vm.Received[i].Label {
			t.Errorf("rendered received[%d] inner text %q != label %q", i, got, vm.Received[i].Label)
		}
	}
	choiceRe := regexp.MustCompile(`(?s)<li data-reward-item="choice"[^>]*>(.*?)</li>`)
	for i, m := range choiceRe.FindAllStringSubmatch(out, -1) {
		if got := w7TestStripTags(m[1]); got != vm.Choices[i].Label {
			t.Errorf("rendered choice[%d] inner text mismatch", i)
		}
	}
	repRe := regexp.MustCompile(`(?s)<li data-reputation-reward="[^"]*"[^>]*>(.*?)</li>`)
	repMatches := repRe.FindAllStringSubmatch(out, -1)
	if len(repMatches) != len(vm.Reputation) {
		t.Fatalf("rendered reputation li count = %d want %d", len(repMatches), len(vm.Reputation))
	}
	for i, m := range repMatches {
		if got := w7TestStripTags(m[1]); got != vm.Reputation[i].Label {
			t.Errorf("rendered rep[%d] inner text %q != label %q", i, got, vm.Reputation[i].Label)
		}
	}
	moneyRe := regexp.MustCompile(`(?s)<div data-reward-money="[^"]*"[^>]*>(.*?)</div>`)
	mm := moneyRe.FindStringSubmatch(out)
	if mm == nil || w7TestStripTags(mm[1]) != vm.MoneyText {
		t.Fatalf("money div text mismatch: %v", mm)
	}
	// Never link a non-existent item or faction.
	if strings.Contains(out, `/items/999999`) || strings.Contains(out, `/factions/999999`) {
		t.Fatalf("non-existent entity link leaked into HTML")
	}
}

func TestW7NPCQuestsFromRowsAndRenderParity(t *testing.T) {
	rows := []w7NPCRawRow{
		{Property: "givers", EntityID: "223", Layer: "world:questie"},
		{Property: "givers", EntityID: "173", Layer: "world:questie"},
		{Property: "givers", EntityID: "222", Layer: "world:questie"},
		{Property: "givers", EntityID: "221", Layer: "world:questie"},
		{Property: "finishers", EntityID: "221", Layer: "world:questie"},
		{Property: "finishers", EntityID: "173", Layer: "world:questie"},
	}
	titles := map[string]string{
		"173": "Worgen in the Woods",
		"221": "Worgen in the Woods",
		"222": "Worgen in the Woods",
		// 223 deliberately missing -> Quest #223 fallback
	}
	vm := w7BuildNPCQuestsFromRows(rows, titles)
	wantGivenIDs := []int64{173, 221, 222, 223}
	if vm.GivenTotal != 4 || len(vm.Given) != 4 {
		t.Fatalf("given counts wrong: %+v", vm)
	}
	for i, id := range wantGivenIDs {
		if vm.Given[i].ID != id {
			t.Errorf("given[%d] ID = %d want %d", i, vm.Given[i].ID, id)
		}
	}
	if vm.Given[3].Title != "Quest #223" || vm.FinishedTotal != 2 || len(vm.Finished) != 2 {
		t.Fatalf("fallback title or finished mismatch: %+v", vm)
	}

	var buf strings.Builder
	if err := W7NPCQuestsSection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `data-section="npc-quests"`) {
		t.Fatal("npc-quests section missing")
	}
	gRe := regexp.MustCompile(`(?s)data-npc-quests-group="given"(.*?)data-npc-quests-group="finished"`)
	gm := gRe.FindStringSubmatch(out)
	if gm == nil {
		t.Fatal("given group block missing")
	}
	aRe := regexp.MustCompile(`(?s)<a[^>]*href="/quests/(\d+)"[^>]*>(.*?)</a>`)
	gLinks := aRe.FindAllStringSubmatch(gm[1], -1)
	if len(gLinks) != len(vm.Given) {
		t.Fatalf("given HTML links = %d want %d", len(gLinks), len(vm.Given))
	}
	for i, l := range gLinks {
		wantText := "[" + vm.Given[i].Title + "]"
		if got := w7TestStripTags(l[2]); got != wantText {
			t.Errorf("given link text %q want %q", got, wantText)
		}
	}

	// Cap and empty states.
	many := make([]string, 0, 75)
	for i := 75; i >= 1; i-- {
		many = append(many, strconv.Itoa(i))
	}
	shown, total := w7NPCQuestSelectIDs(many, w7NPCQuestLinkCap)
	if total != 75 || len(shown) != 50 || shown[0] != 1 || shown[49] != 50 {
		t.Fatalf("cap rule wrong: len=%d total=%d first=%d last=%d", len(shown), total, shown[0], shown[49])
	}
	empty := w7BuildNPCQuestsFromRows(nil, nil)
	var ebuf strings.Builder
	if err := W7NPCQuestsSection(*empty).Render(context.Background(), &ebuf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ebuf.String(), "No quests in held layers record this NPC as a quest giver.") ||
		!strings.Contains(ebuf.String(), "No quests in held layers record this NPC as a quest finisher.") {
		t.Fatal("honest empty state copy missing")
	}
}
