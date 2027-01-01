package pgcanonpromote

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ScopedRecipe is one registered scoped (layer, kind, property) promotion.
type ScopedRecipe struct {
	ScopeID       string
	Layer         string
	Kind          string
	Property      string
	OriginKey     string
	Source        string
	EmitReference bool
	Select        string
}

func scopedSelect(property, source string) string {
	return `SELECT
  ('spell:' || sa.entity_id || ':` + property + `:1') AS guid,
  'spell'::text AS kind,
  sa.entity_id,
  '` + property + `'::text AS property,
  sa.value_json,
  'normal'::text AS rank,
  'client'::text AS layer,
  '` + source + `'::text AS source,
  NULL::text AS source_commit,
  '1.60.1.71619'::text AS target_build,
  NULL::text AS retrieved_at
FROM public.statement_assertions sa
WHERE sa.origin_key = 'client-db2-spell-base'
  AND sa.layer = 'client' AND sa.kind = 'spell' AND sa.property = '` + property + `'
  AND sa.snapshot_id = (SELECT s.snapshot_id FROM public.source_snapshots s WHERE s.origin_key = 'client-db2-spell-base' ORDER BY s.snapshot_id DESC LIMIT 1)
  AND EXISTS (SELECT 1 FROM public.entities e WHERE e.kind = 'spell' AND e.id = sa.entity_id)`
}

var scopedRecipesByID = func() map[string]ScopedRecipe {
	defs := []struct {
		property, source string
	}{
		{"aura_description", "client:Spell.AuraDescription_lang"},
		{"cast_time_ms", "client:SpellCastTimes.Base"},
		{"cooldown_ms", "client:SpellCooldowns.RecoveryTime"},
		{"description", "client:Spell.Description_lang"},
		{"duration_ms", "client:SpellDuration.Duration"},
		{"gcd_ms", "client:SpellCooldowns.StartRecoveryTime"},
		{"icon_id", "client:SpellMisc.SpellIconFileDataID"},
		{"name", "client:SpellName.Name_lang"},
		{"range_max_yards", "client:SpellRange.RangeMax_0"},
		{"range_min_yards", "client:SpellRange.RangeMin_0"},
		{"subtext", "client:Spell.NameSubtext_lang"},
	}
	m := make(map[string]ScopedRecipe, len(defs))
	for _, d := range defs {
		id := "client:spell:" + d.property
		m[id] = ScopedRecipe{
			ScopeID:       id,
			Layer:         "client",
			Kind:          "spell",
			Property:      d.property,
			OriginKey:     "client-db2-spell-base",
			Source:        d.source,
			EmitReference: false,
			Select:        scopedSelect(d.property, d.source),
		}
	}
	return m
}()

// ScopedRecipes returns all registered scoped recipes sorted by scope ID.
func ScopedRecipes() []ScopedRecipe {
	out := make([]ScopedRecipe, 0, len(scopedRecipesByID))
	for _, id := range RegisteredScopes() {
		out = append(out, scopedRecipesByID[id])
	}
	return out
}

// RegisteredScopes returns the exact sorted registered scope IDs.
func RegisteredScopes() []string {
	out := make([]string, 0, len(scopedRecipesByID))
	for k := range scopedRecipesByID {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ScopedRecipeFor returns a recipe by scope ID.
func ScopedRecipeFor(scopeID string) (ScopedRecipe, bool) {
	r, ok := scopedRecipesByID[scopeID]
	return r, ok
}

// ParseScopes parses and validates a comma-separated scope list.
func ParseScopes(s string) ([]string, error) {
	if strings.TrimSpace(s) == "" {
		return nil, fmt.Errorf("--scopes must not be empty")
	}
	parts := strings.Split(s, ",")
	seen := map[string]bool{}
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return nil, fmt.Errorf("--scopes contains an empty element")
		}
		if _, ok := scopedRecipesByID[p]; !ok {
			return nil, fmt.Errorf("unregistered scope %q (valid: %s)", p, strings.Join(RegisteredScopes(), ","))
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

// ValidateScopes validates an already-split scope list.
func ValidateScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return nil, fmt.Errorf("--scopes must not be empty")
	}
	seen := map[string]bool{}
	var out []string
	for _, p := range scopes {
		p = strings.TrimSpace(p)
		if p == "" {
			return nil, fmt.Errorf("--scopes contains an empty element")
		}
		if _, ok := scopedRecipesByID[p]; !ok {
			return nil, fmt.Errorf("unregistered scope %q (valid: %s)", p, strings.Join(RegisteredScopes(), ","))
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

func scopedUnionSQL(scopes []string) string {
	parts := make([]string, 0, len(scopes))
	for _, id := range scopes {
		parts = append(parts, "("+scopedRecipesByID[id].Select+")")
	}
	return strings.Join(parts, "\nUNION ALL\n")
}

func scopeArrays(scopes []string) (layers, kinds, props []string) {
	for _, id := range scopes {
		r := scopedRecipesByID[id]
		layers = append(layers, r.Layer)
		kinds = append(kinds, r.Kind)
		props = append(props, r.Property)
	}
	return layers, kinds, props
}

func zeroScopeCounts(scopes []string) map[string]int64 {
	m := make(map[string]int64, len(scopes))
	for _, s := range scopes {
		m[s] = 0
	}
	return m
}

// ScopedDryRunResult is the scoped dry-run comparison output.
type ScopedDryRunResult struct {
	Apply                   bool             `json:"apply"`
	Scopes                  []string         `json:"scopes"`
	ProjectedCounts         map[string]int64 `json:"projected_counts"`
	CurrentCounts           map[string]int64 `json:"current_counts"`
	MissingGuids            int64            `json:"missing_guids"`
	ExtraGuids              int64            `json:"extra_guids"`
	ChangedRows             int64            `json:"changed_rows"`
	MatchesCurrentCanonical bool             `json:"matches_current_canonical"`
}

// ScopedDryRun computes projected vs current using only SELECTs.
func ScopedDryRun(ctx context.Context, q Querier, scopes []string) (ScopedDryRunResult, error) {
	var res ScopedDryRunResult
	validated, err := ValidateScopes(scopes)
	if err != nil {
		return res, err
	}
	scopes = validated
	res.Scopes = scopes
	res.ProjectedCounts = zeroScopeCounts(scopes)
	res.CurrentCounts = zeroScopeCounts(scopes)
	unionSQL := scopedUnionSQL(scopes)
	layersArr, kindsArr, propsArr := scopeArrays(scopes)

	rows, err := q.Query(ctx, `SELECT layer || ':' || kind || ':' || property, count(*) FROM (`+unionSQL+`) p GROUP BY layer, kind, property`)
	if err != nil {
		return res, fmt.Errorf("projected counts: %w", err)
	}
	for rows.Next() {
		var id string
		var n int64
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return res, err
		}
		res.ProjectedCounts[id] = n
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, err
	}
	rows.Close()

	rows, err = q.Query(ctx, `SELECT s.layer || ':' || s.kind || ':' || s.property, count(*) FROM public.statements s JOIN (SELECT * FROM unnest($1::text[], $2::text[], $3::text[]) AS u(layer, kind, property)) sc ON s.layer = sc.layer AND s.kind = sc.kind AND s.property = sc.property GROUP BY s.layer, s.kind, s.property`, layersArr, kindsArr, propsArr)
	if err != nil {
		return res, fmt.Errorf("current counts: %w", err)
	}
	for rows.Next() {
		var id string
		var n int64
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return res, err
		}
		res.CurrentCounts[id] = n
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, err
	}
	rows.Close()

	compareSQL := `WITH projected AS (
` + unionSQL + `
), current_rows AS (
  SELECT s.guid, s.kind, s.entity_id, s.property, s.value_json, s.rank, s.layer, s.source, s.source_commit, s.target_build, s.retrieved_at
  FROM public.statements s
  JOIN (SELECT * FROM unnest($1::text[], $2::text[], $3::text[]) AS u(layer, kind, property)) sc
    ON s.layer = sc.layer AND s.kind = sc.kind AND s.property = sc.property
)
SELECT
  count(*) FILTER (WHERE c.guid IS NULL),
  count(*) FILTER (WHERE p.guid IS NULL),
  count(*) FILTER (WHERE p.guid IS NOT NULL AND c.guid IS NOT NULL AND (
     p.kind IS DISTINCT FROM c.kind
     OR p.entity_id IS DISTINCT FROM c.entity_id
     OR p.property IS DISTINCT FROM c.property
     OR p.value_json::text IS DISTINCT FROM c.value_json::text
     OR p.rank IS DISTINCT FROM c.rank
     OR p.layer IS DISTINCT FROM c.layer
     OR COALESCE(p.source,'') IS DISTINCT FROM COALESCE(c.source,'')
     OR COALESCE(p.source_commit,'') IS DISTINCT FROM COALESCE(c.source_commit,'')
     OR COALESCE(p.target_build,'') IS DISTINCT FROM COALESCE(c.target_build,'')
     OR COALESCE(p.retrieved_at,'') IS DISTINCT FROM COALESCE(c.retrieved_at,'')))
FROM projected p
FULL OUTER JOIN current_rows c ON p.guid = c.guid`
	var missing, extra, changed int64
	if err := q.QueryRow(ctx, compareSQL, layersArr, kindsArr, propsArr).Scan(&missing, &extra, &changed); err != nil {
		return res, fmt.Errorf("compare projected vs current: %w", err)
	}
	res.MissingGuids = missing
	res.ExtraGuids = extra
	res.ChangedRows = changed
	res.MatchesCurrentCanonical = missing == 0 && extra == 0 && changed == 0
	return res, nil
}

// ScopedApplyOptions controls a scoped apply run.
type ScopedApplyOptions struct {
	Scopes                   []string
	CodeSHA                  string
	ExpectReprohash          string
	ExpectReprohashUnchanged bool
}

// ScopedApplyResult is the scoped apply output.
type ScopedApplyResult struct {
	Apply                  bool             `json:"apply"`
	Scopes                 []string         `json:"scopes"`
	ProjectedCounts        map[string]int64 `json:"projected_counts"`
	StatementCount         int64            `json:"statement_count"`
	ReferencesCount        int64            `json:"references_count"`
	ReferencesDeleted      int64            `json:"references_deleted"`
	EntitiesBefore         int64            `json:"entities_before"`
	EntitiesAfter          int64            `json:"entities_after"`
	ReprohashBefore        string           `json:"reprohash_before"`
	ReprohashAfter         string           `json:"reprohash_after"`
	ReprohashUnchanged     bool             `json:"reprohash_unchanged"`
	FieldProvenanceMatRows int64            `json:"field_provenance_mat_rows"`
}

// ScopedApply rebuilds selected scoped canonical rows in one transaction.
func ScopedApply(ctx context.Context, pool *pgxpool.Pool, opts ScopedApplyOptions) (ScopedApplyResult, error) {
	var res ScopedApplyResult
	scopes, err := ValidateScopes(opts.Scopes)
	if err != nil {
		return res, err
	}
	res.Scopes = scopes
	res.Apply = true
	res.ProjectedCounts = zeroScopeCounts(scopes)
	layersArr, kindsArr, propsArr := scopeArrays(scopes)
	unionSQL := scopedUnionSQL(scopes)

	tx, err := pool.Begin(ctx)
	if err != nil {
		return res, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SET LOCAL work_mem = '256MB'`); err != nil {
		return res, fmt.Errorf("set local work_mem: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(72780401)`); err != nil {
		return res, fmt.Errorf("advisory lock: %w", err)
	}
	reproBefore, err := ComputeReproHashTx(ctx, tx)
	if err != nil {
		return res, err
	}
	res.ReprohashBefore = reproBefore

	var entitiesBefore, qualifiersBefore, refsBefore int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.entities`).Scan(&entitiesBefore); err != nil {
		return res, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.qualifiers`).Scan(&qualifiersBefore); err != nil {
		return res, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.references_`).Scan(&refsBefore); err != nil {
		return res, err
	}
	res.EntitiesBefore = entitiesBefore

	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE IF NOT EXISTS pg_promote_scopes (layer text, kind text, property text, PRIMARY KEY (layer, kind, property)) ON COMMIT DROP`); err != nil {
		return res, fmt.Errorf("create temp scopes: %w", err)
	}
	if _, err := tx.Exec(ctx, `TRUNCATE pg_promote_scopes`); err != nil {
		return res, fmt.Errorf("clear temp scopes: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO pg_promote_scopes (layer, kind, property) SELECT * FROM unnest($1::text[], $2::text[], $3::text[])`, layersArr, kindsArr, propsArr); err != nil {
		return res, fmt.Errorf("populate temp scopes: %w", err)
	}
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE IF NOT EXISTS pg_scoped_old_guids (guid text PRIMARY KEY) ON COMMIT DROP`); err != nil {
		return res, fmt.Errorf("create temp old guids: %w", err)
	}
	if _, err := tx.Exec(ctx, `TRUNCATE pg_scoped_old_guids`); err != nil {
		return res, fmt.Errorf("clear temp old guids: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO pg_scoped_old_guids SELECT s.guid FROM public.statements s JOIN pg_promote_scopes sc USING (layer, kind, property)`); err != nil {
		return res, fmt.Errorf("record old guids: %w", err)
	}

	var qualOrphans int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.qualifiers q WHERE q.guid IN (SELECT guid FROM pg_scoped_old_guids)`).Scan(&qualOrphans); err != nil {
		return res, err
	}
	if qualOrphans != 0 {
		return res, fmt.Errorf("qualifier-orphan guard: %d qualifiers attached to scoped guids", qualOrphans)
	}

	rows, err := tx.Query(ctx, `SELECT layer || ':' || kind || ':' || property, count(*) FROM (`+unionSQL+`) p GROUP BY layer, kind, property`)
	if err != nil {
		return res, fmt.Errorf("projected counts: %w", err)
	}
	for rows.Next() {
		var id string
		var n int64
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return res, err
		}
		res.ProjectedCounts[id] = n
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, err
	}
	rows.Close()
	var totalProjected int64
	for _, n := range res.ProjectedCounts {
		totalProjected += n
	}

	var dupGuids int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT guid FROM (`+unionSQL+`) GROUP BY guid HAVING count(*) > 1) d`).Scan(&dupGuids); err != nil {
		return res, fmt.Errorf("duplicate projected guid check: %w", err)
	}
	if dupGuids != 0 {
		return res, fmt.Errorf("duplicate projected guids: %d", dupGuids)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM public.statements s USING pg_promote_scopes sc WHERE s.layer = sc.layer AND s.kind = sc.kind AND s.property = sc.property`); err != nil {
		return res, fmt.Errorf("delete selected statements: %w", err)
	}
	insertSQL := `INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer, source, source_commit, target_build, retrieved_at) ` + unionSQL
	tag, err := tx.Exec(ctx, insertSQL)
	if err != nil {
		return res, fmt.Errorf("insert projected statements: %w", err)
	}
	if tag.RowsAffected() != totalProjected {
		return res, fmt.Errorf("inserted statements %d != projected total %d", tag.RowsAffected(), totalProjected)
	}
	res.StatementCount = tag.RowsAffected()

	inserted := zeroScopeCounts(scopes)
	rows, err = tx.Query(ctx, `SELECT s.layer || ':' || s.kind || ':' || s.property, count(*) FROM public.statements s JOIN pg_promote_scopes sc USING (layer, kind, property) GROUP BY s.layer, s.kind, s.property`)
	if err != nil {
		return res, fmt.Errorf("inserted counts: %w", err)
	}
	for rows.Next() {
		var id string
		var n int64
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return res, err
		}
		inserted[id] = n
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, err
	}
	rows.Close()
	for _, id := range scopes {
		if inserted[id] != res.ProjectedCounts[id] {
			return res, fmt.Errorf("scope %s inserted %d != projected %d", id, inserted[id], res.ProjectedCounts[id])
		}
	}

	var containmentBad int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statements s JOIN pg_promote_scopes sc USING (layer, kind, property) WHERE NOT EXISTS (SELECT 1 FROM public.entities e WHERE e.kind = s.kind AND e.id = s.entity_id)`).Scan(&containmentBad); err != nil {
		return res, err
	}
	if containmentBad != 0 {
		return res, fmt.Errorf("entity containment violations: %d", containmentBad)
	}
	var entitiesMid, qualifiersMid int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.entities`).Scan(&entitiesMid); err != nil {
		return res, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.qualifiers`).Scan(&qualifiersMid); err != nil {
		return res, err
	}
	if entitiesMid != entitiesBefore {
		return res, fmt.Errorf("entities count changed during promote: before %d mid %d", entitiesBefore, entitiesMid)
	}
	if qualifiersMid != qualifiersBefore {
		return res, fmt.Errorf("qualifiers count changed during promote: before %d mid %d", qualifiersBefore, qualifiersMid)
	}

	dtag, err := tx.Exec(ctx, `DELETE FROM public.references_ WHERE guid IN (SELECT guid FROM pg_scoped_old_guids) OR guid IN (SELECT s.guid FROM public.statements s JOIN pg_promote_scopes sc USING (layer, kind, property))`)
	if err != nil {
		return res, fmt.Errorf("delete scoped references: %w", err)
	}
	res.ReferencesDeleted = dtag.RowsAffected()
	var refsInserted int64
	allNoRefs := true
	for _, id := range scopes {
		r := scopedRecipesByID[id]
		if r.EmitReference {
			allNoRefs = false
			rtag, err := tx.Exec(ctx, `INSERT INTO public.references_ (guid, ref_url, ref_note) SELECT guid, '', '' FROM (`+r.Select+`) p`)
			if err != nil {
				return res, fmt.Errorf("insert references for %s: %w", id, err)
			}
			refsInserted += rtag.RowsAffected()
		}
	}
	res.ReferencesCount = refsInserted
	if allNoRefs {
		var refsAfter int64
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.references_`).Scan(&refsAfter); err != nil {
			return res, err
		}
		if refsAfter != refsBefore {
			return res, fmt.Errorf("references_ count changed: before %d after %d", refsBefore, refsAfter)
		}
	}

	if _, err := tx.Exec(ctx, materializeSQL); err != nil {
		return res, fmt.Errorf("materialize field provenance: %w", err)
	}
	var matRows int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.field_provenance_mat`).Scan(&matRows); err != nil {
		return res, err
	}
	if matRows <= 0 {
		return res, fmt.Errorf("field_provenance_mat is empty after materialize")
	}
	res.FieldProvenanceMatRows = matRows
	var viewMissing bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass('public.v_field_provenance') IS NULL`).Scan(&viewMissing); err != nil {
		return res, err
	}
	if viewMissing {
		return res, fmt.Errorf("v_field_provenance missing after materialize")
	}

	reproAfter, err := ComputeReproHashTx(ctx, tx)
	if err != nil {
		return res, err
	}
	res.ReprohashAfter = reproAfter
	res.ReprohashUnchanged = reproAfter == reproBefore

	var entitiesAfter, qualifiersAfter int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.entities`).Scan(&entitiesAfter); err != nil {
		return res, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.qualifiers`).Scan(&qualifiersAfter); err != nil {
		return res, err
	}
	res.EntitiesAfter = entitiesAfter
	if entitiesAfter != entitiesBefore {
		return res, fmt.Errorf("entities count changed: before %d after %d", entitiesBefore, entitiesAfter)
	}
	if qualifiersAfter != qualifiersBefore {
		return res, fmt.Errorf("qualifiers count changed: before %d after %d", qualifiersBefore, qualifiersAfter)
	}
	if opts.ExpectReprohash != "" && !strings.EqualFold(opts.ExpectReprohash, reproAfter) {
		return res, fmt.Errorf("reprohash mismatch: got %s want %s", reproAfter, strings.ToLower(opts.ExpectReprohash))
	}
	if opts.ExpectReprohashUnchanged && reproAfter != reproBefore {
		return res, fmt.Errorf("reprohash changed: before %s after %s", reproBefore, reproAfter)
	}

	if err := EnsureSchema(ctx, tx); err != nil {
		return res, err
	}
	countsJSON, err := json.Marshal(res.ProjectedCounts)
	if err != nil {
		return res, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO public.pg_canon_promote_runs (code_sha, layers, projected_counts, statement_count, references_count, reprohash_before, reprohash_after, reprohash_unchanged) VALUES ($1,$2,$3::jsonb,$4,$5,$6,$7,$8)`,
		opts.CodeSHA, scopes, string(countsJSON), res.StatementCount, res.ReferencesCount, reproBefore, reproAfter, res.ReprohashUnchanged); err != nil {
		return res, fmt.Errorf("insert audit run: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return res, fmt.Errorf("commit: %w", err)
	}
	return res, nil
}
