package talents

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestTalentClassS5ThreeTreeCards pins the owner-locked S5 Variant B DOM for
// /talents/<class>: three native <details class="tree-disc" open> cards as
// direct children of .trees-3col, each with a summary header (26px icon,
// <h2> tree name, data-tree-points counter, data-tree-reset button) and its
// own .tgrid canvas.
func TestTalentClassS5ThreeTreeCards(t *testing.T) {
	q := newPlannerStub()
	icons := map[string]int64{"81": 1111, "41": 2222, "61": 3333}
	for i := range q.tabs {
		q.tabs[i].SpellIconID = icons[q.tabs[i].ID]
	}
	rec := doSlug(t, "/talents/mage", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/mage status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())

	trees := doc.Find(`.trees-3col > details.tree-disc`)
	if got := trees.Length(); got != 3 {
		t.Fatalf(".trees-3col > details.tree-disc count = %d, want 3", got)
	}
	wantNames := []string{"Arcane", "Fire", "Frost"}
	wantIcons := []string{"/icons/1111.png", "/icons/2222.png", "/icons/3333.png"}
	trees.Each(func(i int, d *goquery.Selection) {
		if _, open := d.Attr("open"); !open {
			t.Errorf("tree %d is not SSR <details open>", i)
		}
		sum := d.Find("summary.tree-sum")
		if sum.Length() != 1 {
			t.Errorf("tree %d summary.tree-sum count = %d, want 1", i, sum.Length())
			return
		}
		// Header hook path: summary > section.tcalc-tree[data-tab-id] >
		// div.tc-tree-hd[id=tree-*][data-tree-header].
		hdr := sum.Find("section.tcalc-tree[data-tab-id] > div.tc-tree-hd[id^='tree-']")
		if hdr.Length() != 1 {
			t.Errorf("tree %d header path missing div.tc-tree-hd", i)
		} else if _, ok := hdr.Attr("data-tree-header"); !ok {
			t.Errorf("tree %d header div missing data-tree-header attribute", i)
		}
		if name := strings.TrimSpace(sum.Find("h2.tc-tree-name").Text()); name != wantNames[i] {
			t.Errorf("tree %d h2 = %q, want %q", i, name, wantNames[i])
		}
		img := sum.Find("img.tc-tree-ico[data-tree-icon]")
		if img.Length() != 1 {
			t.Errorf("tree %d tree icon missing", i)
		} else {
			if src, _ := img.Attr("src"); src != wantIcons[i] {
				t.Errorf("tree %d icon src = %q, want %q", i, src, wantIcons[i])
			}
			if w, _ := img.Attr("width"); w != "26" {
				t.Errorf("tree %d icon width = %q, want 26", i, w)
			}
			if h, _ := img.Attr("height"); h != "26" {
				t.Errorf("tree %d icon height = %q, want 26", i, h)
			}
		}
		pts := sum.Find("[data-tree-points]")
		if pts.Length() != 1 || strings.TrimSpace(pts.Text()) != "0/31" {
			t.Errorf("tree %d data-tree-points = %q (count %d), want 0/31", i, pts.Text(), pts.Length())
		}
		rst := sum.Find("button[data-tree-reset]")
		if rst.Length() != 1 {
			t.Errorf("tree %d button[data-tree-reset] count = %d, want 1", i, rst.Length())
		}
		if d.Find("article.talent-cell").Length() > 0 && d.Find(`.tgrid[data-tree-grid]`).Length() != 1 {
			t.Errorf("tree %d .tgrid canvas missing", i)
		}
	})

	// Interactive controls must not be nested inside the tree disclosure.
	if n := doc.Find(`.trees-3col > details.tree-disc article.talent-cell`).Length(); n != doc.Find(`article.talent-cell`).Length() {
		t.Errorf("all talent cells must live in the tree disclosures: got %d of %d", n, doc.Find(`article.talent-cell`).Length())
	}
}

// TestTalentClassS5PlannerBar pins the top planner-bar card: one unframed
// panel with the level input, the X / 51 points meter with mint unspent and
// 5px progress track, and the Copy link / Reset all quiet buttons (hidden until
// the calculator script unhides them), plus the closed planner help drawer.
func TestTalentClassS5PlannerBar(t *testing.T) {
	rec := doSlug(t, "/talents/mage?b=26:3,37:4", newPlannerStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/mage status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	panel := doc.Find("#talent-planner.planner-bar")
	if panel.Length() != 1 {
		t.Fatalf("#talent-planner.planner-bar count = %d, want 1", panel.Length())
	}
	if panel.Find(".rounded-box, .border, .card").Length() != 0 {
		t.Error("planner bar contains a nested bordered card")
	}
	if h := strings.TrimSpace(panel.Find("h2").Text()); h != "Talent planner" {
		t.Errorf("planner h2 = %q, want Talent planner", h)
	}
	if panel.Find("#talent-level[data-level-input][min='10'][value='60']").Length() != 1 {
		t.Error("level input missing or wrong default/min")
	}
	if got := strings.TrimSpace(panel.Find("[data-total-spent]").Text()); got != "7" {
		t.Errorf("[data-total-spent] = %q, want 7", got)
	}
	if got := strings.TrimSpace(panel.Find("[data-cap-label]").Text()); got != "51" {
		t.Errorf("[data-cap-label] = %q, want 51", got)
	}
	unspent := panel.Find(".t5-meter-unspent [data-available-points]")
	if unspent.Length() != 1 {
		t.Fatalf("meter unspent value count = %d, want 1", unspent.Length())
	}
	if got := strings.TrimSpace(unspent.Parent().Text()); got != "Unspent: 44" {
		t.Errorf("meter unspent label = %q, want Unspent: 44", got)
	}
	if panel.Find(".t5-meter-track .t5-meter-fill[data-meter-fill]").Length() != 1 {
		t.Error("meter progress fill missing")
	}
	if !strings.Contains(panel.Find("[data-meter-fill]").AttrOr("style", ""), "width:13%") {
		t.Errorf("meter fill style = %q, want width:13%% for 7/51", panel.Find("[data-meter-fill]").AttrOr("style", ""))
	}
	// Meter wording: "7 / 51 points".
	points := strings.Join(strings.Fields(panel.Find(".t5-meter-points").Text()), " ")
	if points != "7 / 51 points" {
		t.Errorf("meter points text = %q, want 7 / 51 points", points)
	}
	for _, sel := range []string{"button[data-planner-copy]", "button[data-planner-reset]"} {
		b := panel.Find(sel)
		if b.Length() != 1 {
			t.Fatalf("%s count = %d, want 1", sel, b.Length())
		}
		if _, hidden := b.Attr("hidden"); !hidden {
			t.Errorf("%s must stay hidden in SSR (JS unhides it)", sel)
		}
	}
	help := panel.Find("details[data-planner-help]")
	if help.Length() != 1 {
		t.Fatal("planner help drawer missing")
	}
	if _, ok := help.Attr("data-planner-help"); !ok {
		t.Fatal("planner help drawer missing data-planner-help attribute")
	}
	if _, open := help.Attr("open"); open {
		t.Error("planner help drawer must render closed")
	}
	if sum := strings.TrimSpace(help.Find("summary").Text()); sum != "How the planner works" {
		t.Errorf("planner help summary = %q", sum)
	}
	if help.Find("[data-planner-disclosure]").Length() != 1 {
		t.Error("planner disclosure text missing from help drawer")
	}
}

// TestTalentClassS5OrderAndDrawers pins the below-tree blocks: Talent Order
// card, closed Highest Trainable Ranks drawer, closed Single-tree views drawer,
// and the S5 accordion/arrow-recompute script hooks.
func TestTalentClassS5OrderAndDrawers(t *testing.T) {
	q := &depthStubQuerier{
		stubQuerier: newPlannerStub(),
		trainable: map[string][]TrainableRankRecord{
			"Mage": {
				{SpellID: "10157", SpellName: "Arcane Intellect", Level: 56, RankText: "Rank 5"},
				{SpellID: "25306", SpellName: "Fireball", Level: 60, RankText: "Rank 12"},
			},
		},
		trainableProv: map[string]TrainableRanksProvenance{"Mage": {TrainerSubname: "Mage Trainer"}},
	}
	rec := doSlug(t, "/talents/mage", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/mage status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	// Class page wrapper carries the S5 presentation styles.
	if !strings.Contains(body, ".trees-3col{display:grid;grid-template-columns:repeat(3,minmax(0,1fr))") {
		t.Error("three-tree grid CSS missing from class page")
	}
	if !strings.Contains(body, "max-width:1023px") {
		t.Error("mobile <1024px CSS missing from class page")
	}
	if !strings.Contains(body, `matchMedia("(max-width:1023px)")`) {
		t.Error("accordion init script missing matchMedia('(max-width:1023px)')")
	}
	if !strings.Contains(body, "ResizeObserver") {
		t.Error("arrow recompute ResizeObserver hook missing")
	}

	depth := doc.Find(`[data-talent-depth="v1"]`)
	if depth.Length() != 1 {
		t.Fatalf("depth wrapper count = %d, want 1", depth.Length())
	}
	if !strings.Contains(depth.AttrOr("class", ""), "t5-depth") {
		t.Errorf("depth wrapper class = %q, want t5-depth", depth.AttrOr("class", ""))
	}
	order := depth.Find(`[data-talent-order="v1"].order-box`)
	if order.Length() != 1 {
		t.Fatalf("empty Talent Order .order-box count = %d, want 1", order.Length())
	}
	if got := strings.TrimSpace(order.Find("[data-talent-order-empty]").Text()); got != "No points allocated yet — choose talents above to generate a talent order." {
		t.Errorf("empty order text = %q", got)
	}
	if order.Find("ol[data-talent-order-list]").Length() != 0 {
		t.Error("empty talent order rendered a list")
	}
	ranks := depth.Find(`[data-trainable-ranks="v1"]`)
	if ranks.Length() != 1 {
		t.Fatalf("trainable ranks section count = %d, want 1", ranks.Length())
	}
	det := ranks.Children().Filter("details[data-trainable-ranks-details]")
	if det.Length() != 1 {
		t.Fatalf("trainable ranks drawer missing")
	}
	if _, open := det.Attr("open"); open {
		t.Error("trainable ranks drawer must render closed")
	}
	if got := strings.TrimSpace(det.Find("summary").Text()); !strings.Contains(got, "Highest Trainable Ranks") || !strings.Contains(got, "(2 spells)") {
		t.Errorf("trainable summary = %q, want Highest Trainable Ranks (2 spells)", got)
	}
	if got := det.Find("ul[data-trainable-ranks-list] li[data-trainable-spell-id]").Length(); got != 2 {
		t.Errorf("trainable rows = %d, want 2", got)
	}
	stv := doc.Find(`details[data-single-tree-views]`)
	if stv.Length() != 1 {
		t.Fatalf("single-tree views drawer count = %d, want 1", stv.Length())
	}
	if _, open := stv.Attr("open"); open {
		t.Error("single-tree views drawer must render closed")
	}
	if got := stv.Find("a[href='/talents/81']").Length(); got != 1 {
		t.Errorf("single-tree views links = %d, want 1", got)
	}
}

// TestTalentClassS5CellHooksPreserved guards every calculator/tooltip DOM hook
// on the talent tiles: article.talent-cell attributes, spell links with
// data-notthott="spell:<id>", rank badge, screen-reader pips, and add button.
func TestTalentClassS5CellHooksPreserved(t *testing.T) {
	rec := doSlug(t, "/talents/mage", newPlannerStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/mage status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	cells := doc.Find("article.talent-cell")
	if cells.Length() == 0 {
		t.Fatal("no talent cells rendered")
	}
	wantAttrs := []string{"data-talent-id", "data-tab-id", "data-col", "data-max-rank", "data-tier", "data-prereq", "data-rank", "data-spell-id", "data-description"}
	links := map[string]bool{}
	spellCells := 0
	cells.Each(func(_ int, c *goquery.Selection) {
		for _, a := range wantAttrs {
			if _, ok := c.Attr(a); !ok {
				t.Errorf("talent cell missing %s attribute", a)
			}
		}
		if c.Find(".tcell-bubble[data-rank-text]").Length() != 1 {
			t.Error("talent cell missing rank badge .tcell-bubble[data-rank-text]")
		}
		if c.Find(".tcell-sr").Length() != 1 {
			t.Error("talent cell missing .tcell-sr pips")
		}
		if c.Find("button[data-talent-add][hidden]").Length() != 1 {
			t.Error("talent cell add button missing or not hidden in SSR")
		}
		sid, _ := c.Attr("data-spell-id")
		if sid == "" {
			return
		}
		spellCells++
		a := c.Find("a[data-notthott]")
		if a.Length() != 1 {
			t.Errorf("cell %s spell link count = %d, want 1", sid, a.Length())
			return
		}
		if got, _ := a.Attr("data-notthott"); got != "spell:"+sid {
			t.Errorf("cell %s data-notthott = %q, want spell:%s", sid, got, sid)
		}
		if href, _ := a.Attr("href"); href != "/spells/"+sid {
			t.Errorf("cell %s href = %q, want /spells/%s", sid, href, sid)
		}
		links[sid] = true
	})
	if len(links) != spellCells {
		t.Errorf("distinct spell links = %d, want %d", len(links), spellCells)
	}
}

// TestTalentClassS5PopulatedOrder verifies a seeded ?b= build keeps the live
// Talent Order card contract (card class, ordered rows, bracketed links).
func TestTalentClassS5PopulatedOrder(t *testing.T) {
	q := newPlannerStub()
	fire := plannerFireTalents()
	fire[0].SpellID = "11078"
	fire[1].SpellID = "11129"
	q.talents["41"] = fire
	frost := plannerFrostTalents()
	frost[1].SpellID = "116"
	q.talents["61"] = frost
	rec := doSlug(t, "/talents/mage?b=26:3,37:4", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/mage?b=... status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	card := doc.Find(`[data-talent-order="v1"]`)
	if card.Length() != 1 {
		t.Fatalf("talent order card count = %d, want 1", card.Length())
	}
	if cls, _ := card.Attr("class"); !strings.Contains(cls, "rounded-box") || !strings.Contains(cls, "order-box") {
		t.Errorf("populated order card class = %q, want rounded-box order-box", cls)
	}
	rows := card.Find("ol[data-talent-order-list] li[data-order-step]")
	if rows.Length() != 7 {
		t.Fatalf("order rows = %d, want 7", rows.Length())
	}
	rows.Each(func(i int, s *goquery.Selection) {
		if step, _ := s.Attr("data-order-step"); step != strconv.Itoa(i+1) {
			t.Errorf("row %d data-order-step = %q, want %d", i, step, i+1)
		}
		a := s.Find("a[href^='/spells/']")
		if a.Length() != 1 {
			t.Errorf("row %d spell link count = %d, want 1", i, a.Length())
			return
		}
		if txt := strings.TrimSpace(a.Text()); !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
			t.Errorf("row %d link text = %q, want bracketed [Name]", i, txt)
		}
		if !strings.Contains(s.Text(), "(rank ") {
			t.Errorf("row %d missing (rank N) suffix: %q", i, s.Text())
		}
	})
}

// TestTalentSingleTreePageStaysS5Clean confirms the S5 B three-tree layout is
// scoped to the class slug route; /talents/<tabID> keeps its single-tree grid.
func TestTalentSingleTreePageStaysS5Clean(t *testing.T) {
	rec := doSlug(t, "/talents/41", newPlannerStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/41 status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if doc.Find(".trees-3col").Length() != 0 {
		t.Error("single-tree page unexpectedly rendered .trees-3col")
	}
	if doc.Find("section.tcalc-tree").Length() != 0 {
		t.Error("single-tree page unexpectedly rendered .tcalc-tree wrapper")
	}
	if doc.Find("tr[data-tier]").Length() == 0 {
		t.Error("single-tree page lost its tier table")
	}
}
