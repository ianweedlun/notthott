package records_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

// qa91VersionTypeQuerier serves two synthetic quest records whose leading field
// layer build (1.60.1.71346) differs from the site statement build
// (1.60.1.71619, stubQuerier.QueryBuildMeta) and whose type id exercises the
// client QuestInfo mapping (1 = Elite) and the honest unknown branch (0).
type qa91VersionTypeQuerier struct{ stubQuerier }

func (qa91VersionTypeQuerier) QueryEntityExists(ctx context.Context, kind, entityID string) (bool, error) {
	if kind == "quest" {
		return entityID == "176" || entityID == "62", nil
	}
	return stubQuerier{}.QueryEntityExists(ctx, kind, entityID)
}

func (qa91VersionTypeQuerier) QueryFieldProvenance(ctx context.Context, kind, entityID string) ([]oracle2.FieldRow, error) {
	if kind != "quest" {
		return stubQuerier{}.QueryFieldProvenance(ctx, kind, entityID)
	}
	typeVal := "1"
	if entityID == "62" {
		typeVal = "0"
	}
	return []oracle2.FieldRow{
		{Kind: "quest", EntityID: entityID, Property: "title", ValueJSON: `"Synthetic Quest"`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.71346", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "level", ValueJSON: `"11"`, Rank: "normal", Layer: "world:eglink", Source: "world:eglink", TargetBuild: "1.60.1.71542", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "min_level", ValueJSON: `"5"`, Rank: "normal", Layer: "world:polestar", Source: "world:polestar", TargetBuild: "1.60.1.71346", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "side", ValueJSON: `"1"`, Rank: "normal", Layer: "world:polestar", Source: "world:polestar", TargetBuild: "1.60.1.71346", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "type", ValueJSON: typeVal, Rank: "normal", Layer: "world:polestar", Source: "world:polestar", TargetBuild: "1.60.1.71346", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "zone_name", ValueJSON: `"Synthetic Zone"`, Rank: "normal", Layer: "client", Source: "client:AreaTable", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}, nil
}

func qa91Router() http.Handler {
	base := platform.NewRouter(nil, records.Routes())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := records.WithQuerier(r.Context(), qa91VersionTypeQuerier{})
		base.ServeHTTP(w, r.WithContext(ctx))
	})
}

func qa91Get(t *testing.T, router http.Handler, path string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
	}
	return rec.Body.String()
}

func TestQA91RecordHeroLabelsLayerAndSiteBuildChip(t *testing.T) {
	router := qa91Router()
	for _, path := range []string{"/quests/176", "/quests/62"} {
		body := qa91Get(t, router, path)
		doc := semtest.ParseHTML(t, body)

		chip := doc.Find("[data-version-chip]")
		if chip.Length() != 1 {
			t.Fatalf("%s data-version-chip count = %d, want 1", path, chip.Length())
		}
		chipText := strings.Join(strings.Fields(chip.Text()), " ")
		for _, want := range []string{
			"Version:",
			"Build 1.60.1.71346",
		} {
			if !strings.Contains(chipText, want) {
				t.Errorf("%s hero version chip %q missing %q", path, chipText, want)
			}
		}
		if strings.Contains(strings.ToLower(chipText), "layer build") || strings.Contains(strings.ToLower(chipText), "site build") {
			t.Errorf("%s hero version chip %q still uses legacy provenance build labels", path, chipText)
		}
		if strings.Contains(chipText, "1.60.1.71619") {
			t.Errorf("%s hero version chip %q should show only the layer build", path, chipText)
		}

		metaDesc := strings.TrimSpace(doc.Find(`meta[name="description"]`).AttrOr("content", ""))
		ogDesc := strings.TrimSpace(doc.Find(`meta[property="og:description"]`).AttrOr("content", ""))
		if metaDesc == "" || metaDesc != ogDesc {
			t.Errorf("%s meta description %q != og:description %q", path, metaDesc, ogDesc)
		}
		if !strings.Contains(metaDesc, "Build 1.60.1.71346") {
			t.Errorf("%s meta description %q missing clean build suffix", path, metaDesc)
		}
		if strings.Contains(strings.ToLower(metaDesc), "layer build") || strings.Contains(strings.ToLower(metaDesc), "site build") {
			t.Errorf("%s meta description %q still uses legacy provenance build labels", path, metaDesc)
		}
		if strings.Contains(metaDesc, "1.60.1.71619") {
			t.Errorf("%s meta description %q should carry only the layer build", path, metaDesc)
		}
	}
}

func TestQA91QuestTypeRowHumanised(t *testing.T) {
	router := qa91Router()
	cases := map[string]string{
		"/quests/176": "Elite",
		"/quests/62":  "Type 0 (label not recorded)",
	}
	for path, want := range cases {
		body := qa91Get(t, router, path)
		doc := semtest.ParseHTML(t, body)
		row := doc.Find(`tr[data-field="type"]`)
		if row.Length() != 1 {
			t.Fatalf("%s tr[data-field=type] count = %d, want 1", path, row.Length())
		}
		got := strings.Join(strings.Fields(row.Find("td").First().Text()), " ")
		if got != want {
			t.Errorf("%s Type row = %q, want %q", path, got, want)
		}
	}
}
