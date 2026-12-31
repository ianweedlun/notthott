package corrections

import (
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

// Owner ruling 12A: user-input 400s on POST /corrections re-render the form
// with an inline banner and every typed value preserved (never a bare
// ErrorPage, never an audit append). Hermetic via httptest + stub Querier.
func TestCorrectionsFormErrorEchoPreservesTypedValues(t *testing.T) {
	auditPath := filepath.Join(t.TempDir(), "audit.jsonl")
	t.Setenv("NOTTHOTT_AUDIT_LOG", auditPath)
	h := platform.NewRouterWithPinger(nil, nil, Routes())

	cases := []struct {
		name    string
		form    url.Values
		wantMsg string
		check   func(t *testing.T, body string, doc *goquery.Document)
	}{
		{
			name: "unknown field echoes pasted link and escapes XSS",
			form: url.Values{
				"kind":     {"item"},
				"id":       {"/items/19019"},
				"field":    {"bogus_field"},
				"current":  {"typed current"},
				"proposed": {"typed proposed https://example.test/long"},
				"evidence": {"typed evidence keep me"},
				"notes":    {"<script>alert(1)</script>"},
			},
			wantMsg: "Unknown field for this record kind.",
			check: func(t *testing.T, body string, doc *goquery.Document) {
				if strings.Contains(body, "<script>alert(1)</script>") {
					t.Errorf("raw XSS payload present in 400 body")
				}
				if !strings.Contains(body, "&lt;script&gt;") {
					t.Errorf("escaped XSS payload missing from 400 body")
				}
				if got, _ := doc.Find(`input#f-id`).Attr("value"); got != "/items/19019" {
					t.Errorf("id echo = %q, want pasted link", got)
				}
				if got, _ := doc.Find(`input#f-field`).Attr("value"); got != "bogus_field" {
					t.Errorf("field echo = %q", got)
				}
				if got, _ := doc.Find(`input#f-current`).Attr("value"); got != "typed current" {
					t.Errorf("current echo = %q", got)
				}
				if got := doc.Find(`textarea#f-proposed`).Text(); got != "typed proposed https://example.test/long" {
					t.Errorf("proposed echo = %q", got)
				}
				if got := doc.Find(`textarea#f-evidence`).Text(); got != "typed evidence keep me" {
					t.Errorf("evidence echo = %q", got)
				}
				if got := doc.Find(`textarea#f-notes`).Text(); got != "<script>alert(1)</script>" {
					t.Errorf("notes echo = %q", got)
				}
			},
		},
		{
			name: "proposed required preserves evidence",
			form: url.Values{
				"kind":     {"item"},
				"id":       {"19019"},
				"field":    {"name"},
				"proposed": {""},
				"evidence": {"typed evidence keep me"},
				"notes":    {"keep this note"},
			},
			wantMsg: "Proposed value is required.",
			check: func(t *testing.T, _ string, doc *goquery.Document) {
				if got := doc.Find(`textarea#f-evidence`).Text(); got != "typed evidence keep me" {
					t.Errorf("evidence echo = %q", got)
				}
				if got := doc.Find(`textarea#f-notes`).Text(); got != "keep this note" {
					t.Errorf("notes echo = %q", got)
				}
			},
		},
		{
			name: "evidence required preserves proposed",
			form: url.Values{
				"kind":     {"item"},
				"id":       {"19019"},
				"field":    {"name"},
				"proposed": {"my proposed value"},
				"evidence": {""},
			},
			wantMsg: "Evidence is required.",
			check: func(t *testing.T, _ string, doc *goquery.Document) {
				if got := doc.Find(`textarea#f-proposed`).Text(); got != "my proposed value" {
					t.Errorf("proposed echo = %q", got)
				}
			},
		},
		{
			name: "current mismatch preserves typed values",
			form: url.Values{
				"kind":     {"item"},
				"id":       {"19019"},
				"field":    {"name"},
				"current":  {"Wrong Typed"},
				"proposed": {"Brand New Name"},
				"evidence": {"typed evidence keep me"},
			},
			wantMsg: "Current value does not match the record (current: Old Name).",
			check: func(t *testing.T, _ string, doc *goquery.Document) {
				if got, _ := doc.Find(`input#f-current`).Attr("value"); got != "Wrong Typed" {
					t.Errorf("current echo = %q", got)
				}
				if got := doc.Find(`textarea#f-proposed`).Text(); got != "Brand New Name" {
					t.Errorf("proposed echo = %q", got)
				}
			},
		},
		{
			name: "proposed equals current preserves typed values",
			form: url.Values{
				"kind":     {"item"},
				"id":       {"19019"},
				"field":    {"name"},
				"proposed": {"Old Name"},
				"evidence": {"typed evidence keep me"},
			},
			wantMsg: "Proposed value equals the current value.",
			check: func(t *testing.T, _ string, doc *goquery.Document) {
				if got := doc.Find(`textarea#f-proposed`).Text(); got != "Old Name" {
					t.Errorf("proposed echo = %q", got)
				}
				if got := doc.Find(`textarea#f-evidence`).Text(); got != "typed evidence keep me" {
					t.Errorf("evidence echo = %q", got)
				}
			},
		},
		{
			name: "invalid kind preserves typed values",
			form: url.Values{
				"kind":     {"weird"},
				"id":       {"19019"},
				"field":    {"name"},
				"proposed": {"typed proposed"},
				"evidence": {"typed evidence keep me"},
			},
			wantMsg: "Kind must be item or spell.",
			check: func(t *testing.T, _ string, doc *goquery.Document) {
				if got := doc.Find(`textarea#f-proposed`).Text(); got != "typed proposed" {
					t.Errorf("proposed echo = %q", got)
				}
			},
		},
		{
			name: "invalid record id echoes raw input",
			form: url.Values{
				"kind":     {"item"},
				"id":       {"not-a-number"},
				"field":    {"name"},
				"proposed": {"typed proposed"},
				"evidence": {"typed evidence keep me"},
			},
			wantMsg: "Record ID must be an integer.",
			check: func(t *testing.T, _ string, doc *goquery.Document) {
				if got, _ := doc.Find(`input#f-id`).Attr("value"); got != "not-a-number" {
					t.Errorf("id echo = %q", got)
				}
				if got := doc.Find(`textarea#f-evidence`).Text(); got != "typed evidence keep me" {
					t.Errorf("evidence echo = %q", got)
				}
			},
		},
	}

	wantNames := []string{"kind", "id", "field", "current", "proposed", "evidence", "notes"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := hardeningPost(t, h, tc.form)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if !strings.Contains(body, tc.wantMsg) {
				t.Errorf("body missing exact message %q", tc.wantMsg)
			}
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			alert := doc.Find(`[role="alert"]`)
			if alert.Length() != 1 {
				t.Fatalf("role=alert count = %d, want 1", alert.Length())
			}
			if got := strings.TrimSpace(alert.Text()); !strings.Contains(got, tc.wantMsg) {
				t.Errorf("alert text = %q, want containing %q", got, tc.wantMsg)
			}
			// Banner sits outside the form, above it.
			if doc.Find(`form[role="alert"]`).Length() != 0 {
				t.Errorf("alert must not be inside/on the form element")
			}
			seq := doc.Find(`form[method="post"][action="/corrections"] input, form[method="post"][action="/corrections"] select, form[method="post"][action="/corrections"] textarea`)
			if seq.Length() != len(wantNames) {
				t.Fatalf("form controls = %d, want %d (7-control pin)", seq.Length(), len(wantNames))
			}
			seq.Each(func(i int, s *goquery.Selection) {
				name, _ := s.Attr("name")
				if name != wantNames[i] {
					t.Errorf("control %d name = %q, want %q", i, name, wantNames[i])
				}
			})
			if got, _ := doc.Find(`input#f-id`).Attr("type"); got != "text" {
				t.Errorf("id input type = %q, want text", got)
			}
			tc.check(t, body, doc)
			if got := hardeningAuditLineCount(t, auditPath); got != 0 {
				t.Errorf("audit lines after 400 = %d, want 0", got)
			}
		})
	}
}
