package render

import (
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/a-h/templ"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func renderCleanUIToString(t *testing.T, ctx context.Context, renderFn func(*strings.Builder) error) string {
	t.Helper()
	var b strings.Builder
	if err := renderFn(&b); err != nil {
		t.Fatalf("render component: %v", err)
	}
	return b.String()
}

func TestCleanUIPageProvFooterAndDrawerRenderEmpty(t *testing.T) {
	row := oracle2.FieldRow{
		Property:       "name",
		ValueJSON:      `"Sword"`,
		Layer:          "world:questie",
		StatementCount: 3,
	}
	for _, mode := range []struct {
		name string
		ctx  context.Context
	}{
		{"with collector", WithPageProvCollector(context.Background())},
		{"without collector", context.Background()},
	} {
		t.Run(mode.name, func(t *testing.T) {
			foot := renderCleanUIToString(t, mode.ctx, func(b *strings.Builder) error {
				return PageProvFooter().Render(mode.ctx, b)
			})
			if foot != "" {
				t.Errorf("PageProvFooter() output = %q, want empty string", foot)
			}
			drawer := renderCleanUIToString(t, mode.ctx, func(b *strings.Builder) error {
				return ProvenanceDrawer(row, nil).Render(mode.ctx, b)
			})
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(drawer))
			if err != nil {
				t.Fatalf("parse drawer HTML: %v", err)
			}
			if strings.TrimSpace(drawer) != "" || doc.Find("details.prov-drawer").Length() != 0 {
				t.Errorf("ProvenanceDrawer() output = %q, want empty (0 details.prov-drawer)", drawer)
			}
		})
	}
}

func TestCleanUIShellWithCollectedProvOmitsChromeKeepsCredits(t *testing.T) {
	ctx := WithPageProvCollector(context.Background())
	CollectPageProv(ctx, oracle2.FieldRow{
		Property:       "damage",
		ValueJSON:      `"5"`,
		Layer:          "world:questie",
		StatementCount: 2,
	}, nil)
	CollectPageProvExtra(ctx, "extra-prov", templ.Raw(`<span>world:questie conflict (2)</span>`))
	// Collectors remain nil-safe and functional without panicking.
	if !HasPageProvCollector(ctx) {
		t.Fatal("expected HasPageProvCollector true after WithPageProvCollector")
	}

	inner := templ.Raw(`<div id="clean-body-content">Clean body</div>`)
	shellHTML := renderCleanUIToString(t, ctx, func(b *strings.Builder) error {
		return Shell(PageMeta{Title: "Clean UI", Build: "1.60.1.71619", StatementCount: 893134}).Render(templ.WithChildren(ctx, inner), b)
	})
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(shellHTML))
	if err != nil {
		t.Fatalf("parse Shell HTML: %v", err)
	}
	if doc.Find("#clean-body-content").Length() != 1 {
		t.Errorf("Shell children body content missing from rendered Shell")
	}
	summaryProv := 0
	doc.Find("summary").Each(func(_ int, s *goquery.Selection) {
		if strings.EqualFold(strings.TrimSpace(s.Text()), "Provenance") {
			summaryProv++
		}
	})
	if summaryProv != 0 {
		t.Errorf("Shell rendered %d <summary>Provenance</summary>, want 0", summaryProv)
	}
	if got := doc.Find("[data-page-prov-footer]").Length(); got != 0 {
		t.Errorf("Shell data-page-prov-footer count = %d, want 0", got)
	}
	if got := doc.Find("details.prov-drawer").Length(); got != 0 {
		t.Errorf("Shell details.prov-drawer count = %d, want 0", got)
	}
	credits := doc.Find("footer a[href='/developers']")
	if credits.Length() == 0 || !strings.Contains(credits.First().Text(), "Legal & credits") {
		t.Errorf("Shell footer missing Legal & credits link to /developers (got %v)", credits.Length())
	}
	footerText := doc.Find("footer").Text()
	for _, bad := range []string{"world:questie", "conflict (", "layer"} {
		if strings.Contains(footerText, bad) {
			t.Errorf("Shell footer leaks provenance string %q: %q", bad, footerText)
		}
	}
}
