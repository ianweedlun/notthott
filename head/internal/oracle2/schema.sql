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

CREATE INDEX idx_stmt_ent ON statements(kind, entity_id, property);

-- Provenance view: one row per (entity, property): the top-ranked statement plus its
-- layer/source/build and the full conflict evidence string. The drawer is a rendering
-- of this row. NOTE (spike receipt): this correlated form is naive — 2.4s full-scan on
-- PG at 348K rows. The production form uses window functions (row_number over
-- (partition by kind, entity_id, property order by rank desc, guid)) — design fix,
-- applies to both engines.
CREATE VIEW v_field_provenance AS
SELECT s.kind, s.entity_id, s.property, s.value_json, s.rank, s.layer, s.source, s.target_build,
       (SELECT count(*) FROM statements c
         WHERE c.kind=s.kind AND c.entity_id=s.entity_id AND c.property=s.property) AS statement_count,
       (SELECT string_agg(c2.rank || ':' || c2.layer || '=' || c2.value_json::text, ' | ')
          FROM statements c2
         WHERE c2.kind=s.kind AND c2.entity_id=s.entity_id AND c2.property=s.property) AS all_statements
FROM statements s
WHERE s.rank = (SELECT max(c3.rank) FROM statements c3
                 WHERE c3.kind=s.kind AND c3.entity_id=s.entity_id AND c3.property=s.property)
  AND NOT EXISTS (SELECT 1 FROM statements b
                   WHERE b.kind=s.kind AND b.entity_id=s.entity_id AND b.property=s.property
                     AND b.rank=s.rank AND b.guid < s.guid);

-- Reproducibility gate: content-hash of the statements table after a cookbook rebuild.
-- Same sources + same importers + same loader => same hash. This replaces per-page byte pinning.
-- (Implementation: SELECT md5(string_agg(guid||value_json::text||layer||coalesce(source,''), '' ORDER BY guid)) FROM statements;
--  or a stable rowhash aggregate; see the cookbook.)
