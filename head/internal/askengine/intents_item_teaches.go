package askengine

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Deterministic item.teaches handlers: "what item teaches <spell>" and
// "what does item <item> teach?". Data is read from the held PG statements only
// (annot:foreverfraddons item.recipe_teaches + kept spell.learned_from_items);
// no LLM, no Wowhead, no guessed relation.

const (
	itemTeachLayer             = "annot:foreverfraddons"
	itemTeachBuild             = "1.60.1.71542"
	itemTeachSliceBuild        = "2026-12-29"
	itemTeachSource            = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe.i"
	itemTeachCorroborationText = "all spell_ids verified in client ItemEffect TriggerType=6 on 1.60.1.71619"
)

// itemTeachSnapshot is the held item-teach index (both directions derived in
// memory: recipe-book links + kept learned_from_items edges).
type itemTeachSnapshot struct {
	RecipeByItem map[int64]oracle2.HeldRecipeTeach
	LearnByItem  map[int64][]oracle2.SpellLearnEdge
}

// itemTeachProvider is the optional store extension used by the live
// Oracle2Store (and hermetic test stores) to expose the item-teach index.
type itemTeachProvider interface {
	ItemTeachSnapshot(ctx context.Context) (*itemTeachSnapshot, error)
}

// loadItemTeachSnapshot reads the held item-teach index from the store. Returns
// nil when no provider is available (caller answers with an honest
// unavailable state, never a fabricated link). The live Oracle2Store serves
// targeted PG sidecar lookups instead (see handlers) and is not a provider.
func loadItemTeachSnapshot(ctx context.Context, store Store) *itemTeachSnapshot {
	if p, ok := store.(itemTeachProvider); ok {
		if snap, err := p.ItemTeachSnapshot(ctx); err == nil && snap != nil {
			return snap
		}
	}
	return nil
}

// itemTeachItemIDsForSpell unions recipe-book links (recipe_teaches) with kept
// learned_from_items edges for one spell, sorted ascending.
func itemTeachItemIDsForSpell(snap *itemTeachSnapshot, spellID int64) []int64 {
	if snap == nil || spellID <= 0 {
		return nil
	}
	set := map[int64]bool{}
	for _, id := range oracle2.RecipeTeachItemIDsForSpell(snap.RecipeByItem, spellID) {
		if id > 0 {
			set[id] = true
		}
	}
	for itemID, edges := range snap.LearnByItem {
		if itemID <= 0 {
			continue
		}
		for _, e := range edges {
			if e.SpellID == spellID {
				set[itemID] = true
				break
			}
		}
	}
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// itemTeachSpellIDsForItem unions recipe-book links (recipe_teaches) with kept
// learned_from_items edges for one item, sorted ascending.
func itemTeachSpellIDsForItem(snap *itemTeachSnapshot, itemID int64) []int64 {
	if snap == nil || itemID <= 0 {
		return nil
	}
	set := map[int64]bool{}
	if rt, ok := snap.RecipeByItem[itemID]; ok {
		for _, sid := range rt.SpellIDs {
			if sid > 0 {
				set[sid] = true
			}
		}
	}
	for _, e := range snap.LearnByItem[itemID] {
		if e.SpellID > 0 {
			set[e.SpellID] = true
		}
	}
	out := make([]int64, 0, len(set))
	for sid := range set {
		out = append(out, sid)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// handleExpandItemTeachesSpell answers "what item teaches <spell>" /
// "which item teaches <spell>".
func handleExpandItemTeachesSpell(ctx context.Context, store Store, spellTarget string) Response {
	const intent = intentItemTeaches
	rec, cands, st := resolveExpandExact(ctx, store, "spell", strings.TrimSpace(spellTarget))
	if st == "ambiguous" {
		return Response{Status: "ambiguous", Intent: intent, Reason: "spell_ambiguous", Candidates: cands}
	}
	if st != "ok" || rec == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "spell_not_found"}
	}
	spellEnt := entityFromRecord(rec)
	ls := newLayerSet()
	fields := map[string]any{
		"spell_id":      rec.ID,
		"spell_name":    rec.Name,
		"attribution":   oracle2.ForeverFraddonsAttribution,
		"corroboration": itemTeachCorroborationText,
		"layer":         itemTeachLayer,
		"build":         itemTeachBuild,
		"source":        itemTeachSource,
	}
	var itemIDs []int64
	if tq, ok := store.(interface {
		ItemTeachItemIDsForSpellPG(context.Context, int64) ([]int64, bool, error)
	}); ok {
		if ids, avail, err := tq.ItemTeachItemIDsForSpellPG(ctx, rec.ID); err == nil && avail {
			itemIDs = ids
			if itemIDs == nil {
				itemIDs = []int64{}
			}
		}
	}
	if itemIDs == nil {
		snap := loadItemTeachSnapshot(ctx, store)
		if snap == nil {
			fields["item_count"] = 0
			fields["message"] = "no held item teach link"
			return Response{
				Status: "partial", Intent: intent, Reason: "item_teach_layer_unavailable",
				Entity: &spellEnt, Fields: fields, Missing: []string{"item_teaches"},
			}
		}
		itemIDs = itemTeachItemIDsForSpell(snap, rec.ID)
	}
	if len(itemIDs) == 0 {
		fields["item_count"] = 0
		fields["message"] = "no held item teach link"
		return Response{
			Status: "not_found", Intent: intent, Reason: "no_item_teach_link",
			Entity: &spellEnt, Fields: fields,
		}
	}
	ls.add(itemTeachLayer, itemTeachBuild, itemTeachSource)
	entities := make([]Entity, 0, len(itemIDs))
	rows := make([]map[string]any, 0, len(itemIDs))
	for _, id := range itemIDs {
		name := ""
		if ir, err := store.GetRecord(ctx, "item", id); err == nil && ir != nil && strings.TrimSpace(ir.Name) != "" {
			name = strings.TrimSpace(ir.Name)
		}
		if name == "" {
			name = fmt.Sprintf("Item %d", id)
		}
		ent := Entity{Kind: "item", ID: id, Name: name, Href: kindHref("item", id)}
		entities = append(entities, ent)
		rows = append(rows, map[string]any{"item_id": id, "name": name, "href": ent.Href})
	}
	fields["item_count"] = len(itemIDs)
	fields["teaches_items"] = rows
	return Response{
		Status: "answered", Intent: intent,
		Entity: &spellEnt, Entities: entities,
		Fields: fields, Provenance: ls.provenance(), Layers: ls.refs(),
	}
}

// handleExpandItemWhatTeaches answers "what does item <name or id> teach?".
func handleExpandItemWhatTeaches(ctx context.Context, store Store, itemTarget string) Response {
	const intent = intentItemTeaches
	rec, cands, st := resolveExpandExact(ctx, store, "item", strings.TrimSpace(itemTarget))
	if st == "ambiguous" {
		return Response{Status: "ambiguous", Intent: intent, Reason: "item_ambiguous", Candidates: cands}
	}
	if st != "ok" || rec == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "item_not_found"}
	}
	itemEnt := entityFromRecord(rec)
	ls := newLayerSet()
	fields := map[string]any{
		"item_id":       rec.ID,
		"item_name":     rec.Name,
		"attribution":   oracle2.ForeverFraddonsAttribution,
		"corroboration": itemTeachCorroborationText,
		"layer":         itemTeachLayer,
		"build":         itemTeachBuild,
		"source":        itemTeachSource,
	}
	var spellIDs []int64
	if tq, ok := store.(interface {
		ItemTeachSpellIDsForItemPG(context.Context, int64) ([]int64, bool, error)
	}); ok {
		if ids, avail, err := tq.ItemTeachSpellIDsForItemPG(ctx, rec.ID); err == nil && avail {
			spellIDs = ids
			if spellIDs == nil {
				spellIDs = []int64{}
			}
		}
	}
	if spellIDs == nil {
		snap := loadItemTeachSnapshot(ctx, store)
		if snap == nil {
			fields["spell_count"] = 0
			fields["message"] = "no held item teach link"
			return Response{
				Status: "partial", Intent: intent, Reason: "item_teach_layer_unavailable",
				Entity: &itemEnt, Fields: fields, Missing: []string{"item_teaches"},
			}
		}
		spellIDs = itemTeachSpellIDsForItem(snap, rec.ID)
	}
	if len(spellIDs) == 0 {
		fields["spell_count"] = 0
		fields["message"] = "no held item teach link"
		return Response{
			Status: "not_found", Intent: intent, Reason: "no_item_teach_link",
			Entity: &itemEnt, Fields: fields,
		}
	}
	ls.add(itemTeachLayer, itemTeachBuild, itemTeachSource)
	rows := make([]map[string]any, 0, len(spellIDs))
	entities := make([]Entity, 0, len(spellIDs))
	for _, sid := range spellIDs {
		name := ""
		if sr, err := store.GetRecord(ctx, "spell", sid); err == nil && sr != nil && strings.TrimSpace(sr.Name) != "" {
			name = strings.TrimSpace(sr.Name)
		}
		if name == "" {
			name = fmt.Sprintf("Spell %d", sid)
		}
		ent := Entity{Kind: "spell", ID: sid, Name: name, Href: kindHref("spell", sid)}
		entities = append(entities, ent)
		rows = append(rows, map[string]any{"spell_id": sid, "name": name, "href": ent.Href})
	}
	fields["spell_count"] = len(rows)
	fields["teaches_spells"] = rows
	return Response{
		Status: "answered", Intent: intent,
		Entity: &itemEnt, Entities: entities,
		Fields: fields, Provenance: ls.provenance(), Layers: ls.refs(),
	}
}

func fieldRowList(v any) []map[string]any {
	switch t := v.(type) {
	case []map[string]any:
		return t
	case []any:
		out := make([]map[string]any, 0, len(t))
		for _, el := range t {
			if m, ok := el.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

func teachRowLinks(rows []map[string]any) string {
	parts := make([]string, 0, len(rows))
	for _, r := range rows {
		name := exStr(r["name"])
		href := exStr(r["href"])
		id := exIntDefault(r["item_id"], 0)
		if id == 0 {
			id = exIntDefault(r["spell_id"], 0)
		}
		if name == "" {
			name = fmt.Sprintf("Record %d", id)
		}
		if href == "" {
			href = fmt.Sprintf("#%d", id)
		}
		parts = append(parts, fmt.Sprintf("[%s] (%s)", name, href))
	}
	return strings.Join(parts, ", ")
}

// itemTeachesHeadline is the deterministic main/body projection for the
// item.teaches intent (JSON /api/v1/ask and HTML /ask share it).
func itemTeachesHeadline(resp Response) (string, string) {
	b := buildOf(resp)
	f := resp.Fields
	if f == nil {
		f = map[string]any{}
	}
	attr := exStr(f["attribution"])
	if attr == "" {
		attr = oracle2.ForeverFraddonsAttribution
	}
	corr := exStr(f["corroboration"])
	if corr == "" {
		corr = itemTeachCorroborationText
	}
	if resp.Status != "answered" {
		switch resp.Reason {
		case "spell_not_found":
			return "Spell not found in recorded data", fmt.Sprintf("No exact spell name or ID match was found in our recorded spell data (build %s).", b)
		case "item_not_found":
			return "Item not found in recorded data", fmt.Sprintf("No exact item name or ID match was found in our recorded item data (build %s).", b)
		case "spell_ambiguous":
			return "Multiple spells match that exact name", "Enter the numeric spell ID so the recipe-book teach lookup is unambiguous."
		case "item_ambiguous":
			return "Multiple items match that exact name", "Enter the numeric item ID so the teach lookup is unambiguous."
		}
		if _, spellTarget := f["spell_name"]; spellTarget {
			name, id := exStr(f["spell_name"]), exIntDefault(f["spell_id"], 0)
			main := fmt.Sprintf("No held item teach link for %s (#%d)", name, id)
			body := fmt.Sprintf("No held recipe-book or learned_from_items teach link names spell #%d (build %s); the measured result is no held item teach link. Held recipe-book teach links come from annot:foreverfraddons recipe.i (%s), each pair corroborated by client ItemEffect TriggerType=6 on 1.60.1.71619; zero-source non-crosschecked DB2 tome links are never claimed. This is a measured empty held set, not a claim that no item teaches it.", id, b, attr)
			return main, body
		}
		name, id := exStr(f["item_name"]), exIntDefault(f["item_id"], 0)
		main := fmt.Sprintf("No held item teach link for %s (#%d)", name, id)
		body := fmt.Sprintf("Item #%d has no held teach link in annot:foreverfraddons item.recipe_teaches or kept learned_from_items (build %s); the measured result is no held item teach link. Recipe-book links are only served when corroborated by client ItemEffect TriggerType=6; zero-source DB2 tome links (e.g. item 3090) are not rendered as teach sources, and no learn relation is invented.", id, b)
		return main, body
	}
	if _, spellTarget := f["spell_name"]; spellTarget {
		name, id := exStr(f["spell_name"]), exIntDefault(f["spell_id"], 0)
		rows := fieldRowList(f["teaches_items"])
		n := exIntDefault(f["item_count"], len(rows))
		main := fmt.Sprintf("%s (#%d): %d recipe-book item(s) teach this spell", name, id, n)
		body := fmt.Sprintf("Taught by %d held recipe-book item(s) per annot:foreverfraddons recipe.i (%s), each pair corroborated by first-party client ItemEffect TriggerType=6 on 1.60.1.71619: %s. Zero-source non-crosschecked DB2 tome links are never claimed.", n, attr, teachRowLinks(rows))
		return main, body
	}
	name, id := exStr(f["item_name"]), exIntDefault(f["item_id"], 0)
	rows := fieldRowList(f["teaches_spells"])
	n := exIntDefault(f["spell_count"], len(rows))
	main := fmt.Sprintf("%s (#%d) teaches %d spell(s)", name, id, n)
	body := fmt.Sprintf("Taught spells from annot:foreverfraddons recipe.i (%s), each pair corroborated by first-party client ItemEffect TriggerType=6 on 1.60.1.71619 (%s): %s. Zero-source non-crosschecked DB2 tome links are not rendered as teach sources.", attr, corr, teachRowLinks(rows))
	return main, body
}
