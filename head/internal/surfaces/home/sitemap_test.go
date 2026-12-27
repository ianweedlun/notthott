package home

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestSitemapXMLRouteAndContent(t *testing.T) {
	foundXML := false
	for _, rt := range Routes() {
		if rt.Pattern == "/sitemap-pages.xml" {
			foundXML = true
		}
	}
	if !foundXML {
		t.Fatal("Routes() missing /sitemap-pages.xml")
	}

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19073/sitemap-pages.xml", nil)
	rec := httptest.NewRecorder()
	handleSitemapXML(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/sitemap-pages.xml status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "xml") {
		t.Errorf("content-type = %q", ct)
	}
	var set struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(rec.Body.Bytes(), &set); err != nil {
		t.Fatalf("xml unmarshal: %v", err)
	}
	locs := map[string]bool{}
	for _, u := range set.URLs {
		locs[u.Loc] = true
	}
	for _, p := range render.PublicSurfacePaths() {
		want := "http://127.0.0.1:19073" + p
		if !locs[want] {
			t.Errorf("sitemap XML missing loc %q", want)
		}
	}
}

func TestSitemapHTMLLinksAndFloor(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19073/sitemap", nil)
	rec := httptest.NewRecorder()
	handleSitemapPage(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/sitemap status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	hrefs := map[string]bool{}
	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		h, _ := s.Attr("href")
		hrefs[h] = true
	})
	for _, p := range render.PublicSurfacePaths() {
		if !hrefs[p] {
			t.Errorf("HTML sitemap missing link href %q", p)
		}
	}
	if strings.Contains(body, "text-[11px]") {
		t.Error("sitemap contains sub-12px class")
	}
	c := semtest.MeasureHTML(body)
	if err := semtest.CheckBudget(c, 800, 0); err != nil {
		t.Errorf("sitemap density over 800: %+v", c)
	}
}
