package apiv1

import (
	"context"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type fakeSpellLearnQuerier struct {
	stmts []oracle2.StatementRow
}

func (f fakeSpellLearnQuerier) SectionStatements(_ context.Context, kinds, ids []string) ([]oracle2.StatementRow, error) {
	ks := map[string]bool{}
	for _, k := range kinds {
		ks[k] = true
	}
	is := map[string]bool{}
	for _, i := range ids {
		is[i] = true
	}
	var out []oracle2.StatementRow
	for _, st := range f.stmts {
		if ks[st.Kind] && is[st.EntityID] {
			out = append(out, st)
		}
	}
	return out, nil
}

// Amended 2026-12-29 under orchestrator amendment grant t_63ed5b39 (rules
// v1.6): the item-learn availability gate runs at oracle build time, so on a
// rebuilt DB the spell 116 statement carries ONLY the non-primary
// `learned_from_items_unconfirmed` provenance note (source-less obsolete item
// 3090 never reaches the primary `learned_from_items` statement). The API
// helper must emit [] / 0 for that shape, while a source-backed item statement
// still emits its row.
func TestAttachSectionSpellLearnedFromItems(t *testing.T) {
	unconfirmedOnly := []oracle2.StatementRow{
		{
			Kind: "spell", EntityID: "116", Property: "learned_from_items_unconfirmed",
			ValueJSON:   `{"label":"unconfirmed DB2 item links — excluded from primary learn sources","rule":"item-learn-availability-gate-v1.6","items":[{"item_id":3090,"required_level":4,"icon_id":133739,"item_effect_id":221802,"item_class_id":9,"reasons":["obsolete_item_class:9","no_held_acquisition_source"],"label":"unconfirmed DB2 item link, no acquisition source"}]}`,
			Rank:        "normal",
			Layer:       "client",
			TargetBuild: "1.60.1.71619",
			Source:      oracle2.SpellLearnedFromItemsSource,
		},
		{
			Kind: "item", EntityID: "3090", Property: "name",
			ValueJSON: `"Tome of Frostbolt"`, Rank: "normal", Layer: "client", TargetBuild: "1.60.1.71619",
		},
	}
	sq := fakeSpellLearnQuerier{stmts: unconfirmedOnly}
	fields := map[string]any{}
	attachSectionLearnedFrom(context.Background(), sq, "116", unconfirmedOnly, fields)
	if rows, ok := fields["learned_from_items"].([]map[string]any); !ok || len(rows) != 0 {
		t.Fatalf("source-less item 3090 must not emit learned_from_items rows: %#v", fields["learned_from_items"])
	}
	if fields["learned_from_items_total"].(int) != 0 {
		t.Fatalf("learned_from_items_total = %v, want 0 for source-less 3090", fields["learned_from_items_total"])
	}
	note, ok := fields["learned_from_items_unconfirmed"].(map[string]any)
	if !ok || note["rule"] != "item-learn-availability-gate-v1.6" {
		t.Fatalf("missing structured unconfirmed provenance note: %#v", fields["learned_from_items_unconfirmed"])
	}

	// Source-backed item (the post-gate shape) still emits its row.
	backed := []oracle2.StatementRow{
		{
			Kind: "spell", EntityID: "900", Property: "learned_from_items",
			ValueJSON:   `[{"item_id":4000,"required_level":4,"icon_id":133739,"item_effect_id":9001}]`,
			Rank:        "normal",
			Layer:       "client",
			TargetBuild: "1.60.1.71619",
			Source:      oracle2.SpellLearnedFromItemsSource,
		},
		{
			Kind: "item", EntityID: "4000", Property: "name",
			ValueJSON: `"Source-Backed Tome"`, Rank: "normal", Layer: "client", TargetBuild: "1.60.1.71619",
		},
	}
	sq2 := fakeSpellLearnQuerier{stmts: backed}
	fields2 := map[string]any{}
	attachSectionLearnedFrom(context.Background(), sq2, "900", backed[:1], fields2)
	total, ok := fields2["learned_from_items_total"].(int)
	if !ok || total != 1 {
		t.Fatalf("source-backed learned_from_items_total = %v, want 1", fields2["learned_from_items_total"])
	}
	rows, ok := fields2["learned_from_items"].([]map[string]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("source-backed learned_from_items = %#v, want 1 row", fields2["learned_from_items"])
	}
	r := rows[0]
	if r["item_id"].(int64) != 4000 || r["item_name"] != "Source-Backed Tome" || r["href"] != "/items/4000" ||
		r["required_level"].(int64) != 4 || r["icon_id"].(int64) != 133739 ||
		r["source_layer"] != "client" || r["source_build"] != "1.60.1.71619" {
		t.Fatalf("unexpected learned_from_items row: %#v", r)
	}
	if p, _ := r["provenance"].(string); p != "client:ItemXItemEffect+ItemEffect.TriggerType=6 (build 1.60.1.71619)" {
		t.Fatalf("provenance = %q", p)
	}

	// No statement -> honest empty [] and 0 (never omitted/fabricated).
	empty := map[string]any{}
	attachSectionLearnedFrom(context.Background(), sq, "999", nil, empty)
	if rows, ok := empty["learned_from_items"].([]map[string]any); !ok || len(rows) != 0 {
		t.Fatalf("empty learned_from_items = %#v", empty["learned_from_items"])
	}
	if empty["learned_from_items_total"].(int) != 0 {
		t.Fatalf("empty learned_from_items_total = %v", empty["learned_from_items_total"])
	}
}

func TestSectionTaughtByDedupesAcrossLayersAndAddsLocations(t *testing.T) {
	stmts := []oracle2.StatementRow{
		{
			Kind: "trainer_service", EntityID: "116", Property: "trainers",
			ValueJSON:   `[{"npc_id":3047,"level":0,"rank_text":"Rank 1","costs":{"6":90}},{"npc_id":4568,"level":40,"rank_text":"Rank 1","costs":{"6":90}}]`,
			Rank:        "normal",
			Layer:       "world:eglink",
			TargetBuild: "1.60.1.71542",
			Source:      "world:eglink trainers.json",
		},
		{
			Kind: "trainer_service", EntityID: "116", Property: "trainers",
			ValueJSON:   `[{"npc_id":3047,"level":4,"rank_text":"Rank 1","costs":{"copper":100}}]`,
			Rank:        "normal",
			Layer:       "annot:test-other-layer",
			TargetBuild: "1.60.1.71542",
			Source:      "other",
		},
		{Kind: "npc", EntityID: "3047", Property: "name", ValueJSON: `"Archmage Shymm"`, Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.69893"},
		{Kind: "npc", EntityID: "3047", Property: "zone", ValueJSON: `1638`, Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.69893"},
		{Kind: "npc_spawn", EntityID: "3047", Property: "points", ValueJSON: `[{"x":22.76,"y":14.53,"map":1638}]`, Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.69893"},
		{Kind: "zone", EntityID: "1638", Property: "name", ValueJSON: `"Orgrimmar"`, Rank: "normal", Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "npc", EntityID: "4568", Property: "name", ValueJSON: `"Anastasia Hartwell"`, Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.69893"},
		{Kind: "npc", EntityID: "4568", Property: "zone", ValueJSON: `1497`, Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.69893"},
		{Kind: "zone", EntityID: "1497", Property: "name", ValueJSON: `"Undercity"`, Rank: "normal", Layer: "client", TargetBuild: "1.60.1.71619"},
	}
	sq := fakeSpellLearnQuerier{stmts: stmts}
	fields := map[string]any{}
	attachSectionTaughtBy(context.Background(), sq, "116", nil, fields)
	rows, ok := fields["taught_by"].([]map[string]any)
	if !ok || len(rows) != 2 {
		t.Fatalf("taught_by = %#v (want 2 deduped rows)", fields["taught_by"])
	}
	if fields["taught_by_total"].(int) != 2 {
		t.Fatalf("taught_by_total = %v, want 2", fields["taught_by_total"])
	}
	r0 := rows[0]
	if r0["npc_id"].(int64) != 3047 || r0["source_layer"] != "world:eglink" || r0["source_build"] != "1.60.1.71542" {
		t.Fatalf("row0 provenance wrong: %#v", r0)
	}
	if r0["location_status"] != "held" || r0["zone_name"] != "Orgrimmar" || r0["zone_href"] != "/zones/1638" {
		t.Fatalf("row0 zone wrong: %#v", r0)
	}
	if r0["coords_text"] != "22.8%, 14.5%" || r0["x_pct"].(float64) != 22.76 {
		t.Fatalf("row0 coords wrong: %#v", r0)
	}
	r1 := rows[1]
	if r1["npc_id"].(int64) != 4568 || r1["zone_name"] != "Undercity" {
		t.Fatalf("row1 zone wrong: %#v", r1)
	}
	if _, hasCoords := r1["coords_text"]; hasCoords {
		t.Fatalf("row1 must omit unheld coords: %#v", r1)
	}
	if r1["location_status"] != "held" {
		t.Fatalf("row1 location_status = %v, want held (zone name held)", r1["location_status"])
	}
}
