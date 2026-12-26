package records

import (
	"fmt"
	"strconv"
	"testing"
)

func TestChainQCheckBuildItemsOrderDedupeAndFilter(t *testing.T) {
	cur := "50"
	curTitle := "Current Quest"
	chainIDs := []string{"20", "3", "20", "50", "", "abc", "-4", "0", "1.5", "12a", " 30 ", "03"}
	titles := map[string]string{
		"3":  "Three",
		"20": "", // fallback expected
		"30": "[Thirty]",
	}
	items, total := chainQCheckBuildItems(cur, curTitle, chainIDs, titles)
	// Valid chain IDs excluding current 50: 3, 20, 30 -> plus current = 4 rows.
	if total != 4 || len(items) != 4 {
		t.Fatalf("total=%d len(items)=%d, want 4 and 4 (items=%+v)", total, len(items), items)
	}
	wantIDs := []string{"50", "3", "20", "30"}
	for i, w := range wantIDs {
		if items[i].ID != w || items[i].Href != "/quests/"+w {
			t.Errorf("items[%d] = %+v, want ID %s", i, items[i], w)
		}
	}
	if items[1].Title != "Three" || items[2].Title != "Quest #20" || items[3].Title != "Thirty" {
		t.Errorf("unexpected titles: %+v", items)
	}
}

func TestChainQCheckBuildItemsSelfAppearsOnceAndBlankCurrentTitle(t *testing.T) {
	items, total := chainQCheckBuildItems("42", "  ", []string{"42", "42", "7"}, map[string]string{"7": "Seven"})
	if total != 2 || len(items) != 2 {
		t.Fatalf("self dedupe failed: total=%d items=%+v", total, items)
	}
	if items[0].ID != "42" || items[0].Title != "Quest #42" || items[1].ID != "7" {
		t.Errorf("unexpected items: %+v", items)
	}
}

func TestChainQCheckBuildItemsCap40AndHonestTotal(t *testing.T) {
	// 60 chain IDs 1..60 plus current 1000 -> total 61, cap 40 -> current + 1..39.
	var ids []string
	for i := 60; i >= 1; i-- {
		ids = append(ids, strconv.Itoa(i))
	}
	items, total := chainQCheckBuildItems("1000", "Top", ids, nil)
	if total != 61 || len(items) != chainQCheckMaxRows {
		t.Fatalf("total=%d len=%d, want 61 and 40", total, len(items))
	}
	if items[0].ID != "1000" {
		t.Fatalf("first item not current quest: %+v", items[0])
	}
	for i := 1; i < 40; i++ {
		if items[i].ID != strconv.Itoa(i) {
			t.Fatalf("items[%d].ID = %s, want %d", i, items[i].ID, i)
		}
	}

	vm := chainQCheckBuildVM("1000", "Top", QuestChainVM{
		HasLinks: true,
		Groups: []QuestChainGroupVM{{
			Key: "group",
			Items: func() []QuestChainItemVM {
				out := make([]QuestChainItemVM, 0, 45)
				for i := 1; i <= 45; i++ {
					out = append(out, QuestChainItemVM{ID: int64(i), Title: fmt.Sprintf("Q%d", i), Href: fmt.Sprintf("/quests/%d", i)})
				}
				return out
			}(),
		}},
	})
	if len(vm.Items) != 40 || vm.Total != 46 || vm.OnlySelf {
		t.Errorf("VM cap mismatch: len=%d total=%d onlySelf=%v", len(vm.Items), vm.Total, vm.OnlySelf)
	}
}
