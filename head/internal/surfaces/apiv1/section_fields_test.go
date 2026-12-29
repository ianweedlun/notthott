package apiv1

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

type sectionParityStore struct {
	Store       // unused Store methods are never called by handleRecord
	rows        map[string][]oracle2.FieldRow
	own         map[string][]oracle2.StatementRow
	sec         []oracle2.StatementRow
	loot        []oracle2.StatementRow
	vendorStock []oracle2.StatementRow
	secErr      error
	lootErr     error
}

// VendorStockStatementsForItem implements the optional vendor stock extension
// (world:eglink stock rows for one item) so API sold_by uses the shared union.
func (s *sectionParityStore) VendorStockStatementsForItem(ctx context.Context, itemID int64) ([]oracle2.StatementRow, error) {
	return s.vendorStock, nil
}

func (s *sectionParityStore) BuildInfo(ctx context.Context) (BuildInfo, error) {
	return BuildInfo{Version: "1.60.1.71619", Locale: "enUS", Source: "statement-model"}, nil
}

func (s *sectionParityStore) EntityExists(ctx context.Context, kind, entityID string) (bool, error) {
	_, ok := s.rows[kind+"/"+entityID]
	return ok, nil
}

func (s *sectionParityStore) FieldProvenance(ctx context.Context, kind, entityID string) ([]oracle2.FieldRow, error) {
	return s.rows[kind+"/"+entityID], nil
}

func (s *sectionParityStore) EntityStatements(ctx context.Context, kind, entityID string) ([]oracle2.StatementRow, error) {
	return s.own[kind+"/"+entityID], nil
}

func (s *sectionParityStore) SectionStatements(ctx context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	if s.secErr != nil {
		return nil, s.secErr
	}
	km := map[string]bool{}
	im := map[string]bool{}
	for _, k := range kinds {
		km[k] = true
	}
	for _, id := range entityIDs {
		im[id] = true
	}
	out := make([]oracle2.StatementRow, 0)
	for _, st := range s.sec {
		if km[st.Kind] && im[st.EntityID] {
			out = append(out, st)
		}
	}
	return out, nil
}

func (s *sectionParityStore) SectionItemSourceRows(ctx context.Context, npcIDs []int64) ([]oracle2.StatementRow, error) {
	if s.lootErr != nil {
		return nil, s.lootErr
	}
	return s.loot, nil
}

// bareSectionStore hides optional section extensions to exercise fallback paths.
type bareSectionStore struct{ Store }

func sectionParityRouter(store Store) http.Handler {
	return platform.NewRouter(nil, Routes())
}

func doSectionParityReq(t *testing.T, store Store, method, path string) (int, map[string]any, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	ctx := WithStore(req.Context(), store)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	sectionParityRouter(store).ServeHTTP(rec, req)
	var body map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s: %v (body %s)", path, err, rec.Body.String())
		}
	}
	return rec.Code, body, rec.Body.Bytes()
}

func secField(kind, id, prop, valJSON, layer string) oracle2.FieldRow {
	return oracle2.FieldRow{Kind: kind, EntityID: id, Property: prop, ValueJSON: valJSON, Rank: "normal", Layer: layer, Source: layer}
}

func secStmt(kind, entityID, prop, valJSON, layer string) oracle2.StatementRow {
	return oracle2.StatementRow{Kind: kind, EntityID: entityID, Property: prop, ValueJSON: valJSON, Rank: "normal", Layer: layer}
}

func buildSectionParityStore() *sectionParityStore {
	s := &sectionParityStore{
		rows: map[string][]oracle2.FieldRow{},
		own:  map[string][]oracle2.StatementRow{},
	}
	// NPC 1213 + Object 1731 locations (with sentinel and polestar decoys).
	s.rows["npc/1213"] = []oracle2.FieldRow{secField("npc", "1213", "name", `"Hogger"`, "client")}
	s.own["npc/1213"] = []oracle2.StatementRow{
		secStmt("npc_spawn", "1213", "points", `[{"x":47.69,"y":41.42,"map":12},{"x":-1,"y":-1,"map":12}]`, "world:questie"),
		secStmt("npc_spawn", "1213", "points", `[{"x":33.0,"y":44.0,"map":12}]`, "world:polestar"),
	}
	s.rows["object/1731"] = []oracle2.FieldRow{secField("object", "1731", "name", `"Chest"`, "client")}
	s.own["object/1731"] = []oracle2.StatementRow{
		secStmt("object_spawn", "1731", "points", `[{"x":10.5,"y":20.25,"map":12},{"x":-1,"y":-1,"map":12}]`, "world:questie"),
	}

	// Item 2589 with null and non-null chances plus item 2770 empty sources.
	s.rows["item/2589"] = []oracle2.FieldRow{
		secField("item", "2589", "name", `"Linen Cloth"`, "client"),
		secField("item", "2589", "item_level", `1`, "client"),
		secField("item", "2589", "required_level", `0`, "client"),
		secField("item", "2589", "quality", `1`, "client"),
	}
	s.rows["item/2770"] = []oracle2.FieldRow{
		secField("item", "2770", "name", `"Copper Ore"`, "client"),
	}

	// Spell 10 trainers.
	s.rows["spell/10"] = []oracle2.FieldRow{
		secField("spell", "10", "name", `"Flash Heal"`, "client"),
	}

	// Dungeon 36 with one matched boss (639) and one unmatched encounter (no boss_npc).
	s.rows["dungeon/36"] = []oracle2.FieldRow{
		secField("dungeon", "36", "name", `"The Deadmines"`, "client"),
		secField("dungeon", "36", "entrance", `{"ui_map":1436,"x":0.382,"y":0.775}`, "annot:cjber"),
		secField("dungeon", "36", "encounters", `[{"id":1,"name":"Edwin VanCleef","boss_npc":{"id":639,"name":"Edwin VanCleef"},"match":"derived_name_match"},{"id":2,"name":"Rhahk'Zor","boss_npc":null,"match":null}]`, "client"),
	}
	s.loot = []oracle2.StatementRow{
		secStmt("item_source", "5201", "chance", `{"source_kind":"npc","source_id":"639","chance":30.0}`, "world:eglink"),
		secStmt("item_source", "5187", "designed", `[{"source_kind":"npc","source_id":639,"chance":null}]`, "world:polestar"),
		secStmt("item_source", "9999", "designed", `[{"source_kind":"npc","source_id":4242,"chance":80}]`, "world:polestar"),
	}

	// Quest 5 / 65 givers & finishers.
	s.rows["quest/5"] = []oracle2.FieldRow{
		secField("quest", "5", "title", `"Kobold Camp Cleanup"`, "client"),
		secField("quest", "5", "givers", `[{"id":100,"kind":"npc"},{"id":200,"kind":"npc"}]`, "client"),
		secField("quest", "5", "finishers", `[{"id":200,"kind":"npc"}]`, "client"),
	}

	// Cross-entity / section statements.
	s.sec = []oracle2.StatementRow{
		// Spawn rows (ordered as pgStatementQuerier would return them).
		secStmt("npc_spawn", "100", "points", `[{"x":61.2,"y":30.4,"map":12},{"x":11.0,"y":22.0,"map":12},{"x":-1,"y":-1,"map":12}]`, "world:questie"),
		secStmt("npc_spawn", "100", "points", `[{"x":9000.0,"y":8000.0,"map":12}]`, "world:polestar"),
		secStmt("npc_spawn", "200", "points", `[{"x":15.5,"y":25.5,"map":14}]`, "world:questie"),
		secStmt("npc_spawn", "1213", "points", `[{"x":47.69,"y":41.42,"map":12},{"x":-1,"y":-1,"map":12}]`, "world:questie"),
		secStmt("npc_spawn", "1213", "points", `[{"x":33.0,"y":44.0,"map":12}]`, "world:polestar"),
		secStmt("object_spawn", "1731", "points", `[{"x":10.5,"y":20.25,"map":12},{"x":-1,"y":-1,"map":12}]`, "world:questie"),
		// Zone uimap mappings: AreaTable 12 -> UiMap 1429, 14 -> 1436.
		secStmt("zone", "12", "uimap_id", `1429`, "client"),
		secStmt("zone", "14", "uimap_id", `1436`, "client"),
		// Item sources for 2589: designed null chance, recorded 25%, chance object 12.5%.
		secStmt("item_source", "2589", "designed", `[{"source_kind":"object","source_id":1731,"chance":null}]`, "world:polestar"),
		secStmt("item_source", "2589", "recorded", `[{"source_kind":"npc","source_id":1213,"chance":25}]`, "world:polestar"),
		secStmt("item_source", "2589", "chance", `{"source_kind":"npc","source_id":999,"chance":12.5}`, "world:eglink"),
		// Trainer services for spell 10.
		secStmt("trainer_service", "10", "trainers", `[{"npc_id":354,"level":10,"rank_text":"Rank 1","costs":{"5":10000}},{"npc_id":355,"level":0,"rank_text":"","costs":{}}]`, "world:eglink"),
		// Trainer NPC names.
		secStmt("npc", "354", "name", `"Naven"`, "client"),
	}
	return s
}

func TestSectionParityLocationsNPCAndObject(t *testing.T) {
	s := buildSectionParityStore()
	for _, tc := range []struct {
		path         string
		wantX, wantY float64
		schema       string
	}{
		{"/api/v1/npcs/1213", 47.69, 41.42, "NpcRecord"},
		{"/api/v1/objects/1731", 10.5, 20.25, "ObjectRecord"},
	} {
		code, body, raw := doSectionParityReq(t, s, "GET", tc.path)
		requireStatus(t, code, 200, tc.path)
		validateSchema(t, body, tc.schema)
		fields := body["fields"].(map[string]any)
		locs, ok := fields["locations"].([]any)
		if !ok || len(locs) == 0 {
			t.Fatalf("%s: locations missing/empty: %v", tc.path, fields["locations"])
		}
		total, ok := fields["locations_total"].(float64)
		if !ok || int(total) != 1 {
			t.Fatalf("%s: locations_total = %v, want 1 (sentinel & polestar excluded)", tc.path, fields["locations_total"])
		}
		first := locs[0].(map[string]any)
		if first["zone_id"].(float64) != 12 || first["uimap_id"].(float64) != 1429 ||
			first["x_pct"].(float64) != tc.wantX || first["y_pct"].(float64) != tc.wantY ||
			first["layer"] != "world:questie" {
			t.Fatalf("%s: unexpected first location: %v", tc.path, first)
		}
		for _, l := range locs {
			lm := l.(map[string]any)
			if lm["x_pct"].(float64) < 0 || lm["y_pct"].(float64) < 0 {
				t.Fatalf("%s: sentinel leaked into locations: %v", tc.path, lm)
			}
		}
		if bytes.Contains(raw, []byte(`"x_pct":33`)) {
			t.Fatalf("%s: polestar point leaked into locations", tc.path)
		}
	}
}

func TestSectionParityItemSourcesNullChanceAndScalars(t *testing.T) {
	s := buildSectionParityStore()
	code, body, raw := doSectionParityReq(t, s, "GET", "/api/v1/items/2589")
	requireStatus(t, code, 200, "/api/v1/items/2589")
	validateSchema(t, body, "ItemRecord")
	fields := body["fields"].(map[string]any)
	sources, ok := fields["sources"].([]any)
	if !ok || len(sources) != 3 {
		t.Fatalf("sources = %v, want 3 entries", fields["sources"])
	}
	if fields["sources_total"].(float64) != 3 {
		t.Fatalf("sources_total = %v, want 3", fields["sources_total"])
	}
	// Verify null chance serializes as literal JSON null, never 0.
	var rawObj map[string]any
	_ = json.Unmarshal(raw, &rawObj)
	rawFieldsBytes, _ := json.Marshal(fields)
	if !bytes.Contains(rawFieldsBytes, []byte(`"chance":null`)) {
		t.Fatalf("expected literal null chance in JSON: %s", rawFieldsBytes)
	}
	c0 := sources[0].(map[string]any)
	if c0["chance"] != nil {
		t.Fatalf("sources[0].chance = %v, want nil", c0["chance"])
	}
	if sources[1].(map[string]any)["chance"].(float64) != 25 || sources[2].(map[string]any)["chance"].(float64) != 12.5 {
		t.Fatalf("non-null chances wrong: %v", sources)
	}
	// Scalar keys unchanged vs recordPayload on the same base FieldRows.
	base := recordPayload("item", 2589, s.rows["item/2589"], BuildInfo{Version: "1.60.1.71619", Locale: "enUS"})
	bf := base["fields"].(map[string]any)
	for _, k := range []string{"name", "item_level", "required_level", "quality_id"} {
		if fmt.Sprintf("%v", fields[k]) != fmt.Sprintf("%v", bf[k]) {
			t.Fatalf("scalar %s changed: got %v, want %v", k, fields[k], bf[k])
		}
	}

	// Empty item sources -> honest [] and 0.
	code, body, _ = doSectionParityReq(t, s, "GET", "/api/v1/items/2770")
	requireStatus(t, code, 200, "/api/v1/items/2770")
	ef := body["fields"].(map[string]any)
	es, ok := ef["sources"].([]any)
	if !ok || len(es) != 0 || ef["sources_total"].(float64) != 0 {
		t.Fatalf("empty item sources should be [] and 0, got %v / %v", ef["sources"], ef["sources_total"])
	}
}

func TestSectionParitySpellTaughtBy(t *testing.T) {
	s := buildSectionParityStore()
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/spells/10")
	requireStatus(t, code, 200, "/api/v1/spells/10")
	validateSchema(t, body, "SpellRecord")
	fields := body["fields"].(map[string]any)
	tb, ok := fields["taught_by"].([]any)
	if !ok || len(tb) != 2 || fields["taught_by_total"].(float64) != 2 {
		t.Fatalf("taught_by = %v total=%v", fields["taught_by"], fields["taught_by_total"])
	}
	r0 := tb[0].(map[string]any)
	if r0["npc_id"].(float64) != 354 || r0["cost_text"] != "5: 1g" || r0["rank_text"] != "Rank 1" ||
		r0["level"].(float64) != 10 || r0["npc_name"] != "Naven" || r0["source_layer"] != "world:eglink" {
		t.Fatalf("unexpected taught_by[0]: %v", r0)
	}
	r1 := tb[1].(map[string]any)
	if r1["cost_text"] != "—" || r1["rank_text"] != "—" || r1["level_text"] != "—" {
		t.Fatalf("unexpected taught_by[1]: %v", r1)
	}
}

func TestSectionParityDungeonLootSourcesAndEntrance(t *testing.T) {
	s := buildSectionParityStore()
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/dungeons/36")
	requireStatus(t, code, 200, "/api/v1/dungeons/36")
	validateSchema(t, body, "DungeonRecord")
	fields := body["fields"].(map[string]any)
	ls, ok := fields["loot_sources"].([]any)
	if !ok || len(ls) != 2 || fields["loot_sources_total"].(float64) != 2 {
		t.Fatalf("loot_sources = %v total=%v (unmatched boss 4242 must be excluded)", fields["loot_sources"], fields["loot_sources_total"])
	}
	// Sorted by item_id: 5187 (designed null) then 5201 (chance 30%).
	r0 := ls[0].(map[string]any)
	if r0["item_id"].(float64) != 5187 || r0["source_npc_id"].(float64) != 639 ||
		r0["chance"] != nil || r0["chance_text"] != "not recorded" || r0["basis"] != "designed" {
		t.Fatalf("unexpected loot_sources[0]: %v", r0)
	}
	r1 := ls[1].(map[string]any)
	if r1["item_id"].(float64) != 5201 || r1["chance"].(float64) != 30 || r1["chance_text"] != "30%" {
		t.Fatalf("unexpected loot_sources[1]: %v", r1)
	}
	ent := fields["entrance"].(map[string]any)
	if ent["x"].(float64) != 0.382 || ent["y"].(float64) != 0.775 || ent["ui_map"].(float64) != 1436 {
		t.Fatalf("fields.entrance changed: %v", ent)
	}
}

func TestSectionParityQuestMapPins(t *testing.T) {
	s := buildSectionParityStore()
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/quests/5")
	requireStatus(t, code, 200, "/api/v1/quests/5")
	validateSchema(t, body, "QuestRecord")
	fields := body["fields"].(map[string]any)
	pins, ok := fields["map_pins"].([]any)
	if !ok || len(pins) == 0 {
		t.Fatalf("map_pins missing/empty: %v", fields["map_pins"])
	}
	// Expect: zone 12 NPC 100 (61.2, 30.4) and zone 14 NPC 200 (15.5, 25.5).
	if len(pins) != 2 {
		t.Fatalf("map_pins len = %d, want 2: %v", len(pins), pins)
	}
	p0 := pins[0].(map[string]any)
	p1 := pins[1].(map[string]any)
	if p0["npc_id"].(float64) != 100 || p0["role"] != "giver" || p0["uimap_id"].(float64) != 1429 ||
		p0["x_pct"].(float64) != 61.2 || p0["y_pct"].(float64) != 30.4 {
		t.Fatalf("unexpected map_pins[0]: %v", p0)
	}
	if p1["npc_id"].(float64) != 200 || p1["uimap_id"].(float64) != 1436 ||
		p1["x_pct"].(float64) != 15.5 || p1["y_pct"].(float64) != 25.5 {
		t.Fatalf("unexpected map_pins[1]: %v", p1)
	}
	for _, p := range pins {
		pm := p.(map[string]any)
		if pm["layer"] != "world:questie" || pm["x_pct"].(float64) < 0 || pm["x_pct"].(float64) > 100 {
			t.Fatalf("invalid map pin coordinates/layer: %v", pm)
		}
	}
}

func TestSectionParityOptionalQueryErrorsStillReturn200(t *testing.T) {
	for _, path := range []string{
		"/api/v1/npcs/1213", "/api/v1/objects/1731", "/api/v1/items/2589",
		"/api/v1/spells/10", "/api/v1/quests/5", "/api/v1/dungeons/36",
	} {
		s := buildSectionParityStore()
		s.secErr = errors.New("simulated optional statement query failure")
		s.lootErr = errors.New("simulated optional loot query failure")
		code, body, _ := doSectionParityReq(t, s, "GET", path)
		requireStatus(t, code, 200, path+" (under optional query error)")
		fields := body["fields"].(map[string]any)
		// Base scalar fields must remain intact.
		if fields["name"] == nil && fields["title"] == nil {
			t.Fatalf("%s: base fields wiped under optional error: %v", path, fields)
		}
		// Optional keys for the failing query must be omitted, not fabricated.
		for _, k := range []string{"locations", "locations_total", "sources", "sources_total", "taught_by", "taught_by_total", "loot_sources", "loot_sources_total", "map_pins"} {
			if _, present := fields[k]; present {
				t.Errorf("%s: optional key %s should be omitted when its query errors", path, k)
			}
		}
	}
}

func TestSectionParityFallbackStoreWithoutSectionExtension(t *testing.T) {
	s := buildSectionParityStore()
	bare := bareSectionStore{Store: s}
	for _, path := range []string{
		"/api/v1/npcs/1213", "/api/v1/objects/1731", "/api/v1/items/2589",
		"/api/v1/spells/10", "/api/v1/dungeons/36", "/api/v1/quests/5",
	} {
		code, body, _ := doSectionParityReq(t, bare, "GET", path)
		requireStatus(t, code, 200, path)
		if _, ok := body["fields"].(map[string]any); !ok {
			t.Fatalf("%s: fields missing", path)
		}
	}
	// Same-entity fallbacks still populate locations/sources/taught_by from ownStmts.
	_, body, _ := doSectionParityReq(t, bare, "GET", "/api/v1/items/2589")
	// ownStmts for item 2589 are empty in this fixture (sources live in s.sec), so sources is [] with total 0.
	if _, ok := body["fields"].(map[string]any)["sources"].([]any); !ok {
		t.Fatalf("expected sources fallback array, got %v", body["fields"])
	}
}
