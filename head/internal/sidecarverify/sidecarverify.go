// Package sidecarverify checks Wave 2 derived PostgreSQL sidecar tables
// against Vault source_records provenance on the same snapshot_id.
//
// It is read-only (SELECT only) and depends only on PostgreSQL via pgx.
package sidecarverify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Origin keys for the five Wave 2 sidecar registrations.
const (
	OriginSpellClassOptions = "client-db2-spell-class-options"
	OriginSpellLevels       = "client-db2-spell-levels"
	OriginItemSparseFaction = "client-db2-item-sparse-faction"
	OriginSpellRankForever  = "client-db2-spell-rank-forever"
	OriginSpellRankClassic  = "client-db2-spell-rank-classic"
)

// Vault record kinds.
const (
	KindSpellClassOptions = "db2_spell_class_options"
	KindSpellLevel        = "db2_spell_level"
	KindItemSparseFaction = "db2_item_sparse_faction"
	KindSpellRankBase     = "db2_spell_rank_base"
	KindSpellRankEffect   = "db2_spell_rank_effect"
)

// TableReport is the per-(table, origin_key) verification result.
type TableReport struct {
	Table                      string `json:"table"`
	OriginKey                  string `json:"origin_key"`
	VaultRecordKind            string `json:"vault_record_kind"`
	SidecarCount               int64  `json:"sidecar_count"`
	VaultRecordCount           int64  `json:"vault_record_count"`
	SidecarPKSetXORCount       int64  `json:"sidecar_pk_set_xor_count"`
	KeyMismatchCount           int64  `json:"key_mismatch_count"`
	OrphanInSidecarCount       int64  `json:"orphan_in_sidecar_count"`
	OrphanInVaultCount         int64  `json:"orphan_in_vault_count"`
	PayloadValueMismatches     int64  `json:"payload_value_mismatches"`
	SidecarMissingSnapshotRefs int64  `json:"sidecar_missing_snapshot_refs"`
	SidecarOriginKeyMismatches int64  `json:"sidecar_origin_key_mismatches"`
	SidecarUnregisteredOrigins int64  `json:"sidecar_unregistered_origins"`
}

// Report is the full Wave 2 sidecar verification report.
type Report struct {
	TablesChecked              []string      `json:"tables_checked"`
	TotalSidecarRows           int64         `json:"total_sidecar_rows"`
	SidecarMissingSnapshotRefs int64         `json:"sidecar_missing_snapshot_refs"`
	SidecarOriginKeyMismatches int64         `json:"sidecar_origin_key_mismatches"`
	SidecarUnregisteredOrigins int64         `json:"sidecar_unregistered_origins"`
	PerTable                   []TableReport `json:"per_table"`
	VaultBadSHA256             int64         `json:"vault_bad_sha256"`
	PayloadValueMismatches     int64         `json:"payload_value_mismatches"`
	KeyMismatchCount           int64         `json:"key_mismatch_count"`
}

type reportJSON struct {
	TablesChecked              []string      `json:"tables_checked"`
	TotalSidecarRows           int64         `json:"total_sidecar_rows"`
	SidecarMissingSnapshotRefs int64         `json:"sidecar_missing_snapshot_refs"`
	SidecarOriginKeyMismatches int64         `json:"sidecar_origin_key_mismatches"`
	SidecarUnregisteredOrigins int64         `json:"sidecar_unregistered_origins"`
	PerTable                   []TableReport `json:"per_table"`
	VaultBadSHA256             int64         `json:"vault_bad_sha256"`
	PayloadValueMismatches     int64         `json:"payload_value_mismatches"`
	KeyMismatchCount           int64         `json:"key_mismatch_count"`
	HasViolations              bool          `json:"has_violations"`
	OK                         bool          `json:"ok"`
}

func (r Report) MarshalJSON() ([]byte, error) {
	return json.Marshal(reportJSON{
		TablesChecked:              r.TablesChecked,
		TotalSidecarRows:           r.TotalSidecarRows,
		SidecarMissingSnapshotRefs: r.SidecarMissingSnapshotRefs,
		SidecarOriginKeyMismatches: r.SidecarOriginKeyMismatches,
		SidecarUnregisteredOrigins: r.SidecarUnregisteredOrigins,
		PerTable:                   r.PerTable,
		VaultBadSHA256:             r.VaultBadSHA256,
		PayloadValueMismatches:     r.PayloadValueMismatches,
		KeyMismatchCount:           r.KeyMismatchCount,
		HasViolations:              r.HasViolations(),
		OK:                         !r.HasViolations(),
	})
}

// HasViolations reports whether any violation count is non-zero, or any
// per-table sidecar/vault count disagrees.
func (r Report) HasViolations() bool {
	if r.SidecarMissingSnapshotRefs != 0 || r.SidecarOriginKeyMismatches != 0 ||
		r.SidecarUnregisteredOrigins != 0 || r.VaultBadSHA256 != 0 ||
		r.PayloadValueMismatches != 0 || r.KeyMismatchCount != 0 {
		return true
	}
	for _, t := range r.PerTable {
		if t.SidecarCount != t.VaultRecordCount || t.SidecarPKSetXORCount != 0 ||
			t.KeyMismatchCount != 0 || t.PayloadValueMismatches != 0 ||
			t.SidecarMissingSnapshotRefs != 0 || t.SidecarOriginKeyMismatches != 0 ||
			t.SidecarUnregisteredOrigins != 0 {
			return true
		}
	}
	return false
}

// OK reports that the report is clean.
func (r Report) OK() bool { return !r.HasViolations() }

// ExitCodeForReport returns 0 for a clean report and 1 on any violation.
func ExitCodeForReport(r Report) int {
	if r.HasViolations() {
		return 1
	}
	return 0
}

// CanonicalSHA256 returns lowercase hex SHA-256 of canonical Go
// json.Marshal(json.Unmarshal(rawPayload, &v any)).
func CanonicalSHA256(rawPayload []byte) (string, error) {
	var v any
	if err := json.Unmarshal(rawPayload, &v); err != nil {
		return "", fmt.Errorf("canonical sha256: unmarshal payload: %w", err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("canonical sha256: marshal payload: %w", err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

type spec struct {
	table     string
	originKey string
	kind      string
	keyExpr   string // sidecar key expression, qualified with alias t

	sidecarCountQ string
	vaultCountQ   string
	missingQ      string
	originMisQ    string
	unregQ        string
	orphanSqQ     string
	orphanVqQ     string
}

var specs = []spec{
	{
		table: "pg_spell_class_options", originKey: OriginSpellClassOptions, kind: KindSpellClassOptions,
		keyExpr:       "t.row_id::text",
		sidecarCountQ: `SELECT count(*) FROM public.pg_spell_class_options WHERE origin_key = $1`,
		missingQ:      `SELECT count(*) FROM public.pg_spell_class_options t LEFT JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.snapshot_id IS NULL`,
		originMisQ:    `SELECT count(*) FROM public.pg_spell_class_options t JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.origin_key <> t.origin_key`,
		unregQ:        `SELECT count(*) FROM public.pg_spell_class_options t LEFT JOIN public.source_registry r ON r.origin_key = t.origin_key WHERE t.origin_key = $1 AND r.origin_key IS NULL`,
		orphanSqQ:     `SELECT count(*) FROM public.pg_spell_class_options t LEFT JOIN public.source_records sr ON sr.snapshot_id = t.snapshot_id AND sr.record_kind = $2 AND sr.record_key = t.row_id::text WHERE t.origin_key = $1 AND sr.record_key IS NULL`,
		orphanVqQ:     `SELECT count(*) FROM public.source_records sr JOIN public.source_snapshots ss ON ss.snapshot_id = sr.snapshot_id LEFT JOIN public.pg_spell_class_options t ON t.snapshot_id = sr.snapshot_id AND t.origin_key = $1 AND t.row_id::text = sr.record_key WHERE sr.record_kind = $2 AND ss.origin_key = $1 AND t.snapshot_id IS NULL`,
	},
	{
		table: "pg_spell_level", originKey: OriginSpellLevels, kind: KindSpellLevel,
		keyExpr:       "t.row_id::text",
		sidecarCountQ: `SELECT count(*) FROM public.pg_spell_level WHERE origin_key = $1`,
		missingQ:      `SELECT count(*) FROM public.pg_spell_level t LEFT JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.snapshot_id IS NULL`,
		originMisQ:    `SELECT count(*) FROM public.pg_spell_level t JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.origin_key <> t.origin_key`,
		unregQ:        `SELECT count(*) FROM public.pg_spell_level t LEFT JOIN public.source_registry r ON r.origin_key = t.origin_key WHERE t.origin_key = $1 AND r.origin_key IS NULL`,
		orphanSqQ:     `SELECT count(*) FROM public.pg_spell_level t LEFT JOIN public.source_records sr ON sr.snapshot_id = t.snapshot_id AND sr.record_kind = $2 AND sr.record_key = t.row_id::text WHERE t.origin_key = $1 AND sr.record_key IS NULL`,
		orphanVqQ:     `SELECT count(*) FROM public.source_records sr JOIN public.source_snapshots ss ON ss.snapshot_id = sr.snapshot_id LEFT JOIN public.pg_spell_level t ON t.snapshot_id = sr.snapshot_id AND t.origin_key = $1 AND t.row_id::text = sr.record_key WHERE sr.record_kind = $2 AND ss.origin_key = $1 AND t.snapshot_id IS NULL`,
	},
	{
		table: "pg_item_sparse_faction", originKey: OriginItemSparseFaction, kind: KindItemSparseFaction,
		keyExpr:       "t.item_id::text",
		sidecarCountQ: `SELECT count(*) FROM public.pg_item_sparse_faction WHERE origin_key = $1`,
		missingQ:      `SELECT count(*) FROM public.pg_item_sparse_faction t LEFT JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.snapshot_id IS NULL`,
		originMisQ:    `SELECT count(*) FROM public.pg_item_sparse_faction t JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.origin_key <> t.origin_key`,
		unregQ:        `SELECT count(*) FROM public.pg_item_sparse_faction t LEFT JOIN public.source_registry r ON r.origin_key = t.origin_key WHERE t.origin_key = $1 AND r.origin_key IS NULL`,
		orphanSqQ:     `SELECT count(*) FROM public.pg_item_sparse_faction t LEFT JOIN public.source_records sr ON sr.snapshot_id = t.snapshot_id AND sr.record_kind = $2 AND sr.record_key = t.item_id::text WHERE t.origin_key = $1 AND sr.record_key IS NULL`,
		orphanVqQ:     `SELECT count(*) FROM public.source_records sr JOIN public.source_snapshots ss ON ss.snapshot_id = sr.snapshot_id LEFT JOIN public.pg_item_sparse_faction t ON t.snapshot_id = sr.snapshot_id AND t.origin_key = $1 AND t.item_id::text = sr.record_key WHERE sr.record_kind = $2 AND ss.origin_key = $1 AND t.snapshot_id IS NULL`,
	},
	{
		table: "pg_spell_rank_base", originKey: OriginSpellRankForever, kind: KindSpellRankBase,
		keyExpr:       "t.spell_id::text",
		sidecarCountQ: `SELECT count(*) FROM public.pg_spell_rank_base WHERE origin_key = $1`,
		missingQ:      `SELECT count(*) FROM public.pg_spell_rank_base t LEFT JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.snapshot_id IS NULL`,
		originMisQ:    `SELECT count(*) FROM public.pg_spell_rank_base t JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.origin_key <> t.origin_key`,
		unregQ:        `SELECT count(*) FROM public.pg_spell_rank_base t LEFT JOIN public.source_registry r ON r.origin_key = t.origin_key WHERE t.origin_key = $1 AND r.origin_key IS NULL`,
		orphanSqQ:     `SELECT count(*) FROM public.pg_spell_rank_base t LEFT JOIN public.source_records sr ON sr.snapshot_id = t.snapshot_id AND sr.record_kind = $2 AND sr.record_key = t.spell_id::text WHERE t.origin_key = $1 AND sr.record_key IS NULL`,
		orphanVqQ:     `SELECT count(*) FROM public.source_records sr JOIN public.source_snapshots ss ON ss.snapshot_id = sr.snapshot_id LEFT JOIN public.pg_spell_rank_base t ON t.snapshot_id = sr.snapshot_id AND t.origin_key = $1 AND t.spell_id::text = sr.record_key WHERE sr.record_kind = $2 AND ss.origin_key = $1 AND t.snapshot_id IS NULL`,
	},
	{
		table: "pg_spell_rank_base", originKey: OriginSpellRankClassic, kind: KindSpellRankBase,
		keyExpr:       "t.spell_id::text",
		sidecarCountQ: `SELECT count(*) FROM public.pg_spell_rank_base WHERE origin_key = $1`,
		missingQ:      `SELECT count(*) FROM public.pg_spell_rank_base t LEFT JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.snapshot_id IS NULL`,
		originMisQ:    `SELECT count(*) FROM public.pg_spell_rank_base t JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.origin_key <> t.origin_key`,
		unregQ:        `SELECT count(*) FROM public.pg_spell_rank_base t LEFT JOIN public.source_registry r ON r.origin_key = t.origin_key WHERE t.origin_key = $1 AND r.origin_key IS NULL`,
		orphanSqQ:     `SELECT count(*) FROM public.pg_spell_rank_base t LEFT JOIN public.source_records sr ON sr.snapshot_id = t.snapshot_id AND sr.record_kind = $2 AND sr.record_key = t.spell_id::text WHERE t.origin_key = $1 AND sr.record_key IS NULL`,
		orphanVqQ:     `SELECT count(*) FROM public.source_records sr JOIN public.source_snapshots ss ON ss.snapshot_id = sr.snapshot_id LEFT JOIN public.pg_spell_rank_base t ON t.snapshot_id = sr.snapshot_id AND t.origin_key = $1 AND t.spell_id::text = sr.record_key WHERE sr.record_kind = $2 AND ss.origin_key = $1 AND t.snapshot_id IS NULL`,
	},
	{
		table: "pg_spell_rank_effect", originKey: OriginSpellRankForever, kind: KindSpellRankEffect,
		keyExpr:       "t.spell_id::text || ':' || t.effect_index::text || ':' || t.source_pk::text",
		sidecarCountQ: `SELECT count(*) FROM public.pg_spell_rank_effect WHERE origin_key = $1`,
		missingQ:      `SELECT count(*) FROM public.pg_spell_rank_effect t LEFT JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.snapshot_id IS NULL`,
		originMisQ:    `SELECT count(*) FROM public.pg_spell_rank_effect t JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.origin_key <> t.origin_key`,
		unregQ:        `SELECT count(*) FROM public.pg_spell_rank_effect t LEFT JOIN public.source_registry r ON r.origin_key = t.origin_key WHERE t.origin_key = $1 AND r.origin_key IS NULL`,
		orphanSqQ:     `SELECT count(*) FROM public.pg_spell_rank_effect t LEFT JOIN public.source_records sr ON sr.snapshot_id = t.snapshot_id AND sr.record_kind = $2 AND sr.record_key = (t.spell_id::text || ':' || t.effect_index::text || ':' || t.source_pk::text) WHERE t.origin_key = $1 AND sr.record_key IS NULL`,
		orphanVqQ:     `SELECT count(*) FROM public.source_records sr JOIN public.source_snapshots ss ON ss.snapshot_id = sr.snapshot_id LEFT JOIN public.pg_spell_rank_effect t ON t.snapshot_id = sr.snapshot_id AND t.origin_key = $1 AND (t.spell_id::text || ':' || t.effect_index::text || ':' || t.source_pk::text) = sr.record_key WHERE sr.record_kind = $2 AND ss.origin_key = $1 AND t.snapshot_id IS NULL`,
	},
	{
		table: "pg_spell_rank_effect", originKey: OriginSpellRankClassic, kind: KindSpellRankEffect,
		keyExpr:       "t.spell_id::text || ':' || t.effect_index::text || ':' || t.source_pk::text",
		sidecarCountQ: `SELECT count(*) FROM public.pg_spell_rank_effect WHERE origin_key = $1`,
		missingQ:      `SELECT count(*) FROM public.pg_spell_rank_effect t LEFT JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.snapshot_id IS NULL`,
		originMisQ:    `SELECT count(*) FROM public.pg_spell_rank_effect t JOIN public.source_snapshots s ON s.snapshot_id = t.snapshot_id WHERE t.origin_key = $1 AND s.origin_key <> t.origin_key`,
		unregQ:        `SELECT count(*) FROM public.pg_spell_rank_effect t LEFT JOIN public.source_registry r ON r.origin_key = t.origin_key WHERE t.origin_key = $1 AND r.origin_key IS NULL`,
		orphanSqQ:     `SELECT count(*) FROM public.pg_spell_rank_effect t LEFT JOIN public.source_records sr ON sr.snapshot_id = t.snapshot_id AND sr.record_kind = $2 AND sr.record_key = (t.spell_id::text || ':' || t.effect_index::text || ':' || t.source_pk::text) WHERE t.origin_key = $1 AND sr.record_key IS NULL`,
		orphanVqQ:     `SELECT count(*) FROM public.source_records sr JOIN public.source_snapshots ss ON ss.snapshot_id = sr.snapshot_id LEFT JOIN public.pg_spell_rank_effect t ON t.snapshot_id = sr.snapshot_id AND t.origin_key = $1 AND (t.spell_id::text || ':' || t.effect_index::text || ':' || t.source_pk::text) = sr.record_key WHERE sr.record_kind = $2 AND ss.origin_key = $1 AND t.snapshot_id IS NULL`,
	},
}

const vaultCountQ = `SELECT count(*) FROM public.source_records sr JOIN public.source_snapshots ss ON ss.snapshot_id = sr.snapshot_id WHERE sr.record_kind = $2 AND ss.origin_key = $1`

var vaultKinds = []string{KindSpellClassOptions, KindSpellLevel, KindItemSparseFaction, KindSpellRankBase, KindSpellRankEffect}
var vaultOrigins = []string{OriginSpellClassOptions, OriginSpellLevels, OriginItemSparseFaction, OriginSpellRankForever, OriginSpellRankClassic}

// CheckWave2 runs all Wave 2 sidecar verification checks (SELECT only).
func CheckWave2(ctx context.Context, pool *pgxpool.Pool) (Report, error) {
	if pool == nil {
		return Report{}, fmt.Errorf("sidecarverify: nil pool")
	}
	report := Report{
		TablesChecked: []string{"pg_spell_class_options", "pg_spell_level", "pg_item_sparse_faction", "pg_spell_rank_base", "pg_spell_rank_effect"},
	}
	for _, sp := range specs {
		tr := TableReport{Table: sp.table, OriginKey: sp.originKey, VaultRecordKind: sp.kind}
		var err error
		if err = pool.QueryRow(ctx, sp.sidecarCountQ, sp.originKey).Scan(&tr.SidecarCount); err != nil {
			return Report{}, fmt.Errorf("sidecar count %s/%s: %w", sp.table, sp.originKey, err)
		}
		if err = pool.QueryRow(ctx, vaultCountQ, sp.originKey, sp.kind).Scan(&tr.VaultRecordCount); err != nil {
			return Report{}, fmt.Errorf("vault count %s/%s: %w", sp.table, sp.originKey, err)
		}
		if err = pool.QueryRow(ctx, sp.missingQ, sp.originKey).Scan(&tr.SidecarMissingSnapshotRefs); err != nil {
			return Report{}, fmt.Errorf("missing snapshot refs %s/%s: %w", sp.table, sp.originKey, err)
		}
		if err = pool.QueryRow(ctx, sp.originMisQ, sp.originKey).Scan(&tr.SidecarOriginKeyMismatches); err != nil {
			return Report{}, fmt.Errorf("origin mismatches %s/%s: %w", sp.table, sp.originKey, err)
		}
		if err = pool.QueryRow(ctx, sp.unregQ, sp.originKey).Scan(&tr.SidecarUnregisteredOrigins); err != nil {
			return Report{}, fmt.Errorf("unregistered origins %s/%s: %w", sp.table, sp.originKey, err)
		}
		if err = pool.QueryRow(ctx, sp.orphanSqQ, sp.originKey, sp.kind).Scan(&tr.OrphanInSidecarCount); err != nil {
			return Report{}, fmt.Errorf("orphan in sidecar %s/%s: %w", sp.table, sp.originKey, err)
		}
		if err = pool.QueryRow(ctx, sp.orphanVqQ, sp.originKey, sp.kind).Scan(&tr.OrphanInVaultCount); err != nil {
			return Report{}, fmt.Errorf("orphan in vault %s/%s: %w", sp.table, sp.originKey, err)
		}
		tr.KeyMismatchCount = tr.OrphanInSidecarCount + tr.OrphanInVaultCount
		tr.SidecarPKSetXORCount = tr.KeyMismatchCount

		// Payload value parity.
		switch sp.table {
		case "pg_spell_class_options":
			tr.PayloadValueMismatches, err = checkClassOptionsPayload(ctx, pool, sp.originKey)
		case "pg_spell_level":
			tr.PayloadValueMismatches, err = checkSpellLevelPayload(ctx, pool, sp.originKey)
		case "pg_item_sparse_faction":
			tr.PayloadValueMismatches, err = checkItemSparsePayload(ctx, pool, sp.originKey)
		case "pg_spell_rank_effect":
			tr.PayloadValueMismatches, err = checkRankEffectSample(ctx, pool, sp.originKey)
		}
		if err != nil {
			return Report{}, fmt.Errorf("payload parity %s/%s: %w", sp.table, sp.originKey, err)
		}

		report.PerTable = append(report.PerTable, tr)
		report.TotalSidecarRows += tr.SidecarCount
		report.SidecarMissingSnapshotRefs += tr.SidecarMissingSnapshotRefs
		report.SidecarOriginKeyMismatches += tr.SidecarOriginKeyMismatches
		report.SidecarUnregisteredOrigins += tr.SidecarUnregisteredOrigins
		report.PayloadValueMismatches += tr.PayloadValueMismatches
		report.KeyMismatchCount += tr.KeyMismatchCount
	}

	// Vault sha256 canonical round-trip over our record kinds/origins.
	bad, err := checkVaultSHA256(ctx, pool)
	if err != nil {
		return Report{}, fmt.Errorf("vault sha256 check: %w", err)
	}
	report.VaultBadSHA256 = bad
	if report.PerTable == nil {
		report.PerTable = []TableReport{}
	}
	return report, nil
}

func checkVaultSHA256(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	rows, err := pool.Query(ctx, `
SELECT sr.payload, sr.sha256
  FROM public.source_records sr
  JOIN public.source_snapshots ss ON ss.snapshot_id = sr.snapshot_id
 WHERE sr.record_kind = ANY($1) AND ss.origin_key = ANY($2)`, vaultKinds, vaultOrigins)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var bad int64
	for rows.Next() {
		var raw []byte
		var stored string
		if err := rows.Scan(&raw, &stored); err != nil {
			return 0, fmt.Errorf("scan vault row: %w", err)
		}
		got, err := CanonicalSHA256(raw)
		if err != nil || got != strings.ToLower(strings.TrimSpace(stored)) {
			bad++
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return bad, nil
}

func decodePayloadMap(raw []byte) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

func payloadInt(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		if n != float64(int64(n)) {
			return 0, false
		}
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case string:
		var i int64
		_, err := fmt.Sscan(n, &i)
		return i, err == nil && n != ""
	default:
		return 0, false
	}
}

func payloadFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

// reqField reports (value, present-and-int, missing-or-nil).
func checkIntField(m map[string]any, key string, want int64, missingAsZero bool) bool {
	v, ok := m[key]
	if !ok || v == nil {
		if missingAsZero {
			return want == 0
		}
		return false
	}
	got, ok := payloadInt(v)
	return ok && got == want
}

func checkClassOptionsPayload(ctx context.Context, pool *pgxpool.Pool, origin string) (int64, error) {
	rows, err := pool.Query(ctx, `
SELECT sr.payload, t.row_id, t.spell_id, t.spell_class_set, t.mask_0, t.mask_1, t.mask_2, t.mask_3
  FROM public.pg_spell_class_options t
  JOIN public.source_records sr ON sr.snapshot_id = t.snapshot_id AND sr.record_kind = 'db2_spell_class_options' AND sr.record_key = t.row_id::text
 WHERE t.origin_key = $1`, origin)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var bad int64
	for rows.Next() {
		var raw []byte
		var rowID, spellID, set, m0, m1, m2, m3 int64
		if err := rows.Scan(&raw, &rowID, &spellID, &set, &m0, &m1, &m2, &m3); err != nil {
			return 0, err
		}
		m, err := decodePayloadMap(raw)
		if err != nil {
			bad++
			continue
		}
		if !checkIntField(m, "id", rowID, false) ||
			!checkIntField(m, "spell_id", spellID, false) ||
			!checkIntField(m, "spell_class_set", set, false) ||
			!checkIntField(m, "mask_0", m0, true) ||
			!checkIntField(m, "mask_1", m1, true) ||
			!checkIntField(m, "mask_2", m2, true) ||
			!checkIntField(m, "mask_3", m3, true) {
			bad++
		}
	}
	return bad, rows.Err()
}

func checkSpellLevelPayload(ctx context.Context, pool *pgxpool.Pool, origin string) (int64, error) {
	rows, err := pool.Query(ctx, `
SELECT sr.payload, t.row_id, t.spell_id, t.spell_level, t.base_level, t.max_level, t.difficulty_id
  FROM public.pg_spell_level t
  JOIN public.source_records sr ON sr.snapshot_id = t.snapshot_id AND sr.record_kind = 'db2_spell_level' AND sr.record_key = t.row_id::text
 WHERE t.origin_key = $1`, origin)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var bad int64
	for rows.Next() {
		var raw []byte
		var rowID, spellID, lvl, base, maxl, diff int64
		if err := rows.Scan(&raw, &rowID, &spellID, &lvl, &base, &maxl, &diff); err != nil {
			return 0, err
		}
		m, err := decodePayloadMap(raw)
		if err != nil {
			bad++
			continue
		}
		if !checkIntField(m, "id", rowID, false) ||
			!checkIntField(m, "spell_id", spellID, false) ||
			!checkIntField(m, "spell_level", lvl, false) ||
			!checkIntField(m, "base_level", base, false) ||
			!checkIntField(m, "max_level", maxl, false) ||
			!checkIntField(m, "difficulty_id", diff, false) {
			bad++
		}
	}
	return bad, rows.Err()
}

func checkItemSparsePayload(ctx context.Context, pool *pgxpool.Pool, origin string) (int64, error) {
	rows, err := pool.Query(ctx, `
SELECT sr.payload, t.item_id, t.min_faction_id, t.min_reputation
  FROM public.pg_item_sparse_faction t
  JOIN public.source_records sr ON sr.snapshot_id = t.snapshot_id AND sr.record_kind = 'db2_item_sparse_faction' AND sr.record_key = t.item_id::text
 WHERE t.origin_key = $1`, origin)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var bad int64
	for rows.Next() {
		var raw []byte
		var itemID, mf, mr int64
		if err := rows.Scan(&raw, &itemID, &mf, &mr); err != nil {
			return 0, err
		}
		m, err := decodePayloadMap(raw)
		if err != nil {
			bad++
			continue
		}
		if !checkIntField(m, "id", itemID, false) ||
			!checkIntField(m, "min_faction_id", mf, false) ||
			!checkIntField(m, "min_reputation", mr, false) {
			bad++
		}
	}
	return bad, rows.Err()
}

func checkRankEffectSample(ctx context.Context, pool *pgxpool.Pool, origin string) (int64, error) {
	rows, err := pool.Query(ctx, `
SELECT sr.payload, t.base_val
  FROM public.pg_spell_rank_effect t
  JOIN public.source_records sr ON sr.snapshot_id = t.snapshot_id AND sr.record_kind = 'db2_spell_rank_effect'
       AND sr.record_key = (t.spell_id::text || ':' || t.effect_index::text || ':' || t.source_pk::text)
 WHERE t.origin_key = $1
 ORDER BY t.spell_id, t.source_pk
 LIMIT 200`, origin)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var bad int64
	for rows.Next() {
		var raw []byte
		var baseVal any
		if err := rows.Scan(&raw, &baseVal); err != nil {
			return 0, err
		}
		m, err := decodePayloadMap(raw)
		if err != nil {
			bad++
			continue
		}
		pv, present := m["base_val"]
		if !present || pv == nil {
			if baseVal != nil {
				bad++
			}
			continue
		}
		wantF, ok := payloadFloat(pv)
		if !ok {
			bad++
			continue
		}
		gotF, ok := payloadFloat(baseVal)
		if !ok || gotF != wantF {
			bad++
		}
	}
	return bad, rows.Err()
}
