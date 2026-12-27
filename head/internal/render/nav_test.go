package render

import (
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestIntentNavAndFooterContract(t *testing.T) {
	var b strings.Builder
	if err := Shell(PageMeta{Title: "Nav test", Build: "1.60.1.71619"}).Render(context.Background(), &b); err != nil {
		t.Fatalf("render Shell: %v", err)
	}
	body := b.String()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse Shell: %v", err)
	}

	// Mirror semtest.AssertNavLinks: every NavLinks() item must exist in a
	// nav <a> with exact matching label.
	got := map[string]string{}
	doc.Find("nav a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		got[href] = strings.TrimSpace(s.Text())
	})
	for _, item := range NavLinks() {
		lbl, ok := got[item.Href]
		if !ok {
			t.Errorf("NavLinks href %q missing from nav <a>", item.Href)
			continue
		}
		if lbl != item.Label {
			t.Errorf("nav link %q label = %q, want %q", item.Href, lbl, item.Label)
		}
	}

	// 9 classes with icon + name linking to T4b hubs.
	classesMenu := doc.Find(`details.nav-classes`)
	rows := classesMenu.Find("a.navclass-row")
	if rows.Length() != 9 {
		t.Fatalf("classes menu rows = %d, want 9", rows.Length())
	}
	for i, c := range ClassNavItems() {
		r := rows.Eq(i)
		href, _ := r.Attr("href")
		if href != c.Href || strings.TrimSpace(r.Text()) != c.Name {
			t.Errorf("class row %d = href %q text %q, want %q / %q", i, href, r.Text(), c.Href, c.Name)
		}
		img := r.Find("svg")
		if img.Length() != 1 {
			t.Errorf("class row %s missing svg icon", c.Name)
		}
	}

	// Database menu has 4 intent groups and 22px icons on every row.
	dbGroups := doc.Find(`details.nav-database .navgroup`)
	if dbGroups.Length() != 4 {
		t.Fatalf("database groups = %d, want 4", dbGroups.Length())
	}
	doc.Find(`details.nav-database a.navrow-link`).Each(func(i int, s *goquery.Selection) {
		ic := s.Find("svg.navrow-ic")
		if ic.Length() != 1 {
			t.Errorf("database row %d missing svg icon", i)
			return
		}
		if w, _ := ic.Attr("width"); w != "22" {
			t.Errorf("database row %d icon width = %q, want 22", i, w)
		}
	})

	// Footer flat links cover every public surface path (logo covers /).
	footerHrefs := map[string]bool{}
	doc.Find("footer a[href]").Each(func(_ int, s *goquery.Selection) {
		h, _ := s.Attr("href")
		footerHrefs[h] = true
	})
	for _, p := range PublicSurfacePaths() {
		if footerHrefs[p] {
			continue
		}
		if _, inNav := got[p]; inNav {
			continue
		}
		t.Errorf("public surface %q not linked in nav or footer", p)
	}

	// No sub-12px literal classes or styles in shell.
	if strings.Contains(body, "text-[11px]") || strings.Contains(body, "font-size:11px") {
		t.Errorf("shell contains sub-12px font declaration")
	}
}
