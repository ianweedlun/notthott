package apiv1

// Ported port of toolkit/tests/test_notthott.py::TestOpenAPIContractContractTests
// (16 tests) and TestOpenAPIContractAskRouteTests (12 tests) and
// TestOpenAPIContractDiffReleaseTests (5 tests): 33 tests, every assertion
// ported 1:1 against the Go /api/v1 head on a fixture export.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

func TestContractSurfaceIsExactlyTheImplementedPaths(t *testing.T) {
	spec := loadSpecDoc()
	openAPIPaths := make([]string, 0, len(spec["paths"].(map[string]any)))
	for p := range spec["paths"].(map[string]any) {
		openAPIPaths = append(openAPIPaths, p)
	}
	// baselinePaths is an immutable non-removal subset: never add new routes to
	// it. New /api/v1 endpoints are enforced by the exact OpenAPI<->server
	// route bijection instead. Four documented non-/api/v1 companion paths
	// (/zones/{zoneId}, /embed, /embed/tooltips.js, /model-files/{name}) are
	// served by other surface packages and stay pinned by baselinePaths.
	baselinePaths := []string{
		"/api/v1/compare",
		"/api/v1/items/compare",
		"/api/v1/items/{itemId}",
		"/api/v1/spells/{spellId}",
		"/api/v1/quests/{questId}",
		"/api/v1/npcs/{npcId}",
		"/api/v1/objects/{objectId}",
		"/zones/{zoneId}",
		"/api/v1/dungeons/{mapId}",
		"/api/v1/item-sets/{itemSetId}",
		"/api/v1/quests",
		"/api/v1/items",
		"/api/v1/search",
		"/api/v1/ask",
		"/api/v1/vendors",
		"/api/v1/vendors/{npcId}",
		"/api/v1/trainers",
		"/api/v1/trainers/in_place",
		"/api/v1/trainers/{npcId}",
		"/api/v1/reputation",
		"/api/v1/zones/{zoneId}",
		"/api/v1/factions/{factionId}",
		"/api/v1/factions/{factionId}/quests",
		"/api/v1/coverage",
		"/api/v1/manifest",
		"/api/v1/openapi.json",
		"/embed/tooltips.js",
		"/embed",
		"/model-files/{name}",
		"/api/v1/diff",
		"/api/v1/diff/{kind}",
		"/api/v1/data-releases",
		"/api/v1/data-releases/{releaseId}",
		"/api/v1/travel/flights",
		"/api/v1/mounts",
		"/api/v1/titles",
		"/api/v1/pet-families",
	}
	// Routes() is the real server route table registered under /api/v1 by
	// platform.NewRouter (cmd/notthott/main.go); no /api/v1 routes are excluded.
	serverPaths := serverAPIRoutePatterns(Routes())
	missingBaseline, openAPIOnly, serverOnly := diffPathSurface(baselinePaths, openAPIPaths, serverPaths)
	if len(missingBaseline) > 0 {
		t.Errorf("baseline OpenAPI paths missing (missingBaseline): %v", missingBaseline)
	}
	if len(openAPIOnly) > 0 || len(serverOnly) > 0 {
		t.Errorf("/api/v1 OpenAPI<->server route bijection failed: openAPIOnly: %v, serverOnly: %v", openAPIOnly, serverOnly)
	}
	t.Logf("path surface: baselinePaths=%d openAPIPaths=%d implementedAPIRoutes=%d openAPIOnly=%v serverOnly=%v",
		len(baselinePaths), len(openAPIPaths), len(serverPaths), openAPIOnly, serverOnly)
}

func TestContractErrorCodesAreDocumented(t *testing.T) {
	spec := loadSpecDoc()
	paths := spec["paths"].(map[string]any)

	mustCodes := func(path string, want ...string) {
		t.Helper()
		item := paths[path].(map[string]any)
		get := item["get"].(map[string]any)
		codes := map[string]bool{}
		for c := range get["responses"].(map[string]any) {
			codes[c] = true
		}
		for _, w := range want {
			if !codes[w] {
				t.Errorf("%s GET missing %s in responses (%v)", path, w, codes)
			}
		}
	}
	mustCodes("/api/v1/items/{itemId}", "200", "400", "404")
	mustCodes("/api/v1/spells/{spellId}", "200", "400", "404")
	mustCodes("/api/v1/search", "200", "400")
	mustCodes("/api/v1/manifest", "200")
	mustCodes("/api/v1/ask", "200", "400")
	mustCodes("/api/v1/diff", "200", "503")
	mustCodes("/api/v1/data-releases", "200", "503")

	// Enums / required shapes documented in the contract.
	hit := schemaFor("SearchHit").(map[string]any)
	hitProps := hit["properties"].(map[string]any)
	if _, ok := hitProps["kind"]; !ok {
		t.Error("SearchHit.kind not documented")
	}
	if _, ok := hitProps["id"]; !ok {
		t.Error("SearchHit.id not documented")
	}
	if _, ok := hitProps["name"]; !ok {
		t.Error("SearchHit.name not documented")
	}
	if _, ok := hitProps["path"]; !ok {
		t.Error("SearchHit.path not documented")
	}
	if _, ok := hitProps["quality_id"]; !ok {
		t.Error("SearchHit.quality_id not documented")
	}
	if _, ok := hitProps["icon_id"]; !ok {
		t.Error("SearchHit.icon_id not documented")
	}
	zoneProps := schemaProperties("ZoneRecord")
	if _, ok := zoneProps["level_range"]; !ok {
		t.Error("ZoneRecord.level_range not documented")
	}
	fieldsSchema, ok := zoneProps["fields"].(map[string]any)
	if !ok {
		t.Fatal("ZoneRecord.fields not documented")
	}
	if _, ok := fieldsSchema["type"]; !ok {
		t.Error("ZoneRecord.fields.type not documented")
	}
}

func TestContractZoneNameFieldsDocumented(t *testing.T) {
	// Zone identity lives inside the record's `fields` object in the authored
	// contract; the Python contract asserts the same document entries.
	for _, schemaName := range []string{"QuestRecord", "NpcRecord", "ObjectRecord"} {
		props := schemaProperties(schemaName)
		fields, ok := props["fields"].(map[string]any)
		if !ok {
			t.Errorf("%s.fields not documented", schemaName)
			continue
		}
		fprops := fields["properties"].(map[string]any)
		zone, ok := fprops["zone_name"].(map[string]any)
		if !ok {
			t.Errorf("%s.fields.zone_name not documented", schemaName)
			continue
		}
		// The authored contract types zone_name as string|null; the
		// AreaTable/QuestSort provenance lives in the record fields.
		typ := zone["type"].([]any)
		if !containsString(stringList(typ), "string") || !containsString(stringList(typ), "null") {
			t.Errorf("%s.fields.zone_name type = %v, want [string null]", schemaName, typ)
		}
	}
	if _, ok := schemaProperties("ZoneRecord")["level_range"]; !ok {
		t.Error("ZoneRecord.level_range not documented")
	}
}

func TestContractSearchParametersAreCapped(t *testing.T) {
	spec := loadSpecDoc()
	op := spec["paths"].(map[string]any)["/api/v1/search"].(map[string]any)["get"].(map[string]any)
	params := op["parameters"].([]any)
	q, limit := false, false
	for _, p := range params {
		pm := p.(map[string]any)
		name, _ := pm["name"].(string)
		schemaNode := pm["schema"].(map[string]any)
		switch name {
		case "q":
			q = true
			if schemaNode["minLength"].(float64) != 1 {
				t.Error("q minLength != 1")
			}
		case "limit":
			limit = true
			if schemaNode["maximum"].(float64) != 20 || schemaNode["minimum"].(float64) != 1 {
				t.Errorf("limit bounds = %v/%v, want 1/20", schemaNode["minimum"], schemaNode["maximum"])
			}
		}
	}
	if !q || !limit {
		t.Error("Search parameters missing q/limit")
	}
}

func TestContractItemAndSpellSchemasMatchResponses(t *testing.T) {
	store := newFixtureStore()

	code, body, _ := doRouter(t, store, Config{}, "/api/v1/items/25")
	requireStatus(t, code, 200, "/items/25")
	validateSchema(t, body, "ItemRecord")
	requireString(t, body, "kind", "item")
	requireString(t, body, "availability", "available")

	code, body, _ = doRouter(t, store, Config{}, "/api/v1/spells/1")
	requireStatus(t, code, 200, "/spells/1")
	validateSchema(t, body, "SpellRecord")
	requireString(t, body, "availability", "available")

	// Spell 3 has no text rows: partial, not empty-guess.
	code, body, _ = doRouter(t, store, Config{}, "/api/v1/spells/3")
	requireStatus(t, code, 200, "/spells/3")
	validateSchema(t, body, "SpellRecord")
	requireString(t, body, "availability", "partial")
	gaps := body["gaps"].([]any)
	joined := strings.Join(gapsToStrings(gaps), ",")
	if !strings.Contains(joined, "spell_text_missing") {
		t.Errorf("/spells/3 gaps = %v, want spell_text_missing", gaps)
	}
}

func TestContractRecordJSONEndpointsQuestsNpcsObjects(t *testing.T) {
	store := newFixtureStore()
	cases := []struct{ path, kind string }{
		{"/api/v1/quests/1", "quest"},
		{"/api/v1/npcs/1", "npc"},
		{"/api/v1/objects/1", "object"},
	}
	for _, tc := range cases {
		code, body, _ := doRouter(t, store, Config{}, tc.path)
		requireStatus(t, code, 200, tc.path)
		requireString(t, body, "kind", tc.kind)
		requireString(t, body, "availability", "available")
		if _, ok := body["fields"].(map[string]any); !ok {
			t.Errorf("%s: fields not an object", tc.path)
		}
	}
}

func gapsToStrings(gaps []any) []string {
	out := make([]string, 0, len(gaps))
	for _, g := range gaps {
		if s, ok := g.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func TestContractNotFoundIs404WithExplicitRecord(t *testing.T) {
	store := newFixtureStore()

	code, body, _ := doRouter(t, store, Config{}, "/api/v1/items/999")
	requireStatus(t, code, 404, "/items/999")
	validateSchema(t, body, "ItemRecord")
	requireString(t, body, "availability", "not_available")
	requireString(t, body, "kind", "item")
	if got := strings.Join(gapsToStrings(body["gaps"].([]any)), ","); !strings.Contains(got, "item_not_found") {
		t.Errorf("/items/999 gaps = %v, want item_not_found", body["gaps"])
	}

	code, body, _ = doRouter(t, store, Config{}, "/api/v1/spells/999")
	requireStatus(t, code, 404, "/spells/999")
	validateSchema(t, body, "SpellRecord")
	requireString(t, body, "availability", "not_available")
	requireString(t, body, "kind", "spell")
	if got := strings.Join(gapsToStrings(body["gaps"].([]any)), ","); !strings.Contains(got, "spell_not_found") {
		t.Errorf("/spells/999 gaps = %v, want spell_not_found", body["gaps"])
	}
}

func TestContractSearchContractAndCap(t *testing.T) {
	store := newFixtureStore()

	code, body, _ := doRouter(t, store, Config{}, "/api/v1/search?q=Worn")
	requireStatus(t, code, 200, "/search?q=Worn")
	validateSchema(t, body, "SearchResult")
	count := int(body["count"].(float64))
	if count > 20 {
		t.Errorf("count %d exceeds 20", count)
	}
	results := body["results"].([]any)
	if len(results) == 0 {
		t.Fatal("Worn search returned no results")
	}
	row := results[0].(map[string]any)
	wantKeys := []string{"kind", "id", "name", "path", "quality_id", "icon_id"}
	if len(row) != len(wantKeys) {
		t.Errorf("result keys = %v, want exactly %v", keysOf(row), wantKeys)
	}
	for _, k := range wantKeys {
		if _, ok := row[k]; !ok {
			t.Errorf("result missing %q", k)
		}
	}
	requireString(t, row, "kind", "item")
	requireString(t, row, "name", "Worn Shortsword")
	requireString(t, row, "path", "/items/25")
	if got := int(row["quality_id"].(float64)); got != 1 {
		t.Errorf("quality_id = %d, want 1", got)
	}
	if got := int64(row["icon_id"].(float64)); got != 135274 {
		t.Errorf("icon_id = %d, want 135274", got)
	}

	// Invalid inputs: 400 with a machine-readable error.
	for _, path := range []string{
		"/api/v1/search",
		"/api/v1/search?q=",
		"/api/v1/search?q=Worn&limit=0",
		"/api/v1/search?q=Worn&limit=21",
		"/api/v1/search?q=Worn&limit=abc",
	} {
		code, body, _ := doRouter(t, store, Config{}, path)
		requireStatus(t, code, 400, path)
		if _, ok := body["error"].(string); !ok {
			t.Errorf("%s: missing error string: %v", path, body)
		}
	}
}

func TestContractSearchHitDeclaresQualityAndIcon(t *testing.T) {
	schema := schemaFor("SearchHit").(map[string]any)
	required := stringList(schema["required"])
	for _, k := range []string{"kind", "id", "name", "path", "quality_id", "icon_id"} {
		if !containsString(required, k) {
			t.Errorf("SearchHit missing required %q", k)
		}
	}
	props := schema["properties"].(map[string]any)
	kind, ok := props["kind"].(map[string]any)
	if !ok {
		t.Fatal("SearchHit.kind not an object schema")
	}
	kindEnum := stringList(kind["enum"])
	for _, k := range []string{"item", "spell", "quest", "npc", "object", "zone", "faction", "reputation", "item_set", "dungeon"} {
		if !containsString(kindEnum, k) {
			t.Errorf("SearchHit.kind enum missing %q: %v", k, kindEnum)
		}
	}
	for _, k := range []string{"quality_id", "icon_id"} {
		typ, ok := props[k].(map[string]any)["type"].([]any)
		if !ok {
			t.Errorf("SearchHit.%s type not a union", k)
			continue
		}
		if !containsString(stringList(typ), "null") {
			t.Errorf("SearchHit.%s must allow null", k)
		}
	}
}

func TestContractSearchReportsUncappedTotalAndCapped(t *testing.T) {
	store := newFixtureStore()

	code, body, _ := doRouter(t, store, Config{}, "/api/v1/search?q=Test&limit=1")
	requireStatus(t, code, 200, "/search?q=Test&limit=1")
	validateSchema(t, body, "SearchResult")
	if int(body["count"].(float64)) != 1 {
		t.Errorf("count = %v, want 1", body["count"])
	}
	if got := int64(body["total"].(float64)); got != 2 {
		t.Errorf("total = %v, want 2 (uncapped)", body["total"])
	}
	if capped, _ := body["capped"].(bool); !capped {
		t.Error("capped = false, want true")
	}

	code, body, _ = doRouter(t, store, Config{}, "/api/v1/search?q=Worn")
	requireStatus(t, code, 200, "/search?q=Worn")
	if int(body["count"].(float64)) != 1 {
		t.Errorf("count = %v, want 1", body["count"])
	}
	if got := int64(body["total"].(float64)); got != 1 {
		t.Errorf("total = %v, want 1", body["total"])
	}
	if capped, _ := body["capped"].(bool); capped {
		t.Error("capped = true, want false")
	}
}

func TestContractSearchResultDeclaresTotalAndCapped(t *testing.T) {
	schema := schemaFor("SearchResult").(map[string]any)
	required := stringList(schema["required"])
	for _, k := range []string{"query", "limit", "count", "total", "capped", "results"} {
		if !containsString(required, k) {
			t.Errorf("SearchResult missing required %q", k)
		}
	}
	props := schema["properties"].(map[string]any)
	total := props["total"].(map[string]any)
	if fmt.Sprint(total["type"]) != "integer" {
		t.Errorf("SearchResult.total type = %v, want integer", total["type"])
	}
	capped := props["capped"].(map[string]any)
	if fmt.Sprint(capped["type"]) != "boolean" {
		t.Errorf("SearchResult.capped type = %v, want boolean", capped["type"])
	}
}

func TestContractSearchQualityIsNullWithoutSparseRow(t *testing.T) {
	store := newFixtureStore()

	code, body, _ := doRouter(t, store, Config{}, "/api/v1/search?q=17")
	requireStatus(t, code, 200, "/search?q=17")
	results := body["results"].([]any)
	found := false
	for _, raw := range results {
		row := raw.(map[string]any)
		idVal, ok := row["id"].(float64)
		if row["kind"] == "item" && ok && idVal == 17 {
			found = true
			if row["quality_id"] != nil {
				t.Errorf("item 17 quality_id = %v, want null", row["quality_id"])
			}
			if row["icon_id"] != nil {
				t.Errorf("item 17 icon_id = %v, want null", row["icon_id"])
			}
		}
	}
	if !found {
		t.Errorf("search q=17 did not return item 17: %v", body["results"])
	}
}

func TestContractManifestContract(t *testing.T) {
	store := newFixtureStore()

	code, body, _ := doRouter(t, store, Config{}, "/api/v1/manifest")
	requireStatus(t, code, 200, "/manifest")
	validateSchema(t, body, "Manifest")
	if got := body["build"].(map[string]any)["version"]; got != "1.60.1.71542" {
		t.Errorf("build.version = %v, want 1.60.1.71542", got)
	}
	if body["schema_version"] != float64(1) {
		t.Errorf("schema_version = %v, want 1", body["schema_version"])
	}
	codeBlock := body["code"].(map[string]any)
	sha, _ := codeBlock["sha"].(string)
	short, _ := codeBlock["short"].(string)
	source, _ := codeBlock["source"].(string)
	for _, k := range []string{"sha", "short", "source"} {
		if _, ok := codeBlock[k]; !ok {
			t.Errorf("manifest.code missing %q", k)
		}
	}
	if short != sha[:7] {
		t.Errorf("code.short %q != sha[:7] %q", short, sha[:7])
	}
	if source != "env" && source != "git" && source != "unknown" {
		t.Errorf("code.source = %q, want env/git/unknown", source)
	}
	// The Python fixture has no code env; the served build still reports the
	// repo HEAD with source "git" (or the test's env override if set).
}

func TestContractManifestDeclaresCodeBlock(t *testing.T) {
	manifest := schemaFor("Manifest").(map[string]any)
	props := manifest["properties"].(map[string]any)
	code, ok := props["code"].(map[string]any)
	if !ok {
		t.Fatal("Manifest.code not documented")
	}
	required := stringList(code["required"])
	for _, k := range []string{"sha", "short", "source"} {
		if !containsString(required, k) {
			t.Errorf("Manifest.code missing required %q", k)
		}
	}
	sourceSchema := code["properties"].(map[string]any)["source"].(map[string]any)
	if got := stringList(sourceSchema["enum"]); !containsString(got, "env") || !containsString(got, "git") || !containsString(got, "unknown") {
		t.Errorf("Manifest.code.source enum = %v", got)
	}
}

func TestContractInvalidIDIs400(t *testing.T) {
	store := newFixtureStore()
	for _, path := range []string{"/api/v1/items/notanint", "/api/v1/spells/0", "/api/v1/items/-1"} {
		code, body, _ := doRouter(t, store, Config{}, path)
		requireStatus(t, code, 400, path)
		if err, ok := body["error"].(string); !ok || err != "invalid_id" {
			t.Errorf("%s: error = %v, want invalid_id", path, body["error"])
		}
	}
}

func TestContract503WhenDBUnavailable(t *testing.T) {
	// No store in context: every DB-backed path reports 503, not 500/404.
	for _, path := range []string{
		"/api/v1/items/25",
		"/api/v1/spells/1",
		"/api/v1/search?q=Worn",
		"/api/v1/manifest",
	} {
		code, body, _ := doRequest(t, newTestRouter(nil, Config{}), nil, Config{}, http.MethodGet, path)
		requireStatus(t, code, 503, path)
		if err, ok := body["error"].(string); !ok || err != "unavailable" {
			t.Errorf("%s: error = %v, want unavailable", path, body["error"])
		}
	}
}

func TestContract429WithLowLimit(t *testing.T) {
	store := newFixtureStore()
	cfg := Config{Limiter: NewRateLimiter(), SearchRateLimit: 1}

	code, _, _ := doRequest(t, newTestRouter(store, cfg), store, cfg, http.MethodGet, "/api/v1/search?q=Worn")
	requireStatus(t, code, 200, "first search")

	code, body, header := doRequest(t, newTestRouter(store, cfg), store, cfg, http.MethodGet, "/api/v1/search?q=Worn")
	requireStatus(t, code, 429, "second search")
	if err, _ := body["error"].(string); err != "rate_limited" {
		t.Errorf("second search error = %v, want rate_limited", body["error"])
	}
	if header.Get("Retry-After") == "" {
		t.Error("429 missing Retry-After header")
	}
}

// ---------- Ask route (12) ----------

func TestAskContractItemFact(t *testing.T) {
	store := newFixtureStore()
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?q=What is the item level of Worn Shortsword?")
	requireStatus(t, code, 200, "/ask")
	bb, _ := json.Marshal(body)
	t.Logf("BODY %s", bb)
	validateSchema(t, body, "AskResult")
	requireString(t, body, "status", "answered")
	requireString(t, body, "intent", "item.fact")
	requireString(t, body, "main", "Item level 2")
	if !strings.Contains(body["body"].(string), "Worn Shortsword") {
		t.Errorf("body = %v, want Worn Shortsword", body["body"])
	}
	if body["session_mode"] != "stateless" {
		t.Errorf("session_mode = %v, want stateless", body["session_mode"])
	}
	buildVal, ok := body["build"].(map[string]any)
	if !ok {
		t.Fatalf("build = %T %v (keys %v)", body["build"], body["build"], keysOfAny(body))
	}
	build := buildVal
	if build["version"] != "1.60.1.71542" {
		t.Errorf("build.version = %v", build["version"])
	}
	trace := body["trace"].([]any)
	for _, step := range trace {
		switch sm := step.(type) {
		case string:
			if sm == "" {
				t.Error("trace step is empty")
			}
		case map[string]any:
			for _, k := range []string{"tool", "status", "detail"} {
				if _, ok := sm[k]; !ok {
					t.Errorf("trace step missing %q: %v", k, sm)
				}
			}
		default:
			t.Errorf("trace step has unexpected type %T: %v", step, step)
		}
	}
}

func TestAskContractCompare(t *testing.T) {
	store := newFixtureStore()
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?q=Compare item 18 and item 25.")
	requireStatus(t, code, 200, "/ask")
	validateSchema(t, body, "AskResult")
	requireString(t, body, "status", "answered")
	requireString(t, body, "intent", "compare.items")
	if !strings.HasPrefix(body["main"].(string), "Compare") {
		t.Errorf("main = %v, want Compare", body["main"])
	}
	if !strings.Contains(body["body"].(string), "Test Sword") {
		t.Errorf("body = %v, want Test Sword", body["body"])
	}
	trace := body["trace"].([]any)
	if len(trace) == 0 {
		t.Error("compare trace empty")
	}
}

func TestAskContractSpellCompare(t *testing.T) {
	store := newFixtureStore()
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?q=Compare spell 2 and spell 1.")
	requireStatus(t, code, 200, "/ask")
	validateSchema(t, body, "AskResult")
	requireString(t, body, "status", "answered")
	requireString(t, body, "intent", "compare.spells")
	if !strings.HasPrefix(body["main"].(string), "Compare") {
		t.Errorf("main = %v, want Compare", body["main"])
	}
	if body["rank"] != nil {
		t.Errorf("spell compare rank = %v, want null", body["rank"])
	}
}

func TestAskContractRank(t *testing.T) {
	store := newFixtureStore()
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?q=Highest item level weapons.")
	requireStatus(t, code, 200, "/ask")
	validateSchema(t, body, "AskResult")
	requireString(t, body, "status", "answered")
	requireString(t, body, "intent", "rank.items")
	requireString(t, body, "main", "Top item level: Test Sword")
	rank := body["rank"].(map[string]any)
	if got := rank["metric"]; got != "item_level" {
		t.Errorf("rank.metric = %v, want item_level", got)
	}
	rows := rank["rows"].([]any)
	if len(rows) == 0 {
		t.Fatal("rank.rows empty")
	}
	first := rows[0].(map[string]any)
	if first["name"] != "Test Sword" {
		t.Errorf("rank row0 name = %v, want Test Sword", first["name"])
	}
	if got := int64(first["item_level"].(float64)); got != 5 {
		t.Errorf("rank row0 item_level = %v, want 5", first["item_level"])
	}
	if got := int64(rank["total_matching"].(float64)); got != 2 {
		t.Errorf("rank.total_matching = %v, want 2", rank["total_matching"])
	}
	if tied, _ := rank["tied_at_boundary"].(bool); tied {
		t.Error("rank.tied_at_boundary = true, want false")
	}
}

func TestAskNotFoundIs200WithExplicitStatus(t *testing.T) {
	store := newFixtureStore()
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?q=What is the item level of Flying Pig?")
	requireStatus(t, code, 200, "/ask")
	validateSchema(t, body, "AskResult")
	requireString(t, body, "status", "not_found")
	if !strings.Contains(body["main"].(string), "No match") {
		t.Errorf("main = %v, want 'No match'", body["main"])
	}
	if !strings.Contains(body["body"].(string), "Reported, not guessed") {
		t.Errorf("body = %v, want 'Reported, not guessed'", body["body"])
	}
	if len(body["suggestions"].([]any)) != 0 {
		t.Errorf("suggestions = %v, want []", body["suggestions"])
	}
}

func TestAskNotFoundSuggestionsAreLinkedRows(t *testing.T) {
	store := newFixtureStore()
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?q=how do I get Test Swords?")
	requireStatus(t, code, 200, "/ask")
	validateSchema(t, body, "AskResult")
	requireString(t, body, "status", "not_found")
	suggestions := body["suggestions"].([]any)
	if len(suggestions) != 1 {
		t.Fatalf("suggestions = %v, want exactly 1", suggestions)
	}
	s := suggestions[0].(map[string]any)
	if s["kind"] != "item" || s["id"] != float64(18) || s["name"] != "Test Sword" {
		t.Errorf("suggestion = %v, want item 18 Test Sword", s)
	}
	if !strings.Contains(body["body"].(string), "Did you mean") {
		t.Errorf("body = %v, want 'Did you mean'", body["body"])
	}
	if !strings.Contains(body["body"].(string), "Suggestions only") {
		t.Errorf("body = %v, want 'Suggestions only'", body["body"])
	}
}

func TestAskAmbiguousIs200(t *testing.T) {
	d := newFixtureData()
	d.withDeprecatedClone()
	store := &fixtureStore{d: d}
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?q=What is the item level of Worn Shortsword?")
	requireStatus(t, code, 200, "/ask")
	validateSchema(t, body, "AskResult")
	requireString(t, body, "status", "ambiguous")
	if !strings.Contains(body["main"].(string), "possible matches") {
		t.Errorf("main = %v, want 'possible matches'", body["main"])
	}
}

func TestAskAmbiguousCandidatesAreLinkedRows(t *testing.T) {
	d := newFixtureData()
	d.withDeprecatedClone()
	store := &fixtureStore{d: d}
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?q=What is the item level of Worn Shortsword?")
	requireStatus(t, code, 200, "/ask")
	validateSchema(t, body, "AskResult")

	cands := body["candidates"].([]any)
	if len(cands) != 2 {
		t.Fatalf("candidates = %v, want 2", cands)
	}
	ids := make([]float64, 0, 2)
	for _, raw := range cands {
		ids = append(ids, raw.(map[string]any)["id"].(float64))
	}
	if ids[0] != 25 || ids[1] != 26 {
		t.Errorf("candidate ids = %v, want [25 26]", ids)
	}
	first := cands[0].(map[string]any)
	if got := first["item_level"]; got != float64(2) {
		t.Errorf("candidate0 item_level = %v, want 2", got)
	}
	if got := first["quality_id"]; got != float64(1) {
		t.Errorf("candidate0 quality_id = %v, want 1", got)
	}
	if first["deprecated"] != false {
		t.Errorf("candidate0 deprecated = %v, want false", first["deprecated"])
	}
	second := cands[1].(map[string]any)
	secondDep, ok := second["deprecated"].(bool)
	if !ok || !secondDep {
		t.Errorf("candidate1 deprecated = %v, want true", second["deprecated"])
	}
	bodyText := body["body"].(string)
	for _, want := range []string{"item level 2", "quality common", "DEPRECATED"} {
		if !strings.Contains(bodyText, want) {
			t.Errorf("body missing %q: %v", want, bodyText)
		}
	}
}

func TestAskMultiFieldClaimInlinesSpellEffectValues(t *testing.T) {
	store := newFixtureStore()
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?q=Tell me about spell 2.")
	requireStatus(t, code, 200, "/ask")
	validateSchema(t, body, "AskResult")
	requireString(t, body, "status", "answered")
	if got, want := body["main"].(string), "Spark — Sub, Attack speed increased by 50%, Movement speed increased by 25%"; got != want {
		t.Errorf("main = %q, want %q", got, want)
	}
	if !strings.Contains(body["body"].(string), "Spark") {
		t.Errorf("body missing Spark: %v", body["body"])
	}
	trace := body["trace"].([]any)
	foundChip := false
	for _, raw := range trace {
		switch v := raw.(type) {
		case string:
			if strings.Contains(v, "description") {
				foundChip = true
			}
		case map[string]any:
			if chip, ok := v["detail"].(string); ok && strings.Contains(chip, "description") {
				foundChip = true
			}
		}
	}
	if !foundChip {
		t.Errorf("trace missing description chip: %v", trace)
	}
}

func TestAskClaimNamesUnresolvedPlaceholder(t *testing.T) {
	d := newFixtureData()
	d.withUnresolvedSpell()
	store := &fixtureStore{d: d}
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?q=What does spell 2 do?")
	requireStatus(t, code, 200, "/ask")
	validateSchema(t, body, "AskResult")
	main := body["main"].(string)
	// Superseded 2026-12-28 (orchestrator ruling on t_bf2e7438, AC1): raw $ formula
	// tokens no longer leak into main; display is token-free and the verbatim raw
	// template is preserved only in labelled trace provenance.
	if want := "Spark — Stuns for [duration]."; main != want {
		t.Errorf("main = %q, want exact token-free display %q", main, want)
	}
	if strings.Contains(main, "$") {
		t.Errorf("main = %q, must not contain raw $ formula tokens", main)
	}
	foundRawProvenance := false
	for _, raw := range body["trace"].([]any) {
		s := ""
		switch v := raw.(type) {
		case string:
			s = v
		case map[string]any:
			for _, k := range []string{"detail", "label", "text"} {
				if str, ok := v[k].(string); ok {
					s += " " + str
				}
			}
		}
		if strings.Contains(s, "raw template provenance") && strings.Contains(s, "Stuns for $d.") {
			foundRawProvenance = true
		}
	}
	if !foundRawProvenance {
		t.Errorf("trace missing labelled raw template provenance with verbatim \"Stuns for $d.\": %v", body["trace"])
	}
}

func TestAskMissingOrBlankQIs400(t *testing.T) {
	store := newFixtureStore()
	for _, path := range []string{"/api/v1/ask", "/api/v1/ask?q="} {
		code, body, _ := doRouter(t, store, Config{}, path)
		requireStatus(t, code, 400, path)
		if err, ok := body["error"].(string); !ok || err != "query_required" {
			t.Errorf("%s: error = %v, want query_required", path, body["error"])
		}
	}
	// Whitespace-only query: pre-encoded, so the helper must not re-encode it.
	code, body, _ := doRequest(t, newTestRouter(store, Config{}), store, Config{}, http.MethodGet, "/api/v1/ask?q=%20%20")
	requireStatus(t, code, 400, "/api/v1/ask?q=%20%20")
	if err, ok := body["error"].(string); !ok || err != "query_required" {
		t.Errorf("blank query: error = %v, want query_required", body["error"])
	}
}

func TestAskIsDeterministic(t *testing.T) {
	store := newFixtureStore()
	_, first, _ := doRouter(t, store, Config{}, "/api/v1/ask?q=What is the item level of Worn Shortsword?")
	_, second, _ := doRouter(t, store, Config{}, "/api/v1/ask?q=What is the item level of Worn Shortsword?")
	if !jsonEqualAny(first, second) {
		t.Errorf("non-deterministic ask:\nfirst  %v\nsecond %v", first, second)
	}
}

func jsonEqualAny(a, b any) bool {
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return string(ab) == string(bb)
}

// ---------- Diff / data-releases (5) ----------

func TestDiffAndReleasePathsDocumented(t *testing.T) {
	spec := loadSpecDoc()
	paths := spec["paths"].(map[string]any)

	check := func(path, method string, codes ...string) {
		t.Helper()
		item := paths[path].(map[string]any)
		op := item[method].(map[string]any)
		responses := op["responses"].(map[string]any)
		for _, c := range codes {
			if _, ok := responses[c]; !ok {
				t.Errorf("%s %s missing %s", method, path, c)
			}
		}
		if content, ok := responses["200"].(map[string]any)["content"]; ok {
			if _, ok := content.(map[string]any)["application/json"]; !ok {
				t.Errorf("%s %s 200 lacks application/json", method, path)
			}
		}
	}
	check("/api/v1/diff", "get", "200", "503")
	check("/api/v1/diff/{kind}", "get", "200", "503")
	check("/api/v1/data-releases", "get", "200", "503")
	check("/api/v1/data-releases/{releaseId}", "get", "200", "503")

	// DataRelease and ServedCheck shapes.
	dr := schemaFor("DataRelease").(map[string]any)
	if _, ok := dr["properties"].(map[string]any)["served_check"]; !ok {
		t.Error("DataRelease.served_check not documented")
	}
	sc := schemaFor("ServedCheck").(map[string]any)
	for _, k := range []string{"release_current", "ok", "matched", "total", "checks"} {
		if !containsString(stringList(sc["required"]), k) {
			t.Errorf("ServedCheck missing required %q", k)
		}
	}
	// The contract pins the tooling version in the document info block.
	doc := loadSpecDoc()
	docInfo, ok := doc["info"].(map[string]any)
	if !ok || docInfo["version"] != "0.6.2" {
		t.Errorf("OpenAPI info.version = %v, want 0.6.2", docInfo["version"])
	}
}

func TestManifestSchemaDeclaresReleaseBlock(t *testing.T) {
	manifest := schemaFor("Manifest").(map[string]any)
	props := manifest["properties"].(map[string]any)
	release, ok := props["release"].(map[string]any)
	if !ok {
		t.Fatal("Manifest.release not documented")
	}
	rb := schemaFor("ReleaseBlock").(map[string]any)
	got := map[string]bool{}
	for k := range rb["properties"].(map[string]any) {
		got[k] = true
	}
	want := []string{"id", "created_at", "policy", "diff_available", "matches_served", "mismatched", "note"}
	if len(got) != len(want) {
		var names []string
		for k := range got {
			names = append(names, k)
		}
		t.Errorf("ReleaseBlock properties = %v, want %v", names, want)
	}
	for _, k := range want {
		if !got[k] {
			t.Errorf("ReleaseBlock missing %q", k)
		}
	}
	if _, ok := rb["required"]; ok {
		t.Errorf("ReleaseBlock must not require fields, got %v", rb["required"])
	}
	if _, ok := release["required"]; ok {
		t.Errorf("Manifest.release must not require fields, got %v", release["required"])
	}
	ms := rb["properties"].(map[string]any)["matches_served"].(map[string]any)
	if !containsString(stringList(ms["type"].([]any)), "null") {
		t.Error("ReleaseBlock.matches_served must allow null")
	}
	mism := rb["properties"].(map[string]any)["mismatched"].(map[string]any)
	items := mism["items"].(map[string]any)
	if fmt.Sprint(items["type"]) != "string" {
		t.Errorf("mismatched items type = %v, want string", items["type"])
	}
}

func TestServedManifestReleaseBlockExplicitWhenUnattached(t *testing.T) {
	store := newFixtureStore()
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/manifest")
	requireStatus(t, code, 200, "/manifest")
	validateSchema(t, body, "Manifest")
	want := map[string]any{
		"id":             nil,
		"created_at":     nil,
		"policy":         nil,
		"diff_available": false,
		"matches_served": nil,
		"mismatched":     []any{},
		"note":           "no data release recorded",
	}
	got := body["release"].(map[string]any)
	if !jsonEqualAny(got, want) {
		t.Errorf("release block = %v, want %v", got, want)
	}
}

func TestDiffRoutes503WithoutAttachedArtifact(t *testing.T) {
	store := newFixtureStore()
	for _, path := range []string{
		"/api/v1/diff",
		"/api/v1/diff/item",
		"/api/v1/data-releases",
		"/api/v1/data-releases/v2026.12.1",
	} {
		code, body, _ := doRouter(t, store, Config{}, path)
		requireStatus(t, code, 503, path)
		want := "diff_not_configured"
		if strings.HasPrefix(path, "/api/v1/data-releases") {
			want = "releases_not_configured"
		}
		if err, _ := body["error"].(string); err != want {
			t.Errorf("%s: error = %v, want %s", path, body["error"], want)
		}
	}
}

func TestDataReleaseServedCheckContract(t *testing.T) {
	// Build a release index whose artifact hash matches a real file and whose
	// build matches the fixture build, then assert the served check and the
	// manifest release block agree.
	dir := t.TempDir()
	artifact := filepath.Join(dir, "export.sqlite")
	if err := os.WriteFile(artifact, []byte("fixture-export-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("fixture-export-bytes"))
	index := map[string]any{
		"schema_version": 1,
		"releases": []any{
			map[string]any{
				"id":         "v2026.12.1",
				"created_at": "2026-12-23T12:00:00Z",
				"build": map[string]any{
					"product":     "wowf",
					"version":     "1.60.1.71542",
					"build_key":   "8974db196b2e67b4609f41ce1a88f552",
					"locale":      "enUS",
					"source":      "local",
					"exported_at": "2026-12-21T23:15:02Z",
				},
				"layers": []any{
					map[string]any{"artifact": "export.sqlite", "layer": "client", "sha256": hex.EncodeToString(sum[:])},
				},
				"diff":          nil,
				"repin_trigger": "build-pin-change",
				"policy":        map[string]any{"diff_publish": "live_only"},
			},
		},
	}
	idxPath := filepath.Join(dir, "releases.json")
	raw, _ := json.Marshal(index)
	if err := os.WriteFile(idxPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	store := newFixtureStore()
	cfg := Config{ReleaseIndexPath: idxPath, ArtifactPaths: map[string]string{"client": artifact}}

	code, body, _ := doRouter(t, store, cfg, "/api/v1/data-releases/v2026.12.1")
	requireStatus(t, code, 200, "/data-releases/v2026.12.1")
	validateSchema(t, body, "DataRelease")
	sc := body["served_check"].(map[string]any)
	if sc["release_current"] != true {
		t.Errorf("served_check.release_current = %v, want true", sc["release_current"])
	}
	if sc["ok"] != true {
		t.Errorf("served_check.ok = %v, want true", sc["ok"])
	}
	checks := sc["checks"].([]any)
	if len(checks) == 0 {
		t.Error("served_check.checks empty")
	}

	code, manifest, _ := doRouter(t, store, cfg, "/api/v1/manifest")
	requireStatus(t, code, 200, "/manifest")
	validateSchema(t, manifest, "Manifest")
	block := manifest["release"].(map[string]any)
	if block["matches_served"] != true {
		t.Errorf("manifest release.matches_served = %v, want true", block["matches_served"])
	}
	if block["diff_available"] != false {
		t.Errorf("manifest release.diff_available = %v, want false", block["diff_available"])
	}
	if got := block["mismatched"].([]any); len(got) != 0 {
		t.Errorf("manifest release.mismatched = %v, want []", got)
	}
	if block["matches_served"] != sc["ok"] {
		t.Errorf("manifest matches_served %v != served_check.ok %v", block["matches_served"], sc["ok"])
	}

	// Pagination contract on the collection.
	code, list, _ := doRouter(t, store, cfg, "/api/v1/data-releases?page=1&page_size=1")
	requireStatus(t, code, 200, "/data-releases?page=1&page_size=1")
	validateSchema(t, list, "DataReleaseList")
	if int64(list["total"].(float64)) != 1 {
		t.Errorf("list.total = %v, want 1", list["total"])
	}
	if int64(list["page_size"].(float64)) != 1 {
		t.Errorf("list.page_size = %v, want 1", list["page_size"])
	}
	if got := int64(len(list["releases"].([]any))); got != 1 {
		t.Errorf("list.releases length = %v, want 1", got)
	}
}

// ---------- small helpers ----------

func stringList(v any) []string {
	out := []string{}
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, x...)
	}
	return out
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// Keep the platform import referenced if helpers evolve; the router is the
// thing under test and lives in platform.NewRouter.
var _ = platform.NewRouter

func keysOfAny(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// normalizeAPIPathPattern canonicalizes a route pattern identically whether it
// comes from chi (Routes()) or OpenAPI paths: trailing slashes are trimmed and
// every {param} placeholder becomes {param}.
func normalizeAPIPathPattern(pattern string) string {
	pattern = strings.TrimSpace(pattern)
	for len(pattern) > 1 && strings.HasSuffix(pattern, "/") {
		pattern = strings.TrimSuffix(pattern, "/")
	}
	var b strings.Builder
	b.Grow(len(pattern))
	for i := 0; i < len(pattern); {
		if pattern[i] == '{' {
			if end := strings.IndexByte(pattern[i:], '}'); end >= 0 {
				b.WriteString("{param}")
				i += end + 1
				continue
			}
		}
		b.WriteByte(pattern[i])
		i++
	}
	return b.String()
}

func isAPIv1Path(p string) bool {
	return p == "/api/v1" || strings.HasPrefix(p, "/api/v1/")
}

// serverAPIRoutePatterns returns the sorted, deduplicated set of /api/v1 path
// patterns from the server's route table (GET and HEAD share one path entry).
func serverAPIRoutePatterns(routes []platform.Route) []string {
	seen := map[string]bool{}
	for _, rt := range routes {
		if isAPIv1Path(rt.Pattern) {
			seen[normalizeAPIPathPattern(rt.Pattern)] = true
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// diffPathSurface checks two invariants and returns sorted difference lists:
//  1. Non-removal guard: every baselinePaths entry still exists in OpenAPI.
//  2. Exact bijection between /api/v1 OpenAPI paths and /api/v1 server routes:
//     openAPIOnly lists OpenAPI /api/v1 paths with no server route, and
//     serverOnly lists /api/v1 server routes missing from OpenAPI.
func diffPathSurface(baselinePaths, openAPIPaths, serverPaths []string) (missingBaseline, openAPIOnly, serverOnly []string) {
	openAll := map[string]bool{}
	openAPIv1 := map[string]bool{}
	for _, p := range openAPIPaths {
		n := normalizeAPIPathPattern(p)
		openAll[n] = true
		if isAPIv1Path(n) {
			openAPIv1[n] = true
		}
	}
	srvAPIv1 := map[string]bool{}
	for _, p := range serverPaths {
		n := normalizeAPIPathPattern(p)
		if isAPIv1Path(n) {
			srvAPIv1[n] = true
		}
	}
	for _, b := range baselinePaths {
		if !openAll[normalizeAPIPathPattern(b)] {
			missingBaseline = append(missingBaseline, b)
		}
	}
	for p := range openAPIv1 {
		if !srvAPIv1[p] {
			openAPIOnly = append(openAPIOnly, p)
		}
	}
	for p := range srvAPIv1 {
		if !openAPIv1[p] {
			serverOnly = append(serverOnly, p)
		}
	}
	sort.Strings(missingBaseline)
	sort.Strings(openAPIOnly)
	sort.Strings(serverOnly)
	return missingBaseline, openAPIOnly, serverOnly
}

func TestDiffPathSurfaceBijectionInvariant(t *testing.T) {
	baseline := []string{"/api/v1/items", "/zones/{zoneId}"}

	t.Run("baseline plus new documented route passes without baseline edits", func(t *testing.T) {
		openAPI := []string{"/api/v1/items", "/zones/{zoneId}", "/api/v1/items/{itemId}", "/api/v1/mounts"}
		server := []string{"/api/v1/items", "/api/v1/items/{itemId}", "/api/v1/mounts", "/api/v1/mounts"}
		missing, openAPIOnly, serverOnly := diffPathSurface(baseline, openAPI, server)
		if len(missing) != 0 || len(openAPIOnly) != 0 || len(serverOnly) != 0 {
			t.Fatalf("want clean surface, got missingBaseline=%v openAPIOnly=%v serverOnly=%v", missing, openAPIOnly, serverOnly)
		}
	})

	t.Run("placeholder and trailing-slash normalization and method dedup", func(t *testing.T) {
		openAPI := []string{"/api/v1/items", "/zones/{zoneId}", "/api/v1/items/{itemId}"}
		server := []string{"/api/v1/items", "/api/v1/items/{itemID}/", "/api/v1/items/{other}"}
		missing, openAPIOnly, serverOnly := diffPathSurface(baseline, openAPI, server)
		if len(missing) != 0 || len(openAPIOnly) != 0 || len(serverOnly) != 0 {
			t.Fatalf("want normalized match, got missingBaseline=%v openAPIOnly=%v serverOnly=%v", missing, openAPIOnly, serverOnly)
		}
	})

	t.Run("server route missing from OpenAPI fails", func(t *testing.T) {
		openAPI := []string{"/api/v1/items", "/zones/{zoneId}"}
		server := []string{"/api/v1/items", "/api/v1/undocumented"}
		missing, openAPIOnly, serverOnly := diffPathSurface(baseline, openAPI, server)
		if len(missing) != 0 || len(openAPIOnly) != 0 {
			t.Fatalf("unexpected extra diffs: missingBaseline=%v openAPIOnly=%v", missing, openAPIOnly)
		}
		if len(serverOnly) != 1 || serverOnly[0] != "/api/v1/undocumented" {
			t.Fatalf("serverOnly = %v, want [/api/v1/undocumented]", serverOnly)
		}
	})

	t.Run("OpenAPI path missing from server routes fails", func(t *testing.T) {
		openAPI := []string{"/api/v1/items", "/zones/{zoneId}", "/api/v1/undocumented_spec"}
		server := []string{"/api/v1/items"}
		missing, openAPIOnly, serverOnly := diffPathSurface(baseline, openAPI, server)
		if len(missing) != 0 || len(serverOnly) != 0 {
			t.Fatalf("unexpected extra diffs: missingBaseline=%v serverOnly=%v", missing, serverOnly)
		}
		if len(openAPIOnly) != 1 || openAPIOnly[0] != "/api/v1/undocumented_spec" {
			t.Fatalf("openAPIOnly = %v, want [/api/v1/undocumented_spec]", openAPIOnly)
		}
	})

	t.Run("removing non-API baseline path fails", func(t *testing.T) {
		openAPI := []string{"/api/v1/items"}
		server := []string{"/api/v1/items"}
		missing, openAPIOnly, serverOnly := diffPathSurface(baseline, openAPI, server)
		if len(missing) != 1 || missing[0] != "/zones/{zoneId}" {
			t.Fatalf("missingBaseline = %v, want [/zones/{zoneId}]", missing)
		}
		if len(openAPIOnly) != 0 || len(serverOnly) != 0 {
			t.Fatalf("unexpected bijection diffs: openAPIOnly=%v serverOnly=%v", openAPIOnly, serverOnly)
		}
	})

	t.Run("removing API baseline path fails even when bijection holds", func(t *testing.T) {
		openAPI := []string{"/zones/{zoneId}", "/api/v1/mounts"}
		server := []string{"/api/v1/mounts"}
		missing, openAPIOnly, serverOnly := diffPathSurface(baseline, openAPI, server)
		if len(missing) != 1 || missing[0] != "/api/v1/items" {
			t.Fatalf("missingBaseline = %v, want [/api/v1/items]", missing)
		}
		if len(openAPIOnly) != 0 || len(serverOnly) != 0 {
			t.Fatalf("unexpected bijection diffs: openAPIOnly=%v serverOnly=%v", openAPIOnly, serverOnly)
		}
	})
}
