package records

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/a-h/templ"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// Detail-page icon <img> tags must only render when the icon sidecar holds the
// PNG. With no sidecar dir configured (hermetic default) every positive IconID
// keeps its original <img> output; with a sidecar dir set, missing PNGs turn
// into neutral slot spans instead of broken image requests.

type detailIconGateFixture struct {
	name   string
	comp   templ.Component
	iconID int64
}

func detailLink(href, name string) LinkedEntity {
	q := 3
	return LinkedEntity{Href: href, Name: name, Quality: &q}
}

func detailIconGateFixtures() []detailIconGateFixture {
	return []detailIconGateFixture{
		{
			name:   "item-hero",
			comp:   recItemTooltipCard(DetailViewModel{Meta: kindMetas["item"], ID: "10057", Name: "Duskwoven Tunic", IconID: 135812}),
			iconID: 135812,
		},
		{
			name:   "spell-hero",
			comp:   recSpellTooltipCard(DetailViewModel{Meta: kindMetas["spell"], ID: "116", Name: "Fireball", IconID: 135812}),
			iconID: 135812,
		},
		{
			name:   "generic-detail",
			comp:   DetailPage(render.PageMeta{Title: "Synthetic Object", Build: "1.60.1.71619"}, DetailViewModel{Meta: kindMetas["object"], ID: "182098", Name: "Synthetic Object Name", IconID: 7967614}),
			iconID: 7967614,
		},
		{
			name: "vendor-extras",
			comp: VendorExtrasSections(VendorExtrasVM{
				StockTotal: 1,
				Build:      "1.60.1.71619",
				Stock: []VendorStockRowVM{{
					ItemLink:    detailLink("/items/2592", "Test Cloth"),
					IconID:      1234,
					StackText:   "1",
					PriceText:   "1s 24c",
					PriceCopper: 124,
				}},
			}),
			iconID: 1234,
		},
		{
			name: "npc-sells",
			comp: NPCSellsTable(NPCVendorStockVM{Total: 1}, []NPCVendorStockRowVM{{
				ItemID:    2592,
				ItemLink:  detailLink("/items/2592", "Test Cloth"),
				IconID:    1234,
				SourceKey: "recorded",
				StackText: "1",
				CostText:  "1s",
			}}),
			iconID: 1234,
		},
		{
			name: "npc-loot",
			comp: NPCLootTable(NPCLootVM{Total: 1}, []NPCLootRowVM{{
				ItemID:    2592,
				ItemLink:  detailLink("/items/2592", "Test Cloth"),
				IconID:    1234,
				SourceKey: "recorded",
				RateText:  "5%",
			}}, false),
			iconID: 1234,
		},
		{
			name: "spell-learned-from",
			comp: spellLearnedFromBlock(SpellTrainersVM{
				LearnedFrom: []SpellLearnedFromVM{{
					ItemLink: detailLink("/items/123", "Tome of Fireball"),
					IconID:   135812,
				}},
				LearnedFromTotal: 1,
			}),
			iconID: 135812,
		},
	}
}

func renderIconGateFixture(t *testing.T, c templ.Component) (string, *goquery.Document) {
	t.Helper()
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("parse HTML: %v", err)
	}
	return html, doc
}

func TestDetailIconsHermeticDefaultEmitsImages(t *testing.T) {
	SetIconDir("")
	t.Cleanup(func() { SetIconDir("") })

	for _, f := range detailIconGateFixtures() {
		html, doc := renderIconGateFixture(t, f.comp)
		sel := "img[src='/icons/" + strconv.FormatInt(f.iconID, 10) + ".png']"
		if doc.Find(sel).Length() == 0 {
			t.Errorf("%s: hermetic default missing %s", f.name, sel)
		}
		if strings.Contains(html, `aria-hidden="true"></span>`) {
			t.Errorf("%s: hermetic default emitted a neutral slot span", f.name)
		}
	}
}

func TestDetailIconsMissingSidecarRenderSlots(t *testing.T) {
	SetIconDir(t.TempDir())
	t.Cleanup(func() { SetIconDir("") })

	for _, f := range detailIconGateFixtures() {
		html, doc := renderIconGateFixture(t, f.comp)
		if n := doc.Find("img[src*='/icons/']").Length(); n != 0 {
			t.Errorf("%s: missing sidecar rendered %d icon <img> elements, want 0", f.name, n)
		}
		if n := doc.Find("img").Length(); n != 0 {
			t.Errorf("%s: missing sidecar rendered %d <img> elements, want 0", f.name, n)
		}
		if n := doc.Find("[data-icon-state]").Length(); n != 0 {
			t.Errorf("%s: rendered forbidden data-icon-state attribute", f.name)
		}
		wantTTSlot := 0
		switch f.name {
		case "item-hero", "spell-hero", "generic-detail", "spell-learned-from":
			wantTTSlot = 1
		}
		if n := strings.Count(html, `class="tt-icon inline-flex items-center justify-center w-6 h-6 rounded border border-neutral bg-base-300 shrink-0" aria-hidden="true"`); n != wantTTSlot {
			t.Errorf("%s: neutral tt-icon slot count = %d, want %d", f.name, n, wantTTSlot)
		}
	}

	// Hero cards keep their outer .tooltip-hero containers when the icon is absent.
	spellHTML, spellDoc := renderIconGateFixture(t, detailIconGateFixtures()[1].comp)
	if n := spellDoc.Find("div.tooltip-hero.spell-tooltip-hero").Length(); n != 1 {
		t.Errorf("spell hero tooltip-hero card count = %d, want 1", n)
	}
	if !strings.Contains(spellHTML, `class="rec-tt-top"`) {
		t.Errorf("spell hero missing rec-tt-top wrapper")
	}

	// Row tables keep their <tr> structure and get the 22px slot span per row.
	rowFixtures := map[string]int{
		"vendor-extras": 1,
		"npc-sells":     1,
		"npc-loot":      1,
	}
	for _, f := range detailIconGateFixtures() {
		wantRows, ok := rowFixtures[f.name]
		if !ok {
			continue
		}
		html, doc := renderIconGateFixture(t, f.comp)
		if n := doc.Find("span.rec-row-ic").Length(); n != wantRows {
			t.Errorf("%s: slot span count = %d, want %d", f.name, n, wantRows)
		}
		doc.Find("span.rec-row-ic").Each(func(_ int, s *goquery.Selection) {
			style, _ := s.Attr("style")
			if !strings.Contains(style, "width:22px") || !strings.Contains(style, "height:22px") {
				t.Errorf("%s: slot span style = %q, want 22px width/height", f.name, style)
			}
		})
		if n := doc.Find("tr[data-stock-price]").Length(); f.name == "vendor-extras" && n != wantRows {
			t.Errorf("vendor-extras: stock row count = %d, want %d", n, wantRows)
		}
		if n := doc.Find("tr[data-vendor-stock-row]").Length(); f.name == "npc-sells" && n != wantRows {
			t.Errorf("npc-sells: stock row count = %d, want %d", n, wantRows)
		}
		if n := doc.Find("tr[data-npc-loot-row]").Length(); f.name == "npc-loot" && n != wantRows {
			t.Errorf("npc-loot: loot row count = %d, want %d", n, wantRows)
		}
		if n := doc.Find("tr").Length(); f.name == "npc-loot" && n != wantRows+1 {
			t.Errorf("npc-loot: total <tr> count = %d, want %d (header + rows)", n, wantRows+1)
		}
		if strings.Contains(html, "<img") {
			t.Errorf("%s: row table still emitted an <img> with missing sidecar", f.name)
		}
	}
}

func TestDetailIconGateSidecarPresenceToggles(t *testing.T) {
	dir := t.TempDir()
	SetIconDir(dir)
	t.Cleanup(func() { SetIconDir("") })

	if browseIconAvailable(135812) {
		t.Fatalf("browseIconAvailable(135812) = true in empty sidecar dir")
	}
	if browseIconAvailable(0) {
		t.Fatalf("browseIconAvailable(0) = true, want false")
	}

	itemVM := DetailViewModel{Meta: kindMetas["item"], ID: "10057", Name: "Duskwoven Tunic", IconID: 135812}
	_, doc := renderIconGateFixture(t, recItemTooltipCard(itemVM))
	if n := doc.Find("img[src='/icons/135812.png']").Length(); n != 0 {
		t.Fatalf("empty sidecar dir still rendered %d icon <img>", n)
	}
	if n := doc.Find("span.tt-icon[aria-hidden='true']").Length(); n != 1 {
		t.Fatalf("empty sidecar dir missing neutral hero slot span")
	}

	if err := os.WriteFile(filepath.Join(dir, "135812.png"), []byte("\x89PNG\r\n\x1a\n"), 0o644); err != nil {
		t.Fatalf("write icon png: %v", err)
	}
	if !browseIconAvailable(135812) {
		t.Fatalf("browseIconAvailable(135812) = false after writing PNG")
	}

	html, doc := renderIconGateFixture(t, recItemTooltipCard(itemVM))
	if n := doc.Find("img[src='/icons/135812.png']").Length(); n != 1 {
		t.Errorf("present sidecar PNG rendered %d icon <img>, want 1", n)
	}
	if strings.Contains(html, `aria-hidden="true"></span>`) {
		t.Errorf("present sidecar PNG still emitted neutral slot span")
	}

	learned := spellLearnedFromBlock(SpellTrainersVM{
		LearnedFrom: []SpellLearnedFromVM{{
			ItemLink: detailLink("/items/123", "Tome of Fireball"),
			IconID:   135812,
		}},
		LearnedFromTotal: 1,
	})
	_, doc = renderIconGateFixture(t, learned)
	if n := doc.Find("img[src='/icons/135812.png']").Length(); n != 1 {
		t.Errorf("learned-from block rendered %d icon <img> with present PNG, want 1", n)
	}
}
