package pets

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestMonogramInitialRuneSafe(t *testing.T) {
	cases := map[string]string{
		"Wolf":           "W",
		"remote control": "R",
		"":               "?",
		"  ":             "?",
		"Éland":          "É",
		"Ähnlich":        "Ä",
	}
	for in, want := range cases {
		if got := monogramInitial(in); got != want {
			t.Errorf("monogramInitial(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFoodOptionsHumanizedDynamicCounts(t *testing.T) {
	opts := foodOptions(19, 8)
	if len(opts) != 3 {
		t.Fatalf("food options = %d, want 3", len(opts))
	}
	wantVals := []string{"", "nonzero", "zero"}
	wantLabels := []string{"Any food mask", "Food preference recorded (19)", "No food preference recorded (8)"}
	for i, o := range opts {
		if o.Value != wantVals[i] || o.Label != wantLabels[i] {
			t.Errorf("option %d = %+v, want value %q label %q", i, o, wantVals[i], wantLabels[i])
		}
	}
	// Counts are dynamic, not hardcoded: a different held set yields different numbers.
	other := foodOptions(3, 4)
	if other[1].Label != "Food preference recorded (3)" || other[2].Label != "No food preference recorded (4)" {
		t.Errorf("counts not dynamic: %+v", other)
	}
}

func TestS5VariantBDesignContracts(t *testing.T) {
	q := sampleQuerier(t)
	rec, _ := serveTest(t, q, "/pets")
	body := rec.Body.String()
	if !strings.Contains(body, ".p5-grid") || !strings.Contains(body, ".p5-mono") {
		t.Error("S5 pets stylesheet (p5- prefix) missing")
	}
	if !strings.Contains(body, "grid-template-columns: repeat(auto-fill, minmax(230px, 1fr))") {
		t.Error("desktop card grid rule missing")
	}
	if !strings.Contains(body, "grid-template-columns: minmax(0, 1fr)") {
		t.Error("single-column <768px card grid rule missing")
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	// Cards: direct details child, monogram tile first-letter + aria-hidden.
	for _, id := range []string{"1", "28"} {
		card := doc.Find(`[data-family-card="` + id + `"]`)
		if card.Length() != 1 {
			t.Fatalf("card %s count = %d", id, card.Length())
		}
		if doc.Find(`[data-family-card="`+id+`"] > details.p5-notes`).Length() != 1 {
			t.Errorf("card %s must keep a direct Data notes <details>", id)
		}
		mono := card.Find(".p5-mono")
		if mono.Length() != 1 {
			t.Fatalf("card %s monogram tile count = %d, want 1", id, mono.Length())
		}
		name := strings.Trim(strings.TrimSpace(card.Find("a.p5-name").Text()), "[]")
		if got := strings.TrimSpace(mono.Text()); got != strings.ToUpper(name[:1]) {
			t.Errorf("card %s monogram = %q, want %q", id, got, strings.ToUpper(name[:1]))
		}
		if aria, _ := mono.Attr("aria-hidden"); aria != "true" {
			t.Errorf("card %s monogram aria-hidden = %q, want true", id, aria)
		}
		if st, _ := mono.Attr("data-icon-state"); st != "placeholder" {
			t.Errorf("card %s monogram data-icon-state = %q, want placeholder", id, st)
		}
		// "no icon" lives only inside the Data notes drawer.
		if !strings.Contains(card.Find("details").Text(), "no icon") {
			t.Errorf("card %s must carry the honest no icon note inside Data notes", id)
		}
	}
	// No visible "no icon" or bare "?" placeholder outside <details>.
	doc.Find("script, style, noscript, template, details, svg").Remove()
	visible := doc.Find("main").Text()
	if strings.Contains(visible, "no icon") {
		t.Error("no icon text visible outside <details>")
	}
	if strings.Contains(strings.TrimSpace(visible), "?") {
		t.Errorf("bare ? placeholder visible outside <details>: %q", visible)
	}
	// Humanized food option labels, exact values unchanged.
	var vals, labels []string
	doc2, _ := goquery.NewDocumentFromReader(strings.NewReader(body))
	doc2.Find("select[name='food'] option").Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("value")
		vals = append(vals, v)
		labels = append(labels, strings.TrimSpace(s.Text()))
	})
	if strings.Join(vals, ",") != ",nonzero,zero" {
		t.Errorf("food option values = %q", strings.Join(vals, ","))
	}
	if labels[0] != "Any food mask" || labels[1] != "Food preference recorded (1)" || labels[2] != "No food preference recorded (1)" {
		t.Errorf("food option labels = %v", labels)
	}
}
