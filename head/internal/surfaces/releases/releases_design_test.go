package releases

import (
	"net/http"
	"strings"
	"testing"
)

func TestMaxReleaseIDComparesNumericSemverTuples(t *testing.T) {
	// Numeric tuple compare: patch 10 must beat patch 9 even though "9" > "10"
	// as a plain string.
	got := maxReleaseID([]string{"v2026.12.9", "v2026.12.10"})
	if got != "v2026.12.10" {
		t.Errorf("maxReleaseID([v2026.12.9 v2026.12.10]) = %q, want v2026.12.10", got)
	}
	// Order of input rows must not change the answer.
	got = maxReleaseID([]string{"v2026.12.10", "v2026.12.9"})
	if got != "v2026.12.10" {
		t.Errorf("maxReleaseID([v2026.12.10 v2026.12.9]) = %q, want v2026.12.10", got)
	}
	// Year and month dominate patch, numerically.
	got = maxReleaseID([]string{"v2025.12.99", "v2026.9.10", "v2026.10.1"})
	if got != "v2026.10.1" {
		t.Errorf("maxReleaseID across years/months = %q, want v2026.10.1", got)
	}
	// A later month at the same year beats an earlier month with a bigger patch.
	got = maxReleaseID([]string{"v2026.1.99", "v2026.2.1"})
	if got != "v2026.2.1" {
		t.Errorf("maxReleaseID month vs patch = %q, want v2026.2.1", got)
	}
	// Malformed ids are ignored rather than sorted lexically.
	got = maxReleaseID([]string{"not-a-release", "v2026.12.3", "v2026.x.9", ""})
	if got != "v2026.12.3" {
		t.Errorf("maxReleaseID with malformed ids = %q, want v2026.12.3", got)
	}
	if got := maxReleaseID(nil); got != "" {
		t.Errorf("maxReleaseID(nil) = %q, want empty", got)
	}
}

func TestFormatReleaseDate(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"2026-12-23T20:59:37Z", "2026-12-23 20:59:37 UTC"},
		{"2026-01-02T00:00:00Z", "2026-01-02 00:00:00 UTC"},
		{" 2026-07-04T12:34:56Z ", "2026-07-04 12:34:56 UTC"},
		{"", ""},
		// Non-UTC / non-ISO values render unchanged rather than being guessed.
		{"2026-12-23", "2026-12-23"},
		{"2026-12-23T20:59:37+02:00", "2026-12-23T20:59:37+02:00"},
	}
	for _, tc := range cases {
		if got := formatReleaseDate(tc.raw); got != tc.want {
			t.Errorf("formatReleaseDate(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestDataReleasesPageRendersLatestSideCardAndTime(t *testing.T) {
	indexPath := writeIndex(t, fixtureIndex)
	h := newReleasesRouter(t, indexPath, "", "", stubQuerier{})
	rec := get(t, h, http.MethodGet, "/data-releases")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /data-releases status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	// Side card shows the max semver across listed rows (v2026.1.2 in the fixture).
	if !strings.Contains(body, `class="rel-side-ver"`) {
		t.Errorf("index page missing the latest-release side card version element")
	}
	if !strings.Contains(body, ">v2026.1.2</div>") {
		t.Errorf("index page latest-release side card does not show v2026.1.2")
	}
	// Visible Date text is humanized; the raw ISO string stays in the time attributes.
	if !strings.Contains(body, ">2026-12-20 00:00:00 UTC</time>") {
		t.Errorf("index page Date cell does not render the humanized UTC display text")
	}
	if !strings.Contains(body, `datetime="2026-12-20T00:00:00Z"`) || !strings.Contains(body, `title="2026-12-20T00:00:00Z"`) {
		t.Errorf("index page Date cell time element must keep the raw ISO string in datetime and title attributes")
	}
}
