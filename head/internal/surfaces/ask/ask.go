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
				if k == "givers" || k == "finishers" {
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
		}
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
