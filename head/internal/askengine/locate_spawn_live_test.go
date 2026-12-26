package askengine

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestLocateLivePinsRejectYardAndSentinelPoints exercises buildLocateNPCView
// (present both pre- and post-fix) against the live statement DB. Set
// NOTTHOTT_DSN to run; skipped on hermetic CI runners without PG.
func TestLocateLivePinsRejectYardAndSentinelPoints(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live locate pin regression test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	// NPC 359 Riding Wolf (Winter): only world:polestar [{map:1,x:2153,y:-4657}]
	// where map=1 is Kalimdor continent Map ID, NOT AreaTable Dun Morogh (10/1426).
	r359 := buildLocateNPCView(ctx, pool, 359, "Riding Wolf (Winter)")
	for _, lay := range layersOf(r359) {
		for _, p := range lay.Points {
			if p.X == 2153 || p.Y == -4657 {
				t.Fatalf("NPC 359 raw Polestar world yards plotted as zone %% pin: %+v", p)
			}
			if p.X < 0 || p.X > 100 || p.Y < 0 || p.Y > 100 {
				t.Fatalf("NPC 359 pin outside 0..100%%: %+v", p)
			}
		}
	}
	if r359.View != nil && r359.View.Zone != nil && r359.View.Zone.UIMapID != nil && *r359.View.Zone.UIMapID == 1426 {
		t.Fatalf("NPC 359 must never plot on Dun Morogh UiMap 1426: %+v", r359.View.Zone)
	}
	_, body := Headline(*r359)
	if !strings.Contains(body, "world-yard source points withheld from map projection") {
		t.Fatalf("NPC 359 missing honest withheld world-yard note: %q", body)
	}
	provStr := strings.Join(r359.Provenance, " ")
	if !strings.Contains(provStr, "world:polestar") {
		t.Fatalf("NPC 359 provenance must name real world:polestar layer, got %q", provStr)
	}

	// NPC 15001 has ONLY a (-1,-1) tuple on area 3358 (UiMap 1461): pre-fix drew
	// a literal (-1,-1) pin counted as 1 pin(s); post-fix plots/counts none.
	rSent := buildLocateNPCView(ctx, pool, 15001, "PvP A-Mid Credit Marker")
	for _, lay := range layersOf(rSent) {
		if lay.Total != 0 || lay.Shown != 0 || len(lay.Points) != 0 {
			t.Fatalf("sentinel-only NPC 15001 pin counts must be 0: total=%d shown=%d", lay.Total, lay.Shown)
		}
	}

	// Jitters 288 has world:questie zone-% point (18.38, 56.37) on area 10 -> 1431.
	rQ := buildLocateNPCView(ctx, pool, 288, "Jitters")
	if rQ.View == nil || rQ.View.Zone == nil || rQ.View.Zone.UIMapID == nil || *rQ.View.Zone.UIMapID != 1431 {
		t.Fatalf("Jitters must locate on Duskwood UiMap 1431: %+v", rQ.View)
	}
	for _, lay := range rQ.View.Layers {
		if lay.Provenance != "world:questie" {
			t.Fatalf("layer provenance must be world:questie, got %q", lay.Provenance)
		}
		for _, p := range lay.Points {
			if p.Source != "world:questie" {
				t.Fatalf("point source must be world:questie, got %q", p.Source)
			}
		}
	}
	for _, row := range rQ.View.Rows {
		if row["source"] != "world:questie" {
			t.Fatalf("row source must be world:questie, got %v", row["source"])
		}
	}
}

func layersOf(r *Response) []ViewMapLayer {
	if r == nil || r.View == nil {
		return nil
	}
	return r.View.Layers
}
