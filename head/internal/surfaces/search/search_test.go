package search

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

type mockQuerier struct {
	resp oracle2.SearchResponse
}

func (m mockQuerier) QueryBuildMeta(_ context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 380319}, nil
}

func (m mockQuerier) SearchEntities(_ context.Context, query, kindFilter string, limit int) (oracle2.SearchResponse, error) {
	r := m.resp
	r.Query = query
	r.KindFilter = kindFilter
	return r, nil
}

func TestSearchSurfaceOffline(t *testing.T) {
	q4 := 5
	mq := mockQuerier{
		resp: oracle2.SearchResponse{
			LiveKinds: []string{"item", "quest", "npc", "object"},
			Hits: []oracle2.SearchHit{
				{Kind: "item", ID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker", Quality: &q4, IconID: 135349, Tier: 4, Href: "/items/19019"},
				{Kind: "npc", ID: "50", Name: "Thunder Guard", Tier: 2, Href: "/npcs/50"},
			},
		},
	}

	router := platform.NewRouter(nil, Routes())

	req := httptest.NewRequest(http.MethodGet, "/search?q=19019", nil)
	req = req.WithContext(WithQuerier(req.Context(), mq))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	if doc.Find("form[action='/search']").Length() == 0 {
		t.Fatal("missing JS-off GET form")
	}
	linkText := doc.Find("a[href='/items/19019']").First().Text()
	if linkText != "[Thunderfury, Blessed Blade of the Windseeker]" {
		t.Fatalf("expected bracket link, got %q", linkText)
	}
	if doc.Find("img[src='/icons/135349.png']").Length() != 2 {
		t.Fatal("expected icon img for item 19019 once in each view (Grouped + Ranked)")
	}
	if got := doc.Find("section.gsec img[src='/icons/135349.png']").Length(); got != 1 {
		t.Fatalf("expected 1 grouped-view icon img for item 19019, got %d", got)
	}
	if got := doc.Find("table.search-results img[src='/icons/135349.png']").Length(); got != 1 {
		t.Fatalf("expected 1 ranked-view icon img for item 19019, got %d", got)
	}

	// HX fragment request
	hxReq := httptest.NewRequest(http.MethodGet, "/search?q=19019", nil)
	hxReq.Header.Set("HX-Request", "true")
	hxReq = hxReq.WithContext(WithQuerier(hxReq.Context(), mq))
	hxRec := httptest.NewRecorder()
	router.ServeHTTP(hxRec, hxReq)
	if hxRec.Code != http.StatusOK {
		t.Fatalf("hx status=%d", hxRec.Code)
	}
	if strings.Contains(hxRec.Body.String(), "<!DOCTYPE html>") {
		t.Fatal("HX fragment should not render full shell")
	}
}

func TestSearchSurfaceRejectsNULQuery(t *testing.T) {
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, "/search?q=%00", nil)
	req = req.WithContext(WithQuerier(req.Context(), mockQuerier{}))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400 (body: %s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "invalid_query") {
		t.Fatalf("body missing invalid_query: %s", rec.Body.String())
	}
}

func TestSearchSurfaceLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG search surface test")
	}
	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	router := platform.NewRouter(pool, Routes())
	req := httptest.NewRequest(http.MethodGet, "/search?q=thunderfury", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "[Thunderfury, Blessed Blade of the Windseeker]") {
		t.Fatal("expected Thunderfury bracket link in live /search response")
	}
}
