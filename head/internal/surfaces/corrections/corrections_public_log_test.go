package corrections

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

func publicLogWrite(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "corrections.jsonl")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("write public log fixture: %v", err)
	}
	return p
}

func publicLogHandler(t *testing.T, auditPath string) http.Handler {
	t.Helper()
	t.Setenv("NOTTHOTT_AUDIT_LOG", auditPath)
	return platform.NewRouterWithPinger(nil, nil, Routes())
}

func publicLogGet(h http.Handler, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPublicLogLoadFoldsReviewsAndFilters(t *testing.T) {
	body := strings.Join([]string{
		`{"audit_id":"a1","kind":"item","id":19019,"field":"name","current":"Old","proposed":"New","evidence":"src","status":"open","submitter":"AliceSecret"}`,
		`{"audit_id":"s1","kind":"spell","id":5,"field":"description","current":"A","proposed":"B","evidence":"src2","status":"open"}`,
		`{"audit_id":"a1","review":{"status":"approved","reviewer":"BobReviewer","timestamp":"2026-12-24T11:00:00Z","note":"ok"}}`,
		`not json`,
	}, "\n")
	p := publicLogWrite(t, body)

	vm := loadPublicLog(p, "all", 1)
	if vm.Unavailable || vm.Count != 2 || vm.Returned != 2 || len(vm.Proposals) != 2 {
		t.Fatalf("all: got count=%d returned=%d unavailable=%v, want 2/2/false", vm.Count, vm.Returned, vm.Unavailable)
	}
	if vm.Proposals[0].Status != "approved" || vm.Proposals[0].StatusLabel != "Approved" {
		t.Errorf("folded status = %q/%q, want approved/Approved", vm.Proposals[0].Status, vm.Proposals[0].StatusLabel)
	}
	if vm.Proposals[1].Status != "open" || vm.Proposals[1].StatusLabel != "Pending review" {
		t.Errorf("open status label = %q, want Pending review", vm.Proposals[1].StatusLabel)
	}

	spell := loadPublicLog(p, "spell", 1)
	if spell.Count != 1 || spell.Proposals[0].Kind != "spell" || spell.Proposals[0].URL != "/spells/5" {
		t.Fatalf("spell filter: got %+v", spell)
	}
	unknown := loadPublicLog(p, "nonsense", 1)
	if unknown.FilterKind != "all" || unknown.Count != 2 {
		t.Errorf("unknown log_kind should default to all, got %+v", unknown)
	}
	// Form ?kind= is NOT passed by handler as log filter; verify handler keeps them separate.
	h := publicLogHandler(t, p)
	rec := publicLogGet(h, "/corrections?kind=spell&log_kind=item")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Find("tr[data-public-proposal]").Length() != 1 || doc.Find("tr[data-public-proposal]").First().AttrOr("data-status", "") != "approved" {
		t.Errorf("expected only item proposal in log_kind=item filter")
	}
	if v, _ := doc.Find("#f-kind").Find("option[selected]").First().Attr("value"); v != "spell" {
		t.Errorf("form kind prefill lost: got %q", v)
	}
	// Form kind default (item) must not filter the log.
	recAll := publicLogGet(h, "/corrections")
	docAll, _ := goquery.NewDocumentFromReader(strings.NewReader(recAll.Body.String()))
	if docAll.Find("tr[data-public-proposal]").Length() != 2 {
		t.Errorf("default form kind filtered public log to %d rows, want 2", docAll.Find("tr[data-public-proposal]").Length())
	}
}

func TestPublicLogPrivacyXSSAndJSONParity(t *testing.T) {
	longCur := strings.Repeat("é", 90)
	longProp := "<script>alert(1)</script>" + strings.Repeat("z", 90)
	longEv := strings.Repeat("e", 120)
	body := fmt.Sprintf(
		"{\"audit_id\":\"p1\",\"kind\":\"item\",\"id\":19019,\"field\":\"name\",\"current\":%q,\"proposed\":%q,\"evidence\":%q,\"status\":\"open\",\"submitter\":\"AliceSecret\"}\n"+
			"{\"audit_id\":\"p2\",\"kind\":\"spell\",\"id\":77,\"field\":\"name\",\"current\":\"c2\",\"proposed\":\"p2v\",\"evidence\":\"ev2\",\"status\":\"open\"}\n"+
			"{\"audit_id\":\"p2\",\"review\":{\"status\":\"rejected\",\"reviewer\":\"BobReviewer\",\"note\":\"secret note\"}}\n",
		longCur, longProp, longEv,
	)
	path := publicLogWrite(t, body)
	h := publicLogHandler(t, path)

	rec := publicLogGet(h, "/corrections")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /corrections status = %d", rec.Code)
	}
	html := rec.Body.String()
	for _, secret := range []string{"AliceSecret", "BobReviewer", "secret note"} {
		if strings.Contains(html, secret) {
			t.Errorf("privacy leak in HTML: %q", secret)
		}
	}
	if strings.Contains(html, "<script>alert(1)</script>") || !strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Errorf("XSS payload was not escaped in HTML")
	}
	for _, want := range []string{
		`name="proposed"`, `data-section="corrections-public-log"`, `class="bfilters `,
		"Submitter and reviewer names are not published", "Pending review", "(unreviewed — not applied)",
		`href="/items/19019"`, `data-id="19019"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML missing %q", want)
		}
	}

	jrec := publicLogGet(h, "/corrections?format=json")
	if jrec.Code != http.StatusOK {
		t.Fatalf("JSON status = %d", jrec.Code)
	}
	if ct := jrec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("JSON Content-Type = %q", ct)
	}
	for _, secret := range []string{"AliceSecret", "BobReviewer"} {
		if strings.Contains(jrec.Body.String(), secret) {
			t.Errorf("privacy leak in JSON: %q", secret)
		}
	}
	var jr struct {
		Count     int              `json:"count"`
		Page      int              `json:"page"`
		PageSize  int              `json:"page_size"`
		Returned  int              `json:"returned"`
		Proposals []map[string]any `json:"proposals"`
	}
	if err := json.Unmarshal(jrec.Body.Bytes(), &jr); err != nil {
		t.Fatal(err)
	}
	if jr.Count != 2 || jr.Returned != 2 || jr.Page != 1 || jr.PageSize != 25 || len(jr.Proposals) != 2 {
		t.Fatalf("unexpected JSON envelope: %+v", jr)
	}
	for _, obj := range jr.Proposals {
		for _, badKey := range []string{"submitter", "reviewer"} {
			if _, ok := obj[badKey]; ok {
				t.Errorf("JSON proposal has forbidden key %q", badKey)
			}
		}
	}
	if jr.Proposals[0]["status"] != "open" || jr.Proposals[0]["status_label"] != "Pending review" {
		t.Errorf("open JSON status label wrong: %v", jr.Proposals[0])
	}
	if jr.Proposals[0]["url"] != "/items/19019" || jr.Proposals[1]["status"] != "rejected" || jr.Proposals[1]["status_label"] != "Rejected" {
		t.Errorf("unexpected JSON proposal values: %v / %v", jr.Proposals[0], jr.Proposals[1])
	}
	if utf8.RuneCountInString(jr.Proposals[0]["current"].(string)) != 80 ||
		utf8.RuneCountInString(jr.Proposals[0]["proposed"].(string)) != 80 ||
		utf8.RuneCountInString(jr.Proposals[0]["evidence"].(string)) != 100 {
		t.Errorf("truncation rune limits not applied: %v", jr.Proposals[0])
	}

	// Page <-> JSON byte-for-byte equality of displayed Current/Proposed/Evidence cells.
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	rows := doc.Find("tr[data-public-proposal]")
	if rows.Length() != jr.Returned {
		t.Fatalf("HTML rows %d != JSON returned %d", rows.Length(), jr.Returned)
	}
	rows.Each(func(i int, row *goquery.Selection) {
		tds := row.Find("td")
		if tds.Eq(2).Text() != jr.Proposals[i]["current"].(string) ||
			tds.Eq(3).Text() != jr.Proposals[i]["proposed"].(string) ||
			tds.Eq(4).Text() != jr.Proposals[i]["evidence"].(string) {
			t.Errorf("row %d cell text differs from JSON values", i)
		}
		if row.AttrOr("data-status", "") != jr.Proposals[i]["status"].(string) {
			t.Errorf("row %d data-status mismatch", i)
		}
	})
}

func TestPublicLogMissingEmptyAndPagination(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.jsonl")
	h := publicLogHandler(t, missing)
	rec := publicLogGet(h, "/corrections")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "No public correction proposals recorded yet.") {
		t.Fatalf("missing log HTML: code=%d body has empty note=%v", rec.Code, strings.Contains(rec.Body.String(), "No public correction proposals recorded yet."))
	}
	jrec := publicLogGet(h, "/corrections?format=json")
	var jr map[string]any
	_ = json.Unmarshal(jrec.Body.Bytes(), &jr)
	if jrec.Code != http.StatusOK || jr["count"].(float64) != 0 || jr["returned"].(float64) != 0 {
		t.Fatalf("missing log JSON: code=%d body=%s", jrec.Code, jrec.Body.String())
	}

	var lines []string
	for i := 1; i <= 30; i++ {
		kind, id := "item", i
		if i%3 == 0 {
			kind, id = "spell", 500+i
		}
		lines = append(lines, fmt.Sprintf(`{"audit_id":"id%d","kind":"%s","id":%d,"field":"name","current":"c","proposed":"p","evidence":"e","status":"open"}`, i, kind, id))
	}
	p := publicLogWrite(t, strings.Join(lines, "\n")+"\n")

	p1 := loadPublicLog(p, "all", 1)
	if p1.Count != 30 || p1.Returned != 25 || p1.Caption != "Showing 1–25 of 30 proposals" || p1.NextURL == "" {
		t.Errorf("page 1 vm: %+v", p1)
	}
	p2 := loadPublicLog(p, "all", 2)
	if p2.Returned != 5 || p2.Caption != "Showing 26–30 of 30 proposals" || p2.PrevURL == "" {
		t.Errorf("page 2 vm: %+v", p2)
	}
	badPage := loadPublicLog(p, "all", 999)
	if badPage.Returned != 0 || badPage.Count != 30 || strings.Contains(badPage.Caption, "–") {
		t.Errorf("out-of-range caption inverted: %+v", badPage)
	}
	if invalid := loadPublicLog(p, "all", 0); invalid.Page != 1 || invalid.Returned != 25 {
		t.Errorf("page<1 did not default to 1: %+v", invalid)
	}

	h = publicLogHandler(t, p)
	// Spell filter link format and JSON download link carrying log_kind.
	recSpell := publicLogGet(h, "/corrections?log_kind=spell")
	docSpell, _ := goquery.NewDocumentFromReader(strings.NewReader(recSpell.Body.String()))
	var hrefs []string
	docSpell.Find("tr[data-public-proposal] td:first-child a").Each(func(_ int, a *goquery.Selection) {
		hrefs = append(hrefs, a.AttrOr("href", ""))
	})
	if len(hrefs) == 0 {
		t.Fatal("spell filter rendered 0 rows on mixed log")
	}
	for _, hr := range hrefs {
		if !strings.HasPrefix(hr, "/spells/") {
			t.Errorf("spell row link %q does not start with /spells/", hr)
		}
	}
	// JSON filtered link and count consistency
	dlHref, ok := docSpell.Find(`a:contains("Download log JSON")`).Attr("href")
	if !ok {
		t.Fatal("missing Download log JSON link")
	}
	u, _ := url.Parse(dlHref)
	if u.Query().Get("format") != "json" || u.Query().Get("log_kind") != "spell" {
		t.Errorf("Download JSON href query = %q", dlHref)
	}
	jrecSpell := publicLogGet(h, dlHref)
	var jrSpell struct {
		Count     int `json:"count"`
		Returned  int `json:"returned"`
		Proposals []struct {
			Kind string `json:"kind"`
		} `json:"proposals"`
	}
	if err := json.Unmarshal(jrecSpell.Body.Bytes(), &jrSpell); err != nil {
		t.Fatal(err)
	}
	if jrSpell.Count != len(hrefs) || jrSpell.Returned != len(hrefs) {
		t.Errorf("filtered count %d != html rows %d", jrSpell.Count, len(hrefs))
	}
	for _, pr := range jrSpell.Proposals {
		if pr.Kind != "spell" {
			t.Errorf("non-spell in log_kind=spell JSON: %s", pr.Kind)
		}
	}
	// Out-of-range HTML page never prints inverted start-end.
	rec999 := publicLogGet(h, "/corrections?page=999")
	if strings.Contains(rec999.Body.String(), "999–") || !strings.Contains(rec999.Body.String(), "Showing 0 of 30 proposals") {
		t.Errorf("page=999 HTML caption wrong")
	}
}

func TestPublicLogUnreadablePath(t *testing.T) {
	dirPath := t.TempDir() // a directory: os.Open succeeds, Read fails in Scanner
	vm := loadPublicLog(dirPath, "all", 1)
	if !vm.Unavailable {
		t.Fatalf("expected Unavailable for directory audit log path, got %+v", vm)
	}
	h := publicLogHandler(t, dirPath)
	rec := publicLogGet(h, "/corrections")
	if rec.Code != http.StatusOK {
		t.Fatalf("unreadable HTML status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Public proposal log temporarily unavailable.") ||
		!strings.Contains(rec.Body.String(), `name="proposed"`) ||
		strings.Contains(rec.Body.String(), `data-public-proposal="1"`) {
		t.Errorf("unreadable HTML did not render honest note + form with 0 fake rows")
	}
	jrec := publicLogGet(h, "/corrections?format=json")
	if jrec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unreadable JSON status = %d, want 503", jrec.Code)
	}
	var errObj map[string]string
	if err := json.Unmarshal(jrec.Body.Bytes(), &errObj); err != nil || errObj["error"] != "log_unavailable" {
		t.Errorf("unreadable JSON body = %s, want error=log_unavailable", jrec.Body.String())
	}
}
