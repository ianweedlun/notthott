package pgcanonpromote

import (
	"strings"
	"testing"
)

func TestRegisteredScopesExact(t *testing.T) {
	want := []string{
		"client:item:allowable_class",
		"client:item:buy_price",
		"client:item:icon_id",
		"client:item:inventory_type",
		"client:item:item_level",
		"client:item:name",
		"client:item:quality",
		"client:item:required_level",
		"client:item:sell_price",
		"client:item_detail:class_id",
		"client:item_detail:description",
		"client:item_detail:subclass_id",
		"client:spell:aura_description",
		"client:spell:cast_time_ms",
		"client:spell:cooldown_ms",
		"client:spell:description",
		"client:spell:duration_ms",
		"client:spell:gcd_ms",
		"client:spell:icon_id",
		"client:spell:name",
		"client:spell:range_max_yards",
		"client:spell:range_min_yards",
		"client:spell:subtext",
	}
	got := RegisteredScopes()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("RegisteredScopes=%v want %v", got, want)
	}
	sources := map[string]string{
		"client:spell:name":             "client:SpellName.Name_lang",
		"client:spell:subtext":          "client:Spell.NameSubtext_lang",
		"client:spell:description":      "client:Spell.Description_lang",
		"client:spell:aura_description": "client:Spell.AuraDescription_lang",
		"client:spell:icon_id":          "client:SpellMisc.SpellIconFileDataID",
		"client:spell:cast_time_ms":     "client:SpellCastTimes.Base",
		"client:spell:range_min_yards":  "client:SpellRange.RangeMin_0",
		"client:spell:range_max_yards":  "client:SpellRange.RangeMax_0",
		"client:spell:duration_ms":      "client:SpellDuration.Duration",
		"client:spell:cooldown_ms":      "client:SpellCooldowns.RecoveryTime",
		"client:spell:gcd_ms":           "client:SpellCooldowns.StartRecoveryTime",
	}
	for id, src := range sources {
		r, ok := ScopedRecipeFor(id)
		if !ok {
			t.Fatalf("missing %s", id)
		}
		if r.Layer != "client" || r.Kind != "spell" || r.OriginKey != "client-db2-spell-base" || r.Source != src || r.EmitReference {
			t.Errorf("%s recipe=%+v", id, r)
		}
		if !strings.Contains(r.Select, "'"+src+"'") || !strings.Contains(r.Select, "statement_assertions") {
			t.Errorf("%s select missing source/assertions", id)
		}
	}
	if len(scopedRecipesByID) != 23 {
		t.Errorf("recipe count=%d want 23", len(scopedRecipesByID))
	}
	// C1 layers unchanged.
	if len(RegisteredLayers()) != 4 {
		t.Errorf("RegisteredLayers len=%d want 4", len(RegisteredLayers()))
	}
}

func TestParseScopes(t *testing.T) {
	got, err := ParseScopes("client:spell:name, client:spell:icon_id ,client:spell:name")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "client:spell:icon_id,client:spell:name" {
		t.Fatalf("got %v", got)
	}
	for _, s := range []string{"", " ", "client:spell:name,,client:spell:icon_id", "client:spell:bogus", "spell:name", "client:npc:name"} {
		if _, err := ParseScopes(s); err == nil {
			t.Errorf("ParseScopes(%q) accepted", s)
		}
	}
	if _, err := ValidateScopes(nil); err == nil {
		t.Error("ValidateScopes(nil) accepted")
	}
	if _, err := ValidateScopes([]string{"client:spell:power_cost"}); err == nil {
		t.Error("power_cost scope accepted")
	}
}
