package ask

import (
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func TestHumanGapLabels(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want string
	}{
		{"single snake key", []string{"sold_by"}, "Sold by"},
		{"multiple snake keys", []string{"zone_not_recorded", "vendor_price"}, "Zone not recorded, Vendor price"},
		{"natural sentence untouched", []string{"Already a sentence"}, "Already a sentence"},
		{"trims surrounding whitespace", []string{" sold_by "}, "Sold by"},
		{"no underscore untouched", []string{"npc.zone"}, "npc.zone"},
		{"empty list", nil, ""},
	}
	for _, tc := range cases {
		got := humanGapLabels(tc.in)
		if got != tc.want {
			t.Errorf("%s: humanGapLabels(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
		if strings.Contains(got, "_") {
			t.Errorf("%s: human gap label leaked raw snake_case key: %q", tc.name, got)
		}
	}
}

func TestAskGapLabelsVisibleHumanAndRawInDetails(t *testing.T) {
	vm := AskViewModel{
		HasResult: true,
		Query:     "vendor for Shirt",
		Resp: askengine.Response{
			Status:     "partial",
			Intent:     "item.sold_by",
			Build:      "1.60.1.71619",
			Provenance: []string{"world:questie"},
			Missing:    []string{"sold_by"},
			EmptyText:  []string{"vendor_price_note"},
		},
		Main: "Vendor for Shirt",
	}
	var buf strings.Builder
	if err := AskResult(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render AskResult: %v", err)
	}
	raw := buf.String()

	fullDoc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse full html: %v", err)
	}
	visDoc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse visible html: %v", err)
	}
	visDoc.Find("details").Remove()
	visText := strings.Join(strings.Fields(visDoc.Text()), " ")

	for _, leaked := range []string{"sold_by", "vendor_price_note", "Missing in this build: sold_by"} {
		if strings.Contains(visText, leaked) {
			t.Errorf("visible text outside <details> leaked raw key %q: %q", leaked, visText)
		}
	}
	for _, want := range []string{"Missing in this build: Sold by", "Explicit empty text: Vendor price note"} {
		if !strings.Contains(visText, want) {
			t.Errorf("visible text outside <details> missing human label %q: %q", want, visText)
		}
	}
	visDoc.Find("div").Each(func(_ int, s *goquery.Selection) {
		txt := strings.TrimSpace(s.Text())
		if strings.HasPrefix(txt, "Explicit empty text:") && strings.Contains(s.AttrOr("class", ""), "font-mono") {
			t.Errorf("visible explicit empty text div still uses font-mono: %q", s.AttrOr("class", ""))
		}
	})
	if visDoc.Find(`section[data-ask-status="partial"]`).Length() != 1 {
		t.Errorf("partial status attribute missing on answer section")
	}

	if fullDoc.Find("details").Length() == 0 {
		t.Fatalf("provenance <details> drawer missing from AskResult HTML")
	}
	det := fullDoc.Find("details").Text()
	for _, want := range []string{"sold_by", "vendor_price_note", "Missing keys: sold_by", "Empty text keys: vendor_price_note"} {
		if !strings.Contains(det, want) {
			t.Errorf("provenance <details> missing raw key text %q: %q", want, det)
		}
	}
}
