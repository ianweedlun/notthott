package pgjsonsidecars

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RunOptions controls Run.
type RunOptions struct {
	Apply bool
}

// TableResult is the per-table run summary.
type TableResult struct {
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
		return 0, fmt.Errorf("latest snapshot for origin %s: %w (run ingest first)", originKey, err)
	}
	return id, nil
}

type vaultRow struct {
	RecordKey string
	Payload   []byte
	Raw       map[string]json.RawMessage
}

func loadVault(ctx context.Context, pool *pgxpool.Pool, snapshotID int64, kind string) ([]vaultRow, error) {
	rows, err := pool.Query(ctx, `SELECT record_key, payload FROM public.source_records WHERE snapshot_id = $1 AND record_kind = $2 ORDER BY record_key`, snapshotID, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []vaultRow
	for rows.Next() {
		var rk string
		var raw []byte
		if err := rows.Scan(&rk, &raw); err != nil {
			return nil, err
		}
		m := map[string]json.RawMessage{}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &m); err != nil {
				return nil, fmt.Errorf("decode payload %s/%s: %w", kind, rk, err)
			}
		}
		cp := append([]byte(nil), raw...)
		out = append(out, vaultRow{RecordKey: rk, Payload: cp, Raw: m})
	}
	return out, rows.Err()
}

func rawString(m map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := m[key]
	if !ok {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

func optStr(m map[string]json.RawMessage, key string) any {
	if s, ok := rawString(m, key); ok {
		return s
	}
	return nil
}

func reqStr(m map[string]json.RawMessage, key string) (string, error) {
	s, ok := rawString(m, key)
	if !ok {
		return "", fmt.Errorf("missing or non-string key %q", key)
	}
	return s, nil
}

func reqInt(m map[string]json.RawMessage, key string) (int64, error) {
	raw, ok := m[key]
	if !ok {
		return 0, fmt.Errorf("missing required key %q", key)
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, nil
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return int64(f), nil
	}
	return 0, fmt.Errorf("key %q is not an integer: %s", key, string(raw))
}

func reqBool(m map[string]json.RawMessage, key string) (bool, error) {
	raw, ok := m[key]
	if !ok {
		return false, fmt.Errorf("missing required key %q", key)
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err != nil {
		return false, fmt.Errorf("key %q is not a boolean: %w", key, err)
	}
	return b, nil
}

// metaTextOf returns the plain string when the raw JSON value is a JSON
// string, otherwise nil. meta_value_json always holds the exact raw value.
func metaTextOf(raw json.RawMessage) any {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		// Confirm it really was a JSON string (Unmarshal of a number into
		// string errors, so reaching here with a leading quote is the
		// check that matters).
		t := strings.TrimSpace(string(raw))
		if strings.HasPrefix(t, "\"") {
			return s
		}
	}
	return nil
}

func metaRows(rows []vaultRow) ([][]any, error) {
	out := make([][]any, 0, len(rows))
	for _, r := range rows {
		key, err := reqStr(r.Raw, "meta_key")
		if err != nil {
			return nil, fmt.Errorf("meta %s: %w", r.RecordKey, err)
		}
		rawVal, ok := r.Raw["meta_value"]
		if !ok {
			return nil, fmt.Errorf("meta %s: missing meta_value", r.RecordKey)
		}
		out = append(out, []any{key, string(rawVal), metaTextOf(rawVal)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0].(string) < out[j][0].(string) })
	return out, nil
}

func gapExtraJSON(m map[string]json.RawMessage) string {
	known := map[string]bool{
		"id": true, "title": true, "layer": true, "scope": true,
		"status": true, "evidence": true, "impact": true, "sort_idx": true,
	}
	extra := map[string]json.RawMessage{}
	for k, v := range m {
		if !known[k] {
			extra[k] = v
		}
	}
	b, _ := json.Marshal(extra)
	return string(b)
}

func contentDigest(rows [][]any) string {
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

type tablePlan struct {
	Table     string
	OriginKey string
	Columns   []string
	Rows      [][]any // excluding origin_key, snapshot_id
}

func applyPlan(ctx context.Context, pool *pgxpool.Pool, plan tablePlan, snapshotID int64, digest string, opts RunOptions, results *[]TableResult) error {
	res := TableResult{
		Table: plan.Table, OriginKey: plan.OriginKey, SnapshotID: snapshotID,
		RowCount: int64(len(plan.Rows)), ContentDigest: digest, Applied: opts.Apply,
	}
	if !opts.Apply {
		*results = append(*results, res)
		return nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM public.%s WHERE origin_key = $1 AND snapshot_id = $2`, plan.Table), plan.OriginKey, snapshotID); err != nil {
		return fmt.Errorf("delete %s: %w", plan.Table, err)
	}
	if len(plan.Rows) > 0 {
		full := make([][]any, 0, len(plan.Rows))
		for _, r := range plan.Rows {
			fr := make([]any, 0, len(r)+2)
			fr = append(fr, plan.OriginKey, snapshotID)
			fr = append(fr, r...)
			full = append(full, fr)
		}
		cols := append([]string{"origin_key", "snapshot_id"}, plan.Columns...)
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"public", plan.Table}, cols, pgx.CopyFromRows(full)); err != nil {
			return fmt.Errorf("copy into %s: %w", plan.Table, err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO public.pg_jsonsidecar_runs (origin_key, table_name, row_count, content_digest) VALUES ($1,$2,$3,$4)`,
		plan.OriginKey, plan.Table, int64(len(plan.Rows)), digest); err != nil {
		return fmt.Errorf("insert pg_jsonsidecar_runs %s: %w", plan.Table, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	*results = append(*results, res)
	return nil
}

// Run projects Vault source_records to the five sidecar tables, pure
// PG-to-PG in one transaction per table. Schema is ensured first only
// when applying. Dry-run writes no rows.
func Run(ctx context.Context, pool *pgxpool.Pool, opts RunOptions) ([]TableResult, error) {
	if opts.Apply {
		if err := EnsureSchema(ctx, pool); err != nil {
			return nil, fmt.Errorf("ensure schema: %w", err)
		}
	}
	var results []TableResult

	// pg_coverage_gaps
	{
		snap, err := latestSnapshotID(ctx, pool, OriginCoverageGaps)
		if err != nil {
			return nil, err
		}
		vrows, err := loadVault(ctx, pool, snap, RecordKindCoverageGap)
		if err != nil {
			return nil, err
		}
		rows := make([][]any, 0, len(vrows))
		for _, vr := range vrows {
			gapID, err := reqStr(vr.Raw, "id")
			if err != nil {
				return nil, fmt.Errorf("coverage_gap %s: %w", vr.RecordKey, err)
			}
			sortIdx, err := reqInt(vr.Raw, "sort_idx")
			if err != nil {
				sortIdx = 0
			}
			rows = append(rows, []any{
				gapID, optStr(vr.Raw, "title"), optStr(vr.Raw, "layer"), optStr(vr.Raw, "scope"),
				optStr(vr.Raw, "status"), optStr(vr.Raw, "evidence"), optStr(vr.Raw, "impact"),
				sortIdx, gapExtraJSON(vr.Raw),
			})
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i][7].(int64) < rows[j][7].(int64) })
		plan := tablePlan{Table: "pg_coverage_gaps", OriginKey: OriginCoverageGaps,
			Columns: []string{"gap_id", "title", "layer", "scope", "status", "evidence", "impact", "sort_idx", "extra_json"}, Rows: rows}
		if err := applyPlan(ctx, pool, plan, snap, contentDigest(rows), opts, &results); err != nil {
			return nil, err
		}
	}

	// pg_npc_icon_entries + pg_npc_icon_meta
	{
		snap, err := latestSnapshotID(ctx, pool, OriginNPCIcons)
		if err != nil {
			return nil, err
		}
		vrows, err := loadVault(ctx, pool, snap, RecordKindNPCIconEntry)
		if err != nil {
			return nil, err
		}
		rows := make([][]any, 0, len(vrows))
		for _, vr := range vrows {
			npcID, err := reqInt(vr.Raw, "npc_id")
			if err != nil {
				return nil, fmt.Errorf("npc_icon_entry %s: %w", vr.RecordKey, err)
			}
			tier, err := reqStr(vr.Raw, "tier")
			if err != nil {
				return nil, fmt.Errorf("npc_icon_entry %s: %w", vr.RecordKey, err)
			}
			fdid, err := reqInt(vr.Raw, "fdid")
			if err != nil {
				return nil, fmt.Errorf("npc_icon_entry %s: %w", vr.RecordKey, err)
			}
			sha, err := reqStr(vr.Raw, "sha256")
			if err != nil {
				return nil, fmt.Errorf("npc_icon_entry %s: %w", vr.RecordKey, err)
			}
			rows = append(rows, []any{npcID, tier, fdid, sha})
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i][0].(int64) < rows[j][0].(int64) })
		plan := tablePlan{Table: "pg_npc_icon_entries", OriginKey: OriginNPCIcons,
			Columns: []string{"npc_id", "tier", "fdid", "sha256"}, Rows: rows}
		if err := applyPlan(ctx, pool, plan, snap, contentDigest(rows), opts, &results); err != nil {
			return nil, err
		}

		mrows, err := loadVault(ctx, pool, snap, RecordKindNPCIconMeta)
		if err != nil {
			return nil, err
		}
		made, err := metaRows(mrows)
		if err != nil {
			return nil, err
		}
		mplan := tablePlan{Table: "pg_npc_icon_meta", OriginKey: OriginNPCIcons,
			Columns: []string{"meta_key", "meta_value_json", "meta_text"}, Rows: made}
		if err := applyPlan(ctx, pool, mplan, snap, contentDigest(made), opts, &results); err != nil {
			return nil, err
		}
	}

	// pg_itemset_classic_diff + pg_itemset_classic_diff_meta
	{
		snap, err := latestSnapshotID(ctx, pool, OriginItemsetClassicDiff)
		if err != nil {
			return nil, err
		}
		vrows, err := loadVault(ctx, pool, snap, RecordKindItemsetDiffSet)
		if err != nil {
			return nil, err
		}
		rows := make([][]any, 0, len(vrows))
		for _, vr := range vrows {
			id, err := reqInt(vr.Raw, "id")
			if err != nil {
				return nil, fmt.Errorf("itemset_classic_diff_set %s: %w", vr.RecordKey, err)
			}
			status, err := reqStr(vr.Raw, "status")
			if err != nil {
				return nil, fmt.Errorf("itemset_classic_diff_set %s: %w", vr.RecordKey, err)
			}
			nc, err := reqBool(vr.Raw, "name_changed")
			if err != nil {
				return nil, fmt.Errorf("itemset_classic_diff_set %s: %w", vr.RecordKey, err)
			}
			mc, err := reqBool(vr.Raw, "members_changed")
			if err != nil {
				return nil, fmt.Errorf("itemset_classic_diff_set %s: %w", vr.RecordKey, err)
			}
			bc, err := reqBool(vr.Raw, "bonus_ids_changed")
			if err != nil {
				return nil, fmt.Errorf("itemset_classic_diff_set %s: %w", vr.RecordKey, err)
			}
			rows = append(rows, []any{id, status, nc, mc, bc, string(vr.Payload)})
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i][0].(int64) < rows[j][0].(int64) })
		plan := tablePlan{Table: "pg_itemset_classic_diff", OriginKey: OriginItemsetClassicDiff,
			Columns: []string{"id", "status", "name_changed", "members_changed", "bonus_ids_changed", "row_json"}, Rows: rows}
		if err := applyPlan(ctx, pool, plan, snap, contentDigest(rows), opts, &results); err != nil {
			return nil, err
		}

		mrows, err := loadVault(ctx, pool, snap, RecordKindItemsetDiffMeta)
		if err != nil {
			return nil, err
		}
		made, err := metaRows(mrows)
		if err != nil {
			return nil, err
		}
		mplan := tablePlan{Table: "pg_itemset_classic_diff_meta", OriginKey: OriginItemsetClassicDiff,
			Columns: []string{"meta_key", "meta_value_json", "meta_text"}, Rows: made}
		if err := applyPlan(ctx, pool, mplan, snap, contentDigest(made), opts, &results); err != nil {
			return nil, err
		}
	}

	return results, nil
}
