package embed

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestTooltipsRichScript guards the Wave A rich tooltip script: sidecar-safe
// icons, money/ms formatting helpers, no recursive tooltip triggers inside
// the tooltip DOM, no competitor brand string, and the item-stats endpoint
// degrading cleanly without a pool.
func TestTooltipsRichScript(t *testing.T) {
	router := newEmbedRouter(t)
	script := get(t, router, http.MethodGet, "/embed/tooltips.js").Body.String()

	// Eleven kinds intact (also pinned by TestEmbedNineKinds).
	kinds := regexp.MustCompile(`var KINDS = \{([^}]+)\}`).FindStringSubmatch(script)
	if len(kinds) != 2 {
		t.Fatal("served script has no KINDS table")
	}
	entries := regexp.MustCompile(`'?([a-z-]+)'?: '([a-z-]+)'`).FindAllStringSubmatch(kinds[1], -1)
	if len(entries) != 11 {
		t.Errorf("served KINDS entries = %d; want 11", len(entries))
	}

	// Icon emission: only for positive icon_id, /icons/ prefix, lazy, and a
	// remove-on-error fallback so a missing sidecar PNG leaves no broken box.
	for _, want := range []string{
		"createElement('img')",
		"/icons/",
		"onerror",
		"this.remove()",
		"img.loading = 'lazy'",
		"min(320px,calc(100vw - 16px))",
		"/embed/tooltip/item-stats/",
		"item_stats",
		"Buy: ",
		"Sell: ",
		" yd range",
		" cast",
		" cooldown",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("tooltips.js missing rich-tooltip marker %q", want)
		}
	}
	if strings.Contains(script, "[value]") {
		t.Error("tooltips.js must not contain the raw bracket formula token")
	}
	if strings.Contains(strings.ToLower(script), "wow"+"head") {
		t.Error("tooltips.js must not contain the competitor brand string")
	}

	// No recursive tooltip trigger inside the tooltip DOM render path.
	start := strings.Index(script, "function render(rec, spec, anchor) {")
	end := strings.Index(script, "function position(anchor) {")
	if start < 0 || end < 0 || end <= start {
		t.Fatal("render/position functions not found in tooltips.js")
	}
	if renderBody := script[start:end]; strings.Contains(renderBody, "data-notthott") {
		t.Error("tooltip render path must not emit data-notthott triggers inside the tooltip")
	}
	if !strings.Contains(script[start:end], "nt-head") {
		t.Error("tooltip render path must build the nt-head icon row")
	}

	// Item-stats endpoint without a pool: clean 503, never a bare 200/500.
	rec := get(t, router, http.MethodGet, "/embed/tooltip/item-stats/19019")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET item-stats without pool status = %d, want 503", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "item_stats") {
		t.Errorf("item-stats 503 body = %q, want item_stats error", rec.Body.String())
	}
	for _, bad := range []string{"/embed/tooltip/item-stats/abc", "/embed/tooltip/item-stats/0", "/embed/tooltip/item-stats/-1"} {
		if code := get(t, router, http.MethodGet, bad).Code; code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400", bad, code)
		}
	}
}

// TestTooltipsRichHelpersNode executes the extracted fmtMoney/fmtSecs helper
// sources under Node (when present) and pins the clean formatting cases.
func TestTooltipsRichHelpersNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available; helper formatting covered by substring pins")
	}
	start := strings.Index(tooltipsJS, "function fmtMoney(copper) {")
	end := strings.Index(tooltipsJS, "var SLOTS =")
	if start < 0 || end < 0 || end <= start {
		t.Fatal("fmtMoney/fmtSecs helpers not found in tooltips.js")
	}
	harness := tooltipsJS[start:end] + `
var cases = [
  fmtMoney(255355), fmtMoney(1276777), fmtMoney(900), fmtMoney(55),
  fmtMoney(10000), fmtMoney(100), fmtMoney(0),
  fmtSecs(1500), fmtSecs(15000), fmtSecs(4500), fmtSecs(0), fmtSecs(250)
];
cases.forEach(function (v) { console.log(v); });
`
	path := filepath.Join(t.TempDir(), "helpers.js")
	if err := os.WriteFile(path, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, path).Output()
	if err != nil {
		t.Fatalf("node helper harness failed: %v", err)
	}
	want := []string{"25g 53s 55c", "127g 67s 77c", "9s", "55c", "1g", "1s", "", "1.5s", "15s", "4.5s", "", "0.25s"}
	got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(got) != len(want) {
		t.Fatalf("helper outputs = %q; want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("helper case %d = %q; want %q", i, got[i], want[i])
		}
	}
}
