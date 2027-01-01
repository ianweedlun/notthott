package pgcanonpromote

import (
	"strings"
	"testing"
)

func TestItemScopedRecipesExact(t *testing.T) {
	type want struct {
		kind     string
		property string
		source   string
	}
	wants := map[string]want{
		"client:item:allowable_class":    {"item", "allowable_class", "client:ItemSparse.AllowableClass"},
		"client:item:buy_price":          {"item", "buy_price", "client"},
		"client:item:icon_id":            {"item", "icon_id", "client"},
		"client:item:inventory_type":     {"item", "inventory_type", "client"},
		"client:item:item_level":         {"item", "item_level", "client"},
		"client:item:name":               {"item", "name", "client"},
		"client:item:quality":            {"item", "quality", "client"},
		"client:item:required_level":     {"item", "required_level", "client"},
		"client:item:sell_price":         {"item", "sell_price", "client"},
		"client:item_detail:class_id":    {"item_detail", "class_id", "client:Item.ClassID"},
		"client:item_detail:description": {"item_detail", "description", "client:ItemSparse.Description_lang"},
		"client:item_detail:subclass_id": {"item_detail", "subclass_id", "client:Item.SubclassID"},
	}
	if len(wants) != 12 {
		t.Fatalf("want table len=%d want 12", len(wants))
	}
	for id, w := range wants {
		r, ok := ScopedRecipeFor(id)
		if !ok {
			t.Fatalf("missing %s", id)
		}
		if r.ScopeID != id || r.Layer != "client" || r.Kind != w.kind || r.Property != w.property ||
			r.OriginKey != "client-db2-item-base" || r.Source != w.source || r.EmitReference {
			t.Errorf("%s recipe=%+v want kind=%s property=%s source=%s", id, r, w.kind, w.property, w.source)
		}
		for _, sub := range []string{
			"'client-db2-item-base'",
			"'" + w.source + "'",
			"'" + w.kind + ":'",
			"'" + w.kind + "'::text AS kind",
			"sa.kind = '" + w.kind + "'",
			"sa.property = '" + w.property + "'",
			"public.entities e WHERE e.kind = '" + w.kind + "'",
			"public.statement_assertions sa",
			"'1.60.1.71619'::text AS target_build",
		} {
			if !strings.Contains(r.Select, sub) {
				t.Errorf("%s Select missing %q:\n%s", id, sub, r.Select)
			}
		}
		// item guid prefix must not accidentally be item_detail and vice versa.
		if w.kind == "item" && strings.Contains(r.Select, "'item_detail:'") {
			t.Errorf("%s Select has item_detail guid prefix", id)
		}
		if w.kind == "item_detail" && !strings.Contains(r.Select, "'item_detail:' || sa.entity_id || ':"+w.property+":1'") {
			t.Errorf("%s Select guid not item_detail-prefixed", id)
		}
	}
}

func TestParseScopesMixedItemAndSpell(t *testing.T) {
	got, err := ParseScopes("client:spell:name,client:item:name,client:item_detail:class_id,client:spell:name,client:item:name")
	if err != nil {
		t.Fatal(err)
	}
	want := "client:item:name,client:item_detail:class_id,client:spell:name"
	if strings.Join(got, ",") != want {
		t.Fatalf("got %v want %s", got, want)
	}
	all12, err := ParseScopes("client:item:allowable_class,client:item:buy_price,client:item:icon_id,client:item:inventory_type,client:item:item_level,client:item:name,client:item:quality,client:item:required_level,client:item:sell_price,client:item_detail:class_id,client:item_detail:description,client:item_detail:subclass_id")
	if err != nil {
		t.Fatal(err)
	}
	if len(all12) != 12 {
		t.Fatalf("12-scope parse len=%d", len(all12))
	}
	for _, s := range []string{"client:item:power_cost", "client:item_detail:name", "client:item:bogus", "client:item_detail:icon_id"} {
		if _, err := ParseScopes(s); err == nil {
			t.Errorf("ParseScopes(%q) accepted", s)
		}
		if _, err := ValidateScopes([]string{s}); err == nil {
			t.Errorf("ValidateScopes(%q) accepted", s)
		}
	}
}
