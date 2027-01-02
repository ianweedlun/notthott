package records

import (
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/render"
)

func cleanUIParseDoc(t *testing.T, raw string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse full page HTML: %v", err)
	}
	return doc
}

func assertCleanUIAnchorsResolve(t *testing.T, doc *goquery.Document) {
	t.Helper()
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		if !strings.HasPrefix(href, "#") || href == "#" {
			return
		}
		id := strings.TrimPrefix(href, "#")
		if doc.Find("[id='"+id+"']").Length() == 0 {
			t.Errorf("nav/anchor link %q has no matching element id in page DOM", href)
		}
	})
}

func assertCleanUIFullPageCommon(t *testing.T, raw string, doc *goquery.Document) {
	t.Helper()
	lower := strings.ToLower(raw)
	for _, banned := range []string{"layer build", "site build", "conflict (", "level conflict", "Source map", "Source rows"} {
		if n := strings.Count(raw, banned); n != 0 {
			t.Errorf("page HTML contains %q %d times, want 0", banned, n)
		}
	}
	if strings.Contains(lower, "layer build") || strings.Contains(lower, "site build") {
		t.Errorf("page HTML contains case-insensitive layer/site build chrome")
	}
	if got := doc.Find("details.prov-drawer").Length(); got != 0 {
		t.Errorf("details.prov-drawer count = %d, want 0", got)
	}
	if got := doc.Find("[data-page-prov-footer]").Length(); got != 0 {
		t.Errorf("data-page-prov-footer count = %d, want 0", got)
	}
	doc.Find("details > summary").Each(func(_ int, s *goquery.Selection) {
		if strings.EqualFold(strings.TrimSpace(s.Text()), "Provenance") {
			t.Errorf("page still renders <summary>Provenance</summary>")
		}
	})
	footerLinks := doc.Find("footer a[href='/developers']")
	if footerLinks.Length() == 0 {
		t.Errorf("footer missing Legal & credits link to /developers")
	}
}

func TestCleanUIItemThunderfuryFullPageHasSingleHowToObtain(t *testing.T) {
	vm := DetailViewModel{
		Meta:        kindMetas["item"],
		ID:          "19019",
		Name:        "Thunderfury, Blessed Blade of the Windseeker",
		TypeLine:    "Two-Hand Sword",
		TargetBuild: "1.60.1.71619",
		SiteBuild:   "1.60.1.71619",
		ItemSources: &ItemSourcesVM{
			Total:        1,
			Rows:         []ItemSourceRowVM{{SourceHref: "/npcs/9999", SourceName: "Source Boss", Basis: "dropped_by", ChanceText: "5%"}},
			QuestRewards: []LinkedEntity{{Href: "/quests/7787", Name: "Rise, Thunderfury!"}},
		},
	}
	vm.ItemSources.GapNote = itemDataGapNote(vm)
	if vm.ItemSources.GapNote != "Weapon damage range is not recorded for this item yet." {
		t.Fatalf("GapNote = %q", vm.ItemSources.GapNote)
	}
	vm.ItemSourceMap = &ItemSourceMapVM{
		Caption: "No verified world:questie source positions to map for this item.",
	}

	var b strings.Builder
	if err := DetailPage(render.PageMeta{Title: vm.Name, Build: "1.60.1.71619"}, vm).Render(context.Background(), &b); err != nil {
		t.Fatalf("render DetailPage: %v", err)
	}
	raw := b.String()
	doc := cleanUIParseDoc(t, raw)
	assertCleanUIFullPageCommon(t, raw, doc)

	howH2 := 0
	sourcesH2 := 0
	doc.Find("h2").Each(func(_ int, h *goquery.Selection) {
		switch strings.TrimSpace(h.Text()) {
		case "How to obtain":
			howH2++
		case "Sources":
			sourcesH2++
		}
	})
	if howH2 != 1 {
		t.Errorf("<h2>How to obtain</h2> count = %d, want 1", howH2)
	}
	if sourcesH2 != 0 {
		t.Errorf("generic <h2>Sources</h2> count = %d, want 0", sourcesH2)
	}
	if got := doc.Find("#item-sources").Length(); got != 1 {
		t.Errorf("id=\"item-sources\" count = %d, want 1", got)
	}
	if got := doc.Find("#rec-sources").Length(); got != 0 {
		t.Errorf("id=\"rec-sources\" count = %d, want 0", got)
	}
	if got := doc.Find("#item-source-map").Length(); got != 0 {
		t.Errorf("id=\"item-source-map\" count = %d, want 0", got)
	}
	if got := doc.Find("a[href='#item-source-map']").Length(); got != 0 {
		t.Errorf("href=\"#item-source-map\" count = %d, want 0", got)
	}

	sec := doc.Find("section#item-sources")
	if got := strings.TrimSpace(sec.Find("table th").First().Text()); got != "Where" {
		t.Errorf("ItemSources table first <th> = %q, want Where", got)
	}
	if n := strings.Count(raw, "Weapon damage range is not recorded"); n > 1 || n == 0 {
		t.Errorf("Weapon damage range note count = %d, want at most once and present", n)
	}
	if sec.Find("[data-item-data-gap='1']").Length() != 1 {
		t.Errorf("GapNote data-item-data-gap block missing or duplicated inside How to obtain section")
	}
	if sec.Find("a[href='/npcs/9999']").Length() == 0 {
		t.Errorf("source NPC link /npcs/9999 missing inside How to obtain")
	}
	ql := sec.Find("a[href='/quests/7787']")
	if ql.Length() == 0 || !strings.Contains(ql.Text(), "Rise, Thunderfury!") {
		t.Errorf("quest reward link /quests/7787 (Rise, Thunderfury!) missing inside How to obtain")
	}
	assertCleanUIAnchorsResolve(t, doc)
}

func TestCleanUINPCTrainerAndItemSourcesPagesClean(t *testing.T) {
	taught := NPCTaughtSpellsForResult(syntheticTaughtSpellsResult(5), 328)
	if taught == nil || taught.TrainerHref != "/trainers/328" {
		t.Fatalf("taught spells VM = %+v", taught)
	}
	npcVM := DetailViewModel{
		Meta:            kindMetas["npc"],
		ID:              "328",
		Name:            "Synthetic Trainer NPC",
		TargetBuild:     "1.60.1.71619",
		SiteBuild:       "1.60.1.71619",
		NPCTaughtSpells: taught,
	}
	var b strings.Builder
	if err := DetailPage(render.PageMeta{Title: npcVM.Name, Build: "1.60.1.71619"}, npcVM).Render(context.Background(), &b); err != nil {
		t.Fatalf("render NPC DetailPage: %v", err)
	}
	npcDoc := cleanUIParseDoc(t, b.String())
	assertCleanUIFullPageCommon(t, b.String(), npcDoc)
	spellLinks := npcDoc.Find("section a[href^='/spells/']")
	if spellLinks.Length() != 5 {
		t.Errorf("taught spells /spells/ links = %d, want 5", spellLinks.Length())
	}
	trainerLinks := npcDoc.Find("a[href='/trainers/328']")
	if trainerLinks.Length() != 0 {
		t.Errorf("NPC trainer page /trainers/328 bounce links = %d, want 0", trainerLinks.Length())
	}
	assertCleanUIAnchorsResolve(t, npcDoc)

	// ItemSources section on a spell detail page renders clean How to obtain.
	spellVM := DetailViewModel{
		Meta:        kindMetas["spell"],
		ID:          "116",
		Name:        "Frostbolt",
		TargetBuild: "1.60.1.71619",
		ItemSources: &ItemSourcesVM{
			Total: 1,
			Rows: []ItemSourceRowVM{{
				SourceHref: "/npcs/1234",
				SourceName: "Source NPC",
				Basis:      "dropped_by",
			}},
		},
	}
	var sb strings.Builder
	if err := DetailPage(render.PageMeta{Title: spellVM.Name, Build: "1.60.1.71619"}, spellVM).Render(context.Background(), &sb); err != nil {
		t.Fatalf("render spell DetailPage: %v", err)
	}
	spellDoc := cleanUIParseDoc(t, sb.String())
	assertCleanUIFullPageCommon(t, sb.String(), spellDoc)
	if got := spellDoc.Find("section#item-sources").Length(); got != 1 {
		t.Errorf("spell ItemSources #item-sources count = %d, want 1", got)
	}
	if spellDoc.Find("a[href='/npcs/1234']").Length() == 0 {
		t.Errorf("spell ItemSources source NPC link missing")
	}
	assertCleanUIAnchorsResolve(t, spellDoc)
}

func TestCleanUIUnamendedGapNoteBranchesStillPass(t *testing.T) {
	TestItemDataGapNoteSourcesAndNoSourcesBranches(t)
}
