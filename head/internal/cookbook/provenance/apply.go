package provenance

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DDL for the provenance sidecar tables. Idempotent; lives here (not in
// oracle2 migrations) because these tables are outside the canonical
// reprohash scope and are created by the provenance cookbook runner.
const provenanceSchemaDDL = `
CREATE TABLE IF NOT EXISTS public.source_license_evidence (
  origin_key       TEXT NOT NULL,
  artifact_kind    TEXT NOT NULL,
  artifact_label   TEXT NOT NULL,
  source_file_path TEXT NOT NULL DEFAULT '',
  artifact_sha256  TEXT NOT NULL,
  repo_url         TEXT NOT NULL DEFAULT '',
  git_commit       TEXT NOT NULL DEFAULT '',
  build_pin        TEXT NOT NULL DEFAULT '',
  excerpt          TEXT NOT NULL DEFAULT '',
  full_text        TEXT NOT NULL DEFAULT '',
  recorded_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (origin_key, artifact_label, artifact_sha256)
);
CREATE TABLE IF NOT EXISTS public.source_origin_components (
  parent_origin_key       TEXT NOT NULL,
  component_key           TEXT NOT NULL,
  component_name          TEXT NOT NULL,
  component_license       TEXT NOT NULL,
  license_terms_summary   TEXT NOT NULL,
  evidence_artifact_label TEXT NOT NULL,
  evidence_sha256         TEXT NOT NULL,
  PRIMARY KEY (parent_origin_key, component_key)
);
CREATE INDEX IF NOT EXISTS idx_source_origin_components_parent
  ON public.source_origin_components(parent_origin_key);
`

// EnsureProvenanceSchema creates the sidecar tables idempotently.
// origin_key in source_license_evidence intentionally has no FK to
// source_registry so evidence can reference component/snapshot origins.
func EnsureProvenanceSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, provenanceSchemaDDL); err != nil {
		return fmt.Errorf("ensure provenance schema: %w", err)
	}
	return nil
}

// ApplyResult reports what ApplyPlan did (or would do, when Applied=false).
type ApplyResult struct {
	Applied          bool   `json:"applied"`
	RegistryInserted int    `json:"registry_inserted"`
	RegistrySkipped  int    `json:"registry_skipped"`
	EvidenceRows     int    `json:"evidence_rows"`
	ComponentRows    int    `json:"component_rows"`
	ContentDigest    string `json:"content_digest"`
}

// ApplyPlan applies a plan in ONE transaction after ensuring the sidecar
// schema. With apply=false it writes nothing at all (not even DDL) and
// returns the planned counts. source_registry rows are only ever INSERTed
// with ON CONFLICT DO NOTHING — pre-existing rows are never updated or
// deleted. Sidecar rows use ON CONFLICT DO UPDATE excluding recorded_at,
// so a second apply is byte-identical to the first.
func ApplyPlan(ctx context.Context, pool *pgxpool.Pool, plan Plan, apply bool) (ApplyResult, error) {
	res := ApplyResult{
		EvidenceRows:  len(plan.Evidence),
		ComponentRows: len(plan.Components),
		ContentDigest: plan.ContentDigest,
	}
	if !apply {
		return res, nil
	}
	if err := EnsureProvenanceSchema(ctx, pool); err != nil {
		return res, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return res, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit

	for _, r := range plan.Registry {
		tag, err := tx.Exec(ctx, `
			INSERT INTO public.source_registry
			  (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (origin_key) DO NOTHING`,
			r.OriginKey, r.OriginFamily, r.Name, r.LicenseSPDX, r.AttributionText, r.RepoURL, r.TrustTier, r.Notes)
		if err != nil {
			return res, fmt.Errorf("insert source_registry %s: %w", r.OriginKey, err)
		}
		if tag.RowsAffected() == 1 {
			res.RegistryInserted++
		} else {
			res.RegistrySkipped++
		}
	}
	for _, e := range plan.Evidence {
		_, err := tx.Exec(ctx, `
			INSERT INTO public.source_license_evidence
			  (origin_key, artifact_kind, artifact_label, source_file_path, artifact_sha256, repo_url, git_commit, build_pin, excerpt, full_text)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT (origin_key, artifact_label, artifact_sha256) DO UPDATE SET
			  artifact_kind = EXCLUDED.artifact_kind,
			  source_file_path = EXCLUDED.source_file_path,
			  repo_url = EXCLUDED.repo_url,
			  git_commit = EXCLUDED.git_commit,
			  build_pin = EXCLUDED.build_pin,
			  excerpt = EXCLUDED.excerpt,
			  full_text = EXCLUDED.full_text`,
			e.OriginKey, e.ArtifactKind, e.ArtifactLabel, e.SourceFilePath, e.ArtifactSHA256,
			e.RepoURL, e.GitCommit, e.BuildPin, e.Excerpt, e.FullText)
		if err != nil {
			return res, fmt.Errorf("insert source_license_evidence %s/%s: %w", e.OriginKey, e.ArtifactLabel, err)
		}
	}
	for _, c := range plan.Components {
		_, err := tx.Exec(ctx, `
			INSERT INTO public.source_origin_components
			  (parent_origin_key, component_key, component_name, component_license, license_terms_summary, evidence_artifact_label, evidence_sha256)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (parent_origin_key, component_key) DO UPDATE SET
			  component_name = EXCLUDED.component_name,
			  component_license = EXCLUDED.component_license,
			  license_terms_summary = EXCLUDED.license_terms_summary,
			  evidence_artifact_label = EXCLUDED.evidence_artifact_label,
			  evidence_sha256 = EXCLUDED.evidence_sha256`,
			c.ParentOriginKey, c.ComponentKey, c.ComponentName, c.ComponentLicense, c.LicenseTermsSummary, c.EvidenceArtifactLabel, c.EvidenceSHA256)
		if err != nil {
			return res, fmt.Errorf("insert source_origin_components %s: %w", c.ComponentKey, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return res, fmt.Errorf("commit: %w", err)
	}
	res.Applied = true
	return res, nil
}
