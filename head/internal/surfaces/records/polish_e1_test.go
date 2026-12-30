package records

import (
	"context"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/ianweedlun/notthott/head/internal/surfaces/models"
)

// visibleTextOutsideDetails returns the concatenated text nodes outside every
// <details> subtree (browser textContent semantics: adjacent nodes stay
// adjacent, whitespace runs collapse to one space).
func visibleTextOutsideDetails(t *testing.T, raw string) string {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "details", "script", "style":
				return
			}
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return strings.Join(strings.Fields(b.String()), " ")
}

// Polish E1: templ trims whitespace between literal text and component calls,
// which rendered "Teaches[Westfall Stew]", "[Name]recipe spell #12050" and
// "[Name1][Name2]" in visible text. Explicit separator tokens must keep every
// adjacent link readable.
func TestPolishE1LinkSpacingAdjacencyFree(t *testing.T) {
	teaches := ItemTeachesResult{
		Spells: []ItemTeachesSpell{{
			SpellID: 2543, Name: "Westfall Stew", RankText: "Rank 1", Href: "/spells/2543",
		}},
		Total: 1, Layer: "client", Build: "1.60.1.71619",
	}
	var tb strings.Builder
	if err := ItemTeachesSection(teaches).Render(context.Background(), &tb); err != nil {
		t.Fatalf("render ItemTeachesSection: %v", err)
	}
	tvis := visibleTextOutsideDetails(t, tb.String())
	for _, want := range []string{"Teaches [Westfall Stew]", "Teaches [Westfall Stew] Rank 1"} {
		if !strings.Contains(tvis, want) {
			t.Errorf("Teaches visible text missing %q: %q", want, tvis)
		}
	}
	for _, banned := range []string{"Teaches[", "]["} {
		if strings.Contains(tvis, banned) {
			t.Errorf("Teaches visible text still contains adjacency %q: %q", banned, tvis)
		}
	}

	crafted := ItemCraftedByVM{
		Recipes: []ItemCraftedByRecipeVM{{
			RecipeSpell:    LinkedEntity{Href: "/spells/12050", Name: "Black Mageweave Robe"},
			RecipeSpellID:  12050,
			SkillLineLabel: "Tailoring", LearnableSkill: 175,
			TrainerNPCs: []LinkedEntity{
				{Href: "/npcs/1346", Name: "Georgio Bolero"},
				{Href: "/npcs/2399", Name: "Daryl Stack"},
			},
			RecipeItems: []LinkedEntity{{Href: "/items/300", Name: "Recipe Book"}},
		}},
		Total: 1, Layer: "annot:foreverfraddons", Build: "1.60.1.71542",
	}
	var cb strings.Builder
	if err := ItemCraftedBySection(crafted).Render(context.Background(), &cb); err != nil {
		t.Fatalf("render ItemCraftedBySection: %v", err)
	}
	cvis := visibleTextOutsideDetails(t, cb.String())
	for _, want := range []string{
		"[Black Mageweave Robe] recipe spell #12050",
		"Trainers: [Georgio Bolero], [Daryl Stack]",
		"Recipe book: [Recipe Book]",
	} {
		if !strings.Contains(cvis, want) {
			t.Errorf("Crafted by visible text missing %q: %q", want, cvis)
		}
	}
	for _, banned := range []string{"][", "]recipe", "Trainers:[", "Recipe book:["} {
		if strings.Contains(cvis, banned) {
			t.Errorf("Crafted by visible text still contains adjacency %q: %q", banned, cvis)
		}
	}
}

// Polish E1: compact headers + tight mobile padding + nowrap cells so the
// six-column rank table fits a 390px viewport without horizontal clipping.
func TestPolishE1RankTableCompactLabelsAndOverflowSafety(t *testing.T) {
	fam := buildSpellRankFamily(116, "Frostbolt", rankTestForever(), rankTestClassic())
	if fam == nil {
		t.Fatal("family nil")
	}
	var buf strings.Builder
	if err := SpellRankClassicSection(*fam).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	raw := buf.String()
	for _, want := range []string{
		`class="overflow-x-auto`,
		"padding-inline: 0.2rem",
		"@media (min-width: 640px)",
		`<th style="white-space:normal">Classic coeff.</th>`,
		`<th class="whitespace-nowrap">Coeff.</th>`,
		`<td class="whitespace-nowrap">`,
		`<td class="tabular-nums whitespace-nowrap">`,
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("rank table HTML missing %q", want)
		}
	}
	for _, banned := range []string{"<th>Classic Era</th>", "<th>Coefficient</th>", "<th>Classic coefficient</th>"} {
		if strings.Contains(raw, banned) {
			t.Errorf("rank table still has wide/clipping header %q", banned)
		}
	}
}

// Polish E1: the quest map figure centers inside its panel and each chain
// checklist row keeps the checkbox next to its label via flex gap.
func TestPolishE1QuestMapCenteredAndChainChecklistAligned(t *testing.T) {
	var mb strings.Builder
	if err := RecordMapFigure(RecordMapVM{ZoneName: "Synthetic Zone", Note: "note"}).Render(context.Background(), &mb); err != nil {
		t.Fatalf("render RecordMapFigure: %v", err)
	}
	mraw := mb.String()
	if !strings.Contains(mraw, `class="record-map space-y-2 mx-auto"`) {
		t.Errorf("RecordMapFigure not centered: %s", mraw)
	}
	if !strings.Contains(mraw, `viewBox="0 0 100 100"`) {
		t.Errorf("schematic map viewBox changed")
	}

	vm := ChainQCheckVM{
		Items: []ChainQCheckItem{
			{ID: "10", Href: "/quests/10", Title: "Synthetic Quest A"},
			{ID: "82", Href: "/quests/82", Title: "Synthetic Quest B"},
		},
		Total: 2,
	}
	var cb strings.Builder
	if err := ChainQuestChecklistSection(vm).Render(context.Background(), &cb); err != nil {
		t.Fatalf("render ChainQuestChecklistSection: %v", err)
	}
	craw := cb.String()
	for _, want := range []string{
		`class="flex items-start gap-2"`,
		`data-chain-check-row="10"`,
		`data-chain-quest-check="10"`,
		`id="cqc-10"`,
	} {
		if !strings.Contains(craw, want) {
			t.Errorf("chain checklist HTML missing %q", want)
		}
	}
	if strings.Contains(craw, `class="w-10"`) {
		t.Errorf("chain checklist still uses uncompiled w-10 column class")
	}

	var qb strings.Builder
	chain := QuestChainVM{
		HasLinks: true,
		Groups: []QuestChainGroupVM{{
			Key: "previous", Label: "Previous",
			Items: []QuestChainItemVM{
				{ID: 10, Title: "Synthetic Quest A", Href: "/quests/10"},
				{ID: 82, Title: "Synthetic Quest B", Href: "/quests/82"},
			},
			Total: 2,
		}},
	}
	if err := QuestChainSection(chain).Render(context.Background(), &qb); err != nil {
		t.Fatalf("render QuestChainSection: %v", err)
	}
	qvis := visibleTextOutsideDetails(t, qb.String())
	if !strings.Contains(qvis, "[Synthetic Quest A] [Synthetic Quest B]") {
		t.Errorf("quest chain links not space-separated: %q", qvis)
	}
	if strings.Contains(qvis, "][") {
		t.Errorf("quest chain links still adjacent: %q", qvis)
	}
}

// Polish E1: the unavailable model state collapses into a <details> disclosure
// while keeping the exact honest-status tokens in raw HTML.
func TestPolishE1ModelEmptyStateInsideDetails(t *testing.T) {
	m := &models.RecordModelView{
		State: "no-model-in-export", ManifestStatus: "no-model-in-export",
		AssetBuildPin: "1.60.1.71542", ManifestCountsSummary: "1,473 exported of 1,500 requested",
	}
	var buf strings.Builder
	if err := ModelViewerSection(m).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render ModelViewerSection: %v", err)
	}
	raw := buf.String()
	outside := visibleTextOutsideDetails(t, raw)
	if strings.Contains(outside, "No model in this client export") {
		t.Errorf("model empty status visible outside <details>: %q", outside)
	}
	for _, want := range []string{
		`data-model-status="no-model-in-export"`,
		"<details",
		"No model in this client export",
		"no-model-in-export",
		"1,473 exported of 1,500 requested",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("model empty state missing token %q in raw HTML", want)
		}
	}
}
