-- Oracle v2 source-vault & Wikidata assertion-ledger migration (owner ruling 2026-12-31).
-- Idempotent, additive-only DDL: never drops or alters public.statements, public.entities,
-- public.qualifiers, or public.references_. Safe to apply inside a single transaction.

CREATE TABLE IF NOT EXISTS public.source_registry (
  origin_key      TEXT PRIMARY KEY,
  origin_family   TEXT NOT NULL,
  name            TEXT NOT NULL,
  license_spdx    TEXT NOT NULL,
  attribution_text TEXT NOT NULL,
  repo_url        TEXT NOT NULL,
  trust_tier      TEXT NOT NULL CHECK (trust_tier IN ('client_verified','community_measured','community_designed','third_party')),
  notes           TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_source_registry_family ON public.source_registry(origin_family);

CREATE TABLE IF NOT EXISTS public.source_snapshots (
  snapshot_id    BIGSERIAL PRIMARY KEY,
  origin_key     TEXT NOT NULL REFERENCES public.source_registry(origin_key),
  source_commit  TEXT NOT NULL DEFAULT '',
  client_build   TEXT NOT NULL DEFAULT '1.60.1.71619',
  file_path      TEXT NOT NULL,
  file_sha256    TEXT NOT NULL,
  parser_version TEXT NOT NULL DEFAULT 'v1',
  row_count      BIGINT NOT NULL DEFAULT 0,
  loaded_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT source_snapshots_uniq UNIQUE (origin_key, file_path, file_sha256)
);
CREATE INDEX IF NOT EXISTS idx_source_snapshots_origin ON public.source_snapshots(origin_key);

CREATE TABLE IF NOT EXISTS public.source_records (
  snapshot_id  BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  record_kind  TEXT NOT NULL,
  record_key   TEXT NOT NULL,
  payload      JSONB NOT NULL,
  sha256       TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, record_kind, record_key)
);
CREATE INDEX IF NOT EXISTS idx_source_records_kind_key ON public.source_records(record_kind, record_key);

CREATE TABLE IF NOT EXISTS public.statement_assertions (
  assertion_id BIGSERIAL PRIMARY KEY,
  kind         TEXT NOT NULL,
  entity_id    TEXT NOT NULL,
  property     TEXT NOT NULL,
  value_json   JSONB NOT NULL,
  value_hash   TEXT GENERATED ALWAYS AS (md5(value_json::text)) STORED,
  rank         TEXT NOT NULL DEFAULT 'normal' CHECK (rank IN ('preferred','normal','deprecated')),
  origin_key   TEXT NOT NULL REFERENCES public.source_registry(origin_key),
  snapshot_id  BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  layer        TEXT NOT NULL,
  source       TEXT,
  source_commit TEXT,
  target_build TEXT,
  CONSTRAINT statement_assertions_uniq UNIQUE (snapshot_id, kind, entity_id, property, value_hash, rank)
);
CREATE INDEX IF NOT EXISTS idx_assertions_ent_prop ON public.statement_assertions(kind, entity_id, property);
CREATE INDEX IF NOT EXISTS idx_assertions_corrob ON public.statement_assertions(kind, entity_id, property, value_hash);
CREATE INDEX IF NOT EXISTS idx_assertions_snapshot ON public.statement_assertions(snapshot_id);
CREATE INDEX IF NOT EXISTS idx_assertions_origin ON public.statement_assertions(origin_key);

CREATE TABLE IF NOT EXISTS public.assertion_references (
  assertion_id BIGINT NOT NULL REFERENCES public.statement_assertions(assertion_id) ON DELETE CASCADE,
  ref_hash     TEXT NOT NULL,
  ref_url      TEXT,
  ref_note     TEXT NOT NULL DEFAULT '',
  source_commit TEXT,
  target_build TEXT,
  PRIMARY KEY (assertion_id, ref_hash)
);

CREATE TABLE IF NOT EXISTS public.assertion_qualifiers (
  assertion_id BIGINT NOT NULL REFERENCES public.statement_assertions(assertion_id) ON DELETE CASCADE,
  qualifier    TEXT NOT NULL,
  value_json   JSONB NOT NULL,
  position     INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (assertion_id, qualifier)
);

CREATE TABLE IF NOT EXISTS public.dungeon_floor_maps (
  map_id          INTEGER NOT NULL,
  area_id         INTEGER NOT NULL,
  floor_index     INTEGER NOT NULL,
  image_file      TEXT NOT NULL,
  url             TEXT NOT NULL,
  x_min           DOUBLE PRECISION NOT NULL,
  x_max           DOUBLE PRECISION NOT NULL,
  y_min           DOUBLE PRECISION NOT NULL,
  y_max           DOUBLE PRECISION NOT NULL,
  z_min           DOUBLE PRECISION,
  z_max           DOUBLE PRECISION,
  stitched_sha256 TEXT NOT NULL,
  source          TEXT NOT NULL,
  source_build    TEXT NOT NULL DEFAULT '1.60.1.71619',
  PRIMARY KEY (map_id, floor_index)
);
CREATE INDEX IF NOT EXISTS idx_dungeon_floor_maps_area ON public.dungeon_floor_maps(area_id);

CREATE TABLE IF NOT EXISTS public.source_domain_stats (
  metric      TEXT PRIMARY KEY,
  value_num   BIGINT NOT NULL,
  details     JSONB NOT NULL DEFAULT '{}'::jsonb,
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.camping_objects (
  item_id         BIGINT PRIMARY KEY,
  spell_id        BIGINT,
  profession      TEXT NOT NULL,
  skill_required  INTEGER,
  effect_text     TEXT NOT NULL DEFAULT '',
  reagents        JSONB NOT NULL DEFAULT '[]'::jsonb,
  source          TEXT NOT NULL,
  source_commit   TEXT NOT NULL,
  source_license  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_camping_objects_prof ON public.camping_objects(profession);

CREATE TABLE IF NOT EXISTS public.crafting_station_links (
  recipe_spell_id   BIGINT NOT NULL,
  station_name      TEXT NOT NULL,
  station_spell_id  BIGINT,
  source            TEXT NOT NULL,
  source_commit     TEXT NOT NULL,
  PRIMARY KEY (recipe_spell_id, station_name)
);
CREATE INDEX IF NOT EXISTS idx_station_links_station ON public.crafting_station_links(station_name);

CREATE OR REPLACE VIEW public.v_source_corroboration AS
SELECT a.kind, a.entity_id, a.property, a.value_hash,
       (array_agg(a.value_json ORDER BY a.assertion_id))[1] AS value_json,
       count(DISTINCT r.origin_family) AS independent_sources,
       count(DISTINCT a.origin_key) AS origin_keys,
       string_agg(DISTINCT a.origin_key, ', ') AS origins
  FROM public.statement_assertions a
  JOIN public.source_registry r ON r.origin_key = a.origin_key
 WHERE a.rank <> 'deprecated'
 GROUP BY a.kind, a.entity_id, a.property, a.value_hash;

CREATE OR REPLACE VIEW public.v_fact_conflicts AS
SELECT a.kind, a.entity_id, a.property,
       count(DISTINCT a.value_hash) AS distinct_values,
       count(DISTINCT r.origin_family) AS independent_families
  FROM public.statement_assertions a
  JOIN public.source_registry r ON r.origin_key = a.origin_key
 WHERE a.rank <> 'deprecated'
   AND a.property NOT IN ('drop_rate', 'chance')
 GROUP BY a.kind, a.entity_id, a.property
HAVING count(DISTINCT a.value_hash) > 1
   AND count(DISTINCT r.origin_family) > 1;

CREATE OR REPLACE VIEW public.v_fact_conflict_details AS
SELECT a.kind, a.entity_id, a.property, a.value_hash, a.value_json,
       a.rank, a.origin_key, r.origin_family, a.source_commit, a.target_build,
       count(*) AS assertion_rows
  FROM public.statement_assertions a
  JOIN public.source_registry r ON r.origin_key = a.origin_key
 WHERE a.rank <> 'deprecated'
   AND EXISTS (
         SELECT 1 FROM public.v_fact_conflicts c
          WHERE c.kind = a.kind AND c.entity_id = a.entity_id AND c.property = a.property
       )
 GROUP BY a.kind, a.entity_id, a.property, a.value_hash, a.value_json, a.rank, a.origin_key, r.origin_family, a.source_commit, a.target_build;

CREATE OR REPLACE VIEW public.v_rate_conflicts AS
SELECT a.entity_id::text AS item_id,
       (a.value_json->>'npc_id')::int AS npc_id,
       count(DISTINCT a.value_hash) AS distinct_rates,
       count(DISTINCT r.origin_family) AS independent_families
  FROM public.statement_assertions a
  JOIN public.source_registry r ON r.origin_key = a.origin_key
 WHERE a.kind = 'item_source'
   AND a.property = 'drop_rate'
   AND a.rank <> 'deprecated'
   AND a.value_json ? 'npc_id'
   AND a.value_json->>'npc_id' ~ '^[0-9]+$'
 GROUP BY a.entity_id, (a.value_json->>'npc_id')::int
HAVING count(DISTINCT a.value_hash) > 1
   AND count(DISTINCT r.origin_family) > 1;

CREATE OR REPLACE VIEW public.v_domain_coverage AS
WITH cs AS (
  SELECT kind, property, count(DISTINCT entity_id) AS n FROM public.statements GROUP BY 1,2
), asr AS (
  SELECT kind, property, count(DISTINCT entity_id) AS n FROM public.statement_assertions WHERE rank <> 'deprecated' GROUP BY 1,2
)
SELECT COALESCE(cs.kind, asr.kind) AS kind,
       COALESCE(cs.property, asr.property) AS property,
       COALESCE(cs.n, 0) AS canonical_entities,
       COALESCE(asr.n, 0) AS assertion_entities
  FROM cs FULL OUTER JOIN asr ON cs.kind = asr.kind AND cs.property = asr.property;
