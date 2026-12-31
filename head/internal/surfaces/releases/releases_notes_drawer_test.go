package releases

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestReleaseNotesRenderInsideProvenanceDrawer(t *testing.T) {
	const notes = "Test notes PR #569 reprohash abc123"
	doc := strings.Replace(fixtureIndex,
		`"id": "v2026.1.2",`,
		`"id": "v2026.1.2", "notes": "`+notes+`",`, 1)
	if !strings.Contains(doc, notes) {
		t.Fatal("fixture replacement did not insert notes")
	}
	h := newReleasesRouter(t, writeIndex(t, doc), "", "", stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
	})
	rec := get(t, h, http.MethodGet, "/data-releases/v2026.1.2")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET detail status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	parsed := semtest.ParseHTML(t, rec.Body.String())
	details := parsed.Find("details").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.Contains(s.Text(), "Where this came from")
	})
	if details.Length() != 1 {
		t.Fatalf("detail page rendered %d <details>, want 1 provenance drawer", details.Length())
	}
	if _, open := details.Attr("open"); open {
		t.Error("provenance drawer must be closed by default")
	}
	if !strings.Contains(details.Text(), notes) {
		t.Errorf("provenance drawer text does not contain exact notes %q; got %q", notes, details.Text())
	}
	if !strings.Contains(details.Text(), "Where this came from") {
		t.Error("provenance drawer lost its summary label")
	}
	// Outside the drawer the notes must not appear anywhere.
	details.Remove()
	if strings.Contains(parsed.Find("body").Text(), notes) {
		t.Error("notes appear outside the provenance <details> drawer")
	}
}

func TestReleaseNotesEmptyRendersNothing(t *testing.T) {
	h := newReleasesRouter(t, writeIndex(t, fixtureIndex), "", "", stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
	})
	rec := get(t, h, http.MethodGet, "/data-releases/v2026.1.2")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET detail status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "Notes:") {
		t.Error("release without notes renders an empty Notes: label")
	}
	parsed := semtest.ParseHTML(t, body)
	if !strings.Contains(parsed.Find("details").Text(), "Where this came from") {
		t.Error("provenance drawer missing on release without notes")
	}
}
