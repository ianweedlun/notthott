package dungeons

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/jackc/pgx/v5"
)

type dungeonZoneFallbackQuerier struct {
	*stubQuerier
	zoneLookup func(uimapID int64) (int64, string, error)
}

func (q *dungeonZoneFallbackQuerier) ZoneByUIMap(_ context.Context, uimapID int64) (int64, string, error) {
	q.uimapCalls = append(q.uimapCalls, uimapID)
	if q.zoneLookup != nil {
		return q.zoneLookup(uimapID)
	}
	z := q.uimapZones[uimapID]
	return z.id, z.name, nil
}

func newDungeonZoneFallbackRec(id int64, name string) *oracle2.DungeonRecord {
	r := deadminesStubRec()
	r.ID = id
	r.Name = name
	r.ZoneID = nil
	r.ZoneName = ""
	r.Entrance = nil
	return r
}

func TestCleanDungeonZonesFallbackLinkNoEntrance(t *testing.T) {
	dir := t.TempDir()
	// Even when sidecar art exists for the dungeon_zones map, no entrance pin is invented.
	writeTestPNG(t, filepath.Join(dir, "1418.png"), 1002, 668)
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)

	r := newDungeonZoneFallbackRec(1418, "Dustwallow Den")
	r.DungeonZones = []int64{1418, 1419}
	q := &dungeonZoneFallbackQuerier{
		stubQuerier: &stubQuerier{
			meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 713466},
			rec:  r,
		},
		zoneLookup: func(uimapID int64) (int64, string, error) {
			if uimapID == 1418 {
				return 40, "Dustwallow Marsh", nil
			}
			return 0, "", nil
		},
	}

	rec := newDetailReq(t, "/dungeons/1418", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `href="/zones/40"`) {
		t.Errorf("raw HTML missing href=\"/zones/40\": %s", sectionText(t, body, "getting-there-heading"))
	}
	doc := semtest.ParseHTML(t, body)
	gtSec := doc.Find(`section[aria-labelledby="getting-there-heading"]`)
	zl := gtSec.Find(`a[href="/zones/40"]`)
	if zl.Length() != 1 || !strings.Contains(zl.Text(), "Dustwallow Marsh") {
		t.Errorf("derived zone anchor = count %d text %q, want 1 link containing Dustwallow Marsh", zl.Length(), zl.Text())
	}
	gt := sectionText(t, body, "getting-there-heading")
	if !strings.Contains(gt, "Zone: [Dustwallow Marsh]") {
		t.Errorf("Getting there line = %q, want Zone: [Dustwallow Marsh]", gt)
	}
	if strings.Contains(body, "No entrance or zone recorded") {
		t.Error("derived zone page rendered the no-entrance-or-zone fallback copy")
	}
	if gtSec.Find("details").Length() != 0 {
		t.Errorf("derived zone link should not render a UiMap/gap details drawer: %s", gt)
	}

	// VM assertions: non-none kind and no fake entrance coordinates / pin.
	evm := buildEntranceVM(r, 40, "Dustwallow Marsh")
	if evm.Kind == "none" || evm.Kind != "derived_zone" || !evm.HasLink {
		t.Errorf("buildEntranceVM kind = %q hasLink=%v, want derived_zone with link", evm.Kind, evm.HasLink)
	}
	if evm.PlainText != "" || evm.Suffix != "" {
		t.Errorf("derived zone VM invented coords/text: %+v", evm)
	}
	mvm := buildEntranceMapVM(r, dir)
	if mvm.HasCoords || mvm.HasArt || mvm.IsSchematic {
		t.Errorf("EntranceMapVM invented coordinates without rec.Entrance: %+v", mvm)
	}
	mapSec := doc.Find(`section[aria-labelledby="entrance-map-heading"]`)
	if mapSec.Find("circle").Length() != 0 || mapSec.Find("svg").Length() != 0 || mapSec.Find(`img[src^="/map-art/"]`).Length() != 0 {
		t.Error("entrance map section rendered a fake pin or image when Entrance is nil")
	}
	if !strings.Contains(mapSec.Text(), "No entrance coordinates recorded.") {
		t.Errorf("entrance map missing honest no-coordinates note: %s", mapSec.Text())
	}
	if len(q.uimapCalls) != 1 || q.uimapCalls[0] != 1418 {
		t.Errorf("ZoneByUIMap calls = %v, want first resolving uimap 1418 only", q.uimapCalls)
	}
}

func TestCleanDungeonZonesFallbackNoRowsNo500(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())

	noRowModes := []struct {
		name string
		miss func() (int64, string, error)
	}{
		{"zero_nil", func() (int64, string, error) { return 0, "", nil }},
		{"pgx_err_no_rows", func() (int64, string, error) { return 0, "", pgx.ErrNoRows }},
		{"wrapped_pgx_err_no_rows", func() (int64, string, error) {
			return 0, "", fmt.Errorf("query overworld zone: %w", pgx.ErrNoRows)
		}},
	}

	for _, mode := range noRowModes {
		t.Run("single_unmapped_"+mode.name, func(t *testing.T) {
			r := newDungeonZoneFallbackRec(4242, "Unmapped Depths")
			r.DungeonZones = []int64{999999}
			q := &dungeonZoneFallbackQuerier{
				stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: r},
				zoneLookup:  func(int64) (int64, string, error) { return mode.miss() },
			}
			rec := newDetailReq(t, "/dungeons/4242", q)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 (no 500 on missing zone mapping)", rec.Code)
			}
			doc := semtest.ParseHTML(t, rec.Body.String())
			if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Unmapped Depths" {
				t.Errorf("hero h1 = %q, want Unmapped Depths", got)
			}
			gtSec := doc.Find(`section[aria-labelledby="getting-there-heading"]`)
			if gtSec.Find(`a[href^="/zones/"]`).Length() != 0 {
				t.Errorf("unresolved DungeonZones rendered a derived zone link: %s", gtSec.Text())
			}
			if !strings.Contains(gtSec.Text(), "No entrance or zone recorded in this build.") {
				t.Errorf("clean fallback text missing: %s", gtSec.Text())
			}
		})
	}

	t.Run("multiple_dungeon_zones_tries_next_uimap", func(t *testing.T) {
		for _, mode := range noRowModes {
			t.Run(mode.name, func(t *testing.T) {
				r := newDungeonZoneFallbackRec(4243, "Twin Map Depths")
				r.DungeonZones = []int64{999999, 1419}
				q := &dungeonZoneFallbackQuerier{
					stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: r},
					zoneLookup: func(uimapID int64) (int64, string, error) {
						if uimapID == 999999 {
							return mode.miss()
						}
						if uimapID == 1419 {
							return 4, "Blasted Lands", nil
						}
						return 0, "", nil
					},
				}
				rec := newDetailReq(t, "/dungeons/4243", q)
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200", rec.Code)
				}
				doc := semtest.ParseHTML(t, rec.Body.String())
				zl := doc.Find(`section[aria-labelledby="getting-there-heading"] a[href="/zones/4"]`)
				if zl.Length() != 1 || !strings.Contains(zl.Text(), "Blasted Lands") {
					t.Errorf("later DungeonZones uimap link = count %d text %q, want [Blasted Lands]", zl.Length(), zl.Text())
				}
				if len(q.uimapCalls) != 2 || q.uimapCalls[0] != 999999 || q.uimapCalls[1] != 1419 {
					t.Errorf("ZoneByUIMap call sequence = %v, want [999999 1419]", q.uimapCalls)
				}
			})
		}
	})

	t.Run("entrance_uimap_err_no_rows_falls_back_to_dungeon_zones", func(t *testing.T) {
		r := newDungeonZoneFallbackRec(4244, "Entrance Err Depths")
		r.Entrance = &oracle2.DungeonEntrance{UIMap: 1436, X: 0.382, Y: 0.775}
		r.DungeonZones = []int64{1419}
		q := &dungeonZoneFallbackQuerier{
			stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: r},
			zoneLookup: func(uimapID int64) (int64, string, error) {
				if uimapID == 1436 {
					return 0, "", pgx.ErrNoRows
				}
				if uimapID == 1419 {
					return 4, "Blasted Lands", nil
				}
				return 0, "", nil
			},
		}
		rec := newDetailReq(t, "/dungeons/4244", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (no 500 on entrance uimap ErrNoRows)", rec.Code)
		}
		if zl := semtest.ParseHTML(t, rec.Body.String()).Find(`section[aria-labelledby="getting-there-heading"] a[href="/zones/4"]`); zl.Length() != 1 {
			t.Errorf("expected fallback zone link /zones/4 after entrance ErrNoRows, got %d", zl.Length())
		}
	})

	t.Run("real_db_error_still_propagates_500", func(t *testing.T) {
		r := newDungeonZoneFallbackRec(4245, "DB Error Depths")
		r.DungeonZones = []int64{1419}
		q := &dungeonZoneFallbackQuerier{
			stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: r},
			zoneLookup:  func(int64) (int64, string, error) { return 0, "", errors.New("connection timeout") },
		}
		rec := newDetailReq(t, "/dungeons/4245", q)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("real DB error status = %d, want 500 per handler convention", rec.Code)
		}
	})
}

func TestCleanDungeonZonesFallbackClientZoneWins(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())

	for _, hasEntrance := range []bool{false, true} {
		r := newDungeonZoneFallbackRec(70, "Uldaman")
		zid := int64(1337)
		r.ZoneID = &zid
		r.ZoneName = "Uldaman"
		r.DungeonZones = []int64{1418}
		if hasEntrance {
			r.Entrance = &oracle2.DungeonEntrance{UIMap: 1418, X: 0.352, Y: 0.103}
		}
		q := &dungeonZoneFallbackQuerier{stubQuerier: &stubQuerier{
			meta:       oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
			rec:        r,
			uimapZones: map[int64]uimapZoneStub{1418: {id: 40, name: "Dustwallow Marsh"}},
		}}
		rec := newDetailReq(t, "/dungeons/70", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if len(q.uimapCalls) != 0 {
			t.Errorf("client zone present: ZoneByUIMap must not be called (hasEntrance=%v), calls=%v", hasEntrance, q.uimapCalls)
		}
		gtSec := semtest.ParseHTML(t, rec.Body.String()).Find(`section[aria-labelledby="getting-there-heading"]`)
		zl := gtSec.Find(`a[href="/zones/1337"]`)
		if zl.Length() != 1 || zl.Text() != "[Uldaman]" {
			t.Errorf("client zone link count=%d text=%q, want 1 [Uldaman]", zl.Length(), zl.Text())
		}
		if gtSec.Find(`a[href="/zones/40"]`).Length() != 0 || strings.Contains(gtSec.Text(), "Dustwallow Marsh") {
			t.Errorf("derived DungeonZones zone leaked over client zone: %s", gtSec.Text())
		}
	}
}

func TestCleanDungeonZonesNoLayerStringsInDerivedNotes(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())

	// Derived entrance case (rec.Entrance != nil, Fields carries annot:cjber layer + build).
	{
		r := deadminesStubRec()
		q := &stubQuerier{
			meta:       oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 713466},
			rec:        r,
			uimapZones: map[int64]uimapZoneStub{1436: {id: 40, name: "Westfall"}},
		}
		rec := newDetailReq(t, "/dungeons/36", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("derived-entrance status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		for _, bad := range []string{"annot:cjber", "derived from entrance UiMap"} {
			if strings.Contains(body, bad) {
				t.Errorf("derived-entrance HTML contains forbidden string %q", bad)
			}
		}
		if !strings.Contains(body, `href="/zones/40"`) {
			t.Errorf("derived-entrance zone link missing: %s", sectionText(t, body, "getting-there-heading"))
		}
		evm := buildEntranceVM(r, 40, "Westfall")
		for _, bad := range []string{"annot:", "build", "layer", "derived from entrance UiMap", "1.60.1.71542"} {
			if strings.Contains(evm.ProvNote, bad) {
				t.Errorf("derived ProvNote %q contains provenance token %q", evm.ProvNote, bad)
			}
		}
	}

	// Derived zone from DungeonZones case (rec.Entrance == nil, Fields still carries annot:cjber).
	{
		r := newDungeonZoneFallbackRec(1418, "Dustwallow Den")
		r.DungeonZones = []int64{1418}
		q := &stubQuerier{
			meta:       oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
			rec:        r,
			uimapZones: map[int64]uimapZoneStub{1418: {id: 40, name: "Dustwallow Marsh"}},
		}
		rec := newDetailReq(t, "/dungeons/1418", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("derived-zone status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		for _, bad := range []string{"annot:cjber", "derived from entrance UiMap", "No entrance or zone recorded"} {
			if strings.Contains(body, bad) {
				t.Errorf("derived-zone HTML contains forbidden string %q", bad)
			}
		}
		if !strings.Contains(body, `href="/zones/40"`) || !strings.Contains(body, "Dustwallow Marsh") {
			t.Errorf("derived-zone link/name missing from HTML: %s", sectionText(t, body, "getting-there-heading"))
		}
	}
}
