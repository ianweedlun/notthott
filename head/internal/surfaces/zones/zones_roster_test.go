package zones

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// Method on the shared browse stub in zones_test.go so it still satisfies Querier.
func (s *stubZonesQuerier) QueryZoneRoster(context.Context, string) ([]oracle2.ZoneRosterRef, []oracle2.ZoneRosterRef, error) {
	return nil, nil, nil
}

type detailStubQuerier struct {
	meta    oracle2.BuildMeta
	det     *oracle2.ZoneDetail
	npcs    []oracle2.ZoneRosterRef
	objects []oracle2.ZoneRosterRef
}

func (d *detailStubQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return d.meta, nil
}
func (d *detailStubQuerier) QueryZoneBrowseOptions(context.Context) (oracle2.ZoneBrowseOptions, error) {
	return oracle2.ZoneBrowseOptions{}, nil
}
func (d *detailStubQuerier) QueryZonesBrowse(context.Context, oracle2.ZoneBrowseFilter) (oracle2.ZoneBrowseResult, error) {
	return oracle2.ZoneBrowseResult{}, nil
}
func (d *detailStubQuerier) QueryZoneDetail(_ context.Context, id string) (*oracle2.ZoneDetail, error) {
	if d.det == nil || d.det.ID != id {
		return nil, nil
	}
	return d.det, nil
}
func (d *detailStubQuerier) QueryZoneRoster(_ context.Context, zoneID string) ([]oracle2.ZoneRosterRef, []oracle2.ZoneRosterRef, error) {
	if d.det == nil || d.det.ID != zoneID {
		return nil, nil, nil
	}
	return d.npcs, d.objects, nil
}

func runZoneDetail(q Querier, id string) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	r.Get("/zones/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, "/zones/"+id, nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func rosterStubData() (npcs []oracle2.ZoneRosterRef, objects []oracle2.ZoneRosterRef) {
	for i := 1; i <= 118; i++ {
		lv := int64(10 + i%20)
		npcs = append(npcs, oracle2.ZoneRosterRef{
			ID:    fmt.Sprintf("%d", 1000+i),
			Name:  fmt.Sprintf("Defias NPC %03d", i),
			Level: &lv, Layer: "world:questie", Build: "1.60.1.69893",
		})
	}
	for i := 1; i <= 58; i++ {
		tp := int64(3)
		objects = append(objects, oracle2.ZoneRosterRef{
			ID:   fmt.Sprintf("%d", 2000+i),
			Name: fmt.Sprintf("Loot Object %02d", i),
			Type: &tp, Layer: "world:questie", Build: "1.60.1.69893",
		})
	}
	return npcs, objects
}

func TestZoneDetailRosterClosedSummariesCountsAndLinks(t *testing.T) {
	npcs, objects := rosterStubData()
	q := &detailStubQuerier{
		meta:    oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		det:     &oracle2.ZoneDetail{ID: "44", Name: "Duskwood", State: "ok"},
		npcs:    npcs,
		objects: objects,
	}
	rec := runZoneDetail(q, "44")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /zones/44 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	findRosterDetails := func(wantSummary string) []*goquery.Selection {
		var out []*goquery.Selection
		all := doc.Find("details")
		for i := 0; i < all.Length(); i++ {
			s := all.Eq(i)
			if s.Find("summary").First().Text() == wantSummary {
				out = append(out, s)
			}
		}
		return out
	}
	npcList := findRosterDetails("NPCs in this zone (118)")
	objList := findRosterDetails("Objects in this zone (58)")
	if len(npcList) != 1 || len(objList) != 1 {
		t.Fatalf("roster details count: npc=%d obj=%d, want 1 each (summaries exact 118/58)",
			len(npcList), len(objList))
	}
	for name, entry := range map[string]struct {
		sel      *goquery.Selection
		wantSum  string
		wantLink string
		wantN    int
	}{"npc": {npcList[0], "NPCs in this zone (118)", `a[href^="/npcs/"]`, 118}, "object": {objList[0], "Objects in this zone (58)", `a[href^="/objects/"]`, 58}} {
		sel := entry.sel
		if _, hasOpen := sel.First().Attr("open"); hasOpen {
			t.Errorf("%s roster <details> must be closed by default (has open attribute)", name)
		}
		if summaryText := sel.Find("summary").First().Text(); summaryText != entry.wantSum {
			t.Errorf("summary text = %q, want exact %q", summaryText, entry.wantSum)
		}
		if !strings.Contains(sel.Text(), "world:questie") || !strings.Contains(sel.Text(), "1.60.1.69893") {
			t.Errorf("%s roster missing world:questie + build label", name)
		}
		links := sel.Find(entry.wantLink)
		if links.Length() != entry.wantN {
			t.Errorf("links inside %s details = %d, want %d", name, links.Length(), entry.wantN)
		}
	}
	npcDetails := npcList[0]
	objDetails := objList[0]

	npLinks := npcDetails.Find(`a[href^="/npcs/"]`)
	objLinks := objDetails.Find(`a[href^="/objects/"]`)
	if npLinks.Length() != 118 {
		t.Errorf("npc links inside NPC details = %d, want 118", npLinks.Length())
	}
	if objLinks.Length() != 58 {
		t.Errorf("object links inside Object details = %d, want 58", objLinks.Length())
	}
	if got := strings.TrimSpace(npLinks.First().Text()); got != "[Defias NPC 001]" {
		t.Errorf("first npc link text = %q, want bracketed [Defias NPC 001]", got)
	}
	if !strings.Contains(npcDetails.Text(), "level 11") {
		t.Error("npc row missing level text")
	}
	if !strings.Contains(objDetails.Text(), "type id 3") {
		t.Error("object row missing raw type id")
	}
	if dc := semtest.MeasureHTML(body); dc.Reading > 800 {
		t.Errorf("Method M reading = %d, want <= 800", dc.Reading)
	}
}

func TestZoneDetailRosterEmptyHonestNote(t *testing.T) {
	q := &detailStubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		det:  &oracle2.ZoneDetail{ID: "20", Name: "Empty Zone", State: "ok"},
	}
	rec := runZoneDetail(q, "20")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	var foundNPC0, foundObj0 bool
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		sum := strings.TrimSpace(s.Find("summary").First().Text())
		if sum == "NPCs in this zone (0)" {
			foundNPC0 = true
			if s.Find(`a[href^="/npcs/"]`).Length() != 0 || !strings.Contains(s.Text(), "No NPCs recorded in this zone") {
				t.Error("zero NPC roster must have honest note and zero npc links")
			}
		}
		if sum == "Objects in this zone (0)" {
			foundObj0 = true
			if s.Find(`a[href^="/objects/"]`).Length() != 0 || !strings.Contains(s.Text(), "No objects recorded in this zone") {
				t.Error("zero object roster must have honest note and zero object links")
			}
		}
	})
	if !foundNPC0 || !foundObj0 {
		t.Errorf("missing zero-count closed roster summaries: npc=%v obj=%v", foundNPC0, foundObj0)
	}
}

func TestZoneDetailDerivedDungeonsOnlyWhenClientListEmpty(t *testing.T) {
	const absenceNote = "No dungeon page records this zone in the client Map table"

	// 1. No client dungeons statement + repeated dungeon pins + vendor pin:
	// derived entry appears once per unique dungeon ID, labelled with derived
	// + annot:cjber, and the client Map-table absence note is KEPT.
	t.Run("derived_from_pins", func(t *testing.T) {
		uimap := int64(1436)
		q := &detailStubQuerier{
			meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
			det: &oracle2.ZoneDetail{
				ID: "40", Name: "Westfall", State: "ok", UIMapID: &uimap,
				Pins: []oracle2.ZonePin{
					{Kind: "dungeon", ID: "36", Name: "Deadmines"},
					{Kind: "dungeon", ID: "36", Name: "Deadmines"},
					{Kind: "vendor", ID: "55", Name: "Some Vendor"},
				},
			},
		}
		rec := runZoneDetail(q, "40")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		sec := doc.Find(`section[aria-label="Dungeons in this zone"]`)
		if !strings.Contains(sec.Text(), absenceNote) {
			t.Error("derived case dropped the client Map-table absence note")
		}
		links := sec.Find(`a[href="/dungeons/36"]`)
		if links.Length() != 1 || strings.TrimSpace(links.First().Text()) != "[Deadmines]" {
			t.Fatalf("derived [Deadmines] dungeon links = %d, want 1 unique [Deadmines]", links.Length())
		}
		if !strings.Contains(sec.Text(), "(entrance on this UiMap, derived)") || !strings.Contains(sec.Text(), "annot:cjber") {
			t.Error("derived dungeon entry missing derived label or annot:cjber provenance")
		}
		if sec.Find(`a[href="/vendors/55"]`).Length() != 0 {
			t.Error("non-dungeon pin rendered as derived dungeon")
		}
	})

	// 2. Client dungeons statement present AND dungeon pins present:
	// client list ONLY, no union, never labelled derived (client build).
	t.Run("client_list_wins", func(t *testing.T) {
		uimap := int64(1418)
		q := &detailStubQuerier{
			meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
			det: &oracle2.ZoneDetail{
				ID: "1337", Name: "Uldaman", State: "ok", UIMapID: &uimap,
				Dungeons: []oracle2.ZoneDungeonRef{{ID: 70, Name: "Uldaman", InstanceType: "dungeon"}},
				Pins: []oracle2.ZonePin{
					{Kind: "dungeon", ID: "70", Name: "Uldaman"},
					{Kind: "dungeon", ID: "36", Name: "Deadmines"},
				},
			},
		}
		rec := runZoneDetail(q, "1337")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		sec := doc.Find(`section[aria-label="Dungeons in this zone"]`)
		if strings.Contains(sec.Text(), "derived") || strings.Contains(sec.Text(), "annot:cjber") {
			t.Errorf("client dungeon list must never be labelled derived: %s", sec.Text())
		}
		if sec.Find(`a[href="/dungeons/36"]`).Length() != 0 {
			t.Error("derived pin dungeon appended despite non-empty client dungeons list")
		}
		if l := sec.Find(`a[href="/dungeons/70"]`); l.Length() != 1 || strings.TrimSpace(l.Text()) != "[Uldaman]" {
			t.Errorf("client [Uldaman] link altered: count=%d text=%q", l.Length(), l.Text())
		}
		if strings.Contains(sec.Text(), absenceNote) {
			t.Error("absence note rendered when client dungeons list is non-empty")
		}
	})
}
