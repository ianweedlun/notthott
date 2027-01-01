package pgdiffheld

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RunOptions controls Run.
type RunOptions struct {
	Apply bool
}

// Result is the per-table projection summary.
type Result struct {
	Table         string `json:"table"`
	OriginKey     string `json:"origin_key"`
	SnapshotID    int64  `json:"snapshot_id"`
	RowCount      int64  `json:"row_count"`
	ContentDigest string `json:"content_digest"`
	Applied       bool   `json:"applied"`
}

func latestSnapshotID(ctx context.Context, pool *pgxpool.Pool, originKey string) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key = $1 ORDER BY snapshot_id DESC LIMIT 1`, originKey).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("latest snapshot for origin %s: %w (run ingest --apply first)", originKey, err)
	}
	return id, nil
}

// ExtractRow converts one Vault payload into sidecar column values aligned
// with spec.Columns (excluding origin_key and snapshot_id). Numbers decode
// via json.Number so integers stay exact; NULL stays nil.
func ExtractRow(spec TableSpec, payload map[string]any) ([]any, error) {
	vals := make([]any, 0, len(spec.Columns))
	for _, col := range spec.Columns {
		v, ok := payload[col.PayloadKey]
		if !ok {
			return nil, fmt.Errorf("%s: missing payload key %q", spec.Name, col.PayloadKey)
		}
		if v == nil {
			vals = append(vals, nil)
			continue
		}
		switch col.Kind {
		case ColInt:
			n, err := payloadInt(v)
			if err != nil {
				return nil, fmt.Errorf("%s: column %s: %w", spec.Name, col.Name, err)
			}
			vals = append(vals, n)
		case ColText:
			s, err := payloadText(v)
			if err != nil {
				return nil, fmt.Errorf("%s: column %s: %w", spec.Name, col.Name, err)
			}
			vals = append(vals, s)
		default:
			return nil, fmt.Errorf("%s: column %s: unknown kind %q", spec.Name, col.Name, col.Kind)
		}
	}
	return vals, nil
}

func payloadInt(v any) (int64, error) {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i, nil
		}
		f, err := n.Float64()
		if err != nil {
			return 0, err
		}
		return int64(f), nil
	case float64:
		return int64(n), nil
	case int64:
		return n, nil
	case int:
		return int64(n), nil
	case string:
		return strconv.ParseInt(strings.TrimSpace(n), 10, 64)
	default:
		return 0, fmt.Errorf("not an integer: %T %v", v, v)
	}
}

func payloadText(v any) (string, error) {
	switch t := v.(type) {
	case string:
		return t, nil
	case json.Number:
		return t.String(), nil
	case float64:
		return strconv.FormatInt(int64(t), 10), nil
	case int64:
		return strconv.FormatInt(t, 10), nil
	case int:
		return strconv.Itoa(t), nil
	default:
		return "", fmt.Errorf("not text: %T %v", v, v)
	}
}

// ContentDigest is SHA-256 hex over newline-joined JSON rows in given order.
func ContentDigest(rows [][]any) string {
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		b, err := json.Marshal(r)
		if err != nil {
			continue
		}
		lines = append(lines, string(b))
	}
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

func sortRows(rows [][]any) {
	sort.SliceStable(rows, func(i, j int) bool {
		bi, _ := json.Marshal(rows[i])
		bj, _ := json.Marshal(rows[j])
		return string(bi) < string(bj)
	})
}

func decodePayload(raw []byte) (map[string]any, error) {
	p := map[string]any{}
	if len(raw) == 0 {
		return p, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&p); err != nil {
		return nil, err
	}
	return p, nil
}

// Run projects Vault source_records into the eleven sidecar tables, pure
// PG-to-PG. Schema is ensured first when Apply. Per table, in one
// transaction: delete rows for (origin_key, snapshot_id), copy freshly
// projected rows, and append one pg_diffheld_runs audit row. Re-running
// replaces the same rows and yields identical digests.
func Run(ctx context.Context, pool *pgxpool.Pool, opts RunOptions) ([]Result, error) {
	if opts.Apply {
		if err := EnsureSchema(ctx, pool); err != nil {
			return nil, fmt.Errorf("ensure schema: %w", err)
		}
	}
	var results []Result
	for _, spec := range Specs {
		snapshotID, err := latestSnapshotID(ctx, pool, spec.OriginKey)
		if err != nil {
			return nil, err
		}
		rows, err := pool.Query(ctx, `SELECT payload FROM public.source_records WHERE snapshot_id = $1 AND record_kind = $2 ORDER BY record_key`, snapshotID, spec.VaultKind)
		if err != nil {
			return nil, fmt.Errorf("load vault %s: %w", spec.Name, err)
		}
		var extracted [][]any
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				rows.Close()
				return nil, err
			}
			payload, err := decodePayload(raw)
			if err != nil {
				rows.Close()
				return nil, fmt.Errorf("decode payload %s: %w", spec.Name, err)
			}
			row, err := ExtractRow(spec, payload)
			if err != nil {
				rows.Close()
				return nil, err
			}
			extracted = append(extracted, row)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		sortRows(extracted)
		full := make([][]any, 0, len(extracted))
		for _, r := range extracted {
			fr := make([]any, 0, len(r)+2)
			fr = append(fr, spec.OriginKey, snapshotID)
			fr = append(fr, r...)
			full = append(full, fr)
		}
		digest := ContentDigest(full)
		res := Result{Table: spec.Name, OriginKey: spec.OriginKey, SnapshotID: snapshotID, RowCount: int64(len(full)), ContentDigest: digest, Applied: opts.Apply}
		if opts.Apply {
			if err := applySpec(ctx, pool, spec, snapshotID, full, digest); err != nil {
				return nil, err
			}
		}
		results = append(results, res)
	}
	return results, nil
}

func applySpec(ctx context.Context, pool *pgxpool.Pool, spec TableSpec, snapshotID int64, full [][]any, digest string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM public.%s WHERE origin_key = $1 AND snapshot_id = $2`, spec.Name), spec.OriginKey, snapshotID); err != nil {
		return fmt.Errorf("delete %s: %w", spec.Name, err)
	}
	if len(full) > 0 {
		cols := make([]string, 0, len(spec.Columns)+2)
		cols = append(cols, "origin_key", "snapshot_id")
		for _, c := range spec.Columns {
			cols = append(cols, c.Name)
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"public", spec.Name}, cols, pgx.CopyFromRows(full)); err != nil {
			return fmt.Errorf("copy into %s: %w", spec.Name, err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO public.pg_diffheld_runs (origin_key, table_name, row_count, content_digest) VALUES ($1,$2,$3,$4)`,
		spec.OriginKey, spec.Name, int64(len(full)), digest); err != nil {
		return fmt.Errorf("insert pg_diffheld_runs %s: %w", spec.Name, err)
	}
	return tx.Commit(ctx)
}
