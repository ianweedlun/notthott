package oracle2

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// QueryLedgerStatements returns preferred-rank assertion-ledger rows for one
// entity, ordered deterministically by origin_key and assertion_id. Rows are
// mapped onto StatementRow with Layer = ledger layer (e.g. "community:foreverdb")
// and Source = origin_key (e.g. "foreverdb-core") so provenance drawers can show
// non-canonical claims without altering canonical statements.
func QueryLedgerStatements(ctx context.Context, pool *pgxpool.Pool, kind, entityID string) ([]StatementRow, error) {
	const q = `
SELECT sa.origin_key,
       sa.layer,
       sa.value_json::text,
       sa.rank,
       sa.kind,
       sa.entity_id,
       sa.property,
       sa.assertion_id,
       COALESCE(sa.source_commit, ''),
       COALESCE(sa.target_build, '')
  FROM public.statement_assertions sa
 WHERE sa.kind = $1 AND sa.entity_id = $2 AND sa.rank = 'preferred'
 ORDER BY sa.origin_key, sa.assertion_id`

	rows, err := pool.Query(ctx, q, kind, entityID)
	if err != nil {
		return nil, fmt.Errorf("query ledger statements: %w", err)
	}
	defer rows.Close()

	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		var originKey string
		var assertionID int64
		if err := rows.Scan(
			&originKey,
			&r.Layer,
			&r.ValueJSON,
			&r.Rank,
			&r.Kind,
			&r.EntityID,
			&r.Property,
			&assertionID,
			&r.SourceCommit,
			&r.TargetBuild,
		); err != nil {
			return nil, fmt.Errorf("scan ledger statement row: %w", err)
		}
		r.GUID = "ledger:" + strconv.FormatInt(assertionID, 10)
		r.Source = originKey
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ledger statement rows: %w", err)
	}
	return out, nil
}
