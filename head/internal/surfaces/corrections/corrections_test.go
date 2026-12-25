package corrections

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

const fixtureAuditLog = `{"audit_id":"c0000001-0000-4000-8000-000000000001","timestamp":"2026-12-24T10:00:00Z","kind":"item","id":19019,"field":"name","current":"Worn Shortsword","proposed":"Worn Shortsword (corrected)","evidence":"pinned export test row","notes":"","status":"open","submitter":"tester"}
{"audit_id":"c0000001-0000-4000-8000-000000000001","review":{"status":"approved","reviewer":"reviewer","timestamp":"2026-12-24T11:00:00Z","note":"checked against the source row"}}
`

func writeAudit(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "corrections.jsonl")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write audit log: %v", err)
	}
	return path
}

func newCorrectionsRouter(t *testing.T, auditPath string) http.Handler {
	t.Helper()
	t.Setenv("NOTTHOTT_AUDIT_LOG", auditPath)
	return platform.NewRouterWithPinger(nil, nil, Routes())
}

func get(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCorrectionsProposePageAndReviewQueue(t *testing.T) {
	logPath := writeAudit(t, fixtureAuditLog)
	h := newCorrectionsRouter(t, logPath)

	// Public proposal page: names the JSONL data source and carries the form.
	rec := get(t, h, http.MethodGet, "/corrections")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /corrections status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"corrections.jsonl",
		"NOTTHOTT_AUDIT_LOG",
		"name=\"proposed\"",
		"Send for review",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("propose page missing %q", want)
		}
	}

	// Review queue surfaces the appended proposal and its human decision.
	rec = get(t, h, http.MethodGet, "/admin/corrections")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/corrections status = %d, want 200", rec.Code)
	}
	admin := rec.Body.String()
	for _, want := range []string{
		"c0000001-0000-4000-8000-000000000001",
		"item 19019 / name",
		"Worn Shortsword",
		"Worn Shortsword (corrected)",
		"approved",
		"checked against the source row",
	} {
		if !strings.Contains(admin, want) {
			t.Errorf("review queue missing %q", want)
		}
	}
	if strings.Contains(admin, "No corrections yet") {
		t.Errorf("review queue is empty although the audit log has a proposal")
	}
	// Semantic check: one queue row carrying the audit id, the proposed value
	// and the recorded decision + note.
	adoc := semtest.ParseHTML(t, admin)
	found := 0
	adoc.Find("tbody tr").Each(func(_ int, row *goquery.Selection) {
		text := row.Text()
		if strings.Contains(text, "c0000001-0000-4000-8000-000000000001") {
			found++
			for _, want := range []string{"item 19019 / name", "Worn Shortsword (corrected)", "approved", "checked against the source row"} {
				if !strings.Contains(text, want) {
					t.Errorf("queue row missing %q", want)
				}
			}
		}
	})
	if found != 1 {
		t.Errorf("queue rendered %d rows for the proposal, want 1", found)
	}
}

func TestCorrectionsMissingLogIsHonestEmpty(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist.jsonl")
	h := newCorrectionsRouter(t, missing)

	rec := get(t, h, http.MethodGet, "/admin/corrections")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/corrections status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "No corrections yet") {
		t.Errorf("missing audit log does not render an honest empty queue")
	}
	// The proposal page still works; it does not claim any prior entry.
	rec = get(t, h, http.MethodGet, "/corrections")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /corrections status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "No corrections yet") {
		t.Errorf("propose page renders a queue empty state it does not have")
	}
}

func TestCorrectionsMalformedLineSkipped(t *testing.T) {
	logPath := writeAudit(t, fixtureAuditLog+"\nnot json at all\n")
	h := newCorrectionsRouter(t, logPath)

	rec := get(t, h, http.MethodGet, "/admin/corrections")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/corrections status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "c0000001-0000-4000-8000-000000000001") {
		t.Errorf("valid proposal missing from queue with a malformed line present")
	}
	if strings.Contains(body, "not json at all") {
		t.Errorf("malformed line rendered as a correction")
	}
	if strings.Count(body, "correction(s);") != 1 {
		t.Errorf("queue count is not 1 for 1 valid proposal + 1 malformed line")
	}
}
