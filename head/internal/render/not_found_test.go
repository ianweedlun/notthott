package render

import (
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestNotFoundPageRendersInsideShell(t *testing.T) {
	meta := NewNotFoundPageMeta()
	if meta.DocumentTitle() != "Page not found — Notthott" {
		t.Errorf("DocumentTitle = %q, want %q", meta.DocumentTitle(), "Page not found — Notthott")
	}
	raw := houseTestRender(t, NotFoundPage(meta))
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse HTML: %v", err)
	}
	if doc.Find("title").Text() != "Page not found — Notthott" {
		t.Errorf("<title> = %q", doc.Find("title").Text())
	}
	if got := doc.Find(".sp > main#main-content").Length(); got != 1 {
		t.Errorf(".sp > main#main-content count = %d, want 1", got)
	}
	if got := doc.Find("nav.site-nav").Length(); got != 1 {
		t.Errorf("nav.site-nav count = %d, want 1", got)
	}
	if got := doc.Find("footer a[href='/developers']").Length(); got == 0 {
		t.Errorf("footer missing Legal & credits link")
	}
	if !strings.Contains(raw, houseStyleMarker) {
		t.Errorf("missing HouseStyle marker")
	}
	h1 := doc.Find("h1")
	if h1.Length() != 1 || strings.TrimSpace(h1.Text()) != "Page not found" {
		t.Errorf("h1 = %q (count %d), want single Page not found", h1.Text(), h1.Length())
	}
	// No eyebrow/label above h1.
	if prev := h1.Prev(); prev.Length() != 0 {
		t.Errorf("unexpected element above h1: %s", goquery.NodeName(prev))
	}
	if got := doc.Find(`main form[action="/search"] input[name="q"]`).Length(); got != 1 {
		t.Errorf("search input[name=q] count = %d, want 1", got)
	}
	for _, href := range []string{"/items", "/spells", "/quests", "/npcs", "/dungeons", "/zones", "/"} {
		if doc.Find(`main a[href="`+href+`"]`).Length() != 1 {
			t.Errorf("link %q count mismatch", href)
		}
	}
	if got := doc.Find("[data-omni]").Length(); got != 1 {
		t.Errorf("[data-omni] count = %d, want 1", got)
	}
	if got := doc.Find(`[id="nav-omni-listbox"]`).Length(); got != 1 {
		t.Errorf("#nav-omni-listbox count = %d, want 1", got)
	}
	ids := map[string]bool{}
	doc.Find("[id]").Each(func(_ int, s *goquery.Selection) { ids[s.AttrOr("id", "")] = true })
	doc.Find(`a[href^="#"]`).Each(func(_ int, s *goquery.Selection) {
		href := s.AttrOr("href", "")
		if len(href) > 1 && !ids[href[1:]] {
			t.Errorf("unresolved anchor href %q", href)
		}
	})
	for _, banned := range []string{"prov-drawer", "PageProvFooter", "conflict ("} {
		if strings.Contains(raw, banned) {
			t.Errorf("unexpected provenance chrome marker %q", banned)
		}
	}
}

func TestShellWhatsNewPrefixActiveAndSpellDropdownGold(t *testing.T) {
	for _, title := range []string{"What's new", "What's new in Forever 1.60"} {
		rec := houseTestRender(t, Shell(PageMeta{Title: title}))
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec))
		if err != nil {
			t.Fatal(err)
		}
		sel := doc.Find(`.nav-bar-links a[href="/whats-new"].on[aria-current="page"]`)
		if sel.Length() != 1 {
			t.Errorf("Title %q: active What's new link count = %d, want 1", title, sel.Length())
		}
	}
	rec := houseTestRender(t, Shell(PageMeta{Title: "Items"}))
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec))
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.Find(`.nav-bar-links a[href="/whats-new"].on`).Length(); got != 0 {
		t.Errorf("non-What's new page active link count = %d, want 0", got)
	}
	if !strings.Contains(rec, "name.style.color = '#e3c794'") || strings.Contains(rec, "#8fb3e8") {
		t.Errorf("dropdown spell color must be Night #e3c794 and legacy #8fb3e8 absent")
	}
	// Shell renders cleanly via context as well.
	var sb strings.Builder
	if err := Shell(NewNotFoundPageMeta()).Render(context.Background(), &sb); err != nil {
		t.Fatalf("Shell render err: %v", err)
	}
}
