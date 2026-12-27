package ask

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func TestAreaViewTemplateConvertedAndRawBypassClosed(t *testing.T) {
	total := 35
	view := &askengine.ViewPayload{
		Kind:       "area",
		TotalMatch: &total,
		Zone:       &askengine.ViewZone{ID: 40, Name: "Westfall"},
		ZoneCandidates: []askengine.ViewZone{
			{ID: 40, Name: "Westfall"},
		},
		Suggestions: []askengine.ViewAreaSuggestion{
			{ZoneID: 12, Name: "Elwynn Forest", CountInBand: 14},
		},
		Rows: []map[string]any{
			{
				"id":         int64(184),
				"title":      "Furlbrow's Deed",
				"level":      int64(9),
				"provenance": map[string]any{"source": "world:questie", "target_build": "1.60.1.69893"},
			},
			{
				"id":         int64(16),
				"title":      "Give Gerard a Drink",
				"level":      int64(1),
				"giver":      map[string]any{"id": int64(255), "name": "Gerard Tiller"},
				"provenance": map[string]any{"source": "world:questie", "target_build": "1.60.1.69893"},
			},
		},
	}
	vm := AskViewModel{
		HasResult: true,
		Query:     "Show me quests in Westfall",
		Main:      "35 quests in Westfall",
		Resp: askengine.Response{
			Status:     "answered",
			Intent:     "area",
			Build:      "1.60.1.71619",
			Provenance: []string{"world:questie"},
			View:       view,
		},
		ViewHTML: "<script>raw-area-sentinel-xyz</script>",
	}

	if !convertedPresentation(vm) {
		t.Fatalf("expected convertedPresentation(vm) == true for area")
	}
	if rawViewAllowed(vm) {
		t.Fatalf("expected rawViewAllowed(vm) == false for area")
	}

	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	if strings.Contains(raw, "raw-area-sentinel-xyz") {
		t.Fatalf("ViewHTML sentinel leaked into converted area AskResult")
	}
	if fullDoc.Find(`[data-area-view="templ"]`).Length() != 1 {
		t.Fatalf("expected exactly 1 [data-area-view='templ'] root, got %d", fullDoc.Find(`[data-area-view="templ"]`).Length())
	}
	if fullDoc.Find(`.area-view`).Length() != 1 {
		t.Fatalf("expected .area-view root class")
	}
	if fullDoc.Find(`.area-sugg`).Length() < 1 {
		t.Fatalf("expected .area-sugg elements for candidates/suggestions")
	}
	if strings.Contains(visDoc.Text(), "world:questie") {
		t.Fatalf("unexpected raw provenance chip string outside <details>: %s", visDoc.Text())
	}

	rows := visDoc.Find(`li[data-area-quest-row]`)
	if rows.Length() != len(view.Rows) {
		t.Fatalf("expected %d li[data-area-quest-row], got %d", len(view.Rows), rows.Length())
	}
	wantFirstHrefs := []string{"/quests/184", "/quests/16"}
	rows.Each(func(i int, s *goquery.Selection) {
		href, _ := s.Find("a").First().Attr("href")
		if href != wantFirstHrefs[i] {
			t.Errorf("row %d first <a> href = %q, want %q", i, href, wantFirstHrefs[i])
		}
	})
	if fullDoc.Find(`a[href="/npcs/255"]`).Length() != 1 {
		t.Errorf("expected giver link /npcs/255")
	}
	if fullDoc.Find(`a[href="/zones/40"]`).Length() < 1 {
		t.Errorf("expected zone link /zones/40")
	}

	// Heading order check: no <h3> before <h2>.
	seenH2 := false
	fullDoc.Find("h1, h2, h3").Each(func(_ int, s *goquery.Selection) {
		tag := goquery.NodeName(s)
		if tag == "h2" {
			seenH2 = true
		} else if tag == "h3" && !seenH2 {
			t.Errorf("heading level skip: <h3> %q appeared before any <h2>", s.Text())
		}
	})
	if !seenH2 {
		t.Errorf("expected at least one <h2> before <h3>")
	}
}

func TestAreaAnswerViewXSSEscapingAndNoTemplRaw(t *testing.T) {
	src, err := os.ReadFile("area_view.templ")
	if err != nil {
		t.Fatalf("read area_view.templ: %v", err)
	}
	if strings.Contains(string(src), "@templ.Raw") || strings.Contains(string(src), "templ.Raw") {
		t.Fatalf("area_view.templ must not contain templ.Raw")
	}

	view := &askengine.ViewPayload{
		Kind: "area",
		Zone: &askengine.ViewZone{ID: 40, Name: "Westfall"},
		Rows: []map[string]any{
			{
				"id":    int64(999),
				"title": "<script>alert(1)</script>",
				"giver": map[string]any{"id": int64(888), "name": "<img src=x onerror=alert(1)>"},
			},
		},
	}
	var buf strings.Builder
	if err := AreaAnswerView(view).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render AreaAnswerView: %v", err)
	}
	out := buf.String()
	if strings.Contains(out, "<script>alert(1)</script>") {
		t.Fatalf("raw <script> tag leaked into rendered HTML: %s", out)
	}
	if !strings.Contains(out, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("expected escaped script text in rendered HTML: %s", out)
	}
	if strings.Contains(out, "<img src=x") {
		t.Fatalf("raw <img> tag leaked into rendered HTML: %s", out)
	}
}

func TestAreaFallbackContractForUnconvertedKind(t *testing.T) {
	routeVM := AskViewModel{
		HasResult: true,
		Resp: askengine.Response{
			Status: "answered",
			Intent: "route",
			View:   &askengine.ViewPayload{Kind: "route"},
		},
		ViewHTML: "<div>legacy-route</div>",
	}
	if convertedPresentation(routeVM) {
		t.Fatalf("expected convertedPresentation == false for unconverted route view")
	}
	if !rawViewAllowed(routeVM) {
		t.Fatalf("expected rawViewAllowed == true for unconverted route view")
	}
}
