package apiv1

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/itemsets"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Item-set Classic Era parity fields and ?set_diff= list filter, backed by the
// static embedded ItemSet/ItemSetSpell comparison in package itemsets (zero
// runtime SQLite I/O and zero runtime DB query caches).

func itemSetSetDiffObject(id int64) map[string]any {
	info, ok := itemsets.LookupSetClassicDiff(id)
	if !ok {
		return nil
	}
	return map[string]any{
		"status":            info.Status,
		"name_changed":      info.NameChanged,
		"members_changed":   info.MembersChanged,
		"bonus_ids_changed": info.BonusIDsChanged,
		"live_build":        info.LiveBuild,
		"era_build":         info.EraBuild,
	}
}

func attachItemSetClassicDiff(rec map[string]any, id int64) {
	rec["set_diff"] = itemSetSetDiffObject(id)
}

type itemSetDiffRow struct {
	ID   string
	Name string
}

func queryItemSetDiffRowsSQL(ctx context.Context, pool *pgxpool.Pool, ids []string, query string, page, pageSize int) ([]itemSetDiffRow, int64, error) {
	args := []any{ids}
	where := []string{"e.kind = 'item_set'", "e.id = ANY($1)"}
	if query != "" {
		args = append(args, "%"+query+"%")
		where = append(where, fmt.Sprintf("COALESCE(n.value_json #>> '{}', '') ILIKE $%d", len(args)))
	}
	fromWhere := `FROM public.entities e
  LEFT JOIN public.v_field_provenance n ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'
  WHERE ` + strings.Join(where, " AND ")

	var total int64
	if err := pool.QueryRow(ctx, "SELECT COUNT(*)::bigint "+fromWhere, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, pageSize, (page-1)*pageSize)
	limitPH := strconv.Itoa(len(args) - 1)
	offsetPH := strconv.Itoa(len(args))
	rows, err := pool.Query(ctx, `
SELECT e.id, COALESCE(n.value_json #>> '{}', '') `+fromWhere+`
 ORDER BY (COALESCE(n.value_json #>> '{}', '') = '') ASC,
          lower(COALESCE(n.value_json #>> '{}', '')) ASC,
          (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC,
          e.id ASC
 LIMIT $`+limitPH+` OFFSET $`+offsetPH, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]itemSetDiffRow, 0, pageSize)
	for rows.Next() {
		var r itemSetDiffRow
		if err := rows.Scan(&r.ID, &r.Name); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// queryItemSetDiffRowsStore is the pool-less fallback for hermetic fixture
// stores (Store.Browse) so unit tests without PostgreSQL still exercise the
// exact status filter, total and page window semantics.
func queryItemSetDiffRowsStore(ctx context.Context, store Store, ids []string, query string, page, pageSize int) ([]itemSetDiffRow, int64, error) {
	allowed := make(map[string]bool, len(ids))
	for _, id := range ids {
		allowed[id] = true
	}
	var all []itemSetDiffRow
	for p := 1; p <= 50; p++ {
		res, err := store.Browse(ctx, "item_set", oracle2.BrowseFilter{Query: query, Page: p, PageSize: 100})
		if err != nil {
			return nil, 0, err
		}
		for _, r := range res.Rows {
			if allowed[r.ID] {
				all = append(all, itemSetDiffRow{ID: r.ID, Name: r.Name})
			}
		}
		if int64(len(res.Rows)) == 0 || int64(p*100) >= res.Total {
			break
		}
	}
	total := int64(len(all))
	start := (page - 1) * pageSize
	if start >= len(all) {
		return nil, total, nil
	}
	end := start + pageSize
	if end > len(all) {
		end = len(all)
	}
	return all[start:end], total, nil
}

func handleItemSetBrowseList() http.HandlerFunc {
	fallback := handleBrowseList("item_set")
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		setDiff, vErr := itemsets.ValidateSetDiffStatus(q.Get("set_diff"))
		if vErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_filters", "errors": []string{vErr.Error()}})
			return
		}
		if setDiff == "" {
			fallback(w, r)
			return
		}
		store, ok := resolveStore(r.Context())
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		one := func(key string) string { return strings.TrimSpace(q.Get(key)) }
		var errs []string
		page, pageSize := 1, 50
		if raw := one("page"); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 {
				errs = append(errs, "page must be a positive whole number")
			} else {
				page = v
			}
		}
		if raw := one("page_size"); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 || v > 100 {
				errs = append(errs, "page_size must be a whole number between 1 and 100")
			} else {
				pageSize = v
			}
		}
		if len(errs) > 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_filters", "errors": errs})
			return
		}
		query := one("q")
		ids, _ := itemsets.SetClassicDiffIDs(setDiff)
		var rows []itemSetDiffRow
		var total int64
		var err error
		if pool := platform.PoolFromContext(r.Context()); pool != nil {
			rows, total, err = queryItemSetDiffRowsSQL(r.Context(), pool, ids, query, page, pageSize)
		} else {
			rows, total, err = queryItemSetDiffRowsStore(r.Context(), store, ids, query, page, pageSize)
		}
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		lastPage := 1
		if total > 0 {
			lastPage = int((total + int64(pageSize) - 1) / int64(pageSize))
		}
		if page > lastPage {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error": "page_not_found", "page": page, "last_page": lastPage, "total": total,
			})
			return
		}
		results := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			idVal, _ := strconv.ParseInt(row.ID, 10, 64)
			var nameAny any
			if row.Name != "" {
				nameAny = row.Name
			}
			results = append(results, map[string]any{
				"id":       idVal,
				"path":     "/item-sets/" + row.ID,
				"name":     nameAny,
				"detail":   "",
				"set_diff": itemSetSetDiffObject(idVal),
			})
		}
		filters := map[string]any{"set_diff": setDiff}
		if query != "" {
			filters["q"] = query
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"kind":      "item_set",
			"filters":   filters,
			"page":      page,
			"page_size": pageSize,
			"total":     total,
			"pages":     lastPage,
			"count":     len(results),
			"results":   results,
		})
	}
}
