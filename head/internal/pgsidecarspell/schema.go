package pgsidecarspell

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Origin and parser constants (full strings, never abbreviated).
const (
	OriginKey     = "client-db2-spell-tokens"
	OriginFamily  = "client-db2"
	ParserVersion = "pgsidecarspell-v1"
	ClientBuild   = "1.60.1.71619"

	// License/attribution mirror the existing client-db2-map source_registry
	// row conventions verbatim.
	LicenseSPDX     = "Blizzard client data (extracted DB2 rows; game names and text remain Blizzard Entertainment's and are not covered by upstream data licenses)"
	AttributionText = "In-house extracted client DB2 rows (SpellEffect, SpellMisc, SpellDuration, SpellXDescriptionVariables, SpellDescriptionVariables), pinned to client build 1.60.1.71619."
	RegistryName    = "Client DB2 spell token tables (SpellEffect, SpellMisc, SpellDuration, SpellXDescriptionVariables, SpellDescriptionVariables)"
	RegistryNotes   = "Client build 1.60.1.71619 DB2 spell token tables: SpellEffect, SpellMisc, SpellDuration, SpellXDescriptionVariables, SpellDescriptionVariables."
	TrustTier       = "client_verified"

	RecordKindSpellEffect                = "SpellEffect"
	RecordKindSpellMisc                  = "SpellMisc"
	RecordKindSpellDuration              = "SpellDuration"
	RecordKindSpellXDescriptionVariables = "SpellXDescriptionVariables"
	RecordKindSpellDescriptionVariables  = "SpellDescriptionVariables"
)

// TableNames returns the three sidecar table names in deterministic order.
func TableNames() []string {
	return []string{
		"pg_spell_effect_base",
		"pg_spell_duration_by_spell",
		"pg_spell_desc_vars_by_spell",
	}
}

// ExpectedCounts is the pinned expected sidecar row count per table.
var ExpectedCounts = map[string]int64{
	"pg_spell_effect_base":        44371,
	"pg_spell_duration_by_spell":  15620,
	"pg_spell_desc_vars_by_spell": 193,
}

// DDL creates the three Wave 3C spell-token sidecar tables and the run
// audit table. It is idempotent and touches no canonical tables. Every
// sidecar row carries origin_key and snapshot_id FK-linked to
// source_snapshots(snapshot_id) (BIGINT, matching the Vault PK type).
const DDL = `
CREATE TABLE IF NOT EXISTS public.pg_spell_effect_base (
  id BIGINT NOT NULL,
  spell_id BIGINT NOT NULL,
  effect_index BIGINT NOT NULL,
  base_points DOUBLE PRECISION NOT NULL,
  variance DOUBLE PRECISION NOT NULL,
  scaling_class BIGINT NOT NULL,
  effect_aura_period_ms BIGINT NOT NULL DEFAULT 0,
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  PRIMARY KEY (origin_key, id)
);
CREATE INDEX IF NOT EXISTS idx_pg_spell_effect_base_spell ON public.pg_spell_effect_base (origin_key, spell_id);
CREATE TABLE IF NOT EXISTS public.pg_spell_duration_by_spell (
  row_id BIGINT NOT NULL,
  spell_id BIGINT NOT NULL,
  duration BIGINT NOT NULL,
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  PRIMARY KEY (origin_key, row_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_spell_duration_by_spell_spell ON public.pg_spell_duration_by_spell (origin_key, spell_id);
CREATE TABLE IF NOT EXISTS public.pg_spell_desc_vars_by_spell (
  row_id BIGINT NOT NULL,
  spell_id BIGINT NOT NULL,
  variables TEXT NOT NULL,
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  PRIMARY KEY (origin_key, row_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_spell_desc_vars_by_spell_spell ON public.pg_spell_desc_vars_by_spell (origin_key, spell_id);
CREATE TABLE IF NOT EXISTS public.pg_spelltokens_runs (
  id BIGSERIAL PRIMARY KEY,
  origin_key TEXT NOT NULL,
  table_name TEXT NOT NULL,
  row_count BIGINT NOT NULL,
  content_digest TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_pg_spelltokens_runs_origin_table ON public.pg_spelltokens_runs (origin_key, table_name, id);
`

// EnsureSchema applies DDL idempotently (outside any projection transaction).
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, DDL)
	return err
}

// EnsureRegistry registers the spell-token origin if absent (idempotent).
func EnsureRegistry(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `
		INSERT INTO public.source_registry
			(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
		VALUES ($1, $2, $3, $4, $5, '', $6, $7)
		ON CONFLICT (origin_key) DO NOTHING`,
		OriginKey, OriginFamily, RegistryName, LicenseSPDX, AttributionText, TrustTier, RegistryNotes); err != nil {
		return fmt.Errorf("register origin %s: %w", OriginKey, err)
	}
	return nil
}
