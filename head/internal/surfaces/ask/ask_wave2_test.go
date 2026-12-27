package ask

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// w2sStore embeds pre-existing stubStore (frozen Store interface only, NO
// excellenceQuerier) and serves NPC/quest/item records for name lookups so the
// Store-only fallbacks in Wave 2 are exercised end-to-end through handleAsk.
type w2sStore struct {
	stubStore
	byKind map[string]map[int64]*askengine.RecordData
}

func (s w2sStore) BuildMeta(_ context.Context) string { return "1.60.1.71619" }

func (s w2sStore) GetRecord(_ context.Context, kind string, id int64) (*askengine.RecordData, error) {
	if m, ok := s.byKind[kind]; ok {
		return m[id], nil
	}
	return nil, nil
}

func (s w2sStore) SearchRecordsByName(_ context.Context, kind, frag string) ([]askengine.RecordData, error) {
	var out []askengine.RecordData
	q := strings.ToLower(strings.TrimSpace(frag))
	for _, r := range s.byKind[kind] {
		rn := r.Name
		if kind == "quest" {
			if t, ok := r.Fields["title"].(string); ok && t != "" {
				rn = t
			}
		}
		if strings.Contains(strings.ToLower(rn), q) {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (s w2sStore) QueryDungeonLevel(_ context.Context, _ string) (*askengine.Response, error) {
	return &askengine.Response{Status: "not_found", Intent: "dungeon.level", Reason: "dungeon_not_found"}, nil
}

func w2sFixtureStore() w2sStore {
	return w2sStore{byKind: map[string]map[int64]*askengine.RecordData{
		"npc": {
			272: {Kind: "npc", ID: 272, Name: "Chef Grual", Fields: map[string]any{"name": "Chef Grual", "level": int64(30)}},
			288: {Kind: "npc", ID: 288, Name: "Jitters", Fields: map[string]any{"name": "Jitters", "level": int64(25)}},
		},
		"item": {
			22011: {Kind: "item", ID: 22011, Name: "Beastmaster's Bindings", Fields: map[string]any{"name": "Beastmaster's Bindings"}},
		},
		"quest": {
			5: {Kind: "quest", ID: 5, Name: "Jitters' Growling Gut", Fields: map[string]any{
				"title": "Jitters' Growling Gut", "level": int64(20),
				"givers":    []any{map[string]any{"id": int64(288), "kind": "npc"}},
				"finishers": []any{map[string]any{"id": int64(272), "kind": "npc"}},
			}},
		},
	}}
}

func w2sGetHTML(t *testing.T, st w2sStore, q string, htmx bool) string {
	t.Helper()
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, "/ask?q="+q, nil)
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	req = req.WithContext(WithStore(req.Context(), st))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d for %q", rec.Code, q)
	}
	return rec.Body.String()
}

func TestAskWave2TurnInHTMLFinisherChipsAndNoGivers(t *testing.T) {
	st := w2sFixtureStore()
	fullHTML := w2sGetHTML(t, st, "Who+do+I+turn+in+quest+5+to%3F", false)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(fullHTML))
	if err != nil {
		t.Fatal(err)
	}
	a272 := doc.Find(`a[href="/npcs/272"]`)
	if a272.Length() == 0 {
		t.Fatalf("missing /npcs/272 link in turn-in HTML")
	}
	foundBracket272 := false
	a272.Each(func(_ int, s *goquery.Selection) {
		if s.Text() == "[Chef Grual]" && s.AttrOr("data-notthott", "") == "npc:272" {
			foundBracket272 = true
		}
	})
	if !foundBracket272 {
		t.Errorf("expected <a href=/npcs/272 data-notthott=npc:272>[Chef Grual]</a>, got %v", a272)
	}
	if doc.Find(`a[href="/npcs/288"]`).Length() != 0 {
		t.Errorf("turn-in page rendered giver NPC 288 chip link: %s", doc.Find(`a[href="/npcs/288"]`).Text())
	}
	if strings.Contains(fullHTML, "Givers npc") || strings.Contains(fullHTML, "[[") {
		t.Errorf("raw label or double brackets present")
	}
	if strings.Count(fullHTML, "/embed/tooltips.js") != 1 || doc.Find(`script[src="/embed/tooltips.js"]`).Length() != 1 {
		t.Errorf("tooltips.js script must load exactly once on full page")
	}
	// Heading order: h1 then h2 only (no skipped levels).
	doc.Find("h1,h2,h3,h4,h5,h6").Each(func(_ int, s *goquery.Selection) {})
	headings := []string{}
	doc.Find("h1,h2,h3,h4,h5,h6").Each(func(_ int, s *goquery.Selection) {
		headings = append(headings, goquery.NodeName(s))
	})
	if len(headings) == 0 || headings[0] != "h1" {
		t.Errorf("expected h1 first, got %v", headings)
	}
	for i := 1; i < len(headings); i++ {
		if headings[i] != "h1" && headings[i] != "h2" {
			t.Errorf("skipped/invalid heading level %s in %v", headings[i], headings)
		}
	}

	frag := w2sGetHTML(t, st, "Who+do+I+turn+in+quest+5+to%3F", true)
	if strings.Count(frag, "/embed/tooltips.js") != 0 || strings.Contains(frag, "<!DOCTYPE") {
		t.Errorf("HTMX fragment duplicated tooltips.js or full shell")
	}

	// Giver question still renders givers chips cleanly.
	gHTML := w2sGetHTML(t, st, "who+gives+quest+5%3F", false)
	gdoc, _ := goquery.NewDocumentFromReader(strings.NewReader(gHTML))
	if gdoc.Find(`a[href="/npcs/288"][data-notthott="npc:288"]`).First().Text() != "[Jitters]" {
		t.Errorf("givers chip missing [Jitters] npc:288 link")
	}
}

func TestAskWave2NPCLevelAndZoneLinkHTMLConventions(t *testing.T) {
	// Render NPC level response via AskViewModel (Store-only path tested above).
	ans := askengine.Response{
		Status: "answered", Intent: "npc.fact",
		Entity: &askengine.Entity{Kind: "npc", ID: 1252, Name: "Senir Whitebeard", Href: "/npcs/1252"},
		Fields: map[string]any{"level": "8-12"},
	}
	m, b := askengine.Headline(ans)
	vm := AskViewModel{Query: "What level is Senir Whitebeard?", HasResult: true, Resp: ans, Main: m, Body: b}
	var buf strings.Builder
	if err := AskPage(render.PageMeta{Title: "Ask"}, vm).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	d, _ := goquery.NewDocumentFromReader(strings.NewReader(buf.String()))
	lnk := d.Find(`a[href="/npcs/1252"]`).First()
	if lnk.AttrOr("data-notthott", "") != "npc:1252" || lnk.Text() != "[Senir Whitebeard]" {
		t.Errorf("NPC level Entity link wrong: html=%s text=%q", lnk.AttrOr("href", ""), lnk.Text())
	}

	// Zone links NEVER carry data-notthott; single brackets.
	zm := AskViewModel{
		Query: "Details about Westfall", HasResult: true, Main: "Westfall: levels 9–18", Body: "9-18",
		Resp: askengine.Response{Status: "answered", Intent: "zone.level", Entity: &askengine.Entity{Kind: "zone", ID: 40, Name: "Westfall", Href: "/zones/40"}},
	}
	buf.Reset()
	if err := AskResult(zm).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	zd, _ := goquery.NewDocumentFromReader(strings.NewReader(buf.String()))
	zl := zd.Find(`a[href="/zones/40"]`).First()
	if _, hasDN := zl.Attr("data-notthott"); hasDN || zl.Text() != "[Westfall]" {
		t.Errorf("zone link convention broken: text=%q", zl.Text())
	}
}

func TestAskWave2XSSAndCaptionFontClasses(t *testing.T) {
	cands := []askengine.Candidate{
		{Kind: "spell", ID: 116, Name: `<script>alert(1)</script>`, Href: "/spells/116", Subtext: "Rank 1"},
	}
	vm := AskViewModel{HasResult: true, Query: `<script>alert(1)</script>`, Resp: askengine.Response{Status: "ambiguous", Intent: "spell.fact", Candidates: cands}}
	var buf strings.Builder
	if err := AskResult(vm).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "<script>alert(1)</script>") {
		t.Errorf("XSS payload unescaped")
	}

	// UX copy cleanup: per-answer source captions removed from default view;
	// 11px tiny-text ban and house text-xs floor remain enforced.
	vr := &askengine.ViewPayload{Kind: "dungeon_level", Mode: "quest_rewards", Provenance: []string{"world:questie"}, Rows: []map[string]any{}}
	vmv := &askengine.ViewPayload{Kind: "dungeon_level", Mode: "quest_money", Provenance: []string{"world:questie"}, Rows: []map[string]any{}}
	vz := &askengine.ViewPayload{Kind: "dungeon_level", Mode: "zone_level", Provenance: []string{"client"}, Rows: []map[string]any{{"min_level": 9, "max_level": 18}}}
	vn := &askengine.ViewPayload{Kind: "dungeon_level", Mode: "npc_quests", Provenance: []string{"world:questie"}, Rows: []map[string]any{}}
	for _, out := range []string{renderQuestRewardsViewHTML(vr), renderQuestMoneyViewHTML(vmv), renderZoneLevelViewHTML(vz), renderNPCQuestsViewHTML(vn)} {
		if strings.Contains(out, `<p class="text-[11px]`) {
			t.Errorf("11px provenance <p> caption still present: %s", out)
		}
		for _, retired := range []string{"Reward sources:", "Money source layer:", "Layer:", "Quest relation source:"} {
			if strings.Contains(out, retired) {
				t.Errorf("per-answer source caption %q must be removed from default view in %s", retired, out)
			}
		}
	}
}
