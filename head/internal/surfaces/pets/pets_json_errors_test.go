package pets

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestPetsDetailJSONErrorBodies(t *testing.T) {
	q := sampleQuerier(t)
	cases := []struct {
		target   string
		status   int
		wantCode string
	}{
		{"/pets/999999999?format=json", http.StatusNotFound, "not_found"},
		{"/pets/abc?format=json", http.StatusBadRequest, "invalid_id"},
		{"/pets/0?format=json", http.StatusBadRequest, "invalid_id"},
	}
	for _, tc := range cases {
		rec, _ := serveTest(t, q, tc.target)
		if rec.Code != tc.status {
			t.Errorf("%s status = %d, want %d", tc.target, rec.Code, tc.status)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("%s Content-Type = %q, want application/json prefix", tc.target, ct)
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Errorf("%s body is not JSON: %v (%q)", tc.target, err, rec.Body.String())
			continue
		}
		code, _ := payload["error"].(string)
		if code != tc.wantCode {
			t.Errorf("%s error = %q, want %q", tc.target, code, tc.wantCode)
		}
		if detail, _ := payload["detail"].(string); detail == "" {
			t.Errorf("%s missing non-empty detail: %q", tc.target, rec.Body.String())
		}
	}
}

func TestPetsDetailJSONUnavailableErrorBody(t *testing.T) {
	// No querier in context: resolve() fails with the database pool error.
	r := chi.NewRouter()
	r.Get("/pets/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, "/pets/28?format=json", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json prefix", ct)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("body is not JSON: %v (%q)", err, rec.Body.String())
	}
	if code, _ := payload["error"].(string); code != "unavailable" {
		t.Errorf("error = %q, want unavailable", code)
	}
}

func TestPetsDetailNonJSONErrorControls(t *testing.T) {
	q := sampleQuerier(t)
	rec404, _ := serveTest(t, q, "/pets/999999999")
	if rec404.Code != http.StatusNotFound {
		t.Errorf("non-JSON missing status = %d, want 404", rec404.Code)
	}
	if ct := rec404.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("non-JSON missing Content-Type = %q, want text/html prefix", ct)
	}
	rec400, _ := serveTest(t, q, "/pets/abc")
	if rec400.Code != http.StatusBadRequest {
		t.Errorf("non-JSON invalid id status = %d, want 400", rec400.Code)
	}
	if ct := rec400.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("non-JSON invalid id Content-Type = %q, want text/plain prefix", ct)
	}
	if got := rec400.Body.String(); got != "Invalid family ID.\n" {
		t.Errorf("non-JSON invalid id body = %q, want %q", got, "Invalid family ID.\n")
	}
}

func TestPetsDetailJSONSuccessUnchanged(t *testing.T) {
	q := sampleQuerier(t)
	rec, _ := serveTest(t, q, "/pets/28?format=json")
	if rec.Code != http.StatusOK {
		t.Fatalf("json success status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("json success Content-Type = %q, want application/json prefix", ct)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json success body is not JSON: %v", err)
	}
	if name, _ := payload["name"].(string); name != "Remote Control" {
		t.Errorf("json success name = %q, want Remote Control", name)
	}
	if kind, _ := payload["kind"].(string); kind != kindFamily {
		t.Errorf("json success kind = %q, want %q", kind, kindFamily)
	}
}
