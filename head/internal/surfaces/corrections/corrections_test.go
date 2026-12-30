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

// TestCorrectionsProposeFormLabelsAndBreadcrumb pins fresh-eyes P1-18: the
// public corrections page drops the Admin breadcrumb (Home > Corrections) and
// uses plain question labels with helper text while keeping every input name,
// type, order and option value untouched.
func TestCorrectionsProposeFormLabelsAndBreadcrumb(t *testing.T) {
	logPath := writeAudit(t, fixtureAuditLog)
	h := newCorrectionsRouter(t, logPath)
	rec := get(t, h, http.MethodGet, "/corrections")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /corrections status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())

	// Breadcrumb: Home link > Corrections, with no Admin crumb.
	crumbs := doc.Find(".breadcrumbs li")
	if crumbs.Length() != 2 {
		t.Fatalf("breadcrumb items = %d, want 2 (Home > Corrections)", crumbs.Length())
	}
	if got := strings.TrimSpace(crumbs.Eq(0).Text()); got != "Home" {
		t.Errorf("breadcrumb[0] = %q, want Home", got)
	}
	if a := crumbs.Eq(0).Find("a[href]"); a.Length() != 1 {
		t.Errorf("breadcrumb Home missing link")
	} else if href, _ := a.Attr("href"); href != "/" {
		t.Errorf("Home breadcrumb href = %q, want /", href)
	}
	if got := strings.TrimSpace(crumbs.Eq(1).Text()); got != "Corrections" {
		t.Errorf("breadcrumb[1] = %q, want Corrections", got)
	}
	if strings.Contains(doc.Find(".breadcrumbs").Text(), "Admin") {
		t.Errorf("breadcrumbs still mention Admin")
	}

	// Plain labels + helper copy.
	for _, want := range []string{
		"Which entry?",
		"ID or link",
		"What needs fixing?",
		"The number from the page URL.",
		"The field name to correct, e.g. description or name.",
	} {
		if !strings.Contains(doc.Find("form[action=\"/corrections\"]").Text(), want) {
			t.Errorf("propose form missing plain label/helper %q", want)
		}
	}

	// Control names/types/options remain byte-for-byte in the same order.
	kindSel := doc.Find("form[action=\"/corrections\"] select#f-kind[name=\"kind\"]")
	if kindSel.Length() != 1 {
		t.Fatalf("select name=kind count = %d, want 1", kindSel.Length())
	}
	var opts []string
	kindSel.Find("option").Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("value")
		opts = append(opts, v)
	})
	if strings.Join(opts, ",") != "item,spell" {
		t.Errorf("kind option values = %v, want [item spell]", opts)
	}
	rowSeq := doc.Find(`form[method="post"][action="/corrections"] input, form[method="post"][action="/corrections"] select, form[method="post"][action="/corrections"] textarea`)
	wantNames := []string{"kind", "id", "field", "current", "proposed", "evidence", "notes"}
	if rowSeq.Length() != len(wantNames) {
		t.Fatalf("form controls = %d, want %d", rowSeq.Length(), len(wantNames))
	}
	rowSeq.Each(func(i int, s *goquery.Selection) {
		name, _ := s.Attr("name")
		if name != wantNames[i] {
			t.Errorf("control %d name = %q, want %q", i, name, wantNames[i])
		}
	})
	idInput := doc.Find(`form[action="/corrections"] input#f-id[name="id"]`)
	if got, _ := idInput.Attr("type"); got != "number" {
		t.Errorf("id input type = %q, want number (unchanged)", got)
	}
}
