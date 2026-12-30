package ask

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func mapLocateFixtureVM() AskViewModel {
	return AskViewModel{
		HasResult: true,
		Query:     "Where is Jitters?",
		Main:      "Jitters — 1 pin(s) in Duskwood",
		Body:      "Npc 288 (Jitters) located in Duskwood. Coordinates are map coordinates (x, y), not yards.",
		Resp: askengine.Response{
			Status: "answered", Intent: "map_locate", Build: "1.60.1.71619",
			Provenance: []string{"world:questie (1.60.1.69893)"},
			Entity:     &askengine.Entity{Kind: "npc", ID: 288, Name: "Jitters", Href: "/npcs/288"},
			View: &askengine.ViewPayload{
				Kind: "map", Mode: "locate", Alt: "Jitters: 1 pin in Duskwood (UiMap 1431).",
				Zone:  &askengine.ViewZone{ID: 10, Name: "Duskwood", UIMapID: i64p(1431)},
				Focus: &askengine.ViewMapFocus{Entity: askengine.ViewEntityRef{Kind: "npc", ID: 288}, Label: "Jitters"},
				Layers: []askengine.ViewMapLayer{{
					ID: "pins", Kind: "pins", Label: "Jitters",
					Entity: askengine.ViewEntityRef{Kind: "npc", ID: 288}, Roles: []string{"npc"},
					Precision: "approx", Provenance: "world:questie", Shown: 1, Total: 1,
					Points: []askengine.ViewMapPoint{{X: 18.38, Y: 56.37, Precision: "approx", Source: "world:questie"}},
				}},
				Rows: []map[string]any{{
					"label": "Jitters", "kind": "npc", "id": int64(288),
					"x": 18.38, "y": 56.37, "precision": "approx", "source": "world:questie",
				}},
			},
		},
	}
}

func TestMapLocateViewTypedConversionCleanOutsideDetails(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)
	writeSidecarPNG(t, dir, "1431.png", 400, 200)

	vm := mapLocateFixtureVM()
	vm.ViewHTML = "<script>raw-map-sentinel-xyz</script>"
	finalizeAskPresentation(&vm)
	if !convertedPresentation(vm) {
		t.Fatalf("expected convertedPresentation == true for map view")
	}
	if rawViewAllowed(vm) {
		t.Fatalf("expected rawViewAllowed == false for map view")
	}
	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	if strings.Contains(raw, "raw-map-sentinel-xyz") {
		t.Fatalf("legacy ViewHTML leaked into typed map view")
	}
	if fullDoc.Find(`[data-rows-view="map"]`).Length() != 1 {
		t.Fatalf("expected typed map view root")
	}
	vis := visDoc.Text()
	for _, want := range []string{"Location of", "[Jitters]", "in", "[Duskwood]", "18.4, 56.4"} {
		if !strings.Contains(vis, want) {
			t.Errorf("visible map text missing %q: %q", want, vis)
		}
	}
	for _, bad := range []string{"world:", "annot:", "oracle:", "ui_map", "UiMap", "1.60.", "%", "Coordinates are zone percent", "Npc 288"} {
		if strings.Contains(vis, bad) {
			t.Errorf("visible map text leaked technical token %q: %q", bad, vis)
		}
	}
	det := fullDoc.Find("details").Text()
	for _, want := range []string{"world:questie", "UiMap 1431", "1.60.1.71619", "Client sidecar map art"} {
		if !strings.Contains(det, want) {
			t.Errorf("map provenance drawer missing %q: %q", want, det)
		}
	}
}

func TestMapLocateViewArtPinsViewBoxMatchLegacyRenderMapView(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)
	writeSidecarPNG(t, dir, "1431.png", 1002, 668)

	v := mapLocateFixtureVM().Resp.View
	legacy := renderMapView(v)
	typed := renderComponentHTML(context.Background(), MapLocateView(v))
	ldoc, err := goquery.NewDocumentFromReader(strings.NewReader(legacy))
	if err != nil {
		t.Fatal(err)
	}
	tdoc, err := goquery.NewDocumentFromReader(strings.NewReader(typed))
	if err != nil {
		t.Fatal(err)
	}
	// <img src> sequence identical.
	lSrc := []string{}
	ldoc.Find("img").Each(func(_ int, s *goquery.Selection) { lSrc = append(lSrc, s.AttrOr("src", "")) })
	tSrc := []string{}
	tdoc.Find("img").Each(func(_ int, s *goquery.Selection) { tSrc = append(tSrc, s.AttrOr("src", "")) })
	if strings.Join(lSrc, ",") != strings.Join(tSrc, ",") {
		t.Errorf("img src sequence changed: legacy=%v typed=%v", lSrc, tSrc)
	}
	if lSrc[0] != "/map-art/1431.png" {
		t.Errorf("img src = %q", lSrc[0])
	}
	// viewBox identical.
	lVB := ldoc.Find("svg.locate-svg").AttrOr("viewBox", "")
	tVB := tdoc.Find("svg.locate-svg").AttrOr("viewBox", "")
	if lVB == "" || lVB != tVB {
		t.Errorf("viewBox changed: legacy=%q typed=%q", lVB, tVB)
	}
	// Pin element count and attributes/positions identical.
	pinAttrs := func(doc *goquery.Document) []string {
		var out []string
		doc.Find(".locate-pin").Each(func(_ int, g *goquery.Selection) {
			out = append(out, "group:"+g.Get(0).Data+"|"+g.AttrOr("href", ""))
			g.Find("circle").Each(func(_ int, c *goquery.Selection) {
				out = append(out, "circle|cx="+c.AttrOr("cx", "")+"|cy="+c.AttrOr("cy", "")+"|r="+c.AttrOr("r", "")+"|fill="+c.AttrOr("fill", ""))
			})
			g.Find("polygon").Each(func(_ int, c *goquery.Selection) {
				out = append(out, "polygon|points="+c.AttrOr("points", "")+"|fill="+c.AttrOr("fill", ""))
			})
		})
		return out
	}
	la := pinAttrs(ldoc)
	ta := pinAttrs(tdoc)
	if len(la) == 0 || strings.Join(la, "\n") != strings.Join(ta, "\n") {
		t.Errorf("pin count/positions changed:\nlegacy=%v\ntyped=%v", la, ta)
	}
	// The circle attr values match the prod measurement exactly.
	if !regexp.MustCompile(`cx=184\.17\|cy=376\.55\|r=20\.04`).MatchString(strings.Join(ta, " ")) {
		t.Errorf("expected prod pin position 184.17, 376.55 r 20.04: %v", ta)
	}
}
