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

// TestDataVersionChromeCopy pins fresh-eyes chrome copy: the top-right build
// chip and the mobile drawer group read "Data version", the drawer rows show
// clean game build / Verified facts text without provenance captions, and the
// top-level What's new link still precedes Classes.
func TestDataVersionChromeCopy(t *testing.T) {
	var b strings.Builder
	if err := Shell(PageMeta{Title: "Chrome copy", Build: "1.60.1.71619", StatementCount: 893134}).Render(context.Background(), &b); err != nil {
		t.Fatalf("render Shell: %v", err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(b.String()))
	if err != nil {
		t.Fatalf("parse Shell: %v", err)
	}
	summary := doc.Find("details.build-drawer > summary.build-chip")
	if summary.Length() != 1 {
		t.Fatalf("summary.build-chip count = %d, want 1", summary.Length())
	}
	if got := strings.TrimSpace(summary.Text()); got != "Data version" {
		t.Errorf("top-right chip summary = %q, want Data version", got)
	}
	drawerText := strings.Join(strings.Fields(doc.Find("details.build-drawer").Text()), " ")
	for _, want := range []string{"Build", "1.60.1.71619", "Verified facts", "893,134"} {
		if !strings.Contains(drawerText, want) {
			t.Errorf("build drawer missing %q (got %q)", want, drawerText)
		}
	}
	for _, gone := range []string{"shown per record, behind each row", "Statements", "Sources shown", "shown on each entry", "layer", "world:", "origin"} {
		if strings.Contains(drawerText, gone) {
			t.Errorf("build drawer still contains retired copy %q", gone)
		}
	}

	// Mobile drawer group label and body wording.
	groups := []string{}
	doc.Find("nav details.nav-menu-details .navdrawer-group").Each(func(_ int, s *goquery.Selection) {
		groups = append(groups, strings.TrimSpace(s.Text()))
	})
	foundDataVersion := false
	for _, g := range groups {
		if g == "Data version" {
			foundDataVersion = true
		}
		if g == "Details" {
			t.Errorf("mobile drawer still carries a Details group label")
		}
	}
	if !foundDataVersion {
		t.Errorf("mobile drawer groups = %v, want a Data version group", groups)
	}
	mobileBody := strings.Join(strings.Fields(doc.Find("[data-navdrawer-details]").Text()), " ")
	for _, want := range []string{"Build", "1.60.1.71619", "Verified facts", "893,134"} {
		if !strings.Contains(mobileBody, want) {
			t.Errorf("mobile data version body missing %q (got %q)", want, mobileBody)
		}
	}
	for _, gone := range []string{"Sources shown", "shown on each entry", "layer", "world:"} {
		if strings.Contains(mobileBody, gone) {
			t.Errorf("mobile data version body still contains provenance copy %q", gone)
		}
	}
	if footerText := doc.Find("footer").Text(); !strings.Contains(footerText, FooterDisclaimer) {
		t.Errorf("footer missing FooterDisclaimer")
	}

	// Direct top-level What's new link before Classes must stay.
	bar := doc.Find("nav .nav-bar-links")
	first := bar.Children().First()
	if href, _ := first.Attr("href"); href != "/whats-new" {
		t.Errorf("first top-level nav item = %q, want /whats-new", href)
	}
	if bar.Children().Length() < 2 {
		t.Errorf("top-level nav item count = %d, want >= 2", bar.Children().Length())
	} else if cls, _ := bar.Children().Eq(1).Attr("class"); !strings.Contains(cls, "nav-classes") {
		t.Errorf("second top-level nav item class = %q, want nav-classes", cls)
	}
}

func TestMobileNavMenuAndFooterDisclosure(t *testing.T) {
	var b strings.Builder
	if err := Shell(PageMeta{Title: "Chrome test", Build: "1.60.1.71619"}).Render(context.Background(), &b); err != nil {
		t.Fatalf("render Shell: %v", err)
	}
	body := b.String()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse Shell: %v", err)
	}

	// Single mobile Menu <details>, closed by default, with every primary nav
	// destination rendered inside its panel.
	menu := doc.Find("nav details.nav-menu-details")
	if menu.Length() != 1 {
		t.Fatalf("details.nav-menu-details count = %d, want 1", menu.Length())
	}
	if _, open := menu.Attr("open"); open {
		t.Errorf("mobile Menu <details> must be closed by default")
	}
	if got := strings.TrimSpace(menu.ChildrenFiltered("summary").Text()); got != "Menu" {
		t.Errorf("mobile Menu summary = %q, want Menu", got)
	}
	menuHrefs := map[string]bool{}
	menu.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		h, _ := s.Attr("href")
		menuHrefs[h] = true
	})
	wantMenu := []string{"/search"}
	for _, c := range ClassNavItems() {
		wantMenu = append(wantMenu, c.Href)
	}
	for _, g := range DatabaseGroups() {
		for _, l := range g.Links {
			wantMenu = append(wantMenu, l.Href)
		}
	}
	for _, l := range DataAPILinks() {
		wantMenu = append(wantMenu, l.Href)
	}
	for _, href := range wantMenu {
		if !menuHrefs[href] {
			t.Errorf("mobile Menu missing link %q", href)
		}
	}
	// Desktop bar carries the three dropdowns and no redundant standalone
	// Search anchor next to the omnibar.
	desktop := doc.Find("nav .nav-bar-links")
	if got := desktop.Find("details.nav-classes, details.nav-database, details.nav-dataapi").Length(); got != 3 {
		t.Errorf("desktop nav dropdown count = %d, want 3", got)
	}
	if got := desktop.Find(`a[href="/search"]`).Length(); got != 0 {
		t.Errorf("desktop nav still renders standalone Search link (%d)", got)
	}

	// Footer sitemap sits behind one closed "Browse all sections" disclosure;
	// every footer surface link stays in the DOM, and the trust line stays
	// visible outside the disclosure.
	fdetails := doc.Find("footer details.footer-surfaces-details")
	if fdetails.Length() != 1 {
		t.Fatalf("footer details.footer-surfaces-details count = %d, want 1", fdetails.Length())
	}
	if _, open := fdetails.Attr("open"); open {
		t.Errorf("footer sections disclosure must be closed by default")
	}
	if got := strings.TrimSpace(fdetails.ChildrenFiltered("summary").Text()); !strings.Contains(got, "Browse all sections") {
		t.Errorf("footer disclosure summary = %q, want Browse all sections", got)
	}
	footerLinks := FooterLinks()
	if got := fdetails.Find("ul.footer-flat a[href]").Length(); got != len(footerLinks) {
		t.Errorf("footer disclosure link count = %d, want %d", got, len(footerLinks))
	}
	trustIdx := strings.Index(body, "Computed from game data — nothing made up.")
	if trustIdx < 0 {
		t.Errorf("footer trust line missing from HTML")
	}
	if strings.Contains(body, "Deterministic answers only") {
		t.Errorf("footer still renders the retired 'Deterministic answers only.' line")
	}
	if openIdx := strings.Index(body, `<details class="footer-surfaces-details">`); openIdx < 0 || trustIdx < openIdx {
		t.Errorf("trust line must follow the footer sections disclosure")
	}
}
