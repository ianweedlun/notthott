package ask

import (
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// Locked S8 Variant B (owner 2026-12-30): Sticky Ask Rail shell on /ask.
// These assertions guard the page-shell contract: the rail wraps the live
// header, Ask form and the same 6 chip links, the answer column keeps the
// single #ask-result host, and the AskResult inner markup stays byte-identical
// to the htmx partial rendered by AskResult(vm) on its own.
func s8AskSampleVM() AskViewModel {
	return AskViewModel{
		Query:     "Where is Jitters?",
		HasResult: true,
		Main:      "Jitters — 1 pin(s) in Duskwood",
		Resp: askengine.Response{
			Status: "answered",
			Intent: "map_locate",
			Entity: &askengine.Entity{Kind: "npc", ID: 288, Name: "Jitters", Href: "/npcs/288"},
		},
	}
}

func renderAskPageString(t *testing.T, vm AskViewModel) string {
	t.Helper()
	var b strings.Builder
	if err := AskPage(render.PageMeta{Title: "Ask"}, vm).Render(context.Background(), &b); err != nil {
		t.Fatalf("AskPage render: %v", err)
	}
	return b.String()
}

func TestAskPageS8ShellStructure(t *testing.T) {
	out := renderAskPageString(t, s8AskSampleVM())
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}

	if n := doc.Find(".ask-c-split").Length(); n != 1 {
		t.Fatalf(".ask-c-split wrapper count = %d, want 1", n)
	}
	if n := doc.Find(".ask-c-split > aside.ask-rail").Length(); n != 1 {
		t.Fatalf(".ask-rail aside count = %d, want 1", n)
	}
	if n := doc.Find(".ask-c-split > .ask-stage").Length(); n != 1 {
		t.Fatalf(".ask-stage count = %d, want 1", n)
	}
	// Single answer host inside the stage (htmx swaps this node).
	if n := doc.Find(".ask-stage > #ask-result").Length(); n != 1 {
		t.Fatalf(".ask-stage > #ask-result count = %d, want 1", n)
	}
	if n := doc.Find("#ask-result").Length(); n != 1 {
		t.Fatalf("#ask-result total count = %d, want 1", n)
	}
	if n := doc.Find("h1").Length(); n != 1 {
		t.Fatalf("h1 count = %d, want 1", n)
	}
	if got := strings.TrimSpace(doc.Find(".ask-rail h1").Text()); got != "Ask" {
		t.Errorf(".ask-rail h1 = %q, want Ask", got)
	}
	wantTagline := "Answers from the pinned WoW Forever client data; nothing is made up. Hover linked names for tooltips."
	if got := strings.TrimSpace(doc.Find(".ask-rail header p").Text()); got != wantTagline {
		t.Errorf("tagline = %q, want %q", got, wantTagline)
	}

	form := doc.Find(".ask-rail form")
	if form.Length() != 1 {
		t.Fatalf(".ask-rail form count = %d, want 1", form.Length())
	}
	for _, attr := range []struct{ name, want string }{
		{"method", "get"},
		{"action", "/ask"},
		{"hx-get", "/ask"},
		{"hx-target", "#ask-result"},
		{"hx-push-url", "true"},
	} {
		if got, _ := form.Attr(attr.name); got != attr.want {
			t.Errorf("form %s = %q, want %q", attr.name, got, attr.want)
		}
	}
	if n := form.Find(`input[name="q"]`).Length(); n != 1 {
		t.Errorf("form input[name=q] count = %d, want 1", n)
	}
	if got := strings.TrimSpace(form.Find(`button[type="submit"]`).Text()); got != "Ask" {
		t.Errorf("submit button text = %q, want Ask", got)
	}

	// Exactly the six live chip links, unchanged hrefs and labels.
	wantHrefs := []string{
		"/ask?q=What+is+the+mana+cost+of+Frostbolt+rank+1%3F",
		"/ask?q=How+much+gold+does+An+Earnest+Proposition+cost%3F",
		"/ask?q=What+are+the+rewards+for+Jitters%27+Growling+Gut%3F",
		"/ask?q=What+level+is+Westfall%3F",
		"/ask?q=What+quests+does+Marshal+McBride+give%3F",
		"/ask?q=Where+is+Jitters%3F",
	}
	wantLabels := []string{
		"Frostbolt rank 1 mana cost",
		"An Earnest Proposition cost",
		"Jitters rewards",
		"Westfall levels",
		"Marshal McBride quests",
		"Where is Jitters?",
	}
	chips := doc.Find(`.ask-rail a[href^="/ask?q="]`)
	if chips.Length() != len(wantHrefs) {
		t.Fatalf(".ask-rail chip link count = %d, want %d", chips.Length(), len(wantHrefs))
	}
	chips.Each(func(i int, s *goquery.Selection) {
		if got, _ := s.Attr("href"); got != wantHrefs[i] {
			t.Errorf("chip[%d] href = %q, want %q", i, got, wantHrefs[i])
		}
		if got := strings.TrimSpace(s.Text()); got != wantLabels[i] {
			t.Errorf("chip[%d] label = %q, want %q", i, got, wantLabels[i])
		}
	})

	// Scoped styles: 320px rail, minmax(0,1fr) stage, <1024px stack + static rail.
	var style strings.Builder
	doc.Find("style").Each(func(_ int, s *goquery.Selection) {
		style.WriteString(s.Text())
		style.WriteString("\n")
	})
	for _, want := range []string{
		".ask-c-split",
		"grid-template-columns: 320px minmax(0, 1fr)",
		"grid-template-columns: minmax(0, 1fr)",
		"max-width: 1023px",
		"position: sticky",
		"position: static !important",
	} {
		if !strings.Contains(style.String(), want) {
			t.Errorf("ask shell style missing %q", want)
		}
	}

	if n := strings.Count(out, `<script src="/embed/tooltips.js" defer>`); n != 1 {
		t.Errorf("tooltips script count = %d, want 1", n)
	}
}

func TestAskPageS8AnswerInnerMarkupVerbatim(t *testing.T) {
	vm := s8AskSampleVM()
	page := renderAskPageString(t, vm)

	var partial strings.Builder
	if err := AskResult(vm).Render(context.Background(), &partial); err != nil {
		t.Fatalf("AskResult render: %v", err)
	}
	inner := partial.String()
	want := `<div id="ask-result">` + inner + `</div>`
	if n := strings.Count(page, want); n != 1 {
		t.Fatalf("page does not embed AskResult inner markup verbatim: count=%d (innerLen=%d)", n, len(inner))
	}
}
