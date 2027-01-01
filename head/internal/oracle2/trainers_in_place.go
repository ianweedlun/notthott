package oracle2

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// trainers.in_place is the held trainer-subname listing: every npcs row whose
// subname contains "Trainer" from the pinned held export, with PG zone names/
// aliases resolved from the statement model. The export is polestar-only and
// the PG winning view is eglink for 14 ids; this package never resolves that
// divergence silently — callers publish both counts and the id sets.
const (
	trainersInPlaceExportName  = "oracle-v1.4-2026-12-23"
	trainersInPlaceExportLayer = "world:polestar"
	trainersInPlaceBuild       = "1.60.1.71619"
	trainersInPlaceSource      = "export / world:polestar"
	trainersInPlacePGSource    = "public.v_field_provenance"
	trainersInPlacePGBuild     = "1.60.1.71619"
	trainersInPlaceExportSHA   = "d5fc48ca5e13cecee23f2457b14ffe52eba533c471947e1c9b383f5ca00f9e9b"
)

// TrainerInPlaceFilters is the browse facet set. Name is a case-insensitive
// substring of the NPC name, Label an exact (case-insensitive) subname, and
// Zone one of the explicit buckets: "" (all), "unknown" (NULL zone), "0"
// (unpositioned) or a zone id. NULL and 0 stay distinct and neither is
// "missing".
type TrainerInPlaceFilters struct {
	Name  string
	Zone  string
	Label string
}

type trainerInPlaceZoneFilter struct {
	mode string // all | unknown | zero | zone
	id   int64
}

// TrainerInPlaceZoneFilter is the exported form of the in-place zone facet:
// mode is all, unknown (NULL zone), zero (zone 0) or zone, and ID is the zone
// for the zone mode. NULL and 0 stay distinct.
type TrainerInPlaceZoneFilter = trainerInPlaceZoneFilter

// ParseTrainerInPlaceZone validates the ?zone= facet value. "" means all,
// "unknown" means NULL zone, "0" means unpositioned, and any other integer is
// a zone id (negative ids match nothing). Anything else is an error so the
// handler answers 400 invalid_filter instead of silently ignoring the param.
func ParseTrainerInPlaceZone(raw string) (trainerInPlaceZoneFilter, error) {
	raw = strings.TrimSpace(raw)
	switch raw {
	case "":
		return trainerInPlaceZoneFilter{mode: "all"}, nil
	case "unknown":
		return trainerInPlaceZoneFilter{mode: "unknown"}, nil
	case "0":
		return trainerInPlaceZoneFilter{mode: "zero"}, nil
	}
	if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
		// A negative zone id is a valid integer that matches nothing (same
		// contract as /api/v1/trainers?zone=).
		return trainerInPlaceZoneFilter{mode: "zone", id: v}, nil
	}
	return trainerInPlaceZoneFilter{}, fmt.Errorf("zone must be a whole number or \"unknown\"")
}

// TrainerInPlaceRow is one held trainer-subname label. ZoneID is the export's
// own zone value: NULL stays nil (unmapped position), 0 stays 0 (unpositioned),
// and any positive value is a mapped zone. ZoneName is the PG name when the
// statement model resolves the id, otherwise "" — never an invented name.
type TrainerInPlaceRow struct {
	NPCID     int64   `json:"npc_id"`
	Name      *string `json:"name"`
	Label     *string `json:"label"`
	ZoneID    *int64  `json:"zone_id"`
	ZoneState string  `json:"zone_state"` // mapped | zero | unmapped
	ZoneName  string  `json:"zone_name"`
	Source    string  `json:"source"`
	PGNote    string  `json:"pg_note,omitempty"`
}

// TrainerInPlaceCounts is the unfiltered export split and the PG winning-view
// split, published side by side so the 14-id divergence is visible rather
// than averaged into a single canonical 502.
type TrainerInPlaceCounts struct {
	Total          int64 `json:"total"`
	ZonedGT0       int64 `json:"zoned_gt0"`
	ZoneZero       int64 `json:"zone_zero"`
	ZoneNull       int64 `json:"zone_null"`
	DistinctNZ     int64 `json:"distinct_nonzero_zones"`
	WestfallZone40 int64 `json:"westfall_zone_40"`
}

// TrainerInPlaceIndex is one page of the held export listing plus the
// unfiltered export counts. Total is the filtered total.
type TrainerInPlaceIndex struct {
	Total    int64                `json:"total"`
	Page     int                  `json:"page"`
	PageSize int                  `json:"page_size"`
	Counts   TrainerInPlaceCounts `json:"counts"`
	Rows     []TrainerInPlaceRow  `json:"rows"`

	// exportIDs is the unfiltered id set behind the counts; it is not part of
	// the JSON payload and exists so the divergence can be computed without a
	// second export scan.
	exportIDs []int64
}

type trainerInPlaceExportRow struct {
	id    int64
	name  string
	label string
	zone  *int64
}

// heldPoolOrErrFor returns pool when non-nil, otherwise falls back to the
// process-default pool (heldPGPool). It returns the same error tuple as
// heldPoolOrErr when no pool is available.
func heldPoolOrErrFor(pool *pgxpool.Pool) (*pgxpool.Pool, context.Context, context.CancelFunc, error) {
	if pool == nil {
		pool = heldPGPool()
	}
	if pool == nil {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return nil, ctx, func() {}, errors.New("held trainer layer unavailable: no PostgreSQL pool")
	}
	ctx, cancel := heldPGContext()
	return pool, ctx, cancel, nil
}

// QueryTrainersInPlaceExport reads the pinned held export (read-only, no
// writes) and returns one filtered/paginated page plus the unfiltered export
// counts. The full 502-row set is scanned once (~2 ms); filtering and paging
// happen in Go so every facet combination is exact. page/page_size are
// clamped into range; a page past the end returns an empty Rows slice with the
// filtered Total intact.
func QueryTrainersInPlaceExport(page, pageSize int, f TrainerInPlaceFilters) (TrainerInPlaceIndex, error) {
	return QueryTrainersInPlaceExportWithPool(nil, page, pageSize, f)
}

// QueryTrainersInPlaceExportWithPool is QueryTrainersInPlaceExport with an
// explicit pool; a nil pool falls back to the process-default pool so HTTP
// callers keep working while non-HTTP callers (ask CLI/eval) pass their pool.
func QueryTrainersInPlaceExportWithPool(pool *pgxpool.Pool, page, pageSize int, f TrainerInPlaceFilters) (TrainerInPlaceIndex, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	pool, ctx, cancel, err := heldPoolOrErrFor(pool)
	if err != nil {
		return TrainerInPlaceIndex{}, err
	}
	defer cancel()

	rows, err := pool.Query(ctx, `SELECT id, COALESCE(name,''), COALESCE(subname,''), zone FROM public.pg_held_oracle_npcs WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_npcs")+` AND subname LIKE '%Trainer%' ORDER BY id`, heldOracleOriginKey)
	if err != nil {
		return TrainerInPlaceIndex{}, fmt.Errorf("query trainers.in_place export: %w", err)
	}
	defer rows.Close()
	all := make([]trainerInPlaceExportRow, 0, 512)
	for rows.Next() {
		var r trainerInPlaceExportRow
		if err := rows.Scan(&r.id, &r.name, &r.label, &r.zone); err != nil {
			return TrainerInPlaceIndex{}, fmt.Errorf("scan trainers.in_place export row: %w", err)
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return TrainerInPlaceIndex{}, fmt.Errorf("iterate trainers.in_place export: %w", err)
	}

	allCounts := trainerInPlaceExportCounts(all)
	zf, err := ParseTrainerInPlaceZone(f.Zone)
	if err != nil {
		return TrainerInPlaceIndex{}, err
	}
	nameNeedle := strings.ToLower(strings.TrimSpace(f.Name))
	labelNeedle := strings.ToLower(strings.TrimSpace(f.Label))

	filtered := make([]trainerInPlaceExportRow, 0, len(all))
	for _, r := range all {
		if nameNeedle != "" && !strings.Contains(strings.ToLower(r.name), nameNeedle) {
			continue
		}
		if labelNeedle != "" && !strings.EqualFold(r.label, f.Label) {
			continue
		}
		if !trainerInPlaceZoneMatches(r.zone, zf) {
			continue
		}
		filtered = append(filtered, r)
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].id < filtered[j].id })

	start := (page - 1) * pageSize
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + pageSize
	if end > len(filtered) {
		end = len(filtered)
	}
	out := TrainerInPlaceIndex{
		Total:     int64(len(filtered)),
		Page:      page,
		PageSize:  pageSize,
		Counts:    allCounts,
		Rows:      make([]TrainerInPlaceRow, 0, end-start),
		exportIDs: make([]int64, 0, len(all)),
	}
	for _, r := range all {
		out.exportIDs = append(out.exportIDs, r.id)
	}
	for _, r := range filtered[start:end] {
		row := TrainerInPlaceRow{
			NPCID:  r.id,
			Name:   nilIfEmptyPtr(r.name),
			Label:  nilIfEmptyPtr(r.label),
			Source: trainersInPlaceSource,
		}
		if r.zone != nil {
			z := *r.zone
			row.ZoneID = &z
			if z == 0 {
				row.ZoneState = "zero"
			} else {
				row.ZoneState = "mapped"
			}
		} else {
			row.ZoneState = "unmapped"
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

func trainerInPlaceExportCounts(all []trainerInPlaceExportRow) TrainerInPlaceCounts {
	c := TrainerInPlaceCounts{Total: int64(len(all))}
	zones := map[int64]struct{}{}
	for _, r := range all {
		if r.zone == nil {
			c.ZoneNull++
			continue
		}
		if *r.zone == 0 {
			c.ZoneZero++
			continue
		}
		c.ZonedGT0++
		zones[*r.zone] = struct{}{}
		if *r.zone == 40 {
			c.WestfallZone40++
		}
	}
	c.DistinctNZ = int64(len(zones))
	return c
}

func trainerInPlaceZoneMatches(zone *int64, zf trainerInPlaceZoneFilter) bool {
	switch zf.mode {
	case "all":
		return true
	case "unknown":
		return zone == nil
	case "zero":
		return zone != nil && *zone == 0
	default:
		return zone != nil && *zone == zf.id
	}
}

func nilIfEmptyPtr(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

// TrainerInPlacePG is the PG winning view of the same label set: one row per
// npc entity whose winning subname contains "Trainer", with that entity's
// winning zone and the zone name when the statement model has one. The view
// uses v_field_provenance's rank DESC / guid ASC winner per (kind, entity,
// property), the same winning source the ask surfaces use.
type TrainerInPlacePG struct {
	Total          int64            `json:"total"`
	ZonedGT0       int64            `json:"zoned_gt0"`
	ZoneZero       int64            `json:"zone_zero"`
	NoZoneRow      int64            `json:"no_zone_row"`
	DistinctNZ     int64            `json:"distinct_nonzero_zones"`
	WestfallZone40 int64            `json:"westfall_zone_40"`
	Labels         map[int64]string `json:"-"`
	Layers         map[int64]string `json:"-"`
	Zones          map[int64]*int64 `json:"-"`
}

const trainersInPlacePGQuery = `
WITH sub AS (
  SELECT entity_id, value_json #>> '{}' AS subname, layer
  FROM v_field_provenance
  WHERE kind = 'npc' AND property = 'subname'
    AND (value_json #>> '{}') ILIKE '%Trainer%'
), z AS (
  SELECT entity_id, (value_json #>> '{}')::bigint AS zone_id, layer
  FROM v_field_provenance
  WHERE kind = 'npc' AND property = 'zone'
)
SELECT sub.entity_id, sub.subname, sub.layer, z.zone_id, z.layer AS zone_layer
FROM sub
LEFT JOIN z ON z.entity_id = sub.entity_id
ORDER BY sub.entity_id`

// trainersInPlacePGCache memoizes the pinned PG winning view. The surface is
// build-pinned (PG build 1.60.1.71619 + export oracle-v1.4-2026-12-23); the
// cache key carries that pin and the entry compares the pool, and a new build
// is deployed with a process restart, which rebuilds the cache. The maps are
// read-only after construction; callers must not mutate the returned value.
type trainersInPlacePGCacheEntry struct {
	mu   sync.Mutex
	pool *pgxpool.Pool
	key  string
	res  TrainerInPlacePG
}

var trainersInPlacePGCache trainersInPlacePGCacheEntry

func trainersInPlacePGKey() string {
	// One app pool per process (platform.OpenPool); the key is the pin, and
	// the entry compares the pool so a replaced pool cannot inherit a stale
	// entry.
	return trainersInPlacePGBuild + "|" + trainersInPlaceExportSHA
}

// QueryTrainersInPlacePG returns the PG winning view, memoized per build pin.
func QueryTrainersInPlacePG(ctx context.Context, pool *pgxpool.Pool) (TrainerInPlacePG, error) {
	key := trainersInPlacePGKey()
	return trainersInPlacePGCache.get(pool, key, func() (TrainerInPlacePG, error) {
		return queryTrainersInPlacePG(ctx, pool)
	})
}

// get returns the cached view for (pool, key) or computes fetch once while
// holding the mutex, so concurrent cold requests single-flight. A fetch error
// invalidates the memoized entry so the next request retries instead of
// serving stale data.
func (c *trainersInPlacePGCacheEntry) get(pool *pgxpool.Pool, key string, fetch func() (TrainerInPlacePG, error)) (TrainerInPlacePG, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pool == pool && c.key == key && c.res.Labels != nil {
		return c.res, nil
	}
	res, err := fetch()
	if err != nil {
		c.pool = nil
		c.key = ""
		c.res = TrainerInPlacePG{}
		return TrainerInPlacePG{}, err
	}
	c.pool = pool
	c.key = key
	c.res = res
	return res, nil
}

// queryTrainersInPlacePG runs the read-only winning-view query. It reads the
// winning labels and zones only — zone names are resolved separately by
// QueryZoneNamesFor for the facet ids (30 ids, ~4 ms). Joining the zone-name
// table into this statement measured ~300 ms (the view has no index on
// entity_id/property, so the join re-scanned v_field_provenance); the
// two-statement split is ~23 ms + ~4 ms.
func queryTrainersInPlacePG(ctx context.Context, pool *pgxpool.Pool) (TrainerInPlacePG, error) {
	out := TrainerInPlacePG{
		Labels: map[int64]string{},
		Layers: map[int64]string{},
		Zones:  map[int64]*int64{},
	}
	rows, err := pool.Query(ctx, trainersInPlacePGQuery)
	if err != nil {
		return out, fmt.Errorf("query trainers.in_place pg view: %w", err)
	}
	defer rows.Close()
	zones := map[int64]struct{}{}
	for rows.Next() {
		var (
			id        string
			subname   string
			layer     string
			zoneID    *string
			zoneLayer *string
		)
		if err := rows.Scan(&id, &subname, &layer, &zoneID, &zoneLayer); err != nil {
			return out, fmt.Errorf("scan trainers.in_place pg row: %w", err)
		}
		eid, err := parsePGEntityID(id)
		if err != nil {
			return out, err
		}
		out.Labels[eid] = subname
		out.Layers[eid] = layer
		if zoneID != nil {
			zid, err := parsePGZoneID(*zoneID)
			if err != nil {
				return out, err
			}
			v := zid
			out.Zones[eid] = &v
			if zid == 0 {
				out.ZoneZero++
			} else {
				out.ZonedGT0++
				zones[zid] = struct{}{}
				if zid == 40 {
					out.WestfallZone40++
				}
			}
		} else {
			out.NoZoneRow++
		}
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate trainers.in_place pg rows: %w", err)
	}
	out.Total = int64(len(out.Labels))
	out.DistinctNZ = int64(len(zones))
	return out, nil
}

func parsePGEntityID(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("empty entity id in trainers.in_place pg view")
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse entity id %q: %w", raw, err)
	}
	return v, nil
}

func parsePGZoneID(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("empty zone id in trainers.in_place pg view")
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse zone id %q: %w", raw, err)
	}
	return v, nil
}

// zoneNamesCacheEntry memoizes the pinned PG zone-name lookup for a build
// pin and id set. The ids are the export's facet zones plus 0/40 (constant
// for this pinned surface); a new build is deployed with a process restart.
type zoneNamesCacheEntry struct {
	mu   sync.Mutex
	pool *pgxpool.Pool
	key  string
	res  map[int64]string
}

var zoneNamesCache zoneNamesCacheEntry

func (c *zoneNamesCacheEntry) get(pool *pgxpool.Pool, key string, fetch func() (map[int64]string, error)) (map[int64]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pool == pool && c.key == key && c.res != nil {
		return c.res, nil
	}
	res, err := fetch()
	if err != nil {
		c.pool = nil
		c.key = ""
		c.res = nil
		return nil, err
	}
	c.pool = pool
	c.key = key
	c.res = res
	return res, nil
}

// normalizeZoneIDs dedupes and sorts ids so the cache key is stable.
func normalizeZoneIDs(ids []int64) []int64 {
	uniq := make([]int64, 0, len(ids))
	seen := map[int64]struct{}{}
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	sort.Slice(uniq, func(i, j int) bool { return uniq[i] < uniq[j] })
	return uniq
}

func zoneIDsKey(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ",")
}

// QueryZoneNamesFor returns zone id -> name for the given ids from the PG
// statement model (kind='zone', property='name'), memoized per build pin and
// id set. Missing ids stay absent so the caller renders "Zone #<id>" instead
// of inventing a name.
func QueryZoneNamesFor(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]string, error) {
	uniq := normalizeZoneIDs(ids)
	if len(uniq) == 0 {
		return map[int64]string{}, nil
	}
	key := trainersInPlacePGKey() + "|" + zoneIDsKey(uniq)
	return zoneNamesCache.get(pool, key, func() (map[int64]string, error) {
		return queryZoneNamesFor(ctx, pool, uniq)
	})
}

func queryZoneNamesFor(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	placeholders := make([]string, 0, len(ids))
	args := make([]any, 0, len(ids))
	for i, id := range ids {
		placeholders = append(placeholders, "$"+strconv.Itoa(i+1))
		args = append(args, id)
	}
	query := `SELECT entity_id::bigint AS zone_id, value_json #>> '{}' AS zone_name
FROM v_field_provenance
WHERE kind = 'zone' AND property = 'name'
  AND entity_id::bigint IN (` + strings.Join(placeholders, ",") + `)
  AND COALESCE(value_json #>> '{}', '') <> ''`
	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return out, fmt.Errorf("query trainers.in_place zone names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return out, fmt.Errorf("scan trainers.in_place zone name: %w", err)
		}
		out[id] = name
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate trainers.in_place zone names: %w", err)
	}
	return out, nil
}

// TrainerInPlaceDivergence is the export-vs-PG id split. Both sides hold 502
// labels but disagree on 14 ids: 7 export-only polestar labels, 6 PG-only
// eglink labels with no zone row, and 3702 (PG-only, zone 148). The sets are
// computed, never hard-coded.
type TrainerInPlaceDivergence struct {
	Count           int64   `json:"count"`
	ExportOnlyIDs   []int64 `json:"export_only_ids"`
	PGOnlyIDs       []int64 `json:"pg_only_ids"`
	Zone148PGOnlyID int64   `json:"zone_148_pg_only_id"`
	Note            string  `json:"note"`
}

// ComputeTrainersInPlaceDivergence diffs the export ids against the PG winning
// view ids and records the PG-only id zoned at 148 (source-dependent: export
// 0, PG 1).
func ComputeTrainersInPlaceDivergence(exportIDs []int64, pg TrainerInPlacePG) TrainerInPlaceDivergence {
	exp := make(map[int64]struct{}, len(exportIDs))
	for _, id := range exportIDs {
		exp[id] = struct{}{}
	}
	d := TrainerInPlaceDivergence{}
	exportOnly := make([]int64, 0, 8)
	pgOnly := make([]int64, 0, 8)
	for id := range exp {
		if _, ok := pg.Labels[id]; !ok {
			exportOnly = append(exportOnly, id)
		}
	}
	for id := range pg.Labels {
		if _, ok := exp[id]; ok {
			continue
		}
		pgOnly = append(pgOnly, id)
		if z, ok := pg.Zones[id]; ok && z != nil && *z == 148 {
			d.Zone148PGOnlyID = id
		}
	}
	sort.Slice(exportOnly, func(i, j int) bool { return exportOnly[i] < exportOnly[j] })
	sort.Slice(pgOnly, func(i, j int) bool { return pgOnly[i] < pgOnly[j] })
	d.ExportOnlyIDs = exportOnly
	d.PGOnlyIDs = pgOnly
	d.Count = int64(len(exportOnly) + len(pgOnly))
	d.Note = fmt.Sprintf(
		"Both sides hold %d labels; %d ids differ (%d export-only polestar, %d PG-only eglink%s). Zoned sets differ only by id %d at zone 148 (export 0, PG 1). Not resolved here.",
		len(exp), d.Count, len(exportOnly), len(pgOnly), divergenceZoneSuffix(d), d.Zone148PGOnlyID)
	return d
}

func divergenceZoneSuffix(d TrainerInPlaceDivergence) string {
	if d.Zone148PGOnlyID == 0 {
		return ""
	}
	return fmt.Sprintf(", including PG-only id %d at zone 148", d.Zone148PGOnlyID)
}

// TrainerInPlaceProvenance is the disclosure block shared by the HTML page and
// the API payload.
type TrainerInPlaceProvenance struct {
	Export          string `json:"export"`
	ExportLayer     string `json:"export_layer"`
	ExportSHA256    string `json:"export_sha256"`
	PGView          string `json:"pg_view"`
	PGBuild         string `json:"pg_build"`
	ZoneNamesSource string `json:"zone_names_source"`
	Disclosure      string `json:"disclosure"`
}

// TrainersInPlaceProvenance returns the disclosure block for the listing. The
// literals are the pinned export, its layer, the PG build and the measured
// divergence — they must render on the page.
func TrainersInPlaceProvenance(divergence TrainerInPlaceDivergence) (TrainerInPlaceProvenance, string) {
	p := TrainerInPlaceProvenance{
		Export:          trainersInPlaceExportName,
		ExportLayer:     trainersInPlaceExportLayer,
		ExportSHA256:    trainersInPlaceExportSHA,
		PGView:          trainersInPlacePGSource,
		PGBuild:         trainersInPlacePGBuild,
		ZoneNamesSource: "public.v_field_provenance (kind='zone', property='name'), build " + trainersInPlacePGBuild,
	}
	disclosure := fmt.Sprintf(
		"Rows come from the pinned held export %s (npcs.subname, layer %s) joined to PG zone names/aliases (build %s). The export is polestar-only: %d NPCs carry a conflicting eglink subname in the PG winning view, and id %d is PG-only at zone 148 (export 0, PG 1). This is a held label set, not a complete trainer list (509 raw label rows across layers; 502 per winning/export view).",
		p.Export, p.ExportLayer, p.PGBuild, divergence.Count, divergence.Zone148PGOnlyID)
	return p, disclosure
}

// TrainerInPlaceAPIResponse is the /api/v1/trainers/in_place 200 payload.
type TrainerInPlaceAPIResponse struct {
	Kind       string                   `json:"kind"`
	Total      int64                    `json:"total"`
	Page       int                      `json:"page"`
	PageSize   int                      `json:"page_size"`
	Counts     TrainerInPlaceCounts     `json:"counts"`
	PG         TrainerInPlacePGSummary  `json:"pg_winning_view"`
	Divergence TrainerInPlaceDivergence `json:"divergence"`
	Rows       []TrainerInPlaceAPIRow   `json:"rows"`
	Provenance TrainerInPlaceProvenance `json:"provenance"`
}

type TrainerInPlacePGSummary struct {
	Total          int64 `json:"total"`
	ZonedGT0       int64 `json:"zoned_gt0"`
	ZoneZero       int64 `json:"zone_zero"`
	NoZoneRow      int64 `json:"no_zone_row"`
	DistinctNZ     int64 `json:"distinct_nonzero_zones"`
	WestfallZone40 int64 `json:"westfall_zone_40"`
}

func (p TrainerInPlacePG) Summary() TrainerInPlacePGSummary {
	return TrainerInPlacePGSummary{
		Total:          p.Total,
		ZonedGT0:       p.ZonedGT0,
		ZoneZero:       p.ZoneZero,
		NoZoneRow:      p.NoZoneRow,
		DistinctNZ:     p.DistinctNZ,
		WestfallZone40: p.WestfallZone40,
	}
}

// TrainerInPlaceAPIRow is the API row projection: the export label plus the PG
// zone name and, on the 14 divergent ids, the PG winner note.
type TrainerInPlaceAPIRow struct {
	NPCID     int64   `json:"npc_id"`
	Name      *string `json:"name"`
	Label     *string `json:"label"`
	ZoneID    *int64  `json:"zone_id"`
	ZoneState string  `json:"zone_state"`
	ZoneName  string  `json:"zone_name"`
	Source    string  `json:"source"`
	PGNote    string  `json:"pg_note,omitempty"`
}

// BuildTrainersInPlaceAPIResponse composes the API payload from one export
// page and one PG snapshot. total is the filtered total; Counts/PG are the
// unfiltered splits, so the 502 composition stays auditable under filters.
func BuildTrainersInPlaceAPIResponse(idx TrainerInPlaceIndex, pg TrainerInPlacePG, zoneNames map[int64]string, divergence TrainerInPlaceDivergence) TrainerInPlaceAPIResponse {
	rows := make([]TrainerInPlaceAPIRow, 0, len(idx.Rows))
	for _, r := range idx.Rows {
		apiRow := TrainerInPlaceAPIRow{
			NPCID:     r.NPCID,
			Name:      r.Name,
			Label:     r.Label,
			ZoneID:    r.ZoneID,
			ZoneState: r.ZoneState,
			Source:    r.Source,
		}
		if r.ZoneID != nil {
			apiRow.ZoneName = zoneNames[*r.ZoneID]
		}
		if note, ok := trainerInPlacePGNote(r, pg); ok {
			apiRow.PGNote = note
		}
		rows = append(rows, apiRow)
	}
	prov, disclosure := TrainersInPlaceProvenance(divergence)
	prov.Disclosure = disclosure
	return TrainerInPlaceAPIResponse{
		Kind:       "trainers_in_place_index",
		Total:      idx.Total,
		Page:       idx.Page,
		PageSize:   idx.PageSize,
		Counts:     idx.Counts,
		PG:         pg.Summary(),
		Divergence: divergence,
		Rows:       rows,
		Provenance: prov,
	}
}

// trainerInPlacePGNote describes the PG winner for an export id that disagrees
// with it. Rows that already agree stay silent.
func trainerInPlacePGNote(r TrainerInPlaceRow, pg TrainerInPlacePG) (string, bool) {
	pgLabel, ok := pg.Labels[r.NPCID]
	if !ok {
		return "", false
	}
	if r.Label != nil && *r.Label == pgLabel {
		if r.ZoneID == nil && pg.Zones[r.NPCID] == nil {
			return "", false
		}
		if r.ZoneID != nil && pg.Zones[r.NPCID] != nil && *r.ZoneID == *pg.Zones[r.NPCID] {
			return "", false
		}
	}
	pgZone := "no zone row"
	if z, ok := pg.Zones[r.NPCID]; ok && z != nil {
		pgZone = fmt.Sprintf("zone %d", *z)
	}
	layer := pg.Layers[r.NPCID]
	if layer == "" {
		layer = "world:eglink"
	}
	return fmt.Sprintf("PG winner: %s / %s / %s — 14-id divergence, not resolved here.", pgLabel, pgZone, layer), true
}

// ZoneIDOrZero returns the row's zone id, or 0 when it is NULL. It exists so
// the zone-name lookup stays total (a NULL zone has no PG zone entity).
func (r TrainerInPlaceRow) ZoneIDOrZero() int64 {
	if r.ZoneID == nil {
		return 0
	}
	return *r.ZoneID
}

// TrainersInPlaceDivergenceFromIndex diffs the export ids carried by an index
// against the PG winning view. It is the single source for both the HTML
// disclosure and the API payload.
func TrainersInPlaceDivergenceFromIndex(idx TrainerInPlaceIndex, pg TrainerInPlacePG) TrainerInPlaceDivergence {
	return ComputeTrainersInPlaceDivergence(idx.exportIDs, pg)
}

// QueryTrainersInPlaceFacets returns the distinct export labels and zones with
// their held counts, used to build the facet option lists. One 502-row scan
// (~2 ms); the export has no zone-name table, so the caller joins PG names.
func QueryTrainersInPlaceFacets() (map[string]int64, map[int64]int64, error) {
	labels := map[string]int64{}
	zones := map[int64]int64{}
	pool, ctx, cancel, err := heldPoolOrErr()
	if err != nil {
		return nil, nil, err
	}
	defer cancel()
	rows, err := pool.Query(ctx, `SELECT COALESCE(subname,''), zone FROM public.pg_held_oracle_npcs WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_npcs")+` AND subname LIKE '%Trainer%'`, heldOracleOriginKey)
	if err != nil {
		return nil, nil, fmt.Errorf("query trainers.in_place facets: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var sub string
		var zone *int64
		if err := rows.Scan(&sub, &zone); err != nil {
			return nil, nil, fmt.Errorf("scan trainers.in_place facet: %w", err)
		}
		labels[sub]++
		if zone != nil && *zone > 0 {
			zones[*zone]++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate trainers.in_place facets: %w", err)
	}
	return labels, zones, nil
}

// WriteTrainerInPlaceFixturePG seeds a deterministic pg_held_oracle_npcs
// fixture shaped like the pinned export under a fresh source_snapshots row
// for the held origin: 502 labels = 298 zoned / 118 zone 0 / 86 NULL, with
// 1519=32, 1537=32, 1637=30 and 12=15, zone 40 empty, and the 7 export-only
// polestar ids present as NULL (251366, 251902, 254360, 255002, 256518,
// 258934, 263645). 3702 is deliberately NOT in the export: it is PG-only at
// zone 148. Because production reads the latest snapshot for the origin, the
// fresh snapshot (higher id) wins while it exists; the returned cleanup
// deletes exactly this fixture's snapshot (sidecar rows cascade) and asserts
// the deleted row counts, so no fixture row leaks into the real snapshot.
func WriteTrainerInPlaceFixturePG(ctx context.Context, pool *pgxpool.Pool) (int64, func(context.Context) error, error) {
	if pool == nil {
		return 0, nil, fmt.Errorf("WriteTrainerInPlaceFixturePG: nil pool")
	}
	// Build the full row set first, then seed snapshot + rows in ONE
	// transaction via CopyFrom: concurrent test processes sharing the
	// isolated DB only ever see the fixture fully committed or not at all
	// (latest-snapshot readers never observe a partial fixture).
	type fixtureRow struct {
		id   int64
		zone *int64
		sub  string
	}
	rows := make([]fixtureRow, 0, 502)
	nextID := int64(1000)
	add := func(id int64, zone *int64, sub string) {
		rows = append(rows, fixtureRow{id: id, zone: zone, sub: sub})
	}
	zoneCounts := []struct {
		zone int64
		n    int
	}{{1519, 32}, {1537, 32}, {1637, 30}, {1638, 26}, {1497, 24}, {1657, 24}, {12, 15}, {1, 21}, {14, 19}, {85, 13}, {141, 12}, {215, 10}}
	// 495 common rows: 298 zoned / 118 zero / 79 NULL.
	for _, zc := range zoneCounts {
		for i := 0; i < zc.n; i++ {
			z := zc.zone
			add(nextID, &z, "Mining Trainer")
			nextID++
		}
	}
	other := []int64{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 16, 17, 18, 19}
	for i := 0; i < 40; i++ {
		z := other[i%len(other)]
		add(nextID, &z, "Fishing Trainer")
		nextID++
	}
	zero := int64(0)
	for i := 0; i < 118; i++ {
		add(nextID, &zero, "Warrior Trainer")
		nextID++
	}
	for i := 0; i < 79; i++ {
		add(nextID, nil, "Hunter Trainer")
		nextID++
	}
	// 7 export-only NULL ids.
	exportOnly := []int64{251366, 251902, 254360, 255002, 256518, 258934, 263645}
	labels := []string{"Shaman Trainer", "Warrior Trainer", "Hunter Trainer", "Rogue Trainer", "Pet Trainer", "Warlock Trainer", "Fishing Trainer"}
	for i, id := range exportOnly {
		add(id, nil, labels[i])
	}

	token := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	sum := sha256.Sum256([]byte(token))
	filePath := "/tmp/held-trainers-fixture-" + token
	fileSHA := hex.EncodeToString(sum[:])
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, nil, fmt.Errorf("begin fixture tx: %w", err)
	}
	defer tx.Rollback(ctx)
	var snapshotID int64
	if err := tx.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1, '', '1.60.1.71619', $2, $3, 'test', 502) RETURNING snapshot_id`, heldOracleOriginKey, filePath, fileSHA).Scan(&snapshotID); err != nil {
		return 0, nil, fmt.Errorf("create fixture snapshot: %w", err)
	}
	inserted := int64(0)
	cleanup := func(cctx context.Context) error {
		ct, err := pool.Exec(cctx, `DELETE FROM public.pg_held_oracle_npcs WHERE snapshot_id = $1`, snapshotID)
		if err != nil {
			return fmt.Errorf("cleanup fixture npcs: %w", err)
		}
		if ct.RowsAffected() != inserted {
			return fmt.Errorf("cleanup fixture npcs deleted %d rows, want %d seeded", ct.RowsAffected(), inserted)
		}
		ct, err = pool.Exec(cctx, `DELETE FROM public.source_snapshots WHERE snapshot_id = $1`, snapshotID)
		if err != nil {
			return fmt.Errorf("cleanup fixture snapshot: %w", err)
		}
		if ct.RowsAffected() != 1 {
			return fmt.Errorf("cleanup fixture snapshot deleted %d rows, want 1", ct.RowsAffected())
		}
		return nil
	}
	copyRows := make([][]any, 0, len(rows))
	for _, r := range rows {
		copyRows = append(copyRows, []any{heldOracleOriginKey, snapshotID, r.id, fmt.Sprintf("Fixture NPC %d", r.id), r.zone, r.sub, int64(0), "", "", "", "world:polestar"})
	}
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "pg_held_oracle_npcs"}, []string{"origin_key", "snapshot_id", "id", "name", "zone", "subname", "spawn_count", "rare_status", "rare_src", "rare_build", "present_in"}, pgx.CopyFromRows(copyRows))
	if err != nil {
		return 0, nil, fmt.Errorf("seed fixture npcs: %w", err)
	}
	inserted = n
	if inserted != int64(len(rows)) {
		return 0, nil, fmt.Errorf("seed fixture npcs inserted %d rows, want %d", inserted, len(rows))
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, nil, fmt.Errorf("commit fixture: %w", err)
	}
	return snapshotID, cleanup, nil
}

// Divergent fixture ids a gate test asserts on.
const (
	fixtureExportOnlyID  int64 = 251366
	fixtureExportOnlyIDs       = 251902 //nolint:unused // documented companion id
	fixturePGOnlyID      int64 = 246152
	fixtureZone148ID     int64 = 3702
)
