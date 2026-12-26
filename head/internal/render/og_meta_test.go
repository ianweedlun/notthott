package render

import (
	"context"
	"html"
	"regexp"
	"strings"
	"testing"
)

var ogTestMetaRe = regexp.MustCompile(`<meta\s+[^>]*>`)
var ogTestAttrRe = regexp.MustCompile(`(?:name|property)="([^"]+)"`)
var ogTestContentRe = regexp.MustCompile(`content="([^"]*)"`)

func renderShellHead(t *testing.T, m PageMeta) string {
	t.Helper()
	var b strings.Builder
	if err := Shell(m).Render(context.Background(), &b); err != nil {
		t.Fatalf("Shell.Render: %v", err)
	}
	out := b.String()
	start := strings.Index(out, "<head>")
	end := strings.Index(out, "</head>")
	if start < 0 || end < 0 || end <= start {
		t.Fatalf("missing <head>...</head> in rendered shell")
	}
	return out[start:end]
}

func collectMetaContent(head string) map[string][]string {
	res := map[string][]string{}
	for _, tag := range ogTestMetaRe.FindAllString(head, -1) {
		keyMatch := ogTestAttrRe.FindStringSubmatch(tag)
		if len(keyMatch) < 2 {
			continue
		}
		val := ""
		if cm := ogTestContentRe.FindStringSubmatch(tag); len(cm) >= 2 {
			val = cm[1]
		}
		res[keyMatch[1]] = append(res[keyMatch[1]], val)
	}
	return res
}

func TestOGMetaTagsDefaultAndCustom(t *testing.T) {
	keys := []string{"description", "og:title", "og:description", "og:type", "og:site_name"}
	cases := []struct {
		name    string
		meta    PageMeta
		wantDes string
	}{
		{"default", PageMeta{Title: "Frostbolt"}, DefaultMetaDescription},
		{"custom", PageMeta{Title: "Thunderfury", Description: "Item level 80 · Legendary"}, "Item level 80 · Legendary"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			head := renderShellHead(t, tc.meta)
			got := collectMetaContent(head)
			for _, k := range keys {
				if len(got[k]) != 1 {
					t.Errorf("meta %q count = %d, want 1 (%v)", k, len(got[k]), got[k])
				}
			}
			if len(got["og:image"]) != 0 {
				t.Errorf("unexpected og:image: %v", got["og:image"])
			}
			if len(got["og:title"]) == 1 && html.UnescapeString(got["og:title"][0]) != tc.meta.DocumentTitle() {
				t.Errorf("og:title unescaped = %q, want %q", html.UnescapeString(got["og:title"][0]), tc.meta.DocumentTitle())
			}
			if len(got["og:description"]) == 1 && html.UnescapeString(got["og:description"][0]) != tc.wantDes {
				t.Errorf("og:description = %q, want %q", html.UnescapeString(got["og:description"][0]), tc.wantDes)
			}
			if len(got["description"]) == 1 && html.UnescapeString(got["description"][0]) != tc.wantDes {
				t.Errorf("description = %q, want %q", html.UnescapeString(got["description"][0]), tc.wantDes)
			}
			if len(got["og:type"]) == 1 && got["og:type"][0] != "website" {
				t.Errorf("og:type = %q, want website", got["og:type"][0])
			}
			if len(got["og:site_name"]) == 1 && got["og:site_name"][0] != "Notthott" {
				t.Errorf("og:site_name = %q, want Notthott", got["og:site_name"][0])
			}
		})
	}
}

func TestOGMetaTagsEscaping(t *testing.T) {
	title := `Blackfathom Avenger's Mail "Rare" <script>alert(1)</script> & More`
	desc := `Quality "Rare" & <script>alert(2)</script> ` + "`tick`"
	head := renderShellHead(t, PageMeta{Title: title, Description: desc})

	if strings.Contains(head, "<script>alert") || strings.Contains(head, "</script><") {
		t.Fatalf("unescaped script tag found in head: %s", head)
	}
	scripts := regexp.MustCompile(`<script\b[^>]*>`).FindAllString(head, -1)
	if len(scripts) != 1 || scripts[0] != `<script src="/static/htmx.min.js" defer>` {
		t.Errorf("unexpected script tags in head: %v", scripts)
	}

	got := collectMetaContent(head)
	for _, k := range []string{"description", "og:title", "og:description"} {
		if len(got[k]) != 1 {
			t.Fatalf("meta %q count = %d, want 1", k, len(got[k]))
		}
	}
	if un := html.UnescapeString(got["og:title"][0]); un != title+" — Notthott" {
		t.Errorf("og:title round-trip = %q, want %q", un, title+" — Notthott")
	}
	if un := html.UnescapeString(got["og:description"][0]); un != desc {
		t.Errorf("og:description round-trip = %q, want %q", un, desc)
	}
	if un := html.UnescapeString(got["description"][0]); un != desc {
		t.Errorf("description round-trip = %q, want %q", un, desc)
	}
}

func TestMetaDescriptionTrimAndFallback(t *testing.T) {
	wantDefault := "Provenance-first WoW: Forever reference — values shown with build, locale and source, or reported as missing."
	if DefaultMetaDescription != wantDefault {
		t.Errorf("DefaultMetaDescription = %q, want %q", DefaultMetaDescription, wantDefault)
	}
	cases := []struct{ in, want string }{
		{"", DefaultMetaDescription},
		{"   \n\t  ", DefaultMetaDescription},
		{"  hello world \n", "hello world"},
		{"plain", "plain"},
	}
	for _, tc := range cases {
		if got := (PageMeta{Description: tc.in}).MetaDescription(); got != tc.want {
			t.Errorf("MetaDescription(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
