package itemsets

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestDetailBonusSpellLinksTooltipAttrsAndScript(t *testing.T) {
	rec := &oracle2.ItemSetRecord{
		ID:   "201",
		Name: "Arcanist Regalia",
		Members: []oracle2.ItemSetMember{
			{ID: 16802, Name: strPtr("Arcanist Belt")},
		},
		Bonuses: []oracle2.ItemSetBonus{
			{Threshold: 2, Spells: []oracle2.ItemSetBonusSpell{
				{ID: 9346, Name: strPtr("Arcanist's Focus")},
				{ID: 26175, Name: nil},
			}},
		},
	}
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		rec:  rec,
	}

	res := newDetailReq(t, "/item-sets/201", q)
	if res.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200 (body: %s)", res.Code, res.Body.String())
	}
	body := res.Body.String()
	doc := semtest.ParseHTML(t, body)

	attrRe := regexp.MustCompile(`^(item|spell|quest|npc|object):[0-9]+$`)
	spellHrefRe := regexp.MustCompile(`^/spells/[0-9]+$`)
	spellLinks := doc.Find(`a[href^="/spells/"]`)
	if spellLinks.Length() != 2 {
		t.Fatalf("bonus spell link count = %d, want 2", spellLinks.Length())
	}
	spellLinks.Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		dn, ok := s.Attr("data-notthott")
		if !spellHrefRe.MatchString(href) {
			t.Errorf("bonus spell link href = %q, want /spells/<digits>", href)
		}
		wantID := strings.TrimPrefix(href, "/spells/")
		if !ok || dn != "spell:"+wantID {
			t.Errorf("spell link %s data-notthott = %q (ok=%v), want %q", href, dn, ok, "spell:"+wantID)
		}
		if _, hasTitle := s.Attr("title"); hasTitle {
			t.Errorf("spell link %s must not carry title attribute", href)
		}
	})

	for href, want := range map[string]string{
		"/spells/9346":  "[Arcanist's Focus]",
		"/spells/26175": "[(name not available)]",
	} {
		sel := doc.Find(`a[href="` + href + `"]`)
		if sel.Length() != 1 {
			t.Fatalf("bonus spell link %s count = %d, want 1", href, sel.Length())
		}
		if got := strings.TrimSpace(sel.Text()); got != want {
			t.Errorf("bonus spell link %s text = %q, want %q", href, got, want)
		}
		if dn, ok := sel.Attr("data-notthott"); !ok || dn != "spell:"+strings.TrimPrefix(href, "/spells/") {
			t.Errorf("bonus spell link %s data-notthott = %q (ok=%v)", href, dn, ok)
		}
	}

	member := doc.Find(`a[href="/items/16802"]`)
	if member.Length() != 1 {
		t.Fatalf("member link /items/16802 count = %d, want 1", member.Length())
	}
	if dn, ok := member.Attr("data-notthott"); !ok || dn != "item:16802" {
		t.Errorf("member link /items/16802 data-notthott = %q (ok=%v), want %q", dn, ok, "item:16802")
	}
	if got := strings.TrimSpace(member.Text()); got != "[Arcanist Belt]" {
		t.Errorf("member link /items/16802 text = %q, want %q", got, "[Arcanist Belt]")
	}

	if n := strings.Count(body, `<script src="/embed/tooltips.js" defer>`); n != 1 {
		t.Errorf("tooltips.js script tag count = %d, want 1", n)
	}
	if doc.Find(`script[src="/embed/tooltips.js"][defer]`).Length() != 1 {
		t.Error(`expected exactly 1 <script src="/embed/tooltips.js" defer> element`)
	}

	if strings.Contains(body, `data-notthott=""`) {
		t.Error(`rendered HTML must not emit empty data-notthott=""`)
	}
	prefixByKind := map[string]string{
		"item":   "/items/",
		"spell":  "/spells/",
		"quest":  "/quests/",
		"npc":    "/npcs/",
		"object": "/objects/",
	}
	doc.Find("[data-notthott]").Each(func(_ int, s *goquery.Selection) {
		dn, _ := s.Attr("data-notthott")
		href, _ := s.Attr("href")
		if dn == "" {
			t.Errorf("empty data-notthott on href=%q", href)
			return
		}
		if !attrRe.MatchString(dn) {
			t.Errorf("data-notthott %q on href=%q does not match kind:<digits>", dn, href)
			return
		}
		parts := strings.SplitN(dn, ":", 2)
		if want := prefixByKind[parts[0]] + parts[1]; href != want {
			t.Errorf("data-notthott %q on href=%q, want href=%q", dn, href, want)
		}
	})
}

func TestDetailBonusSpellEmptyIDNoEmptyNotthott(t *testing.T) {
	vm := DetailViewModel{
		ID:            "9001",
		Name:          "Guard Fixture",
		RequiredSkill: "",
		FieldsHeading: "Fields & provenance",
		Bonuses: []BonusVM{
			{Threshold: 2, Spells: []BonusSpellVM{
				{ID: "", Name: "Mystery", Href: "/spells/42"},
			}},
		},
	}
	var buf strings.Builder
	err := DetailPage(render.PageMeta{Title: "Guard Fixture", Build: "1.60.1.71619", StatementCount: 863001}, vm).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("render detail page: %v", err)
	}
	body := buf.String()
	if strings.Contains(body, `data-notthott=""`) {
		t.Error(`rendered HTML must not emit empty data-notthott="" when spell ID is empty`)
	}
	doc := semtest.ParseHTML(t, body)
	sel := doc.Find(`a[href="/spells/42"]`)
	if sel.Length() != 1 {
		t.Fatalf("spell link /spells/42 count = %d, want 1", sel.Length())
	}
	if dn, ok := sel.Attr("data-notthott"); ok {
		t.Errorf("spell link with empty ID must not carry data-notthott, got %q", dn)
	}
	if got := strings.TrimSpace(sel.Text()); got != "[Mystery]" {
		t.Errorf("spell link /spells/42 text = %q, want %q", got, "[Mystery]")
	}
}
