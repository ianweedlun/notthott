package dungeons

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// TestPinStyleClampsInsideImageEdge pins the amy REFUSE regression: a 12px
// centered pin (translate(-50%,-50%), border-box via app.css) at raw
// u_pct/v_pct near 0/100 protruded past the <img> box at mobile widths.
// left/top must be clamped so the pin center is at least 10px (6px half
// width + 4px buffer) from every edge of the wrapper (which coincides with
// the img box), for extreme values including exact 0 and 100.
func TestPinStyleClampsInsideImageEdge(t *testing.T) {
	cases := []struct {
		u, v float64
		want string
	}{
		{0, 100, "left:clamp(10px,0.00%,calc(100% - 10px));top:clamp(10px,100.00%,calc(100% - 10px))"},
		{100, 0, "left:clamp(10px,100.00%,calc(100% - 10px));top:clamp(10px,0.00%,calc(100% - 10px))"},
		{99.88, 1, "left:clamp(10px,99.88%,calc(100% - 10px));top:clamp(10px,1.00%,calc(100% - 10px))"},
		{0.5, 99.5, "left:clamp(10px,0.50%,calc(100% - 10px));top:clamp(10px,99.50%,calc(100% - 10px))"},
		{50, 50, "left:clamp(10px,50.00%,calc(100% - 10px));top:clamp(10px,50.00%,calc(100% - 10px))"},
	}
	for _, tc := range cases {
		got := pinStyle(tc.u, tc.v)
		if !strings.Contains(got, tc.want) {
			t.Errorf("pinStyle(%v,%v) = %q, want substring %q", tc.u, tc.v, got, tc.want)
		}
		if !strings.Contains(got, "transform:translate(-50%,-50%)") || !strings.Contains(got, "width:12px;height:12px") {
			t.Errorf("pinStyle(%v,%v) lost centering/size: %q", tc.u, tc.v, got)
		}
	}
}

// TestDungeonFloorPanelExtremeEdgePinsUseClamp renders a real detail page
// whose pins sit at exact corners/edges and asserts every rendered pin
// style uses clamp(.
func TestDungeonFloorPanelExtremeEdgePinsUseClamp(t *testing.T) {
	setupFloorArt(t, "d36_f1.png", "d36_f2.png")
	spawns := []InteriorSpawn{
		{NPCID: 7001, Points: []InteriorPoint{{MapID: 36, AreaID: 1581, FloorIndex: 1, UPct: 0, VPct: 0}}},
		{NPCID: 7002, Points: []InteriorPoint{{MapID: 36, AreaID: 1581, FloorIndex: 1, UPct: 100, VPct: 100}}},
		{NPCID: 7003, Points: []InteriorPoint{{MapID: 36, AreaID: 1581, FloorIndex: 1, UPct: 98.95, VPct: 99.88}}},
		{NPCID: 7004, Points: []InteriorPoint{{MapID: 36, AreaID: 1581, FloorIndex: 1, UPct: 0.5, VPct: 1}}},
	}
	q := &floorStubQuerier{
		stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: deadminesRec()},
		floors:      deadminesFloors(),
		spawns:      spawns,
		names:       map[int64]string{7001: "CornerA", 7002: "CornerB", 7003: "EdgeC", 7004: "EdgeD"},
	}
	code, body := floorDetailReq(t, "/dungeons/36?floor=1", q)
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	for _, npcID := range []string{"7001", "7002", "7003", "7004"} {
		style := pinAnchorStyle(t, body, npcID)
		if !strings.Contains(style, "left:clamp(") || !strings.Contains(style, "top:clamp(") {
			t.Errorf("pin %s style lacks clamp(): %q", npcID, style)
		}
	}
	if want := "left:clamp(10px,0.00%,calc(100% - 10px));top:clamp(10px,0.00%,calc(100% - 10px))"; !strings.Contains(body, want) {
		t.Errorf("corner pin 7001 clamp style missing, want %q", want)
	}
	if want := "left:clamp(10px,98.95%,calc(100% - 10px));top:clamp(10px,99.88%,calc(100% - 10px))"; !strings.Contains(body, want) {
		t.Errorf("real-edge pin 7003 clamp style missing, want %q", want)
	}
}

func pinAnchorStyle(t *testing.T, body, npcID string) string {
	t.Helper()
	marker := `data-npc-id="` + npcID + `"`
	i := strings.Index(body, marker)
	if i < 0 {
		t.Fatalf("pin %s not rendered", npcID)
	}
	rest := body[i:]
	j := strings.Index(rest, `style="`)
	if j < 0 {
		t.Fatalf("pin %s has no style attribute", npcID)
	}
	rest = rest[j+len(`style="`):]
	k := strings.Index(rest, `"`)
	if k < 0 {
		t.Fatalf("pin %s style unterminated", npcID)
	}
	return rest[:k]
}
