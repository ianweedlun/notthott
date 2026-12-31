package oracle2

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

// FieldRow represents one row from public.v_field_provenance.
type FieldRow struct {
	Kind           string
	EntityID       string
	Property       string
	ValueJSON      string
	Rank           string
	Layer          string
	Source         string
	TargetBuild    string
	StatementCount int64
	AllStatements  string
}

// QueryFieldProvenance queries v_field_provenance for the given entity.
func QueryFieldProvenance(ctx context.Context, pool *pgxpool.Pool, kind, entityID string) ([]FieldRow, error) {
	const q = `
SELECT kind,
       entity_id,
       property,
       value_json::text,
       rank,
       layer,
       COALESCE(source, ''),
       COALESCE(target_build, ''),
       statement_count,
       COALESCE(all_statements, '')
  FROM public.v_field_provenance
 WHERE kind = $1 AND entity_id = $2
 ORDER BY property`

	rows, err := pool.Query(ctx, q, kind, entityID)
	if err != nil {
		return nil, fmt.Errorf("query v_field_provenance: %w", err)
	}
	defer rows.Close()

	var out []FieldRow
	for rows.Next() {
		var r FieldRow
		if err := rows.Scan(
			&r.Kind,
			&r.EntityID,
			&r.Property,
			&r.ValueJSON,
			&r.Rank,
			&r.Layer,
			&r.Source,
			&r.TargetBuild,
			&r.StatementCount,
			&r.AllStatements,
		); err != nil {
			return nil, fmt.Errorf("scan v_field_provenance: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate v_field_provenance: %w", err)
	}
	return out, nil
}

// ReproHashResult holds the deterministic content-hash and row counts.
type ReproHashResult struct {
	ReproHash  string `json:"reprohash"`
	Statements int64  `json:"statements"`
	Qualifiers int64  `json:"qualifiers"`
	Entities   int64  `json:"entities"`
}

// ComputeReproHash computes a deterministic SHA-256 over statements, qualifiers, and entities
// ordered by primary key.
func ComputeReproHash(ctx context.Context, pool *pgxpool.Pool) (ReproHashResult, error) {
	h := sha256.New()
	var res ReproHashResult

	// 1. statements ordered by guid
	sRows, err := pool.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(source_commit, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements
 ORDER BY guid`)
	if err != nil {
		return res, fmt.Errorf("query statements: %w", err)
	}
	for sRows.Next() {
		var guid, kind, eid, prop, val, rank, layer, src, srcCommit, build, ret string
		if err := sRows.Scan(&guid, &kind, &eid, &prop, &val, &rank, &layer, &src, &srcCommit, &build, &ret); err != nil {
			sRows.Close()
			return res, fmt.Errorf("scan statement: %w", err)
		}
		fmt.Fprintf(h, "S\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\n",
			guid, kind, eid, prop, val, rank, layer, src, srcCommit, build, ret)
		res.Statements++
	}
	if err := sRows.Err(); err != nil {
		sRows.Close()
		return res, fmt.Errorf("iterate statements: %w", err)
	}
	sRows.Close()

	// 2. qualifiers ordered by (guid, qualifier)
	qRows, err := pool.Query(ctx, `
SELECT guid, qualifier, COALESCE(value_json::text, '')
  FROM public.qualifiers
 ORDER BY guid, qualifier`)
	if err != nil {
		return res, fmt.Errorf("query qualifiers: %w", err)
	}
	for qRows.Next() {
		var guid, qual, val string
		if err := qRows.Scan(&guid, &qual, &val); err != nil {
			qRows.Close()
			return res, fmt.Errorf("scan qualifier: %w", err)
		}
		fmt.Fprintf(h, "Q\x00%s\x00%s\x00%s\n", guid, qual, val)
		res.Qualifiers++
	}
	if err := qRows.Err(); err != nil {
		qRows.Close()
		return res, fmt.Errorf("iterate qualifiers: %w", err)
	}
	qRows.Close()

	// 3. entities ordered by (kind, id)
	eRows, err := pool.Query(ctx, `
SELECT kind, id
  FROM public.entities
 ORDER BY kind, id`)
	if err != nil {
		return res, fmt.Errorf("query entities: %w", err)
	}
	for eRows.Next() {
		var kind, id string
		if err := eRows.Scan(&kind, &id); err != nil {
			eRows.Close()
			return res, fmt.Errorf("scan entity: %w", err)
		}
		fmt.Fprintf(h, "E\x00%s\x00%s\n", kind, id)
		res.Entities++
	}
	if err := eRows.Err(); err != nil {
		eRows.Close()
		return res, fmt.Errorf("iterate entities: %w", err)
	}
	eRows.Close()

	res.ReproHash = hex.EncodeToString(h.Sum(nil))
	return res, nil
}

// QueryEntityCounts returns record counts per entity kind from public.entities.
func QueryEntityCounts(ctx context.Context, pool *pgxpool.Pool) (map[string]int64, error) {
	rows, err := pool.Query(ctx, `SELECT kind, count(*)::bigint FROM public.entities GROUP BY kind`)
	if err != nil {
		return nil, fmt.Errorf("query entity counts: %w", err)
	}
	defer rows.Close()

	counts := make(map[string]int64)
	for rows.Next() {
		var kind string
		var n int64
		if err := rows.Scan(&kind, &n); err != nil {
			return nil, fmt.Errorf("scan entity count: %w", err)
		}
		counts[kind] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate entity counts: %w", err)
	}
	return counts, nil
}

// talentCountSQL derives the /talents overview talent total from the statement
// model: the sum of per-tab talent counts over the talent_tab entities. This is
// the same derivation the /talents surface renders (it sums each tab's
// tab_id-bearing talent rows), not the public.entities row count, which still
// carries the residual Classic-Era Talent entities (432) alongside the rebuilt
// Trait* set (467) in the pinned export. The two ID spaces are disjoint, so
// counting public.entities would show 432 while the rebuilt source has 467.
const talentCountSQL = `
WITH tab_counts AS (
    SELECT (value_json #>> '{}') AS tab_id, COUNT(*)::bigint AS n
      FROM public.v_field_provenance
     WHERE kind = 'talent' AND property = 'tab_id'
     GROUP BY 1
), tabs AS (
    SELECT DISTINCT entity_id
      FROM public.v_field_provenance
     WHERE kind = 'talent_tab'
)
SELECT COALESCE((SELECT SUM(n) FROM tab_counts tc
                  WHERE tc.tab_id IN (SELECT entity_id FROM tabs)), 0)::bigint`

// QueryTalentCount returns the talent total the /talents overview renders, read
// from the statement model through the same tab-keyed derivation as the
// /talents surface. It must not be replaced by a public.entities count: the
// residual Classic-Era Talent rows are a separate ID space and would report 432
// instead of the rebuilt Trait*-derived 467.
func QueryTalentCount(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	var n int64
	if err := pool.QueryRow(ctx, talentCountSQL).Scan(&n); err != nil {
		return 0, fmt.Errorf("query talent count: %w", err)
	}
	return n, nil
}

// BuildMeta holds summary metadata from the statement store for the page chrome drawer.
type BuildMeta struct {
	TargetBuild    string
	StatementCount int64
}

// QueryBuildMeta returns the pinned target_build and total statement count from public.statements.
func QueryBuildMeta(ctx context.Context, pool *pgxpool.Pool) (BuildMeta, error) {
	var meta BuildMeta
	err := pool.QueryRow(ctx, `
SELECT COALESCE(MAX(target_build), ''), COUNT(*)::bigint
  FROM public.statements`).Scan(&meta.TargetBuild, &meta.StatementCount)
	if err != nil {
		return meta, fmt.Errorf("query build meta: %w", err)
	}
	return meta, nil
}

// QueryEntityExists reports whether (kind, entityID) exists in public.entities.
func QueryEntityExists(ctx context.Context, pool *pgxpool.Pool, kind, entityID string) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.entities WHERE kind = $1 AND id = $2)`, kind, entityID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("query entity exists: %w", err)
	}
	return exists, nil
}

// StatementRow represents a single statement row plus any conflict_with_layer qualifier.
type StatementRow struct {
	GUID          string
	Kind          string
	EntityID      string
	Property      string
	ValueJSON     string
	Rank          string
	Layer         string
	Source        string
	SourceCommit  string
	TargetBuild   string
	RetrievedAt   string
	ConflictValue string
}

// QueryEntityStatements returns all statements (and conflict qualifiers) for (kind, entityID).
func QueryEntityStatements(ctx context.Context, pool *pgxpool.Pool, kind, entityID string) ([]StatementRow, error) {
	const q = `
SELECT s.guid,
       s.kind,
       s.entity_id,
       s.property,
       s.value_json::text,
       s.rank,
       s.layer,
       COALESCE(s.source, ''),
       COALESCE(s.target_build, ''),
       COALESCE(s.retrieved_at, ''),
       COALESCE(q.value_json::text, '')
  FROM public.statements s
  LEFT JOIN public.qualifiers q
    ON q.guid = s.guid AND q.qualifier = 'conflict_with_layer'
 WHERE s.kind = $1 AND s.entity_id = $2
 ORDER BY s.property, s.rank DESC, s.guid ASC`

	rows, err := pool.Query(ctx, q, kind, entityID)
	if err != nil {
		return nil, fmt.Errorf("query entity statements: %w", err)
	}
	defer rows.Close()

	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(
			&r.GUID,
			&r.Kind,
			&r.EntityID,
			&r.Property,
			&r.ValueJSON,
			&r.Rank,
			&r.Layer,
			&r.Source,
			&r.TargetBuild,
			&r.RetrievedAt,
			&r.ConflictValue,
		); err != nil {
			return nil, fmt.Errorf("scan statement row: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate statement rows: %w", err)
	}
	return out, nil
}

// EntityRef identifies a linked entity by kind and ID.
type EntityRef struct {
	Kind string
	ID   string
}

// ResolveEntityNames batch-resolves display names (name/title) from v_field_provenance.
func ResolveEntityNames(ctx context.Context, pool *pgxpool.Pool, refs []EntityRef) (map[EntityRef]string, error) {
	out := make(map[EntityRef]string)
	if len(refs) == 0 {
		return out, nil
	}
	byKind := make(map[string][]string)
	seen := make(map[EntityRef]bool)
	for _, ref := range refs {
		if ref.Kind == "" || ref.ID == "" || seen[ref] {
			continue
		}
		seen[ref] = true
		byKind[ref.Kind] = append(byKind[ref.Kind], ref.ID)
	}
	for kind, ids := range byKind {
		prop := "name"
		if kind == "quest" {
			prop = "title"
		}
		rows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}'
  FROM public.v_field_provenance
 WHERE kind = $1 AND property = $2 AND entity_id = ANY($3)`, kind, prop, ids)
		if err != nil {
			return nil, fmt.Errorf("resolve entity names (%s): %w", kind, err)
		}
		for rows.Next() {
			var eid string
			var name *string
			if err := rows.Scan(&eid, &name); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan entity name: %w", err)
			}
			if name != nil && *name != "" {
				out[EntityRef{Kind: kind, ID: eid}] = *name
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("iterate entity names: %w", err)
		}
		rows.Close()
	}
	return out, nil
}

// QueryZoneNames returns a map of zone ID -> zone name derived from quest statements.
func QueryZoneNames(ctx context.Context, pool *pgxpool.Pool) (map[int]string, error) {
	rows, err := pool.Query(ctx, `
SELECT DISTINCT (z.value_json #>> '{}')::int AS zone_id,
                zn.value_json #>> '{}' AS zone_name
  FROM public.v_field_provenance z
  JOIN public.v_field_provenance zn
    ON zn.kind = z.kind AND zn.entity_id = z.entity_id AND zn.property = 'zone_name'
 WHERE z.kind = 'quest' AND z.property = 'zone'
   AND (z.value_json #>> '{}') ~ '^-?[0-9]+$'
   AND COALESCE(zn.value_json #>> '{}', '') <> ''`)
	if err != nil {
		return nil, fmt.Errorf("query zone names: %w", err)
	}
	defer rows.Close()

	out := make(map[int]string)
	for rows.Next() {
		var zid int
		var zname string
		if err := rows.Scan(&zid, &zname); err != nil {
			return nil, fmt.Errorf("scan zone name: %w", err)
		}
		out[zid] = zname
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate zone names: %w", err)
	}

	// Fallback: zone ids that appear only on NPC/item facets are absent from the
	// quest-derived map above. Fill missing positive ids from the PG zone entity
	// name property (kind='zone', property='name'). Existing quest-derived labels
	// are never overwritten, and a fallback failure must not fail the caller.
	fbRows, fbErr := pool.Query(ctx, `
SELECT entity_id::bigint AS zone_id,
       value_json #>> '{}' AS zone_name
  FROM public.v_field_provenance
 WHERE kind = 'zone' AND property = 'name'
   AND entity_id ~ '^[0-9]+$'
   AND COALESCE(value_json #>> '{}', '') <> ''`)
	if fbErr != nil {
		log.Printf("oracle2: QueryZoneNames fallback zone query failed: %v", fbErr)
		return out, nil
	}
	fallback := make(map[int]string)
	scanFailed := false
	for fbRows.Next() {
		var zid int
		var zname string
		if scanErr := fbRows.Scan(&zid, &zname); scanErr != nil {
			log.Printf("oracle2: QueryZoneNames fallback zone scan failed: %v", scanErr)
			scanFailed = true
			break
		}
		fallback[zid] = zname
	}
	if iterErr := fbRows.Err(); iterErr != nil {
		log.Printf("oracle2: QueryZoneNames fallback zone iteration failed: %v", iterErr)
		scanFailed = true
	}
	fbRows.Close()
	if !scanFailed {
		mergeMissingZoneNames(out, fallback)
	}
	return out, nil
}

// mergeMissingZoneNames fills dst with zone names from rows only for positive
// ids not already present in dst; existing quest-derived labels are preserved
// byte-identical, and ids <= 0 or empty names are skipped.
func mergeMissingZoneNames(dst map[int]string, rows map[int]string) {
	for zid, zname := range rows {
		if zid <= 0 || zname == "" {
			continue
		}
		if _, exists := dst[zid]; exists {
			continue
		}
		dst[zid] = zname
	}
}

// BrowseFilter holds parsed URL filter parameters for record browse pages.
type BrowseFilter struct {
	Query            string
	Quality          string // "", "unknown", or int string
	Slot             string // "", or int string
	Class            string // "", or int string (Item ClassID from item_detail.class_id)
	Subclass         string // "", or non-negative int string (item_detail.subclass_id)
	RequiredLevelMin *int
	RequiredLevelMax *int
	Power            string // spell primary resource token (spell.power_cost), e.g. "Mana"
	Rank             string // spell rank string (matches spell.subtext "Rank N")
	ClassSet         string // "", or player class SpellClassSet string ("3".."11") from client SpellClassOptions
	Zone             string // "", "unknown", or int string
	Side             string // "", "unknown", or int string
	ClassBit         int    // 0 = unset; verified quest RequiredClasses bit (1,2,4,8,16,64,128,256,1024)
	StatToken        string // item stat filter canonical token (sidecar item_stats); "" = unset
	StatTypeID       int    // item stat filter ItemModType ID; >0 activates the item_stats EXISTS semi-join
	StatMin          int    // minimum value_int for StatTypeID (<1 defaults to 1 when StatTypeID > 0)
	LevelMin         *int
	LevelMax         *int
	LevelUnknown     bool
	Page             int
	PageSize         int
}

// BrowseRow represents one record in a browse list.
type BrowseRow struct {
	ID        string
	Name      string
	Quality   *int
	Level     *int
	ZoneID    *int
	Slot      *int
	Side      *int
	Subname   string
	IconID    int64
	PowerCost *string
}

// BrowseResult holds a page of browse results and total count.
type BrowseResult struct {
	Rows     []BrowseRow
	Total    int64
	Page     int
	PageSize int
}

// SelectOption represents one option in a browse filter <select>.
type SelectOption struct {
	Value string
	Label string
}

// BrowseOptions holds available filter options derived from statement views.
type BrowseOptions struct {
	Qualities    []int
	Slots        []int
	Zones        []int
	Sides        []int
	HasNullZone  bool
	HasNullLevel bool
	HasNullSide  bool
	ZoneNames    map[int]string
}

// QueryBrowseOptions inspects v_field_provenance for distinct filter values of kind.
func QueryBrowseOptions(ctx context.Context, pool *pgxpool.Pool, kind string) (BrowseOptions, error) {
	var opts BrowseOptions
	zoneNames, err := QueryZoneNames(ctx, pool)
	if err != nil {
		return opts, err
	}
	opts.ZoneNames = zoneNames

	distinctInts := func(prop string) ([]int, error) {
		rows, err := pool.Query(ctx, `
SELECT DISTINCT (value_json #>> '{}')::int
  FROM public.v_field_provenance
 WHERE kind = $1 AND property = $2
   AND (value_json #>> '{}') ~ '^-?[0-9]+$'
 ORDER BY 1`, kind, prop)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []int
		for rows.Next() {
			var v int
			if err := rows.Scan(&v); err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, rows.Err()
	}

	hasMissing := func(prop string) (bool, error) {
		var has bool
		err := pool.QueryRow(ctx, `
SELECT EXISTS(
  SELECT 1 FROM public.entities e
  WHERE e.kind = $1
    AND NOT EXISTS(
      SELECT 1 FROM public.v_field_provenance v
      WHERE v.kind = e.kind AND v.entity_id = e.id AND v.property = $2
    )
)`, kind, prop).Scan(&has)
		return has, err
	}

	switch kind {
	case "item":
		if opts.Qualities, err = distinctInts("quality"); err != nil {
			return opts, err
		}
		if opts.Slots, err = distinctInts("inventory_type"); err != nil {
			return opts, err
		}
	case "quest":
		if opts.Zones, err = distinctInts("zone"); err != nil {
			return opts, err
		}
		if opts.Sides, err = distinctInts("side"); err != nil {
			return opts, err
		}
		if opts.HasNullZone, err = hasMissing("zone"); err != nil {
			return opts, err
		}
		if opts.HasNullLevel, err = hasMissing("level"); err != nil {
			return opts, err
		}
		if opts.HasNullSide, err = hasMissing("side"); err != nil {
			return opts, err
		}
	case "npc":
		if opts.Zones, err = distinctInts("zone"); err != nil {
			return opts, err
		}
		if opts.HasNullZone, err = hasMissing("zone"); err != nil {
			return opts, err
		}
	case "object":
		if opts.Zones, err = distinctInts("zone"); err != nil {
			return opts, err
		}
		if opts.HasNullZone, err = hasMissing("zone"); err != nil {
			return opts, err
		}
	}
	return opts, nil
}

// QueryBrowseRecords returns filtered, paginated browse rows for kind from v_field_provenance.
func QueryBrowseRecords(ctx context.Context, pool *pgxpool.Pool, kind string, f BrowseFilter) (BrowseResult, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 50
	}
	if f.PageSize > 100 {
		f.PageSize = 100
	}
	if kind == "item" {
		return queryItemBrowseRecords(ctx, pool, f)
	}

	nameProp := "name"
	if kind == "quest" {
		nameProp = "title"
	}

	var joins []string
	var postJoins []string
	var where []string
	var args []any
	argIdx := 1
	addArg := func(v any) string {
		args = append(args, v)
		ph := fmt.Sprintf("$%d", argIdx)
		argIdx++
		return ph
	}

	where = append(where, fmt.Sprintf("e.kind = %s", addArg(kind)))

	// Name / title join (always pre-limit: ORDER BY references it).
	joins = append(joins, fmt.Sprintf(
		"LEFT JOIN public.v_field_provenance n ON n.kind = e.kind AND n.entity_id = e.id AND n.property = %s",
		addArg(nameProp),
	))

	if f.Query != "" {
		where = append(where, fmt.Sprintf("COALESCE(n.value_json #>> '{}', '') ILIKE %s", addArg("%"+f.Query+"%")))
	}

	// D1: display-only joins (aliases never referenced by WHERE) run AFTER the
	// inner LIMIT/OFFSET over the page so they execute as PK index scans for page
	// rows rather than hashing 25k+ rows per extra property before sorting.
	// field_provenance_mat is unique on (kind, entity_id, property) and e.id is
	// unique per kind, so deferring functional LEFT JOINs past this deterministic
	// LIMIT (unique e.id final tiebreak) is row-for-row identical. Filter joins
	// stay pre-limit and their value_json is projected through subquery s.
	preProps := map[string]bool{"n": true}
	colJSON := func(a string) string {
		if preProps[a] {
			return "s." + a + "_json"
		}
		return a + ".value_json"
	}
	var selectCols []string
	selectCols = append(selectCols, "s.id AS id", "COALESCE(s.name_json #>> '{}', '') AS name")

	switch kind {
	case "item":
		if f.Quality != "" {
			joins = append(joins, "LEFT JOIN public.v_field_provenance q ON q.kind = e.kind AND q.entity_id = e.id AND q.property = 'quality'")
			preProps["q"] = true
		} else {
			postJoins = append(postJoins, "LEFT JOIN public.v_field_provenance q ON q.kind = s.kind AND q.entity_id = s.id AND q.property = 'quality'")
		}
		if f.LevelMin != nil || f.LevelMax != nil {
			joins = append(joins, "LEFT JOIN public.v_field_provenance il ON il.kind = e.kind AND il.entity_id = e.id AND il.property = 'item_level'")
			preProps["il"] = true
		} else {
			postJoins = append(postJoins, "LEFT JOIN public.v_field_provenance il ON il.kind = s.kind AND il.entity_id = s.id AND il.property = 'item_level'")
		}
		if f.Slot != "" {
			joins = append(joins, "LEFT JOIN public.v_field_provenance sl ON sl.kind = e.kind AND sl.entity_id = e.id AND sl.property = 'inventory_type'")
			preProps["sl"] = true
		} else {
			postJoins = append(postJoins, "LEFT JOIN public.v_field_provenance sl ON sl.kind = s.kind AND sl.entity_id = s.id AND sl.property = 'inventory_type'")
		}
		postJoins = append(postJoins, "LEFT JOIN public.v_field_provenance ic ON ic.kind = s.kind AND ic.entity_id = s.id AND ic.property = 'icon_id'")
		selectCols = append(selectCols,
			colJSON("q")+" #>> '{}' AS quality",
			colJSON("il")+" #>> '{}' AS level",
			"NULL::text AS zone_id",
			colJSON("sl")+" #>> '{}' AS slot",
			"NULL::text AS side",
			"'' AS subname",
			colJSON("ic")+" #>> '{}' AS icon_id",
			"NULL::text AS power_cost",
		)
		if f.Quality == "unknown" {
			where = append(where, "q.value_json IS NULL")
		} else if f.Quality != "" {
			where = append(where, fmt.Sprintf("(q.value_json #>> '{}') = %s", addArg(f.Quality)))
		}
		if f.Slot != "" {
			where = append(where, fmt.Sprintf("(sl.value_json #>> '{}') = %s", addArg(f.Slot)))
		}
		if f.LevelMin != nil {
			where = append(where, fmt.Sprintf("(il.value_json #>> '{}') ~ '^-?[0-9]+$' AND (il.value_json #>> '{}')::int >= %s", addArg(*f.LevelMin)))
		}
		if f.LevelMax != nil {
			where = append(where, fmt.Sprintf("(il.value_json #>> '{}') ~ '^-?[0-9]+$' AND (il.value_json #>> '{}')::int <= %s", addArg(*f.LevelMax)))
		}

	case "quest":
		if f.LevelUnknown || f.LevelMin != nil || f.LevelMax != nil {
			joins = append(joins, "LEFT JOIN public.v_field_provenance lv ON lv.kind = e.kind AND lv.entity_id = e.id AND lv.property = 'level'")
			preProps["lv"] = true
		} else {
			postJoins = append(postJoins, "LEFT JOIN public.v_field_provenance lv ON lv.kind = s.kind AND lv.entity_id = s.id AND lv.property = 'level'")
		}
		if f.Zone != "" {
			joins = append(joins, "LEFT JOIN public.v_field_provenance zn ON zn.kind = e.kind AND zn.entity_id = e.id AND zn.property = 'zone'")
			preProps["zn"] = true
		} else {
			postJoins = append(postJoins, "LEFT JOIN public.v_field_provenance zn ON zn.kind = s.kind AND zn.entity_id = s.id AND zn.property = 'zone'")
		}
		if f.Side != "" {
			joins = append(joins, "LEFT JOIN public.v_field_provenance sd ON sd.kind = e.kind AND sd.entity_id = e.id AND sd.property = 'side'")
			preProps["sd"] = true
		} else {
			postJoins = append(postJoins, "LEFT JOIN public.v_field_provenance sd ON sd.kind = s.kind AND sd.entity_id = s.id AND sd.property = 'side'")
		}
		selectCols = append(selectCols,
			"NULL::text AS quality",
			colJSON("lv")+" #>> '{}' AS level",
			colJSON("zn")+" #>> '{}' AS zone_id",
			"NULL::text AS slot",
			colJSON("sd")+" #>> '{}' AS side",
			"'' AS subname",
			"NULL::text AS icon_id",
			"NULL::text AS power_cost",
		)
		if f.Zone == "unknown" {
			where = append(where, "zn.value_json IS NULL")
		} else if f.Zone != "" {
			where = append(where, fmt.Sprintf("(zn.value_json #>> '{}') = %s", addArg(f.Zone)))
		}
		if f.Side == "unknown" {
			where = append(where, "sd.value_json IS NULL")
		} else if f.Side != "" {
			where = append(where, fmt.Sprintf("(sd.value_json #>> '{}') = %s", addArg(f.Side)))
		}
		if f.ClassBit > 0 {
			// Class-specific quests only: non-zero RequiredClasses mask with
			// bit overlap (OR semantics for multi-class masks). Parameterized
			// PK semi-join on field_provenance_mat (never v_field_provenance).
			bitPH := addArg(f.ClassBit)
			where = append(where, "EXISTS (SELECT 1 FROM public.field_provenance_mat qc WHERE qc.kind = 'quest' AND qc.entity_id = e.id AND qc.property = 'classes' AND (qc.value_json #>> '{}') ~ '^-?[0-9]+$' AND (qc.value_json #>> '{}')::int <> 0 AND ((qc.value_json #>> '{}')::int & "+bitPH+") <> 0)")
		}
		if f.LevelUnknown {
			where = append(where, "lv.value_json IS NULL")
		} else {
			if f.LevelMin != nil {
				where = append(where, fmt.Sprintf("(lv.value_json #>> '{}') ~ '^-?[0-9]+$' AND LEAST((lv.value_json #>> '{}')::int, 60) >= %s", addArg(*f.LevelMin)))
			}
			if f.LevelMax != nil {
				where = append(where, fmt.Sprintf("(lv.value_json #>> '{}') ~ '^-?[0-9]+$' AND LEAST((lv.value_json #>> '{}')::int, 60) <= %s", addArg(*f.LevelMax)))
			}
		}

	case "npc":
		if f.LevelMin != nil || f.LevelMax != nil {
			joins = append(joins, "LEFT JOIN public.v_field_provenance lv ON lv.kind = e.kind AND lv.entity_id = e.id AND lv.property = 'level'")
			preProps["lv"] = true
		} else {
			postJoins = append(postJoins, "LEFT JOIN public.v_field_provenance lv ON lv.kind = s.kind AND lv.entity_id = s.id AND lv.property = 'level'")
		}
		if f.Zone != "" {
			joins = append(joins, "LEFT JOIN public.v_field_provenance zn ON zn.kind = e.kind AND zn.entity_id = e.id AND zn.property = 'zone'")
			preProps["zn"] = true
		} else {
			postJoins = append(postJoins, "LEFT JOIN public.v_field_provenance zn ON zn.kind = s.kind AND zn.entity_id = s.id AND zn.property = 'zone'")
		}
		postJoins = append(postJoins, "LEFT JOIN public.v_field_provenance sn ON sn.kind = s.kind AND sn.entity_id = s.id AND sn.property = 'subname'")
		selectCols = append(selectCols,
			"NULL::text AS quality",
			colJSON("lv")+" #>> '{}' AS level",
			colJSON("zn")+" #>> '{}' AS zone_id",
			"NULL::text AS slot",
			"NULL::text AS side",
			"COALESCE("+colJSON("sn")+" #>> '{}', '') AS subname",
			"NULL::text AS icon_id",
			"NULL::text AS power_cost",
		)
		if f.Zone == "unknown" {
			where = append(where, "zn.value_json IS NULL")
		} else if f.Zone != "" {
			where = append(where, fmt.Sprintf("(zn.value_json #>> '{}') = %s", addArg(f.Zone)))
		}
		// NPC level is stored as a 2-element JSON array [low, high]; filters use band overlap.
		if f.LevelMin != nil {
			where = append(where, fmt.Sprintf("jsonb_typeof(lv.value_json) = 'array' AND (lv.value_json->>1) ~ '^-?[0-9]+$' AND (lv.value_json->>1)::int >= %s", addArg(*f.LevelMin)))
		}
		if f.LevelMax != nil {
			where = append(where, fmt.Sprintf("jsonb_typeof(lv.value_json) = 'array' AND (lv.value_json->>0) ~ '^-?[0-9]+$' AND (lv.value_json->>0)::int <= %s", addArg(*f.LevelMax)))
		}

	case "object":
		if f.Zone != "" {
			joins = append(joins, "LEFT JOIN public.v_field_provenance zn ON zn.kind = e.kind AND zn.entity_id = e.id AND zn.property = 'zone'")
			preProps["zn"] = true
		} else {
			postJoins = append(postJoins, "LEFT JOIN public.v_field_provenance zn ON zn.kind = s.kind AND zn.entity_id = s.id AND zn.property = 'zone'")
		}
		selectCols = append(selectCols,
			"NULL::text AS quality",
			"NULL::text AS level",
			colJSON("zn")+" #>> '{}' AS zone_id",
			"NULL::text AS slot",
			"NULL::text AS side",
			"'' AS subname",
			"NULL::text AS icon_id",
			"NULL::text AS power_cost",
		)
		if f.Zone == "unknown" {
			where = append(where, "zn.value_json IS NULL")
		} else if f.Zone != "" {
			where = append(where, fmt.Sprintf("(zn.value_json #>> '{}') = %s", addArg(f.Zone)))
		}

	case "spell":
		postJoins = append(postJoins,
			"LEFT JOIN public.v_field_provenance ic ON ic.kind = s.kind AND ic.entity_id = s.id AND ic.property = 'icon_id'",
			"LEFT JOIN public.v_field_provenance pc ON pc.kind = s.kind AND pc.entity_id = s.id AND pc.property = 'power_cost'",
		)
		selectCols = append(selectCols,
			"NULL::text AS quality",
			"NULL::text AS level",
			"NULL::text AS zone_id",
			"NULL::text AS slot",
			"NULL::text AS side",
			"'' AS subname",
			colJSON("ic")+" #>> '{}' AS icon_id",
			colJSON("pc")+" #>> '{}' AS power_cost",
		)
		if f.Power != "" {
			where = append(where, "EXISTS (SELECT 1 FROM public.field_provenance_mat fpc WHERE fpc.kind = 'spell' AND fpc.entity_id = e.id AND fpc.property = 'power_cost' AND substring(fpc.value_json #>> '{}' from '^[0-9]+%? ([A-Za-z]+)') = "+addArg(f.Power)+")")
		}
		if f.Rank != "" {
			where = append(where, "EXISTS (SELECT 1 FROM public.field_provenance_mat fpc WHERE fpc.kind = 'spell' AND fpc.entity_id = e.id AND fpc.property = 'subtext' AND (fpc.value_json #>> '{}') = "+addArg("Rank "+f.Rank)+")")
		}
		if f.ClassSet != "" {
			// Localized client SpellClassOptions semi-join: resolve only the
			// distinct SpellIDs for this player class_set (a few hundred IDs),
			// then match held spell winners via PK ANY($ids::text[]).
			csIDs, csErr := querySpellIDsForClassSet(ctx, f.ClassSet)
			if csErr != nil {
				return BrowseResult{}, csErr
			}
			where = append(where, "e.id = ANY("+addArg(csIDs)+"::text[])")
		}

	default:
		// Any other kind has no kind-specific index columns; emit
		// the generic NULL set so the row scan shape stays constant.
		selectCols = append(selectCols,
			"NULL::text AS quality",
			"NULL::text AS level",
			"NULL::text AS zone_id",
			"NULL::text AS slot",
			"NULL::text AS side",
			"'' AS subname",
			"NULL::text AS icon_id",
			"NULL::text AS power_cost",
		)
	}

	// countSQL joins only properties referenced in WHERE (pre-limit joins).
	preFromWhere := "FROM public.entities e " + strings.Join(joins, " ") + " WHERE " + strings.Join(where, " AND ")
	countSQL := "SELECT COUNT(DISTINCT e.id)::bigint " + preFromWhere

	var total int64
	if err := pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return BrowseResult{}, fmt.Errorf("count browse records (%s): %w", kind, err)
	}

	limitPH := addArg(f.PageSize)
	offsetPH := addArg((f.Page - 1) * f.PageSize)
	innerCols := []string{"e.id", "e.kind", "n.value_json AS name_json"}
	for _, a := range []string{"q", "il", "sl", "lv", "zn", "sd", "sn"} {
		if preProps[a] {
			innerCols = append(innerCols, a+".value_json AS "+a+"_json")
		}
	}
	innerName := "COALESCE(n.value_json #>> '{}', '')"
	innerIDOrder := "(CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC, e.id ASC"
	outerName := "COALESCE(s.name_json #>> '{}', '')"
	outerIDOrder := "(CASE WHEN s.id ~ '^[0-9]+$' THEN s.id::bigint ELSE 0 END) ASC, s.id ASC"
	innerOrder := "ORDER BY (" + innerName + " = '') ASC, lower(" + innerName + ") ASC, " + innerIDOrder
	outerOrder := "ORDER BY (" + outerName + " = '') ASC, lower(" + outerName + ") ASC, " + outerIDOrder
	if BrowseCuratedKind(kind) {
		// QA-91 RED-2: real named rows first; test/placeholder/dev rows and
		// duplicate-name copies sort after them. The raw match count is
		// unchanged, so the "of N" total still reconciles with every row.
		occ := BrowseNameOccurrenceNumberSQL(innerName, "e.id")
		innerCols = append(innerCols, occ+" AS name_rn")
		innerOrder = "ORDER BY (" + innerName + " = '') ASC, " + BrowseNameDeprioritizedSQL(kind, innerName) + " ASC, (" + occ + " > 1) ASC, lower(" + innerName + ") ASC, " + innerIDOrder
		outerOrder = "ORDER BY (" + outerName + " = '') ASC, " + BrowseNameDeprioritizedSQL(kind, outerName) + " ASC, (s.name_rn > 1) ASC, lower(" + outerName + ") ASC, " + outerIDOrder
	}
	outerFrom := "FROM (SELECT " + strings.Join(innerCols, ", ") + " " + preFromWhere + " " + innerOrder + " LIMIT " + limitPH + " OFFSET " + offsetPH + ") s"
	if len(postJoins) > 0 {
		outerFrom += " " + strings.Join(postJoins, " ")
	}
	listSQL := fmt.Sprintf(
		"SELECT %s %s %s",
		strings.Join(selectCols, ", "),
		outerFrom,
		outerOrder,
	)

	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return BrowseResult{}, fmt.Errorf("query browse records (%s): %w", kind, err)
	}
	defer rows.Close()

	parseOptInt := func(s *string) *int {
		if s == nil || *s == "" {
			return nil
		}
		v, err := strconv.Atoi(*s)
		if err != nil {
			return nil
		}
		return &v
	}

	var out []BrowseRow
	for rows.Next() {
		var id, name, subname string
		var qStr, lvStr, zStr, slStr, sdStr, icStr, pcStr *string
		if err := rows.Scan(&id, &name, &qStr, &lvStr, &zStr, &slStr, &sdStr, &subname, &icStr, &pcStr); err != nil {
			return BrowseResult{}, fmt.Errorf("scan browse row: %w", err)
		}
		var iconID int64
		if icPtr := parseOptInt(icStr); icPtr != nil && *icPtr > 0 {
			iconID = int64(*icPtr)
		}
		out = append(out, BrowseRow{
			ID:        id,
			Name:      name,
			Quality:   parseOptInt(qStr),
			Level:     parseOptInt(lvStr),
			ZoneID:    parseOptInt(zStr),
			Slot:      parseOptInt(slStr),
			Side:      parseOptInt(sdStr),
			Subname:   subname,
			IconID:    iconID,
			PowerCost: pcStr,
		})
	}
	if err := rows.Err(); err != nil {
		return BrowseResult{}, fmt.Errorf("iterate browse rows: %w", err)
	}

	return BrowseResult{
		Rows:     out,
		Total:    total,
		Page:     f.Page,
		PageSize: f.PageSize,
	}, nil
}

// ErrItemStatsSidecarMissing reports that the item_stats sidecar table is not
// visible in the current search_path while a stat filter was requested.
var ErrItemStatsSidecarMissing = errors.New("item_stats sidecar not loaded")

// queryItemBrowseRecords runs item browse as one statement on field_provenance_mat:
// drive from the most selective equality predicate, probe additional properties via
// PK semi-joins (EXISTS on unique (kind, entity_id, property)), and LEFT JOIN name on
// the candidate set (LEFT JOIN also pins name probes after the driving set rather than
// letting multi-alias view joins fan out or pick a 32k-row driving scan). Computing
// COUNT(*) OVER() before LIMIT avoids a second count query over the same join tree.
// Display-only columns join after the inner LIMIT (D1 deferred display joins).
func queryItemBrowseRecords(ctx context.Context, pool *pgxpool.Pool, f BrowseFilter) (BrowseResult, error) {
	var where []string
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	idExpr := "m.id"
	fromSQL := "public.entities m"
	usedQuality, usedSlot := false, false
	usedSubclass, usedReqLevel := false, false

	switch {
	case f.Class != "":
		// Item class filter matches item_detail.class_id (item_detail entity_id == item id).
		idExpr = "m.entity_id"
		fromSQL = "public.field_provenance_mat m"
		where = append(where, "m.kind = 'item_detail' AND m.property = 'class_id' AND (m.value_json #>> '{}') = "+addArg(f.Class))
	case f.Quality != "" && f.Quality != "unknown":
		idExpr = "m.entity_id"
		fromSQL = "public.field_provenance_mat m"
		usedQuality = true
		where = append(where, "m.kind = 'item' AND m.property = 'quality' AND (m.value_json #>> '{}') = "+addArg(f.Quality))
	case f.Slot != "":
		idExpr = "m.entity_id"
		fromSQL = "public.field_provenance_mat m"
		usedSlot = true
		where = append(where, "m.kind = 'item' AND m.property = 'inventory_type' AND (m.value_json #>> '{}') = "+addArg(f.Slot))
	case f.Subclass != "":
		idExpr = "m.entity_id"
		fromSQL = "public.field_provenance_mat m"
		usedSubclass = true
		where = append(where, "m.kind = 'item_detail' AND m.property = 'subclass_id' AND (m.value_json #>> '{}') = "+addArg(f.Subclass))
	case f.RequiredLevelMin != nil || f.RequiredLevelMax != nil:
		idExpr = "m.entity_id"
		fromSQL = "public.field_provenance_mat m"
		usedReqLevel = true
		where = append(where, "m.kind = 'item' AND m.property = 'required_level' AND (m.value_json #>> '{}') ~ '^-?[0-9]+$'")
		if f.RequiredLevelMin != nil {
			where = append(where, "(m.value_json #>> '{}')::int >= "+addArg(*f.RequiredLevelMin))
		}
		if f.RequiredLevelMax != nil {
			where = append(where, "(m.value_json #>> '{}')::int <= "+addArg(*f.RequiredLevelMax))
		}
	default:
		where = append(where, "m.kind = 'item'")
	}

	if !usedQuality {
		if f.Quality == "unknown" {
			where = append(where, "NOT EXISTS (SELECT 1 FROM public.field_provenance_mat q WHERE q.kind = 'item' AND q.entity_id = "+idExpr+" AND q.property = 'quality')")
		} else if f.Quality != "" {
			where = append(where, "EXISTS (SELECT 1 FROM public.field_provenance_mat q WHERE q.kind = 'item' AND q.entity_id = "+idExpr+" AND q.property = 'quality' AND (q.value_json #>> '{}') = "+addArg(f.Quality)+")")
		}
	}
	if f.Slot != "" && !usedSlot {
		where = append(where, "EXISTS (SELECT 1 FROM public.field_provenance_mat sl WHERE sl.kind = 'item' AND sl.entity_id = "+idExpr+" AND sl.property = 'inventory_type' AND (sl.value_json #>> '{}') = "+addArg(f.Slot)+")")
	}
	var lvConds []string
	if f.LevelMin != nil {
		lvConds = append(lvConds, "(il.value_json #>> '{}')::int >= "+addArg(*f.LevelMin))
	}
	if f.LevelMax != nil {
		lvConds = append(lvConds, "(il.value_json #>> '{}')::int <= "+addArg(*f.LevelMax))
	}
	if len(lvConds) > 0 {
		where = append(where, "EXISTS (SELECT 1 FROM public.field_provenance_mat il WHERE il.kind = 'item' AND il.entity_id = "+idExpr+" AND il.property = 'item_level' AND (il.value_json #>> '{}') ~ '^-?[0-9]+$' AND "+strings.Join(lvConds, " AND ")+")")
	}
	if f.Subclass != "" && !usedSubclass {
		where = append(where, "EXISTS (SELECT 1 FROM public.field_provenance_mat sub WHERE sub.kind = 'item_detail' AND sub.entity_id = "+idExpr+" AND sub.property = 'subclass_id' AND (sub.value_json #>> '{}') = "+addArg(f.Subclass)+")")
	}
	if !usedReqLevel && (f.RequiredLevelMin != nil || f.RequiredLevelMax != nil) {
		var rlConds []string
		if f.RequiredLevelMin != nil {
			rlConds = append(rlConds, "(rl.value_json #>> '{}')::int >= "+addArg(*f.RequiredLevelMin))
		}
		if f.RequiredLevelMax != nil {
			rlConds = append(rlConds, "(rl.value_json #>> '{}')::int <= "+addArg(*f.RequiredLevelMax))
		}
		where = append(where, "EXISTS (SELECT 1 FROM public.field_provenance_mat rl WHERE rl.kind = 'item' AND rl.entity_id = "+idExpr+" AND rl.property = 'required_level' AND (rl.value_json #>> '{}') ~ '^-?[0-9]+$' AND "+strings.Join(rlConds, " AND ")+")")
	}
	if f.Query != "" {
		where = append(where, "COALESCE(n.value_json #>> '{}', '') ILIKE "+addArg("%"+f.Query+"%"))
	}
	if f.StatTypeID > 0 {
		// item_stats is unqualified so a test session's search_path can point at
		// an isolated scratch schema holding only item_stats (prod search_path
		// resolves to public.item_stats). All oracle tables stay public-qualified.
		var hasSidecar bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass('item_stats') IS NOT NULL`).Scan(&hasSidecar); err != nil {
			return BrowseResult{}, fmt.Errorf("check item_stats sidecar: %w", err)
		}
		if !hasSidecar {
			return BrowseResult{}, ErrItemStatsSidecarMissing
		}
		minVal := f.StatMin
		if minVal < 1 {
			minVal = 1
		}
		// entity_id / entities.id are TEXT in PG; item_stats.item_id is BIGINT.
		where = append(where, "EXISTS (SELECT 1 FROM item_stats s WHERE s.stat_type_id = "+addArg(f.StatTypeID)+" AND s.value_int >= "+addArg(minVal)+" AND s.item_id::text = "+idExpr+")")
	}

	limitPH := addArg(f.PageSize)
	offsetPH := addArg((f.Page - 1) * f.PageSize)

	innerName := "COALESCE(n.value_json #>> '{}', '')"
	innerIDOrder := "(CASE WHEN " + idExpr + " ~ '^[0-9]+$' THEN " + idExpr + "::bigint ELSE 0 END) ASC, " + idExpr + " ASC"
	outerName := "COALESCE(s.name_txt, '')"
	outerIDOrder := "(CASE WHEN s.id ~ '^[0-9]+$' THEN s.id::bigint ELSE 0 END) ASC, s.id ASC"
	innerOrder := "ORDER BY (" + innerName + " = '') ASC, lower(" + innerName + ") ASC, " + innerIDOrder
	outerOrder := "ORDER BY (" + outerName + " = '') ASC, lower(" + outerName + ") ASC, " + outerIDOrder
	innerRNCol := ""
	if BrowseCuratedKind("item") {
		// QA-91 RED-2: real named items first; test/placeholder rows and
		// duplicate-name copies sort after them. COUNT(*) OVER() still counts
		// every raw match, so the "of N" total is unchanged.
		occ := BrowseNameOccurrenceNumberSQL(innerName, idExpr)
		innerRNCol = ", " + occ + " AS name_rn"
		innerOrder = "ORDER BY (" + innerName + " = '') ASC, " + BrowseNameDeprioritizedSQL("item", innerName) + " ASC, (" + occ + " > 1) ASC, lower(" + innerName + ") ASC, " + innerIDOrder
		outerOrder = "ORDER BY (" + outerName + " = '') ASC, " + BrowseNameDeprioritizedSQL("item", outerName) + " ASC, (s.name_rn > 1) ASC, lower(" + outerName + ") ASC, " + outerIDOrder
	}
	listSQL := fmt.Sprintf(`SELECT s.id AS id, COALESCE(s.name_txt, '') AS name,
       q.value_json #>> '{}' AS quality,
       il.value_json #>> '{}' AS level,
       NULL::text AS zone_id,
       sl.value_json #>> '{}' AS slot,
       NULL::text AS side,
       '' AS subname,
       ic.value_json #>> '{}' AS icon_id,
       s.total AS total
FROM (
  SELECT %[1]s AS id, n.value_json #>> '{}' AS name_txt, COUNT(*) OVER() AS total%[7]s
  FROM %[2]s
  LEFT JOIN public.field_provenance_mat n ON n.kind = 'item' AND n.entity_id = %[1]s AND n.property = 'name'
  WHERE %[3]s
  %[4]s LIMIT %[5]s OFFSET %[6]s
) s
LEFT JOIN public.field_provenance_mat q ON q.kind = 'item' AND q.entity_id = s.id AND q.property = 'quality'
LEFT JOIN public.field_provenance_mat il ON il.kind = 'item' AND il.entity_id = s.id AND il.property = 'item_level'
LEFT JOIN public.field_provenance_mat sl ON sl.kind = 'item' AND sl.entity_id = s.id AND sl.property = 'inventory_type'
LEFT JOIN public.field_provenance_mat ic ON ic.kind = 'item' AND ic.entity_id = s.id AND ic.property = 'icon_id'
%[8]s`,
		idExpr, fromSQL, strings.Join(where, " AND "), innerOrder, limitPH, offsetPH, innerRNCol, outerOrder)

	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return BrowseResult{}, fmt.Errorf("query item browse records: %w", err)
	}
	defer rows.Close()

	parseOptInt := func(s *string) *int {
		if s == nil || *s == "" {
			return nil
		}
		v, err := strconv.Atoi(*s)
		if err != nil {
			return nil
		}
		return &v
	}

	out := []BrowseRow{}
	var total int64
	for rows.Next() {
		var id, name, subname string
		var qStr, lvStr, zStr, slStr, sdStr, icStr *string
		if err := rows.Scan(&id, &name, &qStr, &lvStr, &zStr, &slStr, &sdStr, &subname, &icStr, &total); err != nil {
			return BrowseResult{}, fmt.Errorf("scan item browse row: %w", err)
		}
		var iconID int64
		if icPtr := parseOptInt(icStr); icPtr != nil && *icPtr > 0 {
			iconID = int64(*icPtr)
		}
		out = append(out, BrowseRow{
			ID:      id,
			Name:    name,
			Quality: parseOptInt(qStr),
			Level:   parseOptInt(lvStr),
			ZoneID:  parseOptInt(zStr),
			Slot:    parseOptInt(slStr),
			Side:    parseOptInt(sdStr),
			Subname: subname,
			IconID:  iconID,
		})
	}
	if err := rows.Err(); err != nil {
		return BrowseResult{}, fmt.Errorf("iterate item browse rows: %w", err)
	}

	return BrowseResult{
		Rows:     out,
		Total:    total,
		Page:     f.Page,
		PageSize: f.PageSize,
	}, nil
}

// DefaultSpellClientDB mirrors the pipeline/reputation pinned client export
// default; NOTTHOTT_CLIENT_DB overrides it (same convention as StandingItemDBPath).
const DefaultSpellClientDB = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"

// ClientSpellDBPath resolves the read-only client SQLite export path using the
// NOTTHOTT_CLIENT_DB override convention from standing_items.go.
func ClientSpellDBPath() string {
	if p := strings.TrimSpace(os.Getenv("NOTTHOTT_CLIENT_DB")); p != "" {
		return p
	}
	return DefaultSpellClientDB
}

// querySpellIDsForClassSet reads distinct SpellIDs for one SpellClassSet from the
// client export read-only. No cross-request cache; bounded 1.4ms table scan of
// 6,132 rows on SpellClassOptions. Returns an empty non-nil slice when none match.
func querySpellIDsForClassSet(ctx context.Context, classSetStr string) ([]string, error) {
	cs, err := strconv.Atoi(classSetStr)
	if err != nil || cs <= 0 {
		return nil, fmt.Errorf("invalid spell class_set %q", classSetStr)
	}
	abs, err := filepath.Abs(ClientSpellDBPath())
	if err != nil {
		return nil, fmt.Errorf("resolve client sqlite path: %w", err)
	}
	u := url.URL{Scheme: "file", Path: abs}
	db, err := sql.Open("sqlite", u.String()+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client sqlite: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := db.QueryContext(qctx, `SELECT DISTINCT SpellID FROM SpellClassOptions WHERE SpellClassSet = ? ORDER BY SpellID`, cs)
	if err != nil {
		return nil, fmt.Errorf("query SpellClassOptions class_set: %w", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan SpellClassOptions SpellID: %w", err)
		}
		out = append(out, strconv.FormatInt(id, 10))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate SpellClassOptions SpellIDs: %w", err)
	}
	return out, nil
}

// DecodeJSONString unmarshals a JSONB text value into a Go string when it is a JSON string,
// or returns the raw text otherwise.
func DecodeJSONString(raw string) (string, bool) {
	if raw == "" || raw == "null" {
		return "", false
	}
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err == nil {
		return s, true
	}
	return raw, true
}

// jsonbArrayExpr returns a SQL expression that yields a jsonb array for both
// the canonical JSONB array shape and the legacy double-encoded JSON-string-
// of-array shape, and NULL for anything else. Callers guard with IS NOT NULL
// (or COALESCE) so a scalar or malformed value is never cast blindly.
func jsonbArrayExpr(col string) string {
	return fmt.Sprintf(`(CASE WHEN jsonb_typeof(%[1]s) = 'array' THEN %[1]s
  WHEN jsonb_typeof(%[1]s) = 'string' AND (%[1]s #>> '{}') IS JSON ARRAY THEN (%[1]s #>> '{}')::jsonb
  ELSE NULL END)`, col)
}
