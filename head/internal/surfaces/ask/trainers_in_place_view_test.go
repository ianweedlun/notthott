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

	tv := expandTableData(v)
	if len(tv.Headers) != 4 || tv.Headers[0] != "NPC" || tv.Headers[1] != "Label (npc.subname)" || tv.Headers[2] != "Zone" || tv.Headers[3] != "Label source" {
		t.Fatalf("headers = %v", tv.Headers)
	}
	if tv.Kind != "trainers_in_place" || tv.Mode != "trainers_in_place" || !tv.Truncated || tv.Cap != 200 || tv.Total != 502 || len(tv.Rows) != 2 {
		t.Fatalf("expandTableData vm mismatch: %+v", tv)
	}
	if tv.Rows[0][0].Href != "/npcs/5513" || tv.Rows[0][0].LinkName != "Test Miner" {
		t.Fatalf("row link cell = %+v", tv.Rows[0][0])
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
	if strings.Count(html, "<th ") != 4 {
		t.Errorf("expected 4 th cells, got %d", strings.Count(html, "<th "))
	}
	text := strings.Join(regexp.MustCompile(`<[^>]+>`).Split(html, -1), " ")
	text = strings.Join(strings.Fields(text), " ")
	if !strings.Contains(text, "Showing first 200 of 502 rows.") {
		t.Errorf("truncation note missing in rendered text: %s", text[len(text)-160:])
	}
}
