package pgdiffheld

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

// Default offline artifact paths (ingest only; read-only).
const (
	DefaultDiffSQLite = "/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite"
	DefaultHeldSQLite = "/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite"
)

// IngestOptions controls Ingest.
type IngestOptions struct {
	DiffPath string
	HeldPath string
	Apply    bool
}

// OriginResult is the per-origin ingest summary.
type OriginResult struct {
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

type artifact struct {
	originKey   string
	path        string
	clientBuild string
	records     []vaultRecord
	counts      map[string]int
	sha         string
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

func valueString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case int64:
		return fmt.Sprintf("%d", t)
	case float64:
		return fmt.Sprintf("%v", t)
	case []byte:
		return string(t)
	default:
		return fmt.Sprintf("%v", t)
	}
}

func recordKeyFor(spec TableSpec, payload map[string]any) string {
	parts := make([]string, 0, len(spec.RecordKeyParts))
	for _, k := range spec.RecordKeyParts {
		parts = append(parts, valueString(payload[k]))
	}
	return strings.Join(parts, ":")
}

func readArtifact(path, originKey, clientBuild string, specs []TableSpec) (*artifact, error) {
	sha, err := fileSHA256(path)
	if err != nil {
		return nil, fmt.Errorf("hash %s: %w", path, err)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	art := &artifact{originKey: originKey, path: path, clientBuild: clientBuild, counts: map[string]int{}, sha: sha}
	for _, spec := range specs {
		rows, err := db.Query(fmt.Sprintf(`SELECT * FROM "%s"`, spec.VaultKind))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", spec.VaultKind, err)
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return nil, err
		}
		for rows.Next() {
			holders := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range holders {
				ptrs[i] = &holders[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return nil, err
			}
			payload := make(map[string]any, len(cols))
			for i, c := range cols {
				v := holders[i]
				if b, ok := v.([]byte); ok {
					v = string(b)
				}
				payload[c] = v
			}
			art.records = append(art.records, vaultRecord{Kind: spec.VaultKind, Key: recordKeyFor(spec, payload), Payload: payload})
			art.counts[spec.VaultKind]++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("read %s: %w", spec.VaultKind, err)
		}
		rows.Close()
	}
	// Client build from artifact meta when present (diff live build / held target build).
	if build := metaBuild(art.records, "live._meta.build_version", "rare_target_build"); build != "" {
		art.clientBuild = build
	}
	if art.clientBuild == "" {
		art.clientBuild = "1.60.1.71619"
	}
	return art, nil
}

func metaBuild(records []vaultRecord, keys ...string) string {
	for _, r := range records {
		if r.Kind != "diff_meta" && r.Kind != "oracle_meta" {
			continue
		}
		key := valueString(r.Payload["key"])
		for _, want := range keys {
			if key == want {
				return valueString(r.Payload["value"])
			}
		}
	}
	return ""
}

func specsForOrigin(originKey string) []TableSpec {
	var out []TableSpec
	for _, s := range Specs {
		if s.OriginKey == originKey {
			out = append(out, s)
		}
	}
	return out
}

// ReadArtifacts reads both offline artifacts (read-only) without touching PG.
// Used for dry-run reporting and by Ingest.
func ReadArtifacts(opts IngestOptions) ([]OriginResult, []*artifact, error) {
	diffPath := opts.DiffPath
	if diffPath == "" {
		diffPath = DefaultDiffSQLite
	}
	heldPath := opts.HeldPath
	if heldPath == "" {
		heldPath = DefaultHeldSQLite
	}
	diffArt, err := readArtifact(diffPath, OriginDiffArtifact, "1.60.1.71619", specsForOrigin(OriginDiffArtifact))
	if err != nil {
		return nil, nil, err
	}
	heldArt, err := readArtifact(heldPath, OriginHeldOracle, "1.60.1.71619", specsForOrigin(OriginHeldOracle))
	if err != nil {
		return nil, nil, err
	}
	arts := []*artifact{diffArt, heldArt}
	results := make([]OriginResult, 0, len(arts))
	for _, a := range arts {
		results = append(results, OriginResult{
			OriginKey: a.originKey, FilePath: a.path, FileSHA256: a.sha,
			ClientBuild: a.clientBuild, RowCount: len(a.records), Counts: a.counts, Applied: opts.Apply,
		})
	}
	return results, arts, nil
}

func ingestArtifact(ctx context.Context, pool *pgxpool.Pool, a *artifact) (int64, error) {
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
		a.originKey, a.clientBuild, a.path, a.sha, ParserVersion, int64(len(a.records))).Scan(&snapshotID)
	if err != nil {
		return 0, fmt.Errorf("upsert snapshot %s: %w", a.originKey, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id = $1`, snapshotID); err != nil {
		return 0, err
	}
	if len(a.records) > 0 {
		rowsData := make([][]any, 0, len(a.records))
		for _, rec := range a.records {
			raw, err := json.Marshal(rec.Payload)
			if err != nil {
				return 0, err
			}
			sum := sha256.Sum256(raw)
			rowsData = append(rowsData, []any{snapshotID, rec.Kind, rec.Key, string(raw), hex.EncodeToString(sum[:])})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "source_records"}, []string{"snapshot_id", "record_kind", "record_key", "payload", "sha256"}, pgx.CopyFromRows(rowsData)); err != nil {
			return 0, fmt.Errorf("copy source_records %s: %w", a.originKey, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return snapshotID, nil
}

// Ingest reads both offline artifacts strictly read-only and, when Apply,
// snapshots them into Vault source_records (ensuring schema + registry first).
// Without Apply it only reads and reports counts/hashes.
func Ingest(ctx context.Context, pool *pgxpool.Pool, opts IngestOptions) ([]OriginResult, error) {
	results, arts, err := ReadArtifacts(opts)
	if err != nil {
		return nil, err
	}
	if !opts.Apply {
		return results, nil
	}
	if pool == nil {
		return nil, fmt.Errorf("ingest --apply requires a PG pool")
	}
	if err := EnsureSchema(ctx, pool); err != nil {
		return nil, fmt.Errorf("ensure schema: %w", err)
	}
	if err := EnsureRegistry(ctx, pool); err != nil {
		return nil, fmt.Errorf("ensure registry: %w", err)
	}
	for i, a := range arts {
		sid, err := ingestArtifact(ctx, pool, a)
		if err != nil {
			return nil, fmt.Errorf("ingest %s: %w", a.originKey, err)
		}
		results[i].SnapshotID = sid
	}
	return results, nil
}
