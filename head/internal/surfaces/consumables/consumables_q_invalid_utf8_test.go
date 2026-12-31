package consumables

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseBrowseFilterRejectsInvalidQueryText(t *testing.T) {
	// NUL bytes and invalid UTF-8 in q must fail before reaching PostgreSQL,
	// where they would otherwise surface as a 500 "database error".
	invalid := []string{"%00", "a%00b", "%FF%FE", "%C3%28", "%ED%A0%80"}
	for _, raw := range invalid {
		target := "/consumables?q=" + raw
		req := httptest.NewRequest(http.MethodGet, target, nil)
		_, err := parseBrowseFilter(req)
		if err == nil {
			t.Errorf("parseBrowseFilter(GET %s) err = nil, want invalid search query text", target)
			continue
		}
		if got := err.Error(); got != "invalid search query text" {
			t.Errorf("parseBrowseFilter(GET %s) err = %q, want %q", target, got, "invalid search query text")
		}
		for _, banned := range []string{"database error", "SQLSTATE"} {
			if strings.Contains(err.Error(), banned) {
				t.Errorf("parseBrowseFilter(GET %s) err = %q, must not contain %q", target, err.Error(), banned)
			}
		}
	}

	valid := []struct {
		target string
		want   string
	}{
		{target: "/consumables?q=abc", want: "abc"},
		{target: "/consumables?q=%C3%A4", want: "ä"},
		{target: "/consumables", want: ""},
	}
	for _, tc := range valid {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		f, err := parseBrowseFilter(req)
		if err != nil {
			t.Errorf("parseBrowseFilter(GET %s) err = %v, want nil", tc.target, err)
			continue
		}
		if f.Query != tc.want {
			t.Errorf("parseBrowseFilter(GET %s) Query = %q, want %q", tc.target, f.Query, tc.want)
		}
	}
}

func TestHandleBrowseRejectsInvalidQueryText(t *testing.T) {
	// parseBrowseFilter runs before resolve(), so this stays offline (no DB).
	for _, hx := range []bool{false, true} {
		req := httptest.NewRequest(http.MethodGet, "/consumables?q=%00", nil)
		if hx {
			req.Header.Set("HX-Request", "true")
		}
		rec := httptest.NewRecorder()
		handleBrowse(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("handleBrowse(q=%%00, hx=%v) status = %d, want 400", hx, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "invalid search query text") {
			t.Errorf("handleBrowse(q=%%00, hx=%v) body = %q, want invalid search query text", hx, body)
		}
		for _, banned := range []string{"database error", "SQLSTATE"} {
			if strings.Contains(body, banned) {
				t.Errorf("handleBrowse(q=%%00, hx=%v) body = %q, must not contain %q", hx, body, banned)
			}
		}
	}
}
