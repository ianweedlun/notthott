-- D1 (ruling 2026-12-28): precompute v_field_provenance winners and positions index
-- once per DB build instead of per HTTP query. Derived purely from statements;
-- statements content and reprohash are unchanged. Safe to run repeatedly in one txn.
BEGIN;

DROP VIEW IF EXISTS public.v_field_provenance;
DROP TABLE IF EXISTS public.field_provenance_mat;
DROP TABLE IF EXISTS public.entity_positions;

CREATE TABLE public.field_provenance_mat (
  kind            TEXT NOT NULL,
  entity_id       TEXT NOT NULL,
  property        TEXT NOT NULL,
  value_json      JSONB NOT NULL,
  rank            TEXT NOT NULL,
  layer           TEXT NOT NULL,
  source          TEXT,
  target_build    TEXT,
  statement_count BIGINT NOT NULL,
  all_statements  TEXT
);

-- Exact legacy window-function definition of v_field_provenance (schema.sql).
INSERT INTO public.field_provenance_mat
  (kind, entity_id, property, value_json, rank, layer, source, target_build, statement_count, all_statements)
-- Post-selection projection: trim outer ASCII spaces on name strings only (btrim ↔ Go strings.Trim(s, " ")).
SELECT kind, entity_id, property,
       CASE WHEN property = 'name' AND jsonb_typeof(value_json) = 'string'
            THEN to_jsonb(btrim(value_json #>> '{}'))
            ELSE value_json END AS value_json,
       rank, layer, source, target_build, statement_count, all_statements
FROM (
  SELECT s.kind, s.entity_id, s.property, s.value_json, s.rank, s.layer, s.source, s.target_build,
         count(*) OVER (PARTITION BY s.kind, s.entity_id, s.property) AS statement_count,
         string_agg(s.rank || ':' || s.layer || '=' || s.value_json::text, ' | ')
           OVER (PARTITION BY s.kind, s.entity_id, s.property) AS all_statements,
         row_number() OVER (
           PARTITION BY s.kind, s.entity_id, s.property
           ORDER BY
             CASE WHEN jsonb_typeof(s.value_json) = 'string' AND btrim(s.value_json #>> '{}') = '' THEN 1 ELSE 0 END ASC,
             CASE
               WHEN s.kind = 'npc' AND s.property = 'level' THEN
                 CASE
                   WHEN jsonb_typeof(s.value_json) <> 'array' THEN 1
                   WHEN jsonb_array_length(s.value_json) <> 2 THEN 1
                   WHEN jsonb_typeof(s.value_json -> 0) <> 'number' OR jsonb_typeof(s.value_json -> 1) <> 'number' THEN 1
                   WHEN (s.value_json -> 0)::numeric > (s.value_json -> 1)::numeric THEN 1
                   ELSE 0
                 END
               ELSE 0
             END ASC,
             s.rank DESC,
             s.guid ASC
         ) AS rn
  FROM public.statements s
  WHERE NOT (s.kind='quest' AND s.property='money' AND jsonb_typeof(s.value_json)='number' AND s.value_json::numeric < 0)
) r
WHERE rn = 1;

-- Indexes built AFTER bulk insert for load speed.
ALTER TABLE public.field_provenance_mat
  ADD CONSTRAINT field_provenance_mat_pkey PRIMARY KEY (kind, entity_id, property);
CREATE INDEX idx_field_provenance_mat_prop_kind ON public.field_provenance_mat (property, kind);

-- One row per element of a winning positions array (same jsonbArrayExpr normalization
-- as queries.go). ui_map is the numeric ui_map id when the element carries one.
CREATE TABLE public.entity_positions (
  kind      TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  pos_idx   INTEGER NOT NULL,
  ui_map    BIGINT,
  x         DOUBLE PRECISION,
  y         DOUBLE PRECISION,
  pos_json  JSONB NOT NULL
);

INSERT INTO public.entity_positions (kind, entity_id, pos_idx, ui_map, x, y, pos_json)
SELECT
  f.kind,
  f.entity_id,
  (el.ord - 1)::integer AS pos_idx,
  CASE WHEN (el.value ->> 'ui_map') ~ '^-?[0-9]{1,18}$'
       THEN (el.value ->> 'ui_map')::bigint END AS ui_map,
  CASE WHEN COALESCE(el.value ->> 'map_x', el.value ->> 'x') ~ '^-?[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?$'
       THEN COALESCE(el.value ->> 'map_x', el.value ->> 'x')::double precision END AS x,
  CASE WHEN COALESCE(el.value ->> 'map_y', el.value ->> 'y') ~ '^-?[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?$'
       THEN COALESCE(el.value ->> 'map_y', el.value ->> 'y')::double precision END AS y,
  el.value AS pos_json
FROM public.field_provenance_mat f
CROSS JOIN LATERAL jsonb_array_elements(
  CASE WHEN jsonb_typeof(f.value_json) = 'array' THEN f.value_json
       WHEN jsonb_typeof(f.value_json) = 'string' AND (f.value_json #>> '{}') IS JSON ARRAY THEN (f.value_json #>> '{}')::jsonb
       ELSE NULL END
) WITH ORDINALITY AS el(value, ord)
WHERE f.property = 'positions';

ALTER TABLE public.entity_positions
  ADD CONSTRAINT entity_positions_pkey PRIMARY KEY (kind, entity_id, pos_idx);
CREATE INDEX idx_entity_positions_uimap_kind_ent ON public.entity_positions (ui_map, kind, entity_id);

CREATE VIEW public.v_field_provenance AS
SELECT kind, entity_id, property, value_json, rank, layer, source, target_build, statement_count, all_statements
FROM public.field_provenance_mat;

ANALYZE public.field_provenance_mat;
ANALYZE public.entity_positions;

COMMIT;
