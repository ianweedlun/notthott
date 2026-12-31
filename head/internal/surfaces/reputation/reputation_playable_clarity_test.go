package reputation

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

var ofNResultsRe = regexp.MustCompile(`of \d+ results`)

func TestReputationPlayableClarityDefaultAndAll(t *testing.T) {
	q := newCuratedStub()

	rec := repRun(q, "/reputation", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /reputation status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	mainText := normalizeWS(doc.Find("main").Text())
	if !strings.Contains(mainText, "Showing 1–50 of 253 results") {
		t.Errorf("default Showing line missing pinned raw total: %q", mainText)
	}
	if !strings.Contains(mainText, "Playable factions by default (system/internal groups hidden) · Show all 253 factions") {
		t.Errorf("default view missing pinned curated note: %q", mainText)
	}
	wantLine := "Default view lists 70 playable factions (all factions in build: 253)."
	if !strings.Contains(mainText, wantLine) {
		t.Errorf("default view missing clarification %q in: %q", wantLine, mainText)
	}
	if got := len(ofNResultsRe.FindAllString(mainText, -1)); got != 1 {
		t.Errorf("default view `of N results` matches = %d, want exactly 1 (main=%q)", got, mainText)
	}

	// Page 2 keeps the pinned caption and the clarification.
	rec2 := repRun(newCuratedStub(), "/reputation?page=2", false)
	if rec2.Code != http.StatusOK {
		t.Fatalf("GET /reputation?page=2 status = %d, want 200", rec2.Code)
	}
	doc2 := semtest.ParseHTML(t, rec2.Body.String())
	main2 := normalizeWS(doc2.Find("main").Text())
	if !strings.Contains(main2, "Showing 51–70 of 253 results") {
		t.Errorf("page 2 Showing line missing: %q", main2)
	}
	if !strings.Contains(main2, wantLine) {
		t.Errorf("page 2 missing clarification %q in: %q", wantLine, main2)
	}
	if got := len(ofNResultsRe.FindAllString(main2, -1)); got != 1 {
		t.Errorf("page 2 `of N results` matches = %d, want exactly 1", got)
	}

	// ?all=1 keeps pinned text and has no clarification line.
	allRec := repRun(newCuratedStub(), "/reputation?all=1", false)
	if allRec.Code != http.StatusOK {
		t.Fatalf("GET /reputation?all=1 status = %d, want 200", allRec.Code)
	}
	allDoc := semtest.ParseHTML(t, allRec.Body.String())
	allText := normalizeWS(allDoc.Find("main").Text())
	if !strings.Contains(allText, "Showing 1–50 of 253 results") {
		t.Errorf("?all=1 Showing line missing: %q", allText)
	}
	if strings.Contains(allText, "Default view lists") {
		t.Errorf("?all=1 unexpectedly contains clarification line: %q", allText)
	}
	if got := len(ofNResultsRe.FindAllString(allText, -1)); got != 1 {
		t.Errorf("?all=1 `of N results` matches = %d, want exactly 1", got)
	}
}
