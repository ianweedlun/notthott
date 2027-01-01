package pgsidecarspell

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

// DefaultClientSQLite is the pinned offline client export (ingest only,
// opened strictly read-only).
const DefaultClientSQLite = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"

// IngestOptions controls Ingest.
type IngestOptions struct {
	ClientPath string
	Apply      bool
}

// IngestResult is the ingest summary.
type IngestResult struct {
	OriginKey   string         `json:"origin_key"`
	SnapshotID  int64          `json:"snapshot_id,omitempty"`
	FilePath    string         `json:"file_path"`
	FileSHA256  string         `json:"file_sha256"`
	ClientBuild string         `json:"client_build"`
	RowCount    int            `json:"row_count"`
	Counts      map[string]int `json:"record_counts"`
	Applied     bool           `json:"applied"`
}

type vaultRecord struct {
	Kind    string
	Key     string
	Payload map[string]any
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func readClientSQLite(path string) ([]vaultRecord, map[string]int, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	var records []vaultRecord
	counts := map[string]int{}

	// SpellEffect: integers except EffectBasePointsF/Variance REAL.
	// ScalingClass stored faithfully (NULL stays JSON null when present).
	{
		rows, err := db.Query(`SELECT ID, SpellID, EffectIndex, EffectBasePointsF, Variance, ScalingClass, DifficultyID FROM SpellEffect ORDER BY ID`)
		if err != nil {
			return nil, nil, fmt.Errorf("read SpellEffect: %w", err)
		}
		for rows.Next() {
			var id, spellID, effectIndex, difficultyID sql.NullInt64
			var basePoints, variance sql.NullFloat64
			var scaling sql.NullInt64
			if err := rows.Scan(&id, &spellID, &effectIndex, &basePoints, &variance, &scaling, &difficultyID); err != nil {
				rows.Close()
				return nil, nil, err
			}
			payload := map[string]any{
				"ID":                nullableInt(id),
				"SpellID":           nullableInt(spellID),
				"EffectIndex":       nullableInt(effectIndex),
				"EffectBasePointsF": nullableFloat(basePoints),
				"Variance":          nullableFloat(variance),
				"ScalingClass":      nullableInt(scaling),
				"DifficultyID":      nullableInt(difficultyID),
			}
			records = append(records, vaultRecord{Kind: RecordKindSpellEffect, Key: fmt.Sprintf("%d", id.Int64), Payload: payload})
			counts[RecordKindSpellEffect]++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("read SpellEffect: %w", err)
		}
		rows.Close()
	}

	// SpellMisc.
	{
		rows, err := db.Query(`SELECT ID, SpellID, DifficultyID, DurationIndex FROM SpellMisc ORDER BY ID`)
		if err != nil {
			return nil, nil, fmt.Errorf("read SpellMisc: %w", err)
		}
		for rows.Next() {
			var id, spellID, difficultyID, durationIndex sql.NullInt64
			if err := rows.Scan(&id, &spellID, &difficultyID, &durationIndex); err != nil {
				rows.Close()
				return nil, nil, err
			}
			payload := map[string]any{
				"ID":            nullableInt(id),
				"SpellID":       nullableInt(spellID),
				"DifficultyID":  nullableInt(difficultyID),
				"DurationIndex": nullableInt(durationIndex),
			}
			records = append(records, vaultRecord{Kind: RecordKindSpellMisc, Key: fmt.Sprintf("%d", id.Int64), Payload: payload})
			counts[RecordKindSpellMisc]++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("read SpellMisc: %w", err)
		}
		rows.Close()
	}

	// SpellDuration.
	{
		rows, err := db.Query(`SELECT ID, Duration FROM SpellDuration ORDER BY ID`)
		if err != nil {
			return nil, nil, fmt.Errorf("read SpellDuration: %w", err)
		}
		for rows.Next() {
			var id, duration sql.NullInt64
			if err := rows.Scan(&id, &duration); err != nil {
				rows.Close()
				return nil, nil, err
			}
			payload := map[string]any{
				"ID":       nullableInt(id),
				"Duration": nullableInt(duration),
			}
			records = append(records, vaultRecord{Kind: RecordKindSpellDuration, Key: fmt.Sprintf("%d", id.Int64), Payload: payload})
			counts[RecordKindSpellDuration]++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("read SpellDuration: %w", err)
		}
		rows.Close()
	}

	// SpellXDescriptionVariables.
	{
		rows, err := db.Query(`SELECT ID, SpellID, SpellDescriptionVariablesID FROM SpellXDescriptionVariables ORDER BY ID`)
		if err != nil {
			return nil, nil, fmt.Errorf("read SpellXDescriptionVariables: %w", err)
		}
		for rows.Next() {
			var id, spellID, varsID sql.NullInt64
			if err := rows.Scan(&id, &spellID, &varsID); err != nil {
				rows.Close()
				return nil, nil, err
			}
			payload := map[string]any{
				"ID":                          nullableInt(id),
				"SpellID":                     nullableInt(spellID),
				"SpellDescriptionVariablesID": nullableInt(varsID),
			}
			records = append(records, vaultRecord{Kind: RecordKindSpellXDescriptionVariables, Key: fmt.Sprintf("%d", id.Int64), Payload: payload})
			counts[RecordKindSpellXDescriptionVariables]++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("read SpellXDescriptionVariables: %w", err)
		}
		rows.Close()
	}

	// SpellDescriptionVariables.
	{
		rows, err := db.Query(`SELECT ID, Variables FROM SpellDescriptionVariables ORDER BY ID`)
		if err != nil {
			return nil, nil, fmt.Errorf("read SpellDescriptionVariables: %w", err)
		}
		for rows.Next() {
			var id sql.NullInt64
			var variables sql.NullString
			if err := rows.Scan(&id, &variables); err != nil {
				rows.Close()
				return nil, nil, err
			}
			payload := map[string]any{
				"ID":        nullableInt(id),
				"Variables": nullableString(variables),
			}
			records = append(records, vaultRecord{Kind: RecordKindSpellDescriptionVariables, Key: fmt.Sprintf("%d", id.Int64), Payload: payload})
			counts[RecordKindSpellDescriptionVariables]++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("read SpellDescriptionVariables: %w", err)
		}
		rows.Close()
	}

	return records, counts, nil
}

func nullableInt(v sql.NullInt64) any {
	if !v.Valid {
		return nil
	}
	return v.Int64
}

func nullableFloat(v sql.NullFloat64) any {
	if !v.Valid {
		return nil
	}
	return v.Float64
}

func nullableString(v sql.NullString) any {
	if !v.Valid {
		return nil
	}
	return v.String
}

// Ingest reads the client export strictly read-only and, when Apply,
// snapshots the five spell-token tables into Vault source_records
// (ensuring schema + registry first). Without Apply it only reads and
// reports counts/hashes.
func Ingest(ctx context.Context, pool *pgxpool.Pool, opts IngestOptions) (IngestResult, error) {
	path := opts.ClientPath
	if path == "" {
		path = DefaultClientSQLite
	}
	sha, err := fileSHA256(path)
	if err != nil {
		return IngestResult{}, fmt.Errorf("hash %s: %w", path, err)
	}
	records, counts, err := readClientSQLite(path)
	if err != nil {
		return IngestResult{}, err
	}
	res := IngestResult{
		OriginKey: OriginKey, FilePath: path, FileSHA256: sha,
		ClientBuild: ClientBuild, RowCount: len(records), Counts: counts, Applied: opts.Apply,
	}
	if !opts.Apply {
		return res, nil
	}
	if pool == nil {
		return IngestResult{}, fmt.Errorf("ingest --apply requires a PG pool")
	}
	if err := EnsureSchema(ctx, pool); err != nil {
		return IngestResult{}, fmt.Errorf("ensure schema: %w", err)
	}
	if err := EnsureRegistry(ctx, pool); err != nil {
		return IngestResult{}, fmt.Errorf("ensure registry: %w", err)
	}
	snapshotID, err := ingestRecords(ctx, pool, path, sha, records)
	if err != nil {
		return IngestResult{}, fmt.Errorf("ingest %s: %w", OriginKey, err)
	}
	res.SnapshotID = snapshotID
	return res, nil
}

func ingestRecords(ctx context.Context, pool *pgxpool.Pool, path, sha string, records []vaultRecord) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var snapshotID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count)
		VALUES ($1, '', $2, $3, $4, $5, $6)
		ON CONFLICT (origin_key, file_path, file_sha256) DO UPDATE SET row_count = EXCLUDED.row_count, client_build = EXCLUDED.client_build, parser_version = EXCLUDED.parser_version
		RETURNING snapshot_id`,
		OriginKey, ClientBuild, path, sha, ParserVersion, int64(len(records))).Scan(&snapshotID)
	if err != nil {
		return 0, fmt.Errorf("upsert snapshot %s: %w", OriginKey, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id = $1`, snapshotID); err != nil {
		return 0, err
	}
	if len(records) > 0 {
		rowsData := make([][]any, 0, len(records))
		for _, rec := range records {
			raw, err := json.Marshal(rec.Payload)
			if err != nil {
				return 0, err
			}
			sum := sha256.Sum256(raw)
			rowsData = append(rowsData, []any{snapshotID, rec.Kind, rec.Key, string(raw), hex.EncodeToString(sum[:])})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "source_records"}, []string{"snapshot_id", "record_kind", "record_key", "payload", "sha256"}, pgx.CopyFromRows(rowsData)); err != nil {
			return 0, fmt.Errorf("copy source_records %s: %w", OriginKey, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return snapshotID, nil
}
