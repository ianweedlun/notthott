package gatekit_test

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestTravelMapEKFramingLiveGate verifies on a live read-only preview that the
// Eastern Kingdoms network is framed from route-connected nodes and waypoints
// rather than 0-route outliers, with explicit off-bounds/inset provenance and
// inline hub labels. Skips cleanly without a DSN or when taxi_node #3 is unheld.
func TestTravelMapEKFramingLiveGate(t *testing.T) {
	if gatekit.LiveDSN() == "" {
		t.Skip("live DSN not set; skipping travel map framing gate")
	}
	pool := gatekit.ReadOnlyPool(t)
	var hasNode3, ekSQLNodes int
	if err := pool.QueryRow(t.Context(),
		`SELECT count(*) FROM public.v_field_provenance WHERE kind = 'taxi_node' AND entity_id = '3'`,
	).Scan(&hasNode3); err != nil {
		t.Fatalf("check taxi_node 3: %v", err)
	}
	if hasNode3 == 0 {
		t.Skip("taxi_node #3 not held in configured DSN")
	}
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM (
		SELECT DISTINCT entity_id FROM public.v_field_provenance
		WHERE kind = 'taxi_node' AND property = 'continent_id' AND value_json::text = '0'
	) s`).Scan(&ekSQLNodes); err != nil {
		t.Fatalf("count EK taxi nodes: %v", err)
	}

	base := gatekit.StartServer(t)
	status, body := gatekit.RawGet(t, base, "/travel/map")
	if status != http.StatusOK {
		t.Fatalf("GET /travel/map status = %d, want 200", status)
	}
	doc := semtest.ParseHTML(t, body)
	panel := doc.Find(`section.taxi-map-panel[data-map-id="0"]`)
	if panel.Length() != 1 {
		t.Fatalf("EK panel count = %d, want 1", panel.Length())
	}
	svg := panel.Find("svg.taxi-map-svg").First()
	fields := strings.Fields(svg.AttrOr("viewBox", ""))
	if len(fields) != 4 {
		t.Fatalf("bad EK viewBox %q", svg.AttrOr("viewBox", ""))
	}
	vw, _ := strconv.ParseFloat(fields[2], 64)
	vh, _ := strconv.ParseFloat(fields[3], 64)

	// Degree of each circle from drawn polylines on this panel.
	degree := map[string]int{}
	svg.Find("polyline").Each(func(_ int, pl *goquery.Selection) {
		degree[pl.AttrOr("data-from", "")]++
		degree[pl.AttrOr("data-to", "")]++
	})

	circles := svg.Find("circle[data-node-id]")
	if circles.Length() != ekSQLNodes {
		t.Errorf("EK circles = %d, SQL EK taxi_node count = %d (nodes must not be silently dropped)", circles.Length(), ekSQLNodes)
	}
	zeroRouteCount := 0
	minConnectedCX, maxConnectedCX := 1e9, -1e9
	circles.Each(func(_ int, c *goquery.Selection) {
		id := c.AttrOr("data-node-id", "")
		cx, errX := strconv.ParseFloat(c.AttrOr("cx", ""), 64)
		cy, errY := strconv.ParseFloat(c.AttrOr("cy", ""), 64)
		if errX != nil || errY != nil || cx < 0 || cx > vw || cy < 0 || cy > vh {
			t.Errorf("circle node %s outside viewBox: cx=%v cy=%v box=%v", id, cx, cy, fields)
		}
		if degree[id] == 0 {
			zeroRouteCount++
			return
		}
		if cx < minConnectedCX {
			minConnectedCX = cx
		}
		if cx > maxConnectedCX {
			maxConnectedCX = cx
		}
	})
	if zeroRouteCount == 0 {
		t.Fatalf("expected at least one zero-route node on live EK panel to exercise outlier bounds")
	}
	// Pre-fix: connected nodes are squished into cx ~640..898 (span ~258/1000).
	if spread := maxConnectedCX - minConnectedCX; spread < 0.70*vw {
		t.Errorf("route-connected EK circle horizontal spread = %.1f (%.1f%% of viewBox width), want >= 70%% — 0-route outliers still compress bounds", spread, 100*spread/vw)
	}

	c3 := svg.Find(`circle[data-node-id="3"]`).First()
	if c3.Length() != 1 {
		t.Fatalf("Programmer Isle circle count = %d, want 1", c3.Length())
	}
	if degree["3"] != 0 {
		t.Errorf("expected Programmer Isle #3 to have 0 drawn routes in this fixture, got degree %d", degree["3"])
	}
	if c3.AttrOr("data-off-bounds", "") != "true" {
		t.Errorf("Programmer Isle #3 must be marked data-off-bounds=true (inset outside linear bounds)")
	}
	if href := c3.Parent().AttrOr("href", ""); href != "/travel/nodes/3" {
		t.Errorf("node 3 SVG link href = %q, want /travel/nodes/3", href)
	}
	offBoundsCount := svg.Find(`circle[data-off-bounds="true"]`).Length()
	if offBoundsCount != 1 {
		t.Errorf("off-bounds inset circle count = %d, want 1 (Programmer Isle)", offBoundsCount)
	}

	// Node 3 stays reachable over HTTP.
	if st, _ := gatekit.RawGet(t, base, "/travel/nodes/3"); st != http.StatusOK {
		t.Errorf("GET /travel/nodes/3 status = %d, want 200", st)
	}

	// Inline spot labels let players orient without blind-hovering.
	texts := svg.Find("text")
	if texts.Length() < 5 {
		t.Errorf("EK inline <text> labels = %d, want >= 5", texts.Length())
	}
	sawStormwindLabel := false
	texts.Each(func(_ int, tx *goquery.Selection) {
		if strings.Contains(tx.Text(), "Stormwind") {
			sawStormwindLabel = true
		}
	})
	if !sawStormwindLabel {
		t.Errorf("EK SVG has no inline Stormwind label")
	}

	// North-up linear order still holds for connected Stormwind and Sentinel Hill.
	cyOf := func(id string) float64 {
		v, _ := strconv.ParseFloat(svg.Find(fmt.Sprintf(`circle[data-node-id="%s"]`, id)).AttrOr("cy", ""), 64)
		return v
	}
	if !(cyOf("2") < cyOf("4")) {
		t.Errorf("Stormwind cy %.2f should be north of (above) Sentinel Hill cy %.2f", cyOf("2"), cyOf("4"))
	}

	// Explicit provenance disclosure with exact counts, and linear bounds not set by node 3.
	note := panel.Find(".taxi-map-bounds-note").Text()
	if panel.Find(".taxi-map-bounds-note").Length() != 1 {
		t.Errorf("expected exactly 1 .taxi-map-bounds-note element, got %d", panel.Find(".taxi-map-bounds-note").Length())
	}
	for _, want := range []string{strconv.Itoa(zeroRouteCount) + " zero-route", fmt.Sprintf("%d node(s) outside", offBoundsCount), "inset", "not to scale"} {
		if !strings.Contains(note, want) {
			t.Errorf("bounds note missing %q: %q", want, note)
		}
	}
	coordLine := panel.Find("p.tabular-nums").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.Contains(s.Text(), "Linear map coords:")
	}).Text()
	if coordLine == "" || strings.Contains(coordLine, "16391.8") {
		t.Errorf("linear world coordinate line still includes Programmer Isle bounds or missing: %q", coordLine)
	}
}
