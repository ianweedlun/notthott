package layerindex

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func assertHouseDOMHooksAndFragmentHrefs(t *testing.T, label, body string) {
	t.Helper()
	doc := semtest.ParseHTML(t, body)
	if n := doc.Find("details.prov-drawer, [class~='prov-drawer']").Length(); n != 0 {
		t.Errorf("%s: prov-drawer elements in DOM = %d, want 0", label, n)
	}
	seen := map[string]int{}
	doc.Find("body [id]").Each(func(_ int, s *goquery.Selection) {
		id, _ := s.Attr("id")
		seen[id]++
	})
	for id, n := range seen {
		if n != 1 {
			t.Errorf("%s: duplicate DOM id %q rendered %d times", label, id, n)
		}
	}
	fragLinks := 0
	doc.Find(`a[href^="#"]`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		fragLinks++
		if href == "#" || len(href) <= 1 {
			t.Errorf("%s: empty fragment link href=%q", label, href)
			return
		}
		target := strings.TrimPrefix(href, "#")
		if doc.Find(`[id="`+target+`"]`).Length() == 0 {
			t.Errorf("%s: fragment href %q has no matching id in DOM", label, href)
		}
	})
	if fragLinks == 0 {
		t.Errorf("%s: expected at least the shell skip-link fragment href to verify", label)
	}
}

func TestW4DVendorsIndexHouseGridCleanAnd390ColumnClass(t *testing.T) {
	store := &stubIndexStore{
		meta:        oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		vendorTotal: 2,
		vendorRows: []oracle2.VendorIndexRow{
			{NPCID: 10, Name: strp("Susan"), EntriesCount: 4, DistinctItems: 3, Layer: "world:eglink"},
			{NPCID: 66, Name: strp("Tharynn Bouden"), EntriesCount: 8, DistinctItems: 5, Layer: "world:eglink"},
		},
	}
	rec := layerGet(handleVendors, store, "/vendors")
	if rec.Code != http.StatusOK {
		t.Fatalf("/vendors status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	tbl := doc.Find("table.sources-table").First()
	if tbl.Length() != 1 {
		t.Fatalf("table.sources-table count = %d, want 1", tbl.Length())
	}
	tcls := tbl.AttrOr("class", "")
	for _, want := range []string{"sources-table", "grid"} {
		if !strings.Contains(tcls, want) {
			t.Errorf("table class = %q, missing %q alongside original hooks", tcls, want)
		}
	}

	for _, bad := range []string{"world:", "annot:", "Data from", "CC BY"} {
		if strings.Contains(body, bad) {
			t.Errorf("/vendors HTML contains provenance/layer string %q", bad)
		}
	}

	// 390 column-hide class sits on BOTH <th> and <td> of the secondary non-link
	// Items column while <td> stays in the DOM; primary Vendor link column stays visible.
	th := tbl.Find("thead th")
	if th.Length() != 2 || strings.TrimSpace(th.Eq(0).Text()) != "Vendor" {
		t.Fatalf("vendors thead headers = %d, want 2 starting with Vendor", th.Length())
	}
	if cls := th.Eq(0).AttrOr("class", ""); strings.Contains(cls, "col-vendor-items") {
		t.Errorf("primary Vendor <th> must not carry mobile-hide class: %q", cls)
	}
	if cls := th.Eq(1).AttrOr("class", ""); !strings.Contains(cls, "col-vendor-items") {
		t.Errorf("secondary Items <th> class = %q, want col-vendor-items", cls)
	}
	rows := tbl.Find("tbody tr")
	if rows.Length() != 2 {
		t.Fatalf("vendors rows = %d, want 2", rows.Length())
	}
	rows.Each(func(i int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if tds.Length() != 2 {
			t.Fatalf("row %d <td> count = %d, want 2 (mobile-hide <td> stays in DOM)", i, tds.Length())
		}
		if cls := tds.Eq(0).AttrOr("class", ""); strings.Contains(cls, "col-vendor-items") {
			t.Errorf("row %d primary Vendor <td> carries mobile-hide class %q", i, cls)
		}
		if cls := tds.Eq(1).AttrOr("class", ""); !strings.Contains(cls, "col-vendor-items") {
			t.Errorf("row %d Items <td> class = %q, want col-vendor-items", i, cls)
		}
	})
	if !strings.Contains(body, "@media (max-width: 767px)") ||
		!strings.Contains(body, ".sp table.vendors-idx-table.grid .col-vendor-items { display: none; }") {
		t.Error("scoped @media (max-width: 767px) display:none rule for .col-vendor-items missing")
	}

	assertHouseDOMHooksAndFragmentHrefs(t, "/vendors", body)
}

func TestW4DTrainersIndexHouseGridAndCleanLayers(t *testing.T) {
	rec := layerGet(handleTrainers, newDesignTrainerStore(), "/trainers")
	if rec.Code != http.StatusOK {
		t.Fatalf("/trainers status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	tbl := doc.Find("table.sources-table").First()
	tcls := tbl.AttrOr("class", "")
	for _, want := range []string{"sources-table", "trainers-idx-table", "grid"} {
		if !strings.Contains(tcls, want) {
			t.Errorf("trainers table class = %q, missing %q", tcls, want)
		}
	}
	for _, bad := range []string{"world:", "annot:", "Data from"} {
		if strings.Contains(body, bad) {
			t.Errorf("/trainers HTML contains provenance/layer string %q", bad)
		}
	}
	form := doc.Find("form.bfilters").First()
	if form.Length() != 1 || form.AttrOr("hx-target", "") != "#browse-results" || form.AttrOr("hx-swap", "") != "outerHTML" {
		t.Errorf("/trainers filter form hx contract changed")
	}
	assertHouseDOMHooksAndFragmentHrefs(t, "/trainers", body)
}

func TestW4DInPlaceHouseTableAndNoLayerStrings(t *testing.T) {
	vm := InPlaceVM{
		Meta:       render.PageMeta{Title: "In-place trainers", Build: "1.60.1.71619"},
		Title:      "In-place trainers",
		Lead:       "Held trainer-subname labels joined to zone names.",
		MetaLine:   "poison layer world:polestar (world:eglink)",
		Total:      2,
		Page:       1,
		PageSize:   20,
		LastPage:   1,
		Start:      1,
		End:        2,
		Count:      InPlaceCount{Showing: "1–2 of 2", Split: "298 zoned / 118 zone 0 / 86 NULL", Across: "502", Context: "all held labels"},
		HasFilters: false,
		ZoneOptions: []FilterOption{
			{Value: "", Label: "Any zone"},
			{Value: "12", Label: "Elwynn Forest (#12)"},
		},
		Rows: []InPlaceRow{
			{
				ID: 198, Href: "/npcs/198", Name: "Khelden Bremen", Label: "Mage Trainer",
				ZoneName: "Elwynn Forest", ZoneIDLabel: "#12",
				Source: "export / world:polestar", PGNote: "PG winner: Mage Trainer / world:eglink",
			},
			{
				ID: 223, Href: "/npcs/223", Name: "Dan Golthas", Label: "Warrior Trainer",
				ZoneName: "Stormwind City", ZoneIDLabel: "#1519",
				Source: "export / world:polestar",
			},
		},
		Provenance: oracle2.TrainerInPlaceProvenance{ExportLayer: "world:polestar", PGBuild: "1.60.1.71619"},
	}
	rec := httptest.NewRecorder()
	renderInPlace(rec, httptest.NewRequest(http.MethodGet, "/trainers/in_place", nil), vm)
	if rec.Code != http.StatusOK {
		t.Fatalf("/trainers/in_place status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	tbl := doc.Find("table.sources-table").First()
	tcls := tbl.AttrOr("class", "")
	for _, want := range []string{"sources-table", "trainers-table", "grid"} {
		if !strings.Contains(tcls, want) {
			t.Errorf("in-place table class = %q, missing %q", tcls, want)
		}
	}
	if got := tbl.Find("tbody tr").Length(); got != 2 {
		t.Errorf("in-place rows = %d, want 2", got)
	}
	for _, bad := range []string{"world:", "annot:", "Data from"} {
		if strings.Contains(body, bad) {
			t.Errorf("/trainers/in_place HTML contains provenance/layer string %q", bad)
		}
	}
	if !strings.Contains(body, `<nav class="flex items-center gap-3 text-xs" aria-label="Pages">`) {
		t.Errorf("in-place pagination nav markup missing")
	}
	assertHouseDOMHooksAndFragmentHrefs(t, "/trainers/in_place", body)
}

func TestW4DRaresAndTrainerDetailHouseCleanUI(t *testing.T) {
	t.Run("rares-index", func(t *testing.T) {
		rec := rareGet(rareTestQuerier(), "/rares")
		if rec.Code != http.StatusOK {
			t.Fatalf("/rares status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		tbl := doc.Find("table.rare-index-table").First()
		tcls := tbl.AttrOr("class", "")
		for _, want := range []string{"rare-index-table", "sources-table", "grid"} {
			if !strings.Contains(tcls, want) {
				t.Errorf("rare-index-table class = %q, missing %q", tcls, want)
			}
		}
		assertHouseDOMHooksAndFragmentHrefs(t, "/rares", body)
	})

	t.Run("rare-detail", func(t *testing.T) {
		rec := rareGet(rareTestQuerier(), "/rares/1001")
		if rec.Code != http.StatusOK {
			t.Fatalf("/rares/1001 status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Gruff Swiftbite" {
			t.Errorf("rare detail h1 = %q, want Gruff Swiftbite", got)
		}
		tbl := doc.Find("table.rare-points-table").First()
		for _, want := range []string{"rare-points-table", "sources-table", "grid"} {
			if !strings.Contains(tbl.AttrOr("class", ""), want) {
				t.Errorf("rare-points-table class missing %q", want)
			}
		}
		if got := tbl.Find("tbody tr.rare-point-row").Length(); got != 2 {
			t.Errorf("rare-point-row rows = %d, want 2", got)
		}
		if strings.Contains(body, "world:") || strings.Contains(body, "annot:") {
			t.Errorf("rare detail HTML contains layer strings")
		}
		h1Pos := strings.Index(body, "<h1")
		krowPos := strings.Index(body, `<div class="krow">`)
		if h1Pos < 0 || krowPos <= h1Pos {
			t.Errorf("rare detail dateline .krow must sit below h1 (h1=%d krow=%d)", h1Pos, krowPos)
		}
		assertHouseDOMHooksAndFragmentHrefs(t, "/rares/1001", body)
	})

	t.Run("trainer-detail", func(t *testing.T) {
		core := &oracle2.TrainerRecordCore{
			Availability: "available",
			Fields:       map[string]any{"npc_id": int64(198), "name": "Khelden Bremen"},
			Layers:       map[string]string{"world:eglink": "available", "annot:cjber": "available"},
			Recorded: map[string]any{
				"availability": "available", "services_count": 1,
				"last_seen": "2026-12-20",
				"positions": []map[string]any{{"ui_map": int64(1429), "zone_id": int64(12), "zone_name": "Elwynn Forest", "map_x": 0.5, "map_y": 0.25}},
				"services":  []map[string]any{{"spell_id": int64(116), "name": "Frostbolt", "rank_text": "Rank 1", "level": int64(1), "entry_sources": int64(3)}},
			},
			ClassTrainer: map[string]any{
				"class": "MAGE", "trainer_index": 0, "class_spell_count": 1, "confidence": "server-derived, low confidence",
				"spells": []map[string]any{{"spell_id": int64(116), "name": "Frostbolt", "level": int64(1), "fee_copper": int64(10), "skill_line": int64(6)}},
			},
			TrainerSets: []map[string]any{{
				"set_id": int64(1), "confidence": "server-derived, low confidence",
				"recipes": []map[string]any{{"spell_id": int64(2153), "name": "Linen Pants", "resolved": true, "fee_copper": int64(10)}},
			}},
		}
		vm := buildTrainerDetailVM(198, core, oracle2.BuildMeta{TargetBuild: "1.60.1.71619"})
		vm.Meta = render.PageMeta{Title: vm.Name, Build: "1.60.1.71619"}
		var buf bytes.Buffer
		if err := TrainerDetailPage(vm).Render(context.Background(), &buf); err != nil {
			t.Fatalf("render TrainerDetailPage: %v", err)
		}
		body := buf.String()
		doc := semtest.ParseHTML(t, body)

		for _, id := range []string{"eg-recorded", "cjber-class", "cjber-sets"} {
			sec := doc.Find("#" + id)
			if sec.Length() != 1 || sec.Find("table").Length() == 0 {
				t.Errorf("#%s missing or has no <table> inside", id)
			}
		}
		if n := doc.Find("#cjber-sets table th").Length(); n != 5 {
			t.Errorf("#cjber-sets table th count = %d, want 5", n)
		}
		if !strings.Contains(doc.Find("#cjber-sets table").AttrOr("class", ""), "grid") {
			t.Errorf("#cjber-sets table missing grid class")
		}
		for _, bad := range []string{"world:", "annot:"} {
			if strings.Contains(body, bad) {
				t.Errorf("trainer detail HTML contains %q layer string", bad)
			}
		}
		h1Pos := strings.Index(body, "<h1")
		krowPos := strings.Index(body, `<div class="krow">`)
		if h1Pos < 0 || krowPos <= h1Pos {
			t.Errorf("trainer detail .krow dateline must sit below h1 (h1=%d krow=%d)", h1Pos, krowPos)
		}
		// No build version (1.60...) in <main> outside closed <details>.
		vis := doc.Find("main").First()
		vis.Find("details, script, style").Remove()
		if strings.Contains(vis.Text(), "1.60") {
			t.Errorf("trainer detail <main> renders build version outside <details>")
		}
		assertHouseDOMHooksAndFragmentHrefs(t, "/trainers/198", body)
	})
}
