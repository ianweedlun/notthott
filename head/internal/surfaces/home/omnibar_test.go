package home

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func renderHomeHTML(t *testing.T) string {
	t.Helper()
	cards := buildKindCards(map[string]int64{
		"quest":  6362,
		"item":   27165,
		"npc":    15816,
		"object": 14716,
	})
	var buf bytes.Buffer
	if err := HomePage(render.PageMeta{Title: "Home", Build: "1.60.1.71619"}, cards).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render HomePage: %v", err)
	}
	return buf.String()
}

func TestHomeOmnibarBothBars(t *testing.T) {
	body := renderHomeHTML(t)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse HomePage HTML: %v", err)
	}

	// 1. Both bars wired: navbar + hero, distinct listbox IDs.
	wraps := doc.Find("[data-omni]")
	if wraps.Length() != 2 {
		t.Fatalf("[data-omni] wrappers = %d, want 2 (navbar + hero)", wraps.Length())
	}
	seenDropIDs := map[string]bool{}
	doc.Find(`input[role="combobox"]`).Each(func(_ int, input *goquery.Selection) {
		controls, _ := input.Attr("aria-controls")
		if controls == "" {
			t.Errorf("combobox missing aria-controls")
			return
		}
		if seenDropIDs[controls] {
			t.Errorf("duplicate aria-controls listbox id %q", controls)
		}
		seenDropIDs[controls] = true
		for attr, want := range map[string]string{
			"aria-haspopup":     "listbox",
			"aria-autocomplete": "list",
			"aria-expanded":     "false",
		} {
			if got, _ := input.Attr(attr); got != want {
				t.Errorf("input %s = %q, want %q", attr, got, want)
			}
		}
	})
	if len(seenDropIDs) != 2 {
		t.Errorf("distinct combobox listbox ids = %d, want 2", len(seenDropIDs))
	}
	for id := range seenDropIDs {
		drop := doc.Find(`[id="` + id + `"][role="listbox"]`)
		if drop.Length() != 1 {
			t.Errorf("listbox #%s count = %d, want 1", id, drop.Length())
			continue
		}
		if strings.TrimSpace(drop.Text()) != "" || drop.Children().Length() != 0 {
			t.Errorf("SSR listbox #%s must be empty so reading words do not rise", id)
		}
		style, _ := drop.Attr("style")
		if !strings.Contains(style, "display:none") {
			t.Errorf("SSR listbox #%s style = %q, want display:none", id, style)
		}
		for _, want := range []string{"position:absolute", "top:", "left:0", "right:0", "z-index:", "background-color:#181a1f"} {
			if !strings.Contains(style, want) {
				t.Errorf("SSR listbox #%s style %q missing %q", id, style, want)
			}
		}
		if wcls, _ := drop.Parent().Attr("class"); !strings.Contains(wcls, "relative") {
			t.Errorf("listbox #%s parent class %q missing relative positioning context", id, wcls)
		}
	}

	// 2. No duplicate IDs anywhere on `/`.
	idCounts := map[string]int{}
	doc.Find("[id]").Each(func(_ int, s *goquery.Selection) {
		id, _ := s.Attr("id")
		idCounts[id]++
	})
	for id, n := range idCounts {
		if n > 1 {
			t.Errorf("duplicate id %q count = %d", id, n)
		}
	}

	// 3. Native form-submit + chip href fallback without JS.
	if doc.Find(`form.omni[action="/search"] input[name="q"]`).Length() != 1 {
		t.Errorf("hero form.omni[action=/search] input[name=q] missing")
	}
	doc.Find(".ex[data-q]").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		if href == "" {
			t.Errorf("example chip data-q=%q missing href fallback", a.AttrOr("data-q", ""))
		}
	})

	// 4. Embedded preview script present and DOM-safe.
	scriptOK := false
	doc.Find("script:not([src])").Each(func(_ int, s *goquery.Selection) {
		txt := s.Text()
		if strings.Contains(txt, "/api/v1/search") {
			scriptOK = true
		}
		if strings.Contains(txt, "inner"+"HTML") {
			t.Errorf("omnibar script uses innerHTML")
		}
	})
	if !scriptOK {
		t.Errorf("embedded /api/v1/search preview script missing")
	}

	// 5. Reading density unchanged budget ceiling (235 words).
	counts := semtest.MeasureHTML(body)
	t.Logf("home omnibar density counts: %+v", counts)
	if err := semtest.CheckBudget(counts, 235, 0); err != nil {
		t.Fatalf("home density budget failed: %v (counts=%+v)", err, counts)
	}
}
