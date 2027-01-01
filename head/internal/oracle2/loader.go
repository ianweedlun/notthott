package oracle2

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/001_field_provenance_mat.sql
var fieldProvenanceMigrationSQL string

// materializeFieldProvenanceBody strips the migration's outer transaction wrapper
// so callers run the exact same DDL/DML inside their statement-load transaction.
func materializeFieldProvenanceBody() (string, error) {
	s := strings.TrimSpace(fieldProvenanceMigrationSQL)
	start := strings.Index(s, "BEGIN;")
	end := strings.LastIndex(s, "COMMIT;")
	if start < 0 || end <= start || strings.TrimSpace(s[end+len("COMMIT;"):]) != "" {
		return "", fmt.Errorf("migration SQL must wrap body in BEGIN;/COMMIT;")
	}
	return strings.TrimSpace(s[start+len("BEGIN;") : end]), nil
}

// materializeFieldProvenance rebuilds field_provenance_mat, entity_positions, and
// v_field_provenance from current statements inside tx. Every loader path that
// writes statements must call this before committing so provenance never goes stale.
func materializeFieldProvenance(ctx context.Context, tx pgx.Tx) error {
	body, err := materializeFieldProvenanceBody()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, body); err != nil {
		return fmt.Errorf("materialize field provenance: %w", err)
	}
	return nil
}

type entityTable struct {
	table string
	kind  string
}

var entityTables = []entityTable{
	{table: "items", kind: "item"},
	{table: "npcs", kind: "npc"},
	{table: "objects", kind: "object"},
	{table: "quests", kind: "quest"},
}

type colPair struct {
	valIdx int
	srcIdx int
	prop   string
}

// LoadStats summarizes the rows loaded into PostgreSQL.
type LoadStats struct {
	Entities    int64  `json:"entities"`
	Statements  int64  `json:"statements"`
	Qualifiers  int64  `json:"qualifiers"`
	TargetBuild string `json:"target_build"`
}

// StatementInput is a single statement row ready for CopyFrom.
type StatementInput struct {
	GUID         string
	Kind         string
	EntityID     string
	Property     string
	ValueJSON    string
	Rank         string
	Layer        string
	Source       any
	SourceCommit any
	TargetBuild  string
	RetrievedAt  any
}

// QualifierInput is a single qualifier row ready for CopyFrom.
type QualifierInput struct {
	GUID      string
	Qualifier string
	ValueJSON string
}

// LoadStatements applies SchemaSQL to pool and bulk-loads statements and qualifiers via pgx.CopyFrom.
func LoadStatements(ctx context.Context, pool *pgxpool.Pool, stmts []StatementInput, quals []QualifierInput, targetBuild string) (LoadStats, error) {
	var stats LoadStats
	stats.TargetBuild = targetBuild

	if _, err := pool.Exec(ctx, SchemaSQL); err != nil {
		return stats, fmt.Errorf("apply schema: %w", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return stats, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "TRUNCATE public.references_, public.qualifiers, public.statements, public.entities"); err != nil {
		return stats, fmt.Errorf("truncate: %w", err)
	}

	stmtRows := make([][]any, len(stmts))
	for i, s := range stmts {
		rank := s.Rank
		if rank == "" {
			rank = "normal"
		}
		stmtRows[i] = []any{
			s.GUID,
			s.Kind,
			s.EntityID,
			s.Property,
			s.ValueJSON,
			rank,
			s.Layer,
			s.Source,
			s.SourceCommit,
			s.TargetBuild,
			s.RetrievedAt,
		}
	}
	if _, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{"public", "statements"},
		[]string{"guid", "kind", "entity_id", "property", "value_json", "rank", "layer", "source", "source_commit", "target_build", "retrieved_at"},
		pgx.CopyFromRows(stmtRows),
	); err != nil {
		return stats, fmt.Errorf("copy statements: %w", err)
	}

	if len(quals) > 0 {
		qualRows := make([][]any, len(quals))
		for i, q := range quals {
			qualRows[i] = []any{q.GUID, q.Qualifier, q.ValueJSON}
		}
		if _, err := tx.CopyFrom(
			ctx,
			pgx.Identifier{"public", "qualifiers"},
			[]string{"guid", "qualifier", "value_json"},
			pgx.CopyFromRows(qualRows),
		); err != nil {
			return stats, fmt.Errorf("copy qualifiers: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO public.entities (kind, id)
SELECT DISTINCT kind, entity_id FROM public.statements
ON CONFLICT DO NOTHING`); err != nil {
		return stats, fmt.Errorf("populate entities: %w", err)
	}

	if err := materializeFieldProvenance(ctx, tx); err != nil {
		return stats, err
	}

	if err := tx.Commit(ctx); err != nil {
		return stats, fmt.Errorf("commit: %w", err)
	}

	if err := pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM public.entities),
       (SELECT count(*) FROM public.statements),
       (SELECT count(*) FROM public.qualifiers)`).Scan(&stats.Entities, &stats.Statements, &stats.Qualifiers); err != nil {
		return stats, fmt.Errorf("count rows: %w", err)
	}

	return stats, nil
}

// UpsertLayerStatements ensures the schema exists (without dropping existing tables),
// deletes any prior statements for the given layer, and bulk-inserts the new statements via pgx.CopyFrom.
func UpsertLayerStatements(ctx context.Context, pool *pgxpool.Pool, layer string, stmts []StatementInput) (int64, error) {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.statements') IS NOT NULL`).Scan(&exists); err != nil {
		return 0, fmt.Errorf("check schema: %w", err)
	}
	if !exists {
		if _, err := pool.Exec(ctx, SchemaSQL); err != nil {
			return 0, fmt.Errorf("apply schema: %w", err)
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `DELETE FROM public.statements WHERE layer = $1`, layer); err != nil {
		return 0, fmt.Errorf("delete layer %s: %w", layer, err)
	}

	if len(stmts) > 0 {
		stmtRows := make([][]any, len(stmts))
		for i, s := range stmts {
			rank := s.Rank
			if rank == "" {
				rank = "normal"
			}
			stmtRows[i] = []any{
				s.GUID,
				s.Kind,
				s.EntityID,
				s.Property,
				s.ValueJSON,
				rank,
				s.Layer,
				s.Source,
				s.SourceCommit,
				s.TargetBuild,
				s.RetrievedAt,
			}
		}
		if _, err := tx.CopyFrom(
			ctx,
			pgx.Identifier{"public", "statements"},
			[]string{"guid", "kind", "entity_id", "property", "value_json", "rank", "layer", "source", "source_commit", "target_build", "retrieved_at"},
			pgx.CopyFromRows(stmtRows),
		); err != nil {
			return 0, fmt.Errorf("copy statements for %s: %w", layer, err)
		}

		if _, err := tx.Exec(ctx, `
INSERT INTO public.entities (kind, id)
SELECT DISTINCT kind, entity_id FROM public.statements WHERE layer = $1
ON CONFLICT DO NOTHING`, layer); err != nil {
			return 0, fmt.Errorf("populate entities for %s: %w", layer, err)
		}
	}

	if err := materializeFieldProvenance(ctx, tx); err != nil {
		return 0, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return int64(len(stmts)), nil
}

func marshalJSON(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

func anyToString(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}

func nullableString(v any) any {
	if v == nil {
		return nil
	}
	s := anyToString(v)
	if s == "" {
		return nil
	}
	return s
}

// LoadFromSQLiteRows applies SchemaSQL to pool and bulk-loads the given statement and qualifier rows via pgx.CopyFrom.
func LoadFromSQLiteRows(ctx context.Context, pool *pgxpool.Pool, targetBuild string, stmtRows, qualRows [][]any) (LoadStats, error) {
	stats := LoadStats{TargetBuild: targetBuild}

	if _, err := pool.Exec(ctx, SchemaSQL); err != nil {
		return stats, fmt.Errorf("apply schema: %w", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return stats, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "TRUNCATE public.references_, public.qualifiers, public.statements, public.entities"); err != nil {
		return stats, fmt.Errorf("truncate: %w", err)
	}

	if _, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{"public", "statements"},
		[]string{"guid", "kind", "entity_id", "property", "value_json", "rank", "layer", "source", "source_commit", "target_build", "retrieved_at"},
		pgx.CopyFromRows(stmtRows),
	); err != nil {
		return stats, fmt.Errorf("copy statements: %w", err)
	}

	if _, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{"public", "qualifiers"},
		[]string{"guid", "qualifier", "value_json"},
		pgx.CopyFromRows(qualRows),
	); err != nil {
		return stats, fmt.Errorf("copy qualifiers: %w", err)
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO public.entities (kind, id)
SELECT DISTINCT kind, entity_id FROM public.statements
ON CONFLICT DO NOTHING`); err != nil {
		return stats, fmt.Errorf("populate entities: %w", err)
	}

	if err := materializeFieldProvenance(ctx, tx); err != nil {
		return stats, err
	}

	if err := tx.Commit(ctx); err != nil {
		return stats, fmt.Errorf("commit: %w", err)
	}

	if err := pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM public.entities),
       (SELECT count(*) FROM public.statements),
       (SELECT count(*) FROM public.qualifiers)`).Scan(&stats.Entities, &stats.Statements, &stats.Qualifiers); err != nil {
		return stats, fmt.Errorf("count rows: %w", err)
	}

	return stats, nil
}
