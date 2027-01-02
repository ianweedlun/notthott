package render

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/a-h/templ"
)

func houseTestRender(t *testing.T, comp templ.Component) string {
	t.Helper()
	var b strings.Builder
	if err := comp.Render(context.Background(), &b); err != nil {
		t.Fatalf("render component: %v", err)
	}
	return b.String()
}

func houseTestShellHTML(t *testing.T, meta PageMeta, inner string) (string, *goquery.Document) {
	t.Helper()
	ctx := context.Background()
	if inner != "" {
		ctx = templ.WithChildren(ctx, templ.Raw(inner))
	}
	var b strings.Builder
	if err := Shell(meta).Render(ctx, &b); err != nil {
		t.Fatalf("render Shell: %v", err)
	}
	raw := b.String()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse Shell HTML: %v", err)
	}
	return raw, doc
}

func houseTestCSSRule(css, selector string) string {
	// Find selector as one entry in a comma-separated rule selector list.
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	depth := 0
	start := 0
	for i := 0; i < len(css); i++ {
		switch css[i] {
		case '{':
			if depth == 0 {
				selPart := strings.TrimSpace(css[start:i])
				// Only flat selectors (skip @media wrappers by matching inner blocks via recursion below).
				if !strings.HasPrefix(selPart, "@") && selectorInList(selPart, selector) {
					if end := strings.IndexByte(css[i:], '}'); end >= 0 {
						return css[i : i+end+1]
					}
				}
			}
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
			if depth == 0 {
				start = i + 1
			}
		}
	}
	return ""
}

func selectorInList(selList, want string) bool {
	for _, s := range strings.Split(selList, ",") {
		if strings.TrimSpace(s) == want {
			return true
		}
	}
	return false
}

func TestHouseStyleRenderedAfterAppCSSAndNavChrome(t *testing.T) {
	raw, doc := houseTestShellHTML(t, PageMeta{Title: "House", Build: "1.60.1.71619"}, `<div id="house-test-body">Body</div>`)

	headStart := strings.Index(raw, "<head>")
	headEnd := strings.Index(raw, "</head>")
	if headStart < 0 || headEnd < 0 || headEnd <= headStart {
		t.Fatalf("Shell missing <head>...</head>")
	}
	head := raw[headStart:headEnd]

	idxApp := strings.Index(head, `href="/static/app.css"`)
	idxNav := strings.Index(head, "<style")
	// Locate NavChromeStyle's style block via its first rule selector and HouseStyle's opening block.
	navStyleIdx := strings.Index(head, "nav.site-nav {")
	houseStyleIdx := strings.Index(head, houseStyleMarker)
	if idxApp < 0 || navStyleIdx < 0 || idxNav < 0 || houseStyleIdx < 0 {
		t.Fatalf("head missing app.css link or chrome/house style blocks: app=%d nav=%d house=%d", idxApp, navStyleIdx, houseStyleIdx)
	}
	if !(idxApp < idxNav && idxNav < navStyleIdx && navStyleIdx < houseStyleIdx) {
		t.Errorf("style order in <head> must be app.css -> NavChromeStyle -> HouseStyle (got %d, %d, %d)", idxApp, navStyleIdx, houseStyleIdx)
	}
	if strings.Count(head, houseStyleMarker) != 1 {
		t.Errorf("HouseStyle marker count in head = %d, want 1", strings.Count(head, houseStyleMarker))
	}
	// HouseStyle() standalone renders its own <style> block and is a templ component.
	standalone := houseTestRender(t, HouseStyle())
	if !strings.HasPrefix(standalone, "<style") || !strings.HasSuffix(standalone, "</style>") || !strings.Contains(standalone, houseStyleMarker) {
		t.Errorf("HouseStyle() standalone output is not a <style> block containing house CSS")
	}
	// Rendered in Shell too, not just standalone.
	if doc.Find("head style").Length() < 2 {
		t.Errorf("expected at least 2 <style> blocks in <head>, got %d", doc.Find("head style").Length())
	}
	if doc.Find("html").AttrOr("data-theme", "") != "notthott" {
		t.Errorf("html data-theme = %q, want notthott", doc.Find("html").AttrOr("data-theme", ""))
	}

	css := houseStyleCSS
	for _, want := range []string{
		"--desk:#0c0a07",
		"--page:#201a14",
		"--page-2:#191410",
		"--gold-2:#e3c794",
		"--link:#e3c794",
		"--ox:#a33a22",
		"--serif: \"Source Serif 4\", Georgia, \"Times New Roman\", serif",
		"@font-face",
		`font-family: "Source Serif 4";`,
		`font-weight: 400 700;`,
		`font-style: normal;`,
		`font-display: swap;`,
		`src: url('/static/fonts/source-serif-4-latin.woff2') format('woff2');`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("houseStyleCSS missing %q", want)
		}
	}
	for _, sel := range []string{
		".sp .grid", ".sp .card", ".sp .kv", ".sp .stats", ".sp .filters", ".sp .pfoot",
		".sp .tabrail", ".sp .tab", ".sp .chips", ".sp .cols", ".sp .main", ".sp .margin",
	} {
		if !strings.Contains(css, sel) {
			t.Errorf("houseStyleCSS missing scoped selector %q", sel)
		}
	}

	// Body ground and sheet tokens in CSS.
	bodyRule := houseTestCSSRule(css, "body")
	if !strings.Contains(bodyRule, "background-color:var(--desk)") || !strings.Contains(bodyRule, "color:var(--ink)") {
		t.Errorf("body rule = %q, want --desk background and --ink text", bodyRule)
	}
	sheetRule := houseTestCSSRule(css, ".sp")
	for _, want := range []string{"max-width:1280px", "padding:26px 46px 24px 52px", "linear-gradient(180deg,var(--page),var(--page-2))", "border:1px solid var(--rule)", "border-radius:3px"} {
		if !strings.Contains(sheetRule, want) {
			t.Errorf(".sp sheet rule missing %q (rule %q)", want, sheetRule)
		}
	}
	if !strings.Contains(css, "@media (max-width:1000px)") {
		t.Errorf("houseStyleCSS missing <1000px responsive media block")
	}

	// No bare global table/h1/h2 visual selectors outside .sp scope.
	bareSelectorRe := regexp.MustCompile(`(?m)^[ \t]*(table|h1|h2)([ \t.{:#]|$)`)
	if m := bareSelectorRe.FindString(css); m != "" {
		t.Errorf("bare global selector outside .sp scope: %q", m)
	}

	// Oxblood is a background/accent token, never body/label text color.
	oxTextRe := regexp.MustCompile(`(?:^|[;{])\s*color:\s*(?:var\(--ox\)|#a33a22)\b`)
	if oxTextRe.MatchString(css) || oxTextRe.MatchString(houseTestRender(t, NavChromeStyle())) {
		t.Errorf("chrome CSS uses oxblood as text color")
	}

	// No external font/CDN URLs anywhere in rendered Shell.
	for _, bad := range []string{"fonts.googleapis", "fonts.gstatic", "https://fonts.", "http://fonts."} {
		if strings.Contains(raw, bad) {
			t.Errorf("Shell contains external font reference %q", bad)
		}
	}
	doc.Find("link").Each(func(_ int, l *goquery.Selection) {
		href := l.AttrOr("href", "")
		if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
			t.Errorf("Shell emits external <link href=%q>", href)
		}
	})

	// Font sizes in CSS never drop below 12px.
	pxFontRe := regexp.MustCompile(`font-size:\s*([0-9.]+)px`)
	for _, m := range pxFontRe.FindAllStringSubmatch(css, -1) {
		if m[1] == "10" || m[1] == "11" || m[1] == "9" || m[1] == "8" {
			t.Errorf("sub-12px font declaration in house CSS: %q", m[0])
		}
	}
}

const houseStyleMarker = "Notthott — Spellbook Pages (Night) house tokens + components"

func TestHouseShellSheetSkipLinkAndFooterContract(t *testing.T) {
	raw, doc := houseTestShellHTML(t, PageMeta{Title: "House test", Build: "1.60.1.71619"}, `<div id="house-body-marker">content</div>`)

	// Skip link is first focusable element in <body> and its href matches a single existing id.
	body := doc.Find("body").First()
	firstChild := body.Children().First()
	if goquery.NodeName(firstChild) != "a" || !firstChild.HasClass("sp-skip") {
		t.Fatalf("first element in <body> = <%s class=%q>, want <a class=sp-skip>", goquery.NodeName(firstChild), firstChild.AttrOr("class", ""))
	}
	if got := strings.TrimSpace(firstChild.Text()); got != "Skip to content" {
		t.Errorf("skip link text = %q, want Skip to content", got)
	}
	skipHref, _ := firstChild.Attr("href")
	if skipHref != "#main-content" {
		t.Errorf("skip link href = %q, want #main-content", skipHref)
	}
	if got := doc.Find(`[id="main-content"]`).Length(); got != 1 {
		t.Fatalf("[id=main-content] count = %d, want 1", got)
	}
	target := doc.Find(`[id="main-content"]`)
	if goquery.NodeName(target) != "main" {
		t.Errorf("#main-content element = <%s>, want <main>", goquery.NodeName(target))
	}
	if got := doc.Find("main").Length(); got != 1 {
		t.Errorf("<main> count = %d, want 1", got)
	}
	if got := doc.Find(".sp").Length(); got < 1 {
		t.Errorf(".sp sheet wrapper missing")
	}
	if got := doc.Find(".sp > main#main-content").Length(); got != 1 {
		t.Errorf("expected single <main id=main-content> inside .sp, got %d", got)
	}
	if got := doc.Find("main #house-body-marker").Length(); got != 1 {
		t.Errorf("Shell children not rendered inside <main> (count=%d)", got)
	}
	// Shell itself emits no <h1> or eyebrow/kicker markup above page headings.
	if got := doc.Find("h1, .eyebrow, .kicker").Length(); got != 0 {
		t.Errorf("Shell chrome emitted %d h1/eyebrow/kicker elements, want 0", got)
	}

	// Footer house one-line format, credits link, and valid Data & API destination.
	footline := strings.Join(strings.Fields(doc.Find("footer .sp-footline").Text()), " ")
	wantFootline := "Notthott · WoW Forever 1.60.1.71619 · Legal & credits · Data & API"
	if footline != wantFootline {
		t.Errorf("footer line text = %q, want %q", footline, wantFootline)
	}
	credits := doc.Find("footer a[href='/developers']")
	if credits.Length() == 0 || strings.TrimSpace(credits.First().Text()) != "Legal & credits" {
		t.Fatalf("footer missing exact Legal & credits anchor to /developers")
	}
	dataAPI := doc.Find("footer .sp-footline a").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.TrimSpace(s.Text()) == "Data & API"
	})
	if dataAPI.Length() != 1 {
		t.Fatalf("Data & API footer links = %d, want 1", dataAPI.Length())
	}
	dh := dataAPI.AttrOr("href", "")
	if dh != "/developers" && dh != "/api/v1/openapi.json" {
		t.Errorf("Data & API href = %q, want /developers or /api/v1/openapi.json", dh)
	}
	if got := PageProvFooter(); got == nil || houseTestRender(t, PageProvFooter()) != "" {
		t.Errorf("PageProvFooter() rendered non-empty output: %q", houseTestRender(t, PageProvFooter()))
	}

	// Zero provenance drawer or source-map chrome in shell.
	for _, sel := range []string{"details.prov-drawer", "[data-page-prov-footer]", ".prov-drawer"} {
		if got := doc.Find(sel).Length(); got != 0 {
			t.Errorf("Shell selector %s count = %d, want 0", sel, got)
		}
	}
	if strings.Contains(raw, "Source map") || strings.Contains(raw, "Source rows") {
		t.Errorf("Shell contains Source map / Source rows copy")
	}

	// Omnibar kept hooks + Night pill + /search GET form + combobox/listbox wiring.
	if got := doc.Find(".navomniwrap[data-omni]").Length(); got != 1 {
		t.Errorf(".navomniwrap[data-omni] count = %d, want 1", got)
	}
	if got := doc.Find(`[data-omni] form[method="get"][action="/search"] input[name="q"][type="search"]`).Length(); got != 1 {
		t.Errorf("omnibar native search form/input count = %d, want 1", got)
	}
	if got := doc.Find(`#nav-omni-listbox[role="listbox"]`).Length(); got != 1 {
		t.Errorf("#nav-omni-listbox[role=listbox] count = %d, want 1", got)
	}
	if got := doc.Find("button.mode-pill.nav-submit").Length(); got != 1 {
		t.Errorf("button.mode-pill.nav-submit count = %d, want 1", got)
	}
	navCSS := houseTestRender(t, NavChromeStyle())
	for _, want := range []string{"#a33a22", "#f6e9d4", "#2a1d12", "background-color: #1c130d"} {
		if !strings.Contains(navCSS, want) {
			t.Errorf("NavChromeStyle CSS missing Night token/value %q", want)
		}
	}
	// <1000px top-bar rule hides .brand small, tightens padding, and flexes omnibar with min-width:0.
	idx1000 := strings.Index(navCSS, "@media (max-width: 1000px)")
	if idx1000 < 0 {
		t.Fatalf("NavChromeStyle missing max-width: 1000px top-bar media rule")
	}
	mediaBlock := navCSS[idx1000:]
	for _, want := range []string{".brand small", "display: none", "min-width: 0", "padding: 0 16px"} {
		if !strings.Contains(mediaBlock, want) {
			t.Errorf("<1000px top-bar media block missing %q", want)
		}
	}
}

func TestHousePageTabRailWrapAndAriaCurrent(t *testing.T) {
	tabs := []PageTab{
		{Label: "Overview", Href: "#overview"},
		{Label: "Battlegrounds", Href: "#battlegrounds"},
		{Label: "Where to obtain", Href: "#obtain", Active: true},
		{Label: "Classic era", Href: "#classic"},
	}
	html := houseTestRender(t, PageTabRail(tabs))
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("parse PageTabRail HTML: %v", err)
	}
	rail := doc.Find(`nav.tabrail[aria-label="Page sections"]`)
	if rail.Length() != 1 {
		t.Fatalf(`nav.tabrail[aria-label="Page sections"] count = %d, want 1`, rail.Length())
	}
	anchors := rail.Find("a.tab")
	if anchors.Length() != len(tabs) {
		t.Fatalf(".tab count = %d, want %d", anchors.Length(), len(tabs))
	}
	for i, tab := range tabs {
		a := anchors.Eq(i)
		if got := strings.TrimSpace(a.Find("span").First().Text()); got != tab.Label {
			t.Errorf("tab %d label = %q, want %q", i, got, tab.Label)
		}
		ariaCurrent, hasCurrent := a.Attr("aria-current")
		if tab.Active {
			if !hasCurrent || ariaCurrent != "page" {
				t.Errorf("active tab aria-current = %q (present=%v), want page", ariaCurrent, hasCurrent)
			}
			if !a.HasClass("on") {
				t.Errorf("active tab class = %q, want on", a.AttrOr("class", ""))
			}
		} else if hasCurrent {
			t.Errorf("inactive tab %d unexpectedly has aria-current=%q", i, ariaCurrent)
		}
	}
	if got := doc.Find(`a.tab[aria-current="page"]`).Length(); got != 1 {
		t.Errorf(`active aria-current="page" tab count = %d, want 1`, got)
	}

	// Empty tabs render nothing (no fake/empty rail).
	if out := houseTestRender(t, PageTabRail(nil)); out != "" {
		t.Errorf("PageTabRail(nil) output = %q, want empty string", out)
	}
	// Shell wave 1 does not mount fake tab rails.
	_, shellDoc := houseTestShellHTML(t, PageMeta{Title: "No tabs"}, "")
	if got := shellDoc.Find("nav.tabrail").Length(); got != 0 {
		t.Errorf("Shell default nav.tabrail count = %d, want 0 (no fake tabs in wave 1)", got)
	}

	// CSS rules: auto width, wrap, min/max bounds, flex 0 0 auto rail, mobile horizontal wrap.
	css := houseStyleCSS
	tabRule := houseTestCSSRule(css, ".sp .tab")
	for _, want := range []string{"width:auto", "min-width:96px", "max-width:150px", "white-space:normal", "overflow-wrap:break-word"} {
		if !strings.Contains(tabRule, want) {
			t.Errorf(".sp .tab rule missing %q (rule=%q)", want, tabRule)
		}
	}
	railRule := houseTestCSSRule(css, ".sp .tabrail")
	if !strings.Contains(railRule, "flex:0 0 auto") {
		t.Errorf(".sp .tabrail rule missing flex:0 0 auto: %q", railRule)
	}
	idx1000 := strings.Index(css, "@media (max-width:1000px)")
	if idx1000 < 0 || !strings.Contains(css[idx1000:], ".sp .tabrail") || !strings.Contains(css[idx1000:], "flex-wrap:wrap") {
		t.Errorf("<1000px house CSS must give .tabrail horizontal flex-wrap")
	}
}
