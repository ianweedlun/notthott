package layerindex

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestBrowseInvalidQReturns400BeforeLayerAccess pins that /vendors and /rares
// reject NUL or invalid-UTF-8 q values with 400 text/plain before touching the
// database pool, so they no longer mislabel the input error as a 503 layer
// outage. Both handlers run offline here (no IndexStore / RareQuerier).
func TestBrowseInvalidQReturns400BeforeLayerAccess(t *testing.T) {
	const wantBody = "invalid search query text\n"
	cases := []struct {
		name    string
		handler http.HandlerFunc
		target  string
	}{
		{"vendors_nul", handleVendors, "/vendors?q=%00"},
		{"vendors_invalid_utf8", handleVendors, "/vendors?q=%FF%FE"},
		{"vendors_embedded_nul", handleVendors, "/vendors?q=Su%00san"},
		{"rares_nul", handleRareIndex, "/rares?q=%00"},
		{"rares_invalid_utf8", handleRareIndex, "/rares?q=%FF%FE"},
		{"rares_embedded_nul", handleRareIndex, "/rares?q=Rare%001"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			tc.handler(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s status = %d, want 400 (body %q)", tc.target, rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
				t.Errorf("%s Content-Type = %q, want text/plain; charset=utf-8", tc.target, ct)
			}
			if got := rec.Body.String(); got != wantBody {
				t.Errorf("%s body = %q, want %q", tc.target, got, wantBody)
			}
			body := strings.ToLower(rec.Body.String())
			if strings.Contains(body, "unavailable") || strings.Contains(body, "vendor_layer_unavailable") {
				t.Errorf("%s body mislabels validation error as layer outage: %q", tc.target, rec.Body.String())
			}
		})
	}
}

// TestBrowseEmptyQStillReachesLayerPath ensures the guard only fires on bad
// bytes: with no store/querier attached the handlers still take their existing
// 503 unavailable path for a plain request.
func TestBrowseEmptyQStillReachesLayerPath(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		target  string
	}{
		{"vendors_no_q", handleVendors, "/vendors"},
		{"rares_no_q", handleRareIndex, "/rares"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			tc.handler(rec, req)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("%s status = %d, want 503 (existing unavailable path)", tc.target, rec.Code)
			}
		})
	}
}
