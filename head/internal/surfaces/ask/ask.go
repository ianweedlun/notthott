package ask

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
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

// AskViewModel holds template data for /ask.
type AskViewModel struct {
	Query      string
	HasResult  bool
	Resp       askengine.Response
	FieldPairs []FieldPair
}

func formatFieldVal(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%v", v)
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
		if len(resp.Fields) > 0 {
			keys := make([]string, 0, len(resp.Fields))
			for k := range resp.Fields {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				vm.FieldPairs = append(vm.FieldPairs, FieldPair{Key: k, Value: formatFieldVal(resp.Fields[k])})
			}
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
