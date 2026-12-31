package pets

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type fakeQuerier struct{ recs []FamilyRecord }

func (f fakeQuerier) BuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 870588}, nil
}
func (f fakeQuerier) Families(context.Context) ([]FamilyRecord, error) { return f.recs, nil }
func (f fakeQuerier) Family(_ context.Context, id string) (*FamilyRecord, error) {
	for _, r := range f.recs {
		if r.ID == id {
			c := r
			return &c, nil
		}
	}
	return nil, nil
}
func (f fakeQuerier) Statements(context.Context, string) ([]oracle2.StatementRow, error) {
	return nil, nil
}
func (f fakeQuerier) PetFoodLabels(ctx context.Context) ([]string, error) {
	return []string{"Meat", "Fish", "Cheese", "Bread", "Fungus", "Fruit", "Raw Meat", "Raw Fish"}, nil
}

func fr(eid, prop, val string) oracle2.FieldRow {
	return oracle2.FieldRow{
		Kind: kindFamily, EntityID: eid, Property: prop, ValueJSON: val,
		Rank: "normal", Layer: "client", Source: "client:CreatureFamily." + prop,
		TargetBuild: "1.60.1.71619", StatementCount: 1,
	}
}

func sampleQuerier(t *testing.T) fakeQuerier {
	t.Helper()
	iconDir = t.TempDir()
	wolf := []oracle2.FieldRow{
		fr("1", "name", `"Wolf"`), fr("1", "pet_food_mask", `1`), fr("1", "pet_talent_type", `0`),
		fr("1", "skill_line_0", `208`), fr("1", "skill_line_1", `270`), fr("1", "icon_fdid", `132203`),
	}
	rc := []oracle2.FieldRow{
		fr("28", "name", `"Remote Control"`), fr("28", "pet_food_mask", `0`), fr("28", "pet_talent_type", `0`),
		fr("28", "skill_line_0", `758`),
	}
	return fakeQuerier{recs: []FamilyRecord{buildFamilyRecord("1", wolf), buildFamilyRecord("28", rc)}}
}

func serveTest(t *testing.T, q fakeQuerier, target string) (*httptest.ResponseRecorder, *goquery.Document) {
	t.Helper()
	r := chi.NewRouter()
	r.Get("/pets", handleBrowse)
	r.Get("/pets/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, target, nil).WithContext(WithQuerier(context.Background(), q))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	return rec, doc
}

// outsideDetailsText returns the visible main text with every <details> drawer
// (and scripts/styles) removed, mirroring the progressive-disclosure contract.
func outsideDetailsText(t *testing.T, body string) string {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	doc.Find("script, style, noscript, template, details, svg").Remove()
	return doc.Find("main").Text()
}

func TestPetsBrowseCardsDietIconsAndJoinOmission(t *testing.T) {
	q := sampleQuerier(t)
	rec, doc := serveTest(t, q, "/pets")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := doc.Find("[data-family-card]").Length(); got != 2 {
		t.Fatalf("family cards = %d, want 2", got)
	}
	// Wolf icon PNG is not in empty temp sidecar -> honest placeholder, no broken img.
	wolf := doc.Find(`[data-family-card="1"]`)
	if wolf.Find("img").Length() != 0 || wolf.Find(`[data-icon-state="placeholder"]`).Length() == 0 {
		t.Fatalf("expected placeholder icon without sidecar PNG")
	}
	if !strings.Contains(wolf.Text(), "Food mask 1") || !strings.Contains(wolf.Text(), "Meat") {
		t.Fatalf("food mask label must keep the raw numeric mask in its drawer and now show the held pet-food label: %q", wolf.Text())
	}
	// P0-5 fresh-eyes: hunter pet framing, zero bitmask/held/sidecar jargon
	// outside drawers, and the diet filter in a closed <details>.
	if h1 := strings.TrimSpace(doc.Find("h1").Text()); h1 != "Hunter pet families" {
		t.Errorf("h1 = %q, want Hunter pet families", h1)
	}
	visible := outsideDetailsText(t, rec.Body.String())
	if !strings.Contains(visible, "2 hunter pet families from the game client.") {
		t.Errorf("plain hunter pet families lead missing: %q", visible)
	}
	for _, bad := range []string{"food mask", "mask", "held", "sidecar", "client creature families", "(name not available)"} {
		if strings.Contains(strings.ToLower(visible), bad) {
			t.Errorf("player-facing jargon %q visible outside <details>: %q", bad, visible)
		}
	}
	dietDetails := doc.Find("[data-diet-filter-details]")
	if dietDetails.Length() != 1 {
		t.Fatalf("diet filter details count = %d, want 1", dietDetails.Length())
	}
	if _, hasOpen := dietDetails.Attr("open"); hasOpen {
		t.Error("diet filter details must be closed by default")
	}
	foodOpts := []string{}
	dietDetails.Find("select[name='food'] option").Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("value")
		foodOpts = append(foodOpts, v)
	})
	if got := strings.Join(foodOpts, ","); got != ",nonzero,zero" {
		t.Errorf("food option values = %q, want ,nonzero,zero", got)
	}
	if cards := wolf.Find("details").Text(); !strings.Contains(cards, "Food mask 1") {
		t.Errorf("raw diet mask must remain inside the card drawer: %q", cards)
	}
	if doc.Find(`[data-npc-family-note="omitted-no-join"]`).Length() != 1 {
		t.Fatalf("expected honest NPC family-join omission note")
	}
	// Bracket links.
	if got := wolf.Find("a").First().Text(); got != "[Wolf]" {
		t.Fatalf("link text = %q, want [Wolf]", got)
	}
	// Machine codes move into a per-card <details> drawer; the raw strings stay
	// in the served HTML, and the count/join notes move into one page drawer.
	body := rec.Body.String()
	if outside := outsideDetailsText(t, body); strings.Contains(outside, "Skill line") || strings.Contains(outside, "Diet mask source") {
		t.Errorf("machine codes visible outside <details>: %q", outside)
	}
	if outside := outsideDetailsText(t, body); strings.Contains(outside, "1.60.") {
		t.Errorf("build string visible outside <details>")
	}
	if got := strings.Count(body, "Skill line"); got != 2 {
		t.Errorf("raw Skill line occurrences = %d, want 2 (both kept inside <details>)", got)
	}
	if got := strings.Count(body, "Diet mask source"); got != 2 {
		t.Errorf("raw Diet mask source occurrences = %d, want 2 (both kept inside <details>)", got)
	}
	if got := doc.Find("[data-family-card] > details").Length(); got != 2 {
		t.Errorf("per-card data notes details = %d, want 2", got)
	}
	if got := doc.Find("[data-npc-family-note='omitted-no-join']").Closest("details").Length(); got != 1 {
		t.Errorf("NPC family-join note must live inside the counting <details>")
	}
	if !strings.Contains(body, "1.60.1.71619") {
		t.Error("build pin dropped from raw HTML")
	}

	_, fdoc := serveTest(t, q, "/pets?food=zero")
	if got := fdoc.Find("[data-family-card]").Length(); got != 1 {
		t.Fatalf("food=zero cards = %d, want 1", got)
	}
	if r, _ := serveTest(t, q, "/pets?food=meat"); r.Code != http.StatusBadRequest {
		t.Fatalf("invalid food filter status = %d, want 400", r.Code)
	}
}

func TestPetsDetailJSONLabelsAnd404(t *testing.T) {
	q := sampleQuerier(t)
	rec, doc := serveTest(t, q, "/pets/28")
	if rec.Code != 200 {
		t.Fatalf("detail status = %d", rec.Code)
	}
	if got := doc.Find("#fields tbody tr").Length(); got != 4 {
		t.Fatalf("field rows = %d, want 4 (icon_fdid and skill_line_1 absent)", got)
	}
	if doc.Find(`[data-creatures-by-family="omitted"]`).Length() != 1 {
		t.Fatalf("expected omitted creatures-by-family note on detail")
	}
	if got := doc.Find("#fields").Closest("details").Length(); got != 1 {
		t.Errorf("#fields statement table must live inside a closed <details> drawer")
	}
	dbody := rec.Body.String()
	dvis := outsideDetailsText(t, dbody)
	if outside := dvis; strings.Contains(outside, "1.60.") || strings.Contains(outside, "Primary skill line ID") {
		t.Errorf("raw statement rows/build visible outside <details>: %q", outside)
	}
	// P0-5 fresh-eyes: one plain gap sentence outside drawers; the original
	// technical explanation strings stay verbatim in the closed data drawer.
	if !strings.Contains(dvis, "Diet and creature membership details aren't available for this pet family yet.") {
		t.Errorf("plain diet/creature gap sentence missing: %q", dvis)
	}
	for _, bad := range []string{"held facts", "held", "bitmask", "food mask", "served npc"} {
		if strings.Contains(strings.ToLower(dvis), bad) {
			t.Errorf("engineering jargon %q visible outside <details>: %q", bad, dvis)
		}
	}
	dataDetails := doc.Find("details[data-data-details]")
	if dataDetails.Length() != 1 {
		t.Fatalf("data details drawer count = %d, want 1", dataDetails.Length())
	}
	if _, hasOpen := dataDetails.Attr("open"); hasOpen {
		t.Error("data details drawer must be closed by default")
	}
	for _, verbatim := range []string{
		"Diet labels come from the client's pet-food table; the numeric pet-food mask and its provenance stay in this drawer.",
		"not linked — the served NPC records carry name, level, zone and subname only, with no family membership field to join on.",
	} {
		if !strings.Contains(dbody, verbatim) {
			t.Errorf("original technical note dropped from raw HTML: %q", verbatim)
		}
		if !strings.Contains(dataDetails.Text(), verbatim) {
			t.Errorf("original technical note not inside the data details drawer: %q", verbatim)
		}
	}
	if dataDetails.Find(`[data-creatures-by-family="omitted"]`).Length() != 1 {
		t.Error("creatures-by-family note must live inside the data details drawer")
	}
	if ddata := dataDetails.Text(); !strings.Contains(ddata, "Food mask 0 (no diet bits set)") {
		t.Errorf("raw diet mask dropped from the data details drawer: %q", ddata)
	}
	if !strings.Contains(dbody, "Primary skill line ID") || !strings.Contains(dbody, "Diet food mask") {
		t.Error("statement rows dropped from raw HTML inside <details>")
	}
	doc.Find("th").Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(s.Text(), "_") {
			t.Errorf("snake_case th: %q", s.Text())
		}
	})
	doc.Find("#fields tbody tr").Each(func(_ int, tr *goquery.Selection) {
		if strings.Contains(tr.Find("td").First().Text(), "_") {
			t.Errorf("snake_case td label: %q", tr.Find("td").First().Text())
		}
	})
	jrec, _ := serveTest(t, q, "/pets/28?format=json")
	if jrec.Code != 200 {
		t.Fatalf("json status = %d", jrec.Code)
	}
	var payload familyDetailJSON
	if err := json.Unmarshal(jrec.Body.Bytes(), &payload); err != nil || payload.FoodMask != 0 || payload.Name != "Remote Control" {
		t.Fatalf("json mismatch: %+v err=%v", payload, err)
	}
	if r404, _ := serveTest(t, q, "/pets/99999"); r404.Code != http.StatusNotFound {
		t.Fatalf("missing family status = %d, want 404", r404.Code)
	}
	if r400, _ := serveTest(t, q, "/pets/nope"); r400.Code != http.StatusBadRequest {
		t.Fatalf("bad family id status = %d, want 400", r400.Code)
	}
}
