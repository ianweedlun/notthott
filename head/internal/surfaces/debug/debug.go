package debug

import (
	"context"
	"net/http"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

// FieldQuerier abstracts provenance lookups for unit tests.
type FieldQuerier interface {
	QueryFieldProvenance(ctx context.Context, kind, entityID string) ([]oracle2.FieldRow, error)
}

type querierContextKey struct{}

// WithFieldQuerier attaches a custom FieldQuerier to ctx (for unit tests).
func WithFieldQuerier(ctx context.Context, q FieldQuerier) context.Context {
	return context.WithValue(ctx, querierContextKey{}, q)
}

func querierFromContext(ctx context.Context) FieldQuerier {
	if q, ok := ctx.Value(querierContextKey{}).(FieldQuerier); ok && q != nil {
		return q
	}
	return nil
}

// Routes exports the debug surface's HTTP routes.
func Routes() []platform.Route {
	return []platform.Route{
		{
			Method:  http.MethodGet,
			Pattern: "/debug/fields",
			Handler: handleDebugFields,
		},
	}
}

func handleDebugFields(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	entityID := r.URL.Query().Get("id")
	if kind == "" || entityID == "" {
		http.Error(w, "query params 'kind' and 'id' are required", http.StatusBadRequest)
		return
	}

	var rows []oracle2.FieldRow
	var err error
	if q := querierFromContext(r.Context()); q != nil {
		rows, err = q.QueryFieldProvenance(r.Context(), kind, entityID)
	} else {
		pool := platform.PoolFromContext(r.Context())
		if pool == nil {
			http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
			return
		}
		rows, err = oracle2.QueryFieldProvenance(r.Context(), pool, kind, entityID)
	}
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DebugFields(kind, entityID, rows).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}
