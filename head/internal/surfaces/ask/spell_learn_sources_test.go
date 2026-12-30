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
	if th.Length() != 3 || strings.TrimSpace(th.Eq(0).Text()) != "NPC" || strings.TrimSpace(th.Eq(1).Text()) != "Name" || strings.TrimSpace(th.Eq(2).Text()) != "Location" {
		t.Fatalf("headers changed: %d %q %q %q", th.Length(), strings.TrimSpace(th.Eq(0).Text()), strings.TrimSpace(th.Eq(1).Text()), strings.TrimSpace(th.Eq(2).Text()))
	}
	row := doc.Find("tr[data-rows-view-row='1']")
	if row.Length() != 1 {
		t.Fatalf("rows = %d", row.Length())
	}
	// Compact single-line layout: id, name, location are three separate cells
	// and the location cell carries no nested block element that would stack
	// zone/coords onto a second line.
	tds := row.Find("td")
	if tds.Length() != 3 {
		t.Fatalf("trainer row cells = %d, want 3 (NPC, Name, Location)", tds.Length())
	}
	if n := row.Find("td div").Length(); n != 0 {
		t.Errorf("trainer row cell contains a block <div> (%d); location must stay inline in its own column", n)
	}
	if tds.Eq(0).Text() == "" || !strings.Contains(tds.Eq(0).Text(), "3047") {
		t.Errorf("npc id cell = %q, want muted #3047", tds.Eq(0).Text())
	}
	if loc := tds.Eq(2).Text(); !strings.Contains(loc, "[Orgrimmar]") || !strings.Contains(loc, "22.8%, 14.5%") {
		t.Errorf("location cell = %q, want zone link + coords on one line", loc)
	}
	if a := row.Find("a[href='/npcs/3047']"); a.Length() != 1 || strings.TrimSpace(a.Text()) != "[Archmage Shymm]" {
		t.Fatalf("npc link = %d %q", a.Length(), a.Text())
	}
	if a := row.Find("a[href='/zones/1638']"); a.Length() != 1 || strings.TrimSpace(a.Text()) != "[Orgrimmar]" {
		t.Fatalf("zone link = %d %q", a.Length(), a.Text())
	}
	txt := row.Text()
	if !strings.Contains(txt, "22.8%, 14.5%") {
		t.Errorf("row missing coords: %q", txt)
	}
	// Per-row provenance moved off the table row into the answer's
	// "Where this came from" drawer (equal-or-stricter: row must stay clean).
	for _, forbidden := range []string{"world:eglink", "1.60.1.71542", "annot:", "per_npc_recorded"} {
		if strings.Contains(txt, forbidden) {
			t.Errorf("row still carries per-row provenance %q: %q", forbidden, txt)
		}
	}
	vm := AskViewModel{
		HasResult: true,
		Main:      "1 recorded trainer teaches Divine Shield",
		Body:      "1 recorded trainer row; row provenance moved into the drawer.",
		Resp: askengine.Response{
			Status:     "answered",
			Intent:     "trainers.taught_by",
			Build:      "1.60.1.71619",
			Provenance: []string{"world:eglink (1.60.1.71542)", "annot:foreverfraddons (1.60.1.71542)"},
			View:       v,
		},
	}
	finalizeAskPresentation(&vm)
	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	if strings.Contains(visDoc.Text(), "world:eglink · build 1.60.1.71542") {
		t.Errorf("provenance leaked outside details: %q", visDoc.Text())
	}
	if !strings.Contains(fullDoc.Find("details").Text(), "world:eglink · build 1.60.1.71542") {
		t.Errorf("Where this came from details missing row layer/build provenance: %q", raw)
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
