package talents

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type stubQuerier struct {
	meta    oracle2.BuildMeta
	tabs    []TabRecord
	talents map[string][]TalentRecord
	icons   map[string]int64
}

func (s *stubQuerier) BuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return s.meta, nil
}

func (s *stubQuerier) Tabs(context.Context) ([]TabRecord, error) {
	return s.tabs, nil
}

func (s *stubQuerier) Tab(_ context.Context, id string) (*TabRecord, error) {
	for i := range s.tabs {
		if s.tabs[i].ID == id {
			rec := s.tabs[i]
			return &rec, nil
		}
	}
	return nil, nil
}

func (s *stubQuerier) Talents(_ context.Context, tabID string) ([]TalentRecord, error) {
	return s.talents[tabID], nil
}

func (s *stubQuerier) SpellIcons(_ context.Context, _ []string) (map[string]int64, error) {
	return s.icons, nil
}

func testMeta() oracle2.BuildMeta {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 867117}
}

func fieldRow(id, prop, valueJSON string) oracle2.FieldRow {
	return oracle2.FieldRow{
		Kind:           "talent",
		EntityID:       id,
		Property:       prop,
		ValueJSON:      valueJSON,
		Rank:           "normal",
		Layer:          "client",
		Source:         "client:Talent." + prop,
		TargetBuild:    "1.60.1.71619",
		StatementCount: 1,
	}
}

func sampleTalents() []TalentRecord {
	return []TalentRecord{
		{
			ID:          "36",
			Name:        "Ignite",
			TabID:       "41",
			Tier:        1,
			ColumnIndex: 3,
			SpellID:     "11129",
			SpellRanks:  []string{"11129", "12345", "12346"},
			Prereqs:     []PrereqRef{{TalentID: "33", Rank: 2}},
			PrereqNames: map[string]string{"33": ""},
			Fields: []oracle2.FieldRow{
				fieldRow("36", "tab_id", "41"),
				fieldRow("36", "tier", "1"),
				fieldRow("36", "column_index", "3"),
				fieldRow("36", "spell_ranks", `[11129, 12345, 12346]`),
				fieldRow("36", "prereq_talents", `[{"rank": 2, "talent_id": 33}]`),
				fieldRow("36", "name", `"Ignite"`),
			},
		},
		{
			ID:          "32",
			Name:        "Blast Wave",
			TabID:       "41",
			Tier:        4,
			ColumnIndex: 2,
			SpellID:     "11113",
			SpellRanks:  []string{"11113"},
			Prereqs:     []PrereqRef{{TalentID: "29", Rank: 0}},
			PrereqNames: map[string]string{"29": "Improved Fireball"},
			Fields: []oracle2.FieldRow{
				fieldRow("32", "tab_id", "41"),
				fieldRow("32", "tier", "4"),
				fieldRow("32", "column_index", "2"),
				fieldRow("32", "flags", "1"),
				fieldRow("32", "class_mask_resolved", "128"),
				fieldRow("32", "spell_ranks", `[11113]`),
				fieldRow("32", "spell_id", "11113"),
				fieldRow("32", "prereq_talents", `[{"rank": 0, "talent_id": 29}]`),
				fieldRow("32", "name", `"Blast Wave"`),
			},
		},
		{
			ID:          "134",
			Name:        "",
			TabID:       "41",
			Tier:        0,
			ColumnIndex: 0,
			SpellID:     "12165",
			SpellRanks:  []string{"12165", "12830"},
			Fields: []oracle2.FieldRow{
				fieldRow("134", "tab_id", "41"),
				fieldRow("134", "tier", "0"),
				fieldRow("134", "column_index", "0"),
				fieldRow("134", "spell_ranks", `[12165, 12830]`),
				fieldRow("134", "name", `""`),
			},
		},
	}
}

func newTestStub() *stubQuerier {
	return &stubQuerier{
		meta: testMeta(),
		tabs: []TabRecord{
			{ID: "41", Name: "Fire", ClassName: "Mage", ClassMask: 128, OrderIndex: 1, TalentCount: 16},
			{ID: "61", Name: "Frost", ClassName: "Mage", ClassMask: 128, OrderIndex: 2, TalentCount: 17},
			{ID: "81", Name: "Arcane", ClassName: "Mage", ClassMask: 128, OrderIndex: 0, TalentCount: 16},
			{ID: "161", Name: "Arms", ClassName: "Warrior", ClassMask: 1, OrderIndex: 0, TalentCount: 18},
			{ID: "163", Name: "Protection", ClassName: "Warrior", ClassMask: 1, OrderIndex: 2, TalentCount: 17},
			{ID: "164", Name: "Fury", ClassName: "Warrior", ClassMask: 1, OrderIndex: 1, TalentCount: 17},
		},
		talents: map[string][]TalentRecord{
			"41": sampleTalents(),
		},
		icons: map[string]int64{"11113": 135903, "12165": 132150},
	}
}

func doBrowse(t *testing.T, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/talents", nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	return rec
}

func doTree(t *testing.T, target string, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	router := chi.NewRouter()
	router.Get("/talents/{id}", handleTree)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestBrowseGroupsClassesAndTrees(t *testing.T) {
	rec := doBrowse(t, newTestStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>Talents — Notthott</title>") {
		t.Error("browse page missing <title>Talents — Notthott</title>")
	}
	doc := semtest.ParseHTML(t, body)
	if doc.Find("h1").Length() != 1 || strings.TrimSpace(doc.Find("h1").Text()) != "Talents" {
		t.Errorf("browse page h1 = %q, want Talents", doc.Find("h1").Text())
	}
	sections := doc.Find("section[data-class]")
	if sections.Length() != 2 {
		t.Fatalf("class section count = %d, want 2", sections.Length())
	}
	firstClass, _ := sections.Eq(0).Attr("data-class")
	secondClass, _ := sections.Eq(1).Attr("data-class")
	if firstClass != "Warrior" || secondClass != "Mage" {
		t.Errorf("class order = %q,%q, want Warrior,Mage (mask bit order)", firstClass, secondClass)
	}
	sections.Each(func(_ int, s *goquery.Selection) {
		if s.Find("li[data-tab-id]").Length() != 3 {
			t.Errorf("class %q tree count = %d, want 3", s.AttrOr("data-class", ""), s.Find("li[data-tab-id]").Length())
		}
	})
	var mageIDs []string
	doc.Find("section[data-class='Mage'] li[data-tab-id]").Each(func(_ int, s *goquery.Selection) {
		id, _ := s.Attr("data-tab-id")
		mageIDs = append(mageIDs, id)
	})
	if strings.Join(mageIDs, ",") != "81,41,61" {
		t.Errorf("Mage tree order = %v, want [81 41 61] (order_index 0,1,2)", mageIDs)
	}
	arcane := doc.Find("a[href='/talents/81']")
	if arcane.Length() != 1 || strings.TrimSpace(arcane.Text()) != "[Arcane]" {
		t.Errorf("tree link = count %d text %q, want 1 [Arcane]", arcane.Length(), arcane.Text())
	}
	if !strings.Contains(body, "16 talents") || !strings.Contains(body, "17 talents") || !strings.Contains(body, "18 talents") {
		t.Error("browse page missing SQL talent count text per tree")
	}
	if !strings.Contains(body, "2 classes · 6 talent trees · 101 talents") {
		t.Error("browse page missing honest totals line")
	}
	if got := strings.Count(body, `<script src="/embed/tooltips.js" defer></script>`); got != 1 {
		t.Errorf("tooltips script count = %d, want 1", got)
	}
}

func TestBrowseEmptyState(t *testing.T) {
	q := &stubQuerier{meta: testMeta()}
	rec := doBrowse(t, q)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty browse status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"No talent trees in this index", "0 classes · 0 talent trees · 0 talents"} {
		if !strings.Contains(body, want) {
			t.Errorf("empty browse missing %q", want)
		}
	}
	if strings.Contains(body, "data-tab-id") {
		t.Error("empty browse rendered tree rows")
	}
}

func TestTreePageRendersTalentsGrid(t *testing.T) {
	rec := doTree(t, "/talents/41", newTestStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/41 status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	if !strings.Contains(body, "<title>Mage — Fire — Notthott</title>") {
		t.Errorf("tree page title missing; body head: %s", body[:minInt(len(body), 400)])
	}
	if h1 := strings.TrimSpace(doc.Find("h1").Text()); !strings.Contains(h1, "Mage — Fire") {
		t.Errorf("tree page h1 = %q, want Mage — Fire", h1)
	}
	if got := doc.Find("article.talent-cell").Length(); got != 3 {
		t.Fatalf("talent cell count = %d, want 3", got)
	}
	if got := doc.Find("tr[data-tier]").Length(); got != 5 {
		t.Errorf("tier row count = %d, want 5 (tiers 0..4)", got)
	}

	// Cell 32: Blast Wave, 1-pip max rank, resolved prerequisite, icon.
	c32 := doc.Find("article.talent-cell[data-talent-id='32']")
	if c32.Length() != 1 {
		t.Fatal("cell 32 not found")
	}
	link32 := c32.Find("a[href='/spells/11113']")
	if link32.Length() != 1 {
		t.Fatalf("cell 32 spell link count = %d, want 1", link32.Length())
	}
	if v, _ := link32.Attr("data-notthott"); v != "spell:11113" {
		t.Errorf("cell 32 data-notthott = %q, want spell:11113", v)
	}
	if text := strings.TrimSpace(link32.Text()); text != "[Blast Wave]" {
		t.Errorf("cell 32 link text = %q, want [Blast Wave]", text)
	}
	if pips := strings.TrimSpace(c32.Find(".talent-pips").Text()); pips != "●" {
		t.Errorf("cell 32 pips = %q, want one filled pip", pips)
	}
	if pre := strings.TrimSpace(c32.Find(".talent-prereq").Text()); pre != "Requires 1 point in [Improved Fireball]" {
		t.Errorf("cell 32 prereq text = %q", pre)
	}
	if c32.Find("img[src='/icons/135903.png']").Length() != 1 {
		t.Error("cell 32 missing derived spell icon /icons/135903.png")
	}

	// Cell 134: honest empty name, 2 pips, icon, no prereq.
	c134 := doc.Find("article.talent-cell[data-talent-id='134']")
	if c134.Length() != 1 {
		t.Fatal("cell 134 not found")
	}
	link134 := c134.Find("a[href='/spells/12165']")
	if link134.Length() != 1 {
		t.Fatalf("cell 134 spell link count = %d, want 1", link134.Length())
	}
	if v, _ := link134.Attr("data-notthott"); v != "spell:12165" {
		t.Errorf("cell 134 data-notthott = %q, want spell:12165", v)
	}
	if text := strings.TrimSpace(link134.Text()); text != "[(name not available)]" {
		t.Errorf("cell 134 link text = %q, want [(name not available)]", text)
	}
	if strings.Count(c134.Find(".talent-pips").Text(), "●") != 2 {
		t.Errorf("cell 134 pips = %q, want 2 filled pips", c134.Find(".talent-pips").Text())
	}
	if c134.Find(".talent-prereq").Length() != 0 {
		t.Error("cell 134 unexpectedly renders prerequisite text")
	}

	// Cell 36: 3 pips, unresolvable prereq name rendered honestly, no icon.
	c36 := doc.Find("article.talent-cell[data-talent-id='36']")
	if strings.Count(c36.Find(".talent-pips").Text(), "●") != 3 {
		t.Errorf("cell 36 pips = %q, want 3 filled pips", c36.Find(".talent-pips").Text())
	}
	if pre := strings.TrimSpace(c36.Find(".talent-prereq").Text()); pre != "Requires 3 points in [(name not available)]" {
		t.Errorf("cell 36 prereq text = %q", pre)
	}
	if c36.Find("img").Length() != 0 {
		t.Error("cell 36 should be text-only (no derived spell icon statement)")
	}

	// Grid placement: tier 4 row, column 3 (<td> index 2 after the row header).
	// The table displays 1-based tiers (1..7) while the internal model is
	// 0-based; the stub records carry 0-based tiers, so the display is +1.
	td := doc.Find("tr[data-tier='5'] td").Eq(2)
	if td.Find("article[data-talent-id='32']").Length() != 1 {
		t.Error("talent 32 not placed at tier 5 (display 1-based), column index 2")
	}
	td0 := doc.Find("tr[data-tier='1'] td").Eq(0)
	if td0.Find("article[data-talent-id='134']").Length() != 1 {
		t.Error("talent 134 not placed at tier 1 (display 1-based), column index 0")
	}

	// Tooltips script exactly once.
	if got := strings.Count(body, `<script src="/embed/tooltips.js" defer></script>`); got != 1 {
		t.Errorf("tooltips script count = %d, want 1", got)
	}

	// No raw snake_case key in visible label text; drawer labels are human.
	labels := []string{}
	c32.Find("summary, .talent-maxrank, .talent-prereq, .talent-pips, > a, > span").Each(func(_ int, s *goquery.Selection) {
		labels = append(labels, strings.TrimSpace(s.Text()))
	})
	for _, l := range labels {
		if strings.Contains(l, "_") {
			t.Errorf("visible cell label text %q contains an underscore", l)
		}
	}
	drawerLabels := []string{}
	doc.Find("footer details.prov-drawer div[data-field]").Each(func(_ int, s *goquery.Selection) {
		drawerLabels = append(drawerLabels, strings.TrimSpace(s.Find("div").First().Text()))
	})
	for _, l := range drawerLabels {
		if strings.Contains(l, "_") {
			t.Errorf("footer property label %q contains a raw snake_case key", l)
		}
	}
	wantLabels := map[string]bool{
		"Talent tree":      false,
		"Tier":             false,
		"Column":           false,
		"Flags":            false,
		"Class":            false,
		"Spell ranks (1)":  false,
		"Base spell":       false,
		"Requires talents": false,
		"Name":             false,
	}
	doc.Find("footer details.prov-drawer div[data-field]").Each(func(_ int, s *goquery.Selection) {
		lbl := strings.TrimSpace(s.Find("div").First().Text())
		if _, ok := wantLabels[lbl]; ok {
			wantLabels[lbl] = true
		}
	})
	for lbl, seen := range wantLabels {
		if !seen {
			t.Errorf("footer human label %q not rendered", lbl)
		}
	}
	// Provenance moved to the page footer: no per-cell drawer, one closed footer drawer with <code>.
	if c32.Find("details.prov-drawer").Length() != 0 {
		t.Errorf("cell 32 details drawer count = %d, want 0", c32.Find("details.prov-drawer").Length())
	}
	if got := doc.Find("article.talent-cell details.prov-drawer").Length(); got != 0 {
		t.Errorf("per-talent drawer count = %d, want 0", got)
	}
	footerDrawer := doc.Find("footer details.prov-drawer")
	if footerDrawer.Length() != 1 {
		t.Fatalf("footer provenance drawer count = %d, want 1", footerDrawer.Length())
	}
	if footerDrawer.Find("code").Length() == 0 {
		t.Error("footer provenance drawer has no raw statement values")
	}
	if !strings.Contains(body, `<details class="prov-drawer text-xs">`) {
		t.Error(`footer drawer opening tag is not exactly "<details class=\"prov-drawer text-xs\">"`)
	}
	if strings.Contains(body, `<details class="prov-drawer text-xs" open`) {
		t.Error("footer provenance drawer must render closed (no open attribute)")
	}
}

func TestTreePageNotFoundAndBadID(t *testing.T) {
	q := newTestStub()
	rec := doTree(t, "/talents/9999", q)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /talents/9999 status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Talent tree not available") || !strings.Contains(body, "does not fabricate") {
		t.Error("404 page missing honest not-available wording")
	}
	bad := doTree(t, "/talents/abc", q)
	if bad.Code != http.StatusBadRequest {
		t.Errorf("GET /talents/abc status = %d, want 400 (mirrors /zones/abc)", bad.Code)
	}
	if !strings.Contains(bad.Body.String(), "Invalid talent tree ID.") {
		t.Errorf("bad id body = %q, want Invalid talent tree ID.", bad.Body.String())
	}
}

func TestTreePageEmptyTab(t *testing.T) {
	q := newTestStub()
	rec := doTree(t, "/talents/61", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty tree status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "No talents are recorded for this tree in the pinned export.") {
		t.Error("empty tree page missing honest empty state")
	}
	if strings.Contains(body, "article") && strings.Contains(body, "talent-cell") {
		t.Error("empty tree page rendered talent cells")
	}
}

func TestTalentFieldLabelHumanized(t *testing.T) {
	cases := map[string]string{
		"tab_id":              "Talent tree",
		"tier":                "Tier",
		"column_index":        "Column",
		"flags":               "Flags",
		"class_mask_resolved": "Class",
		"prereq_talents":      "Requires talents",
		"some_unknown_prop":   "Some unknown prop",
	}
	for prop, want := range cases {
		if got := talentFieldLabel(prop, 3); got != want {
			t.Errorf("talentFieldLabel(%q) = %q, want %q", prop, got, want)
		}
	}
	if got := talentFieldLabel("spell_ranks", 5); got != "Spell ranks (5)" {
		t.Errorf("talentFieldLabel(spell_ranks, 5) = %q, want Spell ranks (5)", got)
	}
	for prop := range cases {
		if strings.Contains(talentFieldLabel(prop, 0), "_") {
			t.Errorf("label for %q contains underscore", prop)
		}
	}
}

func TestTypographyFloor(t *testing.T) {
	q := newTestStub()
	for _, rec := range []*httptest.ResponseRecorder{doBrowse(t, q), doTree(t, "/talents/41", q)} {
		body := rec.Body.String()
		if strings.Contains(body, "text-[11px]") {
			t.Error("rendered page contains text-[11px]")
		}
		doc := semtest.ParseHTML(t, body)
		doc.Find("[class]").Each(func(_ int, s *goquery.Selection) {
			cls, _ := s.Attr("class")
			hasXS := false
			for _, c := range strings.Fields(cls) {
				if c == "text-xs" {
					hasXS = true
				}
			}
			for _, c := range strings.Fields(cls) {
				if (c == "badge-xs" || c == "btn-xs") && !hasXS {
					t.Errorf("element <%s class=%q> uses %s without text-xs", goquery.NodeName(s), cls, c)
				}
			}
		})
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
