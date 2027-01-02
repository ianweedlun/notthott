package records

import (
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestOvernightWave1FormatAuraDisplayConditionalCopy(t *testing.T) {
	const want = "Client aura template with conditional expressions (variable values not computed)"
	for _, in := range []string{
		"$?c1[$s1 > 0][$s2] Fire damage",
		"${$s1 > 0 ? $s1 : $s2}",
	} {
		got := formatAuraDisplay(in)
		if got != want {
			t.Errorf("formatAuraDisplay(%q) = %q, want %q", in, got, want)
		}
		lower := strings.ToLower(got)
		if strings.Contains(lower, "provenance") || strings.Contains(lower, "full template") {
			t.Errorf("formatAuraDisplay(%q) leaked provenance copy: %q", in, got)
		}
	}
}

func renderOvernightWave1SpellDetail(t *testing.T, fields []DetailField) *goquery.Document {
	t.Helper()
	vm := DetailViewModel{
		Meta:       kindMetas["spell"],
		ID:         "10843",
		Name:       "Spell 10843",
		NameStatus: "present",
		Fields:     fields,
	}
	var buf strings.Builder
	if err := DetailPage(render.PageMeta{Title: vm.Name, Build: "1.60.1.71619"}, vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render DetailPage: %v", err)
	}
	return semtest.ParseHTML(t, buf.String())
}

func TestOvernightWave1EmptySpellHeroTooltipNoFiller(t *testing.T) {
	doc := renderOvernightWave1SpellDetail(t, []DetailField{
		{Property: "description", Status: "present", Text: ""},
		{Property: "subtext", Status: "present", Text: ""},
		{Property: "aura_description", Status: "present", Text: ""},
	})
	hero := doc.Find(`[data-hero-kind="spell"]`)
	if hero.Length() != 1 {
		t.Fatalf("spell tooltip cards = %d, want 1", hero.Length())
	}
	if got := strings.TrimSpace(hero.Find("h1").First().Text()); got != "Spell 10843" {
		t.Errorf("spell tooltip h1 = %q, want Spell 10843", got)
	}
	if n := hero.Find(".empty-note").Length(); n != 0 {
		t.Errorf("spell tooltip .empty-note count = %d, want 0", n)
	}
	if txt := hero.Text(); strings.Contains(txt, "empty — present") {
		t.Errorf("spell tooltip still renders empty filler text: %q", txt)
	}

	withDesc := renderOvernightWave1SpellDetail(t, []DetailField{
		{Property: "description", Status: "present", Text: "Launches a bolt of frost."},
		{Property: "subtext", Status: "present", Text: ""},
		{Property: "aura_description", Status: "present", Text: ""},
	}).Find(`[data-hero-kind="spell"]`)
	if n := withDesc.Find(".empty-note").Length(); n != 0 {
		t.Errorf("non-empty spell tooltip .empty-note count = %d, want 0", n)
	}
	lines := withDesc.Find("[data-hero-field]")
	if lines.Length() != 1 || lines.First().AttrOr("data-hero-field", "") != "description" || strings.TrimSpace(lines.First().Text()) != "Launches a bolt of frost." {
		t.Errorf("non-empty spell hero lines changed: count=%d text=%q", lines.Length(), lines.Text())
	}
}
