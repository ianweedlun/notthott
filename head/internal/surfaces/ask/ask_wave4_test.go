package ask

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

type w4sStore struct {
	stubStore
	records map[string]map[int64]*askengine.RecordData
	npcIDs  []int64
}

func (s w4sStore) BuildMeta(_ context.Context) string { return "1.60.1.71619" }

func (s w4sStore) GetRecord(_ context.Context, kind string, id int64) (*askengine.RecordData, error) {
	return s.records[kind][id], nil
}

func (s w4sStore) SearchRecordsByName(_ context.Context, kind, name string) ([]askengine.RecordData, error) {
	var out []askengine.RecordData
	q := strings.ToLower(strings.TrimSpace(name))
	for _, r := range s.records[kind] {
		rn := r.Name
		if p, ok := r.Fields["name"].(string); ok && p != "" {
			rn = p
		}
		if t, ok := r.Fields["title"].(string); ok && t != "" {
			rn = t
		}
		if strings.Contains(strings.ToLower(rn), q) {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (s w4sStore) ZoneNPCIDsByZoneID(_ context.Context, zoneID int64) ([]int64, error) {
	if zoneID != 40 {
		return nil, nil
	}
	return append([]int64(nil), s.npcIDs...), nil
}

func (s w4sStore) QueryRareNPCs(_ context.Context, zoneQ string) (*askengine.Response, error) {
	if strings.EqualFold(strings.TrimSpace(zoneQ), "Westfall") {
		lst := 9
		return &askengine.Response{
			Status: "answered", Intent: "npc.rare",
			View: &askengine.ViewPayload{Kind: "rare", Zone: &askengine.ViewZone{ID: 40, Name: "Westfall"}, Listed: &lst, RareSrc: "community:foreverdb"},
		}, nil
	}
	return &askengine.Response{Status: "not_found", Intent: "npc.rare", Reason: "area_zone_not_found"}, nil
}

func (s w4sStore) QueryMapLocate(_ context.Context, _ string) (*askengine.Response, error) {
	return &askengine.Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"}, nil
}

func newW4sStore() w4sStore {
	recs := map[string]map[int64]*askengine.RecordData{
		"quest": {
			5: {Kind: "quest", ID: 5, Name: "Jitters' Growling Gut", Fields: map[string]any{
				"title": "Jitters' Growling Gut",
				"prereq": []any{
					map[string]any{"quest": float64(163), "mode": "all", "breadcrumb": true},
				},
			}},
			163: {Kind: "quest", ID: 163, Name: "Raven Hill", Fields: map[string]any{"title": "Raven Hill"}},
		},
		"zone": {
			40: {Kind: "zone", ID: 40, Name: "Westfall", Fields: map[string]any{"name": "Westfall"}},
			77: {Kind: "zone", ID: 77, Name: "Emptyvale", Fields: map[string]any{"name": "Emptyvale"}},
		},
		"npc": {},
	}
	ids := make([]int64, 0, 25)
	for i := 1; i <= 25; i++ {
		id := int64(2000 + i)
		nm := fmt.Sprintf("Valley Mob %d", i)
		recs["npc"][id] = &askengine.RecordData{
			Kind: "npc", ID: id, Name: nm,
			Fields: map[string]any{"name": nm, "level": []any{float64(10 + i), float64(12 + i)}},
		}
		ids = append(ids, id)
	}
	return w4sStore{records: recs, npcIDs: ids}
}

func w4sGet(t *testing.T, st w4sStore, q string, htmx bool) string {
	t.Helper()
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, "/ask?q="+url.QueryEscape(q), nil)
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	req = req.WithContext(WithStore(req.Context(), st))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /ask %q status=%d", q, rec.Code)
	}
	return rec.Body.String()
}

func assertWave4HTMLHygiene(t *testing.T, doc *goquery.Document, raw string) {
	t.Helper()
	if strings.Contains(raw, "[[") || strings.Contains(raw, "[{") {
		t.Fatalf("double bracket or raw JSON object array in HTML")
	}
	doc.Find("a[data-notthott]").Each(func(_ int, s *goquery.Selection) {
		dn, _ := s.Attr("data-notthott")
		parts := strings.SplitN(dn, ":", 2)
		okKind := len(parts) == 2 && (parts[0] == "item" || parts[0] == "spell" || parts[0] == "quest" || parts[0] == "npc" || parts[0] == "object")
		if !okKind {
			t.Errorf("unsupported data-notthott %q", dn)
		}
		txt := s.Text()
		if !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") || len(txt) <= 2 {
			t.Errorf("bad bracket link text %q", txt)
		}
	})
	levels := []int{}
	doc.Find("h1,h2,h3,h4,h5,h6").Each(func(_ int, s *goquery.Selection) {
		switch goquery.NodeName(s) {
		case "h1":
			levels = append(levels, 1)
		case "h2":
			levels = append(levels, 2)
		case "h3":
			levels = append(levels, 3)
		}
	})
	for i, lv := range levels {
		if i == 0 && lv != 1 {
			t.Errorf("first heading is h%d, want h1", lv)
		}
		if i > 0 && lv-levels[i-1] > 1 {
			t.Errorf("heading skip %v -> %v in %v", levels[i-1], lv, levels)
		}
	}
}

func TestAskWave4HTMLZoneNPCs(t *testing.T) {
	st := newW4sStore()
	html := w4sGet(t, st, "What mobs are in Westfall?", false)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	assertWave4HTMLHygiene(t, doc, html)

	// Exactly 20 distinct NPC links inside the custom view block, all [Name] with npc:<id>.
	viewLinks := doc.Find(`[data-view-mode="zone_npcs"] ul li a[href^="/npcs/"]`)
	if viewLinks.Length() != 20 {
		t.Fatalf("view NPC links = %d, want 20", viewLinks.Length())
	}
	seenHref := map[string]bool{}
	viewLinks.Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		dn, _ := s.Attr("data-notthott")
		idStr := strings.TrimPrefix(href, "/npcs/")
		if dn != "npc:"+idStr {
			t.Errorf("href %s data-notthott %s mismatch", href, dn)
		}
		txt := s.Text()
		if !strings.HasPrefix(txt, "[") || txt != "["+strings.TrimSpace(strings.Trim(txt, "[]"))+"]" || txt == "[]" {
			t.Errorf("bad bracket link text %q", txt)
		}
		seenHref[href] = true
	})
	if len(seenHref) != 20 {
		t.Fatalf("expected 20 distinct NPC hrefs, got %d", len(seenHref))
	}

	// /zones/40 link present and NEVER carries data-notthott (Entity chip + view link).
	zlinks := doc.Find(`a[href="/zones/40"]`)
	if zlinks.Length() == 0 {
		t.Fatal("missing /zones/40 link")
	}
	zlinks.Each(func(_ int, s *goquery.Selection) {
		if _, has := s.Attr("data-notthott"); has {
			t.Errorf("/zones/40 must not have data-notthott")
		}
	})

	if !strings.Contains(doc.Text(), "Westfall: 25 NPCs in held zone data") {
		t.Fatalf("main count text missing in HTML")
	}
	// Also verify HX-Request partial render carries the same NPC links.
	hx := w4sGet(t, st, "What mobs are in Westfall?", true)
	if strings.Count(hx, `data-notthott="npc:`) < 20 {
		t.Fatalf("HTMX partial missing NPC chips")
	}
}

func TestAskWave4HTMLPrereqAndControls(t *testing.T) {
	st := newW4sStore()

	// 1. Prereq answered: Raven Hill chip with data-notthott quest:163 and target /quests/5 link.
	h := w4sGet(t, st, "What do I need to do before quest 5?", false)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(h))
	if err != nil {
		t.Fatal(err)
	}
	assertWave4HTMLHygiene(t, doc, h)
	a163 := doc.Find(`[data-view-mode="quest_prereq"] a[href="/quests/163"]`)
	if a163.Length() != 1 || a163.AttrOr("data-notthott", "") != "quest:163" || a163.Text() != "[Raven Hill]" {
		t.Fatalf("missing or bad prereq chip: count=%d", a163.Length())
	}
	tLink := doc.Find(`a[href="/quests/5"][data-notthott="quest:5"]`)
	if tLink.Length() == 0 {
		t.Fatal("target quest /quests/5 link missing")
	}
	if !strings.Contains(h, "Raven Hill") || !strings.Contains(h, "breadcrumb") {
		t.Fatal("prereq main text missing title/breadcrumb label")
	}
	// data-view-mode=quest_prereq block must not reintroduce 11px text.
	segStart := strings.Index(h, `data-view-mode="quest_prereq"`)
	if segStart >= 0 {
		seg := h[segStart:minIntW4(len(h), segStart+4000)]
		if strings.Contains(seg, "text-[11px]") {
			t.Fatal("11px text inside new quest_prereq block")
		}
	}

	// 2. Absent prereq winner partial honesty on HTML.
	hp := w4sGet(t, st, "Is there a quest before quest 163?", false)
	if !strings.Contains(hp, "partial") || !strings.Contains(hp, "prereq_not_recorded") ||
		!strings.Contains(hp, "No prerequisite winner recorded in held data") ||
		strings.Contains(hp, "quest has no prerequisites") {
		t.Fatalf("partial HTML dishonest or missing main: %s", hp[:minIntW4(len(hp), 400)])
	}
	if !strings.Contains(hp, `href="/quests/163"`) {
		t.Fatal("partial HTML missing target quest link")
	}

	// 3. Rare NPC alias goes to npc.rare (rare map view), never zone.npcs.
	hr := w4sGet(t, st, "Where are rare NPCs in Westfall?", false)
	if !strings.Contains(hr, "npc.rare") || strings.Contains(hr, `data-view-mode="zone_npcs"`) {
		t.Fatal("Where are rare NPCs in Westfall? did not render npc.rare view")
	}

	// 4. Unknown zone returns not_found on zone.npcs intent badge.
	hu := w4sGet(t, st, "What NPCs are in NonexistentZone999?", false)
	if !strings.Contains(hu, ">zone.npcs</span>") || !strings.Contains(hu, "zone_not_found") {
		t.Fatalf("unknown zone did not render zone.npcs not_found badge")
	}

	// 5. Known zone with zero npc.zone assignments renders partial + zone page link.
	he := w4sGet(t, st, "What mobs are in Emptyvale?", false)
	if !strings.Contains(he, "zone_npc_zone_assignment_empty") || !strings.Contains(he, `href="/zones/77"`) {
		t.Fatal("empty zone assignment HTML missing partial reason or /zones/77 link")
	}
	docE, _ := goquery.NewDocumentFromReader(strings.NewReader(he))
	docE.Find(`a[href="/zones/77"]`).Each(func(_ int, s *goquery.Selection) {
		if _, ok := s.Attr("data-notthott"); ok {
			t.Errorf("/zones/77 must not carry data-notthott")
		}
	})
}

func minIntW4(a, b int) int {
	if a < b {
		return a
	}
	return b
}
