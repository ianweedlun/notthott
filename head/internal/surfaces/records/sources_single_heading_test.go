package records

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func renderTemplDoc(t *testing.T, render func(context.Context, io.Writer) error) (*goquery.Document, string) {
	t.Helper()
	var sb strings.Builder
	if err := render(context.Background(), &sb); err != nil {
		t.Fatalf("render templ: %v", err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(sb.String()))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	return doc, sb.String()
}

func countSourcesH2(doc *goquery.Document) int {
	n := 0
	doc.Find("h2").Each(func(_ int, h *goquery.Selection) {
		if strings.TrimSpace(h.Text()) == "Sources" {
			n++
		}
	})
	return n
}

func countSourcesSections(doc *goquery.Document) int {
	n := 0
	doc.Find("section").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Find("h2").First().Text()) == "Sources" {
			n++
		}
	})
	return n
}

func navSourcesLinks(doc *goquery.Document) []string {
	var hrefs []string
	doc.Find("nav.rec-subnav a").Each(func(_ int, a *goquery.Selection) {
		if strings.TrimSpace(a.Text()) == "Sources" {
			href, _ := a.Attr("href")
			hrefs = append(hrefs, href)
		}
	})
	return hrefs
}

func TestItemDetailSingleSourcesThunderfuryShape(t *testing.T) {
	vm := DetailViewModel{
		Meta:        kindMeta{Kind: "item", APIPrefix: "/api/v1/items"},
		ID:          "19019",
		TypeLine:    "Two-Hand Sword",
		ItemSources: &ItemSourcesVM{QuestRewards: []LinkedEntity{{Href: "/quests/7787", Name: "Rise, Thunderfury!"}}},
	}
	vm.ItemSources.GapNote = itemDataGapNote(vm)
	if vm.ItemSources.GapNote != "Weapon damage range is not recorded for this item yet." {
		t.Fatalf("GapNote = %q", vm.ItemSources.GapNote)
	}

	doc, raw := renderTemplDoc(t, recItemDetail(vm).Render)
	if strings.Contains(raw, `id="rec-sources"`) || strings.Contains(raw, `href="#rec-sources"`) {
		t.Fatalf("legacy rec-sources id or href still present")
	}
	if got := doc.Find("#rec-sources").Length(); got != 0 {
		t.Fatalf("#rec-sources count = %d, want 0", got)
	}
	if got := doc.Find("section#item-sources").Length(); got != 1 {
		t.Fatalf("section#item-sources count = %d, want 1", got)
	}
	// Clean single-winner UI: the single section heading is How to obtain.
	howH2 := func(d *goquery.Document) int {
		n := 0
		d.Find("h2").Each(func(_ int, h *goquery.Selection) {
			if strings.TrimSpace(h.Text()) == "How to obtain" {
				n++
			}
		})
		return n
	}
	howSections := func(d *goquery.Document) int {
		n := 0
		d.Find("section").Each(func(_ int, s *goquery.Selection) {
			if strings.TrimSpace(s.Find("h2").First().Text()) == "How to obtain" {
				n++
			}
		})
		return n
	}
	howNav := func(d *goquery.Document) []string {
		var out []string
		d.Find("nav.rec-subnav a").Each(func(_ int, a *goquery.Selection) {
			if strings.TrimSpace(a.Text()) == "How to obtain" {
				href, _ := a.Attr("href")
				out = append(out, href)
			}
		})
		return out
	}
	if got := howH2(doc); got != 1 {
		t.Fatalf("<h2>How to obtain</h2> count = %d, want 1", got)
	}
	if got := countSourcesH2(doc); got != 0 {
		t.Fatalf("legacy <h2>Sources</h2> count = %d, want 0", got)
	}
	if got := howSections(doc); got != 1 {
		t.Fatalf("sections headed How to obtain count = %d, want 1", got)
	}
	if got := countSourcesSections(doc); got != 0 {
		t.Fatalf("legacy sections headed Sources count = %d, want 0", got)
	}
	if got := doc.Find("#item-sources h2").Length(); got != 1 {
		t.Fatalf("#item-sources h2 count = %d, want single heading", got)
	}
	hrefs := howNav(doc)
	if len(hrefs) != 1 || hrefs[0] != "#item-sources" {
		t.Fatalf("nav How to obtain links = %v, want [#item-sources]", hrefs)
	}
	if got := navSourcesLinks(doc); len(got) != 0 {
		t.Fatalf("legacy nav Sources links still present: %v", got)
	}
	if doc.Find("nav.rec-subnav a[href='#item-sources']").Length() != 1 || doc.Find("#item-sources").Length() == 0 {
		t.Fatalf("nav #item-sources anchor target missing")
	}
	gaps := doc.Find(`[data-item-data-gap="1"]`)
	if gaps.Length() != 1 || doc.Find(`#item-sources [data-item-data-gap="1"]`).Length() != 1 {
		t.Fatalf("data-item-data-gap count = %d (in section %d), want 1", gaps.Length(), doc.Find(`#item-sources [data-item-data-gap="1"]`).Length())
	}
	if !strings.Contains(gaps.Text(), "Weapon damage range is not recorded") {
		t.Fatalf("gap note text = %q", gaps.Text())
	}
	if ql := doc.Find(`#item-sources [data-item-quest-rewards] a[href="/quests/7787"]`); ql.Length() != 1 || !strings.Contains(ql.Text(), "Rise, Thunderfury!") {
		t.Fatalf("quest reward link missing from Sources section")
	}
}

func TestItemDetailSingleSourcesLootRowsAndNoSourceShapes(t *testing.T) {
	lootVM := DetailViewModel{
		Meta:     kindMeta{Kind: "item", APIPrefix: "/api/v1/items"},
		ID:       "117",
		TypeLine: "Cloth",
		ItemSources: &ItemSourcesVM{
			Rows:  []ItemSourceRowVM{{SourceHref: "/npcs/11502", SourceName: "Ragnaros", Basis: "drop", ChanceText: "5%"}},
			Total: 1,
		},
	}
	lootVM.ItemSources.GapNote = itemDataGapNote(lootVM)
	doc, raw := renderTemplDoc(t, recItemDetail(lootVM).Render)
	if strings.Contains(raw, `href="#rec-sources"`) || doc.Find("#rec-sources").Length() != 0 {
		t.Fatalf("rec-sources present on loot item")
	}
	// Clean single-winner UI: the single section heading is How to obtain.
	howH2 := func(d *goquery.Document) int {
		n := 0
		d.Find("h2").Each(func(_ int, h *goquery.Selection) {
			if strings.TrimSpace(h.Text()) == "How to obtain" {
				n++
			}
		})
		return n
	}
	howSections := func(d *goquery.Document) int {
		n := 0
		d.Find("section").Each(func(_ int, s *goquery.Selection) {
			if strings.TrimSpace(s.Find("h2").First().Text()) == "How to obtain" {
				n++
			}
		})
		return n
	}
	howNav := func(d *goquery.Document) []string {
		var out []string
		d.Find("nav.rec-subnav a").Each(func(_ int, a *goquery.Selection) {
			if strings.TrimSpace(a.Text()) == "How to obtain" {
				href, _ := a.Attr("href")
				out = append(out, href)
			}
		})
		return out
	}
	if got := howH2(doc); got != 1 {
		t.Fatalf("loot item <h2>How to obtain</h2> = %d, want 1", got)
	}
	if got := countSourcesH2(doc); got != 0 {
		t.Fatalf("legacy loot item <h2>Sources</h2> = %d, want 0", got)
	}
	if got := howSections(doc); got != 1 {
		t.Fatalf("loot item sections headed How to obtain = %d, want 1", got)
	}
	if got := countSourcesSections(doc); got != 0 {
		t.Fatalf("legacy loot item sections headed Sources = %d, want 0", got)
	}
	if got := doc.Find("#item-sources h2").Length(); got != 1 {
		t.Fatalf("loot item #item-sources heading count = %d, want 1", got)
	}
	if hrefs := howNav(doc); len(hrefs) != 1 || hrefs[0] != "#item-sources" {
		t.Fatalf("loot item nav How to obtain links = %v", hrefs)
	}
	if got := navSourcesLinks(doc); len(got) != 0 {
		t.Fatalf("legacy loot item nav Sources links still present: %v", got)
	}
	// The loot row itself stays rendered in the clean table.
	lootRows := doc.Find(`#item-sources table.sources-table tbody tr`)
	if lootRows.Length() != 1 {
		t.Fatalf("loot item sources rows = %d, want 1", lootRows.Length())
	}
	if rowTxt := lootRows.First().Text(); !strings.Contains(rowTxt, "Ragnaros") || !strings.Contains(rowTxt, "5%") {
		t.Fatalf("loot row missing source link/chance: %q", rowTxt)
	}
	if got := doc.Find(`[data-item-data-gap="1"]`).Length(); got != 0 {
		t.Fatalf("cloth item with sources gap notes = %d, want 0", got)
	}

	for name, isNil := range map[string]bool{"nil ItemSources": true, "empty ItemSources": false} {
		t.Run(name, func(t *testing.T) {
			emptyVM := DetailViewModel{Meta: kindMeta{Kind: "item", APIPrefix: "/api/v1/items"}, ID: "5191", TypeLine: "Cloth"}
			if !isNil {
				emptyVM.ItemSources = &ItemSourcesVM{}
				emptyVM.ItemSources.GapNote = itemDataGapNote(emptyVM)
			}
			edoc, eraw := renderTemplDoc(t, recItemDetail(emptyVM).Render)
			if strings.Contains(eraw, `href="#rec-sources"`) || strings.Contains(eraw, `href="#item-sources"`) {
				t.Fatalf("nav links to missing sources section: rec=%v item=%v", strings.Contains(eraw, `href="#rec-sources"`), strings.Contains(eraw, `href="#item-sources"`))
			}
			if got := howH2(edoc); got != 0 {
				t.Fatalf("empty-source item How to obtain h2 = %d, want 0", got)
			}
			if got := countSourcesH2(edoc); got != 0 {
				t.Fatalf("empty-source item legacy Sources h2 = %d, want 0", got)
			}
			if got := edoc.Find("section#item-sources").Length(); got != 0 {
				t.Fatalf("empty-source item #item-sources section = %d, want 0", got)
			}
			if got := edoc.Find(`[data-item-data-gap="1"]`).Length(); got != 0 {
				t.Fatalf("empty-source item data-item-data-gap count = %d, want 0", got)
			}
		})
	}
}

func TestSpellItemSourcesSectionSingleHeadingUnchanged(t *testing.T) {
	sources := &ItemSourcesVM{
		Rows:  []ItemSourceRowVM{{SourceHref: "/npcs/123", SourceName: "Some NPC", Basis: "drop", ChanceText: "1%"}},
		Total: 1,
	}
	doc, _ := renderTemplDoc(t, ItemSourcesSection(*sources).Render)
	// Clean single-winner UI: ItemSourcesSection uses How to obtain on spells too.
	howH2 := func(d *goquery.Document) int {
		n := 0
		d.Find("h2").Each(func(_ int, h *goquery.Selection) {
			if strings.TrimSpace(h.Text()) == "How to obtain" {
				n++
			}
		})
		return n
	}
	howNav := func(d *goquery.Document) []string {
		var out []string
		d.Find("nav.rec-subnav a").Each(func(_ int, a *goquery.Selection) {
			if strings.TrimSpace(a.Text()) == "How to obtain" {
				href, _ := a.Attr("href")
				out = append(out, href)
			}
		})
		return out
	}
	if got := howH2(doc); got != 1 {
		t.Fatalf("spell ItemSourcesSection How to obtain h2 = %d, want 1", got)
	}
	if got := countSourcesH2(doc); got != 0 {
		t.Fatalf("legacy spell ItemSourcesSection Sources h2 = %d, want 0", got)
	}
	if got := doc.Find("#item-sources h2").Length(); got != 1 {
		t.Fatalf("spell ItemSourcesSection heading count = %d, want 1", got)
	}
	if doc.Find("section#item-sources").Length() != 1 {
		t.Fatalf("spell ItemSourcesSection missing section#item-sources")
	}

	svm := DetailViewModel{Meta: kindMeta{Kind: "spell", APIPrefix: "/api/v1/spells"}, ID: "10", ItemSources: sources}
	fullDoc, _ := renderTemplDoc(t, recSpellDetail(svm).Render)
	if got := howH2(fullDoc); got != 1 {
		t.Fatalf("spell detail How to obtain h2 = %d, want 1", got)
	}
	if got := countSourcesH2(fullDoc); got != 0 {
		t.Fatalf("legacy spell detail Sources h2 = %d, want 0", got)
	}
	if hrefs := howNav(fullDoc); len(hrefs) != 1 || hrefs[0] != "#item-sources" {
		t.Fatalf("spell detail nav How to obtain links = %v", hrefs)
	}
	if got := navSourcesLinks(fullDoc); len(got) != 0 {
		t.Fatalf("legacy spell detail nav Sources links still present: %v", got)
	}
}
