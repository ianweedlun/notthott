package releases

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func stripDetailsText(t *testing.T, html string) string {
	t.Helper()
	doc := semtest.ParseHTML(t, html)
	doc.Find("details").Remove()
	return doc.Text()
}

func assertNoBadgeXS(t *testing.T, html string) {
	t.Helper()
	if strings.Contains(html, "badge-xs") {
		t.Errorf("cookbook HTML must not contain sub-12px badge-xs class")
	}
}

func writeCanonPinFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "canon-reprohash")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write canon pin file: %v", err)
	}
	return p
}

func TestCookbookCanonicalPinMatch(t *testing.T) {
	const canonPin = "b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332"
	pinPath := writeCanonPinFile(t, "  "+canonPin+"\n")
	t.Setenv("NOTTHOTT_CANON_REPROHASH_FILE", pinPath)

	indexPath := writeIndex(t, fixtureIndex)
	h := newReleasesRouter(t, indexPath, "", "", stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 870588},
		repro: oracle2.ReproHashResult{
			ReproHash:  canonPin,
			Entities:   172585,
			Statements: 870588,
			Qualifiers: 5681,
		},
	})

	rec := get(t, h, http.MethodGet, "/data-releases/cookbook")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /data-releases/cookbook status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	visible := stripDetailsText(t, body)

	assertNoBadgeXS(t, body)

	for _, want := range []string{
		"Canonical reprohash pin:",
		canonPin,
		"matches canonical reprohash pin",
	} {
		if !strings.Contains(visible, want) {
			t.Errorf("visible cookbook text missing %q", want)
		}
	}
	for _, forbid := range []string{
		"(D3 baseline)",
		"differs — baseline needs a dated re-baseline ruling",
		"baseline needs a dated re-baseline ruling",
		"differs from canonical reprohash pin",
		RecordedBaselineReproHash,
	} {
		if strings.Contains(visible, forbid) {
			t.Errorf("visible cookbook text outside <details> must not contain %q", forbid)
		}
	}
	// Superseded historical D3 reference stays inside collapsed <details>.
	if !strings.Contains(body, "Historical pre-Batch-1 D3 baseline (superseded reference)") {
		t.Errorf("cookbook missing historical D3 reference details summary")
	}
}

func TestCookbookCanonicalPinMismatch(t *testing.T) {
	const (
		canonPin = "1111111111111111111111111111111111111111111111111111111111111111"
		liveHash = "b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332"
	)
	pinPath := writeCanonPinFile(t, canonPin+"\n")
	t.Setenv("NOTTHOTT_CANON_REPROHASH_FILE", pinPath)

	indexPath := writeIndex(t, fixtureIndex)
	h := newReleasesRouter(t, indexPath, "", "", stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 870588},
		repro: oracle2.ReproHashResult{
			ReproHash:  liveHash,
			Entities:   172585,
			Statements: 870588,
			Qualifiers: 5681,
		},
	})

	rec := get(t, h, http.MethodGet, "/data-releases/cookbook")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /data-releases/cookbook status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	visible := stripDetailsText(t, body)

	assertNoBadgeXS(t, body)

	for _, want := range []string{
		"Canonical reprohash pin:",
		canonPin,
		liveHash,
		"differs from canonical reprohash pin",
	} {
		if !strings.Contains(visible, want) {
			t.Errorf("visible cookbook mismatch text missing %q", want)
		}
	}
	for _, forbid := range []string{
		"matches canonical reprohash pin",
		"(D3 baseline)",
		"baseline needs a dated re-baseline ruling",
	} {
		if strings.Contains(visible, forbid) {
			t.Errorf("visible cookbook mismatch text must not contain %q", forbid)
		}
	}
}

func TestCookbookCanonicalPinMissingOrMalformedIsNeutral(t *testing.T) {
	const liveHash = "b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332"
	cases := []struct {
		name    string
		pinPath func(t *testing.T) string
	}{
		{
			name: "missing_file",
			pinPath: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "does-not-exist")
			},
		},
		{
			name: "malformed_hash",
			pinPath: func(t *testing.T) string {
				return writeCanonPinFile(t, "NOT-A-VALID-HEX-HASH\n")
			},
		},
		{
			name: "uppercase_hex_rejected",
			pinPath: func(t *testing.T) string {
				return writeCanonPinFile(t, strings.ToUpper(liveHash)+"\n")
			},
		},
	}

	indexPath := writeIndex(t, fixtureIndex)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NOTTHOTT_CANON_REPROHASH_FILE", tc.pinPath(t))
			h := newReleasesRouter(t, indexPath, "", "", stubQuerier{
				meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 870588},
				repro: oracle2.ReproHashResult{
					ReproHash:  liveHash,
					Entities:   172585,
					Statements: 870588,
					Qualifiers: 5681,
				},
			})
			rec := get(t, h, http.MethodGet, "/data-releases/cookbook")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /data-releases/cookbook status = %d, want 200", rec.Code)
			}
			body := rec.Body.String()
			visible := stripDetailsText(t, body)

			assertNoBadgeXS(t, body)

			if !strings.Contains(visible, "Canonical pin unavailable for comparison") {
				t.Errorf("%s: missing neutral unavailable pin label", tc.name)
			}
			for _, forbid := range []string{
				"matches canonical reprohash pin",
				"differs from canonical reprohash pin",
				"baseline needs a dated re-baseline ruling",
				"(D3 baseline)",
				RecordedBaselineReproHash,
			} {
				if strings.Contains(visible, forbid) {
					t.Errorf("%s: visible text must not contain %q", tc.name, forbid)
				}
			}
		})
	}
}

func TestCookbookHistoricalD3HashIsNotTreatedAsCurrentPin(t *testing.T) {
	const canonPin = "b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332"
	pinPath := writeCanonPinFile(t, canonPin+"\n")
	t.Setenv("NOTTHOTT_CANON_REPROHASH_FILE", pinPath)

	indexPath := writeIndex(t, fixtureIndex)
	h := newReleasesRouter(t, indexPath, "", "", stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 713466},
		repro: oracle2.ReproHashResult{
			ReproHash:  RecordedBaselineReproHash,
			Entities:   171192,
			Statements: 713466,
			Qualifiers: 5560,
		},
	})
	rec := get(t, h, http.MethodGet, "/data-releases/cookbook")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /data-releases/cookbook status = %d, want 200", rec.Code)
	}
	visible := stripDetailsText(t, rec.Body.String())
	if !strings.Contains(visible, "differs from canonical reprohash pin") {
		t.Errorf("live hash equal to superseded D3 hash must report mismatch against newer canonical pin")
	}
	if strings.Contains(visible, "matches canonical reprohash pin") {
		t.Errorf("live hash equal to superseded D3 hash must not match newer canonical pin")
	}
}
