package apiv1

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

type npcLootParityStore struct {
	*sectionParityStore
	loot map[int64]*oracle2.NPCLootForNPC
}

func (s *npcLootParityStore) LootDropsForNPC(ctx context.Context, npcID int64) (*oracle2.NPCLootForNPC, error) {
	if res, ok := s.loot[npcID]; ok {
		return res, nil
	}
	empty := oracle2.NPCLootForNPCFromStatements(npcID, nil, nil, nil)
	return &empty, nil
}

func npcLootDropStmts(npcID int64, chances map[int64]int) []oracle2.StatementRow {
	ids := make([]int64, 0, len(chances))
	for id := range chances {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out := make([]oracle2.StatementRow, 0, len(ids))
	for _, item := range ids {
		val := fmt.Sprintf(`{"npcs":[{"npc_id":%d,"chance_per_10000":%d}],"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`, npcID, chances[item])
		out = append(out, oracle2.StatementRow{
			Kind: "item_source", EntityID: fmt.Sprintf("%d", item), Property: "dropped_by", ValueJSON: val,
			Rank: "normal", Layer: "annot:foreverfraddons",
			Source:      "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop",
			TargetBuild: "1.60.1.71542",
		})
	}
	return out
}

func npcLootAPIIDs(t *testing.T, fields map[string]any) []int64 {
	t.Helper()
	raw, ok := fields["loot"].([]any)
	if !ok {
		t.Fatalf("fields.loot = %T, want array", fields["loot"])
	}
	ids := make([]int64, 0, len(raw))
	for _, row := range raw {
		m, ok := row.(map[string]any)
		if !ok {
			t.Fatalf("loot row = %T, want object", row)
		}
		id, _ := m["item_id"].(float64)
		ids = append(ids, int64(id))
	}
	return ids
}

func npcLootHTMLItemIDs(t *testing.T, html string) []int64 {
	t.Helper()
	re := regexp.MustCompile(`/items/([0-9]+)`)
	seen := map[int64]bool{}
	ids := []int64{}
	for _, m := range re.FindAllStringSubmatch(html, -1) {
		var id int64
		if _, err := fmt.Sscanf(m[1], "%d", &id); err == nil && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func npcLootAskIDs(t *testing.T, resp askengine.Response) []int64 {
	t.Helper()
	if resp.View == nil {
		t.Fatalf("ask response view is nil (status %s reason %s)", resp.Status, resp.Reason)
	}
	ids := make([]int64, 0, len(resp.View.Rows))
	for _, r := range resp.View.Rows {
		switch v := r["item_id"].(type) {
		case int64:
			ids = append(ids, v)
		case int:
			ids = append(ids, int64(v))
		case float64:
			ids = append(ids, int64(v))
		default:
			t.Fatalf("ask row item_id = %T %v", r["item_id"], r["item_id"])
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// TestNPCLootAPIPageAskParity pins the Wave-2 Slice 9 contract: NPC API
// fields.loot / loot_total, the HTML Loot table and the Ask npc.drops view
// read the same shared union, so row counts and item ID sets agree exactly
// across all three surfaces, and rates/flags stay honest.
func TestNPCLootAPIPageAskParity(t *testing.T) {
	base := buildSectionParityStore()
	stmts := npcLootDropStmts(4306, map[int64]int{10: 8600, 11: 0, 12: 2500})
	c30, c04 := 30.0, 0.4
	designed := []oracle2.NPCLootDesignedRow{
		{ItemID: 10, Origin: "designed", Chance: &c30, Layer: "world:polestar", Build: "1.60.1.71346", Source: "world:polestar item_source"},
		{ItemID: 13, Origin: "designed", Chance: &c04, Layer: "world:polestar", Build: "1.60.1.71346", Source: "world:polestar item_source"},
		{ItemID: 14, Origin: "recorded", Layer: "world:eglink", Build: "1.60.1.71542", Source: "world:eglink loot"},
	}
	names := map[int64]string{10: "Synthetic A", 11: "Synthetic B", 12: "Synthetic C", 13: "Synthetic D", 14: "Synthetic E"}
	res := oracle2.NPCLootForNPCFromStatements(4306, stmts, designed, names)
	if len(res.Rows) != 5 {
		t.Fatalf("fixture union rows = %d, want 5", len(res.Rows))
	}
	base.rows["npc/4306"] = []oracle2.FieldRow{
		secField("npc", "4306", "name", `"Synthetic Lootmob"`, "client"),
	}
	s := &npcLootParityStore{
		sectionParityStore: base,
		loot:               map[int64]*oracle2.NPCLootForNPC{4306: &res},
	}

	code, body, raw := doSectionParityReq(t, s, "GET", "/api/v1/npcs/4306?provenance=1")
	requireStatus(t, code, 200, "/api/v1/npcs/4306?provenance=1")
	validateSchema(t, body, "NpcRecord")
	fields := body["fields"].(map[string]any)

	apiIDs := npcLootAPIIDs(t, fields)
	wantIDs := []int64{10, 11, 12, 13, 14}
	if !equalInt64Slices(apiIDs, wantIDs) {
		t.Fatalf("API loot item IDs = %v, want %v", apiIDs, wantIDs)
	}
	if total, _ := fields["loot_total"].(float64); int(total) != len(apiIDs) || int(total) != 5 {
		t.Fatalf("loot_total = %v, len = %d, want 5", fields["loot_total"], len(apiIDs))
	}
	if v, _ := fields["loot_dropped_by_total"].(float64); int(v) != 3 {
		t.Errorf("loot_dropped_by_total = %v, want 3", fields["loot_dropped_by_total"])
	}
	if v, _ := fields["loot_designed_total"].(float64); int(v) != 3 {
		t.Errorf("loot_designed_total = %v, want 3", fields["loot_designed_total"])
	}
	prov, ok := fields["loot_provenance"].(map[string]any)
	if !ok {
		t.Fatalf("loot_provenance missing/type %T", fields["loot_provenance"])
	}
	layers, _ := prov["layers"].([]any)
	if len(layers) != 2 || layers[0] != "annot:foreverfraddons" || layers[1] != "world:polestar" {
		t.Errorf("loot_provenance.layers = %v", prov["layers"])
	}
	if attr, _ := prov["attribution"].(string); !strings.Contains(attr, "GPL-3.0") || !strings.Contains(attr, "CC BY-SA 4.0") {
		t.Errorf("loot_provenance.attribution = %q, want GPL + CC BY-SA 4.0", attr)
	}
	if strings.Contains(strings.ToLower(string(raw)), "wowhead") {
		t.Errorf("NPC API body must never mention wowhead")
	}

	// Row-level flags/rates through the JSON API shape.
	rowsByID := map[int64]map[string]any{}
	for _, row := range fields["loot"].([]any) {
		m := row.(map[string]any)
		rowsByID[int64(m["item_id"].(float64))] = m
	}
	r10 := rowsByID[10]
	if r10["in_dropped_by"] != true || r10["loot_recorded"] != true || r10["designed"] != true {
		t.Errorf("overlap row 10 flags = %v", r10)
	}
	if v, _ := r10["chance_per_10000"].(float64); int(v) != 8600 {
		t.Errorf("row 10 chance_per_10000 = %v, want 8600", r10["chance_per_10000"])
	}
	if r10["rate"] != "86%" {
		t.Errorf("row 10 rate = %v, want 86%%", r10["rate"])
	}
	r11 := rowsByID[11]
	if r11["rate"] != "rate unknown" {
		t.Errorf("row 11 rate = %v, want rate unknown", r11["rate"])
	}
	if strings.Contains(fmt.Sprint(r11["rate"]), "0%") {
		t.Errorf("row 11 rendered a 0%% rate")
	}
	r13 := rowsByID[13]
	if _, present := r13["chance_per_10000"]; present {
		t.Errorf("designed-only row 13 carries chance_per_10000: %v", r13["chance_per_10000"])
	}
	if r13["designed"] != true || r13["in_dropped_by"] != false || r13["rate"] != oracle2.NPCLootDesignedOnlyRateText {
		t.Errorf("row 13 = %v", r13)
	}
	if r14 := rowsByID[14]; r14["source_origin"] != "recorded" || r14["rate"] != oracle2.NPCLootDesignedOnlyRateText {
		t.Errorf("recorded-only row 14 = %v", r14)
	}

	// HTML Loot table: same row count and link IDs, [Name] convention.
	vm := records.NPCLootForResult(&res)
	if vm == nil || vm.Total != 5 || len(vm.Rows) != 5 {
		t.Fatalf("records VM = %+v, want 5 rows", vm)
	}
	var buf bytes.Buffer
	if err := records.NPCLootSection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render NPCLootSection: %v", err)
	}
	html := buf.String()
	if got := strings.Count(html, `data-npc-loot-row="1"`); got != len(apiIDs) {
		t.Errorf("HTML Loot row count = %d, want %d", got, len(apiIDs))
	}
	if got := strings.Count(html, `<tbody>`); got != 1 {
		t.Errorf("HTML Loot table tbody count = %d, want 1", got)
	}
	htmlIDs := npcLootHTMLItemIDs(t, html)
	if !equalInt64Slices(htmlIDs, apiIDs) {
		t.Errorf("HTML Loot item IDs = %v, want API set %v", htmlIDs, apiIDs)
	}
	for _, id := range apiIDs {
		if !strings.Contains(html, fmt.Sprintf("/items/%d", id)) {
			t.Errorf("HTML Loot missing /items/%d link", id)
		}
	}
	if !strings.Contains(html, "[Synthetic A]") {
		t.Errorf("HTML Loot missing [Synthetic A] bracket link convention: %s", html)
	}
	if strings.Contains(html, `data-loot-rate="0%"`) {
		t.Errorf("HTML Loot rendered a 0%% rate")
	}
	if strings.Contains(strings.ToLower(html), "wowhead") {
		t.Errorf("Loot HTML must never mention wowhead")
	}

	// Ask npc.drops built from the same shared union result.
	askResp := askengine.NPCLootForNPCResponse(&askengine.RecordData{Kind: "npc", ID: 4306, Name: "Synthetic Lootmob"}, &res, 6496, "1.60.1.71619")
	if askResp.Status != "answered" || askResp.View == nil {
		t.Fatalf("ask status/view = %s/%+v, want answered", askResp.Status, askResp.View)
	}
	if askResp.View.TotalMatch == nil || *askResp.View.TotalMatch != 5 || len(askResp.View.Rows) != 5 {
		t.Fatalf("ask view total=%v rows=%d, want 5/5", askResp.View.TotalMatch, len(askResp.View.Rows))
	}
	askIDs := npcLootAskIDs(t, askResp)
	if !equalInt64Slices(askIDs, apiIDs) {
		t.Errorf("Ask item IDs = %v, want API/HTML set %v", askIDs, apiIDs)
	}

	// NPC with no union items omits every loot key and yields nil VM / not_found.
	s.rows["npc/288"] = []oracle2.FieldRow{secField("npc", "288", "name", `"Synthetic Zero"`, "client")}
	code2, body2, raw2 := doSectionParityReq(t, s, "GET", "/api/v1/npcs/288?provenance=1")
	requireStatus(t, code2, 200, "/api/v1/npcs/288?provenance=1")
	validateSchema(t, body2, "NpcRecord")
	fields2 := body2["fields"].(map[string]any)
	for _, k := range []string{"loot", "loot_total", "loot_dropped_by_total", "loot_designed_total", "loot_provenance"} {
		if _, present := fields2[k]; present {
			t.Errorf("zero-item NPC must omit fields.%s, got %v", k, fields2[k])
		}
	}
	emptyRes := oracle2.NPCLootForNPCFromStatements(288, nil, nil, nil)
	if got := records.NPCLootForResult(&emptyRes); got != nil {
		t.Errorf("zero-item NPC must have no HTML Loot VM: %+v", got)
	}
	emptyAsk := askengine.NPCLootForNPCResponse(&askengine.RecordData{Kind: "npc", ID: 288, Name: "Synthetic Zero"}, &emptyRes, 6496, "1.60.1.71619")
	if emptyAsk.Status != "not_found" || emptyAsk.Reason != "npc_drop_sources_not_recorded" {
		t.Errorf("empty Ask = %s/%s, want not_found/npc_drop_sources_not_recorded", emptyAsk.Status, emptyAsk.Reason)
	}
	if strings.Contains(strings.ToLower(string(raw2)), "wowhead") {
		t.Errorf("zero-item NPC API body must never mention wowhead")
	}

	// The ask rows must JSON-encode without any rendered 0% rate.
	askRaw, _ := json.Marshal(askResp.View.Rows)
	if strings.Contains(string(askRaw), `"rate":"0%"`) {
		t.Errorf("Ask rows rendered a 0%% rate: %s", string(askRaw))
	}
}
