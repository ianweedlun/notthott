package talents

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestTreeAnchorSlug pins the in-page anchor id derivation used by both the
// quick-jump nav and the tree section containers.
func TestTreeAnchorSlug(t *testing.T) {
	cases := map[string]string{
		"Arcane":          "tree-arcane",
		"Fire":            "tree-fire",
		"Frost":           "tree-frost",
		"Beast Mastery":   "tree-beast-mastery",
		"  Resto  Shaman": "tree-resto-shaman",
		"":                "tree-tab",
		"---":             "tree-tab",
	}
	for in, want := range cases {
		if got := treeAnchorSlug(in); got != want {
			t.Errorf("treeAnchorSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestClassPageJumpNavAnchors verifies the spec quick-jump pill row above the
// trees links to the actual tree header ids on the same page.
func TestClassPageJumpNavAnchors(t *testing.T) {
	rec := doSlug(t, "/talents/mage", newPlannerStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/mage status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	jump := doc.Find(`nav.tcalc-jump`)
	if jump.Length() != 1 {
		t.Fatalf("jump nav count = %d, want 1", jump.Length())
	}
	links := jump.Find("a[href^='#tree-']")
	if links.Length() != 3 {
		t.Fatalf("jump nav anchor count = %d, want 3", links.Length())
	}
	want := map[string]string{
		"#tree-arcane": "81",
		"#tree-fire":   "41",
		"#tree-frost":  "61",
	}
	links.Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		id := strings.TrimPrefix(href, "#")
		if id == href {
			t.Errorf("jump link href %q missing leading #", href)
			return
		}
		// The anchor id sits on the tree header bar (not the section), so the
		// tree's icon/glow selector path is unchanged from the pre-polish page.
		panel := doc.Find(`section.tcalc-tree[id='` + id + `']`)
		if panel.Length() != 0 {
			t.Errorf("jump link %q targets the section.card (baseline selector path drift)", href)
		}
		anchor := doc.Find(`div.tc-tree-hd[id='` + id + `']`)
		if anchor.Length() != 1 {
			t.Errorf("jump link %q has no matching div.tc-tree-hd[id]", href)
			return
		}
		section := anchor.Closest("section.tcalc-tree")
		if section.Length() != 1 {
			t.Errorf("jump link %q anchor is not inside a section.tcalc-tree", href)
			return
		}
		if tab, _ := section.Attr("data-tab-id"); tab != want[href] {
			t.Errorf("jump link %q targets data-tab-id %q, want %q", href, tab, want[href])
		}
		if txt := strings.TrimSpace(s.Text()); txt == "" {
			t.Errorf("jump link %q has empty label", href)
		}
	})
	// Jump nav must sit above the trees and outside any disclosure.
	if doc.Find("nav.tcalc-jump details").Length() != 0 {
		t.Error("jump nav rendered inside a disclosure")
	}
	// The per-tree "Single-tree view" footer links moved into one bottom
	// disclosure instead of repeating under every tree card.
	if doc.Find("section.tcalc-tree > div a[href='/talents/81']").Length() != 0 {
		t.Error("single-tree link still rendered visibly inside the tree card")
	}
	stv := doc.Find("details[data-single-tree-views]")
	if stv.Length() != 1 {
		t.Fatalf("single-tree views disclosure count = %d, want 1", stv.Length())
	}
	if _, open := stv.Attr("open"); open {
		t.Error("single-tree views disclosure must render closed")
	}
	if got := stv.Find("a[href='/talents/81']").Length(); got != 1 {
		t.Errorf("single-tree views disclosure links = %d, want 1 for Arcane", got)
	}
}

// TestPlannerHelpDisclosureKeepsControlsOutside verifies the explanatory
// planner prose is collapsed into one closed disclosure while every control
// the browser planner queries stays outside it.
func TestPlannerHelpDisclosureKeepsControlsOutside(t *testing.T) {
	for _, route := range []string{"/talents/mage", "/talents/41"} {
		t.Run(route, func(t *testing.T) {
			rec := doSlug(t, route, newPlannerStub())
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want 200", route, rec.Code)
			}
			body := rec.Body.String()
			doc := semtest.ParseHTML(t, body)
			panel := doc.Find("#talent-planner")
			if panel.Length() != 1 {
				t.Fatalf("planner panel count = %d, want 1", panel.Length())
			}
			help := panel.Find("details[data-planner-help]")
			if help.Length() != 1 {
				t.Fatalf("planner help disclosure count = %d, want 1", help.Length())
			}
			if _, open := help.Attr("open"); open {
				t.Error("planner help disclosure must render closed")
			}
			if got := strings.TrimSpace(help.Find("summary").Text()); got != "How the planner works" {
				t.Errorf("planner help summary = %q, want How the planner works", got)
			}
			// Original instruction / disclosure / cap strings stay in raw HTML,
			// inside the closed disclosure.
			for _, want := range []string{
				"Click a talent cell to add a point",
				plannerDisclosureText,
				"The total cap is level minus 9, up to 51; Unspent shows points remaining.",
			} {
				if !strings.Contains(help.Text(), want) {
					t.Errorf("planner help disclosure missing %q", want)
				}
			}
			if help.Find("[data-planner-disclosure]").Length() != 1 {
				t.Error("planner disclosure element not inside the help disclosure")
			}
			// Controls planner JS queries must remain outside any <details>.
			for _, sel := range []string{
				"#talent-level[data-level-input][min='10'][value='60']",
				"[data-total-spent]",
				"[data-cap-label]",
				"[data-available-points]",
				"button[data-planner-copy]",
				"button[data-planner-reset]",
				"[data-planner-status]",
			} {
				el := panel.Find(sel)
				if el.Length() != 1 {
					t.Fatalf("planner control %s count = %d, want 1", sel, el.Length())
				}
				if el.Closest("details").Length() != 0 {
					t.Errorf("planner control %s is inside a <details>", sel)
				}
			}
			// S5 B: talent cells live inside the open per-tree <details
			// class="tree-disc"> cards; no other disclosure (planner help,
			// single-tree views, depth drawers) may hide talent cells, and a
			// tree disclosure must never start collapsed in SSR.
			cells := doc.Find("article.talent-cell")
			if cells.Length() == 0 {
				t.Fatal("page rendered no talent cells")
			}
			if n := doc.Find("details[data-planner-help] article.talent-cell, details[data-single-tree-views] article.talent-cell, details[data-trainable-ranks-details] article.talent-cell").Length(); n != 0 {
				t.Errorf("talent cells rendered inside planner/auxiliary disclosures: %d", n)
			}
			if n := doc.Find("details.tree-disc:not([open]) article.talent-cell").Length(); n != 0 {
				t.Errorf("talent cells rendered inside a closed tree disclosure: %d", n)
			}
			if doc.Find(".trees-3col").Length() > 0 {
				if n := doc.Find("details.tree-disc[open] article.talent-cell").Length(); n != cells.Length() {
					t.Errorf("class page talent cells inside open tree disclosures = %d, want all %d", n, cells.Length())
				}
			} else if doc.Find("details article.talent-cell").Length() != 0 {
				t.Error("single-tree page talent cells rendered inside a <details>")
			}
			// No paragraph outside a disclosure repeats the collapsed prose.
			clone := panel.Clone()
			clone.Find("details").Remove()
			outside := clone.Text()
			for _, moved := range []string{
				"Click a talent cell to add a point",
				"The total cap is level minus 9",
				"Planner uses the pinned export tree",
			} {
				if strings.Contains(outside, moved) {
					t.Errorf("collapsed prose %q still visible outside <details>", moved)
				}
			}
		})
	}
}

// TestTrainableRanksDisclosure verifies the highest-trainable-ranks wall is
// collapsed into one closed disclosure whose summary carries the dynamic VM
// count, with every row still present in HTML.
func TestTrainableRanksDisclosure(t *testing.T) {
	q := &depthStubQuerier{
		stubQuerier: newPlannerStub(),
		trainable: map[string][]TrainableRankRecord{
			"Mage": {
				{SpellID: "10157", SpellName: "Arcane Intellect", Level: 56, RankText: "Rank 5"},
				{SpellID: "25306", SpellName: "Fireball", Level: 60, RankText: "Rank 12"},
				{SpellID: "10181", SpellName: "Frostbolt", Level: 56, RankText: "Rank 10"},
			},
		},
		trainableProv: map[string]TrainableRanksProvenance{
			"Mage": {TrainerSubname: "Mage Trainer"},
		},
	}
	rec := doSlug(t, "/talents/mage", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/mage status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	dets := doc.Find(`[data-trainable-ranks="v1"] details`)
	if dets.Length() != 1 {
		t.Fatalf("trainable ranks disclosure count = %d, want 1", dets.Length())
	}
	if _, open := dets.Attr("open"); open {
		t.Error("trainable ranks disclosure must render closed")
	}
	summary := dets.Find("summary")
	if !strings.Contains(summary.Text(), "Highest Trainable Ranks") {
		t.Errorf("trainable ranks summary = %q, want original heading text", summary.Text())
	}
	if !strings.Contains(summary.Text(), "(3 spells)") {
		t.Errorf("trainable ranks summary = %q, want dynamic (3 spells) count", summary.Text())
	}
	if got := dets.Find("ul[data-trainable-ranks-list] li[data-trainable-spell-id]").Length(); got != 3 {
		t.Errorf("rows inside disclosure = %d, want 3", got)
	}
	if got := doc.Find(`[data-trainable-ranks="v1"] > details li[data-trainable-spell-id]`).Length(); got != 3 {
		t.Errorf("all trainable rows must live inside the disclosure, got %d", got)
	}
	// Empty state stays visible (honest empty) with no empty disclosure.
	empty := depthDruidStub()
	rec2 := doSlug(t, "/talents/druid", empty)
	doc2 := semtest.ParseHTML(t, rec2.Body.String())
	ranks := doc2.Find(`[data-trainable-ranks="v1"]`)
	if ranks.Find("details").Length() != 0 {
		t.Error("empty trainable ranks state should not render a disclosure")
	}
	if got := ranks.Find("[data-trainable-ranks-empty]").Length(); got != 1 {
		t.Errorf("empty trainable ranks note count = %d, want 1", got)
	}
	if strings.Contains(ranks.Find("[data-trainable-ranks-empty]").Parent().Text(), "No class trainer records") == false {
		t.Error("empty trainable ranks note missing from visible section")
	}
}

// TestEmptyTalentOrderCompactStatusBar verifies the empty Talent Order state is
// a slim status line (no bordered card) while a populated build keeps the
// original card + ol[data-talent-order-list] structure.
func TestEmptyTalentOrderCompactStatusBar(t *testing.T) {
	empty := doSlug(t, "/talents/mage", newPlannerStub())
	if empty.Code != http.StatusOK {
		t.Fatalf("GET /talents/mage status = %d, want 200", empty.Code)
	}
	doc := semtest.ParseHTML(t, empty.Body.String())
	bar := doc.Find(`[data-talent-order="v1"]`)
	if bar.Length() != 1 {
		t.Fatalf("empty talent order count = %d, want 1", bar.Length())
	}
	if cls, _ := bar.Attr("class"); strings.Contains(cls, "rounded-box") || strings.Contains(cls, "border") {
		t.Errorf("empty talent order still renders a bordered card (class=%q)", cls)
	}
	if !strings.Contains(bar.Text(), "Talent Order") {
		t.Error("empty talent order bar missing literal Talent Order label")
	}
	if got := strings.TrimSpace(bar.Find("[data-talent-order-empty]").Text()); got != "No points allocated yet — choose talents above to generate a talent order." {
		t.Errorf("empty text = %q", got)
	}
	if bar.Find("ol[data-talent-order-list]").Length() != 0 {
		t.Error("empty talent order rendered a list")
	}
	if got := strings.TrimSpace(doc.Find(`[data-talent-depth="v1"]`).AttrOr("class", "")); got == "" {
		t.Error("talent depth wrapper missing class")
	}

	seeded := doSlug(t, "/talents/mage?b=26:3,37:4", newPlannerStub())
	if seeded.Code != http.StatusOK {
		t.Fatalf("seeded /talents/mage status = %d, want 200", seeded.Code)
	}
	doc2 := semtest.ParseHTML(t, seeded.Body.String())
	card := doc2.Find(`[data-talent-order="v1"]`)
	if cls, _ := card.Attr("class"); !strings.Contains(cls, "rounded-box") {
		t.Errorf("populated talent order lost its card class (class=%q)", cls)
	}
	if got := card.Find("ol[data-talent-order-list] li[data-order-step]").Length(); got != 7 {
		t.Errorf("populated talent order rows = %d, want 7", got)
	}
	if card.Find("[data-talent-order-empty]").Length() != 0 {
		t.Error("populated talent order still rendered the empty note")
	}
}
