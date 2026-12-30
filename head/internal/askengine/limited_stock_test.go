package askengine

import (
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type limitedStockFakeStore struct {
	*memStore
	byItem map[int64]*oracle2.HeldLimitedStockForItem
}

func (s *limitedStockFakeStore) LimitedStockForItem(_ context.Context, itemID int64) (*oracle2.HeldLimitedStockForItem, error) {
	if res, ok := s.byItem[itemID]; ok {
		return res, nil
	}
	return &oracle2.HeldLimitedStockForItem{
		ItemID:      itemID,
		Entries:     []oracle2.HeldLimitedStockForItemEntry{},
		Layer:       oracle2.LimitedStockLayer,
		Derivation:  oracle2.LimitedStockDerivation,
		Attribution: oracle2.ForeverFraddonsAttribution,
		Source:      oracle2.LimitedStockSource,
		TargetBuild: oracle2.LimitedStockBuild,
	}, nil
}

func newLimitedStockFakeStore() *limitedStockFakeStore {
	mem := &memStore{
		build: "1.60.1.71619",
		records: map[string]map[int64]*RecordData{
			"item": {
				6037: {Kind: "item", ID: 6037, Name: "Synthetic Limited Item", Build: "1.60.1.71619", Fields: map[string]any{"name": "Synthetic Limited Item"}},
				6038: {Kind: "item", ID: 6038, Name: "Synthetic Multi Interval Item", Build: "1.60.1.71619", Fields: map[string]any{"name": "Synthetic Multi Interval Item"}},
				6039: {Kind: "item", ID: 6039, Name: "Synthetic Non Limited Item", Build: "1.60.1.71619", Fields: map[string]any{"name": "Synthetic Non Limited Item"}},
			},
			"npc": {
				7001: {Kind: "npc", ID: 7001, Name: "Synthetic Vendor One", Build: "1.60.1.71619", Fields: map[string]any{"name": "Synthetic Vendor One"}},
			},
		},
	}
	single := &oracle2.HeldLimitedStockForItem{
		ItemID: 6037,
		Entries: []oracle2.HeldLimitedStockForItemEntry{
			{NPCID: 7001, MaxCount: 1, RestockSeconds: 43200},
			{NPCID: 7002, MaxCount: 3, RestockSeconds: 43200},
		},
		DeclaredCount: 2,
		Derivation:    oracle2.LimitedStockDerivation,
		Attribution:   oracle2.ForeverFraddonsAttribution,
		Source:        oracle2.LimitedStockSource,
		TargetBuild:   oracle2.LimitedStockBuild,
		SliceBuild:    "2026-12-29",
		SourceCommit:  "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381",
		Layer:         oracle2.LimitedStockLayer,
	}
	multi := &oracle2.HeldLimitedStockForItem{
		ItemID: 6038,
		Entries: []oracle2.HeldLimitedStockForItemEntry{
			{NPCID: 7001, MaxCount: 2, RestockSeconds: 60},
			{NPCID: 7002, MaxCount: 1, RestockSeconds: 43200},
			{NPCID: 7003, MaxCount: 4, RestockSeconds: 43200},
		},
		DeclaredCount: 3,
		Derivation:    oracle2.LimitedStockDerivation,
		Attribution:   oracle2.ForeverFraddonsAttribution,
		Source:        oracle2.LimitedStockSource,
		TargetBuild:   oracle2.LimitedStockBuild,
		SliceBuild:    "2026-12-29",
		SourceCommit:  "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381",
		Layer:         oracle2.LimitedStockLayer,
	}
	return &limitedStockFakeStore{
		memStore: mem,
		byItem:   map[int64]*oracle2.HeldLimitedStockForItem{6037: single, 6038: multi},
	}
}

func TestAskLimitedStockSingleInterval(t *testing.T) {
	queries := []string{
		"what is the restock interval for item 6037?",
		"What is the restock time for item 6037?",
		"restock interval for item 6037",
		"restock time of item 6037?",
		"is item 6037 limited stock?",
		"is 6037 limited stock?",
		"is Synthetic Limited Item limited stock?",
		"what is the restock interval for item Synthetic Limited Item?",
	}
	for _, q := range queries {
		s := newLimitedStockFakeStore()
		resp := Ask(context.Background(), s, q, nil)
		if resp.Status != "answered" || resp.Intent != intentItemLimitedStock {
			t.Errorf("%q -> status/intent %s/%s reason %s, want answered/item.limited_stock", q, resp.Status, resp.Intent, resp.Reason)
			continue
		}
		if resp.Entity == nil || resp.Entity.Kind != "item" || resp.Entity.ID != 6037 {
			t.Errorf("%q entity = %+v, want item 6037", q, resp.Entity)
		}
		if got := fieldInt64(resp.Fields, "restock_seconds"); got != 43200 {
			t.Errorf("%q fields.restock_seconds = %d, want 43200", q, got)
		}
		if got := fieldInt64(resp.Fields, "limited_stock_total"); got != 2 {
			t.Errorf("%q limited_stock_total = %d, want 2", q, got)
		}
		if got := exStr(resp.Fields["derivation"]); got != "server_npc_vendor" {
			t.Errorf("%q derivation = %q, want server_npc_vendor", q, got)
		}
		if got := exStr(resp.Fields["attribution"]); got != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" {
			t.Errorf("%q attribution = %q", q, got)
		}
		main, body := Headline(resp)
		if !strings.Contains(main, "43200") {
			t.Errorf("%q main missing exact restock seconds 43200: %q", q, main)
		}
		for _, want := range []string{"43200", "base restock interval from server config", "base stock capacity", "server_npc_vendor", "annot:foreverfraddons", oracle2.ForeverFraddonsAttribution} {
			if !strings.Contains(main+" "+body, want) {
				t.Errorf("%q main/body missing %q: %s | %s", q, want, main, body)
			}
		}
		if strings.Contains(strings.ToLower(main+" "+body), "wowhead") {
			t.Errorf("%q must never mention wowhead", q)
		}
		// The answer must never *claim* a live timer; it explicitly disclaims one.
		if strings.Contains(strings.ToLower(body), "countdown timer:") {
			t.Errorf("%q body claims a live countdown timer: %s", q, body)
		}
		assertNoWowhead(t, q, resp)
	}
}

func TestAskLimitedStockMultiIntervalReportsEachExactly(t *testing.T) {
	s := newLimitedStockFakeStore()
	resp := Ask(context.Background(), s, "what is the restock interval for item 6038?", nil)
	if resp.Status != "answered" || resp.Intent != intentItemLimitedStock {
		t.Fatalf("status/intent = %s/%s reason %s, want answered/item.limited_stock", resp.Status, resp.Intent, resp.Reason)
	}
	if _, single := resp.Fields["restock_seconds"]; single {
		t.Errorf("multi-interval item must not carry a single averaged restock_seconds: %v", resp.Fields["restock_seconds"])
	}
	intervals := fieldRowList(resp.Fields["restock_intervals"])
	if len(intervals) != 2 {
		t.Fatalf("restock_intervals = %v, want 2 distinct intervals", intervals)
	}
	if fieldInt64(intervals[0], "restock_seconds") != 60 || fieldInt64(intervals[0], "vendor_count") != 1 {
		t.Errorf("interval[0] = %v, want 60s across 1 vendor", intervals[0])
	}
	if fieldInt64(intervals[1], "restock_seconds") != 43200 || fieldInt64(intervals[1], "vendor_count") != 2 {
		t.Errorf("interval[1] = %v, want 43200s across 2 vendors", intervals[1])
	}
	main, body := Headline(resp)
	for _, want := range []string{"60 seconds", "43200 seconds", "1 vendors", "2 vendors"} {
		if !strings.Contains(main, want) {
			t.Errorf("multi-interval main missing %q: %q", want, main)
		}
	}
	for _, want := range []string{"60 seconds", "43200 seconds", "base stock capacity", "never averaged", "base restock interval from server config", "server_npc_vendor"} {
		if !strings.Contains(main+" "+body, want) {
			t.Errorf("multi-interval main/body missing %q: %s | %s", want, main, body)
		}
	}
	entries := fieldRowList(resp.Fields["entries"])
	if len(entries) != 3 {
		t.Errorf("entries = %d, want 3 vendor rows", len(entries))
	}
	assertNoWowhead(t, "multi interval", resp)
}

func TestAskLimitedStockNonVlimItemIsPartialNonAbsence(t *testing.T) {
	for _, q := range []string{"is item 6039 limited stock?", "what is the restock interval for item 6039?"} {
		s := newLimitedStockFakeStore()
		resp := Ask(context.Background(), s, q, nil)
		if resp.Status != "partial" || resp.Intent != intentItemLimitedStock {
			t.Errorf("%q -> status/intent %s/%s reason %s, want partial/item.limited_stock", q, resp.Status, resp.Intent, resp.Reason)
			continue
		}
		if resp.Reason != "limited_stock_not_recorded" {
			t.Errorf("%q reason = %q, want limited_stock_not_recorded", q, resp.Reason)
		}
		if fieldInt64(resp.Fields, "limited_stock_total") != 0 {
			t.Errorf("%q limited_stock_total = %v, want 0", q, resp.Fields["limited_stock_total"])
		}
		main, body := Headline(resp)
		joined := strings.ToLower(main + " " + body)
		for _, want := range []string{"not proof", "unlimited-stock", "no held limited-stock configuration entry"} {
			if !strings.Contains(joined, want) {
				t.Errorf("%q main/body missing non-absence wording %q: %s | %s", q, want, main, body)
			}
		}
		if strings.Contains(joined, "not limited stock") {
			t.Errorf("%q flat-denies limited stock: %s | %s", q, main, body)
		}
		assertNoWowhead(t, q, resp)
	}
}

func TestAskLimitedStockNonItemTargetFallsThrough(t *testing.T) {
	queries := []string{
		"is 7001 limited stock?",
		"is Synthetic Vendor One limited stock?",
		"is item 999999 limited stock?",
	}
	for _, q := range queries {
		s := newLimitedStockFakeStore()
		resp := Ask(context.Background(), s, q, nil)
		if resp.Intent == intentItemLimitedStock {
			t.Errorf("%q misfired as item.limited_stock (status %s)", q, resp.Status)
		}
	}
}

func TestAskLimitedStockBareNumericTargetCollidingWithNPCFallsThrough(t *testing.T) {
	s := newLimitedStockFakeStore()
	// Same numeric id exists as both a held NPC and a held item: the bare
	// "is <id> limited stock" form falls through (NPC reading preferred), while
	// the explicit "is item <id> limited stock" form still answers.
	s.records["npc"][6037] = &RecordData{Kind: "npc", ID: 6037, Name: "Synthetic NPC Collision", Build: "1.60.1.71619", Fields: map[string]any{"name": "Synthetic NPC Collision"}}
	bare := Ask(context.Background(), s, "is 6037 limited stock?", nil)
	if bare.Intent == intentItemLimitedStock {
		t.Errorf("bare numeric target colliding with an NPC misfired as item.limited_stock (status %s)", bare.Status)
	}
	explicit := Ask(context.Background(), s, "is item 6037 limited stock?", nil)
	if explicit.Status != "answered" || explicit.Intent != intentItemLimitedStock {
		t.Errorf("explicit item form = %s/%s reason %s, want answered/item.limited_stock", explicit.Status, explicit.Intent, explicit.Reason)
	}
}
