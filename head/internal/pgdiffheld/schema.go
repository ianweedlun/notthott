package pgdiffheld

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DDL creates the eleven Wave 3A sidecar tables and the run audit table.
// It is idempotent and touches no canonical tables. Every sidecar row carries
// origin_key and snapshot_id FK-linked to source_snapshots(snapshot_id).
// Column order on each table is origin_key, snapshot_id, then spec columns
// (see Specs for the exact ordered column lists).
const DDL = `
CREATE TABLE IF NOT EXISTS public.pg_diff_entity (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  kind TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  verdict TEXT NOT NULL,
  changed_fields_json TEXT NOT NULL,
  live_hash TEXT,
  era_hash TEXT,
  PRIMARY KEY (snapshot_id, kind, entity_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_diff_entity_kind_ent ON public.pg_diff_entity (origin_key, kind, entity_id);
CREATE INDEX IF NOT EXISTS idx_pg_diff_entity_kind_verdict ON public.pg_diff_entity (origin_key, kind, verdict);
CREATE TABLE IF NOT EXISTS public.pg_diff_meta (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  meta_key TEXT NOT NULL,
  meta_value TEXT NOT NULL,
  PRIMARY KEY (origin_key, meta_key)
);
CREATE TABLE IF NOT EXISTS public.pg_diff_kind_summary (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  kind TEXT NOT NULL,
  verdict TEXT NOT NULL,
  count BIGINT NOT NULL,
  PRIMARY KEY (origin_key, kind, verdict)
);
CREATE TABLE IF NOT EXISTS public.pg_diff_field_status (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  kind TEXT NOT NULL,
  field TEXT NOT NULL,
  status TEXT NOT NULL,
  count BIGINT NOT NULL,
  PRIMARY KEY (origin_key, kind, field, status)
);
CREATE TABLE IF NOT EXISTS public.pg_diff_table (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  table_name TEXT NOT NULL,
  status TEXT NOT NULL,
  live_rows BIGINT,
  era_rows BIGINT,
  both_rows BIGINT,
  only_live BIGINT,
  only_era BIGINT,
  changed BIGINT,
  id_column_live TEXT,
  id_column_era TEXT,
  only_live_columns BIGINT NOT NULL,
  only_era_columns BIGINT NOT NULL,
  live_column_names_json TEXT NOT NULL,
  era_column_names_json TEXT NOT NULL,
  duplicate_ids_live BIGINT NOT NULL,
  duplicate_ids_era BIGINT NOT NULL,
  PRIMARY KEY (origin_key, table_name)
);
CREATE TABLE IF NOT EXISTS public.pg_held_oracle_trainers (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  npc_id BIGINT NOT NULL,
  name_oracle TEXT,
  eg_present BIGINT NOT NULL,
  trainer_type BIGINT,
  tradeskill BIGINT,
  services_count BIGINT,
  sources_players BIGINT,
  last_seen TEXT,
  positions_json TEXT,
  cjber_class TEXT,
  cjber_trainer_index BIGINT,
  cjber_sets_json TEXT,
  rules_version TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, npc_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_held_trainers_npc ON public.pg_held_oracle_trainers (origin_key, npc_id);
CREATE TABLE IF NOT EXISTS public.pg_held_oracle_trainer_services (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  npc_id BIGINT NOT NULL,
  spell_id BIGINT NOT NULL,
  rank_text TEXT,
  level BIGINT NOT NULL,
  skill TEXT,
  skill_rank BIGINT NOT NULL,
  costs_json TEXT,
  entry_sources BIGINT NOT NULL,
  rules_version TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, npc_id, spell_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_held_services_npc ON public.pg_held_oracle_trainer_services (origin_key, npc_id);
CREATE INDEX IF NOT EXISTS idx_pg_held_services_spell ON public.pg_held_oracle_trainer_services (origin_key, spell_id);
CREATE TABLE IF NOT EXISTS public.pg_held_oracle_trainer_annotations (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  kind TEXT NOT NULL,
  key_a TEXT NOT NULL,
  key_b BIGINT NOT NULL,
  key_c BIGINT NOT NULL,
  payload_json TEXT NOT NULL,
  derivation TEXT NOT NULL,
  confidence TEXT NOT NULL,
  label TEXT NOT NULL,
  attribution TEXT NOT NULL,
  source_commit TEXT NOT NULL,
  source_build TEXT NOT NULL,
  retrieved_at TEXT NOT NULL,
  rules_version TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, kind, key_a, key_b, key_c)
);
CREATE INDEX IF NOT EXISTS idx_pg_held_annotations_kind ON public.pg_held_oracle_trainer_annotations (origin_key, kind);
CREATE INDEX IF NOT EXISTS idx_pg_held_annotations_keya ON public.pg_held_oracle_trainer_annotations (origin_key, key_a);
CREATE TABLE IF NOT EXISTS public.pg_held_oracle_zone_levels (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  area_id BIGINT NOT NULL,
  ui_map_id BIGINT,
  min_level BIGINT NOT NULL,
  max_level BIGINT NOT NULL,
  method TEXT NOT NULL,
  derivation TEXT NOT NULL,
  label TEXT NOT NULL,
  attribution TEXT NOT NULL,
  tier TEXT NOT NULL,
  formula TEXT NOT NULL,
  sample_n BIGINT NOT NULL,
  inputs_json TEXT NOT NULL,
  source_commit TEXT,
  source_build TEXT,
  retrieved_at TEXT NOT NULL,
  rules_version TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, area_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_held_zone_levels_area ON public.pg_held_oracle_zone_levels (origin_key, area_id);
CREATE INDEX IF NOT EXISTS idx_pg_held_zone_levels_uimap ON public.pg_held_oracle_zone_levels (origin_key, ui_map_id);
CREATE TABLE IF NOT EXISTS public.pg_held_oracle_npcs (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  id BIGINT NOT NULL,
  name TEXT,
  name_src TEXT,
  level_min BIGINT,
  level_max BIGINT,
  level_src TEXT,
  zone BIGINT,
  zone_src TEXT,
  subname TEXT,
  subname_src TEXT,
  spawns TEXT,
  spawn_count BIGINT NOT NULL,
  spawn_src TEXT,
  rare_status TEXT NOT NULL,
  rare_src TEXT NOT NULL,
  rare_build TEXT NOT NULL,
  present_in TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, id)
);
CREATE INDEX IF NOT EXISTS idx_pg_held_npcs_id ON public.pg_held_oracle_npcs (origin_key, id);
CREATE TABLE IF NOT EXISTS public.pg_held_oracle_meta (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  meta_key TEXT NOT NULL,
  meta_value TEXT,
  PRIMARY KEY (origin_key, meta_key)
);
CREATE TABLE IF NOT EXISTS public.pg_diffheld_runs (
  id BIGSERIAL PRIMARY KEY,
  origin_key TEXT NOT NULL,
  table_name TEXT NOT NULL,
  row_count BIGINT NOT NULL,
  content_digest TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_pg_diffheld_runs_origin_table ON public.pg_diffheld_runs (origin_key, table_name, id);
`

// EnsureSchema applies DDL idempotently (outside any projection transaction).
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, DDL)
	return err
}

// License strings. The diff artifact is a client-DB2 derived artifact, so its
// license_spdx matches the existing client-db2-map convention verbatim.
const (
	diffLicense     = "Blizzard client data (extracted DB2 rows; game names and text remain Blizzard Entertainment's and are not covered by upstream data licenses)"
	diffAttribution = "In-house diff of pinned client DB2 extractions (forever 1.60.1.71619 vs era 1.15.9.71313)."
	heldLicense     = "AGPL-3.0-only"
	heldAttribution = "In-house held oracle v1.4 (2026-12-23) pinned artifact; per-row attribution preserved in Vault payloads."
)

// EnsureRegistry registers the two Wave 3A origins (idempotent).
func EnsureRegistry(ctx context.Context, pool *pgxpool.Pool) error {
	rows := []struct {
		originKey, family, name, license, attribution, trust string
	}{
		{OriginDiffArtifact, FamilyDiffArtifact, "Client DB2 artifact diff (forever vs era)", diffLicense, diffAttribution, "client_verified"},
		{OriginHeldOracle, FamilyHeldOracle, "Held trainer oracle v1.4 (2026-12-23)", heldLicense, heldAttribution, "community_designed"},
	}
	for _, r := range rows {
		if _, err := pool.Exec(ctx, `
			INSERT INTO public.source_registry
				(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
			VALUES ($1, $2, $3, $4, $5, '', $6, '')
			ON CONFLICT (origin_key) DO NOTHING`,
			r.originKey, r.family, r.name, r.license, r.attribution, r.trust); err != nil {
			return fmt.Errorf("register origin %s: %w", r.originKey, err)
		}
	}
	return nil
}
