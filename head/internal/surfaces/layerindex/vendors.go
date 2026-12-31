package layerindex

import (
	"context"
	"fmt"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

func (s poolIndexStore) VendorsIndex(ctx context.Context, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error) {
	return s.VendorsIndexFiltered(ctx, "", page, pageSize)
}

// vendorFilterStore is the optional name-filter-capable vendor store. The
// production poolIndexStore implements it with parameterized SQL ILIKE so both
// the row page and the count come from the same filtered set.
type vendorFilterStore interface {
	VendorsIndexFiltered(ctx context.Context, q string, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error)
}

// VendorsIndexFiltered mirrors oracle2.QueryVendorsIndex's column projection and
// npc_id ordering, adding an optional parameterized vendor-name ILIKE filter.
func (s poolIndexStore) VendorsIndexFiltered(ctx context.Context, q string, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 60
	}
	q = strings.TrimSpace(q)
	if q != "" {
		q = escapeLikeWildcards(q)
	}
	const whereVendor = `
 WHERE e.kind = 'vendor'
   AND ($1 = '' OR EXISTS (
       SELECT 1 FROM public.v_field_provenance vn
        WHERE vn.kind = e.kind AND vn.entity_id = e.id
          AND vn.property = 'name'
          AND (vn.value_json #>> '{}') ILIKE '%' || $1 || '%' ESCAPE '\'
   ))`
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*)::bigint FROM public.entities e`+whereVendor, q).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count vendors: %w", err)
	}
	rows, err := s.pool.Query(ctx, `
SELECT e.id,
       COALESCE(MAX(CASE WHEN v.property = 'name' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'entries_count' THEN v.value_json #>> '{}' END), '0'),
       COALESCE(MAX(CASE WHEN v.property = 'distinct_items' THEN v.value_json #>> '{}' END), '0'),
       COALESCE(MAX(CASE WHEN v.property = 'visits' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'sources' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'last_seen' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'repairs' THEN v.value_json #>> '{}' END), 'false'),
       COALESCE(MAX(CASE WHEN v.property = 'positions' THEN COALESCE(jsonb_array_length((CASE WHEN jsonb_typeof(v.value_json) = 'array' THEN v.value_json ELSE '[]'::jsonb END)), 0)::text END), '0'),
       COALESCE(MAX(v.layer), ''),
       COALESCE(MAX(v.target_build), '')
  FROM public.entities e
  LEFT JOIN public.v_field_provenance v
    ON v.kind = e.kind AND v.entity_id = e.id`+whereVendor+`
 GROUP BY e.id
 ORDER BY (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC
 LIMIT $2 OFFSET $3`, q, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("query vendors index: %w", err)
	}
	defer rows.Close()

	var out []oracle2.VendorIndexRow
	for rows.Next() {
		var idStr, name, entries, distinct, visits, sources, lastSeen, repairs, pos, layer, build string
		if err := rows.Scan(&idStr, &name, &entries, &distinct, &visits, &sources,
			&lastSeen, &repairs, &pos, &layer, &build); err != nil {
			return nil, 0, fmt.Errorf("scan vendor index: %w", err)
		}
		id, _ := strconv.ParseInt(idStr, 10, 64)
		out = append(out, oracle2.VendorIndexRow{
			NPCID:         id,
			Name:          nilIfEmpty(name),
			EntriesCount:  parseInt64Default(entries),
			DistinctItems: parseInt64Default(distinct),
			Visits:        optInt64Ptr(visits),
			Sources:       optInt64Ptr(sources),
			LastSeen:      nilIfEmpty(lastSeen),
			Repairs:       repairs == "true",
			PositionsCnt:  parseInt64Default(pos),
			Layer:         layer,
			TargetBuild:   nilIfEmpty(build),
		})
	}
	return out, total, rows.Err()
}

func appendVendorRows(vm *IndexVM, rows []oracle2.VendorIndexRow) {
	for _, r := range rows {
		entries := render.FormatInt(r.EntriesCount)
		distinct := render.FormatInt(r.DistinctItems)
		vm.Rows = append(vm.Rows, IndexRow{
			ID:   r.NPCID,
			Href: "/vendors/" + strconv.FormatInt(r.NPCID, 10),
			Name: nameOr(derefString(r.Name), r.NPCID),
			Cells: []string{
				distinct,
			},
			DetailCells: []string{
				entries,
				distinct,
				optInt64(r.Visits) + " / " + optInt64(r.Sources),
				orDash(derefString(r.LastSeen)),
			},
		})
	}
}

// handleVendors serves /vendors: the EG Link vendor index from the statement
// model's vendor kind.
func handleVendors(w http.ResponseWriter, r *http.Request) {
	if rawQ := r.URL.Query().Get("q"); strings.ContainsRune(rawQ, 0) || !utf8.ValidString(rawQ) {
		http.Error(w, "invalid search query text", http.StatusBadRequest)
		return
	}
	store, ok := getIndexStore(r.Context())
	if !ok {
		pool := platform.PoolFromContext(r.Context())
		if pool == nil {
			writeUnavailable(w, r, "vendors", "Vendors unavailable", "vendor_layer_unavailable",
				"Vendor stock unavailable (vendor_layer_unavailable) — the database pool is not configured.")
			return
		}
		store = poolIndexStore{pool: pool}
	}
	page, pageSize := parseIndexPage(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	queryPage := page
	if platform.PageOffsetOverflows(page, pageSize) {
		queryPage = 1
	}
	var rows []oracle2.VendorIndexRow
	var total int64
	var err error
	if fs, ok := store.(vendorFilterStore); ok {
		rows, total, err = fs.VendorsIndexFiltered(r.Context(), q, queryPage, pageSize)
	} else {
		rows, total, err = store.VendorsIndex(r.Context(), queryPage, pageSize)
		if err == nil && q != "" {
			// Fallback for IndexStore stubs without SQL name filtering.
			needle := strings.ToLower(q)
			kept := make([]oracle2.VendorIndexRow, 0, len(rows))
			for _, row := range rows {
				if strings.Contains(strings.ToLower(nameOr(derefString(row.Name), row.NPCID)), needle) {
					kept = append(kept, row)
				}
			}
			rows = kept
			total = int64(len(kept))
		}
	}
	if err != nil {
		writeUnavailable(w, r, "vendors", "Vendors unavailable", "vendor_layer_unavailable",
			"Vendor stock unavailable (vendor_layer_unavailable) — the statement model carries no vendor layer in this build.")
		return
	}
	lastPage := indexLastPage(total, pageSize)
	if page > lastPage {
		meta, ok := indexMeta(r.Context(), store, "Vendors")
		if !ok {
			writeUnavailable(w, r, "vendors", "Vendors unavailable", "vendor_layer_unavailable",
				"Vendor stock unavailable — the build metadata could not be read.")
			return
		}
		writeOutOfRange(w, r, meta, "vendors", "Vendors", page, lastPage, indexFilterHref("vendors", lastPage, pageSize, q, "", ""), total > 0)
		return
	}
	if total == 0 && q == "" {
		writeUnavailable(w, r, "vendors", "Vendors unavailable", "vendor_layer_unavailable",
			"Vendor stock unavailable (vendor_layer_unavailable) — the statement model carries no vendor layer in this build.")
		return
	}
	meta, ok := indexMeta(r.Context(), store, "Vendors")
	if !ok {
		writeUnavailable(w, r, "vendors", "Vendors unavailable", "vendor_layer_unavailable",
			"Vendor stock unavailable — the build metadata could not be read.")
		return
	}
	vm := newVM("vendors", "Vendors", "Vendor",
		[]string{"Items"},
		[][]string{
			{"vendor", "One row in the statement model's vendor kind (world:eglink)."},
			{"stock entries / distinct items", "Per-vendor recorded entry and distinct-item counts; the Items column shows the distinct-item count and this drawer lists both."},
			{"seen (sessions / players)", "Per-record visit (session) and player-source counts from the upstream vendor recording."},
			{"completeness", "Partial sample, not a complete vendor census; the client export has no NPC vendor stock table in this export's census."},
		},
		fmt.Sprintf("Stock recorded for %s vendors so far (observed by players — not every vendor in the game).", render.FormatInt(total)),
		vendorsAttribution(), total, page, pageSize)
	vm.CellClasses = []string{"li-num num-c items-h"}
	vm.DetailHeaders = []string{"Stock entries", "Distinct items", "Seen (sessions / players)", "Last seen"}
	vm.Meta = meta
	vm.Query = q
	vm.HasFilters = q != ""
	setIndexNav(&vm, q, "", "")
	appendVendorRows(&vm, rows)
	setIndexWindow(&vm)
	renderIndex(w, r, vm)
}

func vendorsAttribution() string {
	return "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0. Reformatted into SQLite; no values altered."
}
