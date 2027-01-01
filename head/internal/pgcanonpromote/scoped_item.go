package pgcanonpromote

func itemScopedSelect(kind, property, source string) string {
	return `SELECT
  '` + kind + `:' || sa.entity_id || ':` + property + `:1' AS guid,
  '` + kind + `'::text AS kind,
  sa.entity_id,
  '` + property + `'::text AS property,
  sa.value_json,
  'normal'::text AS rank,
  'client'::text AS layer,
  '` + source + `'::text AS source,
  NULL::text AS source_commit,
  '1.60.1.71619'::text AS target_build,
  NULL::text AS retrieved_at
FROM public.statement_assertions sa
WHERE sa.origin_key = 'client-db2-item-base'
  AND sa.layer = 'client' AND sa.kind = '` + kind + `' AND sa.property = '` + property + `'
  AND sa.snapshot_id = (SELECT s.snapshot_id FROM public.source_snapshots s WHERE s.origin_key = 'client-db2-item-base' ORDER BY s.snapshot_id DESC LIMIT 1)
  AND EXISTS (SELECT 1 FROM public.entities e WHERE e.kind = '` + kind + `' AND e.id = sa.entity_id)`
}

var itemScopedRecipes = map[string]ScopedRecipe{
	"client:item:allowable_class": {
		ScopeID:       "client:item:allowable_class",
		Layer:         "client",
		Kind:          "item",
		Property:      "allowable_class",
		OriginKey:     "client-db2-item-base",
		Source:        "client:ItemSparse.AllowableClass",
		EmitReference: false,
		Select:        itemScopedSelect("item", "allowable_class", "client:ItemSparse.AllowableClass"),
	},
	"client:item:buy_price": {
		ScopeID:       "client:item:buy_price",
		Layer:         "client",
		Kind:          "item",
		Property:      "buy_price",
		OriginKey:     "client-db2-item-base",
		Source:        "client",
		EmitReference: false,
		Select:        itemScopedSelect("item", "buy_price", "client"),
	},
	"client:item:icon_id": {
		ScopeID:       "client:item:icon_id",
		Layer:         "client",
		Kind:          "item",
		Property:      "icon_id",
		OriginKey:     "client-db2-item-base",
		Source:        "client",
		EmitReference: false,
		Select:        itemScopedSelect("item", "icon_id", "client"),
	},
	"client:item:inventory_type": {
		ScopeID:       "client:item:inventory_type",
		Layer:         "client",
		Kind:          "item",
		Property:      "inventory_type",
		OriginKey:     "client-db2-item-base",
		Source:        "client",
		EmitReference: false,
		Select:        itemScopedSelect("item", "inventory_type", "client"),
	},
	"client:item:item_level": {
		ScopeID:       "client:item:item_level",
		Layer:         "client",
		Kind:          "item",
		Property:      "item_level",
		OriginKey:     "client-db2-item-base",
		Source:        "client",
		EmitReference: false,
		Select:        itemScopedSelect("item", "item_level", "client"),
	},
	"client:item:name": {
		ScopeID:       "client:item:name",
		Layer:         "client",
		Kind:          "item",
		Property:      "name",
		OriginKey:     "client-db2-item-base",
		Source:        "client",
		EmitReference: false,
		Select:        itemScopedSelect("item", "name", "client"),
	},
	"client:item:quality": {
		ScopeID:       "client:item:quality",
		Layer:         "client",
		Kind:          "item",
		Property:      "quality",
		OriginKey:     "client-db2-item-base",
		Source:        "client",
		EmitReference: false,
		Select:        itemScopedSelect("item", "quality", "client"),
	},
	"client:item:required_level": {
		ScopeID:       "client:item:required_level",
		Layer:         "client",
		Kind:          "item",
		Property:      "required_level",
		OriginKey:     "client-db2-item-base",
		Source:        "client",
		EmitReference: false,
		Select:        itemScopedSelect("item", "required_level", "client"),
	},
	"client:item:sell_price": {
		ScopeID:       "client:item:sell_price",
		Layer:         "client",
		Kind:          "item",
		Property:      "sell_price",
		OriginKey:     "client-db2-item-base",
		Source:        "client",
		EmitReference: false,
		Select:        itemScopedSelect("item", "sell_price", "client"),
	},
	"client:item_detail:class_id": {
		ScopeID:       "client:item_detail:class_id",
		Layer:         "client",
		Kind:          "item_detail",
		Property:      "class_id",
		OriginKey:     "client-db2-item-base",
		Source:        "client:Item.ClassID",
		EmitReference: false,
		Select:        itemScopedSelect("item_detail", "class_id", "client:Item.ClassID"),
	},
	"client:item_detail:description": {
		ScopeID:       "client:item_detail:description",
		Layer:         "client",
		Kind:          "item_detail",
		Property:      "description",
		OriginKey:     "client-db2-item-base",
		Source:        "client:ItemSparse.Description_lang",
		EmitReference: false,
		Select:        itemScopedSelect("item_detail", "description", "client:ItemSparse.Description_lang"),
	},
	"client:item_detail:subclass_id": {
		ScopeID:       "client:item_detail:subclass_id",
		Layer:         "client",
		Kind:          "item_detail",
		Property:      "subclass_id",
		OriginKey:     "client-db2-item-base",
		Source:        "client:Item.SubclassID",
		EmitReference: false,
		Select:        itemScopedSelect("item_detail", "subclass_id", "client:Item.SubclassID"),
	},
}

func init() {
	for id, r := range itemScopedRecipes {
		scopedRecipesByID[id] = r
	}
}
