package apiv1

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// conflictFixtureStore wraps the standard fixture store with explicit
// statement/winner rows for two contested entities (quest 2 and npc 2) and an
// uncontested control (npc 3). The losing conflict statement only exists in the
// statements table, exactly like the live statement model.
type conflictFixtureStore struct {
	*fixtureStore
	rows  map[string][]oracle2.FieldRow
	stmts map[string][]oracle2.StatementRow
}

func (s *conflictFixtureStore) FieldProvenance(ctx context.Context, kind, entityID string) ([]oracle2.FieldRow, error) {
	if rows, ok := s.rows[kind+":"+entityID]; ok {
		return rows, nil
	}
	return s.fixtureStore.FieldProvenance(ctx, kind, entityID)
}

func (s *conflictFixtureStore) EntityStatements(ctx context.Context, kind, entityID string) ([]oracle2.StatementRow, error) {
	if stmts, ok := s.stmts[kind+":"+entityID]; ok {
		return stmts, nil
	}
	return s.fixtureStore.EntityStatements(ctx, kind, entityID)
}

func newConflictFixtureStore() *conflictFixtureStore {
	base := newFixtureStore()
	base.d.quests[2] = &fixtureRecord{kind: "quest", id: 2, name: "Jitters' Growling Gut", fields: map[string]any{
		"title": "Jitters' Growling Gut", "level": int64(20),
	}}
	base.d.npcs[2] = &fixtureRecord{kind: "npc", id: 2, name: "Centaur Spectre", fields: map[string]any{
		"name": "Centaur Spectre", "zone": int64(405),
	}}
	base.d.npcs[3] = &fixtureRecord{kind: "npc", id: 3, name: "Jitters", fields: map[string]any{
		"name": "Jitters", "zone": int64(10),
	}}

	questStmts := []oracle2.StatementRow{
		{GUID: "quest:2:title:1", Kind: "quest", EntityID: "2", Property: "title", ValueJSON: `"Jitters' Growling Gut"`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893"},
		{GUID: "quest:2:level:1", Kind: "quest", EntityID: "2", Property: "level", ValueJSON: `20`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893"},
		{GUID: "quest:2:zone_name:1", Kind: "quest", EntityID: "2", Property: "zone_name", ValueJSON: `"Duskwood"`, Rank: "normal", Layer: "client", Source: "client:AreaTable.AreaName_lang", TargetBuild: "1.60.1.71619"},
		{GUID: "quest:2:reputation_rewards:1", Kind: "quest", EntityID: "2", Property: "reputation_rewards", ValueJSON: `[{"amount":6.25,"faction":47},{"amount":25,"faction":72}]`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893"},
		{GUID: "quest:2:reputation_rewards:c1", Kind: "quest", EntityID: "2", Property: "reputation_rewards", ValueJSON: `[[72,25]]`, Rank: "normal", Layer: "world:polestar", TargetBuild: "1.60.1.71346", ConflictValue: `"world:questie"`},
		{GUID: "quest:2:typed_objectives:1", Kind: "quest", EntityID: "2", Property: "typed_objectives", ValueJSON: `[[5520,1]]`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893"},
		{GUID: "quest:2:typed_objectives:c1", Kind: "quest", EntityID: "2", Property: "typed_objectives", ValueJSON: `[[5521,1]]`, Rank: "normal", Layer: "world:eglink", TargetBuild: "1.60.1.71542", ConflictValue: `"world:questie"`},
	}
	questRows := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "2", Property: "title", ValueJSON: `"Jitters' Growling Gut"`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893", StatementCount: 1},
		{Kind: "quest", EntityID: "2", Property: "level", ValueJSON: `20`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893", StatementCount: 1},
		{Kind: "quest", EntityID: "2", Property: "zone_name", ValueJSON: `"Duskwood"`, Rank: "normal", Layer: "client", Source: "client:AreaTable.AreaName_lang", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "2", Property: "reputation_rewards", ValueJSON: `[{"amount":6.25,"faction":47},{"amount":25,"faction":72}]`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893", StatementCount: 2},
		{Kind: "quest", EntityID: "2", Property: "typed_objectives", ValueJSON: `[[5520,1]]`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893", StatementCount: 2},
	}

	npc2Stmts := []oracle2.StatementRow{
		{GUID: "npc:2:name:1", Kind: "npc", EntityID: "2", Property: "name", ValueJSON: `"Centaur Spectre"`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893"},
		{GUID: "npc:2:name:c1", Kind: "npc", EntityID: "2", Property: "name", ValueJSON: `"Magrami Spectre"`, Rank: "normal", Layer: "world:polestar", TargetBuild: "1.60.1.71346", ConflictValue: `"world:questie"`},
		{GUID: "npc:2:zone:1", Kind: "npc", EntityID: "2", Property: "zone", ValueJSON: `405`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893"},
	}
	npc2Rows := []oracle2.FieldRow{
		{Kind: "npc", EntityID: "2", Property: "name", ValueJSON: `"Centaur Spectre"`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893", StatementCount: 2},
		{Kind: "npc", EntityID: "2", Property: "zone", ValueJSON: `405`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893", StatementCount: 1},
	}

	npc3Stmts := []oracle2.StatementRow{
		{GUID: "npc:3:name:1", Kind: "npc", EntityID: "3", Property: "name", ValueJSON: `"Jitters"`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893"},
		{GUID: "npc:3:zone:1", Kind: "npc", EntityID: "3", Property: "zone", ValueJSON: `10`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893"},
	}
	npc3Rows := []oracle2.FieldRow{
		{Kind: "npc", EntityID: "3", Property: "name", ValueJSON: `"Jitters"`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893", StatementCount: 1},
		{Kind: "npc", EntityID: "3", Property: "zone", ValueJSON: `10`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893", StatementCount: 1},
	}

	return &conflictFixtureStore{
		fixtureStore: base,
		rows: map[string][]oracle2.FieldRow{
			"quest:2": questRows,
			"npc:2":   npc2Rows,
			"npc:3":   npc3Rows,
		},
		stmts: map[string][]oracle2.StatementRow{
			"quest:2": questStmts,
			"npc:2":   npc2Stmts,
			"npc:3":   npc3Stmts,
		},
	}
}

func recordFieldNames(t *testing.T, rec map[string]any) []string {
	t.Helper()
	out := []string{}
	for k := range rec["layers"].(map[string]any) {
		out = append(out, k)
	}
	return out
}

func TestRecordExposesConflictLayersAndConflicts(t *testing.T) {
	store := newConflictFixtureStore()

	// --- quest 2: losing world:polestar + world:eglink statements surface in
	// layers, and each conflict becomes a Conflict{field, client, secondary}.
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/quests/2?provenance=1")
	requireStatus(t, code, 200, "/quests/2")
	validateSchema(t, body, "QuestRecord")

	layers := body["layers"].(map[string]any)
	wantLayers := []string{"world:questie", "world:polestar", "world:eglink", "client"}
	for _, l := range wantLayers {
		if layers[l] != "available" {
			t.Errorf("/quests/2 layers[%q] = %#v, want available (layers=%v)", l, layers[l], layers)
		}
	}
	if len(layers) != len(wantLayers) {
		t.Errorf("/quests/2 layers keys = %v, want %v", recordFieldNames(t, body), wantLayers)
	}

	conflicts, ok := body["conflicts"].([]any)
	if !ok {
		t.Fatalf("/quests/2 conflicts missing or wrong type: %#v", body["conflicts"])
	}
	if len(conflicts) != 2 {
		t.Fatalf("/quests/2 conflicts len = %d, want 2 (fields reputation_rewards, typed_objectives)", len(conflicts))
	}
	first := conflicts[0].(map[string]any)
	if first["field"] != "reputation_rewards" {
		t.Errorf("/quests/2 conflicts[0].field = %v, want reputation_rewards", first["field"])
	}
	wantPrimary := []any{
		map[string]any{"amount": 6.25, "faction": float64(47)},
		map[string]any{"amount": float64(25), "faction": float64(72)},
	}
	if !reflect.DeepEqual(first["client"], wantPrimary) {
		t.Errorf("/quests/2 conflicts[0].client = %#v, want %#v", first["client"], wantPrimary)
	}
	wantSecondary := []any{[]any{float64(72), float64(25)}}
	if !reflect.DeepEqual(first["secondary"], wantSecondary) {
		t.Errorf("/quests/2 conflicts[0].secondary = %#v, want %#v", first["secondary"], wantSecondary)
	}
	second := conflicts[1].(map[string]any)
	if second["field"] != "typed_objectives" {
		t.Errorf("/quests/2 conflicts[1].field = %v, want typed_objectives", second["field"])
	}

	// --- npc 2: conflict layer exposed, name_conflict true with both names.
	code, body, _ = doRouter(t, store, Config{}, "/api/v1/npcs/2?provenance=1")
	requireStatus(t, code, 200, "/npcs/2")
	validateSchema(t, body, "NpcRecord")

	layers = body["layers"].(map[string]any)
	for _, l := range []string{"world:questie", "world:polestar"} {
		if layers[l] != "available" {
			t.Errorf("/npcs/2 layers[%q] = %#v, want available (layers=%v)", l, layers[l], layers)
		}
	}
	fields := body["fields"].(map[string]any)
	if fields["name_conflict"] != true {
		t.Errorf("/npcs/2 fields.name_conflict = %#v, want true", fields["name_conflict"])
	}
	if fields["name"] != "Centaur Spectre" {
		t.Errorf("/npcs/2 fields.name = %#v, want Centaur Spectre (winner)", fields["name"])
	}
	prov := body["provenance"].(map[string]any)
	ncProv, ok := prov["name_conflict"].(map[string]any)
	if !ok || ncProv["layer"] != "derived" {
		t.Errorf("/npcs/2 provenance.name_conflict = %#v, want derived provenance entry", prov["name_conflict"])
	}
	conflicts, ok = body["conflicts"].([]any)
	if !ok || len(conflicts) != 1 {
		t.Fatalf("/npcs/2 conflicts = %#v, want 1 entry", body["conflicts"])
	}
	entry := conflicts[0].(map[string]any)
	if entry["field"] != "name" || entry["client"] != "Centaur Spectre" || entry["secondary"] != "Magrami Spectre" {
		t.Errorf("/npcs/2 conflicts[0] = %#v, want name Centaur Spectre vs Magrami Spectre", entry)
	}
	if runs := strings.Join(gapsToStrings(body["gaps"].([]any)), ","); strings.Contains(runs, "name_conflict") {
		t.Errorf("/npcs/2 gaps = %v: name_conflict is a conflict marker, not a missing-field gap", body["gaps"])
	}

	// --- npc 3 control: no conflict, name_conflict false, no conflicts key.
	code, body, _ = doRouter(t, store, Config{}, "/api/v1/npcs/3?provenance=1")
	requireStatus(t, code, 200, "/npcs/3")
	validateSchema(t, body, "NpcRecord")
	fields = body["fields"].(map[string]any)
	if fields["name_conflict"] != false {
		t.Errorf("/npcs/3 fields.name_conflict = %#v, want false", fields["name_conflict"])
	}
	if _, present := body["conflicts"]; present {
		t.Errorf("/npcs/3 unexpected conflicts key: %#v", body["conflicts"])
	}
	layers = body["layers"].(map[string]any)
	if layers["world:questie"] != "available" || len(layers) != 1 {
		t.Errorf("/npcs/3 layers = %v, want only world:questie", layers)
	}
}
