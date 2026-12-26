package oracle2

import (
	"testing"
)

func TestSelectZoneRarePins(t *testing.T) {
	const servedBuild = "1.60.1.71619"
	const areaElwynn = int64(12)
	const uimapElwynn = int64(1429)

	t.Run("filters positive-only build-matched and picks first valid point on target map sorted by NPCID", func(t *testing.T) {
		rows := []ZoneRareRawRow{
			{
				NPCID:      100,
				Name:       "Gruff Swiftbite",
				RareValue:  "listed",
				RareBuild:  servedBuild,
				PointsJSON: `[{"x":120.5,"y":50.0,"map":12},{"x":40.0,"y":50.0,"map":40},{"x":25.25,"y":75.50,"map":12},{"x":30.0,"y":80.0,"map":12}]`,
			},
			{
				NPCID:      61,
				Name:       "Thuros Lightfingers",
				RareValue:  "listed",
				RareBuild:  servedBuild,
				PointsJSON: `[{"x":25.39,"y":89.75,"map":12},{"x":26.00,"y":90.00,"map":12}]`,
			},
			{
				NPCID:     79,
				Name:      "Narg the Taskmaster",
				RareValue: "listed",
				RareBuild: servedBuild,
				// Double-encoded JSON string of array
				PointsJSON: `"[{\"x\": 51.1, \"y\": 42.2, \"map\": 12}]"`,
			},
			{
				NPCID:      272,
				Name:       "Not Listed NPC",
				RareValue:  "not_listed",
				RareBuild:  servedBuild,
				PointsJSON: `[{"x":10.0,"y":10.0,"map":12}]`,
			},
			{
				NPCID:      300,
				Name:       "Mismatched Build NPC",
				RareValue:  "listed",
				RareBuild:  "1.60.1.71346",
				PointsJSON: `[{"x":15.0,"y":15.0,"map":12}]`,
			},
			{
				NPCID:      301,
				Name:       "Empty Build NPC",
				RareValue:  "listed",
				RareBuild:  "",
				PointsJSON: `[{"x":16.0,"y":16.0,"map":12}]`,
			},
			{
				NPCID:      302,
				Name:       "Other Zone Only",
				RareValue:  "listed",
				RareBuild:  servedBuild,
				PointsJSON: `[{"x":55.0,"y":55.0,"map":40}]`,
			},
		}

		got := selectZoneRarePins(rows, areaElwynn, uimapElwynn, servedBuild)
		if len(got) != 3 {
			t.Fatalf("len(got) = %d, want 3; got=%+v", len(got), got)
		}

		// Sorted ascending by NPCID: 61, 79, 100
		if got[0].NPCID != 61 || got[0].XPct != 25.39 || got[0].YPct != 89.75 {
			t.Errorf("got[0] = %+v, want NPCID 61 at (25.39, 89.75)", got[0])
		}
		if got[0].AreaID != areaElwynn || got[0].UIMapID != uimapElwynn {
			t.Errorf("got[0] IDs = (%d, %d), want (%d, %d)", got[0].AreaID, got[0].UIMapID, areaElwynn, uimapElwynn)
		}
		if got[1].NPCID != 79 || got[1].XPct != 51.1 || got[1].YPct != 42.2 {
			t.Errorf("got[1] = %+v, want NPCID 79 (double-encoded) at (51.1, 42.2)", got[1])
		}
		if got[2].NPCID != 100 || got[2].XPct != 25.25 || got[2].YPct != 75.50 {
			t.Errorf("got[2] = %+v, want NPCID 100 (skipping out-of-range and wrong map, picking first valid) at (25.25, 75.50)", got[2])
		}
	})

	t.Run("returns non-nil empty slice when no matches", func(t *testing.T) {
		got := selectZoneRarePins([]ZoneRareRawRow{
			{
				NPCID:      272,
				Name:       "Not Listed",
				RareValue:  "not_listed",
				RareBuild:  servedBuild,
				PointsJSON: `[{"x":10.0,"y":10.0,"map":12}]`,
			},
		}, areaElwynn, uimapElwynn, servedBuild)
		if got == nil {
			t.Fatal("got nil slice, want non-nil empty slice")
		}
		if len(got) != 0 {
			t.Fatalf("len(got) = %d, want 0", len(got))
		}
	})
}
