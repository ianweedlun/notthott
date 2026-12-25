-- Oracle v2 — Wikibase statement model, PostgreSQL dialect.
-- Owner rulings 2026-12-24: provenance lives in the database; conflicts are rank data;
-- one value per statement; the renderer renders rows, it never assembles provenance.
-- Reference ETL: held oracle v1.4 -> 348,239 statements + 5,560 conflict qualifiers (64,273 entities).
-- Spiked and measured against SQLite at full scale on 2026-12-24 (this DDL loaded in 3.1s).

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

-- Provenance view: one row per (entity, property): the top-ranked statement plus its
-- layer/source/build and the full conflict evidence string. The drawer is a rendering
-- of this row. Window-function form (S2 rewrite): identical output columns and rows to
-- the correlated form, without the O(N^2) full-scan penalty.
CREATE VIEW v_field_provenance AS
SELECT kind, entity_id, property, value_json, rank, layer, source, target_build, statement_count, all_statements
FROM (
  SELECT s.kind, s.entity_id, s.property, s.value_json, s.rank, s.layer, s.source, s.target_build,
         count(*) OVER (PARTITION BY s.kind, s.entity_id, s.property) AS statement_count,
         string_agg(s.rank || ':' || s.layer || '=' || s.value_json::text, ' | ')
           OVER (PARTITION BY s.kind, s.entity_id, s.property) AS all_statements,
         row_number() OVER (PARTITION BY s.kind, s.entity_id, s.property ORDER BY s.rank DESC, s.guid ASC) AS rn
  FROM statements s
) r
WHERE rn = 1;

-- Reproducibility gate: content-hash of the statements table after a cookbook rebuild.
-- Same sources + same importers + same loader => same hash. This replaces per-page byte pinning.
-- (Implementation: SELECT md5(string_agg(guid||value_json::text||layer||coalesce(source,''), '' ORDER BY guid)) FROM statements;
--  or a stable rowhash aggregate; see the cookbook.)
