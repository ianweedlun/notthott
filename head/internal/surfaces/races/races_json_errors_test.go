package races

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestDetailJSONErrors(t *testing.T) {
	q := sampleFixtures(t)

	// format=json error responses must be JSON with an error code.
	jsonCases := []struct {
		target   string
		wantCode int
		wantErr  string
	}{
		{"/races/999999?format=json", http.StatusNotFound, "not_found"},
		{"/races/abc?format=json", http.StatusBadRequest, "invalid_id"},
		{"/races/0?format=json", http.StatusBadRequest, "invalid_id"},
	}
	for _, tc := range jsonCases {
		rec, _ := serveTest(t, q, tc.target)
		if rec.Code != tc.wantCode {
			t.Fatalf("%s status = %d, want %d", tc.target, rec.Code, tc.wantCode)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Fatalf("%s content-type = %q, want application/json", tc.target, ct)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s json decode: %v (body=%q)", tc.target, err, rec.Body.String())
		}
		if body["error"] != tc.wantErr {
			t.Fatalf("%s error = %v, want %q", tc.target, body["error"], tc.wantErr)
		}
		if detail, _ := body["detail"].(string); detail == "" {
			t.Fatalf("%s missing detail in %v", tc.target, body)
		}
	}

	// Non-JSON controls: early error paths remain byte-identical to the original responses.
	rec400, _ := serveTest(t, q, "/races/abc")
	if rec400.Code != http.StatusBadRequest {
		t.Fatalf("/races/abc status = %d, want 400", rec400.Code)
	}
	if ct := rec400.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("/races/abc content-type = %q, want text/plain", ct)
	}
	if got := rec400.Body.String(); got != "Invalid race ID.\n" {
		t.Fatalf("/races/abc body = %q, want %q", got, "Invalid race ID.\n")
	}
	rec404, _ := serveTest(t, q, "/races/999999")
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("/races/999999 status = %d, want 404", rec404.Code)
	}
	if ct := rec404.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("/races/999999 content-type = %q, want text/html", ct)
	}

	// format=json 200 success path stays intact.
	rec200, _ := serveTest(t, q, "/races/1?format=json")
	if rec200.Code != http.StatusOK {
		t.Fatalf("/races/1?format=json status = %d, want 200", rec200.Code)
	}
	if ct := rec200.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("/races/1?format=json content-type = %q, want application/json", ct)
	}
	var okBody struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(rec200.Body.Bytes(), &okBody); err != nil {
		t.Fatalf("/races/1?format=json json decode: %v", err)
	}
	if okBody.Name != "Human" {
		t.Fatalf("/races/1?format=json name = %q, want Human", okBody.Name)
	}
}
