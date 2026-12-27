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
func (f fakeQuerier) Statements(context.Context, string) ([]oracle2.StatementRow, error) { return nil, nil }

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
	if !strings.Contains(wolf.Text(), "Food mask 1") || strings.Contains(wolf.Text(), "Meat") {
		t.Fatalf("food mask label must be raw numeric without invented food names: %q", wolf.Text())
	}
	if doc.Find(`[data-npc-family-note="omitted-no-join"]`).Length() != 1 {
		t.Fatalf("expected honest NPC family-join omission note")
	}
	// Bracket links.
	if got := wolf.Find("a").First().Text(); got != "[Wolf]" {
		t.Fatalf("link text = %q, want [Wolf]", got)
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
