package apiv1

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/corrections"
)

func correctionsAPITestRouter() http.Handler {
	groups := [][]platform.Route{Routes(), corrections.Routes()}
	return platform.NewRouterWithPinger(nil, nil, groups...)
}

func writeCorrectionsFixture(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "corrections.jsonl")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return p
}

func assertNoPrivacyKeys(t *testing.T, v any) {
	t.Helper()
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			lk := strings.ToLower(k)
			for _, bad := range []string{"submitter", "reviewer", "notes"} {
				if strings.Contains(lk, bad) {
					t.Errorf("forbidden key %q contains %q", k, bad)
				}
			}
			assertNoPrivacyKeys(t, val)
		}
	case []any:
		for _, item := range x {
			assertNoPrivacyKeys(t, item)
		}
	}
}

func TestCorrectionsPublicAPIParityPrivacyAndMethods(t *testing.T) {
	var lines []string
	for i := 1; i <= 30; i++ {
		kind := "item"
		if i%3 == 0 {
			kind = "spell"
		}
		lines = append(lines, fmt.Sprintf(
			`{"audit_id":"20261222T153711Z-%04d","kind":%q,"id":%d,"field":"name","current":"Old %d","proposed":"New %d","evidence":"src","status":"open","submitter":"AliceSecret","notes":"secret admin note"}`,
			i, kind, 19000+i, i, i,
		))
	}
	lines = append(lines, `{"audit_id":"20261222T153711Z-0001","review":{"status":"approved","reviewer":"BobReviewer","note":"reviewer secret note"}}`)
	auditPath := writeCorrectionsFixture(t, strings.Join(lines, "\n")+"\n")
	t.Setenv("NOTTHOTT_AUDIT_LOG", auditPath)
	h := correctionsAPITestRouter()

	for _, q := range []string{"", "?page=1&page_size=1", "?page=2", "?log_kind=item", "?log_kind=spell&page=2", "?log_kind=bogus&page=0", "?format=html", "?page=abc"} {
		reqA := httptest.NewRequest(http.MethodGet, "/api/v1/corrections"+q, nil)
		recA := httptest.NewRecorder()
		h.ServeHTTP(recA, reqA)
		if recA.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/corrections%s status = %d, body=%s", q, recA.Code, recA.Body.String())
		}
		if ct := recA.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
			t.Errorf("Content-Type = %q", ct)
		}
		if recA.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Errorf("missing public CORS header")
		}
		if recA.Header().Get("Set-Cookie") != "" {
			t.Errorf("unexpected Set-Cookie header")
		}

		reqB := httptest.NewRequest(http.MethodGet, "/corrections?format=json"+func() string {
			if q == "" {
				return ""
			}
			return "&" + strings.TrimPrefix(q, "?")
		}(), nil)
		recB := httptest.NewRecorder()
		h.ServeHTTP(recB, reqB)
		if recB.Code != http.StatusOK || recB.Body.String() != recA.Body.String() {
			t.Fatalf("byte parity failed for %q: api=%d fmt=%d", q, recA.Code, recB.Code)
		}

		var decoded map[string]any
		if err := json.Unmarshal(recA.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("decode: %v", err)
		}
		assertNoPrivacyKeys(t, decoded)
		bodyStr := recA.Body.String()
		for _, secret := range []string{"AliceSecret", "BobReviewer", "secret admin note", "reviewer secret note"} {
			if strings.Contains(bodyStr, secret) {
				t.Errorf("privacy secret %q leaked for %q", secret, q)
			}
		}
		props, ok := decoded["proposals"].([]any)
		if !ok {
			t.Fatalf("proposals missing")
		}
		if q == "" && len(props) != 25 {
			t.Errorf("page 1 proposals = %d, want 25", len(props))
		}
		for _, p := range props {
			pm := p.(map[string]any)
			ts, _ := pm["submitted_at"].(string)
			if _, err := time.Parse(time.RFC3339, ts); err != nil {
				t.Errorf("submitted_at %q not RFC3339: %v", ts, err)
			}
		}
	}

	// HTML page still renders public log.
	recHTML := httptest.NewRecorder()
	h.ServeHTTP(recHTML, httptest.NewRequest(http.MethodGet, "/corrections", nil))
	if recHTML.Code != http.StatusOK || !strings.Contains(recHTML.Body.String(), "Submitted (UTC)") {
		t.Errorf("HTML /corrections broken: status=%d", recHTML.Code)
	}

	// Method not allowed on POST; audit file untouched. Hermetic fixture only.
	before, _ := os.ReadFile(auditPath)
	recPost := httptest.NewRecorder()
	h.ServeHTTP(recPost, httptest.NewRequest(http.MethodPost, "/api/v1/corrections", strings.NewReader(`{"kind":"item"}`)))
	if recPost.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /api/v1/corrections status = %d, want 405", recPost.Code)
	}
	after, _ := os.ReadFile(auditPath)
	if string(before) != string(after) {
		t.Errorf("POST modified audit fixture")
	}
}

func TestCorrectionsPublicAPIUnavailableLog(t *testing.T) {
	t.Setenv("NOTTHOTT_AUDIT_LOG", t.TempDir()) // directory: ReadAuditLog fails
	h := correctionsAPITestRouter()
	for _, target := range []string{"/api/v1/corrections", "/corrections?format=json"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s status = %d, want 503", target, rec.Code)
		}
		var errObj map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &errObj); err != nil || errObj["error"] != "log_unavailable" {
			t.Errorf("%s error body = %s", target, rec.Body.String())
		}
	}
}

func TestCorrectionsPublicAPILiveReadOnly(t *testing.T) {
	if os.Getenv("NOTTHOTT_DSN") == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live public corrections parity test")
	}
	h := correctionsAPITestRouter()
	recA := httptest.NewRecorder()
	h.ServeHTTP(recA, httptest.NewRequest(http.MethodGet, "/api/v1/corrections", nil))
	recB := httptest.NewRecorder()
	h.ServeHTTP(recB, httptest.NewRequest(http.MethodGet, "/corrections?format=json", nil))
	if recA.Code != http.StatusOK || recA.Body.String() != recB.Body.String() {
		t.Fatalf("live parity failed: status=%d fmtStatus=%d", recA.Code, recB.Code)
	}
	var decoded map[string]any
	if err := json.Unmarshal(recA.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	assertNoPrivacyKeys(t, decoded)
	for _, p := range decoded["proposals"].([]any) {
		pm := p.(map[string]any)
		if sa, _ := pm["submitted_at"].(string); sa == "" {
			t.Errorf("live proposal missing submitted_at: %v", pm["audit_id"])
		}
	}
}

func TestCorrectionsPublicOpenAPIDocumented(t *testing.T) {
	spec := loadSpecDoc()
	paths := spec["paths"].(map[string]any)
	entry, ok := paths["/api/v1/corrections"].(map[string]any)
	if !ok {
		t.Fatal("openapi.json missing /api/v1/corrections")
	}
	get, ok := entry["get"].(map[string]any)
	if !ok {
		t.Fatal("missing get operation")
	}
	codes := get["responses"].(map[string]any)
	if codes["200"] == nil || codes["503"] == nil {
		t.Errorf("expected 200 and 503 responses, got %v", codes)
	}
}
