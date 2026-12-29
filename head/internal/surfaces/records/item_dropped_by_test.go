package records

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestForeverDropChanceTextFormatting(t *testing.T) {
	cases := []struct {
		raw  int64
		want string
	}{
		{0, "rate unknown"},
		{-5, "rate unknown"},
		{1, "0.01%"},
		{50, "0.5%"},
		{100, "1%"},
		{430, "4.3%"},
		{1220, "12.2%"},
		{1250, "12.5%"},
		{2857, "28.57%"},
		{3333, "33.33%"},
		{9999, "99.99%"},
		{10000, "100%"},
	}
	for _, tc := range cases {
		if got := foreverDropChanceText(tc.raw); got != tc.want {
			t.Errorf("foreverDropChanceText(%d) = %q, want %q", tc.raw, got, tc.want)
		}
	}
	if foreverDropChanceText(0) == "0%" {
		t.Error("zero chance must never format as 0%")
	}
}

func TestItemDroppedBySectionAndRowParity(t *testing.T) {
	dropBy := `{"npcs":[{"npc_id":2004,"chance_per_10000":10000},{"npc_id":1367,"chance_per_10000":0},{"npc_id":117,"chance_per_10000":1220}],"count":3,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	stmts := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "808", Property: "dropped_by", ValueJSON: dropBy,
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop", TargetBuild: "1.60.1.71542"},
		{Kind: "item_source", EntityID: "808", Property: "sold_by",
			ValueJSON: `{"npc_ids":[117],"count":1}`,
			Layer:     "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", TargetBuild: "1.60.1.71542"},
		{Kind: "item_source", EntityID: "808", Property: "designed",
			ValueJSON: `[{"chance":10,"source_id":40,"source_kind":"npc"}]`,
			Layer:     "world:polestar", Source: "world:polestar item_source", TargetBuild: "1.60.1.71346"},
	}
	q := fillStubQuerier{stmts: stmts}
	allNames := map[oracle2.EntityRef]string{
		{Kind: "npc", ID: "117"}:  "Synthetic Dropper A",
		{Kind: "npc", ID: "1367"}: "Synthetic Dropper B",
		{Kind: "npc", ID: "2004"}: "Synthetic Dropper C",
	}
	vm, err := buildItemDroppedBy(context.Background(), "808", allNames, nil, q)
	if err != nil {
		t.Fatalf("buildItemDroppedBy: %v", err)
	}
	if vm == nil {
		t.Fatal("buildItemDroppedBy returned nil")
	}
	if vm.Total != 3 || len(vm.Rows) != 3 {
		t.Fatalf("dropped_by total=%d rows=%d, want 3/3", vm.Total, len(vm.Rows))
	}
	wantIDs := []string{"117", "1367", "2004"}
	wantNames := []string{"Synthetic Dropper A", "Synthetic Dropper B", "Synthetic Dropper C"}
	wantChance := []int64{1220, 0, 10000}
	wantChanceText := []string{"12.2%", "rate unknown", "100%"}
	for i, r := range vm.Rows {
		if r.NPC.Href != "/npcs/"+wantIDs[i] || r.NPC.Name != wantNames[i] {
			t.Errorf("row[%d] npc = %+v, want /npcs/%s %q", i, r.NPC, wantIDs[i], wantNames[i])
		}
		if r.ChancePer10000 != wantChance[i] || r.ChanceText != wantChanceText[i] {
			t.Errorf("row[%d] chance = %d/%q, want %d/%q", i, r.ChancePer10000, r.ChanceText, wantChance[i], wantChanceText[i])
		}
	}
	if vm.Layer != "annot:foreverfraddons" || vm.Build != "1.60.1.71542" ||
		!strings.Contains(vm.Attribution, "foreverfraddons/forever-db") {
		t.Errorf("dropped_by provenance = layer %s build %s attr %s", vm.Layer, vm.Build, vm.Attribution)
	}

	var buf bytes.Buffer
	if err := ItemDroppedBySection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render ItemDroppedBySection: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`data-section="item-dropped-by"`, "Dropped by", "[Synthetic Dropper A]", "[Synthetic Dropper B]",
		"[Synthetic Dropper C]", `href="/npcs/117"`, `href="/npcs/1367"`, `href="/npcs/2004"`,
		"Showing 3 of 3 dropped by NPC sources", "annot:foreverfraddons", "1.60.1.71542",
		"foreverfraddons/forever-db", "12.2%", "rate unknown", "100%",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("ItemDroppedBySection missing %q in:\n%s", want, html)
		}
	}
	// HTML dropped-by row count must equal the API/VM row count exactly.
	if got := strings.Count(html, `data-drop-row="1"`); got != len(vm.Rows) || got != vm.Total {
		t.Errorf("HTML dropped-by rows = %d, want len(rows)=%d total=%d", got, len(vm.Rows), vm.Total)
	}
	// The zero-chance row must render "rate unknown" and never "0%".
	// Split per row on the marker.
	parts := strings.Split(html, `data-drop-row="1"`)
	if len(parts) != vm.Total+1 {
		t.Fatalf("row split count = %d, want %d", len(parts)-1, vm.Total)
	}
	for i := 1; i < len(parts); i++ {
		rowEnd := strings.Index(parts[i], "</li>")
		if rowEnd < 0 {
			t.Fatalf("row %d missing closing </li>", i-1)
		}
		row := parts[i][:rowEnd]
		if strings.Contains(row, "1367") {
			if !strings.Contains(row, "rate unknown") {
				t.Errorf("zero-chance row missing rate unknown: %s", row)
			}
			if strings.Contains(row, "0%") {
				t.Errorf("zero-chance row must never render 0%%: %s", row)
			}
		}
	}

	// dropped_by must never leak into the existing designed/recorded sources block,
	// and sold_by stays available alongside.
	sources, err := buildItemSources(context.Background(), "808", allNames, nil, q, "1.60.1.71619")
	if err != nil {
		t.Fatalf("buildItemSources: %v", err)
	}
	if sources.Total != 1 || len(sources.Rows) != 1 || sources.Rows[0].Basis != "designed" {
		t.Errorf("buildItemSources = %+v, want only the designed row (dropped_by excluded)", sources)
	}
	sold, err := buildItemSoldBy(context.Background(), "808", allNames, nil, q)
	if err != nil {
		t.Fatalf("buildItemSoldBy: %v", err)
	}
	if sold == nil || sold.Total != 1 || len(sold.Rows) != 1 || sold.Rows[0].Href != "/npcs/117" {
		t.Errorf("sold_by alongside dropped_by = %+v, want 1 row npc 117", sold)
	}
}

func TestItemDroppedByOmittedWhenAbsent(t *testing.T) {
	stmts := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "2589", Property: "designed",
			ValueJSON: `[{"chance":10,"source_id":40,"source_kind":"npc"}]`,
			Layer:     "world:polestar", Source: "world:polestar item_source", TargetBuild: "1.60.1.71346"},
	}
	q := fillStubQuerier{stmts: stmts}
	vm, err := buildItemDroppedBy(context.Background(), "2589", map[oracle2.EntityRef]string{}, nil, q)
	if err != nil {
		t.Fatalf("buildItemDroppedBy: %v", err)
	}
	if vm != nil {
		t.Errorf("dropped_by VM for item without dropped_by = %+v, want nil", vm)
	}
}
