package itemsets

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseFilterInvalidQueryText(t *testing.T) {
	cases := []struct {
		name   string
		target string
	}{
		{"nul", "/item-sets?q=%00"},
		{"embedded_nul", "/item-sets?q=a%00b"},
		{"invalid_ff_fe", "/item-sets?q=%FF%FE"},
		{"invalid_c3_28", "/item-sets?q=%C3%28"},
		{"surrogate_ed_a0_80", "/item-sets?q=%ED%A0%80"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			_, err := parseFilter(req)
			if err == nil {
				t.Fatalf("parseFilter(%q) err = nil, want invalid search query text", tc.target)
			}
			if err.Error() != "invalid search query text" {
				t.Fatalf("parseFilter(%q) err = %q, want %q", tc.target, err.Error(), "invalid search query text")
			}
		})
	}
}

func TestParseFilterValidQueryText(t *testing.T) {
	cases := []struct {
		name      string
		target    string
		wantQuery string
	}{
		{"ascii", "/item-sets?q=abc", "abc"},
		{"utf8_umlaut", "/item-sets?q=%C3%A4", "ä"},
		{"absent", "/item-sets", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			f, err := parseFilter(req)
			if err != nil {
				t.Fatalf("parseFilter(%q) unexpected err: %v", tc.target, err)
			}
			if f.Query != tc.wantQuery {
				t.Fatalf("parseFilter(%q).Query = %q, want %q", tc.target, f.Query, tc.wantQuery)
			}
		})
	}
}

func TestHandleBrowseInvalidQueryTextIs400(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/item-sets?q=%00", nil)
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "invalid search query text") {
		t.Fatalf("body = %q, want it to contain %q", body, "invalid search query text")
	}
	for _, forbidden := range []string{"database error", "SQLSTATE"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("body = %q, must not contain %q", body, forbidden)
		}
	}
}
