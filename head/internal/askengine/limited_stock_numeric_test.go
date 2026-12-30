package askengine

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// limitedStockNumericFakeStore mirrors a real Oracle2Store name search: a bare
// digit query substring-matches MANY item names (the decoys below), so any
// path that falls into SearchRecordsByName("100") becomes ambiguous. Numeric
// targets must resolve by exact item ID and never touch name search.
type limitedStockNumericFakeStore struct {
	*limitedStockFakeStore
	nameSearchCalls []string
}

func (s *limitedStockNumericFakeStore) SearchRecordsByName(ctx context.Context, kind, name string) ([]RecordData, error) {
	s.nameSearchCalls = append(s.nameSearchCalls, name)
	return s.limitedStockFakeStore.SearchRecordsByName(ctx, kind, name)
}

func (s *limitedStockNumericFakeStore) nameSearchCount(query string) int {
	n := 0
	for _, q := range s.nameSearchCalls {
		if q == query {
			n++
		}
	}
	return n
}

func newLimitedStockNumericFakeStore() *limitedStockNumericFakeStore {
	base := newLimitedStockFakeStore()
	itemRec := func(id int64, name string) *RecordData {
		return &RecordData{Kind: "item", ID: id, Name: name, Build: "1.60.1.71619", Fields: map[string]any{"name": name}}
	}
	items := base.records["item"]
	// Targets: item 100 is held but has no npc.limited_stock entry; item 200
	// is a held vlim fixture item; item 10118 is held and collides with an NPC.
	items[100] = itemRec(100, "Target Item")
	items[200] = itemRec(200, "Target Restocked Item")
	items[10118] = itemRec(10118, "Synthetic Guard Item")
	// Decoy items whose names contain the digit strings "100" / "200" as
	// substrings — realistic PG substring-name-search noise.
	items[1000] = itemRec(1000, "Synthetic Tool 1000")
	items[1001] = itemRec(1001, "Synthetic Potion +100")
	items[1002] = itemRec(1002, "Synthetic Widget 2100")
	items[2000] = itemRec(2000, "Synthetic Blade 2000")
	items[2001] = itemRec(2001, "Synthetic Chunk +200")
	items[2002] = itemRec(2002, "Synthetic Lens 1200")
	items[101180] = itemRec(101180, "Synthetic Rune 101180")
	items[101181] = itemRec(101181, "Synthetic Rune +10118")
	items[101182] = itemRec(101182, "Synthetic Rune 310118")
	base.records["npc"][10118] = &RecordData{Kind: "npc", ID: 10118, Name: "Synthetic Guard NPC", Build: "1.60.1.71619", Fields: map[string]any{"name": "Synthetic Guard NPC"}}

	for _, id := range []int64{100, 200, 10118} {
		if !hasDecoySubstring(items, id) {
			panic("decoy setup missing for numeric id")
		}
	}
	base.byItem[200] = &oracle2.HeldLimitedStockForItem{
		ItemID: 200,
		Entries: []oracle2.HeldLimitedStockForItemEntry{
			{NPCID: 7001, MaxCount: 1, RestockSeconds: 43200},
		},
		DeclaredCount: 1,
		Derivation:    oracle2.LimitedStockDerivation,
		Attribution:   oracle2.ForeverFraddonsAttribution,
		Source:        oracle2.LimitedStockSource,
		TargetBuild:   oracle2.LimitedStockBuild,
		SliceBuild:    "2026-12-29",
		SourceCommit:  "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381",
		Layer:         oracle2.LimitedStockLayer,
	}
	return &limitedStockNumericFakeStore{limitedStockFakeStore: base}
}

// hasDecoySubstring guards the fixture: the digit string must really match at
// least three decoy item names, otherwise name ambiguity could not mask a
// numeric ID regression.
func hasDecoySubstring(items map[int64]*RecordData, id int64) bool {
	digits := strconv.FormatInt(id, 10)
	hits := 0
	for _, rec := range items {
		if rec.ID == id {
			continue
		}
		if strings.Contains(strings.ToLower(rec.Name), digits) {
			hits++
		}
	}
	return hits >= 3
}

func TestAskLimitedStockNumericItemIDWithSubstringDecoys(t *testing.T) {
	queries := []string{
		"is item 100 limited stock?",
		"what is the restock interval for item 100?",
		"restock interval for item 100",
		"is item #100 limited stock?",
		"is #100 limited stock?",
	}
	for _, q := range queries {
		s := newLimitedStockNumericFakeStore()
		resp := Ask(context.Background(), s, q, nil)
		if resp.Intent != intentItemLimitedStock {
			t.Errorf("%q -> intent %q reason %q, want item.limited_stock (numeric item ID masked by substring name search?)", q, resp.Intent, resp.Reason)
			continue
		}
		if resp.Status != "partial" || resp.Reason != "limited_stock_not_recorded" {
			t.Errorf("%q -> status/reason %s/%s, want partial/limited_stock_not_recorded", q, resp.Status, resp.Reason)
		}
		if resp.Entity == nil || resp.Entity.Kind != "item" || resp.Entity.ID != 100 {
			t.Errorf("%q entity = %+v, want item 100", q, resp.Entity)
		}
		if got := fieldInt64(resp.Fields, "item_id"); got != 100 {
			t.Errorf("%q fields.item_id = %d, want 100", q, got)
		}
		main, body := Headline(resp)
		joined := strings.ToLower(main + " " + body)
		for _, want := range []string{"not proof", "unlimited-stock", "no held limited-stock configuration entry"} {
			if !strings.Contains(joined, want) {
				t.Errorf("%q main/body missing non-absence wording %q: %s | %s", q, want, main, body)
			}
		}
		if n := s.nameSearchCount("100"); n != 0 {
			t.Errorf("%q called SearchRecordsByName(%q) %d times, want 0 (numeric IDs must resolve by exact ID)", q, "100", n)
		}
		assertNoWowhead(t, q, resp)
	}
}

func TestAskLimitedStockNumericVlimItemIDWithSubstringDecoys(t *testing.T) {
	for _, q := range []string{"is item 200 limited stock?", "what is the restock interval for item 200?"} {
		s := newLimitedStockNumericFakeStore()
		resp := Ask(context.Background(), s, q, nil)
		if resp.Status != "answered" || resp.Intent != intentItemLimitedStock {
			t.Errorf("%q -> status/intent %s/%s reason %s, want answered/item.limited_stock", q, resp.Status, resp.Intent, resp.Reason)
			continue
		}
		if resp.Entity == nil || resp.Entity.ID != 200 {
			t.Errorf("%q entity = %+v, want item 200", q, resp.Entity)
		}
		if got := fieldInt64(resp.Fields, "restock_seconds"); got != 43200 {
			t.Errorf("%q fields.restock_seconds = %d, want 43200", q, got)
		}
		main, body := Headline(resp)
		if !strings.Contains(main, "43200") {
			t.Errorf("%q main missing exact restock seconds 43200: %q", q, main)
		}
		if !strings.Contains(strings.ToLower(main+" "+body), "base restock interval from server config") {
			t.Errorf("%q main/body missing server-config label: %s | %s", q, main, body)
		}
		if n := s.nameSearchCount("200"); n != 0 {
			t.Errorf("%q called SearchRecordsByName(%q) %d times, want 0", q, "200", n)
		}
		assertNoWowhead(t, q, resp)
	}
}

func TestAskLimitedStockNonHeldNumericItemIDNeverNameSearches(t *testing.T) {
	for _, q := range []string{"is item 99999999 limited stock?", "is item #99999999 limited stock?"} {
		s := newLimitedStockNumericFakeStore()
		resp := Ask(context.Background(), s, q, nil)
		if resp.Intent == intentItemLimitedStock {
			t.Errorf("%q misfired as item.limited_stock (status %s)", q, resp.Status)
		}
		if n := s.nameSearchCount("99999999"); n != 0 {
			t.Errorf("%q called SearchRecordsByName(%q) %d times, want 0 (non-held numeric ID must fall through without name search)", q, "99999999", n)
		}
		for _, call := range s.nameSearchCalls {
			if isAllDigits(strings.TrimPrefix(call, "#")) {
				t.Errorf("%q name-searched numeric string %q", q, call)
			}
		}
	}
}

func TestAskLimitedStockNumericNPCGuardPreserved(t *testing.T) {
	// Bare numeric target colliding with a held NPC still prefers the NPC
	// reading and falls through; explicit "item <id>" still answers by ID.
	for _, q := range []string{"is 10118 limited stock?", "is #10118 limited stock?"} {
		s := newLimitedStockNumericFakeStore()
		resp := Ask(context.Background(), s, q, nil)
		if resp.Intent == intentItemLimitedStock {
			t.Errorf("%q bare numeric NPC collision misfired as item.limited_stock (status %s)", q, resp.Status)
		}
	}
	s := newLimitedStockNumericFakeStore()
	explicit := Ask(context.Background(), s, "is item 10118 limited stock?", nil)
	if explicit.Status != "partial" || explicit.Intent != intentItemLimitedStock {
		t.Errorf("explicit item form = %s/%s reason %s, want partial/item.limited_stock", explicit.Status, explicit.Intent, explicit.Reason)
	}
	if n := s.nameSearchCount("10118"); n != 0 {
		t.Errorf("explicit item 10118 called SearchRecordsByName(%q) %d times, want 0", "10118", n)
	}
	// Non-numeric NPC name still falls through untouched.
	nameStore := newLimitedStockNumericFakeStore()
	named := Ask(context.Background(), nameStore, "is Synthetic Guard NPC limited stock?", nil)
	if named.Intent == intentItemLimitedStock {
		t.Errorf("non-numeric NPC target misfired as item.limited_stock (status %s)", named.Status)
	}
}
