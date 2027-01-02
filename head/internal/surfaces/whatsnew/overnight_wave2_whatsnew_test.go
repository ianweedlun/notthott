package whatsnew

import (
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestOvernightWave2WhatsNewIconPlaceholderFontFloor(t *testing.T) {
	var buf strings.Builder
	if err := WhatsNewStyles().Render(context.Background(), &buf); err != nil {
		t.Fatalf("render WhatsNewStyles: %v", err)
	}
	assertIconPlaceholderFont13(t, buf.String())

	setupEnv(t)
	h := newTestRouter(sampleQuerier())
	rec, _ := get(t, h, "/whats-new")
	if rec.Code != 200 {
		t.Fatalf("GET /whats-new status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	assertIconPlaceholderFont13(t, body)

	doc := semtest.ParseHTML(t, body)
	if doc.Find(".wn-icon-ph").Length() == 0 {
		t.Error("expected at least one .wn-icon-ph placeholder element on rendered /whats-new page")
	}
}

func assertIconPlaceholderFont13(t *testing.T, htmlText string) {
	t.Helper()
	doc := semtest.ParseHTML(t, htmlText)
	styles := doc.Find("style").Map(func(_ int, s *goquery.Selection) string { return s.Text() })
	if len(styles) == 0 {
		t.Fatal("rendered HTML contains no <style> block")
	}
	css := strings.Join(styles, "\n")

	var rule string
	found := false
	for _, line := range strings.Split(css, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, ".wn-icon-ph {") {
			openIdx := strings.Index(trimmed, "{")
			closeIdx := strings.Index(trimmed[openIdx:], "}")
			if closeIdx < 0 {
				t.Fatalf(".wn-icon-ph rule is unclosed in rendered stylesheet: %q", line)
			}
			rule = trimmed[openIdx+1 : openIdx+closeIdx]
			found = true
			break
		}
	}
	if !found {
		t.Fatal("rendered stylesheet missing standalone .wn-icon-ph rule")
	}
	norm := strings.ReplaceAll(rule, " ", "")
	if !strings.Contains(norm, "font-size:13px") {
		t.Errorf(".wn-icon-ph rule %q missing font-size:13px", rule)
	}
	if strings.Contains(rule, "11px") {
		t.Errorf(".wn-icon-ph rule %q still contains 11px", rule)
	}
}
