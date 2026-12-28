-- Oracle v2 — Wikibase statement model, PostgreSQL dialect.
-- Owner rulings 2026-12-24: provenance lives in the database; conflicts are rank data;
-- one value per statement; the renderer renders rows, it never assembles provenance.
-- Reference ETL: held oracle v1.4 -> 348,239 statements + 5,560 conflict qualifiers (64,273 entities).
-- Spiked and measured against SQLite at full scale on 2026-12-24 (this DDL loaded in 3.1s).

DROP VIEW IF EXISTS v_field_provenance;
DROP TABLE IF EXISTS field_provenance_mat, entity_positions;
DROP TABLE IF EXISTS statements, qualifiers, references_, entities CASCADE;

CREATE TABLE entities (
  kind TEXT NOT NULL,            -- item | npc | object | quest | ...
  id   TEXT NOT NULL,
  PRIMARY KEY (kind, id)
);

CREATE TABLE statements (
  guid         TEXT PRIMARY KEY,           -- <kind>:<id>:<property>:<n|cN>
  kind         TEXT NOT NULL,
  entity_id    TEXT NOT NULL,
  property     TEXT NOT NULL,              -- field name: title, level, zone, ...
  value_json   JSONB NOT NULL,             -- canonical JSON, one value per statement
  rank         TEXT NOT NULL DEFAULT 'normal'
               CHECK (rank IN ('preferred','normal','deprecated')),
  layer        TEXT NOT NULL,              -- client | world:questie | world:polestar | ...
  source       TEXT,
  source_commit TEXT,
  target_build TEXT,                        -- mixed-build pinning per layer (GOAL constraint)
  retrieved_at TEXT DEFAULT NULL
);

CREATE TABLE qualifiers (
  guid       TEXT NOT NULL,
  qualifier  TEXT NOT NULL,
  value_json JSONB,
  PRIMARY KEY (guid, qualifier)
);

CREATE TABLE references_ (
  guid     TEXT NOT NULL,
  ref_url  TEXT,
  ref_note TEXT,
  PRIMARY KEY (guid, ref_url, ref_note)
);

CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX idx_stmt_ent ON statements(kind, entity_id, property);
CREATE INDEX idx_stmt_name_trgm ON statements USING gin ((value_json #>> '{}') gin_trgm_ops)
  WHERE property IN ('name', 'title');

-- Provenance: precomputed once per DB build after statements load (owner ruling
-- 2026-12-28 D1) and maintained by loader.go materialization after any layer upsert.
-- field_provenance_mat is populated from statements by the shared migration body
-- (migrations/001_field_provenance_mat.sql) after bulk load; schema.sql declares
-- the matching final DDL so standalone schema application and migrated DBs agree.
CREATE TABLE field_provenance_mat (
  kind            TEXT NOT NULL,
  entity_id       TEXT NOT NULL,
  property        TEXT NOT NULL,
  value_json      JSONB NOT NULL,
  rank            TEXT NOT NULL,
  layer           TEXT NOT NULL,
  source          TEXT,
  target_build    TEXT,
  statement_count BIGINT NOT NULL,
  all_statements  TEXT,
  CONSTRAINT field_provenance_mat_pkey PRIMARY KEY (kind, entity_id, property)
);
CREATE INDEX idx_field_provenance_mat_prop_kind ON public.field_provenance_mat (property, kind);

CREATE TABLE entity_positions (
  kind      TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  pos_idx   INTEGER NOT NULL,
  ui_map    BIGINT,
  x         DOUBLE PRECISION,
  y         DOUBLE PRECISION,
  pos_json  JSONB NOT NULL,
  CONSTRAINT entity_positions_pkey PRIMARY KEY (kind, entity_id, pos_idx)
);
CREATE INDEX idx_entity_positions_uimap_kind_ent ON public.entity_positions (ui_map, kind, entity_id);

-- Provenance view: one row per (entity, property) winning statement plus its
-- layer/source/build and the full conflict evidence string. Kept under its exact
-- historical name and column order/types, now backed by field_provenance_mat so
-- reads never re-run window functions over statements.
CREATE VIEW v_field_provenance AS
SELECT kind, entity_id, property, value_json, rank, layer, source, target_build, statement_count, all_statements
FROM public.field_provenance_mat;

-- Reproducibility gate: content-hash of the statements table after a cookbook rebuild.
-- Same sources + same importers + same loader => same hash. This replaces per-page byte pinning.
-- (Implementation: SELECT md5(string_agg(guid||value_json::text||layer||coalesce(source,''), '' ORDER BY guid)) FROM statements;
--  or a stable rowhash aggregate; see the cookbook.)
