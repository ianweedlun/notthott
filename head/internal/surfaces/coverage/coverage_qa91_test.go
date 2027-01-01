package coverage_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/coverage"
	"github.com/jackc/pgx/v5/pgxpool"
)

func writeReleaseIndexFixture(t *testing.T) string {
	t.Helper()
	doc := map[string]any{
		"schema_version": 1,
		"releases": []map[string]any{{
			"id":         "v2026.12.12",
			"created_at": "2026-12-29T03:30:00Z",
			"build": map[string]any{
				"product": "wowf",
				"version": "1.60.1.71619",
			},
			"layers":        []any{},
			"diff":          nil,
			"repin_trigger": "layer-reimport",
			"policy":        map[string]any{"diff_publish": "live_vs_era"},
		}},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "release-index.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNPCMediaIconRowReflectsShippedSliceA(t *testing.T) {
	dsn := os.Getenv("NPC_ICONS_TEST_PG_DSN")
	if strings.TrimSpace(dsn) == "" {
		t.Skip("NPC_ICONS_TEST_PG_DSN unset; skipping PG npc-icons coverage subtest")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open NPC_ICONS_TEST_PG_DSN pool: %v", err)
	}
	defer pool.Close()
	ctx := platform.WithPool(context.Background(), pool)
	build := func() coverage.Report {
		return coverage.BuildReportWithPool(ctx, mapTruthFacts(), pool)
	}
	isolateMapTestIcons(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "133016.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	coverage.SetIconsDir(dir)

	rep := build()
	c := rep.Matrix["npc"]["media_icon"]
	if c.Status != "ok" || c.Disposition != "" {
		t.Fatalf("npc.media_icon = status=%q disposition=%q, want ok with empty disposition; cell=%+v", c.Status, c.Disposition, c)
	}
	for _, want := range []string{"540", "34 portrait", "506 family", "/npcs list tiles", "/api/v1/npcs/{id}", "15,289", "hold no icon", "API icon_tier: none", "no placeholder tile rendered"} {
		if !strings.Contains(c.Evidence, want) {
			t.Errorf("npc.media_icon evidence missing %q: %s", want, c.Evidence)
		}
	}
	if strings.Contains(c.Evidence, "show an honest no-icon placeholder") {
		t.Errorf("npc.media_icon evidence still claims a placeholder tile that does not exist: %s", c.Evidence)
	}
	def := ""
	for _, kv := range rep.Definitions {
		if kv.Key == "Icon" {
			def = kv.Value
		}
	}
	for _, want := range []string{"540 of 15,817", "hold no icon and render no tile"} {
		if !strings.Contains(def, want) {
			t.Errorf("Media: icon definition missing %q: %s", want, def)
		}
	}
	if strings.Contains(def, "placeholder") || strings.Contains(def, "15,829") {
		t.Errorf("Media: icon definition overstates placeholder/denominator: %s", def)
	}
	for _, r := range rep.HeldRows {
		if r.Ref == "npc.media_icon" {
			t.Errorf("npc.media_icon must no longer be listed as held: %+v", r)
		}
	}

	// Without an icon sidecar the row degrades honestly to missing, never a
	// fake ok or a stale "planned slice D1-4" held label.
	empty := t.TempDir()
	coverage.SetIconsDir(empty)
	repMissing := build()
	cm := repMissing.Matrix["npc"]["media_icon"]
	if cm.Status != "missing" || cm.Disposition != "data_absent" {
		t.Errorf("npc.media_icon without sidecar = status=%q disposition=%q, want missing/data_absent", cm.Status, cm.Disposition)
	}
	if !strings.Contains(cm.Reason, "icons sidecar directory missing") {
		t.Errorf("npc.media_icon missing reason not honest: %q", cm.Reason)
	}
	if strings.Contains(cm.Reason+cm.Evidence, "planned slice D1-4") {
		t.Errorf("npc.media_icon still carries stale held wording: %+v", cm)
	}
}

func TestSpellMediaTooltipCellMatchesHeroCard(t *testing.T) {
	isolateMapTestIcons(t)
	rep := coverage.BuildReport(mapTruthFacts())
	c := rep.Matrix["spell"]["media_tooltip"]
	if c.Status != "ok" {
		t.Fatalf("spell.media_tooltip status = %q, want ok (record template now renders the spell hero card)", c.Status)
	}
	if !strings.Contains(c.Evidence, "tooltip-hero") {
		t.Errorf("spell.media_tooltip evidence = %q, want it to name the tooltip-hero card", c.Evidence)
	}
}

func TestCoverageHeaderSurfacesReleasePinNotOnlyStaleRowDate(t *testing.T) {
	isolateMapTestIcons(t)
	t.Setenv("NOTTHOTT_RELEASE_INDEX", writeReleaseIndexFixture(t))

	facts := mapTruthFacts()
	facts.RetrievedAt = "2026-12-23T15:33:02Z"
	rep := coverage.BuildReport(facts)
	if rep.ReleaseID != "v2026.12.12" || rep.ReleaseCreatedAt != "2026-12-29T03:30:00Z" {
		t.Fatalf("release fields = %q / %q, want v2026.12.12 / 2026-12-29T03:30:00Z", rep.ReleaseID, rep.ReleaseCreatedAt)
	}

	body, _ := serveCoverageHTML(t, plainFactsQuerier{facts: facts})
	for _, want := range []string{
		"release v2026.12.12 created 2026-12-29T03:30:00Z",
		"statement rows fetched 2026-12-23T15:33:02Z",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/coverage header missing %q", want)
		}
	}
	if strings.Contains(body, "retrieved 2026-12-23T15:33:02Z") {
		t.Errorf("/coverage header still prints the bare stale-looking 'retrieved 2026-12-23T15:33:02Z'")
	}

	jrep := rep.JSONReport()
	rel, ok := jrep["release"].(map[string]any)
	if !ok {
		t.Fatalf("JSONReport missing release block: %#v", jrep["release"])
	}
	if rel["id"] != "v2026.12.12" || rel["created_at"] != "2026-12-29T03:30:00Z" {
		t.Errorf("JSONReport release = %#v, want v2026.12.12 / 2026-12-29T03:30:00Z", rel)
	}
}

func TestJSONReportAgreesWithPageMatrix(t *testing.T) {
	isolateMapTestIcons(t)
	facts := mapTruthFacts()
	facts.RetrievedAt = "2026-12-23T15:33:02Z"
	rep := coverage.BuildReport(facts)
	body, _ := serveCoverageHTML(t, plainFactsQuerier{facts: facts})
	htmlStates := htmlCellStates(body)

	jrep := rep.JSONReport()
	matrix, ok := jrep["matrix"].(map[string]map[string]coverage.Cell)
	if !ok {
		t.Fatalf("JSONReport matrix type = %T", jrep["matrix"])
	}
	for _, kind := range []string{"item", "spell", "quest", "npc", "object", "zone", "dungeon", "item_set", "faction", "reputation"} {
		for _, surface := range []string{"nav", "search_api", "search_tab", "browse", "record", "record_api", "media_icon", "media_map", "media_model", "media_tooltip"} {
			ref := kind + "." + surface
			cell := matrix[kind][surface]
			got, ok := htmlStates[ref]
			if !ok {
				t.Errorf("page missing cell %s", ref)
				continue
			}
			if got[0] != cell.Status || got[1] != cell.Disposition {
				t.Errorf("%s page=(%s,%s) JSON=(%s,%s)", ref, got[0], got[1], cell.Status, cell.Disposition)
			}
		}
	}
}
