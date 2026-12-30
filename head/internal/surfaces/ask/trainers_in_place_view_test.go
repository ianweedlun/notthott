package ask

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func TestTrainersInPlaceViewRenderHermetic(t *testing.T) {
	if !expandViewKind("trainers_in_place") {
		t.Fatal("expandViewKind does not recognize trainers_in_place")
	}
	total := 502
	rows := make([]map[string]any, 0, 2)
	for i := 0; i < 2; i++ {
		rows = append(rows, map[string]any{
			"npc_id": int64(5513 + i), "name": "Test Miner", "subname": "Mining Trainer",
			"href": "/npcs/5513", "zone": "Stormwind City", "zone_name": "Stormwind City",
			"provenance": "world:polestar (1.60.1.71619)",
		})
	}
	v := &askengine.ViewPayload{
		Kind: "trainers_in_place", Mode: "trainers_in_place",
		Alt: "held labels", TotalMatch: &total, Cap: 200, Truncated: true,
		Rows: rows, Provenance: []string{"world:polestar (1.60.1.71619)"},
	}

	e := expandTableData(v)
	if len(e.Headers) != 3 || e.Headers[0] != "NPC" || e.Headers[1] != "Label (npc.subname)" || e.Headers[2] != "Zone" {
		t.Fatalf("visible headers = %v, want 3 clean columns (Label source moved to drawer)", e.Headers)
	}
	if len(e.ProvHeaders) != 1 || e.ProvHeaders[0] != "Label source" || len(e.ProvRows) != 2 || e.ProvRows[0][0].Text != "world:polestar (1.60.1.71619)" {
		t.Fatalf("provenance columns = %v rows=%v", e.ProvHeaders, e.ProvRows)
	}
	if e.Kind != "trainers_in_place" || e.Mode != "trainers_in_place" || !e.Truncated || e.Cap != 200 || e.Total != 502 || len(e.Rows) != 2 {
		t.Fatalf("expandTableData vm mismatch: %+v", e)
	}
	if e.Rows[0][0].Href != "/npcs/5513" || e.Rows[0][0].LinkName != "Test Miner" {
		t.Fatalf("row link cell = %+v", e.Rows[0][0])
	}

	raw := renderAskView(v)
	if !strings.Contains(raw, `data-view-kind="trainers_in_place"`) || !strings.Contains(raw, `data-view-mode="trainers_in_place"`) {
		t.Errorf("renderAskView missing view attributes: %s", raw[:min(len(raw), 400)])
	}
	if strings.Contains(raw, "map[") {
		t.Errorf("renderAskView leaked Go map syntax: %s", raw)
	}
	var buf strings.Builder
	if err := ExpandRowsView(v).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if !strings.Contains(html, `href="/npcs/5513"`) || !strings.Contains(html, "[Test Miner]") {
		t.Errorf("expected bracketed record link [Test Miner] to /npcs/5513, got: %s", html[:min(len(html), 600)])
	}
	beforeDetails, afterDetails, _ := strings.Cut(html, "<details")
	if strings.Count(beforeDetails, "<th ") != 3 {
		t.Errorf("expected 3 visible th cells before drawer, got %d", strings.Count(beforeDetails, "<th "))
	}
	if !strings.Contains(afterDetails, "Label source") || !strings.Contains(afterDetails, "world:polestar (1.60.1.71619)") {
		t.Errorf("provenance column missing inside drawer: %s", afterDetails[:min(len(afterDetails), 400)])
	}
	text := strings.Join(regexp.MustCompile(`<[^>]+>`).Split(beforeDetails, -1), " ")
	text = strings.Join(strings.Fields(text), " ")
	if strings.Contains(text, "world:polestar") || strings.Contains(text, "1.60.1") {
		t.Errorf("provenance leaked outside drawer in text: %s", text)
	}
	if !strings.Contains(strings.Join(strings.Fields(strings.Join(regexp.MustCompile(`<[^>]+>`).Split(html, -1), " ")), " "), "Showing first 200 of 502 rows.") {
		t.Errorf("truncation note missing in rendered text")
	}
}
