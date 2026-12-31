package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func askLootMemStore() *memStore {
	return &memStore{
		build: "1.60.1.71619",
		records: map[string]map[int64]*RecordData{
			"npc": {
				4306: {Kind: "npc", ID: 4306, Name: "Synthetic Lootmob", Fields: map[string]any{"name": "Synthetic Lootmob", "level": 30}},
				288:  {Kind: "npc", ID: 288, Name: "Synthetic Zero", Fields: map[string]any{"name": "Synthetic Zero", "level": 25}},
				100:  {Kind: "npc", ID: 100, Name: "Synthetic Hundred", Fields: map[string]any{"name": "Synthetic Hundred", "level": 10}},
				11:   {Kind: "npc", ID: 11, Name: "Synthetic Twin", Fields: map[string]any{"name": "Synthetic Twin", "level": 10}},
				12:   {Kind: "npc", ID: 12, Name: "Synthetic Twin", Fields: map[string]any{"name": "Synthetic Twin", "level": 11}},
			},
			"item": {
				100:  {Kind: "item", ID: 100, Name: "Synthetic DropItem", Fields: map[string]any{"name": "Synthetic DropItem"}},
				2320: {Kind: "item", ID: 2320, Name: "Synthetic Coarse Item", Fields: map[string]any{"name": "Synthetic Coarse Item"}},
			},
		},
	}
}

func askLootStmt(itemID int64, npcsJSON string) oracle2.StatementRow {
	return oracle2.StatementRow{
		Kind: "item_source", EntityID: fmt.Sprintf("%d", itemID), Property: "dropped_by",
		ValueJSON: fmt.Sprintf(`{"npcs":%s,"count":3,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`, npcsJSON),
		Rank: "normal", Layer: "annot:foreverfraddons",
		Source:      "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop",
		TargetBuild: "1.60.1.71542",
	}
}

func askLootF64(v float64) *float64 { return &v }

// TestNPCLootRoutingShapes pins the Wave-2 Slice 9 routing: the natural loot
// phrasings resolve NPC-only targets to npc.drops (not npc.fact/item.fact/
// item.sources), item targets fall through untouched, and ambiguous NPC names
// keep the existing ambiguous candidate handling.
func TestNPCLootRoutingShapes(t *testing.T) {
	ctx := context.Background()
	st := askLootMemStore()

	npcQueries := []string{
		"what does Synthetic Lootmob drop?",
		"what does npc 4306 drop?",
		"what does npc #4306 drop?",
		"what does NPC 4306 drop?",
		"what drops from Synthetic Lootmob?",
		"what drops from npc 4306?",
		"loot from npc 4306?",
		"loot of Synthetic Lootmob?",
		"what can Synthetic Lootmob drop?",
	}
	for _, q := range npcQueries {
		r := Ask(ctx, st, q, nil)
		if r.Intent != intentNPCDrops {
			t.Errorf("%q -> intent=%q status=%q reason=%q, want npc.drops", q, r.Intent, r.Status, r.Reason)
			continue
		}
		if r.Status != "not_found" || r.Reason != "npc_drop_sources_not_recorded" {
			t.Errorf("%q -> status=%q reason=%q, want not_found/npc_drop_sources_not_recorded (no PG pool)", q, r.Status, r.Reason)
		}
		if r.Entity == nil || r.Entity.Kind != "npc" || r.Entity.ID != 4306 {
			t.Errorf("%q -> entity=%+v, want npc 4306", q, r.Entity)
		}
	}

	// Item-target guard: "item 100" must never resolve as NPC 100 (which IS in
	// the store) and must fall through to item.sources untouched.
	for _, q := range []string{
		"what drops item 100?",
		"where does item 100 drop?",
	} {
		if _, ok := npcLootPreDispatch(ctx, st, q); ok {
			t.Errorf("npcLootPreDispatch claimed item-target query %q", q)
		}
		r := Ask(ctx, st, q, nil)
		if r.Intent != "item.sources" {
			t.Errorf("%q -> intent=%q status=%q, want item.sources untouched", q, r.Intent, r.Status)
		}
	}
	// "what drops from item 100?" matches the new from-shape, but the explicit
	// item prefix must not be resolved as an NPC; the original item.sources
	// matching keeps the query (and never answers npc.drops).
	if _, ok := npcLootPreDispatch(ctx, st, "what drops from item 100?"); ok {
		t.Errorf("npcLootPreDispatch claimed 'what drops from item 100?'")
	}
	if _, ok := npcLootPreDispatch(ctx, st, "what does item 100 drop?"); ok {
		t.Errorf("npcLootPreDispatch claimed 'what does item 100 drop?' (item 100 is not NPC 100)")
	}
	if r := Ask(ctx, st, "what does item 100 drop?", nil); r.Intent == intentNPCDrops {
		t.Errorf("'what does item 100 drop?' misrouted to npc.drops: %+v", r)
	}
	// An item name target never resolves as an NPC.
	if _, ok := npcLootPreDispatch(ctx, st, "what does Synthetic Coarse Item drop?"); ok {
		t.Errorf("npcLootPreDispatch claimed item-name target")
	}
	// Unknown target falls through (no npc.drops interception).
	if _, ok := npcLootPreDispatch(ctx, st, "what does Zzyzz Qqq drop?"); ok {
		t.Errorf("npcLootPreDispatch claimed unresolved target")
	}

	// Ambiguous NPC name keeps ambiguous npc_ambiguous candidates.
	r := Ask(ctx, st, "what does Synthetic Twin drop?", nil)
	if r.Status != "ambiguous" || r.Intent != intentNPCDrops || r.Reason != "npc_ambiguous" || len(r.Candidates) != 2 {
		t.Errorf("ambiguous twin -> status=%q intent=%q reason=%q cands=%d, want ambiguous/npc.drops/npc_ambiguous/2",
			r.Status, r.Intent, r.Reason, len(r.Candidates))
	}
}

func askLootUnionFixture() *oracle2.NPCLootForNPC {
	stmts := []oracle2.StatementRow{
		askLootStmt(10, `[{"npc_id":4306,"chance_per_10000":8600}]`),
		askLootStmt(11, `[{"npc_id":4306,"chance_per_10000":0}]`),
		askLootStmt(12, `[{"npc_id":4306,"chance_per_10000":2500}]`),
	}
	designed := []oracle2.NPCLootDesignedRow{
		{ItemID: 10, Origin: "designed", Chance: askLootF64(30), Layer: "world:polestar", Build: "1.60.1.71346", Source: "world:polestar item_source"},
		{ItemID: 13, Origin: "designed", Chance: askLootF64(0.4), Layer: "world:polestar", Build: "1.60.1.71346", Source: "world:polestar item_source"},
		{ItemID: 14, Origin: "recorded", Layer: "world:eglink", Build: "1.60.1.71542", Source: "world:eglink loot"},
	}
	names := map[int64]string{10: "Synthetic A", 11: "Synthetic B", 12: "Synthetic C", 13: "Synthetic D", 14: "Synthetic E"}
	res := oracle2.NPCLootForNPCFromStatements(4306, stmts, designed, names)
	return &res
}

// TestNPCLootAnswerParityAndRates pins the answered npc.drops payload: row
// set equals the shared union, cap is max(200, N) with truncated=false, flags
// and rate labels distinguish dropped_by rows from designed-only rows, and no
// "0%" rate ever appears.
func TestNPCLootAnswerParityAndRates(t *testing.T) {
	res := askLootUnionFixture()
	rec := &RecordData{Kind: "npc", ID: 4306, Name: "Synthetic Lootmob"}
	resp := NPCLootForNPCResponse(rec, res, 6496, "1.60.1.71619")
	if resp.Status != "answered" || resp.Intent != intentNPCDrops || resp.View == nil {
		t.Fatalf("response status=%q intent=%q view=%v", resp.Status, resp.Intent, resp.View)
	}
	if resp.View.Kind != "npc_drops" || resp.View.Mode != "npc_drops" {
		t.Errorf("view kind/mode = %q/%q", resp.View.Kind, resp.View.Mode)
	}
	if resp.View.TotalMatch == nil || *resp.View.TotalMatch != 5 || len(resp.View.Rows) != 5 {
		t.Fatalf("total_matching=%v rows=%d, want 5/5", resp.View.TotalMatch, len(resp.View.Rows))
	}
	if resp.View.Cap != expandRowCap || resp.View.Truncated {
		t.Errorf("cap=%d truncated=%v, want 200/false", resp.View.Cap, resp.View.Truncated)
	}
	if resp.View.Alt == "" || !strings.Contains(resp.View.Alt, "drop-table entries") || !strings.Contains(resp.View.Alt, "game-data-only") {
		t.Errorf("alt not honest about source mix: %q", resp.View.Alt)
	}
	byID := map[int64]map[string]any{}
	ids := []int64{}
	for _, row := range resp.View.Rows {
		id := rowID(t, row)
		byID[id] = row
		ids = append(ids, id)
	}
	wantIDs := []int64{10, 11, 12, 13, 14}
	if len(ids) != len(wantIDs) {
		t.Fatalf("row ids = %v, want %v", ids, wantIDs)
	}
	for i := range wantIDs {
		if ids[i] != wantIDs[i] {
			t.Fatalf("row ids = %v, want sorted %v", ids, wantIDs)
		}
	}
	// Compatible keys preserved on every row.
	for _, id := range wantIDs {
		row := byID[id]
		for _, k := range []string{"id", "item_id", "name", "href", "source_kind", "source_origin", "origin", "layer", "build", "provenance", "in_dropped_by", "loot_recorded", "designed", "rate"} {
			if _, ok := row[k]; !ok {
				t.Errorf("row %d missing key %q: %v", id, k, row)
			}
		}
		if row["source_kind"] != "npc" {
			t.Errorf("row %d source_kind = %v", id, row["source_kind"])
		}
		if row["href"] != fmt.Sprintf("/items/%d", id) {
			t.Errorf("row %d href = %v", id, row["href"])
		}
	}
	// Row 10: overlap row carries dropped_by chance 8600 -> 86%, both flags.
	r10 := byID[10]
	if r10["in_dropped_by"] != true || r10["loot_recorded"] != true || r10["designed"] != true {
		t.Errorf("overlap row 10 flags = %v", r10)
	}
	if v, ok := r10["chance_per_10000"].(int); !ok || v != 8600 {
		// APIRow uses int64 in map; JSON encoding converts. Accept int/int64.
		if v64, ok64 := r10["chance_per_10000"].(int64); !ok64 || v64 != 8600 {
			t.Errorf("row 10 chance_per_10000 = %T %v, want 8600", r10["chance_per_10000"], r10["chance_per_10000"])
		}
	}
	if r10["rate"] != "86%" {
		t.Errorf("row 10 rate = %v, want 86%%", r10["rate"])
	}
	// Row 11: 0 chance -> rate unknown, never 0%.
	r11 := byID[11]
	if r11["rate"] != "rate unknown" || strings.Contains(fmt.Sprint(r11["rate"]), "0%") {
		t.Errorf("row 11 rate = %v, want rate unknown", r11["rate"])
	}
	// Designed-only row 13: no chance_per_10000, honest no-held-rate label.
	r13 := byID[13]
	if _, present := r13["chance_per_10000"]; present {
		t.Errorf("designed-only row 13 has chance_per_10000: %v", r13["chance_per_10000"])
	}
	if r13["designed"] != true || r13["in_dropped_by"] != false || r13["rate"] != oracle2.NPCLootDesignedOnlyRateText {
		t.Errorf("row 13 = %v", r13)
	}
	// Key fields.
	if f := resp.Fields; f["total_matching"] != 5 || f["dropped_by_count"] != 3 || f["designed_count"] != 3 ||
		f["designed_only_count"] != 2 || f["both_count"] != 1 || f["item_source_npcs_held"] != 6496 {
		t.Errorf("fields = %v", resp.Fields)
	}
	// No rendered 0% rate anywhere in the JSON rows.
	raw, _ := json.Marshal(resp.View.Rows)
	if strings.Contains(string(raw), `"rate":"0%"`) {
		t.Errorf("answered rows rendered a 0%% rate: %s", string(raw))
	}
	// Headline honesty.
	main, body := Headline(resp)
	if !strings.Contains(main, "5 loot-drop items") {
		t.Errorf("headline main = %q", main)
	}
	if !strings.Contains(body, "dropped_by") || !strings.Contains(body, "designed") {
		t.Errorf("headline body not honest about source mix: %q", body)
	}
}

// TestNPCLootCapMax200AndNoTruncation pins cap=max(200,N): a 366-row union
// (NPC 4306 scale) returns every row with truncated=false and cap 366.
func TestNPCLootCapMax200AndNoTruncation(t *testing.T) {
	stmts := make([]oracle2.StatementRow, 0, 366)
	for i := int64(1); i <= 366; i++ {
		stmts = append(stmts, askLootStmt(i, `[{"npc_id":4306,"chance_per_10000":12}]`))
	}
	res := oracle2.NPCLootForNPCFromStatements(4306, stmts, nil, nil)
	rec := &RecordData{Kind: "npc", ID: 4306, Name: "Synthetic Lootmob"}
	resp := NPCLootForNPCResponse(rec, &res, 0, "1.60.1.71619")
	if resp.Status != "answered" || resp.View == nil {
		t.Fatalf("response = %s/%v", resp.Status, resp.View)
	}
	if resp.View.TotalMatch == nil || *resp.View.TotalMatch != 366 || len(resp.View.Rows) != 366 {
		t.Fatalf("total=%v rows=%d, want 366/366", resp.View.TotalMatch, len(resp.View.Rows))
	}
	if resp.View.Cap != 366 || resp.View.Truncated {
		t.Errorf("cap=%d truncated=%v, want 366/false", resp.View.Cap, resp.View.Truncated)
	}
	if resp.Fields["total_matching"] != 366 {
		t.Errorf("fields total_matching = %v", resp.Fields["total_matching"])
	}
}

// TestNPCLootZeroUnionNotFound pins the zero-union not_found contract
// (npc_drop_sources_not_recorded, preserving ask-eval-13-expand.csv lines
// 15-16).
func TestNPCLootZeroUnionNotFound(t *testing.T) {
	empty := oracle2.NPCLootForNPCFromStatements(288, nil, nil, nil)
	rec := &RecordData{Kind: "npc", ID: 288, Name: "Synthetic Zero"}
	resp := NPCLootForNPCResponse(rec, &empty, 6496, "1.60.1.71619")
	if resp.Status != "not_found" || resp.Intent != intentNPCDrops || resp.Reason != "npc_drop_sources_not_recorded" {
		t.Fatalf("zero union -> status=%q intent=%q reason=%q", resp.Status, resp.Intent, resp.Reason)
	}
	if resp.Entity == nil || resp.Entity.ID != 288 || resp.View != nil {
		t.Errorf("zero union entity=%+v view=%+v, want entity 288 and no view", resp.Entity, resp.View)
	}
	if resp.Fields["item_source_npcs_held"] != 6496 {
		t.Errorf("item_source_npcs_held = %v", resp.Fields["item_source_npcs_held"])
	}
	main, body := Headline(resp)
	if !strings.Contains(main, "No item-source drop rows held") || !strings.Contains(strings.ToLower(body), "recorded") {
		t.Errorf("zero union headline = %q / %q", main, body)
	}
	// nil union behaves identically.
	nilResp := NPCLootForNPCResponse(rec, nil, 6496, "")
	if nilResp.Status != "not_found" || nilResp.Reason != "npc_drop_sources_not_recorded" {
		t.Errorf("nil union -> %s/%s", nilResp.Status, nilResp.Reason)
	}
}

func rowID(t *testing.T, row map[string]any) int64 {
	t.Helper()
	switch v := row["item_id"].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	}
	t.Fatalf("row item_id = %T %v", row["item_id"], row["item_id"])
	return 0
}
