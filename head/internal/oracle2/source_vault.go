package oracle2

import (
	"context"
	"fmt"
	"strings"

	_ "embed"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SourceVaultMigrationSQL is the Oracle v2 source-vault & assertion-ledger
// migration (003_source_vault.sql). It is additive-only idempotent DDL: it
// creates the source registry/snapshots/records tables, the Wikidata-style
// statement_assertions ledger with qualifiers/references, the dungeon floor
// map / camping / crafting-station sidecar tables, and the corroboration,
// conflict, and domain-coverage views. It never touches public.statements,
// public.entities, public.qualifiers, or public.references_.
//
//go:embed migrations/003_source_vault.sql
var SourceVaultMigrationSQL string

// ApplySourceVaultSchema applies the source-vault migration idempotently in a
// single transaction. Safe to run repeatedly and on a database that already
// carries canonical statements.
func ApplySourceVaultSchema(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("source vault schema begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, SourceVaultMigrationSQL); err != nil {
		return fmt.Errorf("source vault schema exec: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("source vault schema commit: %w", err)
	}
	return nil
}

// ReferenceInput is one public.references_ row for a projected statement.
type ReferenceInput struct {
	GUID    string
	RefURL  string
	RefNote string
}

// ReplaceLiftedReferencesAndRefresh replaces every public.references_ row
// whose guid starts with "lifted:" with refs inside one transaction and then
// re-materializes field provenance in that same transaction. Non-lifted
// references_ rows are never touched.
func ReplaceLiftedReferencesAndRefresh(ctx context.Context, pool *pgxpool.Pool, refs []ReferenceInput) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("replace lifted references begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `DELETE FROM public.references_ WHERE guid LIKE 'lifted:%'`); err != nil {
		return fmt.Errorf("replace lifted references delete: %w", err)
	}
	if len(refs) > 0 {
		rows := make([][]any, 0, len(refs))
		seen := make(map[string]struct{}, len(refs))
		for _, r := range refs {
			if !strings.HasPrefix(r.GUID, "lifted:") {
				return fmt.Errorf("replace lifted references: guid %q does not start with lifted:", r.GUID)
			}
			if _, dup := seen[r.GUID]; dup {
				continue
			}
			seen[r.GUID] = struct{}{}
			note := r.RefNote
			rows = append(rows, []any{r.GUID, r.RefURL, note})
		}
		n, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "references_"},
			[]string{"guid", "ref_url", "ref_note"}, pgx.CopyFromRows(rows))
		if err != nil {
			return fmt.Errorf("replace lifted references insert: %w", err)
		}
		if n != int64(len(rows)) {
			return fmt.Errorf("replace lifted references: copied %d rows, want %d", n, len(rows))
		}
	}
	if err := materializeFieldProvenance(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("replace lifted references commit: %w", err)
	}
	return nil
}
