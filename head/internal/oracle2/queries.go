package oracle2

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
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

