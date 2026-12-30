package render

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// TestWhatsNewTopLevelBeforeClasses pins the owner-requested header IA: the
// "What's new" link is its own top-level header link immediately before the
// Classes dropdown (not inside any <details>), is gone from the Database
// dropdown, and appears exactly once in the mobile Menu drawer before the
// Classes group.
func TestWhatsNewTopLevelBeforeClasses(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := Shell(PageMeta{Title: "Test", Build: "1.60.1.71619"}).Render(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatal(err)
	}

	// 1. Desktop bar: direct child anchor of .nav-bar-links, exactly once,
	// immediately followed by the Classes dropdown <details>.
	navBar := doc.Find("nav .nav-bar-links")
	topLink := navBar.ChildrenFiltered(`a[href="/whats-new"]`)
	if topLink.Length() != 1 {
		t.Fatalf(".nav-bar-links direct child a[href=\"/whats-new\"] count = %d, want 1", topLink.Length())
	}
	if got := strings.TrimSpace(topLink.Text()); got != "What's new" {
		t.Errorf("top-level What's new link text = %q, want %q", got, "What's new")
	}
	next := topLink.Next()
	if !next.Is("details.nav-classes") {
		t.Fatalf("next element sibling of What's new = %q, want details.nav-classes", goquery.NodeName(next))
	}
	if got := strings.TrimSpace(next.ChildrenFiltered("summary").Text()); !strings.HasPrefix(got, "Classes") {
		t.Errorf("next <details> summary text = %q, want prefix Classes", got)
	}

	// 2. The Database <details> (identified by its summary text) carries zero
	// /whats-new anchors while keeping the rest of its link rows.
	dbDetails := doc.Find("nav details").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.HasPrefix(strings.TrimSpace(s.ChildrenFiltered("summary").Text()), "Database")
	})
	if dbDetails.Length() != 1 {
		t.Fatalf("nav details with Database summary count = %d, want 1", dbDetails.Length())
	}
	if got := dbDetails.Find(`a[href="/whats-new"]`).Length(); got != 0 {
		t.Errorf("Database dropdown contains %d a[href=\"/whats-new\"] links, want 0", got)
	}
	if got := dbDetails.Find("a[href]").Length(); got < 15 {
		t.Errorf("Database dropdown has %d a[href] links, want >= 15 remaining", got)
	}

	// 3. Mobile Menu drawer: exactly one /whats-new link and it precedes the
	// Classes navdrawer-group div in document order.
	mobile := doc.Find("nav details.nav-menu-details")
	if mobile.Length() != 1 {
		t.Fatalf("nav details.nav-menu-details count = %d, want 1", mobile.Length())
	}
	if got := mobile.Find(`a[href="/whats-new"]`).Length(); got != 1 {
		t.Fatalf("mobile Menu a[href=\"/whats-new\"] count = %d, want 1", got)
	}
	panel := mobile.Find(".nav-menu-panel")
	linkIdx, classesIdx := -1, -1
	panel.Children().Each(func(i int, s *goquery.Selection) {
		if s.Is(`a[href="/whats-new"]`) {
			linkIdx = i
		}
		if s.Is("div.navdrawer-group") && strings.TrimSpace(s.Text()) == "Classes" {
			classesIdx = i
		}
	})
	if linkIdx < 0 {
		t.Errorf("mobile Menu panel missing direct a[href=\"/whats-new\"] child")
	}
	if classesIdx < 0 {
		t.Errorf("mobile Menu panel missing Classes navdrawer-group div")
	}
	if linkIdx >= 0 && classesIdx >= 0 && linkIdx > classesIdx {
		t.Errorf("mobile What's new link index %d must precede Classes group index %d", linkIdx, classesIdx)
	}
}
