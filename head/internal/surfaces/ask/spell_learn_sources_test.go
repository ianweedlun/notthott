package ask

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func TestTrainersTaughtByViewRendersZoneCoordsAndLayer(t *testing.T) {
	v := &askengine.ViewPayload{
		Kind: "trainers_taught_by",
		Rows: []map[string]any{
			{
				"npc_id": int64(3047), "name": "Archmage Shymm", "href": "/npcs/3047",
				"zone_name": "Orgrimmar", "zone_href": "/zones/1638",
				"coords_text":  "22.8%, 14.5%",
				"source_layer": "world:eglink", "source_build": "1.60.1.71542",
			},
		},
	}
	var buf bytes.Buffer
	if err := TrainersTaughtByView(v).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	doc, err := goquery.NewDocumentFromReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	th := doc.Find("th")
	if th.Length() != 2 || strings.TrimSpace(th.Eq(0).Text()) != "NPC" || strings.TrimSpace(th.Eq(1).Text()) != "Name" {
		t.Fatalf("headers changed: %d", th.Length())
	}
	row := doc.Find("tr[data-rows-view-row='1']")
	if row.Length() != 1 {
		t.Fatalf("rows = %d", row.Length())
	}
	if a := row.Find("a[href='/npcs/3047']"); a.Length() != 1 || strings.TrimSpace(a.Text()) != "[Archmage Shymm]" {
		t.Fatalf("npc link = %d %q", a.Length(), a.Text())
	}
	if a := row.Find("a[href='/zones/1638']"); a.Length() != 1 || strings.TrimSpace(a.Text()) != "[Orgrimmar]" {
		t.Fatalf("zone link = %d %q", a.Length(), a.Text())
	}
	txt := row.Text()
	for _, want := range []string{"22.8%, 14.5%", "world:eglink · build 1.60.1.71542"} {
		if !strings.Contains(txt, want) {
			t.Errorf("row missing %q: %q", want, txt)
		}
	}
}

func TestLearnedFromItemLinksAndDisplayLabel(t *testing.T) {
	links := learnedFromItemLinks([]any{
		map[string]any{"item_id": float64(3090), "name": "Tome of Frostbolt", "href": "/items/3090"},
	})
	if len(links) != 1 || links[0].Href != "/items/3090" || links[0].Name != "Tome of Frostbolt" {
		t.Fatalf("links = %#v", links)
	}
	if got := linkGroupDisplayLabel("learned_from_items"); got != "Learned from (client item source)" {
		t.Fatalf("label = %q", got)
	}
}
