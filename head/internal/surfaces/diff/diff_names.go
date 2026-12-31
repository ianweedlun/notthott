package diff

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// diffNameLookupBudget bounds the optional display-name lookup so a slow
// statement store can never stall a /diff page render.
const diffNameLookupBudget = 3 * time.Second

// diffNameMaxIDsPerKind caps the ids sent to one batched name query. A diff
// page renders at most 50 rows per kind section; the cap leaves headroom
// without letting the lookup grow unbounded.
const diffNameMaxIDsPerKind = 200

// diffNameProperty returns the resolved display-name property for a diff kind.
// Quests store their display name under 'title'; every other diffed kind uses
// 'name' (the same mapping the served store's readers use).
func diffNameProperty(kind string) string {
	if kind == "quest" {
		return "title"
	}
	return "name"
}

// queryDiffRowNames resolves display names for one page of diff rows from the
// served Forever statement store (read-only, resolved precedence view). One
// batched query covers every id for a kind — never N+1. Errors and timeouts
// return whatever resolved (possibly empty): display names are optional
// enrichment and must never fail the page.
func queryDiffRowNames(ctx context.Context, pool *pgxpool.Pool, kind string, ids []string) map[string]string {
	out := map[string]string{}
	if pool == nil || len(ids) == 0 {
		return out
	}
	if len(ids) > diffNameMaxIDsPerKind {
		ids = ids[:diffNameMaxIDsPerKind]
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}'
  FROM public.v_field_provenance
 WHERE kind = $1 AND entity_id = ANY($2) AND property = $3`, kind, ids, diffNameProperty(kind))
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var eid, val string
		if err := rows.Scan(&eid, &val); err != nil {
			return out
		}
		if name := strings.TrimSpace(val); name != "" {
			out[eid] = name
		}
	}
	return out
}

// diffNameIDs collects the linked row ids that need a display-name lookup,
// grouped by kind, deduplicated, and capped per kind. Unlinked rows (era-only
// ids with no Forever record page) are excluded so they stay plain numeric.
func (vm DiffViewModel) diffNameIDs() map[string][]string {
	out := map[string][]string{}
	seen := map[string]bool{}
	add := func(r oracle2.DiffEntityRow) {
		if !vm.RowLinked(r) {
			return
		}
		key := diffRowKey(r.Kind, r.EntityID)
		if seen[key] {
			return
		}
		seen[key] = true
		if len(out[r.Kind]) >= diffNameMaxIDsPerKind {
			return
		}
		out[r.Kind] = append(out[r.Kind], r.EntityID)
	}
	for _, r := range vm.Records {
		add(r)
	}
	for _, sec := range vm.RecordSections {
		for _, r := range sec.Rows {
			add(r)
		}
	}
	return out
}

// lookupDiffRowNames runs the batched name lookups for every kind on the page
// under one shared timeout and returns names keyed by "kind\x00id".
func lookupDiffRowNames(ctx context.Context, pool *pgxpool.Pool, idsByKind map[string][]string) map[string]string {
	out := map[string]string{}
	if pool == nil || len(idsByKind) == 0 {
		return out
	}
	kinds := make([]string, 0, len(idsByKind))
	for k := range idsByKind {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	qctx, cancel := context.WithTimeout(ctx, diffNameLookupBudget)
	defer cancel()
	for _, kind := range kinds {
		for id, name := range queryDiffRowNames(qctx, pool, kind, idsByKind[kind]) {
			out[diffRowKey(kind, id)] = name
		}
	}
	return out
}
