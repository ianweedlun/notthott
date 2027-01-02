package zones

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type zoneSpawnFakeProvider struct {
	calls []string
	npcs  []zoneSpawnPoint
	objs  []zoneSpawnPoint
	err   error
}

func (f *zoneSpawnFakeProvider) QueryZoneSpawnPoints(_ context.Context, kind string, zoneID int64) ([]zoneSpawnPoint, error) {
	f.calls = append(f.calls, fmt.Sprintf("%s:%d", kind, zoneID))
	if f.err != nil {
		return nil, f.err
	}
	if kind == "object" {
		return f.objs, nil
	}
	return f.npcs, nil
}

func TestZoneSpawnSelectDedupeFilterAndCap(t *testing.T) {
	pts := []zoneSpawnPoint{
		{EntityID: "10", Name: "Beta", Map: 40, X: 30, Y: 20, Layer: "world:questie"},
		{EntityID: "10", Name: "Beta", Map: 40, X: 10, Y: 50, Layer: "world:questie"}, // smaller x wins
		{EntityID: "11", Name: "Alpha", Map: 40, X: 10, Y: 70, Layer: "world:questie"},
		{EntityID: "11", Name: "Alpha", Map: 40, X: 10, Y: 60, Layer: "world:questie"}, // equal x -> smaller y
		{EntityID: "12", Name: "Sentinel", Map: 40, X: -1, Y: -1},                      // sentinel excluded
		{EntityID: "13", Name: "OutHigh", Map: 40, X: 101, Y: 20},                      // >100 excluded
		{EntityID: "14", Name: "OutNegY", Map: 40, X: 20, Y: -0.5},                     // <0 excluded
		{EntityID: "15", Name: "OtherMap", Map: 39, X: 25, Y: 25},                      // wrong zone excluded
		{EntityID: "16", Name: "OtherMap41", Map: 41, X: 25, Y: 25},                    // wrong zone excluded
		{EntityID: "17", Name: "NaN", Map: 40, X: math.NaN(), Y: 20},                   // NaN excluded
		{EntityID: "18", Name: "", Map: 40, X: 55.123, Y: 44.567},                      // missing name fallback
	}
	got, total, totalPts := zoneSpawnSelect("npc", 40, pts, 80)
	if total != 3 || totalPts != 5 {
		t.Fatalf("totalDistinct=%d totalPoints=%d, want 3 distinct / 5 valid points", total, totalPts)
	}
	if len(got) != 3 {
		t.Fatalf("selected len = %d, want 3", len(got))
	}
	// Sorted by Name asc: Alpha (11), Beta (10), NPC #18.
	if got[0].ID != "11" || got[0].XPct != 10 || got[0].YPct != 60 {
		t.Errorf("first item = %+v, want entity 11 at (10,60)", got[0])
	}
	if got[1].ID != "10" || got[1].XPct != 10 || got[1].YPct != 50 {
		t.Errorf("second item = %+v, want entity 10 at (10,50)", got[1])
	}
	if got[2].Name != "NPC #18" || got[2].Href != "/npcs/18" {
		t.Errorf("fallback name item = %+v, want NPC #18 -> /npcs/18", got[2])
	}

	// Boundary 0 and 100 are valid; cap and numeric ID ordering hold.
	var many []zoneSpawnPoint
	for i := 1; i <= 100; i++ {
		many = append(many, zoneSpawnPoint{EntityID: strconv.Itoa(i), Name: "Mob", Map: 40, X: float64(i % 101), Y: 0, Layer: "world:questie"})
	}
	many = append(many, zoneSpawnPoint{EntityID: "500", Name: "Zero", Map: 40, X: 0, Y: 100})
	many = append(many, zoneSpawnPoint{EntityID: "1000", Name: "A mob", Map: 40, X: 100, Y: 0})
	capped, totC, _ := zoneSpawnSelect("npc", 40, many, 80)
	if totC != 102 || len(capped) != 80 {
		t.Fatalf("cap test totalDistinct=%d len=%d, want 102 and 80", totC, len(capped))
	}
	if capped[0].ID != "1000" || capped[0].XPct != 100 {
		t.Errorf("first capped = %+v, want ID 1000 at x=100 (Name asc first)", capped[0])
	}
	for _, it := range capped {
		if it.XPct < 0 || it.XPct > 100 || it.YPct < 0 || it.YPct > 100 {
			t.Errorf("out-of-range selected point: %+v", it)
		}
	}
}

func TestZoneSpawnModesAndCaptions(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", "npc"}, {"npc", "npc"}, {"object", "object"}, {"both", "both"}, {"none", "none"}, {"bogus", "npc"}, {"NPC", "npc"},
	} {
		if got := zoneSpawnParseMode(tc.in); got != tc.want {
			t.Errorf("zoneSpawnParseMode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if c := zoneSpawnMapCaption(zoneSpawnModeNone, "world:questie", 3, 0, 0, 0, 0, 0, 0); !strings.Contains(c, "spawn layers off") || !strings.Contains(c, "3 dungeon/vendor pins") {
		t.Errorf("none map caption = %q", c)
	}
	if p := zoneSpawnPinNote(zoneSpawnModeNPC, "world:questie", 40, 0, 0); !strings.Contains(p, "0 known NPC spawn records") || strings.Contains(p, "no spawn layer") || strings.Contains(p, "world:") {
		t.Errorf("empty NPC PinNote = %q", p)
	}
	for _, m := range []string{"npc", "object", "both", "none"} {
		p := zoneSpawnPinNote(m, "world:questie", 40, 121, 130)
		if strings.Contains(strings.ToLower(p), "no spawn layer") {
			t.Errorf("PinNote for %s still claims no spawn layer: %q", m, p)
		}
	}
}

func zoneSpawnRunDetail(t *testing.T, q Querier, prov zoneSpawnProvider, target string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	r := chi.NewRouter()
	r.Get("/zones/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	ctx := WithQuerier(req.Context(), q)
	if prov != nil {
		ctx = WithZoneSpawnProvider(ctx, prov)
	}
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec, rec.Body.String()
}

func TestZoneSpawnDetailHandlerLayers(t *testing.T) {
	q := setupWestfallArtFixture(t)
	prov := &zoneSpawnFakeProvider{
		npcs: []zoneSpawnPoint{
			{EntityID: "101", Name: "Defias Thug", Map: 40, X: 25.39, Y: 89.75, Layer: "world:questie"},
			{EntityID: "101", Name: "Defias Thug", Map: 40, X: 30.0, Y: 90.0, Layer: "world:questie"},
			{EntityID: "102", Name: "<script>alert(1)</script>", Map: 40, X: 41.5, Y: 52.25, Layer: "world:questie"},
			{EntityID: "103", Name: "Sentinel", Map: 40, X: -1, Y: -1},
			{EntityID: "104", Name: "WrongZone", Map: 41, X: 12.0, Y: 34.0},
		},
		objs: []zoneSpawnPoint{
			{EntityID: "201", Name: "Chest", Map: 40, X: 15.1, Y: 30.2, Layer: "world:questie"},
			{EntityID: "202", Name: "Ore Vein", Map: 40, X: 60.25, Y: 70.5, Layer: "world:questie"},
		},
	}

	t.Run("stub without provider stays hermetic with zero spawn pins", func(t *testing.T) {
		rec, body := zoneSpawnRunDetail(t, q, nil, "/zones/40")
		if rec.Code != 200 {
			t.Fatalf("status=%d", rec.Code)
		}
		doc := semtest.ParseHTML(t, body)
		if doc.Find("a.zone-spawn-pin").Length() != 0 {
			t.Error("stub without provider rendered spawn pins")
		}
		if doc.Find("a.zone-pin").Length() != 1 {
			t.Errorf("original a.zone-pin count = %d, want 1", doc.Find("a.zone-pin").Length())
		}
	})

	t.Run("default npc layer renders pins, form, parity table and escaped XSS", func(t *testing.T) {
		prov.calls = nil
		rec, body := zoneSpawnRunDetail(t, q, prov, "/zones/40")
		if rec.Code != 200 {
			t.Fatalf("status=%d body=%s", rec.Code, body[:min(300, len(body))])
		}
		if strings.Contains(body, "<script>alert") {
			t.Fatal("raw XSS script tag rendered unescaped")
		}
		doc := semtest.ParseHTML(t, body)
		sel := doc.Find(`form.bfilters select[name="map_layers"]`)
		if sel.Length() != 1 {
			t.Fatalf("map_layers select count = %d, want 1", sel.Length())
		}
		if opts := sel.Find("option"); opts.Length() != 4 {
			t.Errorf("map_layers options = %d, want 4", opts.Length())
		}
		if sel.Find("option[selected]").Length() != 1 {
			t.Errorf("selected option count = %d", sel.Find("option[selected]").Length())
		}

		links := doc.Find("g.zone-spawn-pins a.zone-spawn-pin")
		if links.Length() != 2 {
			t.Fatalf("a.zone-spawn-pin count = %d, want 2 valid NPCs", links.Length())
		}
		rows := doc.Find(`[data-section="zone-spawn-pins"] tbody tr`)
		if rows.Length() != links.Length() {
			t.Fatalf("tbody rows = %d, want == links %d", rows.Length(), links.Length())
		}
		vb := doc.Find("figure.zone-map svg").First()
		vbW, vbH := 0.0, 0.0
		vbAttr, _ := vb.Attr("viewBox")
		fmt.Sscanf(vbAttr, "%f %f %f %f", new(float64), new(float64), &vbW, &vbH)

		for i := 0; i < links.Length(); i++ {
			a := links.Eq(i)
			c := a.Find("circle").First()
			xp, _ := c.Attr("data-x-pct")
			yp, _ := c.Attr("data-y-pct")
			cells := rows.Eq(i).Find("td")
			if cells.Eq(2).Text() != xp || cells.Eq(3).Text() != yp {
				t.Errorf("row %d cells (%s,%s) != circle data-pct (%s,%s)", i, cells.Eq(2).Text(), cells.Eq(3).Text(), xp, yp)
			}
			cx, _ := strconv.ParseFloat(mustAttr(c, "cx"), 64)
			cy, _ := strconv.ParseFloat(mustAttr(c, "cy"), 64)
			xf, _ := strconv.ParseFloat(xp, 64)
			yf, _ := strconv.ParseFloat(yp, 64)
			if math.Abs(cx/vbW*100-xf) > 1 || math.Abs(cy/vbH*100-yf) > 1 {
				t.Errorf("circle cx/cy (%v,%v) not near data-pct (%v,%v)", cx, cy, xf, yf)
			}
		}
		// Deterministic representative for entity 101 is smallest x (25.39), not 30.0.
		if got, _ := doc.Find(`a.zone-spawn-pin[href="/npcs/101"] circle`).First().Attr("data-x-pct"); got != "25.39" {
			t.Errorf("entity 101 representative data-x-pct = %q, want 25.39 (smallest x)", got)
		}
		// Original dungeon pin stays first in DOM and unchanged.
		if href, _ := doc.Find("figure.zone-map svg a.zone-pin").First().Attr("href"); href != "/dungeons/36" {
			t.Errorf("first pin href = %q, want /dungeons/36", href)
		}
		if strings.Contains(body, "no spawn layer in the statement model") || strings.Contains(body, "no spawn layer is in the statement model") {
			t.Error("PinNote still claims no spawn layer")
		}
		if len(prov.calls) != 1 || prov.calls[0] != "npc:40" {
			t.Errorf("provider calls = %v, want only [npc:40] for default npc mode", prov.calls)
		}
	})

	t.Run("map_layers variants filter kinds and preserve base pins", func(t *testing.T) {
		_, noneBody := zoneSpawnRunDetail(t, q, prov, "/zones/40?map_layers=none")
		noneDoc := semtest.ParseHTML(t, noneBody)
		if noneDoc.Find("a.zone-spawn-pin").Length() != 0 {
			t.Error("map_layers=none rendered spawn pins")
		}
		if noneDoc.Find("a.zone-pin").Length() != 1 {
			t.Errorf("map_layers=none base a.zone-pin = %d, want 1", noneDoc.Find("a.zone-pin").Length())
		}
		if got := mustAttr(noneDoc.Find(`select[name="map_layers"] option[selected]`).First(), "value"); got != "none" {
			t.Errorf("map_layers=none selected option = %q, want none", got)
		}

		_, objBody := zoneSpawnRunDetail(t, q, prov, "/zones/40?map_layers=object")
		objDoc := semtest.ParseHTML(t, objBody)
		objLinks := objDoc.Find("a.zone-spawn-pin")
		if objLinks.Length() != 2 {
			t.Fatalf("object mode spawn pins = %d, want 2", objLinks.Length())
		}
		for i := 0; i < objLinks.Length(); i++ {
			if k, _ := objLinks.Eq(i).Attr("data-pin-kind"); k != "object" {
				t.Errorf("object pin data-pin-kind = %q", k)
			}
			h, _ := objLinks.Eq(i).Attr("href")
			if !strings.HasPrefix(h, "/objects/") {
				t.Errorf("object pin href = %q", h)
			}
		}

		_, bothBody := zoneSpawnRunDetail(t, q, prov, "/zones/40?map_layers=both")
		bothDoc := semtest.ParseHTML(t, bothBody)
		if bothDoc.Find(`a.zone-spawn-pin[data-pin-kind="npc"]`).Length() != 2 ||
			bothDoc.Find(`a.zone-spawn-pin[data-pin-kind="object"]`).Length() != 2 {
			t.Errorf("both mode pins npc=%d obj=%d, want 2/2",
				bothDoc.Find(`a.zone-spawn-pin[data-pin-kind="npc"]`).Length(),
				bothDoc.Find(`a.zone-spawn-pin[data-pin-kind="object"]`).Length())
		}
		if n := bothDoc.Find(`[data-section="zone-spawn-pins"] tbody tr`).Length(); n != 4 {
			t.Errorf("both mode table rows = %d, want 4", n)
		}

		_, bogusBody := zoneSpawnRunDetail(t, q, prov, "/zones/40?map_layers=bogus")
		bogusDoc := semtest.ParseHTML(t, bogusBody)
		if v, _ := bogusDoc.Find(`form.bfilters select[name="map_layers"] option[selected]`).First().Attr("value"); v != "npc" {
			t.Errorf("invalid map_layers selected option = %q, want npc", v)
		}
	})
}

func mustAttr(s interface{ Attr(string) (string, bool) }, name string) string {
	v, _ := s.Attr(name)
	return v
}
