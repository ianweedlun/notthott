package ask

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func rowsViewRowHrefs(doc *goquery.Document, kind string) []string {
	var out []string
	doc.Find(`[data-rows-view="` + kind + `"] tr[data-rows-view-row="1"]`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Find("a").First().Attr("href")
		out = append(out, href)
	})
	return out
}

func assertRowsViewHeadingHierarchy(t *testing.T, doc *goquery.Document) {
	t.Helper()
	seenH2 := false
	doc.Find("h1, h2, h3").Each(func(_ int, s *goquery.Selection) {
		tag := goquery.NodeName(s)
		switch tag {
		case "h2":
			seenH2 = true
		case "h3":
			if !seenH2 {
				t.Errorf("heading level skip: <h3> %q appeared before any <h2>", s.Text())
			}
		}
	})
	if !seenH2 {
		t.Errorf("expected at least one <h2> before section <h3>")
	}
}

func TestItemSourcesViewTemplateConvertedAndParity(t *testing.T) {
	total := 3
	gapCount := 1
	des := []map[string]any{
		{"tier": "designed", "source_kind": "npc", "source_id": int64(3242), "chance": 100.0, "layer": "world:polestar"},
		{"tier": "designed", "source_kind": "object", "source_id": int64(555), "chance": nil, "layer": "world:polestar"},
	}
	rec := []map[string]any{
		{"tier": "recorded", "source_kind": "npc", "source_id": int64(4000), "chance": 25.0, "windows": int64(5), "layer": "world:eglink"},
	}
	rows := make([]map[string]any, 0, len(des)+len(rec))
	rows = append(rows, des...)
	rows = append(rows, rec...)
	view := &askengine.ViewPayload{
		Kind:         "item_sources",
		Item:         &askengine.ViewItemRef{ID: 10338, Name: "Dirty Leather Vest"},
		Availability: "partial",
		Cap:          100,
		TotalMatch:   &total,
		Designed:     des,
		Recorded:     rec,
		Rows:         rows,
		Gaps:         []askengine.GapEntry{{Code: "chance_not_recorded", Count: &gapCount}},
	}
	vm := AskViewModel{
		HasResult: true,
		Query:     "where does item 10338 drop?",
		Main:      "3 drop sources recorded for Dirty Leather Vest",
		Resp: askengine.Response{
			Status:     "partial",
			Intent:     "item_sources",
			Build:      "1.60.1.71619",
			Provenance: []string{"world:polestar"},
			View:       view,
		},
		ViewHTML: "<script>raw-rows-sentinel-xyz</script>",
	}

	if !convertedPresentation(vm) {
		t.Fatalf("expected convertedPresentation(vm) == true for item_sources")
	}
	if rawViewAllowed(vm) {
		t.Fatalf("expected rawViewAllowed(vm) == false for item_sources")
	}

	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	if strings.Contains(raw, "raw-rows-sentinel-xyz") {
		t.Fatalf("ViewHTML sentinel leaked into converted item_sources AskResult")
	}
	if fullDoc.Find(`[data-rows-view="item_sources"]`).Length() != 1 {
		t.Fatalf("expected exactly 1 [data-rows-view='item_sources'] root, got %d", fullDoc.Find(`[data-rows-view="item_sources"]`).Length())
	}
	trRows := visDoc.Find(`[data-rows-view="item_sources"] tr[data-rows-view-row="1"]`)
	if trRows.Length() != len(view.Rows) {
		t.Fatalf("expected %d tr[data-rows-view-row='1'], got %d", len(view.Rows), trRows.Length())
	}
	wantHrefs := []string{"/npcs/3242", "/objects/555", "/npcs/4000"}
	gotHrefs := rowsViewRowHrefs(fullDoc, "item_sources")
	if len(gotHrefs) != len(wantHrefs) {
		t.Fatalf("row href count = %d, want %d (%v)", len(gotHrefs), len(wantHrefs), gotHrefs)
	}
	for i := range wantHrefs {
		if gotHrefs[i] != wantHrefs[i] {
			t.Errorf("row %d first <a> href = %q, want %q", i, gotHrefs[i], wantHrefs[i])
		}
	}
	if fullDoc.Find(`h3`).Length() != 2 {
		t.Errorf("expected 2 section <h3> labels, got %d", fullDoc.Find(`h3`).Length())
	}
	visDoc.Find("th").Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(s.Text(), "_") {
			t.Errorf("snake_case <th> outside <details>: %q", s.Text())
		}
	})
	if !strings.Contains(visDoc.Text(), "chance not recorded") {
		t.Errorf("expected missing-chance human text in designed table")
	}
	if !strings.Contains(visDoc.Text(), "Gaps:") {
		t.Errorf("expected Gaps line in item_sources view")
	}
	assertRowsViewHeadingHierarchy(t, fullDoc)
}

func TestItemSourcesViewEmptyAvailabilityAndCapnote(t *testing.T) {
	vm := AskViewModel{
		HasResult: true,
		Main:      "No drop source recorded",
		Resp: askengine.Response{
			Status: "partial",
			Intent: "item_sources",
			View: &askengine.ViewPayload{
				Kind:         "item_sources",
				Item:         &askengine.ViewItemRef{ID: 77, Name: "Plain Vest"},
				Availability: "empty",
				Rows:         []map[string]any{},
			},
		},
	}
	raw, _, visDoc := renderAskResultForTemplateTest(t, vm)
	if strings.Count(raw, `data-rows-view="item_sources"`) != 1 {
		t.Fatalf("expected 1 item_sources root")
	}
	if !strings.Contains(visDoc.Text(), "No drop source recorded for Plain Vest in this build; this is not a claim that the item does not drop.") {
		t.Errorf("missing honest empty-availability text: %s", visDoc.Text())
	}
	if visDoc.Find(`tr[data-rows-view-row="1"]`).Length() != 0 {
		t.Errorf("expected 0 rows for empty availability")
	}

	// Truncated capnote links the item JSON API path.
	tot := 250
	truncView := &askengine.ViewPayload{
		Kind:         "item_sources",
		Item:         &askengine.ViewItemRef{ID: 2589, Name: "Linen Cloth"},
		Availability: "partial",
		Cap:          100,
		Truncated:    true,
		TotalMatch:   &tot,
		Designed:     []map[string]any{{"source_kind": "npc", "source_id": int64(3), "chance": 11.9}},
		Rows:         []map[string]any{{"source_kind": "npc", "source_id": int64(3), "chance": 11.9}},
	}
	vm2 := AskViewModel{
		HasResult: true,
		Main:      "250 drop sources",
		Resp: askengine.Response{
			Status: "partial", Intent: "item_sources", View: truncView,
		},
	}
	raw2, full2, _ := renderAskResultForTemplateTest(t, vm2)
	if !strings.Contains(raw2, "Showing first 100 of 250") {
		t.Errorf("missing capnote text: %s", raw2)
	}
	if full2.Find(`a[href="/api/v1/items/2589"]`).Length() != 1 {
		t.Errorf("expected item JSON API link in capnote")
	}
}

func TestVendorsSoldByViewTemplateConvertedAndParity(t *testing.T) {
	view := &askengine.ViewPayload{
		Kind: "vendors_sold_by",
		Rows: []map[string]any{
			{"npc_id": int64(4558), "name": "Lauren Newcomb", "stack": int64(1), "href": ""},
			{"npc_id": int64(4568), "name": "Anastasia Hartwell", "stack": int64(5), "href": "/npcs/4568"},
		},
	}
	vm := AskViewModel{
		HasResult: true,
		Query:     "who sells item 85?",
		Main:      "2 vendors sell Dirty Leather Vest",
		Resp: askengine.Response{
			Status:     "answered",
			Intent:     "vendors_sold_by",
			Build:      "1.60.1.71619",
			Provenance: []string{"world:eglink"},
			View:       view,
		},
		ViewHTML: "<script>raw-vendor-sentinel-xyz</script>",
	}
	if !convertedPresentation(vm) {
		t.Fatalf("expected convertedPresentation(vm) == true for vendors_sold_by")
	}
	if rawViewAllowed(vm) {
		t.Fatalf("expected rawViewAllowed(vm) == false for vendors_sold_by")
	}

	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	if strings.Contains(raw, "raw-vendor-sentinel-xyz") {
		t.Fatalf("ViewHTML sentinel leaked into converted vendors_sold_by AskResult")
	}
	if fullDoc.Find(`[data-rows-view="vendors_sold_by"]`).Length() != 1 {
		t.Fatalf("expected exactly 1 [data-rows-view='vendors_sold_by'] root")
	}
	trRows := visDoc.Find(`[data-rows-view="vendors_sold_by"] tr[data-rows-view-row="1"]`)
	if trRows.Length() != len(view.Rows) {
		t.Fatalf("expected %d tr[data-rows-view-row='1'], got %d", len(view.Rows), trRows.Length())
	}
	var ths []string
	visDoc.Find(`[data-rows-view="vendors_sold_by"] th`).Each(func(_ int, s *goquery.Selection) {
		ths = append(ths, strings.TrimSpace(s.Text()))
	})
	if strings.Join(ths, ",") != "Name,Stack" {
		t.Errorf("vendors headers = %v, want Name,Stack (redundant Record path column dropped)", ths)
	}
	firstRow := visDoc.Find(`[data-rows-view="vendors_sold_by"] tr[data-rows-view-row="1"]`).First().Text()
	if !strings.Contains(firstRow, "[Lauren Newcomb]") || !strings.Contains(firstRow, "#4558") {
		t.Errorf("vendors first row should collapse id into Name cell, got %q", firstRow)
	}
	if strings.Contains(visDoc.Text(), "/vendors/") || strings.Contains(visDoc.Text(), "/npcs/4558") {
		t.Errorf("vendors table leaked a raw record path as visible text: %q", visDoc.Text())
	}
	gotHrefs := rowsViewRowHrefs(fullDoc, "vendors_sold_by")
	wantHrefs := []string{"/npcs/4558", "/npcs/4568"}
	for i := range wantHrefs {
		if i >= len(gotHrefs) || gotHrefs[i] != wantHrefs[i] {
			t.Errorf("row %d first <a> href = %q, want %q", i, gotHrefs[i], wantHrefs[i])
		}
	}
	if fullDoc.Find(`a[href="/npcs/4558"]`).First().Text() != "[Lauren Newcomb]" {
		t.Errorf("expected house bracket link [Lauren Newcomb], got %q", fullDoc.Find(`a[href="/npcs/4558"]`).First().Text())
	}
	assertRowsViewHeadingHierarchy(t, fullDoc)
}

func TestTrainersTaughtByViewTemplateConvertedAndParity(t *testing.T) {
	view := &askengine.ViewPayload{
		Kind: "trainers_taught_by",
		Rows: []map[string]any{
			{"npc_id": int64(3047), "name": "Archmage Shymm", "href": "/npcs/3047"},
			{"npc_id": int64(4568), "name": "Anastasia Hartwell", "href": "/npcs/4568"},
		},
	}
	vm := AskViewModel{
		HasResult: true,
		Query:     "who teaches spell 116?",
		Main:      "2 recorded trainer(s) teach Frostbolt (#116)",
		Resp: askengine.Response{
			Status:     "answered",
			Intent:     "trainers_taught_by",
			Build:      "1.60.1.71619",
			Provenance: []string{"world:eglink"},
			View:       view,
		},
		ViewHTML: "<script>raw-trainer-sentinel-xyz</script>",
	}
	if !convertedPresentation(vm) {
		t.Fatalf("expected convertedPresentation(vm) == true for trainers_taught_by")
	}
	if rawViewAllowed(vm) {
		t.Fatalf("expected rawViewAllowed(vm) == false for trainers_taught_by")
	}

	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	if strings.Contains(raw, "raw-trainer-sentinel-xyz") {
		t.Fatalf("ViewHTML sentinel leaked into converted trainers_taught_by AskResult")
	}
	if fullDoc.Find(`[data-rows-view="trainers_taught_by"]`).Length() != 1 {
		t.Fatalf("expected exactly 1 [data-rows-view='trainers_taught_by'] root")
	}
	trRows := visDoc.Find(`[data-rows-view="trainers_taught_by"] tr[data-rows-view-row="1"]`)
	if trRows.Length() != len(view.Rows) {
		t.Fatalf("expected %d tr[data-rows-view-row='1'], got %d", len(view.Rows), trRows.Length())
	}
	var ths []string
	visDoc.Find(`[data-rows-view="trainers_taught_by"] th`).Each(func(_ int, s *goquery.Selection) {
		ths = append(ths, strings.TrimSpace(s.Text()))
	})
	if strings.Join(ths, ",") != "Name,Zone,Coords" {
		t.Errorf("trainers headers = %v, want Name,Zone,Coords", ths)
	}
	firstTrainerRow := visDoc.Find(`[data-rows-view="trainers_taught_by"] tr[data-rows-view-row="1"]`).First().Text()
	if !strings.Contains(firstTrainerRow, "[Archmage Shymm]") || !strings.Contains(firstTrainerRow, "#3047") {
		t.Errorf("trainers first row should collapse id into Name cell, got %q", firstTrainerRow)
	}
	gotHrefs := rowsViewRowHrefs(fullDoc, "trainers_taught_by")
	wantHrefs := []string{"/npcs/3047", "/npcs/4568"}
	for i := range wantHrefs {
		if i >= len(gotHrefs) || gotHrefs[i] != wantHrefs[i] {
			t.Errorf("row %d first <a> href = %q, want %q", i, gotHrefs[i], wantHrefs[i])
		}
	}
	if fullDoc.Find(`a[href="/npcs/3047"]`).First().Text() != "[Archmage Shymm]" {
		t.Errorf("expected house bracket link [Archmage Shymm], got %q", fullDoc.Find(`a[href="/npcs/3047"]`).First().Text())
	}
	assertRowsViewHeadingHierarchy(t, fullDoc)
}

func TestRowsViewsXSSEscapingAndNoTemplRaw(t *testing.T) {
	src, err := os.ReadFile("rows_views.templ")
	if err != nil {
		t.Fatalf("read rows_views.templ: %v", err)
	}
	if strings.Contains(string(src), "@templ.Raw") || strings.Contains(string(src), "templ.Raw") {
		t.Fatalf("rows_views.templ must not contain templ.Raw")
	}

	vendorView := &askengine.ViewPayload{
		Kind: "vendors_sold_by",
		Rows: []map[string]any{
			{"npc_id": int64(999), "name": "<script>alert(1)</script>", "stack": int64(1), "href": ""},
		},
	}
	var vbuf strings.Builder
	if err := VendorsSoldByView(vendorView).Render(context.Background(), &vbuf); err != nil {
		t.Fatalf("render VendorsSoldByView: %v", err)
	}
	vout := vbuf.String()
	if strings.Contains(vout, "<script>alert(1)</script>") {
		t.Fatalf("raw <script> tag leaked into rendered vendor HTML: %s", vout)
	}
	if !strings.Contains(vout, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("expected escaped script text in rendered vendor HTML: %s", vout)
	}
	if !strings.Contains(vout, `href="/npcs/999"`) {
		t.Fatalf("expected built /npcs/999 link for positive npc_id: %s", vout)
	}

	trainerView := &askengine.ViewPayload{
		Kind: "trainers_taught_by",
		Rows: []map[string]any{
			{"npc_id": int64(998), "name": "<script>alert(2)</script>", "href": "/npcs/998"},
		},
	}
	var tbuf strings.Builder
	if err := TrainersTaughtByView(trainerView).Render(context.Background(), &tbuf); err != nil {
		t.Fatalf("render TrainersTaughtByView: %v", err)
	}
	tout := tbuf.String()
	if strings.Contains(tout, "<script>alert(2)</script>") {
		t.Fatalf("raw <script> tag leaked into rendered trainer HTML: %s", tout)
	}
	if !strings.Contains(tout, "&lt;script&gt;alert(2)&lt;/script&gt;") {
		t.Fatalf("expected escaped script text in rendered trainer HTML: %s", tout)
	}

	itemView := &askengine.ViewPayload{
		Kind:         "item_sources",
		Item:         &askengine.ViewItemRef{ID: 1, Name: "<script>alert(3)</script>"},
		Availability: "empty",
	}
	var ibuf strings.Builder
	if err := ItemSourcesView(itemView).Render(context.Background(), &ibuf); err != nil {
		t.Fatalf("render ItemSourcesView: %v", err)
	}
	iout := ibuf.String()
	if strings.Contains(iout, "<script>alert(3)</script>") {
		t.Fatalf("raw <script> tag leaked into rendered item sources HTML: %s", iout)
	}
	if !strings.Contains(iout, "&lt;script&gt;alert(3)&lt;/script&gt;") {
		t.Fatalf("expected escaped item name in rendered item sources HTML: %s", iout)
	}
}

func TestRowsViewsIntentConversionAndRouteFallback(t *testing.T) {
	for _, intent := range []string{"item_sources", "vendors_sold_by", "trainers_taught_by"} {
		vm := AskViewModel{
			HasResult: true,
			Resp:      askengine.Response{Status: "answered", Intent: intent},
			ViewHTML:  "<div>legacy</div>",
		}
		if !convertedPresentation(vm) {
			t.Errorf("expected convertedPresentation == true for intent %s even without view", intent)
		}
		if rawViewAllowed(vm) {
			t.Errorf("expected rawViewAllowed == false for intent %s", intent)
		}
	}

	routeVM := AskViewModel{
		HasResult: true,
		Resp: askengine.Response{
			Status: "answered",
			Intent: "route",
			View:   &askengine.ViewPayload{Kind: "route"},
		},
		ViewHTML: "<div>legacy-route</div>",
	}
	if convertedPresentation(routeVM) {
		t.Fatalf("expected convertedPresentation == false for unconverted route view")
	}
	if !rawViewAllowed(routeVM) {
		t.Fatalf("expected rawViewAllowed == true for unconverted route view")
	}
}
