package render

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func renderShellString(t *testing.T) string {
	t.Helper()
	var buf strings.Builder
	err := Shell(PageMeta{Title: "Omnibar Test", Build: "1.60.1.71619"}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("render Shell: %v", err)
	}
	return buf.String()
}

func TestShellOmnibarMarkup(t *testing.T) {
	body := renderShellString(t)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse Shell HTML: %v", err)
	}

	// Every id on the page must be unique.
	seenIDs := map[string]int{}
	doc.Find("[id]").Each(func(_ int, s *goquery.Selection) {
		id, _ := s.Attr("id")
		seenIDs[id]++
	})
	for id, n := range seenIDs {
		if n > 1 {
			t.Errorf("duplicate id %q appears %d times", id, n)
		}
	}

	// Navbar omnibar wrapper + combobox/listbox wiring.
	wrap := doc.Find("[data-omni]")
	if wrap.Length() == 0 {
		t.Fatalf("no [data-omni] omnibar wrapper rendered")
	}
	navWrap := doc.Find(".navomniwrap[data-omni]")
	if navWrap.Length() != 1 {
		t.Fatalf(".navomniwrap[data-omni] count = %d, want 1", navWrap.Length())
	}
	form := navWrap.Find(`form[method="get"][action="/search"]`)
	if form.Length() != 1 {
		t.Fatalf("navbar native fallback form[method=get][action=/search] count = %d, want 1", form.Length())
	}
	input := form.Find(`input[name="q"]`)
	if input.Length() != 1 {
		t.Fatalf("navbar input[name=q] count = %d, want 1", input.Length())
	}
	for attr, want := range map[string]string{
		"role":              "combobox",
		"aria-haspopup":     "listbox",
		"aria-autocomplete": "list",
		"aria-expanded":     "false",
	} {
		if got, _ := input.Attr(attr); got != want {
			t.Errorf("navbar input %s = %q, want %q", attr, got, want)
		}
	}
	controls, _ := input.Attr("aria-controls")
	if controls == "" {
		t.Fatalf("navbar input missing aria-controls")
	}
	drop := navWrap.Find(`[role="listbox"]`)
	if drop.Length() != 1 {
		t.Fatalf("navbar [role=listbox] count = %d, want 1", drop.Length())
	}
	if got, _ := drop.Attr("id"); got != controls {
		t.Errorf("navbar listbox id = %q, want aria-controls %q", got, controls)
	}
	style, _ := drop.Attr("style")
	if !strings.Contains(style, "display:none") {
		t.Errorf("navbar listbox style = %q, want display:none", style)
	}
	// Listbox must float above page flow with an opaque background so opening
	// it never resizes the navbar form (app.css has no .omnidrop/.drop rules).
	for _, want := range []string{"position:absolute", "top:", "left:0", "right:0", "z-index:", "background-color:#181a1f"} {
		if !strings.Contains(style, want) {
			t.Errorf("navbar listbox style %q missing %q", style, want)
		}
	}
	if strings.TrimSpace(drop.Text()) != "" || drop.Children().Length() != 0 {
		t.Errorf("navbar SSR listbox must be empty, got html children=%d text=%q", drop.Children().Length(), drop.Text())
	}
	// Inline style on wrapper anchors dropdown without relying on missing CSS.
	// Tailwind `relative` utility class is present in compiled app.css.
	if cls, _ := navWrap.Attr("class"); !strings.Contains(cls, "relative") {
		t.Errorf("navbar wrapper class = %q, want relative positioning class", cls)
	}
}

func TestShellOmnibarScript(t *testing.T) {
	body := renderShellString(t)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse Shell HTML: %v", err)
	}
	// Inline script outside <main> keeps <main> JS-off clean.
	if doc.Find("main script").Length() != 0 {
		t.Errorf("unexpected script inside <main>")
	}
	var scripts []string
	doc.Find("script:not([src])").Each(func(_ int, s *goquery.Selection) {
		scripts = append(scripts, s.Text())
	})
	joined := strings.Join(scripts, "\n")
	if !strings.Contains(joined, "/api/v1/search") {
		t.Fatalf("embedded omnibar script missing /api/v1/search")
	}
	for _, needle := range []string{
		"isQuestion",
		"limit=8",
		"/ask?q=",
		"/search?q=",
		"document.createElement",
		"textContent",
		"aria-activedescendant",
		"View all search results",
		"No matches in this build.",
		"data-omni",
	} {
		if !strings.Contains(joined, needle) {
			t.Errorf("embedded script missing %q", needle)
		}
	}
	if strings.Contains(joined, "inner"+"HTML") {
		t.Errorf("embedded script must not use innerHTML")
	}

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Log("node not installed; skipping node --check syntax gate")
		return
	}
	jsPath := filepath.Join(t.TempDir(), "omnibar.js")
	if err := os.WriteFile(jsPath, []byte(joined), 0o600); err != nil {
		t.Fatalf("write extracted script: %v", err)
	}
	out, err := exec.Command(nodeBin, "--check", jsPath).CombinedOutput()
	if err != nil {
		t.Fatalf("node --check failed: %v\n%s", err, out)
	}
}
