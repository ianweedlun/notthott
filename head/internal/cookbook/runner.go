package cookbook

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RunOptions controls one cookbook run invocation.
type RunOptions struct {
	Recipes []string // aliases or recipe_keys; empty = all recipes
	Apply   bool
	CodeSHA string // falls back to NOTTHOTT_CODE_SHA when empty
}

// SampleAssertion is one assertion rendered in a dry-run summary.
type SampleAssertion struct {
	Kind         string          `json:"kind"`
	EntityID     string          `json:"entity_id"`
	Property     string          `json:"property"`
	ValueJSON    json.RawMessage `json:"value_json"`
	Rank         string          `json:"rank"`
	OriginKey    string          `json:"origin_key"`
	Layer        string          `json:"layer"`
	Source       string          `json:"source"`
	SourceCommit string          `json:"source_commit"`
	TargetBuild  string          `json:"target_build"`
}

// Result is the per-recipe run summary printed by the CLI.
type Result struct {
	Recipe          string            `json:"recipe"`
	RecipeKey       string            `json:"recipe_key"`
	RecipeVersion   string            `json:"recipe_version"`
	OriginKey       string            `json:"origin_key"`
	SnapshotID      int64             `json:"snapshot_id"`
	Count           int               `json:"count"`
	AssertionDigest string            `json:"assertion_digest"`
	Applied         bool              `json:"applied"`
	Sample          []SampleAssertion `json:"sample,omitempty"`
}

const maxSample = 5

func resolveRecipes(names []string) ([]RecipeDef, error) {
	if len(names) == 0 {
		return Recipes, nil
	}
	out := make([]RecipeDef, 0, len(names))
	seen := make(map[string]bool)
	for _, name := range names {
		for _, part := range strings.Split(name, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			def, ok := FindRecipe(part)
			if !ok {
				return nil, fmt.Errorf("unknown recipe %q (want one of %s)", part, DefaultRecipeList())
			}
			if !seen[def.Key] {
				seen[def.Key] = true
				out = append(out, def)
			}
		}
	}
	if len(out) == 0 {
		return Recipes, nil
	}
	return out, nil
}

func latestSnapshot(ctx context.Context, pool *pgxpool.Pool, originKey string) (SnapshotMeta, error) {
	var snap SnapshotMeta
	err := pool.QueryRow(ctx, `
		SELECT snapshot_id, origin_key, source_commit, client_build, file_sha256, file_path
		  FROM public.source_snapshots
		 WHERE origin_key = $1
		 ORDER BY snapshot_id DESC
		 LIMIT 1`, originKey).Scan(
		&snap.SnapshotID, &snap.OriginKey, &snap.SourceCommit,
		&snap.ClientBuild, &snap.FileSHA256, &snap.FilePath)
	if err != nil {
		return SnapshotMeta{}, fmt.Errorf("latest snapshot for origin %s: %w (run ingest first)", originKey, err)
	}
	if snap.ClientBuild == "" {
		snap.ClientBuild = "1.60.1.71619"
	}
	return snap, nil
}

func loadVaultRows(ctx context.Context, pool *pgxpool.Pool, snap SnapshotMeta, recordKinds []string) ([]VaultRow, error) {
	rows, err := pool.Query(ctx, `
		SELECT record_kind, record_key, payload, sha256
		  FROM public.source_records
		 WHERE snapshot_id = $1 AND record_kind = ANY($2)
		 ORDER BY record_kind, record_key`, snap.SnapshotID, recordKinds)
	if err != nil {
		return nil, fmt.Errorf("load vault rows for %s snapshot %d: %w", snap.OriginKey, snap.SnapshotID, err)
	}
	defer rows.Close()
	var out []VaultRow
	for rows.Next() {
		var row VaultRow
		var payload []byte
		if err := rows.Scan(&row.RecordKind, &row.RecordKey, &payload, &row.SHA256); err != nil {
			return nil, err
		}
		row.Payload = map[string]any{}
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &row.Payload); err != nil {
				return nil, fmt.Errorf("decode vault payload %s/%s: %w", row.RecordKind, row.RecordKey, err)
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func toResult(def RecipeDef, snap SnapshotMeta, assertions []AssertionOut, applied bool) Result {
	res := Result{
		Recipe: def.Alias, RecipeKey: def.Key, RecipeVersion: def.Version,
		OriginKey: def.OriginKey, SnapshotID: snap.SnapshotID,
		Count: len(assertions), AssertionDigest: AssertionDigest(assertions),
		Applied: applied,
	}
	for i, a := range SortAssertions(assertions) {
		if i >= maxSample {
			break
		}
		res.Sample = append(res.Sample, SampleAssertion{
			Kind: a.Kind, EntityID: a.EntityID, Property: a.Property,
			ValueJSON: json.RawMessage(a.ValueJSON), Rank: a.Rank,
			OriginKey: a.OriginKey, Layer: a.Layer, Source: a.Source,
			SourceCommit: a.SourceCommit, TargetBuild: a.TargetBuild,
		})
	}
	return res
}

// Run executes the requested recipes against the Vault in PG. Without
// Apply it is read-only: it runs the exact pure recipes over Vault rows
// and returns summaries with Applied=false and writes nothing at all.
// With Apply, per recipe and inside one transaction, it replaces that
// recipe's Ledger rows for the snapshot (DELETE ... WHERE origin_key,
// snapshot_id, kind, property; FK cascades remove old references), then
// inserts fresh statement_assertions + assertion_references rows and one
// cookbook_runs row. It never touches public.statements, qualifiers,
// entities, or field_provenance_mat.
func Run(ctx context.Context, pool *pgxpool.Pool, opts RunOptions) ([]Result, error) {
	defs, err := resolveRecipes(opts.Recipes)
	if err != nil {
		return nil, err
	}
	codeSHA := opts.CodeSHA
	if codeSHA == "" {
		codeSHA = os.Getenv("NOTTHOTT_CODE_SHA")
	}
	if opts.Apply {
		if err := EnsureSchema(ctx, pool); err != nil {
			return nil, fmt.Errorf("ensure cookbook_runs schema: %w", err)
		}
	}
	results := make([]Result, 0, len(defs))
	for _, def := range defs {
		snap, err := latestSnapshot(ctx, pool, def.OriginKey)
		if err != nil {
			return nil, err
		}
		vaultRows, err := loadVaultRows(ctx, pool, snap, def.RecordKinds)
		if err != nil {
			return nil, err
		}
		assertions := SortAssertions(def.Run(vaultRows, snap))
		if !opts.Apply {
			results = append(results, toResult(def, snap, assertions, false))
			continue
		}
		if err := applyRecipe(ctx, pool, def, snap, assertions, codeSHA); err != nil {
			return nil, err
		}
		results = append(results, toResult(def, snap, assertions, true))
	}
	return results, nil
}

func applyRecipe(ctx context.Context, pool *pgxpool.Pool, def RecipeDef, snap SnapshotMeta, assertions []AssertionOut, codeSHA string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		DELETE FROM public.statement_assertions
		 WHERE origin_key = $1 AND snapshot_id = $2 AND kind = $3 AND property = $4`,
		def.OriginKey, snap.SnapshotID, def.Kind, def.Property); err != nil {
		return fmt.Errorf("delete prior %s assertions: %w", def.Key, err)
	}
	for _, a := range assertions {
		var assertionID int64
		err := tx.QueryRow(ctx, `
			INSERT INTO public.statement_assertions
				(kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, source_commit, target_build)
			VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8, $9, $10, $11)
			RETURNING assertion_id`,
			a.Kind, a.EntityID, a.Property, string(a.ValueJSON), a.Rank,
			a.OriginKey, snap.SnapshotID, a.Layer, nullIfEmpty(a.Source),
			nullIfEmpty(a.SourceCommit), nullIfEmpty(a.TargetBuild)).Scan(&assertionID)
		if err != nil {
			return fmt.Errorf("insert %s assertion %s/%s: %w", def.Key, a.Kind, a.EntityID, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.assertion_references
				(assertion_id, ref_hash, ref_url, ref_note, source_commit, target_build)
			VALUES ($1, $2, NULL, $3, $4, $5)`,
			assertionID, ValueHash(a.ValueJSON), a.RefNote,
			nullIfEmpty(a.SourceCommit), nullIfEmpty(a.TargetBuild)); err != nil {
			return fmt.Errorf("insert reference for assertion %d: %w", assertionID, err)
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO public.cookbook_runs
			(recipe_key, recipe_version, origin_key, snapshot_id, assertion_count, assertion_digest, code_sha, applied)
		VALUES ($1, $2, $3, $4, $5, $6, $7, true)`,
		def.Key, def.Version, def.OriginKey, snap.SnapshotID,
		int64(len(assertions)), AssertionDigest(assertions), codeSHA); err != nil {
		return fmt.Errorf("insert cookbook_runs row for %s: %w", def.Key, err)
	}
	return tx.Commit(ctx)
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
