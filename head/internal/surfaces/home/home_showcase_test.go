package home

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// showcaseStubQuerier extends the curated hermetic stub with the live-shaped
// showcase fixture so the SSR showcase module (S1 Variant C) is exercised with
// values that only the server knows (never rendered from hardcoded literals).
type showcaseStubQuerier struct {
	curatedStubQuerier
	showcase HomeShowcase
}

func (m showcaseStubQuerier) QueryHomeShowcase(context.Context) (HomeShowcase, error) {
	return m.showcase, nil
}

func showcaseFixture() HomeShowcase {
	return HomeShowcase{
		Item: ShowcaseItem{
			ID:            19019,
			Name:          "Thunderfury, Blessed Blade of the Windseeker",
			IconID:        135349,
			ItemLevel:     80,
			RequiredLevel: 60,
			QualityColor:  "#ff8000",
			Href:          "/items/19019",
		},
		Spell: ShowcaseSpell{
			ID:            116,
			Name:          "Frostbolt",
			IconID:        135846,
			PowerCost:     "25 Mana",
			RequiredLevel: 4,
			ClassName:     "Mage",
			Description:   "Launches a bolt of frost at the enemy, causing 17 to 20 Frost damage and slowing movement speed by 40% for 5 sec.",
			Href:          "/spells/116",
		},
		Ask: ShowcaseAsk{
			Main: "124 vendors sell Coarse Thread",
			Vendors: []ShowcaseVendor{
				{Name: "Tharynn Bouden", Href: "/vendors/66", PriceText: "10c"},
				{Name: "Edna Mullby", Href: "/vendors/1286", PriceText: "10c"},
				{Name: "Daniel Bartlett", Href: "/vendors/4561", PriceText: "10c"},
				{Name: "Millie Gregorian", Href: "/vendors/4577", PriceText: "10c"},
				{Name: "Fillius Fizzlespinner", Href: "/vendors/5100", PriceText: "10c"},
				{Name: "Jase Farlane", Href: "/vendors/12941", PriceText: "10c"},
			},
		},
	}
}

func serveShowcaseHome(t *testing.T, sc HomeShowcase) (*httptest.ResponseRecorder, *goquery.Document) {
	t.Helper()
	q := showcaseStubQuerier{
		curatedStubQuerier: curatedStubQuerier{
			mockQuerier: mockQuerier{
				counts:      liveMeasuredCounts(),
				meta:        oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 870588},
				talentCount: derivedTalentCount,
			},
			curated: ruledCuratedCounts(),
		},
		showcase: sc,
	}
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
		})
	}
	h := platform.NewRouterWithPinger(okPinger{}, mw, Routes())
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	return rec, doc
}

func TestHomeShowcaseSSRFromViewModel(t *testing.T) {
	sc := showcaseFixture()
	rec, doc := serveShowcaseHome(t, sc)
	if rec.Code != 200 {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()

	// The two-column hero renders when the showcase has live data.
	if got := doc.Find("section.s1-hero").Length(); got != 1 {
		t.Fatalf("section.s1-hero count = %d, want 1", got)
	}
	if doc.Find("section.s1-hero.s1-hero-solo").Length() != 0 {
		t.Errorf("hero rendered solo class while showcase data was present")
	}

	// Three tabs, first selected by SSR.
	tabs := doc.Find(".s1-showcase .s1-tab")
	if tabs.Length() != 3 {
		t.Fatalf("showcase tabs = %d, want 3", tabs.Length())
	}
	wantTabs := []string{"Thunderfury", "Frostbolt", "Coarse Thread"}
	tabs.Each(func(i int, s *goquery.Selection) {
		if got := strings.TrimSpace(s.Text()); got != wantTabs[i] {
			t.Errorf("tab %d = %q, want %q", i, got, wantTabs[i])
		}
		wantSel := "false"
		if i == 0 {
			wantSel = "true"
		}
		if got, _ := s.Attr("aria-selected"); got != wantSel {
			t.Errorf("tab %d aria-selected = %q, want %q", i, got, wantSel)
		}
		if got, _ := s.Attr("role"); got != "tab" {
			t.Errorf("tab %d role = %q, want tab", i, got)
		}
	})

	// All three panels are SSR-visible with JS off: no hidden attribute and no
	// inline display:none; the JS only toggles visibility after load.
	panels := doc.Find(".s1-showcase [data-s1-panel]")
	if panels.Length() != 3 {
		t.Fatalf("showcase panels = %d, want 3", panels.Length())
	}
	panels.Each(func(i int, s *goquery.Selection) {
		if _, hidden := s.Attr("hidden"); hidden {
			t.Errorf("panel %d carries hidden attribute (must be progressive-enhancement visible without JS)", i)
		}
		if style, _ := s.Attr("style"); strings.Contains(style, "display:none") || strings.Contains(style, "display: none") {
			t.Errorf("panel %d inline style %q hides content without JS", i, style)
		}
	})

	// Item tooltip uses the view-model values (not template literals).
	itemPanel := doc.Find(`[data-s1-panel="item"]`)
	itemText := strings.Join(strings.Fields(itemPanel.Text()), " ")
	for _, want := range []string{
		sc.Item.Name, "Item Level 80", "Requires Level 60", "Item #19019", "View item page",
	} {
		if !strings.Contains(itemText, want) {
			t.Errorf("item panel missing %q (got %q)", want, itemText)
		}
	}
	if got, _ := itemPanel.Find(".s1-tip-head img").Attr("src"); got != "/icons/135349.png" {
		t.Errorf("item icon src = %q, want /icons/135349.png", got)
	}
	if got, _ := itemPanel.Find(".s1-tip-title").Attr("style"); !strings.Contains(got, "#ff8000") {
		t.Errorf("item title quality color = %q, want #ff8000", got)
	}
	if got := itemPanel.Find(`a[href="/items/19019"]`).Length(); got != 1 {
		t.Errorf("item panel /items/19019 link count = %d, want 1", got)
	}

	// Spell tooltip values come from the view model.
	spellPanel := doc.Find(`[data-s1-panel="spell"]`)
	spellText := strings.Join(strings.Fields(spellPanel.Text()), " ")
	for _, want := range []string{
		sc.Spell.Name, "25 Mana", "Requires Level 4", "Mage", sc.Spell.Description, "View spell page",
	} {
		if !strings.Contains(spellText, want) {
			t.Errorf("spell panel missing %q (got %q)", want, spellText)
		}
	}
	if got, _ := spellPanel.Find(".s1-tip-head img").Attr("src"); got != "/icons/135846.png" {
		t.Errorf("spell icon src = %q, want /icons/135846.png", got)
	}
	if got := spellPanel.Find(`a[href="/spells/116"]`).Length(); got != 1 {
		t.Errorf("spell panel /spells/116 link count = %d, want 1", got)
	}

	// Ask summary: live main claim, up to 6 priced vendors, no bare em dash.
	askPanel := doc.Find(`[data-s1-panel="ask"]`)
	askText := strings.Join(strings.Fields(askPanel.Text()), " ")
	if !strings.Contains(askText, sc.Ask.Main) {
		t.Errorf("ask panel missing main claim %q (got %q)", sc.Ask.Main, askText)
	}
	rows := askPanel.Find(".s1-ask-row")
	if rows.Length() != len(sc.Ask.Vendors) || rows.Length() > 6 {
		t.Fatalf("ask vendor rows = %d, want %d (<= 6)", rows.Length(), len(sc.Ask.Vendors))
	}
	rows.Each(func(i int, s *goquery.Selection) {
		v := sc.Ask.Vendors[i]
		href, _ := s.Find("a").Attr("href")
		if href != v.Href {
			t.Errorf("vendor row %d href = %q, want %q", i, href, v.Href)
		}
		if got := strings.TrimSpace(s.Find(".s1-ask-price").Text()); got != v.PriceText {
			t.Errorf("vendor row %d price = %q, want %q", i, got, v.PriceText)
		}
		if strings.TrimSpace(s.Find(".s1-ask-price").Text()) == "—" {
			t.Errorf("vendor row %d renders a bare em dash price", i)
		}
		if !strings.Contains(strings.TrimSpace(s.Find("a").Text()), v.Name) {
			t.Errorf("vendor row %d link text %q missing name %q", i, s.Find("a").Text(), v.Name)
		}
	})

	// The showcase tab script toggles visibility only (never innerHTML).
	foundTabScript := false
	doc.Find("script:not([src])").Each(func(_ int, s *goquery.Selection) {
		txt := s.Text()
		if strings.Contains(txt, "data-s1-tab") {
			foundTabScript = true
			if strings.Contains(txt, "inner"+"HTML") {
				t.Errorf("showcase tab script uses innerHTML")
			}
		}
	})
	if !foundTabScript {
		t.Errorf("showcase tab script missing")
	}

	// Browse directory invariants survive the redesign: 22 card links, counts,
	// single shared scope details with the 9 scope entries, density budget.
	if got := doc.Find(".intent-cell").Length(); got != 22 {
		t.Errorf(".intent-cell count = %d, want 22", got)
	}
	if got := doc.Find(".intent-card").Length(); got != 22 {
		t.Errorf(".intent-card count = %d, want 22", got)
	}
	if got := doc.Find("details.data-scope.counts-scope").Length(); got != 1 {
		t.Errorf("details.data-scope.counts-scope count = %d, want 1", got)
	}
	if got := doc.Find("details.data-scope.counts-scope .scope-entry[data-scope-kind]").Length(); got != 9 {
		t.Errorf("scope entries = %d, want 9", got)
	}
	counts := semtest.MeasureHTML(body)
	if err := semtest.CheckBudget(counts, 235, 0); err != nil {
		t.Fatalf("home density budget failed with showcase data: %v (counts=%+v)", err, counts)
	}
}

func TestHomeShowcaseOmittedWithoutQuerier(t *testing.T) {
	// Hermetic stubs that do not implement ShowcaseQuerier render the hero
	// without the preview module (no fabricated data).
	_, doc := serveCuratedHome(t, liveMeasuredCounts(), ruledCuratedCounts())
	if got := doc.Find(".s1-showcase").Length(); got != 0 {
		t.Errorf(".s1-showcase count = %d, want 0 without a ShowcaseQuerier", got)
	}
	if got := doc.Find("section.s1-hero.s1-hero-solo").Length(); got != 1 {
		t.Errorf("solo hero class count = %d, want 1", got)
	}
	if got := doc.Find(".intent-card").Length(); got != 22 {
		t.Errorf(".intent-card count = %d, want 22", got)
	}
}

func TestShowcasePriceFormatting(t *testing.T) {
	cases := map[int64]string{
		1:    "1c",
		10:   "10c",
		99:   "99c",
		100:  "1s",
		500:  "5s",
		2500: "25s",
		250:  "250c",
	}
	for copper, want := range cases {
		if got := FormatShowcasePrice(copper); got != want {
			t.Errorf("FormatShowcasePrice(%d) = %q, want %q", copper, got, want)
		}
	}
}

func TestQueryHomeShowcaseNilPool(t *testing.T) {
	sc, err := QueryHomeShowcase(context.Background(), nil)
	if err != nil {
		t.Fatalf("nil pool error = %v", err)
	}
	if sc.Ready() {
		t.Errorf("nil pool showcase Ready() = true, want false")
	}
}
