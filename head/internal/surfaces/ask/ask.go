package ask

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

type storeContextKey struct{}

// WithStore attaches a custom askengine.Store to ctx (for unit tests).
func WithStore(ctx context.Context, s askengine.Store) context.Context {
	return context.WithValue(ctx, storeContextKey{}, s)
}

func getStore(ctx context.Context) (askengine.Store, bool) {
	if s, ok := ctx.Value(storeContextKey{}).(askengine.Store); ok && s != nil {
		return s, true
	}
	return nil, false
}

// Routes exports the ask surface's HTTP routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/ask", Handler: handleAsk},
	}
}

// FieldPair is a sorted key-value pair for deterministic table rendering.
type FieldPair struct {
	Key   string
	Value string
}

// FieldLink is one linked record inside a field link group (givers/finishers).
type FieldLink struct {
	Href string
	Name string
}

// FieldLinkGroup renders record lists like givers/finishers as linked chips
// rather than raw JSON braces in the field table.
type FieldLinkGroup struct {
	Label string
	Links []FieldLink
}

// taughtFieldLinks converts item.teaches field rows (teaches_items /
// teaches_spells) into linked chips rather than raw JSON braces. items=true
// means each row names a recipe-book item (/items/<id>); otherwise a taught
// spell (/spells/<id>).
func teachFieldLinks(v any, items bool) []FieldLink {
	var rows []map[string]any
	switch t := v.(type) {
	case []map[string]any:
		rows = t
	case []any:
		for _, el := range t {
			if m, ok := el.(map[string]any); ok {
				rows = append(rows, m)
			}
		}
	}
	out := make([]FieldLink, 0, len(rows))
	for _, m := range rows {
		id := int64(0)
		keys := []string{"spell_id"}
		prefix := "/spells/%d"
		if items {
			keys = []string{"item_id"}
			prefix = "/items/%d"
		}
		for _, k := range keys {
			switch t := m[k].(type) {
			case int64:
				id = t
			case int:
				id = int64(t)
			case float64:
				id = int64(t)
			}
		}
		if id <= 0 {
			continue
		}
		href := strings.TrimSpace(fmt.Sprintf("%v", m["href"]))
		if href == "" || href == "<nil>" {
			href = fmt.Sprintf(prefix, id)
		}
		name := strings.TrimSpace(fmt.Sprintf("%v", m["name"]))
		if name == "" || name == "<nil>" {
			name = fmt.Sprintf("Record #%d", id)
		}
		out = append(out, FieldLink{Href: href, Name: name})
	}
	return out
}

// learnedFromItemLinks converts learned_from_items field rows (client
// item-taught spell sources) into item links (/items/<id>) with the item name.
func learnedFromItemLinks(v any) []FieldLink {
	var rows []map[string]any
	switch t := v.(type) {
	case []map[string]any:
		rows = append(rows, t...)
	case []any:
		for _, el := range t {
			if m, ok := el.(map[string]any); ok {
				rows = append(rows, m)
			}
		}
	}
	out := make([]FieldLink, 0, len(rows))
	for _, m := range rows {
		id := int64(0)
		switch t := m["item_id"].(type) {
		case int64:
			id = t
		case int:
			id = int64(t)
		case float64:
			id = int64(t)
		}
		if id <= 0 {
			continue
		}
		href := strings.TrimSpace(fmt.Sprintf("%v", m["href"]))
		if href == "" || href == "<nil>" {
			href = fmt.Sprintf("/items/%d", id)
		}
		name := ""
		for _, k := range []string{"name", "item_name"} {
			if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
				name = strings.TrimSpace(s)
				break
			}
		}
		if name == "" {
			name = fmt.Sprintf("Item %d", id)
		}
		out = append(out, FieldLink{Href: href, Name: name})
	}
	return out
}

// AskViewModel holds template data for /ask.
type AskViewModel struct {
	Query            string
	HasResult        bool
	Resp             askengine.Response
	FieldPairs       []FieldPair
	DetailFieldPairs []FieldPair
	LinkGroups       []FieldLinkGroup
	Main             string
	Body             string
	ViewHTML         string
	// ProvenanceNotes carries raw attribution/body text and per-row layer
	// labels that the HTML view suppresses from the readable answer and
	// discloses once inside the "Where this came from" drawer.
	ProvenanceNotes []string
}

func bespokeViewMode(mode string) bool {
	switch mode {
	case "quest_rewards", "quest_money", "zone_level", "npc_quests", "quest_prereq", "zone_npcs":
		return true
	}
	return false
}

func fieldRefIDs(v any) ([]int64, string) {
	var list []any
	switch x := v.(type) {
	case []any:
		list = x
	case []map[string]any:
		for _, m := range x {
			list = append(list, m)
		}
	default:
		return nil, ""
	}
	var ids []int64
	kindHint := ""
	for _, el := range list {
		m, ok := el.(map[string]any)
		if !ok {
			continue
		}
		var id int64
		switch n := m["id"].(type) {
		case int64:
			id = n
		case float64:
			id = int64(n)
		case int:
			id = int64(n)
		}
		if id <= 0 {
			continue
		}
		ids = append(ids, id)
		if k, ok := m["kind"].(string); ok {
			kindHint = k
		}
	}
	return ids, kindHint
}

// giverFieldLinks converts a givers field (list of {"id","kind","name"} maps)
// into linked chips using each entry's own kind and resolved name. Entries
// without a committed name fall back to a record lookup, then "<kind> #id".
func giverFieldLinks(ctx context.Context, store askengine.Store, v any) []FieldLink {
	groups := giverFieldGroups(ctx, store, v)
	var out []FieldLink
	for _, g := range groups {
		out = append(out, g.Links...)
	}
	return out
}

// giverFieldGroups converts a givers field (list of {"id","kind","name"} maps)
// into calm link groups: NPC givers under "givers" (Given by) and object/item
// starters under "quest_starters" (Started by). Entries without a committed
// name fall back to a record lookup, then "<kind> #id". The visible link set
// and order match giverFieldLinks (cap 12).
func giverFieldGroups(ctx context.Context, store askengine.Store, v any) []FieldLinkGroup {
	var list []any
	switch x := v.(type) {
	case []any:
		list = x
	case []map[string]any:
		for _, m := range x {
			list = append(list, m)
		}
	default:
		return nil
	}
	var npcLinks, starterLinks []FieldLink
	for i, el := range list {
		if i >= 12 {
			break
		}
		m, ok := el.(map[string]any)
		if !ok {
			continue
		}
		var id int64
		switch n := m["id"].(type) {
		case int64:
			id = n
		case float64:
			id = int64(n)
		case int:
			id = int64(n)
		}
		if id <= 0 {
			continue
		}
		kind := ""
		if s, ok := m["kind"].(string); ok {
			kind = strings.TrimSpace(s)
		}
		if kind == "" {
			kind = "npc"
		}
		name := ""
		if s, ok := m["name"].(string); ok {
			name = strings.TrimSpace(s)
		}
		if name == "" && store != nil {
			if rec, err := store.GetRecord(ctx, kind, id); err == nil && rec != nil && strings.TrimSpace(rec.Name) != "" {
				name = strings.TrimSpace(rec.Name)
			}
		}
		if name == "" {
			name = fmt.Sprintf("%s #%d", kind, id)
		}
		link := FieldLink{Href: recordHrefForKind(kind, id), Name: name}
		if kind == "npc" {
			npcLinks = append(npcLinks, link)
		} else {
			starterLinks = append(starterLinks, link)
		}
	}
	var groups []FieldLinkGroup
	if len(npcLinks) > 0 {
		groups = append(groups, FieldLinkGroup{Label: "givers", Links: npcLinks})
	}
	if len(starterLinks) > 0 {
		groups = append(groups, FieldLinkGroup{Label: "quest_starters", Links: starterLinks})
	}
	return groups
}

func recordHrefForKind(kind string, id int64) string {
	switch kind {
	case "npc":
		return fmt.Sprintf("/npcs/%d", id)
	case "item":
		return fmt.Sprintf("/items/%d", id)
	case "quest":
		return fmt.Sprintf("/quests/%d", id)
	case "spell":
		return fmt.Sprintf("/spells/%d", id)
	case "object":
		return fmt.Sprintf("/objects/%d", id)
	default:
		return fmt.Sprintf("/npcs/%d", id)
	}
}

// formatFieldVal renders one field value deterministically: plain strings pass
// through, everything else is canonical JSON (encoding/json sorts map keys and
// dereferences pointers) so no Go map syntax or heap pointer ever reaches HTML.
func formatFieldVal(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// finalizeAskPresentation applies HTML-only presentation cleanups to a
// populated view model: machine/aggregate primary field pairs move into the
// provenance drawer, and suppressed body / per-row provenance labels are
// collected once for the same drawer. resp.Fields and resp.Body (the JSON API
// surface) are never mutated.
func finalizeAskPresentation(vm *AskViewModel) {
	if vm.Resp.View != nil {
		vm.FieldPairs, vm.DetailFieldPairs = tidyNPCDropPrimaryPairs(vm.Resp.View.Mode, vm.FieldPairs, vm.DetailFieldPairs)
	}
	vm.FieldPairs, vm.DetailFieldPairs = filterAskMachinePairs(vm.FieldPairs, vm.DetailFieldPairs)
	if b := strings.TrimSpace(vm.Body); b != "" {
		if redundantBodyWithView(*vm) || cleanDisplayBody(*vm) != b {
			vm.ProvenanceNotes = append(vm.ProvenanceNotes, b)
		}
	}
	vm.ProvenanceNotes = append(vm.ProvenanceNotes, viewRowProvenanceNotes(vm.Resp.View)...)
	vm.ProvenanceNotes = append(vm.ProvenanceNotes, mapViewProvenanceNotes(vm.Resp.View)...)
	vm.ProvenanceNotes = append(vm.ProvenanceNotes, areaViewProvenanceNotes(vm.Resp.View)...)
}

func handleAsk(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	store, ok := getStore(ctx)
	var buildMeta oracle2.BuildMeta
	if !ok {
		pool := platform.PoolFromContext(ctx)
		if pool != nil {
			store = askengine.NewOracle2Store(pool)
			buildMeta, _ = oracle2.QueryBuildMeta(ctx, pool)
		}
	}

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	vm := AskViewModel{Query: q}
	if q != "" && store != nil {
		resp := askengine.Ask(ctx, store, q, nil)
		vm.HasResult = true
		vm.Resp = resp
		vm.Main, vm.Body = askengine.Headline(resp)
		vm.ViewHTML = renderAskView(resp.View)
		if resp.View != nil && (bespokeViewMode(resp.View.Mode) || (resp.View.Kind == "dungeon_level" && resp.View.Mode == "")) {
			vm.ViewHTML = ""
		}
		if len(resp.Fields) > 0 && !(resp.View != nil && bespokeViewMode(resp.View.Mode)) {
			keys := make([]string, 0, len(resp.Fields))
			for k := range resp.Fields {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			linkKeys := map[string]bool{}
			for _, k := range keys {
				if k == "learned_from_items" || k == "learned_from_items_total" {
					// Tier-0 client item-taught sources render as linked item
					// chips (e.g. [Tome of Frostbolt] → /items/3090), never raw
					// JSON braces; the total is carried by the API fields.
					linkKeys[k] = true
					if k == "learned_from_items" {
						if links := learnedFromItemLinks(resp.Fields[k]); len(links) > 0 {
							vm.LinkGroups = append(vm.LinkGroups, FieldLinkGroup{Label: k, Links: links})
						}
					}
					continue
				}
				if k == "givers" {
					// Per-element kind: quest.givers entries carry real
					// {"id","kind","name"} (npc/item/object); legacy quest.fact
					// givers entries fall back to record lookup then "<kind> #id".
					if groups := giverFieldGroups(ctx, store, resp.Fields[k]); len(groups) > 0 {
						linkKeys[k] = true
						vm.LinkGroups = append(vm.LinkGroups, groups...)
						continue
					}
				}
				if strings.HasPrefix(k, "giver_") {
					// Helper totals (giver_total, giver_npc_total, ...) stay in
					// the provenance drawer, never as primary fact rows.
					linkKeys[k] = true
					continue
				}
				if k == "finishers" {
					if ids, kindHint := fieldRefIDs(resp.Fields[k]); len(ids) > 0 {
						linkKeys[k] = true
						lg := FieldLinkGroup{Label: k}
						for i, id := range ids {
							if i >= 12 {
								break
							}
							name := fmt.Sprintf("Record #%d", id)
							if kindHint == "npc" || kindHint == "" {
								name = fmt.Sprintf("NPC #%d", id)
							}
							if store != nil && (kindHint == "npc" || kindHint == "") && i < 6 {
								if rec, err := store.GetRecord(ctx, "npc", id); err == nil && rec != nil && rec.Name != "" {
									name = rec.Name
								}
							}
							lg.Links = append(lg.Links, FieldLink{Href: recordHrefForKind(kindHint, id), Name: name})
						}
						vm.LinkGroups = append(vm.LinkGroups, lg)
						continue
					}
				}
				if k == "teaches_items" || k == "teaches_spells" {
					linkKeys[k] = true
					if links := teachFieldLinks(resp.Fields[k], k == "teaches_items"); len(links) > 0 {
						vm.LinkGroups = append(vm.LinkGroups, FieldLinkGroup{Label: k, Links: links})
					}
					continue
				}
			}
			fieldsForDisplay := resp.Fields
			if resp.Intent == "spell.fact" && resp.Entity != nil && resp.Entity.Kind == "spell" {
				fieldsForDisplay = make(map[string]any, len(resp.Fields))
				for k, v := range resp.Fields {
					fieldsForDisplay[k] = v
				}
			}
			vm.FieldPairs, vm.DetailFieldPairs = partitionFieldPairs(fieldsForDisplay, linkKeys)
			if resp.Intent == "spell.fact" && resp.Entity != nil && resp.Entity.Kind == "spell" {
				for _, f := range []string{"description", "aura_description"} {
					raw, ok := resp.Fields[f].(string)
					if !ok || strings.TrimSpace(raw) == "" {
						continue
					}
					disp := records.FormatSpellDescriptionDisplay(raw)
					for i := range vm.FieldPairs {
						if vm.FieldPairs[i].Key == f {
							vm.FieldPairs[i].Value = disp
						}
					}
					if strings.Contains(raw, "$") {
						label := strings.ReplaceAll(f, "_", " ")
						vm.DetailFieldPairs = append(vm.DetailFieldPairs, FieldPair{
							Key:   "raw " + label + " template (provenance)",
							Value: raw,
						})
					}
				}
			}
			vm.FieldPairs, vm.DetailFieldPairs = filterRedundantPrimaryPairs(resp.Intent, vm.FieldPairs, vm.DetailFieldPairs)
			npcDropMode := ""
			if resp.View != nil {
				npcDropMode = resp.View.Mode
			}
			vm.FieldPairs, vm.DetailFieldPairs = tidyNPCDropPrimaryPairs(npcDropMode, vm.FieldPairs, vm.DetailFieldPairs)
		}
		finalizeAskPresentation(&vm)
		if buildMeta.TargetBuild == "" {
			buildMeta.TargetBuild = resp.Build
		}
	}

	if strings.EqualFold(r.Header.Get("HX-Request"), "true") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := AskResult(vm).Render(ctx, w); err != nil {
			http.Error(w, "render error", http.StatusInternalServerError)
		}
		return
	}

	title := "Ask"
	if q != "" {
		title = "Ask: " + q
	}
	meta := render.PageMeta{
		Title:          title,
		Build:          buildMeta.TargetBuild,
		StatementCount: buildMeta.StatementCount,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := AskPage(meta, vm).Render(ctx, w); err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
	}
}
