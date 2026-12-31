package corrections

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

// hardeningStubQuerier is an offline Querier returning one matching item
// property ("name") so POST validation tests stay hermetic (no PostgreSQL).
type hardeningStubQuerier struct{}

func (hardeningStubQuerier) QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{}, nil
}

func (hardeningStubQuerier) QueryFieldProvenance(ctx context.Context, kind, entityID string) ([]oracle2.FieldRow, error) {
	return []oracle2.FieldRow{{
		Kind:      kind,
		EntityID:  entityID,
		Property:  "name",
		ValueJSON: `"Old Name"`,
	}}, nil
}

func hardeningAuditLineCount(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("read audit log: %v", err)
	}
	n := 0
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

func hardeningPost(t *testing.T, h http.Handler, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/corrections", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = req.WithContext(WithQuerier(req.Context(), hardeningStubQuerier{}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCorrectionsHardeningRejectsWhitespaceAndTrimsProposed(t *testing.T) {
	auditPath := filepath.Join(t.TempDir(), "audit.jsonl")
	t.Setenv("NOTTHOTT_AUDIT_LOG", auditPath)
	h := platform.NewRouterWithPinger(nil, nil, Routes())

	// Whitespace-only proposed must be rejected and never appended.
	rec := hardeningPost(t, h, url.Values{
		"kind":     {"item"},
		"id":       {"19019"},
		"field":    {"name"},
		"proposed": {"   \n\t "},
		"evidence": {"https://example.test/source"},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("whitespace proposed status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Proposed value is required.") {
		t.Errorf("whitespace proposed response missing required-value message")
	}
	if got := hardeningAuditLineCount(t, auditPath); got != 0 {
		t.Errorf("audit log lines after whitespace proposed = %d, want 0", got)
	}

	// Whitespace-only evidence must also be rejected and never appended.
	rec = hardeningPost(t, h, url.Values{
		"kind":     {"item"},
		"id":       {"19019"},
		"field":    {"name"},
		"proposed": {"Corrected title"},
		"evidence": {"  \n "},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("whitespace evidence status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Evidence is required.") {
		t.Errorf("whitespace evidence response missing required-evidence message")
	}
	if got := hardeningAuditLineCount(t, auditPath); got != 0 {
		t.Errorf("audit log lines after whitespace evidence = %d, want 0", got)
	}

	// Valid submission stores the trimmed proposed value in one JSONL line.
	rec = hardeningPost(t, h, url.Values{
		"kind":     {"item"},
		"id":       {"19019"},
		"field":    {"name"},
		"proposed": {"  Corrected title  "},
		"evidence": {"  https://example.test/source  "},
		"notes":    {"  checked  "},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("valid POST status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if got := hardeningAuditLineCount(t, auditPath); got != 1 {
		t.Fatalf("audit log lines after valid POST = %d, want 1", got)
	}
	raw, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatalf("read audit log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("audit lines = %d, want 1", len(lines))
	}
	var entry AuditEntry
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatalf("decode audit line: %v", err)
	}
	if entry.Proposed != "Corrected title" {
		t.Errorf("stored proposed = %q, want trimmed %q", entry.Proposed, "Corrected title")
	}
	if entry.Evidence != "https://example.test/source" {
		t.Errorf("stored evidence = %q, want trimmed", entry.Evidence)
	}
	if entry.Notes != "checked" {
		t.Errorf("stored notes = %q, want trimmed", entry.Notes)
	}
	if entry.Current != "Old Name" {
		t.Errorf("stored current = %q, want %q", entry.Current, "Old Name")
	}
}

func TestPublicLogDownloadJSONHrefCarriesCurrentPage(t *testing.T) {
	var lines []string
	for i := 1; i <= 30; i++ {
		kind, id := "item", i
		if i%3 == 0 {
			kind, id = "spell", 500+i
		}
		lines = append(lines, fmt.Sprintf(`{"audit_id":"id%d","kind":"%s","id":%d,"field":"name","current":"c","proposed":"p","evidence":"e","status":"open"}`, i, kind, id))
	}
	p := publicLogWrite(t, strings.Join(lines, "\n")+"\n")
	h := publicLogHandler(t, p)

	rowAuditIDs := func(html string) []string {
		t.Helper()
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		doc.Find("tr[data-public-proposal]").Each(func(_ int, row *goquery.Selection) {
			id, _ := row.Attr("data-audit-id")
			ids = append(ids, id)
		})
		return ids
	}
	downloadHref := func(html string) string {
		t.Helper()
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
			t.Fatal(err)
		}
		href, ok := doc.Find(`a:contains("Download log JSON")`).Attr("href")
		if !ok {
			t.Fatal("missing Download log JSON link")
		}
		return href
	}
	type jsonResp struct {
		Count     int `json:"count"`
		Page      int `json:"page"`
		Returned  int `json:"returned"`
		Proposals []struct {
			AuditID string `json:"audit_id"`
		} `json:"proposals"`
	}

	// Page 2: HTML rows, JSON link, and JSON payload all agree on page 2.
	recPage2 := publicLogGet(h, "/corrections?page=2")
	if recPage2.Code != http.StatusOK {
		t.Fatalf("page 2 status = %d", recPage2.Code)
	}
	href2 := downloadHref(recPage2.Body.String())
	u2, err := url.Parse(href2)
	if err != nil {
		t.Fatalf("parse page 2 JSON href %q: %v", href2, err)
	}
	if u2.Query().Get("format") != "json" || u2.Query().Get("page") != "2" || u2.Query().Get("log_kind") != "" {
		t.Errorf("page 2 JSON href query = %q, want format=json, page=2, no log_kind", href2)
	}
	j2rec := publicLogGet(h, href2)
	if j2rec.Code != http.StatusOK {
		t.Fatalf("page 2 JSON status = %d", j2rec.Code)
	}
	var j2 jsonResp
	if err := json.Unmarshal(j2rec.Body.Bytes(), &j2); err != nil {
		t.Fatalf("decode page 2 JSON: %v", err)
	}
	if j2.Page != 2 || j2.Count != 30 || j2.Returned != 5 || len(j2.Proposals) != 5 {
		t.Fatalf("page 2 JSON envelope = %+v, want page=2 count=30 returned=5", j2)
	}
	htmlIDs2 := rowAuditIDs(recPage2.Body.String())
	var jsonIDs2 []string
	for _, pr := range j2.Proposals {
		jsonIDs2 = append(jsonIDs2, pr.AuditID)
	}
	if strings.Join(htmlIDs2, ",") != strings.Join(jsonIDs2, ",") {
		t.Errorf("page 2 HTML audit ids %v != JSON audit ids %v", htmlIDs2, jsonIDs2)
	}

	// Page 1: JSON href carries page=1 and returns the first 25 rows in order.
	recPage1 := publicLogGet(h, "/corrections?page=1")
	href1 := downloadHref(recPage1.Body.String())
	u1, err := url.Parse(href1)
	if err != nil {
		t.Fatalf("parse page 1 JSON href %q: %v", href1, err)
	}
	if u1.Query().Get("format") != "json" || u1.Query().Get("page") != "1" {
		t.Errorf("page 1 JSON href query = %q, want format=json, page=1", href1)
	}
	j1rec := publicLogGet(h, href1)
	var j1 jsonResp
	if err := json.Unmarshal(j1rec.Body.Bytes(), &j1); err != nil {
		t.Fatalf("decode page 1 JSON: %v", err)
	}
	if j1.Page != 1 || j1.Count != 30 || j1.Returned != 25 {
		t.Fatalf("page 1 JSON envelope = %+v, want page=1 count=30 returned=25", j1)
	}
	htmlIDs1 := rowAuditIDs(recPage1.Body.String())
	var jsonIDs1 []string
	for _, pr := range j1.Proposals {
		jsonIDs1 = append(jsonIDs1, pr.AuditID)
	}
	if strings.Join(htmlIDs1, ",") != strings.Join(jsonIDs1, ",") {
		t.Errorf("page 1 HTML audit ids != JSON audit ids")
	}

	// Filtered link keeps log_kind alongside page, and page<1 clamps to 1.
	recSpell := publicLogGet(h, "/corrections?log_kind=spell")
	hrefSpell := downloadHref(recSpell.Body.String())
	uSpell, err := url.Parse(hrefSpell)
	if err != nil {
		t.Fatalf("parse spell JSON href: %v", err)
	}
	if uSpell.Query().Get("format") != "json" || uSpell.Query().Get("log_kind") != "spell" || uSpell.Query().Get("page") != "1" {
		t.Errorf("spell JSON href query = %q, want format=json log_kind=spell page=1", hrefSpell)
	}
	clamped, err := url.Parse(publicLogJSONHref("all", 0))
	if err != nil || clamped.Query().Get("page") != "1" {
		t.Errorf("publicLogJSONHref(all, 0) = %q, want page=1", publicLogJSONHref("all", 0))
	}
}

func TestCorrectionsPageShowsAllowedFieldHints(t *testing.T) {
	logPath := writeAudit(t, fixtureAuditLog)
	h := newCorrectionsRouter(t, logPath)
	rec := get(t, h, http.MethodGet, "/corrections")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /corrections status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	// Form controls stay exactly the 7 pinned names in order.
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
	if got, _ := doc.Find(`form[action="/corrections"] input#f-id[name="id"]`).Attr("type"); got != "number" {
		t.Errorf("id input type = %q, want number", got)
	}

	// Allowed field names for both kinds are visible in the form hint text.
	formText := doc.Find(`form[method="post"][action="/corrections"]`).Text()
	itemHint := "Item fields: " + sortedAllowedFields(itemFields) + "."
	spellHint := "Spell fields: " + sortedAllowedFields(spellFields) + "."
	for _, want := range []string{itemHint, spellHint} {
		if !strings.Contains(formText, want) {
			t.Errorf("propose form hint missing %q", want)
		}
	}
	for _, field := range []string{"item_level", "quality_id", "inventory_type", "subtext", "aura_description", "power_cost"} {
		if !strings.Contains(body, field) {
			t.Errorf("rendered HTML missing allowed field name %q", field)
		}
	}
	for k := range itemFields {
		if !strings.Contains(itemHint, k) {
			t.Errorf("item hint missing validation map key %q", k)
		}
	}
	for k := range spellFields {
		if !strings.Contains(spellHint, k) {
			t.Errorf("spell hint missing validation map key %q", k)
		}
	}
}
