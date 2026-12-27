package releases

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// stubQuerier answers the two lookups the releases page needs without a PG pool.
type stubQuerier struct {
	meta     oracle2.BuildMeta
	repro    oracle2.ReproHashResult
	reproErr error
}

func (s stubQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return s.meta, nil
}

func (s stubQuerier) ComputeReproHash(context.Context) (oracle2.ReproHashResult, error) {
	if s.reproErr != nil {
		return oracle2.ReproHashResult{}, s.reproErr
	}
	return s.repro, nil
}

const fixtureIndex = `{
  "schema_version": 1,
  "releases": [
    {
      "id": "v2026.1.1",
      "created_at": "2026-12-20T00:00:00Z",
      "build": {
        "product": "wowf",
        "version": "1.60.1.71542",
        "build_key": "1111111111111111111111111111111111111111",
        "locale": "enUS",
        "hotfix": {"status": "missing", "dbcache_sha256": ""}
      },
      "layers": [
        {"artifact": "wowf-1.60.1.71542.sqlite", "layer": "client", "source_type": "cdn",
         "namespace": "wowf", "target_build": "1.60.1.71542",
         "retrieved_at": "2026-12-19T12:00:00Z",
         "sha256": "2222222222222222222222222222222222222222222222222222222222222222"}
      ],
      "diff": null,
      "repin_trigger": "other",
      "policy": {"diff_publish": "live_vs_era"}
    },
    {
      "id": "v2026.1.2",
      "created_at": "2026-12-24T00:00:00Z",
      "build": {
        "product": "wowf",
        "version": "1.60.1.71619",
        "build_key": "2544a6cbf19971cf97258bcc87b3285c",
        "locale": "enUS",
        "hotfix": {"status": "applied", "dbcache_sha256": "0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11"}
      },
      "layers": [
        {"artifact": "wowf-1.60.1.71619.sqlite", "layer": "client", "source_type": "cdn",
         "namespace": "wowf", "target_build": "1.60.1.71619",
         "retrieved_at": "2026-12-23T16:05:06Z",
         "sha256": "88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad"},
        {"artifact": "oracle-v1.3-2026-12-23.sqlite", "layer": "oracle", "source_type": "derived",
         "namespace": "oracle", "target_build": "1.60.1.71619",
         "retrieved_at": "2026-12-22T21:13:46Z",
         "sha256": "ba1ea638c9af66f5"}
      ],
      "diff": {
        "id": "diff-forever-1601-71619-vs-era-1159",
        "schema_version": "1",
        "live": {"product": "wowf", "version": "1.60.1.71619", "build_key": "2544a6cbf19971cf97258bcc87b3285c"},
        "era": {"product": "wow_classic_era", "version": "1.15.9.71313", "build_key": "e9ece7b81caa1e36953fda756d341de7"},
        "sha256": "7d53ae4b232cc9a618a70383c94dbceacb98bd481ee17495010a1942c38cb220",
        "policy": "live_vs_era"
      },
      "repin_trigger": "build-pin-change",
      "policy": {"diff_publish": "live_vs_era"}
    }
  ]
}`

func writeIndex(t *testing.T, doc string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "release-index.json")
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	return path
}

func newReleasesRouter(t *testing.T, indexPath, diffPath, policy string, q stubQuerier) http.Handler {
	t.Helper()
	t.Setenv("NOTTHOTT_RELEASE_INDEX", indexPath)
	t.Setenv("NOTTHOTT_DIFF_DB", diffPath)
	t.Setenv("NOTTHOTT_DIFF_POLICY", policy)
	t.Setenv("NOTTHOTT_ARTIFACT_DIR", t.TempDir())
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
		})
	}
	return platform.NewRouterWithPinger(nil, mw, Routes())
}

func get(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestDataReleasesIndexDetailCookbook(t *testing.T) {
	indexPath := writeIndex(t, fixtureIndex)
	const testCanonPin = "b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332"
	pinPath := filepath.Join(t.TempDir(), "canon-reprohash")
	if err := os.WriteFile(pinPath, []byte(testCanonPin+"\n"), 0o644); err != nil {
		t.Fatalf("write canon pin: %v", err)
	}
	t.Setenv("NOTTHOTT_CANON_REPROHASH_FILE", pinPath)
	// No diff artifact attached: the release block must stay honest, not fake a pin.
	h := newReleasesRouter(t, indexPath, "", "", stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		repro: oracle2.ReproHashResult{
			ReproHash:  testCanonPin,
			Entities:   105039,
			Statements: 573612,
			Qualifiers: 5560,
		},
	})

	rec := get(t, h, http.MethodGet, "/data-releases")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /data-releases status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"v2026.1.1", "v2026.1.2",
		"diff-forever-1601-71619-vs-era-1159",
		"2 layer pins", // current release pins its two layers
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index page missing %q", want)
		}
	}
	// Semantic (goquery) check: one row per release, with the pinned layer
	// count and the diff id rendered from the index.
	doc := semtest.ParseHTML(t, body)
	rows := 0
	doc.Find("tbody tr").Each(func(_ int, row *goquery.Selection) {
		text := row.Text()
		switch {
		case strings.Contains(text, "v2026.1.1"):
			rows++
			if !strings.Contains(text, "1 layer pins") {
				t.Errorf("v2026.1.1 row renders %q, want 1 layer pin", text)
			}
		case strings.Contains(text, "v2026.1.2"):
			rows++
			if !strings.Contains(text, "2 layer pins") {
				t.Errorf("v2026.1.2 row renders %q, want 2 layer pins", text)
			}
			if !strings.Contains(text, "diff-forever-1601-71619-vs-era-1159") {
				t.Errorf("current release row is missing its diff pin")
			}
		}
	})
	if rows != 2 {
		t.Errorf("index rendered %d release rows, want 2", rows)
	}
	// The unattached diff must not render as a verified match.
	if strings.Contains(body, "diff verified") {
		t.Errorf("index page claims a diff verification with no artifact attached")
	}

	rec = get(t, h, http.MethodGet, "/data-releases/v2026.1.2")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /data-releases/v2026.1.2 status = %d, want 200", rec.Code)
	}
	detail := rec.Body.String()
	for _, want := range []string{
		"wowf-1.60.1.71619.sqlite",
		"oracle-v1.3-2026-12-23.sqlite",
		"2544a6cbf19971cf97258bcc87b3285c",
		"7d53ae4b232cc9a618a70383c94dbceacb98bd481ee17495010a1942c38cb220",
		"0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11",
	} {
		if !strings.Contains(detail, want) {
			t.Errorf("detail page missing %q", want)
		}
	}
	// Every pinned layer is a row on the detail page (semantic, not substring).
	ddoc := semtest.ParseHTML(t, detail)
	layerRows := 0
	ddoc.Find("tbody tr").Each(func(_ int, row *goquery.Selection) {
		text := row.Text()
		if strings.Contains(text, "wowf-1.60.1.71619.sqlite") || strings.Contains(text, "oracle-v1.3-2026-12-23.sqlite") {
			layerRows++
		}
	})
	if layerRows != 2 {
		t.Errorf("detail page rendered %d layer rows, want 2", layerRows)
	}

	// Older release still renders, marked not current.
	rec = get(t, h, http.MethodGet, "/data-releases/v2026.1.1")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /data-releases/v2026.1.1 status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "current") && !strings.Contains(rec.Body.String(), "not current") {
		// presence of the word alone is not a failure; the older page must not
		// claim to be the current release when the index says otherwise.
		if strings.Contains(rec.Body.String(), "This is the current data release") {
			t.Errorf("older release page claims to be current")
		}
	}

	// Unknown id is a real 404, not a fallback page.
	rec = get(t, h, http.MethodGet, "/data-releases/v2026.9.9")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /data-releases/v2026.9.9 status = %d, want 404", rec.Code)
	}

	// Cookbook: pinned recipes + live repro verification against the canonical pin.
	rec = get(t, h, http.MethodGet, "/data-releases/cookbook")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /data-releases/cookbook status = %d, want 200", rec.Code)
	}
	cook := rec.Body.String()
	for _, want := range []string{
		"Verify reproducibility",
		"Record a data release",
		"Canonical reprohash pin:",
		testCanonPin,
		"matches canonical reprohash pin",
		"v2026.1.2",
	} {
		if !strings.Contains(cook, want) {
			t.Errorf("cookbook missing %q", want)
		}
	}
	if counts := semtest.MeasureHTML(cook); counts.Reading > 800 {
		t.Errorf("cookbook reading %d exceeds the 800-word house cap", counts.Reading)
	}
}

func TestDataReleasesUnattachedAndMalformed(t *testing.T) {
	// Unattached index: explicit 503, never an empty table that looks complete.
	h := newReleasesRouter(t, "", "", "", stubQuerier{})
	rec := get(t, h, http.MethodGet, "/data-releases")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("unattached index /data-releases status = %d, want 503", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "No release metadata is attached") {
		t.Errorf("unattached index page lacks the honest 503 message")
	}
	rec = get(t, h, http.MethodGet, "/data-releases/v2026.1.2")
	if rec.Code != http.StatusNotFound {
		t.Errorf("unattached index detail status = %d, want 404", rec.Code)
	}

	// Malformed index: 503, no partial index served.
	bad := filepath.Join(t.TempDir(), "bad-index.json")
	if err := os.WriteFile(bad, []byte(`{"releases": [`), 0o644); err != nil {
		t.Fatal(err)
	}
	h = newReleasesRouter(t, bad, "", "", stubQuerier{})
	rec = get(t, h, http.MethodGet, "/data-releases")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("malformed index /data-releases status = %d, want 503", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "unreadable or malformed") {
		t.Errorf("malformed index page lacks the honest error")
	}

	// Index that parses but violates a rule (unknown repin trigger) is refused.
	badRule := strings.Replace(fixtureIndex, `"repin_trigger": "build-pin-change"`, `"repin_trigger": "nope"`, 1)
	h = newReleasesRouter(t, writeIndex(t, badRule), "", "", stubQuerier{})
	rec = get(t, h, http.MethodGet, "/data-releases")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("rule-violating index /data-releases status = %d, want 503", rec.Code)
	}
}

func TestCookbookWithoutReproVerificationIsHonest(t *testing.T) {
	indexPath := writeIndex(t, fixtureIndex)
	const testCanonPin = "b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332"
	pinPath := filepath.Join(t.TempDir(), "canon-reprohash")
	if err := os.WriteFile(pinPath, []byte(testCanonPin+"\n"), 0o644); err != nil {
		t.Fatalf("write canon pin: %v", err)
	}
	t.Setenv("NOTTHOTT_CANON_REPROHASH_FILE", pinPath)
	h := newReleasesRouter(t, indexPath, "", "", stubQuerier{
		meta:     oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		reproErr: context.DeadlineExceeded,
	})
	rec := get(t, h, http.MethodGet, "/data-releases/cookbook")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /data-releases/cookbook status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	// Without a reproducible hash the page must say the live hash is
	// unavailable and must not present the canonical pin as a match.
	if !strings.Contains(body, "Live reprohash: unavailable") {
		t.Errorf("cookbook does not report the live reprohash as unavailable when verification failed")
	}
	if strings.Contains(body, "matches canonical reprohash pin") || strings.Contains(body, "reprohash match") {
		t.Errorf("cookbook claims a reprohash match when verification failed")
	}
	if strings.Contains(body, "Live reprohash: "+testCanonPin) || strings.Contains(body, "Live reprohash: "+RecordedBaselineReproHash) {
		t.Errorf("cookbook presents a pinned hash as the live hash without verification")
	}
}
