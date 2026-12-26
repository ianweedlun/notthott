package askengine

import (
	"strings"
	"testing"
)

func TestGroupZonePercentSpawnsLayerSeparationHermetic(t *testing.T) {
	uDunMorogh, uDuskwood := int64(1426), int64(1431)
	byArea := map[int64]*zoneGeom{
		1:  {Zone: ViewZone{ID: 1, Name: "Dun Morogh", UIMapID: &uDunMorogh}},
		10: {Zone: ViewZone{ID: 10, Name: "Duskwood", UIMapID: &uDuskwood}},
	}
	lookedUp := map[int64]int{}
	pts := []spawnPoint{
		{Map: 1, X: 2153, Y: -4657, Layer: "world:polestar"}, // Kalimdor yards; map 1 != Dun Morogh
		{Map: 10, X: -1, Y: -1, Layer: "world:questie"},      // sentinel
		{Map: 10, X: 140, Y: 50, Layer: "world:questie"},     // out of 0..100 range
		{Map: 10, X: 18.38, Y: 56.37, Layer: "world:questie"},
	}
	groups, st := groupZonePercentSpawns(pts, func(id int64) *zoneGeom {
		lookedUp[id]++
		return byArea[id]
	})
	if lookedUp[1] != 0 {
		t.Fatalf("Polestar continent Map ID 1 must never be looked up as AreaTable zone id (lookups=%v)", lookedUp)
	}
	if st.WithheldYards != 1 || st.WithheldSentinel != 2 {
		t.Fatalf("stats: got %+v want WithheldYards=1 WithheldSentinel=2", st)
	}
	if len(groups) != 1 || groups[0].UIMap != uDuskwood || len(groups[0].Points) != 1 {
		t.Fatalf("groups: got %+v", groups)
	}
	pt := groups[0].Points[0]
	if pt.X != 18.38 || pt.Y != 56.37 || pt.Layer != "world:questie" {
		t.Fatalf("kept point wrong: %+v", pt)
	}
	note := spawnWithheldNote(st)
	if !strings.Contains(note, "1 world-yard source points withheld from map projection") {
		t.Fatalf("withheld note must state count explicitly: %q", note)
	}
}

func TestBuildNPCPinLayerMixedSourceAttributionHermetic(t *testing.T) {
	// Mixed source points passed through the pin-layer builder keep per-point
	// DB layer labels on ViewMapPoint.Source, row["source"] and layer.Provenance.
	layer, rows := buildNPCPinLayer("Mixed NPC", 42, []spawnPt{
		{Zone: 10, X: 18.38, Y: 56.37, Layer: "world:questie"},
		{Zone: 10, X: 22.1, Y: 60.2, Layer: "world:other-projected"},
	})
	if len(layer.Points) != 2 || len(rows) != 2 {
		t.Fatalf("expected 2 points, got %+v", layer)
	}
	if layer.Points[0].Source != "world:questie" || rows[0]["source"] != "world:questie" {
		t.Fatalf("point 0 source mismatch: %+v %v", layer.Points[0], rows[0])
	}
	if layer.Points[1].Source != "world:other-projected" || rows[1]["source"] != "world:other-projected" {
		t.Fatalf("point 1 source mismatch (hardcoded questie?): %+v %v", layer.Points[1], rows[1])
	}
	if !strings.Contains(layer.Provenance, "world:questie") || !strings.Contains(layer.Provenance, "world:other-projected") {
		t.Fatalf("layer provenance must list actual point layers: %q", layer.Provenance)
	}
}
