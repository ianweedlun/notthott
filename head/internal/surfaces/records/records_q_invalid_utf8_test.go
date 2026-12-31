package records

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// TestParseBrowseFilterRejectsInvalidQ pins that the HTML browse q parameter
// rejects NUL bytes and invalid UTF-8 before it can reach PostgreSQL (which
// would otherwise return a 500 database error) while keeping valid search text
// unchanged.
func TestParseBrowseFilterRejectsInvalidQ(t *testing.T) {
	invalid := []struct {
		name   string
		target string
	}{
		{"nul", "/items?q=%00"},
		{"embedded_nul", "/items?q=a%00b"},
		{"invalid_utf8_ff_fe", "/items?q=%FF%FE"},
		{"truncated_utf8", "/items?q=%C3%28"},
		{"lone_surrogate", "/items?q=%ED%A0%80"},
	}
	for _, kind := range []string{"item", "spell"} {
		for _, tc := range invalid {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			_, err := parseBrowseFilter(kind, req)
			if err == nil {
				t.Errorf("parseBrowseFilter(%q, %s) err = nil, want error", kind, tc.target)
				continue
			}
			if got := err.Error(); got != "invalid search query text" {
				t.Errorf("parseBrowseFilter(%q, %s) err = %q, want %q", kind, tc.target, got, "invalid search query text")
			}
			for _, leak := range []string{"SQLSTATE", "database error", "pgx", "Postgres"} {
				if strings.Contains(err.Error(), leak) {
					t.Errorf("parseBrowseFilter(%q, %s) err %q leaks %q", kind, tc.target, err.Error(), leak)
				}
			}
		}
	}

	// Decoded NUL byte inserted directly into the request query (not via the
	// URL parser), covering the strings.ContainsRune path.
	for _, rawQ := range []string{"a\x00b", "q=" + url.QueryEscape("a\x00b"), "q=" + url.QueryEscape("\x00")} {
		req := httptest.NewRequest(http.MethodGet, "/items", nil)
		if strings.HasPrefix(rawQ, "q=") {
			req.URL.RawQuery = rawQ
		} else {
			req.URL.RawQuery = "q=" + strings.ReplaceAll(url.QueryEscape(rawQ), "+", "%20")
		}
		_, err := parseBrowseFilter("item", req)
		if err == nil || err.Error() != "invalid search query text" {
			t.Errorf("parseBrowseFilter(item, raw query %q) err = %v, want invalid search query text", req.URL.RawQuery, err)
		}
	}
}

// TestParseBrowseFilterValidQUnchanged pins that valid Unicode and plain search
// text still parse with the trimmed query preserved.
func TestParseBrowseFilterValidQUnchanged(t *testing.T) {
	valid := []struct {
		name   string
		target string
		want   string
	}{
		{"plain", "/items?q=sword", "sword"},
		{"abc", "/items?q=abc", "abc"},
		{"a_umlaut", "/items?q=%C3%A4", "ä"},
		{"emoji", "/items?q=%F0%9F%98%80", "😀"},
		{"sharp_s", "/items?q=%C3%9F", "ß"},
		{"dotted_I", "/items?q=%C4%B0", "İ"},
		{"percent_literal", "/items?q=%2525", "%25"},
		{"percent", "/items?q=%25", "%"},
		{"trimmed", "/items?q=%20sword%20", "sword"},
		{"whitespace_only", "/items?q=%09%0A", ""},
		{"no_q", "/items", ""},
	}
	for _, tc := range valid {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		f, err := parseBrowseFilter("item", req)
		if err != nil {
			t.Errorf("parseBrowseFilter(%s) err = %v, want nil", tc.name, err)
			continue
		}
		if f.Query != tc.want {
			t.Errorf("parseBrowseFilter(%s).Query = %q, want %q", tc.name, f.Query, tc.want)
		}
	}
}

// TestHandleBrowseInvalidQReturns400 pins the handler mapping: invalid q is a
// 400 text/plain response before any database pool is resolved, including htmx
// fragment requests, and never surfaces a database error.
func TestHandleBrowseInvalidQReturns400(t *testing.T) {
	cases := []struct {
		kind   string
		target string
	}{
		{"item", "/items?q=%00"},
		{"item", "/items?q=a%00b"},
		{"item", "/items?q=%FF%FE"},
		{"item", "/items?q=%C3%28"},
		{"item", "/items?q=%ED%A0%80"},
		{"spell", "/spells?q=%00"},
		{"quest", "/quests?q=%00"},
		{"npc", "/npcs?q=%00"},
	}
	for _, tc := range cases {
		for _, hx := range []bool{false, true} {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			if hx {
				req.Header.Set("HX-Request", "true")
			}
			rec := httptest.NewRecorder()
			handleBrowse(tc.kind)(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("handleBrowse(%q, %s, hx=%v) status = %d, want 400", tc.kind, tc.target, hx, rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
				t.Errorf("handleBrowse(%q, %s, hx=%v) Content-Type = %q, want text/plain", tc.kind, tc.target, hx, ct)
			}
			body := rec.Body.String()
			if strings.TrimSpace(body) != "invalid search query text" {
				t.Errorf("handleBrowse(%q, %s, hx=%v) body = %q, want invalid search query text", tc.kind, tc.target, hx, body)
			}
			for _, leak := range []string{"database error", "SQLSTATE", "pgx"} {
				if strings.Contains(body, leak) {
					t.Errorf("handleBrowse(%q, %s, hx=%v) body %q leaks %q", tc.kind, tc.target, hx, body, leak)
				}
			}
		}
	}
}
