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
	counts map[string]int64
	meta   oracle2.BuildMeta
}

func (m mockQuerier) QueryEntityCounts(context.Context) (map[string]int64, error) {
	return m.counts, nil
}

func (m mockQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return m.meta, nil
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
		},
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
	if got := strings.TrimSpace(doc.Find("h1.hero-h").Text()); !strings.Contains(got, "Don’t search.") || !strings.Contains(got, "Ask.") {
		t.Errorf("hero-h = %q, want Don’t search. Ask.", got)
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
	wantCards := map[string]string{
		"Quests":   "6,362 records in this build",
		"Spells":   "not available in this build",
		"Items":    "27,165 records in this build",
		"NPCs":     "15,816 records in this build",
		"Objects":  "14,716 records in this build",
		"Zones":    "not available in this build",
		"Dungeons": "not available in this build",
		"Sets":     "not available in this build",
	}
	gotCards := make(map[string]string)
	doc.Find(".kindgrid .kindcard").Each(func(_ int, s *goquery.Selection) {
		k := strings.TrimSpace(s.Find(".kname").Text())
		v := strings.TrimSpace(s.Find(".kcount").Text())
		gotCards[k] = v
	})
	if len(gotCards) != len(wantCards) {
		t.Fatalf("kindcard count = %d, want %d (%v)", len(gotCards), len(wantCards), gotCards)
	}
	for k, want := range wantCards {
		if got := gotCards[k]; got != want {
			t.Errorf("kindcard %q = %q, want %q", k, got, want)
		}
	}

	// 5. JS-off raw HTML content completeness
	semtest.AssertRawContainsAll(t, body,
		`href="/static/app.css"`,
		`src="/static/htmx.min.js"`,
		"Search covers items, spells, quests, NPCs, vendors, trainers, and objects by name or ID, or ask a question.",
		"who sells coarse thread?",
		"who teaches Frostbolt rank 1?",
		"27,165 records in this build",
		"Deterministic answers only",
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
