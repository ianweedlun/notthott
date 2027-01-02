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
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type mockQuerier struct {
	counts      map[string]int64
	meta        oracle2.BuildMeta
	talentCount int64
}

func (m mockQuerier) QueryEntityCounts(context.Context) (map[string]int64, error) {
	return m.counts, nil
}

func (m mockQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return m.meta, nil
}

func (m mockQuerier) QueryTalentCount(context.Context) (int64, error) {
	return m.talentCount, nil
}

type okPinger struct{}

func (okPinger) Ping(context.Context) error { return nil }

func TestHomeSemanticAndDensity(t *testing.T) {
	q := mockQuerier{
		counts: map[string]int64{
			"quest":  6362,
			"item":   27165,
			"npc":    15816,
			"object": 14716,
			// Raw public.entities talent rows (the residual Classic-Era set)
			// alongside the /talents-derived total the card must render.
			"talent": 432,
		},
		talentCount: 467,
		meta: oracle2.BuildMeta{
			TargetBuild:    "1.60.1.71619",
			StatementCount: 348239,
		},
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

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("GET / Content-Type = %q, want text/html", ct)
	}

	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	// 1. Nav links
	semtest.AssertNavLinks(t, doc, render.NavLinks())

	// 2. Hero & search form
	if got := strings.TrimSpace(doc.Find("h1.hero-h").Text()); !strings.Contains(got, "Open the book on any WoW Forever") || !strings.Contains(got, "question.") {
		t.Errorf("hero-h = %q, want Open the book on any WoW Forever question.", got)
	}
	if doc.Find(`form.omni[action="/search"] input[name="q"]`).Length() == 0 {
		t.Errorf("missing omnibar form[action=/search] input[name=q]")
	}

	// 3. Example chips including QA-48 C3 chips
	for _, wantQ := range []string{
		"thunderfury",
		"worn shortsword",
		"who sells coarse thread?",
		"who teaches Frostbolt rank 1?",
	} {
		sel := doc.Find(`.examples .ex[data-q="` + wantQ + `"]`)
		if sel.Length() == 0 {
			t.Errorf("missing example chip data-q=%q", wantQ)
		}
	}

	// 4. Kind cards with DB-driven counts
	wantHrefs := []string{"/quests", "/spells", "/items", "/npcs", "/objects", "/zones", "/item-sets", "/dungeons"}
	for _, selector := range []string{"details.legacy-kinds", ".kindcard"} {
		if got := doc.Find(selector).Length(); got != 0 {
			t.Errorf("%s count = %d, want 0", selector, got)
		}
	}
	doc.Find("main summary").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Text()) == "Index shortcuts" {
			t.Error("legacy Index shortcuts summary is still rendered")
		}
	})
	for _, h := range wantHrefs {
		if got := doc.Find("main a[href='" + h + "']").Length(); got != 1 {
			t.Errorf("main links to %q = %d, want 1", h, got)
		}
	}
	seenHrefs := make(map[string]bool)
	doc.Find(".intent-card").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if seenHrefs[href] {
			t.Errorf("duplicate intent card href %q", href)
		}
		seenHrefs[href] = true
	})

	// 5. JS-off raw HTML content completeness
	semtest.AssertRawContainsAll(t, body,
		`href="/static/app.css"`,
		`src="/static/htmx.min.js"`,
		"Search covers items, spells, quests, NPCs, vendors, trainers, and objects by name or ID, or ask a question.",
		"who sells coarse thread?",
		"who teaches Frostbolt rank 1?",
		"Computed from game data — nothing made up.",
		render.FooterDisclaimer,
	)

	// 6. Density budget (home max_reading = 235, max_map_label_words = 0)
	counts := semtest.MeasureHTML(body)
	if err := semtest.CheckBudget(counts, 235, 0); err != nil {
		t.Fatalf("home density budget failed: %v (counts=%+v)", err, counts)
	}
	t.Logf("home density counts: %+v", counts)

	// 7. Self-hosted static assets
	for _, asset := range []string{"/static/app.css", "/static/htmx.min.js"} {
		areq := httptest.NewRequest(http.MethodGet, asset, nil)
		arec := httptest.NewRecorder()
		h.ServeHTTP(arec, areq)
		if arec.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want 200", asset, arec.Code)
		}
		if arec.Body.Len() == 0 {
			t.Errorf("GET %s returned empty body", asset)
		}
	}
}

func TestLivePGHome(t *testing.T) {
	dsn := platform.DefaultDSN()
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN / DATABASE_URL not set; skipping live PG test")
	}

	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	dbCounts, err := oracle2.QueryEntityCounts(ctx, pool)
	if err != nil {
		t.Fatalf("QueryEntityCounts: %v", err)
	}

	h := platform.NewRouter(pool, Routes())
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	semtest.AssertNavLinks(t, doc, render.NavLinks())

	// Verify rendered counts match PG entities table
	doc.Find(".kindgrid .kindcard").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		kcount := strings.TrimSpace(s.Find(".kcount").Text())
		for _, spec := range indexKinds {
			if spec.href == href {
				if n, ok := dbCounts[spec.kind]; ok {
					want := render.FormatInt(n) + " records in this build"
					if kcount != want {
						t.Errorf("live PG card %s = %q, want %q", spec.kind, kcount, want)
					}
				} else if kcount != "not available in this build" {
					t.Errorf("live PG card %s = %q, want 'not available in this build'", spec.kind, kcount)
				}
			}
		}
	})

	counts := semtest.MeasureHTML(body)
	if err := semtest.CheckBudget(counts, 235, 0); err != nil {
		t.Fatalf("live PG home density budget failed: %v (counts=%+v)", err, counts)
	}
}
